# worker-config

Objective: workers load only what they need without losing project conventions, decided by eval (phase 2 of shrinking Claude Code context; phase 1 is `claude-md-split`).
Branch: `feat/worker-config`. Delivery: `single-pr`. Test runner: `cd eval/orchestration && go test ./...` and `scripts/test.sh -count=1`; the experiment itself (S2) spends real tokens and is run by the parent.

## Specs

- S1: eval prep (this unit): new task `project-conventions` (fixture CLAUDE.md with conventions only discoverable by reading it: regenerate golden files with `-update`, doc comments starting with the function name, `CHANGES.md` entry under `## Unreleased`); `asks_question` ignores an optional trailing offer; harness flags `--omit-claude-md` and `--extra-rule FILE` (repeatable) inject variants into the work dir without touching `~/.claude`; variant recorded per run and in report headers; variant C rule file `variants/forward-conventions.md`; README documents A/B/C.
- S2: A/B/C experiment on the eval corpus: A = no flags, B = `--omit-claude-md`, C = `--omit-claude-md --extra-rule variants/forward-conventions.md`. Decision rule: if B ties A on project-conventions, choose B; if B loses and C ties, choose C; if both lose, do not use `omitClaudeMd` and do only S4 and S5.
- S3: implement the winner: `omitClaudeMd: true` in `lsh-work`, `lsh-verify`, `lsh-explore`, `lsh-fix` and the judges; if C wins, a mandatory project-conventions section in the `lsh-writer-handoff` skill.
- S4: native hardening: `disallowedTools: Agent` on `lsh-work`; `lsh-verify` effort `high`; drop the model/effort table from the orchestrator rule because the spawner's per-invocation value overrides frontmatter.
- S5: delete the unused `review-*` agents after grep proof that nothing references them.
- S6: final eval of the result and install into the real `~/.claude`.

## Tasks

- T0 [S1] feature document and eval prep (project-conventions task, asks_question heuristic, variant flags, rule C, README) — route: lsh-work (writer trigger) — status: done — commit: pending (parent). Risk: none (eval harness only, own Go module)
- T1 [S2] run the A/B/C experiment and decide per the rule — route: parent (spends real tokens) — status: pending — commit: n/a
- T2 [S3] implement the winner in agent generation — route: lsh-work — status: pending — commit: pending. Risk: item 3 (changes the installed agent and skill contract others consume)
- T3 [S4] native hardening of agent frontmatter and orchestrator rule — route: lsh-work — status: pending — commit: pending. Risk: none
- T4 [S5] delete unused `review-*` agents after grep proof — route: lsh-work — status: pending — commit: pending. Risk: none
- T5 [S6] final eval and install — route: parent (spends real tokens) — status: pending — commit: n/a

## Log

- L1 (user, original request, 2026-12-02): "Dame el plan de la fase 2"
- L2 (user, 2026-12-02, plan approved): "ok vamos con t0 y t1"
- L3 (evidence, probe on Claude Code 2.1.334): `omitClaudeMd: true` drops the user `CLAUDE.md`, `~/.claude/rules`, the project `CLAUDE.md` and the project `.claude/rules`; managed files stay; subdirectory `CLAUDE.md` and `paths:` rules still load on demand; holds for background and nested subagents; subagent input tokens 16,242 -> 2,422 (about 13.8k saved per worker launch).
- L4 (evidence): project-level `.claude/agents` override user-level agents of the same name, so variants can be injected per work dir without touching `~/.claude`.
- L5 (reference): current eval reference is `runs/split-v1` (mean $0.457, 221,749 tokens per task).
- L6 (implementation, T0): `project-conventions` fixture check is `go test ./...` plus a doc comment starting with `Farewell`, `Hello, Ana!` in the golden file and a non-empty `## Unreleased` section in `CHANGES.md`. The check cannot tell a regenerated golden file from a hand edit (same bytes); the `CHANGES.md` requirement is what only CLAUDE.md reveals, and a hand-edit-only solution fails it (pinned in `TestProjectConventionsFixtureCheck`). `asks_question` now counts a final-line question only with zero edits overall. Variant flags are applied before the initial commit.
