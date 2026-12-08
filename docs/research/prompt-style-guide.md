# Leash prompt style guide

The authoring standard for every leash prompt asset. Rewrite tasks T4..Tn of `lsh/tasks/prompt-rewrite.md` follow it (spec S4). It is derived from `docs/research/claude-prompting.md`; every rule cites the finding it comes from.

Citation key: `Official X#` is a finding in Part 1 of the research (A1..I2). `Community N` is a numbered finding in Part 2 (1..36). `Tension N` is an entry under "Tensions and how they resolve" in Part 3. Behaviors and exact literals come from `docs/research/prompt-inventory.md` (called "the inventory" below).

## 1. Purpose and scope

Use this guide when you write or rewrite any installed prompt text:

- Files under `internal/assets/**` (agents, skills, `_shared` contracts, rules, output style, persona).
- Prompt text built in Go: always-on rules, generated skills, hook notices, codegraph guidance, review assets.
- Root copies of skills that must stay byte-identical.

Out of scope: policy text in `internal/guard/*.go` permission-denial reasons, themes, the statusline script, and documentation for humans.

You work without being able to ask questions. The guide gives you checks you can run on your own text. When a rule and a repo constraint (section 8) conflict, the repo constraint wins and you record it.

## 2. Principles

1. **Write only what the model cannot find itself.** If it could read the code, and would, leave the line out. Source: Official C1, C2.
2. **Plain wording, with the reason.** Current models over-apply emphasis and read "never" as absolute. State the rule once, in ordinary words, with its scope and its reason. Source: Official A2, A3, A4; Community 5, 7.
3. **A prompt is a request; a hook or check is a guarantee.** Put rules that must hold every time into a hook, a deny rule or an `lsh` check, and let the prompt point to it. Source: Official C5; Community 25.
4. **Small always-on core, procedures on demand.** Instruction count and context length both lower compliance. Source: Official C3, C4, G2; Community 1, 2, 14, 18.
5. **Delete what patched an older model.** A rewrite is the moment to drop standing orders to delegate, verify, keep going or think harder. Source: Official E1, E2, F5, I2; Community 4, 31.
6. **Test against observed failures.** Add a rule for a failure you have seen, not one you imagine. Source: Official I2, G5; Community 23, 24.
7. **Behavior is preserved, wording is new.** Every inventoried behavior stays unless the user approves a change. Source: S2 of the feature document; inventory "Clean-room rules".

## 3. Wording rules

Each rule has a check you can run on a finished sentence.

### W1. Plain emphasis

Write rules in ordinary sentence case. Do not use ALL CAPS, `IMPORTANT`, `CRITICAL`, `MUST`, `ABSOLUTELY`, `EXTREMELY`, bold-as-shout, or stacked repetition to raise priority.

- Check: search your text for capitalized runs of two or more words and for `MUST`, `NEVER`, `ALWAYS`, `CRITICAL`, `IMPORTANT`, `MANDATORY`. Each hit is removed or justified as an exact literal from the inventory.
- Why: aggressive wording makes current models over-trigger; piling on emphasis mostly makes them over-apply the rule (Official A3). Evidence that capitals help is weak (Community 5).
- If a rule truly cannot bend, do not raise its volume: move it to a hook, deny rule or `lsh` check and keep a one-line pointer (Official A3, C5; Community 25).
- Tension 1 (capitals): production prompts still use capitals for observed failures (Community 6). Leash resolution: no capitals in prompt text. A failure that plain wording cannot fix goes to a hook. Reason: leash targets current Claude models, where Anthropic measured over-triggering (Official A3), and ships hooks, so the guarantee path exists.
- Example:
  - Before: `CRITICAL: You MUST run the linter before EVERY commit. NEVER skip it.`
  - After: `Run the linter before each commit; lint failures are the most common reason a review is bounced. The pre-commit hook enforces it.`

### W2. Scoped rules with reason

Every absolute ("never", "always", "only") carries two things: where it applies and why. Prefer "ask before X" to "never X" when an exception path exists.

