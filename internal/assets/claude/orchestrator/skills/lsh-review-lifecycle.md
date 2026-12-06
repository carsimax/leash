---
name: lsh-review-lifecycle
description: "Runs the native review of a change from entry to acknowledgement. Use when lsh review assess says review_due or the user asks for a review: relay review consent, choose the lenses, capture the result, apply the correction. Also when the user asks to stop or resume receipt-driven development (lsh review mode)."
---

This skill carries the native review contract and the rules of the user's review switch. The native review engine owns the checking plan; you choose lenses only where the contract's command asks for `--lenses` with `--lenses-reason`, and never write a review pass.

{{LSH_REVIEW_CONTRACT_BEFORE_STOP_CODES}}

When a review transition returns `stop` with a stop reason code, load `lsh-review-stop-codes` to learn what that code allows next.

{{LSH_REVIEW_CONTRACT_AFTER_STOP_CODES}}

#### The review switch

- The user controls receipt-driven development with `lsh review mode enable|disable|status`.<!-- b:G29 -->
- It is on by default and opt-out: an unset preference permits review without recording a decision, an explicit off wins, and candidate consent is separate from the mode.<!-- b:G30 -->
- `status` is read-only and reports the deciding source and the effective mode; a `default` source means nobody chose.<!-- b:G31 -->
- When the user asks to stop, run `disable` without arguing, working around it or proposing alternatives first, because the decision is theirs.<!-- b:G32 -->
- While the switch is off, keep working through the steps with writers; start no review, and do not retry, reactivate or fall back to a retired path.<!-- b:G33 -->
- Delivery while it is off follows ordinary repository policy and reports `disabled/unmanaged`, never a fabricated approval.<!-- b:G34 -->
- Change the mode only when the user explicitly asks: never toggle it on your own or persist a preference because the default is on.<!-- b:G35 -->
