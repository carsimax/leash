# Package `internal/reviewerprovider` — behavior specification

Import path: `github.com/gentleman-programming/gentle-ai/v5/internal/reviewerprovider`

Source files today: `capture_runtimes.go`, `claude_adapter.go`, `contract.go`,
`invocation.go`, `runtimes.go`, `transport_failure.go`. Package name
`reviewerprovider`.

## 1. Purpose

The narrow boundary between the review engine (which owns prompts, schemas,
admission and retries) and the host that actually runs a reviewer model. It
holds four things:

1. **Role contracts** — a closed table of three reviewer roles (`lens`,
   `refuter`, `targeted-validator`), each with its request and result schema
   identifiers, the result JSON Schema text, a storage slot name, required
   capabilities, a prompt instruction and an output size limit.
2. **Runtime registry** — the closed list of runtime identities the review
   boundary admits (today only `claude-code`), the per-runtime context budget,
   and whether a runtime runs the reviewer inside the capture command.
3. **Invocation** — an opaque, copy-on-every-boundary carrier for prompt
   bytes, and the one-method `Adapter` interface a host implements.
4. **Claude adapter** — runs the `claude` binary as an isolated, tool-less
   one-shot process with the prompt on standard input and returns its standard
   output untouched.

Dependencies:

| Package | Used for |
|---|---|
| `internal/model` | `AgentID`, `AgentClaudeCode`, `ClaudeModelAlias` (`Valid`, `String`), `ClaudeEffort`, `ClaudeEffortDefault`, `ClaudeEffortAllowedForModel` |
| standard library | `os/exec`, `os`, `bytes`, `context`, `fmt`, `slices`, `strings` |

The package must not import `internal/cli` or `internal/reviewtransaction`
(both import it), and the adapter file must not import any package whose path
contains `json` or `parser` (section 5).

### Importers and the identifiers they use

| Importer | Identifiers |
|---|---|
| `internal/cli/review_provider.go` | `Contract`, `ContractFor`, `Invocation`, `NewInvocation`, `Role`, `RoleLens`, `RoleRefuter`, `RoleTargetedValidator`, `TransportCapability` |
| `internal/cli/review_provider_runtime.go` | `Adapter`, `CapturesInProcess`, `ClaudeAdapter` (fields `Model`, `Effort` set by the caller), `NewClaudeAdapter`, `Contract`, `TransportCapability` |
| `internal/cli/review_provider_roles.go` | `Invocation`, `NewInvocation`, `RefuterProbeInstruction`, `RefuterProbeUnavailableNote`, `Role`; reads `Contract.PromptInstruction`, `Contract.ResultLimit` |
| `internal/cli/review_provider_correction.go`, `review_provider_role_capture.go` | `Adapter`, `Invocation` (`WithPrompt`, `Prompt`), `RoleRefuter` |
| `internal/cli/review_facade.go`, `review_next_transition.go` | `RoleRefuter`, `RoleTargetedValidator` |
| `internal/cli/review_lens_context.go` | `RuntimeContextBudget`, `SeverityRules` |
| `internal/cli/review_schema.go` | `RefuterResultSchema`, `TargetedValidatorResultSchema` (wrapped as `json.RawMessage`) |
| `internal/reviewtransaction/reviewer_envelope.go` | `LensResultSchema` (re-exported as an untyped string constant `ReviewerResultSchema`) |
| `internal/components/reviewassets/contract.go` | `RegisteredRuntime` |
| tests in `internal/cli`, `internal/app` | `Adapter`, `Contract` (struct literals with field names), `Invocation`, `NewInvocation`, `ClaudeAdapter`, `LensResultSchema`, `RegisteredRuntime`, `RegisteredRuntimeIdentities`, the three roles |

`LensResultSchema`, `RefuterResultSchema` and `TargetedValidatorResultSchema`
are used in constant expressions and `json.RawMessage(...)` conversions, so
they must stay **untyped string constants**. Tests build `Contract` values
with keyed fields, so the field names are contract.

## 2. Exported API

