# Package `internal/skillregistry` — behavior specification

Import path: `github.com/gentleman-programming/gentle-ai/v5/internal/skillregistry`

Source files today: `registry.go`, `guard.go`. Package name `skillregistry`.

## 1. Purpose

Builds the **skill registry** of a project: a Markdown index
(`.atl/skill-registry.md`) of every skill found in the project's and the
user's skill directories, so an orchestrating agent can hand exact `SKILL.md`
paths to its subagents. The package

- discovers skills on disk (`List`), reading each `SKILL.md` frontmatter;
- renders and writes the index plus a small cache file (`Regenerate`,
  `RenderRegistry`);
- decides whether a directory is a project at all (`RefreshSkip`);
- adds `.atl/` to the project's `.gitignore` (`EnsureATLIgnored`).

It has no state and takes no lock. Home and working directory are always
parameters; nothing is read from the environment. `RefreshSkip` is advisory:
`Regenerate` and `EnsureATLIgnored` do not call it — the caller does.

Dependencies: standard library (`crypto/sha256`, `fmt`, `os`,
`path/filepath`, `regexp`, `sort`, `strings`) and
`internal/components/filemerge` (`WriteFileAtomic`,
`docs/specs/go/filemerge.md` 3.2). It must not import
`internal/components/skills` (that package's tests import this one).

### Importers and the identifiers they use

| Importer | Identifiers |
|---|---|
| `internal/app/app.go` (`lsh skill-registry refresh` / `list`) | `RefreshSkip`, `SkipNone`, `EnsureATLIgnored`, `Regenerate` (reads `.Regenerated`, `.SkillCount`, `.Reason`, `.Registry`), `List`, `ScopeForPath`; prints the `SkipReason` with `%s` |
| `internal/cli/session_hook.go` | `RefreshSkip`, `SkipNone`, `List`, `SkillEntry` |
| `internal/components/skills/inject_test.go` | `List` |

`internal/app/skill_registry_contract_test.go` compares the complete registry
file, the cache file and the `.gitignore` text byte for byte, so every string
in sections 3 and 4 is contract.

## 2. Exported API

```go
const (
	RegistryRelPath = ".atl/skill-registry.md"
	CacheRelPath    = ".atl/.skill-registry.cache.json"
)

type SkipReason string

const (
	SkipNone            SkipReason = ""
	SkipFilesystemRoot  SkipReason = "filesystem-root"
	SkipHomeDirectory   SkipReason = "home-directory"
	SkipNoProjectMarker SkipReason = "no-project-marker"
)

type SkillEntry struct {
	Name        string
	Path        string
	Description string
}

type Result struct {
	Regenerated bool
	SkillCount  int
	Reason      string
	Registry    string
	Cache       string
}

func RefreshSkip(cwd, home string) SkipReason
func UserSkillDirs(home string) []string
func ProjectSkillDirs(cwd string) []string
func Regenerate(cwd, home string, force bool) (Result, error)
func List(cwd, home string) []SkillEntry
func EnsureATLIgnored(cwd string) error
func LoadSkill(file string) (SkillEntry, bool)
func RenderRegistry(cwd string, sources []string, entries []SkillEntry) string
func ScopeForPath(cwd, path string) string
```

No exported variables or error values. `SkillEntry` and `Result` are
comparable structs.

### Unexported identifiers the package's own tests use (must exist, same shape)

| Identifier | Shape | Contract |
|---|---|---|
| `parseFrontmatter` | `func parseFrontmatter(source string) (name, description string)` | The frontmatter rules of 3.4 applied to a whole file's text. Returns `"", ""` when the text has no recognized frontmatter. The description is whitespace-collapsed; the name is not replaced by a directory name here. |

`dedupeBySkillName` and `findAllSkillFiles` appear only in test comments and
test names.

### Names already declared by test files (do not reuse in non-test code)

Internal test package `skillregistry`: `writeSkill`, `readFile`,
`containsPath`, `assertSkillEntries`, `assertRegistrySkills`, and every
`Test…` name in `registry_test.go` and `guard_test.go`. The contract tests
live in the external package `skillregistry_test`.

## 3. Behavior

### 3.1 Skill directories

`UserSkillDirs(home)` returns, in this order:

```
<home>/.pi/agent/skills
<home>/.config/agents/skills
<home>/.agents/skills
<home>/.claude/skills
```

`ProjectSkillDirs(cwd)` returns, in this order:

```
<cwd>/skills
<cwd>/.claude/skills
<cwd>/.pi/skills
<cwd>/.agent/skills
<cwd>/.agents/skills
<cwd>/.atl/skills
```

Both only join paths; nothing is checked on disk.

### 3.2 `RefreshSkip(cwd, home)`

Both arguments are cleaned lexically (not made absolute, symlinks not
resolved). First match:

| Condition | Result |
|---|---|
| `cwd` is its own parent directory | `SkipFilesystemRoot` |
| `cwd == home` | `SkipHomeDirectory` |
| `cwd` has a project marker | `SkipNone` |
| otherwise | `SkipNoProjectMarker` |

A **project marker** is any of:

- an entry named `.git` of any kind — directory, regular file (worktrees and
  submodules) or even a dangling symlink (the entry itself is inspected, not
  its target);
- `.atl` that is a directory (following symlinks); a regular file named
  `.atl` does not count;
- any of the six `ProjectSkillDirs(cwd)` that is a directory (following
  symlinks).

Consequences: the root is refused even when it equals `home`; the home
directory is refused even when it holds `.git` or `.atl`; a subdirectory of
home with a marker is accepted; a missing directory yields
`SkipNoProjectMarker`. Because the root test is lexical, `"."` and `""` are
reported as `SkipFilesystemRoot` (pinned as-is). Read-only.

### 3.3 Discovery (shared by `List` and `Regenerate`)

Inputs: absolute `cwd` and `home`.

1. **Roots.** `ProjectSkillDirs(cwd)` followed by `UserSkillDirs(home)`,
   each cleaned; a path seen before is dropped; a path that is not a
   directory (following symlinks) or cannot be listed is dropped. The
   remaining order is the **source order**.
2. **Files per root.** For each child of the root:
   - skip it when its name is excluded (3.5);
   - skip it when it does not resolve to a directory (a symlink to a
     directory counts);
   - if it contains an entry `SKILL.md` that is not a directory, it is a
     **direct skill**;
   - otherwise, if the child is a real directory (not a symlink), it is a
     **category**: each of *its* children that is a real directory (symlinks
     do not count), has a non-excluded name and contains a non-directory
     `SKILL.md` is a **nested skill**.

   Nothing deeper is examined: a `SKILL.md` directly in the root, below a
   direct skill, or two levels below a category is ignored.

   A root contributes its direct skills sorted by full path (byte order),
   then its nested skills sorted by full path. Paths are reported as found
   (through a symlinked skill directory, not resolved).
3. **Load** each file with `LoadSkill`; rejected files are dropped.
4. **De-duplicate by name.** Among entries with the same `Name`, the winner
   is the first one, in the order produced by steps 1–2, whose
   `ScopeForPath(cwd, path)` is `project`; if none is, the first one overall.
   So: project beats user regardless of root order; within a scope the
   earlier root wins; within a root a direct skill beats a nested one, and
   among equals the lower path wins.
5. **Sort** winners by `Name` ascending in byte order (uppercase before
   lowercase).

### 3.4 `LoadSkill(file)` and frontmatter

1. Read the file; any failure → `SkillEntry{}, false`.
2. Parse the frontmatter (below) for `name` and `description`.
3. If the name is empty or whitespace, use the base name of the file's
   directory.
4. If the resulting name is excluded (3.5) → `SkillEntry{}, false`.
5. Return `SkillEntry{Name, Path: file (as given), Description}, true`.

The file's own name is not checked.

**Frontmatter rules.**

- Line endings: every CRLF and every lone CR is treated as LF.
- The text must begin with exactly `---` + LF at byte 0 (no BOM, no leading
  blank line, no trailing space on the fence). Otherwise there is no
  frontmatter.
- The frontmatter ends at the first LF that is followed by `---`, searching
  from the byte after the opening fence line. Anything may follow those three
  dashes on the line, and the end of file may follow directly. If there is no
  such position there is no frontmatter. A fence pair with nothing between
  (`---` LF `---`) is not recognized unless a later line starts with `---`
  (pinned as-is).
- Each frontmatter line of the form *key* `:` *value*, where *key* starts in
  column 0 and consists only of letters, digits and `_`, is a member. Lines
  that do not match (indented lines, list items, keys with hyphens) are
  ignored. The value is the rest of the line with surrounding whitespace
  removed; it may itself contain colons and `#`.
- **Block values.** When the value is exactly `>`, `|`, `>-` or `|-`, the
  member's value is built from the following lines: a blank line contributes
  an empty piece; a line starting with a space or tab contributes its
  trimmed text; the first other line ends the block (and is then examined as
  a normal line). Pieces are joined with single spaces. Other indicators
  (`>+`, `|2`, …) are not recognized and stay as the literal value.
- **Quoted values.** Otherwise, a value of at least two bytes that starts and
  ends with the same quote character (`'` or `"`) loses that one pair. No
  escape processing happens (`'it''s'` → `it''s`).
- Only the keys `name` and `description` are used (case-sensitive); when one
  appears more than once the last wins.
- The description finally has every run of whitespace collapsed to one space
  and both ends trimmed. The name is used as extracted.

| File text | Name | Description |
|---|---|---|
| `---\nname: alpha\ndescription: Use when A\n---\nbody\n` | `alpha` | `Use when A` |
| `---\r\nname: alpha\r\ndescription: Use when A\r\n---\r\n` | `alpha` | `Use when A` |
| `---\nname:alpha\ndescription:   spaced    out   \n---\n` | `alpha` | `spaced out` |
| `---\nname: "alpha"\ndescription: "Use: when"\n---\n` | `alpha` | `Use: when` |
| `---\nname: alpha\ndescription: >\n  first line\n  second   line\n\n  after blank\nlicense: MIT\n---\n` | `alpha` | `first line second line after blank` |
| `---\ndescription: >\n  kept\nnot kept\n  nor this\nname: alpha\n---\n` | `alpha` | `kept` |
| `---\nname: alpha\ndescription: >+\n  ignored\n---\n` | `alpha` | `>+` |
| `---\nname: alpha\ndescription: first\n  second\n---\n` | `alpha` | `first` |
| `---\nmetadata:\n  name: inner\nname: alpha\n---\n` | `alpha` | (empty) |
| `---\nname: alpha\n---and more\ndescription: late\n` | `alpha` | (empty) |
| `---\ndescription: only\n---\n` in directory `dirname` | `dirname` | `only` |
| `# Title\nname: other\n`, or an unterminated block, or a BOM first, in `dirname` | `dirname` | (empty) |

### 3.5 Exclusions

A name is excluded when it is exactly `_shared` or `skill-registry`, or
starts with `sdd-` (case-sensitive). The rule is applied twice: to directory
names while scanning (root children, and children of a category), and to the
final skill name in `LoadSkill`. So a directory `sdd-init` is never scanned
whatever its frontmatter says, and a skill in directory `fine` whose
frontmatter name is `sdd-apply` is rejected. `LoadSkill` called directly on a
file inside a directory `sdd-init` with frontmatter `name: renamed` loads it:
only the resolved name is checked there. `sdd`, `my-sdd-thing` and
`skill-registry-extra` are not excluded. The exclusion is silent.

### 3.6 `ScopeForPath(cwd, path)`

Returns `"project"` when `path` is strictly inside `cwd`, otherwise `"user"`.
Both are cleaned and compared lexically (no symlink resolution, no working
directory): the relative path from `cwd` to `path` must exist, must not be
`.`, must not be `..` and must not start with `..` + separator. `path == cwd`
is `user`; `<cwd>-sibling/x` is `user`; `<cwd>/..hidden/x` is `project`; an
absolute `cwd` with a relative `path` is `user`; two relative paths are
compared as written.

### 3.7 `List(cwd, home)`

Makes both arguments absolute against the process working directory (on
failure returns `nil`), runs discovery (3.3) and returns the entries. Writes
nothing. Entry paths are absolute.

### 3.8 `RenderRegistry(cwd, sources, entries)`

Returns the registry text. Lines, in order (`<project>` is the last path
element of `cwd` as given):

```markdown
# Skill Registry — <project>

<!-- Shared disk skill registry; generated by lsh. -->

## Sources scanned

- <source 1>
- <source 2>

## Contract

**Delegator use only.** This disk index is not a summary. Pass exact `SKILL.md` paths to subagents.

`SKILL.md` remains the source of truth. Do not inject generated summaries or compact rules by default; pass paths so subagents load the full runtime contract and preserve author intent.

## Skills

| Skill | Trigger / description | Scope | Path |
| --- | --- | --- | --- |
| `<name>` | <description> | <scope> | `<path>` |

## Loading protocol

1. Match task context and target files against the index's `Trigger / description` column.
2. Pass only the matching `Path` values to the subagent under `## Skills to load before work`.
3. Instruct the subagent to read those exact `SKILL.md` files before reading, writing, reviewing, testing, or creating artifacts.
4. If no matching skill exists, proceed without project skill injection and report `skill_resolution: none`.
```

Rules:

- The dash in the title is U+2014 (em dash) with one space on each side.
- One `- ` line per source, in the given order. With no sources the heading
  is followed by two empty lines (`## Sources scanned\n\n\n## Contract\n`).
- One table row per entry, **in the given order** (no sorting, no
  de-duplication here). `<scope>` is `ScopeForPath(cwd, entry.Path)`. With no
  entries the separator row is followed by one empty line and the next
  heading.
- Every cell value (name, description, scope, path) is escaped: LF becomes a
  space, `|` becomes `\|`, surrounding whitespace is trimmed, and an empty
  result becomes `—` (U+2014). Name and path are then wrapped in backticks.
- The text ends with exactly one LF. Line ends are LF.

Pure function.

### 3.9 `Regenerate(cwd, home, force)`

1. Make `cwd` and `home` absolute (errors `resolve cwd: <cause>` /
   `resolve home: <cause>`).
2. Discover (3.3).
3. Sources = the roots in source order, each shown **relative to `cwd`** when
   it lies inside `cwd`, otherwise as its absolute path.
4. Create `<cwd>/.atl` (and parents) with mode `0755`; failure →
   `create .atl directory: <cause>`.
5. Write `RenderRegistry(cwd, sources, entries)` to
   `<cwd>/.atl/skill-registry.md` with `filemerge.WriteFileAtomic` (create
   mode `0644`; identical bytes are not rewritten); failure →
   `write registry: <cause>`.
6. Write the cache `<cwd>/.atl/.skill-registry.cache.json` the same way;
   failure → `write registry cache: <cause>`. Its content is exactly

   ```
   {"schema":1,"registry_sha256":"<64 lowercase hex digits>"}
   ```

   plus one LF, where the digest is the SHA-256 of the registry bytes just
   rendered.
7. Return `Result{Regenerated, SkillCount, Reason, Registry, Cache}`:
   `Regenerated` is true exactly when step 5 changed the registry file;
   `Reason` is `content-changed` then, `unchanged` otherwise; `SkillCount` is
   the number of entries; `Registry` and `Cache` are the two absolute paths.

All causes are wrapped. Any error returns the zero `Result`.

Properties:

- `force` has **no effect**: every call scans the disk and compares bytes.
- The cache is never consulted. A missing or altered cache is rewritten
  without `Regenerated` becoming true; an altered registry is detected and
  rewritten whatever the cache says.
- The registry is published before the cache; when the cache write fails the
  new registry stays (the next call repairs the pair).
- A project with no skill directory at all still gets both files, with an
  empty source list and an empty table. `.atl` existing as a regular file
  fails at step 4 and leaves it untouched.
- `.gitignore` is not touched.

### 3.10 `EnsureATLIgnored(cwd)`

1. Read `<cwd>/.gitignore`. Missing → empty. Other failure →
   `read .gitignore: <cause>`.
2. Split the text on LF. If any line, with surrounding whitespace (including
   a CR) trimmed, equals `.atl` or `.atl/` → return `nil` without writing.
3. Otherwise write, atomically (create mode `0644`, an existing file keeps
   its mode), the existing text followed by:
   - one LF, if the text is non-empty and does not end in LF;
   - the line `# Local AI runtime state`, unless the existing text already
     contains that string or the string `# Local Pi runtime state` anywhere;
   - the line `.atl/`.

   Failure → `write .gitignore: <cause>`.

| Before | After |
|---|---|
| (missing or empty) | `# Local AI runtime state\n.atl/\n` |
| `node_modules/` | `node_modules/\n# Local AI runtime state\n.atl/\n` |
| `# Local AI runtime state\n.codegraph/\n` | `# Local AI runtime state\n.codegraph/\n.atl/\n` |
| `x\n# Local Pi runtime state\n.pi/\n` | `x\n# Local Pi runtime state\n.pi/\n.atl/\n` |
| `a\r\n  .atl/\t\r\nb\r\n` | unchanged |
| `/.atl/\n`, `.atl/*\n`, `!.atl/\n`, `# .atl/\n` | the block is appended (these spellings are not recognized) |
| `a\r\n` | `a\r\n# Local AI runtime state\n.atl/\n` |

A second call is always a no-op. A `.gitignore` that is a symlink is read
through the link; if it needs an addition the write is refused with
`write .gitignore: read existing file "<path>": refusing to read symlink "<path>"`
and the target is untouched. A missing `cwd` is created by the write (pinned
as-is).

## 4. Files written

| Path | Content | Mode |
|---|---|---|
| `<cwd>/.atl/` | directory | `0755` |
| `<cwd>/.atl/skill-registry.md` | 3.8 | `0644` |
| `<cwd>/.atl/.skill-registry.cache.json` | 3.9 step 6 | `0644` |
| `<cwd>/.gitignore` | 3.10 | `0644` when created |

Input format: `SKILL.md` — Markdown with a leading YAML-like frontmatter
block, read with the reduced rules of 3.4:

```markdown
---
name: go-testing
description: >
  Use when writing Go tests,
  table-driven or golden.
---

# Body (never read)
```

→ `SkillEntry{Name: "go-testing", Description: "Use when writing Go tests, table-driven or golden.", Path: <file>}`.

Example registry row for it inside the project:
``| `go-testing` | Use when writing Go tests, table-driven or golden. | project | `/w/proj/skills/go-testing/SKILL.md` |``

## 5. Tests and file placement

Existing internal tests (`package skillregistry`): `registry_test.go`
(regeneration and cache, project-over-user precedence, source order,
directory lists, multi-line descriptions, exclusions, CRLF frontmatter via
`parseFrontmatter`, symlinked skill directories, nesting depth, `List`) and
`guard_test.go` (`RefreshSkip`).

Added: `skillregistry_contract_test.go` (external package
`skillregistry_test`): constants, directory lists, `RefreshSkip` table,
`ScopeForPath`, exact `RenderRegistry` output and escaping, frontmatter table
through `LoadSkill`, exclusions, discovery layout and de-duplication through
`List`, `Regenerate` (exact files, cache digest, modes, idempotence, `force`,
cache repair, error paths), `EnsureATLIgnored` table and errors.

`.deadcode-baseline.txt` has no entry for this package. `internal/gofmtcheck`
enforces gofmt.

### Not pinned by a test

- `resolve cwd` / `resolve home` and the `nil` return of `List`: making a
  path absolute fails only when the process working directory is gone.
- A root that is a directory but cannot be listed (permission-dependent).
- Atomic-writer failures after the comparison read: covered by `filemerge`.

## 6. Defects and oddities (pinned as-is)

1. **`"."` and `""` are the filesystem root** for `RefreshSkip`, because the
   root test is lexical and the arguments are not made absolute.
2. **`RefreshSkip` compares paths lexically**: a symlinked spelling of the
   home directory is not recognized as home.
3. **`force` is ignored**, and the cache file is written but never read by
   this package.
4. **Registry and cache are not published atomically as a pair.**
5. **Scope is lexical**: when `home` lies inside `cwd`, user skills are
   labelled and prioritized as `project`.
6. **Silent exclusion by name**: any user skill named `sdd-…`,
   `skill-registry` or `_shared` is dropped without a message.
7. **Frontmatter is not YAML**: an empty fence pair is not recognized, the
   closing fence matches any line starting with `---`, quotes are stripped
   without unescaping, `>+`-style indicators and plain multi-line scalars are
   not supported, inline comments are kept as text, and a BOM disables the
   block.
8. **Symlink handling is asymmetric**: a symlinked skill directory directly
   in a root is followed, a symlinked category or a symlinked skill inside a
   category is not.
9. **`RenderRegistry` trusts its input order** and derives the project name
   from `cwd` as given (`"."` yields the title `.`).
10. **`.gitignore` matching is literal**: `/.atl/`, `.atl/*` and similar
    patterns are not recognized, so an equivalent rule is appended; a missing
    project directory is created; additions use LF even in a CRLF file.
11. **`Regenerate` has no guard of its own**: called on the home directory or
    the root it creates `.atl` there; only the caller's `RefreshSkip` check
    prevents it.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/app/skill_registry_contract_test.go` | deleted; covered by `internal/app/app_contract_test.go` |
| `internal/cli/guard_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/components/skills/inject_test.go` | deleted; covered by `internal/components/skills/skills_contract_test.go` |
| `internal/skillregistry/guard_test.go` | deleted; covered by `internal/skillregistry/skillregistry_contract_test.go` |
| `internal/skillregistry/registry_test.go` | deleted; covered by `internal/skillregistry/skillregistry_contract_test.go` |
