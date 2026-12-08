# Package `internal/agents/claude` — behavior specification

Import path: `github.com/gentleman-programming/gentle-ai/v5/internal/agents/claude`
(package name `claude`)

Related specifications: `agents.md` (the `Adapter` interface this package
implements), `capabilitymanifest.md`, `installcmd.md`, `filemerge.md` (the
write, merge and marker helpers used here), `model.md`.

## 1. Purpose

The single place that knows where Claude Code keeps its user configuration
and how lsh writes into it:

1. every path under the Claude config root (`<home>/.claude`) and the path of
   the user config file next to it (`<home>/.claude.json`);
2. the adapter type that answers the `agents.Adapter` questions for Claude
   Code (identity, detection, install command, strategies, capabilities);
3. three file helpers for lsh-owned rule files (`<home>/.claude/rules/*.md`):
   render, write, remove;
4. a helper that removes named lsh marker sections from `CLAUDE.md`;
5. a guarded merge into `<home>/.claude.json`, the file that also carries the
   user's Claude Code login session.

A wrong path here writes user configuration to the wrong place. **Every path
is a pure function of the `homeDir` argument.** The package reads no
environment variable (`CLAUDE_CONFIG_DIR`, `XDG_CONFIG_HOME`, `HOME`,
`LSH_HOME` are all ignored), has no notion of scope (there is no workspace or
project variant: everything is user scope), never expands `~`, never resolves
symbolic links and never makes a path absolute.

Imports: standard library (`bytes`, `context`, `fmt`, `os`, `os/exec`,
`path/filepath`), `internal/agents/capabilitymanifest`,
`internal/components/filemerge`, `internal/installcmd`, `internal/model`,
`internal/system`. It must **not** import `internal/agents` (that package
imports this one).

### Importers and the identifiers they use

| Importer | Production code | Test code |
|---|---|---|
| `internal/agents` | `NewAdapter` | `Adapter` (as `agents.Adapter`) |
| `internal/cli` | zero-value `Adapter` literal (`(&claude.Adapter{}).SkillsDir(home)`), `RemoveRule`, `RulePath`, `RuleEngram`, `RuleCodeGraph`, `RuleCommits`, `UserConfigPath` | `LookPathOverride` (assigned), `NewAdapter`, `RulePath`, `RulesDir`, `RuleEngram`, `RuleCodeGraph`, `RuleCommits`, `RuleSafety` |
| `internal/components/agentguidance` | zero-value `Adapter` literal (`SkillsDir`), `WriteRule`, `RulePath`, `RemovePromptSections`, `RuleOrchestrator`, `RuleODD`, `RuleSafety` | — |
| `internal/components/communitytool` | `WriteRule`, `RemoveRule`, `RulePath`, `RuleCodeGraph` | — |
| `internal/components/engram` | `MergeUserConfig`, `UserConfigPath`, `WriteRule`, `RemoveRule`, `RulePath`, `RuleEngram`, `RemovePromptSections` | zero-value `Adapter` literal (`SystemPromptFile`), `NewAdapter`, `RulePath`, `RuleEngram`, `UserConfigPath` |
| `internal/components/persona` | `WriteRule`, `RemovePromptSections`, `RuleCommits` | `NewAdapter`, `RulePath`, `RuleCommits` |
| `internal/components/uninstall` | `NewAdapter`, `RulePath`, `RulesDir`, `UserConfigPath`, `RuleEngram`, `RuleCodeGraph`, `RuleCommits` | same |
| `internal/update/upgrade` | `UserConfigPath` | `NewAdapter` |
| `internal/components`, `.../permissions`, `.../skills` (tests only) | — | `NewAdapter`, `RulePath`, `RuleEngram`, `RuleCommits`, `UserConfigPath` |

Usage volume: `RulePath` about 73 references, `RuleEngram` 44,
`RuleCodeGraph` 24, `UserConfigPath` 22, `RuleCommits` 22, `NewAdapter` 11,
`RulesDir` 7, `RuleSafety` 5, `WriteRule` 4, the rest three or fewer.

Three consequences for a rewrite:

