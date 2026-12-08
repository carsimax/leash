# Package `internal/filecoord` — behavior specification

Import path: `github.com/gentleman-programming/gentle-ai/v5/internal/filecoord`

## 1. Purpose

A cooperative, per-target file lock. Callers that all agree to use this
package can serialize work on one target path (for example a shared settings
file) across processes: `Acquire` makes **one non-blocking attempt** to take
an exclusive lease for the target; contention is reported at once with a
typed error and the caller decides whether and how to retry. The lease
protects nothing against writers that do not use this API.

The lock for a target is a file named after the SHA-256 of the target's
cleaned absolute path, inside a caller-supplied lock root. The target itself
is never opened, created or inspected.

Locking is delegated to
`internal/reviewtransaction.AcquireAuthorityFileLock`, the product's single
kernel-lock primitive (`flock` exclusive, non-blocking, on a file opened
without following symlinks in any path component). **This dependency is part
of the contract**: the lock must stay interoperable with other holders of the
same lock file that use that primitive, and the rewrite must not add a second
locking mechanism.

### Importers

None today. `go list` shows no package importing `internal/filecoord`; it is
exercised only by its own tests. It is nevertheless a supported primitive
(see section 6 for the consequence).

## 2. Exported API

```go
var (
	ErrBusy          = errors.New("file coordination lock is busy")
	ErrUnsupported   = errors.New("file coordination lock is unsupported")
	ErrInvalidRoot   = errors.New("file coordination lock root is invalid")
	ErrInvalidTarget = errors.New("file coordination target is invalid")
	ErrOperational   = errors.New("file coordination lock operation failed")
)

type BusyError struct{ Cause error }
func (e *BusyError) Error() string
func (e *BusyError) Unwrap() []error

type UnsupportedError struct{}
func (*UnsupportedError) Error() string
func (*UnsupportedError) Unwrap() error

type InvalidRootError struct{}
func (*InvalidRootError) Error() string
func (*InvalidRootError) Unwrap() error

type InvalidTargetError struct{}
func (*InvalidTargetError) Error() string
func (*InvalidTargetError) Unwrap() error

type OperationalError struct{ Cause error }
func (e *OperationalError) Error() string
func (e *OperationalError) Unwrap() []error

type Lease struct{ /* unexported fields, see below */ }
func (l *Lease) Release() error

func LockPath(lockRoot, target string) (string, error)
func Acquire(ctx context.Context, target, lockRoot string) (*Lease, error)
```

All methods on the error types have pointer receivers; errors are always
returned as pointers (`errors.As(err, new(*BusyError))` is how tests match).
Note the argument order: `LockPath(lockRoot, target)` but
`Acquire(ctx, target, lockRoot)`.

### Unexported fields the package's tests construct (must exist, same shape)

`lock_test.go` builds a lease literally as

```go
&Lease{file: &os.File{}, unlock: func(*os.File) error { … }, close: func() error { … }}
```

so `Lease` must keep fields `file *os.File`, `unlock func(*os.File) error`
and `close func() error`, and must be usable when constructed this way
(nothing else initialized). `Release` must call `unlock(file)` then `close()`
(each only if non-nil).

### Names declared by test files

Internal package `filecoord`: `mustPath`, `assertError`, `lockedBuffer`,
`canonicalBackendTempDir`, an unnamed `const` block with the helper-process
environment variable names, `TestFilecoordLockHolderHelperProcess` (a helper
re-executed as a child process), and the tests in section 5. Contract tests
are in the external package `filecoord_test`.

## 3. Behavior

### 3.1 Errors

| Type | `Error()` | `errors.Is` matches | Cause |
|---|---|---|---|
| `*BusyError` | `file coordination lock is busy` | `ErrBusy`, and `Cause` (and everything it wraps) when non-nil | not shown in the text |
| `*UnsupportedError` | `file coordination lock is unsupported` | `ErrUnsupported` | — |
| `*InvalidRootError` | `file coordination lock root is invalid` | `ErrInvalidRoot` | — |
| `*InvalidTargetError` | `file coordination target is invalid` | `ErrInvalidTarget` | — |
| `*OperationalError` | `file coordination lock operation failed` | `ErrOperational`, and `Cause` when non-nil | not shown in the text |

`BusyError.Unwrap` and `OperationalError.Unwrap` return a slice: the sentinel
alone when `Cause` is nil (never a nil element), otherwise sentinel then
cause. No type matches another type's sentinel. `UnsupportedError` is never
produced by the current (macOS-only) implementation; it exists for the
taxonomy and is tested only for its text and identity.

