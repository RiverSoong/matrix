package update

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// hintName holds a manual instruction left behind when an installer helper
// could not clear a platform protection (such as macOS Gatekeeper quarantine).
const hintName = "update-hint.txt"

// InstallHint returns the manual command a user can run if macOS blocks the
// newly installed app. It is empty on platforms that need no extra step.
func InstallHint() string {
	if runtime.GOOS != "darwin" {
		return ""
	}
	bundle, err := installedBundlePath()
	if err != nil || bundle == "" {
		bundle = "/Applications/Matrix.app"
	}
	return "sudo xattr -d com.apple.quarantine " + bundle
}

func hintFilePath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".rskit", "matrix", hintName)
}

// TakePendingHint reads and clears any instruction left by the last update
// helper, so the UI can show it once on the next launch.
func TakePendingHint() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	path := filepath.Join(home, ".rskit", "matrix", hintName)
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	_ = os.Remove(path)
	return strings.TrimSpace(string(data))
}
