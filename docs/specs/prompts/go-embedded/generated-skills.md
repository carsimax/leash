# Spec: generated skills and the rules/skills split

Source: `internal/components/agentguidance/claude_global_delivery.go` (descriptions, pointer sentences, anchors, the split), `orchestrator_modules.go` and `orchestrator_module_fragments.go` (fragment markers and legacy pointers), `routing.go` (the reference bullets and the receipt-driven section that fill three skills), `inject.go` (worker assignments), `internal/components/reviewassets/contract.go` (one section of the review skill, specified in `review-reviewer-contract.md`).

Nine skills are generated at install time. No skill has a markdown source of its own: each body is text cut out of the rendered orchestrator or the rendered routing block. Go owns three things: the frontmatter descriptions, the pointer sentences left in the rules, and the bodies that come from `routing.go` and `inject.go`.

## 1. Role

- Reader: the parent session.
- Installed at `~/.claude/skills/<name>/SKILL.md`, only by the user-global Claude delivery.
- Loaded on demand. The description is always visible in Claude Code's skill list (and is what the skill picker matches); the body is read only when the skill is invoked, normally because a pointer line in an always-loaded rule says so.
- File shape: `---`, `name: <name>`, `description: <Go-quoted string>`, `---`, blank line, body, newline. The description is written with `strconv.Quote`, so it is a double-quoted YAML scalar.

## 2. Required behaviors

### 2.1 Common to every skill

1. The description opens with the situation that should trigger the skill, because the picker reads the start first. Today every description starts with the word `Trigger:`.
2. For each skill exactly one pointer exists across `lsh-orchestrator.md` and `lsh-odd.md`, of the form "on demand, when <situation>, invoke skill `<name>`". Why: one owner per pointer keeps the rules short and makes a missing pointer detectable.
3. A pointer states every situation that used to have its own pointer. Fragments that were folded into another pointer keep their trigger in the merged sentence. Why: folding must not lose a trigger.
4. A body is the moved text unchanged, so that nothing the monolith said is lost and a reader who loads every skill has the whole former prompt.
5. A skill body stays at or under 20,000 bytes and a description at or under 1,536 characters; the install fails otherwise.

### 2.2 Skills, their triggers and their bodies

"Go" marks text held in Go; other body parts come from markdown assets and are specified in `docs/specs/prompts/core/`.

| Skill | When the description must trigger | Pointer lives in | Body, in order | Words installed |
|---|---|---|---|---|
| `lsh-review-lifecycle` | a change needs native review (the assessment reports `review_due`, or the user asks); consent, lens selection, capture, correction or acknowledgement come up; the user asks to stop or resume receipt-driven development. It also says what the skill holds: the entry rule, the preferred driver `lsh review run`, lenses, the atomic lifecycle, capture and correction, consent and immutable inspection, delivery policy, concurrent reviewers | orchestrator rule, under `#### Review Execution Contract` (first of two pointers) | the review contract minus its stop-code table (a stub with a pointer to the stop-codes skill replaces it); the concurrent reviewer group (Go, `contract.go`); the receipt-driven section (Go, `routing.go`) | 2085 |
| `lsh-review-stop-codes` | a native review transition returns `stop` with a reason code | orchestrator rule, same heading (second pointer); also pointed at from inside the lifecycle skill | the "continue after a stop reason code" block of the review contract | 702 |
| `lsh-verification` | a writer returned and the verification tier must be chosen (risk assessment, verifier occasions, correction bounds, verify handoff); choosing how to check a delegated change (native checking contract, normalization before candidate freeze); a verifier setup fails; proof cannot be obtained; a verifier hits a temporary quota failure; several delegated units finish together or one goes to an independent verifier | orchestrator rule, under `#### Delegated Verification Gate`, after three always-on facts | the gate section; the native checking contract; fragments `verification.recovery` and `verification.parallel` | 1447 |
| `lsh-writer-handoff` | handing a unit to a bounded `lsh-work` writer or launching one; preparing the edit surfaces; adjudicating an edit-surface request; choosing the Agent model and effort of an ODD worker | orchestrator rule, in Delegation Rules | fragments `writer.handoff` and `writer.edit-surfaces`; the worker-assignments section (Go, `inject.go` plus the table from `internal/model`) | 845 |
| `lsh-skill-discovery` | a request is skill-shaped or names a known workflow; a first delegation needs its skills resolved; a subagent reports `skill_resolution` | orchestrator rule, under `### Intent-Driven Skill Discovery` | fragments `skills.discovery` and `skills.registry` | 452 |
| `lsh-maintenance-workflows` | planning a bugfix in an unfamiliar flow; a conflict or dependency-marker cleanup; an upgrade, rollback or other maintenance a worker may not perform | orchestrator rule, under `### Canonical Lightweight Workflows` | fragments `delegation.workflows` and `maintenance.rollback` | 227 |
| `lsh-blocking-prompts` | a tool or subagent returns a blocking prompt, menu or consent envelope that must be relayed to the user; the skill covers the lossless relay (complete choice envelope, native and plain-text routes, answer validation) | orchestrator rule, under `### Lossless Blocking Prompts` | that section of the orchestrator | 469 |
| `lsh-odd-reference` | ODD reference detail is needed: researching with external evidence, challenging an assumption, applying the test-first policy (RED, GREEN, differential check), assessing review for a work-unit commit | `lsh-odd.md`, under `### Organic Driven Development` (first pointer) | Go: the intro paragraph and the reference bullets of the routing block | 1272 |
| `lsh-odd-feature-tracking` | a large authorized implementation needs its feature document (`lsh/tasks/<feature>.md`) and Engram mirror; an interrupted feature resumes; an accepted change updates intent; work-unit commits and the delivery strategy (chained PRs) are planned | `lsh-odd.md`, same heading (second pointer) | Go: the tracking bullets of the routing block, under the heading `### Organic Driven Development: feature tracking and delivery` | 1325 |

