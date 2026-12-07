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
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"time"
)

// ---------------------------------------------------------------------------
// Constants, sentinels and package variables
// ---------------------------------------------------------------------------

const (
	compactRecordSchema = "lsh.review-state-record/v2"

	compactMaxAdmittedRoleResults = 6
	compactNonRoleStateSizeLimit  = 7 << 20
	compactRecordSizeLimit        = 32 << 20
)

// File names a lineage directory can hold. The store writes only the state
// file; the other two are written by other parts of the package and are
// named here so every lineage artifact is declared in one place.
const (
	compactStateFileName           = "review-state.json"
	compactReceiptFileName         = "review-receipt.json"
	compactFinalizeJournalFileName = "finalize-attempt-journal.json"
)

// compactStartLockTimeout bounds how long atomic START waits for the store
// lock; compactStartLockPollInterval is the retry period. Tests reassign both.
var compactStartLockTimeout = 2 * time.Second
var compactStartLockPollInterval = 25 * time.Millisecond

const compactRecoveryAuthorizationSchema = "lsh.review-recovery-authorization/v1"

// ReleaseScopeRecoveryAuthorization is the fixed authorization value that
// selects a release-scope recovery.
const ReleaseScopeRecoveryAuthorization = "lsh.release-scope-recovery/v1"

// retiredRecoveryFinalVerificationRetry is a recovery disposition earlier
// releases persisted; it is recognized only by forensic classification.
const retiredRecoveryFinalVerificationRetry RecoveryDisposition = "final_verification_retry"

const (
	compactTraceFailureMkdir = "mkdir_failed"
	compactTraceFailureOpen  = "open_failed"
	compactTraceFailureWrite = "write_failed"
	compactTraceFailureSync  = "sync_failed"
	compactTraceFailureClose = "close_failed"
)

// compactCorrectionTargetClaim is how a requested START relates to an
// existing correction-required lineage.
type compactCorrectionTargetClaim uint8

const (
	compactCorrectionTargetUnclaimed compactCorrectionTargetClaim = iota
	compactCorrectionTargetResume
	compactCorrectionTargetBlocked
	compactCorrectionTargetRecover
)

var (
	errCompactRecoveryTargetUnchanged           = errors.New("escalated recovery successor target has not changed")
	errCompactApprovedRecoveryScopeUnchanged    = errors.New("approved predecessor scope has not changed")
	errCompactRecoveryPredecessorNotInvalidated = errors.New("recovery requires an invalidated predecessor")
)

// ErrCompactRecoveryAuthorizationInexact reports a recovery whose maintainer
// authorization does not equal the binding the store derives.
var ErrCompactRecoveryAuthorizationInexact = errors.New("escalated recovery requires an exact maintainer authorization binding")

// ErrCompactAuthorityFromNewerRelease reports a record carrying a field this
// build does not know and has never retired.
var ErrCompactAuthorityFromNewerRelease = errors.New("this compact review authority was written by a newer lsh than the one reading it, which cannot parse it; " +
	"upgrade the reading lsh to at least the build that wrote this authority")

// RecoveryTargetUnchanged reports whether err is the escalated recovery
// refusal for an unchanged target.
func RecoveryTargetUnchanged(err error) bool {
	return err != nil && errors.Is(err, errCompactRecoveryTargetUnchanged)
}

// ApprovedRecoveryScopeUnchanged reports whether err is the approved recovery
// refusal for an unchanged scope.
func ApprovedRecoveryScopeUnchanged(err error) bool {
	return err != nil && errors.Is(err, errCompactApprovedRecoveryScopeUnchanged)
}

// RecoveryPredecessorNotInvalidated reports whether err is the invalidated
// recovery refusal for a predecessor that is not invalidated.
func RecoveryPredecessorNotInvalidated(err error) bool {
	return err != nil && errors.Is(err, errCompactRecoveryPredecessorNotInvalidated)
}

// compactRetiredStateFieldPaths lists the dot paths of state fields earlier
// releases persisted and this build no longer decodes.
var compactRetiredStateFieldPaths = map[string]struct{}{
	"candidate_artifact_required":       {},
	"zero_edit_escalation":              {},
	"lens_results":                      {},
	"findings":                          {},
	"classifications":                   {},
	"outcomes":                          {},
	"follow_ups":                        {},
	"risk_source":                       {},
	"recovery.review_start":             {},
	"result_dispositions":               {},
	"result_reopens.quarantined":        {},
	"result_reopens.retained":           {},
	"result_reopens.authorized_lenses":  {},
	"recovery.final_verification_retry": {},
}

// ---------------------------------------------------------------------------
// Types
// ---------------------------------------------------------------------------

// CompactRecord is the persisted envelope around one compact state.
type CompactRecord struct {
	Schema   string       `json:"schema"`
	Revision string       `json:"revision"`
	State    CompactState `json:"state"`
}

// historicalCompactForensicRecord is the read-only fingerprint of a record
// written under a retired snapshot identity formula.
type historicalCompactForensicRecord struct {
	RawDigest            string
	PredecessorLineageID string
}

// CompactStore is a handle on one lineage directory of the compact store.
type CompactStore struct {
	Dir                 string
	lineageID           string
	repo                string
	lockPath            string
	maintenanceLockPath string
	// TracePath, when set, receives one diagnostic line per committed write.
	TracePath string
	// TraceOutcome, when set, receives the trace result of the last write.
	TraceOutcome *CompactTraceOutcome
}

// CompactAtomicStartRequest asks for an exact create-or-replay START.
type CompactAtomicStartRequest struct {
	State     CompactState
	Binding   CompactAtomicStartBinding
	TracePath string
}

// CompactAtomicStartResult is the record START created or replayed.
type CompactAtomicStartResult struct {
	Record       CompactRecord
	Replayed     bool
	TraceOutcome *CompactTraceOutcome
}

// CompactRecoveryRequest asks for a recovery successor of one predecessor.
type CompactRecoveryRequest struct {
	PredecessorLineageID        string
	ExpectedPredecessorRevision string
	Successor                   CompactState
	Disposition                 RecoveryDisposition
	Reason                      string
	Actor                       string
	RecoveredAt                 time.Time
	MaintainerAuthorization     string
}

// CompactTraceEntry is one line of the diagnostic trace.
type CompactTraceEntry struct {
	Operation        string `json:"operation"`
	PreviousRevision string `json:"previous_revision,omitempty"`
	Revision         string `json:"revision"`
	State            State  `json:"state"`
	RecordedAt       string `json:"recorded_at"`
}

// CompactTraceOutcome reports whether a trace line reached disk.
type CompactTraceOutcome struct {
	Persisted  bool
	ErrorClass string
	Revision   string
	Operation  string
}

// Identity names the trace event independently of whether it persisted.
func (outcome CompactTraceOutcome) Identity() string {
	return stPlainDigest([]byte("lsh.compact-trace-entry/v1\n" + outcome.Operation + "\n" + outcome.Revision))
}

// compactAuthorityScan is every lineage of a repository: readable records
// and their stores keyed by lineage, and the lineages whose load failed.
type compactAuthorityScan struct {
	records    map[string]CompactRecord
	stores     map[string]CompactStore
	unreadable map[string]error
}

// tolerantCompactStateView is a record decoded after its retired fields were
// removed.
type tolerantCompactStateView struct {
	schema, revision              string
	state                         CompactState
	retiredResultReopenSlots      bool
	retiredFinalVerificationRetry bool
}

// CompactAtomicStartConflictError refuses an atomic START that does not match
// the lineage already present.
type CompactAtomicStartConflictError struct {
	LineageID string
	Field     string
}

func (e *CompactAtomicStartConflictError) Error() string {
	return fmt.Sprintf("compact atomic START conflicts with active lineage %q on immutable field %q", e.LineageID, e.Field)
}

// CompactAtomicStartCorruptionError reports an existing record START could
// not parse.
type CompactAtomicStartCorruptionError struct {
	LineageID string
	Cause     error
}

func (e *CompactAtomicStartCorruptionError) Error() string {
	return fmt.Sprintf("compact atomic START cannot read existing lineage %q: %v", e.LineageID, e.Cause)
}

func (e *CompactAtomicStartCorruptionError) Unwrap() error { return e.Cause }

// CompactRecoveryAuthorizationInexactError carries what a maintainer needs to
// produce the exact recovery authorization binding.
type CompactRecoveryAuthorizationInexactError struct {
	Projection     Projection
	TargetIdentity string
	Repairable     bool
}

func (e *CompactRecoveryAuthorizationInexactError) Error() string {
	projection := e.Projection
	if projection == "" {
		projection = ProjectionWorkspace
	}
	return fmt.Sprintf("%s (projection=%s target_identity=%s)", ErrCompactRecoveryAuthorizationInexact.Error(), projection, e.TargetIdentity)
}

func (e *CompactRecoveryAuthorizationInexactError) Unwrap() error {
	return ErrCompactRecoveryAuthorizationInexact
}

// compactTraceWriteError classifies a trace failure by the step that failed.
type compactTraceWriteError struct {
	class string
	cause error
}

func (e *compactTraceWriteError) Error() string {
	return fmt.Sprintf("review trace %s: %v", e.class, e.cause)
}

func (e *compactTraceWriteError) Unwrap() error { return e.cause }

// ---------------------------------------------------------------------------
// Digests
// ---------------------------------------------------------------------------

func stPlainDigest(payload []byte) string {
	sum := sha256.Sum256(payload)
	return "sha256:" + hex.EncodeToString(sum[:])
}

func stDomainDigest(domain string, payload []byte) string {
	hash := sha256.New()
	hash.Write([]byte(domain))
	hash.Write([]byte{0})
	hash.Write(payload)
	return "sha256:" + hex.EncodeToString(hash.Sum(nil))
}

// compactStateRevision is the record revision of a compact state encoding.
func compactStateRevision(statePayload []byte) string {
	return stDomainDigest("lsh.review-state/v2", statePayload)
}

// ---------------------------------------------------------------------------
// Record envelope and bounds
// ---------------------------------------------------------------------------

func validateCompactRoleResultBounds(values []CompactAdmittedRoleResult) error {
	if len(values) > compactMaxAdmittedRoleResults {
		return errors.New("compact review state has more than six admitted role values") // refusal:by-design world-action: the role value count is a fixed format bound; the exit is to repair the writer, not a command
	}
	for _, value := range values {
		if len(value.Value) > compactReviewerResultSizeLimit {
			return errors.New("compact admitted role value exceeds the four MiB limit") // refusal:by-design world-action: the role value size is a fixed format bound; the exit is a smaller reviewer result
		}
	}
	return nil
}

func validateCompactNonRoleStateBounds(state CompactState) error {
	measured := cloneCompactStateInitialAtomicStart(state)
	measured.AdmittedRoleResults = nil
	payload, err := json.Marshal(measured)
	if err != nil {
		return err
	}
	if len(payload) > compactNonRoleStateSizeLimit {
		return errors.New("compact non-role state exceeds the seven MiB limit") // refusal:by-design world-action: the non-role state size is a fixed format bound; the exit is smaller frozen inputs
	}
	return nil
}

func validateCompactRecordWritePayload(payload []byte) error {
	if len(payload) > compactRecordSizeLimit {
		return errors.New("compact review state record exceeds the 32 MiB limit") // refusal:by-design world-action: the record size is a fixed format bound; the exit is smaller frozen inputs
	}
	return nil
}

