# Package `internal/components/reviewassets` — behavior specification

Import path: `github.com/gentleman-programming/gentle-ai/v5/internal/components/reviewassets`

Source files today: `codegraph.go`, `contract.go`, `install.go`,
`ownership.go`, `statusline.go`, `themes.go`. Package name `reviewassets`.

## 1. Purpose

Four jobs, all for Claude Code:

1. **Review contract** — render the embedded review contract text for a
   runtime and cut it into three parts around its stop-reason-code block.
2. **Native agents** — render and install the worker and judge agent files
   into `~/.claude/agents`, tracking which files lsh owns in a ledger so user
   files are never overwritten, and retiring agent files older installs wrote.
3. **Themes** — install two custom theme files into `~/.claude/themes`.
4. **Status line** — install a script into `~/.claude` and point the
   `statusLine` setting at it; remove that setting on uninstall.

```text
<home>/.claude/
  agents/
    lsh-explore.md lsh-fix.md lsh-verify.md      rendered agents, 0644
    lsh-work.md lsh-judge-a.md lsh-judge-b.md
    .lsh-native-agent-ownership.json             ownership ledger, 0644
  themes/leash-dark.json, leash-light.json       0644
  lsh-statusline.sh                              0755
  settings.json                                  only the statusLine member
```

Paths come from the adapter (`SubAgentsDir`, `GlobalConfigDir`,
`SettingsPath`), never from literals in this package.

Dependencies:

| Package | Used for |
|---|---|
| `internal/agents` | `Adapter` |
| `internal/agents/capabilitymanifest` | `ForAgent`, `ContractReviewTransportV1`, `Advertises` |
| `internal/assets` | `Read`, `MustRead` (section 4) |
| `internal/components/agentguidance` | `ReviewContract` (with `Whole()`), `InjectRemoteAuthorization` |
| `internal/components/filemerge` | `InjectMarkdownSection`, `MergeJSONCObjects`, `RemoveJSONCMembers`, `UnmarshalJSONObject`, `ExistingFileMode` |
| `internal/components/mutationjournal` | `New`, `Validate`, `Capture`, `WriteWithMode`, `Remove`, `Restore` |
| `internal/managedownership` | `Version`, `Hash`, `Read` (generic) |
| `internal/model` | `AgentID`, `AgentClaudeCode`, Claude model and effort types, `ResolveClaudeAssignment`, `ClaudeEffortAllowedForModel` |
| `internal/reviewerprovider` | `RegisteredRuntime` |

### Importers and the identifiers they use

| Importer | Identifiers |
|---|---|
| `internal/cli/run.go` | `InstallNativeAgents`, `InstallOptions`, `InstallStatusLine`, `NativeAgentFileNames`, `NativeAgentsSupported`, `OwnershipLedgerFilename`, `ReviewContractFor`, `StatusLineScriptPath`, `StatusLineSupported`, `ThemeFileNames`, `ThemesDir` |
| `internal/cli/sync.go` | `NativeAgentFileNames`, `OwnershipLedgerFilename`, `StatusLineScriptPath`, `StatusLineSupported`, `ThemeFileNames`, `ThemesDir` |
| `internal/components/uninstall/service.go` | `RemoveStatusLineSetting`, `ReviewContractFor`, `StatusLineScriptPath`, `ThemeFileNames`, `ThemesDir` |
| `internal/components/agentguidance/legacypilot` | `ReviewContractFor` |
| tests in `internal/cli`, `internal/app`, `internal/update/upgrade`, `internal/components/agentguidance`, `internal/components/uninstall`, `e2e/organicruntime` | `ReviewContractFor`, `ReviewExecutionContractFor`, `InstallNativeAgents`, `InstallOptions`, `NativeAgentManifest`, `NativeAgentsSupported`, `OwnershipLedgerFilename` |

`ReviewContractFor` is stored in function-typed fields and variables
(`agentguidance.RoutingOptions.ReviewContract`,
`agentguidance.SetReviewContractSource`), so its signature
`func(model.AgentID) (agentguidance.ReviewContract, error)` is fixed.
`internal/cli` snapshots every name from `NativeAgentFileNames`,
`ThemeFileNames`, the ledger and the status line script before calling the
installers, which is why those inventories are exported.

