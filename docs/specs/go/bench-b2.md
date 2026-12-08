# Module `bench`, unit B2: behavior specification

Module: `github.com/gentleman-programming/gentle-ai/bench` (its own `go.mod`
inside `bench/`), `package main`. The partition schedules the module rename
(`go.mod`, for example `leash/bench`) with this unit; nothing below depends on
the module path.

Files of this unit (no build constraints): `runner.go`, `main.go`,
`report.go`. The rest of the package (B1 and B3 to B8, see
`docs/specs/go/bench-partition.md`) is not part of the unit and must keep
compiling against it; section 5 lists what it and the tests rely on.

## 1. Purpose

The unit is the harness of `lsh-bench`: the command line, the sandbox every
driven journey runs in, the journey runner, the pty exchange, and the two
text reports plus the comparison document.

| Surface | Entry points | What it does |
|---|---|---|
| command line | `main`, `usage`, `commandRun`, `commandRunWith`, `commandRecord`, `commandShim`, `commandAnalyze`, `commandCompare` | the five modes, their flags, messages and exit codes |
| results I/O | `readResults`, `writeJSON`, `executable`, `binaryVersion`, `runExitCode`, `requestedJourneyIDs` | file formats and the fail-closed exit rule |
| sandbox | `Sandbox`, `newSandbox`, `env`, `git`, `initRepo`, `write`, `gitCallsSince` | one journey's isolated world and its git trace |
| invocations | `invoke`, `invokeWithStdin`, `invokeAt`, `invokeAtWithStdin`, `readBack`, `readBackAt`, `invokeTTY` | one product run, counted or not |
| pty exchange | `runTTY`, `runTTYWithTimeout`, `runTTYWithDeadlines`, `ttyWatchdog`, `ttyProgressReader`, `awaitTTYResult`, `killProcess`, `isBenignTTY*Error`, `interactiveObservation` | a TUI conversation with two budgets and bounded cleanup |
| corpus model | `Step`, `Journey`, `Capability`, `ReviewPrecondition`, `capabilityProbe`, `validateCorpus`, `stepDeclarationProblems` | the journey data types and their static checks |
| runner | `journeyRun`, `run`, `runAt`, `runTTY` (method), `runJourney`, `optIntoReviewMode`, `envelopeString` | drives one journey into a `JourneyResult` |
| reports | `dimensionRows`, `writeRunReport`, `writeCorpusProvenance`, `writeByDesignSection`, `writeDeadEndSection`, `writeAxisSection`, `renderTable`, helpers | the run report |
| comparison | `CompareReport`, `CompareRow`, `CompareJourney`, `buildComparison`, `writeCompareReport` | the `lsh-bench.comparison/v1` JSON and its text |

Dependencies: standard library (`bufio`, `bytes`, `context`, `encoding/json`,
`errors`, `flag`, `fmt`, `io`, `os`, `os/exec`, `path/filepath`, `sort`,
`strconv`, `strings`, `sync`, `sync/atomic`, `time`) and
`github.com/charmbracelet/x/xpty` (`NewPty(80, 24)`, `Pty.Start`,
`Pty.Close`, `WaitProcess`). Everything else comes from B1 and B3 (5.2).

### 1.1 Constants

| Name | Type | Value |
|---|---|---|
| `ttyTimeout` | `time.Duration` | `10 * time.Second` (inactivity budget) |
| `ttyOverallTimeout` | `time.Duration` | `2 * time.Minute` (overall cap) |
| `ttyCleanupGrace` | `time.Duration` | `250 * time.Millisecond` |
| `errTTYWaitCleanupTimeout` | `error` (var, `errors.New`) | `TTY wait cleanup timed out` |
| `reviewPreconditionUndeclared` | `ReviewPrecondition` | empty string |
| `reviewOptedIn` | `ReviewPrecondition` | `opted-in` |
| `reviewUntouched` | `ReviewPrecondition` | `untouched` |

Literal strings used as values: comparison schema `lsh-bench.comparison/v1`;
run status `failed` and failure reason `empty_selected_population` (2.1).

## 2. Formats

### 2.1 Results files

`run` and `analyze` write a B1 `Results` (`bench-b1.md` 2.1) with
`writeJSON`: `json.MarshalIndent(value, "", "  ")`, one trailing `\n`,
`os.WriteFile` mode 0644 (an existing file keeps its mode and is truncated).
Default HTML escaping applies.

`readResults(path) (Results, error)`:

1. `os.ReadFile` error is returned unwrapped (`open <path>: no such file or directory`).
2. `json.Unmarshal` error: `<path>: <error>` (wrapped with `%w`).
3. Empty `mode`: `<path>: results carry no mode`.

### 2.2 Comparison document (`lsh-bench.comparison/v1`)

Written by `compare --out` with `writeJSON`. Key order and `?` = omitempty:

```text
CompareReport:  schema, mode, before, after, comparable_journeys, excluded_journeys?, dimensions, journeys, notes?
CompareRow:     dimension, before, after, delta, derivation
CompareJourney: id, before_status, after_status, cells
```

Types: `Schema, Mode, Before, After string`; `ComparableJourneys []string`
(nil prints `null`); `ExcludedJourneys []string`; `Dimensions []CompareRow`;
`Journeys []CompareJourney` (nil prints `null`); `Notes []string`.
`CompareRow`: `Dimension string`, `Before, After, Delta *int` (nil prints
`null`), `Derivation string`. `CompareJourney`: `ID, BeforeStatus,
AfterStatus string`, `Cells map[string]string` (encoded with sorted keys, so
`- git_subprocesses (info)` comes first). `->` in cell values is encoded as
`->`. The full layout is pinned by `contractB2GoldenCompareJSON`.

### 2.3 Run report and comparison text

Both are produced by `fmt.Fprintf` into an `io.Writer` (stdout in the
commands). Exact layouts are in 3.10 to 3.13 and pinned by the goldens in
`bench_b2_contract_test.go`.

## 3. Behavior

### 3.1 `main` and usage

`main()` reads `os.Args`:

- fewer than two elements: `usage()`, exit 2;
- `run`, `compare`, `record`, `analyze`, `__shim`: `os.Exit(command<Mode>(os.Args[2:]))`;
- `-h`, `--help`, `help`: `usage()` and return (exit 0);
- anything else: stderr `unknown mode %q\n\n`, then `usage()`, exit 2.

`usage()` writes to **stderr** exactly (the dash after `lsh-bench` is U+2014):

```text
lsh-bench — friction benchmark for the lsh review lifecycle

  run      lsh-bench run --binary <path> --out results.json
           Drive the built-in journey corpus against a binary (driven mode).
           --axis <name>[,<name>] adds an opt-in axis to the black-box core.

  record   lsh-bench record --binary <path> --out session.jsonl
           Print the PATH line that records a real agent session (observed mode).

  analyze  lsh-bench analyze --session session.jsonl --out results.json
           Compute the same dimensions from a recorded session.

  compare  lsh-bench compare --before a.json --after b.json
           Per-dimension table. Refuses to compare driven against observed.

It does not measure wall-clock time, real model tokens, or a composite score.
```

(one trailing newline after the last line).

