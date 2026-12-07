package cli

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"

	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

const (
	reviewResultArtifactSchema     = "lsh.review-result-artifact/v2"
	reviewResultArtifactCapability = "review.native_result_artifact"
	reviewResultDryRunSchema       = "lsh.review-capture-result-dry-run/v1"
	reviewAdmittedResultSchema     = reviewtransaction.AdmittedReviewerResultSchema
	reviewResultReferencePrefix    = "rart1_"
	reviewResultArtifactLimit      = 4 << 20
	reviewerResultSlotOccupiedCode = "reviewer_result_slot_occupied"
)

// reviewArtifactAfterLstat and syncReviewerArtifactDirectory are unused test
// seams kept as-is.
var (
	reviewArtifactAfterLstat      func(string, os.FileInfo)
	syncReviewerArtifactDirectory func(string) error
)

// reviewResultArtifact is the bound manifest of one captured lens result.
type reviewResultArtifact struct {
	Schema                   string                                               `json:"schema"`
	Capability               string                                               `json:"capability"`
	Path                     string                                               `json:"path,omitempty"`
	Reference                string                                               `json:"reference,omitempty"`
	SHA256                   string                                               `json:"sha256"`
	LineageID                string                                               `json:"lineage_id"`
	TargetIdentity           string                                               `json:"target_identity"`
	Lens                     string                                               `json:"lens"`
	SelectedOrder            int                                                  `json:"selected_order"`
	SubjectHash              string                                               `json:"subject_hash"`
	AdmissionDecision        reviewtransaction.ArtifactAdmissionDecision          `json:"admission_decision"`
	DowngradedCausalFindings []reviewtransaction.ArtifactAdmissionCausalDowngrade `json:"downgraded_causal_findings,omitempty"`
	Note                     string                                               `json:"note,omitempty"`
}

// reviewResultDryRun previews one lens result admission without persisting.
type reviewResultDryRun struct {
	Schema                   string                                               `json:"schema"`
	Operation                string                                               `json:"operation"`
	Validation               string                                               `json:"validation"`
	LineageID                string                                               `json:"lineage_id"`
	Lens                     string                                               `json:"lens"`
	SelectedOrder            int                                                  `json:"selected_order"`
	SubjectHash              string                                               `json:"subject_hash"`
	AdmissionDecision        reviewtransaction.ArtifactAdmissionDecision          `json:"admission_decision,omitempty"`
	DowngradedCausalFindings []reviewtransaction.ArtifactAdmissionCausalDowngrade `json:"downgraded_causal_findings,omitempty"`
	Note                     string                                               `json:"note,omitempty"`
}

// admittedReviewerResult is the stored admitted lens result.
type admittedReviewerResult struct {
	Schema    string                              `json:"schema"`
	Subject   reviewtransaction.ArtifactSubject   `json:"subject"`
	Admission reviewtransaction.ArtifactAdmission `json:"admission"`
	Result    reviewtransaction.ReviewerResult    `json:"result"`
}

// ReviewerResultPayloadError is a payload pre-check refusal.
type ReviewerResultPayloadError struct {
	Code    string
	Message string
}

func (err *ReviewerResultPayloadError) Error() string { return err.Message }

// r6LensAdmission is one admitted lens output before capture.
type r6LensAdmission struct {
	result     reviewtransaction.LensResult
	inspection reviewtransaction.ArtifactInspection
	admission  reviewtransaction.ArtifactAdmission
	verified   []string
}

// r6CaptureResultArgs are the parsed capture-result flags.
type r6CaptureResultArgs struct {
	flags                                                           *flag.FlagSet
	agent, cwd, revision, input, lens, lineage, handle, subjectHash string
	target                                                          string
	order                                                           int
	preflight                                                       bool
}

// r6CaptureSlot is the resolved authority slot of one capture-result call.
type r6CaptureSlot struct {
	root    string
	store   reviewtransaction.CompactStore
	record  reviewtransaction.CompactRecord
	frozen  reviewtransaction.FrozenCandidateContext
	subject reviewtransaction.ArtifactSubject
	runtime model.AgentID
}