## 2. Exported API

```go
// contract
func ContractFor(agent model.AgentID) string
func ReviewExecutionContractFor(agent model.AgentID) (string, error)
func ReviewContractFor(agent model.AgentID) (agentguidance.ReviewContract, error)

// CodeGraph grant
func InjectCodeGraphToolGrant(prompt string, agentID model.AgentID, guidance string) string

// native agents
var NativeAgentManifest = map[model.AgentID][]string{
	model.AgentClaudeCode: {"lsh-explore.md", "lsh-fix.md", "lsh-verify.md", "lsh-work.md", "lsh-judge-a.md", "lsh-judge-b.md"},
}
func NativeAgentsSupported(agent model.AgentID) bool
func NativeAgentFileNames(agent model.AgentID) []string

type InstallOptions struct {
	ClaudeModelAssignments    map[string]model.ClaudeModelAlias
	ClaudePhaseAssignments    map[string]model.ClaudePhaseAssignment
	CodeGraphGuidanceMarkdown string
	SkipThemes                bool
}
type InstallResult struct {
	Changed bool
	Files   []string
	Skipped []string
}
func InstallNativeAgents(home string, adapter agents.Adapter, opts InstallOptions) (InstallResult, error)

const OwnershipLedgerFilename = ".lsh-native-agent-ownership.json"

// themes
func ThemeFileNames(agent model.AgentID) []string
func ThemesDir(adapter agents.Adapter, home string) string
func InstallThemes(home string, adapter agents.Adapter) (InstallResult, error)

// status line
const StatusLineFileName = "lsh-statusline.sh"
const StatusLineCommand = "bash ~/.claude/lsh-statusline.sh"
func StatusLineSupported(agent model.AgentID) bool
func StatusLineScriptPath(adapter agents.Adapter, home string) string
func InstallStatusLine(home string, adapter agents.Adapter) (InstallResult, error)
func RemoveStatusLineSetting(raw []byte) ([]byte, bool, error)
```

`NativeAgentManifest` is an exported, mutable map that tests in other
packages range over; the order of its slice is the write order and the order
of `InstallResult.Files`. It is an explicit list: the embedded agents
directory is never enumerated.

Error message strings (all built with `fmt.Errorf`; no sentinel values).
`<agent>` is the runtime id, `<name>` a file name, `<path>` a full path:

| Message | From |
|---|---|
| `<agent> does not render the review execution contract` | `ReviewExecutionContractFor`, `ReviewContractFor` |
| `review execution contract has no "### Continue after a stop reason code" block` | `ReviewContractFor` |
| `review execution contract does not split cleanly around "### Continue after a stop reason code"` | `ReviewContractFor` |
| `unsupported native agent runtime: <agent>` | `InstallNativeAgents` |
| `empty native agents directory` | `InstallNativeAgents` |
| `read native agent <embedded path>: <cause>` | rendering |
| `create native agents directory: <cause>` | `InstallNativeAgents` |
| `capture ownership ledger: <cause>` | `InstallNativeAgents` |
| `capture native agent <name>: <cause>` | `InstallNativeAgents` |
| `write native agent <name>: <cause>` | `InstallNativeAgents` |
| `read installed agent <name>: <cause>` | `InstallNativeAgents` |
| `native agent changed after write: <path>` | `InstallNativeAgents` |
| `capture retired native agent <name>: <cause>` | `InstallNativeAgents` |
| `remove retired native agent <name>: <cause>` | `InstallNativeAgents` |
| `remove ownership ledger: <cause>` | `InstallNativeAgents` |
| `encode ownership ledger: <cause>` | `InstallNativeAgents` |
| `write ownership ledger: <cause>` | `InstallNativeAgents` |
| `stat native agent <path>: <cause>` | file probe (agents, themes, script, settings) |
| `native agent is not a regular file: <path>` | file probe |
| `read native agent <path>: <cause>` | file probe |
| `read theme <name>: <cause>` | `InstallThemes` |
| `create themes directory: <cause>` | `InstallThemes` |
| `capture theme <name>: <cause>` | `InstallThemes` |
| `write theme <name>: <cause>` | `InstallThemes` |
| `read status line script: <cause>` | `InstallStatusLine` |
| `create config directory: <cause>` | `InstallStatusLine` |
| `capture <path>: <cause>` | `InstallStatusLine` |
| `write status line script: <cause>` | `InstallStatusLine` |
| `set statusLine in <settings path>: <cause>` | `InstallStatusLine` |
| `write settings: <cause>` | `InstallStatusLine` |
| `refuse to remove statusLine members [<names>] spelled with escapes or holding comments; remove the lsh status line yourself` | `RemoveStatusLineSetting`; `<names>` is Go's `%v` of a string slice, space separated |

