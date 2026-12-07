package reviewtransaction

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/gentleman-programming/gentle-ai/v5/internal/pathquote"
)

// Characterization tests for unit T10 (docs/specs/go/reviewtransaction-t10.md):
// compact_abandon.go, compact_inspect.go, status.go, lineage_occupancy.go,
// status_phase_timings.go, review_session_permission.go.

func contractT10Same(t *testing.T, label, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("%s:\n got: %s\nwant: %s", label, got, want)
	}
}

func contractT10Err(err error) string {
	if err == nil {
		return "<nil>"
	}
	return err.Error()
}

func contractT10JSON(t *testing.T, value any) string {
	t.Helper()
	payload, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(payload)
}

func contractT10Dir(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

// contractT10Repo creates an empty Git repository with an isolated
// configuration and returns its canonical root.
func contractT10Repo(t *testing.T) string {
	t.Helper()
	home := contractT10Dir(t)
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	root := contractT10Dir(t)
	if output, err := exec.Command("git", "init", "-q", root).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, output)
	}
	return root
}

// contractT10Base is the authority root of a repository created by
// contractT10Repo (a plain, non-worktree checkout).
func contractT10Base(repo string) string {
	return filepath.Join(repo, ".git", "lsh", "review-transactions")
}

func contractT10Mkdir(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
}

