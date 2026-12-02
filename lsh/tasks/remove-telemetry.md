# remove-telemetry

Objective: remove all gentle-ai telemetry (client, CLI command, hooks, collector server, deploy kit, contracts, docs, bench journey). Personal-use fork; supersedes macos-only L2 "deploy/telemetry — Conservarlo".
Branch: `chore/remove-telemetry`. Test runner: `go build ./... && go vet ./... && go test ./...` (known pre-existing failures: see odd/tasks/personal-trim.md L4/L7).

## Specs

- S1 (collector side): delete `cmd/gentle-telemetry/`, `internal/telemetrycollector/`, `deploy/telemetry/`, `docs/telemetry-collector.md`. No remaining reference to them.
- S2 (client side): delete `internal/telemetry/`, `internal/components/telemetryruntime/`, `contracts/telemetry/`, `internal/cli/telemetry*.go`, `internal/app/telemetry_testmain_test.go`, `docs/telemetry.md`. Remove every call site and hook-in: `gentle-ai telemetry` command (`internal/app/app.go`, `internal/app/help.go`), `TelemetryTrigger` (app.go, `internal/cli/run.go`, `internal/cli/sync.go`), `telemetry.IncrementSyncs` (sync.go), `telemetryRecordReviewOutcome` (`review_facade.go`, `review_last_event_closure.go`), the telemetry TestMain seam in `internal/cli/protocol_probe_test.go`, `DO_NOT_TRACK`/`GENTLE_AI_TELEMETRY` env in review tests, telemetry tests in `retired_codex_test.go`/`retired_workflow_text_test.go`, the Stop/SubagentStop `gentle-ai telemetry runtime claude --json` entries in `internal/components/agenthooks/claude.go` (install only review hooks) and its tests, bench journey `j4395` (`bench/journeys_issue4395.go`, `bench/review_declarations.go`, `bench/testdata/journeys.manifest`, `bench/results.json` entry), `.deadcode-baseline.txt` telemetry lines, and doc mentions (README.md:231, docs/usage.md, docs/architecture.md, docs/agents.md, docs/review-integration.md, `internal/cli/install.go:48` help, `internal/state/home.go:10` comment). Keep `internal/update/upgrade/executor.go:102` (agent-dir backup exclusion, unrelated) and the "context telemetry" wording in orchestrator prompts.
- S3 (legacy hook cleanup), user decision "Sync los quita automáticamente (recomendado)": existing `~/.claude/settings.json` files hold the exact command `gentle-ai telemetry runtime claude --json` under Stop/SubagentStop. Sync (and install) remove those exact entries, keeping every other hook byte-for-byte (JSONC preserved like uninstall's `removeSkillRegistryHook`); uninstall keeps recognizing it (`internal/components/uninstall/service.go` managedRetainedHookCommand). Only that exact command string is matched; arbitrary user hooks remain.
- S4: user decision "Lo borro yo a mano (recomendado)" — no code touches `~/.gentle-ai/telemetry.json`.

## Tasks

- T1 — S1 — writer — done (commit a491973c)
- T2 — S2 — writer — done (commit 7165949c)
- T3 — S3 — writer + verifier (Risk item 1: rewrites user settings) — done (commit: `fix(hooks): drop retired telemetry hooks on sync`)

## Log

- L1 (user): "Vamos a inventariar todo lo relacionado a telemetria, no lo necesito y es eliminarlo por completo"
- L2 (user decisions): hooks antiguos — "Sync los quita automáticamente (recomendado)"; telemetry.json — "Lo borro yo a mano (recomendado)".
- L3 (evidence): T1+T2 removed ~22.3k lines (137 files); go build/vet OK; app, cli, agenthooks, uninstall, bench module tests OK; go mod tidy dropped 8 go.mod / 46 go.sum lines. Slice boundary: T1 and T2 are deletion-only commits far past 400 lines (pure removals).
- L4 (evidence): T3 verifier found a blocker: shared `changed` flag deleted pre-existing empty user events depending on map order. Fixed with per-event flag; regression test (30 iterations) RED -> GREEN. Nested comments inside JSONC hooks are refused with the file unchanged (sync errors until the user moves them).
- L5 (evidence): full go build/vet/test OK except pre-existing internal/components/reviewassets TestOwnershipReuseRejectsLedgerWithoutMutation (Go json error text; untouched by this feature, see personal-trim L4/L7). bench module OK.