Errors passed through unchanged from dependencies and matched by tests:

- `refuse symlink mutation journal path "<path>"` (from the journal's
  `Validate`) for a symlink at an agent, theme, script or settings path;
- the ownership-ledger validation errors of `internal/managedownership`
  (`decode ownership ledger: ...`,
  `unsupported ownership ledger version or missing files`,
  `invalid ownership ledger entry "<name>"`,
  `invalid ownership hash for "<name>": ...`);
- JSON errors from `filemerge.UnmarshalJSONObject` in
  `RemoveStatusLineSetting`.

When a rollback itself fails, the two errors are combined: in
`InstallNativeAgents` with `errors.Join(cause, restoreError)`; in
`InstallThemes` and `InstallStatusLine` as
`<cause> (restore failed: <restore error>)` wrapping the cause.

### Unexported identifiers the package's own tests use (must exist, same shape)

| Identifier | Shape | Contract |
|---|---|---|
| `identityPlaceholder` | constant string `{{LSH_RUNTIME_AGENT_ID}}` | The token `ReviewExecutionContractFor` replaces with the runtime id. |
| `renderNativeAgent` | `func renderNativeAgent(adapter agents.Adapter, name string, opts InstallOptions) (string, error)` | Returns the exact bytes the installer writes for `name` (3.3). |
| `ownershipLedger` | a struct type declared **in this package** with fields `Version int` (`json:"version"`) and `Files map[string]string` (`json:"files"`) | It is the type handed to `managedownership.Read`, so JSON type errors name it: tests match `Go struct field ownershipLedger.version of type int`, `ownershipLedger.files of type map[string]string` and `Go value of type reviewassets.ownershipLedger`. The type name, package and field names are therefore contract. |

### Names declared by test files (do not reuse in non-test code)

Internal package: `omitClaudeMdLine`, `frontmatterOf`, `rddAgentNames`,
`isRDDAgentFile`, `containsName`. External package (cannot collide with
package code, but new external tests share the namespace): `ownershipFixture`,
`readOwnershipLedger`, `containsPath`, `installedHashes`, `containsFile`,
`claudeOwnershipDir`, `snapshotTree`, `sha`, `retiredReviewAgents`,
`seedRetiredReviewAgents`, `readLedgerFiles`, `claudeAdapter`, `themeFile`,
and everything prefixed `contract`/`newContract` in
`reviewassets_contract_test.go`.

`.deadcode-baseline.txt` names nothing in this package.

## 3. Behavior

### 3.1 Review contract

`ContractFor(agent)`:

- Base: the embedded file `skills/_shared/review-ledger-contract.md`, with
  leading and trailing whitespace trimmed.
- For a runtime `reviewerprovider.RegisteredRuntime` accepts (today
  `claude-code`): base + one blank line + the **concurrent reviewer group**,
  a block held in Go, not in the asset. For any other id: the base alone.
- The identity placeholder is left as is.

The concurrent reviewer group is one heading, `### Concurrent Reviewer Group`,
a blank line, and two paragraphs with no further heading and no trailing
newline. Its content, which the existing internal test checks phrase by
phrase (`concurrent_group_test.go` is the authority for wording), says:

- a fresh `collect.inputs` set can return several independent
  `review.capture-result` reviewer slots; launch all of them concurrently in
  provider order, without waiting between launches, then wait for all;
- for the canonical four lenses the order is `review-risk`,
  `review-resilience`, `review-readability`, `review-reliability`;
- each launch runs only its own provider-issued argument tokens exactly as
  returned; completion order carries no authority; the final admitted capture
  owns reduction and closure;
