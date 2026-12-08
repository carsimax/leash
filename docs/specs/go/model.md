# Package `internal/model` — behavior specification

Import path: `github.com/gentleman-programming/gentle-ai/v5/internal/model`

## 1. Purpose

The shared vocabulary of the installer: string-typed identifiers (agents,
components, skills, persona, preset, modes, community tools), the `Selection`
value that describes what one install or sync run should manage, the plan
value types, and the Claude model/effort rules that decide which model and
effort each managed sub-agent role is pinned to.

It is a leaf package. Production code may import **only the standard library**
(today: `fmt`, `maps`, `strings`); almost every other package imports it, so
any module-internal import would create a cycle. It performs no I/O, reads no
environment, starts nothing and holds no mutable state. Every function is
pure, deterministic and safe for concurrent use.

### Importers

Production importers (23 packages): `internal/agents`,
`agents/capabilitymanifest`, `agents/claude`, `app`, `catalog`, `cli`,
`components/agentguidance`, `components/agentguidance/legacypilot`,
`components/agenthooks`, `components/communitytool`, `components/engram`,
`components/permissions`, `components/persona`, `components/reviewassets`,
`components/skills`, `components/uninstall`, `installcmd`, `planner`,
`reviewerprovider`, `state`, `tui`, `tui/screens`, `update/upgrade`.
Test-only importers in addition: `e2e/organicruntime`, `internal/components`.
The package's own external tests import `internal/catalog` (which imports
this package's production code — legal only from the `model_test` package).

Usage per identifier (approximate reference counts across the repository,
tests included, to show what is load-bearing):

| Identifier(s) | Refs | How it is used |
|---|---|---|
| `AgentID`, `AgentClaudeCode` | ~570 / ~625 | Type of every agent parameter, map key, slice element; converted to and from `string`; the constant is compared and used as a map key and `switch` case |
| `ComponentID` and the seven `Component*` constants | ~320 + ~400 | Same pattern; `ComponentGGA`/`ComponentContext7` are only matched against persisted state for cleanup |
| `Selection` (and its fields and methods) | ~230 | Built with keyed literals, copied by value, mutated field by field, passed to planner/pipeline/state; never JSON-encoded directly (`internal/state` maps it to its own structs) |
| `SkillID` and the `Skill*` constants | ~120 + ~170 | Catalog and preset tables, directory names of installed skills (the string value is a path element) |
| `CommunityToolID`, `CommunityToolCodeGraph` | ~63 / ~87 | Selection membership, CLI flag values |
| `ClaudePhaseAssignment`, `ClaudeModelAlias`, `ClaudeEffort` and their constants | ~77 / ~61 / ~15 + ~190 | Keyed literals, `==` comparison, map values, rendered into agent frontmatter with `%s`/`string(...)` |
| `PersonaID`, `PersonaNeutral`, `PresetID`, `PresetFullGentleman`, `SDDModeID`, `SDDModeSingle`, `SDDModeMulti` | ~17/72, 18/22, 6/7/14 | Selection fields, persisted as their string values in `state.json` by `internal/state` |
| `SyncOverrides` | ~28 | Built by the TUI and CLI, read field by field |
| `SupportsReceiptDrivenDevelopment` | ~22 | Gate for review content per agent |
| `UninstallMode` + 4 constants, `EngramUninstallScope` + 2 constants | ~50, ~43 | CLI/TUI option values, `switch` cases |
| `SupportTier`, `TierFull`, `SystemPromptStrategy`, `StrategyMarkdownSections`, `MCPStrategy`, `StrategySeparateMCPFiles` | 5–8 each | Adapter method return types and catalog metadata |
| `ClaudeDefaultAssignments`, `ClaudeEffortsForModel`, `ClaudePhaseAssignmentsFromLegacy`, `DefaultComponents`, `ClaudeEffortAllowedForModel`, `ResolveClaudeAssignment`, `RenderClaudeODDAssignments` | 3–7 each | TUI model picker, state restore, guidance rendering, CLI defaults |
| `Plan`, `PlanStep`, `PlanStatus` + constants, `RunResult` + constants | 0 outside this package | Exported API with no current reader; must still exist with the values below |

