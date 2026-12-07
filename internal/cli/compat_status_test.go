package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// sortStrings sorts values ascending in place.
func sortStrings(values []string) {
	sort.Strings(values)
}

// assertReviewFailureMatchesPublishedSchema requires a failure envelope to
// satisfy the Go-side contract that mirrors its negotiated schema.
func assertReviewFailureMatchesPublishedSchema(t *testing.T, failure ReviewIntegrationFailure) {
	t.Helper()
	if err := failure.Validate(); err != nil {
		t.Fatalf("review failure violates its negotiated schema: %v", err)
	}
}

const compatHistoricalGeneratedLineage = "historical-generated-status"

// compatHistoricalGeneratedFixture persists a reviewing record the way a
// release without the generated-path interpretation wrote it.
func compatHistoricalGeneratedFixture(t *testing.T) (string, reviewtransaction.CompactStore, reviewtransaction.CompactRecord) {
	t.Helper()
	repo := initReviewCLIRepo(t)
	writeReviewStartCandidate(t, repo, "go.sum", "base dependency\n", 0o644)
	runReviewCLIGit(t, repo, "add", "go.sum")
	runReviewCLIGit(t, repo, "commit", "-qm", "historical generated base")
	writeReviewStartCandidate(t, repo, "go.sum", "candidate dependency\n", 0o644)
	writeReviewStartCandidate(t, repo, "service-token.ts", "export const token = 'candidate'\n", 0o644)

	store, record := createFrozenReviewingStatusRecord(t, repo, compatHistoricalGeneratedLineage, reviewtransaction.Target{
		Kind:              reviewtransaction.TargetCurrentChanges,
		IntendedUntracked: []string{},
	})
	record.State.InitialSnapshot.GeneratedPathInterpretation = ""
	record.State.CurrentSnapshot.GeneratedPathInterpretation = ""
	writeReconcileCLIRecord(t, repo, record.State)
	reloaded, err := store.Load()
	if err != nil {
		t.Fatalf("load historical snapshot authority: %v", err)
	}
	if len(reloaded.State.SelectedLenses) < 2 {
		t.Fatalf("historical fixture selected %d lenses, want at least 2", len(reloaded.State.SelectedLenses))
	}
	return repo, store, reloaded
}

// compatHistoricalFrozenContext rebuilds the frozen context of a snapshot and
// drops every generated marker, as an older release saw it.
func compatHistoricalFrozenContext(t *testing.T, repo string, snapshot reviewtransaction.Snapshot) reviewtransaction.FrozenCandidateContext {
	t.Helper()
	frozen, err := reviewtransaction.SnapshotBuilder{Repo: repo}.FrozenCandidateContext(t.Context(), snapshot)
	if err != nil {
		t.Fatalf("build historical frozen context: %v", err)
	}
	for i := range frozen.ChangedPathManifest {
		frozen.ChangedPathManifest[i].Generated = false
	}
	return frozen
}

// compatAssertPendingSubject requires the first pending collect input to be
// bound to want.
func compatAssertPendingSubject(t *testing.T, status ReviewTargetStatusResult, want reviewtransaction.ArtifactSubject, phase string) {
	t.Helper()
	next := status.NextTransition
	if next == nil || next.Collect == nil || len(next.Collect.Inputs) == 0 || next.Collect.Inputs[0].ArtifactSubject == nil {
		t.Fatalf("historical %s STATUS has no pending artifact subject", phase)
	}
	if got := *next.Collect.Inputs[0].ArtifactSubject; !reflect.DeepEqual(got, want) {
		t.Fatalf("historical %s STATUS subject = %+v\nwant %+v", phase, got, want)
	}
}

