package app

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/system"
	"github.com/gentleman-programming/gentle-ai/v5/internal/update"
	"github.com/gentleman-programming/gentle-ai/v5/internal/update/upgrade"
)

// k26DarwinDetection is a supported macOS detection for runUpgrade.
func k26DarwinDetection() system.DetectionResult {
	return system.DetectionResult{System: system.SystemInfo{
		Profile: system.PlatformProfile{OS: "darwin", Supported: true},
	}}
}

// k26Tool builds a check result for name with status.
func k26Tool(name string, status update.UpdateStatus) update.UpdateResult {
	return update.UpdateResult{Tool: update.ToolInfo{Name: name}, Status: status}
}

// k26StubFiltered makes every filtered check answer results.
func k26StubFiltered(t *testing.T, results ...update.UpdateResult) {
	t.Helper()
	k9Swap(t, &updateCheckFiltered, func(context.Context, string, system.PlatformProfile, []string) []update.UpdateResult {
		return results
	})
}

// k26StubExecutor makes the options executor return report.
func k26StubExecutor(t *testing.T, report upgrade.UpgradeReport) {
	t.Helper()
	k9Swap(t, &upgradeExecuteWithOptions, func(context.Context, []update.UpdateResult, system.PlatformProfile, string, bool, upgrade.ExecuteOptions) upgrade.UpgradeReport {
		return report
	})
}

// k26LshDryRunSucceeded is a dry-run report in which lsh 1.36.2 succeeded.
func k26LshDryRunSucceeded() upgrade.UpgradeReport {
	return upgrade.UpgradeReport{DryRun: true, Results: []upgrade.ToolUpgradeResult{
		{ToolName: "lsh", NewVersion: "1.36.2", Status: upgrade.UpgradeSucceeded},
	}}
}

func TestRunUpdate_ReturnsErrorWhenChecksFail(t *testing.T) {
	k9Swap(t, &updateCheckAll, func(context.Context, string, system.PlatformProfile) []update.UpdateResult {
		return []update.UpdateResult{k26Tool("engram", update.CheckFailed)}
	})

	var out bytes.Buffer
	err := runUpdate(context.Background(), "1.0.0", system.PlatformProfile{OS: "darwin"}, &out)
	if err == nil {
		t.Fatalf("runUpdate() error = nil, want non-nil")
	}
	if !strings.Contains(err.Error(), "update check failed for: engram") {
		t.Fatalf("runUpdate() error = %v, want update check failure", err)
	}
	text := out.String()
	if strings.Contains(text, "All tools are up to date!") {
		t.Fatalf("runUpdate() output incorrectly claimed tools are up to date:\n%s", text)
	}
	if !strings.Contains(text, "Update check incomplete") {
		t.Fatalf("runUpdate() output missing incomplete check warning:\n%s", text)
	}
}

func TestRunUpgrade_ReturnsErrorBeforeExecutingWhenAllChecksFail(t *testing.T) {
	k26StubFiltered(t, k26Tool("engram", update.CheckFailed))
	called := false
	k9Swap(t, &upgradeExecute, func(context.Context, []update.UpdateResult, system.PlatformProfile, string, bool, ...io.Writer) upgrade.UpgradeReport {
		called = true
		return upgrade.UpgradeReport{}
	})
	k9Swap(t, &upgradeExecuteWithOptions, func(context.Context, []update.UpdateResult, system.PlatformProfile, string, bool, upgrade.ExecuteOptions) upgrade.UpgradeReport {
		called = true
		return upgrade.UpgradeReport{}
	})

	// Issue #535: runUpgrade receives the upgradeArgs RunArgs parsed once,
	// never the raw argument list.
	var out bytes.Buffer
	err := runUpgrade(context.Background(), upgradeArgs{noBackup: true}, k26DarwinDetection(), &out)
	if err == nil {
		t.Fatalf("runUpgrade() error = nil, want non-nil")
	}
	if !strings.Contains(err.Error(), "update check failed for: engram") {
		t.Fatalf("runUpgrade() error = %v, want update check failure", err)
	}
	if called {
		t.Fatalf("runUpgrade() executed upgrades despite failed checks")
	}
	text := out.String()
	if !strings.Contains(text, "Update Check") {
		t.Fatalf("runUpgrade() output missing check report:\n%s", text)
	}
	if strings.Contains(text, "All tools are up to date!") {
		t.Fatalf("runUpgrade() output incorrectly claimed tools are up to date:\n%s", text)
	}
	if strings.Contains(text, "Upgrade\n") {
		t.Fatalf("runUpgrade() should stop before rendering upgrade report:\n%s", text)
	}
}

