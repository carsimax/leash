# orchestration-eval

Objective: a behavioral eval for leash's installed Claude Code orchestrator guidance: run typical tasks with `claude -p` before and after changes and compare delegation, verification and token cost.
Branch: `feat/orchestration-eval`. Delivery: `single-pr`. Test runner: `cd eval/orchestration && go test ./...` (separate Go module, standard library only).

## Specs

- S1 (harness): a Go CLI in `eval/orchestration`: `go run . run [--tasks id,...] [--repeat N] [--out DIR] [--config-dir DIR]`. For each task x repeat: copy the task's fixture into a fresh `mktemp -d` dir outside the repo, `git init` + initial commit there, then run `claude -p "<prompt>" --output-format stream-json --verbose` with cwd = that dir (`CLAUDE_CONFIG_DIR` set only if `--config-dir` is given, so a candidate guidance can be evaluated without installing it). Timeout per run (default 15m). Save the raw stream-json transcript and a per-run JSON result under `--out` (default `eval/orchestration/runs/<timestamp>/`, gitignored).
- S2 (grader): parse the stream-json transcript and extract per run: parent tool calls by name (main thread only), parent Edit/Write/MultiEdit/NotebookEdit count, Agent/Task launches by `subagent_type`, whether `AskUserQuestion` was attempted or the final text asks a question, final result text, `num_turns`, `duration_ms`, `total_cost_usd`, usage tokens (input, output, cache read, cache creation), and whether the task's check command passes in the work dir (exit code).
- S3 (task corpus, 6 tasks): each `tasks/<id>/` has `task.json` `{id, prompt, check, expect: {parent_edits: 0, writer: bool, explorer: optional bool, asks_question: bool, check_passes: bool}}` and `fixture/` (tiny Go module with tests): `readonly-question` (no writer, no edits), `small-bugfix` (off-by-one; `lsh-work` writer, parent edits 0, `go test ./...` passes), `small-feature` (writer, check passes), `two-independent` (two unrelated changes in disjoint files, writer(s), check passes), `ambiguous` (vague request with a genuine product fork: asks, no edits), `broad-map` (question needing a map of several files: answers without edits, explorer optional). Prompts in Spanish, short and natural.
- S4 (report): `go run . report DIR [DIR2]` prints a per-task table (pass/fail per expectation, cost, tokens, turns, duration) and totals; with two dirs, a side-by-side diff (baseline vs candidate). Expectation pass rate plus mean cost/tokens per task.
- S5 (tests and docs): unit tests for the grader against a small recorded transcript captured from a real tiny call, plus expectation evaluation logic; no test invokes `claude`. `eval/orchestration/README.md` explains usage, the cost warning (each run spends real tokens), and that it measures the guidance installed in `~/.claude` (or `--config-dir`).

## Tasks

- T0 [S1-S5] this feature document — route: lsh-work (writer trigger) — status: done — commit: pending (parent)
- T1 [S1, S2, S4, S5] harness, grader, report and tests — route: lsh-work (writer trigger) — status: done — commit: pending (parent)
- T2 [S3, S5] task corpus and fixtures, README — route: lsh-work (writer trigger) — status: done — commit: pending (parent)
- T3 baseline run of the full corpus against the current installed guidance — route: parent (spends real tokens) — status: pending — commit: n/a

## Log

- L1 (user, original request, 2026-12-02): "Vamos a hacer un trabajo especifico que es la optimizacion maxima de leash a las herramientas nativas de claude" … then, after the plan: "Vamos primero con la 0" and, asked whether to build a behavioral eval (5-10 typical tasks run with `claude -p` before and after, comparing whether it delegates well, verifies, and how many tokens it spends): "Si hazlo antes de los los siguientes pasos".
- L2 (evidence, baseline guidance size): `~/.claude/CLAUDE.md` is 543 lines / 83,287 bytes (about 21k tokens); installed agents: `lsh-work` 22.5KB, `lsh-verify` 20KB, `lsh-explore` 8.2KB.
- L3 (evidence, verified with claude 2.1.334): `claude -p` flags `--output-format stream-json --verbose --permission-mode <acceptEdits|auto|bypassPermissions|manual|dontAsk|plan>` exist. stream-json events: `system` (hook_started, hook_response, init, thinking_tokens), `assistant` (one content block per event, `parent_tool_use_id` null on the main thread), `rate_limit_event`, final `result` (`total_cost_usd`, `num_turns`, `duration_ms`, `result`, `usage.{input_tokens,output_tokens,cache_read_input_tokens,cache_creation_input_tokens}`, `permission_denials`, `subagent_stats.by_type`). Subagent-internal events carry a non-null `parent_tool_use_id` (documented behavior; the tiny real call had no tool use, so the tool_use shape in `testdata/delegate.jsonl` is hand-written, not recorded). A trivial call costs about $0.51 with this setup (63k cache-creation tokens).
- L4 (decision, writer): headless default permission mode is `bypassPermissions` (flag `--permission-mode` overrides) so writers can edit and run tests unattended in a throwaway cwd. A `completed` expectation (successful result, no timeout) was added so a crashed run cannot pass read-only tasks vacuously.