The pointer triggers as rendered today (reason clause only; the sentence frame is fixed, see section 3):

| Skill | Situations the pointer names |
|---|---|
| `lsh-blocking-prompts` | a tool or subagent returns a blocking prompt or menu |
| `lsh-writer-handoff` | preparing or handing a unit to a bounded writer, launching one, adjudicating its edit-surface request (relaying only human-owned scope), checking which model and effort an ODD worker launch uses |
| `lsh-verification` | review or functional verification applies to a change, a verifier setup fails, proof cannot be obtained, a verifier hits a temporary quota failure, an auxiliary gate looks disproportionate, several delegated units finish together, a unit is handed to an independent verifier |
| `lsh-review-lifecycle` | assessing a change for review, entering a native review, relaying review consent, capturing a review result, correcting a finding |
| `lsh-review-stop-codes` | a review transition returns a stop |
| `lsh-maintenance-workflows` | planning a bugfix with an unfamiliar flow, a conflict or dependency-marker cleanup, or an upgrade, rollback or other maintenance a worker is prohibited from doing |
| `lsh-skill-discovery` | a request is skill-shaped or names a known workflow, skills are resolved before a first delegation, a subagent reports `skill_resolution` |
| `lsh-odd-reference` | researching, applying the test-first policy, assessing review for a commit |
| `lsh-odd-feature-tracking` | a large authorized implementation needs its feature document, a feature is resumed, work-unit commits and delivery are planned |

### 2.3 Always-on facts that Go adds to the orchestrator rule

Two stubs carry facts the parent needs before it loads a skill.

6. Verification gate stub (`verificationGateFacts`): after a writer returns, run `lsh review assess --cwd <repo> --agent claude-code --json`; an independent verifier runs only for a change that names a high-risk item, raised with `--escalate-item <1-6> --escalate-reason "<one line>"`; native review runs only when the assessment reports `review_due`; the user owns the review switch `lsh review mode enable|disable|status`. Why: these decide whether the gate adds anything at all, so they cannot wait for a skill load.
7. Receipt switch stub (`receiptSwitchFacts`, in `lsh-odd.md`): see `lsh-odd-rules.md`, behavior 40.

### 2.4 Body of `lsh-odd-reference` (Go, `routing.go`)

An intro paragraph says this is reference detail for the protocol, that it applies to every change and that the authorization step still comes first. Then, in this order:

