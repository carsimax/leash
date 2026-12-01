# remove-telemetry

Objective: remove all gentle-ai telemetry (client, CLI command, hooks, collector server, deploy kit, contracts, docs, bench journey). Personal-use fork; supersedes macos-only L2 "deploy/telemetry — Conservarlo".
Branch: `chore/remove-telemetry`. Test runner: `go build ./... && go vet ./... && go test ./...` (known pre-existing failures: see odd/tasks/personal-trim.md L4/L7).

## Specs

- S1 (collector side): delete `cmd/gentle-telemetry/`, `internal/telemetrycollector/`, `deploy/telemetry/`, `docs/telemetry-collector.md`. No remaining reference to them.
- S2 (client side): delete `internal/telemetry/`, `internal/components/telemetryruntime/`, `contracts/telemetry/`, `internal/cli/telemetry*.go`, `internal/app/telemetry_testmain_test.go`, `docs/telemetry.md`. Remove every call site and hook-in: `gentle-ai telemetry` command (`internal/app/app.go`, `internal/app/help.go`), `TelemetryTrigger` (app.go, `internal/cli/run.go`, `internal/cli/sync.go`), `telemetry.IncrementSyncs` (sync.go), `telemetryRecordReviewOutcome` (`review_facade.go`, `review_last_event_closure.go`), the telemetry TestMain seam in `internal/cli/protocol_probe_test.go`, `DO_NOT_TRACK`/`GENTLE_AI_TELEMETRY` env in review tests, telemetry tests in `retired_codex_test.go`/`retired_workflow_text_test.go`, the Stop/SubagentStop `gentle-ai telemetry runtime claude --json` entries in `internal/components/agenthooks/claude.go` (install only review hooks) and its tests, bench journey `j4395` (`bench/journeys_issue4395.go`, `bench/review_declarations.go`, `bench/testdata/journeys.manifest`, `bench/results.json` entry), `.deadcode-baseline.txt` telemetry lines, and doc mentions (README.md:231, docs/usage.md, docs/architecture.md, docs/agents.md, docs/review-integration.md, `internal/cli/install.go:48` help, `internal/state/home.go:10` comment). Keep `internal/update/upgrade/executor.go:102` (agent-dir backup exclusion, unrelated) and the "context telemetry" wording in orchestrator prompts.
- S3 (legacy hook cleanup), user decision "Sync los quita automáticamente (recomendado)": existing `~/.claude/settings.json` files hold the exact command `gentle-ai telemetry runtime claude --json` under Stop/SubagentStop. Sync (and install) remove those exact entries, keeping every other hook byte-for-byte (JSONC preserved like uninstall's `removeSkillRegistryHook`); uninstall keeps recognizing it (`internal/components/uninstall/service.go` managedRetainedHookCommand). Only that exact command string is matched; arbitrary user hooks remain.
- S4: user decision "Lo borro yo a mano (recomendado)" — no code touches `~/.gentle-ai/telemetry.json`.

## Tasks

- T1 — S1 — writer — pending
- T2 — S2 — writer — pending
- T3 — S3 — writer + verifier (Risk item 1: rewrites user settings) — pending

## Log

- L1 (user): "Vamos a inventariar todo lo relacionado a telemetria, no lo necesito y es eliminarlo por completo"
- L2 (user decisions): hooks antiguos — "Sync los quita automáticamente (recomendado)"; telemetry.json — "Lo borro yo a mano (recomendado)".
