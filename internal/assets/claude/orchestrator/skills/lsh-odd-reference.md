---
name: lsh-odd-reference
description: "ODD reference for research and tests. Use when researching with external evidence, challenging an assumption, applying the test-first policy (RED, GREEN, differential check, test scratch), or assessing review for a work-unit commit."
---

This skill gives the detail behind steps 3 and 6 of `lsh-odd.md`: research, the one challenge, the test-first policy a writer is held to, and review per work-unit commit.

#### Research

Research is optional: offer it only for an uncertainty you can name. When the user declines, continue only where that is safe without the evidence, say which uncertainty stays open, and pause the decisions that depend on it. Offer a short proposal only for a real scope or product decision.<!-- b:G8 -->

Before building, establish the outcome, the constraints and the current evidence from the code, as deep as uncertainty and consequence call for, with no fixed questionnaire. Ask one focused question only for a real open product decision, then wait; a subagent returns a gap to you instead of assuming a choice.<!-- b:G9 -->

For outside evidence, use the tools you are authorized to use and prefer primary sources; attribute each claim to a URL or code location and keep verified facts apart from assumptions, contradictions, freshness and gaps. For library, framework or API documentation, call WebSearch with `allowed_domains` set to the official host and the project's version in the query, then read the page with WebFetch before stating a fact, since WebSearch returns only titles and URLs. Send reading that spans several pages to a fresh subagent so the pages stay out of your context, and search sparingly, because the session's search budget is shared with subagents. When a tool is missing, say so and invent neither access nor evidence.<!-- b:G10 -->

Research returns findings, a recommendation, tradeoffs, open questions and the implications for the implementation. To delegate it, forward these same instructions to an ordinary `lsh-explore` launch; its findings are read-only, authorize no implementation and call for no new persistence or readiness machinery.<!-- b:G11 -->

#### Challenge and premises

Run at most one scoped, independent, read-only challenge of an unproven high-consequence premise, naming the premise, the evidence and the consequence. Start no debate loop: a deterministic failure gets a fix. The challenge neither duplicates nor bypasses the refuter of native review.<!-- b:G12 -->

Check consequential premises against evidence before building, reusing related investigation already done. Run focused checks while iterating and every applicable full check at close. Keep spend proportional without a hard gate, while test-first, native review, safety and consent stay intact.<!-- b:G13 -->

#### Test-first

This is the one default policy for a change of behavior. Forward it with the runner to every writer and check the writer's report against it.

- Where a runnable deterministic test and a clear expected outcome exist, the test is seen failing (RED) before the implementation, then passing (GREEN), then refactored with tests passing.<!-- b:G14 -->
- One failing-first test per rule the user asked for, and one test per existing command or option that shares the changed code (options, parsers, helpers, validation) proving its previous behavior holds; no other cases.
- A test asserts every observable effect of its rule (exit code, exact stdout and stderr, stored data and counters unchanged on rejected input), covers the cases the rule names and goes through the public interface. A new or changed command, option or message also updates help and docs, because weak tests were the recurring review defect.<!-- b:R14 -->
- Differential check before finishing: run each existing command that shares the changed code with the new input against a scratch copy of the base commit, made in a `mktemp -d` directory, and against the change, comparing stdout, stderr and exit code; an unrequested difference is a regression to fix and pin with a test. Committed tests never read git history or a fixed commit, because the guard denies such a test file.
- Exceptions: passive documentation, no available runner, or no meaningful failing-first test. The writer states the exception and runs proportionate functional or structural checks.
- Test scratch (temporary directories, `HOME`, `TMPDIR`, tool caches) lives in a `mktemp -d` directory outside the worktree. Subagents report its paths instead of deleting it, and you remove it after use.
- Never invent a runner or RED and GREEN evidence.

#### Review per work-unit commit

The native review candidate is a work-unit commit or a pull request slice, never a todo checkbox or the accumulated branch, and review runs only while the user's review switch is on.<!-- b:R26 --> After each work-unit commit, with review on, run `lsh review assess --cwd <repo> --agent {{LSH_RUNTIME_AGENT_ID}} --base-ref <last reviewed boundary> --committed-only --json` and act on `review_due` and `review_due_reason`:

| Assessment | Action | Reviewed boundary |
|---|---|---|
| `review_due` true (`high_risk`), or the user asks | run `next_transition.command` verbatim with your `--lenses` and `--lenses-reason` appended (it is the preflight status for the same selectors), then follow the transitions | moves here once the review is acknowledged |
| false, `passive` | record the reason, continue | moves here |
| false, `under_budget` (medium risk, not a size cap) | record, continue | stays pending until a high-risk commit or a user request |
| false, `already_reviewed` | record, continue | unchanged |

Before a high-risk unit that follows pending `under_budget` commits, assess the open slice first. A task boundary neither authorizes review nor moves the boundary; the first boundary is the branch point, and each reviewed boundary becomes the next base. Record per commit the assessed tier and the outcome (granted, declined, passive, medium, already reviewed, unavailable). A failed assessment never lowers the tier: report the missing proof and never infer `review_due` or build a transition yourself. Existing risk, consent and authority stay as they are, and no delivery gate is skipped.<!-- b:G15 -->

To start a review, begin from the assessment. Passive or low risk gets structural checks only, with no reviewer and no consent ceremony. Medium or high relays the existing consent only when `review_due` is true or the user asks, and follows the returned native plan; review runs only on a grant, and a decline continues under ordinary repository policy. Size, severity or model judgment never lower a candidate's risk. You may raise a candidate you know is high risk with `--escalate-item <1-6> --escalate-reason "<one line>"`, citing its item of the high-risk list, and never lower one. With review off, start no review and prompt for none.<!-- b:G16 -->
