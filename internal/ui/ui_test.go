package ui_test

import (
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/riversoong/matrix/internal/i18n"
	"github.com/riversoong/matrix/internal/model"
	"github.com/riversoong/matrix/internal/store"
	mui "github.com/riversoong/matrix/internal/ui"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/keymap"
	"github.com/vivaui/viva/ui"
)

// pageDriver is a headless window that paints the model's page.
type pageDriver struct {
	t           *testing.T
	driver      *app.Driver
	invalidator *app.Invalidator
}

func openPage(t *testing.T, m *mui.Model) *pageDriver {
	t.Helper()
	return newPageDriver(t, m, 1200, 800)
}

// newPageDriver builds a headless window with the model's key and shortcut
// hooks wired, so every test drives the same configuration as the real app.
func newPageDriver(t *testing.T, m *mui.Model, width, height int) *pageDriver {
	t.Helper()
	invalidator := new(app.Invalidator)
	page := ui.NewPage(ui.PageConfig{View: m.Page})
	cfg := page.Config(app.Config{
		Width:          width,
		Height:         height,
		WindowMode:     app.WindowCustomTitlebar,
		TitlebarHeight: mui.TitlebarHeight,
		Invalidator:    invalidator,
	})
	cfg.OnKey = m.WrapOnKey(cfg.OnKey)
	cfg.OnShortcut = m.WrapOnShortcut(cfg.OnShortcut)
	driver, err := app.NewDriver(cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(driver.Close)
	return &pageDriver{t: t, driver: driver, invalidator: invalidator}
}

// repaint paints again after the model changed outside an event.
func (d *pageDriver) repaint() {
	d.t.Helper()
	d.invalidator.Invalidate()
	if err := d.driver.Pump(); err != nil {
		d.t.Fatal(err)
	}
}

// scroll moves a scrollable view down by dy logical pixels.
func (d *pageDriver) scroll(dy float32) {
	d.t.Helper()
	if err := d.driver.Scroll(gfx.ScrollEvent{X: 600, Y: 400, DeltaY: dy}); err != nil {
		d.t.Fatal(err)
	}
	if err := d.driver.Advance(0); err != nil {
		d.t.Fatal(err)
	}
}

// hit finds the control named label, the front-most first.
func (d *pageDriver) hit(label string) gfx.Hit {
	d.t.Helper()
	hits := d.driver.Snapshot().Hits
	for i := len(hits) - 1; i >= 0; i-- {
		if hit := hits[i]; hit.Label == label && !hit.IsLabel && !hit.Backdrop && !hit.ID.IsZero() {
			return hit
		}
	}
	d.t.Fatalf("no control labeled %q", label)
	return gfx.Hit{}
}

func (d *pageDriver) has(label string) bool {
	d.t.Helper()
	for _, hit := range d.driver.Snapshot().Hits {
		if hit.Label == label && !hit.IsLabel && !hit.Backdrop {
			return true
		}
	}
	return false
}

// hasLabel reports whether a label (a Text element) is painted, the way plain
// Text elements are asserted: they register no hit of their own.
func (d *pageDriver) hasLabel(value string) bool {
	d.t.Helper()
	for _, label := range d.driver.Snapshot().Labels {
		if label.Value == value {
			return true
		}
	}
	return false
}

func center(r gfx.Rect) (float32, float32) { return r.X + r.Width/2, r.Y + r.Height/2 }

func (d *pageDriver) click(label string) {
	d.t.Helper()
	x, y := center(d.hit(label).Bounds)
	if err := d.driver.Click(x, y); err != nil {
		d.t.Fatal(err)
	}
	if err := d.driver.Advance(0); err != nil {
		d.t.Fatal(err)
	}
}

func (d *pageDriver) typeInto(label, value string) {
	d.t.Helper()
	x, y := center(d.hit(label).Bounds)
	if err := d.driver.Click(x, y); err != nil {
		d.t.Fatal(err)
	}
	if err := d.driver.Type(value); err != nil {
		d.t.Fatal(err)
	}
	if err := d.driver.Advance(0); err != nil {
		d.t.Fatal(err)
	}
}

// replaceInto clears a text field before typing a new value.
func (d *pageDriver) replaceInto(label, value string) {
	d.t.Helper()
	x, y := center(d.hit(label).Bounds)
	if err := d.driver.Click(x, y); err != nil {
		d.t.Fatal(err)
	}
	if err := d.driver.Key(gfx.KeyEnd, 0); err != nil {
		d.t.Fatal(err)
	}
	for i := 0; i < 120; i++ {
		if ed := d.driver.Snapshot().Editor; ed == nil || ed.Value == "" {
			break
		}
		if err := d.driver.Key(gfx.KeyBackspace, 0); err != nil {
			d.t.Fatal(err)
		}
	}
	if err := d.driver.Type(value); err != nil {
		d.t.Fatal(err)
	}
	if err := d.driver.Advance(0); err != nil {
		d.t.Fatal(err)
	}
}

// newModel returns a model over a fresh in-memory repository.
func newModel(t *testing.T) (*mui.Model, store.Repository) {
	t.Helper()
	repo, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = repo.Close() })
	return mui.NewModel(repo), repo
}

func TestCreateTask(t *testing.T) {
	m, _ := newModel(t)
	d := openPage(t, m)

	clickAddIn(d, "重要且紧急")
	d.typeInto("标题", "写周报")
	d.click("保存")
	d.repaint()

	if !d.has("写周报") {
		t.Fatal("the created task is not on the board")
	}
}

