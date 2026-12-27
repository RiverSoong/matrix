// Package ai provides optional quadrant-classification suggestions through
// OpenAI-compatible endpoints (Ollama /v1 or a cloud API). The app owns state
// and decisions; this package only asks a configured model for a suggestion.
package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/riversoong/matrix/internal/settings"
	"github.com/riversoong/matrix/internal/store"
)

// Profile is one user-configured model endpoint. Several profiles can coexist
// so the same app can switch between an intranet gateway and a proxy gateway.
type Profile struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	BaseURL string `json:"base_url"`
	APIKey  string `json:"api_key"`
	Model   string `json:"model"`
}

// Config holds the persisted AI configuration.
type Config struct {
	Enabled  bool
	ActiveID string
	Profiles []Profile
}

// Setting keys used in the repository's settings table.
const (
	KeyEnabled       = settings.KeyAIEnabled
	KeyProfiles      = settings.KeyAIProfiles
	KeyActiveProfile = settings.KeyAIActiveProfile
	KeyTimeout       = settings.KeyAITimeoutSeconds
)

// Local models on CPU or a busy GPU can take far longer than a cloud API, so
// the default request budget is generous and adjustable by the user.
const (
	DefaultTimeoutSeconds = 120
	MinTimeoutSeconds     = 10
	MaxTimeoutSeconds     = 600
)

// LoadTimeoutSeconds restores the request timeout, clamped to a sane range.
func LoadTimeoutSeconds(repo store.Repository) int {
	if v, err := repo.Setting(KeyTimeout); err == nil {
		if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil {
			return clampTimeout(n)
		}
	}
	return DefaultTimeoutSeconds
}

// SaveTimeoutSeconds persists a request timeout in seconds.
func SaveTimeoutSeconds(repo store.Repository, seconds int) error {
	return repo.SetSetting(KeyTimeout, strconv.Itoa(clampTimeout(seconds)))
}

func clampTimeout(n int) int {
	if n < MinTimeoutSeconds {
		return MinTimeoutSeconds
	}
	if n > MaxTimeoutSeconds {
		return MaxTimeoutSeconds
	}
	return n
}

// Suggestion is a model's classification proposal. It is never applied
// automatically: the user accepts it explicitly in the UI. Scores are on a
// 1..10 star scale: Confidence rates the quadrant, MyFit/OwnerFit rate who
// should do the work, and Recommended is the deterministic minimum of the
// quadrant score and the score of the suggested owner.
type Suggestion struct {
	Quadrant    int    `json:"quadrant"`
	Confidence  int    `json:"quadrant_confidence"`
	Owner       string `json:"owner"`
	MyFit       int    `json:"my_fit"`
	OwnerFit    int    `json:"owner_fit"`
	Reason      string `json:"reason"`
	Title       string `json:"title"`
	Due         string `json:"due"`
	Tags        string `json:"tags"`
	Recommended int    `json:"recommended"`
}

// Load restores the AI configuration from settings. A missing or broken
// configuration yields an empty, disabled config rather than an error.
func Load(repo store.Repository) Config {
	var cfg Config
	if v, err := repo.Setting(KeyEnabled); err == nil {
		cfg.Enabled = v == "1"
	}
	if v, err := repo.Setting(KeyProfiles); err == nil && v != "" {
		_ = json.Unmarshal([]byte(v), &cfg.Profiles)
	}
	cfg.Profiles = sanitizeProfiles(cfg.Profiles)
	if v, err := repo.Setting(KeyActiveProfile); err == nil {
		cfg.ActiveID = v
	}
	if cfg.Active(cfg.ActiveID).ID == "" && len(cfg.Profiles) > 0 {
		cfg.ActiveID = cfg.Profiles[0].ID
	}
	return cfg
}

// Save persists the configuration. Profiles are sanitized and the active ID is
// forced to a profile that actually exists.
func Save(repo store.Repository, cfg Config) error {
	cfg.Profiles = sanitizeProfiles(cfg.Profiles)
	if cfg.Active(cfg.ActiveID).ID == "" && len(cfg.Profiles) > 0 {
		cfg.ActiveID = cfg.Profiles[0].ID
	}
	data, err := json.Marshal(cfg.Profiles)
	if err != nil {
		return err
	}
	enabled := "0"
	if cfg.Enabled {
		enabled = "1"
	}
	if err := repo.SetSetting(KeyEnabled, enabled); err != nil {
		return err
	}
	if err := repo.SetSetting(KeyProfiles, string(data)); err != nil {
		return err
	}
	return repo.SetSetting(KeyActiveProfile, cfg.ActiveID)
}

