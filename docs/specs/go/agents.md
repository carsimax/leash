# Package `internal/agents` — behavior specification

Import path: `github.com/gentleman-programming/gentle-ai/v5/internal/agents`

Related specifications: `agents-claude.md` (the only adapter),
`capabilitymanifest.md` (the manifest type re-exported here), `state.md`
(install state read by the selection functions), `system.md`
(`PlatformProfile`, `ScanConfigs`), `model.md` (identifier types).

## 1. Purpose

The seam between "which coding agent is this" and "what do components do".
The package owns:

1. the `Adapter` interface every agent integration implements, and one
   optional interface adapters may add;
2. a factory that builds the adapter for an agent identifier, and a registry
   that holds one adapter and one validated capability manifest per agent;
3. the check that an adapter's yes/no capability answers agree with its
   canonical capability manifest;
4. discovery: which registered agents are present on this machine, and which
   of those the user selected at install time;
5. a filter that says whether an adapter's native settings file is JSON.

Only one agent exists in this build: Claude Code (`model.AgentClaudeCode`,
value `"claude-code"`). The package itself resolves no path: every path comes
from an adapter. It reads no environment variable itself; the install state it
consults is located by `internal/state`, which honors `LSH_HOME` (3.6).

Imports: standard library (`context`, `errors`, `fmt`, `os`, `path/filepath`,
`slices`, `strings`), `internal/agents/capabilitymanifest`,
`internal/agents/claude`, `internal/model`, `internal/state`,
`internal/system`. It must not import any `internal/components/*` or
`internal/cli` package (they import this one).

### Importers and the identifiers they use

| Importer | Production code | Test code |
|---|---|---|
| `internal/cli` | `Adapter`, `NewAdapter`, `NewDefaultRegistry`, `DiscoverInstalled`, `ReadSelectionScope`, `SelectionScopeConfigured`, `SelectionScopeUnavailable` | `Adapter`, `NewAdapter`, `NewDefaultRegistry` |
| `internal/components/agentguidance` | `Adapter`, `NewAdapter` | `NewAdapter` |
| `internal/components/agenthooks` | `Adapter` | `Adapter`, `NewAdapter` |
| `internal/components/communitytool` | `Adapter`, `Registry`, `NewDefaultRegistry`, `DiscoverInstalled`, `DiscoverSelected`, `InstalledAgent`, `EffectiveCodeGraphWiringDetector` | same |
| `internal/components/engram` | `Adapter`, `NewAdapter` | `Adapter` |
| `internal/components/permissions` | `Adapter` | `Adapter` |
| `internal/components/persona` | `Adapter` | `Adapter`, `NewAdapter` |
| `internal/components/reviewassets` | `Adapter` | `Adapter`, `NewAdapter` |
| `internal/components/skills` | `Adapter` | `Adapter`, `NewAdapter`, `NewDefaultRegistry`; **declares its own full implementation of `Adapter`** in `inject_test.go` |
| `internal/components/uninstall` | `Adapter`, `Registry`, `NewDefaultRegistry`, `JSONSettingsPath` | `Adapter` |
| `internal/tui` | `SelectionScopeFromInstallState`, `SelectionScopeConfigured` | — |
| `internal/update/upgrade` | `Adapter`, `NewDefaultRegistry`, `DiscoverInstalled`, `ReadSelectionScope`, all three `SelectionScope*` constants | `NewDefaultRegistry` |
| `internal/components` (tests only) | — | `Adapter` |
| `e2e/organicruntime` (tests only) | — | `NewAdapter` |

Usage volume across the repository: `Adapter` about 88 references,
`NewAdapter` 67, `NewDefaultRegistry` 19, `DiscoverSelected` 6,
`DiscoverInstalled` 3, the rest one to three each.

