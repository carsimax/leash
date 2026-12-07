package tui

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gentleman-programming/gentle-ai/v5/internal/backup"
	componentuninstall "github.com/gentleman-programming/gentle-ai/v5/internal/components/uninstall"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/pipeline"
	"github.com/gentleman-programming/gentle-ai/v5/internal/planner"
	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
	"github.com/gentleman-programming/gentle-ai/v5/internal/state"
	"github.com/gentleman-programming/gentle-ai/v5/internal/system"
	"github.com/gentleman-programming/gentle-ai/v5/internal/tui/screens"
	"github.com/gentleman-programming/gentle-ai/v5/internal/update"
	"github.com/gentleman-programming/gentle-ai/v5/internal/update/upgrade"
)

// ─── helpers ────────────────────────────────────────────────────────────────

type contractModelUnknownMsg struct{}

var contractModelErr = errors.New("contract boom")

// contractModelNew returns a model whose environment-facing hooks are all
// replaced: no animation timers, a private working directory, and review-mode
// functions that never reach the real CLI.
func contractModelNew(t *testing.T) Model {
	t.Helper()
	t.Setenv("LSH_NO_ANIMATION", "1")
	t.Cleanup(setOSGetwdForTest(t.TempDir(), nil))
	m := NewModel(system.DetectionResult{}, "9.9.9")
	m.ReviewModeCwdFn = func() (string, error) { return "/contract/repo", nil }
	m.ReviewModeStatusFn = func(context.Context, string) (reviewtransaction.RDDModeStatus, error) {
		return reviewtransaction.RDDModeStatus{Schema: "s", Global: reviewtransaction.RDDModeOff}, nil
	}
	m.ReviewModeSetGlobalFn = func(context.Context, string, bool) (reviewtransaction.RDDModeStatus, error) {
		return reviewtransaction.RDDModeStatus{Schema: "s", Global: reviewtransaction.RDDModeOn}, nil
	}
	return m
}

func contractModelOn(t *testing.T, screen Screen) Model {
	t.Helper()
	m := contractModelNew(t)
	m.Screen = screen
	return m
}

func contractModelKey(name string) tea.KeyMsg {
	switch name {
	case "enter":
		return tea.KeyMsg{Type: tea.KeyEnter}
	case "esc":
		return tea.KeyMsg{Type: tea.KeyEsc}
	case "up":
		return tea.KeyMsg{Type: tea.KeyUp}
	case "down":
		return tea.KeyMsg{Type: tea.KeyDown}
	case "left":
		return tea.KeyMsg{Type: tea.KeyLeft}
	case "right":
		return tea.KeyMsg{Type: tea.KeyRight}
	case "backspace":
		return tea.KeyMsg{Type: tea.KeyBackspace}
	case "ctrl+c":
		return tea.KeyMsg{Type: tea.KeyCtrlC}
	case " ":
		return tea.KeyMsg{Type: tea.KeySpace, Runes: []rune{' '}}
	}
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(name)}
}

func contractModelSend(t *testing.T, m Model, msg tea.Msg) (Model, tea.Cmd) {
	t.Helper()
	next, cmd := m.Update(msg)
	got, ok := next.(Model)
	if !ok {
		t.Fatalf("Update returned %T, want Model", next)
	}
	return got, cmd
}

func contractModelPress(t *testing.T, m Model, key string) (Model, tea.Cmd) {
	t.Helper()
	return contractModelSend(t, m, contractModelKey(key))
}

func contractModelKeys(t *testing.T, m Model, keys ...string) Model {
	t.Helper()
	for _, key := range keys {
		m, _ = contractModelPress(t, m, key)
	}
	return m
}

// contractModelDrain runs a command and flattens batch and sequence results,
// in order, into the plain messages they carry.
func contractModelDrain(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}
	msg := cmd()
	if msg == nil {
		return nil
	}
	value := reflect.ValueOf(msg)
	if value.Kind() == reflect.Slice && value.Type().Elem() == reflect.TypeOf(tea.Cmd(nil)) {
		var out []tea.Msg
		for i := 0; i < value.Len(); i++ {
			out = append(out, contractModelDrain(value.Index(i).Interface().(tea.Cmd))...)
		}
		return out
	}
	return []tea.Msg{msg}
}

func contractModelOne[T tea.Msg](t *testing.T, cmd tea.Cmd) T {
	t.Helper()
	msgs := contractModelDrain(cmd)
	if len(msgs) != 1 {
		t.Fatalf("command produced %d messages (%v), want 1", len(msgs), msgs)
	}
	got, ok := msgs[0].(T)
	if !ok {
		t.Fatalf("command produced %T, want %T", msgs[0], got)
	}
	return got
}

func contractModelIsQuit(cmd tea.Cmd) bool {
	if cmd == nil {
		return false
	}
	_, ok := cmd().(tea.QuitMsg)
	return ok
}

func contractModelWelcomeAt(t *testing.T, m Model, prefix string) Model {
	t.Helper()
	for i, label := range screens.WelcomeOptions(m.UpdateResults, m.UpdateCheckDone) {
		if strings.HasPrefix(label, prefix) {
			m.Cursor = i
			return m
		}
	}
	t.Fatalf("welcome option %q not found", prefix)
	return m
}

func contractModelAvailable(name, url string) update.UpdateResult {
	return update.UpdateResult{
		Tool:             update.ToolInfo{Name: name},
		InstalledVersion: "1.0.0",
		LatestVersion:    "2.0.0",
		Status:           update.UpdateAvailable,
		ReleaseURL:       url,
		UpdateHint:       "hint " + name,
	}
}

func contractModelBackups(n int) []backup.Manifest {
	out := make([]backup.Manifest, 0, n)
	for i := 0; i < n; i++ {
		out = append(out, backup.Manifest{ID: "b" + string(rune('a'+i)), Description: "désc" + string(rune('a'+i))})
	}
	return out
}

func contractModelRemovableReport() reviewtransaction.StoreResetReport {
	return reviewtransaction.StoreResetReport{
		Schema:    "schema",
		StoreRoot: "/store",
		Removable: []reviewtransaction.StoreResetEntry{{Name: "lineages", Present: true, Files: 2, Bytes: 10}},
	}
}

// contractModelStubUpdateCheck isolates the update check: a private HOME, a
// fixed clock and a counted fake checker.
func contractModelStubUpdateCheck(t *testing.T, results []update.UpdateResult) *int {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	calls := 0
	oldCheck, oldNow := updateCheckFn, tuiNowFn
	t.Cleanup(func() { updateCheckFn, tuiNowFn = oldCheck, oldNow })
	tuiNowFn = func() time.Time { return time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC) }
	updateCheckFn = func(context.Context, string, system.PlatformProfile) []update.UpdateResult {
		calls++
		return results
	}
	return &calls
}

func contractModelWantScreen(t *testing.T, m Model, want Screen) {
	t.Helper()
	if m.Screen != want {
		t.Fatalf("Screen = %d, want %d", m.Screen, want)
	}
}

// ─── constants, router, constructor ─────────────────────────────────────────

func TestContractModelScreenValues(t *testing.T) {
	want := []Screen{
		ScreenUnknown, ScreenWelcome, ScreenDetection, ScreenClaudeModelPicker, ScreenDependencyTree,
		ScreenReview, ScreenInstalling, ScreenComplete, ScreenBackups, ScreenRestoreConfirm,
		ScreenRestoreResult, ScreenDeleteConfirm, ScreenDeleteResult, ScreenRenameBackup, ScreenUpgrade,
		ScreenSync, ScreenUpgradeSync, ScreenUninstallMode, ScreenUninstall, ScreenUninstallComponents,
		ScreenUninstallEngramScope, ScreenUninstallConfirm, ScreenUninstallResult, ScreenUpdatePrompt,
		ScreenReviewStoreResetConfirm, ScreenReviewStoreResetResult, ScreenReviewMode,
	}
	for i, screen := range want {
		if int(screen) != i {
			t.Errorf("screen at position %d has value %d", i, int(screen))
		}
	}
	if ProgressStatusPending != "pending" || ProgressStatusRunning != "running" {
		t.Errorf("progress status constants = %q, %q", ProgressStatusPending, ProgressStatusRunning)
	}
}

func TestContractModelRouterTable(t *testing.T) {
	type route struct{ forward, backward Screen }
	want := map[Screen]route{
		ScreenUnknown:                 {},
		ScreenWelcome:                 {forward: ScreenDetection},
		ScreenDetection:               {ScreenDependencyTree, ScreenWelcome},
		ScreenClaudeModelPicker:       {ScreenDependencyTree, ScreenDetection},
		ScreenDependencyTree:          {ScreenReview, ScreenDetection},
		ScreenReview:                  {ScreenInstalling, ScreenDependencyTree},
		ScreenInstalling:              {ScreenComplete, ScreenReview},
		ScreenComplete:                {backward: ScreenInstalling},
		ScreenBackups:                 {backward: ScreenWelcome},
		ScreenRestoreConfirm:          {backward: ScreenBackups},
		ScreenRestoreResult:           {backward: ScreenBackups},
		ScreenDeleteConfirm:           {backward: ScreenBackups},
		ScreenDeleteResult:            {backward: ScreenBackups},
		ScreenRenameBackup:            {backward: ScreenBackups},
		ScreenUpgrade:                 {backward: ScreenWelcome},
		ScreenSync:                    {backward: ScreenWelcome},
		ScreenUpgradeSync:             {backward: ScreenWelcome},
		ScreenUninstallMode:           {backward: ScreenWelcome},
		ScreenUninstall:               {backward: ScreenUninstallMode},
		ScreenUninstallComponents:     {backward: ScreenUninstall},
		ScreenUninstallEngramScope:    {backward: ScreenUninstallComponents},
		ScreenUninstallConfirm:        {},
		ScreenUninstallResult:         {backward: ScreenWelcome},
		ScreenUpdatePrompt:            {backward: ScreenWelcome},
		ScreenReviewStoreResetConfirm: {backward: ScreenWelcome},
		ScreenReviewStoreResetResult:  {backward: ScreenWelcome},
		ScreenReviewMode:              {backward: ScreenWelcome},
		Screen(99):                    {},
	}
	for screen, r := range want {
		next, ok := NextScreen(screen)
		if next != r.forward || ok != (r.forward != ScreenUnknown) {
			t.Errorf("NextScreen(%d) = %d, %v; want %d", screen, next, ok, r.forward)
		}
		prev, ok := PreviousScreen(screen)
		if prev != r.backward || ok != (r.backward != ScreenUnknown) {
			t.Errorf("PreviousScreen(%d) = %d, %v; want %d", screen, prev, ok, r.backward)
		}
	}
	if got := (Route{Forward: ScreenReview, Backward: ScreenWelcome}); got.Forward != ScreenReview || got.Backward != ScreenWelcome {
		t.Errorf("Route fields = %+v", got)
	}
}

func TestContractModelNewModelDefaults(t *testing.T) {
	detection := system.DetectionResult{Configs: []system.ConfigState{{Agent: " claude-code ", Exists: true}}}
	m := NewModel(detection, "1.2.3")
	if m.Screen != ScreenWelcome || m.PreviousScreen != ScreenUnknown || m.Cursor != 0 || m.Version != "1.2.3" {
		t.Fatalf("initial screen/cursor/version = %d/%d/%d/%q", m.Screen, m.PreviousScreen, m.Cursor, m.Version)
	}
	if !reflect.DeepEqual(m.Detection, detection) {
		t.Errorf("Detection not stored")
	}
	wantSelection := model.Selection{
		Agents:         []model.AgentID{model.AgentClaudeCode},
		Persona:        model.PersonaNeutral,
		Preset:         model.PresetFullGentleman,
		Components:     model.DefaultComponents(),
		CommunityTools: []model.CommunityToolID{model.CommunityToolCodeGraph},
	}
	if !reflect.DeepEqual(m.Selection, wantSelection) {
		t.Errorf("Selection = %+v, want %+v", m.Selection, wantSelection)
	}
	if !reflect.DeepEqual(m.UninstallAgents, []model.AgentID{model.AgentClaudeCode}) {
		t.Errorf("UninstallAgents = %v", m.UninstallAgents)
	}
	wantComponents := []model.ComponentID{model.ComponentEngram, model.ComponentSkills, model.ComponentPersona, model.ComponentPermission}
	if !reflect.DeepEqual(m.UninstallComponents, wantComponents) {
		t.Errorf("UninstallComponents = %v, want %v", m.UninstallComponents, wantComponents)
	}
	if m.UninstallEngramScope != model.EngramUninstallScopeGlobal || m.UninstallMode != "" {
		t.Errorf("uninstall scope/mode = %q/%q", m.UninstallEngramScope, m.UninstallMode)
	}
	wantProgress := ProgressState{Current: -1, Items: []ProgressItem{
		{Label: "Install dependencies", Status: "pending"},
		{Label: "Configure selected agents", Status: "pending"},
		{Label: "Inject ecosystem components", Status: "pending"},
	}}
	if !reflect.DeepEqual(m.Progress, wantProgress) {
		t.Errorf("Progress = %+v", m.Progress)
	}
	if m.ReviewModeCwdFn == nil || m.ReviewModeStatusFn == nil || m.ReviewModeSetGlobalFn == nil {
		t.Errorf("review mode functions must default to non-nil")
	}
	if m.ExecuteFn != nil || m.RestoreFn != nil || m.DeleteBackupFn != nil || m.RenameBackupFn != nil ||
		m.TogglePinFn != nil || m.ListBackupsFn != nil || m.UpgradeFn != nil || m.SyncFn != nil ||
		m.SyncDetailedFn != nil || m.UninstallFn != nil || m.UninstallWithEngramScopeFn != nil ||
		m.ReviewStoreResetSurveyFn != nil || m.ReviewStoreResetFn != nil {
		t.Errorf("injected operation functions must default to nil")
	}
	if m.UpdateCheckDone || m.OperationRunning || m.HasSyncRun || m.ModelConfigMode || m.UpgradeReport != nil {
		t.Errorf("flags must start cleared")
	}
}

func TestContractModelNewModelAgentPreselection(t *testing.T) {
	absent := system.DetectionResult{Configs: []system.ConfigState{{Agent: "claude-code", Exists: false}, {Agent: "other", Exists: true}}}
	if got := NewModel(absent, "v").UninstallAgents; !reflect.DeepEqual(got, []model.AgentID{model.AgentClaudeCode}) {
		t.Errorf("no detection, no state: UninstallAgents = %v, want the catalog default", got)
	}
	configuredEmpty := state.InstallState{SelectionConfigured: true}
	present := system.DetectionResult{Configs: []system.ConfigState{{Agent: "claude-code", Exists: true}}}
	if got := NewModel(present, "v", configuredEmpty).UninstallAgents; len(got) != 0 {
		t.Errorf("configured empty selection: UninstallAgents = %v, want none", got)
	}
	stored := state.InstallState{InstalledAgents: []string{"claude-code", "no-such-agent"}}
	if got := NewModel(absent, "v", stored).UninstallAgents; !reflect.DeepEqual(got, []model.AgentID{model.AgentClaudeCode}) {
		t.Errorf("stored selection: UninstallAgents = %v", got)
	}
	// Only the first optional state is read.
	if got := NewModel(present, "v", configuredEmpty, stored).UninstallAgents; len(got) != 0 {
		t.Errorf("second install state must be ignored, got %v", got)
	}
}

func TestContractModelNewModelClaudeAssignments(t *testing.T) {
	installed := state.InstallState{
		ClaudeModelAssignments: map[string]string{"lsh-work": "opus", "odd": "not-a-model"},
		ClaudePhaseAssignments: map[string]state.ClaudePhaseAssignmentState{
			"lsh-work":   {Model: "opus", Effort: "high"},
			"lsh-verify": {Model: "bogus", Effort: "high"},
		},
	}
	m := NewModel(system.DetectionResult{}, "v", installed)
	wantLegacy := map[string]model.ClaudeModelAlias{"lsh-work": "opus", "odd": "not-a-model"}
	if !reflect.DeepEqual(m.Selection.ClaudeModelAssignments, wantLegacy) {
		t.Errorf("ClaudeModelAssignments = %v, want every entry copied unchecked", m.Selection.ClaudeModelAssignments)
	}
	wantPhase := map[string]model.ClaudePhaseAssignment{"lsh-work": {Model: "opus", Effort: "high"}}
	if !reflect.DeepEqual(m.Selection.ClaudePhaseAssignments, wantPhase) {
		t.Errorf("ClaudePhaseAssignments = %v, want only valid entries", m.Selection.ClaudePhaseAssignments)
	}
	empty := NewModel(system.DetectionResult{}, "v", state.InstallState{ClaudeModelAssignments: map[string]string{}})
	if empty.Selection.ClaudeModelAssignments != nil || empty.Selection.ClaudePhaseAssignments != nil {
		t.Errorf("empty assignment maps must become nil")
	}
}

// ─── generic messages ───────────────────────────────────────────────────────

func TestContractModelWindowSizeAndUnknownMessage(t *testing.T) {
	for _, screen := range []Screen{ScreenWelcome, ScreenInstalling, ScreenRenameBackup, ScreenUnknown} {
		m := contractModelOn(t, screen)
		m.Cursor = 1
		got, cmd := contractModelSend(t, m, tea.WindowSizeMsg{Width: 77, Height: 33})
		if got.Width != 77 || got.Height != 33 || cmd != nil || got.Screen != screen || got.Cursor != 1 {
			t.Errorf("screen %d: size = %dx%d cmd=%v cursor=%d", screen, got.Width, got.Height, cmd != nil, got.Cursor)
		}
		same, cmd := contractModelSend(t, got, contractModelUnknownMsg{})
		if cmd != nil || same.Screen != screen || same.Cursor != 1 || same.Width != 77 {
			t.Errorf("screen %d: unknown message changed the model", screen)
		}
	}
}

func TestContractModelTick(t *testing.T) {
	cases := []struct {
		name  string
		setup func(*Model)
		spins bool
	}{
		{"welcome idle", func(m *Model) {}, false},
		{"installing in progress", func(m *Model) { m.Screen = ScreenInstalling }, true},
		{"installing finished", func(m *Model) { m.Screen = ScreenInstalling; m.Progress = NewProgressState(nil) }, false},
		{"operation running anywhere", func(m *Model) { m.OperationRunning = true }, true},
		{"upgrade waiting for check", func(m *Model) { m.Screen = ScreenUpgrade }, true},
		{"upgrade check done", func(m *Model) { m.Screen = ScreenUpgrade; m.UpdateCheckDone = true }, false},
		{"upgrade-sync waiting for check", func(m *Model) { m.Screen = ScreenUpgradeSync }, true},
		{"upgrade-sync check done", func(m *Model) { m.Screen = ScreenUpgradeSync; m.UpdateCheckDone = true }, false},
		{"update prompt waiting", func(m *Model) { m.Screen = ScreenUpdatePrompt }, true},
		{"update prompt check done", func(m *Model) { m.Screen = ScreenUpdatePrompt; m.UpdateCheckDone = true }, false},
		{"sync idle", func(m *Model) { m.Screen = ScreenSync }, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := contractModelNew(t)
			tc.setup(&m)
			m.SpinnerFrame = 9

			// Animations disabled: never advances, never reschedules.
			off, cmd := contractModelSend(t, m, TickMsg(time.Now()))
			if off.SpinnerFrame != 9 || cmd != nil {
				t.Fatalf("animations off: frame=%d cmd=%v", off.SpinnerFrame, cmd != nil)
			}

			t.Setenv("LSH_NO_ANIMATION", "0")
			on, cmd := contractModelSend(t, m, TickMsg(time.Now()))
			if tc.spins {
				if on.SpinnerFrame != 0 || cmd == nil {
					t.Fatalf("frame=%d cmd=%v, want wrap 9→0 and a new tick", on.SpinnerFrame, cmd != nil)
				}
				return
			}
			if on.SpinnerFrame != 9 || cmd != nil {
				t.Fatalf("frame=%d cmd=%v, want no change", on.SpinnerFrame, cmd != nil)
			}
		})
	}
}

