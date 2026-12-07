package reviewtransaction

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"sort"
	"strings"
	"time"
)

// ErrCapturedReviewerResultSlotConflict reports that a role slot already holds
// different canonical bytes.
// refusal:by-design world-action: an occupied slot is immutable; the exit is a new review phase, not a command that overwrites it
var ErrCapturedReviewerResultSlotConflict = errors.New("captured reviewer result slot conflicts with different canonical bytes")

const (
	aaTargetedValidatorPassed = "passed"
	aaTargetedValidatorFailed = "failed"
	aaStoreLockRetryInterval  = 10 * time.Millisecond
)

// compactAdmittedReviewerResult is the lens role value: the subject, its
// admission and the canonical result payload without its trailing LF.
type compactAdmittedReviewerResult struct {
	Schema    string            `json:"schema"`
	Subject   ArtifactSubject   `json:"subject"`
	Admission ArtifactAdmission `json:"admission"`
	Result    json.RawMessage   `json:"result"`
}

// compactAdmittedRefuterValue is the refuter role value.
type compactAdmittedRefuterValue struct {
	Results []EvidenceResult `json:"results"`
}

// compactAdmittedTargetedValidatorValue is the targeted-validator role value.
type compactAdmittedTargetedValidatorValue struct {
	Outcome  string                            `json:"outcome"`
	Evidence *CompactTargetedValidatorEvidence `json:"evidence,omitempty"`
}

// CompactTargetedValidatorCheckEvidence is the concrete evidence behind one
// targeted-validator check.
type CompactTargetedValidatorCheckEvidence struct {
	Passed      bool         `json:"passed"`
	Evidence    []string     `json:"evidence"`
	Regressions []Regression `json:"regressions,omitempty"`
}

// CompactTargetedValidatorEvidence is the admitted evidence of one targeted
// validation request.
type CompactTargetedValidatorEvidence struct {
	TargetedValidationRequestHash string                                `json:"targeted_validation_request_hash"`
	CorrectionTargetIdentity      string                                `json:"correction_target_identity"`
	OriginalCriteria              CompactTargetedValidatorCheckEvidence `json:"original_criteria"`
	CorrectionRegression          CompactTargetedValidatorCheckEvidence `json:"correction_regression"`
	FollowUps                     []FollowUp                            `json:"follow_ups"`
}

// CompactEscalationEvidence explains why a lineage escalated.
type CompactEscalationEvidence struct {
	Cause           string           `json:"cause"`
	FindingIDs      []string         `json:"finding_ids"`
	RefuterOutcomes []EvidenceResult `json:"refuter_outcomes,omitempty"`
}

// CompactReviewerResultSlot is a transient view of a stored lens value.
type CompactReviewerResultSlot struct {
	Occupied bool
	Payload  []byte
	Digest   string
}

// CompactAdmittedReviewerCapture is the outcome of a lens capture or readback.
type CompactAdmittedReviewerCapture struct {
	LensResult
	Slot      CompactReviewerResultSlot
	Subject   ArtifactSubject
	Admission ArtifactAdmission
}

// CompactAdmittedReviewerResultRequest asks to admit and store one lens
// result.
type CompactAdmittedReviewerResultRequest struct {
	ExpectedRevision          string
	TargetIdentity            string
	FrozenContext             FrozenCandidateContext
	ArtifactSubject           ArtifactSubject
	Inspection                ArtifactInspection
	Result                    LensResult
	CandidateCausalFindingIDs []string
	RawPayload                []byte
	PreparePublication        func(CompactState) error
}

// CompactAdmittedRefuterResultRequest asks to store one refuter result.
type CompactAdmittedRefuterResultRequest struct {
	ExpectedRevision, TargetIdentity, RequestHash string
	Payload                                       []byte
	PreparePublication                            func(CompactState) error
}

// CompactAdmittedTargetedValidatorResultRequest asks to store one targeted
// validator result.
type CompactAdmittedTargetedValidatorResultRequest struct {
	ExpectedRequest    TargetedValidationRequest
	Payload            []byte
	Evidence           *CompactTargetedValidatorEvidence
	Validation         *ScopedValidationResult
	PreparePublication func(CompactState, TargetedValidationRequest) error
	Complete           func(*CompactState) error
}

// canonicalCompactRoleValue compacts a role value into a fresh buffer.
func canonicalCompactRoleValue(value []byte) (json.RawMessage, error) {
	var compacted bytes.Buffer
	if err := json.Compact(&compacted, value); err != nil {
		return nil, err
	}
	if compacted.Len() == 0 {
		// refusal:by-design world-action: an empty stored value is a producer defect fixed in code
		return nil, errors.New("admitted role value is empty")
	}
	return json.RawMessage(bytes.Clone(compacted.Bytes())), nil
}

// aaDecodeStrictCanonical decodes compacted JSON into target, refusing unknown
// fields and trailing values, and reports whether re-encoding target gives
// back the same bytes.
func aaDecodeStrictCanonical(compacted []byte, target any) (extra bool, canonical bool, err error) {
	decoder := json.NewDecoder(bytes.NewReader(compacted))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return false, false, err
	}
	var trailing json.RawMessage
	if decoder.Decode(&trailing) != io.EOF {
		return true, false, nil
	}
	encoded, err := json.Marshal(target)
	if err != nil {
		return false, false, fmt.Errorf("re-encode admitted value: %w", err)
	}
	return false, bytes.Equal(encoded, compacted), nil
}