// makeCompactRecord checks the bounds, derives the revision and renders the
// exact file bytes of a record.
func makeCompactRecord(state CompactState) (CompactRecord, []byte, error) {
	if err := validateCompactRoleResultBounds(state.AdmittedRoleResults); err != nil {
		return CompactRecord{}, nil, err
	}
	if err := validateCompactNonRoleStateBounds(state); err != nil {
		return CompactRecord{}, nil, err
	}
	statePayload, err := json.Marshal(state)
	if err != nil {
		return CompactRecord{}, nil, err
	}
	record := CompactRecord{Schema: compactRecordSchema, Revision: compactStateRevision(statePayload), State: state}
	payload, err := json.MarshalIndent(record, "", "  ")
	if err != nil {
		return CompactRecord{}, nil, err
	}
	payload = append(payload, '\n')
	if err := validateCompactRecordWritePayload(payload); err != nil {
		return CompactRecord{}, nil, err
	}
	return record, payload, nil
}

// CompactRevisionForState returns the record revision a write of state would
// produce, without writing anything.
func CompactRevisionForState(state CompactState) (string, error) {
	record, _, err := makeCompactRecord(state)
	if err != nil {
		return "", err
	}
	return record.Revision, nil
}

// ---------------------------------------------------------------------------
// Strict and tolerant decoding
// ---------------------------------------------------------------------------

func readCompactRecordPayload(path string) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	payload, err := io.ReadAll(io.LimitReader(file, compactRecordSizeLimit+1))
	if err != nil {
		return nil, err
	}
	if len(payload) > compactRecordSizeLimit {
		return nil, errors.New("compact review state record exceeds the 32 MiB limit") // refusal:by-design world-action: the record size is a fixed format bound; the exit is to inspect or abandon the oversized record
	}
	return payload, nil
}

// parseCompactRecord decodes and verifies one record. lineageID, when not
// empty, must be the lineage of the directory the record was read from.
func parseCompactRecord(payload []byte, lineageID string) (CompactRecord, error) {
	var record CompactRecord
	retired := false
	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&record); err != nil {
		switch {
		case retiredCompactFieldError(err):
			view, viewErr := decodeTolerantCompactStateView(payload)
			if viewErr != nil {
				return CompactRecord{}, fmt.Errorf("compact review state %q: strict decode: %w; historical compatibility: %v", lineageID, err, viewErr)
			}
			record = CompactRecord{Schema: view.schema, Revision: view.revision, State: view.state}
			retired = true
		case compactAuthorityFromNewerRelease(err):
			return CompactRecord{}, fmt.Errorf("%w: %v", ErrCompactAuthorityFromNewerRelease, err)
		default:
			return CompactRecord{}, err
		}
	}
	if !retired {
		var trailing json.RawMessage
		if err := decoder.Decode(&trailing); err != io.EOF {
			return CompactRecord{}, errors.New("multiple JSON values in compact review state")
		}
	}
	if record.Schema != compactRecordSchema || !validSHA256(record.Revision) {
		return CompactRecord{}, errors.New("invalid compact review state record")
	}
	if err := record.State.Validate(); err != nil {
		forensic, historical := forensicHistoricalCompactRecord(payload, lineageID)
		return CompactRecord{}, &CompactSemanticStateError{
			LineageID:                       record.State.LineageID,
			State:                           record.State.State,
			Problem:                         err.Error(),
			OutdatedIdentity:                historical,
			PriorSchemaPredecessorLineageID: forensic.PredecessorLineageID,
		}
	}
	if retired {
		// refusal:by-design world-action: a record carrying retired fields is history of an earlier release; the exit is to abandon it, not to load it
		return CompactRecord{}, fmt.Errorf("compact review state %q carries fields retired before this build and can no longer be loaded", record.State.LineageID)
	}
	if lineageID != "" && record.State.LineageID != lineageID {
		return CompactRecord{}, errors.New("compact state lineage does not match its directory")
	}
	rebuilt, _, err := makeCompactRecord(record.State)
	if err != nil || rebuilt.Revision != record.Revision {
		return CompactRecord{}, errors.New("compact review state checksum mismatch")
	}
	return record, nil
}

// retiredCompactFieldError reports a strict decode failure on a field name
// that ends one of the retired paths.
func retiredCompactFieldError(err error) bool {
	if err == nil {
		return false
	}
	message := err.Error()
	if !strings.Contains(message, "unknown field") {
		return false
	}
	for path := range compactRetiredStateFieldPaths {
		segments := strings.Split(path, ".")
		if strings.Contains(message, `"`+segments[len(segments)-1]+`"`) {
			return true
		}
	}
	return false
}

// compactAuthorityFromNewerRelease reports a strict decode failure on a
// field name this build has never known.
func compactAuthorityFromNewerRelease(err error) bool {
	return err != nil && strings.Contains(err.Error(), "unknown field") && !retiredCompactFieldError(err)
}

func stSortedRetiredPaths() []string {
	paths := make([]string, 0, len(compactRetiredStateFieldPaths))
	for path := range compactRetiredStateFieldPaths {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	return paths
}

// decodeTolerantCompactStateView decodes a record after removing every
// retired field from its state, and verifies the revision over the state
// bytes exactly as stored.
func decodeTolerantCompactStateView(payload []byte) (tolerantCompactStateView, error) {
	var envelope struct {
		Schema   string          `json:"schema"`
		Revision string          `json:"revision"`
		State    json.RawMessage `json:"state"`
	}
	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&envelope); err != nil {
		return tolerantCompactStateView{}, err
	}
	var trailing json.RawMessage
	if err := decoder.Decode(&trailing); err != io.EOF {
		return tolerantCompactStateView{}, errors.New("multiple JSON values in compact review state")
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(envelope.State, &fields); err != nil {
		return tolerantCompactStateView{}, err
	}
	view := tolerantCompactStateView{schema: envelope.Schema, revision: envelope.Revision}
	for _, path := range stSortedRetiredPaths() {
		deleted, err := deleteRetiredCompactField(fields, strings.Split(path, "."))
		if err != nil {
			return tolerantCompactStateView{}, err
		}
		if !deleted {
			continue
		}
		if strings.HasPrefix(path, "result_reopens.") {
			view.retiredResultReopenSlots = true
		}
		if path == "recovery.final_verification_retry" {
			view.retiredFinalVerificationRetry = true
		}
	}
	remaining, err := json.Marshal(fields)
	if err != nil {
		return tolerantCompactStateView{}, err
	}
	stateDecoder := json.NewDecoder(bytes.NewReader(remaining))
	stateDecoder.DisallowUnknownFields()
	if err := stateDecoder.Decode(&view.state); err != nil {
		return tolerantCompactStateView{}, err
	}
	var compacted bytes.Buffer
	if err := json.Compact(&compacted, envelope.State); err != nil {
		return tolerantCompactStateView{}, err
	}
	sum := sha256.Sum256(append([]byte(CompactStateSchema+"\x00"), compacted.Bytes()...))
	if "sha256:"+hex.EncodeToString(sum[:]) != envelope.Revision {
		return tolerantCompactStateView{}, errors.New("compact review state checksum mismatch")
	}
	return view, nil
}

// deleteRetiredCompactField removes the field at path, descending through
// objects and through arrays of objects. It reports whether anything was
// removed; a parent value is re-encoded only in that case.
func deleteRetiredCompactField(fields map[string]json.RawMessage, path []string) (bool, error) {
	value, present := fields[path[0]]
	if !present {
		return false, nil
	}
	if len(path) == 1 {
		delete(fields, path[0])
		return true, nil
	}
	var object map[string]json.RawMessage
	objectErr := json.Unmarshal(value, &object)
	if objectErr == nil {
		deleted, err := deleteRetiredCompactField(object, path[1:])
		if err != nil || !deleted {
			return false, err
		}
		encoded, err := json.Marshal(object)
		if err != nil {
			return false, err
		}
		fields[path[0]] = encoded
		return true, nil
	}
	var elements []json.RawMessage
	if err := json.Unmarshal(value, &elements); err != nil {
		return false, objectErr
	}
	deletedAny := false
	for index, element := range elements {
		var member map[string]json.RawMessage
		if err := json.Unmarshal(element, &member); err != nil {
			return false, err
		}
		deleted, err := deleteRetiredCompactField(member, path[1:])
		if err != nil {
			return false, err
		}
		if !deleted {
			continue
		}
		encoded, err := json.Marshal(member)
		if err != nil {
			return false, err
		}
		elements[index] = encoded
		deletedAny = true
	}
	if !deletedAny {
		return false, nil
	}
	encoded, err := json.Marshal(elements)
	if err != nil {
		return false, err
	}
	fields[path[0]] = encoded
	return true, nil
}

// ---------------------------------------------------------------------------
// Forensic prior-schema classification
// ---------------------------------------------------------------------------

// retiredCompactSnapshotIdentity recomputes a snapshot identity with the
// formula releases before the identity purification used.
func retiredCompactSnapshotIdentity(snapshot Snapshot) string {
	hash := sha256.New()
	switch {
	case snapshot.Kind == TargetBaseWorkspaceOverlay:
		hash.Write([]byte("lsh.review-snapshot/base-workspace-overlay/v1\x00"))
	case snapshot.Projection == ProjectionStaged:
		hash.Write([]byte("lsh.review-snapshot/v2\x00"))
	default:
		hash.Write([]byte("lsh.review-snapshot/v1\x00"))
	}
	values := []string{string(snapshot.Kind), snapshot.BaseTree, snapshot.CandidateTree, snapshot.PathsDigest, snapshot.IntendedUntrackedProof}
	if snapshot.Projection == ProjectionStaged {
		values = []string{string(snapshot.Kind), string(snapshot.Projection), snapshot.BaseTree, snapshot.CandidateTree, snapshot.PathsDigest, snapshot.IntendedUntrackedProof}
	}
	for _, value := range values {
		writeLengthPrefixed(hash, []byte(value))
	}
	for _, path := range snapshot.IntendedUntracked {
		writeLengthPrefixed(hash, []byte(path))
	}
	for _, id := range snapshot.LedgerIDs {
		writeLengthPrefixed(hash, []byte(id))
	}
	return "sha256:" + hex.EncodeToString(hash.Sum(nil))
}

func stRemintSnapshotIdentity(snapshot Snapshot) string {
	return snapshotIdentityForProjection(snapshot.Kind, snapshot.Projection, snapshot.BaseTree, snapshot.CandidateTree,
		snapshot.PathsDigest, snapshot.IntendedUntrackedProof, snapshot.IntendedUntracked, snapshot.LedgerIDs)
}

// forensicHistoricalCompactRecord proves, read-only, that a record is intact
// history written under the retired identity formula. It never yields
// authority.
func forensicHistoricalCompactRecord(payload []byte, lineageID string) (historicalCompactForensicRecord, bool) {
	view, err := decodeTolerantCompactStateView(payload)
	if err != nil || view.schema != compactRecordSchema || !validSHA256(view.revision) || view.state.LineageID != lineageID {
		return historicalCompactForensicRecord{}, false
	}
	predecessor := ""
	if view.state.Recovery != nil {
		predecessor = view.state.Recovery.PredecessorLineageID
	}

	state := view.state
	reminted := map[string]string{}
	for _, snapshot := range []*Snapshot{&state.InitialSnapshot, &state.CurrentSnapshot} {
		if snapshot.Identity != retiredCompactSnapshotIdentity(*snapshot) {
			return historicalCompactForensicRecord{}, false
		}
		fresh := stRemintSnapshotIdentity(*snapshot)
		reminted[snapshot.Identity] = fresh
		snapshot.Identity = fresh
	}

	if state.CorrectionAttempts != nil {
		attempts := make([]CompactCorrectionAttempt, len(state.CorrectionAttempts))
		copy(attempts, state.CorrectionAttempts)
		for index := range attempts {
			snapshot := &attempts[index].Snapshot
			if fresh, seen := reminted[snapshot.Identity]; seen {
				snapshot.Identity = fresh
			} else if snapshot.Identity == retiredCompactSnapshotIdentity(*snapshot) {
				fresh := stRemintSnapshotIdentity(*snapshot)
				reminted[snapshot.Identity] = fresh
				snapshot.Identity = fresh
			}
		}
		for index := range attempts {
			if fresh, seen := reminted[attempts[index].CorrectionTargetIdentity]; seen {
				attempts[index].CorrectionTargetIdentity = fresh
			}
		}
		state.CorrectionAttempts = attempts
	}
	if state.ResultReopens != nil {
		reopens := make([]CompactResultReopen, len(state.ResultReopens))
		copy(reopens, state.ResultReopens)
		for index := range reopens {
			if fresh, seen := reminted[reopens[index].TargetIdentity]; seen {
				reopens[index].TargetIdentity = fresh
			}
		}
		state.ResultReopens = reopens
	}

	if !forensicRemintedStateValid(state, view) {
		return historicalCompactForensicRecord{}, false
	}
	return historicalCompactForensicRecord{RawDigest: stPlainDigest(payload), PredecessorLineageID: predecessor}, true
}

// forensicRemintedStateValid accepts a re-minted historical state when it
// validates, or when every remaining validation failure is one a retired
// field explains.
func forensicRemintedStateValid(state CompactState, view tolerantCompactStateView) bool {
	attempts := len(compactRetiredStateFieldPaths) + 1
	for range attempts {
		err := state.Validate()
		if err == nil {
			return true
		}
		message := err.Error()
		noAdmitted := len(state.AdmittedRoleResults) == 0
		switch {
		case noAdmitted && (message == errCompactRetiredAdmittedLensView.Error() || message == errCompactRetiredFixFindingView.Error()):
			return validateCompactPostLifecycleState(state) == nil
		case noAdmitted && message == errCompactRetiredApprovedEvidence.Error() && validSHA256(state.EvidenceHash):
			return validateCompactPostLifecycleState(state) == nil
		case view.retiredResultReopenSlots && message == errCompactRetiredReopenAudit.Error() && forensicRetiredReopenAuditCoherent(state):
			state.ResultReopens = nil
		case view.retiredFinalVerificationRetry && message == errCompactRetiredRecoveryDisposition.Error() &&
			state.Recovery != nil && state.Recovery.Disposition == retiredRecoveryFinalVerificationRetry &&
			strings.TrimSpace(state.Recovery.MaintainerAuthorization) != "" && state.Recovery.Evidence == nil:
			state.Recovery = nil
		default:
			return false
		}
	}
	return false
}

// forensicRetiredReopenAuditCoherent reports whether every reopen audit that
// lost its retired slots still binds a predecessor and an operator.
func forensicRetiredReopenAuditCoherent(state CompactState) bool {
	for _, reopen := range state.ResultReopens {
		if !validSHA256(reopen.PreviousRevision) || reopen.TargetIdentity != state.InitialSnapshot.Identity ||
			strings.TrimSpace(reopen.Reason) == "" || strings.TrimSpace(reopen.Actor) == "" ||
			strings.TrimSpace(reopen.MaintainerAuthorization) == "" || reopen.ReopenedAt.IsZero() {
			return false
		}
	}
	return true
}

// ---------------------------------------------------------------------------
// Store handles and discovery
// ---------------------------------------------------------------------------

// compactMaintenanceLockPath names the maintenance lease next to an
// authority root.
func compactMaintenanceLockPath(authorityRoot string) string {
	return filepath.Join(filepath.Dir(authorityRoot), "REVIEW-MAINTENANCE.lock")
}

func stCompactStoreAt(base, root, lineageID string) CompactStore {
	version := filepath.Join(base, "v2")
	return CompactStore{
		Dir:                 filepath.Join(version, lineageID),
		lineageID:           lineageID,
		repo:                root,
		lockPath:            filepath.Join(version, "LOCK"),
		maintenanceLockPath: compactMaintenanceLockPath(base),
	}
}

// CompactAuthoritativeStore returns the store handle of one lineage of the
// repository whose worktree root is repo. It creates nothing.
func CompactAuthoritativeStore(ctx context.Context, repo, lineageID string) (CompactStore, error) {
	if err := validateLineageID(lineageID); err != nil {
		return CompactStore{}, err
	}
	base, root, err := reviewAuthorityRoot(ctx, repo)
	if err != nil {
		return CompactStore{}, err
	}
	if err := ensureNoPreparedCompactBatchReconciliation(base); err != nil {
		return CompactStore{}, err
	}
	return stCompactStoreAt(base, root, lineageID), nil
}

// DiscoverCompactStores lists the published lineages of a repository, sorted
// by lineage. It reads no record.
func DiscoverCompactStores(ctx context.Context, repo string) ([]CompactStore, error) {
	base, root, err := reviewAuthorityRoot(ctx, repo)
	if err != nil {
		return nil, err
	}
	if err := ensureNoPreparedCompactBatchReconciliation(base); err != nil {
		return nil, err
	}
	version := filepath.Join(base, "v2")
	entries, err := os.ReadDir(version)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []CompactStore{}, nil
		}
		return nil, err
	}
	stores := []CompactStore{}
	for _, entry := range entries {
		if !entry.IsDir() || validateLineageID(entry.Name()) != nil {
			continue
		}
		dir := filepath.Join(version, entry.Name())
		if _, statErr := os.Stat(filepath.Join(dir, compactStateFileName)); errors.Is(statErr, os.ErrNotExist) {
			inner, readErr := os.ReadDir(dir)
			if onlyUnpublishedCompactCrashResidue(inner, readErr) {
				continue
			}
		}
		stores = append(stores, stCompactStoreAt(base, root, entry.Name()))
	}
	sort.Slice(stores, func(i, j int) bool { return stores[i].lineageID < stores[j].lineageID })
	return stores, nil
}

