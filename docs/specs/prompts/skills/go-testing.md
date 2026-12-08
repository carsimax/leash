# go-testing

## 1. Role

Guidance for writing or changing Go tests so they check behavior and can fail for a real reason. Loaded by whoever writes the tests: the orchestrator may load it, or pass its path to an `lsh-work` writer. Covers table-driven tests, Bubbletea TUI models, golden files, integration tests and coverage work.

It does not cover finding out why an existing test fails; that goes to `lsh-debugging`.

Should trigger:

- "Add table-driven tests for this Go function and cover the error cases"
- "How do I test a Bubbletea model Update with teatest and a golden file?"
- "Add table-driven Go tests for calc.Sub in calc/calc_test.go"
- "Raise coverage of this package"

Near-misses:

- "The test is failing and I need to find the root cause of the regression" (lsh-debugging)
- "Split my pull request into smaller reviewable slices" (chained-pr)
- "Author a new bench journey" (lsh-bench)
- "Write tests for this Python module" (not Go)

## 2. Required behaviors

1. **Table-driven by default.** Cases live in a slice of structs and run through `t.Run(tt.name, ...)`. Assertions target behavior and resulting state, not internal details.
2. **Isolated file system.** Files go under `t.TempDir()`. Reason: tests that touch the real home directory leak state from one run to the next.
3. **Integration tests are skippable.** They skip under `testing.Short()` (`go test -short`).
4. **Bubbletea models are tested as functions.** Call `Model.Update()` with a `tea.Msg` and inspect the returned model. `teatest` is used only for flows that need a running program.
5. **Deterministic goldens.** Golden files are updated only through the repository's `-update` flag; the diff is reviewed; the test is then run again without the flag.
6. **Small mocks at boundaries.** Mock only at system or external-command boundaries. Reason: the test should still exercise real logic.
7. **Name the breaking change.** Before writing each test, state which production change would make it fail. A test for which no such change exists proves nothing.
8. **Independent expectations.** Expected values are computed without the code under test. The standard library is not tested. Asserting on text or goldens is fine when the text itself is the contract.
9. **Deadlines, not sleeps.** Waiting uses a ticker polled against `time.After`, ending in `t.Fatal` on timeout, never a fixed `time.Sleep`. `require.Eventually`/`assert.Eventually` only when testify is already a dependency; `teatest.WaitFor` for Bubbletea.
10. **Shape by situation.**

    | Situation | Test shape |
    |---|---|
    | Pure function | table-driven |
    | Function that can fail | one success case plus one failing case per error path |
    | Code that writes files | `t.TempDir()` |
    | TUI state transition | `Model.Update()` with a message |
    | Whole TUI flow | `teatest.NewTestModel()` |
    | Rendered output | golden file |
    | Real external command | integration test skipped with `-short` |

11. **Procedure.** Read the code and neighbouring tests and adopt their helpers and naming; list behaviors and error paths; write each test with its breaking change noted; run the focused test and, for new behavior, confirm it fails for the intended reason; implement or adjust until green; run the package tests; finish with a mutation check.
12. **Mutation check.** For each realistic mutation of the changed code (inverted condition, removed branch, off-by-one, deleted call) at least one test must fail; where none does, the tests are sharpened.
13. **Report.** Test files changed, scenarios covered, commands run with results, goldens updated, integration scope skipped.

### Reference file `references/examples.md`

Opened when a starting shape is needed; names and helpers are to be adapted to the package. It holds four Go examples and a command list:

- a table-driven test with fields `name`, `input`, `want`, `wantErr`, using `t.Fatalf` for the error mismatch and `t.Errorf` for the value mismatch;
- a Bubbletea transition test: build the model, send `tea.KeyMsg{Type: tea.KeyEnter}` to `Update`, type-assert the result and check a field;
- a `teatest` flow: `teatest.NewTestModel(t, model, teatest.WithInitialTermSize(80, 24))`, `Send`, `WaitFinished` with `teatest.WithFinalTimeout(2*time.Second)`, then `FinalModel`;
- a golden helper: an `update` flag (`flag.Bool("update", ...)`), path under `testdata`, write with mode `0o644` when the flag is set, then read and compare, with a failure message that tells the reader to rerun with `-update` and review the diff;
- commands: `go test ./...`; `go test -v -run TestName ./pkg`; `go test -cover ./...`; `go test ./internal/components -update` (then review and rerun without the flag); `go test -short ./...`.

