package app

import (
	"bytes"
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/gentleman-programming/gentle-ai/v5/internal/cli"
	"github.com/gentleman-programming/gentle-ai/v5/internal/planner"
	"github.com/gentleman-programming/gentle-ai/v5/internal/state"
	"github.com/gentleman-programming/gentle-ai/v5/internal/system"
	"github.com/gentleman-programming/gentle-ai/v5/internal/tui"
)

// runInstallForParity drives the prepared-plan path that RunArgs uses for
// install: prepare first, and only run what was prepared.
func runInstallForParity(args []string, detection system.DetectionResult) (cli.InstallResult, error) {
	prepared, err := cli.PrepareInstall(args, detection)
	if err != nil {
		return cli.InstallResult{}, err
	}
	return cli.RunPreparedInstall(prepared, detection)
}

// k26WindowsDetection stubs the platform gate and detection so the run
// reaches the install plan. The profile says windows on purpose: these tests
// must show that the plan, not the platform decision, decides the outcome.
func k26WindowsDetection(t *testing.T) {
	t.Helper()
	k9Swap(t, &ensureCurrentOSSupported, func() error { return nil })
	detection := system.DetectionResult{System: system.SystemInfo{
		Supported: true,
		Profile:   system.PlatformProfile{OS: "windows", Supported: true},
	}}
	k9Swap(t, &detectSystem, func(context.Context) (system.DetectionResult, error) { return detection, nil })
}

func TestRunArgsOrphanInstallModifiersBeforeSelfUpdate(t *testing.T) {
	const wantErr = "--skill/--skills requires component skills in the resolved install plan; rerun lsh install with --component skills added to your existing component list, or remove --skill/--skills"

	rows := []struct {
		name  string
		extra []string
	}{
		{name: "skill", extra: []string{"--skill", "go-testing"}},
		{name: "skills", extra: []string{"--skills", "go-testing"}},
	}
	modes := []struct {
		name  string
		extra []string
	}{
		{name: "real"},
		{name: "dry-run", extra: []string{"--dry-run"}},
	}

	for _, row := range rows {
		for _, mode := range modes {
			t.Run(row.name+"/"+mode.name, func(t *testing.T) {
				home := t.TempDir()
				setupMockHome(t, home)

				checked := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
				if err := state.Write(home, state.InstallState{
					InstalledAgents: []string{"claude-code"},
					Persona:         "custom",
					LastUpdateCheck: &checked,
				}); err != nil {
					t.Fatalf("state.Write: %v", err)
				}
				before, err := state.Read(home)
				if err != nil {
					t.Fatalf("state.Read: %v", err)
				}

				k26WindowsDetection(t)

				// Nothing increments this any more: lsh has no self-update.
				// It stays as a tripwire should a self-update seam come back
				// and run before the plan refuses the flags.
				selfUpdates := 0

				args := append([]string{"install", "--agent", "claude-code", "--component", "permissions"}, row.extra...)
				args = append(args, mode.extra...)
				var out bytes.Buffer
				err = RunArgs(args, &out)

				if err == nil || err.Error() != wantErr {
					t.Fatalf("error = %v, want %q", err, wantErr)
				}
				if out.Len() != 0 {
					t.Fatalf("stdout = %q, want empty", out.String())
				}
				if selfUpdates != 0 {
					t.Fatalf("self-update calls = %d, want 0", selfUpdates)
				}
				after, err := state.Read(home)
				if err != nil {
					t.Fatalf("state.Read after rejection: %v", err)
				}
				if !reflect.DeepEqual(before, after) {
					t.Fatalf("rejection changed state: before=%+v after=%+v", before, after)
				}
			})
		}
	}
}

func TestRunArgsPreparedInstallPreservesValidDispatch(t *testing.T) {
	cases := []struct {
		name  string
		extra []string
		want  string
	}{
		{"implicit persona", []string{"--component", "permissions"}, "permissions"},
		{"persona", []string{"--component", "persona"}, "persona"},
		{"skill", []string{"--component", "skills", "--skill", "go-testing"}, "skills"},
		{"skills alias", []string{"--components", "skills", "--skills", "go-testing"}, "skills"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			setupMockHome(t, t.TempDir())
			k26WindowsDetection(t)

			args := append([]string{"install", "--agent", "claude-code", "--dry-run"}, tc.extra...)
			var out bytes.Buffer
			if err := RunArgs(args, &out); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(out.String(), "Components order: "+tc.want+"\n") {
				t.Fatalf("unexpected plan output: %q", out.String())
			}
		})
	}
}

func TestInstallDefaultsMatchTUIModelDefaults(t *testing.T) {
	detection := system.DetectionResult{Configs: []system.ConfigState{
		{Agent: "claude-code", Exists: true, IsDirectory: true},
	}}

	flags, err := cli.ParseInstallFlags(nil)
	if err != nil {
		t.Fatalf("ParseInstallFlags() error = %v", err)
	}
	input, err := cli.NormalizeInstallFlags(flags, detection)
	if err != nil {
		t.Fatalf("NormalizeInstallFlags() error = %v", err)
	}

	model := tui.NewModel(detection, "dev")
	if !reflect.DeepEqual(input.Selection, model.Selection) {
		t.Fatalf("selection mismatch\ncli=%#v\ntui=%#v", input.Selection, model.Selection)
	}
}

func TestInstallPlannerParityWithTUISelection(t *testing.T) {
	var detection system.DetectionResult
	model := tui.NewModel(detection, "dev")

	result, err := runInstallForParity([]string{"--dry-run"}, detection)
	if err != nil {
		t.Fatalf("RunInstall() error = %v", err)
	}
	if !reflect.DeepEqual(result.Selection, model.Selection) {
		t.Fatalf("selection mismatch\ncli=%#v\ntui=%#v", result.Selection, model.Selection)
	}

	want, err := planner.NewResolver(planner.MVPGraph()).Resolve(model.Selection)
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	want.PlatformDecision = planner.PlatformDecision{OS: "darwin", Supported: true}
	if !reflect.DeepEqual(result.Resolved, want) {
		t.Fatalf("resolved mismatch\ncli=%#v\ntui=%#v", result.Resolved, want)
	}

	wantReview := planner.BuildReviewPayload(model.Selection, want)
	if !reflect.DeepEqual(result.Review, wantReview) {
		t.Fatalf("review mismatch\ncli=%#v\ntui=%#v", result.Review, wantReview)
	}
}

func TestMacOSDefaultProfileFallbackWhenDetectionEmpty(t *testing.T) {
	result, err := runInstallForParity([]string{"--dry-run"}, system.DetectionResult{})
	if err != nil {
		t.Fatalf("RunInstall() error = %v", err)
	}
	decision := result.Resolved.PlatformDecision
	if decision.OS != "darwin" {
		t.Fatalf("default platform decision OS = %q, want darwin", decision.OS)
	}
	if !decision.Supported {
		t.Fatalf("default platform decision Supported = false, want true")
	}
}
