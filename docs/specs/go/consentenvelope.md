# Package `internal/consentenvelope` — behavior specification

Import path: `github.com/gentleman-programming/gentle-ai/v5/internal/consentenvelope`

## 1. Purpose

Carries the generic part of a "blocking consent question" — a typed question
a tool hands to a human (through an agent) when it cannot proceed without a
decision. The generic part is:

- three texts that say why input is needed (headline, reason, value);
- a list of evidence strings;
- exactly two choices (grant, decline), each with an answer token, a human
  label, the effect of choosing it, and one runnable follow-up command;
- an "off path": a documented way out that is not one of the choices.

The package owns only the **completeness** check of such an envelope. Each
consumer keeps its own identity checks (schema, operation, target, command
shape) beside its builder.

Standard library only (`errors`, `fmt`).

### Importers

| Importer file | Identifiers used |
|---|---|
| `internal/cli/review_consent_contract.go` | `Choice` and `OffPath` as targets of **type aliases** (`ReviewIntegrationConsentChoice = consentenvelope.Choice`, `ReviewIntegrationConsentOffPath = consentenvelope.OffPath`), which are serialized to JSON inside the review consent result; `Core` built with a keyed literal (`Headline`, `Reason`, `Value`, `Evidence`, `Choices`, `OffPath`); `Core.Choices` re-sliced to its first two elements; `Core.ValidateCompleteness` called with the tokens `"granted"` and `"declined"`, its error returned unchanged |

Because the CLI aliases these types and marshals them, the JSON keys of
`Choice` and `OffPath` are shipped contract bytes pinned by versioned fixture
files in the review-integration contract tests. They must not change, and the
field order must not change (it fixes the key order of the encoded output).

## 2. Exported API

```go
type Choice struct {
	Answer     string `json:"answer"`
	Label      string `json:"label"`
	Effect     string `json:"effect"`
	Invocation string `json:"invocation"`
}

type OffPath struct {
	Note    string `json:"note"`
	Command string `json:"command"`
}

type Core struct {
	Headline string
	Reason   string
	Value    string
	Evidence []string
	Choices  []Choice
	OffPath  OffPath
}

func (core Core) ValidateCompleteness(grantedAnswer, declinedAnswer string) error
```

- `Core` has no JSON tags (it is never serialized) and its zero value is
  intentionally invalid.
- `ValidateCompleteness` has a **value receiver**; callers invoke it on
  non-addressable and addressable values alike.
- No exported constants, variables or functions.
- The test file (`envelope_test.go`, internal package) defines its own helper
  `validCore`; the implementation must not declare a package-level identifier
  with that name. No unexported identifier of the package is used by tests.

## 3. Behavior

### 3.1 `ValidateCompleteness(grantedAnswer, declinedAnswer)`

Pure function of the receiver and the two arguments: no I/O, no mutation of
the receiver's slices, safe for concurrent use. Returns `nil` when the
envelope is complete, otherwise a plain error (not wrapping anything, no
sentinel) describing the **first** failed rule. Rules are evaluated in this
order:

| # | Rule | Error text when violated |
|---|---|---|
| 1 | `Headline`, `Reason` and `Value` are all non-empty, and `Evidence` is not nil | `consent question must state why input is required` |
| 2 | There are exactly two choices; the first one's `Answer` equals `grantedAnswer` and the second one's equals `declinedAnswer` | `consent question requires exactly the granted and declined choices` |
| 3 | For each choice in order: `Label` and `Effect` are non-empty … | `consent choice "<answer>" is incomplete` |
| 4 | … and then `Invocation` is non-empty (checked per choice, after that choice's rule 3) | `consent choice "<answer>" does not name a runnable invocation` |
| 5 | `OffPath.Note` and `OffPath.Command` are both non-empty | `consent question must document the deliberate off path` |

Details:

- "Non-empty" means length greater than zero; whitespace-only text passes.
  No trimming, no content validation.
- `Evidence` may be an empty non-nil slice (it must encode as `[]`, never as
  `null`, in the consumer's JSON); only `nil` is rejected. Its elements are
  not inspected.
- `<answer>` is the offending choice's `Answer`, rendered with Go `%q`
  quoting (double quotes, Go escapes).
- Rules 3 and 4 are interleaved per choice: the first choice's label/effect,
  then its invocation, then the second choice's label/effect, then its
  invocation. So a first choice lacking an invocation is reported before a
  second choice lacking a label.
- The answer comparison is exact string equality with whatever the caller
  passes; the package has no built-in tokens. Passing equal tokens for both
  arguments is not rejected.
- Swapped order (decline first) violates rule 2.

Examples (tokens `"granted"`, `"declined"`):

| Envelope | Result |
|---|---|
| All fields filled, `Evidence: []string{}`, choices `granted` then `declined` | `nil` |
| Zero value `Core{}` | rule 1 error |
| `Evidence: nil`, everything else valid | rule 1 error |
| One choice, or three choices | rule 2 error |
| Choices in order `declined`, `granted` | rule 2 error |
| First choice has empty `Label` | `consent choice "granted" is incomplete` |
| Second choice has empty `Effect` | `consent choice "declined" is incomplete` |
| First choice has empty `Invocation` | `consent choice "granted" does not name a runnable invocation` |
| `OffPath.Note` or `OffPath.Command` empty | rule 5 error |
| Empty headline **and** missing off path | rule 1 error (first rule wins) |

## 4. Data formats

`Core` is not serialized. `Choice` and `OffPath` are serialized by the CLI as
members of a larger object; standalone encodings look like:

```json
{
  "answer": "granted",
  "label": "Grant",
  "effect": "Grants once.",
  "invocation": "lsh example --consent granted"
}
```

```json
{
  "note": "The documented alternative.",
  "command": "lsh example off"
}
```

Key names, key order (declaration order) and the absence of `omitempty`
(empty strings are emitted as `""`) are all part of the contract.

## 5. Test inventory

`envelope_test.go` (internal test package), one test, `TestValidateCompleteness`:

- a fully valid envelope returns `nil`;
- twelve single-field mutations are each rejected (only "an error is
  returned" is asserted, not which one): empty headline, empty reason, empty
  value, nil evidence, one choice, three choices, swapped answer tokens, empty
  label (first choice), empty effect (second choice), empty invocation (first
  choice), empty off-path note, empty off-path command.

Indirect coverage: `internal/cli` review consent tests exercise the method
through the CLI's own validator and pin the JSON bytes of `Choice`/`OffPath`
through versioned fixtures.

Behaviors with no test:

1. The exact text of each of the five error messages.
2. Rule precedence when several rules are violated (first rule wins; per-choice interleaving of rules 3 and 4).
3. The quoted answer token in rule 3/4 messages, including a token needing escapes.
4. Empty but non-nil `Evidence` accepted (covered only implicitly by the valid case); evidence elements not inspected.
5. Whitespace-only fields are accepted.
6. Zero choices / nil `Choices` (rule 2, no panic).
7. Tokens other than `granted`/`declined` supplied by the caller.
8. The receiver is not mutated.
9. JSON encoding of `Choice` and `OffPath` (keys, order, empty strings kept) — add a package-local test so the contract is pinned where the types live.
10. Empty invocation on the second choice; empty effect on the first; empty label on the second.

## 6. Improvement notes

- The five messages are fixed strings (three of them have no dynamic part);
  build them without formatting machinery where nothing is interpolated.
- Keep the method a value-receiver pure function; do not add normalization
  (trimming, defaulting `Evidence` to an empty slice) — the nil check exists
  to surface a construction bug in the consumer.
- The current source carries a trailing marker comment of the form
  `// refusal:by-design world-action: <reason>` on each error-producing line.
  The refusal ratchet test only scans `internal/cli` and
  `internal/reviewtransaction`, so the markers are not enforced for this
  package; nevertheless keep an equivalent marker on each error site so the
  package stays consistent if the ratchet's scope is ever widened. Reason to
  state, in your own words: the envelope is produced and validated by the
  same program, so the fix for a failure is a code change, not a command a
  user could run.
- Hazard: the consumer truncates `Choices` to two before calling when a
  third, review-specific choice exists. The method must therefore keep
  demanding exactly two and must not grow knowledge of a third choice.
- Do not reorder struct fields or rename tags for tidiness; fixture bytes
  depend on them.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/consentenvelope/envelope_test.go` | deleted; covered by `internal/consentenvelope/envelope_contract_test.go` |