`run`, `record`, `analyze` and `compare` parse with
`flag.NewFlagSet(<mode>, flag.ExitOnError)`: `-h`/`-help` prints the flag
set's default usage to stderr and exits 0; an unknown or malformed flag
prints `flag provided but not defined: -x` (or the flag package's own text),
then the usage, and exits 2. Positional arguments left after the flags are
ignored. Flag names, defaults and usage strings (the `-h` output is
`Usage of <mode>:` plus `PrintDefaults`, flags sorted by name):

| Mode | Flag | Default | Usage string |
|---|---|---|---|
| run | `binary` | empty | `path to the lsh binary to drive` |
| run | `out` | `results.json` | `where to write the machine-readable results` |
| run | `only` | empty | `comma-separated journey ids to run (default: all)` |
| run | `axis` | empty | ``comma-separated opt-in axes to add to the core corpus, or `all` (default: none). Registered: `` + `axisNames()` joined with `, ` |
| record | `binary` | empty | `path to the real lsh binary the shim delegates to` |
| record | `out` | `session.jsonl` | `where the shim appends recorded invocations` |
| analyze | `session` | empty | `recorded session JSONL` |
| analyze | `out` | `results-observed.json` | `where to write the machine-readable results` |
| compare | `before` | empty | `results JSON from the before binary` |
| compare | `after` | empty | `results JSON from the after binary` |
| compare | `out` | empty | `optional machine-readable comparison JSON` |

The backquoted `all` in the `axis` usage makes `PrintDefaults` print
`-axis all` and drop the backquotes.

### 3.2 `run`

`commandRun(args)` is `commandRunWith(args, executable, Journeys)`.
`commandRunWith(args, isExecutable func(string) bool, journeys func() []Journey) int`,
in order (all messages to stderr, each ending in `\n`):

1. Parse flags. `--binary` blank after trimming: `run requires --binary`, return 2.
2. `resolved = filepath.Abs(binary)`; on error or `!isExecutable(resolved)`:
   `cannot execute binary %q` with the flag value as given, return 2.
3. `selectAxes(--axis)` (B3); error: the error text, return 2.
4. `core = journeys()`; `planned = core` followed by every selected axis's
   `Journeys()` in selection order. `validateAxes(axes, core)` (B3) error:
   its text, return 2. `validateCorpus(planned)` error: its text, return 2.
   Nothing has been run or written yet (the binary is not even asked for its
   version), whatever `--only` says.
5. `requested = requestedJourneyIDs(--only)`; `resolvedIDs` = the IDs of
   `planned`, in planned order, that are in `requested` (always a non-nil
   slice).
6. `results = Results{Schema: ResultsSchema, Mode: ModeDriven, Binary:
   resolved, BinaryVersion: binaryVersion(resolved)}`.
7. Empty population (`requested` non-empty, `resolvedIDs` empty): set
   `RequestedSelectors = requested`, `ResolvedIDs = &resolvedIDs` (prints
   `[]`), `RunStatus = "failed"`, `FailureReason =
   "empty_selected_population"`; `writeJSON(out)` (error: `write results:
   <err>`, return 1); stderr `no journeys matched --only selectors: ` +
   requested joined by `, `; return `runExitCode` (1). No report is printed;
   `Journeys` is `null`, totals are the zero `MetricSet`, `CoreJourneys` is
   omitted, there are no notes.
8. Otherwise, for each core journey in order, then for each selected axis
   (calling `axis.Journeys()` again) and each of its journeys: skip it when a
   selection exists and does not contain its ID; else stderr
   `running <id> ...`, `result = runJourney(resolved, journey)`, set
   `result.Axis` (empty for core, the axis name otherwise) and append.
   `CoreJourneys` = number of core journeys run. Each selected axis appends
   `axisRecord(axis, contributed)` (B3) to `Axes`, where `contributed` are its
   journeys that ran (possibly none, which prints `"journey_ids": null`).
9. `sortJourneys`, then `aggregate` into `Totals`, `JourneysCounted`,
   `JourneysUnsupported`, `JourneysFailed`. Matched selectors are **not**
   recorded (`requested_selectors` and `resolved_ids` stay omitted).
10. `Notes`, exactly these five strings in order:

```text
Driven mode: every journey ran in a fresh temp dir with its own HOME, XDG_*, throwaway git repo and local bare remote.
That HOME is a fresh install, so receipt-driven development defaults to ON without persisting a preference. Every journey declares its own precondition: one that reviews explicitly enables it first through `lsh review mode enable --scope global`, uncounted; one whose subject is the switch leaves the mode untouched.
Reviewer results were synthesized from the binary's own collect envelope. No model was called.
No wall-clock timing is measured or reported.
by_design is a carve-out from out_of_band, not a subtraction from it: those blocks are still blocks and still in the total. Every one is listed with its declared shape and the verified quote of the product's own next-action text.
```

11. `writeJSON(out)`; error: `write results: <err>`, return 1 (nothing on
    stdout).
12. `writeRunReport(os.Stdout, results)`; stderr `\nwrote <out>\n` (out as
    given).
13. If `runExitCode(results) != 0`: stderr
    `%d journey(s) FAILED: the run measured nothing for those rows, so it exits nonzero rather than letting a gate read it as success. The results file above still holds everything that was observed.`
    with `JourneysFailed`, return 1. Else return 0.

`requestedJourneyIDs(value)`: split on `,`, trim each, drop empties; returns
a non-nil slice (empty for `""`).

`runExitCode(results)`: 1 when `RunStatus == "failed"` or `JourneysFailed >
0`, else 0. Unsupported journeys never fail the run.

`executable(path)`: `os.Stat` succeeds, not a directory, and any of the
mode bits 0o111 is set.

`binaryVersion(path)`: run `path --version` with the process's own
environment and working directory, take stdout only (`Output`), trim white
space; any error (start failure or non-zero exit) gives `""`.

### 3.3 `record`, `analyze`, `__shim`

`commandRecord(args)`: `--binary` blank after trimming: stderr
`record requires --binary`, return 2. `setupRecording(binary, out)` (B1)
error: stderr `record: <err>` (for a missing binary
`record: real binary: stat <path>: no such file or directory`), return 1.
Else 0.

`commandShim(args)`: hand-parsed, not with `flag`. Walk the arguments:
`--real` takes the next argument (none: stays empty), `--log` likewise, the
first `--` forwards every remaining argument verbatim (flags and further
`--` included) and stops; any other argument is ignored. `--real=x` is not
recognised. `real` or `log` empty: stderr
`lsh-bench shim: missing --real or --log`, return 126. Else return
`runShim(real, log, forwarded)` (B1), with `forwarded` an empty non-nil slice
when there was no `--`.

`commandAnalyze(args)`:

1. `--session` blank after trimming: `analyze requires --session`, return 2.
2. `readSession(session)` (B1) error: `analyze: <err>`, return 1 (for
   example `analyze: open x: no such file or directory`,
   `analyze: session contains no recorded invocations`).
3. `results = Results{Schema: ResultsSchema, Mode: ModeObserved, Binary:
   <session path as given, not made absolute>, Journeys:
   []JourneyResult{analyzeSession(records)}}`, then `aggregate`. `Notes`,
   exactly:

```text
Observed mode: dimensions are computed from what a real agent session actually invoked.
model_runs is a PROXY here, not a measurement: the agent's model calls never cross the process boundary.
human_prompts counts the consent-skipped notice, i.e. times the tool WOULD have asked; an agent session has no TTY.
blocks and recovery_round_trips are exact: the invocation sequence is what happened.
out_of_band counts every block whose output named no runnable command, including ones that are correct behaviour: a refusal while reviews are switched off, and the disabled/unmanaged delivery report that exits 0. Read each block's message before treating the count as a defect count.
```

4. `writeJSON(out)` error: `write results: <err>`, return 1.
5. `writeRunReport(os.Stdout, results)`, stderr `\nwrote <out>\n`, return 0.

### 3.4 `compare`

`commandCompare(args)`:

1. `--before` or `--after` blank after trimming:
   `compare requires --before and --after`, return 2.
2. `readResults(before)`, then `readResults(after)`; error: `compare: <err>`, return 1.
3. `before.Mode != after.Mode` (exact string compare): stderr

```text
refusing to compare <before mode> mode against <after mode> mode: they measure different populations.
A driven run executes a fixed corpus; an observed run captures whatever one agent happened to do.
Compare driven against driven, or observed against observed.
```

   return 2.
4. `report = buildComparison(before, after)`. `--out` non-blank:
   `writeJSON(out, report)`; error: `write comparison: <err>`, return 1
   (nothing on stdout).
5. `writeCompareReport(os.Stdout, report)`, return 0. Nothing on stderr.

The schema field of the inputs is not checked.

### 3.5 Sandbox

```go
type Sandbox struct {
	Binary                 string
	PathOverride           string
	LoginShell             string
	Root, Home, Repo       string
	Remote                 string
	TracePath              string
	BenchCrashAtPhase      string
	Lineage, Target, Revision string
	Scratch                map[string]string
	UnavailableProcessTemp string
	traceOffset            int64
}
```

(field order as in the current code; journeys use field names, so order is
not observable.)

`newSandbox(binary, root) (*Sandbox, error)`: create, each with
`os.MkdirAll(…, 0o755)` and in this order, `root/home`, `root/tmp`,
`home/.config`, `home/.cache`, `home/.local/share`, `home/.local/state`; the
first error is returned with a nil sandbox. Then `Binary = binary`,
`Root = root`, `Home = root/home`, `Repo = home/demo` (not created),
`TracePath = root/git-trace.log` (not created), `Scratch` an empty non-nil
map; every other field zero.

`env() []string` is a closed environment. Exactly, in order:

```text
PATH=<PathOverride + ":" + process PATH, or process PATH when PathOverride is empty>
HOME=<Home>
USERPROFILE=<Home>
XDG_CONFIG_HOME=<Home>/.config
XDG_CACHE_HOME=<Home>/.cache
XDG_DATA_HOME=<Home>/.local/share
XDG_STATE_HOME=<Home>/.local/state
TMP=<Root>/tmp
TEMP=<Root>/tmp
TMPDIR=<Root>/tmp
GIT_CONFIG_NOSYSTEM=1
GIT_TERMINAL_PROMPT=0
GIT_TRACE=<TracePath>
NO_COLOR=1
TERM=dumb
LANG=C
```

then, appended in this order and only when the field is non-empty:
`SHELL=<LoginShell>`; `LSH_BENCH_CRASH_AT_PHASE=<BenchCrashAtPhase>`;
`TEMP=<UnavailableProcessTemp>`, `TMP=<…>`, `TMPDIR=<…>` (these three last,
so `exec`'s last-value-wins de-duplication lets them override the sandbox
temp directory). `PathOverride` is joined with `os.PathListSeparator`.
Every other variable of the process is cleared for the child: `SHELL`
(unless `LoginShell`), `USER`, `LOGNAME`, `LC_*`, `GOFLAGS`, `SSH_AUTH_SOCK`,
`XDG_RUNTIME_DIR` and anything else. `BenchCrashAtPhase` is re-read on every
invocation, so a journey can set it before one command and clear it before
the next. `runner.go` must not contain the string `LSH_RDD_NEW_LINEAGE`
(5.5).

`git(dir, args...) error`: runs `git <args>` in `dir` with `env()` where the
`GIT_TRACE=` entry is replaced by an empty `GIT_TRACE=` (fixture git is never
traced or counted). Stdout is discarded, stderr captured. Failure:
`git <args joined by spaces>: <run error>: <stderr>` (the run error wrapped
with `%w`, so `errors.As` finds the `*exec.ExitError`).

`initRepo(path) error`: `MkdirAll(path, 0o755)`; then through `git`, in
`path`: `init -b main -q`; `config user.email bench@example.invalid`;
`config user.name Bench`; `config commit.gpgsign false`; then
`write(path/.gitignore, ".claude/\n.lsh/\n")`. The first error is returned.

`write(path, content) error`: `MkdirAll(dir of path, 0o755)`, then
`os.WriteFile(path, content, 0o644)`.

`gitCallsSince() *int` (git subprocesses since the last call):

1. `os.Stat(TracePath)` reports not-exist: a pointer to 0.
2. Any other stat error: nil.
3. Open (error: nil), seek to `traceOffset` (error: nil), read once into a
   buffer of `size - traceOffset` bytes, set `traceOffset = size`, and return
   the number of occurrences of `trace: built-in: git ` plus those of
   `trace: exec: git ` in the bytes read.

### 3.6 Invocations

`invokeAtWithStdin(dir, args, stdin) Observation`: run `Binary args...` in
`dir` with `env()`, stdin from the string, stdout and stderr into buffers.
Exit code: the `*exec.ExitError`'s `ExitCode()` (-1 for a signal); any other
run error (start failure, missing `dir`) gives -1 and appends
`"\nbench: " + err.Error()` to the stderr buffer (with the leading newline
even when stderr is empty). Returns `Observation{Args: args, ExitCode,
Stdout, Stderr, StdoutCaptured: true, StderrCaptured: true}` (the same
`args` slice, no declarations).

- `invoke(args)` = `invokeAt(Repo, args)`;
- `invokeWithStdin(args, stdin)` = `invokeAtWithStdin(Repo, args, stdin)`;
- `invokeAt(dir, args)` = `invokeAtWithStdin(dir, args, "")`.

These are traced (`GIT_TRACE=<TracePath>`).

`readBack(args...)` = `readBackAt(Repo, args...)`. `readBackAt(dir, args...)`
behaves like `invokeAtWithStdin(dir, args, "")` except that `GIT_TRACE` is
blanked as in `git`, so its git calls are never charged to the next counted
invocation. It is never counted.

`invokeTTY(dir, args, exchange) (Observation, error)`: build the command
(`Binary args...`, `Dir = dir`, `Env = env()`); `xpty.NewPty(80, 24)`; on
error return `interactiveObservation(args, -1, "", "bench: "+err.Error())`
and the error. `pty.Start(cmd)`; on error close the pty and return the same
shape. Otherwise return `runTTY(cmd, pty, args, exchange, xpty.WaitProcess)`.
Note the start-failure stderr has no leading newline, unlike `invoke`.

`interactiveObservation(args, exitCode, stdout, stderr)`: an `Observation`
with those four fields and both captured flags true.

### 3.7 The pty exchange

`runTTY(cmd, terminal, args, exchange, wait)` =
`runTTYWithTimeout(…, ttyTimeout, wait)` =
`runTTYWithDeadlines(…, ttyTimeout, ttyOverallTimeout, wait)`.

Signatures:

```go
func runTTY(cmd *exec.Cmd, terminal io.ReadWriteCloser, args []string, exchange func(*bufio.Reader, io.WriteCloser) error, wait func(context.Context, *exec.Cmd) error) (Observation, error)
func runTTYWithTimeout(cmd *exec.Cmd, terminal io.ReadWriteCloser, args []string, exchange func(*bufio.Reader, io.WriteCloser) error, timeout time.Duration, wait func(context.Context, *exec.Cmd) error) (Observation, error)
func runTTYWithDeadlines(cmd *exec.Cmd, terminal io.ReadWriteCloser, args []string, exchange func(*bufio.Reader, io.WriteCloser) error, inactivity, overall time.Duration, wait func(context.Context, *exec.Cmd) error) (Observation, error)
```

**Watchdog.** Started at the beginning of the exchange with an epoch (now)
and a last-progress time of 0 (relative to the epoch). Every read from the
terminal that returns at least one byte stores the current offset as the
last progress. A goroutine loops: if `now - last progress >= inactivity`, it
cancels the watchdog context with cause
`fmt.Errorf("no PTY output for %s: %w", inactivity, context.DeadlineExceeded)`
(for example `no PTY output for 10s: context deadline exceeded`); else if
`now - epoch >= overall`, with
`fmt.Errorf("TTY exchange exceeded its overall %s budget: %w", overall, context.DeadlineExceeded)`
(`…overall 2m0s budget…`); else it sleeps until the nearer of the two
deadlines or until stopped. Inactivity is checked first. Stopping (once,
deferred) ends the loop and cancels the context with no cause. Both causes
unwrap to `context.DeadlineExceeded`.

**Ordering** of `runTTYWithDeadlines`:

1. A once-guarded `closePTY` (records the first `Close` error) is deferred,
   as is the watchdog stop.
2. `reader = bufio.NewReader(TeeReader(progress-marking terminal, transcript))`:
   the transcript holds every byte the buffered reader pulled from the
   terminal, consumed by the exchange or not.
3. Start `wait(context.Background(), cmd)` in a goroutine (the context never
   has a deadline) and `exchange(reader, terminal)` in another, each
   reporting into a 1-buffered channel.
4. Wait for the first of: the exchange finished; the wait finished (if its
   error `Is` `context.DeadlineExceeded` or `context.Canceled`, record it as
   the timeout error and kill); the watchdog fired (record its cause as the
   timeout error and kill).
5. If the exchange has not finished: wait up to `ttyCleanupGrace` for it;
   still running, close the terminal and then block until it returns.
   (Exchanges must return once `Close` unblocks their I/O.)
6. If the exchange returned an error and no timeout error is recorded: kill.
7. Start draining the rest of the reader into `io.Discard` in a goroutine.
8. If the wait has not finished: block until it finishes or the watchdog
   fires. On the watchdog: if no timeout error is recorded yet, record its
   cause and kill; then wait up to `ttyCleanupGrace` for the wait; if it still
   has not returned, record `errTTYWaitCleanupTimeout` as a cleanup error and
   abandon the wait goroutine.
9. Wait up to `ttyCleanupGrace` for the drain; still running, close the
   terminal and block until the drain returns.
10. Close the terminal (no-op if already closed).
11. Drop a drain error that is nil, `io.EOF`, `os.ErrClosed` or whose text
    contains `input/output error`. Drop a close error that is nil or
    `os.ErrClosed`.
12. `lifecycle = errors.Join(waitErr, cleanupErr)`. If it holds an
    `*exec.ExitError`: exit code = its `ExitCode()` (-1 when killed by a
    signal), stderr empty. Else if non-nil: exit code -1, stderr
    `"bench: " + lifecycle.Error()`. Else exit 0, stderr empty.
13. Return `interactiveObservation(args, exit, transcript, stderr)` and
    `errors.Join(exchangeErr, killErr, drainErr, closeErr, timeoutErr, lifecycle)`.

"Kill" is `killProcess(cmd)`: nil when `cmd.Process` is nil; otherwise
`Process.Kill()`, with `os.ErrProcessDone` mapped to nil; kill errors are
joined. The wait function is called exactly once.

Consequences pinned by tests: a timed-out exchange whose wait then returns
nil reports exit 0 and a deadline error; a killed child reports -1 with an
empty stderr; a wait that never returns is abandoned after the budget plus
one grace (`bench: TTY wait cleanup timed out`, exit -1); the transcript is
drained after the exchange returns.

### 3.8 Corpus model

```go
type Capability struct {
	Verb  []string
	Flags []string
	Probe []string
}

type Step struct {
	Name         string
	Fixture      func(*Sandbox) error
	Skip         func(*Sandbox) string
	Requires     *Capability
	Args         func(*Sandbox) ([]string, error)
	Stdin        string
	Composite    func(*journeyRun) error
	After        func(*Sandbox, Observation) error
	DeadEnd      bool
	ByDesign     *ByDesignDeclaration
	ModelRun     bool
	AbortOnBlock bool
}

type ReviewPrecondition string

type Journey struct {
	ID     string
	Title  string
	Source string
	Review ReviewPrecondition
	Steps  []Step
}
```

Journeys and steps are composite literals with field names across the
corpus, so field names and types are the contract; field order is not.

**Capability probe.** `newCapabilityProbe(sandbox)` returns a
`*capabilityProbe{sandbox, cache map[string]string}` with an empty cache.
`supported(capability *Capability) (bool, string)`:

1. nil capability: `true, ""`.
2. Non-empty `Probe`: `probed(Probe)` (below); `Verb` and `Flags` are ignored.
3. Help read, key = `Verb` joined by spaces. On a cache miss run
   `invoke(Verb + "--help")` (counted-style invocation: in `Repo`, traced,
   but not recorded); the cached text is `stdout + "\n" + stderr`, or the
   sentinel `"\x00unsupported"` when `IsUnsupported` (B1) holds.
4. Sentinel: `false, "verb not present: " + key`.
5. For each flag in order, if the text does not contain it as a substring:
   `false, "flag not present: " + key + " " + flag`.
6. Otherwise `true, ""`.

`probed(argv)`: key = `"\x01"` + argv joined by spaces (never collides with
a help key). On a miss run `readBack(argv...)` and cache the sentinel when
`IsUnsupported`, else `""`. Sentinel: `false, "surface not present: " +
argv joined by spaces`; otherwise `true, ""`. Each key is run at most once
per probe.

**Static checks.** `validateCorpus(journeys) error` collects problems in
journey order:

- `Review` is `opted-in` or `untouched`: fine. Empty:
  `<id>: declares no review precondition, so whether it measures the review lifecycle at all would be inherited from the product's default instead of stated (set Review: reviewOptedIn or Review: reviewUntouched)`.
  Anything else: `<id>: declares an unrecognised review precondition <value>`.
- Then for each step, each problem of `stepDeclarationProblems(step)`,
  prefixed `<id> / <step name>: `.

No problems: nil. Else `errors.New("corpus declaration errors:\n  " + problems joined by "\n  ")`.

`stepDeclarationProblems(step) []string`, in order:

1. `step.ByDesign.Validate()` error text (B1; nil receiver passes);
2. `ByDesign != nil && DeadEnd`:
   `declares both by_design and dead_end, which are opposite claims: dead_end says there is no next action, by_design says the product already named one`;
3. `Args == nil` and `ByDesign != nil`:
   `declares by_design on a step that issues no invocation of its own, where the declaration never reaches the classifier`;
4. `Args == nil` and `DeadEnd`:
   `declares dead_end on a step that issues no invocation of its own, where the declaration never reaches the classifier`.

### 3.9 Runner

```go
type journeyRun struct {
	sandbox     *Sandbox
	probe       *capabilityProbe
	accumulator *accumulator
	step        string
}
```

- `run(args, modelRun) Observation` = `runAt(sandbox.Repo, args, modelRun)`.
- `runAt(dir, args, modelRun)`: `invokeAt(dir, args)`, then
  `accumulator.observe(step, observation, sandbox.gitCallsSince(), modelRun)`
  and append the record to `accumulator.records`. Declarations are never
  attached.
- `runTTY(args, modelRun, exchange) (Observation, error)`:
  `sandbox.invokeTTY(sandbox.Repo, args, exchange)`, then observe and append
  exactly as `runAt` (also on error); return the observation and the error.

`optIntoReviewMode(sandbox) error` (the `reviewOptedIn` precondition):

1. `anchor = Root/review-opt-in`; `MkdirAll(anchor, 0o755)`; `git(anchor,
   "init", "-b", "main", "-q")`; errors returned as is.
2. `readBackAt(anchor, "review", "mode", "enable", "--scope", "global", "--json")`
   (uncounted, untraced).
3. `IsUnsupported`: ``this build has no `review mode enable --scope global` surface to opt in with``.
4. Non-zero exit: `review mode enable --scope global exited <code>: <trimmed stderr>`.
5. `envelopeString(stdout, "status", "effective")` not found:
   `review mode enable --scope global printed no status.effective: <trimmed stdout>`.
6. Value other than `on`:
   `review mode enable --scope global left the switch "<value>", so this journey would measure a flow with reviews off`
   (`%q`).

`runJourney(binary, journey) JourneyResult`:

1. `result = {ID, Title, Source from the journey, Status: completed}`.
2. `root = os.MkdirTemp("", "lsh-bench-" + ID + "-")` (under the process
   temp dir); error: status failed, `FailureReason` = error text, return.
   The root is removed (`RemoveAll`) when the function returns.
3. Replace `root` with `filepath.EvalSymlinks(root)` when that succeeds
   (macOS `/var` vs `/private/var`).
4. `newSandbox(binary, root)`; error: failed with the error text, return.
5. `accumulator = newAccumulator()`, `probe = newCapabilityProbe(sandbox)`,
   `run = &journeyRun{sandbox, probe, accumulator, ""}`.
6. `Review == reviewOptedIn`: `optIntoReviewMode`; error: failed,
   `review precondition: <err>`, return. (Any other value runs nothing.)
   Early returns (2, 4, 6) leave `Metrics` as the zero `MetricSet` and
   `Commands` nil.
7. For each step, with `run.step = step.Name`:
   1. `Skip` non-nil and returns non-empty: status unsupported, append
      `<name> (<reason>)` to `UnsupportedSteps`, stop.
   2. `Fixture` non-nil: error gives failed, `fixture "<name>": <err>`, stop.
      (Fixtures run before the capability probe.)
   3. `probe.supported(Requires)` false: status unsupported, append
      `<name> (<reason>)`; stop if the step has `Args` or `Composite`,
      otherwise continue with the next step.
   4. `Composite` non-nil: call it with `run`; error gives failed,
      `step "<name>": <err>`, stop; otherwise next step (its `Args` are
      ignored).
   5. `Args` nil: next step.
   6. `Args(sandbox)` error: failed, `step "<name>": <err>`, stop.
   7. `observation = invokeWithStdin(args, Stdin)`; set
      `DeclaredDeadEnd = DeadEnd`, `DeclaredByDesign = ByDesign`;
      `record = observe(name, observation, gitCallsSince(), ModelRun)`;
      append it.
   8. `record.Unsupported`: status unsupported, append
      `<name> (rejected at runtime)`, stop (`After` is not called).
   9. `After` non-nil: error gives failed, `step "<name>" after: <err>`,
      stop.
   10. `AbortOnBlock` and `record.Block` is neither empty nor
       `self_recovered`: stop (status unchanged).
8. If `accumulator.deadTransitions` is non-empty and status is not failed:
   status failed, `FailureReason` = the entries joined by `; ` (each already
   `<step>: execute transition …`, B1 3.11). This overrides unsupported.
9. `Metrics = accumulator.metrics("")`, `Commands = accumulator.records`
   (nil when nothing was recorded). Return.

`envelopeString(stdout, path...) (string, bool)`: decode the trimmed stdout
as any JSON value (error: `"", false`); walk `path`, each step requiring the
current node to be an object holding the key (else `"", false`); the final
node must be a string (an empty string counts). With no path the whole
document must be a string.

### 3.10 Run report (`writeRunReport(out, results)`)

`dimensionRows()` returns 13 rows in this order. `Label`, short header, and
value:

| Label | Short | Value |
|---|---|---|
| `1 human_prompts` | `prompt` | `HumanPrompts` |
| `2 manual_tokens` | `token` | `ManualTokens` |
| `3 commands_to_completion` | `cmds` | `CommandsToCompletion` |
| `4 blocks (total)` | `blk` | `Blocks.Total()` |
| `4a   self_recovered` | `self` | `Blocks.SelfRecovered` |
| `4b   in_band` | `in` | `Blocks.InBand` |
| `4c   out_of_band` | `out` | `Blocks.OutOfBand` |
| `4d   by_design` | `design` | `Blocks.ByDesign` |
| `4e   dead_end` | `dead` | `Blocks.DeadEnd` |
| `5 recovery_round_trips` | `recov` | `RecoveryRoundTrips` |
| `6 model_runs` | `model` | `ModelRuns` |
| `7 human_surface_bytes` | `stderrB` | `HumanSurfaceBytes` |
| `- git_subprocesses (info)` | `git` | `GitSubprocesses` |

(the `4a` to `4e` labels have three spaces after the code.) The row type:

```go
type dimensionRow struct {
	Label          string
	Value          func(MetricSet) (int, bool, string) // value, present, derivation
	Unmeasured     func(Results) bool
	UnmeasuredNote string
}
```

A `Dimension` row yields `(*Value, true, Derivation)`, or `(0, false,
Derivation)` when the value is nil. Block rows always yield present with
`BlocksDerivation` as the derivation. Only `4e   dead_end` has `Unmeasured`
(= `deadEndUnexercised`) and the note
`n/a because no journey in this run declared a dead end; an unexercised 0 would read as a measured absence`.

`shortLabel(label)`: a label with fewer than two white-space fields is
returned as is; a label starting with `4 ` gives `blk`; otherwise the last
field maps as in the table, and any unknown last field gives `git`.

`deadEndUnexercised(results)`: true when no command of any journey carries a
non-nil `DeadEnd` outcome (applied or stale).

`cell(journey, row)`: `unsup` for status unsupported, `fail` for failed;
otherwise (completed, empty or unknown) `format(value, present)`: `null`
when absent, else the decimal value.

Output, in order:

1. `lsh-bench — <mode> mode` (U+2014); `binary : <binary>`;
   `version: <version>` only when non-empty;
   `journeys: <counted> completed, <unsupported> unsupported, <failed> failed`.
2. Corpus provenance (driven mode only, `writeCorpusProvenance`):
   `corpus  : <CoreJourneys> core journeys, black-box (the harness drives the binary and nothing else)`;
   then with no `Axes`: `axes    : none selected (<available>; add one with --axis)`
   where `<available>` is `available: ` + `axisNames()` (the axes registered
   in the running build, not in the file) joined by `, `, or
   `none registered in this build`; with axes, one line per axis
   `axis    : <name> — <len(JourneyIDs)> journeys, <black-box | NOT black-box>`.
3. An empty line.
4. The table (`renderTable`). Header: `journey`, `status`, the 13 short
   labels, plus `axis` when `Axes` is non-empty. One row per journey in
   file order: ID, status, then per dimension `n/a` when the row is
   unmeasured and the journey's status is `completed`, else `cell`; plus
   `core` (empty axis) or the axis name. Last row: `TOTAL (completed only)`,
   empty status, per dimension `n/a` when unmeasured else the formatted
   `Totals` value, plus an empty axis cell.
5. `\nDimension legend\n`, then per row `fmt.Fprintf("  %-26s %s\n", label,
   derivation)` using the derivation from `Totals`, with `"; " + note`
   appended for an unmeasured row.
6. Blocks section, when at least one journey has a status other than
   `completed` or a block total above zero: `\nBlocks and unsupported steps\n`;
   per such journey `  <id> (<status>)`, then `      unsupported: <step>` per
   unsupported step, `      failed: <reason>` when non-empty, and per
   command with a non-empty `Block`: `fmt.Sprintf("      %-13s %s\n", block, step)`
   and twenty spaces plus the message.
7. By-design section (`writeByDesignSection`), only when some command has a
   `ByDesign` outcome. Applied ones first (in journey and command order),
   then stale ones. Text:

```text

By-design blocks (declared exemptions from out_of_band)
  Each one is a block the corpus declares CORRECT: a refusal for which no
  runnable command can honestly exist, because naming one would name a dead
  end. They are counted in `4d by_design` instead of `4c out_of_band`; they
  are still blocks and still inside the block total. The exemption costs a
  shape from a closed vocabulary and an exact quote of the product's own
  next-action text, verified present in the bytes it emitted. Read the quote:
  if it no longer tells the operator what to do, this is a defect wearing an
  exemption, and that is the failure mode this class introduces.
```

   then per applied entry `    <journey>  <step>`,
   `        shape: <shape> (<shapeMeaning(shape)>)`,
   `        verified next action: <%q of NextAction>`; then, when stale ones
   exist:

```text
  Declared but NOT applied — stale declarations, counted as the class they
  really are. A declaration is a claim about what the product prints, and
  these claims failed:
```

   and per stale entry `    <journey>  <step>`,
   `        counted as: <block, or "not a block" when empty>`,
   `        reason: <reason>`.
   `shapeMeaning(name)` returns the B1 `byDesignShapes` meaning, or
   `unrecognised shape`.
8. Dead-end section (`writeDeadEndSection`), only when some command has a
   `DeadEnd` outcome: `\nDead-end declarations\n`; per applied entry
   `    <journey>  <step>` and
   `        applied: no advertised operation admits this shape`; then per stale
   entry `    <journey>  <step>`,
   `        STALE, counted as: <block or "not a block">`,
   `        reason: <reason>`.
9. Axis section (`writeAxisSection`), only when `Axes` is non-empty (any
   mode):

```text

Opt-in axes in this run
  The core corpus above is black-box: it drives the binary through the process
  boundary and touches nothing else, which is what lets it measure any build.
  An axis is opt-in because it does not. Each one declares what it costs.
```

   then per axis `\n    <name> — <title>\n`, `      property: <black-box | NOT black-box>`,
   `      - <line>` per property, `      journeys: <ids joined by ", ">`.
10. Per note: `\nnote: <note>\n`.

### 3.11 Tables (`renderTable(out, rows [][]string)`)

No rows: nothing. Column widths are computed over every row, but only for
the indices of the first row (byte lengths). Each row prints as `"  "` +
cells padded with spaces to their column width and joined by two spaces,
right-trimmed of spaces, + `\n`. After the first row a separator line prints
`"  "` + one run of `-` per column width, joined by two spaces. A row with
more cells than the header panics (negative repeat); none is produced.

### 3.12 Comparison (`buildComparison(before, after) CompareReport`)

1. `Schema = "lsh-bench.comparison/v1"`, `Mode = before.Mode`,
   `Before = before.Binary`, `After = after.Binary`.
2. Index both runs by ID (`byID`, later duplicates win). For each journey of
   `after`, in file order: if `before` lacks the ID or either status is not
   `completed`, append the ID to `ExcludedJourneys`; else append it to
   `ComparableJourneys` and the two journeys to the comparable subsets.
   Journeys present only in `before` are in neither list.
3. `aggregate` (B1) each subset. For every `dimensionRows()` row:
   `Dimension` = label with outer space trimmed (inner spaces kept, so
   `4a   self_recovered`); `Derivation` = the before total's derivation,
   replaced by `proxy` when either side's is `proxy`; `Before`/`After` set
   when present; `Delta = after - before` when both are present.
4. Journeys: the union of IDs (before's order, then after's new ones),
   sorted; statuses default to `absent`. Each entry has `Cells` keyed by the
   trimmed label with value `journeyCell(before) + " -> " + journeyCell(after)`,
   where `journeyCell` is `absent` for a missing ID and `cell` otherwise (the
   dead-end `n/a` rule does not apply here).
5. Sort `ExcludedJourneys` (`ComparableJourneys` keeps after's order).
6. `Notes`, three strings:

```text
Dimension totals cover only the journeys that completed in BOTH runs; summing different populations would produce a meaningless delta.
No composite friction score is emitted: a single number can improve while dead ends increase.
`unsup` means the binary lacks that CLI surface. It is never counted as 0 and never included in totals.
```

### 3.13 Comparison text (`writeCompareReport(out, report)`)

```text
lsh-bench comparison — <mode> mode
before: <before>
after : <after>
comparable journeys (completed in both): <n>
excluded from the totals: <ids joined by ", ">     (only when non-empty)

<table: dimension, before, after, delta, derivation>

Per-journey breakdown (before -> after)
<table: journey, status, the 13 short labels>
```

Dimension rows: label, `optional(before)`, `optional(after)`,
`signed(delta)`, derivation. `optional` prints `null` for nil, else the
value; `signed` prints `n/a` for nil, `+N` for positive, else the value.
Journey rows: ID, `<before status>-><after status>` (no spaces), then the
cell of each trimmed label. Then `\nnote: <note>\n` per note.

## 4. Invariants

- The core corpus is black-box: the harness touches the product only
  through its process boundary, in a sandbox whose environment is closed
  (3.5) and whose root is deleted afterwards.
- Fixture work (`git`, `readBack`, the review opt-in, capability probes) is
  never recorded; `git` and `readBack` are also untraced.
- The whole corpus and every selected axis are validated before any binary
  runs.
- A failed journey fails the run (exit 1); unsupported never does.
- No journey yields a pass it did not earn: a skipped, unprobed or rejected
  surface is `unsupported`, a dead execute transition is `failed`.
- A pty exchange always terminates: inactivity and overall budgets, bounded
  cleanup, and every goroutine except an abandoned wait is joined.
- A core-only run report has no `axis` column and no axis section.
- No wall-clock duration is ever reported.

## 5. Seam

Built mechanically with `go/types` (`golang.org/x/tools/go/packages`,
`Tests: true`, run inside `bench/`; scratch program under
`/private/tmp/claude-501/s/395677239974/b2-spec/`), counting identifiers
declared in the three unit files and used in other files of the module
(tests included, `bench_b2_contract_test.go` excluded). **74 identifiers flow
out, 108 flow in.**

### 5.1 Identifiers the unit defines and others use

```go
// runner.go
type Sandbox struct { Binary, PathOverride, LoginShell, Root, Home, Repo, Remote, TracePath, BenchCrashAtPhase, Lineage, Target, Revision string; Scratch map[string]string; UnavailableProcessTemp string; traceOffset int64 }
func newSandbox(binary, root string) (*Sandbox, error)
func (s *Sandbox) env() []string
func (s *Sandbox) git(dir string, args ...string) error
func (s *Sandbox) initRepo(path string) error
func (s *Sandbox) write(path, content string) error
func (s *Sandbox) invoke(args []string) Observation
func (s *Sandbox) readBack(args ...string) Observation
func (s *Sandbox) invokeTTY(dir string, args []string, exchange func(*bufio.Reader, io.WriteCloser) error) (Observation, error)
const ttyCleanupGrace = 250 * time.Millisecond
func runTTYWithTimeout(...) (Observation, error)   // 3.7
func runTTYWithDeadlines(...) (Observation, error) // 3.7
type Capability struct { Verb, Flags, Probe []string }
func newCapabilityProbe(sandbox *Sandbox) *capabilityProbe
func (p *capabilityProbe) supported(capability *Capability) (bool, string)
type Step struct { /* 3.8 */ }
type ReviewPrecondition string
const reviewPreconditionUndeclared, reviewOptedIn, reviewUntouched ReviewPrecondition = "", "opted-in", "untouched"
type Journey struct { ID, Title, Source string; Review ReviewPrecondition; Steps []Step }
func validateCorpus(journeys []Journey) error
type journeyRun struct { sandbox *Sandbox; probe *capabilityProbe; accumulator *accumulator; step string }
func (r *journeyRun) run(args []string, modelRun bool) Observation
func (r *journeyRun) runAt(dir string, args []string, modelRun bool) Observation
func (r *journeyRun) runTTY(args []string, modelRun bool, exchange func(*bufio.Reader, io.WriteCloser) error) (Observation, error)
func runJourney(binary string, journey Journey) JourneyResult
func envelopeString(stdout string, path ...string) (string, bool)

// main.go
func commandRunWith(args []string, isExecutable func(string) bool, journeys func() []Journey) int
func executable(path string) bool
func runExitCode(results Results) int

// report.go
func writeRunReport(out io.Writer, results Results)
type CompareReport struct { Schema, Mode, Before, After string; ComparableJourneys, ExcludedJourneys []string; Dimensions []CompareRow; Journeys []CompareJourney; Notes []string }
type CompareRow struct { Dimension string; Before, After, Delta *int; Derivation string }
type CompareJourney struct { ID, BeforeStatus, AfterStatus string; Cells map[string]string }
func buildComparison(before, after Results) CompareReport
```

Users by file. Production: every `journeys_*.go` file, `axis.go`,
`axis_compatibility*.go`, `review_declarations.go` and `store_record.go`
(B3 to B8) use `Journey` (all fields), `Step` (all fields except `Skip`,
`ModelRun` and `DeadEnd`, which no journey sets; `classify_test.go` sets
`DeadEnd`), `Capability` (`Verb`, `Flags`),
`journeyRun` (`sandbox`; `journeys_issue2906.go` also `probe`,
`accumulator`, `step`) with `run`, `runAt` and `runTTY` (the last only in
`journeys_issue3776.go` and `journeys_issue3813.go`), `Sandbox` fields
(`Binary`, `Home`, `Lineage`, `PathOverride`, `Remote`, `Repo`, `Revision`,
`Root`, `Scratch`, `Target`) and methods `env`, `git`, `initRepo`, `write`,
`readBack`, `newSandbox` and `newCapabilityProbe` (`journeys_issue2906.go`),
`reviewOptedIn`, `reviewUntouched`, `ReviewPrecondition`; `envelopeString`
is used by `journeys.go` (B3) and by B1's `metrics.go` (`blockMessage`).
Tests: `runner_test.go` (`invoke`, `invokeTTY`, `readBack`, `supported`,
`Capability.Probe`, `runTTYWithTimeout`, `runTTYWithDeadlines`,
`ttyCleanupGrace`, `runJourney`, `env`), `main_test.go` (`commandRunWith`,
`executable`, `runExitCode`), `metrics_test.go` (`buildComparison` and the
`Compare*` fields), `report_test.go` and `report_dead_end_test.go`
(`writeRunReport`), `classify_test.go` and `axis_test.go`
(`validateCorpus`, `reviewPreconditionUndeclared`),
`journeys_review_authority_test.go` and `journeys_issue_3565_test.go`
(`runJourney`).

Not used outside the unit by the production code or the older tests (free to
rename, except as noted below): `invokeWithStdin`, `invokeAt`,
`invokeAtWithStdin`, `readBackAt`, `gitCallsSince`, `traceOffset`,
`ttyTimeout`, `ttyOverallTimeout`, `errTTYWaitCleanupTimeout`, `runTTY`
(function), `awaitTTYResult`, `ttyWatchdog`, `newTTYWatchdog`,
`ttyProgressReader`, `killProcess`, `isBenignTTYCloseError`,
`isBenignTTYDrainError`, `interactiveObservation`, `capabilityProbe.probed`,
`optIntoReviewMode`, `stepDeclarationProblems`, `usage`, `commandRun`,
`commandRecord`, `commandShim`, `commandAnalyze`, `commandCompare`,
`requestedJourneyIDs`, `readResults`, `writeJSON`, `binaryVersion`,
`dimensionRow`, `dimensionRows`, `deadEndUnexercised`, `axisColumn`,
`writeCorpusProvenance`, `writeAxisSection`, `writeByDesignSection`,
`writeDeadEndSection`, `shapeMeaning`, `cell`, `format`, `shortLabel`,
`byID`, `journeyCell`, `writeCompareReport`, `optional`, `signed`,
`renderTable`, and the fields `Sandbox.LoginShell`,
`Sandbox.BenchCrashAtPhase`, `Sandbox.UnavailableProcessTemp`,
`Sandbox.TracePath`, `Step.Skip`, `Step.ModelRun`. **`bench_b2_contract_test.go`
refers to most of them** (`commandRunWith`, `commandRecord`, `commandShim`,
`commandAnalyze`, `commandCompare`, `readResults`, `writeJSON`,
`executable`, `binaryVersion`, `runExitCode`, `requestedJourneyIDs`, `main`,
every `Sandbox` field, `env`, `git`, `initRepo`, `write`, `gitCallsSince`,
`invoke`, `invokeWithStdin`, `invokeAt`, `readBack`, `readBackAt`,
`invokeTTY`, `runTTYWithDeadlines`, the four tty constants,
`journeyRun` fields and methods, `newAccumulator`, `newCapabilityProbe`,
`supported`, `validateCorpus`, `runJourney`, `envelopeString`,
`dimensionRows` and the `dimensionRow` fields, `shortLabel`, `cell`,
`optional`, `signed`, `shapeMeaning`, `deadEndUnexercised`, `renderTable`,
`buildComparison`, `writeCompareReport`, `writeRunReport`): keep those names
and signatures or update that test in the same change.

### 5.2 Identifiers the unit uses from the rest of the module

From B1 (`bench-b1.md` 5.1): `Observation` and all its fields;
`ByDesignDeclaration` and `Validate`; `ByDesignOutcome` and
`DeadEndOutcome` fields; `byDesignShapes` (`Name`, `Meaning`);
`IsUnsupported`; `NotABlock`, `BlockSelfRecovered`; `StatusCompleted`,
`StatusUnsupported`, `StatusFailed`; `ModeDriven`, `ModeObserved`,
`ResultsSchema`, `DerivedProxy`; `Results`, `JourneyResult`, `MetricSet`,
`Dimension`, `BlockCounts` (+ `Total`), `CommandRecord` and their fields;
`accumulator` (`records`, `deadTransitions`), `newAccumulator`, `observe`,
`metrics`; `aggregate`, `sortJourneys`; `setupRecording`, `runShim`,
`readSession`, `analyzeSession`.

From B3 (`axis.go`, `journeys.go`):

```go
func Journeys() []Journey
type Axis struct { Name, Title string; BlackBox bool; Properties []string; Review ReviewPrecondition; Journeys func() []Journey } // B2 reads Name and Journeys
type AxisRecord struct { Name, Title string; BlackBox bool; Properties, JourneyIDs []string }
func axisNames() []string
func selectAxes(value string) ([]Axis, error)
func validateAxes(axes []Axis, core []Journey) error
func axisRecord(axis Axis, journeys []Journey) AxisRecord
```

(`selectAxes`, `validateAxes`, `axisRecord` messages and behavior belong to
B3; `run` only relays their errors.)

### 5.3 File names and build tags

`runner.go` must keep that name: `journeys_atomic_review_test.go`
(`TestBenchRunnerDoesNotRestoreNewLineageEnvironmentActivation`) reads
`bench/runner.go` and fails if it is missing or contains
`LSH_RDD_NEW_LINEAGE`. `main.go` and `report.go` are free names. No file
carries a build constraint; the module builds on macOS only (`xpty`, B1's
`flock`).

### 5.4 Names declared by test files

Non-test code must not declare: every name starting with `contractB2` or
`contractB1`, every `Test…` name, and the helpers listed in `bench-b1.md`
5.4 (`fixture`, `loadFixtures`, `resultsWith`, `benchmarkTestBinary`,
`fakeBinary`, `argvLines`, `reviewModeStubBinary`, `stubAxis`,
`stubJourney`, `withAxes`, `closeErrorTTY`, `closeReleasesExchangeTTY`,
`delayedDrainTTY`, `newSlowFrameTTY`, `slowFrameTTY`, `startTTYHelper`,
`ttyFrame`, `byDesignResults`, `deadEndColumnCell`, and the rest of that
list). `go vet ./...` inside `bench/` reports a collision.

### 5.5 Source-scanning tests and documents

- `bench/journeys_atomic_review_test.go` reads `runner.go` (5.3).
- `internal/gofmtcheck` checks every tracked `*.go` file, bench included.
- `docs/specs/prompts/skills/lsh-bench.md` cites `bench/main.go:83` as the
  source of the `--only`, `--binary`, `--out` flags; a rewrite that moves the
  line should refresh that citation. The `lsh-bench` skill
  (`skills/lsh-bench/SKILL.md`, installed copy
  `internal/assets/skills/lsh-bench/SKILL.md`) documents
  `lsh-bench run --binary … --out …`, `--only`, the `reviewOptedIn` opt-in
  that "is not counted" and "fails if the switch does not turn on", and the
  `n/a` dead-end column; keep that behavior or change the skill, its copy
  and its spec together.

## 6. Tests

Existing tests around the unit (keep): `main_test.go` (`run` exit codes,
`--only` selection with a built test binary, `executable`), `runner_test.go`
(the pty exchange: timeout kills and reaps, drain after the exchange,
exchange ownership after close, overall cap, slow first frame, joined close
and wait errors, start failure; capability probes; `readBack` trace
blanking; review preconditions; temp and `USERPROFILE` env), `report_test.go`
and `report_dead_end_test.go` (by-design and dead-end rendering),
`metrics_test.go` (comparison cells and comparable subset).

Added: `bench/bench_b2_contract_test.go`, 30 tests (`TestContractB2…`, one of
them the helper process `TestContractB2MainHelperProcess` that re-executes
the test binary so `main()` can exit): the constants; `main` dispatch, usage
text, help exits and the exact `-h` output of all four flag sets, an unknown
flag; `run` argument errors (blank and non-executable binary, unknown axis,
corpus error before any binary call or write), the empty-selection envelope
byte for byte with path cleaning and version trimming, the success path
(stderr progress lines, failed-journey message and exit, report equals the
written file, sorting, notes, matched selectors not recorded, unwritable
output), axis provenance with and without contributed journeys; `record`
and `__shim` messages, argument walking and passthrough; `analyze` errors,
the observed results byte for byte and a relative session path; `compare`
errors, mode refusal, `--out` file and text; `writeJSON`, `readResults`,
`executable`, `binaryVersion`, `runExitCode`, `requestedJourneyIDs`;
`newSandbox` layout; the exact `env()` list and its overrides; the child
seeing only the sandbox environment; `git`, `initRepo`, `write`;
`gitCallsSince` offsets, patterns, missing and unreadable traces; the
`invoke` family and `readBackAt` (cwd, stdin, trace, start failures);
`runTTYWithDeadlines` transcript, wait failure, cancellation, exit status,
kill on exchange failure, benign drain and close errors, both budget
messages and the abandoned wait; `journeyRun.runTTY` through a real pty,
`run`, `runAt` records and an `invokeTTY` start failure; every probe reason,
caching and trace handling; every `validateCorpus` message and its order;
every review precondition failure and the opt-in's anchor; every step rule of
`runJourney`; sandbox canonicalization and removal; `envelopeString`;
dimension rows, short labels, cells and formatting helpers; `renderTable`;
the full run report (driven with axis, by-design, dead-end, blocked and
notes sections; minimal with `n/a` dead end and provenance) and the full
comparison JSON and text as goldens.

### Not pinned by a test

- `commandRun`'s wiring to the real `Journeys()` and `executable`, and any
  real journey: the partition's per-unit driven run (`--only` against
  `go build ./cmd/lsh`) covers that.
- `xpty.NewPty` failure, `killProcess` errors other than
  `os.ErrProcessDone`, and the default 10s and 2m budgets end to end (only
  their values, and the mechanism with short budgets).
- `runJourney` failures of `os.MkdirTemp` and `newSandbox`.
- `binaryVersion`'s inherited environment and working directory.
- `gitCallsSince` on a trace that shrank (it panics, 7.11).
- `renderTable` with rows longer than the header (it panics).
- Flag-parse exits of `record`, `analyze` and `compare` with a bad flag
  (only `run -bogus` is exercised; all four use the same `flag` setup).
- Duplicate journey IDs in a compared file, and multibyte cell alignment.

## 7. Defects and oddities (pinned as-is)

1. **`binaryVersion` runs outside the sandbox**: `<binary> --version` gets
   the user's real environment, `HOME` and working directory.
2. **Matched selectors are not recorded**: `requested_selectors` and
   `resolved_ids` appear only for an empty population; an unknown ID mixed
   with known ones is ignored silently.
3. **An axis's `Journeys()` runs three times** per run (`validateAxes`,
   planning, running), so it must be deterministic; an axis that ran nothing
   under `--only` is still recorded with `"journey_ids": null`.