func TestContractModelTickCommandEmitsTickMsg(t *testing.T) {
	m := contractModelNew(t)
	m.OperationRunning = true
	t.Setenv("LSH_NO_ANIMATION", "")
	_, cmd := contractModelSend(t, m, TickMsg(time.Now()))
	if cmd == nil {
		t.Fatal("want a tick command")
	}
	start := time.Now()
	if _, ok := cmd().(TickMsg); !ok {
		t.Fatalf("tick command did not produce TickMsg")
	}
	if elapsed := time.Since(start); elapsed < 50*time.Millisecond || elapsed > 2*time.Second {
		t.Errorf("tick delay = %v, want about 100ms", elapsed)
	}
}

func TestContractModelQuitKeys(t *testing.T) {
	for screen := ScreenWelcome; screen <= ScreenReviewMode; screen++ {
		for _, key := range []string{"q", "ctrl+c"} {
			for _, running := range []bool{false, true} {
				m := contractModelOn(t, screen)
				m.OperationRunning = running
				got, cmd := contractModelPress(t, m, key)
				wantQuit := screen != ScreenRenameBackup
				if contractModelIsQuit(cmd) != wantQuit {
					t.Errorf("screen %d key %q running=%v: quit=%v, want %v", screen, key, running, !wantQuit, wantQuit)
				}
				if got.Screen != screen {
					t.Errorf("screen %d key %q: screen changed to %d", screen, key, got.Screen)
				}
			}
		}
	}
}

func TestContractModelOperationRunningBlocksKeys(t *testing.T) {
	blocked := []Screen{
		ScreenWelcome, ScreenUpgrade, ScreenSync, ScreenUpgradeSync, ScreenUninstallConfirm, ScreenRestoreConfirm,
		ScreenReviewStoreResetConfirm, ScreenReviewMode, ScreenBackups, ScreenUninstall, ScreenInstalling,
	}
	for _, screen := range blocked {
		for _, key := range []string{"enter", "esc", "up", "down", "j", "k", " ", "r", "d", "p", "x"} {
			m := contractModelOn(t, screen)
			m.Backups = contractModelBackups(2)
			m.OperationRunning = true
			m.Cursor = 1
			got, cmd := contractModelPress(t, m, key)
			if cmd != nil || got.Screen != screen || got.Cursor != 1 || !got.OperationRunning {
				t.Errorf("screen %d key %q: model changed while an operation runs", screen, key)
			}
		}
	}
}

func TestContractModelCursorWrapAndBounds(t *testing.T) {
	agents := len(screens.UninstallAgentOptions())
	components := len(screens.UninstallComponentOptions())
	cases := []struct {
		name   string
		screen Screen
		setup  func(*Model)
		count  int
	}{
		{"welcome", ScreenWelcome, nil, 10},
		{"detection", ScreenDetection, nil, 2},
		{"dependency tree", ScreenDependencyTree, nil, 2},
		{"review", ScreenReview, nil, 2},
		{"picker role list", ScreenClaudeModelPicker, func(m *Model) {
			m.ClaudeModelPicker = screens.NewClaudeModelPickerStateFromPhaseAssignments(nil)
		}, 14},
		{"uninstall mode", ScreenUninstallMode, nil, 5},
		{"uninstall agents", ScreenUninstall, nil, agents + 2},
		{"uninstall components", ScreenUninstallComponents, nil, components + 2},
		{"engram scope hidden", ScreenUninstallEngramScope, nil, 2},
		{"engram scope shown", ScreenUninstallEngramScope, func(m *Model) { m.UninstallEngramProjectScopeAvailable = true }, 4},
		{"uninstall confirm", ScreenUninstallConfirm, nil, 2},
		{"restore confirm", ScreenRestoreConfirm, nil, 2},
		{"delete confirm", ScreenDeleteConfirm, nil, 2},
		{"review mode", ScreenReviewMode, nil, 2},
		{"review mode load failure", ScreenReviewMode, func(m *Model) { m.ReviewModeErr = contractModelErr }, 1},
		{"reset confirm nothing removable", ScreenReviewStoreResetConfirm, nil, 1},
		{"reset confirm removable", ScreenReviewStoreResetConfirm, func(m *Model) { m.ReviewStoreResetReport = contractModelRemovableReport() }, 2},
		{"sync before run", ScreenSync, nil, 1},
		{"sync after run", ScreenSync, func(m *Model) { m.HasSyncRun = true }, 0},
		{"upgrade waiting", ScreenUpgrade, nil, 0},
		{"upgrade ready", ScreenUpgrade, func(m *Model) { m.UpdateCheckDone = true }, 1},
		{"upgrade failed", ScreenUpgrade, func(m *Model) { m.UpdateCheckDone = true; m.UpgradeErr = contractModelErr }, 0},
		{"upgrade-sync before run", ScreenUpgradeSync, nil, 1},
		{"upgrade-sync reported", ScreenUpgradeSync, func(m *Model) { m.UpgradeReport = &upgrade.UpgradeReport{} }, 0},
		{"installing", ScreenInstalling, nil, 0},
		{"complete", ScreenComplete, nil, 0},
		{"restore result", ScreenRestoreResult, nil, 0},
		{"delete result", ScreenDeleteResult, nil, 0},
		{"uninstall result", ScreenUninstallResult, nil, 0},
		{"reset result", ScreenReviewStoreResetResult, nil, 0},
		{"unknown", ScreenUnknown, nil, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			for _, keys := range [][2]string{{"up", "down"}, {"k", "j"}} {
				m := contractModelOn(t, tc.screen)
				if tc.setup != nil {
					tc.setup(&m)
				}
				if tc.count == 0 {
					m.Cursor = 3
					for _, key := range keys {
						got, cmd := contractModelPress(t, m, key)
						if got.Cursor != 3 || cmd != nil {
							t.Fatalf("%q with no options: cursor=%d", key, got.Cursor)
						}
					}
					continue
				}
				last := tc.count - 1
				got, cmd := contractModelPress(t, m, keys[0])
				if got.Cursor != last || cmd != nil {
					t.Fatalf("%q at 0: cursor=%d, want wrap to %d", keys[0], got.Cursor, last)
				}
				got, _ = contractModelPress(t, got, keys[1])
				if got.Cursor != 0 {
					t.Fatalf("%q at last: cursor=%d, want wrap to 0", keys[1], got.Cursor)
				}
				if last > 0 {
					got, _ = contractModelPress(t, got, keys[1])
					if got.Cursor != 1 {
						t.Fatalf("%q at 0: cursor=%d, want 1", keys[1], got.Cursor)
					}
					got, _ = contractModelPress(t, got, keys[0])
					if got.Cursor != 0 {
						t.Fatalf("%q at 1: cursor=%d, want 0", keys[0], got.Cursor)
					}
				}
			}
		})
	}
}

// ─── welcome ────────────────────────────────────────────────────────────────

func TestContractModelWelcomeMenu(t *testing.T) {
	cases := []struct {
		label string
		setup func(*Model)
		check func(*testing.T, Model, tea.Cmd)
	}{
		{"Start installation", nil, func(t *testing.T, m Model, cmd tea.Cmd) {
			contractModelWantScreen(t, m, ScreenDetection)
			if cmd != nil || m.PreviousScreen != ScreenWelcome || m.Cursor != 0 {
				t.Errorf("cmd=%v previous=%d cursor=%d", cmd != nil, m.PreviousScreen, m.Cursor)
			}
		}},
		{"Sync configs", func(m *Model) {
			m.HasSyncRun, m.SyncErr, m.SyncFiles, m.SyncManualActions = true, contractModelErr, []string{"a"}, []string{"b"}
			m.UpgradeErr, m.UpgradeReport = contractModelErr, &upgrade.UpgradeReport{}
			m.OperationMode, m.PendingSyncOverrides = "sync", &model.SyncOverrides{}
		}, func(t *testing.T, m Model, cmd tea.Cmd) {
			contractModelWantScreen(t, m, ScreenSync)
			if cmd != nil || m.HasSyncRun || m.SyncErr != nil || m.SyncFiles != nil || m.SyncManualActions != nil ||
				m.UpgradeErr != nil || m.UpgradeReport != nil || m.OperationMode != "" || m.PendingSyncOverrides != nil {
				t.Errorf("operation state not reset: %+v", m)
			}
		}},
		{"Configure models", func(m *Model) {
			m.Selection.ClaudeModelAssignments = map[string]model.ClaudeModelAlias{"lsh-work": model.ClaudeModelOpus}
		}, func(t *testing.T, m Model, cmd tea.Cmd) {
			contractModelWantScreen(t, m, ScreenClaudeModelPicker)
			want := screens.NewClaudeModelPickerStateFromAssignments(map[string]model.ClaudeModelAlias{"lsh-work": model.ClaudeModelOpus})
			if cmd != nil || !m.ModelConfigMode || !reflect.DeepEqual(m.ClaudeModelPicker, want) {
				t.Errorf("mode=%v picker=%+v", m.ModelConfigMode, m.ClaudeModelPicker)
			}
		}},
		{"Manage backups", func(m *Model) { m.BackupScroll, m.PinErr = 4, contractModelErr }, func(t *testing.T, m Model, cmd tea.Cmd) {
			contractModelWantScreen(t, m, ScreenBackups)
			if cmd != nil || m.BackupScroll != 0 || m.PinErr != nil {
				t.Errorf("scroll=%d pinErr=%v", m.BackupScroll, m.PinErr)
			}
		}},
		{"Managed uninstall", func(m *Model) {
			m.UninstallEngramScope, m.UninstallEngramScopeSelected = model.EngramUninstallScopeProject, true
		}, func(t *testing.T, m Model, cmd tea.Cmd) {
			contractModelWantScreen(t, m, ScreenUninstallMode)
			if cmd != nil || m.UninstallEngramScope != model.EngramUninstallScopeGlobal || m.UninstallEngramScopeSelected {
				t.Errorf("engram scope not refreshed on entry")
			}
		}},
		{"Quit", nil, func(t *testing.T, m Model, cmd tea.Cmd) {
			contractModelWantScreen(t, m, ScreenWelcome)
			if !contractModelIsQuit(cmd) {
				t.Errorf("Quit must return tea.Quit")
			}
		}},
	}
	for _, tc := range cases {
		t.Run(tc.label, func(t *testing.T) {
			m := contractModelNew(t)
			if tc.setup != nil {
				tc.setup(&m)
			}
			m = contractModelWelcomeAt(t, m, tc.label)
			got, cmd := contractModelPress(t, m, "enter")
			tc.check(t, got, cmd)
		})
	}
}

func TestContractModelWelcomeCursorOutOfRangeAndOtherKeys(t *testing.T) {
	for _, cursor := range []int{-1, 10, 50} {
		m := contractModelNew(t)
		m.Cursor = cursor
		got, cmd := contractModelPress(t, m, "enter")
		if cmd != nil || got.Screen != ScreenWelcome || got.Cursor != cursor {
			t.Errorf("cursor %d: enter must do nothing", cursor)
		}
	}
	for _, key := range []string{" ", "r", "d", "p", "u", "v", "c", "x", "left", "right", "backspace"} {
		m := contractModelNew(t)
		m.Cursor = 2
		got, cmd := contractModelPress(t, m, key)
		if cmd != nil || got.Screen != ScreenWelcome || got.Cursor != 2 {
			t.Errorf("key %q changed the welcome screen", key)
		}
	}
	// Esc on Welcome has no previous screen.
	m := contractModelNew(t)
	m.Cursor = 4
	got, cmd := contractModelPress(t, m, "esc")
	if cmd != nil || got.Screen != ScreenWelcome || got.Cursor != 4 {
		t.Errorf("esc on welcome: screen=%d cursor=%d", got.Screen, got.Cursor)
	}
}

func TestContractModelWelcomeUpgradeEntries(t *testing.T) {
	for _, tc := range []struct {
		label  string
		screen Screen
	}{{"Upgrade tools", ScreenUpgrade}, {"Upgrade + Sync", ScreenUpgradeSync}} {
		t.Run(tc.label+"/check pending", func(t *testing.T) {
			m := contractModelWelcomeAt(t, contractModelNew(t), tc.label)
			m.UpgradeErr = contractModelErr
			got, cmd := contractModelPress(t, m, "enter")
			contractModelWantScreen(t, got, tc.screen)
			if cmd != nil || got.UpgradeErr != nil || got.UpdateCheckDone {
				t.Errorf("pending check with animations off: cmd=%v err=%v", cmd != nil, got.UpgradeErr)
			}
			t.Setenv("LSH_NO_ANIMATION", "")
			if _, cmd := contractModelPress(t, m, "enter"); cmd == nil {
				t.Errorf("pending check must start the spinner")
			}
		})
		t.Run(tc.label+"/check completed", func(t *testing.T) {
			m := contractModelNew(t)
			m.UpdateCheckDone, m.UpdateCheckState = true, update.CheckCompleted
			m = contractModelWelcomeAt(t, m, tc.label)
			got, cmd := contractModelPress(t, m, "enter")
			contractModelWantScreen(t, got, tc.screen)
			if cmd != nil || !got.UpdateCheckDone {
				t.Errorf("completed check must not re-run: cmd=%v done=%v", cmd != nil, got.UpdateCheckDone)
			}
		})
		for _, checkState := range []update.CheckState{update.CheckSkipped, update.CheckUnsuccessful} {
			t.Run(tc.label+"/forced refresh", func(t *testing.T) {
				results := []update.UpdateResult{contractModelAvailable("lsh", "")}
				calls := contractModelStubUpdateCheck(t, results)
				m := contractModelNew(t)
				m.UpdateCheckDone, m.UpdateCheckState = true, checkState
				m = contractModelWelcomeAt(t, m, tc.label)
				got, cmd := contractModelPress(t, m, "enter")
				contractModelWantScreen(t, got, tc.screen)
				if got.UpdateCheckDone {
					t.Fatalf("UpdateCheckDone must be cleared while the forced check runs")
				}
				msg := contractModelOne[UpdateCheckResultMsg](t, cmd)
				if !msg.Forced || msg.State != update.CheckCompleted || !reflect.DeepEqual(msg.Results, results) || *calls != 1 {
					t.Errorf("forced check = %+v calls=%d", msg, *calls)
				}
			})
		}
	}
}

func TestContractModelWelcomeUpgradeLabelSuffixStillDispatches(t *testing.T) {
	m := contractModelNew(t)
	m.UpdateCheckDone, m.UpdateCheckState = true, update.CheckCompleted
	m.UpdateResults = []update.UpdateResult{contractModelAvailable("lsh", "")}
	m.Cursor = 1
	if label := screens.WelcomeOptions(m.UpdateResults, true)[1]; label == "Upgrade tools" {
		t.Fatalf("precondition: label should carry a suffix, got %q", label)
	}
	got, _ := contractModelPress(t, m, "enter")
	contractModelWantScreen(t, got, ScreenUpgrade)
}

// ─── update check and update prompt ─────────────────────────────────────────

func TestContractModelInitRunsCooldownCheck(t *testing.T) {
	results := []update.UpdateResult{{Tool: update.ToolInfo{Name: "lsh"}, Status: update.UpToDate}}
	calls := contractModelStubUpdateCheck(t, results)
	m := contractModelNew(t)

	first := contractModelOne[UpdateCheckResultMsg](t, m.Init())
	if first.Forced || first.State != update.CheckCompleted || !reflect.DeepEqual(first.Results, results) || *calls != 1 {
		t.Fatalf("first check = %+v calls=%d", first, *calls)
	}
	second := contractModelOne[UpdateCheckResultMsg](t, m.Init())
	if second.Forced || second.State != update.CheckSkipped || second.Results != nil || *calls != 1 {
		t.Fatalf("second check inside the cooldown = %+v calls=%d", second, *calls)
	}

	// A skipped startup result arriving on an upgrade screen forces one refresh.
	for _, screen := range []Screen{ScreenUpgrade, ScreenUpgradeSync} {
		m.Screen = screen
		waiting, cmd := contractModelSend(t, m, second)
		if waiting.UpdateCheckDone || waiting.UpdateCheckState != update.CheckSkipped {
			t.Fatalf("screen %d: done=%v state=%v", screen, waiting.UpdateCheckDone, waiting.UpdateCheckState)
		}
		before := *calls
		forced := contractModelOne[UpdateCheckResultMsg](t, cmd)
		if !forced.Forced || forced.State != update.CheckCompleted || *calls != before+1 {
			t.Fatalf("screen %d: forced = %+v", screen, forced)
		}
		settled, cmd := contractModelSend(t, waiting, forced)
		if cmd != nil || !settled.UpdateCheckDone || settled.UpdateCheckState != update.CheckCompleted || settled.Screen != screen {
			t.Fatalf("screen %d: forced result must settle", screen)
		}
	}
}

func TestContractModelUpdateCheckResult(t *testing.T) {
	available := []update.UpdateResult{contractModelAvailable("lsh", "https://example.invalid/r")}
	failed := []update.UpdateResult{{Tool: update.ToolInfo{Name: "engram"}, Status: update.CheckFailed}}

	t.Run("updates on welcome open the prompt on Keep", func(t *testing.T) {
		got, cmd := contractModelSend(t, contractModelNew(t), UpdateCheckResultMsg{Results: available})
		contractModelWantScreen(t, got, ScreenUpdatePrompt)
		if cmd != nil || got.Cursor != 2 || !got.UpdateCheckDone || got.PreviousScreen != ScreenWelcome ||
			!reflect.DeepEqual(got.UpdateResults, available) || got.UpdateCheckState != update.CheckCompleted {
			t.Errorf("prompt state = cursor %d done %v", got.Cursor, got.UpdateCheckDone)
		}
	})
	t.Run("no updates stays on welcome", func(t *testing.T) {
		got, _ := contractModelSend(t, contractModelNew(t), UpdateCheckResultMsg{State: update.CheckSkipped})
		contractModelWantScreen(t, got, ScreenWelcome)
		if !got.UpdateCheckDone || got.UpdateCheckState != update.CheckSkipped {
			t.Errorf("done=%v state=%v", got.UpdateCheckDone, got.UpdateCheckState)
		}
	})
	t.Run("updates never interrupt another screen", func(t *testing.T) {
		for _, screen := range []Screen{ScreenDetection, ScreenBackups, ScreenInstalling, ScreenSync, ScreenUpgrade} {
			m := contractModelOn(t, screen)
			m.Cursor = 1
			got, cmd := contractModelSend(t, m, UpdateCheckResultMsg{Results: available})
			if got.Screen != screen || got.Cursor != 1 || cmd != nil || !got.UpdateCheckDone {
				t.Errorf("screen %d interrupted", screen)
			}
		}
	})
	t.Run("a failed tool downgrades the state", func(t *testing.T) {
		got, cmd := contractModelSend(t, contractModelNew(t), UpdateCheckResultMsg{Results: failed, State: update.CheckCompleted})
		if got.UpdateCheckState != update.CheckUnsuccessful || cmd != nil || got.Screen != ScreenWelcome {
			t.Errorf("state=%v", got.UpdateCheckState)
		}
	})
	t.Run("a forced failure is not retried", func(t *testing.T) {
		m := contractModelOn(t, ScreenUpgrade)
		got, cmd := contractModelSend(t, m, UpdateCheckResultMsg{Results: failed, Forced: true})
		if cmd != nil || !got.UpdateCheckDone || got.UpdateCheckState != update.CheckUnsuccessful {
			t.Errorf("forced failure: cmd=%v done=%v", cmd != nil, got.UpdateCheckDone)
		}
	})
	t.Run("an unforced failure on an upgrade screen retries once", func(t *testing.T) {
		calls := contractModelStubUpdateCheck(t, nil)
		m := contractModelOn(t, ScreenUpgradeSync)
		got, cmd := contractModelSend(t, m, UpdateCheckResultMsg{Results: failed})
		if got.UpdateCheckDone {
			t.Fatalf("must wait for the retry")
		}
		if msg := contractModelOne[UpdateCheckResultMsg](t, cmd); !msg.Forced || *calls != 1 {
			t.Errorf("retry = %+v calls=%d", msg, *calls)
		}
	})
	t.Run("an unforced failure elsewhere is not retried", func(t *testing.T) {
		got, cmd := contractModelSend(t, contractModelOn(t, ScreenSync), UpdateCheckResultMsg{Results: failed})
		if cmd != nil || !got.UpdateCheckDone {
			t.Errorf("unexpected retry")
		}
	})
}

