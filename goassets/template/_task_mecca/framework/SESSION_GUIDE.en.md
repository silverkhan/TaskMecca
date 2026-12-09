# Task Mecca Session Guide

## Direct Root work

Agree on scope and completion criteria, then investigate, implement and verify in the same session. The user can assign parallel tasks to separate Roots. Use separate workspaces for concurrent code changes and follow existing backlog relations and dependencies.

- Attach notes to an existing item with `task-mecca work attach --project DIR --task ID --key KEY`. The item's existing state process still applies.
- Register new work with `task-mecca work register --project DIR --input task.json`. The single-task manifest uses `schema_version: 1` and a `tasks` array with `key`, `title`, `kind` (`simple` or `defined`), `goal` and `acceptance_criteria`. Put related backlog IDs in the optional `related` array.
- Record a start with `task-mecca work note --project DIR --key KEY --event-id start --kind start`. Use `--kind note --text "Decision and why"` for useful context, and `wait`, `resume` or `finish` for subsequent reports.
- Pass `--session ID` on registration and notes when the exact provider-native session ID is known. Workload shows the session reference and reported state.
- Record a work type span with two different event IDs and the same `--span ID --type TYPE`, using `phase-start` and `phase-end`. The Gantt distinguishes reported spans from measured Activity.
- Notes can precede registration. Retry with the same key and event ID and continue authorized work.

## Existing managed work

See the [CLI operations playbook](CLI_OPERATIONS_PLAYBOOK.md) for legacy registration and handoff commands.

The following procedures are retained for interpreting and recovering existing managed work. Prefix managed handoff and assignment commands with `task-mecca legacy`.

## Shared execution checklist

Distinguish forbidden manual Worker operational ledger writes from authorized CLI preflight ephemeral probe/cache and automatic runtime hook observations. Follow the shared protocol for durable failure/unknown report retention and retrieval before cleanup.

The [execution protocol](EXECUTION_PROTOCOL.en.md) defines the single canonical writer, ordered assignment gates, exact native Controller message/resume transport, race and duplicate handling, and restart/finalization checks. The Controller writes the original canonical backlog/runtime as facts occur, independently of dev integration. Workers report evidence and do not write either the original or copied backlog/runtime. Root ACK/wake is never a completion gate. These are agent procedures, not CLI enforced automatic notification, resume, or turn termination.

## Root return and independent completion after registration

An execution-authorized registration hands off directly to the prepared Controller identity. Once registration and handoff are confirmed, Root immediately returns to receiving user input and does not wait for, poll, relay, or require an acknowledgement of Controller completion. The Controller independently finishes DONE/BLOCKED verification, durable ledger finalization, and external updates. `root-reported` is a best-effort record when a result can be announced, not a completion gate; a failed notification or no new Root turn never blocks done. If user judgment is needed, the Controller records a durable hold and resume condition for the next Root conversation.

## Git worktree integration

Before dispatch, record the canonical backlog root, original repository/workspace path, integration branch and base SHA, Worker worktree/branch, and prohibited scope. The sole canonical ledger is the original workspace's `_task_mecca/data/backlog/`; copied worktree backlog/runtime must neither be edited nor registered for monitoring. Workers report commits, pushes, and evidence only. The Controller is the sole integration writer: check latest target, dirty state, and active writers before serial merging. Put conflicts or unsafe trees on hold with a resume condition. Before DONE, record ancestry evidence that the designated local integration branch in the original repository contains the merged SHA, and verify PR/CI/remote-local sync when relevant. Clean up only an exactly identified worktree while preserving uncommitted and ignored files; never delete or reset the original workspace or canonical data.

Task Mecca documentation starts with what the user needs to do first. Internal role, permission, and lifecycle rules follow the Quick Start.

# Quick Start — User workflow

## 1. Launch the dashboard

From the project root:

```bash
task-mecca web
```

