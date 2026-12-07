package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// frozenCollectEnvelope serializes the STATUS fields that must not move
// while a frozen authority waits for reviewer results.
func frozenCollectEnvelope(t *testing.T, status ReviewTargetStatusResult) []byte {
	t.Helper()
	data, err := json.Marshal([]any{
		status.Authority, status.Frozen, status.TargetIdentity,
		status.AuthorityTargetIdentity, status.Projection, status.NextTransition,
	})
	if err != nil {
		t.Fatalf("marshal frozen collect envelope: %v", err)
	}
	return data
}

// k14CaptureFrozenLens captures one admissible reviewer payload for lens at
// order and returns the capture output.
func k14CaptureFrozenLens(t *testing.T, repo string, record reviewtransaction.CompactRecord, lens string, order int, payload []byte) (*bytes.Buffer, error) {
	t.Helper()
	input := filepath.Join(t.TempDir(), lens+".json")
	if err := os.WriteFile(input, payload, 0o600); err != nil {
		t.Fatalf("write reviewer input: %v", err)
	}
	var out bytes.Buffer
	err := RunReviewCaptureResult([]string{
		"--cwd", repo, "--lineage", record.State.LineageID,
		"--target", record.State.InitialSnapshot.Identity,
		"--lens", lens, "--order", strconv.Itoa(order), "--input", input,
	}, &out)
	return &out, err
}

// captureFrozenReviewerResults captures clean results for the first count
// selected lenses of record.
func captureFrozenReviewerResults(t *testing.T, repo string, record reviewtransaction.CompactRecord, count int) {
	t.Helper()
	for order, lens := range record.State.SelectedLenses[:count] {
		payload := admittedReviewerPayloadForTest(t, repo, record, lens, order)
		if out, err := k14CaptureFrozenLens(t, repo, record, lens, order, payload); err != nil {
			t.Fatalf("capture %s: %v\n%s", lens, err, out.String())
		}
	}
}

// k14WriteLiveDrift moves the live workspace away from the frozen candidate.
func k14WriteLiveDrift(t *testing.T, repo string) {
	t.Helper()
	writeReviewStartCandidate(t, repo, "service-token.ts", "export const token = 'live drift'\n", 0o644)
	writeUndeclaredWorkspaceFile(t, repo, "live-untracked.txt", "live drift\n", 0o644)
}

func TestExplicitFrozenReviewingStatusResumesPendingCandidateAfterDrift(t *testing.T) {
	reviewEnabledHome(t)
	for _, kind := range []reviewtransaction.TargetKind{
		reviewtransaction.TargetCurrentChanges,
		reviewtransaction.TargetBaseDiff,
		reviewtransaction.TargetBaseWorkspaceOverlay,
	} {
		t.Run(string(kind), func(t *testing.T) {
			repo, _, record := frozenReviewingStatusFixture(t, kind, nil)
			lineage := record.State.LineageID
			snapshot := record.State.InitialSnapshot
			inventory := readLegacyAuthorityTree(t, reviewCLIAuthorityRoot(t, repo))
			before := frozenCollectEnvelope(t, explicitFrozenReviewingStatus(t, repo, lineage))

			k14WriteLiveDrift(t, repo)

			status := explicitFrozenReviewingStatus(t, repo, lineage)
			if err := status.Validate(); err != nil {
				t.Fatalf("frozen STATUS invalid: %v", err)
			}
			if status.Applicability != reviewtransaction.TargetApplicabilityCurrent ||
				status.Authority == nil || status.Authority.LineageID != lineage || status.Authority.Revision != record.Revision ||
				status.TargetIdentity != snapshot.Identity ||
				status.NextTransition == nil || status.NextTransition.Kind != reviewNextTransitionCollect ||
				status.NextTransition.ReasonCode != "reviewer_results_required" {
				t.Fatalf("frozen STATUS after drift = %#v", status)
			}
			projection := status.Projection
			if projection.Kind != snapshot.Kind ||
				projection.BaseTree != snapshot.BaseTree ||
				projection.InitialReviewTree != snapshot.CandidateTree ||
				projection.CurrentCandidateTree != snapshot.CandidateTree ||
				projection.PathsDigest != snapshot.PathsDigest ||
				!reflect.DeepEqual(projection.Paths, snapshot.Paths) ||
				!reflect.DeepEqual(projection.IntendedUntracked, snapshot.IntendedUntracked) ||
				projection.IntendedUntrackedProof != snapshot.IntendedUntrackedProof {
				t.Fatalf("projection is not the frozen one:\ngot  %#v\nwant %#v", projection, snapshot)
			}

			frozen, err := reviewtransaction.SnapshotBuilder{Repo: repo}.FrozenCandidateContext(t.Context(), snapshot)
			if err != nil {
				t.Fatalf("frozen candidate context: %v", err)
			}
			want, err := reviewtransaction.NewArtifactSubject(record.State, record.State.CapturePhaseRevision, frozen, record.State.SelectedLenses[0], 0, "")
			if err != nil {
				t.Fatalf("artifact subject: %v", err)
			}
			inputs := status.NextTransition.Collect
			if inputs == nil || len(inputs.Inputs) == 0 || inputs.Inputs[0].ArtifactSubject == nil ||
				!reflect.DeepEqual(*inputs.Inputs[0].ArtifactSubject, want) {
				t.Fatalf("first collect input subject differs from the frozen subject %#v", want)
			}

			if after := frozenCollectEnvelope(t, status); !bytes.Equal(after, before) {
				t.Fatalf("frozen envelope moved after drift:\nbefore %s\nafter  %s", before, after)
			}
			if got := readLegacyAuthorityTree(t, reviewCLIAuthorityRoot(t, repo)); !reflect.DeepEqual(got, inventory) {
				t.Fatal("frozen STATUS wrote to the authority tree")
			}
		})
	}
}

