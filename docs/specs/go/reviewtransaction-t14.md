# Package `internal/reviewtransaction`, unit T14 — behavior specification

Import path: `github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction`

Files of this unit (all `package reviewtransaction`): `rar_path_safety.go`,
`rar_path_safety_unix.go`, `rar_path_safety_fuse_other.go`,
`rar_authority_repository.go`, `rar_unsupported_filesystem.go`,
`rdd_mode.go`. None carries a `//go:build` line, and `_unix` / `_other` are
not file-name suffixes the Go tool recognizes, so all six compile on every
build (the package itself is macOS-only: it has `_darwin.go` files the unit
depends on). The rest of the package is not part of the unit and must keep
compiling against it; section 6 lists what it, `internal/cli`,
`internal/tui` and the tests rely on. See
`docs/specs/go/large-packages-partition.md` for the unit plan.

## 1. Purpose

| Part | Files | What it does |
|---|---|---|
| Private path safety ("RAR" paths) | `rar_path_safety.go`, `rar_path_safety_unix.go`, `rar_path_safety_fuse_other.go` | validates, creates, repairs, reads and publishes owner-only files and directories under the Git common directory without following symlinks, with re-checks against replacement during access, and the owner-only lock file |
| RAR repository vocabulary | `rar_authority_repository.go` | schema ids, size limit, three sentinels, the slot-conflict error and the strict JSON decoder used for every private record |
| Unsupported filesystem refusal | `rar_unsupported_filesystem.go` | an error type and the continuation text for authority paths on a filesystem that cannot keep them private |
| Review mode (kill switch) | `rdd_mode.go` | combines the user's global mode with a clone-local, off-only override stored as immutable generations; authorizes operations; the one-shot consent latch |

"RAR" is the package's name for the private authority tree; "RDD" is
receipt-driven development (the review workflow the switch turns off).

Dependencies on other packages (section 7): standard library,
`golang.org/x/sys/unix` (raw `open`/`openat` with flags), and
`internal/pathquote` (quoting a path in one message).

## 2. API

### 2.1 Constants

```go
// rar_authority_repository.go
const (
	RARVerificationAuthoritySchema = "lsh.rar-verification-authority/v1"
	RARNativeReceiptSchema         = "lsh.rar-native-review-receipt/v1"

	rarAuthorityIndexSchema  = "lsh.rar-authority-index/v1"
	rarAuthorityDigestDomain = "lsh.rar-verification-authority-digest/v1"
	rarAuthorityDirectory    = "rar-authority"
	rarAuthorityVersion      = "v1"
	rarAuthorityMaxBytes     = 4 << 20 // 4194304, untyped
)

// rar_unsupported_filesystem.go
const UnsupportedAuthorityFilesystemContinuation = "run `lsh review mode disable --scope global` to turn receipt-driven development off on this machine, or move the repository to a local NTFS or ReFS volume, then rerun the original command"

// rdd_mode.go
const (
	RDDModeStatusSchema = "lsh.review-mode-status/v1"

	rddModeOverrideSchema   = "lsh.review-mode-override/v1"
	rddModeDigestDomain     = "lsh.review-mode-override-digest/v1"
	rddModeDirectory        = "rdd-mode"
	rddModeLockName         = "LOCK"
	rddModeGenerationPrefix = "gen-"
	rddModeGenerationSuffix = ".json"
	rddModeGenerationDigits = 10
	rddModeMaxGeneration    = 999_999_999
	rddModeOverrideInherit  = "inherit"
	rddConsentSchema        = "lsh.review-consent-asked/v1"
	rddConsentName          = "asked.json"
	rddModeSwitchDirectory  = "review-mode"
)

type RDDMode string
const (
	RDDModeUnset RDDMode = ""
	RDDModeOn    RDDMode = "on"
	RDDModeOff   RDDMode = "off"
)
type RDDModeSource string
const (
	RDDModeSourceDefault    RDDModeSource = "default"
	RDDModeSourceGlobal     RDDModeSource = "global"
	RDDModeSourceCloneLocal RDDModeSource = "clone_local"
)
type RDDOperation string
const (
	RDDOperationStart   RDDOperation = "start"
	RDDOperationMutate  RDDOperation = "mutate"
	RDDOperationAbandon RDDOperation = "abandon"
	RDDOperationRead    RDDOperation = "read"
)
type RDDDelivery string
const (
	RDDDeliveryReceiptGoverned            RDDDelivery = "receipt_governed"
	RDDDeliveryDisabledUnmanaged          RDDDelivery = "disabled/unmanaged"
	RDDDeliveryUnmanaged                  RDDDelivery = "unmanaged"
	RDDDeliveryCandidateDeclinedUnmanaged RDDDelivery = "candidate_declined/unmanaged"
)
```

`RARVerificationAuthoritySchema`, `RARNativeReceiptSchema`,
`rarAuthorityIndexSchema` and `rarAuthorityDigestDomain` are declared but
used by no code (pinned as-is, section 9). `RDDDelivery*` values are only
names the CLI prints; nothing in this unit computes them.

### 2.2 Error values

| Name | Message | Notes |
|---|---|---|
| `errUnsafeRARAuthorityPath` | see the block below | the generic unsafe-path sentinel; carries a by-design marker |
| `errRARAuthorityPathReplaced` | `RAR authority path changed during access` | the object changed between two observations |
| `ErrRARAuthorityConflict` | `RAR authority slot conflicts with an existing publication` | |
| `ErrRARAuthorityCorrupt` | `RAR authority repository is corrupt` | unused |
| `ErrRARAuthorityStale` | `RAR authority no longer matches native review authority` | unused |
| `ErrRDDDisabled` | `receipt-driven development is disabled` | |
| `ErrRDDModeUnknown` | `unknown review mode value` | |
| `ErrRDDModeCorrupt` | `clone-local review mode override is corrupt` | |
| `ErrRDDModeRevisionMismatch` | `clone-local review mode revision mismatch` | |
| `ErrRDDModeRepositoryForcedOn` | `clone-local review mode override may only disable` | |
| `ErrRDDConsentCorrupt` | `clone-local review consent latch is corrupt` | |
| `errFUSEProjectedRAROwnership` | (value of the FUSE type with empty path, inner = generic sentinel) | `errors.Is` target only |

The generic unsafe-path message (one string, no line breaks):

```text
unsafe RAR authority path; restore trusted ownership of the reported path (chown on POSIX; takeown or icacls /setowner on Windows) or remove the symlink/reparse point, then rerun the command
```

Package variable `rddConsentPayload []byte` is exactly
`{"schema":"lsh.review-consent-asked/v1"}` followed by one LF.

### 2.3 Error types

```go
type UnsafeRARPathError struct {
	Path      string
	Directory bool
	Cause     error
}
func (err *UnsafeRARPathError) Error() string
func (err *UnsafeRARPathError) Unwrap() error // Cause

type PrivateModeIneffectiveError struct {
	Path      string
	Directory bool
	Cause     error
}
func (err *PrivateModeIneffectiveError) Error() string
func (err *PrivateModeIneffectiveError) Unwrap() error // Cause

type RARAuthorityConflictError struct{ Slot string }
func (err *RARAuthorityConflictError) Error() string // "<ErrRARAuthorityConflict>: <Slot>"
func (err *RARAuthorityConflictError) Unwrap() error // ErrRARAuthorityConflict

type UnsupportedAuthorityFilesystemError struct {
	Path       string
	Filesystem string
	Remote     bool
	Reason     string
}
func (err *UnsupportedAuthorityFilesystemError) Error() string
func (err *UnsupportedAuthorityFilesystemError) Unwrap() error // always errUnsafeRARAuthorityPath

type errFUSEProjectedRAROwnershipType struct {
	path     string
	innerErr error
}
func (e errFUSEProjectedRAROwnershipType) Error() string
func (e errFUSEProjectedRAROwnershipType) Unwrap() error        // innerErr
func (e errFUSEProjectedRAROwnershipType) Is(target error) bool // true when target is this type with the same innerErr (path ignored)

type RDDDisabledError struct {
	Operation RDDOperation
	Source    RDDModeSource
}
func (err *RDDDisabledError) Error() string
func (err *RDDDisabledError) Unwrap() error // ErrRDDDisabled

func unsafeRARPathError(path string, directory bool) error // &UnsafeRARPathError{path, directory, errUnsafeRARAuthorityPath}
```

Messages (`<kind>` is `directory` when `Directory` is true, else `file`;
`%q` is Go quoting):

