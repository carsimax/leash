package reviewtransaction

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	// AdmittedReviewerResultSchema is the schema of every stored lens envelope.
	AdmittedReviewerResultSchema = "lsh.review-admitted-result/v2"
	// CompactResultReopenOperation is the store operation name of a reopen.
	CompactResultReopenOperation           = "review/reopen-results"
	compactResultReopenAuthorizationSchema = "lsh.review-result-reopen-authorization/v1"
	// compactReviewerResultSizeLimit bounds raw reviewer bytes and each stored
	// role value.
	compactReviewerResultSizeLimit = 4 << 20
)

// CompactResultReopenRequest asks a maintainer-authorized removal of selected
// admitted lens values. ExpectedRevision is the record revision.
type CompactResultReopenRequest struct {
	LineageID               string
	ExpectedRevision        string
	TargetIdentity          string
	Reason                  string
	Actor                   string
	QuarantineLenses        []string
	MaintainerAuthorization string
	ReopenedAt              time.Time
}

// CompactResultReopenReference names one removed admitted role result without
// its value. It must stay comparable with ==.
type CompactResultReopenReference struct {
	Role                 CompactRole `json:"role"`
	Lens                 string      `json:"lens,omitempty"`
	SelectedOrder        int         `json:"selected_order,omitempty"`
	TargetIdentity       string      `json:"target_identity"`
	CapturePhaseRevision string      `json:"capture_phase_revision"`
	RequestHash          string      `json:"request_hash,omitempty"`
	ArtifactDigest       string      `json:"artifact_digest"`
	ResultHash           string      `json:"result_hash,omitempty"`
}

// CompactResultReopenPlan is the read-only preview a maintainer signs.
type CompactResultReopenPlan struct {
	LineageID                       string                         `json:"lineage_id"`
	Revision                        string                         `json:"revision"`
	TargetIdentity                  string                         `json:"target_identity"`
	QuarantineLenses                []string                       `json:"quarantine_lenses"`
	Removed                         []CompactResultReopenReference `json:"removed"`
	RequiredMaintainerAuthorization string                         `json:"required_maintainer_authorization"`
}

// CompactResultReopenRecord is the outcome of an applied or replayed reopen.
type CompactResultReopenRecord struct {
	LineageID        string                         `json:"lineage_id"`
	PreviousRevision string                         `json:"previous_revision"`
	Revision         string                         `json:"revision"`
	State            State                          `json:"state"`
	Removed          []CompactResultReopenReference `json:"removed"`
	Replayed         bool                           `json:"replayed"`
}

// CompactResultReopenAuthorization renders the plain-text binding a
// maintainer must echo back. The store recomputes it when it validates a
// reopen successor, so every byte is a contract.
func CompactResultReopenAuthorization(repository string, request CompactResultReopenRequest, quarantineLenses []string, removed []CompactResultReopenReference) string {
	entries := make([]string, 0, len(removed))
	for _, reference := range removed {
		entries = append(entries, strings.Join([]string{
			string(reference.Role),
			reference.Lens,
			strconv.Itoa(reference.SelectedOrder),
			reference.TargetIdentity,
			reference.CapturePhaseRevision,
			reference.RequestHash,
			reference.ArtifactDigest,
			reference.ResultHash,
		}, ":"))
	}
	return strings.Join([]string{
		compactResultReopenAuthorizationSchema,
		"repository=" + repository,
		"lineage=" + request.LineageID,
		"revision=" + request.ExpectedRevision,
		"target_identity=" + request.TargetIdentity,
		"quarantine_lenses=" + strings.Join(quarantineLenses, ","),
		"removed=" + strings.Join(entries, ","),
		"actor=" + strings.TrimSpace(request.Actor),
		"reason=" + strings.TrimSpace(request.Reason),
	}, "\n")
}

// PrepareCompactResultReopen builds the plan for a reopen without writing.
func PrepareCompactResultReopen(ctx context.Context, repo string, request CompactResultReopenRequest) (CompactResultReopenPlan, error) {
	if err := validateCompactResultReopenRequest(request, false); err != nil {
		return CompactResultReopenPlan{}, err
	}
	repository, record, _, err := cbLoadReopenAuthority(ctx, repo, request.LineageID)
	if err != nil {
		return CompactResultReopenPlan{}, err
	}
	return buildCompactResultReopenPlan(repository, record, request)
}