func TestExplicitFrozenReviewingStatusUsesFrozenUntrackedScope(t *testing.T) {
	reviewEnabledHome(t)
	repo, _, record := frozenReviewingStatusFixture(t, reviewtransaction.TargetCurrentChanges, []string{"frozen-untracked.txt"})
	lineage := record.State.LineageID
	k14WriteLiveDrift(t, repo)

	selectorless := explicitFrozenReviewingStatus(t, repo, "")
	if selectorless.NextTransition == nil || selectorless.NextTransition.ReasonCode != "intended_untracked_selection_required" {
		t.Fatalf("selectorless STATUS transition = %#v", selectorless.NextTransition)
	}

	status := explicitFrozenReviewingStatus(t, repo, lineage)
	if !reflect.DeepEqual(status.Projection.IntendedUntracked, []string{"frozen-untracked.txt"}) ||
		status.NextTransition == nil || status.NextTransition.ReasonCode != "reviewer_results_required" {
		t.Fatalf("bound frozen STATUS = %#v", status)
	}

	_, want, err := reviewtransaction.SnapshotBuilder{Repo: repo}.IntendedUntrackedInventory(context.Background())
	if err != nil {
		t.Fatalf("live inventory: %v", err)
	}
	if want == "" || status.EligibleUntrackedInventory != want {
		t.Fatalf("eligible_untracked_inventory = %q, want live %q", status.EligibleUntrackedInventory, want)
	}
}

func TestExplicitFrozenTerminalStatusRestoresUntrackedScope(t *testing.T) {
	repo, store, record := frozenReviewingStatusFixture(t, reviewtransaction.TargetCurrentChanges, []string{"frozen-untracked.txt"})
	lineage := record.State.LineageID
	snapshot := record.State.InitialSnapshot
	captureFrozenReviewerResults(t, repo, record, len(record.State.SelectedLenses))
	pending, err := store.Load()
	if err != nil {
		t.Fatalf("load approved pending authority: %v", err)
	}
	if pending.State.State != reviewtransaction.StateApproved {
		t.Fatalf("pending state = %q", pending.State.State)
	}

	status := explicitFrozenReviewingStatus(t, repo, lineage)
	if status.TargetIdentity != snapshot.Identity ||
		status.Projection.Kind != reviewtransaction.TargetCurrentChanges ||
		status.Projection.Projection != reviewtransaction.ProjectionWorkspace ||
		!reflect.DeepEqual(status.Projection.IntendedUntracked, snapshot.IntendedUntracked) ||
		status.NextTransition == nil || status.NextTransition.Kind != reviewNextTransitionExecute ||
		status.NextTransition.ReasonCode != "approved_acknowledgement_required" {
		t.Fatalf("terminal frozen STATUS = %#v", status)
	}
	assertApprovedAcknowledgementTransition(t, status.NextTransition.Execute, repo, lineage, snapshot.Identity, pending.Revision)

	writeUndeclaredWorkspaceFile(t, repo, "frozen-untracked.txt", "changed selected bytes\n", 0o644)
	changed := explicitFrozenReviewingStatus(t, repo, lineage)
	live := explicitFrozenReviewingStatus(t, repo, "")
	if changed.TargetIdentity == snapshot.Identity || changed.TargetIdentity != live.TargetIdentity {
		t.Fatalf("changed target = %q, frozen %q, live %q", changed.TargetIdentity, snapshot.Identity, live.TargetIdentity)
	}
	if changed.NextTransition == nil || changed.NextTransition.ReasonCode == "approved_acknowledgement_required" {
		t.Fatalf("changed bytes still offer the acknowledgement: %#v", changed.NextTransition)
	}
}

