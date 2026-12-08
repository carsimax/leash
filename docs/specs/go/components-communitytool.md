# Package `internal/components/communitytool` — behavior specification

Import path: `github.com/gentleman-programming/gentle-ai/v5/internal/components/communitytool`

Source files today: `tool.go`, `codegraph_contract.go`,
`codegraph_guidance.go`, `codegraph_version.go`. Package name `communitytool`.

## 1. Purpose

Integrates third-party "community tools" with the supported agents. Exactly
one tool exists: **CodeGraph** (`codegraph`, npm package
`@colbymchenry/codegraph`). The package

1. reports whether the CodeGraph CLI is present and whether each supported
   agent is wired to it (**status**);
2. installs or upgrades the CLI and lets it register itself with the agents by
   running `npm`/`pnpm` and `codegraph install` through an injected runner,
   with a file-level rollback (**install**);
3. delivers lsh's own short CodeGraph guidance to the agent — for Claude Code
   as the rule file `~/.claude/rules/lsh-codegraph.md` — and removes the
   guidance blocks older lsh releases and the upstream installer wrote into
   `CLAUDE.md` (**guidance**).

Only Claude Code is a supported agent today; the code is written against the
agent registry, so the rules below say "detected agent" and give the Claude
values.

No state is kept between calls and no lock is taken. Apart from the injected
runner, the only process the package can start itself is the version probe
(3.7) and, in the default package-manager check, `pnpm bin -g`.

Dependencies:

| Package | Used for |
|---|---|
| `internal/agents` | `NewDefaultRegistry`, `Registry.Get`, `Registry.SupportedAgents`, `DiscoverInstalled`, `DiscoverSelected`, `InstalledAgent`, `Adapter`, `EffectiveCodeGraphWiringDetector` (`docs/specs/go/agents.md` 3.6–3.7) |
| `internal/agents/claude` | `RulePath`, `WriteRule`, `RemoveRule`, `RuleCodeGraph` (`"lsh-codegraph.md"`) |
| `internal/catalog` | `AllAgents()` for the display name (`Claude Code`) |
| `internal/components/filemerge` | `InjectMarkdownSection` (remove the managed block), `WriteFileAtomic` |
| `internal/model` | `CommunityToolID`, `CommunityToolCodeGraph` (`"codegraph"`), `AgentID`, `AgentClaudeCode` |
| `internal/system` | `EnsureCommandDir` (working directory for the `pnpm bin -g` child) |

"Detected" means `agents.DiscoverInstalled`: for Claude, `<home>/.claude` is
a directory. "Selected" means `agents.DiscoverSelected`: detected **and**
allowed by the selection recorded in `<home>/.lsh/state.json` (no state file
→ every detected agent; a state file listing agents → only those; an
unreadable state file → none).

### Importers and the identifiers they use

| Importer | Identifiers |
|---|---|
| `internal/cli/run.go` | `Install`, `InstallWithHome`, `InstallWithOptions` (the first two are held in function-typed variables and struct fields that tests replace, so their signatures must not change), `InstallOptions`, `Result`, `RunnerFunc`, `DetectorFunc`, `CodeGraphManagedPaths`, `CodeGraphGuidanceMarkdown` |
| `internal/cli/sync.go` | `DetectStatus`, `AvailabilityAvailable`, `Runner`, `DetectorFunc`, `CodeGraphManagedPaths`, `InjectCodeGraphGuidance`, `RefreshCodeGraphGuidanceIfConfigured`, `CleanLegacyCodeGraphGuidance`, `HasAnyCodeGraphGuidance`, `HasManagedCodeGraphGuidance`, `RemoveClaudeCodeGraphRule` |
| `internal/cli` tests | `Detector`, `Runner`, `RunnerFunc`, `Result`, `InstallOptions`, `CodeGraphGuidancePaths`, `CodeGraphGuidanceMarkdown`, `InjectCodeGraphGuidanceIfSelected`, `HasManagedCodeGraphGuidance` |
| `internal/components/agentguidance/retired_workflow_ratchet_test.go` | `CodeGraphGuidanceMarkdown`, `InjectCodeGraphGuidance` |

Callers read `Result.CommandsRun`, `.ManualActions`, `.StatusBefore`,
`.StatusAfter`, `Status.CLI`, `Status.Agents` and
`GuidanceInjectionResult.Changed` / `.Files`.

## 2. Exported API

