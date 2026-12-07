package reviewtransaction

import (
	"context"
	"errors"
	"reflect"
	"strconv"
	"strings"
)

// compactAccountingOnlyEscalation recognizes an escalation caused only by
// correction-line accounting: one passing correction whose recorded lines
// overran the budget.
func compactAccountingOnlyEscalation(state CompactState) bool {
	if state.State != StateEscalated || state.EvidenceHash != "" || len(state.CorrectionAttempts) != 1 ||
		state.CumulativeCorrectionLines <= state.CorrectionBudget ||
		state.ProposedCorrectionLines == nil || state.ActualCorrectionLines == nil ||
		state.OriginalCriteria == nil || state.CorrectionRegression == nil || len(state.FixFindingIDs) == 0 {
		return false
	}
	attempt := state.CorrectionAttempts[0]
	return attempt.ProposedLines == *state.ProposedCorrectionLines &&
		attempt.ActualLines == *state.ActualCorrectionLines &&
		attempt.ActualLines == state.CumulativeCorrectionLines &&
		attempt.FixDeltaHash == state.FixDeltaHash &&
		attempt.OriginalCriteria == *state.OriginalCriteria && attempt.OriginalCriteria.Passed &&
		attempt.CorrectionRegression == *state.CorrectionRegression && attempt.CorrectionRegression.Passed &&
		snapshotsEqual(attempt.Snapshot, state.CurrentSnapshot)
}

// compactRecoveredEvidenceScopeMatches compares the frozen review scope of a
// predecessor and its successor. Projections are compared raw.
func compactRecoveredEvidenceScopeMatches(predecessor, successor CompactState) bool {
	return predecessor.PolicyHash == successor.PolicyHash &&
		predecessor.RiskLevel == successor.RiskLevel &&
		equalStrings(predecessor.SelectedLenses, successor.SelectedLenses) &&
		equalStrings(predecessor.GenesisPaths, successor.GenesisPaths) &&
		equalStrings(predecessor.InitialSnapshot.IntendedUntracked, successor.InitialSnapshot.IntendedUntracked) &&
		predecessor.InitialSnapshot.Projection == successor.InitialSnapshot.Projection &&
		predecessor.CurrentSnapshot.CandidateTree == successor.InitialSnapshot.CandidateTree
}

// deriveCompactRecoveredEvidence builds the payload-free references a
// recovery successor carries for an accounting-only predecessor. It reports
// false, without error, when the predecessor and successor do not qualify.
// The store argument is not used.
func deriveCompactRecoveredEvidence(ctx context.Context, repo string, _ CompactStore, predecessor CompactRecord, successor CompactState) (CompactRecoveredEvidence, bool, error) {
	previous := predecessor.State
	if !compactAccountingOnlyEscalation(previous) || !compactRecoveredEvidenceScopeMatches(previous, successor) {
		return CompactRecoveredEvidence{}, false, nil
	}
	relation := classifyCompactTargetRelation(previous.InitialSnapshot, successor.InitialSnapshot, previous.GenesisPaths, compactTargetRelationEvidence{ExplicitScopeChange: true})
	if relation != (compactTargetRelation{Kind: compactTargetChangedScope, Paths: compactPathsSame}) {
		return CompactRecoveredEvidence{}, false, nil
	}
	attempt := previous.CorrectionAttempts[len(previous.CorrectionAttempts)-1]
	builder := SnapshotBuilder{Repo: repo}
	for _, snapshot := range []Snapshot{previous.InitialSnapshot, attempt.Snapshot, successor.InitialSnapshot} {
		if builder.ValidateEvidence(ctx, snapshot) != nil {
			return CompactRecoveredEvidence{}, false, errors.New("accounting-only recovery evidence is not repository-derived")
		}
	}
	lines, err := builder.ChangedLines(ctx, attempt.Snapshot)
	if err != nil {
		return CompactRecoveredEvidence{}, false, err
	}
	if !cbNativeCorrectionLinesWithinBounds(previous, attempt, lines) {
		return CompactRecoveredEvidence{}, false, errors.New("escalated correction is not proven to be an accounting-only failure")
	}
	evidence := CompactRecoveredEvidence{
		Schema:                    CompactRecoveredEvidenceSchema,
		Relation:                  string(compactTargetChangedScope),
		PathRelation:              string(compactPathsSame),
		PredecessorTargetIdentity: previous.InitialSnapshot.Identity,
		NativeCorrectionLines:     lines,
		AdmittedRoleReferences:    compactRecoveredEvidenceReferences(previous),
	}
	if _, err := rebuildCompactRecoveredTargetedValidationRequest(previous, evidence); err != nil {
		return CompactRecoveredEvidence{}, false, err
	}
	return evidence, true, nil
}

