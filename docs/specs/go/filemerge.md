# Package `internal/components/filemerge` — behavior specification

Import path: `github.com/gentleman-programming/gentle-ai/v5/internal/components/filemerge`

## 1. Purpose

The write primitives and text merges every managed write goes through. It has
three independent parts:

1. **Durable file replacement** (`WriteFileAtomic`, `WriteFileAtomicMode`,
   `WriteStreamAtomic`, `SyncDir`, `ExistingFileMode`,
   `RefuseLockedSettingsFile`): stage beside the destination, publish with a
   rename, read the destination back, and report truthfully what happened.
2. **Markdown section merge** (`InjectMarkdownSection`,
   `ExtractHTMLCommentSection`): a managed block delimited by HTML comment
   markers inside a user-owned document. Text outside the markers is never
   rewritten.
3. **JSON / JSONC merges** (`MergeJSONObjects`, `MergeJSONCObjects`,
   `MergeJSONObjectsForPath`, `MergeJSONDefaultsForPath`,
   `RemoveJSONCMembers` and helpers): overlay managed keys onto a user-owned
   settings document, with permission-rule protection, optional comment
   preservation and BOM preservation.

Parts 2 and 3 are pure functions on strings/bytes: no I/O, no globals mutated,
safe for concurrent use. Part 1 touches the filesystem and is described in
3.1–3.6. The package depends only on the standard library and must stay that
way (18 packages import it, including `internal/state` and `internal/backup`).

### Importers (non-test and test files together)

| Importer package | Identifiers used |
|---|---|
| `internal/agents/claude` | `InjectMarkdownSection`, `MergeJSONObjects`, `UnmarshalJSONObject`, `WriteFileAtomic`, `WriteFileAtomicMode`, `WriteResult` |
| `internal/backup` | `WriteFileAtomicMode` |
| `internal/cli` | `WriteFileAtomic`, `WriteFileAtomicMode`, `WriteResult` |
| `internal/components/agentguidance` | `ExistingFileMode`, `InjectMarkdownSection`, `WriteFileAtomic` |
| `internal/components/agenthooks` | `MergeJSONCObjects`, `UnmarshalJSONObject`, `WriteFileAtomic` |
| `internal/components/communitytool` | `InjectMarkdownSection`, `WriteFileAtomic` |
| `internal/components/engram` | `ExtractHTMLCommentSection`, `InjectMarkdownSection`, `MergeJSONObjects`, `UnmarshalJSONObject`, `WriteFileAtomic`, `WriteStreamAtomic` |
| `internal/components/mutationjournal` | `WriteFileAtomicMode` (assigned to a package variable of type `func(string, []byte, os.FileMode) (filemerge.WriteResult, error)`), `WriteResult` |
| `internal/components/permissions` | `CommentsNotPreservedWarning`, `ExistingFileMode`, `MergeJSONCObjects`, `MergeJSONObjectsForPath`, `UnmarshalJSONObject`, `WriteFileAtomic`, `WriteResult` |
| `internal/components/persona` | `CommentsNotPreservedWarning`, `ExistingFileMode`, `InjectMarkdownSection`, `MergeJSONCObjects`, `MergeJSONObjectsForPath`, `WriteFileAtomic`, `WriteResult` |
| `internal/components/retired` | `MarshalJSONPreservingPermissions`, `UnmarshalJSONObject`, `WriteFileAtomic`, `WriteFileAtomicMode` |
| `internal/components/reviewassets` | `ExistingFileMode`, `InjectMarkdownSection`, `MergeJSONCObjects`, `RemoveJSONCMembers`, `UnmarshalJSONObject` |
| `internal/components/skills` | `ExtractHTMLCommentSection`, `WriteFileAtomic`, `WriteResult` |
| `internal/components/uninstall` | `InjectMarkdownSection`, `MergeJSONCObjects`, `RemoveJSONCMembers`, `UnmarshalJSONObject`, `WriteFileAtomic` |
| `internal/contextbridge`, `internal/oddsignal`, `internal/session`, `internal/skillregistry`, `internal/state` | `WriteFileAtomic` |

Per identifier: `WriteFileAtomic` (38 call sites) and `WriteResult` (43
mentions; importers read `.Changed` and `.Created`, build literals, and declare
`func(...) (filemerge.WriteResult, error)` seams) dominate.
`InjectMarkdownSection` 14, `UnmarshalJSONObject` 11, `WriteFileAtomicMode` 5,
`MergeJSONCObjects` 5, `ExistingFileMode` 4, `MergeJSONObjects` 3, and two each
for `WriteStreamAtomic`, `RemoveJSONCMembers`, `MergeJSONObjectsForPath`,
`ExtractHTMLCommentSection`, `CommentsNotPreservedWarning`; one for
`MarshalJSONPreservingPermissions`. Used only by this package's own tests:
`MergeJSONDefaultsForPath`, `RefuseLockedSettingsFile`,
`DecodeStrictJSONObject`, `RejectDuplicateJSONKeys`,
`JSONCTopLevelValueHasComments`, `SyncDir`, `StreamResult` (as a named type).

Importer tests assert on error text produced here (for example
`the replacement did not land`), so the strings in section 3 are contract.

## 2. Exported API

```go
type WriteResult struct {
	Changed bool
	Created bool
}

type StreamResult struct {
	Bytes  int64
	Digest string
}

func WriteFileAtomic(path string, content []byte, perm fs.FileMode) (WriteResult, error)
func WriteFileAtomicMode(path string, content []byte, perm fs.FileMode) (WriteResult, error)
func WriteStreamAtomic(path string, src io.Reader, perm fs.FileMode) (StreamResult, error)
func SyncDir(dir string) error
func ExistingFileMode(path string, fallback fs.FileMode) fs.FileMode
func RefuseLockedSettingsFile(path string) error

func ExtractHTMLCommentSection(content, name string) string
func InjectMarkdownSection(existing, sectionID, content string) string

func MergeJSONObjects(baseJSON []byte, overlayJSON []byte) ([]byte, error)
func MergeJSONCObjects(baseJSON []byte, overlayJSON []byte) ([]byte, error)
func MergeJSONObjectsForPath(path string, baseJSON []byte, overlayJSON []byte) ([]byte, error)
func MergeJSONDefaultsForPath(path string, baseJSON, defaultsJSON []byte) ([]byte, error)
func CommentsNotPreservedWarning(path string, cause error) string
func MarshalJSONPreservingPermissions(base []byte, value any) ([]byte, error)
func UnmarshalJSONObject(raw []byte) (map[string]any, error)
func DecodeStrictJSONObject(raw []byte) (map[string]any, error)
func RejectDuplicateJSONKeys(raw []byte) error
func JSONCTopLevelValueHasComments(raw []byte, key string) bool
func RemoveJSONCMembers(raw []byte, path []string, names []string, dropEmpty bool) ([]byte, []string, error)
```

