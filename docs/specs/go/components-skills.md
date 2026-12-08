# Package `internal/components/skills` — behavior specification

Import path: `github.com/gentleman-programming/gentle-ai/v5/internal/components/skills`

Source files today: `inject.go`, `presets.go`, `support.go`. Package name
`skills`.

## 1. Purpose

Installs embedded skills into a skills directory. A **skill** is a directory
embedded at `skills/<id>/` in `internal/assets` (a `SKILL.md` plus optional
reference files); installing it means copying every file of that directory to
`<skills dir>/<id>/…`. Next to the skills the package installs the **shared
references**, the files embedded under `skills/_shared/`, into
`<skills dir>/_shared/…`, substituting a runtime-identity placeholder, and
removes shared references that earlier releases installed and that no longer
exist.

It also answers three planning questions for callers that back up or verify
files: which skills are installed by default, which IDs exist at all, and
which paths an injection would write.

Stateless. No lock, no rollback: files written before a failure stay.
Directories are never resolved from the environment; every root is a
parameter or comes from the adapter.

Dependencies:

| Package | Used for |
|---|---|
| `internal/agents` | `Adapter` (`SupportsSkills()`, `SkillsDir(homeDir)`, `Agent()`) |
| `internal/assets` | `FS` (embedded tree), `Read`, `SharedSkillDir` (`"skills/_shared"`), `SharedSkillFileNames()` (sorted, slash-separated names relative to that directory, recursive) |
| `internal/components/filemerge` | `WriteFileAtomic`, `WriteResult`, `ExtractHTMLCommentSection` (`docs/specs/go/filemerge.md`) |
| `internal/model` | `SkillID`, `AgentID` and the skill ID constants |
| standard library | `fmt`, `io/fs`, `log`, `os`, `path/filepath`, `strings` |

### Importers and the identifiers they use

