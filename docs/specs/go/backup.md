# Package `internal/backup` — behavior specification

Import path: `github.com/gentleman-programming/gentle-ai/v5/internal/backup`

Source files today: `manifest.go`, `snapshot.go`, `compression.go`,
`retention.go`, `restore.go`. Package name `backup`.

## 1. Purpose

Before an install, sync, upgrade or uninstall changes configuration files,
the caller takes a **snapshot** of a list of paths. A snapshot is a directory
holding a `manifest.json` (what every path looked like) and, when at least one
regular file was captured, a `snapshot.tar.gz` with the file contents. If the
operation fails, or when the user asks, the snapshot is **restored**: captured
files are written back, and files the operation created at paths recorded as
absent are removed. The package also offers checksum-based detection of a
duplicate snapshot, retention pruning, pinning, a description edit and
deletion.

What the package does **not** do: it does not choose snapshot directory names,
list backups for display, decide which paths to capture, or stamp the
`source`, `description` and `created_by_version` fields. Callers do those
(`internal/cli`, `internal/update/upgrade`, `internal/components/uninstall`,
`internal/app`).

On-disk layout, as callers use it:

```text
<backup root>/                       default ~/.lsh/backups
  <id>/                              one directory per snapshot
    manifest.json                    always
    snapshot.tar.gz                  only when the manifest says compressed
    files/...                        only in legacy uncompressed snapshots
```

Snapshot IDs are directory names chosen by callers: UTC time formatted as
`20060102150405.000000000` (install, sync, uninstall) or
`upgrade-20060102T150405Z` (upgrade). The package only requires a directory.

`manifest.json` has **no schema version field**. Five generations of the
format exist on users' disks (section 4.1); they are told apart by which
members are present, and every one of them must stay restorable.

No lock is taken anywhere, nothing is cached, and no state is kept between
calls apart from two exported function variables (section 2).

Dependencies: standard library and `internal/components/filemerge`
(`WriteFileAtomicMode`, `docs/specs/go/filemerge.md` section 3.3). The package
does **not** import `internal/state`.

### Importers and the identifiers they use

Counts include test files.

| Identifier | Uses | Importing packages |
|---|---|---|
| `Manifest` (type, keyed literals, fields) | 108 | `internal/app`, `cli`, `components/uninstall`, `tui`, `tui/screens`, `update/upgrade` |
| `UserHomeDirFn` (read and reassigned) | 99 | `cli` (tests swap it; `restore_roots.go` calls it) |
| `NewSnapshotter` | 30 | `cli`, `components/uninstall`, `update/upgrade` |
| `BackupSourceInstall` / `Sync` / `Upgrade` / `Uninstall` | 27 / 10 / 6 / 1 | `app`, `cli`, `tui`, `tui/screens`, `update/upgrade`, `components/uninstall` |
| `ManifestFilename` | 18 | `app`, `cli`, `components/uninstall`, `update/upgrade` |
| `BackupRootFn` (read and reassigned) | 11 | `app` (sets it at startup when `LSH_HOME` is in use), `cli` tests |
| `DefaultRetentionCount` | 10 | `cli`, `update/upgrade` |
| `WriteManifest`, `ReadManifest`, `ManifestEntry` | 9 each | `app`, `cli`, `components/uninstall`, `update/upgrade`, `tui` |
| `RestoreService` (zero value and `{Roots: …}`) | 7 | `app`, `cli`, `components/uninstall`, `update/upgrade` |
| `Manifest.DisplayLabel` | 6 | `app`, `cli`, `tui/screens` |
| `Prune` | 3 | `cli`, `update/upgrade` |
| `BackupSource` (type), `TogglePin`, `DeleteBackup` | 2 each | `cli`, `tui`, `app` |
| `Snapshotter` (type, as a struct field), `RenameBackup`, `DuplicateManifest`, `ComputeChecksum` | 1 each | `cli`, `app` |
| `PathKind` and its constants, `ArchiveFilename`, `ArchiveEntry`, `CreateArchive`, `ExtractArchive`, `BackupSource.Label` | 0 | none outside the package |

How importers depend on behavior beyond signatures:

- The usual sequence is: `ComputeChecksum(paths)` → `DuplicateManifest(root, sum)`
  (skip the snapshot when it reports a match) → `NewSnapshotter().Create(dir, paths)`
  → set `Source`, `Description`, `CreatedByVersion` on the returned value →
  `WriteManifest(dir/manifest.json, m)` again → later `Prune(root, 5)`.
  `Create` therefore must return the manifest it wrote, with `RootDir` set.
- `components/uninstall` declares an interface with the method
  `Create(snapshotDir string, paths []string) (backup.Manifest, error)` and
  stores `backup.NewSnapshotter()` in it; `cli` stores a `Snapshotter` by
  value. Callers invoke `backup.RestoreService{}.Restore(m)` on a composite
  literal. All methods must keep **value receivers**.
- `internal/cli` tests match the restore refusal text
  `restore failed: manifest entry has invalid OriginalPath "<p>": must be an absolute path under an allowed root (<home>)`
  exactly, and other tests match the substring `invalid OriginalPath`.
- `internal/app` replaces `BackupRootFn` with a function returning
  `state.BackupsDir("")` when `LSH_HOME` is set. Tests replace both variables
  and restore them. Both must stay exported, assignable package variables of
  type `func() (string, error)`.
- Callers list backups themselves by reading
  `<root>/<dir>/manifest.json` with `ReadManifest`.

## 2. Exported API

```go
type BackupSource string
const (
	BackupSourceInstall   BackupSource = "install"
	BackupSourceSync      BackupSource = "sync"
	BackupSourceUpgrade   BackupSource = "upgrade"
	BackupSourceUninstall BackupSource = "uninstall"
)
func (s BackupSource) Label() string

type PathKind string
const (
	PathKindUnknown          PathKind = ""
	PathKindRegularFile      PathKind = "regular"
	PathKindDirectory        PathKind = "directory"
	PathKindSymlinkDirectory PathKind = "symlink_directory"
)

type ManifestEntry struct {
	OriginalPath string   `json:"original_path"`
	SnapshotPath string   `json:"snapshot_path"`
	Existed      bool     `json:"existed"`
	Mode         uint32   `json:"mode,omitempty"`
	Kind         PathKind `json:"kind,omitempty"`
	LinkTarget   string   `json:"link_target,omitempty"`
}

type Manifest struct {
	ID               string          `json:"id"`
	CreatedAt        time.Time       `json:"created_at"`
	RootDir          string          `json:"root_dir"`
	Entries          []ManifestEntry `json:"entries"`
	Source           BackupSource    `json:"source,omitempty"`
	Description      string          `json:"description,omitempty"`
	FileCount        int             `json:"file_count,omitempty"`
	CreatedByVersion string          `json:"created_by_version,omitempty"`
	Pinned           bool            `json:"pinned,omitempty"`
	Compressed       bool            `json:"compressed,omitempty"`
	Checksum         string          `json:"checksum,omitempty"`
}
func (m Manifest) DisplayLabel() string

const ManifestFilename = "manifest.json"
const ArchiveFilename = "snapshot.tar.gz"
const DefaultRetentionCount = 5

func WriteManifest(path string, manifest Manifest) error
func ReadManifest(path string) (Manifest, error)

var BackupRootFn func() (string, error)   // default: <os.UserHomeDir()>/.lsh/backups
var UserHomeDirFn func() (string, error)  // default: os.UserHomeDir

func DeleteBackup(manifest Manifest) error
func RenameBackup(manifest Manifest, newDescription string) error
func TogglePin(manifest Manifest) error

type Snapshotter struct{ /* unexported clock, see below */ }
func NewSnapshotter() Snapshotter
func (s Snapshotter) Create(snapshotDir string, paths []string) (Manifest, error)

type ArchiveEntry struct {
	RelPath    string
	SourcePath string
	Mode       os.FileMode
}
func CreateArchive(archivePath string, entries []ArchiveEntry) error
func ExtractArchive(archivePath string, destDir string) ([]ArchiveEntry, error)

func ComputeChecksum(paths []string) (string, error)
func DuplicateManifest(backupDir string, newChecksum string) (Manifest, bool, error)
func Prune(backupDir string, retentionCount int) ([]string, error)

type RestoreService struct {
	Roots []string
}
func (s RestoreService) Restore(manifest Manifest) error
```

