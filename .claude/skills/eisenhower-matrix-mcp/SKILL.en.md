---
name: eisenhower-matrix-mcp-en
description: 'Manage Matrix (Eisenhower Matrix) tasks over MCP, classify a batch of tasks by importance/urgency into four quadrants and propose an execution order; covers general and engineering scenarios as well as lead/individual-contributor perspectives. Use when the user lists todos, wants task triage or quadrant classification, wants to import tasks into Matrix, or asks to query, create, update or complete Matrix tasks over MCP. 中文版本：SKILL.md'
---

# Matrix Task Planning and MCP Usage

The value of this Skill follows a strict order: **understand the product philosophy → classify by scenario and role → execute through MCP**. Tool calls are only the mechanism; wrong classification turns fast writes into noise.

> Language / 语言：[简体中文](SKILL.md) · [English](SKILL.en.md)

## 1. Product Philosophy (Read This First)

The Eisenhower Matrix is not a tidying exercise for sorting items into four boxes. It separates three decisions that are usually tangled together:

1. **Should I do this at all?** (Importance: does it materially serve my goals?)
2. **Should it be now?** (Urgency: does delay cause real loss?)
3. **Does it have to pass through my hands?** (Delegation and collaboration: can it be handed off, simplified or declined?)

"Who is shouting loudest", "how annoying it is to write", and "how busy I look" are not criteria. The matrix exists so the loudest request and the most valuable work stop competing for the same slot.

### Why the four quadrants mean what they mean

| Quadrant | Strategy | What it really means | Common misreading |
| --- | --- | --- | --- |
| Q1 Important & Urgent | **Do it now** | Loss is happening or imminent, and only action stops it | Treating Q1 as the normal state. Living in Q1 usually signals a broken system: no prevention, over-commitment, or being hijacked by other people's urgency |
| Q2 Important, Not Urgent | **Schedule it** | Where compounding returns live; the only quadrant that actively reduces future Q1 | Using it as a dumping ground for "someday", or stuffing every item with fabricated deadlines |
| Q3 Urgent, Not Important | **Delegate it** | **Do not spend my deep-work time on it** — not merely "hand it to a subordinate" | Assuming delegation requires direct reports, or dumping a task without acceptance criteria |
| Q4 Neither | **Don't do it** | Actively decline low-value consumption; deleting is more honest than reorganising | Discarding tasks whose value is simply not clear yet |

#### Two naming schemes: "Action strategy" vs "What the quadrant is"

The familiar verbs "Do it / Schedule it / Delegate it / Delete it" describe the **recommended action** for each quadrant, not the definition of the quadrant itself. Quadrants are always defined by Important × Urgent. Covey's descriptions of the four quadrants are often summarised as *Crises*, *Investment*, *Interruptions* and *Trivia* — **"Investment" is the essence of Q2, not a fifth quadrant**:

| Quadrant | Action strategy | Nature / alias | What the quadrant actually does |
| --- | --- | --- | --- |
| Q1 Important & Urgent | **Do it now** | Crises / deadline-driven problems | Stop the bleeding: loss is happening or imminent |
| Q2 Important, Not Urgent | **Schedule it** | **Investment / Capacity building / Prevention** | Compound returns: actively reduce future Q1 |
| Q3 Urgent, Not Important | **Delegate it** | Interruptions / Someone else's urgency | Strip it out of my deep-work time |
| Q4 Neither | **Don't do it** | Trivia / Busywork | Decline: delete or automate low-value consumption |

#### What "Delegate it" means universally (no hierarchy assumed)

**Delegation = moving execution authority and decision boundaries out of my deep-work time**, *not* "a manager handing work to a subordinate". This is a **personal / role-based** tool: it works for individuals as well as teams. In general, Q3 has five exits, in priority order:

1. **Hand it to the right person** (delegate downward/sideways in a team; outsource or ask the requester to self-serve with a template when working alone);
2. **Automate or systematise it** (script, template, scheduled job, self-service docs);
3. **Time-boxed batching** (handle in a fixed window instead of being interrupted continuously);
4. **Negotiate a downgrade** (clarify value, deadline and scheduling cost; delay or reduce scope);
5. **Decline politely / explicitly not do it**.