// RunReviewCaptureResult admits one strict lens reviewer result into its
// immutable slot, or previews the admission.
func RunReviewCaptureResult(args []string, stdout io.Writer) error {
	parsed, err := r6ParseCaptureResult(args, stdout)
	if err != nil || parsed.flags == nil {
		return err
	}
	runtime, err := r6CheckCaptureResultArguments(parsed)
	if err != nil {
		return err
	}
	ctx := reviewtransaction.WithGitIdentityMemo(context.Background())
	slot, err := r6ResolveCaptureSlot(ctx, parsed)
	if err != nil {
		return err
	}
	slot.runtime = runtime
	if parsed.preflight && parsed.input == "" {
		return encodeReviewJSON(stdout, r6CapturePreflight(parsed, slot))
	}
	admitted, raw, err := r6AdmitCaptureResult(ctx, parsed, slot)
	if err != nil {
		return err
	}
	if parsed.preflight {
		return encodeReviewJSON(stdout, reviewResultDryRun{
			Schema: reviewResultDryRunSchema, Operation: "review/capture-result", Validation: "accepted",
			LineageID: parsed.lineage, Lens: parsed.lens, SelectedOrder: parsed.order, SubjectHash: slot.subject.SubjectHash,
			AdmissionDecision: admitted.admission.Decision, DowngradedCausalFindings: admitted.admission.DowngradedCausalFindings,
			Note: reviewFullyDegradedCausalAdmissionNote(admitted.admission),
		})
	}
	return r6CaptureAdmitted(ctx, parsed, slot, admitted, raw, stdout)
}

func r6ParseCaptureResult(args []string, stdout io.Writer) (r6CaptureResultArgs, error) {
	flags := newReviewFlagSet("review capture-result", stdout, "Capture one strict reviewer result in native authority and emit its bound manifest.")
	var parsed r6CaptureResultArgs
	flags.StringVar(&parsed.agent, "agent", "", "compiled reviewer runtime that invokes the provider-owned request; is mutually exclusive with --input and --preflight")
	flags.StringVar(&parsed.cwd, "cwd", ".", "repository path")
	flags.StringVar(&parsed.revision, "expected-revision", "", "exact reviewing authority revision")
	flags.StringVar(&parsed.input, "input", "", "raw reviewer result JSON file or - for stdin; `lsh review schema reviewer` emits the schema and a working example")
	flags.StringVar(&parsed.lens, "lens", "", "exact selected lens")
	flags.StringVar(&parsed.lineage, "lineage", "", "exact review lineage identifier")
	flags.IntVar(&parsed.order, "order", -1, "zero-based selected lens order")
	flags.BoolVar(&parsed.preflight, "preflight", false, "validate the capture binding and, when --input is supplied, the result admission without persisting anything")
	flags.StringVar(&parsed.handle, "repository-context", "", "opaque provider-issued repository context; supplied by the collect transition and verified against --cwd")
	flags.StringVar(&parsed.subjectHash, "subject-hash", "", "exact provider-issued artifact subject hash from the collect binding (optional for in-process capture or manual input; do not copy it into reviewer output)")
	flags.StringVar(&parsed.target, "target", "", "exact frozen target identity")
	if err := parseReviewFlags(flags, args); err != nil {
		return r6CaptureResultArgs{}, err
	}
	if reviewHelpRequested(args) {
		return r6CaptureResultArgs{}, nil
	}
	parsed.flags = flags
	return parsed, nil
}

// r6CheckCaptureResultArguments applies the argument rules in their
// documented order and returns the in-process runtime, if any.
func r6CheckCaptureResultArguments(parsed r6CaptureResultArgs) (model.AgentID, error) {
	if strings.TrimSpace(parsed.lineage) == "" || strings.TrimSpace(parsed.target) == "" || strings.TrimSpace(parsed.lens) == "" ||
		parsed.order < 0 || parsed.flags.NArg() > 0 || parsed.input == "" && parsed.agent == "" && !parsed.preflight {
		return "", reviewPreflightError(errors.New("review capture-result requires an exact repository context, --lineage, --target, --lens, --order, and either --input or --agent (or --preflight); `lsh review status --contract lsh.review-integration/v2 --next-transition` prints the exact bindings and `lsh review schema reviewer` emits the result schema with a working example"))
	}
	if parsed.agent != "" && parsed.preflight {
		// refusal:by-design operator-knowledge: an in-process provider capture always persists; validate a manual result with --input instead
		return "", reviewPreflightError(errors.New("review capture-result --agent cannot be combined with --preflight"))
	}
	if parsed.handle != "" && parsed.revision == "" {
		return "", reviewPreflightError(errors.New("review capture-result with --repository-context requires --expected-revision"))
	}
	if parsed.agent == "" {
		return "", nil
	}
	if parsed.handle == "" {
		// refusal:by-design operator-knowledge: pass the repository context the collect transition issued
		return "", reviewPreflightError(errors.New("review capture-result --agent requires the provider-issued --repository-context"))
	}
	runtime, err := reviewRuntimeWithImmutableTransport(strings.TrimSpace(parsed.agent))
	if err != nil {
		return "", reviewPreflightError(err)
	}
	if parsed.input != "" {
		// refusal:by-design world-action: caller bytes can never stand in for the compiled in-process runtime transport
		return "", reviewPreflightError(fmt.Errorf("review capture-result --agent %q with --input is unavailable: caller input cannot impersonate an in-process provider runtime; this runtime's compiled transport is %q", runtime, reviewImmutableRuntimeCapability(runtime).Transport))
	}
	return runtime, nil
}

