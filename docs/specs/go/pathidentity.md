# Package `internal/pathidentity` — behavior specification

Import path: `github.com/gentleman-programming/gentle-ai/v5/internal/pathidentity`

## 1. Purpose

Answers two questions about filesystem paths by asking the operating system,
never by comparing strings:

- do two paths name the same existing directory?
- is one path the given root directory or something beneath it?

The policy: identity is whatever a lookup of both paths reports (same device
and inode, i.e. `os.SameFile` on two `os.Stat` results). This is the only rule
that is right for symlinked ancestors (`/var` vs `/private/var` on macOS),
case-insensitive volumes (`repo` vs `REPO` on default APFS) and
Unicode-equivalent names (NFC vs NFD on APFS). Resolving symlinks and then
comparing strings handles only the first of these; canonicalizing one operand
and not the other handles none.

Standard library only (`os`, `path/filepath`). No imports from this module.

### Importers

| Importer file | Identifiers used |
|---|---|
| `internal/reviewtransaction/snapshot.go` | `Contains` (rejects a path outside the repository root), `SameDirectory` |
| `internal/reviewtransaction/repository_bootstrap_test.go` | `SameDirectory` |
| `internal/cli/review_repository_bootstrap_test.go` | `SameDirectory` |

## 2. Exported API

```go
func SameDirectory(left, right string) bool
func Contains(root, path string) bool
```

No exported types, constants or variables. The test file is in the internal
test package but uses only these two functions plus helpers it defines itself
(`aliasedRoots`, `lexicallyWithin`); the implementation must **not** declare
package-level identifiers with those two names, or the tests stop compiling.

## 3. Behavior

Both functions return only a boolean; every failure (missing path, permission
error, not a directory) is reported as `false`. They never panic, never write,
and never change the working directory. They are safe for concurrent use. The
answer is a point-in-time observation: a concurrent rename can invalidate it,
and callers needing a race-free answer must hold an open descriptor instead.

### 3.1 `SameDirectory(left, right)`

True exactly when all of these hold:

1. a symlink-following stat of `left` succeeds and reports a directory;
2. the same for `right`;
3. the two stat results denote the same file according to the OS.

The operands are treated symmetrically and neither is cleaned, made absolute
or symlink-resolved beforehand (the lookup does that). Relative paths are
resolved against the process working directory by the OS.

| Case | Result |
|---|---|
| Real path vs the same directory reached through a symlinked ancestor | true (both argument orders) |
| A directory vs a symlink that points at it | true (observed) |
| Two spellings differing only in case | true on a case-insensitive volume, false on a case-sensitive one where both exist |
| Path that does not exist, even compared with itself | false |
| Regular file compared with itself | false |
| Either operand is the empty string | false (observed: `("","")` and `(".","")` are false) |
| Two different directories | false |

### 3.2 `Contains(root, path)`

True when `path` is `root` itself or lies beneath it.

1. `root` must stat (following symlinks) as an existing directory; otherwise
   the result is false for every `path`.
2. `path` is made absolute lexically (relative to the working directory; this
   also cleans `.` and `..` segments). If that fails the result is false.
3. Starting with that absolute path and then moving to its lexical parent
   repeatedly, each candidate is tested: if it stats as a directory that is
   the same file as `root`, the result is true. Candidates that do not exist,
   are not directories, or cannot be statted are simply skipped.
4. When the filesystem (or volume) root has been tested without a match, the
   result is false. The walk is bounded by the number of path separators.

Consequences (all observed or tested):

| Case | Result |
|---|---|
| `root` vs `root`, in either spelling of an aliased directory | true |
| Existing descendant addressed through an aliased ancestor | true |
| Descendant that does not exist yet (any depth) | true — decided by the deepest ancestor that exists |
| Regular file inside `root` | true |
| Non-existent path "under" a regular file that is inside `root` | true |
| Sibling directory; parent of `root` | false |
| `root` does not exist | false, even for `root/child` |
| `root` is a regular file | false, even `Contains(file, file)` |
| `Contains(".", "")` and `Contains(".", "x/y")` | true (relative paths resolve against the working directory) |
| `Contains(d/dir, d/dir/../f)` | false (`..` is collapsed lexically before the walk) |
| Path that leaves `root` through a symlink component, e.g. `root/out/etc` where `root/out -> /` | true — lexical ancestry wins; see below |

