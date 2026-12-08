# Package `internal/statecoord` — behavior specification

Import path: `github.com/gentleman-programming/gentle-ai/v5/internal/statecoord`

## 1. Purpose

Serializes every read-modify-write of the install state file
(`<home>/.lsh/state.json`) across processes. All such operations run inside
`WithLock`, which holds one exclusive lock whose path is derived from the
**symlink-resolved** home directory, so two spellings of the same home share
one lock. The package only locks; it never reads or writes the state file.

Depends on `internal/state` (for `state.Path`) and
`internal/reviewtransaction` (`AcquireAuthorityFileLock`, the product's single
kernel-lock primitive). **Using that primitive is part of the contract**:
importer tests take the same lock directly with
`reviewtransaction.AcquireAuthorityFileLock(lockPath)` to simulate another
process and expect `WithLock` to be refused, so a rewrite must lock the same
file with the same mechanism.

### Importers

| Importer file | Identifiers used |
|---|---|
| `internal/app/app.go` | `WithLock` (two call sites: persisting state after a run, and a state mutation helper) |
| `internal/cli/install_state_lock.go` | `WithLock` (thin wrapper used by install/sync) |
| `internal/components/uninstall/service.go` | `WithLock` |
| `internal/update/cooldown.go` | `WithLock` |
| `internal/app/state_lock_test.go`, `internal/cli/install_state_lock_test.go`, `internal/components/uninstall/service_test.go` | `LockPath` (to pre-acquire the lock with the primitive, and to assert that a missing home is an error) |
| `internal/cli/install_sync_convergence_test.go` | `WithLock` |

`WithLock` has 6 call sites, `LockPath` 4.

## 2. Exported API

```go
func LockPath(homeDir string) (string, error)
func WithLock(homeDir string, operation func() error) (err error)
```

No exported types, constants or variables. No unexported identifier is
referenced by tests. The existing test file declares only
`TestLockPathResolvesHomeSymlink`; contract tests are in the external package
`statecoord_test`.

## 3. Behavior

### 3.1 `LockPath(homeDir)`

Resolves every symlink in `homeDir` (the directory must exist) and returns
`state.Path(<resolved home>) + ".lock"`, i.e.
`<resolved home>/.lsh/state.json.lock`.

- Resolution failure (missing home, permission, …) →
  `("", "resolve install state home: <cause>")`, cause wrapped (a missing
  home matches `os.ErrNotExist`).
- Read-only: it does not create `.lsh` or the lock file.
- A trailing path separator does not change the result. A relative home
  stays relative (resolution does not make it absolute); callers pass
  absolute homes.

| `homeDir` | Result |
|---|---|
| `/Users/u` | `/Users/u/.lsh/state.json.lock` |
| `/tmp/link` → `/private/var/x/home` | `/private/var/x/home/.lsh/state.json.lock` |
| `/Users/u/missing` | `""`, `resolve install state home: lstat /Users/u/missing: no such file or directory` |

### 3.2 `WithLock(homeDir, operation)`

1. Compute `LockPath(homeDir)`; failure →
   `acquire install state lock: resolve install state home: <cause>`;
   `operation` does not run and nothing is created.
2. Make **one non-blocking attempt** to take the exclusive lock on that path
   with the lock primitive. This creates `<home>/.lsh` (mode `0755`, with
   ancestors) and the lock file (mode `0600`) when missing, refuses a symlink
   anywhere in the path or a non-regular file at the lock path, and writes a
   one-line owner record into the file. Any failure →
   `acquire install state lock: <cause>` with the primitive's error wrapped;
   `operation` does not run. When the lock is held by anyone else — another
   process, or another caller in this process — the cause matches
   `reviewtransaction.ErrStoreLockContended` (and
   `reviewtransaction.ErrConcurrentUpdate`). There is no waiting and no
   retry; callers own retry policy.
3. Run `operation()` exactly once while holding the lock.
4. Release the lock (always, including when `operation` panics — the panic
   then continues to propagate). Releasing empties the lock file and keeps
   it.
5. Return value:
   - release succeeded → exactly the value `operation` returned (the same
     error value, not a wrapper; `nil` stays `nil`);
   - release failed → `errors.Join(<operation's error>, "release install state lock: <cause>")`
     (when the operation succeeded the join contains only the release error).

