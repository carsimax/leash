# Package `internal/reviewtransaction`, unit T13 — behavior specification

Import path: `github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction`

Files of this unit (all `package reviewtransaction`): `store_lock.go`,
`store_lock_unix.go`, `store_reset.go`, `secure_open.go`,
`secure_open_unix.go`, `secure_open_directory_darwin.go`,
`secure_open_leaf_darwin.go`. Build constraints are in section 3.6. The rest
of the package is not part of the unit and must keep compiling against it;
section 6 lists what it, `internal/cli`, `internal/tui`, `internal/app`,
`internal/filecoord`, `internal/statecoord` and the tests rely on. See
`docs/specs/go/large-packages-partition.md` for the unit plan.

## 1. Purpose

The unit owns the advisory file locks every review writer takes, the
no-follow open that reaches a lock file without traversing a symlink, and the
clone-scoped "store reset" that removes accumulated review lineage state.

| Part | File | What it does |
|---|---|---|
| Store lock | `store_lock.go` | per-store exclusive lock with an owner payload; for a path under an authority root it first takes the shared maintenance lease |
| Maintenance lease | `store_lock.go` | bounded shared/exclusive lease on `REVIEW-MAINTENANCE.lock`, polled every 10 ms up to `maintenanceLockTimeout` |
| Authority file lock | `store_lock.go` | the same exclusive lock exported for other packages, without a lease |
| Error vocabulary | `store_lock.go` | timeout, cancellation, contention and pre-acquisition errors |
| `flock` primitives | `store_lock_unix.go` | `tryLockFile`, `tryLockFileMode`, `unlockFile` |
| Secure open | `secure_open.go`, `secure_open_unix.go`, `secure_open_directory_darwin.go`, `secure_open_leaf_darwin.go` | test hook, the descriptor walk (`secureOpenLockParent`), the leaf open with ENOENT retry, the Darwin search-only directory flags |
| Store reset | `store_reset.go` | `SurveyReviewStore` (read-only preview) and `ResetReviewStore` (removal under the exclusive lease) |

Dependencies on other packages: standard library and `golang.org/x/sys/unix`
(section 7).

## 2. API

### 2.1 Constants

```go
const storeLockSchema = "lsh.review-store-lock/v1"

type maintenanceLockMode bool
const (
	maintenanceShared    maintenanceLockMode = false
	maintenanceExclusive maintenanceLockMode = true
)

const StoreResetReportSchema = "lsh.review-store-reset/v1"
const (
	StoreResetPreview = "preview"
	StoreResetApplied = "reset"
)
const storeResetIdentitySlack = 8 * time.Second   // time.Duration
const storeResetStagingPrefix = ".store-reset-"

// Darwin only (secure_open_directory_darwin.go):
const darwinOSearch = 0x40000000 | unix.O_DIRECTORY   // = 0x40100000, Darwin O_SEARCH
```

`darwinOSearch` is the Darwin kernel's `O_SEARCH` (`O_EXEC` bit `0x40000000`
plus `O_DIRECTORY` `0x100000`), spelled numerically because
`golang.org/x/sys/unix` does not define it for Darwin.

### 2.2 Error values

```go
var ErrAuthorityLockTimeout   = errors.New("authority lock acquisition timed out")
var ErrAuthorityLockCancelled = errors.New("authority lock acquisition cancelled")
var ErrStoreLockContended     = errors.New("authoritative review store advisory lock is held")
```

`ErrStoreLockContended` means "the non-blocking lock call refused, the guarded
body never ran". It is deliberately narrower than `ErrConcurrentUpdate`
(`store.go`, text `review transaction changed concurrently`), which every
compare-and-swap refusal in the package also uses.

### 2.3 Error types

| Type | Receiver | `Error()` | Unwrap |
|---|---|---|---|
| `AuthorityLockTimeoutError{Timeout time.Duration}` | pointer | `authority lock acquisition timed out after <Timeout>` (`time.Duration.String`, e.g. `after 2s`, `after 150ms`, `after 1.5s`) | `Unwrap() error` → `ErrAuthorityLockTimeout` |
| `AuthorityLockCancelledError{Cause error}` | pointer | nil `Cause` → `authority lock acquisition cancelled`; else `authority lock acquisition cancelled: <Cause>` | `Unwrap() []error` → `[ErrAuthorityLockCancelled]` or `[ErrAuthorityLockCancelled, Cause]` |
| `storeLockBusyError struct{}` | value | `review transaction changed concurrently: authoritative review store advisory lock is held; persisted PID and host metadata are not current-holder proof` (built from `ErrConcurrentUpdate`'s text) | `Unwrap() []error` → `[ErrStoreLockContended, ErrConcurrentUpdate]` in that order |
| `StoreLockPreAcquisitionError{Err error}` | pointer, nil-safe | nil receiver or nil `Err` → `review store lock could not be acquired`; else `review store lock could not be acquired: <Err>` | `Unwrap() error` → `Err` (nil for a nil receiver) |
| `StoreResetInFlightError{Repository string; Lineages []StoreResetLineage}` | pointer | see 4.10 | none |
| `StoreResetIncompleteError{Skipped []StoreResetEntry; Residue string}` | pointer | see 4.12 | none |

`StoreLockPreAcquisitionError` classifies "failed before the lock was held,
nothing was mutated" (directory creation, the secure open walk, a failing
lock call). `internal/cli/review_operation_contract.go` tests
`errors.Is(err, ErrStoreLockContended)` and `errors.As` to the timeout,
cancellation and pre-acquisition types, and calls the pre-acquisition
`Error`; the contention, timeout, cancellation and pre-acquisition errors
must stay distinguishable that way (an environmental refusal never matches
`ErrConcurrentUpdate` or `ErrStoreLockContended`).

### 2.4 Lock types

```go
type storeLockOwner struct {
	Schema     string    `json:"schema"`
	OwnerID    string    `json:"owner_id"`
	PID        int       `json:"pid"`
	Host       string    `json:"host"`
	AcquiredAt time.Time `json:"acquired_at"`
}

type storeLock struct {
	file        *os.File
	owner       storeLockOwner
	maintenance *MaintenanceLock
}

type MaintenanceLock struct{ lock *storeLock }
type AuthorityFileLock struct{ lock *storeLock }

type secureOpenLeafOperation func(parentFD int, name string, flags int, mode uint32) (int, error) // Darwin file
```

### 2.5 Store reset types

```go
type StoreResetEntry struct {
	Name    string `json:"name"`
	Path    string `json:"path"`
	Reason  string `json:"reason"`
	Present bool   `json:"present"`
	Files   int    `json:"files"`
	Bytes   int64  `json:"bytes"`
	Removed bool   `json:"removed"`
	Skipped string `json:"skipped,omitempty"`
}

type StoreResetLineage struct {
	LineageID  string `json:"lineage_id"`
	State      State  `json:"state,omitempty"`
	Unreadable string `json:"unreadable,omitempty"`
}

type StoreResetReport struct {
	Schema              string                         `json:"schema"`
	Operation           string                         `json:"operation"`
	Repository          string                         `json:"repository"`
	StoreRoot           string                         `json:"store_root"`
	Removable           []StoreResetEntry              `json:"removable"`
	Preserved           []StoreResetEntry              `json:"preserved"`
	Unrecognized        []StoreResetEntry              `json:"unrecognized"`
	InFlight            []StoreResetLineage            `json:"in_flight"`
	Settled             int                            `json:"settled_lineages"`
	RemovedFiles        int                            `json:"removed_files"`
	RemovedBytes        int64                          `json:"removed_bytes"`
	Residue             string                         `json:"residue,omitempty"`
	UnrestoredAdminDirs []StoreResetUnrestoredAdminDir `json:"unrestored_admin_dirs,omitempty"`
	Complete            bool                           `json:"complete"`
}

type StoreResetUnrestoredAdminDir struct {
	Original string `json:"original"`
	Staged   string `json:"staged"`
}

type StoreResetRequest struct {
	IncludeInFlight       bool
	IncludeAdapterReviews bool
}

type storeResetTarget struct {   // unexported, all fields unexported
	name           string
	parts          []string
	reason         string
	candidateViews bool
	optIn          bool
	withheldReason string
}
type storeResetStagedAdminDir struct{ original, staged string }
type storeResetStateRecord struct {
	State struct {
		LineageID string `json:"lineage_id"`
		State     State  `json:"state"`
	} `json:"state"`
}
```