No exported constants or variables. `WriteResult` and `StreamResult` are
comparable structs with exactly these fields (tests compare them with `==` and
build keyed literals). `fs.FileMode` and `os.FileMode` are the same type;
importers pass either.

### Unexported identifiers the package's own tests use (must exist, same shape)

| Identifier | Shape | How tests use it |
|---|---|---|
| `renameFn` | `var renameFn = os.Rename` (type `func(oldpath, newpath string) error`) | Replaced to make the publish step fail, or succeed without effect, or succeed and then have the destination altered. Every publish of a staged file must go through it. |
| `stagedFile` | interface: `io.Writer`, `Name() string`, `Chmod(fs.FileMode) error`, `Sync() error`, `Close() error` | Embedded in a test wrapper that fails one step. |
| `createStagedFile` | `var createStagedFile func(dir string) (stagedFile, error)` | Wrapped to inject the faulty staged file. All staging must go through it, and the write/chmod/sync/close of the staged file must go through the returned value. |
| `syncDirFn` | `var syncDirFn func(dir string) error` | Replaced to fail the parent-directory sync. Both `SyncDir` and the internal durability sequence must call it. |
| `maxAtomicFileSize` | untyped constant `16 << 20` (16 MiB) | Used to build a file one byte over the limit. |
| `jsonBOM` | `var jsonBOM []byte` holding `EF BB BF` | Checked to be unchanged after callers scribble over merge output. |
| `normalizeJSON` | `func normalizeJSON(raw []byte) []byte` | Returns `raw` without a leading BOM, without comments and without trailing commas (see 3.9). |

`atomic_parent_other.go` currently holds one unexported no-op hook (a leftover
of removed Windows junction handling). It has no behavior and no test names
it; it need not survive.

### Names already declared by test files (do not reuse in new non-test code)

Internal test package `filemerge`: `utf8BOM`, `exactNumberSettings`,
`assertExactNumbers`, `faultyStagedFile`, `faultStagedFile`, `digestOf`,
`errReader`, `assertNoStagedLeftovers`, `isSymlinkPrivilegeError`, plus every
`Test…` name listed in section 5. The contract tests live in the external
package `filemerge_test` and cannot collide with package code.

## 3. Behavior

### 3.1 The durability sequence (shared by all three writers)

Given a destination `path`, a byte source and a final mode, the sequence is,
in this order:

1. **Parent directory.** Let `dir` be the lexical parent of `path`.
   - If `dir` does not exist, it is created with all missing ancestors, mode
     `0700` (before umask). Failure → `create parent directories for "<path>": <cause>`.
   - If inspecting `dir` fails for another reason → `stat parent directory for "<path>": <cause>`.
   - If `dir` is a symlink, it is resolved and the checks below apply to the
     target (failures: `resolving symlink parent "<dir>" for "<path>": <cause>`,
     `stat symlink target "<resolved>" for "<path>": <cause>`). The staged file
     and the rename still use the unresolved `dir` spelling; writing through a
     symlinked parent directory is supported and tested.
   - If the (resolved) parent is not a directory →
     `parent path "<dir>" for "<path>" is not a directory`.
   - If the (resolved) parent has no owner-write bit, its mode is changed to
     `0755` (failure → `relax parent directory permissions for "<path>": <cause>`).
     The mode is **not** put back afterwards.
2. **Stage.** Create a new, uniquely named regular file in `dir` whose name
   matches the pattern `.lsh-*.tmp` (the `*` is a random string; created
   exclusively with mode `0600`, as `os.CreateTemp` does). Failure →
   `create temp file for "<path>": <cause>`.
3. **Copy** the whole source into the staged file while computing its SHA-256
   and byte count. A source read error or a write error →
   `write temp file for "<path>": <cause>` (cause wrapped; the source's error is
   reachable with `errors.Is`).
4. **Set the mode** of the staged file to exactly the final mode's permission
   bits (explicit chmod, so the umask does not apply). A final mode of `0` at
   this level means `0644`. Failure → `set permissions on temp file for "<path>": <cause>`.
5. **Sync** the staged file to stable storage → `sync temp file for "<path>": <cause>`.
6. **Close** it → `close temp file for "<path>": <cause>`.
7. **Publish** by renaming the staged file onto `path` through `renameFn` →
   `replace "<path>" atomically: <cause>`.
8. **Read back.** Inspect `path` without following symlinks and hash its
   bytes.
   - Cannot inspect/open/read, or `path` is now a symlink →
     `read back "<path>" after replacement: <cause>` (for the symlink case the
     cause is `destination "<path>" is a symlink`).
   - Size or digest differs from what was staged →
     `replace "<path>" atomically: the replacement did not land. The destination holds <n> bytes (<sha256 hex>); <m> bytes (<sha256 hex>) were written`.
9. **Sync the parent directory** through `syncDirFn(dir)` →
   `sync parent directory for "<path>": <cause>`.

Chmod-before-sync and rename-before-directory-sync are deliberate and must be
kept: a crash must never expose the file with the wrong mode, and publication
is separate from durability.

Outcome rules:

- "Landed" becomes true only after step 8 succeeds. A failure in steps 1–8
  reports **not landed**; a failure in step 9 reports **landed** together with
  the error and with the full result. Callers rely on this to decide rollback.
- Whenever the sequence fails before step 8 completes, the staged file is
  deleted (best effort; if the rename already consumed it, nothing is left to
  delete). After any return, no `.lsh-*.tmp` file created by this call remains
  in `dir`. If step 7 fails, the original destination is byte-for-byte
  unchanged.
- If step 7 "succeeds" but the destination does not hold the staged bytes
  (step 8 mismatch), the function fails, reports not landed, and does not try
  to repair the destination.
- The rename replaces the directory entry: an existing destination file is
  never opened for writing or truncated. Another hard link to the old file
  keeps the old bytes. A destination that is a directory fails at step 7
  (`replace "<path>" atomically: …`).
- No lock is taken. Two processes or goroutines writing the same path each
  stage their own file; the final file is always one writer's whole document.
  A writer whose published file was replaced by another writer before its own
  read-back sees a digest mismatch and returns the "did not land" error with
  not-landed, even though nothing is wrong on disk (tested: 16 concurrent
  writers; at least one succeeds, the rest succeed or report "did not land").

### 3.2 `WriteFileAtomic(path, content, perm)`

Replaces `path` with `content`, **preserving the mode of an existing regular
file**; `perm` applies only when the file is created.

1. `perm == 0` means `0644`.
2. Read the current file for comparison, without following symlinks:
   - `path` is a symlink (dangling or not) → error
     `read existing file "<path>": refusing to read symlink "<path>"`.
   - Larger than 16 MiB (by size or while reading) → error
     `read existing file "<path>": file "<path>" exceeds max atomic compare size 16777216 bytes`.
   - Any other failure except "does not exist" (unreadable file, `path` is a
     directory, a parent is a regular file, …) →
     `read existing file "<path>": <cause>` with the cause wrapped.
   - In all these cases the result is the zero `WriteResult` and nothing on
     disk changes (no parent created, no mode relaxed).
