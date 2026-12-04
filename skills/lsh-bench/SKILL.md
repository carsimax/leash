---
name: lsh-bench
description: "Trigger: bench, journey, journeys, driven mode, lsh-bench, journey corpus, j-numbers, bench axis. Author and verify lsh bench journeys; go test ./bench never proves driven mode."
license: Apache-2.0
metadata:
  author: "Gentleman-Programming"
  version: "1.0"
---

## Activation Contract

Use this skill when you touch `bench/` or a journey, when a product meaning that a journey might pin changes, or when a bench run fails.

## Hard Rules

- `go test ./bench` validates declarations only. Driven proof needs both binaries built and the harness run:
  - `cd bench && go build -o "$TMPDIR/lsh-bench" .`
  - `go build -trimpath -o "$TMPDIR/lsh" ./cmd/lsh`
  - `"$TMPDIR/lsh-bench" run --binary "$TMPDIR/lsh" --out "$TMPDIR/bench.json"`
  - add `--only <journey-id>` to run a single journey.
- Journey IDs are unique across `journeys_*.go`; the collision guard names both files. Pick a fresh ID, because a retired ID may still appear in history and reports.
- Every journey declares `Review:` as `reviewOptedIn` or `reviewUntouched`; `validateCorpus` fails otherwise.
  - With `reviewOptedIn`, the runner first enables review globally (not counted) and fails when the switch does not turn on.
  - Review defaults to ON, so `reviewUntouched` does not mean OFF. A journey that needs OFF disables review explicitly; a journey in default mode asserts ON/default with unset sources.
- Every `execute` transition has a runnable command; the dead-execute guard fails otherwise.
- `dead_end` prints `n/a` unless it was measured; report a measured value only.
- A `by_design` exemption needs a shape from the closed vocabulary and a verified quote of the product's own next-action text.
- When a ratified product meaning changes, grep the corpus for journeys that pin the old behavior.
- Prefer a new `journeys_*.go` when the shared files belong to open PRs, and bump the core journey-count pin in the same change.

## Execution Steps

1. Read the corpus and the CI invocation.
2. Write the journey with a comment that explains why the expectation holds.
3. Run `go test ./...` in `bench/`, then the driven harness, and put both results in the PR body.
4. List the journeys you checked for stale pins.

## Output Contract

Return the driven-mode summary line (completed / unsupported / failed) from a locally built binary.
