package app

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/state"
	"github.com/gentleman-programming/gentle-ai/v5/internal/tui/screens"
)

// k9Ptr returns a pointer to a copy of v.
func k9Ptr[T any](v T) *T { return &v }

// k9RelativeFiles walks root and returns every non-directory path relative
// to root, sorted. A missing root is a walk error.
func k9RelativeFiles(t *testing.T, root string) []string {
	t.Helper()
	var files []string
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		files = append(files, rel)
		return nil
	})
	if err != nil {
		t.Fatalf("walk %s: %v", root, err)
	}
	slices.Sort(files)
	return files
}

// k9WriteState stores s as the install state of home.
func k9WriteState(t *testing.T, home string, s state.InstallState) {
	t.Helper()
	if err := state.Write(home, s); err != nil {
		t.Fatalf("state.Write: %v", err)
	}
}

// k9ReadState loads the install state of home.
func k9ReadState(t *testing.T, home string) state.InstallState {
	t.Helper()
	got, err := state.Read(home)
	if err != nil {
		t.Fatalf("state.Read: %v", err)
	}
	return got
}

// k9AgentsDir is the Claude agents directory under home.
func k9AgentsDir(home string) string {
	return filepath.Join(home, ".claude", "agents")
}

// k9WriterHandoffSkill is the installed writer-handoff skill under home.
func k9WriterHandoffSkill(home string) string {
	return filepath.Join(home, ".claude", "skills", "lsh-writer-handoff", "SKILL.md")
}

// k9ReadFile returns the content of path, failing the test when it cannot.
func k9ReadFile(t *testing.T, path string) []byte {
	t.Helper()
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile(%s): %v", path, err)
	}
	return body
}

// k9OrchestratorRow is the writer-handoff table row that must never appear.
const k9OrchestratorRow = "| orchestrator |"

func TestClaudeNativeReviewAssignmentsPersistThroughAppStateConversion(t *testing.T) {
	roles := []string{"risk", "readability", "reliability", "resilience", "refuter", "validator"}
	assignments := map[string]model.ClaudePhaseAssignment{}
	for _, role := range roles {
		assignments[role] = model.ClaudePhaseAssignment{Model: model.ClaudeModelHaiku}
	}
	home := t.TempDir()
	if err := state.Write(home, state.InstallState{ClaudePhaseAssignments: claudePhaseAssignmentsToState(assignments)}); err != nil {
		t.Fatal(err)
	}

	var reopened model.Selection
	loadPersistedAssignments(home, &reopened)
	for _, role := range roles {
		if got := reopened.ClaudePhaseAssignments[role].Model; got != model.ClaudeModelHaiku {
			t.Errorf("reopened %s model = %q, want haiku", role, got)
		}
	}
}

func TestTuiSyncAppliesStrictTDDOverride(t *testing.T) {
	selection := model.Selection{StrictTDD: false}
	applyOverrides(&selection, &model.SyncOverrides{StrictTDD: k9Ptr(true)})
	if !selection.StrictTDD {
		t.Fatal("Selection.StrictTDD = false after applyOverrides with StrictTDD=true override; field is not being applied")
	}
}

func TestTuiSyncAppliesStrictTDDOverrideFalse(t *testing.T) {
	selection := model.Selection{StrictTDD: true}
	applyOverrides(&selection, &model.SyncOverrides{StrictTDD: k9Ptr(false)})
	if selection.StrictTDD {
		t.Fatal("Selection.StrictTDD = true after applyOverrides with StrictTDD=false override")
	}
}

func TestTuiSyncStrictTDDNilOverrideNoChange(t *testing.T) {
	selection := model.Selection{StrictTDD: true}
	applyOverrides(&selection, &model.SyncOverrides{StrictTDD: nil})
	if !selection.StrictTDD {
		t.Fatal("Selection.StrictTDD changed unexpectedly; nil override should not modify the field")
	}
}

func TestTuiSyncTargetAgentsOverridePersistedInstallState(t *testing.T) {
	home := t.TempDir()
	k9WriteState(t, home, state.InstallState{InstalledAgents: []string{"cursor"}})

	got := syncAgentIDs(home, &model.SyncOverrides{
		TargetAgents: []model.AgentID{model.AgentClaudeCode, model.AgentClaudeCode, ""},
	})
	if want := []model.AgentID{model.AgentClaudeCode}; !reflect.DeepEqual(got, want) {
		t.Fatalf("syncAgentIDs() = %v, want [claude-code]", got)
	}
}

