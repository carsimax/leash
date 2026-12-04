---
name: cognitive-doc-design
description: "Trigger: write a guide, README, RFC, onboarding or architecture doc, PR description. Shape docs to cut reader load: answer first, then detail in layers."
license: Apache-2.0
metadata:
  author: gentleman-programming
  version: "1.0"
---

## When to Use

Apply this skill when you write or review:

- a PR description or review note;
- a contributor or maintainer guide;
- an architecture, workflow or onboarding doc;
- any doc dense enough that readers will skim it.

## Core Patterns

Readers skim, so shape each doc around what they need first.

| Pattern | Apply it by |
|---|---|
| Lead with the answer | Opening paragraph states the outcome, the audience and the reason before any background |
| Progressive disclosure | Put the common path on top and push edge cases and history into later sections |
| Chunking | One idea per section; split a section that holds two decisions |
| Signposting | Headings that name the content ("Rollback steps"), plus a pointer to what comes next |
| Recognition over recall | Tables, checklists and templates, so readers pick instead of remember |
| Empathy for the reviewer | Say what to look at first and what is out of scope |

## Documentation Shape

Use this shape when the repository has no stronger template:

1. An outcome-oriented title.
2. One paragraph that covers what, for whom and why.
3. `## Quick path`: three numbered steps, the last one a verification.
4. `## Details`: a Topic / Decision table.
5. `## Checklist`.
6. `## Next step`.

## PR and Review Docs

- Open with what to review first and what is out of scope.
- Link the previous and the next PR when the change is chained.
- Give each decision its own section.
- End with an acceptance checklist the reviewer can tick.

## Commands

- `git diff --name-only -- '*.md'` lists the docs a change touched.
- `gh pr view <PR_NUMBER> --json additions,deletions,changedFiles` gives the size of a PR for the scope statement.
