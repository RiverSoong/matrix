# Eisenhower Matrix — macOS 任务管理程序 (Viva/Go)

> 注：本文是项目初始设计与实施计划，归档作历史背景参考；当前功能、使用方式与分类判据以 [README.md](../README.md) / [README.zh.md](../README.zh.md) 和 `.claude/skills/eisenhower-matrix-mcp/` 为准。

## Context

从零构建一个 **艾森豪威尔矩阵（Eisenhower Matrix）** 任务管理桌面应用，主要面向 **macOS**。

艾森豪威尔矩阵按「紧急 × 重要」把任务分成四个象限，核心是逼使用者区分「紧急」与「重要」，把精力投到重要事项上：

| 象限 | 含义 | 处理策略 | 颜色 |
|---|---|---|---|
| Q1 重要且紧急 | 危机、截止日逼近 | **Do 立即做** | 红 |
| Q2 重要不紧急 | 规划、成长、预防 | **Schedule 排期做** | 绿 |
| Q3 紧急不重要 | 干扰、某些会议/邮件 | **Delegate 授权做** | 黄 |
| Q4 不紧急不重要 | 琐事、消遣 | **Delete 尽量不做** | 灰 |

**已确认的关键决策：**
- 交互形态：**经典 2×2 四象限看板**，任务可在象限间拖拽。
- 数据存储：**SQLite 本地库**（`modernc.org/sqlite`，纯 Go 免 CGO）。
- 首版功能：**核心四象限增删改查 + 拖拽**、**截止日期与提醒**、**标签/搜索/统计**。
- 界面语言：**中英双语可切换，默认中文**。
- macOS 系统集成（全局快捷键 / Dock 角标 / 菜单栏）：**首版不实现**，仅在文末「后续可选」留档。

---

## 架构

```
cmd/matrix/main.go        入口：store.Open → ui.NewModel → remind 调度 → ui.Run
internal/model/           领域类型 Task/Quadrant/Tag + 校验 + Touch
internal/store/           SQLite 仓储（schema + CRUD + 搜索 + 标签）—— 纯 Go，可单测
internal/i18n/            双语字典（ZH 默认，EN 可选）+ T()
internal/ui/              页面与组件：看板 / 列表 / 统计视图、任务编辑抽屉、拖拽
internal/remind/          到期提醒调度（30s 轮询 → app.SendNotification → MarkReminded）
```

**数据模型（SQLite）：**

```sql
CREATE TABLE tasks (
  id          INTEGER PRIMARY KEY AUTOINCREMENT,
  title       TEXT NOT NULL,
  notes       TEXT DEFAULT '',
  quadrant    INTEGER NOT NULL,           -- 1..4 (Q1..Q4)
  done        INTEGER NOT NULL DEFAULT 0,
  due         TEXT,                       -- ISO 日期 (YYYY-MM-DD)，可空
  remind_at   TEXT,                       -- 提醒时间，可空
  reminded    INTEGER NOT NULL DEFAULT 0, -- 是否已发过提醒，避免重复
  position    REAL NOT NULL DEFAULT 0,    -- 象限内排序（浮点，便于插入）
  created_at  TEXT NOT NULL,
  updated_at  TEXT NOT NULL,
  completed_at TEXT
);
CREATE TABLE tags ( id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL UNIQUE );
CREATE TABLE task_tags ( task_id INTEGER NOT NULL, tag_id INTEGER NOT NULL,
  PRIMARY KEY (task_id, tag_id),
  FOREIGN KEY (task_id) REFERENCES tasks(id) ON DELETE CASCADE,
  FOREIGN KEY (tag_id) REFERENCES tags(id) ON DELETE CASCADE );
CREATE INDEX idx_tasks_quadrant ON tasks(quadrant, position);
CREATE INDEX idx_tasks_due ON tasks(remind_at);
```

