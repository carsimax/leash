# Package `internal/components/permissions` — behavior specification

Import path: `github.com/gentleman-programming/gentle-ai/v5/internal/components/permissions`

Source file today: `inject.go`. Package name `permissions`.

## 1. Purpose

Seeds a safe permission policy into an agent's settings file. Only Claude
Code is supported: the package merges a fixed `permissions` object (auto mode,
four denied destructive commands, twenty "ask first" rules for secrets) into
`~/.claude/settings.json`, and migrates what earlier releases wrote there.

The governing rule is **ownership**: a `deny` list, an `ask` list or a
`defaultMode` the user already has is the user's. The package fills in what
is missing and performs exactly three repairs on existing values (3.4): it
replaces the legacy mode, re-anchors ten legacy rule spellings inside `deny`,
and moves the legacy default set from `deny` to `ask`.

Stateless, no lock, no rollback of its own (it writes one file, atomically).
The home directory is always a parameter, never read from the environment.

Dependencies:

| Package | Used for |
|---|---|
| `internal/agents` | `Adapter` (`Agent()`, `SettingsPath(homeDir)`) |
| `internal/components/filemerge` | `UnmarshalJSONObject`, `MergeJSONCObjects`, `MergeJSONObjectsForPath`, `WriteFileAtomic`, `ExistingFileMode`, `CommentsNotPreservedWarning`, `WriteResult` (`docs/specs/go/filemerge.md`) |
| `internal/model` | `AgentID`, `AgentClaudeCode` |
| standard library | `encoding/json`, `fmt`, `os` |

### Importers and the identifiers they use

| Importer | Identifiers |
|---|---|
| `internal/cli/run.go` | `Inject(homeDir, adapter)` (reads `.Changed`, `.Files`, `.Warnings`), `TargetPath(homeDir, adapter)` (backup/verify target; `""` means "nothing to do") |
| `internal/cli/sync.go` | `Inject` |

`InjectAtPath` and `InjectionResult` are used by name only inside the package
and its tests; keep them exported.

## 2. Exported API

```go
type InjectionResult struct {
	Changed  bool
	Files    []string
	Warnings []string
}

func TargetPath(homeDir string, adapter agents.Adapter) string
func Inject(homeDir string, adapter agents.Adapter) (InjectionResult, error)
func InjectAtPath(settingsPath string, adapter agents.Adapter) (InjectionResult, error)
```

No exported constants, variables or error values.

### Unexported identifiers the package's own tests use (must exist, same shape)

| Identifier | Shape | Contract |
|---|---|---|
| `claudeCodeOverlayJSON` | `var claudeCodeOverlayJSON []byte` | The default policy as a JSON document: one top-level member `permissions` with `defaultMode` (string), `deny` (list of strings) and `ask` (list of strings), holding exactly the values of 3.2 in that order. Tests `json.Unmarshal` it into maps and structs and compare installed files against it, so it must be valid strict JSON and must not be mutated by a call. |

### Names already declared by test files (do not reuse in non-test code)

Internal test package `permissions`: `permissionAction`, `claudeAdapter`,
`legacyDenyList`, `defaultOverlayLists`, `injectSeedTwice`,
`commentedSettings`, and every `Test…` name in `inject_test.go` and
`inject_jsonc_test.go`. The contract tests live in the external package
`permissions_test`.

## 3. Behavior

### 3.1 `TargetPath`, `Inject`, `InjectAtPath`

- `TargetPath(homeDir, adapter)`: `adapter.SettingsPath(homeDir)` when
  `adapter.Agent() == model.AgentClaudeCode`, otherwise `""`. Pure.
- `Inject(homeDir, adapter)` is `InjectAtPath(TargetPath(homeDir, adapter), adapter)`.
- `InjectAtPath(settingsPath, adapter)`:
  1. `settingsPath == ""` → zero result, `nil`, nothing touched.
  2. Agent is not Claude Code → zero result, `nil`, nothing touched (no file
     is created at `settingsPath`).
  3. Read the file. Missing → empty base. Any other failure →
     `read json file "<path>": <cause>` (cause wrapped, so
     `errors.Is(err, fs.ErrPermission)` works), zero result.
  4. Compute the merged document (3.3–3.5). A merge error is returned
     unwrapped with the zero result; the file is untouched.
  5. Write atomically with `filemerge.WriteFileAtomic`: create mode `0644`,
     an existing file keeps its mode, missing parent directories are created,
     identical bytes are not rewritten. A writer error is returned unwrapped
     with the zero result.
  6. Success: `Files` is `[]string{settingsPath}` (always, changed or not),
     `Changed` reports whether bytes changed, `Warnings` is `nil` or one
     string (3.5).

  The path is used as given: any file name works, and the adapter's own
  settings path is not consulted.