// decodeCompactAdmittedRoleValue strictly decodes one canonical role value.
func decodeCompactAdmittedRoleValue(value []byte, target any) error {
	compacted, err := canonicalCompactRoleValue(value)
	if err != nil {
		return err
	}
	extra, canonical, err := aaDecodeStrictCanonical(compacted, target)
	if err != nil {
		return err
	}
	if extra {
		// refusal:by-design world-action: a stored value with two objects is a producer defect fixed in code
		return errors.New("admitted role value must contain exactly one object")
	}
	if !canonical {
		// refusal:by-design world-action: a non-canonical stored value is a producer defect fixed in code
		return errors.New("admitted role value is not canonical")
	}
	return nil
}

// decodeCompactAdmittedReviewerValue strictly decodes one lens envelope.
func decodeCompactAdmittedReviewerValue(value []byte) (compactAdmittedReviewerResult, error) {
	compacted, err := canonicalCompactRoleValue(value)
	if err != nil {
		return compactAdmittedReviewerResult{}, err
	}
	var envelope compactAdmittedReviewerResult
	extra, canonical, err := aaDecodeStrictCanonical(compacted, &envelope)
	if err != nil {
		return compactAdmittedReviewerResult{}, err
	}
	if extra {
		// refusal:by-design world-action: a stored envelope with two objects is a producer defect fixed in code
		return compactAdmittedReviewerResult{}, errors.New("admitted reviewer value must contain exactly one object")
	}
	if !canonical {
		// refusal:by-design world-action: a non-canonical stored envelope is a producer defect fixed in code
		return compactAdmittedReviewerResult{}, errors.New("admitted reviewer value is not canonical")
	}
	return envelope, nil
}

// decodeCompactAdmittedRefuterValue decodes a refuter value into a copy of
// its results.
func decodeCompactAdmittedRefuterValue(value []byte) ([]EvidenceResult, error) {
	var decoded compactAdmittedRefuterValue
	if err := decodeCompactAdmittedRoleValue(value, &decoded); err != nil || decoded.Results == nil {
		// refusal:by-design world-action: a malformed stored refuter value is a producer defect fixed in code
		return nil, errors.New("admitted refuter value is invalid")
	}
	return append([]EvidenceResult{}, decoded.Results...), nil
}

// decodeCompactAdmittedTargetedValidatorValue decodes a validator value.
func decodeCompactAdmittedTargetedValidatorValue(value []byte) (compactAdmittedTargetedValidatorValue, error) {
	var decoded compactAdmittedTargetedValidatorValue
	err := decodeCompactAdmittedRoleValue(value, &decoded)
	if err != nil || (decoded.Outcome != aaTargetedValidatorPassed && decoded.Outcome != aaTargetedValidatorFailed) {
		// refusal:by-design world-action: a malformed stored validator value is a producer defect fixed in code
		return compactAdmittedTargetedValidatorValue{}, errors.New("admitted targeted-validator value is invalid")
	}
	return decoded, nil
}

// aaRoleArtifactDigest is the artifact digest of a compact role value.
func aaRoleArtifactDigest(compacted []byte) string {
	return payloadSHA256(aaWithLF(compacted))
}

func aaWithLF(value []byte) []byte {
	out := make([]byte, 0, len(value)+1)
	out = append(out, value...)
	return append(out, '\n')
}

// aaLensSlotBinds reports whether state is the reviewing authority the lens
// subject was built for.
func aaLensSlotBinds(state CompactState, expectedRevision, target string, subject ArtifactSubject) bool {
	order := subject.SelectedOrder
	return state.State == StateReviewing && state.CapturePhaseRevision == expectedRevision &&
		state.InitialSnapshot.Identity == target &&
		order >= 0 && order < len(state.SelectedLenses) && state.SelectedLenses[order] == subject.Lens
}

