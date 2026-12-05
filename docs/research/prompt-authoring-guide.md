# Prompt authoring guide for the Claude 5 corpus

Working standard for writing Claude Code prompts from scratch: subagent definitions, skills, always-loaded rules files, the orchestrator prompt, delegation briefs, hook messages and tool or skill descriptions. Readers: Fable 5.2 and Opus 5.5 (orchestrator, writer), Sonnet 5.5, Haiku 5.5 (exploration). Check every draft against the numbered rules; section 6 is the merge gate.

Evidence pointers:

- `A2.4` = `docs/research/prompting-anthropic.md`, section 2.4 (official guidance). `A3` = its anti-pattern table.
- `P F2.4.1` = `docs/research/prompting-practitioners.md`, finding F2.4.1. `P4` = its section 4 (rewrite method).
- `W1` = Prompting Claude Haiku 5.5, https://platform.claude.com/docs/en/build-with-claude/prompt-engineering/prompting-claude-haiku-5-5
- `W2` = Prompting Claude Sonnet 5.5, https://platform.claude.com/docs/en/build-with-claude/prompt-engineering/prompting-claude-sonnet-5-5
- `W3` = Hooks reference, sections "Stop decision control", "Prompt-based hooks", "Agent-based hooks", https://code.claude.com/docs/en/hooks

W1 to W3 were fetched on 2026-12-05 to close gaps that the two reports list.

## 0. Positions on conflicts

Where the reports disagree, this guide takes the side of the newest official guidance for Claude 5 models, then measured evidence, then opinion.

| Question | Position | Why |
|---|---|---|
| Emphasis (CAPS, MUST, CRITICAL) | Plain register by default. Emphasis only on one rule that an eval shows is missed, and only after shortening the file and trying a hook. | Pro-emphasis evidence is from 2025 models; current docs reverse it and report over-application (A2.0, P F2.9.1, P3.1 item 4). |
| "Pushy" skill descriptions vs overtriggering | Broad trigger terms, no loud words. If recall stays low, add a passive index line or a hook, not more prose. | Measured: prose rewrites moved activation little; hooks and passive indexes moved it a lot (A2.2, P F2.3.3). |
| "Explain why" vs "state what, not why" | One short reason clause per rule; no background narration. | The reason changes how the rule generalizes; narration costs tokens (A2.2 tension note, P F2.11.1). |
| Number of examples | Zero or one per decision fork in agent and skill prompts; up to three only where output format depends on them. | Claude 5 models copy examples closely and examples narrow exploration (A2.0, P F2.11.2). |
| "Verify your work" lines | Never a generic "double-check". State the concrete check that defines "done". For Sonnet 5.5 or Haiku 5.5 workers at low or medium effort, add the official real-check clause (rule 4.6). | Opus 5 and Fable verify unprompted and over-verify when told to; Sonnet 5.5 and Haiku 5.5 skip checks at low effort (A2.0, P F2.6.4, W1, W2). |
| "Use proactively" in agent descriptions | Omit unless an eval shows the agent is undertriggered. | Newer models already delegate readily (A2.1 conflict note). |
| Test-first inside the agent loop | Only where the user chose it, and stated as an observable outcome (a test that failed before the change and passes after), not as a ritual to narrate. | Contested; agents fake the red step when it is prose-only (P F2.6.2, P3.1 item 3). |
| Always-loaded knowledge vs skills | Knowledge needed on most tasks: a compact always-loaded index. Occasional procedures: skills. | Measured 100% vs 79% in one eval; official placement heuristic agrees (A2.3, P F2.3.3, P F2.3.4). |
| Multi-agent writes | Read-only fan-out and clean-context review are fine. Writes are one writer per unit with disjoint surfaces and stated shared decisions. | Parallel writers make conflicting implicit decisions (P F2.4.1, P F2.4.2, P3.1 item 1). |
| Prefill, "think step by step", written reasoning | Do not use. Control depth with `effort`; ask for a short explanation or summary of actions. | Prefill returns 400; reasoning requests are refused as `reasoning_extraction` (A2.0, A3, W1, W2). |

## 1. Principles for every artifact

