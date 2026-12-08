# lsh-bench

## 1. Role

A contributor skill for the journey benchmark harness in `bench/`: how to write a journey, how to prove it actually runs ("driven mode"), and which corpus guards will reject a malformed one. Loaded by an agent working in this repository when it touches `bench/` or a journey, when a product behavior that a journey may pin changes, or when a bench run fails. Not in the default preset; also shipped at the repo root.

Should trigger:

- "Author a new bench journey and verify it in driven mode"
- "Which j-number does this journey corpus entry use on the bench axis?"
- "The bench run failed on one journey, what do I check?"
- "I changed what `lsh review` prints by default; which journeys pin the old text?"

Near-misses:

- "Write Go tests for my parser with golden files" (go-testing)
- "Find the root cause of this flaky failure" (lsh-debugging)
- "Benchmark this function with `go test -bench`" (Go micro-benchmarks, unrelated to the journey harness)

## 2. Required behaviors

1. **Know what the unit tests prove.** `go test ./bench` validates journey declarations only. It never proves that a journey runs. Driven proof requires building both binaries and running the harness:
   - `cd bench && go build -o "$TMPDIR/lsh-bench" .`
   - `go build -trimpath -o "$TMPDIR/lsh" ./cmd/lsh`
   - `"$TMPDIR/lsh-bench" run --binary "$TMPDIR/lsh" --out "$TMPDIR/bench.json"`
   - `--only <journey-id>` limits the run to one journey.
2. **Unique journey IDs.** IDs are unique across all `journeys_*.go` files; a collision guard reports both files. A new journey takes a fresh ID. Reason: a retired ID can still appear in history and in reports.
3. **Declare the review mode.** Every journey sets `Review:` to `reviewOptedIn` or `reviewUntouched`; corpus validation (`validateCorpus`) fails otherwise.
   - With `reviewOptedIn`, the runner first turns review on globally (a step that is not counted) and fails if the switch does not turn on.
   - Review is ON by default, so `reviewUntouched` does not mean OFF. A journey that needs review off disables it explicitly; a journey in default mode asserts the ON/default state with unset sources.
4. **Runnable execute transitions.** Every `execute` transition has a command that can run; a dead-execute guard fails otherwise.
5. **Honest `dead_end`.** The `dead_end` value prints `n/a` unless it was measured; only measured values are reported.
6. **`by_design` exemptions.** They need a shape from the closed vocabulary and a verified quotation of the product's own next-action text.
7. **Stale pins.** When a ratified product meaning changes, search the corpus for journeys that pin the old behavior.
8. **File placement.** Prefer a new `journeys_*.go` file when the shared files are being changed by open PRs, and update the core journey-count pin in the same change.
9. **Procedure.** Read the corpus and the CI invocation; write the journey with a comment explaining why its expectation holds; run `go test ./...` inside `bench/` and then the driven harness, and put both results in the PR body; list the journeys checked for stale pins.
10. **Return.** The driven-mode summary line (completed / unsupported / failed) produced by a locally built binary.

No reference files.

## 3. Fixed elements

| Element | Value | Kind and location |
|---|---|---|
| Files | `internal/assets/skills/lsh-bench/SKILL.md` and root `skills/lsh-bench/SKILL.md` | parity, byte-identical; `internal/assets/bundled_skills_test.go:10-27` |
| `name` | `lsh-bench` | frontmatter test; `internal/model/types.go:74`; `internal/catalog/skills_test.go:49` |
| Description | quoted one line, contains `Trigger:`, at most **194** characters (this skill's own budget; the current one is 177) | `internal/assets/skills_frontmatter_test.go:67-79` |
| Registry discoverability | after install, `skillregistry.List` returns it by name and path | code; `internal/components/skills/inject_test.go:264-288` |
| Positive routing prompts | "Author a new bench journey and verify it in driven mode"; "Which j-number does this journey corpus entry use on the bench axis?" | routing; `internal/components/agentguidance/testdata/routing/lsh-bench.json` |
| Negative routing prompts | "Write Go tests for my parser with golden files" (owner `go-testing`); "Find the root cause of this flaky failure" (owner `lsh-debugging`) | routing; same file |
| Harness facts | flag `--only` (comma-separated journey IDs), `--binary`, `--out`; identifiers `reviewOptedIn`, `reviewUntouched`, `validateCorpus`, `by_design`, `dead_end` | code; `bench/main.go:68-70`, `bench/axis.go:129-147`, `bench/classify.go:26-52` |
| Journey manifest | regenerated with the `-update-journey-manifest` flag in `bench` | code; repo `CLAUDE.md`, `bench/testdata/journeys.manifest` |

No substring test targets the body. The section headings today are Activation Contract, Hard Rules, Execution Steps, Output Contract; none is pinned.

Description tokens the routing prompts rely on: bench, journey, journeys, driven, mode, corpus, j-numbers, axis, author, verify. Note that the current description contains `go test ./bench`; the tokens "go" and "test" pull toward `go-testing` prompts, and the first negative prompt ("Write Go tests ... golden files") must not rank this skill first.

## 4. Relations

- `lsh-review-defect-workflow` requires bench journeys as proof for operator flows.
- Listed in the repo `CLAUDE.md` skill table; classed as a contributor skill in `internal/components/skills/presets.go:11-14`.
- Describes the program in `bench/` (`bench/README.md` is the long-form documentation).

## 5. Size today

`SKILL.md`: 40 lines, 365 words (embedded and root identical).

## 6. Observations for the rewriter

- The frontmatter test comment says this file is copied byte for byte from a canonical external location, which is why it has a longer description budget. In this fork the root copy is the only other location; the 194 budget remains available but 160 is reachable.
- The skill has no decision table and no references section, unlike the style guide's six-part layout; nothing pins that. A small symptom table would serve bench failures (collision guard, missing review declaration, dead execute, switch did not turn on).
- Terms used without a definition: journey, driven mode, axis, j-number, corpus, ratified product meaning, closed vocabulary of shapes, core journey-count pin. The reader is a contributor who may know them, but one clause each for "driven mode" (the harness executes a real built binary) and "pin" would remove guesswork. Check `bench/README.md` for definitions before writing; do not invent them.
- The review-default point (ON by default; untouched is not OFF) is the easiest to get wrong and has its reason embedded; keep it prominent.
- Missing reasons: why both binaries are built locally (the harness must exercise the code under change, not an installed copy), why the expectation comment is required (a later reader must judge whether a failing journey or the product is wrong).
- The output contract is one line; consider adding the list of journeys checked for stale pins, which the procedure already asks for.
- Behavior evals: after adding a journey the agent runs the three build-and-run commands and does not claim driven proof from `go test ./bench` alone; the new journey has a `Review:` field and a fresh ID; the final message includes the completed/unsupported/failed summary line.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/assets/bundled_skills_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/assets/assets_contract_test.go`, `internal/assets/assets_test.go`, `internal/assets/bundled_skill_parity_test.go`, `internal/assets/defect_workflow_skill_text_test.go` and 11 more in `internal/assets/` |
| `internal/assets/skills_frontmatter_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/assets/assets_contract_test.go`, `internal/assets/assets_test.go`, `internal/assets/bundled_skill_parity_test.go`, `internal/assets/defect_workflow_skill_text_test.go` and 11 more in `internal/assets/` |
| `internal/catalog/skills_test.go` | deleted; covered by `internal/catalog/catalog_contract_test.go` |
| `internal/components/skills/inject_test.go` | deleted; covered by `internal/components/skills/skills_contract_test.go` |
