# Packages `internal/components/agentguidance` and `.../agentguidance/legacypilot` — behavior specification

Import paths:

- `github.com/gentleman-programming/gentle-ai/v5/internal/components/agentguidance`
- `github.com/gentleman-programming/gentle-ai/v5/internal/components/agentguidance/legacypilot`

Source files today, package `agentguidance`: `claude_global_delivery.go`,
`inject.go`, `orchestrator.go`, `orchestrator_module_install.go`,
`orchestrator_module_transaction.go`, `orchestrator_module_uninstall.go`,
`remote_authorization.go`, and `render.go`. Package `legacypilot`:
`legacypilot.go`.

**`render.go` is not part of the rewrite.** It stays as it is; section 2.3
lists what it provides and what it needs from the rewritten files.

## 1. Purpose

`agentguidance` delivers the orchestrator prompt to Claude Code. The prose is
embedded markdown (`internal/assets/claude/orchestrator`); `render.go` turns
it into text; the files specified here decide **where** that text goes and
keep the write safe:

1. **Single-file delivery** (default): two managed marker sections in the
   runtime's prompt file, `<home>/.claude/CLAUDE.md`.
2. **User-global delivery** (opt-in, `RoutingOptions.ClaudeGlobalModules`):
   three rule files and nine skill files of their own, plus migration of the
   single-file sections out of `CLAUDE.md` and retirement of an older
   "module" layout.
3. **Module retirement on uninstall**: put the single-file orchestrator back
   and remove the old module files the ledger still owns.
4. **Remote authorization block**: a small managed section other packages
   also inject into agent prompts.

```text
<home>/.claude/
  CLAUDE.md                                   single-file sections (default delivery)
  rules/lsh-orchestrator.md                   global delivery, 0644
  rules/lsh-odd.md
  rules/lsh-safety.md
  skills/<skill>/SKILL.md                     global delivery, nine skills, 0644
  lsh/orchestrator/orchestrator-<module>.md   legacy modules, only ever retired
  lsh/orchestrator/.lsh-orchestrator-module-ownership.json   legacy ledger
```

`legacypilot` exists for tests in other packages: it lays down the legacy
layout (single-file `CLAUDE.md` plus five module files and their ledger) so
that sync and uninstall tests have something to migrate.

Dependencies of the rewritten files:

| Package | Used for |
|---|---|
| `internal/agents` | `NewAdapter`, `Adapter` (`GlobalConfigDir`, `SystemPromptFile`, `SkillsDir`) |
| `internal/agents/claude` | `RuleOrchestrator`, `RuleODD`, `RuleSafety`, `RulePath`, `WriteRule`, `RemovePromptSections`, zero-value `Adapter` (`SkillsDir`) |
| `internal/agents/capabilitymanifest` | `ForAgent` |
| `internal/assets` | `MustRead("generic/remote-authorization-contract.md")` |
| `internal/components/filemerge` | `InjectMarkdownSection`, `WriteFileAtomic`, `ExistingFileMode` |
| `internal/components/mutationjournal` | `New`, `Capture`, `OwnedFile`, `WriteWithMode`, `Remove`, `Restore` |
| `internal/managedownership` | `Version`, `Hash`, `Read` (generic) |
| `internal/model` | `AgentID`, `AgentClaudeCode`, `SupportsReceiptDrivenDevelopment`, Claude model and effort types |

`legacypilot` additionally imports `internal/components/reviewassets`
(`ReviewContractFor`). `reviewassets` imports `agentguidance`, so
`agentguidance` itself must never import `reviewassets`; that is why the
review contract arrives through a function value.

### Importers and the identifiers they use

| Importer | Identifiers |
|---|---|
| `internal/cli/run.go` | `ClaudeGlobalModulePaths`, `InjectRoutingWithOptions`, `Result`, `ReviewContractSource`, `RoutingOptions`, `RoutingPathsWithOptions` |
| `internal/cli/doctor_status.go` | `ClaudeGlobalRuleNames`, `ClaudeGlobalSkillNames` |
| `internal/components/uninstall/service.go` | `ClaudeGlobalModulePaths`, `ClaudeGlobalRuleNames`, `ClaudeGlobalSkillNames`, `Result`, `RetireClaudeGlobalModules` |
| `internal/components/reviewassets` | `ReviewContract` (struct literal and `Whole()`), `InjectRemoteAuthorization` |
| `internal/update/upgrade/executor.go` | `RoutingOptions`, `RoutingPathsWithOptions` |
| `legacypilot` | `InjectRoutingWithOptions`, `RoutingOptions` |
| tests in `internal/cli`, `internal/app`, `internal/components/uninstall`, `internal/update/upgrade` | the above plus `ErrInvalidTarget`, `ErrMissingReviewContract`, `RenderOrchestratorWithSource`, `RoutingSectionID`; `legacypilot.Install` |

`reviewassets.ReviewContractFor` is assigned to
`RoutingOptions.ReviewContract`, so `ReviewContractSource` must stay
`func(model.AgentID) (ReviewContract, error)`.

## 2. API

### 2.1 Exported API of the rewritten files

