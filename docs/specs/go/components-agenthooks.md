# Package `internal/components/agenthooks` — behavior specification

Import path: `github.com/gentleman-programming/gentle-ai/v5/internal/components/agenthooks`

Source files today: `claude.go`, `settings.go`, `skill_registry.go`. Package
name `agenthooks`.

## 1. Purpose

Owns the runtime hooks lsh keeps in Claude Code's settings file
(`~/.claude/settings.json`) whatever optional components are installed:

1. **Install** the seven managed hook entries (review stop hook, session
   start and end, the three guard hooks) into the `hooks` member, without
   disturbing any other hook or setting.
2. **Retire** the per-prompt skill-registry refresh hook that earlier releases
   installed under `UserPromptSubmit`.

The package is stateless and takes no lock. It performs no backup; the caller
(`internal/cli`) snapshots the settings file first. Every call re-reads the
file and writes only when the document changes.

Dependencies:

| Package | Used for |
|---|---|
| `internal/agents` | the `Adapter` interface: `Agent()` and `SettingsPath(homeDir)` are the only methods called |
| `internal/model` | `AgentClaudeCode` |
| `internal/components/filemerge` | `UnmarshalJSONObject` (lenient read), `MergeJSONCObjects` (comment-preserving rewrite of the `hooks` member, with the `__replace__` sentinel), `WriteFileAtomic` (`docs/specs/go/filemerge.md` 3.2, 3.9, 3.10, 3.13) |

### Importers and the identifiers they use

| Importer | Identifiers |
|---|---|
| `internal/cli/run.go` | `InstallRetainedClaudeHooks`, `RetireSkillRegistryHook`; reads `Result.Changed` and `Result.Files` |
| `internal/cli/doctor_status.go` | `GuardPreToolCommand`, `GuardPostToolCommand`, `GuardPromptCommand`, `SessionStartCommand`, `SessionEndCommand` (the doctor looks for these exact strings under the matching event) |

`internal/components/uninstall` does not import this package but removes the
same command strings (its own copy, `components-uninstall.md` 3.9); the two
lists must stay equal.

## 2. Exported API

```go
type Result struct {
	Changed bool
	Files   []string
}

const (
	GuardPreToolCommand  = "lsh guard pre-tool"
	GuardPostToolCommand = "lsh guard post-tool"
	GuardPromptCommand   = "lsh guard prompt"
	SessionStartCommand  = "lsh session start"
	SessionEndCommand    = "lsh session end"
)

func InstallRetainedClaudeHooks(homeDir string, adapter agents.Adapter) (Result, error)
func RetireSkillRegistryHook(homeDir string, adapter agents.Adapter) (Result, error)
```

The constants are untyped string constants. No exported variables or error
values.

### Unexported identifiers the package's own tests use

None. The existing tests (`package agenthooks`) call only the exported API.

### Names already declared by test files (do not reuse in non-test code)

Internal test package `agenthooks`: `hookWriter` (type), `hookWriters`,
`hookSettingsPath`, `retiredRefresh` (const), `writeRetireSeed`, `mustJSON`,
`userStopEntry`, `installHooksTest`, and every `Test…` name in
`claude_test.go`, `jsonc_test.go` and `skill_registry_test.go`. The contract
tests are in the external package `agenthooks_test`; their helpers start with
`contract` plus `mustQuote`.

## 3. Behavior

### 3.1 Shared rules (both functions)

Path and gates, in this order:

1. `adapter.Agent() != model.AgentClaudeCode` → zero `Result`, `nil`. Nothing
   is read.
2. `path := adapter.SettingsPath(homeDir)`; `path == ""` → zero `Result`,
   `nil`. `homeDir` is used only as that argument; `$HOME` is never read.
3. Inspect `path` **without following a symlink**. Anything that exists and is
   not a regular file (directory, symlink, even a symlink to a regular file,
   device) → error `hook settings "<path>" is not a regular file` (`%q` path)
   and the zero result; a link's target is not read or changed. Any other
   inspection or read failure is returned unwrapped with the zero result.

Reading the document:

- Empty or whitespace-only content is the empty object.
- Content that is valid strict JSON is decoded with the standard decoder into
  a generic map (numbers become `float64`).
- Anything else is read with `filemerge.UnmarshalJSONObject` (comments and
  trailing commas tolerated).

Writing the document, given the new `hooks` object:

- **Strict branch** — the original content was blank or valid strict JSON:
  the whole document is re-encoded with `json.MarshalIndent(root, "", "  ")`
  plus one `"\n"`: keys sorted at every level, two-space indentation, default
  HTML escaping.
- **JSONC branch** — otherwise: only the text of the top-level `hooks` member
  is replaced, through
  `filemerge.MergeJSONCObjects(original, {"hooks":{"__replace__": <hooks>}})`.
  Every byte outside that member (comments, key order, indentation, trailing
  commas) is kept. The helper's refusals apply (duplicate keys, a `hooks` key
  spelled with escapes, a comment inside the `hooks` value, …) and are
  returned wrapped (see each function).