// onlyUnpublishedCompactCrashResidue reports a lineage directory that holds
// nothing but temporaries of an interrupted publication.
func onlyUnpublishedCompactCrashResidue(entries []os.DirEntry, readErr error) bool {
	if readErr != nil {
		return false
	}
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasPrefix(name, ".atomic-") && !strings.HasPrefix(name, ".publish-") {
			return false
		}
	}
	return true
}

// StatePath is the record file of the lineage.
func (store CompactStore) StatePath() string {
	return filepath.Join(store.Dir, compactStateFileName)
}

// ---------------------------------------------------------------------------
// Reads
// ---------------------------------------------------------------------------

// Load reads the lineage record.
func (store CompactStore) Load() (CompactRecord, error) {
	return store.LoadContext(context.Background())
}

// LoadContext reads the lineage record under a shared maintenance lease when
// the record exists.
func (store CompactStore) LoadContext(ctx context.Context) (CompactRecord, error) {
	lease, err := store.acquireReadMaintenance(ctx)
	if err != nil {
		return CompactRecord{}, err
	}
	if lease != nil {
		defer lease.Release()
	}
	return store.loadCompactRecordLocked()
}

// acquireReadMaintenance takes the shared maintenance lease a read needs. It
// returns no lease, and creates nothing, when the record does not exist.
func (store CompactStore) acquireReadMaintenance(ctx context.Context) (*MaintenanceLock, error) {
	if store.maintenanceLockPath == "" {
		return nil, nil
	}
	if err := ensureNoPreparedCompactBatchReconciliation(filepath.Join(filepath.Dir(store.maintenanceLockPath), "review-transactions")); err != nil {
		return nil, err
	}
	if _, err := os.Lstat(store.StatePath()); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	return acquireMaintenanceLock(ctx, store.maintenanceLockPath, maintenanceShared)
}

// loadCompactRecordLocked reads the record without taking any lock.
func (store CompactStore) loadCompactRecordLocked() (CompactRecord, error) {
	payload, err := readCompactRecordPayload(store.StatePath())
	if err != nil {
		return CompactRecord{}, err
	}
	return parseCompactRecord(payload, store.lineageID)
}

// ---------------------------------------------------------------------------
// Compare-and-set write
// ---------------------------------------------------------------------------

// Replace is ReplaceContext without a caller context.
func (store CompactStore) Replace(expectedRevision, operation string, next CompactState) (string, error) {
	return store.ReplaceContext(context.Background(), expectedRevision, operation, next)
}

// ReplaceContext writes next when the current record revision equals
// expectedRevision ("" for an absent record) and next is a valid successor
// for operation. It returns the new record revision.
func (store CompactStore) ReplaceContext(ctx context.Context, expectedRevision, operation string, next CompactState) (string, error) {
	return store.replaceContextGuarded(ctx, expectedRevision, operation, next, nil)
}

func (store CompactStore) replaceContextGuarded(ctx context.Context, expectedRevision, operation string, next CompactState, guard func() error) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if strings.TrimSpace(operation) == "" {
		return "", errors.New("compact review operation is required")
	}
	next = cloneCompactStateInitialAtomicStart(next)
	if err := next.Validate(); err != nil {
		return "", fmt.Errorf("%w: %v", ErrInvalidSuccessor, err)
	}
	if store.lineageID != "" && next.LineageID != store.lineageID {
		return "", fmt.Errorf("%w: compact lineage does not match store", ErrInvalidSuccessor)
	}

	if store.maintenanceLockPath != "" {
		lease, err := acquireMaintenanceLock(ctx, store.maintenanceLockPath, maintenanceShared)
		if err != nil {
			return "", err
		}
		defer lease.Release()
	}
	lock, err := acquireLocalStoreLock(store.lockPath)
	if err != nil {
		return "", err
	}
	defer lock.release()

	var current *CompactRecord
	loaded, err := store.loadCompactRecordLocked()
	switch {
	case err == nil:
		current = &loaded
	case errors.Is(err, os.ErrNotExist):
	default:
		return "", err
	}

	record, payload, err := makeCompactRecord(next)
	if err != nil {
		return "", err
	}
	currentRevision := ""
	if current != nil {
		currentRevision = current.Revision
		if current.Revision == record.Revision && compactStateEqual(current.State, next) {
			return current.Revision, nil
		}
	}
	if currentRevision != expectedRevision {
		return "", &CompactRevisionConflictError{LineageID: store.lineageID, Expected: expectedRevision, Current: currentRevision}
	}
	if current == nil {
		if operation != "review/start" || next.State != StateReviewing {
			return "", fmt.Errorf("%w: compact authority must start in reviewing state", ErrInvalidSuccessor)
		}
		if next.InitialSnapshot.Kind == TargetBaseWorkspaceOverlay && next.InitialSnapshot.Projection == ProjectionStaged {
			return "", fmt.Errorf("%w: staged workspace-overlay authority requires an approved recovery predecessor", ErrInvalidSuccessor)
		}
	} else if err := validateCompactSuccessor(current.Revision, current.State, next, operation); err != nil {
		return "", err
	}
	if store.repo != "" {
		if err := validateCompactRepositoryEvidence(ctx, store.repo, current, next, operation); err != nil {
			return "", fmt.Errorf("%w: %v", ErrInvalidSuccessor, err)
		}
	}
	if guard != nil {
		if err := guard(); err != nil {
			return "", err
		}
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if err := writeAtomic(store.StatePath(), payload, 0o644); err != nil {
		return "", err
	}

	if store.TracePath != "" {
		outcome, traceErr := recordCompactTrace(store.TracePath, CompactTraceEntry{
			Operation: operation, PreviousRevision: currentRevision, Revision: record.Revision,
			State: next.State, RecordedAt: time.Now().UTC().Format(time.RFC3339Nano),
		})
		if store.TraceOutcome != nil {
			*store.TraceOutcome = outcome
		} else if traceErr != nil {
			compactTraceWarn(operation, store.TracePath, traceErr)
		}
	}
	return record.Revision, nil
}

// ---------------------------------------------------------------------------
// Successor rules
// ---------------------------------------------------------------------------

func stInvalidSuccessor(text string) error {
	return fmt.Errorf("%w: %s", ErrInvalidSuccessor, text)
}