// cbNativeCorrectionLinesWithinBounds checks that the repository-derived line
// count is positive, inside the budget and the proposal, and strictly below
// the recorded actual lines.
func cbNativeCorrectionLinesWithinBounds(predecessor CompactState, attempt CompactCorrectionAttempt, lines int) bool {
	return lines > 0 && lines <= predecessor.CorrectionBudget && lines <= attempt.ProposedLines && lines < attempt.ActualLines
}

// compactRecoveredEvidenceReferences lists every admitted role result of the
// state, in order, without result hash or value.
func compactRecoveredEvidenceReferences(state CompactState) []CompactRecoveredEvidenceReference {
	references := make([]CompactRecoveredEvidenceReference, 0, len(state.AdmittedRoleResults))
	for _, admitted := range state.AdmittedRoleResults {
		references = append(references, CompactRecoveredEvidenceReference{
			Role:                 admitted.Role,
			Lens:                 admitted.Lens,
			SelectedOrder:        admitted.SelectedOrder,
			TargetIdentity:       admitted.TargetIdentity,
			CapturePhaseRevision: admitted.CapturePhaseRevision,
			RequestHash:          admitted.RequestHash,
			ArtifactDigest:       admitted.ArtifactDigest,
		})
	}
	return references
}

func compactRecoveredEvidenceReferenceMatchesAdmittedRoleResult(reference CompactRecoveredEvidenceReference, admitted CompactAdmittedRoleResult) bool {
	return reference.Role == admitted.Role &&
		reference.Lens == admitted.Lens &&
		reference.SelectedOrder == admitted.SelectedOrder &&
		reference.TargetIdentity == admitted.TargetIdentity &&
		reference.CapturePhaseRevision == admitted.CapturePhaseRevision &&
		reference.RequestHash == admitted.RequestHash &&
		reference.ArtifactDigest == admitted.ArtifactDigest
}

// compactAdmittedRoleResultIsAccountingOnly reports whether the admitted
// value was carried forward by recovered evidence rather than captured in
// the active batch.
func compactAdmittedRoleResultIsAccountingOnly(state CompactState, admitted CompactAdmittedRoleResult) bool {
	if state.Recovery == nil || state.Recovery.Evidence == nil {
		return false
	}
	for _, reference := range state.Recovery.Evidence.AdmittedRoleReferences {
		if compactRecoveredEvidenceReferenceMatchesAdmittedRoleResult(reference, admitted) {
			return true
		}
	}
	return false
}

// IsAccountingOnlyAdmittedRoleResult reports whether the admitted value is an
// accounting-only carry-over from a recovered predecessor.
func (state CompactState) IsAccountingOnlyAdmittedRoleResult(admitted CompactAdmittedRoleResult) bool {
	return compactAdmittedRoleResultIsAccountingOnly(state, admitted)
}

func compactAdmittedRoleResultCanSatisfyActiveCapture(state CompactState, admitted CompactAdmittedRoleResult) bool {
	return !compactAdmittedRoleResultIsAccountingOnly(state, admitted)
}

