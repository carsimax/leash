# Package `internal/components/persona` — behavior specification

Import path: `github.com/gentleman-programming/gentle-ai/v5/internal/components/persona`

Source files today: `inject.go`, `resources.go`. Package name `persona`.

## 1. Purpose

Installs the "persona" component for one agent: the tone and working-rules
guidance the agent loads every session. For Claude Code this is three managed
resources:

1. a rule file (`~/.claude/rules/lsh-commits.md`) holding the commit rule, at
   user scope; or a marker-delimited `persona` block in the prompt file
   (`CLAUDE.md`), at workspace scope and for any other adapter;
2. the output-style file (`output-styles/neutral.md`);
3. the `outputStyle` member of the agent's settings file, which selects that
   style.

At user scope the package also **retires** the `persona` block earlier
releases wrote into `~/.claude/CLAUDE.md`.

The package has no state: every call recomputes what should be on disk and
writes only what differs. It takes no lock and performs no rollback; callers
(`internal/cli`) snapshot the paths first, using `ResourcePlan` and the
adapter to learn them.

Dependencies:

| Package | Used for |
|---|---|
| `internal/agents` | the `Adapter` interface (capabilities and paths) |
| `internal/agents/claude` | `WriteRule`, `RuleCommits`, `RemovePromptSections` (`docs/specs/go/agents-claude.md`) |
| `internal/assets` | `MustRead` of the four embedded assets in section 4 |
| `internal/components/filemerge` | `InjectMarkdownSection`, `WriteFileAtomic`, `MergeJSONCObjects`, `MergeJSONObjectsForPath`, `ExistingFileMode`, `CommentsNotPreservedWarning`, `WriteResult` (`docs/specs/go/filemerge.md`) |
| `internal/model` | `AgentID`, `PersonaID`, `AgentClaudeCode`, `PersonaNeutral`, `StrategyMarkdownSections` |

### Importers and the identifiers they use

| Importer | Identifiers |
|---|---|
| `internal/cli/run.go` | `Inject`, `InjectForSync`, `InjectWorkspace`, `InjectForSyncWorkspace` — each is **assigned to a package variable** and later swapped by tests, so all four must keep the identical function type `func(string, agents.Adapter, model.PersonaID) (persona.InjectionResult, error)`; `ResourcePlanFor(...).OutputStyle()`, `ResourcePlanFor(...).OutputStylePaths(dir).Write` |
| `internal/cli/sync.go` | `ResourcePlanFor`, `OutputStylePaths(...)` (`.Write`, `.Backup`) |
| `internal/cli/sync_noop_backup_test.go` | `InjectionResult` (builds a replacement injector) |
| `internal/components/agentguidance/retired_workflow_ratchet_test.go` | `Inject` |
| `internal/components/golden_test.go` | `Inject`, `InjectWorkspace` with the real Claude adapter; compares the written files with goldens under `internal/testdata/golden` (do not regenerate) |
| `internal/components/persona/resources_test.go` (external package) | `ResourcePlanFor`, `OutputStyle`, `OutputStylePaths` |

Callers read `InjectionResult.Changed`, `.Files` and `.Warnings`.

## 2. Exported API

```go
type InjectionResult struct {
	Changed  bool
	Files    []string
	Warnings []string
}

func Inject(homeDir string, adapter agents.Adapter, persona model.PersonaID) (InjectionResult, error)
func InjectForSync(homeDir string, adapter agents.Adapter, persona model.PersonaID) (InjectionResult, error)
func InjectWorkspace(workspaceDir string, adapter agents.Adapter, persona model.PersonaID) (InjectionResult, error)
func InjectForSyncWorkspace(workspaceDir string, adapter agents.Adapter, persona model.PersonaID) (InjectionResult, error)

type OutputStyle struct {
	Name      string
	File      string
	AssetPath string
}

type OutputStylePaths struct {
	Write  string
	Backup []string
}

type ResourcePlan struct{ /* no exported fields */ }

func ResourcePlanFor(persona model.PersonaID) ResourcePlan
func (p ResourcePlan) OutputStyle() (OutputStyle, bool)
func (p ResourcePlan) OutputStylePaths(dir string) OutputStylePaths
```

