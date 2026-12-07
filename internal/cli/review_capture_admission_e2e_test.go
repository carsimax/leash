package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// k15CaptureBinding is the full capture-result argument vector of one slot.
func k15CaptureBinding(repo, lineage, target, lens, order, input string) []string {
	return []string{
		"--cwd", repo,
		"--lineage", lineage,
		"--target", target,
		"--lens", lens,
		"--order", order,
		"--input", input,
	}
}

// k15DefaultCaptureBinding binds the first selected lens of the record's
// initial target.
func k15DefaultCaptureBinding(repo, lineage string, record reviewtransaction.CompactRecord, input string) []string {
	return k15CaptureBinding(repo, lineage, record.State.InitialSnapshot.Identity, record.State.SelectedLenses[0], "0", input)
}

// k15WritePayload writes raw reviewer bytes to a fresh temporary file.
func k15WritePayload(t *testing.T, name string, payload []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, payload, 0o600); err != nil {
		t.Fatalf("write reviewer payload %s: %v", name, err)
	}
	return path
}

// k15WriteResult writes a reviewer result as indented JSON to a fresh file.
func k15WriteResult(t *testing.T, name string, result any) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	writeReviewCLIJSON(t, path, result)
	return path
}

// k15CriticalFinding is a deterministic, introduced CRITICAL finding.
func k15CriticalFinding(id, location, claim, proof string) facadeFinding {
	return facadeFinding{
		ID:                id,
		Location:          location,
		Severity:          "CRITICAL",
		Claim:             claim,
		ProofRefs:         []string{proof},
		EvidenceClass:     reviewtransaction.EvidenceDeterministic,
		CausalDisposition: reviewtransaction.CausalIntroduced,
	}
}

func assertNoAdmittedReviewerResults(t *testing.T, store reviewtransaction.CompactStore) {
	t.Helper()
	record, err := store.Load()
	if err != nil {
		t.Fatalf("load compact authority: %v", err)
	}
	if len(record.State.AdmittedRoleResults) != 0 {
		t.Fatalf("rejected capture consumed canonical role results: %+v", record.State.AdmittedRoleResults)
	}
}

func TestReviewCaptureResultStrictBindingTerminalCapture(t *testing.T) {
	reviewEnabledHome(t)
	repo, started, _, record := newArtifactReview(t, false)
	input := filepath.Join(t.TempDir(), "result.json")
	lineage := started.LineageID
	target := record.State.InitialSnapshot.Identity
	lens := record.State.SelectedLenses[0]

	for _, payload := range []string{
		"prose",
		"{}",
		`{"findings":[],"evidence":[]} {}`,
		`{"findings":[],"evidence":[],"unknown":true}`,
	} {
		if err := os.WriteFile(input, []byte(payload), 0o600); err != nil {
			t.Fatalf("write payload: %v", err)
		}
		if err := RunReviewCaptureResult(k15CaptureBinding(repo, lineage, target, lens, "0", input), io.Discard); err == nil {
			t.Fatalf("invalid payload accepted: %s", payload)
		}
	}

	if err := os.WriteFile(input, admittedReviewerPayloadForTest(t, repo, record, lens, 0), 0o600); err != nil {
		t.Fatalf("write admitted payload: %v", err)
	}
	for _, wrong := range [][]string{
		k15CaptureBinding(repo, "wrong-lineage", target, lens, "0", input),
		k15CaptureBinding(repo, lineage, "sha256:"+strings.Repeat("0", 64), lens, "0", input),
		k15CaptureBinding(repo, lineage, target, "review-risk", "0", input),
		k15CaptureBinding(repo, lineage, target, lens, "1", input),
	} {
		if err := RunReviewCaptureResult(wrong, io.Discard); err == nil {
			t.Fatalf("wrong capture binding accepted: %q", wrong)
		}
	}

	var output bytes.Buffer
	if err := RunReviewCaptureResult(k15CaptureBinding(repo, lineage, target, lens, "0", input), &output); err != nil {
		t.Fatalf("valid capture: %v\n%s", err, output.String())
	}
	var terminal reviewLastEventClosureResult
	decodeStrictReviewJSON(t, output.Bytes(), &terminal)
	if terminal.Schema != reviewLastEventClosureSchema || terminal.State != reviewtransaction.StateApproved ||
		terminal.Action != reviewApprovedLastEventAcknowledgementAction {
		t.Fatalf("terminal capture = %s", output.String())
	}

	store := k15OpenStore(t, repo, lineage)
	assertApprovedAcknowledgementTransition(t, terminal.Acknowledgement, repo, lineage, started.TargetIdentity, terminal.StoreRevision)
	if err := k15Acknowledge(repo, lineage, started.TargetIdentity, terminal.StoreRevision, terminal.Acknowledgement.Arguments[4].Value, io.Discard); err != nil {
		t.Fatalf("acknowledge terminal capture: %v", err)
	}
	assertApprovedCompactAuthorityBurned(t, store, lineage)
}

