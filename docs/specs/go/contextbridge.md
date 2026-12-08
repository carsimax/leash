# Package `internal/contextbridge` — behavior specification

Import path: `github.com/gentleman-programming/gentle-ai/v5/internal/contextbridge`

Source files today: `contextbridge.go`. Package name `contextbridge`.

## 1. Purpose

Claude Code hands its context-window usage only to the status line command.
The hooks need the same number. This package is the hand-off: the status line
side stores one small JSON file per session under `~/.lsh/context`, and the
hook side reads it back, treating a sample older than 60 seconds as absent.

```text
<home>/.lsh/context/            created on first write, mode 0700
  <session id>.json             one reading, mode 0600, replaced on every write
```

`<home>` is `os.UserHomeDir()` (on macOS: `$HOME`; an empty `$HOME` is an
error). `LSH_HOME` is **not** consulted.

No lock, no cache, no package state. The clock is always the `now` argument.

Dependencies: standard library and `internal/components/filemerge`
(`WriteFileAtomic`, `docs/specs/go/filemerge.md`).

### Importers and the identifiers they use

| Importer | Identifiers |
|---|---|
| `internal/cli/statusline.go` | `Write` (error discarded) |
| `internal/oddsignal/oddsignal.go`, `tiers.go` | `Read`, `Reading` (a struct field of type `func(string, time.Time) (contextbridge.Reading, bool)` defaults to `Read`) |
| `internal/oddsignal/tiers_test.go` | `Reading` (keyed literals with all four fields) |
| `internal/cli/statusline_test.go`, `guard_signal_test.go` | `Read`, `Write` |

`Read` is assigned to a function-typed field, so its signature must not
change. `oddsignal` reads `Reading.Timestamp` with `time.Time` methods.

## 2. Exported API

```go
const MaxReadAge = 60 * time.Second

type Reading struct {
	UsedPercentage      float64
	RemainingPercentage float64
	ContextWindowSize   int64
	Timestamp           time.Time
}

func Write(sessionID string, used, remaining *float64, windowSize int64, now time.Time) error
func Read(sessionID string, now time.Time) (Reading, bool)
```

`Reading` is a comparable struct with exactly these four fields in this order
(tests compare it with `==` against the zero value).

Error values (plain `errors.New`, no sentinel variables are exported):

| Message | When |
|---|---|
| `contextbridge: invalid session id` | `Write` with an id that fails the rule in 3.1 |
| `contextbridge: missing used percentage` | `Write` with `used == nil` |

Other `Write` errors are passed through unwrapped from `os.UserHomeDir`,
`os.MkdirAll` and `filemerge.WriteFileAtomic`.

### Unexported identifiers the package's own tests use

None. The existing internal test file uses only `Write`, `Read`, `Reading` and
`MaxReadAge`.

### Names declared by test files (do not reuse in non-test code)

`contextbridge_test.go` (package `contextbridge`): `t0`, `f`, `bridgeFile`,
and the tests `TestBridge*`. `contextbridge_contract_test.go` is in the
external package and cannot collide.

`.deadcode-baseline.txt` names nothing in this package.

## 3. Behavior

### 3.1 Session id rule

An id is valid when it is 1 to 128 characters, each an ASCII letter, digit,
`_` or `-` (`^[A-Za-z0-9_-]{1,128}$`). A leading `-` or `_` is fine. Dots,
slashes, spaces, non-ASCII letters and the empty string are invalid. A
trailing newline makes the id invalid.

### 3.2 `Write(sessionID, used, remaining, windowSize, now)`

Checks run in this order, and each failure returns before anything is
created on disk:

1. Invalid id → `contextbridge: invalid session id`.
2. `used == nil` → `contextbridge: missing used percentage`.
3. Home cannot be resolved → that error.

Then:

4. Remaining is `*remaining` when given, otherwise `100 - *used`. Nothing is
   clamped or checked for consistency: `used = 130` with a nil remaining
   stores `-30`; an explicit remaining that disagrees with used is stored as
   given; a negative window size is stored as given.