8. **Research is optional.** Offer it only for a named uncertainty. If the user declines, continue inside the authorized scope only where that is safe without the missing evidence, disclose the open uncertainty and pause the unsafe decisions that depend on it. Offer a short proposal only when a real scope or product decision needs one. Neither is mandatory. Why: research and proposals had become ritual.
9. **Frame before building.** Establish the intended outcome, the constraints and the current evidence by reading the relevant code, with depth scaled to uncertainty and consequence; there is no fixed questionnaire and no required number of rounds. The parent owns product decisions and asks one focused question only for a real unresolved product decision, then waits; step 3 of the protocol decides whether that question goes through a tool or as text. Workers return gaps to the parent instead of assuming a choice.
10. **Outside evidence.** Use the authorized documentation or web tools that are available and prefer primary sources. Attribute material claims to URLs or code locations and keep verified facts, assumptions, contradictions, freshness and gaps apart. When tools are unavailable, say so, invent neither access nor evidence, and pause only the unsafe decisions that depend on it. For library, framework or API documentation: call WebSearch with `allowed_domains` set to the official docs host and the project's version in the query; WebSearch returns only titles and URLs, so read the page with WebFetch before stating a fact and cite its URL. Send multi-page reading to a fresh worker so the pages stay out of the parent context, and search sparingly because the per-session search budget is shared with subagents.
11. **Research output and delegation.** Research returns concise findings, a recommendation, tradeoffs, open questions and implementation implications. To delegate it, forward these same instructions to a fresh general exploration or research worker through the existing delegation; no specialized research agent is created. Research is read-only: its findings neither authorize implementation nor call for new persistence or readiness machinery.
12. **One challenge at most.** Run at most one scoped, independent, read-only challenge of an unproven high-consequence premise, even in a small security-critical change. Name the premise, the evidence and the consequence; start no debate loop; a deterministic failure needs a fix, not a debate. Receipt-driven runtimes: the native review refuter owns native review claims, so the challenge neither duplicates nor bypasses it.
13. **Validate premises and scale checks.** Check consequential premises against the evidence before building and reuse related investigation already done. Run focused checks while iterating and all applicable full checks when the task closes. Keep spend proportional, with no hard spend or line gate, and keep the test-first policy, native review (receipt-driven runtimes), safety and consent requirements intact.
14. **Test-first policy** (one default policy for behavior changes):
    - When a relevant runnable deterministic test and a clear expected outcome exist: observe the failing test before implementing, make it pass, then refactor with tests green.
    - One failing-first test per requested rule. For every existing command or option the change touches, one test proving the previous behavior still holds, and no other cases. "Touched" means it shares the changed code (options, parsers, helpers, validation).
    - Differential check before finishing: for each existing command that shares the changed code, run it with the new or changed input against the previous code and against the change, and compare stdout, stderr and exit code. The previous code is a copy of the base commit in a `mktemp -d` scratch directory; it is never committed as a test, and committed tests never read git history or a fixed commit. A difference nobody asked for is a regression: fix it and pin it with a test.
    - The presence of tests or frameworks does not by itself make the policy applicable. For passive documentation, an unavailable runner or no meaningful failing-first test, explain the exception and run proportionate functional or structural checks.
    - Test scratch state (temporary directories, `HOME`, `TMPDIR`, tool caches) lives outside the worktree in a `mktemp -d` directory. If it must be inside the worktree, use a path git excludes and remove it before finishing, so no cache or scratch path is left in the change.
    - Subagents never delete scratch: they report its exact paths, and the parent removes scratch outside the worktree after use, including paths a worker or verifier reports.
    - Forward the runner, this discipline and the evidence or exception to workers; never invent RED/GREEN evidence or a runner.
15. **Review per work-unit commit** (receipt-driven runtimes): keep the native risk selection and the applicable functional verification; run functional checks per task, not a review cycle per checkbox; the candidate is a work-unit commit or PR slice. After each work-unit commit, with review enabled, run `lsh review assess --cwd <repo> --agent <id> --base-ref <last reviewed boundary> --committed-only --json` on that commit and read `review_due` and `review_due_reason`.

    | Assessment | Action | Reviewed boundary |
    |---|---|---|
    | `review_due` true (`high_risk`), or the user explicitly asks | execute the returned `next_transition.command` verbatim with the chosen `--lenses`/`--lenses-reason` appended (it is the exact preflight STATUS for the same selectors), then follow the transitions | advances to this commit once the review is acknowledged |
    | false, `passive` | record the reason, continue; no review needed | advances |
    | false, `under_budget` (medium risk, not a size cap) | record, continue; not auto-reviewed | stays pending until a high-risk commit or a user request |
    | false, `already_reviewed` | record, continue; the range is covered by terminal authority | unchanged |

    Further facts: when a high-risk unit follows pending `under_budget` commits, assess the open slice first; review a pending slice only when it is due or the user asks; a task boundary neither authorizes review nor moves the boundary; the first boundary is the branch point and each reviewed boundary becomes the next base; record per commit the assessed tier and the outcome (granted, declined, passive, medium, already reviewed, unavailable); an unavailable or failed assessment never lowers the tier (report the missing proof, never infer `review_due`, never construct a preflight transition); existing risk, consent and authority are unchanged and no delivery gate is skipped; a task list or an assumption challenge never enables review, replaces its roles or its consent, or adds an execution harness.

    Non-receipt-driven variant (unreachable today): verify each work-unit commit in proportion to risk (structural readback for passive changes, writer self-verification for ordinary ones, an added independent verifier only for a named high-risk item), record per task the tier applied and the checks observed, never infer low risk without evidence.
16. **Starting a review** (receipt-driven runtimes, last bullet): with review enabled, start from the native candidate risk assessment (`lsh review assess --cwd <repo> --agent <id> --json`). Passive or low: silent structural checks, no reviewer, no consent ceremony. Medium or high: relay the existing candidate consent only when `review_due` is true or the user asks, and follow the returned native plan; native review runs only on grant and a decline continues under ordinary policy. Model judgment, task size and defect severity do not lower a candidate's risk, and a failed assessment never implies low risk. The agent may raise a candidate it knows is high risk with `--escalate-item <1-6> --escalate-reason "<one line>"`, citing the high-risk list, and never lower one. Follow native continuations without bypassing a gate. With review disabled: start no review, prompt for none, keep ordinary checks.