So "no direct reports means no Q3" is a misreading; Q3 applies to ICs, freelancers and personal life alike.

#### Granularity: not a chores list, and not only for big projects

The right granularity is **"anything worth a standalone decision about importance and urgency"** — work that occupies a block of attention, affects goals, or blocks others. It does not track chores one by one, nor is it limited to "big projects": health, learning, contractual risk and on-call response all apply.

- **Three things that do not enter**: sub-15–30-minute items with no independent goal impact; an already-decomposed pure execution checklist; batchable messages/approvals. Merge them into one time-boxed Q3 item, or automate / drop them as Q4.
- **One-line check**: "Do I need to decide separately whether and when to do this?" If no, it does not deserve a quadrant slot.

#### Cognitive bias: humans gravitate to work with an explicit delivery date

Dated work has an endpoint, an acceptance condition, immediate feedback and an easy answer to "what are you shipping?". Q2 work — architecture, prevention, learning, health, relationships — has no natural finish line, so **the more important work is quietly crowded out by the merely dated work**. The long-term result is an empty Q2 and an ever-growing Q1: a systemic decision failure, not a willpower failure.

Counter this bias in every triage and scheduling pass:

1. **A date is not evidence for either axis**: `due` records a real external commitment only. It does not prove importance or urgency (a self-imposed "this week" is not urgent), and the absence of a date never downgrades Q2 or justifies Q4.
2. **Do not fabricate deadlines for Q2**: turning "schedule it" into "invent a due date" converts Q2 into Q1 wholesale and destroys prevention capacity. Q2 needs a **calendar block plus a verifiable next output** (e.g. "draft the proposal this week", "cover payment paths with tests this iteration") and a periodic review, not a breach date.
3. **Do not rank the whole world by date**: default ordering should follow quadrant and deliberate position so Q2 stays visible; sorting by `due` is fine inside an already-scheduled set, never as a global priority rule.
4. **Protect Q2 with team policy**: reserve fixed capacity for investment and prevention (e.g. a set share of each iteration or a fixed time window). Any team that ranks purely by delivery dates will never fund debt paydown, testing or observability.

#### Complement to a requirements list / backlog, not a replacement

The matrix is an **attention decision view**, not a requirements ledger. A requirements list (requirements pool, iteration backlog, Feishu/ticket table) is the **system of record**. They have different jobs and cannot replace each other:

| | Requirements list / Backlog | Eisenhower Matrix (Matrix) |
| --- | --- | --- |
| Question answered | What exists, where it came from, acceptance criteria, workflow state | Where to spend my attention now/this week: do, schedule, delegate or decline |
| Nature | Complete, traceable record; can hold thousands of flat items | "Relative to me/this role" triage layer; deliberately capacity-limited and willing to delete |
| Same requirement | One shared team fact | May land in a different quadrant for each role |
| Out of scope | Does not make daily attention choices for an individual | Does not run review, acceptance, release, contract or change workflows; not a full requirements store |

How they work together:

1. **Facts in the requirements list, decisions in the matrix**: keep the source ID or link (e.g. `REQ-123`) in `notes` or a tag so a short matrix item stays traceable.
2. **Filter by granularity, never bulk-dump**: only import items that need a standalone importance/urgency decision; pouring an entire requirements sheet into the matrix just manufactures noise.
3. **Write decisions back to avoid drift**: when an item is Q4, delegated or needs renegotiation, update the requirements list's status (rejected / reassigned / needs negotiation) accordingly; keep scheduling and resizing authoritative in one place.
4. **Fact conflicts go to commitment negotiation**: if the requirements list has a customer commitment while the matrix says Q4 or capacity is short, do not just flip a quadrant — escalate to a deadline extension, scope reduction or added resources as described in capacity arbitration.
5. **Sync is orchestrated by an external Agent + Skill/MCP**: the app keeps deterministic local state and has no built-in requirements-sheet connector; e.g. `lark-cli` reads the sheet → this Skill classifies → MCP writes to Matrix, or matrix decisions are written back to the sheet.

The app's mechanics reinforce the same philosophy:

- **Checking a task removes it from the board and records the completion date**: the board shows only work that still needs a decision; completion is confirmation, not hoarding. The list keeps completed items at the bottom for review.
- **Q2 does not require a due date**: important work needs a scheduled slot and a definition of output, not manufactured urgency. Set `due` only on a real commitment; a Q2 task that slips past its date escalates to Q1.
- **The trash keeps items for 30 days**: lowers the emotional cost of saying no and makes Q4 deletions reversible; 30 days is the observation window for "I really don't need this".
- **MCP and the desktop app share one SQLite file**: triage in the UI or in bulk via an Agent with the same semantics and the same data.

### The two axes (universal definitions)

| Axis | Question | "Yes" signals | "No" signals |
| --- | --- | --- | --- |
| **Important (I)** | Does it directly serve core goals, critical deliverables, long-term value, or carry irreversible risk? | Long-term loss, impact on the critical path, accumulating irreversible risk | No identifiable effect on goals; merely "someone wants someone to do it" |
| **Urgent (U)** | Is there a non-negotiable near deadline, ongoing real loss, or an active blocker of the critical path? | Due today/tomorrow, ongoing loss of revenue/stability/health, others blocked waiting for the result | A self-imposed "do it this week", a negotiable date, or merely being mentioned repeatedly |

**Three rules that never change**:

1. **Judge importance first, urgency second**. Urgent ≠ important. Being chased only proves urgency, never importance.
2. **State "relative to whom" before classifying**. The matrix is a personal / role-based decision tool; the same task can land in different quadrants for a lead and for an IC. Decide who "I" is first.
3. **Do not guess when information is missing**. Ask, or place it in Q2 with `notes` marking "value to confirm". Never default an ambiguous item into Q4 just to look tidy.

## 2. Scenario Split: General vs Engineering

The axes stay the same, but the **evidence** for importance and urgency differs. Identify the scenario before applying its table.

### 2.1 General (personal life, general office, business)

- **Important =** health, finances, key relationships, long-term career goals, irreversible legal/contractual risk, critical deliverables.
- **Urgent =** non-negotiable hard deadline, ongoing real loss, blocking someone else's critical path.

| Quadrant | Typical tasks | Why |
| --- | --- | --- |
| Q1 | Production incident, contract/report due tomorrow, overdue core delivery, sudden health or legal issue | Affects core goals and the deadline cannot move |
| Q2 | Quarterly planning, habit/system building, learning, exercise, relationship maintenance, preventive backups | Compounds over time; requires deliberate scheduling |
| Q3 | Ad-hoc meetings, attendance spreadsheets requested by the group, forwarding an already-written notice, approvals and expenses, most instant messages | Time-bound or pushed by someone, but produces no core output of my own |
| Q4 | Scrolling feeds, aimless browsing, cancellable subscription reminders, noisy chat, low-value repetitive tidying | Serves neither goals nor a deadline |

### 2.2 Engineering (software development, technical teams)

- **Important =** business value, system stability and data safety, security/compliance, critical-path dependencies, irreversible technical debt that raises future cost, team capability.
- **Urgent =** production SLA / P0·P1 incidents, immovable release windows, actively blocking teammates' integration or release, contractual/compliance deadlines, on-call response windows.

| Quadrant | Typical tasks | Why |
| --- | --- | --- |
| Q1 | Fixing failing production payments, a broken build blocking the whole release, an actively exploited vulnerability, same-day compliance sign-off for launch | Real loss under way or an immovable release window |
| Q2 | Architecture evolution, paying down high-interest debt, test/CI speedup, observability, capacity planning, design docs, review standards, skill growth | Determines future delivery speed and stability, but must be scheduled |
| Q3 | Ad-hoc questions, helping someone debug an environment, non-critical review meetings, @mentions, one-off data pulls, covering a meeting, automatable inspection reports, approval workflows | Interrupts deep work but can be handed off, batched or negotiated |
| Q4 | Meetings without an agenda, inconclusive debates, repetitive manual ops (should be automated or deleted), over-polishing non-critical details, treating tech-news browsing as work | No identifiable delivery value |

#### Engineering-specific rules