func TestCurrentStatusRoutesReviewerCaptureWithoutCompactPublication(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	if err := os.WriteFile(filepath.Join(repo, "tracked.txt"), []byte("base\nchanged\n"), 0o644); err != nil {
		t.Fatalf("write tracked.txt: %v", err)
	}
	started := runNegotiatedReviewStart(t, repo, "status-current-capture")

	var stdout bytes.Buffer
	args := []string{"status", "--cwd", repo, "--lineage", started.LineageID, "--contract", ReviewIntegrationContractV2, "--next-transition"}
	if err := RunReview(args, &stdout); err != nil {
		t.Fatalf("status: %v\n%s", err, stdout.String())
	}
	var status ReviewTargetStatusResult
	decodeStrictReviewJSON(t, stdout.Bytes(), &status)
	if err := status.Validate(); err != nil {
		t.Fatalf("status Validate: %v", err)
	}
	if status.Authority == nil || status.Authority.State != reviewtransaction.StateReviewing {
		t.Fatalf("status authority = %+v, want reviewing", status.Authority)
	}
	if status.NextTransition == nil {
		t.Fatal("status has no next transition")
	}
	if status.NextTransition.Kind != reviewNextTransitionCollect || status.NextTransition.ReasonCode != "reviewer_results_required" {
		t.Fatalf("next transition = %s/%s, want collect/reviewer_results_required", status.NextTransition.Kind, status.NextTransition.ReasonCode)
	}
}

func TestHistoricalReceiptStatusRemainsReadable(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	if err := os.WriteFile(filepath.Join(repo, "tracked.txt"), []byte("historical candidate\n"), 0o644); err != nil {
		t.Fatalf("write tracked.txt: %v", err)
	}
	fixture := seedHistoricalApprovalForRepo(t, repo, "historical-status-readable")
	if fixture.Record.State.State != reviewtransaction.StateApproved {
		t.Fatalf("historical approval state = %q, want approved", fixture.Record.State.State)
	}
}

func TestReviewStatusPreservesHistoricalGeneratedManifestBinding(t *testing.T) {
	for _, tc := range []struct {
		name     string
		admitted bool
	}{
		{name: "unadmitted", admitted: false},
		{name: "after partial admission", admitted: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			reviewEnabledHome(t)
			repo, store, record := compatHistoricalGeneratedFixture(t)
			lineage := record.State.LineageID
			legacyFrozen := compatHistoricalFrozenContext(t, repo, record.State.InitialSnapshot)

			wantSubjects := make([]reviewtransaction.ArtifactSubject, len(record.State.SelectedLenses))
			for order, lens := range record.State.SelectedLenses {
				subject, err := reviewtransaction.NewArtifactSubject(record.State, record.State.CapturePhaseRevision, legacyFrozen, lens, order, "")
				if err != nil {
					t.Fatalf("derive historical subject %s: %v", lens, err)
				}
				wantSubjects[order] = subject
			}

			before := explicitFrozenReviewingStatus(t, repo, lineage)
			compatAssertPendingSubject(t, before, wantSubjects[0], "before admission")

			if !tc.admitted {
				again := explicitFrozenReviewingStatus(t, repo, lineage)
				compatAssertPendingSubject(t, again, wantSubjects[0], "unadmitted after reconstruction")
				return
			}

			lens := record.State.SelectedLenses[0]
			result := admittedReviewerResultForTest(t, repo, record, lens, 0)
			result.SubjectHash = wantSubjects[0].SubjectHash
			payload, err := json.Marshal(result)
			if err != nil {
				t.Fatalf("encode admitted reviewer result: %v", err)
			}
			input := filepath.Join(t.TempDir(), "historical-admitted-result.json")
			if err := os.WriteFile(input, payload, 0o600); err != nil {
				t.Fatalf("write admitted reviewer result: %v", err)
			}
			var captured bytes.Buffer
			captureArgs := []string{
				"--cwd", repo,
				"--lineage", lineage,
				"--target", record.State.InitialSnapshot.Identity,
				"--lens", lens,
				"--order", "0",
				"--input", input,
			}
			if err := RunReviewCaptureResult(captureArgs, &captured); err != nil {
				t.Fatalf("capture historical reviewer result: %v\n%s", err, captured.String())
			}

			reloaded, err := store.Load()
			if err != nil {
				t.Fatalf("reload historical authority: %v", err)
			}
			if got := len(reloaded.State.AdmittedRoleResults); got != 1 {
				t.Fatalf("admitted role results = %d, want 1", got)
			}
			var admitted admittedReviewerResult
			if err := json.Unmarshal(reloaded.State.AdmittedRoleResults[0].Value, &admitted); err != nil {
				t.Fatalf("decode admitted reviewer result: %v", err)
			}
			if admitted.Subject.SubjectHash != wantSubjects[0].SubjectHash {
				t.Fatalf("admitted subject hash = %q, want %q", admitted.Subject.SubjectHash, wantSubjects[0].SubjectHash)
			}

			after := explicitFrozenReviewingStatus(t, repo, lineage)
			compatAssertPendingSubject(t, after, wantSubjects[1], "after partial admission")
		})
	}
}

