package reviewtransaction

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
)

const (
	TargetedValidationRequestSchema   = "lsh.review-targeted-validation-request/v1"
	TargetedValidationRequestSchemaID = "https://lsh.dev/contracts/review-integration/v1/schemas/targeted-validation-request.schema.json"
)

// TargetedValidationRequest is the provider-owned input of the scoped
// validator that checks one bounded correction. It binds the compact capture
// phase, the reviewed target, the fix findings with their causal evidence and
// the immutable corrected candidate.
type TargetedValidationRequest struct {
	Schema                   string            `json:"schema"`
	RequestHash              string            `json:"request_hash"`
	LineageID                string            `json:"lineage_id"`
	ExpectedRevision         string            `json:"expected_revision"`
	TargetIdentity           string            `json:"target_identity"`
	FixFindingIDs            []string          `json:"fix_finding_ids"`
	PolicyContent            string            `json:"policy_content"`
	FixFindings              []Finding         `json:"fix_findings"`
	FixClassifications       []FindingEvidence `json:"fix_classifications"`
	Projection               Projection        `json:"projection"`
	CorrectionCandidateTree  string            `json:"correction_candidate_tree"`
	CorrectionTargetIdentity string            `json:"correction_target_identity"`
	CorrectionPaths          []string          `json:"correction_paths"`
	CorrectionPathsDigest    string            `json:"correction_paths_digest"`
}

// tvRequestPreimage is the hashed form of a TargetedValidationRequest: the
// request without its hash, with the causal context omitted when absent so a
// legacy request keeps its historical hash.
type tvRequestPreimage struct {
	Schema                   string            `json:"schema"`
	LineageID                string            `json:"lineage_id"`
	ExpectedRevision         string            `json:"expected_revision"`
	TargetIdentity           string            `json:"target_identity"`
	FixFindingIDs            []string          `json:"fix_finding_ids"`
	PolicyContent            string            `json:"policy_content,omitempty"`
	FixFindings              []Finding         `json:"fix_findings,omitempty"`
	FixClassifications       []FindingEvidence `json:"fix_classifications,omitempty"`
	Projection               Projection        `json:"projection"`
	CorrectionCandidateTree  string            `json:"correction_candidate_tree"`
	CorrectionTargetIdentity string            `json:"correction_target_identity"`
	CorrectionPaths          []string          `json:"correction_paths"`
	CorrectionPathsDigest    string            `json:"correction_paths_digest"`
}

func targetedValidationRequestHash(request TargetedValidationRequest) string {
	payload, _ := json.Marshal(tvRequestPreimage{
		Schema:                   request.Schema,
		LineageID:                request.LineageID,
		ExpectedRevision:         request.ExpectedRevision,
		TargetIdentity:           request.TargetIdentity,
		FixFindingIDs:            request.FixFindingIDs,
		PolicyContent:            request.PolicyContent,
		FixFindings:              request.FixFindings,
		FixClassifications:       request.FixClassifications,
		Projection:               request.Projection,
		CorrectionCandidateTree:  request.CorrectionCandidateTree,
		CorrectionTargetIdentity: request.CorrectionTargetIdentity,
		CorrectionPaths:          request.CorrectionPaths,
		CorrectionPathsDigest:    request.CorrectionPathsDigest,
	})
	sum := sha256.Sum256(append([]byte(TargetedValidationRequestSchema+"\x00"), payload...))
	return "sha256:" + hex.EncodeToString(sum[:])
}