- `UnsafeRARPathError`: `unsafe private RAR <kind> %q: <Cause>`.
- `PrivateModeIneffectiveError` (the cause is not printed):

  ```text
  the filesystem hosting the private RAR <kind> %q cannot represent private POSIX modes: permissions stay world-accessible even after a successful chmod, so no chmod can repair it; remount the volume with POSIX metadata enabled (WSL DrvFS: add the metadata mount option), or move the repository to a filesystem that persists per-file permission modes
  ```

- `UnsupportedAuthorityFilesystemError`: a subject chosen by the first match
  of `Remote` (`the review authority path <P> is on a remote filesystem (an
  SMB/UNC share or mapped network drive)`), non-empty `Filesystem` (`the
  review authority path <P> is on filesystem %q, which does not support
  persistent Windows ownership semantics`), otherwise `the review authority
  path <P> is on a filesystem whose ownership semantics cannot be proven`;
  `<P>` is `pathquote.Quote(Path)` (wrapped in double quotes, inner double
  quotes backslash-escaped). A non-empty `Reason` appends ` (<Reason>)`. Then
  `, so review authority cannot be kept private there; ` and the
  continuation constant.
- FUSE refusal (`path` quoted with `%q`):

  ```text
  RAR authority parent %q is on a filesystem that projects a fixed owner for every path (a FUSE mount, such as ntfs-3g given a fixed user_id=), so its reported ownership cannot be repaired by changing it: remount without a fixed user_id=/uid= owner projection, or move the repository to a filesystem that persists real per-file ownership
  ```

- `RDDDisabledError`: `<ErrRDDDisabled>: <subject> is rejected because the
  <Source> mode source keeps it off`, where `<subject>` is `advancing an
  existing review` for `mutate` and the raw operation string otherwise. For
  `mutate` it continues `; the review is frozen, not discarded`. Then
  `; turn reviews on with <enable>`, and for `mutate` also ` to continue it
  from where it stopped`. `<enable>` is the binary name followed by
  `review mode enable --scope=global` for every source except
  `clone_local`, which gives that text, ` then `, and the same text with
  `--scope=clone`. Exact examples are
  in the contract test.

`UnsupportedAuthorityFilesystemError` is never constructed by production
code (only matched with `errors.As` in `internal/cli`); keep the type, its
fields and its message.

### 2.4 Mode types and functions

```go
type RDDGlobalMode struct {
	Value      string
	RecordedAt time.Time // provenance only; never read by this unit
}

type RDDModeStatus struct {
	Schema     string        `json:"schema"`
	Global     RDDMode       `json:"global"`
	CloneLocal RDDMode       `json:"clone_local"`
	Effective  RDDMode       `json:"effective"`
	Source     RDDModeSource `json:"source"`
	Revision   string        `json:"revision,omitempty"`
}
func (status RDDModeStatus) Enabled() bool // Effective == "on"

func ResolveRDDMode(ctx context.Context, repo string, global RDDGlobalMode) (RDDModeStatus, error)
func SetCloneLocalRDDMode(ctx context.Context, repo string, mode RDDMode, expectedRevision string, global RDDGlobalMode) (RDDModeStatus, error)
func AuthorizeRDDOperation(ctx context.Context, repo string, global RDDGlobalMode, operation RDDOperation) (RDDModeStatus, error)
func AuthorizeRDDCandidate(status RDDModeStatus) error
func RDDConsentAsked(ctx context.Context, repo string) (bool, error)
func RecordRDDConsentAsked(ctx context.Context, repo string) error
func RDDModeValueUnintelligible(value string) bool
func CloneLocalRDDModeRecordPath(ctx context.Context, repo string) (string, error)
```

Unexported functions other files and tests call are listed in section 6.1.

## 3. Formats

### 3.1 Mode status (`lsh.review-mode-status/v1`)

`RDDModeStatus` encoded with `encoding/json` defaults, fields in the order
above; only `revision` is `omitempty`. No schema file exists under
`contracts/`. Examples:

```json
{"schema":"lsh.review-mode-status/v1","global":"on","clone_local":"off","effective":"off","source":"clone_local","revision":"sha256:r"}
{"schema":"lsh.review-mode-status/v1","global":"","clone_local":"","effective":"on","source":"default"}
```

### 3.2 Clone-local override generation (`lsh.review-mode-override/v1`)

Location: `<git-common-dir>/lsh/review-mode/rar-authority/v1/rdd-mode/gen-NNNNNNNNNN.json`,
where `NNNNNNNNNN` is the generation in decimal, zero-padded to exactly ten
digits (`gen-0000000001.json`, …, `gen-0999999999.json`). Mode `0600`.

Record (`rddModeOverrideRecord`, fields in this order):

| Field | JSON | Type | Rule |
|---|---|---|---|
| `Schema` | `schema` | string | exactly `lsh.review-mode-override/v1` |
| `Generation` | `generation` | int | 1 ≤ g ≤ 999999999, and equal to the number in the file name |
| `PreviousRevision` | `previous_revision,omitempty` | string | empty, or a SHA identity (`sha256:` + 64 lowercase hex) |
| `Mode` | `mode` | string | `off` or `inherit` |
| `RecordedAt` | `recorded_at` | string | parses as RFC 3339 with optional fraction; written as UTC with trailing zeros of the fraction dropped |
| `Revision` | `revision` | string | SHA identity equal to the digest below |

**Revision digest**: `"sha256:" + hex(SHA-256("lsh.review-mode-override-digest/v1" || 0x00 || J))`
where `J` is the compact `encoding/json` encoding of the record with
`revision` set to the empty string (the key stays present as
`"revision":""`; `previous_revision` is absent when empty).

**On-disk bytes**: the compact JSON of the complete record plus one LF.
A file is accepted only when (in order) its size is 1…4194304 bytes, the
strict decoder accepts it (3.4), the record validates (errors below), and
re-encoding it reproduces the file byte for byte; otherwise `clone-local
review mode record is not canonical`. So any extra whitespace, a missing or
extra trailing LF, a different key order, or a non-UTC timestamp spelling
that still matches the digest is refused.

Validation errors, first failure wins:

| Check | Error |
|---|---|
| schema | `invalid clone-local review mode schema` |
| generation range | `invalid clone-local review mode generation` |
| mode | `unknown review mode value: %q` (wraps `ErrRDDModeUnknown`) |
| timestamp | `invalid clone-local review mode timestamp: <time parse error>` (wrapped) |
| revision is a SHA identity | `invalid clone-local review mode revision` |
| previous revision empty or SHA identity | `invalid clone-local review mode predecessor revision` |
| revision equals the digest | `clone-local review mode revision does not match its content` |

Example (generation 1, the contract test's record):

```json
{"schema":"lsh.review-mode-override/v1","generation":1,"mode":"off","recorded_at":"2026-01-02T03:04:05.123456789Z","revision":"sha256:5d5a5ba8902db0d8a8f7a7867a6ec5c67e74dc2a361a4c440627969605ad690e"}
```

Its successor `{generation 2, previous_revision <above>, mode inherit,
recorded_at 2026-01-02T03:04:06Z}` has revision
`sha256:6cd7223debeaad4376a3e8d55fb0cda9aad38c5d1d3c67e636e79042890e0b6c`.

**Generation names when scanning**: a directory entry counts as a
generation when it is not a directory, starts with `gen-`, ends with
`.json`, the middle is exactly ten characters, it parses as a base-10 `int`
with Go's `strconv.Atoi` (which accepts a leading `+` or `-`), and the value
is in 1…999999999. The head is the largest such value; entries that do not
count (`LOCK`, `asked.json`, anything else) are ignored.

### 3.3 Consent latch (`lsh.review-consent-asked/v1`)

`<git-common-dir>/lsh/review-mode/rar-authority/v1/rdd-mode/asked.json`,
mode `0600`, content exactly `rddConsentPayload`
(`{"schema":"lsh.review-consent-asked/v1"}` + LF). It records only that the
question was asked, carries no time, and is compared byte for byte.

### 3.4 Strict JSON decoding (`decodeStrictRARJSON(payload []byte, target any) error`)

1. Empty payload or longer than 4194304 bytes → `RAR authority payload size is invalid`.
2. Decode one value with unknown fields refused; the decoder's own error is
   returned unchanged (for example `json: unknown field "b"`, `unexpected
   EOF`, type mismatch messages).
3. Try to decode a second value: anything other than a clean end of input
   (another value, or trailing non-whitespace text) → `RAR authority payload
   contains multiple JSON values`. Trailing whitespace is accepted.

Used by the override parser and by `candidate_decline.go`.

### 3.5 Lock file

`<…>/rdd-mode/LOCK`, mode `0600`, created on first write. While held it
contains the package's store-lock owner record (`lsh.review-store-lock/v1`:
`schema`, `owner_id` (32 hex), `pid`, `host`, `acquired_at`) as compact JSON
plus LF; it is truncated to empty when released (store-lock behavior owned
by `store_lock.go`).