func TestTuiSyncTargetAgentsFallsBackToDiscoveredAgents(t *testing.T) {
	home := t.TempDir()
	k9WriteState(t, home, state.InstallState{InstalledAgents: []string{"cursor", "claude-code"}})

	got := syncAgentIDs(home, nil)
	if want := []model.AgentID{model.AgentClaudeCode}; !reflect.DeepEqual(got, want) {
		t.Fatalf("syncAgentIDs(nil) = %v, want [claude-code] (retired agents are ignored)", got)
	}
}

func TestTuiSyncSelectionPreservesCustomPermissionExclusion(t *testing.T) {
	home := t.TempDir()
	if err := state.Write(home, state.InstallState{
		InstalledAgents:     []string{"opencode"},
		SelectionConfigured: true,
		Components:          []model.ComponentID{model.ComponentSkills},
		Skills:              []model.SkillID{model.SkillCognitiveDoc},
		Preset:              model.PresetID("custom"),
	}); err != nil {
		t.Fatal(err)
	}

	selection := model.Selection{
		Agents:     []model.AgentID{model.AgentClaudeCode},
		Components: []model.ComponentID{model.ComponentPermission},
		Preset:     model.PresetFullGentleman,
	}
	loadPersistedAssignments(home, &selection)

	kept := !selection.HasComponent(model.ComponentPermission) &&
		reflect.DeepEqual(selection.Skills, []model.SkillID{model.SkillCognitiveDoc}) &&
		selection.Preset == model.PresetID("custom")
	if !kept {
		t.Fatalf("TUI sync replaced custom selection: %#v", selection)
	}
}

func TestTuiSyncPreservesClaudeAssignments(t *testing.T) {
	saved := map[string]model.ClaudeModelAlias{
		"orchestrator": model.ClaudeModelOpus,
		"risk":         model.ClaudeModelHaiku,
		"lsh-judge-a":  model.ClaudeModelSonnet,
		"default":      model.ClaudeModelSonnet,
	}

	for _, phase := range []bool{false, true} {
		t.Run(fmt.Sprintf("phase=%t", phase), func(t *testing.T) {
			home := t.TempDir()
			initial := state.InstallState{InstalledAgents: []string{"claude-code"}}
			if phase {
				initial.ClaudePhaseAssignments = map[string]state.ClaudePhaseAssignmentState{}
				for role, alias := range saved {
					initial.ClaudePhaseAssignments[role] = state.ClaudePhaseAssignmentState{Model: string(alias)}
				}
			} else {
				initial.ClaudeModelAssignments = map[string]string{}
				for role, alias := range saved {
					initial.ClaudeModelAssignments[role] = string(alias)
				}
			}
			if err := state.Write(home, initial); err != nil {
				t.Fatal(err)
			}

			for i := range 2 {
				if _, err := tuiSync(home)(nil); err != nil {
					t.Fatalf("sync %d: %v", i, err)
				}

				after := k9ReadState(t, home)
				if !reflect.DeepEqual(after.ClaudePhaseAssignments, initial.ClaudePhaseAssignments) ||
					!reflect.DeepEqual(after.ClaudeModelAssignments, initial.ClaudeModelAssignments) {
					t.Fatalf("sync %d changed Claude preset assignments: phase=%v legacy=%v",
						i, after.ClaudePhaseAssignments, after.ClaudeModelAssignments)
				}

				var reopened model.Selection
				loadPersistedAssignments(home, &reopened)
				phases := reopened.ClaudePhaseAssignments
				if !phase {
					phases = model.ClaudePhaseAssignmentsFromLegacy(reopened.ClaudeModelAssignments)
				}
				picker := screens.NewClaudeModelPickerStateFromPhaseAssignments(phases)
				if risk := picker.Assignments["risk"]; risk.Model != model.ClaudeModelHaiku {
					t.Fatalf("sync %d reopened risk = %v, want haiku", i, risk)
				}

				skill, err := os.ReadFile(k9WriterHandoffSkill(home))
				if err != nil {
					t.Fatal(err)
				}
				if bytes.Contains(skill, []byte(k9OrchestratorRow)) {
					t.Fatal("persisted metadata must not expose an orchestrator model row in the parent prompt")
				}
			}
		})
	}
}

