# Module `bench`, unit B5: behavior specification

Module: `github.com/gentleman-programming/gentle-ai/bench` (its own `go.mod`
inside `bench/`), `package main`. Nothing below depends on the module path.

Files of this unit (no build constraints): `journeys_wave1.go`,
`journeys_wave3.go`. The rest of the package (B1 to B4, B6 to B8, see
`docs/specs/go/bench-partition.md`) is not part of the unit and must keep
compiling against it; section 5 lists that seam.

## 1. Purpose

The unit holds the wave-one journeys (corrected delivery, final-verification
retry, staged recovery, full-scope recovery, candidate decline, selector-less
committed correction) and the wave-three sibling-worktree journey, plus the
result types, correction-descriptor handling and atomic STATUS, START,
capture and acknowledgement helpers that most later journey files reuse.

| Surface | Entry points | What it does |
|---|---|---|
| journey constructors | `waveOneJourneys`, `waveThreeJourneys` | the journeys B3's `Journeys()` concatenates |
| result types | `waveOperationResult`, `waveTransitionArgument`, `waveCorrectionStatus`, `waveSubmissionDescriptor`, `waveSubmissionValue`, `waveRetryStatus`, `waveFinalVerificationIncident`, `waveGateResult`, `waveInventory`, `waveConsentResult`, `waveDeclinedStart`, `atomicReviewStartResult` | JSON subsets the drives decode or write |
| decoders | `decodeWaveObservation`, `decodeWaveOperation`, `waveReviewInvocationArgs`, `decodeAtomicReviewStart` | exit check, JSON decode, emitted-invocation parsing |
| fixtures | `linkedWorktreeWithRemote`, `stageWaveCandidate`, `stageFullScopeCandidate`, `commitStagedRecoveryCandidate`, `stageExpandedCorrection`, `commitRecoveredStagedOverlay`, `writeCorrectedCandidate`, `commitSelectorlessCorrectionCandidate`, `commitSelectorlessCorrectedCandidate`, `stageCorrectedTree`, `stageFullCorrectedTree`, `driftFullScopeCandidate`, `addFullScopePathDrift`, `commitExactCorrectedDelivery`, `prepareDeclinedCandidate`, `proveDeclinedCandidateStaged`, `stageAtomicSiblingWorktrees`, `stageAtomicHighRiskCorrectionCandidate` | git state with proofs |
| selector builders | `stagedPredecessorSelectors`, `stagedRecoverySelectors` | STATUS selector lists |
| correction descriptors | `readCorrectionStatusForContract`, `correctionSubmissionArguments` | carried or fresh correction STATUS, and the argv a submission descriptor names |
| wave-one composites | `recoverStagedCorrection`, `captureCorrectableFinding(For)`, `submitCorrectionPlan`, `capturePassedCorrectionEvidence(For, ForContract)`, `completeCorrectedReview(For, ForContract)`, `startCommittedCorrection`, `recoverFullScopeCandidate`, `captureProceduralFinalVerification`, `retryFinalVerification`, `captureSuccessfulRetryEvidence`, `declineCandidateFromStatus` | multi-invocation steps |
| After checks | `requireCandidateDeclineGateDeniesGenerically`, `requireDisabledUnmanagedGate`, `requireGateForLineage`, `requireStagedSuccessorGate`, `proveCorrectedReceipt`, `proveFullScopeStatus`, `requireFullScopeDrift`, `proveCorrectedPrePush`, `requireReviewState`, `proveCompletedRetryInventory` | judge one observation |
| atomic helpers | `readAtomicReviewStatus(At)`, `resolveAtomicStartConsentAt`, `startAtomicTransactionFromSelectorlessStatus(At)`, `proveCurrentStatusAndStartIgnoreSiblingWorktree`, `captureAtomicReviewerSlotsWithTerminalVerifier`, `requireAtomicLastCaptureReviewerResults`, `captureExactSelectedReviewerSlots`, `requireAtomicLineageAcknowledged`, `atomicAcknowledgementTokens`, `sameAtomicAcknowledgement` | the compact atomic review route |
| capabilities | 6 `*Capability` vars | the CLI surface each step declares |

Dependencies: standard library only (`crypto/sha256`, `encoding/hex`,
`encoding/json`, `errors`, `fmt`, `os`, `path/filepath`, `strings`).
Everything else comes from B1 to B4 and B6 (5.2).

### 1.1 Constants

All are untyped string constants.

| Name | Value |
|---|---|
| `correctedDeliveryLineage` | `wave-one-corrected-delivery` |
| `retrySourceLineage` | `wave-one-final-verification-source` |
| `retrySuccessorLineage` | `wave-one-final-verification-successor` |
| `stagedRecoveryLineage` | `wave-one-staged-recovery-source` |
| `stagedSuccessorLineage` | `wave-one-staged-recovery-successor` |
| `fullScopeLineage` | `wave-one-full-scope-source` |
| `fullScopeSuccessor` | `wave-one-full-scope-successor` |
| `committedCorrectionLineage` | `wave-one-committed-correction` |
| `declineCandidateLineage` | `wave-one-candidate-decline` |
| `declineCandidatePath` | `scripts/deploy.sh` |
| `declineCandidateContents` | `#!/bin/sh\necho deploy\n` |
| `reviewContractV2` | `lsh.review-integration/v2` |
| `atomicSiblingBindingKey` | `atomic-sibling-binding` |
| `atomicBurnInitialKey` | `atomic-burn-initial-binding` (only B6 uses it) |

### 1.2 Capability declarations

Every one is a `*Capability` with `Verb` and `Flags` only (`Probe` nil).

| Var | Verb | Flags (in order) |
|---|---|---|
| `startNamedCapability` | `review start` | `--cwd --lineage` |
| `captureOutcomeEvidenceCapability` | `review capture-evidence` | `--cwd --lineage --target --expected-revision --outcome --input` |
| `finalizeValidationCapability` | `review finalize` | `--cwd --lineage --validation --captured-evidence` |
| `finalizeProceduralFailureCapability` | `review finalize` | `--cwd --lineage --captured-evidence --failed` |
| `retryFinalVerificationCapability` | `review retry-final-verification` | `--cwd --contract --predecessor-lineage --expected-predecessor-revision --successor-lineage --incident --actor --reason --maintainer-authorization` |
| `atomicReviewStatusCapability` | `review status` | `--cwd --contract --lineage --next-transition` |

## 2. Formats

### 2.1 Result types

Field names, order, Go types and JSON tags are a contract: other units read
the fields through selectors, and the order shows in every `%+v` message.
Unknown JSON fields are ignored. Nested types are anonymous structs unless
named; a named type with identical fields would also do.

```go
type waveOperationResult struct {
	Operation            string `json:"operation"`
	LineageID            string `json:"lineage_id"`
	State                string `json:"state"`
	StoreRevision        string `json:"store_revision"`
	PredecessorLineageID string `json:"predecessor_lineage_id"`
	TargetIdentity       string `json:"target_identity"`
}

type waveTransitionArgument struct {
	Name  string `json:"name"`
	Value string `json:"value"`
	Token string `json:"token"`
}

type waveCorrectionStatus struct {
	Schema         string `json:"schema"`
	TargetIdentity string `json:"target_identity"`
	Authority      *struct {
		LineageID string `json:"lineage_id"`
		State     string `json:"state"`
		Revision  string `json:"revision"`
	} `json:"authority"`
	Receipt struct {
		Status   string `json:"status"`
		Identity string `json:"identity"`
	} `json:"receipt"`
	Action            string `json:"action"`
	ActionDisposition string `json:"action_disposition"`
	Projection        struct {
		Kind                    string   `json:"kind"`
		InitialSnapshotIdentity string   `json:"initial_snapshot_identity"`
		CurrentSnapshotIdentity string   `json:"current_snapshot_identity"`
		CurrentCandidateTree    string   `json:"current_candidate_tree"`
		PathsDigest             string   `json:"paths_digest"`
		Paths                   []string `json:"paths"`
	} `json:"projection"`
	ValidationRequest *struct {
		RequestHash              string `json:"request_hash"`
		CorrectionTargetIdentity string `json:"correction_target_identity"`
		CorrectionPathsDigest    string `json:"correction_paths_digest"`
	} `json:"validation_request"`
	NextTransition *struct {
		Kind       string `json:"kind"`
		ReasonCode string `json:"reason_code"`
		Collect    *struct {
			Inputs []struct {
				Name             string                         `json:"name"`
				CaptureOperation string                         `json:"capture_operation"`
				Arguments        []struct{ Name, Value string } `json:"arguments"` // untagged: matched case-insensitively
				Submission       *waveSubmissionDescriptor      `json:"submission"`
				ProviderTask     *struct {
					Prompt string `json:"prompt"`
					Role   string `json:"role"`
				} `json:"provider_task"`
			} `json:"inputs"`
		} `json:"collect"`
		Execute *struct {
			Operation string                   `json:"operation"`
			Arguments []waveTransitionArgument `json:"arguments"`
		} `json:"execute"`
	} `json:"next_transition"`
}

type waveSubmissionDescriptor struct {
	OperationToken string                `json:"operation_token"`
	ArgumentTokens []string              `json:"argument_tokens"`
	Value          *waveSubmissionValue  `json:"value,omitempty"`
	Values         []waveSubmissionValue `json:"values,omitempty"`
}

type waveSubmissionValue struct {
	Slot                 string   `json:"slot"`
	Domain               string   `json:"domain"`
	Schema               string   `json:"schema,omitempty"`
	AllowedValues        []string `json:"allowed_values,omitempty"`
	SubstitutionLocation int      `json:"substitution_location"`
}

type waveRetryStatus struct {
	Authority *struct {
		LineageID string `json:"lineage_id"`
		State     string `json:"state"`
		Revision  string `json:"revision"`
	} `json:"authority"`
	Action                 string `json:"action"`
	ActionDisposition      string `json:"action_disposition"`
	FinalVerificationRetry *struct {
		IncidentSchema        string `json:"incident_schema"`
		IncidentClass         string `json:"incident_class"`
		ValidatingRevision    string `json:"validating_revision"`
		TargetIdentity        string `json:"target_identity"`
		FailedEvidenceHash    string `json:"failed_evidence_hash"`
		FinalizeRequestDigest string `json:"finalize_request_digest"`
	} `json:"final_verification_retry"`
	NextTransition *struct {
		Kind       string `json:"kind"`
		ReasonCode string `json:"reason_code"`
		Collect    *struct {
			Inputs []struct {
				Name             string `json:"name"`
				CaptureOperation string `json:"capture_operation"`
			} `json:"inputs"`
		} `json:"collect"`
	} `json:"next_transition"`
}

type waveFinalVerificationIncident struct {
	Schema                string `json:"schema"`
	Class                 string `json:"class"`
	LineageID             string `json:"lineage_id"`
	TerminalRevision      string `json:"terminal_revision"`
	ValidatingRevision    string `json:"validating_revision"`
	TargetIdentity        string `json:"target_identity"`
	FailedEvidenceHash    string `json:"failed_evidence_hash"`
	FinalizeRequestDigest string `json:"finalize_request_digest"`
}

type waveGateResult struct {
	Result   string `json:"result"`
	Allowed  bool   `json:"allowed"`
	Action   string `json:"action"`
	Reason   string `json:"reason"`
	Delivery string `json:"delivery"`
	Context  struct {
		LineageID             string `json:"lineage_id"`
		Generation            int    `json:"generation"`
		StoreRevision         string `json:"store_revision"`
		GenesisRevision       string `json:"genesis_revision"`
		ChainIdentity         string `json:"chain_identity"`
		BundleDigest          string `json:"bundle_digest"`
		BaseTree              string `json:"base_tree"`
		CandidateTree         string `json:"candidate_tree"`
		PathsDigest           string `json:"paths_digest"`
		FixDeltaHash          string `json:"fix_delta_hash"`
		PolicyHash            string `json:"policy_hash"`
		LedgerHash            string `json:"ledger_hash"`
		EvidenceHash          string `json:"evidence_hash"`
		ReceiptBaseTree       string `json:"receipt_base_tree"`
		BaseRelationshipValid bool   `json:"base_relationship_valid"`
		Denial                *struct {
			Stage string `json:"stage"`
			Code  string `json:"code"`
		} `json:"denial"`
	} `json:"context"`
}

type waveInventory struct {
	Complete      bool `json:"complete"`
	Authoritative bool `json:"authoritative"`
	Entries       []struct {
		LineageID string `json:"lineage_id"`
		Status    string `json:"status"`
		State     string `json:"state"`
	} `json:"entries"`
}

type waveConsentResult struct {
	Action         string `json:"action"`
	TargetIdentity string `json:"target_identity"`
	Choices        []struct {
		Answer     string `json:"answer"`
		Invocation string `json:"invocation"`
	} `json:"choices"`
}

type waveDeclinedStart struct {
	Action         string `json:"action"`
	Consent        string `json:"consent"`
	LineageID      string `json:"lineage_id"`
	TargetIdentity string `json:"target_identity"`
}

type atomicReviewStartResult struct {
	Action         string   `json:"action"`
	LineageID      string   `json:"lineage_id"`
	State          string   `json:"state"`
	SelectedLenses []string `json:"selected_lenses"`
}
```

