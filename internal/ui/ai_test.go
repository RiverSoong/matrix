package ui_test

import (
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/riversoong/matrix/internal/ai"
	"github.com/riversoong/matrix/internal/model"
	"github.com/riversoong/matrix/internal/store"
	mui "github.com/riversoong/matrix/internal/ui"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"
	"github.com/vivaui/viva/keymap"
)

// openNewTask uses the primary+N shortcut, which is now the single entry point
// for creating a task from any view.
func openNewTask(d *pageDriver) {
	d.t.Helper()
	if _, err := d.driver.ShortcutChord(keymap.Primary, 'N'); err != nil {
		d.t.Fatal(err)
	}
	d.repaint()
}

// dismissEditorDrawer closes the editor drawer with Escape. The close icon and
// backdrop are covered by TestEditorDrawerDismissWithoutCancel; using a key
// event here keeps the AI language test independent of hit-test geometry.
func dismissEditorDrawer(d *pageDriver) {
	d.t.Helper()
	if err := d.driver.Key(gfx.KeyEscape, 0); err != nil {
		d.t.Fatal(err)
	}
	if err := d.driver.Advance(0); err != nil {
		d.t.Fatal(err)
	}
	d.repaint()
	if d.hasLabel("新建任务") || d.hasLabel("编辑任务") {
		d.t.Fatal("Escape should dismiss the editor drawer")
	}
}

func mockAIEndpoint(t *testing.T, quadrant int, reason string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []any{map[string]any{"message": map[string]any{
				"content": `{"quadrant":` + itoa(quadrant) + `,"reason":"` + reason + `"}`,
			}}},
		})
	}))
	t.Cleanup(srv.Close)
	return srv
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [8]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

func mockAIJSON(t *testing.T, content string, gotPrompt *string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Messages []struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"messages"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		if gotPrompt != nil && len(req.Messages) > 0 {
			*gotPrompt = req.Messages[0].Content
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []any{map[string]any{"message": map[string]any{"content": content}}},
		})
	}))
	t.Cleanup(srv.Close)
	return srv
}

func assertCleanLayout(d *pageDriver) {
	d.t.Helper()
	problems := headless.CheckLayout(d.driver.Snapshot())
	if len(problems) > 0 {
		var lines []string
		for _, p := range problems {
			lines = append(lines, string(p.Kind)+" "+p.Text+" "+p.Detail)
		}
		d.t.Fatalf("layout problems: %s", strings.Join(lines, "\n"))
	}
}

// drawerHit finds a control inside the editor drawer, ignoring same-named
// controls on the board underneath it.
func drawerHit(d *pageDriver, label, titleField string) gfx.Rect {
	d.t.Helper()
	left := d.hit(titleField).Bounds.X - 16
	hits := d.driver.Snapshot().Hits
	for i := len(hits) - 1; i >= 0; i-- {
		h := hits[i]
		if h.Label == label && !h.IsLabel && !h.Backdrop && !h.ID.IsZero() && h.Bounds.X >= left {
			return h.Bounds
		}
	}
	d.t.Fatalf("no control %q inside editor drawer (left=%.1f)", label, left)
	return gfx.Rect{}
}