## 2. Exported API

Everything below is exported and must keep its exact name, type and value.
All string-like types are **defined types with underlying type `string`**
(not aliases); the two strategy types have underlying type `int`. All
constants are **typed** constants of the type shown.

### 2.1 Identifier types and constants

```go
type AgentID string
const AgentClaudeCode AgentID = "claude-code"

type SupportTier string
const TierFull SupportTier = "full"

type ComponentID string
const (
	ComponentEngram     ComponentID = "engram"
	ComponentSDD        ComponentID = "sdd"
	ComponentSkills     ComponentID = "skills"
	ComponentPersona    ComponentID = "persona"
	ComponentPermission ComponentID = "permissions"
	ComponentGGA        ComponentID = "gga"      // retired; kept to recognise old state
	ComponentContext7   ComponentID = "context7" // retired; kept to recognise old state
)

type UninstallMode string
const (
	UninstallModePartial      UninstallMode = "partial"
	UninstallModeFull         UninstallMode = "full"
	UninstallModeFullRemove   UninstallMode = "full-remove"
	UninstallModeCleanInstall UninstallMode = "clean-install"
)

type EngramUninstallScope string
const (
	EngramUninstallScopeGlobal  EngramUninstallScope = "global"
	EngramUninstallScopeProject EngramUninstallScope = "project"
)

type SkillID string
const (
	SkillSDDInit           SkillID = "sdd-init"
	SkillSDDApply          SkillID = "sdd-apply"
	SkillSDDVerify         SkillID = "sdd-verify"
	SkillSDDExplore        SkillID = "sdd-explore"
	SkillSDDResearch       SkillID = "sdd-research"
	SkillSDDPropose        SkillID = "sdd-propose"
	SkillSDDSpec           SkillID = "sdd-spec"
	SkillSDDDesign         SkillID = "sdd-design"
	SkillSDDTasks          SkillID = "sdd-tasks"
	SkillSDDArchive        SkillID = "sdd-archive"
	SkillSDDOnboard        SkillID = "sdd-onboard"
	SkillGoTesting         SkillID = "go-testing"
	SkillCreator           SkillID = "skill-creator"
	SkillImprover          SkillID = "skill-improver"
	SkillJudgmentDay       SkillID = "lsh-judgment"
	SkillSkillRegistry     SkillID = "skill-registry"
	SkillChainedPR         SkillID = "chained-pr"
	SkillCognitiveDoc      SkillID = "cognitive-doc-design"
	SkillWorkUnitCommits   SkillID = "work-unit-commits"
	SkillRDDDefectWorkflow SkillID = "lsh-review-defect-workflow"
	SkillLshBench          SkillID = "lsh-bench"
	SkillTUIDesign         SkillID = "tui-design"
	SkillDebugging         SkillID = "lsh-debugging"
	SkillDiagnose          SkillID = "lsh-diagnose"
)

type PersonaID string
const PersonaNeutral PersonaID = "neutral"

type SystemPromptStrategy int
const StrategyMarkdownSections SystemPromptStrategy = 0

type MCPStrategy int
const StrategySeparateMCPFiles MCPStrategy = 0

type PresetID string
const PresetFullGentleman PresetID = "full-gentleman"

type SDDModeID string
const (
	SDDModeSingle SDDModeID = "single"
	SDDModeMulti  SDDModeID = "multi"
)

type CommunityToolID string
const CommunityToolCodeGraph CommunityToolID = "codegraph"
```

Meaning, for documentation only: the neutral persona is the only one
installed (older persisted values are normalised to it elsewhere); the
"full-gentleman" preset is the only preset; the markdown-sections strategy
means marker-delimited sections merged into the agent's prompt file; the
separate-files strategy means one MCP JSON file per server. The zero value of
each strategy type equals its only constant.

### 2.2 Claude model and effort

