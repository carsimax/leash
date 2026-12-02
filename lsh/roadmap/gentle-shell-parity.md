# Roadmap: gentle-shell parity for leash

Objective: bring leash as close to 1:1 with gentle-shell (`.references/gentle-shell`, commit `eca0d32d2`) as Claude Code allows, without reintroducing what leash removed on purpose.
Status: P0 done (`lsh/tasks/gentle-shell-parity-p0.md`), P1 done (`lsh/tasks/lsh-guard.md`), P2 done (`lsh/tasks/odd-admission.md`), P3 done except P3.4, left out by decision (`lsh/tasks/p3-cards-session.md`), P4 done in reduced scope: statusline segment and doctor status (`lsh/tasks/p4-ux.md`); P5 dropped (user, 2026-12-02: "no lo veo relevante"), D1 resolved as hooks only; later phases planning only. Each phase becomes its own ODD feature (`lsh/tasks/<feature>.md`) when started.
Sources: four read-only inventories run on 2026-12-02 (extensions/runtime/bin; odd/skills/prompts/contracts; lib/herdr/design/web/scripts; Pi API → Claude Code mapping).

## 1. The one-paragraph picture

leash already owns the hard part: the Go review engine (RDD) is ported and its review-integration contracts are **ahead** of gentle-shell's checked-in copy. The ODD guidance, persona, Engram, codegraph and install/uninstall/restore are ported too. What leash lacks is gentle-shell's **runtime enforcement**: gentle-shell applies its rules in code on every tool call (writer and verifier admission, destructive and sensitive-path guards, measured context, exploration budget, commit guards). leash states the same rules as prose in CLAUDE.md plus a short static deny list, and installs only three hooks (review `Stop` and `SessionStart`, skill-registry `UserPromptSubmit`). Claude Code hooks can carry almost all of that enforcement. The second gap is **content drift**: gentle-shell's ODD routing text and several skills are newer, and its orchestrator is a small core plus lazily loaded cards instead of one always-loaded block.

## 2. Status legend

| Status | Meaning |
|---|---|
| PORTED | leash has equivalent behavior |
| PARTIAL | leash has it, with a named gap |
| MISSING | not in leash, portable to Claude Code |
| NATIVE-CC | Claude Code already provides it; nothing to port |
| PI-ONLY | depends on a Pi API with no useful Claude Code target |
| EXCLUDED | matches a deliberate leash removal |

## 3. Inventory

### 3.1 Already ported (no work)

| Area | gentle-shell | leash |
|---|---|---|
| Review engine: transactions, lenses, refuter, correction, acknowledge/burn | `lib/native-review-cli.ts`, `review-host-relay.ts` (host side, calls the Go binary) | `internal/reviewtransaction`, `internal/cli/review_*.go` |
| Review risk assessment and escalation | `review-risk*.ts`, `review-triggers.ts` | `internal/cli/review_assess.go`, `review_escalation.go` |
| Review-integration contracts | `contracts/review-integration/v2` (stale: status/v3, consent/v2) | `contracts/review-integration/v2` (status/v9, consent/v3, capabilities/v2.6) — leash is ahead |
| Review provider contract | mirror bundle `v1.7.0` | `contracts/review-provider-contract` `1.7.0` |
| Review reminder at settle | `agent_before_settle` | `lsh review stop-hook` (`internal/cli/review_stop_hook.go`) |
| Review mode kill switch | `/gentle:review-mode` | `lsh review mode` |
| Persona | `/gentle:persona` | `internal/components/persona` (output style) |
| Install, uninstall, restore, doctor | `bin/`, `runtime/gentle-shell-uninstall.mjs` | `lsh install/uninstall/restore/doctor` |
| Agent asset ownership | `lib/agent-assets.ts` | `internal/assets/managed_digest.go`, `internal/managedownership` |
| Skills `cognitive-doc-design`, `provider-defect-report` | `skills/` | `internal/assets/skills/` (0 and 8 diff lines) |
| Skills `skill-registry`, `skill-improver` | Pi effective-skills view | leash variants use `.atl/skill-registry.md`; already the right shape for Claude Code |

### 3.2 Runtime enforcement (MISSING / PARTIAL) — the main gap

