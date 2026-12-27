package ai_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/riversoong/matrix/internal/ai"
	"github.com/riversoong/matrix/internal/model"
	"github.com/riversoong/matrix/internal/store"
)

func TestLoadSaveMultipleProfiles(t *testing.T) {
	repo, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = repo.Close() })

	cfg := ai.Config{
		Enabled:  true,
		ActiveID: "config-1",
		Profiles: []ai.Profile{
			{ID: "config-1", Name: "配置 1", BaseURL: "http://10.0.0.1:11435/v1/", APIKey: "sk-test-1", Model: "qwen4-35b-a3b-balanced"},
			{ID: "config-2", Name: "配置 2", BaseURL: "http://10.0.0.2:11435/v1", APIKey: "sk-test-2", Model: "qwen4-35b-a3b-balanced"},
		},
	}
	if err := ai.Save(repo, cfg); err != nil {
		t.Fatal(err)
	}
	got := ai.Load(repo)
	if !got.Enabled || got.ActiveID != "config-1" || len(got.Profiles) != 2 {
		t.Fatalf("unexpected config: %+v", got)
	}
	if got.Profiles[0].BaseURL != "http://10.0.0.1:11435/v1" {
		t.Fatalf("trailing slash not trimmed: %q", got.Profiles[0].BaseURL)
	}
	got.ActiveID = "config-2"
	if err := ai.Save(repo, got); err != nil {
		t.Fatal(err)
	}
	if p := ai.Load(repo).Active(""); p.ID != "config-2" || p.APIKey != "sk-test-2" {
		t.Fatalf("active profile not persisted: %+v", p)
	}
}

func TestClassifyWithMockEndpoint(t *testing.T) {
	var gotAuth, gotModel, gotPrompt string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			t.Errorf("unexpected path %q", r.URL.Path)
		}
		gotAuth = r.Header.Get("Authorization")
		var req struct {
			Model    string `json:"model"`
			Messages []struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
		}
		gotModel = req.Model
		if len(req.Messages) >= 2 {
			gotPrompt = req.Messages[0].Content
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []any{map[string]any{"message": map[string]any{
				"content": "```json\n{\"quadrant\":2,\"quadrant_confidence\":9,\"my_fit\":6,\"reason\":\"排期做，无迫近硬截止\"}\n```",
			}}},
		})
	}))
	t.Cleanup(srv.Close)

	cl := ai.NewClient()
	s, err := cl.Classify(context.Background(), ai.Profile{
		BaseURL: srv.URL + "/v1",
		APIKey:  "sk-secret",
		Model:   "qwen4-35b-a3b-balanced",
	}, ai.Input{Title: "下季度架构演进", Notes: "先出初稿"})
	if err != nil {
		t.Fatal(err)
	}
	if s.Quadrant != 2 || s.Reason != "排期做，无迫近硬截止" || s.Confidence != 9 || s.MyFit != 6 || s.Recommended != 6 {
		t.Fatalf("unexpected suggestion: %+v", s)
	}
	if gotAuth != "Bearer sk-secret" || gotModel != "qwen4-35b-a3b-balanced" {
		t.Fatalf("auth=%q model=%q", gotAuth, gotModel)
	}
	if !strings.Contains(gotPrompt, "重要(I)") {
		t.Fatal("shared classification prompt was not sent")
	}
}

func TestAIRequestErrorHidesEndpointCredentials(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	u, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	u.Path = "/v1"
	u.RawQuery = "token=secretquery"
	base := u.String()
	srv.Close() // guarantee a transport error containing the endpoint URL

	_, err = ai.NewClient().Classify(context.Background(), ai.Profile{
		BaseURL: base,
		APIKey:  "sk-secret",
		Model:   "qwen4-35b-a3b-balanced",
	}, ai.Input{Title: "下季度架构演进"})
	if err == nil {
		t.Fatal("expected a transport error")
	}
	if strings.Contains(err.Error(), "secretquery") || !strings.Contains(err.Error(), "/v1") {
		t.Fatalf("error leaked query credential or lost path: %v", err)
	}

	// Credentials embedded in the URL authority are rejected outright.
	withUser := u
	withUser.User = url.UserPassword("user", "supersecret")
	_, err = ai.NewClient().Classify(context.Background(), ai.Profile{
		BaseURL: withUser.String(), Model: "m",
	}, ai.Input{Title: "x"})
	if err == nil || strings.Contains(err.Error(), "supersecret") {
		t.Fatalf("userinfo endpoint should be rejected without leaking credentials: %v", err)
	}
}

