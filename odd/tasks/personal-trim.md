# personal-trim

Objective: strip collaboration/contribution code and non-contributing markdown; project is personal-use only. Branch: `chore/personal-trim`. Delivery: local work-unit commits per phase. Test runner: `go test ./...` (or `scripts/test.sh`).

## Specs

- S1 (phase 1): "Tambien incluye los md que no aproten realmente al codigo revisa y lista" — delete the historical/process markdown that no code or test reads. Exact delete list:
  - Root: `PRD.md`, `PRD-AGENT-BUILDER.md`, `AI_POLICY.md`, `CONTRIBUTORS.md`, `TRADEMARKS.md`
  - `odd/1635-antigravity-concurrency.md` and every tracked `odd/tasks/*.md` EXCEPT `odd/tasks/personal-trim.md`
  - `docs/architecture/` (all 9 files)
  - `docs/audits/*.md` EXCEPT `docs/audits/2026-07-23-systemic-remediation-architecture.md` (read by `internal/recoverytrace/import_test.go:14`); keep `docs/audits/data/**` (read by `internal/recoverytrace/generate_test.go:16`, `generated_current_test.go:15`)
  - `docs/releases/v2.2.0-closure-ledger.md`, `docs/evidence/native-readonly-index.md`, `docs/release-v0.1.0-checklist.md`, `docs/community-roadmap.md`, `docs/consulting.md`
  - `e2e/organicruntime/README.md`, `bench/AGENT-PROMPT.md`
  - NOT deleted in phase 1: `docs/testing/organic-rdd-testing-guide.md` (read by `internal/cli/review_integration_contract_guard_test.go:125`).
  - Acceptance: `go build ./...`, `go vet ./...` and `go test ./...` pass; markdown links in remaining docs (README.md, docs/**) that point at deleted files are removed or fixed.
- S2 (phase 2, pending decision): remove repository collaboration (CONTRIBUTING.md, .github PR/issue templates, FUNDING, pr-check/pr-size/stale/discord workflows and scripts, README Support/Community sections, root collab skills, AGENTS.md entries) plus the tests that read them.
- S3 (phase 3, pending decision, Risk item 3): remove collaboration skills from the installed catalog (`internal/model/types.go`, `internal/catalog/skills.go`, `internal/assets/skills/*`, routing guidance) and their tests.

## Tasks

- T1 — S1 — delegated writer — done (commit: see git log, `chore: remove historical and process markdown`)
- T2 — S2 — pending user decision (groups A/C)
- T3 — S3 — pending user decision (group B)

## Log

- L1 (user): "ahora dentro de las siguientes fases a futuro es quitar todo el codigo relacionado a la colaboracion y desarrllo ya que este proyecto es solo para mi uso personal, inventaria primero"
- L2 (user): "Tambien incluye los md que no aproten realmente al codigo revisa y lista"
- L3 (user): "Vamos por fases" — phase 1 authorized. Parent check found recoverytrace and contract-guard tests read docs/audits/data, one audit md and the organic-rdd testing guide; those are excluded from S1.
- L4 (evidence): T1 removed 94 files and fixed 7 README.md links. go build/vet OK. Package tests internal/app, recoverytrace, catalog, telemetry, cli (guide tests) OK. `go test ./...` fails only internal/update (bash 3.2 lacks `declare -A`/`[[ -v ]]` in release scripts) and internal/components/reviewassets (JSON error text); both fail identically on main, so they predate this change. Leftover for T2: `skills/gentle-ai-collab-perfect/SKILL.md:119` mentions AI_POLICY.md.
