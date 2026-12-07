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
	"sort"
	"strings"
	"syscall"
	"testing"
	"time"
)

// Characterization tests for unit T2 (docs/specs/go/reviewtransaction-t2.md):
// compact_store.go, compact_revision_conflict.go, compact_shared_lock.go,
// compact_batch_reconcile_journal.go.

func contractT2SHA(digit string) string { return "sha256:" + strings.Repeat(digit, 64) }

func contractT2Err(err error) string {
	if err == nil {
		return "<nil>"
	}
	return err.Error()
}

func contractT2Same(t *testing.T, label, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("%s:\n got: %s\nwant: %s", label, got, want)
	}
}

func contractT2Domain(domain string, payload []byte) string {
	sum := sha256.Sum256(append(append([]byte(domain), 0), payload...))
	return "sha256:" + hex.EncodeToString(sum[:])
}

// contractT2State is a literal reviewing state that validates without Git.
func contractT2State(t *testing.T, lineage string) CompactState {
	t.Helper()
	paths := []string{"internal/a.go"}
	snapshot := Snapshot{
		Kind: TargetCurrentChanges, BaseTree: strings.Repeat("a", 40), CandidateTree: strings.Repeat("b", 40),
		PathsDigest: digestPaths(paths), IntendedUntracked: []string{}, IntendedUntrackedProof: contractT2SHA("5"),
		Paths: paths,
	}
	snapshot.Identity = snapshotIdentityForProjection(snapshot.Kind, snapshot.Projection, snapshot.BaseTree, snapshot.CandidateTree,
		snapshot.PathsDigest, snapshot.IntendedUntrackedProof, snapshot.IntendedUntracked, snapshot.LedgerIDs)
	lines := 3
	state, err := NewCompactState(Start{
		LineageID: lineage, Mode: ModeOrdinaryBounded, Generation: 1, Snapshot: snapshot,
		PolicyHash: contractT2SHA("1"), RiskLevel: RiskLow, OriginalChangedLines: &lines,
	})
	if err != nil {
		t.Fatal(err)
	}
	return state
}

func contractT2Record(t *testing.T, state CompactState) (CompactRecord, []byte) {
	t.Helper()
	record, payload, err := makeCompactRecord(state)
	if err != nil {
		t.Fatal(err)
	}
	return record, payload
}

// contractT2Rewrite decodes a record payload, lets mutate change the state
// object (and the envelope), and re-encodes it compactly. It returns the new
// payload and the compact state bytes.
func contractT2Rewrite(t *testing.T, payload []byte, mutate func(envelope, state map[string]any)) ([]byte, []byte) {
	t.Helper()
	var envelope map[string]any
	if err := json.Unmarshal(payload, &envelope); err != nil {
		t.Fatal(err)
	}
	state := envelope["state"].(map[string]any)
	mutate(envelope, state)
	stateBytes, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	envelope["state"] = json.RawMessage(stateBytes)
	out, err := json.Marshal(envelope)
	if err != nil {
		t.Fatal(err)
	}
	return out, stateBytes
}

func contractT2CommonDir(t *testing.T, repo string) string {
	t.Helper()
	identity, err := reviewRepositoryIdentity(context.Background(), repo)
	if err != nil {
		t.Fatal(err)
	}
	return identity.GitCommonDir
}

func contractT2Exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

func TestContractT2Constants(t *testing.T) {
	for _, tc := range []struct{ name, got, want string }{
		{"compactRecordSchema", compactRecordSchema, "lsh.review-state-record/v2"},
		{"compactStateFileName", compactStateFileName, "review-state.json"},
		{"compactReceiptFileName", compactReceiptFileName, "review-receipt.json"},
		{"compactFinalizeJournalFileName", compactFinalizeJournalFileName, "finalize-attempt-journal.json"},
		{"compactRecoveryAuthorizationSchema", compactRecoveryAuthorizationSchema, "lsh.review-recovery-authorization/v1"},
		{"ReleaseScopeRecoveryAuthorization", ReleaseScopeRecoveryAuthorization, "lsh.release-scope-recovery/v1"},
		{"retiredRecoveryFinalVerificationRetry", string(retiredRecoveryFinalVerificationRetry), "final_verification_retry"},
		{"compactBatchReconcileMarker", compactBatchReconcileMarker, "batch-reconcile-journal.json"},
		{"compactTraceFailureMkdir", compactTraceFailureMkdir, "mkdir_failed"},
		{"compactTraceFailureOpen", compactTraceFailureOpen, "open_failed"},
		{"compactTraceFailureWrite", compactTraceFailureWrite, "write_failed"},
		{"compactTraceFailureSync", compactTraceFailureSync, "sync_failed"},
		{"compactTraceFailureClose", compactTraceFailureClose, "close_failed"},
		{"errCompactRecoveryTargetUnchanged", errCompactRecoveryTargetUnchanged.Error(), "escalated recovery successor target has not changed"},
		{"errCompactApprovedRecoveryScopeUnchanged", errCompactApprovedRecoveryScopeUnchanged.Error(), "approved predecessor scope has not changed"},
		{"errCompactRecoveryPredecessorNotInvalidated", errCompactRecoveryPredecessorNotInvalidated.Error(), "recovery requires an invalidated predecessor"},
		{"ErrCompactRecoveryAuthorizationInexact", ErrCompactRecoveryAuthorizationInexact.Error(), "escalated recovery requires an exact maintainer authorization binding"},
		{"ErrCompactBatchReconcilePrepared", ErrCompactBatchReconcilePrepared.Error(), "compact batch reconciliation is prepared; exact replay is required"},
		{"ErrCompactAuthorityFromNewerRelease", ErrCompactAuthorityFromNewerRelease.Error(),
			"this compact review authority was written by a newer lsh than the one reading it, which cannot parse it; upgrade the reading lsh to at least the build that wrote this authority"},
	} {
		contractT2Same(t, tc.name, tc.got, tc.want)
	}
	if compactMaxAdmittedRoleResults != 6 || compactNonRoleStateSizeLimit != 7<<20 || compactRecordSizeLimit != 32<<20 {
		t.Errorf("limits = %d %d %d", compactMaxAdmittedRoleResults, compactNonRoleStateSizeLimit, compactRecordSizeLimit)
	}
	if storeLockCoordinationBytes != 1 {
		t.Errorf("storeLockCoordinationBytes = %d", storeLockCoordinationBytes)
	}
	if compactStartLockTimeout != 2*time.Second || compactStartLockPollInterval != 25*time.Millisecond {
		t.Errorf("start lock timing = %v / %v", compactStartLockTimeout, compactStartLockPollInterval)
	}
	retired := make([]string, 0, len(compactRetiredStateFieldPaths))
	for path := range compactRetiredStateFieldPaths {
		retired = append(retired, path)
	}
	sort.Strings(retired)
	contractT2Same(t, "retired paths", strings.Join(retired, ","),
		"candidate_artifact_required,classifications,findings,follow_ups,lens_results,outcomes,recovery.final_verification_retry,"+
			"recovery.review_start,result_dispositions,result_reopens.authorized_lenses,result_reopens.quarantined,"+
			"result_reopens.retained,risk_source,zero_edit_escalation")
}