3. Existing bytes equal `content` → return zero result, `nil`. Nothing is
   touched: not the file, its mode, its timestamps, or the parent.
4. Otherwise run 3.1 with mode = the existing file's permission bits (if the
   existing file has no permission bits at all, `0600`), or `perm` when the
   file does not exist.
5. Result: `Changed` = landed; `Created` = landed and the file did not exist
   at step 2. The error from 3.1 is returned unchanged alongside.

| Start state | Call | Result | Disk after |
|---|---|---|---|
| no file, no parent dirs | `("a/b/f", "hello\n", 0640)` | `{Changed:true, Created:true}`, nil | `a`, `a/b` mode 0700; `f` mode 0640, bytes `hello\n` |
| file `old`, mode 0600 | `(f, "new", 0644)` | `{Changed:true}`, nil | bytes `new`, mode still 0600, new inode |
| file `old` | `(f, "old", 0644)` | `{}`, nil | same inode, untouched |
| no file | `(f, nil, 0)` | `{true,true}`, nil | empty file, mode 0644 |
| empty file | `(f, []byte{}, 0644)` | `{}`, nil | untouched |
| file mode 0000 (unreadable) | any content | `{}`, error `read existing file …` (is `fs.ErrPermission`) | untouched, still 0000 |
| parent sync fails after publish | changed content | `{Changed:true}` (and `Created:true` if new) **with** error `sync parent directory for …` | new bytes in place |

### 3.3 `WriteFileAtomicMode(path, content, perm)`

Same as 3.2 except the mode is forced:

- `perm == 0` means `0600` (a recorded zero mode is never widened).
- Existing bytes equal `content` → **mode-only repair**, in place (no staging,
  no rename, same inode): if the file's permission bits already equal `perm`,
  return zero result without touching the file; otherwise chmod and report
  `Changed` = whether the permission bits read back afterwards differ from the
  ones read before. Errors: `stat "<path>" before setting permissions: <cause>`,
  `set permissions on "<path>": <cause>` (zero result),
  `read back permissions on "<path>": <cause>` (with `Changed:true`).
- Different bytes → 3.1 with mode `perm`, whatever the existing mode.
- Symlink, oversize and unreadable destinations fail exactly as in 3.2.

### 3.4 `WriteStreamAtomic(path, src, perm)`

Runs 3.1 directly on everything readable from `src` with mode `perm`
(`0` → `0644`). There is no comparison with the current file: identical bytes
still produce a new file, and an existing mode is never preserved. Because the
destination is not inspected first, a **symlink at `path` is replaced by a
regular file** and its target is left untouched.

Returns `StreamResult{Bytes, Digest}` describing the bytes **read back from
`path`** (lowercase hex SHA-256), never the stream. On any failure in steps
1–8 the result is the zero value; when only the parent sync fails the full
result is returned with the error. An empty source yields
`{0, "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"}`.
The caller owns size policy and reader lifetime (`src` is not closed).

### 3.5 `SyncDir(dir)`

Flushes the directory's entries to stable storage via `syncDirFn`. The default
implementation opens `dir` (failure →
`open parent directory "<dir>": <cause>`, wrapped, e.g. `fs.ErrNotExist`),
syncs it and returns the sync error unwrapped. Never ignores an error.

### 3.6 `ExistingFileMode` and `RefuseLockedSettingsFile`

`ExistingFileMode(path, fallback)` inspects without following symlinks:

| `path` is | Returns |
|---|---|
| a regular file with permission bits `p != 0` | `p` (permission bits only) |
| a regular file with permission bits `0` | `0600` |
| missing, uninspectable, a symlink, a directory, any non-regular file | `fallback` unchanged (including any non-permission bits and `0`) |

`RefuseLockedSettingsFile(path)` inspects without following symlinks and
returns, first match:

| `path` is | Result |
|---|---|
| missing | `nil` |
| uninspectable | `inspect settings mode "<path>": <cause>` |
| a symlink | `refuse to rewrite settings "<path>": selected path is a symlink; select a regular settings file before retrying` |
| not a regular file | `refuse to rewrite settings "<path>": selected path is not a regular file; select a regular settings file before retrying` |
| regular, permission bits `0` | `refuse to rewrite locked settings "<path>" (mode 0000); restore read/write permissions explicitly before retrying` |
| any other regular file (including read-only `0400`) | `nil` |

Both are read-only.

### 3.7 `ExtractHTMLCommentSection(content, name)`

Markers are the exact strings `<!-- section:NAME -->` and
`<!-- /section:NAME -->`. Take the **first** occurrence of each. If either is
missing, or the first closing marker does not come after the first opening
marker, return `content` unchanged. Otherwise return the text between them
with leading spaces, tabs, CRs and LFs removed (trailing text is kept as is).

| content | name | result |
|---|---|---|
| `x<!-- section:full --> \t\r\n\n  body  \n<!-- /section:full -->y` | `full` | `body  \n` |
| `<!-- /section:full -->\n<!-- section:full -->\nb\n<!-- /section:full -->\n` | `full` | whole input (first closer precedes the opener) |
| two complete `full` pairs | `full` | body of the first pair |

### 3.8 `InjectMarkdownSection(existing, sectionID, content)`

Markers, byte-exact and case-sensitive, with exactly one space inside each
side of the comment:

```
open:  <!-- lsh:SECTION_ID -->
close: <!-- /lsh:SECTION_ID -->
```

Matching is plain substring search anywhere in the text: not anchored to line
starts, not aware of code fences, indentation or surrounding text. Because the
ID is followed by ` -->`, ID `sdd` never matches `<!-- lsh:sdd-extra -->`. The
ID is used verbatim (empty, spaces and slashes all work).

Steps:

1. **Repair lone markers.** Repeat until neither rule applies, always looking
   at the first opening and the first closing marker in the current text:
   - only closing markers exist, or the first closing marker precedes the
     first opening marker → delete that closing marker (the marker's bytes
     only; surrounding newlines stay);
   - an opening marker exists but no closing marker at all → delete that
     opening marker.
   The loop ends when no marker is left or the first opener precedes the
   first closer.
2. **Section present** (first opener before first closer). `before` = text up
   to the opener; `after` = text following the first closer. From `after`,
   delete every further complete block — each next opening marker through the
   first closing marker after it — keeping the text between them. A trailing
   opener without a closer, and any stray closer, stay in `after` untouched.
   - `content != ""` → result is
     `before + open + "\n" + content + ("\n" if content lacks a final "\n") + close + after`.
     Bytes of `before` and `after` are otherwise unchanged; the newline after
     the opening marker is always a bare LF even in a CRLF document.
   - `content == ""` (**removal**) → drop one leading `"\n"` from `after`;
     strip all trailing `"\n"` from `before`; then: if `after` is non-empty,
     result is `before + "\n" + after` (no separator when `before` is empty);
     else result is `before + "\n"`, or `""` when `before` is empty too.
     Only LF is treated as a newline here; a CR stays where it was.