Properties (tested):

- **Mutual exclusion**: at most one `operation` runs at a time for a given
  resolved home, across goroutines and processes.
- **Not reentrant**: calling `WithLock` for the same home from inside
  `operation` fails with the contention error and the inner operation does
  not run. The same holds when the inner call spells the home through a
  symlink.
- Different homes do not block each other.
- A symlink placed at the lock path is refused and its target is not
  modified.
- `WithLock` never creates, reads or writes `state.json` itself.

### 3.3 On-disk effects

| Moment | `<home>/.lsh/` | `state.json.lock` |
|---|---|---|
| after `LockPath` | untouched | untouched |
| while `operation` runs | exists (created `0755` if it was missing) | regular file, `0600`, non-empty owner record |
| after `WithLock` returns | kept | kept, 0 bytes |
| lock attempt refused as contended | unchanged | unchanged (holder's record intact) |

The lock file is never deleted. Ownership is the kernel advisory lock only:
leftover content in the file never blocks a new holder, and the kernel drops
the lock if the holding process dies.

## 4. Data formats

Lock file path: `<resolved home>/.lsh/state.json.lock`.

Content while held — written by the lock primitive, informational only:

```json
{"schema":"lsh.review-store-lock/v1","owner_id":"<32 hex>","pid":4242,"host":"my-mac.local","acquired_at":"2026-12-05T10:11:12.123456Z"}
```

plus one LF. Empty when not held.

## 5. Test inventory and file placement

Existing: `statecoord_test.go` (internal package) —
`TestLockPathResolvesHomeSymlink`.

Importer tests that pin this package's behavior from outside:
`internal/app/state_lock_test.go`, `internal/cli/install_state_lock_test.go`
(pre-held lock makes the command fail; missing home is an error),
`internal/components/uninstall/service_test.go`,
`internal/cli/install_sync_convergence_test.go`.

Added `statecoord_contract_test.go` (external package), 7 tests: `LockPath`
value, read-only and missing-home error; operation runs once and its error
value is returned unchanged, lock file present and non-empty while held,
kept and empty afterwards, state file not created; missing home; not
reentrant (same home, symlinked spelling) and independent homes; release
after a panic; mutual exclusion under 8 goroutines retrying on contention;
symlinked lock path refused without touching its target.

File placement: nothing in `.deadcode-baseline.txt` names this package and no
test names its source file.

### Untestable today

- The `release install state lock: …` branch and the joined return value:
  releasing a real kernel lock does not fail on demand and there is no seam
  around the primitive.
- Cross-process exclusion is not tested in this package directly; it follows
  from the primitive (proved by `internal/filecoord`'s helper-process test)
  and from importer tests that pre-hold the lock.

## 6. Improvement notes

- **No waiting.** Two `lsh` commands started together make one of them fail
  immediately with a contention error. Callers currently decide what to do;
  a bounded retry here (or a clearer user-facing error at the call sites)
  would remove duplicated policy. Keep the single-attempt behavior unless
  every importer test that pre-holds the lock is revisited.
- **`LockPath` requires the home to exist** even though nothing else about
  the lock needs it; this is deliberate (a typo in the home must not create
  directories) and pinned by importer tests.
- **Home resolution runs on every call**; cheap, but `WithLock` callers that
  loop could resolve once.
- **Same primitive, two wrappers.** `filecoord.Acquire` and `WithLock` wrap
  the same lock with different error taxonomies. Goal: one wrapper, with
  `WithLock` expressed on top of it, once `filecoord` has real callers.
- The owner record carries the review store's schema name; cosmetic, owned by
  the primitive.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/app/state_lock_test.go` | deleted; rewritten as `internal/app/app_regression_test.go` (`tests-k1.md`) |
| `internal/cli/install_state_lock_test.go` | deleted; rewritten in `tests-k1.md` |
| `internal/cli/install_sync_convergence_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/components/uninstall/service_test.go` | deleted; covered by `internal/components/uninstall/uninstall_contract_test.go` |
| `internal/statecoord/statecoord_test.go` | deleted; covered by `internal/statecoord/statecoord_contract_test.go` |

It also names 1 test function that no longer exists, removed with the deleted files or renamed by the rewrite: `TestLockPathResolvesHomeSymlink`.