| Feature | gentle-shell source | leash today | Claude Code target |
|---|---|---|---|
| Destructive-command guard (parses `rm -rf` etc., holds under YOLO) | `lib/destructive-command-guard.ts`, `extensions/child-safety.ts` | 4 literal deny strings in `internal/components/permissions/inject.go:33-36`; leash runs `bypassPermissions` | `PreToolUse` hook, matcher `Bash`. Hooks fire inside subagents too, so this also covers child-safety |
| Sensitive-path guard (read/write/edit/bash) | `runtime/sensitive-paths.mjs`, `lib/sensitive-paths.ts` | Read-only denies, `permissions/inject.go:38-56`; missing `.envrc`, `.netrc`, `auth.json`, `*.p12/*.pfx`, Bash/Edit coverage | `PreToolUse` on `Bash\|Read\|Edit\|Write` sharing one list |
| Conflict-marker commit guard | `lib/delivery-conflict-markers.ts` | none | `PreToolUse` Bash on `git commit` |
| Delivered-test lint (tests reading git history, TMPDIR in repo) | `lib/delivered-test-lint.ts` | prose only | `PreToolUse` on `Write\|Edit` |
| Bounded-writer admission (`## Allowed edit surfaces` required) | `lib/bounded-writer-admission.ts`, `writer-surfaces.ts`, `writer-batch-admission.ts` | prose in `agentguidance/orchestrator_modules.go` | `PreToolUse` matcher `Agent\|Task`, inspect `tool_input.prompt` |
| Verifier admission (must name a high-risk item) | `lib/verifier-admission.ts` | prose only | same `PreToolUse` Agent hook |
| Verifier settle reminder (`Risk: item N` stated, no verifier ran) | `lib/verifier-settle-reminder.ts` | none | extend `lsh review stop-hook` |
| Exploration budget (3 lookups or 40 KB → delegate notice) | `lib/exploration-budget.ts` | prose "~5 lookups" | `PostToolUse` counter per `session_id` |
| Context backstop (measured, min(150k, 15% window)) | `lib/context-backstop.ts`, `context-threshold.ts` | prose "~150k advisory" | `PostToolUse` reading usage from `transcript_path` |
| Commit slice signal (authored lines after commit) | `lib/commit-slice-signal.ts` | prose "about 400 lines" | `PostToolUse` Bash on `git commit` → `git diff --shortstat` as `additionalContext` |
| RDD status line per turn, review contract only when on | `extensions/gentle-ai.ts:13215-13265` | contract always loaded; model told to run `review mode status` | `UserPromptSubmit` hook with `additionalContext` |
| Path-consent fence (outside worktree asks) | `lib/path-consent-fence.ts` | native `additionalDirectories` only | `PreToolUse` with `ask`; low priority |

### 3.3 Content drift (PARTIAL)

| Item | Gap |
|---|---|
| ODD routing (`contracts/review-provider-contract-mirror/v1.7.0/bundle/routing/pi.md` vs `agentguidance/routing.go`) | gentle-shell adds: todo list built from feature tasks and refreshed per transition; stricter test rules (exit code, exact stdout/stderr, rejected input leaves stored data unchanged; examples, boundaries, errors; never internal storage); mapping trigger at 3 lookups (leash ~5); "an unavailable verifier is reported, never retried"; "executing past a fired trigger inline is a routing defect". Keep leash's Claude worker table and WebSearch rules |
| Orchestrator shape (`assets/orchestrator*.md`) | gentle-shell: ~1.3k-word core plus 11 lazy cards. leash: one monolith. Content leash lacks: full delegation mode, verification parallel-review protocol and agent escalation, verifier quota recovery, worker-prohibited maintenance/rollback, Judgment Day fix dispatch. **Needs a full content diff before scoping** (inventory compared headings only) |
| `judgment-day` → `lsh-judgment` | gentle-shell: discovery vs scoped re-judgment modes, sweep budget, closed severity vocabulary (BLOCKER/CRITICAL/WARNING/SUGGESTION), controller-frozen rows, exact fix-dispatch Markdown with frozen ledger SHA-256. Update `lsh-judge-a/b.md` and `lsh-fix.md` too |
| `chained-pr` | Oversized Delivery Menu; `size:exception` as target-repo policy; check default branch instead of assuming `main`; single PR may hold several work-unit commits |
| `work-unit-commits` | Delivery And Budget section (`ask-on-risk`, `auto-chain`, `single-pr`, `exception-ok`). leash's routing names these strategies but its installed skill does not implement them: internal inconsistency |
| `skill-creator` + `prompts/skill-creation.md` | newer, shorter skill tied to a `/skill-creation` command; leash's Claude adapter already supports `CommandsDir` (`internal/agents/claude/adapter.go:191`) |
| `rdd-defect-workflow` → `lsh-review-defect-workflow` | gentle-shell treats 400 lines as a heuristic and issue policy as target-repo policy; leash is stricter. Likely keep leash's wording (decision) |
| Skill registry injection | gentle-shell injects the index into the prompt and watches files; leash refreshes `.atl/skill-registry.md` and the model must read it |
| Child context | gentle-shell strips orchestrator-only blocks from children; Claude Code can only drop CLAUDE.md entirely (`omitClaudeMd`) |