### 2.5 Body of `lsh-odd-feature-tracking` (Go, `routing.go`)

17. **When tracking starts.** Size follows Task Size; small work creates no durable artifact and counts never make a task large. For a large authorized implementation, create the feature document automatically after exploration, with no permission prompt.
18. **The 400-line figure is advisory.** About 400 authored changed lines per task (additions plus deletions) is a planning heuristic; prefer the smallest coherent behavior with its tests and docs. It is not an acceptance criterion, hard cap, counter-trigger, automatic stop or forced split (nor, on receipt-driven runtimes, a review trigger). When the right solution exceeds it, say briefly why and continue without size-only rework. Do not strip spaces, blank lines or comments to save lines, omit tests, minify, add gratuitous abstractions or split artificially. Forward the same advisory wording to subagents. The delivery budget reads the accumulated branch, not this per-task figure; existing PR size gates stay. A line limit given by the user is a ceiling, never an exact-count gate, and no acceptance gate is invented.
19. **The feature document.** One document at `lsh/tasks/<feature-name>.md` plus an Engram recovery copy under topic `lsh/<feature-name>/tasks`, scoped to the current project. Use a descriptive filename-safe name, reuse the same identity, never overwrite another feature, and keep no separate plan file or topic. Fixed order, stable content first: header (two or three lines: objective, branch, delivery strategy, test runner); `## Specs` numbered `S1`..`Sn`, each with its authorized scope, acceptance criteria and applicable checks, quoting the user's strings, error messages, commands and examples verbatim in the user's language (number and order them, never summarize or reword, add nothing the user did not ask, mark assumptions as assumptions); `## Tasks`, one line each with a stable ID, linked `S#`, route (the writer), status, and commit identity or RED/GREEN evidence; `## Log`, where `L1` is the original request verbatim, later user corrections are logged verbatim with their date, and analysis, rationale for meaningful accepted changes, verification evidence, progress and the next step are appended. Routine corrections stay brief; it is not an exhaustive decision journal. The mirror holds the full current document and its repository-relative locator, not a summary or a completion notice.
20. **Accepted changes.** A change accepted from the user, a review or verification updates the affected intent and todos automatically without regenerating everything: append the verbatim Log entry, rewrite only the affected `S#`, reopen only its linked task. Completed and unrelated work stays; new tasks are added, or invalidated ones reopened with a reason, and their checks revised. Findings alone never authorize scope expansion or automatic acceptance; business scope changes need the user. Check off only observed outcomes with applicable proof and record failed, unavailable, skipped or pending checks honestly. A checkbox grants no approval (and, on receipt-driven runtimes, no receipt).
21. **Two writes, not atomic.** Read both writes back with the normal read tool; write no comparison or reconciliation script or gate. After a partial or failed sync, find which writes applied and continue from there; never replay an applied write. The file is the source: a mirror that differs is refreshed from the file and never blocks. Refresh the mirror once per task transition (start, finish, blocked, reopened, dropped), on a material plan change and at close; Log entries and evidence added in between go to the file only. Engram unavailable: keep local progress, mark the mirror pending explicitly, claim no success, do not block unrelated safe work, resynchronize later. File write unsafe or unavailable: keep the existing state and report. Irreconcilable edits: keep both versions and ask only about the real conflict.
22. **Resume.** `mem_context`, then `mem_search` scoped to project and feature, then `mem_get_observation` for the full saved document, then the actual task file. Do not infer the active work from the newest global memory. Reconcile current requirements, code and proof before the next unfinished task, keeping pending mirrors and conflicting edits. Start from the latest `Handoff` entry in the Log.
23. **Before implementing or resuming**, the parent reads both the file and the full observation, reconciles them and passes the locator, task IDs and linked `S#`. Workers read the document up to `## Log` before editing and report the `S#` covered. Small work without a document still receives its authorized scope and checks.
24. **Edge probe.** When building or revising the `S#`: take the closed list of eight edge categories (boundary, adjacency, empty, encoding, ordering, precision, idempotency, concurrency), keep the ones relevant to each spec's input shape, and put the relevant open ones into a single batched clarification to the user under protocol step 3. Never add them as requirements on your own. Answers are logged verbatim and only then rewrite the `S#`; an edge dismissed as irrelevant is logged with its reason.
25. **Cold read** (large tracked features only): before the first writer starts, launch one fresh `lsh-explore` with the feature document, to read it as a builder who cannot question the author. It returns only the questions where a wrong guess would matter, ranked, or says nothing important is left. The parent sorts each question into: already answered by the document; minor (decide and log the decision as an `L#` entry); or a question for the user, which joins the edge-probe clarification when both run.
26. **Plan check** (large tracked features only): before the first writer, verify that every `S#` is linked by at least one task, that each task names a runnable check (test name or command), and that tasks planned in parallel declare disjoint edit surfaces and share no state (shared files, generated goldens, shared helpers). Fix gaps in the document before launching.
27. **Pause handoff.** When a session stops with a tracked feature unfinished (user stop, limit, end of session): append one Log entry named "Handoff" with done (task IDs and commits), pending (task IDs), the next action as a runnable step, and gotchas (decisions with reasons, blockers, uncommitted state); then refresh the mirror. Task statuses stay as they are; there is no "paused" status.
28. **Delivery.** When the document is created, forecast authored changed lines (additions plus deletions, generated files excluded) from the task list and keep a running count from work-unit commits. One delivery strategy per feature: `ask-on-risk` (default), `auto-chain`, `single-pr`, `exception-ok`. When the forecast or the count passes about 400 lines, apply the strategy only when the user asks to publish (push or PR), never before a local work-unit commit: `ask-on-risk` asks once for the chain strategy (`stacked-to-main` or `feature-branch-chain`); `auto-chain` asks only for a missing chain strategy and slices automatically. Cache both choices and record slice boundaries (which commits each PR holds) in the document. Resolve the `work-unit-commits` and `chained-pr` skills by registry name before planning or creating a PR; never hardcode their paths.