3. **Section absent.**
   - `content == ""` → return the (repaired) text.
   - otherwise append: text, plus `"\n"` if the text is non-empty and lacks a
     final LF, plus one more `"\n"` if the text is non-empty (blank separator
     line), then `open + "\n" + content + ("\n" if needed) + close + "\n"`.

Examples (`O` = `<!-- lsh:sdd -->`, `C` = `<!-- /lsh:sdd -->`):

| existing | content | result |
|---|---|---|
| `` | `new body\n` | `O\nnew body\nC\n` |
| `# Title` | `new body` | `# Title\n\nO\nnew body\nC\n` |
| `before\n\nO\nold\nC\n\nafter\n` | `` | `before\n\nafter\n` |
| `before\nO\nold\nC` | `` | `before\n` |
| `before OoldC after\n` | `new body\n` | `before O\nnew body\nC after\n` |
| `a\nO\none\nC\nmid\nO\ntwo\nC\nz\n` | `new body\n` | `a\nO\nnew body\nC\nmid\n\nz\n` |
| `a\nO\nb\n` (lone opener) | `new body\n` | `a\n\nb\n\nO\nnew body\nC\n` |
| `C\nmid\nO\n` (reversed) | `new body\n` | `\nmid\n\n\nO\nnew body\nC\n` |
| `O\nouter\nO\ninner\nC\nrest\nC\n` (nested) | `new body\n` | `O\nnew body\nC\nrest\nC\n` |
| `top\r\nO\r\nold\r\nC\r\nbottom\r\n` | `l1\r\nl2\r\n` | `top\r\nO\nl1\r\nl2\r\nC\r\nbottom\r\n` |
| `O\nold\nC\n` | `x\nC\ny\n` | `O\nx\nC\ny\nC\n` |

Properties (tested over the whole corpus): a BOM or CRLF outside the block is
preserved byte for byte; other sections are never touched even when they
overlap the target block textually; for non-empty content a second call with
the same arguments returns its input unchanged. Removal is stable after one
call except for two shapes — a nested block and "complete block followed by a
lone opener" — where the first removal leaves one lone marker and the second
call strips it (pinned; see section 6).

### 3.9 Shared JSON reading rules

- **BOM.** Exactly the three bytes `EF BB BF` at offset 0. Lenient readers
  ignore it; merge writers re-emit exactly one when the base had one.
- **Comment stripping** (string-aware, escapes honored): `//` up to but not
  including the next LF is removed; `/* … */` is removed entirely (an
  unterminated block comment removes the rest of the input). Nothing replaces
  a removed comment.
- **Trailing-comma stripping** (after comments, string-aware): a `,` followed
  only by spaces/tabs/CR/LF and then `}` or `]` is removed.