// Active returns the selected profile, or a zero Profile if none matches.
func (c Config) Active(id string) Profile {
	if id == "" {
		id = c.ActiveID
	}
	for _, p := range c.Profiles {
		if p.ID == id {
			return p
		}
	}
	return Profile{}
}

func sanitizeProfiles(profiles []Profile) []Profile {
	out := make([]Profile, 0, len(profiles))
	seen := map[string]bool{}
	for _, p := range profiles {
		p.ID = strings.TrimSpace(p.ID)
		p.Name = strings.TrimSpace(p.Name)
		p.BaseURL = strings.TrimRight(strings.TrimSpace(p.BaseURL), "/")
		p.APIKey = strings.TrimSpace(p.APIKey)
		p.Model = strings.TrimSpace(p.Model)
		if p.ID == "" || seen[p.ID] {
			continue
		}
		seen[p.ID] = true
		out = append(out, p)
	}
	return out
}

// NewID returns a short unique profile ID for a newly added profile.
func NewID(profiles []Profile) string {
	used := map[string]bool{}
	for _, p := range profiles {
		used[p.ID] = true
	}
	for i := 1; ; i++ {
		id := fmt.Sprintf("profile-%d", i)
		if !used[id] {
			return id
		}
	}
}

// Input describes the task draft or existing task to classify. KnownTags holds
// the tag names already in the database so the model prefers reusing them.
// Lang is the UI language ("zh" or "en") that governs the output language.
type Input struct {
	Title     string
	Notes     string
	Due       string
	Tags      string
	KnownTags []string
	Lang      string
}

// Client talks to one OpenAI-compatible chat-completions endpoint.
type Client struct {
	HTTP   *http.Client
	Prompt string
}

// NewClient builds a client with an upper bound on request duration. Callers
// pass a shorter context deadline for the user's configured timeout.
func NewClient() *Client {
	return &Client{
		HTTP:   &http.Client{Timeout: MaxTimeoutSeconds * time.Second},
		Prompt: ClassificationPrompt,
	}
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatRequest struct {
	Model       string        `json:"model"`
	Temperature float32       `json:"temperature"`
	Messages    []chatMessage `json:"messages"`
}

type chatResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

// Classify asks the model which quadrant the task belongs in and for a short
// reason. Callers must treat the result as a suggestion, never an automatic write.
func (cl *Client) Classify(ctx context.Context, p Profile, in Input) (Suggestion, error) {
	return cl.ClassifyWithContext(ctx, p, in, Context{}, Workload{})
}

// ClassifyWithContext includes the user's role/team context and the computed
// workload in the system prompt so delegation reflects real responsibilities and
// backlog rather than the title alone.
func (cl *Client) ClassifyWithContext(ctx context.Context, p Profile, in Input, context Context, load Workload) (Suggestion, error) {
	if p.BaseURL == "" || p.Model == "" {
		return Suggestion{}, errors.New("ai: endpoint and model are required")
	}
	user := fmt.Sprintf("界面语言：%s\n标题语言：%s\n今天：%s\n标题：%s\n备注：%s\n截止日期：%s\n标签：%s",
		langLabel(in.Lang), titleLanguage(in.Title), time.Now().Format("2006-01-02"),
		strings.TrimSpace(in.Title), strings.TrimSpace(in.Notes),
		strings.TrimSpace(in.Due), strings.TrimSpace(in.Tags))
	if len(in.KnownTags) > 0 {
		user += "\n已有标签（请优先从中选择，复用时保持原文不要翻译）：" + strings.Join(in.KnownTags, "、")
	}
	prompt := cl.Prompt
	if prompt == "" {
		prompt = ClassificationPrompt
	}
	prompt += "\n\n" + outputLanguageRule(in.Lang)
	if block := contextBlock(context, load); block != "" {
		prompt += "\n\n" + block
	}
	body, err := json.Marshal(chatRequest{
		Model:       p.Model,
		Temperature: 0,
		Messages: []chatMessage{
			{Role: "system", Content: prompt},
			{Role: "user", Content: user},
		},
	})
	if err != nil {
		return Suggestion{}, err
	}
	// The base URL is configured explicitly by the local user (e.g. an intranet
	// gateway or a local Ollama instance), so private hosts are intentional;
	// validate the URL shape and block well-known cloud metadata addresses.
	u, err := endpointURL(p.BaseURL)
	if err != nil {
		return Suggestion{}, err
	}
	endpoint := u.String()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return Suggestion{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	if p.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+p.APIKey)
	}
	httpClient := cl.HTTP
	if httpClient == nil {
		httpClient = &http.Client{Timeout: MaxTimeoutSeconds * time.Second}
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return Suggestion{}, sanitizeRequestError(err, endpoint)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if err != nil {
		return Suggestion{}, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg := strings.TrimSpace(string(raw))
		var chatErr chatResponse
		if json.Unmarshal(raw, &chatErr) == nil && chatErr.Error != nil {
			msg = chatErr.Error.Message
		}
		// Truncate by runes so a multi-byte error message stays valid UTF-8.
		if runes := []rune(msg); len(runes) > 180 {
			msg = string(runes[:180])
		}
		return Suggestion{}, fmt.Errorf("ai: HTTP %d: %s", resp.StatusCode, msg)
	}
	var decoded chatResponse
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return Suggestion{}, fmt.Errorf("ai: invalid response: %w", err)
	}
	if len(decoded.Choices) == 0 {
		return Suggestion{}, errors.New("ai: empty response")
	}
	s, err := parseSuggestion(decoded.Choices[0].Message.Content)
	if err != nil {
		return Suggestion{}, err
	}
	s.Tags = suggestOneTag(s.Tags, in.KnownTags)
	if _, err := time.Parse("2006-01-02", s.Due); err != nil {
		s.Due = time.Now().AddDate(0, 0, 7).Format("2006-01-02")
	}
	return s, nil
}