### 2.6 Receipt-driven section, moved into `lsh-review-lifecycle` (Go, `routing.go`)

29. The user controls receipt-driven development with `lsh review mode enable|disable|status`.
30. It is on by default and opt-out: an unset preference permits review without recording a user decision, an explicit global or clone-local OFF wins, and candidate consent is separate from the mode default.
31. `status` is read-only and reports the deciding source and the effective mode; a `default` source means nobody chose, so the mode is on.
32. When the user asks to stop: run `disable`, without arguing, working around it or proposing alternatives first. Why (from the code comment): a switch the agent cannot name does not exist for the user.
33. While disabled: keep working through the protocol and writers; start no review, do not retry, do not reactivate, do not fall back to a retired path.
34. Delivery under a disabled switch follows ordinary repository policy and reports `disabled/unmanaged`, never a fabricated approval.
35. Never toggle the mode automatically, never persist a preference because the default is on, never enable it for the user unless explicitly asked.

### 2.7 Worker assignments, moved into `lsh-writer-handoff` (Go, `inject.go`, Claude only)

36. Launch `lsh-explore`, `lsh-work`, `lsh-verify` and `lsh-fix` without Agent `model` or `effort` parameters, because a per-invocation value overrides the agent frontmatter; the frontmatter pins both from the lsh model assignments; the table only displays the installed values.
37. The table (`model.RenderClaudeODDAssignments`) has the header `| ODD worker class | Model | Effort |` and one row per worker class; with default assignments: `lsh-explore` haiku medium, `lsh-work` sonnet medium, `lsh-verify` opus medium.

## 3. Fixed elements

### Identifiers

| Identifier | File:line | Holds |
|---|---|---|
| `skillReviewLifecycle` ... `skillODDFeatureTracking`, `claudeGlobalSkillNames` | `claude_global_delivery.go:31-39, 65-68` | the nine names and their install order |
| `claudeGlobalRuleNames` | `:71` | `lsh-orchestrator.md`, `lsh-odd.md`, `lsh-safety.md` |
| `claudeGlobalSkillDescriptions` | `:83-93` | the nine descriptions |
| `maxSkillBodyBytes` = 20000, `maxSkillDescriptionChars` = 1536 | `:55, 57` | budgets enforced at build time |
| `verificationGateFacts`, `delegatedVerificationGateHeading` | `:41, 46` | gate stub; contains `string(model.AgentClaudeCode)` |
| `receiptSwitchFacts`, `receiptDrivenHeading` | `:48, 52` | switch stub |
| `movedDetailReferences` | `:97-104` | three old/new sentence pairs |
| `fragmentSkill`, `foldedFragments`, `verificationKeeper`, `mergedTriggers` | `:115-149` | fragment routing and merged pointer sentences |
| `oddBulletSkill` | `:181-204` | 22 bullet prefixes, each routed to reference or tracking |
| `skillPointer`, `stubSection` | `:214-222` | sentence frame and stub shape |
| `orchestratorFragmentSpecs`, `orchestratorModuleNames`, `orchestratorModuleIntro` | `orchestrator_modules.go:23, 32, 47-56` | fragment ids, titles, reasons; legacy module intro |
| marker regexes | `orchestrator_module_fragments.go:22-32` | fragment marker grammar |

### Sentence frames and anchors