// r6ResolveCaptureSlot resolves the root and the reviewing authority and
// checks that the requested slot belongs to it.
func r6ResolveCaptureSlot(ctx context.Context, parsed r6CaptureResultArgs) (r6CaptureSlot, error) {
	var slot r6CaptureSlot
	var err error
	if parsed.handle != "" {
		slot.root, err = resolveOpaqueReviewRepositoryRoot(ctx, parsed.cwd, parsed.handle, reviewtransaction.ReviewRepositoryContextBinding{
			LineageID: parsed.lineage, TargetIdentity: parsed.target, Revision: parsed.revision,
		})
	} else if slot.root, err = (reviewtransaction.SnapshotBuilder{Repo: parsed.cwd}).ResolveRepositoryRoot(ctx); err != nil {
		err = reviewPreflightError(fmt.Errorf("resolve review repository root: %w", err))
	}
	if err != nil {
		return r6CaptureSlot{}, err
	}
	if !parsed.preflight {
		if err := authorizeReviewAuthorityMutation(ctx, slot.root); err != nil {
			return r6CaptureSlot{}, err
		}
	}
	slot.store, slot.record, err = discoverCompactFacadeReview(ctx, slot.root, parsed.lineage, false)
	if err != nil {
		if parsed.handle != "" {
			return r6CaptureSlot{}, reviewOpaqueContextCause("repository_context_authority_unavailable", "refresh the exact native next_transition before retrying", err)
		}
		return r6CaptureSlot{}, reviewPreflightError(fmt.Errorf("resolve reviewing authority for lineage %q under repository %q: %w; if the review was started in a different repository (for example a nested one), re-run with --cwd set to that repository", parsed.lineage, slot.root, err))
	}
	state := slot.record.State
	if state.State != reviewtransaction.StateReviewing || state.LineageID != parsed.lineage || state.InitialSnapshot.Identity != parsed.target ||
		parsed.revision != "" && state.CapturePhaseRevision != parsed.revision ||
		parsed.order >= len(state.SelectedLenses) || state.SelectedLenses[parsed.order] != parsed.lens {
		return r6CaptureSlot{}, r6CaptureBindingMismatch(slot.root, parsed.handle != "")
	}
	if slot.frozen, err = (reviewtransaction.SnapshotBuilder{Repo: slot.root}).FrozenCandidateContext(ctx, state.InitialSnapshot); err != nil {
		return r6CaptureSlot{}, err
	}
	if slot.subject, err = reviewtransaction.NewArtifactSubject(state, state.CapturePhaseRevision, slot.frozen, parsed.lens, parsed.order, ""); err != nil {
		return r6CaptureSlot{}, err
	}
	if reviewFlagWasProvided(parsed.flags, "subject-hash") && parsed.subjectHash != slot.subject.SubjectHash {
		return r6CaptureSlot{}, reviewPreflightRefusal(reviewPreflightCaptureBindingMismatchReason, errors.New("review capture subject hash does not match the provider-owned authority; refresh the binding with lsh review status --cwd <repo> --contract <same-contract> --next-transition"))
	}
	return slot, nil
}

// r6CaptureBindingMismatch is the refusal of a capture whose binding no
// longer matches the reviewing authority under root.
// Under an opaque repository context the refusal names no path and points at
// the STATUS refresh instead.
func r6CaptureBindingMismatch(root string, opaque bool) error {
	if opaque {
		return reviewPreflightRefusal(reviewPreflightCaptureBindingMismatchReason, &reviewOpaqueContextOperationError{
			Code: "capture_binding_mismatch", Action: reviewLensContextRefreshAction,
		})
	}
	return reviewPreflightRefusal(reviewPreflightCaptureBindingMismatchReason, fmt.Errorf("capture binding does not match the current reviewing authority under repository %q; verify the frozen lineage, target, lens, and order for that repository, or re-run with --cwd set to the repository where the review was started", root))
}