func TestReviewCaptureResultAdmitsOneJSONEnvelopeInsideProse(t *testing.T) {
	reviewEnabledHome(t)
	repo, started, _, record := newArtifactReview(t, false)
	payload := admittedReviewerPayloadForTest(t, repo, record, record.State.SelectedLenses[0], 0)
	wrapped := append(append([]byte("Review complete.\n"), payload...), []byte("\nEnd of review.\n")...)
	input := k15WritePayload(t, "result.txt", wrapped)

	var output bytes.Buffer
	if err := RunReviewCaptureResult(k15DefaultCaptureBinding(repo, started.LineageID, record, input), &output); err != nil {
		t.Fatalf("capture prose-wrapped envelope: %v\n%s", err, output.String())
	}
	var terminal reviewLastEventClosureResult
	decodeStrictReviewJSON(t, output.Bytes(), &terminal)
	if terminal.Schema != reviewLastEventClosureSchema || terminal.State != reviewtransaction.StateApproved {
		t.Fatalf("prose-wrapped capture = %s", output.String())
	}
}

func TestReviewCaptureResultRejectsSemanticAdmissionBeforePublication(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		mutate func(*facadeReviewerResult)
	}{
		{name: "inspection denied", mutate: func(result *facadeReviewerResult) {
			result.Inspection.Status = "blocked"
			result.Evidence = []string{"Access denied; candidate was not inspected."}
		}},
		{name: "out of scope inspection path", mutate: func(result *facadeReviewerResult) {
			result.Inspection.Paths = append(result.Inspection.Paths, "unrelated/old.go")
		}},
		{name: "out of scope finding", mutate: func(result *facadeReviewerResult) {
			result.Findings = []facadeFinding{{
				ID:                "R3-001",
				Location:          "unrelated/old.go:3",
				Severity:          "CRITICAL",
				Claim:             "unrelated defect",
				ProofRefs:         []string{"unrelated/old.go:3"},
				EvidenceClass:     reviewtransaction.EvidenceDeterministic,
				CausalDisposition: reviewtransaction.CausalPreExisting,
			}}
		}},
		{name: "unsupported causal fields", mutate: func(result *facadeReviewerResult) {
			result.Findings = []facadeFinding{{
				ID:                "R3-001",
				Location:          "tracked.txt:1",
				Severity:          "CRITICAL",
				Claim:             "candidate failure",
				ProofRefs:         []string{"tracked.txt:1 changed hunk"},
				EvidenceClass:     "changed-hunk+before-after-proof",
				CausalDisposition: "introduced and behavior-activated",
			}}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo, started, store, record := newArtifactReview(t, false)
			result := admittedReviewerResultForTest(t, repo, record, record.State.SelectedLenses[0], 0)
			tc.mutate(&result)
			input := k15WriteResult(t, "result.json", result)
			if err := RunReviewCaptureResult(k15DefaultCaptureBinding(repo, started.LineageID, record, input), io.Discard); err == nil {
				t.Fatal("semantically invalid reviewer result was captured")
			}
			assertNoAdmittedReviewerResults(t, store)
			assertArtifactRevision(t, store, record.Revision)
		})
	}
}