```go
// roles and contracts
type Role string
const (
	RoleLens              Role = "lens"
	RoleRefuter           Role = "refuter"
	RoleTargetedValidator Role = "targeted-validator"
)
const TransportCapability = "lsh.provider-transport/v1"

const LensResultSchema              = `...` // appendix A.1
const RefuterResultSchema           = `...` // appendix A.2
const TargetedValidatorResultSchema = `...` // appendix A.3
const SeverityRules                 = "..." // section 3.4

type Contract struct {
	ID                   string
	Role                 Role
	RequestSchemaID      string
	ResultSchemaID       string
	ResultSchema         []byte
	StorageSlot          string
	RequiredCapabilities []string
	PromptInstruction    string
	ResultLimit          int
}
func Contracts() []Contract
func ContractFor(role Role) (Contract, error)

func RefuterProbeUnavailableNote(agent model.AgentID) string
func RefuterProbeInstruction(agent model.AgentID) string

// runtimes
const ApprovedRuntimeContextBudget = 200 << 10 // 204800, untyped integer
func RuntimeContextBudget(agent model.AgentID) int
func CapturesInProcess(agent model.AgentID) bool
func RegisteredRuntimeIdentities() []string
func RegisteredRuntime(agent model.AgentID) bool

// invocation
type Invocation struct { /* unexported prompt bytes */ }
func NewInvocation(prompt []byte) Invocation
func (invocation Invocation) WithPrompt(prompt []byte) Invocation
func (invocation Invocation) Prompt() []byte

type Adapter interface {
	Review(context.Context, Invocation) ([]byte, error)
}

// Claude adapter
type ClaudeAdapter struct {
	LookPath func(string) (string, error)
	Model    model.ClaudeModelAlias
	Effort   model.ClaudeEffort
	// plus one unexported field, see below
}
func NewClaudeAdapter() *ClaudeAdapter
func (adapter *ClaudeAdapter) Review(ctx context.Context, invocation Invocation) ([]byte, error)
```

`Invocation` is a plain value type (copied by assignment, comparable only by
its accessor). `Review` has a pointer receiver; `*ClaudeAdapter` satisfies
`Adapter`, `ClaudeAdapter` does not.

Error messages (all built with `fmt.Errorf`; no sentinel values):

| Message | From |
|---|---|
| `unsupported reviewer provider role "<role>"` (`%q` of the role) | `ContractFor` |
| `claude reviewer transport unavailable: <cause>` (cause wrapped) | `Review`, binary lookup failed |
| `claude reviewer transport unavailable: create scratch directory: <cause>` (wrapped) | `Review`, temporary directory could not be created |
| `claude reviewer transport failed: <cause>: <detail>` (cause wrapped, e.g. `exit status 1`) | `Review`, the process failed to start or exited non-zero |

### Unexported identifiers the package's own tests use (must exist, same shape)

| Identifier | Shape | Contract |
|---|---|---|
| `commandContext` | field of `ClaudeAdapter`: `func(context.Context, string, ...string) *exec.Cmd` | The process factory `Review` uses. `nil` means `exec.CommandContext`. `NewClaudeAdapter` sets it to `exec.CommandContext`. Tests set it in keyed struct literals to redirect the launch to a helper process; it receives the resolved binary path and the full argument vector (3.6). |

No other unexported identifier is referenced by a test, and no test reassigns
a package-level variable.

### Names declared by test files (do not reuse in non-test code)

Internal package (`reviewerprovider`): `claudeAdapterHelperEnvironment`,
`claudeAdapterPromptPathEnvironment`, `claudeAdapterArgumentsPathEnvironment`,
`severityRulePhrases`, `observableHarmRulePhrases`,
`refuterHarmDecisionPhrases`, `reviewerAdapterImplementations`,
`reviewerProviderProductionSources`, `reviewerAdapterInventoryViolations`,
`reviewerAdapterClassificationValid`, `receiverTypeName`,
`reviewerAdapterImplementation`, `reviewerAdapterSourceViolations`,
`invocationPromptCall`, `promptAlias`, `testAdapter`. External package
(`reviewerprovider_test`): everything prefixed `contract` in
`reviewerprovider_contract_test.go`.

### `.deadcode-baseline.txt`

Names `internal/reviewerprovider/runtimes.go	RegisteredRuntimeIdentities`:
the function is reachable only from tests. Keep it in a file named
`runtimes.go`, or update the baseline with the move.

## 3. Behavior

### 3.1 Runtime registry

- The registry is the list `["claude-code"]`. It is closed: nothing adds to it
  at run time.
- `RegisteredRuntimeIdentities()` returns a **new** slice each call with the
  registered identities in lexical order. Mutating it changes nothing.
- `RegisteredRuntime(agent)` is true only when `string(agent)` equals a
  registered identity byte for byte. No trimming, no case folding:
  `"Claude-Code"`, `"claude-code "`, `"claude"` and `""` are false.
- `CapturesInProcess(agent)` is true only for `model.AgentClaudeCode`
  (`"claude-code"`), with the same exact matching; false for everything else,
  including the empty identity.
- `RuntimeContextBudget(agent)` returns `ApprovedRuntimeContextBudget`
  (204800) for **every** argument, registered or not, including `""`.

### 3.2 Role contracts

`Contracts()` returns three entries in this order:

