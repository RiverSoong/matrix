package main

import (
	"bytes"
	"database/sql"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/riversoong/matrix/internal/model"
	"github.com/riversoong/matrix/internal/store"
	_ "modernc.org/sqlite"
)

// setTestHome isolates every platform's home/config lookup inside home. On
// Windows os.UserHomeDir reads USERPROFILE and os.UserConfigDir reads APPDATA,
// ignoring HOME and XDG_CONFIG_HOME.
func setTestHome(t *testing.T, home string) {
	t.Helper()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("APPDATA", filepath.Join(home, "AppData", "Roaming"))
	t.Setenv("LOCALAPPDATA", filepath.Join(home, "AppData", "Local"))
}

func TestDatabasePathAndLegacyMigration(t *testing.T) {
	home := t.TempDir()
	setTestHome(t, home)

	dst, err := databasePath()
	if err != nil {
		t.Fatal(err)
	}
	resolvedHome, err := filepath.EvalSymlinks(home)
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(resolvedHome, ".rskit", "matrix", "matrix.db"); dst != want {
		t.Fatalf("databasePath = %q, want %q", dst, want)
	}

	// Seed a legacy database at the platform config path.
	legacy, err := legacyDatabasePath()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(legacy), 0o755); err != nil {
		t.Fatal(err)
	}
	old, err := store.Open(legacy)
	if err != nil {
		t.Fatal(err)
	}
	task := model.Task{Title: "Legacy task", Quadrant: model.Q1}
	if err := old.Create(&task); err != nil {
		t.Fatal(err)
	}
	_ = old.Close()

	if err := migrateLegacyDatabase(dst); err != nil {
		t.Fatal(err)
	}
	migrated, err := store.Open(dst)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = migrated.Close() }()
	all, err := migrated.All()
	if err != nil || len(all) != 1 || all[0].Title != "Legacy task" {
		t.Fatalf("migrated tasks = %+v, %v; want the legacy task", all, err)
	}
	// The old file is kept as a safety net.
	if _, err := os.Stat(legacy); err != nil {
		t.Fatalf("legacy database was removed: %v", err)
	}

	// Once the new database exists, migration is a no-op.
	if err := os.WriteFile(dst, []byte("unchanged"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := migrateLegacyDatabase(dst); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(dst)
	if err != nil || string(data) != "unchanged" {
		t.Fatalf("existing database was overwritten: %q, %v", data, err)
	}
}

func TestDatabasePathRejectsSymlinkEscape(t *testing.T) {
	home := t.TempDir()
	outside := t.TempDir()
	setTestHome(t, home)
	if err := os.MkdirAll(filepath.Join(home, ".rskit"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(home, ".rskit", "matrix")); err != nil {
		t.Fatal(err)
	}
	if _, err := databasePath(); err == nil {
		t.Fatal("symlinked matrix directory should be rejected")
	}
	if err := os.Remove(filepath.Join(home, ".rskit", "matrix")); err != nil {
		t.Fatal(err)
	}
	if _, err := databasePath(); err != nil {
		t.Fatal(err)
	}
	dst, err := databasePath()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, "matrix.db"), dst); err != nil {
		t.Fatal(err)
	}
	if err := checkDatabaseFile(dst); err == nil {
		t.Fatal("symlinked database file should be rejected")
	}
}

func TestCLIVersionAndHelp(t *testing.T) {
	for _, args := range [][]string{{"-version"}, {"-help"}} {
		r, w, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		old := os.Stdout
		os.Stdout = w
		err = run(args)
		_ = w.Close()
		os.Stdout = old
		if err != nil {
			t.Fatalf("run(%v) = %v", args, err)
		}
		out, err := io.ReadAll(r)
		_ = r.Close()
		if err != nil || len(out) == 0 {
			t.Fatalf("run(%v) printed nothing: %q %v", args, out, err)
		}
	}
	if err := run([]string{"unknown"}); err == nil {
		t.Fatal("unknown command should return an error")
	}
}

func TestMCPBindAddrRequiresLoopback(t *testing.T) {
	for _, addr := range []string{"127.0.0.1:8765", "[::1]:8765", "localhost:8765"} {
		if err := checkMCPBindAddr(addr, false); err != nil {
			t.Fatalf("checkMCPBindAddr(%q, false) = %v, want nil", addr, err)
		}
	}
	for _, addr := range []string{"0.0.0.0:8765", ":8765", "192.168.1.10:8765", "not-an-addr"} {
		if err := checkMCPBindAddr(addr, false); err == nil {
			t.Fatalf("checkMCPBindAddr(%q, false) = nil, want error", addr)
		}
	}
	if err := checkMCPBindAddr("0.0.0.0:8765", true); err != nil {
		t.Fatalf("checkMCPBindAddr with --allow-remote = %v, want nil", err)
	}
}