func TestTuiSyncClaudeModelConfigWritesSelectedAssignments(t *testing.T) {
	home := t.TempDir()
	setupMockHome(t, home)
	k9WriteState(t, home, state.InstallState{InstalledAgents: []string{"pi"}})

	assignments := map[string]model.ClaudeModelAlias{
		"risk":        model.ClaudeModelHaiku,
		"lsh-judge-a": model.ClaudeModelHaiku,
		"default":     model.ClaudeModelHaiku,
	}
	changed, err := tuiSync(home)(&model.SyncOverrides{
		TargetAgents:           []model.AgentID{model.AgentClaudeCode},
		ClaudeModelAssignments: assignments,
	})
	if err != nil {
		t.Fatalf("tuiSync Claude model config error: %v", err)
	}
	if len(changed) == 0 {
		t.Fatal("tuiSync Claude model config changed 0 files, want Claude assets written")
	}

	judge := k9ReadFile(t, filepath.Join(k9AgentsDir(home), "lsh-judge-a.md"))
	if !bytes.Contains(judge, []byte("model: haiku")) {
		t.Fatalf("lsh-judge-a.md did not receive selected model; got:\n%s", judge)
	}
	if _, err := os.Stat(filepath.Join(k9AgentsDir(home), "review-risk.md")); !os.IsNotExist(err) {
		t.Fatalf("review-risk.md agent was installed: %v", err)
	}

	persisted := k9ReadState(t, home)
	for key, want := range assignments {
		if got := persisted.ClaudeModelAssignments[key]; got != string(want) {
			t.Fatalf("ClaudeModelAssignments[%s] = %q, want %q", key, got, want)
		}
	}

	skill := k9ReadFile(t, k9WriterHandoffSkill(home))
	if bytes.Contains(skill, []byte(k9OrchestratorRow)) {
		t.Fatalf("Claude parent prompt should not expose orchestrator as a configurable model row; got:\n%s", skill)
	}
}

func TestTuiSyncModelConfigPropagatesAssignmentWriteFailure(t *testing.T) {
	home := t.TempDir()
	setupMockHome(t, home)
	original := state.InstallState{
		InstalledAgents:          []string{"claude-code"},
		CommunityToolsConfigured: true,
		ClaudeModelAssignments:   map[string]string{"review-risk": "haiku"},
	}
	k9WriteState(t, home, original)
	k9SymlinkState(t, home)

	_, err := tuiSync(home)(&model.SyncOverrides{
		TargetAgents:           []model.AgentID{model.AgentClaudeCode},
		ClaudeModelAssignments: map[string]model.ClaudeModelAlias{"risk": model.ClaudeModelSonnet},
	})
	if err == nil {
		t.Fatal("tuiSync() error = nil, want assignment persistence failure")
	}
	if got := k9ReadState(t, home); !reflect.DeepEqual(got, original) {
		t.Fatalf("state after failed tuiSync() = %#v, want %#v", got, original)
	}
}