| Field | lens | refuter | targeted-validator |
|---|---|---|---|
| `ID` | `lens` | `refuter` | `targeted-validator` |
| `Role` | `RoleLens` | `RoleRefuter` | `RoleTargetedValidator` |
| `RequestSchemaID` | `lsh.review-lens-context/v1` | `lsh.review-provider-refuter-request/v1` | `lsh.review-targeted-validation-request/v1` |
| `ResultSchemaID` | `https://lsh.dev/schema/review/reviewer/v1` | `https://lsh.dev/schema/review/refuter/v1` | `https://lsh.dev/schema/review/validator/v1` |
| `ResultSchema` | bytes of `LensResultSchema` | bytes of `RefuterResultSchema` | bytes of `TargetedValidatorResultSchema` |
| `StorageSlot` | `selected-lens` | `transaction-refuter-batch` | `correction-targeted-validator` |
| `RequiredCapabilities` | `[TransportCapability]` | same | same |
| `PromptInstruction` | empty | section 3.5 | section 3.5 |
| `ResultLimit` | `4 << 20` (4194304) | same | same |

- `ID` always equals `string(Role)`.
- Each call returns fresh copies: the outer slice, every `ResultSchema` byte
  slice and every `RequiredCapabilities` slice are new, so a caller that
  mutates what it received cannot affect a later call.
- `ContractFor(role)` returns the entry whose `Role` equals `role` exactly
  (also a fresh copy), or the zero `Contract` and
  `unsupported reviewer provider role "<role>"` (`""`, `"Lens"` and any other
  string fail).

### 3.3 Result schemas

The three schema constants are a published wire format: `internal/cli` serves
them, the review engine validates reviewer output against them, and they are
embedded in the prompts reviewers receive. Their **bytes are contract** (the
contract test pins a SHA-256 of each) and are given verbatim in appendix A.
Shape facts a reader can rely on without the appendix:

- All three are JSON Schema draft 2020-12 documents with `$schema`
  `https://json-schema.org/draft/2020-12/schema`, an `$id` equal to the
  role's `ResultSchemaID`, a `title`, `"type": "object"`,
  `"additionalProperties": false` and an `examples` array.
- `LensResultSchema` is multi-line (two-space indentation, one property per
  line); the other two are single-line compact JSON with no whitespace
  between tokens.
- Top-level `required`: lens `inspection`, `findings`, `evidence`; refuter
  `refuter_request_hash`, `results`; validator
  `targeted_validation_request_hash`, `correction_target_identity`,
  `original_criteria`, `correction_regression`, `follow_ups`.
- The validator schema's description of `check.passed` contains the sentence
  `true means the named check passed; false means the named check failed.`
  (an existing test looks for it).

### 3.4 `SeverityRules`

One paragraph of English prose, no line break, shared by three surfaces (the
lens context instruction built in `internal/cli`, the installed reviewer agent
bodies, and the refuter instruction below). It is prompt text: the wording is
free except for the phrases tests pin. It states, in this order:

1. A BLOCKER or CRITICAL finding must be caused by the change (the behavior
   does not already happen at the baseline) and reachable with realistic
   input.
2. Behavior that existed at the baseline and was not asked to change, and
   failures needing out-of-domain values, are at most WARNING.
3. Silently ignoring an explicit option or argument while reporting success,
   and unrequested changes to existing command output or messages, are
   severe (BLOCKER or CRITICAL).
4. A severe finding must also name its observable harm: a concrete violation
   of the requested behavior, or a regression on input or state valid at the
   baseline.
5. Being outside the named scope, or differing only for input, state or
   features the baseline did not support, is not harm by itself and is at
   most WARNING unless such a violation or regression is also shown.
6. An unrequested change that breaks valid baseline behavior is a regression
   even when nothing prohibited it; a requested change is not a regression
   merely because results differ from the baseline.

Phrases that must appear verbatim in `SeverityRules` (checked here and, through
the rendered lens block, in `internal/cli`):

```text
must be caused by this change
does not already happen at the baseline
reachable with realistic input
was not asked to change
out-of-domain values
at most WARNING
ignoring an explicit option or argument while reporting success
unrequested changes to existing command output or messages
must also name its observable harm
a concrete violation of the requested behavior
a regression on input or state that was valid at the baseline
is not harm by itself and is at most WARNING
at most WARNING unless the finding also shows a concrete violation of the requested behavior or a regression on input or state that was valid at the baseline.
is a regression even when nothing prohibited it
is not a regression merely because its results differ from the baseline
```

### 3.5 Prompt instructions

`internal/cli` builds a role prompt as
`<instruction>` + role-specific additions + `"\n\nInput:\n"` + request JSON +
`"\n\nOutput schema:\n"` + schema, and its tests split the prompt at the
first `"\n\nInput:\n"`. Neither instruction may contain that marker.

**Refuter** (`RoleRefuter`): two paragraphs separated by one blank line
(`"\n\n"`), no trailing newline.

- Paragraph 1 sets the role: a detached, read-only refuter for exactly one
  transaction-wide batch of deterministic and inferential severe claims; it
  returns exactly one outcome (`corroborated`, `refuted` or `inconclusive`)
  for every supplied claim, adds no findings, modifies nothing, returns
  exactly one JSON object with no prose, echoes the input `request_hash` as
  `refuter_request_hash`, and is told that native Go alone applies the result.
