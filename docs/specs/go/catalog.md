# Package `internal/catalog` — behavior specification

Import path: `github.com/gentleman-programming/gentle-ai/v5/internal/catalog`

## 1. Purpose

The static registry of what `lsh` knows how to install: the supported agents,
the selectable components, and the allowlist of bundled skills. It is pure
data plus four accessor functions. Validation, planning, the TUI and many
tests treat it as the single source of truth.

It imports exactly one package of this module, `internal/model` (ID types and
ID constants), and nothing else — not even the standard library. It must not
import `internal/components/skills` (the catalog's own tests import that
package, and it must stay cycle-free), nor any package that imports catalog.

### Importers and what they use

Production code:

| Importer | Identifiers used |
|---|---|
| `internal/cli/validate.go` | `AllAgents` (IDs for agent normalization and the supported list), `MVPComponents` (component IDs), `MVPSkills` (skill-ID allowlist; unknown → `unsupported skill "<raw>"`) |
| `internal/cli/run.go` | `MVPSkills` (drops persisted skill IDs no longer in the catalog) |
| `internal/cli/uninstall.go` | `AllAgents` |
| `internal/cli/review_transport_capability.go` | `AllAgents` |
| `internal/planner/resolver.go` | `IsSupportedAgent` |
| `internal/components/communitytool/tool.go` | `AllAgents` |
| `internal/tui/model.go` | `AllAgents` |
| `internal/tui/screens/uninstall.go` | `AllAgents`, `MVPComponents`, and the types `Agent` and `Component` in function return types (`[]catalog.Agent`, `[]catalog.Component`); renders `Component.Description` |
| `internal/tui/screens/dependency_tree.go` | `MVPComponents` (`ID`, `Description`) |

Tests in other packages (cannot be changed by the rewrite): about thirty test
files under `internal/cli`, `internal/components/agentguidance`,
`internal/app`, `internal/assets`, `internal/agents/capabilitymanifest`,
`internal/state` and `internal/model` iterate `AllAgents()` (≈70 call sites)
or `MVPComponents()` to drive per-agent / per-component table tests and
parity checks (`internal/state/known_components_parity_test.go` and
`internal/model/presets_catalog_test.go` compare the component ID set with
other registries). They read `Agent.ID`, `Agent.Name`, `Component.ID`.

Order of the returned slices is observable (TUI lists, golden files, table
test names), so it is part of the contract.

## 2. Exported API

```go
type Agent struct {
	ID         model.AgentID
	Name       string
	Tier       model.SupportTier
	ConfigPath string
}

type Component struct {
	ID          model.ComponentID
	Name        string
	Description string
}

type Skill struct {
	ID       model.SkillID
	Name     string
	Category string
	Priority string
}

func AllAgents() []Agent
func IsSupportedAgent(agent model.AgentID) bool
func MVPComponents() []Component
func MVPSkills() []Skill
```

`model.AgentID`, `model.SupportTier`, `model.ComponentID` and `model.SkillID`
are string types defined in `internal/model`. Field names, types and order
must be kept (struct values are compared and printed with `%+v` in tests). No
exported constants or variables.

Unexported identifiers and the tests: the test files are in the internal
package `catalog` but call only the four exported functions. They do declare
their own package-level names — `readRepoDoc`, `tableSeparatorCell`,
`documentedAgentIDs` — which the implementation must not also declare. Two
failure messages and comments in tests mention the names `allAgents` and
`mvpSkills` as text only; nothing compiles against them.

## 3. Behavior

All four functions are pure, deterministic, allocation-only, perform no I/O,
read no environment, and are safe for concurrent use. Each call to a
slice-returning function returns a **new slice** the caller may modify freely
(append, reorder, overwrite elements) without affecting later calls or other
callers. The data never changes at run time.

### 3.1 `AllAgents()`

Returns exactly one entry:

| ID | Name | Tier | ConfigPath |
|---|---|---|---|
| `model.AgentClaudeCode` (`"claude-code"`) | `Claude Code` | `model.TierFull` (`"full"`) | `~/.claude` |

`ConfigPath` is a display string with a literal tilde; it is not expanded.

### 3.2 `IsSupportedAgent(agent)`

True exactly when `agent` equals the ID of an entry of `AllAgents()`; exact,
case-sensitive string equality, no trimming.