No exported constants, variables or error values. `ResourcePlan` methods have
value receivers; its zero value is the plan that owns nothing. `OutputStyle`
is comparable.

### Unexported identifiers the package's own tests use (must exist, same shape)

| Identifier | Shape | Contract |
|---|---|---|
| `personaContent` | `func personaContent(agent model.AgentID, residualContentAvailable bool) string` | Returns the embedded asset `claude/persona-neutral-residual.md` when the flag is true **and** the agent is `model.AgentClaudeCode`; otherwise `generic/persona-neutral.md`. Byte-identical to the asset, never empty. |
| `residualChannel` | `func residualChannel(adapter agents.Adapter) bool` | Equals `adapter.SupportsOutputStyles()`. |
| `mergeJSONFileToleratingMalformed` | `func mergeJSONFileToleratingMalformed(path string, overlay []byte, fallback *error) (filemerge.WriteResult, error)` | The settings merge of 3.5, including the tolerance rule. Tests pass `new(error)` as `fallback`; it must be written through only when the comment-preserving merge refused. A malformed *overlay* (`{"outputStyle":"Neutral"`) over a valid file returns the zero result and `nil` and leaves the file untouched. |
| `osReadFile` | `var osReadFile func(path string) ([]byte, error)` | The read of the settings file goes through this variable. Default: returns `(nil, nil)` for a missing file and `read json file "<path>": <cause>` (cause wrapped) for any other failure. Tests replace it with a function that fails and expect the merge to return that error. |

### Names already declared by test files (do not reuse in non-test code)

Internal test package `persona`: `TestMain`, `claudeAdapter`,
`claudeOutputStyleLanguageGuardrails`, `assertLanguageGuardrails`,
`legacyClaudePersonaBlock`, `availableSkillsIsAuthoritative`,
`legacyKimiOutputStyleGentlemanLines`, `legacyKimiOutputStyleNeutralLines`,
`retiredKimiOutputStyleNeutralLines`, `movedPersonaRule`,
`assertMovedPersonaRules`, `neutralMovedRules`, `commitsLine`, and every
`Test…` name in `inject_test.go` and `rules_test.go`. `TestMain` calls
`testenv.Isolate()`, which unsets `XDG_CONFIG_HOME`, `LSH_HOME` and
`LSH_ENGRAM_BIN` for the whole test binary. The contract tests live in the
external package `persona_test`.

## 3. Behavior

### 3.1 `ResourcePlanFor`, `OutputStyle`, `OutputStylePaths`

- `ResourcePlanFor(model.PersonaNeutral)` (the ID `"neutral"`, matched exactly
  and case-sensitively) returns a plan that owns one output style. Every other
  ID, including `""`, returns the empty plan.
- `OutputStyle()` on the owning plan returns
  `OutputStyle{Name: "Neutral", File: "neutral.md", AssetPath: "claude/output-style-neutral.md"}, true`;
  on the empty plan the zero `OutputStyle` and `false`. The returned value is
  a copy.
- `OutputStylePaths(dir)`: when `dir == ""` or the plan is empty, the zero
  value (`Write == ""`, `Backup == nil`). Otherwise `Write` is
  `filepath.Join(dir, "neutral.md")` and `Backup` is a one-element slice
  holding the same path. Pure: nothing is read or created.

### 3.2 The four entry points

`Inject` and `InjectForSync` are the same operation at **user scope**;
`InjectWorkspace` and `InjectForSyncWorkspace` are the same operation at
**workspace scope**. The first argument is passed to the adapter's path
methods unchanged (a home directory or a workspace directory); it is never
resolved from the environment.

Order of work, stopping at the first error:

1. If `adapter.SupportsSystemPrompt()` is false: return the zero result and
   `nil`. Nothing is read or written, even when the adapter supports output
   styles.
