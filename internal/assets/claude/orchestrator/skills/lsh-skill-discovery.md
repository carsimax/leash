---
name: lsh-skill-discovery
description: "Resolves which skills apply to a request and passes their paths to subagents. Use when a request is skill-shaped or names a known workflow, before the first delegation of a session, or when a subagent reported skill_resolution; covers the skill registry protocol."
---

You resolve the skills that apply to a request once per session and hand their exact paths to each subagent that needs them.

#### Finding a skill

The skills listed in this session are not all that exist; the registry helps you find the rest and never overrides the user's request. Look in this order:

1. For a skill Claude Code lists natively, build its path from the session-start pattern `<root>/<name>/SKILL.md`, with the user or project root it states.
2. For any other skill, take its path from the session-start table (columns Skill, Trigger, Path), which lists only what Claude Code does not; `lsh skill-registry list --cwd <project>` lists everything.
3. Load the `SKILL.md`.
4. When nothing is indexed but the request names a known workflow, search `./skills`, `.agents/skills`, `~/.claude/skills` and other skill roots.
5. A project skill beats a global one.
6. With no match, take the smallest safe fallback and say which skill was missing.<!-- b:S68 -->

A PR review or a pull request URL points to the project's review skill, then `pr-review`; a split, a stack or a large PR points to `chained-pr`.<!-- b:S69 -->

#### Passing skills to subagents

Match the task against the skill descriptions and the table's Trigger column, and pass only the matching paths under `## Skills to load before work`, chosen by what that subagent will actually do (one that will not commit gets no commit skill); it reads them before any other work. When there is no registry, continue and say so.<!-- b:S70 -->

Resolve once per session and inject the paths: a subagent given paths never rediscovers the registry, and one given none may fall back and says so.<!-- b:S71 -->

#### Reading skill_resolution

Every subagent reports `skill_resolution` as one of `paths-injected` (it read every injected path), `paths-invalid` (an injected path was unreadable, so it stopped before repository work), `fallback-registry` (none injected; it used the registry), `fallback-path` (none injected; it found a path itself) or `none` (no skill applied).<!-- b:S72 -->

`lsh-work` reports only `paths-injected`, `paths-invalid` or `none`. Any other value from it is an orchestration gap: re-read the registry before the next delegation, and after `paths-invalid` fix the paths before relaunching.<!-- b:S73 -->
