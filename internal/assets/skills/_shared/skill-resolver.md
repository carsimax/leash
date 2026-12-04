# Skill resolver: universal delegation protocol

Read this before you launch any subagent. It decides which skills the child loads and how you tell it.

## Why This Exists

A subagent starts without your conversation and without the skills you have matched. Passing exact skill paths lets the child read the real instructions instead of a summary that may have drifted.

## When to Apply

Apply it before each subagent launch that reads, writes, reviews, tests, documents or creates artifacts. Skip it for purely mechanical commands that need no skill.

## The Protocol

### Step 1: Get the registry

- Skills come from two sources. Claude Code's native skill list names the skills it lists; build each path from the session-start pattern `<root>/<name>/SKILL.md` (user `~/.claude/skills` or project `.claude/skills`), exactly as that pattern states it. The session-start table covers only the skills Claude Code does not list, with their exact `SKILL.md` paths. Neither holds rules itself.
- With no table, native skills still resolve through the pattern. For the full index run `lsh skill-registry list --cwd <project>`; it writes nothing. An Engram copy may be stale, so do not use one.
- If neither source offers a skill, launch the child without any.

### Step 2: Match

- Match on code and file context first (languages, paths, frameworks), then on task and action context (review, test, commit, document).
- Choose the smallest set that covers the work, at most 5 skills.

### Step 3: Inject paths

Give the child paths, not summaries, in this section of the handoff:

```
## Skills to load before work

Read these exact files before reading, writing, reviewing, testing, or creating artifacts:

- /absolute/path/.../SKILL.md
```

The child reads those files before it does anything else.

### Step 4: Check what came back

The child reports `skill_resolution` with one of these values:

| Value | Meaning |
|---|---|
| `paths-injected` | every injected path was read |
| `paths-invalid` | an injected path could not be read; the child stopped before repository work |
| `fallback-registry` | no paths were injected; the child fell back to the registry |
| `fallback-path` | no paths were injected; the child fell back to a skill path it located itself |
| `none` | no skills applied |

Any value other than `paths-injected` means the delegation did not carry the skills as intended. Re-read the registry before the next delegation, and fix the paths after `paths-invalid`.

## Compaction Safety

The resolver writes nothing to the project. After compaction, select again from the native list and the table.

## Integration Points

The orchestrator, `lsh-judgment` (both judges and the fix agent) and `pr-review` use this protocol. The `skill-registry` skill points here.
