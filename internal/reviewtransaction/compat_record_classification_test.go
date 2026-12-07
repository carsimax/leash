package reviewtransaction

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Lineage of the released v2.2.0 approved fixture under testdata/issue2995.
const compatIssue2995ApprovedLineage = "review-a39b858db5f00bbb"

// SHA-256 of the approved fixture, as pinned in testdata/issue2995/PROVENANCE.md.
const compatIssue2995ApprovedSHA256 = "bdc0db81f30867ba11eb6179f68d8a76651d77c4b0af668dabd855c23961ccbb"

const compatIssue2995ApprovedFixture = "released-v2.2.0-approved-review-state.json"

// compatReadIssue2995Fixture returns the bytes of a read-only fixture and logs
// its digest so a failing run shows which bytes it saw.
func compatReadIssue2995Fixture(t *testing.T, name string) []byte {
	t.Helper()
	payload, err := os.ReadFile(filepath.Join("testdata", "issue2995", name))
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}
	sum := sha256.Sum256(payload)
	t.Logf("fixture %s sha256:%s", name, hex.EncodeToString(sum[:]))
	return payload
}

// compatClassifyRecordFailure classifies a record the strict reader refuses,
// the way the inspection surfaces name a load failure.
func compatClassifyRecordFailure(t *testing.T, payload []byte, lineageID string) (string, *CompactSemanticStateError) {
	t.Helper()
	_, err := parseCompactRecord(payload, lineageID)
	if err == nil {
		t.Fatalf("parseCompactRecord loaded the record as operational state; retired-identity records must stay unloadable")
	}
	var semantic *CompactSemanticStateError
	if errors.As(err, &semantic) {
		if semantic.OutdatedIdentity {
			return compactInspectionEntryOutdated, semantic
		}
		return compactInspectionEntryMalformed, semantic
	}
	if errors.Is(err, ErrCompactAuthorityFromNewerRelease) {
		return "newer_release", nil
	}
	return compactInspectionEntryMalformed, nil
}

// compatSeedDigest returns a well-formed sha256 digest derived from seed.
func compatSeedDigest(t *testing.T, seed string) string {
	t.Helper()
	sum := sha256.Sum256([]byte(seed))
	return "sha256:" + hex.EncodeToString(sum[:])
}

// compatOutdateSnapshotIdentities rewrites both snapshot identities of a
// record payload to the retired identity formula and re-encodes the record.
func compatOutdateSnapshotIdentities(t *testing.T, payload []byte) ([]byte, string) {
	t.Helper()
	var record CompactRecord
	if err := json.Unmarshal(payload, &record); err != nil {
		t.Fatalf("decode compact record: %v", err)
	}
	working := append([]byte(nil), payload...)
	retiredInitial := ""
	for index, snapshot := range []*Snapshot{&record.State.InitialSnapshot, &record.State.CurrentSnapshot} {
		retired := retiredCompactSnapshotIdentity(*snapshot)
		if retired == snapshot.Identity {
			t.Fatalf("retired identity equals the current identity %q; the fixture proves nothing", retired)
		}
		if index == 0 {
			retiredInitial = retired
		}
		working = bytes.ReplaceAll(working,
			[]byte(`"identity": "`+snapshot.Identity+`"`),
			[]byte(`"identity": "`+retired+`"`))
		snapshot.Identity = retired
	}
	if bytes.Equal(working, payload) {
		t.Fatalf("record did not contain the expected snapshot identity markers")
	}
	_, updated, err := makeCompactRecord(record.State)
	if err != nil {
		t.Fatalf("re-encode outdated record: %v", err)
	}
	return updated, retiredInitial
}

// compatRebindStateFields sets fields on the record's state object and
// rebinds the revision with the historical writer's formula.
func compatRebindStateFields(t *testing.T, payload []byte, fields map[string]any) []byte {
	t.Helper()
	var record map[string]any
	if err := json.Unmarshal(payload, &record); err != nil {
		t.Fatalf("decode compact record map: %v", err)
	}
	state, ok := record["state"].(map[string]any)
	if !ok {
		t.Fatalf("compact record has no state object")
	}
	for key, value := range fields {
		state[key] = value
	}
	stateBytes, err := json.Marshal(state)
	if err != nil {
		t.Fatalf("encode state map: %v", err)
	}
	sum := sha256.Sum256(append([]byte(CompactStateSchema+"\x00"), stateBytes...))
	record["revision"] = "sha256:" + hex.EncodeToString(sum[:])
	encoded, err := json.MarshalIndent(record, "", "  ")
	if err != nil {
		t.Fatalf("encode compact record map: %v", err)
	}
	return append(encoded, '\n')
}

