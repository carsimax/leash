# Package `internal/components/uninstall` — behavior specification

Import path: `github.com/gentleman-programming/gentle-ai/v5/internal/components/uninstall`

Source files today: `service.go`, `cleaners.go`. Package name `uninstall`
(importers alias it `componentuninstall`).

## 1. Purpose

Removes what lsh installed into an agent's configuration, and nothing else.
A call

1. validates the request and builds a list of file operations for the chosen
   agents and components;
2. takes a backup snapshot of every file it may touch, before touching any;
3. applies the operations (rewrite a file without its managed parts, remove a
   managed file, remove a managed directory tree, remove a directory if it is
   empty), continuing past failures;
4. for a full removal, drops the agents from the install state;
5. reports what changed, what was removed, and what the user has to do by
   hand.

User-authored content next to managed content is preserved. Only Claude Code
is supported; the rules give the Claude paths.

Dependencies:

| Package | Used for |
|---|---|
| `internal/agents`, `internal/agents/claude` | registry (`NewDefaultRegistry`, `Registry.Get`), adapter paths, `claude.RulePath`, `claude.UserConfigPath`, rule names |
| `internal/assets` | the embedded `skills` directory (names of the managed skill directories) |
| `internal/backup` | `NewSnapshotter`, `Manifest`, `WriteManifest`, `ManifestFilename`, `BackupSourceUninstall` |
| `internal/components/agentguidance` | `ClaudeGlobalRuleNames`, `ClaudeGlobalSkillNames`, `ClaudeGlobalModulePaths`, `RetireClaudeGlobalModules`, `Result` |
| `internal/components/filemerge` | atomic writes, JSONC member removal, Markdown section removal |
| `internal/components/reviewassets` | `ThemesDir`, `ThemeFileNames`, `StatusLineScriptPath`, `RemoveStatusLineSetting` |
| `internal/components/skills` | `SharedReferencePaths`, `RetiredSharedReferencePaths` |
| `internal/model` | agent, component and Engram-scope identifiers |
| `internal/state`, `internal/statecoord` | `state.Path`, `Read`, `Write`; `statecoord.WithLock` |

### Importers and the identifiers they use

| Importer | Identifiers |
|---|---|
| `internal/app/app.go` | `Result`, `PartialUninstall`, `PartialUninstallWithEngramScopeSelection`, `CompleteUninstall` |
| `internal/cli/uninstall.go` (+ tests) | `Result`, `PartialUninstall`, `PartialUninstallWithEngramScopeSelection`, `CompleteUninstall` |
| `internal/tui/model.go`, `internal/tui/screens/uninstall.go` (+ tests) | `Result` and its fields |

Callers read every `Result` field. No importer uses `Service`, `Manager` or
`Snapshotter` directly.

## 2. Exported API

```go
type Manager interface {
	PartialUninstall(agentIDs []model.AgentID, componentIDs []model.ComponentID) (Result, error)
	CompleteUninstall() (Result, error)
}

type Snapshotter interface {
	Create(snapshotDir string, paths []string) (backup.Manifest, error)
}

type Result struct {
	Manifest               backup.Manifest
	BackupPath             string
	RestoreRoots           []string
	ChangedFiles           []string
	RemovedFiles           []string
	RemovedDirectories     []string
	ManualActions          []string
	AgentsRemovedFromState []model.AgentID
	FailedAgents           []model.AgentID
}

type Service struct{ /* unexported */ }

func NewService(homeDir, workspaceDir, appVersion string) (*Service, error)

func (s *Service) PartialUninstall(agentIDs []model.AgentID, componentIDs []model.ComponentID) (Result, error)
func (s *Service) PartialUninstallWithEngramScope(agentIDs []model.AgentID, componentIDs []model.ComponentID, engramScope model.EngramUninstallScope) (Result, error)
func (s *Service) SetEngramUninstallScope(scope model.EngramUninstallScope)
func (s *Service) CompleteUninstall() (Result, error)

func PartialUninstall(homeDir, workspaceDir, appVersion string, agentIDs []string, componentIDs []string) (Result, error)
func PartialUninstallWithEngramScopeSelection(homeDir, workspaceDir, appVersion string, agentIDs []string, componentIDs []string, engramScope model.EngramUninstallScope) (Result, error)
func CompleteUninstall(homeDir, workspaceDir, appVersion string) (Result, error)
```

`*Service` satisfies `Manager`. No exported variables, constants or error
values.