## 4. Path safety rules

All checks use `lstat` (never follow the final symlink) and compare against
the effective user id. "Owned" means the `st_uid` from the platform stat
structure (`*syscall.Stat_t` from `FileInfo.Sys()`) equals the expected uid;
a `FileInfo` without that structure is never owned. "Private" means owned by
`os.Geteuid()` and permission bits `& 0o077 == 0`. "Same object" means
`os.SameFile` (device and inode).

### 4.1 Predicates (`rar_path_safety_unix.go`)

| Function | True when |
|---|---|
| `rarPathUnsafe(path string, info fs.FileInfo) bool` | `info` is nil or is a symlink (path ignored) |
| `privateRARPathSafe(path string, info fs.FileInfo) bool` | `info` non-nil, private (real `os.Geteuid()`) |
| `privateOpenRARPathSafe(file *os.File, info fs.FileInfo) bool` | same as above on the info of an open descriptor |
| `rarRepositoryDirectorySafe(path string, info fs.FileInfo) bool` | `info` non-nil, a directory, owned by `rarCurrentEUID()`; mode not checked |
| `rarRepositoryOpenDirectorySafe(file *os.File, info fs.FileInfo) bool` | same on a descriptor's info |

### 4.2 No-follow open (`openRARPathNoFollow(path string, directory bool) (*os.File, error)`)

Make the path absolute; open its parent directory by walking from `/` one
component at a time with `O_NOFOLLOW` on every component (the package's
`secureOpenLockParent("/", parent)`); then `openat(parent, base,
O_RDONLY|O_CLOEXEC|O_NOFOLLOW[|O_DIRECTORY], 0)`. Any symlink anywhere in
the path, including system ancestors such as macOS `/var` → `/private/var`,
makes the open fail with the system error. Callers therefore always work
with fully resolved paths.

### 4.3 Validating an existing private file or directory

`validatePrivateRARFile(path)` / `validatePrivateRARDirectory(path)` (both
via `validatePrivateRARPath(path, directory)`):

1. `lstat`; its error is returned (a missing path is `fs.ErrNotExist`).
2. Symlink, wrong kind (`IsDir()` differs from `directory`), or not private
   → `unsafeRARPathError(path, directory)`.
3. No-follow open (4.2); its error is returned.
4. `fstat` the descriptor (error returned), `lstat` the path again (error
   returned).
5. The first `lstat`, the `fstat` and the second `lstat` must be the same
   object, and the `fstat` info must still be private → else
   `errRARAuthorityPathReplaced`.

Note the file variant accepts any non-directory (FIFO, socket) at step 2;
only the reader requires a regular file.

### 4.4 Reading a private file (`readPrivateRARFile(path) ([]byte, error)`)

1. `lstat` (error returned). Symlink, not a regular file, or not private →
   `unsafeRARPathError(path, false)`.
2. No-follow open as a file (error returned); `fstat` (error returned);
   not regular, different object than step 1, or not private →
   `errRARAuthorityPathReplaced`.
3. Size from `fstat` < 1 or > 4194304 → `RAR authority file size is invalid`.
4. Read at most 4194305 bytes (error returned); more than 4194304 read →
   `RAR authority file exceeds size limit`.
5. `fstat` again and `lstat` again (errors returned); the object must be
   unchanged across all observations, the new size must equal the number of
   bytes read, and the descriptor must still be private → else
   `errRARAuthorityPathReplaced`.

### 4.5 Creating private objects

- `createPrivateRARFile(path) (*os.File, error)`:
  `open(path, O_RDWR|O_CREAT|O_EXCL|O_CLOEXEC|O_NOFOLLOW, 0o600)` (errors
  returned; an existing path gives `fs.ErrExist`). Then the descriptor must be
  a regular file, the same object as an `lstat` of the path, and private;
  otherwise the descriptor is closed, the path removed, and the `fstat`
  error, the `lstat` error, or `errUnsafeRARAuthorityPath` returned.
- `createPrivateRARTempFile(dir) (*os.File, error)`: up to 100 attempts of
  `createPrivateRARFile(dir/.rar-<token>)`, where `<token>` is 32 lowercase
  hex characters of fresh randomness (the owner id of a new store-lock
  owner); an existing name retries, any other error is returned; after 100
  collisions `cannot allocate private RAR temporary file`.
- `createPrivateRARDirectory(path) (bool, error)`: call the
  `rarPrivateDirectoryMkdir` hook with mode `0o700`; an error other than
  "exists" is returned as `(false, err)`. Then
  `repairAndValidatePrivateRARDirectory(path)`; on failure return `(false,
  err)` and leave the directory on disk (deliberately, so a printed repair
  can name an existing path). On success return whether this call created
  it.

### 4.6 Repairing a weak private directory

`repairAndValidatePrivateRARDirectory(path) error`: validate as a private
directory; if that fails, call the `rarPrivateDirectoryChmod` hook with
`0o700` and, only if the hook returned nil, validate again. The final error
(or nil) goes through the refinement below.

`repairPrivateRARDirectoryNoFollow(path string, mode fs.FileMode) error`
(the production chmod hook): no-follow open as a directory (error
returned; a symlink fails here), `fstat` (error returned); refuse with
`unsafeRARPathError(path, true)` unless it is a directory owned by
`os.Geteuid()`; read all names from that descriptor and refuse the same way
if reading fails or there is at least one entry; `fchmod` the descriptor to
`mode` (error returned); `fstat` again (error returned) and refuse unless it
is still a directory and now private. Only an empty directory is ever
repaired; a populated one with a weakened mode stays refused.

Refinement (`refinePrivateModeRepairFailure(path, err)`): when `err` is (or
wraps) an `*UnsafeRARPathError`, and an `lstat` of the path succeeds, is not
a symlink, is a directory owned by `os.Geteuid()` whose permission bits
still have any of `0o077`, and the `rarPOSIXPrivateModeIneffective(path)`
hook reports true, the result is `&PrivateModeIneffectiveError{Path: path,
Directory: true, Cause: err}`. Every other case returns `err` unchanged.

`posixPrivateModeIneffective(dir string) bool` (the production probe):
create a temporary file named `.lsh-private-mode-probe-*` inside `dir`,
unlink it immediately while keeping the descriptor, `fchmod` it to `0o600`,
`fstat`, and report whether any of `0o077` is still set. Every failure along
the way reports false ("effective"). It never leaves a file behind.

### 4.7 The kill-switch root chain

`ensureRARSwitchRoot(commonDir, root string, create bool) error` is
`ensureRARDirectoryChain(commonDir, root, "lsh/review-mode/rar-authority/v1", 2, create)`.

`ensureRARDirectoryChain(commonDir, root, want string, privateFrom int, create bool) error`,
both paths cleaned first:

1. `root` relative to `commonDir` fails, is `.`, `..`, starts with `../`
   or is absolute → `RAR authority root escapes the Git common directory`.
2. The relative path differs from `want` → `RAR authority root is not the
   canonical Git-common-dir path`.
3. `validateRARRepositoryParent(commonDir)` fails → `validate RAR Git
   common directory %q: <err>` (wrapped).
4. For each component (index 0 = `lsh`, 1 = `review-mode`, 2 =
   `rar-authority`, 3 = `v1`); a component that is empty, `.` or `..` →
   `errUnsafeRARAuthorityPath`:
   - `lstat`. If it does not exist and `create` is true, create it with
     `createPrivateRARDirectory` (for every index, including the shared
     ancestors); when this call created it, `SyncReviewDirectory(parent)`
     (error returned); `lstat` again. Creation errors are returned as is.
   - Any remaining `lstat` error is returned (a missing component with
     `create` false is `fs.ErrNotExist`).
   - Index ≥ `privateFrom`: `repairAndValidatePrivateRARDirectory`; failure
     → `validate private RAR directory %q: <err>` (wrapped).
   - Index < `privateFrom`: `validateRARRepositoryParent`; failure →
     `validate RAR repository parent %q: <err>` (wrapped).

