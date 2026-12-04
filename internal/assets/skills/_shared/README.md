# Shared ODD references

This directory holds references shared by several skills and by the orchestrator. They are plain Markdown files read by path. This is not an invokable skill and has no `SKILL.md`.

`provider-defect-report.md` is the one file with skill frontmatter (`lsh-provider-defect-report`); the frontmatter lets it be read by path, and nothing invokes it from here.

## Contents

- `README.md`: this index.
- `persistence-contract.md`: what organic work persists, when, and how a worker uses it.
- `engram-convention.md`: task document naming, the Engram mirror, readback and recovery.
- `skill-resolver.md`: how a delegator picks skills and injects their paths into a handoff.
- `research-lifecycle.md`: optional research and product discovery.
- `review-ledger-contract.md`: the review execution contract and stop codes.
- `verify-method.md`: the method an independent verifier follows.
- `lsh-orchestrator-sections.md`: the section bodies the orchestrator template pulls in by name.

## Deployment

Install and sync copy every reference into each compatible skill root. They remove only an obsolete `_shared/SKILL.md`, and never delete a file you added.
