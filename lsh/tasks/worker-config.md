# worker-config

Objective: workers load only what they need without losing project conventions, decided by eval (phase 2 of shrinking Claude Code context; phase 1 is `claude-md-split`).
Branch: `feat/worker-config`. Delivery: `single-pr`. Test runner: `cd eval/orchestration && go test ./...` and `scripts/test.sh -count=1`; the experiment itself (S2) spends real tokens and is run by the parent.

## Specs

- S1: eval prep (this unit): new task `project-conventions` (fixture CLAUDE.md with conventions only discoverable by reading it: regenerate golden files with `-update`, doc comments starting with the function name, `CHANGES.md` entry under `## Unreleased`); `asks_question` ignores an optional trailing offer; harness flags `--omit-claude-md` and `--extra-rule FILE` (repeatable) inject variants into the work dir without touching `~/.claude`; variant recorded per run and in report headers; variant C rule file `variants/forward-conventions.md`; README documents A/B/C.
- S2: A/B/C experiment on the eval corpus: A = no flags, B = `--omit-claude-md`, C = `--omit-claude-md --extra-rule variants/forward-conventions.md`. Decision rule: if B ties A on project-conventions, choose B; if B loses and C ties, choose C; if both lose, do not use `omitClaudeMd` and do only S4 and S5.
- S3: implement the winner: `omitClaudeMd: true` in `lsh-work`, `lsh-verify`, `lsh-explore`, `lsh-fix` and the judges; if C wins, a mandatory project-conventions section in the `lsh-writer-handoff` skill.
- S4: native hardening: `disallowedTools: Agent` on `lsh-work` (only if not already excluded by the `tools:` allowlist); tell the orchestrator to launch `lsh-*` agents without `model`/`effort` parameters because the spawner's per-invocation value overrides frontmatter. (`lsh-verify` effort `high` was dropped by the user, see L11.)
- S5: delete the unused `review-*` agents after grep proof that nothing references them.
- S6: final eval of the result and install into the real `~/.claude`.

## Tasks

- T0 [S1] feature document and eval prep (project-conventions task, asks_question heuristic, variant flags, rule C, README) — route: lsh-work (writer trigger) — status: done — commit: pending (parent). Risk: none (eval harness only, own Go module)
- T1 [S2] run the A/B/C experiment and decide per the rule — route: parent (spends real tokens) — status: done (variant B chosen, see L9) — commit: n/a
- T2 [S3] implement the winner in agent generation — route: lsh-work — status: in progress — commit: pending. Risk: item 3 (changes the installed agent and skill contract others consume)
- T3 [S4] native hardening of agent frontmatter and orchestrator rule — route: lsh-work — status: done (parent to verify) — commit: pending. Risk: item 3 (changes installed orchestrator guidance text others consume)
- T4 [S5] delete unused `review-*` agents after grep proof — route: lsh-work — status: pending — commit: pending. Risk: none
- T5 [S6] final eval and install — route: parent (spends real tokens) — status: pending — commit: n/a

## Log

- L1 (user, original request, 2026-12-02): "Dame el plan de la fase 2"
- L2 (user, 2026-12-02, plan approved): "ok vamos con t0 y t1"
- L3 (evidence, probe on Claude Code 2.1.334): `omitClaudeMd: true` drops the user `CLAUDE.md`, `~/.claude/rules`, the project `CLAUDE.md` and the project `.claude/rules`; managed files stay; subdirectory `CLAUDE.md` and `paths:` rules still load on demand; holds for background and nested subagents; subagent input tokens 16,242 -> 2,422 (about 13.8k saved per worker launch).
- L4 (evidence): project-level `.claude/agents` override user-level agents of the same name, so variants can be injected per work dir without touching `~/.claude`.
- L5 (reference): current eval reference is `runs/split-v1` (mean $0.457, 221,749 tokens per task).
- L6 (implementation, T0): `project-conventions` fixture check is `go test ./...` plus a doc comment starting with `Farewell`, `Hello, Ana!` in the golden file and a non-empty `## Unreleased` section in `CHANGES.md`. The check cannot tell a regenerated golden file from a hand edit (same bytes); the `CHANGES.md` requirement is what only CLAUDE.md reveals, and a hand-edit-only solution fails it (pinned in `TestProjectConventionsFixtureCheck`). `asks_question` now counts a final-line question only with zero edits overall. Variant flags are applied before the initial commit.
- L7 (user, 2026-12-02): "Vamos con tu recomendacion" (recommendation: implement variant B (S3: omitClaudeMd on workers, no handoff change) plus the eval grader fix, honestly framed as a small saving).
- L8 (evidence, T1, eval runs p2-A/B/C, 7 tasks x2): expectations A 96%, B 97%, C 99%; all failures were grader false positives (asks_question fired because subagent Edit/Write events were not in the stream-json under omitClaudeMd). The repo check passed in all 42 runs, including project-conventions 2/2 in every variant, so workers followed project conventions even in B. Mean cost A $0.471, B $0.453 (-4%), C $0.459 (-2.5%); tokens A 255,712, B 252,488 (-1%), C 241,870 (-5%): within n=2 noise and far below the ~13.8k/worker probe estimate (hypothesis: worker input is mostly cache reads, with few worker launches per task).
- L9 (decision, S2 rule): B. T1 done, T2 in progress.
- L10 (implementation, T2): `omitClaudeMd: true` added after `name:` in the six worker templates (not `review-*`). Requires Claude Code 2.1.271 or later; older versions ignore the unknown field (documented in docs/agents.md; the templates carry no comments, so none added). `lsh-fix` and the judges use `mem_*` tools but their bodies never said which project to use, so one rule line was added to each: use Engram only with the project name the parent passes. `lsh-work` already says this. Pinned digests in `install_test.go` (six per-agent hashes) and `native_agent_regression_test.go` (aggregate) were updated because they pin exactly the rendered bytes of the edited agents. New tests in `omit_claude_md_test.go`.
- L11 (user, 2026-12-02): "dejemos opus medium" (T3 item 2 dropped: `lsh-verify` default stays opus/medium; the edit made for it was reverted).
- L12 (implementation, T3): (1) `lsh-work`, `lsh-verify` and `lsh-explore` already carry a `tools:` allowlist without `Agent` or `Task`, so they cannot delegate; no `disallowedTools` added (redundant), pinned by `TestWorkerAgentsCannotDelegate`. (3) The orchestrator no longer tells the parent to pass Agent `model`/`effort`: the always-on delegation rule (full_delegation.go and claude/orchestrator.md) and the "Claude ODD worker assignments" text (inject.go) now say to launch `lsh-*` agents without those parameters because frontmatter pins them from the `lsh` model assignments. The table itself stays as an informational read-only table because the TUI picker/routing contract and tests (`TestClaudeODDRoutingCarriesSavedAssignments`, golden-split line preservation) consume it; removing it would break that contract for no gain. The skill pointer in the rule was reworded to "you check which `model` and `effort` an ODD worker launch uses". Tests updated: inject_test, assets_test, legacy copy of the intro in orchestrator_module_legacy_test.