func r6CapturePreflight(parsed r6CaptureResultArgs, slot r6CaptureSlot) reviewCapturePreflightResult {
	result := reviewCapturePreflightResult{
		Schema: reviewCapturePreflightSchema, Capability: reviewCapturePreflightCapability,
		LineageID: parsed.lineage, TargetIdentity: parsed.target, Lens: parsed.lens, SelectedOrder: parsed.order,
		ArtifactSubject: slot.subject, BaseTree: slot.frozen.BaseTree, CandidateTree: slot.frozen.CandidateTree,
		ChangedPathManifest: append([]reviewtransaction.ChangedPathManifestEntry{}, slot.frozen.ChangedPathManifest...),
	}
	if parsed.handle == "" {
		result.RepositoryRoot = slot.root
	}
	return result
}

// r6AdmitCaptureResult admits the reviewer output of the in-process runtime
// or of --input.
func r6AdmitCaptureResult(ctx context.Context, parsed r6CaptureResultArgs, slot r6CaptureSlot) (r6LensAdmission, []byte, error) {
	if slot.runtime != "" {
		return r6AdmitProviderLens(ctx, parsed, slot)
	}
	payload, err := readFacadeBytes(parsed.input)
	if err != nil {
		return r6LensAdmission{}, nil, reviewPreflightError(fmt.Errorf("read reviewer result: %w", err))
	}
	echoRequired := !reviewFlagWasProvided(parsed.flags, "subject-hash")
	admitted, err := reviewProviderAdmitRaw(ctx, slot.root, slot.record.State, slot.frozen, slot.subject, payload, echoRequired)
	if err != nil {
		if !parsed.preflight {
			preserve := r6RejectedResultPreserver(slot.root, parsed.lineage, parsed.lens)
			err = fmt.Errorf("%w%s", err, preserve(ctx, 1, err, payload))
		}
		return r6LensAdmission{}, nil, reviewPreflightError(err)
	}
	return admitted, payload, nil
}

func r6AdmitProviderLens(ctx context.Context, parsed r6CaptureResultArgs, slot r6CaptureSlot) (r6LensAdmission, []byte, error) {
	request, err := reviewProviderMaterialize(ctx, reviewLensContextDependencies(), parsed.cwd, parsed.handle, parsed.lens,
		reviewtransaction.ReviewRepositoryContextBinding{LineageID: parsed.lineage, TargetIdentity: parsed.target, Revision: parsed.revision})
	if err != nil {
		return r6LensAdmission{}, nil, err
	}
	binding := request.Binding
	if binding.Lineage != parsed.lineage || binding.Target != parsed.target || binding.Lens != parsed.lens ||
		binding.Order != parsed.order || request.Subject != slot.subject {
		return r6LensAdmission{}, nil, r6CaptureBindingMismatch(slot.root, true)
	}
	adapter, err := reviewProviderAdapter(reviewProviderRoleLens, slot.runtime, parsed.lens)
	if err != nil {
		return r6LensAdmission{}, nil, err
	}
	admitted, raw, err := reviewProviderCaptureRetry(ctx, adapter, request.Invocation, string(slot.runtime),
		func(ctx context.Context, raw []byte) (r6LensAdmission, error) {
			return reviewProviderAdmitRaw(ctx, slot.root, slot.record.State, slot.frozen, slot.subject, raw, false)
		},
		r6RejectedResultPreserver(slot.root, parsed.lineage, parsed.lens),
		func() string { return reviewProviderCaptureContinuation(string(slot.runtime), parsed.lineage) }, nil)
	var refused *reviewProviderCaptureRefusedError
	if errors.As(err, &refused) {
		return r6LensAdmission{}, nil, reviewPreflightError(err)
	}
	return admitted, raw, err
}