`TestContractB5ResultTypes` pins every type
through reflection, including the untagged `Arguments` element of the
correction-status collect inputs and the `omitempty` tags (a descriptor with
only a value marshals as
`{"operation_token":"finalize","argument_tokens":null,"value":{"slot":"s","domain":"","substitution_location":0}}`).

### 2.2 Carried correction STATUS

B3's `rememberCorrectionStatusContinuation` stores the **exact** stdout of a
last-capture status continuation in
`Scratch["last-event-correction-plan-status:" + lineage]` (B3's
`correctionPlanStatusContinuationKeyPrefix`). This unit reads those bytes
back (3.6) without any invocation, decodes them as `waveCorrectionStatus`,
and never deletes or rewrites them, so the carried bytes survive every later
read (`journeys_wave1_test` pins the round trip; 7.1).

### 2.3 Blocking reviewer payload

The correctable-finding payload is `json.Marshal` of a map (sorted keys,
compact):

```text
{"evidence":["focused differential check failed on the frozen candidate"],"findings":[{"causal_disposition":"introduced","claim":"candidate returns the wrong value","evidence_class":"deterministic","location":"candidate.go:3","proof_refs":["candidate.go:3 changed hunk fails the focused check"],"severity":"CRITICAL"}],"inspection":{"paths":<paths>,"status":"completed"},"subject_hash":"<hash>"}
```

`<paths>` is the status's B3 `paths()` (a JSON array, `null` when nil). The
same bytes are used by `captureCorrectableFindingFor` and, for capture 0 when
asked, by both atomic capture loops. Every other reviewer result comes from
B3's `synthesizeReviewerResult(subjectHash, paths())`.

### 2.4 Targeted validation file

`json.MarshalIndent` with a two-space indent, plus `\n`:

```text
{
  "correction_regression": {
    "evidence": [
      "targeted regression check passed"
    ],
    "passed": true
  },
  "correction_target_identity": "<CorrectionTargetIdentity>",
  "follow_ups": [],
  "original_criteria": {
    "evidence": [
      "original acceptance check passed"
    ],
    "passed": true
  },
  "targeted_validation_request_hash": "<RequestHash>"
}
```

### 2.5 Final-verification incident and authorizations

The incident file is `json.Marshal` of `waveFinalVerificationIncident` (field
order as declared) plus `\n`. The retry authorization is twelve lines joined
by `\n`, no trailing newline:

```text
lsh.review-final-verification-retry-authorization/v1
predecessor_lineage=<authority lineage>
predecessor_revision=<authority revision>
successor_lineage=wave-one-final-verification-successor
validating_revision=<retry validating_revision>
target_identity=<retry target_identity>
failed_evidence_hash=<retry failed_evidence_hash>
finalize_request_digest=<retry finalize_request_digest>
incident_class=<retry incident_class>
incident_digest=sha256:<lowercase hex SHA-256 of the incident file bytes, newline included>
actor=bench-maintainer
reason=retry after provider tooling failure
```

The staged-recovery authorization is seven lines joined by `\n`:

```text
lsh.review-recovery-authorization/v1
predecessor_lineage=wave-one-staged-recovery-source
predecessor_revision=<probe authority revision>
target_identity=<probe target_identity>
successor_lineage=wave-one-staged-recovery-successor
actor=bench-maintainer
reason=authorize staged correction scope expansion
```

### 2.6 Scratch files and keys

Scratch files go through B3's `writeScratch` (`Root/<name>`, mode 0644):
`blocking-reviewer.json`, `correction-evidence.txt`
(`focused and full repository verification passed\n`),
`targeted-validation.json` (2.4), `procedural-failure.txt`
(`provider verification runner failed before it could execute tests\n`),
`final-verification-incident.json` (2.5), `retry-passed.txt`
(`retry verification completed successfully\n`), `atomic-reviewer-<n>.json`,
`exact-selected-reviewer-<n>.json`.

Scratch keys written: `delivery-base`, `staged-recovery-base`,
`staged-recovery-tree`, `corrected-tree`, `full-scope-tree`,
`recovered-tree`, `validation-request`, `correction-target`,
`correction-paths`, `retry-target`, `decline-target`, `decline-base`,
`decline-tree`, `decline-paths`, `atomic-sibling-worktree`,
`atomic-sibling-binding`. `staged-recovery-tree`, `decline-target`,
`decline-base`, `decline-paths` and `atomic-sibling-binding` are never read
(7.9).

## 3. Behavior

Conventions: every product invocation is one B2 `journeyRun.run` (counted, in
`Repo`) or `runAt(dir)` (counted, in `dir`), **non-model** unless marked
"model run". "productArgsFor" means B4's builder: the listed words followed by
`--cwd <Repo>`. "readStatusFor(sel)" means B3's read
`review status --cwd <Repo> --contract lsh.review-integration/v2 --next-transition <sel>`
(trimmed stdout decoded into `statusEnvelope`, exit code not checked).
`firstLine` is B1's. Error texts are exact; `%+v` and `%v` are Go's verbs on
the named value. Unless stated, an error from a callee is returned unchanged
and nothing later runs.

### 3.1 Decoders

- `decodeWaveObservation(observation, target, label)`: nonzero exit fails
  with `<label> exited <code>: <firstLine(stderr)>` (nothing decoded); else
  the trimmed stdout is decoded into `target`; failure:
  `parse <label>: <json error> (stderr: <firstLine(stderr)>)` (wrapped).
- `decodeWaveOperation(observation, label) (waveOperationResult, error)`:
  nonzero exit: `<label> exited <code>: <firstLine(stderr)>`. The trimmed
  stdout is decoded as an object with a raw `result` field (failure:
  `parse <label>: <json error>`, wrapped, no stderr). When `result` is
  present and its first byte is `{`, that object is the payload; otherwise
  the whole stdout is (a string `result` is not unwrapped). The payload is
  decoded into the result; failure `parse <label> result: <json error>`
  (wrapped) with the partially decoded value.
- `waveReviewInvocationArgs(invocation)`: B3's
  `printedCommandArguments(invocation)`; its error is wrapped as
  `invalid emitted review invocation: <error>`. Fewer than two words, or a
  first word other than `review`:
  `invalid emitted review invocation %q` (the raw invocation). Success: the
  words after `lsh`. Single-quoted values keep spaces and newlines.
- `decodeAtomicReviewStart(observation, wantLineage)`: decodes the
  **untrimmed** stdout into `atomicReviewStartResult` (exit code not
  checked); failure `parse atomic START: <json error>` (wrapped). Unless the
  action is `created`, the lineage is `wantLineage` and the state is
  `reviewing`: `atomic START = %+v, want created reviewing lineage %q`
  (returning the decoded value either way).

### 3.2 Fixtures

Git work goes through B2's `Sandbox.git` and files through `Sandbox.write`
(parent directories created, mode 0644); reads go through B4's `gitOut`
(stdout with trailing newlines removed). `baseRepo`, `withRemote` are B3's;
`linkedWorktree` is B4's; `stageCaptureEvidenceDescriptorCorrection` is
B6's. Every fixture returns the first error.

**`linkedWorktreeWithRemote`**: B4's `linkedWorktree` (main at `Home/demo`,
`Repo` becomes `Home/demo-worktree` on branch `feature`), then B3's
`withRemote` in that worktree (bare `Home/demo-remote.git`, `origin`, push
`HEAD` with upstream, so the upstream is `origin/feature`). Then `HEAD` and
`@{upstream}` are read with `rev-parse`; when they differ:
`linked-worktree fixture starts ahead of its local remote: HEAD <head>, upstream <upstream>`.
`Scratch["delivery-base"]` = the upstream commit.

**`stageWaveCandidate`**: writes `Repo/candidate.go` =
`package candidate\n\nfunc value() int { return 1 }\n`, runs
`add candidate.go`, then reads `diff --cached --name-only` and
`show :candidate.go`. Unless the paths are exactly `candidate.go` and the
staged content plus `\n` equals the written content:
`fixture did not stage only the exact candidate: paths %q, content %q`.

**`stageFullScopeCandidate`**: `stageWaveCandidate`; `Repo/companion.txt` =
`reviewed companion\n`; `add companion.txt`; `diff --cached --name-only` must
be `candidate.go\ncompanion.txt`, else
`full-scope fixture paths = %q, %v` (paths, the read error, `<nil>` when
none).

**`commitStagedRecoveryCandidate`**: `Scratch["staged-recovery-base"]` =
`rev-parse HEAD`; `candidate.go` =
`package candidate\n\nfunc value() int {\n\treturn 1\n}\n`;
`add candidate.go`; `commit -qm "feat: add reviewed candidate"`.