`task-mecca web` starts a user-level singleton Web service in the background and opens the browser. The default port is `18765`; Task Mecca does not silently increment to another port. If the Web service is already running, the existing instance and URL are reused. With the default `--host auto`, Task Mecca serves local HTTP on `127.0.0.1:18765` and, when Tailscale is detected, directly serves HTTPS on the Tailscale interface using the same port. On Windows/Linux, the local Web service becomes available first while Tailscale HTTPS certificate setup finishes in the background, so a slow first certificate provision does not turn local startup into a false failure. The remote URL is `https://<machine>.<tailnet>.ts.net:18765`. Tailscale Serve is not required. Use `--host <ip>` or `--port <port>` to override explicitly. The dashboard is read-only and shows backlog state, subagent workload, lifecycle timing, Needs Attention, and access observations.

Web service controls:

```bash
task-mecca web status
task-mecca web restart
task-mecca web stop
task-mecca web logs
task-mecca web logs --follow
task-mecca web --foreground
```

Background state and logs are stored under the user-level `~/.task-mecca/web/` directory. If the default port `18765` is occupied by another program, Task Mecca reports an error instead of silently moving to `18766`; use `--port` when an explicit override is needed.

The sidebar **OPERATIONS → Terminal** opens a real PTY shell with the selected project root as its working directory. macOS/Linux use the user shell (zsh/bash/sh); Windows uses pwsh/PowerShell/cmd through ConPTY. Localhost access is always available. Task Mecca treats its verified Tailscale HTTPS path as the trusted remote-management boundary, so Remote Terminal is available there by default without a prior localhost activation step. Remote Terminal is available **only through Tailscale HTTPS**; ordinary LAN/public-network requests are rejected. The remote setting can be turned off or back on from localhost or the verified Tailscale page. Detached browser sessions are retained for five minutes for reconnection and are then closed automatically. xterm.js provides ANSI, interactive keys, Ctrl+C, and resizing when available; a basic command-input fallback remains available when the browser runtime cannot be loaded.

For direct Tailscale HTTPS, MagicDNS and HTTPS Certificates must be enabled in the Tailscale admin DNS settings. Task Mecca stores the issued certificate under `~/.task-mecca/web/tls/` and renews it only when needed. If HTTPS provisioning is unavailable, `task-mecca web status` reports the reason.

Backlog ledgers are detected automatically under `_task_mecca`. New projects use canonical `data/backlog/`; compatibility remains for names beginning with `backlog`, including `data/backlog_b` and legacy `backlog_b`. Canonical `data/backlog/` has highest priority. The top-bar **Backlog** selector can override the choice; **Auto** restores automatic selection.

`archive/YYYY-MM/*.md` is read recursively. Current and completed tasks appear in one Backlog screen. `All` is the default status filter; `Ready / Working / Hold / Blocked / Done` can be combined.

Default sort is `ID ↓`. `ID ↑ / Updated newest / Updated oldest` are also available. Updated ordering uses the backlog item's last update timestamp. The list has a dedicated **Updated** column with both relative and concrete date/time so recency is visible without opening a task.

Page size defaults to **Auto** and is calculated from viewport height and measured row height. Fixed `10 / 20 / 50` sizes remain available.

Keyboard navigation: `↑/↓`, `Enter/→`, `←/Esc`, `/`, and `PgUp/PgDn`.

Project shortcuts follow the open sidebar order: `1–9` selects directly; `[` goes to the previous project and `]` to the next, wrapping at either end. From Hub or an unmatched active project, `]` enters the first item and `[` the last. With no open projects or only the current project, brackets leave the screen unchanged. They also work from task details and preserve input/editing, terminal, IME, modifier, confirmation modal and user-attention focus boundaries. Below each initial, the left marker shows the first nine shortcut numbers; the right `!` retains the existing warning/error meaning.