1. **"Blocking others" creates urgency; the breadth of the block creates importance**. An environment issue blocking one teammate is Q3; a broken build blocking five people's release is Q1.
2. **Tech debt is not automatically Q2**. Only debt that keeps raising maintenance/incident cost without a hard deadline belongs in Q2; code cleanliness that does not serve a goal is Q4.
3. **"Product or the boss is chasing it" is an urgency signal, not an importance signal**. Check first whether it affects release, revenue, compliance or the critical path before deciding between Q1 and Q3.
4. **Triage bugs by SLA, not by the word "bug"**. Core-path bugs touching SLA go to Q1; schedulable fixes go to Q2 with a `due`; low-value edge cases go to Q4 or get closed.
5. **Separate on-call days from deep-work days**. Interruptions during an on-call shift are part of that role's duties; do not let them pollute deep-work scheduling. Use a tag such as `oncall` to mark them.
6. **Delegation is not dropping a task over the fence**. Always include acceptance criteria, decision boundaries, a deadline and context; otherwise you are transferring uncertainty and manufacturing rework.

## 3. Role Perspective: Individual, Lead and IC (Including Engineering Teams)

**The matrix is a "relative to me" decision tool, not a team ticketing system or a shared schedule.** An item's quadrant depends on "relative to whom" and that role's responsibilities, not on the task title. Take a typical six-person engineering team (4 devs + 1 QA + 1 ops, with a lead/deputy lead) as an example: each person maintains their own matrix, while the team coordinates via `@owner` tags, role context and live workload.

- **QA role**: immovable regression/release validation windows are Q1; automation coverage, test design and quality gates are Q2; ad-hoc reproduction help and manual data pulls are Q3; inconclusive arguments and repetitive hand-clicking are Q4.
- **Ops role**: on-call incident mitigation is Q1 or Q3 depending on blast radius (in-role interruptions are not automatically Q2 for personal projects); capacity planning, runbooks and observability are Q2; one-off environment checks and permission grants are Q3; scriptable repetitive inspections get automated or fall to Q4.

### The lead's quadrants

| Quadrant | What belongs here | Key constraint |
| --- | --- | --- |
| Q1 | Escalations only the lead can resolve, external commitment risk, critical staffing/release blockers | Do not absorb the whole team's Q1. When a lead hoards Q1, the team loses its Q2 |
| Q2 | Architecture and roadmap, debt paydown, coaching, hiring, failure prevention, review standards | Highest-leverage work for a lead; protect the team's Q2 from Q3 interruptions by policy |
| Q3 | **Delegating downward (Delegate it)**, cross-team coordination, non-critical meetings, approvals | Delegate with context and acceptance criteria; when a member is deep in Q1/Q2, negotiate rescheduling instead of cutting in line |
| Q4 | Meetings with no decision, duplicate status reports, syncs that could be async | Cancel or move to async |

### The individual contributor's quadrants

**ICs have all four quadrants too, not three.** Having no one to delegate downward to only removes the downward-assignment move; it does not remove Q3. For an IC, Q3 is **managing interruptions upward and sideways**:

| Quadrant | What belongs here | Key moves |
| --- | --- | --- |
| Q1 | Production incidents in owned modules, same-day PRs blocking others, explicit non-negotiable critical deliveries | Verify it truly blocks the critical path; "the lead chased me" only proves urgency |
| Q2 | Design, refactoring, automated tests, observability, learning, documentation | Write it into the matrix and align with the lead proactively, or Q3 will crowd it out |
| Q3 | Inserted requests, chat pings, cross-team help, ad-hoc data pulls, covering meetings, API questions | Clarify goal and acceptance criteria, ask for the deadline and its priority basis, batch interruptions into a fixed window, escalate to the lead when needed, or decline politely |
| Q4 | Chat scrolling, aimless browsing, repetitive manual tidying, scriptable routine ops | Decline, automate, or explicitly drop |

### Three team-level agreements

1. **One owner per task; execution and sign-off may differ**: every task has exactly one accountable executor, while "who does it" and "who accepts it" can be different people. Use an `@name` tag in MCP to mark the owner.
2. **Priority follows goals and blast radius, not rank or volume**: when a lead assigns something to Q1, state what is affected, why the date cannot move, and who is blocked; members may push back with the cost of context switching.
3. **Delegation transfers decision boundaries too**: tell the receiver what they can decide alone and what must be escalated, avoiding both "assigned but afraid to act" and "unauthorised rework".