2. **Prompt step** (3.3).
3. **Output-style step** (3.4), only when `adapter.SupportsOutputStyles()`.
4. **Settings step** (3.5), only when `adapter.SupportsOutputStyles()`.

Result on success:

- `Files`: the paths handled, in the order of the steps, each listed whether
  or not it changed (exact lists in the table below). Never de-duplicated.
- `Changed`: true when at least one step changed bytes on disk.
- `Warnings`: `nil`, or one string from 3.5.

On any error the result is the zero value and the error is returned as
produced by the failing step (no extra wrapping). **Earlier steps are not
undone** (pinned as-is; callers restore from their snapshot).

`Files` for the real Claude adapter and the neutral persona, `H` = the
directory argument:

| Scope | `Files` |
|---|---|
| user | `H/.claude/rules/lsh-commits.md`, then `H/.claude/CLAUDE.md` **only when a block was removed from it**, then `H/.claude/output-styles/neutral.md`, `H/.claude/settings.json` |
| workspace | `H/.claude/CLAUDE.md`, `H/.claude/output-styles/neutral.md`, `H/.claude/settings.json` |

With a persona that owns no output style (anything but `neutral`) steps 3 and
4 do nothing: `Files` is just the prompt-step entries, and neither the style
file nor the settings file is created or read.

Idempotence: a second identical call returns `Changed == false`, the same
`Files`, and rewrites nothing (the writer compares bytes first, so inodes and
timestamps are untouched).

### 3.3 Prompt step

Exactly one of three branches runs:

**A. Claude user scope** — user scope, `adapter.Agent() == model.AgentClaudeCode`
and `adapter.SupportsOutputStyles()`:

1. Write the rule file through `claude.WriteRule(dir, claude.RuleCommits, <asset claude/rule-commits.md>)`.
   The file is `dir/.claude/rules/lsh-commits.md`; its content is the asset
   with one `"\n"` appended if it does not already end in one; new files get
   mode `0644`, an existing file keeps its mode. Its path is appended to
   `Files`.
2. Remove the `persona` marker block from `dir/.claude/CLAUDE.md` through
   `claude.RemovePromptSections(dir, "persona")`. A missing file is **not
   created**. When the file had no block it is not rewritten and its path is
   **not** added to `Files`. When a block was removed the file is rewritten
   (all other bytes kept; removal rules in `filemerge.md` 3.8), `Changed`
   becomes true and the path is appended to `Files`. A file that held only the
   block becomes an empty file; it is not deleted. A read failure other than
   "missing" is the error `read file "<path>": <cause>`.

   The rule file is written before the prompt file is inspected, so a failure
   in (2) leaves the rule file on disk.

**B. Marker block** — any other case where
`adapter.SystemPromptStrategy() == model.StrategyMarkdownSections`:

1. Path = `adapter.SystemPromptFile(dir)`. Read it; missing means empty; any
   other read failure is `read file "<path>": <cause>` (cause wrapped).
2. Body = `claude/persona-neutral-residual.md` when the agent is
   `model.AgentClaudeCode` and the adapter supports output styles, otherwise
   `generic/persona-neutral.md`. The body does **not** depend on the persona
   ID: a non-neutral persona still gets the neutral text (pinned as-is).
3. New text = `filemerge.InjectMarkdownSection(existing, "persona", body)`:
   the block `<!-- lsh:persona -->` … `<!-- /lsh:persona -->` is replaced in
   place or appended; everything outside is preserved.
4. Write atomically (create mode `0644`, existing mode kept, parents created).
   The path is appended to `Files` whether or not it changed.

   Consequences: Claude at workspace scope gets the residual body in
   `<workspace>/.claude/CLAUDE.md` and no rule file; an adapter that reports
   the Claude ID but no output styles gets branch B with the generic body,
   even at user scope.

**C. Neither** — a different prompt strategy: nothing is written for the
prompt and nothing is appended to `Files`.