func TestEndpointURLValidation(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	local := srv.URL
	srv.Close() // never reach the network; valid URLs fail at transport instead
	cases := []struct {
		base    string
		wantErr bool
	}{
		{local + "/v1", false},
		{local + "/v1?key=abc", false},
		{"ftp://127.0.0.1/v1", true},
		{"http://user:pass@127.0.0.1/v1", true},
		{"http://127.0.0.1/v1#frag", true},
		{"http://169.254.169.254/latest/meta-data", true},
		{"http://[fd00:ec2::254]/latest/meta-data", true},
		{"http://metadata.google.internal/computeMetadata/v1", true},
		{"", true},
	}
	for _, tc := range cases {
		_, err := ai.NewClient().Classify(context.Background(), ai.Profile{
			BaseURL: tc.base, Model: "m",
		}, ai.Input{Title: "x"})
		if tc.wantErr {
			if err == nil || !strings.Contains(err.Error(), "endpoint") {
				t.Fatalf("Classify(%q) = %v, want endpoint validation error", tc.base, err)
			}
		} else if err != nil && !strings.Contains(err.Error(), "/v1/chat/completions") {
			t.Fatalf("Classify(%q) rejected a valid endpoint: %v", tc.base, err)
		}
	}
}

func TestClassifyWithQueryInBaseURL(t *testing.T) {
	var gotPath, gotQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotQuery = r.URL.Path, r.URL.RawQuery
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []any{map[string]any{"message": map[string]any{
				"content": `{"quadrant":2,"reason":"排期做"}`,
			}}},
		})
	}))
	defer srv.Close()

	_, err := ai.NewClient().Classify(context.Background(), ai.Profile{
		BaseURL: srv.URL + "/v1?token=gateway-key",
		Model:   "qwen4-35b-a3b-balanced",
	}, ai.Input{Title: "下季度架构演进"})
	if err != nil {
		t.Fatal(err)
	}
	if gotPath != "/v1/chat/completions" || gotQuery != "token=gateway-key" {
		t.Fatalf("request URL path=%q query=%q", gotPath, gotQuery)
	}
}

func TestContextAndWorkload(t *testing.T) {
	repo, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = repo.Close() })

	ctx := ai.Context{
		Role:        "后端工程师转全栈",
		Team:        "前端工程师转全栈 @前端工程师",
		Conventions: "复杂前端交给前端工程师",
	}
	if err := ai.SaveContext(repo, ctx); err != nil {
		t.Fatal(err)
	}
	if got := ai.LoadContext(repo); got != ctx {
		t.Fatalf("context not persisted: %+v", got)
	}

	now := time.Date(2026, 12, 25, 12, 0, 0, 0, time.Local)
	day := func(offset int) *time.Time {
		d := now.AddDate(0, 0, offset)
		return &d
	}
	makeTask := func(title string, q model.Quadrant, done bool, due *time.Time, completed *time.Time, tags ...string) {
		task := model.Task{Title: title, Quadrant: q, Done: done, Due: due, CompletedAt: completed}
		if err := repo.Create(&task); err != nil {
			t.Fatal(err)
		}
		for _, tag := range tags {
			if err := repo.AttachTag(task.ID, tag); err != nil {
				t.Fatal(err)
			}
		}
	}
	makeTask("线上支付故障", model.Q1, false, day(-1), nil, "@前端工程师")
	makeTask("复杂前端重构", model.Q2, false, nil, nil, "@前端工程师")
	makeTask("临时取数", model.Q3, true, nil, &now, "@前端工程师")
	makeTask("旧任务", model.Q2, true, nil, func() *time.Time { d := now.AddDate(0, 0, -10); return &d }(), "@前端工程师")
	makeTask("无归属任务", model.Q2, false, nil, nil)

	load := ai.ComputeWorkload(repo, now)
	if len(load.Owners) != 1 {
		t.Fatalf("owners = %+v, want one @前端工程师", load.Owners)
	}
	o := load.Owners[0]
	if o.Name != "前端工程师" || o.Pending != 2 || o.Q1 != 1 || o.Overdue != 1 || o.Completed7Days != 1 {
		t.Fatalf("unexpected workload: %+v", o)
	}
}