### 3.4 Session hygiene and consent (MISSING / PARTIAL)

| Feature | gentle-shell | Claude Code target |
|---|---|---|
| Session scratch ledger (per-session TMPDIR, records clones/worktrees, cleanup) | `extensions/session-scratch.ts`, `lib/session-worktree-registry.ts` | `SessionStart` writes `TMPDIR` to `CLAUDE_ENV_FILE`; `SessionEnd` cleans up; `PostToolUse` on `git worktree add` or `WorktreeCreate` records worktrees |
| Review standing permission per session/clone | `lib/review-session-standing-permission.ts` | small state file under `~/.lsh` read by consent code |
| One-time-per-clone consent latch | `lib/review-consent-latch.ts` | same |

### 3.5 UX (MISSING, optional)

| Feature | gentle-shell | Claude Code target |
|---|---|---|
| Status bar (ODD phase, context, cost) | footer, `lib/odd-phase*.ts`, `shell-usage.ts` | `statusLine` command (receives model, context %, cost, worktree) |
| Notifications (done, needs-you, consent) | `extensions/gentle-notifications.ts`, `lib/notification-*.ts` | `Notification` + `Stop` hooks running `osascript`/`afplay` |
| Named model profiles, per-repo pin | `lib/agent-profiles.ts`, `agent-profile-pin.ts` | rewrite agent frontmatter `model`/`effort`; builds on the existing per-role picker |
| Stats history | `extensions/gentle-stats.ts` | `lsh stats` over `~/.claude/projects/*.jsonl` |
| `/gentle:changes` | uncommitted state across session worktrees | `lsh changes` or status line |
| `/gentle:status` summary | persona, ODD, routing at a glance | extend `lsh doctor` |
| Verifier preparer (isolated clone for the verifier) | `scripts/prepare-verifier.mjs` | `lsh verify prepare` |
| `tui-design`, `gentle-ui-design` skills | `skills/` | install as-is; `tui-design` helps leash's own Bubbletea TUI |
| Design canvas, guide tour, tower dashboard | `gentle-design.ts`, `gentle-guide.ts`, `gentle-tower.ts`, `web/` | skill + local server or mod pane; low value |

### 3.6 Native in Claude Code (nothing to port)

Subagent runner (`gentle-agents`) → Agent tool, background agents, SendMessage, `isolation: worktree`. Ask-user tools → `AskUserQuestion`. Todo → TaskCreate/TaskUpdate (Ctrl+T). Voice → `/voice` (cloud, not local). Fast mode → `/fast`. History → Ctrl+R. Vim → built-in vim mode. Resume hint → `claude --resume`. Auto-permission classifier → native permission modes and auto mode. Usage meters → `/usage`. Background jobs → Bash `run_in_background`/Monitor.

### 3.7 Pi-only or excluded

| Item | Reason |
|---|---|
| herdr desktop (`herdr/`, `desktop-*`, `herdr-*`) | Third-party desktop multiplexer fed by Pi session RPC; exclude by design |
| Cross-session orchestrator messaging (`orchestrator-*.ts`) | Needs Pi session RPC between live orchestrators; portable only as a large MCP server |
| Shell TUI chrome, quiet-tools, pi-pretty, editor replacement, raw key input | Claude Code owns its prompt and renderer |
| Music | No terminal handoff; use a separate tmux/Zellij pane |
| `gentle_odd_phase` tool, execution-surface guard, child package injection, launcher/import-pi | Pi runtime surfaces |
| Review facade tools (`gentle_review*`) and two-step `cost_forecast` | Facade is Pi-only; the pre-run forecast is a portable idea that needs Go changes |
| Telemetry, runtime metrics, star prompt, banner, themes, visual profiles | EXCLUDED (removed) |
| Self-update, bundled installer, `pi-update` | EXCLUDED |
| Windows transport/audio | EXCLUDED |
| nan-provider, OpenAI fast tier, Codex, Claude bridge, model fallback | EXCLUDED (non-Claude) |
| `branch-pr`, `issue-creation`, `comment-writer`, telemetry contract, OpenCode role schema, review-integration v1 legacy | EXCLUDED |
| `odd/tasks/*` (244 logs) | gentle-shell's own development history; mine for ideas, never install |