func TestReviewCaptureResultPublishesExternalRepositoryProofExactlyOnce(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	if err := os.WriteFile(filepath.Join(repo, "support.go"), []byte("package support\n"), 0o644); err != nil {
		t.Fatalf("write support.go: %v", err)
	}
	runReviewCLIGit(t, repo, "add", "--", "support.go")
	runReviewCLIGit(t, repo, "commit", "-m", "add supporting implementation")
	if err := os.WriteFile(filepath.Join(repo, "service-token.ts"), []byte("candidate\n"), 0o644); err != nil {
		t.Fatalf("write service-token.ts: %v", err)
	}
	started := startHighRiskCLIReview(t, repo)
	store := k15OpenStore(t, repo, started.LineageID)
	record := k15LoadRecord(t, store)

	lens := record.State.SelectedLenses[0]
	result := admittedReviewerResultForTest(t, repo, record, lens, 0)
	result.Evidence = []string{"supporting proof: support.go:1"}
	result.Findings = []facadeFinding{{
		Location:  "service-token.ts:1",
		Severity:  "WARNING",
		Claim:     "candidate behavior depends on supporting code",
		ProofRefs: []string{"repository proof: support.go:1"},
	}}
	input := k15WriteResult(t, "result.json", result)
	args := k15DefaultCaptureBinding(repo, started.LineageID, record, input)

	var first bytes.Buffer
	if err := RunReviewCaptureResult(args, &first); err != nil {
		t.Fatalf("capture external repository proof: %v\n%s", err, first.String())
	}
	var artifact reviewResultArtifact
	decodeStrictReviewJSON(t, first.Bytes(), &artifact)
	if artifact.AdmissionDecision != reviewtransaction.ArtifactAdmissionCompleted {
		t.Fatalf("admission decision = %q", artifact.AdmissionDecision)
	}

	current := k15LoadRecord(t, store)
	var payload []byte
	for _, entry := range current.State.AdmittedRoleResults {
		if entry.Role == reviewtransaction.CompactRoleLens && entry.Lens == artifact.Lens &&
			entry.SelectedOrder == artifact.SelectedOrder && entry.TargetIdentity == artifact.TargetIdentity &&
			entry.ArtifactDigest == artifact.SHA256 {
			payload = append(append([]byte{}, entry.Value...), '\n')
			break
		}
	}
	if payload == nil {
		t.Fatal("captured result is missing from the canonical compact record")
	}
	var admitted admittedReviewerResult
	decodeStrictReviewJSON(t, payload, &admitted)
	if count := strings.Count(strings.Join(admitted.Result.Evidence, "\n"), "support.go:1"); count != 1 {
		t.Fatalf("evidence mentions support.go:1 %d times: %v", count, admitted.Result.Evidence)
	}
	if len(admitted.Result.Findings) == 0 {
		t.Fatal("admitted result lost its finding")
	}
	if count := strings.Count(strings.Join(admitted.Result.Findings[0].ProofRefs, "\n"), "support.go:1"); count != 1 {
		t.Fatalf("proof refs mention support.go:1 %d times: %v", count, admitted.Result.Findings[0].ProofRefs)
	}

	var replay bytes.Buffer
	if err := RunReviewCaptureResult(args, &replay); err != nil {
		t.Fatalf("replay external repository proof: %v\n%s", err, replay.String())
	}
	if !bytes.Equal(replay.Bytes(), first.Bytes()) {
		t.Fatalf("replay output differs:\nfirst=%s\nreplay=%s", first.String(), replay.String())
	}

	lensEntries := 0
	for _, entry := range current.State.AdmittedRoleResults {
		if entry.Role != reviewtransaction.CompactRoleLens {
			continue
		}
		lensEntries++
		if entry.ArtifactDigest != artifact.SHA256 || len(entry.Value) == 0 {
			t.Fatalf("lens entry = digest %q value %d bytes", entry.ArtifactDigest, len(entry.Value))
		}
	}
	if lensEntries != 1 {
		t.Fatalf("lens entries = %d, want 1", lensEntries)
	}
}

func TestReviewCaptureResultIDLessCandidateCausalFinding(t *testing.T) {
	reviewEnabledHome(t)
	repo, started, _, record := newArtifactReview(t, false)
	result := admittedReviewerResultForTest(t, repo, record, record.State.SelectedLenses[0], 0)
	result.Findings = []facadeFinding{k15CriticalFinding("", "tracked.txt:1", "the candidate introduces an unreviewed causal defect", "tracked.txt:1 changed hunk")}
	input := k15WriteResult(t, "result.json", result)

	var output bytes.Buffer
	if err := RunReviewCaptureResult(k15DefaultCaptureBinding(repo, started.LineageID, record, input), &output); err != nil {
		t.Fatalf("id-less candidate-causal finding capture-result failed: %v\n%s", err, output.String())
	}
	var terminal reviewLastEventClosureResult
	decodeStrictReviewJSON(t, output.Bytes(), &terminal)
	if terminal.Schema != reviewLastEventClosureSchema || terminal.State != reviewtransaction.StateCorrectionRequired {
		t.Fatalf("id-less finding capture = %s", output.String())
	}
}