`validateRARRepositoryParent(path) error`: `lstat` (error returned);
symlink or not a directory → `errUnsafeRARAuthorityPath`; not owned by
`rarCurrentEUID()` → `formatRARAuthorityRefusal(path)`; no-follow open as a
directory, `fstat`, `lstat` (errors returned); object changed or descriptor
not owned → `errRARAuthorityPathReplaced`. The mode of a repository parent
is not checked.

`formatRARAuthorityRefusal(path) error`: if the
`rarPOSIXFUSEProjectedOwnership(path)` hook returns `(true, nil)`, the FUSE
refusal `errFUSEProjectedRAROwnershipType{path, errUnsafeRARAuthorityPath}`;
otherwise (false, or any probe error):

```text
RAR authority parent %q is owned by <owner>, which is neither the current user nor a trusted administrative authority: <generic unsafe-path message>
```

wrapping `errUnsafeRARAuthorityPath`, where `<owner>` is `uid <st_uid>
(current euid <rarCurrentEUID()>)`, or `an unreadable owner` when the path
cannot be `lstat`-ed or has no stat structure.

`posixFUSEProjectedOwnership(string) (bool, error)` (the only production
FUSE probe in this fork) always returns `(false, nil)`, so the FUSE refusal
is reachable only through the hook.

### 4.8 The private tree below the switch root

`ensurePrivateRARDirectoryTree(base, dir string, create bool) error`, both
cleaned:

1. `dir` relative to `base` fails, is `..`, starts with `../` or is
   absolute → `RAR private directory escapes repository root`.
2. `validatePrivateRARDirectory(base)` fails → `validate RAR directory root
   %q: <err>` (wrapped). No repair is attempted on `base`.
3. Relative path `.` → done.
4. For each component (empty, `.`, `..` → `errUnsafeRARAuthorityPath`):
   `lstat`; missing and `create` → `createPrivateRARDirectory` (errors
   returned) plus parent sync when created, then `lstat` again; remaining
   `lstat` error returned; a symlink or non-directory →
   `unsafeRARPathError(component path, true)` (not wrapped); then
   `validatePrivateRARDirectory` failure → `validate nested private RAR
   directory %q: <err>` (wrapped). Existing weak components are not
   repaired here.

### 4.9 Immutable publication

`publishPrivateRARImmutable(path string, payload []byte) error`:

1. Empty payload or longer than 4194304 bytes → `RAR immutable payload size is invalid`.
2. `validatePrivateRARDirectory(dir(path))` (error returned).
3. `readPrivateRARFile(path)`: success with identical bytes →
   `SyncReviewDirectory(dir)` and return; success with different bytes →
   `&RARAuthorityConflictError{Slot: path}`; any error other than "does not
   exist" is returned (for example an unsafe existing slot).
4. `createPrivateRARTempFile(dir)`; write, `fsync`, close (errors returned;
   the temporary file is always removed at the end).
5. `validatePrivateRARFile(temp)` (error returned).
6. `publishNoReplace(temp, path)` (the package's exclusive rename). An
   "exists" result re-reads the slot: read error returned, different bytes →
   conflict error, identical bytes → continue. Other errors returned.
7. `validatePrivateRARFile(path)` (error returned), then
   `SyncReviewDirectory(dir)`.

Publishing identical bytes twice is a no-op success; a slot is never
overwritten.

### 4.10 Private lock

`acquireRARAuthorityLock(ctx, path) (*storeLock, error)`:

1. `validatePrivateRARDirectory(dir(path))` (error returned).
2. If `lstat(path)` says missing: `createPrivateRARFile(path)` (an "exists"
   race is ignored, other errors returned); when a file was created,
   `fsync`, close, and sync the directory (errors returned). Other `lstat`
   errors are returned.
3. `validatePrivateRARFile(path)` (error returned).
4. Acquire through the bounded wait below, with the attempt being
   `acquirePrivateRARLocalStoreLock(path)`.
5. `fstat` the lock descriptor and `lstat` the path; on an error, a
   different object, or a descriptor that is not private, release the lock
   and return the error or `errRARAuthorityPathReplaced`.

`acquirePrivateRARLocalStoreLock(path)`: open through the package's
`secureOpenLocalStoreLock` (errors returned); the descriptor must be a
regular file, the same object as `lstat(path)` and private, else close and
return the error or `errRARAuthorityPathReplaced`; non-blocking exclusive
`flock` (`tryLockFile`): error → close and return it; busy → close and
return `storeLockBusyError{}` (which matches `ErrConcurrentUpdate`); then
create a new owner record and write it (truncate, seek to 0, write
JSON+LF, `fsync`); a failure unlocks, closes and returns `write RAR
authority lock owner: <err>` (wrapped).

`acquireBoundedRARLock(ctx, acquire)`: call `acquire` repeatedly; success
returns; an error that does not match `ErrConcurrentUpdate` returns at
once; otherwise wait for the first of: context done →
`&AuthorityLockCancelledError{Cause: ctx.Err()}`; the package variable
`maintenanceLockTimeout` (2 s) elapsed since the first attempt →
`&AuthorityLockTimeoutError{Timeout: maintenanceLockTimeout}`; 10 ms →
retry. A cancelled context therefore still makes one attempt first.

## 5. Review mode rules

### 5.1 Normalization and the decision table

`normalizeRDDMode(value string) (RDDMode, error)` trims surrounding
whitespace: `""` → unset, `on`, `off`; anything else returns `RDDModeOff`
and `unknown review mode value: %q` (the untrimmed input, wrapping
`ErrRDDModeUnknown`). Matching is case-sensitive.
`RDDModeValueUnintelligible(value)` is true exactly when normalization
fails.

`cloneLocalRDDOverrideValue(mode RDDMode) (string, error)`: `off` → `off`;
unset → `inherit`; `on` → `clone-local review mode override may only
disable: a repository may disable receipt-driven development but never
require it` (wraps `ErrRDDModeRepositoryForcedOn`); other →
`unknown review mode value: %q` (wraps `ErrRDDModeUnknown`).

`rddModeStatus(global RDDMode, override rddModeOverrideRecord, present bool) RDDModeStatus`:
schema set; `Global = global`; when `present`, `Revision` is the record's
revision and `CloneLocal` is `off` if the record's mode is `off` (an
`inherit` record leaves it unset). Then, first match:

| Condition | Effective | Source |
|---|---|---|
| clone-local off | off | `clone_local` |
| global off | off | `global` |
| global on | on | `global` |
| otherwise (global unset) | on | `default` |

`failedClosedRDDModeStatus(source)`: schema, global and clone-local unset,
effective off, the given source, no revision. Every failure path of the
mode functions returns such a status alongside its error, unless stated.

### 5.2 Locating the clone-local state

The repository identity comes from `OpenRepositoryIdentityLease(ctx, repo)`
(its `GitCommonDir`). A `*BareRepositoryError` from it is returned
unchanged; any other error is wrapped as `resolve review mode repository
identity: <err>`.

- Write root (`cloneLocalRDDModeRoot(ctx, repo, create)`):
  `ensureRARSwitchRoot(common, common/lsh/review-mode/rar-authority/v1, create)`
  then `ensurePrivateRARDirectoryTree(that, that/rdd-mode, create)`; returns
  the `rdd-mode` directory.
- Read root (`cloneLocalRDDModeReadRoot`): if
  `common/lsh/review-mode/rar-authority` does not exist (an `lstat` that
  reports "not exist"), the clone holds no override and nothing is
  validated, not even the common directory's owner. Otherwise the root is
  resolved with `create = false`; "not exist" anywhere means no override;
  other errors are returned; a directory with no generation (head 0) means
  no override.

### 5.3 Reading the override

`readCloneLocalRDDOverrideHead(dir)`: head generation by scanning (3.2);
directory read errors other than "not exist" are returned; head 0 → not
present. Read `gen-<head padded>.json` with `readPrivateRARFile`: an
`*UnsafeRARPathError` is returned unchanged; any other read error →
`<ErrRDDModeCorrupt>: read generation <head>: <err>`; a parse failure →
`<ErrRDDModeCorrupt>: <err>`; a stored generation different from the head →
`<ErrRDDModeCorrupt>: generation <stored> is stored as <head>`. (Each wraps
`ErrRDDModeCorrupt` with `%w` and prints the cause with `%v`.)

### 5.4 `ResolveRDDMode`