// ValidateTargetedValidationRequest checks a request on its own, without
// reading any repository. The first failing check wins.
func ValidateTargetedValidationRequest(request TargetedValidationRequest) error {
	if request.Schema != TargetedValidationRequestSchema || validateLineageID(request.LineageID) != nil {
		return errors.New("targeted validation request identity is incomplete")
	}
	for _, value := range []string{request.RequestHash, request.ExpectedRevision, request.TargetIdentity, request.CorrectionTargetIdentity, request.CorrectionPathsDigest} {
		if !validSHA256(value) {
			return errors.New("targeted validation request content binding is incomplete")
		}
	}
	if !validGitTree(request.CorrectionCandidateTree) {
		return errors.New("targeted validation request candidate tree is invalid")
	}
	if request.Projection != ProjectionWorkspace && request.Projection != ProjectionStaged {
		return errors.New("targeted validation request projection is invalid")
	}
	if !tvCanonicalNonEmpty(request.FixFindingIDs) {
		return errors.New("targeted validation request finding IDs are not canonical")
	}
	if !tvCanonicalNonEmpty(request.CorrectionPaths) || digestPaths(request.CorrectionPaths) != request.CorrectionPathsDigest {
		return errors.New("targeted validation request correction paths do not match their digest")
	}
	for _, logicalPath := range request.CorrectionPaths {
		if normalized, err := normalizeLogicalPath(logicalPath); err != nil || normalized != logicalPath {
			return errors.New("targeted validation request correction path is not repository-relative")
		}
	}
	if err := validateTargetedValidationCausalEvidence(request); err != nil {
		return err
	}
	if targetedValidationRequestHash(request) != request.RequestHash {
		return errors.New("targeted validation request hash does not match its binding")
	}
	return nil
}

// tvCanonicalNonEmpty reports whether values is non-empty and already in its
// canonical (trimmed, sorted, unique) form.
func tvCanonicalNonEmpty(values []string) bool {
	if len(values) == 0 {
		return false
	}
	canonical, err := canonicalStrings(values, "value")
	return err == nil && equalStrings(canonical, values)
}

// validateTargetedValidationCausalEvidence checks that the causal context covers the
// fix findings one-to-one and in their order. The legacy shape (no policy and
// both arrays absent) carries no causal context and is accepted.
func validateTargetedValidationCausalEvidence(request TargetedValidationRequest) error {
	if request.PolicyContent == "" && request.FixFindings == nil && request.FixClassifications == nil {
		return nil
	}
	if len(request.FixFindings) != len(request.FixFindingIDs) || len(request.FixClassifications) != len(request.FixFindingIDs) {
		return errors.New("targeted validation request causal evidence does not cover every fix finding") // refusal:by-design operator-knowledge: the request is provider-owned input; only the operator who supplied it can say why its causal evidence is incomplete
	}
	for index, id := range request.FixFindingIDs {
		if request.FixFindings[index].ID != id || request.FixClassifications[index].FindingID != id {
			return errors.New("targeted validation request causal evidence is not ordered by fix finding IDs") // refusal:by-design world-action: a misordered request is corrupt provider input that no review command can repair
		}
	}
	return nil
}

// BuildTargetedValidationRequest binds the correction currently in the
// worktree to the compact capture phase named by revision.
func BuildTargetedValidationRequest(ctx context.Context, repo string, state CompactState, revision string) (TargetedValidationRequest, error) {
	return buildTargetedValidationRequest(ctx, repo, state, revision, func() (Snapshot, error) {
		return BuildTargetedValidationCorrection(ctx, repo, state)
	})
}

// BuildTargetedValidationRequestFromSnapshot binds the correction captured in
// live, so later worktree changes cannot leak into the request.
func BuildTargetedValidationRequestFromSnapshot(ctx context.Context, repo string, state CompactState, revision string, live Snapshot) (TargetedValidationRequest, error) {
	return buildTargetedValidationRequest(ctx, repo, state, revision, func() (Snapshot, error) {
		return targetedValidationFixFromSnapshot(ctx, repo, state, live)
	})
}

func buildTargetedValidationRequest(ctx context.Context, repo string, state CompactState, revision string, buildFix func() (Snapshot, error)) (TargetedValidationRequest, error) {
	if err := ctx.Err(); err != nil {
		return TargetedValidationRequest{}, err
	}
	if err := state.Validate(); err != nil {
		return TargetedValidationRequest{}, err
	}
	if state.State == StateCorrectionRequired && state.CorrectionAttemptConsumed() {
		return TargetedValidationRequest{}, ErrCompactCorrectionConsumed
	}
	if revision != state.CapturePhaseRevision {
		return TargetedValidationRequest{}, errors.New("targeted validation request requires the exact compact capture phase") // refusal:by-design world-action: the caller holds a stale capture binding; it must reread the current authority instead of running a command
	}
	if err := tvRequireCurrentAuthority(ctx, repo, state, revision); err != nil {
		return TargetedValidationRequest{}, err
	}
	if state.State != StateCorrectionRequired || state.ProposedCorrectionLines == nil || len(state.FixFindingIDs) == 0 {
		return TargetedValidationRequest{}, errors.New("targeted validation request requires a forecasted compact correction")
	}
	fix, err := buildFix()
	if err != nil {
		return TargetedValidationRequest{}, err
	}
	if fix.CandidateTree == state.CurrentSnapshot.CandidateTree || fix.Identity == state.CurrentSnapshot.Identity {
		return TargetedValidationRequest{}, errors.New("targeted validation request requires a changed correction candidate")
	}
	if _, err := admitCorrectionScope(fix.Paths, state.GenesisPaths); err != nil {
		return TargetedValidationRequest{}, err
	}
	return targetedValidationRequestForCorrection(state, revision, fix)
}