// ReopenCompactReviewerResults applies a maintainer-authorized reopen. A
// request matching an earlier audit replays it before any revision check.
func ReopenCompactReviewerResults(ctx context.Context, repo string, request CompactResultReopenRequest) (CompactResultReopenRecord, error) {
	if err := validateCompactResultReopenRequest(request, true); err != nil {
		return CompactResultReopenRecord{}, err
	}
	repository, record, store, err := cbLoadReopenAuthority(ctx, repo, request.LineageID)
	if err != nil {
		return CompactResultReopenRecord{}, err
	}
	if replayed, ok := replayCompactResultReopen(record, request); ok {
		return replayed, nil
	}
	plan, err := buildCompactResultReopenPlan(repository, record, request)
	if err != nil {
		return CompactResultReopenRecord{}, err
	}
	if request.MaintainerAuthorization != plan.RequiredMaintainerAuthorization {
		return CompactResultReopenRecord{}, fmt.Errorf("review reopen-results requires the exact maintainer authorization binding emitted by --prepare (schema %s)", compactResultReopenAuthorizationSchema)
	}
	reopenedAt := request.ReopenedAt
	if reopenedAt.IsZero() {
		reopenedAt = time.Now().UTC()
	}
	next, removedResults, err := reopenCompactAdmittedRoleResults(record.State, plan.QuarantineLenses)
	if err != nil {
		return CompactResultReopenRecord{}, err
	}
	removed := compactResultReopenReferences(removedResults)
	if !equalCompactResultReopenReferences(removed, plan.Removed) {
		return CompactResultReopenRecord{}, errors.New("review reopen-results no longer matches the selected canonical role results") // refusal:by-design world-action: the authority moved between plan and apply; the exit is to prepare again
	}
	next.ResultReopens = append(slices.Clone(next.ResultReopens), CompactResultReopen{
		PreviousRevision:        record.Revision,
		TargetIdentity:          record.State.InitialSnapshot.Identity,
		QuarantineLenses:        slices.Clone(plan.QuarantineLenses),
		Removed:                 removed,
		Reason:                  strings.TrimSpace(request.Reason),
		Actor:                   strings.TrimSpace(request.Actor),
		ReopenedAt:              reopenedAt.UTC(),
		MaintainerAuthorization: request.MaintainerAuthorization,
	})
	revision, err := store.ReplaceContext(ctx, record.Revision, CompactResultReopenOperation, next)
	if err != nil {
		return CompactResultReopenRecord{}, err
	}
	return CompactResultReopenRecord{
		LineageID:        request.LineageID,
		PreviousRevision: record.Revision,
		Revision:         revision,
		State:            StateReviewing,
		Removed:          removed,
	}, nil
}

// cbLoadReopenAuthority resolves the worktree root and loads the lineage's
// authoritative record.
func cbLoadReopenAuthority(ctx context.Context, repo, lineageID string) (string, CompactRecord, CompactStore, error) {
	_, repository, err := reviewAuthorityRoot(ctx, repo)
	if err != nil {
		return "", CompactRecord{}, CompactStore{}, err
	}
	store, err := CompactAuthoritativeStore(ctx, repository, lineageID)
	if err != nil {
		return "", CompactRecord{}, CompactStore{}, err
	}
	record, err := store.LoadContext(ctx)
	if err != nil {
		return "", CompactRecord{}, CompactStore{}, err
	}
	return repository, record, store, nil
}

func validateCompactResultReopenRequest(request CompactResultReopenRequest, apply bool) error {
	if err := validateLineageID(request.LineageID); err != nil {
		return err
	}
	if !validSHA256(request.ExpectedRevision) || !validSHA256(request.TargetIdentity) ||
		strings.TrimSpace(request.Reason) == "" || strings.TrimSpace(request.Actor) == "" {
		return errors.New("review reopen-results requires lineage, exact revision, target identity, reason, and actor")
	}
	if apply && strings.TrimSpace(request.MaintainerAuthorization) == "" {
		return errors.New("review reopen-results requires the exact maintainer authorization emitted by --prepare")
	}
	return nil
}