### 3.2 `LockPath(lockRoot, target)`

Pure: no filesystem access, nothing created.

1. Root: must be non-empty, contain no NUL byte and be an absolute path;
   otherwise `("", *InvalidRootError)`. It is cleaned lexically.
2. Target: must be non-empty and contain no NUL byte; otherwise
   `("", *InvalidTargetError)`. It is cleaned, made absolute against the
   current working directory (failure → `*InvalidTargetError`) and cleaned
   again.
3. Result: `<cleaned root>/<64 lowercase hex chars>.lock`, where the hex is
   the SHA-256 of the cleaned absolute target path's bytes.

The root is validated first (both invalid → root error). Identity is purely
lexical: `a/../t`, `t/` and `t` are the same lock; a relative target equals
its absolute form; a symlinked spelling of the same file, or a different
letter case, is a **different** lock. The file name depends only on the
target, never on the root, and reveals nothing about the target's name.

### 3.3 `Acquire(ctx, target, lockRoot)`

1. Compute `LockPath`; return its error as is (validation happens before the
   context is looked at, so an invalid root with a cancelled context is an
   `*InvalidRootError`).
2. If `ctx` is already done → `(nil, &OperationalError{Cause: ctx.Err()})`
   (matches `context.Canceled` / `context.DeadlineExceeded`). No filesystem
   work has happened: the lock root is not created.
3. One non-blocking attempt through the lock primitive on the lock path:
   - it creates the lock root and missing ancestors with mode `0755`;
   - it opens (creating with mode `0600` if needed) the lock file, refusing
     any symlink in any component of the path and any non-regular file;
   - it takes an exclusive advisory kernel lock without waiting;
   - on success it replaces the file's content with a one-line owner record
     (section 4) and syncs it.
4. Mapping of the primitive's result:
   - held by someone else → `(nil, &BusyError{Cause: <primitive's error>})`;
     the cause matches `reviewtransaction.ErrStoreLockContended`. The owner
     record of the current holder is not modified by the refused attempt;
   - any other failure (root is a regular file, a symlinked component, a
     directory at the lock path, permission problems, …) →
     `(nil, &OperationalError{Cause: <primitive's error>})`;
   - success → a `*Lease`.

The context is consulted only once, before the attempt; there is no waiting,
so there is nothing to cancel later. Lock roots must be canonical paths: on
macOS a root under `/tmp` or `/var/…` fails as operational because those are
symlinks.

Ownership is the kernel lock, nothing else. A lock file that already exists
with stale content (for example left by a killed process) is acquired
normally and its content overwritten. The same process cannot take the same
lock twice: a second `Acquire` for a held target is busy, also within one
process. Different targets under one root are independent. The kernel
releases the lock when the holding process exits.

### 3.4 `(*Lease).Release()`

- Nil receiver → `nil`. A zero `Lease{}` → `nil`.
- First call: run the unlock step, then the close step, each if present,
  **both even when the first fails**. If either failed, the result is
  `&OperationalError{Cause: errors.Join(<failures in that order>)}`, so both
  underlying errors match with `errors.Is`. Otherwise `nil`.
- Every later call, and every concurrent call, returns the same result as the
  first without repeating the steps (exactly one unlock and one close, safe
  from many goroutines).

For a lease from `Acquire`, releasing truncates the lock file to zero bytes
while the lock is still held, unlocks, and closes the descriptor. **The lock
file is not deleted**; lock files accumulate in the root, one per distinct
target ever locked, each empty when not held.

### 3.5 On-disk effects, summarized

| Moment | Lock root | Lock file | Target |
|---|---|---|---|
| after `LockPath` | untouched (may not exist) | — | untouched |
| `Acquire` refused before the attempt (invalid input, done context) | untouched | — | untouched |
| `Acquire` succeeds | created with ancestors, `0755` | regular file, `0600`, one JSON line + LF | untouched (its directory is not created) |
| `Acquire` busy | exists | unchanged, still the holder's record | untouched |
| after `Release` | kept | kept, 0 bytes | untouched |

## 4. Data formats

Lock file name: `<sha256 hex of cleaned absolute target>.lock`, e.g. for
target `/Users/u/.claude/settings.json` the name is the 64-character digest
of exactly that string.

Lock file content while held (written by the lock primitive, informational
only — never proof of who holds the lock):

```json
{"schema":"lsh.review-store-lock/v1","owner_id":"3f0c…32 hex chars…","pid":4242,"host":"my-mac.local","acquired_at":"2026-12-05T10:11:12.123456Z"}
```