Symlink policy for `Contains`: the stat at each level follows symlinks, but
the climb itself is lexical. A path that is lexically inside the root is
accepted even if one of its components is a symlink leading elsewhere. This
matches the lexical comparator the package replaced and is intentional;
callers that must refuse such paths resolve them first.

Deliberately unsupported: comparing two paths that both do not exist; second
guessing mount aliasing (one directory seen through two mounts of one device
is one identity; identical content on different devices is two); hard-linked
regular files (only directories have an identity here).

## 4. Data formats

None.

## 5. Test inventory

`identity_test.go` (internal test package, POSIX symlinks required):

- `TestSameDirectoryAcceptsTwoSpellingsOfOneDirectory`: aliased ancestor, symmetry.
- `TestContainsAcceptsAPathAddressedThroughAnAliasedAncestor`: existing nested
  directory through alias, both directions.
- `TestContainsAcceptsTheRootItself`.
- `TestContainsRejectsSiblingsAndAncestors`.
- `TestContainsAcceptsADescendantThatDoesNotExistYet`.
- `TestContainsRejectsEverythingWhenTheRootDoesNotExist`.
- `TestSameDirectoryRejectsPathsThatDoNotExist` (path vs itself).
- `TestSameDirectoryRejectsRegularFiles`.
- `TestSameDirectoryDefersCaseFoldingToTheVolume`: branches on whether the
  volume allowed a second directory differing only in case; checks both
  functions agree with the volume.

Behaviors with no test:

1. `SameDirectory` with one existing and one missing operand, and with one
   directory and one regular file (only "both missing" / "both file" are tested).
2. `SameDirectory` with a symlink pointing directly at the directory.
3. `SameDirectory` with two distinct existing directories on a volume where
   the test's case branch is not taken (plain inequality).
4. Empty-string operands.
5. `Contains` when `root` is a regular file.
6. `Contains` with a relative `path` and/or relative `root`.
7. `Contains` with a regular file inside the root, and a path below a regular file.
8. `Contains` with `..` segments that lexically leave the root.
9. `Contains` accepting a lexically-inside path whose symlink component leads outside.
10. `Contains` with a path whose intermediate ancestors are unreadable
    (permission denied levels are skipped, not fatal).

## 6. Improvement notes

- `Contains` performs one stat per ancestor level up to the filesystem root
  even after it has climbed above anything that could match. A cheap,
  behavior-preserving goal: no more than one stat per level, no repeated stat
  of the root, and no per-level allocation beyond the parent slice.
- Do not introduce string comparison as a shortcut or "fast path" for
  identity; a string-equal pair of non-existent paths must stay false, and the
  tests check this.
- Do not resolve symlinks on only one operand, and do not call
  `filepath.EvalSymlinks` at all: it fails for not-yet-created descendants and
  changes the answer for the symlink-escape case.
- Keep the root requirement strict (existing directory) so a missing root can
  never contain anything.
- No platform split is needed; the repository targets macOS only.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/cli/review_repository_bootstrap_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/pathidentity/identity_test.go` | deleted; covered by `internal/pathidentity/identity_contract_test.go` |
| `internal/reviewtransaction/repository_bootstrap_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |

It also names 9 test functions that no longer exist, removed with the deleted files or renamed by the rewrite: `TestContainsAcceptsADescendantThatDoesNotExistYet`, `TestContainsAcceptsAPathAddressedThroughAnAliasedAncestor`, `TestContainsAcceptsTheRootItself`, `TestContainsRejectsEverythingWhenTheRootDoesNotExist`, `TestContainsRejectsSiblingsAndAncestors`, `TestSameDirectoryAcceptsTwoSpellingsOfOneDirectory`, `TestSameDirectoryDefersCaseFoldingToTheVolume`, `TestSameDirectoryRejectsPathsThatDoNotExist`, `TestSameDirectoryRejectsRegularFiles`.