- **The zero value `&claude.Adapter{}` is used in production** for path
  methods. Every method except `Detect` must work on the zero value.
- `internal/components/reviewassets` asserts adapters against its own
  interface with the method `ClaudeModelID(model.ClaudeModelAlias) string`;
  `*Adapter` must keep that method.
- `internal/agents` asserts `*Adapter` against
  `CapabilityManifestProvider` (`CapabilityManifest()`), and its registry
  rejects the adapter if any `Supports*` answer disagrees with the manifest.

## 2. Exported API

```go
var LookPathOverride = exec.LookPath // type func(file string) (string, error)

const (
	RuleEngram       = "lsh-engram.md"
	RuleCodeGraph    = "lsh-codegraph.md"
	RuleCommits      = "lsh-commits.md"
	RuleOrchestrator = "lsh-orchestrator.md"
	RuleODD          = "lsh-odd.md"
	RuleSafety       = "lsh-safety.md"
) // untyped string constants

func ConfigPath(homeDir string) string
func UserConfigPath(homeDir string) string
func RulesDir(homeDir string) string
func RulePath(homeDir, name string) string
func RuleBody(content string) []byte
func WriteRule(homeDir, name, content string) (filemerge.WriteResult, string, error)
func RemoveRule(homeDir, name string) (changed bool, err error)
func RemovePromptSections(homeDir string, sectionIDs ...string) (changed bool, path string, err error)
func MergeUserConfig(homeDir string, overlayJSON []byte) (filemerge.WriteResult, string, error)

type Adapter struct { /* unexported fields only */ }
func NewAdapter() *Adapter

// All methods have pointer receivers.
func (a *Adapter) Agent() model.AgentID
func (a *Adapter) Tier() model.SupportTier
func (a *Adapter) Detect(ctx context.Context, homeDir string) (bool, string, string, bool, error)
func (a *Adapter) CapabilityManifest() capabilitymanifest.AgentCapabilityManifest
func (a *Adapter) InstallCommand(profile system.PlatformProfile) ([][]string, error)
func (a *Adapter) GlobalConfigDir(homeDir string) string
func (a *Adapter) SystemPromptDir(homeDir string) string
func (a *Adapter) SystemPromptFile(homeDir string) string
func (a *Adapter) SkillsDir(homeDir string) string
func (a *Adapter) SettingsPath(homeDir string) string
func (a *Adapter) RulesDir(homeDir string) string
func (a *Adapter) SystemPromptStrategy() model.SystemPromptStrategy
func (a *Adapter) MCPStrategy() model.MCPStrategy
func (a *Adapter) MCPConfigPath(homeDir string, serverName string) string
func (a *Adapter) SupportsOutputStyles() bool
func (a *Adapter) OutputStyleDir(homeDir string) string
func (a *Adapter) SupportsSlashCommands() bool
func (a *Adapter) CommandsDir(homeDir string) string
func (a *Adapter) SupportsSubAgents() bool
func (a *Adapter) SubAgentsDir(homeDir string) string
func (a *Adapter) EmbeddedSubAgentsDir() string
func (a *Adapter) SupportsSkills() bool
func (a *Adapter) SupportsSystemPrompt() bool
func (a *Adapter) SupportsMCP() bool
func (a *Adapter) ClaudeModelID(alias model.ClaudeModelAlias) string
```

Exported identifiers: 43 (1 variable, 6 constants, 1 type, 10 functions,
25 methods). `*Adapter` must satisfy `agents.Adapter` and
`agents.CapabilityManifestProvider`. `Adapter` must stay a struct with no
exported fields, constructible as `claude.Adapter{}` from other packages.

### Unexported identifiers the package's own tests use (must exist, same shape)

`adapter_test.go` (`package claude`) builds an adapter by hand:

| Identifier | Shape | Role |
|---|---|---|
| `Adapter.lookPath` | field, `func(string) (string, error)` | finds the agent binary; called by `Detect` with the single argument `claude` |
| `Adapter.statPath` | field, `func(string) statResult` | inspects the config root; called by `Detect` with the config path |
| `statResult` | `struct { isDir bool; err error }` | outcome of that inspection |