### Personal urgency vs team urgency: capacity arbitration

"Urgent to me" and "urgent for the team" are different claims. The two axes judge **priority**; capacity judges **feasibility**. Keep them separate:

1. **Validate personal urgency first**: real loss / non-negotiable deadline / critical-path blocker, or anxiety caused by being chased? Only the former can be Q1.
2. **Add a third variable when escalating to the team — capacity**: when several people have Q1 at once, rank by "blast radius × irreversible loss × commitment rigidity", not by rank or volume. An individual Q1 is not automatically a team Q1.
3. **When the team is overloaded, make trade-offs explicit**: reschedule existing Q2, reduce scope or renegotiate the date, or queue visibly and state the waiting cost. Do not silently cut in line or let individuals quietly absorb the overload. "What gets squeezed out, and at what cost" must be decided by the owner / lead.
4. **Feasibility check (needing 10 with 9 available is not the same as needing 10 with 3)**:
   - Need 10 / have 9: short-term reallocation can work (pull people, overtime, cut Q2), but record that you are borrowing from future stability and future Q1.
   - Need 10 / have 3: no priority label creates capacity. **Do not mark it Q1 to manufacture false urgency**; escalate a commitment change instead — renegotiate the deadline, split delivery, reduce scope or add resources, and note "needs commitment renegotiation / insufficient capacity" in `notes`. However rigid a contract is, Q1 only means "should be done now", never "can be done now".

### Delegation closure and preventing infinite delegation

- **Once delegated, it does not automatically become Q1 (or stay Q3) for the receiver**: re-evaluate against the receiver's goals, duties and current schedule. What is Q3 for a lead may be Q1 for the module owner (in-role and blocking release), or Q3, or Q4.
- **One delegation lands on one owner**: include acceptance criteria, decision boundaries, a deadline and context. Execution responsibility transfers, but responsibility for "why this is worth doing" stays with the requester.
- **No chained forwarding**: if the receiver finds it neither in-role nor goal-serving, they must return to negotiation, downgrade or explicit refusal and close it — not pass it unchanged to a third person. More than one downward/sideways handoff means the request or ownership is ill-defined and must be clarified. Mark one accountable executor with `@name` so "everyone's job" never becomes "no one's job".

### Side-by-side examples

| Task | Lead | IC |
| --- | --- | --- |
| P0 payment failure in production | Q1 (coordinate mitigation and external comms, or name a single owner) | Q1 (fix immediately if it is in my module) |
| Next-quarter architecture proposal | Q2 (own and schedule) | Q2 (claim a sub-topic, align with lead) |
| Suddenly inserted requirement review | Q3 (decide whether it interrupts team Q2 and who takes it) | Q3 (manage upward: ask for value, deadline and scheduling cost) |
| Helping another team debug their test env | Q3 (coordinate or assign) | Q3 (time-boxed batching, or ask for a templated ticket) |
| Continuously adding unit tests to core paths | Q2 (reserve iteration capacity) | Q2 (schedule it; do not let interruptions shelve it) |

## 4. Batch Classification Workflow

