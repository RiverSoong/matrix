package version_test

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/riversoong/matrix/internal/version"
)

// TestVersionMatchesVivaTOML prevents release drift between the CLI/MCP
// version and the packaged app version.
func TestVersionMatchesVivaTOML(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "viva.toml"))
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(?m)^\s*version\s*=\s*"([^"]+)"`).FindSubmatch(data)
	if len(m) != 2 {
		t.Fatal("viva.toml has no version field")
	}
	if got, want := version.Version, string(m[1]); got != want {
		t.Fatalf("version.Version = %q, viva.toml = %q", got, want)
	}
}