func TestReviewCaptureResultCanonicalizesPublishedLensFormsAndRejectsExplicitInvalidValues(t *testing.T) {
	reviewEnabledHome(t)

	t.Run("long form finding lens", func(t *testing.T) {
		repo, started, _, record := newArtifactReview(t, false)
		result := admittedReviewerResultForTest(t, repo, record, record.State.SelectedLenses[0], 0)
		result.Lens = "reliability"
		result.Findings = []facadeFinding{{
			Lens:      "review-reliability",
			Location:  "tracked.txt:1",
			Severity:  "WARNING",
			Claim:     "candidate behavior changed",
			ProofRefs: []string{"tracked.txt:1 changed hunk"},
		}}
		input := k15WriteResult(t, "result.json", result)
		var output bytes.Buffer
		if err := RunReviewCaptureResult(k15DefaultCaptureBinding(repo, started.LineageID, record, input), &output); err != nil {
			t.Fatalf("capture with long-form finding lens: %v\n%s", err, output.String())
		}
	})

	for _, lens := range []string{"", "review-"} {
		t.Run("explicit result lens "+fmt.Sprintf("%q", lens), func(t *testing.T) {
			repo, started, store, record := newArtifactReview(t, false)
			result := admittedReviewerResultForTest(t, repo, record, record.State.SelectedLenses[0], 0)
			encoded, err := json.Marshal(result)
			if err != nil {
				t.Fatalf("marshal result: %v", err)
			}
			var document map[string]any
			if err := json.Unmarshal(encoded, &document); err != nil {
				t.Fatalf("decode result map: %v", err)
			}
			document["lens"] = lens
			raw, err := json.Marshal(document)
			if err != nil {
				t.Fatalf("marshal result map: %v", err)
			}
			input := k15WritePayload(t, "result.json", raw)
			if err := RunReviewCaptureResult(k15DefaultCaptureBinding(repo, started.LineageID, record, input), io.Discard); err == nil {
				t.Fatal("capture accepted an explicit invalid lens")
			}
			assertArtifactRevision(t, store, record.Revision)
		})
	}
}

func TestReviewCaptureResultRejectsInvalidLocationWithActionableDiagnostic(t *testing.T) {
	reviewEnabledHome(t)
	repo, started, _, record := newArtifactReview(t, false)
	result := admittedReviewerResultForTest(t, repo, record, record.State.SelectedLenses[0], 0)
	result.Findings = []facadeFinding{k15CriticalFinding("R3-001", "tracked.txt:1-2,3", "candidate failure", "tracked.txt changed hunk")}
	input := k15WriteResult(t, "result.json", result)

	err := RunReviewCaptureResult(k15DefaultCaptureBinding(repo, started.LineageID, record, input), io.Discard)
	if err == nil {
		t.Fatal("capture accepted an invalid finding location")
	}
	var admissionErr *reviewtransaction.ArtifactAdmissionError
	if !errors.As(err, &admissionErr) {
		t.Fatalf("error %v is not an artifact admission error", err)
	}
	var locationErr *reviewtransaction.FindingLocationError
	if !errors.As(err, &locationErr) {
		t.Fatalf("error %v is not a finding location error", err)
	}
	diagnostic := admissionErr.Diagnostic
	if diagnostic == nil || diagnostic.FindingID != "R3-001" || diagnostic.Location != "tracked.txt:1-2,3" || diagnostic.Reason != "line_suffix_not_integer" {
		t.Fatalf("admission diagnostic = %+v", diagnostic)
	}
}

// k15PreflightCausalFindings preflights a result carrying findings and
// returns the decoded dry run.
func k15PreflightCausalFindings(t *testing.T, findings []facadeFinding) reviewResultDryRun {
	t.Helper()
	reviewEnabledHome(t)
	repo, started, _, record := newArtifactReview(t, false)
	result := admittedReviewerResultForTest(t, repo, record, record.State.SelectedLenses[0], 0)
	result.Findings = findings
	input := k15WriteResult(t, "result.json", result)
	args := append(k15DefaultCaptureBinding(repo, started.LineageID, record, input), "--preflight")
	var output bytes.Buffer
	if err := RunReviewCaptureResult(args, &output); err != nil {
		t.Fatalf("capture-result --preflight: %v\n%s", err, output.String())
	}
	var dryRun reviewResultDryRun
	decodeStrictReviewJSON(t, output.Bytes(), &dryRun)
	return dryRun
}

func TestReviewCaptureResultPreflightSurfacesUnverifiedCausalDowngrade(t *testing.T) {
	dryRun := k15PreflightCausalFindings(t, []facadeFinding{
		k15CriticalFinding("R3-001", "tracked.txt:1", "candidate failure", "tracked.txt:1 candidate-specific proof"),
		k15CriticalFinding("R3-002", "tracked.txt:2", "candidate loses a retry path outside the changed hunk", "tracked.txt:2 unverifiable proof"),
	})
	want := []reviewtransaction.ArtifactAdmissionCausalDowngrade{{FindingID: "R3-002", Reason: "unverified_location"}}
	if dryRun.AdmissionDecision != reviewtransaction.ArtifactAdmissionCompleted ||
		!reflect.DeepEqual(dryRun.DowngradedCausalFindings, want) || dryRun.Note != "" {
		t.Fatalf("preflight dry run = %+v", dryRun)
	}
}

