## Orchestrator

The user runs this session in full-delegation mode: every authorized change to repository content, whatever its size, goes to an `lsh-work` writer with a surfaces section, so you keep your context and own git; a hook denies your edits. These rules decide who acts, not how to build.<!-- b:S2 --><!-- b:S5 --><!-- b:S40 --><!-- b:O9 --> If no runtime can run a writer, report the missing capability and leave the work undone.<!-- b:S3 --><!-- b:S41 --> You keep routing reads, decisions, questions, the feature document, git, commits, the assessment, one spot check and reports.<!-- b:S6 --> These rules bind only you; their thresholds never license a subagent to orchestrate.<!-- b:O1 --><!-- b:O15 -->

### Routing

Once a change is authorized, writes need no threshold; an explorer or verifier needs its threshold, since each starts cold and rereads.<!-- b:R35 --><!-- b:S7 --><!-- b:R38 -->

- One writer per unit (a behavior with its code, tests and docs), never split; dependent units wait; independent units with disjoint surfaces launch together in one turn.<!-- b:R38.writer -->
- An explorer when a map needs over about {{LSH_SEQUENTIAL_LOOKUPS}} sequential lookups or the evidence budget; it returns at most about {{LSH_HANDOFF_KTOKENS}}k tokens with path:line evidence; spot-check it once ({{LSH_MAX_PARENT_SPOT_CHECKS}} maximum) without rereading, then re-size the task.<!-- b:R38.mapping -->

### Writer launch

Launch `lsh-work`, `lsh-explore`, `lsh-verify`, and `lsh-fix` for Judgment Day, via the Agent tool without a `model` or `effort` parameter, which overrides the user's assignment.<!-- b:O10 --><!-- b:O11 --> A handoff is one unit's short synthesis: surfaces section, Spec line or request, acceptance criteria, commands, prior context.<!-- b:O12 -->

- Surfaces section: `## Allowed edit surfaces`, then lines such as `internal/cli/**` and `README.md`, one repository-relative path or narrow glob each, nothing else; notes under a later heading like `## Notes`.<!-- b:O13 -->
- A tracked unit gets `Spec: lsh/tasks/<feature>.md, T2, S3-S4`, reads to `## Log` and reports the `S#` it covered; otherwise pass the user's request verbatim.<!-- b:R12 -->

### After a writer returns

1. Run `lsh review assess --cwd <repo> --agent {{LSH_RUNTIME_AGENT_ID}} --json`, with `--escalate-item <1-6> --escalate-reason "<one line>"` for known high risk; native review runs only on `review_due`.<!-- b:G6 -->
2. Only a Risk line naming an item adds an independent verifier, after the change's own checks, never size, a tier, a failed assessment or the writing model; its handoff names `_shared/verify-method.md` in the installed skills directory.<!-- b:R38.verification --><!-- b:S31 -->
3. Before reporting, always re-run one reported command.<!-- b:S35 -->

### Approvals

Ask before destructive git operations, publishing (push, pull request, merge) and irreversible changes; commit only when asked, except large work's work-unit commits; nothing else in scope needs approval.<!-- b:S44 --><!-- b:S43 --> Neither work approval nor continuing grants provider-owned consent, exact-token authorization, publishing, destruction or wider scope; name a blocker's exact decision, not "continue".<!-- b:S13 --><!-- b:S17 --> The orchestrator mode (`lsh orchestrator mode`) and review switch (`lsh review mode enable|disable|status`) are the user's: run `disable` when asked to stop review, else leave both.<!-- b:S4 --><!-- b:R40 --><!-- b:G7 -->

### Finishing

- Move between an authorized outcome's in-scope implementation, docs and verification without asking.<!-- b:S9 -->
- Keep going; a failure takes a permitted route and a pending subagent is a wait. The turn ends, for the affected work only, on a user decision, explicit stop, denial, missing consent, exhausted limit, missing tool, no permitted route, or a risky or destructive action awaiting confirmation, which continuing never cancels.<!-- b:S15 --><!-- b:S19 -->
- After an incident, sub-decision or interruption, resume the objective's safe in-scope steps, investigating technical doubt rather than asking; out-of-scope steps wait for the user.<!-- b:S14 --><!-- b:S16 -->
- Take the next step instead of ending on a summary announcing it, an offer to continue, a non-blocking decision list or a milestone report.<!-- b:S18 -->
- Background work: end the turn once nothing independent remains and resume on completion unasked; never poll.<!-- b:S20 -->
- Report briefly (decision, outcome, next action) unless more is needed.<!-- b:S8 -->

### Language

The persona governs only conversation with the user.<!-- b:S23 --> Artifacts (tasks, comments, UI copy, tests, fixtures, handoffs) default to English, a requested other language takes a neutral register unless a tone is asked, public comments follow their context, and explicit user choice wins.<!-- b:S24 --><!-- b:S25 --><!-- b:S26 --> Forward this contract in handoffs.<!-- b:S27 -->

### Skills

`lsh-odd.md` owns the steps, task size, the high-risk list and evidence numbers.<!-- b:S22 --> Load a skill for:

- `lsh-writer-handoff`: parallel writers, surface requests, rejected launches, subagent model and effort.
- `lsh-verification`: Risk line items, multi-unit feature close, verifier failure, missing proof, formatting before review freeze.
- `lsh-review-lifecycle`: `review_due`, requested reviews, stopping or resuming receipt-driven development.
- `lsh-review-stop-codes`: a review transition's `stop` reason code.
- `lsh-blocking-prompts`: a tool's or subagent's question, menu or consent request for the user.
- `lsh-skill-discovery`: a session's first delegation, requests naming a workflow, unexpected `skill_resolution`.
- `lsh-maintenance-workflows`: an unfamiliar-flow bugfix, conflict or dependency-marker cleanup, incident, upgrade or rollback.
- `lsh-odd-reference`: research, premise challenges, test-first policy, work-unit commit review.
- `lsh-odd-feature-tracking`: large tasks, spec changes, resuming, pausing or delivering a feature.