// r6CaptureAdmitted captures the admitted result and prints the closure when
// it filled the last slot, or the result artifact otherwise.
func r6CaptureAdmitted(ctx context.Context, parsed r6CaptureResultArgs, slot r6CaptureSlot, admitted r6LensAdmission, raw []byte, stdout io.Writer) error {
	state := slot.record.State
	capture, err := slot.store.CaptureAdmittedReviewerResult(ctx, reviewtransaction.CompactAdmittedReviewerResultRequest{
		ExpectedRevision: state.CapturePhaseRevision, TargetIdentity: parsed.target, FrozenContext: slot.frozen,
		ArtifactSubject: slot.subject, Inspection: admitted.inspection, Result: admitted.result,
		CandidateCausalFindingIDs: admitted.verified, RawPayload: raw,
	})
	if errors.Is(err, reviewtransaction.ErrCapturedReviewerResultSlotConflict) {
		return reviewPreflightRefusal(reviewPreflightSlotOccupiedReason, reviewReviewerResultSlotOccupiedFailure())
	}
	if err != nil && parsed.handle != "" {
		return reviewOpaqueContextCause("repository_context_capture_failed", "retry capture-result with the same exact binding or refresh status", err)
	}
	if err != nil {
		return err
	}
	artifact := reviewResultArtifact{
		Schema: reviewResultArtifactSchema, Capability: reviewResultArtifactCapability, SHA256: capture.Slot.Digest,
		LineageID: parsed.lineage, TargetIdentity: parsed.target, Lens: parsed.lens, SelectedOrder: parsed.order,
		SubjectHash: capture.Subject.SubjectHash, AdmissionDecision: capture.Admission.Decision,
		DowngradedCausalFindings: capture.Admission.DowngradedCausalFindings, Note: reviewFullyDegradedCausalAdmissionNote(capture.Admission),
	}
	artifact.Reference = reviewResultReference(artifact)
	current, err := slot.store.LoadContext(ctx)
	if err != nil {
		if reviewLastCapturedLensClosureSuperseded(slot.store, slot.record) {
			return encodeReviewJSON(stdout, artifact)
		}
		return err
	}
	closure, err := closeReviewOnLastCapturedLens(ctx, slot.root, slot.store, current, slot.runtime)
	if err != nil {
		if reviewLastCapturedLensClosureSuperseded(slot.store, current) {
			return encodeReviewJSON(stdout, artifact)
		}
		return err
	}
	if closure != nil {
		return encodeReviewJSON(stdout, closure)
	}
	return encodeReviewJSON(stdout, artifact)
}

// reviewProviderAdmitRaw admits one raw lens reviewer output for subject
// without persisting it. It returns the canonical result before causal
// downgrades, the inspection, the dry-run admission and the verified
// candidate-causal finding ids.
func reviewProviderAdmitRaw(
	ctx context.Context, repo string, state reviewtransaction.CompactState, frozen reviewtransaction.FrozenCandidateContext,
	subject reviewtransaction.ArtifactSubject, raw []byte, echoRequired bool,
) (r6LensAdmission, error) {
	object, err := r6ExtractRoleObject(reviewProviderRoleLens, raw)
	if err != nil {
		return r6LensAdmission{}, err
	}
	var decoded facadeReviewerResult
	if err := decodeFacadeJSONBytes(object, &decoded); err != nil {
		return r6LensAdmission{}, fmt.Errorf("decode reviewer result: %w", err)
	}
	if decoded.Findings == nil || decoded.Evidence == nil {
		// refusal:by-design world-action: the reviewer must resubmit explicit findings and evidence arrays
		return r6LensAdmission{}, errors.New("reviewer result requires explicit findings and evidence arrays")
	}
	if echoRequired {
		if err := r6CheckSubjectEcho(object, subject); err != nil {
			return r6LensAdmission{}, err
		}
	}
	if _, err := reviewtransaction.CanonicalizeReviewerResult(object, subject.Lens); err != nil {
		return r6LensAdmission{}, err
	}
	single := state
	single.SelectedLenses = []string{subject.Lens}
	prepared, err := prepareCompactReviewerResults(single, []facadeReviewerResult{decoded}, facadeRefuterResult{})
	if err != nil {
		return r6LensAdmission{}, err
	}
	result := prepared.LensResults[0]
	verified, degraded, err := r6VerifiedCausalFindings(ctx, repo, state.InitialSnapshot, result)
	if err != nil {
		return r6LensAdmission{}, err
	}
	inspection, canonical, err := r6CanonicalLensPayload(subject, decoded.Inspection, result)
	if err != nil {
		return r6LensAdmission{}, err
	}
	request := reviewtransaction.ArtifactAdmissionRequest{
		ExpectedSubject: subject, FrozenContext: frozen, CanonicalSubjectHash: subject.SubjectHash, Inspection: inspection,
		Result: result, CandidateCausalFindingIDs: verified, RawPayload: raw, CanonicalPayload: canonical,
	}
	if degraded {
		request.EvidenceDerivation = reviewtransaction.EvidenceDerivationDegraded
		request.EvidenceDerivationReason = "the changed-line derivation degraded for at least one self-claimed candidate-causal finding"
	}
	_, admission, err := reviewtransaction.AdmitArtifact(ctx, request)
	if err != nil {
		return r6LensAdmission{}, err
	}
	return r6LensAdmission{result: result, inspection: inspection, admission: admission, verified: verified}, nil
}