func stConsumedCorrection() error {
	return fmt.Errorf("%w: %w", ErrInvalidSuccessor, ErrCompactCorrectionConsumed)
}

func stStateIn(state State, allowed ...State) bool {
	for _, candidate := range allowed {
		if state == candidate {
			return true
		}
	}
	return false
}

func stEqualIntPointers(left, right *int) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}
	return *left == *right
}

func stEqualCheckPointers(left, right *ValidationCheck) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}
	return *left == *right
}

// stAttemptHistoryKept reports whether next keeps every earlier attempt of
// previous unchanged.
func stAttemptHistoryKept(previous, next []CompactCorrectionAttempt) bool {
	if len(previous) == 0 {
		return true
	}
	return len(next) >= len(previous) && reflect.DeepEqual(previous, next[:len(previous)])
}

// equalCompactAdmittedRoleResults compares admitted values by their binding
// tuple and digests; the value bytes are bound by the digest.
func equalCompactAdmittedRoleResults(left, right []CompactAdmittedRoleResult) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		a, b := left[index], right[index]
		if a.Role != b.Role || a.Lens != b.Lens || a.SelectedOrder != b.SelectedOrder || a.TargetIdentity != b.TargetIdentity ||
			a.CapturePhaseRevision != b.CapturePhaseRevision || a.RequestHash != b.RequestHash ||
			a.ArtifactDigest != b.ArtifactDigest || a.ResultHash != b.ResultHash {
			return false
		}
	}
	return true
}

// validateCompactSuccessor checks that next is an allowed successor of the
// previous state for operation.
func validateCompactSuccessor(previousRevision string, previous, next CompactState, operation string) error {
	if !equalCompactAtomicStartBinding(previous.InitialAtomicStart, next.InitialAtomicStart) {
		return stInvalidSuccessor("compact initial atomic START binding is immutable")
	}
	if previous.LineageID != next.LineageID || previous.Generation != next.Generation ||
		!snapshotsEqual(previous.InitialSnapshot, next.InitialSnapshot) || !equalStrings(previous.GenesisPaths, next.GenesisPaths) ||
		previous.PolicyHash != next.PolicyHash || !reflect.DeepEqual(previous.FrozenPolicyContent, next.FrozenPolicyContent) ||
		previous.RequestContextHash != next.RequestContextHash || !reflect.DeepEqual(previous.FrozenRequestContext, next.FrozenRequestContext) ||
		!equalCompactAgentEscalation(previous.AgentEscalation, next.AgentEscalation) || previous.RiskLevel != next.RiskLevel ||
		!equalStrings(previous.SelectedLenses, next.SelectedLenses) || previous.OriginalChangedLines != next.OriginalChangedLines ||
		previous.CorrectionBudget != next.CorrectionBudget || previous.CorrectionBudgetPolicy != next.CorrectionBudgetPolicy ||
		previous.RuntimeAgent != next.RuntimeAgent {
		return stInvalidSuccessor("compact review scope, tier, policy, request context, agent escalation, budget, and runtime are immutable")
	}

	switch operation {
	case "review/invalidate":
		if previous.State != StateReviewing || next.State != StateInvalidated || !compactPristineReviewing(previous) ||
			strings.TrimSpace(next.InvalidationReason) == "" ||
			next.CapturePhaseRevision != previous.CapturePhaseRevision || next.CapturePhaseEpoch != previous.CapturePhaseEpoch ||
			len(next.AdmittedRoleResults) != len(previous.AdmittedRoleResults) ||
			len(next.TargetedValidatorAttempts) != len(previous.TargetedValidatorAttempts) {
			return stInvalidSuccessor("invalidation must retain a pristine reviewing authority")
		}
		return nil

	case "review/complete-review":
		if previous.State != StateReviewing || !stStateIn(next.State, StateCorrectionRequired, StateValidating, StateApproved, StateEscalated) {
			return stInvalidSuccessor("invalid compact review completion")
		}
		cleanEvidence := next.EvidenceHash == ""
		if !cleanEvidence && next.State == StateApproved {
			if view, err := next.CompactReviewView(); err == nil && next.EvidenceHash == compactReviewEvidenceHash(view) {
				cleanEvidence = true
			}
		}
		if !equalCompactAdmittedRoleResults(previous.AdmittedRoleResults, next.AdmittedRoleResults) ||
			!snapshotsEqual(previous.CurrentSnapshot, next.CurrentSnapshot) ||
			next.ProposedCorrectionLines != nil || next.ActualCorrectionLines != nil ||
			next.FixDeltaHash != EmptyFixDeltaHash || next.OriginalCriteria != nil || !cleanEvidence {
			return stInvalidSuccessor("compact review completion changed correction or delivery state")
		}
		return nil

	case "review/begin-fix":
		if previous.CorrectionAttemptConsumed() {
			return stConsumedCorrection()
		}
		if previous.State != StateCorrectionRequired || !stStateIn(next.State, StateCorrectionRequired, StateEscalated) ||
			previous.ProposedCorrectionLines != nil || next.ProposedCorrectionLines == nil {
			return stInvalidSuccessor("invalid compact correction start")
		}
		if next.CapturePhaseRevision == previous.CapturePhaseRevision || next.CapturePhaseEpoch != previous.CapturePhaseEpoch+1 ||
			len(next.TargetedValidatorAttempts) != 0 ||
			!equalCompactAdmittedRoleResults(previous.AdmittedRoleResults, next.AdmittedRoleResults) ||
			!snapshotsEqual(previous.CurrentSnapshot, next.CurrentSnapshot) || previous.FixDeltaHash != next.FixDeltaHash ||
			!stEqualIntPointers(previous.ActualCorrectionLines, next.ActualCorrectionLines) ||
			!stEqualCheckPointers(previous.OriginalCriteria, next.OriginalCriteria) ||
			previous.CorrectionRegression != next.CorrectionRegression ||
			!equalStrings(previous.FixFindingIDs, next.FixFindingIDs) || previous.EvidenceHash != next.EvidenceHash {
			return stInvalidSuccessor("compact correction start changed unrelated state")
		}
		return nil

	case "review/complete-fix":
		if previous.CorrectionAttemptConsumed() {
			return stConsumedCorrection()
		}
		if previous.State != StateCorrectionRequired || previous.ProposedCorrectionLines == nil ||
			!stStateIn(next.State, StateValidating, StateCorrectionRequired, StateEscalated) ||
			len(next.CorrectionAttempts) != len(previous.CorrectionAttempts)+1 {
			return stInvalidSuccessor("invalid compact correction completion")
		}
		if !stAttemptHistoryKept(previous.CorrectionAttempts, next.CorrectionAttempts) {
			return stInvalidSuccessor("compact correction attempt history is immutable")
		}
		if !equalCompactAdmittedRoleResults(previous.AdmittedRoleResults, next.AdmittedRoleResults) ||
			!equalStrings(previous.FixFindingIDs, next.FixFindingIDs) || previous.EvidenceHash != next.EvidenceHash {
			return stInvalidSuccessor("compact correction changed frozen review evidence")
		}
		return nil

	case "review/complete-correction-verification":
		if previous.CorrectionAttemptConsumed() {
			return stConsumedCorrection()
		}
		if previous.State != StateCorrectionRequired || previous.ProposedCorrectionLines == nil ||
			!stStateIn(next.State, StateApproved, StateEscalated) ||
			len(next.CorrectionAttempts) != len(previous.CorrectionAttempts)+1 {
			return stInvalidSuccessor("invalid terminal compact targeted validation")
		}
		if previous.EvidenceHash != next.EvidenceHash {
			return stInvalidSuccessor("targeted validator closure cannot change admitted review evidence")
		}
		if !stAttemptHistoryKept(previous.CorrectionAttempts, next.CorrectionAttempts) {
			return stInvalidSuccessor("compact correction attempt history is immutable")
		}
		if !equalCompactAdmittedRoleResults(previous.AdmittedRoleResults, next.AdmittedRoleResults) {
			return stInvalidSuccessor("terminal targeted validation changed frozen review evidence")
		}
		if !equalStrings(previous.FixFindingIDs, next.FixFindingIDs) {
			return stInvalidSuccessor("terminal targeted validation changed frozen fix findings")
		}
		return nil

	case CompactResultReopenOperation:
		uncorrected := previous.State == StateCorrectionRequired && len(previous.CorrectionAttempts) == 0 && previous.ActualCorrectionLines == nil
		if (previous.State != StateValidating && !uncorrected) || next.State != StateReviewing ||
			len(next.ResultReopens) != len(previous.ResultReopens)+1 ||
			(len(previous.ResultReopens) > 0 && !reflect.DeepEqual(previous.ResultReopens, next.ResultReopens[:len(previous.ResultReopens)])) {
			return stInvalidSuccessor("reviewer result reopen must append one audit record returning an uncorrected authority to reviewing")
		}
		reopen := next.ResultReopens[len(next.ResultReopens)-1]
		lenses, lensErr := compactResultReopenAuditQuarantineLenses(previous, reopen)
		if reopen.PreviousRevision != previousRevision || reopen.TargetIdentity != previous.InitialSnapshot.Identity || lensErr != nil {
			return stInvalidSuccessor("reviewer result reopen does not bind the exact predecessor authority")
		}
		expected, removed, err := reopenCompactAdmittedRoleResults(previous, lenses)
		if err != nil || !equalCompactResultReopenReferences(compactResultReopenReferences(removed), reopen.Removed) {
			return stInvalidSuccessor("reviewer result reopen does not remove the selected lenses and dependent refuter")
		}
		expected.ResultReopens = next.ResultReopens
		if !compactStateEqual(expected, next) {
			return stInvalidSuccessor("reviewer result reopen changed frozen scope, budget, or unrelated authority")
		}
		return nil
	}
	return fmt.Errorf("%w: unsupported compact operation %q", ErrInvalidSuccessor, operation)
}

// validateCompactRepositoryEvidence checks the parts of a successor that
// must follow from the repository itself. current is nil for a first write.
func validateCompactRepositoryEvidence(ctx context.Context, repo string, current *CompactRecord, next CompactState, operation string) error {
	builder := SnapshotBuilder{Repo: repo}
	if current == nil {
		if err := builder.ValidateEvidence(ctx, next.InitialSnapshot); err != nil {
			return errors.New("initial compact snapshot is not repository-derived")
		}
		risk, lines, err := builder.ClassifySnapshotRisk(ctx, next.InitialSnapshot)
		if err == nil && next.AgentEscalation != nil {
			risk = RiskHigh
		}
		if err != nil || risk != next.RiskLevel || lines != next.OriginalChangedLines {
			return errors.New("compact risk inputs do not match repository evidence")
		}
	}

	switch operation {
	case "review/complete-fix", "review/complete-correction-verification":
		if len(next.CorrectionAttempts) == 0 {
			return nil
		}
		attempt := next.CorrectionAttempts[len(next.CorrectionAttempts)-1]
		if err := builder.ValidateEvidence(ctx, attempt.Snapshot); err != nil {
			return errors.New("compact correction snapshot is not repository-derived")
		}
		lines, err := builder.ChangedLines(ctx, attempt.Snapshot)
		if err != nil || lines != attempt.ActualLines {
			return errors.New("compact correction size does not match repository evidence")
		}
		if !snapshotsEqual(next.CurrentSnapshot, attempt.Snapshot) {
			if err := builder.ValidateEvidence(ctx, next.CurrentSnapshot); err != nil {
				return errors.New("complete corrected candidate is not repository-derived") // refusal:by-design world-action: the corrected candidate no longer follows from the repository; the exit is to restore or rebuild it
			}
		}

	case "review/complete-review":
		view, err := next.CompactReviewView()
		if err != nil {
			return err
		}
		for _, finding := range view.Findings {
			causality := finding.CausalDisposition
			if classification, found := view.Classifications[finding.ID]; found {
				causality = classification.Causality
			}
			if causality != CausalIntroduced && causality != CausalBehaviorActivated && causality != CausalWorsened {
				continue
			}
			supported, _, err := builder.CandidateLocationSupportsCausality(ctx, next.InitialSnapshot, finding.Location, causality)
			if err != nil || !supported {
				return errors.New("candidate-causal compact finding is not on a repository-derived changed line")
			}
		}

	case CompactResultReopenOperation:
		if current == nil || len(next.ResultReopens) != len(current.State.ResultReopens)+1 {
			return errors.New("reviewer result reopen lacks an exact predecessor authority")
		}
		reopen := next.ResultReopens[len(next.ResultReopens)-1]
		lenses, err := compactResultReopenAuditQuarantineLenses(next, reopen)
		if err != nil || len(lenses) == 0 {
			return errors.New("reviewer result reopen does not carry a canonical quarantine set") // refusal:by-design world-action: the stored audit lost its lens selection; the exit is to repair the record, not a command
		}
		request := CompactResultReopenRequest{
			LineageID: next.LineageID, ExpectedRevision: reopen.PreviousRevision, TargetIdentity: reopen.TargetIdentity,
			Reason: reopen.Reason, Actor: reopen.Actor,
		}
		if reopen.MaintainerAuthorization != CompactResultReopenAuthorization(repo, request, lenses, reopen.Removed) {
			return errors.New("reviewer result reopen does not carry the exact maintainer authorization")
		}

	case "review/invalidate":
		return rebuildCurrentSnapshotEvidence(ctx, repo, next.InitialSnapshot)
	}
	return nil
}