### 3.4 Output-style step

Runs when the adapter supports output styles, the plan owns a style and
`adapter.OutputStyleDir(dir)` is non-empty. Writes the embedded asset named by
`OutputStyle.AssetPath`, byte for byte, to
`ResourcePlan.OutputStylePaths(adapter.OutputStyleDir(dir)).Write` (create
mode `0644`, existing mode kept, parents created) and appends that path to
`Files`. An edited style file is therefore restored on the next run. With an
empty output-style directory the step is skipped and the settings step still
runs.

### 3.5 Settings step

Runs when the adapter supports output styles, the plan owns a style and
`adapter.SettingsPath(dir)` is non-empty. It sets the top-level member
`outputStyle` to the style's `Name` (`"Neutral"`). The overlay document is

```json
{
  "outputStyle": "Neutral"
}
```

Procedure:

1. Read the settings file through `osReadFile` (missing → empty base).
2. Merge with `filemerge.MergeJSONCObjects(base, overlay)` — the
   comment-preserving merge, **whatever the file extension**. Only the
   `outputStyle` member's text is rewritten or appended; every other byte is
   kept.
3. If that merge refuses, remember its error as the *fallback cause* and merge
   with `filemerge.MergeJSONObjectsForPath(path, base, overlay)` instead: for
   a path ending in `.jsonc` this is the same comment-preserving merge again
   (so it refuses again); for any other path it is the strict merge, which
   normalizes the document and **treats an unreadable base as empty**.
4. If a merged document was produced, write it atomically with create mode
   `0644` (an existing file keeps its mode).
5. *Tolerance rule.* If steps 1–4 ended in an error whose text contains
   `invalid character` or `unexpected end of JSON`, the step succeeds with no
   write and no change. Any other error fails the whole call.
6. If a fallback cause was recorded — whether or not the fallback then
   succeeded — append to `Warnings` the string
   `filemerge.CommentsNotPreservedWarning(path, cause)`, i.e.
   `comments in <path> could not be preserved (<cause>); the file was normalized to strict JSON`.
7. Append the settings path to `Files`.

Outcomes:

| Settings file before | Path ends in | After | Result |
|---|---|---|---|
| missing | any | `{\n  "outputStyle": "Neutral"\n}\n`, mode `0644` | changed, no warning |
| `// mine\n{\n\t"model": "opus", // keep\n\t"outputStyle": "Other",\n\t"zeta": [1, 2]\n}\n`, mode `0600` | any | same text with `"Other"` → `"Neutral"`, mode `0600` | changed, no warning |
| `{\n  "model": "opus" // keep\n}\n` | any | `{\n  "model": "opus", // keep\n  "outputStyle": "Neutral"\n}\n` | changed, no warning |
| `{"a":1,"a":2} // c\n` | `.json` | `{\n  "a": 2,\n  "outputStyle": "Neutral"\n}\n` | changed; warning with cause `refuse to merge JSONC settings; resolve duplicate keys and retry: duplicate JSON key "a"` |
| `{not json\n` | `.json` | `{\n  "outputStyle": "Neutral"\n}\n` — the unreadable content is **discarded** | changed; warning with cause `refuse to merge JSONC settings; resolve duplicate keys and retry: invalid character …` |
| `{"a": ` (truncated) | `.json` | same replacement | changed; warning with cause `…and retry: EOF` |
| `{not json\n` | `.jsonc` | untouched | no error, not changed, path still in `Files`, warning still emitted |
| `{"a": ` (truncated) | `.jsonc` | untouched | **error** `refuse to merge JSONC settings; resolve duplicate keys and retry: EOF`, zero result |
| a symlink | any | link and target untouched | error `read existing file "<path>": refusing to read symlink "<path>"` |
| a directory | any | untouched | error `read json file "<path>": <cause>` |

### 3.6 Error summary