- `normalizeJSON(raw)` = strip BOM, then comments, then trailing commas.
- **`DecodeStrictJSONObject(raw)`**: requires exactly one valid JSON document
  with the validation and error text of `encoding/json.Unmarshal`
  (`unexpected end of JSON input`, `invalid character 't' after top-level value`,
  …), then decodes it into a map with every number kept as `json.Number` (the
  number's original token text). A non-object document fails with
  `json: cannot unmarshal array into Go value of type map[string]interface {}`
  (same shape for string/number/bool). The document `null` yields a **nil map
  and no error**. A BOM, a comment or a trailing comma is an error here.
  Duplicate keys are accepted (last wins).
- **`UnmarshalJSONObject(raw)`** (lenient): strip BOM; if only whitespace
  remains return a fresh **non-nil empty** map; try the strict decode; if it
  fails, strict-decode the normalized text and return that result or error.
- **`RejectDuplicateJSONKeys(raw)`**: strip BOM; whitespace-only → `nil`.
  Otherwise walk the tokens of the first JSON value of the normalized text;
  the first object key seen twice within one object, at any depth, returns
  `duplicate JSON key "<key>"` (Go-quoted). Token-level syntax errors are
  returned as the decoder reports them (`EOF` for truncated input,
  `invalid character …`). It does **not** require an object root and does
  **not** look at anything after the first value (`{"a":1} trailing` → `nil`).

### 3.10 Object merge rules (used by every JSON merge)

`merge(base, overlay)` produces a new map; neither input map is modified.
Start with base's members, then for each overlay member `key: v`, where
"permission scope" means the key is literally `permission`, or the object
being merged is anywhere below a key named `permission`:

1. *Protect scalar restrictions.* In permission scope, when the current value
   is the string `"deny"`, the overlay member is ignored; when it is `"ask"`,
   the overlay member is ignored unless `v` is the string `"deny"`.
2. *Protect rule objects.* In permission scope, when the current value is an
   object and `v` is the string `"allow"` or `"ask"`, the overlay member is
   ignored.
3. *Replace sentinel.* If `v` is an object whose only key is `__replace__`,
   the result is that key's value, verbatim, replacing whatever was there
   (no deep merge, and sentinels nested inside the replacement are not
   unwrapped). Rules 1–2 are checked first and win.
4. Key absent from base: an object `v` is merged onto an empty object (so
   nested sentinels are unwrapped and never reach the output); anything else
   is taken as is.
5. Both values are objects → merge recursively.
6. Otherwise `v` replaces the base value (arrays are replaced whole, never
   concatenated; type changes are allowed).

Defaults (`MergeJSONDefaultsForPath`) use the same procedure with the roles
swapped and protection off: the result is `merge(defaults, userBase)` with
rules 1–2 disabled, so every user value wins and defaults only fill gaps
(recursively inside objects). Rule 3 still fires, on the *user's* document.

### 3.11 Encoding (`MarshalJSONPreservingPermissions(base, value)`)

- `value` not a `map[string]any` → compact `encoding/json` encoding of it
  (`nil` → `null`; a `map[string]string` is compact with sorted keys).
- `map[string]any` → an indented object: two spaces per level, `": "` after
  keys, LF line ends, **no trailing newline**, empty object/array as `{}` /
  `[]`, arrays one element per line. Strings and keys use Go's default JSON
  escaping (`<`, `>`, `&` become `<`, `>`, `&`). `json.Number`
  values are written with their original token text (`1.0`, `2.50`, `1e3`,
  20-digit integers survive).
- **Key order.** Everywhere outside permission scope: ascending byte order.
  Inside permission scope (the object stored under a key named `permission`
  at any depth, and every object below it), with "existing" meaning the key is
  also a member of the object at the same position in `base` (base read after
  normalization; unreadable base or no object there → nothing is existing):
  1. new keys, ascending;
  2. then existing keys in the order they appear in `base`;
  3. exception: when base's first key is `*` and its base value is exactly the
     string `"allow"`, `*` comes first, then new keys, then the remaining
     existing keys.
  Keys of `base` missing from `value` are dropped.

Example — base `{"permission":{"*":"allow","bash":{"rm *":"deny","*":"ask"},"edit":"deny","webfetch":"ask"},"zeta":1,"alpha":2}`,
value adds `permission.read`, `permission.bash["git *"]`:

```json
{
  "alpha": 2,
  "permission": {
    "*": "allow",
    "read": "allow",
    "bash": {
      "git *": "allow",
      "rm *": "deny",
      "*": "ask"
    },
    "edit": "deny",
    "webfetch": "ask"
  },
  "zeta": 1
}
```

### 3.12 `MergeJSONObjects(base, overlay)` — strict merge

1. Strip the BOM from `base`. Read it leniently (3.9). **If it cannot be read
   as an object, it is treated as empty** — no error; the user's content is
   dropped from the output (callers back the file up first).
2. Read `overlay` leniently; failure → `(nil, "unmarshal overlay json: <cause>")`.
   An empty or whitespace overlay is an empty object.
3. Merge (3.10), encode against the BOM-less base (3.11; failure →
   `marshal merged json: <cause>`), append one `"\n"`, and prefix the BOM when
   the base had one.

The output is always normalized: comments and trailing commas gone, keys
sorted (except permission scope), two-space indentation, LF, single final
newline. Examples:

| base | overlay | output |
|---|---|---|
| `` or `  \n` | `{"model":"y"}` | `{\n  "model": "y"\n}\n` |
| `EF BB BF` only | `{"model":"y"}` | `EF BB BF` + `{\n  "model": "y"\n}\n` |
| `not json` | `{"model":"y"}` | `{\n  "model": "y"\n}\n` |
| `{\n  "permission": "ask"\n}\n` | `{"permission":{…rules…}}` | unchanged content (rule 1) |
| `{"a<b":"<&>","model":"x"}` | `{"a<b":1}` | `{\n  "a<b": 1,\n  "model": "x"\n}\n` |
| anything | `[1]` | `nil`, `unmarshal overlay json: json: cannot unmarshal array into Go value of type map[string]interface {}` |

### 3.13 `MergeJSONCObjects(base, overlay)` — comment-preserving merge

Rewrites only the text of the top-level members named by the overlay; every
other byte of the document is kept. Let `body` be `base` without its BOM.

1. `body` empty or whitespace → behaves exactly like 3.12 (BOM kept).
2. Refusals. Each returns **the original `base` slice unchanged** (BOM
   included) together with the error:
   - `RejectDuplicateJSONKeys(body)` fails →
     `refuse to merge JSONC settings; resolve duplicate keys and retry: <cause>`
     (this prefix is also what a syntactically broken base gets, e.g.
     `…and retry: EOF`);
   - `body` is not readable as an object →
     `refuse to merge malformed jsonc: <cause>`;
   - for an overlay key: it exists in the decoded base but cannot be found
     textually as a top-level key in its canonical spelling (3.14) →
     `refuse to rewrite JSONC "<key>" with an escaped key spelling; use its unescaped spelling and retry`;
   - it appears textually more than once at top level →
     `refuse to merge jsonc with duplicate touched top-level key "<key>"`;
   - its current value contains a comment (3.14) →
     `refuse to rewrite JSONC "<key>" with nested comments; move comments outside this value before retrying`.
   An unreadable overlay returns `(nil, "unmarshal overlay json: <cause>")`;
   it is checked after the first two base refusals and before the per-key
   ones. Keys are checked in unspecified order, so with several offending
   keys either key's error may be reported.
3. Merge the decoded base with the overlay (3.10) and encode the whole result
   (3.11). For each overlay key, take that member's value text from the
   encoding and **upsert** it into the document text (3.14).
4. If the text does not end in LF, append one (existing extra trailing
   newlines are kept). Prefix the BOM when the base had one.

An overlay of `{}` or empty therefore returns the document unchanged apart
from the final-newline rule. A base whose root is `null` passes every check,
has no object to insert into, and comes back as `null\n` with no error.

### 3.14 JSONC text editing rules

**Scanning.** The document is scanned byte by byte, tracking strings (with
backslash escapes), `//` comments (to LF) and `/* */` comments, and a depth
counter that goes up on `{` or `[` and down on `}` or `]` outside strings and
comments. A *top-level key* is a string token that starts at depth 1.

**Canonical key spelling.** The key as Go's `encoding/json` encodes a string:
quoted, with `<`, `>`, `&`, U+2028, U+2029 and control characters escaped.
A document key written with any other spelling (`"model"`, or a literal
`"a<b"`) is not found.

**Locating a member.** The first top-level key whose text is the canonical
spelling and which is followed — after any whitespace and comments — by `:`.
The value starts at the first non-whitespace byte after the colon. Counting
members uses the same test and counts every match.

**Value extent.** The value ends at its syntactic end: after the closing
quote of a string, after the matching bracket of an object or array (comments
and strings inside are skipped correctly), or for other scalars at the first
whitespace, `,`, `}`, `]` or `/`. Comments and whitespace after the value are
outside it. Two exceptions make the extent run to the next top-level `,` or
closing bracket (trailing whitespace excluded): the value begins with a
comment (a comment between the colon and the value), or that boundary comes
first. `JSONCTopLevelValueHasComments(raw, key)` is true exactly when the key
occurs once and stripping comments from this extent changes it — i.e. a
comment inside an object/array value, or between the colon and the value. A
comment after the value, on the same line or later, does not count.

**Replacing a present member's value.** The extent is replaced by the new
value text, where every line after the first is indented by the leading
spaces/tabs of the document line on which the value starts, plus two spaces
per nesting level inside the value. Lines are joined with LF regardless of
the document's line endings; everything outside the extent (key spelling,
spacing around the colon, trailing comments, commas) is untouched.

| document | overlay | result |
|---|---|---|
| `{\n\t"model": "x",\n\t"mcp": {\n\t\t"a": {"command": "old", "keep": true}\n\t}\n}\n` | `{"mcp":{"a":{"command":"new"}}}` | `{\n\t"model": "x",\n\t"mcp": {\n\t  "a": {\n\t    "command": "new",\n\t    "keep": true\n\t  }\n\t}\n}\n` |
| `{"n":1.0,"big":12345678901234567890}` | `{"n":2.00}` | `{"n":2.00,"big":12345678901234567890}\n` |
| CRLF document, object value replaced | | CRLF kept outside the value, bare LF inside it |

**Inserting an absent member.** Find the `}` that closes the root object (no
such brace → document unchanged). Let *head* be the text before it with
trailing whitespace removed and *tail* the brace and everything after.

- A separating comma is needed unless *head*, with comments stripped and
  whitespace trimmed, is exactly `{` or already ends in `,`.
- When needed: if *head* ends inside a `//` comment, the comma is placed
  right after the last non-blank byte before that comment; otherwise it is
  appended to *head* (so it follows a trailing block comment).
- Result: *head* (+ comma) + `"\n  "` + canonical key + `": "` + value text
  indented for a two-space member + `"\n"` + *tail*.

New members are always indented with two spaces, whatever the document uses,
and whitespace that preceded the closing brace is replaced by one LF.

