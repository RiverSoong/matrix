package ui_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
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
		case "/asset":
			_, _ = w.Write(s.payload)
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
		Version:      update.CurrentVersion(),
	}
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

func newUpdateModel(t *testing.T, s *updateTestServer, prefs map[string]string) (*mui.Model, *pageDriver, *countRepo, func()) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	base, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	for key, value := range prefs {
		if err := base.SetSetting(key, value); err != nil {
			t.Fatal(err)
		}
	}
	repo := &countRepo{Repository: base, values: map[string]string{}}
	m := mui.NewModel(repo)
	m.SetUpdateConfig(s.config())
	d := openPage(t, m)
	d.repaint()
	return m, d, repo, func() { _ = base.Close() }
}

func openSettingsAndCheck(t *testing.T, s *updateTestServer) (*pageDriver, *countRepo, func()) {
	t.Helper()
	_, d, repo, closeRepo := newUpdateModel(t, s, nil)
	d.click("设置")
	d.repaint()
	d.scroll(2000)
	d.repaint()
	d.click("检查更新")
	d.repaint()
	return d, repo, closeRepo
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

func waitForCheckRecord(d *pageDriver, repo *countRepo) {
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		d.repaint()
		if repo.values[settings.KeyLastUpdateCheck] != "" {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	d.t.Fatal("automatic update check did not complete")
}

func cachedAssetPath(t *testing.T, s *updateTestServer) string {
	t.Helper()
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Join(home, ".rskit", "matrix", "updates", s.assetName)
}

func waitForCachedAsset(t *testing.T, s *updateTestServer, d *pageDriver, repo *countRepo) {
	t.Helper()
	path := cachedAssetPath(t, s)
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		d.repaint()
		if _, err := os.Stat(path); err == nil {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	d.repaint()
	t.Fatalf("silent download did not produce %s; settings=%v labels=%v", path, repo.values, labelsOf(d))
}

func assertNoUpdateDialog(d *pageDriver) {
	d.t.Helper()
	for _, label := range []string{"发现新版本", "更新已就绪", "正在检查更新…", "正在下载更新…", "检查更新失败"} {
		if d.hasLabel(label) {
			d.t.Fatalf("automatic update unexpectedly showed dialog %q", label)
		}
	}
}

func assertOnlyReplacementDialog(d *pageDriver) {
	d.t.Helper()
	for _, label := range []string{"发现新版本", "正在检查更新…", "正在下载更新…", "检查更新失败"} {
		if d.hasLabel(label) {
			d.t.Fatalf("automatic flow unexpectedly showed dialog %q", label)
		}
	}
}

func TestUpdateCheckUpToDate(t *testing.T) {
	s := newUpdateTestServer(t, "v"+update.CurrentVersion())
	d, _, closeRepo := openSettingsAndCheck(t, s)
	defer closeRepo()
	waitForUpdateDialog(d, "已是最新版本")
}

func assertNoQuarantineCommand(t *testing.T, d *pageDriver) {
	t.Helper()
	for _, label := range d.driver.Snapshot().Labels {
		if strings.Contains(label.Value, "sudo xattr") ||
			strings.Contains(label.Value, "若 macOS 提示无法打开") ||
			strings.Contains(label.Value, "If macOS blocks the app") {
			t.Fatalf("update dialog should not show the macOS recovery command, got %q", label.Value)
		}
	}
}

func TestUpdateFoundAndSkip(t *testing.T) {
	s := newUpdateTestServer(t, "v0.2.0")
	d, repo, closeRepo := openSettingsAndCheck(t, s)
	defer closeRepo()
	waitForUpdateDialog(d, "发现新版本")
	assertNoQuarantineCommand(t, d)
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
	assertNoQuarantineCommand(t, d)
}

func TestUpdateThreeTiersSettings(t *testing.T) {
	s := newUpdateTestServer(t, "v0.1.0")
	_, d, repo, closeRepo := newUpdateModel(t, s, nil)
	defer closeRepo()
	d.click("设置")
	d.repaint()
	d.scroll(2000)
	d.repaint()
	for _, label := range []string{"自动检查", "自动下载", "自动更新", "检查更新"} {
		if !d.hasLabel(label) {
			t.Fatalf("settings page is missing %q", label)
		}
	}
	for _, tc := range []struct {
		label string
		key   string
	}{
		{"自动检查", settings.KeyAutoCheck},
		{"自动下载", settings.KeyAutoDownload},
		{"自动更新", settings.KeyAutoInstall},
	} {
		d.click(tc.label)
		d.repaint()
		if got := repo.values[tc.key]; got != "0" {
			t.Fatalf("toggling %q did not persist %s=0, got %q", tc.label, tc.key, got)
		}
		d.click(tc.label)
		d.repaint()
		if got := repo.values[tc.key]; got != "1" {
			t.Fatalf("toggling %q back did not persist %s=1, got %q", tc.label, tc.key, got)
		}
	}
}

func TestAutomaticFlowSilentUntilReplacement(t *testing.T) {
	s := newUpdateTestServer(t, "v0.2.0")
	m, d, repo, closeRepo := newUpdateModel(t, s, nil)
	defer closeRepo()
	m.StartUpdateCheck(true)
	waitForUpdateDialog(d, "更新已就绪")
	assertOnlyReplacementDialog(d)
	if !d.has("立即更新") || !d.has("跳过此版本") || !d.has("稍后再说") {
		t.Fatal("replacement dialog is missing its actions")
	}
	waitForCachedAsset(t, s, d, repo)
	d.click("跳过此版本")
	d.repaint()
	if d.hasLabel("更新已就绪") {
		t.Fatal("replacement dialog should close after skipping")
	}
	if got := repo.values[settings.KeyUpdateSkipped]; got != "0.2.0" {
		t.Fatalf("skipped version = %q, want 0.2.0", got)
	}
}

func TestAutomaticCheckOnlyStaysSilent(t *testing.T) {
	s := newUpdateTestServer(t, "v0.2.0")
	m, d, repo, closeRepo := newUpdateModel(t, s, map[string]string{
		settings.KeyAutoDownload: "0",
	})
	defer closeRepo()
	m.StartUpdateCheck(true)
	waitForCheckRecord(d, repo)
	d.repaint()
	assertNoUpdateDialog(d)
	if _, err := os.Stat(cachedAssetPath(t, s)); !os.IsNotExist(err) {
		t.Fatal("automatic download is disabled but an asset was downloaded")
	}
}

func TestAutomaticDownloadWithoutInstallStaysSilent(t *testing.T) {
	s := newUpdateTestServer(t, "v0.2.0")
	m, d, repo, closeRepo := newUpdateModel(t, s, map[string]string{
		settings.KeyAutoInstall: "0",
	})
	defer closeRepo()
	m.StartUpdateCheck(true)
	waitForCachedAsset(t, s, d, repo)
	waitForCheckRecord(d, repo)
	d.repaint()
	assertNoUpdateDialog(d)
}