Strict resolution first: cancelled context → `(failed closed default,
ctx.Err())`; global value not normalizable → `(failed closed global, err)`;
override read fails → `(failed closed clone_local, err)`; else
`rddModeStatus(global, record, present)`.

Then the global-off tolerance: when the strict resolution failed, the
context is not cancelled, and the global value normalizes to `off`, the
result is `rddModeStatus(off, none, false)` with no error — the override
failure is dropped because it cannot change an already-off answer. With
the global mode on or unset the failure stands. Reads never create files.

### 5.5 `AuthorizeRDDOperation`

Resolve (errors returned with their status). `read` and `abandon` always
pass. `start` and `mutate` pass when enabled, else return the status and
`&RDDDisabledError{Operation, Source: status.Source}`. Any other operation
→ `(failed closed with status.Source, "unknown receipt-driven development
operation %q")`.

`AuthorizeRDDCandidate(status)`: nil when enabled, else
`&RDDDisabledError{Operation: start, Source: status.Source}`. Candidate
authorship time is deliberately not considered.

### 5.6 `SetCloneLocalRDDMode`

In order:

1. Cancelled context → failed closed clone_local.
2. Map `mode` (5.1); error → failed closed clone_local.
3. Normalize the global value; error → failed closed global.
4. Strict resolution (5.4, without the tolerance). If it succeeded:
   - trimmed `expectedRevision` ≠ current revision (empty when no override)
     → `<ErrRDDModeRevisionMismatch>: expected %q but the clone-local head
     is %q` (the untrimmed expected value is printed), failed closed
     clone_local;
   - `mode` unset and global off → the current status (not failed closed)
     and `&RDDDisabledError{start, global}`; nothing is written. This
     applies even when the clone is already unset;
   - requested mode equals the current clone-local mode (`off`/`off` or
     unset/unset) → the current status, no error, nothing written.
5. If it failed with anything other than `ErrRDDModeCorrupt` → failed closed
   clone_local with that error. A corrupt override does not block the write
   (it is what the write repairs).
6. Write root with `create = true` (errors → failed closed clone_local).
7. Take the lock `rdd-mode/LOCK` through the package variable
   `acquireCloneLocalRDDModeLock` (production: `acquireRARAuthorityLock`);
   released on return.
8. Re-read the head under the lock. A corrupt head is treated as "no
   readable record": its generation number still comes from the scan, and
   the current revision is empty. Other errors → failed closed clone_local.
9. Trimmed expected ≠ current (under lock) → the mismatch error again.
10. Next generation = head + 1; above 999999999 → `clone-local review mode
    generation space is exhausted`.
11. Build the record: schema, generation, `previous_revision` = current
    revision (empty when none or corrupt), mode `off`/`inherit`,
    `recorded_at` = now in UTC formatted RFC 3339 with nanoseconds; set its
    revision (3.2); canonical bytes.
12. `publishPrivateRARImmutable(rdd-mode/gen-<padded>.json, bytes)`;
    errors → failed closed clone_local (a lost race surfaces as the slot
    conflict).
13. Return `rddModeStatus(global, record, true)`.

### 5.7 `CloneLocalRDDModeRecordPath`

Read-only: read root (5.2; "not exist" → `""`); no root → `""`; otherwise
the path of the head generation file, even when that file is unreadable.
Errors from the read root or the head scan are returned.

### 5.8 Consent latch

`RDDConsentAsked(ctx, repo)`: cancelled context → `(false, err)`; write
root with `create = false` (no existence pre-check, so an untrusted common
directory refuses even when nothing exists): "not exist" → `(false, nil)`,
other errors returned; `readPrivateRARFile(asked.json)`: "not exist" →
`(false, nil)`; other errors → `<ErrRDDConsentCorrupt>: <err>`; bytes
different from the payload → `<ErrRDDConsentCorrupt>: unexpected latch
content`; else `(true, nil)`.

`RecordRDDConsentAsked(ctx, repo)`: cancelled context → error; write root
with `create = true`; `publishPrivateRARImmutable(asked.json, payload)` —
idempotent; a latch with different bytes gives the slot conflict.

### 5.9 Filesystem effects summary

A first clone-local write on a fresh repository creates, under the Git
common directory, `lsh/` `0700`, `lsh/review-mode/` `0700`,
`…/rar-authority/` `0700`, `…/v1/` `0700`, `…/rdd-mode/` `0700`, the
`LOCK` file `0600` and `gen-0000000001.json` `0600`; nothing else. An
already existing `lsh/` keeps its mode (it is only owner-checked). Every
directory created is synced into its parent; each publication syncs its
directory. Reads create nothing.

## 6. Seam

Lists built mechanically by type-checking the module (all packages, test
files included) and recording every identifier whose object is declared in
a unit file and used from a file outside the unit, and the reverse.

### 6.1 Identifiers the unit defines and others use

**Used by production code outside the unit** (49 identifiers):

| Identifier | Used in |
|---|---|
| constants `RDDModeOn`, `RDDModeOff`, `RDDModeUnset`, `RDDModeSourceDefault`, `RDDModeSourceGlobal`, `RDDModeSourceCloneLocal`, `RDDModeStatusSchema`, `RDDOperationStart` | `internal/cli/review_mode.go` (`RDDModeOn` also `internal/tui/model_keys.go`, `internal/tui/screens/review_mode.go`) |
| `RDDOperationAbandon`, `RDDOperationMutate`, type `RDDOperation` | `internal/cli/review_kill_switch.go` (`RDDOperationAbandon` also `review_abandon.go`) |
| `RDDDeliveryDisabledUnmanaged`, `RDDDeliveryUnmanaged`, type `RDDDelivery` | `internal/cli/review_facade.go` (type also `review.go`) |
| types `RDDMode`, `RDDGlobalMode` (fields `Value`, `RecordedAt`), `RDDModeStatus` (all six fields), method `RDDModeStatus.Enabled` | `internal/cli` (`review_mode.go`, `review_facade.go`, `review_next_transition.go`, `review_status_contract.go`, `review_stop_hook.go`, `doctor_status.go`, `guard_signal.go`), `internal/tui` (`model.go`, `model_commands.go`, `model_keys.go`, `screens/review_mode.go`) |
| `ResolveRDDMode`, `SetCloneLocalRDDMode`, `AuthorizeRDDOperation`, `RDDConsentAsked`, `RecordRDDConsentAsked`, `RDDModeValueUnintelligible`, `CloneLocalRDDModeRecordPath` | `internal/cli/review_mode.go` (`ResolveRDDMode` also `review_stop_hook.go`; `AuthorizeRDDOperation` also `review_kill_switch.go`) |
| `ErrRDDModeCorrupt`, `ErrRDDModeUnknown` | `internal/cli/review_mode.go` (`errors.Is`) |
| `RDDDisabledError` | `internal/cli/review_operation_contract.go` (`errors.As`) |
| `UnsafeRARPathError` (fields `Path`, `Directory`), `PrivateModeIneffectiveError`, `UnsupportedAuthorityFilesystemError` and its `Error` method | `internal/cli/review_mode.go` (`errors.As`; the last also `review_stop_hook.go`) |
| `cloneLocalRDDModeRoot(ctx context.Context, repo string, create bool) (string, error)` | `review_session_permission.go` |
| `readPrivateRARFile(path string) ([]byte, error)`, `publishPrivateRARImmutable(path string, payload []byte) error` | `review_session_permission.go` |
| `createPrivateRARTempFile(dir string) (*os.File, error)`, `validatePrivateRARDirectory(path string) error` | `snapshot.go` |
| `rarPathUnsafe(path string, info fs.FileInfo) bool` | `snapshot_temp_base_unix.go` |
| `decodeStrictRARJSON(payload []byte, target any) error` | `candidate_decline.go` |

The CLI and TUI marshal and read `RDDModeStatus` by field, so its fields and
JSON tags are part of the contract.

**Package variables tests reassign** (keep the names, types and production
values):

| Variable | Type | Production value |
|---|---|---|
| `rarPrivateDirectoryMkdir` | `func(string, fs.FileMode) error` | `os.Mkdir` |
| `rarPrivateDirectoryChmod` | `func(string, fs.FileMode) error` | `repairPrivateRARDirectoryNoFollow` |
| `rarPOSIXPrivateModeIneffective` | `func(string) bool` | `posixPrivateModeIneffective` |
| `rarPOSIXFUSEProjectedOwnership` | `func(string) (bool, error)` | `posixFUSEProjectedOwnership` |
| `rarCurrentEUID` | `func() int` | `os.Geteuid` |
| `acquireCloneLocalRDDModeLock` | `func(context.Context, string) (*storeLock, error)` | `acquireRARAuthorityLock` |

