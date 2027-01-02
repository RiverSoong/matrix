package ui

import (
	"net"
	"strings"
	"testing"

	"github.com/riversoong/matrix/internal/settings"
	"github.com/riversoong/matrix/internal/store"
)

func TestMCPApplyOnLocalTokenRemoteAndRotation(t *testing.T) {
	repo, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = repo.Close() }()
	m := NewModel(repo)
	var applied []string
	m.onMCPApply = func() error {
		applied = append(applied, m.mcpRuntimeKey())
		return nil
	}

	m.mcpEnabled = true
	m.syncSettings()
	if len(applied) != 1 || applied[0] != "127.0.0.1:8765|0|" {
		t.Fatalf("initial apply = %v, want loopback without token", applied)
	}
	if tok := m.MCPToken(); tok != "" {
		t.Fatalf("default startup should not generate a token, got %q", tok)
	}

	// Turning on "require token for local access" generates and persists a token.
	m.mcpLocalToken = true
	m.syncSettings()
	tok := m.MCPToken()
	if len(tok) < 32 || len(applied) != 2 || applied[1] != "127.0.0.1:8765|1|"+tok {
		t.Fatalf("local token apply = %v, token=%q", applied, tok)
	}
	if v, err := repo.Setting(settings.KeyMCPLocalToken); err != nil || v != "1" {
		t.Fatalf("local token setting = %q, %v, want 1", v, err)
	}

	// Turning it back off stops requiring the token on loopback.
	m.mcpLocalToken = false
	m.syncSettings()
	if len(applied) != 3 || applied[2] != "127.0.0.1:8765|0|" {
		t.Fatalf("local token off apply = %v", applied)
	}

	m.mcpRemote = true
	m.syncSettings()
	if len(applied) != 4 || applied[3] != "0.0.0.0:8765|0|"+tok {
		t.Fatalf("LAN apply = %v, want the existing token %q", applied, tok)
	}

	if err := m.RegenerateMCPToken(); err != nil {
		t.Fatal(err)
	}
	m.syncSettings()
	if len(applied) != 5 || applied[4] == applied[3] || !strings.HasPrefix(applied[4], "0.0.0.0:8765|0|") {
		t.Fatalf("token rotation should re-apply the server: %v", applied)
	}
}

func TestLANIPv4AddrsExcludesVirtualRangesAndDuplicates(t *testing.T) {
	addrs := lanIPv4Addrs()
	seen := map[string]bool{}
	for _, a := range addrs {
		ip := net.ParseIP(a.ip)
		if a.iface == "" || ip == nil || ip.To4() == nil ||
			ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsUnspecified() {
			t.Fatalf("unexpected LAN address: %+v", a)
		}
		if seen[a.ip] {
			t.Fatalf("duplicate LAN address %q", a.ip)
		}
		seen[a.ip] = true
	}
}
