# claude-only: leash supports Claude Code only; every other agent is retired permanently

Branch `feat/claude-only` off `main` `8fbef3b2`. leash is a hard fork of gentle-ai (upstream kept as a read-only `upstream` remote for cherry-picks).
Delivery: work-unit commits on this branch; push and PR are separate user decisions. Each slice leaves `go build ./... && go vet ./... && go test ./...` green.

## Specs

- S1 (L1) "leash solo tendra soporte para claude code, se retira de forma definitiva cualquier otro agente". Retired: OpenCode, Kilo Code, Gemini CLI, Codex, Cursor, VS Code Copilot, Google Antigravity, Windsurf, Kimi Code, Qwen Code, Kiro IDE, OpenClaw, Pi, Trae IDE, Hermes, GitHub Copilot CLI, Conductor. The only agent ID left in `model`, `catalog`, `agents` factory/registry, CLI `--agent/--agents`, TUI selection, detection, doctor, sync, upgrade and persona/skills/theme switches is Claude Code. Delete the retired code, assets, tests and fixtures; do not leave dead branches or flags.
- S2 (L2, Q1) No cleanup path for retired agents: no install, uninstall, migration or detection code survives for them.
- S3 (L2, Q2) Gentle Shell (`internal/shellinstaller`, shell install CLI/TUI, `e2e/shell-*`, shell CI workflows, gentle-pi supplier scripts) is removed entirely.
- S4 (L2, Q3) Native review (RDD) keeps only the Claude reviewer; codex/opencode reviewer adapters and transport probes are removed.
- S5 (L2, Q4) `bench/` and `e2e/` keep only what exercises Claude Code or is agent-agnostic; everything else is deleted.
- S6 Claude Code behavior is preserved: install, sync, uninstall, doctor, review, persona, skills, hooks and telemetry for Claude produce the same output as before (existing Claude tests and golden files stay green, unchanged unless they enumerated retired agents).
- S7 Persisted state written by older versions (`~/.gentle-ai/state.json` with retired agents or Codex/Pi/OpenCode fields) still loads without error; retired entries are ignored.
- S8 Help text, README, docs, AGENTS.md, issue templates and .goreleaser stop mentioning retired agents.

## Tasks

- [ ] T1 (moved last, see L4) S1, S6 final seam trim: whatever remains in `model` agent IDs, `catalog/agents.go`, `agents/factory.go`, registry, discovery, capability manifest, `cli/validate.go`, `cli/install.go` flags/help, doctor map → Claude only, with tests asserting `--agent <retired>` is rejected (route: writer) — commit:
- Each T2-T7 slice removes its agents end to end: package, assets, its entries in every seam (catalog, factory, model ID, capability manifest, CLI detection/flags, doctor, TUI, persona/skills/theme/etc. switches) and its tests/fixtures, so the slice is green on its own.
- [x] T2 S3 Gentle Shell removal (route: writer, task mx3wnva0-3-7r1n) — `shell` now `unknown command "shell"` (TestRunArgsShellCommandIsRetired); go build/vet ok; go test -timeout 30m only L5 failures — commit: b4912232
- [x] T3 S1, S2 Pi removal (route: writers mx3y1gh6-4-p88e timed out, mx44ayk6-5-hqv5 finished) — `--agent pi` → `unsupported agent "pi"`, `--pi-background-subagents` → `flag provided but not defined`, legacy state.json with Pi fields loads (state_test.go); review recovery tests retargeted from Pi `--input` to stubbed claude-code adapter; go build/vet ok; go test -timeout 30m only L5 failures — commit: see git log (feat!: remove Pi agent)
- [x] T4 S1, S2, S4 OpenCode removal incl. reviewer/transport (route: writer mx452a7w-6-4tzk + continuation mx47ropf-7-t0o0) — `--agent opencode` → `unsupported agent "opencode"`, `--opencode-background-subagents` → `flag provided but not defined`; TestLegacyStateWithOpenCodeFieldsLoads; RED on git archive HEAD (3 fails) → GREEN; go build/vet (+GOOS=windows) ok; go test -timeout 30m only L5 failures — commit: see git log (feat!: remove OpenCode agent)
- [ ] T5 S1, S2, S4 Codex removal incl. reviewer adapter and telemetry (route: writer) — commit:
- [ ] T6 S1, S2 Gemini + Antigravity removal (route: writer) — commit:
- [ ] T7 S1, S2 remaining agents (Cursor, Kiro, Kimi, Qwen, Windsurf, Kilo, VS Code Copilot, Copilot CLI, OpenClaw, Trae, Hermes, Conductor) (route: writer) — commit:
- [ ] T8 S1, S2, S7 leftover seams: TUI, uninstall, sync, upgrade executor, state fields, telemetry text, system paths, golden fixtures (route: writer) — commit:
- [ ] T9 S5 bench/ and e2e/ (route: writer) — commit:
- [ ] T10 S8 docs, README, AGENTS.md, templates, CI workflows, .goreleaser (route: writer) — commit:

