# lsh-bench

`lsh-bench` puts a number on how hard the `lsh review` lifecycle is to drive. It scripts the
flows an operator or an agent goes through, counts what each flow costs (commands, refusals,
recoveries, consent questions, text to read), and writes the counts as JSON. Run it against two
builds and `compare` shows whether a change made the lifecycle easier or harder, dimension by
dimension.

Three properties hold for every run:

- **No model is called.** Where a flow needs a reviewer result, the harness builds one from the
  binary's own status envelope (subject hash and changed paths), so the product admits it as it
  would a real reviewer's.
- **Nothing outside a temp directory is touched.** Each journey gets its own `HOME`, `XDG_*`
  directories, temp directory and throwaway git repository (plus a local bare remote where the
  flow pushes).
- **The product is a black box.** The binary under test is named with `--binary` and run as a
  subprocess, so the same harness can measure an old build and the current one.

## Quick start

`bench/` is a separate Go module (`github.com/gentleman-programming/gentle-ai/bench`). The root
module's `go build ./...`, `go vet ./...` and `go test ./...` do not include it, so the harness can
never break or slow the product's own build. Build and test it from inside the directory:

```bash
cd bench
go vet ./...
go test ./...
```

A driven run needs two binaries built from the same checkout, so it measures the code you are
changing and not an installed copy:

```bash
(cd bench && go build -o "$TMPDIR/lsh-bench" .)
go build -trimpath -o "$TMPDIR/lsh" ./cmd/lsh
"$TMPDIR/lsh-bench" run --binary "$TMPDIR/lsh" --out "$TMPDIR/bench.json"
```

The run prints a table to stdout, progress (`running <id> ...`) to stderr, and writes the JSON
file named by `--out`.

## Commands

| Command | Flags | What it does |
|---|---|---|
| `run` | `--binary` (required), `--out` (default `results.json`), `--only`, `--axis` | Driven mode: runs the journey corpus against the binary. |
| `record` | `--binary` (required), `--out` (default `session.jsonl`) | Observed mode, step 1: writes a recording shim and prints how to put it on `PATH`. |
| `analyze` | `--session` (required), `--out` (default `results-observed.json`) | Observed mode, step 2: computes the same dimensions from a recorded session. |
| `compare` | `--before`, `--after` (both required), `--out` (optional) | Prints a per-dimension table of two results files and can write it as `lsh-bench.comparison/v1` JSON. |

`lsh-bench help` prints the overview.

### Choosing journeys

- `--only a,b` runs only the named journey IDs. Blank entries are ignored, so `--only ","` runs
  the whole corpus. When selectors are given but none matches, the run writes a results file with
  `run_status: "failed"` and `failure_reason: "empty_selected_population"` and exits 1.