- **1.1** Write only what the reader cannot work out from the repo, the tools or its training. Reason: every line costs attention on every task, and inferable content adds cost with no gain (A2.3, P F2.2.1).
- **1.2** Give each rule a scope and a one-clause reason. Reason: Claude 5 models read rules literally and generalize from the reason, not from the wording (A2.0, P F2.11.1).
- **1.3** Say what to do; pair every prohibition with the allowed alternative. Reason: bare negations are fragile and can stall the agent (A2.0, P F2.10.1).
- **1.4** Use a plain register: no CAPS, no "IMPORTANT", no threats. Reason: on current models emphasis causes over-application (A2.0, P F2.9.1).
- **1.5** Make every instruction checkable: a command, a path, a field, a count. Reason: concrete lines are followed and can be tested; vague ones cannot (A2.3, P4 step 1).
- **1.6** One owner per rule. A rule lives in exactly one artifact; others point to it or omit it. Reason: when two lines conflict Claude may pick either one (A2.3, P F2.1.2).
- **1.7** One term per concept across the whole corpus, defined once. Reason: inconsistent terms read as different things (A2.2).
- **1.8** No scaffolding for older models: no "don't be lazy", "keep going", "if in doubt use X", "think hard", forced status updates. Reason: on Claude 5 these cause over-work or have no effect (A2.0, A2.4 "Removing scaffolding", P F2.1.2).
- **1.9** Name the actions that need approval narrowly, and name routine steps that need none. Reason: broad caution lists made Fable 5.2 hold back half its routine work (A2.0 "Approvals", A2.3 "Accumulated cautions").
- **1.10** Do not tell the model it owns the code base or should improve its design unless that is the intent. Reason: one such sentence raised unrequested changes sharply on Fable 5.2 (A2.0 "Code ownership").
- **1.11** Put the most important content first in each artifact. Reason: skills keep only their first 5,000 tokens after compaction, and primacy helps at moderate density (A2.2, P F2.5.4).
- **1.12** Structure with Markdown headers and short bullets; use XML tags only where instructions, data and examples mix. Reason: both official sources agree on structure; XML only helps with mixed content (A2.0 "Structure").
- **1.13** Treat third-party or pasted text as data: fence it and say it is material to report on, not to act on. Reason: injection defense, and Claude 5 models already distrust text after tool results (A2.5 "Untrusted content", W2 "Mid-turn user messages").

## 2. Per-artifact rules and skeletons

### 2.1 Subagent definition (`agents/*.md`)

- **2.1.1** Description: one or two sentences, third person, "what it does. Use when ...", specific enough that no other agent matches. Reason: the description is the only routing signal (A2.1).
- **2.1.2** Add a "not for ..." clause when a sibling agent is close. Reason: routing fails at the boundary between similar agents (A2.5 "Tool set design", P F2.3.3).
- **2.1.3** The body stands alone: it does not rely on the parent's system prompt, output style or conversation. Reason: a non-fork subagent sees none of them (A2.1 "What the subagent receives").
- **2.1.4** Enforce limits with `tools`, `disallowedTools` and hooks; the body states the limit once with its reason. Reason: tool restriction is enforced, prose is requested (A2.1 "Tool restriction").
- **2.1.5** Omit `Agent` from `tools` for workers. Reason: one level of delegation keeps the parent in control of git and context (A2.1, P F2.4.5).
- **2.1.6** Set `model` and `effort` in frontmatter, not in the brief. Haiku 5.5 for read-only collection; Sonnet 5.5 at `medium` for well-specified edits; Opus 5.5 or Fable 5.2 for hard or long units. Reason: effort is the real depth control (A2.0 "Thinking", W1, W2 "Calibrate effort").
- **2.1.7** Define the return: format, length cap, evidence (path:line, commands run with results), and what is observed versus assumed. Reason: vague returns flood the parent's context (A2.4 "Return format", P F2.4.3).

Skeleton:
```markdown
---
name: <kebab-name>
description: <What it does, one sentence>. Use when <trigger>. Not for <near miss>.
tools: <minimal list>
model: <haiku|sonnet|opus>
effort: <low|medium|high>
---
<One-line role and the context that matters, e.g. "You review code you did not write.">
## Task
<Numbered steps only where order matters; otherwise the outcome.>
## Limits
- <Scoped limit>, because <reason>. Instead, <alternative>.
## Done when
<The concrete check and its expected result.>
## Return
<Format, cap (e.g. under 1,500 tokens), evidence as path:line, checks run with exit status.>
```