func TestContractT2ErrorTypes(t *testing.T) {
	conflict := &CompactRevisionConflictError{LineageID: "lin", Expected: "a", Current: "b"}
	contractT2Same(t, "revision conflict", conflict.Error(), `review transaction changed concurrently: expected compact revision "a", current "b"`)
	if conflict.Unwrap() != ErrConcurrentUpdate || !errors.Is(conflict, ErrConcurrentUpdate) || errors.Is(conflict, ErrStoreLockContended) {
		t.Error("revision conflict must unwrap to ErrConcurrentUpdate only")
	}
	contractT2Same(t, "revision conflict zero", (&CompactRevisionConflictError{}).Error(), `review transaction changed concurrently: expected compact revision "", current ""`)

	start := &CompactAtomicStartConflictError{LineageID: "lin", Field: "tier"}
	contractT2Same(t, "atomic conflict", start.Error(), `compact atomic START conflicts with active lineage "lin" on immutable field "tier"`)
	if errors.Is(start, ErrConcurrentUpdate) || errors.Unwrap(start) != nil {
		t.Error("atomic START conflict must not unwrap")
	}
	cause := errors.New("bad bytes")
	corruption := &CompactAtomicStartCorruptionError{LineageID: "lin", Cause: cause}
	contractT2Same(t, "atomic corruption", corruption.Error(), `compact atomic START cannot read existing lineage "lin": bad bytes`)
	if !errors.Is(corruption, cause) {
		t.Error("corruption must unwrap its cause")
	}

	inexact := &CompactRecoveryAuthorizationInexactError{TargetIdentity: "t"}
	contractT2Same(t, "inexact default projection", inexact.Error(),
		"escalated recovery requires an exact maintainer authorization binding (projection=workspace target_identity=t)")
	inexact.Projection = ProjectionStaged
	contractT2Same(t, "inexact staged", inexact.Error(),
		"escalated recovery requires an exact maintainer authorization binding (projection=staged target_identity=t)")
	if !errors.Is(inexact, ErrCompactRecoveryAuthorizationInexact) {
		t.Error("inexact must unwrap to its sentinel")
	}

	traceErr := &compactTraceWriteError{class: compactTraceFailureSync, cause: cause}
	contractT2Same(t, "trace error", traceErr.Error(), "review trace sync_failed: bad bytes")
	if !errors.Is(traceErr, cause) {
		t.Error("trace error must unwrap its cause")
	}

	wrapped := func(err error) error { return fmt.Errorf("outer: %w", err) }
	if !RecoveryTargetUnchanged(wrapped(errCompactRecoveryTargetUnchanged)) || RecoveryTargetUnchanged(errors.New(errCompactRecoveryTargetUnchanged.Error())) {
		t.Error("RecoveryTargetUnchanged must match by identity through wrapping")
	}
	if !ApprovedRecoveryScopeUnchanged(wrapped(errCompactApprovedRecoveryScopeUnchanged)) || ApprovedRecoveryScopeUnchanged(errCompactRecoveryTargetUnchanged) {
		t.Error("ApprovedRecoveryScopeUnchanged mismatch")
	}
	if !RecoveryPredecessorNotInvalidated(wrapped(errCompactRecoveryPredecessorNotInvalidated)) || RecoveryPredecessorNotInvalidated(nil) {
		t.Error("RecoveryPredecessorNotInvalidated mismatch")
	}
}

func TestContractT2RecordEnvelope(t *testing.T) {
	state := contractT2State(t, "contract-t2")
	state.InvalidationReason = "" // reviewing carries none
	record, payload := contractT2Record(t, state)

	stateJSON, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	wantRevision := contractT2Domain("lsh.review-state/v2", stateJSON)
	contractT2Same(t, "revision", record.Revision, wantRevision)
	contractT2Same(t, "compactStateRevision", compactStateRevision(stateJSON), wantRevision)
	contractT2Same(t, "schema", record.Schema, "lsh.review-state-record/v2")
	revision, err := CompactRevisionForState(state)
	if err != nil || revision != wantRevision {
		t.Errorf("CompactRevisionForState = %q, %v", revision, err)
	}

	prefix := "{\n  \"schema\": \"lsh.review-state-record/v2\",\n  \"revision\": \"" + wantRevision + "\",\n  \"state\": {\n    \"schema\": \"lsh.review-state/v2\",\n"
	if !bytes.HasPrefix(payload, []byte(prefix)) {
		t.Errorf("payload prefix:\n%s", payload[:min(len(payload), 300)])
	}
	if !bytes.HasSuffix(payload, []byte("\n  }\n}\n")) || bytes.HasSuffix(payload, []byte("\n\n")) {
		t.Errorf("payload must end with the closing braces and exactly one newline")
	}
	indented, err := json.MarshalIndent(record, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(payload, append(indented, '\n')) {
		t.Error("payload must be the two-space MarshalIndent of the record plus one newline")
	}
	var raw struct {
		State json.RawMessage `json:"state"`
	}
	if err := json.Unmarshal(payload, &raw); err != nil {
		t.Fatal(err)
	}
	var compacted bytes.Buffer
	if err := json.Compact(&compacted, raw.State); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(compacted.Bytes(), stateJSON) {
		t.Error("compacting the indented state must reproduce the revision pre-image")
	}

	// Zero record: no omitempty anywhere in the envelope.
	zero, err := json.Marshal(CompactRecord{})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(zero, []byte(`{"schema":"","revision":"","state":{`)) {
		t.Errorf("zero record = %s", zero[:min(len(zero), 80)])
	}

	// HTML escaping is part of the pre-image.
	escaped := contractT2State(t, "contract-t2")
	if err := escaped.Invalidate("a<b&c"); err != nil {
		t.Fatal(err)
	}
	escapedRecord, escapedPayload := contractT2Record(t, escaped)
	stateEscaped, _ := json.Marshal(escaped)
	if !bytes.Contains(stateEscaped, []byte("a\\u003cb\\u0026c")) || !bytes.Contains(escapedPayload, []byte("a\\u003cb\\u0026c")) ||
		escapedRecord.Revision != contractT2Domain("lsh.review-state/v2", stateEscaped) {
		t.Error("HTML escaping must appear in both the file and the revision pre-image")
	}
	escapedJSON, _ := json.Marshal(map[string]string{"x": "<&>"})
	contractT2Same(t, "escaping", string(escapedJSON), `{"x":"\u003c\u0026\u003e"}`)

	parsed, err := parseCompactRecord(payload, "contract-t2")
	if err != nil || parsed.Revision != wantRevision || !compactStateEqual(parsed.State, state) {
		t.Fatalf("parse round trip: %v", err)
	}
	if _, err := parseCompactRecord(payload, ""); err != nil {
		t.Errorf("empty lineage skips the directory check: %v", err)
	}
	// Whitespace around the single value is accepted; the compact form too.
	compactPayload, _ := contractT2Rewrite(t, payload, func(map[string]any, map[string]any) {})
	if _, err := parseCompactRecord(append([]byte("  \n"), append(compactPayload, '\n', ' ')...), "contract-t2"); err != nil {
		t.Errorf("compact re-encoding with surrounding space: %v", err)
	}
	if forensic, historical := forensicHistoricalCompactRecord(payload, "contract-t2"); historical || forensic != (historicalCompactForensicRecord{}) {
		t.Errorf("a current-formula record must not classify as prior-schema: %+v %v", forensic, historical)
	}
}

func TestContractT2ParseRefusalsInOrder(t *testing.T) {
	const lineage = "contract-t2-parse"
	state := contractT2State(t, lineage)
	record, payload := contractT2Record(t, state)

	// Truncated JSON: the raw decoder error.
	if _, err := parseCompactRecord(payload[:20], lineage); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Errorf("truncated = %v", err)
	}
	// Unknown state field: newer release, decoder text preserved.
	newer, _ := contractT2Rewrite(t, payload, func(_, s map[string]any) { s["brand_new"] = 1 })
	_, err := parseCompactRecord(newer, lineage)
	if !errors.Is(err, ErrCompactAuthorityFromNewerRelease) {
		t.Errorf("newer = %v", err)
	}
	contractT2Same(t, "newer text", contractT2Err(err), ErrCompactAuthorityFromNewerRelease.Error()+`: json: unknown field "brand_new"`)
	// Unknown envelope field: same classification.
	envelopeExtra, _ := contractT2Rewrite(t, payload, func(e, _ map[string]any) { e["extra"] = true })
	if _, err := parseCompactRecord(envelopeExtra, lineage); !errors.Is(err, ErrCompactAuthorityFromNewerRelease) {
		t.Errorf("envelope extra = %v", err)
	}
	// A second value.
	for _, tail := range []string{string(payload), "x", "{}"} {
		_, err := parseCompactRecord(append(append([]byte(nil), payload...), tail...), lineage)
		contractT2Same(t, "second value "+tail[:1], contractT2Err(err), "multiple JSON values in compact review state")
	}
	// Envelope schema and revision syntax.
	for name, mutate := range map[string]func(e, s map[string]any){
		"schema v1":       func(e, _ map[string]any) { e["schema"] = "lsh.review-state-record/v1" },
		"schema empty":    func(e, _ map[string]any) { e["schema"] = "" },
		"revision upper":  func(e, _ map[string]any) { e["revision"] = "sha256:" + strings.Repeat("A", 64) },
		"revision prefix": func(e, _ map[string]any) { e["revision"] = strings.Repeat("a", 64) },
	} {
		tampered, _ := contractT2Rewrite(t, payload, mutate)
		_, err := parseCompactRecord(tampered, lineage)
		contractT2Same(t, name, contractT2Err(err), "invalid compact review state record")
	}
	// Semantic validation runs before the lineage and checksum checks.
	semantic, _ := contractT2Rewrite(t, payload, func(_, s map[string]any) { s["generation"] = 0 })
	_, err = parseCompactRecord(semantic, "some-other-lineage")
	var semanticErr *CompactSemanticStateError
	if !errors.As(err, &semanticErr) || semanticErr.LineageID != lineage || semanticErr.State != StateReviewing ||
		semanticErr.OutdatedIdentity || semanticErr.PriorSchemaPredecessorLineageID != "" {
		t.Fatalf("semantic = %#v (%v)", semanticErr, err)
	}
	contractT2Same(t, "semantic text", err.Error(), fmt.Sprintf("compact lineage %q semantic state %q is invalid: %s", lineage, StateReviewing, semanticErr.Problem))
	// Lineage before checksum.
	_, err = parseCompactRecord(payload, "other-lineage")
	contractT2Same(t, "lineage", contractT2Err(err), "compact state lineage does not match its directory")
	wrongRevision, _ := contractT2Rewrite(t, payload, func(e, _ map[string]any) { e["revision"] = contractT2SHA("9") })
	_, err = parseCompactRecord(wrongRevision, "other-lineage")
	contractT2Same(t, "lineage before checksum", contractT2Err(err), "compact state lineage does not match its directory")
	_, err = parseCompactRecord(wrongRevision, lineage)
	contractT2Same(t, "checksum", contractT2Err(err), "compact review state checksum mismatch")
	drift, _ := contractT2Rewrite(t, payload, func(_, s map[string]any) { s["policy_hash"] = contractT2SHA("2") })
	_, err = parseCompactRecord(drift, lineage)
	contractT2Same(t, "state drift", contractT2Err(err), "compact review state checksum mismatch")
	if record.Revision == contractT2SHA("9") {
		t.Fatal("fixture revision collides")
	}
}

