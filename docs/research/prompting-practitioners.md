# Prompting and Agent-Harness Techniques for Claude: What Practitioners and Independent Evidence Say (2025-2026)

Scope: practitioner writing, independent studies and reproducible experiments on prompting Claude and Claude Code, with emphasis on measured results over opinion. Anthropic's official documentation is covered by a separate report. Vendor material appears here only where practitioners respond to it or where it is the only published evidence on a point; it is labeled "vendor".

Evidence tags:

- **strong**: peer-reviewed or preprint study with controls, or several independent measurements that agree.
- **moderate**: one controlled experiment, or a vendor/practitioner measurement with a stated method, or broad practitioner agreement backed by a mechanism.
- **weak**: expert opinion, anecdote, or a measurement with no published method.

"Unverified" marks a claim that I saw only in secondary coverage or could not check against the primary source.

---

## 1. Executive summary

| # | Technique | Evidence |
|---|---|---|
| 1 | **Give the agent a way to verify its own work** (tests, build, browser, a command that proves the outcome). Every practitioner source treats this as the single biggest lever. | moderate |
| 2 | **Keep always-loaded context (CLAUDE.md, rules, system prompt) minimal and limited to what the model cannot infer from the repository.** Generated or overview-heavy context files do not raise success rates and add over 20% cost. | strong |
| 3 | **Fewer instructions are followed better.** Instruction adherence falls as the number of simultaneous instructions rises; earlier instructions are favored at moderate densities; omission is the dominant failure. | strong |
| 4 | **Context length alone degrades performance**, even with perfect retrieval and no distractors. Treat every token in a long-lived prompt as a cost. | strong |
| 5 | **Remove instructions that compensate for older models.** The newest Claude models over-react to emphatic language (CAPS, CRITICAL, MUST) and to repeated "double-check" orders. Plain statements work. | moderate (vendor + practitioners agree; few public measurements) |
| 6 | **Skills help when curated, focused and short; they hurt when comprehensive or model-written.** Curated skills: +16 pp; self-generated: about -1 pp; "comprehensive" skills: -3 pp. | strong (one large benchmark) |
| 7 | **Skill activation is unreliable; measure it.** Without help, Claude invokes a relevant skill roughly 50% of the time in several independent tests; passive context (an index in AGENTS.md) beat skills 100% vs 79% in one vendor eval. | moderate |
| 8 | **Use subagents for read-heavy, token-heavy work and for clean-context review; keep writes single-threaded or strictly partitioned.** | moderate |
| 9 | **A delegation brief must carry objective, output format, tool/source guidance, boundaries, and the decisions already made.** Vague briefs cause duplicated work and conflicting implicit decisions. | moderate |
| 10 | **Explain the reason behind a rule, and pair every prohibition with the alternative.** Bare negations are less reliable than positive instructions and can backfire under distraction. | moderate |
| 11 | **Prefer plain judgment-level guidance plus one targeted example over long rule lists or many examples.** Examples anchor behavior; long mixed Do/Don't lists conflict. | moderate |
| 12 | **Make deterministic things deterministic**: formatting, linting, blocking commits on failing tests belong in hooks/scripts, not prompts. | moderate |
| 13 | **Compact intentionally**: research, plan, implement, writing structured artifacts between phases, keeping working context well under the limit. | weak-moderate |
| 14 | **Change prompts with an eval loop**: error analysis on real traces, binary pass/fail checks, a fixed regression set, A/B with and without the change, several runs per case. | strong (as method) |
| 15 | **Personas ("you are an expert") and "think step by step" add little on current models**; spend the tokens on task framing, inputs and checks. | moderate |

---

## 2. Findings by topic

### 2.1 Writing system and agent prompts for coding agents

**F2.1.1 Short base prompts are viable for frontier coding models.** Mario Zechner's pi agent ships a system prompt plus tool definitions "below 1000 tokens", arguing that frontier models are RL-trained to understand the coding-agent role, so "there does not appear to be a need for 10,000 tokens of system prompt". He ran it on Terminal-Bench 2.0 with Claude Opus 4.5 and reports it competitive, and cites the Terminal-Bench team's minimal Terminus 2 agent as "holding its own" against heavier harnesses (scores were only in images; I could not extract numbers). Armin Ronacher calls pi his preferred open-source agent.
- Evidence: moderate (benchmark run with five trials per task, numbers not extractable).
- Source: https://www.mariozechner.at/posts/2025-11-30-pi-coding-agent/ ; https://lucumr.pocoo.org/2025/12/22/a-year-of-vibes/

**F2.1.2 Anthropic itself cut most of Claude Code's system prompt for the newest models.** Anthropic reports removing "over 80% of Claude Code's system prompt for models like Claude Opus 5 and Claude Fable 5 with no measurable loss on our coding evaluations". Examples: a strict comment policy ("default to writing no comments. Never write multi-paragraph docstrings...") became "Write code that reads like the surrounding code: match its comment density, naming, and idiom"; a ~9,100-character TodoWrite description became one sentence plus a status enum and one rule. Their diagnosis: rules were "overconstraining Claude Code, both through our system prompt and in our CLAUDE.md files and skills", producing conflicting messages in a single request.
- Evidence: moderate (vendor, internal evals, method not published). Critics note no diff, eval set or scores were released, and a developer capture reported in secondary coverage disputes the size and timing of the cut (unverified).
- Sources: https://claude.dev/blog/the-new-rules-of-context-engineering-for-claude-5-generation-models/ ; critique: https://futurumgroup.com/insights/anthropics-80-prompt-cut-shows-ai-creating-its-own-technical-debt/

**F2.1.3 Structure prompts as decision procedures, not mixed Do/Don't lists.** MinusX's reverse-engineering of Claude Code (logging every request) recommends: identify the most important task, write out each decision point (flowchart-style), and pair heuristics with worked examples. In prompts several thousand tokens long, mixed lists of dos and don'ts "tend to conflict, making the model fragile and hard to extend". Tone/style and proactiveness get their own sections.
- Evidence: weak-moderate (analysis of a successful production prompt, no ablation).
- Source: https://minusx.ai/blog/decoding-claude-code

**F2.1.4 Assemble prompts conditionally.** Drew Breunig's 2026 analysis of how Claude Code builds its system prompt shows dozens of modules gated on features present (agent tool, skills, memory, non-interactive mode), concrete thresholds ("3+ file edits" triggers independent verification), and a cache boundary separating stable from dynamic content. Lessons: only show rules that apply to the session; use concrete thresholds; tell the model to write down important tool-result facts because originals may be cleared.
- Evidence: weak (descriptive).
- Source: https://www.dbreunig.com/2026/04/04/how-claude-code-builds-a-system-prompt.html

**F2.1.5 Write for a smart reader with zero context; say where information comes from.** Thorsten Ball (Amp): for every prompt, ask where the model will get what it needs (training data, context window, or codebase). Imagine a skilled engineer handed a note with no background; state constraints the model cannot infer; point to a reference implementation as the "gold standard"; gather context first, then make the request. Recurring how-to knowledge goes into AGENTS.md so prompts stay short. He uses "one or two skills", no MCP servers, no custom slash commands, and calls his approach "boring".
- Evidence: weak (experienced practitioner, no measurements).
- Source: https://thorstenball.com/talks/how-i-prompt/