// tvRequireCurrentAuthority refuses a state that is not exactly the stored
// authoritative state at the given capture revision.
func tvRequireCurrentAuthority(ctx context.Context, repo string, state CompactState, revision string) error {
	store, err := CompactAuthoritativeStore(ctx, repo, state.LineageID)
	if err != nil {
		return err
	}
	record, err := store.Load()
	if err != nil || record.State.CapturePhaseRevision != revision || !compactStateEqual(record.State, state) {
		return errors.New("targeted validation request requires the current compact capture phase") // refusal:by-design world-action: the authority moved underneath the caller; it must reread the current authority instead of running a command
	}
	return nil
}

// BuildTargetedValidationCorrection builds the fix snapshot of the correction
// in the live repository, relative to the current reviewed candidate.
func BuildTargetedValidationCorrection(ctx context.Context, repo string, state CompactState) (Snapshot, error) {
	initial := state.InitialSnapshot
	projection := initial.Projection
	if projection == "" {
		projection = ProjectionWorkspace
	}
	builder := SnapshotBuilder{Repo: repo}
	if initial.Kind == TargetBaseDiff {
		live, err := builder.Build(ctx, Target{
			Kind: TargetBaseDiff, Projection: projection, BaseRef: initial.BaseTree,
			IntendedUntracked: initial.IntendedUntracked,
		})
		if err != nil {
			return Snapshot{}, err
		}
		if live.CandidateTree != state.CurrentSnapshot.CandidateTree {
			return targetedValidationFixFromSnapshot(ctx, repo, state, live)
		}
	}
	return builder.Build(ctx, Target{
		Kind: TargetFixDiff, Projection: projection, BaseRef: state.CurrentSnapshot.CandidateTree,
		IntendedUntracked: initial.IntendedUntracked, LedgerIDs: state.FixFindingIDs,
	})
}

// targetedValidationFixFromSnapshot derives the fix-diff snapshot between the current
// reviewed candidate and a captured live snapshot.
func targetedValidationFixFromSnapshot(ctx context.Context, repo string, state CompactState, live Snapshot) (Snapshot, error) {
	projection, err := canonicalProjection(state.InitialSnapshot.Projection)
	if err != nil {
		return Snapshot{}, err
	}
	if live.Projection != projection {
		return Snapshot{}, errors.New("targeted validation live snapshot uses a different correction projection")
	}
	intended := state.InitialSnapshot.IntendedUntracked
	if !equalStrings(live.IntendedUntracked, intended) {
		return Snapshot{}, errors.New("targeted validation live snapshot uses a different intended-untracked set")
	}
	builder := SnapshotBuilder{Repo: repo}
	if err := builder.ValidateEvidence(ctx, live); err != nil {
		return Snapshot{}, err
	}
	base := state.CurrentSnapshot.CandidateTree
	paths, err := builder.changedPaths(ctx, base, live.CandidateTree)
	if err != nil {
		return Snapshot{}, err
	}
	fix := Snapshot{
		Kind: TargetFixDiff, Projection: projection, UnbornHead: live.UnbornHead,
		BaseTree: base, CandidateTree: live.CandidateTree,
		PathsDigest: digestPaths(paths), Paths: paths,
		IntendedUntracked: intended, IntendedUntrackedProof: live.IntendedUntrackedProof,
		LedgerIDs: state.FixFindingIDs,
	}
	fix.Identity = snapshotIdentityForProjection(fix.Kind, fix.Projection, fix.BaseTree, fix.CandidateTree, fix.PathsDigest, fix.IntendedUntrackedProof, fix.IntendedUntracked, fix.LedgerIDs)
	if err := builder.ValidateEvidence(ctx, fix); err != nil {
		return Snapshot{}, err
	}
	return fix, nil
}

