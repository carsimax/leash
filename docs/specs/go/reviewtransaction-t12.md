# Package `internal/reviewtransaction`, unit T12 — behavior specification

Import path: `github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction`

Files of this unit (all `package reviewtransaction`): `repository_locator.go`,
`repository_bootstrap.go`, `repository_context_open_other.go`, `store.go`,
`process_liveness_unix.go`, `publish_immutable_darwin.go`. Build constraints
are in section 3.9. The rest of the package is not part of the unit and must
keep compiling against it; section 6 lists what it, `internal/cli` and the
tests rely on. See `docs/specs/go/large-packages-partition.md` for the unit
plan.

## 1. Purpose

The unit pins one exact Git worktree by filesystem identity, turns a
(repository, lineage, target, revision) tuple into an opaque, path-free
handle that providers relay, resolves that handle back to a repository root
only after re-checking live identity and the active compact authority, reads
archived v1 locator files without writing them, bootstraps Git in a
genuinely unversioned workspace, and owns the primitive durable write steps
(directory creation with parent sync, atomic replace, exclusive publish) the
authority store uses.

| Part | File | What it does |
|---|---|---|
| Identity lease | `repository_locator.go` | capture of a worktree's root, Git common directory and Git directory (and their `.git` / `commondir` control entries), its canonical `sha256:` reference and storage key, and revalidation that fails closed when any of them is replaced |
| rctx2 handles | `repository_locator.go` | the digest-only v2 handle (derive, shape check, match), the three v2 resolvers (lifecycle, corrected inspection, targeted validation) and the record check against compact authority |
| rctx1 compatibility | `repository_locator.go` | the read-only decoder for archived `~/.lsh/review-contexts/v1/<handle>.json` locator files and the v1 handle formula |
| Bootstrap | `repository_bootstrap.go` | `PrepareReviewRepositoryRoot` (initialize Git only in a provably unversioned directory) and the "no repository" classification of a Git failure |
| Store primitives | `store.go` | the two store sentinels, the lineage-ID rule, the authority root path, removal of the pre-rename `gentle-ai` store, snapshot equality, directory sync, `mkdirAllSync`, `writeAtomic` |
| Exclusive publish | `publish_immutable_darwin.go` | `publishNoReplace` (no-replace rename with a copy fallback) and `replaceFileAtomic` |
| Locator open | `repository_context_open_other.go` | `openReviewRepositoryContext` = `os.Open` |
| (empty) | `process_liveness_unix.go` | only the package clause; declares nothing |

Dependencies on other packages: standard library and `golang.org/x/sys/unix`
(section 7).

## 2. Common rules

| Name | Rule |
|---|---|
| SHA identity | `validSHA256` (other file): `sha256:` + exactly 64 hex digits, all lowercase |
| Git tree | `validGitTree` (other file): 40 or 64 lowercase hex digits, not all zeros |
| lineage ID | `validateLineageID` (this unit, 4.11) |
| binding | `validateReviewRepositoryContextBinding` (4.3) |
| canonical directory | `canonicalLocatorDirectory(p)` (4.10): `filepath.Abs(strings.TrimSpace(p))`, then `filepath.EvalSymlinks`, must `os.Stat` as a directory, then `filepath.Clean` |
| identity hash | `reviewRepositoryIdentityHash` (3.2) |
| plain hex digest | `identityHash(s)` = lowercase hex of SHA-256 of the bytes of `s`, no prefix |
| hardened Git | `runGit`, `resolveGitDirectory`, `canonicalGitDirectory`, `bareRepositoryFailure`, `canonicalRepositoryPath`, `(SnapshotBuilder).ResolveRepositoryRoot`, `(SnapshotBuilder).repositoryRoot`: other files (unit T3). `ResolveRepositoryRoot` accepts any path inside a worktree; `repositoryRoot` additionally requires the path to be the root itself |
| isolated Git | `runGitIsolated` (other file): Git run without the caller's configuration and environment |
| sentinel | `ErrReviewRepositoryContextV2BindingUnusable`; `errInvalidReviewRepositoryContextV2` is the same value |

All JSON uses `encoding/json` defaults: fields in declaration order, HTML
escaping on (`&`, `<`, `>` become `&`, `<`, `>`), no
indentation, no trailing newline. Every digest preimage below is that
encoding; a path containing `&` therefore hashes its escaped form.

## 3. Formats

### 3.1 Types

```go
const (
	ReviewRepositoryContextCapability = "review.opaque_repository_context"
	ReviewRepositoryContextSchema     = "lsh.review-repository-context/v1"

	reviewRepositoryContextHandlePrefix = "rctx1_"
	reviewRepositoryLocatorMaxBytes     = 64 << 10   // 65536

	reviewRepositoryContextV2Schema          = "lsh.review-repository-context/v2"
	reviewRepositoryContextV2HandlePrefix    = "rctx2_"
	reviewRepositoryContextV2MaxDecodedBytes = 64 << 10
	reviewRepositoryContextV2DigestBytes     = 64
	reviewRepositoryContextV2MaxEncodedBytes = len(reviewRepositoryContextV2HandlePrefix) + reviewRepositoryContextV2DigestBytes // 70
)

var ErrRepositoryIdentityChanged = errors.New("repository identity changed")
var ErrReviewRepositoryContextV2BindingUnusable = errors.New("invalid rctx2 repository context")
var errInvalidReviewRepositoryContextV2 = ErrReviewRepositoryContextV2BindingUnusable

type ReviewRepositoryContextBinding struct {
	LineageID      string `json:"lineage_id"`
	TargetIdentity string `json:"target_identity"`
	Revision       string `json:"revision"`
}

type RepositoryIdentity struct {      // no tags; comparable with ==
	RepositoryRoot string
	GitCommonDir   string
	GitDir         string
	RepositoryRef  string             // "sha256:" + 64 hex
}

type RepositoryIdentityLease struct { // all fields unexported
	identity      RepositoryIdentity
	storageKey    string                            // RepositoryRef without "sha256:"
	root          reviewRepositoryDirectoryIdentity
	commonDir     reviewRepositoryDirectoryIdentity
	gitDir        reviewRepositoryDirectoryIdentity
	gitControl    reviewRepositoryControlIdentity   // <root>/.git
	commonControl *reviewRepositoryControlIdentity  // <gitDir>/commondir, nil when gitDir is the common dir
}

type reviewRepositoryDirectoryIdentity struct { path string; info fs.FileInfo }
type reviewRepositoryControlIdentity struct {
	path       string
	info       fs.FileInfo   // from Lstat
	payload    []byte        // file bytes or symlink target
	hasPayload bool          // false for a directory
}

type reviewRepositoryIdentityRecord struct {
	RepositoryRoot     string `json:"repository_root"`
	GitCommonDir       string `json:"git_common_dir"`
	GitDir             string `json:"git_dir"`
	RepositoryIdentity string `json:"repository_identity"`
}

type reviewTargetedValidationContext struct {
	RequestHash             string `json:"request_hash"`
	CorrectionCandidateTree string `json:"correction_candidate_tree"`
}

type ReviewRepositoryContextV2ResolutionError struct{ cause error }
type reviewRepositoryContextIdentityError struct{ cause error }
type reviewRepositoryContextTargetedValidationError struct{ cause error }
type directorySyncError struct{ path string; cause error }
```

Error types (all pointer receivers):

