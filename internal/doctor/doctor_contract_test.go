package doctor_test

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/doctor"
)

type contextKey struct{}

func TestContractConstantValues(t *testing.T) {
	tests := []struct{ got, want string }{
		{string(doctor.CheckStateJSON), "state:json"},
		{string(doctor.CheckInstalledAssetVersion), "installed:asset_version"},
		{string(doctor.CheckEngramReachable), "engram:reachable"},
		{string(doctor.CheckDiskSpace), "disk:space"},

		{string(doctor.StatusPass), "pass"},
		{string(doctor.StatusWarn), "warn"},
		{string(doctor.StatusFail), "fail"},

		{string(doctor.RemedyInstallTool), "install-tool"},
		{string(doctor.RemedyRemoveDuplicates), "remove-duplicate-tools"},
		{string(doctor.RemedyInstall), "install"},
		{string(doctor.RemedyRepairState), "repair-state"},
		{string(doctor.RemedyInspectStateAccess), "inspect-state-access"},
		{string(doctor.RemedySync), "sync"},
		{string(doctor.RemedyStartEngram), "start-engram"},
		{string(doctor.RemedyInspectEngram), "inspect-engram"},
		{string(doctor.RemedyFreeDiskSpace), "free-disk-space"},

		{string(doctor.RemedyCategoryInstall), "install"},
		{string(doctor.RemedyCategoryConfiguration), "configuration"},
		{string(doctor.RemedyCategoryEnvironment), "environment"},
		{string(doctor.RemedyCategoryService), "service"},
		{string(doctor.RemedyCategoryStorage), "storage"},

		{string(doctor.ActionAutomatic), "automatic"},
		{string(doctor.ActionConfirmation), "confirmation"},
		{string(doctor.ActionManualOnly), "manual-only"},

		{string(doctor.PlatformWindows), "windows"},
		{string(doctor.PlatformMacOS), "macos"},
		{string(doctor.PlatformLinux), "linux"},
		{string(doctor.PlatformWSL), "wsl"},
	}
	for _, tt := range tests {
		if tt.got != tt.want {
			t.Errorf("constant = %q, want %q", tt.got, tt.want)
		}
	}
}

func TestContractToolCheckIDIsAPlainPrefix(t *testing.T) {
	tests := []struct {
		tool string
		want doctor.CheckID
	}{
		{"", "tool:"},
		{"git", "tool:git"},
		{"Claude Code", "tool:Claude Code"},
		{" padded ", "tool: padded "},
		{"tool:x", "tool:tool:x"},
		{"/usr/bin/go", "tool:/usr/bin/go"},
	}
	for _, tt := range tests {
		if got := doctor.ToolCheckID(tt.tool); got != tt.want {
			t.Errorf("ToolCheckID(%q) = %q, want %q", tt.tool, got, tt.want)
		}
	}
}

func TestContractNewRemedyFullClassification(t *testing.T) {
	allPlatforms := []doctor.Platform{doctor.PlatformWindows, doctor.PlatformMacOS, doctor.PlatformLinux, doctor.PlatformWSL}
	tests := []struct {
		id       doctor.RemedyID
		category doctor.RemedyCategory
		mode     doctor.ActionMode
		eligible bool
		reason   string
	}{
		{doctor.RemedyInstallTool, doctor.RemedyCategoryInstall, doctor.ActionManualOnly, false, "no bounded managed install was identified"},
		{doctor.RemedyInstall, doctor.RemedyCategoryInstall, doctor.ActionManualOnly, false, "no bounded managed install was identified"},
		{doctor.RemedyRemoveDuplicates, doctor.RemedyCategoryEnvironment, doctor.ActionManualOnly, false, "binary ownership is unknown"},
		{doctor.RemedyRepairState, doctor.RemedyCategoryConfiguration, doctor.ActionManualOnly, false, "no safe recovery source was identified"},
		{doctor.RemedyInspectStateAccess, doctor.RemedyCategoryConfiguration, doctor.ActionManualOnly, false, "file access and ownership require manual inspection"},
		{doctor.RemedySync, doctor.RemedyCategoryConfiguration, doctor.ActionConfirmation, true, "requires managed state and existing sync safeguards"},
		{doctor.RemedyStartEngram, doctor.RemedyCategoryService, doctor.ActionManualOnly, false, "external process and log ownership is unknown"},
		{doctor.RemedyInspectEngram, doctor.RemedyCategoryService, doctor.ActionManualOnly, false, "external process and log ownership is unknown"},
		{doctor.RemedyFreeDiskSpace, doctor.RemedyCategoryStorage, doctor.ActionManualOnly, false, "disk cleanup is user-owned"},
		{doctor.RemedyID("made-up"), "", doctor.ActionManualOnly, false, "remedy is not allowlisted"},
		{doctor.RemedyID(""), "", doctor.ActionManualOnly, false, "remedy is not allowlisted"},
		{doctor.RemedyID("SYNC"), "", doctor.ActionManualOnly, false, "remedy is not allowlisted"},
	}
	for _, tt := range tests {
		t.Run(string(tt.id), func(t *testing.T) {
			got := doctor.NewRemedy(tt.id, "what to do")
			want := &doctor.Remedy{
				ID:                 tt.id,
				Description:        "what to do",
				Category:           tt.category,
				ActionMode:         tt.mode,
				Eligible:           tt.eligible,
				EligibilityReason:  tt.reason,
				SupportedPlatforms: allPlatforms,
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("NewRemedy = %#v, want %#v", got, want)
			}
		})
	}
}

func TestContractNewRemedyKeepsDescriptionVerbatim(t *testing.T) {
	for _, description := range []string{"", "  spaced  ", "line one\nline two", "Run 'lsh sync' — 100% safe"} {
		if got := doctor.NewRemedy(doctor.RemedySync, description).Description; got != description {
			t.Errorf("Description = %q, want %q", got, description)
		}
	}
}

