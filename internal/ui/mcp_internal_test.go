package ui

import (
	"net"
	"strings"
	"testing"

	"github.com/riversoong/matrix/internal/store"
)

func TestMCPApplyOnRemoteAndTokenChange(t *testing.T) {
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
	if len(applied) != 1 || applied[0] != "127.0.0.1:8765|" {
		t.Fatalf("initial apply = %v, want loopback without token", applied)
	}

	m.mcpRemote = true
	m.syncSettings()
	if len(applied) != 2 {
		t.Fatalf("remote toggle should re-apply the server: %v", applied)
	}
	if tok := m.MCPToken(); len(tok) < 32 || !strings.HasPrefix(applied[1], "0.0.0.0:8765|"+tok) {
		t.Fatalf("LAN apply did not include the generated token: %q", applied[1])
	}

	if err := m.RegenerateMCPToken(); err != nil {
		t.Fatal(err)
	}
	m.syncSettings()
	if len(applied) != 3 || applied[2] == applied[1] {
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
