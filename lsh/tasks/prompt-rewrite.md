# prompt-rewrite

Objective: clean-room rewrite of every installed prompt asset (agents, skills, guidance, shared contracts) from researched Claude prompting practice, so those assets carry leash's own license; Go code keeps the upstream MIT notice plus a leash copyright line.
Branch: `feat/prompt-rewrite`. Delivery: `ask-on-risk` (forecast well above 400 lines; chain strategy asked only at publish time). Test runner: `scripts/test.sh -count=1`, `go vet ./...`, `go test ./internal/components -update` for goldens.

## Specs

- S1. Research: "hacer investigación profunda con opus sobre técnicas efectivas de prompting efectivos para claude, que recomienda la misma anthorpic y los gurus de la ia". Run on Opus. Output: a sourced research report in the repo (`docs/research/claude-prompting.md`), every recommendation linked to its source, Anthropic official guidance separated from community/expert guidance.
- S2. Functional preservation: "para poder no degradar la funciónnalidad si no también poderla reforzar". Before any rewrite, an inventory (`docs/research/prompt-inventory.md`) lists every installed prompt asset, the behaviors and contracts it encodes, and every test, golden file or Go code path that depends on its text. Each rewrite must keep every inventoried behavior (or record an explicit, user-approved change) and existing tests must pass.
- S3. Own license: "Rescribir los agentes,skill y lo necesario para tener nuestra propia licencia y no tener la licencia porteada de gentle ai". Scope chosen by the user (L2): rewrite the prompt assets from scratch; those assets go under leash's own license; Go code keeps the upstream MIT notice and gains a leash copyright line.
  - Assumption: "from scratch" is done clean-room: writers work from the S2 behavior inventory and the S4 style guide, not by editing the upstream text.
  - Open (user decision, needed before the license task): which license the rewritten assets use.
  - Go scope (L4): Go-embedded prompt text is in scope (`internal/components/agentguidance/routing.go`, `full_delegation.go`, `claude_global_delivery.go`, `orchestrator_modules.go`, `communitytool/codegraph_guidance.go`, `reviewassets/*.go`, `oddsignal/*.go` hook notices). The full-delegation text is authored directly as the source and the organic→full projection with its sentence anchors is removed.
- S4. Authoring standard: a leash prompt style guide derived from S1 (`docs/research/prompt-style-guide.md`) that every rewrite task follows.
- S5. Multi-phase: "esto seria un trabajo de varias fases". Rewrite tasks are grouped by asset family and committed as separate work units.

## Tasks

- [x] T1 (S1) Research report. Route: 2 parallel Opus `general-purpose` read-only researchers (official Anthropic / community experts) → `lsh-work` writes the report. Check: report exists, every claim cited.
- [ ] T2 (S2) Prompt inventory, including Go-embedded guidance strings and text-pinning tests/goldens. Route: Opus `general-purpose` read-only mapper → `lsh-work` writes. Parallel with T1 (disjoint outputs). Check: every file under `internal/assets/**/*.md` plus Go-generated guidance appears.
- [ ] T3 (S4) Style guide from T1. Route: `lsh-work`. Check: each rule cites a T1 finding.
- [ ] T4..Tn (S2, S3, S5) Rewrite by family: claude agents (6), `skills/_shared` (9), claude/generic guidance and orchestrator rules, skills. Planned after T2/T3; cold read and plan check run before the first rewrite writer. Check: `scripts/test.sh -count=1`, `go vet ./...`, goldens regenerated and reviewed, `lsh install --dry-run`.
- [ ] Tlic (S3) License files: leash copyright added to `LICENSE`, license for rewritten assets. Blocked on the S3 open decision.
- [ ] Teval (S2) Before/after behavior comparison on the existing bench/orchestration eval. Planned after T2.

## Log

- L1 (2026-12-03, user): "- [ ] Rescribir los agentes,skill y lo necesario para tener nuestra propia licencia y no tener la licencia porteada de gentle ai, para eso debemos hacer investigación profunda con opus sobre técnicas efectivas de prompting efectivos para claude, que recomienda la misma anthorpic y los gurus de la ia para poder no degradar la funciónnalidad si no también poderla reforzar. esto seria un trabajo de varias fases"
- L2 (2026-12-03, user decision): upstream LICENSE is MIT "Copyright (c) 2025 Gentleman Programming" and covers the Go code too. Asked what "own license" means; user chose "Prompts propios (Recomendado)": rewrite the 48 prompt assets (~37.5k words in `internal/assets`), assets under the user's license, Go code keeps upstream MIT notice plus the user's copyright.
- L3 (decision): `lsh-explore` is pinned to haiku; the user asked for Opus, so research/mapping use `general-purpose` agents (inherit Opus 5.5), read-only by instruction. Edge probe: no input-shape edges apply to research tasks; revisit for rewrite specs. Cold read and plan check deferred to before the first rewrite writer (T4), since T1-T3 only produce docs.
- L4 (2026-12-03, user decision): inventory found much of the always-on prompt is Go string literals and Go rewrites markdown by exact-sentence anchors. User chose "Incluir y simplificar (Recomendado)": rewrite Go-embedded text too, author full-delegation text directly, remove the organic→full projection and anchors.
- L5 (evidence): T1 research (official 24 sources, community ~40 sources) and T2 inventory summary are complete; raw outputs held in session scratchpad `prompt-rewrite/` (research-official.md, research-community.md, inventory-summary.md); per-asset checklists being reconstructed by the mapper. Clean-room rule: writers must not read `.references/gentle-ai/` (gitignored upstream checkout) nor the old asset text. Key research direction: drop emphasis/absolutes, standing delegate/verify orders, continuation pressure; short always-on core, procedures in skills, guarantees in hooks.