```go
type ClaudeModelAlias string
const (
	ClaudeModelFable  ClaudeModelAlias = "fable"
	ClaudeModelOpus   ClaudeModelAlias = "opus"
	ClaudeModelSonnet ClaudeModelAlias = "sonnet"
	ClaudeModelHaiku  ClaudeModelAlias = "haiku"
)
func (a ClaudeModelAlias) String() string
func (a ClaudeModelAlias) Valid() bool

type ClaudeEffort string
const (
	ClaudeEffortDefault ClaudeEffort = ""
	ClaudeEffortLow     ClaudeEffort = "low"
	ClaudeEffortMedium  ClaudeEffort = "medium"
	ClaudeEffortHigh    ClaudeEffort = "high"
	ClaudeEffortXHigh   ClaudeEffort = "xhigh"
	ClaudeEffortMax     ClaudeEffort = "max"
)
func (e ClaudeEffort) Valid() bool

type ClaudePhaseAssignment struct {
	Model  ClaudeModelAlias `json:"model"`
	Effort ClaudeEffort     `json:"effort,omitempty"`
}
func (a ClaudePhaseAssignment) Valid() bool

func ClaudeEffortsForModel(alias ClaudeModelAlias) []ClaudeEffort
func ClaudeEffortAllowedForModel(alias ClaudeModelAlias, effort ClaudeEffort) bool
func ResolveClaudeAssignment(legacy map[string]ClaudeModelAlias, phases map[string]ClaudePhaseAssignment, role string) ClaudePhaseAssignment
func RenderClaudeODDAssignments(legacy map[string]ClaudeModelAlias, phases map[string]ClaudePhaseAssignment) string
func ClaudePhaseAssignmentsFromLegacy(assignments map[string]ClaudeModelAlias) map[string]ClaudePhaseAssignment
func ClaudeDefaultAssignments() map[string]ClaudePhaseAssignment
```

`ClaudeEffort` has **no** `String` method; `ClaudeModelAlias` has one. All
methods use value receivers. `ClaudePhaseAssignment` must stay comparable
with `==` (tests and callers rely on it).

### 2.3 Selection, overrides, plan

```go
type Selection struct {
	Agents                 []AgentID
	Components             []ComponentID
	Skills                 []SkillID
	Persona                PersonaID
	Preset                 PresetID
	SDDMode                SDDModeID
	StrictTDD              bool
	ClaudeModelAssignments map[string]ClaudeModelAlias
	ClaudePhaseAssignments map[string]ClaudePhaseAssignment
	CommunityTools         []CommunityToolID
}
func (s Selection) HasCommunityTool(tool CommunityToolID) bool
func (s Selection) HasAgent(agent AgentID) bool
func (s Selection) HasComponent(component ComponentID) bool
func (s *Selection) EnsureComponent(component ComponentID)   // pointer receiver

type SyncOverrides struct {
	TargetAgents           []AgentID
	ClaudeModelAssignments map[string]ClaudeModelAlias
	ClaudePhaseAssignments map[string]ClaudePhaseAssignment
	SDDMode                SDDModeID
	StrictTDD              *bool
}

type PlanStatus string
const (
	PlanStatusPending   PlanStatus = "pending"
	PlanStatusRunning   PlanStatus = "running"
	PlanStatusSucceeded PlanStatus = "succeeded"
	PlanStatusFailed    PlanStatus = "failed"
)

type RunResult string
const (
	RunResultSkipped RunResult = "skipped"
	RunResultSuccess RunResult = "success"
	RunResultFailed  RunResult = "failed"
)

type PlanStep struct {
	ID     string
	Name   string
	Status PlanStatus
	Result RunResult
	Error  string
}

type Plan struct {
	ID        string
	Selection Selection
	Status    PlanStatus
	Steps     []PlanStep
}

func DefaultComponents() []ComponentID
func SupportsReceiptDrivenDevelopment(agent AgentID) bool
```

Field names, types and order are part of the contract (values are printed
with `%+v` and built with keyed literals everywhere). No struct other than
`ClaudePhaseAssignment` carries struct tags. Field semantics that callers
rely on (the package itself does not enforce them):

- `Selection.ClaudeModelAssignments`: role/phase name → model only (the
  historical form). `Selection.ClaudePhaseAssignments`: role/phase name →
  model plus effort (the current form).
- `SyncOverrides`: a nil map or nil `StrictTDD` or empty `SDDMode` means "no
  override"; a non-nil empty map means "reset to defaults"; `TargetAgents`
  forces a sync to include those agents.

