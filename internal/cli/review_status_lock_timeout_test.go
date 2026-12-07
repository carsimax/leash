package cli

import (
	"bytes"
	"context"
	"testing"
	"time"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// k23HeldMaintenanceStatus starts a reviewing lineage, takes the exclusive
// maintenance lock for the rest of the test and returns the repository and
// the STATUS arguments bound to that lineage. It also arranges for the facade
// operation budget to be restored.
func k23HeldMaintenanceStatus(t *testing.T) (string, []string) {
	t.Helper()
	repo := initReviewCLIRepo(t)
	started := startFacadeReview(t, repo)

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	lock, err := reviewtransaction.AcquireReviewMaintenanceExclusive(ctx, repo)
	if err != nil {
		t.Fatalf("acquire exclusive maintenance lock: %v", err)
	}
	t.Cleanup(func() { _ = lock.Release() })

	original := reviewFacadeOperationTimeout
	t.Cleanup(func() { reviewFacadeOperationTimeout = original })

	return repo, []string{"status", "--contract", ReviewIntegrationContractV2, "--cwd", repo, "--lineage", started.LineageID}
}

// k23RunHeldStatus runs STATUS with the given budget, requires a failure and
// returns the raw envelope and its decoded form.
func k23RunHeldStatus(t *testing.T, budget time.Duration, args []string, refusal string) ([]byte, ReviewIntegrationFailure) {
	t.Helper()
	reviewFacadeOperationTimeout = budget
	var stdout bytes.Buffer
	if err := RunReview(args, &stdout); err == nil {
		t.Fatal(refusal)
	}
	return stdout.Bytes(), decodeReviewIntegrationFailure(t, stdout.Bytes())
}

func TestNegotiatedStatusUsesRealMaintenanceLockTruth(t *testing.T) {
	repo, args := k23HeldMaintenanceStatus(t)

	payload, failure := k23RunHeldStatus(t, 3*time.Second, args, "STATUS succeeded while exclusive maintenance held")
	if failure.Code != "authority_lock_timeout" || failure.MutationOutcome != ReviewMutationNotStarted ||
		!failure.RetrySafe || failure.NextAction != "retry_with_bounded_backoff" {
		t.Fatalf("real STATUS lock timeout = %#v", failure)
	}
	if bytes.Contains(payload, []byte(repo)) {
		t.Fatalf("lock timeout envelope names the repository: %s", payload)
	}
	assertNoPrivateReviewOperationFields(t, payload)

	payload, failure = k23RunHeldStatus(t, 50*time.Millisecond, args, "STATUS succeeded while exclusive maintenance held")
	if failure.Code != "operation_timeout" || failure.MutationOutcome != ReviewMutationNotStarted ||
		!failure.RetrySafe || failure.NextAction != "retry" {
		t.Fatalf("STATUS caller deadline = %#v", failure)
	}
	if bytes.Contains(payload, []byte(repo)) {
		t.Fatalf("deadline envelope names the repository: %s", payload)
	}
	assertNoPrivateReviewOperationFields(t, payload)
}

func TestNegotiatedStatusDeadlineRetryTruthUnderMaintenanceLock(t *testing.T) {
	_, base := k23HeldMaintenanceStatus(t)

	rows := []struct {
		name      string
		extra     []string
		code      string
		retrySafe bool
		next      string
	}{
		{"plain", nil, "operation_timeout", true, "retry"},
		{"gate", []string{"--gate", "pre-commit"}, "operation_timeout", true, "retry"},
		{"action eligibility", []string{"--action-eligibility"}, "operation_timeout", true, "retry"},
		{"next transition", []string{"--next-transition"}, "operation_timeout", true, "retry"},
		{"phase timings", []string{"--phase-timings"}, "operation_timeout", true, "retry"},
		{"escalate and lenses", []string{"--next-transition", "--escalate-item", "2", "--escalate-reason", "weakens a permission check", "--lenses", "risk", "--lenses-reason", "touches authority"}, "operation_timeout", true, "retry"},
		{"repair actor", []string{"--repair-actor", "maintainer"}, "operation_timeout", false, "stop"},
		{"repair reason", []string{"--repair-reason", "fix"}, "operation_timeout", false, "stop"},
		{"repair authorization", []string{"--repair-authorization", "token"}, "operation_timeout", false, "stop"},
		{"recovery successor lineage", []string{"--recovery-successor-lineage", "successor"}, "operation_timeout", false, "stop"},
		{"recovery reason", []string{"--recovery-reason", "fix"}, "operation_timeout", false, "stop"},
		{"recovery actor", []string{"--recovery-actor", "maintainer"}, "operation_timeout", false, "stop"},
		{"recovery authorization", []string{"--recovery-authorization", "token"}, "operation_timeout", false, "stop"},
		{"single dash equals", []string{"-repair-actor=maintainer"}, "operation_timeout", false, "stop"},
		{"empty repair value", []string{"--repair-reason="}, "operation_timeout", false, "stop"},
		{"empty recovery value", []string{"--recovery-successor-lineage="}, "operation_timeout", false, "stop"},
		{"repository context", []string{"--repository-context", "context"}, "operation_timeout", false, "stop"},
		{"positional authorization", []string{"positional", "--repair-authorization", "x"}, "invalid_request", true, "correct_request"},
		{"after terminator", []string{"--", "--recovery-authorization", "x"}, "invalid_request", true, "correct_request"},
		{"bool value consumed as positional", []string{"--committed-only", "true", "--repair-authorization", "x"}, "invalid_request", true, "correct_request"},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			args := append(append([]string(nil), base...), row.extra...)
			_, failure := k23RunHeldStatus(t, 50*time.Millisecond, args, "STATUS succeeded while exclusive maintenance held")
			phase := "pre_native"
			if row.code == "invalid_request" {
				phase = "preflight"
			}
			if failure.Operation != "review.status" || failure.Code != row.code || failure.Phase != phase ||
				failure.MutationOutcome != ReviewMutationNotStarted || failure.RetrySafe != row.retrySafe ||
				failure.NextAction != row.next {
				t.Fatalf("STATUS deadline failure = %#v", failure)
			}
			if row.code != "operation_timeout" && failure.NextAction == "retry" {
				t.Fatalf("deceptive authorization form classified as a retryable timeout: %#v", failure)
			}
			if err := failure.Validate(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