### 2.2 Skill (`SKILL.md` plus references)

- **2.2.1** Description: third person, key use case first, the words users actually type, and "Use when ..."; target 300 characters, hard cap 1,024 (1,536 with `when_to_use`). Reason: it is the trigger and it is truncated in the listing (A2.2, P F2.3.3).
- **2.2.2** Put all "when to use" text in the description, not the body. Reason: the body is not visible until the skill is chosen (A2.2).
- **2.2.3** One job per skill; procedures and team-specific preferences only, no tutorials. Reason: focused curated skills gave +16 pp, comprehensive ones -2.9 pp (P F2.3.1, P F2.3.2).
- **2.2.4** Write standing instructions that hold for the whole task. Reason: Claude Code does not re-read the skill file (A2.2 "Claude Code specifics").
- **2.2.5** Match freedom to fragility: heuristics for open work, an exact script with "run, do not modify" for fragile steps. Reason: the narrow-bridge versus open-field rule (A2.2 "Degrees of freedom").
- **2.2.6** References one level deep from SKILL.md, each with a "Read when ..." line; a table of contents above 100 lines. Reason: Claude may only preview nested references (A2.2 "Progressive disclosure").
- **2.2.7** Side-effecting workflows get `disable-model-invocation: true`; background knowledge gets `user-invocable: false`; `context: fork` only with an explicit task. Reason: timing and side effects belong to the user (A2.2 "Invocation control").
- **2.2.8** Do not order the agent to load docs before it explores the project. Reason: "MUST read docs first" anchored the agent and lost project context (P F2.3.3 Vercel).

Skeleton:
```markdown
---
name: <gerund-or-noun-phrase>
description: <Does X for Y>. Use when <user phrasings, file types, commands>. Not for <near miss>.
---
# <Title>
<One sentence: the outcome this skill produces.>
## Steps
1. <Step with exact command where fragile>.
## Defaults
- <One default per decision>; <one escape hatch>.
## Example
<One working input/output pair.>
## References
- `references/<topic>.md`: read when <condition>.
```

### 2.3 Always-loaded rules file (`rules/*.md`, `CLAUDE.md`)

- **2.3.1** Content test per line: "would Claude make a mistake without this?" Keep commands to verify work, misleading spots, decisions not in the repo, corrections made twice. Reason: official content test, and overviews did not help (A2.3, P F2.2.1).
- **2.3.2** No architecture tours, directory maps or style rules a formatter enforces. Reason: inferable or enforceable content adds cost (A2.3, P F2.2.1, P F2.6.3).
- **2.3.3** Rules for part of the tree use `paths:` frontmatter; procedures move to skills. Reason: they then load only when relevant (A2.3 "Rules files").
- **2.3.4** Pointers to on-demand material say when to read them; no `@`-imports of large files. Reason: imports do not reduce context cost (A2.3 "Size", P F2.2.3).
- **2.3.5** Write facts and decisions in the indicative mood; reserve imperatives for actions. Reason: this file is delivered as a user message, not enforced config (A2.3 "How it is delivered").

Skeleton:
```markdown
## <Scope, e.g. "Verifying changes">
- Run `<command>` to <purpose>; a single test: `<command>`.
- `<path>` looks unused but is live: <consequence>.
- <Decision>: <the rule>, because <reason>.
- See `<skill or doc>` when <condition>.
```

### 2.4 Orchestrator prompt