// ---------------------------------------------------------------------------
// Atomic START
// ---------------------------------------------------------------------------

func compactAtomicStartActive(state State) bool {
	return state == StateReviewing || state == StateCorrectionRequired || state == StateValidating
}

// acquireCompactStartLock polls the store lock until it is held, the context
// ends, or compactStartLockTimeout elapses.
func acquireCompactStartLock(ctx context.Context, path string) (*storeLock, error) {
	timeout := compactStartLockTimeout
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	ticker := time.NewTicker(compactStartLockPollInterval)
	defer ticker.Stop()
	for {
		if err := ctx.Err(); err != nil {
			return nil, &AuthorityLockCancelledError{Cause: err}
		}
		lock, err := acquireStoreLock(path)
		if err == nil {
			return lock, nil
		}
		if !errors.Is(err, ErrConcurrentUpdate) {
			return nil, err
		}
		select {
		case <-ctx.Done():
			return nil, &AuthorityLockCancelledError{Cause: ctx.Err()}
		case <-timer.C:
			return nil, &AuthorityLockTimeoutError{Timeout: timeout}
		case <-ticker.C:
		}
	}
}

// CreateOrReplayAtomicStart creates the lineage record when it is absent, or
// replays the existing active record when its binding equals the request's.
func (store CompactStore) CreateOrReplayAtomicStart(ctx context.Context, request CompactAtomicStartRequest) (CompactAtomicStartResult, error) {
	if err := ctx.Err(); err != nil {
		return CompactAtomicStartResult{}, err
	}
	if err := request.Binding.Validate(); err != nil {
		return CompactAtomicStartResult{}, err
	}
	conflict := func(field string) error {
		return &CompactAtomicStartConflictError{LineageID: store.lineageID, Field: field}
	}
	if request.Binding.LineageID != store.lineageID || request.State.LineageID != store.lineageID {
		return CompactAtomicStartResult{}, conflict("lineage_id")
	}
	if request.State.InitialAtomicStart != nil {
		if field := compactAtomicStartMismatch(*request.State.InitialAtomicStart, request.Binding); field != "" {
			return CompactAtomicStartResult{}, conflict(field)
		}
	}
	if field := request.Binding.mismatchState(request.State); field != "" {
		return CompactAtomicStartResult{}, conflict(field)
	}

	state := cloneCompactStateInitialAtomicStart(request.State)
	binding := cloneCompactAtomicStartBinding(request.Binding)
	state.InitialAtomicStart = &binding
	phase, err := deriveCompactCapturePhaseRevision(state)
	if err != nil {
		return CompactAtomicStartResult{}, err
	}
	state.CapturePhaseRevision = phase
	if err := state.Validate(); err != nil {
		return CompactAtomicStartResult{}, fmt.Errorf("validate compact atomic START: %w", err)
	}
	if state.State != StateReviewing || state.Recovery != nil || !compactPristineReviewing(state) {
		return CompactAtomicStartResult{}, fmt.Errorf("%w: compact atomic START must create a fresh reviewing authority", ErrInvalidSuccessor)
	}

	lease, err := OpenRepositoryIdentityLease(ctx, store.repo)
	if err != nil {
		return CompactAtomicStartResult{}, err
	}
	if binding.WorktreeIdentity != lease.Identity().RepositoryRef {
		return CompactAtomicStartResult{}, conflict("worktree_identity")
	}
	if store.maintenanceLockPath != "" {
		maintenance, err := acquireMaintenanceLock(ctx, store.maintenanceLockPath, maintenanceShared)
		if err != nil {
			return CompactAtomicStartResult{}, err
		}
		defer maintenance.Release()
	}
	lock, err := acquireCompactStartLock(ctx, store.lockPath)
	if err != nil {
		return CompactAtomicStartResult{}, err
	}
	defer lock.release()
	if err := lease.Validate(ctx); err != nil {
		return CompactAtomicStartResult{}, err
	}

	payload, err := readCompactRecordPayload(store.StatePath())
	switch {
	case err == nil:
		existing, parseErr := parseCompactRecord(payload, store.lineageID)
		if parseErr != nil {
			return CompactAtomicStartResult{}, &CompactAtomicStartCorruptionError{LineageID: store.lineageID, Cause: parseErr}
		}
		if !compactAtomicStartActive(existing.State.State) {
			return CompactAtomicStartResult{}, conflict("state")
		}
		if existing.State.InitialAtomicStart == nil {
			return CompactAtomicStartResult{}, conflict("initial_atomic_start")
		}
		if field := compactAtomicStartMismatch(*existing.State.InitialAtomicStart, binding); field != "" {
			return CompactAtomicStartResult{}, conflict(field)
		}
		return CompactAtomicStartResult{Record: existing, Replayed: true}, nil
	case !errors.Is(err, os.ErrNotExist):
		return CompactAtomicStartResult{}, err
	}

	if err := ctx.Err(); err != nil {
		return CompactAtomicStartResult{}, err
	}
	record, recordPayload, err := makeCompactRecord(state)
	if err != nil {
		return CompactAtomicStartResult{}, err
	}
	if err := writeAtomic(store.StatePath(), recordPayload, 0o644); err != nil {
		return CompactAtomicStartResult{}, err
	}
	result := CompactAtomicStartResult{Record: record}
	if request.TracePath != "" {
		outcome, _ := recordCompactTrace(request.TracePath, CompactTraceEntry{
			Operation: "review/start", Revision: record.Revision, State: record.State.State,
			RecordedAt: time.Now().UTC().Format(time.RFC3339Nano),
		})
		result.TraceOutcome = &outcome
	}
	return result, nil
}

func stCloneStrings(values []string) []string {
	if values == nil {
		return nil
	}
	cloned := make([]string, len(values))
	copy(cloned, values)
	return cloned
}

// AdoptFrozenLensSelection aligns the request with the lens selection an
// active record already froze, when that selection is the only difference.
func (request *CompactAtomicStartRequest) AdoptFrozenLensSelection(record CompactRecord) bool {
	stored := record.State.InitialAtomicStart
	if stored == nil || !compactAtomicStartActive(record.State.State) {
		return false
	}
	candidate := cloneCompactAtomicStartBinding(request.Binding)
	candidate.SelectedLenses = stCloneStrings(stored.SelectedLenses)
	candidate.LensSelectionReason = stored.LensSelectionReason
	if compactAtomicStartMismatch(*stored, candidate) != "" {
		return false
	}
	if compactAtomicStartMismatch(*stored, request.Binding) == "" {
		return false
	}
	request.Binding = candidate
	request.State.SelectedLenses = stCloneStrings(stored.SelectedLenses)
	request.State.LensSelectionReason = stored.LensSelectionReason
	return true
}

// ---------------------------------------------------------------------------
// Recovery
// ---------------------------------------------------------------------------

// compactRecoveryAuthorizationBinding is the six-line binding a maintainer
// supplies for a recovery.
func compactRecoveryAuthorizationBinding(lineage, revision, targetIdentity, actor, reason string) string {
	return strings.Join([]string{
		compactRecoveryAuthorizationSchema,
		"predecessor_lineage=" + lineage,
		"predecessor_revision=" + revision,
		"target_identity=" + targetIdentity,
		"actor=" + strings.TrimSpace(actor),
		"reason=" + strings.TrimSpace(reason),
	}, "\n")
}

// compactApprovedStagedScopeRecoveryAuthorizationBinding is the seven-line
// binding that also names the successor lineage.
func compactApprovedStagedScopeRecoveryAuthorizationBinding(lineage, revision, targetIdentity, successor, actor, reason string) string {
	return strings.Join([]string{
		compactRecoveryAuthorizationSchema,
		"predecessor_lineage=" + lineage,
		"predecessor_revision=" + revision,
		"target_identity=" + targetIdentity,
		"successor_lineage=" + successor,
		"actor=" + strings.TrimSpace(actor),
		"reason=" + strings.TrimSpace(reason),
	}, "\n")
}

func compactRecoverySuppliedAuthorizationBinds(authorization, lineage, revision, targetIdentity, successor, actor, reason string) bool {
	return authorization == ReleaseScopeRecoveryAuthorization ||
		authorization == compactRecoveryAuthorizationBinding(lineage, revision, targetIdentity, actor, reason) ||
		authorization == compactApprovedStagedScopeRecoveryAuthorizationBinding(lineage, revision, targetIdentity, successor, actor, reason)
}

func compactRecoveryAuthorizationError(snapshot Snapshot, authorization string) error {
	projection := snapshot.Projection
	if projection == "" {
		projection = ProjectionWorkspace
	}
	return &CompactRecoveryAuthorizationInexactError{
		Projection:     projection,
		TargetIdentity: snapshot.Identity,
		Repairable:     strings.HasPrefix(authorization, compactRecoveryAuthorizationSchema),
	}
}

func sameRecoveryProjection(left, right Projection) bool {
	if left == "" {
		left = ProjectionWorkspace
	}
	if right == "" {
		right = ProjectionWorkspace
	}
	return left == right
}

func compactEscalatedRecoveryTargetChanged(previous, next Snapshot) bool {
	return previous.CandidateTree != next.CandidateTree && previous.Identity != next.Identity
}

func compactHistoricalFailedValidator(state CompactState) bool {
	if state.State != StateCorrectionRequired || !state.CorrectionAttemptConsumed() || state.ActualCorrectionLines != nil ||
		state.FixDeltaHash != EmptyFixDeltaHash || state.OriginalCriteria != nil || state.CorrectionRegression != nil ||
		len(state.CorrectionAttempts) == 0 {
		return false
	}
	last := state.CorrectionAttempts[len(state.CorrectionAttempts)-1]
	return !last.OriginalCriteria.Passed || !last.CorrectionRegression.Passed
}

func compactRecoveryScopeChanged(previous, next Snapshot) bool {
	relation := classifyCompactTargetRelation(previous, next, previous.Paths, compactTargetRelationEvidence{ExplicitScopeChange: true})
	return relation.Kind != compactTargetSame && relation.Kind != compactTargetUnsafe
}