- Paragraph 2 **starts with the full text of `SeverityRules`**, then one
  space, then the decision rule: refute a BLOCKER or CRITICAL claim that fails
  those conditions (not caused by the change, not reachable with realistic
  input, no observable harm, or capped at WARNING by the rules); and
  `inconclusive` is not a downgrade, because it still opens a correction, so
  it is returned only when the supplied evidence cannot decide.

Pinned phrases (verbatim): every `SeverityRules` phrase above, plus
`deterministic and inferential`,
`Echo the input request_hash as refuter_request_hash.`,
`Refute a BLOCKER or CRITICAL claim that fails these conditions`,
`it demonstrates no observable harm`,
`Inconclusive is not a severity downgrade: it still opens a correction`,
`only when the supplied evidence cannot decide`.

**Targeted validator** (`RoleTargetedValidator`): five paragraphs separated by
blank lines, no trailing newline. Content, in order:

1. Role: a read-only validator of a targeted fix that evaluates only the
   provider-bound corrected candidate and its frozen causal findings.
2. How to inspect the immutable candidate:
   - the `evidence` array carries frozen tree-to-tree evidence for every path
     in `validation_request.correction_paths`, in the representation a lens
     receives; an authored or dependency-lock path carries its complete patch,
     which is authoritative; a non-lock generated path carries only a metadata
     summary marked `"generated": true` and `"content_omitted": true`, whose
     hunks are not in the input, so the summary alone verifies nothing about
     them;
   - when commands can be run, the same trees are read with the command
     recipe below, every value coming from the input and nowhere else; it is
     used whenever a check depends on a generated path's omitted content;
   - `stat` and `patch` also take `--path-index <n>` (zero-based index into
     `validation_request.correction_paths`); `object` takes the same
     `--path-index` plus `--side base|candidate`; `--lens` and `--order` are
     never passed;
   - that command is the only sanctioned route to the frozen trees: never the
     live worktree, index or HEAD, never another command.
3. Reporting that the candidate could not be inspected is a last resort,
   admissible only after the evidence and (where runnable) the command both
   failed; an inconclusive inspection is never recorded as a failed check;
   a check that depends on omitted generated content with no command
   available carries no verdict and is marked unavailable.
4. An unreachable candidate is reported through each check's `inspection`
   field, never through evidence wording: omit `inspection` when the verdict
   came from reading the trees; otherwise set `inspection.status` to
   `"unavailable"` and `inspection.reason` to the cause. Quoting the
   candidate's own text is ordinary evidence.
5. Output rules: exactly one JSON object, no prose; validate against the
   supplied schema; echo `targeted_validation_request_hash` and
   `correction_target_identity` (copied from `validation_request.request_hash`
   and `validation_request.correction_target_identity`, never from the schema
   example); include `original_criteria` and `correction_regression`, each
   with a boolean `passed` and non-empty evidence; the polarity of both
   `passed` values; when `correction_regression.passed` is false, fill
   `correction_regression.regressions` with one entry per regression (id,
   location, claim, proof_refs), otherwise omit it or use `[]`; always emit
   `follow_ups`; native Go alone decides correction accounting, receipts and
   delivery gates.

The command recipe is syntax and is given exactly (one command, written in
the instruction as inline code on one line):

```text
lsh review inspect-candidate --purpose targeted-validation --lineage <validation_request.lineage_id> --expected-revision <validation_request.expected_revision> --target <validation_request.correction_target_identity> --request-hash <validation_request.request_hash> --repository-context <repository_context> --operation <name-status|numstat|stat|patch|object>
```

Pinned phrases (verbatim, from this package's tests and from
`internal/cli/review_validator_inspection_recipe_test.go`):

```text
"content_omitted": true
Its content hunks are not in this input, so the summary alone never verifies a claim about what those hunks say.
Use it whenever a check turns on a generated path's omitted content, because that content reaches you no other way.
When a check turns on a generated path's omitted content and you cannot run that command, that check carries no verdict: mark it unavailable rather than reading one out of the summary.
Validate your result against the supplied output schema.
Echo targeted_validation_request_hash and correction_target_identity from the input.
Include original_criteria and correction_regression, each with a boolean passed and non-empty evidence.
Set `original_criteria.passed` to true only when every original criterion is met in the corrected candidate; set it to false when any original criterion remains unmet.
Set `correction_regression.passed` to true only when the correction caused no regression; set it to false when you observe a regression.
Always emit follow_ups; use [] when none exist.
```

and the tokens `lsh review inspect-candidate`, `targeted-validation`,
`--purpose`, `--lineage`, `--expected-revision`, `--target`,
`--request-hash`, `--repository-context`, `--operation`, `--path-index`,
`--side`.

Phrases that must **not** appear in the validator instruction:
`already carries the complete frozen tree-to-tree patch` and
``for every path in `validation_request.correction_paths`. It is authoritative corrected-candidate content``.