There are no exported variables. Totals: 21 types, 63 constants (61 string,
2 integer), 8 functions, 8 methods.

### 2.4 Unexported names and tests

No test references an unexported identifier of this package. Test files in
the internal package `model` (`rdd_test.go`, `selection_test.go`) declare
only `Test…` functions, so there are no helper names to avoid. The existing
source has one unexported package-level name (`receiptDrivenDevelopmentAgents`);
nothing outside the package can see it and the rewrite may choose its own.
Test function names already taken in package `model`/`model_test`: every
`Test…` listed in section 5 (the rewrite adds no tests, so this only matters
if it does).

## 3. Behavior

### 3.1 `ClaudeModelAlias.String`, `ClaudeModelAlias.Valid`

`String` returns the underlying string unchanged, for any value.

`Valid` is true exactly for the four constants; exact, case-sensitive match.

| Input | `Valid()` |
|---|---|
| `fable`, `opus`, `sonnet`, `haiku` | true |
| `""`, `junk`, `FABLE`, `claude-fable-5` | false |

### 3.2 `ClaudeEffort.Valid`

True exactly for the six constants, **including the empty string** (which
means "inherit the session default, write no effort").

| Input | `Valid()` |
|---|---|
| `""`, `low`, `medium`, `high`, `xhigh`, `max` | true |
| `default`, `LOW`, `" low"`, `minimal`, `none` | false |

### 3.3 `ClaudeEffortsForModel(alias)`

The effort choices offered for a model, in display order. Returns a new
slice on every call (callers may modify it).

| `alias` | Result |
|---|---|
| any of the four valid aliases | `["", "low", "medium", "high", "xhigh", "max"]` |
| anything else, including `""` | `[""]` |

The first element is always the empty (default) effort.

### 3.4 `ClaudeEffortAllowedForModel(alias, effort)`

True when `effort` is a valid effort **and** is one of
`ClaudeEffortsForModel(alias)`.

| `alias` | `effort` | Result |
|---|---|---|
| valid alias | any of the six valid efforts | true |
| valid alias | `bogus`, `MAX` | false |
| invalid alias (`bogus`, `""`) | `""` | **true** |
| invalid alias | `low` … `max`, or invalid | false |

Note the third row: an unknown model still "allows" the default effort. The
model's own validity is checked separately by `ClaudePhaseAssignment.Valid`.

### 3.5 `ClaudePhaseAssignment.Valid`

True when the model is a valid alias and the effort is allowed for it — in
effect: model is one of the four aliases and effort is one of the six values.

| Value | `Valid()` |
|---|---|
| `{opus, ""}`, `{haiku, max}`, `{fable, xhigh}` | true |
| zero value, `{"", low}`, `{bogus, ""}`, `{opus, bogus}` | false |

### 3.6 `ClaudeDefaultAssignments()`

Returns a **new map on every call** (callers mutate it) with exactly these
13 entries, every one with effort `medium`:

| Role key | Model |
|---|---|
| `lsh-explore` | `haiku` |
| `lsh-work` | `sonnet` |
| `lsh-verify` | `opus` |
| `lsh-judge-a` | `opus` |
| `lsh-judge-b` | `sonnet` |
| `lsh-fix` | `sonnet` |
| `risk` | `opus` |
| `readability` | `sonnet` |
| `reliability` | `sonnet` |
| `resilience` | `sonnet` |
| `refuter` | `opus` |
| `validator` | `opus` |
| `default` | `sonnet` |

`default` is a fallback row for roles missing from the table; user interfaces
do not offer it as a role.

### 3.7 `ClaudePhaseAssignmentsFromLegacy(assignments)`

Converts a model-only map into model+effort assignments.

| Input | Output |
|---|---|
| `nil` | `nil` (a nil map, not an empty one) |
| empty non-nil map | empty **non-nil** map |
| map whose aliases are all invalid | empty non-nil map |
| otherwise | new map with one entry per key whose alias is valid: `{Model: alias, Effort: ""}`; entries with an invalid alias are dropped |

Keys are copied verbatim (any string, including `""`); the input is not
modified; the result never shares storage with the input.