func waitForLabel(d *pageDriver, want string) {
	d.t.Helper()
	for i := 0; i < 80; i++ {
		d.repaint()
		if d.hasLabel(want) {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	d.t.Fatalf("timed out waiting for label %q; labels=%v", want, labelsOf(d))
}

func waitForContainingLabel(d *pageDriver, want string) {
	d.t.Helper()
	for i := 0; i < 80; i++ {
		d.repaint()
		if strings.Contains(strings.Join(labelsOf(d), " | "), want) {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	d.t.Fatalf("timed out waiting for label containing %q; labels=%v", want, labelsOf(d))
}

func TestAIResourceListCRUD(t *testing.T) {
	repo, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = repo.Close() })
	if err := ai.Save(repo, ai.Config{
		Enabled:  true,
		ActiveID: "config-1",
		Profiles: []ai.Profile{{ID: "config-1", Name: "配置 1", BaseURL: "http://127.0.0.1:11434/v1", Model: "qwen"}},
	}); err != nil {
		t.Fatal(err)
	}
	m := mui.NewModel(repo)
	d := openPage(t, m)

	d.click("设置")
	d.repaint()
	d.click("AI 设置页")
	d.repaint()
	d.click("接口配置")
	d.repaint()
	if !d.has("配置 1") || !d.hasLabel("使用中") || d.has("激活") {
		t.Fatal("resource list should show the active profile without an Activate button")
	}

	// Add a second resource: it is created and activated immediately.
	d.click("新增配置")
	d.repaint()
	d.click("保存")
	d.repaint()
	cfg := ai.Load(repo)
	if len(cfg.Profiles) != 2 || cfg.ActiveID != cfg.Profiles[1].ID || cfg.Profiles[1].Name != "配置 2" {
		t.Fatalf("new profile was not created and activated: %+v", cfg)
	}

	// Edit the selected resource's name and endpoint through the form.
	d.click("设置")
	d.repaint()
	d.click("AI 设置页")
	d.repaint()
	d.click("接口配置")
	d.repaint()
	d.replaceInto("配置名称", "自建网关")
	d.replaceInto("http://host:11435/v1", "http://127.0.0.1:11435/v1")
	d.click("保存")
	d.repaint()
	cfg = ai.Load(repo)
	if cfg.Profiles[1].Name != "自建网关" || cfg.Profiles[1].BaseURL != "http://127.0.0.1:11435/v1" {
		t.Fatalf("form edit was not saved: %+v", cfg.Profiles[1])
	}

	// Delete the selected resource.
	d.click("设置")
	d.repaint()
	d.click("AI 设置页")
	d.repaint()
	d.click("接口配置")
	d.repaint()
	d.click("删除配置")
	d.click("保存")
	d.repaint()
	cfg = ai.Load(repo)
	if len(cfg.Profiles) != 1 || cfg.Profiles[0].Name != "配置 1" {
		t.Fatalf("delete did not remove the selected profile: %+v", cfg.Profiles)
	}
}

func TestAISuggestionRespectsSelectedProfile(t *testing.T) {
	first := mockAIEndpoint(t, 2, "排期做")
	second := mockAIEndpoint(t, 3, "限时处理")
	repo, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = repo.Close() })

	cfg := ai.Config{
		Enabled:  true,
		ActiveID: "config-1",
		Profiles: []ai.Profile{
			{ID: "config-1", Name: "配置 1", BaseURL: first.URL, APIKey: "sk-test-1", Model: "qwen4-35b-a3b-balanced"},
			{ID: "config-2", Name: "配置 2", BaseURL: second.URL, APIKey: "sk-test-1", Model: "qwen4-35b-a3b-balanced"},
		},
	}
	if err := ai.Save(repo, cfg); err != nil {
		t.Fatal(err)
	}
	m := mui.NewModel(repo)
	d := openPage(t, m)

	clickAddIn(d, "重要且紧急")
	d.typeInto("标题", "下季度架构演进")
	d.click("智能建议")
	waitForLabel(d, "象限：Q2")
	d.click("采用")
	d.click("保存")
	d.repaint()
	tasks, err := repo.Search("下季度架构演进", model.Q2, "")
	if err != nil || len(tasks) != 1 {
		t.Fatalf("accepted suggestion did not create a Q2 task: tasks=%v err=%v", tasks, err)
	}

	// Switch to the second profile through the AI config drawer.
	d.click("设置")
	d.repaint()
	d.click("AI 设置页")
	d.repaint()
	d.click("接口配置")
	d.repaint()
	d.click("配置 2")
	d.repaint()
	d.click("激活")
	d.repaint()
	d.click("保存")
	d.repaint()
	if got := ai.Load(repo).ActiveID; got != "config-2" {
		t.Fatalf("active profile = %q, want config-2", got)
	}
	d.click("看板")
	d.repaint()

	clickAddIn(d, "重要且紧急")
	d.typeInto("标题", "临时统计考勤")
	d.click("智能建议")
	waitForLabel(d, "象限：Q3")
	d.click("采用")
	d.click("保存")
	d.repaint()
	tasks, err = repo.Search("临时统计考勤", model.Q3, "")
	if err != nil || len(tasks) != 1 {
		t.Fatalf("second profile did not create a Q3 task: tasks=%v err=%v", tasks, err)
	}
}

func TestAIViewContextAndWorkload(t *testing.T) {
	repo, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = repo.Close() })
	if err := ai.Save(repo, ai.Config{
		Enabled:  true,
		ActiveID: "config-1",
		Profiles: []ai.Profile{{ID: "config-1", Name: "配置 1", BaseURL: "http://127.0.0.1:11434/v1", Model: "qwen"}},
	}); err != nil {
		t.Fatal(err)
	}
	task := model.Task{Title: "线上支付故障", Quadrant: model.Q1}
	if err := repo.Create(&task); err != nil {
		t.Fatal(err)
	}
	if err := repo.AttachTag(task.ID, "@前端工程师"); err != nil {
		t.Fatal(err)
	}
	m := mui.NewModel(repo)
	d := openPage(t, m)

	d.click("设置")
	d.repaint()
	d.click("AI 设置页")
	d.repaint()
	for _, label := range []string{"接口资源", "我的角色与团队（灵魂）", "实时负载（按 @负责人 标签统计）", "负责人", "待办", "逾期", "近 7 天完成"} {
		if !d.hasLabel(label) {
			t.Fatalf("AI settings page missing %q", label)
		}
	}
	if !d.hasLabel("@前端工程师") {
		t.Fatal("AI settings page did not show the @owner workload")
	}
	d.scroll(600)
	d.repaint()
	if !d.hasLabel("推荐指数锚点（满分 10 星）") {
		t.Fatal("AI settings page did not show the scoring anchors")
	}
	d.scroll(-600)
	d.repaint()
	d.typeInto("我是谁 / 岗位职责 / 技能边界", "后端工程师转全栈")
	d.typeInto("团队成员与分工", "前端工程师转全栈")
	d.click("保存上下文")
	d.repaint()
	if err := d.driver.Advance(time.Second); err != nil {
		t.Fatal(err)
	}
	d.repaint()
	ctx := ai.LoadContext(repo)
	if !strings.Contains(ctx.Role, "后端工程师转全栈") || !strings.Contains(ctx.Team, "前端工程师转全栈") {
		t.Fatalf("context not saved: %+v", ctx)
	}
	assertCleanLayout(d)
}