**`stageExpandedCorrection`**: `candidate.go` =
`package candidate\n\nfunc value() int {\n\treturn 2\n}\n`; `migration.sql` =
`CREATE TABLE recovered (id INTEGER);\n`; `add candidate.go migration.sql`;
then, unstaged, `README.md` = `# unstaged noise\n` and the untracked
`scratch.txt` = `untracked noise\n`. `Scratch["staged-recovery-tree"]` =
whatever `write-tree` returned (stored even when it fails), and its error is
returned.

**`commitRecoveredStagedOverlay`**: `commit -qm "fix: deliver staged recovery"`;
`restore README.md`; removes `Repo/scratch.txt` (`os.Remove`).

**`writeCorrectedCandidate`**: writes (does not stage) `candidate.go` =
`package candidate\n\nfunc value() int { return 2 }\n`; `diff --name-only`
(unstaged changes) must be exactly `candidate.go`, else
`correction fixture changed %q, want candidate.go`.

**`commitSelectorlessCorrectionCandidate`**: `Scratch["staged-recovery-base"]`
= `rev-parse HEAD`; `candidate.go` =
`package candidate\nfunc value() int {\n\treturn 1\n}\n` (no blank line);
`add candidate.go`; `commit -qm "feat: add selectorless candidate"`.

**`commitSelectorlessCorrectedCandidate`**: `candidate.go` =
`package candidate\nfunc value() int {\n\treturn 2\n}\n`; `add candidate.go`;
`commit -qm "fix: correct selectorless candidate"`.

**`stageCorrectedTree`**: `add candidate.go`; `write-tree` (error returned);
a tree other than `Scratch["corrected-tree"]` fails with
`staged corrected tree <tree> does not match receipt tree <scratch>`.

**`stageFullCorrectedTree`**: `add candidate.go`; `write-tree`; on success
`Scratch["full-scope-tree"]` = the tree; the error is returned.

**`driftFullScopeCandidate`**: `companion.txt` =
`reviewed companion after recovery\n`; `add companion.txt`; `write-tree`; on
success `Scratch["recovered-tree"]` = the tree.

**`addFullScopePathDrift`**: `outside.txt` = `outside reviewed scope\n`;
`add outside.txt`.

**`commitExactCorrectedDelivery`**: `commit -qm "fix: correct candidate"`;
then reads, in order, `rev-parse @{upstream}`, `rev-parse HEAD^`,
`rev-parse HEAD^{tree}`, `rev-list --count <upstream>..HEAD` and
`status --porcelain` (each error returned). Unless the upstream equals
`Scratch["delivery-base"]`, the parent equals the upstream, the tree equals
`Scratch["corrected-tree"]`, the count is `1` and the status is empty:
`delivery proof failed: upstream=%s parent=%s tree=%s commits=%s status=%q`.

**`prepareDeclinedCandidate`**: writes `Repo/scripts/deploy.sh` =
`#!/bin/sh\necho deploy\n` (mode 0644), `add scripts/deploy.sh`;
`diff --cached --name-only` must equal `scripts/deploy.sh`, else
`decline fixture declared paths = %q, %v`.

**`proveDeclinedCandidateStaged`**: `write-tree`; a read error or a tree
other than `Scratch["decline-tree"]` fails with
`staged decline tree = %q, want %q: %v` (tree, scratch value, error).

**`stageAtomicSiblingWorktrees`**: `linked = Root/atomic-sibling-worktree`
(under the sandbox root, not Home); in `Repo` runs
`worktree add --detach <linked> HEAD`. Then for `Repo` and `linked`, in that
order: writes `internal/auth/session.go` =
`package auth\n\nfunc CheckToken(token string) bool { return token != "" }\n`
and runs `add -- internal/auth/session.go` in that tree.
`Scratch["atomic-sibling-worktree"]` = `linked`; `Repo` is unchanged.

**`stageAtomicHighRiskCorrectionCandidate`**: B6's
`stageCaptureEvidenceDescriptorCorrection` (stages `candidate.go` =
`package candidate\n\nfunc value() int { return 3 }\n` and proves it is the
only staged path); then `scripts/atomic-review.sh` =
`#!/bin/sh\nprintf '%s\n' atomic-review\n` where `\n` inside the quotes is a
literal backslash and `n` (the file reads `printf '%s\n' atomic-review`);
`add -- scripts/atomic-review.sh`.

**Selectors.** `stagedPredecessorSelectors(sandbox)` =
`--lineage wave-one-staged-recovery-source --base-ref <Scratch staged-recovery-base>`.
`stagedRecoverySelectors(sandbox)` =
`--lineage wave-one-staged-recovery-successor --base-ref <base> --projection staged --workspace-overlay`.
Each call returns a new slice.

### 3.3 After checks

- **`requireCandidateDeclineGateDeniesGenerically(_, observation)`**: decodes
  the trimmed stdout as `waveGateResult` first (failure
  `parse candidate-declined gate denial: <err> (stderr: <firstLine(stderr)>)`).
  Exit 0, `allowed` true, result other than `invalidated`, or a non-empty
  `delivery`:
  `candidate-declined gate = exit=%d gate=%+v, want a plain (non-unmanaged) denial`.
  Nil denial, stage other than `receipt-discovery` or code other than
  `receipt_missing`:
  `candidate-declined gate denial = %+v, want the generic receipt-discovery/receipt_missing denial any never-reviewed candidate reaches`
  (of the denial pointer: `<nil>` or `&{Stage:… Code:…}`).
- **`requireDisabledUnmanagedGate(_, observation)`**:
  `decodeWaveObservation` with label `disabled-unmanaged gate`; `allowed`
  true, result `allow`, or a delivery other than `disabled/unmanaged`:
  `disabled-unmanaged gate = %+v, want Delivery disabled/unmanaged, never an allow`.
- **`requireGateForLineage(observation, lineage, baseRelationship)`**: label
  `review gate`; fails unless `allowed`, result `allow`, the context lineage
  equals `lineage`, and (only when `baseRelationship`) the context's
  `base_relationship_valid` is true:
  `gate did not allow lineage %q with the required binding: %+v`.
  `requireStagedSuccessorGate(_, observation)` =
  `requireGateForLineage(observation, stagedSuccessorLineage, false)`.
- **`requireFullScopeDrift(_, observation)`**: trimmed stdout decoded (exit
  not checked; failure `parse full-scope path drift: <err>`, no stderr).
  Fails unless not allowed, result `scope-changed`, and a denial with stage
  `receipt-binding` and code `candidate-or-paths-mismatch`:
  `path drift did not fail closed: %+v`.
- **`requireReviewState(state, lineage)`** returns a check:
  `decodeWaveOperation` with label `review operation`; a differing state or
  lineage fails with `review operation = %+v, want lineage %q state %q`.
- **`proveCompletedRetryInventory(_, observation)`**: label
  `completed retry inventory` into `waveInventory`. Not complete, not
  authoritative, or not exactly two entries:
  `completed retry inventory is not authoritative: %+v`. Then, keyed by
  lineage (a later duplicate wins), the source must have status `superseded`
  and state `escalated`, the successor status `recovered` and state
  `approved`, else `completed retry inventory statuses = %+v, states = %+v`
  (two `map[string]string` values, printed sorted).
- **`proveCorrectedReceipt(sandbox, observation)`**: label
  `corrected receipt status` into `waveCorrectionStatus`. Fails with
  `corrected receipt was not proven: %+v` unless authority is present with
  lineage `wave-one-corrected-delivery` and state `approved`, receipt status
  is `present` with a non-empty identity, projection kind is
  `current-changes`, the initial and current snapshot identities differ, and
  the current candidate tree is non-empty. Success sets
  `Scratch["corrected-tree"]` to that tree.
- **`proveFullScopeStatus(lineage, treeKey)`** returns a check: label
  `full-scope status`; fails with `full-scope authority was narrowed: %+v`
  unless authority is present with `lineage` and state `approved`, receipt
  status `present`, current candidate tree equal to `Scratch[treeKey]`,
  paths exactly `candidate.go`, `companion.txt` (in order), and a non-empty
  paths digest different from `Scratch["correction-paths"]`.
- **`proveCorrectedPrePush(sandbox, observation)`**:
  `requireGateForLineage(observation, correctedDeliveryLineage, true)`;
  then one **uncounted** B2 `readBack` of `review status --cwd <Repo>` (in
  `Repo`), label `post-delivery inventory` into `waveInventory`; fails with
  `pre-push required another review or recovery: %+v` unless complete,
  authoritative, and exactly one entry with lineage
  `wave-one-corrected-delivery`, status `approved` and state `approved`.

### 3.4 Wave-one composites

**`captureCorrectableFindingFor(r, selectors...)`**;
`captureCorrectableFinding(r)` passes none.

1. readStatusFor(selectors). Unless the kind is `collect` with exactly one
   input named `reviewer_result`:
   `expected one reviewer-result transition, got %+v` (of `NextTransition`).
2. Writes the blocking payload (2.3) with the input's subject hash as
   `blocking-reviewer.json`, and runs one **model run**
   `review capture-result --cwd <Repo> --lineage <arg lineage> --target <arg target> --expected-revision <arg expected-revision> --lens <arg lens> --order <arg order> --input <path>`
   (arguments from B3's `statusEnvelope.argument`; selectors are not passed).
3. B3's `correctionStatusFromLastEventCapture` on that capture (error
   returned, e.g. `terminal reviewer capture failed: …` on a refusal). When
   it continued, B3's `rememberCorrectionStatusContinuation` with the
   continued authority lineage, and done.
4. Otherwise B3's `captureAllLensesWithLastCaptureFor(r, selectors...)`, then
   `correctionStatusFromLastEventCapture` on its last capture (error
   returned); not continued:
   `last reviewer capture did not open correction-required status continuation`;
   continued: remember it as in step 3. When the loop ran no capture, the
   last capture is an empty observation and the decode fails with
   `decode last-event closure: unexpected end of JSON input`.

**`readCorrectionStatusForContract(r, lineage, contract)`**: when `lineage`
is non-empty and a carried STATUS exists for it (B3's
`readCorrectionPlanStatusContinuation`), its bytes are decoded and returned
with no invocation (failure `decode carried correction-plan STATUS: <err>`,
wrapped); the carried bytes stay. Otherwise one invocation of
`review status --contract <contract> --next-transition [--lineage <lineage>] --cwd <Repo>`,
decoded with label `corrected review status` (the partly decoded status is
returned with the error).

**`correctionSubmissionArguments(r, status, reason, slot, value)`**, checked
in this order:

1. Authority nil, transition nil, kind not `collect`, reason code not
   `reason`, collect nil, or not exactly one input:
   `submission descriptor transition = %+v` (of the transition pointer).
2. The input's submission descriptor nil, operation token not `finalize`,
   value nil, value slot not `slot`, or a substitution location outside the
   argument tokens: `submission descriptor = %+v` (of the descriptor
   pointer).