## 4. Pi API → Claude Code mapping (summary)

| Pi API | Claude Code | Rating |
|---|---|---|
| `pi.on('tool_call')` | `PreToolUse` (allow/deny/ask/`updatedInput`) | NATIVE |
| `pi.on('tool_result' / 'tool_execution_end')` | `PostToolUse`, `PostToolUseFailure` | NATIVE |
| `pi.on('session_start' / 'session_shutdown')` | `SessionStart` (+`CLAUDE_ENV_FILE`) / `SessionEnd` | NATIVE |
| `before_agent_start`, `context_with_system` | CLAUDE.md / output style; per prompt `UserPromptSubmit` `additionalContext` | NATIVE |
| `input` | `UserPromptSubmit` (cannot rewrite text) | NATIVE |
| `agent_end`, `agent_before_settle`, `turn_end` | `Stop` (can block), `StopFailure` | NATIVE |
| `session_*compact` | `PreCompact` / `PostCompact` | NATIVE |
| `model_select` | `PreModelSwitch` / `PostModelSwitch` | NATIVE |
| `ctx.getContextUsage` | status line `context_window.*`; transcript for hooks | NATIVE |
| `ctx.ui.setStatus` / `setFooter` | `statusLine` | NATIVE |
| `ctx.ui.select/confirm/input` | `AskUserQuestion` | NATIVE |
| `registerTool` | MCP server tool | NATIVE |
| `registerCommand` | skill or `~/.claude/commands/*.md` | NATIVE (prompt-only) |
| `registerShortcut` | `keybindings.json` → `command:<name>` | APPROX |
| `sendMessage`, `appendEntry` | hook `systemMessage`; state file keyed by `session_id` | APPROX |
| `message_start/end`, `before_provider_request` | none in settings hooks | APPROX/NONE |
| `ctx.ui.setWidget`, `custom`, renderers | none in settings hooks | NONE without mods |
| `registerProvider`, `ctx.modelRegistry` | none | NONE |
| child `pi --mode rpc` | `.claude/agents/*.md` + Agent tool | NATIVE |

Claude Code **mods** (in-process JS/TS plugins with UI panes, bands, tool interception and `turn.step`) reportedly close most APPROX/NONE rows above. Per the mapping agent this needs Claude Code ≥ 2.1.287 and runs unsandboxed. **Not verified by hand yet**; see decision D1.

## 5. Phases

Ordered by value over risk. Every phase is a separate ODD feature with its own `lsh/tasks/<feature>.md`. Lines are rough forecasts.

### Phase 0 — Content parity (text only, low risk)

| ID | Work | Source | Target | Est. |
|---|---|---|---|---|
| P0.1 | Refresh ODD routing text (todo projection, test rules, 3-lookup trigger, unavailable verifier, fired-trigger defect) | `routing/pi.md` | `internal/components/agentguidance/routing.go` + golden files | ~150 |
| P0.2 | `lsh-judgment` protocol upgrade | `skills/judgment-day` | `internal/assets/skills/lsh-judgment`, `internal/assets/claude/agents/lsh-{judge-a,judge-b,fix}.md` | ~200 |
| P0.3 | `chained-pr` + `work-unit-commits` delivery strategy | `skills/chained-pr`, `skills/work-unit-commits` | `internal/assets/skills/` | ~100 |
| P0.4 | `skill-creator` refresh + `/skill-creation` command | `skills/skill-creator`, `prompts/skill-creation.md` | `internal/assets/skills/`, new command asset via Claude adapter `CommandsDir` | ~150 |
| P0.5 | Install `tui-design` (and optionally `gentle-ui-design`) | `skills/` | `internal/assets/skills/`, catalog | ~50 + assets |

Risk: item 3 only if `routing.go` text is consumed by tests or mirrored contracts; check golden and ratchet tests.

### Phase 1 — Guard hooks (`lsh guard`)

New CLI entrypoint `lsh guard pre-tool` reading the hook JSON on stdin, installed as `PreToolUse` hooks by `internal/components/agenthooks`.