// CaptureAdmittedReviewerResult admits one lens result against repository
// authority and stores it in its lens slot.
func (store CompactStore) CaptureAdmittedReviewerResult(ctx context.Context, request CompactAdmittedReviewerResultRequest) (CompactAdmittedReviewerCapture, error) {
	if ctx == nil {
		return CompactAdmittedReviewerCapture{}, errors.New("capture admitted reviewer result context is nil")
	}
	if err := ctx.Err(); err != nil {
		return CompactAdmittedReviewerCapture{}, err
	}
	subject := request.ArtifactSubject
	if !validSHA256(request.ExpectedRevision) || !validSHA256(request.TargetIdentity) || request.TargetIdentity != subject.TargetIdentity {
		// refusal:by-design world-action: the caller must pass the exact phase and target it read from status; a mismatch is a caller defect fixed in code
		return CompactAdmittedReviewerCapture{}, errors.New("capture admitted reviewer result requires an exact capture phase and target")
	}
	if err := ValidateArtifactSubject(subject); err != nil {
		return CompactAdmittedReviewerCapture{}, err
	}
	if subject.AuthorityRevision != request.ExpectedRevision || request.Result.Lens != subject.Lens {
		// refusal:by-design world-action: a result for another phase or lens is a caller defect fixed in code
		return CompactAdmittedReviewerCapture{}, errors.New("reviewer result does not bind the requested capture phase lens")
	}
	if len(request.RawPayload) == 0 || len(request.RawPayload) > compactReviewerResultSizeLimit {
		return CompactAdmittedReviewerCapture{}, errors.New("raw reviewer result is empty or outside the native size bound")
	}
	paths, err := canonicalPaths(request.Inspection.Paths)
	if err != nil {
		return CompactAdmittedReviewerCapture{}, err
	}
	inspection := ArtifactInspection{Status: request.Inspection.Status, Paths: paths, Reason: request.Inspection.Reason}
	result, err := CanonicalCompactLensResult(request.Result)
	if err != nil {
		return CompactAdmittedReviewerCapture{}, err
	}
	encoded, err := json.Marshal(compactProviderReviewerResult{
		SubjectHash: subject.SubjectHash, Inspection: inspection, Lens: subject.Lens,
		Findings: result.Findings, Evidence: result.Evidence,
	})
	if err != nil {
		return CompactAdmittedReviewerCapture{}, fmt.Errorf("encode canonical reviewer result: %w", err)
	}
	canonicalPayload := aaWithLF(encoded)

	record, err := store.LoadContext(ctx)
	if err != nil {
		return CompactAdmittedReviewerCapture{}, err
	}
	state := record.State
	if !aaLensSlotBinds(state, request.ExpectedRevision, request.TargetIdentity, subject) {
		// refusal:by-design world-action: the lineage moved past this capture phase; the exit is re-reading status and capturing for the current phase
		return CompactAdmittedReviewerCapture{}, errors.New("capture binding does not match the current reviewing authority")
	}
	frozen, err := (SnapshotBuilder{Repo: store.repo}).FrozenCandidateContext(ctx, state.InitialSnapshot)
	if err != nil {
		return CompactAdmittedReviewerCapture{}, err
	}
	rebuilt, err := NewArtifactSubject(state, request.ExpectedRevision, frozen, subject.Lens, subject.SelectedOrder, subject.CorrectionTargetIdentity)
	if err != nil {
		return CompactAdmittedReviewerCapture{}, err
	}
	if !reflect.DeepEqual(frozen, request.FrozenContext) {
		return CompactAdmittedReviewerCapture{}, errors.New("reviewer frozen context does not match repository authority")
	}
	if rebuilt != subject {
		// refusal:by-design world-action: a subject built from other authority is a caller defect fixed in code
		return CompactAdmittedReviewerCapture{}, errors.New("reviewer artifact subject does not match the frozen authority")
	}
	admitted, admission, err := AdmitArtifact(ctx, ArtifactAdmissionRequest{
		ExpectedSubject:           rebuilt,
		FrozenContext:             frozen,
		CanonicalSubjectHash:      rebuilt.SubjectHash,
		Inspection:                inspection,
		Result:                    result,
		CandidateCausalFindingIDs: request.CandidateCausalFindingIDs,
		RawPayload:                request.RawPayload,
		CanonicalPayload:          canonicalPayload,
	})
	if err != nil {
		return CompactAdmittedReviewerCapture{}, err
	}
	if len(admission.DowngradedCausalFindings) > 0 {
		canonicalPayload, err = CanonicalReviewerResultPayload(rebuilt.SubjectHash, inspection, admitted)
		if err != nil {
			return CompactAdmittedReviewerCapture{}, err
		}
	}
	envelope, err := json.Marshal(compactAdmittedReviewerResult{
		Schema:    AdmittedReviewerResultSchema,
		Subject:   rebuilt,
		Admission: admission,
		Result:    json.RawMessage(bytes.TrimSuffix(canonicalPayload, []byte{'\n'})),
	})
	if err != nil {
		return CompactAdmittedReviewerCapture{}, fmt.Errorf("encode admitted reviewer result: %w", err)
	}
	envelope = aaWithLF(envelope)
	if len(envelope) > compactReviewerResultSizeLimit {
		return CompactAdmittedReviewerCapture{}, errors.New("admitted reviewer result exceeds the native size bound")
	}
	value, err := canonicalCompactRoleValue(envelope)
	if err != nil {
		return CompactAdmittedReviewerCapture{}, err
	}
	entry := CompactAdmittedRoleResult{
		Role:                 CompactRoleLens,
		Lens:                 rebuilt.Lens,
		SelectedOrder:        rebuilt.SelectedOrder,
		TargetIdentity:       rebuilt.TargetIdentity,
		CapturePhaseRevision: request.ExpectedRevision,
		ArtifactDigest:       aaRoleArtifactDigest(value),
		ResultHash:           admission.ResultHash,
		Value:                value,
	}
	return store.mergeAdmittedLensResult(ctx, request.ExpectedRevision, request.TargetIdentity, rebuilt, admitted, admission, entry, request.PreparePublication)
}

// aaAcquireStoreLockWithin takes the store lock, retrying while another
// writer holds it until the maintenance lock timeout elapses.
func aaAcquireStoreLockWithin(path string) (*storeLock, error) {
	timeout := maintenanceLockTimeout
	deadline := time.Now().Add(timeout)
	for {
		lock, err := acquireStoreLock(path)
		if err == nil {
			return lock, nil
		}
		if !errors.Is(err, ErrConcurrentUpdate) {
			return nil, err
		}
		if !time.Now().Before(deadline) {
			return nil, &AuthorityLockTimeoutError{Timeout: timeout}
		}
		time.Sleep(aaStoreLockRetryInterval)
	}
}

// aaWithStoreLocks runs body under the read-maintenance hold and the store
// lock, releasing both on return.
func (store CompactStore) aaWithStoreLocks(ctx context.Context, body func() error) error {
	hold, err := store.acquireReadMaintenance(ctx)
	if err != nil {
		return err
	}
	if hold != nil {
		defer func() { _ = hold.Release() }()
	}
	lock, err := aaAcquireStoreLockWithin(store.lockPath)
	if err != nil {
		return err
	}
	defer func() { _ = lock.release() }()
	return body()
}