| Type | `Error()` | `Unwrap()` |
|---|---|---|
| `ReviewRepositoryContextV2ResolutionError` | `invalid rctx2 repository context` (the sentinel's text) | the cause (nil for a zero value) |
| `reviewRepositoryContextIdentityError` | `review repository context identity changed` | the cause |
| `reviewRepositoryContextTargetedValidationError` | `review repository context is stale or has no live matching authority` | the cause |
| `directorySyncError` | `sync parent directory for %q: %v` (file path, cause) | the cause |

None has an `Is` method, so `errors.Is(resolutionErr, sentinel)` is false;
`internal/cli` tells the two apart with `errors.As` first, then
`errors.Is` (`review_incident.go`). `invalidReviewRepositoryContextV2Resolution(cause)`
returns the bare sentinel for a nil cause and a `*ReviewRepositoryContextV2ResolutionError`
otherwise.

JSON shapes (pinned):

- binding: `{"lineage_id":…,"target_identity":…,"revision":…}`;
- identity record: `{"repository_root":…,"git_common_dir":…,"git_dir":…,"repository_identity":…}`.

### 3.2 Repository identity hash

`reviewRepositoryIdentityHash(record)` = `"sha256:" + identityHash(json)`
where `json` is an object with exactly the keys `repository_root`,
`git_common_dir`, `git_dir` in that order, each value `filepath.Clean` of
the record field. The record's own `RepositoryIdentity` field is ignored.
Example: root `/r`, both Git dirs `/r/.git` →
`sha256:c8ba2ba269692ac77ece06dc97696606f0b7f1d247d5a29368dce67a79276579`;
`/r/`, `/r/x/../.git`, `/r/./.git` give the same value.

The lease's `RepositoryRef` is this hash over its three canonical paths, and
its storage key is the 64 hex digits after `sha256:`. Authority storage
elsewhere in the package is keyed by this reference, so the formula is
on-disk contract.

### 3.3 rctx1 handle and archived locator file (read-only)

Handle: `"rctx1_" + identityHash(json)` with keys, in order, `schema`
(always `lsh.review-repository-context/v1`), `lineage_id`,
`target_identity`, `revision`, `repository_identity` (the `sha256:` identity
hash). Example for binding (`contract-t12`, `sha256:1…1`, `sha256:2…2`) and
the identity above:
`rctx1_31a3228bcf1221c9ef03f1b75588dbdefe3762ccfef226c222330088b1dfcf61`.
Shape (`validReviewRepositoryContextHandle`): prefix `rctx1_`, total length
70, the suffix equals its own lower-casing and decodes as hex.

Locator path (`reviewRepositoryContextPath`):
`<home>/.lsh/review-contexts/v1/<handle>.json`, where `<home>` is
`os.UserHomeDir()` canonicalized by `canonicalLocatorDirectory`. A handle
that fails the rctx1 shape is refused with `invalid historical review
repository context handle`.

Locator file record (`reviewRepositoryContextFile`), one JSON object:

```go
type reviewRepositoryContextFile struct {
	Schema             string                           `json:"schema"`
	Handle             string                           `json:"handle"`
	LineageID          string                           `json:"lineage_id"`
	TargetIdentity     string                           `json:"target_identity"`
	Revision           string                           `json:"revision"`
	RepositoryIdentity string                           `json:"repository_identity"`
	RepositoryRoot     string                           `json:"repository_root"`
	GitCommonDir       string                           `json:"git_common_dir"`
	GitDir             string                           `json:"git_dir"`
	TargetedValidation *reviewTargetedValidationContext `json:"targeted_validation,omitempty"`
}
```

Nothing in the product writes this file any more (only the compatibility
test fixture does: compact JSON plus `\n`, mode `0600`, directories created
`0700`). The reader's requirements:

| Item | Requirement |
|---|---|
| `<home>/.lsh` | exists, `Lstat` is a directory, not a symlink; its mode is not checked |
| `review-contexts`, `v1` | each `Lstat` is a directory, not a symlink, permission bits `& 0o077 == 0` |
| locator file | `Lstat` is a regular file, not a symlink, permission bits exactly `0o600` (special bits ignored) |
| size | at most 65536 bytes |
| content | exactly one JSON value, unknown fields refused; trailing white space allowed |
| fields | `schema` = v1 schema; `handle` has the rctx1 shape; binding valid; `repository_identity` a SHA identity; the three paths absolute (not required clean); when `targeted_validation` is present, `request_hash` a SHA identity and `correction_candidate_tree` a Git tree |

### 3.4 rctx2 handle (never stored)

Preimage (`reviewRepositoryContextV2Token`, never transported): keys in
order `schema` (`lsh.review-repository-context/v2`), `repository_root`,
`git_common_dir`, `git_dir`, `repository_ref`, `lineage_id`,
`target_identity`, `capture_phase_revision`. Handle =
`"rctx2_" + identityHash(json)`, 70 bytes. Example with the identity of 3.2
and the binding of 3.3:
`rctx2_84ffa1773b39646addbb3f71f62bbb6c02343e8ab751b84f7552e237ea298c09`.

`canonicalReviewRepositoryContextV2Payload` refuses (always with the
sentinel) a preimage whose schema is not v2; whose three paths are not each
non-empty, NUL-free, absolute and equal to their `filepath.Clean`; whose
`repository_ref` is not a SHA identity or differs from the identity hash of
the three paths; whose binding fields fail 4.3; or whose JSON exceeds 65536
bytes. `encodeReviewRepositoryContextV2Token` returns `("", sentinel)` on
any refusal.

Shape (`validReviewRepositoryContextV2Handle`): prefix `rctx2_`, total
length exactly 70, suffix equal to its lower-casing and valid hex.
`ValidateReviewRepositoryContextHandle(h)`: nil when either the rctx1 or the
rctx2 shape holds, else `invalid review repository context handle`.

### 3.5 Authority store layout

`reviewAuthorityRootIn(common)` = `<common>/lsh/review-transactions`. The
pre-rename store `<common>/gentle-ai` (any file type) is deleted on every
authority-root resolution (4.12). This unit creates neither directory.

### 3.6 `writeAtomic(path, payload, mode)` on disk

In this order:

1. `mkdirAllSync(dir(path), 0o755)` (4.13); its error is returned as is.
2. `os.CreateTemp(dir, ".atomic-*")` in the destination directory (initial
   mode `0600`); a deferred `os.Remove` of the temporary name runs on every
   return path (a no-op after a successful rename).
3. `Chmod(mode)` on the open handle, so the final permission bits are
   exactly `mode`, independent of the umask.
4. write the whole payload, `fsync` the file, close it.
5. `replaceFileAtomic(temp, path)` = `os.Rename` (replaces an existing file;
   the destination gets a new inode).
6. `SyncReviewDirectory(dir)`; an error there is wrapped in
   `*directorySyncError{path: path}`.

Any failure in steps 2–5 leaves the destination untouched and no
`.atomic-*` file behind. A failure in step 6 leaves the new content
published and still returns the error. Directories created in step 1 stay
even when a later step fails.

### 3.7 `publishNoReplace(source, destination)` on disk (Darwin)

Calls the package variable `renameNoReplace` (initially
`unix.RenameatxNp`) as `renameNoReplace(unix.AT_FDCWD, source,
unix.AT_FDCWD, destination, unix.RENAME_EXCL)`. Success → nil; an error
matching `unix.ENOTSUP`, `unix.EINVAL` or `unix.ENOSYS` (`errors.Is`) → the
copy fallback; any other error is returned unchanged (an existing
destination gives `EEXIST`, which `errors.Is(err, os.ErrExist)` matches).

Copy fallback (`publishNoReplaceByCopy`): open the source, stat it, create
the destination with `O_RDWR|O_CREATE|O_EXCL` and the source's permission
bits (subject to the umask), copy, `fsync`, close, then remove the source
and return that removal's error. A copy, sync or close failure removes the
destination before returning. An existing destination fails the exclusive
create and nothing is touched. Neither path syncs the directory.

### 3.8 Directory sync

`syncReviewDirectory` (package variable, replaceable by tests): open the
path, `Sync`, close; a sync failure closes and returns the sync error.
`SyncReviewDirectory(path)` calls it and returns nil when the error matches
`syscall.EINVAL` or `errors.ErrUnsupported` (`errors.Is`, so wrapped forms
too); any other error is returned unchanged.

### 3.9 Build constraints

No file has a `//go:build` line. `publish_immutable_darwin.go` is
Darwin-only by its file name suffix, and it is the only definition of
`publishNoReplace` and `replaceFileAtomic`, so the package builds only on
Darwin (a Linux build fails on `publishNoReplace`, among others).
`process_liveness_unix.go` and `repository_context_open_other.go` carry no
constraint (`_unix` and `_other` are not file-name constraints) and build
everywhere; keep them that way.

## 4. Behavior

### 4.1 Lease capture (`openRepositoryIdentityLeaseAtRoot(ctx, root)`)

1. `ctx.Err()` → returned.
2. Capture the root: `canonicalLocatorDirectory(root)` then `os.Stat`;
   not a directory → `review repository identity path is not a directory`.
3. Capture `<canonical root>/.git` as a control entry allowing a directory,
   a regular file or a symlink (4.2).
4. One hardened `git rev-parse --show-toplevel --git-common-dir --git-dir`
   in the canonical root. Failure → `bareRepositoryFailure` of it (a bare
   repository becomes `*BareRepositoryError`; anything else is returned
   unchanged). The output loses one trailing `\n`, is split on `\n`, and
   must have exactly three records, else `Git repository selection must
   return exactly three path records`. Each record loses one trailing `\r`,
   goes through `canonicalGitDirectory(root, record)` and is captured as a
   directory (errors returned as is). Order: top level, common dir, Git dir.
5. Top level not `os.SameFile` as the captured root → `repository root
   identity changed`.
6. Common-dir control (4.2).
7. `ctx.Err()` → returned.
8. Re-`Stat` root, top level, common dir and Git dir; any error, non-directory
   or different file → `repository directory identity changed during
   resolution`. Revalidate the `.git` control → `repository Git control entry
   changed during resolution`; revalidate the common-dir control when present
   → `repository common-directory control entry changed during resolution`.
9. Identity = (captured root path, common dir path, Git dir path, identity
   hash of those three); storage key = hash without `sha256:`.

`OpenRepositoryIdentityLease(ctx, repo)` starts the status phase
`repository_identity_resolution` (`StartStatusPhase`, stopped on return),
returns `ctx.Err()` if set, resolves `repo` with
`(SnapshotBuilder{Repo: repo}).ResolveRepositoryRoot` (so any path inside a
worktree works; outside one the `*GitCommandError` exit 128 for
`rev-parse --show-toplevel` is returned unchanged) and captures at that root.
It reads only; it never creates storage.

For a plain repository the Git dir and common dir are both `<root>/.git`
and `commonControl` is nil; the `.git` control is a directory without
payload. For a linked worktree `.git` is a file whose payload starts with
`gitdir: `, the Git dir is `<common>/worktrees/<name>` and `commonControl`
is `<gitDir>/commondir`.

`reviewRepositoryIdentity(ctx, repo)` and
`reviewRepositoryIdentityAtRoot(ctx, root)` return the identity record of
`OpenRepositoryIdentityLease` and `openRepositoryIdentityLeaseAtRoot`
respectively; `reviewRepositoryIdentityRecordFromLease` copies the lease
identity into a record (`RepositoryIdentity` = `RepositoryRef`).

### 4.2 Control entries

`captureReviewRepositoryControl(path, allowDirectory, allowSymlink)`:
`os.Lstat` (error returned as is). Accepted kinds: a regular file always, a
directory only if allowed, a symlink only if allowed; anything else
(FIFO, socket, device, or a refused kind) → `repository Git control entry
has an unsupported type`. Path stored `filepath.Clean`ed. A non-directory
reads its payload (below) and sets `hasPayload`. The entry is then
validated once (below) before being returned.

`readReviewRepositoryControlPayload(path, info)`:

- symlink: `os.Readlink`; error or target longer than 65536 bytes →
  `repository Git control link is invalid`; re-`Lstat` not the same file →
  `repository Git control link changed while reading`; payload = target
  bytes;
- not regular → `repository Git control entry has no bounded payload`;
- regular: open (error as is); `Stat` of the handle not regular or not the
  same file as `info` → `repository Git control file changed while
  opening`; read at most 65537 bytes; read or close error, or more than
  65536 bytes → `repository Git control file is unreadable or oversized`;
  re-`Lstat` not the same file → `repository Git control file changed while
  reading`.

`validateReviewRepositoryControl(control)`: re-`Lstat`; error, a different
file type or a different file → `repository Git control entry identity
changed`; with a payload, re-read it and compare bytes; error or difference
→ `repository Git control entry payload changed`.

`captureReviewGitCommonDirectoryControl(gitDir, commonDir)`: when both are
the same file → `(nil, nil)`. Otherwise capture `<gitDir>/commondir` as a
regular file only. Every failure from here on is `Git common directory
relationship is invalid`: capture failure; a payload that, after removing
one trailing `\n` and then one trailing `\r`, is empty, contains NUL, `\r`
or `\n`, is only white space, or starts with `--`; a relative value is
joined to the Git dir path; the result must capture as a directory that is
the same file as the common dir. The returned control keeps the raw payload.

### 4.3 Binding validation

`validateReviewRepositoryContextBinding(b)`: lineage valid (4.11), target
and revision SHA identities; otherwise `invalid review repository context
binding`.

### 4.4 Lease accessors and `Validate(ctx)`

- `Identity()` / `StorageKey()` on a nil lease → zero value / `""`.
- `Validate`: `ctx.Err()` first (so a cancelled context wins even on a nil
  lease); then a nil lease, or one failing `validRepositoryIdentityLease`,
  → `repository identity lease is not initialized`. The well-formedness
  check: the three paths absolute, `RepositoryRef` a SHA identity, storage
  key 64 lowercase hex, `RepositoryRef == "sha256:" + key`.
- Then: re-check the captured entries (the three directories by `Stat` and
  same file → `repository directory identity changed`; the `.git` control
  and the common-dir control by 4.2); reopen at the captured root (an error
  is returned raw if the context is now done, else wrapped); a different
  identity or storage key → wrapped `canonical repository reference
  changed`; re-check the captured entries once more.
- Wrapping is `repositoryIdentityChanged(cause)`: nil cause → the sentinel
  itself; else `fmt.Errorf("%w: %v", ErrRepositoryIdentityChanged, cause)`,
  i.e. text `repository identity changed: <cause>`; the cause is flattened
  and not reachable through `errors.Is`.

Examples: replacing `.git` with a fresh `git init` →
`repository identity changed: repository directory identity changed`;
rewriting a linked worktree's `.git` file in place →
`repository identity changed: repository Git control entry payload changed`.
`Validate` is safe for concurrent use (it only reads).

### 4.5 rctx2 derivation

`DeriveReviewRepositoryContextHandle(ctx, repo, binding)` =
`deriveReviewRepositoryContextV2Token`: a nil or done context, or an
invalid binding → `("", sentinel)`; open the lease for `repo` and validate
it; any failure → `("", sentinel)` (cause dropped); then encode the
preimage of 3.4 from the lease identity and the binding. Pure: no locator,
no authority read, no write. Deriving from a nested directory gives the
same handle as from the root.

### 4.6 rctx2 resolution

`resolveReviewRepositoryContextV2Token(ctx, repo, handle, binding)` returns
`(root, binding, nil)` or `("", zero binding, err)`:

| Step | Failure |
|---|---|
| nil or done context, or invalid binding | bare sentinel |
| open lease for `repo` | resolution error (cause) |
| validate lease | resolution error (cause) |
| `matchReviewRepositoryContextV2Handle`: rctx2 shape, then re-derive from the live identity and the caller's binding and compare in constant time | bare sentinel |
| `CompactAuthoritativeStore(ctx, root, lineage)` | resolution error |
| `LoadContext(ctx)` | resolution error |
| `validateReviewRepositoryContextRecord` (4.7) | resolution error |
| validate lease again | resolution error |

The returned root is the lease's canonical root; the returned binding is
the caller's. Read-only: compact authority bytes and the home directory are
unchanged; no `~/.lsh/review-contexts` is created. A moved worktree, a
different repository, a `..` alias outside the root, or a changed lineage,
target or revision all fail; no error text contains a path.

`resolveReviewRepositoryContextV2TokenForCorrectedInspection`: identical,
except the record check is `correctedInspectionAuthorityOpen(binding,
record)` (lineage and capture-phase revision equal, state
`correction_required`, a proposed correction line count present, and
`CorrectionAttemptConsumed()` false), and its failure is the bare sentinel.

`resolveReviewRepositoryContext(ctx, repo, handle, binding)`: a handle
starting with `rctx2_` goes to the lifecycle resolver; anything else →
`("", zero, sentinel)`.

`ResolveReviewRepositoryContextBinding` = that dispatcher.

`ResolveReviewRepositoryContext(ctx, repo, handle, binding) (string, error)`:
an invalid binding → the sentinel when the handle starts with `rctx2_`
(even a malformed one), otherwise `invalid review repository context
binding`; then the dispatcher; then, if the returned binding differs from
the requested one, `review repository context binding is invalid`
(unreachable today).

`resolveTargetedValidationReviewRepositoryContext(ctx, repo, handle,
requested)`: dispatcher first (errors as is); then the authority store and
`LoadContext` again, `BuildTargetedValidationRequest(ctx, root, state,
binding.Revision)`, and its `CorrectionTargetIdentity` must equal the
binding's target; every failure after the dispatcher is the bare sentinel.
Returns the request hash and correction candidate tree.

### 4.7 Record check (`validateReviewRepositoryContextRecord(ctx, repo, binding, record)`)

All failures read `review repository context is stale or has no live
matching authority`:

1. lineage differs; 2. capture-phase revision differs;
3. by state: `reviewing` → target must equal `InitialSnapshot.Identity`;
   `validating` → `CurrentSnapshot.Identity`; `correction_required` without
   a proposed line count → `CurrentSnapshot.Identity`; `correction_required`
   with one → build the targeted validation request for the record's
   capture-phase revision (`state.CapturePhaseRevision`); a build error is wrapped in
   `*reviewRepositoryContextTargetedValidationError` (same text, cause
   reachable), otherwise the request's correction target must equal the
   binding's target; any other state fails.

### 4.8 rctx1 resolution (read-only compatibility)

`ResolveHistoricalReviewRepositoryContextBinding(ctx, handle)`: a handle
without the rctx1 shape → `("", zero, sentinel)`; otherwise
`resolveOpaqueReviewRepositoryContext`, which returns the live root and the
binding stored in the record. Steps of
`resolveOpaqueReviewRepositoryContextRecord`, failures in order:

1. `ctx.Err()`.
2. `ValidateReviewRepositoryContextHandle` (accepts rctx2 shapes too).
3. `reviewRepositoryContextPath` (refuses non-rctx1 with `invalid historical
   review repository context handle`); home lookup / canonicalization errors
   as is.
4. storage root `<home>/.lsh` must be within home and `Lstat` as a non-symlink
   directory → `review repository context storage root escapes HOME` /
   `review repository context storage root is unavailable`.
5. `validatePrivateLocatorDirectory(<home>/.lsh, <home>/.lsh/review-contexts/v1)` (4.10).
6. `readReviewRepositoryContext(path)`: `Lstat` error as is (a missing file
   is `fs.ErrNotExist`); symlink, non-regular or mode not `0600` → `review
   repository context is not a private regular file`; open with
   `openReviewRepositoryContext` (error as is); handle `Stat` not regular,
   not `0600` or not the same file → `review repository context changed
   while opening`; read error or more than 65536 bytes → `review repository
   context is oversized`; then decode (below).
7. decode again (`decodeReviewRepositoryContext`): the first decode error
   is returned as is (for example `json: unknown field "extra"`); a second
   value, or any field rule of 3.3 failing → `fs.ErrInvalid` (the value
   itself).
8. record `handle` ≠ requested handle → `review repository context binding
   is invalid`.
9. identity hash of the stored paths ≠ stored `repository_identity`, or the
   v1 handle re-derived from the stored binding and identity ≠ the handle
   → `review repository context identity is invalid`.
10. live identity of the stored root (`reviewRepositoryIdentity`, which
    accepts nested paths): failure → `*reviewRepositoryContextIdentityError`
    wrapping the real cause (for example `fs.ErrNotExist` for a vanished
    worktree, or a Git ownership refusal the CLI classifies).
11. stored root, common dir and Git dir must each be the same directory
    (`sameLocatorDirectory`, by `Stat`) as the live ones, and the live
    identity hash must equal the stored one, else the plain `review
    repository context identity changed` (not the typed error). A record
    whose root names a subdirectory of the worktree fails here.

Nothing is written, and the locator bytes are unchanged. The current
lifecycle resolver refuses rctx1 handles (4.6), so a historical handle can
never authorize a mutation. The corrected-inspection path in
`corrected_inspection.go` sends every non-`rctx2_` handle to
`resolveOpaqueReviewRepositoryContext`.

### 4.9 Bootstrap (`PrepareReviewRepositoryRoot(ctx, workspace)`)

Starts the `repository_identity_resolution` status phase, then:

1. `ResolveRepositoryRoot(workspace)`; success → that root.
2. Unless the failure is the "no repository" failure (below), return it.
3. Canonicalize the workspace (error returned); `Stat` not a directory →
   the step-1 error.
4. `reviewWorkspaceHasGitMetadata`: from the workspace up to the filesystem
   root, `Lstat(<dir>/.git)`; any existing entry (directory, file, dangling
   symlink) → true; an error other than not-exist → that error. True or an
   error → the step-1 error (existing but unusable metadata is never
   touched).
5. Isolated `git rev-parse --is-inside-work-tree`; unless it fails with
   exit 128 and exactly those arguments, return the step-1 error.
6. Isolated `git init --quiet` in the workspace; failure → that error.
7. `ResolveRepositoryRoot(workspace)` again.

So an unversioned nested directory is initialized at the workspace itself
(not a parent), only `.git` is added, and `HEAD` is an unborn branch ref; a
second call just resolves. A missing workspace fails with the path error and
creates nothing; a cancelled context fails and creates nothing.

`reviewGitCommandExited128(err, args...)`: `errors.As` to
`*GitCommandError`, exit code 128, and `Args` equal to `args` element by
element (same length). `ReviewRootResolutionReportsNoRepository(err)` =
that with `rev-parse --show-toplevel`; `reviewIsolatedProbeReportsNoRepository`
= that with `rev-parse --is-inside-work-tree`.

### 4.10 Path helpers

| Function | Behavior |
|---|---|
| `canonicalLocatorDirectory(p)` | trims white space, absolute, symlinks resolved, must be a directory (`review repository identity path is not a directory`; a missing path gives the `EvalSymlinks` error), cleaned |
| `captureReviewRepositoryDirectory(p)` | canonical path plus its `Stat`; non-directory → `review repository identity path is not a directory` |
| `resolveReviewRepositoryDirectory(ctx, root, selector)` | `resolveGitDirectory` then capture (no production caller) |
| `resolveReviewRepositoryDirectories(ctx, root)` | step 4 of 4.1 |
| `validatePrivateLocatorDirectory(base, dir)` | both made absolute; `dir` not inside `base` → `review repository context directory escapes its private root`; `base` not a non-symlink directory by `Lstat` → `review repository context private root is unsafe`; `dir == base` → nil; each component below `base`: empty/`.`/`..` → `review repository context directory is invalid`, missing, symlink, non-directory or any group/other permission bit → `review repository context directory is unsafe`. The base's own mode is not checked |
| `privateLocatorDirectoryModeSafe(m)` | `m.Perm() & 0o077 == 0` |
| `privateLocatorFileModeSafe(m)` | `m.Perm() == 0o600` |
| `locatorPathWithin(base, c)` | `filepath.Rel` of the cleaned paths succeeds and is not `..`, not under `../`, not absolute (`.` counts as within) |
| `locatorPathStrictlyWithin(base, c)` | the same but `.` is excluded (no caller outside tests) |
| `sameLocatorDirectory(a, b)` | both `Stat` as directories and are the same file |
| `reviewRepositoryContextHome()` | `os.UserHomeDir()` canonicalized |
| `ensureReviewRepositoryContextStorageRoot(home)` | `<home>/.lsh` as in 4.8 step 4; returns that path |

### 4.11 Lineage IDs

`validateLineageID(id)`: 1–128 bytes matching `^[a-z0-9]+(?:-[a-z0-9]+)*$`
(`lineageIDPattern`), else `lineage_id must be a canonical lowercase
kebab-case identifier of at most 128 bytes`. Many callers in the package
and in tests compare that exact text.

### 4.12 Authority root

`reviewAuthorityRoot(ctx, repo) (authorityRoot, repositoryRoot string, err error)`:

1. `(SnapshotBuilder{Repo: repo}).repositoryRoot(ctx)`; failure →
   `resolve authoritative review repository: %w` (a subdirectory gives
   `… snapshot repo <path> is not the repository root <root>`; outside a
   repository the `*GitCommandError` stays reachable).
2. `reviewRepositoryIdentityAtRoot`; failure → `resolve repository Git
   identity: %w`.
3. `removeLegacyReviewStore(common)`.
4. Return `(reviewAuthorityRootIn(common), identity root)`. For a linked
   worktree the authority root is under the primary's common dir.

`removeLegacyReviewStore(common)`: `Lstat(<common>/gentle-ai)`; any error →
return silently; else `os.RemoveAll` (a symlink is removed, not followed);
a failure writes exactly one line to `legacyStoreWarnings` (package
variable, default `os.Stderr`):
`lsh: could not remove the legacy gentle-ai review store %q (%v); delete it by hand\n`
(legacy path, error). It never fails the caller; the next resolution
retries.

### 4.13 `mkdirAllSync(path, mode)`

Clean the path; when its parent equals it (the filesystem root, or `.`)
return nil. Recurse on the parent first, then `os.Mkdir(path, mode)` (mode
subject to the umask): success → `SyncReviewDirectory(parent)` (the parent
as spelled, e.g. a symlink path); already exists → `os.Stat` (follows
symlinks, so a symlink to a directory is accepted) and a non-directory →
`&os.PathError{Op: "mkdir", Path: path, Err: syscall.ENOTDIR}` (text
`mkdir <path>: not a directory`); other errors as is. An existing chain
syncs nothing; a new chain syncs the parent of each created directory, top
down. Example: creating `<root>/a/b` for a file `<root>/a/b/f.json` syncs
`<root>`, `<root>/a`, then `writeAtomic` syncs `<root>/a/b`.

### 4.14 Snapshot equality

`snapshotsEqual(a, b)`: `Kind`, `Projection`, `GeneratedPathInterpretation`,
`BaseTree`, `CandidateTree`, `PathsDigest`, `IntendedUntrackedProof`,
`Identity` equal, and `IntendedUntracked`, `LedgerIDs`, `Paths` equal by
`equalStrings` (nil equals empty). `UnbornHead` is ignored.
`SnapshotsEqualExact` additionally requires equal `UnbornHead`.

### 4.15 Failure and cancellation

Identity capture, lease validation, derivation and every resolver only
read: they never create authority storage, locator files or
`~/.lsh/review-contexts`, and a failed or cancelled pass leaves the
worktree, `.git`, compact authority and locator bytes unchanged. Errors on
the rctx2 path never contain a filesystem path. The only writers in the unit
are `PrepareReviewRepositoryRoot` (adds `.git`, only after both checks),
`removeLegacyReviewStore` (deletes `gentle-ai`), `mkdirAllSync`,
`writeAtomic` and `publishNoReplace` (3.6, 3.7, 4.13 state what each
failure leaves).

## 5. Package variables and constants

| Name | Value |
|---|---|
| constants of 3.1 | as listed |
| `ErrRepositoryIdentityChanged`, `ErrReviewRepositoryContextV2BindingUnusable`, `errInvalidReviewRepositoryContextV2` | 3.1 |
| `ErrConcurrentUpdate` | `errors.New("review transaction changed concurrently")`; callers wrap it with `%w` |
| `ErrInvalidSuccessor` | `errors.New("review transaction successor is invalid")` |
| `lineageIDPattern` | `regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)` |
| `syncReviewDirectory` (`func(string) error` var) | 3.8; tests reassign it |
| `legacyStoreWarnings` (`io.Writer` var) | `os.Stderr`; tests reassign it |
| `renameNoReplace` (var of the `unix.RenameatxNp` signature `func(int, string, int, string, uint32) error`) | `unix.RenameatxNp`; tests reassign it |
| `resolveReviewRepositoryContextLoadedHook` (`func()` var) | a no-op; nothing calls or replaces it today |

## 6. Seam

Lists built mechanically by type-checking the module (all packages, test
files included, `golang.org/x/tools/go/packages` with tests) and recording
every identifier declared in a unit file and used from a file outside the
unit (71 before `rt_t12_contract_test.go`, fields and methods counted
individually), and the reverse (49).

### 6.1 Identifiers the unit defines and others use

**Used by production code outside the unit**:

| Identifier | Used in |
|---|---|
| `ReviewRepositoryContextCapability` | `internal/cli/review_facade.go`, `review_start_contract.go`, `review_status_contract.go` |
| type `ReviewRepositoryContextBinding` and fields `LineageID`, `TargetIdentity`, `Revision` | `internal/cli` (`review_artifact.go`, `review_capture_unachievable.go`, `review_correction_plan_capture.go`, `review_facade.go`, `review_incident.go`, `review_inspect_candidate.go`, `review_lens_context.go`, `review_provider.go`, `review_provider_role_capture.go`, `review_provider_roles.go`); `corrected_inspection.go` |
| `ValidateReviewRepositoryContextHandle(handle string) error` | `internal/cli/review_facade.go`, `review_next_transition.go`, `review_start_contract.go`, `review_status_contract.go` |
| `DeriveReviewRepositoryContextHandle(ctx context.Context, repo string, binding ReviewRepositoryContextBinding) (string, error)` | `internal/cli/review_facade.go`, `review_lens_context.go`, `review_provider_roles.go` |
| `ResolveReviewRepositoryContext(ctx context.Context, repo, handle string, binding ReviewRepositoryContextBinding) (string, error)` | `internal/cli/review_incident.go` |
| `ResolveReviewRepositoryContextBinding(ctx context.Context, repo, handle string, binding ReviewRepositoryContextBinding) (string, ReviewRepositoryContextBinding, error)` | `internal/cli/review_lens_context.go` |
| `ErrReviewRepositoryContextV2BindingUnusable`, type `ReviewRepositoryContextV2ResolutionError` | `internal/cli/review_incident.go` |
| `OpenRepositoryIdentityLease(ctx context.Context, repo string) (*RepositoryIdentityLease, error)` | `internal/cli` (`review_defect_report.go`, `review_facade_new_lineage.go`, `review_mode.go`, `review_rejected_result.go`, `review_start_lineage.go`); `compact_store.go`, `lineage_occupancy.go`, `rdd_mode.go`, `store_reset.go` |
| `(*RepositoryIdentityLease).Identity() RepositoryIdentity` | the same CLI files; `acknowledged_predecessor.go`, `compact_store.go`, `lineage_occupancy.go`, `store_reset.go` |
| `(*RepositoryIdentityLease).Validate(ctx context.Context) error` | `acknowledged_predecessor.go`, `compact_store.go` |
| `RepositoryIdentity` fields `RepositoryRoot`, `GitCommonDir`, `RepositoryRef` | `internal/cli` (`review_defect_report.go`, `review_mode.go`, `review_rejected_result.go` use `GitCommonDir`; `review_facade_new_lineage.go`, `review_start_lineage.go` use `RepositoryRef`); `acknowledged_predecessor.go`, `store_reset.go` (`RepositoryRoot`, `GitCommonDir`); `compact_store.go`, `lineage_occupancy.go` (`RepositoryRef`) |
| `PrepareReviewRepositoryRoot(ctx context.Context, workspace string) (string, error)` | `internal/cli/review_assess.go`, `review_facade.go` |
| `ReviewRootResolutionReportsNoRepository(err error) bool` | `internal/cli/review_mode.go` |
| `ErrConcurrentUpdate` | `authority_disposition_plan.go`, `compact_abandon.go`, `compact_result_reopen.go`, `compact_reviewer_capture.go`, `compact_revision_conflict.go`, `compact_store.go`, `compact_unachievable_lens.go`, `rar_path_safety.go`, `snapshot.go`, `store_lock.go`, `target_status_projection.go` |
| `ErrInvalidSuccessor` | `compact_store.go` |
| `SyncReviewDirectory(path string) error` | `authority_disposition_execute.go`, `compact_reclaim.go`, `rar_path_safety.go`, `review_session_permission.go`, `store_reset.go` |
| `writeAtomic(path string, payload []byte, mode os.FileMode) error` | `authority_disposition_execute.go`, `compact_reclaim.go`, `compact_reviewer_capture.go`, `compact_store.go`, `compact_terminal_consumption.go`, `compact_unachievable_lens.go` |
| `publishNoReplace(source, destination string) error` | `rar_path_safety.go` |
| `validateLineageID(lineageID string) error` | `artifact_subject.go`, `authority_repair.go`, `compact.go`, `compact_abandon.go`, `compact_burn.go`, `compact_reclaim.go`, `compact_result_reopen.go`, `compact_store.go`, `compact_terminal_consumption.go`, `correction_plan_request.go`, `lineage_occupancy.go`, `receipt.go`, `status.go`, `target_status.go`, `targeted_validation_request.go` |
| `snapshotsEqual(previous, next Snapshot) bool` | `compact.go`, `compact_recovered_evidence.go`, `compact_result_reopen.go`, `compact_store.go`, `snapshot.go` |
| `reviewAuthorityRoot(ctx context.Context, repo string) (string, string, error)` | `authority_disposition_execute.go`, `compact_abandon.go`, `compact_burn.go`, `compact_inspect.go`, `compact_reclaim.go`, `compact_result_reopen.go`, `compact_store.go`, `compact_terminal_consumption.go`, `lineage_occupancy.go`, `status.go`, `store_lock.go` |
| `reviewAuthorityRootIn(gitCommonDir string) string`, `openRepositoryIdentityLeaseAtRoot(ctx context.Context, root string) (*RepositoryIdentityLease, error)` | `acknowledged_predecessor.go` |
| `reviewRepositoryIdentity(ctx context.Context, repo string) (reviewRepositoryIdentityRecord, error)`, type `reviewRepositoryIdentityRecord` fields `RepositoryRoot`, `GitCommonDir`, `GitDir` | `frozen_candidate_context.go` |
| `reviewRepositoryIdentityRecordFromLease(lease *RepositoryIdentityLease) reviewRepositoryIdentityRecord` (field `GitCommonDir`) | `rdd_mode.go` |
| `reviewRepositoryContextV2HandlePrefix`, `resolveReviewRepositoryContextV2TokenForCorrectedInspection(ctx context.Context, repo, handle string, binding ReviewRepositoryContextBinding) (string, ReviewRepositoryContextBinding, error)`, `resolveOpaqueReviewRepositoryContext(ctx context.Context, handle string) (string, ReviewRepositoryContextBinding, error)`, `resolveTargetedValidationReviewRepositoryContext(ctx context.Context, repo, handle string, requested ReviewRepositoryContextBinding) (string, ReviewRepositoryContextBinding, reviewTargetedValidationContext, error)`, `reviewTargetedValidationContext` fields `RequestHash`, `CorrectionCandidateTree` | `corrected_inspection.go` |

**Package variables tests reassign**: `syncReviewDirectory`
(`store_test.go`, `compact_atomic_start_test.go`, `compact_reclaim_test.go`,
the T12 contract test), `legacyStoreWarnings` (`legacy_store_test.go`, the
T12 contract test), `renameNoReplace` (`publish_immutable_darwin_test.go`,
the T12 contract test). Each must stay an assignable package variable of
its type.

**Used only by existing tests** (before the T12 contract test):
`ReviewRepositoryContextSchema`, `reviewRepositoryContextV2DigestBytes`,
`ErrRepositoryIdentityChanged`, type `RepositoryIdentityLease`,
`(*RepositoryIdentityLease).StorageKey() string`, `RepositoryIdentity.GitDir`,
type `reviewRepositoryContextFile` and its fields `Schema`, `Handle`,
`LineageID`, `TargetIdentity`, `Revision`, `RepositoryIdentity`,
`RepositoryRoot`, `GitCommonDir`, `GitDir`, `reviewRepositoryIdentityRecord`
field `RepositoryIdentity`, `SnapshotsEqualExact(previous, next Snapshot) bool`,
`mkdirAllSync(path string, mode os.FileMode) error`,
`removeLegacyReviewStore(gitCommonDir string)`, and:

```go
func ResolveHistoricalReviewRepositoryContextBinding(ctx context.Context, handle string) (string, ReviewRepositoryContextBinding, error)
func deriveReviewRepositoryContextV2Token(ctx context.Context, repo string, binding ReviewRepositoryContextBinding) (string, error)
func resolveReviewRepositoryContextV2Token(ctx context.Context, repo, handle string, binding ReviewRepositoryContextBinding) (string, ReviewRepositoryContextBinding, error)
func resolveReviewRepositoryDirectories(ctx context.Context, root string) ([]reviewRepositoryDirectoryIdentity, error)
func reviewRepositoryContextHandle(binding ReviewRepositoryContextBinding, identity reviewRepositoryIdentityRecord) string
func reviewRepositoryContextPath(handle string) (string, error)
func validReviewRepositoryContextV2Handle(handle string) bool
```

`repository_context_test.go` (a compatibility test, section 8) uses most of
these, including its own writer `DeriveHistoricalReviewRepositoryContextHandle`
built from `reviewRepositoryIdentity`, `reviewRepositoryContextHandle`,
`reviewRepositoryContextPath` and `reviewRepositoryContextFile`; their
signatures and the v1 formats must not change.

**Additionally used by `rt_t12_contract_test.go`**: the constants
`reviewRepositoryContextHandlePrefix`, `reviewRepositoryContextV2Schema`,
`reviewRepositoryLocatorMaxBytes`, `reviewRepositoryContextV2MaxDecodedBytes`,
`reviewRepositoryContextV2MaxEncodedBytes`; `errInvalidReviewRepositoryContextV2`,
`lineageIDPattern`, `resolveReviewRepositoryContextLoadedHook`; type
`RepositoryIdentity`; types `reviewRepositoryContextV2Token` (all fields),
`reviewRepositoryDirectoryIdentity` (field `path`),
`reviewRepositoryControlIdentity` (fields `path`, `payload`, `hasPayload`),
`reviewTargetedValidationContext`, `reviewRepositoryContextIdentityError`,
`reviewRepositoryContextTargetedValidationError`, `directorySyncError`
(fields `path`, `cause` of each), `reviewRepositoryContextFile.TargetedValidation`;
lease fields `identity`, `storageKey`, `gitControl`, `commonControl`; the
`Error`/`Unwrap` methods of 3.1; and:

```go
func canonicalLocatorDirectory(path string) (string, error)
func captureReviewGitCommonDirectoryControl(gitDir, commonDir reviewRepositoryDirectoryIdentity) (*reviewRepositoryControlIdentity, error)
func captureReviewRepositoryControl(path string, allowDirectory, allowSymlink bool) (reviewRepositoryControlIdentity, error)
func captureReviewRepositoryDirectory(path string) (reviewRepositoryDirectoryIdentity, error)
func correctedInspectionAuthorityOpen(binding ReviewRepositoryContextBinding, record CompactRecord) bool
func encodeReviewRepositoryContextV2Token(token reviewRepositoryContextV2Token) (string, error)
func ensureReviewRepositoryContextStorageRoot(home string) (string, error)
func invalidReviewRepositoryContextV2Resolution(cause error) error
func locatorPathStrictlyWithin(base, candidate string) bool
func locatorPathWithin(base, candidate string) bool
func openReviewRepositoryContext(path string) (*os.File, error)
func privateLocatorDirectoryModeSafe(mode fs.FileMode) bool
func privateLocatorFileModeSafe(mode fs.FileMode) bool
func readReviewRepositoryControlPayload(path string, info fs.FileInfo) ([]byte, error)
func replaceFileAtomic(source, destination string) error
func repositoryIdentityChanged(cause error) error
func resolveReviewRepositoryDirectory(ctx context.Context, root, selector string) (reviewRepositoryDirectoryIdentity, error)
func reviewGitCommandExited128(err error, args ...string) bool
func reviewIsolatedProbeReportsNoRepository(err error) bool
func reviewRepositoryContextHome() (string, error)
func reviewRepositoryIdentityAtRoot(ctx context.Context, root string) (reviewRepositoryIdentityRecord, error)
func reviewRepositoryIdentityHash(identity reviewRepositoryIdentityRecord) string
func reviewWorkspaceHasGitMetadata(workspace string) (bool, error)
func sameLocatorDirectory(left, right string) bool
func validReviewRepositoryContextHandle(handle string) bool
func validateLineageID(lineageID string) error
func validatePrivateLocatorDirectory(base, dir string) error
func validateReviewRepositoryContextBinding(binding ReviewRepositoryContextBinding) error
func validateReviewRepositoryContextRecord(ctx context.Context, repo string, binding ReviewRepositoryContextBinding, record CompactRecord) error
func validateReviewRepositoryControl(control reviewRepositoryControlIdentity) error
```

Every other name declared in the unit (`matchReviewRepositoryContextV2Handle`,
`canonicalReviewRepositoryContextV2Payload`, `validReviewRepositoryContextV2Path`,
`resolveOpaqueReviewRepositoryContextRecord`, `readReviewRepositoryContext`,
`decodeReviewRepositoryContext`, `validRepositoryIdentityLease`,
`(*RepositoryIdentityLease).validateCapturedIdentity`, `identityHash`,
`publishNoReplaceByCopy`, field `info` of the identity structs) is internal
to the unit, subject to the deadcode rule.

### 6.2 Identifiers the unit uses from the rest of the package (49)

Types and fields: `CompactRecord` (`State`), `CompactState` (`LineageID`,
`State`, `InitialSnapshot`, `CurrentSnapshot`, `CapturePhaseRevision`,
`ProposedCorrectionLines`, method `CorrectionAttemptConsumed`),
`CompactStore` (method `LoadContext`), `Snapshot` (`Kind`, `Projection`,
`UnbornHead`, `GeneratedPathInterpretation`, `BaseTree`, `CandidateTree`,
`PathsDigest`, `IntendedUntracked`, `IntendedUntrackedProof`, `LedgerIDs`,
`Paths`, `Identity`), `SnapshotBuilder` (`Repo`, methods
`ResolveRepositoryRoot`, `repositoryRoot`), `GitCommandError` (`Args`,
`ExitCode`), `TargetedValidationRequest` fields `RequestHash`,
`CorrectionCandidateTree`, `CorrectionTargetIdentity`.

Constants: `StateReviewing`, `StateValidating`, `StateCorrectionRequired`,
`StatusPhaseRepositoryIdentityResolution`.

Functions: `BuildTargetedValidationRequest`, `CompactAuthoritativeStore`,
`StartStatusPhase`, `bareRepositoryFailure`, `canonicalGitDirectory`,
`canonicalRepositoryPath`, `equalStrings`, `resolveGitDirectory`, `runGit`,
`runGitIsolated`, `validGitTree`, `validSHA256`.

### 6.3 File names

Keep the six names: `.refusal-ratchet-baseline.txt` and
`.deadcode-baseline.txt` key entries by file path, the partition plan names
all six, and the build constraint of section 3.9 depends on the `_darwin`
suffix. Keep `process_liveness_unix.go` as a file with only the package
clause.

### 6.4 Names declared by test files

The same list as section 6.4 of `docs/specs/go/reviewtransaction-t14.md`
(one package, one list): every `Test…` name, every name starting with
`contractT` (now including `contractT12…` and `mustContractT12Lstat`), and
the helper names listed there. Non-test code must not declare any of them.
In this unit's area the tests declare `DeriveHistoricalReviewRepositoryContextHandle`,
`historicalReviewRepositoryContextFixture`, `initRepositoryIdentityLeaseWorktree`,
`assertRepositoryIdentityStorageKey`, `openedPathIdentity`; the T12
contract test reuses `canonicalTempDir`, `initSnapshotRepo`,
`runSnapshotGit`, `requireSnapshotGit`, `hash` and
`initRepositoryIdentityLeaseWorktree`.

### 6.5 Source-scanning tests and baselines

- **Deadcode ratchet** (`.deadcode-baseline.txt`): five entries,
  `repository_locator.go` `RepositoryIdentityLease.StorageKey`,
  `ResolveHistoricalReviewRepositoryContextBinding`,
  `locatorPathStrictlyWithin`, `resolveReviewRepositoryDirectory`, and
  `store.go` `SnapshotsEqualExact`. Keep each in its file under its name
  (a vanished entry only prints a note, but the baseline should stay
  accurate); every other function must stay reachable from `cmd/lsh`.
- **Refusal ratchet** (`.refusal-ratchet-baseline.txt`). Frozen today (each
  needs a site with exactly this literal in this file):
  - `repository_locator.go`: `Git common directory relationship is
    invalid`, `Git repository selection must return exactly three path
    records`, `canonical repository reference changed`, `invalid review
    repository context binding`, `invalid review repository context
    handle`, `repository Git control entry changed during resolution`,
    `repository Git control entry has an unsupported type`, `repository Git
    control entry has no bounded payload`, `repository Git control entry
    identity changed`, `repository Git control entry payload changed`,
    `repository Git control file changed while opening`, `repository Git
    control file changed while reading`, `repository Git control file is
    unreadable or oversized`, `repository Git control link changed while
    reading`, `repository Git control link is invalid`, `repository
    common-directory control entry changed during resolution`, `repository
    directory identity changed during resolution`, `repository directory
    identity changed`, `repository identity changed`, `repository identity
    lease is not initialized`, `repository root identity changed`, `review
    repository context changed while opening`, `review repository context
    directory escapes its private root`, `review repository context
    directory is invalid`, `review repository context directory is unsafe`,
    `review repository context is not a private regular file`, `review
    repository context is oversized`, `review repository context is stale
    or has no live matching authority` (the `errors.New` sites and the
    `Error()` return of the targeted-validation error), `review repository
    context private root is unsafe`, `review repository context storage
    root escapes HOME`, `review repository identity path is not a
    directory`;
  - `store.go`: `lineage_id must be a canonical lowercase kebab-case
    identifier of at most 128 bytes`, `review transaction changed
    concurrently`, `review transaction successor is invalid`.

  By-design markers today (`// refusal:by-design <shape>: <reason>`,
  trailing on the line unless noted): operator-knowledge on the
  `ErrReviewRepositoryContextV2BindingUnusable` declaration, on the
  `review repository context binding is invalid` site in
  `ResolveReviewRepositoryContext`, and on `invalid historical review
  repository context handle`; world-action on the record's `review
  repository context binding is invalid`, `review repository context
  identity is invalid`, the `errors.New` `review repository context
  identity changed`, the same text returned by
  `reviewRepositoryContextIdentityError.Error` (marker on the line above
  the `return`), and `review repository context storage root is
  unavailable`. Messages built with `%w`, `Sprintf` returns and the
  `ReviewRepositoryContextV2ResolutionError.Error` return (not a literal)
  are outside the ratchet.
- **Guards**: no `guard:` marker in the unit; `corrected_inspection.go`
  carries the prefix-dispatch marker that depends on
  `reviewRepositoryContextV2HandlePrefix`.
- **Literal scans**: the only `lsh` text is the legacy warning's `lsh:`
  prefix, which names no command; `gentle-ai` appears only as the legacy
  directory name and in that warning.
- `internal/gofmtcheck` requires gofmt-clean files.

## 7. Dependencies on other packages

| Package | Used for |
|---|---|
| standard library | `bytes`, `context`, `crypto/sha256`, `crypto/subtle`, `encoding/hex`, `encoding/json`, `errors`, `fmt`, `io`, `io/fs`, `os`, `path/filepath`, `regexp`, `strings`, `syscall` |
| `golang.org/x/sys/unix` | `RenameatxNp`, `AT_FDCWD`, `RENAME_EXCL`, `ENOTSUP`, `EINVAL`, `ENOSYS` (Darwin file only) |

## 8. Tests

Existing tests around the unit: the compatibility tests
`repository_context_test.go` (rctx1 read-only resolution, rctx2 opacity,
round trip, tamper and confinement refusals, moved worktree) and
`legacy_store_test.go` (legacy removal and warning), which stay untouched
with their fixtures; `repository_identity_lease_test.go`,
`repository_bootstrap_test.go`, `store_test.go` (snapshot equality, write
and mkdir syncs, plus store-lock tests owned by T13),
`publish_immutable_darwin_test.go`, `git_identity_memo_test.go`,
`repository_selection_boundary_test.go`, `git_authority_path_test.go`,
`legacy_history_opaque_test.go`, and in `internal/cli` the repository
context, rctx2 error code (`review_rctx2_error_codes_test.go`,
`cli_r7_contract_test.go`), incident, lens context and status timing tests.

Added: `internal/reviewtransaction/rt_t12_contract_test.go` (23 tests,
`TestContractT12…`). It pins every constant and sentinel text; the binding,
identity-record, locator and token JSON; the identity hash, v1 and v2
handle formulas against hand-written preimages and literals, path cleaning
and HTML escaping, and every v2 preimage refusal; both handle shapes and
`ValidateReviewRepositoryContextHandle`; the locator path and its v2
refusal; lineage and binding validation; resolver dispatch, the outer
binding precheck, the typed error chains and texts; v2 derivation refusals,
the derived handle formula on a real repository, and the three v2
resolvers on a repository without authority (typed cause, bare sentinel on
mismatch, nothing created); rctx1 resolution success, the size bound, a
targeted section, and nineteen refusals in order (storage root, directory
modes, file mode and symlink, oversize, unknown field, second value,
schema, relative path, targeted tree, foreign handle, identity digest,
substituted lineage, subdirectory root, vanished repository) and the
in-place `.git` replacement that still resolves; the private
path helpers; lease nil, cancellation and well-formedness rules, layout of
plain and linked worktrees, and the wrapped `Validate` texts; control
capture kinds, bounds and revalidation texts; every `commondir` payload
rule; the no-repository classification and metadata scan; bootstrap at the
workspace, refusal under unusable parent metadata, a missing workspace and
cancellation; the authority root (plain, linked, subdirectory, outside a
repository), legacy symlink removal and the exact warning line; directory
sync tolerance and the sync error text; `writeAtomic` sync order, modes,
replacement and what each failure leaves; `mkdirAllSync` through files and
symlinks; snapshot equality field by field; `publishNoReplace` arguments
and fallback failures; and the record check and corrected-inspection
predicate tables.

### Not pinned by a test

- The mid-resolution race refusals (`… changed during resolution`,
  `repository root identity changed`, `… changed while opening` /
  `… while reading`, `canonical repository reference changed`): they need
  a concurrent replacement between two system calls.
- `Git repository selection must return exactly three path records` and
  `review repository context storage root escapes HOME` (need contradictory
  Git output or a home outside itself).
- `review repository context directory is invalid` (a `..` component
  cannot survive `filepath.Rel` of cleaned paths) and the unreachable
  `review repository context binding is invalid` of
  `ResolveReviewRepositoryContext`.
- A symlink control target longer than 65536 bytes.
- The isolated probe succeeding inside an apparently unversioned
  directory, and `git init` failing.
- The copy fallback's copy, sync and close failure cleanup, and a failing
  source removal after a successful copy.
- Status-phase accounting of the two entry points (owned by the status
  timing tests).
- A full rctx2 resolution against live authority in each state (covered by
  `repository_context_test.go` for `reviewing` and by the CLI tests).

## 9. Defects and oddities (pinned as-is)

1. **Cancellation is reported as the sentinel on the rctx2 path**: a done
   context makes derivation and the v2 resolvers return
   `invalid rctx2 repository context`, not `context.Canceled`; the lease
   and the rctx1 reader return the context error.
2. **`ValidateReviewRepositoryContextHandle` accepts rctx1 shapes** that
   every current resolver then refuses; only the historical decoder reads
   them.
3. **The rctx1 identity check compares a directory with itself**: the
   stored paths are re-statted at the same moment as the live ones, so a
   `.git` replaced in place under the same path still resolves; only a
   stored path naming a different directory (a subdirectory root, a moved
   worktree) fails.
4. **Two different refusals share `review repository context identity
   changed`**: the typed error (cause reachable) when re-identification
   fails, and a plain `errors.New` when the paths differ.
5. **`ResolveReviewRepositoryContext` reports an invalid binding two
   ways**: the sentinel for any handle starting with `rctx2_`, including a
   malformed one, and the generic binding text for everything else.
6. **The locator payload is decoded twice**, once inside the reader and
   once by the caller; and a locator whose directories are private but
   whose `.lsh` is world-readable is accepted.
7. **`repositoryIdentityChanged` flattens its cause with `%v`**, so the
   reason is only in the text, never reachable through `errors.Is`/`As`.
8. **`canonicalLocatorDirectory` trims surrounding white space** from the
   path before resolving it, so `"  /x\n"` names `/x`.
9. **The targeted validation request is built twice** on the targeted
   resolver path when the authority is in correction with a forecast (once
   in the record check, once by the caller), and the second failure is
   flattened to the bare sentinel.
10. **`writeAtomic` reports a failure after publishing**: when the final
    directory sync fails the new content is already in place.
11. **`mkdirAllSync` tries `os.Mkdir` on every ancestor**, and syncs the
    parent as spelled (a symlink path, not its target).
12. **The copy fallback applies the umask** to the source's permission
    bits, while a real rename keeps them exactly; neither path syncs the
    directory.
13. **`resolveReviewRepositoryContextLoadedHook` is never called**, and
    `locatorPathStrictlyWithin`, `resolveReviewRepositoryDirectory`,
    `StorageKey`, `SnapshotsEqualExact` and the historical resolver have no
    production caller (deadcode baseline).
14. **`snapshotsEqual` ignores `UnbornHead`**; only `SnapshotsEqualExact`
    compares it.
15. **`process_liveness_unix.go` is empty** and builds on every platform
    despite its name.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/cli/review_rctx2_error_codes_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/reviewtransaction/compact_atomic_start_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/compact_reclaim_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/git_authority_path_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/git_identity_memo_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/legacy_history_opaque_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/publish_immutable_darwin_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/repository_bootstrap_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/repository_context_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/repository_identity_lease_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/repository_selection_boundary_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