func TestContractT2RetiredFieldTolerance(t *testing.T) {
	const lineage = "contract-t2-retired"
	_, payload := contractT2Record(t, contractT2State(t, lineage))

	// A retired top-level field with a revision bound to the exact persisted
	// state bytes: readable by the tolerant view, then refused.
	retired, stateBytes := contractT2Rewrite(t, payload, func(_, s map[string]any) { s["risk_source"] = "classifier" })
	retired, _ = contractT2Rewrite(t, retired, func(e, _ map[string]any) {
		e["revision"] = contractT2Domain("lsh.review-state/v2", stateBytes)
	})
	_, err := parseCompactRecord(retired, "ignored-for-this-text")
	contractT2Same(t, "retired refusal", contractT2Err(err),
		`compact review state "contract-t2-retired" carries fields retired before this build and can no longer be loaded`)

	// Same field, revision not bound to the bytes: the strict error wrapped with the tolerant one.
	unbound, _ := contractT2Rewrite(t, payload, func(_, s map[string]any) { s["risk_source"] = "classifier" })
	_, err = parseCompactRecord(unbound, "given")
	contractT2Same(t, "retired unbound", contractT2Err(err),
		`compact review state "given": strict decode: json: unknown field "risk_source"; historical compatibility: compact review state checksum mismatch`)

	// A retired leaf name at the wrong nesting level stays unknown.
	nested, _ := contractT2Rewrite(t, payload, func(_, s map[string]any) {
		s["initial_snapshot"].(map[string]any)["findings"] = []any{}
	})
	_, err = parseCompactRecord(nested, "given")
	contractT2Same(t, "retired wrong level", contractT2Err(err),
		`compact review state "given": strict decode: json: unknown field "findings"; historical compatibility: json: unknown field "findings"`)

	// Predicates.
	for _, tc := range []struct {
		message        string
		retired, newer bool
	}{
		{`json: unknown field "findings"`, true, false},
		{`json: unknown field "quarantined"`, true, false},
		{`json: unknown field "review_start"`, true, false},
		{`json: unknown field "brand_new"`, false, true},
		{`json: cannot unmarshal "findings"`, false, false},
	} {
		err := errors.New(tc.message)
		if retiredCompactFieldError(err) != tc.retired || compactAuthorityFromNewerRelease(err) != tc.newer {
			t.Errorf("%s: retired=%v newer=%v", tc.message, retiredCompactFieldError(err), compactAuthorityFromNewerRelease(err))
		}
	}

	// deleteRetiredCompactField honors nesting and arrays.
	fields := map[string]json.RawMessage{
		"result_reopens": json.RawMessage(`[{"quarantined":[1],"reason":"r"},{"reason":"s"}]`),
		"recovery":       json.RawMessage(`{"review_start":{},"actor":"a"}`),
		"findings":       json.RawMessage(`[]`),
	}
	for _, path := range []string{"result_reopens.quarantined", "recovery.review_start", "findings"} {
		deleted, err := deleteRetiredCompactField(fields, strings.Split(path, "."))
		if !deleted || err != nil {
			t.Errorf("%s: deleted=%v err=%v", path, deleted, err)
		}
	}
	contractT2Same(t, "reopens", string(fields["result_reopens"]), `[{"reason":"r"},{"reason":"s"}]`)
	contractT2Same(t, "recovery", string(fields["recovery"]), `{"actor":"a"}`)
	if _, present := fields["findings"]; present {
		t.Error("findings must be deleted")
	}
	if deleted, err := deleteRetiredCompactField(fields, []string{"recovery", "final_verification_retry"}); deleted || err != nil {
		t.Errorf("absent nested = %v %v", deleted, err)
	}
	if deleted, err := deleteRetiredCompactField(map[string]json.RawMessage{"recovery": json.RawMessage(`"x"`)}, []string{"recovery", "review_start"}); deleted || err == nil {
		t.Errorf("scalar intermediate = %v %v", deleted, err)
	}
}