Field order and JSON tags are part of the contract: the CLI embeds the
report in its `lsh.review-store-reset-result/v1` JSON output and the tests
compare that output by prefix; the TUI renders it field by field.

## 3. Formats

### 3.1 Store lock file content

While held, a store lock file contains exactly one line: the compact
`encoding/json` encoding of `storeLockOwner` followed by `\n`:

```
{"schema":"lsh.review-store-lock/v1","owner_id":"<32 lowercase hex>","pid":<os.Getpid()>,"host":"<os.Hostname() or unknown>","acquired_at":"<UTC RFC 3339 with nanoseconds, Z suffix>"}
```

- `owner_id`: hex of 16 bytes from `crypto/rand`, fresh per acquisition.
- `host`: `os.Hostname()`, or the literal `unknown` when that fails.
- `acquired_at`: `time.Now().UTC()`, marshalled by `time.Time`
  (`2026-01-02T03:04:05.000000006Z` style; trailing zeros dropped).

After `release` the file exists and is empty (0 bytes). The file is never
deleted by this unit. `status.go` reads this payload with
`DisallowUnknownFields`, requires exactly one JSON value, the schema above,
non-blank `owner_id` and `host`, `pid > 0` and a non-zero `acquired_at`; an
empty file means "released". The five keys are therefore on-disk contract.
The payload is a hint only: ownership is the kernel `flock`, never the PID.

### 3.2 Maintenance lease file

`<git-common-dir>/lsh/REVIEW-MAINTENANCE.lock` for every production caller.
Created `0600` (subject to the umask) when missing, never written; its
content is ignored on acquisition. Release truncates it to 0 bytes (because
the lease is a `storeLock`), even for a shared holder.

### 3.3 Store root layout seen by the reset

