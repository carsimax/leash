package cli

import (
	"bytes"
	"context"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// k24StatusPhasePrefixes are the four STATUS phases as the timing line prints
// them.
var k24StatusPhasePrefixes = []string{
	"repository_identity_resolution=",
	"snapshot_construction=",
	"implicit_base_range_derivation=",
	"predecessor_consumption_ancestry=",
}

// k24CapturePhaseTimings points the timing writer at a buffer for the test.
func k24CapturePhaseTimings(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buffer bytes.Buffer
	saved := reviewStatusPhaseTimingsWriter
	reviewStatusPhaseTimingsWriter = &buffer
	t.Cleanup(func() { reviewStatusPhaseTimingsWriter = saved })
	return &buffer
}

func TestReviewStatusPhaseTimingsEnabledDetection(t *testing.T) {
	cases := []struct {
		args []string
		env  string
		want bool
	}{
		{nil, "", false},
		{[]string{"--phase-timings"}, "", true},
		{[]string{"--phase-timings=true"}, "", true},
		{[]string{"--phase-timings=false"}, "", false},
		{nil, "1", true},
		{nil, "true", true},
		{nil, "0", false},
		{[]string{"--phase-timings=false", "--phase-timings"}, "", true},
		{[]string{"--phase-timings", "--phase-timings=false"}, "", false},
		{[]string{"--phase-timings=false"}, "true", false},
		{[]string{"--phase-timings", "--", "--phase-timings=false"}, "", true},
		{[]string{"--phase-timings=false", "--", "--phase-timings"}, "", false},
	}
	for _, tc := range cases {
		t.Setenv(reviewStatusPhaseTimingsEnvVar, tc.env)
		if got := reviewStatusPhaseTimingsEnabled(tc.args); got != tc.want {
			t.Errorf("args=%v env=%q got %v, want %v", tc.args, tc.env, got, tc.want)
		}
	}
}

func TestRunReviewStatusPhaseTimingsOptInAndSilence(t *testing.T) {
	repo := initReviewCLIRepo(t)
	timings := k24CapturePhaseTimings(t)
	// An ambient value in the developer shell would otherwise turn the
	// default row on.
	t.Setenv("LSH_STATUS_PHASE_TIMINGS", "")

	cases := []struct {
		extra []string
		want  bool
	}{
		{nil, false},
		{[]string{"--phase-timings", "--phase-timings=false"}, false},
		{[]string{"--phase-timings=false", "--phase-timings"}, true},
		{[]string{"--phase-timings"}, true},
	}
	var stdout bytes.Buffer
	for _, tc := range cases {
		stdout.Reset()
		timings.Reset()
		args := append([]string{"status", "--contract", ReviewIntegrationContractV2, "--cwd", repo}, tc.extra...)
		if err := RunReview(args, &stdout); err != nil {
			t.Fatalf("RunReview status: %v", err)
		}
		if !tc.want {
			if timings.Len() != 0 {
				t.Fatalf("expected silent stderr for %v, got %q", args, timings.String())
			}
			continue
		}
		for _, prefix := range k24StatusPhasePrefixes {
			if !strings.Contains(timings.String(), prefix) {
				t.Errorf("missing phase %q in %s", prefix, timings.String())
			}
		}
	}
}

func TestRunReviewStatusTimeoutIncludesPhaseTimingsInCause(t *testing.T) {
	timings := k24CapturePhaseTimings(t)

	savedTimeout := reviewFacadeOperationTimeout
	reviewFacadeOperationTimeout = 25 * time.Millisecond
	t.Cleanup(func() { reviewFacadeOperationTimeout = savedTimeout })

	savedRunner := reviewFacadeCommandRunner
	reviewFacadeCommandRunner = func(ctx context.Context, _ []string, _ io.Writer) error {
		end := reviewtransaction.StartStatusPhase(ctx, reviewtransaction.StatusPhasePredecessorConsumptionAncestry)
		defer end()
		<-ctx.Done()
		return ctx.Err()
	}
	t.Cleanup(func() { reviewFacadeCommandRunner = savedRunner })

	var stdout bytes.Buffer
	if err := RunReview([]string{"status", "--contract", ReviewIntegrationContractV2, "--phase-timings"}, &stdout); err == nil {
		t.Fatal("expected timeout error")
	}
	failure := decodeReviewIntegrationFailure(t, stdout.Bytes())
	if failure.Code != "operation_timeout" || failure.Phase != "pre_native" ||
		!strings.Contains(failure.Cause, "predecessor_consumption_ancestry=") ||
		!strings.Contains(timings.String(), "status_phase_timings:") {
		t.Fatalf("unexpected failure: %+v", failure)
	}
	for _, marker := range []string{
		"repository_identity_resolution=[not measured]",
		"snapshot_construction=[not measured]",
		"implicit_base_range_derivation=[not measured]",
	} {
		if !strings.Contains(failure.Cause, marker) || !strings.Contains(timings.String(), marker) {
			t.Fatalf("expected unmeasured marker %q in cause/stderr", marker)
		}
	}
}