func TestReviewCaptureResultPreflightNotesFullyDegradedCausalAdmission(t *testing.T) {
	dryRun := k15PreflightCausalFindings(t, []facadeFinding{
		k15CriticalFinding("R3-001", "tracked.txt:2", "candidate loses a retry path outside the changed hunk", "tracked.txt:2 unverifiable proof"),
		k15CriticalFinding("R3-002", "tracked.txt:3", "candidate drops another check outside the changed hunk", "tracked.txt:3 unverifiable proof"),
	})
	want := []reviewtransaction.ArtifactAdmissionCausalDowngrade{
		{FindingID: "R3-001", Reason: "unverified_location"},
		{FindingID: "R3-002", Reason: "unverified_location"},
	}
	if dryRun.AdmissionDecision != reviewtransaction.ArtifactAdmissionCompleted ||
		!reflect.DeepEqual(dryRun.DowngradedCausalFindings, want) ||
		dryRun.Note != "all self-claimed causal findings were unverified" {
		t.Fatalf("preflight dry run = %+v", dryRun)
	}
}

func TestReviewCaptureResultPersistsAndReplaysUnverifiedCausalDowngrade(t *testing.T) {
	reviewEnabledHome(t)
	repo, started, store, record := newArtifactReview(t, true)
	if len(record.State.SelectedLenses) < 2 {
		t.Fatalf("selected lenses = %v, want at least two", record.State.SelectedLenses)
	}
	lens := record.State.SelectedLenses[0]
	prefix := reviewtransaction.FindingIDPrefixForLens(lens)
	verifiedID := prefix + "001"
	downgradedID := prefix + "002"

	result := admittedReviewerResultForTest(t, repo, record, lens, 0)
	result.Findings = []facadeFinding{
		k15CriticalFinding(verifiedID, "service-token.ts:1", "candidate failure", "service-token.ts:1 candidate-specific proof"),
		k15CriticalFinding(downgradedID, "service-token.ts:2", "candidate loses a retry path outside the changed hunk", "service-token.ts:2 unverifiable proof"),
	}
	input := k15WriteResult(t, "result.json", result)
	var output bytes.Buffer
	if err := RunReviewCaptureResult(k15DefaultCaptureBinding(repo, started.LineageID, record, input), &output); err != nil {
		t.Fatalf("capture downgraded finding: %v\n%s", err, output.String())
	}
	var artifact reviewResultArtifact
	decodeStrictReviewJSON(t, output.Bytes(), &artifact)
	want := []reviewtransaction.ArtifactAdmissionCausalDowngrade{{FindingID: downgradedID, Reason: "unverified_location"}}
	if artifact.AdmissionDecision != reviewtransaction.ArtifactAdmissionCompleted ||
		!reflect.DeepEqual(artifact.DowngradedCausalFindings, want) || artifact.Note != "" {
		t.Fatalf("capture artifact = %+v", artifact)
	}

	completed := k15LoadRecord(t, store)
	view, err := completed.State.CompactReviewView()
	if err != nil {
		t.Fatalf("compact review view: %v", err)
	}
	found := false
	for _, finding := range view.LensResults[0].Findings {
		if finding.ID == downgradedID {
			found = true
			if finding.CausalDisposition != reviewtransaction.CausalUnknown {
				t.Fatalf("downgraded finding causality = %q", finding.CausalDisposition)
			}
		}
	}
	if !found {
		t.Fatalf("downgraded finding %s missing from lens result", downgradedID)
	}
	if view.Classifications[downgradedID].Causality != reviewtransaction.CausalUnknown {
		t.Fatalf("downgraded classification = %+v", view.Classifications[downgradedID])
	}
	if view.Outcomes[downgradedID] != reviewtransaction.OutcomeInconclusive {
		t.Fatalf("downgraded outcome = %q", view.Outcomes[downgradedID])
	}
	if view.Classifications[verifiedID].Causality != reviewtransaction.CausalIntroduced {
		t.Fatalf("verified classification = %+v", view.Classifications[verifiedID])
	}

	entry, ok, err := completed.State.ActiveAdmittedLensResult(0)
	if err != nil || !ok {
		t.Fatalf("active admitted lens result = ok %v err %v", ok, err)
	}
	ctx := context.Background()
	frozen, err := reviewtransaction.SnapshotBuilder{Repo: repo}.FrozenCandidateContext(ctx, record.State.InitialSnapshot)
	if err != nil {
		t.Fatalf("freeze candidate context: %v", err)
	}
	payload := append(append([]byte{}, entry.Value...), '\n')
	decoded, _, err := decodeBoundAdmittedReviewerResult(ctx, repo, payload, entry.ArtifactDigest, completed.State, entry.CapturePhaseRevision, 0, frozen)
	if err != nil {
		t.Fatalf("decode bound admitted result: %v", err)
	}
	for _, finding := range decoded.Findings {
		if finding.ID == downgradedID && finding.CausalDisposition != reviewtransaction.CausalUnknown {
			t.Fatalf("replayed downgraded finding causality = %q", finding.CausalDisposition)
		}
	}
}