```go
// inject.go
const RoutingSectionID = "agent-routing"
var ErrInvalidTarget = errors.New("invalid routing guidance target directory")

type Result struct {
	Changed bool
	Files   []string
}

type RoutingOptions struct {
	ReviewContract         ReviewContractSource
	ClaudeModelAssignments map[string]model.ClaudeModelAlias
	ClaudePhaseAssignments map[string]model.ClaudePhaseAssignment
	ClaudeGlobalModules    bool
}

func InjectRoutingWithOptions(targetDir string, agent model.AgentID, options RoutingOptions) (Result, error)
func RoutingPathsWithOptions(targetDir string, agent model.AgentID, options RoutingOptions) ([]string, error)

// orchestrator.go
const OrchestratorSectionID = "orchestrator"
var ErrMissingReviewContract = errors.New("review execution contract source is not configured")

type ReviewContractSource func(model.AgentID) (ReviewContract, error)
func RenderOrchestratorWithSource(agent model.AgentID, source ReviewContractSource) (string, error)

// claude_global_delivery.go
func ClaudeGlobalSkillNames() []string
func ClaudeGlobalRuleNames() []string

// orchestrator_module_uninstall.go
func ClaudeGlobalModulePaths(homeDir string) ([]string, error)
func RetireClaudeGlobalModules(homeDir string, contract ReviewContractSource) (Result, error)

// remote_authorization.go
func InjectRemoteAuthorization(prompt string) string
```

`legacypilot`:

```go
var ModuleFiles = []string{
	"orchestrator-delegation.md", "orchestrator-verification.md", "orchestrator-maintenance.md",
	"orchestrator-writer.md", "orchestrator-skills.md",
}
const LedgerName = ".lsh-orchestrator-module-ownership.json"
func Install(home string) error
```

Error messages. `<agent>` is the runtime id printed with `%q` where quotes
are shown; `<path>` is a full path.

| Message | From |
|---|---|
| `invalid routing guidance target directory: "<targetDir>"` (wraps `ErrInvalidTarget`; `%q` of the argument) | blank `targetDir` |
| `resolve routing guidance adapter for "<agent>": <cause>` (wrapped) | no adapter for the runtime |
| `invalid routing guidance target directory: <agent> global modules need an absolute config dir, got "<dir>"` (wraps `ErrInvalidTarget`; agent printed bare) | global delivery, module paths, retirement |
| `invalid routing guidance target directory: <agent> global module core "<path>" is outside config dir "<dir>"` (wraps `ErrInvalidTarget`) | same |
| `invalid routing guidance target directory: adapter "<agent>" exposes no system prompt file` (wraps `ErrInvalidTarget`) | single-file delivery |
| `read file "<path>": <cause>` (wrapped) | single-file delivery, unreadable prompt file |
| `the orchestrator prompt includes the review contract, which "<agent>" does not receive` | contract resolution |
| `review contract source was not wired for "<agent>" (set RoutingOptions.ReviewContract): review execution contract source is not configured` (wraps `ErrMissingReviewContract`) | no option and no package fallback |
| `review execution contract source is not configured` (`ErrMissingReviewContract` itself) | the source returned a blank first part or blank stop codes |
| `write rule "<name>": <cause>` (wrapped) | global delivery |
| `write skill "<name>": <cause>` (wrapped) | global delivery |
| `migrate orchestrator blocks out of CLAUDE.md: <cause>` (wrapped) | global delivery |
| `retire legacy orchestrator modules: <cause>` (wrapped, joined with the restore error by `errors.Join`) | global delivery |
| `stat orchestrator module ledger: <cause>` (wrapped) | ledger probe |
| `orchestrator module config directory "<dir>" is not absolute` | module plan |
| `stat orchestrator module directory: <cause>` (wrapped) | module plan |
| `orchestrator module directory <path> is not a real directory` | module plan |
| `capture orchestrator module ledger: <cause>` (wrapped) | module plan |
| `orchestrator module ledger <path> changed during preflight` | module plan |
| `stat orchestrator module: <cause>` (wrapped) | module plan |
| `orchestrator module <path> is not a regular file` | module plan |
| `capture orchestrator module <file>: <cause>` (wrapped; file name only) | module plan |
| `orchestrator module <path> is modified or not owned by lsh` | module plan |
| `orchestrator modules already staged` | second `stage` |
| `stage orchestrator module: <cause>` (wrapped) | `stage` |
| `orchestrator modules finalize requires one prior stage` | `finalize` out of order |
| `retire orchestrator module: <cause>` (wrapped) | `finalize` |
| `remove orchestrator module ledger: <cause>` (wrapped) | `finalize` of a removal |
| `encode orchestrator module ledger: <cause>` (wrapped) | `finalize` |
| `write orchestrator module ledger: <cause>` (wrapped) | `finalize` |
| `orchestrator core config directory "<dir>" is not absolute` | core transaction |
| `orchestrator core path "<path>" is outside config directory "<dir>"` | core transaction |
| `capture orchestrator core: <cause>` (wrapped) | core transaction |
| `publish orchestrator core: <cause>` (wrapped) | core transaction |
| `restore orchestrator core; modules not rolled back: <cause>` (wrapped, joined to the original cause) | core transaction rollback |
| `restore orchestrator modules: <cause>` (wrapped, joined to the original cause) | core transaction rollback |

