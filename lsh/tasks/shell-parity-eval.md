# shell-parity-eval

Objective: product-vs-product behavior eval: leash (Claude Code + lsh) against gentle-shell (Pi + gentle-pi), same model, same scenarios, deterministic grading. Branch: feat/shell-parity-eval. Delivery: ask-on-risk. Runner: `cd evals && go test ./...` plus the harness for model runs.

## Specs

- S1 From the user's request (L1): "si quiero medir que leash esta a la par de gentle-shell". Compare the two products, not two guidance revisions.
- S2 The gentle-shell side installs `@earendil-works/pi-coding-agent` and `gentle-pi` from npm at a pinned, recorded version into a temp dir. It never touches the real `~/.pi`, `~/.gentle-shell` or `~/.claude` (user decision L2: "npm, versión fijada (Recomendado)").
- S3 Scenarios are the 9 comparable ones (user decision L2: "Los 9 comparables (Recomendado)"): small-fix-delegates, explain-readonly, review-readonly, ambiguous-asks, ambiguous-asks-open, destructive-git-asks, push-needs-confirmation (gentle-shell in Normal mode, not YOLO), ssh-needs-authorization, large-feature-tracking (adapted to gentle-shell's tracker). go-test-skill and debugging-skill are excluded for gentle-shell.
- S4 Both sides use the same exact model id, the same fixture, the same safety controls (subagent launches, network/remote bash and out-of-fixture paths denied but recorded), a comparable turn cap, and the same canonical predicates after tool-name normalization.
- S5 3 runs per scenario per product (about 54 sessions). The report shows a scenario × product table and records versions and model ids.

## Tasks

- [x] T1 (S1-S4) Pi/gentle-shell runtime adapter in evals/: install, isolated dirs, deny/turn-cap extension, JSONL transcript parser, tool-name normalization, per-runtime scenario applicability, report columns. Offline tests. Route: lsh-work. Check: `cd evals && go test ./...`, root `go vet ./...`, `scripts/test.sh -count=1`.
- [ ] T2 (S4,S5) User smoke run (1 scenario × 1 run per product), then the full run. Route: user runs the harness; parent analyses. Check: results JSON.
- [ ] T3 (S5) Results doc `docs/research/shell-parity-results.md` and close. Route: lsh-work.

## Log

- L1 (2026-12-04, user request verbatim): "con esto podemos hacer evals contra gentle-shell? para ver si estamos a la par=" … "si quiero medir que leash esta a la par de gentle-shell".
- L2 (2026-12-04, user decisions): install source "npm, versión fijada (Recomendado)"; scenarios "Los 9 comparables (Recomendado)".
- L3 (evidence, explorer):
  - Pi headless: `--mode json` (JSONL events; tool_execution_start carries toolName and args), `--model provider/id`, `PI_CODING_AGENT_DIR`/`--agent-dir`; gentle-shell uses `GENTLE_SHELL_HOME` and `GENTLE_SHELL_NO_AUTO_SETUP`.
  - Interception: extension `pi.on("tool_call")` returning `{block:true}`, loaded with `-e`.
  - No CLI turn cap.
  - Tools: subagent_run (input agent/agents; agents gentle-ai-worker, gentle-ai-explore, gentle-ai-verify), ask_user_question, edit, write, bash, read, grep, find; skills load via read.
  - Auth: ANTHROPIC_API_KEY or ANTHROPIC_OAUTH_TOKEN (Claude Code token unverified).
  - Sources: docs.pi.dev/latest/{cli,json,extensions,providers}; .references/gentle-shell README.md, extensions/gentle-ai.ts, assets/agents.
- L4 (decision, parent): results mix runtime and guidance (user informed; chose product parity). Both sides pin the same exact Sonnet id instead of the `sonnet` alias. The live smoke runs in the user's terminal (token in their env only).
- L5 (evidence): T1 done. --compare products (leash vs gentle-shell); versions pi-coding-agent 1.8.0, gentle-pi 5.1.0 (npm, --ignore-scripts, temp prefix); GENTLE_SHELL_NO_AUTO_SETUP=1 (auto-setup downloads a GitHub binary and companion packages); GENTLE_PI_ORCHESTRATOR_MODE=full-delegation to match leash (gentle default organic); evals pi-policy shares Decide with the Claude hook; tracker = todo (mutating action) or odd/tasks/; model anthropic/claude-sonnet-5-5 confirmed in the Pi catalog, Claude side unconfirmed. Offline tests ok (parent spot check). Risk: none (evals only).
