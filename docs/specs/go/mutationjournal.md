# Package `internal/components/mutationjournal` — behavior specification

Import path: `github.com/gentleman-programming/gentle-ai/v5/internal/components/mutationjournal`

Directory: `internal/components/mutationjournal` (not `internal/mutationjournal`).

## 1. Purpose

An **in-memory** undo log for one install or sync step. A `Journal` is created
with a list of allowed root directories. Before the step changes a file it
records the file's current bytes and mode (its *before-image*); it then writes
or removes files through the journal, and if a later part of the step fails
the caller asks the journal to put every changed file back. Every operation is
guarded twice:

- **containment**: a path must resolve inside one of the roots and must not
  itself be a symlink;
- **compare-and-swap**: a file is only overwritten, removed or restored when
  its current bytes are the ones the journal expects, so a concurrent edit by
  the user is reported as a conflict instead of being destroyed.

Nothing is persisted: there is no journal file, no lock file and no replay
after a crash. A process that dies between a write and `Restore` leaves the
new files in place. `OwnedFile` is a record shape callers may serialize into
their own manifests; this package never writes it.

Depends on the standard library and `internal/components/filemerge`
(`WriteFileAtomicMode`, `WriteResult`).

### Importers

| Importer file | Identifiers used |
|---|---|
| `internal/components/agentguidance/orchestrator_module_install.go` | `New`, `*Journal` (struct field), `Capture`, `OwnedFile(...).Before` (to ask "did this file exist at capture, and with what bytes"), `WriteWithMode(path, data, 0o644)`, `Remove`, `Restore` |
| `internal/components/agentguidance/orchestrator_module_transaction.go` | `New` |
| `internal/components/reviewassets/install.go` | `New`, `Capture`, `Validate`, `WriteWithMode(…, 0o644)`, `Remove`, `Restore` (joined with the step's own error via `errors.Join`) |
| `internal/components/reviewassets/statusline.go` | `New`, `Validate`, `Capture`, `WriteWithMode` (with `0o755` for a script and a computed mode for settings), `Restore` |
| `internal/components/reviewassets/themes.go` | `New`, `Validate`, `Capture`, `WriteWithMode(…, 0o644)`, `Restore` |

Per identifier: `New` 5 call sites; `Journal` named as a type twice;
`Capture`, `Validate`, `WriteWithMode`, `Remove`, `Restore` are the working
set. `Write` has no non-test caller (it is in `.deadcode-baseline.txt`).
`OwnedFile` (the type) is never named by importers; only the method's
`.Before` field is read.

Typical call order in importers: `Validate` + `Capture` for every path first
(so all before-images exist before anything changes), then `WriteWithMode` /
`Remove`, and on any error `Restore`.

## 2. Exported API

```go
type OwnedFile struct {
	Before    *string `json:"before,omitempty"`
	After     string  `json:"after"`
	AfterHash string  `json:"afterHash"`
	Overlay   bool    `json:"overlay"`
	Adopted   bool    `json:"adopted,omitempty"`
	Mode      uint32  `json:"mode,omitempty"`
}

type Journal struct{ /* unexported state */ }

func New(roots ...string) *Journal

func (j *Journal) Capture(path string) error
func (j *Journal) Validate(path string) error
func (j *Journal) Write(path string, data []byte) (OwnedFile, error)
func (j *Journal) WriteWithMode(path string, data []byte, mode os.FileMode) (OwnedFile, error)
func (j *Journal) Remove(path string) (bool, error)
func (j *Journal) OwnedFile(path, after string, overlay, adopted bool) OwnedFile
func (j *Journal) Restore() error
```

No exported constants or variables. `OwnedFile` must stay comparable with
`==` (tests compare against the zero value) and keep field order and tags.
A zero-value `Journal` is not supported; only `New` constructs one.

### Unexported seam used by the package's tests (must exist, same shape)

```go
var writeFileAtomic = filemerge.WriteFileAtomicMode
// type: func(path string, content []byte, perm fs.FileMode) (filemerge.WriteResult, error)
```

Internal tests replace it to (a) fail a chosen path, (b) perform the real
write and then return an error together with `WriteResult{Changed: true}`,
(c) count calls. **Both** the forward write and the restore write must go
through this variable, exactly one call per file written, and `Restore` must
not call it for an entry that never changed.

### Names declared by test files

Internal package `mutationjournal`: `replaceThenFail`, `sha256Hex`, and the
test names in section 5. Contract tests are in the external package
`mutationjournal_test`.

## 3. Behavior

### 3.1 `New(roots...)`

Returns a journal with no entries that accepts paths under any of `roots`.
The roots slice is copied; later changes to the caller's slice have no
effect. Roots are not checked, created or resolved at construction. With no
roots every path is refused.

### 3.2 `Validate(path)` — containment check

Read-only; never creates anything. Checks, in order:

1. `path == ""` → `empty mutation journal path`.
2. `path` exists and is itself a symlink (not followed) →
   `refuse symlink mutation journal path "<path>"`. This applies even when
   the link points inside a root, and to a root given as a symlink when the
   path *is* that link.
3. Resolve `path`: make it absolute against the working directory; find the
   longest existing ancestor (the path itself if it exists), resolve all
   symlinks in it, and re-append the non-existing remainder lexically. A
   failure other than "does not exist" →
   `resolve absolute path for "<path>": <cause>`.
4. Resolve each root the same way (a root that fails to resolve is skipped).
   The path is accepted when, relative to some resolved root, it is the root
   itself or lies below it. A name that merely starts with two dots
   (`<root>/..dotted`) is inside; `<root>/../x` and a sibling such as
   `<root>-sibling` are outside.
5. Otherwise → `path "<path>" is outside mutation journal roots`.

Consequences (all tested): a path reached through a symlinked ancestor is
judged by where it really lands, so `<root>/link-to-outside/file` is refused
and `<alias-of-root>/file` is accepted; a root spelled through a symlink
accepts the real spelling of its files; non-existing paths and non-existing
roots are compared lexically after resolving what does exist. `<path>` in
messages is the caller's spelling, Go-quoted.

### 3.3 `Capture(path)`

1. `Validate(path)`; return its error.
2. If the journal already has an entry for this exact path string, return
   `nil` and keep the first image (a file changed between two captures keeps
   its first before-image and mode).
3. Read the file (following nothing special; step 1 already excluded a
   symlink at the leaf):
   - does not exist → record "absent" and return `nil`;
   - other read failure (for example a directory) →
     `read before-image "<path>": <cause>`, nothing recorded;
   - success → inspect the file; failure →
     `stat before-image "<path>": <cause>`; otherwise record a private copy of
     the bytes and the permission bits.

A captured entry is not a change: `Restore` ignores entries that were only
captured. Entries are keyed by the path **string as given**; two spellings of
one file are two entries.

### 3.4 `WriteWithMode(path, data, mode)` and `Write(path, data)`

`Write` is `WriteWithMode` with mode `0`.

1. `Capture(path)` (so the first write to a path records its before-image).
   Error → zero `OwnedFile` and that error.
2. **Conflict check against the before-image** (not against anything this
   journal wrote later): re-validate, then
   - before-image "absent" and the path now exists →
     `mutation journal conflict for "<path>": expected path to be absent`
     (or `verify current file "<path>": <cause>` when it cannot be read for
     another reason);
   - before-image present and the file cannot be read →
     `mutation journal conflict for "<path>": read current file: <cause>`;
   - bytes differ → `mutation journal conflict for "<path>": file changed after capture`.
   Any of these returns the zero record; nothing is written.
3. Effective mode: the before-image's permission bits when the file existed;
   otherwise `mode`, or `0600` when `mode` is `0`.
4. Call the write seam (`filemerge.WriteFileAtomicMode` semantics: forced
   mode, identical content and mode is a no-op, missing parents created at
   `0700`).
5. If the write result says the destination **changed** — whether or not an
   error came with it — mark the entry changed and remember a private copy
   of `data` as the expected current content. If it did not change, the
   entry stays unmarked.
6. Write error → zero record and `write "<path>": <cause>` (cause wrapped).
   Otherwise return `OwnedFile(path, string(data), false, false)`.

Observable consequences:

- New file through `Write` → mode `0600`; through
  `WriteWithMode(…, 0o755)` → `0755`. Existing file → its mode is kept
  whatever `mode` says.
- A **second write to the same path through the same journal is refused**
  with a conflict (step 2 compares with the before-image), unless the file
  still equals its before-image. Callers write each path at most once per
  journal. For a path that was absent at capture, a later `Remove` is a
  no-op returning `(false, nil)`.
- Writing bytes identical to the current file is not a change: `Restore`
  will neither rewrite that file nor complain if someone edits it afterwards.
- A write that fails **after** replacing the file is still rolled back by
  `Restore`; a write that fails **without** replacing it is not touched by
  `Restore`.
- The caller may reuse or overwrite `data` after the call.

### 3.5 `Remove(path)`

1. `Capture(path)`; error → `(false, err)`.
2. Before-image "absent" → `(false, nil)`; nothing happens (even if the file
   exists now).
3. Conflict check against the before-image as in 3.4 step 2 → `(false, err)`.
4. Delete the file; failure → `(false, "remove \"<path>\": <cause>")`.
5. Mark the entry changed with expected current state "absent"; return
   `(true, nil)`. Parent directories are never removed.

### 3.6 `OwnedFile(path, after, overlay, adopted)`

Pure; builds a record from the journal's entry for `path`:

| Field | Value |
|---|---|
| `Before` | pointer to a copy of the before-image text when the file existed at capture (an empty file gives a non-nil pointer to `""`); `nil` when it was absent or the path was never captured |
| `After` | `after` |
| `AfterHash` | lowercase hex SHA-256 of `after` |
| `Overlay`, `Adopted` | as given |
| `Mode` | the captured permission bits when the file existed at capture; otherwise `0600` (`384`), regardless of the mode a write requested |

It does not validate the path and never fails: unknown, outside-root and
empty paths give `Before == nil`, `Mode == 0600`.

### 3.7 `Restore()`

Visits entries in ascending byte order of their path strings. Entries that
are not marked changed are skipped. For each changed entry:

1. Conflict check against **what the journal last did**: the bytes it wrote,
   or "absent" after a `Remove` (same messages as 3.4 step 2, including the
   containment check). On conflict the error is collected and the file is
   left exactly as found.
2. Before-image "absent" → delete the file (already gone is fine; other
   failure → `remove "<path>": <cause>` collected).
3. Otherwise write the before-image bytes with the captured mode through the
   write seam (missing parents are recreated); failure →
   `restore "<path>": <cause>` collected.

Returns `nil` when nothing failed, else `errors.Join` of the collected errors
in visiting order (message = one line per failure). A failure never stops the
remaining entries (best effort). Directories created by writes are not
removed.

`Restore` does not clear or update the journal. Calling it a second time
re-checks every changed entry against the pre-restore expectation and reports
a conflict for each one that was restored (and changes nothing). Treat a
journal as single-use.

| Scenario | `Restore` result | Disk |
|---|---|---|
| file `old` (0640) rewritten to `new` | `nil` | `old`, 0640 |
| file created by the journal | `nil` | file removed |
| file removed by the journal | `nil` | recreated with bytes and mode |
| rewritten, then edited by the user | `mutation journal conflict for "<p>": file changed after capture` | user's edit kept |
| created, then deleted by someone | `mutation journal conflict for "<p>": read current file: open <p>: no such file or directory` | still absent |
| removed, then recreated by someone | `mutation journal conflict for "<p>": expected path to be absent` | their file kept |
| captured only, or written with identical bytes | skipped | untouched |

### 3.8 Concurrency and atomicity

A `Journal` has no internal locking and must be used from one goroutine. It
takes no file lock: protection against other processes is the
compare-and-swap check, which has an unavoidable window between the check and
the write/remove. Each individual write is atomic (rename-based, see the
`filemerge` spec); a multi-file step is not atomic, and `Restore` is best
effort.

## 4. Data formats

`OwnedFile` JSON (the only serializable shape; produced by callers, not here):

```json
{"before":"old","after":"new","afterHash":"<64 hex>","overlay":true,"adopted":true,"mode":420}
```

`before` is omitted when the file did not exist; `adopted` and `mode` are
omitted when false/zero; `after`, `afterHash` and `overlay` are always
present. `mode` is the decimal value of the permission bits (`384` = 0600,
`420` = 0644). Zero value: `{"after":"","afterHash":"","overlay":false}`.

There is no on-disk journal, lock file or replay log.

## 5. Test inventory and file placement

Existing internal tests (`package mutationjournal`, use the seam in section 2):

- `journal_test.go`: `TestNewRejectsEmptyRoots`, `TestCaptureBeforeWrite`,
  `TestCaptureNonexistent`, `TestWriteAutoCaptures`, `TestRefusesSymlink`,
  `TestRefusesPathOutsideRoots`, `TestRefusesEmptyPath`,
  `TestRestoreMultipleFilesDeterministic`,
  `TestRestoreAggregatesErrorsWithJoin`, `TestOwnedFileBeforeAfterHash`,
  `TestWriteRejectsChangesAfterCapture`,
  `TestRefusesSymlinkedAncestorOutsideRoot`,
  `TestWriteWithModePreservesExistingMode`,
  `TestWriteWithModeAppliesToNewFile`, `TestHashMatchesSha256`.
- `rollback_after_replacement_test.go`:
  `TestRestoreRollsBackWriteThatFailedAfterReplacement`,
  `TestRestoreRemovesCreatedFileWhenWriteFailedAfterReplacement`,
  `TestWriteWithModeStillReportsTheError`,
  `TestRestoreSkipsEntryWhenWriteFailedWithoutReplacing`.

Added `journal_contract_test.go` (external package, public API only), 14
tests: `OwnedFile` JSON shape; record fields for existing, empty, absent and
unknown paths; first capture wins; containment table; roots copied; modes for
new and existing files; second write conflicts; identical write not restored;
`Remove` outcomes; restore conflicts and their order; restore not repeatable;
restore of an empty file with a missing parent; data slice copied; refusals.

File placement: `.deadcode-baseline.txt` lists
`internal/components/mutationjournal/journal.go	Journal.Write`. Keep the
`Write` method in `journal.go` and add no other unreachable function.

### Untestable today

- `stat before-image` and `verify current file` errors: they need the file to
  change kind or permissions between two consecutive system calls.
- `resolve absolute path for` errors: need an ancestor that cannot be
  inspected for a reason other than absence (for example a permission-denied
  directory component, which is environment dependent).
- Data races under concurrent use (the type is documented single-goroutine).

## 6. Improvement notes

Hazards:

1. **Forward writes are checked against the before-image, restores against
   the last write.** A second forward write to one path therefore always
   conflicts. Goal: check forward operations against the journal's latest
   known state so a step may write a path more than once.
2. **`Restore` is not idempotent** and leaves the journal claiming changes it
   has undone. Goal: after a successful per-entry restore, mark the entry
   unchanged (or clear it), so a retry only revisits failures.
3. **`OwnedFile.Mode` is `0600` for created files** even when the file was
   created with another mode. Goal: report the mode actually applied.
4. **Entries are keyed by spelling**, so two spellings of one file get two
   before-images, the second possibly taken after the first write. Goal: key
   by resolved path.
5. **Check-then-act window** between the conflict check and the
   write/remove. Goal: document it at the call sites or hold a coordination
   lock around a step.
6. **Created parent directories are not rolled back.**
7. The mode of a before-image is taken by a second inspection after reading
   the bytes; a mode change in between is missed (harmless in practice).

Efficiency:

- Every operation re-resolves the path and **every root** (symlink
  resolution walks the filesystem each time). Resolve roots once in `New`, or
  cache per journal.
- A write reads the file up to three times (capture, conflict check, the
  writer's own comparison). One read can serve capture and conflict check on
  first touch.
- `Restore` re-reads each file fully for the conflict check and the writer
  reads it again; acceptable, but the two could share one read.

## Spec gaps found during implementation

- **3.2 step 3, dangling symlink among the ancestors.** The spec says only a
  failure "other than does not exist" is a resolve error, and does not say
  what happens when an existing ancestor is a symlink whose target is missing
  (symlink resolution reports "does not exist" for it too). No test or
  importer pins it. The rewrite refuses such a path with
  `resolve absolute path for "<path>": <cause>` instead of treating the link
  as a free name and comparing the spelling; pinned by
  `containment_test.go` (`TestValidateRefusesDanglingSymlinkAncestor`).
- **3.3 step 3, order of inspection.** The spec describes reading the bytes
  and then inspecting the file. The rewrite opens the file once and takes the
  mode and the bytes from that descriptor (improvement note 7). Error
  prefixes are unchanged; for a directory the failure is still
  `read before-image "<path>": …`, with cause `read <path>: is a directory`.
- **3.4 step 2 / 3.5 step 3, re-validation.** Forward operations validate the
  path once, in the capture step, and skip the conflict read when the same
  call just captured the before-image (efficiency note 2). The observable
  results in the spec's tables are unchanged; `Restore` still validates and
  compares every changed entry.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/components/mutationjournal/journal_test.go` | deleted; covered by `internal/components/mutationjournal/journal_contract_test.go` |
| `internal/components/mutationjournal/rollback_after_replacement_test.go` | deleted; covered by `internal/components/mutationjournal/journal_contract_test.go` |

It also names 19 test functions that no longer exist, removed with the deleted files or renamed by the rewrite: `TestCaptureBeforeWrite`, `TestCaptureNonexistent`, `TestHashMatchesSha256`, `TestNewRejectsEmptyRoots`, `TestOwnedFileBeforeAfterHash`, `TestRefusesEmptyPath`, `TestRefusesPathOutsideRoots`, `TestRefusesSymlink`, `TestRefusesSymlinkedAncestorOutsideRoot`, `TestRestoreAggregatesErrorsWithJoin`, `TestRestoreMultipleFilesDeterministic`, `TestRestoreRemovesCreatedFileWhenWriteFailedAfterReplacement`, `TestRestoreRollsBackWriteThatFailedAfterReplacement`, `TestRestoreSkipsEntryWhenWriteFailedWithoutReplacing`, `TestWriteAutoCaptures`, `TestWriteRejectsChangesAfterCapture`, `TestWriteWithModeAppliesToNewFile`, `TestWriteWithModePreservesExistingMode`, `TestWriteWithModeStillReportsTheError`.
