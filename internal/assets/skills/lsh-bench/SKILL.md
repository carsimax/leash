---
name: lsh-bench
description: "Author bench journeys and verify them in driven mode; journey corpus guards, j-numbers, bench axis. Trigger: touching bench/, a failed bench run, or behavior a journey pins."
license: MIT
metadata:
  author: Maximiliano Carsi
  version: "1.0"
---

# Bench journeys

Write or change a journey in the `bench/` harness and prove that it runs against the code under change. `bench/README.md` is the long-form documentation; this skill holds what is easy to get wrong.

Terms: a journey is one scripted operator flow in the corpus (the `journeys_*.go` files). Driven mode means the harness executes a real built `lsh` binary through the corpus. A journey pins a behavior when its expectation quotes or depends on what the product prints or does.

## Proof

The unit tests in `bench/` validate journey declarations only. They never show that a journey runs. Driven proof needs both binaries built locally, so the harness exercises the code under change and not an installed copy:

```bash
(cd bench && go build -o "$TMPDIR/lsh-bench" .)
go build -trimpath -o "$TMPDIR/lsh" ./cmd/lsh
"$TMPDIR/lsh-bench" run --binary "$TMPDIR/lsh" --out "$TMPDIR/bench.json"
```

Add `--only <journey-id>` (comma-separated IDs) to run a subset. `bench/` is its own Go module, so run its unit tests from inside it: `cd bench && go test ./...`.

## Rules

- Review is on by default, so `reviewUntouched` does not mean off. Every journey sets `Review:` to `reviewOptedIn` or `reviewUntouched`; `validateCorpus` fails otherwise.
  - With `reviewOptedIn` the runner first turns review on globally, in a step that is not counted, and fails if the switch does not turn on.
  - A journey that needs review off disables it explicitly in its own steps.
  - A journey in default mode asserts the on/default state with the sources unset.
- Give a new journey a fresh ID, unique across all `journeys_*.go` files. Do not reuse a retired ID, because it still appears in history and old reports. The collision guard names both files.
- Every `execute` transition carries a command that can run; the dead-execute guard fails otherwise.
- Report `dead_end` only when it was measured. An unmeasured value prints `n/a`.
- A `by_design` exemption needs a shape from the closed vocabulary in `bench/README.md` and a quotation of the product's own next-action text that is verified present in the output.
- When a ratified product meaning changes (what a command prints or does by default), search the corpus for journeys that pin the old behavior and update them in the same change.
- Prefer a new `journeys_*.go` file when open PRs are changing the shared ones, and update the core corpus pin (`contractB3LiveCorpus` in `bench_b3_contract_test.go`) in the same change. Record the journey in the manifest from inside `bench/`: `go test . -run TestRegisteredJourneysMatchTheManifest -update-journey-manifest`.

## Steps

1. Read the corpus files near your journey and the CI invocation of the harness.
2. Write the journey with a comment saying why its expectation holds, so a later reader can judge whether a failing journey or the product is wrong.
3. Run the unit tests inside `bench/`, then the three commands under Proof.
4. Put both results in the PR body, with the journeys you checked for stale pins.

## When a run fails

| Signal | Check |
|---|---|
| Collision guard names two files | Two journeys share an ID; give the new one a fresh ID. |
| `validateCorpus` fails on a journey | Its `Review:` declaration is missing, or a `by_design` shape is not in the vocabulary. |
| Dead-execute guard fails | An `execute` transition has no runnable command. |
| The review switch did not turn on | The `reviewOptedIn` setup step failed in the binary under test; run that journey alone with `--only`. |
| One journey fails after a product change | Decide from its expectation comment whether the journey pins a meaning that changed or the product regressed. |

## Return

- The driven-mode summary line (completed / unsupported / failed) from the locally built binaries.
- The journeys checked for stale pins.
