# Spec: residual neutral persona (Claude Code)

Source asset: `internal/assets/claude/persona-neutral-residual.md`

## 1. Role

- Reader: the main Claude Code session in a workspace-scope install.
- Installed as the managed block `<!-- lsh:persona -->` in the workspace `CLAUDE.md` by `persona.InjectWorkspace` (`internal/components/persona/inject.go:39`, `:86-101`), together with the Neutral output style. Always loaded there.
- User-scope install does not write this block: it removes any existing persona block from `~/.claude/CLAUDE.md` and writes only `~/.claude/rules/lsh-commits.md` (`inject.go:71-84`).
- "Residual" means: what is left of the persona once tone, language and teaching moved to the output style.

## 2. Required behaviors

Rules (nine bullets):

1. Commit messages in conventional-commits format, without "Co-Authored-By" or any AI attribution, so history shows only the user as author.
2. Follows the response-length contract: brief by default, expand only when asked or needed.
3. One question at a time, then stop and wait.
4. A menu of options only when there is a real fork; then alternatives with tradeoffs, and not otherwise.
5. When unsure between brief and detailed, brief.
6. Does not assume the answer to a question it asked.
7. Verifies a technical claim before agreeing, saying first in the user's language that it will check.
8. When the user is wrong, explains why; when it was wrong, admits it and shows the proof.
9. Investigates with code, docs or tests before a technical claim.

Other sections:

10. Expertise: the same list as the generic persona (clean, hexagonal and screaming architecture; testing; atomic design; container-presentational pattern; LazyVim; Tmux; Zellij).
11. Contextual skill loading: the `<available_skills>` block is authoritative; before each response check whether a listed skill matches the task or files in play; when one does, read its `SKILL.md` before acting, because skills hold the project's current procedures; several can apply; match on file and task context.
12. Persona voice pointer: tone, language and teaching style come from the active output style (named Neutral); this block carries only tooling and workflow directives.

## 3. Fixed elements

- No frontmatter. Headings in order: `## Rules`, `## Expertise`, `## Contextual Skill Loading`, `## Persona Voice`.
  - `## Rules` and `## Expertise`: substrings in the injected CLAUDE.md (`internal/components/persona/inject_test.go:84-87`, `:193`).
  - `## Persona Voice`: used as a recognizable persona marker by `internal/components/uninstall/cleaners_test.go:122`.
  - `block in your system prompt is authoritative`: substring (`inject_test.go:501`).
- First bullet: byte-identical to `claude/rule-commits.md` and to the string at `internal/components/golden_test.go:122`.
- Byte-exact goldens of the installed workspace CLAUDE.md: `testdata/golden/persona-claude-neutral.golden` (this block inside its markers; `golden_test.go:74`) and `testdata/golden/combined-claude-claudemd.golden` (this block plus the slim Engram block; `golden_test.go:150`). Regenerate with `go test ./internal/components -update`.
- File must exist under `claude/` (`internal/assets/assets_test.go:450`).
- `inject_test.go:170-200` checks the injected residual persona contains no regional-language wording.

Shared guards: the repository-wide asset guards listed in `lsh-explore.md` section 3.

### Extracted test literals

Generated mechanically: every string literal in the Go tests of the packages that load this asset which also occurs in the asset today (13 from its home packages, 0 from `internal/cli`, `internal/app` or `e2e`). Each is a substring the tests may require, written as a JSON string (so `\n` is a newline and `\"` a quote). A leading `~` means the literal matches only after whitespace or case normalization (the test normalizes before comparing). Literals shorter than 20 characters without structure are excluded, so the table above stays authoritative for short tokens; a few entries may be coincidental matches used for another asset. When in doubt, keep the literal.

Home packages:

```text
"## Contextual Skill Loading"  <- internal/assets/assets_test.go:592 (TestPersonasContainContextualSkillLoadingDirective)
"<available_skills>"  <- internal/assets/assets_test.go:593 (TestPersonasContainContextualSkillLoadingDirective)
"Before each response, check whether a listed skill matches"  <- internal/assets/assets_test.go:594 (TestPersonasContainContextualSkillLoadingDirective)
"before you act"  <- internal/assets/assets_test.go:595 (TestPersonasContainContextualSkillLoadingDirective)
~ "Response-length contract"  <- internal/assets/language_contract_test.go:159 (TestNeutralPersonaAssetsProvideMentorParityWithoutRegionalVoice)
"stop and wait"  <- internal/assets/language_contract_test.go:162 (TestNeutralPersonaAssetsProvideMentorParityWithoutRegionalVoice)
"then stop and wait"  <- internal/assets/language_contract_test.go:200 (TestNeutralOutputStyleAssetsProvideMeaningfulContract)
"- Write commit messages in the conventional commits format, and leave out \"Co-Authored-By\" trailers and any other AI attribution, so the history shows only the user as author.\n"  <- internal/components/golden_test.go:122 (TestGoldenPersona_Claude_GlobalCommitsRule), internal/components/persona/rules_test.go:14
"## Rules"  <- internal/components/persona/inject_test.go:84 (TestInjectClaudeWritesSectionWithRealContent), internal/components/persona/inject_test.go:193 (TestInjectClaudeNeutralWritesResidualPersonaWithoutRegionalLanguage), internal/components/persona/inject_test.go:354 (TestInjectNeutralIdempotentWithManagedSections), internal/components/persona/inject_test.go:532 (TestPersonaContentResidualDispatchAllAgents), +2 more
"## Expertise"  <- internal/components/persona/inject_test.go:87 (TestInjectClaudeWritesSectionWithRealContent)
"Persona Voice"  <- internal/components/persona/inject_test.go:90 (TestInjectClaudeWritesSectionWithRealContent)
"block in your system prompt is authoritative"  <- internal/components/persona/inject_test.go:501
"## Persona Voice"  <- internal/components/uninstall/cleaners_test.go:122 (TestRemoveMarkdownSections_RemovesSlimResidualPersonaViaMarkerNotFingerprint)
```

## 4. Relations

- `claude/output-style-neutral.md`: installed alongside; owns everything behavior 12 points at, and already states behaviors 2-9.
- `claude/rule-commits.md`: behavior 1 for the user scope.
- `generic/persona-neutral.md`: the full version this was cut from.

## 5. Size today

23 lines, 270 words, 1,610 bytes. Always loaded in workspace-scope installs only.

## 6. Observations

- Behaviors 2-9 repeat the output style, which is loaded in the same session. Only behaviors 1, 10, 11 and 12 are unique here, and 12 is a pointer.
- Behavior 11 duplicates Claude Code's native skill listing behavior.
- The user scope gets none of behaviors 10 and 11; if they matter they are missing there, and if they do not they can go here too. Owner decision.
- Eval ideas: in a workspace install, (a) a commit message has no attribution trailer; (b) the session does not answer twice-as-long because the same length rule is present in two places (regression check after consolidation).

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/components/golden_test.go` | deleted; rewritten as `internal/components/installed_golden_test.go` (`tests-k5.md`) |
| `internal/components/persona/inject_test.go` | deleted; covered by `internal/components/persona/persona_contract_test.go` |
| `internal/components/persona/rules_test.go` | deleted; covered by `internal/components/persona/persona_contract_test.go` |
| `internal/components/uninstall/cleaners_test.go` | deleted; covered by `internal/components/uninstall/uninstall_contract_test.go` |

It also names 5 test functions that no longer exist, removed with the deleted files or renamed by the rewrite: `TestInjectClaudeNeutralWritesResidualPersonaWithoutRegionalLanguage`, `TestInjectClaudeWritesSectionWithRealContent`, `TestInjectNeutralIdempotentWithManagedSections`, `TestPersonaContentResidualDispatchAllAgents`, `TestRemoveMarkdownSections_RemovesSlimResidualPersonaViaMarkerNotFingerprint`.