The test's literal sets only those two fields, so any further field must be
optional (the install-command resolver is: a missing one falls back to the
default). No other unexported name is referenced by tests.

### Names declared by this package's test files

Internal tests declare only `Test*` functions. The external contract test
(`package claude_test`) cannot collide.

## 3. Behavior

### 3.1 Path resolution

Every function below is `filepath.Join(homeDir, <fixed elements>)`. Join
semantics apply and are part of the contract: empty elements are dropped and
the result is lexically cleaned (duplicate separators, `.` and `..` segments
and a trailing separator are removed). No file-system access.

| Function | Elements after `homeDir` | Result for `homeDir = /Users/u` |
|---|---|---|
| `ConfigPath` | `.claude` | `/Users/u/.claude` |
| `Adapter.GlobalConfigDir` | `.claude` | `/Users/u/.claude` |
| `Adapter.SystemPromptDir` | `.claude` | `/Users/u/.claude` |
| `Adapter.SystemPromptFile` | `.claude`, `CLAUDE.md` | `/Users/u/.claude/CLAUDE.md` |
| `Adapter.SkillsDir` | `.claude`, `skills` | `/Users/u/.claude/skills` |
| `Adapter.SettingsPath` | `.claude`, `settings.json` | `/Users/u/.claude/settings.json` |
| `Adapter.OutputStyleDir` | `.claude`, `output-styles` | `/Users/u/.claude/output-styles` |
| `Adapter.CommandsDir` | `.claude`, `commands` | `/Users/u/.claude/commands` |
| `Adapter.SubAgentsDir` | `.claude`, `agents` | `/Users/u/.claude/agents` |
| `RulesDir`, `Adapter.RulesDir` | `.claude`, `rules` | `/Users/u/.claude/rules` |
| `RulePath(home, name)` | `.claude`, `rules`, `name` | `/Users/u/.claude/rules/<name>` |
| `Adapter.MCPConfigPath(home, server)` | `.claude`, `mcp`, `server + ".json"` | `/Users/u/.claude/mcp/<server>.json` |
| `UserConfigPath` | `.claude.json` | `/Users/u/.claude.json` |

`UserConfigPath` is a sibling of the config root, not inside it.

Home × environment matrix (the same for every function; shown for
`SettingsPath`, `UserConfigPath` and `RulePath(…, "lsh-engram.md")`):

| `homeDir` | Environment | `SettingsPath` | `UserConfigPath` | `RulePath` |
|---|---|---|---|---|
| `/Users/u` | none | `/Users/u/.claude/settings.json` | `/Users/u/.claude.json` | `/Users/u/.claude/rules/lsh-engram.md` |
| `/Users/u/` | none | `/Users/u/.claude/settings.json` | `/Users/u/.claude.json` | `/Users/u/.claude/rules/lsh-engram.md` |
| `/Users/with space/home` | none | `/Users/with space/home/.claude/settings.json` | `/Users/with space/home/.claude.json` | `/Users/with space/home/.claude/rules/lsh-engram.md` |
| `/Users/u/../v` | none | `/Users/v/.claude/settings.json` | `/Users/v/.claude.json` | `/Users/v/.claude/rules/lsh-engram.md` |
| `/` | none | `/.claude/settings.json` | `/.claude.json` | `/.claude/rules/lsh-engram.md` |
| `` (empty) | none | `.claude/settings.json` | `.claude.json` | `.claude/rules/lsh-engram.md` |
| `.` | none | `.claude/settings.json` | `.claude.json` | `.claude/rules/lsh-engram.md` |
| `rel/home` | none | `rel/home/.claude/settings.json` | `rel/home/.claude.json` | `rel/home/.claude/rules/lsh-engram.md` |
| `~` | none | `~/.claude/settings.json` | `~/.claude.json` | `~/.claude/rules/lsh-engram.md` |
| any of the above | `CLAUDE_CONFIG_DIR=/custom/claude` | identical to "none" | identical | identical |
| any of the above | `CLAUDE_CONFIG_DIR=relative/claude` | identical | identical | identical |
| any of the above | `XDG_CONFIG_HOME=/xdg` | identical | identical | identical |
| any of the above | `HOME=/other/home` | identical | identical | identical |
| any of the above | `LSH_HOME=/lsh/home` | identical | identical | identical |