// compatInjectRetiredStateFile sets state[field] = true in a stored record,
// rebinds its revision and writes it back. It returns the new revision.
func compatInjectRetiredStateFile(t *testing.T, statePath, field string) string {
	t.Helper()
	payload, err := os.ReadFile(statePath)
	if err != nil {
		t.Fatalf("read state file: %v", err)
	}
	updated := compatRebindStateFields(t, payload, map[string]any{field: true})
	if err := os.WriteFile(statePath, updated, 0o644); err != nil {
		t.Fatalf("write state file: %v", err)
	}
	var envelope struct {
		Revision string `json:"revision"`
	}
	if err := json.Unmarshal(updated, &envelope); err != nil {
		t.Fatalf("decode rebound revision: %v", err)
	}
	return envelope.Revision
}

func TestCompatDamagedRecordBytesStayMalformed(t *testing.T) {
	t.Run("truncated json", func(t *testing.T) {
		fixture := compatReadIssue2995Fixture(t, compatIssue2995ApprovedFixture)
		if got := len(fixture); got != 2458 {
			t.Fatalf("fixture length = %d, want 2458", got)
		}
		sum := sha256.Sum256(fixture)
		if got := hex.EncodeToString(sum[:]); got != compatIssue2995ApprovedSHA256 {
			t.Fatalf("fixture sha256 = %s, want the PROVENANCE pin %s", got, compatIssue2995ApprovedSHA256)
		}
		truncated := fixture[:len(fixture)/2]
		class, _ := compatClassifyRecordFailure(t, truncated, compatIssue2995ApprovedLineage)
		if class != compactInspectionEntryMalformed {
			t.Fatalf("truncated fixture class = %q, want %q", class, compactInspectionEntryMalformed)
		}
	})

	t.Run("corrupted retired-field record checksum", func(t *testing.T) {
		fixture := compatReadIssue2995Fixture(t, compatIssue2995ApprovedFixture)
		marker := []byte(`"policy_hash": "sha256:`)
		if count := bytes.Count(fixture, marker); count != 1 {
			t.Fatalf("fixture policy_hash marker count = %d, want 1", count)
		}
		at := bytes.Index(fixture, marker)
		if at < 0 {
			t.Fatalf("fixture has no policy_hash marker to corrupt")
		}
		damaged := append([]byte(nil), fixture...)
		digit := at + len(marker)
		if damaged[digit] != '3' {
			t.Fatalf("first policy_hash digest character = %q, want '3'", damaged[digit])
		}
		damaged[digit] = '0'
		class, _ := compatClassifyRecordFailure(t, damaged, compatIssue2995ApprovedLineage)
		if class != compactInspectionEntryMalformed {
			t.Fatalf("checksum-damaged fixture class = %q, want %q", class, compactInspectionEntryMalformed)
		}
	})

	t.Run("forged identity with empty arrays", func(t *testing.T) {
		repo := initSnapshotRepo(t)
		lineage := "issue2995-forged-identity"
		state := newCompactTestState(t, repo, lineage)
		forged := state
		forged.HistoricalLensResults = &compactHistoricalEmptyArray{}
		forged.HistoricalFindings = &compactHistoricalEmptyArray{}
		forged.HistoricalFollowUps = &compactHistoricalEmptyArray{}
		forged.HistoricalClassifications = &compactHistoricalEmptyObject{}
		forged.HistoricalOutcomes = &compactHistoricalEmptyObject{}
		forged.InitialSnapshot.Identity = compatSeedDigest(t, "forged-initial")
		forged.CurrentSnapshot.Identity = compatSeedDigest(t, "forged-current")
		_, payload, err := makeCompactRecord(forged)
		if err != nil {
			t.Fatalf("makeCompactRecord: %v", err)
		}
		class, semantic := compatClassifyRecordFailure(t, payload, lineage)
		if class != compactInspectionEntryMalformed {
			t.Fatalf("forged identity class = %q (typed semantic error: %t), want %q",
				class, semantic != nil, compactInspectionEntryMalformed)
		}
	})
}

// compatRequireOutdatedNotNewer asserts that a record carrying retired fields
// is refused, is not named as newer-release authority, and classifies as
// outdated history.
func compatRequireOutdatedNotNewer(t *testing.T, payload []byte, lineage string) {
	t.Helper()
	_, err := parseCompactRecord(payload, lineage)
	if err == nil {
		t.Fatalf("parseCompactRecord accepted a record with retired fields")
	}
	if errors.Is(err, ErrCompactAuthorityFromNewerRelease) {
		t.Fatalf("retired fields were named as newer-release authority: %v", err)
	}
	class, semantic := compatClassifyRecordFailure(t, payload, lineage)
	if class != compactInspectionEntryOutdated {
		problem := ""
		if semantic != nil {
			problem = semantic.Problem
		}
		t.Fatalf("class = %q (typed semantic error: %t, problem: %q), want %q",
			class, semantic != nil, problem, compactInspectionEntryOutdated)
	}
}