func compactStagedScopeRecoverySnapshotShape(predecessor CompactState, next Snapshot) bool {
	initial := predecessor.InitialSnapshot
	if initial.Kind != TargetBaseDiff || !sameRecoveryProjection(initial.Projection, ProjectionWorkspace) {
		return false
	}
	if next.Kind != TargetBaseWorkspaceOverlay || next.Projection != ProjectionStaged || next.BaseTree != initial.BaseTree {
		return false
	}
	if len(initial.IntendedUntracked) != 0 || len(initial.LedgerIDs) != 0 || len(next.IntendedUntracked) != 0 || len(next.LedgerIDs) != 0 {
		return false
	}
	if len(predecessor.GenesisPaths) == 0 || len(next.Paths) <= len(predecessor.GenesisPaths) ||
		pathsAreSubset(predecessor.GenesisPaths, next.Paths) != nil {
		return false
	}
	return next.CandidateTree != predecessor.CurrentSnapshot.CandidateTree
}

func compactApprovedStagedScopeRecoveryShape(predecessor CompactState, next Snapshot) bool {
	return predecessor.State == StateApproved && compactStagedScopeRecoverySnapshotShape(predecessor, next)
}

func compactCorrectionRequiredStagedScopeRecoveryShape(predecessor CompactState, next Snapshot) bool {
	return predecessor.State == StateCorrectionRequired && predecessor.ProposedCorrectionLines != nil &&
		!predecessor.CorrectionAttemptConsumed() && compactStagedScopeRecoverySnapshotShape(predecessor, next)
}

// compactStagedScopeRecovery proves against the live index that next is a
// strict same-base expansion of the predecessor's candidate.
func compactStagedScopeRecovery(ctx context.Context, repo string, predecessor CompactState, next Snapshot) (bool, error) {
	staged, err := (SnapshotBuilder{Repo: repo}).Build(ctx, Target{
		Kind: TargetBaseDiff, Projection: ProjectionStaged, BaseRef: predecessor.InitialSnapshot.BaseTree, IntendedUntracked: []string{},
	})
	if err != nil {
		return false, err
	}
	if staged.CandidateTree != predecessor.CurrentSnapshot.CandidateTree || pathsAreSubset(predecessor.GenesisPaths, staged.Paths) != nil {
		return false, nil
	}
	return len(next.Paths) > len(staged.Paths) && pathsAreSubset(staged.Paths, next.Paths) == nil, nil
}

// compactCorrectionRequiredStagedScopeRecovery measures a staged scope
// recovery of a correction-required predecessor against its frozen budget.
func compactCorrectionRequiredStagedScopeRecovery(ctx context.Context, repo string, predecessor CompactState, next Snapshot) (int, bool, error) {
	if !compactCorrectionRequiredStagedScopeRecoveryShape(predecessor, next) {
		return 0, false, nil
	}
	eligible, err := compactStagedScopeRecovery(ctx, repo, predecessor, next)
	if err != nil || !eligible {
		return 0, eligible, err
	}
	measured := next
	measured.BaseTree = predecessor.CurrentSnapshot.CandidateTree
	lines, err := (SnapshotBuilder{Repo: repo}).ChangedLines(ctx, measured)
	if err != nil {
		return 0, false, err
	}
	if lines > predecessor.CorrectionBudget {
		return 0, false, fmt.Errorf("staged correction is %d changed lines, exceeding the frozen budget of %d", lines, predecessor.CorrectionBudget) // refusal:by-design world-action: the staged correction is larger than the frozen budget; the exit is a smaller correction
	}
	return lines, true, nil
}

func compactReleaseScopeRecovery(predecessor CompactState, next Snapshot) bool {
	current := predecessor.CurrentSnapshot
	if predecessor.InitialSnapshot.Kind != TargetCurrentChanges || (current.Kind != TargetCurrentChanges && current.Kind != TargetFixDiff) {
		return false
	}
	if next.Kind != TargetBaseDiff || !sameRecoveryProjection(current.Projection, next.Projection) || next.CandidateTree != current.CandidateTree {
		return false
	}
	return len(next.Paths) > len(predecessor.GenesisPaths) && pathsAreSubset(predecessor.GenesisPaths, next.Paths) == nil
}

func compactRecoveryAddsGenesisPath(predecessor CompactState, live Snapshot) bool {
	return classifyCompactPathSetRelation(predecessor.GenesisPaths, live.Paths) == compactPathsOverlap &&
		pathsAreSubset(live.Paths, predecessor.GenesisPaths) != nil
}

func compactRecoveryContractsGenesisPaths(predecessor CompactState, live Snapshot) bool {
	return classifyCompactPathSetRelation(predecessor.GenesisPaths, live.Paths) == compactPathsContraction
}

// validateLiveRecoverySuccessor rebuilds the successor's target from the
// repository and requires the same snapshot.
func validateLiveRecoverySuccessor(ctx context.Context, repo string, expected Snapshot) error {
	target := Target{
		Kind: expected.Kind, Projection: expected.Projection,
		IntendedUntracked: stCloneStrings(expected.IntendedUntracked), LedgerIDs: stCloneStrings(expected.LedgerIDs),
	}
	switch expected.Kind {
	case TargetBaseDiff, TargetBaseWorkspaceOverlay, TargetFixDiff:
		target.BaseRef = expected.BaseTree
	}
	live, err := (SnapshotBuilder{Repo: repo}).BuildStoredSnapshot(ctx, target)
	if err != nil {
		return err
	}
	if !snapshotsEqual(live, expected) {
		return errors.New("live target no longer matches the prepared successor")
	}
	return nil
}

// BuildReleaseScopeSnapshot builds the base-diff snapshot of the commit at
// HEAD against its first parent.
func BuildReleaseScopeSnapshot(ctx context.Context, repo string) (Snapshot, error) {
	builder := SnapshotBuilder{Repo: repo}
	root, err := builder.repositoryRoot(ctx)
	if err != nil {
		return Snapshot{}, err
	}
	output, err := runGit(ctx, root, nil, nil, "rev-parse", "--verify", "HEAD^{commit}")
	if err != nil {
		return Snapshot{}, err
	}
	commit := strings.TrimSpace(string(output))
	if _, err := runGit(ctx, root, nil, nil, "rev-parse", "--verify", commit+"^1^{commit}"); err != nil {
		return Snapshot{}, errors.New("release-scope recovery requires HEAD to have at least one parent commit")
	}
	snapshot, err := (SnapshotBuilder{Repo: root}).Build(ctx, Target{Kind: TargetExactRevision, Revision: commit})
	if err != nil {
		return Snapshot{}, err
	}
	snapshot.Kind = TargetBaseDiff
	snapshot.Identity = stRemintSnapshotIdentity(snapshot)
	return snapshot, nil
}

// validateCompactRecoveryEdge checks one recovery edge from a predecessor
// record to a successor state.
func validateCompactRecoveryEdge(predecessor CompactRecord, successor CompactState) error {
	recovery := successor.Recovery
	previous := predecessor.State
	if recovery == nil || recovery.PredecessorLineageID != previous.LineageID {
		return errors.New("recovery successor does not name its predecessor")
	}
	if recovery.PredecessorRevision != predecessor.Revision {
		return errors.New("recovery predecessor revision mismatch")
	}
	if successor.Generation != previous.Generation+1 {
		return errors.New("recovery successor generation must follow predecessor")
	}
	next := successor.InitialSnapshot
	scopeChanged := recovery.Disposition == RecoveryScopeChanged
	stagedCorrection := scopeChanged && compactCorrectionRequiredStagedScopeRecoveryShape(previous, next)
	stagedApproved := scopeChanged && compactApprovedStagedScopeRecoveryShape(previous, next)
	if recovery.ConsumedCorrectionAttempts > 0 && !stagedCorrection {
		return errors.New("only correction-required staged recovery may preserve consumed correction accounting") // refusal:by-design world-action: correction accounting can only carry over through a staged correction recovery; the exit is a fresh recovery request
	}
	if !sameRecoveryProjection(previous.InitialSnapshot.Projection, next.Projection) && recovery.Disposition != RecoveryEscalated &&
		!stagedCorrection && !stagedApproved {
		return errors.New("recovery successor must retain the predecessor projection")
	}

	authorization := recovery.MaintainerAuthorization
	six := compactRecoveryAuthorizationBinding(previous.LineageID, predecessor.Revision, next.Identity, recovery.Actor, recovery.Reason)
	seven := compactApprovedStagedScopeRecoveryAuthorizationBinding(previous.LineageID, predecessor.Revision, next.Identity, successor.LineageID, recovery.Actor, recovery.Reason)
	forged := strings.HasPrefix(authorization, compactRecoveryAuthorizationSchema) &&
		!compactRecoverySuppliedAuthorizationBinds(authorization, previous.LineageID, predecessor.Revision, next.Identity, successor.LineageID, recovery.Actor, recovery.Reason)

	switch recovery.Disposition {
	case RecoveryScopeChanged:
		switch previous.State {
		case StateApproved:
			if stagedApproved {
				if authorization != seven {
					return errors.New("approved staged scope recovery authorization is not successor-bound")
				}
				return nil
			}
			if authorization == ReleaseScopeRecoveryAuthorization && !compactReleaseScopeRecovery(previous, next) {
				return errors.New("approved recovery target-kind transition is not a complete release scope expansion")
			}
			if !compactRecoveryScopeChanged(previous.InitialSnapshot, next) {
				return errCompactApprovedRecoveryScopeUnchanged
			}
			if forged {
				return compactRecoveryAuthorizationError(next, authorization)
			}
		case StateCorrectionRequired:
			if strings.TrimSpace(authorization) == "" {
				return errors.New("correction-required scope recovery requires explicit maintainer authorization")
			}
			if stagedCorrection {
				if authorization != seven {
					return errors.New("correction-required staged scope recovery authorization is not successor-bound") // refusal:by-design human-authority: only the maintainer can issue the successor-bound binding
				}
				if successor.CorrectionBudget != previous.CorrectionBudget || recovery.ConsumedCorrectionAttempts != MaxCompactCorrectionAttempts {
					return errors.New("correction-required staged scope recovery did not preserve correction accounting") // refusal:by-design world-action: the successor was prepared without the predecessor's accounting; the exit is a fresh recovery request
				}
			}
			if forged {
				return compactRecoveryAuthorizationError(next, authorization)
			}
			if !compactRecoveryAddsGenesisPath(previous, next) && !compactRecoveryContractsGenesisPaths(previous, next) {
				return errors.New("correction-required scope recovery requires repository-derived path expansion or pure genesis-scope contraction")
			}
		default:
			return errors.New("scope-changed recovery requires an approved or correction-required predecessor")
		}
	case RecoveryInvalidated:
		if previous.State != StateInvalidated {
			return errCompactRecoveryPredecessorNotInvalidated
		}
		if forged {
			return compactRecoveryAuthorizationError(next, authorization)
		}
	case RecoveryEscalated:
		if recovery.Evidence != nil {
			if authorization != six {
				return compactRecoveryAuthorizationError(next, authorization)
			}
			return validateCompactRecoveredEvidenceEdge(predecessor, successor)
		}
		if previous.State != StateEscalated && !compactHistoricalFailedValidator(previous) {
			return errors.New("recovery requires an escalated predecessor")
		}
		if !compactEscalatedRecoveryTargetChanged(previous.CurrentSnapshot, next) {
			return errCompactRecoveryTargetUnchanged
		}
		if authorization != six {
			return compactRecoveryAuthorizationError(next, authorization)
		}
	default:
		return errors.New("unsupported recovery disposition")
	}
	return nil
}