4. **Fixtures run before the capability probe**: an unsupported step's
   fixture still runs. A fixture-only unsupported step lets the journey
   continue, and the status stays `unsupported` even when every later step
   succeeds; a later failure or a dead transition overrides it.
5. **`AbortOnBlock` reports `completed`** although later steps never ran.
6. **The help probe is traced and runs in `Repo`**: git calls it spawns are
   charged to the next counted invocation, and a missing `Repo` turns the
   chdir error into `flag not present: …` rather than a missing verb.
   `Probe` argv go through `readBack` (untraced). Flags match by substring
   (`--cwd` matches `--cwd-path`).
7. **TTY observations have no stderr**: the pty merges both streams into
   `Stdout`, so `human_surface_bytes` counts 0 for TTY steps, and the
   transcript includes bytes buffered but never consumed by the exchange.
8. **TTY exit codes**: a timeout whose wait then returns nil reports exit 0;
   a killed child reports -1 with an empty stderr; only a non-exit wait
   error writes `bench: …`.
9. **Start-failure text differs**: `invoke` appends `"\nbench: <err>"` (a
   leading newline even on empty stderr), `invokeTTY` sets `"bench: <err>"`.
10. **The environment keeps `USERPROFILE`** (a Windows variable) on a
    macOS-only tool, and drops `USER`, `LOGNAME` and `LC_*`. The temp
    override appends `TEMP, TMP, TMPDIR` while the base lists
    `TMP, TEMP, TMPDIR`, relying on `exec`'s last-wins de-duplication.
