# Package `internal/storage` — behavior specification

Import path: `github.com/gentleman-programming/gentle-ai/v5/internal/storage`

## 1. Purpose

Two small disk-space helpers: how many bytes an unprivileged user can still
write on the volume that holds (or will hold) a path, and a human-readable
rendering of a byte count in 1024-based units (matching the Engram CLI's
output style).

Standard library only (`errors`, `fmt`, `os`, `path/filepath`, `syscall`).

### Importers

| Importer | Identifiers used |
|---|---|
| `internal/cli/doctor.go` | `AvailableBytes`, stored in a package variable of type `func(string) (int64, error)` and called with a directory to report free space |
| `internal/storage/space_test.go` (external test package `storage_test`) | `AvailableBytes`, `FormatBytes` |

`FormatBytes` has no production caller. It is listed in the repository's
dead-code ratchet baseline as the tab-separated entry
`internal/storage/bytes.go	FormatBytes`. The ratchet is keyed by file path and
function name, so **`FormatBytes` must stay declared in a file named
`internal/storage/bytes.go`**; moving or renaming it makes
`scripts/deadcode-ratchet.sh` report a new unreachable function. For the same
reason the rewrite must not add any other function that production code never
reaches.

## 2. Exported API

```go
func AvailableBytes(path string) (int64, error)
func FormatBytes(n int64) string
```

No exported types, constants or variables. Tests are in the external package
and use no unexported identifier.

Current file layout (only the `bytes.go` placement is binding): `bytes.go`
holds `FormatBytes`; `space.go` and `space_unix.go` hold `AvailableBytes` and
its helpers. `space_unix.go` has no build constraint (a `_unix` file-name
suffix is not a Go platform constraint), so everything compiles as one unit;
the package may be collapsed to fewer files apart from `bytes.go`.

## 3. Behavior

### 3.1 `FormatBytes(n)`

Pure and deterministic. Units: KiB = 1024 B, MiB = 1024 KiB, GiB = 1024 MiB.
The largest unit whose threshold `n` reaches is used; there is no unit above
GiB.

| Condition | Format |
|---|---|
| `n >= 1 GiB` | value in GiB with exactly one decimal, then ` GiB` |
| `n >= 1 MiB` | one decimal, ` MiB` |
| `n >= 1 KiB` | one decimal, ` KiB` |
| otherwise (including zero and all negative values) | integer, ` B` |

The decimal value is `n` divided by the unit in floating point, rounded to
one decimal by standard `%.1f` formatting (so a value just below a threshold
can print as `1024.0` of the smaller unit).

| Input | Output |
|---|---|
| 0 | `0 B` |
| 512 | `512 B` |
| 1023 | `1023 B` |
| 1024 | `1.0 KiB` |
| 1536 | `1.5 KiB` |
| 1048575 | `1024.0 KiB` (observed) |
| 1048576 | `1.0 MiB` |
| 1572864 | `1.5 MiB` |
| 1073741823 | `1024.0 MiB` (observed) |
| 1073741824 | `1.0 GiB` |
| 2469606195 | `2.3 GiB` |
| 1099511627776 (1 TiB) | `1024.0 GiB` (observed) |
| -1 | `-1 B` (observed) |
| -2048 | `-2048 B` (observed; negatives are never scaled) |

### 3.2 `AvailableBytes(path)`

Returns the free space, in bytes, available to an unprivileged user on the
volume containing `path`: the filesystem's "blocks available to non-root"
count multiplied by its block size, as reported by `statfs`. No rounding. No
writes; read-only stat calls. Safe for concurrent use.

Step 1 — find the directory to query. Starting from `path` exactly as given
(not cleaned, not made absolute), repeat:

| Symlink-following stat of the current candidate | Action |
|---|---|
| succeeds, is a directory | use it |
| succeeds, is not a directory (regular file etc.) | move to its lexical parent |
| fails with a permission error | stop with error `permission denied checking space at "<candidate>"` |
| fails with "does not exist" | move to the lexical parent; if the parent equals the candidate (filesystem root reached) stop with error `no existing ancestor found for "<candidate>"` |
| fails any other way | stop with error `stat "<candidate>": <underlying error>`; the underlying error is wrapped (reachable with `errors.Is`/`errors.As`) |

`<candidate>` is the path being examined at that moment, rendered with Go's
`%q` quoting. Note that in the permission case it is the unreadable child
path, not the restricted directory.