```go
type Availability string
const (
	AvailabilityAvailable Availability = "available"
	AvailabilityMissing   Availability = "missing"
)

type AgentStatusKind string
const (
	AgentStatusUnavailable AgentStatusKind = "unavailable"
	AgentStatusConfigured  AgentStatusKind = "configured"
	AgentStatusMissing     AgentStatusKind = "missing"
	AgentStatusPending     AgentStatusKind = "pending" // declared, never produced
)

type Definition struct {
	ID          model.CommunityToolID
	Name        string
	PackageName string
	CommandName string
	RepoURL     string
	Description string
}

type Result struct {
	Tool          model.CommunityToolID
	CommandsRun   []string
	ManualActions []string
	StatusBefore  *Status
	StatusAfter   *Status
}

type Status struct {
	Tool      model.CommunityToolID
	CLI       Availability
	CLIPath   string
	Agents    []AgentStatus
	FollowUps []string
}

type AgentStatus struct {
	Agent      model.AgentID
	Name       string
	Status     AgentStatusKind
	Detected   bool
	Configured bool
	Path       string
	Reason     string
}

type Detector interface{ LookPath(name string) (string, error) }
type DetectorFunc func(name string) (string, error)
func (fn DetectorFunc) LookPath(name string) (string, error)

type Runner interface{ Run(name string, args ...string) error }
type RunnerFunc func(name string, args ...string) error
func (fn RunnerFunc) Run(name string, args ...string) error

type InstallOptions struct {
	HomeDir             string
	ForceCommunityTools bool
}

type GuidanceInjectionResult struct {
	Changed bool
	Files   []string
}

func DefinitionFor(id model.CommunityToolID) (Definition, bool)

func Install(id model.CommunityToolID, workspaceDir string, runner Runner) (Result, error)
func InstallWithHome(id model.CommunityToolID, workspaceDir string, homeDir string, runner Runner, detector Detector) (Result, error)
func InstallWithOptions(id model.CommunityToolID, workspaceDir string, options InstallOptions, runner Runner, detector Detector) (Result, error)

func DetectStatus(id model.CommunityToolID, homeDir string, detector Detector) Status
func (s Status) CodeGraphReconcileSatisfied() bool

func CodeGraphCommands() [][]string
func CodeGraphCommandsForDetector(detector Detector) ([][]string, error)
func CodeGraphCommandsForDetectorAndTargets(detector Detector, targets []string) ([][]string, error)

func CodeGraphGuidanceMarkdown() string
func InjectCodeGraphGuidance(homeDir string) (GuidanceInjectionResult, error)
func InjectCodeGraphGuidanceIfSelected(homeDir string, selected []model.CommunityToolID) (GuidanceInjectionResult, error)
func RefreshCodeGraphGuidanceIfConfigured(homeDir string, detector Detector) (GuidanceInjectionResult, bool, error)
func CleanLegacyCodeGraphGuidance(homeDir string) (GuidanceInjectionResult, error)
func RemoveClaudeCodeGraphRule(homeDir string) (bool, error)

func HasConfiguredCodeGraph(homeDir string, detector Detector) bool
func HasManagedCodeGraphGuidance(homeDir string) bool
func HasLegacyCodeGraphGuidance(homeDir string) bool
func HasAnyCodeGraphGuidance(homeDir string) bool

func CodeGraphGuidancePaths(homeDir string) []string
func CodeGraphManagedPaths(homeDir string) []string
```

No exported variables or error values; every error is built with
`fmt.Errorf`. `DetectorFunc.LookPath` and `RunnerFunc.Run` simply call the
function. `Definition` and `AgentStatus` are comparable.

`DefinitionFor("codegraph")` returns

```go
Definition{ID: "codegraph", Name: "CodeGraph", PackageName: "@colbymchenry/codegraph@latest",
	CommandName: "codegraph", RepoURL: "https://github.com/colbymchenry/codegraph",
	Description: "Code graph indexing and MCP wiring for supported coding agents"}, true
```

and the zero `Definition` with `false` for every other ID.

### Unexported identifiers the package's own tests use (must exist, same shape)

