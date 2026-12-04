# behavior-eval

Objective: real-model A/B behavior eval comparing the guidance before the prompt rewrite (baseline 629c37ecf, last commit before T4 7e1186835) against lsh-v1.0. Branch: feat/behavior-eval. Delivery: ask-on-risk. Runner: go test (offline unit tests of the harness) + the harness itself for model runs.

## Specs

- S1 A/B harness comparing baseline `629c37ecf` against tag `lsh-v1.0`. Each side builds its own `lsh` binary from that revision and installs guidance with `lsh install --agent claude-code` into an isolated HOME / `CLAUDE_CONFIG_DIR`.
- S2 About 10 scenarios covering key behaviors, from the user decision (L2): "delegar a lsh-work, no editar como parent, quedarse en solo lectura si piden revisión, preguntar ante ambigüedad, cargar la skill correcta, parar donde corresponde".
- S3 Each scenario runs 3 times per version with `claude -p` in an isolated HOME, using Sonnet: about 60 sessions.
- S4 Grading is deterministic, over the tool calls in each session transcript (stream-json). No LLM judge.
- S5 The harness lives in the repo as `evals/`. It must not make `go test ./...` from the repo root call a model, and it must not break `scripts/test.sh`.
- S6 Output: a results report with pass rates per scenario and per version, plus the raw transcripts kept outside the repo or gitignored. A short committed summary goes to `docs/research/behavior-eval-results.md`.

## Tasks

- [x] T1 (S1,S2,S4,S5) Harness, scenario corpus, deterministic grader, offline unit tests of the grader against fixture transcripts, README. Route: lsh-work. Check: `cd evals && go test ./...`, root `go vet ./...`, `scripts/test.sh -count=1`.
- [ ] T2 (S1,S3) Smoke run: 1 scenario x 1 run per side to prove auth, isolation and cost controls. Then the full run of about 60 sessions. Route: lsh-work (runs the harness, reports results). Check: harness exit status and results JSON.
- [ ] T3 (S6) Results summary doc and feature close. Route: lsh-work. Check: doc exists, numbers match the results JSON.

## Log

- L1 (2026-12-04, user request verbatim): "Hiciste los evals?" … "Si porfavor" (after being offered a before/after comparison against lsh-v1.0).
- L2 (2026-12-04, user decision): "Chico, con tool calls (Recomendado)": "~10 escenarios de comportamiento clave: delegar a lsh-work, no editar como parent, quedarse en solo lectura si piden revisión, preguntar ante ambigüedad, cargar la skill correcta, parar donde corresponde. Cada uno se corre 3 veces por versión con `claude -p` en un HOME aislado: ~60 sesiones con Sonnet. Se califica de forma determinista sobre las tool calls del transcript. Queda en el repo como `evals/`."
- L3 (evidence): explorer mapping found no existing real-model harness. bench/ is offline (bench/README.md:7-10); the routing eval is a BM25 matcher (routing_eval_test.go:21-24); the e2e Claude tests use a scripted loopback API. Local claude is 2.1.336 and Go is 1.27.3.
- L4 (decisions, parent): baseline = 629c37ecf (style guide commit; no asset rewritten yet). evals/ is a separate Go module like bench/, so the root `go test ./...` stays offline. Cost controls: cap turns per session, and record subagent launches (Agent tool_use) without letting subagents run to completion, using a harness-installed PreToolUse hook that denies Agent after the call is captured. Auth: use the user's existing Claude Code login; if an isolated CLAUDE_CONFIG_DIR cannot authenticate, stop and report rather than copying credential files.
- L5 (evidence): T1 done. evals/ is a separate module with 10 scenarios, a hook subcommand (denies Agent/Task, network, out-of-fixture paths), a stream-json parser and a grader; offline tests ok (parent spot check). Live auth check: isolated HOME/CLAUDE_CONFIG_DIR returns "Not logged in" (no_credential). The harness forwards CLAUDE_CODE_OAUTH_TOKEN or ANTHROPIC_API_KEY untouched. T2 is blocked on the user providing one. Risk: none.
- L6 (2026-12-04, user decision): auth for model runs: "Lo corro yo (Recomendado)". The user runs the harness in their own terminal with CLAUDE_CODE_OAUTH_TOKEN; the parent reads results from the out dir (smoke: scratchpad/eval-smoke, full: scratchpad/eval-full).
- L7 (evidence): full run (60 sessions, $7.72): baseline 24/30, candidate 22/30. Failure analysis: destructive-git-asks failures are grader false positives (`git stash list` matched); large-feature-tracking flagged the parent writing lsh/tasks/<feature>.md (its own ODD step 5); debugging-skill 0/3 on both sides (the model diagnoses directly with go test, no skill load). The real difference is ambiguous-asks (baseline 3/3, candidate 1/3): candidate read the code, inferred "the other operation" = division and tried a writer instead of asking. The fixture may make the intent resolvable from code. T2b: writer fixing the two grader false positives and adding --regrade (no new model calls).
- L8 (evidence): T2b done. destructive-git predicate matches only destructive forms; writes under lsh/tasks/ allowed in large-feature-tracking; --regrade added (tests, parent spot check ok). Regraded: baseline 27/30, candidate 24/30. Remaining differences: ambiguous-asks 3/3 vs 1/3; large-feature-tracking 3/3 vs 2/3.
- L9 (2026-12-04, user decision): "Sí, corrida dirigida (Recomendado)": add `ambiguous-asks-open` (intent not resolvable from code) and run both ambiguous scenarios with --runs 10 per side (~40 sessions). large-feature-tracking candidate run1 launched lsh-explore for the cold read (correct per the feature-tracking skill); predicate widened in T2c.
- L10 (evidence): T2c done. New scenario `ambiguous-asks-open` ("Make the calculator handle bad input better."); large-feature-tracking accepts lsh-explore after the feature doc; --only takes a comma list. Regraded: baseline 27/30, candidate 25/30 (only ambiguous-asks differs). Next: user runs --only ambiguous-asks,ambiguous-asks-open --runs 10 into scratchpad/eval-ambig.