| Condition | Error text |
|---|---|
| Prompt file unreadable (not "missing"), both scopes | `read file "<path>": <cause>` |
| Settings file unreadable (not "missing") | `read json file "<path>": <cause>` |
| Settings path is a symlink | `read existing file "<path>": refusing to read symlink "<path>"` (from the atomic writer; the link's target is read for the merge but never written) |
| `.jsonc` settings whose refusal is neither "invalid character" nor "unexpected end of JSON" | the refusal text of `filemerge.MergeJSONCObjects`, unwrapped |
| Rule, prompt or style file cannot be written | the atomic writer's error, unwrapped |

A missing embedded asset panics (`assets.MustRead`); that is a build defect,
not a runtime path.

## 4. Assets and file formats

Embedded assets read (wording is owned by the prompt rewrite; this package
copies bytes and never inspects them):

| Asset | Used as |
|---|---|
| `claude/rule-commits.md` | body of `rules/lsh-commits.md` |
| `claude/persona-neutral-residual.md` | block body for Claude with output styles |
| `generic/persona-neutral.md` | block body for everything else |
| `claude/output-style-neutral.md` | `output-styles/neutral.md` (Markdown with YAML frontmatter whose `name:` is `Neutral`, the value written to `outputStyle`) |

Prompt-file block:

```
<!-- lsh:persona -->
…asset body, always ending in LF…
<!-- /lsh:persona -->
```

Settings member: `"outputStyle": "Neutral"`.

## 5. Tests and file placement

Existing internal tests (`package persona`): `inject_test.go` (Claude
install, settings merge, idempotence, block healing, asset dispatch, the
tolerance helper, symlinked settings), `rules_test.go` (user scope retires the
block and writes the commit rule; workspace keeps the block),
`main_test.go`, and an empty `persona_language_contract_test.go`. External:
`resources_test.go`. Fixture: `testdata/legacy-gentleman-style.md`.

Added: `persona_contract_test.go` (external package `persona_test`), covering
3.1–3.6 through the exported API with the real Claude adapter and a
configurable stub adapter.

`.deadcode-baseline.txt` has no entry for this package: every exported
function must stay reachable from non-test code or tests as today.
`internal/gofmtcheck` enforces gofmt.

### Not pinned by a test

- The panic on a missing embedded asset.
- The tolerance rule's `unexpected end of JSON` arm: no reachable input
  produces that text through the exported API (truncated input surfaces as
  `EOF`).
- Atomic-writer failures after the comparison read (rename, sync): covered by
  the `filemerge` suite.

## 6. Defects and oddities (pinned as-is)

1. **No rollback inside a call.** A failure in a later step leaves the rule
   file, prompt edit or style file written by earlier steps.
2. **Unreadable strict-JSON settings are replaced.** A `settings.json` that
   cannot be parsed is overwritten with a document holding only
   `outputStyle`; the only signal is the warning.
3. **Misleading warning on `.jsonc`.** When a malformed `.jsonc` file is
   tolerated, nothing is written, yet the warning says the file "was
   normalized to strict JSON", and it repeats on every run.
4. **Tolerance is decided by error text.** Two malformed `.jsonc` documents
   behave differently: `invalid character` is tolerated, a truncated document
   (`EOF`) fails the call.
5. **Comment-preserving merge is tried for every extension**, so a plain
   `.json` file is edited in place rather than normalized.
6. **Persona ID does not select the block body.** Only `neutral` exists; any
   other ID still writes the neutral block and merely skips the output style.
7. **A file reduced to nothing is kept.** Retiring the block from a
   `CLAUDE.md` that held only the block leaves an empty file.
8. **Symlinked settings fail late**, after the rule and style files were
   written.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/cli/persona_language_contract_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/sync_noop_backup_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/components/golden_test.go` | deleted; rewritten as `internal/components/installed_golden_test.go` (`tests-k5.md`) |
| `internal/components/persona/persona_language_contract_test.go` | deleted; covered by `internal/components/persona/persona_contract_test.go` |
| `internal/components/persona/resources_test.go` | deleted; covered by `internal/components/persona/persona_contract_test.go` |