The top bar includes a **Language** dropdown. `한국어` and `English` are currently supported. The selected language is persisted in `localStorage`. UI text, generated states/messages, controls, and the User Manual follow the selection. Backlog Markdown authored by users is never machine-translated. Additional languages can be added through the language registry and matching localized manual files.

## Select execution mode (A/B/C/D)

On Root activation, discover **observed** native provider capabilities and present these stable labels:
- **A. Basic subagents** — existing handoff and next-Root-turn durable recovery
- **B. Subagents + Root communication** — existing execution, targeted Root user-decision messages
- **C. Independent sessions + Root communication** — common group prefix and native session messaging
- **D. Independent sessions (no Root communication)** — native session messaging, durable next-Root-turn fallback

Do not infer support from a provider name. Use `task-mecca handoff capability show|record` with native smoke evidence, `task-mecca orchestration modes --provider PROVIDER --json`, and `orchestration status` to restore a confirmed selection. Only after the user chooses a supported mode use `orchestration configure --provider PROVIDER --root-session-id EXACT --mode A|B|C|D --confirmed --json`. The selected mode is durable in the canonical project and may only be changed after a new explicit user choice and decision evidence.

For independent sessions, use `orchestration name --group D1109_01 --role controller` to derive display labels such as `D1109_01_Controller`; never substitute a display name for provider-native session identity. Root naming might not be changeable in some providers.