// aaWriteCompactState persists next as the authoritative record.
func (store CompactStore) aaWriteCompactState(next CompactState) error {
	_, payload, err := makeCompactRecord(next)
	if err != nil {
		return err
	}
	return writeAtomic(store.StatePath(), payload, 0o644)
}

// mergeAdmittedLensResult publishes one admitted lens value under the store
// lock, or replays an identical stored value without writing.
func (store CompactStore) mergeAdmittedLensResult(ctx context.Context, expectedRevision, target string, subject ArtifactSubject, admitted LensResult, admission ArtifactAdmission, entry CompactAdmittedRoleResult, prepare func(CompactState) error) (CompactAdmittedReviewerCapture, error) {
	var capture CompactAdmittedReviewerCapture
	err := store.aaWithStoreLocks(ctx, func() error {
		record, err := store.loadCompactRecordLocked()
		if err != nil {
			return err
		}
		state := record.State
		if !aaLensSlotBinds(state, expectedRevision, target, subject) || subject.AuthorityRevision != expectedRevision {
			// refusal:by-design world-action: the lineage moved past this capture phase; the exit is re-reading status and capturing for the current phase
			return errors.New("capture binding does not match the current reviewing authority")
		}
		for _, existing := range state.AdmittedRoleResults {
			if existing.Role != CompactRoleLens || existing.SelectedOrder != entry.SelectedOrder || existing.Lens != entry.Lens ||
				!compactAdmittedRoleResultCanSatisfyActiveCapture(state, existing) {
				continue
			}
			stored, err := canonicalCompactRoleValue(existing.Value)
			if err != nil {
				return fmt.Errorf("decode stored admitted role value: %w", err)
			}
			if existing.TargetIdentity != entry.TargetIdentity || existing.CapturePhaseRevision != entry.CapturePhaseRevision ||
				existing.RequestHash != entry.RequestHash || existing.ArtifactDigest != entry.ArtifactDigest ||
				existing.ResultHash != entry.ResultHash || !bytes.Equal(stored, entry.Value) {
				return ErrCapturedReviewerResultSlotConflict
			}
			capture = CompactAdmittedReviewerCapture{
				LensResult: admitted,
				Slot:       CompactReviewerResultSlot{Occupied: true, Payload: aaWithLF(stored), Digest: existing.ArtifactDigest},
				Subject:    subject,
				Admission:  admission,
			}
			return nil
		}
		if prepare != nil {
			if err := prepare(state); err != nil {
				return err
			}
		}
		next := cloneCompactStateInitialAtomicStart(state)
		results := append([]CompactAdmittedRoleResult{}, next.AdmittedRoleResults...)
		results = append(results, entry)
		sort.Slice(results, func(left, right int) bool {
			a, b := results[left], results[right]
			if a.Role != b.Role {
				return a.Role < b.Role
			}
			if a.Role == CompactRoleLens && a.SelectedOrder != b.SelectedOrder {
				return a.SelectedOrder < b.SelectedOrder
			}
			return a.Lens < b.Lens
		})
		next.AdmittedRoleResults = results
		if err := store.aaWriteCompactState(next); err != nil {
			return err
		}
		capture = CompactAdmittedReviewerCapture{
			LensResult: admitted,
			Slot:       CompactReviewerResultSlot{Occupied: true, Payload: aaWithLF(entry.Value), Digest: entry.ArtifactDigest},
			Subject:    subject,
			Admission:  admission,
		}
		return nil
	})
	if err != nil {
		return CompactAdmittedReviewerCapture{}, err
	}
	return capture, nil
}

// compactAdmittedReviewerCaptureFromSlot reads a stored lens value back and
// re-admits it against the frozen authority.
func compactAdmittedReviewerCaptureFromSlot(ctx context.Context, slot CompactReviewerResultSlot, frozen FrozenCandidateContext, subject ArtifactSubject) (CompactAdmittedReviewerCapture, error) {
	if !slot.Occupied {
		// refusal:by-design human-authority: a missing stored lens value needs a maintainer to decide whether the lineage is recoverable
		return CompactAdmittedReviewerCapture{}, errors.New("admitted reviewer result readback is missing")
	}
	envelope, err := decodeCompactAdmittedReviewerValue(slot.Payload)
	if err != nil {
		return CompactAdmittedReviewerCapture{}, fmt.Errorf("decode admitted reviewer result readback: %w", err)
	}
	if envelope.Schema != AdmittedReviewerResultSchema || envelope.Subject != subject ||
		envelope.Admission.Validate(subject, aaWithLF(envelope.Result)) != nil {
		// refusal:by-design human-authority: a stored lens value bound to other authority needs a maintainer to decide whether the lineage is recoverable
		return CompactAdmittedReviewerCapture{}, errors.New("admitted reviewer result readback does not match repository authority")
	}
	result, ok := reAdmitCompactReviewerResult(ctx, envelope, subject, frozen)
	if !ok {
		// refusal:by-design human-authority: a stored lens value that no longer admits needs a maintainer to decide whether the lineage is recoverable
		return CompactAdmittedReviewerCapture{}, errors.New("admitted reviewer result readback failed native re-admission")
	}
	return CompactAdmittedReviewerCapture{LensResult: result, Slot: slot, Subject: envelope.Subject, Admission: envelope.Admission}, nil
}