### 3.8 `ResolveClaudeAssignment(legacy, phases, role)`

Answers "which model and effort does `role` get". Three layers are overlaid,
later layers replacing earlier ones **per key and as whole values**:

1. the built-in table of 3.6;
2. `legacy`, converted as in 3.7 (so a legacy entry replaces the built-in
   row with `{alias, ""}` — the built-in `medium` effort is **not** kept —
   and invalid aliases are ignored);
3. every entry of `phases` whose value is `Valid()` (invalid entries are
   skipped and leave layers 1–2 in place for that key).

The result is the overlaid entry for `role` if there is one; otherwise the
overlaid entry for the key `default` (which always exists). Lookup is exact
and case-sensitive. Keys in `legacy`/`phases` that are not built-in roles are
honoured like any other. Neither input map is modified; `nil` and empty maps
are equivalent. The built-in table is unaffected by any call.

| `legacy` | `phases` | `role` | Result |
|---|---|---|---|
| nil | nil | `risk` | `{opus, medium}` |
| nil | nil | `no-such-role`, `""`, `RISK` | `{sonnet, medium}` |
| `risk: haiku` | nil | `risk` | `{haiku, ""}` |
| `risk: bogus` | nil | `risk` | `{opus, medium}` |
| `default: fable` | nil | `no-such-role` | `{fable, ""}` |
| `default: fable` | `default: {haiku, low}` | `no-such-role` | `{haiku, low}` |
| `sdd-apply: opus` | nil | `sdd-apply` | `{opus, ""}` |
| nil | `sdd-apply: {fable, max}` | `sdd-apply` | `{fable, max}` |
| `risk: haiku` | `risk: {opus, bogus}` | `risk` | `{haiku, ""}` |
| `risk: haiku` | `risk: {sonnet, ""}` | `risk` | `{sonnet, ""}` |
| nil | `default: {opus, xhigh}` | `lsh-work` | `{sonnet, medium}` (a role with its own row never uses `default`) |
| nil | `lsh-verify: {bogus, max}` | `lsh-verify` | `{opus, medium}` |

### 3.9 `RenderClaudeODDAssignments(legacy, phases)`

Returns a Markdown table: a fixed two-line header followed by exactly three
rows, for the roles `lsh-explore`, `lsh-work`, `lsh-verify` in that order,
each resolved with 3.8. Every line, including the last, ends with `\n`. The
effort cell shows the effort string, or the word `default` when the effort is
empty. Exact format (see section 4 for a full example):

```
| ODD worker class | Model | Effort |
|---|---|---|
| `<role>` | `<model>` | `<effort or default>` |
```

Output is deterministic (no dependence on map iteration order).

### 3.10 `DefaultComponents()`

Returns, as a new slice on every call, exactly
`[engram, skills, permissions, persona]` in that order (note: permissions
before persona). Every ID must be present in `catalog.MVPComponents()`.

### 3.11 `SupportsReceiptDrivenDevelopment(agent)`

True exactly for `claude-code`; false for everything else, including `""`,
`Claude-Code`, `" claude-code"`, `cursor`. The set of agents for which it is
true must equal the set whose capability manifest advertises the review
transport — a parity test in `internal/components/agentguidance` checks that
through this function, so the set must not grow or shrink.

### 3.12 `Selection` methods

- `HasAgent`, `HasComponent`, `HasCommunityTool`: true when the
  corresponding slice contains an element equal to the argument (exact string
  equality). False on a nil/empty slice. The empty ID is found only if the
  slice literally contains it. Value receivers; nothing is modified.
- `EnsureComponent(c)`: if `Components` already contains `c`, does nothing;
  otherwise appends `c` at the end. Existing order and existing duplicates
  are kept; no other field changes. Works on a zero `Selection`. Because it
  is an append on the receiver's slice, a `Selection` copied by value may
  share the backing array with its source (ordinary Go slice semantics;
  callers do not depend on either outcome).

| Start `Components` | Call | End `Components` |
|---|---|---|
| nil | `engram`, `skills`, `engram` | `[engram, skills]` |
| `[persona, persona]` | `persona` | `[persona, persona]` |
| `[persona, persona]` | `sdd` | `[persona, persona, sdd]` |