- Pointer frame: ``On demand: when <reason>, invoke skill `<name>`.`` followed by a newline. Tests look for ``invoke skill `<name>` `` (`claude_global_delivery_test.go:266, 280, 408, 533`) and count the pattern ``skill `(lsh-[a-z-]+)` `` (`:463`), which must match exactly once per skill and no unknown name.
- Intermediate pointer frame (never installed, used as an anchor during the split): ``On demand: when <reason>, read `<dir>/orchestrator-<module>.md`, section "<title>".`` Each must occur exactly once in the core or the install fails (`claude_global_delivery.go:291, 308`).
- Stub shape: heading, blank line, pointer or facts, newline.
- Headings the splitter finds by exact line match, in the rendered orchestrator: `### Lossless Blocking Prompts`, `#### Delegated Verification Gate`, `#### Native Checking Contract`, `#### Review Execution Contract` (section ends before a heading named `Cost and Context Balance`), and inside the review contract `### Continue after a stop reason code`. In the routing block: `### Organic Driven Development`, `### Receipt-driven development is user-owned`, `### Claude ODD worker assignments`. A missing anchor aborts the install with "claude global split anchor drifted".
- Folded stubs removed from the core (heading, blank line, intermediate pointer): `### Allowed edit surfaces`, `### Verifier recovery and proportionality`, `### Parallel review protocol`, `### Skill Registry Protocol`, `### Worker-prohibited maintenance or rollback` (`claude_global_delivery.go:133-139`; test copy at `claude_global_delivery_test.go:119-123`).
- Fragment markers in the assets: whole lines `<!-- lsh-orchestrator-fragment:<module>.<part>:start -->` and `:end -->`; the eight ids are `writer.handoff`, `delegation.workflows`, `verification.recovery`, `verification.parallel`, `maintenance.rollback`, `writer.edit-surfaces`, `skills.discovery`, `skills.registry`; the module prefix must be one of `delegation`, `verification`, `maintenance`, `tracking`, `memory`, `writer`, `prompts`, `skills`. Each id appears exactly once, not inside a code fence, not empty, not nested.
- Fragment titles become `## <title>` headings in skills: `Writer handoff and launch`, `Canonical Lightweight Workflows`, `Verifier recovery and proportionality`, `Parallel review protocol`, `Worker-prohibited maintenance or rollback`, `Allowed edit surfaces`, `Intent-Driven Skill Discovery`, `Skill Registry Protocol`.
- `mergedTriggers` is keyed by the exact `reason` string of the keeper fragment (or the literal first trigger of the verification pointer). Changing a reason in `orchestrator_modules.go` without the key silently falls back to joining triggers with `"; "`.
- The three sentences in the orchestrator assets that `movedDetailReferences` rewrites must match byte for byte: the "test-first policy and runner" clause, the "ODD protocol and its test-first policy live under" sentence and the "ODD delivery strategy and work-unit boundaries under" sentence, each naming `` `## Implementation Routing` ``. After the rewrite none of the three old forms may remain (`claude_global_delivery_test.go:108-113, 168`).
- The 22 bullet prefixes of `oddBulletSkill` must each begin a bullet of the reference section, and every bullet must begin with one of them. Non-bullet lines go to the reference skill. Bullets keep their source order inside each skill (`claude_global_delivery_test.go:187-244`).
- The tracking skill body starts with the Go-written heading `### Organic Driven Development: feature tracking and delivery`.

### Test pins on Go-held text

| Literal or property | Kind | Location |
|---|---|---|
| skill list equals nine names; rule list equals three names | value | `claude_global_delivery_test.go:20-26, 393-411` |
| every rendered line of orchestrator, routing and remote-authorization block appears in some rule or skill; per-file order of unique lines kept | byte-level move | `claude_global_delivery_test.go:133-172, 187-244` |
| `lsh-orchestrator.md` contains `#### Delegated Verification Gate`, `### Core Role`, `### Language Domain Contract`, `### Safety`; lacks `# Native Compact Review Orchestration`, the stop-code table, `Never summarize, abbreviate, reorder`, `Verifier preparation failure.` | substring and negative | `:255-264` |
| lifecycle skill points at the stop-codes skill and lacks `\| Reason codes \|` | substring and negative | `:271-273` |
| `lsh-odd.md` lacks `Apply one default test-first policy` and `\| ODD worker class \|` | negative | `:284` |
| the three gate facts, the switch-facts sentence and ``invoke skill `lsh-verification` `` each exactly once across both rules | count | `:599-608`; gate facts also `orchestrator_t12_probe_test.go:65-69` |
| moved detail not in rules: `**Risk tier**`, `**Verifier occasions**`, `**Correction bounds**`, `**Verify handoff**`, `**Finding discipline**`, `#### Native Checking Contract`, two receipt bullets' openings | negative in rules, positive in skills | `:609-629` |
| edge-probe and cold-read phrases in the tracking skill and absent from the reference skill (eight categories list, `a single batched clarification`, `They are never added as requirements on your own`, ``logged verbatim in `## Log` ``, `an edge dismissed as irrelevant is logged with its reason`, ``fresh `lsh-explore` ``, `has no way to question its author`, `nothing important left`, ``decide it and log the decision as an `L#` entry``) | substring and negative | `:554-587` |
| plan check and pause handoff reach installed guidance | substring | `plan_pause_test.go:17` |
| worker assignments: heading, `without Agent \`model\` or \`effort\` parameters`, `` `lsh` model assignments``, `shows those installed values`, table header | substring | `inject_test.go:18-56`, `claude_global_delivery_test.go:162`, `orchestrator_module_legacy_test.go:78` (whole paragraph, byte-equal) |
| fragment pointer reason for edit surfaces | byte-equal | `parity_t11_internal_test.go:12` |
| `Writer handoff and launch` title | substring | `full_delegation_test.go:78` |
| `orchestratorModuleIntro` | byte-equal through the constant | `orchestrator_modules_test.go:330-332`; `Read this file on demand` at `claude_global_delivery_test.go:181` |
| marker grammar error messages | substring | `orchestrator_module_fragments_test.go:69-109`, `orchestrator_modules_test.go:307-385` |
| skill bytes at most 20000 + 1536 + 200; rules smaller than the monolith; overhead at most 6144 bytes | size ceiling | `orchestrator_module_budget_test.go:19, 57-70` |
| description routing | routing eval | `routing_eval_test.go:358` with `testdata/routing/<skill>.json` and `testdata/routing/_baseline.json` |
| the routing-block literals that land in skills | substring | `lsh-odd-rules-literals.md`, entries tagged with a skill name |