// validateCompactRecoveredEvidenceReferenceShape checks one reference list
// against the selected lenses: canonical order (lenses, then refuter, then
// validator), valid bindings, one entry per lens and exactly one validator.
func validateCompactRecoveredEvidenceReferenceShape(selectedLenses []string, references []CompactRecoveredEvidenceReference) error {
	rank := map[CompactRole]int{CompactRoleLens: 0, CompactRoleRefuter: 1, CompactRoleTargetedValidator: 2}
	previousRank := -1
	previousLensOrder := -1
	seenOrders := map[int]bool{}
	seenTuples := map[string]bool{}
	validators := 0
	for _, reference := range references {
		roleRank, supported := rank[reference.Role]
		if !supported {
			return errors.New("recovered evidence reference has an unsupported role") // refusal:by-design world-action: a malformed recovered record can only be repaired by hand
		}
		if roleRank < previousRank || (reference.Role == CompactRoleLens && previousLensOrder >= 0 && reference.SelectedOrder <= previousLensOrder) {
			return errors.New("recovered evidence references are not canonically ordered") // refusal:by-design world-action: a malformed recovered record can only be repaired by hand
		}
		previousRank = roleRank
		if !validSHA256(reference.TargetIdentity) || !validSHA256(reference.CapturePhaseRevision) || !validSHA256(reference.ArtifactDigest) ||
			(reference.RequestHash != "" && !validSHA256(reference.RequestHash)) {
			return errors.New("recovered evidence reference binding is invalid") // refusal:by-design world-action: a malformed recovered record can only be repaired by hand
		}
		if reference.Role == CompactRoleLens {
			if reference.RequestHash != "" || reference.SelectedOrder < 0 || reference.SelectedOrder >= len(selectedLenses) ||
				selectedLenses[reference.SelectedOrder] != reference.Lens || seenOrders[reference.SelectedOrder] {
				return errors.New("recovered evidence lens reference is invalid") // refusal:by-design world-action: a malformed recovered record can only be repaired by hand
			}
			seenOrders[reference.SelectedOrder] = true
			previousLensOrder = reference.SelectedOrder
		} else {
			if reference.Lens != "" || reference.SelectedOrder != 0 || reference.RequestHash == "" {
				return errors.New("recovered evidence non-lens reference is invalid") // refusal:by-design world-action: a malformed recovered record can only be repaired by hand
			}
			if reference.Role == CompactRoleTargetedValidator {
				validators++
			}
		}
		tuple := strings.Join([]string{
			string(reference.Role), reference.Lens, strconv.Itoa(reference.SelectedOrder),
			reference.TargetIdentity, reference.CapturePhaseRevision, reference.RequestHash,
		}, "\x00")
		if seenTuples[tuple] {
			return errors.New("recovered evidence reference repeats an admitted role tuple") // refusal:by-design world-action: a malformed recovered record can only be repaired by hand
		}
		seenTuples[tuple] = true
	}
	if len(seenOrders) != len(selectedLenses) || validators != 1 {
		return errors.New("recovered evidence references do not cover the review and targeted validator") // refusal:by-design world-action: a malformed recovered record can only be repaired by hand
	}
	return nil
}

// validateCompactRecoveredEvidenceReferences requires the evidence to name
// every admitted predecessor result, in order, with one validator.
func validateCompactRecoveredEvidenceReferences(predecessor CompactState, evidence CompactRecoveredEvidence) error {
	if predecessor.Validate() != nil {
		return errors.New("recovered evidence predecessor is invalid") // refusal:by-design world-action: an invalid predecessor record can only be repaired by hand
	}
	references := evidence.AdmittedRoleReferences
	if evidence.PredecessorTargetIdentity != predecessor.InitialSnapshot.Identity ||
		len(references) != len(predecessor.AdmittedRoleResults) || len(references) == 0 {
		return errors.New("recovered evidence does not reference every admitted predecessor result") // refusal:by-design world-action: recovered evidence that misses predecessor results can only be rebuilt by a new recovery
	}
	if err := validateCompactRecoveredEvidenceReferenceShape(predecessor.SelectedLenses, references); err != nil {
		return err
	}
	validators := 0
	for index, admitted := range predecessor.AdmittedRoleResults {
		if !compactRecoveredEvidenceReferenceMatchesAdmittedRoleResult(references[index], admitted) {
			return errors.New("recovered evidence reference is stale, unordered, duplicated, or unknown") // refusal:by-design world-action: stale recovered evidence can only be rebuilt by a new recovery
		}
		if admitted.Role == CompactRoleTargetedValidator {
			validators++
		}
	}
	if validators != 1 {
		return errors.New("recovered evidence requires exactly one admitted targeted validator") // refusal:by-design world-action: a predecessor without one admitted validator cannot be recovered this way
	}
	return nil
}