- on `approved`, no FINALIZE and no trailing STATUS; on
  `correction_required`, continue only through the exact bound STATUS and the
  provider-issued `review.capture-correction-plan` binding; after a malformed
  or nonterminal capture, reconcile through the bound STATUS and retry only
  an identically reoffered slot.

`ReviewExecutionContractFor(agent)`:

- Look the runtime up in the capability manifest. If the lookup fails or the
  manifest does not advertise the review transport contract
  (`lsh.review-transport/v1`), return `""` and
  `<agent> does not render the review execution contract` (the empty id gives
  a message starting with a space).
- Otherwise return `ContractFor(agent)` with every occurrence of
  `{{LSH_RUNTIME_AGENT_ID}}` replaced by the runtime id. No other placeholder
  is touched.

`ReviewContractFor(agent)`:

1. Take the execution contract (its error is returned as is, with a zero
   `ReviewContract`), trimmed.
2. Find the first line that is exactly `### Continue after a stop reason code`
   and is not the first line of the document. Missing → the "has no ... block"
   error.
3. The stop-code block runs from that heading up to, not including, the next
   line that starts a heading of level 1, 2 or 3 (`# `, `## `, `### `);
   deeper headings stay inside the block. With no later heading it runs to
   the end.
4. `BeforeStopCodes`, `StopCodes`, `AfterStopCodes` are the three pieces,
   each trimmed.
5. If the first or last piece is empty, or joining the three with one blank
   line between them (`ReviewContract.Whole()`) does not reproduce the
   trimmed contract byte for byte, return the "does not split cleanly" error.

So the contract must have text before the block, a level 1–3 heading after
it, and exactly one blank line on each side of the block. With today's asset
the block is followed by `## Cross-repository review`, and the concurrent
group ends up in `AfterStopCodes`.

### 3.2 `InjectCodeGraphToolGrant(prompt, agentID, guidance)`

Adds the tool `mcp__codegraph__codegraph_explore` to a Markdown agent's
`tools:` frontmatter line. Returns `prompt` unchanged unless all hold:

- `guidance` is not blank (whitespace only counts as blank);
- `agentID` is `claude-code`;
- `prompt` contains a line that is exactly `---` preceded and followed by a
  newline; everything before the first such line is treated as frontmatter
  (no check for an opening fence);
- some frontmatter line starts with `tools:` at column 0. Only the **first**
  such line is considered:
  - it already contains the grant → unchanged;
  - its value is empty, blank or `[]` → unchanged (a tool-free agent stays
    tool-free);
  - otherwise `, mcp__codegraph__codegraph_explore` is appended to that line.

Nothing else in the document changes; a `tools:` line in the body is ignored.

### 3.3 Rendering one agent

Input: the embedded file `<adapter.EmbeddedSubAgentsDir()>/<name>` (for
Claude Code `claude/agents/<name>`). A missing file →
`read native agent <path>: <cause>`. Steps, in order:

1. **Model and effort** — only when the adapter value itself has a method
   `ClaudeModelID(model.ClaudeModelAlias) string` (a wrapper that hides it
   skips this step and leaves the placeholders in the output). The role is
   the file name without `.md`. The assignment is
   `model.ResolveClaudeAssignment(opts.ClaudeModelAssignments, opts.ClaudePhaseAssignments, role)`:
   a valid phase assignment wins, then a valid legacy alias (no effort), then
   the built-in table (effort `medium`).
   - `{{CLAUDE_MODEL}}` → `ClaudeModelID(assignment.Model)`.
   - Effort text is `effort: <level>` when the level is not the default and
     is allowed for the model; otherwise empty. When empty, the placeholder
     line is removed together with its line ending (`\r\n` or `\n`), so no
     blank line remains. Then `{{CLAUDE_EFFORT_FRONTMATTER}}` → the effort
     text.
2. **Engram tools** — every `{{ENGRAM_TOOL_PREFIX}}<tool>` (tool name:
   letters, digits, underscore) becomes
   `mcp__engram__<tool>, mcp__plugin_engram_engram__<tool>`.
