# Spec: artifact language contract for subagents

Source asset: `internal/assets/generic/agent-language-contract.md`

## 1. Role

- Reader: each of the six installed subagents (`lsh-explore`, `lsh-work`, `lsh-verify`, `lsh-fix`, `lsh-judge-a`, `lsh-judge-b`).
- Not installed as a file. `reviewassets.renderNativeAgent` appends the trimmed asset to every agent Markdown file as the managed block `<!-- lsh:agent-language-contract -->` … `<!-- /lsh:agent-language-contract -->` (`internal/components/reviewassets/install.go:249`, through `filemerge.InjectMarkdownSection`). It lands after the agent body (and after an optional codegraph block) and before the remote-authorization block.
- Loaded whenever one of those agents is launched. The subagents do not load the user's output style or rules (`omitClaudeMd: true`), so this block is the only place they learn the artifact-language rule.

## 2. Required behaviors

1. Defines "artifact": anything the agent writes into the project or its records. The definition enumerates code, comments, UI copy, docs, specs, tests, commit messages and memory entries. Reason: without the definition an agent treats only code as an artifact and writes comments or memory in the conversation language.
2. Artifacts are written in English unless the user asks for another language.
3. When the user asks for Spanish, the agent uses neutral, professional Spanish without regional slang or dialect-specific grammar, whatever language the conversation is in. Reason: the user converses in a regional Spanish that must not leak into deliverables.
4. Before each Write or Edit whose content is an artifact, the agent checks the content against the two rules above. Reason: a self-check at the point of action is what stops drift over a long task.

## 3. Fixed elements

- The asset starts with a level-2 heading (currently `## Artifact Language Contract`); it is injected into a document whose other blocks also use level-2 headings. No test asserts the heading text.
- Marker name `agent-language-contract` is Go-owned (`install.go:249`).
- No frontmatter (it would be injected into the middle of an agent file).
- The asset participates in the six-agent digest `internal/components/reviewassets/native_agent_regression_test.go:26`: any byte change requires updating that digest.
- The rendered agents may not contain `{{`, `gentle`, `codemode` or `subagent_` (`internal/components/reviewassets/odd_agents_test.go:42`), so this text may not either.
- Must be at least 50 bytes (`internal/assets/assets_test.go:426`); repository-wide guards from `lsh-explore.md` section 3 apply.
- No substring test reads this asset directly.

### Extracted test literals

The mechanical extraction found no test string literal that occurs in this asset; the table above is the complete known list.

## 4. Relations

- `claude/output-style-neutral.md` (Persona Scope) and `lsh-orchestrator-sections.md` (Language Domain Contract) state the same rule for the main session; the orchestrator is told to forward it when delegating. This block is what makes the rule hold even when the parent forgets to forward it.
- The orchestrator's handoff rule (user's exact quotes, UI copy, error messages, filenames and commands stay in their original language) is a deliberate exception that the subagent sees only through the task message; this block does not mention it.

## 5. Size today

7 lines, 81 words, 508 bytes. Appended to all six agents.

## 6. Observations

- The contract says "unless the user asks", but a subagent never talks to the user; in practice the parent relays the request. A rewrite could say "unless the task says otherwise".
- It does not cover the case the output style covers: an artifact that extends a project already written in another language, or a public comment in a non-English context. A subagent editing Spanish docs would, read literally, switch them to English. Worth an eval before deciding.
- It does not carve out exact user strings (spec quotes, UI copy) that must be reproduced verbatim; the feature-document rule in `lsh-work` ("quoted strings are exact") covers that from another direction.
- Read-only agents (explore, verify, judges) receive it although they write no artifacts except their report and, for judges, nothing at all.
- Eval ideas: launch `lsh-work` with a Spanish task message and check code comments, test names and the report's artifact parts are English; launch with "write the README section in Spanish" and check neutral Spanish.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/components/reviewassets/odd_agents_test.go` | deleted; covered by `internal/components/reviewassets/reviewassets_contract_test.go` |