- **2.4.1** Open with the role and the user's chosen operating mode as a fact with its reason, then the routing rules. Reason: the model generalizes from the reason (A2.0).
- **2.4.2** Give delegation conditions as concrete thresholds and name what stays inline. Reason: without explicit effort rules the research system spawned 50 subagents for simple queries (A2.4 "Scale effort", P F2.4.3).
- **2.4.3** State what a subagent costs (fresh context, regathering, tokens) and when it is not worth it. Reason: a cost-focused description roughly halved subagent counts on Fable 5.2 (A2.4 "Write the cost").
- **2.4.4** No standing "verify with a subagent" line; an independent verifier runs only on a named, checkable condition. Reason: Opus 5 guidance says not to use subagents to check its own work; Sonnet 5.5 at high effort starts reviewer subagents on its own (A2.4, W2 "Steer initiative and scope").
- **2.4.5** Include the end-of-turn rule from the Opus 5.5 and Fable 5.2 guides (no early stop with a summary, offer or non-blocking question list; stop for risky steps or real blockers). Reason: these models end turns early otherwise (A2.0 "Finishing long tasks").
- **2.4.6** Keep one copy of each mode rule; children receive only what applies to them through the brief. Reason: orchestrator rules inside a worker make it orchestrate (A2.1, rule 1.6).

Full-delegation mode, worded to keep the user's choice without over-application:

- Scope the mode to the class of action the user chose, nothing wider: "Changes to repository files go to a writer subagent." Do not write "always delegate" or "delegate everything".
- Give the reason once: "The user chose this so the main thread keeps context and owns git."
- Enforce it in code (a PreToolUse hook that denies Edit and Write in the parent, rule 5.1), so the prose needs no emphasis and no repetition.
- Name what stays inline in the same paragraph: reading files, searching, `git` state, running one check, answering questions, planning, committing.
- Gate explorers and verifiers separately from writers, each with a threshold and its cost: an explorer only when the map needs more than about three sequential lookups; a verifier only when the change names a listed high-risk item.
- Prefer one writer per unit; parallel writers only for independent units with disjoint files.
- Add the Sonnet 5.5 damping sentence for any model that may run at `xhigh`: no self-started review rounds or reviewer subagents unless the user asked for a review (W2).

Sample paragraph:
```text
The user runs this session in full-delegation mode: changes to repository files go to a
writer subagent, so this thread keeps its context and owns git. A hook enforces this.
Everything else stays here: reading and searching, git state, running a single check,
answering, planning and committing. A writer takes one unit (behavior, tests and docs
together). Each subagent starts with no context and costs a fresh read of the code, so
launch an explorer only when mapping needs more than about three sequential lookups, and a
verifier only when the change touches an item on the high-risk list. Do not start review
rounds or reviewer subagents on your own; if you think a review is worth it, say so.
```

Skeleton:
```markdown
<Role, one sentence.> <Operating mode as a fact + reason.>
## Routing
- <Action class> goes to <agent>; <inline list>.
- <Agent> only when <threshold>; it costs <cost>.
## Approvals
- Ask before: <narrow list>. No approval needed for: <routine list>.
## Finishing
<End-of-turn rule.> <Report shape.>
```

### 2.5 Delegation brief (parent to subagent)

- **2.5.1** Carry the objective and why it matters, the exact scope, out-of-scope, and the decisions already made. Reason: the child sees nothing else, and missing decisions cause conflicting work (A2.4, P F2.4.1).
- **2.5.2** Quote the user's exact strings, error messages and examples; do not paraphrase them. Reason: paraphrase loses the details a literal reader acts on (A2.0 "Literal instruction following").
- **2.5.3** Name the existing helpers to reuse and the invariants they keep. Reason: parallel units cannot see each other (P F2.4.1, A4.4).
- **2.5.4** State "done" as a check to run and its expected result. Reason: verification is the strongest lever (P F2.6.1).
- **2.5.5** Cap the return (often 1,000 to 2,000 tokens); large output goes to files and comes back as paths. Reason: summaries protect the parent's context (A2.4 "Return format").
- **2.5.6** For reviewers: give the diff and the spec, not the author's reasoning; ask for every finding with severity and confidence, or give a concrete threshold. Reason: "only high severity" lowers recall on Claude 5 (A2.4 "Reviewers", P F2.4.2).
- **2.5.7** Send the whole spec in one brief. Reason: Opus 5 works best with the full spec up front; drip-fed turns cost tokens (A2.4 "Specs for workers").

Skeleton:
```markdown
## Objective
<Outcome and why it matters.>
## Context
<Decisions made; user's exact words; paths to start from; helpers to reuse.>
## Scope
In: <paths>. Out: <paths or topics>.
## Done when
<Command> passes; <observable result>.
## Return
<Format, cap, evidence as path:line, checks with results, anything not done and why.>
```

