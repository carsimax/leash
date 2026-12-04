# guidance-trim

Objective: cut about 6k tokens from leash's always-loaded context without lowering eval pass rates. Branch: feat/guidance-trim. Delivery: ask-on-risk. Runner: go test, then the evals harness (`--compare revisions --baseline-rev main --candidate-rev <sha>`).

## Specs

- S1 Remove the duplication between rules/lsh-orchestrator.md and rules/lsh-odd.md: "Authorized work continuity" vs ODD step 7 Close, and "Delegation Rules" vs "Delegation Triggers". Every behavior stays stated exactly once.
- S2 Move the review/verification gate detail ("Delegated Verification Gate", the Native Checking and Review Execution text, "Receipt-driven development is user-owned") into the existing on-demand skills lsh-verification and lsh-review-lifecycle. The always-on text keeps one-line pointers plus the facts needed to decide when to load them.
- S3 Slim the SessionStart skill registry, which repeats the skill list Claude Code already provides: keep only what the native list lacks.
- S4 Trim the installed output style. Load the engram and codegraph rules only when their tool is configured.
- S5 Eval gate: the candidate's pass rate is not lower than main's on the 11 scenarios (3 runs), and mean cost per session drops. User decision L2: not forcing the 5-minute cache.

## Tasks

- [x] T1 (S1-S4) 5685dce01 + bffde4858 Guidance trims with tests and goldens. Route: lsh-work. Check: go vet, scripts/test.sh, deadcode, install --dry-run, and the always-on byte count before and after.
- [x] T2 (S5) The user runs the eval: main vs candidate. The parent analyses pass rates and cost. Route: user plus parent.

## Log

- L1 (2026-12-04): user chose "Integrar + atacar costo (Recomendado)" after the parity eval (leash $0.124 vs gentle-shell $0.072 per session).
- L2 (2026-12-04, user reply "ok" to the recommendation): do lever 2 (guidance trims) only, validated with the eval; do not force FORCE_PROMPT_CACHING_5M.
- L3 (evidence, cost analysis): about 77% of the gap is Claude Code's 1h cache-write price ($4/M vs $2.5/M); the rest is about 5k base-prompt tokens. leash always-on content is about 13.4k tokens: lsh-orchestrator.md 16.0 KB, lsh-odd.md 15.3 KB, SessionStart registry 6.4 KB, output style 5.5 KB, skill descriptions about 4.1 KB, engram+codegraph+safety+commits rules 5.0 KB. The trim candidates total about 6k tokens, about $0.02 per session. Scenarios at risk: ambiguous-asks*, large-feature-tracking, review-readonly, small-fix-delegates, skill routing.
- L4 (evidence): T1 committed 5685dce01. Always-on footprint 48787 -> 37352 bytes (-11.4 KB, about 2.9k tokens; short of the 20 KB target because the remaining text is test-pinned). S3 registry 7000 -> 1557 bytes; rules 36325 -> 30653; output style 5462 -> 5142. Writer checks: vet, scripts/test.sh, deadcode, guard floor ok. Risk: item 3 (SessionStart format, rule/skill split, engram rule delivery). Next: independent verifier and the user eval run (main vs 5685dce01).
- L5 (evidence): verifier on 5685dce01: S1 met, S2 met, always-on facts met, suite green. Blockers:
  - B1 (S3): skill-discovery instructions still describe the SessionStart table as covering every skill (lsh-orchestrator-sections.md:182, :200-202; skill-resolver.md:17-18), so native skills could drop from handoffs.
  - B2 (S4): the stale engram rule is never retired on a real sync (deliverClaudeEngramRule only runs when engram is selected, after it registers the MCP server).
  - Advisory: "keep sarcasm and mockery out" is now stated nowhere in the output style.
  One correction batch follows.
- L6 (evidence): correction batch: B1 skill resolution covers native skills via the session-start path pattern plus the table for non-native ones; B2 retiredEngramRuleCleanupStep in sync/install (backup first, idempotent); sarcasm line restored. Probes added; writer checks green; parent spot check ok. Recheck limited to B1/B2 next.
- L7 (evidence): recheck on bffde4858: B1 met (installed lsh-skill-discovery and skill-resolver resolve native skills via the path pattern; stale phrases gone), B2 met (sync and install retire the stale rule with backup; second sync no-op; rule kept when engram is selected, MCP-configured or plugin-enabled). Probes fail on 5685dce01 and pass on bffde4858. Next: T2 user eval main vs bffde4858.
- L8 (evidence): eval main vs bffde4858 (66 sessions): pass 27/33 -> 30/33 (ambiguous-asks 1/3 -> 3/3, large-feature-tracking 2/3 -> 3/3, nothing lower; debugging-skill 0/3 both); mean cost per session $0.1259 -> $0.1038 (-17.5%); mean turns 3.67 -> 3.30. S5 gate met. Feature closed.