Passed through unchanged and matched by tests: every render error of
`render.go` (all start `render orchestrator for "<agent>": `, section 2.3),
the ledger validation errors of `internal/managedownership`
(`ownership ledger is not a regular file: <path>`,
`decode ownership ledger: ...`,
`unsupported ownership ledger version or missing files`,
`invalid ownership ledger entry "<name>"`), and the journal's
`mutation journal conflict for "<path>": ...`.

### 2.2 Unexported identifiers that tests, `export_test.go` or `render.go` use

These must exist in package `agentguidance` with the same shape.
`export_test.go` is a test file that declares three exported helpers for
external tests (`SetReviewContractSource`, `InstallLegacyClaudeModules`,
`AuthoredClaudeGlobalFiles`) on top of them.

| Identifier | Shape | Contract |
|---|---|---|
| `reviewContractMu` | `var reviewContractMu sync.RWMutex` | Guards `reviewContractSource`. Tests lock it directly (`RLock`/`Lock`). |
| `reviewContractSource` | `var reviewContractSource ReviewContractSource` | Package-level fallback source, nil in production. Tests read and reassign it under the mutex. Used only when a caller passes no source. |
| `reviewExecutionContract` | `func reviewExecutionContract(agent model.AgentID, source ReviewContractSource) (ReviewContract, error)` | Called by `render.go`. Rules in 3.2. |
| `claudeGlobalFile` | `struct{ name, content string }` | One rendered file. |
| `claudeGlobalFiles` | `struct{ rules []claudeGlobalFile; skills []claudeGlobalFile }` | `rules[i].name` is the rule file name; `skills[i].name` is the skill name and `content` the whole `SKILL.md`. Tests build values with keyed fields and index `rules[0]`, `rules[1]`. |
| `buildClaudeGlobalFiles` | `func buildClaudeGlobalFiles(renderer promptRenderer) (claudeGlobalFiles, error)` | 3.4. Called by `render.go` and `export_test.go`. |
| `claudeGlobalPaths` | `func claudeGlobalPaths(homeDir string) []string` | The three rule paths then the nine skill paths (3.3). Pure. |
| `maxSkillBodyBytes` | untyped constant `20000` | Used by `render.go` and a test. |
| `maxSkillDescriptionChars` | untyped constant `1536` | Used by `render.go` and a test. |
| `guidanceMerge` | `type guidanceMerge func(existing string) string` | Merge callback of the core transaction. |
| `injectOrchestratorSection` | `func injectOrchestratorSection(existing, orchestrator string) string` | 3.5. |
| `managedOpenMarker`, `managedCloseMarker` | `func(sectionID string) string` | `<!-- lsh:<id> -->` and `<!-- /lsh:<id> -->`. |
| `orchestratorModuleNames` | `var orchestratorModuleNames = []string{"delegation", "verification", "maintenance", "tracking", "memory", "writer", "prompts", "skills"}` | Known module names, in this order. |
| `orchestratorModuleFile` | `func orchestratorModuleFile(module string) string` | `orchestrator-<module>.md`. |
| `orchestratorModuleLedgerName` | constant `".lsh-orchestrator-module-ownership.json"` | |
| `orchestratorModuleLedger` | struct declared **in this package**: `Version int` (`json:"version"`), `Files map[string]string` (`json:"files"`) | The type passed to `managedownership.Read`; tests marshal it to build ledger fixtures, so field order (`version` then `files`) and tags are contract. |
| `orchestratorModuleInstall` | struct type, used through a pointer | Fields tests read: `writes` (a slice; only `len` is used), `retire` (`[]string`-like; only `len`), `writeLedger bool`. Methods: `stage() error`, `finalize() error`, `restore() error`. Rules in 3.8. |
| `prepareDesiredOrchestratorModules` | `func prepareDesiredOrchestratorModules(configDir string, desired map[string][]byte, observed func(path string)) (*orchestratorModuleInstall, error)` | 3.8. A nil plan is returned with every error. |
| `commitPreparedOrchestratorCoreAt` | `func commitPreparedOrchestratorCoreAt(configDir, corePath string, merge guidanceMerge, prepare func() (*orchestratorModuleInstall, error), published func() error) (Result, error)` | 3.9. |

Provided by `render.go` and used by the rewritten files: `promptRenderer`
(with method `render(name string) (string, error)` and field `keepAnchors`),
`newPromptRenderer`, `renderPromptSections`, `skillBody`, `ReviewContract`.

### 2.3 `render.go` as a dependency

```go
type ReviewContract struct {
	BeforeStopCodes string
	StopCodes       string
	AfterStopCodes  string
}
func (c ReviewContract) Whole() string // the three parts joined by one blank line ("\n\n")

func newPromptRenderer(agent model.AgentID, options RoutingOptions) (promptRenderer, error)
func (r promptRenderer) render(name string) (string, error)
func skillBody(name, content string) (string, error)
func renderPromptSections(agent model.AgentID, options RoutingOptions) (orchestrator, routing string, err error)
func joinPromptSections(files claudeGlobalFiles) (orchestrator, routing string, err error)
```

- `newPromptRenderer` fails with `render orchestrator for "<agent>": <cause>`
  when the capability manifest does not know the runtime, when the runtime is
  not `claude-code` (`... runtime has no orchestrator`), or when
  `reviewExecutionContract` fails. It reads `options.ReviewContract`,
  `options.ClaudeModelAssignments` and `options.ClaudePhaseAssignments`.
