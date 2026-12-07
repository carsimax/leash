package cli

import (
	"bytes"
	"io"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

func reviewTransitionArgumentValue(t *testing.T, input ReviewTransitionInput, name string) string {
	t.Helper()
	for _, argument := range input.Arguments {
		if argument.Name == name {
			return argument.Value
		}
	}
	t.Fatalf("collect input %q carries no %q argument", input.Name, name)
	return ""
}

// k15UnachievableFixture is a high-risk review together with the binding of
// its first pending reviewer slot.
type k15UnachievableFixture struct {
	repo        string
	started     ReviewFacadeStartResult
	lineage     string
	target      string
	revision    string
	subjectHash string
}

// k15StartUnachievableFixture starts a four-lens review and reads the
// binding of the first offered reviewer slot from STATUS.
func k15StartUnachievableFixture(t *testing.T) (k15UnachievableFixture, ReviewTargetStatusResult, []byte) {
	t.Helper()
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	fixture := k15UnachievableFixture{repo: repo, started: startHighRiskCLIReview(t, repo)}
	status, raw := fixture.status(t)
	if status.NextTransition == nil || status.NextTransition.Collect == nil || len(status.NextTransition.Collect.Inputs) == 0 {
		t.Fatalf("first STATUS offers no reviewer input: %s", raw)
	}
	pending := status.NextTransition.Collect.Inputs[0]
	fixture.lineage = reviewTransitionArgumentValue(t, pending, "lineage")
	fixture.target = reviewTransitionArgumentValue(t, pending, "target")
	fixture.revision = reviewTransitionArgumentValue(t, pending, "expected-revision")
	if pending.ArtifactSubject != nil {
		fixture.subjectHash = pending.ArtifactSubject.SubjectHash
	}
	return fixture, status, raw
}

func (fixture k15UnachievableFixture) status(t *testing.T) (ReviewTargetStatusResult, []byte) {
	t.Helper()
	var output bytes.Buffer
	args := []string{"status", "--cwd", fixture.repo, "--lineage", fixture.started.LineageID, "--contract", ReviewIntegrationContractV2, "--next-transition"}
	if err := RunReview(args, &output); err != nil {
		t.Fatalf("STATUS --next-transition: %v\n%s", err, output.String())
	}
	var status ReviewTargetStatusResult
	decodeStrictReviewJSON(t, output.Bytes(), &status)
	return status, output.Bytes()
}

func (fixture k15UnachievableFixture) unachievable(stdout io.Writer, extra ...string) error {
	args := append([]string{
		"capture-unachievable", "--cwd", fixture.repo,
		"--lineage", fixture.lineage,
		"--target", fixture.target,
		"--expected-revision", fixture.revision,
	}, extra...)
	return RunReview(args, stdout)
}

func (fixture k15UnachievableFixture) load(t *testing.T) reviewtransaction.CompactRecord {
	t.Helper()
	return k15LoadRecord(t, k15OpenStore(t, fixture.repo, fixture.started.LineageID))
}

func (fixture k15UnachievableFixture) assertCollectsFourReviewers(t *testing.T, status ReviewTargetStatusResult) {
	t.Helper()
	next := status.NextTransition
	if next == nil || next.Kind != reviewNextTransitionCollect || next.ReasonCode != "reviewer_results_required" ||
		next.Collect == nil || len(next.Collect.Inputs) != 4 {
		t.Fatalf("expected four reviewer inputs, got %+v", next)
	}
}

func TestReviewCaptureUnachievableLensSlotStopsStatusFromReofferingIt(t *testing.T) {
	fixture, first, _ := k15StartUnachievableFixture(t)
	fixture.assertCollectsFourReviewers(t, first)
	pending := first.NextTransition.Collect.Inputs[0]
	if pending.ArtifactSubject == nil || fixture.subjectHash == "" {
		t.Fatalf("pending input carries no artifact subject: %+v", pending.ArtifactSubject)
	}
	firstLens := fixture.started.SelectedLenses[0]

	var declared bytes.Buffer
	if err := fixture.unachievable(&declared,
		"--request-hash", fixture.subjectHash,
		"--reason", "relay_transport_bound_exceeded",
		"--detail", "elapsed 42s against a 30s host relay bound",
	); err != nil {
		t.Fatalf("review capture-unachievable: %v\n%s", err, declared.String())
	}
	var capture reviewUnachievableLensCaptureArtifact
	decodeStrictReviewJSON(t, declared.Bytes(), &capture)
	if !capture.Recorded || capture.Lens != firstLens || capture.SelectedOrder != 0 {
		t.Fatalf("unachievable declaration = %+v", capture)
	}

	after, afterRaw := fixture.status(t)
	if after.NextTransition == nil || after.NextTransition.Kind != reviewNextTransitionStop ||
		after.NextTransition.ReasonCode != "unachievable_lens_slot" || after.NextTransition.Collect != nil {
		t.Fatalf("STATUS after declaration = %s", afterRaw)
	}
	validatePublishedReviewSchema(t, compileWholeNativeStatusSchema(t, "status-v9.schema.json"), afterRaw)
	slots := after.NextTransition.UnachievableLensSlots
	if slots == nil || len(*slots) != 1 {
		t.Fatalf("unachievable lens slots = %+v", slots)
	}
	declaredSlot := (*slots)[0]
	if declaredSlot.Lens != firstLens || declaredSlot.SelectedOrder != 0 || declaredSlot.SubjectHash != fixture.subjectHash ||
		declaredSlot.Reason != "relay_transport_bound_exceeded" ||
		declaredSlot.Withdraw.Operation != reviewCaptureUnachievableCaptureOperation ||
		!strings.HasPrefix(declaredSlot.Withdraw.Command, "lsh review capture-unachievable ") {
		t.Fatalf("declared slot = %+v", declaredSlot)
	}

	restarted, restartedRaw := fixture.status(t)
	if restarted.NextTransition == nil || restarted.NextTransition.Kind != reviewNextTransitionStop ||
		restarted.NextTransition.ReasonCode != "unachievable_lens_slot" {
		t.Fatalf("restarted STATUS = %s", restartedRaw)
	}

	record := fixture.load(t)
	attempts := record.State.UnachievableLensAttempts
	if len(attempts) != 1 || attempts[0].Lens != firstLens || attempts[0].SelectedOrder != 0 ||
		attempts[0].SubjectHash != fixture.subjectHash || attempts[0].Reason != "relay_transport_bound_exceeded" {
		t.Fatalf("stored unachievable attempts = %+v", attempts)
	}
	if record.State.State != reviewtransaction.StateReviewing {
		t.Fatalf("state after declaration = %q", record.State.State)
	}

	withdrawArgs := []string{"capture-unachievable", "--cwd", fixture.repo}
	for _, argument := range declaredSlot.Withdraw.Arguments {
		withdrawArgs = append(withdrawArgs, argument.Token)
	}
	var withdrawn bytes.Buffer
	if err := RunReview(withdrawArgs, &withdrawn); err != nil {
		t.Fatalf("review capture-unachievable --withdraw=true (recovered from the stop): %v\n%s", err, withdrawn.String())
	}
	var withdrawal reviewUnachievableLensWithdrawalArtifact
	decodeStrictReviewJSON(t, withdrawn.Bytes(), &withdrawal)
	if !withdrawal.Withdrawn {
		t.Fatalf("withdrawal = %+v", withdrawal)
	}

	reoffered, _ := fixture.status(t)
	fixture.assertCollectsFourReviewers(t, reoffered)
	if subject := reoffered.NextTransition.Collect.Inputs[0].ArtifactSubject; subject == nil || subject.SubjectHash != declaredSlot.SubjectHash {
		t.Fatalf("reoffered first subject = %+v", subject)
	}
	if attempts := fixture.load(t).State.UnachievableLensAttempts; len(attempts) != 0 {
		t.Fatalf("attempts after withdrawal = %+v", attempts)
	}
}

func TestReviewCaptureUnachievableRejectsMismatchedRequestHash(t *testing.T) {
	fixture, _, _ := k15StartUnachievableFixture(t)
	if err := fixture.unachievable(io.Discard,
		"--request-hash", "sha256:"+strings.Repeat("0", 64),
		"--reason", "relay_transport_bound_exceeded",
	); err == nil {
		t.Fatal("declaration with a mismatched request hash succeeded")
	}
	if attempts := fixture.load(t).State.UnachievableLensAttempts; len(attempts) != 0 {
		t.Fatalf("mismatched declaration stored attempts %+v", attempts)
	}
}

func TestReviewCaptureUnachievableWithdrawIsIdempotentAndRefusesBadCombinations(t *testing.T) {
	fixture, _, _ := k15StartUnachievableFixture(t)

	if err := fixture.unachievable(io.Discard,
		"--request-hash", fixture.subjectHash,
		"--withdraw=true",
		"--reason", "relay_transport_bound_exceeded",
	); err == nil {
		t.Fatal("withdrawal combined with a reason succeeded")
	}

	var never bytes.Buffer
	if err := fixture.unachievable(&never, "--request-hash", fixture.subjectHash, "--withdraw=true"); err != nil {
		t.Fatalf("withdraw of a never-declared slot: %v\n%s", err, never.String())
	}
	var neverWithdrawal reviewUnachievableLensWithdrawalArtifact
	decodeStrictReviewJSON(t, never.Bytes(), &neverWithdrawal)
	if neverWithdrawal.Withdrawn {
		t.Fatalf("never-declared withdrawal = %+v", neverWithdrawal)
	}

	var declared bytes.Buffer
	if err := fixture.unachievable(&declared, "--request-hash", fixture.subjectHash, "--reason", "relay_transport_bound_exceeded"); err != nil {
		t.Fatalf("declare unachievable slot: %v\n%s", err, declared.String())
	}
	store := k15OpenStore(t, fixture.repo, fixture.started.LineageID)
	var withdrawn bytes.Buffer
	if err := fixture.unachievable(&withdrawn, "--request-hash", fixture.subjectHash, "--withdraw=true"); err != nil {
		t.Fatalf("withdraw declared slot: %v\n%s", err, withdrawn.String())
	}
	beforeReplay := k15LoadRecord(t, store)

	var replay bytes.Buffer
	if err := fixture.unachievable(&replay, "--request-hash", fixture.subjectHash, "--withdraw=true"); err != nil {
		t.Fatalf("exact replay of an already-withdrawn declaration: %v\n%s", err, replay.String())
	}
	var replayWithdrawal reviewUnachievableLensWithdrawalArtifact
	decodeStrictReviewJSON(t, replay.Bytes(), &replayWithdrawal)
	if replayWithdrawal.Withdrawn {
		t.Fatalf("replayed withdrawal = %+v", replayWithdrawal)
	}
	if after := k15LoadRecord(t, store); after.Revision != beforeReplay.Revision {
		t.Fatalf("replayed withdrawal moved revision %q -> %q", beforeReplay.Revision, after.Revision)
	}
}