func contractT10Write(t *testing.T, path, payload string) {
	t.Helper()
	contractT10Mkdir(t, filepath.Dir(path))
	if err := os.WriteFile(path, []byte(payload), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestContractT10Constants(t *testing.T) {
	got := []string{
		CompactAbandonAuthorizationSchema, compactLegacyAbandonAuthorizationSchema, compactAbandonUnavailable,
		CompactAbandonReasonOperatorDisposition, CompactAbandonReasonRetiredSchema,
		compactInspectionEntryMissing, compactInspectionEntryUnreadable, compactInspectionEntryMalformed,
		compactInspectionEntryOutdated, compactInspectionEntryUnexpected,
		CompactRecoveryEdgeExitAbandon, CompactRecoveryEdgeExitRepair,
		ReviewAuthorityStatusSchema,
		string(AuthorityStatusClean), string(AuthorityStatusActive), string(AuthorityStatusApproved), string(AuthorityStatusEscalated),
		string(AuthorityStatusInvalid), string(AuthorityStatusInvalidated), string(AuthorityStatusIncomplete), string(AuthorityStatusReset),
		string(AuthorityStatusSuperseded), string(AuthorityStatusRecovered),
		string(AuthorityVersionCompact),
		string(AuthorityLockOwned), string(AuthorityLockReleased), string(AuthorityLockAmbiguous),
		string(StatusPhaseRepositoryIdentityResolution), string(StatusPhaseSnapshotConstruction),
		string(StatusPhaseImplicitBaseRangeDerivation), string(StatusPhasePredecessorConsumptionAncestry),
		rddSessionPermissionSchema, rddSessionPermissionPrefix, rddSessionPermissionSuffix,
		string(rddSessionPermissionPayload),
	}
	want := []string{
		"lsh.review-abandon-authorization/v2", "lsh.review-abandon-authorization/v1", "unavailable",
		"operator_disposition", "retired_schema",
		"missing_compact_state", "unreadable_compact_state", "malformed_compact_state",
		"outdated_compact_state", "unexpected_authority_root_entry",
		"review abandon", "review repair",
		"lsh.review-authority-status/v1",
		"clean", "active", "approved", "escalated",
		"invalid", "invalidated", "incomplete-store-entry", "reset-in-progress",
		"superseded", "recovered",
		"compact-v2",
		"owned", "released", "ambiguous",
		"repository_identity_resolution", "snapshot_construction",
		"implicit_base_range_derivation", "predecessor_consumption_ancestry",
		"lsh.review-session-permission/v1", "session-permission-", ".json",
		"{\"schema\":\"lsh.review-session-permission/v1\"}\n",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("constants = %q", got)
	}
	if !reflect.DeepEqual(statusPhasesInOrder, []StatusPhase{
		StatusPhaseRepositoryIdentityResolution, StatusPhaseSnapshotConstruction,
		StatusPhaseImplicitBaseRangeDerivation, StatusPhasePredecessorConsumptionAncestry,
	}) {
		t.Errorf("phase order = %q", statusPhasesInOrder)
	}
	contractT10Same(t, "session sentinel", ErrRDDSessionPermissionSession.Error(), "review session permission needs a usable session id")
	contractT10Same(t, "corrupt sentinel", ErrRDDSessionPermissionCorrupt.Error(),
		"clone-local review session permission is corrupt; run `lsh review consent revoke` to clear it")
	for _, reason := range []string{"operator_disposition", "retired_schema"} {
		if !validCompactAbandonReason(reason) {
			t.Errorf("reason %q refused", reason)
		}
	}
	for _, reason := range []string{"", "Operator_disposition", " operator_disposition", "because"} {
		if validCompactAbandonReason(reason) {
			t.Errorf("reason %q accepted", reason)
		}
	}
}

func TestContractT10AbandonBindingText(t *testing.T) {
	plain := CompactDiscardedWorkSummary{CapturedLensResults: []string{"01-security", "02-tests"}, FindingsPresent: true}
	contractT10Same(t, "plain binding",
		RenderCompactAbandonAuthorization("lin", "sha256:r", "sha256:s", "  ann  ", "operator_disposition", plain),
		"lsh.review-abandon-authorization/v2\nlineage=lin\nrevision=sha256:r\nsnapshot_identity=sha256:s\nreason=operator_disposition\n"+
			"captured_lens_results=01-security,02-tests\nfindings_present=true\nactor=ann")
	unverifiable := CompactDiscardedWorkSummary{CapturedLensResults: []string{}, Unverifiable: true}
	contractT10Same(t, "unverifiable binding",
		RenderCompactAbandonAuthorization("lin", "unavailable", "unavailable", "ann", " reason ", unverifiable),
		"lsh.review-abandon-authorization/v2\nlineage=lin\nrevision=unavailable\nsnapshot_identity=unavailable\nreason= reason \n"+
			"captured_lens_results=\nfindings_present=false\nactor=ann\ndiscarded_work=unverifiable")
	eligibility := CompactAbandonEligibility{Revision: "r", SnapshotIdentity: "s", DiscardedWork: CompactDiscardedWorkSummary{}, suffix: "\ncascade=x"}
	contractT10Same(t, "eligibility binding", eligibility.Authorization("lin", "ann", "retired_schema"),
		"lsh.review-abandon-authorization/v2\nlineage=lin\nrevision=r\nsnapshot_identity=s\nreason=retired_schema\n"+
			"captured_lens_results=\nfindings_present=false\nactor=ann\ncascade=x")
	contractT10Same(t, "rerun", compactAbandonV2Rerun("/r e", "lin", "rev", " ann ", "operator_disposition", "B"),
		"Re-run `lsh review abandon --cwd \"/r e\" --lineage \"lin\" --expected-revision \"rev\" --reason \"operator_disposition\" --actor \"ann\" --maintainer-authorization <the exact binding below>` using schema lsh.review-abandon-authorization/v2:\nB")
	contractT10Same(t, "summary JSON", contractT10JSON(t, CompactDiscardedWorkSummary{}),
		`{"captured_lens_results":null,"findings_present":false}`)
	contractT10Same(t, "proof JSON", contractT10JSON(t, CompactAbandonmentProof{
		Schema: CompactAbandonAuthorizationSchema, LineageID: "l", Revision: "r", SnapshotIdentity: "s",
		DiscardedWork: CompactDiscardedWorkSummary{CapturedLensResults: []string{}, Unverifiable: true},
	}), `{"schema":"lsh.review-abandon-authorization/v2","lineage_id":"l","revision":"r","snapshot_identity":"s","discarded_work":{"captured_lens_results":[],"findings_present":false,"unverifiable":true}}`)
	contractT10Same(t, "proof JSON with binding", contractT10JSON(t, CompactAbandonmentProof{AuthorizationBinding: "b"}),
		`{"schema":"","lineage_id":"","revision":"","snapshot_identity":"","discarded_work":{"captured_lens_results":null,"findings_present":false},"authorization_binding":"b"}`)
	contractT10Same(t, "pristine proof JSON", contractT10JSON(t, CompactPristineAbandonmentProof{LineageID: "l", Revision: "r", SnapshotIdentity: "s", State: StateReviewing}),
		`{"lineage_id":"l","revision":"r","snapshot_identity":"s","state":"reviewing"}`)
	contractT10Same(t, "incomplete proof JSON", contractT10JSON(t, CompactIncompleteAbandonmentProof{LineageID: "l"}),
		`{"lineage_id":"l","revision":"","snapshot_identity":"","captured_lenses":null,"uncaptured_lenses":null}`)
}

func contractT10Successor(lineage, predecessor string) CompactRecord {
	record := CompactRecord{Revision: "rev-" + lineage}
	record.State.LineageID = lineage
	if predecessor != "" {
		record.State.Recovery = &CompactRecoveryProvenance{PredecessorLineageID: predecessor, PredecessorRevision: "rev-" + predecessor}
	}
	return record
}

func TestContractT10AbandonDescendantsAndResult(t *testing.T) {
	records := map[string]CompactRecord{
		"root": contractT10Successor("root", ""),
		"b":    contractT10Successor("b", "root"),
		"a":    contractT10Successor("a", "root"),
		"c":    contractT10Successor("c", "a"),
		"d":    contractT10Successor("d", "c"),
		"e":    contractT10Successor("e", "b"),
		"up":   contractT10Successor("up", ""),
		"x":    contractT10Successor("x", "up"),
		"loop": contractT10Successor("loop", "d"),
	}
	if got := compactAbandonDescendants(records, "root"); !reflect.DeepEqual(got, []string{"loop", "d", "c", "e", "a", "b"}) {
		t.Errorf("descendants(root) = %q", got)
	}
	if got := compactAbandonDescendants(records, "c"); !reflect.DeepEqual(got, []string{"loop", "d"}) {
		t.Errorf("descendants(c) = %q", got)
	}
	if got := compactAbandonDescendants(records, "absent"); got == nil || len(got) != 0 {
		t.Errorf("descendants(absent) = %#v", got)
	}
	cycle := map[string]CompactRecord{"p": contractT10Successor("p", "q"), "q": contractT10Successor("q", "p")}
	if got := compactAbandonDescendants(cycle, "p"); !reflect.DeepEqual(got, []string{"q"}) {
		t.Errorf("descendants in cycle = %q", got)
	}

	base := "/b"
	own := CompactReclaimRecord{LineageID: "lin", SourcePath: "/b/v2/lin", QuarantinePath: "q-own"}
	other := CompactReclaimRecord{LineageID: "lin", SourcePath: "/elsewhere", QuarantinePath: "q-other"}
	leaf := CompactReclaimRecord{LineageID: "leaf", SourcePath: "/b/v2/leaf", QuarantinePath: "q-leaf"}
	result := compactAbandonResult("lin", base, []CompactReclaimRecord{leaf, own, other})
	if result.QuarantinePath != "q-own" || !reflect.DeepEqual(result.Cascaded, []CompactReclaimRecord{leaf, other}) {
		t.Errorf("own-source primary = %#v", result)
	}
	result = compactAbandonResult("lin", base, []CompactReclaimRecord{other, leaf, other})
	if result.QuarantinePath != "q-other" || len(result.Cascaded) != 2 || result.Cascaded[0].QuarantinePath != "q-other" {
		t.Errorf("last same-lineage primary = %#v", result)
	}
	result = compactAbandonResult("lin", base, []CompactReclaimRecord{leaf, {LineageID: "mid", QuarantinePath: "q-mid"}})
	if result.LineageID != "lin" || result.QuarantinePath != "q-mid" || !reflect.DeepEqual(result.Cascaded, []CompactReclaimRecord{leaf}) {
		t.Errorf("fallback primary = %#v", result)
	}
	result = compactAbandonResult("lin", base, []CompactReclaimRecord{own})
	if result.Cascaded != nil {
		t.Errorf("single record cascaded = %#v", result.Cascaded)
	}
}

func TestContractT10AbandonResidue(t *testing.T) {
	dir := contractT10Dir(t)
	contractT10Write(t, filepath.Join(dir, "entry", "b.txt"), "b")
	contractT10Mkdir(t, filepath.Join(dir, "entry", "a-dir"))
	got, err := compactAbandonResidue(filepath.Join(dir, "entry"))
	if err != nil || !reflect.DeepEqual(got, []string{"a-dir", "b.txt"}) {
		t.Errorf("residue = %q, %v", got, err)
	}
	contractT10Write(t, filepath.Join(dir, "file"), "x")
	got, err = compactAbandonResidue(filepath.Join(dir, "file"))
	if err != nil || got == nil || len(got) != 0 {
		t.Errorf("file residue = %#v, %v", got, err)
	}
	_, err = compactAbandonResidue(filepath.Join(dir, "missing"))
	if err == nil || !strings.HasPrefix(err.Error(), "inspect abandon target: ") || !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("missing residue error = %v", err)
	}
	present, err := compactAbandonEntryPresent(filepath.Join(dir, "missing"))
	if present || err != nil {
		t.Errorf("missing present = %v, %v", present, err)
	}
	present, err = compactAbandonEntryPresent(filepath.Join(dir, "file"))
	if !present || err != nil {
		t.Errorf("file present = %v, %v", present, err)
	}
	_, err = compactAbandonEntryPresent(filepath.Join(dir, "file", "below"))
	if err == nil || !strings.HasPrefix(err.Error(), "inspect abandon target: ") {
		t.Errorf("not-a-directory error = %v", err)
	}
}

func TestContractT10AbandonRequestValidation(t *testing.T) {
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	valid := CompactAbandonRequest{LineageID: "lin", ExpectedRevision: "r", Reason: "operator_disposition", Actor: "ann"}
	if _, err := AbandonCompactStore(canceled, "/nonexistent", valid); !errors.Is(err, context.Canceled) {
		t.Errorf("canceled = %v", err)
	}
	cases := []struct {
		name    string
		mutate  func(*CompactAbandonRequest)
		message string
	}{
		{"lineage", func(r *CompactAbandonRequest) { r.LineageID = "Bad" }, "lineage_id must be a canonical lowercase kebab-case identifier of at most 128 bytes"},
		{"lineage before reason", func(r *CompactAbandonRequest) { r.LineageID = ""; r.Reason = "" }, "lineage_id must be a canonical lowercase kebab-case identifier of at most 128 bytes"},
		{"reason", func(r *CompactAbandonRequest) { r.Reason = " \t" }, "review abandon requires a non-empty reason and actor"},
		{"actor", func(r *CompactAbandonRequest) { r.Actor = "" }, "review abandon requires a non-empty reason and actor"},
		{"revision", func(r *CompactAbandonRequest) { r.ExpectedRevision = "  " }, "review abandon requires the exact current store revision"},
	}
	for _, testCase := range cases {
		request := valid
		testCase.mutate(&request)
		result, err := AbandonCompactStore(context.Background(), "/nonexistent", request)
		contractT10Same(t, testCase.name, contractT10Err(err), testCase.message)
		if !reflect.DeepEqual(result, CompactAbandonResult{}) {
			t.Errorf("%s: result = %#v", testCase.name, result)
		}
	}
}

// TestContractT10AbandonInterruptedEntry drives the whole V2 authorization
// gate against an entry with no review-state.json, which needs no real
// compact authority.
func TestContractT10AbandonInterruptedEntry(t *testing.T) {
	repo := contractT10Repo(t)
	ctx := context.Background()
	base := contractT10Base(repo)
	lineage := "interrupted-start"
	entry := filepath.Join(base, "v2", lineage)

	eligibility, err := InspectCompactPristineAbandonment(ctx, repo, lineage)
	if err != nil || !reflect.DeepEqual(eligibility, CompactAbandonEligibility{}) {
		t.Fatalf("absent eligibility = %#v, %v", eligibility, err)
	}
	if _, statErr := os.Stat(base); statErr == nil {
		// reviewAuthorityRoot never creates the authority root.
		t.Fatalf("inspection created %s", base)
	}
	eligibility, err = InspectCompactPristineAbandonment(ctx, repo, "Not-Canonical")
	if err != nil || eligibility.Eligible {
		t.Fatalf("invalid lineage eligibility = %#v, %v", eligibility, err)
	}

	contractT10Write(t, filepath.Join(entry, "notes.txt"), "residue")
	contractT10Mkdir(t, filepath.Join(entry, "sub"))
	eligibility, err = InspectCompactPristineAbandonment(ctx, repo, lineage)
	if err != nil {
		t.Fatal(err)
	}
	if !eligibility.Eligible || eligibility.Revision != "unavailable" || eligibility.SnapshotIdentity != "unavailable" ||
		!reflect.DeepEqual(eligibility.DiscardedWork, CompactDiscardedWorkSummary{CapturedLensResults: []string{}, Unverifiable: true}) ||
		eligibility.Cascade != nil || eligibility.suffix != "" {
		t.Fatalf("eligibility = %#v", eligibility)
	}
	binding := "lsh.review-abandon-authorization/v2\nlineage=interrupted-start\nrevision=unavailable\nsnapshot_identity=unavailable\n" +
		"reason=operator_disposition\ncaptured_lens_results=\nfindings_present=false\nactor=ann\ndiscarded_work=unverifiable"
	contractT10Same(t, "eligibility authorization", eligibility.Authorization(lineage, " ann ", "operator_disposition"), binding)

	request := CompactAbandonRequest{LineageID: lineage, ExpectedRevision: "unavailable", Reason: " operator_disposition ", Actor: " ann "}
	rerun := func(reason, text string) string {
		return fmt.Sprintf("Re-run `lsh review abandon --cwd %q --lineage %q --expected-revision \"unavailable\" --reason %q --actor \"ann\" --maintainer-authorization <the exact binding below>` using schema lsh.review-abandon-authorization/v2:\n%s",
			repo, lineage, reason, text)
	}
	stale := request
	stale.ExpectedRevision = "sha256:old"
	_, err = AbandonCompactStore(ctx, repo, stale)
	contractT10Same(t, "stale revision", contractT10Err(err), `review transaction changed concurrently: expected compact revision "sha256:old", current "unavailable"`)
	if !errors.Is(err, ErrConcurrentUpdate) {
		t.Errorf("stale revision does not wrap ErrConcurrentUpdate")
	}

	legacy := request
	legacy.Reason = "anything"
	legacy.MaintainerAuthorization = "lsh.review-abandon-authorization/v1\nwhatever"
	_, err = AbandonCompactStore(ctx, repo, legacy)
	contractT10Same(t, "v1 refusal", contractT10Err(err), "review abandon refused: v1 maintainer authorization is retired. "+
		rerun("operator_disposition", binding))

	badReason := request
	badReason.Reason = "because"
	badReason.MaintainerAuthorization = binding
	_, err = AbandonCompactStore(ctx, repo, badReason)
	contractT10Same(t, "reason refusal", contractT10Err(err), `review abandon requires reason "operator_disposition" or "retired_schema"`)

	// The reason is checked against the vocabulary untrimmed, so padding is refused.
	padded := request
	padded.MaintainerAuthorization = binding
	_, err = AbandonCompactStore(ctx, repo, padded)
	contractT10Same(t, "padded reason refusal", contractT10Err(err), `review abandon requires reason "operator_disposition" or "retired_schema"`)

	request.Reason = "operator_disposition"
	wrong := request
	wrong.MaintainerAuthorization = binding + "\n"
	_, err = AbandonCompactStore(ctx, repo, wrong)
	contractT10Same(t, "binding refusal", contractT10Err(err),
		"review abandon requires an exact maintainer authorization binding (schema lsh.review-abandon-authorization/v2 over lineage interrupted-start@unavailable, snapshot unavailable, reason, discarded work, and every entry that moves with it). "+
			rerun("operator_disposition", binding))
	retired := request
	retired.Reason = "retired_schema"
	retired.MaintainerAuthorization = binding
	_, err = AbandonCompactStore(ctx, repo, retired)
	if err == nil || !strings.HasSuffix(err.Error(), strings.Replace(binding, "reason=operator_disposition", "reason=retired_schema", 1)) {
		t.Errorf("retired_schema binding refusal = %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(base, "quarantine")); !os.IsNotExist(statErr) {
		t.Fatalf("a refusal created the quarantine root: %v", statErr)
	}
	if _, statErr := os.Stat(filepath.Join(base, "v2", "LOCK")); statErr != nil {
		t.Fatalf("abandonment did not take the v2 store lock: %v", statErr)
	}

	request.MaintainerAuthorization = binding
	request.AbandonedAt = time.Date(2026, 3, 4, 5, 6, 7, 8, time.FixedZone("x", 3600))
	result, err := AbandonCompactStore(ctx, repo, request)
	if err != nil {
		t.Fatal(err)
	}
	if result.Cascaded != nil || result.Status != CompactReclaimCommitted || result.LineageID != lineage || result.Actor != "ann" ||
		result.Reason != "operator_disposition" || !result.ReclaimedAt.Equal(request.AbandonedAt) || result.ReclaimedAt.Location() != time.UTC ||
		result.SourcePath != entry || !reflect.DeepEqual(result.Residue, []string{"notes.txt", "sub"}) {
		t.Fatalf("result = %#v", result)
	}
	contractT10Same(t, "abandonment proof", contractT10JSON(t, result.Abandonment),
		`{"schema":"lsh.review-abandon-authorization/v2","lineage_id":"interrupted-start","revision":"unavailable","snapshot_identity":"unavailable","discarded_work":{"captured_lens_results":[],"findings_present":false,"unverifiable":true}}`)
	if _, statErr := os.Stat(entry); !os.IsNotExist(statErr) {
		t.Fatalf("entry survived: %v", statErr)
	}
	if payload, readErr := os.ReadFile(filepath.Join(result.QuarantinePath, "residue", "notes.txt")); readErr != nil || string(payload) != "residue" {
		t.Fatalf("residue not byte-preserved: %q, %v", payload, readErr)
	}
	if !strings.HasPrefix(filepath.Base(result.QuarantinePath), lineage+"-") || filepath.Dir(result.QuarantinePath) != filepath.Join(base, "quarantine") {
		t.Fatalf("quarantine path = %s", result.QuarantinePath)
	}

	// Exact replay converges on the committed record; nothing new is minted.
	replayed, err := AbandonCompactStore(ctx, repo, request)
	if err != nil || replayed.QuarantinePath != result.QuarantinePath || replayed.Cascaded != nil {
		t.Fatalf("replay = %#v, %v", replayed, err)
	}
	refusal := func(name string) string {
		return fmt.Sprintf("review abandon refused: lineage %q holds no review authority entry and no committed abandonment record matches the request; if a prior abandonment was interrupted, the prepared reclaim-record.json under %s locates the moved residue for manual reconciliation",
			name, filepath.Join(base, "quarantine"))
	}
	for name, mutate := range map[string]func(*CompactAbandonRequest){
		"actor":         func(r *CompactAbandonRequest) { r.Actor = "bob" },
		"revision":      func(r *CompactAbandonRequest) { r.ExpectedRevision = "sha256:x" },
		"authorization": func(r *CompactAbandonRequest) { r.MaintainerAuthorization = binding + "\n" },
		"reason":        func(r *CompactAbandonRequest) { r.Reason = "retired_schema" },
	} {
		mismatch := request
		mutate(&mismatch)
		replayed, err = AbandonCompactStore(ctx, repo, mismatch)
		contractT10Same(t, "replay mismatch "+name, contractT10Err(err), refusal(lineage))
		if !reflect.DeepEqual(replayed, CompactAbandonResult{}) {
			t.Errorf("replay mismatch %s result = %#v", name, replayed)
		}
	}
	entries, err := os.ReadDir(filepath.Join(base, "quarantine"))
	if err != nil || len(entries) != 1 {
		t.Fatalf("quarantine entries = %d, %v", len(entries), err)
	}
}

func contractT10QuarantineRecord(t *testing.T, root, name string, record CompactReclaimRecord) {
	t.Helper()
	payload, err := json.Marshal(record)
	if err != nil {
		t.Fatal(err)
	}
	contractT10Write(t, filepath.Join(root, name, "reclaim-record.json"), string(payload))
}

func TestContractT10AbandonReplayMatching(t *testing.T) {
	base := contractT10Dir(t)
	request := CompactAbandonRequest{LineageID: "lin", ExpectedRevision: "r", Reason: "operator_disposition", Actor: " ann "}
	if _, err := replayCommittedCompactAbandonment(base, request); err == nil ||
		!strings.Contains(err.Error(), `lineage "lin" holds no review authority entry`) {
		t.Fatalf("missing quarantine root = %v", err)
	}
	contractT10Write(t, filepath.Join(base, "quarantine"), "not a directory")
	if _, err := replayCommittedCompactAbandonment(base, request); err == nil ||
		!strings.HasPrefix(err.Error(), "inspect quarantine for abandonment replay: ") {
		t.Fatalf("unreadable quarantine root = %v", err)
	}
	if err := os.Remove(filepath.Join(base, "quarantine")); err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(base, "quarantine")
	summary := CompactDiscardedWorkSummary{CapturedLensResults: []string{}}
	rebuilt := RenderCompactAbandonAuthorization("lin", "r", "s", "ann", "operator_disposition", summary)
	request.MaintainerAuthorization = rebuilt
	proof := func(binding string) *CompactAbandonmentProof {
		return &CompactAbandonmentProof{Schema: CompactAbandonAuthorizationSchema, LineageID: "lin", Revision: "r", SnapshotIdentity: "s",
			DiscardedWork: summary, AuthorizationBinding: binding}
	}
	record := func(source, marker string, p *CompactAbandonmentProof) CompactReclaimRecord {
		return CompactReclaimRecord{Schema: CompactReclaimRecordSchema, Status: CompactReclaimCommitted, LineageID: "lin",
			Reason: "operator_disposition", Actor: "ann", SourcePath: source, QuarantinePath: marker, Abandonment: p}
	}
	prepared := record("/src", "prepared", proof(""))
	prepared.Status = CompactReclaimPrepared
	contractT10QuarantineRecord(t, root, "a-prepared", prepared)
	legacyProof := proof("")
	legacyProof.Schema = compactLegacyAbandonAuthorizationSchema
	contractT10QuarantineRecord(t, root, "b-legacy", record("/src", "legacy", legacyProof))
	contractT10QuarantineRecord(t, root, "c-noproof", record("/src", "noproof", nil))
	contractT10Write(t, filepath.Join(root, "d-garbage", "reclaim-record.json"), "{")
	contractT10Write(t, filepath.Join(root, "e-file"), "x")
	if _, err := replayCommittedCompactAbandonment(base, request); err == nil {
		t.Fatal("non-matching records matched")
	}
	contractT10QuarantineRecord(t, root, "f-rebuilt", record("/elsewhere", "rebuilt", proof("")))
	got, err := replayCommittedCompactAbandonment(base, request)
	if err != nil || got.QuarantinePath != "rebuilt" {
		t.Fatalf("rebuilt binding replay = %#v, %v", got, err)
	}
	contractT10QuarantineRecord(t, root, "g-later", record("/also-elsewhere", "later", proof("")))
	if got, _ = replayCommittedCompactAbandonment(base, request); got.QuarantinePath != "rebuilt" {
		t.Fatalf("first match must win among non-own sources: %q", got.QuarantinePath)
	}
	contractT10QuarantineRecord(t, root, "0-own", record(filepath.Join(base, "v2", "lin"), "own", proof("")))
	if got, _ = replayCommittedCompactAbandonment(base, request); got.QuarantinePath != "own" {
		t.Fatalf("own-source record must win: %q", got.QuarantinePath)
	}
	// A stored binding replaces the rebuilt one entirely.
	stored := CompactAbandonRequest{LineageID: "lin", ExpectedRevision: "r", Reason: "operator_disposition", Actor: "ann", MaintainerAuthorization: "custom"}
	contractT10QuarantineRecord(t, root, "h-stored", record("/x", "stored", proof("custom")))
	if got, err = replayCommittedCompactAbandonment(base, stored); err != nil || got.QuarantinePath != "stored" {
		t.Fatalf("stored binding replay = %#v, %v", got, err)
	}
}

func TestContractT10InventoryShapes(t *testing.T) {
	repo := contractT10Repo(t)
	ctx := context.Background()
	report, err := InventoryAuthority(ctx, repo)
	if err != nil {
		t.Fatal(err)
	}
	contractT10Same(t, "clean report", contractT10JSON(t, report),
		`{"schema":"lsh.review-authority-status/v1","operation":"review/status","repository":`+contractT10JSON(t, repo)+
			`,"complete":true,"authoritative":true,"status":"clean","entries":[],"locks":[],"diagnostics":[]}`)
	base := contractT10Base(repo)
	if _, statErr := os.Stat(base); !os.IsNotExist(statErr) {
		t.Fatalf("inventory created the authority root: %v", statErr)
	}

	v2 := filepath.Join(base, "v2")
	contractT10Mkdir(t, filepath.Join(v2, "incomplete-one"))
	contractT10Write(t, filepath.Join(v2, "incomplete-one", "notes.txt"), "x")
	report, err = InventoryAuthority(ctx, repo)
	if err != nil {
		t.Fatal(err)
	}
	incompleteProblem := "compact store entry has no review-state.json and no authoritative artifacts; declare it lost and quarantine it with lsh review abandon --cwd " +
		pathquote.Quote(repo) + " --lineage incomplete-one"
	contractT10Same(t, "single incomplete", contractT10JSON(t, report),
		`{"schema":"lsh.review-authority-status/v1","operation":"review/status","repository":`+contractT10JSON(t, repo)+
			`,"complete":true,"authoritative":true,"status":"incomplete-store-entry","entries":[{"version":"compact-v2","lineage_id":"incomplete-one","path":`+
			contractT10JSON(t, filepath.Join(v2, "incomplete-one"))+`,"status":"incomplete-store-entry","problems":[`+contractT10JSON(t, incompleteProblem)+`]}],"locks":[],"diagnostics":[]}`)

	contractT10Mkdir(t, filepath.Join(v2, "reset-one"))
	contractT10Write(t, filepath.Join(v2, "reset-one", ".atomic-b"), "x")
	contractT10Write(t, filepath.Join(v2, "reset-one", ".atomic-a"), "x")
	contractT10Write(t, filepath.Join(v2, "reset-one", "review-state.json"), "{")
	contractT10Mkdir(t, filepath.Join(v2, "artifact-one"))
	contractT10Write(t, filepath.Join(v2, "artifact-one", "review-receipt.json"), "{}")
	report, err = InventoryAuthority(ctx, repo)
	if err != nil {
		t.Fatal(err)
	}
	if !report.Complete || !report.Authoritative || report.Status != AuthorityStatusActive || len(report.Entries) != 3 {
		t.Fatalf("three entries report = %#v", report)
	}
	byLineage := map[string]AuthorityInventoryEntry{}
	order := []string{}
	for _, entry := range report.Entries {
		byLineage[entry.LineageID] = entry
		order = append(order, entry.LineageID)
	}
	if !reflect.DeepEqual(order, []string{"artifact-one", "incomplete-one", "reset-one"}) {
		t.Errorf("entry order = %q", order)
	}
	if reset := byLineage["reset-one"]; reset.Status != AuthorityStatusReset ||
		!reflect.DeepEqual(reset.Problems, []string{"interrupted atomic authority write residue: .atomic-a", "interrupted atomic authority write residue: .atomic-b"}) {
		t.Errorf("reset entry = %#v", reset)
	}
	artifact := byLineage["artifact-one"]
	if artifact.Status != AuthorityStatusInvalid || len(artifact.Problems) != 1 ||
		!strings.HasSuffix(artifact.Problems[0], `. Lineage "artifact-one" alone cannot be read and every other lineage is unaffected; see this entry's own diagnosis and sanctioned exits with `+"`lsh review inspect-authority`") {
		t.Errorf("artifact entry = %#v", artifact)
	}
	contractT10Same(t, "unreadable entry problem", compactUnreadableEntryProblem("x", errors.New("boom")),
		"boom. Lineage \"x\" alone cannot be read and every other lineage is unaffected; see this entry's own diagnosis and sanctioned exits with `lsh review inspect-authority`")

	// Repository-scope problems flip completeness.
	contractT10Write(t, filepath.Join(v2, "stray"), "x")
	contractT10Mkdir(t, filepath.Join(v2, "Not_Canonical"))
	contractT10Write(t, filepath.Join(base, "batch-reconcile-journal.json"), "{}")
	report, err = InventoryAuthority(ctx, repo)
	if err != nil {
		t.Fatal(err)
	}
	if report.Complete || report.Authoritative || report.Status != AuthorityStatusInvalid || len(report.Entries) != 3 {
		t.Fatalf("incomplete report = %#v", report)
	}
	contractT10Same(t, "diagnostics", contractT10JSON(t, report.Diagnostics), contractT10JSON(t, []AuthorityInventoryDiagnostic{
		{Path: filepath.Join(base, "batch-reconcile-journal.json"), Problem: "compact batch reconciliation is prepared; exact replay is required"},
		{Path: filepath.Join(v2, "Not_Canonical"), Problem: "authority directory is not a canonical lineage identifier"},
		{Path: filepath.Join(v2, "stray"), Problem: "unexpected authority-root entry"},
	}))

	scoped, err := InventoryAuthorityForLineage(ctx, repo, "reset-one")
	if err != nil || len(scoped.Entries) != 1 || scoped.Status != AuthorityStatusReset || scoped.Complete {
		t.Fatalf("scoped report = %#v, %v", scoped, err)
	}
	_, err = InventoryAuthorityForLineage(ctx, repo, "ghost")
	contractT10Same(t, "unknown lineage", contractT10Err(err), `review authority inventory contains no entries for lineage "ghost"`)
	_, err = InventoryAuthorityForLineage(ctx, repo, "Ghost")
	contractT10Same(t, "invalid lineage", contractT10Err(err), "lineage_id must be a canonical lowercase kebab-case identifier of at most 128 bytes")
}

func TestContractT10InventoryLockEvidence(t *testing.T) {
	repo := contractT10Repo(t)
	ctx := context.Background()
	v2 := filepath.Join(contractT10Base(repo), "v2")
	lockPath := filepath.Join(v2, "LOCK")
	owner := `{"schema":"lsh.review-store-lock/v1","owner_id":"o","pid":7,"host":"h","acquired_at":"2026-01-02T03:04:05Z"}`
	cases := []struct {
		name, payload, problem string
		status                 AuthorityLockStatus
	}{
		{"empty", "", "", AuthorityLockReleased},
		{"owner", owner, "", AuthorityLockReleased},
		{"garbage", "{", "parse lock owner: unexpected EOF", AuthorityLockAmbiguous},
		{"unknown field", `{"schema":"lsh.review-store-lock/v1","extra":1}`, `parse lock owner: json: unknown field "extra"`, AuthorityLockAmbiguous},
		{"two values", owner + owner, "lock owner has multiple JSON values", AuthorityLockAmbiguous},
		{"incomplete", `{"schema":"lsh.review-store-lock/v1","owner_id":"o","pid":0,"host":"h","acquired_at":"2026-01-02T03:04:05Z"}`, "lock owner metadata is incomplete or invalid", AuthorityLockAmbiguous},
	}
	for _, testCase := range cases {
		contractT10Write(t, lockPath, testCase.payload)
		report, err := InventoryAuthority(ctx, repo)
		if err != nil {
			t.Fatal(err)
		}
		want := AuthorityLockEvidence{Version: AuthorityVersionCompact, Path: lockPath, Status: testCase.status, Problem: testCase.problem}
		if len(report.Locks) != 1 || !reflect.DeepEqual(report.Locks[0], want) {
			t.Errorf("%s: locks = %#v", testCase.name, report.Locks)
		}
		if complete := testCase.status != AuthorityLockAmbiguous; report.Complete != complete || report.Authoritative != complete {
			t.Errorf("%s: complete = %v", testCase.name, report.Complete)
		}
		if after, _ := os.ReadFile(lockPath); string(after) != testCase.payload {
			t.Errorf("%s: probe changed the lock file to %q", testCase.name, after)
		}
	}
	contractT10Same(t, "lock JSON", contractT10JSON(t, AuthorityLockEvidence{Version: AuthorityVersionCompact, Path: "/p", Status: AuthorityLockReleased}),
		`{"version":"compact-v2","path":"/p","status":"released"}`)

	original := probeExistingStoreLock
	t.Cleanup(func() { probeExistingStoreLock = original })
	probeExistingStoreLock = func(*os.File) (bool, error) { return false, nil }
	evidence, exists := inventoryLock(AuthorityVersionCompact, "lin", lockPath)
	if !exists || !reflect.DeepEqual(evidence, AuthorityLockEvidence{Version: AuthorityVersionCompact, LineageID: "lin", Path: lockPath, Status: AuthorityLockOwned}) {
		t.Errorf("held lock = %#v", evidence)
	}
	probeExistingStoreLock = func(*os.File) (bool, error) { return false, errors.New("boom") }
	evidence, _ = inventoryLock(AuthorityVersionCompact, "", lockPath)
	if evidence.Status != AuthorityLockAmbiguous || evidence.Problem != "probe existing lock inode: boom" {
		t.Errorf("probe failure = %#v", evidence)
	}
	probeExistingStoreLock = original
	if _, exists = inventoryLock(AuthorityVersionCompact, "", filepath.Join(v2, "absent")); exists {
		t.Error("absent lock reported")
	}
	evidence, exists = inventoryLock(AuthorityVersionCompact, "", v2)
	if !exists || evidence.Status != AuthorityLockAmbiguous || !strings.HasPrefix(evidence.Problem, "open existing lock inode: ") {
		t.Errorf("unopenable lock = %#v", evidence)
	}
}

func TestContractT10InventoryGraphMarking(t *testing.T) {
	for state, want := range map[State]AuthorityStatus{
		StateApproved: AuthorityStatusApproved, StateEscalated: AuthorityStatusEscalated, StateInvalidated: AuthorityStatusInvalidated,
		StateReviewing: AuthorityStatusActive, State("anything"): AuthorityStatusActive,
	} {
		if got := authorityStatusForState(state); got != want {
			t.Errorf("status for %q = %q", state, got)
		}
	}
	entry := func(lineage, predecessor string, status AuthorityStatus) AuthorityInventoryEntry {
		value := AuthorityInventoryEntry{Version: AuthorityVersionCompact, LineageID: lineage, Status: status, Problems: []string{}}
		if predecessor != "" {
			value.Recovery = &CompactRecoveryProvenance{PredecessorLineageID: predecessor}
		}
		return value
	}
	report := AuthorityStatusReport{Entries: []AuthorityInventoryEntry{
		entry("a", "b", AuthorityStatusActive),
		entry("b", "a", AuthorityStatusActive),
		entry("orphan", "gone", AuthorityStatusApproved),
		entry("reset", "gone", AuthorityStatusReset),
	}}
	markCompactGraph(&report)
	sortAuthorityReport(&report)
	cycle := []string{"recovery graph contains a cycle", "recovery graph contains a cycle", "recovery predecessor is missing"}
	for index, want := range []struct {
		status   AuthorityStatus
		problems []string
	}{
		{AuthorityStatusInvalid, cycle},
		{AuthorityStatusInvalid, cycle},
		{AuthorityStatusInvalid, []string{"recovery predecessor is missing"}},
		{AuthorityStatusReset, []string{}},
	} {
		got := report.Entries[index]
		if got.Status != want.status || !reflect.DeepEqual(got.Problems, want.problems) {
			t.Errorf("entry %s = %q %q", got.LineageID, got.Status, got.Problems)
		}
	}
	sorted := AuthorityStatusReport{
		Entries:     []AuthorityInventoryEntry{{LineageID: "b"}, {LineageID: "a", Problems: []string{"z", "y"}}},
		Locks:       []AuthorityLockEvidence{{Path: "/2"}, {Path: "/1"}},
		Diagnostics: []AuthorityInventoryDiagnostic{{Path: "/d2"}, {Path: "/d1"}},
	}
	sortAuthorityReport(&sorted)
	if sorted.Entries[0].LineageID != "a" || !reflect.DeepEqual(sorted.Entries[0].Problems, []string{"y", "z"}) ||
		sorted.Locks[0].Path != "/1" || sorted.Diagnostics[0].Path != "/d1" {
		t.Errorf("sorted = %#v", sorted)
	}
	contractT10Same(t, "entry JSON", contractT10JSON(t, AuthorityInventoryEntry{Version: AuthorityVersionCompact, Path: "/p", Status: AuthorityStatusClean}),
		`{"version":"compact-v2","path":"/p","status":"clean","problems":null}`)
}

func TestContractT10InspectionPure(t *testing.T) {
	semanticOutdated := &CompactSemanticStateError{OutdatedIdentity: true}
	for label, testCase := range map[string]struct {
		err  error
		want string
	}{
		"not exist":      {fmt.Errorf("wrap: %w", os.ErrNotExist), "missing_compact_state"},
		"path error":     {&os.PathError{Op: "open", Path: "/x", Err: errors.New("denied")}, "unreadable_compact_state"},
		"outdated":       {fmt.Errorf("wrap: %w", semanticOutdated), "outdated_compact_state"},
		"semantic":       {&CompactSemanticStateError{}, "malformed_compact_state"},
		"other":          {errors.New("decode"), "malformed_compact_state"},
		"path not exist": {&os.PathError{Op: "open", Path: "/x", Err: os.ErrNotExist}, "missing_compact_state"},
	} {
		if got := compactRecoveryEntryProblem(testCase.err); got != testCase.want {
			t.Errorf("%s: problem = %q", label, got)
		}
	}

	records := map[string]CompactRecord{
		"x": contractT10Successor("x", "gone"),
		"y": contractT10Successor("y", "gone"),
		"z": contractT10Successor("z", ""),
	}
	report := CompactRecoveryInspectionReport{Complete: true, Valid: true, Edges: []CompactRecoveryEdgeInspection{},
		EntryDiagnostics: []CompactRecoveryEntryDiagnostic{{LineageID: "q", Problem: "b"}, {LineageID: "p", Problem: "a"}}}
	report, err := inspectCompactRecoveryRecordSet(context.Background(), records, report)
	if err != nil {
		t.Fatal(err)
	}
	contractT10Same(t, "fork report", contractT10JSON(t, report),
		`{"complete":false,"valid":false,"totals":{"compact_entries":0,"loaded_entries":0,"edges":2,"valid_edges":0,"invalid_edges":2,"entry_diagnostics":2},`+
			`"edges":[{"predecessor_lineage_id":"gone","recorded_predecessor_revision":"rev-gone","observed_predecessor_revision":"","successor_lineage_id":"x","successor_revision":"rev-x","valid":false,"anomaly_classes":[],"problems":["missing predecessor","recovery fork"]},`+
			`{"predecessor_lineage_id":"gone","recorded_predecessor_revision":"rev-gone","observed_predecessor_revision":"","successor_lineage_id":"y","successor_revision":"rev-y","valid":false,"anomaly_classes":[],"problems":["missing predecessor","recovery fork"]}],`+
			`"entry_diagnostics":[{"lineage_id":"p","problem":"a"},{"lineage_id":"q","problem":"b"}]}`)

	edges := []CompactRecoveryEdgeInspection{
		{PredecessorLineageID: "b", SuccessorLineageID: "a", Valid: true, Problems: []string{}},
		{PredecessorLineageID: "a", SuccessorLineageID: "b", Valid: true, Problems: []string{}},
		{PredecessorLineageID: "a", SuccessorLineageID: "c", Valid: true, Problems: []string{}},
		{PredecessorLineageID: "root", SuccessorLineageID: "d", Valid: true, Problems: []string{}},
	}
	if err := markCompactRecoveryCycles(context.Background(), edges); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(edges[0].Problems, []string{"recovery cycle"}) || !reflect.DeepEqual(edges[1].Problems, []string{"recovery cycle"}) ||
		len(edges[2].Problems) != 0 || !edges[2].Valid || !edges[3].Valid {
		t.Errorf("cycle marking = %#v", edges)
	}
	if err := markCompactRecoveryForks(context.Background(), edges); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(edges[1].Problems, []string{"recovery cycle", "recovery fork"}) || !reflect.DeepEqual(edges[2].Problems, []string{"recovery fork"}) ||
		edges[2].Valid || !edges[3].Valid {
		t.Errorf("fork marking = %#v", edges)
	}
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	if err := sortCompactInspection(canceled, []int{2, 1}, func(a, b int) int { return a - b }); !errors.Is(err, context.Canceled) {
		t.Errorf("canceled sort = %v", err)
	}

	historical := CompactRecoveryInspectionReport{
		EntryDiagnostics: []CompactRecoveryEntryDiagnostic{{LineageID: "old-b", Problem: compactInspectionEntryOutdated}, {LineageID: "old-a", Problem: compactInspectionEntryOutdated}, {LineageID: "old-c", Problem: compactInspectionEntryOutdated}},
		Edges:            []CompactRecoveryEdgeInspection{{PredecessorLineageID: "old-c", SuccessorLineageID: "live"}},
		historical:       map[string]historicalCompactForensicRecord{"old-a": {}, "old-b": {}, "old-c": {}},
	}
	if got := historicalDispositionExitLineages(historical); !reflect.DeepEqual(got, []string{"old-a", "old-b"}) {
		t.Errorf("historical exits = %q", got)
	}
	mixed := historical
	mixed.EntryDiagnostics = append([]CompactRecoveryEntryDiagnostic{{LineageID: "bad", Problem: compactInspectionEntryMalformed}}, historical.EntryDiagnostics[:2]...)
	if got := historicalDispositionExitLineages(mixed); got != nil {
		t.Errorf("mixed exits = %q", got)
	}
	if got := historicalDispositionExitLineages(CompactRecoveryInspectionReport{}); got != nil {
		t.Errorf("empty exits = %q", got)
	}
	if !historicalLineageEdgeReferenced(historical, "live") || !historicalLineageEdgeReferenced(historical, "old-c") || historicalLineageEdgeReferenced(historical, "old-a") {
		t.Error("edge reference predicate")
	}
	contractT10Same(t, "exit JSON", contractT10JSON(t, []CompactRecoverySanctionedExit{{SuccessorLineageID: "s"}}),
		`[{"successor_lineage_id":"s"}]`)
}

func TestContractT10InspectionStore(t *testing.T) {
	repo := contractT10Repo(t)
	ctx := context.Background()
	report, records, err := loadCompactRecoveryRecords(ctx, repo)
	if err != nil || records == nil || len(records) != 0 {
		t.Fatalf("empty load = %#v, %v", records, err)
	}
	contractT10Same(t, "empty report", contractT10JSON(t, report),
		`{"complete":true,"valid":true,"totals":{"compact_entries":0,"loaded_entries":0,"edges":0,"valid_edges":0,"invalid_edges":0,"entry_diagnostics":0},"edges":[],"entry_diagnostics":[]}`)
	base := contractT10Base(repo)
	v2 := filepath.Join(base, "v2")
	contractT10Write(t, filepath.Join(v2, "LOCK"), "")
	contractT10Write(t, filepath.Join(v2, "stray"), "x")
	contractT10Mkdir(t, filepath.Join(v2, "empty-one"))
	contractT10Write(t, filepath.Join(v2, "broken-one", "review-state.json"), "{")
	report, err = InspectCompactRecoveryEdges(ctx, repo)
	if err != nil {
		t.Fatal(err)
	}
	contractT10Same(t, "damaged report", contractT10JSON(t, report),
		`{"complete":false,"valid":false,"totals":{"compact_entries":2,"loaded_entries":0,"edges":0,"valid_edges":0,"invalid_edges":0,"entry_diagnostics":3},"edges":[],`+
			`"entry_diagnostics":[{"lineage_id":"broken-one","problem":"malformed_compact_state"},{"lineage_id":"empty-one","problem":"missing_compact_state"},{"lineage_id":"stray","problem":"unexpected_authority_root_entry"}]}`)

	exits, err := SanctionedCompactRecoveryExits(ctx, repo, CompactRecoveryInspectionReport{Edges: []CompactRecoveryEdgeInspection{
		{SuccessorLineageID: "valid-one", Valid: true},
		{SuccessorLineageID: "ghost"},
		{SuccessorLineageID: "empty-one"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	contractT10Same(t, "exits", contractT10JSON(t, exits),
		`[{"successor_lineage_id":"ghost","blocked":"the successor entry no longer exists in the review authority store, so there is nothing for `+"`review abandon`"+` to quarantine; re-run the inspection for the current state"},{"successor_lineage_id":"empty-one","operation":"review abandon"}]`)
	exits, err = SanctionedCompactRecoveryExits(ctx, repo, CompactRecoveryInspectionReport{
		EntryDiagnostics: []CompactRecoveryEntryDiagnostic{{LineageID: "old", Problem: compactInspectionEntryOutdated}},
		historical:       map[string]historicalCompactForensicRecord{"old": {}},
	})
	if err != nil || contractT10JSON(t, exits) != `[{"successor_lineage_id":"old","operation":"review repair"}]` {
		t.Errorf("historical exits = %s, %v", contractT10JSON(t, exits), err)
	}

	contractT10Write(t, filepath.Join(base, "batch-reconcile-journal.json"), "{}")
	if _, _, err := loadCompactRecoveryRecords(ctx, repo); !errors.Is(err, ErrCompactBatchReconcilePrepared) {
		t.Errorf("prepared batch = %v", err)
	}
}

func TestContractT10LineageOccupancy(t *testing.T) {
	repo := contractT10Repo(t)
	ctx := context.Background()
	base := contractT10Base(repo)
	if _, err := ExactReviewLineageOccupied(ctx, repo, "Bad"); contractT10Err(err) != "lineage_id must be a canonical lowercase kebab-case identifier of at most 128 bytes" {
		t.Errorf("invalid lineage = %v", err)
	}
	occupied, err := ExactReviewLineageOccupied(ctx, repo, "lin")
	if occupied || err != nil {
		t.Fatalf("empty store = %v, %v", occupied, err)
	}
	contractT10Write(t, filepath.Join(base, "v3", "lin"), "any object counts")
	if occupied, err = ExactReviewLineageOccupied(ctx, repo, "lin"); !occupied || err != nil {
		t.Errorf("v3 file = %v, %v", occupied, err)
	}
	if err := os.Symlink(filepath.Join(base, "nowhere"), filepath.Join(base, "v3", "dangling")); err != nil {
		t.Fatal(err)
	}
	if occupied, err = ExactReviewLineageOccupied(ctx, repo, "dangling"); !occupied || err != nil {
		t.Errorf("dangling symlink = %v, %v", occupied, err)
	}
	contractT10Write(t, filepath.Join(base, "v2"), "not a directory")
	_, err = ExactReviewLineageOccupied(ctx, repo, "other")
	if err == nil || !strings.HasPrefix(err.Error(), `inspect exact review lineage "other" in v2: `) {
		t.Errorf("unlistable version = %v", err)
	}
	if err := os.Remove(filepath.Join(base, "v2")); err != nil {
		t.Fatal(err)
	}

	foreign, err := ExactReviewLineageForeignWorktree(ctx, repo, "absent")
	if foreign || err != nil {
		t.Errorf("absent foreign = %v, %v", foreign, err)
	}
	contractT10Write(t, filepath.Join(base, "v2", "broken", "review-state.json"), "{")
	if foreign, err = ExactReviewLineageForeignWorktree(ctx, repo, "broken"); foreign || err != nil {
		t.Errorf("broken foreign = %v, %v", foreign, err)
	}
	if _, err = ExactReviewLineageForeignWorktree(ctx, repo, "Bad"); err == nil {
		t.Error("invalid lineage accepted")
	}
}

func TestContractT10StatusPhaseTimings(t *testing.T) {
	timings := NewStatusPhaseTimings()
	clock := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	timings.now = func() time.Time { return clock }
	stop := timings.Start(StatusPhaseSnapshotConstruction)
	clock = clock.Add(1500 * time.Microsecond)
	nested := timings.Start(StatusPhaseImplicitBaseRangeDerivation)
	nested()
	clock = clock.Add(2 * time.Millisecond)
	snapshot := timings.Snapshot()
	contractT10Same(t, "in-flight summary", snapshot.FormatSummary(),
		"status_phase_timings: repository_identity_resolution=[not measured] snapshot_construction=3ms[in_flight] implicit_base_range_derivation=[not measured] predecessor_consumption_ancestry=[not measured]")
	contractT10Same(t, "in-flight JSON", contractT10JSON(t, snapshot),
		`{"phases":[{"phase":"repository_identity_resolution","duration_ms":0,"count":0},{"phase":"snapshot_construction","duration_ms":3,"count":1,"in_flight":true},{"phase":"implicit_base_range_derivation","duration_ms":0,"count":0},{"phase":"predecessor_consumption_ancestry","duration_ms":0,"count":0}],"active_phase":"snapshot_construction"}`)
	stop()
	clock = clock.Add(time.Hour)
	stop()
	again := timings.Start(StatusPhaseSnapshotConstruction)
	clock = clock.Add(999 * time.Microsecond)
	again()
	snapshot = timings.Snapshot()
	if got := snapshot.Phases[1]; got.Count != 2 || got.Duration != 4499*time.Microsecond || got.DurationMs != 4 || got.InFlight || snapshot.ActivePhase != "" {
		t.Errorf("accumulated = %#v", snapshot)
	}
	contractT10Same(t, "settled summary", snapshot.FormatSummary(),
		"status_phase_timings: repository_identity_resolution=[not measured] snapshot_construction=4ms implicit_base_range_derivation=[not measured] predecessor_consumption_ancestry=[not measured]")
	contractT10Same(t, "empty summary", StatusPhaseTimingSnapshot{}.FormatSummary(), "status_phase_timings: ")
	zero := StatusPhaseTimingSnapshot{Phases: []StatusPhaseTiming{{Phase: "p", Count: 1}}}
	contractT10Same(t, "zero duration", zero.FormatSummary(), "status_phase_timings: p=0ms")

	var none *StatusPhaseTimings
	none.Start(StatusPhaseSnapshotConstruction)()
	if got := none.Snapshot(); got.Phases != nil || got.ActivePhase != "" {
		t.Errorf("nil snapshot = %#v", got)
	}
	var nilContext context.Context
	if StatusPhaseTimingsFromContext(nilContext) != nil || StatusPhaseTimingsFromContext(context.Background()) != nil {
		t.Error("timings from empty context")
	}
	StartStatusPhase(context.Background(), StatusPhaseSnapshotConstruction)()
	ctx := WithStatusPhaseTimings(context.Background(), timings)
	if StatusPhaseTimingsFromContext(ctx) != timings {
		t.Error("context round trip")
	}
	StartStatusPhase(ctx, StatusPhaseRepositoryIdentityResolution)()
	if timings.Snapshot().Phases[0].Count != 1 {
		t.Error("context start did not count")
	}
}

func TestContractT10SessionPermission(t *testing.T) {
	sum := sha256.Sum256([]byte("abc"))
	contractT10Same(t, "name", rddSessionPermissionName("abc"), "session-permission-"+hex.EncodeToString(sum[:])+".json")
	for id, usable := range map[string]bool{
		"a": true, "A.b_c-9": true, strings.Repeat("a", 128): true,
		"": false, strings.Repeat("a", 129): false, ".a": false, "-a": false, "a/b": false, "a b": false, "a\n": false,
	} {
		if usableRDDSessionID(id) != usable {
			t.Errorf("usable(%q) = %v", id, !usable)
		}
	}

	repo := contractT10Repo(t)
	ctx := context.Background()
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := RDDSessionPermissionGranted(canceled, repo, "s1"); !errors.Is(err, context.Canceled) {
		t.Errorf("canceled granted = %v", err)
	}
	if err := RecordRDDSessionPermission(canceled, repo, "s1"); !errors.Is(err, context.Canceled) {
		t.Errorf("canceled record = %v", err)
	}
	if _, err := RevokeRDDSessionPermissions(canceled, repo); !errors.Is(err, context.Canceled) {
		t.Errorf("canceled revoke = %v", err)
	}
	if granted, err := RDDSessionPermissionGranted(ctx, repo, "../x"); granted || err != ErrRDDSessionPermissionSession {
		t.Errorf("unusable granted = %v, %v", granted, err)
	}
	if err := RecordRDDSessionPermission(ctx, repo, ""); err != ErrRDDSessionPermissionSession {
		t.Errorf("unusable record = %v", err)
	}
	if granted, err := RDDSessionPermissionGranted(ctx, repo, "s1"); granted || err != nil {
		t.Errorf("fresh granted = %v, %v", granted, err)
	}
	if removed, err := RevokeRDDSessionPermissions(ctx, repo); removed != 0 || err != nil {
		t.Errorf("fresh revoke = %d, %v", removed, err)
	}
	modeRoot := filepath.Join(repo, ".git", "lsh", "review-mode")
	if _, err := os.Stat(modeRoot); !os.IsNotExist(err) {
		t.Fatalf("read-only calls created %s: %v", modeRoot, err)
	}

	for _, id := range []string{"s1", "s1", "s2"} {
		if err := RecordRDDSessionPermission(ctx, repo, id); err != nil {
			t.Fatal(err)
		}
	}
	dir := filepath.Join(modeRoot, "rar-authority", "v1", "rdd-mode")
	path := filepath.Join(dir, rddSessionPermissionName("s1"))
	payload, err := os.ReadFile(path)
	if err != nil || string(payload) != "{\"schema\":\"lsh.review-session-permission/v1\"}\n" {
		t.Fatalf("record bytes = %q, %v", payload, err)
	}
	if info, err := os.Lstat(path); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("record mode = %v, %v", info, err)
	}
	for _, id := range []string{"s1", "s2"} {
		if granted, err := RDDSessionPermissionGranted(ctx, repo, id); !granted || err != nil {
			t.Errorf("granted(%s) = %v, %v", id, granted, err)
		}
	}
	if granted, err := RDDSessionPermissionGranted(ctx, repo, "s3"); granted || err != nil {
		t.Errorf("other session granted = %v, %v", granted, err)
	}

	corruptPath := filepath.Join(dir, rddSessionPermissionName("s3"))
	if err := os.WriteFile(corruptPath, []byte("{\"schema\":\"other\"}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	granted, err := RDDSessionPermissionGranted(ctx, repo, "s3")
	contractT10Same(t, "corrupt content", contractT10Err(err),
		"clone-local review session permission is corrupt; run `lsh review consent revoke` to clear it: unexpected content")
	if granted || !errors.Is(err, ErrRDDSessionPermissionCorrupt) {
		t.Errorf("corrupt granted = %v", granted)
	}
	if err := os.WriteFile(corruptPath, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err = RDDSessionPermissionGranted(ctx, repo, "s3"); !errors.Is(err, ErrRDDSessionPermissionCorrupt) ||
		!strings.HasPrefix(err.Error(), "clone-local review session permission is corrupt; run `lsh review consent revoke` to clear it: ") {
		t.Errorf("empty record = %v", err)
	}

	if err := os.Mkdir(filepath.Join(dir, "session-permission-dir.json"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "session-permission-other.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	removed, err := RevokeRDDSessionPermissions(ctx, repo)
	if removed != 3 || err != nil {
		t.Errorf("revoke = %d, %v", removed, err)
	}
	for _, kept := range []string{"session-permission-dir.json", "session-permission-other.txt"} {
		if _, err := os.Lstat(filepath.Join(dir, kept)); err != nil {
			t.Errorf("revoke removed %s: %v", kept, err)
		}
	}
	if removed, err = RevokeRDDSessionPermissions(ctx, repo); removed != 0 || err != nil {
		t.Errorf("second revoke = %d, %v", removed, err)
	}
	if granted, err := RDDSessionPermissionGranted(ctx, repo, "s1"); granted || err != nil {
		t.Errorf("revoked granted = %v, %v", granted, err)
	}
}

// TestContractT10AbandonFileEntry: a non-directory at the entry path counts
// as present, but its load fails operationally, so eligibility and
// abandonment both refuse before anything moves.
func TestContractT10AbandonFileEntry(t *testing.T) {
	repo := contractT10Repo(t)
	ctx := context.Background()
	entry := filepath.Join(contractT10Base(repo), "v2", "file-entry")
	contractT10Write(t, entry, "x")
	eligibility, err := InspectCompactPristineAbandonment(ctx, repo, "file-entry")
	if err == nil || !strings.HasPrefix(err.Error(), "load abandon target: ") || !reflect.DeepEqual(eligibility, CompactAbandonEligibility{}) {
		t.Fatalf("eligibility = %#v, %v", eligibility, err)
	}
	result, err := AbandonCompactStore(ctx, repo, CompactAbandonRequest{LineageID: "file-entry", ExpectedRevision: "unavailable",
		Reason: "operator_disposition", Actor: "a", MaintainerAuthorization: "x"})
	if err == nil || !strings.HasPrefix(err.Error(), "load abandon target: ") || !reflect.DeepEqual(result, CompactAbandonResult{}) {
		t.Fatalf("abandon = %#v, %v", result, err)
	}
	if payload, readErr := os.ReadFile(entry); readErr != nil || string(payload) != "x" {
		t.Fatalf("entry changed: %q, %v", payload, readErr)
	}
}