- `render(name)` reads the embedded file `claude/orchestrator/<name>`, strips
  behavior anchors (`<!-- b:ID -->`) unless `keepAnchors` is set, replaces the
  `{{LSH_*}}` placeholders, and fails when one is left
  (`render orchestrator asset <name>: unresolved template placeholder`).
- `skillBody(name, content)` validates a rendered skill (frontmatter with its
  own `name`, a double-quoted `description` of at most
  `maxSkillDescriptionChars`, a body of 1 to `maxSkillBodyBytes` bytes) and
  returns the body.
- `renderPromptSections` returns the two texts of the single-file delivery.
  While the embedded files `claude/orchestrator/workspace/orchestrator.md`
  and `workspace/routing.md` exist they are rendered as the two sections;
  today they do not, so it calls `buildClaudeGlobalFiles` and
  `joinPromptSections`: each of the first two rules followed by the body of
  every skill it names, under a `### <skill-name>` heading.

### 2.4 Names declared by test files (do not reuse in non-test code)

Internal package (`agentguidance`): `SetReviewContractSource`,
`InstallLegacyClaudeModules`, `AuthoredClaudeGlobalFiles` (all in
`export_test.go`), `readFile`, `claudeModuleOptions`,
`plannedClaudeModulePaths`, `moduleInstallFixture`, `writeModuleTestFile`,
`moduleLedgerJSON`, `moduleHashes`, `assertModuleFile`, `snapshotModuleTree`,
`runModuleInstall`, `prepareOrchestratorModuleInstall`,
`prepareObservedOrchestratorModuleInstall`, `desiredOrchestratorModules`,
`commitOrchestratorCoreAt`, `commitObservedOrchestratorCoreAt`,
`injectLegacyClaudePilot`, `orchestratorModule`, `orchestratorModuleBundle`,
`testModuleDir`, `fakeModuleContract`, `legacyModuleBundle`,
`buildClaudeTestModules`, `coreTransactionUserCore`,
`errCoreTransactionInjected`, `coreTransactionFixture`,
`newCoreTransactionFixture`, `claudeNativeAgentSentinel`,
`installClaudeModulePilot`, `assertPathAbsent`,
`swapPackageReviewContractSource`, `fixedReviewContract`, `routingTargetFor`,
`samePathSet`, `RoutingPaths`.

The names `prepareOrchestratorModuleInstall`, `commitOrchestratorCoreAt` and
`RoutingPaths` look like production names but are test helpers: declaring
them in non-test code breaks the build.

External package (`agentguidance_test`; cannot collide with package code):
`behavior`, `behaviorChecklist`, `droppedBehaviors`, `behaviorCounts`,
`behaviorAnchorPattern`, `specBehaviorIDs`, `coveringTests`,
`globalClaudeOptions`, `legacyUserText`, `legacyClaudeHome`,
`legacyLedgerName`, `installLegacyModules`, `guideFiles`, `readGuide`,
`guideLink`, `guideHeading`, `slugDropped`, `headingSlugs`, `tickedSpan`,
`tickedExamples`, `inARule`, `surfacesHeading`, `installedRuleNames`,
`installedSkillNames`, `installedGlobalOptions`, `mustReadFile`,
`installGlobalClaude`, `installWorkspaceClaude`, `readTree`, `sortedKeys`,
`rulePath`, `skillPath`, `skillFrontmatter`, `splitSkill`,
`authoringMarkers`, `installedCeilings`, `emphasisBaseline`, `codeFence`,
`codeSpan`, `capitalsWord`, `knownAcronyms`, `emphasisWords`,
`tickedLSHName`, `knownLSHNames`, `indexEntries`, `workspaceOnlyInRules`,
`pointsAtInstalledFile`, `retiredWorkflowReference`,
`assertRenderedFilesClean`, `assertNoRetiredWorkflowReference`, the
`routing*` family of `routing_eval_test.go`, `update`, and everything
prefixed `contract` in `agentguidance_contract_test.go`.

`.deadcode-baseline.txt` names nothing in either package. `legacypilot` is
imported only by tests.

## 3. Behavior

### 3.1 Inventories

- `ClaudeGlobalRuleNames()` → `lsh-orchestrator.md`, `lsh-odd.md`,
  `lsh-safety.md` (the constants `claude.RuleOrchestrator`, `RuleODD`,
  `RuleSafety`), in this order.
- `ClaudeGlobalSkillNames()` → `lsh-review-lifecycle`,
  `lsh-review-stop-codes`, `lsh-verification`, `lsh-writer-handoff`,
  `lsh-skill-discovery`, `lsh-maintenance-workflows`, `lsh-blocking-prompts`,
  `lsh-odd-reference`, `lsh-odd-feature-tracking`, in this order.
- Both return a new slice on every call.

### 3.2 Review contract resolution (`reviewExecutionContract`)

In order:

1. `capabilitymanifest.ForAgent(agent)` fails → return its error unchanged.
2. `model.SupportsReceiptDrivenDevelopment(agent)` is false → the "does not
   receive" error.
3. Choose the source: the argument when non-nil, otherwise the package
   fallback read under the read lock. Neither → the "was not wired" error
   wrapping `ErrMissingReviewContract`.
