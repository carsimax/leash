# p3-cards-session

Objective: Phase 3 of `lsh/roadmap/gentle-shell-parity.md`: the Claude orchestrator becomes a core plus on-demand cards (gentle-shell `assets/orchestrator*.md`), and sessions get a private scratch TMPDIR and the skill registry as injected context. P3.4 (review standing permission) is out of scope (L3).
Branch: `feat/p3-cards-session` (from main f7b27277f). Delivery: local work-unit commits, one per task. Test runner: `scripts/test.sh -count=1`, `go vet ./...`, `scripts/deadcode-ratchet.sh`. Risk: item 3 (mirrored orchestrator prompt) and item 5 (installer writes `~/.claude`): independent verifier at the feature's end.

## Specs

- S1 (cards by default, L2 "Bajo demanda (Recommended)"): the user-global Claude install delivers the orchestrator as the existing module pilot (core in `~/.claude/CLAUDE.md` plus `~/.claude/lsh/orchestrator/orchestrator-<module>.md`, read on demand through the core's "On demand: when ..., read ..." pointers) by default, without `--claude-orchestrator-modules`. The flag stays accepted. Project/workspace scopes stay monolithic. `lsh sync` converts an existing monolith install and stays idempotent. Uninstall still retires modules.
- S2 (more cards): sections that gentle-shell keeps in lazy cards move out of leash's core into on-demand modules where leash's core does not deliberately keep them (authority, safety, consent, review contract, Delegated Verification Gate and Simple Delegation stay in the core): at least the Work Routing Ladder and Canonical Lightweight Workflows (gentle-shell `orchestrator-delegation-reference.md`).
- S3 (missing sections, from the P3.1 diff): port into on-demand cards, adapted to Claude Code and leash naming with Pi-only content removed (`{{GENTLE_PI_*}}`, `subagent_run`, `/gentle:*`, `gentle_review*`, issue numbers): quota recovery (`orchestrator-quota-recovery.md`), maintenance/rollback (`orchestrator-maintenance.md`), verifier preparation failure and unobtainable proof plus verification proportionality and the parallel review protocol (`orchestrator-verification.md:24-44`). Full delegation mode is out of scope (leash has no profile toggle).
- S4 (session scratch, port `lib/session-scratch.ts`): a `SessionStart` hook (`lsh session start`) creates a private per-session directory under the hook's inherited temp dir, appends `export TMPDIR=<dir>` to `$CLAUDE_ENV_FILE` (Bash tool commands then use it), records a ledger under `~/.lsh/scratch/<session_id>.json` (0600), and sweeps scratch of ended sessions (dead owner process, after a grace period) with gentle-shell's refusal rules (name pattern, direct child of the recorded temp root, no symlinks, owned by the user). A `SessionEnd` hook (`lsh session end`) removes the session's scratch and ledger. Both fail open (exit 0, silent). The clone/worktree artifact registry and a `scratch clean` command are out of scope.
- S5 (skill registry as context, port `extensions/skill-registry.ts` injection): the same `SessionStart` hook refreshes the project skill registry (existing `lsh skill-registry` code) and returns it as `additionalContext` (a Skill / Trigger / Path table), on startup, resume, clear and compact. The orchestrator text says the registry arrives as session context and falls back to reading `.atl/skill-registry.md` when absent.
- S6 (install): `InstallRetainedClaudeHooks` adds the `SessionStart` and `SessionEnd` entries idempotently; uninstall removes them; help and docs updated.

## Tasks

- T1 — S1, S2, S3, S5 orchestrator wording — delegated writer (parallel unit A) — pending
- T2 — S4, S5 hook, S6 — delegated writer (parallel unit B) — pending
- T3 — seam check, roadmap status, independent verifier, native review — parent — pending

## Log

- L1 (user, 2026-12-02): "Si" — to: "Sigue P3: separar el orquestador y el scratch de sesión."
- L2 (user decision, D3): "Bajo demanda (Recommended)" — to: "¿Cómo cargo las tarjetas en leash?" Evidence: gentle-shell cards are lazy (`orchestrator-verification.md:3`); leash pilot exists (`internal/components/agentguidance/orchestrator_modules.go`), opt-in via `--claude-orchestrator-modules` (`internal/cli/validate.go:66-84`).
- L3 (user decision, P3.4): "Dejarlo fuera (Recommended)" — review consent stays per candidate.
- L4 (route): two writers in parallel with disjoint surfaces (A: agentguidance, orchestrator assets, install flag; B: new session hook command, agenthooks, uninstall). Each is several files and 100+ lines. Parent owns docs/roadmap status and the seam check.