**Probe note and instruction.**

- `RefuterProbeUnavailableNote(agent)` returns
  `probe unavailable on <agent>`, or
  `probe unavailable on an unspecified runtime` when the identity is the
  empty string. Only the empty string gets the substitute: `" "` yields
  `probe unavailable on  ` followed by that space.
- `RefuterProbeInstruction(agent)` returns one paragraph (no line break) that
  tells the refuter no probe is available on this runtime, that it runs no
  command and decides every claim from the supplied evidence, and that Go
  records the note in the `proof_refs` of every result. The note appears
  inside the paragraph wrapped in double quotes, exactly as
  `RefuterProbeUnavailableNote(agent)` returns it. The paragraph must not
  contain the phrase `one reproducing command`. `internal/cli` appends it to
  the refuter instruction after a blank line.

### 3.6 Invocation

- `NewInvocation(prompt)` stores a copy of `prompt`. Later changes to the
  caller's slice are not seen.
- `Prompt()` returns a new copy on every call. Changing the returned slice
  changes nothing.
- `WithPrompt(prompt)` returns a new `Invocation` holding a copy of `prompt`;
  the receiver is unchanged.
- Bytes are opaque: NUL and invalid UTF-8 pass through unchanged.
- The zero `Invocation`, `NewInvocation(nil)` and `WithPrompt(nil)` all have
  an empty prompt (`len(Prompt()) == 0`).

### 3.7 `ClaudeAdapter`

`NewClaudeAdapter()` returns an adapter whose `LookPath` is `exec.LookPath`,
whose process factory is `exec.CommandContext`, and whose `Model` and `Effort`
are empty.

`Review(ctx, invocation)`:

1. **Find the binary.** Call `adapter.LookPath("claude")` (or
   `exec.LookPath` when the field is nil), exactly once. On error return
   `nil` and `claude reviewer transport unavailable: <cause>`.
2. **Scratch directory.** Create a fresh empty directory with
   `os.MkdirTemp("", "lsh-claude-reviewer-*")` (so under the process
   temporary directory, honoring `TMPDIR`). It is removed recursively when
   `Review` returns, on every path. Failure →
   `claude reviewer transport unavailable: create scratch directory: <cause>`.
3. **Arguments**, in this order:

   ```text
   --print
   --output-format text
   --tools ""                     (an empty argument)
   --permission-mode dontAsk
   --no-session-persistence
   --setting-sources ""           (an empty argument)
   --system-prompt <system prompt>
   --model <alias>                only when adapter.Model.Valid()
   --effort <level>               only with --model, see below
   ```

   - The system prompt is one fixed, non-empty argument held in Go: a short
     statement that the process is an isolated code reviewer whose only
     instructions are those in the user message. Its wording is free.
   - `--model` carries `adapter.Model.String()` (`fable`, `opus`, `sonnet`,
     `haiku`). An empty or unknown alias adds neither `--model` nor
     `--effort`.
   - `--effort` is added only when a valid model was added, the effort is not
     `model.ClaudeEffortDefault` (`""`), and
     `model.ClaudeEffortAllowedForModel(Model, Effort)` is true (today: any
     of `low`, `medium`, `high`, `xhigh`, `max`). An unknown effort adds
     nothing.
   - `--bare` is never passed. The prompt never appears in the arguments.
4. **Launch.** Build the command with the process factory from the resolved
   binary path and the arguments (direct argv, no shell: a path containing
   spaces works). Working directory = the scratch directory. Standard input =
   `invocation.Prompt()`. Standard output and standard error are captured
   separately. The environment is inherited.
5. **Result.**
   - The process ran and exited 0 → return its standard output bytes
     unchanged (no trimming, no decoding) and nil. Standard error is dropped.
   - The process could not start, or exited non-zero → return `nil` and
     `claude reviewer transport failed: <cause>: <detail>`, where `<cause>`
     is the error from running the command (wrapped: `errors.As` finds
     `*exec.ExitError`, `errors.Is` finds `os.ErrNotExist` for a missing
     binary) and `<detail>` is:
     - standard error **as is**, including line breaks, when it contains
       anything other than whitespace;
     - otherwise an excerpt of standard output: trim surrounding whitespace,
       keep only the first line, cut to 512 bytes when longer (dropping a
       multi-byte character the cut splits), then collapse every run of
       whitespace to one space;
     - which is empty when both streams are blank, so the message then ends
       with `: ` (colon, space).

There is no retry, no parsing of the output and no size check here; those
belong to the caller.

Examples of the failure detail:

