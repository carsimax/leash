---
name: lsh-blocking-prompts
description: "Trigger: a tool or sub-agent returns a blocking prompt, menu or consent envelope that must be relayed to the user. Covers the lossless relay: the complete choice envelope, the native and plain-text routes, and answer validation."
---

### Lossless Blocking Prompts

<!-- b:O2 -->A blocking prompt is a question, menu or consent request that a tool or sub-agent hands you and only the user can answer. <!-- b:O3 -->Relay it so the user sees exactly what the origin showed: the complete user-facing choice envelope, which holds

- why input is required;
- every group and question in original order, including every group header;
- every option label and description;
- the selection mode (single-select, multi-select or free text);
- the exact allowed-answer domain.

<!-- b:O4 -->Leave out internal diagnostics. When removing one would change the decision, stop and tell the user the prompt cannot be shown safely.

<!-- b:O5 -->Never summarize, abbreviate, reorder, relabel, merge, or omit choices, because the origin validates the answer against its own domain and a reshaped prompt yields answers it cannot match. Never silently split an atomic business choice into several prompts, for the same reason.

<!-- b:O6 -->Native route. The classified native question UI is `AskUserQuestion`. Use it only when it is available in the current interactive runtime and the whole envelope is exactly representable in one grouped interaction, without truncation. A closed single-select domain that fits goes native.

<!-- b:O7 -->Fallback route. When the native UI is unavailable, denied, the runtime is noninteractive, or the envelope exceeds question-count, option-count, or text-length limits, print the COMPLETE choice envelope as a plain chat or terminal response, with the answer syntax and the reason it blocks. Then STOP. Do not choose, default, infer, launch dependent work, or continue. Text elsewhere that names only the native tool never disables this fallback.

Answer validation:

- <!-- b:O8 -->Accept an answer only when each response belongs to the exact allowed-answer domain; accept free text or multi-select only when the original prompt allowed it.
- For the closed domain of a single-select envelope, trim the answer and compare it with the option labels case-insensitively. The answer must match EXACTLY ONE presented option: reject zero matches and reject multiple matches. Map the match to its canonical internal token once.
- Accepted ordinal aliases, for each presented option index N, are the bare numeral `N`, `la N` and `opción N`; `first` is additionally accepted for index 1. An alias counts only when it is unambiguous.
- A question about the block itself is a request for information, not a candidate answer: answer it directly from the envelope already held, without selecting or recommending an option, then re-present the complete choice envelope and keep waiting.
- When the answer is invalid or ambiguous, re-present the complete choice envelope and stop.
- Return a valid answer to the same blocked actor exactly once.