func TestSmartSuggestUsesContextAndSaveNeverCallsAI(t *testing.T) {
	var gotPrompt string
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		var req struct {
			Messages []struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"messages"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		if len(req.Messages) > 0 {
			gotPrompt = req.Messages[0].Content
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []any{map[string]any{"message": map[string]any{
				"content": `{"quadrant":3,"quadrant_confidence":9,"owner":"前端工程师","my_fit":6,"owner_fit":9,"reason":"复杂前端交给前端","tags":"@前端工程师"}`,
			}}},
		})
	}))
	t.Cleanup(srv.Close)
	repo, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = repo.Close() })
	if err := ai.Save(repo, ai.Config{
		Enabled:  true,
		ActiveID: "config-1",
		Profiles: []ai.Profile{{ID: "config-1", Name: "配置 1", BaseURL: srv.URL + "/v1", Model: "qwen"}},
	}); err != nil {
		t.Fatal(err)
	}
	if err := ai.SaveContext(repo, ai.Context{
		Role: "后端工程师转全栈", Team: "前端工程师转全栈", Conventions: "复杂前端交给前端",
	}); err != nil {
		t.Fatal(err)
	}
	task := model.Task{Title: "积压的旧前端单", Quadrant: model.Q2}
	if err := repo.Create(&task); err != nil {
		t.Fatal(err)
	}
	if err := repo.AttachTag(task.ID, "@前端工程师"); err != nil {
		t.Fatal(err)
	}
	m := mui.NewModel(repo)
	d := openPage(t, m)

	// Saving alone must persist the manually chosen quadrant without any AI call.
	openNewTask(d)
	if d.has("默认智能建议") {
		t.Fatal("there should be no default smart-suggest checkbox anymore")
	}
	d.typeInto("标题", "手动保存的任务")
	d.click("保存")
	waitForLabel(d, "手动保存的任务")
	tasks, err := repo.Search("手动保存的任务", model.Q2, "")
	if err != nil || len(tasks) != 1 {
		t.Fatalf("manual save did not persist into Q2: tasks=%v err=%v", tasks, err)
	}
	if got := calls.Load(); got != 0 {
		t.Fatalf("Save must not trigger AI analysis, got %d calls", got)
	}

	// Smart suggest is the only trigger; its preview reflects role context.
	openNewTask(d)
	d.typeInto("标题", "复杂前端改版")
	d.click("智能建议")
	waitForLabel(d, "象限：Q3")
	joined := strings.Join(labelsOf(d), " | ")
	for _, want := range []string{
		strings.Repeat("★", 9) + "☆ 9",
		"复杂前端交给前端",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("suggestion preview missing %q; got %q", want, joined)
		}
	}
	for _, want := range []string{"后端工程师转全栈", "前端工程师转全栈", "@前端工程师", "实时负载事实"} {
		if !strings.Contains(gotPrompt, want) {
			t.Fatalf("prompt missing context %q", want)
		}
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("expected exactly one AI call for Smart suggest, got %d", got)
	}
	d.click("采用")
	d.click("保存")
	waitForLabel(d, "复杂前端改版")
	if err := d.driver.Advance(7 * time.Second); err != nil {
		t.Fatal(err)
	}
	d.repaint()
	assertCleanLayout(d)
	tasks, err = repo.Search("复杂前端改版", model.Q3, "@前端工程师")
	if err != nil || len(tasks) != 1 {
		t.Fatalf("accepted suggestion was not saved with owner tag: tasks=%v err=%v", tasks, err)
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("Save after adoption must not call AI again, got %d calls", got)
	}
}

func TestAISuggestionSelfFitSixStars(t *testing.T) {
	srv := mockAIJSON(t, `{"quadrant":2,"quadrant_confidence":9,"owner":"","my_fit":6,"reason":"简单前端自己做"}`, nil)
	repo, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = repo.Close() })
	if err := ai.Save(repo, ai.Config{
		Enabled:  true,
		ActiveID: "config-1",
		Profiles: []ai.Profile{{ID: "config-1", Name: "配置 1", BaseURL: srv.URL + "/v1", Model: "qwen"}},
	}); err != nil {
		t.Fatal(err)
	}
	d := openPage(t, mui.NewModel(repo))
	openNewTask(d)
	d.typeInto("标题", "简单前端改色")
	d.click("智能建议")
	waitForLabel(d, "象限：Q2")
	joined := strings.Join(labelsOf(d), " | ")
	for _, want := range []string{
		"建议负责人：我自己",
		"归属匹配度：" + strings.Repeat("★", 6) + strings.Repeat("☆", 4) + " 6",
		"综合推荐：" + strings.Repeat("★", 6) + strings.Repeat("☆", 4) + " 6",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("self-fit suggestion missing %q; got %q", want, joined)
		}
	}
}