func TestCompatRetiredResultReopenSlotsClassifyOutdated(t *testing.T) {
	repo := initSnapshotRepo(t)
	lineage := "issue2995-reopen-slots"
	state := newCompactTestState(t, repo, lineage)
	record, payload, err := makeCompactRecord(state)
	if err != nil {
		t.Fatalf("makeCompactRecord: %v", err)
	}
	payload, retiredInitial := compatOutdateSnapshotIdentities(t, payload)
	reopenedAt := time.Date(2026, 7, 27, 0, 0, 0, 0, time.UTC).Format(time.RFC3339Nano)
	payload = compatRebindStateFields(t, payload, map[string]any{
		"result_reopens": []any{
			map[string]any{
				"previous_revision": record.Revision,
				"target_identity":   retiredInitial,
				"quarantined": []any{
					map[string]any{
						"lens":            "review-reliability",
						"selected_order":  0,
						"artifact_digest": compatSeedDigest(t, "artifact"),
						"result_hash":     compatSeedDigest(t, "result"),
					},
				},
				"retained":                 []any{},
				"authorized_lenses":        []any{},
				"reason":                   "historical quarantine replay",
				"actor":                    "maintainer@example.com",
				"reopened_at":              reopenedAt,
				"maintainer_authorization": compatSeedDigest(t, "authorization"),
			},
		},
	})
	compatRequireOutdatedNotNewer(t, payload, lineage)
}

func TestCompatRetiredFinalVerificationRetryClassifiesOutdated(t *testing.T) {
	repo := initSnapshotRepo(t)
	lineage := "issue2995-retry-recovery"
	state := newCompactTestState(t, repo, lineage)
	_, payload, err := makeCompactRecord(state)
	if err != nil {
		t.Fatalf("makeCompactRecord: %v", err)
	}
	payload, _ = compatOutdateSnapshotIdentities(t, payload)
	payload = compatRebindStateFields(t, payload, map[string]any{
		"recovery": map[string]any{
			"predecessor_lineage_id":   "issue2995-retry-predecessor",
			"predecessor_revision":     compatSeedDigest(t, "predecessor-revision"),
			"disposition":              "final_verification_retry",
			"reason":                   "historical final verification retry",
			"actor":                    "maintainer@example.com",
			"recovered_at":             "2026-07-27T00:00:00Z",
			"maintainer_authorization": compatSeedDigest(t, "retry-authorization"),
			"final_verification_retry": map[string]any{
				"attempt_digest": compatSeedDigest(t, "retry-attempt"),
			},
		},
	})
	compatRequireOutdatedNotNewer(t, payload, lineage)
}

func TestCompatNewerReleaseAuthorityIsNamed(t *testing.T) {
	payload := []byte(`{"schema":"` + compactRecordSchema + `","revision":"sha256:` + strings.Repeat("0", 64) +
		`","state":{"lineage_id":"review-0123456789abcdef","field_a_later_release_added":"floor_two"}}`)
	_, err := parseCompactRecord(payload, "review-0123456789abcdef")
	if err == nil {
		t.Fatalf("parseCompactRecord accepted a state field this build never knew")
	}
	if !errors.Is(err, ErrCompactAuthorityFromNewerRelease) {
		t.Fatalf("error is not ErrCompactAuthorityFromNewerRelease: %v", err)
	}
	if !strings.Contains(err.Error(), "field_a_later_release_added") {
		t.Fatalf("error does not name the unknown field: %v", err)
	}
	lower := strings.ToLower(err.Error())
	if !strings.Contains(lower, "newer") {
		t.Fatalf("error does not mention a newer release: %v", err)
	}
	if !strings.Contains(lower, "upgrade") {
		t.Fatalf("error does not mention upgrading: %v", err)
	}
}

func TestCompatRetiredFieldCompatibilityStillWins(t *testing.T) {
	if len(compactRetiredStateFieldPaths) == 0 {
		t.Skip("no retired compatibility fields to exercise")
	}
	for path := range compactRetiredStateFieldPaths {
		segment := path
		if dot := strings.LastIndex(path, "."); dot >= 0 {
			segment = path[dot+1:]
		}
		err := errors.New("json: unknown field \"" + segment + "\"")
		if compactAuthorityFromNewerRelease(err) {
			t.Errorf("retired field %q (segment %q) was classified as newer-release authority", path, segment)
		}
	}
}

func TestCompatStoreRejectsTopLevelReviewStart(t *testing.T) {
	repo := initSnapshotRepo(t)
	writeSnapshotFile(t, repo, "tracked.txt", "candidate\n")
	lineage := "top-level-review-start-lineage"
	state := newCompactTestState(t, repo, lineage)
	store, err := CompactAuthoritativeStore(context.Background(), repo, lineage)
	if err != nil {
		t.Fatalf("CompactAuthoritativeStore: %v", err)
	}
	if _, err := store.Replace("", "review/start", state); err != nil {
		t.Fatalf("Replace: %v", err)
	}
	compatInjectRetiredStateFile(t, store.StatePath(), "review_start")
	_, err = store.Load()
	if err == nil || !strings.Contains(err.Error(), `unknown field "review_start"`) {
		t.Fatalf("Load error = %v, want unknown field \"review_start\"", err)
	}
}