func TestClassifyWithContextAndDualScores(t *testing.T) {
	var gotPrompt string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Messages []struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
		}
		if len(req.Messages) > 0 {
			gotPrompt = req.Messages[0].Content
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []any{map[string]any{"message": map[string]any{
				"content": `{"quadrant":3,"quadrant_confidence":9,"owner":"@前端工程师","my_fit":6,"owner_fit":9,"reason":"复杂前端交给前端"}`,
			}}},
		})
	}))
	t.Cleanup(srv.Close)

	repo, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = repo.Close() })
	ctx := ai.Context{Role: "后端工程师转全栈", Team: "前端工程师转全栈"}
	if err := ai.SaveContext(repo, ctx); err != nil {
		t.Fatal(err)
	}
	task := model.Task{Title: "复杂前端页面", Quadrant: model.Q2}
	if err := repo.Create(&task); err != nil {
		t.Fatal(err)
	}
	if err := repo.AttachTag(task.ID, "@前端工程师"); err != nil {
		t.Fatal(err)
	}
	load := ai.ComputeWorkload(repo, time.Now())

	s, err := ai.NewClient().ClassifyWithContext(context.Background(),
		ai.Profile{BaseURL: srv.URL + "/v1", Model: "m"},
		ai.Input{Title: "复杂前端页面"}, ctx, load)
	if err != nil {
		t.Fatal(err)
	}
	if s.Owner != "前端工程师" || s.Recommended != 9 || s.Confidence != 9 || s.MyFit != 6 || s.OwnerFit != 9 {
		t.Fatalf("unexpected dual scores: %+v", s)
	}
	for _, want := range []string{"后端工程师转全栈", "前端工程师转全栈", "@前端工程师", "实时负载事实", "偏向有明确交付日期"} {
		if !strings.Contains(gotPrompt, want) {
			t.Fatalf("prompt missing %q", want)
		}
	}
}

func TestTimeoutSettings(t *testing.T) {
	repo, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = repo.Close() })

	if got := ai.LoadTimeoutSeconds(repo); got != ai.DefaultTimeoutSeconds {
		t.Fatalf("default timeout = %d, want %d", got, ai.DefaultTimeoutSeconds)
	}
	for _, tc := range []struct {
		set, want int
	}{
		{240, 240},
		{1, ai.MinTimeoutSeconds},
		{9999, ai.MaxTimeoutSeconds},
	} {
		if err := ai.SaveTimeoutSeconds(repo, tc.set); err != nil {
			t.Fatal(err)
		}
		if got := ai.LoadTimeoutSeconds(repo); got != tc.want {
			t.Fatalf("SaveTimeoutSeconds(%d) -> %d, want %d", tc.set, got, tc.want)
		}
	}
	if err := repo.SetSetting(ai.KeyTimeout, "garbage"); err != nil {
		t.Fatal(err)
	}
	if got := ai.LoadTimeoutSeconds(repo); got != ai.DefaultTimeoutSeconds {
		t.Fatalf("malformed timeout = %d, want default", got)
	}
}

func TestClassifyHTTPErrorAndTimeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":{"message":"invalid api key"}}`))
	}))
	t.Cleanup(srv.Close)
	cl := ai.NewClient()
	_, err := cl.Classify(context.Background(), ai.Profile{BaseURL: srv.URL, Model: "m"}, ai.Input{Title: "x"})
	if err == nil || !strings.Contains(err.Error(), "invalid api key") || strings.Contains(err.Error(), "sk-") {
		t.Fatalf("unexpected error: %v", err)
	}

	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(200 * time.Millisecond)
	}))
	t.Cleanup(slow.Close)
	cl.HTTP = &http.Client{Timeout: 30 * time.Millisecond}
	_, err = cl.Classify(context.Background(), ai.Profile{BaseURL: slow.URL, Model: "m"}, ai.Input{Title: "x"})
	if err == nil {
		t.Fatal("expected timeout error")
	}
}