`ManifestFilename`, `ArchiveFilename` and `DefaultRetentionCount` are untyped
constants. Struct field order, names and tags must not change (callers use
keyed literals and `reflect.DeepEqual`; the tags are the disk format).

### Unexported identifiers the package's own tests use (must exist, same shape)

| Identifier | Shape | Used by |
|---|---|---|
| `Snapshotter.now` | struct field of type `func() time.Time`; tests build `Snapshotter{now: func() time.Time { … }}` | `restore_test.go`, `snapshot_dir_fsync_test.go` |
| `isPathUnderRoot` | `func(path, root string) bool` with the meaning in 3.9 | `restore_test.go` |

A zero-value `Snapshotter` has no clock; calling `Create` on it panics today.
`NewSnapshotter` is the supported constructor.

### Names declared by test files (do not reuse in non-test code)

In `package backup` (internal tests): `writeBlockedTargets`, `assertFileBytes`,
`openAndListTar`, `checkExtractedContent`, `makeTestBackup`, `makeBackupAt`,
`overrideHomeForBackup`, **`newSnapshotter`** (a test helper; production code
must not declare a function of that name), and the `Test…` names in section 5.

In `package backup_test` (external; listed so new test files avoid them):
`updateBackupGolden`, `updateBackupFixtures`, `compatDir`, `homeToken`,
`fixtureFiles`, `isolate`, `backupsRoot`, `writeFile`, `fixtureNames`,
`indentBytes`, `renderError`, `normalize`, `renderManifest`, `renderTree`,
`renderArchive`, `renderManifestFixtures`, `materializeBackup`,
`simulateInstall`, `renderBackupFixtures`, `buildSourceTree`,
`regularSources`, `listBackupRoot`, `renderRoundTrip`, `manifestsEqual`,
`scrubManifestBytes`, `readFile`, `permOf`, `exists`, `wantErr`,
`wantErrPrefix`, `writeTarGz`, `stampedBackup`, `day`, `jsonEscape`.

## 3. Behavior

Error strings below are exact unless marked as a prefix; `<cause>` is the
wrapped underlying error (`%w`), reachable with `errors.Is` / `errors.As`.
Paths in messages are quoted with `%q`.

### 3.1 Labels

`BackupSource.Label()` returns the source's own string for the four known
values and `unknown source` for anything else, including the empty string.

`Manifest.DisplayLabel()` builds, in this order:

1. `<source label> — <time>` where the separator is space, U+2014 EM DASH,
   space, and `<time>` is `CreatedAt` converted to the **local time zone** and
   formatted `2006-01-02 15:04`;
2. ` (<n> files)` appended when `FileCount > 0` (the word is always `files`,
   also for 1; zero and negative counts add nothing);
3. `[pinned] ` prefixed when `Pinned`.

`Description` is not part of the label.

### 3.2 `WriteManifest(path, manifest)` and `ReadManifest(path)`

`WriteManifest`:

1. Create the parent directory of `path` with missing ancestors, mode `0755`
   before umask. Failure → `create manifest directory "<path>": <cause>` (the
   message quotes the manifest path, not the directory).
2. Serialize the manifest as in section 4.1 (two-space indentation, trailing
   newline). Failure → `marshal manifest: <cause>` (unreachable in practice).
3. Write the bytes with a plain create-or-truncate write, mode `0644` before
   umask for a new file. Failure → `write manifest "<path>": <cause>`.

This is **not** an atomic replace: an existing file is truncated and rewritten
in place (same inode, existing mode kept), a symlink at `path` is followed,
and a crash mid-write can leave a truncated manifest. Nothing is synced.

`ReadManifest`:

- Read failure → zero manifest and `read manifest "<path>": <cause>` (a
  missing file satisfies `errors.Is(err, fs.ErrNotExist)`).
- Decode failure → zero manifest and `unmarshal manifest "<path>": <cause>`.
- Decoding follows Go's `encoding/json` rules for the struct in section 2:
  unknown members ignored at every level, member names matched
  case-insensitively, the last duplicate member wins, `null` leaves the zero
  value. **Nothing is validated**: any `source` or `kind` string is kept, a
  negative `file_count` is kept, an empty object and the document `null` both
  load as the zero manifest, `id` is not compared with the directory name and
  `root_dir` is not compared with the file's location.
- `mode` must be a JSON integer in `0 … 4294967295`; a negative or larger
  number is a decode error. `created_at` must be an RFC 3339 string.
- Trailing content after the object is a decode error.

### 3.3 Where the roots come from

- `BackupRootFn` initially returns `<home>/.lsh/backups`, where `<home>` is
  `os.UserHomeDir()` (the `HOME` variable); a home lookup failure is returned
  as `resolve home directory: <cause>`. The package itself never reads
  `LSH_HOME`.
- `UserHomeDirFn` is initially `os.UserHomeDir`.
- Both are read each time they are needed; reassigning them takes effect on
  the next call. They are process-wide and not synchronized.

**Backup-root containment** (used by `DeleteBackup` for `RootDir` and by
plain restores for `SnapshotPath`). A path is inside the backup root when:

1. `BackupRootFn()` succeeds;
2. the lexically cleaned path starts with the cleaned root followed by a
   separator (so the root itself, a sibling such as `<root>-evil`, any path
   that climbs out with `..`, and every relative path are outside);
3. and, **if the path can be resolved through symlinks** (it exists), its
   resolved form starts with the resolved root plus a separator (the root is
   used unresolved if it cannot be resolved). A path that does not exist, or
   whose final link dangles, passes on the lexical check alone.

Comparison is by bytes (case-sensitive).

### 3.4 `DeleteBackup`, `RenameBackup`, `TogglePin`

All three take the manifest **by value** and never change the caller's copy.

`DeleteBackup(m)`:

- `m.RootDir == ""` → `backup has no root directory`.
- `BackupRootFn` fails → `validate backup root dir: <cause>`.
- `RootDir` is not inside the backup root (3.3) →
  `backup RootDir "<RootDir>" is outside the expected backup directory — refusing to delete`
  (em dash; the value is quoted as given, not cleaned). Nothing is removed.
- Otherwise remove `RootDir` recursively and return that operation's error
  unchanged. A directory that is already gone is success.

`RenameBackup(m, newDescription)` and `TogglePin(m)`:

- `m.RootDir == ""` → `backup has no root directory`.
- Otherwise copy the given manifest, set `Description` to the new text
  (rename) or invert `Pinned` (toggle), and call
  `WriteManifest(<RootDir>/manifest.json, copy)`, returning its error.
- The manifest on disk is **not read first**: the file ends up with exactly
  the fields of the value passed in. A caller holding a stale value overwrites
  newer changes, and toggling twice with the same stale value writes the same
  result twice.
- `RootDir` is **not** checked against the backup root, and a missing
  directory is created.
- An unpinned result omits the `pinned` member.