1. **Fix the scenario and role**: general vs engineering, and whose perspective ("I" = individual / lead / IC). Do not mix two definitions of "important" in one pass.
2. **Filter by granularity, then atomise**: drop the "three that do not enter" chores (merge into one time-boxed Q3 item or Q4), then split the rest into single completable actions; remove vague bundles like "and so on".
3. **Annotate both axes**: give each item `(I, U)` with a one-line reason (derive internally, present a short table); note "relative to whom" when role matters. **Never use the presence or absence of `due` as evidence**, and do not invent dates to make Q2 look actionable.
4. **Capacity and feasibility check**: for every Q1 ask "effort vs available capacity"; when the gap cannot be closed, flag it as requiring a commitment renegotiation instead of pretending Q1 makes it doable. When personal urgency collides with team urgency, rank by blast radius and commitment rigidity and propose an explicit queue.
5. **Place**: map to `quadrant ∈ {1,2,3,4}` using the matching scenario table; set `due` (`YYYY-MM-DD`) only for real commitments; use short tags for the single owner / scenario / output (`@Alice`, `engineering`, `oncall`), **reusing existing tags from `matrix_overview` / `list_tags` first** and creating new ones only when none fits. For Q3, name the concrete exit (hand off / automate / batch / negotiate / decline) without chained forwarding.
6. **Preview before writing**: show a four-column "quadrant → tasks + brief rationale" table, highlighting borderline, role-dependent and capacity-short items; call `batch_create_tasks` only after confirmation.
7. **Give an action order**: Q1 → Q2 (schedule / invest) → Q3 (delegate / time-box / negotiate upward) → Q4 (delete or explicitly decline). For a lead, check whether anything was hoisted into Q1 that should have been delegated; for an IC, check whether Q2 has been squeezed out by Q3.

### Classification examples (including role differences)

| Task | Scenario / Role | I | U | Q | Reason |
| --- | --- | --- | --- | --- | --- |
| Fix failing production payments | Engineering / IC | Yes | Yes | 1 | Direct revenue impact, happening now |
| Client contract needs signature tomorrow | General / Individual | Yes | Yes | 1 | Hard deadline with breach/loss risk |
| Draft next-quarter product roadmap | General / Lead | Yes | No | 2 | Sets long-term direction, no near deadline |
| Add automated tests for core paths | Engineering / IC | Yes | No | 2 | Reduces future incidents, needs scheduling |
| Exercise three times a week | General / Individual | Yes | No | 2 | Long-term health value, habit scheduling |
| Lead assigns an ad-hoc request to a member | Engineering / Lead | No | Yes | 3 | Not the lead's core output; delegate with acceptance criteria |
| Asked to join an inserted requirement review | Engineering / IC | No | Yes | 3 | Interrupts deep work; clarify and negotiate upward |
| Group request for an attendance spreadsheet | General / Individual | No | Yes | 3 | Pushed with a deadline, but no core output |
| Broken build blocking five people's release | Engineering / Any | Yes | Yes | 1 | Wide blast radius and immovable release window |
| Personal preference for code style cleanup | Engineering / IC | No | No | 4 | No identifiable value |
| Scrolling industry short videos | General / Individual | No | No | 4 | Serves neither goals nor a deadline |

## 5. MCP Quick Reference

### Connection and pre-flight

Prefer an already configured MCP client; otherwise pick one of the following (both share `~/.rskit/matrix/matrix.db` with the desktop app):

- **In-app HTTP**: enable in "Settings → MCP interface", default `http://127.0.0.1:8765/mcp` (the settings page does not display the loopback address), loopback only. Closing the window keeps it running in the background; quitting the app stops it. For an independent daemon use `matrix mcp-http [addr]`.
- **stdio**: launch `matrix mcp` from the Agent's MCP config, newline-delimited JSON-RPC 2.0.

#### Local token switch and LAN access

Local (loopback) requests need no token by default, even if a token was previously generated for LAN access. To require authentication locally too, enable "Require token for local access" (CLI `--local-token`); a random Bearer token is generated and shown automatically.

To let other devices or Agents on your LAN connect (always token required):

- **In-app**: enable "Allow LAN access" under "Settings → MCP interface". A random Bearer token is generated and shown (use "Regenerate" to rotate it); the URL becomes `http://<LAN-IP>:8765/mcp`.
- **CLI**: `matrix mcp-http --allow-remote 0.0.0.0:8765` generates and persists a random token without printing it to the startup log (view it under "Settings → MCP interface"). You can also supply one via `--token <token>` or `MATRIX_MCP_TOKEN`.

Add the Authorization header in your Agent's MCP config whenever a token is required (replace `<token>`):

```json
{
  "mcpServers": {
    "matrix": {
      "url": "http://<LAN-IP>:8765/mcp",
      "headers": { "Authorization": "Bearer <token>" }
    }
  }
}
```

LAN HTTP has no TLS and the token acts as a password: enable only on trusted networks and never commit it to code, issues or chats; rotate it in Settings if exposed. An HTTP server without a token refuses all non-loopback connections, plus loopback connections when "Require token for local access" is on.