- `NewService` builds the default agent registry (failure →
  `create adapter registry: <cause>`), creates `<homeDir>/.lsh/backups` with
  mode `0755` (failure → `create backup root "<path>": <cause>`), and returns
  a service using `backup.NewSnapshotter()`, the real clock and the global
  Engram scope. It does not validate the directories otherwise.
- The package-level functions build a service with `NewService`, convert the
  string IDs to typed IDs verbatim, and call the matching method. A
  `NewService` error is returned with the zero `Result`.
- `PartialUninstallWithEngramScopeSelection` / `PartialUninstallWithEngramScope`
  set the scope for that one call; the scope is back to global when the call
  returns. `SetEngramUninstallScope` sets it for the next call (which then
  resets it as well).

### Unexported identifiers the package's own tests use (must exist, same shape)

| Identifier | Shape | Contract |
|---|---|---|
| `Service` fields `homeDir`, `workspaceDir` | `string` | read by tests |
| `Service.snapshotter` | `Snapshotter` | **assigned by tests** to a recorder or a failing stub |
| `Service.now` | `func() time.Time` | **assigned by tests**; names the snapshot directory |
| `Service.registry` | `*agents.Registry` | read by tests (`svc.registry.Get(...)`) |
| `plan` | `struct{ backupTargets []string; operations []operation }` | built by `buildPlan`, consumed by `executePlan` |
| `operation` | `struct{ typeID opType; path string; agents []model.AgentID; apply func(path string) (changed, removed bool, err error); report bool; notes []string }` | one file operation; `report == false` hides a successful operation from the result lists; `notes` become manual actions when the operation leaves its target in place |
| `opType`, `opRewriteFile` | `type opType int`; first constant of four, in order: rewrite file, remove file, remove tree, remove directory if empty | tests name only `opRewriteFile` |
| `fullAgentRemovalComponents` | `[]model.ComponentID` | `persona`, `engram`, `permissions`, `skills`, in that order |
| `maxManagedFileSize` | constant `16 << 20` | size limit of `readManagedFile` |
| `jsonPath` | `type jsonPath []string` | a member path such as `{"mcpServers", "engram"}` |
| `(*Service).buildPlan` | `func(agentIDs []model.AgentID, componentIDs []model.ComponentID) (plan, error)` | 3.1–3.3 |
| `(*Service).componentOperations` | `func(adapter agents.Adapter, componentID model.ComponentID) ([]operation, []string, error)` | operations and backup targets of one component (3.3) |
| `(*Service).executePlan` | `func(p plan, agentsToRemove []model.AgentID) (Result, error)` | 3.4 |
| `(*Service).skillDirOperations` | `func(skillDir string) ([]operation, []string, error)` | 3.3, skills |
| `readManagedFile` | `func(path string) ([]byte, error)` | missing file → `(nil, nil)`; symlink → `refusing to read symlink "<path>"`; larger than the limit → `file "<path>" exceeds max managed size 16777216 bytes`; other failures → `stat file "<path>": …`, `open file "<path>": …`, `read file "<path>": …` |
| `removeDirIfEmpty` | `func(path string) operation` | a remove-if-empty operation for `path` |
| `removeJSONPaths` | `func(raw []byte, paths ...jsonPath) ([]byte, bool, error)` | generic JSON cleaner of 3.5 |
| `normalizeJSON` | `func(raw []byte) []byte` | strips comments and trailing commas so the bytes parse as JSON; must not panic on any input (a fuzz test feeds it arbitrary bytes) |
| `unmarshalJSONObject` | `func(raw []byte) (map[string]any, error)` | numbers decode as `json.Number`; errors `unmarshal json object: <cause>` and, for extra data after the object, one containing `unexpected trailing JSON payload` |
| `removeMarkdownSections` | `func(content string, ids ...string) (string, bool)` | removes `<!-- lsh:<id> -->` … `<!-- /lsh:<id> -->` blocks |
| `removeManagedPersonaPreamble` | `func(content string) (string, bool)` | 3.3, persona |
| `reportClaudeModuleRetirement` | `func(result *Result, paths []string, retired agentguidance.Result, err error) error` | folds a module-retirement outcome into the result (3.3, full removal) |
| `restoreRootsForPlan` | `func(homeDir, workspaceDir string, targets []string) []string` | 3.4 |
| `updateStateAfterUninstall` | `func(homeDir string, toRemove []model.AgentID) ([]model.AgentID, error)` | 3.6 |

### Names already declared by test files (do not reuse in non-test code)

