// Command matrix is the Eisenhower Matrix task manager entry point.
package main

import (
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/riversoong/matrix/internal/mcp"
	"github.com/riversoong/matrix/internal/remind"
	"github.com/riversoong/matrix/internal/store"
	"github.com/riversoong/matrix/internal/ui"
	appversion "github.com/riversoong/matrix/internal/version"
)

// version mirrors viva.toml's app version.
const version = appversion.Version

const usage = `Matrix — Eisenhower Matrix task manager

Usage:
  matrix                            start the desktop application
  matrix mcp                        MCP server over stdio (newline-delimited JSON-RPC)
  matrix mcp-http [--allow-remote] [--local-token] [--token <token>] [addr]
                                    MCP server over HTTP (default 127.0.0.1:8765, loopback only;
                                    --allow-remote exposes LAN with a persistent random Bearer token;
                                    --local-token also requires the token on loopback)
  matrix -version                   print the version
  matrix -help                      print this help
`

func main() {
	if err := run(os.Args[1:]); err != nil {
		log.Fatal(err)
	}
}

func run(args []string) error {
	if len(args) > 0 {
		switch args[0] {
		case "-version", "--version", "version":
			fmt.Println(version)
			return nil
		case "-h", "-help", "--help", "help":
			fmt.Print(usage)
			return nil
		case "mcp", "mcp-http":
			return runMCP(args)
		default:
			fmt.Print(usage)
			return fmt.Errorf("unknown command: %s", args[0])
		}
	}
	return runGUI()
}

// openRepo opens the shared database, migrates a legacy file on first launch
// and expires tasks that have spent more than 30 days in the trash.
func openRepo() (store.Repository, error) {
	// The database lives under ~/.rskit/matrix alongside the other rskit tools,
	// so the data survives rebuilds and is shared by every copy of the app.
	dbPath, err := databasePath()
	if err != nil {
		return nil, err
	}
	if err := checkDatabaseFile(dbPath); err != nil {
		return nil, err
	}
	if err := migrateLegacyDatabase(dbPath); err != nil {
		log.Printf("warning: could not migrate the old database: %v", err)
	}
	repo, err := store.Open(dbPath)
	if err != nil {
		return nil, err
	}
	_, _ = repo.PurgeTrashBefore(time.Now().Add(-store.TrashRetention))
	return repo, nil
}

// runMCP serves the optional MCP interface: `mcp` speaks newline-delimited
// JSON-RPC on stdio, `mcp-http [addr]` serves Streamable HTTP on loopback.
type mcpHTTPOptions struct {
	allowRemote bool
	localToken  bool
	token       string
	addr        string
}

func parseMCPHTTPArgs(args []string) (mcpHTTPOptions, error) {
	var opts mcpHTTPOptions
	var positional []string
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--allow-remote":
			opts.allowRemote = true
		case "--local-token":
			opts.localToken = true
		case "--token":
			if i+1 >= len(args) {
				return opts, errors.New("--token needs a value")
			}
			i++
			opts.token = args[i]
		default:
			if strings.HasPrefix(args[i], "-") {
				return opts, fmt.Errorf("unknown flag: %s", args[i])
			}
			positional = append(positional, args[i])
		}
	}
	if len(positional) > 1 {
		return opts, errors.New("too many arguments")
	}
	opts.addr = "127.0.0.1:8765"
	if len(positional) == 1 {
		opts.addr = positional[0]
	}
	return opts, nil
}

func runMCP(args []string) error {
	cmd, rest := args[0], args[1:]
	if cmd == "mcp" {
		if len(rest) > 0 {
			return errors.New("mcp takes no arguments")
		}
		repo, err := openRepo()
		if err != nil {
			return err
		}
		defer func() { _ = repo.Close() }()
		return mcp.New(repo).ServeStdio(os.Stdin, os.Stdout)
	}
	opts, err := parseMCPHTTPArgs(rest)
	if err != nil {
		return err
	}
	if err := checkMCPBindAddr(opts.addr, opts.allowRemote); err != nil {
		return err
	}
	repo, err := openRepo()
	if err != nil {
		return err
	}
	defer func() { _ = repo.Close() }()
	token := strings.TrimSpace(opts.token)
	if token == "" {
		token = strings.TrimSpace(os.Getenv("MATRIX_MCP_TOKEN"))
	}
	if (opts.allowRemote || opts.localToken) && token == "" {
		token, err = mcp.LoadOrCreateToken(repo)
		if err != nil {
			return err
		}
	}
	stop, url, err := mcp.New(repo).StartHTTPWithOptions(mcp.HTTPOptions{
		Addr:              opts.addr,
		Token:             token,
		RequireLocalToken: opts.localToken,
	})
	if err != nil {
		return err
	}
	defer stop()
	logMCPListening(url, token)
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	<-sig
	return nil
}