// r6CheckSubjectEcho refuses a manual result whose top-level subject_hash is
// present but empty, null, or foreign. An omitted echo is accepted.
func r6CheckSubjectEcho(object []byte, subject reviewtransaction.ArtifactSubject) error {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(object, &fields); err != nil {
		return fmt.Errorf("decode reviewer result: %w", err)
	}
	echo, present := fields["subject_hash"]
	if !present {
		return nil
	}
	var value string
	_ = json.Unmarshal(echo, &value)
	recapture := ": the rejected admission did not consume the lens slot, so re-run the lens and invoke lsh review capture-result again " +
		"on the same lineage with a result that echoes the binding's top-level subject_hash, which is " + subject.SubjectHash
	admission := reviewtransaction.ArtifactAdmission{Schema: reviewtransaction.ArtifactAdmissionSchema, SubjectHash: subject.SubjectHash}
	switch value {
	case "":
		admission.Decision = reviewtransaction.ArtifactAdmissionIncomplete
		admission.Diagnostic = "reviewer result omitted the provider-owned artifact subject" + recapture
	case subject.SubjectHash:
		return nil
	default:
		admission.Decision = reviewtransaction.ArtifactAdmissionBindingMismatch
		admission.Diagnostic = "reviewer result echoed a different artifact subject" + recapture
	}
	return &reviewtransaction.ArtifactAdmissionError{Admission: admission}
}

// r6VerifiedCausalFindings returns the sorted ids of severe self-claimed
// candidate-causal findings whose location the candidate supports, and
// whether the derivation degraded for any of them.
func r6VerifiedCausalFindings(ctx context.Context, repo string, snapshot reviewtransaction.Snapshot, result reviewtransaction.LensResult) ([]string, bool, error) {
	builder := reviewtransaction.SnapshotBuilder{Repo: repo}
	verified := []string{}
	degradedAny := false
	for _, finding := range result.Findings {
		if !facadeSevere(finding.Severity) || !r6CandidateCaused(finding.CausalDisposition) {
			continue
		}
		supported, degraded, err := builder.CandidateLocationSupportsCausality(ctx, snapshot, finding.Location, finding.CausalDisposition)
		var locationErr *reviewtransaction.FindingLocationError
		if errors.As(err, &locationErr) {
			return nil, false, reviewtransaction.NewArtifactLocationAdmissionError(finding.ID, finding.Location, err)
		}
		if err != nil {
			return nil, false, err
		}
		degradedAny = degradedAny || degraded
		if supported {
			verified = append(verified, finding.ID)
		}
	}
	sort.Strings(verified)
	return verified, degradedAny, nil
}

// r6CanonicalLensPayload returns the inspection with canonical paths and the
// canonical payload bytes of result.
func r6CanonicalLensPayload(subject reviewtransaction.ArtifactSubject, inspection reviewtransaction.ArtifactInspection, result reviewtransaction.LensResult) (reviewtransaction.ArtifactInspection, []byte, error) {
	canonical, err := reviewtransaction.CanonicalReviewerResultPayload(subject.SubjectHash, inspection, result)
	if err != nil {
		return reviewtransaction.ArtifactInspection{}, nil, err
	}
	var parsed struct {
		Inspection reviewtransaction.ArtifactInspection `json:"inspection"`
	}
	if err := json.Unmarshal(canonical, &parsed); err != nil {
		return reviewtransaction.ArtifactInspection{}, nil, err
	}
	inspection.Paths = parsed.Inspection.Paths
	return inspection, canonical, nil
}

// reviewResultReference is the reference of artifact: rart1_ and the SHA-256
// of its bound fields.
func reviewResultReference(artifact reviewResultArtifact) string {
	preimage, _ := json.Marshal(struct {
		Schema            string
		Capability        string
		SHA256            string
		LineageID         string
		TargetIdentity    string
		Lens              string
		SubjectHash       string
		SelectedOrder     int
		AdmissionDecision reviewtransaction.ArtifactAdmissionDecision
	}{
		artifact.Schema, artifact.Capability, artifact.SHA256, artifact.LineageID, artifact.TargetIdentity,
		artifact.Lens, artifact.SubjectHash, artifact.SelectedOrder, artifact.AdmissionDecision,
	})
	sum := sha256.Sum256(preimage)
	return reviewResultReferencePrefix + hex.EncodeToString(sum[:])
}