- `--axis name[,name]` adds opt-in axes to the core corpus; `--axis all` adds every registered
  axis. An unknown name exits 2 and lists the registered ones. See [Axes](#axes).

### Exit codes of `run`

| Code | When |
|---|---|
| 0 | Every journey completed or reported `unsupported`. |
| 1 | At least one journey `failed`, the `--only` selection was empty, or the results file could not be written. The results file is written before the exit, so the evidence survives. |
| 2 | `--binary` is missing or not executable, an axis name is unknown, or the corpus or an axis fails its declaration checks. Nothing is run. |

`unsupported` does not fail a run: measuring an older build that lacks a surface is an intended
use, and those journeys are reported separately rather than as passes or failures.

## Two modes

**Driven** (`run`) answers "what does this build cost to drive through a fixed set of flows?" It is
repeatable and comparable between builds.

**Observed** (`record`, then `analyze`) answers "what did one real agent session actually cost?"
`record --binary <lsh> --out session.jsonl` creates `session.jsonl.shim/lsh`, a shell script that
calls back into `lsh-bench` and delegates to the real binary with argv, stdin, stdout, stderr and
the exit code unchanged. Each invocation is appended to the session log. Put the printed directory
first on `PATH`, run the agent, then `analyze --session session.jsonl`.

One rule keeps the shim from changing what it measures: a stream that is a character device (a
terminal, or `/dev/null`) is passed straight through instead of being copied. `lsh` decides whether
it can ask a question by checking whether its streams are terminals, and a pipe in their place
would flip that decision. Such invocations are logged with `stdout_captured` or `stderr_captured`
set to false, and the dimensions that depend on the lost bytes are reported as `null`.

Both modes use the same classifier. `compare` refuses (exit 2) to compare a driven file with an
observed one, because they measure different populations.

## What is counted

| # | Dimension | Counts |
|---|---|---|
| 1 | `human_prompts` | Times the flow would have stopped to ask a human. Runs have no terminal, so this counts the consent notices `lsh` prints on stderr instead of asking. |
| 2 | `manual_tokens` | Invocations carrying a non-empty `--maintainer-authorization` value (either `--flag value` or `--flag=value`). |
| 3 | `commands_to_completion` | Counted product invocations. Capability probes and setup commands are not counted. |
| 4 | `blocks` | Invocations that stopped the flow, split into five classes (below). |
| 5 | `recovery_round_trips` | Commands spent after a block until the first invocation that is not a block. |
| 6 | `model_runs` | Reviewer runs the flow needed, including reruns: steps marked as a model run, plus every `review capture-result` that is not `--preflight`. |
| 7 | `human_surface_bytes` | Total stderr bytes, the text a human would have to read. |

`git_subprocesses` is reported next to them for information only. It counts the lines `GIT_TRACE`
writes for git processes the product starts, so it is a lower bound: git work done in-process would
not show up.

Each dimension carries a `derivation`: `measured`, `proxy` or `unobservable`. A value that could not
be observed is `null`, never `0`.

## The classifier

`classify.go` decides, from the bytes alone, whether an invocation blocked and what kind of block it
was. The same bytes always give the same answer, so two runs or two readers cannot disagree about a
class.

**Block.** An invocation is a block when it exits non-zero, or when its JSON stdout carries
`allowed: false`, a denying `result` (`invalidated`, `scope-changed`, `deny`, `denied`, `stop`,
`blocked`, `corrupted`) or `action: "stop"`. Two exceptions: output that says the build lacks the
surface (`unsupported`, below) is never a block, and an envelope with
`delivery: "disabled/unmanaged"` is not a block, because there delivery follows ordinary repository
policy and nothing is stopped.

**Class.** The first rule that matches wins:

1. `self_recovered`: the flow went on without an extra command.
2. `in_band`: stdout or stderr names a runnable `lsh ...` command, or the JSON envelope names a
   next step through `next_action`, `recovery_operation`, `capture_operation`, or an `execute`
   transition whose `operation` is live and whose `command` is runnable. A command with a
   `<placeholder>` in it is not runnable; the user would still have to fill it in. Values `stop`,
   `none`, `n/a` and empty name no step.
3. `by_design`: the step declares the refusal intended and the quoted next-action text is present
   in the output.
4. `dead_end`: the step declares that no continuation exists.
5. `out_of_band`: everything else. The user was stopped and told nothing runnable.

### Declared classes

`by_design` and `dead_end` cannot be detected from outside the binary, so a journey step declares
them (`Step.ByDesign`, `Step.DeadEnd`). A detected continuation always wins over either declaration,
and a step that declares both is rejected before the run starts.

A `by_design` declaration needs two things:

- **A shape** from a closed vocabulary: `operator-knowledge` (only the operator knows the missing
  value), `world-action` (the way forward is an action such as editing code, not a command), or
  `human-authority` (the block is a human decision on purpose). Any other shape is a corpus error.
- **A quote** of the product's own next-action text. The classifier checks that the quote appears in
  the emitted bytes; if it does not, the declaration does not apply and the block stays
  `out_of_band`.

A `by_design` block is still a block and still counted in the total. The report lists every
declaration with its shape and quote, including declarations that no longer match the output, so
a changed product message shows up instead of silently losing the exemption. The live corpus has
one declaration: `j17-bare-repository`, `operator-knowledge`, quoting "run the same command again
from a checkout". When no journey in a run declares a dead end, the `dead_end` row prints `n/a`
rather than an unexercised `0`.

### Dead execute transitions

If an envelope offers an `execute` transition with a live operation but no runnable command, the
journey is marked `failed`, even when the invocation itself did not block. A printed next step that
cannot run is a defect, not a measurement.

## Unsupported surfaces

Before a step runs, the harness checks that the binary has what the step needs. A step's
`Capability` names either a verb and flags, checked against `<verb> --help` output, or a complete
probe argv that must not be rejected as unknown. Probe answers are cached per journey and never
counted. Output is also checked at runtime for messages such as `flag provided but not defined`,
`unknown ... command "..."` or `unexpected ... argument "..."`; the message is matched rather than the
exit code, because a missing flag and an ordinary failure can share an exit code.

When a step that runs something lacks its surface, the journey stops with status `unsupported`. Unsupported journeys are left out of
totals and shown as `unsup` in tables, never as a number.

## The corpus

A journey (`Journey` in `runner.go`) is an ID, a title, a source, a review precondition and a list
of steps. A step can build fixture state, run one product invocation (`Args`, optional `Stdin`),
run a scripted sequence (`Composite`), check the result (`After`), or stop the journey on a block
(`AbortOnBlock`).

`Journeys()` in `journeys.go` assembles the core corpus from the constructor of every
`journeys_*.go` file in a fixed order, drops the retired IDs listed in
`retiredAtomicJourneyReplacements` (`journeys_atomic_review.go`), and stamps each journey's review
precondition from the table in `review_declarations.go`. The `Review` field written inline on a core
journey is overwritten by that table.

The live core corpus has 27 journeys. Their IDs, sorted, are in `testdata/journeys.manifest`.

### Review precondition

Review is on by default in a fresh `HOME`, but a journey must not depend on that default. Every
journey declares one of:

- `reviewOptedIn`: before the first step the runner runs
  `lsh review mode enable --scope global --json` from a separate scratch repository, uncounted, and
  fails the journey unless the reported effective state is `on`.
- `reviewUntouched`: no mode command is run. For journeys whose subject is the switch itself, or
  that have nothing to do with review. A journey that needs review off turns it off in its own steps.

`validateCorpus` rejects the whole run when a journey has no precondition, when a `by_design` shape
is outside the vocabulary, or when `by_design` or `dead_end` is declared on a step that issues no
invocation of its own.

### Adding a journey

1. Pick an ID that no `journeys_*.go` file uses, and a numeric prefix (`j126`) that is also unused.
   Do not reuse a retired ID.
2. Write it in a `journeys_*.go` file. A new file must be added to the source list in `Journeys()`
   and to `t1JourneySources` in `corpus_integrity_test.go`, which checks IDs and prefixes for
   collisions and names both files when two clash.
3. Add the ID to `coreJourneyReviewModes` in `review_declarations.go`.
4. Update the pinned live corpus, `contractB3LiveCorpus` in `bench_b3_contract_test.go`.
5. Regenerate the manifest from inside `bench/`:

   ```bash
   go test . -run TestRegisteredJourneysMatchTheManifest -update-journey-manifest
   ```

   Without the flag, `TestRegisteredJourneysMatchTheManifest` fails when the manifest and the
   registered corpus differ or the manifest is not sorted.
6. Run the driven proof in [Quick start](#quick-start) with `--only <id>`.

## Axes

An axis is an opt-in group of journeys that runs only when `--axis` names it. It exists so that a
core run and a core-plus-extras run can never be mistaken for each other. An axis file calls
`RegisterAxis` from `init()` with a name, a title, a `BlackBox` flag, a non-empty list of
`Properties` saying how it differs from the core, a review precondition applied to all its journeys,
and the journeys themselves. `validateAxes` rejects an axis missing any of these, and any journey ID
already used by the core or by another axis.

| Axis | File | Journeys | Measures |
|---|---|---|---|
| `compatibility` | `axis_compatibility.go`, `axis_compatibility_runtime_identity.go` | `cw01`, `cw03`, `cw04` | Direct, non-negotiated review surfaces a script or old integration can still call. |
| `transition` | `journeys_transition.go` | `tr09` | Turning review off while a review lineage is open. |

Both are black-box. A run records the selected axes in `results.json` under `axes[]` (name, title,
`black_box`, properties, journey IDs), stamps each axis journey with `axis`, adds an `axis` column to
the table and prints each axis's properties in the text report.

## Results

`run` and `analyze` write `lsh-bench.results/v1` JSON:

- `mode` (`driven` or `observed`), `binary` and `binary_version` (stdout of `--version`).
- `journeys[]`: per journey the status (`completed`, `unsupported`, `failed`), the failure reason or
  unsupported steps, the metrics, and every counted command with its argv, exit code, byte counts,
  block class and first message line.
- `totals`, summed over completed journeys only, with `journeys_counted`, `journeys_unsupported` and
  `journeys_failed`.
- `core_journeys` and `axes[]` for driven runs, and `notes` explaining how to read the numbers.

`compare` sums both files over the comparable subset only: the journeys that completed in both. The
rest are listed in `excluded_journeys`. The per-journey table still shows every journey as
`before -> after`, with `unsup` or `absent` where a side has no number. Proxy derivations carry
through to the comparison, and no composite score is produced.

`bench/results.json` is a checked-in driven run of the core corpus. `TestContractB1ResultsJSONLayout`
requires it to round-trip byte for byte through the `Results` type, so it must be regenerated with
the harness, not edited by hand. Regenerate it with the commands in [Quick start](#quick-start) and
`--out results.json` from inside `bench/`. It drives a real `lsh` binary but needs no network and no
API key. The output is not byte-identical between runs: the binary path and version are recorded,
and the random temp-directory names that some refusal messages quote change stderr byte counts.

## Limits

- **No timing.** Review duration depends on the model provider, so wall-clock time would not be
  comparable even between two runs of one build. Session timestamps only order records.
- **No tokens.** Real model use is provider-dependent and costly; driven runs synthesize reviewer
  results instead.
- **No composite score.** One weighted number could improve while out-of-band blocks and dead ends
  grow, so every dimension is reported on its own.
- **`model_runs` in observed mode is a proxy.** The agent's model calls never pass through the shim,
  so it counts `review capture-result` invocations instead and labels the value `proxy`.
- **`human_prompts` counts notices, not questions.** Nothing runs on a terminal except the TTY
  journey (`j120`, which drives the welcome TUI under a pseudo-terminal), so the counted event is
  the notice printed where `lsh` would have asked.
- **Declared classes are claims.** `by_design` and `dead_end` come from the corpus author. The quote
  check catches a message that disappeared, not one that stopped being helpful, so read the quotes
  in the report rather than only the count. Observed mode has no corpus, so it never reports
  `by_design`.
- **Bytes vary between runs.** Journeys run under `os.MkdirTemp`, whose random suffix changes length,
  and refusals that quote a repository path change `human_surface_bytes` by a few bytes. Block
  classes, counts and statuses are stable.

## Tests

Unit tests check declarations and harness behavior; they never show that a journey passes against a
real binary.

| File | Covers |
|---|---|
| `bench_b1_contract_test.go` to `bench_b8_contract_test.go` | The behavior contract of each source unit: classifier and metrics (B1), commands, sandbox, runner and report (B2), corpus assembly, axes and shared helpers (B3), and the journey files (B4 to B8). |
| `classifier_recorded_bytes_test.go` | Classification of real recorded output in `testdata/observations.json`. |
| `classifier_rule_gaps_test.go` | Classifier ordering and phrasing cases. |
| `metrics_accounting_test.go` | Dimension counting and aggregation. |
| `corpus_integrity_test.go` | Journey ID and prefix collisions across files; retired surfaces stay out. |
| `corpus_manifest_test.go` | `testdata/journeys.manifest` matches the corpus; `-update-journey-manifest` rewrites it. |
| `run_selection_test.go` | Blank `--only` selectors; the executable check. |
| `tty_exchange_test.go` | Pseudo-terminal exchange, timeouts and cleanup. |
| `capability_probe_cache_test.go` | Help-text and argv probes use separate cache entries. |
| `driven_authority_journeys_test.go` | Runs `j59` and `j111` against a real binary; skipped unless `LSH_BENCH_BINARY` names one. |

Other test data: `testdata/issue2879/` and `testdata/issue2995/` hold review-store records that the
journeys for those issues replay.

## Layout

| File | Role |
|---|---|
| `main.go` | Command dispatch: `run`, `record`, `analyze`, `compare`, and the hidden `__shim`. |
| `classify.go` | `Observation`, `IsBlock`, `IsUnsupported`, `Classify`, the by-design vocabulary. |
| `metrics.go` | Dimensions, block counts, the per-journey accumulator, aggregation, the results types. |
| `runner.go` | Sandbox, environment, pseudo-terminal runs, capability probes, corpus validation, `runJourney`. |
| `report.go` | Text report, tables and the comparison. |
| `record.go`, `analyze.go`, `lock_unix.go` | Recording shim, session log (with a file lock) and observed-mode analysis. |
| `axis.go` | Axis registry, `--axis` selection, validation and provenance. |
| `axis_compatibility*.go`, `journeys_transition.go` | The two registered axes. |
| `journeys.go` | Shared capabilities, step helpers, fixtures and `Journeys()`. |
| `journeys_*.go` | The rest of the corpus, one file per theme or issue. |
| `journeys_review_helpers.go` | Shared review-lifecycle helpers used across journey files. |
| `review_declarations.go` | The review precondition of every core journey ID. |
| `store_record.go` | Reads and rewrites persisted review-store records byte for byte, re-deriving their revision hash. |