3. For each argument token in order: a token that does not start with `--`,
   contains a space, tab, CR or LF, starts with `--cwd=`, or contains the
   sandbox `Root` as a substring fails with
   `submission descriptor leaked a path or shell token: %q`. A token holding
   `{{value}}` counts as a placeholder; one at an index other than the
   location, or holding it more than once, fails with
   `submission descriptor slot = %q at %d`. (An empty `Root` makes every
   token a leak, 7.6.)
4. Fewer than five tokens:
   `submission descriptor argv has %d tokens, need at least 5: %v`.
5. Not exactly one placeholder, or token 4 (zero-based) not starting with
   `--request-hash=`: `submission descriptor argv = %v` (of the tokens).
6. The result is `review`, the operation token, then the tokens, with the
   first `{{value}}` in the slot token replaced by `value` (the descriptor's
   own slice is not modified). A slot token still holding `{{value}}`
   afterwards (when `value` contains it) fails with
   `submission descriptor did not replace its only value slot`.

**`submitCorrectionPlan(r)`**: `readCorrectionStatusForContract(r,
correctedDeliveryLineage, reviewContractV2)`; the descriptor argv for reason
`correction_plan_required`, slot `correction_lines`, value `2`; runs it
**in `Root`** (`runAt`, no `--cwd` added). `decodeWaveOperation` label
`correction submission descriptor`; an error, a state other than
`correction_required` or another lineage fails with
`correction submission descriptor result = %+v, %v`.

**`capturePassedCorrectionEvidenceForContract(r, lineage, contract)`**
(`…For(r, lineage)` uses `reviewContractV2`; `capturePassedCorrectionEvidence(r)`
uses `correctedDeliveryLineage`):

1. `readCorrectionStatusForContract(r, lineage, contract)`.
2. Fails with `correction is not waiting on repository verification: %+v`
   unless authority is present with state `correction_required`, a
   validation request is present, and the transition is `collect` with
   reason `correction_repository_verification_required`.
3. Writes `correction-evidence.txt`; runs
   `review capture-evidence --lineage <authority lineage> --target <correction_target_identity> --expected-revision <authority revision> --outcome passed --input <path> --cwd <Repo>`.
   Nonzero exit: `capture correction evidence: <firstLine(stderr)>` (no
   Scratch written).
4. `Scratch["validation-request"]`, `["correction-target"]`,
   `["correction-paths"]` = the request hash, correction target identity and
   correction paths digest.

**`completeCorrectedReviewForContract(r, lineage, contract)`**
(`completeCorrectedReview(r)` = `correctedDeliveryLineage`, v2;
`…For(r, lineage)` = v2):

1. `readCorrectionStatusForContract`.
2. Fails with `provider validation request changed after evidence capture: %+v`
   unless a validation request and a transition are present, the reason is
   `targeted_validation_required`, and the request hash and correction
   target equal `Scratch["validation-request"]` and
   `Scratch["correction-target"]`.
3. Writes `targeted-validation.json` (2.4).
4. Contract `lsh.review-integration/v2`: descriptor argv for reason
   `targeted_validation_required`, slot `validation`, value = the file path;
   run in `Root`; `decodeWaveOperation` label `corrected review finalize`
   (error returned); a state other than `approved` or a lineage other than
   `lineage` (even when `lineage` is empty, 7.2) fails with
   `corrected review finalized as %+v`.
5. Any other contract: runs
   `review finalize [--lineage <lineage>] --validation <path> --captured-evidence=true --cwd <Repo>`
   (`--lineage` only when non-empty); same decode; fails with the same
   message unless the state is `approved` and, when `lineage` is non-empty,
   the lineage matches.

**`recoverStagedCorrection(r)`**:

1. The selectors are `stagedRecoverySelectors` with the lineage replaced by
   the **source** lineage. Runs
   `review status --contract <v2> --next-transition --action-eligibility <selectors> --cwd <Repo>`,
   label `staged recovery probe` into `waveCorrectionStatus`. Unless
   authority is present, action `recover`, action disposition
   `scope_changed`, and a `collect` transition:
   `staged recovery was not negotiated: %+v`.
2. readStatusFor(selectors, then `--recovery-successor-lineage
   wave-one-staged-recovery-successor --recovery-reason "authorize staged
   correction scope expansion" --recovery-actor bench-maintainer
   --recovery-authorization <2.5>`). A read error, a kind other than
   `execute` or an operation other than `review.recover` fails with
   `authorized staged recovery is not executable: %+v, %v` (transition,
   error).
3. B3's `runPrintedTransition` of that envelope;
   `decodeWaveOperation` label `staged correction recovery`; an error or a
   result other than the successor lineage in state `reviewing` fails with
   `staged correction successor = %+v, %v`.
4. readStatusFor(`stagedRecoverySelectors`); fails with
   `successor did not start a fresh exact-overlay review: %+v, %v` unless
   the authority is the successor in state `reviewing`, the kind is
   `collect`, and `paths()` is exactly `candidate.go`, `migration.sql`.

**`startCommittedCorrection(r)`**: readStatusFor(`--lineage
wave-one-committed-correction --base-ref <Scratch staged-recovery-base>`); an
error or a kind other than `execute`: `committed correction start = %+v, %v`
(transition, error). `runPrintedTransition`; `decodeWaveOperation` label
`committed correction start`; unless the lineage matches and the state is
`reviewing`: `committed correction start result = %+v, %v`.

**`recoverFullScopeCandidate(r)`**: runs
`review validate --lineage wave-one-full-scope-source --gate pre-commit --cwd <Repo>`;
decodes the trimmed stdout as B4's `gateDenial` (exit not checked; failure
`parse full-scope denial: <err>`). Unless the result is `scope-changed`, the
predecessor lineage is the source and the predecessor revision non-empty:
`full-scope drift did not negotiate recovery: %+v`. Then runs
`review recover --predecessor-lineage <lineage> --expected-predecessor-revision <revision> --successor-lineage wave-one-full-scope-successor --disposition scope_changed --cwd <Repo>`;
`decodeWaveOperation` label `full-scope recovery`; unless the successor is
`reviewing`: `full-scope successor = %+v, %v`.

**`captureProceduralFinalVerification(r)`**: B3's `readStatus` (no
selectors). Unless the authority is the retry source in state `validating`
with exactly one input whose capture operation is
`review.capture-evidence`: `source is not waiting on final verification evidence: %+v`
(of the whole envelope). Writes `procedural-failure.txt`; runs
`review capture-evidence --lineage <authority lineage> --target <arg target> --expected-revision <arg expected-revision> --outcome procedural_tooling_failed --input <path> --cwd <Repo>`;
nonzero exit: `capture procedural evidence: <firstLine(stderr)>`.

**`retryFinalVerification(r)`**:

1. Runs
   `review status --contract <v2> --action-eligibility --next-transition --lineage wave-one-final-verification-source --cwd <Repo>`,
   label `failed final-verification status` into `waveRetryStatus`.
2. Fails with `status did not publish the provider retry boundary: %+v`
   unless authority is present in state `escalated`, action
   `retry_final_verification`, disposition `final_verification_retry`, the
   retry block is present, and the transition is `collect` with reason
   `final_verification_retry_authorization_required` and exactly one input
   whose capture operation is `external.authorize_final_verification_retry`.
3. Builds the incident from the retry block and the authority (schema,
   class, lineage, terminal revision = authority revision, validating
   revision, target identity, failed evidence hash, finalize request
   digest), writes it (2.5) as `final-verification-incident.json`.
4. Runs
   `review retry-final-verification --contract <v2> --predecessor-lineage <authority lineage> --expected-predecessor-revision <authority revision> --successor-lineage wave-one-final-verification-successor --incident <path> --actor bench-maintainer --reason "retry after provider tooling failure" --maintainer-authorization <2.5> --cwd <Repo>`;
   `decodeWaveOperation` label `retry final verification`.
5. Fails with `provider-derived retry result = %+v` unless operation
   `review.retry_final_verification`, lineage the successor, predecessor the
   source, state `validating`, and target identity the retry target.
6. `Scratch["retry-target"]` = the retry target identity.

**`captureSuccessfulRetryEvidence(r)`**: runs
`review status --contract <v2> --next-transition --lineage wave-one-final-verification-successor --cwd <Repo>`,
label `retry successor status` into B3's `statusEnvelope`. Unless the
authority is the successor in state `validating` and `argument("target")`
equals `Scratch["retry-target"]`:
`retry successor changed the provider target: %+v`. Writes
`retry-passed.txt`; runs
`review capture-evidence --lineage wave-one-final-verification-successor --target <arg target> --expected-revision <arg expected-revision> --outcome passed --input <path> --cwd <Repo>`;
nonzero: `capture retry evidence: <firstLine(stderr)>`.

**`declineCandidateFromStatus(r)`**:

1. Runs
   `review status --contract <v2> --next-transition --lineage wave-one-candidate-decline --cwd <Repo>`,
   label `candidate decline status` into `statusEnvelope`. Fails with
   `status did not derive an exact v2 START: %+v` unless the target identity,
   base tree, current candidate tree and paths digest are non-empty, the
   paths are exactly `scripts/deploy.sh`, and the transition is `execute`
   with operation `review.start` and a non-empty command.
2. `Scratch["decline-target"]`, `["decline-base"]`, `["decline-tree"]`,
   `["decline-paths"]` = target identity, base tree, current candidate tree,
   paths digest.
3. `waveReviewInvocationArgs(command)`; runs those words as printed (in
   `Repo`, no `--cwd` added), label `candidate consent relay` into
   `waveConsentResult`. The decline invocation is the **last** choice whose
   answer is `declined`. Unless the action is `consent_required`, the target
   matches the status target and a decline invocation exists:
   `consent relay did not preserve the status target: %+v`.
4. `waveReviewInvocationArgs(decline)`; runs it, label `candidate decline`
   into `waveDeclinedStart`; unless action `declined`, consent
   `declined_this_candidate`, empty lineage and the status target:
   `decline result created or changed authority: %+v`.
5. Runs `review status --cwd <Repo>`, label `post-decline authority inventory`
   into `waveInventory`; unless complete, authoritative and with no entries:
   `decline created review authority: %+v`.

### 3.5 Atomic helpers (wave three)

**`readAtomicReviewStatusAt(r, cwd, lineage, selectors...)`**: one
invocation **in `cwd`** of
`review status --contract lsh.review-integration/v2 --next-transition --cwd <cwd> [--lineage <lineage>] <selectors...>`
(`--lineage` only when non-empty). Nonzero exit:
`atomic STATUS exited %d: <firstLine(stderr)>`. The untrimmed stdout is
decoded into `statusEnvelope` (failure `parse atomic STATUS: <err>`,
wrapped). `readAtomicReviewStatus(r, lineage)` uses `Repo` and no selectors.