| Input | Result |
|---|---|
| `"claude-code"` | true |
| `""`, `"Claude-Code"`, `" claude-code"` | false |
| any retired ID: `cursor`, `kiro-ide`, `kimi`, `qwen-code`, `windsurf`, `kilocode`, `vscode-copilot`, `github-copilot-cli`, `openclaw`, `trae-ide`, `hermes`, `conductor`, `codex`, `opencode`, `pi`, `gemini` … | false |

### 3.3 `MVPComponents()`

Returns four entries in this order:

| # | ID | Name | Description |
|---|---|---|---|
| 1 | `model.ComponentEngram` (`"engram"`) | `Engram` | `Persistent cross-session memory` |
| 2 | `model.ComponentSkills` (`"skills"`) | `Skills` | `Curated coding skill library` |
| 3 | `model.ComponentPersona` (`"persona"`) | `Persona` | `Managed agent behavior and conversation tone` |
| 4 | `model.ComponentPermission` (`"permissions"`) | `Permissions` | `Security-first defaults and guardrails` |

Must not contain the retired IDs `theme` or `claude-theme`. The ID set must
keep matching the parity tests in `internal/state` and `internal/model`; do
not add or remove components.

### 3.4 `MVPSkills()`

Returns twenty-four entries in this order. In every entry `Name` equals the
string value of the ID and `Priority` is `p0`.

| # | ID constant (`model.`) | Name | Category |
|---|---|---|---|
| 1 | `SkillSDDInit` | `sdd-init` | `sdd` |
| 2 | `SkillSDDApply` | `sdd-apply` | `sdd` |
| 3 | `SkillSDDVerify` | `sdd-verify` | `sdd` |
| 4 | `SkillSDDExplore` | `sdd-explore` | `sdd` |
| 5 | `SkillSDDResearch` | `sdd-research` | `sdd` |
| 6 | `SkillSDDPropose` | `sdd-propose` | `sdd` |
| 7 | `SkillSDDSpec` | `sdd-spec` | `sdd` |
| 8 | `SkillSDDDesign` | `sdd-design` | `sdd` |
| 9 | `SkillSDDTasks` | `sdd-tasks` | `sdd` |
| 10 | `SkillSDDArchive` | `sdd-archive` | `sdd` |
| 11 | `SkillSDDOnboard` | `sdd-onboard` | `sdd` |
| 12 | `SkillGoTesting` | `go-testing` | `testing` |
| 13 | `SkillLshBench` | `lsh-bench` | `testing` |
| 14 | `SkillCreator` | `skill-creator` | `workflow` |
| 15 | `SkillImprover` | `skill-improver` | `workflow` |
| 16 | `SkillDebugging` | `lsh-debugging` | `workflow` |
| 17 | `SkillDiagnose` | `lsh-diagnose` | `workflow` |
| 18 | `SkillJudgmentDay` | `lsh-judgment` | `workflow` |
| 19 | `SkillSkillRegistry` | `skill-registry` | `workflow` |
| 20 | `SkillChainedPR` | `chained-pr` | `workflow` |
| 21 | `SkillCognitiveDoc` | `cognitive-doc-design` | `workflow` |
| 22 | `SkillWorkUnitCommits` | `work-unit-commits` | `workflow` |
| 23 | `SkillRDDDefectWorkflow` | `lsh-review-defect-workflow` | `workflow` |
| 24 | `SkillTUIDesign` | `tui-design` | `workflow` |

Invariants enforced by tests:

- no skill ID appears twice;
- every ID returned by `skills.AllSkillIDs()` (package
  `internal/components/skills`, the presets that would be installed) is
  present;
- the spelling `judgement-day` never appears as a name;
- none of the retired collaboration skills (`branch-pr`, `issue-creation`,
  `comment-writer`, `systemic-issue-triage`) appears as a name or ID.

`Category` and `Priority` currently have no reader in production code or
tests; they are still part of the exported struct and must keep the values
above.

## 4. Data formats

The package reads and writes nothing at run time. One external document is
bound to it by a test: `docs/agents.md` (repository root relative; the test
opens `../../docs/agents.md` from the package directory). That file must
contain a Markdown table whose header line starts with `| Agent | ID |`; the
second column of each data row, with surrounding backticks stripped, is an
agent ID. The set of IDs in that table must equal the set of `AllAgents()`
IDs, with no duplicates. Current table:

```markdown
| Agent | ID | Integration notes |
| --- | --- | --- |
| <a id="claude-code"></a>Claude Code | `claude-code` | Task subagents, MCP, skills, output styles, skill-registry and review hooks |
```

The rewrite does not touch this document; it only must keep the agent list
equal to it.

## 5. Test inventory

- `agents_test.go`
  - `TestAllAgentsIsClaudeCodeOnly`: one entry with the exact four field values.
  - `TestIsSupportedAgentRejectsRetiredAgents`: true for Claude Code, false for twelve retired IDs.
- `agents_docs_test.go`
  - `TestAgentsDocMatchesCatalog`: doc table and catalog agree both ways, no duplicate rows.
  - `TestDocumentedAgentIDsParsesOnlyTheAgentTable`: exercises the test's own table parser (no catalog code).
- `retired_components_test.go`
  - `TestCatalogHasNoRetiredThemeComponents`.
- `skills_test.go`
  - `TestMVPSkillsCoverAllPresetSkills`, `TestMVPSkillsNoDuplicates`,
    `TestMVPSkillsIncludeRequestedBundledSkillsWithCanonicalNames` (twelve
    ID→name pairs), `TestMVPSkillsExcludeRetiredCollaborationSkills`.

Behaviors with no test in this package:

1. Each accessor returns an independent copy (mutating the result of one call
   does not change the next call's result) — for all three slice accessors.
2. Exact content and order of `MVPComponents()` (IDs, names, descriptions).
3. Exact content and order of `MVPSkills()`: the twelve entries not named in
   the canonical-names test, every `Category`, every `Priority`, and the
   `Name == string(ID)` invariant.
4. `IsSupportedAgent` for the empty ID and for case/whitespace variants.
5. `IsSupportedAgent` agrees with `AllAgents()` for every entry.
6. Length of each list (1 / 4 / 24) other than the agent list.

## 6. Improvement notes

- The data is immutable; express it so that the copy returned to callers is
  the only allocation per call, and so that the package has no mutable
  package-level state that a caller or test could corrupt.
- `IsSupportedAgent` must stay derived from the same data as `AllAgents()`
  (one source of truth); with a single agent it needs no allocation and no
  map.
- `Skill.Name` duplicates `string(Skill.ID)` in every entry and `Priority` is
  constant. A fresh implementation should make the duplication impossible to
  get wrong (derive the name from the ID when building the table) while
  keeping both fields exported and populated.
- Do not sort, deduplicate or otherwise post-process at call time; the
  declared order is the contract.
- Hazards for the rewrite:
  - adding a standard-library or module import here risks an import cycle
    through `internal/model` tests or `internal/components/skills`;
  - the names "MVP…" are historical but are part of the API — do not rename;
  - any change to the agent list requires editing `docs/agents.md`, which is
    outside the rewrite's edit surface, so the list must stay as is.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/catalog/agents_docs_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/catalog/agents_doc_table_test.go`, `internal/catalog/catalog_contract_test.go` |
| `internal/catalog/agents_test.go` | deleted; covered by `internal/catalog/catalog_contract_test.go` |
| `internal/catalog/retired_components_test.go` | deleted; covered by `internal/catalog/catalog_contract_test.go` |
| `internal/catalog/skills_test.go` | deleted; covered by `internal/catalog/catalog_contract_test.go` |
| `internal/model/presets_catalog_test.go` | deleted; covered by `internal/model/model_contract_test.go` |
| `internal/state/known_components_parity_test.go` | deleted; covered by `internal/state/compat_contract_test.go`, `internal/state/state_contract_test.go` |

It also names 7 test functions that no longer exist, removed with the deleted files or renamed by the rewrite: `TestAllAgentsIsClaudeCodeOnly`, `TestCatalogHasNoRetiredThemeComponents`, `TestIsSupportedAgentRejectsRetiredAgents`, `TestMVPSkillsCoverAllPresetSkills`, `TestMVPSkillsExcludeRetiredCollaborationSkills`, `TestMVPSkillsIncludeRequestedBundledSkillsWithCanonicalNames`, `TestMVPSkillsNoDuplicates`.