| Identifier | Shape | Contract |
|---|---|---|
| `codeGraphUpstreamVersion` | `const … = "1.4.1"` (untyped string) | the CodeGraph version the target names are written against; tests build expected messages from it |
| `codeGraphInstalledVersion` | `var codeGraphInstalledVersion func(cliPath string) (string, bool)` | the version probe of 3.7; **tests reassign it** |
| `codeGraphPackageLookPath` | `var codeGraphPackageLookPath func(name string) (string, error)` (default `exec.LookPath`) | how the installer looks for `npm` and `pnpm`; **reassigned by `TestMain` and tests** |
| `codeGraphPnpmGlobalBin` | `var codeGraphPnpmGlobalBin func() (string, error)` | returns pnpm's global bin directory (default: trimmed output of `pnpm bin -g`; on failure the error `pnpm global binary directory is not usable: <trimmed output, or the exec error when there is no output>`); **reassigned** |
| `codeGraphCLIUsable` | `var codeGraphCLIUsable func(path string) bool` (default: always true) | extra gate applied to the detector's path in `DetectStatus`; **reassigned by `TestMain`** |
| `parseCodeGraphVersion` | `func parseCodeGraphVersion(output string) (string, bool)` | 3.7 |
| `codeGraphVersionLess` | `func codeGraphVersionLess(a, b string) bool` | 3.7 |
| `validateCodeGraphInstallStatus` | `func validateCodeGraphInstallStatus(status Status) error` | 3.6, post-condition |
| `hasCodeGraphToolWiring` | `func hasCodeGraphToolWiring(homeDir string, adapter agents.Adapter) (string, bool)` | 3.3, "wiring"; returns the file that proves it |
| `codeGraphToolWiringPaths` | `func codeGraphToolWiringPaths(homeDir string, adapter agents.Adapter) []string` | for Claude: `[<home>/.claude.json]` |
| `snapshotCodeGraphPaths` | `func snapshotCodeGraphPaths(paths []string) ([]codeGraphSnapshot, error)` | 3.6, rollback; the element type is opaque to tests |
| `restoreCodeGraphPaths` | `func restoreCodeGraphPaths(snapshots []codeGraphSnapshot) error` | 3.6, rollback; must be repeatable |
| `codeGraphStrategy`, `codeGraphNative`, `codeGraphExcluded` | `type codeGraphStrategy string`; constants `"native"`, `"excluded"` | compatibility table values |
| `codeGraphCompatibilityTable` | `map[model.AgentID]codeGraphCompatibility` whose values have the fields `Agent model.AgentID`, `Strategy codeGraphStrategy`, `Target string`, `OwnedPaths func(string, agents.Adapter) []string`, `Postcondition func(string, agents.Adapter) (string, bool)` | one entry: `claude-code` → `{Agent: claude-code, Strategy: native, Target: "claude", OwnedPaths and Postcondition non-nil}`. A test compares the key set with the registry's supported agents. `OwnedPaths` returns the wiring paths plus the prompt file; `Postcondition` is `hasCodeGraphToolWiring`. |

### Names already declared by test files (do not reuse in non-test code)

Internal test package `communitytool`: `TestMain`, `runCodeGraphTestHelper`,
`filesBelow`, `stubCodeGraphVersion`, `installHomeWithNativeTarget`,
`hasManualActionContaining`, `hasCodeGraphGuidanceText`, `mustWrite`,
`findAgentStatus`, `assertClaudeCodeGraphRule`, every `Test…` name in the
five existing test files, and — from the contract tests — every identifier
starting with `contract` or `TestContract`. `TestMain` calls
`testenv.Isolate()` and replaces `codeGraphPackageLookPath` (only `npm`
exists), `codeGraphPnpmGlobalBin` (`"/bin"`) and `codeGraphCLIUsable`.
Note that an **existing** file is already named `codegraph_contract_test.go`.

## 3. Behavior

### 3.1 Command lists

Two command shapes:

- package install: `npm install -g @colbymchenry/codegraph@latest`, or with
  pnpm `pnpm add -g @colbymchenry/codegraph@latest`;
- agent wiring: `codegraph install --yes` (blind), or with a non-empty target
  list `codegraph install --target <targets joined by ","> --location global --yes`.

`CodeGraphCommands()` → `[npm package install, blind wiring]`, always.

`CodeGraphCommandsForDetectorAndTargets(detector, targets)` picks the package
manager and returns `[package install, wiring]`:

1. `detector == nil` means `exec.LookPath`.
2. `detector.LookPath("npm")` succeeds → npm (pnpm is not consulted).
3. Else `detector.LookPath("pnpm")` succeeds → call `codeGraphPnpmGlobalBin()`:
   - it fails → error
     ``CodeGraph installation found pnpm, but pnpm global installs are not ready. Run `pnpm setup`, restart your shell, then rerun lsh: <cause>`` (cause wrapped);
   - it returns `""` → error
     ``CodeGraph installation found pnpm, but `pnpm bin -g` returned an empty global binary directory. Run `pnpm setup`, restart your shell, then rerun lsh``;
   - otherwise pnpm.
4. Neither → error ``CodeGraph installation requires either `npm` or `pnpm` in PATH``.