### 3.13 Plain data types

`SyncOverrides`, `Plan`, `PlanStep` and the constant-only types have no
behavior. Zero values: all strings empty, `StrictTDD` false / nil.

## 4. Data formats

The package reads and writes no files. Two textual forms are observable.

**JSON form of `ClaudePhaseAssignment`** (standard `encoding/json`; `model`
always present, `effort` omitted when empty):

```json
{"model":"opus","effort":"high"}
{"model":"sonnet"}
{"model":""}
```

Decoding accepts the same shapes and round-trips to an equal value.
(`internal/state` persists assignments through its own struct, so this tag
set is a secondary format, but it is exported and pinned.)

**Markdown table of `RenderClaudeODDAssignments`**, with
`legacy = {lsh-explore: fable}` and `phases = {lsh-verify: {haiku, max}}`:

```markdown
| ODD worker class | Model | Effort |
|---|---|---|
| `lsh-explore` | `fable` | `default` |
| `lsh-work` | `sonnet` | `medium` |
| `lsh-verify` | `haiku` | `max` |
```

The string values of the ID constants are themselves a persisted format:
they appear in `~/.lsh/state.json`, in CLI flag values, in installed
directory and file names and in golden files of other packages. None may
change.

## 5. Test inventory

Existing files:

- `claude_model_test.go` (`package model_test`)
  - `TestClaudeModelAliasValid`: four aliases, empty, junk, upper case, full model ID.
  - `TestClaudeModelAliasString`: `fable`.
  - `TestClaudeDefaultAssignmentsMatchRoleTable`: all 13 rows with medium
    effort, `ResolveClaudeAssignment(nil, nil, role)` for each, and that the
    returned map is not shared between calls.
  - `TestClaudeEffortsForModelOfficialMatrix`: four aliases and an invalid one.
  - `TestClaudePhaseAssignmentsFromLegacyPreservesModelsWithDefaultEffort`.
  - `TestRenderClaudeODDAssignmentsResolvesRoleModelsAndEfforts`: header
    prefix and row substrings for six override scenarios.
- `presets_catalog_test.go` (`package model_test`):
  `TestDefaultComponentsNeverReturnIDsMissingFromCatalog`.
- `rdd_test.go` (`package model`):
  `TestSupportsReceiptDrivenDevelopmentIsTheClosedRDDRuntimeSet`.
- `selection_test.go` (`package model`): `TestSelectionHasStrictTDDField`,
  `TestSyncOverridesHasStrictTDDPointer` (field presence and types only).

Added with this specification — `model_contract_test.go`
(`package model_test`, all names prefixed `TestContract`):

| Test | Pins |
|---|---|
| `TestContractStringConstantValues` | the string value of all 61 string constants |
| `TestContractStrategyConstantsAreZero` | both strategy constants are 0 and equal the zero value |
| `TestContractDefaultComponentsOrderAndFreshness` | exact order; new slice per call |
| `TestContractClaudeModelAliasString` | identity for arbitrary values |
| `TestContractClaudeEffortValid` | 3.2 table |
| `TestContractClaudeEffortsForModelReturnsFreshSlice` | new slice per call; empty alias |
| `TestContractClaudeEffortAllowedForModel` | 3.4 table, including the invalid-model/default-effort row |
| `TestContractClaudePhaseAssignmentValid` | 3.5 table |
| `TestContractClaudePhaseAssignmentJSON` | JSON keys, `omitempty`, round trip |
| `TestContractClaudePhaseAssignmentsFromLegacy` | nil → nil, empty → non-nil empty, arbitrary keys, input untouched |
| `TestContractResolveClaudeAssignment` | 3.8 table, inputs untouched, built-in table untouched |
| `TestContractRenderClaudeODDAssignmentsExactOutput` | whole output byte for byte, `default` wording |
| `TestContractSupportsReceiptDrivenDevelopmentIsExactMatch` | case/whitespace variants |
| `TestContractSelectionMembership` | three `Has…` methods |
| `TestContractSelectionEnsureComponent` | 3.12 table |
| `TestContractStructShapes` | every exported struct field compiles with its type; field counts 10/5/4/5/2 |