There is no workspace or project scope and no workspace-directory input: the
functions take a home directory only.

Variable last elements are not validated and go through the same cleaning:

| Call (`home = /Users/u`) | Result |
|---|---|
| `MCPConfigPath(home, "engram")` | `/Users/u/.claude/mcp/engram.json` |
| `MCPConfigPath(home, "")` | `/Users/u/.claude/mcp/.json` |
| `MCPConfigPath(home, "with space")` | `/Users/u/.claude/mcp/with space.json` |
| `MCPConfigPath(home, "nested/name")` | `/Users/u/.claude/mcp/nested/name.json` |
| `MCPConfigPath(home, "name.json")` | `/Users/u/.claude/mcp/name.json.json` |
| `MCPConfigPath(home, "../escape")` | `/Users/u/.claude/escape.json` |
| `RulePath(home, "")` | `/Users/u/.claude/rules` |
| `RulePath(home, "user-rule.md")` | `/Users/u/.claude/rules/user-rule.md` |
| `RulePath(home, "sub/rule.md")` | `/Users/u/.claude/rules/sub/rule.md` |
| `RulePath(home, "../escape.md")` | `/Users/u/.claude/escape.md` |

The full matrix (9 homes × 29 path calls, then 5 environments × 9 homes) is
`testdata/claude_matrix.golden`.

### 3.2 Identity, strategies, capabilities

All constant, identical on `NewAdapter()` and on the zero value:

| Method | Result |
|---|---|
| `Agent()` | `model.AgentClaudeCode` (`"claude-code"`) |
| `Tier()` | `model.TierFull` (`"full"`) |
| `SystemPromptStrategy()` | `model.StrategyMarkdownSections` (0) |
| `MCPStrategy()` | `model.StrategySeparateMCPFiles` (0) |
| `EmbeddedSubAgentsDir()` | `"claude/agents"` (a slash-separated path inside the embedded assets, not a disk path) |
| `CapabilityManifest()` | `capabilitymanifest.MustForAgent(model.AgentClaudeCode)` |
| `SupportsOutputStyles()` | manifest `Features.OutputStyles` → true |
| `SupportsSlashCommands()` | manifest `Features.SlashCommands` → true |
| `SupportsSubAgents()` | manifest `Features.FileSubAgents` → true |
| `SupportsSkills()` | manifest `Features.Skills` → true |
| `SupportsSystemPrompt()` | manifest `Features.SystemPrompt` → true |
| `SupportsMCP()` | manifest `Features.MCP` → true |
| `ClaudeModelID(alias)` | the alias text unchanged (`fable`, `opus`, `sonnet`, `haiku`; unknown and empty values pass through unvalidated) |

The six `Supports*` answers must be derived from, or always equal to, the
manifest: the registry rejects the adapter otherwise. The adapter has no
`SupportsWorkflows` method and must not gain one unless the manifest claims
workflows.

### 3.3 `NewAdapter()` and `LookPathOverride`

`NewAdapter` returns a new adapter that finds binaries with the function held
in `LookPathOverride` **at the moment of construction**, inspects the config
root with the real file system, and resolves install commands with
`installcmd.NewResolver()`. Reassigning `LookPathOverride` afterwards does not
affect adapters already built. The variable defaults to `exec.LookPath`;
tests in `internal/cli` assign it (and restore it) to simulate the binary
being present. Nothing in the package guards it against concurrent
assignment.

### 3.4 `Detect(ctx, homeDir)`

Returns `(installed, binaryPath, configPath, configFound, err)`. The context
is ignored (nil-safe, cancellation has no effect).

1. `configPath` is `ConfigPath(homeDir)`.
2. Look up the binary named exactly `claude`, once. `installed` is true when
   the lookup returns no error; `binaryPath` is whatever string the lookup
   returned (normally empty on failure).
3. Inspect `configPath`, following symbolic links.

