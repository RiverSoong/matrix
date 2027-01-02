package ui_test

import (
	"strings"
	"testing"

	"github.com/riversoong/matrix/internal/mcp"
	"github.com/riversoong/matrix/internal/settings"
)

func TestMCPSettingsHidesLoopbackAddress(t *testing.T) {
	m, _ := newModel(t)
	d := newPageDriver(t, m, 1200, 1000)
	d.click("设置")
	d.repaint()
	d.click("供其他 Agent 调用：")
	d.repaint()
	for _, label := range d.driver.Snapshot().Labels {
		if strings.Contains(label.Value, "127.0.0.1:8765/mcp") {
			t.Fatalf("settings page should not show the loopback address, got %q", label.Value)
		}
	}
	if !d.hasLabel("已开启") || !d.has("本机访问需要令牌：") {
		t.Fatal("MCP enabled state and local-token switch should be visible")
	}
	if d.has("重新生成") {
		t.Fatal("token controls should be hidden when neither local nor LAN access requires a token")
	}
	assertCleanLayout(d)
}

func TestMCPLocalTokenSettings(t *testing.T) {
	m, repo := newModel(t)
	d := newPageDriver(t, m, 720, 520)
	d.click("设置")
	d.repaint()
	d.scroll(600)
	d.repaint()
	d.click("供其他 Agent 调用：")
	d.repaint()

	d.click("本机访问需要令牌：")
	d.repaint()
	token := m.MCPToken()
	if len(token) < 32 {
		t.Fatalf("enabling local token should generate a random token, got %q", token)
	}
	if v, err := repo.Setting(settings.KeyMCPLocalToken); err != nil || v != "1" {
		t.Fatalf("local token setting = %q, %v, want 1", v, err)
	}
	if saved, err := repo.Setting(mcp.TokenSettingKey); err != nil || saved != token {
		t.Fatalf("token was not persisted: %q, %v", saved, err)
	}
	if !d.has("重新生成") || !d.has("显示") {
		t.Fatal("token controls should be visible when local access requires a token")
	}
	if !d.hasLabel("默认关闭，本机 Agent 可直接连接；开启后需填写访问令牌。") {
		t.Fatal("local token hint should be visible")
	}
	for _, label := range d.driver.Snapshot().Labels {
		if strings.Contains(label.Value, "127.0.0.1:8765/mcp") {
			t.Fatalf("settings page should not expose loopback address, got %q", label.Value)
		}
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
	d.scroll(-1200)
	d.repaint()
	d.click("En")
	d.repaint()
	d.scroll(1200)
	d.repaint()
	if !d.has("Regenerate") {
		t.Fatal("English regenerate button missing")
	}
	assertCleanLayout(d)
}