func TestContractModelUpdatePromptKeys(t *testing.T) {
	prompt := func(t *testing.T) Model {
		m, _ := contractModelSend(t, contractModelNew(t), UpdateCheckResultMsg{
			Results: []update.UpdateResult{
				{Tool: update.ToolInfo{Name: "a"}, Status: update.UpToDate, ReleaseURL: "https://example.invalid/ignored"},
				{Tool: update.ToolInfo{Name: "b"}, Status: update.UpdateAvailable},
				contractModelAvailable("c", "https://example.invalid/c"),
				contractModelAvailable("d", "https://example.invalid/d"),
			},
		})
		contractModelWantScreen(t, m, ScreenUpdatePrompt)
		return m
	}
	stubBrowser := func(t *testing.T, err error) *[]string {
		var opened []string
		old := tuiOpenBrowserFn
		t.Cleanup(func() { tuiOpenBrowserFn = old })
		tuiOpenBrowserFn = func(url string) error {
			opened = append(opened, url)
			return err
		}
		return &opened
	}

	t.Run("navigation wraps over three options with arrows only", func(t *testing.T) {
		m := prompt(t)
		for _, want := range []int{0, 1, 2, 0} {
			m, _ = contractModelPress(t, m, "down")
			if m.Cursor != want {
				t.Fatalf("down: cursor=%d, want %d", m.Cursor, want)
			}
		}
		for _, want := range []int{2, 1, 0} {
			m, _ = contractModelPress(t, m, "up")
			if m.Cursor != want {
				t.Fatalf("up: cursor=%d, want %d", m.Cursor, want)
			}
		}
		for _, key := range []string{"j", "k", " ", "r", "d", "p", "x"} {
			got, cmd := contractModelPress(t, m, key)
			if got.Cursor != 0 || got.Screen != ScreenUpdatePrompt || cmd != nil {
				t.Errorf("key %q must be ignored on the prompt", key)
			}
		}
	})
	t.Run("esc, c and enter on Keep go to welcome", func(t *testing.T) {
		for _, key := range []string{"esc", "c", "enter"} {
			got, cmd := contractModelPress(t, prompt(t), key)
			if got.Screen != ScreenWelcome || got.Cursor != 0 || cmd != nil || got.PreviousScreen != ScreenUpdatePrompt {
				t.Errorf("key %q: screen=%d cursor=%d", key, got.Screen, got.Cursor)
			}
		}
		m := prompt(t)
		m.Cursor = 7
		if got, _ := contractModelPress(t, m, "enter"); got.Screen != ScreenWelcome {
			t.Errorf("enter on an out-of-range cursor must behave as Keep")
		}
		m = prompt(t)
		m.OperationRunning = true
		if got, _ := contractModelPress(t, m, "esc"); got.Screen != ScreenWelcome || !got.OperationRunning {
			t.Errorf("esc on the prompt is not blocked by a running operation")
		}
	})
	t.Run("u and enter on Update start the upgrade", func(t *testing.T) {
		for _, key := range []string{"u", "enter"} {
			m := prompt(t)
			m.Cursor = 0
			var got []update.UpdateResult
			m.UpgradeFn = func(_ context.Context, results []update.UpdateResult) upgrade.UpgradeReport {
				got = results
				return upgrade.UpgradeReport{BackupID: "bk"}
			}
			next, cmd := contractModelPress(t, m, key)
			contractModelWantScreen(t, next, ScreenUpgrade)
			if !next.OperationRunning || next.OperationMode != "upgrade" || next.PreviousScreen != ScreenUpdatePrompt {
				t.Fatalf("key %q: running=%v mode=%q", key, next.OperationRunning, next.OperationMode)
			}
			done := contractModelOne[UpgradeDoneMsg](t, cmd)
			if done.Err != nil || done.Report.BackupID != "bk" || !reflect.DeepEqual(got, m.UpdateResults) {
				t.Errorf("key %q: upgrade message = %+v", key, done)
			}
		}
	})
	t.Run("u ignores the cursor and is guarded while running", func(t *testing.T) {
		m := prompt(t)
		if next, _ := contractModelPress(t, m, "u"); next.Screen != ScreenUpgrade {
			t.Errorf("u with the cursor on Keep must still upgrade")
		}
		m.OperationRunning = true
		for _, key := range []string{"u", "enter"} {
			m.Cursor = 0
			next, cmd := contractModelPress(t, m, key)
			if next.Screen != ScreenUpdatePrompt || cmd != nil {
				t.Errorf("key %q must not start a second upgrade", key)
			}
		}
	})
	t.Run("v and enter on View open the first available release URL", func(t *testing.T) {
		for _, key := range []string{"v", "enter"} {
			opened := stubBrowser(t, nil)
			m := prompt(t)
			m.Cursor = 1
			next, cmd := contractModelPress(t, m, key)
			if next.Screen != ScreenUpdatePrompt || next.Cursor != 1 || cmd != nil {
				t.Errorf("key %q must stay on the prompt", key)
			}
			if !reflect.DeepEqual(*opened, []string{"https://example.invalid/c"}) {
				t.Errorf("key %q opened %v", key, *opened)
			}
		}
	})
	t.Run("v without any release URL does nothing", func(t *testing.T) {
		opened := stubBrowser(t, nil)
		m := prompt(t)
		m.UpdateResults = []update.UpdateResult{{Status: update.UpdateAvailable}}
		contractModelPress(t, m, "v")
		if len(*opened) != 0 {
			t.Errorf("opened %v", *opened)
		}
	})
	t.Run("a browser failure prints the URL", func(t *testing.T) {
		stubBrowser(t, contractModelErr)
		reader, writer, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		oldStdout := os.Stdout
		os.Stdout = writer
		next, _ := contractModelPress(t, prompt(t), "v")
		os.Stdout = oldStdout
		writer.Close()
		printed, _ := io.ReadAll(reader)
		if string(printed) != "Release notes: https://example.invalid/c\n" {
			t.Errorf("printed %q", printed)
		}
		contractModelWantScreen(t, next, ScreenUpdatePrompt)
	})
}

// ─── upgrade, sync, upgrade+sync ────────────────────────────────────────────

func TestContractModelUpgradeScreen(t *testing.T) {
	available := []update.UpdateResult{contractModelAvailable("lsh", "")}

	t.Run("enter waits for the check", func(t *testing.T) {
		got, cmd := contractModelPress(t, contractModelOn(t, ScreenUpgrade), "enter")
		if got.Screen != ScreenUpgrade || cmd != nil || got.OperationRunning {
			t.Errorf("enter before the check finished must do nothing")
		}
	})
	t.Run("enter with nothing to upgrade returns to welcome", func(t *testing.T) {
		m := contractModelOn(t, ScreenUpgrade)
		m.UpdateCheckDone = true
		got, cmd := contractModelPress(t, m, "enter")
		if got.Screen != ScreenWelcome || cmd != nil {
			t.Errorf("screen=%d", got.Screen)
		}
	})
	t.Run("enter with updates runs the upgrade", func(t *testing.T) {
		m := contractModelOn(t, ScreenUpgrade)
		m.UpdateCheckDone, m.UpdateResults = true, available
		m.UpgradeFn = func(context.Context, []update.UpdateResult) upgrade.UpgradeReport {
			return upgrade.UpgradeReport{BackupID: "x"}
		}
		got, cmd := contractModelPress(t, m, "enter")
		if got.Screen != ScreenUpgrade || !got.OperationRunning || got.OperationMode != "upgrade" {
			t.Fatalf("running=%v mode=%q", got.OperationRunning, got.OperationMode)
		}
		if msg := contractModelOne[UpgradeDoneMsg](t, cmd); msg.Report.BackupID != "x" || msg.Err != nil {
			t.Errorf("message = %+v", msg)
		}
		if again, cmd := contractModelPress(t, got, "enter"); cmd != nil || !again.OperationRunning {
			t.Errorf("enter while running must do nothing")
		}
	})
	t.Run("a missing upgrade function is reported", func(t *testing.T) {
		m := contractModelOn(t, ScreenUpgrade)
		m.UpdateCheckDone, m.UpdateResults = true, available
		_, cmd := contractModelPress(t, m, "enter")
		msg := contractModelOne[UpgradeDoneMsg](t, cmd)
		if msg.Err == nil || msg.Err.Error() != "upgrade function not configured" {
			t.Errorf("err = %v", msg.Err)
		}
	})
	t.Run("done message", func(t *testing.T) {
		for _, screen := range []Screen{ScreenUpgrade, ScreenUpdatePrompt} {
			calls := contractModelStubUpdateCheck(t, nil)
			m := contractModelOn(t, screen)
			m.OperationRunning, m.UpdateCheckDone, m.UpdateResults = true, true, available
			got, cmd := contractModelSend(t, m, UpgradeDoneMsg{Report: upgrade.UpgradeReport{BackupID: "ok"}})
			if got.OperationRunning || got.UpgradeErr != nil || got.UpgradeReport == nil || got.UpgradeReport.BackupID != "ok" ||
				got.UpdateResults != nil || got.UpdateCheckDone || got.Screen != screen {
				t.Fatalf("screen %d: success state = %+v", screen, got)
			}
			if msg := contractModelOne[UpdateCheckResultMsg](t, cmd); msg.Forced || *calls != 1 {
				t.Errorf("screen %d: success must re-run the startup check, got %+v", screen, msg)
			}

			failed, cmd := contractModelSend(t, m, UpgradeDoneMsg{Report: upgrade.UpgradeReport{BackupID: "dropped"}, Err: contractModelErr})
			if failed.OperationRunning || failed.UpgradeErr != contractModelErr || failed.UpgradeReport != nil ||
				failed.UpdateResults != nil || failed.UpdateCheckDone || cmd == nil {
				t.Errorf("screen %d: failure state = %+v", screen, failed)
			}

			exit, cmd := contractModelSend(t, m, UpgradeDoneMsg{Report: upgrade.UpgradeReport{ExitRequested: true}})
			if !contractModelIsQuit(cmd) || exit.UpgradeReport == nil || exit.OperationRunning || exit.UpdateResults == nil {
				t.Errorf("screen %d: ExitRequested must quit before the results are cleared", screen)
			}
		}
	})
	t.Run("done message elsewhere is dropped", func(t *testing.T) {
		for _, screen := range []Screen{ScreenWelcome, ScreenUpgradeSync, ScreenSync} {
			m := contractModelOn(t, screen)
			m.OperationRunning = true
			got, cmd := contractModelSend(t, m, UpgradeDoneMsg{Report: upgrade.UpgradeReport{ExitRequested: true}})
			if cmd != nil || got.UpgradeReport != nil || !got.OperationRunning {
				t.Errorf("screen %d handled UpgradeDoneMsg", screen)
			}
		}
	})
	t.Run("enter on results resets and returns to welcome", func(t *testing.T) {
		for _, setup := range []func(*Model){
			func(m *Model) { m.UpgradeReport = &upgrade.UpgradeReport{} },
			func(m *Model) { m.UpgradeErr = contractModelErr },
		} {
			m := contractModelOn(t, ScreenUpgrade)
			m.OperationMode = "upgrade"
			setup(&m)
			got, cmd := contractModelPress(t, m, "enter")
			if got.Screen != ScreenWelcome || cmd != nil || got.UpgradeReport != nil || got.UpgradeErr != nil || got.OperationMode != "" {
				t.Errorf("results not cleared: %+v", got)
			}
		}
	})
	t.Run("esc returns to welcome and keeps the results", func(t *testing.T) {
		m := contractModelOn(t, ScreenUpgrade)
		m.UpgradeErr = contractModelErr
		got, cmd := contractModelPress(t, m, "esc")
		if got.Screen != ScreenWelcome || cmd != nil || got.UpgradeErr != contractModelErr {
			t.Errorf("esc: screen=%d err=%v", got.Screen, got.UpgradeErr)
		}
	})
}

func TestContractModelSyncScreen(t *testing.T) {
	t.Run("enter runs the detailed function when present", func(t *testing.T) {
		overrides := &model.SyncOverrides{TargetAgents: []model.AgentID{model.AgentClaudeCode}}
		var got *model.SyncOverrides
		m := contractModelOn(t, ScreenSync)
		m.PendingSyncOverrides = overrides
		m.SyncFn = func(*model.SyncOverrides) ([]string, error) {
			t.Error("plain sync function must not run when the detailed one is set")
			return nil, nil
		}
		m.SyncDetailedFn = func(o *model.SyncOverrides) ([]string, []string, error) {
			got = o
			return []string{"f"}, []string{"act"}, contractModelErr
		}
		next, cmd := contractModelPress(t, m, "enter")
		if !next.OperationRunning || next.OperationMode != "sync" || next.Screen != ScreenSync {
			t.Fatalf("running=%v mode=%q", next.OperationRunning, next.OperationMode)
		}
		msg := contractModelOne[SyncDoneMsg](t, cmd)
		if got != overrides || !reflect.DeepEqual(msg, SyncDoneMsg{Files: []string{"f"}, ManualActions: []string{"act"}, Err: contractModelErr}) {
			t.Errorf("message = %+v overrides=%p", msg, got)
		}
		if again, cmd := contractModelPress(t, next, "enter"); cmd != nil || !again.OperationRunning {
			t.Errorf("enter while running must do nothing")
		}
	})
	t.Run("enter falls back to the plain function", func(t *testing.T) {
		m := contractModelOn(t, ScreenSync)
		m.SyncFn = func(o *model.SyncOverrides) ([]string, error) {
			if o != nil {
				t.Errorf("overrides = %v, want nil", o)
			}
			return []string{"a", "b"}, nil
		}
		_, cmd := contractModelPress(t, m, "enter")
		if msg := contractModelOne[SyncDoneMsg](t, cmd); !reflect.DeepEqual(msg, SyncDoneMsg{Files: []string{"a", "b"}}) {
			t.Errorf("message = %+v", msg)
		}
	})
	t.Run("no sync function", func(t *testing.T) {
		_, cmd := contractModelPress(t, contractModelOn(t, ScreenSync), "enter")
		msg := contractModelOne[SyncDoneMsg](t, cmd)
		if msg.Err == nil || msg.Err.Error() != "sync function not configured" || msg.Files != nil {
			t.Errorf("message = %+v", msg)
		}
	})
	t.Run("done message then enter", func(t *testing.T) {
		for _, screen := range []Screen{ScreenSync, ScreenUpgradeSync} {
			m := contractModelOn(t, screen)
			m.OperationRunning, m.PendingSyncOverrides = true, &model.SyncOverrides{}
			got, cmd := contractModelSend(t, m, SyncDoneMsg{Files: []string{"x"}, ManualActions: []string{"y"}, Err: contractModelErr})
			if cmd != nil || got.OperationRunning || !got.HasSyncRun || got.PendingSyncOverrides != nil || got.SyncErr != contractModelErr ||
				!reflect.DeepEqual(got.SyncFiles, []string{"x"}) || !reflect.DeepEqual(got.SyncManualActions, []string{"y"}) {
				t.Fatalf("screen %d: state = %+v", screen, got)
			}
			back, cmd := contractModelPress(t, got, "enter")
			if back.Screen != ScreenWelcome || cmd != nil || back.HasSyncRun || back.SyncFiles != nil || back.SyncErr != nil || back.SyncManualActions != nil {
				t.Errorf("screen %d: enter after the run must reset and leave", screen)
			}
		}
	})
	t.Run("done message elsewhere is dropped", func(t *testing.T) {
		m := contractModelOn(t, ScreenWelcome)
		m.OperationRunning = true
		got, _ := contractModelSend(t, m, SyncDoneMsg{Files: []string{"x"}})
		if got.HasSyncRun || got.SyncFiles != nil || !got.OperationRunning {
			t.Errorf("welcome handled SyncDoneMsg")
		}
	})
	t.Run("esc drops pending overrides", func(t *testing.T) {
		m := contractModelOn(t, ScreenSync)
		m.PendingSyncOverrides = &model.SyncOverrides{}
		got, _ := contractModelPress(t, m, "esc")
		if got.Screen != ScreenWelcome || got.PendingSyncOverrides != nil {
			t.Errorf("screen=%d overrides=%v", got.Screen, got.PendingSyncOverrides)
		}
	})
}

func TestContractModelUpgradeSyncScreen(t *testing.T) {
	t.Run("enter waits for the check", func(t *testing.T) {
		got, cmd := contractModelPress(t, contractModelOn(t, ScreenUpgradeSync), "enter")
		if cmd != nil || got.OperationRunning || got.Screen != ScreenUpgradeSync {
			t.Errorf("enter before the check finished must do nothing")
		}
	})
	t.Run("enter runs upgrade then sync, even with nothing to upgrade", func(t *testing.T) {
		var order []string
		m := contractModelOn(t, ScreenUpgradeSync)
		m.UpdateCheckDone = true
		m.PendingSyncOverrides = &model.SyncOverrides{}
		m.UpgradeFn = func(_ context.Context, results []update.UpdateResult) upgrade.UpgradeReport {
			order = append(order, "upgrade")
			return upgrade.UpgradeReport{BackupID: "u"}
		}
		m.SyncDetailedFn = func(o *model.SyncOverrides) ([]string, []string, error) {
			if o != nil {
				t.Errorf("upgrade+sync must pass nil overrides")
			}
			order = append(order, "sync")
			return []string{"f"}, []string{"m"}, nil
		}
		got, cmd := contractModelPress(t, m, "enter")
		if !got.OperationRunning || got.OperationMode != "upgrade-sync" {
			t.Fatalf("running=%v mode=%q", got.OperationRunning, got.OperationMode)
		}
		msgs := contractModelDrain(cmd)
		if len(msgs) != 2 || !reflect.DeepEqual(order, []string{"upgrade", "sync"}) {
			t.Fatalf("messages=%v order=%v", msgs, order)
		}
		phase, okPhase := msgs[0].(UpgradePhaseCompletedMsg)
		synced, okSync := msgs[1].(SyncDoneMsg)
		if !okPhase || !okSync || phase.Report.BackupID != "u" || phase.Err != nil ||
			!reflect.DeepEqual(synced, SyncDoneMsg{Files: []string{"f"}, ManualActions: []string{"m"}}) {
			t.Errorf("messages = %+v", msgs)
		}
	})
	t.Run("missing functions are reported per phase", func(t *testing.T) {
		m := contractModelOn(t, ScreenUpgradeSync)
		m.UpdateCheckDone = true
		_, cmd := contractModelPress(t, m, "enter")
		msgs := contractModelDrain(cmd)
		if len(msgs) != 2 {
			t.Fatalf("messages = %v", msgs)
		}
		if err := msgs[0].(UpgradePhaseCompletedMsg).Err; err == nil || err.Error() != "upgrade function not configured" {
			t.Errorf("upgrade err = %v", err)
		}
		if err := msgs[1].(SyncDoneMsg).Err; err == nil || err.Error() != "sync function not configured" {
			t.Errorf("sync err = %v", err)
		}
		m.SyncFn = func(*model.SyncOverrides) ([]string, error) { return []string{"plain"}, nil }
		_, cmd = contractModelPress(t, m, "enter")
		if got := contractModelDrain(cmd)[1].(SyncDoneMsg); !reflect.DeepEqual(got, SyncDoneMsg{Files: []string{"plain"}}) {
			t.Errorf("plain sync message = %+v", got)
		}
	})
	t.Run("phase message keeps the operation running", func(t *testing.T) {
		m := contractModelOn(t, ScreenUpgradeSync)
		m.OperationRunning, m.UpdateCheckDone = true, true
		m.UpdateResults = []update.UpdateResult{contractModelAvailable("lsh", "")}
		got, cmd := contractModelSend(t, m, UpgradePhaseCompletedMsg{Report: upgrade.UpgradeReport{BackupID: "p"}})
		if !got.OperationRunning || got.UpgradeReport == nil || got.UpgradeReport.BackupID != "p" || got.UpdateResults != nil ||
			got.UpdateCheckDone || cmd == nil {
			t.Fatalf("state = %+v", got)
		}
		failed, cmd := contractModelSend(t, m, UpgradePhaseCompletedMsg{Err: contractModelErr})
		if !failed.OperationRunning || failed.UpgradeErr != contractModelErr || failed.UpgradeReport != nil || cmd == nil {
			t.Errorf("failure state = %+v", failed)
		}
		_, cmd = contractModelSend(t, m, UpgradePhaseCompletedMsg{Report: upgrade.UpgradeReport{ExitRequested: true}})
		if !contractModelIsQuit(cmd) {
			t.Errorf("ExitRequested must quit")
		}
		for _, screen := range []Screen{ScreenUpgrade, ScreenWelcome} {
			other := contractModelOn(t, screen)
			ignored, cmd := contractModelSend(t, other, UpgradePhaseCompletedMsg{Err: contractModelErr})
			if cmd != nil || ignored.UpgradeErr != nil {
				t.Errorf("screen %d handled UpgradePhaseCompletedMsg", screen)
			}
		}
	})
	t.Run("enter after any result returns to welcome", func(t *testing.T) {
		for _, setup := range []func(*Model){
			func(m *Model) { m.HasSyncRun = true },
			func(m *Model) { m.UpgradeReport = &upgrade.UpgradeReport{} },
			func(m *Model) { m.UpgradeErr = contractModelErr },
		} {
			m := contractModelOn(t, ScreenUpgradeSync)
			setup(&m)
			got, cmd := contractModelPress(t, m, "enter")
			if got.Screen != ScreenWelcome || cmd != nil || got.HasSyncRun || got.UpgradeReport != nil || got.UpgradeErr != nil {
				t.Errorf("not reset: %+v", got)
			}
		}
	})
}