// reviewFullyDegradedCausalAdmissionNote marks an admission that downgraded
// every self-claimed causal finding.
func reviewFullyDegradedCausalAdmissionNote(admission reviewtransaction.ArtifactAdmission) string {
	if len(admission.DowngradedCausalFindings) > 0 && len(admission.CandidateCausalFindingIDs) == 0 {
		return "all self-claimed causal findings were unverified"
	}
	return ""
}

// validateReviewerResultPayload refuses an empty payload and a raw XML task
// envelope. Anything else passes.
func validateReviewerResultPayload(payload []byte) error {
	if len(bytes.TrimSpace(payload)) == 0 {
		return &ReviewerResultPayloadError{
			Code:    "empty_result",
			Message: "reviewer result payload is empty or whitespace-only: the task may have completed without producing output",
		}
	}
	if (bytes.Contains(payload, []byte("<task_result>")) || bytes.Contains(payload, []byte("</task_result>"))) && !json.Valid(payload) {
		return &ReviewerResultPayloadError{
			Code:    "nested_envelope",
			Message: "reviewer result payload contains a raw XML task envelope: extract the strict JSON reviewer output from <task_result> before capture",
		}
	}
	return nil
}

// decodeFacadeJSONBytes strictly decodes exactly one JSON value into value.
func decodeFacadeJSONBytes(payload []byte, value any) error {
	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(value); err != nil {
		return err
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		return errors.New("input contains multiple JSON values")
	}
	return nil
}

// reviewReviewerResultSlotOccupiedFailure is the refusal of a capture whose
// immutable slot holds a different result.
func reviewReviewerResultSlotOccupiedFailure() error {
	return fmt.Errorf("%s: a different reviewer result already occupies this immutable slot; refresh the negotiated STATUS transition with %s and follow its authoritative continuation: %w",
		reviewerResultSlotOccupiedCode, reviewNextTransitionRefreshCommand, reviewtransaction.ErrCapturedReviewerResultSlotConflict)
}

// decodeAdmittedReviewerResult strictly decodes one stored admitted result
// and re-admits it against subject and frozen.
func decodeAdmittedReviewerResult(ctx context.Context, payload []byte, subject reviewtransaction.ArtifactSubject, frozen reviewtransaction.FrozenCandidateContext) (reviewtransaction.LensResult, error) {
	var envelope admittedReviewerResult
	if err := decodeFacadeJSONBytes(payload, &envelope); err != nil {
		return reviewtransaction.LensResult{}, fmt.Errorf("decode captured reviewer result: %w", err)
	}
	if envelope.Schema != reviewAdmittedResultSchema || envelope.Subject != subject {
		return reviewtransaction.LensResult{}, errors.New("captured reviewer result does not contain the exact provider-owned subject")
	}
	stored := envelope.Result
	lensResult := reviewtransaction.LensResult{Lens: stored.Lens, Findings: stored.Findings, Evidence: stored.Evidence}
	canonical, err := reviewtransaction.CanonicalReviewerResultPayload(stored.SubjectHash, stored.Inspection, lensResult)
	if err != nil || envelope.Admission.Validate(subject, canonical) != nil {
		return reviewtransaction.LensResult{}, errors.New("captured reviewer result no longer satisfies its admission record")
	}
	lensResult.Lens = subject.Lens
	result, readmission, err := reviewtransaction.AdmitArtifact(ctx, reviewtransaction.ArtifactAdmissionRequest{
		ExpectedSubject: subject, FrozenContext: frozen, CanonicalSubjectHash: stored.SubjectHash, Inspection: stored.Inspection,
		Result: lensResult, CandidateCausalFindingIDs: envelope.Admission.CandidateCausalFindingIDs,
		RawPayload: canonical, CanonicalPayload: canonical,
	})
	if err != nil || readmission.Decision != reviewtransaction.ArtifactAdmissionCompleted ||
		readmission.CanonicalSHA256 != envelope.Admission.CanonicalSHA256 || readmission.ResultHash != envelope.Admission.ResultHash {
		return reviewtransaction.LensResult{}, errors.New("captured reviewer result no longer satisfies its admission record")
	}
	return result, nil
}

