//go:build darwin

package update

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

const helperWaitSeconds = 60

// installDarwin stages the new .app beside the running bundle, then starts a
// detached helper that waits for this process to exit, swaps the bundles,
// clears Gatekeeper quarantine and relaunches the app.
func installPlatform(opts InstallOptions, quit func()) error {
	format := opts.Release.Asset.Format
	if format != "dmg" && format != "zip" {
		return fmt.Errorf("update: macOS installs a dmg or zip, not %q", format)
	}
	target, err := installedBundlePath()
	if err != nil {
		return err
	}
	if strings.Contains(target, "/AppTranslocation/") {
		return fmt.Errorf("%w: move Matrix.app to /Applications and try again", ErrNotWritable)
	}

	staging, err := os.MkdirTemp(filepath.Dir(target), ".matrix-update-")
	if err != nil {
		return fmt.Errorf("%w: cannot stage beside %s: %v", ErrNotWritable, target, err)
	}
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.RemoveAll(staging)
		}
	}()

	var staged string
	mount := ""
	if format == "dmg" {
		// Clearing the downloaded image's quarantine avoids a Gatekeeper prompt
		// when hdiutil mounts it; failure is non-fatal.
		_ = exec.Command("xattr", "-d", "com.apple.quarantine", opts.Artifact).Run()
		mount, err = attachDMG(opts.Artifact)
		if err != nil {
			return err
		}
		defer func() {
			if mount != "" {
				_ = detachDMG(mount)
			}
		}()
		src, err := findAppBundle(mount)
		if err != nil {
			return err
		}
		staged = filepath.Join(staging, "Matrix.app")
		if out, err := exec.Command("ditto", "--noextattr", src, staged).CombinedOutput(); err != nil {
			return fmt.Errorf("update: copying new app: %v: %s", err, strings.TrimSpace(string(out)))
		}
		if err := detachDMG(mount); err == nil {
			mount = ""
		}
	} else {
		if _, err := extractZip(opts.Artifact, staging); err != nil {
			return err
		}
		staged, err = findAppBundle(staging)
		if err != nil {
			return err
		}
	}

	if err := verifyBundle(staged, opts.Release.Version); err != nil {
		return err
	}
	// Clear quarantine before the swap too: ditto --noextattr avoids copying
	// attributes, and this covers any that remain. Failure is non-fatal; the
	// helper retries on the installed bundle and leaves a manual hint.
	_ = exec.Command("xattr", "-dr", "com.apple.quarantine", staged).Run()

	backup := filepath.Join(filepath.Dir(target), ".matrix-update-old-"+fmt.Sprint(os.Getpid()))
	hint := hintFilePath()
	script := darwinHelperScript(os.Getpid(), target, staged, backup, hint, staging)
	scriptPath := filepath.Join(staging, "install.sh")
	if err := os.WriteFile(scriptPath, []byte(script), 0o700); err != nil {
		return err
	}
	cmd := exec.Command("/bin/sh", scriptPath)
	cmd.Dir = "/"
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("update: starting replacement helper: %w", err)
	}
	_ = cmd.Process.Release()
	cleanup = false
	quit()
	return nil
}

// installedBundlePath returns the running .app bundle, or /Applications/Matrix.app
// when the executable is not launched from a bundle.
func installedBundlePath() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	resolved, err := filepath.EvalSymlinks(exe)
	if err != nil {
		return "", err
	}
	for p := resolved; ; p = filepath.Dir(p) {
		if strings.HasSuffix(p, ".app") && isAppBundle(p) {
			return p, nil
		}
		parent := filepath.Dir(p)
		if parent == p {
			break
		}
	}
	const fallback = "/Applications/Matrix.app"
	if isAppBundle(fallback) {
		return fallback, nil
	}
	return "", fmt.Errorf("%w: Matrix.app not found in /Applications", ErrNotWritable)
}

func isAppBundle(p string) bool {
	info, err := os.Stat(filepath.Join(p, "Contents", "MacOS"))
	return err == nil && info.IsDir()
}

// attachDMG mounts the disk image without a Finder window and returns its
// /Volumes/... mount point.
func attachDMG(image string) (string, error) {
	out, err := exec.Command("hdiutil", "attach", "-nobrowse", "-noautoopen", image).Output()
	if err != nil {
		return "", fmt.Errorf("update: mounting %s: %w", filepath.Base(image), err)
	}
	for _, line := range strings.Split(string(out), "\n") {
		fields := strings.Split(line, "\t")
		if len(fields) < 3 {
			continue
		}
		mount := strings.TrimSpace(fields[len(fields)-1])
		if strings.HasPrefix(mount, "/Volumes/") {
			return mount, nil
		}
	}
	return "", fmt.Errorf("update: could not locate mount point for %s", filepath.Base(image))
}