Internal test package `uninstall`: `TestMain` (calls `testenv.Isolate()`),
`writeBatchFile`, `claudeModuleUserText`, `recordingSnapshotter`,
`claudeModuleUninstallFixture`, `readTestFile`, `pilotPaths`,
`redirectedAppDataFixture`, `writeRestoreRootsFile`, `readRestoreRootsFile`,
`applyClaudeSettingsRewrite`, `stubSnapshotter`, `mustReadServiceFile`,
`readJSONFileForTest`, `applyEngramUninstallForTest`, `withoutComponent`,
`seedRules`, `newRulesService`, `FuzzNormalizeJSON_NoPanic` and every `Test…`
name. External test package `uninstall_test` (the contract tests): names
starting with `contract` or `TestContract`.

## 3. Behavior

### 3.1 Request validation

Checked in this order; each failure returns the zero `Result` and leaves the
disk untouched (no snapshot either):

1. A component ID that names a retired component →
   `component "<id>" is retired and cannot be uninstalled; existing files and settings were preserved`
   (e.g. `sdd`). This wins over every other error.
2. No agent → `partial uninstall requires at least one agent`.
3. An agent the registry does not know → `unsupported agent "<id>"`.
4. A component outside the four of 3.3 →
   `plan uninstall for "<agent>"/"<component>": unsupported component ID "<component>"`
   (e.g. `themes`).
5. A backup target that cannot be made absolute →
   `expand backup target "<path>": <cause>`.

An empty component list means all four components. `CompleteUninstall` is a
partial uninstall of every supported agent with all four components, with two
differences listed in 3.4.

The order of agents and components in the request does not affect the
outcome (operations are sorted, 3.4), and repeating an entry adds nothing to
the result lists.

### 3.2 Paths (Claude Code)

| Name | Path |
|---|---|
| settings | `<home>/.claude/settings.json` |
| prompt | `<home>/.claude/CLAUDE.md` |
| registry | `<home>/.claude.json` |
| rules | `<home>/.claude/rules/lsh-*.md` |
| skills | `<home>/.claude/skills` |
| output styles | `<home>/.claude/output-styles` |
| themes | `<home>/.claude/themes` |
| status line script | `<home>/.claude/lsh-statusline.sh` |
| install state | `state.Path(home)` — `<home>/.lsh/state.json`, or under `LSH_HOME` |
| backups | `<home>/.lsh/backups` — **always under the home argument** |

### 3.3 What each component removes

**persona**

- prompt: the `<!-- lsh:persona -->` block, and a *managed preamble* — text
  from the start of the file up to the first `<!-- lsh:` marker that carries
  the fingerprint of an lsh persona: either all three of `## Personality`,
  `Senior Architect`, `## Rules`, or both `name: lsh Persona` and
  `description: Teaching-oriented persona`. Text without the fingerprint, and
  any text when the file has no `<!-- lsh:` marker, is kept.
- settings: the top-level `outputStyle` member.
- rule `lsh-commits.md`: removed.
- output styles directory: removed **only if empty**.

**engram** — depends on the scope:

- *global* (default, and any scope value other than project):
  - registry: member `mcpServers.engram` removed; parent objects that become
    empty are removed too; the file itself is never deleted (a file that held
    only that entry becomes `{}` plus a newline). Line endings and file mode
    are kept.
  - prompt: the `<!-- lsh:engram-protocol -->` block.
  - rule `lsh-engram.md`: removed.
- *project*: only the directory tree `<workspace>/.engram`. A blank workspace
  → nothing at all. Nothing under home is touched.

**permissions** — settings: the top-level `permissions` member.

**skills** — under the skills directory:

- every directory named like a top-level entry of the embedded `skills`
  asset directory, except names starting with `sdd-` and `_shared` (tree
  removal);
- the shared reference files (`skills.SharedReferencePaths`) and the retired
  one (`_shared/provider-defect-report.md`) (file removal);
- `_shared`, then the skills directory itself, each only if empty.

Reading the embedded directory can fail with `read embedded skills: <cause>`.

**Full removal** — when the request covers all four components, these are
added:

- *Hooks.* In settings, under `hooks`, for the events `UserPromptSubmit`,
  `SessionStart`, `Stop`, `SubagentStop`, `PreToolUse`, `PostToolUse` and
  `SessionEnd`: every hook entry whose `command` is exactly one of the lsh
  commands — the two skill-registry refresh commands, `lsh review stop-hook
  --agent claude-code`, `lsh guard pre-tool`, `lsh guard post-tool`,
  `lsh guard prompt`, `lsh session start`, `lsh session end` (the same
  strings `internal/components/agenthooks` installs) — is removed. A group
  whose `hooks` array becomes empty is dropped, an event whose array becomes
  empty is dropped, and `hooks` itself when it becomes empty. Other hooks,
  comments and formatting are preserved. If a managed command is present but
  cannot be removed textually (written with string escapes, or with comments
  inside the entry), the operation fails with
  `clean skill-registry hook "<path>": refuse to remove hooks [<events>] spelled with escapes or holding comments; remove the lsh hooks yourself`
  and the file is unchanged.
- *Status line.* The script file is removed; the `statusLine` member of
  settings is removed only when its `command` is exactly
  `bash ~/.claude/lsh-statusline.sh`.
- *Themes.* `leash-dark.json` and `leash-light.json` in the themes directory;
  then the directory if empty.
- *CodeGraph guidance.* Rule `lsh-codegraph.md`; prompt block
  `<!-- lsh:codegraph-guidance -->`.
- *Orchestrator.* Rules `lsh-orchestrator.md`, `lsh-odd.md`, `lsh-safety.md`
  (`agentguidance.ClaudeGlobalRuleNames`); the skill directories named by
  `agentguidance.ClaudeGlobalSkillNames`; the rules directory if empty.
- *Module retirement.* `agentguidance.RetireClaudeGlobalModules(home)` is
  called for the module pilot's files (`ClaudeGlobalModulePaths`); with no
  pilot ledger it does nothing. Its outcome is folded into the result:
  retired files are reported as removed; a module that was edited or is not
  owned by lsh is kept and produces
  `Remove manually if no longer needed: <path> (orchestrator module modified or not owned by lsh, kept)`;
  a failed retirement whose rollback did not finish produces
  `Inspect <paths> before rerunning the uninstall: the failed Claude orchestrator module retirement did not finish its rollback, so they may be partially changed`
  and an error.

A partial request (fewer than four components) removes none of the full
removal items, and leaves the install state alone.

### 3.4 Execution

1. **Snapshot.** Directory `<home>/.lsh/backups/<stamp>`, where `<stamp>` is
   the service clock in UTC formatted `20060102150405.000000000`. The
   snapshotter receives the sorted, de-duplicated, absolute backup targets:
   every file an operation may rewrite or remove, plus the install state
   file — always, also when nothing ends up changing. Failure →
   `create uninstall snapshot: <cause>` with the zero `Result`; nothing has
   been changed. The manifest is then completed (`Source` =
   `backup.BackupSourceUninstall`, `Description` = `pre-uninstall snapshot`,
   `CreatedByVersion` = the app version) and rewritten as
   `<snapshot dir>/<backup.ManifestFilename>`; failure →
   `write uninstall manifest metadata: <cause>`.
   `Result.Manifest` and `Result.BackupPath` (the snapshot directory) are set.
2. **Restore roots.** `[home]`, plus the workspace when some backup target is
   lexically inside it and it differs from home.
3. **Operations**, in this order: all rewrites (path ascending), all file
   removals (ascending), all tree removals (ascending), all remove-if-empty
   (path **descending**, so children go before parents). Several rewrites of
   one file are applied as one read–modify–write chain. Every operation is
   attempted even after an earlier one failed.
4. **Result lists.** A rewrite that changed the file → `ChangedFiles`; a
   removed file → `RemovedFiles`; a removed tree or empty directory →
   `RemovedDirectories`. All lists are sorted and de-duplicated; an empty list
   is `nil`. A missing target is a silent no-op. A directory that is not empty
   stays and yields
   `Remove manually if no longer needed: <dir> (directory still contains non-managed files)`.
5. **Failures.** For each failed operation, its agents are added to
   `FailedAgents` and one manual action is recorded:
   ``Uninstall did not complete for <agents> at <path>: <error>. Those agents are still recorded in <state path>. Resolve the file, then rerun `lsh uninstall --agent <agent> --yes`.``
   The returned error joins all operation errors; the `Result` is still
   complete.
6. **State** (3.6), only for a full removal, and only for agents that did not
   fail.
7. `CompleteUninstall`, on success only, appends after sorting:
   `To completely remove lsh from your system, delete the executable (e.g., rm -f $(which lsh))`.

Running the same uninstall twice succeeds; the second run changes nothing but
still takes a snapshot.

### 3.5 File rewriting rules