// RecoverCompactAuthority writes a recovery successor for one predecessor
// lineage, or replays an identical successor that already exists.
func RecoverCompactAuthority(ctx context.Context, repo string, request CompactRecoveryRequest) (CompactRecord, error) {
	request.Successor = cloneCompactStateInitialAtomicStart(request.Successor)
	predecessorStore, err := CompactAuthoritativeStore(ctx, repo, request.PredecessorLineageID)
	if err != nil {
		return CompactRecord{}, err
	}
	successorStore, err := CompactAuthoritativeStore(ctx, repo, request.Successor.LineageID)
	if err != nil {
		return CompactRecord{}, err
	}
	if predecessorStore.lineageID == successorStore.lineageID {
		return CompactRecord{}, errors.New("recovery requires a distinct successor lineage")
	}
	lock, err := acquireStoreLock(predecessorStore.lockPath)
	if err != nil {
		return CompactRecord{}, err
	}
	defer lock.release()

	predecessor, err := predecessorStore.Load()
	if err != nil {
		return CompactRecord{}, fmt.Errorf("load recovery predecessor: %w", err)
	}
	if predecessor.Revision != request.ExpectedPredecessorRevision {
		return CompactRecord{}, fmt.Errorf("%w: expected predecessor revision %q, current %q", ErrConcurrentUpdate, request.ExpectedPredecessorRevision, predecessor.Revision)
	}

	root := predecessorStore.repo
	previous := predecessor.State
	target := request.Successor.InitialSnapshot
	authorization := request.MaintainerAuthorization
	six := compactRecoveryAuthorizationBinding(previous.LineageID, predecessor.Revision, target.Identity, request.Actor, request.Reason)
	seven := compactApprovedStagedScopeRecoveryAuthorizationBinding(previous.LineageID, predecessor.Revision, target.Identity, request.Successor.LineageID, request.Actor, request.Reason)
	scopeChanged := request.Disposition == RecoveryScopeChanged
	stagedCorrection := scopeChanged && compactCorrectionRequiredStagedScopeRecoveryShape(previous, target)
	staged := stagedCorrection || (scopeChanged && compactApprovedStagedScopeRecoveryShape(previous, target))
	projectionChanged := !sameRecoveryProjection(previous.InitialSnapshot.Projection, target.Projection)

	stagedLines := 0
	if stagedCorrection {
		if authorization != seven {
			return CompactRecord{}, errors.New("staged scope recovery requires an exact successor-bound maintainer authorization") // refusal:by-design human-authority: only the maintainer can issue the successor-bound binding
		}
		lines, eligible, err := compactCorrectionRequiredStagedScopeRecovery(ctx, root, previous, target)
		if err != nil {
			return CompactRecord{}, err
		}
		if !eligible {
			return CompactRecord{}, errors.New("correction-required staged scope recovery is not a complete same-base index expansion") // refusal:by-design world-action: the live index does not hold the complete expansion; the exit is to stage it
		}
		stagedLines = lines
	}
	if previous.State == StateCorrectionRequired && request.Disposition != RecoveryEscalated && !staged && authorization != six {
		return CompactRecord{}, errors.New("correction-required scope recovery requires an exact maintainer authorization binding")
	}
	if projectionChanged && request.Disposition != RecoveryEscalated && !staged {
		return CompactRecord{}, errors.New("recovery successor must retain the predecessor projection")
	}
	if projectionChanged && !staged && authorization != six {
		return CompactRecord{}, compactRecoveryAuthorizationError(target, authorization)
	}
	if strings.TrimSpace(authorization) != "" &&
		!compactRecoverySuppliedAuthorizationBinds(authorization, previous.LineageID, predecessor.Revision, target.Identity, request.Successor.LineageID, request.Actor, request.Reason) {
		return CompactRecord{}, compactRecoveryAuthorizationError(target, authorization)
	}

	existing, existingErr := successorStore.Load()
	existingFound := existingErr == nil
	if existingErr != nil && !errors.Is(existingErr, os.ErrNotExist) {
		return CompactRecord{}, existingErr
	}
	recoveredAt := request.RecoveredAt
	if recoveredAt.IsZero() && existingFound && existing.State.Recovery != nil {
		recoveredAt = existing.State.Recovery.RecoveredAt
	}
	if recoveredAt.IsZero() {
		recoveredAt = time.Now().UTC()
	}
	successor := request.Successor
	successor.Recovery = &CompactRecoveryProvenance{
		PredecessorLineageID:    previous.LineageID,
		PredecessorRevision:     predecessor.Revision,
		Disposition:             request.Disposition,
		Reason:                  strings.TrimSpace(request.Reason),
		Actor:                   strings.TrimSpace(request.Actor),
		RecoveredAt:             recoveredAt.UTC(),
		MaintainerAuthorization: strings.TrimSpace(authorization),
	}
	if stagedCorrection {
		successor.CorrectionBudget = previous.CorrectionBudget
		successor.Recovery.ConsumedCorrectionAttempts = MaxCompactCorrectionAttempts
		successor.Recovery.ConsumedCorrectionLines = stagedLines
	}
	imported := false
	if request.Disposition == RecoveryEscalated {
		evidence, eligible, err := deriveCompactRecoveredEvidence(ctx, root, predecessorStore, predecessor, successor)
		if err != nil {
			return CompactRecord{}, err
		}
		if eligible {
			importCompactRecoveredEvidence(&successor, previous, evidence)
			imported = true
		}
	}

	scan, err := scanCompactAuthority(ctx, root)
	if err != nil {
		return CompactRecord{}, err
	}
	if existingFound {
		if compactStateEqual(existing.State, successor) {
			return existing, nil
		}
		return CompactRecord{}, errors.New("recovery successor lineage already exists with different authority")
	}
	for _, record := range scan.records {
		if record.State.Recovery != nil && record.State.Recovery.PredecessorLineageID == previous.LineageID {
			return CompactRecord{}, errors.New("recovery predecessor already has successor")
		}
	}
	if err := successor.Validate(); err != nil {
		return CompactRecord{}, err
	}
	if !imported {
		if successor.State != StateReviewing || !compactPristineReviewing(successor) ||
			len(successor.CorrectionAttempts) != 0 || successor.CumulativeCorrectionLines != 0 {
			return CompactRecord{}, errors.New("recovery successor must start as a fresh reviewing authority")
		}
	} else if successor.State != StateValidating {
		return CompactRecord{}, errors.New("recovery successor with imported evidence must start in validating state")
	}
	if err := validateCompactRecoveryEdge(predecessor, successor); err != nil {
		return CompactRecord{}, err
	}
	if successor.Recovery.MaintainerAuthorization == ReleaseScopeRecoveryAuthorization {
		live, err := BuildReleaseScopeSnapshot(ctx, root)
		if err != nil || !snapshotsEqual(live, successor.InitialSnapshot) {
			return CompactRecord{}, fmt.Errorf("%w: live release scope no longer matches successor", ErrInvalidSuccessor)
		}
	}
	initial := successor.InitialSnapshot
	if projectionChanged || (initial.Kind == TargetBaseWorkspaceOverlay && initial.Projection == ProjectionStaged) {
		if err := validateLiveRecoverySuccessor(ctx, root, initial); err != nil {
			return CompactRecord{}, fmt.Errorf("%w: repository evidence for selected recovery projection changed: %v", ErrInvalidSuccessor, err)
		}
	}
	if err := validateCompactRepositoryEvidence(ctx, root, nil, successor, "review/start"); err != nil {
		return CompactRecord{}, fmt.Errorf("%w: %v", ErrInvalidSuccessor, err)
	}
	record, payload, err := makeCompactRecord(successor)
	if err != nil {
		return CompactRecord{}, err
	}
	if err := writeAtomic(successorStore.StatePath(), payload, 0o644); err != nil {
		return CompactRecord{}, err
	}
	return record, nil
}

// ---------------------------------------------------------------------------
// Recovery graph
// ---------------------------------------------------------------------------

// scanCompactAuthority loads every discovered lineage. A lineage that cannot
// be read for a non-operational reason is left out of the graph.
func scanCompactAuthority(ctx context.Context, repo string) (compactAuthorityScan, error) {
	stores, err := DiscoverCompactStores(ctx, repo)
	if err != nil {
		return compactAuthorityScan{}, err
	}
	scan := compactAuthorityScan{
		records:    map[string]CompactRecord{},
		stores:     map[string]CompactStore{},
		unreadable: map[string]error{},
	}
	for _, store := range stores {
		record, err := store.LoadContext(ctx)
		if err != nil {
			if IsCompactAuthorityOperationalFailure(err) {
				return compactAuthorityScan{}, err
			}
			scan.unreadable[store.lineageID] = err
			continue
		}
		scan.records[record.State.LineageID] = record
		scan.stores[record.State.LineageID] = store
	}
	return scan, nil
}

func stSortedRecordLineages(records map[string]CompactRecord) []string {
	lineages := make([]string, 0, len(records))
	for lineage := range records {
		lineages = append(lineages, lineage)
	}
	sort.Strings(lineages)
	return lineages
}

// compactAuthorityGraphViolations returns the defect of every recovery edge,
// keyed by the successor carrying it, and the count of valid children of
// every predecessor.
func compactAuthorityGraphViolations(records map[string]CompactRecord) (map[string]error, map[string]int) {
	violations := map[string]error{}
	children := map[string]int{}
	siblings := map[string][]string{}
	for _, lineage := range stSortedRecordLineages(records) {
		record := records[lineage]
		recovery := record.State.Recovery
		if recovery == nil {
			continue
		}
		predecessor, found := records[recovery.PredecessorLineageID]
		if !found {
			violations[lineage] = fmt.Errorf("dangling predecessor for %q", lineage)
			continue
		}
		if predecessor.Revision != recovery.PredecessorRevision {
			violations[lineage] = fmt.Errorf("predecessor revision mismatch for %q", lineage)
			continue
		}
		if err := validateCompactRecoveryEdge(predecessor, record.State); err != nil {
			violations[lineage] = err
			continue
		}
		children[recovery.PredecessorLineageID]++
		siblings[recovery.PredecessorLineageID] = append(siblings[recovery.PredecessorLineageID], lineage)

		visited := map[string]bool{lineage: true}
		cursor := recovery.PredecessorLineageID
		for {
			if visited[cursor] {
				violations[lineage] = errors.New("recovery cycle")
				break
			}
			visited[cursor] = true
			ancestor := records[cursor]
			if ancestor.State.Recovery == nil {
				break
			}
			cursor = ancestor.State.Recovery.PredecessorLineageID
		}
	}
	for predecessor, group := range siblings {
		if len(group) < 2 {
			continue
		}
		for _, sibling := range group {
			if _, violated := violations[sibling]; !violated {
				violations[sibling] = fmt.Errorf("fork at %q", predecessor)
			}
		}
	}
	return violations, children
}

// compactAuthorityBlockingCause names the lineage whose violation blocks
// lineageID: its own, or the first violated ancestor.
func compactAuthorityBlockingCause(records map[string]CompactRecord, violations map[string]error, lineageID string) (string, error) {
	if err, violated := violations[lineageID]; violated {
		return lineageID, err
	}
	record, found := records[lineageID]
	if !found {
		return "", nil
	}
	visited := map[string]bool{lineageID: true}
	for record.State.Recovery != nil {
		parent := record.State.Recovery.PredecessorLineageID
		if visited[parent] {
			return parent, errors.New("recovery cycle")
		}
		visited[parent] = true
		if err, violated := violations[parent]; violated {
			return parent, err
		}
		record, found = records[parent]
		if !found {
			return "", nil
		}
	}
	return "", nil
}

func compactAuthorityBlockedLineages(records map[string]CompactRecord, violations map[string]error) map[string]bool {
	blocked := map[string]bool{}
	for lineage := range records {
		if carrier, _ := compactAuthorityBlockingCause(records, violations, lineage); carrier != "" {
			blocked[lineage] = true
		}
	}
	return blocked
}