### 3.5 `Snapshotter.Create(snapshotDir, paths)`

`NewSnapshotter()` returns a snapshotter whose clock is `time.Now`.

Steps:

1. Create `snapshotDir` with missing ancestors, mode `0755` before umask.
   Failure → `create snapshot directory "<snapshotDir>": <cause>`. An existing
   directory is reused; files already in it are left alone.
2. Start a manifest with `ID` = the last path element of `snapshotDir`
   (`filepath.Base`, so a trailing separator is ignored), `CreatedAt` = the
   clock's current time converted to UTC, `RootDir` = `snapshotDir` **exactly
   as passed** (not cleaned, not made absolute), and an empty non-nil
   `Entries`.
3. Classify every path, **in the order given, duplicates included**, into one
   entry each (table below). `OriginalPath` is always the lexically cleaned
   path (an empty string becomes `.`; a relative path stays relative).
4. `FileCount` = the number of entries that have archive content. If there is
   at least one, write `<snapshotDir>/snapshot.tar.gz` with those files in
   entry order (3.6) and set `Compressed = true`; failure →
   `create archive "<archive path>": <cause>`. If there is none, **no archive
   is written** and `Compressed = false` (an archive left in the directory by
   an earlier run is not removed).
5. `Checksum`: when no file was archived, the constant
   `e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855` (the
   SHA-256 of zero bytes). Otherwise `ComputeChecksum` over the cleaned source
   paths of the archived entries (duplicates included); if that fails, the
   failure is logged as `backup: compute checksum: <error>` through the
   standard `log` package and the checksum is left empty, the snapshot still
   succeeds.
6. Write `<snapshotDir>/manifest.json` with `WriteManifest` (its error is
   returned unchanged) and return the manifest.

`Source`, `Description`, `CreatedByVersion` and `Pinned` are left at their
zero values. On any error the returned manifest is the zero value, and
whatever was already created (the directory, possibly a partial archive)
stays on disk **without a manifest**.

Classification of one path (inspected without following a final symlink):

| What is at the path | `Existed` | `Kind` | `Mode` | `SnapshotPath` | `LinkTarget` | Archived |
|---|---|---|---|---|---|---|
| nothing | false | `regular` | 0 | empty | empty | no |
| nothing can be there because an ancestor is a regular file (`ENOTDIR`) | false | `regular` | 0 | empty | empty | no |
| regular file | true | `regular` | the file's mode (see below) | `files/<path>` | empty | yes |
| directory (empty or not) | true | `directory` | the directory's mode, including the directory type bit | empty | empty | no |
| symlink whose target resolves to a directory | true | `symlink_directory` | the link's own permission bits | empty | the link text exactly as stored | no |
| symlink whose target resolves to a regular file | true | `regular` | the **target's** mode | `files/<link path>` | empty | yes, the target's content under the link's path |
| symlink that cannot be resolved (dangling) | false | empty | 0 | empty | empty | no |
| symlink to anything else, socket, FIFO, device | false | empty | 0 | empty | empty | no |
| the path cannot be inspected for another reason (for example a parent directory without search permission) | — | — | — | — | — | `Create` fails with `lstat source path "<path>": <cause>`; a failing link read gives `read symlink "<path>": <cause>` |

Details:

- **A directory is recorded, not captured.** Its contents are not walked; only
  paths the caller listed are snapshotted.
- **`Mode` is the numeric value of Go's `io/fs.FileMode`**, not the Unix
  `st_mode`. For a regular file that is the nine permission bits plus Go's
  own bit positions for setuid (`1<<23`), setgid (`1<<22`) and sticky
  (`1<<20`). For a directory it includes `fs.ModeDir` (`1<<31`): a `0755`
  directory is written as `2147484141`.
- **Archive member name**: `files/` followed by the cleaned path without its
  leading separator, with forward slashes (`/Users/a/.claude/x.json` →
  `files/Users/a/.claude/x.json`; a relative `rel/f` → `files/rel/f`).
- The mode stored in the archive header is the same value as `Mode`.
- A file that can be inspected but not read fails in step 4 with
  `create archive "<archive>": read source file "<path>": <cause>`.

### 3.6 `CreateArchive(archivePath, entries)`

1. Create the parent directory of `archivePath` (`0755` before umask) →
   `create archive directory "<dir>": <cause>`.
2. Create or truncate the archive file (mode `0644` before umask) →
   `create archive file "<archivePath>": <cause>`.
3. For each entry in order: read the whole source file into memory →
   `read source file "<SourcePath>": <cause>`; write a tar header
   (`write tar header for "<RelPath>": <cause>`) and the content
   (`write tar content for "<RelPath>": <cause>`).
4. Finish the tar stream (`close tar writer: <cause>`) and the gzip stream
   (`close gzip writer: <cause>`).

Format (section 4.2): a gzip stream with default compression and an empty
header (no name, no comment, zero modification time) around a tar stream of
regular-file members only. Each member has type "regular file", the name
`RelPath` with forward slashes, the mode `int64(entry.Mode)`, the content
size, and every other header field zero or empty (no owner, no modification
time). No directory members are written. An empty entry list yields a valid
archive with no members.

The file is written in place, not atomically, and is not synced. After an
error the partially written archive file is left on disk. The archive bytes
are deterministic for a given Go toolchain but are not a contract; the member
list is.

### 3.7 `ExtractArchive(archivePath, destDir)`

- Cannot open → `open archive "<archivePath>": <cause>` (missing file
  satisfies `errors.Is(err, fs.ErrNotExist)`).
- Not a gzip stream (including a zero-byte file) →
  `create gzip reader for "<archivePath>": <cause>`.
- A tar member cannot be read → `read tar entry: <cause>`.

For each member in archive order:

1. Members that are not regular files (directories, symlinks, hard links,
   devices, …) are skipped silently. The legacy "regular" type flag (a NUL
   byte) counts as a regular file.
2. The destination is `destDir` joined with the member name. If the cleaned
   destination is not strictly inside the cleaned `destDir`, fail with
   `archive entry "<name>" escapes destination directory`. This catches
   `../x`, `a/../../x`, and also names that resolve to `destDir` itself (`.`,
   `a/..`). A member name that is absolute is **not** an error: the join
   places it inside `destDir` (`/abs.txt` → `<destDir>/abs.txt`).
   (The source also has a second message,
   `archive entry "<name>" resolves to destination directory itself`; the
   first check always fires before it, so it is unreachable.)
3. Create the destination's parent directories (`0755` before umask) →
   `create directories for "<dest>": <cause>`.
4. Create or truncate the destination with the permission bits of the header
   mode, subject to umask, and copy the content →
   `create extracted file "<dest>": <cause>`,
   `write extracted file "<dest>": <cause>`,
   `close extracted file "<dest>": <cause>`. An existing destination file is
   overwritten in place and keeps its own mode; a symlink already at the
   destination would be followed.
5. Record `{RelPath: <member name as stored>, SourcePath: <dest>, Mode: os.FileMode(<header mode>)}`.

The result lists the extracted members in archive order; it is nil for an
archive without regular members, and in that case `destDir` is not created.
On any error the result is nil, extraction stops at the failing member, and
members extracted before it stay on disk. A repeated member name overwrites
the earlier file and is listed twice.

### 3.8 `ComputeChecksum`, `DuplicateManifest`, `Prune`

`ComputeChecksum(paths)`:

1. For each path, in the order given, inspect it **following symlinks**:
   - does not exist (including a dangling symlink) → skipped;
   - any other inspection failure → `stat "<path>": <cause>` (this includes a
     path below a regular file, which is "not a directory", not "not exist");
   - not a regular file (directory, socket, …) → skipped;
   - otherwise read the content → on failure `read "<path>": <cause>`.
