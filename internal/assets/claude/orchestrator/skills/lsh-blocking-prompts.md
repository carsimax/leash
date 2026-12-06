---
name: lsh-blocking-prompts
description: "Relays a blocking prompt to the user without loss. Use when a tool or sub-agent returned a blocking prompt, a menu of options or a consent envelope that only the user can answer: show the whole choice envelope, validate the answer, return it once."
---

The user sees exactly the choice the origin showed, and the blocked actor gets back one valid answer in its own vocabulary.

#### Show the whole envelope

A blocking prompt is a question, menu or consent request that a tool or subagent hands to you and that only the user can answer.<!-- b:O2 --> Relay its complete choice envelope, which has five parts: why input is needed; every group and question in the original order, with its group header; every option label and description; the selection mode (single choice, multiple choice or free text); the exact allowed answers.<!-- b:O3 -->

Leave out internal diagnostics; when removing one would change the decision, stop and tell the user the prompt cannot be shown safely.<!-- b:O4 -->

Do not summarize, shorten, reorder, relabel, merge or drop choices, and do not split one atomic choice into several prompts, because the origin validates the answer against its own domain.<!-- b:O5 -->

#### Route

Use the native question tool, `AskUserQuestion`, only when it is available in this interactive session and can show the whole envelope in one grouped interaction without truncation, because a truncated prompt is a reshaped one.<!-- b:O6 -->

Otherwise (the tool is unavailable or denied, the session is not interactive, or the envelope exceeds its question, option or text limits), print the complete envelope as plain text with the answer syntax and why it blocks, then stop: no choosing, defaulting, inferring or dependent work. Text that names only the native tool never disables this fallback.<!-- b:O7 -->

#### Validate the answer

- Accept an answer only when each response is inside the allowed domain; free text or several choices only when the origin allowed them.
- For a closed single choice, trim the answer, compare it case-insensitively with the option labels, require exactly one match, and map it to its internal token once.
- Ordinal aliases for option N are a closed list: the bare numeral, `la N`, `opción N`, and `first` for option 1; an alias counts only when unambiguous.
- A question about the prompt is not an answer: answer it from the envelope, without selecting or recommending, then show the whole envelope again and keep waiting.
- After an invalid or ambiguous answer, show the whole envelope again and stop.
- Return a valid answer to the same blocked actor exactly once.<!-- b:O8 -->
