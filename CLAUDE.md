# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## What this is

`leash` is a personal, macOS-only fork of Gentle AI (upstream gentle-ai): a Go CLI/TUI (`lsh` binary) that installs and syncs managed assets into Claude Code's config root (`~/.claude`): ODD guidance, skills, MCP entries, permissions, hooks, the review contract, Engram memory wiring, and community tools such as codegraph. The module path is still upstream (`github.com/gentleman-programming/gentle-ai/v5`), so never `go install` the remote module path (`...@latest`): that fetches upstream code. `go install ./cmd/lsh` from this clone is the way to build. There are no releases, no CI workflows and no self-upgrade. Ongoing trim work (telemetry, themes, Windows/Linux, brew and collaboration tooling removed) is recorded in `lsh/tasks/*.md`.

## Commands

```bash
go install ./cmd/lsh                     # build into $(go env GOPATH)/bin (the only way to update: git pull && go install ./cmd/lsh)
go vet ./...
go test ./...                             # full suite
scripts/test.sh -count=1                  # faster full run: shards ./internal/cli and ./internal/reviewtransaction across CPUs
go test ./internal/cli -run '^TestName$'  # single test
go test ./internal/components -update     # rewrite golden files in testdata/
scripts/deadcode-ratchet.sh               # fails on NEW unreachable functions (.deadcode-baseline.txt); --update after removing dead code
lsh install --dry-run                                        # smoke test
```

Other regeneration flags: `-update` in `internal/components/agentguidance` (skill-routing eval baseline in `testdata/routing/`), `-update-journey-manifest` in `bench`. `internal/gofmtcheck` is a test that enforces gofmt on tracked files, and `internal/cli/refusal_resolution_ratchet_test.go` ratchets against `.refusal-ratchet-baseline.txt`.

Some tests read docs directly (for example `docs/testing/organic-review-testing-guide.md`), so grep for a markdown path before you delete or move it.

## Architecture

Flow: CLI flags or Bubbletea TUI → detection and flag normalization → `planner` resolves components and dependency order → `pipeline` runs adapter/component steps with backups and rollback → `verify` reports readiness.

- `cmd/lsh`: entrypoint. `internal/app`: command dispatch and runtime wiring. `internal/cli`: flags, validation, install orchestration, dry-run, and the large `review*` command family (the heaviest test package).
- `internal/model` (domain types and IDs) + `internal/catalog` (registry of agents, skills, components). Adding a component or skill touches both, plus `internal/assets`.
- `internal/agents/<agent>`: adapters own every agent-specific path and config strategy. **Golden rule: agent-specific paths belong in adapters; reusable behavior belongs in `internal/components/<component>/` or shared orchestration packages.**
- `internal/components/*`: per-component install/inject logic. `filemerge` does marker-based merging so user content is never clobbered; `mutationjournal` and `internal/backup` keep before-images so every managed write can be rolled back. Any new user-config write needs a recovery story.
- `internal/assets`: embedded skills, guidance and templates (`go:embed`), which is what gets installed. Root `skills/` holds repo-maintainer skills and is not installed.
- `internal/assets/claude/orchestrator/{rules,skills}/*.md`: the orchestrator prompt, one markdown asset per installed rule or skill, each the whole installed file with `{{LSH_*}}` placeholders. `internal/components/agentguidance/render.go` renders them (placeholders only, no Go-held prose) and `inject.go` delivers them; the behavior checklist (`behavior_checklist_test.go`, `<!-- b:ID -->` anchors) and the installed-contract tests (`installed_contract_test.go`, `installed_code_contract_test.go`) check them. Hook notices (`internal/oddsignal`) and deny reasons (`internal/guard`) share their vocabulary, so reword them together.
- `internal/reviewtransaction`, `reviewerprovider`, `consentenvelope`, `contracts/review-integration/`: the review engine (receipts, authority, transport, schemas).
- `internal/update` (+ `upgrade/`): version checks and upgrades for `engram` only, without Homebrew (release download plus sha256).
- `internal/state`: install state in `~/.lsh/state.json`. `internal/tui`: Bubbletea screens.
- `bench/`: journey benchmark harness. `e2e/organicruntime`: tests against a real agent runtime.

Invariants: `lsh sync` must be idempotent (a no-op when assets are current); the TUI should mirror CLI behavior where intended.

## Repo skills

Load the matching skill before writing code (this replaces the former `AGENTS.md` index):

| Skill | When |
|---|---|
| `skills/cognitive-doc-design/SKILL.md` | Writing docs that must reduce reader/reviewer cognitive load |
| `skills/work-unit-commits/SKILL.md` | Splitting work into deliverable commits or chained PRs |
| `skills/lsh-review-defect-workflow/SKILL.md` | review defects about receipts, authority, recovery, delivery gates, kill switches |
| `skills/lsh-bench/SKILL.md` | Touching `bench/`, journeys, driven mode, journey corpus, bench axes |

More maps: `docs/CODEBASE-GUIDE.md` → `docs/codebase/*.md` (repository map, maintainer playbook).