followed by a single LF. `owner_id` is 16 random bytes in hex, `host` is the
hostname or `unknown`, `acquired_at` is UTC RFC 3339. Content when not held:
empty.

## 5. Test inventory and file placement

Existing internal tests (`package filecoord`):

- `lock_test.go`: `TestLockPathHashesCleanAbsoluteTarget`,
  `TestLockPathRejectsInvalidRootAndTarget`, `TestErrorsExposeTypedTaxonomy`,
  `TestZeroCauseErrorsDoNotUnwrapNilChildren`,
  `TestLeaseReleaseIsConcurrentIdempotentAndOperational` (constructs `Lease`
  with unexported fields).
- `lock_backend_test.go`: `TestAcquireGrantsExclusiveLeaseUntilRelease`,
  `TestAcquireDistinguishesTargetsUnderOneRoot`,
  `TestAcquireHonorsCancelledContextWithoutFilesystemWork`,
  `TestAcquireRejectsSymlinkedLockPath`,
  `TestAcquireRejectsSymlinkedRootComponent`,
  `TestFilecoordLockHolderHelperProcess` + `TestAcquireContendsAcrossRealProcesses`
  (the test binary re-executes itself as a second process that holds the
  lock; this is the cross-process proof).

Added `lock_contract_test.go` (external package, public API only), 7 tests:
exact error text and sentinel exclusivity; nil and zero lease release;
lexical lock identity and validation order; validation before context, and
deadline-exceeded mapping; lock-file lifetime (mode, owner record, busy
cause, emptied not deleted, target untouched); operational failures (file as
root, directory at lock path); stale lock content is not ownership.

File placement: nothing in `.deadcode-baseline.txt` names this package, and
no test names its source files. Because the package has no importers, every
exported function is kept reachable only through tests; check
`scripts/deadcode-ratchet.sh` after a rewrite and do not add unreachable
helpers.

### Untestable today

- Failures of the unlock or close step of a real lease (the kernel calls do
  not fail on demand); covered only through the constructed-lease test.
- `UnsupportedError` being returned by `Acquire`: no supported platform
  produces it.
- `InvalidTargetError` from a failure to determine the working directory.
- Automatic release when a holder is killed is covered only indirectly by the
  helper-process test (the child exits normally).

## 6. Improvement notes

- **No production caller.** The primitive is unused outside tests; either
  wire it into the shared-file writers that race today (see `filemerge` spec,
  section 6 item 1) or remove it. Do not let the rewrite grow it.
- **Lexical identity** means two spellings of one file (symlinked home, case
  on a case-insensitive volume) take different locks and do not exclude each
  other. Goal: document that callers must pass canonical targets, or resolve
  the existing part of the target before hashing.
- **Lock files are never removed**, so a root grows by one empty file per
  target. Acceptable; removing them safely would need care against races.
- **`UnsupportedError` is dead taxonomy** on a macOS-only product.
- **`Lease` carries a `file` field that the real backend never sets** and a
  `close` hook that is always nil for real leases; they exist for the test
  that builds a lease by hand. Goal: keep the three fields (the test needs
  them) but nothing more.
- `Acquire` accepts a context but can only honor it before the single
  attempt. Goal: keep the signature; document it rather than add waiting.
- The owner record uses the review store's schema string, which is misleading
  for a generic lock; it is written by the shared primitive and not this
  package's to change.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/filecoord/lock_backend_test.go` | deleted; covered by `internal/filecoord/lock_contract_test.go` |
| `internal/filecoord/lock_test.go` | deleted; covered by `internal/filecoord/lock_contract_test.go` |

It also names 12 test functions that no longer exist, removed with the deleted files or renamed by the rewrite: `TestAcquireContendsAcrossRealProcesses`, `TestAcquireDistinguishesTargetsUnderOneRoot`, `TestAcquireGrantsExclusiveLeaseUntilRelease`, `TestAcquireHonorsCancelledContextWithoutFilesystemWork`, `TestAcquireRejectsSymlinkedLockPath`, `TestAcquireRejectsSymlinkedRootComponent`, `TestErrorsExposeTypedTaxonomy`, `TestFilecoordLockHolderHelperProcess`, `TestLeaseReleaseIsConcurrentIdempotentAndOperational`, `TestLockPathHashesCleanAbsoluteTarget`, `TestLockPathRejectsInvalidRootAndTarget`, `TestZeroCauseErrorsDoNotUnwrapNilChildren`.