func TestExplicitFrozenReviewingStatusRejectsPartialSlotsAndStaleStartLineages(t *testing.T) {
	t.Run("partial canonical record entry fails closed", func(t *testing.T) {
		repo, store, record := frozenReviewingStatusFixture(t, reviewtransaction.TargetCurrentChanges, nil)
		captureFrozenReviewerResults(t, repo, record, 1)
		captured, err := store.Load()
		if err != nil {
			t.Fatalf("load captured authority: %v", err)
		}
		if captured.State.CapturePhaseRevision == "" || len(captured.State.AdmittedRoleResults) != 1 {
			t.Fatalf("captured authority = %#v", captured.State)
		}
		captured.State.AdmittedRoleResults[0].ArtifactDigest = ""
		revision, err := reviewtransaction.CompactRevisionForState(captured.State)
		if err != nil {
			t.Fatalf("revision of the damaged state: %v", err)
		}
		captured.Revision = revision
		data, err := json.MarshalIndent(captured, "", "  ")
		if err != nil {
			t.Fatalf("marshal damaged record: %v", err)
		}
		if err := os.WriteFile(store.StatePath(), append(data, '\n'), 0o644); err != nil {
			t.Fatalf("write damaged record: %v", err)
		}
		writeReviewStartCandidate(t, repo, "service-token.ts", "export const token = 'live drift'\n", 0o644)

		status := explicitFrozenReviewingStatus(t, repo, record.State.LineageID)
		if status.Applicability != reviewtransaction.TargetApplicabilityCorrupted ||
			status.NextTransition == nil || status.NextTransition.Kind == reviewNextTransitionCollect {
			t.Fatalf("damaged authority STATUS = %#v", status)
		}
	})

	t.Run("occupied intended-untracked slots close on the final current capture", func(t *testing.T) {
		repo, store, record := frozenReviewingStatusFixture(t, reviewtransaction.TargetCurrentChanges, []string{"frozen-untracked.txt"})
		lineage := record.State.LineageID
		lenses := record.State.SelectedLenses
		capture := func(order int) (*bytes.Buffer, error) {
			lens := lenses[order]
			input := filepath.Join(t.TempDir(), lens+".json")
			writeReviewCLIJSON(t, input, admittedReviewerResultForTest(t, repo, record, lens, order))
			var out bytes.Buffer
			err := RunReviewCaptureResult([]string{
				"--cwd", repo, "--lineage", lineage, "--target", record.State.InitialSnapshot.Identity,
				"--lens", lens, "--order", strconv.Itoa(order), "--input", input,
			}, &out)
			return &out, err
		}
		for order := 0; order < len(lenses)-1; order++ {
			if out, err := capture(order); err != nil {
				t.Fatalf("capture %s: %v\n%s", lenses[order], err, out.String())
			}
		}

		var out bytes.Buffer
		if err := RunReview([]string{"status", "--contract", ReviewIntegrationContractV2, "--agent", "claude-code", "--next-transition", "--cwd", repo, "--lineage", lineage}, &out); err != nil {
			t.Fatalf("bound STATUS: %v\n%s", err, out.String())
		}
		var status ReviewTargetStatusResult
		decodeStrictReviewJSON(t, out.Bytes(), &status)
		if status.Applicability != reviewtransaction.TargetApplicabilityCurrent ||
			status.Authority == nil || status.Authority.LineageID != lineage ||
			status.NextTransition == nil || status.NextTransition.Kind != reviewNextTransitionCollect ||
			status.NextTransition.ReasonCode != "reviewer_results_required" ||
			status.NextTransition.Collect == nil || len(status.NextTransition.Collect.Inputs) != 1 ||
			status.NextTransition.Collect.Inputs[0].CaptureOperation != "review.capture-result" {
			t.Fatalf("STATUS before the final lens = %s", out.String())
		}

		terminal, err := capture(len(lenses) - 1)
		if err != nil {
			t.Fatalf("capture final frozen lens: %v\n%s", err, terminal.String())
		}
		var closure reviewLastEventClosureResult
		decodeStrictReviewJSON(t, terminal.Bytes(), &closure)
		if closure.Operation != "review/capture-result" || closure.LineageID != lineage || closure.State != reviewtransaction.StateApproved {
			t.Fatalf("final capture closure = %#v", closure)
		}
		assertApprovedCompactAuthorityBurned(t, store, lineage)
	})

	t.Run("explicit compact lineage ignores stale v1 and v3 siblings", func(t *testing.T) {
		reviewEnabledHome(t)
		repo := initReviewCLIRepo(t)
		writeReviewStartCandidate(t, repo, "service-token.ts", "export const token = 'frozen'\n", 0o644)
		started := atomicStartV2(t, repo, "frozen-status-atomic")
		store := atomicCompactStartStore(t, repo, started.LineageID)
		record, err := store.Load()
		if err != nil {
			t.Fatalf("load atomic record: %v", err)
		}
		writeAtomicStartCorruptSibling(t, repo, "v1", "stale-v1-sibling")
		writeAtomicStartCorruptSibling(t, repo, "v3", "stale-v3-sibling")
		before := readLegacyAuthorityTree(t, reviewCLIAuthorityRoot(t, repo))
		writeReviewStartCandidate(t, repo, "service-token.ts", "export const token = 'live drift'\n", 0o644)

		status := explicitFrozenReviewingStatus(t, repo, record.State.LineageID)
		if status.Applicability != reviewtransaction.TargetApplicabilityCurrent ||
			status.Authority == nil ||
			status.Authority.LineageID != record.State.LineageID ||
			status.Authority.Revision != record.Revision ||
			status.Authority.State != reviewtransaction.StateReviewing ||
			status.NextTransition == nil || status.NextTransition.Kind != reviewNextTransitionCollect ||
			status.NextTransition.ReasonCode != "reviewer_results_required" {
			t.Fatalf("bound STATUS beside stale siblings = %#v", status)
		}
		if after := readLegacyAuthorityTree(t, reviewCLIAuthorityRoot(t, repo)); !reflect.DeepEqual(after, before) {
			t.Fatal("STATUS changed the authority tree")
		}
		reloaded, err := store.Load()
		if err != nil {
			t.Fatalf("reload atomic record: %v", err)
		}
		if !reflect.DeepEqual(reloaded, record) {
			t.Fatal("STATUS changed the atomic record")
		}
	})
}

