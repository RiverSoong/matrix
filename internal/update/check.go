package update

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

type githubRelease struct {
	TagName    string        `json:"tag_name"`
	HTMLURL    string        `json:"html_url"`
	Body       string        `json:"body"`
	Draft      bool          `json:"draft"`
	Prerelease bool          `json:"prerelease"`
	Assets     []githubAsset `json:"assets"`
}

type githubAsset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
	Size               int64  `json:"size"`
}

// Check queries the latest stable GitHub release and returns it only when it is
// newer than cfg.Version and ships a checksum-verified installer for the
// running platform. It returns (nil, nil) when the app is up to date.
func Check(ctx context.Context, cfg Config) (*Release, error) {
	cfg = cfg.normalized()
	current, err := normalizeVersion(cfg.Version)
	if err != nil {
		return nil, err
	}
	client := cfg.client()
	metaCtx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	body, err := fetchLimited(metaCtx, client, cfg.APIURL, cfg)
	if err != nil {
		return nil, fmt.Errorf("checking latest release: %w", err)
	}
	var latest githubRelease
	if err := json.Unmarshal(body, &latest); err != nil {
		return nil, fmt.Errorf("parsing release metadata: %w", err)
	}
	if latest.Draft || latest.Prerelease {
		return nil, nil
	}
	ver, err := normalizeVersion(latest.TagName)
	if err != nil {
		return nil, fmt.Errorf("invalid release tag %q: %w", latest.TagName, err)
	}
	order, err := Compare(ver, current)
	if err != nil {
		return nil, err
	}
	if order <= 0 {
		return nil, nil
	}

	checksums, ok := findAsset(latest.Assets, "checksums.txt")
	if !ok {
		return nil, fmt.Errorf("%w: release %s has no checksums.txt", ErrNoAsset, ver)
	}
	sumCtx, sumCancel := context.WithTimeout(ctx, requestTimeout)
	defer sumCancel()
	sumBody, err := fetchLimited(sumCtx, client, checksums.BrowserDownloadURL, cfg)
	if err != nil {
		return nil, fmt.Errorf("fetching checksums.txt: %w", err)
	}
	digests, err := parseChecksums(sumBody)
	if err != nil {
		return nil, err
	}

	asset, err := selectAsset(latest.Assets, ver, cfg.OS, cfg.Arch, digests)
	if err != nil {
		return nil, err
	}
	return &Release{
		Version:    ver,
		Tag:        latest.TagName,
		Notes:      strings.TrimSpace(latest.Body),
		Asset:      asset,
		Hosts:      cfg.AllowedHosts,
		httpClient: client,
	}, nil
}

func (c Config) client() *http.Client {
	if c.HTTPClient != nil {
		return c.HTTPClient
	}
	return &http.Client{}
}

func normalizeVersion(v string) (string, error) {
	v = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(v), "v"))
	if _, err := Compare(v, v); err != nil {
		return "", err
	}
	return v, nil
}

// validateURL accepts only HTTPS URLs on allowlisted hosts without credentials
// or fragments, so a compromised release note or redirect cannot send the
// updater to an arbitrary server or downgrade it to plaintext HTTP.
func validateURL(raw string, hosts []string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return nil, err
	}
	if u.Scheme != "https" || u.Host == "" || u.User != nil || u.Fragment != "" {
		return nil, fmt.Errorf("refusing insecure URL %q", raw)
	}
	host := strings.ToLower(u.Hostname())
	for _, allowed := range hosts {
		if strings.EqualFold(host, allowed) {
			return u, nil
		}
	}
	return nil, fmt.Errorf("refusing update URL on untrusted host %q", host)
}

func fetchLimited(ctx context.Context, client *http.Client, raw string, cfg Config) ([]byte, error) {
	if _, err := validateURL(raw, cfg.AllowedHosts); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Matrix-Updater/"+cfg.Version)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s returned %s", raw, resp.Status)
	}
	if resp.Request != nil && resp.Request.URL != nil {
		if _, err := validateURL(resp.Request.URL.String(), cfg.AllowedHosts); err != nil {
			return nil, err
		}
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxMetaBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxMetaBytes {
		return nil, fmt.Errorf("metadata from %s exceeds %d bytes", raw, maxMetaBytes)
	}
	return data, nil
}

// parseChecksums reads sha256sum-style "hex  filename" lines.
func parseChecksums(data []byte) (map[string]string, error) {
	out := map[string]string{}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) != 2 {
			return nil, fmt.Errorf("%w: malformed checksums.txt line", ErrChecksum)
		}
		sum := strings.ToLower(fields[0])
		if len(sum) != 64 {
			return nil, fmt.Errorf("%w: invalid digest length", ErrChecksum)
		}
		if _, err := hex.DecodeString(sum); err != nil {
			return nil, fmt.Errorf("%w: invalid digest", ErrChecksum)
		}
		name := strings.TrimPrefix(fields[1], "*")
		if name == "" || name != baseName(name) {
			return nil, fmt.Errorf("%w: invalid filename %q", ErrChecksum, name)
		}
		out[name] = sum
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%w: empty checksums.txt", ErrChecksum)
	}
	return out, nil
}

func findAsset(assets []githubAsset, name string) (githubAsset, bool) {
	for _, a := range assets {
		if a.Name == name {
			return a, true
		}
	}
	return githubAsset{}, false
}

func selectAsset(assets []githubAsset, ver, goos, goarch string, digests map[string]string) (Asset, error) {
	formats := preferredFormats(goos)
	for _, ext := range formats {
		want := fmt.Sprintf("matrix-%s-%s-%s%s", ver, goos, goarch, ext)
		for _, a := range assets {
			if !strings.EqualFold(a.Name, want) {
				continue
			}
			sum, ok := digests[a.Name]
			if !ok {
				return Asset{}, fmt.Errorf("%w: checksums.txt has no entry for %s", ErrNoAsset, a.Name)
			}
			if a.Size <= 0 || a.Size > maxAssetBytes {
				return Asset{}, fmt.Errorf("update: %s declares an invalid size %d", a.Name, a.Size)
			}
			return Asset{
				Name:   a.Name,
				URL:    a.BrowserDownloadURL,
				Size:   a.Size,
				SHA256: sum,
				Format: strings.TrimPrefix(ext, "."),
			}, nil
		}
	}
	return Asset{}, fmt.Errorf("%w: %s/%s", ErrNoAsset, goos, goarch)
}

func preferredFormats(goos string) []string {
	switch goos {
	case "darwin":
		return []string{".dmg", ".zip"}
	case "windows":
		return []string{".zip"}
	case "linux":
		return []string{".tar.gz"}
	default:
		return nil
	}
}