2. No regular file found → `("", nil)`.
3. Sort the found files by path in ascending byte order. Build the text made
   of one line per file, `<path>:<lowercase hex SHA-256 of its content>`
   followed by `\n`. The result is the lowercase hex SHA-256 of that text.

Paths are used exactly as given (not cleaned, not made absolute), a path
listed twice contributes two lines, and a symlink to a file is hashed under
the link's path. Because the absolute paths are part of the text, the same
files under another home directory give another checksum.

`DuplicateManifest(backupDir, newChecksum)`:

- `newChecksum == ""` → `(zero, false, nil)` without touching the disk.
- Collect the backups in `backupDir` (rule below). A read failure →
  `list backup dir "<backupDir>": <cause>`; a missing directory is not an
  error and means "no backups".
- None → `(zero, false, nil)`.
- Pick the backup with the latest `CreatedAt`. Among equal times the first in
  directory-name order wins. Pinned backups take part like any other.
- If its checksum is non-empty and equal to `newChecksum` → `(that manifest, true, nil)`;
  otherwise `(zero, false, nil)`. Only the single most recent backup is ever
  compared.

**Which directories count as backups** (shared by `DuplicateManifest` and
`Prune`): the immediate children of `backupDir` that are real directories
(files and symlinks, even symlinks to directories, are ignored) and whose
`manifest.json` loads with `ReadManifest`. Children are visited in name
order. A directory without a manifest or with an unreadable or undecodable
one is skipped silently: it is never counted, never returned and **never
pruned**.

`Prune(backupDir, retentionCount)`:

1. `retentionCount <= 0` → `(nil, nil)` immediately (unlimited retention).
2. Collect the backups (errors as above; a missing directory → `(nil, nil)`).
3. Order them newest first by `CreatedAt`. The order among equal times is
   unspecified.
4. Set pinned backups aside. They are never deleted and do not count.
5. If the number of unpinned backups is at most `retentionCount` → `(nil, nil)`.
6. Otherwise, for each unpinned backup after the first `retentionCount`, from
   newer to older, call `DeleteBackup` with its manifest. On success append
   the manifest's **`ID`** (not the directory name) to the result. On failure
   log `backup: prune: failed to delete "<RootDir>": <error>` through the
   standard `log` package and continue.
7. Return the IDs of the deleted backups (nil when none was deleted) and a
   nil error.

Consequences that follow from deleting through the manifest's `RootDir`:

- The directory removed is the one named by the manifest's `root_dir`, not
  the directory the manifest was found in.
- A backup whose `root_dir` is empty or outside `BackupRootFn()` cannot be
  deleted: it is skipped with a log line on every prune, forever, while still
  occupying a place in the ordering.
- If `backupDir` is not the directory `BackupRootFn()` returns, nothing is
  ever deleted and the result is `(nil, nil)`.

### 3.9 `RestoreService.Restore(manifest)`

**Allowed roots.** If `Roots` is non-empty it is used as given (no cleaning,
no validation, the home directory is *not* added). Otherwise the single root
is `UserHomeDirFn()`; if that fails → `resolve restore roots: <cause>`.

**Root containment** (`isPathUnderRoot(path, root)`). A path is under a root
when all of these hold:

1. the cleaned root is not empty and not `.`;
2. the cleaned path starts with the cleaned root plus a separator (the root
   itself is not under the root; a root of `/` contains nothing; relative
   roots only match relative paths with that prefix, which the absolute-path
   requirement below then rejects);
3. after resolving symlinks, the path is still under the resolved root:
   - the root is resolved if it can be, else used as cleaned;
   - if the path exists, resolve the path itself (so an **existing symlink at
     the path** counts as wherever it points);
   - if it does not exist, find its nearest existing ancestor, not going
     above the root, resolve that, and re-attach the remaining tail;
   - if nothing on the way can be resolved (for example the root itself does
     not exist, or the path is a dangling symlink), the cleaned path is used
     as is;
   - the result must start with the resolved root plus a separator.

A path is acceptable when it is under at least one allowed root.

**Procedure.**

1. Resolve the allowed roots (error above).
2. If `manifest.Compressed`: create a private temporary directory (pattern
   `lsh-restore-*` under the system temp directory, `TMPDIR`) →
   `create temp restore dir: <cause>`; extract
   `<manifest.RootDir>/snapshot.tar.gz` into it (3.7) →
   `extract archive "<archive path>": <cause>`. The temporary directory is
   removed before `Restore` returns, on success and on failure. The archive
   is required even when no entry needs content from it, and it is extracted
   completely before any entry is examined. `RootDir` is **not** checked
   against the backup root here.
3. Process the entries **in manifest order**. The first error is returned and
   the restore stops; entries already processed are **not** undone, and later
   entries are not touched.

For each entry:

a. `OriginalPath` must be an absolute path and acceptable under the roots,
   else
   `manifest entry has invalid OriginalPath "<path>": must be an absolute path under an allowed root (<roots joined with ", ">)`.
   This applies to every entry, including ones that would only be left alone.

b. `Existed` and `Kind == "directory"`: make sure the directory exists,
   creating it and any missing parents with the permission bits of `Mode`
   (before umask; the same bits are used for created parents). An existing
   directory is left exactly as it is: mode and contents are not restored.
   Failure (for example a regular file stands there) →
   `ensure pre-existing directory "<path>": <cause>`.