func TestClassifyPrefersExistingTagsAndDue(t *testing.T) {
	var gotUser string
	call := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		call++
		var req struct {
			Messages []struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"messages"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		gotUser = req.Messages[len(req.Messages)-1].Content
		content := `{"quadrant":2,"quadrant_confidence":8,"my_fit":7,"reason":"排期做","due":"2026-12-30","tags":"架构, backend, 新标签"}`
		if call == 2 {
			content = `{"quadrant":2,"reason":"排期做","due":"","tags":"全新标签, 另一个新标签"}`
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []any{map[string]any{"message": map[string]any{"content": content}}},
		})
	}))
	t.Cleanup(srv.Close)

	cl := ai.NewClient()
	s, err := cl.Classify(context.Background(),
		ai.Profile{BaseURL: srv.URL, Model: "m"},
		ai.Input{Title: "下季度架构演进", KnownTags: []string{"Backend"}},
	)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(gotUser, "已有标签（请优先从中选择，复用时保持原文不要翻译）：Backend") || !strings.Contains(gotUser, "今天：") {
		t.Fatalf("existing tags or today not sent to model: %s", gotUser)
	}
	if s.Tags != "Backend" {
		t.Fatalf("tags = %q, want one canonical existing tag", s.Tags)
	}
	if s.Due != "2026-12-30" {
		t.Fatalf("due = %q, want 2026-12-30", s.Due)
	}
	if !strings.Contains(ai.ClassificationPrompt, "只输出一个最贴切的标签") || !strings.Contains(ai.ClassificationPrompt, "每条任务都必须给出建议截止日期") {
		t.Fatal("prompt should ask for one tag and a due date on every task")
	}

	// When the model leaves due empty, a suggested date is still guaranteed.
	s, err = cl.Classify(context.Background(),
		ai.Profile{BaseURL: srv.URL, Model: "m"},
		ai.Input{Title: "梳理文档"},
	)
	if err != nil {
		t.Fatal(err)
	}
	if s.Tags != "全新标签" {
		t.Fatalf("fallback tag = %q, want one new tag", s.Tags)
	}
	if _, err := time.Parse("2006-01-02", s.Due); err != nil {
		t.Fatalf("missing due was not filled with a valid date: %q", s.Due)
	}
}

func TestClassifyOutputLanguageRules(t *testing.T) {
	var gotSystem, gotUser string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Messages []struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"messages"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		gotSystem, gotUser = req.Messages[0].Content, req.Messages[len(req.Messages)-1].Content
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []any{map[string]any{"message": map[string]any{
				"content": `{"quadrant":1,"reason":"Fix now","due":"2026-12-30","tags":"架构"}`,
			}}},
		})
	}))
	t.Cleanup(srv.Close)
	cl := ai.NewClient()
	p := ai.Profile{BaseURL: srv.URL, Model: "m"}

	if _, err := cl.Classify(context.Background(), p, ai.Input{
		Title: "Fix API payment outage", Lang: "en", KnownTags: []string{"架构"},
	}); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"输出语言规则：界面语言为英文", "所有自由文本必须使用英文",
		"即使它是中文标签也不要翻译", "界面语言：English", "标题语言：英文",
		"已有标签（请优先从中选择，复用时保持原文不要翻译）：架构",
	} {
		if !strings.Contains(gotSystem, want) && !strings.Contains(gotUser, want) {
			t.Fatalf("English-mode prompt missing %q\nsystem=%s\nuser=%s", want, gotSystem, gotUser)
		}
	}

	if _, err := cl.Classify(context.Background(), p, ai.Input{
		Title: "梳理 API REQ-123 架构", Lang: "zh",
	}); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"输出语言规则：界面语言为中文", "所有自由文本必须使用简体中文",
		"不得因此把理由或标签写成英文", "界面语言：中文", "标题语言：中英混合",
	} {
		if !strings.Contains(gotSystem, want) && !strings.Contains(gotUser, want) {
			t.Fatalf("Chinese-mode prompt missing %q\nsystem=%s\nuser=%s", want, gotSystem, gotUser)
		}
	}
}