The first three are also reached through `SetRARPrivateDirectoryPrimitivesForTest`
and `SetRARPrivateModeProbeForTest` (declared in
`rar_private_seam_export_test.go`, called from the external test package
`reviewtransaction_test` and from the internal-package rt_t14 contract test).

**Used only by existing tests** (besides the exported names above):
`RDDOperationRead`, `RDDModeSource`, `AuthorizeRDDCandidate`,
`ErrRDDDisabled`, `ErrRDDModeRepositoryForcedOn`,
`ErrRDDModeRevisionMismatch`, `RDDDisabledError` fields `Operation`,
`Source` and its `Error`, `PrivateModeIneffectiveError` fields `Path`,
`Directory` and its `Error`, `UnsupportedAuthorityFilesystemError` fields
`Path`, `Filesystem`, `Remote`, `Reason`, `rarAuthorityDirectory`,
`rddModeSwitchDirectory`, `errUnsafeRARAuthorityPath`,
`errFUSEProjectedRAROwnership`, `cloneLocalRDDOverrideHeadGeneration(dir
string) (int, error)`, `createPrivateRARDirectory(path string) (bool,
error)`, `formatRARAuthorityRefusal(path string) error`,
`posixPrivateModeIneffective(dir string) bool`,
`rarRepositoryDirectorySafe(path string, info fs.FileInfo) bool`,
`repairAndValidatePrivateRARDirectory(path string) error`.

**Additionally used by `rt_t14_contract_test.go`**: every constant of 2.1
(including the unused RAR schema constants and all `rddMode*` constants),
`ErrRARAuthorityConflict`, `ErrRARAuthorityCorrupt`, `ErrRARAuthorityStale`,
`ErrRDDConsentCorrupt`, `errRARAuthorityPathReplaced`, `rddConsentPayload`,
`RDDDelivery*` values, `UnsupportedAuthorityFilesystemContinuation`,
`RARAuthorityConflictError` (field `Slot`, `Error`), `UnsafeRARPathError`
(field `Cause`, `Error`), `PrivateModeIneffectiveError.Cause`,
`errFUSEProjectedRAROwnershipType` (fields `path`, `innerErr`, `Error`),
type `rddModeOverrideRecord` with fields `Schema`, `Generation`,
`PreviousRevision`, `Mode`, `RecordedAt`, `Revision` and method
`validate() error`, and these functions:

```go
func unsafeRARPathError(path string, directory bool) error
func validatePrivateRARFile(path string) error
func privateRARPathSafe(path string, info fs.FileInfo) bool
func createPrivateRARFile(path string) (*os.File, error)
func repairPrivateRARDirectoryNoFollow(path string, mode fs.FileMode) error
func ensureRARSwitchRoot(commonDir, root string, create bool) error
func ensurePrivateRARDirectoryTree(base, dir string, create bool) error
func acquireRARAuthorityLock(ctx context.Context, path string) (*storeLock, error)
func posixFUSEProjectedOwnership(string) (bool, error)
func normalizeRDDMode(value string) (RDDMode, error)
func cloneLocalRDDOverrideValue(mode RDDMode) (string, error)
func rddModeStatus(globalMode RDDMode, override rddModeOverrideRecord, present bool) RDDModeStatus
func failedClosedRDDModeStatus(source RDDModeSource) RDDModeStatus
func rddModeOverrideDigest(record rddModeOverrideRecord) (string, error)
func canonicalRDDModeOverridePayload(record rddModeOverrideRecord) ([]byte, error)
func parseRDDModeOverride(payload []byte) (rddModeOverrideRecord, error)
func rddModeGenerationName(generation int) string
func rddModeGenerationOf(name string) (int, bool)
```

In total 143 identifiers (fields and methods counted individually) cross the
unit boundary outward.

Every other name declared in the unit (`validatePrivateRARPath`,
`openRARPathNoFollow`, `validateRARRepositoryParent`,
`ensureRARDirectoryChain`, `refinePrivateModeRepairFailure`,
`privateOpenRARPathSafe`, `rarRepositoryOpenDirectorySafe`,
`rarRepositoryOwnerDescription`, `randomAuthorityToken`,
`acquirePrivateRARLocalStoreLock`, `acquireBoundedRARLock`,
`resolveRDDModeSources`, `rddOperationSubject`,
`reviewModeEnableForSource`, `cloneLocalRDDModeRootAt`,
`cloneLocalRDDModeIdentity`, `cloneLocalRDDModeReadRoot`,
`cloneLocalRDDModeLocationExists`, `readCloneLocalRDDOverride`,
`readCloneLocalRDDOverrideHead`) is internal to the unit and may be
restructured freely, subject to the deadcode rule of 6.5.

### 6.2 Identifiers the unit uses from the rest of the package (25)

Do not redefine these. `ErrConcurrentUpdate`, `SyncReviewDirectory`
(`store.go`); `storeLock` (fields `file`, `owner`, method `release`),
`storeLockOwner.OwnerID`, `newStoreLockOwner`, `storeLockBusyError`,
`AuthorityLockCancelledError` (field `Cause`), `AuthorityLockTimeoutError`
(field `Timeout`), `maintenanceLockTimeout` (`store_lock.go`);
`tryLockFile`, `unlockFile` (`store_lock_unix.go`); `secureOpenLockParent`,
`secureOpenLocalStoreLock` (`secure_open_unix.go`); `publishNoReplace`
(`publish_immutable_darwin.go`); `validSHA256` (`receipt.go`);
`OpenRepositoryIdentityLease`, `reviewRepositoryIdentityRecord` (field
`GitCommonDir`), `reviewRepositoryIdentityRecordFromLease`
(`repository_locator.go`); `BareRepositoryError` (`snapshot.go`).

### 6.3 File names and build constraints

Keep the six file names: `.deadcode-baseline.txt` and
`.refusal-ratchet-baseline.txt` key entries by file path, and the partition
plan names them. None has a `//go:build` line today; a rewrite may add none
(the `_unix`/`_other` names do not restrict anything).

### 6.4 Names declared by test files

Non-test code must not declare any top-level name declared by a `_test.go`
file of `package reviewtransaction` (`go vet` reports a collision): every
`Test…` name, every name starting with `contractT` (`contractT5…`,
`contractT9…`, `contractT11…`, `contractT14…`), and these 229 names
(generated mechanically from the current test files):