c. `Existed` and `Kind == "symlink_directory"`:
   - Nothing at the path: check `LinkTarget`, failing with
     `manifest entry "<path>" has unsafe LinkTarget "<target>": <reason>`
     where `<reason>` is `empty target`; or
     `absolute targets are not allowed` (absolute, or starting with `/` or a
     backslash); or `target "<target>" resolved to "<joined>" is outside allowed roots`
     when the target joined to the link's directory and cleaned is not
     acceptable under the roots. A target that does not exist yet but lies
     inside a root is fine. Then create the link's parent directories (`0755`
     before umask; `create parent directory for symlink "<path>": <cause>`)
     and create the symlink with exactly the recorded text
     (`restore symlink "<path>" -> "<target>": <cause>`).
   - Something is there but it is not a symlink →
     `manifest entry "<path>" declares symlink-directory but on-disk node is <mode> — refusing to clobber a non-symlink with a symlink`
     (`<mode>` is Go's textual file mode such as `drwxr-xr-x`; em dash).
   - A symlink is there with a different text →
     `manifest entry "<path>" declares LinkTarget "<recorded>" but on-disk symlink points at "<actual>" — refusing to redirect`.
   - A symlink is there with the recorded text → nothing to do.
   - Other inspection failures → `stat pre-existing symlink "<path>": <cause>`,
     `readlink pre-existing symlink "<path>": <cause>`.
   - Because of step a, an existing symlink that points outside the roots is
     already refused there with the `invalid OriginalPath` message.
   - The recorded `Mode` is not applied to links.

d. `Existed` with any other `Kind` (empty, `regular`, or an unknown string):
   restore a regular file.
   - Compressed manifest: `SnapshotPath` must be relative, else
     `manifest entry "<original>" has absolute SnapshotPath "<snapshot>", expected relative`;
     the content is read from the temporary directory joined with it.
   - Uncompressed manifest: `SnapshotPath` must be inside the backup root
     (3.3), else
     `manifest entry has invalid SnapshotPath "<snapshot>": must be under the backup root directory`
     (also when `BackupRootFn` fails, and for an empty or relative value).
   - Read the snapshot content → `read snapshot file "<file>": <cause>`
     (for compressed manifests `<file>` is inside the temporary directory).
   - Create the destination's parent directories (`0755` before umask) →
     `create restore directory for "<original>": <cause>`.
   - Write the content with `filemerge.WriteFileAtomicMode(original, content, os.FileMode(Mode))`
     → `restore path "<original>": <cause>`. That writer replaces the file by
     rename, forces the permission bits of the recorded mode (a recorded mode
     of 0 gives `0600`), only fixes the mode when the bytes already match,
     and **refuses a destination that is a symlink**
     (`…: read existing file "<p>": refusing to read symlink "<p>"`).

e. Not `Existed`:
   - `Kind == "regular"`: remove whatever is at the path with a
     non-recursive remove. "Already absent" and "an ancestor is a regular
     file" are success. Other failures → `remove path "<path>": <cause>`.
     The remove deletes a file, **an empty directory**, or **a symlink
     itself** (never its target); a non-empty directory is an error.
     Parent directories the installer created are left behind.
   - Any other `Kind` (empty, `directory`, `symlink_directory`, unknown):
     nothing is done. In particular a legacy entry without `kind` is never
     deleted.

`Restore` never modifies the manifest, the archive or anything else in the
backup directory, and can be repeated.

Summary of what a restore does per entry:

| `existed` | `kind` | Action |
|---|---|---|
| true | `directory` | ensure the directory exists |
| true | `symlink_directory` | recreate if missing, verify if present |
| true | `regular`, empty, anything else | write the file content and mode |
| false | `regular` | remove the path |
| false | empty, anything else | leave alone |

### 3.10 Concurrency, time and logging

- No locks. Two processes snapshotting into different directories do not
  interact; pruning while another process restores can remove the backup
  being read.
- The only clock read is `CreatedAt` in `Create`, through the snapshotter's
  clock. `DisplayLabel` uses the process's local time zone.
- Log lines (standard `log` package): the checksum failure in `Create` and
  the per-backup failure in `Prune`.

## 4. Data formats

### 4.1 `manifest.json`

One JSON object, UTF-8, two-space indentation, `\n` line ends, one trailing
newline, written by Go's standard encoder (members in the order below; `<`,
`>`, `&`, U+2028 and U+2029 inside strings written as six-character unicode
escapes).

Top level:

| # | Member | JSON type | Written when |
|---|---|---|---|
| 1 | `id` | string | always |
| 2 | `created_at` | RFC 3339 string, up to nine fractional digits, trailing zeros dropped, offset kept (`Create` writes UTC, suffix `Z`) | always |
| 3 | `root_dir` | string | always |
| 4 | `entries` | array of entry objects; `null` for a nil slice, `[]` for an empty one | always |
| 5 | `source` | string | non-empty |
| 6 | `description` | string | non-empty |
| 7 | `file_count` | integer | non-zero |
| 8 | `created_by_version` | string | non-empty |
| 9 | `pinned` | boolean | true |
| 10 | `compressed` | boolean | true |
| 11 | `checksum` | string (64 hex digits) | non-empty |

Entry object:

| # | Member | JSON type | Written when |
|---|---|---|---|
| 1 | `original_path` | string | always |
| 2 | `snapshot_path` | string | always (empty string when there is no content) |
| 3 | `existed` | boolean | always |
| 4 | `mode` | unsigned 32-bit integer (see 3.5 for its meaning) | non-zero |
| 5 | `kind` | string: `regular`, `directory`, `symlink_directory` | non-empty |
| 6 | `link_target` | string | non-empty |

#### Generations

The format grew by adding optional members. No field says which generation a
file is; the reader treats them all the same way and the differences show up
only in restore behavior.

| Gen | Added | How to recognise it | Restore behavior that differs |
|---|---|---|---|
| 1 | — | only `id`, `created_at`, `root_dir`, `entries`; `snapshot_path` is an **absolute** path under `<root_dir>/files/…` | uncompressed path: content read from the snapshot path, which must be inside the backup root; entries with `existed: false` are **left alone** (no `kind`) |
| 2 | `source`, `description` | as 1 plus those | same as 1 |
| 3 | `file_count`, `created_by_version` | as 2 plus those | same as 1 |
| 4 | `compressed`, `checksum`, `pinned`; `snapshot_path` becomes **relative** (`files/…`, a member name of `snapshot.tar.gz`) | `compressed: true`, entries without `kind` | compressed path; entries with `existed: false` still left alone |
| 5 (current) | entry members `kind`, `link_target`; directory and directory-symlink entries; absent paths recorded as `kind: "regular"` | entries carry `kind` | absent `regular` entries are removed; directories and directory symlinks are ensured |

`docs/rollback.md` dates the switch to compressed archives at upstream v1.16;
the other boundaries are known only by the order in which the members were
added. A current-generation snapshot with no regular files is written
without `compressed` (and without an archive), so `compressed` absent does
not by itself mean generation 1 to 3.

Generation 1 (`testdata/compat/manifests/v1_plain.json`):

```json
{
  "id": "20260322150405.000000000",
  "created_at": "2026-03-22T15:04:05.123456789Z",
  "root_dir": "/Users/fixture/.lsh/backups/20260322150405.000000000",
  "entries": [
    {
      "original_path": "/Users/fixture/.claude/CLAUDE.md",
      "snapshot_path": "/Users/fixture/.lsh/backups/20260322150405.000000000/files/Users/fixture/.claude/CLAUDE.md",
      "existed": true,
      "mode": 420
    },
    {
      "original_path": "/Users/fixture/.claude/settings.json",
      "snapshot_path": "",
      "existed": false
    }
  ]
}
```

Generation 2 adds, after `entries`:

```json
  "source": "install",
  "description": "pre-install snapshot"
```

Generation 3 adds:

```json
  "file_count": 1,
  "created_by_version": "1.12.0"
```

Generation 4 (`v4_compressed_checksum_pinned.json`):

```json
{
  "id": "20260601090000.000000000",
  "created_at": "2026-06-01T09:00:00Z",
  "root_dir": "/Users/fixture/.lsh/backups/20260601090000.000000000",
  "entries": [
    {
      "original_path": "/Users/fixture/.claude/CLAUDE.md",
      "snapshot_path": "files/Users/fixture/.claude/CLAUDE.md",
      "existed": true,
      "mode": 420
    },
    {
      "original_path": "/Users/fixture/.claude/settings.json",
      "snapshot_path": "",
      "existed": false
    }
  ],
  "source": "sync",
  "description": "pre-sync snapshot",
  "file_count": 1,
  "created_by_version": "1.16.0",
  "pinned": true,
  "compressed": true,
  "checksum": "5f70bf18a086007016e948b04aed3b82103a36bea41755b6cddfaf10ace3c6ef"
}
```

Generation 5, every entry kind (`current_compressed.json`, shortened to one
entry per kind; `/Users/fixture` stands for the home directory):

```json
{
  "id": "current_compressed",
  "created_at": "2026-08-12T09:30:00.123456789Z",
  "root_dir": "/Users/fixture/.lsh/backups/current_compressed",
  "entries": [
    {
      "original_path": "/Users/fixture/.claude/settings.json",
      "snapshot_path": "files/fixture-home/.claude/settings.json",
      "existed": true,
      "mode": 384,
      "kind": "regular"
    },
    {
      "original_path": "/Users/fixture/.claude/rules",
      "snapshot_path": "",
      "existed": true,
      "mode": 2147484141,
      "kind": "directory"
    },
    {
      "original_path": "/Users/fixture/.claude/link-to-dir",
      "snapshot_path": "",
      "existed": true,
      "mode": 493,
      "kind": "symlink_directory",
      "link_target": "skills"
    },
    {
      "original_path": "/Users/fixture/.claude/dangling",
      "snapshot_path": "",
      "existed": false
    },
    {
      "original_path": "/Users/fixture/.claude/new-file.json",
      "snapshot_path": "",
      "existed": false,
      "kind": "regular"
    }
  ],
  "source": "sync",
  "description": "pre-sync snapshot",
  "file_count": 5,
  "created_by_version": "5.1.0",
  "compressed": true,
  "checksum": "81b41bf646419a0954543b3fd048d2f00c4951debb360f626cdbcdad89734e0b"
}
```