Adapter methods importers call (through the interface): `Agent` (most),
`SettingsPath`, `SubAgentsDir`, `SystemPromptFile`, `SkillsDir`,
`SupportsSystemPrompt`, `SupportsSkills`, `SupportsOutputStyles`,
`GlobalConfigDir`, `OutputStyleDir`, `MCPConfigPath`, `MCPStrategy`,
`SystemPromptStrategy`, `SupportsMCP`, `EmbeddedSubAgentsDir`,
`SupportsSubAgents`, `CommandsDir`, plus `Detect` and `InstallCommand` in
`internal/cli`. Registry methods called: `Get`, `SupportedAgents`,
`CapabilityManifest`.

Importers also assert adapters against interfaces they declare themselves
(for example a `ClaudeModelID(model.ClaudeModelAlias) string` method in
`internal/components/reviewassets`); see `agents-claude.md`.

Exported but used only inside the package and by its tests today:
`Capability`, `CapabilityNotSupportedError`, `ErrCapabilityNotSupported`,
`ConfigRootsForBackup`, `Registry.Register`, `Registry.CapabilityManifest`,
`ResolveCapabilityManifest`, `CapabilityManifestProvider`, the manifest
aliases and constants, and the error sentinels. They are tested API and stay.

## 2. Exported API

Because `internal/components/skills/inject_test.go` and this package's own
tests implement `Adapter`, its method set must stay **exactly** as below: no
method added, removed, renamed or re-typed.

```go
type Capability string

type Adapter interface {
	Agent() model.AgentID
	Tier() model.SupportTier
	Detect(ctx context.Context, homeDir string) (installed bool, binaryPath string, configPath string, configFound bool, err error)
	InstallCommand(profile system.PlatformProfile) ([][]string, error)
	GlobalConfigDir(homeDir string) string
	SystemPromptDir(homeDir string) string
	SystemPromptFile(homeDir string) string
	SkillsDir(homeDir string) string
	SettingsPath(homeDir string) string
	SystemPromptStrategy() model.SystemPromptStrategy
	MCPStrategy() model.MCPStrategy
	MCPConfigPath(homeDir string, serverName string) string
	SupportsOutputStyles() bool
	OutputStyleDir(homeDir string) string
	SupportsSlashCommands() bool
	CommandsDir(homeDir string) string
	SupportsSubAgents() bool
	SubAgentsDir(homeDir string) string
	EmbeddedSubAgentsDir() string
	SupportsSkills() bool
	SupportsSystemPrompt() bool
	SupportsMCP() bool
}

type EffectiveCodeGraphWiringDetector interface {
	EffectiveCodeGraphWiring(homeDir string) (path string, configured bool)
}

type CapabilityManifestProvider interface {
	CapabilityManifest() capabilitymanifest.AgentCapabilityManifest
}

// Aliases (declared with =), not new types.
type AgentCapabilityManifest    = capabilitymanifest.AgentCapabilityManifest
type AgentFeatureClaims         = capabilitymanifest.AgentFeatureClaims
type ImplementationRoutingFacts = capabilitymanifest.ImplementationRoutingFacts
type ContractID                 = capabilitymanifest.ContractID
type ContractExposure           = capabilitymanifest.ContractExposure

const (
	AgentCapabilityManifestV1         = capabilitymanifest.SchemaV1                          // "lsh.agent-capability-manifest/v1"
	ContractWorkRoutingV1             = capabilitymanifest.ContractWorkRoutingV1             // "lsh.work-routing/v1"
	ContractImmutableReviewExecutorV1 = capabilitymanifest.ContractImmutableReviewExecutorV1 // "lsh.immutable-review-executor/v1"
	ContractExposureDormant           = capabilitymanifest.ContractExposureDormant           // "dormant"
	ContractExposureAdvertised        = capabilitymanifest.ContractExposureAdvertised        // "advertised"
)

var (
	ErrCapabilityNotSupported        = errors.New("capability not supported")
	ErrAgentNotSupported             = errors.New("agent not supported")
	ErrDuplicateAdapter              = errors.New("adapter already registered")
	ErrCapabilityManifestUnavailable = errors.New("agent capability manifest unavailable")
	ErrCapabilityManifestMismatch    = errors.New("agent capability manifest mismatch")
)

type CapabilityNotSupportedError struct {
	Agent      model.AgentID
	Capability Capability
}
func (e CapabilityNotSupportedError) Error() string
func (e CapabilityNotSupportedError) Is(target error) bool

type AgentNotSupportedError struct {
	Agent model.AgentID
}
func (e AgentNotSupportedError) Error() string
func (e AgentNotSupportedError) Is(target error) bool

func NewAdapter(agent model.AgentID) (Adapter, error)
func NewDefaultRegistry() (*Registry, error)

type Registry struct { /* unexported fields */ }
func NewRegistry(adapters ...Adapter) (*Registry, error)
func (r *Registry) Register(adapter Adapter) error
func (r *Registry) Get(agent model.AgentID) (Adapter, bool)
func (r *Registry) CapabilityManifest(agent model.AgentID) (AgentCapabilityManifest, bool)
func (r *Registry) SupportedAgents() []model.AgentID

func ResolveCapabilityManifest(adapter Adapter) (AgentCapabilityManifest, error)

func JSONSettingsPath(homeDir string, adapter Adapter) string

type InstalledAgent struct {
	ID        model.AgentID
	ConfigDir string
}
func DiscoverInstalled(reg *Registry, homeDir string) []InstalledAgent
func ConfigRootsForBackup(reg *Registry, homeDir string) []string

type SelectionScopeMode uint8
const (
	SelectionScopeFilesystemFallback SelectionScopeMode = 0 // the zero value
	SelectionScopeConfigured         SelectionScopeMode = 1
	SelectionScopeUnavailable        SelectionScopeMode = 2
)
type SelectionScope struct {
	Mode     SelectionScopeMode
	AgentIDs []model.AgentID
}
func SelectionScopeFromInstallState(s state.InstallState) SelectionScope
func ReadSelectionScope(homeDir string) SelectionScope
func DiscoverSelected(reg *Registry, homeDir string) []InstalledAgent
```