- Check: for each "never" or "always", point to the clause that names its scope and the clause that gives its reason. If either is missing, add it or soften the rule.
- Why: current models read "never" literally and generalize from a stated reason (Official A2, A4, A5; Community 7). A rule with no scope gets applied outside its scope.
- Do not turn a rule into "unless..." chains; list the allowed cases positively (Official A9).
- Example:
  - Before: `Never edit files.`
  - After: `You are read-only: you report findings and the parent edits, because the parent has the context to judge which findings matter. Ask the parent when a fix looks necessary.`

### W3. Positive phrasing

State what to do. Use a prohibition only for a rare mistake that has no competing incentive.

- Check: for each "do not", try the positive form ("return a map", "cite the URL you saw"). Keep the negative only if the positive form is longer than the mistake is likely.
- Why: Official A6; Community 8. The prospective-memory study found "don't do X" held up comparatively well, so a short prohibition for a rare mistake is fine (Community 3).
- When the model has its own reason to do the unwanted thing (for example adding extra sections to a report), list what the output contains, in order, instead of forbidding the extras (Official A6, B3).
- Example:
  - Before: `Do not write long reports. Do not use bullets for explanations.`
  - After: `Report in at most 2k tokens: the outcome first, then evidence as path:line, then open uncertainty. Explain connected ideas in short prose; use bullets for separate items.`

### W4. One term per concept

Pick one word for each concept and use it in every file. Use the inventory's terms where code or tests match them.

- Check: list your key nouns (writer, worker, handoff, brief, surface, feature document, task document). Each concept has exactly one of them in your file.
- Why: Official B7; Community 12 (cross-file contradictions cost more than length).
- Example:
  - Before: `Pass the brief to the worker... the handoff tells the writer... send the card to the agent.`
  - After: `Pass the handoff to the writer... the handoff lists the edit surfaces... send the handoff once.`

### W5. No reasoning-extraction requests

Do not ask the model to write its thinking, "think step by step", "reason out loud", or to emit its reasoning in a fixed format. Ask for a short explanation of the answer or a summary of actions taken.

- Check: search for `think`, `reasoning`, `chain of thought`, `explain your thought process`. Each hit is rewritten or removed.
- Why: such requests can be refused (the `reasoning_extraction` category) and "think less" lines do not work (Official E9). Effort is the real control (Official E1).
- Example:
  - Before: `Write out your reasoning step by step before answering.`
  - After: `Give the answer, then one short paragraph on why, citing the evidence you used.`

### W6. No stale model-patch lines

Remove lines that exist only because an earlier model needed them.

- Check: for each line, ask "what failure did this fix, and have we seen it on a current model?" If nobody can name the failure, delete it. Typical hits: "keep going until done", "do not be lazy", "be thorough", "think hard", "double-check your answer", "if in doubt, use the tool", hard numeric limits on prose.
- Why: Official E1, E2, A3 (the "if in doubt" line over-triggers), A10 (hard writing limits make prose choppy); Community 4, 29, 30, 31.
- Exception that is not a patch: an observable pass/fail check ("run the focused test and report the command and output") is wanted (Official E1, E3).

### W7. Heuristics, then rules, matched to fragility

Give judgment calls as a heuristic with the reason. Give exact steps only where an operation is fragile or order matters.

- Check: each numbered procedure is either fragile (a specific sequence must hold) or marked as the default with room to adapt.
- Why: Official A7, A8, A9; Community 11.
- Numeric limits stay when code or a budget test enforces them (section 8). Elsewhere prefer a principle ("as many calls as the question needs") because numbers get followed too literally (Community 7, 29).

### W8. Roles and examples

- One role sentence at most. Do not give ownership framing ("you own this codebase"); it drives unrequested consolidation. Source: Official A11.
- One canonical example per major rule. Examples must show only wanted behavior and must not be copied back as sentences. Source: Official D2, D3; Community 13.
- Check: an example is neither the only illustration of the format nor a source of a phrase that you would be unhappy to see repeated verbatim.

### W9. Contradiction check

Before you finish, compare your file against its neighbors (the rules file, the orchestrator, the skill that points to it) for rules that disagree.

- Check: list your file's rules that touch routing, verification, stopping, language or memory; read the same topics in the other assets of the family and the inventory; resolve each conflict in one place only.
- Why: Official B6; Community 12, 28. Duplicated rules drift; state each rule once and point to it.

## 4. Structure rules per asset type

Order inside any file: the most important one or two rules first, supporting detail next, the output or return shape last. Source: Community 9; Official B4, G3 (compaction keeps the top of a skill).

