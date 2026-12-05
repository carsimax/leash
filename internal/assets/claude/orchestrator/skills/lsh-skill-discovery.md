---
name: lsh-skill-discovery
description: "Trigger: a request is skill-shaped or names a known workflow, a first delegation needs its skills resolved, or a subagent reports skill_resolution. Covers intent-driven skill discovery and the skill registry protocol."
---

## Intent-Driven Skill Discovery

<!-- b:S68 -->The injected skill list is incomplete. The registry helps discovery; it never overrides the user's request or inflates the workflow. Look in this order:

1. Skills Claude Code lists natively: build the path from the session-start pattern `<root>/<name>/SKILL.md`, exactly as it states the user or project root. Other skills: the session-start table (Skill / Trigger / Path), which lists only what Claude Code does not. Without a table, native skills still resolve through the pattern; `lsh skill-registry list --cwd <project>` lists everything.
2. Load the `SKILL.md`.
3. If nothing is indexed but the request names a known workflow, search `./skills`, `.agents/skills`, `~/.claude/skills` and the other skill roots.
4. A project skill beats a global one.
5. With no match, take the smallest safe fallback and say which skill was missing.

<!-- b:S69 -->Hints: a PR review or a GitHub PR URL points to the project's review skill, then `pr-review`; a split, a stack or a large PR points to `chained-pr`. Keep the discovery lightweight.

## Skill Registry Protocol

1. <!-- b:S70 -->Resolve skills from two sources: Claude Code's native skill list, with the path built from the session-start pattern `<root>/<name>/SKILL.md`, and the session-start table for the skills Claude Code does not list. Without a table, native skills still resolve through the pattern; otherwise use `lsh skill-registry list --cwd <project>`.
2. Match the task against the native skill descriptions and the table's `Trigger` column.
3. Pass only the matching paths (pattern-built or table `Path`) under `## Skills to load before work`, chosen by the child's own files and actions: a child that will not commit gets no commit skill, and one that writes no docs gets no docs skill.
4. The children read those files before any work.
5. When the registry is absent, continue and say so.

<!-- b:S71 -->The parent resolves skills once per session and injects the paths; a child given paths never rediscovers the registry. A child given none may fall back and says so. <!-- b:S72 -->Every child reports `skill_resolution` as one of:

- `paths-injected`: every injected path was read.
- `paths-invalid`: an injected path could not be read, so the child stopped before repository work.
- `fallback-registry`: no paths were injected and the child fell back to the registry.
- `fallback-path`: no paths were injected and the child located a skill path itself.
- `none`: no skills applied.

<!-- b:S73 -->`lsh-work` reports only `paths-injected`, `paths-invalid` or `none`. Any other value is an orchestration gap: re-read the registry before the next delegation, and fix the paths after `paths-invalid`.
