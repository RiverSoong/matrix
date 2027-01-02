# Matrix · Eisenhower Matrix Task Manager

> Language / 语言：[简体中文](README.zh.md) · [English](README.md)

A local desktop task manager written in Go + [Viva](https://github.com/vivaui/viva). It sorts tasks into four quadrants along the "important / urgent" axes, with both a graphical UI and an MCP interface operating on the same data.

**The philosophy matters more than the software**: the matrix is not a tidying ritual for stuffing todos into four boxes. It separates three decisions — "should I do this?", "should it be now?", and "does it have to pass through my hands?" — so the loudest request and the most valuable work stop competing for the same slot.

## Product Philosophy

### The two axes and four quadrants

| Axis | Question | "Yes" signals |
| --- | --- | --- |
| **Important (I)** | Does it directly serve core goals, critical deliverables, long-term value, or carry irreversible risk? | Long-term loss, impact on the critical path, accumulating irreversible risk |
| **Urgent (U)** | Is there a non-negotiable near deadline, ongoing real loss, or an active blocker of the critical path? | Due today/tomorrow, ongoing loss of revenue/stability/health, others blocked waiting for the result |

| Quadrant | Strategy | What it means | Common misreading |
| --- | --- | --- | --- |
| Q1 Important & Urgent | **Do it now** | Real loss is happening or imminent; only action stops it | Treating Q1 as the normal state. Living in Q1 usually means no prevention, over-commitment, or being hijacked by other people's urgency |
| Q2 Important, Not Urgent | **Schedule it** | Where compounding returns live; the only quadrant that actively reduces future Q1 | Using it as a "someday" dump, or fabricating a deadline for every item |
| Q3 Urgent, Not Important | **Delegate it** | **Do not spend my deep-work time on it** — hand off, simplify, template, time-box or decline | Assuming delegation requires direct reports, or dumping a task without acceptance criteria |
| Q4 Neither | **Don't do it** | Actively decline low-value consumption; deleting is more honest than reorganising | Discarding tasks whose value is merely unclear yet |

Three rules: **judge importance before urgency** (being chased only proves urgency); **state "relative to whom" first** (quadrants are personal/role perspectives, not a team dispatch board); **ask or park ambiguous items in Q2 as "value to confirm"** instead of defaulting them to Q4.

The app's mechanics reinforce these rules: checking a task records the completion date and removes it from the board (the board shows only work needing a decision; the list keeps completed items at the bottom for review); Q2 has no mandatory external deadline (a scheduled slot and a definition of output beat manufactured urgency; the optional AI can suggest a scheduling date to help you start, never as evidence of importance or urgency); the trash keeps items for 30 days (making "no" reversible, with 30 days as the observation window for "I truly don't need this").

### General vs Engineering judgment criteria

The axes stay the same; the **evidence** changes:

| Scenario | Evidence of "Important" | Evidence of "Urgent" |
| --- | --- | --- |
| **General** (personal / office / business) | Health, finances, key relationships, long-term goals, legal/contractual risk, critical deliverables | Non-negotiable hard deadline, ongoing real loss, blocking someone's critical path |
| **Engineering** (software / technical teams) | Business value, system stability and data safety, security/compliance, critical-path dependencies, high-interest tech debt, team capability | Production SLA / P0·P1, immovable release windows, blocking teammates' integration or release, compliance deadlines, on-call response windows |

Four engineering-specific rules:

1. **"Blocking others" creates urgency; the breadth of the block creates importance**. An environment issue blocking one teammate is Q3; a broken build blocking five people's release is Q1.
2. **Tech debt is not automatically Q2**. Only debt that keeps raising cost without a hard deadline belongs in Q2; code cleanliness that serves no goal is Q4.
3. **"Product or the boss is chasing it" is an urgency signal, not an importance signal**. Check first whether it affects release, revenue, compliance or the critical path.
4. **Triage bugs by SLA**, not by the word "bug"; schedulable fixes go to Q2 with a `due` date.

### Role perspective: individuals and engineering teams

The matrix is "relative to me", not a team ticketing system. The same task can land in different quadrants for a lead and for an IC, and it works just as well for a single person with no reports. Example: 1 lead + 2 seniors + 2 devs (the same criteria apply to 4 devs + 1 QA + 1 ops, or any other role split):

- **Lead**: Q1 only for escalations requiring the lead and external commitment risk — do not absorb the whole team's Q1. Highest-leverage work is Q2 (architecture, roadmap, debt paydown, coaching, failure prevention). Q3 is **delegating downward**, with acceptance criteria, decision boundaries, deadline and context; when a member is in deep work, negotiate rescheduling rather than cutting in line.
- **Individual contributor**: no one to delegate downward to, yet Q3 still applies as **managing interruptions upward and sideways** — inserted requests, chat pings, cross-team help, covering meetings, ad-hoc data pulls. Clarify value and deadline basis, time-box into a fixed window, or escalate to the lead. Write Q2 (design, refactoring, tests, learning) into the matrix and align with the lead proactively, or Q3 will crowd it out.
- **Three team agreements**: one unique owner per task (use an `@name` tag); priority follows goals and blast radius, not rank or volume; delegation transfers decision boundaries too, avoiding both "assigned but afraid to act" and "unauthorised rework".

### Frequent questions (also classification rules)

- **Is "Delegate it" only for teams?** No. Delegation means *keeping someone else's urgency out of my deep-work time*: hand it to the right person, automate it, batch it in a fixed window, negotiate a downgrade, or decline politely. It applies to individuals and never assumes direct reports. ICs still have all four quadrants; their Q3 is managing interruptions upward and sideways.
- **Does it fit a 6-person team (4 devs + 1 QA + 1 ops)?** Yes, if each person maintains their own matrix and the team coordinates via `@owner`, role context and live workload. It does not replace iteration planning or a ticketing system. QA and ops apply the same two axes using their own duties and blast radius.
- **Big projects only, not chores?** It is a **priority and attention-allocation tool**. The right granularity is "worth a standalone decision about importance and urgency": do not track chores one by one (batch them into one Q3 item or automate / drop them as Q4), but it is not limited to big projects — health, learning, contractual risk and on-call all apply.
- **Is there a fifth "Investment" quadrant?** No. "Do it / Schedule it / Delegate it / Delete it" are the **action strategies** of the four quadrants; "Investment" (capacity building and prevention) is the **essence of Q2**, matching Covey's *Crises / Investment / Interruptions / Trivia* descriptions.
- **Does the matrix replace a requirements list?** No — it **complements** it. The requirements list is the complete, traceable system of record (source, acceptance criteria, workflow state, every item), while the matrix is a "relative to me/this role" attention layer that is deliberately capacity-limited and willing to delete. Preserve source IDs on import, import only items needing a triage decision, and write decisions back; cross-system sync is orchestrated by an external Agent + Skill/MCP, with no built-in requirements-sheet connector in the app.
- **How do you counter "humans gravitate to work with an explicit delivery date"?** Dated work has an endpoint and instant feedback, while Q2 has no natural finish line — so the more important work loses and the Q1 death spiral follows. `due` records a real external commitment only, never evidence of importance or urgency, and fabricating deadlines just converts Q2 into Q1. The optional AI's suggested date is a **scheduling aid**, not a commitment — never treat it as a reason to escalate a task. Give Q2 a **calendar block plus a verifiable next output** with periodic review; order by quadrant rather than date by default; reserve fixed team capacity for investment and prevention.
- **Personal vs team urgency, or not enough capacity?** Separate priority from feasibility. Rank team Q1 by "blast radius × irreversible loss × commitment rigidity" and queue explicitly. Needing 10 with 9 available allows short-term reallocation (with the future cost recorded); needing 10 with 3 is a commitment problem — renegotiate scope, deadline or resources instead of labelling it Q1 to pretend it is doable. A delegated task is re-evaluated against the receiver's duties, lands on one owner, and must never be chained onward indefinitely.

For full clause explanations, both naming schemes, role comparison tables, batch classification workflow and examples, see the Skill: [中文 `SKILL.md`](.claude/skills/eisenhower-matrix-mcp/SKILL.md) · [English `SKILL.en.md`](.claude/skills/eisenhower-matrix-mcp/SKILL.en.md).

## Features

- **Four-quadrant board**: independent scrolling per quadrant (scrollbar on hover), drag to move between quadrants, double-click a title to edit in place, right-click menu for edit / details / done / delete; checking done records the completion date and hides the task from the board.
- **List view**: grouped by quadrant, with a `+` at the right of each quadrant header to add a task directly into it; click column headers to sort (default / due / created / completed), completed tasks sink to the bottom; a "Completed" checkbox in the titlebar toggles whether completed items appear (list view only).
- **Task details**: "≡ Details" on the board and the notes/details cell in the list share one two-column sheet showing full title, quadrant, dates, tags and notes, with quick edit and completion toggle.
- **Statistics**: totals (including overdue), completion rate, quadrant distribution and a daily completion trend for the last 7 days.
- **Tag maintenance**: enter `A, B` / `A，B` / `A、B` to create multiple tags at once; rename (merging duplicates), delete and undo on the Tags page.
- **Trash**: soft delete preserves the task and its tags for 30 days; restore, purge or empty at any time; deletion toasts offer Undo.
- **Reminders**: due-date system notifications; expired trash cleanup runs on the same polling loop.
- **Appearance, palettes and language**: on the Settings page, **Theme** (follow system / light / dark) and **Palette** are peer rows. Pick one of seven quadrant colour presets (Classic, Deep Sea Blue, Graphite Black, Ink Green, Amber Brown, Purple Night, Morning White) directly from swatches; choosing **Custom** expands four inline `#RRGGBB` inputs that apply as soon as they are valid, with no drawer. Light bands automatically switch to dark text. Chinese and English, native window appearance synced.
- **Custom titlebar and dedicated Settings page**: view tabs (including the gear Settings tab), search and tag filter are merged into the window titlebar, eliminating the separate system titlebar. Infrequent choices such as the `中/En` language switch, appearance, palettes, layout, AI settings entry and MCP live on a dedicated scrollable Settings page. Drag blank titlebar space to move the window; narrow or compact layouts switch to icon tabs.
- **Four layouts** (Settings → Layout; compact by default on first launch, user choice persisted to the database and restored next time):
  - **Relaxed**: full text view tabs and wider spacing.
  - **Compact**: tighter board/list padding and margins, icon-only view tabs, compact toolbar (default).
  - **Minimal**: compact outer chrome, task rows keep only the completion checkbox and title, with row spacing slightly tighter than compact; details remain in the right-click menu.
  - **Custom**: shares Minimal's chrome and row spacing; the completion checkbox is always shown, while the remaining fields ("tags / details / due / created / completed") are selectable.
  - Row spacing strictly follows **Relaxed > Compact ≥ Minimal/Custom**.

## Automatic Updates

Matrix checks GitHub Releases for a newer stable version when you open the app and downloads the verified installer **silently** according to three independent tiers. Only when the installer is ready to replace the running app does an **Update ready** confirmation appear; click **Update now** to finish — no GitHub account or browser needed, so you can hand the app to someone else and it stays current.

- Three independent tiers in Settings → **Auto-update** (all on by default): **Automatic check** (silent startup check, at most once every 6 hours), **Automatic download** (silently download and verify the installer; requires automatic check), and **Automatic install** (confirm right before replacing the app; requires automatic download). Turning off automatic check stops all update requests. The confirmation offers **Skip this version** and **Not now**. **Check for updates** runs a manual check and lets you download & install on demand.
- Downloads are restricted to HTTPS hosts owned by the release (`api.github.com`, `github.com`, `objects.githubusercontent.com`, `release-assets.githubusercontent.com`) and verified against the release's `checksums.txt` (SHA-256 and size) before unpacking. Archive entries are checked for path traversal and symlinks. Verified installers are cached locally to avoid repeated downloads.
- The installer picks the archive matching your OS and architecture, installs it and restarts the app: a `.dmg` bundle on macOS, a `.zip` executable on Windows, and a `.tar.gz` binary on Linux (system package-manager installs are left to the package manager).
- **macOS Gatekeeper**: because release builds are ad-hoc signed, macOS may still block a newly installed app. The updater clears `com.apple.quarantine` automatically when possible. If macOS still refuses to launch the app (so you cannot reach any in-app update dialog), open Terminal and run `sudo xattr -d com.apple.quarantine /Applications/Matrix.app`. This recovery command is documented here and in the release notes, not displayed in the app.
- To prevent any outbound update request (air-gapped machines, CI), set `MATRIX_DISABLE_AUTO_UPDATE=1` before launching. No telemetry is sent; only release metadata and the chosen installer are fetched.

## AI Suggestions and the AI Settings Page (Optional)

Press **Cmd+N** (**Ctrl+N** on Windows/Linux) from any view to open the new-task editor. **Save only persists the draft as entered — it never calls an AI model.** To request a proposal, click **Smart suggest** (to the right of Save in the drawer footer; the close icon or backdrop dismisses the drawer); that same button shows **Analyzing…** while the model runs and becomes **Use** once the quadrant, one suggested tag, due date, owner and stars are shown for review. Clicking **Use** adopts them without a second API call, then Save. Suggestions cover **one tag and a due date** as well as the quadrant: the single tag is chosen from **existing tags first**, adding a new tag only when none fits, and **every task gets a suggested due date** (`YYYY-MM-DD`) so it is ready to act on — that date is a scheduling aid, never evidence of importance or urgency. **Suggestion text follows the UI language**: English in English mode with an English title, Simplified Chinese in Chinese mode with Chinese or mixed titles (English proper nouns kept as-is); reused existing tags and owner names always keep their original wording. Offline or failing endpoints still save into your chosen quadrant and show the suggestion error in the editor.

The dedicated **AI Settings page** (Settings → "AI settings page", the seventh view in the titlebar) brings four areas together:

1. **Endpoint resources**: manage **multiple OpenAI-compatible endpoints as resources** (named "Profile 1 / Profile 2 / Profile 3" by default, freely renameable). "Endpoint profiles" opens a two-column drawer — a list on the left to select, activate, add or delete entries, and a form on the right to edit the selected profile's name, Base URL, API key and model, with "Test connection". Profiles and keys stay in the local `~/.rskit/matrix/matrix.db`, never in source or logs.
2. **My role & team (context)**: record "Who I am / duties / skill boundaries", "Team members & responsibilities" and "Collaboration conventions", e.g. "Backend engineer moving to full-stack; @frontend is a full-stack engineer owning complex UI; simple frontend stays with me, complex frontend goes to @frontend". Saved context feeds both the desktop model and external agents.
3. **Live workload**: computed from `@owner` tags in the database — **pending, Q1, overdue and completed in the last 7 days** per person. Delegation favours a role match with reasonable backlog. Accepting a suggestion writes `@owner` onto the task so the workload updates as work progresses.
4. **Recommendation anchors (10 stars)**: quadrant confidence and owner fit are two orthogonal scores; the overall recommendation is the smaller of the two:
   - Urgent & important with a hard deadline or active loss: quadrant **9-10★**; important not urgent 7-8★; delegable urgent not important 6-8★ (9★ with a clear owner); neither 2-4★; under 5★ when details are missing.
   - Simple cross-skill frontend done by myself: owner fit **6★**; complex frontend handed to the right @frontend teammate: **9★**; pushing high-priority work onto an already overloaded person lowers the score.
   - Below **7★** overall, "Use" is weakened and the UI asks for a clearer title, due date or owner.

The AI Settings page also exposes an **AI request timeout** (default 120 s, configurable 10–600 s and persisted to the local database) so local models have enough time to load and compute. The desktop AI and MCP share the same `ai_context` and `workload`: `matrix_overview` returns both. Bulk imports and cross-system sync (e.g. Feishu sheets) remain the job of an external Agent + Skill; the built-in prompt mirrors the Skill's two-axis criteria, engineering scenarios and role rules. Local services such as Ollama keep data on your machine; cloud endpoints receive the task title, notes and context.

## Data Storage

Uses the pure-Go driver `modernc.org/sqlite` (no CGO) and stores everything in:

```
~/.rskit/matrix/matrix.db
```

Directory permissions are `0700`, kept outside the app bundle so reinstalling or rebuilding never loses data. On first launch, if `~/.rskit/matrix/matrix.db` does not exist, the app copies the legacy database from `os.UserConfigDir()/matrix/matrix.db` (macOS: `~/Library/Application Support/matrix/matrix.db`), leaving the original file intact.

Main tables: `tasks` (with `completed_at` and `deleted_at` for soft deletion), `tags`, `task_tags`, and `settings` (language, theme, palette and custom quadrant colours, layout, custom fields, list sort, completed toggle, AI timeout, MCP switch and port). The GUI and every MCP subcommand share the same database.

## MCP Interface

Enable the loopback Streamable HTTP service in "Settings → MCP interface" (default port `8765`, endpoint `http://127.0.0.1:8765/mcp`; the settings page does not display the loopback address). It keeps running while the window is hidden and stops when the app quits (`Cmd+Q`). An independent daemon is also available (shares the same database):

```bash
matrix mcp                 # stdio, newline-delimited JSON-RPC 2.0, ideal as an Agent MCP server
matrix mcp-http            # HTTP, default 127.0.0.1:8765 (loopback only, no token needed)
matrix mcp-http --local-token  # require the Bearer token for loopback requests too
matrix mcp-http 127.0.0.1:9000
matrix mcp-http --allow-remote 0.0.0.0:8765  # generates a persistent random Bearer token
```

Local (loopback) requests need no token by default, even if a token was previously generated for LAN access. Turn on "Require token for local access" in Settings (or `--local-token` on the CLI) to require a Bearer token on loopback too; a token is generated automatically when enabling it. Non-loopback connections always require a token and are refused when none is configured. The HTTP endpoint also checks browser `Origin` against the socket's local address (loopback sockets accept only loopback origins; non-loopback sockets accept only same-origin requests) to prevent DNS rebinding. For LAN access, enable "Allow LAN access" in Settings (generates/rotates a random Bearer token shown in the UI), or pass `--allow-remote` on the CLI (generates and persists a random token but never prints it to the startup log — view it in Settings, or supply your own with `--token <value>` / `MATRIX_MCP_TOKEN`). Configure your Agent with `"headers": {"Authorization": "Bearer <token>"}`. LAN HTTP has no TLS — use trusted networks only.

The protocol supports `initialize`, `ping`, `tools/list`, `tools/call`, `notifications/*` and batched requests, with 10 tools:

`matrix_overview`, `list_tasks`, `get_task`, `create_task`, `update_task`, `set_task_done`, `move_task`, `delete_task`, `batch_create_tasks`, `list_tags`.

`matrix_overview` returns quadrant counts, overdue/due-today numbers, tags, classification guidance, and the `ai_context` / `workload` shared with the desktop AI; `batch_create_tasks` imports a batch in one call. Agent connection details and scenario/role classification criteria are in the Skill documents above.

## Build and Run

```bash
make help                    # list all make targets
make run                     # start the desktop window (1080x720 by default)
make build                   # build to bin/matrix
make check                   # fmt + vet + tests + headless smoke test
make lint                    # golangci-lint (config .golangci.yml; CI pins v2.16.0)
make package                 # package macOS dist/Matrix.app
```

Equivalent native commands: `go run ./cmd/matrix`, `go build -o matrix ./cmd/matrix`, `go test ./...`, `go vet ./...`, `scripts/headless.sh`, `golangci-lint run`. CLI arguments: `-version`, `-help`, `mcp`, `mcp-http [addr]`. The default window is 1080x720 and the minimum supported layout is 720x520.

- Go 1.26.0, module path `github.com/riversoong/matrix`.
- The UI depends on a publicly resolvable version of `github.com/vivaui/viva` (pinned as a pseudo-version in `go.mod`, with no local `replace`), so `go build` / `go test` reproduce on a clean checkout.
- App icon assets are in `assets/`: `logo.svg` (vector source), `logo.png` (1024 master), `matrix.icns` and `matrix.iconset/` (macOS `.app`), `matrix.ico` (Windows), `linux/hicolor/<size>/apps/matrix.png` (Linux icon themes). The icon is one rounded matrix tile with priority decreasing from Q1 to Q4, Q1 accented by a coral checkmark for "Do it".

## Landing Page (Vercel)

`site/` is a static bilingual landing page (no framework, build step, backend, or key collection); `vercel.json` sets `outputDirectory: "site"`. Import this repository into Vercel and deploy directly, or preview locally with `python3 -m http.server 8000 --directory site` and open `http://localhost:8000`. The page only presents the philosophy, features and AI/MCP usage, linking to GitHub Releases and the docs.

## Packaging

`viva.toml` configures the bundle (name `Matrix`, ID `io.github.riversoong.rskit.matrix`, icon `assets/logo.png`, output `dist`):

```bash
viva package --sign-identity -    # ad-hoc signed dist/Matrix.app (valid on this Mac only)
open dist/Matrix.app
```

To distribute to other Macs, use Developer ID signing and notarization (`make package SIGN_IDENTITY="Developer ID Application: ..."`); `make package-dmg` produces a dmg.

Cross-platform targets:

```bash
make package-linux          # Linux arm64/amd64 tar.gz
make package-linux-deb      # Linux deb (ARCH=amd64 to select arch)
make package-windows        # Windows amd64/arm64 zip
make package-windows-nsis   # Windows NSIS installer (best run on Linux/Windows)
make package-all            # macOS app + all Linux/Windows architectures
```

Native equivalent: `viva package --target <darwin|linux|windows> --arch <arm64|amd64> --format <app|dmg|tar.gz|deb|zip|nsis>`. Unsigned Windows binaries trigger SmartScreen; formal distribution requires Authenticode signing.

## Directory Layout

```
.github/workflows/ CI and release workflows
cmd/matrix/        entry point, DB path/migration, MCP subcommands, reminder loop, headless build tag
internal/model/    task and tag domain types
internal/store/    SQLite persistence, soft delete and trash
internal/ai/       OpenAI-compatible client, context and live workload, dual-score prompt
internal/ui/       Viva pages: board, list, stats, tags, trash, AI settings page, settings and layouts
internal/mcp/      MCP protocol core, tools and stdio/HTTP transports
internal/remind/   due reminders and expired trash cleanup
internal/i18n/     Chinese/English strings
.claude/skills/    Agent classification & MCP skills (bilingual)
assets/            app icons: SVG/PNG, macOS icns, Windows ico, Linux hicolor
docs/              archived initial design/plan
scripts/           headless smoke test
site/              static bilingual landing page for Vercel
LICENSE            MIT license
Makefile           build, check and packaging targets
README.md / README.zh.md   English / Chinese documentation
vercel.json        Vercel deployment config (outputDirectory: site)
viva.toml          desktop app bundle config
```

Author: RiverSoong · License: [MIT](LICENSE)