| Inspection outcome | Return |
|---|---|
| exists and is a directory (or a link to one) | `installed, binaryPath, configPath, true, nil` |
| exists and is not a directory | `installed, binaryPath, configPath, false, nil` |
| does not exist (including a dangling link) | `installed, binaryPath, configPath, false, nil` |
| any other error (for example a path component is a regular file, or permission denied) | `false, "", "", false, <that error unchanged>` — the binary result is discarded too |

"Does not exist" is decided with `os.IsNotExist`. A missing binary is never
an error. Calling `Detect` on the zero value is not supported (it has no
lookup function and panics); nobody does.

### 3.5 `InstallCommand(profile)`

Delegates to the adapter's install-command resolver, or to
`installcmd.NewResolver()` when the adapter has none (zero value), asking for
the agent `claude-code`. Result for every profile:

```
[["npm", "install", "-g", "--ignore-scripts", "@anthropic-ai/claude-code@latest"]]
```

with a nil error. See `installcmd.md`. The command is shown to the user, not
executed by this package.

### 3.6 Rule files

`RuleBody(content)` returns the bytes of `content`, with one `\n` appended
when `content` is empty or does not already end in `\n`. Nothing else is
normalized.

| Input | Output |
|---|---|
| `` | `\n` |
| `x` | `x\n` |
| `x\n` | `x\n` |
| `x\n\n` | `x\n\n` |
| `x\r\n` | `x\r\n` |
| `x\r` | `x\r\n` |
| two spaces | two spaces + `\n` |

`WriteRule(homeDir, name, content)` writes `RuleBody(content)` to
`RulePath(homeDir, name)` through `filemerge.WriteFileAtomic` with create
mode `0644`, and returns that function's result and error together with the
path. The path is returned on failure too. From the helper's contract
(`filemerge.md` 3.2): missing parent directories are created; an existing
file keeps its current mode; identical content leaves the file untouched and
reports `Changed: false`; a first write reports `Changed` and `Created`; the
error is returned unwrapped.

`RemoveRule(homeDir, name)`:

1. Remove `RulePath(homeDir, name)` (a single non-recursive remove).
   - removed → `changed = true`;
   - did not exist → `changed = false`;
   - any other failure → return `false` and
     `remove rule "<path>": <cause>` (`%q` path, cause wrapped with `%w`),
     without doing step 2. A non-empty directory at the rule path is such a
     failure and is left intact.
2. Try to remove `RulesDir(homeDir)` with the same non-recursive remove and
   ignore the outcome: it disappears only when it is now empty. A rules
   directory that still holds user rules or other lsh rules stays. The config
   root itself is never removed.

Removing a rule that is absent while the rules directory is empty therefore
still removes the directory and reports `changed = false`. With no rules
directory at all, nothing happens and nothing is created.

### 3.7 `RemovePromptSections(homeDir, sectionIDs...)`

Removes lsh marker sections from `SystemPromptFile(homeDir)`
(`<home>/.claude/CLAUDE.md`); `path` is always that path.

1. Read the file. Missing → `(false, path, nil)`; the file is **never
   created**. Other read failure → `(false, path, error)` with the text
   `read file "<path>": <cause>` (wrapped).
2. For each identifier, in argument order, replace the text with
   `filemerge.InjectMarkdownSection(text, id, "")` — the shared helper's
   "empty content removes the section" operation (`filemerge.md` 3.8), with
   markers `<!-- lsh:<id> -->` … `<!-- /lsh:<id> -->`.
3. If the text is byte-identical to what was read → `(false, path, nil)`, no
   write.
4. Otherwise write it through `filemerge.WriteFileAtomic` (create mode
   `0644`; an existing file keeps its mode) and return that result's
   `Changed`, the path and its error.

Bytes outside the removed sections are whatever the shared helper leaves;
sections not named are untouched. Example: with

```
# Mine

keep me

<!-- lsh:persona -->
P
<!-- /lsh:persona -->

<!-- lsh:orchestrator -->
O
<!-- /lsh:orchestrator -->
```

removing `persona` and `engram-protocol` leaves

```
# Mine

keep me

<!-- lsh:orchestrator -->
O
<!-- /lsh:orchestrator -->
```

and a second identical call reports no change. No identifiers, or
identifiers with no matching section, leave the file alone.