// ─── model configuration ────────────────────────────────────────────────────

func TestContractModelConfigureModelsFlow(t *testing.T) {
	enter := func(t *testing.T) Model {
		m := contractModelWelcomeAt(t, contractModelNew(t), "Configure models")
		m, _ = contractModelPress(t, m, "enter")
		contractModelWantScreen(t, m, ScreenClaudeModelPicker)
		return m
	}
	t.Run("confirm queues a sync with the assignments", func(t *testing.T) {
		m := enter(t)
		m.HasSyncRun, m.SyncErr = true, contractModelErr
		m.Cursor = 12
		got, cmd := contractModelPress(t, m, "enter")
		contractModelWantScreen(t, got, ScreenSync)
		if cmd != nil || got.ModelConfigMode || got.HasSyncRun || got.SyncErr != nil || got.Cursor != 0 {
			t.Fatalf("state = mode %v hasSync %v", got.ModelConfigMode, got.HasSyncRun)
		}
		want := model.ClaudeDefaultAssignments()
		if !reflect.DeepEqual(got.Selection.ClaudePhaseAssignments, want) || len(got.Selection.ClaudeModelAssignments) != len(want) {
			t.Errorf("selection assignments = %v", got.Selection.ClaudePhaseAssignments)
		}
		o := got.PendingSyncOverrides
		if o == nil || !reflect.DeepEqual(o.TargetAgents, []model.AgentID{model.AgentClaudeCode}) ||
			!reflect.DeepEqual(o.ClaudePhaseAssignments, want) ||
			!reflect.DeepEqual(o.ClaudeModelAssignments, got.Selection.ClaudeModelAssignments) {
			t.Fatalf("overrides = %+v", o)
		}
		for phase, alias := range o.ClaudeModelAssignments {
			if want[phase].Model != alias {
				t.Errorf("legacy alias for %q = %q", phase, alias)
			}
		}
		// The queued overrides reach the sync function.
		var seen *model.SyncOverrides
		got.SyncFn = func(o *model.SyncOverrides) ([]string, error) { seen = o; return nil, nil }
		_, cmd = contractModelPress(t, got, "enter")
		contractModelDrain(cmd)
		if seen != o {
			t.Errorf("sync received %p, want the queued overrides", seen)
		}
	})
	t.Run("back row and esc return to welcome", func(t *testing.T) {
		m := enter(t)
		m.Cursor = 13
		got, cmd := contractModelPress(t, m, "enter")
		if got.Screen != ScreenWelcome || got.ModelConfigMode || cmd != nil || got.PendingSyncOverrides != nil {
			t.Errorf("back row: screen=%d mode=%v", got.Screen, got.ModelConfigMode)
		}
		got, cmd = contractModelPress(t, enter(t), "esc")
		if got.Screen != ScreenWelcome || got.ModelConfigMode || cmd != nil {
			t.Errorf("esc: screen=%d mode=%v", got.Screen, got.ModelConfigMode)
		}
	})
	t.Run("nested lists reset the cursor on every mode change", func(t *testing.T) {
		m := enter(t)
		m.Cursor = 3
		m, _ = contractModelPress(t, m, "enter")
		if m.ClaudeModelPicker.Mode != screens.ClaudeModeModelSelect || m.Cursor != 0 || m.Screen != ScreenClaudeModelPicker {
			t.Fatalf("after choosing a role: mode=%d cursor=%d", m.ClaudeModelPicker.Mode, m.Cursor)
		}
		if up, _ := contractModelPress(t, m, "up"); up.Cursor != 4 {
			t.Errorf("model list wraps over 5 rows, cursor=%d", up.Cursor)
		}
		m.Cursor = 1
		m, _ = contractModelPress(t, m, "enter")
		if m.ClaudeModelPicker.Mode != screens.ClaudeModeEffortSelect || m.Cursor != 0 {
			t.Fatalf("after choosing a model: mode=%d cursor=%d", m.ClaudeModelPicker.Mode, m.Cursor)
		}
		m.Cursor = 2
		back, _ := contractModelPress(t, m, "esc")
		if back.ClaudeModelPicker.Mode != screens.ClaudeModeModelSelect || back.Cursor != 0 || back.Screen != ScreenClaudeModelPicker || !back.ModelConfigMode {
			t.Errorf("esc in the effort list: mode=%d cursor=%d", back.ClaudeModelPicker.Mode, back.Cursor)
		}
		m, _ = contractModelPress(t, m, "enter")
		if m.ClaudeModelPicker.Mode != screens.ClaudeModePhaseList || m.Cursor != 0 || m.PendingSyncOverrides != nil {
			t.Errorf("after choosing an effort: mode=%d cursor=%d", m.ClaudeModelPicker.Mode, m.Cursor)
		}
	})
	t.Run("picker outside configure mode is not part of the install chain", func(t *testing.T) {
		m := contractModelOn(t, ScreenClaudeModelPicker)
		m.ClaudeModelPicker = screens.NewClaudeModelPickerStateFromPhaseAssignments(nil)
		m.Cursor = 12
		got, cmd := contractModelPress(t, m, "enter")
		if got.Screen != ScreenClaudeModelPicker || cmd != nil || got.PendingSyncOverrides != nil || got.Cursor != 12 ||
			!reflect.DeepEqual(got.Selection.ClaudePhaseAssignments, model.ClaudeDefaultAssignments()) {
			t.Errorf("confirm: screen=%d", got.Screen)
		}
		m.Cursor = 13
		if got, _ := contractModelPress(t, m, "enter"); got.Screen != ScreenClaudeModelPicker {
			t.Errorf("back row outside configure mode must stay, got screen %d", got.Screen)
		}
		if got, _ := contractModelPress(t, m, "esc"); got.Screen != ScreenDetection {
			t.Errorf("esc outside configure mode follows the static route, got screen %d", got.Screen)
		}
	})
}

// ─── install flow ───────────────────────────────────────────────────────────

func TestContractModelInstallNavigation(t *testing.T) {
	m := contractModelNew(t)
	m, _ = contractModelPress(t, m, "enter")
	contractModelWantScreen(t, m, ScreenDetection)

	if back, _ := contractModelPress(t, m, "esc"); back.Screen != ScreenWelcome {
		t.Errorf("esc on detection: screen=%d", back.Screen)
	}
	if back := contractModelKeys(t, m, "down", "enter"); back.Screen != ScreenWelcome {
		t.Errorf("Back on detection: screen=%d", back.Screen)
	}

	tree, cmd := contractModelPress(t, m, "enter")
	contractModelWantScreen(t, tree, ScreenDependencyTree)
	wantPlan, err := planner.NewResolver(planner.MVPGraph()).Resolve(m.Selection)
	if err != nil {
		t.Fatal(err)
	}
	if cmd != nil || !reflect.DeepEqual(tree.DependencyPlan, wantPlan) || tree.Err != nil || len(tree.DependencyPlan.Agents) == 0 {
		t.Fatalf("dependency plan = %+v err=%v", tree.DependencyPlan, tree.Err)
	}
	if back, _ := contractModelPress(t, tree, "esc"); back.Screen != ScreenDetection {
		t.Errorf("esc on the tree: screen=%d", back.Screen)
	}
	if back := contractModelKeys(t, tree, "down", "enter"); back.Screen != ScreenDetection || back.Cursor != 0 {
		t.Errorf("Back on the tree: screen=%d", back.Screen)
	}

	review, cmd := contractModelPress(t, tree, "enter")
	contractModelWantScreen(t, review, ScreenReview)
	if cmd != nil || !reflect.DeepEqual(review.Review, planner.BuildReviewPayload(tree.Selection, tree.DependencyPlan)) {
		t.Fatalf("review payload = %+v", review.Review)
	}
	if back, _ := contractModelPress(t, review, "esc"); back.Screen != ScreenDependencyTree {
		t.Errorf("esc on review: screen=%d", back.Screen)
	}
	if back := contractModelKeys(t, review, "down", "enter"); back.Screen != ScreenDependencyTree {
		t.Errorf("Back on review: screen=%d", back.Screen)
	}

	review.Err = contractModelErr
	review.SpinnerFrame = 5
	installing, cmd := contractModelPress(t, review, "enter")
	contractModelWantScreen(t, installing, ScreenInstalling)
	if cmd != nil || installing.Err != nil || installing.SpinnerFrame != 0 {
		t.Fatalf("install start: cmd=%v err=%v frame=%d", cmd != nil, installing.Err, installing.SpinnerFrame)
	}
	var labels []string
	for _, item := range installing.Progress.Items {
		labels = append(labels, item.Label)
	}
	wantLabels := []string{"prepare:check-dependencies", "prepare:backup-snapshot", "apply:rollback-restore"}
	for _, agent := range wantPlan.Agents {
		wantLabels = append(wantLabels, "agent:"+string(agent))
	}
	wantLabels = append(wantLabels, "community-tool:codegraph")
	for _, component := range wantPlan.OrderedComponents {
		wantLabels = append(wantLabels, "component:"+string(component))
	}
	if !reflect.DeepEqual(labels, wantLabels) {
		t.Fatalf("labels = %v, want %v", labels, wantLabels)
	}
	if installing.Progress.Current != 0 || installing.Progress.Items[0].Status != "running" ||
		!reflect.DeepEqual(installing.Progress.Logs, []string{"starting installation"}) {
		t.Fatalf("progress = %+v", installing.Progress)
	}

	// Without an executor every Enter completes the current step.
	step := installing
	for i := range wantLabels {
		contractModelWantScreen(t, step, ScreenInstalling)
		step, cmd = contractModelPress(t, step, "enter")
		if cmd != nil || step.Progress.Items[i].Status != "succeeded" {
			t.Fatalf("manual step %d: status=%q", i, step.Progress.Items[i].Status)
		}
	}
	contractModelWantScreen(t, step, ScreenComplete)
	if step.InstallReviewModePersisting {
		t.Errorf("manual stepping never saves review mode")
	}
	if back, _ := contractModelPress(t, step, "esc"); back.Screen != ScreenInstalling {
		t.Errorf("esc on complete: screen=%d", back.Screen)
	}
	if _, cmd := contractModelPress(t, step, "enter"); !contractModelIsQuit(cmd) {
		t.Errorf("enter on complete must quit")
	}
	if back, _ := contractModelPress(t, installing, "esc"); back.Screen != ScreenReview {
		t.Errorf("esc on an idle installing screen: screen=%d", back.Screen)
	}
}

func TestContractModelInstallFallbackLabelsAndPlanError(t *testing.T) {
	// Labels come from the plan even when it is empty: three fixed steps plus the community tools.
	m := contractModelOn(t, ScreenReview)
	m.Selection.CommunityTools = nil
	got, _ := contractModelPress(t, m, "enter")
	var labels []string
	for _, item := range got.Progress.Items {
		labels = append(labels, item.Label)
	}
	if !reflect.DeepEqual(labels, []string{"prepare:check-dependencies", "prepare:backup-snapshot", "apply:rollback-restore"}) {
		t.Errorf("labels = %v", labels)
	}

	bad := contractModelOn(t, ScreenDetection)
	bad.Selection.Components = []model.ComponentID{"no-such-component"}
	bad.DependencyPlan = planner.ResolvedPlan{Agents: []model.AgentID{model.AgentClaudeCode}}
	tree, _ := contractModelPress(t, bad, "enter")
	if _, err := planner.NewResolver(planner.MVPGraph()).Resolve(bad.Selection); err != nil {
		if tree.Screen != ScreenDependencyTree || tree.Err == nil || tree.Err.Error() != err.Error() || len(tree.DependencyPlan.Agents) != 0 {
			t.Errorf("plan failure: screen=%d err=%v plan=%+v", tree.Screen, tree.Err, tree.DependencyPlan)
		}
		tree.Screen = ScreenReview
		if view := tree.View(); !strings.HasSuffix(view, "\n\nError: "+err.Error()) {
			t.Errorf("review view must end with the error, got %q", view)
		}
	}
}

func TestContractModelInstallWithExecutor(t *testing.T) {
	stepErr := errors.New("step broke")
	var seen struct {
		selection model.Selection
		plan      planner.ResolvedPlan
		detection system.DetectionResult
	}
	result := pipeline.ExecutionResult{
		Prepare:       pipeline.StageResult{Steps: []pipeline.StepResult{{StepID: "prepare:check-dependencies", Status: pipeline.StepStatusSucceeded}}},
		Apply:         pipeline.StageResult{Steps: []pipeline.StepResult{{StepID: "agent:claude-code", Status: pipeline.StepStatusSucceeded}}},
		ManualActions: []string{"do x"},
	}
	m := contractModelOn(t, ScreenReview)
	m.DependencyPlan = planner.ResolvedPlan{Agents: []model.AgentID{model.AgentClaudeCode}}
	m.Detection = system.DetectionResult{Configs: []system.ConfigState{{Agent: "claude-code"}}}
	m.ExecuteFn = func(selection model.Selection, plan planner.ResolvedPlan, detection system.DetectionResult, onProgress pipeline.ProgressFunc) pipeline.ExecutionResult {
		seen.selection, seen.plan, seen.detection = selection, plan, detection
		onProgress(pipeline.ProgressEvent{StepID: "prepare:check-dependencies", Status: pipeline.StepStatusRunning})
		onProgress(pipeline.ProgressEvent{StepID: "prepare:check-dependencies", Status: pipeline.StepStatusSucceeded})
		onProgress(pipeline.ProgressEvent{StepID: "brew:pkg", Status: pipeline.StepStatusRunning})
		onProgress(pipeline.ProgressEvent{StepID: "brew:pkg", Status: pipeline.StepStatusFailed, Err: stepErr})
		onProgress(pipeline.ProgressEvent{StepID: "agent:claude-code", Status: pipeline.StepStatusSkipped})
		onProgress(pipeline.ProgressEvent{StepID: "", Status: pipeline.StepStatusRunning})
		return result
	}
	var setCalls []bool
	m.ReviewModeSetGlobalFn = func(_ context.Context, repo string, enabled bool) (reviewtransaction.RDDModeStatus, error) {
		if repo != "/contract/repo" {
			t.Errorf("repo = %q", repo)
		}
		setCalls = append(setCalls, enabled)
		return reviewtransaction.RDDModeStatus{Schema: "s"}, nil
	}

	running, cmd := contractModelPress(t, m, "enter")
	contractModelWantScreen(t, running, ScreenInstalling)
	if cmd == nil {
		t.Fatal("want pipeline and progress commands")
	}
	for _, key := range []string{"esc", "enter"} {
		if stay, c := contractModelPress(t, running, key); stay.Screen != ScreenInstalling || c != nil {
			t.Fatalf("%q while the pipeline runs must do nothing", key)
		}
	}
	// A message from another run is ignored.
	stale, c := contractModelSend(t, running, StepProgressMsg{RunID: 99, StepID: "agent:claude-code", Status: pipeline.StepStatusFailed})
	if c != nil || len(stale.Progress.Logs) != 1 {
		t.Fatalf("stale progress message was applied")
	}
	if stale, c := contractModelSend(t, running, PipelineDoneMsg{RunID: 99, Result: result}); c != nil || len(stale.Progress.Logs) != 1 {
		t.Fatalf("stale done message was applied")
	}

	msgs := contractModelDrain(cmd)
	if len(msgs) != 1 {
		t.Fatalf("start commands produced %v, want the first progress message only", msgs)
	}
	if !reflect.DeepEqual(seen.selection, m.Selection) || !reflect.DeepEqual(seen.plan, m.DependencyPlan) || !reflect.DeepEqual(seen.detection, m.Detection) {
		t.Errorf("executor arguments differ from the model")
	}
	var order []string
	current := running
	next := msgs[0]
	for i := 0; i < 20; i++ {
		progress, ok := next.(StepProgressMsg)
		if !ok {
			break
		}
		if progress.RunID != 1 {
			t.Fatalf("RunID = %d, want 1", progress.RunID)
		}
		order = append(order, progress.StepID+"/"+string(progress.Status))
		current, cmd = contractModelSend(t, current, progress)
		next = contractModelOne[tea.Msg](t, cmd)
	}
	wantOrder := []string{
		"prepare:check-dependencies/running", "prepare:check-dependencies/succeeded", "brew:pkg/running",
		"brew:pkg/failed", "agent:claude-code/skipped", "/running",
	}
	if !reflect.DeepEqual(order, wantOrder) {
		t.Fatalf("event order = %v", order)
	}
	wantLogs := []string{
		"starting installation",
		"running: prepare:check-dependencies",
		"done: prepare:check-dependencies",
		"running: brew:pkg",
		"FAILED: brew:pkg — step broke",
		"skipped: agent:claude-code — unsupported",
	}
	if !reflect.DeepEqual(current.Progress.Logs, wantLogs) {
		t.Fatalf("logs = %q", current.Progress.Logs)
	}
	last := current.Progress.Items[len(current.Progress.Items)-1]
	if last != (ProgressItem{Label: "brew:pkg", Status: "failed", Nested: true}) {
		t.Fatalf("nested item = %+v", last)
	}

	done, ok := next.(PipelineDoneMsg)
	if !ok || done.RunID != 1 || !reflect.DeepEqual(done.Result, result) {
		t.Fatalf("final message = %#v", next)
	}
	finished, cmd := contractModelSend(t, current, done)
	if !finished.InstallReviewModePersisting || finished.InstallReviewModePersistErr != nil || !reflect.DeepEqual(finished.Execution, result) {
		t.Fatalf("after the pipeline: persisting=%v", finished.InstallReviewModePersisting)
	}
	wantItems := []ProgressItem{
		{Label: "prepare:check-dependencies", Status: "succeeded"},
		{Label: "agent:claude-code", Status: "succeeded"},
		{Label: "brew:pkg", Status: "failed", Nested: true},
	}
	if !reflect.DeepEqual(finished.Progress.Items, wantItems) || finished.Progress.Current != 2 {
		t.Fatalf("rebuilt items = %+v current=%d", finished.Progress.Items, finished.Progress.Current)
	}
	wantLogs = append(wantLogs, "pipeline completed successfully", "enabling global review mode")
	if !reflect.DeepEqual(finished.Progress.Logs, wantLogs) {
		t.Fatalf("logs = %q", finished.Progress.Logs)
	}
	for _, key := range []string{"esc", "enter"} {
		if stay, c := contractModelPress(t, finished, key); stay.Screen != ScreenInstalling || c != nil {
			t.Fatalf("%q while review mode is being saved must do nothing", key)
		}
	}
	// The same run cannot finish twice.
	if again, c := contractModelSend(t, finished, done); c != nil || len(again.Progress.Logs) != len(wantLogs) {
		t.Fatalf("a repeated done message was applied")
	}

	persisted := contractModelOne[InstallReviewModePersistedMsg](t, cmd)
	if persisted.Err != nil || persisted.Status.Schema != "s" || !reflect.DeepEqual(setCalls, []bool{true}) {
		t.Fatalf("persist message = %+v calls=%v", persisted, setCalls)
	}
	saved, cmd := contractModelSend(t, finished, persisted)
	if cmd != nil || saved.InstallReviewModePersisting || saved.InstallReviewModePersistErr != nil ||
		!reflect.DeepEqual(saved.Execution.ManualActions, []string{"do x"}) {
		t.Fatalf("after saving: %+v", saved.Execution.ManualActions)
	}
	complete, cmd := contractModelPress(t, saved, "enter")
	if complete.Screen != ScreenComplete || cmd != nil {
		t.Fatalf("enter after everything finished: screen=%d", complete.Screen)
	}

	failedSave, _ := contractModelSend(t, finished, InstallReviewModePersistedMsg{Err: contractModelErr})
	if failedSave.InstallReviewModePersisting || failedSave.InstallReviewModePersistErr != contractModelErr {
		t.Fatalf("failed save state")
	}
	if got := failedSave.Progress.Logs[len(failedSave.Progress.Logs)-1]; got != "FAILED: save global review mode — contract boom" {
		t.Errorf("log = %q", got)
	}
	wantActions := []string{"do x", "review mode was not saved. Retry with `lsh review mode enable --scope global`."}
	if !reflect.DeepEqual(failedSave.Execution.ManualActions, wantActions) {
		t.Errorf("manual actions = %q", failedSave.Execution.ManualActions)
	}
	// A second install gets the next run identifier.
	saved.Screen = ScreenReview
	_, cmd = contractModelPress(t, saved, "enter")
	if first := contractModelDrain(cmd)[0].(StepProgressMsg); first.RunID != 2 {
		t.Errorf("second run id = %d", first.RunID)
	}
}

