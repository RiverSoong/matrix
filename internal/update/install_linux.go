//go:build linux

package update

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

// installLinux replaces a self-installed matrix binary with the one in the
// tar.gz archive and starts the new version. System-wide package installations
// are left to the package manager.
func installPlatform(opts InstallOptions, quit func()) error {
	if opts.Release.Asset.Format != "tar.gz" {
		return fmt.Errorf("update: Linux installs a tar.gz, not %q", opts.Release.Asset.Format)
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	resolved, err := filepath.EvalSymlinks(exe)
	if err != nil {
		return err
	}
	if resolved != exe || strings.HasPrefix(resolved, "/usr/") {
		return fmt.Errorf("%w: %s is owned by a package manager; use apt or your package manager to update", ErrManagedExternally, resolved)
	}

	staging, err := os.MkdirTemp("", ".matrix-update-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(staging) }()
	files, err := extractTarGz(opts.Artifact, staging)
	if err != nil {
		return err
	}
	var newBin string
	for _, f := range files {
		if filepath.Base(f) == "matrix" {
			newBin = f
			break
		}
	}
	if newBin == "" {
		return fmt.Errorf("%w: archive contains no matrix executable", ErrUnsafeArchive)
	}
	in, err := os.Open(newBin)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(resolved), ".matrix-bin-*")
	if err != nil {
		_ = in.Close()
		return fmt.Errorf("%w: cannot stage beside %s: %v", ErrNotWritable, resolved, err)
	}
	tmpName := tmp.Name()
	_, copyErr := io.Copy(tmp, in)
	closeInErr := in.Close()
	chmodErr := tmp.Chmod(0o755)
	closeTmpErr := tmp.Close()
	if copyErr != nil || closeInErr != nil || chmodErr != nil || closeTmpErr != nil {
		_ = os.Remove(tmpName)
		if copyErr != nil {
			return copyErr
		}
		if closeInErr != nil {
			return closeInErr
		}
		if chmodErr != nil {
			return chmodErr
		}
		return closeTmpErr
	}
	if err := os.Rename(tmpName, resolved); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("%w: replacing %s: %v", ErrNotWritable, resolved, err)
	}
	restart := exec.Command(resolved, os.Args[1:]...)
	restart.Stdin = nil
	restart.Stdout = io.Discard
	restart.Stderr = io.Discard
	restart.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := restart.Start(); err != nil {
		return fmt.Errorf("update: installed %s but could not relaunch: %w", resolved, err)
	}
	_ = restart.Process.Release()
	quit()
	return nil
}
