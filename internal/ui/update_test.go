package ui_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/riversoong/matrix/internal/settings"
	"github.com/riversoong/matrix/internal/store"
	mui "github.com/riversoong/matrix/internal/ui"
	"github.com/riversoong/matrix/internal/update"
)

type updateTestServer struct {
	srv       *httptest.Server
	tag       string
	status    int
	assetName string
	payload   []byte
}

func newUpdateTestServer(t *testing.T, tag string) *updateTestServer {
	t.Helper()
	ver := strings.TrimPrefix(tag, "v")
	name := fmt.Sprintf("matrix-%s-%s-%s.tar.gz", ver, runtime.GOOS, runtime.GOARCH)
	if runtime.GOOS == "darwin" {
		name = fmt.Sprintf("matrix-%s-darwin-arm64.dmg", ver)
	}
	if runtime.GOOS == "windows" {
		name = fmt.Sprintf("matrix-%s-windows-amd64.zip", ver)
	}
	s := &updateTestServer{tag: tag, status: http.StatusOK, assetName: name, payload: []byte("update-payload")}
	s.srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.status != http.StatusOK {
			http.Error(w, "offline", s.status)
			return
		}
		sum := sha256.Sum256(s.payload)
		switch r.URL.Path {
		case "/releases/latest":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"tag_name": s.tag,
				"body":     "Bug fixes and stability improvements.",
				"assets": []map[string]any{
					{"name": "checksums.txt", "browser_download_url": s.srv.URL + "/checksums.txt", "size": 80},
					{"name": s.assetName, "browser_download_url": s.srv.URL + "/asset", "size": len(s.payload)},
				},
			})
		case "/checksums.txt":
			_, _ = fmt.Fprintf(w, "%s  %s\n", hex.EncodeToString(sum[:]), s.assetName)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(s.srv.Close)
	return s
}

func (s *updateTestServer) config() update.Config {
	return update.Config{
		APIURL:       s.srv.URL + "/releases/latest",
		HTTPClient:   s.srv.Client(),
		AllowedHosts: []string{"127.0.0.1"},
		Version:      "0.1.0",
	}
}

func openSettingsAndCheck(t *testing.T, s *updateTestServer) (*pageDriver, *countRepo, func()) {
	t.Helper()
	base, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	repo := &countRepo{Repository: base, values: map[string]string{}}
	m := mui.NewModel(repo)
	m.SetUpdateConfig(s.config())
	d := openPage(t, m)
	d.repaint()
	d.click("设置")
	d.repaint()
	d.scroll(2000)
	d.repaint()
	d.click("检查更新")
	d.repaint()
	return d, repo, func() { _ = base.Close() }
}

// countRepo records persisted settings without hitting the network.
type countRepo struct {
	store.Repository
	values map[string]string
}

func (r *countRepo) SetSetting(key, value string) error {
	r.values[key] = value
	return r.Repository.SetSetting(key, value)
}

func waitForUpdateDialog(d *pageDriver, label string) {
	d.t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		d.repaint()
		if d.hasLabel(label) {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	d.t.Fatalf("update dialog label %q never appeared", label)
}

func TestUpdateCheckUpToDate(t *testing.T) {
	s := newUpdateTestServer(t, "v0.1.0")
	d, _, closeRepo := openSettingsAndCheck(t, s)
	defer closeRepo()
	waitForUpdateDialog(d, "已是最新版本")
}

func TestUpdateFoundAndSkip(t *testing.T) {
	s := newUpdateTestServer(t, "v0.2.0")
	d, repo, closeRepo := openSettingsAndCheck(t, s)
	defer closeRepo()
	waitForUpdateDialog(d, "发现新版本")
	if !d.has("下载并安装") || !d.has("跳过此版本") {
		t.Fatal("update dialog is missing its actions")
	}
	d.click("跳过此版本")
	d.repaint()
	if d.hasLabel("发现新版本") {
		t.Fatal("update dialog should close after skipping")
	}
	if got := repo.values[settings.KeyUpdateSkipped]; got != "0.2.0" {
		t.Fatalf("skipped version = %q, want 0.2.0", got)
	}
}

func TestUpdateManualCheckFailure(t *testing.T) {
	s := newUpdateTestServer(t, "v0.2.0")
	s.status = http.StatusServiceUnavailable
	d, _, closeRepo := openSettingsAndCheck(t, s)
	defer closeRepo()
	waitForUpdateDialog(d, "检查更新失败")
}
