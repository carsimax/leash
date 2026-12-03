# rules-rewrite

Objective: rewrite the always-on guidance leash installs into `~/.claude` for current models (Opus/Sonnet/Haiku 5.5): fix contradictions, remove duplication, keep behavior; decided by eval (phase 3 of shrinking Claude Code context; phase 2 is `worker-config`).
Branch: `feat/rules-rewrite`. Delivery: `single-pr`. Test runner: `scripts/test.sh -count=1`; the final eval (S6) spends real tokens and is run by the parent.

## Specs

- S1: fix two contradictions. (a) The ~150k context backstop is described as "advisory guidance, not mechanically observed or enforced" in the installed `lsh-orchestrator.md` and `lsh-odd.md`, but `internal/oddsignal/backstop.go` measures transcript usage and emits a "Context backstop" notice. The text must describe the real behavior. (b) `lsh-engram.md` says "Before saying 'done', call `mem_session_summary`", which conflicts with the Engram MCP server instructions ("mem_session_summary — significant explicit closure or handoff; ordinary completion does not require it"). Align with the MCP.
- S2: remove the duplication between `lsh-orchestrator.md` and `lsh-odd.md` in both orchestrator modes (full-delegation and organic), with one owner per topic:
  - Authorized work continuity: orchestrator owns it; ODD step 7 becomes a pointer.
  - Task Size, Delegation Triggers, the Mapping/Verification triggers, Output budget, Long-session backstop: ODD owns them; the orchestrator keeps a one-line summary.
  - Delegated Verification Gate and the Delegation Rules table: orchestrator.
  - "Never edit a file yourself": orchestrator Core Role.
  - Skill pointers: one pointer per skill (`lsh-verification`, `lsh-writer-handoff`, `lsh-skill-discovery` are currently pointed to 2-3 times each).
  - No behavior may be lost: every rule that exists today must still be stated once.
- S3: shrink the CodeGraph block (rule + 6 agents) to a short pointer.
- S4: drop from `lsh-engram.md` what the Engram MCP instructions already inject; keep the project-resolution cascade verbatim.
- S5: tone for 5.5 models (drop MANDATORY/CAPS emphasis; update tests that pin it).
- S6: final eval against `eval/orchestration` `runs/p2-final`, install, measure bytes and tokens. Decision rule: a task that lowers eval quality is reverted.

## Tasks

- T1 [S1] fix the backstop and Engram contradictions in the sources — route: lsh-work — status: in progress. Risk: item 3 (changes installed guidance text others consume)
- T2 [S2] remove orchestrator/ODD duplication, one owner per topic — route: lsh-work — status: done (parent to commit)
- T3a [S2, organic-mode dedup] apply the T2 one-owner-per-topic deduplication to the organic render — route: lsh-work — status: done (parent to commit)
- T3b [S3, CodeGraph block] shrink the CodeGraph block to a pointer — route: lsh-work — status: in progress (parallel unit)
- T4 [S4] trim `lsh-engram.md` to what the MCP does not inject — route: lsh-work — status: pending (not yet authorized)
- T5 [S5] tone for 5.5 models — route: lsh-work — status: pending (not yet authorized)
- T6 [S6] final eval, install, measure — route: parent (spends real tokens) — status: pending

## Log

- L1 (user, original request, 2026-12-03): "Ok vamos con ello" (start phase 3 research and plan).
- L2 (evidence, audit): always-on ~41 KB (~10k tokens): lsh-orchestrator 17 KB, lsh-odd 15.5 KB, codegraph ~4 KB, engram ~2 KB, safety ~0.9 KB, commits 0.1 KB. The audit estimates a 30-35% reduction. Keep the Co-Authored-By rule (user preference), the Engram resolution cascade, the remote-auth block and the hook texts.
- L3 (user, 2026-12-03): "Vamos con t1 y t2" (T1 and T2 authorized; T3-T5 not yet).
- L4 (implementation, T1, 2026-12-03): backstop text now describes the hook notice in `orchestrator.md`, `lsh-orchestrator-sections.md`, `full_delegation.go` and `routing.go` (pinned tests and routing/golden baselines regenerated). `mem_session_summary` wording aligned with the MCP in the slim protocol and, because `protocolFor` falls back to the full protocol for Claude Code when the Engram version is unknown or below 1.4.0, in the full protocol too (its "SESSION CLOSE PROTOCOL (mandatory)" heading is kept for T5). `ContextBackstopIsAdvisory` stays true (the notice is advisory).
- L5 (implementation, T2, 2026-12-03): one owner per topic in the Claude full-delegation render. `lsh-odd.md` owns Task Size, the Delegation Triggers (evidence budget, mapping, write, verification), output budget and context backstop; `lsh-orchestrator.md` keeps the Delegation Rules table, the Delegated Verification Gate, Core Role ("never edit a file yourself") and continuity, plus a one-paragraph summary pointing at the routing block. ODD step 7 points at the orchestrator's continuity instead of repeating it. The Safety "Parallel writers" bullet, most of Cost and Context Balance, the Ladder preamble and the duplicate Gate bullet are gone. Skill pointers merged in `claude_global_delivery.go` (`foldedFragments`): `lsh-verification`, `lsh-writer-handoff` and `lsh-skill-discovery` are each named once with the union of the old triggers. Organic (non-full) text and the shared asset sources are unchanged, so the pinned asset tests and baselines did not move. Bytes (isolated HOME, rules only), before T2 (HEAD 377f4ff07) to after: lsh-orchestrator.md 17326 to 13960 (-3366); lsh-odd.md 15622 to 14885 (-737).
- L6 (user, 2026-12-03): "Seria arreglar en ambos modos contemplalo para las tareas de t3" (the S2 deduplication must hold in both orchestrator modes; T3 is split into T3a for the organic mode and T3b for the CodeGraph block).
- L7 (implementation, T3a, 2026-12-03): the organic render now has the same single owners as full delegation, with one shared source. `orchestrator.md` and `lsh-orchestrator-sections.md` lost the six-rule Delegation Triggers (replaced by the one-paragraph pointer that full delegation also carries), the Ladder's mapping, output-budget and backstop paragraphs, three of four Cost and Context Balance bullets, the Safety "Parallel writers" bullet, the Verification Gate "Exploration stays" bullet and the Mental Model "Delegation follows named reasons" line. `routing.go`: ODD step 7 carries the continuity pointer (`closeContinuity`) instead of the continue rule, Task Size no longer repeats the budget numbers, the Delegated direct bullet is one line, the per-action bullet lives only in the orchestrator, and the Mapping trigger gained "then re-evaluate task size". `full_delegation.go` dropped the eight edits whose anchors no longer exist. Tests that pinned the duplicated organic text now pin the single owner (`TestOrchestratorsCarryEvidenceBudgetOnlyAsAPointer`, `TestClaudeGlobalDeliveryDeduplicatesOrchestratorAndODD` over both modes, continuity tests read the routing block together with the orchestrator that owns it). Bytes (isolated HOME, organic mode, rules only), before (HEAD 02fb3dc28) to after: lsh-orchestrator.md 19803 to 14844 (-4959); lsh-odd.md 17222 to 16644 (-578). Full delegation moved too: lsh-odd.md 14885 to 14807 (-78), lsh-orchestrator.md 13960 unchanged.