func TestReviewCaptureResultTerminalCapturePreservesCausalClassification(t *testing.T) {
	reviewEnabledHome(t)
	repo, started, store, record := newArtifactReview(t, false)
	result := admittedReviewerResultForTest(t, repo, record, record.State.SelectedLenses[0], 0)
	result.Findings = []facadeFinding{k15CriticalFinding("R3-001", "tracked.txt:1", "candidate failure", "tracked.txt:1 candidate-specific proof")}
	input := k15WriteResult(t, "result.json", result)
	if err := RunReviewCaptureResult(k15DefaultCaptureBinding(repo, started.LineageID, record, input), io.Discard); err != nil {
		t.Fatalf("capture causal finding: %v", err)
	}

	captured := k15LoadRecord(t, store)
	view, err := captured.State.CompactReviewView()
	if err != nil {
		t.Fatalf("compact review view: %v", err)
	}
	finding := view.LensResults[0].Findings[0]
	classification := view.Classifications[finding.ID]
	if finding.EvidenceClass != reviewtransaction.EvidenceDeterministic ||
		finding.CausalDisposition != reviewtransaction.CausalIntroduced ||
		classification.Class != reviewtransaction.EvidenceDeterministic ||
		classification.Causality != reviewtransaction.CausalIntroduced ||
		view.Outcomes[finding.ID] != reviewtransaction.OutcomeCorroborated ||
		captured.State.State != reviewtransaction.StateCorrectionRequired ||
		!reflect.DeepEqual(captured.State.FixFindingIDs, []string{finding.ID}) {
		t.Fatalf("captured classification: finding %+v classification %+v outcome %q state %q fix %v",
			finding, classification, view.Outcomes[finding.ID], captured.State.State, captured.State.FixFindingIDs)
	}
}