### 3.8 `MergeUserConfig(homeDir, overlayJSON)`

Merges a JSON object into `UserConfigPath(homeDir)` (`<home>/.claude.json`).
That file holds the Claude Code login session, so the function must never
replace content it could not understand. The path is returned in every
outcome; on error the write result is the zero value.

One attempt:

1. Read the file. Missing counts as empty content. Other read failure →
   error `read "<path>": <cause>` (wrapped).
2. Parse the content with `filemerge.UnmarshalJSONObject` (blank or
   whitespace-only content is an empty object). If that fails → error
   `refusing to modify "<path>": it holds the Claude Code session and could not be parsed as JSON: <cause>`
   (wrapped); the file's bytes and mode are not touched. Truncated JSON,
   non-JSON text and a top-level array are all refused.
3. Merge with `filemerge.MergeJSONObjects(content, overlayJSON)`
   (`filemerge.md` 3.12): overlay members win, nested objects merge
   recursively, output is normalized (sorted keys, two-space indentation, one
   trailing newline). Its error is returned unchanged; an invalid overlay
   therefore writes nothing and creates nothing.
4. Read the file again. If its bytes differ from step 1, another process
   changed it: start a new attempt. After the **fourth** attempt that ends
   this way, return
   `gave up merging into "<path>" after 4 attempts: the file kept changing underneath the merge`.
5. Write the merged bytes with `filemerge.WriteFileAtomicMode(path, merged, 0600)`
   and return its result and error. The file ends with mode `0600` **even
   when the bytes were already identical** (then the result reports no
   change, but a looser mode is tightened).

Results: new file → `Changed` and `Created`; changed content → `Changed`;
identical content → neither. The config root directory is not created by
this function.

### 3.9 Side effects and concurrency

Path and identity methods are pure. File helpers do synchronous I/O only on
the paths named above, start no process and log nothing. `MergeUserConfig`
detects a concurrent writer between its read and its write (step 4) but takes
no lock; the rule helpers have no such protection.

## 4. Data formats

**Rule file** (`<home>/.claude/rules/lsh-*.md`): the caller's Markdown text
followed by exactly one newline if it had none. No front matter, markers or
header are added. `WriteRule(home, RuleEngram, "body line")` produces a file
containing `body line\n`.

**`CLAUDE.md` marker section** (removed, never written here):

```
<!-- lsh:persona -->
…managed text…
<!-- /lsh:persona -->
```

**`<home>/.claude.json`** after `MergeUserConfig` with overlay
`{"mcpServers":{"engram":{"command":"engram"}}}` onto
`{"oauthAccount":{"emailAddress":"a@b.c"},"mcpServers":{"mine":{"command":"x"}},"numStartups":7}`:

```json
{
  "mcpServers": {
    "engram": {
      "command": "engram"
    },
    "mine": {
      "command": "x"
    }
  },
  "numStartups": 7,
  "oauthAccount": {
    "emailAddress": "a@b.c"
  }
}
```

(final newline included, mode `0600`).

**MCP server file** path only: `<home>/.claude/mcp/<server>.json`; the
content is written by components, not here.

## 5. Test inventory and file placement

Existing internal tests (`package claude`), unchanged:

- `adapter_test.go` (uses `lookPath`, `statPath`, `statResult`):
  `TestMergeUserConfigForcesOAuthFileTo0600OnContentChange`,
  `TestMergeUserConfigForcesOAuthFileTo0600OnIdenticalContent`,
  `TestDetect`, `TestAdapter_SubAgentCapability`, `TestInstallCommand`,
  `TestSlashCommands`.
- `rules_test.go`: `TestRulePathsLiveUnderClaudeRulesDir`,
  `TestWriteRuleIsByteIdenticalToMarkerBodyAndIdempotent`,
  `TestRemovePromptSectionsPreservesUserContent`,
  `TestRemovePromptSectionsNeverCreatesMissingFile`,
  `TestRemoveRuleKeepsDirWithUserRules`.
- `rules_probe_test.go`: `TestRemoveRuleKeepsUserRuleAndDir`,
  `TestRemovePromptSectionsKeepsUserText`.