In real snapshots `snapshot_path` is `files/` plus the original absolute path
without its leading slash; the fixtures use the fixed folder `fixture-home`
so they do not embed a machine path. What `Create` writes before the caller
adds `source`, `description` and `created_by_version` is the same without
those three members.

A snapshot of no paths (`current_empty.json`):

```json
{
  "id": "current_empty",
  "created_at": "2026-08-12T09:30:00.123456789Z",
  "root_dir": "/Users/fixture/.lsh/backups/current_empty",
  "entries": [],
  "checksum": "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
}
```

### 4.2 `snapshot.tar.gz`

- gzip (RFC 1952) with an empty header: no file name, no comment, zero
  modification time; default compression level.
- Inside, a tar stream holding only regular-file members, in the order of the
  manifest entries that have content. Member names are the entries'
  `snapshot_path` values (forward slashes, `files/` prefix). Each member
  carries its mode and size; owner IDs and names, modification time and all
  other header fields are zero or empty. There are no directory members.
- The reader accepts any tar/gzip that Go's `archive/tar` and `compress/gzip`
  read, ignores non-regular members, and requires member names that stay
  inside the extraction directory.

### 4.3 Legacy `files/` tree

Generations 1 to 3 store each captured file as a plain copy at the entry's
absolute `snapshot_path`, by convention
`<root_dir>/files/<original path without leading slash>`. The restore reads
whatever file the manifest names, provided it is inside the backup root; the
`files/` convention itself is not enforced.

## 5. Test inventory and file placement

All new tests use `isolate`: `HOME` and `TMPDIR` point into `t.TempDir()`,
`LSH_HOME` is cleared, the umask is fixed at `022` for the test, and the
helper asserts that `BackupRootFn()` and `UserHomeDirFn()` resolve under that
`HOME`. They do not use `t.Parallel` (the two function variables and the
umask are process-wide).

Existing internal tests (`package backup`):

- `absent_ancestor_test.go`: `TestSnapshotAndRestoreTreatRegularFileAncestorAsAbsence`,
  `TestRestoreAbsentEntryUnderRegularFileAncestorIsNoop`.
- `compression_test.go`: `TestCreateArchive_CreatesValidTarGz`,
  `TestCreateArchive_PreservesPermissions`, `TestExtractArchive_RoundTrip`,
  `TestExtractArchive_RejectsPathTraversal`, `TestExtractArchive_SkipsSymlinkEntries`,
  `TestExtractArchive_RejectsDotEntry`, `TestExtractArchive_HandlesTypeRegA`.
- `manifest_test.go`: `TestManifestSourceLabel`, `TestManifestDisplayLabel`,
  `TestManifestSourceSerializationRoundTrip`, `TestOldManifestRemainsReadable`,
  `TestNewManifestOmitsEmptySourceFromJSON`, `TestManifestFileCountField`,
  `TestManifestCreatedByVersionField`, `TestManifestDisplayLabelIncludesFileCount`,
  `TestSnapshotterPopulatesFileCount`, `TestSnapshotterSkipsDirectories`,
  `TestDeleteBackup_Success`, `TestDeleteBackup_EmptyRootDir`,
  `TestRenameBackup_Success`, `TestRenameBackup_UpdatesManifestFile`,
  `TestDisplayLabelPin`, `TestTogglePin_PinsUnpinnedBackup`,
  `TestTogglePin_UnpinsPinnedBackup`, `TestTogglePin_PersistsToManifest`,
  `TestTogglePin_ErrorOnEmptyRootDir`, `TestManifestNewFields`.
- `restore_test.go`: `TestRestoreRestoresExistingAndRemovesCreated`,
  `TestRestoreFailsWhenSnapshotMissing`, `TestRestoreCompressedBackup`,
  `TestRestoreUncompressedBackup`, `TestRestoreCompressedMultipleFiles`,
  `TestRestoreCompressed_MissingArchive`, `TestRestoreCompressedRemovesCreatedFiles`,
  `TestRestoreScope_WorkspaceRootRestoresAndRemovesWithoutError`,
  `TestRestoreScope_HomeRootUnchanged`, `TestRestoreScope_TraversalEscapingRootStillRefuses`,
  `TestRestoreScope_SymlinkEscapingRootStillRefuses`,
  `TestRestoreScope_RefusalNamesTheValidatedRoots`,
  `TestIsPathUnderRoot_FailsClosedOnAncestorSymlink`,
  `TestRestoreSymlinkCollisionDetectsTypeMismatch`,
  `TestRestoreSymlinkCollisionDetectsTargetMismatch`, `TestRestoreCompressedMixedEntries`.
- `retention_test.go`: `TestComputeChecksum_*` (5), `TestDuplicateManifest_*` (6),
  `TestPrune_*` (6).
- `snapshot_dir_fsync_test.go`: `TestSnapshotterClassifiesPreExistingDirectory`,
  `TestSnapshotterClassifiesPreExistingSymlinkDirectory`,
  `TestRestoreRejectsUnsafeSymlinkTarget`, `TestLegacyManifestWithUnknownKindDoesNotDelete`,
  `TestRestoreRejectsExistingOutsideRootSymlink`, `TestRestoreCreatesMissingParentDirForSymlink`.
- `snapshot_test.go`: `TestSnapshotterSkipsUnixSockets`,
  `TestSnapshotterCreatesCompressedBackup`, `TestSnapshotterCompressedArchiveContainsFiles`,
  `TestSnapshotterSetsChecksum`, `TestSnapshotterChecksumIsDeterministic`,
  `TestSnapshotterManifestEntrySnapshotPath`.

Tests in other packages that exercise this one through its public API:
`internal/app/isolation_env_test.go` (default and overridden `BackupRootFn`),
`internal/cli` (`standalone_restore_test.go`, `restore_roots_test.go`,
`dedup_prune_test.go`, `sync_noop_backup_test.go`, many sync tests that swap
`UserHomeDirFn`), `internal/components/uninstall/restore_roots_test.go`.

Added, both `package backup_test`, public API only:

- `backup_contract_test.go`, 12 tests: constant values; default roots come
  from `HOME` and ignore `LSH_HOME`; manifest file (exact bytes and member
  order, zero manifest, in-place overwrite keeping mode, symlink followed,
  the four error prefixes); display label format; `DeleteBackup` (exact
  refusal for outside, sibling, root itself, `..`, relative, symlinked
  directory; missing directory succeeds; root-function failure); rename and
  pin (stale-value overwrite, caller copy untouched, no root check, missing
  directory created, `pinned` omitted); checksum algorithm restated
  independently plus skip and error cases; `Create` (no paths, order and
  duplicates, reuse of an existing directory, relative and empty paths,
  failures leaving no manifest, special mode bits); archive (empty archive,
  create errors and leftover file, modes and overwrite on extract, exact
  escape messages, absolute names, skipped member types, unreadable
  archives); duplicate detection (missing directory, empty checksum, ties,
  non-backups ignored); prune (no-ops, order by time not name, IDs returned,
  non-backups kept, stale or missing `root_dir`, foreign backup directory);
  restore (roots replace the home default, exact refusals, modes, absent
  entries per kind, directories, directory symlinks in both manifest styles,
  snapshot-path rules, archive required, ordered partial failure, symlinked
  destination, backup untouched).