4. Call the source with the runtime id; return its error unchanged.
5. `BeforeStopCodes` or `StopCodes` blank (whitespace only) →
   `ErrMissingReviewContract`. An empty `AfterStopCodes` is accepted.
6. Return the contract as the source gave it.

`RenderOrchestratorWithSource(agent, source)` returns the first of the two
texts of `renderPromptSections(agent, RoutingOptions{ReviewContract: source})`
and its error; on error the text is empty. Only `claude-code` renders.

### 3.3 Delivery resolution (shared by the injector and the path reporter)

`RoutingPathsWithOptions(targetDir, agent, options)` reports the paths
`InjectRoutingWithOptions` may write, without touching the disk:

1. `targetDir` blank after trimming whitespace → `ErrInvalidTarget` (first
   row of the error table).
2. `agents.NewAdapter(agent)` fails → the "resolve routing guidance adapter"
   error. This is **not** `ErrInvalidTarget`.
3. `agent` is `claude-code` **and** `options.ClaudeGlobalModules`:
   - `adapter.GlobalConfigDir(targetDir)` must be absolute, and
     `adapter.SystemPromptFile(targetDir)` must be absolute and sit directly
     in that directory; otherwise the matching `ErrInvalidTarget` error. A
     relative `targetDir` therefore fails here.
   - Paths, 22 in this order:
     1. the prompt file (`<config>/CLAUDE.md`);
     2. `<config>/lsh/orchestrator/orchestrator-<module>.md` for each known
        module name, in the order of `orchestratorModuleNames` (8 paths);
     3. `<config>/lsh/orchestrator/.lsh-orchestrator-module-ownership.json`;
     4. `claude.RulePath(targetDir, name)` for the three rule names;
     5. `<skills dir>/<skill>/SKILL.md` for the nine skill names, where the
        skills directory is `(&claude.Adapter{}).SkillsDir(targetDir)`.
4. Otherwise (the default): the prompt file alone,
   `adapter.SystemPromptFile(targetDir)`; a blank value is `ErrInvalidTarget`.
   A relative `targetDir` is accepted and yields a relative path.

The options' review contract and model assignments are not consulted, so the
reporter works with `RoutingOptions{}`.

### 3.4 `InjectRoutingWithOptions`

Order of work:

1. **Render first**: `newPromptRenderer(agent, options)`. Any error is
   returned with a zero `Result` before the target is looked at and before
   anything is written. (A blank target with a failing source reports the
   source error.)
2. Resolve the delivery (3.3); its error is returned with a zero `Result`.
3. Global delivery → 3.6. Otherwise single-file delivery → 3.5.

`buildClaudeGlobalFiles(renderer)` produces the global file set:

- rules, in order: `renderer.render("rules/lsh-orchestrator.md")`,
  `renderer.render("rules/lsh-odd.md")`, then `lsh-safety.md` whose content is
  `InjectRemoteAuthorization("")`;
- skills, in the order of `ClaudeGlobalSkillNames`: each
  `renderer.render("skills/<name>.md")`, which must pass
  `skillBody(name, content)`;
- the first error stops it and returns a zero value.

### 3.5 Single-file delivery

1. Take `orchestrator, routing` from `renderPromptSections(agent, options)`.
2. `routing = InjectRemoteAuthorization(routing)`: the remote authorization
   block is nested at the end of the routing text.
3. Read the prompt file (missing = empty; other failure →
   `read file "<path>": <cause>`).
4. New content = `filemerge.InjectMarkdownSection(injectOrchestratorSection(existing, orchestrator), "agent-routing", routing)`.
5. Write it with `filemerge.WriteFileAtomic`, mode = the existing file's mode
   or `0644` for a new file (parent directories are created by the writer).
6. Return `Result{Changed: <the writer's Changed>, Files: [promptPath]}`.
   `Files` always holds the prompt path, also when nothing changed.

`injectOrchestratorSection(existing, orchestrator)`:

- the text already holds the opening marker `<!-- lsh:orchestrator -->`
  anywhere → `InjectMarkdownSection(existing, "orchestrator", orchestrator)`
  (replace in place);
- otherwise, when `<!-- lsh:agent-routing -->` occurs **at the start of a
  line** (first such occurrence) → insert, directly before it, the block
  `<!-- lsh:orchestrator -->` + newline + the orchestrator text with trailing
  newlines trimmed + newline + `<!-- /lsh:orchestrator -->` + two newlines;
- otherwise → `InjectMarkdownSection(existing, "orchestrator", orchestrator)`
  (append at the end). A routing marker in the middle of a line does not
  count, so the orchestrator block then lands after the routing block.

Resulting file on a fresh install:

```text
<!-- lsh:orchestrator -->
...orchestrator text...
<!-- /lsh:orchestrator -->

<!-- lsh:agent-routing -->
...routing text...

<!-- lsh:remote-authorization -->
...remote authorization contract...
<!-- /lsh:remote-authorization -->
<!-- /lsh:agent-routing -->
```

Each of the six markers appears exactly once. Text outside the two outer
sections is preserved byte for byte. A second identical call rewrites nothing
(`Changed == false`). No rule, skill or module file is created.

### 3.6 User-global delivery

Input: the file set of 3.4 and `homeDir = targetDir`.