// languageNames maps UI language codes to their display names in the prompt.
// Add an entry here when adding a new UI language.
var languageNames = map[string]string{
	"zh": "中文",
	"en": "English",
}

func langLabel(lang string) string {
	if name, ok := languageNames[lang]; ok {
		return name
	}
	return lang
}

// titleLanguage classifies the title's script so the model can keep English
// proper nouns inside otherwise Chinese output, and vice versa.
func titleLanguage(title string) string {
	han, latin := 0, 0
	for _, r := range title {
		switch {
		case unicode.Is(unicode.Han, r):
			han++
		case r < 128 && unicode.IsLetter(r):
			latin++
		}
	}
	switch {
	case han > 0 && latin > 0:
		return "中英混合"
	case han > 0:
		return "中文"
	case latin > 0:
		return "英文"
	default:
		return "未知"
	}
}

// outputLanguageRules tells the model which language to write free text in.
// Reused existing tags and owner names always keep their original wording.
// Add an entry per UI language code; unknown codes fall back to Chinese.
var outputLanguageRules = map[string]string{
	"zh": "输出语言规则：界面语言为中文。当标题为中文或中英混合（含一两个英文专有名词）时，" +
		"reason、新建议标签、补全的 title 等所有自由文本必须使用简体中文；" +
		"可以原样保留标题中的英文专有名词（如 REQ-123、API、Kubernetes），但不得因此把理由或标签写成英文；" +
		"复用的已有标签保持原文；owner 姓名按上下文原样书写，不要翻译人名。",
	"en": "输出语言规则：界面语言为英文。当标题为英文（或中英混合且以英文为主）时，" +
		"reason、新建议标签、补全的 title 等所有自由文本必须使用英文；" +
		"标题中的专有名词可原样保留；复用的已有标签必须原样输出，即使它是中文标签也不要翻译或改写；" +
		"owner 姓名按上下文原样书写，不要翻译人名。",
}

func outputLanguageRule(lang string) string {
	if rule, ok := outputLanguageRules[lang]; ok {
		return rule
	}
	return outputLanguageRules["zh"]
}