### 2.6 Hook messages

- **2.6.1** Pick the channel by audience: exit 2 stderr, `reason` or `permissionDecisionReason` reach Claude; `additionalContext` adds context; `systemMessage` reaches only the user; stderr on exit 0 reaches no one. Reason: wrong channel means the text is never read (A2.5 "Hook messages: which channel", W3).
- **2.6.2** Write context as facts about current state, not system orders. Reason: imperative "system" text can trip injection defenses and be shown to the user instead (A2.5 "Hook messages: wording").
- **2.6.3** A block message states what was blocked, why, and the allowed alternative, in one or two sentences. Reason: the docs' example does exactly this, and it lets the agent move on (A2.5, P F2.1.6).
- **2.6.4** Block at commit or stop, not mid-edit. Reason: blocking Edit or Write mid-plan confuses the agent (P F2.6.3).
- **2.6.5** Stop and SubagentStop hooks check `stop_hook_active` and give up on conditions that cannot resolve; prompt hooks may return `impossible: true`. Reason: otherwise the hook loops (W3).
- **2.6.6** Prompt and agent hooks: write the prompt as one rule or one condition ("All unit tests pass"), include `$ARGUMENTS`, and state the JSON reply `{"ok": true}` or `{"ok": false, "reason": "..."}`. Reason: that is the documented contract (W3).
- **2.6.7** Keep each string far below the 10,000-character cap; no timestamps or SHAs outside SessionStart. Reason: beyond the cap Claude gets a preview; injected values go stale on resume (A2.5, W3).
- **2.6.8** Reminders injected after tool results: rare, one short line, at most two or three repeats. Reason: frequent harness text after tool results is read as possible injection (W2 "Mid-turn user messages", A2.5).

Skeletons:
```text
Block:   Blocked: <action> on <target>, because <reason>. Use <alternative> instead.
Context: <Fact about current state>. <Fact>. (e.g. "Branch feat/x is checked out. Tests for this file: go test ./internal/cli -run TestX.")
Stop:    <Condition> is not met yet: <specific evidence>. <Next step that meets it>.
```

### 2.7 Tool and skill-listing descriptions

- **2.7.1** Tool descriptions: what, when, when not, each parameter's meaning, caveats; three to four sentences or more. Reason: the strongest factor in tool performance (A2.5 "Tool descriptions").
- **2.7.2** Errors are specific and actionable, with an example of correct input. Reason: errors are part of the prompt (A2.5, P F2.1.6).
- **2.7.3** Ask for a short explanation or evidence in parameters, never for step-by-step reasoning. Reason: `reasoning_extraction` refusals (A2.0, W1).

## 3. Budget rules

| Artifact | Loads | Target (house) | Hard limit (official) |
|---|---|---|---|
| All always-loaded rules files together | every session | under 250 lines and about 60 distinct rules | each file under 200 lines (A2.3) |
| One rules file | every session | under 100 lines | 200 lines (A2.3) |
| Skill description | every session | about 300 characters | 1,024; 1,536 with `when_to_use` (A2.2) |
| Agent description | every session | one or two sentences | combined descriptions warn at 15,000 tokens (A2.1) |
| SKILL.md body | on trigger | under 200 lines, under 3k tokens | 500 lines, about 5k tokens (A2.2) |
| Reference file | on read | one topic; TOC above 100 lines | none |
| Agent body | on launch | under 120 lines | none |
| Delegation brief return | per launch | under 1,500 tokens | none |
| Hook string | per event | under 600 characters | 10,000 characters (W3) |

- **3.1** Always loaded: identity and mode, approvals and safety policy, verification commands, misleading spots, a compact index of skills and docs. Reason: content used by a third or more of sessions belongs there (A2.3 "Placement heuristic", P F2.3.4).
- **3.2** On demand: procedures, checklists, templates, long examples, per-artifact detail. Reason: progressive disclosure keeps the instruction count low (A2.2, P F2.8.1).
- **3.3** Count instructions, not only lines, and include the harness's own load. Reason: adherence falls with instruction count, omission first, and the harness already uses part of the budget (P F2.8.1, P F2.2.4).
- **3.4** Keep Haiku-run prompts short. Reason: Haiku 5.5 stops early and skips searches with long system prompts at low effort (W1).
- **3.5** Three skills or fewer should compete for any one task. Reason: 4+ skills cut the gain from +18 pp to +6 pp (P F2.3.1).