1. `agents.NewAdapter(claude-code)`; its error is returned as is.
2. **Plan the legacy retirement first** (3.7). An invalid ledger, an unsafe
   module directory or a non-regular known module path returns that error
   with a zero `Result` before any file is written.
3. **Rules**, in order: `claude.WriteRule(homeDir, name, content)`. A failure
   returns `write rule "<name>": <cause>` with the result gathered so far.
4. **Skills**, in order: `filemerge.WriteFileAtomic(<skills dir>/<name>/SKILL.md, content, 0644)`.
   A failure returns `write skill "<name>": <cause>` with the result so far.
5. **Migrate `CLAUDE.md`**:
   `claude.RemovePromptSections(homeDir, "orchestrator", "agent-routing", "remote-authorization")`.
   A missing `CLAUDE.md` is never created. Failure →
   `migrate orchestrator blocks out of CLAUDE.md: <cause>` with the result so
   far.
6. **Run the retirement step**; the paths it reports are appended, and its
   error (if any) is returned together with the result.

`Result`: `Files` lists only what changed, in this order: rules, skills,
`CLAUDE.md`, retired module files (known-name order), the ledger. `Changed`
is true when any of them changed. A second run returns `Changed == false`
and no files.

File facts:

- Rule and skill files are created `0644`; an existing file keeps its mode.
  There is **no ownership record** for them: a rule or skill the user edited
  is overwritten.
- `lsh-safety.md` is exactly `InjectRemoteAuthorization("")`.
- When `CLAUDE.md` held nothing but the managed sections it is left as an
  empty file, not removed.
- Nothing is rolled back here on a mid-way failure; the callers
  (`internal/cli` install and sync) snapshot every path of 3.3 beforehand.

### 3.7 Legacy module retirement inside the global delivery

Planning (`before any write`):

1. Probe the ledger (3.10). No ledger → the step does nothing and reports no
   paths.
2. Otherwise build a removal plan (3.8). Its error aborts the delivery.

Running the step:

1. `stage` then `finalize` the removal plan: module files the ledger owns are
   removed, then the ledger is removed. A `stage` error is returned as is; a
   `finalize` error is returned as
   `retire legacy orchestrator modules: <cause>` joined with the outcome of
   restoring the plan.
2. Try to remove the module directory `<config>/lsh/orchestrator` and then
   its parent `<config>/lsh`, each with a plain non-recursive remove whose
   outcome is ignored: they disappear only when empty.
3. Report the retired module paths followed by the ledger path.

Edited, unowned and unknown files in the module directory stay, and then so
do both directories.

### 3.8 Module plan (`prepareDesiredOrchestratorModules`, `stage`, `finalize`, `restore`)

A plan covers the module directory `D = <configDir>/lsh/orchestrator`, the
ledger `D/.lsh-orchestrator-module-ownership.json` and the eight known module
files. `desired` maps a module **file name** to the bytes it should hold; it
is empty for a removal. `observed(path)` is a test hook called once per path,
after the path was checked and before its content is captured.

**Preflight** (writes nothing, creates no directory):

1. `configDir` not absolute → error.
2. For `<configDir>/lsh` then `D`, without following links: stop at the first
   one that does not exist; a stat failure →
   `stat orchestrator module directory: <cause>`; anything that is not a real
   directory (a file, a symlink even to a directory) →
   `orchestrator module directory <path> is not a real directory`. A
   symlinked `configDir` itself is fine.
3. Read the ledger with `managedownership.Read`, allowed names = the eight
   module file names. A missing ledger is an empty one. Errors are returned
   unchanged.
4. Call `observed(ledgerPath)`, then capture the ledger in a mutation journal
   rooted at `configDir`. The captured content must agree with what step 3
   read: absent exactly when step 3 found none, otherwise decoding to an
   equal ledger. Otherwise →
   `orchestrator module ledger <path> changed during preflight`.
5. For each known module file, in `orchestratorModuleNames` order:
   - it must be absent or a regular file (checked without following links),
     else `orchestrator module <path> is not a regular file` — also for names
     that are not in `desired`;
   - call `observed(path)`, then capture it; classification uses the
     **captured** bytes;
   - *owned* = present, the ledger has an entry for the name, and the SHA-256
     of the captured bytes equals the entry;
   - name in `desired`:
     - present, not owned, and different from the desired bytes →
       `orchestrator module <path> is modified or not owned by lsh`;
     - otherwise the new ledger gets `name → hash(desired bytes)`, and the
       file is a **write** (absent or different) or an **adoption** (present
       with identical bytes, owned or not);
   - name not in `desired`: owned → **retire**; anything else is left alone.
6. The ledger needs writing when none existed or when the new entry map
   differs from the old one.

A **removal plan** is the same preflight with an empty `desired`, plus:
`finalize` removes the ledger instead of writing it, and only when a ledger
file existed at capture time.

Every error returns a nil plan.

**`stage()`** — once only (a second call →
`orchestrator modules already staged`). Writes each *write*, then re-writes
each *adoption* with its identical bytes, through the journal with create
mode `0644`; an existing file keeps its mode, and missing directories are
created by the journal's writer (private, `0700`). A file that changed since
preflight fails with the journal's conflict error, wrapped as
`stage orchestrator module: ...`, and is left as the user made it. Retired
names and the ledger are not touched.