**F2.1.6 Tools and their error messages are part of the prompt.** Ronacher: make tools fast and forgiving; "Tools must clearly inform agents of misuse or errors to ensure forward progress"; log to files the agent can read; give the agent verbosity knobs. Anthropic's multi-agent team (vendor) reports a rewritten tool description cut task completion time by 40%. Jason Liu: tool outputs act as prompts; return metadata ("peripheral vision") rather than raw dumps.
- Evidence: moderate (one vendor measurement plus consistent practitioner experience).
- Sources: https://lucumr.pocoo.org/2025/6/12/agentic-coding.md ; https://www.anthropic.com/engineering/multi-agent-research-system ; https://jxnl.co/writing/2025/08/28/context-engineering-index/

**F2.1.7 Personas and generic meta-instructions add little.** Wharton GAIL Prompting Science Report 4 (Meincke, Mollick et al.): across six models and ~200-300 graduate-level questions, expert personas gave no consistent accuracy gain; low-knowledge personas lowered accuracy in four of six models; mismatched roles sometimes caused refusals (more than 10 of 25 attempts in some cases). Report 2 found explicit chain-of-thought prompting adds negligible benefit for reasoning models while increasing latency. Practitioner guides for Opus 5.5 recommend removing "think carefully", "make no mistakes", "you are an expert programmer" (the vendor guide they summarize reports no quality loss; unverified at source).
- Evidence: moderate (controlled studies, but factual-QA rather than agentic coding; a 2026 critique, arXiv 2603.20225, argues methodology limits, e.g. personas were placed in the user turn).
- Sources: https://knowledge.wharton.upenn.edu/article/why-you-shouldnt-ask-chatbots-to-act-like-an-expert/ ; https://papers.ssrn.com/abstract=5285532 ; https://betterstack.com/community/guides/ai/claude-opus-55-prompting-guide/

### 2.2 CLAUDE.md / AGENTS.md design and size