3. For names ending in `.md` only:
   1. `InjectCodeGraphToolGrant(content, adapter.Agent(), opts.CodeGraphGuidanceMarkdown)`.
   2. When the guidance is not blank, inject it as the managed section
      `codegraph-guidance`.
   3. Inject the managed section `agent-language-contract` holding the
      trimmed embedded file `generic/agent-language-contract.md`.
   4. `agentguidance.InjectRemoteAuthorization` (managed section
      `remote-authorization`).

Managed sections are `filemerge.InjectMarkdownSection` blocks:
`<!-- lsh:<id> -->`, the text, `<!-- /lsh:<id> -->`, appended at the end of
the document in the order above. A rendered agent ends with
`<!-- /lsh:remote-authorization -->` and a newline.

Rendering is byte-exact contract: `native_agent_regression_test.go` pins a
SHA-256 over all rendered agents and `install_test.go` pins per-file hashes.

Example of a rendered frontmatter (default options, no guidance):

```text
---
name: lsh-work
...
model: sonnet
effort: medium
tools: Read, Edit, Write, Glob, Grep, Bash, mcp__engram__mem_save, mcp__plugin_engram_engram__mem_save
---
```

### 3.4 Inventories

- `NativeAgentsSupported(agent)`: the id is a key of `NativeAgentManifest`.
- `NativeAgentFileNames(agent)`: a **new** slice: the manifest names in
  order, then the retired names `review-readability.md`, `review-refuter.md`,
  `review-reliability.md`, `review-resilience.md`, `review-risk.md` (for
  Claude Code). Empty for other ids.
- `ThemeFileNames(agent)`: a new slice `leash-dark.json`, `leash-light.json`
  for Claude Code; empty otherwise.
- `ThemesDir(adapter, home)`: `<adapter.GlobalConfigDir(home)>/themes`.
- `StatusLineSupported(agent)`: true only for `claude-code`.
- `StatusLineScriptPath(adapter, home)`:
  `<adapter.GlobalConfigDir(home)>/lsh-statusline.sh`.

### 3.5 `InstallNativeAgents(home, adapter, opts)`

Ownership rule: a file is **owned** when it exists, the ledger has an entry
for its name, and the SHA-256 of its current bytes equals that entry. Only
owned or absent files are written. Identical bytes without a ledger entry are
**not** owned.

Order of work:

1. Runtime not in the manifest → `unsupported native agent runtime: <agent>`,
   zero result. `adapter.SubAgentsDir(home)` empty →
   `empty native agents directory`. Nothing is created in either case.
2. Render every manifest agent (3.3) before touching the disk; a render error
   returns with nothing written.
3. `MkdirAll` the agents directory with `0755`.
4. Start a mutation journal rooted at the agents directory and capture the
   ledger file first.
5. Read the ledger through `managedownership.Read` with the allowed names =
   manifest names + retired names. A missing ledger is an empty one. Any
   validation error is returned as is, before any agent is examined, and no
   file changes.
6. For each manifest name in order: validate the path with the journal (a
   symlink is refused), capture it, probe it (must be absent or a regular
   file). An existing file that is not owned is appended to `Skipped`. An
   error here returns immediately with the `Skipped` gathered so far and no
   file changed (nothing has been written yet).
7. For each manifest name in order, skipping the not-owned ones:
   - write the rendering with mode `0644` through the journal when the file
     is absent or differs; that sets `Changed` and appends the path to
     `Files`;
   - read the file back; it must equal the rendering
     (`native agent changed after write: <path>` otherwise);
   - record the SHA-256 of the bytes on disk in the ledger when it differs
     from the entry.
8. For each retired name that has a ledger entry (others are ignored, even
   when a file of that name exists): validate, capture and probe the file; if
   it exists and still matches its entry, remove it (sets `Changed`, appends
   the path to `Files`); an edited copy is kept. The entry is deleted from
   the ledger either way.
9. Ledger write-back, only when step 7 or 8 changed an entry:
   - no entries left and the ledger file existed → remove the ledger file;
   - otherwise write it (section 4.1) with mode `0644`.
   Either sets `Changed` and appends the ledger path to `Files`. A ledger is
   never created when nothing is owned (every agent skipped, no ledger).
10. Unless `opts.SkipThemes`, run `InstallThemes` (3.6) and merge its
    `Changed` and `Files`.