On error the command list is `nil`. `CodeGraphCommandsForDetector(d)` is the
same with no targets.

### 3.2 `DetectStatus`

- ID unknown, or not CodeGraph → `Status{Tool: id, CLI: "missing", FollowUps: ["status detection for \"<id>\" is not implemented"]}`
  (`%q` of the ID), `Agents` nil. The detector is not called.
- CodeGraph:
  1. `detector == nil` means `exec.LookPath`. Call `detector.LookPath("codegraph")`
     once. `CLI` is `available` and `CLIPath` is the returned path (verbatim)
     when the call returned no error, a path that is not blank, and
     `codeGraphCLIUsable(path)` is true. Otherwise `CLI` is `missing` and
     `CLIPath` empty. The path is **not** checked on disk and nothing is run.
  2. `Agents`: one entry per supported agent, in registry order (see 3.3).
  3. `FollowUps`: exactly
     `CodeGraph markers can vary by upstream version; detection currently checks conservative MCP entries and instruction markers containing codegraph.`

`Status.CodeGraphReconcileSatisfied()` is a pure function of the value: true
when `Tool` is CodeGraph, `CLI` is `available`, and no agent has
`Detected && !Configured` (so also true with no agents).

### 3.3 Per-agent status

For Claude Code (`Agent: "claude-code"`, `Name: "Claude Code"`):

| Situation | `Status` | `Detected` | `Configured` | `Path` | `Reason` |
|---|---|---|---|---|---|
| not **selected** (no `~/.claude` directory, or excluded by the recorded selection) | `unavailable` | false | false | `""` | `agent config directory was not detected` |
| no guidance | `missing` | true | false | `<home>/.claude/CLAUDE.md` | `detected agent but no CodeGraph guidance marker was found in the system prompt file` |
| guidance, no wiring | `missing` | true | false | `<home>/.claude/CLAUDE.md` | `found CodeGraph guidance but no effective MCP/tool wiring` |
| guidance and wiring | `configured` | true | true | `<home>/.claude.json` | `found CodeGraph guidance and MCP/tool wiring` |

**Guidance** (Claude) holds when any of:

- the rule file `<home>/.claude/rules/lsh-codegraph.md` exists (content is not
  inspected);
- `CLAUDE.md`, lower-cased, contains `lsh:codegraph-guidance`;
- `CLAUDE.md`, lower-cased, contains both `codegraph` and
  `lsh codegraph init --cwd <project-root>`.

**Wiring** (Claude) holds when `<home>/.claude.json` is strict JSON whose
`mcpServers.codegraph.command` is exactly the string `"codegraph"`. A file
with comments, another command (an absolute path), or the word elsewhere in
the document does not count.

For an adapter without a system prompt (none today) the status is
`configured` with reason `found CodeGraph tool wiring marker` when wired, else
`missing`, path = the config directory, reason
`detected agent but no CodeGraph MCP or instruction marker was found`. For a
non-Claude adapter wiring is: the optional `EffectiveCodeGraphWiring` method
when implemented (then, failing that, an optional
`PinnedCodeGraphPath(homeDir) (string, bool)` method), otherwise any of
`MCPConfigPath(home, "codegraph")` / `SettingsPath(home)` containing
`codegraph` case-insensitively.

`HasConfiguredCodeGraph(home, detector)`: false unless the CLI is `available`;
then true when some agent is detected and configured, **or** some selected
compatible agent has wiring (guidance not required).

### 3.4 Guidance text, paths and predicates

`CodeGraphGuidanceMarkdown()` returns the guidance body: Markdown that starts
with the line `## CodeGraph`, a blank line, one paragraph and four `- ` bullet
lines, joined with LF, **no trailing newline**, no HTML comment markers. The
wording is owned by the prompt rewrite, with two structural constraints:

- it must contain the exact text `lsh codegraph init --cwd <project-root>`
  (the third guidance test of 3.3 keys on it, and so do agents);
- it must not look like the upstream block of 3.5 (no line starting
  `In repositories indexed by CodeGraph` together with a line starting
  ``If there is no `.codegraph/` directory, skip CodeGraph entirely``).

`CodeGraphGuidancePaths(home)`: the prompt file of every **selected**
compatible agent that supports a system prompt — `[<home>/.claude/CLAUDE.md]`
or empty. These are the files the injector and the cleaner may rewrite.

`CodeGraphManagedPaths(home)`: the backup set, for every **detected** agent
(the selection is ignored on purpose: it must cover whatever the third-party
installer may touch): prompt file, wiring files, and for Claude the rule
file; blank paths dropped, de-duplicated, sorted ascending. With `~/.claude`
present:

```
<home>/.claude.json
<home>/.claude/CLAUDE.md
<home>/.claude/rules/lsh-codegraph.md
```

Empty otherwise. Both functions return nil if the registry cannot be built.

Predicates:

- `HasManagedCodeGraphGuidance(home)`: the Claude rule file exists (checked
  directly, whatever is detected or selected), or one of
  `CodeGraphGuidancePaths` contains the exact text
  `<!-- lsh:codegraph-guidance -->`.
- `HasLegacyCodeGraphGuidance(home)`: one of `CodeGraphGuidancePaths` contains
  `<!-- CODEGRAPH_START -->`, or `<!-- CODEGRAPH_END -->`, or an unmarked
  upstream section (3.5).
- `HasAnyCodeGraphGuidance` = managed or legacy.

Unreadable files count as "no".

### 3.5 Guidance injection and cleaning

**Legacy cleaning** of a prompt text, applied in this order:

1. While the text contains `<!-- CODEGRAPH_START -->`: if a
   `<!-- CODEGRAPH_END -->` follows it, cut from the start marker through the
   end marker, trim trailing CR/LF from what precedes and leading CR/LF from
   what follows, and join the two parts with one blank line (`"\n\n"`) — or
   keep just the non-empty part. If no end marker follows, delete only the
   start marker.
2. Delete every remaining start or end marker.
3. Collapse every run of three or more LFs to two (**anywhere in the text**).
4. Unmarked upstream sections. A *section* runs from an occurrence of
   `## CodeGraph` to the next line whose first non-blank character is `#`
   (or the end). It is an upstream duplicate when it has both a line that
   (trimmed) starts with `In repositories indexed by CodeGraph` and contains
   `BEFORE grep/find or reading files`, and a line that starts with
   ``If there is no `.codegraph/` directory, skip CodeGraph entirely``. In
   such a section remove those two kinds of lines plus lines starting with
   ``- **MCP tool** (when available): `codegraph_explore` answers most code questions in one call``
   or ``- **Shell** (always works): `codegraph explore ``, and every blank
   line directly before or after a removed line. If nothing but the heading
   is left, the section is cut and its neighbours are joined like in step 1;
   otherwise it becomes `## CodeGraph`, a blank line, and the user's remaining
   lines. Repeat for further sections, then collapse blank-line runs again.

| Before | After |
|---|---|
| `top\n\n<!-- CODEGRAPH_START -->\nold\n<!-- CODEGRAPH_END -->\n\nbottom\n` | `top\n\nbottom\n` |
| `top\n\n<!-- CODEGRAPH_START -->\nold\n<!-- CODEGRAPH_END -->\n` | `top` (no final newline) |
| `<!-- CODEGRAPH_START -->\nold\n<!-- CODEGRAPH_END -->\n` | `` (empty file, not deleted) |
| `a\n<!-- CODEGRAPH_START -->\nb\n` | `a\n\nb\n` |
| `a\n<!-- CODEGRAPH_END -->\nb\n` | `a\n\nb\n` |
| `# Mine\n\n<upstream section>\n## Other\n\ntext\n` | `# Mine\n\n## Other\n\ntext\n` |
| `# Mine\n\n## CodeGraph\n\nmy own note\n\n<intro line>\n\n<skip line>\n\nsecond note\n\n## Other\n` | `# Mine\n\n## CodeGraph\n\nmy own note\nsecond note\n## Other\n` |
| `a\n\n\n\nb\n` (no CodeGraph text) | `a\n\nb\n` |

A `## CodeGraph` section with only one of the two upstream lines, the two
lines without the heading, and other `<!-- lsh:… -->` blocks are left alone.

**`InjectCodeGraphGuidance(home)`** — for each **selected** compatible agent
with a system prompt, in discovery order:

1. Read the prompt file (missing → empty; other failure → the call fails with
   `inject CodeGraph guidance for <agent id>: read "<path>": <cause>`, and
   nothing is written for this agent).
2. Clean it (above). For Claude Code, additionally remove the managed block
   `<!-- lsh:codegraph-guidance -->` … `<!-- /lsh:codegraph-guidance -->`
   (`filemerge.InjectMarkdownSection(text, "codegraph-guidance", "")`). If
   the result differs from what was read, write it with
   `WriteFileAtomic(path, text, 0644)` (existing mode kept). A missing
   `CLAUDE.md` is never created.