**F2.2.1 Context files: small or no gain in success, real cost increase.** Gloaguen et al. (ETH Zurich, ICLR 2026, arXiv 2602.11988) tested Claude Code + Sonnet 4.5, Codex + GPT-5.2/5.1-mini, and Qwen Code on SWE-bench Lite (300 tasks) and a new CTXbench (138 tasks from 12 repos with developer-written files):
- LLM-generated files (via each agent's init command): success -0.5% (SWE-bench) and -2% (CTXbench), not significant; +2.45 / +3.92 steps; cost +20% / +23% (significant).
- Developer-written files: +2.4% success vs none (not significant), significantly better than generated files; cost up to +19%.
- Agents do follow the files: a tool mentioned in the file was used 1.6 times per instance vs under 0.01 when absent.
- Repository overviews (present in 100% of Sonnet-4.5-generated files) did not help agents find the relevant files faster.
- With all other documentation removed, generated files helped (+2.7%): context files mainly help undocumented repos.
- File length and instruction category showed no strong effect.
- Authors: omit generated files; keep human-written files to "minimal requirements" not already in the README; evaluate before adopting.
- Evidence: strong.
- Source: https://arxiv.org/html/2602.11988

**F2.2.2 Efficiency can improve with a good human file.** Lulla et al. (arXiv 2601.20404): Codex/gpt-5.2-codex on 124 small PRs across 10 repos, paired with/without the root AGENTS.md: median wall-clock -28.6%, median output tokens -16.6%, total tokens roughly unchanged; correctness was not evaluated. Savings came mostly from a few very costly runs.
- Evidence: moderate (one agent, no correctness measure).
- Source: https://arxiv.org/html/2601.20404

Reconciling F2.2.1 and F2.2.2: the evidence supports short, human-written files with non-inferable, operational content (commands, conventions, gotchas) and does not support overviews or auto-generated files.

**F2.2.3 Practitioner size guidance converges on "short, curated, grown from failures".**
- HumanLayer: root file under 60 lines; "under 300 lines" as community consensus; cover WHY/WHAT/HOW; do not auto-generate with /init; do not use it as a linter; progressive disclosure via pointer docs; prefer `file:line` pointers to pasted snippets. They also note Claude Code wraps CLAUDE.md in a reminder that the context "may or may not be relevant to your tasks", so off-topic instructions get skipped (observed via logging proxy).
- Boris Cherny (Claude Code lead): one shared, git-checked CLAUDE.md; "Anytime we see Claude do something incorrectly we add it to the CLAUDE.md".
- Shrivu Shankar: a ~13KB monorepo file; document only tools used by 30%+ of engineers; give each tool a token budget ("if a tool can't be explained concisely, it isn't ready"); do not @-embed large docs, but tell the agent when and why to read them; "avoid negative-only rules", pair each "never" with an alternative.
- Anthropic (vendor, 2026): "Keep your CLAUDE.md lightweight ... spend most of the tokens on gotchas"; avoid stating what Claude can see from the file system.
- Huntley: keep AGENT.md brief, limited to build/run commands and operational learnings; no status reports in it.
- Evidence: moderate (consistent across independent practitioners, consistent with F2.2.1).
- Sources: https://www.humanlayer.dev/blog/writing-a-good-claude-md ; https://threadreaderapp.com/scrolly/2007179832300581177 ; https://blog.sshh.io/p/how-i-use-every-claude-code-feature ; https://claude.dev/blog/the-new-rules-of-context-engineering-for-claude-5-generation-models/ ; https://ghuntley.com/ralph/

**F2.2.4 Context files compete with the harness's own instruction budget.** HumanLayer estimates Claude Code's own prompt already carries about 50 instructions, using a large share of a ~150-200 instruction budget (their reading of IFScale) before user rules are added. The instruction count of the existing system prompt is an estimate, unverified.
- Source: https://www.humanlayer.dev/blog/writing-a-good-claude-md

### 2.3 Skills and progressive disclosure

**F2.3.1 Curated, focused skills help; comprehensive or self-written skills do not.** SkillsBench (arXiv 2602.12670; 84-86 tasks, 7 agent-model configs, 7,308 trajectories, deterministic verifiers):
- Curated skills: +16.2 pp average (range +13.6 to +23.3). Claude Code: Opus 4.5 +23.3 pp, Haiku 4.5 +16.7, Sonnet 4.5 +14.5, Opus 4.6 +13.9.
- Self-generated skills: about -1.3 pp (Opus 4.5 -0.4, Opus 4.6 +1.4, Sonnet 4.5 -2.1).
- Number of skills: 1 skill +17.8 pp, 2-3 skills +18.6 pp, 4+ skills +5.9 pp.
- Complexity: "detailed" +18.8 pp, "compact" +17.1, "standard" +10.1, "comprehensive" -2.9 (the only category that hurt).
- 16 of 84 tasks got worse with skills; software engineering had the smallest gain (+4.5 pp).
- Haiku 4.5 with skills (27.7%) beat Opus 4.5 without (22.0%).
- Evidence: strong (single, non-peer-reviewed benchmark; the self-generated setting is cold-start, i.e. written before attempting the task).
- Source: https://arxiv.org/html/2602.12670v1

**F2.3.2 Skill value is in encoded team preferences, not API knowledge the model has.** Daniel Sogl's with/without-skill eval (5 tasks, 41 assertions): 41/41 with skill vs 34/41 without (+16 pp), at +12k tokens and +14 s per run. Sections that did not beat baseline were trimmed. Lesson: "Measure uplift per section."
- Evidence: weak-moderate (single runs per cell; author calls it directional).
- Source: https://dev.to/danielsogl/skills-without-evals-are-just-markdown-and-hope-3a71

**F2.3.3 Triggering is the weak point; prose rewrites help little, hooks or passive context help a lot.**
- Scott Spence (real `claude -p`, Sonnet 4.5, 22 prompts, two runs): no hook 55% / 50% activation; a one-line reminder 59% / 50%; a "forced-eval" hook (model must answer YES/NO per skill) 100% / 100%; a Haiku pre-classifier 100% / 100% but with false positives on harder prompts. When a skill fired, the right one was always picked: the problem is activation, not selection. Baseline activation was about 100% when the prompt contained the skill's keyword, 20-40% for generic phrasing, about 0% for indirect descriptions.
- A Towards Data Science test of 26 public skills across Haiku/Sonnet/Opus reportedly found pushier descriptions added about 5 pp, and a session-start hook raised firing from 15% to 62% (unverified: page returned 403; figures from search summary).
- Sogl: two rewritten descriptions did not beat the original on a held-out set; recall stalled around 46%.
- Vercel (vendor, Next.js 16 API evals): baseline 53%; skill with default behavior 53% (never invoked in 56% of cases); skill with explicit instructions 79%; an 8KB compressed docs index in AGENTS.md 100%. Wording mattered: "MUST invoke the skill" made the agent read docs first and miss project context; "explore the project first, then invoke the skill" worked better.
- Evidence: moderate (several small, independent measurements agree on direction).
- Sources: https://scottspence.com/posts/measuring-claude-code-skill-activation-with-sandboxed-evals ; https://towardsdatascience.com/a-session-start-hook-raised-claude-code-skill-firing-from-15-to-62/ ; https://vercel.com/blog/agents-md-outperforms-skills-in-our-agent-evals

**F2.3.4 Progressive disclosure is still the right shape for large material.** Willison: skill metadata costs "only a few dozen extra tokens" until loaded, versus tens of thousands for some MCP servers. Zechner measured Playwright MCP (21 tools, 13.7k tokens) plus Chrome DevTools MCP (26 tools, 18k tokens) at 7-9% of the window at session start. Ronacher, Steinberger and Zechner all prefer CLIs with READMEs read on demand. Vercel's result (F2.3.3) refines this: for knowledge needed on most tasks, a compact always-loaded index pointing to files beats an on-demand skill; skills fit vertical, user-triggered workflows.
- Evidence: moderate.
- Sources: https://simonwillison.net/2025/Oct/16/claude-skills/ ; https://www.mariozechner.at/posts/2025-11-30-pi-coding-agent/ ; https://vercel.com/blog/agents-md-outperforms-skills-in-our-agent-evals

**F2.3.5 Test skills against agents before shipping ("TDD for skills").** Jesse Vincent (Superpowers): run pressure scenarios without the skill to see the agent fail, write the skill to address those failures, then close loopholes; combine pressures (time, sunk cost) in scenarios.
- Evidence: weak (method, no published numbers).
- Source: https://blog.fsck.com/2025/10/09/superpowers/

### 2.4 Subagent orchestration and delegation briefs

**F2.4.1 Parallel writers that cannot see each other produce conflicting decisions.** Cognition's "Don't Build Multi-Agents" (Walden Yan): "Share context, and share full agent traces, not just individual messages"; "Actions carry implicit decisions, and conflicting decisions carry bad results". Example: a Flappy Bird task split into background and bird subagents produced a Mario-style background and a mismatched bird.
- Evidence: moderate (widely corroborated mechanism, illustrative example).
- Source: https://cognition.com/blog/dont-build-multi-agents

**F2.4.2 What works in 2026: single-threaded writes, extra agents contribute intelligence.** Cognition's follow-up: a clean-context reviewer that works from the diff catches about 2 bugs per PR, ~58% severe; reviewers should not get the coder's context; the coder filters findings with its broader user context to avoid loops. Read-only search subagents are established. Manager briefs written without codebase context over-specify; children do not report back or share state unless designed to.
- Evidence: moderate (production metrics from one vendor).
- Source: https://cognition.com/blog/multi-agents-working

**F2.4.3 Briefs need objective, output format, tool guidance and boundaries.** Anthropic's research system (vendor): each subagent needs "an objective, an output format, guidance on which tools and sources to use, and clear task boundaries"; vague briefs caused duplicated searches. Explicit effort-scaling rules were needed after early versions spawned 50 subagents for simple queries. Multi-agent beat single-agent by 90.2% on research, at roughly 15x chat tokens; token usage explained ~80% of variance; "most coding work" is called a poor fit because it has fewer parallelizable parts.
- Evidence: moderate (vendor measurement, research domain).
- Source: https://www.anthropic.com/engineering/multi-agent-research-system

**F2.4.4 Subagents are best for context protection on token-heavy reads.** Willison: subagents preserve "valuable root context"; Claude Code uses them by default to explore; models "generally have good taste" writing their own briefs; it is "tempting to go overboard" with dozens of specialists. Dex Horthy: use fresh windows for search and summarization, but getting a clean, compacted summary back "is not trivial". Huntley: many subagents for search/reading, but "only 1 subagent for build/tests" to avoid back-pressure chaos.
- Evidence: moderate.
- Sources: https://simonwillison.net/guides/agentic-engineering-patterns/subagents/ ; https://github.com/humanlayer/advanced-context-engineering-for-coding-agents/blob/main/ace-fca.md ; https://ghuntley.com/ralph/

**F2.4.5 Skeptics: custom specialist subagents are brittle.** Shankar: custom subagents "hide context from the main agent" and force rigid human-defined workflows; prefer clones of the general agent (built-in Task) and let the main agent decide delegation. Zechner: Claude Code subagents are a black box with poor context transfer; parallel subagents building features is an anti-pattern; gather context in a separate session and save it as an artifact. Amp's team said on Latent Space that subagents are not "a promising direction" (episode description only), though Amp earlier shipped generic subagents because Sonnet 4 "really likes delegating" to them, and narrow specialized types were "often ignored by the model". MinusX: at most one level of subagent.
- Evidence: weak-moderate (opinion grounded in heavy use).
- Sources: https://blog.sshh.io/p/how-i-use-every-claude-code-feature ; https://www.mariozechner.at/posts/2025-11-30-pi-coding-agent/ ; https://ampcode.com/agents-for-the-agent ; https://www.latent.space/p/amp-the-emperor-has-no-clothes ; https://minusx.ai/blog/decoding-claude-code

### 2.5 Context engineering and context rot

**F2.5.1 Performance falls with input length on all tested models.** Chroma (18 models): degradation increases as needle-question similarity drops; one distractor hurts and four hurt more; shuffled haystacks beat coherent ones for all models; on LongMemEval, focused prompts (~300 tokens) beat full prompts (~113k) for every model, with Claude showing the largest gap, mostly from abstentions. Claude had the lowest hallucination rates under distractors and tends to abstain when unsure.
- Evidence: strong (open code, 194k calls).
- Source: https://www.trychroma.com/research/context-rot

**F2.5.2 Length alone hurts, even with perfect retrieval.** Du et al. (arXiv 2510.05381): drops of 13.9% to 85% within claimed limits; even with distractor tokens fully masked, open models dropped at least 7.9% at 30k tokens. A Claude Sonnet model dropped sharply on MMLU at 30k (model version inconsistently labeled in the paper). "Recite then solve" (have the model restate the relevant evidence first) recovered up to 31 points on a 7B model.
- Evidence: strong.
- Source: https://arxiv.org/html/2510.05381v1

**F2.5.3 Failure taxonomy: poisoning, distraction, confusion, clash.** Breunig collects evidence: Gemini's Pokemon agent favored repeating past actions beyond ~100k tokens; a Databricks study saw correctness fall around 32k for Llama 3.1 405B; tool-selection degrades with more tools (a small model failed with 46 tools, succeeded with 19); sharded multi-turn prompts dropped performance by 39% on average ("when LLMs take a wrong turn in a conversation, they get lost and do not recover").
- Evidence: strong (aggregates several studies).
- Source: https://dbreunig.com/2025/06/22/how-contexts-fail-and-how-to-fix-them.html

**F2.5.4 Positional effects are real but inconsistent.** Lost-in-the-middle replications in 2025-2026 are mixed; the beginning-of-context advantage shrinks as inputs approach the window limit (Veseli et al., arXiv 2508.07479). IFScale found a primacy bias in instruction following that peaks around 150-200 instructions and fades toward uniform failure at 300+.
- Evidence: moderate. Practical reading: put the few most important constraints early, but do not count on placement to rescue an overloaded prompt.
- Sources: https://arxiv.org/html/2508.07479v1 ; https://arxiv.org/html/2507.11538v1

**F2.5.5 Intentional compaction and phase artifacts.** Horthy's "frequent intentional compaction": keep context utilization around 40-60%; research, plan, implement as separate phases, each writing a structured artifact; review research and plans, because "a bad line of research" can produce thousands of bad lines of code. He reports 35k LOC to a 300k-line Rust codebase in ~7 hours, and also documents a 7-hour failure. Worst context failures in order: incorrect information, missing information, excess noise. Ronacher warns that compaction that drops dead ends makes the model repeat mistakes. Shankar prefers "Document & Clear" over opaque /compact. Zechner reports hundreds of exchanges without compaction in a minimal harness.
- Evidence: weak-moderate (self-reported).
- Sources: https://github.com/humanlayer/advanced-context-engineering-for-coding-agents/blob/main/ace-fca.md ; https://lucumr.pocoo.org/2025/12/22/a-year-of-vibes/ ; https://blog.sshh.io/p/how-i-use-every-claude-code-feature

**F2.5.6 Definitions.** Karpathy (June 2025, via reproductions): context engineering is "the delicate art and science of filling the context window with just the right information for the next step"; too little hurts, too much irrelevant raises cost and can lower performance. Böckeler (martinfowler.com) classifies context by who decides to load it: the LLM (skills, MCP, some subagents: never certain to load), the human (slash commands), or the agent software (hooks: deterministic). She warns of an "illusion of control": think in probabilities.
- Sources: https://www.dbreunig.com/2025/06/25/prompts-vs-context.html ; https://martinfowler.com/articles/exploring-gen-ai/context-engineering-coding-agents.html

### 2.6 Verification loops and test-first with agents

**F2.6.1 Verification is the top lever.** Cherny: "If Claude has that feedback loop, it will 2-3x the quality of the final result" (his estimate; no method). He uses a verify-app subagent and browser testing for UI. Willison: agentic loops suit problems with clear success criteria; a good test suite greatly increases agent value. Ronacher: "the better the feedback loop to the machine, the better the results". Huntley: back-pressure from tests, type checkers and static analysis rejects bad generations; run only the tests for the changed unit for speed. Opus 5.5 guidance (Better Stack summary): define "done" explicitly.
- Evidence: moderate (universal agreement; the 2-3x figure is an estimate).
- Sources: https://threadreaderapp.com/scrolly/2007179832300581177 ; https://simonwillison.net/2025/Sep/30/designing-agentic-loops ; https://ghuntley.com/ralph/

**F2.6.2 Test-first inside the agent loop is contested.** Willison recommends "red/green TDD" as a shorthand every good model understands, stressing confirming the red step. Kent Beck calls TDD a "superpower" with agents but watches for the agent "disabling or deleting tests". Birgitta Böckeler's small experiment (Sonnet 4.6, five batches, blind ranking by another model, mutation testing): no TDD run followed the process perfectly; agents skipped or faked the red step and overbuilt; TDD runs used about 3x more tokens; non-TDD solutions ranked slightly higher; mutation scores did not differ. She stopped asking agents to write tests first and prefers outcome checks (mutation testing, static analysis, design reviews).
- Evidence: weak-moderate (small samples on both sides).
- Sources: https://simonwillison.net/guides/agentic-engineering-patterns/red-green-tdd/ ; https://tidyfirst.substack.com/p/augmented-coding-beyond-the-vibes ; https://martinfowler.com/articles/exploring-gen-ai/tdd-in-the-agent-loop.html

**F2.6.3 Enforce checks deterministically, at the end.** Shankar: block at submit (a PreToolUse hook on `git commit` that requires a marker file only a passing test run creates), not at write: blocking Edit/Write mid-plan confuses the agent. Cherny uses a PostToolUse formatting hook. HumanLayer: run formatter/linter in a Stop hook and feed errors back.
- Evidence: moderate (practitioner consensus, mechanism clear).
- Source: https://blog.sshh.io/p/how-i-use-every-claude-code-feature

**F2.6.4 Over-verification on the newest models.** Practitioner write-ups for Opus 5 report that the model verifies its work unprompted and that repeated global "double-check everything" instructions cause over-verification and token waste; scope verification to specific high-risk steps.
- Evidence: weak (assertion, no measurements; relies on a vendor statement).
- Source: https://dev.to/hassann/prompting-claude-opus-5-stop-telling-it-to-double-check-1hoi

### 2.7 Eval-driven prompt iteration

**F2.7.1 Error analysis first, evaluators for errors you saw.** Hamel Husain and Shreya Shankar's evals FAQ: review at least 30 traces yourself, continue to saturation (~100), "Write evaluators for errors you discover, not errors you imagine", fix obvious gaps with prompt edits before building evaluators, and "Re-run error analysis when making significant changes", including prompt updates and model switches.
- Evidence: strong (as methodology; widely adopted).
- Source: https://hamel.dev/blog/posts/evals-faq/

**F2.7.2 Binary pass/fail, one judge per failure mode, validated against humans.** Use binary labels and several specific checks instead of Likert scales; report a "pass all" rate; validate LLM judges with true-positive and true-negative rates against human labels on separate dev and test splits; "The most common mistake ... is directing their LLM judge to catch too many different kinds of errors at once"; give each judge only the trace parts it needs. 100-200 labeled examples per failure mode for a judge; code checks need fewer. Beware evals that always pass ("a pass rate around 70% may indicate a stronger test"); Sogl: 100% is a saturation signal.
- Source: https://hamel.dev/blog/posts/evals-faq/

**F2.7.3 Small samples detect big prompt effects.** Anthropic's research team (vendor): about 20 real queries sufficed early because large improvements are easy to detect; judge end states, not exact paths, for stateful agents; human testers caught issues automation missed. Eugene Yan: "before doing any major prompt engineering, we need reliable evals".
- Sources: https://www.anthropic.com/engineering/multi-agent-research-system ; https://eugeneyan.com/writing/prompting

**F2.7.4 Tune from observed failures, not generic advice.** Huntley's "signs": when the agent errs, add a targeted instruction, like tuning a guitar; a prompt copied verbatim lacks the observations that produced it. Cherny: add to CLAUDE.md whenever Claude does something wrong. Pair this with F2.7.1 so additions are tested and stale ones removed.
- Source: https://ghuntley.com/ralph/

### 2.8 Instruction-following limits

**F2.8.1 Adherence degrades with instruction count.** IFScale (Distyl, arXiv 2507.11538; keyword-inclusion instructions, 10-500): best models reach ~68% at 500. Claude results: Sonnet 4: 100% at 10, 98% at 50, 94.4% at 100, 77.2% at 250, 42.9% at 500; Opus 4: 100 / 100 / 94.6 / 67.9 / 44.6; Claude 3.7 Sonnet: 100 / 99.6 / 94.8 / 72.9 / 52.7; Claude 3.5 Haiku: 98 / 78 / 43.4 / 16.6 / 8.5. Omission (dropping an instruction) dominates over modification. Primacy bias peaks at 150-200 instructions.
- Evidence: strong for the trend; the task (keyword inclusion) is simpler than behavioral rules, so real limits for behavioral rules are probably lower. HumanLayer itself calls the study "not especially rigorous" while citing it.
- Source: https://arxiv.org/html/2507.11538v1

**F2.8.2 Agents do follow what is written, including unnecessary requirements.** The AGENTS.md study found instructions are followed (tool mentions drive usage) and that "unnecessary requirements from context files make tasks harder" by broadening exploration and testing. Each extra rule has a behavioral cost even when obeyed.
- Source: https://arxiv.org/html/2602.11988

### 2.9 Emphasis words and model-specific differences

**F2.9.1 Emphasis was useful on older models, overshoots on newer ones.** MinusX (2025) found "IMPORTANT, VERY IMPORTANT, NEVER and ALWAYS" were still the most effective way to steer Claude Code away from known failures, while predicting less need over time. Steinberger: Claude "reacts well to SCREAMING ALL-CAPS commands" while it "freaks out GPT-5". Huntley used emphatic caps and escalating "9999" numbering for critical rules. Since Opus 4.5, community migration guides and Anthropic's own docs (as quoted secondhand) say aggressive language that prevented undertriggering now causes overtriggering; replace "CRITICAL: You MUST use this tool when..." with "Use this tool when...". One practitioner reported the opposite with Sonnet 4.5 (many MUSTs treated as suggestions).
- Evidence: moderate for the direction (vendor statement plus multiple practitioner reports), weak for any magnitude (no public A/B numbers).
- Sources: https://minusx.ai/blog/decoding-claude-code ; https://simonwillison.net/2025/Oct/14/agentic-engineering/ ; https://ghuntley.com/ralph/ ; https://dev.to/hassann/prompting-claude-opus-5-stop-telling-it-to-double-check-1hoi

**F2.9.2 Newer Claude models: more literal, more responsive to the system prompt, more self-directed.** Practitioner summaries of Opus 5/5.5 guidance: thinking is always on and asking for `<thinking>` tags may be declined; default effort changed (re-test effort settings); give the full task in one message; define "done"; add a "when to stop" rule; a text-only end of turn may announce progress instead of taking the step, so tell the model to take the next step. Model capability changes also shift SkillsBench results (Opus 4.6 gained less from curated skills than Opus 4.5, +13.9 vs +23.3 pp, from a higher baseline).
- Evidence: weak-moderate (secondary summaries of vendor guidance, unverified at source).
- Source: https://betterstack.com/community/guides/ai/claude-opus-55-prompting-guide/

### 2.10 Positive vs negative instructions

**F2.10.1 Negations are less reliable and can backfire under distraction.** ReboundBench (arXiv 2511.12381; nine open models): forbidden concepts rebound right after a "do not mention" instruction, more strongly with longer or semantically related intervening text; repetition of the instruction suppresses rebound best; the authors suggest positive framing ("focus on Y instead of X") but did not test it. A single-model study (arXiv 2601.08070) finds negative instructions lower the target's probability but much less in the cases that fail. Older work found negation understanding did not improve with scale. None tested Claude directly.
- Practitioner corollary (Shankar): pair each "never" with what to do instead, or the agent may get stuck. Opus 5.5 guidance (Better Stack) is a counterpoint: concrete negative constraints ("avoid these named elements") beat vague positive ones in design work.
- Evidence: moderate for "negation alone is fragile"; weak for "positive framing is better" on Claude specifically.
- Sources: https://arxiv.org/html/2511.12381v1 ; https://arxiv.org/html/2601.08070v1 ; https://blog.sshh.io/p/how-i-use-every-claude-code-feature

### 2.11 Explaining the why, examples vs rules, prompt length

**F2.11.1 Rationale beats bare rules.** Anthropic's 2026 rewrite moved from rules to judgment ("match its comment density, naming, and idiom") and attributes success to the model inferring intent. Huntley asks the agent to document why each test exists because later loops will not have that reasoning. Ball: describe intended behavior and what "good" looks like.
- Evidence: weak-moderate (vendor rewrite with internal evals; no isolated A/B of "with reason" vs "without").

**F2.11.2 Examples anchor; use few and targeted.** Anthropic (vendor): examples "constrain them to a certain exploration space", so the TodoWrite examples were removed. MinusX: use `<good-example>`/`<bad-example>` only to resolve forks where several actions are plausible. SkillsBench: skills with at least one working example and stepwise guidance did best. Willison: document a command in AGENTS.md with a single example so the agent can adapt it. The DreamHost "25 techniques" review rates few-shot examples highly for formatting tasks but publishes no method (weak).
- Evidence: moderate.
- Sources: https://claude.dev/blog/the-new-rules-of-context-engineering-for-claude-5-generation-models/ ; https://minusx.ai/blog/decoding-claude-code ; https://simonwillison.net/2025/Sep/30/designing-agentic-loops

**F2.11.3 Length trade-off.** Measured: generated context files +20% cost with no gain (F2.2.1); comprehensive skills -2.9 pp (F2.3.1); length alone degrades reasoning (F2.5.2); Vercel compressed 40KB to 8KB with no loss (F2.3.3). Counter-evidence: "detailed" skills did best in SkillsBench (+18.8 pp), so the target is relevant density, not minimum length.
- Evidence: strong for "irrelevant length hurts"; moderate for "relevant detail helps".

---

## 3. Contested points and anti-patterns

### 3.1 Contested points

1. **Multi-agent vs single agent.** Cognition (2025), Zechner, Shankar and MinusX argue against parallel writers and specialist subagents; Anthropic's research system reports +90% from multi-agent research; Amp shipped generic subagents and Willison endorses them for context protection. Common ground: read-only fan-out and clean-context review work; parallel writers need shared decisions and disjoint scope or they conflict; most coding is less parallelizable than research.
2. **Skills vs passive context.** Willison sees skills as "maybe a bigger deal than MCP"; Vercel's evals favor a compact AGENTS.md index (100% vs 79%). Critics of Vercel's result say it depends on how frontmatter is injected. Resolution: always-needed knowledge goes in a compact passive index; occasional workflows go in skills, ideally with a trigger aid and trigger-rate measurement.
3. **TDD inside the loop.** Willison and Beck: yes (with vigilance). Böckeler: costs ~3x tokens, no measurable quality gain, agents fake the red step. Both sides agree on the outcome: an automated check must exist and be inspected.
4. **Emphasis.** Huntley, MinusX and Steinberger found CAPS useful on 2025 Claude; Anthropic and migration guides say it overtriggers on Opus 4.5+. The disagreement is mostly about model generation.
5. **Context file size.** HumanLayer: under 60 lines; Shankar: ~13KB monorepo file. The ETH study found no strong length effect; what mattered was whether content was generated, inferable, or necessary.
6. **Compaction.** Horthy advocates frequent intentional compaction; Ronacher warns compaction loses dead ends; Shankar avoids /compact in favor of document-and-clear; Zechner rarely compacts in a lean harness.
7. **Plan mode and spec-driven development.** Cherny starts most sessions in plan mode; Horthy and Huntley rely on specs and plans; Zechner prefers an editable PLAN.md; Steinberger abandoned spec-driven development (reasoning not verified here).
8. **Vendor prompt cuts.** Anthropic says 80% of rules were dead weight; Futurum argues the claim is unverifiable and that users may delete security or approval rules along with stale scaffolding. Both are compatible: cut model-compensation rules, keep policy, and test.
9. **Personas.** Wharton finds no accuracy gain; a 2026 critique questions the method. For agents, a role line matters less than task framing and checks.

### 3.2 Anti-patterns (with evidence pointers)

- Auto-generating CLAUDE.md/AGENTS.md and keeping it (F2.2.1: no gain, +20% cost).
- Codebase overviews and anything inferable from the file tree (F2.2.1).
- Style rules a formatter or linter could enforce (F2.2.3, F2.6.3).
- Long, mixed Do/Don't lists in one prompt; contradictory messages across system prompt, CLAUDE.md and skills (F2.1.2, F2.1.3).
- CAPS/CRITICAL/MUST emphasis and threats on current Claude models (F2.9.1).
- Global "always double-check / verify everything" on models that already verify (F2.6.4).
- Bare prohibitions with no alternative (F2.10.1).
- Comprehensive, encyclopedic skills; four or more skills competing on one task; model-written skills shipped untested (F2.3.1).
- Assuming a skill fires because its description matches (F2.3.3).
- Parallel writers without shared decisions or disjoint scope (F2.4.1).
- "MUST read the docs first" ordering that anchors the agent before it sees the project (F2.3.3, Vercel wording finding).
- Blocking edits mid-plan instead of checking at commit/stop (F2.6.3).
- Many MCP servers loaded at startup (F2.3.4).
- Changing prompts without re-running a regression set (F2.7).
- Tuning an LLM judge on the same data it is evaluated on (F2.7.2).

---

## 4. How to rewrite a prompt corpus without regressing behavior

This method combines the evals practice of Husain/Shankar, the AGENTS.md and SkillsBench study designs (paired with/without comparisons, deterministic verifiers), the skill-activation measurement method (Spence, Sogl, agentskills.io), and Anthropic's "start with ~20 cases" observation.

### Step 1: Inventory and classify every instruction

For each artifact (agent definition, skill, rules file, hook text, delegation template), list each instruction as a row with:
- **Type**: policy (security, approvals, destructive actions, delivery: must keep), behavior spec (observable outcome), model-compensation (exists because an older model misbehaved), duplicated (also stated elsewhere), inferable (the model can see it in the repo), or stylistic (better done by a tool).
- **Origin**: the failure that produced it, if known (Cherny/Huntley "add a rule when it fails" means most rules have one).
- **Observable**: what you would see in a transcript or diff if the rule were violated.

Rows with no observable violation cannot be tested; rewrite them to be observable or drop them. Policy rows are never dropped on the strength of a vendor claim (Futurum's warning).

### Step 2: Write behavior specs before touching prompts

Turn the observable rows into a behavior spec: short, numbered statements of the form "Given situation X, the agent does Y (and does not do Z)". This is the contract the rewrite must preserve. Keep the old and new prompts out of the spec; it describes behavior, not wording.

### Step 3: Build the eval set from real traces

- Error analysis first: read 30-100 real transcripts from the current corpus and record failure modes (Husain). Add cases for each spec item, each known past failure, and the near-misses for triggering (cases that look relevant but should not fire a skill or delegation).
- Start with roughly 20-40 cases; that detects large effects (Anthropic). Grow to 100+ as failures are found.
- Split cases into **dev** (used while rewriting) and **held-out test** (run only for the final comparison) to avoid overfitting prompt wording to the dev set (Husain; Sogl's 60/40 split).
- Include three classes: capability cases (task outcome), adherence cases (does the agent follow a rule: e.g. stays within allowed files, does not commit, asks before destructive ops), and routing/trigger cases (does it delegate, invoke the skill, or stay inline when it should).

### Step 4: Define graders

- Prefer deterministic checks: exit codes, files changed vs allowed list, presence of a Skill/Agent tool call in JSON output (`claude -p --output-format stream-json`), test results, commit presence, token and turn counts.
- Use LLM judges only for what code cannot check, one judge per failure mode, binary pass/fail, given only the needed transcript slice, validated against your own labels (TPR/TNR) before trusting it.
- Report per-check pass rates plus a "pass all" rate.

### Step 5: Baseline the current corpus

Run the full set against the current prompts on the target model, **at least 3 runs per case** (activation varied 50-55% between identical runs in Spence's test; agent runs are stochastic). Record mean, spread, cost (tokens), time and turns. This is the bar.

### Step 6: Rewrite in small, attributable slices

- Change one artifact (or one section) at a time, so a regression points to its cause.
- Apply the evidence: drop inferable and model-compensation rules, convert rules to judgment plus reason, pair negations with alternatives, remove emphasis, move deterministic checks into hooks, cut always-loaded context to non-inferable gotchas, keep skills focused (1-3 modules, one working example).
- For each removed rule, keep a note of which spec item it served.

### Step 7: A/B on the dev set, then confirm on held-out

- Run old vs new on the dev set with the same model, effort setting and runs per case. Compare per-check pass rates, not just the aggregate.
- Run an **ablation per removed section** where cheap: with and without the section (Sogl's "measure uplift per section"; ETH's with/without design). Sections that show no uplift are candidates for deletion; sections whose removal causes failures go back in, rewritten.
- Accept a slice when: no spec item regresses beyond run-to-run noise, policy cases are 100%, and cost/turns do not rise without a matching gain. Then confirm once on the held-out test set.

### Step 8: Measure triggering and routing explicitly

For skills and delegation: trigger rate on should-fire cases, false-positive rate on near-misses, 3+ runs each (agentskills.io method). If recall is low, do not expect description rewrites to fix it (Sogl, Spence); consider a compact always-loaded index (Vercel) or a hook-based trigger aid, and measure again.

### Step 9: Roll out gradually and keep the suite alive

- Ship behind a switch or to one user/project first; read a sample of real transcripts in the first days (error analysis again).
- Pin the model during the comparison; re-run the full suite on every model change, since behavior and the value of each rule shift between generations (SkillsBench Opus 4.5 vs 4.6; emphasis behavior since 4.5).
- Add every newly found failure as a case. Retire checks that always pass, or make them harder (a 100% pass rate stops guiding improvement).
- Run the suite in CI or on a schedule after prompt or model changes.

### Minimal viable version

If the full method is too heavy: 20-30 cases covering policy, the top 10 behavior specs and the main routing decisions; 3 runs per case; deterministic graders only; old vs new on the same model; accept only if policy is 100% and nothing else regresses.

---

## 5. Checklists per artifact type

### 5.1 Agent definition (subagent / worker prompt)

- [ ] One clear role sentence tied to the task, not a persona ("you are a world-class...") (F2.1.7).
- [ ] States the outcome and what "done" means, including the verification command(s) the agent must run and report (F2.6.1, F2.9.2).
- [ ] Lists tool access appropriate to the role; read-only agents cannot write (F2.4.2).
- [ ] Says what to return: format, length limit, evidence (paths with line numbers), and observed results vs assumptions (F2.4.3).
- [ ] Hard boundaries (files, commands, destructive or remote actions) are stated once, plainly, with the reason and the allowed alternative (F2.10.1, F2.11.1).
- [ ] No CAPS/CRITICAL/MUST, no "think step by step", no global "double-check everything" (F2.9.1, F2.6.4).
- [ ] No instructions that duplicate the harness system prompt or the repository's CLAUDE.md (F2.1.2).
- [ ] Decision procedure for real forks only, with at most one good/bad example per fork (F2.1.3, F2.11.2).
- [ ] Does not spawn further agents (one level of delegation) unless that is its purpose (F2.4.5).
- [ ] Has eval cases for its main behaviors and boundaries (Section 4).

### 5.2 Skill

- [ ] Encodes team- or product-specific preferences and procedures the model does not already know; no general API tutorial (F2.3.2).
- [ ] Focused: one job, about 1-3 modules; split long material into referenced files loaded on demand (F2.3.1, F2.3.4).
- [ ] Stepwise guidance plus at least one working example (F2.3.1).
- [ ] Description states when to use it in the words users and the model actually use, and when not to; within the listing character limit (F2.3.3).
- [ ] Trigger rate measured (should-fire and near-miss cases, 3+ runs); if recall is low, add a passive index entry or hook rather than more description prose (F2.3.3).
- [ ] Uplift measured with vs without the skill; sections without uplift trimmed (F2.3.2).
- [ ] Not model-generated without testing (F2.3.1).
- [ ] Does not tell the agent to load docs before exploring the project when project context matters (Vercel wording finding).
- [ ] Includes a self-check where possible (a script or command that validates output) (Willison's slack-gif example).

### 5.3 Rules file (CLAUDE.md / AGENTS.md / path-scoped rules)

- [ ] Short; every line applies to most tasks in its scope; path-specific guidance lives in path-scoped files (F2.2.3).
- [ ] Only what cannot be inferred: build/test/verify commands, non-obvious conventions, gotchas, non-functional requirements; no overview or directory tour (F2.2.1).
- [ ] Human-written and reviewed; never kept as-is from /init or other generation (F2.2.1).
- [ ] Pointers to docs say when and why to read them; no @-embedding large files (F2.2.3).
- [ ] No style rules a formatter/linter/hook enforces (F2.6.3).
- [ ] Every prohibition paired with the alternative and a short reason (F2.10.1, F2.11.1).
- [ ] No contradictions with the system prompt, skills or other rules files; one owner per rule (F2.1.2).
- [ ] Grown from observed failures, and each addition tested; reviewed at model changes for rules the new model no longer needs, without deleting policy (F2.7.4, F2.1.2).
- [ ] A compact index of on-demand docs for knowledge needed on most tasks (F2.3.3).

### 5.4 Delegation brief (what a parent writes to a subagent)

- [ ] Objective and why it matters to the parent's goal (F2.4.3).
- [ ] Decisions already made and constraints that apply (style, interfaces, chosen approach), so the child does not make conflicting implicit decisions (F2.4.1).
- [ ] Scope: exact files/directories or questions; what is out of scope; for parallel writers, disjoint surfaces and one owner per shared file (F2.4.1, F2.4.3).
- [ ] Starting points: paths, keywords, reference implementation (Willison's Explore brief; Ball's "gold standard").
- [ ] Output format and size limit, with evidence requirements (paths with line numbers, commands run and results) (F2.4.3, F2.4.4).
- [ ] Verification the child must run and report, and what counts as done (F2.6.1).
- [ ] Effort guidance proportional to the task (number of tool calls or depth) to avoid over-investment (F2.4.3).
- [ ] For reviewers: give the diff and the spec, not the author's reasoning (F2.4.2).
- [ ] Do not delegate when the parent can do it in a few calls, when the task needs the parent's full context, or when writes would overlap (F2.4.1, F2.4.5).
- [ ] The parent spot-checks returned claims instead of trusting them blindly (F2.4.2: the coder filters reviewer findings).

---

## 6. Sources

All accessed 2026-12-05. "Fetched" means the page itself was read; "search" means only search-result summaries were seen.

Studies and benchmarks
1. Gloaguen et al., "Evaluating AGENTS.md: Are Repository-Level Context Files Helpful for Coding Agents?" (arXiv 2602.11988, ICLR 2026). https://arxiv.org/html/2602.11988 (fetched)
2. Lulla et al., "On the Impact of AGENTS.md Files on the Efficiency of AI Coding Agents" (arXiv 2601.20404). https://arxiv.org/html/2601.20404 (fetched)
3. Distyl AI, "How Many Instructions Can LLMs Follow at Once?" (IFScale, arXiv 2507.11538). https://arxiv.org/html/2507.11538v1 (fetched)
4. Chroma, "Context Rot: How Increasing Input Tokens Impacts LLM Performance". https://www.trychroma.com/research/context-rot (fetched)
5. Du et al., "Context Length Alone Hurts LLM Performance Despite Perfect Retrieval" (arXiv 2510.05381). https://arxiv.org/html/2510.05381v1 (fetched)
6. Li et al., "SkillsBench: Benchmarking How Well Agent Skills Work Across Diverse Tasks" (arXiv 2602.12670). https://arxiv.org/html/2602.12670v1 (fetched)
7. Mann et al., "Don't Think of the White Bear: Ironic Negation in Transformer Models Under Cognitive Load" (arXiv 2511.12381). https://arxiv.org/html/2511.12381v1 (fetched)
8. Rana, "Semantic Gravity Wells: Why Negative Constraints Backfire" (arXiv 2601.08070). https://arxiv.org/html/2601.08070v1 (search)
9. Veseli et al., "Positional Biases Shift as Inputs Approach Context Window Limits" (arXiv 2508.07479). https://arxiv.org/html/2508.07479v1 (search)
10. Wharton GAIL, Prompting Science Report 4 (personas). https://knowledge.wharton.upenn.edu/article/why-you-shouldnt-ask-chatbots-to-act-like-an-expert/ (fetched); report: https://arxiv.org/pdf/2512.05858 (search)
11. Wharton GAIL, Prompting Science Report 2 (chain of thought). https://papers.ssrn.com/abstract=5285532 (search)
12. Critique of persona studies (arXiv 2603.20225). https://arxiv.org/pdf/2603.20225 (search)

Practitioners
13. HumanLayer (Kyle), "Writing a good CLAUDE.md". https://www.humanlayer.dev/blog/writing-a-good-claude-md (fetched)
14. Dex Horthy, "Advanced Context Engineering for Coding Agents". https://github.com/humanlayer/advanced-context-engineering-for-coding-agents/blob/main/ace-fca.md (fetched)
15. Boris Cherny, Claude Code tips thread (Jan 2026). https://threadreaderapp.com/scrolly/2007179832300581177 (fetched)
16. Simon Willison, "Claude Skills are awesome, maybe a bigger deal than MCP". https://simonwillison.net/2025/Oct/16/claude-skills/ (fetched)
17. Simon Willison, "Designing agentic loops". https://simonwillison.net/2025/Sep/30/designing-agentic-loops (fetched)
18. Simon Willison, Agentic Engineering Patterns: Red/green TDD. https://simonwillison.net/guides/agentic-engineering-patterns/red-green-tdd/ (fetched)
19. Simon Willison, Agentic Engineering Patterns: Subagents. https://simonwillison.net/guides/agentic-engineering-patterns/subagents/ (fetched)
20. Simon Willison on Peter Steinberger's "Just Talk To It". https://simonwillison.net/2025/Oct/14/agentic-engineering/ (fetched)
21. Hamel Husain and Shreya Shankar, "AI Evals: Everything You Need to Know" (FAQ). https://hamel.dev/blog/posts/evals-faq/ (fetched, first 100k characters)
22. Eugene Yan, "Prompting Fundamentals and How to Apply them Effectively". https://eugeneyan.com/writing/prompting (search)
23. Jason Liu, Context Engineering index. https://jxnl.co/writing/2025/08/28/context-engineering-index/ (fetched)
24. Armin Ronacher, "Agentic Coding Recommendations". https://lucumr.pocoo.org/2025/6/12/agentic-coding.md (fetched)
25. Armin Ronacher, "A Year Of Vibes". https://lucumr.pocoo.org/2025/12/22/a-year-of-vibes/ (fetched)
26. Mario Zechner, "What I learned building an opinionated and minimal coding agent". https://www.mariozechner.at/posts/2025-11-30-pi-coding-agent/ (fetched)
27. Geoffrey Huntley, "Ralph Wiggum as a software engineer". https://ghuntley.com/ralph/ (fetched)
28. Geoffrey Huntley, "Everything is a ralph loop". https://ghuntley.com/loop/ (fetched)
29. Thorsten Ball, "Think Harder: How I Prompt". https://thorstenball.com/talks/how-i-prompt/ (fetched)
30. Thorsten Ball / Amp, "Agents for the Agent". https://ampcode.com/agents-for-the-agent (fetched)
31. Latent Space, "Amp: The Emperor Has No Clothes" (episode page only). https://www.latent.space/p/amp-the-emperor-has-no-clothes (fetched, description only)
32. Shrivu Shankar, "How I Use Every Claude Code Feature". https://blog.sshh.io/p/how-i-use-every-claude-code-feature (fetched)
33. MinusX (Vivek), "Decoding Claude Code". https://minusx.ai/blog/decoding-claude-code (fetched)
34. Drew Breunig, "How Contexts Fail and How to Fix Them". https://dbreunig.com/2025/06/22/how-contexts-fail-and-how-to-fix-them.html (fetched)
35. Drew Breunig, "How Claude Code builds a system prompt". https://www.dbreunig.com/2026/04/04/how-claude-code-builds-a-system-prompt.html (fetched)
36. Drew Breunig, "Prompts vs. Context" (Karpathy quote). https://www.dbreunig.com/2025/06/25/prompts-vs-context.html (search)
37. Walden Yan / Cognition, "Don't Build Multi-Agents". https://cognition.com/blog/dont-build-multi-agents (fetched)
38. Cognition, "Multi-Agents: What's Actually Working". https://cognition.com/blog/multi-agents-working (fetched)
39. Birgitta Böckeler, "Context Engineering for Coding Agents" (martinfowler.com). https://martinfowler.com/articles/exploring-gen-ai/context-engineering-coding-agents.html (fetched)
40. Birgitta Böckeler, "TDD inside the agent loop - theater or actual value?" (martinfowler.com). https://martinfowler.com/articles/exploring-gen-ai/tdd-in-the-agent-loop.html (fetched)
41. Kent Beck, "Augmented Coding: Beyond the Vibes". https://tidyfirst.substack.com/p/augmented-coding-beyond-the-vibes (search)
42. Scott Spence, "Measuring Claude Code Skill Activation With Sandboxed Evals". https://scottspence.com/posts/measuring-claude-code-skill-activation-with-sandboxed-evals (fetched)
43. Towards Data Science, "A session-start hook raised Claude Code skill firing from 15% to 62%". https://towardsdatascience.com/a-session-start-hook-raised-claude-code-skill-firing-from-15-to-62/ (fetch failed, 403; search only)
44. Daniel Sogl, "Skills without evals are just markdown and hope". https://dev.to/danielsogl/skills-without-evals-are-just-markdown-and-hope-3a71 (fetched)
45. agentskills.io, "Optimizing descriptions". https://agentskills.io/skill-creation/optimizing-descriptions (search)
46. Jesse Vincent, "Superpowers". https://blog.fsck.com/2025/10/09/superpowers/ (search)
47. Better Stack, "How to Prompt Claude Opus 5.5". https://betterstack.com/community/guides/ai/claude-opus-55-prompting-guide/ (fetched)
48. Hassann, "Prompting Claude Opus 5: stop telling it to double-check". https://dev.to/hassann/prompting-claude-opus-5-stop-telling-it-to-double-check-1hoi (fetched)
49. DreamHost, "We Tested 25 Popular Claude Prompt Techniques". https://www.dreamhost.com/blog/?p=78313 (fetched; no published method)
50. Futurum Group, "Anthropic's 80% Prompt Cut Shows AI Creating Its Own Technical Debt". https://futurumgroup.com/insights/anthropics-80-prompt-cut-shows-ai-creating-its-own-technical-debt/ (fetched)
51. The Decoder, Anthropic experts' prompting tips (paywalled). https://the-decoder.com/anthropic-experts-share-top-tips-for-effective-ai-prompting/ (fetched, mostly paywalled)

Vendor material used as evidence or as the object of practitioner response
52. Vercel, "AGENTS.md outperforms skills in our agent evals". https://vercel.com/blog/agents-md-outperforms-skills-in-our-agent-evals (fetched)
53. Anthropic, "How we built our multi-agent research system". https://www.anthropic.com/engineering/multi-agent-research-system (fetched)
54. Anthropic, "The new rules of context engineering for Claude 5 generation models". https://claude.dev/blog/the-new-rules-of-context-engineering-for-claude-5-generation-models/ (fetched)

### Gaps and unverified items

- Karpathy's context-engineering definition is quoted from reproductions, not the original post.
- No primary write-ups found from Zack Witten or Alex Albert beyond event pages; Ethan Mollick's evidence is represented by the Wharton GAIL reports he co-authors; no specific 2025-2026 swyx prompting guidance was found beyond the Latent Space episode page.
- No public, controlled A/B measures the effect of emphasis words or of "explaining why" on current Claude models; those recommendations rest on vendor statements and practitioner consensus.
- Opus 5 / 5.5 specifics come from secondary summaries of Anthropic guidance; the Anthropic guide itself was not checked here.
- The Towards Data Science skill-firing numbers (15% to 62%) are from a search summary; the page returned 403.