- **Markdown** (prompt): blocks are removed with their markers; if the
  remaining text is blank the file is **removed** (and reported in
  `ChangedFiles`), otherwise it is written atomically with its mode kept.
  A file without managed content is not rewritten.
- **Generic JSON cleaner** (`outputStyle`, `permissions`, registry entry):
  the document is parsed leniently (comments and trailing commas accepted),
  the members removed, and — only when something was removed — re-encoded
  with two-space indentation, keys sorted, numbers unchanged, a trailing
  newline. For settings, a document that ends up as an empty object is
  removed instead; the registry file is kept as `{}`. Parse failure →
  `clean json file "<path>": unmarshal json object: <cause>`; the file is
  unchanged. Read failure → `read json file "<path>": <cause>`.
- **Hook cleaner**: textual, comments and layout kept; if the document is
  strict JSON and ends up an empty object, the file is removed. Read failure
  → `read skill-registry hook config "<path>": <cause>`.
- **Status line cleaner**: textual; never removes the file. Errors
  `read settings "<path>": <cause>`, `clean statusLine "<path>": <cause>`.
- Symlinks are never read through
  (`… refusing to read symlink "<path>"`), and files above 16 MiB are refused.
- Removal errors: `remove file "<path>": …`,
  `remove directory tree "<path>": …`, `remove empty directory "<path>": …`,
  `read file "<path>": …`.

### 3.6 Install state

`updateStateAfterUninstall(home, toRemove)` runs under
`statecoord.WithLock(home, …)`: read the state (missing file → nothing to do;
failure → `read install state: <cause>`), remove the given agents from
`installed_agents` keeping the order of the rest and every other field, write
it back when something was removed (failure → `write install state: <cause>`),
and return the agents actually removed. `Result.AgentsRemovedFromState` is
that list.

## 4. Formats

Managed Markdown block:

```
<!-- lsh:engram-protocol -->
…managed text…
<!-- /lsh:engram-protocol -->
```

IDs used here: `persona`, `engram-protocol`, `codegraph-guidance`.

Registry entry removed by the engram component:

```json
{ "mcpServers": { "engram": { "command": "engram", "args": ["mcp", "--tools=agent"] } } }
```

Settings hook entry removed by a full removal:

```json
{ "hooks": { "Stop": [ { "hooks": [ { "type": "command", "command": "lsh review stop-hook --agent claude-code" } ] } ] } }
```

## 5. Tests and file placement

Existing internal tests: the `*_test.go` files in the package (service,
cleaners, restore roots, rules, Claude modules, fuzz).

Added: `uninstall_contract_test.go` (external package `uninstall_test`, 26
tests), driving only `PartialUninstall`,
`PartialUninstallWithEngramScopeSelection`, `CompleteUninstall` and
`NewService`.

### Not pinned by a test

- Module retirement outcomes (kept/failed modules): produced by
  `agentguidance`; the contract tests only cover the no-ledger case.
- The 16 MiB limit (fixture size) and I/O failures other than symlinks and
  malformed JSON.
- A snapshot failure through the public API (needs an unwritable backup
  root, which does not fail for root; the internal tests cover it through
  `Service.snapshotter`).
- `expand backup target …` (cannot be provoked with absolute inputs).

## 6. Defects and oddities (pinned as-is)

1. **The output style file is not removed.** The persona component removes
   the output-styles directory only when empty, so the installed style file
   stays and the user gets the "remove manually" note.
2. **The backup root ignores `LSH_HOME`** while the install state honors it.
3. **A snapshot is taken on every call**, also when nothing is installed.
4. **Files removed by a rewrite are listed in `ChangedFiles`**, not in
   `RemovedFiles`.
5. **The generic JSON cleaner reformats the whole file**: comments are lost,
   keys are sorted, and `<`, `>`, `&` in strings come back as six-character
   unicode escapes.
6. **The status line cleaner never removes an emptied settings file**: a
   settings file holding only the managed `statusLine` ends as `{`, newline,
   `}`, newline.
7. **A hook group left with no hooks is dropped**, including its `matcher`.
8. **CRLF prompt files get doubled carriage returns** when a block is removed
   (`mine\r\r\n\r\r\n\r\r\nafter\r\r\n`).
9. **The registry file is never deleted**, unlike settings and the prompt.
10. **A failed `CompleteUninstall` returns before adding the executable
    hint.**
11. **An unknown Engram scope value behaves as global**, and the scope set by
    `SetEngramUninstallScope` lasts for one call.
12. **The hook command strings are duplicated** from
    `internal/components/agenthooks`; a change there must be mirrored here.