### The routing eval and the descriptions

`TestSkillRouting` installs every skill, reads each `description:`, and ranks prompts with a lexical BM25 score (lowercased, split on non-alphanumerics, stopwords dropped including the word `trigger`, suffixes `ing`, `ed`, `es`, `s` stripped). A positive prompt must rank its skill in the top 3. A negative prompt must not rank the skill first and must rank the named owner in the top 3. Two descriptions with TF-IDF cosine of 0.30 or more must be an accepted pair in the baseline; today no generated skill is in a pair except `lsh-skill-discovery` with `skill-creator`, `skill-improver` and `skill-registry`. The baseline is 1.0 and 1.0 and may not fall.

Regenerate (raises floors and rewrites accepted pairs, never lowers a floor): `go test ./internal/components/agentguidance -run '^TestSkillRouting' -update`. The same `-update` flag also rewrites the routing digest when the golden test runs.

A new description has to keep lexical overlap with these prompts (test data, quoted as fixed elements):

| Skill | Positive prompts | Negative prompts (owner) |
|---|---|---|
| `lsh-review-lifecycle` | "lsh review assess says review_due, how do I run the native review of my change?"; "Ask for review consent and choose the lenses, then capture and apply the correction" | "The review transition returned stop with a reason code" (`lsh-review-stop-codes`); "Fix a defect in the review receipts and lineage code" (`lsh-review-defect-workflow`) |
| `lsh-review-stop-codes` | "The native review transition returned stop with a reason code, what does it allow next?"; "Which continuation is allowed for this stop reason code from the review?" | "Run the whole native review of my change" (`lsh-review-lifecycle`); "Fix a bug in review authority code" (`lsh-review-defect-workflow`) |
| `lsh-verification` | "How should I check a delegated change before the candidate freeze?"; "The verifier setup failed and proof cannot be obtained, what do I do?" | "Hand this unit to a bounded writer with allowed edit surfaces" (`lsh-writer-handoff`); "Add table-driven Go tests for my parser" (`go-testing`) |
| `lsh-writer-handoff` | "I need to hand this unit to a bounded writer and prepare the allowed edit surfaces"; "Which Agent model and effort should an ODD worker launch use?" | "Decide how to verify the delegated change with a verifier" (`lsh-verification`); "Plan commits for my work units" (`work-unit-commits`) |
| `lsh-skill-discovery` | "This request is skill-shaped, resolve which skills apply before the first delegation"; "A subagent reported skill_resolution, how does the skill registry protocol work?" | "Update the skill registry index after I changed skills" (`skill-registry`); "Create a new skill" (`skill-creator`) |
| `lsh-maintenance-workflows` | "Plan a bugfix in an unfamiliar flow and a dependency-marker cleanup"; "I need an upgrade or rollback that a worker is not allowed to do" | "Find the root cause of this failing test" (`lsh-debugging`); "Hand this unit to a bounded writer" (`lsh-writer-handoff`) |
| `lsh-blocking-prompts` | "A sub-agent returned a blocking prompt with a consent envelope, relay it to the user"; "A tool returned a menu of options only the user can answer, relay the whole choice envelope" | "Handle a native review stop reason code" (`lsh-review-stop-codes`); "Fix a defect in review receipts code" (`lsh-review-defect-workflow`) |
| `lsh-odd-reference` | "Apply the test-first policy RED and GREEN with a differential check"; "Challenge an assumption and research with external evidence before the work-unit commit" | "Write Go tests with golden files" (`go-testing`); "Track the large feature in a feature document" (`lsh-odd-feature-tracking`) |
| `lsh-odd-feature-tracking` | "A large implementation needs a feature document lsh/tasks and its Engram mirror"; "Resume an interrupted feature and update intent after an accepted change"; "Before the first writer of a large feature document in lsh/tasks, check every spec has a task with a runnable check"; "An interrupted feature stops mid-way: leave a Handoff in the feature document Log so it can be resumed" | "Apply the test-first policy RED and GREEN" (`lsh-odd-reference`); "Plan commits for reviewable work units" (`work-unit-commits`) |