// ResolveAdmittedReviewerResult returns the admitted lens result stored for
// subject, re-admitted against repository authority.
func (store CompactStore) ResolveAdmittedReviewerResult(ctx context.Context, expectedRevision, targetIdentity string, frozen FrozenCandidateContext, subject ArtifactSubject) (LensResult, bool, error) {
	return store.resolveAdmittedReviewerResult(ctx, expectedRevision, targetIdentity, frozen, subject, nil)
}

func (store CompactStore) resolveAdmittedReviewerResult(ctx context.Context, expectedRevision, targetIdentity string, frozen FrozenCandidateContext, subject ArtifactSubject, expectedAdmission *ArtifactAdmission) (LensResult, bool, error) {
	if ctx == nil {
		return LensResult{}, false, errors.New("resolve admitted reviewer result context is nil")
	}
	if err := ctx.Err(); err != nil {
		return LensResult{}, false, err
	}
	if !validSHA256(expectedRevision) || !validSHA256(targetIdentity) || targetIdentity != subject.TargetIdentity || subject.AuthorityRevision != expectedRevision {
		return LensResult{}, false, errors.New("resolve admitted reviewer result requires an exact revision and target")
	}
	record, err := store.LoadContext(ctx)
	if err != nil {
		return LensResult{}, false, err
	}
	state := record.State
	if !aaLensSlotBinds(state, expectedRevision, targetIdentity, subject) {
		// refusal:by-design operator-knowledge: only the operator knows which phase they meant to resolve; status shows the current one
		return LensResult{}, false, errors.New("resolve binding does not match the current reviewing authority")
	}
	rebuiltFrozen, err := (SnapshotBuilder{Repo: store.repo}).FrozenCandidateContext(ctx, state.InitialSnapshot)
	if err != nil {
		return LensResult{}, false, err
	}
	rebuilt, err := NewArtifactSubject(state, expectedRevision, rebuiltFrozen, subject.Lens, subject.SelectedOrder, subject.CorrectionTargetIdentity)
	if err != nil {
		return LensResult{}, false, err
	}
	if !reflect.DeepEqual(rebuiltFrozen, frozen) || rebuilt != subject {
		return LensResult{}, false, errors.New("resolved reviewer result does not match repository authority")
	}
	for _, existing := range state.AdmittedRoleResults {
		if existing.Role != CompactRoleLens || existing.CapturePhaseRevision != expectedRevision ||
			existing.TargetIdentity != targetIdentity || existing.SelectedOrder != subject.SelectedOrder ||
			existing.Lens != subject.Lens || !compactAdmittedRoleResultCanSatisfyActiveCapture(state, existing) {
			continue
		}
		stored, err := canonicalCompactRoleValue(existing.Value)
		if err != nil {
			return LensResult{}, false, fmt.Errorf("decode stored admitted role value: %w", err)
		}
		slot := CompactReviewerResultSlot{Occupied: true, Payload: aaWithLF(stored), Digest: existing.ArtifactDigest}
		capture, err := compactAdmittedReviewerCaptureFromSlot(ctx, slot, frozen, subject)
		if err != nil {
			return LensResult{}, false, err
		}
		if expectedAdmission != nil && !reflect.DeepEqual(capture.Admission, *expectedAdmission) {
			// refusal:by-design world-action: a stored admission that differs from the expected one is a producer defect fixed in code
			return LensResult{}, false, errors.New("admitted reviewer result does not match repository authority")
		}
		return capture.LensResult, true, nil
	}
	return LensResult{}, false, nil
}