| ID | Work | Port from |
|---|---|---|
| P1.1 | Hook plumbing: `lsh guard pre-tool` + installer entry + rollback via `mutationjournal` | — |
| P1.2 | Destructive-command parser (Bash) | `lib/destructive-command-guard.ts` |
| P1.3 | One sensitive-path list for Bash/Read/Edit/Write; migrate static denies to it | `lib/sensitive-paths.ts` |
| P1.4 | Conflict-marker check on `git commit` | `lib/delivery-conflict-markers.ts` |
| P1.5 | Delivered-test lint on Write/Edit of test files | `lib/delivered-test-lint.ts` |

Risk: item 2 (security guards) and item 5 (installer). Needs an independent verifier and native review. Port gentle-shell's tests for each guard as table tests.

### Phase 2 — ODD admission and measured facts

| ID | Work | Hook |
|---|---|---|
| P2.1 | Writer admission (`## Allowed edit surfaces`, valid entries, reason) | `PreToolUse` `Agent\|Task` |
| P2.2 | Verifier admission (named high-risk item) | same |
| P2.3 | Verifier settle reminder | extend `lsh review stop-hook` |
| P2.4 | RDD status line + review contract loaded only when on | `UserPromptSubmit` |
| P2.5 | Exploration budget counter; lower the mapping trigger to more than 3 lookups (deferred from P0.1) in `capabilitymanifest` and the orchestrator assets | `PostToolUse` |
| P2.6 | Context backstop from transcript usage | `PostToolUse` |
| P2.7 | Commit slice signal | `PostToolUse` Bash |

Risk: item 3 (changes how the orchestrator prompt is consumed). P2.4 depends on D2. Validate first that hook payloads expose enough for P2.6 (unverified).

### Phase 3 — Orchestrator split and session hygiene

| ID | Work |
|---|---|
| P3.1 | Full content diff of gentle-shell `assets/orchestrator*.md` vs leash orchestrator (explorer task) |
| P3.2 | Split leash orchestrator into core + cards (skills or `@`-imports), port missing sections (full delegation mode, parallel-review protocol, quota recovery, maintenance/rollback) |
| P3.3 | Session scratch: `SessionStart` TMPDIR via `CLAUDE_ENV_FILE`, `SessionEnd` cleanup, worktree registry |
| P3.4 | Review standing permission + per-clone consent latch |
| P3.5 | Skill registry injected via `SessionStart`/`UserPromptSubmit` context instead of "read the file" |

Risk: P3.2 is item 3 (mirrored prompts others consume) and the largest single change; P3.4 is item 2 (consent).

### Phase 4 — UX

| ID | Work |
|---|---|
| P4.1 | `statusLine` script (`lsh statusline`): ODD phase, context %, cost, RDD mode |
| P4.2 | macOS notifications via `Notification`/`Stop` hooks |
| P4.3 | Named model profiles + per-repo pin on top of the per-role picker |
| P4.4 | `lsh stats`, `lsh changes`, `lsh doctor` status summary |
| P4.5 | `lsh verify prepare` isolated verifier clone |

### Phase 5 — Optional, gated on D1

Mods-based UI (cards, bands, tool-row rendering), tower dashboard, design canvas, guide tour, cross-session messaging MCP server.

## 6. Open decisions

| ID | Decision | Options and tradeoff |
|---|---|---|
| D1 | Mods or settings hooks only | Hooks: Go-only, stable, enough for Phases 1-4. Mods: closest to gentle-shell's UI, but brings TypeScript back into a Go repo, needs Claude Code ≥ 2.1.287, unsandboxed. Recommendation: hooks now, revisit mods after Phase 4. **Resolved: hooks only; P5 dropped** |
| D2 | Keep review contract always in CLAUDE.md or load it only when RDD is on | Conditional loading saves tokens every turn but adds a hook dependency to correctness |
| D3 | Orchestrator cards as skills or `@`-imports | Skills load on demand (true lazy); imports always load (no savings, just structure) |
| D4 | `lsh-review-defect-workflow` strictness | Keep leash's hard rules or adopt gentle-shell's heuristic wording |
| D5 | Child context | `omitClaudeMd` for workers (restate rules in agent body) vs keep current prose disclaimer |

## 7. Verification debt in this roadmap

- `lib/` (318 files) was classified mostly from file headers and names.
- `assets/orchestrator*.md` was compared by headings only (P3.1 exists for this).
- Claude Code mods and the full hook event list were read from docs by an agent, not checked by hand.
- Whether hook payloads expose token usage for the context backstop is unverified.
- `odd/tasks` logs were compared by title only.