func TestPartialUpdateChecks(t *testing.T) {
	statuses := []update.UpdateStatus{update.UpdateAvailable, update.UpToDate}
	commands := []string{"update", "upgrade", "dry-run", "upgrade-failure"}

	for _, status := range statuses {
		for _, command := range commands {
			t.Run(string(status)+"/"+command, func(t *testing.T) {
				home := t.TempDir()
				t.Setenv("HOME", home)
				t.Setenv("USERPROFILE", home)

				results := []update.UpdateResult{
					k26Tool("engram", update.CheckFailed),
					{Tool: update.ToolInfo{Name: "gga"}, InstalledVersion: "1.0.0", LatestVersion: "2.0.0", Status: status},
				}
				k9Swap(t, &updateCheckAll, func(context.Context, string, system.PlatformProfile) []update.UpdateResult {
					return results
				})
				k26StubFiltered(t, results...)

				dryRun := command == "dry-run"
				calls := 0
				k9Swap(t, &upgradeExecuteWithOptions, func(_ context.Context, got []update.UpdateResult, _ system.PlatformProfile, homeDir string, gotDryRun bool, opts upgrade.ExecuteOptions) upgrade.UpgradeReport {
					calls++
					if !reflect.DeepEqual(got, results) || homeDir != home || gotDryRun != dryRun || !opts.SkipBackup {
						t.Fatalf("executor arguments = %v, %q, %v, %+v", got, homeDir, gotDryRun, opts)
					}
					if command == "upgrade-failure" {
						return upgrade.UpgradeReport{Results: []upgrade.ToolUpgradeResult{
							{ToolName: "gga", Status: upgrade.UpgradeFailed, Err: errors.New("upgrade failure")},
						}}
					}
					return upgrade.UpgradeReport{}
				})

				profile := system.PlatformProfile{OS: "darwin", Supported: true}
				var out bytes.Buffer
				var err error
				if command == "update" {
					err = runUpdate(context.Background(), "1.0.0", profile, &out)
				} else {
					detection := system.DetectionResult{System: system.SystemInfo{Profile: profile}}
					err = runUpgrade(context.Background(), upgradeArgs{dryRun: dryRun, noBackup: true}, detection, &out)
				}

				if command == "upgrade-failure" {
					if err == nil || !strings.Contains(err.Error(), `upgrade failed for "gga"`) {
						t.Fatalf("error = %v, want actual upgrade failure", err)
					}
				} else if err != nil {
					t.Fatalf("partial checks returned error: %v", err)
				}

				wantCalls := 1
				if command == "update" {
					wantCalls = 0
				}
				if calls != wantCalls {
					t.Fatalf("executor calls = %d, want %d", calls, wantCalls)
				}

				text := out.String()
				for _, fragment := range []string{"[!!] engram", "check failed", "gga"} {
					if !strings.Contains(text, fragment) {
						t.Fatalf("missing %q in output:\n%s", fragment, text)
					}
				}
				switch status {
				case update.UpdateAvailable:
					if !strings.Contains(text, "1 update(s) available. 1 check(s) failed.") {
						t.Fatalf("missing mixed summary:\n%s", text)
					}
				case update.UpToDate:
					if !strings.Contains(text, "Update check incomplete") {
						t.Fatalf("missing partial warning:\n%s", text)
					}
				}
				if strings.Contains(text, "All tools are up to date!") {
					t.Fatalf("misleading output:\n%s", text)
				}
			})
		}
	}
}

func TestRunUpgrade_DryRunDoesNotRestartAfterLshUpgrade(t *testing.T) {
	k26StubFiltered(t, k26Tool("lsh", update.UpdateAvailable))
	k26StubExecutor(t, k26LshDryRunSucceeded())

	var out bytes.Buffer
	if err := runUpgrade(context.Background(), upgradeArgs{dryRun: true}, k26DarwinDetection(), &out); err != nil {
		t.Fatalf("runUpgrade() error = %v", err)
	}
	if strings.Contains(out.String(), "restarting") {
		t.Fatalf("dry-run output should not mention restart:\n%s", out.String())
	}
}

func TestTUIUpgrade_DoesNotRestartBeforeModelCanRenderReport(t *testing.T) {
	k9Swap(t, &upgradeExecute, func(context.Context, []update.UpdateResult, system.PlatformProfile, string, bool, ...io.Writer) upgrade.UpgradeReport {
		return upgrade.UpgradeReport{Results: []upgrade.ToolUpgradeResult{
			{ToolName: "lsh", NewVersion: "1.36.2", Status: upgrade.UpgradeSucceeded},
		}}
	})

	// Reaching the assertions at all shows the function handed the report
	// back instead of exiting or restarting first.
	report := tuiUpgrade(system.PlatformProfile{OS: "darwin"}, os.TempDir())(context.Background(), nil)
	if len(report.Results) != 1 || report.Results[0].ToolName != "lsh" {
		t.Fatalf("tuiUpgrade() report = %#v", report)
	}
}