**`finalize()`** — requires exactly one prior `stage` and may run once
(otherwise `orchestrator modules finalize requires one prior stage`). Removes
each retired file through the journal, then, when the ledger needs writing:
removal plan → remove the ledger; otherwise write the new ledger (4.1) with
create mode `0644` (an existing ledger keeps its mode).

**`restore()`** — the journal's `Restore`: puts back every before-image the
plan changed and removes files it created, refusing files changed since.
Directories it created stay.

Idempotence: preparing the same `desired` again after a successful
stage+finalize yields a plan with no writes, no retirements and
`writeLedger == false`; running it changes nothing.

### 3.9 Core transaction (`commitPreparedOrchestratorCoreAt`)

Publishes a merged prompt file together with a module plan, core first.

1. `configDir` must be absolute; `corePath` must be absolute and sit directly
   in `configDir` (compared after cleaning both).
2. Capture `corePath` in its **own** journal rooted at `configDir`; merge:
   `merged = merge(<captured content, or "" when absent>)`.
3. `prepare()` builds the module plan; its error is returned with a zero
   `Result`.
4. `files` = `corePath`, the plan's writes, its adoptions, its retirements,
   and the ledger path — always all of them, changed or not.
5. `stage` the plan → write `merged` to `corePath` (create mode `0644`,
   existing mode kept) → call `published()` → `finalize` the plan.
6. Success → `Result{Changed, Files: files}` where `Changed` is true when the
   core was absent or differs from `merged`, or the plan had a write, a
   retirement, or a ledger write/removal.

**Rollback** on any failure in step 5: restore the core journal first.

- core restored, modules restored → `Result{Files: files}` (`Changed` false)
  and the original error;
- core restore failed → modules are **not** rolled back;
  `Result{Changed: true, Files: files}` and the original error joined with
  `restore orchestrator core; modules not rolled back: <cause>`;
- core restored, module restore failed → `Result{Changed: true, Files: files}`
  and the original error joined with `restore orchestrator modules: <cause>`.

### 3.10 Ledger probe, `ClaudeGlobalModulePaths`, `RetireClaudeGlobalModules`

The probe, for `homeDir` and `claude-code`:

1. `agents.NewAdapter` error → returned as is.
2. Config directory and prompt file are validated exactly as in 3.3 (same two
   `ErrInvalidTarget` messages).
3. Stat `<config>/lsh/orchestrator/.lsh-orchestrator-module-ownership.json`
   without following links. Not found, **or** a "not a directory" error (a
   file sits where `lsh` or `lsh/orchestrator` would be) → no ledger. Any
   other failure → `stat orchestrator module ledger: <cause>`. Otherwise the
   ledger is present; its content is not read.

`ClaudeGlobalModulePaths(homeDir)`: no ledger → `nil, nil`. Ledger present →
the first ten paths of 3.3 (prompt file, eight module files, ledger).

`RetireClaudeGlobalModules(homeDir, contract)`:

1. Probe. Error → zero `Result` and the error. No ledger → zero `Result`,
   nil; the source is not called and nothing changes.
2. Render the monolith with `RenderOrchestratorWithSource(claude-code, contract)`;
   its error is returned before any write.
3. Run the core transaction (3.9) with
   `merge = injectOrchestratorSection(existing, monolith)`, a removal plan and
   a `published` hook that does nothing.

Effects: only the orchestrator section of `CLAUDE.md` changes (routing and
user text stay, the file keeps its mode); module files the ledger owns and
the ledger are removed; edited, unowned and unknown files stay; **the module
directory stays even when empty** (unlike 3.7). `Result.Files` = prompt file,
retired module paths in known-name order, ledger path. A second call finds no
ledger and returns a zero `Result`.

### 3.11 `InjectRemoteAuthorization(prompt)`

Returns
`filemerge.InjectMarkdownSection(prompt, "remote-authorization", <trimmed embedded contract>)`:

- no such section → appended at the end after one blank line (or alone when
  `prompt` is empty);
- section present → its body replaced in place;
- applying it twice gives the same text.

The contract is the embedded file `generic/remote-authorization-contract.md`
with surrounding whitespace trimmed; a missing asset panics (`MustRead`).

`InjectRemoteAuthorization("")` is exactly:

```text
<!-- lsh:remote-authorization -->
<contract text>
<!-- /lsh:remote-authorization -->
```

with one trailing newline.

### 3.12 `legacypilot.Install(home)`

1. `agentguidance.InjectRoutingWithOptions(home, claude-code, RoutingOptions{ReviewContract: reviewassets.ReviewContractFor})`
   — the single-file delivery, so existing text in `CLAUDE.md` is kept.
2. `MkdirAll(<home>/.claude/lsh/orchestrator, 0755)`.
3. For each name in `ModuleFiles`: write the file with the content
   `# legacy <name>` plus a newline, mode `0644` (overwriting).
4. Write the ledger (4.2) with mode `0644` (overwriting).

The first error is returned unwrapped. Calling it again reproduces the same
tree, repairing edited modules and a damaged ledger.

## 4. File formats

### 4.1 Module ledger written by `finalize`

