package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

const downloadTimeout = 5 * time.Minute

// Download streams the release asset into dir while hashing it. A partial,
// oversized or mismatched download is removed, and only a file whose size and
// SHA-256 match checksums.txt is kept. progress, when non-nil, is called on
// the caller's goroutine with the bytes received so far.
func Download(ctx context.Context, rel *Release, dir string, progress func(done, total int64)) (string, error) {
	if rel == nil {
		return "", fmt.Errorf("update: missing release")
	}
	a := rel.Asset
	if a.Size <= 0 || a.Size > maxAssetBytes {
		return "", fmt.Errorf("update: invalid asset size %d", a.Size)
	}
	if len(a.SHA256) != 64 {
		return "", fmt.Errorf("%w: missing digest for %s", ErrChecksum, a.Name)
	}
	if _, err := hex.DecodeString(a.SHA256); err != nil {
		return "", fmt.Errorf("%w: %v", ErrChecksum, err)
	}
	hosts := rel.Hosts
	if len(hosts) == 0 {
		hosts = Config{}.normalized().AllowedHosts
	}
	if _, err := validateURL(a.URL, hosts); err != nil {
		return "", err
	}
	name := baseName(a.Name)
	if name == "" || !strings.EqualFold(name, a.Name) {
		return "", fmt.Errorf("update: refusing asset name %q", a.Name)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}

	dlCtx, cancel := context.WithTimeout(ctx, downloadTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(dlCtx, http.MethodGet, a.URL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "Matrix-Updater/"+CurrentVersion())
	client := rel.httpClient
	if client == nil {
		client = &http.Client{}
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("downloading %s: %s", a.Name, resp.Status)
	}
	if resp.Request != nil && resp.Request.URL != nil {
		if _, err := validateURL(resp.Request.URL.String(), hosts); err != nil {
			return "", err
		}
	}

	tmp, err := os.CreateTemp(dir, ".matrix-update-*")
	if err != nil {
		return "", err
	}
	tmpName := tmp.Name()
	keep := false
	defer func() {
		_ = tmp.Close()
		if !keep {
			_ = os.Remove(tmpName)
		}
	}()

	hasher := sha256.New()
	writer := io.MultiWriter(tmp, hasher)
	if progress != nil {
		progress(0, a.Size)
	}
	counter := &countWriter{writer: writer, progress: progress, total: a.Size}
	written, err := io.Copy(counter, io.LimitReader(resp.Body, a.Size+1))
	if err != nil {
		return "", fmt.Errorf("reading %s: %w", a.Name, err)
	}
	if written != a.Size {
		return "", fmt.Errorf("update: %s is %d bytes, expected %d", a.Name, written, a.Size)
	}
	if err := tmp.Close(); err != nil {
		return "", err
	}
	sum := strings.ToLower(hex.EncodeToString(hasher.Sum(nil)))
	if sum != strings.ToLower(a.SHA256) {
		return "", fmt.Errorf("%w: %s has digest %s", ErrChecksum, a.Name, sum)
	}
	if err := os.Chmod(tmpName, 0o644); err != nil {
		return "", err
	}
	dst := filepath.Join(dir, name)
	if err := os.Rename(tmpName, dst); err != nil {
		return "", err
	}
	keep = true
	if progress != nil {
		progress(a.Size, a.Size)
	}
	return dst, nil
}

// CachedArtifact returns the path of a previously downloaded asset in dir when
// its size and SHA-256 still match rel.Asset, or "" when no usable cache exists.
// A corrupt or unsafe cache entry is removed.
func CachedArtifact(rel *Release, dir string) (string, error) {
	if rel == nil {
		return "", nil
	}
	name := baseName(rel.Asset.Name)
	if name == "" || !strings.EqualFold(name, rel.Asset.Name) {
		return "", fmt.Errorf("update: refusing asset name %q", rel.Asset.Name)
	}
	root := filepath.Clean(dir)
	path := filepath.Join(root, name)
	if filepath.Dir(path) != root {
		return "", fmt.Errorf("update: refusing cache path %q", path)
	}
	if err := verifyArtifact(path, rel.Asset); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", nil
		}
		_ = os.Remove(path)
		return "", nil
	}
	return path, nil
}

type countWriter struct {
	writer   io.Writer
	done     int64
	total    int64
	progress func(done, total int64)
}

func (w *countWriter) Write(p []byte) (int, error) {
	n, err := w.writer.Write(p)
	w.done += int64(n)
	if w.progress != nil {
		w.progress(w.done, w.total)
	}
	return n, err
}

// baseName reduces a download or archive entry to a single safe file name.
// Backslashes are treated as separators so Windows paths cannot slip through on
// Unix hosts, and reserved characters are rejected for Windows extraction too.
func baseName(name string) string {
	if name == "" || strings.ContainsAny(name, "\x00:*?\"<>|") {
		return ""
	}
	clean := strings.ReplaceAll(name, "\\", "/")
	if strings.HasPrefix(clean, "/") || strings.Contains(clean, "://") {
		return ""
	}
	base := path.Base(clean)
	if base == "" || base == "." || base == ".." || strings.Contains(base, "/") {
		return ""
	}
	return base
}