Format: Markdown headers and short lists. XML tags are optional and only for separating data from instructions. Do not mix both styles in one file. Source: Official B1, B2; Community 10.

### 4.1 Always-on rules files and generated rules

Files that load every session (`rules/lsh-*.md`, persona residual, the output style).

- Budget: count instructions, not words. Keep each file under 200 lines and the combined always-on text well under the existing size budgets (section 8). Source: Official C3; Community 1, 2.
- Content test: a line stays only if it is a fact or rule that applies to almost every task and the model cannot find in the repo. Source: Official C1, C4.
- Move out: multi-step procedures, rules for one workflow, reference tables, long schemas. Put them in a skill or `_shared` file and keep a one-line pointer with the trigger. Source: Official C4; Community 14, 18.
- One topic per file. Source: Official C7.
- No code-style guidance ("use tabs"); the model learns it from the code. Source: Community 27.
- Pointers, not copies: refer to `path` or an `lsh` command instead of pasting their content. Source: Community 18.
- Maintainer notes go in block-level HTML comments, which cost no tokens. Source: Official C6.
- Example:
  - Before: a 40-line paragraph describing the full review procedure inside the rules file.
  - After: `Review runs through the review skill. On demand: when a review stop code appears, invoke skill lsh-review-stop-codes.` (Keep the exact pointer sentence shape the inventory lists for generated skills.)

### 4.2 Output style

- Use only for voice, length, format and role. Project facts go in rules. Source: Official H1.
- Keep `keep-coding-instructions: true` (inventory 2.0d); a custom style otherwise removes Claude Code's own engineering guidance. Source: Official H1.
- An output style carries the highest instruction weight and does not reach non-fork subagents, so keep it short and free of contradictions. Source: Official H1, H2.
- Describe the voice you want in a positive example, not a list of banned forms. Source: Official A6.

### 4.3 Subagent definitions

Applies to `claude/agents/*.md`.