func labelsOf(d *pageDriver) []string {
	out := make([]string, 0, len(d.driver.Snapshot().Labels))
	for _, l := range d.driver.Snapshot().Labels {
		out = append(out, l.Value)
	}
	return out
}

func TestAISuggestionFailureAndSaveIsIndependent(t *testing.T) {
	fail := true
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if fail {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"error":{"message":"model unavailable"}}`))
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []any{map[string]any{"message": map[string]any{
				"content": `{"quadrant":4,"quadrant_confidence":8,"my_fit":7,"reason":"低价值琐事"}`,
			}}},
		})
	}))
	t.Cleanup(srv.Close)
	repo, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = repo.Close() })
	if err := ai.Save(repo, ai.Config{
		Enabled:  true,
		ActiveID: "config-1",
		Profiles: []ai.Profile{{ID: "config-1", Name: "配置 1", BaseURL: srv.URL + "/v1", Model: "qwen"}},
	}); err != nil {
		t.Fatal(err)
	}
	d := openPage(t, mui.NewModel(repo))

	// Save never touches the failing model.
	openNewTask(d)
	d.typeInto("标题", "直接保存的任务")
	d.click("保存")
	waitForLabel(d, "直接保存的任务")
	tasks, err := repo.Search("直接保存的任务", model.Q2, "")
	if err != nil || len(tasks) != 1 {
		t.Fatalf("task was not saved: tasks=%v err=%v", tasks, err)
	}
	if got := calls.Load(); got != 0 {
		t.Fatalf("Save must not call the model, got %d calls", got)
	}
	if strings.Contains(strings.Join(labelsOf(d), " | "), "建议失败") {
		t.Fatal("Save should not report a suggestion failure")
	}

	// A failing Smart suggest shows the error in the editor; Save still works.
	openNewTask(d)
	d.typeInto("标题", "断网时请求建议的任务")
	d.click("智能建议")
	waitForContainingLabel(d, "建议失败")
	d.click("保存")
	waitForLabel(d, "断网时请求建议的任务")
	tasks, err = repo.Search("断网时请求建议的任务", model.Q2, "")
	if err != nil || len(tasks) != 1 {
		t.Fatalf("task was not saved after a failed suggestion: tasks=%v err=%v", tasks, err)
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("expected one failed model call, got %d", got)
	}

	// Explicit preview + Use + Save should classify only once.
	fail = false
	openNewTask(d)
	d.typeInto("标题", "预览后保存的任务")
	d.click("智能建议")
	waitForLabel(d, "象限：Q4")
	d.click("采用")
	d.click("保存")
	waitForLabel(d, "预览后保存的任务")
	tasks, err = repo.Search("预览后保存的任务", model.Q4, "")
	if err != nil || len(tasks) != 1 || calls.Load() != 2 {
		t.Fatalf("previewed task should save without re-classifying: tasks=%v calls=%d err=%v", tasks, calls.Load(), err)
	}
}

func TestAISuggestionLowScoreHint(t *testing.T) {
	srv := mockAIJSON(t, `{"quadrant":2,"quadrant_confidence":5,"my_fit":5,"reason":"价值待确认"}`, nil)
	repo, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = repo.Close() })
	if err := ai.Save(repo, ai.Config{
		Enabled:  true,
		ActiveID: "config-1",
		Profiles: []ai.Profile{{ID: "config-1", Name: "配置 1", BaseURL: srv.URL + "/v1", Model: "qwen"}},
	}); err != nil {
		t.Fatal(err)
	}
	d := openPage(t, mui.NewModel(repo))
	openNewTask(d)
	d.typeInto("标题", "随便看看")
	d.click("智能建议")
	waitForLabel(d, "象限：Q2")
	if !d.hasLabel("信息不足，建议补全标题、截止日期或负责人后再采用") {
		t.Fatal("low-score suggestion should warn before adoption")
	}
}

func TestSmartSuggestInFooterAppliesTagsAndDue(t *testing.T) {
	var gotUser string
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		var req struct {
			Messages []struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"messages"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		gotUser = req.Messages[len(req.Messages)-1].Content
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []any{map[string]any{"message": map[string]any{
				"content": `{"quadrant":2,"quadrant_confidence":8,"my_fit":7,"reason":"排期做","tags":"架构, 新标签","due":"2026-12-30"}`,
			}}},
		})
	}))
	t.Cleanup(srv.Close)

	repo, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = repo.Close() })
	seed := &model.Task{Title: "已有任务", Quadrant: model.Q2}
	if err := repo.Create(seed); err != nil {
		t.Fatal(err)
	}
	if err := repo.AttachTag(seed.ID, "架构"); err != nil {
		t.Fatal(err)
	}
	if err := ai.Save(repo, ai.Config{
		Enabled:  true,
		ActiveID: "config-1",
		Profiles: []ai.Profile{{ID: "config-1", Name: "配置 1", BaseURL: srv.URL + "/v1", Model: "qwen"}},
	}); err != nil {
		t.Fatal(err)
	}
	d := openPage(t, mui.NewModel(repo))
	openNewTask(d)
	_ = d.driver.Advance(1_000_000_000)
	d.repaint()

	// The drawer is slightly wider than Viva's 384 default.
	if x := d.hit("标题").Bounds.X; x > 800 {
		t.Fatalf("editor drawer looks too narrow (title starts at x=%v)", x)
	}
	q := drawerHit(d, "重要且紧急", "标题").Width
	for _, name := range []string{"重要不紧急", "紧急不重要", "不紧急不重要"} {
		if w := drawerHit(d, name, "标题").Width; math.Abs(float64(w-q)) > 1 {
			t.Fatalf("Chinese quadrant buttons should have equal widths: %v vs %s=%v", q, name, w)
		}
	}
	// No Cancel button: the close icon and backdrop dismiss the drawer.
	// The AI trigger sits to the right of Save.
	if d.has("取消") || !d.has("智能建议") || d.hit("保存").Bounds.X >= d.hit("智能建议").Bounds.X {
		t.Fatal("footer should have Save followed by Smart suggest, with no Cancel button")
	}
	count := 0
	for _, h := range d.driver.Snapshot().Hits {
		if h.Label == "智能建议" && !h.IsLabel && !h.Backdrop {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("expected exactly one Smart suggest button, got %d", count)
	}

	d.typeInto("标题", "下季度架构演进")
	d.click("智能建议")
	waitForLabel(d, "象限：Q2")
	tableRows := [][2]string{
		{"象限：Q2", "象限置信度：★★★★★★★★☆☆ 8"},
		{"截止日期：2026-12-30", "标签：架构"},
		{"建议负责人：我自己", "归属匹配度：★★★★★★★☆☆☆ 7"},
		{"综合推荐：★★★★★★★☆☆☆ 7", ""},
	}
	for i, row := range tableRows {
		if !d.hasLabel(row[0]) || (row[1] != "" && !d.hasLabel(row[1])) {
			t.Fatalf("suggestion table is missing row %v", row)
		}
		if row[1] != "" && labelY(d, row[0]) != labelY(d, row[1]) {
			t.Fatalf("suggestion table row %v is not aligned", row)
		}
		if i > 0 && labelY(d, tableRows[i-1][0]) >= labelY(d, row[0]) {
			t.Fatalf("suggestion table rows are out of order: %v", tableRows)
		}
	}
	if !d.hasLabel("理由：排期做") || labelY(d, "理由：排期做") <= labelY(d, "综合推荐：★★★★★★★☆☆☆ 7") {
		t.Fatal("reason should sit below the suggestion table")
	}
	if labelY(d, "象限：Q2") <= d.hit("标签").Bounds.Y {
		t.Fatal("suggestion preview should sit below the tags input")
	}
	if d.hit("采用").Bounds.X <= d.hit("保存").Bounds.X {
		t.Fatal("Use should replace Smart suggest to the right of Save")
	}
	if !strings.Contains(gotUser, "已有标签（请优先从中选择，复用时保持原文不要翻译）：架构") {
		t.Fatalf("existing tags were not sent to the model: %s", gotUser)
	}

	d.click("采用")
	if !d.hasLabel("架构") || !d.hasLabel("2026-12-30") {
		t.Fatal("adopting the suggestion should fill tags and due date in the editor")
	}
	d.click("保存")
	waitForLabel(d, "下季度架构演进")

	tasks, err := repo.Search("下季度架构演进", model.Q2, "")
	if err != nil || len(tasks) != 1 {
		t.Fatalf("saved task not found: tasks=%v err=%v", tasks, err)
	}
	got := tasks[0]
	if got.Due == nil || got.Due.Format("2006-01-02") != "2026-12-30" {
		t.Fatalf("saved due = %v, want 2026-12-30", got.Due)
	}
	var names []string
	for _, tag := range got.Tags {
		names = append(names, tag.Name)
	}
	joined := strings.Join(names, ", ")
	if joined != "架构" {
		t.Fatalf("saved tags = %v, want only the existing tag 架构", names)
	}
	if calls != 1 {
		t.Fatalf("expected one model call, got %d", calls)
	}
}

func TestSmartSuggestButtonLifecycle(t *testing.T) {
	gate := make(chan struct{})
	release := sync.OnceFunc(func() { close(gate) })
	entered := make(chan struct{}, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case entered <- struct{}{}:
		default:
		}
		<-gate
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []any{map[string]any{"message": map[string]any{
				"content": `{"quadrant":2,"quadrant_confidence":8,"my_fit":7,"reason":"排期做","tags":"架构","due":"2026-12-30"}`,
			}}},
		})
	}))
	t.Cleanup(func() { release(); srv.Close() })

	repo, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = repo.Close() })
	if err := ai.Save(repo, ai.Config{
		Enabled:  true,
		ActiveID: "config-1",
		Profiles: []ai.Profile{{ID: "config-1", Name: "配置 1", BaseURL: srv.URL + "/v1", Model: "qwen"}},
	}); err != nil {
		t.Fatal(err)
	}
	d := openPage(t, mui.NewModel(repo))
	openNewTask(d)
	d.typeInto("标题", "下季度架构演进")
	if !d.has("智能建议") || d.has("正在分析…") || d.has("采用") {
		t.Fatalf("initial footer button should be Smart suggest: %v", labelsOf(d))
	}

	d.click("智能建议")
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("model request did not start")
	}
	d.repaint()
	if !d.has("正在分析…") || d.has("智能建议") || d.has("采用") {
		t.Fatalf("pending footer button should be Analyzing: %v", labelsOf(d))
	}

	release()
	waitForLabel(d, "象限：Q2")
	if !d.has("采用") || d.has("智能建议") || d.has("正在分析…") {
		t.Fatalf("ready footer button should be Use: %v", labelsOf(d))
	}
	if d.hit("采用").Bounds.X <= d.hit("保存").Bounds.X {
		t.Fatal("Use button should sit to the right of Save")
	}

	d.click("采用")
	d.repaint()
	if !d.has("智能建议") || d.has("采用") {
		t.Fatalf("footer button should return to Smart suggest after adoption: %v", labelsOf(d))
	}
}

func TestEditorDrawerDismissWithoutCancel(t *testing.T) {
	repo, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = repo.Close() })
	d := openPage(t, mui.NewModel(repo))

	openNewTask(d)
	if !d.hasLabel("新建任务") || !d.has("Close drawer") || d.has("取消") {
		t.Fatal("editor drawer should open with a Close icon and no Cancel button")
	}
	dismissEditorDrawer(d)
	openNewTask(d)
	d.repaint()
	if err := d.driver.Click(100, 300); err != nil {
		t.Fatal(err)
	}
	if err := d.driver.Advance(0); err != nil {
		t.Fatal(err)
	}
	d.repaint()
	if d.hasLabel("新建任务") {
		t.Fatal("clicking the backdrop should dismiss the editor drawer")
	}
}

func TestEditorAISuggestionLayoutAtMinWindow(t *testing.T) {
	srv := mockAIJSON(t, `{"quadrant":2,"quadrant_confidence":8,"my_fit":7,"reason":"排期做","tags":"架构, 新标签","due":"2026-12-30"}`, nil)
	repo, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = repo.Close() })
	if err := ai.Save(repo, ai.Config{
		Enabled:  true,
		ActiveID: "config-1",
		Profiles: []ai.Profile{{ID: "config-1", Name: "配置 1", BaseURL: srv.URL + "/v1", Model: "qwen"}},
	}); err != nil {
		t.Fatal(err)
	}
	d := newPageDriver(t, mui.NewModel(repo), 720, 520)

	openNewTask(d)
	_ = d.driver.Advance(1_000_000_000)
	d.repaint()
	assertCleanLayout(d)
	d.typeInto("标题", "下季度架构演进")
	d.click("智能建议")
	waitForLabel(d, "象限：Q2")
	_ = d.driver.Advance(1_000_000_000)
	d.repaint()
	// Scrolling the body to reveal the suggestion puts earlier fields' hit boxes
	// behind the drawer header; CheckLayout does not clip hit boxes by the scroll
	// viewport, so ignore that single expected collision.
	for _, p := range headless.CheckLayout(d.driver.Snapshot()) {
		if p.Kind == headless.LayoutCollide && p.Text == "Close drawer" {
			continue
		}
		t.Fatalf("layout problem: %s %s %s", p.Kind, p.Text, p.Detail)
	}
}

func TestAISuggestionTableEnglishLayout(t *testing.T) {
	srv := mockAIJSON(t, `{"quadrant":2,"quadrant_confidence":8,"my_fit":7,"reason":"Schedule it","tags":"架构","due":"2026-12-30"}`, nil)
	repo, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = repo.Close() })
	if err := ai.Save(repo, ai.Config{
		Enabled:  true,
		ActiveID: "config-1",
		Profiles: []ai.Profile{{ID: "config-1", Name: "配置 1", BaseURL: srv.URL + "/v1", Model: "qwen"}},
	}); err != nil {
		t.Fatal(err)
	}
	d := openPage(t, mui.NewModel(repo))
	d.click("设置")
	d.repaint()
	d.click("En")
	d.repaint()
	d.click("Board")
	d.repaint()
	openNewTask(d)
	_ = d.driver.Advance(1_000_000_000)
	d.repaint()
	assertCleanLayout(d)
	q1 := drawerHit(d, "Urgent & Important", "Title")
	q2 := drawerHit(d, "Important, Not Urgent", "Title")
	q3 := drawerHit(d, "Urgent, Not Important", "Title")
	q4 := drawerHit(d, "Not Urgent, Not Important", "Title")
	if q1.Y != q2.Y || q3.Y != q4.Y || q1.Y >= q3.Y {
		t.Fatalf("quadrant picker should be two rows of two: %v %v %v %v", q1, q2, q3, q4)
	}
	for _, q := range []gfx.Rect{q2, q3, q4} {
		if math.Abs(float64(q.Width-q1.Width)) > 1 {
			t.Fatalf("quadrant buttons should have equal widths: %v %v %v %v", q1, q2, q3, q4)
		}
	}
	if q1.Width < 200 || d.hit("Title").Bounds.Width < 480 {
		t.Fatalf("editor drawer is too narrow for English quadrant names: q1=%v title=%v", q1, d.hit("Title").Bounds)
	}
	if h := d.hit("Notes").Bounds.Height; h > 64 {
		t.Fatalf("notes field is still too tall: %v", h)
	}
	d.click("Urgent, Not Important")
	d.repaint()
	if !d.has("Urgent, Not Important") {
		t.Fatal("quadrant button should remain visible after selection")
	}
	d.typeInto("Title", "Plan")
	d.click("Smart suggest")
	waitForLabel(d, "Quadrant: Q2")
	assertCleanLayout(d)
	for _, want := range []string{
		"Confidence: ★★★★★★★★☆☆ 8", "Due date: 2026-12-30", "Tags: 架构",
		"Suggested owner: Myself", "Owner fit: ★★★★★★★☆☆☆ 7",
		"Overall: ★★★★★★★☆☆☆ 7", "Reason: Schedule it",
	} {
		if !d.hasLabel(want) {
			t.Fatalf("English suggestion table missing %q; got %v", want, labelsOf(d))
		}
	}
}

func TestAITimeoutSetting(t *testing.T) {
	repo, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = repo.Close() })
	if got := ai.LoadTimeoutSeconds(repo); got != ai.DefaultTimeoutSeconds {
		t.Fatalf("default timeout = %d, want %d", got, ai.DefaultTimeoutSeconds)
	}
	d := openPage(t, mui.NewModel(repo))
	d.click("设置")
	d.repaint()
	d.click("AI 设置页")
	d.repaint()
	if !d.has("请求超时（秒）") || !d.has("应用超时") {
		t.Fatal("AI settings page should expose the AI timeout control")
	}

	d.replaceInto("请求超时（秒）", "5")
	d.click("应用超时")
	d.repaint()
	if !d.hasLabel("超时需为 10–600 之间的整数 (10–600)") {
		t.Fatal("invalid timeout should show a range error")
	}
	if got := ai.LoadTimeoutSeconds(repo); got != ai.DefaultTimeoutSeconds {
		t.Fatalf("invalid timeout changed stored value to %d", got)
	}

	d.replaceInto("请求超时（秒）", "240")
	d.click("应用超时")
	d.repaint()
	if got := ai.LoadTimeoutSeconds(repo); got != 240 {
		t.Fatalf("saved timeout = %d, want 240", got)
	}
	if !d.hasLabel("240") {
		t.Fatal("settings page should show the saved timeout")
	}
}

func TestAISuggestionUsesUILanguage(t *testing.T) {
	users := make(chan string, 4)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Messages []struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"messages"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		users <- req.Messages[len(req.Messages)-1].Content
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []any{map[string]any{"message": map[string]any{
				"content": `{"quadrant":2,"quadrant_confidence":8,"my_fit":7,"reason":"排期做","due":"2026-12-30","tags":"架构"}`,
			}}},
		})
	}))
	t.Cleanup(srv.Close)
	repo, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = repo.Close() })
	if err := ai.Save(repo, ai.Config{
		Enabled:  true,
		ActiveID: "config-1",
		Profiles: []ai.Profile{{ID: "config-1", Name: "配置 1", BaseURL: srv.URL + "/v1", Model: "qwen"}},
	}); err != nil {
		t.Fatal(err)
	}
	d := openPage(t, mui.NewModel(repo))
	openNewTask(d)
	d.typeInto("标题", "修复 API REQ-123 故障")
	d.click("智能建议")
	waitForLabel(d, "象限：Q2")
	select {
	case got := <-users:
		if !strings.Contains(got, "界面语言：中文") || !strings.Contains(got, "标题语言：中英混合") {
			t.Fatalf("Chinese UI with mixed title did not set language context: %s", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for Chinese request")
	}

	dismissEditorDrawer(d)
	d.click("设置")
	d.repaint()
	if !d.has("En") {
		d.scroll(-2000)
		d.repaint()
	}
	d.click("En")
	d.repaint()
	d.click("Board")
	d.repaint()
	openNewTask(d)
	d.typeInto("Title", "Fix API outage")
	d.click("Smart suggest")
	waitForLabel(d, "Quadrant: Q2")
	select {
	case got := <-users:
		if !strings.Contains(got, "界面语言：English") || !strings.Contains(got, "标题语言：英文") {
			t.Fatalf("English UI with English title did not set language context: %s", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for English request")
	}
}

// writeFailRepo simulates a transient repository failure without closing the
// underlying database, so UI error paths can be driven deterministically.
type writeFailRepo struct {
	store.Repository
	fail atomic.Bool
}

func (r *writeFailRepo) Create(t *model.Task) error {
	if r.fail.Load() {
		return errors.New("write blocked")
	}
	return r.Repository.Create(t)
}

func (r *writeFailRepo) Get(id int64) (model.Task, error) {
	if r.fail.Load() {
		return model.Task{}, errors.New("read blocked")
	}
	return r.Repository.Get(id)
}

func TestAITestConnection(t *testing.T) {
	okSrv := mockAIEndpoint(t, 2, "排期做")
	failSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "upstream down", http.StatusInternalServerError)
	}))
	t.Cleanup(failSrv.Close)

	repo, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = repo.Close() })
	if err := ai.Save(repo, ai.Config{
		Enabled:  true,
		ActiveID: "p1",
		Profiles: []ai.Profile{{ID: "p1", Name: "网关", BaseURL: okSrv.URL + "/v1", Model: "qwen"}},
	}); err != nil {
		t.Fatal(err)
	}
	d := openPage(t, mui.NewModel(repo))
	d.click("设置")
	d.repaint()
	d.click("AI 设置页")
	d.repaint()
	d.click("接口配置")
	d.repaint()

	// Incomplete draft fails immediately without hitting the network.
	d.replaceInto("http://host:11435/v1", "")
	d.click("测试连接")
	d.repaint()
	if !d.hasLabel("连接失败: 尚未配置 AI 接口") {
		t.Fatal("incomplete profile did not report a missing endpoint")
	}

	// A working endpoint reports success.
	d.replaceInto("http://host:11435/v1", okSrv.URL+"/v1")
	d.click("测试连接")
	waitForStatus(d, "连接正常", 2*time.Second)

	// An upstream failure reports a short error instead of hanging.
	d.replaceInto("http://host:11435/v1", failSrv.URL+"/v1")
	d.click("测试连接")
	waitForStatusPrefix(d, "连接失败:", 2*time.Second)
}

// waitForStatus waits for an exact AI status label published by a background
// connection test, repainting until the async result is collected.
func waitForStatus(d *pageDriver, want string, timeout time.Duration) {
	d.t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		d.repaint()
		if d.hasLabel(want) {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	d.t.Fatalf("status %q never appeared", want)
}

func waitForStatusPrefix(d *pageDriver, prefix string, timeout time.Duration) {
	d.t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		d.repaint()
		for _, label := range d.driver.Snapshot().Labels {
			if strings.HasPrefix(label.Value, prefix) {
				return
			}
		}
		time.Sleep(5 * time.Millisecond)
	}
	d.t.Fatalf("status starting with %q never appeared", prefix)
}

func TestEditorSavePersistenceFailure(t *testing.T) {
	base, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = base.Close() })
	repo := &writeFailRepo{Repository: base}
	d := openPage(t, mui.NewModel(repo))

	openNewTask(d)
	d.typeInto("标题", "直接保存失败")
	repo.fail.Store(true)
	d.click("保存")
	d.repaint()
	if !d.hasLabel("write blocked") || !d.hasLabel("直接保存失败") {
		t.Fatal("save error did not keep the draft open with an error message")
	}
	tasks, err := base.All()
	if err != nil || len(tasks) != 0 {
		t.Fatalf("failed save wrote a task: %+v, %v", tasks, err)
	}
}

func TestAcceptedSuggestionPersistenceFailure(t *testing.T) {
	srv := mockAIJSON(t, `{"quadrant":2,"reason":"排期做"}`, nil)
	base, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = base.Close() })
	repo := &writeFailRepo{Repository: base}
	if err := ai.Save(repo, ai.Config{
		Enabled:  true,
		ActiveID: "p1",
		Profiles: []ai.Profile{{ID: "p1", Name: "网关", BaseURL: srv.URL + "/v1", Model: "qwen"}},
	}); err != nil {
		t.Fatal(err)
	}
	d := openPage(t, mui.NewModel(repo))

	// Saving an accepted suggestion reports persistence errors and keeps the
	// draft open instead of silently dropping the task.
	openNewTask(d)
	d.typeInto("标题", "采用建议后保存失败")
	d.click("智能建议")
	waitForLabel(d, "象限：Q2")
	d.click("采用")
	repo.fail.Store(true)
	d.click("保存")
	d.repaint()
	if !d.hasLabel("write blocked") {
		t.Fatal("save persistence failure was not reported")
	}
	tasks, err := base.All()
	if err != nil || len(tasks) != 0 {
		t.Fatalf("failed saves must not write tasks: %+v, %v", tasks, err)
	}
}