func TestContractModelStepProgressWithoutRun(t *testing.T) {
	// Progress.Items is a slice shared between model copies, so every case
	// starts from a fresh progress state.
	fresh := func() Model {
		m := contractModelOn(t, ScreenInstalling)
		m.Progress = NewProgressState([]string{"a", "b"})
		return m
	}
	cases := []struct {
		msg        StepProgressMsg
		wantStatus string
		wantLog    string
	}{
		{StepProgressMsg{StepID: "a", Status: pipeline.StepStatusRunning}, "running", "running: a"},
		{StepProgressMsg{StepID: "a", Status: pipeline.StepStatusSucceeded}, "succeeded", "done: a"},
		{StepProgressMsg{StepID: "a", Status: pipeline.StepStatusSkipped}, "skipped", "skipped: a — unsupported"},
		{StepProgressMsg{StepID: "a", Status: pipeline.StepStatusSkipped, Err: errors.New("why")}, "skipped", "skipped: a — why"},
		{StepProgressMsg{StepID: "a", Status: pipeline.StepStatusFailed}, "failed", "FAILED: a — unknown error"},
		{StepProgressMsg{StepID: "a", Status: pipeline.StepStatusFailed, Err: errors.New("bad")}, "failed", "FAILED: a — bad"},
		{StepProgressMsg{StepID: "a", Status: pipeline.StepStatusRolledBack}, "pending", ""},
		{StepProgressMsg{StepID: "a", Status: pipeline.StepStatusPending}, "pending", ""},
	}
	for _, tc := range cases {
		got, cmd := contractModelSend(t, fresh(), tc.msg)
		if cmd != nil {
			t.Errorf("%+v: a model without a run must not schedule a progress read", tc.msg)
		}
		if got.Progress.Items[0].Status != tc.wantStatus {
			t.Errorf("%+v: status = %q, want %q", tc.msg, got.Progress.Items[0].Status, tc.wantStatus)
		}
		var wantLogs []string
		if tc.wantLog != "" {
			wantLogs = []string{tc.wantLog}
		}
		if !reflect.DeepEqual(got.Progress.Logs, wantLogs) {
			t.Errorf("%+v: logs = %q", tc.msg, got.Progress.Logs)
		}
	}
	nested, _ := contractModelSend(t, fresh(), StepProgressMsg{StepID: "new", Status: pipeline.StepStatusPending})
	if len(nested.Progress.Items) != 3 || nested.Progress.Items[2] != (ProgressItem{Label: "new", Status: "pending", Nested: true}) {
		t.Errorf("unknown step = %+v", nested.Progress.Items)
	}
	empty, _ := contractModelSend(t, fresh(), StepProgressMsg{Status: pipeline.StepStatusFailed})
	if len(empty.Progress.Items) != 2 || empty.Progress.Logs != nil {
		t.Errorf("an empty step id must be dropped")
	}
	withRunID, _ := contractModelSend(t, fresh(), StepProgressMsg{RunID: 1, StepID: "a", Status: pipeline.StepStatusSucceeded})
	if withRunID.Progress.Items[0].Status != "pending" {
		t.Errorf("a run id without an active run must be dropped")
	}
	other := fresh()
	other.Screen = ScreenWelcome
	ignored, _ := contractModelSend(t, other, StepProgressMsg{StepID: "a", Status: pipeline.StepStatusSucceeded})
	if ignored.Progress.Items[0].Status != "pending" {
		t.Errorf("progress outside the installing screen must be dropped")
	}
}

func TestContractModelPipelineDoneWithoutRun(t *testing.T) {
	failure := pipeline.ExecutionResult{
		Prepare: pipeline.StageResult{Steps: []pipeline.StepResult{
			{StepID: "p1", Status: pipeline.StepStatusFailed, Err: errors.New("p1 broke")},
			{StepID: "p2", Status: pipeline.StepStatusFailed},
		}},
		Apply:    pipeline.StageResult{Steps: []pipeline.StepResult{{StepID: "a1", Status: pipeline.StepStatusFailed, Err: errors.New("a1 broke")}}},
		Rollback: pipeline.StageResult{Steps: []pipeline.StepResult{{StepID: "r1", Status: pipeline.StepStatusFailed, Err: errors.New("r1 broke")}}},
		Err:      errors.New("overall"),
	}
	m := contractModelOn(t, ScreenInstalling)
	m.Progress = ProgressState{
		Items: []ProgressItem{{Label: "p1", Status: "running", Nested: true}, {Label: "plain", Status: "running"}, {Label: "nested", Status: "running", Nested: true}},
		Logs:  []string{"earlier"},
	}
	got, cmd := contractModelSend(t, m, PipelineDoneMsg{Result: failure})
	if cmd != nil || got.InstallReviewModePersisting {
		t.Fatalf("a failed pipeline must not save review mode")
	}
	wantItems := []ProgressItem{
		{Label: "p1", Status: "failed"}, {Label: "p2", Status: "failed"}, {Label: "a1", Status: "failed"}, {Label: "r1", Status: "failed"},
		{Label: "nested", Status: "running", Nested: true},
	}
	if !reflect.DeepEqual(got.Progress.Items, wantItems) {
		t.Errorf("items = %+v", got.Progress.Items)
	}
	wantLogs := []string{"earlier", "FAILED: p1 — p1 broke", "FAILED: a1 — a1 broke", "pipeline completed with errors"}
	if !reflect.DeepEqual(got.Progress.Logs, wantLogs) {
		t.Errorf("logs = %q", got.Progress.Logs)
	}
	if !reflect.DeepEqual(got.Execution, failure) {
		t.Errorf("Execution not stored")
	}
	done, _ := contractModelPress(t, got, "enter")
	contractModelWantScreen(t, done, ScreenComplete)

	// The done message is not tied to the installing screen.
	elsewhere, cmd := contractModelSend(t, contractModelOn(t, ScreenWelcome), PipelineDoneMsg{})
	if cmd == nil || !elsewhere.InstallReviewModePersisting || elsewhere.Screen != ScreenWelcome {
		t.Errorf("done message on another screen: persisting=%v", elsewhere.InstallReviewModePersisting)
	}
	// ...but the save result is.
	stuck, _ := contractModelSend(t, elsewhere, InstallReviewModePersistedMsg{})
	if !stuck.InstallReviewModePersisting {
		t.Errorf("the save result outside the installing screen must be dropped")
	}
}

func TestContractModelInstallReviewModePersistCommandErrors(t *testing.T) {
	m := contractModelOn(t, ScreenInstalling)
	m.ReviewModeCwdFn = func() (string, error) { return "", contractModelErr }
	_, cmd := contractModelSend(t, m, PipelineDoneMsg{})
	if msg := contractModelOne[InstallReviewModePersistedMsg](t, cmd); msg.Err != contractModelErr {
		t.Errorf("cwd failure = %+v", msg)
	}
	m = contractModelOn(t, ScreenInstalling)
	m.ReviewModeSetGlobalFn = nil
	_, cmd = contractModelSend(t, m, PipelineDoneMsg{})
	msg := contractModelOne[InstallReviewModePersistedMsg](t, cmd)
	if msg.Err == nil || msg.Err.Error() != "review mode update is not available in this build" {
		t.Errorf("missing setter = %+v", msg)
	}
	m = contractModelOn(t, ScreenInstalling)
	m.ReviewModeSetGlobalFn = func(context.Context, string, bool) (reviewtransaction.RDDModeStatus, error) {
		return reviewtransaction.RDDModeStatus{Schema: "partial"}, contractModelErr
	}
	_, cmd = contractModelSend(t, m, PipelineDoneMsg{})
	if msg := contractModelOne[InstallReviewModePersistedMsg](t, cmd); msg.Err != contractModelErr || msg.Status.Schema != "partial" {
		t.Errorf("setter failure = %+v", msg)
	}
}

// ─── backups ────────────────────────────────────────────────────────────────

func TestContractModelBackupListNavigation(t *testing.T) {
	m := contractModelOn(t, ScreenBackups)
	m.Backups = contractModelBackups(12)

	if up, _ := contractModelPress(t, m, "up"); up.Cursor != 0 || up.BackupScroll != 0 {
		t.Errorf("up at the top must not wrap, cursor=%d", up.Cursor)
	}
	for i := 1; i <= 12; i++ {
		key := "down"
		if i%2 == 0 {
			key = "j"
		}
		m, _ = contractModelPress(t, m, key)
		wantScroll := 0
		if i >= screens.BackupMaxVisible {
			wantScroll = i - screens.BackupMaxVisible + 1
		}
		if m.Cursor != i || m.BackupScroll != wantScroll {
			t.Fatalf("after %d downs: cursor=%d scroll=%d, want scroll %d", i, m.Cursor, m.BackupScroll, wantScroll)
		}
	}
	if down, _ := contractModelPress(t, m, "down"); down.Cursor != 12 || down.BackupScroll != 3 {
		t.Errorf("down on the Back row must not wrap, cursor=%d scroll=%d", down.Cursor, down.BackupScroll)
	}
	for i := 11; i >= 0; i-- {
		key := "up"
		if i%2 == 0 {
			key = "k"
		}
		m, _ = contractModelPress(t, m, key)
		wantScroll := 3
		if i < 3 {
			wantScroll = i
		}
		if m.Cursor != i || m.BackupScroll != wantScroll {
			t.Fatalf("going up to %d: cursor=%d scroll=%d, want scroll %d", i, m.Cursor, m.BackupScroll, wantScroll)
		}
	}

	empty := contractModelOn(t, ScreenBackups)
	if got := contractModelKeys(t, empty, "down", "up"); got.Cursor != 0 {
		t.Errorf("empty list cursor = %d", got.Cursor)
	}
	if got, _ := contractModelPress(t, empty, "enter"); got.Screen != ScreenWelcome {
		t.Errorf("Back row of an empty list: screen=%d", got.Screen)
	}
	if got, _ := contractModelPress(t, empty, "esc"); got.Screen != ScreenWelcome {
		t.Errorf("esc on backups: screen=%d", got.Screen)
	}
}

func TestContractModelBackupListActions(t *testing.T) {
	list := contractModelBackups(3)
	base := contractModelOn(t, ScreenBackups)
	base.Backups = list
	base.Cursor = 1

	restore, cmd := contractModelPress(t, base, "enter")
	if restore.Screen != ScreenRestoreConfirm || cmd != nil || restore.SelectedBackup.ID != "bb" || restore.Cursor != 0 {
		t.Errorf("enter on a backup: screen=%d selected=%q", restore.Screen, restore.SelectedBackup.ID)
	}
	rename, _ := contractModelPress(t, base, "r")
	if rename.Screen != ScreenRenameBackup || rename.SelectedBackup.ID != "bb" || rename.BackupRenameText != "déscb" || rename.BackupRenamePos != 5 {
		t.Errorf("r: screen=%d text=%q pos=%d", rename.Screen, rename.BackupRenameText, rename.BackupRenamePos)
	}
	remove, _ := contractModelPress(t, base, "d")
	if remove.Screen != ScreenDeleteConfirm || remove.SelectedBackup.ID != "bb" {
		t.Errorf("d: screen=%d", remove.Screen)
	}

	onBack := base
	onBack.Cursor = 3
	for _, key := range []string{"r", "d", "p"} {
		onBack.TogglePinFn = func(backup.Manifest) error { t.Error("pin on the Back row"); return nil }
		got, cmd := contractModelPress(t, onBack, key)
		if got.Screen != ScreenBackups || cmd != nil || got.Cursor != 3 {
			t.Errorf("key %q on the Back row must do nothing", key)
		}
	}

	t.Run("pin", func(t *testing.T) {
		var pinned []string
		refreshed := contractModelBackups(1)
		m := base
		m.PinErr = contractModelErr
		m.TogglePinFn = func(manifest backup.Manifest) error { pinned = append(pinned, manifest.ID); return nil }
		m.ListBackupsFn = func() []backup.Manifest { return refreshed }
		got, cmd := contractModelPress(t, m, "p")
		if cmd != nil || got.PinErr != nil || !reflect.DeepEqual(pinned, []string{"bb"}) || len(got.Backups) != 1 ||
			got.Screen != ScreenBackups || got.Cursor != 1 {
			t.Errorf("pin: err=%v pinned=%v backups=%d cursor=%d", got.PinErr, pinned, len(got.Backups), got.Cursor)
		}

		m.TogglePinFn = func(backup.Manifest) error { return contractModelErr }
		m.ListBackupsFn = func() []backup.Manifest { t.Error("list refreshed after a failed pin"); return nil }
		failed, _ := contractModelPress(t, m, "p")
		if failed.PinErr != contractModelErr || len(failed.Backups) != 3 {
			t.Errorf("failed pin: err=%v backups=%d", failed.PinErr, len(failed.Backups))
		}

		m.TogglePinFn, m.ListBackupsFn = nil, nil
		noop, _ := contractModelPress(t, m, "p")
		if noop.PinErr != nil || len(noop.Backups) != 3 {
			t.Errorf("pin without functions: err=%v", noop.PinErr)
		}
	})
}

func TestContractModelRestoreFlow(t *testing.T) {
	selected := backup.Manifest{ID: "sel"}
	confirm := func(t *testing.T) Model {
		m := contractModelOn(t, ScreenRestoreConfirm)
		m.SelectedBackup = selected
		return m
	}
	t.Run("cancel and esc", func(t *testing.T) {
		if got := contractModelKeys(t, confirm(t), "down", "enter"); got.Screen != ScreenBackups {
			t.Errorf("cancel: screen=%d", got.Screen)
		}
		if got, _ := contractModelPress(t, confirm(t), "esc"); got.Screen != ScreenBackups {
			t.Errorf("esc: screen=%d", got.Screen)
		}
	})
	t.Run("restore success and failure", func(t *testing.T) {
		for _, restoreErr := range []error{nil, contractModelErr} {
			var got backup.Manifest
			m := confirm(t)
			m.RestoreErr = errors.New("old")
			m.RestoreFn = func(manifest backup.Manifest) error { got = manifest; return restoreErr }
			running, cmd := contractModelPress(t, m, "enter")
			if !running.OperationRunning || running.Screen != ScreenRestoreConfirm {
				t.Fatalf("restore must run behind the confirm screen")
			}
			msg := contractModelOne[BackupRestoreMsg](t, cmd)
			if msg.Err != restoreErr || got.ID != "sel" {
				t.Fatalf("message = %+v manifest=%q", msg, got.ID)
			}
			result, cmd := contractModelSend(t, running, msg)
			if result.Screen != ScreenRestoreResult || result.OperationRunning || result.RestoreErr != restoreErr || cmd != nil {
				t.Fatalf("result: screen=%d err=%v", result.Screen, result.RestoreErr)
			}
			refreshed := contractModelBackups(2)
			result.ListBackupsFn = func() []backup.Manifest { return refreshed }
			result.DeleteErr = contractModelErr
			for _, key := range []string{"enter", "esc"} {
				back, cmd := contractModelPress(t, result, key)
				if back.Screen != ScreenBackups || cmd != nil || len(back.Backups) != 2 || back.DeleteErr != contractModelErr || back.RestoreErr != restoreErr {
					t.Errorf("%q on the restore result: screen=%d backups=%d", key, back.Screen, len(back.Backups))
				}
			}
		}
	})
	t.Run("message elsewhere is dropped", func(t *testing.T) {
		for _, screen := range []Screen{ScreenBackups, ScreenRestoreResult, ScreenWelcome} {
			m := contractModelOn(t, screen)
			m.OperationRunning = true
			got, _ := contractModelSend(t, m, BackupRestoreMsg{Err: contractModelErr})
			if got.Screen != screen || got.RestoreErr != nil || !got.OperationRunning {
				t.Errorf("screen %d handled BackupRestoreMsg", screen)
			}
		}
	})
	t.Run("no restore function", func(t *testing.T) {
		got, cmd := contractModelPress(t, confirm(t), "enter")
		if got.Screen != ScreenRestoreConfirm || cmd != nil || got.OperationRunning || got.Err == nil || got.Err.Error() != "restore not available" {
			t.Errorf("screen=%d err=%v running=%v", got.Screen, got.Err, got.OperationRunning)
		}
	})
}

func TestContractModelDeleteFlow(t *testing.T) {
	confirm := func(t *testing.T) Model {
		m := contractModelOn(t, ScreenDeleteConfirm)
		m.SelectedBackup = backup.Manifest{ID: "sel"}
		return m
	}
	if got := contractModelKeys(t, confirm(t), "down", "enter"); got.Screen != ScreenBackups {
		t.Errorf("cancel: screen=%d", got.Screen)
	}
	if got, _ := contractModelPress(t, confirm(t), "esc"); got.Screen != ScreenBackups {
		t.Errorf("esc: screen=%d", got.Screen)
	}
	for _, deleteErr := range []error{nil, contractModelErr} {
		var deleted []string
		m := confirm(t)
		m.DeleteBackupFn = func(manifest backup.Manifest) error { deleted = append(deleted, manifest.ID); return deleteErr }
		result, cmd := contractModelPress(t, m, "enter")
		if result.Screen != ScreenDeleteResult || cmd != nil || result.DeleteErr != deleteErr || !reflect.DeepEqual(deleted, []string{"sel"}) {
			t.Fatalf("delete: screen=%d err=%v deleted=%v", result.Screen, result.DeleteErr, deleted)
		}
		result.ListBackupsFn = func() []backup.Manifest { return contractModelBackups(1) }
		for _, key := range []string{"enter", "esc"} {
			back, _ := contractModelPress(t, result, key)
			if back.Screen != ScreenBackups || back.DeleteErr != nil || len(back.Backups) != 1 {
				t.Errorf("%q on the delete result: screen=%d err=%v", key, back.Screen, back.DeleteErr)
			}
		}
	}
	// Without a delete function the result screen is still shown, and an older error survives.
	m := confirm(t)
	m.DeleteErr = contractModelErr
	got, _ := contractModelPress(t, m, "enter")
	if got.Screen != ScreenDeleteResult || got.DeleteErr != contractModelErr {
		t.Errorf("no delete function: screen=%d err=%v", got.Screen, got.DeleteErr)
	}
}