// compactAuthorityLeaves returns the unblocked stores that have no valid
// recovery successor, sorted by lineage.
func compactAuthorityLeaves(records map[string]CompactRecord, storeByLineage map[string]CompactStore) []CompactStore {
	violations, children := compactAuthorityGraphViolations(records)
	blocked := compactAuthorityBlockedLineages(records, violations)
	leaves := []CompactStore{}
	for lineage, store := range storeByLineage {
		if blocked[lineage] || children[lineage] > 0 {
			continue
		}
		leaves = append(leaves, store)
	}
	sort.Slice(leaves, func(i, j int) bool { return leaves[i].lineageID < leaves[j].lineageID })
	return leaves
}

// CompactAuthorityLeaves returns the current leaf lineages of a repository.
func CompactAuthorityLeaves(ctx context.Context, repo string) ([]CompactStore, error) {
	scan, err := scanCompactAuthority(ctx, repo)
	if err != nil {
		return nil, err
	}
	return compactAuthorityLeaves(scan.records, scan.stores), nil
}

// compactAuthorityRemovalRegression refuses a removal that would introduce
// or alter a graph defect.
func compactAuthorityRemovalRegression(before, after map[string]CompactRecord) error {
	beforeViolations, _ := compactAuthorityGraphViolations(before)
	afterViolations, _ := compactAuthorityGraphViolations(after)
	lineages := make([]string, 0, len(afterViolations))
	for lineage := range afterViolations {
		lineages = append(lineages, lineage)
	}
	sort.Strings(lineages)
	for _, lineage := range lineages {
		err := afterViolations[lineage]
		previous, existed := beforeViolations[lineage]
		// guard:population authority-repair-removal too-tight: legitimate repair removals may leave pre-existing unchanged graph defects but must not introduce or alter a defect
		if existed && previous.Error() == err.Error() {
			continue
		}
		return fmt.Errorf("it would introduce a new authority graph defect at %q: %w", lineage, err)
	}
	return nil
}

func compactRecordsWithout(records map[string]CompactRecord, lineage string) map[string]CompactRecord {
	remaining := make(map[string]CompactRecord, len(records))
	for key, record := range records {
		if key != lineage {
			remaining[key] = record
		}
	}
	return remaining
}

// CompactLineageSuperseded reports whether a readable record recovers from
// lineageID.
func CompactLineageSuperseded(ctx context.Context, repo, lineageID string) (bool, error) {
	scan, err := scanCompactAuthority(ctx, repo)
	if err != nil {
		return false, err
	}
	for _, record := range scan.records {
		if record.State.Recovery != nil && record.State.Recovery.PredecessorLineageID == lineageID {
			return true, nil
		}
	}
	return false, nil
}

// IsCompactAuthorityOperationalFailure reports a failure of the environment
// (cancellation, contention, locks, Git, file system) rather than of the
// stored authority itself.
func IsCompactAuthorityOperationalFailure(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, ErrConcurrentUpdate) {
		return true
	}
	var lockTimeout *AuthorityLockTimeoutError
	var lockCancelled *AuthorityLockCancelledError
	var gitTimeout *GitCommandTimeoutError
	var gitCommand *GitCommandError
	var gitProcess *GitProcessControlError
	if errors.As(err, &lockTimeout) || errors.As(err, &lockCancelled) || errors.As(err, &gitTimeout) ||
		errors.As(err, &gitCommand) || errors.As(err, &gitProcess) {
		return true
	}
	var pathErr *os.PathError
	return errors.As(err, &pathErr) && !errors.Is(pathErr, os.ErrNotExist)
}

// ---------------------------------------------------------------------------
// Correction target classification
// ---------------------------------------------------------------------------

func compactStartTargetKindsCompatible(existing, requested TargetKind) bool {
	if existing == requested {
		return true
	}
	return (existing == TargetCurrentChanges && requested == TargetBaseDiff) || (existing == TargetBaseDiff && requested == TargetCurrentChanges)
}

func compactTargetProjectionsCompatible(existingKind TargetKind, existingProjection Projection, requestedKind TargetKind, requestedProjection Projection) bool {
	if existingProjection == "" {
		existingProjection = ProjectionWorkspace
	}
	if requestedProjection == "" {
		requestedProjection = ProjectionWorkspace
	}
	if existingProjection == requestedProjection {
		return true
	}
	plainKind := func(kind TargetKind) bool { return kind == TargetCurrentChanges || kind == TargetBaseDiff }
	if !plainKind(existingKind) || !plainKind(requestedKind) {
		return false
	}
	return (existingProjection == ProjectionStaged && requestedProjection == ProjectionWorkspace) ||
		(existingProjection == ProjectionWorkspace && requestedProjection == ProjectionStaged)
}

// compactStartDeliveryScopeMatches reports whether a requested START names
// the delivery scope an existing lineage froze. Identities are not compared.
func compactStartDeliveryScopeMatches(existing, requested CompactState) bool {
	frozen, live := existing.InitialSnapshot, requested.InitialSnapshot
	return compactTargetProjectionsCompatible(frozen.Kind, frozen.Projection, live.Kind, live.Projection) &&
		compactStartTargetKindsCompatible(frozen.Kind, live.Kind) &&
		frozen.BaseTree == live.BaseTree && frozen.PathsDigest == live.PathsDigest &&
		equalStrings(live.Paths, existing.GenesisPaths) &&
		equalStrings(frozen.IntendedUntracked, live.IntendedUntracked) &&
		frozen.IntendedUntrackedProof == live.IntendedUntrackedProof &&
		equalStrings(frozen.LedgerIDs, live.LedgerIDs)
}

// classifyCompactCorrectionTarget decides whether a requested START resumes,
// is blocked by, or should recover an existing correction-required lineage.
func classifyCompactCorrectionTarget(ctx context.Context, repo string, existing, requested CompactState, liveAlreadyValidated bool) (compactCorrectionTargetClaim, error) {
	frozen, live := existing.InitialSnapshot, requested.InitialSnapshot
	if existing.State != StateCorrectionRequired || frozen.Projection != live.Projection ||
		!compactStartTargetKindsCompatible(frozen.Kind, live.Kind) || frozen.BaseTree != live.BaseTree || len(live.LedgerIDs) != 0 {
		return compactCorrectionTargetUnclaimed, nil
	}
	if !liveAlreadyValidated {
		if err := (SnapshotBuilder{Repo: repo}).ValidateEvidence(ctx, live); err != nil {
			if IsCompactAuthorityOperationalFailure(err) {
				return compactCorrectionTargetUnclaimed, err
			}
			return compactCorrectionTargetUnclaimed, nil
		}
	}
	if compactHistoricalFailedValidator(existing) {
		if compactEscalatedRecoveryTargetChanged(existing.CurrentSnapshot, live) {
			return compactCorrectionTargetRecover, nil
		}
		return compactCorrectionTargetBlocked, nil
	}
	if correctionScopeRefused(live.Paths, existing.GenesisPaths) {
		if compactRecoveryAddsGenesisPath(existing, live) {
			return compactCorrectionTargetRecover, nil
		}
		return compactCorrectionTargetUnclaimed, nil
	}
	if compactLiveTargetMatchesValidatedSnapshot(existing, live, false) {
		if live.CandidateTree == existing.CurrentSnapshot.CandidateTree {
			return compactCorrectionTargetResume, nil
		}
		matches, err := compactCorrectionCandidateMatches(ctx, repo, existing, live)
		if err != nil && IsCompactAuthorityOperationalFailure(err) {
			return compactCorrectionTargetUnclaimed, err
		}
		if err == nil && matches {
			return compactCorrectionTargetResume, nil
		}
	}
	if compactRecoveryContractsGenesisPaths(existing, live) {
		return compactCorrectionTargetRecover, nil
	}
	return compactCorrectionTargetBlocked, nil
}

// compactCorrectionCandidateMatches reports whether live is the planned
// correction on top of the current candidate, within the remaining budget.
func compactCorrectionCandidateMatches(ctx context.Context, repo string, existing CompactState, live Snapshot) (bool, error) {
	if existing.ProposedCorrectionLines == nil {
		return false, nil
	}
	builder := SnapshotBuilder{Repo: repo}
	fix, err := builder.Build(ctx, Target{
		Kind: TargetFixDiff, Projection: existing.InitialSnapshot.Projection, BaseRef: existing.CurrentSnapshot.CandidateTree,
		IntendedUntracked: stCloneStrings(existing.InitialSnapshot.IntendedUntracked), LedgerIDs: stCloneStrings(existing.FixFindingIDs),
	})
	if err != nil {
		return false, err
	}
	if fix.CandidateTree != live.CandidateTree || correctionScopeRefused(fix.Paths, existing.GenesisPaths) {
		return false, nil
	}
	lines, err := builder.ChangedLines(ctx, fix)
	if err != nil {
		return false, err
	}
	remaining, err := compactCorrectionRemainingBudget(existing)
	if err != nil {
		return false, err
	}
	return lines <= remaining, nil
}

func compactCorrectionRemainingBudget(state CompactState) (int, error) {
	if state.CorrectionBudget < 0 || state.CumulativeCorrectionLines < 0 || state.CumulativeCorrectionLines > state.CorrectionBudget {
		return 0, errors.New("compact correction accounting cannot derive a remaining budget") // refusal:by-design world-action: the stored accounting is inconsistent; the exit is to inspect or abandon the lineage
	}
	return state.CorrectionBudget - state.CumulativeCorrectionLines, nil
}

// compactCorrectionRecoveryDisposition names the recovery a live target
// would need from a correction-required lineage, or "" for none.
func compactCorrectionRecoveryDisposition(existing CompactState, live Snapshot) RecoveryDisposition {
	if existing.State != StateCorrectionRequired {
		return ""
	}
	if compactHistoricalFailedValidator(existing) {
		if compactEscalatedRecoveryTargetChanged(existing.CurrentSnapshot, live) {
			return RecoveryEscalated
		}
		return ""
	}
	if compactRecoveryAddsGenesisPath(existing, live) || compactRecoveryContractsGenesisPaths(existing, live) {
		return RecoveryScopeChanged
	}
	return ""
}

// ---------------------------------------------------------------------------
// Diagnostic trace
// ---------------------------------------------------------------------------

// compactTraceWarn reports a trace failure nobody else will see. Tests
// reassign it.
var compactTraceWarn = func(operation, path string, err error) {
	fmt.Fprintf(os.Stderr, "WARNING: review trace for %s was not recorded at %s: %v\n", operation, path, err)
}

func stTraceFailure(class string, cause error) error {
	return &compactTraceWriteError{class: class, cause: cause}
}

// appendCompactTrace appends one JSON line to the trace file.
func appendCompactTrace(path string, entry CompactTraceEntry) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return stTraceFailure(compactTraceFailureMkdir, err)
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return stTraceFailure(compactTraceFailureOpen, err)
	}
	line, err := json.Marshal(entry)
	if err != nil {
		_ = file.Close()
		return stTraceFailure(compactTraceFailureWrite, err)
	}
	if _, err := file.Write(append(line, '\n')); err != nil {
		_ = file.Close()
		return stTraceFailure(compactTraceFailureWrite, err)
	}
	if err := file.Sync(); err != nil {
		_ = file.Close()
		return stTraceFailure(compactTraceFailureSync, err)
	}
	if err := file.Close(); err != nil {
		return stTraceFailure(compactTraceFailureClose, err)
	}
	return nil
}

// recordCompactTrace appends entry and reports the outcome; it never affects
// the write it describes.
func recordCompactTrace(path string, entry CompactTraceEntry) (CompactTraceOutcome, error) {
	outcome := CompactTraceOutcome{Revision: entry.Revision, Operation: entry.Operation}
	err := appendCompactTrace(path, entry)
	if err == nil {
		outcome.Persisted = true
		return outcome, nil
	}
	var classified *compactTraceWriteError
	if errors.As(err, &classified) {
		outcome.ErrorClass = classified.class
	} else {
		outcome.ErrorClass = "unknown_failed"
	}
	return outcome, err
}