**页面结构（`internal/ui`）：**
- `Page(c vivaui.C)` 主渲染函数，读 model、写回变更；`refresh()` 在每页顶部从仓库重载。
- 顶部工具栏：标题、`Tabs` 视图切换（看板/列表/统计）、`TextField` 搜索、`Combobox` 标签筛选、`Choice` 语言切换、`Button` 新建。
- 看板：2×2 `Row/Column` 布局，每象限一张卡片（`Hit` + `DropTarget`），任务行（`Hit` + `DragSource`）内含完成 `Checkbox`、标题、截止日徽标、标签、右键 `ContextMenu`（编辑/删除）。
- 新建/编辑：右侧 `Drawer`，含标题 `TextField`、备注 `TextArea`、象限 `Choice`、截止日 `TextField`（YYYY-MM-DD）、标签 `TextField`（逗号分隔）。
- 列表/统计视图；统计含完成率进度条（自绘 `Draw`）、各象限分布、近 7 天完成数。
- 反馈：`Toaster`，删除给 `ShowAction(...,"Undo")` 撤销。

**提醒（`internal/remind`）：** 30s ticker 轮询 `repo.Due(now)` → `app.SendNotification` → `MarkReminded`，随窗口关闭停止。

---

## 实施步骤（当前状态）

1. **脚手架与模块布局** — 完成：`go.mod`（当前依赖公开可解析的 Viva 版本）、`cmd/matrix/main.go`。
2. **领域模型与 SQLite 存储层** — 完成：`internal/model`、`internal/store`（11 个测试）。
3. **i18n 双语字典** — 完成：`internal/i18n`（约 40 键，中英对照）。
4. **UI 主页面：四象限看板** — 完成：`internal/ui/page.go`、`board.go`、`helpers.go`。
5. **任务增删改查交互** — 完成：`internal/ui/model.go`、`editor.go`（Drawer 编辑、校验、撤销 toast）。
6. **拖拽切换象限** — 完成：`internal/ui/drag.go` + `DragState`/`DropTarget`，含拖拽测试。
7. **截止日与系统通知提醒** — 完成：`internal/remind` + `store.Due/MarkReminded`，含测试。
8. **标签/搜索/统计视图** — 完成：搜索框、标签筛选、列表视图、统计视图。
9. **双语切换与打磨验收** — 进行中：双语测试通过；`gofmt`/`go vet`/`go test ./...` 全绿。

---

## 验证（端到端）

1. **单元测试**：`go test ./... -count=1` 覆盖 `model`（校验/Touch）、`store`（增删改查/移动/搜索/标签/提醒）、`remind`（tick 去重/启停）、`ui`（新建、完成勾选、搜索、语言切换、列表/统计、空象限、拖拽移动，全部经 `app.Driver` 无窗口驱动）。
2. **静态检查**：`gofmt -l .`、`go vet ./...`、`go build ./...` 全干净。
3. **无头冒烟**：`VIVA_HEADLESS=1` 启动，确认布局无裁剪、控件可达、关键文案存在（待人工确认）。
4. **真实窗口**（需同意后开启）：`viva dev` 热重载，肉眼确认四象限拖拽手感、明暗主题、中英切换、系统通知。
5. **提醒**：造一条临近到期任务，确认到点收到 macOS 通知且不重复（待人工确认）。

---

## 后续可选（macOS 系统集成 — 首版不做，留档备查）

Viva 的 `app` 包在 macOS 上可支持，未来可加：
- **全局快捷键** `app.RegisterGlobalShortcut`（Carbon）：如 `Ctrl+Opt+N` 任意界面快速新建任务、`Ctrl+Opt+Space` 显示/隐藏窗口。
- **Dock 角标** `app.SetDockBadge`：在 Dock 图标显示未完成/今日到期任务数。
- **菜单栏/状态栏**（`WindowPanel`/`StatusAnchor`）：常驻菜单栏快捷入口，轻量查看今日待办。
- **系统通知点击/操作**、**剪贴板粘贴任务**、**拖放导入**（`OnFileDrop`）、**跟随系统明暗外观**（`SystemAppearance`/`WatchSystemAppearance`）、**减少动效**（`ReduceMotion`）。

> 注意：这些会引入原生生命周期/权限与额外资源，均为本机应用内能力，不影响服务器配置。