**`resolveAtomicStartConsentAt(r, cwd, status, relay) (Observation, error)`**:
decodes the relay's stdout as `{action}` (failure
`parse printed START response: <err>`). Action `created`: returns `relay`
with no invocation. Any action other than `consent_required`:
`printed START action = %q, want created or consent_required`. Otherwise
decodes it as `waveConsentResult` (failure `parse START consent relay: <err>`)
and takes the **first** choice whose answer is `granted`. A consent target
other than `status.TargetIdentity`, or no grant:
`START consent did not bind the selectorless target: %+v`.
`waveReviewInvocationArgs(grant)`; runs those words in `cwd` (no `--cwd`
added); nonzero exit:
`emitted START consent grant exited %d: <firstLine(stderr)>`; else returns
the grant's observation.

**`startAtomicTransactionFromSelectorlessStatusAt(r, cwd, forbiddenLineages...) (string, error)`**:

1. `readAtomicReviewStatusAt(r, cwd, "")`; `lineage` = the execute argument
   named `lineage` (B3's `executeArgument`).
2. Kind not `execute`, operation not `review.start`, or empty lineage:
   `selectorless STATUS = %+v, want a runnable START with a derived lineage`
   (of the transition).
3. A non-empty authority lineage or state:
   `selectorless STATUS reused active authority instead of deriving a fresh compact transaction: %+v`
   (of `Authority`).
4. For each non-empty forbidden lineage equal to the authority lineage or to
   `lineage`:
   `selectorless STATUS reused forbidden lineage %q: authority=%+v transition=%+v`.
5. A non-empty execute argument `expected-untracked-inventory` or
   `intended-untracked`:
   `selectorless STATUS unexpectedly reused untracked selection inventory: %+v`
   (of the execute arguments).
6. B3's `runPrintedTransitionAt(r, cwd, status)`; nonzero exit:
   `printed selectorless START exited %d: <firstLine(stderr)>`.
7. `resolveAtomicStartConsentAt(r, cwd, status, started)`, then
   `decodeAtomicReviewStart(result, lineage)`; returns `lineage`.

`startAtomicTransactionFromSelectorlessStatus(r, forbidden...)` uses `Repo`.

**`proveCurrentStatusAndStartIgnoreSiblingWorktree(r)`**: an empty
`Scratch["atomic-sibling-worktree"]` fails with
`atomic sibling worktree fixture did not record its path`. Starts the
sibling transaction in that directory (error wrapped as
`start sibling transaction from its selectorless STATUS: %w`) and stores its
lineage in `Scratch["atomic-sibling-binding"]`. Starts the current
transaction in `Repo` with the sibling lineage forbidden (error wrapped as
`start current worktree from its selectorless STATUS: %w`). Then
`readAtomicReviewStatus(r, current)`; unless that authority is the current
lineage in state `reviewing`:
`explicit current-worktree STATUS = authority=%+v, want independent current reviewing transaction`.

**`captureAtomicReviewerSlotsWithTerminalVerifier(r, lineageID, includeCorrectableFinding, verifyTerminal)`**:
exactly four rounds, `capture` from 0. Each round:

1. `readAtomicReviewStatus(r, lineageID)`. Kind not `collect`, reason not
   `reviewer_results_required`, or no inputs:
   `atomic capture %d STATUS = %+v, want a reviewer-result slot`.
2. From the first input's arguments, `lineage`, `target`,
   `expected-revision`, `lens`, `order` (a later duplicate name wins). A
   lineage other than `lineageID` or any empty value:
   `atomic capture %d binding = %+v` (of the input). The lens is recorded.
3. Payload: B3's synthesized result (subject hash, `paths()`), or for round
   0 with `includeCorrectableFinding` the blocking payload (2.3). Written as
   `atomic-reviewer-<capture>.json`.
4. One **model run**
   `review capture-result --cwd <Repo> --lineage … --target … --expected-revision … --lens … --order … --input <path>`;
   nonzero: `capture atomic reviewer slot %d: <firstLine(stderr)>`.

After four rounds, a non-nil `verifyTerminal(lastCapture, lenses)` decides
the result; nil returns nil.

**`requireAtomicLastCaptureReviewerResults(observation, lenses)`**: decodes
the untrimmed stdout as
`{schema, state, acknowledgement (raw), reviewer_results: [{lens, findings (raw list), evidence, result_hash}]}`
(failure `decode final reviewer capture closure: <err>`). The canonical
lenses are `review-risk`, `review-resilience`, `review-readability`,
`review-reliability`. Schema other than `lsh.review-last-event-closure/v1`,
state other than `approved`, an absent acknowledgement (`null` counts as
present, 7.7), or `lenses` or the results not exactly four long:
`final reviewer capture closure = %+v, want approved acknowledgement with every canonical selected-lens result`.
For each position: the recorded lens and the result lens must be the
canonical one, findings empty, exactly one evidence line equal to
`inspected the complete frozen candidate scope named by the capture binding`,
and a result hash of `sha256:` plus 64 characters, else
`final reviewer result %d = %+v, want the canonical selected-lens readback`.

**`captureExactSelectedReviewerSlots(r, lineageID, includeCorrectableFinding)`**:

1. `readAtomicReviewStatus(r, lineageID)`. Unless the authority is
   `lineageID` in state `reviewing` and the transition is `collect` with
   reason `reviewer_results_required` and at least one input:
   `exact active STATUS = authority=%+v transition=%+v, want selected reviewer slots`.
2. Slot bindings: for every input at index `i`, the arguments `lineage`,
   `target`, `expected-revision`, `lens`, `order`; the input must be named
   `reviewer_result` with capture operation `review.capture-result`, a
   non-empty subject hash, lineage `lineageID`, non-empty target, revision
   and lens, and order equal to the decimal `i`, else
   `selected reviewer slot %d = %+v` (of the input). The initial bindings
   are the expected list.
3. For each expected slot (`capture` from 0): re-read the status, rebuild
   its bindings; a binding error or a count other than
   `len(expected) - capture`:
   `selected reviewer slots after %d captures = %+v, %v` (transition,
   error); any binding differing from `expected[capture + index]`:
   `selected reviewer slot order changed after %d captures: got=%+v want=%+v`.
   Then the payload as in the 4R loop (finding only for capture 0 when
   asked), written as `exact-selected-reviewer-<capture>.json`, and one
   **model run** capture-result with the first remaining binding (argv as
   above); nonzero: `capture selected reviewer slot %d: <firstLine(stderr)>`.
   Because a binding's order must equal its index, a second capture can
   never pass (7.3).
4. With `includeCorrectableFinding`: B3's
   `correctionStatusFromLastEventCapture` on the last capture (error
   returned); not continued:
   `final selected reviewer capture did not carry correction status continuation`;
   unless the continued authority is `lineageID` in `correction_required`
   with a `collect` transition, reason `correction_plan_required`, and one
   input `correction_lines` with capture operation
   `review.capture-correction-plan`:
   `full selected lens set did not advance to its correction-plan capture: authority=%+v transition=%+v`;
   else B3's `rememberCorrectionStatusContinuation(r, lineageID, status)`.
5. Without it: `readAtomicReviewStatus(r, lineageID)`; unless the authority
   is `lineageID` in `approved` and the transition is `execute` with reason
   `approved_acknowledgement_required` and operation
   `review.acknowledge-approved`:
   `clean full selected lens set did not expose pending acknowledgement: authority=%+v transition=%+v`;
   then `atomicAcknowledgementTokens(status, lineageID)` (only its error).

**`atomicAcknowledgementTokens(status, lineageID) ([]string, error)`**: the
execute arguments must be exactly five
(`acknowledgement arguments = %v, want five ordered values`), named in order
`cwd`, `lineage`, `target`, `expected-revision`, `token`, each with a
non-empty value and token, else
`acknowledgement argument %d = %+v, want %q`. Then the `lineage` value must
be `lineageID`, `target` the status target identity, `expected-revision`
the authority revision, and `token` exactly 64 characters, else
`acknowledgement binding does not match pending authority: authority=%+v target=%q execute=%+v`.
Returns the five `Token` strings.

**`sameAtomicAcknowledgement(want, got)`**: authority lineage, state,
revision, transition kind, reason, execute operation, command and argument
count must match, else
`restarted acknowledgement = authority=%+v transition=%+v, want authority=%+v transition=%+v`
(got first); then each argument (name, value, token) must match, else
`restarted acknowledgement argument %d = %+v, want %+v`.

**`requireAtomicLineageAcknowledged(r, lineageID, selectors...)`**, seven
counted invocations when it succeeds:

1. `readAtomicReviewStatusAt(r, Repo, lineageID, selectors...)`. Unless the
   authority is `lineageID`, `approved`, with a non-empty revision, and the
   transition is `execute` with reason `approved_acknowledgement_required`
   and operation `review.acknowledge-approved`:
   `pending approved STATUS = authority=%+v transition=%+v`.
2. `atomicAcknowledgementTokens`.
3. Re-read (same argv); `sameAtomicAcknowledgement(first, restarted)`.
4. Runs `review acknowledge-approved` followed by the five tokens with the
   last replaced by `--token=<wrong>`, where `<wrong>` is 64 `0`s, or 64 `1`s
   when the real token is 64 `0`s. Exit 0:
   `wrong acknowledgement binding unexpectedly succeeded: <stdout>`.
5. Re-read; a difference from the first read is wrapped as
   `wrong acknowledgement mutated the pending continuation: %w`.
6. `runPrintedTransition` of the restarted envelope; nonzero:
   `exact acknowledgement failed: <firstLine(stderr)>`. The same printed
   transition again; exit 0:
   `replayed acknowledgement unexpectedly succeeded: <stdout>`.
7. Runs `review status --cwd <Repo>`; the trimmed stdout (exit not checked)
   decoded as B4's `authorityHead` (failure
   `parse acknowledged lineage inventory: <err>`); an entry with
   `lineageID` fails with `acknowledged lineage %q remained durable: %+v`.

### 3.6 Journeys

Notation as in `bench-b4.md` 3.5: one line per step,
`name | Requires (by flags) | Args (Repo /R, Scratch staged-recovery-base /B) | markers`;
markers `fixture=`, `composite=`, `after=` name the function the field
references directly, `closure` means an inline or factory-built function
described after the journey. No step sets `Skip`, `DeadEnd`, `ModelRun`,
`AbortOnBlock`, `ByDesign` or `Stdin`. Every `Args` is B3's
`productArgs(...)` (the parts, then `--cwd <Repo>`). Capabilities are B3's
(`startCapability`, `captureResultCapability`
`[--lineage --target --expected-revision --lens --order --input]`,
`finalizeResultsCapability` `[--cwd --captured-results]`,
`finalizeEvidenceCapability` `[--cwd --captured-evidence]`,
`statusCapability` `[--next-transition --contract --cwd]`,
`validateCapability` `[--cwd --gate]`, `modeCapability` `[--cwd --json]`),
B4's (`recoverCapability`, `finalizeCorrectionCapability`
`[--cwd --correction-lines]`, `statusOnlyCapability` `[--cwd]`) or this
unit's (1.2). The exact tables are `contractB5Declarations`. All journeys
are `opted-in` (`reviewOptedIn`). Abbreviations: `C` =
`wave-one-corrected-delivery`, and the other lineage constants by name.

**`waveOneJourneys()`** (six, in this order):

