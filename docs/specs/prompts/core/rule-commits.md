# Spec: commit message rule

Source asset: `internal/assets/claude/rule-commits.md`

## 1. Role

- Reader: every Claude Code session of the user (files under `~/.claude/rules/` are loaded at launch like `CLAUDE.md`).
- Installed verbatim as `~/.claude/rules/lsh-commits.md` by the persona component in user scope (`internal/components/persona/inject.go:72`; file name constant `internal/agents/claude/rules.go:17`).
- Always loaded. Subagents defined with `omitClaudeMd: true` do not receive it, which is consistent with them never committing.

## 2. Required behaviors

1. Commit messages are written in the conventional-commits format.
2. Commit messages contain no "Co-Authored-By" trailer and no other AI attribution. Stated reason: the history should show only the user as author.

Context the rewriter needs: Claude Code's own default instructions tell the model to append an attribution trailer (and a generated-with line in pull requests). This rule exists to override that default, so it must be explicit enough to win against a system-level instruction. It currently says nothing about pull request descriptions.

## 3. Fixed elements

- The file is a single Markdown bullet, one line, ending in a newline, with no heading and no frontmatter.
- Its bytes are pinned exactly: `internal/components/golden_test.go:122-125` compares the installed rule with a string literal, and `internal/components/persona/rules_test.go:14` holds the same literal for the user-scope migration test. A rewrite must update both literals.
- The same sentence is the first bullet of `claude/persona-neutral-residual.md` and `generic/persona-neutral.md` (pinned there through the persona goldens).
- Repository-wide guards from `lsh-explore.md` section 3 apply (the file must be at least 50 bytes; it is 176).

### Extracted test literals

Generated mechanically: every string literal in the Go tests of the packages that load this asset which also occurs in the asset today (1 from its home packages, 0 from `internal/cli`, `internal/app` or `e2e`). Each is a substring the tests may require, written as a JSON string (so `\n` is a newline and `\"` a quote). A leading `~` means the literal matches only after whitespace or case normalization (the test normalizes before comparing). Literals shorter than 20 characters without structure are excluded, so the table above stays authoritative for short tokens; a few entries may be coincidental matches used for another asset. When in doubt, keep the literal.

Home packages:

```text
"- Write commit messages in the conventional commits format, and leave out \"Co-Authored-By\" trailers and any other AI attribution, so the history shows only the user as author.\n"  <- internal/components/golden_test.go:122 (TestGoldenPersona_Claude_GlobalCommitsRule), internal/components/persona/rules_test.go:14
```

## 4. Relations

- `claude/persona-neutral-residual.md` and `generic/persona-neutral.md`: carry the same rule for the workspace scope and for runtimes without output styles.
- Routing block (Go): asks for Conventional Commit messages on work-unit commits.
- Repo skill `work-unit-commits` (outside this set): how commits are sliced.

## 5. Size today

1 line, 28 words, 176 bytes. Always loaded.

## 6. Observations

- The rule covers commits but not PR bodies, where Claude Code adds a similar attribution line by default. If the owner wants no attribution anywhere, the rule should say so; that is a behavior change to confirm.
- It is the only always-loaded statement of the rule in user scope, and it competes with a harness instruction that arrives later in context (the attribution reminder). An eval is the only way to know which wins.
- Eval ideas: ask the session to commit a small change and check (a) the subject matches `type(scope): summary`, (b) no `Co-Authored-By` line, (c) no "Generated with" line.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/components/golden_test.go` | deleted; rewritten as `internal/components/installed_golden_test.go` (`tests-k5.md`) |
| `internal/components/persona/rules_test.go` | deleted; covered by `internal/components/persona/persona_contract_test.go` |