func TestContractModelRenameInput(t *testing.T) {
	start := func(t *testing.T) Model {
		m := contractModelOn(t, ScreenBackups)
		m.Backups = []backup.Manifest{{ID: "one", Description: "añb"}}
		m, _ = contractModelPress(t, m, "r")
		contractModelWantScreen(t, m, ScreenRenameBackup)
		return m
	}
	m := start(t)
	steps := []struct {
		key  tea.KeyMsg
		text string
		pos  int
	}{
		{contractModelKey("right"), "añb", 3},
		{contractModelKey("left"), "añb", 2},
		{contractModelKey("q"), "añqb", 3},
		{contractModelKey("j"), "añqjb", 4},
		{contractModelKey("ctrl+c"), "añqjb", 4},
		{contractModelKey(" "), "añqjb", 4},
		{contractModelKey("up"), "añqjb", 4},
		{tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("é x")}, "añqjé xb", 7},
		{contractModelKey("backspace"), "añqjé b", 6},
		{contractModelKey("left"), "añqjé b", 5},
		{contractModelKey("left"), "añqjé b", 4},
		{contractModelKey("left"), "añqjé b", 3},
		{contractModelKey("left"), "añqjé b", 2},
		{contractModelKey("backspace"), "aqjé b", 1},
		{contractModelKey("backspace"), "qjé b", 0},
		{contractModelKey("backspace"), "qjé b", 0},
		{contractModelKey("left"), "qjé b", 0},
		{contractModelKey("Z"), "Zqjé b", 1},
	}
	for i, step := range steps {
		var cmd tea.Cmd
		m, cmd = contractModelSend(t, m, step.key)
		if m.BackupRenameText != step.text || m.BackupRenamePos != step.pos || cmd != nil || m.Screen != ScreenRenameBackup {
			t.Fatalf("step %d (%q): text=%q pos=%d, want %q/%d", i, step.key.String(), m.BackupRenameText, m.BackupRenamePos, step.text, step.pos)
		}
	}

	var renamed []string
	m.RenameBackupFn = func(manifest backup.Manifest, description string) error {
		renamed = append(renamed, manifest.ID+"="+description)
		return contractModelErr
	}
	m.ListBackupsFn = func() []backup.Manifest { return contractModelBackups(2) }
	saved, cmd := contractModelPress(t, m, "enter")
	if saved.Screen != ScreenBackups || cmd != nil || !reflect.DeepEqual(renamed, []string{"one=Zqjé b"}) || len(saved.Backups) != 2 || saved.Cursor != 0 {
		t.Errorf("enter: screen=%d renamed=%v backups=%d", saved.Screen, renamed, len(saved.Backups))
	}

	renamed = nil
	cancelled, _ := contractModelPress(t, m, "esc")
	if cancelled.Screen != ScreenBackups || renamed != nil || len(cancelled.Backups) != 1 {
		t.Errorf("esc: screen=%d renamed=%v", cancelled.Screen, renamed)
	}

	bare := start(t)
	if got, _ := contractModelPress(t, bare, "enter"); got.Screen != ScreenBackups || len(got.Backups) != 1 {
		t.Errorf("enter without functions: screen=%d", got.Screen)
	}
}

// ─── review store reset ─────────────────────────────────────────────────────

func TestContractModelReviewStoreResetFlow(t *testing.T) {
	open := func(t *testing.T, survey ReviewStoreResetFunc) (Model, tea.Cmd) {
		m := contractModelWelcomeAt(t, contractModelNew(t), "Reset review store")
		m.ReviewStoreResetSurveyFn = survey
		m.ReviewStoreResetReport = reviewtransaction.StoreResetReport{Schema: "stale"}
		m.ReviewStoreResetErr, m.ReviewStoreResetSurveyErr = contractModelErr, contractModelErr
		return contractModelPress(t, m, "enter")
	}
	removable := contractModelRemovableReport()

	t.Run("survey with removable state", func(t *testing.T) {
		m, cmd := open(t, func() (reviewtransaction.StoreResetReport, error) { return removable, nil })
		if m.Screen != ScreenReviewStoreResetConfirm || !m.OperationRunning || m.ReviewStoreResetReport.Schema != "" ||
			m.ReviewStoreResetErr != nil || m.ReviewStoreResetSurveyErr != nil {
			t.Fatalf("entry state = %+v", m)
		}
		surveyed := contractModelOne[ReviewStoreResetSurveyedMsg](t, cmd)
		if surveyed.Err != nil || !reflect.DeepEqual(surveyed.Report, removable) {
			t.Fatalf("survey message = %+v", surveyed)
		}
		ready, cmd := contractModelSend(t, m, surveyed)
		if cmd != nil || ready.OperationRunning || ready.Cursor != 1 || !reflect.DeepEqual(ready.ReviewStoreResetReport, removable) {
			t.Fatalf("ready: cursor=%d running=%v", ready.Cursor, ready.OperationRunning)
		}

		cancelled, cmd := contractModelPress(t, ready, "enter")
		if cancelled.Screen != ScreenWelcome || cmd != nil || cancelled.ReviewStoreResetReport.Schema != "" {
			t.Errorf("cancel: screen=%d report=%+v", cancelled.Screen, cancelled.ReviewStoreResetReport)
		}
		escaped, _ := contractModelPress(t, ready, "esc")
		if escaped.Screen != ScreenWelcome || !reflect.DeepEqual(escaped.ReviewStoreResetReport, removable) {
			t.Errorf("esc: screen=%d", escaped.Screen)
		}

		result := reviewtransaction.StoreResetReport{Schema: "done", RemovedFiles: 2}
		ready.ReviewStoreResetFn = func() (reviewtransaction.StoreResetReport, error) { return result, contractModelErr }
		ready, _ = contractModelPress(t, ready, "up")
		deleting, cmd := contractModelPress(t, ready, "enter")
		if !deleting.OperationRunning || deleting.Screen != ScreenReviewStoreResetConfirm {
			t.Fatalf("delete must run behind the confirm screen")
		}
		done := contractModelOne[ReviewStoreResetDoneMsg](t, cmd)
		if done.Err != contractModelErr || !reflect.DeepEqual(done.Report, result) {
			t.Fatalf("done message = %+v", done)
		}
		shown, cmd := contractModelSend(t, deleting, done)
		if shown.Screen != ScreenReviewStoreResetResult || cmd != nil || shown.OperationRunning || shown.ReviewStoreResetErr != contractModelErr ||
			!reflect.DeepEqual(shown.ReviewStoreResetReport, result) {
			t.Fatalf("result state = %+v", shown)
		}
		home, _ := contractModelPress(t, shown, "enter")
		if home.Screen != ScreenWelcome || home.ReviewStoreResetErr != nil || home.ReviewStoreResetReport.Schema != "" {
			t.Errorf("enter on the result: screen=%d err=%v", home.Screen, home.ReviewStoreResetErr)
		}
		escapedResult, _ := contractModelPress(t, shown, "esc")
		if escapedResult.Screen != ScreenWelcome || escapedResult.ReviewStoreResetErr != contractModelErr {
			t.Errorf("esc on the result: screen=%d err=%v", escapedResult.Screen, escapedResult.ReviewStoreResetErr)
		}
	})
	t.Run("survey failure and nothing to remove offer only Back", func(t *testing.T) {
		for _, surveyed := range []ReviewStoreResetSurveyedMsg{
			{Err: contractModelErr},
			{Report: reviewtransaction.StoreResetReport{Schema: "s"}},
			{Report: reviewtransaction.StoreResetReport{
				Schema:    "s",
				Removable: removable.Removable,
				InFlight:  []reviewtransaction.StoreResetLineage{{LineageID: "open"}},
			}},
		} {
			m, _ := open(t, nil)
			m.ReviewStoreResetFn = func() (reviewtransaction.StoreResetReport, error) {
				t.Error("reset ran without a Delete option")
				return reviewtransaction.StoreResetReport{}, nil
			}
			ready, _ := contractModelSend(t, m, surveyed)
			if ready.Cursor != 0 || ready.ReviewStoreResetSurveyErr != surveyed.Err {
				t.Fatalf("cursor=%d err=%v", ready.Cursor, ready.ReviewStoreResetSurveyErr)
			}
			got, cmd := contractModelPress(t, ready, "enter")
			if got.Screen != ScreenWelcome || cmd != nil || got.ReviewStoreResetSurveyErr != nil {
				t.Errorf("Back: screen=%d", got.Screen)
			}
		}
	})
	t.Run("missing functions", func(t *testing.T) {
		m, cmd := open(t, nil)
		surveyed := contractModelOne[ReviewStoreResetSurveyedMsg](t, cmd)
		if surveyed.Err == nil || surveyed.Err.Error() != "review store survey is not available in this build" {
			t.Errorf("survey err = %v", surveyed.Err)
		}
		m, _ = contractModelSend(t, m, ReviewStoreResetSurveyedMsg{Report: removable})
		m.Cursor = 0
		_, cmd = contractModelPress(t, m, "enter")
		done := contractModelOne[ReviewStoreResetDoneMsg](t, cmd)
		if done.Err == nil || done.Err.Error() != "review store reset is not available in this build" {
			t.Errorf("reset err = %v", done.Err)
		}
	})
	t.Run("survey message elsewhere is dropped, done message never is", func(t *testing.T) {
		for _, screen := range []Screen{ScreenWelcome, ScreenBackups, ScreenReviewStoreResetResult} {
			m := contractModelOn(t, screen)
			m.OperationRunning = true
			m.Cursor = 0
			got, _ := contractModelSend(t, m, ReviewStoreResetSurveyedMsg{Report: removable})
			if !got.OperationRunning || got.ReviewStoreResetReport.Schema != "" || got.Cursor != 0 {
				t.Errorf("screen %d handled the survey message", screen)
			}
			moved, cmd := contractModelSend(t, m, ReviewStoreResetDoneMsg{Report: removable, Err: contractModelErr})
			if moved.Screen != ScreenReviewStoreResetResult || moved.OperationRunning || moved.ReviewStoreResetErr != contractModelErr || cmd != nil {
				t.Errorf("screen %d: the done message must always show the result", screen)
			}
		}
	})
}

// ─── review mode ────────────────────────────────────────────────────────────

func TestContractModelReviewModeFlow(t *testing.T) {
	on := reviewtransaction.RDDModeStatus{Schema: "s", Global: reviewtransaction.RDDModeOn}
	off := reviewtransaction.RDDModeStatus{Schema: "s", Global: reviewtransaction.RDDModeOff}
	open := func(t *testing.T, mutate func(*Model)) (Model, tea.Cmd) {
		m := contractModelWelcomeAt(t, contractModelNew(t), "Receipt-Driven Development")
		m.ReviewModeStatus, m.ReviewModeErr = on, contractModelErr
		if mutate != nil {
			mutate(&m)
		}
		return contractModelPress(t, m, "enter")
	}

	t.Run("load then toggle", func(t *testing.T) {
		for _, current := range []reviewtransaction.RDDModeStatus{on, off} {
			var gotRepo string
			var gotEnabled []bool
			m, cmd := open(t, func(m *Model) {
				m.ReviewModeStatusFn = func(_ context.Context, repo string) (reviewtransaction.RDDModeStatus, error) {
					gotRepo = repo
					return current, nil
				}
				m.ReviewModeSetGlobalFn = func(_ context.Context, repo string, enabled bool) (reviewtransaction.RDDModeStatus, error) {
					gotEnabled = append(gotEnabled, enabled)
					return off, nil
				}
			})
			if m.Screen != ScreenReviewMode || !m.OperationRunning || m.ReviewModeErr != nil || m.ReviewModeStatus.Schema != "" {
				t.Fatalf("entry state = %+v", m.ReviewModeStatus)
			}
			loaded := contractModelOne[ReviewModeLoadedMsg](t, cmd)
			if loaded.Err != nil || loaded.Status != current || gotRepo != "/contract/repo" {
				t.Fatalf("load message = %+v repo=%q", loaded, gotRepo)
			}
			ready, cmd := contractModelSend(t, m, loaded)
			if cmd != nil || ready.OperationRunning || ready.ReviewModeStatus != current || ready.Cursor != 0 {
				t.Fatalf("ready state = %+v", ready.ReviewModeStatus)
			}
			if back := contractModelKeys(t, ready, "down", "enter"); back.Screen != ScreenWelcome || back.ReviewModeStatus != current {
				t.Errorf("Back: screen=%d", back.Screen)
			}
			if back, _ := contractModelPress(t, ready, "esc"); back.Screen != ScreenWelcome {
				t.Errorf("esc: screen=%d", back.Screen)
			}

			ready.ReviewModeErr = contractModelErr
			updating, cmd := contractModelPress(t, ready, "enter")
			if !updating.OperationRunning || updating.ReviewModeErr != nil || updating.Screen != ScreenReviewMode {
				t.Fatalf("toggle must run behind the screen")
			}
			updated := contractModelOne[ReviewModeUpdatedMsg](t, cmd)
			wantEnabled := current.Global != reviewtransaction.RDDModeOn
			if updated.Err != nil || updated.Status != off || !reflect.DeepEqual(gotEnabled, []bool{wantEnabled}) {
				t.Fatalf("update message = %+v enabled=%v", updated, gotEnabled)
			}
			home, cmd := contractModelSend(t, updating, updated)
			if home.Screen != ScreenWelcome || cmd != nil || home.OperationRunning || home.ReviewModeStatus != off || home.Cursor != 0 {
				t.Errorf("after the update: screen=%d", home.Screen)
			}
			failed, _ := contractModelSend(t, updating, ReviewModeUpdatedMsg{Status: on, Err: contractModelErr})
			if failed.Screen != ScreenReviewMode || failed.OperationRunning || failed.ReviewModeErr != contractModelErr || failed.ReviewModeStatus != current {
				t.Errorf("failed update: screen=%d status=%+v", failed.Screen, failed.ReviewModeStatus)
			}
		}
	})
	t.Run("load failure offers only Back", func(t *testing.T) {
		m, _ := open(t, nil)
		ready, _ := contractModelSend(t, m, ReviewModeLoadedMsg{Status: on, Err: contractModelErr})
		if ready.ReviewModeErr != contractModelErr || ready.ReviewModeStatus != (reviewtransaction.RDDModeStatus{}) || ready.OperationRunning {
			t.Fatalf("failed load state = %+v", ready.ReviewModeStatus)
		}
		ready.ReviewModeSetGlobalFn = func(context.Context, string, bool) (reviewtransaction.RDDModeStatus, error) {
			t.Error("setter ran from the Back-only screen")
			return reviewtransaction.RDDModeStatus{}, nil
		}
		got, cmd := contractModelPress(t, ready, "enter")
		if got.Screen != ScreenWelcome || cmd != nil {
			t.Errorf("Back: screen=%d", got.Screen)
		}
	})
	t.Run("command errors", func(t *testing.T) {
		_, cmd := open(t, func(m *Model) { m.ReviewModeCwdFn = func() (string, error) { return "", contractModelErr } })
		if msg := contractModelOne[ReviewModeLoadedMsg](t, cmd); msg.Err != contractModelErr {
			t.Errorf("cwd failure on load = %+v", msg)
		}
		_, cmd = open(t, func(m *Model) { m.ReviewModeStatusFn = nil })
		if msg := contractModelOne[ReviewModeLoadedMsg](t, cmd); msg.Err == nil || msg.Err.Error() != "review mode status is not available in this build" {
			t.Errorf("missing loader = %+v", msg)
		}

		m := contractModelOn(t, ScreenReviewMode)
		m.ReviewModeStatus = off
		m.ReviewModeSetGlobalFn = nil
		_, cmd = contractModelPress(t, m, "enter")
		if msg := contractModelOne[ReviewModeUpdatedMsg](t, cmd); msg.Err == nil || msg.Err.Error() != "review mode update is not available in this build" {
			t.Errorf("missing setter = %+v", msg)
		}
		m.ReviewModeCwdFn = func() (string, error) { return "", contractModelErr }
		_, cmd = contractModelPress(t, m, "enter")
		if msg := contractModelOne[ReviewModeUpdatedMsg](t, cmd); msg.Err != contractModelErr {
			t.Errorf("cwd failure on update = %+v", msg)
		}
	})
	t.Run("messages elsewhere are dropped", func(t *testing.T) {
		m := contractModelOn(t, ScreenWelcome)
		m.OperationRunning = true
		for _, msg := range []tea.Msg{ReviewModeLoadedMsg{Status: on}, ReviewModeUpdatedMsg{Status: on}} {
			got, cmd := contractModelSend(t, m, msg)
			if cmd != nil || !got.OperationRunning || got.ReviewModeStatus.Schema != "" {
				t.Errorf("welcome handled %T", msg)
			}
		}
	})
}

// ─── uninstall ──────────────────────────────────────────────────────────────

func TestContractModelUninstallModeScreen(t *testing.T) {
	allAgents := []model.AgentID{}
	for _, agent := range screens.UninstallAgentOptions() {
		allAgents = append(allAgents, agent.ID)
	}
	allComponents := []model.ComponentID{}
	for _, component := range screens.UninstallComponentOptions() {
		allComponents = append(allComponents, component.ID)
	}
	modes := []model.UninstallMode{
		model.UninstallModePartial, model.UninstallModeFull, model.UninstallModeFullRemove, model.UninstallModeCleanInstall,
	}
	for cursor, mode := range modes {
		m := contractModelOn(t, ScreenUninstallMode)
		m.UninstallAgents, m.UninstallComponents = nil, []model.ComponentID{model.ComponentSkills}
		m.UninstallEngramScopeSelected = true
		m.Cursor = cursor
		got, cmd := contractModelPress(t, m, "enter")
		if cmd != nil || got.UninstallMode != mode || got.Cursor != 0 {
			t.Fatalf("mode %q: got %q", mode, got.UninstallMode)
		}
		if mode == model.UninstallModePartial {
			if got.Screen != ScreenUninstall || got.UninstallAgents != nil || len(got.UninstallComponents) != 1 {
				t.Errorf("partial: screen=%d agents=%v", got.Screen, got.UninstallAgents)
			}
			continue
		}
		if got.Screen != ScreenUninstallConfirm || !reflect.DeepEqual(got.UninstallAgents, allAgents) ||
			!reflect.DeepEqual(got.UninstallComponents, allComponents) || got.UninstallEngramScopeSelected {
			t.Errorf("mode %q: screen=%d agents=%v components=%v", mode, got.Screen, got.UninstallAgents, got.UninstallComponents)
		}
		for _, key := range []string{"esc", "down+enter"} {
			back := got
			if key == "esc" {
				back, _ = contractModelPress(t, back, "esc")
			} else {
				back = contractModelKeys(t, back, "down", "enter")
			}
			if back.Screen != ScreenUninstallMode {
				t.Errorf("mode %q: %s from confirm went to screen %d", mode, key, back.Screen)
			}
		}
	}
	m := contractModelOn(t, ScreenUninstallMode)
	m.Cursor = 4
	if got, _ := contractModelPress(t, m, "enter"); got.Screen != ScreenWelcome || got.UninstallMode != "" {
		t.Errorf("Back: screen=%d mode=%q", got.Screen, got.UninstallMode)
	}
	m.Cursor = 9
	if got, _ := contractModelPress(t, m, "enter"); got.Screen != ScreenUninstallMode || got.Cursor != 9 {
		t.Errorf("out-of-range cursor: screen=%d", got.Screen)
	}
	if got, _ := contractModelPress(t, m, "esc"); got.Screen != ScreenWelcome {
		t.Errorf("esc: screen=%d", got.Screen)
	}
}

