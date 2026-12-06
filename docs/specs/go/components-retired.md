# Package `internal/components/retired` — behavior specification

Import path: `github.com/gentleman-programming/gentle-ai/v5/internal/components/retired`

Source files today: `gga.go`, `context7.go`, `lsh_prefix.go`. Package name
`retired`.

## 1. Purpose

Cleans up what components and names lsh no longer ships left on a user's
machine. Three independent jobs:

1. **GGA** — delete the three files the retired GGA component managed, and
   its directories when they end up empty.
2. **Context7** — delete the `context7` MCP server entry from
   `~/.claude.json`, but only when it is byte-for-byte one of the two entries
   lsh ever wrote.
3. **Legacy prefix migration** — move an installation made under the
   `gentle-ai` names (state folder `~/.gentle-ai`, `<!-- gentle-ai:… -->`
   markers, `gentle-ai …` hook commands, a `.gentle-ai-…` ownership ledger) to
   the `lsh` names.

The package keeps no state, takes no lock and makes no backup; callers
snapshot `GGAPaths` / `Context7ConfigPath` first. `homeDir` is always the
argument; `$HOME` is never read. The only environment variable consulted is
`LSH_HOME` (section 3.4).

Dependencies:

| Package | Used for |
|---|---|
| `internal/components/filemerge` | `UnmarshalJSONObject`, `MarshalJSONPreservingPermissions`, `WriteFileAtomicMode` (Context7); `WriteFileAtomic` (migration) — `docs/specs/go/filemerge.md` 3.2, 3.3, 3.9, 3.11 |
| `internal/state` | `HomeEnv` (`"LSH_HOME"`) and `Dir(homeDir)` (`<homeDir>/.lsh`, or the cleaned `LSH_HOME` when that is an absolute path) |

### Importers and the identifiers they use

| Importer | Identifiers |
|---|---|
| `internal/app/app.go` | `MigrateLegacyPrefix` (at startup; reads the returned slice and error) |
| `internal/cli/retired_cleanup.go` | `RemoveGGA`, `RemoveContext7` |
| `internal/cli/run.go`, `internal/cli/sync.go` | `GGAPaths`, `Context7ConfigPath` (appended to the backup target list) |

## 2. Exported API

```go
const LegacyStateDirName = ".gentle-ai"

func GGAPaths(homeDir string) []string
func RemoveGGA(homeDir string) ([]string, error)

func Context7ConfigPath(homeDir string) string
func RemoveContext7(homeDir string) ([]string, error)

func MigrateLegacyPrefix(homeDir string) ([]string, error)
```

No exported types, variables or error values.

### Unexported identifiers the package's own tests use

None; the existing tests (`package retired`) call only the exported API.

### Names already declared by test files (do not reuse in non-test code)

Internal test package `retired`: `writeFile`, and every `Test…` name in
`gga_test.go` and `lsh_prefix_test.go`. The contract tests are in the external
package `retired_test`; their helpers start with `contract`.

## 3. Behavior

### 3.1 `GGAPaths`

Pure. Returns a fresh three-element slice, in this order:

```
<homeDir>/.config/gga/config
<homeDir>/.config/gga/AGENTS.md
<homeDir>/.local/share/gga/lib/pr_mode.sh
```

built with `filepath.Join` (so `GGAPaths("")` yields relative paths).

### 3.2 `RemoveGGA`

Returns the files it removed, in `GGAPaths` order (`nil` when none).

**Files**, in `GGAPaths` order:

- If the file's **parent directory is a symbolic link**, skip the file (it
  belongs to whatever the link points at, e.g. a dotfiles checkout).
- Otherwise remove it with a single non-recursive remove. Removed → appended
  to the result. Missing → skipped silently. Any other failure → stop and
  return the files removed so far with
  `remove retired gga file "<path>": <cause>` (cause wrapped). Later files and
  the directory step are not attempted.

**Directories**, afterwards, in this order:

```
<homeDir>/.local/share/gga/lib
<homeDir>/.local/share/gga
<homeDir>/.config/gga
```

- A directory that is itself a symbolic link is skipped (never unlinked).
- Otherwise a single non-recursive remove: an empty directory disappears; a
  missing one and a non-empty one are both fine and left alone. Any other
  failure → stop and return the removed files with
  `remove empty gga directory "<path>": <cause>`.

Never touched: `~/.config`, `~/.local/share`, any other file inside the gga
directories (the upstream `gga` script, user files), and anything behind a
symlinked directory. Removed directories are not reported. Idempotent.

### 3.3 `Context7ConfigPath` and `RemoveContext7`

`Context7ConfigPath(homeDir)` = `filepath.Join(homeDir, ".claude.json")`.

`RemoveContext7(homeDir)`:

1. Read the file (following a symlink). Missing → `nil, nil`. Other read
   failure → `nil`, `read "<path>": <cause>`.
2. Parse with `filemerge.UnmarshalJSONObject` (comments, trailing commas and
   a BOM tolerated; blank is the empty object). Unparseable, or the root is
   not an object → `nil, nil`; the file is not touched.
3. Take `mcpServers.context7`. If `mcpServers` is not an object, the key is
   absent, or the entry is not **managed** → `nil, nil`, file untouched (same
   inode, same mode).

   An entry is managed when its canonical JSON encoding (compact, keys
   sorted) equals exactly one of:

   ```
   {"args":["-y","@upstash/context7-mcp"],"command":"npx"}
   {"args":["-y","--package=@upstash/context7-mcp@2.2.5","--","context7-mcp"],"command":"npx"}
   ```

   So key order and whitespace in the file do not matter, but any extra
   member (`"env": {}`), another pin, another command, a different argument
   order, or a different key case (`Context7`) makes it the user's.
4. Delete the `context7` key (an emptied `mcpServers` stays as `{}`), encode
   the document with `filemerge.MarshalJSONPreservingPermissions(original, root)`
   (two-space indentation, sorted keys, numbers kept as written), append one
   `"\n"`, and write it with `filemerge.WriteFileAtomicMode(path, bytes, 0600)`.
   The file ends with mode **`0600` whatever it was**. An encoding failure is
   `marshal "<path>" after context7 cleanup: <cause>`; a write failure is
   returned unwrapped (for a symlinked path:
   `read existing file "<path>": refusing to read symlink "<path>"`, with the
   target unchanged).
5. Return `[]string{path}`.

Example: `{"zeta":12345678901234567890,"mcpServers":{"other":{"command":"x"},"context7":{"command":"npx","args":["-y","@upstash/context7-mcp"]}},"alpha":1.50}`
becomes

```json
{
  "alpha": 1.50,
  "mcpServers": {
    "other": {
      "command": "x"
    }
  },
  "zeta": 12345678901234567890
}
```

A second call returns `nil, nil`.

### 3.4 `MigrateLegacyPrefix`

Returns the paths it changed, in the order of the steps, and stops at the
first error returning what it had changed so far.

**Guards** — each returns `nil, nil` and touches nothing:

1. The environment variable `LSH_HOME` is non-empty (any value, absolute or
   not).
2. `<homeDir>/.gentle-ai` does not exist, or — without following a link — is
   not a directory (a regular file, or a symlink even to a directory).
3. The lsh state folder `state.Dir(homeDir)` (`<homeDir>/.lsh`) exists in any
   form (directory, file, link).

**Steps**, with `C = <homeDir>/.claude`, `L = <homeDir>/.gentle-ai`,
`S = <homeDir>/.lsh`:

1. **Rewrite two config files.** For `C/CLAUDE.md` and `C/settings.json`
   (processed in unspecified relative order — today map iteration): skip when
   missing; a read failure is `read "<path>": <cause>`. Apply the plain
   substring replacements below; if the text changed, write it with
   `filemerge.WriteFileAtomic(path, text, 0644)` (existing mode kept; failure
   → `rewrite "<path>": <cause>`) and append the path.

   | File | Replace every | With |
   |---|---|---|
   | `CLAUDE.md` | `<!-- gentle-ai:` | `<!-- lsh:` |
   | `CLAUDE.md` | `<!-- /gentle-ai:` | `<!-- /lsh:` |
   | `settings.json` | `"gentle-ai review stop-hook ` | `"lsh review stop-hook ` |
   | `settings.json` | `"gentle-ai skill-registry refresh ` | `"lsh skill-registry refresh ` |

   The settings patterns start with the opening quote and end with a space,
   so `"gentle-ai other thing"` and `"x gentle-ai review stop-hook y"` are
   untouched; other occurrences of `gentle-ai` in `CLAUDE.md` stay too.
2. **Ownership ledger.** Old file `C/agents/.gentle-ai-native-agent-ownership.json`,
   new file `C/agents/.lsh-native-agent-ownership.json`. Old file missing →
   skip. Otherwise: read it (failure → `read agent ownership ledger: <cause>`),
   decode as `{"version": int, "files": {name: string}}` (failure →
   `parse agent ownership ledger "<old path>": <cause>`), drop every `files`
   key starting with `jd-`, encode as indented JSON with members in the order
   `version`, `files` plus one `"\n"`, write the new file with
   `WriteFileAtomic(…, 0644)` (failure → `write agent ownership ledger: <cause>`),
   remove the old file (failure → `remove legacy agent ownership ledger: <cause>`),
   and append the **new** path. Members other than `version` and `files` are
   dropped; a missing `files` is written as `"files": null`.