| stderr | stdout | exit | Error text |
|---|---|---|---|
| ` two\n lines \n` | `ignored` | 3 | `claude reviewer transport failed: exit status 3:  two\n lines \n` |
| ` \n\t` | `\n  Not   logged\tin \nsecond line\n` | 1 | `claude reviewer transport failed: exit status 1: Not logged in` |
| empty | empty | 7 | `claude reviewer transport failed: exit status 7: ` |
| empty | 600 × `a` | 1 | `...exit status 1: ` + 512 × `a` |
| empty | 511 × `a` + `é` | 1 | `...exit status 1: ` + 511 × `a` |

## 4. Data formats

No file is read or written except the scratch directory, which stays empty
unless the child writes to it. The result schemas (appendix A) are the only
formats this package defines. Example of a minimal valid lens result:

```json
{"inspection": {"status": "completed", "paths": ["internal/example.go"]}, "findings": [], "evidence": ["reviewed the complete candidate scope"]}
```

## 5. Tests and file placement

Existing tests (internal package): `capture_runtimes_test.go`,
`claude_adapter_test.go`, `contract_test.go`, `invocation_test.go`,
`adapter_minimality_guard_test.go`.

The minimality guard reads the package's non-test `.go` files from disk and
constrains the **source layout**:

- The adapter must live in a file named `claude_adapter.go` that declares the
  type `ClaudeAdapter` and a `Review` method on it.
- Any other file whose name ends in `_adapter.go`, or that declares a method
  named `Review` on any receiver, is a violation unless the guard's inventory
  names it.
- `claude_adapter.go` must not: contain a `for` or `range` loop; import a
  package whose path contains `json`, `parser`, `/internal/cli` or
  `/internal/reviewtransaction`; contain the text `os.Getwd(`, `os.Chdir(`,
  `filepath.Abs(`, `filepath.EvalSymlinks(`, `--cwd` or `repository_context`;
  use the identifier `NewInvocation` (or the review-engine identifiers the
  guard lists, such as `AdmitArtifact`, `ReviewerResultSchema`,
  `CorrectionPlan`); declare a struct field tagged `json:"lineage"`,
  `"target"`, `"lens"`, `"order"`, `"revision"`, `"repository_context"` or
  `"subject_hash"`; contain a string literal with `LSH_REVIEW_` or
  `subject_hash`; or call `len` on `invocation.Prompt()` or on a variable
  assigned from it.

So the argument list has to be built without a loop in that file, and the
failure-detail helper (which may loop) belongs in another file.

Added: `reviewerprovider_contract_test.go` (external package
`reviewerprovider_test`, 16 tests). It launches a temporary shell script
named `claude` through the exported `LookPath` field, never a real client.

### Not pinned by a test

- `create scratch directory` failure: needs an unusable temporary directory.
- Context cancellation of a running child (standard `exec.CommandContext`
  behavior).
- That the environment is inherited unchanged.
- The wording of the system prompt, `SeverityRules` and the two instructions
  beyond the phrases listed in 3.4 and 3.5.

## 6. Defects and oddities (pinned as-is)

1. **`RuntimeContextBudget` ignores its argument.** Unregistered and empty
   identities get the same budget as `claude-code`; the function cannot
   signal an unknown runtime.
2. **`CapturesInProcess` and `RegisteredRuntime` are two separate lists**
   that happen to agree; nothing ties them together.
3. **A failure detail taken from standard error is not bounded or
   single-lined**, unlike the standard-output fallback, so a noisy child
   produces a multi-line error of any length.
4. **Whitespace is collapsed after the 512-byte cut**, so the excerpt can be
   shorter than 512 bytes even when more non-blank text was available.
5. **A binary that cannot be started is reported as `transport failed`**, not
   `transport unavailable`, with an empty detail (message ends in `: `).
6. **`ApprovedRuntimeContextBudget` and `Contract.ResultLimit` are unrelated
   numbers** (200 KiB input, 4 MiB output) kept in different places.
7. **`Contract.ID` duplicates `Contract.Role`.**
8. **The lens schema is pretty-printed and the other two are compact**; the
   difference is visible in every prompt that embeds them.
9. **`RegisteredRuntimeIdentities` is exported only for tests** (it is on the
   dead-code baseline).

## Appendix A. Result schemas (verbatim)

These are wire formats; reproduce the bytes exactly, including spacing. The
contract test pins their SHA-256:

| Constant | SHA-256 |
|---|---|
| `LensResultSchema` | `7f8f9059980e7d929fad6608d3703e51668e9d3b59b4568cd7b81bfc6a3f51c5` |
| `RefuterResultSchema` | `4e1e205afa596c825f3073942654a9bce18e9132a0be833ca7814d07288603a7` |
| `TargetedValidatorResultSchema` | `7271f667b058dd45c90a6643297a87370587c57fcf4ea79b17615755833bbd77` |

None of them ends with a newline.

### A.1 `LensResultSchema`