func TestNegotiatedStatusBindsManifestlessCaptureSubjectsToTheFrozenDigest(t *testing.T) {
	repo, _, record := frozenReviewingStatusFixture(t, reviewtransaction.TargetCurrentChanges, nil)
	status := explicitFrozenReviewingStatus(t, repo, record.State.LineageID)
	if status.NextTransition == nil || status.NextTransition.Collect == nil {
		t.Fatal("frozen reviewing status has no collect transition")
	}
	inputs := status.NextTransition.Collect.Inputs
	if len(inputs) == 0 {
		t.Fatal("frozen reviewing status has no collect inputs")
	}
	if inputs[0].ChangedPathManifest != nil {
		t.Fatal("collect input inlines its changed path manifest")
	}
	if inputs[0].ArtifactSubject == nil {
		t.Fatal("collect input carries no artifact subject")
	}
	if status.Frozen == nil {
		t.Fatal("status publishes no frozen context")
	}
	if status.Frozen.ChangedPathManifestSHA256 != inputs[0].ArtifactSubject.ChangedPathManifestSHA256 {
		t.Fatalf("frozen manifest digest %q differs from subject digest %q",
			status.Frozen.ChangedPathManifestSHA256, inputs[0].ArtifactSubject.ChangedPathManifestSHA256)
	}
	if err := status.Validate(); err != nil {
		t.Fatalf("status Validate: %v", err)
	}

	frozen, err := reviewtransaction.SnapshotBuilder{Repo: repo}.FrozenCandidateContext(t.Context(), record.State.InitialSnapshot)
	if err != nil {
		t.Fatalf("rebuild frozen context: %v", err)
	}
	digest, err := frozenManifestDigestForProjection(frozen.ChangedPathManifest, status.Projection.Paths)
	if err != nil {
		t.Fatalf("frozen manifest digest: %v", err)
	}
	if digest != status.Frozen.ChangedPathManifestSHA256 {
		t.Fatalf("recomputed manifest digest = %q, want %q", digest, status.Frozen.ChangedPathManifestSHA256)
	}
	widened := append([]string{"docs/extra.md"}, status.Projection.Paths...)
	if _, err := frozenManifestDigestForProjection(frozen.ChangedPathManifest, widened); err == nil || !strings.Contains(err.Error(), "differ from the published projection paths") {
		t.Fatalf("digest over foreign paths error = %v", err)
	}

	unbound := status
	unbound.Frozen = &ReviewTargetStatusFrozen{
		Tier:                 status.Frozen.Tier,
		OriginalChangedLines: status.Frozen.OriginalChangedLines,
		CorrectionBudget:     status.Frozen.CorrectionBudget,
	}
	if err := unbound.Validate(); err == nil || !strings.Contains(err.Error(), "without the frozen candidate manifest digest") {
		t.Fatalf("status without frozen digest Validate error = %v", err)
	}

	subject := *inputs[0].ArtifactSubject
	forgedFrozen := reviewtransaction.FrozenCandidateContext{BaseTree: subject.BaseTree, CandidateTree: subject.CandidateTree}
	for _, path := range status.Projection.Paths {
		forgedFrozen.ChangedPathManifest = append(forgedFrozen.ChangedPathManifest, reviewtransaction.ChangedPathManifestEntry{
			Path:    path,
			Status:  "D",
			OldMode: "100644",
			NewMode: "000000",
			Deleted: true,
		})
	}
	forged, err := reviewtransaction.NewArtifactSubject(record.State, subject.AuthorityRevision, forgedFrozen, subject.Lens, subject.SelectedOrder, "")
	if err != nil {
		t.Fatalf("forge artifact subject: %v", err)
	}
	inputs[0].ArtifactSubject = &forged
	for i := range inputs[0].Arguments {
		if inputs[0].Arguments[i].Name == "subject-hash" {
			inputs[0].Arguments[i].Value = forged.SubjectHash
		}
	}
	if err := status.Validate(); err == nil || !strings.Contains(err.Error(), "differs from the frozen candidate manifest") {
		t.Fatalf("status with forged subject Validate error = %v", err)
	}
}
