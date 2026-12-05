package verify_test

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/verify"
)

type contextKey struct{}

func TestContractConstantValues(t *testing.T) {
	tests := []struct{ got, want string }{
		{string(verify.CheckStatusPassed), "passed"},
		{string(verify.CheckStatusFailed), "failed"},
		{string(verify.CheckStatusSkipped), "skipped"},
		{string(verify.CheckStatusWarning), "warning"},
		{verify.ReadyMessage, "You're ready. Start building."},
		{verify.VerificationIssuesMessage, "Installation completed with verification issues."},
	}
	for _, tt := range tests {
		if tt.got != tt.want {
			t.Errorf("constant = %q, want %q", tt.got, tt.want)
		}
	}
}

func TestContractRunChecksOutcomes(t *testing.T) {
	boom := errors.New("boom")
	ok := func(context.Context) error { return nil }
	bad := func(context.Context) error { return boom }

	got := verify.RunChecks(context.Background(), []verify.Check{
		{ID: "pass", Description: "d1", Run: ok},
		{ID: "soft-pass", Run: ok, Soft: true, NoRollback: true},
		{ID: "fail", Description: "d3", Run: bad},
		{ID: "soft-fail", Run: bad, Soft: true},
		{ID: "nil", Description: "d5"},
		{ID: "soft-nil", Soft: true, NoRollback: true},
		{ID: "empty-error", Run: func(context.Context) error { return errors.New("") }},
		{},
	})
	want := []verify.CheckResult{
		{ID: "pass", Description: "d1", Status: verify.CheckStatusPassed},
		{ID: "soft-pass", Status: verify.CheckStatusPassed, NoRollback: true},
		{ID: "fail", Description: "d3", Status: verify.CheckStatusFailed, Error: "boom"},
		{ID: "soft-fail", Status: verify.CheckStatusWarning, Error: "boom"},
		{ID: "nil", Description: "d5", Status: verify.CheckStatusSkipped, Error: "check not implemented"},
		{ID: "soft-nil", Status: verify.CheckStatusSkipped, Error: "check not implemented", NoRollback: true},
		{ID: "empty-error", Status: verify.CheckStatusFailed},
		{Status: verify.CheckStatusSkipped, Error: "check not implemented"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("results =\n%#v\nwant\n%#v", got, want)
	}
}

func TestContractRunChecksEmptyIsNonNil(t *testing.T) {
	for _, checks := range [][]verify.Check{nil, {}} {
		if got := verify.RunChecks(context.Background(), checks); got == nil || len(got) != 0 {
			t.Fatalf("results = %#v, want non-nil empty", got)
		}
	}
}

func TestContractRunChecksRunsEveryCheckInOrderWithCallerContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.WithValue(context.Background(), contextKey{}, "marker"))
	cancel() // a cancelled context does not stop the run; checks decide for themselves

	var calls []string
	record := func(id string, err error) verify.Check {
		return verify.Check{ID: id, Run: func(got context.Context) error {
			if got != ctx || got.Value(contextKey{}) != "marker" {
				t.Errorf("check %s received a different context", id)
			}
			calls = append(calls, id)
			return err
		}}
	}
	results := verify.RunChecks(ctx, []verify.Check{record("b", errors.New("x")), record("a", nil), record("b", nil)})

	if want := []string{"b", "a", "b"}; !reflect.DeepEqual(calls, want) {
		t.Fatalf("calls = %v, want %v (a failure does not stop later checks)", calls, want)
	}
	if len(results) != 3 || results[0].Status != verify.CheckStatusFailed || results[2].Status != verify.CheckStatusPassed {
		t.Fatalf("results = %#v", results)
	}
}

func TestContractBuildReportCounts(t *testing.T) {
	results := []verify.CheckResult{
		{ID: "p1", Status: verify.CheckStatusPassed},
		{ID: "p2", Status: verify.CheckStatusPassed},
		{ID: "w", Status: verify.CheckStatusWarning, Error: "soft"},
		{ID: "s", Status: verify.CheckStatusSkipped},
		{ID: "odd", Status: verify.CheckStatus("mystery")},
		{ID: "blank"},
	}
	report := verify.BuildReport(results)
	want := verify.Report{
		Checks:    results,
		Passed:    2,
		Warnings:  1,
		Skipped:   1,
		Ready:     true,
		FinalNote: "You're ready. Start building.",
	}
	if !reflect.DeepEqual(report, want) {
		t.Fatalf("report = %#v, want %#v", report, want)
	}

	// The report owns its copy of the results.
	results[0].ID = "changed"
	if report.Checks[0].ID != "p1" {
		t.Fatalf("report shares storage with the input slice")
	}
}