Step 2 — query the filesystem of that directory:

| `statfs` outcome | Result |
|---|---|
| success | `(available blocks × block size, nil)` |
| fails with `EACCES` | `(0, error "permission denied checking space at \"<dir>\"")` (not wrapped) |
| fails otherwise | `(0, error "statfs \"<dir>\": <underlying error>")`, wrapped |

All error returns carry `0` as the count.

Examples (observed on macOS unless marked tested):

| Input | Outcome |
|---|---|
| Existing directory | positive count, nil (tested) |
| Existing regular file | space of its parent directory's volume (tested) |
| `dir/a/b/c/dest` where only `dir` exists | space of `dir`'s volume (tested) |
| `restricted/child` where `restricted` has mode `000` | error containing `permission denied` (tested); full text `permission denied checking space at "<restricted>/child"` |
| The mode-`000` directory itself | succeeds (stat of the directory needs only parent search permission) |
| Empty string | succeeds: the empty path does not exist, its lexical parent is `.`, so the working directory's volume is used |
| `rel/none` (relative, missing) | succeeds via `.` |
| Dangling symlink | succeeds via its parent directory |
| `file/child` where `file` is a regular file | error `stat "<file>/child": stat <file>/child: not a directory` — "not a directory" is neither a not-exist nor a permission error, so the walk does not climb |

The `no existing ancestor` error is effectively unreachable on Unix (the root
always exists) but is part of the contract.

## 4. Data formats

None beyond the rendered strings and error messages above.

## 5. Test inventory

`space_test.go` (`package storage_test`):

- `TestAvailableBytes_TempDir`: existing directory → positive, no error.
- `TestAvailableBytes_File`: existing file → positive, no error.
- `TestAvailableBytes_NonExistentChild`: four missing levels → positive, no error.
- `TestAvailableBytes_PermissionDenied`: child of a mode-`000` directory →
  error whose text contains `permission denied` (skipped on Windows; fails if
  run as root, as today).
- `TestFormatBytes`: 0, 512, 1023, 1024, 1536, 1 MiB, 1.5 MiB, 1 GiB, 2469606195.

Behaviors with no test:

1. Exact text of the permission error, including which path it names.
2. The wrapped `stat "<path>": …` error for a path beneath a regular file,
   and that the underlying error is reachable with `errors.Is` (`syscall.ENOTDIR`).
3. Empty-string and relative missing paths resolving to the working directory.
4. Dangling symlink input.
5. A mode-`000` directory passed directly (succeeds).
6. `statfs` failure branches (`EACCES` text; generic wrapped text). These need
   an injectable seam or remain untested; do not add an unreachable helper
   just for the test (dead-code ratchet).
7. Error returns always carry a zero count.
8. `FormatBytes` for negative values, for values just under each threshold
   (`1024.0 KiB`, `1024.0 MiB`), and for values of 1 TiB and above (stay in GiB).

## 6. Improvement notes

- The result is computed as a product of two unsigned kernel values converted
  to `int64`; on an absurdly large volume this could overflow. A fresh
  implementation should saturate at the maximum `int64` instead of wrapping.
- The walk stats the path as given; cleaning it once up front avoids
  redundant levels for inputs with trailing or doubled separators, without
  changing any observable result except the path echoed in error messages —
  so either keep the path uncleaned or accept that only untested error text
  changes. Prefer keeping it uncleaned.
- A path beneath a regular file currently fails although a perfectly good
  existing ancestor exists. Treating "not a directory" like "does not exist"
  would be more useful for the doctor preflight; this is a behavior change,
  so make it only if the orchestrator agrees, and add a test either way.
- `FormatBytes` near thresholds prints `1024.0 KiB`/`1024.0 MiB`. Cosmetic;
  keep unless told otherwise, since the function mirrors an external tool.
- The file split by platform is no longer meaningful (macOS only); merge the
  space logic into one file, but keep `FormatBytes` in `bytes.go`.
- Avoid formatting through floating point for the `B` branch (already
  integer) and avoid any allocation other than the result string.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/storage/space_test.go` | deleted; covered by `internal/storage/space_contract_test.go` |

It also names 4 test functions that no longer exist, removed with the deleted files or renamed by the rewrite: `TestAvailableBytes_File`, `TestAvailableBytes_NonExistentChild`, `TestAvailableBytes_PermissionDenied`, `TestAvailableBytes_TempDir`.
