package cli

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// admittedReviewerRecordEntry returns the admitted lens result stored for the
// slot (lens, order).
func admittedReviewerRecordEntry(t *testing.T, store reviewtransaction.CompactStore, lens string, order int) reviewtransaction.CompactAdmittedRoleResult {
	t.Helper()
	record, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range record.State.AdmittedRoleResults {
		if entry.Role == reviewtransaction.CompactRoleLens && entry.Lens == lens && entry.SelectedOrder == order {
			return entry
		}
	}
	t.Fatalf("canonical admitted lens entry for %s order %d is absent", lens, order)
	return reviewtransaction.CompactAdmittedRoleResult{}
}

// assertReviewerSlotUnchanged requires the stored slot to still hold before.
func assertReviewerSlotUnchanged(t *testing.T, store reviewtransaction.CompactStore, lens string, order int, before reviewtransaction.CompactAdmittedRoleResult) {
	t.Helper()
	after := admittedReviewerRecordEntry(t, store, lens, order)
	if after.ArtifactDigest != before.ArtifactDigest || after.ResultHash != before.ResultHash || !bytes.Equal(after.Value, before.Value) {
		t.Fatalf("reviewer slot %s order %d changed:\nbefore %+v\nafter  %+v", lens, order, before, after)
	}
}

// assertOccupiedReviewerSlotStatusContinuation requires the slot conflict to
// point at STATUS only, and STATUS to keep offering the reviewer collect.
func assertOccupiedReviewerSlotStatusContinuation(t *testing.T, err error, repo, lineage string) {
	t.Helper()
	message := err.Error()
	if !strings.Contains(message, "reviewer_result_slot_occupied") {
		t.Fatalf("slot conflict message lacks reviewer_result_slot_occupied: %s", message)
	}
	for _, forbidden := range []string{"repository_context_capture_failed", "retry", "review capture-result", "review dispose-result", "review preserve-result"} {
		if strings.Contains(message, forbidden) {
			t.Fatalf("slot conflict message offers %q: %s", forbidden, message)
		}
	}
	for _, want := range []string{reviewNextTransitionRefreshCommand, "authoritative continuation"} {
		if !strings.Contains(message, want) {
			t.Fatalf("slot conflict message lacks %q: %s", want, message)
		}
	}

	var out bytes.Buffer
	if err := RunReviewStatus([]string{"--cwd", repo, "--lineage", lineage, "--contract", ReviewIntegrationContractV2, "--next-transition"}, &out); err != nil {
		t.Fatal(err)
	}
	var status ReviewTargetStatusResult
	decodeStrictReviewJSON(t, out.Bytes(), &status)
	next := status.NextTransition
	if next == nil || next.Kind != reviewNextTransitionCollect || next.ReasonCode != "reviewer_results_required" {
		t.Fatalf("next transition = %+v, want the reviewer result collect", next)
	}
}

// blockCanonicalAuthorityWrite makes the lineage's authority directory
// read-only until the test ends.
func blockCanonicalAuthorityWrite(t *testing.T, repo, lineage string) {
	t.Helper()
	store, err := reviewtransaction.CompactAuthoritativeStore(context.Background(), repo, lineage)
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(store.Dir)
	if err != nil {
		t.Fatal(err)
	}
	mode := info.Mode().Perm()
	if err := os.Chmod(store.Dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(store.Dir, mode); err != nil {
			t.Errorf("restore compact authority permissions: %v", err)
		}
	})
}