Added characterization tests (`package claude_test`,
`claude_contract_test.go`): 25 test functions, 40 passing cases.

- `TestPathMatrixGolden` → `testdata/claude_matrix.golden` (flag
  `-update-claude-golden`): 54 blocks — 9 homes with all 29 path calls, then
  5 environments × 9 homes recorded as "identical". Homes are literal
  strings, so the file is machine-independent.
- Identity and install: `TestContractRuleNameConstants`,
  `TestContractAdapterIdentityStrategiesAndCapabilities` (also on the zero
  value), `TestContractClaudeModelIDIsTheAliasText`,
  `TestContractInstallCommandIgnoresProfile`.
- Detection on a real temporary file system:
  `TestContractDetectAgainstRealFileSystem` (6 cases),
  `TestContractDetectReportsUnexpectedStatErrorAndZeroesEverything`,
  `TestContractDetectAcceptsNilAndCancelledContext`,
  `TestContractNewAdapterCapturesLookPathAtConstruction`.
- Rules: `TestContractRuleBody`,
  `TestContractWriteRuleCreatesParentsAndReportsResult`,
  `TestContractWriteRuleKeepsExistingFileMode`,
  `TestContractWriteRuleReturnsPathOnFailure`,
  `TestContractRemoveRuleOnMissingRulesDir`,
  `TestContractRemoveRuleKeepsConfigRootAndOtherManagedRules`,
  `TestContractRemoveRuleFailsOnNonEmptyDirectoryAtRulePath`.
- Prompt sections:
  `TestContractRemovePromptSectionsWithoutIDsOrMatchesLeavesFileAlone`,
  `TestContractRemovePromptSectionsKeepsFileMode`,
  `TestContractRemovePromptSectionsReadError`.
- User config: `TestContractMergeUserConfigCreatesMissingFile`,
  `TestContractMergeUserConfigKeepsUnrelatedKeysAndMergesObjects`,
  `TestContractMergeUserConfigTreatsBlankBaseAsEmptyObject`,
  `TestContractMergeUserConfigRefusesUnparsableBase`,
  `TestContractMergeUserConfigRejectsBadOverlayWithoutWriting`,
  `TestContractMergeUserConfigReadError`.

Tests that assign `LookPathOverride` restore it and do not run in parallel.

File placement constraints:

- `.deadcode-baseline.txt` has **no** entry for this package: every function
  must stay reachable from `cmd/lsh` (today even `RuleBody` and
  `Adapter.RulesDir` are), or the ratchet fails.
- `internal/agents/adapter_forbidden_construction_guard_test.go` reads every
  non-test `.go` file of this directory as text and fails on any of these
  substrings, in code **or comments**: `--result-artifact`,
  `--expected-revision`, `--consent`, `--repository-context`,
  `--captured-results`, `ExpectedRevision`, `expected_revision`,
  `expected-revision`, `LineageID`, `lineage_id`, `TargetIdentity`,
  `target_identity`, `ReviewBinding`, `binding.json`,
  `lsh.sdd-review-binding`. The directory must contain at least one
  production `.go` file.
- A comment in `internal/cli/doctor.go` mentions
  `internal/agents/*/adapter.go`; keeping the adapter type in `adapter.go`
  keeps that pointer true. No test opens a file of this package by name.
- Current production files: `adapter.go`, `paths.go`, `rules.go`.

### Untestable today

- **The retry loop of `MergeUserConfig`** (file changes between the two
  reads; the "gave up … after 4 attempts" error): there is no seam over the
  file reads, and a real race cannot be staged deterministically.
- **Write failure after a successful merge** in `MergeUserConfig` and
  `RemovePromptSections` (needs a failing writer; `filemerge`'s seams are
  unexported in another package).
- **`Detect` with a permission error**: covered only through the unexported
  `statPath` field in the existing internal test and, externally, through a
  "not a directory" error; a real permission failure is not portable (root).
- **Default `LookPathOverride` behavior** (a real `PATH` search) is
  deliberately not exercised.

## 6. Improvement notes

Goals, not instructions; each needs its own decision and a matching change
to the contract tests.