11. **`gitCallsSince` trusts the file to grow**: a trace that shrinks below
    the offset makes a negative-length buffer and panics; it reads with one
    `Read` call.
12. **Dead sandbox configuration**: no journey sets `LoginShell`,
    `BenchCrashAtPhase` or `UnavailableProcessTemp`, and no journey step
    sets `Skip`, `ModelRun` or `DeadEnd` (so a real run's `4e dead_end`
    column always reads `n/a`); `newSandbox` never sets `Remote`.
13. **`journeyRun.run`/`runAt` never carry declarations**, so composite
    steps cannot declare `by_design` or `dead_end` (which `validateCorpus`
    rejects for that reason); `runTTY` has no directory variant.
14. **The temp root name embeds the journey ID**: an ID containing `/`
    makes `os.MkdirTemp` fail and the journey `failed`. Early failures leave
    zero metrics (`"value": null, "derivation": ""`) in the file.
15. **Compare drops one side silently**: journeys only in `before` are
    neither comparable nor excluded. `comparable_journeys` keeps after's
    order while `excluded_journeys` is sorted.
16. **Compare derivation comes from `before`** unless either side is proxy:
    an `unobservable` after-total shows `"after": null` with derivation
    `measured`. Cells ignore the dead-end `n/a` rule, and `->` is encoded as
    `->` in JSON.