func buildCompactResultReopenPlan(repository string, record CompactRecord, request CompactResultReopenRequest) (CompactResultReopenPlan, error) {
	if record.Revision != request.ExpectedRevision {
		return CompactResultReopenPlan{}, fmt.Errorf("%w: expected compact revision %q, current %q", ErrConcurrentUpdate, request.ExpectedRevision, record.Revision)
	}
	state := record.State
	if state.InitialSnapshot.Identity != request.TargetIdentity || !compactResultReopenStateEligible(state) {
		return CompactResultReopenPlan{}, errors.New("review reopen-results requires an uncorrected validating or correction-required authority on the exact frozen target") // refusal:by-design world-action: the authority has moved past what a reopen may undo; the exit is to finish or recover the review
	}
	lenses, err := canonicalReopenQuarantineLenses(state, request.QuarantineLenses)
	if err != nil {
		return CompactResultReopenPlan{}, err
	}
	for _, lens := range lenses {
		admitted, found, err := state.ActiveAdmittedLensResult(stringIndex(state.SelectedLenses, lens))
		if err != nil || !found || admitted.Lens != lens || admitted.TargetIdentity != state.InitialSnapshot.Identity {
			return CompactResultReopenPlan{}, errors.New("review reopen-results selected lens is not admitted in the active capture batch") // refusal:by-design world-action: only lenses captured in the active batch can be reopened; the exit is to pick another lens
		}
	}
	_, removed, err := reopenCompactAdmittedRoleResults(state, lenses)
	if err != nil {
		return CompactResultReopenPlan{}, err
	}
	references := compactResultReopenReferences(removed)
	return CompactResultReopenPlan{
		LineageID:                       request.LineageID,
		Revision:                        record.Revision,
		TargetIdentity:                  state.InitialSnapshot.Identity,
		QuarantineLenses:                lenses,
		Removed:                         references,
		RequiredMaintainerAuthorization: CompactResultReopenAuthorization(repository, request, lenses, references),
	}, nil
}

// compactResultReopenStateEligible accepts only an uncorrected validating or
// correction-required authority whose current target is still the initial
// one.
func compactResultReopenStateEligible(state CompactState) bool {
	if !snapshotsEqual(state.InitialSnapshot, state.CurrentSnapshot) || len(state.CorrectionAttempts) != 0 ||
		state.ActualCorrectionLines != nil || state.OriginalCriteria != nil || state.CorrectionRegression != nil || state.EvidenceHash != "" {
		return false
	}
	switch state.State {
	case StateValidating:
		return len(state.FixFindingIDs) == 0 && state.ProposedCorrectionLines == nil
	case StateCorrectionRequired:
		return true
	}
	return false
}

// canonicalReopenQuarantineLenses returns the requested lenses in selection
// order. Every value must name one selected lens exactly, once.
func canonicalReopenQuarantineLenses(state CompactState, lenses []string) ([]string, error) {
	if len(lenses) == 0 {
		return nil, errors.New("review reopen-results requires at least one --quarantine-lens") // refusal:by-design world-action: the maintainer must choose which lens results to quarantine
	}
	requested := make(map[string]bool, len(lenses))
	for _, lens := range lenses {
		if lens != strings.TrimSpace(lens) || stringIndex(state.SelectedLenses, lens) < 0 || requested[lens] {
			return nil, fmt.Errorf("review reopen-results --quarantine-lens %q does not name one unique selected lens", lens) // refusal:by-design world-action: the maintainer must name each selected lens once, exactly as the authority lists it
		}
		requested[lens] = true
	}
	canonical := make([]string, 0, len(lenses))
	for _, lens := range state.SelectedLenses {
		if requested[lens] {
			canonical = append(canonical, lens)
		}
	}
	return canonical, nil
}

// compactResultReopenReferences drops the values of removed role results.
func compactResultReopenReferences(removed []CompactAdmittedRoleResult) []CompactResultReopenReference {
	references := make([]CompactResultReopenReference, 0, len(removed))
	for _, result := range removed {
		references = append(references, CompactResultReopenReference{
			Role:                 result.Role,
			Lens:                 result.Lens,
			SelectedOrder:        result.SelectedOrder,
			TargetIdentity:       result.TargetIdentity,
			CapturePhaseRevision: result.CapturePhaseRevision,
			RequestHash:          result.RequestHash,
			ArtifactDigest:       result.ArtifactDigest,
			ResultHash:           result.ResultHash,
		})
	}
	return references
}

func equalCompactResultReopenReferences(left, right []CompactResultReopenReference) bool {
	return slices.Equal(left, right)
}