func TestTuiSyncClaudePhaseAssignmentsPersistAndGenerateEffort(t *testing.T) {
	home := t.TempDir()
	setupMockHome(t, home)
	k9WriteState(t, home, state.InstallState{InstalledAgents: []string{"pi"}})

	phaseAssignments := model.ClaudePhaseAssignmentsFromLegacy(map[string]model.ClaudeModelAlias{
		"risk":        model.ClaudeModelSonnet,
		"lsh-judge-a": model.ClaudeModelSonnet,
		"default":     model.ClaudeModelSonnet,
	})
	phaseAssignments["risk"] = model.ClaudePhaseAssignment{Model: model.ClaudeModelSonnet, Effort: model.ClaudeEffortMax}
	sync := func() ([]string, error) {
		return tuiSync(home)(&model.SyncOverrides{
			TargetAgents:           []model.AgentID{model.AgentClaudeCode},
			ClaudePhaseAssignments: phaseAssignments,
		})
	}

	changed, err := sync()
	if err != nil {
		t.Fatalf("tuiSync Claude phase config error: %v", err)
	}
	if len(changed) == 0 {
		t.Fatal("tuiSync Claude phase config changed 0 files, want Claude assets written")
	}

	persisted := k9ReadState(t, home)
	risk, ok := persisted.ClaudePhaseAssignments["risk"]
	if !ok {
		t.Fatalf("persisted state missing claude_phase_assignments.risk: %v", persisted.ClaudePhaseAssignments)
	}
	if risk.Model != "sonnet" || risk.Effort != "max" {
		t.Fatalf("persisted review-risk = %v, want sonnet/max", risk)
	}
	if persisted.ClaudeModelAssignments != nil {
		t.Fatalf("legacy claude_model_assignments should be cleared when phase assignments are persisted; got %v", persisted.ClaudeModelAssignments)
	}

	agentsDir := k9AgentsDir(home)
	if _, err := os.Stat(filepath.Join(agentsDir, "review-risk.md")); !os.IsNotExist(err) {
		t.Fatalf("review-risk.md agent was installed: %v", err)
	}
	judgePath := filepath.Join(agentsDir, "lsh-judge-a.md")
	judge := k9ReadFile(t, judgePath)
	if !bytes.Contains(judge, []byte("model: sonnet")) || bytes.Contains(judge, []byte("effort:")) {
		t.Fatalf("default-effort judge should have model but omit effort frontmatter; got:\n%s", judge)
	}

	// A second identical sync must leave assets and state as they are.
	firstPhases := persisted.ClaudePhaseAssignments
	firstFiles := k9RelativeFiles(t, agentsDir)

	changed, err = sync()
	if err != nil {
		t.Fatalf("second tuiSync Claude phase config error: %v", err)
	}
	if len(changed) == 0 {
		t.Log("second tuiSync reported no file changes")
	}
	if files := k9RelativeFiles(t, agentsDir); !reflect.DeepEqual(files, firstFiles) {
		t.Fatalf("Claude agent file set changed after second sync: got %v want %v", files, firstFiles)
	}
	again, err := state.Read(home)
	if err != nil {
		t.Fatalf("state.Read after second sync: %v", err)
	}
	if !reflect.DeepEqual(again.ClaudePhaseAssignments, firstPhases) {
		t.Fatalf("ClaudePhaseAssignments changed after second sync: got %v want %v", again.ClaudePhaseAssignments, firstPhases)
	}
	judgeAgain, err := os.ReadFile(judgePath)
	if err != nil {
		t.Fatalf("ReadFile(%s) after second sync: %v", judgePath, err)
	}
	if !bytes.Equal(judgeAgain, judge) {
		t.Fatal("lsh-judge-a agent changed after idempotent sync")
	}
}

func TestLoadPersistedAssignmentsPopulatesEmptySelection(t *testing.T) {
	home := t.TempDir()
	k9WriteState(t, home, state.InstallState{
		InstalledAgents:        []string{"opencode"},
		ClaudeModelAssignments: map[string]string{"orchestrator": "opus", "sdd-apply": "sonnet"},
	})

	var selection model.Selection
	loadPersistedAssignments(home, &selection)
	if got := selection.ClaudeModelAssignments["orchestrator"]; got != model.ClaudeModelOpus {
		t.Errorf("persisted orchestrator metadata = %q, want opus", got)
	}
	if got := selection.ClaudeModelAssignments["sdd-apply"]; got != "sonnet" {
		t.Errorf("ClaudeModelAssignments[sdd-apply] = %q, want \"sonnet\"", got)
	}
}

func TestLoadPersistedAssignmentsDoesNotOverrideExisting(t *testing.T) {
	home := t.TempDir()
	k9WriteState(t, home, state.InstallState{ClaudeModelAssignments: map[string]string{"sdd-apply": "haiku"}})

	selection := model.Selection{ClaudeModelAssignments: map[string]model.ClaudeModelAlias{"sdd-apply": "opus"}}
	loadPersistedAssignments(home, &selection)
	if got := selection.ClaudeModelAssignments["sdd-apply"]; got != "opus" {
		t.Errorf("ClaudeModelAssignments[sdd-apply] = %q, want \"opus\" (should not be overwritten)", got)
	}
}

func TestPersistAssignmentsPreservesInstalledAgents(t *testing.T) {
	home := t.TempDir()
	k9WriteState(t, home, state.InstallState{InstalledAgents: []string{"claude-code", "opencode"}})

	_ = persistAssignments(home, model.Selection{
		ClaudeModelAssignments: map[string]model.ClaudeModelAlias{"orchestrator": "opus", "sdd-apply": "sonnet"},
	})

	got := k9ReadState(t, home)
	if len(got.InstalledAgents) != 2 {
		t.Fatalf("InstalledAgents = %v, want [claude-code opencode]", got.InstalledAgents)
	}
	if v := got.ClaudeModelAssignments["orchestrator"]; v != "opus" {
		t.Errorf("persisted orchestrator metadata = %q, want opus", v)
	}
	if v := got.ClaudeModelAssignments["sdd-apply"]; v != "sonnet" {
		t.Errorf("ClaudeModelAssignments[sdd-apply] = %q, want \"sonnet\"", v)
	}
}