Idempotence: after one successful call, a second call returns
`Changed == false`, no warning, and leaves the bytes identical. This holds
for every starting document in section 3.

### 3.2 The default policy

```json
{
  "permissions": {
    "defaultMode": "auto",
    "deny": [
      "Bash(rm -rf /)",
      "Bash(sudo rm -rf /)",
      "Bash(rm -rf ~)",
      "Bash(sudo rm -rf ~)"
    ],
    "ask": [
      "Read(.env)",
      "Read(.env.*)",
      "Edit(.env)",
      "Edit(.env.*)",
      "Read(~/.ssh/**)",
      "Edit(~/.ssh/**)",
      "Read(~/.credentials/**)",
      "Edit(~/.credentials/**)",
      "Read(~/Library/Keychains/**)",
      "Edit(~/Library/Keychains/**)",
      "Read(~/.aws/credentials)",
      "Edit(~/.aws/credentials)",
      "Read(~/.config/gh/hosts.yml)",
      "Edit(~/.config/gh/hosts.yml)",
      "Read(**/*.pem)",
      "Edit(**/*.pem)",
      "Read(**/*.key)",
      "Edit(**/*.key)",
      "Read(**/secrets/*)",
      "Edit(**/secrets/*)"
    ]
  }
}
```

The 20 `ask` entries are called the **default ask rules** below. The legacy
mode value is the string `bypassPermissions`.

**Stale rules** — spellings earlier releases wrote relative to the working
directory — and their anchored replacements:

| Stale | Anchored |
|---|---|
| `Read(.ssh/*)` | `Read(~/.ssh/**)` |
| `Edit(.ssh/*)` | `Edit(~/.ssh/**)` |
| `Read(.credentials/*)` | `Read(~/.credentials/**)` |
| `Edit(.credentials/*)` | `Edit(~/.credentials/**)` |
| `Read(Library/Keychains/*)` | `Read(~/Library/Keychains/**)` |
| `Edit(Library/Keychains/*)` | `Edit(~/Library/Keychains/**)` |
| `Read(.aws/credentials)` | `Read(~/.aws/credentials)` |
| `Edit(.aws/credentials)` | `Edit(~/.aws/credentials)` |
| `Read(.config/gh/hosts.yml)` | `Read(~/.config/gh/hosts.yml)` |
| `Edit(.config/gh/hosts.yml)` | `Edit(~/.config/gh/hosts.yml)` |

All rule matching is exact, case-sensitive string equality.

### 3.3 Choosing what to merge

Let *P* be the value of the existing document's top-level `permissions`
member when it is a JSON object, else "nothing". The document is read
leniently (`filemerge.UnmarshalJSONObject`: BOM, comments and trailing commas
are accepted).

- **Keep-mode** is true when *P* has a `defaultMode` member whose value is
  anything other than the string `bypassPermissions` — including `null`, a
  number, or a differently-cased spelling.
- **Has-deny** / **has-ask**: *P* has a member with that name, whatever its
  type (an empty list, `null` or a string all count).

Then:

1. The document cannot be read as an object, **or** none of keep-mode,
   has-deny, has-ask holds → merge the whole default policy (3.5). This
   covers a missing or empty file, a file without `permissions`, a
   `permissions` object holding only other members (`allow`, …), a
   `permissions` object whose only relevant member is the legacy mode, and a
   `permissions` value that is not an object (it is replaced by the default
   object).
2. Otherwise merge an **adjusted policy** built by 3.4.

### 3.4 The adjusted policy

Start from the default `permissions` object and apply, in this order:

1. **Mode.** Keep-mode → drop `defaultMode` (the user's value stays).
   Otherwise `defaultMode: "auto"` stays in the policy (it fills a missing
   key or replaces the legacy value).
2. **Deny.**
   - No `deny` member → the default `deny` list stays in the policy (seeded).
   - `deny` exists but is not a list → nothing is merged for `deny`; the
     value is left exactly as it is.
   - `deny` is a list → the policy's `deny` becomes the user's list after
     **anchoring** and then **migration**:
     - *Anchoring.* Walk the list in order. Each entry that is a stale rule is
       replaced, in place, by its anchored spelling — unless that anchored
       spelling is already in the list (anywhere, originally or produced by an
       earlier replacement), in which case the stale entry is dropped. Entries
       that are not strings, and all other strings, are kept as they are,
       duplicates included.
     - *Migration.* If the anchored list contains **every one** of the 20
       default ask rules, all entries equal to a default ask rule are removed
       from it (order of the rest kept) and become the *moved* rules, in the
       order they stood in `deny` (a rule listed twice is moved twice).
       If even one default ask rule is absent, nothing moves.
3. **Ask.**
   - No `ask` member → the default `ask` list stays in the policy (seeded).
     This is where the moved rules end up after a migration with no `ask`.
   - `ask` exists but is not a list → nothing is merged for `ask`.
   - `ask` is a list → the policy's `ask` becomes the user's list followed by
     each moved rule that the user's list does not already contain. The user's
     entries and their order are untouched; `ask` is never anchored and never
     receives default rules that were not moved.

Lists produced here are always JSON lists, never `null` (an emptied `deny`
is `[]`).

| Existing `permissions` | Resulting `deny` | Resulting `ask` | `defaultMode` |
|---|---|---|---|
| (none) | 4 defaults | 20 defaults | `auto` |
| `{"allow":["Read(a)"]}` | 4 defaults | 20 defaults | `auto`; `allow` kept |
| `{"defaultMode":"plan"}` | 4 defaults | 20 defaults | `plan` |
| `{"defaultMode":null}` | 4 defaults | 20 defaults | `null` |
| `{"deny":["Read(mine)"]}` | `["Read(mine)"]` | 20 defaults | `auto` |
| `{"ask":["Read(mine)"]}` | 4 defaults | `["Read(mine)"]` | `auto` |
| `{"deny":[],"ask":[]}` | `[]` | `[]` | `auto` |
| `{"deny":["Read(.env)"],"ask":[]}` | `["Read(.env)"]` | `[]` | `auto` |
| `{"deny":["A","Read(.ssh/*)","B","Read(~/.ssh/**)","C"]}` | `["A","B","Read(~/.ssh/**)","C"]` | 20 defaults | `auto` |
| `{"deny":["Read(~/.ssh/**)","A","Read(.ssh/*)"]}` | `["Read(~/.ssh/**)","A"]` | 20 defaults | `auto` |
| `{"deny":[1,"Read(.ssh/*)",{"a":true},null]}` | `[1,"Read(~/.ssh/**)",{"a":true},null]` | 20 defaults | `auto` |
| `{"defaultMode":"bypassPermissions","deny":[4 defaults, 20 default ask rules, "Read(~/private/**)"]}` | 4 defaults + `Read(~/private/**)` | 20 defaults | `auto` |
| `{"ask":["Mine","Read(.env)"],"deny":["Keep(1)", the 20 in reverse, "Keep(2)"]}` | `["Keep(1)","Keep(2)"]` | `Mine`, `Read(.env)`, then the other 19 in reverse order | `auto` |
| `{"ask":[],"deny":[the 20 with the ten anchored ones in their stale spelling]}` | `[]` | the 20, anchored, in `deny` order | `auto` |
| `{"ask":["Mine"],"deny":[19 of the 20]}` | unchanged | `["Mine"]` | `auto` |
| `{"deny":"nope"}` | `"nope"` | 20 defaults | `auto` |
| `{"ask":"later","deny":[4 defaults + the 20]}` | 4 defaults | `"later"` — the 20 rules are in neither list | `auto` |

### 3.5 Merging and encoding

The chosen policy — the default document, or `{"permissions": <adjusted>}`
re-encoded as compact JSON — is merged into the file's bytes:

1. First with `filemerge.MergeJSONCObjects(base, policy)`, **whatever the
   file extension**. Because the policy has the single top-level member
   `permissions`, only that member's text is rewritten (or appended when
   absent); comments, key order, indentation and line endings of everything
   else are kept, as is a leading BOM. Inside the policy, objects merge
   recursively and lists replace whole, so members of `permissions` the
   policy does not name (`allow`, `additionalDirectories`, …) survive.
2. If that merge refuses, with
   `filemerge.MergeJSONObjectsForPath(path, base, policy)`, and the refusal is
   reported as one warning:
   `comments in <path> could not be preserved (<refusal>); the file was normalized to strict JSON`.
   For a path not ending in `.jsonc` this strict merge normalizes the whole
   document (comments dropped, keys sorted, two-space indentation, one final
   newline) and **treats an unreadable base as an empty object**. For a path
   ending in `.jsonc` it is the comment-preserving merge again, so the
   refusal is returned as the call's error and the file is untouched.

The rewritten `permissions` value is rendered by `filemerge`: members in
ascending byte order (`allow`, `ask`, `defaultMode`, `deny`), one list entry
per line, two spaces per level on top of the indentation of the line the
member starts on. Numbers elsewhere in the document keep their original
spelling.

A fresh install (missing or empty file, `{}`) therefore writes exactly:

```json
{
  "permissions": {
    "ask": [
      "Read(.env)",
      …the remaining 19 default ask rules in order…
    ],
    "defaultMode": "auto",
    "deny": [
      "Bash(rm -rf /)",
      "Bash(sudo rm -rf /)",
      "Bash(rm -rf ~)",
      "Bash(sudo rm -rf ~)"
    ]
  }
}
```