`DeriveHistoricalReviewRepositoryContextHandle`, `SetRARPrivateDirectoryPrimitivesForTest`, `SetRARPrivateModeProbeForTest`, `abandonAuthorizationActor`, `abandonAuthorized`, `abandonEntryAbsent`, `abandonFixtureRequest`, `abandonPerEligibility`, `abandonQuarantineCount`, `accountingOnlyEscalatedState`, `accountingRecoveryReferenceFixture`, `acknowledgedPredecessorFixture`, `admittedAdvisoryState`, `admittedArtifactFixture`, `admittedCandidateCausalArtifactFixture`, `admittedTwoFindingCandidateCausalArtifactFixture`, `aliasedSnapshotRepo`, `approvedCompactAcknowledgementFixture`, `approvedCompactBurnFixture`, `approvedCompactFixture`, `artifactSubjectFixture`, `assertActiveLensOrders`, `assertNameOnlyMedium`, `assertProcessBoundaryHigh`, `assertProcessBoundaryMedium`, `assertRepositoryIdentityStorageKey`, `assessUntrackedCandidate`, `authorityBytes`, `authorizeAbandon`, `authorizedPlanFixture`, `bindTargetedValidationForTest`, `breakRARPrivateDirectoryChmod`, `breakRARPrivateDirectoryMode`, `buildCommittedRange`, `buildCoverageFix`, `buildEmptyIndexCandidateTree`, `buildHeadIntendedCandidateTreeOldStyle`, `buildIssue1438Wrapper`, `cancelAfterChecksContext`, `candidateFile`, `canonicalTempDir`, `captureAdmittedCorrectionFinding`, `captureAndCompleteCompactReview`, `captureCompactLens`, `classifyMergeTreeWriteTreeProbe`, `cloneCompactRecoveredEvidence`, `commitSnapshotFile`, `compactAtomicRequestForState`, `compactAtomicStartFixture`, `compactAtomicStartHash`, `compactAtomicStartStore`, `compactLensCaptureRequest`, `compactReceiptGateAPIViolations`, `compactReceiptGateProductionFiles`, `compactRecoveryDispositionGapContainsString`, `compactReviewViewClassifications`, `compactReviewerCaptureFixture`, `compactSevereFindingForTest`, `completeAndReloadCompactReviewForTest`, `containsFold`, `correctedCompactTestState`, `correctedCompactTestStateWithIntended`, `correctedInspectionFixture`, `correctionContractionRecoveryFixture`, `correctionRequiredAuthorityFixture`, `correctionRequiredCompactAuthority`, `correctionScopeRecoveryFixture`, `countGitInvocations`, `coverageCorrectionFixture`, `createAtomicCompactAuthority`, `declaredIdentifiers`, `deref`, `derivePlanFixture`, `dispatchCaseLiterals`, `dispatchReachableVerbs`, `escalatedCompactAuthorityFixture`, `fakeUnixDirInfo`, `forgedRecoveryDescendant`, `forgedRecoveryPair`, `frozenCandidateGitDiff`, `frozenCandidatePathDiff`, `frozenCandidatePorcelainGitDiff`, `frozenCompactLedgerHash`, `gateWriteGuardCallExprName`, `gateWriteGuardFiles`, `gateWriteGuardForbidden`, `gitInvocationContains`, `gitOutputLimitDetails`, `gitSnapshot`, `gitSnapshotEmptyTree`, `gitSnapshotInput`, `gitSnapshotSucceeds`, `gitSnapshotWithoutLocalEnv`, `handBinding`, `hasAuthorityInventoryStatus`, `hash`, `highRiskCaptureAuthority`, `historicalReviewRepositoryContextFixture`, `indexFold`, `initRepositoryIdentityLeaseWorktree`, `initSnapshotRepo`, `initUnbornSnapshotRepo`, `injectRetiredCompactStateField`, `inspectNoError`, `inspectReadState`, `inspectRecoveryCycle`, `inspectRecoveryPair`, `inspectRecoverySuccessor`, `inspectedEdge`, `installLargeStderrGitAddShim`, `installShowObjectFormatRejectingGitShim`, `issue2995ApprovedLineage`, `issue2995Classify`, `issue2995EscalatedLineage`, `issue2995FixtureBytes`, `issue2995InjectStateFields`, `issue2995OutdateSnapshotIdentities`, `issue2995SHA`, `legacyDispatchFunctions`, `legacyLiveCompactV2MutationVerbs`, `legacyPreCutSnapshotIdentityForTest`, `legacyRetainedReadSymbols`, `legacyRetiredMutationVerbs`, `manifestPaths`, `mergeTreeProbeErr`, `mergeTreeProbeOnce`, `mergeTreeWriteTree`, `mustLoadCompactRecord`, `newCompactFixtureStateForTarget`, `newCompactReviewerCaptureFixture`, `newCompactTestState`, `newCompactTestStateWithIntended`, `newUnachievableLensFixtureState`, `nonBlockingFixtureFindings`, `openedPathIdentity`, `outdateCompactSnapshotIdentity`, `outdatedForeignLineage`, `overrideGitDirectoryOutputs`, `paddedPolicyModule`, `passingCoverageValidation`, `pendingCompactCorrection`, `persistCanonicalRejectedValidatorAuthority`, `persistEscalatedRecoveryFixture`, `persistHistoricalFailedValidatorAuthority`, `persistHistoricalOutOfGenesisCompactState`, `persistMixedOutcomeCorrectionAuthority`, `persistMixedOutcomeCorrectionAuthorityFrom`, `persistSemanticallyInvalidCompactState`, `poisonedRecoveryFixture`, `preContractFixtureAuthorization`, `preContractRecoveryFixture`, `preparedCandidateSnapshot`, `pristineReviewingFixture`, `probeCount`, `promotedCandidateFiles`, `pureMoveSnapshotForAgreement`, `quarantineEntriesForLineage`, `receiptFreeLastEventClosedCompactState`, `recoveredEvidenceSuccessor`, `recoveryAuthorizationFixture`, `recoveryChainFixture`, `reflectStringSliceEqual`, `renamedManifestFixture`, `reopenOneCapturedLens`, `requestContextFixtureState`, `requireAuthoritativeInventory`, `requireCompactRoleCount`, `requireMergeTreeWriteTree`, `requirePassivePredecessor`, `requireSnapshotGit`, `resetGitObjectFormatCapabilityCache`, `residueBytesForLineage`, `resolvedTempDir`, `retiredCompactReceiptGateAPI`, `retiredSnapshotIdentity`, `reviewAuthorityPaths`, `runSnapshotGit`, `sameDirectory`, `scanGateWriteGuardFile`, `scanShadowReadOnlySource`, `scanShadowReadOnlySourceFile`, `scanShadowReadOnlyTree`, `secureOpenLeafCall`, `secureOpenLeafConcurrentLifeline`, `secureOpenLeafInjectedFailureBound`, `secureOpenLeafResult`, `secureOpenLeafStuckBeforeEntryEnv`, `seedStoreResetCandidateView`, `seedStoreResetKillSwitch`, `seedStoreResetLineage`, `seedStoreResetLineageAt`, `shadowCallExprName`, `shadowMutatingTypeNames`, `shadowNamedType`, `shadowWritePrimitives`, `shortenMaintenanceLockTimeout`, `slicesContain`, `snapshotRepoTemplate`, `snapshotRepoTemplateDir`, `snapshotRepoTemplateErr`, `snapshotRepoTemplateOnce`, `sortTreeBlobsForTest`, `startReviewingCompactAuthority`, `startReviewingCompactFixture`, `startReviewingFixtureLineage`, `storeResetEntryByName`, `storeResetLshRoot`, `stubStoreResetAcquireLease`, `stubStoreResetRemoveTree`, `stubStoreResetRename`, `targetStatusCurrentChangesRequest`, `targetStatusOperationalFailureFixture`, `targetedValidationRequestFixture`, `targetedValidationRequestFixtureWithFrozenPolicy`, `threeNodeClosureFixture`, `tree`, `truncateCompactStateFile`, `twoNodeClosureFixture`, `unvalidatableGitCommonDir`, `validCompactSnapshot`, `waitForSecureOpenLeafCompletion`, `waitForSecureOpenLeafEntries`, `writeApprovedTargetStatusHistory`, `writeCompactFixtureRecord`, `writeFrozenCandidateHostileGitConfig`, `writeReclaimFixtureFile`, `writeSnapshotFile`, `writeStoreResetFile`, `writeTerminalTargetStatusAuthority`.

### 6.5 Source-scanning tests and baselines

- **Deadcode ratchet** (`scripts/deadcode-ratchet.sh`,
  `.deadcode-baseline.txt`, keyed by file and symbol):
  `internal/reviewtransaction/rdd_mode.go AuthorizeRDDCandidate` is
  baselined (reachable only from tests). Every other function of these files
  must stay reachable from `cmd/lsh`.
- **Refusal ratchet** (`internal/cli/refusal_resolution_ratchet_test.go`,
  `.refusal-ratchet-baseline.txt`; it scans this package). An
  `errors.New`/`fmt.Errorf` whose first argument is a literal without `%w`
  must name a CLI command, carry a `refusal:by-design <class>: <reason>`
  comment on its line or the line above, or be frozen in the baseline under
  its file and exact message (a frozen entry with no matching site fails).
  - Frozen today (each needs a site with exactly that literal in that
    file): `rar_authority_repository.go`: the five sentinel/decoder messages
    `RAR authority no longer matches native review authority`, `RAR
    authority payload contains multiple JSON values`, `RAR authority payload
    size is invalid`, `RAR authority repository is corrupt`, `RAR authority
    slot conflicts with an existing publication`. `rar_path_safety.go`:
    `RAR authority file exceeds size limit`, `RAR authority file size is
    invalid`, `RAR authority path changed during access`, `RAR authority
    root escapes the Git common directory`, `RAR authority root is not the
    canonical Git-common-dir path`, `RAR immutable payload size is invalid`,
    `RAR private directory escapes repository root`, `cannot allocate
    private RAR temporary file`. `rdd_mode.go`: `clone-local review consent
    latch is corrupt`, `clone-local review mode generation space is
    exhausted`, `clone-local review mode override is corrupt`, `clone-local
    review mode override may only disable`, `clone-local review mode record
    is not canonical`, `clone-local review mode revision does not match its
    content`, `clone-local review mode revision mismatch`, `invalid
    clone-local review mode generation`, `invalid clone-local review mode
    predecessor revision`, `invalid clone-local review mode revision`,
    `invalid clone-local review mode schema`, `unknown review mode value`.
  - By-design markers today: `errUnsafeRARAuthorityPath`
    (`rar_path_safety.go`, world-action); `ErrRDDDisabled` (`rdd_mode.go`,
    human-authority); `unknown receipt-driven development operation %q`
    (`rdd_mode.go`, world-action).
  - Outside the ratchet: messages built with `%w`, and `fmt.Sprintf` error
    texts of the error types.