## Log

- L1 2026-11-30 user (verbatim): > El primer cambio es que leash solo tendra soporte para claude code, se retira de forma definitiva cualquier otro agente
- L2 2026-11-30 user decisions: Q1 retired-agent cleanup path: "No, borrar todo (Recomendado)"; Q2 Gentle Shell: "Sí, retirar por completo (Recomendado)"; Q3 RDD reviewers: "Solo revisor Claude (Recomendado)"; Q4 bench/e2e: "Borrar lo no-Claude (Recomendado)".
- L3 2026-11-30 explore map (task mx3vsmv3-1-4zlp): seams at internal/model/types.go:58-77, internal/catalog/agents.go, internal/agents/factory.go, internal/cli/validate.go:239-254, internal/cli/install.go:41-65, internal/cli/doctor.go:52-66, internal/tui/model.go:4404-4442, internal/update/upgrade/executor.go:278-321, internal/components/persona/inject.go:705-726, internal/state/state.go:47-155, internal/cli/review_transport_capability.go:97, internal/telemetry/*. Largest blocks: internal/shellinstaller (~390 files), e2e/shell-* (~100), internal/opencode + components/opencode* (~110). Separate Go modules: bench/go.mod, .github/signpath/go.mod.
- L4 2026-11-30 T1 seams-first attempt (task mx3vywq7-2-ud03) built and vetted but turned 168 tests in 24 packages red, because retired agents' tests depend on the seams. Parent reverted it and reordered: per-agent end-to-end slices first (T2-T7), final seam trim last (T1).
- L5 2026-11-30 baseline `go test ./...` on 8fbef3b2 (macOS, /tmp/leash-baseline.out): pre-existing failures, not caused by this feature: internal/cli times out at the default 10m (use `-timeout 30m`); internal/components/reviewassets TestOwnershipReuseRejectsLedgerWithoutMutation/hash_number (Go json error text differs); internal/update TestReleaseSecurityScripts*/TestCanonicalReleasePublicKeys* (macOS bash 3.2 lacks `[[ -v` and `declare -A`). Slices must not add failures beyond these.
- L6 2026-11-30 native review of b4912232 stopped with `lens_context_budget_exceeded` (91.7k deleted lines; no authority created). User chose "Desactivar RDD en este clon (Recomendado)"; parent ran `gentle-ai review mode disable --scope clone` (clone-local: off). Slices continue with build/vet/test plus parent spot check.
- L7 2026-11-30 odd-claude's separate review switch still flagged the uncommitted T3 tree; per the same L6 decision the parent ran `odd-claude review-mode disable --scope clone` (clone-local: off). T3 writer mx3y1gh6-4-p88e timed out after stalling 30 min in a bash `go test`; its tree builds and vets; parent rerunning the full suite.
- L8 2026-11-30 T3 leftovers for later slices: `--input`/`--materialize` branch in internal/cli/review_provider_role_capture.go has no accepting runtime left (dead code, clean in T4/T5/T7); README "Gentle Shell is a separate Pi integration package" paragraph → T10.
- L9 2026-11-30 T4 leftovers: Kilocode reuses former OpenCode assets (internal/assets/opencode/{orchestrator.md,persona-gentleman.md,commands/}, permissions/kilocode_overlay.go, `opencode.json` under ~/.config/kilo) → remove with Kilocode in T7; e2e/e2e_test.sh, e2e/lib.sh, e2e/Dockerfile.* opencode-ai installs → T9; telemetry.NoticeLine "Pi/OpenCode/Codex" text and reviewtransaction rctx3/DeriveOpenCodeReviewRepositoryContextHandle, recoverytrace/rows.go, risk.go comments → T8; scripts/test-review-contract-package.sh `opencode-provider-role` schema kept on purpose → T8/T10; docs/non-interactive.md `--pi-background-subagents` → T10. Parent removed stale `.refusal-ratchet-baseline.txt` entry via widened writer surface.