The store root is `<git-common-dir>/lsh` (for a linked worktree, the
primary's common directory). Categories, in report order:

Removable (the inclusion list `storeResetRemovableTargets`, in this order):

| Name (= Path) | Reason (exact) | Flags |
|---|---|---|
| `candidate-views` | `per-candidate repository checkouts materialized for reviewer inspection; regenerated on demand and the largest consumer of disk` | candidate views |
| `review-transactions/v1` | `legacy per-lineage authority event chains; read-only in current builds` | |
| `review-transactions/v2` | `compact per-lineage authority records, receipts, and captured reviewer results` | |
| `review-transactions/quarantine` | `audited residue of lineages already discarded by reclaim or abandon` | |
| `review-transactions/effect-markers` | `per-lineage delivery idempotence markers; meaningless once their lineage is gone` | |
| `reviews` | `review graph store written by a host adapter, outside this command's lease and in-flight coverage; removed only because --include-adapter-reviews was given` | opt-in |

Withheld reason of `reviews` (used when not opted in): `review graph store a
host adapter writes and this command cannot vouch for: REVIEW-MAINTENANCE.lock
does not cover it and the in-flight refusal never reads it, so a default run
cannot tell a dead graph from a live review; pass --include-adapter-reviews to
remove it anyway`.

Preserved (the exclusion list `storeResetPreservedTargets`, in this order):

| Name (= Path) | Reason (exact) |
|---|---|
| `review-mode` | `the receipt-driven-development kill switch and its consent latch: a user preference, not lineage state` |
| `review-transactions/rar-authority` | `holds the pre-#2882 copy of that same kill switch; no longer read or written, kept because it records a user decision` |
| `sdd-runtime` | `legacy attempt state keyed by change name rather than by review lineage; removing it would lose in-flight attempts` |
| `defect-reports` | `diagnostic reports that may not have been filed upstream yet; evidence this command cannot regenerate` |
| `review-artifacts` | `no lsh code writes or reads this path, so its contents were placed by hand; a reset never removes what the product did not create` |
| `REVIEW-MAINTENANCE.lock` | `the advisory maintenance lease this operation itself holds; it carries no lineage state and is recreated on demand` |

Unrecognized reasons: `staging residue from an interrupted review store
reset` (a root entry whose name starts with `.store-reset-`) and `not covered
by this command's inclusion or exclusion list` (anything else).

Lineage records read by the reset: `<root>/review-transactions/v2/<lineage>/review-state.json`
(`compactStateFileName`), only the `state.state` value.

### 3.4 Staging layout

`os.MkdirTemp(<root>, ".store-reset-")`: a directory `<root>/.store-reset-<random>`
with mode `0700`. Inside it a removed category is named after its `Path`
with every `/` replaced by `-` (`candidate-views`, `review-transactions-v1`,
`review-transactions-v2`, `review-transactions-quarantine`,
`review-transactions-effect-markers`, `reviews`), and a staged worktree
administrative directory is named `worktrees-<view name>`.

### 3.5 System calls of the secure open

| Step | Call | Flags | Mode |
|---|---|---|---|
| anchor | `unix.Open(anchor, …)` | `secureDirectoryOpenFlags()` = `0x40000000 \| O_DIRECTORY \| O_CLOEXEC` (no `O_NOFOLLOW`) | 0 |
| each component below the anchor | `unix.Openat(dirfd, component, …)` | `secureDirectoryOpenFlags() \| O_NOFOLLOW` | 0 |
| leaf | `unix.Openat(parentfd, base, …)` | `O_RDWR \| O_CREAT \| O_CLOEXEC \| O_NOFOLLOW \| O_NONBLOCK` | `0600` (umask applies on creation) |
| check | `unix.Fstat(fd)` | only `Mode & S_IFMT == S_IFREG` is checked | |
| lock | `syscall.Flock(fd, LOCK_EX\|LOCK_NB)` (or `LOCK_SH\|LOCK_NB`) | | |
| unlock | `syscall.Flock(fd, LOCK_UN)` | | |

The directory flags open for search only: since macOS 13 an `O_EXEC`
directory open needs only execute (search) permission, so a search-only
(`0111`) ancestor is traversable. No other descriptor check is made: no
owner, no permission bits, no link count, no device/inode comparison with a
previous `stat`. `O_NONBLOCK` keeps a FIFO leaf from blocking the open; it
stays set on the descriptor. There is no `O_EXCL`: an existing regular file
is reused with its mode and content intact until the payload is written.

The maintenance lease does not use this walk: it uses `os.Lstat` and
`os.OpenFile(path, O_RDWR|O_CREATE, 0600)` (4.5).

### 3.6 Build constraints

No file has a `//go:build` line. `secure_open_directory_darwin.go` and
`secure_open_leaf_darwin.go` are Darwin-only by file name and are the only
definitions of `darwinOSearch`, `secureDirectoryOpenFlags`,
`secureOpenLeafOperation`, `secureOpenLocalStoreLockLeaf` and
`secureOpenLocalStoreLockLeafWith`, which `secure_open_unix.go` calls; so,
like the rest of the package (T12 3.9), the unit builds only on Darwin.
`store_lock_unix.go` and `secure_open_unix.go` carry no constraint (`_unix`
is not a file-name constraint). Keep it that way.

## 4. Behavior

### 4.1 `flock` primitives (`store_lock_unix.go`)

- `tryLockFileMode(file, exclusive)`: one `syscall.Flock(int(file.Fd()),
  LOCK_EX|LOCK_NB)` (or `LOCK_SH|LOCK_NB` when `exclusive` is false). Nil →
  `(true, nil)`. An error matching `EWOULDBLOCK` or `EAGAIN` (`errors.Is`) →
  `(false, nil)`. Any other error → `(false, err)` with the raw
  `syscall.Errno`; there is no retry, so `EINTR` is returned as an error. A
  closed file gives `(false, EBADF)`.
- `tryLockFile(file)` = `tryLockFileMode(file, true)`.
- `unlockFile(file)` = `syscall.Flock(fd, LOCK_UN)`, raw error (unlocking
  an unlocked descriptor is nil; a closed file gives `EBADF`).

`flock` locks belong to the open file description: two separate opens of the
same file in one process conflict; re-locking through the same handle is
not contention (it succeeds, converting the mode).

### 4.2 Secure open (`secureOpenLocalStoreLock(path) (*os.File, error)`)

1. Call the test hook `secureOpenLocalStoreLockBeforeOpen(path)` if non-nil,
   with `path` exactly as given.
2. `filepath.Abs(path)` (error returned as is).
3. Anchor: `secureLockRoot(abs)` (4.4); when it reports none, `/`.
4. `secureOpenLockParent(anchor, filepath.Dir(abs))` (4.3); error returned
   as is.
5. Leaf: `secureOpenLocalStoreLockLeaf(parentFD, filepath.Base(abs), flags,
   0o600)` with the flags of 3.5. The parent descriptor is closed (deferred)
   on every path after step 4.
6. `unix.Fstat` of the leaf; error → close the leaf, return the raw error.
   Not `S_IFREG` → close the leaf, return
   `fmt.Errorf("review store lock %q is not a regular file", path)` (the path
   as given, not the absolute one).
7. Return `os.NewFile(fd, path)`: `Name()` is the path exactly as given
   (`dir/./LOCK` stays `dir/./LOCK`).

Errors from the system calls are bare `syscall.Errno` values (not
`*fs.PathError`): a symlinked leaf gives `ELOOP`; a symlinked directory
component gives `ENOTDIR` (`O_DIRECTORY` on the unfollowed link); a
directory leaf gives `EISDIR`; a missing component gives `ENOENT`. Nothing
is created behind a refused symlink. A FIFO or other non-regular leaf is
opened (non-blocking) and then refused by step 6; a missing leaf is created
as an empty `0600` regular file even if a later step fails.

`secureOpenLocalStoreLockLeaf(parentFD, name, flags, mode)` =
`secureOpenLocalStoreLockLeafWith(…, unix.Openat)`. `…With` calls the
operation up to three times: it returns after the first call whose error is
nil or does not match `unix.ENOENT` (`errors.Is`, so wrapped forms count),
and after the third call whatever it returned. No sleep between attempts. A
persistent ENOENT therefore yields `(fd from the third call, ENOENT)`. Every
call receives the same arguments.

### 4.3 Descriptor walk (`secureOpenLockParent(root, path string) (int, error)`)

Returns an open descriptor for the directory `path` itself (not its parent;
the name refers to its role as the lock's parent). Callers close it.

1. `rel, err := filepath.Rel(root, path)`. When `err == nil`, `rel != ".."`,
   `rel` does not start with `../` and is not absolute: anchor = `root`,
   relative = `rel` (cleaned by `Rel`). Otherwise (not under `root`, or
   `Rel` failed, e.g. one side relative): anchor = `/`, relative = `path`
   with one leading `/` removed, **as spelled** (not cleaned; a relative
   `path` is thus resolved from `/`).
2. `unix.Open(anchor, secureDirectoryOpenFlags(), 0)` — the anchor itself is
   opened without `O_NOFOLLOW`, so a symlinked anchor is followed. Error →
   `(-1, err)`.
3. relative `.` → return the anchor descriptor.
4. Split relative on `/`; skip empty and `.` components; for each other
   component (including a literal `..`) `unix.Openat(fd, component, flags |
   O_NOFOLLOW, 0)`; on error close the current descriptor and return `(-1,
   err)`; on success close the previous descriptor and continue.
5. Return the last descriptor (close-on-exec set).

Confirmed for callers: `secureOpenLockParent("/", dir)` (used by
`rar_path_safety_unix.go` with `filepath.Dir` of an absolute path) returns a
descriptor for `dir` itself, refusing any symlink in `dir`'s components below
`/`. On macOS this means a `/var/…` or `/tmp/…` spelling is refused
(`ENOTDIR`), because `/var` and `/tmp` are symlinks; callers canonicalize
first.

### 4.4 Authority root detection

Both functions scan the ancestors of `filepath.Clean(path)` starting at
`filepath.Dir` of it, up to the filesystem root (or `.` for a relative
path), looking for a directory named `review-transactions` whose parent is
named `lsh` (the authority root).

- `secureLockRoot(path) (string, bool)`: none → `("", false)`; more than one
  → `("", false)`; exactly one → `(Dir(Dir(authorityRoot)), true)`, i.e. the
  Git common directory (`.` for a relative `lsh/review-transactions/…`).
- `maintenanceLockPathForStoreLock(path) (string, error)`: none → `("",
  nil)`; more than one → `review store lock path has ambiguous authority
  roots`; one → `filepath.Rel(authorityRoot, cleanPath)` must succeed and
  not be `.`, `..` or under `../`, else `review store lock path escapes
  canonical authority` (unreachable, since the root is a proper ancestor);
  result `<Dir(authorityRoot)>/REVIEW-MAINTENANCE.lock`, i.e.
  `<common>/lsh/REVIEW-MAINTENANCE.lock`.

Examples: `/c/lsh/review-transactions/v2/x/LOCK` → lease
`/c/lsh/REVIEW-MAINTENANCE.lock`, anchor `/c`;
`/c/lsh/review-transactions/LOCK` → same; the directory
`/c/lsh/review-transactions` itself, `/c/other/review-transactions/LOCK` and
`/state/LOCK` → none; `/c/lsh/review-transactions/x/lsh/review-transactions/LOCK`
→ ambiguous.

### 4.5 Maintenance lease

`ensureMaintenanceLockPath(path)`:

1. Not absolute → `fmt.Errorf("maintenance lock path %q must be absolute", path)`.
2. From `Dir(path)` upward, `os.Lstat` until the first existing entry: if it
   is a symlink or not a directory → `maintenance authority component %q is
   not a directory` (that entry); a "not exist" error moves up; any other
   error (for example `ENOTDIR` for a name below a regular file) is returned
   raw (`*fs.PathError`, op `lstat`); reaching `/` with nothing existing
   returns the last error.
3. `os.MkdirAll(Dir(path), 0o755)` (umask applies); error raw.
4. From `Dir(path)` up to `/` inclusive, every component must `Lstat` as a
   non-symlink directory, else `maintenance authority component %q is
   unsafe` (the first failing one). Directories created in step 3 stay.
   It never creates the lock file.

`acquireMaintenanceLock(ctx, path, mode)` =
`acquireMaintenanceLockInternal(ctx, path, mode, false)`:

1. `ensureMaintenanceLockPath`; error returned.
2. Start a timer of `maintenanceLockTimeout` (read once, per call).
3. Loop:
   1. `ctx.Err()` set → `&AuthorityLockCancelledError{Cause: ctx.Err()}`.
   2. `os.Lstat(path)`: an error other than not-exist → raw; an existing
      symlink or non-regular entry → `maintenance lock is not a regular
      file`.
   3. `os.OpenFile(path, O_RDWR|O_CREATE, 0o600)` (a fresh descriptor each
      pass; follows symlinks, but step 2 just refused one); error raw.
   4. `tryLockFileMode(file, bool(mode))`; error → close, return raw.
   5. Locked → lease `&MaintenanceLock{lock: &storeLock{file: file}}` (no
      owner payload is written; existing bytes are left). Then, unless
      `allowPreparedBatch`, when `filepath.Base(path) ==
      "REVIEW-MAINTENANCE.lock"`: `ensureNoPreparedCompactBatchReconciliation(<Dir(path)>/review-transactions)`
      (other file: refuses with `ErrCompactBatchReconcilePrepared` when
      `batch-reconcile-journal.json` exists there); on error the lease is
      released (which truncates the file) and the error returned. Return
      the lease.
   6. Busy → close the file, then wait on whichever comes first:
      `ctx.Done()` → `&AuthorityLockCancelledError{Cause: ctx.Err()}`; the
      timer → `&AuthorityLockTimeoutError{Timeout: maintenanceLockTimeout}`;
      10 ms → next pass.

So the effective bound is the smaller of the context deadline and
`maintenanceLockTimeout` (2 s), including for `context.Background()`. A
context already done fails before any lock file is created (the directory
chain of step 1 is still prepared). `allowPreparedBatch` is always false in
production.

`AcquireReviewMaintenanceExclusive(ctx, repo)`: a context without a
deadline → `maintenance lock requires a context deadline` (nothing touched);
`reviewAuthorityRoot(ctx, repo)` (T12; requires the worktree root itself, a
nested directory fails) error returned raw; then the exclusive lease on
`<Dir(authorityRoot)>/REVIEW-MAINTENANCE.lock` =
`<common>/lsh/REVIEW-MAINTENANCE.lock`. It creates `<common>/lsh` and the
lock file but not `review-transactions`.

`(*MaintenanceLock).Release()`: nil receiver → nil; otherwise
`lock.lock.release()` (nil-safe, idempotent; see 4.7).

### 4.6 Store lock acquisition

`acquireLocalStoreLock(path) (*storeLock, error)`:

| Step | Failure result |
|---|---|
| `os.MkdirAll(Dir(path), 0o755)` | `&StoreLockPreAcquisitionError{Err: err}` |
| `secureOpenLocalStoreLock(path)` | `&StoreLockPreAcquisitionError{Err: err}` |
| `tryLockFile(file)` error | close; `&StoreLockPreAcquisitionError{Err: fmt.Errorf("acquire bounded review store lock: %w", err)}` |
| busy | close; `storeLockBusyError{}` (value, not pointer) |
| `newStoreLockOwner()` | unlock, close; its error (`generate review store lock owner: %w`) |
| `json.Marshal` | unlock, close; raw (unreachable) |
| `Truncate(0)`, `Seek(0, 0)`, `Write(payload+"\n")`, `Sync()` in order, stopping at the first error | unlock, close; `fmt.Errorf("write review store lock owner: %w", err)` (not a pre-acquisition error) |

Success returns `&storeLock{file, owner}` with the lock held and the payload
of 3.1 synced. A busy contender never modifies the file (no truncate, no
write; its inode and metadata are unchanged). There is no wait and no retry:
contention is reported at once.

`acquireStoreLock(path)`:

1. `maintenanceLockPathForStoreLock(path)`; error returned raw (not a
   pre-acquisition error).
2. With a lease path: `acquireMaintenanceLock(context.Background(),
   leasePath, maintenanceShared)` (bounded by `maintenanceLockTimeout`);
   error returned raw (timeout, `ErrCompactBatchReconcilePrepared`,
   path refusals). Then `acquireLocalStoreLock(path)`; on error release the
   lease and return the error; on success set `lock.maintenance` and
   return.
3. Without: `acquireLocalStoreLock(path)`.

A store lock blocked on the lease creates nothing below the authority root
(the lease is taken before `MkdirAll`). While any store lock under an
authority root is held, an exclusive lease on the same root times out, and
while an exclusive lease is held every such store lock times out.

`AcquireAuthorityFileLock(path)`: `acquireLocalStoreLock(path)` (never a
lease, even under an authority root); returns `&AuthorityFileLock{lock}` or
`(nil, err)`. `(*AuthorityFileLock).Release()`: nil receiver or nil inner
lock → nil; else `release()`, then sets the inner lock to nil and returns
the release error.

### 4.7 Release (`(*storeLock).release() error`)

Nil receiver or nil file → nil. Otherwise, in order and regardless of
earlier failures: `file.Truncate(0)` (while the lock is still held, so no
observer sees a stale owner after exit; the offset is not reset), then
`unlockFile`, then `file.Close()`, then set `file` to nil; then, when
`maintenance` is set, `maintenance.Release()` and set it to nil. Returns
`errors.Join(truncateErr, unlockErr, closeErr, maintenanceErr)` (nil when
all are nil). A second call returns nil. The lock file is not removed.

Confirmed for callers: `release()` truncates the lock file to 0 bytes.

### 4.8 Store reset entry points

`storeResetRoot(ctx, repo)`: `OpenRepositoryIdentityLease(ctx, repo)` (T12;
any directory inside a worktree is accepted; errors raw); returns
(`<GitCommonDir>/lsh`, `RepositoryRoot`). The review-mode kill switch is not
consulted.

`SurveyReviewStore(ctx, repo, request)` = the report of
`surveyReviewStore`. That function:

1. `ctx.Err()` → `(zero report, "", err)`.
2. `storeResetRoot`; error → zero report.
3. Report with `Schema` `lsh.review-store-reset/v1`, `Operation` `preview`,
   `Repository`, `StoreRoot`, empty non-nil `Removable`, `Preserved`,
   `Unrecognized`, `InFlight` slices, `Complete` true.
4. For each removable target in order: an opt-in target not opted in
   (4.9) is measured with its reason replaced by the withheld reason and
   kept aside; others are measured into `Removable`.
5. Each preserved target measured into `Preserved`; then the withheld
   entries are appended to `Preserved` (so `reviews` comes last).
6. `Unrecognized` (4.9).
7. `InFlight`, `Settled` from `storeResetLineages` (4.10); an error is
   returned together with the report built so far.

The survey creates nothing (no store root, no lock, no staging), takes no
lock, and reads only.

### 4.9 Measuring

- `storeResetOptedIn(target, request)`: true only for the target named
  `reviews` with `IncludeAdapterReviews`; any other opt-in name is withheld.
- `storeResetMeasure(root, target)`: entry with `Name`, `Path` (parts joined
  by `/`), `Reason`; `os.Lstat(<root>/<parts>)` error → not present, zeros;
  not a directory (including a symlink, never followed) → present, `Files`
  1, `Bytes` = the `Lstat` size; directory → present with
  `storeResetUsage`.
- `storeResetUsage(path) (files int, bytes int64)`: `filepath.WalkDir`,
  ignoring every error (unreadable subtrees count as nothing); every
  non-directory entry counts one file; only regular files add their size
  (symlinks count as a file with 0 bytes). A missing path gives `(0, 0)`.
- `storeResetUnrecognized(root)`: `os.ReadDir(root)` (error → empty
  non-nil list). A name starting with `.store-reset-` → staging-residue
  entry. A name equal to a one-part target (`candidate-views`, `reviews`,
  `review-mode`, `sdd-runtime`, `defect-reports`, `review-artifacts`,
  `REVIEW-MAINTENANCE.lock`) is known. `review-transactions` is only partly
  claimed: each child not named `v1`, `v2`, `quarantine`, `effect-markers`
  or `rar-authority` becomes `review-transactions/<child>` (a read error of
  the directory skips it). Anything else is reported. Each entry has
  `Name` = `Path` = the slash path, the reason of 3.3, `Present` true and
  its usage. The list is sorted by `Name` (byte order).

### 4.10 Lineage classification (`storeResetLineages(root)`)

Reads `<root>/review-transactions/v2`:

- missing → `([], 0, nil)` (non-nil empty slice);
- other read error → `([], 0, fmt.Errorf("read compact review authority: %w", err))`;
- per entry (sorted by `os.ReadDir`): non-directories are ignored (not
  counted); `review-state.json` missing → settled; any other read error →
  in flight with `Unreadable` = the error text (e.g. `read <path>: is a
  directory`); JSON decode failure → `Unreadable` `state record does not
  parse`; empty `state.state` → `Unreadable` `state record names no state`;
  `authorityStatusForState` approved, escalated or invalidated → settled;
  anything else (including unknown state strings) → in flight with `State`.
- In-flight list sorted by `LineageID`. Unknown JSON fields are ignored;
  legacy v1 lineages are never classified.

`StoreResetInFlightError.Error()` is one line of this shape (the command is
wrapped in backtick characters in the message itself):

```text
review store reset refused: <n> review(s) have not reached a terminal state: <list>; finish or abandon them, or run `lsh review store-reset --cwd <Repository> --confirm --include-in-flight` to remove them anyway
```

`<n>` is the number of lineages and `<list>` joins with `, ` either
`<id> (<state>)` or `<id> (unreadable: <reason>)`, in the given order.
Example with repository `/r`, lineage `a` reviewing and `b` unparseable:

```text
review store reset refused: 2 review(s) have not reached a terminal state: a (reviewing), b (unreadable: state record does not parse); finish or abandon them, or run `lsh review store-reset --cwd /r --confirm --include-in-flight` to remove them anyway
```

### 4.11 `ResetReviewStore(ctx, repo, request)`

1. `lockCtx = context.WithTimeout(ctx, storeResetLockTimeout)` (10 s);
   `storeResetAcquireLease(lockCtx, repo)`; error → `(zero report,
   fmt.Errorf("acquire review maintenance lease: %w", err))`. The lease is
   released (deferred) when the function returns, after removal.
2. `surveyReviewStore(ctx, repo, request)` under the lease; error →
   `(report, err)` with the report as built (operation `preview`).
3. In-flight lineages and not `IncludeInFlight` → `Complete` false,
   operation stays `preview`, return `&StoreResetInFlightError{Repository:
   report.Repository, Lineages: report.InFlight}`; nothing is created.
4. `Operation` = `reset`; execute (4.12).

With the production lease seam a `repo` that is a nested directory fails in
step 1 (`acquire review maintenance lease: resolve authoritative review
repository: …`), although the survey alone accepts it.

### 4.12 Execution (`storeResetExecute(ctx, report, root)`)

1. `os.MkdirTemp(root, ".store-reset-")`; error → `Complete` false,
   `create review store reset staging directory: %w`.
2. For each `Removable` entry in order:
   1. `ctx.Err()` → `Complete` false, return `(report, ctx error)`
      immediately: the staging directory and everything already moved into
      it stay on disk, `Residue` is not set, `RemovedBytes` stays 0, and no
      directory sync happens. Earlier entries keep `Removed` true.
   2. Not present → skip.
   3. Candidate views only: stage the worktree administrative directories
      (below); on error restore the staged ones, add the unrestored ones to
      the stranded list, set `Skipped` to `storeResetSkipReason(err,
      restoreErr)`, `Complete` false, continue. Then relax the directory's
      mode for the rename (below).
   4. `storeResetRename(source, <staging>/<Path with - for />)`; error →
      restore the mode, restore staged admin directories, record stranded
      ones, set `Skipped`, `Complete` false, continue.
   5. Success → `Removed` true, `RemovedFiles += entry.Files`, staged bytes
      `+= entry.Bytes + usage of the staged admin directories`. The relaxed
      mode is not restored on success.
3. `SyncReviewDirectory(root)`, error ignored.
4. `UnrestoredAdminDirs` = stranded entries projected and sorted by
   `Original` (nil when none).
5. Remove staging (`storeResetRemoveStaging`): error → `RemovedBytes` =
   `storeResetFreedBytes(staged, residual bytes)`, `Residue` = staging path,
   `Complete` false, return `&StoreResetIncompleteError{Skipped: <entries
   with Skipped>, Residue: staging}`.
6. `RemovedBytes` = `storeResetFreedBytes(staged, 0)`; stranded entries →
   `Residue` = staging (kept on purpose).
7. Not complete → `&StoreResetIncompleteError{Skipped, Residue:
   report.Residue}`; else `(report, nil)`.

Candidate-view staging (`storeResetStageCandidateViewAdminDirs(root,
views, staging)`): `os.ReadDir(views)` error returned (e.g. a symlinked
`candidate-views` pointing nowhere is skipped with the read error); for each
directory entry `<name>` (symlinks are not directories), the administrative
directory is `<Dir(root)>/worktrees/<name>`; it is moved only when
`storeResetAdminDirBelongsTo(admin, view)`: `<admin>/gitdir` readable and,
after `strings.TrimSpace` and `filepath.Clean`, equal to
`filepath.Clean(<view>/.git)`. Moved with `storeResetRename` to
`<staging>/worktrees-<name>`; a rename error returns the entries staged so
far and `stage worktree administrative directory for candidate view %q: %w`.

`storeResetRestoreAdminDirs(staged)`: renames each back (staged →
original); returns the entries that failed and `errors.Join` of their
errors.

`storeResetSkipReason(cause, restore)`: `cause.Error()` when `restore` is
nil; else `<cause>; and the worktree administrative directories moved aside
for it could not be restored: <restore>`.

`storeResetRelaxForRename(path)`: `Lstat`; missing, not a directory, or
already owner-writable (`0o200`) → a no-op undo; else `Chmod(mode | 0o700)`
(chmod failure → no-op undo) and the undo `Chmod(original mode)`.

`storeResetRemoveStaging(staging, keep)`: nothing to keep →
`storeResetRemoveAll(staging)`; else `ReadDir(staging)` (error returned)
and `storeResetRemoveAll` on every child whose cleaned path is not a kept
staged path; errors joined.

`storeResetRemoveAll(path)`: `storeResetRemoveTree(path)`; nil or an error
not matching `os.ErrPermission` → returned; else
`storeResetMakeWritable(path)` (its failure returns the first error), then
`storeResetRemoveTree(path)` once more and its result.

`storeResetMakeWritable(path)`: walk the tree; any walk or info error
aborts with that error; each directory without owner write gets `mode |
0o700`.

`storeResetResidualBytes(staging, keep)`: `ReadDir` error → usage of the
whole staging directory; else the summed usage of children not kept.

`storeResetFreedBytes(staged, residual)`: `staged - residual` when positive,
else 0.

`StoreResetIncompleteError.Error()`: no skipped entries and a residue →
`review store reset removed every category but could not delete its staging
directory <residue>; the bytes are not reclaimed until it is removed`;
otherwise `review store reset was incomplete: <name> (<skipped>)` joined
with `; `, plus `; state this run moved aside is parked in <residue>` when a
residue is set (an empty error gives `review store reset was incomplete: `).

### 4.13 Failure and cancellation summary

| Operation | What a failed or cancelled pass leaves | Descriptors |
|---|---|---|
| `secureOpenLockParent` | nothing created | every opened directory descriptor closed on error; on success only the returned one is open |
| `secureOpenLocalStoreLock` | a missing leaf is created empty `0600` before the type check | parent descriptor always closed; leaf closed on any later error |
| `acquireLocalStoreLock` | directories from `MkdirAll` stay; a lock file created by the open stays; a busy contender leaves the file untouched; a payload write failure may leave a truncated or partial payload | file closed (and unlocked if it was locked) on every failure |
| `acquireMaintenanceLock` | directory chain stays; a done context creates no lock file; a timeout leaves the (empty or pre-existing) file | each busy pass closes its descriptor before waiting; the batch-guard refusal releases (truncates) the lease |
| `acquireStoreLock` | a lease failure creates nothing below the authority root | the lease is released when the local lock fails |
| `ResetReviewStore` | lease or survey failure, in-flight refusal: nothing created; cancellation mid-run: staging plus moved categories stay; rename failures: category and its admin directories restored where possible | lease always released |

## 5. Package variables

| Name | Type | Production value | Notes |
|---|---|---|---|
| `maintenanceLockTimeout` | `time.Duration` | `2 * time.Second` | tests shorten it; read once per acquisition |
| `secureOpenLocalStoreLockBeforeOpen` | `func(string)` | nil | test hook (`secure_open.go`); `runSecureOpenLocalStoreLockBeforeOpen` calls it when non-nil |
| `storeResetLockTimeout` | `time.Duration` | `maintenanceLockTimeout + storeResetIdentitySlack` (10 s, evaluated at package initialization) | also used by `compact_burn.go` |
| `storeResetRename` | `func(oldpath, newpath string) error` | `os.Rename` | tests replace it |
| `storeResetRemoveTree` | `func(path string) error` | `os.RemoveAll` | tests replace it; also used by `compact_burn.go` |
| `storeResetAcquireLease` | `func(ctx context.Context, repo string) (*MaintenanceLock, error)` | `AcquireReviewMaintenanceExclusive` | tests replace it; also used by `compact_burn.go` |
| `storeResetRemovableTargets`, `storeResetPreservedTargets` | `[]storeResetTarget` | 3.3 | |

## 6. Seam

Lists built mechanically by type-checking the module
(`golang.org/x/tools/go/packages`, all packages with tests) and recording
every identifier whose object is declared in a unit file and used from a file
outside the unit (93 before `rt_t13_contract_test.go`, fields and methods
counted individually), and the reverse (14).

### 6.1 Identifiers the unit defines and others use

**Used by production code outside the unit**:

| Identifier | Used in |
|---|---|
| `ErrStoreLockContended` | `internal/cli/review_operation_contract.go`, `internal/filecoord/lock.go` |
| `AcquireAuthorityFileLock(path string) (*AuthorityFileLock, error)`, `(*AuthorityFileLock).Release() error` | `internal/filecoord/lock.go`, `internal/statecoord/statecoord.go` |
| types `AuthorityLockCancelledError` (field `Cause`), `AuthorityLockTimeoutError` (field `Timeout`) | `internal/cli/review_operation_contract.go`; `compact_store.go`, `rar_path_safety.go` (timeout also `compact_reviewer_capture.go`, `compact_unachievable_lens.go`) |
| type `StoreLockPreAcquisitionError`, its `Error()` | `internal/cli/review_operation_contract.go` |
| `ResetReviewStore`, `SurveyReviewStore` (`func(ctx context.Context, repo string, request StoreResetRequest) (StoreResetReport, error)`), types `StoreResetReport`, `StoreResetRequest` | `internal/app/tui.go`, `internal/cli/review_store_reset.go` (report also `internal/tui/model.go`, `internal/tui/screens/review_store_reset.go`) |
| type `StoreResetInFlightError` | `internal/cli/review_store_reset.go` (`errors.As`) |
| types `StoreResetEntry`, `StoreResetLineage` | `internal/cli/review_store_reset.go`, `internal/tui/screens/review_store_reset.go` |
| `StoreResetEntry` fields `Name`, `Reason`, `Present`, `Files`, `Bytes`, `Removed`, `Skipped` | the same two files |
| `StoreResetLineage` fields `LineageID`, `State`, `Unreadable` | the same two files |
| `StoreResetReport` fields `Schema`, `Repository`, `StoreRoot`, `Removable`, `Preserved`, `Unrecognized`, `InFlight`, `Settled`, `RemovedFiles`, `RemovedBytes`, `Residue`, `UnrestoredAdminDirs`, `Complete` | `internal/cli/review_store_reset.go`, `internal/tui/screens/review_store_reset.go` (`Schema` also `internal/tui/model_view.go`) |
| `StoreResetUnrestoredAdminDir` fields `Original`, `Staged` | the same two files |
| `StoreResetRequest` fields `IncludeInFlight`, `IncludeAdapterReviews` | `internal/cli/review_store_reset.go` |
| type `MaintenanceLock`, `(*MaintenanceLock).Release() error` | `compact_store.go`, `authority_disposition_execute.go`, `compact_burn.go`, `compact_reviewer_capture.go`, `compact_unachievable_lens.go` |
| `acquireMaintenanceLock(ctx context.Context, path string, mode maintenanceLockMode) (*MaintenanceLock, error)`, `maintenanceShared`, `maintenanceExclusive` | `authority_disposition_execute.go` (exclusive), `compact_store.go` (shared) |
| `maintenanceLockTimeout` | `compact_reviewer_capture.go`, `compact_unachievable_lens.go`, `rar_path_safety.go` |
| `acquireStoreLock(path string) (*storeLock, error)` | `compact_abandon.go`, `compact_reclaim.go`, `compact_reviewer_capture.go`, `compact_store.go`, `compact_unachievable_lens.go` |
| `acquireLocalStoreLock(path string) (*storeLock, error)` | `compact_burn.go`, `compact_store.go` |
| type `storeLock` (fields `file`, `owner`), `(*storeLock).release() error` | `compact_abandon.go`, `compact_burn.go`, `compact_reclaim.go`, `compact_reviewer_capture.go`, `compact_store.go`, `compact_unachievable_lens.go`, `rar_path_safety.go` (fields), `rdd_mode.go` |
| type `storeLockOwner` (fields `Schema`, `OwnerID`, `PID`, `Host`, `AcquiredAt`), `storeLockSchema` | `status.go` (reader of 3.1); `rar_path_safety.go` (`OwnerID`) |
| `newStoreLockOwner() (storeLockOwner, error)`, `storeLockBusyError` | `rar_path_safety.go` |
| `tryLockFile(file *os.File) (bool, error)`, `unlockFile(file *os.File) error` | `authority_repair.go`, `rar_path_safety.go`, `status.go` (`probeExistingStoreLock = tryLockFile`) |
| `secureOpenLocalStoreLock(path string) (*os.File, error)` | `rar_path_safety.go` |
| `secureOpenLockParent(root, path string) (int, error)` | `rar_path_safety_unix.go` (with root `/`) |
| `storeResetAcquireLease`, `storeResetLockTimeout`, `storeResetRemoveTree` | `compact_burn.go` |

**Used only by existing tests** (besides the names above):
`StoreResetPreview`, `StoreResetApplied`, `StoreResetReportSchema`,
`storeResetIdentitySlack`, `storeResetStagingPrefix`, type
`AuthorityFileLock`, `StoreResetIncompleteError`,
`StoreResetUnrestoredAdminDir` (type name), `ErrAuthorityLockCancelled`,
`ErrAuthorityLockTimeout`, `secureOpenLocalStoreLockBeforeOpen`,
`storeResetRename`, `StoreLockPreAcquisitionError.Err`,
`StoreResetInFlightError.Lineages` and its `Error`,
`StoreResetReport.Operation`, and:

```go
func AcquireReviewMaintenanceExclusive(ctx context.Context, repo string) (*MaintenanceLock, error) // production use only through storeResetAcquireLease
func ensureMaintenanceLockPath(path string) error
func maintenanceLockPathForStoreLock(path string) (string, error)
func secureDirectoryOpenFlags() int
func secureOpenLocalStoreLockLeafWith(parentFD int, name string, flags int, mode uint32, openat secureOpenLeafOperation) (int, error)
func storeResetFreedBytes(staged, residual int64) int64
func storeResetUsage(path string) (files int, bytes int64)
```

**Additionally used by `rt_t13_contract_test.go`** (34 more, 127 in
total): `darwinOSearch`, the fields `storeLock.maintenance`,
`MaintenanceLock.lock`, `AuthorityFileLock.lock`, `StoreResetEntry.Path`,
`StoreResetIncompleteError.Skipped`, `StoreResetIncompleteError.Residue`,
`StoreResetInFlightError.Repository`, types `storeResetTarget` (fields
`name`, `optIn`) and `storeResetStagedAdminDir` (fields `original`,
`staged`), the methods `(*AuthorityLockTimeoutError).Error`/`Unwrap`,
`(*AuthorityLockCancelledError).Error`/`Unwrap`,
`(*StoreLockPreAcquisitionError).Unwrap`, `storeLockBusyError.Unwrap`,
`(*StoreResetIncompleteError).Error`, and:

```go
func tryLockFileMode(file *os.File, exclusive bool) (bool, error)
func secureLockRoot(path string) (string, bool)
func storeResetLineages(root string) ([]StoreResetLineage, int, error)
func storeResetOptedIn(target storeResetTarget, request StoreResetRequest) bool
func storeResetSkipReason(cause, restore error) string
func storeResetAdminDirBelongsTo(admin, view string) bool
func storeResetRelaxForRename(path string) func()
func storeResetMakeWritable(path string) error
func storeResetRemoveAll(path string) error
func storeResetRemoveStaging(staging string, keep []storeResetStagedAdminDir) error
func storeResetResidualBytes(staging string, keep []storeResetStagedAdminDir) int64
func storeResetUnrestoredAdminDirs(stranded []storeResetStagedAdminDir) []StoreResetUnrestoredAdminDir
```

Every other name declared in the unit (`acquireMaintenanceLockInternal`,
`runSecureOpenLocalStoreLockBeforeOpen`, `secureOpenLocalStoreLockLeaf`,
`storeResetRoot`, `surveyReviewStore`, `storeResetMeasure`,
`storeResetUnrecognized`, `storeResetUnrecognizedEntry`,
`storeResetStateRecord`, `storeResetExecute`, `storeResetStagedAdminBytes`,
`storeResetKeptPaths`, `storeResetStageCandidateViewAdminDirs`,
`storeResetRestoreAdminDirs`, `storeResetSkipped`, `storeResetPreservedTargets`,
the `storeResetTarget` fields `parts`, `reason`, `candidateViews`,
`withheldReason`) is internal to the unit and may be restructured, subject
to the deadcode rule of 6.5.

### 6.2 Identifiers the unit uses from the rest of the package (14)

Do not redefine these. `ErrConcurrentUpdate`, `SyncReviewDirectory`,
`reviewAuthorityRoot` (`store.go`); `OpenRepositoryIdentityLease`,
`(*RepositoryIdentityLease).Identity`, `RepositoryIdentity` fields
`GitCommonDir`, `RepositoryRoot` (`repository_locator.go`); `State`
(`transaction.go`); `authorityStatusForState`, `AuthorityStatusApproved`,
`AuthorityStatusEscalated`, `AuthorityStatusInvalidated` (`status.go`);
`compactStateFileName` (`compact_store.go`);
`ensureNoPreparedCompactBatchReconciliation`
(`compact_batch_reconcile_journal.go`).

### 6.3 File names

Keep the seven names: `.refusal-ratchet-baseline.txt` keys entries by file
path, the partition plan names them, the guard-population marker is found by
file, and the build constraint of 3.6 depends on the `_darwin` suffixes.

### 6.4 Names declared by test files

The same list as section 6.4 of `docs/specs/go/reviewtransaction-t14.md`
(one package, one list): every `Test…` name, every name starting with
`contractT` (now including `contractT13…`), and the helper names listed
there. In this unit's area the existing tests declare `sameDirectory`,
`shortenMaintenanceLockTimeout`, `secureOpenLeafCall`,
`secureOpenLeafResult`, `secureOpenLeafStuckBeforeEntryEnv`,
`secureOpenLeafConcurrentLifeline`, `secureOpenLeafInjectedFailureBound`,
`waitForSecureOpenLeafEntries`, `waitForSecureOpenLeafCompletion`,
`writeStoreResetFile`, `storeResetLshRoot`, `seedStoreResetLineage`,
`seedStoreResetLineageAt`, `seedStoreResetKillSwitch`,
`seedStoreResetCandidateView`, `stubStoreResetRename`,
`stubStoreResetAcquireLease`, `stubStoreResetRemoveTree`,
`storeResetEntryByName`. Non-test code must not declare any of them.

### 6.5 Source-scanning tests and baselines

- **Deadcode ratchet** (`.deadcode-baseline.txt`): no entry for these files.
  Every function must stay reachable from `cmd/lsh`.
- **Refusal ratchet** (`.refusal-ratchet-baseline.txt`). Frozen today, each
  needing a site with exactly this literal in this file:
  - `secure_open_unix.go`: `review store lock %q is not a regular file`;
  - `store_lock.go`: `authoritative review store advisory lock is held`,
    `authority lock acquisition cancelled`, `authority lock acquisition
    timed out`, `maintenance authority component %q is not a directory`,
    `maintenance authority component %q is unsafe`, `maintenance lock is
    not a regular file`, `maintenance lock path %q must be absolute`,
    `maintenance lock requires a context deadline`, `review store lock path
    escapes canonical authority`, `review store lock path has ambiguous
    authority roots`.

  By-design marker: `// refusal:by-design world-action: <reason>` on the line
  above the `return "review store lock could not be acquired"` of
  `StoreLockPreAcquisitionError.Error` (the cause-less form). `store_reset.go`
  has no ratchet site: its errors use `%w` or are `Sprintf` texts of error
  types. Messages built with `%w` and `Sprintf` returns are outside the
  ratchet.
- **Guard population** (`internal/cli/guard_population_test.go`): the line
  directly above the `return` of `secureDirectoryOpenFlags` must stay
  `// guard:population darwin-search-ancestor too-tight: <reason>` (adjacent
  to an `if`, `switch` or `return`; the family name unique in the scanned
  packages).
- **Named continuations** (`internal/cli/review_named_continuation_test.go`
  scans string literals of this package): the in-flight message names
  `review store-reset` with `--cwd`, `--confirm` and `--include-in-flight`;
  those flags must stay valid for that verb.
- `internal/gofmtcheck` requires gofmt-clean files.

## 7. Dependencies on other packages

| Package | Used for |
|---|---|
| `golang.org/x/sys/unix` | `Open`, `Openat`, `Close`, `Fstat`/`Stat_t`, `O_RDWR`, `O_CREAT`, `O_CLOEXEC`, `O_NOFOLLOW`, `O_NONBLOCK`, `O_DIRECTORY`, `S_IFMT`, `S_IFREG`, `ENOENT` |
| `syscall` | `Flock`, `LOCK_SH`, `LOCK_EX`, `LOCK_NB`, `LOCK_UN`, `EWOULDBLOCK`, `EAGAIN` |
| standard library | `context`, `crypto/rand`, `encoding/hex`, `encoding/json`, `errors`, `fmt`, `io/fs`, `os`, `path/filepath`, `sort`, `strings`, `time` |

## 8. Tests

Existing tests around the unit: `store_lock_unix_test.go` (anchored walk,
symlink refusals at every level including a swap at the open boundary,
non-regular objects, creation and reopen keeping permissions, search-only
ancestors, busy probe keeping inode and metadata),
`store_lock_alias_unix_test.go`, `store_lock_release_test.go`,
`secure_open_leaf_darwin_test.go` (retry table and concurrent first
creation), `maintenance_lock_test.go`, the lock tests of `store_test.go`,
`store_reset_behavior_test.go`, and in other packages the store-reset CLI and TUI
tests, `cli_r4_contract_test.go`, `review_failure_envelope_test.go`,
`review_status_lock_timeout_test.go`,
`internal/filecoord` and `internal/statecoord` lock tests.

Added: `internal/reviewtransaction/rt_t13_contract_test.go` (18 tests,
`TestContractT13…`). It pins every constant, the seam defaults and the
Darwin search flag value; every error text and unwrap chain; the lock file
payload (exact key order, owner id shape, PID, host, UTC time, newline) and
the replacement of stale bytes without a mode change; contention as the busy
value type with the payload untouched, release truncation, idempotence and
unlocking; the `flock` primitives (shared/exclusive table, relock, closed
handle `EBADF`); pre-acquisition errors as bare errno values (`ENOTDIR`,
`EISDIR`, `ELOOP`, the non-regular message with the path as given);
`secureOpenLockParent` (the directory itself, close-on-exec, a followed
anchor symlink, the `/` fallback for paths outside the root including a
relative one, `ENOENT`/`ENOTDIR` refusals); the hook and the file name as
given; authority-root detection tables; the shared lease taken by store
locks, its timeout text, release, the exclusive-blocks-store-lock and
prepared-batch refusals with nothing created; the maintenance path checks;
lease cancellation creating no file, stale bytes kept then truncated,
non-regular lock refusal and the batch guard by name;
`AcquireReviewMaintenanceExclusive` refusal and location; the authority file
lock; the survey layout (order, paths, presence, counts, every reason, the
withheld and opted-in `reviews`, unrecognized entries and sorting, report
JSON), lineage classification, reset failure modes (lease, nested
directory, survey error, lease deadline, cancellation residue and staging
mode), and the reset helpers.

### Not pinned by a test

- `EINTR` from `flock` or `openat` (no retry exists; needs a signal at the
  right moment).
- An owner payload write or sync failure after the lock is held, and a
  `crypto/rand` failure.
- The ENOENT retry against a real directory removed between attempts (the
  table test injects it).
- `review store lock path escapes canonical authority` (unreachable).
- A context and the lease timer both ready in the same `select` (the choice
  is random).
- `storeResetStagedAdminBytes`, the residual accounting after a real
  deletion failure, and a restore rename failing for a non-injected reason
  (covered by `store_reset_behavior_test.go` through the seams only).
- The macOS 13 `O_EXEC` semantics on older kernels.

## 9. Defects and oddities (pinned as-is)

1. **`secureOpenLockParent` opens `path`, not its parent**; its name
   reflects the caller's use.
2. **The anchor is followed**: only components below the anchor are opened
   with `O_NOFOLLOW`, so a symlinked anchor (or a symlinked Git common
   directory used as anchor) is accepted.
3. **The fallback walk uses the path as spelled**: a path outside `root` is
   walked from `/` without cleaning, so a relative path is resolved from
   `/` and a literal `..` component is opened.
4. **The secure open checks only the file type**: no owner, mode or
   identity check on the lock file or the directories walked.
5. **The leaf retry returns the third call's descriptor and error together**
   and never sleeps between attempts.
6. **The maintenance lease is not opened with the no-follow walk**: it uses
   `Lstat` then `os.OpenFile`, a check-then-open window, and refuses every
   symlinked ancestor up to `/` (so `/var/…` paths on macOS fail with `is
   unsafe`), while the store lock walk only starts at the Git common
   directory.
7. **The lease path check creates directories before refusing**: step 3 of
   4.5 runs before the full-chain check, so a refused path may leave new
   directories.
8. **A lease writes no payload but its release truncates**: stale bytes
   survive acquisition and vanish at release, even when other shared
   holders remain.
9. **The prepared-batch guard keys on the file name**
   `REVIEW-MAINTENANCE.lock`, and `allowPreparedBatch` is always false.
10. **A payload write failure is not a pre-acquisition error** even though
    the lock is released and nothing else was mutated.
11. **`AuthorityLockTimeoutError` reports the package variable**, not the
    caller's context deadline, and a context deadline shorter than it is
    reported as cancellation.
12. **The survey accepts a nested directory but the real lease does not**:
    `ResetReviewStore` from a subdirectory fails while `SurveyReviewStore`
    works.
13. **A cancelled reset leaves its staging directory** with whatever was
    moved, reports no residue and counts no bytes, although the categories
    are already out of the store.
14. **`storeResetLockTimeout` is computed at package initialization** from
    the default `maintenanceLockTimeout`; shortening the latter in a test
    does not change it.
15. **`RemovedFiles` counts the survey's file count**, not what was deleted;
    the relaxed mode of a moved candidate-views directory is not restored.
16. **Unreadable records read as in flight with the OS error text**, which
    contains an absolute path.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/cli/guard_population_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/cli/claude_global_guidance_helpers_test.go`, `internal/cli/claude_module_lifecycle_test.go`, `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go` and 137 more in `internal/cli/` |
| `internal/cli/review_named_continuation_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/cli/claude_global_guidance_helpers_test.go`, `internal/cli/claude_module_lifecycle_test.go`, `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go` and 137 more in `internal/cli/` |
| `internal/reviewtransaction/maintenance_lock_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/secure_open_leaf_darwin_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/store_lock_alias_unix_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/store_lock_release_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/store_lock_unix_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