- **Named continuations** (`internal/cli/review_named_continuation_test.go`
  parses every string literal of this package's production files): each
  review continuation (the binary name, `review`, a verb, flags) it finds
  must name flags that the real flag set
  of that verb accepts. The unit's literals name `mode enable --scope=…`
  (assembled from a literal ending in `enable --scope=`) and `mode
  disable --scope global`. Keep any such literal valid.
- **Guard-population** (`internal/cli/guard_population_test.go`): no
  marker in these files.
- **`TestCompactReceiptAndGateAPIsAreAbsentFromProductionPackages`**,
  `review_pre_pr_composition_deletion_test.go`,
  `review_candidate_decline_downgrade_test.go` and
  `review_integration_contract_guard_test.go` scan every production file of
  the package for retired names; the unit uses none.
- `internal/gofmtcheck` requires gofmt-clean files.

## 7. Dependencies on other packages

| Package | Used for |
|---|---|
| `golang.org/x/sys/unix` | `Open` with `O_RDWR|O_CREAT|O_EXCL|O_CLOEXEC|O_NOFOLLOW` mode `0600`; `Openat` with `O_RDONLY|O_CLOEXEC|O_NOFOLLOW[|O_DIRECTORY]`; `Close` |
| `syscall` | `Stat_t.Uid` from `FileInfo.Sys()` |
| `internal/pathquote` | `Quote` in `UnsupportedAuthorityFilesystemError.Error` |
| standard library | `os`, `io`, `io/fs`, `path/filepath`, `encoding/json`, `crypto/sha256`, `encoding/hex`, `bytes`, `strconv`, `strings`, `time`, `context`, `errors`, `fmt` |

## 8. Tests

Existing tests around the unit: `rdd_mode_test.go`,
`rdd_mode_off_test.go`, `rdd_mode_continuation_test.go`,
`rar_path_safety_create_rollback_unix_test.go`,
`rar_path_safety_fuse_unix_test.go`,
`rar_path_safety_private_mode_capability_unix_test.go`,
`rar_unsupported_filesystem_test.go`, `review_session_permission_test.go`,
`new_lineage_switch_identity_test.go`, the external-package
`review_mode_*_cli_unix_test.go`, and the `internal/cli` review-mode tests.

Added: `internal/reviewtransaction/rt_t14_contract_test.go` (15 tests,
`TestContractT14…`). It pins every constant, sentinel and error-type
message (including all `RDDDisabledError` shapes and the four unsupported
filesystem subjects); the strict decoder table; the override record bytes,
its digest against an independent recomputation and two literal values,
every validation and canonicality refusal, generation naming and parsing;
the normalization, override-value and decision tables and the status JSON;
operation authorization on a temporary repository; the full clone-local
lifecycle (paths, modes, lock payload, compare-and-set, no-op writes,
global-off clearing refusal, record path); damage handling (corrupt head
and its repair, generation mismatch, unsafe head, signed generation name,
exhausted generation space); the consent latch; and the path-safety
refusals: symlinked file and directory components, a symlinked common
directory, group/other mode bits on files and directories, FIFOs and
directories read as files, size limits, immutable publication and
conflicts, the switch-root chain (escape, non-canonical root, creation
modes, empty-directory repair, populated-directory refusal, private-mode
capability diagnosis), foreign ownership through `rarCurrentEUID` and the
FUSE hook, the existence pre-check, the mkdir/chmod primitives, and the
lock (timeout, cancellation, unsafe lock file, shared directory).

### Not pinned by a test

- Wrong ownership of private files and real `chown`: tests cannot create a
  file owned by another uid without root; the private checks use the real
  euid, which the test hook does not reach.
- The "changed during access" races (`errRARAuthorityPathReplaced`): need a
  concurrent replacement between two system calls.
- `publishNoReplace` exists-race and fallback copy; `fsync`/directory sync
  failures; the 100-collision temporary-name exhaustion.
- A real FUSE mount or a filesystem that ignores modes (only reproduced
  through the hooks).
- A bare repository (the `BareRepositoryError` pass-through).

## 9. Defects and oddities (pinned as-is)

1. **Signed generation names count**: `gen-+000000005.json` parses as
   generation 5 (the parser accepts a sign), so it can become the head; the
   reader then looks for `gen-0000000005.json` and reports the override
   corrupt (`read generation 5: lstat …: no such file or directory`).
2. **Two different euid sources**: repository parents compare against the
   hookable `rarCurrentEUID`, private paths and the repair against the real
   `os.Geteuid()`.
3. **Shared ancestors are created private but checked loosely**: a missing
   `lsh/` or `lsh/review-mode/` is created `0700` and must validate as
   private, while an existing one only needs the right owner (any mode,
   even `0777`).
4. **Dead vocabulary**: `RARVerificationAuthoritySchema`,
   `RARNativeReceiptSchema`, `rarAuthorityIndexSchema`,
   `rarAuthorityDigestDomain`, `ErrRARAuthorityCorrupt`,
   `ErrRARAuthorityStale` are used by no code.
5. **Unreachable refusals**: `UnsupportedAuthorityFilesystemError` is never
   constructed in production (its text still speaks of Windows ownership
   and NTFS/ReFS), and the FUSE refusal is unreachable because the only
   FUSE probe always answers false.
6. **The consent read has no existence pre-check**: with an untrusted Git
   common directory, `RDDConsentAsked` refuses even when no state exists,
   while `ResolveRDDMode` answers "no override".
7. **Clearing under a global OFF is refused as a start** and returns the
   current status (not a failed-closed one), even when the clone is already
   clear.
8. **The mismatch message prints the untrimmed expected revision** while
   the comparison trims it.
9. **A cancelled context defeats the global-off tolerance**: `ResolveRDDMode`
   returns the error even when the global mode is off.
10. **An exhausted generation space cannot be cleared or repaired**; the
    switch is stuck at its last generation.
11. **The validator accepts any RFC 3339 offset**; only the canonical byte
    comparison and the digest reject a re-spelled timestamp.
12. **`validatePrivateRARFile` accepts FIFOs and sockets** (it checks only
    "not a directory"), while the reader requires a regular file.
13. **A cancelled context still makes one lock attempt** before the bounded
    wait reports cancellation.
14. **Unknown JSON fields are refused** in override records (strict
    decoder), but the status record is never read back by this unit.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/cli/guard_population_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/cli/claude_global_guidance_helpers_test.go`, `internal/cli/claude_module_lifecycle_test.go`, `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go` and 137 more in `internal/cli/` |
| `internal/cli/refusal_resolution_ratchet_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/cli/claude_global_guidance_helpers_test.go`, `internal/cli/claude_module_lifecycle_test.go`, `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go` and 137 more in `internal/cli/` |
| `internal/cli/review_candidate_decline_downgrade_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/cli/claude_global_guidance_helpers_test.go`, `internal/cli/claude_module_lifecycle_test.go`, `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go` and 137 more in `internal/cli/` |
| `internal/cli/review_integration_contract_guard_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/cli/claude_global_guidance_helpers_test.go`, `internal/cli/claude_module_lifecycle_test.go`, `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go` and 137 more in `internal/cli/` |
| `internal/cli/review_named_continuation_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/cli/claude_global_guidance_helpers_test.go`, `internal/cli/claude_module_lifecycle_test.go`, `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go` and 137 more in `internal/cli/` |
| `internal/cli/review_pre_pr_composition_deletion_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/cli/claude_global_guidance_helpers_test.go`, `internal/cli/claude_module_lifecycle_test.go`, `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go` and 137 more in `internal/cli/` |
| `internal/cli/review_session_permission_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/reviewtransaction/new_lineage_switch_identity_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/rar_path_safety_create_rollback_unix_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/rar_path_safety_fuse_unix_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/rar_path_safety_private_mode_capability_unix_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/rar_unsupported_filesystem_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/rdd_mode_continuation_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/rdd_mode_off_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/rdd_mode_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/review_session_permission_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
