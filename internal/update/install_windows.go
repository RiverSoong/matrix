//go:build windows

package update

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
)

// installWindows extracts the new matrix.exe beside the running one and starts
// a detached helper that waits for this process to exit, replaces the binary
// and relaunches it.
func installPlatform(opts InstallOptions, quit func()) error {
	if opts.Release.Asset.Format != "zip" {
		return fmt.Errorf("update: Windows installs a zip, not %q", opts.Release.Asset.Format)
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	exe, err = filepath.Abs(exe)
	if err != nil {
		return err
	}
	staging, err := os.MkdirTemp(filepath.Dir(exe), ".matrix-update-")
	if err != nil {
		return fmt.Errorf("%w: cannot stage beside %s: %v", ErrNotWritable, exe, err)
	}
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.RemoveAll(staging)
		}
	}()

	files, err := extractZip(opts.Artifact, staging)
	if err != nil {
		return err
	}
	var newExe string
	for _, f := range files {
		if !strings.EqualFold(filepath.Base(f), "matrix.exe") {
			continue
		}
		newExe = f
		break
	}
	if newExe == "" {
		return fmt.Errorf("%w: zip contains no matrix.exe", ErrUnsafeArchive)
	}

	backup := exe + ".old"
	hint := hintFilePath()
	script := windowsHelperScript(os.Getpid(), exe, newExe, backup, hint, staging)
	scriptPath := filepath.Join(staging, "install.ps1")
	if err := os.WriteFile(scriptPath, []byte(script), 0o600); err != nil {
		return err
	}
	cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-File", scriptPath)
	cmd.Dir = filepath.Dir(exe)
	cmd.SysProcAttr = &windows.SysProcAttr{
		CreationFlags: windows.DETACHED_PROCESS | windows.CREATE_NEW_PROCESS_GROUP,
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("update: starting replacement helper: %w", err)
	}
	_ = cmd.Process.Release()
	cleanup = false
	quit()
	return nil
}

func psQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

func windowsHelperScript(pid int, target, newExe, backup, hint, staging string) string {
	var b strings.Builder
	b.WriteString("$ErrorActionPreference = 'Stop'\n")
	fmt.Fprintf(&b, "$waitPid = %d\n", pid)
	fmt.Fprintf(&b, "$target = %s\n", psQuote(target))
	fmt.Fprintf(&b, "$newExe = %s\n", psQuote(newExe))
	fmt.Fprintf(&b, "$backup = %s\n", psQuote(backup))
	fmt.Fprintf(&b, "$hint = %s\n", psQuote(hint))
	fmt.Fprintf(&b, "$staging = %s\n", psQuote(staging))
	b.WriteString("for ($i = 0; $i -lt 300; $i++) {\n")
	b.WriteString("  if (-not (Get-Process -Id $waitPid -ErrorAction SilentlyContinue)) { break }\n")
	b.WriteString("  Start-Sleep -Milliseconds 200\n}\n")
	b.WriteString("try {\n")
	b.WriteString("  Unblock-File -Path $newExe -ErrorAction SilentlyContinue\n")
	b.WriteString("  if (Test-Path -LiteralPath $target) { Move-Item -LiteralPath $target -Destination $backup -Force }\n")
	b.WriteString("  Move-Item -LiteralPath $newExe -Destination $target -Force\n")
	b.WriteString("  Start-Process -FilePath $target\n")
	b.WriteString("  if (Test-Path -LiteralPath $backup) { Remove-Item -LiteralPath $backup -Force }\n")
	b.WriteString("} catch {\n")
	b.WriteString("  if ((Test-Path -LiteralPath $backup) -and -not (Test-Path -LiteralPath $target)) { Move-Item -LiteralPath $backup -Destination $target -Force }\n")
	b.WriteString("  if ($hint) { Set-Content -LiteralPath $hint -Value ('update: ' + $_.Exception.Message) -ErrorAction SilentlyContinue }\n")
	b.WriteString("}\n")
	b.WriteString("Remove-Item -LiteralPath $staging -Recurse -Force -ErrorAction SilentlyContinue\n")
	return b.String()
}