followed by one newline, mode `0644`.

Warning and error outcomes:

| Settings file before | Path | Outcome |
|---|---|---|
| comments only outside the `permissions` value | any | edited in place, no warning |
| a comment inside the `permissions` value | not `.jsonc` | normalized to strict JSON; warning with refusal `refuse to rewrite JSONC "permissions" with nested comments; move comments outside this value before retrying` |
| duplicate keys (`{"a":1,"a":2}`) | not `.jsonc` | normalized (last value wins); warning with refusal `refuse to merge JSONC settings; resolve duplicate keys and retry: duplicate JSON key "a"` |
| unparseable (`{not json`) | not `.jsonc` | **replaced** by the fresh-install document; warning with refusal `refuse to merge JSONC settings; resolve duplicate keys and retry: invalid character …` |
| a non-object root (`[1, 2]`) | not `.jsonc` | replaced by the fresh-install document; warning with refusal starting `refuse to merge malformed jsonc: ` |
| unparseable | `.jsonc` | error starting `refuse to merge JSONC settings; resolve duplicate keys and retry: `, zero result, file untouched |
| a symlink | any | error `read existing file "<path>": refusing to read symlink "<path>"`; link and target untouched |
| a directory, or unreadable | any | error `read json file "<path>": <cause>` |

After a warning-producing run the file is strict JSON, so the next run is a
clean no-op with no warning.

## 4. File format

Reads and writes one JSON / JSONC settings document (Claude Code's
`settings.json`). Members it owns, all under the top-level `permissions`
object:

| Member | Type | Written when |
|---|---|---|
| `defaultMode` | string | missing, or equal to `bypassPermissions` |
| `deny` | list of strings | missing; or an existing list needs anchoring or migration |
| `ask` | list of strings | missing; or an existing list receives moved rules |

Example before / after (legacy install):

```json
{"model":"opus","permissions":{"defaultMode":"bypassPermissions","deny":["Bash(rm -rf /)","Read(.ssh/*)"]}}
```

```json
{"model":"opus","permissions":{
  "ask": [ …20 default ask rules… ],
  "defaultMode": "auto",
  "deny": [
    "Bash(rm -rf /)",
    "Read(~/.ssh/**)"
  ]
}}
```

No embedded asset is read; the default policy is a constant of the package.

## 5. Tests and file placement

Existing internal tests (`package permissions`): `inject_test.go` (deny/ask
preservation and seeding, anchoring, twin collapse, migration, mode
ownership, symlinked settings, idempotence helper) and
`inject_jsonc_test.go` (comment and key-order preservation, fallback
warning, legacy mode upgrade in JSONC).

Added: `permissions_contract_test.go` (external package `permissions_test`):
exact fresh document, no-op cases, caller-selected path, mode ownership
table, list ownership, non-list members, anchoring, migration (including the
pinned loss case), in-place JSONC edit with exact rendering, fallback
warnings, `.jsonc` failure, symlink / directory / unreadable errors, BOM.

`.deadcode-baseline.txt` has no entry for this package. `internal/gofmtcheck`
enforces gofmt.

### Not pinned by a test

- An error from decoding or re-encoding the package's own policy document:
  the constant is valid, so those branches are unreachable.
- Atomic-writer failures after the comparison read: covered by `filemerge`.

## 6. Defects and oddities (pinned as-is)

1. **Moved rules can vanish.** When `deny` holds the full legacy set and
   `ask` exists but is not a list, the 20 rules are removed from `deny` and
   added nowhere.
2. **Unreadable strict-JSON settings are replaced** by the default policy;
   the user's bytes survive only in the caller's backup, and the only signal
   is the warning.
3. **A non-object `permissions` value is replaced** silently by the default
   object.
4. **`.jsonc` paths have no fallback**, so the same malformed document is a
   warning for `settings.json` and a hard error for `settings.jsonc`.
5. **Keep-mode is type-blind**: `"defaultMode": null` or `7` is treated as a
   deliberate choice and kept.
6. **Duplicates are appended twice**: a default ask rule listed twice in a
   migrating `deny` is appended twice to `ask` (the de-duplication looks only
   at the user's original `ask` entries).
7. **A full default set in `deny` is never respected**: a user who puts all
   20 default ask rules back into `deny` has them moved out again by the next
   run; keeping 19 or fewer is respected.
8. **The `permissions` member is re-rendered** whenever an adjusted policy
   carries a user list, even when no entry changes; formatting inside that
   member is normalized on the first run.
9. **Comment-preserving merge is tried for every extension**, so a strict
   `.json` file is edited in place rather than normalized.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/components/permissions/inject_jsonc_test.go` | deleted; covered by `internal/components/permissions/permissions_contract_test.go` |