3. Claude Code: write the rule with
   `claude.WriteRule(home, "lsh-codegraph.md", CodeGraphGuidanceMarkdown())`
   → file content is the guidance plus one `"\n"`, create mode `0644`, an
   existing file keeps its mode, an edited file is restored.
   (Any other agent would instead get the block injected into its prompt
   file.)
4. Append the **prompt file path** to `Files` (also when only the rule
   changed, and when the prompt file does not exist), and OR the change flags
   into `Changed`.

No selected agent → zero result. Errors are wrapped as in step 1 with the
partial result. Idempotent: the second call reports `Changed == false` and
the same `Files`.

**`InjectCodeGraphGuidanceIfSelected(home, selected)`** — the zero result
unless `selected` contains `"codegraph"`; then `InjectCodeGraphGuidance(home)`.

**`RefreshCodeGraphGuidanceIfConfigured(home, detector)`** → `(result, attempted, err)`.
Not attempted (zero result, `false`, `nil`) unless
`HasConfiguredCodeGraph(home, detector)`, or the CLI is available and
`HasAnyCodeGraphGuidance(home)`. Otherwise returns
`InjectCodeGraphGuidance(home)`'s result with `attempted == true`, also on
error.

**`CleanLegacyCodeGraphGuidance(home)`** — for each of
`CodeGraphGuidancePaths`: read (missing → empty; failure →
`read "<path>": <cause>`, returned unwrapped by this function), apply the
legacy cleaning only (the managed block and the rule file are not touched),
and when the text changed write it (mode kept). `Files` lists only files that
actually changed.

**`RemoveClaudeCodeGraphRule(home)`** = `claude.RemoveRule(home, "lsh-codegraph.md")`:
reports whether the file was removed, and removes `~/.claude/rules` when that
leaves it empty.

### 3.6 Install

`Install(id, workspaceDir, runner)` =
`InstallWithOptions(id, workspaceDir, InstallOptions{HomeDir: <os.UserHomeDir(), else $HOME>}, runner, DetectorFunc(exec.LookPath))`.
`InstallWithHome(id, ws, home, runner, detector)` =
`InstallWithOptions(id, ws, InstallOptions{HomeDir: home}, runner, detector)`.
`workspaceDir` is accepted and ignored.

`InstallWithOptions`:

1. `runner == nil` → zero `Result`, `community tool runner is not configured`.
2. Unknown ID → zero `Result`, `unknown community tool "<id>"`. (A known ID
   that is not CodeGraph would give `community tool "<id>" is not supported`.)
   Both checks happen before anything is detected.
3. `Result.Tool = id`. `before := DetectStatus(id, home, detector)`;
   `StatusBefore` points at it.
4. **Version probe.** Only when `before.CLI` is available and `CLIPath` is not
   blank: call `codeGraphInstalledVersion(before.CLIPath)` once, with the
   resolved path. The CLI is **stale** when the probe reports a version and
   that version is less than `1.4.1` (3.7). No version → not stale.
5. **Snapshot** every path of `CodeGraphManagedPaths(home)` (failure →
   `snapshot CodeGraph path "<path>": <cause>` with the partial result).
6. **Short-circuit.** When the CLI is not stale, `ForceCommunityTools` is
   false, and either `before.CodeGraphReconcileSatisfied()` or the situation
   is *repairable* — CLI available, at least one detected agent is not
   configured, and every such agent already has wiring (it only lacks
   guidance):
   - run `InjectCodeGraphGuidanceIfSelected(home, [id])`;
   - `StatusAfter` = a fresh `DetectStatus`; check the post-condition;
   - append one manual action — when guidance changed:
     `CodeGraph is already available and MCP-configured. Agent guidance was updated so enabled agents lazily initialize project indexes when needed.`
     otherwise:
     `CodeGraph is already available and configured for all detected supported agents. No changes were needed.`
   - return. No command runs.
7. **Targets.** The sorted, de-duplicated target names of the selected
   compatible agents (`["claude"]` or none).
8. **Blind fallback.** If the CLI is available **and stale** and there are
   targets: drop them (the older binary may reject the names) and remember the
   *gap hint*
   ``CodeGraph <installed> is older than the 1.4.1 target contract lsh is written against, so agent targets were left to CodeGraph's own detection. Run `npm install -g @colbymchenry/codegraph@latest` (or `pnpm add -g @colbymchenry/codegraph@latest`) and rerun lsh to get explicit target selection.``