1. `j44-corrected-current-changes-delivery` — Title
   `Corrected current-changes receipt: one exact linked-worktree delivery is discovered selector-free`;
   Source `issue #1819 + shape 3 (the squashed-delivery proof was hidden behind the wrong binding condition)`.
   - `fixture: linked worktree and local remote topology proven` (fixture=linkedWorktreeWithRemote)
   - `fixture: one exact code candidate proven staged` (fixture=stageWaveCandidate)
   - `review start in the linked worktree | startNamedCapability | review start --lineage C --cwd /R | after=rememberLineage`
   - `capture one blocking finding and finish the lens set | captureResultCapability | composite=captureCorrectableFinding`
   - `finalize reviewer results into correction-required | finalizeResultsCapability | review finalize --lineage C --captured-results=true --cwd /R | after=requireReviewState("correction_required", C)`
   - `derive and execute the correction submission descriptor | finalizeCorrectionCapability | composite=submitCorrectionPlan`
   - `fixture: corrected candidate proven to change only the reviewed path` (fixture=writeCorrectedCandidate)
   - `capture passed repository evidence for the provider correction target | captureOutcomeEvidenceCapability | composite=capturePassedCorrectionEvidence`
   - `execute the targeted validation submission descriptor and approve the corrected receipt | finalizeValidationCapability | composite=completeCorrectedReview`
   - `corrected receipt and advanced current snapshot are proven | statusCapability | review status --contract lsh.review-integration/v2 --lineage C --cwd /R | after=proveCorrectedReceipt`
   - `fixture: corrected candidate staged tree matches the receipt` (fixture=stageCorrectedTree)
   - `gate pre-commit on the corrected receipt | validateCapability | review validate --gate pre-commit --cwd /R | after: requireGateForLineage(observation, C, false)`
   - `fixture: exactly one clean delivery commit proven against upstream` (fixture=commitExactCorrectedDelivery)
   - `selector-free pre-push discovers the corrected receipt without recovery or another review | validateCapability | review validate --gate pre-push --cwd /R | after=proveCorrectedPrePush`
2. `j45-completed-final-verification-retry` — Title
   `Completed final-verification retry: provider successor remains authoritative in inventory and post-apply`;
   Source `issue #1915 + shape 3 (retry edge validation was gated on a validating-only successor)`.
   - `fixture: repo` (baseRepo); `fixture: one exact code candidate proven staged` (stageWaveCandidate)
   - `review start | startNamedCapability | review start --lineage retrySourceLineage --cwd /R | after=rememberLineage`
   - `capture every lens | captureResultCapability | composite=captureAllLenses` (B3)
   - `finalize reviewer results into final verification | finalizeResultsCapability | review finalize --lineage <source> --captured-results=true --cwd /R | after: requireReviewState("validating", source)`
   - `capture procedural final-verification failure | captureOutcomeEvidenceCapability | composite=captureProceduralFinalVerification`
   - `complete failed final verification | finalizeProceduralFailureCapability | review finalize --lineage <source> --captured-evidence=true --failed=true --cwd /R | after: requireReviewState("escalated", source)`
   - `derive provider retry binding and create its validating successor | retryFinalVerificationCapability | composite=retryFinalVerification`
   - `capture successful evidence against the frozen retry target | captureOutcomeEvidenceCapability | composite=captureSuccessfulRetryEvidence`
   - `complete the retry successor | finalizeValidationCapability | review finalize --lineage <successor> --captured-evidence=true --cwd /R | after: requireReviewState("approved", successor)`
   - `whole inventory remains complete and authoritative | statusOnlyCapability | review status --cwd /R | after=proveCompletedRetryInventory`
   - `selector-free post-apply remains owned by the completed retry successor | validateCapability | review validate --gate post-apply --cwd /R | after: requireGateForLineage(observation, successor, false)`
3. `j46-correction-required-staged-recovery` — Title
   `Correction-required base diff: negotiated staged recovery receives a fresh review and delivers`;
   Source `issue #1921`.
   - `fixture: linked worktree and remote` (linkedWorktreeWithRemote); `fixture: commit base-diff candidate` (commitStagedRecoveryCandidate)
   - `start workspace-projected base-diff review | statusCapability | closure`: readStatusFor(`--lineage <source> --base-ref <Scratch staged-recovery-base>`) (error returned); a kind other than `execute` fails with
     `expected an execute review.start transition for the staged recovery base-diff candidate, got %q`; `runPrintedTransition` (error returned); a nonzero exit fails with
     `negotiated staged base-diff start failed: exit=%d stderr=%s` (the **whole** stderr). The operation and the result body are not checked.
   - `capture blocker on predecessor | captureResultCapability | closure`: `captureCorrectableFindingFor(r, stagedPredecessorSelectors(sandbox)...)`
   - `enter correction-required | finalizeResultsCapability | review finalize --lineage <source> --captured-results=true --cwd /R`
   - `forecast correction | finalizeCorrectionCapability | review finalize --lineage <source> --correction-lines 3 --cwd /R`
   - `fixture: exact correction and migration staged with noise outside index` (stageExpandedCorrection)
   - `negotiate and execute staged recovery | recoverCapability | composite=recoverStagedCorrection`
   - `fresh successor reviewer pass | captureResultCapability | closure`: B3's `captureAllLensesFor(r, stagedRecoverySelectors(sandbox)...)`
   - `finish successor review | finalizeResultsCapability | review finalize --lineage <successor> --captured-results=true --cwd /R`
   - `capture successor verification | captureOutcomeEvidenceCapability | closure`: B3's `captureFinalEvidenceFor(r, stagedRecoverySelectors(sandbox)...)`
   - `approve fresh successor | finalizeEvidenceCapability | review finalize --lineage <successor> --captured-evidence=true --cwd /R`
   - `gate exact staged candidate at pre-commit | validateCapability | review validate --lineage <successor> --gate pre-commit --cwd /R | after=requireStagedSuccessorGate`
   - `fixture: commit reviewed overlay and remove unstaged noise` (commitRecoveredStagedOverlay)
   - `gate recovered delivery at pre-push | validateCapability | review validate --lineage <successor> --gate pre-push --cwd /R | after=requireStagedSuccessorGate`
   - `gate recovered delivery at pre-pr | validateCapability | review validate --lineage <successor> --gate pre-pr --base-ref origin/feature --cwd /R | after=requireStagedSuccessorGate`
4. `j48-recovered-workspace-preserves-full-candidate-scope` — Title
   `Recovered workspace correction: terminal authorities preserve the complete candidate scope`;
   Source `issue #2090`. `S` = `fullScopeLineage`, `U` = `fullScopeSuccessor`.
   - `fixture: repository` (baseRepo); `fixture: two-path candidate staged` (stageFullScopeCandidate)
   - `start two-path review | startNamedCapability | review start --lineage S --cwd /R` (no After)
   - `capture blocker and complete lenses | captureResultCapability | composite=captureCorrectableFinding`
   - `enter correction-required | finalizeResultsCapability | review finalize --lineage S --captured-results=true --cwd /R`
   - `forecast strict-subset correction | finalizeCorrectionCapability | review finalize --lineage S --correction-lines 2 --cwd /R`
   - `fixture: correction touches only candidate.go` (writeCorrectedCandidate)
   - `capture correction-local repository evidence | captureOutcomeEvidenceCapability | closure`: `capturePassedCorrectionEvidenceFor(r, S)`
   - `approve corrected full candidate | finalizeValidationCapability | closure`: `completeCorrectedReviewFor(r, S)`
   - `fixture: stage exact corrected candidate` (stageFullCorrectedTree)
   - `corrected authority preserves full tree and paths | statusCapability | review status --contract lsh.review-integration/v2 --lineage S --cwd /R | after: proveFullScopeStatus(S, "full-scope-tree")`
   - `immediate corrected pre-commit allows | validateCapability | review validate --lineage S --gate pre-commit --cwd /R | after: requireGateForLineage(observation, S, false)`
   - `fixture: reviewed companion bytes drift` (driftFullScopeCandidate)
   - `follow scope denial into recovered successor | recoverCapability | composite=recoverFullScopeCandidate`
   - `complete successor lenses | captureResultCapability | closure`: `captureAllLensesFor(r, "--lineage", U)`
   - `finish successor review | finalizeResultsCapability | review finalize --lineage U --captured-results=true --cwd /R`
   - `capture successor verification | captureOutcomeEvidenceCapability | closure`: `captureFinalEvidenceFor(r, "--lineage", U)`
   - `approve recovered successor | finalizeEvidenceCapability | review finalize --lineage U --captured-evidence=true --cwd /R`
   - `successor preserves full tree and paths | statusCapability | review status --contract lsh.review-integration/v2 --lineage U --cwd /R | after: proveFullScopeStatus(U, "recovered-tree")`
   - `immediate successor pre-commit allows | validateCapability | review validate --lineage U --gate pre-commit --cwd /R | after: requireGateForLineage(observation, U, false)`
   - `fixture: add path outside recovered scope` (addFullScopePathDrift)
   - `path drift still fails closed | validateCapability | review validate --lineage U --gate pre-commit --cwd /R | after=requireFullScopeDrift`
5. `j50-candidate-decline-denies-generically-then-disabled` — Title
   `Candidate decline creates no review authority; a later gate denies generically, or reaches ordinary unmanaged delivery once reviews are disabled`;
   Source `issue #2045 (Wave 5 Slice 6 downgrade)`.
   - `fixture: repository` (baseRepo); `fixture: high-risk candidate declared in the index` (prepareDeclinedCandidate)
   - `derive v2 START and execute emitted relay and decline | statusCapability | composite=declineCandidateFromStatus`
   - `fixture: exact declared candidate remains unchanged` (proveDeclinedCandidateStaged)
   - `reviews still on: the declined candidate denies exactly like any never-reviewed candidate | validateCapability | review validate --gate pre-commit --cwd /R | after=requireCandidateDeclineGateDeniesGenerically`
   - `disable reviews for the clone | modeCapability | review mode disable --scope clone --json --cwd /R`
   - `reviews off: the identical declined candidate reaches ordinary unmanaged delivery | validateCapability | review validate --gate pre-commit --cwd /R | after=requireDisabledUnmanagedGate`
6. `j65-selectorless-committed-correction-continuation` — Title
   `Committed-only correction: selector-less status and finalize rebuild the frozen base boundary`;
   Source `issue #1925`. `K` = `committedCorrectionLineage`.
   - `fixture: repository` (baseRepo); `fixture: committed four-line base-diff candidate` (commitSelectorlessCorrectionCandidate)
   - `start committed-only review | statusCapability | composite=startCommittedCorrection`
   - `capture one blocking finding and finish the lens set | captureResultCapability | closure`: `captureCorrectableFindingFor(r, "--lineage", K, "--base-ref", Scratch["staged-recovery-base"])`
   - `enter correction-required | finalizeResultsCapability | review finalize --lineage K --captured-results=true --cwd /R`
   - `forecast the bounded correction | finalizeCorrectionCapability | review finalize --lineage K --correction-lines 2 --cwd /R`
   - `fixture: commit the two-line in-budget correction` (commitSelectorlessCorrectedCandidate)
   - `selector-less status requests and captures repository evidence | captureOutcomeEvidenceCapability | closure`: `capturePassedCorrectionEvidenceFor(r, "")`
   - `selector-less status submits targeted validation and mints receipt | finalizeValidationCapability | closure`: `completeCorrectedReviewFor(r, "")`