func TestReviewCaptureResultWaitsForMaintenanceBeforePublication(t *testing.T) {
	reviewEnabledHome(t)
	repo, started, store, record := newArtifactReview(t, false)
	input := k15WritePayload(t, "result.json", admittedReviewerPayloadForTest(t, repo, record, record.State.SelectedLenses[0], 0))
	args := k15DefaultCaptureBinding(repo, started.LineageID, record, input)
	before, err := os.ReadFile(store.StatePath())
	if err != nil {
		t.Fatalf("read state before capture: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	held, err := reviewtransaction.AcquireReviewMaintenanceExclusive(ctx, repo)
	if err != nil {
		t.Fatalf("acquire maintenance lock: %v", err)
	}
	if err := RunReviewCaptureResult(args, io.Discard); !errors.Is(err, reviewtransaction.ErrAuthorityLockTimeout) {
		t.Fatalf("capture under maintenance = %v, want authority lock timeout", err)
	}
	after, err := os.ReadFile(store.StatePath())
	if err != nil {
		t.Fatalf("read state after refused capture: %v", err)
	}
	if !bytes.Equal(after, before) {
		t.Fatal("capture under maintenance changed the stored state")
	}
	if err := held.Release(); err != nil {
		t.Fatalf("release maintenance lock: %v", err)
	}
	if err := RunReviewCaptureResult(args, io.Discard); err != nil {
		t.Fatalf("capture after maintenance release: %v", err)
	}
}

func TestReviewCaptureResultConcurrentSelectedLenses(t *testing.T) {
	reviewEnabledHome(t)
	repo, started, store, record := newArtifactReview(t, true)
	lenses := record.State.SelectedLenses
	target := record.State.InitialSnapshot.Identity
	dir := t.TempDir()

	errs := make([]error, len(lenses))
	outputs := make([]string, len(lenses))
	var wg sync.WaitGroup
	for order, lens := range lenses {
		wg.Add(1)
		go func(order int, lens string) {
			defer wg.Done()
			path := filepath.Join(dir, fmt.Sprintf("%d.json", order))
			_ = os.WriteFile(path, admittedReviewerPayloadForTest(t, repo, record, lens, order), 0o600)
			var output bytes.Buffer
			errs[order] = RunReviewCaptureResult(k15CaptureBinding(repo, started.LineageID, target, lens, fmt.Sprint(order), path), &output)
			outputs[order] = strings.TrimSpace(output.String())
		}(order, lens)
	}
	wg.Wait()

	terminals, acknowledgements := 0, 0
	for order, lens := range lenses {
		if errs[order] != nil {
			t.Errorf("capture %s: %v", lens, errs[order])
			continue
		}
		var envelope struct {
			Schema        string                  `json:"schema"`
			State         reviewtransaction.State `json:"state"`
			Lens          string                  `json:"lens"`
			SelectedOrder int                     `json:"selected_order"`
		}
		if err := json.Unmarshal([]byte(outputs[order]), &envelope); err != nil {
			t.Fatalf("decode capture %s: %v\n%s", lens, err, outputs[order])
		}
		switch envelope.Schema {
		case reviewLastEventClosureSchema:
			if envelope.State != reviewtransaction.StateApproved {
				t.Fatalf("terminal capture %s state = %q", lens, envelope.State)
			}
			terminals++
		case reviewResultArtifactSchema:
			if envelope.Lens != lenses[order] || envelope.SelectedOrder != order {
				t.Fatalf("capture %s artifact = lens %q order %d", lens, envelope.Lens, envelope.SelectedOrder)
			}
			acknowledgements++
		default:
			t.Fatalf("capture %s returned unexpected schema %q: %s", lens, envelope.Schema, outputs[order])
		}
	}
	if terminals != 1 || acknowledgements != len(lenses)-1 {
		t.Fatalf("terminal %d acknowledgements %d, want 1 and %d", terminals, acknowledgements, len(lenses)-1)
	}
	assertApprovedCompactAuthorityBurned(t, store, started.LineageID)
}

func TestReviewCaptureResultUnavailableInspectionStatusIsRefusedIncomplete(t *testing.T) {
	reviewEnabledHome(t)
	repo, started, _, record := newArtifactReview(t, false)
	result := admittedReviewerResultForTest(t, repo, record, record.State.SelectedLenses[0], 0)
	result.Inspection = reviewtransaction.ArtifactInspection{
		Status: "unavailable",
		Paths:  []string{},
		Reason: "the immutable inspection command timed out before any path could be read",
	}
	result.Evidence = []string{"inspection unavailable; see inspection.reason"}
	raw, err := json.Marshal(result)
	if err != nil {
		t.Fatalf("marshal result: %v", err)
	}
	input := k15WritePayload(t, "unavailable.json", raw)

	err = RunReviewCaptureResult(k15DefaultCaptureBinding(repo, started.LineageID, record, input), io.Discard)
	if err == nil {
		t.Fatal("capture admitted an unavailable inspection")
	}
	for _, want := range []string{
		"reviewer artifact admission incomplete",
		"inspection unavailable",
		"the immutable inspection command timed out",
		"lsh review capture-result",
	} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("error %q lacks %q", err, want)
		}
	}
}

func TestReviewCaptureResultCompletedStatusWithAlarmingEvidenceProseIsAdmitted(t *testing.T) {
	reviewEnabledHome(t)
	repo, started, _, record := newArtifactReview(t, false)
	payload := admittedReviewerPayloadForTest(t, repo, record, record.State.SelectedLenses[0], 0,
		"the fixture was unavailable in the previous release; nothing else changed, and this review inspected the complete frozen candidate scope")
	input := k15WritePayload(t, "alarming.json", payload)

	var output bytes.Buffer
	if err := RunReviewCaptureResult(k15DefaultCaptureBinding(repo, started.LineageID, record, input), &output); err != nil {
		t.Fatalf("completed inspection with alarming evidence prose was refused: %v\n%s", err, output.String())
	}
	var terminal reviewLastEventClosureResult
	decodeStrictReviewJSON(t, output.Bytes(), &terminal)
	if terminal.Operation != "review/capture-result" || terminal.State != reviewtransaction.StateApproved {
		t.Fatalf("alarming prose capture = %s", output.String())
	}
}