// mergeAdmittedNonLensRoleResult publishes one refuter or targeted-validator
// value under the store lock, or accepts an identical stored value.
func (store CompactStore) mergeAdmittedNonLensRoleResult(ctx context.Context, role CompactRole, expectedPhase, targetIdentity, requestHash string, payload []byte, prepare func(CompactState) error, validateCurrent func(CompactState) error, complete func(*CompactState) error) error {
	if ctx == nil {
		// refusal:by-design world-action: a nil context is a caller defect fixed in code
		return errors.New("capture admitted provider role result context is nil")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if (role != CompactRoleRefuter && role != CompactRoleTargetedValidator) ||
		!validSHA256(expectedPhase) || !validSHA256(targetIdentity) || !validSHA256(requestHash) ||
		len(payload) == 0 || len(payload) > compactReviewerResultSizeLimit || validateCurrent == nil {
		// refusal:by-design world-action: an unbound or unbounded role capture is a caller defect fixed in code
		return errors.New("capture admitted provider role result requires an exact role, phase, target, request, and bounded payload")
	}
	value, err := canonicalCompactRoleValue(payload)
	if err != nil {
		return err
	}
	entry := CompactAdmittedRoleResult{
		Role:                 role,
		TargetIdentity:       targetIdentity,
		CapturePhaseRevision: expectedPhase,
		RequestHash:          requestHash,
		ArtifactDigest:       aaRoleArtifactDigest(value),
		Value:                value,
	}
	return store.aaWithStoreLocks(ctx, func() error {
		record, err := store.loadCompactRecordLocked()
		if err != nil {
			return err
		}
		state := record.State
		if state.CapturePhaseRevision != expectedPhase {
			// refusal:by-design world-action: the lineage moved past this capture phase; the exit is re-reading status and capturing for the current phase
			return errors.New("provider role capture binding does not match the current authority")
		}
		if validateCurrent(state) != nil {
			// refusal:by-design world-action: the lineage no longer accepts this role result; the exit is re-reading status and capturing for the current phase
			return errors.New("provider role capture binding does not match the current authority")
		}
		for _, existing := range state.AdmittedRoleResults {
			if existing.Role != role || existing.CapturePhaseRevision != expectedPhase || existing.TargetIdentity != targetIdentity ||
				existing.RequestHash != requestHash || !compactAdmittedRoleResultCanSatisfyActiveCapture(state, existing) {
				continue
			}
			stored, err := canonicalCompactRoleValue(existing.Value)
			if err != nil {
				return fmt.Errorf("decode stored admitted provider role value: %w", err)
			}
			if existing.ArtifactDigest == entry.ArtifactDigest && bytes.Equal(stored, value) {
				return nil
			}
			return ErrCapturedReviewerResultSlotConflict
		}
		if prepare != nil {
			if err := prepare(state); err != nil {
				return err
			}
		}
		next := cloneCompactStateInitialAtomicStart(state)
		results := append([]CompactAdmittedRoleResult{}, next.AdmittedRoleResults...)
		results = append(results, entry)
		sort.Slice(results, func(left, right int) bool {
			if results[left].Role != results[right].Role {
				return results[left].Role < results[right].Role
			}
			return results[left].SelectedOrder < results[right].SelectedOrder
		})
		next.AdmittedRoleResults = results
		if complete != nil {
			if err := complete(&next); err != nil {
				return err
			}
		}
		return store.aaWriteCompactState(next)
	})
}

// CaptureAdmittedRefuterResult stores one refuter result for the current
// reviewing phase.
func (store CompactStore) CaptureAdmittedRefuterResult(ctx context.Context, request CompactAdmittedRefuterResultRequest) error {
	validateCurrent := func(state CompactState) error {
		if state.State != StateReviewing || state.InitialSnapshot.Identity != request.TargetIdentity {
			// refusal:by-design world-action: the lineage left the reviewing phase this refuter ran for; the exit is re-reading status
			return errors.New("refuter capture binding does not match the current reviewing authority")
		}
		return nil
	}
	return store.mergeAdmittedNonLensRoleResult(ctx, CompactRoleRefuter, request.ExpectedRevision, request.TargetIdentity,
		request.RequestHash, request.Payload, request.PreparePublication, validateCurrent, nil)
}

// targetedValidatorOutcome maps a scoped validation to its stored outcome.
func targetedValidatorOutcome(validation ScopedValidationResult) string {
	if validation.OriginalCriteria.Passed && validation.CorrectionRegression.Passed {
		return aaTargetedValidatorPassed
	}
	return aaTargetedValidatorFailed
}

// CaptureAdmittedTargetedValidatorResult stores one targeted-validator result
// for the current correction phase.
func (store CompactStore) CaptureAdmittedTargetedValidatorResult(ctx context.Context, request CompactAdmittedTargetedValidatorResultRequest) error {
	expected := request.ExpectedRequest
	if err := ValidateTargetedValidationRequest(expected); err != nil {
		return err
	}
	if request.Evidence == nil && request.Validation == nil {
		decoded, err := decodeCompactAdmittedTargetedValidatorValue(request.Payload)
		if err != nil {
			return err
		}
		if request.Complete != nil || decoded.Outcome == aaTargetedValidatorFailed {
			// refusal:by-design world-action: a terminal validator capture without canonical evidence is a caller defect fixed in code
			return errors.New("terminal targeted-validator capture requires canonical evidence and validation")
		}
	} else {
		if request.Evidence == nil || request.Validation == nil {
			// refusal:by-design world-action: evidence without its validation, or the reverse, is a caller defect fixed in code
			return errors.New("admitted targeted-validator evidence and validation must be supplied together")
		}
		if err := request.Evidence.Validate(expected, *request.Validation); err != nil {
			return err
		}
		decoded, err := decodeCompactAdmittedTargetedValidatorValue(request.Payload)
		if err != nil {
			return err
		}
		if decoded.Evidence == nil || !reflect.DeepEqual(*decoded.Evidence, *request.Evidence) ||
			decoded.Outcome != targetedValidatorOutcome(*request.Validation) {
			// refusal:by-design world-action: a payload that disagrees with its canonical evidence is a caller defect fixed in code
			return errors.New("admitted targeted-validator payload does not match canonical evidence")
		}
	}
	var prepare func(CompactState) error
	if request.PreparePublication != nil {
		prepare = func(state CompactState) error { return request.PreparePublication(state, expected) }
	}
	validateCurrent := func(state CompactState) error {
		if state.CapturePhaseRevision != expected.ExpectedRevision || state.InitialSnapshot.Identity != expected.TargetIdentity {
			// refusal:by-design world-action: the lineage left the correction phase this validator ran for; the exit is re-reading status
			return errors.New("targeted validator capture binding does not match the current correction authority")
		}
		if state.State == StateEscalated && aaHoldsExactValidatorResult(state, expected, request.Payload) {
			return nil
		}
		if state.State != StateCorrectionRequired || state.ProposedCorrectionLines == nil {
			// refusal:by-design world-action: the lineage left the correction phase this validator ran for; the exit is re-reading status
			return errors.New("targeted validator capture binding does not match the current correction authority")
		}
		return nil
	}
	return store.mergeAdmittedNonLensRoleResult(ctx, CompactRoleTargetedValidator, expected.ExpectedRevision,
		expected.CorrectionTargetIdentity, expected.RequestHash, request.Payload, prepare, validateCurrent, request.Complete)
}

// aaHoldsExactValidatorResult reports whether state already stores exactly
// this validator payload for the request.
func aaHoldsExactValidatorResult(state CompactState, request TargetedValidationRequest, payload []byte) bool {
	stored, found := state.AdmittedRoleResult(CompactRoleTargetedValidator, request.ExpectedRevision, request.CorrectionTargetIdentity, request.RequestHash)
	if !found {
		return false
	}
	storedValue, err := canonicalCompactRoleValue(stored)
	if err != nil {
		return false
	}
	value, err := canonicalCompactRoleValue(payload)
	return err == nil && bytes.Equal(storedValue, value)
}

// compactTargetedValidatorEvidenceHashForDomain is the facade digest of one
// validator check under the named domain.
func compactTargetedValidatorEvidenceHashForDomain(domain string, check CompactTargetedValidatorCheckEvidence) string {
	payload, _ := json.Marshal(check)
	hasher := sha256.New()
	hasher.Write([]byte("lsh.facade-" + domain + "/v1"))
	hasher.Write([]byte{0})
	hasher.Write(payload)
	return "sha256:" + hex.EncodeToString(hasher.Sum(nil))
}

// CheckDigests returns the facade digests of both validator checks.
func (evidence CompactTargetedValidatorEvidence) CheckDigests() (originalCriteria, correctionRegression string) {
	return compactTargetedValidatorEvidenceHashForDomain("original-criteria", evidence.OriginalCriteria),
		compactTargetedValidatorEvidenceHashForDomain("correction-regression", evidence.CorrectionRegression)
}

// Validate checks that the evidence binds request and validation and that
// every check carries concrete evidence.
func (evidence CompactTargetedValidatorEvidence) Validate(request TargetedValidationRequest, validation ScopedValidationResult) error {
	original, regression := evidence.CheckDigests()
	if evidence.TargetedValidationRequestHash != request.RequestHash ||
		evidence.CorrectionTargetIdentity != request.CorrectionTargetIdentity ||
		evidence.OriginalCriteria.Passed != validation.OriginalCriteria.Passed ||
		evidence.CorrectionRegression.Passed != validation.CorrectionRegression.Passed ||
		evidence.FollowUps == nil || !reflect.DeepEqual(evidence.FollowUps, validation.FollowUps) ||
		original != validation.OriginalCriteria.EvidenceHash || regression != validation.CorrectionRegression.EvidenceHash {
		// refusal:by-design world-action: evidence that does not hash to its validation is a producer defect fixed in code
		return errors.New("admitted targeted-validator evidence does not match its request and digests")
	}
	for _, check := range []CompactTargetedValidatorCheckEvidence{evidence.OriginalCriteria, evidence.CorrectionRegression} {
		if len(check.Evidence) == 0 {
			// refusal:by-design operator-knowledge: only the operator running the validator can supply what it observed
			return errors.New("admitted targeted-validator evidence is empty")
		}
		for _, line := range check.Evidence {
			if strings.TrimSpace(line) == "" {
				// refusal:by-design operator-knowledge: only the operator running the validator can supply what it observed
				return errors.New("admitted targeted-validator evidence is not concrete")
			}
		}
	}
	return nil
}

// AdmittedTargetedValidatorEvidence returns the evidence stored with the
// validator result of one request, if any.
func (state CompactState) AdmittedTargetedValidatorEvidence(phase, targetIdentity, requestHash string) (CompactTargetedValidatorEvidence, bool, error) {
	value, found := state.AdmittedRoleResult(CompactRoleTargetedValidator, phase, targetIdentity, requestHash)
	if !found {
		return CompactTargetedValidatorEvidence{}, false, nil
	}
	decoded, err := decodeCompactAdmittedTargetedValidatorValue(value)
	if err != nil || decoded.Evidence == nil {
		// refusal:by-design human-authority: a stored validator result without evidence needs a maintainer to decide how the lineage proceeds
		return CompactTargetedValidatorEvidence{}, true, errors.New("admitted targeted-validator value has no actionable evidence")
	}
	return *decoded.Evidence, true, nil
}

// RebuildAdmittedTargetedValidationRequest rebuilds the targeted validation
// request whose rejection escalated the lineage at revision.
func RebuildAdmittedTargetedValidationRequest(state CompactState, revision string) (TargetedValidationRequest, error) {
	if err := state.Validate(); err != nil {
		return TargetedValidationRequest{}, err
	}
	if state.State != StateEscalated || revision != state.CapturePhaseRevision || len(state.CorrectionAttempts) == 0 {
		// refusal:by-design operator-knowledge: only the operator knows which escalated correction they meant to replay; status shows the lineage state
		return TargetedValidationRequest{}, errors.New("admitted targeted-validator replay requires an escalated correction authority")
	}
	attempt := state.CorrectionAttempts[len(state.CorrectionAttempts)-1]
	request, err := targetedValidationRequestForCorrection(state, revision, attempt.Snapshot)
	if err != nil {
		return TargetedValidationRequest{}, err
	}
	evidence, found, err := state.AdmittedTargetedValidatorEvidence(request.ExpectedRevision, request.CorrectionTargetIdentity, request.RequestHash)
	if !found || err != nil {
		// refusal:by-design human-authority: an escalation without stored validator evidence needs a maintainer to decide how the lineage proceeds
		return TargetedValidationRequest{}, errors.New("admitted targeted-validator replay has no canonical evidence")
	}
	validation := ScopedValidationResult{
		LedgerIDs:                     state.FixFindingIDs,
		FollowUps:                     evidence.FollowUps,
		OriginalCriteria:              attempt.OriginalCriteria,
		CorrectionRegression:          attempt.CorrectionRegression,
		TargetedValidationRequestHash: attempt.TargetedValidationRequestHash,
		CorrectionTargetIdentity:      attempt.CorrectionTargetIdentity,
	}
	if request.RequestHash != attempt.TargetedValidationRequestHash || request.CorrectionTargetIdentity != attempt.CorrectionTargetIdentity ||
		evidence.Validate(request, validation) != nil {
		// refusal:by-design human-authority: stored validator evidence that does not bind the last correction needs a maintainer to decide how the lineage proceeds
		return TargetedValidationRequest{}, errors.New("admitted targeted-validator replay does not bind the terminal correction")
	}
	return request, nil
}

// RecordInconclusiveTargetedValidatorAttempt records one inconclusive
// validator attempt, replaying a digest already recorded.
func (store CompactStore) RecordInconclusiveTargetedValidatorAttempt(ctx context.Context, request TargetedValidationRequest, attemptDigest string) (bool, error) {
	if ctx == nil {
		// refusal:by-design world-action: a nil context is a caller defect fixed in code
		return false, errors.New("targeted validator attempt context is nil")
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	if ValidateTargetedValidationRequest(request) != nil || !validSHA256(attemptDigest) {
		// refusal:by-design world-action: an unbound attempt record is a caller defect fixed in code
		return false, errors.New("targeted validator attempt requires a valid request and digest")
	}
	replayed := false
	err := store.aaWithStoreLocks(ctx, func() error {
		record, err := store.loadCompactRecordLocked()
		if err != nil {
			return err
		}
		state := record.State
		if state.State != StateCorrectionRequired || state.ProposedCorrectionLines == nil ||
			state.CapturePhaseRevision != request.ExpectedRevision || state.InitialSnapshot.Identity != request.TargetIdentity {
			// refusal:by-design world-action: the lineage left the correction phase this validator ran for; the exit is re-reading status
			return errors.New("targeted validator attempt does not match the current correction phase")
		}
		for _, attempt := range state.TargetedValidatorAttempts {
			if attempt.AttemptDigest == attemptDigest {
				replayed = true
				return nil
			}
		}
		if len(state.TargetedValidatorAttempts) >= maxCompactTargetedValidatorAttempts {
			return ErrCompactTargetedValidatorAttemptsExhausted
		}
		next := cloneCompactStateInitialAtomicStart(state)
		attempts := append([]CompactTargetedValidatorAttempt{}, next.TargetedValidatorAttempts...)
		next.TargetedValidatorAttempts = append(attempts, CompactTargetedValidatorAttempt{
			CapturePhaseRevision: request.ExpectedRevision,
			TargetIdentity:       request.CorrectionTargetIdentity,
			RequestHash:          request.RequestHash,
			AttemptDigest:        attemptDigest,
			Outcome:              compactTargetedValidatorAttemptInconclusive,
		})
		return store.aaWriteCompactState(next)
	})
	if err != nil {
		return false, err
	}
	return replayed, nil
}

// EscalationEvidence explains why an escalated lineage stopped; it is nil for
// every other state.
func (state CompactState) EscalationEvidence() *CompactEscalationEvidence {
	if state.State != StateEscalated {
		return nil
	}
	ids := append([]string{}, state.FixFindingIDs...)
	if count := len(state.CorrectionAttempts); count > 0 {
		last := state.CorrectionAttempts[count-1]
		if !last.OriginalCriteria.Passed || !last.CorrectionRegression.Passed {
			return &CompactEscalationEvidence{Cause: "targeted_validator_rejected", FindingIDs: ids}
		}
	}
	if state.CumulativeCorrectionLines > state.CorrectionBudget ||
		(state.ProposedCorrectionLines != nil && state.CumulativeCorrectionLines+*state.ProposedCorrectionLines > state.CorrectionBudget) {
		return &CompactEscalationEvidence{Cause: "correction_budget_exceeded", FindingIDs: ids}
	}
	if view, err := state.CompactReviewView(); err == nil {
		fix := stringSet(view.FixFindingIDs)
		var unresolved []string
		for _, finding := range view.Findings {
			if _, blocks := fix[finding.ID]; blocks || view.Outcomes[finding.ID] != OutcomeInconclusive {
				continue
			}
			unresolved = append(unresolved, finding.ID)
		}
		if len(unresolved) > 0 {
			sort.Strings(unresolved)
			evidence := &CompactEscalationEvidence{Cause: aaUnresolvedCause(view, unresolved), FindingIDs: unresolved}
			if len(view.RefuterOutcomes) > 0 {
				evidence.RefuterOutcomes = append([]EvidenceResult{}, view.RefuterOutcomes...)
			}
			return evidence
		}
	}
	return &CompactEscalationEvidence{Cause: "unresolved_severe_findings", FindingIDs: ids}
}

// aaUnresolvedCause names why the unresolved findings of a view stayed open.
func aaUnresolvedCause(view CompactReviewView, unresolved []string) string {
	refuted := map[string]struct{}{}
	for _, outcome := range view.RefuterOutcomes {
		refuted[outcome.FindingID] = struct{}{}
	}
	for _, id := range unresolved {
		if classification, ok := view.Classifications[id]; ok && classification.Causality == CausalUnknown {
			return "unknown_causality"
		}
	}
	for _, id := range unresolved {
		if classification, ok := view.Classifications[id]; ok && classification.Class == EvidenceInsufficient {
			return "insufficient_evidence"
		}
	}
	for _, id := range unresolved {
		if classification, ok := view.Classifications[id]; ok && classification.Class == EvidenceInferential {
			if _, has := refuted[id]; !has {
				return "missing_refuter_outcome"
			}
		}
	}
	return "unresolved_severe_findings"
}
