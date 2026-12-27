package update

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// InstallOptions describes a verified download ready to install.
type InstallOptions struct {
	Artifact string
	Release  *Release
}

// Install replaces the running application with the verified artifact and
// calls quit once the replacement is under way. Any validation failure leaves
// the installation untouched and does not call quit.
func Install(opts InstallOptions, quit func()) error {
	if quit == nil {
		return errors.New("update: install needs a quit function")
	}
	if opts.Release == nil {
		return errors.New("update: install needs the release")
	}
	if err := verifyArtifact(opts.Artifact, opts.Release.Asset); err != nil {
		return err
	}
	return installPlatform(opts, quit)
}

func verifyArtifact(path string, asset Asset) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return fmt.Errorf("%w: %s is not a regular file", ErrUnsafeArchive, path)
	}
	if asset.Size > 0 && info.Size() != asset.Size {
		return fmt.Errorf("%w: %s is %d bytes, expected %d", ErrChecksum, path, info.Size(), asset.Size)
	}
	if len(asset.SHA256) == 64 {
		sum, err := fileSHA256(path)
		if err != nil {
			return err
		}
		if sum != strings.ToLower(asset.SHA256) {
			return fmt.Errorf("%w: %s has digest %s", ErrChecksum, path, sum)
		}
	}
	return nil
}

func fileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// safeJoin resolves an archive entry inside root, refusing absolute paths,
// parent traversal, Windows drive letters and Windows-reserved characters.
func safeJoin(root, name string) (string, error) {
	if name == "" || strings.ContainsAny(name, "\x00:*?\"<>|") {
		return "", fmt.Errorf("%w: invalid entry %q", ErrUnsafeArchive, name)
	}
	clean := strings.ReplaceAll(name, "\\", "/")
	if strings.HasPrefix(clean, "/") || (len(clean) > 1 && clean[1] == ':') {
		return "", fmt.Errorf("%w: absolute entry %q", ErrUnsafeArchive, name)
	}
	for _, part := range strings.Split(clean, "/") {
		if part == ".." {
			return "", fmt.Errorf("%w: traversing entry %q", ErrUnsafeArchive, name)
		}
	}
	dst := filepath.Join(root, filepath.FromSlash(clean))
	rel, err := filepath.Rel(root, dst)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", fmt.Errorf("%w: entry escapes target %q", ErrUnsafeArchive, name)
	}
	return dst, nil
}

// extractZip unpacks a zip archive into dir, rejecting symlinks, traversal and
// decompression bombs. It returns the paths of regular files it wrote.
func extractZip(archive, dir string) ([]string, error) {
	r, err := zip.OpenReader(archive)
	if err != nil {
		return nil, err
	}
	defer func() { _ = r.Close() }()
	var files []string
	var total int64
	for _, entry := range r.File {
		if entry.Mode()&os.ModeSymlink != 0 || (entry.Mode()&os.ModeType != 0 && !entry.FileInfo().IsDir()) {
			return nil, fmt.Errorf("%w: unsupported entry %q", ErrUnsafeArchive, entry.Name)
		}
		dst, err := safeJoin(dir, entry.Name)
		if err != nil {
			return nil, err
		}
		if entry.FileInfo().IsDir() {
			if err := os.MkdirAll(dst, 0o755); err != nil {
				return nil, err
			}
			continue
		}
		if len(files) >= maxExtractFiles || entry.UncompressedSize64 > uint64(maxExtractSize-total) {
			return nil, fmt.Errorf("%w: archive too large", ErrUnsafeArchive)
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return nil, err
		}
		in, err := entry.Open()
		if err != nil {
			return nil, err
		}
		out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o755)
		if err != nil {
			_ = in.Close()
			return nil, err
		}
		n, copyErr := io.Copy(out, io.LimitReader(in, maxExtractSize-total+1))
		closeInErr := in.Close()
		closeOutErr := out.Close()
		if copyErr != nil {
			return nil, copyErr
		}
		if closeInErr != nil {
			return nil, closeInErr
		}
		if closeOutErr != nil {
			return nil, closeOutErr
		}
		total += n
		if total > maxExtractSize {
			return nil, fmt.Errorf("%w: archive too large", ErrUnsafeArchive)
		}
		files = append(files, dst)
	}
	return files, nil
}

// extractTarGz unpacks a tar.gz archive into dir with the same safety checks
// as extractZip.
func extractTarGz(archive, dir string) ([]string, error) {
	f, err := os.Open(archive)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return nil, err
	}
	defer func() { _ = gz.Close() }()
	tr := tar.NewReader(gz)
	var files []string
	var total int64
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		switch hdr.Typeflag {
		case tar.TypeDir:
			dst, err := safeJoin(dir, hdr.Name)
			if err != nil {
				return nil, err
			}
			if err := os.MkdirAll(dst, 0o755); err != nil {
				return nil, err
			}
			continue
		case tar.TypeReg:
		default:
			return nil, fmt.Errorf("%w: unsupported entry %q", ErrUnsafeArchive, hdr.Name)
		}
		dst, err := safeJoin(dir, hdr.Name)
		if err != nil {
			return nil, err
		}
		if len(files) >= maxExtractFiles || hdr.Size < 0 || hdr.Size > maxExtractSize-total {
			return nil, fmt.Errorf("%w: archive too large", ErrUnsafeArchive)
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return nil, err
		}
		out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o755)
		if err != nil {
			return nil, err
		}
		n, copyErr := io.Copy(out, io.LimitReader(tr, maxExtractSize-total+1))
		closeErr := out.Close()
		if copyErr != nil {
			return nil, copyErr
		}
		if closeErr != nil {
			return nil, closeErr
		}
		total += n
		if total > maxExtractSize {
			return nil, fmt.Errorf("%w: archive too large", ErrUnsafeArchive)
		}
		files = append(files, dst)
	}
	return files, nil
}

// shellQuote quotes a path for /bin/sh so helper scripts cannot be injected.
func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'"
}
