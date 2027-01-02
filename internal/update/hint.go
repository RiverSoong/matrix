package update

import (
	"os"
	"path/filepath"
	"strings"
)

// hintName holds a diagnostic left behind when an installer helper fails to
// replace the running app. The macOS Gatekeeper fallback command lives only in
// the README and release notes, never in the app UI.
const hintName = "update-hint.txt"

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