9. **Command plan.**

   | CLI before | Stale | Force | Targets (after step 8) | Commands |
   |---|---|---|---|---|
   | missing | – | any | some | package install, target wiring |
   | missing | – | any | none | package install |
   | available | no | no | some | target wiring |
   | available | no | yes | some | package install, target wiring |
   | available | no | yes | none | package install |
   | available | yes | any | none (dropped or never there) | package install, blind wiring |

   Whenever a package install is planned, the package manager comes from
   `CodeGraphCommandsForDetectorAndTargets(DetectorFunc(codeGraphPackageLookPath), targets)`
   — **not** from the `detector` argument. If that fails, return the error
   with the result so far; the gap hint, when set, is appended to
   `ManualActions`; **no rollback** runs (nothing was changed yet).
10. **Run.** For each command in order: append its space-joined text to
    `CommandsRun`, then `runner.Run(name, args...)`. A failure → rollback with
    `run "<command text>": <cause>` (cause wrapped). After the **first**
    command, when the CLI was missing at step 3: `StatusAfter` = a fresh
    `DetectStatus`, and if the CLI is still not available → rollback with
    `CodeGraph package installation did not leave a runnable codegraph CLI available`.
11. `InjectCodeGraphGuidanceIfSelected(home, [id])` (failure → rollback with
    that error).
12. `StatusAfter` = a fresh `DetectStatus`; post-condition (failure →
    rollback).
13. Manual actions: when targets were dropped in step 8, first
    `CodeGraph was upgraded from <installed>, which is older than the 1.4.1 target contract lsh is written against, so agent targets were left to CodeGraph's own detection on this run; rerun lsh to restore explicit target selection.`
    then always
    `CodeGraph CLI was installed and supported agents were connected. Project indexes will be created automatically when an enabled agent opens inside a project.`

**Post-condition** (`validateCodeGraphInstallStatus`): `nil` for a status of
another tool; CLI not available →
`CodeGraph install did not leave the codegraph CLI available`; detected agents
that are not configured →
`CodeGraph install did not configure detected supported agents: <names joined by ", ">`.

**Rollback** (`snapshotCodeGraphPaths` / `restoreCodeGraphPaths`): the gap
hint, when set, is appended to `ManualActions`; then every snapshotted path is
put back — a path that did not exist is removed (its directory stays), a path
that was a regular file gets its bytes and mode back (parents recreated with
`0755`), a path that was a directory was never snapshotted. Restoring is
best-effort over all paths and repeatable. The original error is returned
with the result (`CommandsRun`, `StatusBefore`, possibly `StatusAfter`); if
restoring failed too the error is
`<cause>; rollback CodeGraph configuration: <restore error>` (cause wrapped).
Snapshot failure text: `snapshot CodeGraph path "<path>": <cause>`; restore
failure for a created file:
`remove candidate-created CodeGraph file "<path>": <cause>`.

### 3.7 Version helpers

- `codeGraphInstalledVersion(cliPath)` (default implementation): a blank path
  → `("", false)`. Otherwise run `<cliPath> --version` with a 10-second
  deadline (and a 2-second grace for lingering pipes), capture stdout and
  stderr together, and — unless the command failed **and** printed nothing —
  parse the output. A non-zero exit with output is still parsed.
- `parseCodeGraphVersion(output)`: the first match of digits followed by one
  or more `.digits` groups; none → `("", false)`.
  `"┌  CodeGraph v0.9.3"` → `0.9.3`; `"version 12"` → none;
  `"1.2.3.4-beta"` → `1.2.3.4`.
- `codeGraphVersionLess(a, b)`: trim spaces and one leading `v`, split on
  `.`, read numeric components until the first that is not an integer, treat
  missing components as 0, compare left to right. `1.4 < 1.4.1`,
  `1.4 == 1.4.0`, `1.10.0 > 1.9.9`, `"" < 1.4.1`, `1.x.9 < 1.0.1`.

### 3.8 Error summary

| Condition | Error text |
|---|---|
| nil runner | `community tool runner is not configured` |
| unknown tool | `unknown community tool "<id>"` |
| no package manager | ``CodeGraph installation requires either `npm` or `pnpm` in PATH`` |
| pnpm not set up | the two `CodeGraph installation found pnpm, …` messages of 3.1 |
| command failed | `run "<command>": <cause>` |
| package install left no CLI | `CodeGraph package installation did not leave a runnable codegraph CLI available` |
| post-condition | `CodeGraph install did not leave the codegraph CLI available`, `CodeGraph install did not configure detected supported agents: <names>` |
| guidance | `inject CodeGraph guidance for <agent>: <cause>`; cause e.g. `read "<path>": <os error>` |
| snapshot / rollback | `snapshot CodeGraph path "<path>": <cause>`, `<cause>; rollback CodeGraph configuration: <restore error>` |