17. **Report wording**: `1 journeys`; the legend prints derivations but not
    notes; provenance lists the axes registered in the running build, not
    those of the file being rendered.
18. **`renderTable` measures bytes**, so a multibyte character in a cell
    misaligns the column.
19. **Usage text is stale**: `record` "Print[s] the PATH line" but prints a
    three-step guide; `analyze`'s example `--out results.json` differs from
    its default `results-observed.json`; usage and `help` go to stderr even
    on exit 0.
20. **`__shim` parsing**: `--real=x` is not recognised, unknown arguments
    are ignored, and a trailing `--real` leaves it empty (exit 126).
21. **`analyze` records the session path as given** (relative stays
    relative) in `binary`, while `run` records an absolute binary path.
22. **`run` exit 1 on an unwritable results file** skips the failed-journey
    message and the report, after every journey already ran.
23. **Unknown journey statuses render as numbers** in report cells, in line
    with B1 counting them as completed.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `bench/axis_test.go` | deleted; its tests are covered by the bench contract tests (`bench-tests-t1.md`) |
| `bench/classify_test.go` | deleted; rewritten as `bench/classifier_recorded_bytes_test.go`, `bench/classifier_rule_gaps_test.go` (`bench-tests-t1.md`) |
| `bench/journeys_issue_3565_test.go` | deleted; covered by `bench/bench_b1_contract_test.go`, `bench/bench_b2_contract_test.go`, `bench/bench_b3_contract_test.go`, `bench/bench_b4_contract_test.go` and 4 more in `bench/` |
| `bench/journeys_review_authority_test.go` | deleted; rewritten as `bench/driven_authority_journeys_test.go` (`bench-tests-t1.md`) |
| `bench/metrics_test.go` | deleted; rewritten as `bench/metrics_accounting_test.go` (`bench-tests-t1.md`) |
| `bench/report_dead_end_test.go` | deleted; its tests are covered by the bench contract tests (`bench-tests-t1.md`) |

It also names 1 test function that no longer exists, removed with the deleted files or renamed by the rewrite: `TestBenchRunnerDoesNotRestoreNewLineageEnvironmentActivation`.