1. **`CLAUDE_CONFIG_DIR` is ignored.** Claude Code itself honors it, so a
   user who relocates the config root gets lsh assets in a directory Claude
   Code does not read. Goal: one resolver for the config root that all path
   functions share, with an explicit decision about the variable. This is
   the highest-value change and also the riskiest: `system.ScanConfigs`,
   backup roots, uninstall and doctor must move together.
2. **Variable path elements are not validated**: a server name or rule name
   containing `..` or a separator resolves outside its directory. Goal:
   reject names that are not a single path element.
3. **`MCPConfigPath` describes a location Claude Code does not read** for
   user-scope MCP servers (those live in `.claude.json`, which is why
   `MergeUserConfig` exists). Goal: one truthful answer to "where do MCP
   servers go".
4. **`RemoveRule` reports `changed = false` although it may have removed the
   empty rules directory**, and silently discards that removal's error.
   Goal: a result that reflects what changed.
5. **`RemovePromptSections` builds a throwaway adapter to get a path**, and
   the same directory is spelled out in ten methods. Goal: one definition of
   the config root.
6. **`Detect` on the zero value panics** while every other method works.
   Goal: a zero value that is fully usable, or a constructor that is
   mandatory.
7. **`LookPathOverride` is a mutable exported global** captured at
   construction. Goal: injection through the constructor.
8. **`Detect` returns the binary path even when the lookup failed** if the
   lookup function supplies one. Goal: empty path when not installed.
9. **`SystemPromptDir` duplicates `GlobalConfigDir`** and `CommandsDir` has
   one caller. Goal: trim the interface when `agents.Adapter` is revisited.

### Hazards to pin as they are

1. **Every resolved path in 3.1**, including that the environment is ignored
   and that `.claude.json` sits beside, not inside, the config root. Existing
   installations, backups and uninstall all assume these exact locations.
   Changing one silently orphans files in user configuration.
2. **`MergeUserConfig` refuses an unparsable base** and never resets it; the
   exact refusal text; the file always ends at `0600`, also on a no-op.
3. **`RemovePromptSections` never creates `CLAUDE.md`** and never touches
   bytes outside the named sections; **`RemoveRule` never removes a
   non-empty rules directory** and never the config root.
4. **`WriteRule` is byte-identical to `RuleBody`** and reports no change on
   identical content (sync idempotency depends on it).
5. **The six rule file names.** Renaming one leaves the old file loaded by
   Claude Code forever.
6. **`Detect`: a missing binary or missing config is not an error; an
   unexpected stat error zeroes all results.**
7. **`NewAdapter` captures `LookPathOverride` at construction** (tests in
   `internal/cli` assign the variable before building adapters).
8. **The install command argv** (see `installcmd.md`).
9. **`EmbeddedSubAgentsDir` is `claude/agents`** (an embedded asset path that
   `internal/assets` must contain).
10. **Source text restrictions** from the forbidden-construction guard.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/agents/adapter_forbidden_construction_guard_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/agents/adapter_review_token_scan_test.go`, `internal/agents/agents_contract_test.go` |
| `internal/agents/claude/adapter_test.go` | deleted; rewritten as `internal/agents/claude/adapter_regression_test.go` (`tests-k1.md`) |
| `internal/agents/claude/rules_probe_test.go` | deleted; covered by `internal/agents/claude/claude_contract_test.go` |
| `internal/components/engram/rules_probe_test.go` | deleted; covered by `internal/components/engram/engram_contract_test.go` |

It also names 11 test functions that no longer exist, removed with the deleted files or renamed by the rewrite: `TestAdapter_SubAgentCapability`, `TestDetect`, `TestInstallCommand`, `TestRemovePromptSectionsKeepsUserText`, `TestRemovePromptSectionsNeverCreatesMissingFile`, `TestRemovePromptSectionsPreservesUserContent`, `TestRemoveRuleKeepsDirWithUserRules`, `TestRemoveRuleKeepsUserRuleAndDir`, `TestRulePathsLiveUnderClaudeRulesDir`, `TestSlashCommands`, `TestWriteRuleIsByteIdenticalToMarkerBodyAndIdempotent`.
