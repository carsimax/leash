package cli

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

func TestReviewGateActionScopeChangedRequiresExplicitMaintainerAction(t *testing.T) {
	for _, tt := range []struct {
		result reviewtransaction.GateResult
		want   string
	}{
		{reviewtransaction.GateAllow, "continue"},
		{reviewtransaction.GateScopeChanged, "explicit-maintainer-action"},
		{reviewtransaction.GateInvalidated, "explicit-maintainer-action"},
		// organic-dx Phase 3b task 3b.3: STATUS already re-derives escalated
		// recovery eligibility (accounting-only, changed-target, or
		// final-verification-retry), so the gate denial now names
		// review.status instead of a bare stop that told the caller nothing
		// it did not already know.
		{reviewtransaction.GateEscalated, "review.status"},
	} {
		t.Run(string(tt.result), func(t *testing.T) {
			result := ReviewValidateResult{Result: tt.result, Allowed: tt.result == reviewtransaction.GateAllow, Action: reviewGateAction(tt.result)}
			payload, err := json.Marshal(result)
			if err != nil {
				t.Fatal(err)
			}
			if result.Action != tt.want || result.Allowed != (tt.result == reviewtransaction.GateAllow) || strings.Contains(string(payload), "create-new-lineage") {
				t.Fatalf("gate result = %s", payload)
			}
		})
	}
}

func assertReviewGateResult(t *testing.T, payload []byte, want reviewtransaction.GateResult) {
	t.Helper()
	var result ReviewValidateResult
	if err := json.Unmarshal(payload, &result); err != nil {
		t.Fatal(err)
	}
	if result.Result != want || result.Allowed != (want == reviewtransaction.GateAllow) {
		t.Fatalf("review gate result = %#v, want %q", result, want)
	}
}

// reviewCLIAuthorityRoot and writeReconcileCLIRecord used to live in
// review_reconcile_test.go, retired in Wave 7 S3a along with the CLI verb it
// tested — both helpers are shared, reused across review_repair_test.go,
// review_abandon_test.go, review_partial_capture_deadend_test.go,
// review_incident_recapture_test.go, review_inspect_authority_test.go,
// review_reconcile_batch_test.go, and review_repair_transition_test.go
// (confirmed by grep before the retiring commit), so they moved here rather
// than dying with their original home.