func TestContractBuildReportFailureAndRollback(t *testing.T) {
	tests := []struct {
		name         string
		results      []verify.CheckResult
		wantFailed   int
		wantReady    bool
		wantRollback bool
		wantNote     string
	}{
		{"no results", nil, 0, true, false, verify.ReadyMessage},
		{"warning with rollback-eligible flag does not fail", []verify.CheckResult{{Status: verify.CheckStatusWarning}}, 0, true, false, verify.ReadyMessage},
		{"failed", []verify.CheckResult{{Status: verify.CheckStatusFailed}}, 1, false, true, verify.VerificationIssuesMessage},
		{"failed but exempt", []verify.CheckResult{{Status: verify.CheckStatusFailed, NoRollback: true}}, 1, false, false, verify.VerificationIssuesMessage},
		{"one exempt and one not", []verify.CheckResult{{Status: verify.CheckStatusFailed, NoRollback: true}, {Status: verify.CheckStatusFailed}}, 2, false, true, verify.VerificationIssuesMessage},
		{"skipped without exemption", []verify.CheckResult{{Status: verify.CheckStatusSkipped}}, 0, true, false, verify.ReadyMessage},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			report := verify.BuildReport(tt.results)
			if report.Failed != tt.wantFailed || report.Ready != tt.wantReady || report.RollbackRequired != tt.wantRollback || report.FinalNote != tt.wantNote {
				t.Fatalf("report = %#v", report)
			}
		})
	}
	if got := verify.BuildReport(nil).Checks; got != nil {
		t.Fatalf("Checks = %#v, want nil for no results", got)
	}
}

func TestContractRenderReportExactOutput(t *testing.T) {
	tests := []struct {
		name   string
		report verify.Report
		want   string
	}{
		{
			name:   "zero report",
			report: verify.Report{},
			want:   "Verification checks: 0 passed, 0 failed, 0 warnings, 0 skipped\n\n",
		},
		{
			name: "every status and optional part",
			report: verify.BuildReport([]verify.CheckResult{
				{ID: "a", Description: "first", Status: verify.CheckStatusPassed},
				{ID: "b", Description: "second", Status: verify.CheckStatusFailed, Error: "boom"},
				{ID: "c", Status: verify.CheckStatusWarning, Error: "careful"},
				{ID: "d", Status: verify.CheckStatusSkipped},
				{ID: "e", Description: "unknown status", Status: verify.CheckStatus("mystery")},
				{},
			}),
			want: "Verification checks: 1 passed, 1 failed, 1 warnings, 1 skipped\n" +
				"[ok] a - first\n" +
				"[!!] b - second (boom)\n" +
				"[??] c (careful)\n" +
				"[--] d\n" +
				"[ ] e - unknown status\n" +
				"[ ] \n" +
				"Installation completed with verification issues.\n",
		},
		{
			name: "header uses the stored counters, not the check list",
			report: verify.Report{
				Checks: []verify.CheckResult{{ID: "only", Status: verify.CheckStatusPassed}},
				Passed: 7, Failed: 8, Warnings: 9, Skipped: 10,
				FinalNote: "custom note",
			},
			want: "Verification checks: 7 passed, 8 failed, 9 warnings, 10 skipped\n[ok] only\ncustom note\n",
		},
		{
			name:   "note that already ends with a newline is not given another",
			report: verify.Report{FinalNote: "line one\nline two\n"},
			want:   "Verification checks: 0 passed, 0 failed, 0 warnings, 0 skipped\nline one\nline two\n",
		},
		{
			name:   "ready report",
			report: verify.BuildReport(nil),
			want:   "Verification checks: 0 passed, 0 failed, 0 warnings, 0 skipped\nYou're ready. Start building.\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := verify.RenderReport(tt.report); got != tt.want {
				t.Fatalf("rendered =\n%q\nwant\n%q", got, tt.want)
			}
		})
	}
}

func TestContractReadyMessageForCommands(t *testing.T) {
	tests := []struct {
		commands []string
		want     string
	}{
		{nil, "You're ready. Start building."},
		{[]string{}, "You're ready. Start building."},
		{[]string{"claude"}, "You're ready. Run `claude` and start building."},
		{[]string{"a", "b"}, "You're ready. Run `a` or `b` and start building."},
		{[]string{"a", "b", "c"}, "You're ready. Run `a`, `b` or `c` and start building."},
		{[]string{"d", "c", "b", "a"}, "You're ready. Run `d`, `c`, `b` or `a` and start building."},
		{[]string{"a", "a"}, "You're ready. Run `a` or `a` and start building."},
		{[]string{""}, "You're ready. Run `` and start building."},
		{[]string{" x y "}, "You're ready. Run ` x y ` and start building."},
	}
	for _, tt := range tests {
		if got := verify.ReadyMessageForCommands(tt.commands); got != tt.want {
			t.Errorf("ReadyMessageForCommands(%q) = %q, want %q", tt.commands, got, tt.want)
		}
	}

	input := []string{"a", "b"}
	verify.ReadyMessageForCommands(input)
	if !reflect.DeepEqual(input, []string{"a", "b"}) {
		t.Fatalf("input changed: %v", input)
	}
}

func TestContractVerificationIssuesMessageForCommand(t *testing.T) {
	const generic = "Installation completed with verification issues."
	tests := []struct {
		command string
		want    string
	}{
		{"", generic},
		{"   ", generic},
		{"\t\n", generic},
		{"lsh sync", generic + " Run `lsh sync` to retry the failed checks."},
		{"  lsh sync ", generic + " Run `  lsh sync ` to retry the failed checks."},
		{"100%", generic + " Run `100%` to retry the failed checks."},
	}
	for _, tt := range tests {
		if got := verify.VerificationIssuesMessageForCommand(tt.command); got != tt.want {
			t.Errorf("VerificationIssuesMessageForCommand(%q) = %q, want %q", tt.command, got, tt.want)
		}
	}
}
