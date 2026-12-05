---
name: go-testing
description: "Trigger: write Go unit tests, table-driven tests, Bubbletea teatest, golden files, test coverage. Writes or changes Go tests that check behavior."
license: MIT
metadata:
  author: Maximiliano Carsi
  version: "1.0"
---

# Go Testing

Produces Go tests that check behavior and break when that behavior breaks.

## Activation Contract

Applies to writing or changing Go tests: table-driven tests, Bubbletea models, golden files, integration tests and coverage work. Working out why an existing test does not pass belongs to `lsh-debugging`.

## Hard Rules

- Before writing a test, name the production change that would turn it red. A test with no such change proves nothing; leave it out.
- Compute expected values without calling the code under test, because an expectation derived from the code passes whatever the code does. Asserting on text or a golden file is fine when the text is the contract.
- Assert on behavior and resulting state, not internal details, so a behavior-preserving refactor stays green. Leave the standard library untested: it has its own tests.
- Write files only under `t.TempDir()`, because a test that touches the real home directory leaks state into the next run.
- Wait with a deadline, not a fixed `time.Sleep`, which is slow when the code is fast and flaky when it is slow: poll on a ticker against `time.After` and end in `t.Fatal` on timeout. Use `require.Eventually` or `assert.Eventually` only when testify is already a dependency, and `teatest.WaitFor` for Bubbletea.
- Mock only at system or external-command boundaries and keep each mock small, so the test still runs the real logic.
- Change golden files only through the repository's `-update` flag, review the diff, then run the test again without the flag, so a golden never records output nobody read.

## Decision Gates

| Situation | Test shape |
|---|---|
| Pure function | table-driven, the default shape: a slice of structs run through `t.Run(tt.name, ...)` |
| Function that can return an error | one success case plus one case per error path |
| Code that writes files | `t.TempDir()` |
| TUI state transition | call `Model.Update()` with a `tea.Msg` and inspect the returned model: fast, deterministic, no terminal needed |
| Whole TUI flow that needs a running program | `teatest.NewTestModel()` |
| Rendered output | golden file |
| Real external command | integration test that skips under `testing.Short()`, so `go test -short` stays fast |

## Execution Steps

1. Read the code and the neighbouring tests; adopt their helpers and naming.
2. List the behaviors and error paths to cover.
3. Write each test, noting the breaking change it guards against.
4. Run the focused test. For new behavior, confirm it is red for the intended reason before the behavior exists.
5. Implement or adjust until the focused test passes, then run the package tests.
6. Mutation check. For each realistic mutation of the changed code (inverted condition, removed branch, off-by-one, deleted call): apply it, run the focused tests, restore the code. At least one test must go red per mutation; where none does, sharpen the tests and retry that mutation. End with the production code restored and the package tests passing.

## Output Contract

Report the test files changed, the scenarios covered, each command run with its result, the mutations tried and which test caught each, the golden files updated, and any integration scope skipped.

## References

- `references/examples.md`: read when a starting shape is needed for a table-driven test, a Bubbletea transition, a `teatest` flow or a golden helper; adapt names and helpers to the package.