func detachDMG(mount string) error {
	if !strings.HasPrefix(mount, "/Volumes/") {
		return fmt.Errorf("update: refusing to detach %q", mount)
	}
	return exec.Command("hdiutil", "detach", mount).Run()
}

func findAppBundle(dir string) (string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}
	var found string
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".app") {
			continue
		}
		p := filepath.Join(dir, e.Name())
		if !isAppBundle(p) {
			continue
		}
		if found != "" {
			return "", fmt.Errorf("%w: archive holds multiple app bundles", ErrUnsafeArchive)
		}
		found = p
	}
	if found == "" {
		return "", fmt.Errorf("%w: archive holds no Matrix.app bundle", ErrUnsafeArchive)
	}
	return found, nil
}

// verifyBundle checks the staged app's identifier and version before anything
// on disk is replaced.
func verifyBundle(app, version string) error {
	plist := filepath.Join(app, "Contents", "Info.plist")
	id, err := plistValue(plist, "CFBundleIdentifier")
	if err != nil {
		return err
	}
	if id != AppBundleID {
		return fmt.Errorf("%w: archive bundle id is %q, expected %q", ErrUnsafeArchive, id, AppBundleID)
	}
	got, err := plistValue(plist, "CFBundleShortVersionString")
	if err != nil {
		return err
	}
	if got != version {
		return fmt.Errorf("%w: archive version is %q, expected %q", ErrUnsafeArchive, got, version)
	}
	return nil
}

func plistValue(plist, key string) (string, error) {
	out, err := exec.Command("plutil", "-extract", key, "raw", "-o", "-", plist).Output()
	if err != nil {
		return "", fmt.Errorf("update: reading %s from Info.plist: %w", key, err)
	}
	return strings.TrimSpace(string(out)), nil
}

// shellQuote quotes a path for /bin/sh so helper scripts cannot be injected.
func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'"
}

func darwinHelperScript(pid int, target, staged, backup, hint, staging string) string {
	var b strings.Builder
	b.WriteString("#!/bin/sh\n")
	fmt.Fprintf(&b, "pid=%d\n", pid)
	fmt.Fprintf(&b, "target=%s\n", shellQuote(target))
	fmt.Fprintf(&b, "staged=%s\n", shellQuote(staged))
	fmt.Fprintf(&b, "backup=%s\n", shellQuote(backup))
	fmt.Fprintf(&b, "hint=%s\n", shellQuote(hint))
	fmt.Fprintf(&b, "staging=%s\n", shellQuote(staging))
	fmt.Fprintf(&b, "i=0\nwhile kill -0 \"$pid\" 2>/dev/null; do\n  i=$((i+1))\n  if [ \"$i\" -ge %d ]; then exit 0; fi\n  sleep 0.2\ndone\n", helperWaitSeconds*5)
	b.WriteString("rm -rf \"$backup\"\n")
	b.WriteString("if [ -e \"$target\" ]; then mv \"$target\" \"$backup\" || exit 1; fi\n")
	b.WriteString("if mv \"$staged\" \"$target\"; then\n")
	b.WriteString("  if ! xattr -dr com.apple.quarantine \"$target\" 2>/dev/null; then\n")
	fmt.Fprintf(&b, "    if [ -n \"%s\" ]; then printf '%%s\\n' \"sudo xattr -d com.apple.quarantine %s\" > \"$hint\" 2>/dev/null || true; fi\n", shellQuote(hint), shellQuote(target))
	b.WriteString("  fi\n")
	b.WriteString("  rm -rf \"$backup\"\n")
	b.WriteString("  open \"$target\" 2>/dev/null || true\n")
	b.WriteString("else\n")
	b.WriteString("  if [ -e \"$backup\" ]; then mv \"$backup\" \"$target\" || true; fi\n")
	fmt.Fprintf(&b, "  if [ -n \"%s\" ]; then printf 'update: failed to replace %s\\n' > \"$hint\" 2>/dev/null || true; fi\n", shellQuote(hint), shellQuote(target))
	b.WriteString("fi\n")
	b.WriteString("rm -rf \"$staging\"\n")
	return b.String()
}