func TestReviewCaptureResultCompletedStatusWithReadFailureEvidenceIsRefusedByBackstop(t *testing.T) {
	reviewEnabledHome(t)
	repo, started, _, record := newArtifactReview(t, false)
	// The phrases are assembled at run time so that scans of this source do
	// not mistake the fixture for a real read failure.
	readFailure := "read " + "access " + "denied"
	notInspected := "could " + "not be " + "inspected"
	payload := admittedReviewerPayloadForTest(t, repo, record, record.State.SelectedLenses[0], 0,
		"inspection blocked: "+readFailure+" for the candidate diff")
	input := k15WritePayload(t, "read-failure.json", payload)

	err := RunReviewCaptureResult(k15DefaultCaptureBinding(repo, started.LineageID, record, input), io.Discard)
	if err == nil {
		t.Fatal("capture admitted read-failure evidence under a completed status")
	}
	for _, want := range []string{
		"reviewer artifact admission incomplete",
		notInspected,
		`inspection.status: "unavailable"`,
		"lsh review capture-result",
	} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("error %q lacks %q", err, want)
		}
	}
}

func TestReviewStatusClassifiesCapturedReviewerSlots(t *testing.T) {
	reviewEnabledHome(t)
	for _, tc := range []struct {
		name       string
		wantKind   string
		wantReason string
		capture    bool
		high       bool
	}{
		{name: "clean pending", wantKind: "collect", wantReason: "reviewer_results_required", capture: false, high: false},
		{name: "complete last event requires acknowledgement", wantKind: "execute", wantReason: "approved_acknowledgement_required", capture: true, high: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo, started, _, record := newArtifactReview(t, tc.high)
			if tc.capture {
				input := k15WritePayload(t, "result.json", admittedReviewerPayloadForTest(t, repo, record, record.State.SelectedLenses[0], 0))
				if err := RunReviewCaptureResult(k15DefaultCaptureBinding(repo, started.LineageID, record, input), io.Discard); err != nil {
					t.Fatalf("capture reviewer slot: %v", err)
				}
			}
			var output bytes.Buffer
			if err := RunReviewStatus([]string{"--cwd", repo, "--lineage", started.LineageID, "--contract", ReviewIntegrationContractV2, "--next-transition"}, &output); err != nil {
				t.Fatalf("status: %v\n%s", err, output.String())
			}
			var status ReviewTargetStatusResult
			decodeStrictReviewJSON(t, output.Bytes(), &status)
			if status.NextTransition == nil || string(status.NextTransition.Kind) != tc.wantKind || status.NextTransition.ReasonCode != tc.wantReason {
				t.Fatalf("next transition = %+v, want %s/%s", status.NextTransition, tc.wantKind, tc.wantReason)
			}
		})
	}
}

func TestCapturedCompactReviewViewUsesAdmittedRolesOverDuplicateProjections(t *testing.T) {
	reviewEnabledHome(t)
	repo, started, store, record := newArtifactReview(t, false)
	input := k15WritePayload(t, "result.json", admittedReviewerPayloadForTest(t, repo, record, record.State.SelectedLenses[0], 0))
	if err := RunReviewCaptureResult(k15DefaultCaptureBinding(repo, started.LineageID, record, input), io.Discard); err != nil {
		t.Fatalf("capture reviewer result: %v", err)
	}
	captured := k15LoadRecord(t, store)

	state := captured.State
	state.State = reviewtransaction.StateValidating
	state.EvidenceHash = ""
	state.ApprovedAckToken = ""
	if err := state.Validate(); err != nil {
		t.Fatalf("admitted capture must remain readable: %v", err)
	}
	ctx := context.Background()
	view, artifacts, err := capturedCompactReviewView(ctx, repo, store.Dir, state, state.CapturePhaseRevision)
	if err != nil {
		t.Fatalf("captured compact review view: %v", err)
	}
	if len(artifacts) != 1 || len(view.LensResults) != 1 || len(view.LensResults[0].Evidence) == 0 ||
		view.LensResults[0].Evidence[0] != k15DefaultAdmittedEvidence {
		t.Fatalf("captured view = %d artifacts, lens results %+v", len(artifacts), view.LensResults)
	}

	malformed := state
	malformed.AdmittedRoleResults = append([]reviewtransaction.CompactAdmittedRoleResult{}, state.AdmittedRoleResults...)
	malformed.AdmittedRoleResults[0].Value = json.RawMessage("{}")
	malformed.AdmittedRoleResults[0].ArtifactDigest = facadePayloadHash([]byte("{}\n"))
	if err := malformed.Validate(); err == nil {
		t.Fatal("malformed admitted value validated")
	}
	if _, _, err := capturedCompactReviewView(ctx, repo, store.Dir, malformed, malformed.CapturePhaseRevision); err == nil {
		t.Fatal("captured view accepted a malformed admitted value")
	}
}
