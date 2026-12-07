package main

// Wave-one journeys: corrected current-changes delivery, the final
// verification retry, negotiated staged recovery, full-scope recovery,
// candidate decline and the selector-less committed correction. The journeys
// themselves are retired from the live corpus, but the result types,
// decoders, fixtures and composites below are shared by later journey files.
//
// The former j51 journey and the earlier j50 drift fixtures were removed; the
// evidence they produced now lives in journeys_wave5.go.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	correctedDeliveryLineage   = "wave-one-corrected-delivery"
	retrySourceLineage         = "wave-one-final-verification-source"
	retrySuccessorLineage      = "wave-one-final-verification-successor"
	stagedRecoveryLineage      = "wave-one-staged-recovery-source"
	stagedSuccessorLineage     = "wave-one-staged-recovery-successor"
	fullScopeLineage           = "wave-one-full-scope-source"
	fullScopeSuccessor         = "wave-one-full-scope-successor"
	committedCorrectionLineage = "wave-one-committed-correction"
	declineCandidateLineage    = "wave-one-candidate-decline"
	declineCandidatePath       = "scripts/deploy.sh"
	declineCandidateContents   = "#!/bin/sh\necho deploy\n"
	reviewContractV2           = "lsh.review-integration/v2"
)

var (
	startNamedCapability = &Capability{
		Verb:  []string{"review", "start"},
		Flags: []string{"--cwd", "--lineage"},
	}
	captureOutcomeEvidenceCapability = &Capability{
		Verb:  []string{"review", "capture-evidence"},
		Flags: []string{"--cwd", "--lineage", "--target", "--expected-revision", "--outcome", "--input"},
	}
	finalizeValidationCapability = &Capability{
		Verb:  []string{"review", "finalize"},
		Flags: []string{"--cwd", "--lineage", "--validation", "--captured-evidence"},
	}
	finalizeProceduralFailureCapability = &Capability{
		Verb:  []string{"review", "finalize"},
		Flags: []string{"--cwd", "--lineage", "--captured-evidence", "--failed"},
	}
	retryFinalVerificationCapability = &Capability{
		Verb: []string{"review", "retry-final-verification"},
		Flags: []string{"--cwd", "--contract", "--predecessor-lineage", "--expected-predecessor-revision",
			"--successor-lineage", "--incident", "--actor", "--reason", "--maintainer-authorization"},
	}
)

// ---------------------------------------------------------------------------
// Result types (JSON subsets of product output)
// ---------------------------------------------------------------------------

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
				Arguments        []struct{ Name, Value string } `json:"arguments"`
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

// ---------------------------------------------------------------------------
// Decoders
// ---------------------------------------------------------------------------

// decodeWaveObservation refuses a failed invocation, then decodes its trimmed
// stdout into target.
func decodeWaveObservation(observation Observation, target any, label string) error {
	if observation.ExitCode != 0 {
		return fmt.Errorf("%s exited %d: %s", label, observation.ExitCode, firstLine(observation.Stderr))
	}
	if err := json.Unmarshal([]byte(strings.TrimSpace(observation.Stdout)), target); err != nil {
		return fmt.Errorf("parse %s: %w (stderr: %s)", label, err, firstLine(observation.Stderr))
	}
	return nil
}