- The bytes go to `filemerge.WriteFileAtomic(path, bytes, 0644)`: a new file
  gets mode `0644` and missing parents are created; an existing file keeps its
  mode; identical bytes leave the file untouched. Its error is returned
  unwrapped with the zero result.

On every error the result is the zero value and the file is byte-identical to
what it was.

### 3.2 `InstallRetainedClaudeHooks`

After 3.1 (a **missing file is fine** here and counts as the empty object):

1. Parse failure → `parse Claude settings "<path>": <cause>` (cause wrapped).
   A top-level array gives the cause
   `json: cannot unmarshal array into Go value of type map[string]interface {}`.
2. The `hooks` member: absent → start from an empty object. Present but not an
   object (array, string, `null`, …) →
   `Claude settings "<path>" has unsupported hooks shape: want object`.
3. Process the seven managed entries in this order:

   | # | Event | Matcher | Command | Timeout |
   |---|---|---|---|---|
   | 1 | `Stop` | `""` | `lsh review stop-hook --agent claude-code` | 60 |
   | 2 | `SessionStart` | `startup\|resume\|clear\|compact` | `lsh review stop-hook --agent claude-code` | 30 |
   | 3 | `SessionStart` | `startup\|resume\|clear\|compact` | `lsh session start` | 30 |
   | 4 | `SessionEnd` | `""` | `lsh session end` | 10 |
   | 5 | `PreToolUse` | `Bash\|Read\|Edit\|Write\|MultiEdit\|NotebookEdit\|Grep\|Glob\|LS\|Agent\|Task` | `lsh guard pre-tool` | 10 |
   | 6 | `PostToolUse` | `""` | `lsh guard post-tool` | 10 |
   | 7 | `UserPromptSubmit` | `""` | `lsh guard prompt` | 10 |

   The first command is built as `"lsh review stop-hook --agent " + adapter.Agent()`.

   For each entry:
   - The event's value is present but not an array →
     `Claude settings "<path>" has unsupported hooks.<Event> shape: want array`.
     Earlier entries were only changed in memory; nothing is written.
   - Look for the **first group** (array element that is an object with a
     `hooks` array) containing a hook object whose `command` equals the
     entry's command exactly. Elements of other shapes are skipped.
   - Found: if the group's `matcher` is not equal to the entry's matcher
     (including an absent matcher versus `""`), set it — that is a change.
     Nothing else of the group is touched (other hooks in it, the existing
     `timeout`, extra members). No second group is added.
   - Not found: append the group
     `{"matcher": <matcher>, "hooks": [{"type": "command", "command": <command>, "timeout": <timeout>}]}`
     to the end of the event's array (creating the array). User groups keep
     their position before it.
4. No change at all → `Result{Files: []string{path}}`, `nil`; nothing is
   written (inode and timestamps untouched).
5. Otherwise write per 3.1; a rewrite failure of the JSONC branch is
   `rewrite Claude settings "<path>": <cause>`. Result:
   `Result{Changed: <write changed>, Files: []string{path}}`.

Idempotent: a second call reports `Changed == false` with the same `Files`.

The exact document for a first install into a missing or blank file:

```json
{
  "hooks": {
    "PostToolUse": [
      {
        "hooks": [
          {
            "command": "lsh guard post-tool",
            "timeout": 10,
            "type": "command"
          }
        ],
        "matcher": ""
      }
    ],
    "PreToolUse": [ …same shape, matcher "Bash|Read|Edit|Write|MultiEdit|NotebookEdit|Grep|Glob|LS|Agent|Task"… ],
    "SessionEnd": [ …"lsh session end", 10, matcher ""… ],
    "SessionStart": [
      { …"lsh review stop-hook --agent claude-code", 30, matcher "startup|resume|clear|compact"… },
      { …"lsh session start", 30, same matcher… }
    ],
    "Stop": [ …"lsh review stop-hook --agent claude-code", 60, matcher ""… ],
    "UserPromptSubmit": [ …"lsh guard prompt", 10, matcher ""… ]
  }
}
```

(the contract test holds the full text).

### 3.3 `RetireSkillRegistryHook`

After 3.1, with these differences: a **missing file** → zero `Result`, `nil`
and nothing is created (not even the directory).

1. Parse failure → `parse hook settings "<path>": <cause>`.
2. If `hooks` is missing or not an object, or `hooks.UserPromptSubmit` is
   missing or not an array → `Result{Files: []string{path}}`, `nil`, no write.
   (The document `null` and a blank file land here too.)
3. Walk the `UserPromptSubmit` groups in order. A group that is not an object
   or has no `hooks` array is kept as is. In every other group drop each hook
   object whose `command` is **exactly** one of:

   ```
   lsh skill-registry refresh --quiet --no-gitignore --cwd "${CLAUDE_PROJECT_DIR:-$PWD}" || true
   lsh skill-registry refresh --quiet --no-gitignore --cwd "$PWD" || true
   ```

   A group left with no hooks is dropped; otherwise it stays with its
   remaining hooks and its other members. Any other command — including an
   edited variant of the two above, and the same commands under another
   event — is untouched.
