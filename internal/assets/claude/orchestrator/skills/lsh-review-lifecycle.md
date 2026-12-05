---
name: lsh-review-lifecycle
description: "Trigger: a change needs native review (lsh review assess reports review_due, or the user asks for a review), review consent, lens selection, capture, correction or acknowledgement comes up, or the user asks to stop or resume receipt-driven development. Holds the orchestrator's complete native review lifecycle: entry rule, the preferred driver lsh review run, lenses, the atomic lifecycle, capture and correction, consent and immutable inspection, delivery policy and concurrent reviewers."
---

#### Review Execution Contract

{{LSH_REVIEW_CONTRACT_BEFORE_STOP_CODES}}

### Continue after a stop reason code

On demand: when a review transition returns `stop`, invoke skill `lsh-review-stop-codes`.

{{LSH_REVIEW_CONTRACT_AFTER_STOP_CODES}}

### Receipt-driven development is user-owned

<!-- b:G29 -->The user controls receipt-driven development with a switch: `lsh review mode enable|disable|status`.

- <!-- b:G30 -->It is **on by default and opt-out**. An unset preference permits review without recording a user decision, an explicit global or clone-local OFF still wins, and candidate consent stays separate from the mode default.
- <!-- b:G31 -->`status` is read-only: it reports the deciding source and the effective mode and changes nothing. A `default` deciding source means nobody has chosen, so the effective mode is on.
- <!-- b:G32 -->When the user asks to stop using receipt-driven development, run `disable`. Do not argue, do not work around it, and do not propose alternatives first.
- <!-- b:G33 -->While it is disabled, keep working through the ODD protocol and bounded writers: do not start reviews, do not retry, do not reactivate it, and do not fall back to any retired path.
- <!-- b:G34 -->Delivery under a disabled switch follows ordinary repository policy and reports `disabled/unmanaged`, never a fabricated approval.
- <!-- b:G35 -->Never toggle the mode automatically or persist a preference just because the default is on, and never enable receipt-driven development on the user's behalf unless the user explicitly asks for it.
