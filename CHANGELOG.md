# Changelog

## Unreleased

## 0.1.2

- MCP: add a separate "Require token for local access" switch (`mcp_local_token`, default off, CLI `--local-token`) so loopback requests need no Bearer token even after a LAN token was generated; non-loopback connections still always require one. Hide the loopback URL in the Settings page and show token controls whenever either local or LAN authentication is enabled. Add `HTTPOptions.RequireLocalToken`, loopback/LAN auth matrix tests, UI/i18n/SECURITY/Skill/README updates.
- UI: remove the macOS `sudo xattr -d com.apple.quarantine /Applications/Matrix.app` recovery command from every update dialog and from the installer's `update-hint.txt`; it is only meaningful when the app cannot launch, so it now lives solely in README/SECURITY/release notes.
- Release: automatically maintain every GitHub Release page with `generate_release_notes` plus a stable bilingual install/recovery section containing the macOS quarantine command and `checksums.txt` verification note.

## 0.1.1

- Updates: split auto-update into three independent settings (check / download / install), make automatic checking and downloading silent, cache verified installers, and show a dialog only when replacing the running app; manual checks still report their result. Add `settings` keys `auto_check` / `auto_download` / `auto_install` with legacy `auto_update` fallback, bilingual copy, docs and state-machine/UI tests.
- UI: decouple Save from AI classification — Save now only persists the editor draft, while "Smart suggest" is the sole AI trigger (preview → Use → Save); remove save-time classification state and dead `AISavedWithSuggestion` strings, sync i18n/README/Skill/site copy, and add regression tests asserting Save makes no model calls.

- Correctness: store timestamps in UTC with fixed nanosecond precision (migrating legacy local-offset rows), make reminder claims atomic across processes, wait for the reminder scheduler before closing the database, and redact the MCP Bearer token from startup logs.
- Concurrency: move MCP task creation, moves and batch imports into single `BEGIN IMMEDIATE` transactions; add HTTP write/idle timeouts and prefer the newest MCP protocol version on initialize.
- UI: surface persistence failures in a toast instead of dropping them, deduplicate shared quadrant headers, context menus and detail chips, and remove dead date-formatting code.
- Docs: align the English Skill with the current task-creation shortcuts, centralize the app version in `internal/version`, and document PR/commit conventions.
- Maintainability: centralize persisted setting keys in `internal/settings`, check `RowsAffected` on store writes, escape search `LIKE` wildcards, trim task titles on validation, unify MCP quadrant guidance from one table, validate Origin on non-loopback listeners, and propagate request cancellation into MCP tool calls (`-32800`).
- Quality gates: add `.golangci.yml`, pinned linter CI step, Issue/PR templates, and resolve all `errcheck` findings.
- Maintenance: add `make lint`, document the lint gate and minimum 720x520 layout, cover non-loopback Origin and request cancellation in `SECURITY.md`, expand CLI/i18n/settings/version tests, replace panicking `mustHex` with a safe fallback, and consolidate `store.Open` error cleanup.
- Refactor: split `internal/store/sqlite.go` into `sqlite.go` / `tasks.go` / `tags.go` / `settings.go`, split the MCP tool catalog into `catalog.go`, and group `ui.Model`'s 100 fields into six documented embedded state structs without changing behavior.
- Cleanup: remove unused `SetThemeMode` / `MCPError` methods and add regression tests for AI connection testing, save persistence failures, task context menus and editor tag syncing (UI coverage 84.6% -> 87.8%).
- Docs: correct the bilingual README and Skills — `--allow-remote` never prints the generated Bearer token to the startup log; align the Origin description with the current loopback/non-loopback checks.
- Refactor: replace the 12 scattered `applied*` mirror fields and `syncSettings` branch chain with one `appliedSettings` snapshot plus a declarative `settingDescriptors` table; unify MCP tool schema and dispatch into one `toolSpecs` registry.
- Updates: add a built-in updater that checks GitHub Releases on launch, verifies installers against published `checksums.txt` (SHA-256), and installs per platform (macOS dmg with automatic quarantine clearing plus a manual `sudo xattr -d com.apple.quarantine /Applications/Matrix.app` fallback, Windows zip helper, Linux tar.gz binary replacement). Add Settings toggle/manual check/skip version, `MATRIX_DISABLE_AUTO_UPDATE=1`, release `checksums.txt` generation, i18n, docs and regression tests.

- UI: removed the redundant titlebar AI quick-create button; task creation stays on Cmd/Ctrl+N and the quadrant `+` buttons, with AI classification and smart suggestions unchanged.
- MCP: optional LAN access with a generated, persisted 256-bit Bearer token (Settings toggle/rotate, CLI `--allow-remote` / `--token` / `MATRIX_MCP_TOKEN`), constant-time auth, and refusal of non-loopback connections when no token is configured; Settings lists every active non-loopback IPv4 address with its interface name; Skill and docs updated with Agent header examples.
- UI: redesigned the Statistics page as a scrollable card layout with equal-width KPI cards (including overdue), a full-width completion bar, adaptive quadrant distribution bars and a seven-day daily completion trend.
- Security: enforce `0600` on the SQLite database/WAL/SHM files; restrict `mcp-http` to loopback unless `--allow-remote` is given; fix DNS-rebinding origin check to use the socket's local address instead of `Host`; reject oversized MCP bodies with `413`; add `no-store`/`nosniff` headers; strip credentials from AI endpoint errors and handle query-bearing base URLs; tighten CI/Release permissions and pin the Viva CLI; add strict CSP and security headers to the static site.
- Infrastructure: CI (Linux/macOS/Windows `gofmt`, `go vet`, `go test -race`, `go build`, macOS headless smoke) and tag-triggered release packaging; `CONTRIBUTING.md`, `SECURITY.md`, `CHANGELOG.md`.
- i18n: split string tables into `keys.go` / `zh.go` / `en.go`, persist the selected UI language in settings, localize reminder notifications, and add a completeness test for adding new languages.
- Refactor: split `internal/ui/model.go` into `model.go` / `settings.go` / `tasks.go` and deduplicate the headless test driver helper.
- Docs: archive the initial plan into `docs/PLAN.md`, sync the MCP Skill and README with the dedicated Settings page and clarify suggested scheduling dates vs real commitments.

## 0.1.0

- Four-quadrant board with drag-and-drop, inline title editing, list, stats, tags, trash (30-day retention with undo) and reminder notifications.
- Custom titlebar, dedicated Settings page, bilingual UI (Chinese/English), system/light/dark appearance, seven palette presets with inline quadrant-colour customization, and four layout modes.
- Optional AI classification via OpenAI-compatible endpoints with configurable timeout, role/team context, live workload, dual 10-star scoring, one suggested tag (existing tags preferred), a suggested due date for every task, and UI-language-aware output.
- MCP interface (stdio and loopback HTTP) plus a bilingual Agent Skill for batch classification.