5. Create `<home>/.lsh/context` with `MkdirAll` and mode `0700` (both `.lsh`
   and `context` get `0700` when they are created here; existing directories
   keep their mode).
6. Write `<dir>/<sessionID>.json` atomically with mode `0600` (format in
   section 4). An existing reading for the session is replaced. No temporary
   file is left in the directory.
7. Only after a successful write, prune (3.3). A failed or rejected write
   never prunes.
8. Return nil. Prune problems are never reported.

### 3.3 Prune

After a successful write, every entry of the context directory is examined
once. An entry is removed when all of these hold:

- it is not a directory (any other file counts, whatever its name or
  extension, including files that are not JSON);
- its name is not the file just written;
- `now - modification time` is **strictly greater** than 7 days.

"Now" is the `now` argument of `Write`, not the wall clock. A file whose
modification time is exactly 7 days before `now` stays. Directories are never
removed. Removal errors and unreadable entries are ignored. `Read` never
prunes.

### 3.4 `Read(sessionID, now)`

Returns `(Reading{}, false)` when any of these holds, and never an error:

- the id is invalid;
- home cannot be resolved;
- `<home>/.lsh/context/<sessionID>.json` cannot be read (missing, a
  directory, unreadable);
- the content is not a JSON object that decodes into the record of section 4
  (an array, a string timestamp, a fractional `context_window_size`, an empty
  file);
- `timestamp` is zero, negative or absent;
- `now - timestamp` is **strictly greater** than `MaxReadAge`.

Otherwise it returns the stored numbers and `Timestamp = time.Unix(timestamp, 0)`
(local zone, zero nanoseconds), with `true`.

Boundaries: exactly 60 s old is present; 60 s plus 1 ns is absent. A
timestamp in the future relative to `now` is present (the age is negative).

The file's `session_id` member is not compared with the requested id, unknown
members are ignored, and missing numeric members read as zero.

## 4. File format

One JSON object on one line, no indentation, **no trailing newline**, members
in this order:

```json
{"session_id":"sess_A-1","used_percentage":42.5,"remaining_percentage":57.5,"context_window_size":200000,"timestamp":1900000000}
```

| Member | Type | Meaning |
|---|---|---|
| `session_id` | string | the id passed to `Write` |
| `used_percentage` | number | `*used` |
| `remaining_percentage` | number | given or derived (3.2 step 4) |
| `context_window_size` | integer | `windowSize` |
| `timestamp` | integer | `now.Unix()`; sub-second precision is dropped |

Numbers use Go's standard JSON number formatting (`70`, not `70.0`).

## 5. Tests and file placement

Existing: `contextbridge_test.go` (internal package, six tests).

Added: `contextbridge_contract_test.go` (external package
`contextbridge_test`, 13 tests). Each test points `HOME` at `t.TempDir()`.

### Not pinned by a test

- The pass-through text of `MkdirAll` and atomic-write errors (only "an error
  is returned and nothing else changes" is pinned).
- Removal failures during prune.
- Behavior with `LSH_HOME` set (it is ignored; no test sets it).

## 6. Defects and oddities (pinned as-is)

1. **`LSH_HOME` is ignored**: the directory is always under the OS home, even
   when the rest of lsh state has been relocated.
2. **Prune removes any old regular file in the directory**, not only files
   this package wrote.
3. **Prune compares against the caller's `now`**, so a caller with a skewed
   clock can remove fresh files or keep stale ones.
4. **A reading from the future is accepted** by `Read`.
5. **Percentages are not validated** (negative, above 100, or inconsistent
   pairs are stored and returned).
6. **The stored `session_id` is never checked on read.**
7. **The file has no trailing newline**, unlike the session ledger and
   `state.json`.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/cli/statusline_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/contextbridge/contextbridge_test.go` | deleted; covered by `internal/contextbridge/contextbridge_contract_test.go` |

It also names 1 test function that no longer exists, removed with the deleted files or renamed by the rewrite: `TestBridge`.