3. **Backup manifests.** For each `L/backups/*/manifest.json` (one level,
   sorted by path): read it (failure → `read backup manifest "<path>": <cause>`),
   replace every `"` + `L` + `/` with `"` + `S` + `/`, and when that changed
   the text write it in place (failure → `rewrite backup manifest "<path>": <cause>`)
   and append the path **as it will be after the move** (`S/backups/<id>/manifest.json`).
   Only strings that start with the legacy folder followed by a separator
   change: `"<L>"` alone and `"/elsewhere<L>/x"` do not.
4. **Renamed assets.** For each of these paths under `C`, in this order, when
   it exists (without following links): remove it recursively (failure →
   `remove renamed asset "<path>": <cause>`) and append it.

   ```
   agents/jd-fix-agent.md
   agents/jd-judge-a.md
   agents/jd-judge-b.md
   skills/judgment-day
   skills/rdd-defect-workflow
   skills/_shared/odd-orchestrator-sections.md
   ```
5. **Move the state folder**: rename `L` to `S` (failure →
   `move "<L>" to "<S>": <cause>`) and append `S`.

Because the move is last, a run that failed earlier leaves `L` in place and
`S` absent, so the next start retries; steps already done find nothing left to
change. After a successful run guard 3 makes every later call a no-op.

With only an empty `~/.gentle-ai`, the result is `[S]` and `~/.claude` is not
created.

Example ledger: `{"version":3,"files":{"jd-fix-agent.md":"1","keep.md":"2","jd-other.md":"3"},"extra":true}`
becomes

```json
{
  "version": 3,
  "files": {
    "keep.md": "2"
  }
}
```

### 3.5 Error summary

| Condition | Error text |
|---|---|
| GGA file cannot be removed | `remove retired gga file "<path>": <cause>` |
| GGA directory cannot be removed (not "missing", not "not empty") | `remove empty gga directory "<path>": <cause>` |
| `.claude.json` unreadable | `read "<path>": <cause>` |
| `.claude.json` cannot be re-encoded | `marshal "<path>" after context7 cleanup: <cause>` |
| `.claude.json` is a symlink (and holds a managed entry) | `read existing file "<path>": refusing to read symlink "<path>"` |
| Migration: config file unreadable / unwritable | `read "<path>": <cause>` / `rewrite "<path>": <cause>` |
| Migration: ledger | `read agent ownership ledger: <cause>`, `parse agent ownership ledger "<path>": <cause>`, `write agent ownership ledger: <cause>`, `remove legacy agent ownership ledger: <cause>` |
| Migration: manifest | `read backup manifest "<path>": <cause>`, `rewrite backup manifest "<path>": <cause>` |
| Migration: asset / move | `remove renamed asset "<path>": <cause>`, `move "<legacy>" to "<current>": <cause>` |

All causes are wrapped (`%w`).

## 4. Tests and file placement

Existing internal tests: `gga_test.go`, `lsh_prefix_test.go`.

Added: `retired_contract_test.go` (external package `retired_test`, 23
tests) covering 3.1–3.5.

`.deadcode-baseline.txt` has no entry for this package.

### Not pinned by a test

- The relative order of `CLAUDE.md` and `settings.json` in the migration
  result (unspecified; the test accepts both).
- Write, rename and remove failures in the migration (`rewrite …`,
  `write agent ownership ledger`, `remove legacy …`, `remove renamed asset`,
  `move …`): they need permission fixtures that would also break the earlier
  steps. The message formats are listed in 3.5.
- `marshal "<path>" after context7 cleanup`: unreachable with a decoded map.
- The directory-removal failure test is skipped when the tests run as root.

## 5. Defects and oddities (pinned as-is)

1. **`RemoveContext7` forces mode `0600`** on a file it rewrites, even one
   that was `0644`.
2. **`RemoveContext7` normalizes the file**: comments and trailing commas in
   `~/.claude.json` are lost when the entry is removed (the file is otherwise
   left alone).
3. **`RemoveContext7` leaves `"mcpServers": {}`** behind.
4. **An empty directory at a managed GGA file path is removed and reported as
   a removed file**, because the removal does not check the type.
5. **Symlink check looks only at the immediate parent** of each GGA file; a
   link higher up (`~/.config` itself) is followed.
6. **Migration order of the two config files is not deterministic.**
7. **The ledger rewrite drops unknown members** and writes `"files": null`
   for a ledger without the member.
8. **A legacy state folder that is a symlink is never migrated**, and neither
   is anything when `LSH_HOME` is set, even to an invalid relative value.
9. **No rollback inside the migration**: a failure in a later step leaves the
   earlier rewrites in place (by design: the next run finishes the job).
10. **Manifest paths are reported at their future location** even when the
    final move then fails.