Exported identifiers: 46 (10 types and 5 type aliases, 5 error variables,
8 constants, 10 functions, 8 methods).

Both error types have value receivers and are returned as values (not
pointers); `errors.As` into a value of the type must keep working.

### Unexported identifiers the package's own tests use

| Identifier | Shape | Used by |
|---|---|---|
| `defaultAgentIDs` | package variable, `[]model.AgentID`, the agents `NewDefaultRegistry` builds, in order: exactly `model.AgentClaudeCode` | `settings_path_test.go` ranges over it |

No other unexported identifier is referenced by tests.

### Names declared by this package's test files (do not reuse in non-test code)

Internal tests (`package agents`): `mockAdapter`, `stubAdapter`,
`newStubRegistry`, `manifestlessAdapter`, `tamperedManifestAdapter`,
`projectionMismatchAdapter`, `settingsPathAdapter`,
`adapterForbiddenConstructionPatterns`,
`adapterForbiddenConstructionPackageDirs`, `productionAdapterFiles`,
`scanAdapterForbiddenConstructions`, `scanAdapterForbiddenConstructionsFile`.
The external contract test (`package agents_test`) declares its own names and
cannot collide.

## 3. Behavior

### 3.1 Error types

| Expression | Result |
|---|---|
| `AgentNotSupportedError{Agent: a}.Error()` | `agent "<a>" is not supported in MVP` (`<a>` quoted as Go's `%q` does) |
| `AgentNotSupportedError{}.Is(t)` | true only when `t` is `ErrAgentNotSupported` (identity comparison) |
| `CapabilityNotSupportedError{Agent: a, Capability: c}.Error()` | `agent "<a>" does not support capability "<c>"` (both `%q`) |
| `CapabilityNotSupportedError{}.Is(t)` | true only when `t` is `ErrCapabilityNotSupported` |

Neither type matches the other's sentinel. Nothing in the package returns
`CapabilityNotSupportedError` today.

### 3.2 Factory

`NewAdapter(agent)`:

- `"claude-code"`: a **new** `*claude.Adapter` from `claude.NewAdapter()` on
  every call (two calls give different pointers), nil error.
- anything else, including `""`, different capitalization, surrounding
  spaces and every retired agent name (`cursor`, `kiro-ide`, `kimi`,
  `qwen-code`, `windsurf`, `kilocode`, `vscode-copilot`,
  `github-copilot-cli`, `openclaw`, `openclaw-beta`, `trae-ide`, `hermes`,
  `conductor`, `opencode`, `pi`, `codex`, `gemini`): a nil interface value
  and `AgentNotSupportedError{Agent: agent}`.

`NewDefaultRegistry()` builds one adapter per entry of `defaultAgentIDs`
through `NewAdapter` and registers them through `NewRegistry`. Result today:
a registry whose `SupportedAgents()` is exactly `["claude-code"]`, whose
adapter is a `*claude.Adapter`, and whose stored manifest is the canonical
Claude Code manifest. Failure wrapping (unreachable today): an adapter
construction error is wrapped as `create <agent> adapter: <cause>` and a
registry error as `create registry: <cause>`, both with `%w`. Each call
returns an independent registry.

### 3.3 Registry

A registry maps an agent identifier to one adapter and to the manifest that
was validated when the adapter was registered. It is not safe for concurrent
mutation; callers build it once and then only read.

`NewRegistry(adapters...)` starts empty and registers the arguments in order.
On the first failure it returns a nil registry and that error unchanged.
With no arguments it returns an empty, usable registry.

`Register(adapter)`, checks in this order:

1. nil interface value: error with the exact text `adapter is nil`.
2. An adapter is already stored under `adapter.Agent()`: error
   `adapter already registered: <agent>` (agent unquoted), wrapping
   `ErrDuplicateAdapter`. The stored adapter is kept.
3. `ResolveCapabilityManifest(adapter)` fails: error
   `register adapter "<agent>": <cause>` (agent `%q`), wrapping the cause.
4. Otherwise store adapter and manifest; return nil.

A failed registration changes nothing. The duplicate check comes before the
manifest check.

`Get(agent)` returns the stored adapter and true, or a nil interface and
false. `CapabilityManifest(agent)` returns the stored manifest and true, or
the zero manifest and false. `SupportedAgents()` returns a fresh, non-nil
slice of the registered identifiers sorted ascending as strings (empty
registry: length 0, non-nil); mutating it does not affect the registry.

### 3.4 `ResolveCapabilityManifest(adapter)`

Returns the adapter's manifest after proving it is canonical and that the
adapter's boolean answers agree with it. On any failure the returned manifest
is the zero value. Checks in order; the first failure wins:

| # | Condition | Error text | `errors.Is` |
|---|---|---|---|
| 1 | `adapter` is a nil interface | exactly the sentinel `ErrCapabilityManifestUnavailable` (returned bare, `==` comparable) | `ErrCapabilityManifestUnavailable` |
| 2 | adapter does not implement `CapabilityManifestProvider` | `agent capability manifest unavailable: "<agent>"` | `ErrCapabilityManifestUnavailable` |
| 3 | `manifest.Validate()` returns an error | `agent capability manifest mismatch for "<agent>": <validation text>` | `ErrCapabilityManifestMismatch` only; the validation error is formatted as text, **not** wrapped |
| 4 | `manifest.AgentID != adapter.Agent()` | `agent capability manifest mismatch: adapter "<agent>" returned manifest for "<manifest agent>"` | `ErrCapabilityManifestMismatch` |
| 5 | a boolean projection disagrees | `agent capability manifest mismatch for "<agent>": <Method>=<got>, manifest=<want>` | `ErrCapabilityManifestMismatch` |
| 6 | adapter has a `SupportsWorkflows() bool` method and it differs from `Features.Workflows` | `agent capability manifest mismatch for "<agent>": SupportsWorkflows=<got>, manifest=<want>` | `ErrCapabilityManifestMismatch` |
| 7 | adapter has no such method and `Features.Workflows` is true | `agent capability manifest mismatch for "<agent>": workflows claimed without a compatibility projection` | `ErrCapabilityManifestMismatch` |

`<agent>` is `adapter.Agent()` quoted with `%q`; booleans print as `true` /
`false`. Validation text for step 3 comes from `capabilitymanifest`
(`agent capability manifest for "<id>" is not canonical` or
`unsupported agent capability manifest: "<id>"`).

Projections for step 5, compared in this order (the first mismatch is the
one reported):

| Order | Adapter method | Manifest field |
|---|---|---|
| 1 | `SupportsOutputStyles` | `Features.OutputStyles` |
| 2 | `SupportsSlashCommands` | `Features.SlashCommands` |
| 3 | `SupportsSubAgents` | `Features.FileSubAgents` |
| 4 | `SupportsSkills` | `Features.Skills` |
| 5 | `SupportsSystemPrompt` | `Features.SystemPrompt` |
| 6 | `SupportsMCP` | `Features.MCP` |

The workflow method is detected structurally (any adapter with that method),
not through an exported interface. `CapabilityManifest()` is called on the
adapter at least once; adapters must tolerate repeated calls.

### 3.5 `JSONSettingsPath(homeDir, adapter)`

Returns `adapter.SettingsPath(homeDir)` unchanged when the final extension of
that path (as `filepath.Ext` defines it: from the last dot of the last path
element), compared case-insensitively, is `.json` or `.jsonc`; otherwise the
empty string. No file-system access; `homeDir` is only passed through.

| Native settings path | Result |
|---|---|
| `/h/.claude/settings.json` | same path |
| `/h/settings.JSON`, `/h/opencode.JsonC`, `/h/settings.jsonc` | same path |
| `/h/.json`, `settings.json` (relative) | same path |
| `/h/config.toml`, `/h/config.yaml`, `/h/settings.json.bak`, `/h/settings.json5` | `` |
| `/h/settings`, `/h/dir.json/settings`, `/h/settings.json/`, `/h/settings.json ` (trailing space), `` | `` |

For the Claude adapter the result always equals `SettingsPath`.

### 3.6 Selection scope

`SelectionScopeFromInstallState(s)`:

1. Walk `s.InstalledAgents` in order. Keep an entry when `NewAdapter` accepts
   it (today: exactly the string `claude-code`); drop every other entry.
   Order is kept and duplicates are **not** removed.
2. If `s.InstalledAgents` had at least one entry (before filtering) or
   `s.SelectionConfigured` is true: mode `SelectionScopeConfigured` with the
   kept identifiers (possibly none).
3. Otherwise: mode `SelectionScopeFilesystemFallback`, `AgentIDs` nil.

| `InstalledAgents` | `SelectionConfigured` | Mode | `AgentIDs` |
|---|---|---|---|
| nil or empty | false | fallback (0) | nil |
| nil or empty | true | configured (1) | none |
| `[claude-code]` | either | configured | `[claude-code]` |
| `[cursor, claude-code, kiro-ide]` | false | configured | `[claude-code]` |
| `[windsurf, kimi]` | false | configured | none |
| `[claude-code, claude-code]` | false | configured | `[claude-code, claude-code]` |
| `[Claude-Code, "", " claude-code"]` | false | configured | none |

Whether an empty `AgentIDs` in configured mode is nil or a non-nil empty
slice is not part of the contract; callers only range over it or take its
length.

`ReadSelectionScope(homeDir)` calls `state.Read(homeDir)`:

| `state.Read` outcome | Result |
|---|---|
| error for which `os.IsNotExist` is true (no `state.json`) | fallback, `AgentIDs` nil |
| any other error (malformed JSON, a directory at the path, permission) | `SelectionScopeUnavailable`, `AgentIDs` nil |
| success | `SelectionScopeFromInstallState(state)` |

The state file is `<homeDir>/.lsh/state.json`, or `<LSH_HOME>/state.json`
when the environment variable `LSH_HOME` is a non-empty absolute path (then
`homeDir` is ignored); see `state.md` 3.1. Nothing is written.

### 3.7 Discovery

`DiscoverInstalled(reg, homeDir)` — for each identifier of
`reg.SupportedAgents()`, in that (sorted) order:

1. Call `adapter.Detect(ctx, homeDir)` once with a non-nil, never-cancelled
   context. Skip the agent when it returns an error, or when both `installed`
   and `configFound` are false. The binary path and config path that `Detect`
   reports are ignored.
2. Take `dir := adapter.GlobalConfigDir(homeDir)`. Skip when it is empty.
3. Skip unless `dir` exists and is a directory, following symbolic links
   (`os.Stat` semantics): a regular file, a missing path, a dangling link or
   any stat error skips.
4. Otherwise append `InstalledAgent{ID: id, ConfigDir: dir}` (`dir` exactly
   as the adapter returned it, not resolved or cleaned).

Returns nil when nothing qualifies. No process is started and nothing is
written. A nil registry is a programming error (panics).

For the default registry: `[{claude-code, <homeDir>/.claude}]` exactly when
`<homeDir>/.claude` is a directory (or a link to one); whether the `claude`
binary is on `PATH` does not change the outcome.

`ConfigRootsForBackup(reg, homeDir)` returns the `ConfigDir` of every entry
of `DiscoverInstalled`, in order, without repeating a directory already
listed (exact string comparison). Always a non-nil slice, possibly empty.

`DiscoverSelected(reg, homeDir)` — the entry point for code that writes
managed files:

| `ReadSelectionScope(homeDir).Mode` | Result |
|---|---|
| unavailable | nil, **without** calling `Detect` or touching the config directories |
| fallback | `DiscoverInstalled(reg, homeDir)` unchanged |
| configured | the entries of `DiscoverInstalled` whose `ID` is in `AgentIDs`, in discovery order; nil when none |

So: an installed but unselected agent is never returned; a selected but
absent agent is never returned; a selection consisting only of retired agents
or an explicitly empty selection returns nothing.

### 3.8 Determinism, concurrency, side effects

All functions are synchronous. The only I/O is `os.Stat` on config
directories and the state read. No logging, no globals mutated, no clock.

## 4. Data formats

The package defines no file format. It reads `state.json` through
`internal/state` (format in `state.md` 4.1); only two members matter here:

```json
{
  "installed_agents": ["claude-code", "cursor"],
  "selection_configured": true
}
```

gives `SelectionScope{Mode: SelectionScopeConfigured, AgentIDs: ["claude-code"]}`.

## 5. Test inventory and file placement

Existing internal tests (`package agents`), which must keep compiling and
passing unchanged:

- `registry_test.go` (declares `mockAdapter`): `TestRegistryRejectsDuplicateAgent`,
  `TestFactoryReturnsMVPAdapters`, `TestDefaultRegistryIncludesAllAgents`,
  `TestFactoryRejectsUnsupportedAgent`.
- `factory_test.go`: `TestDefaultRegistrySupportedAgentsMatchesFactoryAgents`,
  `TestFactoryRejectsRetiredAgents`,
  `TestScanConfigsAgreesWithAdapterGlobalConfigDir` (every registered
  adapter's `GlobalConfigDir(home)` must equal the path `system.ScanConfigs`
  reports for that agent).
- `capability_manifest_test.go`: `TestDefaultRegistryManifestsMatchEveryAdapterProjection`,
  `TestRegistryRejectsAdapterWithoutTypedManifest`,
  `TestRegistryRejectsWeakenedRoutingManifest`,
  `TestRegistryRejectsLegacyProjectionMismatch`.
- `discovery_test.go` (declares `stubAdapter`, `newStubRegistry`): six
  `TestDiscoverInstalled_*` / `TestConfigRootsForBackup_*` tests and
  `TestReadSelectionScope`.
- `settings_path_test.go` (uses `defaultAgentIDs`):
  `TestJSONSettingsPathKeepsOnlyJSONNativeSettings`,
  `TestJSONSettingsPathClassifiesExtensionCaseInsensitively`.
- `adapter_forbidden_construction_guard_test.go`: reads every non-test `.go`
  file in the sibling directories `claude/` and `pi/` (the latter does not
  exist) **as text** and fails when one contains any of these substrings:
  `--result-artifact`, `--expected-revision`, `--consent`,
  `--repository-context`, `--captured-results`, `ExpectedRevision`,
  `expected_revision`, `expected-revision`, `LineageID`, `lineage_id`,
  `TargetIdentity`, `target_identity`, `ReviewBinding`, `binding.json`,
  `lsh.sdd-review-binding`. It also fails if `claude/` has no production
  `.go` file. This constrains the text of the Claude adapter's sources,
  comments included.

Added characterization tests (`package agents_test`,
`agents_contract_test.go`): 17 test functions, 54 passing cases.

- `TestRegistryMatrixGolden` → `testdata/agents_matrix.golden` (flag
  `-update-agents-golden`): default registry contents and order; every
  adapter answer for 6 home values × 2 environments (`CLAUDE_CONFIG_DIR`
  unset / set); `NewAdapter` for 13 identifiers; `JSONSettingsPath` for 15
  paths; `SelectionScopeFromInstallState` for 11 states.
- `TestContractConstantsAndAliases`, `TestContractErrorTypes`,
  `TestContractNewAdapterBuildsTheClaudeAdapter`, `TestContractEmptyRegistry`,
  `TestContractRegisterStoresAdapterAndManifest`,
  `TestContractRegistryErrorText`,
  `TestContractResolveCapabilityManifestErrors` (12 cases, exact text),
  `TestContractResolveCapabilityManifestNilAdapter`,
  `TestContractManifestValidationErrorIsNotWrapped`,
  `TestContractResolveCapabilityManifestSuccess`,
  `TestContractDiscoverInstalledGates` (8 cases),
  `TestContractDiscoverInstalledReturnsNilWhenNothingFound`,
  `TestContractDiscoverInstalledDefaultRegistryIgnoresAFileAtTheConfigRoot`,
  `TestContractDiscoverSelected` (9 cases),
  `TestContractReadSelectionScopeDetails`,
  `TestContractOptionalInterfacesAreStructural`.

File placement constraints:

- `.deadcode-baseline.txt` lists, by file name and symbol:
  `internal/agents/discovery.go ConfigRootsForBackup`,
  `internal/agents/errors.go CapabilityNotSupportedError.Error`,
  `internal/agents/errors.go CapabilityNotSupportedError.Is`,
  `internal/agents/registry.go Registry.CapabilityManifest`. Keep those four
  symbols in files with those names, and add no other function unreachable
  from `cmd/lsh` (or regenerate the baseline on purpose).
- A comment in `internal/cli/doctor.go` refers to
  `internal/agents/*/adapter.go`; no test opens a file of this package by
  name.
- Current production files: `interface.go`, `errors.go`, `factory.go`,
  `registry.go`, `capability_manifest.go`, `settings_path.go`,
  `discovery.go`. Only `discovery.go`, `errors.go` and `registry.go` are
  name-constrained.

### Untestable today

- **Ordering with more than one agent** (`SupportedAgents` sort,
  `DiscoverInstalled` order, `ConfigRootsForBackup` de-duplication,
  `DiscoverSelected` filtering one of several): a registry accepts only
  adapters whose manifest is canonical, and a canonical manifest exists for
  one agent only, so a second entry cannot be registered through the public
  API.
- **Step 7 of 3.4** (workflows claimed without a projection): a manifest with
  `Workflows` true is never canonical, so step 3 always rejects it first.
- **Failure wrapping in `NewDefaultRegistry`**: neither failure can be
  provoked.

## 6. Improvement notes

Goals, not instructions; each changes observable behavior and needs its own
decision.

1. `AgentNotSupportedError` says "in MVP", a leftover. Goal: wording that
   matches a single-agent product. The text is user-visible through
   `internal/cli`, so change it together with whatever matches on it.
2. The registry cannot be exercised with more than one agent (see
   "Untestable today"). Goal: either drop the multi-agent machinery or make
   it testable.
3. `ResolveCapabilityManifest` flattens the validation cause to text. Goal:
   wrap it so callers can distinguish "unsupported agent" from "tampered".
4. `DiscoverInstalled` ignores the config path `Detect` reports and re-derives
   it from `GlobalConfigDir`, then stats it again. Goal: one source for the
   path and one stat.
5. `SelectionScopeFromInstallState` builds a throwaway adapter per stored
   name just to test membership, and keeps duplicates. Goal: a pure
   membership test and a de-duplicated list.
6. `Capability`, `CapabilityNotSupportedError` and `ErrCapabilityNotSupported`
   have no producer. Goal: remove them with their baseline entries, or use
   them.
7. The forbidden-construction guard still lists a `pi` directory. Goal: a
   guard whose scope matches the adapters that exist.

### Hazards to pin as they are

1. **The `Adapter` method set and every signature**: other packages implement
   it in tests.
2. **`DiscoverSelected` fails closed**: unreadable state returns nothing and
   probes nothing; a configured empty selection returns nothing even when the
   agent is installed. Widening either makes sync write into config the user
   did not select.
3. **Missing state means filesystem fallback** (legacy installs with no
   `state.json` still get synced).
4. **A non-empty stored selection is authoritative even when every entry is
   a retired agent** (the result is "nothing selected", not fallback).
5. **`DiscoverInstalled` never creates a directory and requires the config
   root to exist as a directory.**
6. **`GlobalConfigDir` must agree with `system.ScanConfigs`** for every
   registered agent.
7. **Exact error texts** in 3.1, 3.3 and 3.4 and their sentinels; the
   duplicate check runs before the manifest check.
8. **`JSONSettingsPath` classification**, including case-insensitivity and
   that `.json.bak` / `.json5` are not JSON.
9. **Numeric values of the three scope modes** and fallback being the zero
   value.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/agents/adapter_forbidden_construction_guard_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/agents/adapter_review_token_scan_test.go`, `internal/agents/agents_contract_test.go` |
| `internal/agents/capability_manifest_test.go` | deleted; covered by `internal/agents/agents_contract_test.go` |
| `internal/agents/discovery_test.go` | deleted; covered by `internal/agents/agents_contract_test.go` |
| `internal/agents/factory_test.go` | deleted; covered by `internal/agents/agents_contract_test.go` |
| `internal/agents/registry_test.go` | deleted; covered by `internal/agents/agents_contract_test.go` |
| `internal/agents/settings_path_test.go` | deleted; covered by `internal/agents/agents_contract_test.go` |
| `internal/components/skills/inject_test.go` | deleted; covered by `internal/components/skills/skills_contract_test.go` |

It also names 16 test functions that no longer exist, removed with the deleted files or renamed by the rewrite: `TestConfigRootsForBackup_`, `TestDefaultRegistryIncludesAllAgents`, `TestDefaultRegistryManifestsMatchEveryAdapterProjection`, `TestDefaultRegistrySupportedAgentsMatchesFactoryAgents`, `TestDiscoverInstalled_`, `TestFactoryRejectsRetiredAgents`, `TestFactoryRejectsUnsupportedAgent`, `TestFactoryReturnsMVPAdapters`, `TestJSONSettingsPathClassifiesExtensionCaseInsensitively`, `TestJSONSettingsPathKeepsOnlyJSONNativeSettings`, `TestReadSelectionScope`, `TestRegistryRejectsAdapterWithoutTypedManifest`, `TestRegistryRejectsDuplicateAgent`, `TestRegistryRejectsLegacyProjectionMismatch`, `TestRegistryRejectsWeakenedRoutingManifest`, `TestScanConfigsAgreesWithAdapterGlobalConfigDir`.