func TestOccupiedSlotUsesStatusContinuationForOpaqueCapture(t *testing.T) {
	reviewEnabledHome(t)
	lineage := "slot-conflict-classification"
	binding, _, repo := startedOpaqueCaptureBinding(t, lineage)

	first := admissibleOpaqueReviewerResult(t, binding, "first reviewer evidence")
	var captured bytes.Buffer
	if err := RunReviewCaptureResult(append(append([]string{}, binding...), "--input", first), &captured); err != nil {
		t.Fatalf("first capture failed: %v", err)
	}

	index := slices.Index(binding, "--lens")
	if index < 0 || index == len(binding)-1 {
		t.Fatal("opaque capture binding omits --lens")
	}
	lens := binding[index+1]
	store, err := reviewtransaction.CompactAuthoritativeStore(context.Background(), repo, lineage)
	if err != nil {
		t.Fatal(err)
	}
	before := admittedReviewerRecordEntry(t, store, lens, 0)

	var replayed bytes.Buffer
	if err := RunReviewCaptureResult(append(append([]string{}, binding...), "--input", first), &replayed); err != nil {
		t.Fatalf("identical replay failed: %v", err)
	}
	if replayed.String() != captured.String() {
		t.Fatalf("identical replay printed different output:\nfirst  %s\nreplay %s", captured.String(), replayed.String())
	}

	second := admissibleOpaqueReviewerResult(t, binding, "second reviewer evidence")
	err = RunReviewCaptureResult(append(append([]string{}, binding...), "--input", second), io.Discard)
	if !errors.Is(err, reviewtransaction.ErrCapturedReviewerResultSlotConflict) {
		t.Fatalf("different result for an occupied slot = %v, want a slot conflict", err)
	}
	assertOccupiedReviewerSlotStatusContinuation(t, err, repo, lineage)
	assertReviewerSlotUnchanged(t, store, lens, 0, before)
}

func TestOccupiedSlotUsesStatusContinuationForDirectCapture(t *testing.T) {
	reviewEnabledHome(t)
	repo, started, store, record := newArtifactReview(t, true)
	lens := record.State.SelectedLenses[0]
	input := filepath.Join(t.TempDir(), "reviewer-result.json")
	args := []string{"--cwd", repo, "--lineage", started.LineageID, "--target", record.State.InitialSnapshot.Identity, "--lens", lens, "--order", "0", "--input", input}
	if err := os.WriteFile(input, admittedReviewerPayloadForTest(t, repo, record, lens, 0), 0o600); err != nil {
		t.Fatal(err)
	}

	var captured bytes.Buffer
	if err := RunReviewCaptureResult(args, &captured); err != nil {
		t.Fatalf("first capture failed: %v", err)
	}
	before := admittedReviewerRecordEntry(t, store, lens, 0)
	var replayed bytes.Buffer
	if err := RunReviewCaptureResult(args, &replayed); err != nil {
		t.Fatalf("identical replay failed: %v", err)
	}
	if replayed.String() != captured.String() {
		t.Fatalf("identical replay printed different output:\nfirst  %s\nreplay %s", captured.String(), replayed.String())
	}

	if err := os.WriteFile(input, admittedReviewerPayloadForTest(t, repo, record, lens, 0, "different reviewer evidence"), 0o600); err != nil {
		t.Fatal(err)
	}
	err := RunReviewCaptureResult(args, io.Discard)
	if !errors.Is(err, reviewtransaction.ErrCapturedReviewerResultSlotConflict) {
		t.Fatalf("different result for an occupied slot = %v, want a slot conflict", err)
	}
	assertOccupiedReviewerSlotStatusContinuation(t, err, repo, started.LineageID)
	assertReviewerSlotUnchanged(t, store, lens, 0, before)
}

func TestGenuineRepositoryContextCaptureFailureKeepsItsCode(t *testing.T) {
	reviewEnabledHome(t)
	binding, _, repo := startedOpaqueCaptureBinding(t, "slot-conflict-control")
	result := admissibleOpaqueReviewerResult(t, binding, "reviewer evidence")
	blockCanonicalAuthorityWrite(t, repo, "slot-conflict-control")

	err := RunReviewCaptureResult(append(append([]string{}, binding...), "--input", result), io.Discard)
	if err == nil {
		t.Fatal("capture into a read-only authority succeeded")
	}
	for _, want := range []string{"repository_context_capture_failed", "retry capture-result with the same exact binding or refresh status"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("capture error lacks %q: %v", want, err)
		}
	}
}