func TestContractNewRemedyReturnsIndependentValues(t *testing.T) {
	first := doctor.NewRemedy(doctor.RemedySync, "one")
	second := doctor.NewRemedy(doctor.RemedySync, "two")
	if first == second {
		t.Fatalf("NewRemedy returned the same pointer twice")
	}
	first.SupportedPlatforms[0] = "changed"
	first.Eligible = false
	if second.SupportedPlatforms[0] != doctor.PlatformWindows || !second.Eligible {
		t.Fatalf("remedies share state: %#v", second)
	}
	if third := doctor.NewRemedy(doctor.RemedySync, "three"); third.SupportedPlatforms[0] != doctor.PlatformWindows {
		t.Fatalf("a caller's change leaked into a later remedy: %#v", third)
	}
}

func TestContractRunnerReturnsResultsVerbatimExceptName(t *testing.T) {
	remedy := doctor.NewRemedy(doctor.RemedyFreeDiskSpace, "free space")
	checks := []doctor.Check{
		{ID: "one", Run: func(context.Context) doctor.Result {
			return doctor.Result{Name: "ignored", Status: doctor.StatusFail, Detail: "low disk", Remedy: remedy}
		}},
		{ID: "two", Run: func(context.Context) doctor.Result { return doctor.Result{} }},
		{ID: "", Run: func(context.Context) doctor.Result {
			return doctor.Result{Name: "kept-out", Status: doctor.Status("custom"), Detail: "free text"}
		}},
		{ID: "one", Run: func(context.Context) doctor.Result { return doctor.Result{Status: doctor.StatusPass} }},
	}
	report := (doctor.Runner{Checks: checks}).Run(context.Background())
	want := []doctor.Result{
		{Name: "one", Status: doctor.StatusFail, Detail: "low disk", Remedy: remedy},
		{Name: "two"},
		{Name: "", Status: "custom", Detail: "free text"},
		{Name: "one", Status: doctor.StatusPass},
	}
	if !reflect.DeepEqual(report.Checks, want) {
		t.Fatalf("checks = %#v, want %#v", report.Checks, want)
	}
	if report.Checks[0].Remedy != remedy {
		t.Fatalf("the remedy pointer must be passed through unchanged")
	}
}

func TestContractRunnerEmptyReport(t *testing.T) {
	for name, runner := range map[string]doctor.Runner{"nil": {}, "empty": {Checks: []doctor.Check{}}} {
		got := runner.Run(context.Background()).Checks
		if got == nil || len(got) != 0 {
			t.Errorf("%s checks: report = %#v, want non-nil empty", name, got)
		}
	}
}

func TestContractRunnerPanicIsolation(t *testing.T) {
	leftover := doctor.NewRemedy(doctor.RemedySync, "must not survive a panic")
	failure := doctor.Result{Status: doctor.StatusFail, Detail: "check failed unexpectedly"}
	tests := []struct {
		name string
		run  func(context.Context) doctor.Result
	}{
		{"string panic", func(context.Context) doctor.Result { panic("secret") }},
		{"error panic", func(context.Context) doctor.Result { panic(errors.New("secret")) }},
		{"runtime panic", func(context.Context) doctor.Result {
			var m map[string]int
			m["x"] = 1
			return doctor.Result{Status: doctor.StatusPass, Remedy: leftover}
		}},
		{"missing run function", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ran := false
			report := (doctor.Runner{Checks: []doctor.Check{
				{ID: "broken", Run: tt.run},
				{ID: "after", Run: func(context.Context) doctor.Result { ran = true; return doctor.Result{Status: doctor.StatusPass} }},
			}}).Run(context.Background())

			wantBroken := failure
			wantBroken.Name = "broken"
			want := []doctor.Result{wantBroken, {Name: "after", Status: doctor.StatusPass}}
			if !reflect.DeepEqual(report.Checks, want) {
				t.Fatalf("checks = %#v, want %#v", report.Checks, want)
			}
			if !ran {
				t.Fatalf("the check after the broken one did not run")
			}
		})
	}
}

func TestContractRunnerPassesCallerContextAndRunsEachCheckOnce(t *testing.T) {
	ctx, cancel := context.WithCancel(context.WithValue(context.Background(), contextKey{}, "marker"))
	cancel() // cancellation is left to the checks; the runner still calls all of them

	calls := map[doctor.CheckID]int{}
	var order []doctor.CheckID
	check := func(id doctor.CheckID) doctor.Check {
		return doctor.Check{ID: id, Run: func(got context.Context) doctor.Result {
			if got != ctx || got.Value(contextKey{}) != "marker" {
				t.Errorf("check %s received a different context", id)
			}
			calls[id]++
			order = append(order, id)
			return doctor.Result{Status: doctor.StatusPass}
		}}
	}
	runner := doctor.Runner{Checks: []doctor.Check{check("z"), check("a"), check("m")}}
	report := runner.Run(ctx)

	if want := []doctor.CheckID{"z", "a", "m"}; !reflect.DeepEqual(order, want) {
		t.Fatalf("order = %v, want %v", order, want)
	}
	for id, count := range calls {
		if count != 1 {
			t.Errorf("check %s ran %d times", id, count)
		}
	}
	if len(report.Checks) != 3 || len(runner.Checks) != 3 {
		t.Fatalf("report/runner sizes = %d/%d", len(report.Checks), len(runner.Checks))
	}

	// A runner is reusable: a second run calls every check again.
	runner.Run(ctx)
	if calls["z"] != 2 || calls["a"] != 2 || calls["m"] != 2 {
		t.Fatalf("second run calls = %v", calls)
	}
}
