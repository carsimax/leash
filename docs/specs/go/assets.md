# Package `internal/assets` — behavior specification (Go code only)

Import path: `github.com/gentleman-programming/gentle-ai/v5/internal/assets`

Source files today: `assets.go`, `managed_digest.go`, `shared_skill_files.go`.
Package name `assets`.

This specification covers the Go code: the embed declaration and four
accessors. The embedded files themselves (prompts, skills, themes, scripts)
are content with their own tests and are not described here.

## 1. Purpose

Compile the files lsh installs into the binary and hand them out:

1. one embedded file system, `FS`, holding four directory trees;
2. `Read` / `MustRead` to fetch one embedded file as a string;
3. `ManagedDigest`, a content digest over every embedded file, used to tell
   whether two builds ship the same assets;
4. `SharedSkillFileNames`, the list of files in the shared skill directory.

Dependencies: standard library only (`embed`, `io/fs`, `crypto/sha256`,
`encoding/hex`, `sort`, `strings`, `fmt`).

### Importers and the identifiers they use

| Importer | Identifiers |
|---|---|
| `internal/cli/review_asset_provenance.go` | `ManagedDigest` |
| `internal/components/agentguidance` | `MustRead`, `Read`, `FS` (`fs.Stat`) |
| `internal/components/engram`, `internal/components/persona` | `MustRead` |
| `internal/components/reviewassets` | `MustRead`, `Read` |
| `internal/components/skills` | `FS`, `Read`, `SharedSkillDir`, `SharedSkillFileNames` |
| `internal/components/uninstall` | `FS` |
| `internal/update/upgrade` | `FS`, `SharedSkillDir`, `SharedSkillFileNames` |
| tests in `internal/app`, `internal/cli`, `internal/components/*`, `internal/update/upgrade` | all of the above |

Importers pass `FS` to `io/fs` helpers (`fs.Stat`, `fs.WalkDir`,
`fs.ReadDir`) and call its methods `ReadDir` and `ReadFile` directly, so `FS`
must stay a variable of type `embed.FS`, not an interface.

## 2. Exported API

```go
var FS embed.FS

func MustRead(path string) string
func Read(path string) (string, error)

func ManagedDigest() (string, error)

const SharedSkillDir = "skills/_shared"
func SharedSkillFileNames() ([]string, error)
```

Error and panic values:

| Value | From |
|---|---|
| the `*fs.PathError` of the embedded file system, **unwrapped**; text `open <path>: file does not exist` for a missing path | `Read` |
| panic with the **string** `assets: ` + that error's text, e.g. `assets: open nope.md: file does not exist` | `MustRead` |
| the walk or read error, unwrapped | `ManagedDigest` |
| `list embedded skills/_shared: <cause>` (wrapped) | `SharedSkillFileNames` |

### Unexported identifiers the package's own tests use (must exist, same shape)

| Identifier | Shape | Contract |
|---|---|---|
| `managedDigest` | `func managedDigest(fsys fs.FS) (string, error)` | The digest of section 3.3 computed over any file system. `ManagedDigest()` is `managedDigest(FS)`. `managed_digest_test.go` calls it with `fstest.MapFS` fixtures. |

No test reassigns a package-level variable.

### Names declared by test files (do not reuse in non-test code)

Internal package (`assets`): `sharedReferenceInvitesSDD`,
`retiredWorkRunCeremonyTokens`, `formatterCandidate`,
`formatterOrderingFixture`, `normalizeFixture`,
`directReplyEnglishNoCodeSwitchRequired`, `allReviewLifecycleAssetPaths`,
`readRepoRootFile`, `preWriteArtifactSelfCheckRequired`,
`neutralToneDialectAntiDriftRequired`, `plannedPathCarveOut`,
`rejectsPlannedPaths`, `retiredWorkflowReferenceAllowlist`,
`runtimeIdentityBindingRegexp`, `runtimeAgentIDPlaceholderForAssets`,
`collectSharedFilesByReadDir`, `embeddedSkillPaths`, `skillFrontmatter`,
`skillDirBasename`, `extractSkillFrontmatter`, `unquote`, `isQuotedScalar`,
`frontmatterError`, `errFrontmatter`. External package (`assets_test`):
`contractPanic` and the `TestContract…` functions in
`assets_contract_test.go`.

`.deadcode-baseline.txt` names nothing in this package.

## 3. Behavior

### 3.1 Embedded roots

`FS` embeds exactly four directories that sit next to the Go files, each
with the `all:` prefix:

```text
claude/     agents/, orchestrator/{rules,skills}/, statusline/, themes/, and three top-level .md files
engram/     protocol.md
generic/    agent-language-contract.md, persona-neutral.md, remote-authorization-contract.md
skills/     _shared/ and one directory per bundled skill
```

- `fs.ReadDir(FS, ".")` returns `claude`, `engram`, `generic`, `skills`, in
  that order, all directories. Nothing else in the package directory is
  embedded: not the Go files, not the `LICENSE` file that sits there.