func TestPersistAssignmentsClearsNonPhaseAssignmentMaps(t *testing.T) {
	home := t.TempDir()
	k9WriteState(t, home, state.InstallState{
		InstalledAgents:        []string{"opencode", "cursor", "kiro", "claude-code"},
		ClaudeModelAssignments: map[string]string{"sdd-apply": "sonnet"},
	})

	_ = persistAssignments(home, model.Selection{ClaudeModelAssignments: map[string]model.ClaudeModelAlias{}})

	got := k9ReadState(t, home)
	if got.ClaudeModelAssignments != nil {
		t.Fatalf("ClaudeModelAssignments = %v, want nil", got.ClaudeModelAssignments)
	}
	if len(got.InstalledAgents) != 4 {
		t.Fatalf("InstalledAgents = %v, want preserved agents", got.InstalledAgents)
	}
}

func TestApplyOverridesClaudePhaseAssignmentsClearsLegacyAssignments(t *testing.T) {
	selection := model.Selection{
		ClaudeModelAssignments: map[string]model.ClaudeModelAlias{"sdd-apply": model.ClaudeModelOpus},
	}
	applyOverrides(&selection, &model.SyncOverrides{ClaudePhaseAssignments: map[string]model.ClaudePhaseAssignment{}})

	if selection.ClaudeModelAssignments != nil {
		t.Fatalf("ClaudeModelAssignments = %v, want nil when phase assignments are provided", selection.ClaudeModelAssignments)
	}
	if selection.ClaudePhaseAssignments == nil {
		t.Fatal("ClaudePhaseAssignments = nil, want explicit override map")
	}
}

func TestPersistAssignmentsSkipsCorruptState(t *testing.T) {
	home := t.TempDir()
	path := state.Path(home)
	corrupt := []byte("{not valid json\n")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.WriteFile(path, corrupt, 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	_ = persistAssignments(home, model.Selection{ClaudeModelAssignments: map[string]model.ClaudeModelAlias{}})

	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if !bytes.Equal(got, corrupt) {
		t.Fatalf("state.json was overwritten after corrupt-state read error:\n%s", got)
	}
}

func TestPersistAssignmentsClearsClaudePhaseAssignments(t *testing.T) {
	home := t.TempDir()
	k9WriteState(t, home, state.InstallState{
		InstalledAgents:        []string{"claude-code"},
		ClaudeModelAssignments: map[string]string{"sdd-apply": "haiku"},
		ClaudePhaseAssignments: map[string]state.ClaudePhaseAssignmentState{
			"sdd-apply": {Model: "sonnet", Effort: "max"},
		},
	})

	_ = persistAssignments(home, model.Selection{ClaudePhaseAssignments: map[string]model.ClaudePhaseAssignment{}})

	got := k9ReadState(t, home)
	if got.ClaudePhaseAssignments != nil {
		t.Fatalf("ClaudePhaseAssignments = %v, want nil after explicit clear", got.ClaudePhaseAssignments)
	}
	if got.ClaudeModelAssignments != nil {
		t.Fatalf("ClaudeModelAssignments = %v, want nil after explicit phase clear", got.ClaudeModelAssignments)
	}
	if !reflect.DeepEqual(got.InstalledAgents, []string{"claude-code"}) {
		t.Fatalf("InstalledAgents = %v, want preserved claude-code", got.InstalledAgents)
	}
}

func TestPersistAssignmentsNoOpWhenEmpty(t *testing.T) {
	home := t.TempDir()
	k9WriteState(t, home, state.InstallState{InstalledAgents: []string{"opencode"}})
	path := filepath.Join(home, ".lsh", "state.json")

	before, _ := os.Stat(path)
	_ = persistAssignments(home, model.Selection{})
	after, _ := os.Stat(path)

	if before == nil || after == nil || !before.ModTime().Equal(after.ModTime()) {
		t.Error("persistAssignments() modified state.json when selection had no assignments")
	}
}

// k9SymlinkState moves the state file of home aside and leaves a symlink to
// it in its place, so that publishing a new state fails. The test is skipped
// when the platform cannot create the link.
func k9SymlinkState(t *testing.T, home string) string {
	t.Helper()
	path := state.Path(home)
	target := filepath.Join(home, ".lsh", "persisted-state.json")
	if err := os.Rename(path, target); err != nil {
		t.Fatalf("Rename: %v", err)
	}
	if err := os.Symlink(target, path); err != nil {
		t.Skipf("state symlink unavailable: %v", err)
	}
	return target
}
