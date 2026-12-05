---
name: cognitive-doc-design
description: "Trigger: write a guide, README, RFC, onboarding or architecture doc, PR description. Shapes docs so they are easy to read and reviewers can follow them."
license: MIT
metadata:
  author: Maximiliano Carsi
  version: "1.0"
---

# Cognitive Doc Design

Produces a document a skimming reader can use: what they need first comes first, and nothing has to be held in mind to follow it.

## Activation Contract

Applies when writing or reviewing a guide, README, RFC, onboarding or architecture document, workflow description, PR description or review note. It does not apply to code comments, short chat answers, or edits that involve no structure decision, such as fixing a typo.

## Hard Rules

- A format the user specified, or a template the repository already uses for that kind of document, wins over the default shape below; apply the patterns inside it.
- Organize around what the reader needs first, not around the order in which the work happened, because most readers stop after the first screen.

## Decision Gates

Apply each pattern where its symptom shows:

| Pattern | Symptom | What the document does |
|---|---|---|
| Answer first | background precedes the point | the opening paragraph gives the outcome, who it is for and why |
| Progressive disclosure | edge cases interrupt the main path | the common path sits at the top; edge cases and history come later |
| Chunking | a section carries two ideas | one idea per section; a section holding two decisions is split |
| Signposting | headings such as "Notes" or "Misc" | each heading names its content, for example "Rollback steps", and the text says what comes next |
| Recognition over recall | the reader must remember options or steps | a table, checklist or template lets the reader choose instead of remember |
| Reviewer empathy | a reviewer cannot tell where to start | the text says what to look at first and what is out of scope |

## Execution Steps

For a document, when no user format or repository template applies, use this shape:

1. A title that names the outcome.
2. One paragraph: what, for whom, why.
3. `## Quick path`: three numbered steps, the last one a verification. Three is short enough to hold in mind; if the path needs more, group steps instead of lengthening the list.
4. `## Details`: a two-column table of topic and decision.
5. `## Checklist`.
6. `## Next step`.

For a PR description or review note:

1. Open with what to review first and what is out of scope.
2. When the change is part of a chain, link the previous and the next PR.
3. Give each decision its own section.
4. End with an acceptance checklist the reviewer can tick.

Helper commands:

- `git diff --name-only -- '*.md'` lists the documents a change touched.
- `gh pr view <PR_NUMBER> --json additions,deletions,changedFiles` gives a PR's size for its scope statement. It reads from the remote, so run it only when remote access is already authorized; otherwise take the size from `git diff --stat`.

## Output Contract

Deliver the document, and report which shape was used (user format, repository template or the default) and what was left out of scope.
