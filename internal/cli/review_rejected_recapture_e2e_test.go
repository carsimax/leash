package cli

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// envelopelessReviewerPayload has findings and evidence but neither a
// subject hash nor an inspection report.
const envelopelessReviewerPayload = `{"findings":[],"evidence":["inspection: reviewed every frozen candidate path"]}`

func failEnvelopelessCapture(t *testing.T, repo string, started ReviewFacadeStartResult, record reviewtransaction.CompactRecord) {
	t.Helper()
	input := k15WritePayload(t, "malformed.json", []byte(envelopelessReviewerPayload))
	err := RunReviewCaptureResult(k15DefaultCaptureBinding(repo, started.LineageID, record, input), io.Discard)
	if err == nil {
		t.Fatal("envelope-less reviewer payload was admitted; the capture must refuse it")
	}
	const separator = "; the rejected reviewer payload was preserved at "
	before, after, found := strings.Cut(err.Error(), separator)
	if !found {
		t.Fatalf("refusal %q does not name the preserved payload", err)
	}
	if before != "reviewer artifact admission incomplete: reviewer did not report completed candidate inspection" {
		t.Fatalf("refusal reason = %q", before)
	}
	if after == "" {
		t.Fatalf("refusal %q names no preserved payload location", err)
	}
}

func assertCompactAuthorityOmitsRejectedCapture(t *testing.T, authorityRoot string, forbidden ...[]byte) {
	t.Helper()
	err := filepath.Walk(authorityRoot, func(path string, info os.FileInfo, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		contents, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for _, needle := range forbidden {
			if bytes.Contains(contents, needle) {
				t.Fatalf("compact authority retained rejected reviewer capture material in %s", path)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("scan compact authority for rejected reviewer capture material: %v", err)
	}
}

// k15ReadStatus runs negotiated STATUS for the review's lineage.
func k15ReadStatus(t *testing.T, repo, lineage string) ReviewTargetStatusResult {
	t.Helper()
	var output bytes.Buffer
	args := []string{"status", "--contract", ReviewIntegrationContractV2, "--next-transition", "--cwd", repo, "--lineage", lineage}
	if err := RunReview(args, &output); err != nil {
		t.Fatalf("read status: %v\n%s", err, output.String())
	}
	var status ReviewTargetStatusResult
	decodeStrictReviewJSON(t, output.Bytes(), &status)
	return status
}

// k15FirstOfferedInput returns the first reviewer input STATUS collects.
func k15FirstOfferedInput(t *testing.T, status ReviewTargetStatusResult) ReviewTransitionInput {
	t.Helper()
	if status.NextTransition == nil || status.NextTransition.Collect == nil || len(status.NextTransition.Collect.Inputs) == 0 {
		t.Fatalf("STATUS offers no reviewer input: %+v", status.NextTransition)
	}
	return status.NextTransition.Collect.Inputs[0]
}

func TestReviewCaptureResultRecapturesSameLensAfterRejectedAdmission(t *testing.T) {
	reviewEnabledHome(t)
	repo, started, store, record := newArtifactReview(t, true)
	offered := k15FirstOfferedInput(t, k15ReadStatus(t, repo, started.LineageID))

	failEnvelopelessCapture(t, repo, started, record)

	afterRejected := k15LoadRecord(t, store)
	if afterRejected.Revision != record.Revision || !reflect.DeepEqual(afterRejected.State, record.State) {
		t.Fatal("rejected capture changed the compact authority")
	}
	if len(afterRejected.State.AdmittedRoleResults) != 0 {
		t.Fatalf("rejected capture admitted %+v", afterRejected.State.AdmittedRoleResults)
	}

	authorityRoot := filepath.Dir(filepath.Dir(store.Dir))
	sum := sha256.Sum256([]byte(envelopelessReviewerPayload))
	digest := hex.EncodeToString(sum[:])
	assertCompactAuthorityOmitsRejectedCapture(t, authorityRoot,
		[]byte(envelopelessReviewerPayload), []byte(digest), []byte("sha256:"+digest))
	if _, err := os.Lstat(filepath.Join(authorityRoot, "incidents", started.LineageID)); !os.IsNotExist(err) {
		t.Fatalf("rejected capture opened an incident: %v", err)
	}

	if again := k15FirstOfferedInput(t, k15ReadStatus(t, repo, started.LineageID)); !reflect.DeepEqual(again, offered) {
		t.Fatalf("STATUS reoffer changed:\n%+v\n%+v", again, offered)
	}

	corrected := k15WritePayload(t, "corrected.json", admittedReviewerPayloadForTest(t, repo, record, record.State.SelectedLenses[0], 0))
	args := k15DefaultCaptureBinding(repo, started.LineageID, record, corrected)
	var first bytes.Buffer
	if err := RunReviewCaptureResult(args, &first); err != nil {
		t.Fatalf("corrected capture after rejected admission was refused: %v\n%s", err, first.String())
	}
	var artifact reviewResultArtifact
	decodeStrictReviewJSON(t, first.Bytes(), &artifact)
	if artifact.AdmissionDecision != reviewtransaction.ArtifactAdmissionCompleted {
		t.Fatalf("corrected admission = %q", artifact.AdmissionDecision)
	}

	var replay bytes.Buffer
	if err := RunReviewCaptureResult(args, &replay); err != nil {
		t.Fatalf("replay corrected capture: %v\n%s", err, replay.String())
	}
	if !bytes.Equal(replay.Bytes(), first.Bytes()) {
		t.Fatalf("replay output differs:\nfirst=%s\nreplay=%s", first.String(), replay.String())
	}

	different := k15WritePayload(t, "different.json", admittedReviewerPayloadForTest(t, repo, record, record.State.SelectedLenses[0], 0,
		"inspection: different evidence over every frozen candidate path"))
	if err := RunReviewCaptureResult(k15DefaultCaptureBinding(repo, started.LineageID, record, different), io.Discard); err == nil {
		t.Fatal("a second, different result for the same slot was admitted")
	}
	if artifact.Reference == "" || artifact.Path != "" {
		t.Fatalf("artifact reference %q path %q", artifact.Reference, artifact.Path)
	}
}

func TestRetiredReviewResultVerbsAreAbsent(t *testing.T) {
	verbs := []string{"preserve-result", "dispose-result"}
	for _, verb := range verbs {
		t.Run(verb, func(t *testing.T) {
			var output bytes.Buffer
			err := RunReview([]string{verb, "--help"}, &output)
			if err == nil || !strings.Contains(err.Error(), "unknown review command") {
				t.Fatalf("review %s --help error = %v", verb, err)
			}
			if strings.Contains(output.String(), verb) {
				t.Fatalf("review %s --help printed the verb:\n%s", verb, output.String())
			}
			var usage bytes.Buffer
			if err := RunReview(nil, &usage); err != nil {
				t.Fatalf("review usage: %v", err)
			}
			for _, retired := range verbs {
				if strings.Contains(usage.String(), retired) {
					t.Fatalf("review usage lists retired verb %q", retired)
				}
			}
		})
	}
}

func TestReviewCaptureResultRecapturesSameLensAfterPreInspectionAccessFailure(t *testing.T) {
	reviewEnabledHome(t)
	repo, started, store, record := newArtifactReview(t, true)
	lens0 := record.State.SelectedLenses[0]
	identity := record.State.InitialSnapshot.Identity
	revision := record.State.CapturePhaseRevision

	status := k15ReadStatus(t, repo, started.LineageID)
	if status.NextTransition == nil || status.NextTransition.Kind != reviewNextTransitionCollect ||
		status.NextTransition.ReasonCode != "reviewer_results_required" {
		t.Fatalf("first STATUS = %+v", status.NextTransition)
	}
	offered := k15FirstOfferedInput(t, status)
	arguments, err := reviewTransitionArgumentMap(offered.Arguments)
	if err != nil {
		t.Fatalf("offered arguments: %v", err)
	}
	for name, want := range map[string]string{
		"lineage":           started.LineageID,
		"target":            identity,
		"expected-revision": revision,
		"lens":              lens0,
		"order":             "0",
	} {
		if arguments[name] != want {
			t.Fatalf("offered argument %s = %q, want %q", name, arguments[name], want)
		}
	}
	subject := offered.ArtifactSubject
	if subject == nil || subject.LineageID != started.LineageID || subject.AuthorityRevision != revision ||
		subject.TargetIdentity != identity || subject.Lens != lens0 || subject.SelectedOrder != 0 {
		t.Fatalf("offered subject = %+v", subject)
	}

	incomplete := admittedReviewerResultForTest(t, repo, record, lens0, 0)
	incomplete.Inspection.Status = "incomplete"
	incomplete.Inspection.Paths = []string{}
	incomplete.Evidence = []string{"provider access failed before candidate inspection"}
	if incomplete.SubjectHash != subject.SubjectHash {
		t.Fatalf("result subject %q, offered %q", incomplete.SubjectHash, subject.SubjectHash)
	}
	raw, err := json.Marshal(incomplete)
	if err != nil {
		t.Fatalf("marshal incomplete result: %v", err)
	}
	captureArgs := []string{
		"--cwd", repo,
		"--lineage", started.LineageID,
		"--expected-revision", revision,
		"--target", identity,
		"--lens", lens0,
		"--order", "0",
		"--input", k15WritePayload(t, "incomplete.json", raw),
	}
	err = RunReviewCaptureResult(captureArgs, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "reviewer did not report completed candidate inspection") {
		t.Fatalf("incomplete inspection capture error = %v", err)
	}

	afterFailure := k15LoadRecord(t, store)
	if afterFailure.Revision != record.Revision || len(afterFailure.State.AdmittedRoleResults) != 0 {
		t.Fatalf("refused capture changed authority: revision %q results %d", afterFailure.Revision, len(afterFailure.State.AdmittedRoleResults))
	}

	if again := k15FirstOfferedInput(t, k15ReadStatus(t, repo, started.LineageID)); !reflect.DeepEqual(again, offered) {
		t.Fatalf("STATUS reoffer changed:\n%+v\n%+v", again, offered)
	}

	captureArgs[len(captureArgs)-1] = k15WritePayload(t, "corrected.json", admittedReviewerPayloadForTest(t, repo, record, lens0, 0))
	var output bytes.Buffer
	if err := RunReviewCaptureResult(captureArgs, &output); err != nil {
		t.Fatalf("corrected capture after STATUS reoffer: %v\n%s", err, output.String())
	}
	var artifact reviewResultArtifact
	decodeStrictReviewJSON(t, output.Bytes(), &artifact)
	if artifact.AdmissionDecision != reviewtransaction.ArtifactAdmissionCompleted || artifact.Reference == "" || artifact.Path != "" {
		t.Fatalf("corrected artifact = %+v", artifact)
	}
}
