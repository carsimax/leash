# Module `bench`, unit B1: behavior specification

Module: `github.com/gentleman-programming/gentle-ai/bench` (its own `go.mod`
inside `bench/`), `package main`.

Files of this unit (no build constraints): `classify.go`, `metrics.go`,
`analyze.go`, `record.go`, `lock_unix.go`. The rest of the package (units B2
to B8, see `docs/specs/go/bench-partition.md`) is not part of the unit and must
keep compiling against it; section 5 lists what it and the tests rely on.
`normalize.go` no longer exists (removed in step B0) and is not part of B1.

## 1. Purpose

The unit is the measuring instrument of `lsh-bench`. Both modes (driven `run`
and observed `record` + `analyze`) push every `lsh` invocation through it.

| Surface | Entry points | What it does |
|---|---|---|
| observation | `Observation` | the process-boundary view of one invocation plus the two author declarations |
| by-design vocabulary | `ByDesign*` constants, `byDesignShapes`, `ByDesignDeclaration` | the closed set of three shapes and the declaration checked against emitted bytes |
| classifier | `IsBlock`, `IsUnsupported`, `Classify`, `HasRunnableCommand`, `HasEnvelopeContinuation`, `DeadExecuteTransitions` | mechanical, byte-driven verdicts |
| declaration accounting | `byDesignOutcome`, `deadEndOutcome`, `ByDesignOutcome`, `DeadEndOutcome` | records what became of each declaration, applied or not |
| argv and stderr probes | `hasManualAuthorization`, `isCaptureResult`, `countConsentNotices` | inputs to three dimensions |
| metrics | `accumulator`, `newAccumulator`, `observe`, `metrics`, `aggregate`, `sortJourneys`, `Dimension` helpers | per-journey and total friction numbers |
| results schema | `Results`, `JourneyResult`, `MetricSet`, `Dimension`, `BlockCounts`, `CommandRecord` | the `lsh-bench.results/v1` JSON |
| block message | `blockMessage`, `firstLine` | the one-line reason stored with a block |
| observed mode | `SessionRecord`, `setupRecording`, `runShim`, `readSession`, `analyzeSession`, `envelopeName`, `countTrace`, `appendSessionRecord`, `lockFile` | the recording shim, the session log and its analysis |

Dependencies: standard library only (`encoding/json`, `errors`, `fmt`,
`regexp`, `strings`, `sort`, `bytes`, `io`, `os`, `os/exec`, `path/filepath`,
`time`, `syscall`). From the rest of the package the unit uses only
`AxisRecord` (B3, as a field type of `Results`) and `envelopeString` (B2, in
`blockMessage`).

### 1.1 Constants

| Name | Value |
|---|---|
| `BlockSelfRecovered` | `self_recovered` |
| `BlockInBand` | `in_band` |
| `BlockOutOfBand` | `out_of_band` |
| `BlockByDesign` | `by_design` |
| `BlockDeadEnd` | `dead_end` |
| `NotABlock` | empty string |
| `ByDesignOperatorKnowledge` | `operator-knowledge` |
| `ByDesignWorldAction` | `world-action` |
| `ByDesignHumanAuthority` | `human-authority` |
| `DerivedMeasured` / `DerivedProxy` / `DerivedUnobservable` | `measured` / `proxy` / `unobservable` |
| `StatusCompleted` / `StatusUnsupported` / `StatusFailed` | `completed` / `unsupported` / `failed` |
| `ModeDriven` / `ModeObserved` | `driven` / `observed` |
| `ResultsSchema` | `lsh-bench.results/v1` |
| `productName` | `lsh` |
| `deliveryDisabledUnmanaged` | `disabled/unmanaged` |

All are untyped string constants.

