package update

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func digest(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

type testReleaseServer struct {
	srv     *httptest.Server
	payload []byte
	checks  string
	tag     string
	draft   bool
	pre     bool
	noSum   bool
}

func newTestReleaseServer(t *testing.T, tag string, payload []byte) *testReleaseServer {
	t.Helper()
	s := &testReleaseServer{
		payload: payload,
		tag:     tag,
		checks:  "some release notes\n",
	}
	s.srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/releases/latest":
			name := fmt.Sprintf("matrix-%s-%s-%s.tar.gz", strings.TrimPrefix(tag, "v"), runtime.GOOS, runtime.GOARCH)
			if runtime.GOOS == "darwin" {
				name = fmt.Sprintf("matrix-%s-darwin-arm64.dmg", strings.TrimPrefix(tag, "v"))
			}
			if runtime.GOOS == "windows" {
				name = fmt.Sprintf("matrix-%s-windows-amd64.zip", strings.TrimPrefix(tag, "v"))
			}
			assets := []githubAsset{}
			if !s.noSum {
				assets = append(assets, githubAsset{Name: "checksums.txt", BrowserDownloadURL: s.srv.URL + "/checksums.txt", Size: int64(len(s.checks))})
			}
			assets = append(assets, githubAsset{Name: name, BrowserDownloadURL: s.srv.URL + "/asset", Size: int64(len(payload))})
			_ = json.NewEncoder(w).Encode(githubRelease{
				TagName:    tag,
				Draft:      s.draft,
				Prerelease: s.pre,
				Assets:     assets,
			})
		case "/checksums.txt":
			_, _ = w.Write([]byte(s.checks))
		case "/asset":
			_, _ = w.Write(payload)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(s.srv.Close)
	return s
}

func (s *testReleaseServer) config() Config {
	return Config{
		APIURL:       s.srv.URL + "/releases/latest",
		HTTPClient:   s.srv.Client(),
		AllowedHosts: []string{"127.0.0.1"},
		Version:      "0.1.0",
		OS:           runtime.GOOS,
		Arch:         runtime.GOARCH,
	}
}

func (s *testReleaseServer) setChecksums(assetName, sum string) {
	if sum == "" {
		sum = digest(s.payload)
	}
	s.checks = fmt.Sprintf("%s  %s\n", sum, assetName)
}

func assetNameFor(tag string) string {
	ver := strings.TrimPrefix(tag, "v")
	switch runtime.GOOS {
	case "darwin":
		return fmt.Sprintf("matrix-%s-darwin-arm64.dmg", ver)
	case "windows":
		return fmt.Sprintf("matrix-%s-windows-amd64.zip", ver)
	default:
		return fmt.Sprintf("matrix-%s-%s-%s.tar.gz", ver, runtime.GOOS, runtime.GOARCH)
	}
}

func TestCompare(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"v0.1.0", "0.1.0", 0},
		{"0.2.0", "0.1.9", 1},
		{"0.1.0", "0.1.1", -1},
		{"1.0.0-rc.1", "1.0.0", -1},
		{"1.0.0", "1.0.0-rc.1", 1},
		{"1.0.0+build7", "1.0.0", 0},
	}
	for _, tc := range cases {
		got, err := Compare(tc.a, tc.b)
		if err != nil {
			t.Fatalf("Compare(%q, %q): %v", tc.a, tc.b, err)
		}
		if got != tc.want {
			t.Fatalf("Compare(%q, %q) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
	if _, err := Compare("0.1", "0.1.0"); err == nil {
		t.Fatal("expected error for incomplete version")
	}
}

func TestCheckUpToDateAndNewer(t *testing.T) {
	payload := []byte("installer-bytes")
	s := newTestReleaseServer(t, "v0.2.0", payload)
	s.setChecksums(assetNameFor("v0.2.0"), "")

	rel, err := Check(context.Background(), s.config())
	if err != nil {
		t.Fatal(err)
	}
	if rel == nil || rel.Version != "0.2.0" {
		t.Fatalf("Check = %+v, want version 0.2.0", rel)
	}
	if rel.Asset.SHA256 != digest(payload) || rel.Asset.Size != int64(len(payload)) {
		t.Fatalf("unexpected asset: %+v", rel.Asset)
	}
	if rel.Asset.Format != strings.TrimPrefix(filepath.Ext(assetNameFor("v0.2.0")), ".") && !strings.HasSuffix(assetNameFor("v0.2.0"), rel.Asset.Format) {
		t.Fatalf("unexpected format %q for %s", rel.Asset.Format, rel.Asset.Name)
	}

	upToDate := s.config()
	upToDate.Version = "0.2.0"
	rel, err = Check(context.Background(), upToDate)
	if err != nil || rel != nil {
		t.Fatalf("up-to-date Check = (%v, %v), want (nil, nil)", rel, err)
	}

	s.draft = true
	if rel, err := Check(context.Background(), s.config()); err != nil || rel != nil {
		t.Fatalf("draft release should be ignored, got (%v, %v)", rel, err)
	}
	s.draft = false
	s.pre = true
	if rel, err := Check(context.Background(), s.config()); err != nil || rel != nil {
		t.Fatalf("prerelease should be ignored, got (%v, %v)", rel, err)
	}
}

func TestCheckRejectsMissingChecksumOrUntrustedURL(t *testing.T) {
	payload := []byte("installer-bytes")
	s := newTestReleaseServer(t, "v0.2.0", payload)
	s.noSum = true
	if _, err := Check(context.Background(), s.config()); !errors.Is(err, ErrNoAsset) {
		t.Fatalf("missing checksums.txt error = %v, want ErrNoAsset", err)
	}

	s.noSum = false
	s.setChecksums(assetNameFor("v0.2.0"), "")
	cfg := s.config()
	cfg.AllowedHosts = []string{"api.github.com"}
	if _, err := Check(context.Background(), cfg); err == nil || !strings.Contains(err.Error(), "untrusted host") {
		t.Fatalf("untrusted host error = %v", err)
	}
	if _, err := validateURL("http://api.github.com/releases/latest", []string{"api.github.com"}); err == nil {
		t.Fatal("plaintext HTTP must be refused")
	}
}

func TestDownloadVerifiesSizeAndDigest(t *testing.T) {
	payload := []byte("verified-installer-content")
	s := newTestReleaseServer(t, "v0.2.0", payload)
	s.setChecksums(assetNameFor("v0.2.0"), "")
	rel, err := Check(context.Background(), s.config())
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	var last float32
	path, err := Download(context.Background(), rel, dir, func(done, total int64) {
		last = float32(done) / float32(total)
	})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, payload) {
		t.Fatalf("downloaded content = %q, %v", got, err)
	}
	if last != 1 {
		t.Fatalf("final progress = %v, want 1", last)
	}

	bad := *rel
	bad.Asset.SHA256 = digest([]byte("other"))
	if _, err := Download(context.Background(), &bad, dir, nil); !errors.Is(err, ErrChecksum) {
		t.Fatalf("bad checksum error = %v, want ErrChecksum", err)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Fatalf("failed download left files behind: %d", len(entries))
	}

	badURL := *rel
	badURL.Asset.URL = "http://" + strings.TrimPrefix(badURL.Asset.URL, "https://")
	if _, err := Download(context.Background(), &badURL, dir, nil); err == nil {
		t.Fatal("plaintext asset URL must be refused")
	}
}

func TestParseChecksums(t *testing.T) {
	sum := digest([]byte("x"))
	got, err := parseChecksums([]byte(fmt.Sprintf("%s *matrix-0.2.0-linux-amd64.tar.gz\n%s  checksums.txt\n", sum, sum)))
	if err != nil {
		t.Fatal(err)
	}
	if got["matrix-0.2.0-linux-amd64.tar.gz"] != sum {
		t.Fatalf("unexpected map: %v", got)
	}
	for _, bad := range []string{
		"deadbeef  matrix-0.2.0.tar.gz\n",
		fmt.Sprintf("%s  ../escape.tar.gz\n", sum),
		"not-a-hex-line\n",
	} {
		if _, err := parseChecksums([]byte(bad)); !errors.Is(err, ErrChecksum) {
			t.Fatalf("parseChecksums(%q) error = %v, want ErrChecksum", bad, err)
		}
	}
}

func TestSafeJoinAndExtractRejectTraversal(t *testing.T) {
	root := t.TempDir()
	for _, bad := range []string{"../escape", "/abs/path", `..\escape`, `C:\windows\system32`, "a:b"} {
		if _, err := safeJoin(root, bad); !errors.Is(err, ErrUnsafeArchive) {
			t.Fatalf("safeJoin(%q) error = %v, want ErrUnsafeArchive", bad, err)
		}
	}
	if got, err := safeJoin(root, "sub/matrix.exe"); err != nil || got != filepath.Join(root, "sub", "matrix.exe") {
		t.Fatalf("safeJoin = %q, %v", got, err)
	}

	// Zip with a zip-slip entry must be rejected without writing outside root.
	zipPath := filepath.Join(t.TempDir(), "bad.zip")
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, _ := zw.Create("../escaped.txt")
	_, _ = w.Write([]byte("bad"))
	_ = zw.Close()
	if err := os.WriteFile(zipPath, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := extractZip(zipPath, root); !errors.Is(err, ErrUnsafeArchive) {
		t.Fatalf("extractZip traversal error = %v, want ErrUnsafeArchive", err)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(root), "escaped.txt")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("zip slip wrote outside destination")
	}

	// Tar.gz with a link entry must be rejected.
	tarPath := filepath.Join(t.TempDir(), "bad.tar.gz")
	var tbuf bytes.Buffer
	gw := gzip.NewWriter(&tbuf)
	tw := tar.NewWriter(gw)
	_ = tw.WriteHeader(&tar.Header{Name: "link", Typeflag: tar.TypeSymlink, Linkname: "/etc/passwd"})
	_ = tw.Close()
	_ = gw.Close()
	if err := os.WriteFile(tarPath, tbuf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := extractTarGz(tarPath, root); !errors.Is(err, ErrUnsafeArchive) {
		t.Fatalf("extractTarGz symlink error = %v, want ErrUnsafeArchive", err)
	}
}

func TestVerifyArtifact(t *testing.T) {
	path := filepath.Join(t.TempDir(), "matrix.tar.gz")
	payload := []byte("archive")
	if err := os.WriteFile(path, payload, 0o644); err != nil {
		t.Fatal(err)
	}
	asset := Asset{Size: int64(len(payload)), SHA256: digest(payload)}
	if err := verifyArtifact(path, asset); err != nil {
		t.Fatal(err)
	}
	if err := verifyArtifact(path, Asset{Size: 3, SHA256: asset.SHA256}); !errors.Is(err, ErrChecksum) {
		t.Fatalf("size mismatch error = %v", err)
	}
	if err := verifyArtifact(path, Asset{Size: asset.Size, SHA256: digest([]byte("other"))}); !errors.Is(err, ErrChecksum) {
		t.Fatalf("digest mismatch error = %v", err)
	}
}

func TestInstallHintAndPendingHint(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	hint := InstallHint()
	if runtime.GOOS == "darwin" && !strings.Contains(hint, "sudo xattr -d com.apple.quarantine /Applications/Matrix.app") {
		t.Fatalf("macOS hint = %q", hint)
	}
	if runtime.GOOS != "darwin" && hint != "" {
		t.Fatalf("unexpected hint on %s: %q", runtime.GOOS, hint)
	}
	path := hintFilePath()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("sudo xattr -d com.apple.quarantine /Applications/Matrix.app\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := TakePendingHint(); !strings.Contains(got, "sudo xattr") {
		t.Fatalf("pending hint = %q", got)
	}
	if got := TakePendingHint(); got != "" {
		t.Fatalf("pending hint was not cleared: %q", got)
	}
}