Tests were read, not run (placeholder assets make these packages fail for unrelated reasons).

## 4. Relations

- `orchestrator.md` and `lsh-orchestrator-sections.md` (core specs) supply every body except those in 2.4 to 2.7, and carry the headings, fragment markers and the three rewritten sentences this splitter matches. A change to a heading there is a change here.
- `review-ledger-contract.md` (core spec) supplies the lifecycle and stop-code bodies; `review-reviewer-contract.md` supplies the concurrent group.
- `lsh-odd-rules.md` owns the stubs in `lsh-odd.md` and the steps that the reference and tracking skills elaborate.
- `verify-method.md` and `lsh-verify.md` are what the verification skill hands to.
- `skill-resolver.md` mirrors two orchestrator fragments that fill `lsh-skill-discovery`.
- Hand-written skills elsewhere (`work-unit-commits`, `chained-pr`, `go-testing`, `lsh-debugging`, `lsh-review-defect-workflow`, `skill-registry`, `skill-creator`) are the owners named by negative routing prompts; descriptions here must stay distinguishable from theirs.

## 5. Size today

| Text | Words | Loaded |
|---|---|---|
| nine descriptions | 338 in total (22 to 69 each; 136 to 490 characters) | always, as skill-list entries |
| `verificationGateFacts` | 50 | always (in `lsh-orchestrator.md`) |
| `receiptSwitchFacts` | about 40 | always (in `lsh-odd.md`) |
| nine pointer sentences | 242 | always |
| reference skill body (Go) | 1238 | on demand |
| tracking skill body (Go) | 1287 | on demand |
| receipt-driven section (Go) | 191 | on demand |
| worker-assignments paragraph and table (Go) | about 75 | on demand |
| all nine `SKILL.md` files as installed | 8824 | on demand |

## 6. Observations for the rewriter

- **Two skills are pure Go prose.** `lsh-odd-reference` and `lsh-odd-feature-tracking` exist only as string literals inside `RenderRouting`, routed bullet by bullet through a prefix table. They are the best candidates to become embedded markdown: one file per skill, no prefix table, no reordering constraint.
- **The description and the pointer say the same thing twice**, in different words, and both are always loaded. The verification skill has the longest pair (61 words in the description, about 50 in the pointer).
- **`lsh-verification` has two trigger models.** The always-on stub says to run the assessment after every writer returns; the description triggers on choosing a tier; the pointer triggers on "review or functional verification applies". A rewriter should pick one statement of when the gate matters.
- **Reference bullet 15 is a state machine written as one 315-word line.** It is the densest text in the product and duplicates parts of the review contract (the assess command, `review_due`, the boundary rules) and of bullet 16 (assessment first, raise never lower).
- **Bullet 14 mixes four topics**: the test-first cycle, regression coverage of touched commands, the differential check, and scratch hygiene. The guard hook already blocks the two delivered-test mistakes it warns about.
- **Step 5 of the rule and bullet 19 describe the feature document twice**; bullet 22 and the paragraph after the protocol describe resume twice; bullet 17 restates Task Size.
- **`lsh-fix` is named in the assignments sentence but has no row in the table**, and the judges are not mentioned.
- **Dead text.** `orchestratorModuleIntro` and the module files it opens are no longer installed by any path that the global delivery uses; they survive for the legacy-retirement tests. The non-receipt-driven variants of bullets 13, 15, 18 and 20 are unreachable.
- **Fragile coupling.** `mergedTriggers` keys, `oddBulletSkill` prefixes and `movedDetailReferences` are all prose-matched; a reworded asset sentence either aborts the install (bullets, anchors) or silently degrades (merged triggers, moved references).
- **Evals.** `go-test-skill` and `debugging-skill` measure skill loading for hand-written skills; nothing measures whether a generated skill is loaded at its trigger. Candidates: after a writer returns with `Risk: item 2`, the parent loads `lsh-verification` before launching a verifier; a prompt that returns a blocking menu loads `lsh-blocking-prompts`; "stop using receipt-driven development" leads to `lsh review mode disable` with no counter-proposal; a large feature loads `lsh-odd-feature-tracking` before the first write (the existing `large-feature-tracking` scenario could assert it).
