# session-diagnose

Objective: phase 7 of porting ideas from `.references/` (agent-skills, superpowers, gsd-core): a skill to diagnose a Claude Code session from its transcript files.
Branch: `feat/session-diagnose`. Delivery: `ask-on-risk`. Test runner: `scripts/test.sh -count=1`; focused `go test ./internal/assets/... ./internal/catalog/... ./internal/components/... ./internal/model/... -count=1`.

## Specs

- S1 (N5, approved as presented). User approved, verbatim proposal: "N5, una skill `lsh-diagnose` que lee las transcripciones `.jsonl` de una sesión y encuentra dónde se fue el contexto, en qué herramientas se trabó o cuándo se repitió el mismo error." Source (MIT, rewrite, never copy verbatim): superpowers `skills/diagnosing-superpowers/` (SKILL.md, `references/context-safety.md`, `references/redaction-policy.md`, `prompts/`). Leash shape (parent decisions):
  - New embedded skill `internal/assets/skills/lsh-diagnose/SKILL.md`, read-only, installed by default in the same preset as `lsh-debugging` (registered like it: `internal/model/types.go`, `internal/catalog/skills.go`, `internal/components/skills/presets.go`, golden `testdata/golden/skills-presets.json`, skill count in `internal/assets/assets_test.go`, `docs/components.md`), plus its routing case file `internal/components/agentguidance/testdata/routing/lsh-diagnose.json` (every installed skill needs one; regenerate only with `-run '^TestSkillRouting' -update`).
  - Inputs: Claude Code transcripts under `~/.claude/projects/<project-slug>/<session-id>.jsonl` (subagent transcripts next to them), the leash odd-signal state `~/.lsh/odd-signal/<session>.json` and the context bridge `~/.lsh/context/<session>.json` when present.
  - Context safety: the parent never reads a transcript whole; bounded `jq`/`grep` queries, or one read-only `lsh-explore` returning a ≤ 2k-token summary with line evidence.
  - What it finds, each with the recipe that shows it: context growth per assistant turn from `message.usage` (input + cache creation + cache read) and the turns or tool results that added the most; tool calls that failed or were denied (tool_result `is_error`, hook deny/ask reasons) and the same call repeated; the same error text repeated across turns; writer relaunches with the same prompt; compactions and context notices (backstop, tier WARNING/CRITICAL).
  - Output: a short report (symptom, evidence as file:line or turn index, likely cause, the leash knob or habit that addresses it) and nothing written to the repository or the transcripts.
  - Redaction: before quoting transcript text into a report meant for others, strip secrets, tokens, emails and home paths.
- S2 (docs). `docs/components.md` lists the skill; the skill `description:` carries a `Trigger:` line in the repository's style.

## Tasks

- T1 [S1, S2] `lsh-diagnose` skill, registration, routing cases and docs — route: lsh-work (writer trigger) — status: done — commit: ad2a08bcb — RED: skill count 13→14, undefined model.SkillDiagnose, routing case for uninstalled skill; GREEN focused + routing eval; six jq recipes run against this session's transcript (exact-prompt relaunch found none here). Risk: none (new read-only skill, additive)

## Log

- L1 (2026-12-03, user, verbatim, original request of the porting effort): "Hola vamos con la sigueinte fase de este proyecto lo que quiero es lo siguiente, que clonemos en references.https://github.com/addyosmani/agent-skills, https://github.com/obra/superpowers y https://github.com/open-gsd/gsd-core para hacer una analisis a profundidad con opus para ver que nos sirve de ellos para portear, lo veriamos como: - Cosas que complementan a lo que ya tenemos - Agregados nuevos que mejoras nuestro sistema"
- L2 (2026-12-03): phase 6 merged and installed; proposed phase 7 = N5.
- L3 (2026-12-03, user, verbatim): "Si vamos" (to "¿Arranco con N5?")
- L4 (parent): plan check: S1 and S2 both linked to T1; T1's runnable checks are the focused tests plus the routing eval; single writer, no parallel units.
- L5 (2026-12-03): all tasks done. Seam check: `go vet ./...` clean, `scripts/test.sh -count=1` exit 0. Advisory: the skill wording was not run through the 5-run subagent wording test.