// rebuildCompactRecoveredTargetedValidationRequest re-derives the targeted
// validation request of the predecessor's correction and checks that it
// still binds the admitted validator, the capture phase and the attempt.
func rebuildCompactRecoveredTargetedValidationRequest(predecessor CompactState, evidence CompactRecoveredEvidence) (TargetedValidationRequest, error) {
	if err := validateCompactRecoveredEvidenceReferences(predecessor, evidence); err != nil {
		return TargetedValidationRequest{}, err
	}
	var validator CompactAdmittedRoleResult
	for _, admitted := range predecessor.AdmittedRoleResults {
		if admitted.Role == CompactRoleTargetedValidator {
			validator = admitted
			break
		}
	}
	var attempt CompactCorrectionAttempt
	if count := len(predecessor.CorrectionAttempts); count > 0 {
		attempt = predecessor.CorrectionAttempts[count-1]
	}
	if len(predecessor.CorrectionAttempts) == 0 || validator.TargetIdentity != attempt.Snapshot.Identity ||
		validator.CapturePhaseRevision != predecessor.CapturePhaseRevision {
		return TargetedValidationRequest{}, errors.New("recovered evidence validator reference is stale") // refusal:by-design world-action: stale recovered evidence can only be rebuilt by a new recovery
	}
	request, err := targetedValidationRequestForCorrection(predecessor, validator.CapturePhaseRevision, attempt.Snapshot)
	if err != nil {
		return TargetedValidationRequest{}, err
	}
	if request.RequestHash != validator.RequestHash || request.RequestHash != attempt.TargetedValidationRequestHash ||
		request.ExpectedRevision != predecessor.CapturePhaseRevision ||
		request.TargetIdentity != predecessor.InitialSnapshot.Identity ||
		request.CorrectionTargetIdentity != attempt.Snapshot.Identity {
		return TargetedValidationRequest{}, errors.New("recovered evidence targeted validation request is stale")
	}
	return request, nil
}

// importCompactRecoveredEvidence moves the successor to validating with the
// predecessor's admitted results and correction outcome carried forward as
// accounting-only values. successor.Recovery must already be set.
func importCompactRecoveredEvidence(successor *CompactState, predecessor CompactState, evidence CompactRecoveredEvidence) {
	attempt := predecessor.CorrectionAttempts[len(predecessor.CorrectionAttempts)-1]
	setCompactStateExit(successor, StateValidating)
	successor.CurrentSnapshot = successor.InitialSnapshot
	successor.AdmittedRoleResults = cloneCompactAdmittedRoleResults(predecessor.AdmittedRoleResults)
	successor.FixFindingIDs = append([]string(nil), predecessor.FixFindingIDs...)
	proposed := attempt.ProposedLines
	actual := evidence.NativeCorrectionLines
	criteria := attempt.OriginalCriteria
	regression := attempt.CorrectionRegression
	successor.ProposedCorrectionLines = &proposed
	successor.ActualCorrectionLines = &actual
	successor.FixDeltaHash = attempt.FixDeltaHash
	successor.OriginalCriteria = &criteria
	successor.CorrectionRegression = &regression
	successor.EvidenceHash = ""
	successor.CorrectionAttempts = nil
	successor.CumulativeCorrectionLines = 0
	successor.Recovery.Evidence = &evidence
}

// validateCompactRecoveredEvidenceReferencesInSuccessor requires the
// successor to hold exactly the referenced entries, each accounting-only.
func validateCompactRecoveredEvidenceReferencesInSuccessor(successor CompactState, evidence CompactRecoveredEvidence) error {
	if len(successor.AdmittedRoleResults) != len(evidence.AdmittedRoleReferences) {
		return errors.New("recovered evidence does not retain exactly one admitted entry per reference") // refusal:by-design world-action: a successor that lost carried entries can only be rebuilt by a new recovery
	}
	for index, reference := range evidence.AdmittedRoleReferences {
		admitted := successor.AdmittedRoleResults[index]
		if !compactRecoveredEvidenceReferenceMatchesAdmittedRoleResult(reference, admitted) ||
			!compactAdmittedRoleResultIsAccountingOnly(successor, admitted) {
			return errors.New("recovered evidence reference does not resolve its canonical admitted entry") // refusal:by-design world-action: a successor whose carried entries drifted can only be rebuilt by a new recovery
		}
	}
	return nil
}

