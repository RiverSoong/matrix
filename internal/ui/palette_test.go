package ui_test

import (
	"strings"
	"testing"

	mui "github.com/riversoong/matrix/internal/ui"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func TestPalettePresetsAndCustomColors(t *testing.T) {
	m, repo := newModel(t)
	d := openPage(t, m)

	d.click("设置")
	d.repaint()
	if !d.hasLabel("配色") || !d.has("自定义配色") {
		t.Fatal("settings page is missing the palette picker")
	}
	var chipWidth float32
	for i, label := range []string{"经典", "深海蓝", "石墨黑", "墨绿", "琥珀棕", "紫夜", "晨白", "自定义配色"} {
		if !d.has(label) {
			t.Fatalf("palette picker is missing %q", label)
		}
		w := d.hit(label).Bounds.Width
		if i == 0 {
			chipWidth = w
		} else if w != chipWidth {
			t.Fatalf("palette chip %q width = %v, want %v like 经典", label, w, chipWidth)
		}
	}
	for _, label := range []string{"经典", "深海蓝", "石墨黑", "墨绿", "琥珀棕", "紫夜", "晨白", "自定义"} {
		if !d.hasLabel(label) {
			t.Fatalf("palette picker is missing visible label %q", label)
		}
	}
	if d.has("保存配色") || d.has("重要且紧急 · 立即做") {
		t.Fatal("palette presets should be inline with no drawer or custom inputs")
	}
	assertCleanLayout(d)

	// Pick a named preset directly on the settings page.
	d.click("深海蓝")
	d.repaint()
	if v, _ := repo.Setting("palette"); v != "deep_blue" {
		t.Fatalf("persisted palette = %q, want deep_blue", v)
	}

	// Custom expands four inline hex fields, seeded from the current palette.
	d.click("自定义配色")
	d.repaint()
	for _, label := range []string{"重要且紧急 · 立即做", "重要不紧急 · 排期做", "紧急不重要 · 授权做", "不紧急不重要 · 尽量不做"} {
		if !d.has(label) {
			t.Fatalf("custom palette is missing the input %q", label)
		}
	}
	assertCleanLayout(d)
	seeded, _ := repo.Setting("quadrant_colors")
	if !strings.HasPrefix(seeded, "#3D6FA8,") {
		t.Fatalf("custom colours were not seeded from deep_blue: %q", seeded)
	}

	// Enter submits validation; an invalid colour reports an error and is not saved.
	d.replaceInto("重要且紧急 · 立即做", "not-a-colour")
	if err := d.driver.Key(gfx.KeyEnter, 0); err != nil {
		t.Fatal(err)
	}
	_ = d.driver.Advance(0)
	d.repaint()
	if !d.hasLabel("请输入 6 位十六进制颜色，如 #3D6FA8") {
		t.Fatal("invalid colour was not reported")
	}
	if v, _ := repo.Setting("quadrant_colors"); v != seeded {
		t.Fatalf("invalid colour changed stored colours to %q", v)
	}

	// A valid colour applies and persists as soon as it is typed.
	d.replaceInto("重要且紧急 · 立即做", "#112233")
	d.repaint()
	if d.hasLabel("请输入 6 位十六进制颜色，如 #3D6FA8") {
		t.Fatal("valid colour did not clear the error")
	}
	if v, _ := repo.Setting("quadrant_colors"); !strings.HasPrefix(v, "#112233,") {
		t.Fatalf("persisted quadrant colours = %q", v)
	}

	// Reopening from a fresh model restores the custom colours.
	reloaded := mui.NewModel(repo)
	if got := reloaded.CustomColorHex()[0]; got != "#112233" {
		t.Fatalf("restored Q1 colour = %q, want #112233", got)
	}
	if reloaded.Palette() != mui.PaletteCustom {
		t.Fatalf("restored palette = %q, want custom", reloaded.Palette())
	}
}

func TestSettingsLayoutAtMinWindow(t *testing.T) {
	m, _ := newModel(t)
	invalidator := new(app.Invalidator)
	page := ui.NewPage(ui.PageConfig{View: m.Page})
	cfg := page.Config(app.Config{
		Width:          720,
		Height:         520,
		WindowMode:     app.WindowCustomTitlebar,
		TitlebarHeight: mui.TitlebarHeight,
		Invalidator:    invalidator,
	})
	driver, err := app.NewDriver(cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer driver.Close()
	d := &pageDriver{t: t, driver: driver, invalidator: invalidator}

	d.click("设置")
	d.repaint()
	assertCleanLayout(d)

	d.click("自定义配色")
	d.repaint()
	assertCleanLayout(d)
}