// decodeBoundAdmittedReviewerResult decodes one stored lens result bound to
// its digest, capture phase and selected order.
func decodeBoundAdmittedReviewerResult(
	ctx context.Context, repo string, payload []byte, digest string, state reviewtransaction.CompactState, phase string, order int,
	frozen reviewtransaction.FrozenCandidateContext,
) (reviewtransaction.LensResult, reviewtransaction.ArtifactAdmission, error) {
	if phase == "" {
		// refusal:by-design world-action: an admitted result without its capture phase cannot be bound; the authority needs replacement
		return reviewtransaction.LensResult{}, reviewtransaction.ArtifactAdmission{}, errors.New("captured reviewer result does not bind its stored capture phase")
	}
	if r6CompactDigest(payload) != digest {
		// refusal:by-design world-action: stored bytes that no longer match their digest require authority inspection
		return reviewtransaction.LensResult{}, reviewtransaction.ArtifactAdmission{}, errors.New("captured reviewer result does not match its stored digest")
	}
	if order < 0 || order >= len(state.SelectedLenses) {
		// refusal:by-design world-action: a stored result outside the selected lenses is a corrupt authority
		return reviewtransaction.LensResult{}, reviewtransaction.ArtifactAdmission{}, errors.New("captured reviewer result names no selected lens order")
	}
	subject, err := reviewtransaction.NewArtifactSubject(state, phase, frozen, state.SelectedLenses[order], order, "")
	if err != nil {
		return reviewtransaction.LensResult{}, reviewtransaction.ArtifactAdmission{}, err
	}
	result, err := decodeAdmittedReviewerResult(ctx, payload, subject, frozen)
	if err != nil {
		return reviewtransaction.LensResult{}, reviewtransaction.ArtifactAdmission{}, err
	}
	var envelope admittedReviewerResult
	if err := json.Unmarshal(payload, &envelope); err != nil {
		return reviewtransaction.LensResult{}, reviewtransaction.ArtifactAdmission{}, err
	}
	return result, envelope.Admission, nil
}

// r6CompactDigest is the digest of payload in its compact JSON form plus a
// newline, the form an admitted role value is stored and hashed in.
func r6CompactDigest(payload []byte) string {
	var compact bytes.Buffer
	if err := json.Compact(&compact, payload); err != nil {
		return ""
	}
	return facadePayloadHash(append(compact.Bytes(), '\n'))
}

// discoverCapturedReviewerArtifacts lists the admitted lens results of the
// current capture phase as transition artifacts.
func discoverCapturedReviewerArtifacts(ctx context.Context, repo, storeDir string, state reviewtransaction.CompactState, phase string) ([]ReviewTransitionArtifact, error) {
	if phase != state.CapturePhaseRevision {
		// refusal:by-design world-action: discovery binds only the current capture phase; STATUS re-derives it
		return nil, errors.New("captured reviewer discovery requires the current compact capture phase")
	}
	artifacts := []ReviewTransitionArtifact{}
	var frozen *reviewtransaction.FrozenCandidateContext
	for order := range state.SelectedLenses {
		entry, found, err := state.ActiveAdmittedLensResult(order)
		if err != nil {
			return nil, err
		}
		if !found {
			continue
		}
		if frozen == nil {
			frozenContext, err := (reviewtransaction.SnapshotBuilder{Repo: repo}).FrozenCandidateContext(ctx, state.InitialSnapshot)
			if err != nil {
				return nil, err
			}
			frozen = &frozenContext
		}
		payload := append(append([]byte(nil), entry.Value...), '\n')
		_, admission, err := decodeBoundAdmittedReviewerResult(ctx, repo, payload, entry.ArtifactDigest, state, entry.CapturePhaseRevision, order, *frozen)
		if err != nil {
			return nil, err
		}
		artifacts = append(artifacts, ReviewTransitionArtifact{
			Schema: reviewResultArtifactSchema, Capability: reviewResultArtifactCapability, SHA256: entry.ArtifactDigest,
			LineageID: state.LineageID, TargetIdentity: entry.TargetIdentity, Lens: entry.Lens, SelectedOrder: order,
			SubjectHash: admission.SubjectHash, AdmissionDecision: admission.Decision,
		})
	}
	return artifacts, nil
}

// capturedCompactReviewView verifies every captured lens result and returns
// the compact review view with the discovered artifacts.
func capturedCompactReviewView(ctx context.Context, repo, storeDir string, state reviewtransaction.CompactState, phase string) (reviewtransaction.CompactReviewView, []ReviewTransitionArtifact, error) {
	artifacts, err := discoverCapturedReviewerArtifacts(ctx, repo, storeDir, state, phase)
	if err != nil {
		return reviewtransaction.CompactReviewView{}, nil, err
	}
	view, err := state.CompactReviewView()
	if err != nil {
		return reviewtransaction.CompactReviewView{}, nil, err
	}
	return view, artifacts, nil
}