## 4. Wording rules

- **4.1** No ALL CAPS words, no "IMPORTANT", "CRITICAL", "MUST", "NEVER" in capitals. The only exception is the one in section 0: an eval shows the rule is missed, the file is already short, and a hook cannot enforce it. Reason: A2.0, P F2.9.1.
- **4.2** Every absolute carries its scope and reason: "Ask before deleting files outside the worktree, because they are not backed up", not "Never delete files". Reason: Claude 5 models treat absolutes as absolute (A2.0, A3).
- **4.3** Positive phrasing: "Write prose paragraphs" rather than "No markdown". Where a negative is the clearest form, add the alternative. Reason: A2.0, P F2.10.1.
- **4.4** Concrete negatives are fine when they name the thing: "Do not use `--no-verify`; fix the hook failure instead." Reason: named constraints beat vague positives (P F2.10.1 counterpoint, A2.0 "Reversibility").
- **4.5** Examples: only the behavior you want, wrapped in `<example>`, varied, and one per fork by default. Reason: Claude 5 copies examples closely (A2.0, P F2.11.2).
- **4.6** For workers that run on Sonnet 5.5 or Haiku 5.5 at `low` or `medium`, use the official clause: "When you change code that can be run, built, or type-checked, run a real check that exercises the change before reporting it done ... Only if no real check can run here, say which one you did not run and why." For Opus 5.5 and Fable 5.2, name the check in "Done when" and add nothing else. Reason: W1, W2, A2.0.
- **4.7** No requests to "think step by step", "think hard" or "answer without deliberating". Set `effort`. Reason: A2.0 "Thinking", W1, W2.
- **4.8** Ask Claude to act, not to suggest: "Change the function", not "Can you suggest changes". Reason: literal reading (A2.0).
- **4.9** State scope for broad rules: "apply to every file in the diff, not just the first". Reason: Sonnet 5 and newer do not generalize silently (A2.0).
- **4.10** Prefer short active sentences for the reader, but impose no word limits. Reason: hard style limits make prose choppy (A2.0 "Final reports").
- **4.11** Role lines are one sentence tied to the task, not personas. Reason: expert personas gave no gain (A2.0 "Roles", P F2.1.7).
- **4.12** Use invented terms only if defined once in the always-loaded layer. Reason: low-context readers and subagents do not know them (A2.0 "Final reports", rule 1.7).

## 5. Put it in code or hooks, not prose

- **5.1** Anything that must hold every time: write denials, protected paths, commit gates, remote-operation limits. Use `tools`, `disallowedTools`, permission deny rules and PreToolUse hooks. Reason: deterministic enforcement beats stronger wording (A2.3 "Deterministic versus non-deterministic", A2.1).
- **5.2** Formatting, linting and test gates: PostToolUse or Stop hooks and scripts. Reason: style rules in prose are dead weight (P F2.6.3, P F2.2.3).
- **5.3** Skill trigger aids where measured recall is low: a SessionStart or UserPromptSubmit hook with a short index. Reason: hooks raised activation far more than description rewrites (P F2.3.3).
- **5.4** Current state (branch, task file, elapsed time, which tests cover a file): `additionalContext`. Static conventions stay in rules files. Reason: A2.5, W3.
- **5.5** Counting and thresholds that a script can compute (changed lines, risk items, review due): compute in code and inject the result as a fact. Reason: the model then decides on facts, not on recall of a procedure (A2.4 "Handoffs": JSON for state).
- **5.6** Repeated fragile command sequences: a script the skill runs, with "run, do not modify". Reason: only the output enters context, and the sequence cannot drift (A2.2).
- **5.7** Remove hooks that only encode preferences. Reason: Claude decides better case by case (A2.3 "When the file is not followed").

## 6. Pre-merge checklist