```json
{
  "$schema": "https://json-schema.org/draft/2020-12/schema",
  "$id": "https://lsh.dev/schema/review/reviewer/v1",
  "title": "lsh reviewer result",
  "type": "object",
  "additionalProperties": false,
  "required": ["inspection", "findings", "evidence"],
  "properties": {
    "subject_hash": {"type": "string", "pattern": "^sha256:[0-9a-f]{64}$", "description": "Optional legacy echo; omit it from new reviewer output."},
    "inspection": {"type": "object", "additionalProperties": false, "required": ["status", "paths"], "allOf": [{"if": {"properties": {"status": {"const": "unavailable"}}, "required": ["status"]}, "then": {"required": ["reason"]}}], "properties": {"status": {"type": "string", "enum": ["completed", "unavailable"], "description": "\"completed\" asserts every changed_path_manifest path was actually inspected. \"unavailable\" asserts the candidate could not be inspected at all and requires a non-empty reason; this is the typed admission-completeness signal; evidence prose is not a substitute for it."}, "paths": {"type": "array", "description": "Complete unique unordered set of every changed_path_manifest.path when status is \"completed\"; empty when status is \"unavailable\".", "uniqueItems": true, "items": {"type": "string", "minLength": 1}}, "reason": {"type": "string", "minLength": 1, "description": "Required and non-empty only when status is \"unavailable\": why the candidate could not be inspected."}}},
    "lens": {"type": "string", "description": "Optional selected lens binding. Omission canonicalizes to the selected subject lens.", "enum": ["risk", "resilience", "readability", "reliability", "review-risk", "review-resilience", "review-readability", "review-reliability"]},
    "findings": {"type": "array", "items": {"type": "object", "additionalProperties": false, "required": ["location", "severity", "claim", "proof_refs"], "allOf": [{"if": {"properties": {"severity": {"enum": ["BLOCKER", "CRITICAL"]}}, "required": ["severity"]}, "then": {"required": ["evidence_class", "causal_disposition"]}}], "properties": {"id": {"type": "string", "pattern": "^R[1-4]-[A-Za-z0-9][A-Za-z0-9._-]*$", "description": "Optional explicit ID; omit it to receive a native-assigned ID. When present it must carry the prefix bound to the selected lens, not the selection order: review-risk=R1-, review-readability=R2-, review-reliability=R3-, review-resilience=R4-."}, "lens": {"type": "string", "enum": ["risk", "resilience", "readability", "reliability", "review-risk", "review-resilience", "review-readability", "review-reliability"]}, "location": {"type": "string", "description": "One canonical repository-relative path:line or inclusive path:start-end span.", "pattern": "^.+:[1-9][0-9]*(?:-[1-9][0-9]*)?$"}, "severity": {"type": "string", "enum": ["BLOCKER", "CRITICAL", "WARNING", "SUGGESTION"]}, "claim": {"type": "string", "minLength": 1}, "proof_refs": {"type": "array", "minItems": 1, "items": {"type": "string", "pattern": "\\S", "not": {"pattern": "^\\s*(?:[nN]/[aA]|[nN][aA]|[nN][oO][nN][eE]|[tT][oO][dD][oO]|[tT][bB][dD]|[pP][aA][sS][sS]|[pP][aA][sS][sS][eE][dD]|[sS][uU][cC][cC][eE][sS][sS]|[pP][lL][aA][cC][eE][hH][oO][lL][dD][eE][rR])\\s*$"}}}, "evidence_class": {"type": "string", "enum": ["deterministic", "inferential", "insufficient"]}, "causal_disposition": {"type": "string", "enum": ["introduced", "behavior-activated", "worsened", "pre-existing", "base-only", "unknown"]}}}},
    "evidence": {"type": "array", "minItems": 1, "items": {"type": "string", "pattern": "\\S", "not": {"pattern": "^\\s*(?:[nN]/[aA]|[nN][aA]|[nN][oO][nN][eE]|[tT][oO][dD][oO]|[tT][bB][dD]|[pP][aA][sS][sS]|[pP][aA][sS][sS][eE][dD]|[sS][uU][cC][cC][eE][sS][sS]|[pP][lL][aA][cC][eE][hH][oO][lL][dD][eE][rR])\\s*$"}}}
  },
  "examples": [{"inspection": {"status": "completed", "paths": ["internal/example.go"]}, "findings": [], "evidence": ["reviewed the complete candidate scope"]}, {"inspection": {"status": "unavailable", "paths": [], "reason": "the immutable inspection command timed out before any path could be read"}, "findings": [], "evidence": ["inspection was unavailable; see inspection.reason"]}]
}
```

### A.2 `RefuterResultSchema`

