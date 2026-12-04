---
name: go-testing
description: "Trigger: write Go tests, go test coverage, Bubbletea teatest, golden files. Behavior-level Go tests: table-driven, temp dirs, deterministic goldens."
license: Apache-2.0
metadata:
  author: gentleman-programming
  version: "1.0"
---

## Activation Contract

Use this skill when you add or change Go tests: table-driven cases, Bubbletea models, golden files, integration tests or coverage. It does not cover finding why a test fails; use `lsh-debugging` for that.

## Hard Rules

- Write table-driven tests with `t.Run(tt.name, ...)` and assert behavior and resulting state, not internals.
- Use `t.TempDir()` for files; tests that touch the real home directory leak state between runs. Integration tests skip under `testing.Short()`.
- Test a Bubbletea model by calling `Model.Update()` with a `tea.Msg`; reach for `teatest` only for flows that need a running program.
- Keep goldens deterministic. Update them only through the repository's `-update` path, review the diff, then run again without the flag.
- Keep mocks small and at system or command boundaries, so tests still exercise real logic.
- Before each test, name the production change that would make it fail; a test with no such change proves nothing.
- Compute expected values independently of the code under test, and leave the standard library untested. Text and golden assertions are fine when the text is the contract.
- Wait with a deadline instead of a fixed `time.Sleep`: poll with a ticker and `time.After`, then call `t.Fatal`. Use `require.Eventually` or `assert.Eventually` only when testify is already a dependency, and `teatest.WaitFor` for Bubbletea.

## Decision Gates

| Situation | Test shape |
|---|---|
| Pure function | Table-driven |
| Function that can fail | One success case and one failure case per error path |
| Code that writes files | `t.TempDir()` |
| TUI state transition | `Model.Update()` with a `tea.Msg` |
| Full TUI flow | `teatest.NewTestModel()` |
| Rendered output | Golden file |
| Real external command | Integration test skipped under `-short` |

## Execution Steps

1. Read the code under test and the neighboring tests; follow their helpers and naming.
2. List the behaviors and error paths to cover.
3. Write each test and note the production change that would break it.
4. Run the focused test and confirm it fails for the intended reason where the behavior is new.
5. Implement or adjust until it passes.
6. Run the package tests.
7. Mutation check: for each realistic mutation of the changed code (flipped condition, dropped branch, off-by-one, removed call), confirm at least one test fails; sharpen the tests where none does.

## Output Contract

Report:

- test files changed;
- scenarios covered;
- commands run with their results;
- goldens updated;
- integration scope skipped.

## References

- `references/examples.md`: table-driven, Bubbletea `Update`, teatest and golden examples, plus the common commands.