Closures read `Scratch` and the sandbox when they run, not when the journey
is built.

**`waveThreeJourneys()`**: one journey,
`j59-current-status-and-start-ignore-sibling-worktree-transaction` — Title
`#3587: selectorless current STATUS and START ignore an unrelated sibling worktree transaction`;
Source `#3587: compact atomic review is bound to the selected worktree and candidate, never ambient sibling authority`.
`fixture: repository` (baseRepo);
`fixture: sibling worktree stages the same candidate independently` (stageAtomicSiblingWorktrees);
`selectorless STATUS and current-worktree START ignore the sibling worktree transaction | atomicReviewStatusCapability | composite=proveCurrentStatusAndStartIgnoreSiblingWorktree`.

Each constructor builds a fresh slice on every call.

### 3.7 Fixture outcomes

Running a journey's fixtures against real git (B2 sandbox with a resolved
root) leaves (pinned by the fixture tests):

| Fixtures | Repo | State |
|---|---|---|
| j44/j46 first fixture | `home/demo-worktree`, branch `feature`, upstream `origin/feature` = `Scratch delivery-base` | clean; `Remote` = `home/demo-remote.git` |
| + `stageWaveCandidate`, `writeCorrectedCandidate` | same | `AM candidate.go` (staged `return 1`, worktree `return 2`) |
| + `stageCorrectedTree`, `commitExactCorrectedDelivery` (tree preset) | same | log `fix: correct candidate`, `initial`; clean |
| j48 `stageFullScopeCandidate` | `home/demo` | `A  candidate.go`, `A  companion.txt` |
| j46 `commitStagedRecoveryCandidate` + `stageExpandedCorrection` | `home/demo` (in the test) | log `feat: add reviewed candidate`, `initial`; ` M README.md`, `M  candidate.go`, `A  migration.sql`, `?? scratch.txt` |
| + `commitRecoveredStagedOverlay` | same | log `fix: deliver staged recovery` on top; clean; commit tree = `staged-recovery-tree` |
| j65 both commits | `home/demo` | log `fix: correct selectorless candidate`, `feat: add selectorless candidate`, `initial`; clean |
| j50 `prepareDeclinedCandidate` | `home/demo` | `A  scripts/deploy.sh` (100644) |
| j59 | `home/demo` and `atomic-sibling-worktree` (detached at `HEAD`) | both `A  internal/auth/session.go` |

## 4. Invariants

- Both constructors' journeys pass B2's `validateCorpus`; IDs are unique
  across the corpus (`journeys_id_collision_test.go`).
- Only j59 survives B6's retirement map into `Journeys()` (B3's manifest
  pins its position); the six wave-one journeys are declarations only, while
  most of their helpers are live through B3, B4, B6, B7 and B8.
- Every START, recovery, acknowledgement and decline runs the command the
  product printed (B3's printed-command runner or
  `waveReviewInvocationArgs`), never a rebuilt one; only the deliberately
  wrong acknowledgement swaps the token.
- Submission descriptors run in the sandbox root, never in `Repo`, and must
  not carry `--cwd` or any path under the root.
- Reviewer captures are model runs; every other invocation is not.
- The carried correction STATUS is read as the exact bytes the product
  printed.

## 5. Seam

Built mechanically with `go/types` (`golang.org/x/tools/go/packages`,
`Tests: true`, run inside `bench/`; scratch program under
`/private/tmp/claude-501/s/834082834942/b5-spec/`), counting identifiers
declared in the two unit files and used in other files of the module (tests
included, `bench_b5_contract_test.go` not yet present). **70 identifiers flow
out, 102 flow in.** Fields of anonymous structs count separately.

### 5.1 Identifiers the unit defines and others use

```go
// journeys_wave1.go
const reviewContractV2 = "lsh.review-integration/v2"
var startNamedCapability, finalizeValidationCapability *Capability
type waveOperationResult    // fields LineageID, State, TargetIdentity used outside
type waveCorrectionStatus   // Schema, Authority{LineageID, State, Revision}, Receipt{Status, Identity}, Action,
                            // Projection{Paths}, ValidationRequest{RequestHash, CorrectionTargetIdentity},
                            // NextTransition{Kind, ReasonCode, Collect{Inputs{CaptureOperation, Arguments{Name, Value}, Submission}}, Execute{Operation}}
type waveSubmissionDescriptor // every field
type waveSubmissionValue      // every field
type waveGateResult         // Result, Allowed, Reason, Context{LineageID, Denial{Stage, Code}}
func decodeWaveObservation(observation Observation, target any, label string) error
func decodeWaveOperation(observation Observation, label string) (waveOperationResult, error)
func waveReviewInvocationArgs(invocation string) ([]string, error)
func requireCandidateDeclineGateDeniesGenerically(_ *Sandbox, observation Observation) error
func stageWaveCandidate(sandbox *Sandbox) error
func writeCorrectedCandidate(sandbox *Sandbox) error
func readCorrectionStatusForContract(r *journeyRun, lineage, contract string) (waveCorrectionStatus, error)
func correctionSubmissionArguments(r *journeyRun, status waveCorrectionStatus, reason, slot, value string) ([]string, error)
func requireReviewState(state, lineage string) func(*Sandbox, Observation) error
func waveOneJourneys() []Journey

// journeys_wave3.go
const atomicBurnInitialKey = "atomic-burn-initial-binding"
var atomicReviewStatusCapability *Capability
func readAtomicReviewStatus(r *journeyRun, lineage string) (statusEnvelope, error)
func startAtomicTransactionFromSelectorlessStatus(r *journeyRun, forbiddenLineages ...string) (string, error)
func stageAtomicHighRiskCorrectionCandidate(sandbox *Sandbox) error
func captureAtomicReviewerSlotsWithTerminalVerifier(r *journeyRun, lineageID string, includeCorrectableFinding bool, verifyTerminal func(Observation, []string) error) error
func requireAtomicLastCaptureReviewerResults(observation Observation, lenses []string) error
func captureExactSelectedReviewerSlots(r *journeyRun, lineageID string, includeCorrectableFinding bool) error
func requireAtomicLineageAcknowledged(r *journeyRun, lineageID string, selectors ...string) error
func waveThreeJourneys() []Journey
```

Users by unit (identifier counts include fields):

- **B1, B2**: none.
- **B3** (7; `journeys.go`, `journeys_review_helpers.go`,
  `axis_compatibility.go`): both constructors, `reviewContractV2`,
  `startNamedCapability`, `readAtomicReviewStatus`,
  `captureExactSelectedReviewerSlots`, `requireAtomicLineageAcknowledged`.
- **B4** (9; `journeys_wave5.go`, `journeys_zero_delta.go`,
  `journeys_lens_context_budget.go`): `reviewContractV2`,
  `startNamedCapability`, `waveGateResult` with `Result`, `Allowed`,
  `Reason`, `Context`, `Denial`, `Code`.
- **B6** (50; `journeys_atomic_review.go`, `journeys_capture_evidence_v5.go`,
  `journeys_capture_result_dry_run.go`, `journeys_finding_id_prefix.go`,
  `journeys_frozen_lineage_resume.go`, `journeys_scope_changed_fixture.go`):
  every atomic helper of 5.1, `atomicBurnInitialKey`,
  `atomicReviewStatusCapability`, `finalizeValidationCapability`,
  `stageWaveCandidate`, `writeCorrectedCandidate`,
  `readCorrectionStatusForContract`, `correctionSubmissionArguments`,
  `decodeWaveOperation`, `requireReviewState`, and the descriptor and
  correction-status fields (`journeys_capture_evidence_v5.go`).
- **B7** (18; `store_record.go`, `journeys_issue1800.go`,
  `journeys_issue2879.go`, `journeys_issue2995.go`): `decodeWaveObservation`,
  `readCorrectionStatusForContract` and `waveCorrectionStatus` fields
  (`Authority`, `Projection.Paths`, `Receipt.Status`, transition kind,
  reason, execute operation), `captureExactSelectedReviewerSlots`,
  `stageWaveCandidate`, `startNamedCapability`, `reviewContractV2`.
- **B8** (16; `journeys_reviewed_superset.go`, `journeys_issue_2031.go`,
  `journeys_issue3587.go`, `journeys_provider_capture.go`,
  `journeys_staged_delivery.go` and others): `reviewContractV2`,
  `startNamedCapability`, `waveGateResult` (`Allowed`, `Result`,
  `Context.LineageID`, `Denial.Stage`, `Denial.Code`),
  `waveOperationResult` (`LineageID`, `State`, `TargetIdentity`),
  `decodeWaveOperation`, `requireAtomicLineageAcknowledged`,
  `stageWaveCandidate`.
- **Tests**: `journeys_wave1_test.go` (16: `waveReviewInvocationArgs`,
  `readCorrectionStatusForContract`, `correctionSubmissionArguments`,
  `requireCandidateDeclineGateDeniesGenerically`, `waveCorrectionStatus`
  fields), `journeys_id_collision_test.go` (both constructors, mapped to
  their **file names**), `journeys_atomic_review_test.go`
  (`atomicReviewStatusCapability`), `bench_b4_contract_test.go`
  (`waveGateResult.Context.Denial`).

Not used outside the unit (internal; **`bench_b5_contract_test.go` refers
to all of them**, so keep names and signatures or update that test with
them): `retryFinalVerificationCapability`,
`captureOutcomeEvidenceCapability`, `finalizeProceduralFailureCapability`,
every other constant of 1.1, `waveTransitionArgument` (by name),
`waveRetryStatus`, `waveFinalVerificationIncident`, `waveInventory`,
`waveConsentResult`, `waveDeclinedStart`, `atomicReviewStartResult`,
`readAtomicReviewStatusAt`, `startAtomicTransactionFromSelectorlessStatusAt`,
`resolveAtomicStartConsentAt`, `decodeAtomicReviewStart`,
`atomicAcknowledgementTokens`, `sameAtomicAcknowledgement`,
`proveCurrentStatusAndStartIgnoreSiblingWorktree`, and every fixture,
selector, composite and check of 3.2 to 3.4 not listed in 5.1.

### 5.2 Identifiers the unit uses from the rest of the module (102)

- **B1** (5; `classify.go`, `metrics.go`): `Observation` (`ExitCode`,
  `Stdout`, `Stderr`), `firstLine`.
- **B2** (28; `runner.go`): `Sandbox` (`Repo`, `Root`, `Scratch`; methods
  `git`, `write`, `readBack`), `journeyRun` (`sandbox`; `run`, `runAt`),
  `Journey` (`ID`, `Title`, `Source`, `Review`, `Steps`), `Step` (`Name`,
  `Fixture`, `Requires`, `Args`, `Composite`, `After`), `Capability`
  (`Verb`, `Flags`), `reviewOptedIn`.