4. Nothing dropped → `Result{Files: []string{path}}`, no write.
5. If no group is left, the `UserPromptSubmit` key is deleted; the `hooks`
   object itself stays, even when empty.
6. Write per 3.1; a JSONC rewrite failure is
   `rewrite hook settings "<path>": <cause>`. Result as in 3.2 step 5.

Examples (strict branch):

| Before | After |
|---|---|
| `{"hooks":{"UserPromptSubmit":[{"hooks":[{"type":"command","command":"<retired 1>"}]}]}}` | `{\n  "hooks": {}\n}\n` |
| groups `a`: [retired 1], `b`: [`mine`, retired 2], `"text"`, `{"matcher":"c"}`, `d`: [`lsh guard prompt`] | group `a` gone; `b` keeps `mine`; the other three unchanged, in order |

JSONC branch:
`// header\n{\n  "model": "opus", // keep\n  "hooks": {"UserPromptSubmit": [<retired>], "Stop": []},\n}\n`
becomes
`// header\n{\n  "model": "opus", // keep\n  "hooks": {\n    "Stop": []\n  },\n}\n`.

### 3.4 Error summary

| Condition | Function | Error text |
|---|---|---|
| Path exists and is not a regular file | both | `hook settings "<path>" is not a regular file` |
| Unreadable content | install | `parse Claude settings "<path>": <cause>` |
| Unreadable content | retire | `parse hook settings "<path>": <cause>` |
| `hooks` present, not an object | install | `Claude settings "<path>" has unsupported hooks shape: want object` |
| `hooks.<Event>` present, not an array | install | `Claude settings "<path>" has unsupported hooks.<Event> shape: want array` |
| JSONC rewrite refused | install | `rewrite Claude settings "<path>": <filemerge refusal>` |
| JSONC rewrite refused | retire | `rewrite hook settings "<path>": <filemerge refusal>` |
| stat/read/write failure | both | the OS or `filemerge` error, unwrapped |

Typical refusal causes:
`refuse to rewrite JSONC "hooks" with nested comments; move comments outside this value before retrying`,
`refuse to merge JSONC settings; resolve duplicate keys and retry: duplicate JSON key "a"`.

## 4. File format

`~/.claude/settings.json`, member `hooks`: an object keyed by event name;
each value is an array of groups `{"matcher": string, "hooks": [hook, …]}`;
a hook is `{"type": "command", "command": string, "timeout": number}`.
Only `matcher`, the `hooks` array and each hook's `command` are ever read.

## 5. Tests and file placement

Existing internal tests: `claude_test.go` (install), `skill_registry_test.go`
(retire), `jsonc_test.go` (both writers on JSONC input).

Added: `agenthooks_contract_test.go` (external package `agenthooks_test`, 22
tests) covering 3.1–3.4 with the real Claude adapter and a wrapper that
overrides `Agent()` and `SettingsPath()`.

`.deadcode-baseline.txt` has no entry for this package.

### Not pinned by a test

- The panic of defect 1 below (a rewrite should not have to reproduce it).
- Write failures inside the atomic writer (covered by the `filemerge` suite).
- Stat/read failures other than "not a regular file" (need a permission
  fixture; the error is passed through unwrapped).

## 6. Defects and oddities (pinned as-is)

1. **`null` settings panic the installer.** A settings file holding the JSON
   document `null` decodes to a nil map; the strict rewrite then assigns into
   it and panics (`assignment to entry in nil map`). The file is not changed.
   `RetireSkillRegistryHook` handles the same file as "nothing to do". Not
   pinned by a test; decide deliberately.
2. **Strict rewrites lose number precision.** Numbers pass through
   `float64`: `12345678901234567890` is written back as
   `12345678901234567000`, `1.0` as `1`. Pinned.
3. **Strict rewrites escape `<`, `>`, `&`** in every string of the document
   (`"a<b&c>d"` → `"a<b&c>d"`). Pinned.
4. **Strict rewrites normalize the whole file** (key order, indentation) the
   first time a hook is added, while JSONC files are edited in place.
5. **An absent `matcher` counts as different from `""`**, so a group without
   one is rewritten once to add `"matcher": ""`.
6. **Only the first matching group is refreshed.** A second group holding the
   same managed command keeps its old matcher.
7. **A symlinked settings file is refused** rather than followed, by both
   functions, so users who link their settings from a dotfiles repository get
   an error on every run.
8. **Retiring leaves `"hooks": {}` behind** when the retired hook was the
   only one.
9. **Partial in-memory work on shape errors** is discarded silently: the call
   fails on the first malformed event and reports nothing about the others.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/components/agenthooks/claude_test.go` | deleted; covered by `internal/components/agenthooks/agenthooks_contract_test.go` |
| `internal/components/agenthooks/jsonc_test.go` | deleted; covered by `internal/components/agenthooks/agenthooks_contract_test.go` |
| `internal/components/agenthooks/skill_registry_test.go` | deleted; covered by `internal/components/agenthooks/agenthooks_contract_test.go` |
