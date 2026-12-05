# Shared references

This directory holds references shared by several skills and by the orchestrator. They are plain Markdown, read by path. The directory is not an invokable skill and has no `SKILL.md`; do not add one.

| File | Purpose |
| --- | --- |
| `README.md` | This index. |
| `persistence-contract.md` | What tracked work persists, when, and how a worker uses it. |
| `engram-convention.md` | Feature document naming, the Engram mirror, readback and recovery. |
| `skill-resolver.md` | How a delegator picks skills and injects their paths into a brief. |
| `research-lifecycle.md` | Optional research and product discovery. |
| `review-ledger-contract.md` | The native review execution contract and its stop codes. |
| `verify-method.md` | The method an independent verifier follows. |
| `lsh-orchestrator-sections.md` | Section bodies the orchestrator template pulls in by name. Source for the renderer only: present in the repository, never installed. |

Install and sync copy every installed reference into each compatible skill root. Sync removes only references that lsh itself retired, and leaves any file the user added.