func TestRunUpgrade_ForwardsParsedArgsOnceWithoutReparsing(t *testing.T) {
	// Issue #535: the structured args are read as given, never reparsed.
	checks := 0
	var filters []string
	k9Swap(t, &updateCheckFiltered, func(_ context.Context, _ string, _ system.PlatformProfile, names []string) []update.UpdateResult {
		checks++
		filters = names
		return []update.UpdateResult{k26Tool("lsh", update.UpToDate)}
	})
	executions := 0
	var gotDryRun, gotSkipBackup bool
	k9Swap(t, &upgradeExecuteWithOptions, func(_ context.Context, _ []update.UpdateResult, _ system.PlatformProfile, _ string, dryRun bool, opts upgrade.ExecuteOptions) upgrade.UpgradeReport {
		executions++
		gotDryRun = dryRun
		gotSkipBackup = opts.SkipBackup
		return upgrade.UpgradeReport{}
	})
	setupMockHome(t, t.TempDir())

	args := upgradeArgs{dryRun: true, noBackup: true, toolFilter: []string{"engram", "gga"}}
	var out bytes.Buffer
	if err := runUpgrade(context.Background(), args, k26DarwinDetection(), &out); err != nil {
		t.Fatalf("runUpgrade() error = %v, want nil", err)
	}
	if checks != 1 {
		t.Fatalf("updateCheckFiltered called %d times, want exactly 1", checks)
	}
	if !reflect.DeepEqual(filters, []string{"engram", "gga"}) {
		t.Fatalf("updateCheckFiltered filters = %#v, want [engram gga] forwarded once", filters)
	}
	if executions != 1 {
		t.Fatalf("upgradeExecuteWithOptions called %d times, want exactly 1", executions)
	}
	if !gotDryRun {
		t.Errorf("upgradeExecuteWithOptions dryRun = false, want true (forwarded once)")
	}
	if !gotSkipBackup {
		t.Errorf("upgradeExecuteWithOptions SkipBackup = false, want true (forwarded once)")
	}
}

func TestRunUpgrade_DryRunDoesNotPrintDoctorAdvisory(t *testing.T) {
	k26StubFiltered(t, k26Tool("lsh", update.UpdateAvailable))
	k26StubExecutor(t, k26LshDryRunSucceeded())

	var out bytes.Buffer
	if err := runUpgrade(context.Background(), upgradeArgs{dryRun: true}, k26DarwinDetection(), &out); err != nil {
		t.Fatalf("runUpgrade() error = %v", err)
	}
	if strings.Contains(out.String(), "lsh doctor") {
		t.Fatalf("dry-run output must NOT mention 'lsh doctor' advisory:\n%s", out.String())
	}
}

func TestRunUpgrade_NonLshUpgradeDoesNotPrintDoctorAdvisory(t *testing.T) {
	k26StubFiltered(t, update.UpdateResult{
		Tool:             update.ToolInfo{Name: "engram", InstallMethod: update.InstallBinary},
		InstalledVersion: "0.5.0",
		LatestVersion:    "0.5.1",
		Status:           update.UpdateAvailable,
	})
	k26StubExecutor(t, upgrade.UpgradeReport{Results: []upgrade.ToolUpgradeResult{
		{ToolName: "engram", OldVersion: "0.5.0", NewVersion: "0.5.1", Status: upgrade.UpgradeSucceeded},
	}})

	var out bytes.Buffer
	if err := runUpgrade(context.Background(), upgradeArgs{}, k26DarwinDetection(), &out); err != nil {
		t.Fatalf("runUpgrade() error = %v", err)
	}
	if strings.Contains(out.String(), "ecosystem health after upgrade") {
		t.Fatalf("non-lsh upgrade must NOT print post-upgrade doctor advisory:\n%s", out.String())
	}
}

func TestRunUpgradeLshIsManualOnly(t *testing.T) {
	// No seam is replaced. The check registry holds only engram, so a filter
	// of lsh selects nothing and the network is never reached.
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	detection := system.DetectionResult{System: system.SystemInfo{
		Profile: system.PlatformProfile{OS: "linux", Supported: true},
	}}
	var out bytes.Buffer
	if err := runUpgrade(context.Background(), upgradeArgs{toolFilter: []string{"lsh"}, dryRun: true}, detection, &out); err != nil {
		t.Fatalf("runUpgrade() error = %v", err)
	}
	if !strings.Contains(out.String(), "git pull && go install ./cmd/lsh") {
		t.Fatalf("runUpgrade() output missing manual hint:\n%s", out.String())
	}
}