| document | new member | result |
|---|---|---|
| `{}` | `"model":"y"` | `{\n  "model": "y"\n}\n` |
| `{"model":"x"}` | `mcp` object | `{"model":"x",\n  "mcp": {\n    "a": {\n      "command": "new"\n    }\n  }\n}\n` |
| `{\n  "model": "x" // last\n}` | `mcp` | `{\n  "model": "x", // last\n  "mcp": {…}\n}\n` |
| `{\n  "model": "x" /* end */\n}\n` | `mcp` | `{\n  "model": "x" /* end */,\n  "mcp": {…}\n}\n` |
| `…"theme": "dark",\n}\n` (trailing comma) | `mcp` | `…"theme": "dark",\n  "mcp": {…}\n}\n` (no comma added after the new member) |

When the overlay inserts **two or more absent keys**, they are appended in an
unspecified order (today: map iteration order). The golden records every
observed outcome for such cases and accepts any of them; a rewrite should
pick one deterministically (section 6).

### 3.15 `MergeJSONObjectsForPath(path, base, overlay)`

`path` ends with the exact, case-sensitive suffix `.jsonc` → 3.13; anything
else (including `.JSONC`, `.jsonc.bak`, empty) → 3.12. The path is not opened.

### 3.16 `MergeJSONDefaultsForPath(path, base, defaults)`

Fills in values the user has not set. Let `body` be `base` without BOM.

1. `body` unreadable as an object → `(nil, "refuse defaults over unreadable settings: <cause>")`.
   `defaults` unreadable → `(nil, <cause>)` with no prefix.
2. Result object = defaults filled under the user's values (3.10, last
   paragraph), encoded against `body` (3.11).
3. `path` does not end in `.jsonc`, or `body` is empty/whitespace → encoded
   text + `"\n"` (normalized output, as in 3.12).
4. Otherwise, text edit: for each defaults key (unspecified order), if it
   occurs textually more than once at top level →
   `(nil, "duplicate defaults key \"<key>\"")`; else upsert that member's
   merged value (3.14). **Every** defaults key is upserted, including keys the
   user already has: such a value is re-rendered in normalized form, and
   there is no nested-comment refusal here, so a comment inside that value is
   lost. Finally all trailing LFs are trimmed and exactly one is appended.
5. BOM re-prefixed when the base had one.

| path | base | defaults | output |
|---|---|---|---|
| `settings.jsonc` | `{\n  "model": "x",\n  "theme": "dark"\n}\n` | `{"model":"default"}` | identical to base |
| `settings.jsonc` | `{\n  "model": "x"\n}\n\n\n` | `{"mcp":{…}}` | `mcp` inserted, single final LF |
| `settings.json` | `not json` | any | `nil`, `refuse defaults over unreadable settings: invalid character 'o' in literal null (expecting 'u')` |
| `settings.jsonc` | `{"model":"a","model":"b"}` | `{"model":"default"}` | `nil`, `duplicate defaults key "model"` |

### 3.17 `RemoveJSONCMembers(raw, path, names, dropEmpty)`

Deletes the members `names` of the object reached by following `path` from
the root, editing only those members' own text. Returns
`(document, kept, err)`.

1. `path` or `names` empty → `(raw, nil, nil)`.
2. `RejectDuplicateJSONKeys(raw)` fails →
   `(raw, nil, "refuse settings with duplicate or malformed keys: <cause>")`.
   Not readable as an object → `(raw, nil, "refuse malformed settings: <cause>")`.
3. Follow `path` through the decoded document. If any step is missing or not
   an object → `(raw, nil, nil)`.
4. Locate each step textually (3.14 rules applied inside the parent object's
   text; the root "object text" is the whole document, BOM included). If a
   step cannot be located or occurs more than once →
   `(raw, copy of names, nil)` — nothing is removed and every requested name
   is reported as kept.
5. For each name in the given order: skip it silently if the decoded target
   object does not have it; otherwise try the single-member removal below; on
   refusal add the name to `kept`.
6. Nothing removed → `(raw, kept, nil)`.
7. If `dropEmpty` and the number of members removed equals the number of
   members the target object had, try to remove the target's own member (the
   last `path` key) from its parent the same way; if that is refused the
   empty object stays.
8. Return the edited text. A BOM is preserved because only member text is
   edited. `kept` holds refused names in request order (a name listed twice
   is removed once and then reported as kept).

**Single-member removal** inside one object's text. Refused (text unchanged)
unless all hold: the key occurs exactly once; the member text from the key's
opening quote to the value's syntactic end contains no comment; the last
significant byte before the key is `{` or `,` with no comment between it and
the key. Then look past the value, skipping whitespace:

| What follows the value | Action |
|---|---|
| a comment before any line break | refused (the comment is attached to the member) |
| `,` directly | refused if a comment follows the comma on the same line; otherwise delete from the key — or from the start of its line when only spaces/tabs precede it — through the comma, any spaces/tabs/CR after it and one LF |
| comments on later lines, then `,` | delete from the preceding `,` through the value end (refused if the preceding separator is `{`); the comments and the following comma stay |
| comments on later lines, then `}`, and the preceding separator is `,` | keep that comma; delete the member (with its whole line, including the line break, when it sits alone on a line) |
| `}` | delete from the preceding `,` (inclusive) — or from just after `{` for an only member — through the value end; whitespace before `}` stays |
| anything else | refused |

| raw | names, dropEmpty | document | kept |
|---|---|---|---|
| `{\n  "hooks": {\n    "a": 1,\n    "b": 2,\n    "c": 3\n  },\n  "x": 1\n}\n` | `b`, false | `{\n  "hooks": {\n    "a": 1,\n    "c": 3\n  },\n  "x": 1\n}\n` | none |
| same | `c`, false | `…"a": 1,\n    "b": 2\n  },…` | none |
| same | `c,b,a`, true | `{\n  "x": 1\n}\n` | none |
| `{"hooks":{"a":1}}` | `a`, true | `{}` | none |
| `…"b": 2, // note\n    "c": 3\n…` | `a,b,c`, false | only `a` removed | `b`, `c` |
| `…"c": 3\n    // closing note\n  }…` | `c`, false | `…"b": 2,\n    // closing note\n  }…` | none |
| `{"hooks":{"a":1}}` | `a`, false | unchanged | `a` |
| `{\n  // about hooks\n  "hooks": {\n    "a": 1\n  },\n  "x": 1\n}\n` | `a`, true | `…"hooks": {\n  },…` (attached comment blocks the drop) | none |

### 3.18 `CommentsNotPreservedWarning(path, cause)`

Returns exactly
`comments in <path> could not be preserved (<cause>); the file was normalized to strict JSON`
with `path` unquoted and `cause` formatted with `%v` (`<nil>` for nil).

### 3.19 Purity and aliasing