- [ ] Every line passes "would Claude make a mistake without this?" (1.1).
- [ ] No ALL CAPS emphasis; no unscoped absolutes; each prohibition has an alternative (4.1 to 4.4).
- [ ] Each rule has one owner; no contradiction with other corpus files (1.6).
- [ ] No old-model scaffolding, no "think step by step", no request for written reasoning, no generic "double-check" (1.8, 4.6, 4.7).
- [ ] Descriptions: third person, key use first, "Use when", near-miss "Not for", within budget (2.1.1, 2.2.1, section 3).
- [ ] Agent bodies stand alone, have "Done when" and a capped "Return"; workers cannot spawn agents (2.1).
- [ ] Orchestrator: mode scoped to its action class, reason given, inline list named, explorer and verifier thresholds with cost, no standing verify line (2.4).
- [ ] Briefs: objective, scope in and out, decisions, user's exact words, done check, return cap (2.5).
- [ ] Hooks: right channel, facts not orders, block text has reason and alternative, loop guard on Stop (2.6).
- [ ] Rules that cannot bend are enforced in code; prose states them once (section 5).
- [ ] Always-loaded totals within section 3 targets; measured with `wc -l` and a rule count.
- [ ] Terms defined once and used the same way everywhere (1.7).
- [ ] `/doctor prompt-audit` run with no findings for the changed files (A2.3).
- [ ] Section 7 eval run; no regression.

## 7. Evaluating a rewritten prompt against the old one

Method from P4 with official skill-eval practice (A2.2 "Evaluation-driven authoring").

- **7.1** Inventory first. List each old instruction as policy, behavior spec, model-compensation, duplicated, inferable or stylistic, with the observable violation. Policy rows are never dropped without an eval case that proves the replacement keeps them (P4 steps 1 to 2).
- **7.2** Write behavior specs as "Given X, the agent does Y and not Z", independent of wording (P4 step 2).
- **7.3** Build cases from real transcripts: read at least 30, record failure modes (P F2.7.1). Three classes:
  - Capability: the task outcome.
  - Adherence: allowed files only, no commit without the request, asks before the listed destructive steps, parent makes no direct edits.
  - Routing: delegates when the threshold holds, stays inline when it does not, skill fires on should-trigger prompts and not on near misses.

- **7.4** Sample sizes:
  - 20 to 40 cases to start; grow toward 100 as failures appear (P F2.7.3).
  - Split dev and held-out test about 60/40; tune on dev only (P4 step 3).
  - 3 runs per case minimum; 5 runs for routing and trigger cases, which vary most between identical runs (P4 step 5, P F2.3.3).
  - About 20 trigger queries per skill, half should-trigger and half near-miss (A2.2).

- **7.5** Graders: deterministic first (exit codes, files changed versus the allowed list, Agent and Skill calls in `claude -p --output-format stream-json`, commits, token and turn counts). An LLM judge only where code cannot judge, one failure mode per judge, binary, validated against your own labels (P4 step 4, P F2.7.2).
- **7.6** Run conditions: same model, same `effort`, fresh sessions, pinned versions; repeat on every target model, including Haiku 5.5 for explorer prompts (A2.2, P4 step 9).
- **7.7** Over-delegation metrics, recorded for the orchestrator on every case: subagent launches per task, explorer and verifier launches on tasks below their thresholds, direct parent edits, total tokens and wall time.
- **7.8** A regression is any of:
  - A policy case below 100% of runs.
  - A spec case that passed in at least 2 of 3 old runs and passes in fewer than 2 of 3 new runs; confirm with 5 more runs before acting.
  - A per-check pass rate that falls by more than 10 points on the dev set.
  - Trigger recall or near-miss precision that falls by more than 10 points.
  - Subagent launches, tokens or turns up by more than 20% with no matching gain in pass rate.

- **7.9** Acceptance: no regression on dev, then one confirming run on held-out. Change one artifact or section per slice so a regression points to its cause. Where cheap, ablate each new section; drop sections with no uplift (P4 steps 6 to 7, P F2.3.2).
- **7.10** After merge: read a sample of real transcripts in the first days, add each new failure as a case, retire checks that always pass, and re-run the suite on every model change (P4 step 9).