func TestParseMCPHTTPArgs(t *testing.T) {
	cases := []struct {
		args []string
		want mcpHTTPOptions
	}{
		{nil, mcpHTTPOptions{addr: "127.0.0.1:8765"}},
		{[]string{"--allow-remote", "0.0.0.0:9000"}, mcpHTTPOptions{allowRemote: true, addr: "0.0.0.0:9000"}},
		{[]string{"127.0.0.1:9000", "--token", "abc"}, mcpHTTPOptions{token: "abc", addr: "127.0.0.1:9000"}},
		{[]string{"--token", "abc", "--allow-remote"}, mcpHTTPOptions{allowRemote: true, token: "abc", addr: "127.0.0.1:8765"}},
		{[]string{"--local-token", "127.0.0.1:9000"}, mcpHTTPOptions{localToken: true, addr: "127.0.0.1:9000"}},
	}
	for _, tc := range cases {
		got, err := parseMCPHTTPArgs(tc.args)
		if err != nil || got != tc.want {
			t.Fatalf("parseMCPHTTPArgs(%v) = %+v, %v; want %+v", tc.args, got, err, tc.want)
		}
	}
	for _, args := range [][]string{{"--token"}, {"a", "b"}, {"--unknown"}} {
		if _, err := parseMCPHTTPArgs(args); err == nil {
			t.Fatalf("parseMCPHTTPArgs(%v) = nil, want error", args)
		}
	}
}

func TestMCPStartupLogHidesToken(t *testing.T) {
	token := "super-secret-bearer-token-0123456789"
	var buf bytes.Buffer
	old := log.Writer()
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(old) })

	logMCPListening("http://192.168.1.10:8765/mcp", token)
	out := buf.String()
	if strings.Contains(out, token) {
		t.Fatalf("startup log leaked the Bearer token: %q", out)
	}
	if !strings.Contains(out, "Bearer token set") {
		t.Fatalf("startup log lost token state: %q", out)
	}
}

func TestLogMCPListeningWithoutToken(t *testing.T) {
	var buf bytes.Buffer
	old := log.Writer()
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(old) })

	logMCPListening("http://127.0.0.1:8765/mcp", "")
	if !strings.Contains(buf.String(), "http://127.0.0.1:8765/mcp") {
		t.Fatalf("startup log = %q", buf.String())
	}
}

func TestOpenRepoAndTrashExpiry(t *testing.T) {
	home := t.TempDir()
	setTestHome(t, home)

	dbPath, err := databasePath()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o700); err != nil {
		t.Fatal(err)
	}
	seed, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	expired := &model.Task{Title: "old trash", Quadrant: model.Q1}
	if err := seed.Create(expired); err != nil {
		t.Fatal(err)
	}
	if err := seed.Delete(expired.ID); err != nil {
		t.Fatal(err)
	}
	_ = seed.Close()
	// Move the deletion timestamp past the 30-day retention window.
	oldDeleted := time.Now().Add(-store.TrashRetention - time.Hour).UTC().Format("2006-01-02T15:04:05.000000000Z")
	raw, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := raw.Exec(`UPDATE tasks SET deleted_at = ? WHERE id = ?`, oldDeleted, expired.ID); err != nil {
		t.Fatal(err)
	}
	_ = raw.Close()

	repo, err := openRepo()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = repo.Close() }()
	trash, err := repo.Trash()
	if err != nil {
		t.Fatal(err)
	}
	if len(trash) != 0 {
		t.Fatalf("openRepo did not expire old trash: %+v", trash)
	}
}

func TestRunMCPStdio(t *testing.T) {
	home := t.TempDir()
	setTestHome(t, home)

	inR, inW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	outR, outW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	req := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}` + "\n"
	if _, err := inW.WriteString(req); err != nil {
		t.Fatal(err)
	}
	_ = inW.Close()

	oldIn, oldOut := os.Stdin, os.Stdout
	os.Stdin, os.Stdout = inR, outW
	t.Cleanup(func() {
		os.Stdin, os.Stdout = oldIn, oldOut
		_ = inR.Close()
		_ = outR.Close()
	})
	runErr := run([]string{"mcp"})
	_ = outW.Close()
	out, err := io.ReadAll(outR)
	if runErr != nil || err != nil {
		t.Fatalf("run(mcp) = %v, read = %v", runErr, err)
	}
	if !strings.Contains(string(out), `"protocolVersion":"2025-06-18"`) {
		t.Fatalf("mcp stdio output = %q", out)
	}
}

func TestRunMCPHTTPRejectsRemoteWithoutFlag(t *testing.T) {
	if err := run([]string{"mcp-http", "0.0.0.0:9000"}); err == nil {
		t.Fatal("mcp-http on non-loopback without --allow-remote should fail")
	}
}

func TestPathContainment(t *testing.T) {
	base := t.TempDir()
	resolvedBase, err := filepath.EvalSymlinks(base)
	if err != nil {
		t.Fatal(err)
	}
	inside := filepath.Join(base, "nested", "db")
	got, err := containedPath(base, inside)
	if err != nil {
		t.Fatal(err)
	}
	if !within(resolvedBase, got) {
		t.Fatalf("containedPath = %q, outside %q", got, resolvedBase)
	}
	outside := t.TempDir()
	if within(resolvedBase, outside) || within(resolvedBase, filepath.Join(resolvedBase, "..", "elsewhere")) {
		t.Fatal("within accepted an outside path")
	}
	escape := filepath.Join(base, "escape")
	if err := os.Symlink(outside, escape); err != nil {
		t.Fatal(err)
	}
	if _, err := resolveWithin(base, escape); err == nil {
		t.Fatal("resolveWithin accepted a symlink escape")
	}
}
