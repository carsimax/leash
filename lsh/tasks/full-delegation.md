# full-delegation

Objective: port gentle-shell's full delegation mode (default on in leash, toggled from the TUI and CLI, enforced by the guard) and its review coordinator (`lsh review run`).
Branch: `feat/full-delegation` (from main 712ffcc15). Delivery: local work-unit commits, one per task. Test runner: `scripts/test.sh -count=1`, `go vet ./...`, `scripts/deadcode-ratchet.sh`. Risk: item 3 (installed orchestrator prompt and review contract text others consume), item 1 (`state.json` gains a field), item 2 (guard deny; consent must never be auto-granted by the review runner): independent verifier at the end.

## Specs

- S1 (mode setting, L2): `~/.lsh/state.json` field `orchestrator_mode` (`organic` | `full-delegation`); empty means full delegation (default on). `state.InstallState.EffectiveOrchestratorMode()` resolves it (parent, already added).
- S2 (prompt variant, port `assets/orchestrator-full-delegation.md`, `orchestrator-full-delegation-card.md`, `extensions/gentle-ai.ts:1478-1586`): in full delegation the installed Claude guidance (ODD routing block and orchestrator) replaces the organic "small work inline" rules instead of adding to them: the coordinator never implements; every authorized mutation of repository content (source, tests, docs, fixtures, configuration) goes to a bounded `lsh-work` writer whatever its size; if no writer can run, report the blocker and never edit a file yourself; the orchestrator keeps authorize, explore for routing, decide, ask, track (feature documents), commit, verify and report; Task Size decides tracking and risk, never who writes. The writer handoff/launch rules become an on-demand card. Organic mode renders exactly today's text. Applies on the next `lsh sync`/install; sync stays idempotent.
- S3 (CLI): `lsh orchestrator mode full-delegation|organic|status` (with `--json`, modeled on `lsh review mode`), writes the state and re-renders the guidance (runs the sync path) so the change takes effect; `status` is read-only and shows the effective mode and whether it is the default.
- S4 (TUI, L2 "con la opción de activar o desactivar desde la tui"): a screen reachable from the main menu shows the current mode and toggles it, then re-renders like the model picker does.
- S5 (guard, L3 "Texto + guard"): in full delegation, `lsh guard pre-tool` denies `Edit`, `Write`, `MultiEdit` and `NotebookEdit` in the primary session (no `agent_id`) except on feature documents (`lsh/tasks/*.md`, `odd/tasks/*.md` under the project) and Claude Code memory/plan files under `~/.claude` (e.g. `~/.claude/projects/*/memory/**`, `~/.claude/plans/**`); the deny message tells the model to launch an `lsh-work` writer with `## Allowed edit surfaces`. Subagents and organic mode are unaffected. Bash mutations are not covered (documented limit). Fails open like the other guards.
- S6 (review coordinator, L4, port `lib/review-coordinator.ts:180-396`, `docs/review-coordinator.md`): `lsh review run` drives one native review in one call: assess or status, then follows only `next_transition` (execute the returned operation tokens verbatim: start, status, acknowledge-approved; collect: run every returned `review.capture-result` concurrently in provider order, then status again), with a transition limit. It stops and prints a typed result for: not due, consent required (the provider envelope unchanged; the runner refuses any consent answer flag and never grants), correction or other model-authored input required, selection required, any stop reason code (unchanged), repeated capture, binding drift, unsupported operation (handoff), errors. After a successful acknowledgement it returns closed with the acknowledgement envelope. It never invents results, never rebuilds tokens, never retries a failed capture. Resume after the human's consent by running the selected invocation, then `lsh review run --lineage <id>` (or equivalent) continues. The Review Execution Contract text tells the orchestrator to prefer `lsh review run` and keeps the manual steps for what it hands back.

## Tasks

- T0 — S1 — inline — done (uncommitted with plan)
- T1 — S2 — delegated writer (parallel unit A) — pending
- T2 — S3, S4 — delegated writer (parallel unit B) — pending
- T3 — S5 — delegated writer (parallel unit C) — pending
- T4 — S6 — delegated writer (parallel unit D) — pending
- T5 — baselines, docs, seam check, verifier, native review — parent — pending

## Log

- L1 (user, 2026-12-02): "Quiero el modo delagacion completa como dedault encendido con la opcion de activar o desactivar desde la tui pero tamcome estaria bien en otra linea Coordinador de revisión si realmente aporta"
- L2 (exploration): gentle-shell full delegation is prompt-only (`extensions/gentle-ai.ts:1478-1586`, default organic in `lib/agent-profiles.ts:37`); leash plugs in through `RoutingOptions` (`internal/components/agentguidance/inject.go:38`), `RenderRouting` (`routing.go:76`), the option builders in `internal/cli/run.go:1743-1772`, and the review-mode TUI/CLI pattern (`internal/tui/model.go`, `internal/cli/review_mode.go:45`).
- L3 (user decision): "Texto + guard" — to: "Delegación completa: ... ¿Cómo lo hago cumplir?"
- L4 (user, 2026-12-02): "implementemos Coordinador de revision tambien". Exploration verdict: medium value (one call instead of 6-10, removes hand-built tokens and missed concurrent launches); risk: consent must never be auto-granted.
- L5 (route): four writers in parallel with disjoint surfaces. The orchestrator module baseline pins both orchestrator and review-contract bytes, so writers A and D do not regenerate `internal/components/agentguidance/testdata/orchestrator-module-baseline.json` or `routing-sha256.json` for each other's text: the parent regenerates goldens once at the end.