func TestExplicitFrozenReviewingBaseDiffStatusResumesAfterCommittedDrift(t *testing.T) {
	reviewEnabledHome(t)
	repo, _, record := frozenReviewingStatusFixture(t, reviewtransaction.TargetBaseDiff, nil)
	lineage := record.State.LineageID
	base := strings.TrimSpace(runReviewCLIGit(t, repo, "rev-parse", "HEAD~1"))
	writeReviewStartCandidate(t, repo, "service-token.ts", "export const token = 'committed drift'\n", 0o644)
	runReviewCLIGit(t, repo, "commit", "-qam", "correction committed before its plan")

	var out bytes.Buffer
	if err := RunReview([]string{"status", "--contract", ReviewIntegrationContractV2, "--next-transition", "--cwd", repo, "--lineage", lineage, "--base-ref", base, "--committed-only"}, &out); err != nil {
		t.Fatalf("bound committed-only STATUS: %v\n%s", err, out.String())
	}
	var status ReviewTargetStatusResult
	decodeStrictReviewJSON(t, out.Bytes(), &status)
	if err := status.Validate(); err != nil {
		t.Fatalf("STATUS invalid: %v", err)
	}
	if status.Applicability != reviewtransaction.TargetApplicabilityCurrent ||
		status.Authority == nil || status.Authority.LineageID != lineage ||
		status.TargetIdentity != record.State.InitialSnapshot.Identity ||
		status.NextTransition == nil || status.NextTransition.Kind != reviewNextTransitionCollect ||
		status.NextTransition.ReasonCode != "reviewer_results_required" {
		t.Fatalf("committed drift STATUS = %s", out.String())
	}
}