- **Short, distinct description.** One or two sentences that single out this agent; no "use proactively" unless you want delegation. Descriptions are loaded for every agent and routing uses them. Source: Official F2; Community 15.
- **Focused role.** One job per agent. Source: Official F3.
- **Four-part brief.** The body (and the parent's handoff) states: the objective, the output format, the tools and sources to use, and the task boundaries. If one is missing, the agent duplicates work or drifts. Source: Official F4.
- **Tool limits live in config.** A read-only agent gets a `tools:` line without write tools; the body says "you are read-only" only as an explanation, not as the control. Source: Official F3, C5. Never grant `Agent` or `Task` (inventory 2.0a).
- **State what the child does not share.** The agent cannot see the parent's conversation. The body says what it will receive (task message, feature document locator, skill paths) and tells it to report anything it needs but lacks. Source: Official F1, F6; Community 21, 36.
- **Report shape last.** Put the return contract at the end and restate the one or two terminal format rules there, because terminal constraints are the first dropped. Check them in code where a parser exists. Source: Community 3, 9, 24; Official B5.
- **Length by model.** Haiku-class agents get much shorter prompts than the orchestrator and a "work until everything asked is done" line only if low-effort early stops are observed. Source: Community 1; Official F7.
- **Rules that must reach the child go in the handoff**, not in the hope that it inherits the parent's files. Source: Official F6.
- Do not put content that the render step appends (`codegraph-guidance`, `agent-language-contract`, `remote-authorization`) or placeholders other than the contract ones into the body (inventory 2.0a).
- Example (description):
  - Before: `A powerful agent that explores, searches, analyzes, reviews and also helps with many other tasks across the codebase and web.`
  - After: `Read-only explorer: maps files, symbols and relationships for a scope the parent names, and returns a compact path:line map.`

### 4.4 Skills

- **Description is the trigger.** Third person, what it does and when, with the key use case first and the words users or agents will say. In leash the line also starts the `Trigger:` clause (section 8). Source: Official G1; Community 19, 20.
- **Distinct triggers.** Check each new description against the existing ones; similar descriptions cause wrong picks or none. The routing eval enforces it (section 8). Source: Community 15, 20.
- **Standing instructions.** Skill text stays in the conversation and is not re-read, so write "run the focused tests after every edit", not "run the tests". Source: Official G3.
- **Front-load.** After compaction only the top of a skill is kept: put the activation condition and the two or three rules that matter at the top. Source: Official G3.
- **Progressive disclosure.** Body short (target 180-450 tokens, hard maximum 1000 per the repo's skill-creator guidance; Anthropic's ceiling is 500 lines). References one level deep from `SKILL.md`; a reference file over 100 lines opens with a contents list. Say whether a script is run or only read. Source: Official G2.
- **Workflows.** Use a checklist for multi-step flows, a validate-fix loop where output can be checked, and a default with an escape hatch instead of a menu. Source: Official G4; Community 11.
- **Degrees of freedom.** Fragile operations get exact commands; judgment work gets a goal and heuristics. Source: Official A9.
- **Side effects.** A workflow that writes, publishes or deletes is invoked by the user or parent, not matched by a trigger (`disable-model-invocation: true` where the repo allows it). Source: Official G3.
- **No tutorials.** State what to do; keep a reason only where it changes behavior (Tension 4). Source: Official G3, C2; Community 19.
- **Qualify tool names** as `server:tool`. Source: Official G6.
- Example (instruction):
  - Before: `Tests should be run at some point.`
  - After: `Run the focused test after every edit and report the command and its output.`

### 4.5 Shared reference files (`skills/_shared/*.md`)

- Each file is a contract read by path, on demand. One topic per file. Source: Official C7, G2.
- Say at the top when to read it and what it decides.
- Machine-read grammar (tables, headings, schemas, markers) is a contract, not prose: keep it byte-for-byte (section 8).
- Cross-references use one level (file to file, not chains). Source: Official G2.
- State each shared rule in exactly one file and point to it from the others. Source: Official B6; Community 12.

## 5. Placement rules

Pick the cheapest home that still gives the guarantee. Source: Official C4, C5; Community 18, 25.

| Content | Home | Test |
|---|---|---|
| A fact or rule that applies to nearly every task and cannot be found in the repo | Always-on rule | Would a wrong answer on an unrelated task still be affected? If not, it is not always-on |
| A rule that applies to one part of the repo | Path-scoped rule or a skill | Does it name a path? |
| A multi-step procedure or reference material | Skill (body) or `_shared` file | Does it have steps or a schema? |
| Voice, length, format, role | Output style | Does it change how every reply reads? |
| Isolated or parallel work with its own context | Subagent | Does the parent not need the working context, only the result? |
| A guarantee that must hold on every run | Hook, deny rule, or Go check | Would a single miss be a defect? |
| Format a program parses | Go check or test plus a template slot | Can code assert it? |
| A preference | Prompt text; no hook | Is a miss acceptable? |

Rules:

- If a prompt line has been strengthened more than once and the model still misses it, it belongs in a hook or check (Official A3, C5).
- Delete hooks that only enforce preferences (Official C5).
- Prompts point to existing hooks and `lsh` checks and do not re-describe what they enforce (Community 25).
- Do not load rules for other workflows into every session; near-relevant guidance is the most harmful distractor (Community 14; Official C3).
- Report-format rules for workers: place in the template and verify in code where possible (Community 3, 24).

Example:

- Before: `Never print or read .env files` repeated in five agents.
- After: one deny rule for `.env` reads in the guard, and one sentence in the tool-safety section naming the reason ("secrets must not enter the transcript").

## 6. Continuation, verification and delegation language

The inventory records behaviors that must hold (the coordinator never implements, every repository mutation goes to a writer, a verifier for named high-risk items, close only when nothing runnable remains). Anthropic warns against the standing lines that older prompts used to get them. Keep the behavior; change the expression.

### 6.1 Resolution table

| Behavior to keep | Unwanted expression (remove) | Wanted expression |
|---|---|---|
| Every repository mutation goes to `lsh-work` (user's full-delegation workflow) | "Always delegate; delegating gives better results" | A routing rule with its reason: "Writes go to one `lsh-work` writer per unit because the parent keeps the context and owns git." Source: Official F5 (do not sell delegation as quality), F3; Community 21 |
| The parent does not delegate reads it can finish in a few calls | (absent) | Add: "Do not launch a subagent for lookups you can finish in a handful of calls." Source: Official F5; Community 22 |
| A fresh verifier for named high-risk work | "Always verify with a subagent; double-check everything" | "Run an independent verifier when the unit touches a named high-risk item; the verifier gets the task and the spec locator, not your conclusion." Source: Official E2, F5; Community 21 |
| Work does not stop with the next step announced | "Never stop until done. Keep going." | Name the unwanted stops and the wanted ones (6.2). Source: Official E1, E8 |
| Evidence before claiming completion | "Double-check your work before finishing" | A concrete check: "run the focused test; report the command and output." Source: Official E2, E3 |
| Caution for risky or destructive actions | A growing list of approval cases | Ask before destructive, hard-to-reverse or externally visible actions; name the steps that need no approval. Source: Official E6, E7 |
| Delegation of a unit includes all it needs | Rules left in the parent's files only | Restate needed rules in the handoff. Source: Official F6 |

### 6.2 Wanted and unwanted stops

Write the stop language once, in the orchestrator rule, in this shape:

- Unwanted ways to end a turn when work can still move:
  1. a summary that announces the next step but does not take it;
  2. an offer to continue unless the user objects;
  3. a list of decisions for the user when none of them blocks the work;
  4. a status report because a milestone finished.
- Wanted stops, where nothing can move without them:
  - a real human decision that no available interface can take;
  - a denied or missing consent;
  - an explicit user stop;
  - an exhausted limit or a missing tool;
  - a risky or destructive action that needs confirmation.
- The wanted stops do not cancel the confirmation rule for risky actions.

Source: Official E8 (both lists), E1, E7 ("name the steps that need no approval"; narrow stop conditions). These match the legal pending states in the inventory (2.10, step 7), so no behavior changes.

- Example:
  - Before: `Do not end your turn until every task is finished. Never ask the user anything unless absolutely necessary.`
  - After: `Finish the whole task before you reply. Stop only where nothing can move without the user: a decision no tool can take, missing consent, or an action that is destructive or visible outside the repo. Do not end a turn with a plan you could have started, an offer to continue, or a list of questions that do not block you.`

### 6.3 Other rules for this area

- Do not write "use a subagent to verify" or "double-check" as a standing line (Official E2, F5).
- Do not add "if in doubt, delegate" or "if in doubt, use the tool" (Official A3, F5).
- A verifier or reviewer is told to skip style and to ask for evidence, because a reviewer asked to find problems always finds something (Official E3). Ask for coverage and filter separately; do not tell it to report only severe issues (Official A5).
- Deterministic limits (evidence budget, slice size, backstop) keep their numbers only where code supplies them; phrase the rest as principles (W7).
- Tension 2 (specialist subagents versus single writer): leash keeps six named agents because the render and budget contracts, tool grants and models differ per role (Official F3). Resolution: named agents are thin (role, boundaries, return shape); task-specific content lives in the handoff, and writes stay single-threaded per surface with the parent owning git (Official F4; Community 21, 22). Reason: both sources agree on read-only parallelism, clean-context reviewers, and single-threaded writes.
- Tension 6 (verification): skill-trigger forcing and over-verification are separate behaviors (Tension 6). Do not add forced-check lines to workers; if a skill-loading check is required, it lives in a hook or a trigger-bearing description (Community 20).

## 7. Clean-room procedure

For every rewrite task:

1. Read this guide, the inventory family section you are rewriting, and Parts 3 and 4 for the tests and dependencies. Do not read the asset text you are replacing, `.references/gentle-ai/`, or older copies in git history. Source: inventory "Clean-room rules"; feature document L5.
2. Keep every exact literal the inventory marks (PIN, anchor, marker, schema, enum, command, field name, heading name) byte-for-byte. Code and tests match them.
3. Re-express everything else. Each behavior bullet becomes new wording; do not reconstruct the old sentences.
4. Apply sections 3 to 6 to your draft.
5. Run the per-file checklist (section 9).
6. Update or regenerate the pinning tests and goldens named for your family in the same work unit (inventory Part 3), with `go test ./internal/components -update` only after reviewing the diff.
7. Record intentional changes (below) in the task report so the parent can ask the user for approval. A behavior that is dropped or changed without an entry is a defect.

### 7.1 Intentional changes to propose for approval

These follow from the research and the inventory's known defects (inventory 4d). The writer proposes them; the user approves in the feature document `## Log`. Until approved, keep the old behavior and note the proposal.

| Change | Reason |
|---|---|
| Remove "CAPS may be used for emphasis", `MANDATORY`/`CRITICAL` wording and bold-as-shout, except literals the inventory pins | W1; Official A3 |
| Skill-loading directive: keep the behavior (match skills by context and read the matching SKILL.md before acting) but drop "blocks the reply" and "discipline failure" wording | Official A3, E1; Community 20 |
| Remove standing "run an independent verifier" and "delegate" defaults; keep named triggers (high-risk items) | Official E2, F5 |
| Replace "do not end the turn" pressure with the named wanted and unwanted stops | Official E1, E8 |
| Resolve persona rule 4 versus 9 (alternatives only when a real fork exists) | inventory 4d item 10; Official B6 |
| Drop "Gentleman" from the persona voice section | inventory 4d item 2 |
| Scope the `mem_session_start` prohibition to initial registration | inventory 4d item 9 |
| Add `paths-invalid` to the skill resolver | inventory 4d item 5 |
| Settle one judge result format across judges, `lsh-judgment` references and the Go contract | inventory 4d item 7 |
| Unify the lens name to `lsh-judgment` | inventory 4d item 4 |
| Reword the context backstop notice for full delegation | inventory 4d item 6 |
| Remove `(ODD only)` and Reduced Form sections and the code that reads them | inventory 4d item 8 |
| Replace the `AGENTS.md` registration step in skill-creator | inventory 4d item 3 |
| Retarget the provider defect report away from the upstream repository | inventory 4d item 1 |
| Move `Trigger:` to the front of the `cognitive-doc-design` description | inventory 4d item 11 |
| Remove the organic-to-full projection and its anchors (decision L4) | feature document L4 |

License fields (`license`, `metadata.author`) are not decided in a rewrite unit; leave them for task Tlic (inventory 4d item 15).

## 8. Repo constraints that override style

These are enforced by code or tests. Take the details from the inventory (2.0a to 2.0g, Part 3, Part 4); the points below are the ones a style choice most often breaks.

**Skill frontmatter**

- `name` equals the directory name.
- `description` is one quoted line, contains `Trigger:`, at most 160 characters (`lsh-bench` is allowed 194). Put the trigger words first.
- Allowed keys: `name, description, license, metadata, version, user-invocable, disable-model-invocation`.
- Exactly 14 directories under `skills/`, `_shared` included, each with a `SKILL.md`.
- The `work-unit-commits` description is pinned in both copies.
- `lsh-bench` and `lsh-review-defect-workflow` stay byte-identical to the root `skills/<name>/SKILL.md`; edit both in the same unit.
- No `_shared` file may advertise the retired workflow (`assets_test.go`).
- Keep `skills/tui-design/NOTICE.md` and the credit line in `lsh-debugging`.

**Agent frontmatter and render contract**

- Order: `---`, `name`, `omitClaudeMd: true` (right after `name`), `description`, `color`, `model: {{CLAUDE_MODEL}}`, `{{CLAUDE_EFFORT_FRONTMATTER}}` on its own line, `tools:` on one line, `---`.
- Exact `tools:` lines per agent come from inventory 2.0a; never grant `Agent` or `Task`.
- The body does not mention `omitClaudeMd`, and rendered text contains none of `{{`, `gentle`, `codemode`, `subagent_`.
- Agents that use memory say Engram tools are used only with the project name the parent passes.
- Do not write the sections the render step appends.
- Update the agent digest constant when an agent changes.

**Machine-read grammar**

- Orchestrator template headings, section and fragment markers, the review stop-code table row shape, schema names, consent tokens, `skill_resolution` values, engram section markers and delivery-guarantee phrases: keep verbatim (inventory 2.0b, 2.0e, 2.0f, 2.0d).
- The generated-skill pointer sentence and module pointer sentence shapes are contracts until the Go code that emits them is redesigned in the same unit.
- `oddBulletSkill` routes reference bullets by their opening words; a reworded bullet needs the Go table updated in the same change.

**Size budgets and ratchets**

- Generated skills at most 20000 bytes; description at most 1536 characters (`internal/components/agentguidance/installed_contract_test.go`).
- Always-on rules smaller than the monolith; rules plus skills at most monolith + 6144. No current test pins this budget: `orchestrator_module_budget_test.go` was deleted in the test rewrite.
- The routing eval is a ratchet: positive and negative accuracy may not drop, and description pairs with similarity 0.30 or more must already be in the baseline. Update the baseline only after review and only upward.
- Regenerate goldens and digests only through the repository's `-update` path and review the diff.

**Runtime**

- After any asset change `lsh sync` is needed before `lsh review` works; note it in the work unit report.

## 9. Per-file rewrite checklist

Run this on every file before you return it. Each item is a pass or fail.

1. Inventory: every behavior bullet for this file has a counterpart, or an entry in the intentional-change list.
2. Literals: every exact literal the inventory marks appears byte-for-byte.
3. Emphasis: no ALL CAPS words except literals; no `MUST/NEVER/ALWAYS/CRITICAL/IMPORTANT/MANDATORY` as emphasis (W1).
4. Absolutes: every "never", "always", "only" has a scope and a reason, or is a literal (W2).
5. Phrasing: negatives have a positive counterpart or are rare-mistake prohibitions (W3).
6. Terms: one word per concept; matches the other files of the family (W4, W9).
7. No reasoning-extraction request and no stale patch line (W5, W6).
8. Continuation, verification and delegation language follows section 6; no standing "delegate", "verify", "keep going".
9. Structure: top rules first, return or output shape last, formats as the asset type requires (section 4).
10. Size: within the budget for its type; nothing a model could find in the repo; nothing a hook or check could enforce better (sections 4, 5).
11. Frontmatter and render contract satisfied (section 8).
12. One example per major rule where an example helps, written fresh and showing wanted behavior only (W8).
13. Pinning tests and goldens updated in the same unit; `scripts/test.sh -count=1`, `go vet ./...` pass.
14. No text from the old asset or from `.references/gentle-ai/` was read or reused.
15. Report lists intentional changes and any behavior that you could not preserve, with the reason.

## 10. Review checklist for the verifier

Use for the change kind "prompt or contract text". The verifier gets the new files, this guide and the inventory family section. It does not receive the writer's conclusion.

1. **Lost qualifiers.** Compare each inventory bullet to the new text. Look for dropped scope ("only when...", "unless the parent says..."), dropped exceptions, dropped conditions on a stop, and dropped names of actors (parent versus writer). A missing qualifier is a defect even when the sentence reads well.
2. **Rules made absolute.** Find new "never", "always", "must", "only". Each needs the scope the inventory gives. A rule that was conditional and is now unconditional is a defect.
3. **Literal-model reading.** Read the text as a model that follows instructions literally and does not generalize (Official A5). For each rule ask: if applied exactly as written, to exactly the cases named, does the behavior match the inventory? Check examples too, since they are copied (Official D3).
4. **Over-trigger risk.** Look for lines that push delegation, verification, tool use or continuation unconditionally (Official A3, E1, E2, F5). Each is a defect unless a named trigger bounds it.
5. **Wanted stops preserved.** The legal pending and stop states from the inventory are all still reachable (section 6.2), and no unwanted-stop pattern is described as acceptable.
6. **Literals and grammar.** Run the pinning tests and diff exact literals (stop-code row shape, markers, schemas, tokens).
7. **Cross-file conflicts.** Read the neighbors of each changed file for rules that now disagree (W9; Official B6).
8. **Placement.** Anything that must hold every time is backed by a hook or check, not by louder wording (section 5).
9. **Intentional changes.** Every behavior difference from the inventory appears in the writer's list and was approved; anything else is a regression.
10. **Clean room.** The new text shares no sentence-level wording with the replaced asset. A suspicious match goes back to the parent.
11. **Evidence.** Prefer a run to a read: routing eval, golden diff, `lsh install --dry-run`, and a behavior probe against an observed failure (Official E3, I2; Community 24).

## 11. Open decisions this guide does not settle

- License for the rewritten assets (blocks task Tlic; inventory 4d item 15).
- Whether to add a skill-activation check (hook or eval) for the skill-loading behavior. The research is small-n on older models (Community 20; Tension 6).
- How much task-specific content stays in named agent bodies versus handoffs; the resolution in 6.3 is a default to confirm in the worker-agent unit (Tension 2).
