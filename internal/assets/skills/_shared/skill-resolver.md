# Skill resolver

Read this before you launch a subagent. It decides which skills the child loads and how you tell it. A subagent starts without your conversation and without the skills you matched, so pass exact skill paths: the child then reads the real instructions, not a summary that may have drifted.

Apply it to each launch that reads, writes, reviews, tests, documents or creates artifacts. Skip it for a purely mechanical command that needs no skill.

## Steps

1. Get the registry. It has two sources, and neither holds the rules themselves.
   - Claude Code's native skill list names the skills it lists. Build each path from the session-start pattern `<root>/<name>/SKILL.md` (user root `~/.claude/skills`, project root `.claude/skills`), exactly as that pattern states it.
   - The session-start table covers only the skills Claude Code does not list, with their exact `SKILL.md` paths.

   With no table, native skills still resolve through the pattern. `lsh skill-registry list --cwd <project>` prints the full index and writes nothing. Leave an Engram copy of the registry unused, because it may be stale. If neither source offers a skill, launch the child without any.
2. Match the work to skills: first by code and file context (languages, paths, frameworks), then by task and action (review, test, commit, document). Choose the smallest set that covers the work, at most 5 skills.
3. Inject paths, not summaries. Put this section in the brief; the child reads those files before anything else.

   ```markdown
   ## Skills to load before work

   Read these exact files before you read, write, review, test or create artifacts:

   - /absolute/path/to/skills/<name>/SKILL.md
   ```
4. Check the `skill_resolution` value the child reports.

| Value | Meaning |
| --- | --- |
| `paths-injected` | every injected path was read |
| `paths-invalid` | an injected path could not be read; the child stopped before repository work |
| `fallback-registry` | no paths were injected; the child fell back to the registry |
| `fallback-path` | no paths were injected; the child fell back to a skill path it located itself |
| `none` | no skills applied |

Any value other than `paths-injected` means the delegation did not carry the skills as intended: read the registry again before the next delegation, and correct the paths after `paths-invalid`.

## After compaction

The resolver writes nothing to the project. Select again from the native list and the table.

## Who uses this

The orchestrator and `lsh-judgment` (for its judges and its fix agent) follow this protocol. A judge returns no `skill_resolution`, so step 4 applies to the fix agent only. The `skill-registry` skill builds the index and points here.