`Files` order: written agents in manifest order, removed retired agents in
retired order, the ledger, then theme files. `Skipped` holds full paths in
manifest order.

**Failure after step 6** (steps 7–10): everything this call wrote or removed
is restored from the journal, and the result is
`InstallResult{Skipped: <as gathered>}` with the error. A theme failure in
step 10 therefore also undoes the agents and the ledger written in the same
call (theme files written before the failure are restored by the theme
installer's own journal).

Idempotence: a second call with the same options changes nothing and returns
`Changed == false`, empty `Files`, and the same `Skipped`.

The installer never removes or rewrites any other file in the agents
directory.

### 3.6 `InstallThemes(home, adapter)`

1. No theme names for the runtime → zero result, nothing created.
2. Read every embedded theme (`claude/themes/<name>`) first;
   `read theme <name>: <cause>` on failure.
3. `MkdirAll` the themes directory with `0755` (`create themes directory: ...`).
4. For each name in order: validate (symlink refused), capture, probe. When
   the file is absent or differs from the embedded content, write it with
   mode `0644`; `Changed` and `Files` follow.

A validation, capture or probe error returns a zero result **without**
restoring files already written in this call; a write error restores them.
There is no ownership record for themes: an edited theme file is overwritten.
Other files in the directory are left alone. The `theme` key of
`settings.json` is never written.

### 3.7 `InstallStatusLine(home, adapter)`

1. Runtime other than Claude Code → zero result, nil error, nothing created.
2. Read the embedded script `claude/statusline/lsh-statusline.sh`.
3. `MkdirAll` `adapter.GlobalConfigDir(home)` with `0755`.
4. Journal rooted at that directory. Validate and capture the script path,
   then the settings path; an error here returns a zero result with nothing
   changed (a symlinked `settings.json` is refused; a directory in either
   place fails the capture as `capture <path>: <cause>`).
5. Script: when absent or different, write it with mode `0755`; `Changed`,
   `Files` gets the script path.
6. Settings: read the current bytes (absent = empty). If the document already
   holds the owned value — `statusLine` is an object with **exactly** the two
   members `type: "command"` and `command: StatusLineCommand` — stop here.
7. Otherwise set `statusLine` to exactly that object, **replacing** whatever
   was there (a foreign command, an object with extra members, a string), by
   merging the overlay `{"statusLine": {"__replace__": {...}}}` with
   `filemerge.MergeJSONCObjects`. Comments and every other member are kept.
   Write with the existing file's mode, or `0644` for a new file. `Changed`,
   `Files` gets the settings path.

A failure in steps 5–7 restores the journal (so a script written in step 5 is
removed again when the settings cannot be parsed) and returns a zero result.

A new `settings.json` is exactly:

```json
{
  "statusLine": {
    "command": "bash ~/.claude/lsh-statusline.sh",
    "type": "command"
  }
}
```

`Files` order: script, then settings. Idempotent.

### 3.8 `RemoveStatusLineSetting(raw)`

Pure function on the bytes of a settings document; returns
`(document, removed, error)`.

| Input | Result |
|---|---|
| not a JSON(C) object | `(raw, false, <parse error>)` |
| empty input, no `statusLine`, `statusLine` not an object, or its `command` is not exactly `StatusLineCommand` | `(raw, false, nil)` |
| `statusLine` is an object whose `command` is `StatusLineCommand` (any `type`, any extra members) | the document with the whole `statusLine` member removed, `true`, nil |
| as above, but a member of it is spelled with escapes or the object holds comments | `(raw, false, <refusal error from section 2>)` |

Removal goes through
`filemerge.RemoveJSONCMembers(raw, ["statusLine"], <member names>, true)`:
each member of the object is removed and the emptied `statusLine` is dropped;
formatting, comments and other members of the document are preserved
(`{"statusLine":{...},"a":1}` → `{"a":1}`). When that helper reports members
it could not remove, nothing is removed and the refusal lists them.

Note the asymmetry with 3.7: install treats an object with extra members as
foreign and replaces it; removal treats it as owned and deletes it whole.

## 4. Assets and file formats

### 4.1 Ownership ledger

`<agents dir>/.lsh-native-agent-ownership.json`: two-space indented JSON,
keys of `files` sorted, one trailing newline. `version` is
`managedownership.Version` (1). Hashes are lowercase hex SHA-256 of the file
bytes as installed.

```json
{
  "version": 1,
  "files": {
    "lsh-explore.md": "99a770d0b6370a8e80a5022a0b6f7e63f459c3c959cf87048c0316f981807e49",
    "lsh-work.md": "99f4b33875707df5ac7e3848a51317ba057034191f97ced2462db6752af2ee21"
  }
}
```

Reading rules (version, `files` present, allowed names, hash shape) belong to
`internal/managedownership` (`docs/specs/go/managedownership.md`).

### 4.2 Embedded assets read (through `internal/assets`)

| Path | Use |
|---|---|
| `skills/_shared/review-ledger-contract.md` | contract base; must contain `{{LSH_RUNTIME_AGENT_ID}}` and the `### Continue after a stop reason code` block |
| `claude/agents/<name>` for each manifest name | agent templates with `{{CLAUDE_MODEL}}`, `{{CLAUDE_EFFORT_FRONTMATTER}}` (alone on a line), `{{ENGRAM_TOOL_PREFIX}}<tool>` |
| `generic/agent-language-contract.md` | managed section body |
| `generic/remote-authorization-contract.md` | read by `agentguidance.InjectRemoteAuthorization` |
| `claude/themes/leash-dark.json`, `leash-light.json` | copied verbatim |
| `claude/statusline/lsh-statusline.sh` | copied verbatim |

## 5. Tests and file placement

Existing tests: 14 files, mixed internal and external packages (see the
names in section 2). They include wording checks on the contract asset and
the concurrent group, and digest pins on rendering.

Added: `reviewassets_contract_test.go` (external package `reviewassets_test`,
23 tests). It asserts structure (paths, modes, markers, ledger bytes, result
ordering, error strings), not prompt sentences.

### Not pinned by a test

- The two `ReviewContractFor` split errors: the contract comes from an
  embedded asset and there is no seam to feed another one.
- `read native agent`, `read theme`, `read status line script` for a missing
  embedded asset.
- Failures in the middle of the write phase (`write native agent`,
  `read installed agent`, `native agent changed after write`,
  `remove retired native agent`, `remove ownership ledger`,
  `write ownership ledger`, `write theme`, `write status line script`,
  `write settings`): they need a filesystem fault after validation passed.
  Rollback is pinned through the theme-directory and unparsable-settings
  failures instead.
- The combined error text when a rollback itself fails.
- The `\r\n` variant of the effort-line removal (no asset uses it).
- An effort level that is set but not allowed for the model: every valid
  model allows every valid level today, and invalid assignments are replaced
  by the built-in row before this package sees them.

## 6. Defects and oddities (pinned as-is)

1. **Install and removal disagree on what "owned" means for `statusLine`**
   (3.8): an object with the lsh command plus extra user members is replaced
   on install and deleted whole on uninstall.
2. **Theme files have no ownership record**: user edits to
   `leash-dark.json` / `leash-light.json` are overwritten on every install.
3. **`InstallThemes` does not roll back on a validate/capture/probe error**
   for a later theme: a theme written earlier in the same call stays.
4. **`InstallNativeAgents` returns a zero result for validation errors
   before step 6 but keeps `Skipped` for later ones**, so callers see skips
   only on some failures.
5. **A retired file that exists without a ledger entry is never removed**,
   and an edited retired file loses its ledger entry, after which it is an
   ordinary user file.
6. **Agents the user deleted are written again** on the next run (absent
   files are always installed).
7. **`InjectCodeGraphToolGrant` does not require an opening frontmatter
   fence** and only looks at the first `tools:` line.
8. **Probe errors for themes, the script and settings say "native agent"**
   (`native agent is not a regular file: <path>`), because one probe serves
   all four.
9. **The concurrent reviewer group is prose held in Go**, while the rest of
   the contract is an asset.
10. **`NativeAgentManifest` is an exported mutable map**; nothing copies it
    on read.
11. **The model placeholders survive** when the adapter is wrapped so that
    its `ClaudeModelID` method is hidden.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/components/reviewassets/concurrent_group_test.go` | deleted; covered by `internal/components/reviewassets/reviewassets_contract_test.go` |
