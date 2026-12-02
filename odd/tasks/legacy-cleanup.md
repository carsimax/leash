# legacy-cleanup

Objective: remove legacy code (migrations for old installs, upstream-collaboration infra, legacy review formats, single-agent leftovers) without losing current behavior. Branch: `chore/legacy-cleanup`. Delivery: local work-unit commits per phase. Test runner: `scripts/test.sh -count=1`, `go vet ./...`, `(cd bench && go test ./...)`, `scripts/deadcode-ratchet.sh`.

## Specs

- S0 (F0 baseline): record pre-existing test failures and smoke outputs (`--help`, `review --help`, `doctor`, `sync --dry-run`, `review mode status` in factura-app [off] and 120-CALMECAC [on by default]) from a binary built at main 7b7d5b81. Every phase re-runs the smokes and diffs them.
- S1 (F1 dead code, risk ~0): delete the tracked npm stub (`package.json`, `pnpm-lock.yaml`, `node_modules/`); always-false `skipWorkspaceRoutingGuidance` and its branches (`internal/cli/sync.go`); duplicate branch in `RuntimeContextBudget` (`internal/reviewerprovider/capture_runtimes.go`); `NewMVPRegistry` (`internal/agents/factory.go`); move `agentbuilder.MockEngine` into test code. Keep `retired_*_test.go` (they guard the kept unknown-agent rejection). The target_status legacy projection moves to S4 (it reads the v1 store).
- S2 (F2 install migrations): disk check (2026-12-01) found no SDD assets, legacy hooks, `~/.claude/CLAUDE.md`, theme/output-style, `~/.claude/mcp/*` or persona alias; `~/.gentle-ai/state.json` holds only `installed_agents: null`. Remove `internal/components/legacyassets`, `scripts/gen-sdd-agent-digests`, `uninstall/retired_sdd.go`, `migrateLegacyOrchestratorSection`, theme/output-style/persona/ATL strippers, persona alias migration, telemetry hook prune, trigger-rules strip, legacy CODEGRAPH cleanup, strict-tdd strip, engram/context7 legacy MCP files, `LegacySharedMarkerPath`. KEEP backup `PathKindUnknown`, unknown agent ID rejection, `stripOrphanMarkers`.
- S3 (F3 upstream infra): `internal/recoverytrace` + `docs/audits/data`, `scripts/crosslane*`, `scripts/test-review-contract-package.sh`, refusal ratchet test + `.refusal-ratchet-baseline.txt`, bench `journeys_issueNNNN.go`. Decision L4: delete only bench upstream-issue journeys; keep the rest of `bench/` and `e2e/organicruntime`. Also: `review_defect_report.go` keeps writing local reports but stops pointing at the upstream issues URL (L4).
- S4 (F4 review legacy): v1 store + `review-resume` + `review-bundle-export/import` (L4) + never-populated legacy projection in `target_status*.go`, old `rdd-mode` mirror write + read fallback (all 4 repos with the old path also have the new one: CALMECAC, ca-clinic-monorepo, factura-app, screen-hub), `review validate`/`invalidate`, `lens-context --delivery`, historical-compat v2 records (0/29 local stores match), `v3` occupancy check.
- S5 (F5 contract): default `--contract` to v2, remove `contracts/review-integration/v1` and v1 branches, adjust bench journeys.
- S6 (F6 optional, not planned): collapse Adapter/capability manifest/TUI agent screen.

## Tasks

- T0 — S0 — parent — done
- T1 — S1 — parent — done (commit `chore: remove dead single-agent branches and npm stub`)
- T2 — S2 — pending

## Log

- L1 (user): "Necesito que revisemos a fondo este repositorio ya que hay mucho codigo legacy ... quiero un plan para eliminarlo pero con precaucion para no perder la funcionalidad actual"
- L2 (user): "Vamos con ese plan y vamos por fases"
- L3 (evidence): smokes captured from baseline binary; `review mode status`: factura-app off (clone_local), 120-CALMECAC on (default).
- L4 (user decisions): bench/e2e — "Solo journeys upstream (Recommended)"; bundles — "No, bórralo (Recommended)"; defect report — "Conservar, quitar URL (Recommended)".
- L5 (evidence T0): baseline vet OK, bench OK, deadcode OK (11 stale entries). Two failures in the first full run were caused by an edit made mid-run (`undefined: guidanceAdapters`); both pass on a clean main worktree and on the branch. No pre-existing failures remain (reviewassets now passes).
- L6 (evidence T1): `scripts/test.sh -count=1` EXIT 0, `go vet ./...` OK, bench OK, deadcode ratchet OK (baseline tightened by 11 stale lines). Smokes identical to F0 except binary path, `+dirty` and free disk space.