- The `all:` prefix matters: without it, names starting with `_` or `.` are
  left out, and `skills/_shared` would vanish.
- Paths are slash-separated and relative, with no leading `./` or `/`, on
  every platform.

### 3.2 `Read` and `MustRead`

- `Read(path)` returns the file's bytes as a string and nil, or `""` and the
  error of `FS.ReadFile(path)` unchanged.
- `MustRead(path)` returns the same string, or panics with a string (not an
  error value) made of `assets: ` and the error text.
- A path that does not exist, the empty path, and any path the embedded file
  system considers invalid (leading `/`, `./`, a `..` element, a backslash)
  all report `open <path>: file does not exist`, satisfy
  `errors.Is(err, fs.ErrNotExist)`, and are a `*fs.PathError`.
- A directory path is an error too, but not a "does not exist" one.
- No caching, no trimming, no newline normalisation.

### 3.3 `ManagedDigest`

Returns `sha256:` followed by 64 lowercase hex digits, computed as:

1. walk the whole file system from `.` and collect the path of every
   non-directory entry;
2. sort the paths (plain byte order);
3. feed one SHA-256 hash, for each path in order: the path bytes, one NUL
   byte, the file bytes, one NUL byte.

A walk or read error is returned with an empty string. The result depends
only on the embedded bytes and paths: not on build metadata, call count or
iteration order. Two files swapped, renamed or edited change it.

Example: a file system holding only `a.txt` with content `x` digests the
bytes `a.txt\0x\0`.

### 3.4 `SharedSkillFileNames`

- Walks `FS` from `SharedSkillDir`, recursively, and returns every
  non-directory entry as a path **relative to that directory** (the
  `skills/_shared/` prefix removed), slash-separated, sorted in byte order.
  A nested file would be reported as `sub/name.md`.
- Returns a new slice on every call.
- A walk error is returned as `nil` and `list embedded skills/_shared: <cause>`.
- Today the list is `README.md`, `engram-convention.md`,
  `persistence-contract.md`, `research-lifecycle.md`,
  `review-ledger-contract.md`, `skill-resolver.md`, `verify-method.md`
  (capital letters sort first). The list is derived, never written down in
  Go: install, sync and upgrade all take it from this function.

## 4. Assets and file formats

The package defines no file format. Layout facts other packages rely on
(pinned by the existing asset tests, listed here so the embed line is not
narrowed by mistake):

| Path | Consumer |
|---|---|
| `claude/agents/<name>.md` | `reviewassets` (native agents) |
| `claude/orchestrator/rules/*.md`, `claude/orchestrator/skills/*.md` | `agentguidance` |
| `claude/statusline/lsh-statusline.sh`, `claude/themes/*.json` | `reviewassets` |
| `claude/output-style-neutral.md`, `claude/persona-neutral-residual.md`, `claude/rule-commits.md` | `persona` |
| `engram/protocol.md` | `engram` |
| `generic/*.md` | `persona`, `agentguidance`, `reviewassets` |
| `skills/<skill>/SKILL.md` and support files, `skills/_shared/*` | `skills`, `upgrade`, `uninstall` |

## 5. Tests and file placement

Existing tests: 16 files in the internal package. Almost all of them check
asset **content**; the ones that exercise the Go code are
`TestMustReadPanicsOnMissingFile`, `TestAllEmbeddedAssetsAreReadable`,
`managed_digest_test.go` and `shared_skill_files_test.go`.

Added: `assets_contract_test.go` (external package `assets_test`, 6 tests):
the four roots, the `all:` behavior, `Read`/`MustRead` success and failure
values, the digest algorithm recomputed independently over `FS`, and the
shared file listing.

### Not pinned by a test

- Error paths of `ManagedDigest` and `SharedSkillFileNames`: the embedded
  file system cannot fail a walk or a read.

## 6. Defects and oddities (pinned as-is)

1. **`MustRead` panics with a string**, not an error, so a recover cannot use
   `errors.Is` on it.
2. **Invalid paths are reported as "file does not exist"**, the same as a
   missing file (this is how `embed.FS` behaves).
3. **`ManagedDigest` covers every embedded file**, including ones no
   component installs, so any asset edit changes the digest.
4. **`FS` is an exported variable**; nothing prevents another package from
   reassigning it.
5. **A `LICENSE` file sits in the package directory but is not embedded**;
   the embed line names directories only.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/assets/managed_digest_test.go` | deleted; covered by `internal/assets/assets_contract_test.go`, `internal/assets/language_contract_test.go` |
| `internal/assets/shared_skill_files_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/assets/assets_contract_test.go`, `internal/assets/assets_test.go`, `internal/assets/bundled_skill_parity_test.go`, `internal/assets/defect_workflow_skill_text_test.go` and 11 more in `internal/assets/` |