// logMCPListening announces the endpoint without leaking its Bearer token.
func logMCPListening(url, token string) {
	if token != "" {
		log.Printf("MCP server listening on %s (Bearer token set, %d chars)", url, len(token))
	} else {
		log.Println("MCP server listening on", url)
	}
}

// checkMCPBindAddr keeps the unauthenticated MCP HTTP endpoint on loopback
// unless the user explicitly opts into exposing it on the network.
func checkMCPBindAddr(addr string, allowRemote bool) error {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("invalid MCP address %q: %w", addr, err)
	}
	ip := net.ParseIP(host)
	loopback := strings.EqualFold(host, "localhost") || (ip != nil && ip.IsLoopback())
	if !loopback && !allowRemote {
		return fmt.Errorf("refusing to expose unauthenticated MCP on non-loopback address %q (pass --allow-remote to override)", addr)
	}
	return nil
}

func runGUI() error {
	repo, err := openRepo()
	if err != nil {
		return err
	}
	defer func() { _ = repo.Close() }()
	m := ui.NewModel(repo)

	// Reminders run beside the UI and stop when the window closes. Wait for the
	// scheduler's current tick before repo.Close() runs (defers are LIFO).
	stop := make(chan struct{})
	done := make(chan struct{})
	s := remind.New(repo)
	go func() {
		defer close(done)
		s.Run(stop)
	}()
	defer func() {
		close(stop)
		<-done
	}()
	return ui.Run("Eisenhower Matrix", 1080, 720, m)
}

// within reports whether target is base itself or a descendant of base.
func within(base, target string) bool {
	rel, err := filepath.Rel(base, target)
	if err != nil || filepath.IsAbs(rel) || rel == ".." ||
		strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return false
	}
	return true
}

// resolveWithin resolves symlinks and verifies the result stays inside base.
func resolveWithin(base, path string) (string, error) {
	resolvedBase, err := filepath.EvalSymlinks(base)
	if err != nil {
		return "", err
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", err
	}
	if !within(resolvedBase, resolved) {
		return "", fmt.Errorf("refusing path outside %s: %s", resolvedBase, resolved)
	}
	return resolved, nil
}

// containedPath creates dir when needed and verifies its resolved location
// stays inside base (a symlinked component cannot redirect the database).
func containedPath(base, dir string) (string, error) {
	resolvedBase, err := filepath.EvalSymlinks(base)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	resolved, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return "", err
	}
	if !within(resolvedBase, resolved) {
		return "", fmt.Errorf("refusing database directory outside %s: %s", resolvedBase, resolved)
	}
	return resolved, nil
}

// databasePath returns the SQLite file location under ~/.rskit/matrix,
// creating its directory on the first run so a fresh install does not fail.
func databasePath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	dir, err := containedPath(home, filepath.Join(home, ".rskit", "matrix"))
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "matrix.db"), nil
}

// legacyDatabasePath returns the pre-.rskit SQLite file location.
func legacyDatabasePath() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "matrix", "matrix.db"), nil
}

// checkDatabaseFile rejects a symlinked database file so the app never follows
// a link out of its private data directory.
func checkDatabaseFile(path string) error {
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("refusing symlinked database file: %s", path)
	}
	return nil
}

// migrateLegacyDatabase copies a pre-.rskit database from the platform's user
// config directory into dst on first launch. The old file is left untouched so
// an interrupted migration cannot lose data; once dst exists nothing happens.
func migrateLegacyDatabase(dst string) error {
	if _, err := os.Stat(dst); err == nil {
		return nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return nil
	}
	src, err := legacyDatabasePath()
	if err != nil {
		return nil
	}
	resolvedSrc, err := resolveWithin(base, src)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	resolvedDir, err := resolveWithin(home, filepath.Dir(dst))
	if err != nil {
		return err
	}
	in, err := os.Open(resolvedSrc)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()

	out, err := os.CreateTemp(resolvedDir, "matrix-migrate-*.db")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(out.Name()) }() // no-op after the rename succeeds
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	return os.Rename(out.Name(), dst)
}