func TestContractModelUninstallPartialSelection(t *testing.T) {
	agents := screens.UninstallAgentOptions()
	components := screens.UninstallComponentOptions()

	m := contractModelOn(t, ScreenUninstall)
	m.UninstallMode = model.UninstallModePartial
	first := agents[0].ID
	for _, key := range []string{" ", "enter"} {
		off, cmd := contractModelPress(t, m, key)
		if cmd != nil || len(off.UninstallAgents) != len(m.UninstallAgents)-1 || off.Screen != ScreenUninstall {
			t.Fatalf("%q must deselect %q: %v", key, first, off.UninstallAgents)
		}
		on, _ := contractModelPress(t, off, key)
		if on.UninstallAgents[len(on.UninstallAgents)-1] != first {
			t.Fatalf("%q must append the agent again: %v", key, on.UninstallAgents)
		}
	}
	m.Cursor = len(agents)
	if got, _ := contractModelPress(t, m, " "); got.Screen != ScreenUninstall || !reflect.DeepEqual(got.UninstallAgents, m.UninstallAgents) {
		t.Errorf("space on Continue must do nothing")
	}
	none := m
	none.UninstallAgents = nil
	if got, _ := contractModelPress(t, none, "enter"); got.Screen != ScreenUninstall {
		t.Errorf("Continue without agents must stay")
	}
	next, _ := contractModelPress(t, m, "enter")
	contractModelWantScreen(t, next, ScreenUninstallComponents)
	m.Cursor = len(agents) + 1
	if got, _ := contractModelPress(t, m, "enter"); got.Screen != ScreenUninstallMode {
		t.Errorf("Back: screen=%d", got.Screen)
	}
	if got, _ := contractModelPress(t, m, "esc"); got.Screen != ScreenUninstallMode {
		t.Errorf("esc: screen=%d", got.Screen)
	}

	// Components: toggling keeps the order of the rest and appends on re-select.
	c := next
	c.Cursor = 1
	off, _ := contractModelPress(t, c, " ")
	want := []model.ComponentID{components[0].ID}
	for _, component := range components[2:] {
		want = append(want, component.ID)
	}
	if !reflect.DeepEqual(off.UninstallComponents, want) {
		t.Fatalf("after deselecting row 1: %v", off.UninstallComponents)
	}
	on, _ := contractModelPress(t, off, "enter")
	if !reflect.DeepEqual(on.UninstallComponents, append(want, components[1].ID)) {
		t.Fatalf("after reselecting row 1: %v", on.UninstallComponents)
	}
	c.Cursor = len(components)
	empty := c
	empty.UninstallComponents = nil
	if got, _ := contractModelPress(t, empty, "enter"); got.Screen != ScreenUninstallComponents {
		t.Errorf("Continue without components must stay")
	}
	confirm, _ := contractModelPress(t, c, "enter")
	if confirm.Screen != ScreenUninstallConfirm || confirm.UninstallEngramScopeSelected || confirm.UninstallEngramProjectScopeAvailable {
		t.Fatalf("Continue without project data: screen=%d", confirm.Screen)
	}
	for _, key := range []string{"esc", "back"} {
		back := confirm
		if key == "esc" {
			back, _ = contractModelPress(t, back, "esc")
		} else {
			back = contractModelKeys(t, back, "down", "enter")
		}
		if back.Screen != ScreenUninstallComponents {
			t.Errorf("%s from a partial confirm went to screen %d", key, back.Screen)
		}
	}
	c.Cursor = len(components) + 1
	if got, _ := contractModelPress(t, c, "enter"); got.Screen != ScreenUninstall {
		t.Errorf("Back: screen=%d", got.Screen)
	}
	if got, _ := contractModelPress(t, c, "esc"); got.Screen != ScreenUninstall {
		t.Errorf("esc: screen=%d", got.Screen)
	}
}

