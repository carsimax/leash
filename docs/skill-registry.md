# Skill Registry

> [!NOTE]
> These docs track `main`, which may include unreleased changes. For the latest release, see the [v4.0.0 docs](https://github.com/Gentleman-Programming/gentle-ai/tree/v4.0.0/docs).

← [Back to README](../README.md)

The shared skill registry is a project-local **disk** index of skill names, descriptions, scopes, and exact `SKILL.md` paths.

## When To Use It

The Claude Code SessionStart hook (`lsh session start`) resolves the registry in memory and injects only what Claude Code's own skill list lacks: the path pattern of the skills it lists (`~/.claude/skills` and `<project>/.claude/skills`) and a table of the skills it does not list (for example `<project>/skills` or `.atl/skills`); it writes nothing into the project. Run `lsh skill-registry list` to inspect it. `lsh skill-registry refresh` is an explicit, optional command that writes `.atl/skill-registry.md`; no hook runs it, and `lsh sync` removes the per-prompt refresh hook older versions installed.

## Runtime Flow

```text
User task
   │
   ▼
Orchestrator uses the disk index
   │
   ▼
Matches task + file context against full skill descriptions
   │
   ▼
Passes exact SKILL.md paths to subagent
   │
   ▼
Subagent reads full skills before work
   │
   ▼
Subagent executes with original skill intent preserved
```

## Refresh Flow

```text
lsh skill-registry refresh
   │
   ├─ Scan project skill roots first
   │     skills/, .claude/skills/, ...
   │
   ├─ Scan global agent skill roots second
   │     ~/.claude/skills/, ...
   │
   ├─ Parse direct skills, then one category level per root
   │     project wins; within scope the first candidate wins
   │
   └─ Compare rendered index bytes, then repair the cache hint
```

## Registry Contract

The registry is an **index**, not a generated summary. Direct readers and `list` see disk skills only. A selected subagent still reads the exact skill file.

| Field | Meaning |
| --- | --- |
| `Skill` | Skill `name` from frontmatter, or directory name fallback |
| `Trigger / description` | Full `description`, including YAML folded multiline descriptions |
| `Scope` | `project` or `user` |
| `Path` | Exact `SKILL.md` file to load |

## Skill Loading Contract

Delegators pass paths, not digested rules:

```markdown
## Skills to load before work

Read these exact files before reading, writing, reviewing, testing, or creating artifacts:

- /path/to/skills/go-testing/SKILL.md
- /path/to/skills/docs-writer/SKILL.md
```

The subagent then reads those files. This keeps the original `SKILL.md` as the source of truth and avoids breaking author intent through automatic summarization.

## Skill Authoring Flow

```text
New reusable pattern
   │
   ▼
skill-creator creates SKILL.md
   │
   ▼
skill-registry indexes SKILL.md path and full description
   │
   ▼
orchestrator passes matching paths to agents
```

## Skill Improvement Flow

```text
Existing skills
   │
   ▼
skill-improver reads the session-start registry table
   │
   ▼
Audits each indexed SKILL.md against docs/skill-style-guide.md
   │
   ├─ Audit mode: report issues only
   │
   └─ Apply mode: safely refactor skills and preserve intent
   │
   ▼
Run lsh skill-registry list again
```

## Why Not Compact Rules?

Compact rules were cheaper per delegation but could distort skills. The index-first design spends tokens only when a subagent actually needs a skill, and it preserves the complete runtime contract.

| Design | Benefit | Tradeoff |
| --- | --- | --- |
| Compact summaries | Small prompt injection | Can lose nuance and break custom skills |
| Index + paths | Preserves full skill intent | Subagents read selected full skills |

## Excluded Skills

The registry never indexes `_shared`, `skill-registry`, or any `sdd-*` skill or category.
The first two are internal plumbing; the `sdd-*` prefix stays reserved
because it belonged to the retired SDD workflow. This exclusion is intentional and
silent, so a user skill whose name collides with these prefixes is dropped
without a warning.

## Inspecting Without Writing

`skill-registry list` resolves the same deduplicated skill set as `refresh`, but
prints it instead of writing `.atl/skill-registry.md`, the cache, or
`.gitignore`.

```bash
lsh skill-registry list          # name<TAB>scope<TAB>path
lsh skill-registry list --json   # machine-readable, includes descriptions
```

## Refresh and compatibility

Every refresh rescans disk and compares the exact rendered bytes, including with `--force`. An unchanged index is not rewritten, including after edits to unindexed skill body text. The adjacent schema-1 SHA-256 cache is a non-authoritative hint: missing, stale, or legacy cache bytes are repaired independently, and a matching cache never validates a stale registry. Registry and cache are individually atomic, not an atomic pair; a later refresh repairs an interrupted or interleaved publication.

Refreshes converge for the same normalized project, home, filesystem snapshot, and OS. Different homes/overrides and mixed old/new binaries are outside that guarantee. The CLI keeps its project-root guard and its `--quiet`, `--no-gitignore`, `--force`, and `--cwd` options.

## Quick Check

```bash
lsh skill-registry refresh --force
```

Open `.atl/skill-registry.md` and verify each row has a useful description and a real `SKILL.md` path.

← [Back to README](../README.md)