`byDesignShapes` is an ordered slice of anonymous structs with string fields
`Name` and `Meaning` (B2's `report.go` reads both):

| Name | Meaning |
|---|---|
| `operator-knowledge` | `the product cannot know a value only the operator has` |
| `world-action` | `the exit is an action in the world, not a command` |
| `human-authority` | `the block is a human decision by design` |

**Root-module contract on the source shape.** `internal/cli/refusal_resolution_ratchet_test.go`
(`TestRefusalRatchetVocabularyMatchesBenchClassifier`) reads
`bench/classify.go` with `go/parser`, walks every `const` declaration, and
for each spec that has exactly one name starting with `ByDesign` and exactly
one value that is a string `BasicLit`, unquotes the literal into a set. That
set must equal `{operator-knowledge, world-action, human-authority}` and must
not be empty. Therefore:

- the file is named `classify.go` and stays at `bench/classify.go`;
- each of the three constants is declared on its own spec line
  (`ByDesignX = "value"`), not grouped as `A, B = "x", "y"`, and its value is
  a string literal, not a reference or an expression;
- no other single-name `const` in that file whose name starts with
  `ByDesign` and whose value is a string literal may exist (it would join the
  set and fork the vocabulary). A type on the spec is allowed; the test looks
  only at the value.

The ratchet keeps its own copy of the three values; changing one side alone
fails the root suite.

## 2. Formats

### 2.1 Results document (`lsh-bench.results/v1`)

`run` and `analyze` (B2's `main.go`) write a `Results` with
`json.MarshalIndent(value, "", "  ")` plus one trailing `\n`, using the
standard encoder's default HTML escaping (`<`, `>`, `&` become `<`,
`>`, `&`). Struct field order is JSON key order. `?` marks
`omitempty`.

`Results`:

```text
schema, mode, binary, binary_version, requested_selectors?, resolved_ids?,
run_status?, failure_reason?, journeys, totals, journeys_counted,
journeys_unsupported, journeys_failed, core_journeys?, axes?, notes?
```

Types: `Schema, Mode, Binary, BinaryVersion string`, `RequestedSelectors
[]string`, `ResolvedIDs *[]string` (a nil pointer is omitted, a pointer to an
empty slice prints `[]`), `RunStatus, FailureReason string`, `Journeys
[]JourneyResult` (nil prints `null`), `Totals MetricSet`, `JourneysCounted,
JourneysUnsupported, JourneysFailed int`, `CoreJourneys int` (0 omitted),
`Axes []AxisRecord`, `Notes []string`. `AxisRecord` belongs to B3; its keys
are `name, title, black_box, properties, journey_ids`, none omitempty.

`JourneyResult`:

```text
id, title, axis?, source?, status, unsupported_steps?, failure_reason?,
metrics, commands
```

`Commands []CommandRecord` has no omitempty (nil prints `null`).

`MetricSet` (none omitempty):

```text
human_prompts, manual_tokens, commands_to_completion, blocks,
blocks_derivation, recovery_round_trips, model_runs, human_surface_bytes,
git_subprocesses
```

All are `Dimension` except `blocks` (`BlockCounts`) and `blocks_derivation`
(string).

`Dimension`: `value` (`*int`, nil prints `null`, never omitted),
`derivation` (string), `note?`.

`BlockCounts` (ints, none omitted): `self_recovered, in_band, out_of_band,
by_design, dead_end`. `Total()` is the sum of the five.

`CommandRecord`:

```text
sequence, step?, args, exit_code, stderr_bytes, stdout_bytes, block?,
by_design?, dead_end?, unsupported?, model_run?, manual_token?, prompts?,
git_calls?, message?
```

Types: `Sequence int`, `Step string`, `Args []string` (no omitempty, nil
prints `null`), `ExitCode, StderrBytes, StdoutBytes int`, `Block string`,
`ByDesign *ByDesignOutcome`, `DeadEnd *DeadEndOutcome`, `Unsupported,
ModelRun, ManualToken bool`, `Prompts int`, `GitCalls *int` (a pointer to 0
prints `0`; nil is omitted), `Message string`.

`ByDesignOutcome`: `shape, next_action, applied, reason?`.
`DeadEndOutcome`: `applied, reason?`.

So the zero `Results` encodes (indented) as the four empty strings, then
`"journeys": null`, then a `totals` object whose seven dimensions each read
`{"value": null, "derivation": ""}`, zero block counts, `"blocks_derivation":
""`, then the three zero counters, and nothing else.

The checked-in `bench/results.json` decodes into `Results` and re-encodes,
with the writer above, to the identical bytes. Keep that true.

### 2.2 Observation and declarations

`Observation` (JSON tags are used by `testdata/observations.json`, which
embeds an `Observation` next to a `name` key):

```text
args, exit_code, stdout, stderr, stdout_captured, stderr_captured,
declared_dead_end?, declared_by_design?, self_recovered?
```

Types: `Args []string`, `ExitCode int`, `Stdout, Stderr string`,
`StdoutCaptured, StderrCaptured bool`, `DeclaredDeadEnd bool`,
`DeclaredByDesign *ByDesignDeclaration`, `SelfRecovered bool`.

`ByDesignDeclaration`: `Shape string` (`shape`), `NextAction string`
(`next_action`).

### 2.3 Session log (JSON Lines)

One `SessionRecord` per line, encoded with `json.Marshal` (compact, default
HTML escaping) followed by `\n`. Keys in order:

```text
sequence, timestamp_nanos, argv, cwd, exit_code, stdout, stderr,
stdout_captured, stderr_captured, envelope, git_calls?
```

Types: `Sequence int`, `TimestampNanos int64`, `Argv []string` (nil prints
`null`), `Cwd string`, `ExitCode int`, `Stdout, Stderr string`,
`StdoutCaptured, StderrCaptured bool`, `Envelope string` (always present,
may be empty), `GitCalls *int`.

The shim always writes `sequence` as `0`; `readSession` assigns the real
value (3.16).

## 3. Behavior

### 3.1 By-design declarations

`(*ByDesignDeclaration).Validate() error`:

- nil receiver: nil;
- a shape that is not exactly one of the three names (case-sensitive):
  `by_design shape %q is not one of operator-knowledge, world-action, human-authority`
  (names joined with `, ` in table order);
- a `NextAction` that is empty after trimming white space:
  `by_design declares no next-action text to verify: quote the exact words the product prints, or the block is out_of_band`;
- otherwise nil.

`verified(emitted string) bool`: false for nil or invalid declarations;
otherwise whether `emitted` contains `NextAction` verbatim (not trimmed).
`Classify` passes `stdout + "\n" + stderr` as `emitted`.

### 3.2 Runnable command in text (`HasRunnableCommand(text) bool`)

The text is split on `\n`. In each line, every place the product name can
start a command is found, left to right and without overlap, with the
pattern: start of line or one of white space, `'`, `"`, backquote, `(`, `[`;
then `lsh`; then end of line or one of white space, `'`, `"`, backquote,
`)`, `]`. The delimiters are part of the match. A candidate's tail runs from
just after `lsh` to the start of the next match on the same line, or to the
end of the line.

A tail is runnable when, walking its white-space-separated tokens:

- a token containing any of `'`, `"`, backquote, `)`, `]` is cut before the
  first such character; an empty remainder stops the walk; otherwise the
  remainder is checked for a placeholder and counted, and the walk stops;
- any other token containing a placeholder makes the tail not runnable;
- otherwise the token counts as one argument;

and at least one argument was counted. A placeholder is `<`, any run of
characters other than `>` and white space (possibly none), then `>`; so `<>`
is one.

The function returns true as soon as one candidate on any line is runnable.
Consequences pinned by tests: a path-qualified name (`/usr/bin/lsh review`),
`lsh-bench`, `lsh.` and `xlsh` never start a candidate; `LSH` is not the
name; `lsh` alone or `` `lsh` `` names nothing; an argument that opens with a
quote (`lsh 'review' start`) ends the candidate with zero arguments; `lsh
could not read an answer` counts as runnable; one templated and one clean
candidate on the same line is runnable; a placeholder after a closing
bracket is never looked at.

### 3.3 Envelope continuation (`HasEnvelopeContinuation(stdout) bool`)

Trim `stdout`, decode it as any JSON value (a decode error, including
trailing data, gives false), then walk it:

- In an object, for each key and value:
  - key `execute` with an object value: if that object is a runnable
    transition the answer is true; otherwise skip this key entirely (do not
    look inside it and do not test it as a continuation key);
  - key `next_action`, `recovery_operation` or `capture_operation` with a
    string value whose lower-cased, trimmed form is none of empty, `stop`,
    `none`, `n/a`: true;
  - otherwise descend into the value (this includes continuation keys whose
    value is not a string, and `execute` keys whose value is not an object).
- In an array, descend into each element.
- Any other value: false.

A runnable transition (`executeIsRunnable`) has a string `operation` whose
lower-cased, trimmed form is not in that empty/stop/none/n/a set, and a
string `command` for which `HasRunnableCommand` is true.

The key named `action` is not a continuation key.

### 3.4 Dead execute transitions (`DeadExecuteTransitions(stdout) []string`)

Decode as in 3.3 (failure: nil). Walk every object and array, descending into
every value including `execute` objects. For each key `execute` whose value is
an object with a string `operation` outside the empty/stop/none/n/a set and
that is not runnable (3.3), append

```text
execute transition %q carries no runnable command (command: %q)
```

with the operation and the `command` string (empty when missing or not a
string). Returns nil when nothing was found. With several hits the order
follows Go map iteration and is not stable.

### 3.5 Block detection (`IsBlock(o) bool`)

In order:

1. `IsUnsupported(o)`: false.
2. Non-zero `ExitCode`: true.
3. Trimmed stdout must decode as a JSON object; otherwise false.
4. `delivery` is a string equal, ignoring case and surrounding white space,
   to `disabled/unmanaged`: false (even with `allowed: false`).
5. `allowed` is the boolean `false`: true.
6. `result` is a string whose lower-cased trimmed form is one of
   `invalidated`, `scope-changed`, `deny`, `denied`, `stop`, `blocked`,
   `corrupted`: true (also when `allowed` is `true`).
7. `action` equals `stop` ignoring case and surrounding white space: true.
8. Otherwise false.

Only top-level keys are inspected. `allowed` of another type is ignored.

### 3.6 Unsupported surface (`IsUnsupported(o) bool`)

True when any of these patterns matches `stdout + "\n" + stderr` (all
case-insensitive, no multi-line mode):

| # | Pattern |
|---|---|
| 1 | `unknown [a-z-]+ command "` |
| 2 | `flag provided but not defined` |
| 3 | `unknown (flag\|shorthand flag\|option)` |
| 4 | `unknown [a-z-]+ operation "` |
| 5 | `unrecognized (flag\|option\|argument)` |
| 6 | `unexpected [a-z ]+ argument "` |
| 7 | `unknown [a-z-]+ "--` |
| 8 | `^Error: unknown command` |

The exit code plays no part, so an exit-0 output containing for example
`unknown option` is unsupported.

### 3.7 Classification (`Classify(o) string`)

First match wins:

1. not `IsBlock`: `NotABlock`;
2. `SelfRecovered`: `self_recovered`;
3. `HasRunnableCommand(stdout + "\n" + stderr)`: `in_band`;
4. `HasEnvelopeContinuation(stdout)`: `in_band`;
5. the by-design declaration is verified against `stdout + "\n" + stderr`:
   `by_design`;
6. `DeclaredDeadEnd`: `dead_end`;
7. otherwise `out_of_band`.

The same bytes always give the same class.

### 3.8 Declaration outcomes

`deadEndOutcome(o, class) *DeadEndOutcome`: nil unless `DeclaredDeadEnd`.
Otherwise:

| class | Applied | Reason |
|---|---|---|
| `dead_end` | true | none |
| `NotABlock` | false | `the invocation did not block, so there was no dead end to declare` |
| `in_band` | false | `the product named a runnable continuation, so the declaration is stale and should be removed` |
| `self_recovered` | false | `the flow continued with no extra command` |
| anything else | false | `the block was classified ` followed by the class |

`byDesignOutcome(o, class) *ByDesignOutcome`: nil unless `DeclaredByDesign`
is non-nil. Otherwise `Shape` and `NextAction` are copied from the
declaration and, first match wins:

| condition | Applied | Reason |
|---|---|---|
| class `by_design` | true | none |
| class `NotABlock` | false | `the invocation did not block, so there was nothing to exempt` |
| class `in_band` | false | `the product named a runnable continuation, and mechanical evidence outranks the declaration` |
| class `self_recovered` | false | `the flow continued with no extra command` |
| the declaration fails `Validate` | false | the `Validate` error text |
| otherwise | false | `the declared next action is not in the emitted output, so the quote is not a quote` |

### 3.9 Argv and stderr probes

`hasManualAuthorization(args) bool`. For each argument in order, normalize
it: remove one leading `-`, then remove one more leading `-` and prefix
`--`. Then:

- if the normalized form starts with `--maintainer-authorization=`, return
  whether the text after `=` is non-blank;
- if it equals `--maintainer-authorization` and a next argument exists,
  return whether that next argument is non-blank (it may look like a flag);
- otherwise continue (a trailing bare flag is skipped).

No match: false. The first matching argument decides. Because of the
normalization, `-maintainer-authorization` and a bare word
`maintainer-authorization` both count, while `---maintainer-authorization`
does not.

`isCaptureResult(args) bool`: at least two arguments, the first two exactly
`review` and `capture-result`, and no argument exactly `--preflight` or
`--preflight=true`.

`countConsentNotices(stderr) int`: the sum of non-overlapping occurrence
counts of these three strings:

```text
without asking, because this session has no terminal to answer on
could not read an answer, so it reviewed this change
did not recognize that answer, so it reviewed this change
```

### 3.10 Block message

`firstLine(candidates ...string) string`: for each candidate in order, split
it into lines (3.10.1); return the first non-empty line, cut to its first 240
bytes when longer (the cut may fall inside a multi-byte character). Nothing
found: empty string.

3.10.1 Line splitting iterates the text rune by rune, so an invalid UTF-8
byte becomes U+FFFD in the result. Lines end at `\n`; each line is trimmed of
leading and trailing space, tab and carriage return only (not other Unicode
white space). The part after the last `\n` is a line too.

`blockMessage(o) string`, first match wins:

1. `firstLine(stderr)` when it is non-empty and not exactly `{`;
2. `envelopeString(stdout, "result")` and `envelopeString(stdout, "reason")`
   (B2: trimmed stdout decoded as JSON, the top-level key must be a string;
   an empty string counts as found): both found gives
   `result + ": " + reason`; only result gives result; only reason gives
   reason;
3. `firstLine(stdout)` when non-empty;
4. either stream not captured:
   `(output not captured: the stream was a character device and was passed through untouched)`;
5. `(no message emitted)`.

### 3.11 Accumulator (`newAccumulator`, `observe`)

`newAccumulator()` starts with every counter at zero, stderr marked as
captured, no pending block, no records and no dead transitions. The struct
fields other units touch are `records []CommandRecord` (callers append the
records `observe` returns; `observe` itself never appends) and
`deadTransitions []string`.

`observe(step, o, gitCalls *int, modelRun bool) CommandRecord`:

1. Increment the command count; the record gets `Sequence` = that count,
   `Step`, `Args` = `o.Args`, `ExitCode`, `StdoutBytes` = byte length of
   stdout (even when stdout was not captured), `StderrBytes` = byte length of
   stderr, `GitCalls` = the same pointer passed in.
2. Stderr captured: add its bytes to the surface total, add the consent
   notice count to the prompt total and store it in `Prompts`. Not captured:
   mark the surface as unobservable for the whole journey and set
   `StderrBytes` to 0.
3. `hasManualAuthorization(args)`: count a manual token, set `ManualToken`.
4. `modelRun` or `isCaptureResult(args)`: count a model run, set `ModelRun`.
5. `gitCalls` non-nil: add its value and mark git as observed.
6. For every entry of `DeadExecuteTransitions(stdout)`, append
   `step + ": " + entry` to `deadTransitions` (before any classification, so
   it happens for unsupported and non-blocking invocations too).
7. `IsUnsupported(o)`: set `Unsupported`, `Message` = `blockMessage(o)`;
   compute `byDesignOutcome(o, NotABlock)` and `deadEndOutcome(o, NotABlock)`
   and, for each that is non-nil, replace its reason with
   ``this build lacks that CLI surface, so the step recorded `unsupported` rather than a block``
   and store it; return. `Block` stays empty, no block is counted and the
   pending block (if any) stays open.
8. Otherwise `class = Classify(o)`; store `Block`, `ByDesign` and `DeadEnd`
   outcomes for that class. If it is a block: set `Message`, add it to the
   block counts, and, unless it is `self_recovered`, open a pending block at
   the current command count if none is open. Return.
9. Not a block: if a block is pending, add
   `current count - pending count` to the recovery round trips and close it.

So recovery round trips count the commands after the first unresolved block
up to and including the first non-blocking, supported one; unsupported
commands inside that window are counted; a self-recovered block neither
opens nor closes a window.

### 3.12 Journey metrics (`metrics(modelRunNote) MetricSet`)

| Dimension | Value | Derivation | Note |
|---|---|---|---|
| `human_prompts` | prompt total | measured | `non-TTY run: counts the consent-skipped stderr notice, i.e. times the flow WOULD have asked a human` |
| `manual_tokens` | manual-token count | measured | `invocations carrying a hand-assembled --maintainer-authorization value` |
| `commands_to_completion` | command count | measured | none |
| `blocks` | block counts | (`blocks_derivation` = `measured`) | |
| `recovery_round_trips` | round trips | measured | none |
| `model_runs` | model-run count | measured with no note when `modelRunNote` is empty, else proxy with `modelRunNote` as the note | |
| `human_surface_bytes` | surface total, or null | measured, or unobservable with note `stderr was a terminal for at least one invocation and was passed through untouched rather than teed` | |
| `git_subprocesses` | git total, or null | measured with note `informational, not one of the seven dimensions: GIT_TRACE built-in lines; a lower bound if the build ever uses an in-process git` when any observation carried a count, else unobservable with note `GIT_TRACE was not under this mode's control` | |

Helpers: `measured(v)`, `measuredNote(v, note)`, `proxy(v, note)` build a
dimension with a fresh pointer to `v`; `unobservable(note)` has a nil value.

### 3.13 Totals (`aggregate(journeys) (MetricSet, counted, unsupported, failed int)`)

Start from all seven dimensions `measured(0)` with no notes and
`blocks_derivation` = `measured`. For each journey: status `unsupported`
counts as unsupported and is skipped; `failed` counts as failed and is
skipped; any other status (including empty or unknown) is counted and summed:

- `human_prompts`, `manual_tokens`, `commands_to_completion`,
  `recovery_round_trips`, `model_runs`: added when both the running total
  and the journey value are non-null; a null journey value is silently
  skipped;
- block counts: added field by field;
- a journey with proxy `model_runs` remembers its note; after the loop, if
  the remembered note (the last proxy journey's) is non-empty, the total
  becomes proxy with that note;
- `human_surface_bytes` and `git_subprocesses`: a null journey value marks
  the total unobservable; otherwise added. After the loop a marked total is
  replaced with `unobservable("at least one journey could not capture stderr")`
  and `unobservable("at least one journey could not observe git invocations")`
  respectively.

### 3.14 Ordering (`sortJourneys`)

Stable sort by `Axis` ascending (empty, the core corpus, first), then `ID`
ascending. Equal pairs keep their input order.

### 3.15 Observed analysis (`analyzeSession(records) JourneyResult`)

Result identity: `ID` `observed-session`, `Title` `Observed agent session`,
`Source` `recorded through the lsh-bench shim`, `Status` `completed`.

Each record becomes an `Observation` with only `Args`, `ExitCode`, `Stdout`,
`Stderr` and the two captured flags (no declarations, `SelfRecovered`
false). It is observed with step = the argv joined by single spaces
(`joinArgs`, empty arguments kept), the record's `GitCalls`, and
`modelRun` false; the returned record is appended to the result's commands.
An unsupported record also appends its joined argv to `UnsupportedSteps`.

`Metrics` = `metrics` with the proxy note

```text
NOT a measurement: the agent's model calls never cross the process boundary. This counts `review capture-result` invocations (one per lens run, plus recaptures) as a stand-in.
```

Dead execute transitions are collected but never fail an observed session:
the status stays `completed` and `FailureReason` stays empty. With no
records, `Commands` and `UnsupportedSteps` are nil.

B2's `analyze` command (not this unit) reads the session, wraps the journey
in a `Results` with `ResultsSchema`, `ModeObserved`, `Binary` = the session
path, calls `aggregate`, adds its notes and writes the file.

### 3.16 Recording

`envelopeName(stdout) string`: trimmed stdout must decode as a JSON object,
else empty. A string `schema` is returned as is (known or not; the
`knownEnvelopes` list, below, is informational only). Otherwise a string
`operation` is returned. Otherwise `json`.

`knownEnvelopes`, in order: `lsh.review-gate-result/v1`,
`lsh.review-integration.status/v2`, `lsh.review-capture-preflight/v1`,
`lsh.review-result-artifact/v2`, `lsh.review-verification-evidence/v2`,
`lsh.review-mode/v1`, `lsh.review-mode-status/v1`.

`shellQuote(text)`: wrap in single quotes, each `'` inside becoming `'\''`.

`setupRecording(realBinary, outPath) error`:

1. Make `realBinary` absolute; it must exist (stat failure:
   `real binary: ` followed by the wrapped stat error). Make `outPath`
   absolute. Find this program's own path (`os.Executable`). Any of these
   failures returns before writing anything.
2. Create directory `<out>.shim` (mode 0755, parents included) and write
   `<out>.shim/lsh`, mode 0755, with exactly:
   `#!/bin/sh` newline, then
   `exec <self> __shim --real <real> --log <out> -- "$@"` newline, where the
   three paths are `shellQuote`d.
3. Create or truncate `<out>` to empty (mode 0644 for a new file).
4. Create directory `<out>.gittrace` (0755).
5. Print to stdout exactly (with `<shimDir>`, `<out>`, `<self>`, `<real>`
   substituted, unquoted):

```text
Recording shim ready.

1. Put the shim first on PATH in the shell your agent runs in:

   export PATH=<shimDir>:$PATH

   (fish: set -gx PATH <shimDir> $PATH)

2. Run your agent through the testing guide as usual. Every lsh
   invocation is appended to:

   <out>

3. When the session is over, compute the friction dimensions:

   <self> analyze --session <out> --out results-observed.json

The shim delegates to <real> and preserves argv, stdin, stdout, stderr and
the exit code exactly. Terminal streams are passed through untouched
rather than teed, so the product's own interactivity detection is
unchanged; the affected dimension is reported as null, never guessed.
```

`runShim(real, logPath, args) int` (B2's hidden `__shim` mode calls it):

1. Run `real` with `args` byte for byte; stdin is the process's stdin.
2. For each of stdout and stderr: if the process's stream is a character
   device (`isCharDevice`: stat succeeds and the mode has the char-device
   bit), connect it directly and mark it not captured; otherwise tee the
   child's output to the stream and to a buffer, and mark it captured.
3. Environment: the process environment; if `GIT_TRACE` is empty or unset,
   append `GIT_TRACE=<logPath>.gittrace/<unix-nanos>.log` (that directory
   must already exist; `setupRecording` creates it). A non-empty caller
   value is left alone and nothing is counted.
4. Exit code: the child's exit code when it ran (a signal death yields -1);
   when it could not be started, print `lsh-bench shim: <error>` and a
   newline to the process's stderr (not into the captured buffer) and use
   126.
5. Build a `SessionRecord`: `TimestampNanos` = now after the child finished,
   `Argv` = args, exit code, the two buffers, the two captured flags, `Cwd`
   from `os.Getwd` (empty on error), `Envelope` = `envelopeName(stdout
   buffer)`. When this shim set `GIT_TRACE`: `GitCalls` = `countTrace(trace
   file)`, then remove the trace file.
6. `appendSessionRecord`, then return the exit code.

`countTrace(path) *int`: nil when the file cannot be read; otherwise the
number of occurrences of `trace: built-in: git ` plus those of
`trace: exec: git `.

`appendSessionRecord(logPath, record)`: marshal (2.3); open the log for
append, creating it with mode 0644; take `lockFile`; write the line plus
`\n` in one write; unlock and close. Every error (marshal, open, write) is
dropped silently.

`lockFile(file) func()`: exclusive `flock` on the file's descriptor; on
failure return a no-op function; on success return a function that releases
the lock (its error ignored). It blocks until the lock is free.

`readSession(path) ([]SessionRecord, error)`:

1. Read the file; a read error is returned unwrapped.
2. Split on `\n`; trim each line; skip blank lines; decode each into a
   `SessionRecord` (unknown keys ignored). A decode error returns
   `session line <n>: <decode error>`, where `<n>` is the number of records
   decoded so far plus one (the position among non-blank lines, not the
   physical line number).
3. No records: `session contains no recorded invocations`.
4. Stable sort by `TimestampNanos` ascending (file order breaks ties), then
   overwrite `Sequence` with the 1-based position.

## 4. Invariants

- The classifier is a pure function of the observation bytes and the two
  declarations; no run state, clock or environment enters it.
- Unsupported is never a block and never a pass: it never adds to block
  counts, never opens or closes a recovery window, and journeys whose status
  is `unsupported` or `failed` are never summed into totals.
- A dimension that could not be observed is `null` with derivation
  `unobservable`, never `0`; a proxy keeps its label through `aggregate`
  (except oddity 7.6).
- `by_design` is a reclassification out of `out_of_band`, never a
  subtraction: those blocks stay in `Total()`.
- Every declaration that was made is reported (`by_design`, `dead_end` keys
  of a command record), applied or not, with a reason when not.
- There is no composite score; the dimensions are never collapsed.
- The shim is transparent: argv, stdin, the exit code and every byte the
  child writes reach the caller unchanged; terminals are never replaced by
  pipes.
- No wall-clock duration is measured; timestamps only order records.

## 5. Seam

Built mechanically with `go/types` (`golang.org/x/tools/go/packages`,
`Tests: true`, run inside `bench/`), counting identifiers declared in the
five unit files and used in other files of the module (tests included).
**135 identifiers flow out, 2 flow in.** The counts include the uses by the
existing tests and exclude `bench_b1_contract_test.go`.

### 5.1 Identifiers the unit defines and others use

```go
// classify.go
type Observation struct { Args []string; ExitCode int; Stdout, Stderr string; StdoutCaptured, StderrCaptured bool; DeclaredDeadEnd bool; DeclaredByDesign *ByDesignDeclaration; SelfRecovered bool }
const BlockSelfRecovered, BlockInBand, BlockOutOfBand, BlockByDesign, BlockDeadEnd, NotABlock = ... // untyped string
const ByDesignOperatorKnowledge, ByDesignWorldAction, ByDesignHumanAuthority = ... // untyped string, one spec each (1.1)
var byDesignShapes []struct{ Name string; Meaning string }
type ByDesignDeclaration struct { Shape, NextAction string }
func (d *ByDesignDeclaration) Validate() error
type ByDesignOutcome struct { Shape, NextAction string; Applied bool; Reason string }
type DeadEndOutcome struct { Applied bool; Reason string }
func deadEndOutcome(o Observation, class string) *DeadEndOutcome
func byDesignOutcome(o Observation, class string) *ByDesignOutcome
const productName = "lsh"
func HasRunnableCommand(text string) bool
func HasEnvelopeContinuation(stdout string) bool
func DeadExecuteTransitions(stdout string) []string
func IsBlock(o Observation) bool
func IsUnsupported(o Observation) bool
func Classify(o Observation) string
func hasManualAuthorization(args []string) bool
func countConsentNotices(stderr string) int
func isCaptureResult(args []string) bool

// metrics.go
const DerivedMeasured, DerivedProxy, DerivedUnobservable = ...
type Dimension struct { Value *int; Derivation string; Note string }
func measured(value int) Dimension
func proxy(value int, note string) Dimension
func unobservable(note string) Dimension
type BlockCounts struct { SelfRecovered, InBand, OutOfBand, ByDesign, DeadEnd int }
func (b BlockCounts) Total() int
type MetricSet struct { HumanPrompts, ManualTokens, CommandsToCompletion Dimension; Blocks BlockCounts; BlocksDerivation string; RecoveryRoundTrips, ModelRuns, HumanSurfaceBytes, GitSubprocesses Dimension }
type CommandRecord struct { Sequence int; Step string; Args []string; ExitCode, StderrBytes, StdoutBytes int; Block string; ByDesign *ByDesignOutcome; DeadEnd *DeadEndOutcome; Unsupported, ModelRun, ManualToken bool; Prompts int; GitCalls *int; Message string }
const StatusCompleted, StatusUnsupported, StatusFailed = ...
type JourneyResult struct { ID, Title, Axis, Source, Status string; UnsupportedSteps []string; FailureReason string; Metrics MetricSet; Commands []CommandRecord }
type Results struct { Schema, Mode, Binary, BinaryVersion string; RequestedSelectors []string; ResolvedIDs *[]string; RunStatus, FailureReason string; Journeys []JourneyResult; Totals MetricSet; JourneysCounted, JourneysUnsupported, JourneysFailed int; CoreJourneys int; Axes []AxisRecord; Notes []string }
const ModeDriven, ModeObserved, ResultsSchema = ...
type accumulator struct { /* private counters */ records []CommandRecord; deadTransitions []string }
func newAccumulator() *accumulator
func (a *accumulator) observe(step string, o Observation, gitCalls *int, modelRun bool) CommandRecord
func (a *accumulator) metrics(modelRunNote string) MetricSet
func firstLine(candidates ...string) string
func aggregate(journeys []JourneyResult) (MetricSet, int, int, int)
func sortJourneys(journeys []JourneyResult)

// record.go
type SessionRecord struct { Sequence int; TimestampNanos int64; Argv []string; Cwd string; ExitCode int; Stdout, Stderr string; StdoutCaptured, StderrCaptured bool; Envelope string; GitCalls *int }
func setupRecording(realBinary, outPath string) error
func runShim(real, logPath string, args []string) int
func readSession(path string) ([]SessionRecord, error)

// analyze.go
func analyzeSession(records []SessionRecord) JourneyResult
```

Users by file (production): `runner.go` (B2: `accumulator` with `records`
and `deadTransitions`, `newAccumulator`, `observe`, `metrics`,
`IsUnsupported`, `NotABlock`, `BlockSelfRecovered`, the status constants,
`JourneyResult` fields, `CommandRecord.Block`/`Unsupported`,
`Observation` fields, `Validate`), `main.go` (B2: `Results` fields,
`JourneyResult`, `ModeDriven`, `ModeObserved`, `ResultsSchema`, `aggregate`,
`sortJourneys`, `setupRecording`, `runShim`, `readSession`,
`analyzeSession`), `report.go` (B2: `byDesignShapes`, the result types and
fields, `BlockCounts.Total`, `DerivedProxy`, `aggregate`), `journeys.go` and
the journey files (B3 to B8: `Observation` and its `Stdout`, `Stderr`,
`ExitCode`; `firstLine` in about twenty journey files; `HasRunnableCommand`
and `productName` in `journeys.go`; `ByDesignDeclaration` with
`ByDesignOperatorKnowledge` in `journeys_edge.go`), `axis_compatibility.go`
(`Observation`, `HasRunnableCommand`). Unused outside the unit: `lockFile`,
`appendSessionRecord`, `countTrace`, `envelopeName`, `knownEnvelopes`,
`shellQuote`, `isCharDevice`, `blockMessage`, `measuredNote`, `joinArgs`,
`walkContinuation`, `executeIsRunnable`, `commandTailIsRunnable`,
`commandStart`, `placeholderRun`, `continuationKeys`,
`nonContinuationValues`, `denialResults`, `deliveryDisabledUnmanaged`,
`unsupportedPatterns`, `consentNotices`, `splitLines`, `trimSpace`,
`addDimension`, `collectDeadExecuteTransitions`. They may be renamed, except
that `bench_b1_contract_test.go` refers to `blockMessage`, `envelopeName`,
`knownEnvelopes`, `shellQuote`, `countTrace`, `appendSessionRecord`,
`lockFile`, `joinArgs`, `deliveryDisabledUnmanaged` and the
accumulator fields `recoveryRoundTrips`, `records` and `deadTransitions`
(keep those names or update that test in the same change).

### 5.2 Identifiers the unit uses from the rest of the module

```go
type AxisRecord struct { Name, Title string; BlackBox bool; Properties, JourneyIDs []string } // axis.go, B3
func envelopeString(stdout string, path ...string) (string, bool) // runner.go, B2
```

### 5.3 File names and build tags

Keep `classify.go` (root ratchet, 1.1). The other names are free, but the
partition and this spec use them. No file carries a build constraint;
`lock_unix.go` uses `syscall.Flock` and the module builds on macOS only.

### 5.4 Names declared by test files

Non-test code must not declare: every name starting with `contractB1`, every
`Test…` name, and the helpers of the module's tests: `fixture`,
`loadFixtures`, `assertDimension`, `byDesignResults`, `resultsWith`,
`deadEndColumnCell`, `benchmarkTestBinary`, `fakeBinary`, `argvLines`,
`reviewModeStubBinary`, `stubAxis`, `stubJourney`, `withAxes`,
`journeyIDCollisions`, `journeyIDOwner`, `journeySource`, `journeySources`,
`journeyManifestPath`, `updateJourneyManifest`, `allDeclaredJourneys`,
`portableReviewAuthorityJourneyIDs`, `portableReviewAuthorityJourneySet`,
`correctionPlanStatusJSON`, `correctionPlanStatusTestRun`,
`rememberCorrectionPlanStatusForTest`, `closeErrorTTY`,
`closeReleasesExchangeTTY`, `delayedDrainTTY`, `newSlowFrameTTY`,
`slowFrameTTY`, `startTTYHelper`, `ttyFrame`. `go vet ./...` inside `bench/`
reports a collision.

### 5.5 Source-scanning tests and checks

- `internal/cli/refusal_resolution_ratchet_test.go` parses `bench/classify.go`
  (1.1). Run from the root: `go test ./internal/cli -run Refusal -count=1`.
- `internal/gofmtcheck` checks every tracked `*.go` file, bench included.
- The `lsh-bench` skill (installed copy
  `internal/assets/skills/lsh-bench/SKILL.md`, repo copy
  `skills/lsh-bench/SKILL.md`, spec `docs/specs/prompts/skills/lsh-bench.md`)
  documents names this unit owns: the class and JSON key names `by_design`
  and `dead_end`, the closed shape vocabulary (through `bench/README.md`),
  and the rule that a `by_design` quote must be verified present in the
  output. Keep those names, or change the skill, its repo copy and its spec
  in the same change. The skill spec cites `bench/classify.go:32-51` as the
  source of those names; a rewrite that moves the lines should refresh that
  citation.
- The root `.deadcode-baseline.txt` does not cover the bench module; B0
  already removed bench's unreachable functions, so every function of this
  unit is reachable from `main` or used by a test.

## 6. Tests

Existing tests around the unit (keep): `classify_test.go` (recorded
`testdata/observations.json`; runnable-command and envelope tables; dead-end
and by-design declarations, the closed vocabulary, self-recovery, corpus
validation through `validateCorpus`, zero-exit denials, manual authorization,
consent notices, capture-result detection, stale and absent dead-end
outcomes), `metrics_test.go` (every dimension through `observe`, unsupported
excluded, uncaptured stderr null, proxy labels, aggregation exclusions, null
and proxy propagation, compare cells, `analyzeSession`), `report_test.go`,
`report_dead_end_test.go` (B2 rendering of this unit's records),
`journeys_printed_command_test.go` (`DeadExecuteTransitions` and
`deadTransitions` through journeys), `axis_test.go` (`sortJourneys` with
axes).

Added: `bench/bench_b1_contract_test.go`, 21 tests (`TestContractB1…`):
every constant of 1.1, `byDesignShapes` order and meanings, and the exact
ratchet extraction over `classify.go`; both `Validate` messages, the nil
receiver and the untrimmed, cross-stream quote match; every row of both
outcome tables including the reason-precedence rule; the command grammar
edge cases of 3.2; envelope walking edges (arrays, nested keys, case and
blank values, non-object `execute`, trailing data); dead-transition text,
command fallback, nesting and descent into `execute`; every block rule of
3.5 and every unsupported pattern including the anchored one; the
classification order across declarations; the argv probes' normalization
and first-match rules, multi-notice counting, `joinArgs`; every
`blockMessage` branch, 240-byte cutting, trimming and the replacement rune;
`observe` record fields, the recovery window across unsupported and
self-recovered commands, dead-transition prefixes and the unsupported
outcome reasons; the exact JSON of empty metrics and all metric notes;
aggregation of unknown statuses, null skipping, poisoning notes and the proxy
note rule; stable sorting; the zero, full and bare JSON layouts of the
results types and the byte-exact round trip of `results.json`; the session
record JSON, `envelopeName`, `knownEnvelopes` and `shellQuote`;
`readSession` ordering, ties, blank lines, CRLF, error texts and the missing
file; `analyzeSession` identity, steps, proxy note and the never-failed rule;
`setupRecording` files, modes, truncation, printed text and the missing
binary; `runShim` passthrough, record content, trace counting and cleanup,
a caller `GIT_TRACE`, a character-device stdout and an unrunnable binary;
concurrent appends under the lock, a failed open and locking a closed file.

### Not pinned by a test

- The shim's stdin passthrough and a real terminal on stderr (only stdout is
  exercised with `/dev/null`).
- A signal-killed child (exit code -1) and a `Getwd` failure.
- Marshal and write failures in `appendSessionRecord`, and failures inside
  `setupRecording` after the binary check (`Abs`, `os.Executable`, mkdir,
  write).
- That `lockFile` blocks a second process (the test runs goroutines in one
  process, where `flock` on separate descriptors still serializes, but the
  cross-process case is not run).
- The order of several `DeadExecuteTransitions` entries (map order).
- B2's `record`, `analyze` and `__shim` argument parsing and exit codes; they
  belong to B2.

## 7. Defects and oddities (pinned as-is)

1. **The anchored unsupported pattern only sees stdout.** Pattern 8 has no
   multi-line flag and the text starts with stdout, so `Error: unknown command`
   at the start of stderr (the usual place) never matches it; it matches only
   when stdout begins with it.
2. **Unsupported ignores the exit code**: prose on stdout that merely
   mentions `unknown option` turns a successful call into unsupported.
3. **A quoted first argument names nothing**: `lsh 'review' start` is not a
   runnable command, while `lsh review` in quotes is.
4. **`lsh could not read an answer` is runnable**: any word after the name
   counts as an argument.
5. **Bare-word manual authorization**: the normalization turns a positional
   `maintainer-authorization` into the flag; the first occurrence decides,
   even when it is empty and a later one has a value.
6. **A proxy label can be lost**: `aggregate` keeps only the last proxy
   journey's note, and when that note is empty the total is reported as
   measured.
7. **Null values in five dimensions are skipped, not propagated**: only
   `human_surface_bytes` and `git_subprocesses` turn the total null.
8. **Unknown statuses are counted** as completed in totals.
9. **The recovery comment and the arithmetic differ**: the count excludes the
   blocking command itself (block at 3, resume at 5 gives 2).
10. **`blockMessage` returns an empty string** for an envelope whose `result`
    is `""` and that has no `reason`; with a reason it returns `": reason"`.
    A pretty-printed JSON stdout without `result` or `reason` yields `{`.
11. **Line handling**: invalid UTF-8 becomes U+FFFD, and the 240-byte cut can
    split a multi-byte character.
12. **`isCaptureResult` only excludes two spellings**: `-preflight` and
    `--preflight=false` both count as a model run, while a capture whose argv
    does not start with `review capture-result` (for example a leading
    `--cwd x`) is not counted at all.
13. **`StdoutBytes` counts uncaptured output** (the length of an empty
    buffer in practice), while `StderrBytes` is forced to 0.
14. **Observed sessions never fail** on dead execute transitions, unlike
    driven journeys (B2 fails a journey that collected any).
15. **The record line of a binary that cannot start** has empty stderr: the
    shim's own error goes to the terminal, not into the record.
16. **`readSession` line numbers** count non-blank lines, not physical lines.
17. **`setupRecording` truncates an existing session log** without warning,
    and its comment speaks of two lines to run while it prints three steps.
18. **`knownEnvelopes` has no effect**: every schema string is returned.
19. **`firstLine`'s trimming is ASCII-only** (space, tab, carriage return).

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `bench/axis_test.go` | deleted; its tests are covered by the bench contract tests (`bench-tests-t1.md`) |
| `bench/classify_test.go` | deleted; rewritten as `bench/classifier_recorded_bytes_test.go`, `bench/classifier_rule_gaps_test.go` (`bench-tests-t1.md`) |
| `bench/metrics_test.go` | deleted; rewritten as `bench/metrics_accounting_test.go` (`bench-tests-t1.md`) |
| `bench/report_dead_end_test.go` | deleted; its tests are covered by the bench contract tests (`bench-tests-t1.md`) |
| `internal/cli/refusal_resolution_ratchet_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/cli/claude_global_guidance_helpers_test.go`, `internal/cli/claude_module_lifecycle_test.go`, `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go` and 137 more in `internal/cli/` |