- `compat_contract_test.go`, 2 tests:
  - `TestCompatGolden` renders into `testdata/compat.golden`: for every file
    in `manifests/`, what `ReadManifest` returns (or its error, by kind) and
    the exact bytes `WriteManifest` produces from it; for every directory in
    `backups/`, the manifest, the archive member list, the home tree before
    and after `Restore`, the result, and the number of temp entries left;
    and one round trip in a temp home over a tree with files of three modes,
    an empty file, a non-empty and an empty directory, a symlink to a
    directory, a symlink to a file, a dangling symlink, two absent paths and
    a path below a regular file: `Create` (manifest, manifest bytes, archive
    members, file modes), three more snapshots, the backup root listing,
    `DuplicateManifest`, `TogglePin`, `RenameBackup`, `Prune`, a restore that
    fails midway, a restore that succeeds, a repeated restore, and
    `DeleteBackup`. Temp paths are replaced by `<HOME>`; creation times are
    fixed by rewriting manifests through `WriteManifest`; the checksum (which
    depends on the temp path) is checked against `ComputeChecksum` and then
    replaced. Update flag: `-update-backup-golden`.
  - `TestCompatGenerateFixtures` (skipped unless
    `-update-backup-compat-fixtures`) regenerates the snapshot-produced
    fixtures by running `Create`, `ExtractArchive`, `CreateArchive` and
    `WriteManifest` in a temp home.
  Neither flag may be used while rewriting the package.

Fixture corpus, `internal/backup/testdata/compat/` (31 files):

- `manifests/` (23): `v1_plain.json`, `v1_plain_no_entries.json`,
  `v2_source_description.json`, `v3_file_count_version.json`,
  `v4_compressed_checksum_pinned.json`; snapshot-produced
  `current_compressed.json`, `current_pinned_upgrade.json`,
  `current_no_files.json`, `current_empty.json`; tolerance cases
  `minimal_empty_object.json`, `null_document.json`, `entries_null.json`,
  `explicit_zero_values.json`, `unknown_fields_and_values.json`,
  `duplicate_entries.json`; eight `bad_*`.
- `backups/` (4 directories, 8 files): `legacy_plain/` (generation 2 manifest
  with a `files/` tree, including an entry without `mode` and an absent entry
  without `kind`), `legacy_compressed_no_kind/` (generation 4 with archive),
  `current_compressed/` (generation 5 with archive), `current_no_files/`
  (generation 5 without archive). Their manifests use the token `__HOME__`,
  which the test replaces with the temp home when copying the fixture in.

File placement constraints:

- `.deadcode-baseline.txt` has no entry for this package. Every function must
  stay reachable from `cmd/lsh`, or the ratchet fails; in particular do not
  add helpers that only tests call.
- No test or document names a source file of this package.

### Untestable today

- `Snapshotter` clock from outside the package (the field is unexported;
  external tests check a time window and rewrite `created_at`).
- The checksum-failure branch of `Create` (a file must become unreadable
  between archiving and hashing).
- Tar and gzip write errors in `CreateArchive`, and write or close errors
  while extracting (need an injected failing file or a full disk).
- `create temp restore dir` (needs an unusable temp directory mid-test) and
  the `stat` / `readlink pre-existing symlink` errors (need the node to change
  between two system calls).
- The log lines of `Create` and `Prune` (global logger; not asserted).
- Ordering of backups with identical `created_at` in `Prune`.
- Crash behavior of the non-atomic `WriteManifest` and `CreateArchive`.

## 6. Improvement notes

Goals, not instructions. Each changes observable behavior and needs its own
decision plus a change to the contract tests.

1. **`manifest.json` is written in place.** A crash during `Create`,
   `TogglePin` or `RenameBackup` can leave a truncated manifest, and a backup
   with an unreadable manifest becomes invisible and is never pruned. Goal:
   atomic replace.
2. **A failed `Create` leaves a directory without a manifest** (possibly with
   a partial archive) that nothing ever cleans up. Goal: no orphan.
3. **`TogglePin` and `RenameBackup` write the caller's copy** without reading
   the file, so stale values overwrite newer ones, and they accept any
   `RootDir`. Goal: read-modify-write of the one field, inside the backup
   root only.
4. **`Prune` deletes the directory named inside the manifest**, not the one
   the manifest was found in, and cannot remove a backup whose `root_dir` is
   stale (for example after the state folder moved). Goal: prune by location.
5. **Compressed restores do not confine a relative `snapshot_path`.** A
   manifest entry such as `../../x` is joined to the temporary directory and
   read from wherever it lands; only absolute values are rejected. Goal:
   require the resolved snapshot file to stay inside the extraction
   directory. (Not pinned by a test, on purpose.)
6. **Compressed restores read the archive from any `root_dir`.** Goal: the
   same backup-root check plain restores apply.
7. **Restore is not transactional.** The first failing entry leaves earlier
   entries restored and later ones untouched. Goal: either validate every
   entry before changing anything, or report what was applied.
8. **A file symlink is captured as a regular file and then cannot be restored
   while the link still exists**; once the link is gone it comes back as a
   plain copy. Goal: record and restore file symlinks as links.
9. **Directories are recorded but their contents and, when they already
   exist, their modes are not restored; a recreated directory's parents get
   the directory's mode.** Goal: explicit, documented directory semantics.
10. **Absent `regular` entries are removed with a call that also removes an
    empty directory or a symlink**, and leave installer-created parent
    directories behind. Goal: remove only what was created.
11. **`mode` stores Go's `io/fs` bit layout.** Goal: a documented,
    language-neutral encoding (with a reader that still accepts the old one).
12. **The package's default backup root ignores `LSH_HOME`**; correctness
    depends on `internal/app` reassigning a global at startup, and `Prune`
    silently does nothing when the two disagree. Goal: one source for the
    root, passed in.
13. **No format version, no validation on read.** Goal: a version member and
    rejection of manifests the code cannot interpret.
14. **Whole files are read into memory** for archiving, hashing and restore.
    Goal: streaming.
15. **A zero-value `Snapshotter` panics.** Goal: fall back to the wall clock.
16. **Unreachable second message in `ExtractArchive`.** Goal: one message.

### Hazards to pin as they are

Changing any of these makes existing backups unreadable, restores them
differently, or deletes more than before:

1. **Reader tolerance for every generation**: optional members absent,
   absolute versus relative `snapshot_path` selected by `compressed`, unknown
   members and unknown `source` / `kind` strings accepted.
2. **Legacy entries with `existed: false` and no `kind` are never deleted.**
   Only `kind: "regular"` opts into removal. Reverting this would delete user
   files when an old backup is restored.
3. **`mode` values**: Go `io/fs` layout on write; on restore only the
   permission bits are applied, 0 means `0600`, and a directory's recorded
   mode is used for creation only.
4. **Archive member naming** (`files/` + absolute path without the leading
   slash) and the manifest's `snapshot_path` being exactly a member name.
   Existing archives are found by that name.
5. **The checksum definition** (paths as given, sorted by bytes,
   `path:hex` lines, SHA-256; the zero-file constant). Existing manifests
   hold these values; a different definition makes every first snapshot after
   the upgrade a non-duplicate, which is tolerable, but a subtly different
   one would report false duplicates and skip a needed backup.
