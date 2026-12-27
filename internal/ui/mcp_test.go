package ui_test

import (
	"strings"
	"testing"

	"github.com/riversoong/matrix/internal/mcp"
)

func TestMCPSettingsNoDuplicateAddress(t *testing.T) {
	m, _ := newModel(t)
	d := newPageDriver(t, m, 1200, 1000)
	d.click("设置")
	d.repaint()
	d.click("供其他 Agent 调用：")
	d.repaint()
	count := 0
	for _, label := range d.driver.Snapshot().Labels {
		if strings.Contains(label.Value, m.MCPAddr()) {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("MCP loopback address shown %d times, want 1", count)
	}
	assertCleanLayout(d)
}

func TestMCPRemoteTokenSettings(t *testing.T) {
	m, repo := newModel(t)
	d := newPageDriver(t, m, 720, 520)
	d.click("设置")
	d.repaint()
	d.scroll(600)
	d.repaint()
	d.click("供其他 Agent 调用：")
	d.repaint()
	if d.has("重新生成") {
		t.Fatal("token controls should be hidden in loopback-only mode")
	}
	d.scroll(200)
	d.repaint()

	d.click("允许局域网访问：")
	d.repaint()
	token := m.MCPToken()
	if len(token) < 32 {
		t.Fatalf("enabling LAN access should generate a random token, got %q", token)
	}
	if saved, err := repo.Setting(mcp.TokenSettingKey); err != nil || saved != token {
		t.Fatalf("token was not persisted: %q, %v", saved, err)
	}
	if !d.has("重新生成") || !d.hasLabel("局域网 HTTP 无 TLS，必须携带 Bearer Token；请仅在可信网络开启。") {
		t.Fatal("LAN hint and regenerate controls should be visible")
	}
	if !d.has("显示") {
		t.Fatal("token show button missing")
	}
	d.click("显示")
	d.repaint()
	if !d.has("隐藏") {
		t.Fatal("token hide button missing after reveal")
	}
	d.click("隐藏")
	d.repaint()
	endpoints := m.MCPLANEndpoints()
	for _, ep := range endpoints {
		if ep.Interface == "" || len(ep.URL) < len("http://1.2.3.4:8765/mcp") {
			t.Fatalf("invalid LAN endpoint: %+v", ep)
		}
		if !d.hasLabel(ep.Interface + ": 局域网地址 " + ep.URL) {
			t.Fatalf("LAN endpoint %q not shown in settings", ep.URL)
		}
	}
	assertCleanLayout(d)

	d.click("重新生成")
	d.repaint()
	if next := m.MCPToken(); next == token || len(next) < 32 {
		t.Fatalf("regenerate did not replace the token: %q -> %q", token, next)
	}
	if saved, err := repo.Setting(mcp.TokenSettingKey); err != nil || saved != m.MCPToken() {
		t.Fatalf("rotated token was not persisted: %q, %v", saved, err)
	}

	// English layout with the long token field at the minimum window.
	d.scroll(-600)
	d.repaint()
	d.click("En")
	d.repaint()
	d.scroll(600)
	d.repaint()
	if !d.has("Regenerate") {
		t.Fatal("English regenerate button missing")
	}
	assertCleanLayout(d)
}