// validateCompactRecoveredEvidenceEdge checks a recovery successor that
// carries recovered evidence against its predecessor record.
func validateCompactRecoveredEvidenceEdge(predecessor CompactRecord, successor CompactState) error {
	previous := predecessor.State
	if successor.Recovery == nil || successor.Recovery.Evidence == nil ||
		!compactAccountingOnlyEscalation(previous) || !compactRecoveredEvidenceScopeMatches(previous, successor) {
		return errors.New("recovered evidence is not eligible for this predecessor and successor")
	}
	evidence := *successor.Recovery.Evidence
	attempt := previous.CorrectionAttempts[len(previous.CorrectionAttempts)-1]
	relation := classifyCompactTargetRelation(previous.InitialSnapshot, successor.InitialSnapshot, previous.GenesisPaths, compactTargetRelationEvidence{ExplicitScopeChange: true})
	if relation != (compactTargetRelation{Kind: compactTargetChangedScope, Paths: compactPathsSame}) ||
		evidence.Schema != CompactRecoveredEvidenceSchema ||
		evidence.Relation != string(compactTargetChangedScope) ||
		evidence.PathRelation != string(compactPathsSame) ||
		evidence.PredecessorTargetIdentity != previous.InitialSnapshot.Identity ||
		!cbNativeCorrectionLinesWithinBounds(previous, attempt, evidence.NativeCorrectionLines) {
		return errors.New("recovered evidence does not exactly bind the accounting-only predecessor")
	}
	if err := validateCompactRecoveredEvidenceReferences(previous, evidence); err != nil {
		return err
	}
	if !reflect.DeepEqual(successor.AdmittedRoleResults, previous.AdmittedRoleResults) {
		return errors.New("recovered evidence does not retain the canonical admitted predecessor entries exactly once") // refusal:by-design world-action: a successor that altered carried entries can only be rebuilt by a new recovery
	}
	if err := validateCompactRecoveredEvidenceReferencesInSuccessor(successor, evidence); err != nil {
		return err
	}
	request, err := rebuildCompactRecoveredTargetedValidationRequest(previous, evidence)
	if err != nil {
		return err
	}
	if !cbSuccessorPreservesAccountingOnlyImport(successor, previous, attempt, evidence) ||
		request.LineageID != previous.LineageID ||
		request.ExpectedRevision != previous.CapturePhaseRevision ||
		request.CorrectionCandidateTree != attempt.Snapshot.CandidateTree ||
		request.CorrectionTargetIdentity != attempt.Snapshot.Identity ||
		!equalStrings(request.CorrectionPaths, attempt.Snapshot.Paths) ||
		request.CorrectionPathsDigest != attempt.Snapshot.PathsDigest {
		return errors.New("recovered evidence does not preserve the exact accounting-only predecessor") // refusal:by-design world-action: a successor that drifted from its predecessor can only be rebuilt by a new recovery
	}
	return nil
}

// cbSuccessorPreservesAccountingOnlyImport checks that the successor holds
// exactly what importCompactRecoveredEvidence writes.
func cbSuccessorPreservesAccountingOnlyImport(successor, predecessor CompactState, attempt CompactCorrectionAttempt, evidence CompactRecoveredEvidence) bool {
	return successor.State == StateValidating &&
		snapshotsEqual(successor.CurrentSnapshot, successor.InitialSnapshot) &&
		equalStrings(successor.FixFindingIDs, predecessor.FixFindingIDs) &&
		successor.ProposedCorrectionLines != nil && *successor.ProposedCorrectionLines == attempt.ProposedLines &&
		successor.ActualCorrectionLines != nil && *successor.ActualCorrectionLines == evidence.NativeCorrectionLines &&
		successor.FixDeltaHash == attempt.FixDeltaHash &&
		successor.OriginalCriteria != nil && *successor.OriginalCriteria == attempt.OriginalCriteria &&
		successor.CorrectionRegression != nil && *successor.CorrectionRegression == attempt.CorrectionRegression &&
		successor.EvidenceHash == "" &&
		len(successor.CorrectionAttempts) == 0 &&
		successor.CumulativeCorrectionLines == 0
}
