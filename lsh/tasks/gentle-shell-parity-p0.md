# gentle-shell-parity-p0

Objective: Phase 0 of `lsh/roadmap/gentle-shell-parity.md`: bring leash's installed ODD routing text and workflow skills to gentle-shell's newer content (`.references/gentle-shell`, commit `eca0d32d2`), adapted to Claude Code and leash naming (`lsh`). Text and assets only; no new hooks or CLI.
Branch: `feat/gentle-shell-parity-p0` (from main 96c0db24c). Delivery: local work-unit commits, one per task. Test runner: `scripts/test.sh -count=1`, `go vet ./...`, `scripts/deadcode-ratchet.sh`.

## Specs

- S1 (routing, roadmap P0.1): port into `internal/components/agentguidance/routing.go` the newer ODD wording from `.references/gentle-shell/contracts/review-provider-contract-mirror/v1.7.0/bundle/routing/pi.md`: the Track step builds and refreshes the visible todo list (Claude Code task tools) from the feature tasks at each task transition; stricter test rules (each test asserts exit code, exact stdout and stderr, and that rejected input leaves stored data and counters unchanged; covers examples, boundaries and errors; never asserts internal storage); the mapping trigger at more than 3 sequential lookups (was ~5); "an unavailable verifier or subagent is reported as unavailable, never retried or escalated" in Close; "executing past a fired trigger inline is a routing defect". Keep leash-only content: the Claude ODD worker assignments table and the WebSearch/WebFetch rules. Drop Pi-only bindings (phase tool, runtime notices that leash does not emit).
- S2 (judgment, roadmap P0.2): port gentle-shell `skills/judgment-day/SKILL.md` into `internal/assets/skills/lsh-judgment/SKILL.md` (discovery vs scoped re-judgment modes, sweep budget, closed severity vocabulary BLOCKER/CRITICAL/WARNING/SUGGESTION, controller-frozen rows, exact fix-dispatch Markdown shape) and align `internal/assets/claude/agents/lsh-judge-a.md`, `lsh-judge-b.md`, `lsh-fix.md`. The skill still states that a judgment issues no receipt and carries no delivery authority.
- S3 (delivery skills, roadmap P0.3): port gentle-shell `chained-pr` (Oversized Delivery Menu, `size:exception` as target-repo policy, check the default branch instead of assuming `main`, a chosen single PR may hold several work-unit commits) and `work-unit-commits` (Delivery And Budget section with `ask-on-risk`, `auto-chain`, `single-pr`, `exception-ok`), keeping leash's existing assertions in `internal/assets/skill_text_parity_test.go` true.
- S4 (new/refreshed skills, roadmap P0.4 + P0.5): replace leash `skill-creator` with gentle-shell's newer version; install `tui-design` with its `references/` and `NOTICE.md` as a new managed skill. Assumption (L2): the `/skill-creation` command is not ported, because a Claude Code skill is already invocable as `/skill-creator`; `gentle-ui-design` stays out (optional in the roadmap).

## Tasks

- T1 — S1 — delegated writer (parallel unit) — done (mapping threshold now 3, L7) — `f41f80d27`
- T2 — S2 — delegated writer (parallel unit) — done — `d7402b2f4`
- T3 — S3 — delegated writer (parallel unit) — done — `7b54185b4`
- T4 — S4 — delegated writer (parallel unit) — done — `d62086290`
- T5 — docs + seam check (full suite once) — inline — done (this commit)

## Log

- L1 (user, 2026-12-02): "Si vamos con P0"
- L2 (decision, parent): `/skill-creation` dropped as redundant with native skill invocation; `CommandsDir` exists in the Claude adapter (`internal/agents/claude/adapter.go:191`) but nothing installs commands, so porting it would add a new user-config write path for no behavior gain.
- L3 (route): four writers in parallel, one per unit, disjoint surfaces; parent owns git, docs and the seam check.
- L4 (decision, parent): S1 mapping trigger "more than 3 lookups" not ported. In gentle-shell the 3 comes from a runtime exploration notice; leash derives ~5 from `ApproxSequentialLookupLimit` in `internal/agents/capabilitymanifest/manifest.go` and has no enforcement. Moved to roadmap P2.5 (exploration budget hook), where the number becomes enforced.
- L5 (evidence): writers stayed inside their surfaces. Parent fixes: ported `lsh-judgment/references/prompts-and-formats.md` (still had the old findings/evidence shape, inconsistent with the new JD-X-NNN rows); refreshed the pinned agent hashes in `internal/components/reviewassets`; skill dir count 11→12 in `internal/assets/assets_test.go`; `tui-design` was registered in the catalog but missing from `selectableFoundationSkills` (`internal/components/skills/presets.go`), so it would not install: RED in `TestAllSkillIDsIncludesEveryKnownSkill`, fixed, preset golden regenerated; docs/components.md lists it.
- L6 (evidence, seam check): `scripts/test.sh -count=1` fails only in 6 `internal/cli` install tests (`engram download not available in tests`); the same 6 fail on main 96c0db24c in a detached worktree, so they are pre-existing, not from this branch. `go vet ./...` OK, deadcode ratchet: no new unreachable functions. Risk: none (text and skill assets; adding a default skill is an addition, not a contract change). Native review not run (assets-only).
- L7 (evidence, 2026-12-02): the mapping threshold deferred in L4 is now 3: `ApproxSequentialLookupLimit: 3` (`internal/agents/capabilitymanifest/manifest.go:212`) and the installed guidance says "more than approximately 3 sequential lookups" (`internal/assets/claude/orchestrator.md:62`, `internal/assets/skills/_shared/lsh-orchestrator-sections.md:116`). T1 closed.