// TestDueDateFieldKeepsInput guards two things. First, the fix for "the due
// date cannot be typed": the due text used to live in a local variable that was
// reinitialised to "" on every repaint, so Viva's field sync pushed the empty
// value back and cleared what the user typed; binding it to a model field keeps
// the text. Second, the auto-dash: only digits are typed ("20260115") and the
// field lays them out as YYYY-MM-DD, so the date is parsed and persisted on save.
func TestDueDateFieldKeepsInput(t *testing.T) {
	m, repo := newModel(t)
	d := openPage(t, m)

	clickAddIn(d, "重要且紧急")
	d.typeInto("截止日期", "20260115")
	// This repaint is what used to wipe the field: with a local variable the
	// empty reinitialised value was pushed back into the control. The due text
	// now lives in the model, so it survives; the save below proves it.
	d.repaint()

	d.typeInto("标题", "带截止日")
	d.click("保存")
	d.repaint()

	if !d.has("带截止日") {
		t.Fatal("the task with a due date was not created")
	}
	tasks, err := repo.Search("", model.QNone, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(tasks) != 1 || tasks[0].Due == nil {
		t.Fatalf("the due date was not stored: %+v", tasks)
	}
	if got := tasks[0].Due.Format("2006-01-02"); got != "2026-01-15" {
		t.Fatalf("stored due date is %q, want 2026-01-15", got)
	}
}

// TestQuadrantCreateButton checks the "+" button on a quadrant card: it opens
// the editor with that quadrant already chosen, so a task saved from it lands in
// the quadrant without the user picking it in the drawer.
func TestQuadrantCreateButton(t *testing.T) {
	m, repo := newModel(t)
	d := openPage(t, m)

	clickAddIn(d, "重要不紧急")
	if !d.has("保存") {
		t.Fatal("the editor did not open")
	}

	d.typeInto("标题", "Q2 任务")
	d.click("保存")
	d.repaint()

	tasks, err := repo.Search("", model.QNone, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(tasks) != 1 {
		t.Fatalf("want 1 task, got %d", len(tasks))
	}
	if tasks[0].Quadrant != model.Q2 {
		t.Fatalf("task landed in quadrant %v, want Q2", tasks[0].Quadrant)
	}
}

// clickAddIn clicks the "+" button whose centre lies inside the card labelled
// quadrantName. Every quadrant card carries a "+" button, so the one to press is
// located by position rather than by label.
func clickAddIn(d *pageDriver, quadrantName string) {
	d.t.Helper()
	card := d.hit(quadrantName).Bounds
	hits := d.driver.Snapshot().Hits
	for i := len(hits) - 1; i >= 0; i-- {
		hit := hits[i]
		if hit.Label != "+" || hit.IsLabel || hit.Backdrop || hit.ID.IsZero() {
			continue
		}
		cx, cy := center(hit.Bounds)
		if cx >= card.X && cx < card.X+card.Width && cy >= card.Y && cy < card.Y+card.Height {
			if err := d.driver.Click(cx, cy); err != nil {
				d.t.Fatal(err)
			}
			if err := d.driver.Advance(0); err != nil {
				d.t.Fatal(err)
			}
			return
		}
	}
	d.t.Fatalf("no + button inside quadrant %q", quadrantName)
}

// TestListQuadrantCreateButtons checks the "+" button at the right of each
// list quadrant header: it opens the editor with that quadrant preselected.
func TestListQuadrantCreateButtons(t *testing.T) {
	m, repo := newModel(t)
	d := openPage(t, m)
	d.click("列表")
	d.repaint()

	clickListAddIn(d, "重要不紧急")
	if !d.has("保存") {
		t.Fatal("the editor did not open from the list quadrant header")
	}
	d.typeInto("标题", "列表新增 Q2 任务")
	d.click("保存")
	d.repaint()

	tasks, err := repo.Search("", model.Q2, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(tasks) != 1 {
		t.Fatalf("want 1 task in Q2, got %d", len(tasks))
	}
}

// clickTaskCheckbox clicks the task's completion checkbox, matched by the row
// of its title label.
func clickTaskCheckbox(d *pageDriver, title string) {
	d.t.Helper()
	snap := d.driver.Snapshot()
	var label gfx.Rect
	for _, l := range snap.Labels {
		if l.Value == title {
			label = l.Bounds
			break
		}
	}
	if label.Width == 0 {
		d.t.Fatalf("no task title labelled %q", title)
	}
	_, ty := center(label)
	for i := len(snap.Hits) - 1; i >= 0; i-- {
		hit := snap.Hits[i]
		if hit.Label != "checkbox" || hit.IsLabel || hit.Backdrop || hit.ID.IsZero() {
			continue
		}
		_, cy := center(hit.Bounds)
		if math.Abs(float64(cy-ty)) < 14 {
			cx, _ := center(hit.Bounds)
			if err := d.driver.Click(cx, cy); err != nil {
				d.t.Fatal(err)
			}
			if err := d.driver.Advance(0); err != nil {
				d.t.Fatal(err)
			}
			return
		}
	}
	d.t.Fatalf("no completion checkbox for task %q", title)
}

func clickListAddIn(d *pageDriver, quadrantName string) {
	d.t.Helper()
	snap := d.driver.Snapshot()
	var header gfx.Rect
	for _, label := range snap.Labels {
		if label.Value == quadrantName {
			header = label.Bounds
			break
		}
	}
	if header.Width == 0 {
		d.t.Fatalf("no list header labelled %q", quadrantName)
	}
	_, hy := center(header)
	for i := len(snap.Hits) - 1; i >= 0; i-- {
		hit := snap.Hits[i]
		if hit.Label != "+" || hit.IsLabel || hit.Backdrop || hit.ID.IsZero() {
			continue
		}
		cx, cy := center(hit.Bounds)
		if cx > header.X && cy >= header.Y-8 && cy <= header.Y+header.Height+8 && math.Abs(float64(cy-hy)) < 12 {
			if err := d.driver.Click(cx, cy); err != nil {
				d.t.Fatal(err)
			}
			if err := d.driver.Advance(0); err != nil {
				d.t.Fatal(err)
			}
			return
		}
	}
	d.t.Fatalf("no + button beside list header %q", quadrantName)
}

func TestToggleDone(t *testing.T) {
	m, repo := newModel(t)
	task := model.Task{Title: "Buy milk", Quadrant: model.Q2}
	if err := repo.Create(&task); err != nil {
		t.Fatal(err)
	}
	d := openPage(t, m)

	// The checkbox is bound to the task's done flag with an empty label; Viva
	// names the hit after its role when the label is empty.
	d.click("checkbox")
	got, err := repo.Get(task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Done {
		t.Fatal("the task was not marked done")
	}
}

func TestSearch(t *testing.T) {
	m, repo := newModel(t)
	for _, title := range []string{"写周报", "买牛奶", "开会"} {
		task := model.Task{Title: title, Quadrant: model.Q1}
		if err := repo.Create(&task); err != nil {
			t.Fatal(err)
		}
	}
	d := openPage(t, m)

	d.typeInto("搜索任务…", "周报")
	d.repaint()

	if !d.has("写周报") {
		t.Fatal("the matching task is missing")
	}
	if d.has("买牛奶") || d.has("开会") {
		t.Fatal("unmatched tasks are still shown")
	}
}

func TestSwitchLanguage(t *testing.T) {
	m, repo := newModel(t)
	d := openPage(t, m)

	// Language is an infrequent setting, so it lives on the settings page
	// rather than taking permanent titlebar space.
	if d.has("中") || d.has("En") {
		t.Fatal("titlebar should not carry a permanent language switch")
	}
	d.click("设置")
	d.repaint()
	if !d.has("中") || !d.has("En") {
		t.Fatal("expected compact 中/En language switch in settings")
	}
	d.click("En")
	d.repaint()
	d.click("Board")
	d.repaint()

	if !d.has("Settings") || !d.hasLabel("Urgent & Important") {
		t.Fatal("the titlebar did not switch to English")
	}
	if d.has("New task") || d.has("新建任务") {
		t.Fatal("the titlebar still has a redundant New task button")
	}
	if v, err := repo.Setting(i18n.SettingKey); err != nil || i18n.ParseLang(v) != i18n.EN {
		t.Fatalf("language was not persisted: v=%q err=%v", v, err)
	}
	// A fresh model over the same database starts in the saved language.
	restarted := openPage(t, mui.NewModel(repo))
	if !restarted.has("Settings") || !restarted.hasLabel("Urgent & Important") {
		t.Fatal("language did not survive a restart")
	}
}

func TestListAndStatsViews(t *testing.T) {
	m, repo := newModel(t)
	task := model.Task{Title: "Plan week", Quadrant: model.Q2}
	if err := repo.Create(&task); err != nil {
		t.Fatal(err)
	}
	d := openPage(t, m)

	d.click("列表")
	d.repaint()
	// Plain Text does not register a hit, so the list's task title is asserted
	// through the Snapshot's labels instead of a control.
	if !d.hasLabel("Plan week") {
		t.Fatal("the task is missing from the list view")
	}

	d.click("统计")
	d.repaint()
	if !d.hasLabel("总计") {
		t.Fatal("the stats view did not render")
	}
}

func TestEmptyQuadrant(t *testing.T) {
	m, _ := newModel(t)
	d := openPage(t, m)

	// The empty hint is a plain Text: it renders as a label, not a hit.
	if !d.hasLabel("暂无任务") {
		t.Fatal("the empty quadrant hint is missing")
	}
	if i18n.T(i18n.ZH, i18n.ViewBoard) != "看板" {
		t.Fatal("i18n default language is not Chinese")
	}
}

func TestToolbarHasNoAppTitle(t *testing.T) {
	m, _ := newModel(t)
	d := openPage(t, m)
	if !d.has("看板") || !d.has("列表") {
		t.Fatal("expected Chinese view tabs")
	}
	for _, title := range []string{"艾森豪威尔矩阵", "Eisenhower Matrix", "Matrix"} {
		if d.hasLabel(title) {
			t.Fatalf("page still shows the redundant app title %q", title)
		}
	}
	d.click("设置")
	d.repaint()
	d.click("En")
	d.repaint()
	for _, title := range []string{"艾森豪威尔矩阵", "Eisenhower Matrix", "Matrix"} {
		if d.hasLabel(title) {
			t.Fatalf("English page still shows the redundant app title %q", title)
		}
	}
}

func TestTitlebarMergesViewTabsAndMovesWindow(t *testing.T) {
	m, _ := newModel(t)
	d := openPage(t, m)

	leading, trailing := app.TitlebarInsets()
	tab := d.hit("看板")
	if tab.Bounds.Y < 0 || tab.Bounds.Y+tab.Bounds.Height > mui.TitlebarHeight {
		t.Fatalf("view tab is outside the titlebar strip: %+v", tab.Bounds)
	}
	if tab.Bounds.X < leading {
		t.Fatalf("view tab intrudes into the window controls: %+v (leading=%v)", tab.Bounds, leading)
	}
	if kind := d.driver.PressAt(tab.Bounds.X+tab.Bounds.Width/2, tab.Bounds.Y+tab.Bounds.Height/2); kind != app.PressControl {
		t.Fatalf("tab press = %v, want %v", kind, app.PressControl)
	}
	// The free part of the titlebar strip is a window move region.
	if kind := d.driver.PressAt(leading+2, mui.TitlebarHeight/2); kind != app.PressMove {
		t.Fatalf("titlebar blank press = %v, want %v", kind, app.PressMove)
	}
	// Content starts directly below the single merged strip: no second toolbar.
	header := d.hit("重要且紧急")
	if header.Bounds.Y < mui.TitlebarHeight {
		t.Fatalf("board starts inside the titlebar: %+v", header.Bounds)
	}
	if header.Bounds.Y > mui.TitlebarHeight+24 {
		t.Fatalf("there is still a separate toolbar row above the board: %+v", header.Bounds)
	}
	_ = trailing

	// Controls in the titlebar remain clickable.
	d.click("列表")
	d.repaint()
	if !d.has("添加日期") {
		t.Fatal("clicking the List tab in the titlebar did not switch views")
	}
}

func TestDragToQuadrant(t *testing.T) {
	m, repo := newModel(t)
	task := model.Task{Title: "Plan week", Quadrant: model.Q1}
	if err := repo.Create(&task); err != nil {
		t.Fatal(err)
	}
	d := openPage(t, m)

	// Press the task row, move over the Q2 card and release there.
	sx, sy := center(d.hit("Plan week").Bounds)
	tx, ty := center(d.hit("重要不紧急").Bounds)
	if err := d.driver.Press(sx, sy, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	if err := d.driver.Move(tx, ty); err != nil {
		t.Fatal(err)
	}
	if err := d.driver.Release(tx, ty, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	d.repaint()

	got, err := repo.Get(task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Quadrant != model.Q2 {
		t.Fatalf("the task landed in quadrant %v, want Q2", got.Quadrant)
	}
	if !d.has("Plan week") {
		t.Fatal("the task is missing after the move")
	}
}

func TestThemeModeAndSettingsPopover(t *testing.T) {
	m, repo := newModel(t)
	d := openPage(t, m)

	if m.ThemeMode() != mui.ThemeSystem {
		t.Fatalf("default theme = %v, want system", m.ThemeMode())
	}
	d.click("设置")
	d.repaint()
	for _, label := range []string{"主题", "跟随系统", "配色", "深海蓝", "MCP 接口"} {
		if !d.hasLabel(label) {
			t.Fatalf("settings page is missing %q", label)
		}
	}
	d.scroll(600)
	d.repaint()
	if d.hasLabel("http://127.0.0.1:8765/mcp") {
		t.Fatal("MCP address should stay hidden while the server is disabled")
	}
	d.scroll(-600)
	d.repaint()
	d.click("供其他 Agent 调用：")
	d.repaint()
	d.scroll(600)
	d.repaint()
	if d.hasLabel("http://127.0.0.1:8765/mcp") {
		t.Fatal("settings page should not expose the loopback address")
	}
	if !d.has("本机访问需要令牌：") {
		t.Fatal(`settings page is missing "本机访问需要令牌："`)
	}
	d.scroll(-600)
	d.repaint()
	d.click("供其他 Agent 调用：")
	d.repaint()

	// Picking a theme in the popover persists it.
	d.click("暗色")
	d.repaint()
	if m.ThemeMode() != mui.ThemeDark {
		t.Fatalf("theme = %v, want dark", m.ThemeMode())
	}
	if v, _ := repo.Setting("theme"); v != "dark" {
		t.Fatalf("persisted theme = %q, want dark", v)
	}

	d.click("亮色")
	d.repaint()
	if v, _ := repo.Setting("theme"); v != "light" {
		t.Fatalf("persisted theme = %q, want light", v)
	}

	d.click("跟随系统")
	d.repaint()
	if v, _ := repo.Setting("theme"); v != "system" {
		t.Fatalf("persisted theme = %q, want system", v)
	}
}

// TestCompactIconTabsHaveVisibleContrast guards against drawing inactive
// glyphs in the same muted colour as the titlebar background.
func TestCompactIconTabsHaveVisibleContrast(t *testing.T) {
	m, _ := newModel(t)
	d := openPage(t, m)
	d.click("设置")
	d.repaint()
	d.click("紧凑")
	d.repaint()

	snap := d.driver.Snapshot()
	fg := gfx.LightTheme().MutedForeground
	primary := gfx.LightTheme().Primary
	for _, view := range []string{"看板", "列表", "统计", "标签", "回收站"} {
		tab := d.hit(view).Bounds
		visible := false
		for _, p := range snap.Primitives {
			cx, cy := center(p.Bounds)
			if p.Kind == app.TrianglePrimitive {
				cx = (p.Points[0].X + p.Points[1].X + p.Points[2].X) / 3
				cy = (p.Points[0].Y + p.Points[1].Y + p.Points[2].Y) / 3
			}
			if cx < tab.X || cx > tab.X+tab.Width || cy < tab.Y || cy > tab.Y+tab.Height {
				continue
			}
			if p.Color == fg || p.Color == fg.WithAlpha(0.12) || p.Color == primary {
				visible = true
				break
			}
		}
		if !visible {
			t.Fatalf("compact icon tab %q has no visible foreground stroke; fg=%+v primary=%+v", view, fg, primary)
		}
	}
}

func TestDefaultCompactLayoutAndPersistence(t *testing.T) {
	repo, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = repo.Close() })

	// First start with no saved layout uses compact icon tabs.
	m := mui.NewModel(repo)
	d := openPage(t, m)
	if !d.has("看板") || d.hasLabel("看板") {
		t.Fatal("first start should use compact icon tabs")
	}
	if v, _ := repo.Setting("layout"); v != "" {
		t.Fatalf("default startup should not write a layout setting, got %q", v)
	}

	// A user-chosen layout is persisted.
	d.click("设置")
	d.repaint()
	d.click("宽松")
	d.repaint()
	if v, _ := repo.Setting("layout"); v != "relaxed" {
		t.Fatalf("persisted layout = %q, want relaxed", v)
	}
	d.driver.Close()

	// Re-opening the model over the same database restores relaxed.
	restarted := openPage(t, mui.NewModel(repo))
	if !restarted.hasLabel("看板") {
		t.Fatal("restart did not restore the saved relaxed layout")
	}
	restarted.click("设置")
	restarted.repaint()
	restarted.click("极简")
	restarted.repaint()
	if v, _ := repo.Setting("layout"); v != "minimal" {
		t.Fatalf("persisted layout = %q, want minimal", v)
	}
	restarted.driver.Close()

	third := openPage(t, mui.NewModel(repo))
	if third.hasLabel("全部") || third.hasLabel("≡ 详情") {
		t.Fatal("restart did not restore the saved minimal layout")
	}
}

func TestCompactLayout(t *testing.T) {
	m, repo := newModel(t)
	d := openPage(t, m)

	// Start in relaxed mode to compare spacing against compact.
	d.click("设置")
	d.repaint()
	d.click("宽松")
	d.repaint()
	d.click("看板")
	d.repaint()
	relaxedY := labelY(d, "重要且紧急")
	if !d.hasLabel("全部") || !d.hasLabel("看板") {
		t.Fatal("relaxed layout should show the 全部 tag filter and text tabs")
	}

	d.click("设置")
	d.repaint()
	if !d.hasLabel("布局") || !d.hasLabel("宽松") || !d.hasLabel("紧凑") {
		t.Fatal("settings page is missing layout controls")
	}
	d.click("紧凑")
	d.repaint()
	d.click("看板")
	d.repaint()
	if !(labelY(d, "重要且紧急") < relaxedY) {
		t.Fatal("compact layout did not tighten the board")
	}
	if v, _ := repo.Setting("layout"); v != "compact" {
		t.Fatalf("persisted layout = %q, want compact", v)
	}
	for _, view := range []string{"看板", "列表", "统计", "标签", "回收站"} {
		if !d.has(view) {
			t.Fatalf("compact layout is missing icon tab %q", view)
		}
	}
	// Icon tabs still switch views.
	d.click("列表")
	d.repaint()
	if !d.hasLabel("重要且紧急") || !d.has("显示已完成任务") {
		t.Fatal("icon tab did not switch to the list view")
	}
}

func TestMinimalLayoutShowsOnlyTitles(t *testing.T) {
	m, repo := newModel(t)
	due := time.Date(2026, 12, 31, 0, 0, 0, 0, time.Local)
	task := model.Task{Title: "写周报", Notes: "本周总结", Quadrant: model.Q1, Due: &due}
	if err := repo.Create(&task); err != nil {
		t.Fatal(err)
	}
	if err := repo.AttachTag(task.ID, "工作"); err != nil {
		t.Fatal(err)
	}
	d := openPage(t, m)

	d.click("设置")
	d.repaint()
	d.click("极简")
	d.repaint()
	d.click("看板")
	d.repaint()
	if v, _ := repo.Setting("layout"); v != "minimal" {
		t.Fatalf("persisted layout = %q, want minimal", v)
	}
	if d.hasLabel("全部") {
		t.Fatal("minimal layout should hide the tag filter")
	}
	if !d.hasLabel("写周报") {
		t.Fatal("minimal layout should still show task titles")
	}
	for _, label := range []string{"#工作", "26-12-31"} {
		if d.hasLabel(label) {
			t.Fatalf("minimal layout still shows %q", label)
		}
	}
	if d.has("详情") {
		t.Fatal("minimal layout should hide the detail chip")
	}
	// Minimal trims fields, never the completion checkbox.
	if !d.has("checkbox") {
		t.Fatal("minimal board is missing the completion checkbox")
	}
	clickTaskCheckbox(d, "写周报")
	d.repaint()
	if d.hasLabel("写周报") {
		t.Fatal("minimal board did not complete the task via its checkbox")
	}
	d.click("列表")
	d.repaint()
	if !d.hasLabel("写周报") || !d.has("显示已完成任务") {
		t.Fatal("minimal list view lost the title or completed-task toggle")
	}
	if !d.has("checkbox") {
		t.Fatal("minimal list view is missing the completion checkbox")
	}
	for _, col := range []string{"标签", "备注", "添加日期", "截止日期", "完成日期"} {
		if d.hasLabel(col) {
			t.Fatalf("minimal list view still shows column %q", col)
		}
	}
}

func TestRowSpacingOrder(t *testing.T) {
	m, repo := newModel(t)
	for _, title := range []string{"任务一", "任务二"} {
		if err := repo.Create(&model.Task{Title: title, Quadrant: model.Q1}); err != nil {
			t.Fatal(err)
		}
	}
	d := openPage(t, m) // compact by default
	compactGap := boardTitleGap(d, "任务一", "任务二")

	d.click("设置")
	d.repaint()
	d.click("宽松")
	d.repaint()
	d.click("看板")
	d.repaint()
	relaxedGap := boardTitleGap(d, "任务一", "任务二")

	d.click("设置")
	d.repaint()
	d.click("极简")
	d.repaint()
	d.click("看板")
	d.repaint()
	minimalGap := boardTitleGap(d, "任务一", "任务二")
	if !(relaxedGap > compactGap && compactGap >= minimalGap) {
		t.Fatalf("want row spacing relaxed > compact >= minimal, got relaxed=%.1f compact=%.1f minimal=%.1f",
			relaxedGap, compactGap, minimalGap)
	}
}

func boardTitleGap(d *pageDriver, first, second string) float32 {
	d.t.Helper()
	var ys []float32
	for _, title := range []string{first, second} {
		found := false
		for _, l := range d.driver.Snapshot().Labels {
			if l.Value == title {
				ys = append(ys, l.Bounds.Y)
				found = true
				break
			}
		}
		if !found {
			d.t.Fatalf("no board task labelled %q", title)
		}
	}
	return ys[1] - ys[0]
}

func TestCustomLayoutFieldSelectionPersists(t *testing.T) {
	m, repo := newModel(t)
	due := time.Date(2026, 12, 31, 0, 0, 0, 0, time.Local)
	task := model.Task{Title: "写周报", Notes: "本周总结", Quadrant: model.Q1, Due: &due}
	if err := repo.Create(&task); err != nil {
		t.Fatal(err)
	}
	if err := repo.AttachTag(task.ID, "工作"); err != nil {
		t.Fatal(err)
	}
	d := openPage(t, m)

	d.click("设置")
	d.repaint()
	d.click("自定义")
	d.repaint()
	if d.has("完成勾选框") {
		t.Fatal("mandatory completion checkbox should not be listed as a custom field")
	}
	d.click("看板")
	d.repaint()
	if v, _ := repo.Setting("layout"); v != "custom" {
		t.Fatalf("persisted layout = %q, want custom", v)
	}
	if d.hasLabel("≡ 详情") || d.hasLabel("#工作") || d.hasLabel("26-12-31") {
		t.Fatal("custom layout should start with no fields checked, like minimal")
	}
	if !d.has("checkbox") {
		t.Fatal("custom layout is missing the mandatory completion checkbox")
	}

	d.click("设置")
	d.repaint()
	d.click("标签")
	d.repaint()
	d.click("截止日期")
	d.repaint()
	d.click("看板")
	d.repaint()
	if !d.hasLabel("#工作") || !d.hasLabel("26-12-31") {
		t.Fatal("custom layout did not show the checked fields")
	}
	if d.hasLabel("≡ 详情") {
		t.Fatal("custom layout showed an unchecked field")
	}
	if v, _ := repo.Setting("layout_fields"); v != "tags,due" {
		t.Fatalf("persisted layout_fields = %q, want tags,due", v)
	}

	// A fresh model over the same repository restores the custom selection.
	reloaded := mui.NewModel(repo)
	d2 := openPage(t, reloaded)
	if !d2.hasLabel("#工作") || !d2.hasLabel("26-12-31") || d2.hasLabel("≡ 详情") {
		t.Fatal("custom field selection was not restored on reload")
	}
	clickTaskCheckbox(d2, "写周报")
	d2.repaint()
	if d2.hasLabel("写周报") {
		t.Fatal("custom layout did not complete the task via its checkbox")
	}
}

func TestListViewShowsDates(t *testing.T) {
	m, repo := newModel(t)
	due := time.Date(2026, 12, 31, 0, 0, 0, 0, time.Local)
	task := model.Task{Title: "Plan week", Quadrant: model.Q2, Due: &due}
	if err := repo.Create(&task); err != nil {
		t.Fatal(err)
	}
	d := openPage(t, m)

	d.click("列表")
	d.repaint()
	for _, label := range []string{"添加日期", "截止日期", "2026-12-31", task.CreatedAt.Format("2006-01-02")} {
		if !d.hasLabel(label) {
			t.Fatalf("list view is missing %q", label)
		}
	}
}

func TestEditorFieldsHaveLabels(t *testing.T) {
	m, _ := newModel(t)
	d := openPage(t, m)

	clickAddIn(d, "重要且紧急")
	d.repaint()
	for _, label := range []string{"标题", "备注", "所属象限", "截止日期", "标签", "要做什么…"} {
		if !d.hasLabel(label) {
			t.Fatalf("editor drawer is missing %q", label)
		}
	}
}

func TestDetailPopoverInBoardAndList(t *testing.T) {
	today := time.Now()
	due := time.Date(today.Year(), today.Month(), today.Day()+7, 0, 0, 0, 0, time.Local)
	dueText := due.Format("2006-01-02")
	m, repo := newModel(t)
	task := model.Task{Title: "写周报", Quadrant: model.Q1, Notes: "包含复盘与 OKR 草稿", Due: &due}
	if err := repo.Create(&task); err != nil {
		t.Fatal(err)
	}
	d := openPage(t, m)

	// The board shows a detail button; clicking it reveals the full detail card.
	d.click("详情")
	d.repaint()
	for _, label := range []string{"标题", "写周报", "象限", "截止日期", dueText, "标签", "包含复盘与 OKR 草稿"} {
		if !d.hasLabel(label) {
			t.Fatalf("board detail popover is missing %q", label)
		}
	}
	if d.hasLabel("任务详情") {
		t.Fatal("detail popover still shows a redundant header")
	}
	boardPopovers := 0
	for _, label := range d.driver.Snapshot().Labels {
		if label.Value == "标题" {
			boardPopovers++
		}
	}
	if boardPopovers != 1 {
		t.Fatalf("board detail popovers = %d, want exactly 1", boardPopovers)
	}
	// The task title and every field value share one left edge, and all labels
	// share another, so the card reads as one aligned two-column form.
	valueX := labelX(d, dueText)
	if labelX(d, "象限") != labelX(d, "截止日期") || labelX(d, "截止日期") != labelX(d, "添加日期") {
		t.Fatal("detail popover labels are not aligned")
	}
	foundTitle := false
	for _, label := range d.driver.Snapshot().Labels {
		if label.Value == "写周报" && label.Bounds.X == valueX {
			foundTitle = true
		}
	}
	if !foundTitle {
		t.Fatal("detail popover title is not aligned with the field values")
	}

	// Switching to the list shows the notes column and its preview.
	d.click("列表")
	d.repaint()
	if !d.hasLabel("备注") || !d.hasLabel("包含复盘与 OKR 草稿") {
		t.Fatal("list view did not show the notes column")
	}
	d.click("详情")
	d.repaint()
	popovers := 0
	for _, label := range d.driver.Snapshot().Labels {
		if label.Value == "标题" {
			popovers++
		}
	}
	if popovers != 1 {
		t.Fatalf("list detail popovers = %d, want exactly 1", popovers)
	}
	if !d.hasLabel("写周报") || !d.hasLabel("包含复盘与 OKR 草稿") {
		t.Fatal("list detail popover did not open")
	}
}

func TestDoneTaskLeavesBoardAndShowsCompletionDate(t *testing.T) {
	m, repo := newModel(t)
	task := model.Task{Title: "写周报", Quadrant: model.Q1}
	if err := repo.Create(&task); err != nil {
		t.Fatal(err)
	}
	d := openPage(t, m)

	d.click("checkbox")
	d.repaint()

	if d.has("写周报") {
		t.Fatal("completed task is still shown on the board")
	}
	// Only the three untouched quadrants show "暂无任务"; Q1 stays blank.
	emptyHints := 0
	for _, label := range d.driver.Snapshot().Labels {
		if label.Value == "暂无任务" {
			emptyHints++
		}
	}
	if emptyHints != 3 {
		t.Fatalf("empty-quadrant hints = %d, want 3 (completed Q1 should stay blank)", emptyHints)
	}

	d.click("列表")
	d.repaint()
	if !d.hasLabel("完成日期") || !d.hasLabel(time.Now().Format("2006-01-02")) {
		t.Fatal("list view did not show the completion date")
	}
}

func TestListSortByDueDate(t *testing.T) {
	m, repo := newModel(t)
	d1 := time.Date(2026, 12, 20, 0, 0, 0, 0, time.Local)
	d2 := time.Date(2026, 12, 25, 0, 0, 0, 0, time.Local)
	d3 := time.Date(2026, 12, 30, 0, 0, 0, 0, time.Local)
	for i, due := range []*time.Time{&d3, &d1, &d2} {
		task := model.Task{Title: fmt.Sprintf("任务%d", i), Quadrant: model.Q1, Due: due}
		if err := repo.Create(&task); err != nil {
			t.Fatal(err)
		}
	}
	d := openPage(t, m)
	d.click("列表")
	d.repaint()

	// Click the "截止日期" column header to sort by due date ascending.
	d.click("截止日期")
	d.repaint()

	y0, y1, y2 := labelY(d, "任务0"), labelY(d, "任务1"), labelY(d, "任务2")
	if !(y1 < y2 && y2 < y0) {
		t.Fatalf("due-date sort order = task1(%.1f), task2(%.1f), task0(%.1f); want ascending", y1, y2, y0)
	}

	// Clicking the active header again flips the direction.
	d.click("截止日期")
	d.repaint()
	y0, y1, y2 = labelY(d, "任务0"), labelY(d, "任务1"), labelY(d, "任务2")
	if !(y0 < y2 && y2 < y1) {
		t.Fatalf("descending sort order = task0(%.1f), task2(%.1f), task1(%.1f); want descending", y0, y2, y1)
	}
}

func TestCrowdedQuadrantStaysInBounds(t *testing.T) {
	m, repo := newModel(t)
	for i := 0; i < 12; i++ {
		task := model.Task{Title: fmt.Sprintf("任务%02d", i), Quadrant: model.Q1}
		if err := repo.Create(&task); err != nil {
			t.Fatal(err)
		}
	}
	d := openPage(t, m)

	// No Q1 task may be painted over the Q3 title band below it.
	q3TitleY := labelY(d, "紧急不重要")
	for _, label := range d.driver.Snapshot().Labels {
		if strings.HasPrefix(label.Value, "任务") && label.Bounds.Y+label.Bounds.Height > q3TitleY {
			t.Fatalf("%q overflows into the next quadrant (y=%.1f > %.1f)", label.Value, label.Bounds.Y, q3TitleY)
		}
	}
}

func TestBoardCompactDatesAndAlignedColumns(t *testing.T) {
	m, repo := newModel(t)
	d1 := time.Date(2026, 12, 31, 0, 0, 0, 0, time.Local)
	d2 := time.Date(2027, 1, 1, 0, 0, 0, 0, time.Local)
	a := model.Task{Title: "年底任务", Quadrant: model.Q1, Notes: "备注", Due: &d1, Tags: []model.Tag{{Name: "工作"}}}
	b := model.Task{Title: "元旦", Quadrant: model.Q1, Due: &d2}
	for _, task := range []model.Task{a, b} {
		if err := repo.Create(&task); err != nil {
			t.Fatal(err)
		}
	}
	d := openPage(t, m)

	// Board dates carry the year in short form.
	if !d.hasLabel("26-12-31") || !d.hasLabel("27-01-01") {
		t.Fatal("board dates should be YY-MM-DD")
	}
	// The due column lines up across rows regardless of notes/tags presence.
	if x := labelX(d, "26-12-31"); x != labelX(d, "27-01-01") {
		t.Fatalf("due dates are not aligned: %.1f vs %.1f", x, labelX(d, "27-01-01"))
	}
}

func TestTagFieldCommaVariants(t *testing.T) {
	for _, input := range []string{"A，B", "A,B", "A、B"} {
		m, repo := newModel(t)
		d := openPage(t, m)

		clickAddIn(d, "重要且紧急")
		d.typeInto("标题", "任务 "+input)
		d.typeInto("标签", input)
		d.click("保存")
		d.repaint()

		all, err := repo.All()
		if err != nil {
			t.Fatal(err)
		}
		if len(all) != 1 || len(all[0].Tags) != 2 {
			t.Fatalf("input %q produced %+v, want 2 tags", input, all)
		}
		if all[0].Tags[0].Name != "A" || all[0].Tags[1].Name != "B" {
			t.Fatalf("input %q produced tags %q, %q", input, all[0].Tags[0].Name, all[0].Tags[1].Name)
		}
	}
}

func TestBoardDoubleClickTitleEditable(t *testing.T) {
	m, repo := newModel(t)
	task := model.Task{Title: "写周报", Quadrant: model.Q1}
	if err := repo.Create(&task); err != nil {
		t.Fatal(err)
	}
	d := openPage(t, m)

	x, y := center(d.hit("写周报").Bounds)
	if err := d.driver.DoubleClick(x, y); err != nil {
		t.Fatal(err)
	}
	if err := d.driver.Advance(0); err != nil {
		t.Fatal(err)
	}
	if !d.has("编辑任务名") {
		t.Fatal("double clicking the title did not open the inline field")
	}
	if err := d.driver.SelectText(0, 3); err != nil {
		t.Fatal(err)
	}
	if err := d.driver.Type("重写周报"); err != nil {
		t.Fatal(err)
	}
	if err := d.driver.Key(gfx.KeyEnter, 0); err != nil {
		t.Fatal(err)
	}
	d.repaint()

	got, err := repo.Get(task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Title != "重写周报" {
		t.Fatalf("title = %q, want 重写周报", got.Title)
	}
	if !d.hasLabel("重写周报") || d.has("编辑任务名") {
		t.Fatal("board did not show the saved title or kept the inline field open")
	}
}

func TestBoardInlineTitleCommitsOnBlur(t *testing.T) {
	m, repo := newModel(t)
	task := model.Task{Title: "写周报", Quadrant: model.Q1}
	if err := repo.Create(&task); err != nil {
		t.Fatal(err)
	}
	d := openPage(t, m)

	x, y := center(d.hit("写周报").Bounds)
	if err := d.driver.DoubleClick(x, y); err != nil {
		t.Fatal(err)
	}
	if err := d.driver.Advance(0); err != nil {
		t.Fatal(err)
	}
	if err := d.driver.SelectText(0, 3); err != nil {
		t.Fatal(err)
	}
	if err := d.driver.Type("离开即保存"); err != nil {
		t.Fatal(err)
	}
	// Clicking another control moves focus away from the inline field.
	d.click("搜索任务…")
	d.repaint()

	got, err := repo.Get(task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Title != "离开即保存" {
		t.Fatalf("leaving the inline field did not commit: title = %q", got.Title)
	}
	if d.has("编辑任务名") {
		t.Fatal("inline field stayed open after losing focus")
	}
}

func TestBoardInlineTitleEscapeCancels(t *testing.T) {
	m, repo := newModel(t)
	task := model.Task{Title: "写周报", Quadrant: model.Q1}
	if err := repo.Create(&task); err != nil {
		t.Fatal(err)
	}
	d := openPage(t, m)

	x, y := center(d.hit("写周报").Bounds)
	if err := d.driver.DoubleClick(x, y); err != nil {
		t.Fatal(err)
	}
	if err := d.driver.Advance(0); err != nil {
		t.Fatal(err)
	}
	if err := d.driver.SelectText(0, 3); err != nil {
		t.Fatal(err)
	}
	if err := d.driver.Type("不要保存"); err != nil {
		t.Fatal(err)
	}
	if err := d.driver.Key(gfx.KeyEscape, 0); err != nil {
		t.Fatal(err)
	}
	d.repaint()

	got, _ := repo.Get(task.ID)
	if got.Title != "写周报" {
		t.Fatalf("Escape did not cancel the edit: title = %q", got.Title)
	}
	if d.has("编辑任务名") {
		t.Fatal("inline field stayed open after Escape")
	}
}

func TestTagsViewRenameMergeAndDelete(t *testing.T) {
	m, repo := newModel(t)
	for _, spec := range []struct {
		title string
		tags  []model.Tag
	}{
		{"A", []model.Tag{{Name: "工作"}}},
		{"B", []model.Tag{{Name: "工作"}, {Name: "成长"}}},
		{"C", []model.Tag{{Name: "旧标签"}}},
	} {
		task := model.Task{Title: spec.title, Quadrant: model.Q1, Tags: spec.tags}
		if err := repo.Create(&task); err != nil {
			t.Fatal(err)
		}
		for _, tag := range spec.tags {
			if err := repo.AttachTag(task.ID, tag.Name); err != nil {
				t.Fatal(err)
			}
		}
	}
	d := openPage(t, m)
	d.click("标签")
	d.repaint()

	if !d.hasLabel("#工作") || !d.hasLabel("2") || !d.hasLabel("任务数") || !d.hasLabel("操作") || !d.hasLabel("#旧标签") {
		t.Fatalf("tags view did not list the tags and their counts")
	}

	// Rename "旧标签" onto the existing "成长": their tasks merge.
	y := labelY(d, "#旧标签")
	d.clickAtY("重命名", y)
	d.repaint()
	if !d.has("新标签名") {
		t.Fatal("rename field did not open")
	}
	if err := d.driver.SelectText(0, 3); err != nil {
		t.Fatal(err)
	}
	if err := d.driver.Type("成长"); err != nil {
		t.Fatal(err)
	}
	if !d.hasLabel("已存在同名标签，将合并其任务") {
		t.Fatal("merge hint was not shown")
	}
	d.click("保存")
	d.repaint()
	if d.hasLabel("#旧标签") || !d.hasLabel("#成长") {
		t.Fatal("old tag was not merged away")
	}
	if counts, _ := repo.TagCounts(); len(counts) != 2 || counts[0].Count != 2 || counts[1].Count != 2 {
		t.Fatalf("TagCounts after merge = %+v, want 工作=2 and 成长=2", counts)
	}

	// Let the rename toast clear so the delete toast is the only one up.
	if err := d.driver.Advance(7 * time.Second); err != nil {
		t.Fatal(err)
	}

	// Delete "工作" and undo from the toast.
	y = labelY(d, "#工作")
	d.clickAtY("删除", y)
	d.repaint()
	if d.hasLabel("#工作") {
		t.Fatal("deleted tag is still shown")
	}
	if counts, _ := repo.TagCounts(); len(counts) != 1 {
		t.Fatalf("TagCounts after delete = %+v", counts)
	}
	d.click("撤销")
	d.repaint()
	counts, _ := repo.TagCounts()
	byName := map[string]int{}
	for _, tc := range counts {
		byName[tc.Name] = tc.Count
	}
	if len(counts) != 2 || byName["工作"] != 2 || byName["成长"] != 2 {
		t.Fatalf("TagCounts after undo = %+v, want 工作=2 and 成长=2", counts)
	}
}

func TestListDetailWithoutNotesCanEdit(t *testing.T) {
	m, repo := newModel(t)
	task := model.Task{Title: "无备注任务", Quadrant: model.Q2}
	if err := repo.Create(&task); err != nil {
		t.Fatal(err)
	}
	d := openPage(t, m)
	d.click("列表")
	d.repaint()

	if !d.has("详情") {
		t.Fatal("list row without notes has no detail button")
	}
	d.click("详情")
	d.repaint()
	if !d.hasLabel("标签") || !d.has("编辑任务") {
		t.Fatal("detail popover did not open for a task without notes")
	}
	d.click("编辑任务")
	d.repaint()
	if !d.has("保存") {
		t.Fatal("editor did not open from the detail popover")
	}
}

func TestTrashViewRestorePurgeAndEmpty(t *testing.T) {
	m, repo := newModel(t)
	a := model.Task{Title: "写周报", Quadrant: model.Q1, Tags: []model.Tag{{Name: "工作"}}}
	b := model.Task{Title: "整理旧资料", Quadrant: model.Q4}
	if err := repo.Create(&a); err != nil {
		t.Fatal(err)
	}
	if err := repo.AttachTag(a.ID, "工作"); err != nil {
		t.Fatal(err)
	}
	if err := repo.Create(&b); err != nil {
		t.Fatal(err)
	}
	if err := repo.Delete(a.ID); err != nil {
		t.Fatal(err)
	}
	if err := repo.Delete(b.ID); err != nil {
		t.Fatal(err)
	}
	d := openPage(t, m)
	d.click("回收站")
	d.repaint()

	if !d.hasLabel("写周报") || !d.hasLabel("整理旧资料") || d.hasLabel("回收站是空的。") {
		t.Fatal("trash view did not list both deleted tasks")
	}

	// Restore the first task with its original ID and tags.
	d.clickAtY("恢复", labelY(d, "写周报"))
	d.repaint()
	got, err := repo.Get(a.ID)
	if err != nil || got.DeletedAt != nil || len(got.Tags) != 1 || got.Tags[0].Name != "工作" {
		t.Fatalf("restored task = %+v, %v; want active task with tags", got, err)
	}
	if trash, _ := repo.Trash(); len(trash) != 1 || trash[0].ID != b.ID {
		t.Fatalf("Trash after restore = %+v", trash)
	}

	// Permanently delete the remaining task.
	d.click("彻底删除")
	d.repaint()
	if trash, _ := repo.Trash(); len(trash) != 0 {
		t.Fatalf("Trash after purge = %+v, want empty", trash)
	}
	if !d.hasLabel("回收站是空的。") {
		t.Fatal("empty trash hint did not show")
	}

	// Empty trash clears several deleted tasks at once.
	c := model.Task{Title: "旧任务 C", Quadrant: model.Q2}
	e := model.Task{Title: "旧任务 E", Quadrant: model.Q3}
	if err := repo.Create(&c); err != nil {
		t.Fatal(err)
	}
	if err := repo.Create(&e); err != nil {
		t.Fatal(err)
	}
	if err := repo.Delete(c.ID); err != nil {
		t.Fatal(err)
	}
	if err := repo.Delete(e.ID); err != nil {
		t.Fatal(err)
	}
	d.repaint()
	d.click("清空回收站")
	d.repaint()
	if trash, _ := repo.Trash(); len(trash) != 0 {
		t.Fatalf("Trash after empty = %+v, want empty", trash)
	}
}

func TestListGroupedByQuadrantAndShowCompleted(t *testing.T) {
	m, repo := newModel(t)
	pending := model.Task{Title: "待办任务", Quadrant: model.Q1}
	done := model.Task{Title: "已完成任务", Quadrant: model.Q1, Done: true}
	q2 := model.Task{Title: "Q2 任务", Quadrant: model.Q2}
	q4 := model.Task{Title: "Q4 任务", Quadrant: model.Q4}
	for _, task := range []model.Task{pending, done, q2, q4} {
		if err := repo.Create(&task); err != nil {
			t.Fatal(err)
		}
	}
	d := openPage(t, m)
	if d.has("显示已完成任务") {
		t.Fatal("completed-task checkbox should only appear in the list view")
	}
	d.click("列表")
	d.repaint()

	// The old sort bar is gone; the four quadrant bands appear in order.
	if d.hasLabel("排序") {
		t.Fatal("list view still shows the old sort bar")
	}
	if !(labelY(d, "重要且紧急") < labelY(d, "重要不紧急") &&
		labelY(d, "重要不紧急") < labelY(d, "紧急不重要") &&
		labelY(d, "紧急不重要") < labelY(d, "不紧急不重要")) {
		t.Fatal("quadrant groups are not in board order")
	}
	if !(labelY(d, "待办任务") < labelY(d, "已完成任务")) {
		t.Fatal("completed task did not sink to the bottom of its quadrant group")
	}

	// The completed-task toggle lives in the toolbar right of the Trash tab,
	// and only its checkbox square reacts to clicks.
	box := d.hit("显示已完成任务")
	trash := d.hit("回收站")
	if !(box.Bounds.X > trash.Bounds.X+trash.Bounds.Width && box.Bounds.Y < trash.Bounds.Y+trash.Bounds.Height) {
		t.Fatal("completed-task checkbox is not beside the Trash tab")
	}
	// Clicking the caption text must not toggle the checkbox.
	d.clickLabel("已完成")
	d.repaint()
	if !d.hasLabel("已完成任务") {
		t.Fatal("clicking the caption text unexpectedly toggled completed tasks")
	}

	// Hide completed tasks by clicking the checkbox; the setting is persisted.
	d.click("显示已完成任务")
	d.repaint()
	if d.hasLabel("已完成任务") {
		t.Fatal("completed task is still shown after unchecking")
	}
	if v, _ := repo.Setting("list_show_completed"); v != "0" {
		t.Fatalf("list_show_completed = %q, want 0", v)
	}
	d.click("显示已完成任务")
	d.repaint()
	if !d.hasLabel("已完成任务") {
		t.Fatal("completed task did not come back")
	}
	if v, _ := repo.Setting("list_show_completed"); v != "1" {
		t.Fatalf("list_show_completed = %q, want 1", v)
	}
}

// hitAtY finds the nearest control named label on the horizontal band around y,
// so buttons in one row can be addressed when several rows share the label.
func (d *pageDriver) hitAtY(label string, y float32) gfx.Hit {
	d.t.Helper()
	var best gfx.Hit
	bestDist := float32(1e9)
	for _, hit := range d.driver.Snapshot().Hits {
		if hit.Label != label || hit.IsLabel || hit.Backdrop || hit.ID.IsZero() {
			continue
		}
		dist := hit.Bounds.Y + hit.Bounds.Height/2 - y
		if dist < 0 {
			dist = -dist
		}
		if dist < bestDist {
			best, bestDist = hit, dist
		}
	}
	if bestDist > 30 {
		d.t.Fatalf("no control labeled %q near y=%.1f", label, y)
	}
	return best
}

func (d *pageDriver) clickAtY(label string, y float32) {
	d.t.Helper()
	x, cy := center(d.hitAtY(label, y).Bounds)
	if err := d.driver.Click(x, cy); err != nil {
		d.t.Fatal(err)
	}
	if err := d.driver.Advance(0); err != nil {
		d.t.Fatal(err)
	}
}

func labelX(d *pageDriver, value string) float32 {
	d.t.Helper()
	for _, label := range d.driver.Snapshot().Labels {
		if label.Value == value {
			return label.Bounds.X
		}
	}
	d.t.Fatalf("no label %q", value)
	return 0
}

func labelY(d *pageDriver, value string) float32 {
	d.t.Helper()
	for _, label := range d.driver.Snapshot().Labels {
		if label.Value == value {
			return label.Bounds.Y
		}
	}
	d.t.Fatalf("no label %q", value)
	return 0
}

func (d *pageDriver) clickLabel(value string) {
	d.t.Helper()
	for _, label := range d.driver.Snapshot().Labels {
		if label.Value == value {
			x, y := center(label.Bounds)
			if err := d.driver.Click(x, y); err != nil {
				d.t.Fatal(err)
			}
			if err := d.driver.Advance(0); err != nil {
				d.t.Fatal(err)
			}
			return
		}
	}
	d.t.Fatalf("no label %q", value)
}

func TestNewTaskShortcut(t *testing.T) {
	m, repo := newModel(t)
	d := openPage(t, m)
	if d.has("AI") {
		t.Fatal("titlebar should not carry a redundant AI quick-create button")
	}

	// Plain "n" and wrong modifiers must not open the editor.
	handled, err := d.driver.ShortcutChord(0, 'n')
	if err != nil || handled {
		t.Fatalf("unmodified n should not be handled: handled=%t err=%v", handled, err)
	}
	handled, err = d.driver.ShortcutChord(gfx.ModifierShift, 'n')
	if err != nil || handled {
		t.Fatalf("Shift+n should not be handled: handled=%t err=%v", handled, err)
	}
	if d.hasLabel("新建任务") {
		t.Fatal("editor should not be open before the shortcut")
	}

	// Primary modifier is Cmd on macOS and Ctrl on Windows/Linux.
	handled, err = d.driver.ShortcutChord(keymap.Primary, 'N')
	if err != nil || !handled {
		t.Fatalf("primary+N should be handled: handled=%t err=%v", handled, err)
	}
	d.repaint()
	if !d.hasLabel("新建任务") {
		t.Fatal("primary+N should open a new-task editor")
	}

	d.typeInto("标题", "快捷键创建的任务")
	// Pressing the shortcut with a draft open must not discard it.
	handled, err = d.driver.ShortcutChord(keymap.Primary, 'n')
	if err != nil || !handled {
		t.Fatalf("shortcut with editor open should be handled: handled=%t err=%v", handled, err)
	}
	d.repaint()
	d.click("保存")
	waitForLabel(d, "快捷键创建的任务")
	tasks, err := repo.Search("快捷键创建的任务", model.Q2, "")
	if err != nil || len(tasks) != 1 {
		t.Fatalf("shortcut-created task was not saved in Q2: tasks=%v err=%v", tasks, err)
	}
}

// rightClick issues a secondary-pointer click at the centre of a control.
func (d *pageDriver) rightClick(label string) {
	d.t.Helper()
	x, y := center(d.hit(label).Bounds)
	if err := d.driver.ClickButton(x, y, gfx.PointerButtonSecondary); err != nil {
		d.t.Fatal(err)
	}
	if err := d.driver.Advance(0); err != nil {
		d.t.Fatal(err)
	}
}

func TestTaskContextMenu(t *testing.T) {
	m, repo := newModel(t)
	task := &model.Task{Title: "右键任务", Quadrant: model.Q1}
	if err := repo.Create(task); err != nil {
		t.Fatal(err)
	}
	d := openPage(t, m)

	// Edit through the context menu.
	d.rightClick("右键任务")
	if !d.has("编辑任务") || !d.has("删除") {
		t.Fatal("context menu did not offer edit and delete")
	}
	d.click("编辑任务")
	d.repaint()
	if !d.hasLabel("编辑任务") {
		t.Fatal("context menu edit did not open the editor")
	}
	if err := d.driver.Key(gfx.KeyEscape, 0); err != nil {
		t.Fatal(err)
	}
	d.repaint()

	// Delete through the context menu.
	d.rightClick("右键任务")
	d.click("删除")
	d.repaint()
	if d.hasLabel("右键任务") {
		t.Fatal("deleted task is still on the board")
	}
	trash, err := repo.Trash()
	if err != nil || len(trash) != 1 || trash[0].Title != "右键任务" {
		t.Fatalf("context menu delete = %+v, %v; want the task in trash", trash, err)
	}

	// In minimal layout the detail chip is hidden, so the menu offers Details.
	if err := repo.RestoreTask(task.ID); err != nil {
		t.Fatal(err)
	}
	d.click("设置")
	d.repaint()
	d.click("极简")
	d.repaint()
	d.click("看板")
	d.repaint()
	d.rightClick("右键任务")
	if !d.has("详情") {
		t.Fatal("minimal layout context menu should offer Details")
	}
	d.click("详情")
	d.repaint()
	if !d.hasLabel("备注") {
		t.Fatal("context menu Details did not open the detail popover")
	}
}

func TestEditorEditSyncsTags(t *testing.T) {
	m, repo := newModel(t)
	task := &model.Task{Title: "带标签任务", Quadrant: model.Q2}
	if err := repo.Create(task); err != nil {
		t.Fatal(err)
	}
	if err := repo.AttachTag(task.ID, "旧标签"); err != nil {
		t.Fatal(err)
	}
	d := openPage(t, m)

	d.rightClick("带标签任务")
	d.click("编辑任务")
	d.repaint()
	d.replaceInto("标签", "新标签")
	d.click("保存")
	d.repaint()

	stored, err := repo.Get(task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(stored.Tags) != 1 || stored.Tags[0].Name != "新标签" {
		t.Fatalf("edited tags = %+v, want only 新标签", stored.Tags)
	}
	if d.hasLabel("#旧标签") || !d.hasLabel("#新标签") {
		t.Fatal("board did not reflect the synced tags")
	}
}