```json
{"$schema":"https://json-schema.org/draft/2020-12/schema","$id":"https://lsh.dev/schema/review/refuter/v1","title":"lsh refuter result","type":"object","additionalProperties":false,"required":["refuter_request_hash","results"],"properties":{"refuter_request_hash":{"$ref":"#/$defs/sha256"},"results":{"type":"array","items":{"type":"object","additionalProperties":false,"required":["finding_id","outcome","proof_refs"],"properties":{"finding_id":{"type":"string"},"outcome":{"type":"string","enum":["corroborated","refuted","inconclusive"]},"proof_refs":{"type":"array","minItems":1,"items":{"type":"string","pattern":"\\S"}}}}}},"$defs":{"sha256":{"type":"string","pattern":"^sha256:[0-9a-f]{64}$"}},"examples":[{"refuter_request_hash":"sha256:0000000000000000000000000000000000000000000000000000000000000000","results":[]}]}
```

### A.3 `TargetedValidatorResultSchema`

```json
{"$schema":"https://json-schema.org/draft/2020-12/schema","$id":"https://lsh.dev/schema/review/validator/v1","title":"lsh targeted validator result","type":"object","additionalProperties":false,"required":["targeted_validation_request_hash","correction_target_identity","original_criteria","correction_regression","follow_ups"],"properties":{"targeted_validation_request_hash":{"$ref":"#/$defs/sha256"},"correction_target_identity":{"$ref":"#/$defs/sha256"},"original_criteria":{"$ref":"#/$defs/check"},"correction_regression":{"$ref":"#/$defs/check"},"follow_ups":{"type":"array","items":{"type":"object","additionalProperties":false,"required":["observation","proof_refs"],"properties":{"observation":{"type":"string"},"proof_refs":{"type":"array","minItems":1,"items":{"type":"string","pattern":"\\S"}}}}}},"allOf":[{"if":{"properties":{"correction_regression":{"type":"object","properties":{"passed":{"const":false}},"required":["passed"]}},"required":["correction_regression"]},"then":{"properties":{"correction_regression":{"type":"object","properties":{"regressions":{"minItems":1}},"required":["regressions"]}}}}],"$defs":{"sha256":{"type":"string","pattern":"^sha256:[0-9a-f]{64}$"},"check":{"type":"object","additionalProperties":false,"required":["passed","evidence"],"properties":{"passed":{"type":"boolean","description":"true means the named check passed; false means the named check failed."},"evidence":{"type":"array","minItems":1,"items":{"type":"string"}},"regressions":{"type":"array","items":{"$ref":"#/$defs/regression"},"description":"Required with at least one entry when this is correction_regression and passed is false: one entry per observed regression, omitted or empty otherwise."},"inspection":{"$ref":"#/$defs/inspection"}},"allOf":[{"if":{"properties":{"inspection":{"type":"object","properties":{"status":{"const":"unavailable"}},"required":["status"]}},"required":["inspection"]},"then":{"properties":{"inspection":{"type":"object","required":["reason"]}}}}]},"inspection":{"type":"object","additionalProperties":false,"required":["status"],"properties":{"status":{"type":"string","enum":["completed","unavailable"],"description":"completed means this check's verdict came from actually reading the frozen candidate trees. unavailable means it did not, and this check produced no verdict."},"reason":{"type":"string","minLength":1,"description":"Required when status is unavailable: why the frozen candidate trees could not be read."}},"description":"Optional. Omit this field entirely when inspection completed normally -- every check that predates this field already assumed that default. Never infer unavailable from evidence wording; only this typed field marks a check inconclusive."},"regression":{"type":"object","additionalProperties":false,"required":["location","claim","proof_refs"],"properties":{"id":{"type":"string","description":"Optional explicit ID; omit it to receive a native-assigned ID."},"location":{"type":"string","description":"One canonical repository-relative path:line or inclusive path:start-end span.","pattern":"^.+:[1-9][0-9]*(?:-[1-9][0-9]*)?$"},"claim":{"type":"string","minLength":1},"proof_refs":{"type":"array","minItems":1,"items":{"type":"string","pattern":"\\S"}}}}},"examples":[{"targeted_validation_request_hash":"sha256:0000000000000000000000000000000000000000000000000000000000000000","correction_target_identity":"sha256:1111111111111111111111111111111111111111111111111111111111111111","original_criteria":{"passed":true,"evidence":["acceptance test passed"]},"correction_regression":{"passed":true,"evidence":["regression test passed"]},"follow_ups":[]}]}
```

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/cli/review_validator_inspection_recipe_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/reviewerprovider/adapter_minimality_guard_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/reviewerprovider/adapter_boundary_scan_test.go`, `internal/reviewerprovider/reviewerprovider_contract_test.go` |
| `internal/reviewerprovider/capture_runtimes_test.go` | deleted; covered by `internal/reviewerprovider/reviewerprovider_contract_test.go` |
| `internal/reviewerprovider/claude_adapter_test.go` | deleted; covered by `internal/reviewerprovider/reviewerprovider_contract_test.go` |
| `internal/reviewerprovider/contract_test.go` | deleted; covered by `internal/reviewerprovider/reviewerprovider_contract_test.go` |
| `internal/reviewerprovider/invocation_test.go` | deleted; covered by `internal/reviewerprovider/reviewerprovider_contract_test.go` |