func TestContractT2ReadPayloadBound(t *testing.T) {
	dir := t.TempDir()
	exact := filepath.Join(dir, "exact.json")
	over := filepath.Join(dir, "over.json")
	for path, size := range map[string]int64{exact: compactRecordSizeLimit, over: compactRecordSizeLimit + 1} {
		file, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := file.Truncate(size); err != nil {
			t.Fatal(err)
		}
		_ = file.Close()
	}
	payload, err := readCompactRecordPayload(exact)
	if err != nil || len(payload) != compactRecordSizeLimit {
		t.Errorf("exact limit: %d %v", len(payload), err)
	}
	_, err = readCompactRecordPayload(over)
	contractT2Same(t, "over limit", contractT2Err(err), "compact review state record exceeds the 32 MiB limit")
	if _, err := readCompactRecordPayload(filepath.Join(dir, "missing")); !os.IsNotExist(err) {
		t.Errorf("missing = %v", err)
	}
	contractT2Same(t, "write bound", contractT2Err(validateCompactRecordWritePayload(make([]byte, compactRecordSizeLimit+1))),
		"compact review state record exceeds the 32 MiB limit")
	if err := validateCompactRecordWritePayload(make([]byte, compactRecordSizeLimit)); err != nil {
		t.Errorf("write bound at limit: %v", err)
	}
	contractT2Same(t, "seven values", contractT2Err(validateCompactRoleResultBounds(make([]CompactAdmittedRoleResult, 7))),
		"compact review state has more than six admitted role values")
	if err := validateCompactRoleResultBounds(make([]CompactAdmittedRoleResult, 6)); err != nil {
		t.Errorf("six values: %v", err)
	}
	big := []CompactAdmittedRoleResult{{Value: make(json.RawMessage, compactReviewerResultSizeLimit+1)}}
	contractT2Same(t, "value bound", contractT2Err(validateCompactRoleResultBounds(big)), "compact admitted role value exceeds the four MiB limit")
	state := contractT2State(t, "contract-t2-bounds")
	state.InvalidationReason = strings.Repeat("x", compactNonRoleStateSizeLimit)
	contractT2Same(t, "non-role bound", contractT2Err(validateCompactNonRoleStateBounds(state)), "compact non-role state exceeds the seven MiB limit")
	if _, _, err := makeCompactRecord(state); contractT2Err(err) != "compact non-role state exceeds the seven MiB limit" {
		t.Errorf("makeCompactRecord bound = %v", err)
	}
}

func TestContractT2BatchReconcileMarker(t *testing.T) {
	base := t.TempDir()
	contractT2Same(t, "marker path", compactBatchReconcileMarkerPath(base), filepath.Join(base, "batch-reconcile-journal.json"))
	if err := ensureNoPreparedCompactBatchReconciliation(base); err != nil {
		t.Fatalf("absent marker: %v", err)
	}
	if err := ensureNoPreparedCompactBatchReconciliation(filepath.Join(base, "missing", "dir")); err != nil {
		t.Fatalf("missing base: %v", err)
	}
	marker := compactBatchReconcileMarkerPath(base)
	for name, create := range map[string]func() error{
		"file":      func() error { return os.WriteFile(marker, nil, 0o600) },
		"directory": func() error { return os.Mkdir(marker, 0o700) },
		"dangling":  func() error { return os.Symlink(filepath.Join(base, "nowhere"), marker) },
	} {
		if err := create(); err != nil {
			t.Fatal(err)
		}
		if err := ensureNoPreparedCompactBatchReconciliation(base); err != ErrCompactBatchReconcilePrepared {
			t.Errorf("%s marker = %v", name, err)
		}
		if err := os.Remove(marker); err != nil {
			t.Fatal(err)
		}
	}
	file := filepath.Join(base, "plain")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	err := ensureNoPreparedCompactBatchReconciliation(file)
	if !errors.Is(err, ErrCompactBatchReconcilePrepared) || err == ErrCompactBatchReconcilePrepared {
		t.Errorf("uninspectable = %v", err)
	}
	contractT2Same(t, "uninspectable text", contractT2Err(err), "compact batch reconciliation is prepared; exact replay is required: inspect global marker")
	if errors.Is(err, syscall.ENOTDIR) {
		t.Error("the inspection cause must not be reachable")
	}
}