Controller records an actual canonical user hold with reason and resume condition *before* `orchestration notify`. This command verifies exact bound Root/Controller attempts and prepares the existing handoff journal; it **does not** send native messages. The live provider must execute the actual message/resume and record an evidence-backed handoff result. Message send is never user approval. Missing capabilities fall back to the next Root turn. A/B/C/D policy and CLI boundaries: [execution mode design](https://github.com/silverkhan/TaskMecca/blob/dev/docs/orchestration-execution-modes.md).

## 2. Activate the Root session

Task Mecca installation and Root activation are deliberately separate.

```text
Task Mecca installed in the project ≠ this session is Root
```

Task Mecca does not create or modify the project-level `AGENTS.md`. Choose the **one user-facing session** that should act as Root and paste the English prompt from:

```text
_task_mecca/ROOT_PROMPT.md
```

Only that explicitly activated session acts as `/root`. It is normal for a fresh installation to have no `data/` directory or backlog; Registrar creates canonical `_task_mecca/data/backlog/` on the first registration.

## 3. Assign work

No special command syntax is required. Describe what should change, why, relevant constraints, and completion conditions.

Root classifies executable work into two lanes:

- **Simple Task** — bounded work with an unambiguous goal and directly verifiable acceptance criteria. Record `Goal + Acceptance criteria` and register without a formal confirmation round-trip.
- **Defined Task** — work requiring scope, design, user choices, decomposition, preservation constraints, or explicit acceptance criteria. Root clarifies the request, writes the requirement definition, and gets user confirmation before registration.

If classification is ambiguous, use Defined Task.

The detail UI is ordered as `Overview → Lifecycle → contract → execution/notes/result/verification`. A floating TOC is available on wide screens; narrow screens expose the same TOC through a floating button.

---

# Operating rules

## 4. Root bootstrap for the first executable request

At the first executable request of a session, Root performs the following automatically:

1. Assume this session was explicitly activated with `ROOT_PROMPT.md`; also read any project-specific instructions and this `SESSION_GUIDE`.
2. Read `_task_mecca/framework/collab.md` and `_task_mecca/framework/roles/root.md`.
3. Before spawning Registrar/Controller/Workers, run:

```bash
task-mecca preflight --require-full-access --json
```

4. Proceed only when `access.orchestration_ready == true`.
5. If status is `restricted` or `unknown`, do not spawn a subagent. Ask the user to enable Full Access, then rerun the effective probe.

Non-executable discussion is not blocked by this gate.

### Event-driven execution handoff

Execution-authorized work must not wait for another Root user turn after Registrar or Worker completion.

- Root prepares an exact `/root/controller` runtime identity before dispatching Registrar.
- Registrar directly messages or resumes Controller after successful registration.
- Worker directly messages or resumes Controller when reporting DONE/BLOCKED.
- Resuming a completed agent starts a new turn and therefore requires a fresh Full Access preflight.
- A message to a currently running agent is distinct from resuming a completed agent.
- Missing, ambiguous, cancelled, or permission-blocked targets are not recorded as successful handoffs.
- Use `task-mecca handoff capability show <provider> --json`; runtime smoke-test evidence recorded with `capability record` overrides builtin baselines, so dispatch does not rely on provider names alone.
- See `collab.md` and `roles/*.md` for the canonical protocol.

`_task_mecca/.runtime/handoffs/events.jsonl` is ephemeral orchestration evidence and does not replace the backlog/Git contract.

## 5. When Full Access is not confirmed

`preflight --require-full-access` returns `full`, `restricted`, or `unknown`.

With `restricted`/`unknown`, Root must not:

- transition todo → doing
- record Agent claim
- dispatch a worker
- "try anyway" and recover later

The Web UI only shows the last observed access state. A fresh active preflight is always the final dispatch gate.

## 6. User-originated task definition — two lanes

```mermaid
flowchart TD
    U[User request] --> R[Root]
    R --> E{Executable work?}
    E -- No --> C[Root answers or discusses design]
    E -- Yes --> A[Full Access preflight]
    A -->|Fail| F[Ask user to enable Full Access]
    F --> A
    A -->|Pass| K{Directly verifiable without more interpretation?}
    K -- Yes --> S[Simple Task: goal + acceptance criteria]
    K -- No --> D[Defined Task: clarification + requirement definition]
    D --> Q[User confirmation]
    S --> G[Registrar: lossless registration]
    Q --> G
    G --> O[Controller: dependency + continuity]
    O --> W[Worker: implementation]
    W --> V[Controller: acceptance verification]
    V -->|Remaining work| O
    V -->|Complete| Z[Done: result + verification]
```

### Simple Task

Use Simple Task only when all of the following are true:

- the requested result is unambiguous
- the scope is small and bounded
- no new product/UX/design choice is required
- completion can be verified directly from the request
- no decomposition into multiple independent backlog items is needed

Simple Task uses `## Task Definition` with `Goal` and `Acceptance criteria`.

### Defined Task

Use Defined Task when any of the following apply:

- meaning or priority is ambiguous
- in/out scope requires agreement
- product behavior, UX, data model, or design decisions require user judgment
- acceptance criteria need separate definition
- multiple requirements are coupled or decomposition is required
- preservation constraints are important
- the user explicitly requests requirement-definition/design confirmation

Registrar never changes the lane chosen by Root.

## 7. Dispatch invariant

Every real worker dispatch must follow:

Follow the complete [shared assignment checklist](EXECUTION_PROTOCOL.en.md#assignment-checklist) for the ordered gates.

```text
fresh preflight → canonical inspect → identity/scope
→ doing + Agent + change scope → runtime assign + lifecycle assigned
→ actual dispatch → exact runtime bind → canonical post-inspect
→ actual started evidence (recorded separately)
```

Never reverse this order.

## 8. Web UI

The Web UI is a projection of Markdown/Git state and does not edit backlog files.

It supports:

- automatic backlog discovery and manual override
- recursive `archive/YYYY-MM/` history
- unified Backlog with multi-select status filters
- default `ID ↓` sort and Updated-based alternatives
- dedicated **Updated** list column with relative + date/time display
- adaptive Auto page size
- keyboard navigation
- Simple/Defined/legacy task rendering
- Overview → Lifecycle ordering
- floating task TOC
- Subagent Workload
- Queue / Active / Wait / Lead timers
- Needs Attention and runtime health
- System / Light / Dark themes
- **Language dropdown** with `한국어 / English`, persisted in browser storage
- localized UI chrome, generated messages, statuses, and User Manual
- Markdown tables/checklists and Mermaid diagrams
- raw Markdown view

User-authored backlog content remains in its original language. Translation applies to Task Mecca-owned UI and manuals, not project content.

### Timing definitions

- Queue = registration → first start
- Active = cumulative `doing`
- Wait = cumulative `hold`
- Lead = registration → completion/current time

Committed Git transitions are durable evidence. `_task_mecca/.runtime/lifecycle_observations.json` stores first-observed uncommitted state transitions so timing does not reset while a state change is pending commit. Git replaces provisional observations when durable evidence arrives.

For older completed tasks where no `doing` transition was ever committed or observed, Active/Queue are displayed as `-`, not misleading `00:00` values.

## 9. Worker stale/death handling

Optional runtime registry files live under `_task_mecca/.runtime/agents/*.json` and are ignored by Git.

Default thresholds:

```text
TASK_MECCA_STALE_WARN_SECONDS=1800
TASK_MECCA_STALE_CRITICAL_SECONDS=3600
```

- no registry → `Runtime unknown`
- live worker with long silence → `Quiet` / `Stale`
- registry exists but assigned doing worker is absent → `Worker missing`
- `stale != dead`; warnings do not automatically mutate backlog state

## 10. Resume behavior

Do not repeat bootstrap on every user message. Re-run the active access gate when a new subagent batch starts, permissions change, earlier workers show permission-related failure, or runtime context is uncertain.

The goal is to keep safety checks automatic and quiet, asking the user only when action is actually required.

## Distribution boundary

Filesystem layout mirrors ownership:

- `_task_mecca/framework/**`: Task Mecca framework and customizable policy/docs
- `_task_mecca/data/**`: durable project/agent data; never overwritten by the migrator
- `_task_mecca/.runtime/**`: ephemeral runtime state
- `_task_mecca/backups/**`: migrator safety backups
- pre-0.2 `_task_mecca/backlog*/**`: legacy project-data compatibility

The installer does not pre-create `data/` or a backlog. On first registration Registrar calls `ensure-backlog`, reuses an existing ledger when present, and otherwise creates canonical `data/backlog/`. Durable audit/measurement/test evidence created by agents belongs under `data/`; Task Mecca does not standardize arbitrary artifact subfolder names.

Migration updates framework files only, preserving monitoring/archive state, backlog, settings and credentials. Modified managed files require an explicit choice even when upstream is unchanged: overwrite, back up modifications and migrate, or cancel. No files or backups change before selection; backup failure stops migration. Non-TTY agents use `task-mecca migrate --json` (exit 3 / `status: choice_required`), ask the human, then run `--choice overwrite|backup|cancel`. No semantic auto-merge is attempted. First-time Go `init` still installs and registers monitoring; an existing installation stays unchanged and directs the user to migrate. Web opening/restarting and migration never register projects. Explicit `projects add|register|unregister|archive|restore|forget` or Hub actions manage state without changing project files. Users manage actual files themselves.

### Root-session resynchronization after migration

An already-running Root session may still carry instructions that it read before migration. Therefore, if migration actually changes any of the following operational instruction files, the current Root session **must be resynchronized**:

- `_task_mecca/ROOT_PROMPT.md`
- `_task_mecca/framework/SESSION_GUIDE.md`
- `_task_mecca/framework/SESSION_GUIDE.en.md`
- `_task_mecca/framework/collab.md`
- `_task_mecca/framework/EXECUTION_PROTOCOL.md`
- `_task_mecca/framework/EXECUTION_PROTOCOL.en.md`
- `_task_mecca/framework/roles/*.md`

A migration that only changes Web UI/CSS/runtime implementation and does not alter session behavior does not require this resynchronization.

When migration is run from the Web UI, the migrator determines whether upstream instruction files actually changed. If resynchronization is required, the completion dialog provides a copyable prompt that can be pasted directly into the **current Root session**. Before starting another subagent dispatch or execution step, Root rereads the latest `ROOT_PROMPT.md`, the session guide for the active language, `collab.md`, and `roles/root.md`, then reapplies the current operating rules.

There is no need to create a new Root session solely because of migration. The existing session can continue after it has reread and reapplied the updated instructions.

## Managed session naming

Every role must follow [official session naming](EXECUTION_PROTOCOL.en.md#official-session-naming-mandatory-before-and-after-dispatch) before/after new native dispatch and existing-session resume. `orchestration name` generates display metadata only. `orchestration session-name plan|apply|verify` checks installed official support and fresh exact provider readback; T3 title verification requires a separate actual tool read. Keep the same generation on the same native session; missing proof and caller JSON never establish applied/verified state.

## Root display names in T3 (A-75)

Prefer a nonempty official native name. Otherwise use a T3 title only after the existing read-only structured observer verifies the exact native ID, owned thread, project workspace, live T3 owner and current run/attempt mapping. Recheck the title and mapping after validation. Missing, ambiguous, foreign, deleted or unsupported mappings use the fallback; caller JSON and supplied titles are not verification. Label a verified title `t3_title`, never as a native name.

Use exact-ID Codex `thread/read` with `includeTurns=false`. Check the installed schema: Codex 0.168.0 exposes nullable `name`, not `title`. Never promote preview, first prompt or native SQLite title. Failed or mismatched official reads remain unavailable. Refresh changed, empty and deleted names after 30 seconds; retry unavailable observations after 10 seconds. Expose source, checked time and unknown status without retaining stale names. Display metadata does not change identities, attempts, assignments, claims, permissions or liveness. Never automatically rename user sessions or manually modify provider SQLite/JSONL.

## Product implementation roles and independent review

Workers implement product changes under the existing execution approval. Controller ledger recording, assignment, integration and final acceptance remain operational responsibilities. Controller product implementation requires a structured restricted policy with reason, evidence, scope, actual workspace and a verified different native reviewer. Slot shortages, spawn failures and prose role names never grant an exception. Preserve pending reasons and resume conditions.

The shared [role policy](../../../../docs/implementation-role-policy.md) is consumed by contract decisions, supported START/handoff/acceptance gates and task detail. Same-native role/turn changes and Activity `review_accepted` are self review. Independent review requires actual bound native/task, final reviewer result, report hash and current source scope. Revalidate changed product sources; Controller can finalize acceptance using the separate result. Manual/legacy editor writes are not universally fenced. Workers never write canonical policy/handoff/lifecycle records.

## Managed T3 creation for every role (A-80)

All new T3 Controller, Worker, Registrar and review-purpose sessions require actual
`delegate_task`, including shared work (`isolation=shared`); implementation Workers
require `isolation=worktree`. Verify current schema support. Preserve saved Root
group/mode and exact provider/model/settings. A/B keep subagent semantics; block
C/D until an independent managed route is supported. No native fallback or
retroactive linking of historical native sessions. Non-T3 behavior is retained.

The actual caller/expected parent can be a Controller, distinct from Root. Match
the exact child in official read AND list, with project, subagent relation, official
generated role-name and workspace. Require an explicit parent on at least one
surface, with no contradictory field; absent on both stays unknown. Independently
link a distinct provider-native identity using a trusted supported source; caller
JSON, title, UUID shape and collaboration handles are not proof. Review purpose
uses a supported actual Worker identity, not an invented Reviewer naming enum.

Created-but-unlinked is `created_tracking_unverified`: retain the same receipt and
existing assignment/runtime/handoff keys; reconcile official reads without a new
spawn. Request/prepared/created/linked/START/claimed/accepted remain distinct.
CLI never invokes MCP; typed HostAdapter and fixtures do not constitute a deployed
host bridge or enforce arbitrary external tool calls. See the full input contract
in repository `docs/orchestration-execution-modes.md` and the shared Korean protocol.
