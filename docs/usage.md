# Usage

> [!NOTE]
> These docs track `main`, which may include unreleased changes. For the latest release, see the [v4.0.0 docs](https://github.com/Gentleman-Programming/gentle-ai/tree/v4.0.0/docs).

← [Back to README](../README.md)

---

## Organic Driven Development (ODD)

ODD keeps the existing explore → implement → proportionate checks flow. For substantial, authorized implementation, the agent automatically creates one feature document after exploration; you do not need to request task tracking or choose a storage mode. Small, understood work creates no durable task artifacts. Explanation, investigation, and proposal-only requests remain read-only.

### The ODD protocol

ODD runs by default on every request, in every configured runtime, without you asking for a workflow, a plan, or task tracking.

1. **Authorize** — establish whether the request authorizes a change; read-only work stays read-only.
2. **Explore** — explore the existing code and requirements first, proportionately to the request.
3. **Resolve uncertainty** — optional research for a named uncertainty, at most one assumption challenge for a high-consequence unproven premise, and a routed decision: continue when no human decision remains; otherwise the available compatible tool that represents it asks, and text only for a genuinely open clarification or no usable compatible interface. Independent ordinary decisions batch when the interface supports it, and provider consent keeps its closed lossless protocol and text is never its approval ([how decisions are asked](trigger-rules.md#asking-for-a-decision)).
4. **Classify** — by task size: small when understood, risk is contained, and the work could be resumed from the request plus `git diff`; large only when that resume test fails. Counts of files, commands, tests, fixes, or a requested todo list never decide it.
5. **Track before the first write** — for substantial work, create the feature document and its Engram mirror before the first source write, and tell you in one line which document was created and how many tasks it holds.
6. **Implement task by task** — route each task through the smallest useful topology with the default applicable test-first policy and applicable checks; check items off only with observed proof. Work units are committed in reviewable slices of about 400 authored changed lines on the feature branch (branch first when on the default branch), with tests and docs alongside the behavior and a Conventional Commit message; a unit whose Risk line names a high-risk item gets its own commit so native review can take it alone, and the last slice closes the feature. The feature document records the commit that holds each task as evidence.
7. **Close** — report the verified outcome, every failed or pending check, and the next step. The native review candidate is a work-unit commit or a PR slice, never a TODO checkbox and never the accumulated feature branch.

- **One feature document:** `lsh/tasks/<feature-name>.md` is the specification subagents read by reference, in a fixed order: a short header; `## Specs` with numbered `S#` that quote your exact strings, error messages, and examples verbatim, plus acceptance criteria and checks; `## Tasks` with one line per task (stable ID, linked `S#`, route, commit); and `## Log` last, where `L1` is your original request verbatim and later corrections, evidence, and rationale are appended. A requirement change rewrites only the affected spec and reopens only its task. Project-scoped Engram topic `lsh/<feature-name>/tasks` mirrors the full current document and file locator.
- **Handoffs:** workers receive a reference to the document, their task, and its `S#`, never a paraphrase of your request; they read until `## Log` and report which specs they covered. Verify reads the whole document, runs the spec's examples you authorized, against isolated state when they mutate data, and returns a verdict per spec. A failure you report is reproduced before anyone decides it already works.
- **Task size:** about 400 authored changed lines (additions plus deletions) per task is only a planning heuristic, not a task acceptance criterion, hard cap, counter-trigger, automatic stop, forced split, or review trigger. Keep the smallest coherent behavior with its tests and docs. If the correct, clear solution naturally exceeds it, briefly explain why and continue without size-only rework loops. Never delete spaces, blank lines, or comments for cosmetic savings, omit tests, minify, add gratuitous abstractions, or split artificially. Forward the same advisory-only instruction to delegated subagents. Existing repository policy and separate PR size gates remain unchanged.
- **Changes:** accepted user, review, or verification changes update affected intent and tasks together, preserve valid completed and unrelated work, and add new tasks or reopen invalidated tasks with a reason. Findings alone do not authorize expansion or automatic acceptance; routine corrections stay with their tasks. Checkoffs require observed outcomes and applicable proof; they are not approval or a review receipt. New business scope still needs your authorization.
- **Tests:** test-first applies by default when a relevant runnable deterministic test and a clear expected outcome exist: observed RED before implementation → GREEN → REFACTOR; otherwise explain the exception and run proportionate functional checks. Write one RED test per requested rule, covering the cases that rule names and asserting its observable effects (output, exit code, persisted data) through the public interface. For every existing command or option the change touches (it shares the changed code), add one test proving its previous behavior still holds; add no other cases. Before finishing, run each existing command that shares the changed code with the new or changed input against the previous code (`git stash` or a copy of HEAD) and against the change, comparing stdout, stderr, and exit code; any difference nobody asked for is a regression to fix and pin with a test. Shared state (a record, list entry, file, or setting other commands also create or read) goes through the existing function that already handles it, keeping its invariants (ordering, uniqueness, validation, normalization); writer prompts name those helpers. Update help text and docs for any changed command, option, or message. Record the runner in the feature document and forward the policy and runner to every implementation worker; never invent a runner.
- **Checking:** run applicable functional checks per task; a TODO checkbox does not trigger a review cycle. The native review candidate is a work-unit commit or a PR slice, never a TODO checkbox and never the accumulated feature branch. After each work-unit commit, when review is enabled, assess it with `lsh review assess --cwd <repo> --agent <runtime> --base-ref <last reviewed boundary> --committed-only --json` and read `review_due` and `review_due_reason` from the returned envelope. When `review_due` is `true` (`high_risk`), execute the returned `next_transition.command` verbatim — it is the exact preflight STATUS invocation for the same `--base-ref`/`--committed-only` selectors — and follow the transitions it returns; the reviewed boundary advances to this commit once that review is acknowledged. When `review_due` is `false`, record the reason (`passive`, `under_budget`, or `already_reviewed`) and continue: a `passive` commit needs no review and the boundary advances immediately, an `under_budget` medium commit (medium risk is not reviewed automatically; the name is a frozen wire spelling, not a size cap) stays pending in the slice until a high-risk commit closes it or the user asks for review, and `already_reviewed` means this exact range is already covered by terminal authority. When a high-risk unit follows pending `under_budget` commits, close the open slice first, assessing and reviewing it as the slice, so the high-risk commit is then reviewed alone against the new boundary. The first boundary is the branch point, and every reviewed boundary becomes the next base. Record the assessed tier and outcome per commit: `review_due`/`review_due_reason`, or the transition's acknowledged/declined/unavailable outcome. Existing risk, consent, and authority stay unchanged; never infer low risk from a failed assessment. Never skip an existing delivery gate.
- **Delivery:** at feature-document creation, forecast authored changed lines (additions plus deletions, generated files excluded) from the task list, and keep a running count from work-unit commits. Choose one delivery strategy per feature: `ask-on-risk` (default), `auto-chain`, `single-pr`, or `exception-ok`. When the forecast or running count exceeds about 400 authored changed lines, apply the chosen strategy only when you ask to publish (push or PR), never before a local work-unit commit; local commits stay separate from publishing. `ask-on-risk` asks once for the chain strategy (`stacked-to-main` or `feature-branch-chain`); `auto-chain` asks only for a missing chain strategy and slices automatically. Cache both choices, and record slice boundaries (which commits each PR holds) in the feature document. Resolve the `work-unit-commits` and `chained-pr` skills by registry name before planning or creating any PR.
- **Review consent:** when enabled, native candidate risk assessment comes first: passive/low stays silent with structural checks, no reviewer, and no consent ceremony; medium/high presents existing candidate consent and runs the native review plan only on grant. Declining uses ordinary policy. Inside a Claude Code session the question also offers "Review and allow this session", which remembers the answer for that session and repository (`lsh review consent status`, `lsh review consent revoke`; `lsh review mode disable` also clears it). Disabled review never starts or prompts; ordinary checks remain. This is prospective change risk, not defect severity or a model-selected threshold. Failed assessment never implies low risk; existing native continuations and authority still apply.
- **Resume:** before implementation or resume, the parent reads the full feature-specific Engram observation and actual task file, reconciles current code and evidence, and passes the locator, task IDs, and linked specs; the worker reads the document until `## Log` before edits. A stopped session leaves one `## Log` Handoff entry (done, pending, next action, gotchas) and a resume starts from the latest one. Read back both writes: they are not atomic. If Engram is unavailable, keep local progress and report the pending mirror; preserve conflicting versions rather than silently overwriting one.
- **Uncertainty:** research is optional, and a concise proposal is useful only for a real decision. A high-consequence unproven assumption can receive one independent read-only challenge—even in a small security-critical change. Deterministic failures need fixes, not debate; native review claims stay with its own refuter.

### Why ODD is the development workflow

ODD keeps intent, progress, and evidence in one feature document for substantial work. Small work needs no durable task artifacts.

### Research depth without a new phase

ODD research establishes the problem, intended outcome, constraints, and current evidence, then inspects relevant code. Depth adapts to uncertainty and consequence: no fixed questionnaire or mandatory rounds. Only real unresolved product decisions prompt a focused user question, one at a time with a stop/wait; delegated workers return gaps to the parent rather than assume choices.

Questions needing external evidence use available authorized documentation/web tools, preferably primary sources. Findings attribute material claims to URLs or code locations and distinguish verified facts, assumptions, contradictions, freshness, and gaps. The concise handoff includes a recommendation, tradeoffs, open questions, and implementation implications. A proposal is needed only for a real decision; unavailable tools are disclosed, never invented, and only unsafe decisions dependent on missing evidence pause.

When delegated, these instructions go to an existing fresh general exploration/research worker. Research stays read-only and introduces no new runtime command or persistence gate.

```mermaid
flowchart TD
    A[Request] --> B{Implementation authorized?}
    B -->|No| C[Explore or explain without task artifacts]
    B -->|Yes| D[Explore existing code]
    D --> E{Research useful and selected?}
    E -->|Yes| F[Scoped research]
    E -->|No| G[Resolve real scope decisions only]
    F --> G
    G --> H{High-consequence unproven premise?}
    H -->|Yes| I[One independent assumption challenge]
    H -->|No| J{Substantial implementation?}
    I --> J
    J -->|Yes| K[One feature document and full Engram mirror]
    J -->|No| L[Small work without durable task artifacts]
    K --> TT[Resolve applicable test-first policy and runner]
    L --> TT
    TT --> M[Implement next authorized task]
    M --> N[Applicable proportionate checks]
    N --> Q[Record truthful results]
    Q --> QC[Commit work units in reviewable slices, high-risk units alone]
    QC --> R{Tracked feature?}
    R -->|No| O{review user-enabled at work-unit commit boundary?}
    R -->|Yes| T[Update intent, tasks and full mirror]
    T --> U{Work remains or requirements changed?}
    U -->|Yes| V[Revise affected tasks within authorized scope]
    V --> M
    U -->|No| O
    O -->|Yes| P{Native candidate risk assessment}
    O -->|No| AB[Ordinary checks and policy]
    P -->|Passive or low| AC[Silent structural checks; no reviewer or prompt]
    P -->|Medium or high| AD{Existing candidate consent}
    P -->|Unavailable| AE[Follow native continuation; never assume low]
    AD -->|Granted| AF[Native review plan and authority]
    AD -->|Declined| AB
    AC --> Y[Existing native authority and delivery gates]
    AF --> Y
    AB --> Y
    Y --> AG{Running authored lines over 400?}
    AG -->|Yes| AH[Apply delivery strategy: chained PR slice]
    AG -->|No| S[Deliver]
    AH --> S
    W[Resume interrupted feature] --> X[Read full memory and task file; reconcile evidence]
    X --> TT
```

ODD adds shared agent guidance, not a new CLI, state engine, or mandatory planning phase. Instruction tests establish delivery, not autonomous compliance with every create/update/resume step. Existing risk-based functional checks and the user-owned review switch are unchanged; ODD never enables review.

---

## Persona Modes

| Persona   | ID          | Description                                                                       |
| --------- | ----------- | --------------------------------------------------------------------------------- |
| Gentleman | `gentleman` | Teaching-oriented mentor persona — pushes back on bad practices, explains the why |
| Neutral   | `neutral`   | Same teacher, same philosophy, no regional language — warm and professional       |
| Custom    | `custom`    | Keep your existing persona/config unmanaged — lsh does not inject a persona |

`custom` is a compatibility/ownership choice, not a persona editor. Use it when you already have your own persona instructions and want lsh to leave them alone.

---

## Interactive TUI

Just run it — the Bubbletea TUI guides you through agent selection, components, skills, presets, and managed uninstall flows:

```bash
lsh
```

Automatic update checks at TUI startup have a six-hour cooldown. A skipped or failed check does not label `Upgrade tools` as `(up to date)`; that label requires a completed successful check. Opening `Upgrade tools` or `Upgrade + Sync` after a skipped or failed check fetches fresh version information without waiting for the cooldown. If you enter either screen while the startup check is still pending, a skipped or failed result triggers one fresh check; a failure of that forced check does not start another automatic retry. Release advisories are fetched independently and do not determine update availability.

The uninstall flow is also available from the TUI menu. It lets you:

- select one or more configured agents
- select which managed components to remove (for example `persona` or `permissions`)
- confirm the exact uninstall scope before applying changes

Before any managed file is modified, `lsh` creates a backup snapshot so the configuration can be restored later if needed.

### Receipt-Driven Development during installation

The installer always enables Receipt-Driven Development globally and does not offer a choice; the final confirmation shows **review ON**. Review records bounded, independent review evidence for a frozen change candidate and supports a bounded correction process. It can add review time and model cost.

lsh saves global ON only after installation succeeds; an interrupted or failed installation leaves the global setting unchanged. Existing clone-local overrides remain unchanged, so a clone's effective mode can differ from the global setting. To turn review off, use the **Receipt-Driven Development** entry in the welcome menu or `lsh review mode disable --scope global`. Review evidence does not authorize commits, pushes, pull requests, or releases; ordinary repository policy still governs delivery.

### Disable TUI spinner animation

Set `LSH_NO_ANIMATION=1` to keep TUI spinner frames static:

```bash
LSH_NO_ANIMATION=1 lsh
```

This disables only spinner animation; install, update, sync, and uninstall operations continue normally. Unset the variable, or use any value other than `1`, to keep the default animation behavior.

---

## CLI Commands

### install

First-time setup — detects your tools, configures agents, injects all components. When installing a single agent with `--agent X`, lsh **merges** the new agent into the existing `installed_agents` list in `state.json` and **preserves** any existing `model_assignments` — it does not overwrite the full state.

```bash
# Full setup: Claude Code, neutral persona, every component, codegraph
lsh install

# Pick specific components and skills
lsh install \
  --agent claude-code \
  --component engram,skills,persona,permissions \
  --skill go-testing,skill-creator,work-unit-commits

# Dry-run first (preview plan without applying changes)
lsh install --dry-run
```

### skill-registry refresh

Write the project-local skill registry to disk on demand. Orchestrators do not need it: `lsh session start` injects the skills Claude Code does not list natively, as a table, in memory at session start, and `lsh skill-registry list` prints it.

```bash
lsh skill-registry refresh
lsh skill-registry refresh --force
lsh skill-registry refresh --cwd /path/to/project --quiet
```

The command scans project skills first (`skills/`, `.claude/skills/`, and other supported workspace roots), then the global Claude Code skill directory. Project-local skills win over same-name global skills; `list` shows the same disk winners without writing.

Every refresh rescans disk and compares the rendered bytes with `.atl/skill-registry.md`; even `--force` leaves identical bytes untouched. The adjacent `.atl/.skill-registry.cache.json` is a repairable SHA-256 hint, not authority to skip the scan. `--quiet` suppresses output, `--no-gitignore` leaves `.gitignore` alone, and the project-root guard still applies.

No hook runs this command. `lsh sync` removes the per-prompt refresh hook older versions installed, so projects no longer gain an untracked `.atl/` directory; existing `.atl/` directories are left alone.

See [Skill Registry](skill-registry.md) for the full index-first flow and diagrams.

### Community Tools

`install` always includes CodeGraph, and `sync` keeps it current. There is no separate menu to pick or install community tools; `install --force-community-tools` reinstalls CodeGraph at @latest and re-runs its reconcile.

### sync

Refresh managed assets to the current version. Run it after replacing or upgrading the `lsh` binary, including after `git pull && go build`. It does NOT reinstall binaries (engram) — only updates managed prompts, skills, MCP configs, and agent guidance.

A state that still lists the retired `gga` component makes sync (and install) remove the GGA files leash managed once, then drop `gga` from the state; see [Retired GGA](components.md#retired-gga). The retired `context7` component works the same way for its `~/.claude.json` entry; see [Retired Context7](components.md#retired-context7).

When no managed files change but manual actions remain, sync reports `No managed files changed; review the manual actions below.` The listed actions explain what was preserved or skipped; this summary does not imply a native agent was preserved.

Managed reviewer and runtime assets are version-bound to the binary. Until sync succeeds, review lifecycle operations fail closed when managed writer provenance is missing or mismatched.

> **Important:** `lsh sync` updates the agents recorded as installed by lsh™, not every AI agent config directory on your machine.
>
> lsh stores your selected install targets in `~/.lsh/state.json`. Future `sync` runs use that stored selection so lsh does not accidentally write into tools you did not choose to manage. If you rerun install and select only one agent, that new selection becomes the default sync scope.
>
> Before syncing, you can preview the active scope with `lsh sync --dry-run`. If you want to sync agents outside the stored selection, pass them explicitly with `--agent`.

```bash
# Preview which agents sync will update
lsh sync --dry-run

# Sync the agents currently registered in ~/.lsh/state.json
lsh sync

# Sync a specific agent only
lsh sync --agent claude-code
```

Sync is safe and idempotent — running it twice produces no changes the second time. When files change, the summary reports the changed file count and lists the changed file paths.

`sync` refreshes the managed component set for the selected agents. It does not support `--component`; use `--include-permissions` for the opt-in component that is excluded from the default sync scope.

After upgrading the binary, `lsh sync --dry-run` previews the selected targets; `lsh sync` refreshes their primary remote-authorization guidance. To select the managed client explicitly, use `lsh sync --agent claude-code`. This behavioral section is delivered with unconditional routing guidance, without requiring persona or `--include-permissions`. It requires explicit destination, operation, and credential/session authorization before remote work or ambient access discovery/reuse.

This update covers the primary instruction carrier only; executor roles require separate behavioral coverage. Existing automation modes and remembered approvals may suppress runtime prompts. The guidance is not a sandbox or a fresh-human-per-execution guarantee. Shared settings merging and historical profile cleanup (compatibility for existing user configurations) preserve existing permission-rule order.

### uninstall

Remove only the `lsh` managed configuration from one or more agents. This does not uninstall external packages or binaries — it removes managed prompt sections, MCP entries, skills/config fragments, and other managed files, then updates `state.json` accordingly.

Before any change is applied, `lsh` creates a backup snapshot of the affected files.

```bash
# Partial uninstall for specific agents
lsh uninstall \
  --agent claude-code

# Partial uninstall for specific components only
lsh uninstall \
  --agent claude-code \
  --component persona,permissions

# Complete uninstall of managed config from all supported agents
lsh uninstall --all

# Skip confirmation prompt
lsh uninstall --agent claude-code --component skills --yes
```

If no `--component` flag is provided for a partial uninstall, `lsh` removes all managed uninstallable components for the selected agent set.

A complete Claude Code uninstall removes the managed orchestrator rules and skills and retires any orchestrator module files left by an earlier release. It keeps module files lsh does not own. See [Claude Code orchestrator rules and skills](rollback.md#claude-code-orchestrator-rules-and-skills).

### update / upgrade

Check for and install new versions of the managed tools (`engram`). `lsh` itself is never downloaded or installed by these commands: update it with `git pull && go install ./cmd/lsh`. The pre-upgrade backup snapshot covers only the agents recorded in `state.InstalledAgents` (`~/.lsh/state.json`) — not every agent config directory that exists on your machine.

```bash
# Check if newer versions of engram are available
lsh update

# Upgrade engram
lsh upgrade
```

A failed check for one tool does not block results or upgrades for the other managed tools. Both commands show failed checks as `[!!]` and keep the partial-check warning visible; `upgrade` only attempts tools with a confirmed available update. When `update` shows an unknown version as `[??]`, the summary says the update state could not be determined instead of claiming everything is up to date.

Partial checks return exit code `0` when the remaining work succeeds. If every tool check fails, or an attempted upgrade fails, the command returns a non-zero exit code. `upgrade --dry-run` follows the same check policy without executing upgrades.

After any upgrade or manual binary replacement, run `lsh sync` to refresh all managed assets to the new version's content.

If GitHub rate-limits update checks, export `GITHUB_TOKEN` or `GH_TOKEN` before running `lsh update`/`upgrade`.

`upgrade` installs engram from the GitHub release (checksum-verified). It never runs `brew`: if a tool resolves to a Homebrew-managed binary, the upgrade is skipped with a warning containing `brew uninstall <tool>`; run that yourself and then `lsh install`.

`lsh` has no self-update: `update` and `upgrade` print `git pull && go install ./cmd/lsh` as the way to update it.

### model assignment

The TUI **Configure Models** screen lets you assign models to supported agents, including Judgment Day roles (`lsh-judge-a`, `lsh-judge-b`, `lsh-fix`). Configure the available slots for your selected agent.

For Claude Code there are no presets: the picker lists every role (ODD Explorer/Worker/Verify, JD Judge A/B and Fix Agent, and the six review roles) with its current model and effort, and Confirm saves all of them. The built-in defaults use `medium` effort for every role: Opus for ODD Verify, JD Judge A, review Risk, Refuter, and Validator; Haiku for ODD Explorer; Sonnet for the rest. The effort picker offers `default`, `low`, `medium`, `high`, `xhigh`, and `max` for every model (Fable, Opus, Sonnet, and Haiku). An explicit effort is passed to the in-process reviewer with `--effort` and written to generated agent frontmatter; `default` inherits the runtime default.

### Claude Code themes

For Claude Code, install and sync write two custom themes, `~/.claude/themes/leash-dark.json` and `leash-light.json`, built from the Claude palette, and every installed subagent carries a matching `color:` label. lsh never changes your `theme` setting: pick one with `/theme`, or set `"theme": "custom:leash-dark"` (or `custom:leash-light`) in `settings.json`. A complete uninstall removes both files.

### Claude Code status line

For Claude Code, global install and sync also write `~/.claude/lsh-statusline.sh` and set `"statusLine": {"type": "command", "command": "bash ~/.claude/lsh-statusline.sh"}` in `~/.claude/settings.json`, replacing any existing `statusLine` value (the previous `settings.json` is backed up and restorable). The one-line display shows model and effort, a context bar with the autocompact marker, the 5h and 7d limits with reset times, repo, branch, ahead/behind and the `+/-` diff, in the Claude palette; it needs `jq`. A complete uninstall removes the script and the `statusLine` key only while it still points at that script.

### doctor

Read-only ecosystem health diagnostics — no changes made to your configuration:

```bash
lsh doctor
```

Checks performed:

| Check | What it verifies |
|-------|-----------------|
| Tool binaries | Required tools present on `PATH` and successfully run a non-interactive version probe within five seconds (`--version`, or `version` for Engram); probe failures warn instead of reporting a healthy tool. Probe process trees are terminated before the check returns, including on timeout or cancellation. Shadow detection (wrong binary resolves first). |
| `state.json` validity | Parses `~/.lsh/state.json`, reports schema/corruption issues, and checks installed agents' managed config directories using the same adapters as install/sync. Missing directories suggest sync; unrecognized agent IDs warn and require state inspection. |
| Installed asset version | Compares the recorded installation version with the running binary; on a mismatch, recommends `sync` using that binary's absolute path and flags a different copy resolved through `PATH` |
| Engram MCP reachability | Confirms the Engram MCP server responds |
| Disk space | Warns when available space is critically low |

Each check reports **pass**, **warn**, or **fail** with an optional remedy hint. Run `doctor` first when troubleshooting an unexpected install or sync result.

After the checks, an informational **Claude status** section lists lsh-managed hooks per event (and any expected one that is missing), the orchestrator module layout and module count, the named agents `lsh-explore`, `lsh-work` and `lsh-verify`, the receipt-driven development mode with its deciding source, and the number of session scratch ledgers in `~/.lsh/scratch`. It never repairs anything and does not change the exit code.

### orchestrator mode

The Claude orchestrator has one workflow, full delegation: the orchestrator never implements. Every change to repository content, whatever its size, goes to a bounded `lsh-work` writer with an `## Allowed edit surfaces` section. `lsh guard pre-tool` enforces it: in the primary session, `Edit`, `Write`, `MultiEdit` and `NotebookEdit` are denied except on feature documents (`lsh/tasks/*.md`, `odd/tasks/*.md`) and Claude Code memory and plan files under `~/.claude`. Edits made through Bash are not covered.

Earlier releases also offered an `organic` mode, where small work stayed inline. It was removed. An `orchestrator_mode` of `organic` left in `~/.lsh/state.json` is read as full delegation and never causes an error, and `lsh orchestrator mode organic` is rejected with a message that says so.

```bash
lsh orchestrator mode status            # effective mode, and whether it is the default
lsh orchestrator mode full-delegation   # confirm it; replaces a stored "organic" value and runs sync
```

The change applies to new sessions after the sync.

#### Hook guards

`lsh guard pre-tool` also guards feature documents against an accidental wipe. For an existing `lsh/tasks/*.md` or `odd/tasks/*.md` file, a `Write`, `Edit` or `MultiEdit` asks for confirmation when the result keeps fewer than half of the lines of a document that had at least 10, or when a `## Specs`, `## Tasks` or `## Log` heading that was present is gone. The prompt names the file, the old and new line counts and any lost heading; approve it if the rewrite is intended, otherwise edit only the affected lines. It never denies, ignores new or unreadable files, and checks each call on its own, so a document can still be emptied in small steps.

`lsh guard post-tool` also runs an advisory prompt-injection scan on the content returned by `Read`, `WebFetch` and `WebSearch`, in the main session and in subagents. It looks for instruction-override phrases, role reassignment, system-prompt extraction requests, fake role tags (`<system>`, `[INST]`, `<<SYS>>`) and invisible Unicode. When something matches, it adds context naming the source (file path, URL or query) with up to 3 findings, each a category and an excerpt of at most 80 characters with invisible characters shown as `U+XXXX`, and tells the agent to treat that content as data, not instructions. It never blocks, content under 20 characters is skipped, and `Read` paths in a directory named exactly `injection`, or with a file name containing `injection` (the scanner's own source, tests and docs), are exempt.

`lsh guard post-tool` also warns in tiers as the context window fills, in the main session only. It reads the real window state from a bridge file, `~/.lsh/context/<session_id>.json`, which the installed statusline script refreshes on every render (a reading older than 60 seconds counts as absent, so there is no notice without a fresh statusline). When the remaining context is at or below 35% it adds a `Context warning` notice (keep the thread thin, delegate the next multi-step unit to a writer, `lsh-work`, refresh the feature document and its Engram mirror at the next task transition); at or below 25% it adds a `Context critical` notice (finish or hand off the current unit, record the next step in the feature document `## Log` and its mirror now, and expect compaction). A level fires immediately the first time and repeats only after 5 more tool calls; going from warning to critical fires immediately, and the level clears when the remaining context goes back above 35%. These tiers are independent of the 150k-token backstop. After a compaction, `lsh session start` (hook source `compact`) clears the tier level and counter and records the time; bridge readings not newer than that time plus 60 seconds are ignored. Every failure is silent.

### statusline segment

`lsh statusline --segment` reads Claude Code's statusLine JSON on stdin and prints one short line: the session's ODD phase (`exploring`, `planning`, `deciding`, `checking` or `implementing`, recorded by the `lsh guard post-tool` hook; omitted when unknown), the receipt-driven development mode and the session cost, for example `ODD implementing · RDD on · $1.23`. It prints nothing on bad input and never changes `statusLine` in `settings.json`. To add it to your own statusline script, keep stdin and append its output:

```bash
input=$(cat)
# ... your existing statusline built from "$input" ...
printf ' │ %s' "$(printf '%s' "$input" | lsh statusline --segment)"
```

For an asset-version warning, use the exact executable path printed by `doctor`, not a bare `lsh sync` that could select another installation. Paths requiring quoting use POSIX single quotes. If the invoked absolute path cannot be determined, `doctor` asks you to supply that path rather than suggesting a potentially different build. Sync refreshes assets for the selected build; it does not make different builds' asset versions agree.

### version

```bash
lsh version
lsh --version
lsh -v
```

### Other commands

| Command | Purpose | Docs |
|---------|---------|------|
| `restore [--list \| latest \| <id>] [--yes]` | Restore managed config from a backup snapshot | [Rollback](rollback.md) |
| `review` | Receipt-Driven Development review lifecycle, including `review assess` and `review mode` | [Review Integration](review-integration.md) |
| `codegraph init --cwd <project-root>` | Validate a project root, initialize its CodeGraph index (used by generated agent guidance), and add `.codegraph/` to the worktree's local Git exclude file | [Components](components.md) |
| `codegraph [--help\|-h]`, `codegraph init [--help\|-h]` | Show local CodeGraph initialization help and exit successfully without initializing an index; other CodeGraph commands are not forwarded | |
| `skill-registry list [--json]` | List the resolved, deduplicated skill set | [Skill Registry](skill-registry.md) |
| `guard floor [--cwd <repo>] [--base-ref <ref>] [--json]` | Read-only detector of weakened checks: diffs the working tree (tracked and untracked files) against `--base-ref` (default `HEAD`) and flags added `t.Skip(`, `.skip(`, `xit(`, `pytest.mark.skip`, silencers (`//nolint`, `@ts-ignore`, `@ts-expect-error`, `eslint-disable`, `istanbul ignore`, `# type: ignore`, `# noqa`), removed `t.Error`/`t.Fatal` assertions, deleted test files, and `TODO`/`FIXME`/`panic("not implemented")` added to non-test code. One line per finding (`path:line rule: text`) plus a summary; `--json` prints `{"schema":"lsh.floor-guard/v1","status","findings"}`. Exit 0 clean, 1 findings, 2 could not run (not a git repository, bad ref, git failure) | [Review Integration](review-integration.md) |

---

## CLI Flags (install)

| Flag                          | Description                                                                                                       |
| ----------------------------- | ----------------------------------------------------------------------------------------------------------------- |
| `--agent`, `--agents`         | Agents to configure (comma-separated)                                                                             |
| `--component`, `--components` | Components to install (comma-separated)                                                                           |
| `--skill`, `--skills`         | Skills to install (comma-separated)                                                                               |
| `--scope`                     | Install scope for agent-scoped files: `global` (default, writes to each selected agent's global config directory) or `workspace` (writes to the current project root). Also settable via `LSH_INSTALL_SCOPE` env var for CI/non-interactive use. |
| `--channel`                   | Release channel: `stable` (default), `beta`, or `nightly` (alias for `beta`). Also settable via `LSH_CHANNEL`. |
| `--claude-orchestrator-modules` | Global Claude Code only, now redundant: the global Claude Code install always delivers the orchestrator as always-on rules in `~/.claude/rules/` plus on-demand skills in `~/.claude/skills/lsh-*`, with nothing in `~/.claude/CLAUDE.md`. Rejected with `--scope workspace` or without `claude-code` in the selection. Sync, uninstall and restore limits: [Claude Code orchestrator rules and skills](rollback.md#claude-code-orchestrator-rules-and-skills). |
| `--dry-run`                   | Preview the install plan without applying changes                                                                 |
| `--force-community-tools`     | Force community tools (currently CodeGraph) to reinstall at `@latest` and re-run the reconcile, even when the installed CLI is current. Nothing is uninstalled first. Requires CodeGraph in the selection. |

### Isolated installs

A caller that keeps everything in its own folder sets these variables. Each one must be an absolute path; an invalid value stops the command before detection or any write, with an error that names the variable. When none is set, nothing changes.

| Variable | What moves | Path rule |
| --- | --- | --- |
| `LSH_HOME` | lsh's own state | Replaces `~/.lsh`: `state.json` (and its lock), `managed-assets.manifest.json`, `managed-assets.journal`, `backups/`. Install, sync, restore and backup deletion all use it. |
| `LSH_ENGRAM_BIN` | The Engram binary | An existing executable file. Install runs `<file> version` before writing anything, then uses that file for `engram setup` and agent configuration: no download, no `go install`, no PATH or registry change. While it is set, dependency detection runs no `git`, `curl`, `node`, `npm` or `go` command and no `npm config get prefix`, because those probes only feed warnings and Engram acquisition. |

Engram's memory data (`~/.engram`) is not moved.

## CLI Flags (sync)

| Flag                     | Description                                                                                          |
| ------------------------ | ---------------------------------------------------------------------------------------------------- |
| `--agent`, `--agents`    | Agents to sync (defaults to all installed agents)                                                    |
| `--skill`, `--skills`    | Skills to sync (comma-separated; defaults to selected preset skills)                                  |
| `--include-permissions`  | Include permissions sync (opt-in)                                                                    |
| `--scope`                | `global` (default) or `workspace`; `workspace` refreshes only workspace-scoped files. Also settable via `LSH_INSTALL_SCOPE`. |
| `--dry-run`              | Preview the sync plan without applying changes                                                       |

`--strict-tdd` was retired in v4.0.0: ODD uses applicable test-first development by default, and sync rejects the flag.

### Background-subagent flags

For both flags, the first value set wins: the CLI flag, then a non-empty env var, then the previously saved `on`/`off` choice, then `auto`. `auto` reuses a saved choice and never enables background subagents by itself; when nothing is saved, a non-interactive run resolves `auto` to `off`. Only an explicit `on` or `off` is saved for later runs.

## CLI Flags (uninstall)

| Flag                          | Description                                                             |
| ----------------------------- | ----------------------------------------------------------------------- |
| `--agent`, `--agents`         | Agents to uninstall managed config from (required unless using `--all`) |
| `--component`, `--components` | Managed components to remove only from the selected agents              |
| `--all`                       | Remove managed configuration from all supported agents                  |
| `--yes`, `-y`                 | Skip the confirmation prompt                                            |

---

## Typical Workflow

```bash
# First time: install everything
git clone https://github.com/carsimax/leash.git && cd leash && go install ./cmd/lsh
lsh install

# After pulling new changes: rebuild + sync
git pull && go install ./cmd/lsh
lsh sync

# Remove only managed persona config from one agent
lsh uninstall --agent claude-code --component persona
```

---

## Dependency Management

`lsh` auto-detects prerequisites before installation and provides platform-specific guidance:

- **Detected tools**: git, curl, node, npm, go
- **Version checks**: validates minimum versions where applicable
- **Install hints**: lsh prints hints only and never installs system dependencies (`xcode-select --install`, nodejs.org, go.dev/dl)
- **Dependency-first approach**: detects what's installed, calculates what's needed, shows the full dependency tree before installing anything, then verifies each dependency after installation