// suggestOneTag returns exactly one tag: an existing tag (canonicalised
// case-insensitively) if any candidate matches, otherwise the first new tag.
func suggestOneTag(suggested string, known []string) string {
	canonical := make(map[string]string, len(known))
	for _, name := range known {
		name = strings.TrimSpace(name)
		if name != "" {
			canonical[strings.ToLower(name)] = name
		}
	}
	var candidates []string
	for _, raw := range strings.FieldsFunc(suggested, func(r rune) bool {
		return r == ',' || r == '，' || r == '、' || r == ';' || r == '；'
	}) {
		tag := strings.TrimSpace(raw)
		if tag == "" {
			continue
		}
		canonicalTag, known := canonical[strings.ToLower(tag)]
		if known {
			return canonicalTag
		}
		candidates = append(candidates, tag)
	}
	if len(candidates) > 0 {
		return candidates[0]
	}
	return ""
}

// parseSuggestion tolerates code fences and surrounding prose so minor model
// formatting differences do not break the feature.
func parseSuggestion(content string) (Suggestion, error) {
	text := strings.TrimSpace(content)
	if start := strings.IndexByte(text, '{'); start >= 0 {
		if end := strings.LastIndexByte(text, '}'); end > start {
			text = text[start : end+1]
		}
	}
	var s Suggestion
	if err := json.Unmarshal([]byte(text), &s); err != nil {
		return Suggestion{}, fmt.Errorf("ai: cannot parse suggestion: %w", err)
	}
	if s.Quadrant < 1 || s.Quadrant > 4 {
		return Suggestion{}, fmt.Errorf("ai: quadrant out of range: %d", s.Quadrant)
	}
	s.Confidence = clampStars(s.Confidence, 8)
	s.MyFit = clampStars(s.MyFit, 6)
	s.OwnerFit = clampStars(s.OwnerFit, 6)
	s.Owner = NormalizeOwner(s.Owner)
	s.Reason = limitRunes(strings.TrimSpace(s.Reason), 120)
	s.Title = limitRunes(strings.TrimSpace(s.Title), 120)
	s.Due = limitRunes(strings.TrimSpace(s.Due), 20)
	s.Tags = limitRunes(strings.TrimSpace(s.Tags), 120)
	if s.Owner == "" {
		s.Recommended = min(s.Confidence, s.MyFit)
	} else {
		s.Recommended = min(s.Confidence, s.OwnerFit)
	}
	return s, nil
}

func clampStars(v, fallback int) int {
	if v <= 0 {
		return fallback
	}
	if v > StarsMax {
		return StarsMax
	}
	return v
}

// endpointURL validates a locally configured base URL and appends the chat
// completions path. It rejects non-HTTP schemes, embedded credentials and
// cloud metadata addresses, while allowing local and intranet model gateways.
func endpointURL(base string) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(base))
	if err != nil {
		return nil, fmt.Errorf("ai: invalid endpoint: %w", err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return nil, errors.New("ai: endpoint must use http or https")
	}
	if u.Host == "" || u.User != nil || u.Fragment != "" {
		return nil, errors.New("ai: endpoint must not contain credentials or a fragment")
	}
	if isMetadataAddress(u.Hostname()) {
		return nil, errors.New("ai: cloud metadata endpoint is not allowed")
	}
	u.Path = strings.TrimRight(u.Path, "/") + "/chat/completions"
	return u, nil
}

func isMetadataAddress(host string) bool {
	if strings.EqualFold(host, "metadata.google.internal") {
		return true
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return false
	}
	return ip.Equal(net.ParseIP("169.254.169.254")) || ip.Equal(net.ParseIP("fd00:ec2::254"))
}

// sanitizeRequestError keeps userinfo and query parameters out of errors that
// are shown in the UI or written to logs. http.Client errors embed the full URL.
func sanitizeRequestError(err error, endpoint string) error {
	safe := endpoint
	if u, parseErr := url.Parse(endpoint); parseErr == nil {
		u.User = nil
		u.RawQuery = ""
		u.Fragment = ""
		safe = u.String()
	}
	cause := err
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		cause = urlErr.Err
	}
	return fmt.Errorf("ai: request failed for %s: %s", safe, strings.ReplaceAll(cause.Error(), endpoint, safe))
}

func limitRunes(s string, max int) string {
	runes := []rune(s)
	if len(runes) > max {
		return string(runes[:max])
	}
	return s
}