// replayCompactResultReopen finds an earlier audit with the same request and
// reports it against the current record.
func replayCompactResultReopen(record CompactRecord, request CompactResultReopenRequest) (CompactResultReopenRecord, bool) {
	state := record.State
	lenses, err := canonicalReopenQuarantineLenses(state, request.QuarantineLenses)
	if err != nil {
		return CompactResultReopenRecord{}, false
	}
	reason := strings.TrimSpace(request.Reason)
	actor := strings.TrimSpace(request.Actor)
	for _, audit := range state.ResultReopens {
		auditLenses, err := compactResultReopenAuditQuarantineLenses(state, audit)
		if err != nil || !equalStrings(auditLenses, lenses) {
			continue
		}
		if audit.PreviousRevision != request.ExpectedRevision || audit.TargetIdentity != request.TargetIdentity ||
			audit.Reason != reason || audit.Actor != actor || audit.MaintainerAuthorization != request.MaintainerAuthorization {
			continue
		}
		return CompactResultReopenRecord{
			LineageID:        state.LineageID,
			PreviousRevision: audit.PreviousRevision,
			Revision:         record.Revision,
			State:            state.State,
			Removed:          slices.Clone(audit.Removed),
			Replayed:         true,
		}, true
	}
	return CompactResultReopenRecord{}, false
}

// compactResultReopenAuditQuarantineLenses reads the lens selection of one
// stored audit, accepting the legacy singular form.
func compactResultReopenAuditQuarantineLenses(state CompactState, reopen CompactResultReopen) ([]string, error) {
	if len(reopen.QuarantineLenses) == 0 {
		if reopen.SelectedLens == "" {
			return nil, errors.New("reviewer result reopen audit omits its quarantine selection") // refusal:by-design world-action: a stored audit without a selection can only be repaired by hand
		}
		return canonicalReopenQuarantineLenses(state, []string{reopen.SelectedLens})
	}
	if reopen.SelectedLens != "" {
		return nil, errors.New("reviewer result reopen audit mixes singular and set quarantine selections") // refusal:by-design world-action: a stored audit with both selections can only be repaired by hand
	}
	lenses, err := canonicalReopenQuarantineLenses(state, reopen.QuarantineLenses)
	if err != nil || !equalStrings(lenses, reopen.QuarantineLenses) {
		return nil, errors.New("reviewer result reopen audit quarantine selection is not canonical") // refusal:by-design world-action: a stored audit with a non-canonical selection can only be repaired by hand
	}
	return lenses, nil
}

// reAdmitCompactReviewerResult re-runs admission on a stored lens envelope and
// succeeds only when the result is reproduced exactly. It never errors.
func reAdmitCompactReviewerResult(ctx context.Context, envelope compactAdmittedReviewerResult, expected ArtifactSubject, frozen FrozenCandidateContext) (LensResult, bool) {
	decoder := json.NewDecoder(bytes.NewReader(envelope.Result))
	decoder.DisallowUnknownFields()
	var provider compactProviderReviewerResult
	if decoder.Decode(&provider) != nil {
		return LensResult{}, false
	}
	var trailing json.RawMessage
	if decoder.Decode(&trailing) != io.EOF {
		return LensResult{}, false
	}
	if provider.Findings == nil || provider.Evidence == nil || !compactProviderLensMatches(provider.Lens, expected.Lens) {
		return LensResult{}, false
	}
	canonical, err := json.Marshal(provider)
	if err != nil {
		return LensResult{}, false
	}
	canonical = append(canonical, '\n')
	result, admission, err := AdmitArtifact(ctx, ArtifactAdmissionRequest{
		ExpectedSubject:           expected,
		FrozenContext:             frozen,
		CanonicalSubjectHash:      provider.SubjectHash,
		Inspection:                provider.Inspection,
		Result:                    LensResult{Lens: expected.Lens, Findings: provider.Findings, Evidence: provider.Evidence},
		CandidateCausalFindingIDs: envelope.Admission.CandidateCausalFindingIDs,
		RawPayload:                canonical,
		CanonicalPayload:          canonical,
	})
	if err != nil || admission.Decision != ArtifactAdmissionCompleted ||
		admission.CanonicalSHA256 != envelope.Admission.CanonicalSHA256 || admission.ResultHash != envelope.Admission.ResultHash {
		return LensResult{}, false
	}
	return result, true
}

// compactProviderLensMatches accepts an empty lens, the exact lens, or a short
// alias that maps to it. An unknown alias maps to "" and so matches an empty
// expected lens.
func compactProviderLensMatches(provided, expected string) bool {
	if provided == "" || provided == expected {
		return true
	}
	aliases := map[string]string{
		"risk":        LensRisk,
		"resilience":  LensResilience,
		"readability": LensReadability,
		"reliability": LensReliability,
	}
	return aliases[provided] == expected
}
