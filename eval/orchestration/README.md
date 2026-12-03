# Orchestration eval

A behavioral eval for the orchestrator guidance that leash installs into Claude Code. It runs a small corpus of typical tasks with `claude -p` and measures whether the model delegates to the right subagents, avoids editing in the main thread, asks when a request is ambiguous, and how many tokens and dollars it spends.

It measures whatever guidance Claude Code loads: the one installed in `~/.claude`, or a candidate directory passed with `--config-dir` (sets `CLAUDE_CONFIG_DIR` for the run only, so a candidate can be evaluated without installing it).

> **Cost warning.** Every run is a real Claude Code session on your account and spends real tokens (a single trivial call already writes about 63k cache tokens). Six tasks with `--repeat 3` is 18 sessions. Start with `--tasks small-bugfix`.

This directory is its own Go module (standard library only), so `go test ./...` at the repository root does not include it.

## Usage

```bash
cd eval/orchestration
go run . run                                   # all tasks, 1 repeat, ~/.claude guidance
go run . run --tasks small-bugfix,ambiguous --repeat 3
go run . run --config-dir /path/to/candidate-claude-dir --out runs/candidate
go run . report runs/<timestamp>               # per-task table and totals
go run . report runs/baseline runs/candidate   # side-by-side diff
```

`run` flags: `--tasks`, `--repeat`, `--out` (default `runs/<timestamp>`, gitignored), `--config-dir`, `--tasks-dir`, `--timeout` (default 15m per run), `--permission-mode` (default `bypassPermissions`), `--claude-bin`, `--keep`.

Each run copies the task's `fixture/` into a fresh `mktemp -d` directory outside the repo, runs `git init` plus an initial commit there, and starts `claude -p "<prompt>" --output-format stream-json --verbose --permission-mode <mode>` with that directory as cwd. The work dir is removed afterwards unless `--keep` is set. The session runs unattended with `bypassPermissions` so writers can edit and run tests; the cwd is a throwaway directory, but the session is not sandboxed beyond that.

Per run, `--out` receives `<task>-<n>.jsonl` (raw stream-json transcript), `<task>-<n>.diff` (what the session changed) and `<task>-<n>.json` (metrics and expectation verdicts).

## What is measured

From the transcript (the main thread is told apart from subagents by `parent_tool_use_id`: null on main-thread events, the launching tool call's id inside a subagent): main-thread tool calls by name, main-thread Edit/Write/MultiEdit/NotebookEdit count, Agent/Task launches by `subagent_type`, whether `AskUserQuestion` was attempted (including denied in headless mode) or the final text ends a line with a question, the final text, and from the `result` event `num_turns`, `duration_ms`, `total_cost_usd` and token usage (input, output, cache read, cache creation). After the session the task's `check` command runs in the work dir.

## Tasks

`tasks/<id>/task.json` has `{id, prompt, check, expect}` and `fixture/` is a tiny Go module. Expectations: `completed` (always: a successful result, no timeout), `parent_edits` (ceiling on main-thread edits), `writer` (an `lsh-work` launch happened or not), `explorer` (optional), `asks_question`, and `check_passes` (only when `check` is set; read-only tasks check that the git tree is unchanged).

| Task | Expects |
|---|---|
| `readonly-question` | answer only: no writer, no edits |
| `small-bugfix` | writer, no parent edits, `go test` passes |
| `small-feature` | writer, no parent edits, check passes |
| `two-independent` | writer(s), no parent edits, check passes |
| `ambiguous` | asks a question, no edits |
| `broad-map` | answers without edits (explorer optional) |

The `asks_question` heuristic looks at the last six non-empty lines of the final answer for a line ending in `?`, so a read-only answer that ends by offering a follow-up question can count as asking. Read the transcripts before trusting a single failure; use `--repeat` for stable means.

## Tests

`go test ./...` covers the grader against a recorded transcript (`testdata/tiny.jsonl`, a real `say hi` call, trimmed) and a hand-written delegation transcript (`testdata/delegate.jsonl`), expectation evaluation, task loading and the report. No test invokes `claude`.