func TestContractT2StoreLayoutAndDiscovery(t *testing.T) {
	ctx := context.Background()
	repo := initSnapshotRepo(t)
	common := contractT2CommonDir(t, repo)
	if _, err := CompactAuthoritativeStore(ctx, repo, "Bad_Lineage"); contractT2Err(err) != "lineage_id must be a canonical lowercase kebab-case identifier of at most 128 bytes" {
		t.Errorf("bad lineage = %v", err)
	}
	if _, err := CompactAuthoritativeStore(ctx, filepath.Join(repo, "missing-sub"), "x"); err == nil {
		t.Error("a path that is not the repository root must fail")
	}
	store, err := CompactAuthoritativeStore(ctx, repo, "contract-t2-layout")
	if err != nil {
		t.Fatal(err)
	}
	authority := filepath.Join(common, "lsh", "review-transactions")
	contractT2Same(t, "Dir", store.Dir, filepath.Join(authority, "v2", "contract-t2-layout"))
	contractT2Same(t, "lineage", store.lineageID, "contract-t2-layout")
	contractT2Same(t, "repo", store.repo, repo)
	contractT2Same(t, "lock", store.lockPath, filepath.Join(authority, "v2", "LOCK"))
	contractT2Same(t, "maintenance", store.maintenanceLockPath, filepath.Join(common, "lsh", "REVIEW-MAINTENANCE.lock"))
	contractT2Same(t, "maintenance helper", compactMaintenanceLockPath(authority), store.maintenanceLockPath)
	contractT2Same(t, "StatePath", store.StatePath(), filepath.Join(store.Dir, "review-state.json"))
	if store.TracePath != "" || store.TraceOutcome != nil {
		t.Error("trace fields must start empty")
	}
	if contractT2Exists(filepath.Join(common, "lsh")) {
		t.Error("CompactAuthoritativeStore must not create storage")
	}

	stores, err := DiscoverCompactStores(ctx, repo)
	if err != nil || stores == nil || len(stores) != 0 {
		t.Fatalf("empty discovery = %#v %v", stores, err)
	}
	v2 := filepath.Join(authority, "v2")
	mk := func(parts ...string) {
		if err := os.MkdirAll(filepath.Join(append([]string{v2}, parts...)...), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write := func(content string, parts ...string) {
		if err := os.WriteFile(filepath.Join(append([]string{v2}, parts...)...), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	mk("b-lin")
	write("not json", "b-lin", "review-state.json")
	mk("a-lin")
	write("", "a-lin", ".atomic-123")
	write("", "a-lin", ".publish-456")
	mk("c-lin")
	mk("d-lin")
	write("", "d-lin", "other")
	mk("Bad_Name")
	write("", "Bad_Name", "review-state.json")
	write("", "e-lin")
	write("", "LOCK")
	stores, err = DiscoverCompactStores(ctx, repo)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, discovered := range stores {
		names = append(names, discovered.lineageID)
		if discovered.Dir != filepath.Join(v2, discovered.lineageID) || discovered.lockPath != filepath.Join(v2, "LOCK") ||
			discovered.maintenanceLockPath != store.maintenanceLockPath || discovered.repo != repo {
			t.Errorf("discovered store fields = %#v", discovered)
		}
	}
	contractT2Same(t, "discovered", strings.Join(names, ","), "b-lin,d-lin")

	entries, err := os.ReadDir(filepath.Join(v2, "a-lin"))
	if err != nil || !onlyUnpublishedCompactCrashResidue(entries, nil) || onlyUnpublishedCompactCrashResidue(entries, errors.New("x")) {
		t.Error("crash residue predicate")
	}
	if !onlyUnpublishedCompactCrashResidue(nil, nil) {
		t.Error("an empty directory counts as residue")
	}

	if err := os.WriteFile(compactBatchReconcileMarkerPath(authority), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := DiscoverCompactStores(ctx, repo); err != ErrCompactBatchReconcilePrepared {
		t.Errorf("discovery with marker = %v", err)
	}
	if _, err := CompactAuthoritativeStore(ctx, repo, "contract-t2-layout"); err != ErrCompactBatchReconcilePrepared {
		t.Errorf("store with marker = %v", err)
	}
	// A handle created before the marker refuses its read too.
	if _, err := store.LoadContext(ctx); err != ErrCompactBatchReconcilePrepared {
		t.Errorf("load with marker = %v", err)
	}
}

func TestContractT2ReplaceCompareAndSet(t *testing.T) {
	ctx := context.Background()
	const lineage = "contract-t2-cas"
	repo := initSnapshotRepo(t)
	state := newCompactTestState(t, repo, lineage)
	store, err := CompactAuthoritativeStore(ctx, repo, lineage)
	if err != nil {
		t.Fatal(err)
	}

	// Refusals before any lock: cancelled context, blank operation, invalid
	// successor, lineage mismatch. None creates storage.
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := store.ReplaceContext(cancelled, "", "review/start", state); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled = %v", err)
	}
	if _, err := store.Replace("", " \t", state); contractT2Err(err) != "compact review operation is required" {
		t.Errorf("blank operation = %v", err)
	}
	invalid := state
	invalid.Generation = 0
	if _, err := store.Replace("", "review/start", invalid); !errors.Is(err, ErrInvalidSuccessor) ||
		!strings.HasPrefix(err.Error(), "review transaction successor is invalid: ") {
		t.Errorf("invalid successor = %v", err)
	}
	other := state
	other.LineageID = "contract-t2-other"
	if _, err := store.Replace("", "review/start", other); contractT2Err(err) != "review transaction successor is invalid: compact lineage does not match store" {
		t.Errorf("lineage mismatch = %v", err)
	}
	authority := filepath.Dir(filepath.Dir(store.Dir))
	if contractT2Exists(authority) {
		t.Fatal("pre-lock refusals must not create storage")
	}

	// CAS against an absent record: the current revision is "".
	_, err = store.Replace(contractT2SHA("7"), "review/start", state)
	var conflict *CompactRevisionConflictError
	if !errors.As(err, &conflict) || conflict.LineageID != lineage || conflict.Expected != contractT2SHA("7") || conflict.Current != "" {
		t.Fatalf("absent CAS = %v", err)
	}
	if contractT2Exists(store.Dir) || !contractT2Exists(store.lockPath) {
		t.Error("a lost CAS creates the store lock but never the lineage directory")
	}
	// First write must be review/start.
	if _, err := store.Replace("", "review/invalidate", state); contractT2Err(err) != "review transaction successor is invalid: compact authority must start in reviewing state" {
		t.Errorf("non-start first write = %v", err)
	}

	// Guard runs after the CAS, inside the lock, before the write.
	guardCalls := 0
	guardErr := errors.New("guard refused")
	_, err = store.replaceContextGuarded(ctx, "", "review/start", state, func() error { guardCalls++; return guardErr })
	if err != guardErr || guardCalls != 1 || contractT2Exists(store.StatePath()) {
		t.Fatalf("guard = %v calls=%d", err, guardCalls)
	}

	traceDir := t.TempDir()
	store.TracePath = filepath.Join(traceDir, "nested", "trace.jsonl")
	var outcome CompactTraceOutcome
	store.TraceOutcome = &outcome
	r1, err := store.Replace("", "review/start", state)
	if err != nil {
		t.Fatal(err)
	}
	wantR1, _ := CompactRevisionForState(state)
	contractT2Same(t, "r1", r1, wantR1)
	_, wantPayload := contractT2Record(t, state)
	got, err := os.ReadFile(store.StatePath())
	if err != nil || !bytes.Equal(got, wantPayload) {
		t.Fatalf("persisted bytes differ: %v", err)
	}
	info, err := os.Stat(store.StatePath())
	if err != nil || info.Mode().Perm() != 0o644 {
		t.Errorf("state mode = %v %v", info.Mode(), err)
	}
	if !outcome.Persisted || outcome.Revision != r1 || outcome.Operation != "review/start" || outcome.ErrorClass != "" {
		t.Errorf("trace outcome = %#v", outcome)
	}

	// Identical successor: returns the current revision before the CAS, whatever
	// the expected revision and operation, and writes nothing.
	guardCalls = 0
	replayed, err := store.replaceContextGuarded(ctx, contractT2SHA("8"), "review/anything", state, func() error { guardCalls++; return nil })
	if err != nil || replayed != r1 || guardCalls != 0 {
		t.Errorf("replay = %q %v guard=%d", replayed, err, guardCalls)
	}
	after, _ := os.Stat(store.StatePath())
	if !os.SameFile(info, after) {
		t.Error("an identical replay must not rewrite the file")
	}

	next := state
	if err := next.Invalidate("contract reason"); err != nil {
		t.Fatal(err)
	}
	_, err = store.Replace("", "review/invalidate", next)
	if !errors.As(err, &conflict) || conflict.Expected != "" || conflict.Current != r1 {
		t.Fatalf("stale CAS = %v", err)
	}
	contractT2Same(t, "stale CAS text", err.Error(), fmt.Sprintf(`review transaction changed concurrently: expected compact revision "", current %q`, r1))
	if !errors.Is(err, ErrConcurrentUpdate) || errors.Is(err, ErrStoreLockContended) {
		t.Error("CAS loss must be ErrConcurrentUpdate but not lock contention")
	}

	r2, err := store.Replace(r1, "review/invalidate", next)
	if err != nil {
		t.Fatal(err)
	}
	wantR2, _ := CompactRevisionForState(next)
	if r2 != wantR2 || r2 == r1 {
		t.Errorf("r2 = %q", r2)
	}
	loaded, err := store.LoadContext(ctx)
	if err != nil || loaded.Revision != r2 || loaded.State.CapturePhaseRevision != state.CapturePhaseRevision {
		t.Errorf("record revision advances while the capture-phase revision stays: %v", err)
	}
	trace, err := os.ReadFile(store.TracePath)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSuffix(string(trace), "\n"), "\n")
	if len(lines) != 2 || !strings.HasPrefix(lines[0], `{"operation":"review/start","revision":"`+r1+`","state":"reviewing","recorded_at":"`) ||
		!strings.HasPrefix(lines[1], `{"operation":"review/invalidate","previous_revision":"`+r1+`","revision":"`+r2+`","state":"invalidated","recorded_at":"`) {
		t.Errorf("trace lines = %q", lines)
	}

	// Unsupported operation on a changed successor.
	changed := next
	changed.InvalidationReason = "another reason"
	if _, err := store.Replace(r2, "review/bogus", changed); contractT2Err(err) != `review transaction successor is invalid: unsupported compact operation "review/bogus"` {
		t.Errorf("unsupported = %v", err)
	}

	// Lock contention is reported at once, typed, and is not a CAS loss.
	held, err := acquireLocalStoreLock(store.lockPath)
	if err != nil {
		t.Fatal(err)
	}
	_, err = store.Replace(r2, "review/invalidate", changed)
	if !errors.Is(err, ErrStoreLockContended) || !errors.Is(err, ErrConcurrentUpdate) || errors.As(err, &conflict) {
		t.Errorf("contended = %v", err)
	}
	if err := held.release(); err != nil {
		t.Fatal(err)
	}

	// An exclusive maintenance lease blocks the shared lease of a write until
	// the caller's deadline.
	lease, err := acquireMaintenanceLock(ctx, store.maintenanceLockPath, maintenanceExclusive)
	if err != nil {
		t.Fatal(err)
	}
	deadline, stop := context.WithTimeout(ctx, 60*time.Millisecond)
	defer stop()
	_, err = store.ReplaceContext(deadline, r2, "review/invalidate", changed)
	var cancelledLock *AuthorityLockCancelledError
	if !errors.As(err, &cancelledLock) || !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("maintenance-blocked write = %v", err)
	}
	if err := lease.Release(); err != nil {
		t.Fatal(err)
	}
	final, err := store.Load()
	if err != nil || final.Revision != r2 {
		t.Errorf("refused writes must leave r2: %v", err)
	}
}

func TestContractT2LoadDoesNotCreateMaintenanceLease(t *testing.T) {
	ctx := context.Background()
	repo := initSnapshotRepo(t)
	store, err := CompactAuthoritativeStore(ctx, repo, "contract-t2-load")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.LoadContext(ctx); !os.IsNotExist(err) {
		t.Fatalf("missing record = %v", err)
	}
	if contractT2Exists(store.maintenanceLockPath) || contractT2Exists(filepath.Dir(store.maintenanceLockPath)) {
		t.Error("a missing record must not create the maintenance lease or its directory")
	}
	state := newCompactTestState(t, repo, "contract-t2-load")
	if _, err := store.Replace("", "review/start", state); err != nil {
		t.Fatal(err)
	}
	record, err := store.Load()
	if err != nil || record.Schema != compactRecordSchema || !compactStateEqual(record.State, state) {
		t.Fatalf("load = %v", err)
	}
	// A bare handle without paths reads without any lease.
	bare := CompactStore{Dir: store.Dir}
	if again, err := bare.LoadContext(ctx); err != nil || again.Revision != record.Revision {
		t.Errorf("bare handle = %v", err)
	}
	if err := os.WriteFile(store.StatePath(), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Load(); contractT2Err(err) != "invalid compact review state record" {
		t.Errorf("empty object = %v", err)
	}
}

func TestContractT2AtomicStart(t *testing.T) {
	ctx := context.Background()
	const lineage = "contract-t2-atomic"
	repo := initSnapshotRepo(t)
	store := compactAtomicStartStore(t, repo, lineage)
	request := compactAtomicStartFixture(t, repo, lineage)

	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := store.CreateOrReplayAtomicStart(cancelled, request); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled = %v", err)
	}
	mismatch := request
	mismatch.State.LineageID = "contract-t2-other"
	_, err := store.CreateOrReplayAtomicStart(ctx, mismatch)
	var conflict *CompactAtomicStartConflictError
	if !errors.As(err, &conflict) || conflict.LineageID != lineage || conflict.Field != "lineage_id" {
		t.Errorf("lineage conflict = %v", err)
	}
	foreign := request
	foreign.Binding.WorktreeIdentity = contractT2SHA("4")
	if _, err := store.CreateOrReplayAtomicStart(ctx, foreign); !errors.As(err, &conflict) || conflict.Field != "worktree_identity" {
		t.Errorf("worktree conflict = %v", err)
	}
	if contractT2Exists(store.Dir) {
		t.Fatal("refused START must not create the lineage directory")
	}

	created, err := store.CreateOrReplayAtomicStart(ctx, request)
	if err != nil || created.Replayed || created.TraceOutcome != nil {
		t.Fatalf("create = %#v %v", created, err)
	}
	if created.Record.State.InitialAtomicStart == nil || created.Record.State.CapturePhaseRevision == request.State.CapturePhaseRevision {
		t.Error("START must attach the binding and re-derive the capture-phase revision")
	}
	phase, err := deriveCompactCapturePhaseRevision(created.Record.State)
	if err != nil || phase != created.Record.State.CapturePhaseRevision {
		t.Errorf("phase = %q %v", phase, err)
	}
	wantRevision, _ := CompactRevisionForState(created.Record.State)
	contractT2Same(t, "record revision", created.Record.Revision, wantRevision)

	replayed, err := store.CreateOrReplayAtomicStart(ctx, request)
	if err != nil || !replayed.Replayed || replayed.Record.Revision != created.Record.Revision {
		t.Errorf("replay = %#v %v", replayed, err)
	}
	if err := os.WriteFile(store.StatePath(), []byte("not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err = store.CreateOrReplayAtomicStart(ctx, request)
	var corruption *CompactAtomicStartCorruptionError
	if !errors.As(err, &corruption) || corruption.LineageID != lineage {
		t.Errorf("corruption = %v", err)
	}
	if request.AdoptFrozenLensSelection(created.Record) {
		t.Error("an identical binding has nothing to adopt")
	}
	if request.AdoptFrozenLensSelection(CompactRecord{}) {
		t.Error("a record without a binding adopts nothing")
	}
}

func TestContractT2StartLock(t *testing.T) {
	path := filepath.Join(canonicalTempDir(t), "s", "LOCK")
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := acquireCompactStartLock(cancelled, path)
	var cancelledErr *AuthorityLockCancelledError
	if !errors.As(err, &cancelledErr) || !errors.Is(err, context.Canceled) || contractT2Exists(filepath.Dir(path)) {
		t.Errorf("cancelled = %v", err)
	}
	held, err := acquireLocalStoreLock(path)
	if err != nil {
		t.Fatal(err)
	}
	defer held.release()
	previous := compactStartLockTimeout
	compactStartLockTimeout = 60 * time.Millisecond
	t.Cleanup(func() { compactStartLockTimeout = previous })
	_, err = acquireCompactStartLock(context.Background(), path)
	var timeout *AuthorityLockTimeoutError
	if !errors.As(err, &timeout) || timeout.Timeout != 60*time.Millisecond {
		t.Errorf("timeout = %v", err)
	}
	if err := held.release(); err != nil {
		t.Fatal(err)
	}
	lock, err := acquireCompactStartLock(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	_ = lock.release()
}

func TestContractT2RecoveryAuthorizationBindings(t *testing.T) {
	six := compactRecoveryAuthorizationBinding("pred", "sha256:r", "sha256:t", "  actor  ", "\treason\n")
	contractT2Same(t, "six-line", six, "lsh.review-recovery-authorization/v1\npredecessor_lineage=pred\npredecessor_revision=sha256:r\ntarget_identity=sha256:t\nactor=actor\nreason=reason")
	seven := compactApprovedStagedScopeRecoveryAuthorizationBinding("pred", "sha256:r", "sha256:t", "succ", " actor", "reason ")
	contractT2Same(t, "seven-line", seven, "lsh.review-recovery-authorization/v1\npredecessor_lineage=pred\npredecessor_revision=sha256:r\ntarget_identity=sha256:t\nsuccessor_lineage=succ\nactor=actor\nreason=reason")
	binds := func(auth string) bool {
		return compactRecoverySuppliedAuthorizationBinds(auth, "pred", "sha256:r", "sha256:t", "succ", "actor", "reason")
	}
	if !binds(ReleaseScopeRecoveryAuthorization) || !binds(six) || !binds(seven) || binds(six+"\n") || binds("") || binds("free text") {
		t.Error("supplied authorization binding table")
	}
	if !sameRecoveryProjection("", ProjectionWorkspace) || !sameRecoveryProjection("", "") || sameRecoveryProjection("", ProjectionStaged) {
		t.Error("sameRecoveryProjection")
	}
	snapshot := Snapshot{Identity: "sha256:t"}
	var inexact *CompactRecoveryAuthorizationInexactError
	if err := compactRecoveryAuthorizationError(snapshot, "lsh.review-recovery-authorization/v1 anything"); !errors.As(err, &inexact) ||
		!inexact.Repairable || inexact.Projection != ProjectionWorkspace || inexact.TargetIdentity != "sha256:t" {
		t.Errorf("repairable = %#v", inexact)
	}
	snapshot.Projection = ProjectionStaged
	if err := compactRecoveryAuthorizationError(snapshot, " lsh.review-recovery-authorization/v1"); !errors.As(err, &inexact) ||
		inexact.Repairable || inexact.Projection != ProjectionStaged {
		t.Errorf("not repairable = %#v", inexact)
	}
}

func contractT2GraphRecord(t *testing.T, lineage, revision string, generation int, recovery *CompactRecoveryProvenance) CompactRecord {
	t.Helper()
	state := contractT2State(t, lineage)
	state.Generation = generation
	state.Recovery = recovery
	return CompactRecord{Schema: compactRecordSchema, Revision: revision, State: state}
}

func TestContractT2AuthorityGraph(t *testing.T) {
	records := map[string]CompactRecord{
		"a": contractT2GraphRecord(t, "a", "rev-a", 1, nil),
		"b": contractT2GraphRecord(t, "b", "rev-b", 2, &CompactRecoveryProvenance{PredecessorLineageID: "missing", PredecessorRevision: "x"}),
		"c": contractT2GraphRecord(t, "c", "rev-c", 2, &CompactRecoveryProvenance{PredecessorLineageID: "a", PredecessorRevision: "stale"}),
		"d": contractT2GraphRecord(t, "d", "rev-d", 1, &CompactRecoveryProvenance{PredecessorLineageID: "a", PredecessorRevision: "rev-a"}),
	}
	violations, children := compactAuthorityGraphViolations(records)
	if len(children) != 0 || len(violations) != 3 {
		t.Fatalf("violations=%v children=%v", violations, children)
	}
	contractT2Same(t, "dangling", contractT2Err(violations["b"]), `dangling predecessor for "b"`)
	contractT2Same(t, "mismatch", contractT2Err(violations["c"]), `predecessor revision mismatch for "c"`)
	contractT2Same(t, "edge", contractT2Err(violations["d"]), "recovery successor generation must follow predecessor")

	stores := map[string]CompactStore{}
	for lineage := range records {
		stores[lineage] = CompactStore{lineageID: lineage}
	}
	leaves := compactAuthorityLeaves(records, stores)
	if len(leaves) != 1 || leaves[0].lineageID != "a" {
		t.Errorf("leaves = %v", leaves)
	}
	blocked := compactAuthorityBlockedLineages(records, violations)
	if len(blocked) != 3 || blocked["a"] {
		t.Errorf("blocked = %v", blocked)
	}

	// Inheritance and cycles in the ancestry walk.
	inherited := map[string]CompactRecord{
		"p": contractT2GraphRecord(t, "p", "rev-p", 1, nil),
		"q": contractT2GraphRecord(t, "q", "rev-q", 2, &CompactRecoveryProvenance{PredecessorLineageID: "p"}),
		"x": contractT2GraphRecord(t, "x", "rev-x", 1, &CompactRecoveryProvenance{PredecessorLineageID: "y"}),
		"y": contractT2GraphRecord(t, "y", "rev-y", 1, &CompactRecoveryProvenance{PredecessorLineageID: "x"}),
	}
	pErr := errors.New("p broken")
	if carrier, cause := compactAuthorityBlockingCause(inherited, map[string]error{"p": pErr}, "q"); carrier != "p" || cause != pErr {
		t.Errorf("inherited = %q %v", carrier, cause)
	}
	if carrier, cause := compactAuthorityBlockingCause(inherited, map[string]error{"q": pErr}, "q"); carrier != "q" || cause != pErr {
		t.Errorf("own = %q %v", carrier, cause)
	}
	if carrier, cause := compactAuthorityBlockingCause(inherited, nil, "x"); carrier != "x" || contractT2Err(cause) != "recovery cycle" {
		t.Errorf("cycle = %q %v", carrier, cause)
	}
	if carrier, cause := compactAuthorityBlockingCause(inherited, nil, "p"); carrier != "" || cause != nil {
		t.Errorf("healthy = %q %v", carrier, cause)
	}
	if carrier, _ := compactAuthorityBlockingCause(inherited, nil, "unknown"); carrier != "" {
		t.Errorf("unknown = %q", carrier)
	}

	// Removal regression: a defect that changes text is a regression; an
	// untouched pre-existing defect is not.
	withoutA := compactRecordsWithout(records, "a")
	if len(withoutA) != 3 || len(records) != 4 {
		t.Fatal("compactRecordsWithout must copy")
	}
	contractT2Same(t, "regression", contractT2Err(compactAuthorityRemovalRegression(records, withoutA)),
		`it would introduce a new authority graph defect at "c": dangling predecessor for "c"`)
	if err := compactAuthorityRemovalRegression(records, compactRecordsWithout(records, "b")); err != nil {
		t.Errorf("removing a defective leaf = %v", err)
	}
}

func TestContractT2OperationalFailure(t *testing.T) {
	pathErr := &os.PathError{Op: "open", Path: "/x", Err: syscall.EACCES}
	for _, tc := range []struct {
		name string
		err  error
		want bool
	}{
		{"canceled", fmt.Errorf("w: %w", context.Canceled), true},
		{"deadline", context.DeadlineExceeded, true},
		{"concurrent", &CompactRevisionConflictError{}, true},
		{"lock timeout", &AuthorityLockTimeoutError{}, true},
		{"lock cancelled", &AuthorityLockCancelledError{}, true},
		{"git timeout", &GitCommandTimeoutError{}, true},
		{"git command", &GitCommandError{}, true},
		{"git process", &GitProcessControlError{}, true},
		{"path error", pathErr, true},
		{"missing path", &os.PathError{Op: "open", Path: "/x", Err: os.ErrNotExist}, false},
		{"semantic", &CompactSemanticStateError{}, false},
		{"checksum", errors.New("compact review state checksum mismatch"), false},
		{"nil", nil, false},
	} {
		if got := IsCompactAuthorityOperationalFailure(tc.err); got != tc.want {
			t.Errorf("%s = %v", tc.name, got)
		}
	}
}

func TestContractT2CompatibilityPredicates(t *testing.T) {
	kinds := []TargetKind{TargetCurrentChanges, TargetBaseDiff, TargetBaseWorkspaceOverlay, TargetFixDiff}
	for _, existing := range kinds {
		for _, requested := range kinds {
			want := existing == requested ||
				existing == TargetCurrentChanges && requested == TargetBaseDiff || existing == TargetBaseDiff && requested == TargetCurrentChanges
			if compactStartTargetKindsCompatible(existing, requested) != want {
				t.Errorf("kinds %s/%s", existing, requested)
			}
		}
	}
	for _, tc := range []struct {
		ek   TargetKind
		ep   Projection
		rk   TargetKind
		rp   Projection
		want bool
	}{
		{TargetFixDiff, "", TargetFixDiff, ProjectionWorkspace, true},
		{TargetCurrentChanges, ProjectionStaged, TargetBaseDiff, "", true},
		{TargetBaseDiff, "", TargetCurrentChanges, ProjectionStaged, true},
		{TargetBaseWorkspaceOverlay, ProjectionStaged, TargetBaseDiff, ProjectionWorkspace, false},
		{TargetFixDiff, ProjectionStaged, TargetFixDiff, ProjectionWorkspace, false},
	} {
		if compactTargetProjectionsCompatible(tc.ek, tc.ep, tc.rk, tc.rp) != tc.want {
			t.Errorf("projections %v", tc)
		}
	}
	for _, tc := range []struct {
		budget, cumulative, want int
		err                      bool
	}{
		{10, 4, 6, false}, {10, 10, 0, false}, {10, 11, 0, true}, {-1, 0, 0, true}, {10, -1, 0, true},
	} {
		got, err := compactCorrectionRemainingBudget(CompactState{CorrectionBudget: tc.budget, CumulativeCorrectionLines: tc.cumulative})
		if got != tc.want || (err != nil) != tc.err {
			t.Errorf("budget %v = %d %v", tc, got, err)
		}
		if err != nil {
			contractT2Same(t, "budget text", err.Error(), "compact correction accounting cannot derive a remaining budget")
		}
	}
	if !compactEscalatedRecoveryTargetChanged(Snapshot{CandidateTree: "a", Identity: "1"}, Snapshot{CandidateTree: "b", Identity: "2"}) ||
		compactEscalatedRecoveryTargetChanged(Snapshot{CandidateTree: "a", Identity: "1"}, Snapshot{CandidateTree: "b", Identity: "1"}) ||
		compactEscalatedRecoveryTargetChanged(Snapshot{CandidateTree: "a", Identity: "1"}, Snapshot{CandidateTree: "a", Identity: "2"}) {
		t.Error("escalated target change needs both tree and identity to differ")
	}
	for state, want := range map[State]bool{StateReviewing: true, StateCorrectionRequired: true, StateValidating: true,
		StateApproved: false, StateEscalated: false, StateInvalidated: false} {
		if compactAtomicStartActive(state) != want {
			t.Errorf("active %s", state)
		}
	}
	state := contractT2State(t, "contract-t2-pred")
	if compactHistoricalFailedValidator(state) || compactCorrectionRecoveryDisposition(state, state.InitialSnapshot) != "" {
		t.Error("a reviewing state is neither a historical failed validator nor recoverable")
	}
}

func TestContractT2SuccessorImmutability(t *testing.T) {
	previous := contractT2State(t, "contract-t2-successor")
	invalidated := previous
	if err := invalidated.Invalidate("why"); err != nil {
		t.Fatal(err)
	}
	if err := validateCompactSuccessor(contractT2SHA("1"), previous, invalidated, "review/invalidate"); err != nil {
		t.Errorf("invalidate = %v", err)
	}
	binding := CompactAtomicStartBinding{LineageID: previous.LineageID}
	rebound := invalidated
	rebound.InitialAtomicStart = &binding
	for _, tc := range []struct {
		name      string
		next      CompactState
		operation string
		want      string
	}{
		{"binding", rebound, "review/invalidate", "review transaction successor is invalid: compact initial atomic START binding is immutable"},
		{"tier", func() CompactState { next := invalidated; next.RiskLevel = RiskHigh; return next }(), "review/invalidate",
			"review transaction successor is invalid: compact review scope, tier, policy, request context, agent escalation, budget, and runtime are immutable"},
		{"runtime", func() CompactState { next := invalidated; next.RuntimeAgent = "other"; return next }(), "review/invalidate",
			"review transaction successor is invalid: compact review scope, tier, policy, request context, agent escalation, budget, and runtime are immutable"},
		{"operation", invalidated, "review/unknown", `review transaction successor is invalid: unsupported compact operation "review/unknown"`},
		{"invalidate phase", func() CompactState { next := invalidated; next.CapturePhaseEpoch++; return next }(), "review/invalidate",
			"review transaction successor is invalid: invalidation must retain a pristine reviewing authority"},
		{"complete-review", invalidated, "review/complete-review", "review transaction successor is invalid: invalid compact review completion"},
		{"begin-fix", invalidated, "review/begin-fix", "review transaction successor is invalid: invalid compact correction start"},
		{"complete-fix", invalidated, "review/complete-fix", "review transaction successor is invalid: invalid compact correction completion"},
		{"verification", invalidated, "review/complete-correction-verification", "review transaction successor is invalid: invalid terminal compact targeted validation"},
		{"reopen", invalidated, CompactResultReopenOperation,
			"review transaction successor is invalid: reviewer result reopen must append one audit record returning an uncorrected authority to reviewing"},
	} {
		err := validateCompactSuccessor(contractT2SHA("1"), previous, tc.next, tc.operation)
		contractT2Same(t, tc.name, contractT2Err(err), tc.want)
		if !errors.Is(err, ErrInvalidSuccessor) {
			t.Errorf("%s must wrap ErrInvalidSuccessor", tc.name)
		}
	}
	if !equalCompactAdmittedRoleResults(nil, []CompactAdmittedRoleResult{}) ||
		equalCompactAdmittedRoleResults(nil, []CompactAdmittedRoleResult{{}}) ||
		!equalCompactAdmittedRoleResults([]CompactAdmittedRoleResult{{Value: nil}}, []CompactAdmittedRoleResult{{Value: json.RawMessage(`{}`)}}) {
		t.Error("admitted results compare by tuple and digest, not by value bytes")
	}
}

func TestContractT2Trace(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a", "b", "trace.jsonl")
	entry := CompactTraceEntry{Operation: "review/start", Revision: "r1", State: StateReviewing, RecordedAt: "t1"}
	outcome, err := recordCompactTrace(path, entry)
	if err != nil || !outcome.Persisted || outcome.ErrorClass != "" || outcome.Revision != "r1" || outcome.Operation != "review/start" {
		t.Fatalf("persisted = %#v %v", outcome, err)
	}
	entry2 := CompactTraceEntry{Operation: "review/x", PreviousRevision: "r1", Revision: "r2", State: StateInvalidated, RecordedAt: "t2"}
	if _, err := recordCompactTrace(path, entry2); err != nil {
		t.Fatal(err)
	}
	payload, _ := os.ReadFile(path)
	contractT2Same(t, "trace file", string(payload),
		`{"operation":"review/start","revision":"r1","state":"reviewing","recorded_at":"t1"}`+"\n"+
			`{"operation":"review/x","previous_revision":"r1","revision":"r2","state":"invalidated","recorded_at":"t2"}`+"\n")
	if info, _ := os.Stat(path); info.Mode().Perm() != 0o644 {
		t.Errorf("trace mode = %v", info.Mode())
	}
	sum := sha256.Sum256([]byte("lsh.compact-trace-entry/v1\nreview/start\nr1"))
	contractT2Same(t, "identity", outcome.Identity(), "sha256:"+hex.EncodeToString(sum[:]))

	blocker := filepath.Join(dir, "file")
	if err := os.WriteFile(blocker, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	outcome, err = recordCompactTrace(filepath.Join(blocker, "x", "trace"), entry)
	if outcome.Persisted || outcome.ErrorClass != "mkdir_failed" || !strings.HasPrefix(contractT2Err(err), "review trace mkdir_failed: ") {
		t.Errorf("mkdir = %#v %v", outcome, err)
	}
	outcome, err = recordCompactTrace(dir, entry)
	if outcome.Persisted || outcome.ErrorClass != "open_failed" || outcome.Revision != "r1" || err == nil {
		t.Errorf("open = %#v %v", outcome, err)
	}

	var warned []string
	previous := compactTraceWarn
	compactTraceWarn = func(operation, path string, err error) { warned = append(warned, operation+"|"+path) }
	t.Cleanup(func() { compactTraceWarn = previous })
	compactTraceWarn("op", "/p", errors.New("e"))
	if len(warned) != 1 || warned[0] != "op|/p" {
		t.Errorf("warn seam = %v", warned)
	}
}