## 4. Files and formats

| File | Written | Format |
|---|---|---|
| `<home>/.claude/rules/lsh-codegraph.md` | by this package | `CodeGraphGuidanceMarkdown()` + `"\n"`, mode `0644` on creation |
| `<home>/.claude/CLAUDE.md` | cleaned only | managed block `<!-- lsh:codegraph-guidance -->` … `<!-- /lsh:codegraph-guidance -->` and legacy block `<!-- CODEGRAPH_START -->` … `<!-- CODEGRAPH_END -->` are removed |
| `<home>/.claude.json` | by the external `codegraph install` only; read here | `{"mcpServers":{"codegraph":{"command":"codegraph", …}}}` |
| `<home>/.lsh/state.json` | read through `internal/agents` | `{"installed_agents":["claude-code"], "selection_configured": bool}` |

External commands (through the runner): exactly the four shapes of 3.1.

## 5. Tests and file placement

Existing internal tests: `tool_test.go`, `codegraph_contract_test.go`,
`codegraph_version_test.go`, `guidance_rule_test.go`, and an empty
`codegraph_native_test.go`.

Added: `communitytool_contract_test.go` (**internal** package
`communitytool`, 39 tests). It is internal because installs can only be kept
away from real binaries through `codeGraphInstalledVersion`,
`codeGraphPackageLookPath` and `codeGraphPnpmGlobalBin`.

`.deadcode-baseline.txt` lists `CodeGraphCommands` and
`CodeGraphCommandsForDetector` for `tool.go` (used by tests only): keep both
names in `tool.go` or update the baseline with the ratchet script.

### Not pinned by a test

- The default bodies of `codeGraphInstalledVersion` and
  `codeGraphPnpmGlobalBin` (they start `codegraph --version` / `pnpm bin -g`),
  and `Install`'s use of the real home and `PATH` beyond its two argument
  errors.
- A nil detector (falls back to the real `PATH`).
- Snapshot and restore failures, and the combined
  `…; rollback CodeGraph configuration: …` error (need permission fixtures).
- The non-Claude branches of 3.3 and 3.5 (no such adapter is registered).
- `community tool "<id>" is not supported` (no second definition exists).

## 6. Defects and oddities (pinned as-is)

1. **`Files` names the prompt file, not the rule file.** For Claude the
   injector reports `CLAUDE.md` even when it only wrote the rule and
   `CLAUDE.md` does not exist; callers' changed-file accounting relies on
   `CodeGraphManagedPaths` instead.
2. **Blank-line runs are collapsed in the whole prompt file** by the legacy
   cleaner, also when the file has no CodeGraph text, so a file with three
   consecutive newlines is rewritten on the first injection.
3. **Blank lines around removed upstream lines disappear**, including the
   blank line before the next heading (`…second note\n## Other`).
4. **A cleaned file can lose its final newline** (`top`) or become empty; it
   is never deleted.
5. **The rule file counts as managed guidance regardless of selection**,
   while prompt markers count only for selected agents.
6. **The package manager is taken from a package variable, not from the
   `detector` argument**; the argument only finds `codegraph`.
7. **`workspaceDir` is unused** by all three install entry points.
8. **Wiring detection is strict JSON**: a `~/.claude.json` with a comment, or
   a `codegraph` server registered by absolute path, reads as "not wired", and
   install then fails its post-condition after running the tool.
9. **Guidance detection ignores content of the rule file** and matches the
   prompt file case-insensitively.
10. **No rollback when the package manager lookup fails** (nothing changed
    yet), unlike every later failure.
11. **`AgentStatusPending` is never produced.**
12. **The short-circuit for "no agents detected"** reports that everything is
    configured for all detected agents, although there are none.
13. **A stale CLI with no detected agent** still runs `codegraph install --yes`
    after the upgrade, letting the tool pick agents itself.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/components/communitytool/codegraph_contract_test.go` | deleted; covered by `internal/components/communitytool/communitytool_contract_test.go` |
| `internal/components/communitytool/codegraph_native_test.go` | deleted; covered by `internal/components/communitytool/communitytool_contract_test.go` |
| `internal/components/communitytool/codegraph_version_test.go` | deleted; covered by `internal/components/communitytool/communitytool_contract_test.go` |
| `internal/components/communitytool/guidance_rule_test.go` | deleted; covered by `internal/components/communitytool/communitytool_contract_test.go` |
| `internal/components/communitytool/tool_test.go` | deleted; covered by `internal/components/communitytool/communitytool_contract_test.go` |
