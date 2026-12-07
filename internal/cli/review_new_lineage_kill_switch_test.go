package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// This file is coverage closure for spec rdd-new-lineage-activation ->
// "Kill-Switch-Off Is Structurally Unfailable and Creates Nothing" -> "Kill
// switch off produces no side effect". The facade is exercised at its five observed gate call sites. No production
// behavior changes here — this is a new test only.

// TestNewLineageKillSwitchOffProducesZeroSideEffectsAcrossEntrySurfaces
// drives every new-lineage-adjacent read surface — all five `review
// validate` gates  — with the
// kill switch off, twice against the identical fixture (same-fixture
// double-eval), and proves the entire
// .git/lsh subtree is byte-identical before and after each pass.
func TestNewLineageKillSwitchOffProducesZeroSideEffectsAcrossEntrySurfaces(t *testing.T) {
	reviewModeHome(t)
	repo := initReviewCLIRepo(t)
	if err := os.WriteFile(filepath.Join(repo, "tracked.txt"), []byte("kill-switch-off fixture\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runReviewCLIGit(t, repo, "add", "tracked.txt")
	disableReviewForClone(t, repo)

	authorityRoot := filepath.Join(repo, ".git", "lsh")
	runFullPass := func(pass string) {
		before := snapshotAuthorityTree(t, authorityRoot)
		for _, gate := range []reviewtransaction.GateKind{
			reviewtransaction.GatePostApply, reviewtransaction.GatePreCommit, reviewtransaction.GatePrePush,
			reviewtransaction.GatePrePR, reviewtransaction.GateRelease,
		} {
			// No explicit --lineage: the ordinary hook-invoked shape every
			// one of the "observed call sites" the spec scenario names
			// actually uses (an explicit --lineage is a maintainer
			// diagnostic override with its own, unrelated raw-error
			// behavior for an unknown id, proven identical whether the kill
			// switch is on or off — not part of this scenario).
			var output bytes.Buffer
			if err := RunReviewFacadeValidate([]string{"--cwd", repo, "--gate", string(gate)}, &output); err != nil {
				t.Fatalf("%s: gate %q produced an error while the kill switch is off: %v\n%s", pass, gate, err, output.String())
			}
			var result ReviewValidateResult
			decodeStrictReviewJSON(t, output.Bytes(), &result)
			if result.Delivery != reviewtransaction.RDDDeliveryDisabledUnmanaged {
				t.Fatalf("%s: gate %q delivery = %q, want %q\n%s", pass, gate, result.Delivery, reviewtransaction.RDDDeliveryDisabledUnmanaged, output.String())
			}
			if result.Allowed || result.Result == reviewtransaction.GateAllow {
				t.Fatalf("%s: gate %q fabricated an approval while disabled: %#v", pass, gate, result)
			}
		}

		after := snapshotAuthorityTree(t, authorityRoot)
		if before != after {
			t.Fatalf("%s: .git/lsh changed while the kill switch was off:\nbefore:\n%s\nafter:\n%s", pass, before, after)
		}
	}

	runFullPass("first pass")
	runFullPass("second pass (same fixture, double-eval)")
}