// decodeWaveOperation decodes an operation result, unwrapping an object-valued
// "result" envelope when the product prints one.
func decodeWaveOperation(observation Observation, label string) (waveOperationResult, error) {
	var result waveOperationResult
	if observation.ExitCode != 0 {
		return result, fmt.Errorf("%s exited %d: %s", label, observation.ExitCode, firstLine(observation.Stderr))
	}
	body := []byte(strings.TrimSpace(observation.Stdout))
	var envelope struct {
		Result json.RawMessage `json:"result"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		return result, fmt.Errorf("parse %s: %w", label, err)
	}
	payload := body
	if len(envelope.Result) > 0 && envelope.Result[0] == '{' {
		payload = envelope.Result
	}
	if err := json.Unmarshal(payload, &result); err != nil {
		return result, fmt.Errorf("parse %s result: %w", label, err)
	}
	return result, nil
}

// waveReviewInvocationArgs turns an invocation the product printed (a START,
// consent relay, decline or recovery with a multi-line authorization) into
// the argv after "lsh", insisting that it is a review command.
func waveReviewInvocationArgs(invocation string) ([]string, error) {
	words, err := printedCommandArguments(invocation)
	if err != nil {
		return nil, fmt.Errorf("invalid emitted review invocation: %w", err)
	}
	if len(words) < 2 || words[0] != "review" {
		return nil, fmt.Errorf("invalid emitted review invocation %q", invocation)
	}
	return words, nil
}

// ---------------------------------------------------------------------------
// Fixtures
// ---------------------------------------------------------------------------

func b5WriteRepoFile(sandbox *Sandbox, name, content string) error {
	return sandbox.write(filepath.Join(sandbox.Repo, name), content)
}

func linkedWorktreeWithRemote(sandbox *Sandbox) error {
	if err := linkedWorktree(sandbox); err != nil {
		return err
	}
	if err := withRemote(sandbox); err != nil {
		return err
	}
	head, err := gitOut(sandbox, sandbox.Repo, "rev-parse", "HEAD")
	if err != nil {
		return err
	}
	upstream, err := gitOut(sandbox, sandbox.Repo, "rev-parse", "@{upstream}")
	if err != nil {
		return err
	}
	if head != upstream {
		return fmt.Errorf("linked-worktree fixture starts ahead of its local remote: HEAD %s, upstream %s", head, upstream)
	}
	sandbox.Scratch["delivery-base"] = upstream
	return nil
}

func stageWaveCandidate(sandbox *Sandbox) error {
	const content = "package candidate\n\nfunc value() int { return 1 }\n"
	if err := b5WriteRepoFile(sandbox, "candidate.go", content); err != nil {
		return err
	}
	if err := sandbox.git(sandbox.Repo, "add", "candidate.go"); err != nil {
		return err
	}
	paths, err := gitOut(sandbox, sandbox.Repo, "diff", "--cached", "--name-only")
	if err != nil {
		return err
	}
	staged, err := gitOut(sandbox, sandbox.Repo, "show", ":candidate.go")
	if err != nil {
		return err
	}
	if paths != "candidate.go" || staged+"\n" != content {
		return fmt.Errorf("fixture did not stage only the exact candidate: paths %q, content %q", paths, staged)
	}
	return nil
}

func stageFullScopeCandidate(sandbox *Sandbox) error {
	if err := stageWaveCandidate(sandbox); err != nil {
		return err
	}
	if err := b5WriteRepoFile(sandbox, "companion.txt", "reviewed companion\n"); err != nil {
		return err
	}
	if err := sandbox.git(sandbox.Repo, "add", "companion.txt"); err != nil {
		return err
	}
	paths, err := gitOut(sandbox, sandbox.Repo, "diff", "--cached", "--name-only")
	if err != nil || paths != "candidate.go\ncompanion.txt" {
		return fmt.Errorf("full-scope fixture paths = %q, %v", paths, err)
	}
	return nil
}

func commitStagedRecoveryCandidate(sandbox *Sandbox) error {
	base, err := gitOut(sandbox, sandbox.Repo, "rev-parse", "HEAD")
	if err != nil {
		return err
	}
	sandbox.Scratch["staged-recovery-base"] = base
	if err := b5WriteRepoFile(sandbox, "candidate.go", "package candidate\n\nfunc value() int {\n\treturn 1\n}\n"); err != nil {
		return err
	}
	if err := sandbox.git(sandbox.Repo, "add", "candidate.go"); err != nil {
		return err
	}
	return sandbox.git(sandbox.Repo, "commit", "-qm", "feat: add reviewed candidate")
}

func stageExpandedCorrection(sandbox *Sandbox) error {
	if err := b5WriteRepoFile(sandbox, "candidate.go", "package candidate\n\nfunc value() int {\n\treturn 2\n}\n"); err != nil {
		return err
	}
	if err := b5WriteRepoFile(sandbox, "migration.sql", "CREATE TABLE recovered (id INTEGER);\n"); err != nil {
		return err
	}
	if err := sandbox.git(sandbox.Repo, "add", "candidate.go", "migration.sql"); err != nil {
		return err
	}
	// Noise outside the index: one unstaged edit and one untracked file.
	if err := b5WriteRepoFile(sandbox, "README.md", "# unstaged noise\n"); err != nil {
		return err
	}
	if err := b5WriteRepoFile(sandbox, "scratch.txt", "untracked noise\n"); err != nil {
		return err
	}
	tree, err := gitOut(sandbox, sandbox.Repo, "write-tree")
	sandbox.Scratch["staged-recovery-tree"] = tree
	return err
}

func commitRecoveredStagedOverlay(sandbox *Sandbox) error {
	if err := sandbox.git(sandbox.Repo, "commit", "-qm", "fix: deliver staged recovery"); err != nil {
		return err
	}
	if err := sandbox.git(sandbox.Repo, "restore", "README.md"); err != nil {
		return err
	}
	return os.Remove(filepath.Join(sandbox.Repo, "scratch.txt"))
}

func writeCorrectedCandidate(sandbox *Sandbox) error {
	if err := b5WriteRepoFile(sandbox, "candidate.go", "package candidate\n\nfunc value() int { return 2 }\n"); err != nil {
		return err
	}
	changed, err := gitOut(sandbox, sandbox.Repo, "diff", "--name-only")
	if err != nil {
		return err
	}
	if changed != "candidate.go" {
		return fmt.Errorf("correction fixture changed %q, want candidate.go", changed)
	}
	return nil
}

func commitSelectorlessCorrectionCandidate(sandbox *Sandbox) error {
	base, err := gitOut(sandbox, sandbox.Repo, "rev-parse", "HEAD")
	if err != nil {
		return err
	}
	sandbox.Scratch["staged-recovery-base"] = base
	if err := b5WriteRepoFile(sandbox, "candidate.go", "package candidate\nfunc value() int {\n\treturn 1\n}\n"); err != nil {
		return err
	}
	if err := sandbox.git(sandbox.Repo, "add", "candidate.go"); err != nil {
		return err
	}
	return sandbox.git(sandbox.Repo, "commit", "-qm", "feat: add selectorless candidate")
}

func commitSelectorlessCorrectedCandidate(sandbox *Sandbox) error {
	if err := b5WriteRepoFile(sandbox, "candidate.go", "package candidate\nfunc value() int {\n\treturn 2\n}\n"); err != nil {
		return err
	}
	if err := sandbox.git(sandbox.Repo, "add", "candidate.go"); err != nil {
		return err
	}
	return sandbox.git(sandbox.Repo, "commit", "-qm", "fix: correct selectorless candidate")
}

func stageCorrectedTree(sandbox *Sandbox) error {
	if err := sandbox.git(sandbox.Repo, "add", "candidate.go"); err != nil {
		return err
	}
	tree, err := gitOut(sandbox, sandbox.Repo, "write-tree")
	if err != nil {
		return err
	}
	if want := sandbox.Scratch["corrected-tree"]; tree != want {
		return fmt.Errorf("staged corrected tree %s does not match receipt tree %s", tree, want)
	}
	return nil
}

func stageFullCorrectedTree(sandbox *Sandbox) error {
	if err := sandbox.git(sandbox.Repo, "add", "candidate.go"); err != nil {
		return err
	}
	tree, err := gitOut(sandbox, sandbox.Repo, "write-tree")
	if err != nil {
		return err
	}
	sandbox.Scratch["full-scope-tree"] = tree
	return nil
}

func driftFullScopeCandidate(sandbox *Sandbox) error {
	if err := b5WriteRepoFile(sandbox, "companion.txt", "reviewed companion after recovery\n"); err != nil {
		return err
	}
	if err := sandbox.git(sandbox.Repo, "add", "companion.txt"); err != nil {
		return err
	}
	tree, err := gitOut(sandbox, sandbox.Repo, "write-tree")
	if err != nil {
		return err
	}
	sandbox.Scratch["recovered-tree"] = tree
	return nil
}

func addFullScopePathDrift(sandbox *Sandbox) error {
	if err := b5WriteRepoFile(sandbox, "outside.txt", "outside reviewed scope\n"); err != nil {
		return err
	}
	return sandbox.git(sandbox.Repo, "add", "outside.txt")
}

func commitExactCorrectedDelivery(sandbox *Sandbox) error {
	if err := sandbox.git(sandbox.Repo, "commit", "-qm", "fix: correct candidate"); err != nil {
		return err
	}
	read := func(args ...string) (string, error) { return gitOut(sandbox, sandbox.Repo, args...) }
	upstream, err := read("rev-parse", "@{upstream}")
	if err != nil {
		return err
	}
	parent, err := read("rev-parse", "HEAD^")
	if err != nil {
		return err
	}
	tree, err := read("rev-parse", "HEAD^{tree}")
	if err != nil {
		return err
	}
	commits, err := read("rev-list", "--count", upstream+"..HEAD")
	if err != nil {
		return err
	}
	status, err := read("status", "--porcelain")
	if err != nil {
		return err
	}
	proven := upstream == sandbox.Scratch["delivery-base"] && parent == upstream &&
		tree == sandbox.Scratch["corrected-tree"] && commits == "1" && status == ""
	if !proven {
		return fmt.Errorf("delivery proof failed: upstream=%s parent=%s tree=%s commits=%s status=%q", upstream, parent, tree, commits, status)
	}
	return nil
}

func prepareDeclinedCandidate(sandbox *Sandbox) error {
	if err := b5WriteRepoFile(sandbox, declineCandidatePath, declineCandidateContents); err != nil {
		return err
	}
	if err := sandbox.git(sandbox.Repo, "add", declineCandidatePath); err != nil {
		return err
	}
	paths, err := gitOut(sandbox, sandbox.Repo, "diff", "--cached", "--name-only")
	if err != nil || paths != declineCandidatePath {
		return fmt.Errorf("decline fixture declared paths = %q, %v", paths, err)
	}
	return nil
}

func proveDeclinedCandidateStaged(sandbox *Sandbox) error {
	tree, err := gitOut(sandbox, sandbox.Repo, "write-tree")
	if want := sandbox.Scratch["decline-tree"]; err != nil || tree != want {
		return fmt.Errorf("staged decline tree = %q, want %q: %v", tree, want, err)
	}
	return nil
}

// ---------------------------------------------------------------------------
// Selectors
// ---------------------------------------------------------------------------

func stagedPredecessorSelectors(sandbox *Sandbox) []string {
	return []string{"--lineage", stagedRecoveryLineage, "--base-ref", sandbox.Scratch["staged-recovery-base"]}
}

func stagedRecoverySelectors(sandbox *Sandbox) []string {
	return []string{"--lineage", stagedSuccessorLineage, "--base-ref", sandbox.Scratch["staged-recovery-base"],
		"--projection", "staged", "--workspace-overlay"}
}

// ---------------------------------------------------------------------------
// After checks
// ---------------------------------------------------------------------------

func requireCandidateDeclineGateDeniesGenerically(_ *Sandbox, observation Observation) error {
	var gate waveGateResult
	if err := json.Unmarshal([]byte(strings.TrimSpace(observation.Stdout)), &gate); err != nil {
		return fmt.Errorf("parse candidate-declined gate denial: %w (stderr: %s)", err, firstLine(observation.Stderr))
	}
	if observation.ExitCode == 0 || gate.Allowed || gate.Result != "invalidated" || gate.Delivery != "" {
		return fmt.Errorf("candidate-declined gate = exit=%d gate=%+v, want a plain (non-unmanaged) denial", observation.ExitCode, gate)
	}
	denial := gate.Context.Denial
	if denial == nil || denial.Stage != "receipt-discovery" || denial.Code != "receipt_missing" {
		return fmt.Errorf("candidate-declined gate denial = %+v, want the generic receipt-discovery/receipt_missing denial any never-reviewed candidate reaches", denial)
	}
	return nil
}

func requireDisabledUnmanagedGate(_ *Sandbox, observation Observation) error {
	var gate waveGateResult
	if err := decodeWaveObservation(observation, &gate, "disabled-unmanaged gate"); err != nil {
		return err
	}
	if gate.Allowed || gate.Result == "allow" || gate.Delivery != "disabled/unmanaged" {
		return fmt.Errorf("disabled-unmanaged gate = %+v, want Delivery disabled/unmanaged, never an allow", gate)
	}
	return nil
}

func requireGateForLineage(observation Observation, lineage string, baseRelationship bool) error {
	var gate waveGateResult
	if err := decodeWaveObservation(observation, &gate, "review gate"); err != nil {
		return err
	}
	bound := !baseRelationship || gate.Context.BaseRelationshipValid
	if !gate.Allowed || gate.Result != "allow" || gate.Context.LineageID != lineage || !bound {
		return fmt.Errorf("gate did not allow lineage %q with the required binding: %+v", lineage, gate)
	}
	return nil
}

func requireStagedSuccessorGate(_ *Sandbox, observation Observation) error {
	return requireGateForLineage(observation, stagedSuccessorLineage, false)
}

func requireFullScopeDrift(_ *Sandbox, observation Observation) error {
	var gate waveGateResult
	if err := json.Unmarshal([]byte(strings.TrimSpace(observation.Stdout)), &gate); err != nil {
		return fmt.Errorf("parse full-scope path drift: %w", err)
	}
	denial := gate.Context.Denial
	closed := !gate.Allowed && gate.Result == "scope-changed" && denial != nil &&
		denial.Stage == "receipt-binding" && denial.Code == "candidate-or-paths-mismatch"
	if !closed {
		return fmt.Errorf("path drift did not fail closed: %+v", gate)
	}
	return nil
}

func requireReviewState(state, lineage string) func(*Sandbox, Observation) error {
	return func(_ *Sandbox, observation Observation) error {
		result, err := decodeWaveOperation(observation, "review operation")
		if err != nil {
			return err
		}
		if result.State != state || result.LineageID != lineage {
			return fmt.Errorf("review operation = %+v, want lineage %q state %q", result, lineage, state)
		}
		return nil
	}
}

func proveCompletedRetryInventory(_ *Sandbox, observation Observation) error {
	var inventory waveInventory
	if err := decodeWaveObservation(observation, &inventory, "completed retry inventory"); err != nil {
		return err
	}
	if !inventory.Complete || !inventory.Authoritative || len(inventory.Entries) != 2 {
		return fmt.Errorf("completed retry inventory is not authoritative: %+v", inventory)
	}
	statuses := map[string]string{}
	states := map[string]string{}
	for _, entry := range inventory.Entries {
		statuses[entry.LineageID] = entry.Status
		states[entry.LineageID] = entry.State
	}
	if statuses[retrySourceLineage] != "superseded" || states[retrySourceLineage] != "escalated" ||
		statuses[retrySuccessorLineage] != "recovered" || states[retrySuccessorLineage] != "approved" {
		return fmt.Errorf("completed retry inventory statuses = %+v, states = %+v", statuses, states)
	}
	return nil
}

func proveCorrectedReceipt(sandbox *Sandbox, observation Observation) error {
	var status waveCorrectionStatus
	if err := decodeWaveObservation(observation, &status, "corrected receipt status"); err != nil {
		return err
	}
	authority := status.Authority
	projection := status.Projection
	proven := authority != nil && authority.LineageID == correctedDeliveryLineage && authority.State == "approved" &&
		status.Receipt.Status == "present" && status.Receipt.Identity != "" &&
		projection.Kind == "current-changes" &&
		projection.InitialSnapshotIdentity != projection.CurrentSnapshotIdentity &&
		projection.CurrentCandidateTree != ""
	if !proven {
		return fmt.Errorf("corrected receipt was not proven: %+v", status)
	}
	sandbox.Scratch["corrected-tree"] = projection.CurrentCandidateTree
	return nil
}

func proveFullScopeStatus(lineage, treeKey string) func(*Sandbox, Observation) error {
	return func(sandbox *Sandbox, observation Observation) error {
		var status waveCorrectionStatus
		if err := decodeWaveObservation(observation, &status, "full-scope status"); err != nil {
			return err
		}
		authority := status.Authority
		projection := status.Projection
		paths := projection.Paths
		preserved := authority != nil && authority.LineageID == lineage && authority.State == "approved" &&
			status.Receipt.Status == "present" &&
			projection.CurrentCandidateTree == sandbox.Scratch[treeKey] &&
			len(paths) == 2 && paths[0] == "candidate.go" && paths[1] == "companion.txt" &&
			projection.PathsDigest != "" && projection.PathsDigest != sandbox.Scratch["correction-paths"]
		if !preserved {
			return fmt.Errorf("full-scope authority was narrowed: %+v", status)
		}
		return nil
	}
}

func proveCorrectedPrePush(sandbox *Sandbox, observation Observation) error {
	if err := requireGateForLineage(observation, correctedDeliveryLineage, true); err != nil {
		return err
	}
	readBack := sandbox.readBack("review", "status", "--cwd", sandbox.Repo)
	var inventory waveInventory
	if err := decodeWaveObservation(readBack, &inventory, "post-delivery inventory"); err != nil {
		return err
	}
	ok := inventory.Complete && inventory.Authoritative && len(inventory.Entries) == 1
	if ok {
		entry := inventory.Entries[0]
		ok = entry.LineageID == correctedDeliveryLineage && entry.Status == "approved" && entry.State == "approved"
	}
	if !ok {
		return fmt.Errorf("pre-push required another review or recovery: %+v", inventory)
	}
	return nil
}

// ---------------------------------------------------------------------------
// Correction descriptors
// ---------------------------------------------------------------------------

// b5BlockingReviewerPayload is the single CRITICAL finding the correction
// journeys feed to a reviewer slot.
func b5BlockingReviewerPayload(subjectHash string, paths []string) ([]byte, error) {
	finding := map[string]any{
		"causal_disposition": "introduced",
		"claim":              "candidate returns the wrong value",
		"evidence_class":     "deterministic",
		"location":           "candidate.go:3",
		"proof_refs":         []string{"candidate.go:3 changed hunk fails the focused check"},
		"severity":           "CRITICAL",
	}
	return json.Marshal(map[string]any{
		"evidence":     []string{"focused differential check failed on the frozen candidate"},
		"findings":     []any{finding},
		"inspection":   map[string]any{"paths": paths, "status": "completed"},
		"subject_hash": subjectHash,
	})
}

// b5CaptureResultArgs is the capture-result argv for one reviewer binding.
func b5CaptureResultArgs(r *journeyRun, lineage, target, revision, lens, order, input string) []string {
	return []string{"review", "capture-result", "--cwd", r.sandbox.Repo, "--lineage", lineage, "--target", target,
		"--expected-revision", revision, "--lens", lens, "--order", order, "--input", input}
}

func captureCorrectableFinding(r *journeyRun) error {
	return captureCorrectableFindingFor(r)
}

func captureCorrectableFindingFor(r *journeyRun, selectors ...string) error {
	status, err := readStatusFor(r, selectors...)
	if err != nil {
		return err
	}
	transition := status.NextTransition
	inputs := transition.Collect.Inputs
	if transition.Kind != "collect" || len(inputs) != 1 || inputs[0].Name != "reviewer_result" {
		return fmt.Errorf("expected one reviewer-result transition, got %+v", transition)
	}
	payload, err := b5BlockingReviewerPayload(inputs[0].ArtifactSubject.SubjectHash, status.paths())
	if err != nil {
		return err
	}
	path, err := writeScratch(r.sandbox, "blocking-reviewer.json", payload)
	if err != nil {
		return err
	}
	capture := r.run(b5CaptureResultArgs(r, status.argument("lineage"), status.argument("target"),
		status.argument("expected-revision"), status.argument("lens"), status.argument("order"), path), true)
	continued, ok, err := correctionStatusFromLastEventCapture(r, capture)
	if err != nil {
		return err
	}
	if ok {
		return rememberCorrectionStatusContinuation(r, continued.Authority.LineageID, continued)
	}
	last, err := captureAllLensesWithLastCaptureFor(r, selectors...)
	if err != nil {
		return err
	}
	continued, ok, err = correctionStatusFromLastEventCapture(r, last)
	if err != nil {
		return err
	}
	if !ok {
		return errors.New("last reviewer capture did not open correction-required status continuation")
	}
	return rememberCorrectionStatusContinuation(r, continued.Authority.LineageID, continued)
}

// readCorrectionStatusForContract prefers the STATUS a correction capture
// carried for the lineage (left in place) over a fresh product read.
func readCorrectionStatusForContract(r *journeyRun, lineage, contract string) (waveCorrectionStatus, error) {
	var status waveCorrectionStatus
	if lineage != "" {
		raw, carried, err := readCorrectionPlanStatusContinuation(r, lineage)
		if err != nil {
			return status, err
		}
		if carried {
			if err := json.Unmarshal([]byte(raw), &status); err != nil {
				return status, fmt.Errorf("decode carried correction-plan STATUS: %w", err)
			}
			return status, nil
		}
	}
	parts := []string{"review", "status", "--contract", contract, "--next-transition"}
	if lineage != "" {
		parts = append(parts, "--lineage", lineage)
	}
	observation := r.run(productArgsFor(r, parts...), false)
	err := decodeWaveObservation(observation, &status, "corrected review status")
	return status, err
}

const b5ValuePlaceholder = "{{value}}"

// correctionSubmissionArguments validates the submission descriptor a
// correction STATUS publishes and fills its single value slot.
func correctionSubmissionArguments(r *journeyRun, status waveCorrectionStatus, reason, slot, value string) ([]string, error) {
	transition := status.NextTransition
	if status.Authority == nil || transition == nil || transition.Kind != "collect" || transition.ReasonCode != reason ||
		transition.Collect == nil || len(transition.Collect.Inputs) != 1 {
		return nil, fmt.Errorf("submission descriptor transition = %+v", transition)
	}
	descriptor := transition.Collect.Inputs[0].Submission
	if descriptor == nil || descriptor.OperationToken != "finalize" || descriptor.Value == nil || descriptor.Value.Slot != slot ||
		descriptor.Value.SubstitutionLocation < 0 || descriptor.Value.SubstitutionLocation >= len(descriptor.ArgumentTokens) {
		return nil, fmt.Errorf("submission descriptor = %+v", descriptor)
	}
	tokens := descriptor.ArgumentTokens
	location := descriptor.Value.SubstitutionLocation
	placeholders := 0
	for index, token := range tokens {
		if !strings.HasPrefix(token, "--") || strings.ContainsAny(token, " \t\r\n") ||
			strings.HasPrefix(token, "--cwd=") || strings.Contains(token, r.sandbox.Root) {
			return nil, fmt.Errorf("submission descriptor leaked a path or shell token: %q", token)
		}
		if count := strings.Count(token, b5ValuePlaceholder); count > 0 {
			if index != location || count > 1 {
				return nil, fmt.Errorf("submission descriptor slot = %q at %d", token, index)
			}
			placeholders++
		}
	}
	if len(tokens) < 5 {
		return nil, fmt.Errorf("submission descriptor argv has %d tokens, need at least 5: %v", len(tokens), tokens)
	}
	if placeholders != 1 || !strings.HasPrefix(tokens[4], "--request-hash=") {
		return nil, fmt.Errorf("submission descriptor argv = %v", tokens)
	}
	args := make([]string, 0, len(tokens)+2)
	args = append(args, "review", descriptor.OperationToken)
	args = append(args, tokens...)
	filled := strings.Replace(tokens[location], b5ValuePlaceholder, value, 1)
	if strings.Contains(filled, b5ValuePlaceholder) {
		return nil, errors.New("submission descriptor did not replace its only value slot")
	}
	args[2+location] = filled
	return args, nil
}

// ---------------------------------------------------------------------------
// Wave-one composites
// ---------------------------------------------------------------------------

func submitCorrectionPlan(r *journeyRun) error {
	status, err := readCorrectionStatusForContract(r, correctedDeliveryLineage, reviewContractV2)
	if err != nil {
		return err
	}
	args, err := correctionSubmissionArguments(r, status, "correction_plan_required", "correction_lines", "2")
	if err != nil {
		return err
	}
	result, err := decodeWaveOperation(r.runAt(r.sandbox.Root, args, false), "correction submission descriptor")
	if err != nil || result.State != "correction_required" || result.LineageID != correctedDeliveryLineage {
		return fmt.Errorf("correction submission descriptor result = %+v, %v", result, err)
	}
	return nil
}

func capturePassedCorrectionEvidence(r *journeyRun) error {
	return capturePassedCorrectionEvidenceForContract(r, correctedDeliveryLineage, reviewContractV2)
}

func capturePassedCorrectionEvidenceFor(r *journeyRun, lineage string) error {
	return capturePassedCorrectionEvidenceForContract(r, lineage, reviewContractV2)
}

func capturePassedCorrectionEvidenceForContract(r *journeyRun, lineage, contract string) error {
	status, err := readCorrectionStatusForContract(r, lineage, contract)
	if err != nil {
		return err
	}
	transition := status.NextTransition
	waiting := status.Authority != nil && status.Authority.State == "correction_required" &&
		status.ValidationRequest != nil && transition != nil && transition.Kind == "collect" &&
		transition.ReasonCode == "correction_repository_verification_required"
	if !waiting {
		return fmt.Errorf("correction is not waiting on repository verification: %+v", status)
	}
	path, err := writeScratch(r.sandbox, "correction-evidence.txt", []byte("focused and full repository verification passed\n"))
	if err != nil {
		return err
	}
	request := status.ValidationRequest
	capture := r.run(productArgsFor(r, "review", "capture-evidence",
		"--lineage", status.Authority.LineageID,
		"--target", request.CorrectionTargetIdentity,
		"--expected-revision", status.Authority.Revision,
		"--outcome", "passed",
		"--input", path), false)
	if capture.ExitCode != 0 {
		return fmt.Errorf("capture correction evidence: %s", firstLine(capture.Stderr))
	}
	r.sandbox.Scratch["validation-request"] = request.RequestHash
	r.sandbox.Scratch["correction-target"] = request.CorrectionTargetIdentity
	r.sandbox.Scratch["correction-paths"] = request.CorrectionPathsDigest
	return nil
}

func completeCorrectedReview(r *journeyRun) error {
	return completeCorrectedReviewForContract(r, correctedDeliveryLineage, reviewContractV2)
}

func completeCorrectedReviewFor(r *journeyRun, lineage string) error {
	return completeCorrectedReviewForContract(r, lineage, reviewContractV2)
}

// b5TargetedValidation is the passing targeted-validation document bound to a
// correction validation request.
func b5TargetedValidation(requestHash, correctionTarget string) ([]byte, error) {
	passed := func(evidence string) map[string]any {
		return map[string]any{"evidence": []string{evidence}, "passed": true}
	}
	body, err := json.MarshalIndent(map[string]any{
		"correction_regression":            passed("targeted regression check passed"),
		"correction_target_identity":       correctionTarget,
		"follow_ups":                       []any{},
		"original_criteria":                passed("original acceptance check passed"),
		"targeted_validation_request_hash": requestHash,
	}, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(body, '\n'), nil
}

func completeCorrectedReviewForContract(r *journeyRun, lineage, contract string) error {
	status, err := readCorrectionStatusForContract(r, lineage, contract)
	if err != nil {
		return err
	}
	request := status.ValidationRequest
	unchanged := request != nil && status.NextTransition != nil &&
		status.NextTransition.ReasonCode == "targeted_validation_required" &&
		request.RequestHash == r.sandbox.Scratch["validation-request"] &&
		request.CorrectionTargetIdentity == r.sandbox.Scratch["correction-target"]
	if !unchanged {
		return fmt.Errorf("provider validation request changed after evidence capture: %+v", status)
	}
	document, err := b5TargetedValidation(request.RequestHash, request.CorrectionTargetIdentity)
	if err != nil {
		return err
	}
	path, err := writeScratch(r.sandbox, "targeted-validation.json", document)
	if err != nil {
		return err
	}
	if contract == reviewContractV2 {
		args, err := correctionSubmissionArguments(r, status, "targeted_validation_required", "validation", path)
		if err != nil {
			return err
		}
		result, err := decodeWaveOperation(r.runAt(r.sandbox.Root, args, false), "corrected review finalize")
		if err != nil {
			return err
		}
		if result.State != "approved" || result.LineageID != lineage {
			return fmt.Errorf("corrected review finalized as %+v", result)
		}
		return nil
	}
	parts := []string{"review", "finalize"}
	if lineage != "" {
		parts = append(parts, "--lineage", lineage)
	}
	parts = append(parts, "--validation", path, "--captured-evidence=true")
	result, err := decodeWaveOperation(r.run(productArgsFor(r, parts...), false), "corrected review finalize")
	if err != nil {
		return err
	}
	if result.State != "approved" || (lineage != "" && result.LineageID != lineage) {
		return fmt.Errorf("corrected review finalized as %+v", result)
	}
	return nil
}

func recoverStagedCorrection(r *journeyRun) error {
	selectors := stagedRecoverySelectors(r.sandbox)
	selectors[1] = stagedRecoveryLineage
	probeArgs := append([]string{"review", "status", "--contract", reviewContractV2, "--next-transition", "--action-eligibility"}, selectors...)
	var probe waveCorrectionStatus
	if err := decodeWaveObservation(r.run(productArgsFor(r, probeArgs...), false), &probe, "staged recovery probe"); err != nil {
		return err
	}
	negotiated := probe.Authority != nil && probe.Action == "recover" && probe.ActionDisposition == "scope_changed" &&
		probe.NextTransition != nil && probe.NextTransition.Kind == "collect"
	if !negotiated {
		return fmt.Errorf("staged recovery was not negotiated: %+v", probe)
	}
	const reason = "authorize staged correction scope expansion"
	authorization := strings.Join([]string{
		"lsh.review-recovery-authorization/v1",
		"predecessor_lineage=" + stagedRecoveryLineage,
		"predecessor_revision=" + probe.Authority.Revision,
		"target_identity=" + probe.TargetIdentity,
		"successor_lineage=" + stagedSuccessorLineage,
		"actor=bench-maintainer",
		"reason=" + reason,
	}, "\n")
	authorized := append(append([]string{}, selectors...),
		"--recovery-successor-lineage", stagedSuccessorLineage,
		"--recovery-reason", reason,
		"--recovery-actor", "bench-maintainer",
		"--recovery-authorization", authorization)
	envelope, err := readStatusFor(r, authorized...)
	if err != nil || envelope.NextTransition.Kind != "execute" || envelope.NextTransition.Execute.Operation != "review.recover" {
		return fmt.Errorf("authorized staged recovery is not executable: %+v, %v", envelope.NextTransition, err)
	}
	recovered, err := runPrintedTransition(r, envelope)
	if err != nil {
		return err
	}
	result, err := decodeWaveOperation(recovered, "staged correction recovery")
	if err != nil || result.LineageID != stagedSuccessorLineage || result.State != "reviewing" {
		return fmt.Errorf("staged correction successor = %+v, %v", result, err)
	}
	fresh, err := readStatusFor(r, stagedRecoverySelectors(r.sandbox)...)
	paths := fresh.paths()
	ok := err == nil && fresh.Authority.LineageID == stagedSuccessorLineage && fresh.Authority.State == "reviewing" &&
		fresh.NextTransition.Kind == "collect" &&
		len(paths) == 2 && paths[0] == "candidate.go" && paths[1] == "migration.sql"
	if !ok {
		return fmt.Errorf("successor did not start a fresh exact-overlay review: %+v, %v", fresh, err)
	}
	return nil
}

func startCommittedCorrection(r *journeyRun) error {
	status, err := readStatusFor(r, "--lineage", committedCorrectionLineage, "--base-ref", r.sandbox.Scratch["staged-recovery-base"])
	if err != nil || status.NextTransition.Kind != "execute" {
		return fmt.Errorf("committed correction start = %+v, %v", status.NextTransition, err)
	}
	started, err := runPrintedTransition(r, status)
	if err != nil {
		return err
	}
	result, err := decodeWaveOperation(started, "committed correction start")
	if err != nil || result.LineageID != committedCorrectionLineage || result.State != "reviewing" {
		return fmt.Errorf("committed correction start result = %+v, %v", result, err)
	}
	return nil
}

func recoverFullScopeCandidate(r *journeyRun) error {
	validation := r.run(productArgsFor(r, "review", "validate", "--lineage", fullScopeLineage, "--gate", "pre-commit"), false)
	var denial gateDenial
	if err := json.Unmarshal([]byte(strings.TrimSpace(validation.Stdout)), &denial); err != nil {
		return fmt.Errorf("parse full-scope denial: %w", err)
	}
	change := denial.Context.ScopeChange
	if denial.Result != "scope-changed" || change.PredecessorLineageID != fullScopeLineage || change.PredecessorRevision == "" {
		return fmt.Errorf("full-scope drift did not negotiate recovery: %+v", denial)
	}
	recovery := r.run(productArgsFor(r, "review", "recover",
		"--predecessor-lineage", change.PredecessorLineageID,
		"--expected-predecessor-revision", change.PredecessorRevision,
		"--successor-lineage", fullScopeSuccessor,
		"--disposition", "scope_changed"), false)
	result, err := decodeWaveOperation(recovery, "full-scope recovery")
	if err != nil || result.LineageID != fullScopeSuccessor || result.State != "reviewing" {
		return fmt.Errorf("full-scope successor = %+v, %v", result, err)
	}
	return nil
}

func captureProceduralFinalVerification(r *journeyRun) error {
	status, err := readStatus(r)
	if err != nil {
		return err
	}
	inputs := status.NextTransition.Collect.Inputs
	waiting := status.Authority.LineageID == retrySourceLineage && status.Authority.State == "validating" &&
		len(inputs) == 1 && inputs[0].CaptureOperation == "review.capture-evidence"
	if !waiting {
		return fmt.Errorf("source is not waiting on final verification evidence: %+v", status)
	}
	path, err := writeScratch(r.sandbox, "procedural-failure.txt", []byte("provider verification runner failed before it could execute tests\n"))
	if err != nil {
		return err
	}
	capture := r.run(productArgsFor(r, "review", "capture-evidence",
		"--lineage", status.Authority.LineageID,
		"--target", status.argument("target"),
		"--expected-revision", status.argument("expected-revision"),
		"--outcome", "procedural_tooling_failed",
		"--input", path), false)
	if capture.ExitCode != 0 {
		return fmt.Errorf("capture procedural evidence: %s", firstLine(capture.Stderr))
	}
	return nil
}

func retryFinalVerification(r *journeyRun) error {
	var status waveRetryStatus
	statusArgs := productArgsFor(r, "review", "status", "--contract", reviewContractV2, "--action-eligibility",
		"--next-transition", "--lineage", retrySourceLineage)
	if err := decodeWaveObservation(r.run(statusArgs, false), &status, "failed final-verification status"); err != nil {
		return err
	}
	transition := status.NextTransition
	published := status.Authority != nil && status.Authority.State == "escalated" &&
		status.Action == "retry_final_verification" && status.ActionDisposition == "final_verification_retry" &&
		status.FinalVerificationRetry != nil && transition != nil && transition.Kind == "collect" &&
		transition.ReasonCode == "final_verification_retry_authorization_required" &&
		transition.Collect != nil && len(transition.Collect.Inputs) == 1 &&
		transition.Collect.Inputs[0].CaptureOperation == "external.authorize_final_verification_retry"
	if !published {
		return fmt.Errorf("status did not publish the provider retry boundary: %+v", status)
	}
	retry := status.FinalVerificationRetry
	authority := status.Authority
	incident := waveFinalVerificationIncident{
		Schema:                retry.IncidentSchema,
		Class:                 retry.IncidentClass,
		LineageID:             authority.LineageID,
		TerminalRevision:      authority.Revision,
		ValidatingRevision:    retry.ValidatingRevision,
		TargetIdentity:        retry.TargetIdentity,
		FailedEvidenceHash:    retry.FailedEvidenceHash,
		FinalizeRequestDigest: retry.FinalizeRequestDigest,
	}
	encoded, err := json.Marshal(incident)
	if err != nil {
		return err
	}
	encoded = append(encoded, '\n')
	path, err := writeScratch(r.sandbox, "final-verification-incident.json", encoded)
	if err != nil {
		return err
	}
	digest := sha256.Sum256(encoded)
	const reason = "retry after provider tooling failure"
	authorization := strings.Join([]string{
		"lsh.review-final-verification-retry-authorization/v1",
		"predecessor_lineage=" + authority.LineageID,
		"predecessor_revision=" + authority.Revision,
		"successor_lineage=" + retrySuccessorLineage,
		"validating_revision=" + retry.ValidatingRevision,
		"target_identity=" + retry.TargetIdentity,
		"failed_evidence_hash=" + retry.FailedEvidenceHash,
		"finalize_request_digest=" + retry.FinalizeRequestDigest,
		"incident_class=" + retry.IncidentClass,
		"incident_digest=sha256:" + hex.EncodeToString(digest[:]),
		"actor=bench-maintainer",
		"reason=" + reason,
	}, "\n")
	retried := r.run(productArgsFor(r, "review", "retry-final-verification",
		"--contract", reviewContractV2,
		"--predecessor-lineage", authority.LineageID,
		"--expected-predecessor-revision", authority.Revision,
		"--successor-lineage", retrySuccessorLineage,
		"--incident", path,
		"--actor", "bench-maintainer",
		"--reason", reason,
		"--maintainer-authorization", authorization), false)
	result, err := decodeWaveOperation(retried, "retry final verification")
	if err != nil {
		return err
	}
	derived := result.Operation == "review.retry_final_verification" && result.LineageID == retrySuccessorLineage &&
		result.PredecessorLineageID == retrySourceLineage && result.State == "validating" &&
		result.TargetIdentity == retry.TargetIdentity
	if !derived {
		return fmt.Errorf("provider-derived retry result = %+v", result)
	}
	r.sandbox.Scratch["retry-target"] = retry.TargetIdentity
	return nil
}

func captureSuccessfulRetryEvidence(r *journeyRun) error {
	var status statusEnvelope
	statusArgs := productArgsFor(r, "review", "status", "--contract", reviewContractV2, "--next-transition", "--lineage", retrySuccessorLineage)
	if err := decodeWaveObservation(r.run(statusArgs, false), &status, "retry successor status"); err != nil {
		return err
	}
	if status.Authority.LineageID != retrySuccessorLineage || status.Authority.State != "validating" ||
		status.argument("target") != r.sandbox.Scratch["retry-target"] {
		return fmt.Errorf("retry successor changed the provider target: %+v", status)
	}
	path, err := writeScratch(r.sandbox, "retry-passed.txt", []byte("retry verification completed successfully\n"))
	if err != nil {
		return err
	}
	capture := r.run(productArgsFor(r, "review", "capture-evidence",
		"--lineage", retrySuccessorLineage,
		"--target", status.argument("target"),
		"--expected-revision", status.argument("expected-revision"),
		"--outcome", "passed",
		"--input", path), false)
	if capture.ExitCode != 0 {
		return fmt.Errorf("capture retry evidence: %s", firstLine(capture.Stderr))
	}
	return nil
}

func declineCandidateFromStatus(r *journeyRun) error {
	var status statusEnvelope
	statusArgs := productArgsFor(r, "review", "status", "--contract", reviewContractV2, "--next-transition", "--lineage", declineCandidateLineage)
	if err := decodeWaveObservation(r.run(statusArgs, false), &status, "candidate decline status"); err != nil {
		return err
	}
	projection := status.Projection
	paths := status.paths()
	execute := status.NextTransition.Execute
	derived := status.TargetIdentity != "" && projection.BaseTree != "" && projection.CurrentCandidateTree != "" &&
		projection.PathsDigest != "" && len(paths) == 1 && paths[0] == declineCandidatePath &&
		status.NextTransition.Kind == "execute" && execute.Operation == "review.start" && execute.Command != ""
	if !derived {
		return fmt.Errorf("status did not derive an exact v2 START: %+v", status)
	}
	r.sandbox.Scratch["decline-target"] = status.TargetIdentity
	r.sandbox.Scratch["decline-base"] = projection.BaseTree
	r.sandbox.Scratch["decline-tree"] = projection.CurrentCandidateTree
	r.sandbox.Scratch["decline-paths"] = projection.PathsDigest

	startArgs, err := waveReviewInvocationArgs(execute.Command)
	if err != nil {
		return err
	}
	var relay waveConsentResult
	if err := decodeWaveObservation(r.run(startArgs, false), &relay, "candidate consent relay"); err != nil {
		return err
	}
	decline := ""
	for _, choice := range relay.Choices {
		if choice.Answer == "declined" {
			decline = choice.Invocation
		}
	}
	if relay.Action != "consent_required" || relay.TargetIdentity != status.TargetIdentity || decline == "" {
		return fmt.Errorf("consent relay did not preserve the status target: %+v", relay)
	}
	declineArgs, err := waveReviewInvocationArgs(decline)
	if err != nil {
		return err
	}
	var declined waveDeclinedStart
	if err := decodeWaveObservation(r.run(declineArgs, false), &declined, "candidate decline"); err != nil {
		return err
	}
	if declined.Action != "declined" || declined.Consent != "declined_this_candidate" || declined.LineageID != "" ||
		declined.TargetIdentity != status.TargetIdentity {
		return fmt.Errorf("decline result created or changed authority: %+v", declined)
	}
	var inventory waveInventory
	if err := decodeWaveObservation(r.run(productArgsFor(r, "review", "status"), false), &inventory, "post-decline authority inventory"); err != nil {
		return err
	}
	if !inventory.Complete || !inventory.Authoritative || len(inventory.Entries) != 0 {
		return fmt.Errorf("decline created review authority: %+v", inventory)
	}
	return nil
}

// ---------------------------------------------------------------------------
// Journeys
// ---------------------------------------------------------------------------

func b5Fixture(name string, fixture func(*Sandbox) error) Step {
	return Step{Name: name, Fixture: fixture}
}

func b5Composite(name string, requires *Capability, composite func(*journeyRun) error) Step {
	return Step{Name: name, Requires: requires, Composite: composite}
}

func b5Invoke(name string, requires *Capability, after func(*Sandbox, Observation) error, parts ...string) Step {
	return Step{Name: name, Requires: requires, Args: productArgs(parts...), After: after}
}

func b5GateFor(lineage string) func(*Sandbox, Observation) error {
	return func(_ *Sandbox, observation Observation) error {
		return requireGateForLineage(observation, lineage, false)
	}
}

func waveOneJourneys() []Journey {
	return []Journey{
		b5CorrectedDeliveryJourney(),
		b5FinalVerificationRetryJourney(),
		b5StagedRecoveryJourney(),
		b5FullScopeJourney(),
		b5CandidateDeclineJourney(),
		b5SelectorlessCorrectionJourney(),
	}
}

func b5CorrectedDeliveryJourney() Journey {
	const lineage = correctedDeliveryLineage
	return Journey{
		ID:     "j44-corrected-current-changes-delivery",
		Title:  "Corrected current-changes receipt: one exact linked-worktree delivery is discovered selector-free",
		Source: "issue #1819 + shape 3 (the squashed-delivery proof was hidden behind the wrong binding condition)",
		Review: reviewOptedIn,
		Steps: []Step{
			b5Fixture("fixture: linked worktree and local remote topology proven", linkedWorktreeWithRemote),
			b5Fixture("fixture: one exact code candidate proven staged", stageWaveCandidate),
			b5Invoke("review start in the linked worktree", startNamedCapability, rememberLineage,
				"review", "start", "--lineage", lineage),
			b5Composite("capture one blocking finding and finish the lens set", captureResultCapability, captureCorrectableFinding),
			b5Invoke("finalize reviewer results into correction-required", finalizeResultsCapability,
				requireReviewState("correction_required", lineage),
				"review", "finalize", "--lineage", lineage, "--captured-results=true"),
			b5Composite("derive and execute the correction submission descriptor", finalizeCorrectionCapability, submitCorrectionPlan),
			b5Fixture("fixture: corrected candidate proven to change only the reviewed path", writeCorrectedCandidate),
			b5Composite("capture passed repository evidence for the provider correction target", captureOutcomeEvidenceCapability,
				capturePassedCorrectionEvidence),
			b5Composite("execute the targeted validation submission descriptor and approve the corrected receipt",
				finalizeValidationCapability, completeCorrectedReview),
			b5Invoke("corrected receipt and advanced current snapshot are proven", statusCapability, proveCorrectedReceipt,
				"review", "status", "--contract", reviewContractV2, "--lineage", lineage),
			b5Fixture("fixture: corrected candidate staged tree matches the receipt", stageCorrectedTree),
			b5Invoke("gate pre-commit on the corrected receipt", validateCapability, b5GateFor(lineage),
				"review", "validate", "--gate", "pre-commit"),
			b5Fixture("fixture: exactly one clean delivery commit proven against upstream", commitExactCorrectedDelivery),
			b5Invoke("selector-free pre-push discovers the corrected receipt without recovery or another review",
				validateCapability, proveCorrectedPrePush, "review", "validate", "--gate", "pre-push"),
		},
	}
}

func b5FinalVerificationRetryJourney() Journey {
	const source, successor = retrySourceLineage, retrySuccessorLineage
	return Journey{
		ID:     "j45-completed-final-verification-retry",
		Title:  "Completed final-verification retry: provider successor remains authoritative in inventory and post-apply",
		Source: "issue #1915 + shape 3 (retry edge validation was gated on a validating-only successor)",
		Review: reviewOptedIn,
		Steps: []Step{
			b5Fixture("fixture: repo", baseRepo),
			b5Fixture("fixture: one exact code candidate proven staged", stageWaveCandidate),
			b5Invoke("review start", startNamedCapability, rememberLineage, "review", "start", "--lineage", source),
			b5Composite("capture every lens", captureResultCapability, captureAllLenses),
			b5Invoke("finalize reviewer results into final verification", finalizeResultsCapability,
				requireReviewState("validating", source),
				"review", "finalize", "--lineage", source, "--captured-results=true"),
			b5Composite("capture procedural final-verification failure", captureOutcomeEvidenceCapability,
				captureProceduralFinalVerification),
			b5Invoke("complete failed final verification", finalizeProceduralFailureCapability,
				requireReviewState("escalated", source),
				"review", "finalize", "--lineage", source, "--captured-evidence=true", "--failed=true"),
			b5Composite("derive provider retry binding and create its validating successor", retryFinalVerificationCapability,
				retryFinalVerification),
			b5Composite("capture successful evidence against the frozen retry target", captureOutcomeEvidenceCapability,
				captureSuccessfulRetryEvidence),
			b5Invoke("complete the retry successor", finalizeValidationCapability,
				requireReviewState("approved", successor),
				"review", "finalize", "--lineage", successor, "--captured-evidence=true"),
			b5Invoke("whole inventory remains complete and authoritative", statusOnlyCapability, proveCompletedRetryInventory,
				"review", "status"),
			b5Invoke("selector-free post-apply remains owned by the completed retry successor", validateCapability,
				b5GateFor(successor), "review", "validate", "--gate", "post-apply"),
		},
	}
}

func b5StagedRecoveryJourney() Journey {
	const source, successor = stagedRecoveryLineage, stagedSuccessorLineage
	startBaseDiff := func(r *journeyRun) error {
		status, err := readStatusFor(r, "--lineage", source, "--base-ref", r.sandbox.Scratch["staged-recovery-base"])
		if err != nil {
			return err
		}
		if status.NextTransition.Kind != "execute" {
			return fmt.Errorf("expected an execute review.start transition for the staged recovery base-diff candidate, got %q", status.NextTransition.Kind)
		}
		started, err := runPrintedTransition(r, status)
		if err != nil {
			return err
		}
		if started.ExitCode != 0 {
			return fmt.Errorf("negotiated staged base-diff start failed: exit=%d stderr=%s", started.ExitCode, started.Stderr)
		}
		return nil
	}
	return Journey{
		ID:     "j46-correction-required-staged-recovery",
		Title:  "Correction-required base diff: negotiated staged recovery receives a fresh review and delivers",
		Source: "issue #1921",
		Review: reviewOptedIn,
		Steps: []Step{
			b5Fixture("fixture: linked worktree and remote", linkedWorktreeWithRemote),
			b5Fixture("fixture: commit base-diff candidate", commitStagedRecoveryCandidate),
			b5Composite("start workspace-projected base-diff review", statusCapability, startBaseDiff),
			b5Composite("capture blocker on predecessor", captureResultCapability, func(r *journeyRun) error {
				return captureCorrectableFindingFor(r, stagedPredecessorSelectors(r.sandbox)...)
			}),
			b5Invoke("enter correction-required", finalizeResultsCapability, nil,
				"review", "finalize", "--lineage", source, "--captured-results=true"),
			b5Invoke("forecast correction", finalizeCorrectionCapability, nil,
				"review", "finalize", "--lineage", source, "--correction-lines", "3"),
			b5Fixture("fixture: exact correction and migration staged with noise outside index", stageExpandedCorrection),
			b5Composite("negotiate and execute staged recovery", recoverCapability, recoverStagedCorrection),
			b5Composite("fresh successor reviewer pass", captureResultCapability, func(r *journeyRun) error {
				return captureAllLensesFor(r, stagedRecoverySelectors(r.sandbox)...)
			}),
			b5Invoke("finish successor review", finalizeResultsCapability, nil,
				"review", "finalize", "--lineage", successor, "--captured-results=true"),
			b5Composite("capture successor verification", captureOutcomeEvidenceCapability, func(r *journeyRun) error {
				return captureFinalEvidenceFor(r, stagedRecoverySelectors(r.sandbox)...)
			}),
			b5Invoke("approve fresh successor", finalizeEvidenceCapability, nil,
				"review", "finalize", "--lineage", successor, "--captured-evidence=true"),
			b5Invoke("gate exact staged candidate at pre-commit", validateCapability, requireStagedSuccessorGate,
				"review", "validate", "--lineage", successor, "--gate", "pre-commit"),
			b5Fixture("fixture: commit reviewed overlay and remove unstaged noise", commitRecoveredStagedOverlay),
			b5Invoke("gate recovered delivery at pre-push", validateCapability, requireStagedSuccessorGate,
				"review", "validate", "--lineage", successor, "--gate", "pre-push"),
			b5Invoke("gate recovered delivery at pre-pr", validateCapability, requireStagedSuccessorGate,
				"review", "validate", "--lineage", successor, "--gate", "pre-pr", "--base-ref", "origin/feature"),
		},
	}
}

func b5FullScopeJourney() Journey {
	const source, successor = fullScopeLineage, fullScopeSuccessor
	return Journey{
		ID:     "j48-recovered-workspace-preserves-full-candidate-scope",
		Title:  "Recovered workspace correction: terminal authorities preserve the complete candidate scope",
		Source: "issue #2090",
		Review: reviewOptedIn,
		Steps: []Step{
			b5Fixture("fixture: repository", baseRepo),
			b5Fixture("fixture: two-path candidate staged", stageFullScopeCandidate),
			b5Invoke("start two-path review", startNamedCapability, nil, "review", "start", "--lineage", source),
			b5Composite("capture blocker and complete lenses", captureResultCapability, captureCorrectableFinding),
			b5Invoke("enter correction-required", finalizeResultsCapability, nil,
				"review", "finalize", "--lineage", source, "--captured-results=true"),
			b5Invoke("forecast strict-subset correction", finalizeCorrectionCapability, nil,
				"review", "finalize", "--lineage", source, "--correction-lines", "2"),
			b5Fixture("fixture: correction touches only candidate.go", writeCorrectedCandidate),
			b5Composite("capture correction-local repository evidence", captureOutcomeEvidenceCapability, func(r *journeyRun) error {
				return capturePassedCorrectionEvidenceFor(r, source)
			}),
			b5Composite("approve corrected full candidate", finalizeValidationCapability, func(r *journeyRun) error {
				return completeCorrectedReviewFor(r, source)
			}),
			b5Fixture("fixture: stage exact corrected candidate", stageFullCorrectedTree),
			b5Invoke("corrected authority preserves full tree and paths", statusCapability,
				proveFullScopeStatus(source, "full-scope-tree"),
				"review", "status", "--contract", reviewContractV2, "--lineage", source),
			b5Invoke("immediate corrected pre-commit allows", validateCapability, b5GateFor(source),
				"review", "validate", "--lineage", source, "--gate", "pre-commit"),
			b5Fixture("fixture: reviewed companion bytes drift", driftFullScopeCandidate),
			b5Composite("follow scope denial into recovered successor", recoverCapability, recoverFullScopeCandidate),
			b5Composite("complete successor lenses", captureResultCapability, func(r *journeyRun) error {
				return captureAllLensesFor(r, "--lineage", successor)
			}),
			b5Invoke("finish successor review", finalizeResultsCapability, nil,
				"review", "finalize", "--lineage", successor, "--captured-results=true"),
			b5Composite("capture successor verification", captureOutcomeEvidenceCapability, func(r *journeyRun) error {
				return captureFinalEvidenceFor(r, "--lineage", successor)
			}),
			b5Invoke("approve recovered successor", finalizeEvidenceCapability, nil,
				"review", "finalize", "--lineage", successor, "--captured-evidence=true"),
			b5Invoke("successor preserves full tree and paths", statusCapability,
				proveFullScopeStatus(successor, "recovered-tree"),
				"review", "status", "--contract", reviewContractV2, "--lineage", successor),
			b5Invoke("immediate successor pre-commit allows", validateCapability, b5GateFor(successor),
				"review", "validate", "--lineage", successor, "--gate", "pre-commit"),
			b5Fixture("fixture: add path outside recovered scope", addFullScopePathDrift),
			b5Invoke("path drift still fails closed", validateCapability, requireFullScopeDrift,
				"review", "validate", "--lineage", successor, "--gate", "pre-commit"),
		},
	}
}

func b5CandidateDeclineJourney() Journey {
	return Journey{
		ID:     "j50-candidate-decline-denies-generically-then-disabled",
		Title:  "Candidate decline creates no review authority; a later gate denies generically, or reaches ordinary unmanaged delivery once reviews are disabled",
		Source: "issue #2045 (Wave 5 Slice 6 downgrade)",
		Review: reviewOptedIn,
		Steps: []Step{
			b5Fixture("fixture: repository", baseRepo),
			b5Fixture("fixture: high-risk candidate declared in the index", prepareDeclinedCandidate),
			b5Composite("derive v2 START and execute emitted relay and decline", statusCapability, declineCandidateFromStatus),
			b5Fixture("fixture: exact declared candidate remains unchanged", proveDeclinedCandidateStaged),
			b5Invoke("reviews still on: the declined candidate denies exactly like any never-reviewed candidate", validateCapability,
				requireCandidateDeclineGateDeniesGenerically, "review", "validate", "--gate", "pre-commit"),
			b5Invoke("disable reviews for the clone", modeCapability, nil,
				"review", "mode", "disable", "--scope", "clone", "--json"),
			b5Invoke("reviews off: the identical declined candidate reaches ordinary unmanaged delivery", validateCapability,
				requireDisabledUnmanagedGate, "review", "validate", "--gate", "pre-commit"),
		},
	}
}

func b5SelectorlessCorrectionJourney() Journey {
	const lineage = committedCorrectionLineage
	return Journey{
		ID:     "j65-selectorless-committed-correction-continuation",
		Title:  "Committed-only correction: selector-less status and finalize rebuild the frozen base boundary",
		Source: "issue #1925",
		Review: reviewOptedIn,
		Steps: []Step{
			b5Fixture("fixture: repository", baseRepo),
			b5Fixture("fixture: committed four-line base-diff candidate", commitSelectorlessCorrectionCandidate),
			b5Composite("start committed-only review", statusCapability, startCommittedCorrection),
			b5Composite("capture one blocking finding and finish the lens set", captureResultCapability, func(r *journeyRun) error {
				return captureCorrectableFindingFor(r, "--lineage", lineage, "--base-ref", r.sandbox.Scratch["staged-recovery-base"])
			}),
			b5Invoke("enter correction-required", finalizeResultsCapability, nil,
				"review", "finalize", "--lineage", lineage, "--captured-results=true"),
			b5Invoke("forecast the bounded correction", finalizeCorrectionCapability, nil,
				"review", "finalize", "--lineage", lineage, "--correction-lines", "2"),
			b5Fixture("fixture: commit the two-line in-budget correction", commitSelectorlessCorrectedCandidate),
			b5Composite("selector-less status requests and captures repository evidence", captureOutcomeEvidenceCapability,
				func(r *journeyRun) error { return capturePassedCorrectionEvidenceFor(r, "") }),
			b5Composite("selector-less status submits targeted validation and mints receipt", finalizeValidationCapability,
				func(r *journeyRun) error { return completeCorrectedReviewFor(r, "") }),
		},
	}
}