6. **Serialized bytes of `manifest.json`** (member order, omission rules,
   `snapshot_path` always present, indentation, trailing newline), since
   `TogglePin` / `RenameBackup` rewrite files users already have.
7. **Deletion guard**: `DeleteBackup` refuses anything not strictly inside
   the backup root after symlink resolution, and `Prune` never deletes pinned
   backups, directories without a readable manifest, files or symlinks.
8. **Restore containment**: every entry, even one that is only preserved,
   must be absolute and under an allowed root after resolving existing
   symlinks; explicit `Roots` replace the home default; the exact
   `invalid OriginalPath` message.
9. **Directory-symlink handling fails closed**: never replace a non-symlink,
   never redirect an existing link, never create a link whose target is
   absolute or resolves outside the roots.
10. **Extraction safety**: non-regular tar members are ignored and names that
    leave the destination abort the extraction.
11. **Retention semantics**: `retentionCount <= 0` means keep everything; age
    is `created_at`, not the directory name; returned IDs are manifest IDs.
12. **Value receivers and the two exported function variables**, which many
    tests in other packages reassign.

## Spec gaps found during implementation

Two defects that sections 3.8, 3.9 and 6 describe as not pinned were fixed in
the rewrite. Everything else follows the sections above; no fixture or golden
entry takes either rejected path.

1. **`Prune` deletes by location (replaces 3.8 step 6 and its
   "Consequences", improvement note 4).** For each excess unpinned backup,
   `Prune` removes the directory the manifest was found in
   (`<backupDir>/<child>`), never the directory named by `root_dir`. It
   refuses, logs `backup: prune: failed to delete "<root_dir>": <error>` and
   continues with the next backup when:
   - `root_dir` is empty → `backup has no root directory` (unchanged);
   - `root_dir` does not name the directory the manifest was found in →
     `manifest root_dir "<root_dir>" does not name the directory it was found in, "<found dir>" — refusing to delete`.
     Two paths name the same directory when their cleaned spellings are equal
     or when both resolve through symlinks to the same path;
   - the directory is not inside the backup root (3.3) → the `DeleteBackup`
     refusal text. The found directory is checked first; if it fails only
     because `backupDir` was spelled differently from `BackupRootFn()`, the
     equivalent `root_dir` spelling is checked instead, which keeps what the
     previous implementation accepted.
   Return values are unchanged: the IDs of deleted backups and a nil error.
   A stale `root_dir` (state folder moved) is still not pruned.
   Tests: `TestPruneDeletesOnlyTheDirectoryTheManifestWasFoundIn`,
   `TestPruneRefusesFoundDirectoryOutsideTheBackupRoot`.
2. **Compressed restores confine `snapshot_path` (replaces part of 3.9 step 2
   and step d, improvement note 5).** After the roots are resolved and before
   the temporary directory is created, the archive is extracted or any entry
   is applied, every entry that restores file content (`existed` true and
   `kind` neither `directory` nor `symlink_directory`) is checked in manifest
   order:
   - an absolute value → the existing message
     `manifest entry "<original>" has absolute SnapshotPath "<snapshot>", expected relative`;
   - a relative value whose cleaned form is `..` or starts with `../` →
     `manifest entry "<original>" has SnapshotPath "<snapshot>" that escapes the backup directory`.
   Consequences: an absolute `snapshot_path` in a later entry is now reported
   before earlier entries are applied and before a missing archive is
   noticed (previously it surfaced when its entry was reached). An empty
   value or one that cleans to `.` still fails later with
   `read snapshot file "<temp dir>": <cause>`. Values that clean to a path
   inside the archive (`files/sub/../a.txt`) are accepted as before.
   Test: `TestCompressedRestoreConfinesSnapshotPath`.
3. **Zero-value `Snapshotter` (improvement note 15).** `Create` on a
   snapshotter without a clock uses `time.Now` instead of panicking.
4. **`CreateArchive` close error.** A failure closing the archive file after
   the gzip stream was finished is returned as
   `close archive file "<archivePath>": <cause>`; section 3.6 lists no such
   message.
5. **Source files.** The package is now `manifest.go`, `snapshot.go`,
   `archive.go`, `retention.go`, `restore.go` (section header lists
   `compression.go`).

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/app/isolation_env_test.go` | deleted; covered by `internal/app/app_contract_test.go` |
| `internal/backup/absent_ancestor_test.go` | deleted; covered by `internal/backup/backup_contract_test.go`, `internal/backup/compat_contract_test.go` |
| `internal/backup/compression_test.go` | deleted; covered by `internal/backup/backup_contract_test.go`, `internal/backup/compat_contract_test.go` |
| `internal/backup/manifest_test.go` | deleted; rewritten as `internal/backup/manifest_metadata_test.go` (`tests-k5.md`) |
| `internal/backup/restore_test.go` | deleted; rewritten as `internal/backup/restore_regression_test.go` (`tests-k1.md`) |
| `internal/backup/retention_test.go` | deleted; covered by `internal/backup/backup_contract_test.go`, `internal/backup/compat_contract_test.go` |
| `internal/backup/snapshot_dir_fsync_test.go` | deleted; rewritten as `internal/backup/path_kind_restore_test.go` (`tests-k5.md`) |
| `internal/backup/snapshot_test.go` | deleted; covered by `internal/backup/backup_contract_test.go`, `internal/backup/compat_contract_test.go` |
| `internal/cli/dedup_prune_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/restore_roots_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/restore_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/standalone_restore_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/sync_noop_backup_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/components/uninstall/restore_roots_test.go` | deleted; covered by `internal/components/uninstall/uninstall_contract_test.go` |
| `internal/state/manifest_test.go` | deleted; covered by `internal/state/compat_contract_test.go`, `internal/state/state_contract_test.go` |

It also names 32 test functions that no longer exist, removed with the deleted files or renamed by the rewrite: `TestComputeChecksum_`, `TestCreateArchive_CreatesValidTarGz`, `TestCreateArchive_PreservesPermissions`, `TestDuplicateManifest_`, `TestExtractArchive_HandlesTypeRegA`, `TestExtractArchive_RejectsDotEntry`, `TestExtractArchive_RejectsPathTraversal`, `TestExtractArchive_RoundTrip`, `TestExtractArchive_SkipsSymlinkEntries`, `TestIsPathUnderRoot_FailsClosedOnAncestorSymlink`, `TestPrune_`, `TestRestoreAbsentEntryUnderRegularFileAncestorIsNoop`, `TestRestoreCompressedMixedEntries`, `TestRestoreCompressedMultipleFiles`, `TestRestoreCompressed_MissingArchive`, `TestRestoreFailsWhenSnapshotMissing`, `TestRestoreRestoresExistingAndRemovesCreated`, `TestRestoreScope_HomeRootUnchanged`, `TestRestoreScope_RefusalNamesTheValidatedRoots`, `TestRestoreScope_SymlinkEscapingRootStillRefuses`, `TestRestoreScope_TraversalEscapingRootStillRefuses`, `TestRestoreScope_WorkspaceRootRestoresAndRemovesWithoutError`, `TestRestoreSymlinkCollisionDetectsTargetMismatch`, `TestRestoreSymlinkCollisionDetectsTypeMismatch`, `TestRestoreUncompressedBackup`, `TestSnapshotAndRestoreTreatRegularFileAncestorAsAbsence`, `TestSnapshotterChecksumIsDeterministic`, `TestSnapshotterCompressedArchiveContainsFiles`, `TestSnapshotterCreatesCompressedBackup`, `TestSnapshotterManifestEntrySnapshotPath`, `TestSnapshotterSetsChecksum`, `TestSnapshotterSkipsUnixSockets`.