No merge mutates its inputs (tested). Successful merge outputs are freshly
allocated: overwriting the returned slice must not change `base`, even when
`base` has spare capacity, nor the package's BOM bytes. The two documented
cases that return the caller's own slice are `MergeJSONCObjects` refusals and
`RemoveJSONCMembers` when nothing changes.

## 4. Data formats

- **Staged file name:** `.lsh-<random>.tmp`, in the destination's directory,
  mode `0600` until the final chmod. Never left behind.
- **Markdown managed block:**

  ```
  <!-- lsh:engram -->
  …managed content, always ending in LF…
  <!-- /lsh:engram -->
  ```

- **Asset section pair** (read only): `<!-- section:slim -->…<!-- /section:slim -->`.
- **Replace sentinel** in an overlay:
  `{"mcp":{"engram":{"__replace__":{"command":["engram","mcp"],"type":"local"}}}}`
  → `mcp.engram` becomes exactly `{"command":["engram","mcp"],"type":"local"}`.
- **Normalized JSON output:** UTF-8, optional BOM carried over from the base,
  two-space indentation, LF, one final LF (see 3.11 for ordering/escaping).
- **Golden corpus:** `testdata/merge_matrix.golden`. One block per case:

  ```
  ### <format>/<document>/<variant>
  <input lines, each "name: <Go-quoted value>">
  --- outcome
  out: "<Go-quoted exact bytes>" | <nil>
  err: "<error text>" | <nil>
  ```

  A case may list several `--- outcome` blocks; any one is accepted (27
  `jsonc-merge` cases that insert two absent keys). 1540 cases:
  `markdown-inject` 170 (+5 ID variants), `markdown-extract` 33, `json-merge`
  294, `jsonc-merge` 294, `json-defaults` 330 (165 per extension),
  `jsonc-remove` 203 (+8 path variants), `json-decode` 33, `json-marshal` 33
  (+5 value kinds), `jsonc-value-has-comments` 132. Regenerate with
  `go test ./internal/components/filemerge -run TestMergeMatrixGolden -update-filemerge-golden`
  — but for a rewrite the golden is the oracle and must **not** be regenerated.

## 5. Test inventory and file placement

Existing internal tests (`package filemerge`; they use the seams in section 2
and must keep compiling unmodified):

- `writer_test.go`: `TestRefuseLockedSettingsFileRejectsNonRegular`,
  `TestWriteFileAtomicReadOnlyDirRelaxesOwnerWritePermission`,
  `…CreatesAndIsIdempotent`, `…PreservesExistingModeByDefault`,
  `…NewFileUsesRequestedPerm`, `…IdenticalContentNeverTouchesMode`,
  `TestWriteFileAtomicModeForcesRequestedPermOnExistingFile`,
  `…ModeEnforcesPermOnIdenticalContent`, `…ModeIdenticalContentAndModeIsNoOp`,
  `TestWriteFileAtomicRejectsExistingSymlink`, `…RejectsOversizedExistingFile`,
  `…FollowsSymlinkParentDirectory`, `…PropagatesSyncDirErrorOnUnix`,
  `…PreservesOriginalOnRenameFailure`, `TestWriteFileAtomicModeZeroNeverWidens`.
- `writer_landed_test.go`: five tests on publish-then-fail and
  rename-without-effect reporting.
- `stream_test.go`: digest-of-disk, requested mode, staged-file faults
  (chmod/sync/close), did-not-land, parent-sync result, source errors.
- `existing_mode_test.go`: three `TestExistingFileMode…` tests.
- `section_test.go`: 15 tests for inject/extract including orphan repair.
- `json_merge_test.go` (22 tests), `json_merge_bom_test.go` (7),
  `jsonc_members_test.go` (7).

Added contract tests (external package `filemerge_test`, public API only):

- `writer_contract_test.go`: parent creation at 0700; default modes for the
  three writers; empty content; directory-entry replacement (hard link keeps
  old bytes); stream writer always replaces; empty stream; symlink
  destinations (byte writers refuse, stream writer replaces the link);
  destination or parent of the wrong kind; unreadable existing file;
  concurrent writers; `RefuseLockedSettingsFile` exact messages;
  `ExistingFileMode` on non-regular paths; `SyncDir`;
  `CommentsNotPreservedWarning`; mode-only repair keeps the inode.
- `merge_matrix_contract_test.go`: `TestMergeMatrixGolden` (differential
  test over `testdata/merge_matrix.golden`, flag `-update-filemerge-golden`),
  `TestMergeMatrixInputsAreNotMutated`,
  `TestMergeJSONObjectsForPathSelectsByExtension`,
  `TestInjectMarkdownSectionConvergence`.

File-placement constraints:

- `.deadcode-baseline.txt` lists, by file and name:
  `internal/components/filemerge/json_merge.go` → `MergeJSONDefaultsForPath`,
  `mergeJSONDefaultsForPath`, `mergeJSONDefaultsForPathBody`; and
  `internal/components/filemerge/writer.go` → `RefuseLockedSettingsFile`.
  These exported functions are reachable only from tests. Keep
  `MergeJSONDefaultsForPath` in `json_merge.go` and `RefuseLockedSettingsFile`
  in `writer.go`; do not introduce *other* unreachable functions. Dropping the
  two unexported helper names is fine (the ratchet only fails on new entries),
  after which `scripts/deadcode-ratchet.sh --update` tidies the baseline.
- `docs/research/prompt-inventory.md` cites `filemerge/section.go:10` for the
  section markers (documentation only; no test reads it).
- `internal/components/engram/download_durability_test.go` names
  `filemerge.TestWriteStreamAtomicFailsWhenReplacementDoesNotLand` in a
  comment only.
- `internal/gofmtcheck` enforces gofmt on every tracked file.

### Untestable today

- A crash between rename and directory sync, and real fsync durability: no
  seam observes what reached stable storage (only the *order* of calls is
  observable through `renameFn`/`syncDirFn`, which internal tests use).
- Staged file created with mode 0600 before the final chmod: not observable
  from outside without racing the writer.
- `relax parent directory permissions` failure, `resolving symlink parent` /
  `stat symlink target` failures, and the three mode-repair errors in 3.3:
  they need a directory or file to change between two inspections.
- `refuse to merge jsonc with duplicate touched top-level key`: the earlier
  any-depth duplicate check fires first for every input found; the branch
  appears unreachable through the public API.
- `marshal merged json` and encoder errors in 3.11: values decoded from JSON
  always re-encode.

## 6. Improvement notes

Correctness hazards (current behavior, pinned by tests unless noted):

1. **Concurrent writers get false failures.** The read-back in 3.1 cannot
   tell "my rename had no effect" from "someone published after me". Goal:
   keep the guarantee that success means "my bytes were observed at the
   path", but callers that share a path need a lock (see `filecoord`) or the
   error should say the destination was concurrently replaced.
2. **Unspecified order in JSONC merges.** Insertion order of several new keys
   and the choice of which refusal is reported depend on map iteration. Goal:
   deterministic order (sorted keys) — the golden already accepts it.