| Importer | Identifiers |
|---|---|
| `internal/cli/run.go` | `Inject`, `DefaultSkills`, `DirectoryPaths`, `SupportFilePaths`, `RetiredSharedReferencePaths`, `IsSDDSkill`, `SkillPathForAgent` |
| `internal/cli/sync.go` | `Inject`, `DirectoryPaths` |
| `internal/cli/compatibility_skills.go` | `DirectoryPaths`, `SharedReferencePaths`, `RetiredSharedReferencePaths`, `InjectDirectoryWithWriter` (passes a journaling writer's method as the writer) |
| `internal/cli/compatibility_skills_test.go`, `internal/components/agentguidance/routing_eval_test.go` | `InjectDirectoryWithCapability`, `AllSkillIDs` |
| `internal/components/uninstall/service.go` | `SharedReferencePaths`, `RetiredSharedReferencePaths` |
| `internal/update/upgrade/executor.go`, `internal/catalog/skills_test.go` | `AllSkillIDs` |
| `internal/components/golden_test.go` | `Inject`, `DefaultSkills` (goldens under `internal/testdata/golden`; do not regenerate) |

`InjectWithCapability` and `InjectDirectoryWithCapabilityWithWriter` are
called only inside the package and its tests; keep them exported.

## 2. Exported API

```go
type InjectionResult struct {
	Changed bool
	Files   []string
	Skipped []model.SkillID
}

func IsSDDSkill(id model.SkillID) bool

func DefaultSkills() []model.SkillID
func AllSkillIDs() []model.SkillID

func Inject(homeDir string, adapter agents.Adapter, skillIDs []model.SkillID) (InjectionResult, error)
func InjectWithCapability(homeDir string, adapter agents.Adapter, skillIDs []model.SkillID, capability string) (InjectionResult, error)
func InjectDirectoryWithCapability(skillDir string, skillIDs []model.SkillID, capability string) (InjectionResult, error)
func InjectDirectoryWithCapabilityWithWriter(skillDir string, skillIDs []model.SkillID, capability string, writeFile func(string, []byte, fs.FileMode) (filemerge.WriteResult, error)) (InjectionResult, error)
func InjectDirectoryWithWriter(skillDir string, skillIDs []model.SkillID, writeFile func(string, []byte, fs.FileMode) (filemerge.WriteResult, error)) (InjectionResult, error)

func DirectoryPaths(skillDir string, skillIDs []model.SkillID, capability string) ([]string, error)
func SkillPathForAgent(homeDir string, adapter agents.Adapter, id model.SkillID) string

func SharedReferencePaths(skillDir string) ([]string, error)
func RetiredSharedReferencePaths(skillDir string) []string
func SupportFilePaths(homeDir string, adapter agents.Adapter, skillIDs []model.SkillID) ([]string, error)
```

No exported constants, variables or error values. The writer parameter has
the signature of `filemerge.WriteFileAtomic`.

### Unexported identifiers the package's own tests use (must exist, same shape)

| Identifier | Shape | Contract |
|---|---|---|
| `sharedDirName` | untyped string constant `"_shared"` | Name of the shared-references directory inside a skills directory. |
| `runtimeAgentIDPlaceholder` | untyped string constant `"{{LSH_RUNTIME_AGENT_ID}}"` | The token replaced in shared references. |
| `compatibilityRuntimeSlot` | untyped string constant `"<runtime>"` | The value the placeholder takes in the compatibility root (3.6). |

`injectSharedReferences` is named in a test comment only.

### Names already declared by test files (do not reuse in non-test code)

Internal test package `skills`: `claudeAdapter`, `noSkillsAdapter`,
`assertNonEmptyFile`, `containsFile`, `requiredBundledSkillIDs`,
`skillFiles`, and every `Test…` name in `inject_test.go`, `presets_test.go`
and `support_test.go`. `inject_test.go` imports `internal/skillregistry`, so
this package must not be imported by `skillregistry`. The contract tests live
in the external package `skills_test`.

## 3. Behavior

### 3.1 `IsSDDSkill`

True exactly when the ID starts with the five bytes `sdd-` (case-sensitive).
`sdd-` and `sdd-anything` are true; `sdd`, `SDD-x`, `xsdd-y` and `""` are
false. These are retired IDs: no function in this package ever installs or
lists a path for one.

### 3.2 Presets

Both functions return a **new slice on every call** (callers may modify it),
in this exact order.

`DefaultSkills()` — 11 IDs:

```
lsh-judgment, go-testing, lsh-debugging, lsh-diagnose, skill-creator,
skill-improver, skill-registry, chained-pr, cognitive-doc-design,
tui-design, work-unit-commits
```

`AllSkillIDs()` — 13 IDs:

```
lsh-judgment, go-testing, lsh-debugging, lsh-diagnose, lsh-bench,
skill-creator, skill-improver, skill-registry, chained-pr,
cognitive-doc-design, tui-design, work-unit-commits,
lsh-review-defect-workflow
```

`DefaultSkills()` is `AllSkillIDs()` without the two contributor skills
`lsh-bench` and `lsh-review-defect-workflow`, relative order kept. In
`internal/model` these IDs are `SkillJudgmentDay`, `SkillGoTesting`,
`SkillDebugging`, `SkillDiagnose`, `SkillLshBench`, `SkillCreator`,
`SkillImprover`, `SkillSkillRegistry`, `SkillChainedPR`, `SkillCognitiveDoc`,
`SkillTUIDesign`, `SkillWorkUnitCommits`, `SkillRDDDefectWorkflow`. Every one
has an embedded `skills/<id>/SKILL.md`; none starts with `sdd-`.

### 3.3 Resolving skill files (`DirectoryPaths` and all injectors)

Given `skillDir` and a list of IDs, the file list is built by visiting the
IDs **in the given order**:

1. `IsSDDSkill(id)` → ignored silently (not reported anywhere).
2. The embedded directory `skills/<id>` cannot be listed (unknown ID, empty
   ID, an ID that is not a valid embedded path such as `../x`) → the ID is
   added to the *skipped* list and one line is written with the standard
   `log` package: `skills: skipping "<id>" — embedded asset not found: <cause>`.
   The run continues.
3. The embedded directory exists but has no entries → error
   `skill "<id>": embedded directory exists but is empty — build may be corrupt`.
4. Otherwise every regular file below `skills/<id>`, recursively, in the
   embedded tree's walk order (entries of each directory in ascending name
   order, a subdirectory's files at the position of its name). Each file
   `skills/<id>/<rel>` maps to `filepath.Join(skillDir, <id>, <rel>)`.
   A walk failure is `skill "<id>": enumerate embedded directory: <cause>`.

An ID listed twice contributes its files twice. No check is made against the
preset lists: any embedded directory under `skills/` is accepted, including
`_shared` (pinned as-is).

`DirectoryPaths(skillDir, ids, capability)` returns the destination paths of
that list (the skipped list is dropped; `capability` is ignored). It touches
nothing on disk.

Example: `DirectoryPaths("d", ["tui-design", "sdd-apply", "ghost", "chained-pr"], "")`
returns `d/tui-design/NOTICE.md`, `d/tui-design/SKILL.md`,
`d/tui-design/references/commands.md`, … , `d/chained-pr/SKILL.md`,
`d/chained-pr/references/chaining-details.md`.

### 3.4 `InjectDirectoryWithCapabilityWithWriter` and `InjectDirectoryWithCapability`

`InjectDirectoryWithCapability(dir, ids, cap)` is
`InjectDirectoryWithCapabilityWithWriter(dir, ids, cap, filemerge.WriteFileAtomic)`.

1. Resolve the file list (3.3); an error there returns the zero result.
2. For each file in order:
   - read the embedded content (`read "<embedded path>": <cause>` on failure);
   - empty content → error `embedded asset "<embedded path>" is empty`;
   - when `capability != ""`, replace the content by
     `filemerge.ExtractHTMLCommentSection(content, "model-"+capability)`: the
     text between `<!-- section:model-<capability> -->` and
     `<!-- /section:model-<capability> -->` when both markers are present in
     that order, otherwise the content unchanged. (No embedded skill carries
     such markers today, so a capability changes nothing.)
   - call `writeFile(destination, content, 0o644)`. An error is returned as
     `write "<destination>": <cause>` (cause wrapped) and stops the run.
3. Result: `Files` = every destination in order, changed or not; `Changed` =
   whether any writer call reported `Changed`; `Skipped` = the skipped list
   from 3.3 (`nil` when empty).

On any error the result is the zero value; files already handed to the writer
stay. The package itself performs no filesystem access in this function: all
writes go through `writeFile`. With the default writer, files are created
with mode `0644` (an existing file keeps its mode), parent directories are
created, identical content is not rewritten, and unrelated files in a skill
directory are left alone. Nothing is ever deleted here, and no shared
reference is written.

### 3.5 Shared references

- `SharedReferencePaths(skillDir)`: for each name from
  `assets.SharedSkillFileNames()` (already sorted), the path
  `filepath.Join(skillDir, "_shared", <name>)`. Errors:
  `resolve shared skill references: <cause>` when the listing fails, and
  `resolve shared skill references: embedded skills/_shared listing is empty`
  when it is empty. Pure.
- `RetiredSharedReferencePaths(skillDir)`: exactly
  `[]string{filepath.Join(skillDir, "_shared", "provider-defect-report.md")}`.
  Pure. The retired name is never among the live ones.
- `SupportFilePaths(homeDir, adapter, ids)`: `nil, nil` when
  `adapter.SupportsSkills()` is false or `adapter.SkillsDir(homeDir)` is
  empty; otherwise `SharedReferencePaths(adapter.SkillsDir(homeDir))`. The ID
  list is ignored.

**Writing shared references** into `skillDir` for a runtime string *R*,
through a writer:

1. For each live reference in order: read the embedded file
   (`read "<embedded path>": <cause>`; empty →
   `embedded asset "<embedded path>" is empty`), replace **every** occurrence
   of `{{LSH_RUNTIME_AGENT_ID}}` by *R*, and call
   `writeFile(destination, content, 0o644)`; an error is
   `write "<destination>": <cause>` (wrapped). Each destination is appended
   to `Files`.
2. Then, for each retired path: if it exists as a **regular file** (inspected
   without following symlinks) remove it and set `Changed`; a directory, a
   symlink, or a missing path is left alone. A removal failure is
   `remove retired shared reference "<path>": <cause>` (wrapped). Removed
   paths are not added to `Files`. This removal is done directly on the
   filesystem, not through the writer.

No capability filtering applies to shared references.

### 3.6 `InjectDirectoryWithWriter` — the compatibility root

Used for the shared `~/.agents/skills` root that every runtime reads.
`InjectDirectoryWithWriter(dir, ids, writeFile)`:

1. `InjectDirectoryWithCapabilityWithWriter(dir, ids, "", writeFile)`;
2. shared references (3.5) with *R* = `<runtime>`, same writer.

Result: `Files` = skill files then shared references; `Skipped` from step 1;
`Changed` true when either step changed something (including a retired file
removed while the writer reported no change). Any error returns the zero
result.

### 3.7 `InjectWithCapability` and `Inject` — one adapter

`Inject(home, adapter, ids)` is `InjectWithCapability(home, adapter, ids, "")`.

1. `adapter.SupportsSkills()` false, or `adapter.SkillsDir(home) == ""` →
   `InjectionResult{Skipped: ids}` (the caller's slice, every requested ID
   including retired ones) and `nil`. Nothing is written.
2. `InjectDirectoryWithCapability(adapter.SkillsDir(home), ids, capability)`.
3. Shared references (3.5) with *R* = `string(adapter.Agent())` (for Claude
   Code: `claude-code`) and the default atomic writer.
4. Result: `Files` = skill files then shared references; `Skipped` = unknown
   IDs only; `Changed` from both steps.

An error in step 2 means the shared references are not written; the result
is the zero value in every error case.

Example for the Claude adapter, `ids = [lsh-judgment, sdd-apply, ghost]`:
`Files` = `~/.claude/skills/lsh-judgment/SKILL.md`,
`~/.claude/skills/lsh-judgment/references/prompts-and-formats.md`, then the
seven `~/.claude/skills/_shared/*.md`; `Skipped` = `[ghost]`.

Idempotence: a second identical call reports `Changed == false` with the same
`Files` and `Skipped`.

### 3.8 `SkillPathForAgent`

`""` when `adapter.SkillsDir(home)` is empty; otherwise
`filepath.Join(adapter.SkillsDir(home), string(id), "SKILL.md")`. No check of
`SupportsSkills()`, of the ID's existence or of retirement.

### 3.9 Error summary

| Condition | Error text |
|---|---|
| embedded skill directory empty | `skill "<id>": embedded directory exists but is empty — build may be corrupt` |
| embedded walk fails | `skill "<id>": enumerate embedded directory: <cause>` |
| embedded file unreadable | `read "<embedded path>": <cause>` |
| embedded file empty | `embedded asset "<embedded path>" is empty` |
| writer fails | `write "<destination>": <cause>` |
| shared listing fails / empty | `resolve shared skill references: <cause>` / `resolve shared skill references: embedded skills/_shared listing is empty` |
| retired file cannot be removed | `remove retired shared reference "<path>": <cause>` |

## 4. Assets and layout

Embedded input (`internal/assets`, `go:embed all:skills`):

```text
skills/<id>/SKILL.md              required for every preset ID
skills/<id>/references/*.md       optional; any other file is copied too
skills/_shared/*.md               shared references (7 today)
```

Installed layout under a skills directory (for Claude Code
`~/.claude/skills`, or `<workspace>/.claude/skills`):

```text
<skills dir>/<id>/...             byte copies of the embedded files
<skills dir>/_shared/<name>       embedded file with the placeholder bound
<skills dir>/_shared/provider-defect-report.md   removed when a regular file
```

Placeholder example, in `skills/_shared/review-ledger-contract.md`:
`… --agent {{LSH_RUNTIME_AGENT_ID}} …` is installed as `… --agent claude-code …`
for Claude Code and `… --agent <runtime> …` in the compatibility root.

Optional capability sections inside a skill file (none exist today):

```
<!-- section:model-capable -->…<!-- /section:model-capable -->
<!-- section:model-small -->…<!-- /section:model-small -->
```

## 5. Tests and file placement

Existing internal tests (`package skills`): `inject_test.go` (Claude install,
references, retired IDs, unknown IDs, unsupported adapter, bundled-skill
discoverability through `skillregistry.List`, frontmatter retention),
`presets_test.go` (preset membership), `support_test.go` (shared references,
runtime binding, retired removal).

Added: `skills_contract_test.go` (external package `skills_test`): 3.1–3.8
through the exported API, with expectations derived from the embedded tree.

`.deadcode-baseline.txt` has no entry for this package. `internal/gofmtcheck`
enforces gofmt.

### Not pinned by a test

- The `log` line for an unknown ID (the standard logger's output is
  process-global; tests only observe `Skipped`).
- The empty-directory, enumerate, read, empty-asset and shared-listing
  errors: an embedded tree cannot contain an empty directory or an unreadable
  file, so these branches need a corrupt build.
- A non-identity capability section: no embedded skill has the markers.

## 6. Defects and oddities (pinned as-is)

1. **Any embedded directory is a valid ID.** `_shared` passed as a skill ID
   installs the shared references as if they were a skill, without the
   placeholder bound.
2. **Retired IDs disappear silently**: they are neither installed nor
   reported in `Skipped` — except when the adapter has no skills support,
   where `Skipped` is the whole request including them.
3. **Duplicate IDs produce duplicate `Files` entries** and repeated writes.
4. **`capability` is accepted by `DirectoryPaths` and ignored**, and is a
   no-op for content today.
5. **`SupportFilePaths` ignores its ID list**; `SkillPathForAgent` ignores
   `SupportsSkills()`.
6. **No rollback**: a failure part-way leaves earlier files installed and the
   shared references missing.
7. **Retired removal bypasses the injected writer**, so a caller journaling
   writes through its writer does not see that deletion (callers list the
   retired paths as backup targets instead).
8. **Unknown IDs are reported through the global `log` package**, not through
   the result or a caller-supplied writer.
9. **Skill directories are never pruned**: a file an earlier release
   installed inside `<id>/` and later dropped stays on disk.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/catalog/skills_test.go` | deleted; covered by `internal/catalog/catalog_contract_test.go` |
| `internal/components/golden_test.go` | deleted; rewritten as `internal/components/installed_golden_test.go` (`tests-k5.md`) |
| `internal/components/skills/presets_test.go` | deleted; covered by `internal/components/skills/skills_contract_test.go` |