`<config>/lsh/orchestrator/.lsh-orchestrator-module-ownership.json`:
two-space indented JSON of `orchestratorModuleLedger` (member order
`version`, `files`; `files` keys sorted), one trailing newline. `version` is
`managedownership.Version` (1). Values are lowercase hex SHA-256 of the file
bytes.

```json
{
  "version": 1,
  "files": {
    "orchestrator-skills.md": "5a1f...64 hex...",
    "orchestrator-writer.md": "0c9e...64 hex..."
  }
}
```

### 4.2 Ledger written by `legacypilot.Install`

Same file, but encoded from a map, so the members come out in alphabetical
order: `files` first, then `version`:

```json
{
  "files": {
    "orchestrator-delegation.md": "<sha256 of \"# legacy orchestrator-delegation.md\\n\">",
    "orchestrator-maintenance.md": "...",
    "orchestrator-skills.md": "...",
    "orchestrator-verification.md": "...",
    "orchestrator-writer.md": "..."
  },
  "version": 1
}
```

Both forms are read by the same reader; member order does not matter to it.

### 4.3 Embedded assets

| Path | Read by | Use |
|---|---|---|
| `generic/remote-authorization-contract.md` | `InjectRemoteAuthorization` | managed section body |
| `claude/orchestrator/rules/lsh-orchestrator.md`, `rules/lsh-odd.md` | `render.go` | the two authored rules |
| `claude/orchestrator/skills/<skill>.md` (nine) | `render.go` | the skills |
| `claude/orchestrator/workspace/orchestrator.md`, `workspace/routing.md` | `render.go` | optional, absent today |

A rendered skill file has this shape (checked by `skillBody`):

```text
---
name: lsh-verification
description: "..."
---

<body>
```

## 5. Tests and file placement

Existing tests: 18 files in `agentguidance`, internal and external packages
mixed (2.4); none in `legacypilot`. They include wording, size and routing
checks on the rendered prompt that depend on the embedded prose.

Added:

- `agentguidance_contract_test.go` (external package `agentguidance_test`,
  19 tests): delivery resolution, both deliveries, migration, retirement,
  error strings and "nothing changed" on refusal. It asserts markers, paths,
  modes and result ordering, not prompt sentences, and uses its own review
  contract source.
- `legacypilot/legacypilot_contract_test.go` (external package
  `legacypilot_test`, 4 tests).

### Not pinned by a contract test

- The module plan and core transaction internals (3.8, 3.9): unexported;
  the existing internal tests `orchestrator_module_install_test.go` and
  `orchestrator_module_transaction_test.go` cover them, including the
  preflight window and both rollback outcomes.
- `write rule`, `write skill`, `migrate orchestrator blocks out of CLAUDE.md`
  and `retire legacy orchestrator modules` failures: they need a filesystem
  fault after the plan succeeded.
- The `ErrInvalidTarget` messages for a prompt file outside the config
  directory and for an adapter without a prompt file: the only registered
  adapter cannot produce them.
- `stat orchestrator module ledger` and `stat orchestrator module directory`
  failures other than "not found" and "not a directory".
- The "was not wired" error with no source at all: the external test binary
  wires a package fallback in `TestMain`; the existing internal test
  `review_contract_source_test.go` covers it.
- `the orchestrator prompt includes the review contract, which ... does not receive`:
  every runtime the manifest knows receives it today.

## 6. Defects and oddities (pinned as-is)

1. **Rules and skills have no ownership record.** The global delivery
   overwrites a rule or skill file the user edited, without notice.
2. **The global delivery has no rollback of its own.** A failure after the
   first rule was written leaves a partial install and returns the partial
   result; recovery depends on the caller's snapshot.
3. **Two retirement paths disagree about directories**: the global delivery
   removes the emptied `lsh/orchestrator` and `lsh` directories;
   `RetireClaudeGlobalModules` leaves them.
4. **`ClaudeGlobalModulePaths` reports ten paths for any ledger file**, even
   an unparsable one; the content is only validated when retiring.
5. **A migrated `CLAUDE.md` that held only managed sections is left empty**
   instead of being removed.
6. **The single-file `Result.Files` always lists the prompt file**, while the
   global delivery lists only changed files.
7. **The core transaction's `Result.Files` always includes the ledger path
   and adopted modules**, whether or not they changed.
8. **A routing marker in the middle of a line** makes the orchestrator block
   land after the routing block instead of before it.
9. **The single-file delivery resolves the review contract twice** (once to
   validate, once to render), so a source with side effects runs twice.
10. **`legacypilot` writes the ledger with `files` before `version`**, unlike
    the production writer; only the reader's indifference makes that work.
11. **Known module names include three (`tracking`, `memory`, `prompts`) that
    `legacypilot` never writes**; they exist so files from still older
    installs can be retired.
12. **Render errors win over target errors**: a blank target directory with a
    failing contract source reports the source failure.
13. **A stale package-level fallback source** (`reviewContractSource`) exists
    in production code only so tests can set it.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/components/agentguidance/orchestrator_module_install_test.go` | deleted; rewritten as `internal/components/agentguidance/module_plan_lifecycle_test.go` (`tests-k26.md`) |
| `internal/components/agentguidance/orchestrator_module_transaction_test.go` | deleted; rewritten as `internal/components/agentguidance/module_core_publication_test.go` (`tests-k26.md`) |