3. **Strict merge silently discards an unreadable base** (3.12 step 1), and
   `MergeJSONCObjects` falls back to that path only for an empty base. Goal:
   keep the behavior (callers depend on it) but make the caller-visible signal
   explicit in a future API.
4. **Defaults on `.jsonc` rewrite values the user already has** and drop
   comments inside them (3.16 step 4). Goal: upsert only keys whose merged
   value differs from the existing one, or apply the nested-comment refusal.
5. **Canonical key spelling uses HTML escaping**, so a document key containing
   `<`, `>` or `&` written literally is reported as "escaped key spelling" and
   can never be merged by the JSONC path. Goal: compare decoded keys, not
   encoded spellings.
6. **Removal is not idempotent** for a nested block and for "block followed
   by a lone opener" (3.8): one lone marker survives the first call. Goal:
   repair lone markers again after collapsing duplicates.
7. **Content containing the closing marker** produces a document whose block
   ends early on the next read. Goal: document as caller error or reject.
8. **`MergeJSONCObjects` on a `null` root** returns `null\n` with no error
   and no merge. Goal: refuse as malformed.
9. **Mixed indentation/line endings** after a JSONC rewrite (tabs + two
   spaces, LF inside CRLF documents). Goal: derive indent unit and newline
   from the document.
10. **`kept` reports a name that was removed** when the same name is listed
    twice (3.17). Goal: de-duplicate names.
11. **Parent directory mode relaxed to 0755 and never restored** (3.1 step 1),
    which also widens a 0500 directory for group/other. Goal: add only the
    owner-write bit, or restore afterwards.
12. **Duplicate keys inside a permission object** in the base would be emitted
    twice by the order-preserving encoder (callers reject duplicates first on
    the JSONC path only).

Efficiency and simplification goals:

- The existing file is read fully for comparison and the destination is read
  again after the rename; for the byte writers the second read could compare
  against the in-memory content instead of hashing twice.
- The JSONC path parses the base several times (duplicate walk, lenient
  decode, normalization for ordering, re-decode of the encoded result) and
  rescans the whole text once per overlay key and again per helper (count,
  range, comment check). One tokenizing pass that records top-level member
  spans would serve all of them.
- Five near-identical byte scanners (count keys, find value, find root end,
  find trailing line comment, find separator) should become one scanner.
- The encoder indents every nested object and then re-indents the result at
  each enclosing level (quadratic in depth); encode once with a depth
  parameter.
- The canonical key spelling is recomputed on every candidate quote while
  scanning; compute once per key.

## Spec gaps found during implementation

1. **3.17, removal table, row "comments on later lines, then `}`".** The row
   requires the preceding separator to be `,`. The golden
   (`jsonc-remove/comment-before-close/all`) also removes an *only* member
   (preceding separator `{`) in that position: the member is deleted with its
   whole line and the comment stays inside the now empty object
   (`{\n    "c": 3\n    // closing note\n  }` → `{\n    // closing note\n  }`).
   The rewrite applies the row for both separators.
2. **3.14, comma placement when *head* ends inside a `//` comment.** "Right
   after the last non-blank byte before that comment" is ambiguous when
   several comment lines precede the closing brace (the last non-blank byte
   before the final comment is then inside another comment). The golden only
   covers a single trailing comment. The rewrite places the comma after the
   last significant (non-comment) byte, i.e. after the last member, which is
   the same position in the pinned case.
3. **3.11, nested values that are not `map[string]any`, `[]any` or
   `json.Number`.** The spec only describes these three plus strings. The
   rewrite encodes any other nested Go value (typed maps and slices, floats,
   bools, nil) with `encoding/json` indented to the current position; no test
   or importer passes such a value.
4. **3.11, "unreadable base".** Not stated whether a base with trailing
   content after the first value counts as unreadable for key ordering. The
   rewrite requires the normalized base to be one valid JSON document;
   otherwise nothing is "existing". No corpus case tells the two apart.
5. **3.13/3.16, order.** With sorted keys the per-key refusal reported by
   `MergeJSONCObjects` and the `duplicate defaults key` error are now the
   ones for the smallest offending key, and several absent keys are inserted
   in ascending order (pinned by `jsonc_unpinned_contract_test.go`).

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/components/engram/download_durability_test.go` | deleted; covered by `internal/components/engram/engram_contract_test.go` |
| `internal/components/filemerge/existing_mode_test.go` | deleted; covered by `internal/components/filemerge/jsonc_unpinned_contract_test.go`, `internal/components/filemerge/merge_matrix_contract_test.go`, `internal/components/filemerge/writer_contract_test.go` |
| `internal/components/filemerge/json_merge_bom_test.go` | deleted; covered by `internal/components/filemerge/jsonc_unpinned_contract_test.go`, `internal/components/filemerge/merge_matrix_contract_test.go`, `internal/components/filemerge/writer_contract_test.go` |
| `internal/components/filemerge/json_merge_test.go` | deleted; covered by `internal/components/filemerge/jsonc_unpinned_contract_test.go`, `internal/components/filemerge/merge_matrix_contract_test.go`, `internal/components/filemerge/writer_contract_test.go` |
| `internal/components/filemerge/jsonc_members_test.go` | deleted; covered by `internal/components/filemerge/jsonc_unpinned_contract_test.go`, `internal/components/filemerge/merge_matrix_contract_test.go`, `internal/components/filemerge/writer_contract_test.go` |
| `internal/components/filemerge/section_test.go` | deleted; covered by `internal/components/filemerge/jsonc_unpinned_contract_test.go`, `internal/components/filemerge/merge_matrix_contract_test.go`, `internal/components/filemerge/writer_contract_test.go` |
| `internal/components/filemerge/stream_test.go` | deleted; covered by `internal/components/filemerge/jsonc_unpinned_contract_test.go`, `internal/components/filemerge/merge_matrix_contract_test.go`, `internal/components/filemerge/writer_contract_test.go` |
| `internal/components/filemerge/writer_landed_test.go` | deleted; covered by `internal/components/filemerge/jsonc_unpinned_contract_test.go`, `internal/components/filemerge/merge_matrix_contract_test.go`, `internal/components/filemerge/writer_contract_test.go` |
| `internal/components/filemerge/writer_test.go` | deleted; covered by `internal/components/filemerge/jsonc_unpinned_contract_test.go`, `internal/components/filemerge/merge_matrix_contract_test.go`, `internal/components/filemerge/writer_contract_test.go` |

It also names 7 test functions that no longer exist, removed with the deleted files or renamed by the rewrite: `TestExistingFileMode`, `TestRefuseLockedSettingsFileRejectsNonRegular`, `TestWriteFileAtomicModeForcesRequestedPermOnExistingFile`, `TestWriteFileAtomicModeZeroNeverWidens`, `TestWriteFileAtomicReadOnlyDirRelaxesOwnerWritePermission`, `TestWriteFileAtomicRejectsExistingSymlink`, `TestWriteStreamAtomicFailsWhenReplacementDoesNotLand`.