## 3. Fixed elements

| Element | Value | Kind and location |
|---|---|---|
| `SKILL.md` | whole file, byte for byte | golden; `testdata/golden/skills-claude-go-testing.golden`, asserted at `internal/components/golden_test.go:144-145`. Regenerate with `go test ./internal/components -update` |
| Files | `internal/assets/skills/go-testing/SKILL.md`, `references/examples.md` | structural; `internal/assets/assets_test.go:406`; `internal/components/skills/inject_test.go:30-33,60`; `internal/cli/compatibility_skills_test.go:428,456-457,493-494,536` rely on exactly these two paths |
| `name` | `go-testing` | frontmatter test; `internal/model/types.go:65` |
| Description | free wording within the frontmatter rules (the golden must be regenerated with it) | `internal/assets/skills_frontmatter_test.go:27-89` |
| Positive routing prompts | "Add table-driven tests for this Go function and cover the error cases"; "How do I test a Bubbletea model Update with teatest and a golden file?" | routing; `internal/components/agentguidance/testdata/routing/go-testing.json` |
| Negative routing prompts | "The test is failing and I need to find the root cause of the regression" (owner `lsh-debugging`); "Split my pull request into smaller reviewable slices" (owner `chained-pr`) | routing; same file |
| Owner in other fixtures | top 3 for "Write unit tests for the parser" (chained-pr), "Write Go tests for my parser with golden files" (lsh-bench), "Add test coverage for this Go package with table-driven cases" (lsh-debugging), "Write teatest tests for the Bubbletea model" (tui-design) | routing |
| Skill name in evals | `go-testing` matched in Skill/Read/Agent calls | code; `evals/scenarios.go:152-165` |
| Preset position | second in the default preset | golden; `testdata/golden/skills-presets.json` |

Description tokens the routing prompts rely on: Go, tests, table-driven, coverage, Bubbletea, teatest, golden, files. "failing", "root cause" and "regression" should stay out of the description.

## 4. Relations

- Points to `lsh-debugging` for failure analysis.
- Used as the sample skill by many install and sync tests (`internal/cli/*`), which depend only on its paths.
- The eval scenario `go-test-skill` checks that a Go test request loads it or names it in a writer handoff.
- Overlaps with the test-first policy in the orchestrator's ODD rule (assert every observable effect, go through the public interface); the skill is the Go-specific layer.

## 5. Size today

| File | Lines | Words |
|---|---|---|
| `SKILL.md` | 59 | 464 |
| `references/examples.md` | 89 | 308 |

## 6. Observations for the rewriter

- Any change to `SKILL.md` requires regenerating the golden in the same change; this is expected and cheap, but easy to forget.
- The reference's golden command names this repository's package (`./internal/components`). The skill is installed globally, so present it as an example of "the repository's own update path".
- `t.TempDir()` appears both as a rule and as a table row; the table row can carry it alone, with the reason kept in the rule.
- Reasons are missing for: `Update()` over `teatest` (faster, deterministic, no terminal), deadline waits (fixed sleeps are slow and flaky), not testing the standard library.
- The mutation check is described as mental or manual; say explicitly whether the agent should actually apply each mutation and run the tests, or reason about it. The current text reads as "confirm", which implies running.
- The code examples are generic Go idioms; new examples should be written fresh with different identifiers while showing the same four shapes.
- Behavior evals: generated tests use `t.Run` with named cases; no `time.Sleep` in new test code; file-writing tests call `t.TempDir()`; the final report lists commands and results; a planted mutation in the code under test is caught by the new tests.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/assets/skills_frontmatter_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/assets/assets_contract_test.go`, `internal/assets/assets_test.go`, `internal/assets/bundled_skill_parity_test.go`, `internal/assets/defect_workflow_skill_text_test.go` and 11 more in `internal/assets/` |
| `internal/components/golden_test.go` | deleted; rewritten as `internal/components/installed_golden_test.go` (`tests-k5.md`) |
| `internal/components/skills/inject_test.go` | deleted; covered by `internal/components/skills/skills_contract_test.go` |
