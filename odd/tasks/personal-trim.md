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
- S2 (phase 2, user chose "Todo el grupo A"): remove repository collaboration: `CONTRIBUTING.md`; `.github/PULL_REQUEST_TEMPLATE.md`, `.github/ISSUE_TEMPLATE/`, `.github/FUNDING.yml`, `.github/grandfather-size-exceptions.json`; workflows `pr-check.yml`, `pr-size-policy.yml`, `close-stale-issues.yml`, `discord-notifications.yml`; `.github/scripts/check-pr-size*.cjs`, `.github/scripts/parse-linked-issues*.cjs`; README sections "Support the project" and "Community" (and any contributor/Discord/funding badges); root `skills/` collaboration skills `gentle-ai-collab-perfect`, `branch-pr`, `chained-pr`, `comment-writer`, `issue-root-resolution`, `systemic-issue-triage` and their rows in `AGENTS.md`. Tests that read those files lose only the assertions about them (whole test files when they exist only for them); assertions about the installed catalog skills under `internal/assets/skills/` stay for S3. Risk: item 5 (CI workflows removed).
- S3 (phase 3, user chose "Conservar work-unit-commits y chained-pr"): remove from the installed catalog `branch-pr`, `issue-creation`, `comment-writer`, `systemic-issue-triage` (`internal/model/types.go`, `internal/catalog/skills.go`, `internal/assets/skills/<name>/`, any routing/guidance text naming them) and their tests. Keep `work-unit-commits`, `chained-pr`, `cognitive-doc-design`, `judgment-day` and routing.go:199. Risk: item 3 (installed contract).
- S4 (phase 4, user chose "Solo compilo en local"): remove publishing: SignPath (`signpath-test.yml`, `.github/signpath/`, `docs/signpath-test.md`), `promote-stable-rc.yml`, `release.yml`, `.goreleaser.yaml`, release/signing scripts in `scripts/` and `docs/release-signing.md`, plus the code and tests that only serve them. Keep `ci.yml`. Mapped scope (explorer, L6): remove workflows `release.yml`, `promote-stable-rc.yml`, `signpath-test.yml`, `windows-full-suite.yml`; `.github/signpath/`; `.goreleaser.yaml`; scripts `release-preflight.sh`, `release-signing-preflight.sh`, `promote-stable-preflight.sh`, `canonicalize-release-public-keys.sh`, `verify-release-assets.sh`, `verify-release-distribution-policy.sh`, `require-ci-success.sh`, `install.sh`, `install.ps1`; packages `internal/releasepolicy/`, `internal/releasepolicycmd/`, `internal/releaseprovenancecmd/`, `internal/providercontractbundle/`, `internal/providercontractbundlecmd/` (only if no runtime caller remains); tests `internal/update/release_security_test.go`, `windows_distribution_policy_test.go` (move `TestWindowsInstallAndUpgradeContainNoRemoteBinaryOrScriptPath` minus its install.ps1 part if strategy.go assertions remain useful, else drop), `signpath_test_workflow_test.go`, `signpath_module_zip_test.go`, `install_script_test.go`; `formatter_ordering_test.go:222` reference; docs `docs/release-signing.md`, `docs/signpath-test.md`, README install-script and signature sections, `docs/platforms.md`, `docs/quickstart.md`, `docs/architecture.md:46`; `.gitignore` goreleaser entries. KEEP `ci.yml`, `scripts/test.sh`, `test-install-module-path.sh`, `darwin-release-blockers*`, `deadcode-ratchet.sh`, and all of `internal/update/upgrade/` (self-upgrade stays; local builds fall back to `go install`). Risk: item 5.

## Tasks

- T1 — S1 — delegated writer — done (commit: see git log, `chore: remove historical and process markdown`)
- T2 — S2 — delegated writer + verifier — done (commit `chore: remove repository collaboration tooling`)
- T3 — S3 — delegated writer + verifier — done (commit `feat(skills)!: drop collaboration skills from catalog`)
- T4 — S4 — explore, then delegated writer + verifier — in progress

## Log

- L1 (user): "ahora dentro de las siguientes fases a futuro es quitar todo el codigo relacionado a la colaboracion y desarrllo ya que este proyecto es solo para mi uso personal, inventaria primero"
- L2 (user): "Tambien incluye los md que no aproten realmente al codigo revisa y lista"
- L3 (user): "Vamos por fases" — phase 1 authorized. Parent check found recoverytrace and contract-guard tests read docs/audits/data, one audit md and the organic-rdd testing guide; those are excluded from S1.
- L4 (evidence): T1 removed 94 files and fixed 7 README.md links. go build/vet OK. Package tests internal/app, recoverytrace, catalog, telemetry, cli (guide tests) OK. `go test ./...` fails only internal/update (bash 3.2 lacks `declare -A`/`[[ -v ]]` in release scripts) and internal/components/reviewassets (JSON error text); both fail identically on main, so they predate this change. Leftover for T2: `skills/gentle-ai-collab-perfect/SKILL.md:119` mentions AI_POLICY.md.
- L5 (user decisions): Fase 2 — "Todo el grupo A (recomendado)"; Fase 3 — "Conservar work-unit-commits y chained-pr"; Releases y CI — "Solo compilo en local".
- L6 (user decisions for S4): Instaladores — "Borrarlos (recomendado)"; Windows CI — "Borrarla (recomendado)"; Self-upgrade — "Conservarlo por ahora (recomendado)".
- L7 (evidence): T2 verifier PASS on all 5 checks. Full `go test ./internal/... ./cmd/...` fails only the two known pre-existing packages (internal/update, internal/components/reviewassets).
- L8 (evidence): T3 removed 4 catalog skills. Verifier PASS on catalog/assets/tests/e2e, found blocker: sync failed when state.json listed a retired skill whose dir was gone. Fixed in internal/cli/run.go selectedSkillIDs (filters IDs not in catalog.MVPSkills()), RED->GREEN via TestRunSyncIgnoresPersistedSkillsRemovedFromCatalog. No retired-skill cleanup exists: already-installed copies stay on disk.