File-placement constraints: `.deadcode-baseline.txt` has **no** entry for
this package: every function is reachable from `./cmd/lsh` today.
`scripts/deadcode-ratchet.sh` identifies functions by `file<TAB>name` and
fails on any new unreachable one, so the rewrite may use any file layout but
must not add a function that production code never reaches (for example an
unexported helper used only by tests).
No test or script opens a source file of this package by name. Several
documents under `docs/` cite `internal/model/types.go` and
`internal/model/claude_model.go` (some with line numbers) as the home of the
ID constants and the role table; keeping those two file names for those
contents avoids stale references, but nothing enforces it.

Untestable today: nothing. Every behavior in section 3 is reachable through
the public API.

## 6. Improvement notes

- **One source of truth for the alias and effort sets.** Validity of an
  alias, validity of an effort and the efforts-per-model list are three
  statements of the same two closed sets; derive them from one declaration
  each so they cannot drift.
- **`ClaudeEffortAllowedForModel` should not need to build a slice** to
  answer a membership question; with today's uniform matrix the answer is
  "alias valid and effort valid, or alias invalid and effort empty". Keep the
  exact truth table of 3.4 (the invalid-alias/empty-effort case is pinned).
- **`ResolveClaudeAssignment` does far more work than needed**: per call it
  rebuilds the 13-row table, converts the whole legacy map and overlays every
  phase entry, to read one key (two at most) — and
  `RenderClaudeODDAssignments` repeats that three times. The same answer
  follows from a direct layered lookup for `role` and, only if all layers
  miss, for `default`: valid phase entry, else valid legacy alias with empty
  effort, else built-in row. Goal: no map allocation on the resolve path,
  identical results for every row of 3.8.
- **Immutable built-in table.** Keep the role table unreachable for mutation
  by callers; `ClaudeDefaultAssignments` remains the only way out and must
  still return an independent map each time.
- **Rendering**: fixed roles and fixed column layout; build the string with
  a single pre-sized buffer. The role order is a contract, not an accident of
  iteration.
- **Membership helpers**: the three `Has…` methods and the review-agent gate
  are linear scans over tiny slices; the standard `slices` package expresses
  them without hand-written loops. Do not introduce maps.
- **Hazards to preserve, not fix silently**:
  - a legacy entry discards the built-in effort (result effort is empty, so
    no effort is written to frontmatter). This is observable in the rendered
    table and in installed agent files;
  - an invalid phase entry is ignored rather than reported;
  - `default` is an ordinary key: a user-supplied `default` entry changes the
    fallback for unknown roles but never for roles with their own row.
- **Naming debt that must stay**: `PresetFullGentleman`, `SDDModeID`,
  `ComponentSDD`, the `SkillSDD*` family and `TierFull` are historical names
  that are part of the API and of persisted state; do not rename or remove,
  including the two retired component IDs and the unused `Plan*`/`RunResult*`
  declarations.
- **Import discipline**: standard library only in production files. The
  external test package may import `internal/catalog`; production code must
  not.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/model/claude_model_test.go` | deleted; covered by `internal/model/model_contract_test.go` |
| `internal/model/presets_catalog_test.go` | deleted; covered by `internal/model/model_contract_test.go` |
| `internal/model/rdd_test.go` | deleted; covered by `internal/model/model_contract_test.go` |
| `internal/model/selection_test.go` | deleted; covered by `internal/model/model_contract_test.go` |

It also names 10 test functions that no longer exist, removed with the deleted files or renamed by the rewrite: `TestClaudeDefaultAssignmentsMatchRoleTable`, `TestClaudeEffortsForModelOfficialMatrix`, `TestClaudeModelAliasString`, `TestClaudeModelAliasValid`, `TestClaudePhaseAssignmentsFromLegacyPreservesModelsWithDefaultEffort`, `TestDefaultComponentsNeverReturnIDsMissingFromCatalog`, `TestRenderClaudeODDAssignmentsResolvesRoleModelsAndEfforts`, `TestSelectionHasStrictTDDField`, `TestSupportsReceiptDrivenDevelopmentIsTheClosedRDDRuntimeSet`, `TestSyncOverridesHasStrictTDDPointer`.