func TestContractModelUninstallEngramScope(t *testing.T) {
	workspace := t.TempDir()
	if err := os.Mkdir(filepath.Join(workspace, ".engram"), 0o755); err != nil {
		t.Fatal(err)
	}
	components := screens.UninstallComponentOptions()
	start := func(t *testing.T) Model {
		m := contractModelOn(t, ScreenUninstallComponents)
		t.Cleanup(setOSGetwdForTest(workspace, nil))
		m.UninstallMode = model.UninstallModePartial
		m.Cursor = len(components)
		m, _ = contractModelPress(t, m, "enter")
		return m
	}
	scope := start(t)
	contractModelWantScreen(t, scope, ScreenUninstallEngramScope)
	if !scope.UninstallEngramProjectScopeAvailable || scope.UninstallEngramScope != model.EngramUninstallScopeGlobal || scope.UninstallEngramScopeSelected {
		t.Fatalf("scope entry state = %+v", scope.UninstallEngramScope)
	}
	for _, key := range []string{" ", "enter"} {
		project, _ := contractModelPress(t, scope, key)
		if project.UninstallEngramScope != model.EngramUninstallScopeProject || project.Screen != ScreenUninstallEngramScope {
			t.Fatalf("%q on row 0: scope=%q", key, project.UninstallEngramScope)
		}
		project.Cursor = 1
		global, _ := contractModelPress(t, project, key)
		if global.UninstallEngramScope != model.EngramUninstallScopeGlobal {
			t.Fatalf("%q on row 1: scope=%q", key, global.UninstallEngramScope)
		}
	}
	scope, _ = contractModelPress(t, scope, " ")
	scope.Cursor = 2
	if got, _ := contractModelPress(t, scope, " "); got.Screen != ScreenUninstallEngramScope || got.UninstallEngramScope != model.EngramUninstallScopeProject {
		t.Errorf("space on Continue must do nothing")
	}
	confirm, _ := contractModelPress(t, scope, "enter")
	if confirm.Screen != ScreenUninstallConfirm || !confirm.UninstallEngramScopeSelected || confirm.UninstallEngramScope != model.EngramUninstallScopeProject {
		t.Fatalf("Continue: screen=%d selected=%v", confirm.Screen, confirm.UninstallEngramScopeSelected)
	}
	if back, _ := contractModelPress(t, confirm, "esc"); back.Screen != ScreenUninstallEngramScope {
		t.Errorf("esc from a scoped confirm: screen=%d", back.Screen)
	}
	if back := contractModelKeys(t, confirm, "down", "enter"); back.Screen != ScreenUninstallEngramScope {
		t.Errorf("Cancel from a scoped confirm: screen=%d", back.Screen)
	}
	scope.Cursor = 3
	if back, _ := contractModelPress(t, scope, "enter"); back.Screen != ScreenUninstallComponents {
		t.Errorf("Back: screen=%d", back.Screen)
	}
	if back, _ := contractModelPress(t, scope, "esc"); back.Screen != ScreenUninstallComponents {
		t.Errorf("esc: screen=%d", back.Screen)
	}
	scope.UninstallMode = model.UninstallModeFull
	if back, _ := contractModelPress(t, scope, "enter"); back.Screen != ScreenUninstallMode {
		t.Errorf("Back in a full mode: screen=%d", back.Screen)
	}
	if back, _ := contractModelPress(t, scope, "esc"); back.Screen != ScreenUninstallMode {
		t.Errorf("esc in a full mode: screen=%d", back.Screen)
	}

	// Without the project choice the screen has Continue and Back only.
	hidden := contractModelOn(t, ScreenUninstallEngramScope)
	hidden.UninstallMode = model.UninstallModePartial
	if got, _ := contractModelPress(t, hidden, " "); got.UninstallEngramScope != model.EngramUninstallScopeGlobal {
		t.Errorf("space with the choice hidden changed the scope")
	}
	if got, _ := contractModelPress(t, hidden, "enter"); got.Screen != ScreenUninstallConfirm || !got.UninstallEngramScopeSelected {
		t.Errorf("row 0 with the choice hidden is Continue, screen=%d", got.Screen)
	}
	hidden.Cursor = 1
	if got, _ := contractModelPress(t, hidden, "enter"); got.Screen != ScreenUninstallComponents {
		t.Errorf("row 1 with the choice hidden is Back, screen=%d", got.Screen)
	}

	// Engram deselected, or a failing working directory lookup: no scope screen.
	noEngram := start(t)
	noEngram, _ = contractModelPress(t, noEngram, "esc")
	noEngram.Cursor = 0
	noEngram, _ = contractModelPress(t, noEngram, " ")
	noEngram.Cursor = len(components)
	if got, _ := contractModelPress(t, noEngram, "enter"); got.Screen != ScreenUninstallConfirm || got.UninstallEngramProjectScopeAvailable {
		t.Errorf("without engram selected: screen=%d", got.Screen)
	}
	for _, restore := range []func() func(){
		func() func() { return setOSGetwdForTest("", contractModelErr) },
		func() func() { return setOSGetwdForTest("   ", nil) },
		func() func() { return setOSGetwdForTest(filepath.Join(workspace, ".engram"), nil) },
	} {
		m := contractModelOn(t, ScreenUninstallComponents)
		undo := restore()
		m.Cursor = len(components)
		got, _ := contractModelPress(t, m, "enter")
		undo()
		if got.Screen != ScreenUninstallConfirm {
			t.Errorf("unusable working directory: screen=%d", got.Screen)
		}
	}
	// A plain file named .engram does not count.
	fileWorkspace := t.TempDir()
	if err := os.WriteFile(filepath.Join(fileWorkspace, ".engram"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	m := contractModelOn(t, ScreenUninstallComponents)
	t.Cleanup(setOSGetwdForTest(fileWorkspace, nil))
	m.Cursor = len(components)
	if got, _ := contractModelPress(t, m, "enter"); got.Screen != ScreenUninstallConfirm {
		t.Errorf(".engram file: screen=%d", got.Screen)
	}
}

func TestContractModelUninstallExecution(t *testing.T) {
	result := componentuninstall.Result{ManualActions: []string{"left"}}
	type call struct {
		agents     []model.AgentID
		components []model.ComponentID
		scope      model.EngramUninstallScope
		scoped     bool
	}
	run := func(t *testing.T, mutate func(*Model), uninstallErr error) (Model, UninstallDoneMsg, []call) {
		var calls []call
		m := contractModelOn(t, ScreenUninstallConfirm)
		m.UninstallMode = model.UninstallModeFull
		m.UninstallFn = func(agents []model.AgentID, components []model.ComponentID) (componentuninstall.Result, error) {
			calls = append(calls, call{agents: agents, components: components})
			return result, uninstallErr
		}
		m.UninstallWithEngramScopeFn = func(agents []model.AgentID, components []model.ComponentID, scope model.EngramUninstallScope) (componentuninstall.Result, error) {
			calls = append(calls, call{agents: agents, components: components, scope: scope, scoped: true})
			return result, uninstallErr
		}
		if mutate != nil {
			mutate(&m)
		}
		running, cmd := contractModelPress(t, m, "enter")
		if !running.OperationRunning || running.OperationMode != "uninstall" || running.Screen != ScreenUninstallConfirm {
			t.Fatalf("uninstall must run behind the confirm screen")
		}
		if again, c := contractModelPress(t, running, "enter"); c != nil || again.Screen != ScreenUninstallConfirm {
			t.Fatalf("enter while running must do nothing")
		}
		return running, contractModelOne[UninstallDoneMsg](t, cmd), calls
	}

	t.Run("plain function, selection copied", func(t *testing.T) {
		running, msg, calls := run(t, nil, nil)
		if len(calls) != 1 || calls[0].scoped || !reflect.DeepEqual(calls[0].agents, running.UninstallAgents) ||
			!reflect.DeepEqual(calls[0].components, running.UninstallComponents) {
			t.Fatalf("calls = %+v", calls)
		}
		if msg.Err != nil || !reflect.DeepEqual(msg.Result, result) || msg.SyncFiles != nil || msg.SyncErr != nil {
			t.Fatalf("message = %+v", msg)
		}
		msg.SyncFiles, msg.SyncErr = []string{"s"}, contractModelErr
		shown, cmd := contractModelSend(t, running, msg)
		if shown.Screen != ScreenUninstallResult || cmd != nil || shown.OperationRunning || !reflect.DeepEqual(shown.UninstallResult, result) ||
			shown.UninstallErr != nil || !reflect.DeepEqual(shown.SyncCleanInstallFiles, []string{"s"}) || shown.SyncCleanInstallErr != contractModelErr {
			t.Fatalf("result state = %+v", shown)
		}
		for _, key := range []string{"enter", "esc"} {
			home, cmd := contractModelPress(t, shown, key)
			if home.Screen != ScreenWelcome || cmd != nil || home.UninstallMode != model.UninstallModePartial ||
				len(home.UninstallAgents) != 0 || home.UninstallAgents == nil ||
				len(home.UninstallComponents) != len(screens.UninstallComponentOptions()) ||
				home.UninstallEngramScope != model.EngramUninstallScopeGlobal || home.UninstallEngramScopeSelected ||
				home.UninstallEngramProjectScopeAvailable || len(home.UninstallResult.ManualActions) != 0 ||
				home.SyncCleanInstallFiles != nil || home.SyncCleanInstallErr != nil || home.OperationMode != "" {
				t.Errorf("%q on the result must reset the uninstall state: %+v", key, home)
			}
		}
	})
	t.Run("scoped function only after the scope screen", func(t *testing.T) {
		_, _, calls := run(t, func(m *Model) {
			m.UninstallEngramScopeSelected, m.UninstallEngramScope = true, model.EngramUninstallScopeProject
		}, nil)
		if len(calls) != 1 || !calls[0].scoped || calls[0].scope != model.EngramUninstallScopeProject {
			t.Errorf("calls = %+v", calls)
		}
		_, _, calls = run(t, func(m *Model) {
			m.UninstallEngramScopeSelected, m.UninstallWithEngramScopeFn = true, nil
		}, nil)
		if len(calls) != 1 || calls[0].scoped {
			t.Errorf("without a scoped function the plain one runs, calls = %+v", calls)
		}
	})
	t.Run("uninstall failure stops there", func(t *testing.T) {
		for _, mode := range []model.UninstallMode{model.UninstallModeFullRemove, model.UninstallModeCleanInstall} {
			t.Cleanup(setOSExecutableForTest("", errors.New("must not be asked")))
			_, msg, _ := run(t, func(m *Model) {
				m.UninstallMode = mode
				m.SyncFn = func(*model.SyncOverrides) ([]string, error) {
					t.Error("sync after a failed uninstall")
					return nil, nil
				}
			}, contractModelErr)
			if msg.Err != contractModelErr || !reflect.DeepEqual(msg.Result, result) || msg.SyncErr != nil {
				t.Errorf("mode %q: message = %+v", mode, msg)
			}
		}
	})
	t.Run("no uninstall function", func(t *testing.T) {
		_, msg, _ := run(t, func(m *Model) { m.UninstallFn, m.UninstallWithEngramScopeFn = nil, nil }, nil)
		if msg.Err == nil || msg.Err.Error() != "uninstall function not configured" {
			t.Errorf("message = %+v", msg)
		}
	})
	t.Run("full remove deletes the binary", func(t *testing.T) {
		var removed []string
		t.Cleanup(setOSExecutableForTest("/contract/bin/lsh", nil))
		t.Cleanup(setOSRemoveForTest(func(path string) error { removed = append(removed, path); return nil }))
		_, msg, _ := run(t, func(m *Model) { m.UninstallMode = model.UninstallModeFullRemove }, nil)
		if msg.Err != nil || !reflect.DeepEqual(removed, []string{"/contract/bin/lsh"}) {
			t.Errorf("message = %+v removed=%v", msg, removed)
		}

		t.Cleanup(setOSRemoveForTest(func(string) error { return contractModelErr }))
		_, msg, _ = run(t, func(m *Model) { m.UninstallMode = model.UninstallModeFullRemove }, nil)
		want := `uninstall succeeded but failed to remove binary at "/contract/bin/lsh": contract boom`
		if msg.Err == nil || msg.Err.Error() != want || !errors.Is(msg.Err, contractModelErr) || !reflect.DeepEqual(msg.Result, result) {
			t.Errorf("remove failure = %v", msg.Err)
		}

		t.Cleanup(setOSExecutableForTest("", contractModelErr))
		t.Cleanup(setOSRemoveForTest(func(string) error { t.Error("remove without a path"); return nil }))
		_, msg, _ = run(t, func(m *Model) { m.UninstallMode = model.UninstallModeFullRemove }, nil)
		if msg.Err == nil || msg.Err.Error() != "uninstall succeeded but failed to locate binary: contract boom" || !errors.Is(msg.Err, contractModelErr) {
			t.Errorf("locate failure = %v", msg.Err)
		}
	})
	t.Run("clean install syncs afterwards", func(t *testing.T) {
		_, msg, _ := run(t, func(m *Model) {
			m.UninstallMode = model.UninstallModeCleanInstall
			m.SyncDetailedFn = func(*model.SyncOverrides) ([]string, []string, error) {
				t.Error("clean install uses the plain sync function")
				return nil, nil, nil
			}
			m.SyncFn = func(o *model.SyncOverrides) ([]string, error) {
				if o != nil {
					t.Errorf("overrides = %v", o)
				}
				return []string{"re"}, contractModelErr
			}
		}, nil)
		if msg.Err != nil || !reflect.DeepEqual(msg.SyncFiles, []string{"re"}) || msg.SyncErr != contractModelErr {
			t.Errorf("message = %+v", msg)
		}
		_, msg, _ = run(t, func(m *Model) { m.UninstallMode = model.UninstallModeCleanInstall }, nil)
		if msg.Err != nil || msg.SyncErr == nil || msg.SyncErr.Error() != "sync function not configured" {
			t.Errorf("missing sync = %+v", msg)
		}
	})
	t.Run("done message elsewhere is dropped", func(t *testing.T) {
		m := contractModelOn(t, ScreenWelcome)
		m.OperationRunning = true
		got, _ := contractModelSend(t, m, UninstallDoneMsg{Err: contractModelErr})
		if got.Screen != ScreenWelcome || got.UninstallErr != nil || !got.OperationRunning {
			t.Errorf("welcome handled UninstallDoneMsg")
		}
	})
}

// ─── view ───────────────────────────────────────────────────────────────────

func TestContractModelViewDelegation(t *testing.T) {
	report := upgrade.UpgradeReport{BackupID: "bk"}
	fill := func(m *Model) {
		m.Width, m.Height, m.Cursor, m.SpinnerFrame = 100, 40, 1, 3
		m.Backups = contractModelBackups(3)
		m.SelectedBackup = m.Backups[1]
		m.BackupRenameText, m.BackupRenamePos = "new name", 3
		m.UpdateResults = []update.UpdateResult{contractModelAvailable("lsh", "https://example.invalid/r")}
		m.UpdateCheckDone = true
		m.SyncFiles, m.SyncManualActions = []string{"/a/b"}, []string{"merge x", "merge y"}
		m.UninstallMode = model.UninstallModeCleanInstall
		m.UninstallResult = componentuninstall.Result{ManualActions: []string{"left"}}
		m.SyncCleanInstallFiles = []string{"/c"}
		m.ReviewStoreResetReport = contractModelRemovableReport()
		m.ReviewModeStatus = reviewtransaction.RDDModeStatus{Schema: "s", Global: reviewtransaction.RDDModeOn}
		m.ClaudeModelPicker = screens.NewClaudeModelPickerStateFromPhaseAssignments(nil)
		m.DependencyPlan = planner.ResolvedPlan{Agents: []model.AgentID{model.AgentClaudeCode}}
		m.Review = planner.BuildReviewPayload(m.Selection, m.DependencyPlan)
		m.Detection = system.DetectionResult{Dependencies: system.DependencyReport{Dependencies: []system.Dependency{
			{Name: "git", Required: true, InstallHint: "install git"},
			{Name: "opt", Required: false},
			{Name: "node", Required: true, Installed: true},
		}}}
		m.Execution = pipeline.ExecutionResult{
			Prepare:       pipeline.StageResult{Steps: []pipeline.StepResult{{StepID: "p", Status: pipeline.StepStatusFailed}}},
			Apply:         pipeline.StageResult{Steps: []pipeline.StepResult{{StepID: "a", Status: pipeline.StepStatusFailed, Err: errors.New("a broke")}, {StepID: "ok", Status: pipeline.StepStatusSucceeded}}},
			Rollback:      pipeline.StageResult{Steps: []pipeline.StepResult{{StepID: "r", Status: pipeline.StepStatusFailed}}, Success: true},
			ManualActions: []string{"manual"},
		}
	}
	complete := screens.CompletePayload{
		ConfiguredAgents:    1,
		InstalledComponents: len(model.DefaultComponents()),
		FailedSteps:         []screens.FailedStep{{ID: "p", Error: "unknown error"}, {ID: "a", Error: "a broke"}},
		RollbackPerformed:   true,
		RollbackComplete:    true,
		MissingDeps:         []screens.MissingDep{{Name: "git", InstallHint: "install git"}},
		AvailableUpdates:    []screens.UpdateInfo{{Name: "lsh", InstalledVersion: "1.0.0", LatestVersion: "2.0.0", UpdateHint: "hint lsh"}},
		ManualActions:       []string{"manual"},
	}
	cases := []struct {
		name   string
		screen Screen
		setup  func(*Model)
		want   func(Model) string
	}{
		{"welcome with banner", ScreenWelcome, nil, func(m Model) string {
			return screens.RenderWelcomeWithViewport(1, "9.9.9", "Updates available: lsh 1.0.0 -> 2.0.0", m.UpdateResults, true, 100, 40)
		}},
		{"welcome while checking", ScreenWelcome, func(m *Model) { m.UpdateCheckDone = false }, func(m Model) string {
			return screens.RenderWelcomeWithViewport(1, "9.9.9", "", m.UpdateResults, false, 100, 40)
		}},
		{"welcome after a skipped check", ScreenWelcome, func(m *Model) { m.UpdateCheckState = update.CheckSkipped }, func(m Model) string {
			return screens.RenderWelcomeWithViewport(1, "9.9.9", "Updates available: lsh 1.0.0 -> 2.0.0", m.UpdateResults, false, 100, 40)
		}},
		{"detection", ScreenDetection, nil, func(m Model) string { return screens.RenderDetection(m.Detection, 1) }},
		{"picker", ScreenClaudeModelPicker, nil, func(m Model) string { return screens.RenderClaudeModelPicker(m.ClaudeModelPicker, 1, 40) }},
		{"dependency tree", ScreenDependencyTree, nil, func(m Model) string { return screens.RenderDependencyTree(m.DependencyPlan, m.Selection, 1) }},
		{"review", ScreenReview, nil, func(m Model) string {
			return screens.RenderReview(m.Review, 1, "review ON (global setting after successful installation)")
		}},
		{"review with error", ScreenReview, func(m *Model) { m.Err = contractModelErr }, func(m Model) string {
			return screens.RenderReview(m.Review, 1, "review ON (global setting after successful installation)") + "\n\nError: contract boom"
		}},
		{"installing", ScreenInstalling, func(m *Model) { m.Progress.Start(1); m.Progress.AppendLog("x") }, func(m Model) string {
			return screens.RenderInstalling(m.Progress.ViewModel(), screens.SpinnerChar(3))
		}},
		{"complete", ScreenComplete, nil, func(m Model) string { return screens.RenderComplete(complete) }},
		{"backups", ScreenBackups, func(m *Model) { m.BackupScroll = 1; m.PinErr = contractModelErr }, func(m Model) string {
			return screens.RenderBackups(m.Backups, 1, 1, contractModelErr)
		}},
		{"restore confirm", ScreenRestoreConfirm, nil, func(m Model) string { return screens.RenderRestoreConfirm(m.SelectedBackup, 1) }},
		{"restore running", ScreenRestoreConfirm, func(m *Model) { m.OperationRunning = true }, func(m Model) string {
			return screens.RenderOperationRunning("Restoring Backup", "Applying backup...", 3)
		}},
		{"restore result", ScreenRestoreResult, func(m *Model) { m.RestoreErr = contractModelErr }, func(m Model) string {
			return screens.RenderRestoreResult(m.SelectedBackup, contractModelErr)
		}},
		{"delete confirm", ScreenDeleteConfirm, nil, func(m Model) string { return screens.RenderDeleteConfirm(m.SelectedBackup, 1) }},
		{"delete result", ScreenDeleteResult, func(m *Model) { m.DeleteErr = contractModelErr }, func(m Model) string {
			return screens.RenderDeleteResult(m.SelectedBackup, contractModelErr)
		}},
		{"rename", ScreenRenameBackup, nil, func(m Model) string { return screens.RenderRenameBackup(m.SelectedBackup, "new name", 3) }},
		{"upgrade", ScreenUpgrade, func(m *Model) { m.UpgradeReport = &report; m.UpgradeErr = contractModelErr }, func(m Model) string {
			return screens.RenderUpgradeWithWidth(m.UpdateResults, &report, contractModelErr, false, true, 1, 3, 100)
		}},
		{"upgrade running", ScreenUpgrade, func(m *Model) { m.OperationRunning = true }, func(m Model) string {
			return screens.RenderUpgradeWithWidth(m.UpdateResults, nil, nil, true, true, 1, 3, 100)
		}},
		{"sync", ScreenSync, func(m *Model) { m.HasSyncRun = true }, func(m Model) string {
			return screens.RenderSync(m.SyncFiles, nil, false, true, 3, m.SyncManualActions)
		}},
		{"sync failed", ScreenSync, func(m *Model) { m.SyncErr = contractModelErr; m.OperationRunning = true }, func(m Model) string {
			return screens.RenderSync(m.SyncFiles, contractModelErr, true, false, 3, m.SyncManualActions)
		}},
		{"upgrade-sync with manual actions", ScreenUpgradeSync, func(m *Model) { m.UpgradeReport = &report }, func(m Model) string {
			return screens.RenderUpgradeSyncWithWidth(m.UpdateResults, &report, m.SyncFiles, nil, nil, false, true, 1, 3, 100) +
				"\n\nManual actions required:\n- merge x\n- merge y"
		}},
		{"upgrade-sync running hides manual actions", ScreenUpgradeSync, func(m *Model) { m.OperationRunning = true }, func(m Model) string {
			return screens.RenderUpgradeSyncWithWidth(m.UpdateResults, nil, m.SyncFiles, nil, nil, true, true, 1, 3, 100)
		}},
		{"upgrade-sync sync error hides manual actions", ScreenUpgradeSync, func(m *Model) { m.SyncErr = contractModelErr; m.UpgradeErr = contractModelErr }, func(m Model) string {
			return screens.RenderUpgradeSyncWithWidth(m.UpdateResults, nil, m.SyncFiles, contractModelErr, contractModelErr, false, true, 1, 3, 100)
		}},
		{"upgrade-sync without manual actions", ScreenUpgradeSync, func(m *Model) { m.SyncManualActions = nil }, func(m Model) string {
			return screens.RenderUpgradeSyncWithWidth(m.UpdateResults, nil, m.SyncFiles, nil, nil, false, true, 1, 3, 100)
		}},
		{"uninstall mode", ScreenUninstallMode, nil, func(m Model) string { return screens.RenderUninstallMode(1) }},
		{"uninstall agents", ScreenUninstall, nil, func(m Model) string { return screens.RenderUninstall(m.UninstallAgents, 1) }},
		{"uninstall components", ScreenUninstallComponents, nil, func(m Model) string {
			return screens.RenderUninstallComponents(m.UninstallComponents, 1)
		}},
		{"uninstall engram scope", ScreenUninstallEngramScope, func(m *Model) {
			m.UninstallEngramProjectScopeAvailable, m.UninstallEngramScope = true, model.EngramUninstallScopeProject
		}, func(m Model) string {
			return screens.RenderUninstallEngramScope(true, model.EngramUninstallScopeProject, 1)
		}},
		{"uninstall confirm", ScreenUninstallConfirm, func(m *Model) { m.OperationRunning = true }, func(m Model) string {
			return screens.RenderUninstallConfirm(model.UninstallModeCleanInstall, m.UninstallAgents, m.UninstallComponents,
				model.EngramUninstallScopeGlobal, false, 1, true, 3)
		}},
		{"uninstall result", ScreenUninstallResult, func(m *Model) { m.UninstallErr, m.SyncCleanInstallErr = contractModelErr, contractModelErr }, func(m Model) string {
			return screens.RenderUninstallResult(m.UninstallResult, contractModelErr, model.UninstallModeCleanInstall,
				model.EngramUninstallScopeGlobal, false, []string{"/c"}, contractModelErr)
		}},
		{"update prompt", ScreenUpdatePrompt, nil, func(m Model) string { return screens.RenderUpdatePrompt(m.UpdateResults, 1, 3, true) }},
		{"reset confirm", ScreenReviewStoreResetConfirm, func(m *Model) { m.ReviewStoreResetSurveyErr = contractModelErr }, func(m Model) string {
			return screens.RenderReviewStoreResetConfirm(m.ReviewStoreResetReport, contractModelErr, 1)
		}},
		{"reset surveying", ScreenReviewStoreResetConfirm, func(m *Model) {
			m.OperationRunning, m.ReviewStoreResetReport = true, reviewtransaction.StoreResetReport{}
		}, func(m Model) string {
			return screens.RenderOperationRunning("Reset Review Store", "Surveying the review store...", 3)
		}},
		{"reset removing", ScreenReviewStoreResetConfirm, func(m *Model) { m.OperationRunning = true }, func(m Model) string {
			return screens.RenderOperationRunning("Reset Review Store", "Removing review store state...", 3)
		}},
		{"reset result", ScreenReviewStoreResetResult, func(m *Model) { m.ReviewStoreResetErr = contractModelErr }, func(m Model) string {
			return screens.RenderReviewStoreResetResult(m.ReviewStoreResetReport, contractModelErr)
		}},
		{"review mode", ScreenReviewMode, func(m *Model) { m.ReviewModeErr = contractModelErr }, func(m Model) string {
			return screens.RenderReviewMode(m.ReviewModeStatus, contractModelErr, 1)
		}},
		{"review mode running", ScreenReviewMode, func(m *Model) { m.OperationRunning = true }, func(m Model) string {
			return screens.RenderOperationRunning("Receipt-Driven Development", "Loading review mode...", 3)
		}},
		{"unknown", ScreenUnknown, nil, func(Model) string { return "" }},
		{"out of range", Screen(99), nil, func(Model) string { return "" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := contractModelOn(t, tc.screen)
			fill(&m)
			if tc.setup != nil {
				tc.setup(&m)
			}
			if got, want := m.View(), tc.want(m); got != want {
				t.Errorf("View() differs from the screen renderer\n got: %q\nwant: %q", got, want)
			}
		})
	}
}

func TestContractModelCompleteViewFallbackFailure(t *testing.T) {
	m := contractModelOn(t, ScreenComplete)
	m.Selection.Agents, m.Selection.Components = nil, nil
	m.Detection.Dependencies = system.DependencyReport{AllPresent: true, Dependencies: []system.Dependency{{Name: "git", Required: true}}}
	m.Execution = pipeline.ExecutionResult{
		Err:      errors.New("whole run failed"),
		Rollback: pipeline.StageResult{Steps: []pipeline.StepResult{{StepID: "r", Status: pipeline.StepStatusFailed, Err: errors.New("r")}}},
	}
	m.UpdateResults = []update.UpdateResult{{Tool: update.ToolInfo{Name: "x"}, Status: update.UpToDate}}
	want := screens.RenderComplete(screens.CompletePayload{
		FailedSteps:       []screens.FailedStep{{ID: "install", Error: "whole run failed"}},
		RollbackPerformed: true,
	})
	if got := m.View(); got != want {
		t.Errorf("View() = %q, want %q", got, want)
	}
}

// ─── progress ───────────────────────────────────────────────────────────────

func TestContractModelProgressState(t *testing.T) {
	empty := NewProgressState(nil)
	if empty.Items == nil || len(empty.Items) != 0 || empty.Current != -1 || empty.Logs != nil {
		t.Errorf("empty state = %+v", empty)
	}
	if empty.Percent() != 100 || !empty.Done() || empty.HasFailures() {
		t.Errorf("empty state: percent=%d done=%v", empty.Percent(), empty.Done())
	}

	p := NewProgressState([]string{"a", "b", "c"})
	for _, index := range []int{-1, 3} {
		p.Start(index)
		p.Mark(index, "succeeded")
	}
	if p.Current != -1 || p.Percent() != 0 || p.Done() {
		t.Fatalf("out-of-range indexes must be ignored: %+v", p)
	}
	p.Start(1)
	if p.Current != 1 || p.Items[1].Status != "running" || p.Percent() != 0 {
		t.Fatalf("Start(1) = %+v", p)
	}
	p.Mark(0, "succeeded")
	if p.Current != 1 || p.Percent() != 33 {
		t.Fatalf("Mark(0) = %+v percent=%d", p, p.Percent())
	}
	p.Mark(1, "skipped")
	if p.Current != 2 || p.Percent() != 66 || p.Items[2].Status != "pending" {
		t.Fatalf("Mark(1) = %+v percent=%d", p, p.Percent())
	}
	p.Mark(2, "odd")
	if p.Current != 3 || p.Percent() != 66 || p.Done() {
		t.Fatalf("an unknown status does not count: %+v percent=%d", p, p.Percent())
	}
	p.Mark(2, "rolled-back")
	if p.Percent() != 100 || !p.Done() || p.HasFailures() {
		t.Fatalf("rolled-back counts as finished")
	}
	p.Mark(0, "failed")
	if !p.HasFailures() || p.Current != 1 || p.Percent() != 100 {
		t.Fatalf("failed counts as finished and as a failure: %+v", p)
	}
	p.AppendLog("plain")
	p.AppendLog("%s=%d", "n", 2)
	if !reflect.DeepEqual(p.Logs, []string{"plain", "n=2"}) {
		t.Fatalf("logs = %q", p.Logs)
	}

	view := p.ViewModel()
	want := screens.InstallProgress{
		Percent:     100,
		CurrentStep: "b",
		Items:       []screens.ProgressItem{{Label: "a", Status: "failed"}, {Label: "b", Status: "skipped"}, {Label: "c", Status: "rolled-back"}},
		Logs:        []string{"plain", "n=2"},
		Done:        true,
		Failed:      true,
	}
	if !reflect.DeepEqual(view, want) {
		t.Fatalf("ViewModel() = %+v", view)
	}
	view.Logs[0] = "changed"
	if p.Logs[0] != "plain" {
		t.Errorf("ViewModel must copy the logs")
	}
	p.Current = 3
	if p.ViewModel().CurrentStep != "" || NewProgressState([]string{"a"}).ViewModel().CurrentStep != "" {
		t.Errorf("CurrentStep must be empty outside the item range")
	}
	if logs := NewProgressState(nil).ViewModel().Logs; logs != nil {
		t.Errorf("no logs must stay nil, got %v", logs)
	}
}

func TestContractModelProgressFromExecution(t *testing.T) {
	got := ProgressFromExecution(pipeline.ExecutionResult{
		Prepare:  pipeline.StageResult{Steps: []pipeline.StepResult{{StepID: "p", Status: pipeline.StepStatusSucceeded}}},
		Apply:    pipeline.StageResult{Steps: []pipeline.StepResult{{StepID: "a", Status: pipeline.StepStatusFailed}, {StepID: "b", Status: pipeline.StepStatusPending}}},
		Rollback: pipeline.StageResult{Steps: []pipeline.StepResult{{StepID: "r", Status: pipeline.StepStatusRolledBack}}},
	})
	want := ProgressState{Current: 4, Items: []ProgressItem{
		{Label: "p", Status: "succeeded"}, {Label: "a", Status: "failed"}, {Label: "b", Status: "pending"}, {Label: "r", Status: "rolled-back"},
	}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("ProgressFromExecution = %+v", got)
	}
	if got.Percent() != 75 || !got.HasFailures() {
		t.Errorf("percent=%d failures=%v", got.Percent(), got.HasFailures())
	}
	none := ProgressFromExecution(pipeline.ExecutionResult{})
	if none.Current != -1 || len(none.Items) != 0 || !none.Done() {
		t.Errorf("empty execution = %+v", none)
	}
}

// ─── pinned oddities ────────────────────────────────────────────────────────

func TestContractModelUninstallScopedOnlyPanics(t *testing.T) {
	// Pinned as-is: with only the scoped function injected and no scope
	// chosen, the command calls the missing plain function and panics.
	m := contractModelOn(t, ScreenUninstallConfirm)
	m.UninstallMode = model.UninstallModeFull
	m.UninstallWithEngramScopeFn = func([]model.AgentID, []model.ComponentID, model.EngramUninstallScope) (componentuninstall.Result, error) {
		t.Error("the scoped function must not run without a chosen scope")
		return componentuninstall.Result{}, nil
	}
	_, cmd := contractModelPress(t, m, "enter")
	defer func() {
		if recover() == nil {
			t.Error("want a panic from the missing plain uninstall function")
		}
	}()
	contractModelDrain(cmd)
}

func TestContractModelCursorPastTheEnd(t *testing.T) {
	m := contractModelOn(t, ScreenDetection)
	m.Cursor = 5
	if got, _ := contractModelPress(t, m, "down"); got.Cursor != 0 {
		t.Errorf("down past the end: cursor=%d, want 0", got.Cursor)
	}
	if got, _ := contractModelPress(t, m, "up"); got.Cursor != 4 {
		t.Errorf("up past the end: cursor=%d, want 4", got.Cursor)
	}
	backups := contractModelOn(t, ScreenBackups)
	backups.Backups = contractModelBackups(2)
	backups.Cursor = 2
	if got, _ := contractModelPress(t, backups, "down"); got.Cursor != 2 {
		t.Errorf("down on the backup list's last row must stay, cursor=%d", got.Cursor)
	}
	backups.Cursor = 0
	if got, _ := contractModelPress(t, backups, "up"); got.Cursor != 0 {
		t.Errorf("up on the backup list's first row must stay, cursor=%d", got.Cursor)
	}
}

func TestContractModelDetectionInConfigureMode(t *testing.T) {
	m := contractModelOn(t, ScreenDetection)
	m.ModelConfigMode = true
	m.Cursor = 0
	got, cmd := contractModelPress(t, m, "enter")
	if got.Screen != ScreenClaudeModelPicker || cmd != nil || got.PreviousScreen != ScreenDetection || got.Cursor != 0 {
		t.Fatalf("screen=%d cmd=%v", got.Screen, cmd != nil)
	}
	want := screens.NewClaudeModelPickerStateFromPhaseAssignments(model.ClaudePhaseAssignmentsFromLegacy(nil))
	if !reflect.DeepEqual(got.ClaudeModelPicker, want) {
		t.Errorf("picker state = %+v", got.ClaudeModelPicker)
	}
	if got.DependencyPlan.Agents != nil {
		t.Errorf("the plan is built only on the way to the dependency tree")
	}
}

func TestContractModelGuardBypassScreens(t *testing.T) {
	// Pinned as-is: the picker's own keys and the update prompt's keys are
	// handled before the running-operation guard.
	picker := contractModelOn(t, ScreenClaudeModelPicker)
	picker.ClaudeModelPicker = screens.NewClaudeModelPickerStateFromPhaseAssignments(nil)
	picker.OperationRunning = true
	got, _ := contractModelPress(t, picker, "enter")
	if got.ClaudeModelPicker.Mode != screens.ClaudeModeModelSelect || !got.OperationRunning {
		t.Errorf("picker enter while running: mode=%d", got.ClaudeModelPicker.Mode)
	}
	if down, _ := contractModelPress(t, picker, "down"); down.Cursor != 0 {
		t.Errorf("generic navigation stays blocked on the picker, cursor=%d", down.Cursor)
	}

	prompt := contractModelOn(t, ScreenUpdatePrompt)
	prompt.OperationRunning = true
	for key, want := range map[string]int{"down": 1, "up": 2} {
		if got, _ := contractModelPress(t, prompt, key); got.Cursor != want || got.Screen != ScreenUpdatePrompt {
			t.Errorf("prompt %q while running: cursor=%d, want %d", key, got.Cursor, want)
		}
	}
	if got, _ := contractModelPress(t, prompt, "c"); got.Screen != ScreenWelcome || !got.OperationRunning {
		t.Errorf("prompt c while running: screen=%d", got.Screen)
	}
}

func TestContractModelResetConfirmEscKeepsSurvey(t *testing.T) {
	// Pinned as-is: esc leaves the survey fields in place; Back by Enter clears them.
	m := contractModelOn(t, ScreenReviewStoreResetConfirm)
	m.ReviewStoreResetReport = contractModelRemovableReport()
	m.ReviewStoreResetSurveyErr = contractModelErr
	got, cmd := contractModelPress(t, m, "esc")
	if got.Screen != ScreenWelcome || cmd != nil || got.ReviewStoreResetReport.Schema != "schema" || got.ReviewStoreResetSurveyErr != contractModelErr {
		t.Errorf("esc: screen=%d report=%+v", got.Screen, got.ReviewStoreResetReport)
	}
	result := contractModelOn(t, ScreenReviewStoreResetResult)
	result.ReviewStoreResetErr = contractModelErr
	if got, _ := contractModelPress(t, result, "esc"); got.Screen != ScreenWelcome || got.ReviewStoreResetErr != contractModelErr {
		t.Errorf("esc on the result must keep the error, screen=%d", got.Screen)
	}
	if got, _ := contractModelPress(t, result, "enter"); got.Screen != ScreenWelcome || got.ReviewStoreResetErr != nil {
		t.Errorf("enter on the result must clear the error, screen=%d", got.Screen)
	}
}