- **B3** (57; `journeys.go`, `journeys_review_helpers.go`): the capability
  vars `captureResultCapability`, `finalizeEvidenceCapability`,
  `finalizeResultsCapability`, `modeCapability`, `statusCapability`,
  `validateCapability`; `statusEnvelope` (`Authority`, `TargetIdentity`,
  `Projection`, `NextTransition` and their nested fields, methods
  `argument`, `executeArgument`, `paths`); `baseRepo`, `withRemote`,
  `productArgs`, `rememberLineage`, `readStatus`, `readStatusFor`,
  `captureAllLenses`, `captureAllLensesFor`,
  `captureAllLensesWithLastCaptureFor`, `captureFinalEvidenceFor`,
  `correctionStatusFromLastEventCapture`,
  `rememberCorrectionStatusContinuation`,
  `readCorrectionPlanStatusContinuation`, `synthesizeReviewerResult`,
  `writeScratch`, `printedCommandArguments`, `runPrintedTransition`,
  `runPrintedTransitionAt`.
- **B4** (15; `journeys_edge.go`): `gitOut`, `productArgsFor`,
  `linkedWorktree`, `gateDenial` (`Result`, `Context`, `ScopeChange`,
  `PredecessorLineageID`, `PredecessorRevision`), `authorityHead`
  (`Entries`), `authorityEntry.LineageID`, `recoverCapability`,
  `finalizeCorrectionCapability`, `statusOnlyCapability`.
- **B6** (1; `journeys_capture_evidence_v5.go`):
  `stageCaptureEvidenceDescriptorCorrection`.

B5 and B6 call each other in both directions (B6 defines the fixture above;
B5 defines the atomic helpers B6 drives), so they compile only together.

### 5.3 File names and build tags

No file carries a build constraint. `journeys_id_collision_test.go` maps
`waveOneJourneys` to `journeys_wave1.go` and `waveThreeJourneys` to
`journeys_wave3.go` for its messages, and
`TestJourneySourcesCoverTheWholeCorpus` requires both: keep the
file-to-constructor mapping or update that test with it.

### 5.4 Names declared by test files

Non-test code must not declare names starting with `contractB5`, nor the
names declared by `journeys_wave1_test.go` (`correctionPlanStatusJSON`,
`correctionPlanStatusTestRun`, `rememberCorrectionPlanStatusForTest`), nor
the lists of `bench-b1.md` to `bench-b4.md` 5.4.

### 5.5 Documents and other modules

- Comments in `journeys_wave1.go` record the deletion of j51 and of the old
  j50 drift fixtures and point at `journeys_wave5.go` (B4) for the
  replacement evidence; nothing reads them.
- The partition (`bench-partition.md`) lists the unit; its B5 row reflects
  5.1.

## 6. Tests

Existing tests that cover B5:

| Test file | What of B5 | Superseded by the contract test? |
|---|---|---|
| `journeys_wave1_test.go` | `TestWaveReviewInvocationArgs`; `TestRememberCorrectionStatusContinuationPreservesExactRawStatusJSON` (carried raw bytes, decoded as `waveCorrectionStatus`); `TestCarriedCorrectionPlanStatusSurvivesInspectionAndPlanReads`; `TestCorrectionSubmissionArgumentsRejectsShortDescriptor`; `TestRequireCandidateDeclineGateDeniesGenerically` | Yes, all five (`TestContractB5WaveReviewInvocationArgs`, `…CaptureCorrectableFinding`, `…ReadCorrectionStatusForContract`, `…ResultTypes`, `…CorrectionSubmissionArguments`, `…GateChecks`). It compiles against the spec's names, so it may stay as a second pin; the partition lists it as a keeper. |
| `journeys_id_collision_test.go` | IDs of both constructors unique across files | No: corpus-wide. |
| `journeys_atomic_review_test.go` | j59's wording (`TestAtomicReviewJourneysRatifyAcknowledgementContract`), `atomicReviewStatusCapability` as j111's final requirement | No: B6's declaration checks. |
| `journeys_review_authority_test.go` | j59 registered, and the driven `TestPortableReviewAuthorityJourneys` (only with `LSH_BENCH_BINARY`) | No: the driven pin for B5 and B6. |
| `bench_b3_contract_test.go`, `journeys_manifest_test.go` | j59's ID, position and review mode | No: B3's and corpus-wide pins. |
| `bench_b4_contract_test.go` | `waveGateResult` through j61's denial check | No: B4's pin. |

Added: `bench/bench_b5_contract_test.go`, 43 tests (`TestContractB5…`). A
scripted shell stand-in replaces the binary: it answers the n-th process
start (counted or not) with a scripted stdout, stderr and exit code, and
records each start's working directory and argv, so argv, order, cwd,
counting, read-backs and model-run marks are observed through `journeyRun`'s
accumulator. Coverage: constants and the six capabilities; which journeys
are live; both constructors field by field with each `Args` evaluated and
the function each Fixture, Composite and After references; each inline
closure driven to its first invocation and decision; every result type's
fields, order and tags; the three decoders and the invocation parser; every
After check of 3.3 with its messages; every fixture against real git
(contents, index, commits, worktree topology, Scratch keys, proof
failures); every composite of 3.4 and 3.5 with exact argv, cwd, scratch
files (finding payload, targeted validation, incident bytes and digest,
both authorizations) and the main failures; the oddities 7.1 to 7.7.

### Not pinned by a test

- Real journeys against a built `lsh` (the partition's per-unit driven run:
  `lsh-bench run --binary <lsh> --only j59-current-status-and-start-ignore-sibling-worktree-transaction`;
  the wave-one journeys are not in `Journeys()` and cannot be selected).
- Messages whose `%+v` includes a non-nil pointer (it prints an address):
  `staged recovery was not negotiated`, `correction is not waiting on
  repository verification`, `provider validation request changed`,
  `status did not publish the provider retry boundary`, the two
  `submission descriptor … = %+v` messages with a non-nil value, and any
  `waveGateResult` or `statusEnvelope` print with a denial or continuation
  present. Only their prefixes are pinned.
- Proof failures that need a misbehaving git (`linkedWorktreeWithRemote`'s
  ahead-of-upstream message, read errors in every fixture, the
  `stageExpandedCorrection` write-tree failure) and fixture write failures.
- `captureAtomicReviewerSlotsWithTerminalVerifier`'s duplicate-argument
  rule (a later argument with the same name wins) and the bindings check's
  order of evaluation beyond the first failure.
- `parse START consent relay` (unreachable once the `{action}` decode
  succeeded) and `decodeWaveOperation`'s exact envelope-type text in its
  first parse error (it names the Go JSON implementation's type).
- `waveSubmissionDescriptor.Values` and the `Domain`, `Schema`,
  `AllowedValues` fields: declared for B6, never read here.

## 7. Defects and oddities (pinned as-is)

1. **The carried correction STATUS is never consumed.** Once a blocking
   capture carries a plan-stage STATUS for a lineage, every later
   `readCorrectionStatusForContract` for that lineage returns those stale
   bytes without asking the product, so `capturePassedCorrectionEvidence`
   in j44 and j48 would refuse with "not waiting on repository
   verification". j65 escapes it by passing an empty lineage.
2. **`completeCorrectedReviewForContract` on v2 compares the result lineage
   even when the requested lineage is empty**, so j65's last step demands
   a result with an empty lineage; the non-v2 branch skips the check.
3. **`captureExactSelectedReviewerSlots` works for one selected slot only.**
   A binding's order must equal its index, and the re-read slots must equal
   the expected slots shifted by the capture count; with two or more slots
   the second round always fails.
4. **Consent choices are picked differently**: the decline drive takes the
   last `declined` choice, the START grant the first `granted` one.
5. **Several checks ignore the exit code**: the candidate-decline gate
   (decodes first), the full-scope denial and drift checks,
   `decodeAtomicReviewStart`, the START relay parse, the acknowledged
   inventory read, and the j46 start closure ignores the started result's
   body.
6. **An empty sandbox `Root` makes every descriptor token a leak**
   (`strings.Contains(token, "")`).
7. **`requireAtomicLastCaptureReviewerResults` accepts
   `"acknowledgement": null`** (a raw `null` is four bytes long).
8. **Capability declarations do not match the argv.** j44's capture step
   declares `captureResultCapability` (no `--cwd`) for a capture that passes
   `--cwd`; finalize steps declaring `finalizeResultsCapability` or
   `finalizeEvidenceCapability` pass `--lineage`; j45's `complete the retry
   successor` declares `--validation` and passes none; j46, j50 and j65
   composites declare `statusCapability` for drives that also start,
   capture, relay and decline; j59 declares `--lineage` for a selector-less
   read first.
9. **Write-only Scratch keys**: `staged-recovery-tree`, `decline-target`,
   `decline-base`, `decline-paths` and `atomic-sibling-binding` are stored
   and never read; `stageExpandedCorrection` stores its tree even when
   `write-tree` fails.
10. **Most of the unit's journeys are dead data**: six of seven journeys are
    retired by B6's map, yet their helpers stay live through B3, B4, B6, B7
    and B8.
11. **Decoding is not uniform**: wave-one decodes trimmed stdout, wave-three
    the untrimmed stdout (harmless for JSON); `decodeWaveOperation` unwraps
    only an object-valued `result`.
12. **`waveCorrectionStatus`'s collect-input arguments are untagged**
    (`Name`, `Value` match JSON keys case-insensitively), unlike every other
    field.
13. **`atomicBurnInitialKey` is declared here but used only by B6.**
14. **`waveReviewInvocationArgs`' comment speaks of a six-line recovery
    authorization**; the authorizations this unit builds have seven and
    twelve lines.
15. **`proveFullScopeStatus` compares the paths digest with
    `Scratch["correction-paths"]`**, which is empty unless an evidence
    capture ran first, so the comparison is vacuous then.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `bench/journeys_id_collision_test.go` | deleted; rewritten as `bench/corpus_integrity_test.go` (`bench-tests-t1.md`) |
| `bench/journeys_manifest_test.go` | deleted; rewritten as `bench/corpus_manifest_test.go` (`bench-tests-t1.md`) |
| `bench/journeys_review_authority_test.go` | deleted; rewritten as `bench/driven_authority_journeys_test.go` (`bench-tests-t1.md`) |

It also names 6 test functions that no longer exist, removed with the deleted files or renamed by the rewrite: `TestAtomicReviewJourneysRatifyAcknowledgementContract`, `TestCarriedCorrectionPlanStatusSurvivesInspectionAndPlanReads`, `TestCorrectionSubmissionArgumentsRejectsShortDescriptor`, `TestRememberCorrectionStatusContinuationPreservesExactRawStatusJSON`, `TestRequireCandidateDeclineGateDeniesGenerically`, `TestWaveReviewInvocationArgs`.