// targetedValidationRequestForCorrection binds a repository-validated fix
// snapshot to the compact authority at revision.
func targetedValidationRequestForCorrection(state CompactState, revision string, fix Snapshot) (TargetedValidationRequest, error) {
	projection, err := canonicalProjection(state.InitialSnapshot.Projection)
	if err != nil || !validSHA256(revision) || fix.Kind != TargetFixDiff || fix.Projection != projection ||
		!equalStrings(fix.LedgerIDs, state.FixFindingIDs) || correctionScopeRefused(fix.Paths, state.GenesisPaths) {
		return TargetedValidationRequest{}, errors.New("targeted validation request correction binding is invalid")
	}
	requestProjection := ProjectionStaged
	if projection == "" {
		requestProjection = ProjectionWorkspace
	}
	policy, err := state.FrozenPolicyForTargetedValidation()
	if err != nil {
		return TargetedValidationRequest{}, err
	}
	findings, classifications, err := targetedValidationCausalEvidence(state)
	if err != nil {
		return TargetedValidationRequest{}, err
	}
	request := TargetedValidationRequest{
		Schema:                   TargetedValidationRequestSchema,
		LineageID:                state.LineageID,
		ExpectedRevision:         revision,
		TargetIdentity:           state.InitialSnapshot.Identity,
		FixFindingIDs:            append([]string(nil), state.FixFindingIDs...),
		PolicyContent:            policy,
		FixFindings:              findings,
		FixClassifications:       classifications,
		Projection:               requestProjection,
		CorrectionCandidateTree:  fix.CandidateTree,
		CorrectionTargetIdentity: fix.Identity,
		CorrectionPaths:          append([]string(nil), fix.Paths...),
		CorrectionPathsDigest:    fix.PathsDigest,
	}
	request.RequestHash = targetedValidationRequestHash(request)
	if err := ValidateTargetedValidationRequest(request); err != nil {
		return TargetedValidationRequest{}, err
	}
	return request, nil
}

// targetedValidationCausalEvidence returns the admitted finding and classification of every
// frozen fix finding, in fix-ID order.
func targetedValidationCausalEvidence(state CompactState) ([]Finding, []FindingEvidence, error) {
	canonical, err := canonicalStrings(state.FixFindingIDs, "fix finding ID")
	if err != nil || !equalStrings(canonical, state.FixFindingIDs) {
		return nil, nil, errors.New("targeted validation causal evidence has non-canonical frozen fix findings") // refusal:by-design world-action: non-canonical frozen fix findings are corrupt stored authority no review command can repair
	}
	view, err := state.CompactReviewView()
	if err != nil {
		return nil, nil, err
	}
	viewIDs, err := canonicalStrings(view.FixFindingIDs, "fix finding ID")
	if err != nil || !equalStrings(viewIDs, view.FixFindingIDs) || !equalStrings(view.FixFindingIDs, state.FixFindingIDs) {
		return nil, nil, errors.New("targeted validation causal evidence does not match admitted fix findings") // refusal:by-design world-action: frozen fix findings that disagree with admitted evidence are corrupt stored authority no review command can repair
	}
	if err := validateCompactReviewConsumerState(state, view); err != nil {
		return nil, nil, err
	}
	byID := make(map[string]Finding, len(view.Findings))
	for _, finding := range view.Findings {
		if _, repeated := byID[finding.ID]; repeated {
			return nil, nil, errors.New("targeted validation causal evidence repeats an admitted finding") // refusal:by-design world-action: a repeated admitted finding is corrupt stored authority no review command can repair
		}
		byID[finding.ID] = finding
	}
	findings := make([]Finding, 0, len(state.FixFindingIDs))
	classifications := make([]FindingEvidence, 0, len(state.FixFindingIDs))
	for _, id := range state.FixFindingIDs {
		finding, found := byID[id]
		classification, classified := view.Classifications[id]
		if !found || !classified || classification.FindingID != id {
			return nil, nil, errors.New("targeted validation causal evidence does not match the frozen fix findings") // refusal:by-design world-action: a fix finding without admitted causal evidence is corrupt stored authority no review command can repair
		}
		finding.ProofRefs = append([]string(nil), finding.ProofRefs...)
		findings = append(findings, finding)
		classifications = append(classifications, classification)
	}
	return findings, classifications, nil
}