Call `matrix_overview` before any operation to get quadrant counts, overdue/due-today numbers, tags, quadrant guidance, plus **`ai_context`** (your role, team responsibilities and conventions from the AI Settings page) and **`workload`** (live pending / Q1 / overdue / completed-7d counts per `@owner` tag). Use `list_tasks` (`quadrant`, `done`, `tag`, `query`) when reconciling existing tasks. When proposing an owner, weigh `ai_context` against `workload` and favour a role match with reasonable capacity; suggest rather than silently assigning work.

> The desktop AI Settings page (dedicated Settings view → "AI settings page", the seventh gear view in the titlebar) manages multiple OpenAI-compatible profiles (named "Profile 1 / Profile 2 / …", freely renameable), role/team context, live workload and the 10-star recommendation anchors. Press Cmd/Ctrl+N (or a quadrant's `+` button) to open a new-task editor; Save persists the draft as entered without calling a model. Click "Smart suggest" to request a proposal with quadrant, `@owner`, quadrant confidence, owner fit and their combined recommendation (the lower of the two), then click "Use" to apply it before saving. The built-in prompt uses the same two-axis criteria as this Skill; a failing endpoint still saves into your chosen quadrant. This Skill remains responsible for batch classification and cross-system orchestration.

### Tool table

| Tool | Key arguments | Purpose and caveats |
| --- | --- | --- |
| `matrix_overview` | none | Overview, overdue/due-today, tags, quadrant policy, `ai_context` and `workload`; call first |
| `list_tasks` | `quadrant`, `done`, `tag`, `query` | Query and de-duplicate; `query` searches title and notes |
| `get_task` | `id` | Full detail of one task |
| `create_task` | `title`, `quadrant` (required), `notes`, `due`, `tags` | Create one; unknown tags are created automatically |
| `batch_create_tasks` | `tasks: [{title, quadrant, notes?, due?, tags?}]` | Bulk import; returns created count plus error on failure |
| `update_task` | `id` + optional fields | Partial update; omitted fields stay unchanged; array `tags` replaces associations |
| `set_task_done` | `id`, `done` | Toggle completion; completion records the date automatically |
| `move_task` | `id`, `quadrant` | Re-classify into another quadrant, appended to its end |
| `delete_task` | `id` | Soft delete to trash, purged automatically after 30 days |
| `list_tags` | none | List tags with active task counts |

Field conventions: `due` is `YYYY-MM-DD`, empty or `null` clears it; `quadrant` is an integer `1..4`; `tags` is an array of strings — do not embed Chinese/English commas inside a single element (pass a single string if a tag itself must contain a comma).

Example JSON-RPC `tools/call`:

```json
{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"batch_create_tasks","arguments":{"tasks":[{"title":"Fix failing production payments","quadrant":1,"due":"2026-12-26","tags":["engineering","@Alice"]},{"title":"Add automated tests for core paths","quadrant":2,"notes":"Schedule this iteration: payments and checkout first","tags":["engineering","Q2-scheduled"]}]}}}
```

## 6. Boundaries and Cautions

- Operate only on the user's local Matrix data; never delete or bulk-modify existing tasks without confirmation. Preview before importing, and list affected IDs before large changes.
- Deletion is soft (30-day trash), but avoid `delete_task` as a substitute for `set_task_done` without explicit confirmation.
- Never dump an ambiguous task into Q4 just to look tidy; ask, or mark it Q2 with "value to confirm".
- Classification is advice, not an order: when the user supplies their own priority, deadline or ownership, follow it and apply `move_task` / `update_task`.
- A member's Q3 is not a licence to interrupt arbitrarily; both downward delegation and upward negotiation must respect the other person's scheduled Q2.
- Q1 means "should be handled now", not "capacity exists to finish it". When capacity is insufficient, renegotiate the commitment rather than manufacturing false urgency by repeatedly marking items Q1.
- The matrix complements a requirements list rather than replacing it: when importing, preserve source IDs, filter by the granularity gate, and never treat the matrix as a full requirements ledger or workflow system.
