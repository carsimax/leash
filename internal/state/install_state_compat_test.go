package state

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

// legacyAgentsOnlyState is the one-line state written by early releases.
const legacyAgentsOnlyState = "{\"installed_agents\":[\"claude-code\"]}\n"

// newStateHome returns an isolated home whose state folder is <home>/.lsh,
// whatever LSH_HOME the developer has set.
func newStateHome(t *testing.T) string {
	t.Helper()
	t.Setenv(HomeEnv, "")
	return t.TempDir()
}

// writeRawState stores content as the state file of home, byte for byte.
func writeRawState(t *testing.T, home, content string) {
	t.Helper()
	if err := os.MkdirAll(Dir(home), 0o755); err != nil {
		t.Fatalf("create state dir: %v", err)
	}
	if err := os.WriteFile(Path(home), []byte(content), 0o644); err != nil {
		t.Fatalf("write raw state: %v", err)
	}
}

// readRawState returns the state file of home as text.
func readRawState(t *testing.T, home string) string {
	t.Helper()
	data, err := os.ReadFile(Path(home))
	if err != nil {
		t.Fatalf("read raw state: %v", err)
	}
	return string(data)
}

// writeThenRead persists s and loads it back.
func writeThenRead(t *testing.T, home string, s InstallState) InstallState {
	t.Helper()
	writeState(t, home, s)
	return readState(t, home)
}

// readState loads the state of home, failing the test on error.
func readState(t *testing.T, home string) InstallState {
	t.Helper()
	got, err := Read(home)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	return got
}

// writeState persists s, failing the test on error.
func writeState(t *testing.T, home string, s InstallState) {
	t.Helper()
	if err := Write(home, s); err != nil {
		t.Fatalf("Write: %v", err)
	}
}

// replaceStateWithSymlink moves the state file aside and leaves a symlink to
// it at the state path; it returns the moved file's path.
func replaceStateWithSymlink(t *testing.T, home string) string {
	t.Helper()
	target := filepath.Join(home, stateDir, "persisted-state.json")
	if err := os.Rename(Path(home), target); err != nil {
		t.Fatalf("move state file aside: %v", err)
	}
	if err := os.Symlink(target, Path(home)); err != nil {
		t.Skipf("state symlink unavailable: %v", err)
	}
	return target
}

// utcAt returns a pointer to the given UTC wall time.
func utcAt(year int, month time.Month, day, hour, minute int) *time.Time {
	ts := time.Date(year, month, day, hour, minute, 0, 0, time.UTC)
	return &ts
}

// everyFieldInstallState sets every persisted field plus the two
// unserialized flags, leaving LastSyncedAt and OrchestratorMode zero.
func everyFieldInstallState() InstallState {
	return InstallState{
		InstalledAgents:          []string{"claude-code", "opencode"},
		InstalledBinaryVersion:   "1.2.3",
		ManagedAssetDigest:       "sha256:managed-assets",
		SelectionConfigured:      true,
		Components:               []model.ComponentID{model.ComponentEngram, model.ComponentSDD},
		Skills:                   []model.SkillID{model.SkillSDDInit, model.SkillWorkUnitCommits},
		Preset:                   model.PresetID("custom"),
		SDDMode:                  model.SDDModeMulti,
		StrictTDD:                true,
		CommunityTools:           []string{"codegraph"},
		CommunityToolsConfigured: true,
		ClaudeModelAssignments:   map[string]string{"sdd-explore": "sonnet"},
		ClaudePhaseAssignments:   map[string]ClaudePhaseAssignmentState{"sdd-apply": {Model: "opus", Effort: "max"}},
		Persona:                  "neutral",
		PersonaPresent:           true,
		LastUpdateCheck:          utcAt(2026, time.August, 12, 9, 30),
		PendingSync:              true,
		RDDMode:                  "off",
		RDDModeRecordedAt:        utcAt(2026, time.August, 12, 9, 0),
	}
}

func TestWriteReconciledAcceptsDesiredStateVisibleAfterWriteError(t *testing.T) {
	home := newStateHome(t)
	desired := InstallState{InstalledAgents: []string{"opencode"}}
	writeState(t, home, desired)
	data := []byte(readRawState(t, home))
	target := replaceStateWithSymlink(t, home)

	if err := WriteReconciled(home, desired); err != nil {
		t.Fatalf("WriteReconciled: %v", err)
	}
	after, err := os.ReadFile(target)
	if err != nil {
		t.Fatalf("read %s: %v", target, err)
	}
	if string(after) != string(data) {
		t.Errorf("persisted bytes changed:\ngot  %q\nwant %q", after, data)
	}
}

func TestLegacyStateWithRetiredAgentsLoads(t *testing.T) {
	home := newStateHome(t)
	writeRawState(t, home, `{"installed_agents":["claude-code","antigravity","gemini-cli","cursor","kiro-ide","kimi","qwen-code","windsurf","kilocode","vscode-copilot","github-copilot-cli","openclaw","trae-ide","hermes","conductor"],"antigravity_model_assignments":{"lsh-judge-a":"pro"},"kiro_model_assignments":{"default":"auto"},"claude_model_assignments":{"default":"sonnet"}}`)
	got := readState(t, home)
	if got.ClaudeModelAssignments["default"] != "sonnet" {
		t.Fatalf("ClaudeModelAssignments = %#v, want default=sonnet", got.ClaudeModelAssignments)
	}
	if len(got.InstalledAgents) == 0 || got.InstalledAgents[0] != "claude-code" {
		t.Fatalf("InstalledAgents = %#v, want the recorded list starting with claude-code", got.InstalledAgents)
	}
}

func TestInstallStatePreservesEveryField(t *testing.T) {
	expected := func() InstallState {
		want := everyFieldInstallState()
		want.StrictTDD = false
		return want
	}

	t.Run("JSON round-trip", func(t *testing.T) {
		got := writeThenRead(t, newStateHome(t), everyFieldInstallState())
		want := expected()
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("round trip lost data:\ngot  %#v\nwant %#v", got, want)
		}
	})
	t.Run("MergeAgents", func(t *testing.T) {
		got := MergeAgents(everyFieldInstallState(), []string{"opencode", "codex"})
		want := expected()
		want.InstalledAgents = []string{"claude-code", "opencode", "codex"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("MergeAgents lost data:\ngot  %#v\nwant %#v", got, want)
		}
	})
}

func TestMergeAgents(t *testing.T) {
	claudeAssignments := map[string]string{"sdd-explore": "sonnet", "sdd-archive": "haiku"}
	communityTools := []string{"codegraph"}
	cases := []struct {
		name      string
		existing  InstallState
		newAgents []string
		want      []string
	}{
		{
			name:      "empty existing state gets new agent",
			existing:  InstallState{},
			newAgents: []string{"pi"},
			want:      []string{"pi"},
		},
		{
			name:      "existing single agent plus new agent appended",
			existing:  InstallState{InstalledAgents: []string{"claude-code"}},
			newAgents: []string{"opencode"},
			want:      []string{"claude-code", "opencode"},
		},
		{
			name:      "duplicate agent is deduped",
			existing:  InstallState{InstalledAgents: []string{"opencode", "vscode-copilot", "codex"}},
			newAgents: []string{"opencode"},
			want:      []string{"opencode", "vscode-copilot", "codex"},
		},
		{
			name:      "existing multiple agents plus new agent appended",
			existing:  InstallState{InstalledAgents: []string{"opencode", "vscode-copilot", "codex"}},
			newAgents: []string{"pi"},
			want:      []string{"opencode", "vscode-copilot", "codex", "pi"},
		},
		{
			name: "model_assignments preserved across merge",
			existing: InstallState{
				InstalledAgents:          []string{"opencode"},
				CommunityTools:           communityTools,
				CommunityToolsConfigured: true,
				ClaudeModelAssignments:   claudeAssignments,
				Persona:                  "gentleman",
			},
			newAgents: []string{"pi"},
			want:      []string{"opencode", "pi"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := MergeAgents(tc.existing, tc.newAgents)
			if !reflect.DeepEqual(got.InstalledAgents, tc.want) {
				t.Errorf("InstalledAgents = %#v, want %#v", got.InstalledAgents, tc.want)
			}
			if !reflect.DeepEqual(got.ClaudeModelAssignments, tc.existing.ClaudeModelAssignments) {
				t.Errorf("ClaudeModelAssignments = %#v, want %#v", got.ClaudeModelAssignments, tc.existing.ClaudeModelAssignments)
			}
			if got.Persona != tc.existing.Persona {
				t.Errorf("Persona = %q, want %q", got.Persona, tc.existing.Persona)
			}
			if !reflect.DeepEqual(got.CommunityTools, tc.existing.CommunityTools) {
				t.Errorf("CommunityTools = %#v, want %#v", got.CommunityTools, tc.existing.CommunityTools)
			}
			if got.CommunityToolsConfigured != tc.existing.CommunityToolsConfigured {
				t.Errorf("CommunityToolsConfigured = %v, want %v", got.CommunityToolsConfigured, tc.existing.CommunityToolsConfigured)
			}
		})
	}
}

func TestCommunityToolsRoundTrip(t *testing.T) {
	got := writeThenRead(t, newStateHome(t), InstallState{
		InstalledAgents:          []string{"opencode"},
		CommunityTools:           []string{"codegraph"},
		CommunityToolsConfigured: true,
	})
	if !reflect.DeepEqual(got.CommunityTools, []string{"codegraph"}) {
		t.Fatalf("CommunityTools = %#v, want [codegraph]", got.CommunityTools)
	}
	if !got.CommunityToolsConfigured {
		t.Fatal("CommunityToolsConfigured = false, want true")
	}
}

func TestLegacySDDDecodesButNeverRestoresActiveSelection(t *testing.T) {
	var legacy InstallState
	raw := `{"selection_configured":true,"components":["sdd","engram"],"sdd_mode":"multi","strict_tdd":true}`
	if err := json.Unmarshal([]byte(raw), &legacy); err != nil {
		t.Fatalf("decode legacy state: %v", err)
	}
	if !slices.Contains(legacy.Components, model.ComponentSDD) || legacy.SDDMode != model.SDDModeMulti {
		t.Fatalf("decoded Components = %#v, SDDMode = %q; want sdd listed and mode multi", legacy.Components, legacy.SDDMode)
	}

	var selection model.Selection
	legacy.RestoreSelection(&selection)
	if selection.HasComponent(model.ComponentSDD) {
		t.Fatal("restored selection has component sdd")
	}
	if selection.SDDMode != "" {
		t.Fatalf("restored SDDMode = %q, want empty", selection.SDDMode)
	}
	if !selection.HasComponent(model.ComponentEngram) {
		t.Fatal("restored selection lost component engram")
	}
	if selection.StrictTDD {
		t.Fatal("restored StrictTDD = true, want false")
	}

	var fresh InstallState
	fresh.SetSelection(model.Selection{
		Components: []model.ComponentID{model.ComponentEngram, model.ComponentSDD},
		SDDMode:    model.SDDModeMulti,
		StrictTDD:  true,
	})
	if slices.Contains(fresh.Components, model.ComponentSDD) {
		t.Fatalf("SetSelection kept sdd: %#v", fresh.Components)
	}
	if fresh.SDDMode != "" {
		t.Fatalf("SetSelection SDDMode = %q, want empty", fresh.SDDMode)
	}
	if fresh.StrictTDD {
		t.Fatal("SetSelection StrictTDD = true, want false")
	}
}

func TestSelectionRoundTripPreservesPresenceAndExplicitEmpty(t *testing.T) {
	inputs := []InstallState{
		{
			SelectionConfigured: true,
			Components:          []model.ComponentID{model.ComponentSDD},
			Skills:              []model.SkillID{model.SkillSDDInit},
			Preset:              model.PresetID("custom"),
			SDDMode:             model.SDDModeMulti,
			StrictTDD:           true,
		},
		{
			SelectionConfigured: true,
			Components:          []model.ComponentID{},
			Skills:              []model.SkillID{},
			Preset:              model.PresetID("custom"),
		},
		{InstalledAgents: []string{"opencode"}},
	}
	for i, in := range inputs {
		home := newStateHome(t)
		writeState(t, home, in)
		got, err := Read(home)
		if err != nil ||
			got.SelectionConfigured != in.SelectionConfigured ||
			!slices.Equal(got.Components, in.Components) ||
			!slices.Equal(got.Skills, in.Skills) ||
			got.Preset != in.Preset ||
			got.SDDMode != in.SDDMode ||
			got.StrictTDD {
			t.Errorf("case %d: got %#v (err %v), input %#v", i, got, err, in)
		}
	}
}

func TestLegacyStrictTDDValuesDecodeButNeverWriteOrRestore(t *testing.T) {
	for _, v := range []string{"true", "false"} {
		t.Run(v, func(t *testing.T) {
			var legacy InstallState
			raw := `{"selection_configured":true,"strict_tdd":` + v + `,"persona":"neutral"}`
			if err := json.Unmarshal([]byte(raw), &legacy); err != nil {
				t.Fatalf("decode legacy state: %v", err)
			}

			selection := model.Selection{StrictTDD: true}
			legacy.RestoreSelection(&selection)
			if selection.StrictTDD {
				t.Fatal("restored StrictTDD = true, want false")
			}
			if selection.Persona != "" {
				t.Fatalf("restored Persona = %q, want empty", selection.Persona)
			}

			home := newStateHome(t)
			writeState(t, home, legacy)
			text := readRawState(t, home)
			if strings.Contains(text, `"strict_tdd"`) {
				t.Fatalf("written state contains \"strict_tdd\":\n%s", text)
			}
			if !strings.Contains(text, `"persona": "neutral"`) {
				t.Fatalf("written state lacks \"persona\": \"neutral\":\n%s", text)
			}
		})
	}
}

func TestWriteAndRead(t *testing.T) {
	agents := []string{"claude-code", "opencode"}
	got := writeThenRead(t, newStateHome(t), InstallState{InstalledAgents: agents})
	if !reflect.DeepEqual(got.InstalledAgents, agents) {
		t.Errorf("InstalledAgents = %#v, want %#v", got.InstalledAgents, agents)
	}
}

func TestPersonaRoundTrip(t *testing.T) {
	for _, name := range []string{"gentleman", "neutral", "custom"} {
		t.Run(name, func(t *testing.T) {
			got := writeThenRead(t, newStateHome(t), InstallState{InstalledAgents: []string{"claude-code"}, Persona: name})
			if got.Persona != name {
				t.Errorf("Persona = %q, want %q", got.Persona, name)
			}
		})
	}
}

func TestPersonaBackwardCompat(t *testing.T) {
	got := writeThenRead(t, newStateHome(t), InstallState{InstalledAgents: []string{"claude-code"}})
	if got.Persona != "" {
		t.Errorf("Persona = %q, want empty", got.Persona)
	}
}

func TestPersonaPresenceDistinguishesOmittedAndExplicitEmpty(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want bool
	}{
		{"omitted", `{"installed_agents":["pi"]}`, false},
		{"explicit empty", `{"installed_agents":["pi"],"persona":""}`, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			home := newStateHome(t)
			writeRawState(t, home, tc.raw)
			if got := readState(t, home); got.PersonaPresent != tc.want {
				t.Fatalf("PersonaPresent = %v, want %v", got.PersonaPresent, tc.want)
			}
		})
	}
}

func TestReadRejectsAmbiguousPersistedPersona(t *testing.T) {
	// The \u escapes below are written to disk as six-character JSON
	// escapes; the decoder, not Go, resolves them.
	cases := []struct {
		name string
		raw  string
		want string
	}{
		{"null document", `null`, `must contain a JSON object`},
		{"padded null document", " \n null \n", `must contain a JSON object`},
		{"duplicate unknown then neutral", `{"persona":"unknown","persona":"neutral"}`, `duplicate "persona" keys`},
		{"duplicate neutral then unknown", `{"persona":"neutral","persona":"unknown"}`, `duplicate "persona" keys`},
		{"duplicate valid values", `{"persona":"neutral","persona":"gentleman"}`, `duplicate "persona" keys`},
		{"duplicate via unicode escape", `{"persona":"unknown","pers\u006fna":"neutral"}`, `duplicate "persona" keys`},
		{"case variant alone", `{"installed_agents":["pi"],"Persona":""}`, `"Persona" must be spelled "persona"`},
		{"case variant before canonical", `{"PERSONA":"unknown","persona":"neutral"}`, `"PERSONA" must be spelled "persona"`},
		{"case variant after canonical", `{"persona":"unknown","Persona":"neutral"}`, `"Persona" must be spelled "persona"`},
		{"unicode fold variant", `{"persona":"unknown","per\u017fona":"neutral"}`, `must be spelled`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			home := newStateHome(t)
			writeRawState(t, home, tc.raw)
			_, err := Read(home)
			if err == nil {
				t.Fatalf("Read(%q) returned nil; want error containing %q", tc.raw, tc.want)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Read(%q) error = %q, want it to contain %q", tc.raw, err.Error(), tc.want)
			}
		})
	}
}

func TestReadNullStateAdvisesRestoreNotReset(t *testing.T) {
	home := newStateHome(t)
	writeRawState(t, home, "null")
	_, err := Read(home)
	if err == nil {
		t.Fatal("Read of a null document returned nil, want an error")
	}
	msg := err.Error()
	if strings.Contains(msg, "{}") {
		t.Fatalf("error suggests resetting to {}: %q", msg)
	}
	const advice = "restore a valid state file from a backup that keeps your intended persona and installation settings"
	if !strings.Contains(msg, advice) {
		t.Fatalf("error = %q, want it to contain %q", msg, advice)
	}
}

func TestReadAcceptsUnambiguousPersistedPersona(t *testing.T) {
	cases := []struct {
		name        string
		raw         string
		wantPersona string
		wantPresent bool
	}{
		{"canonical", `{"installed_agents":["pi"],"persona":"neutral"}`, "neutral", true},
		{"canonical escaped", `{"pers\u006fna":"custom"}`, "custom", true},
		{"missing legacy field", `{"installed_agents":["pi"]}`, "", false},
		{"empty object", `{}`, "", false},
		{"explicit null value", `{"persona":null}`, "", true},
		{"nested persona keys", `{"claude_model_assignments":{"persona":"a","Persona":"b"},"persona":"gentleman"}`, "gentleman", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			home := newStateHome(t)
			writeRawState(t, home, tc.raw)
			got := readState(t, home)
			if got.Persona != tc.wantPersona || got.PersonaPresent != tc.wantPresent {
				t.Fatalf("Persona = %q, PersonaPresent = %v; want %q, %v", got.Persona, got.PersonaPresent, tc.wantPersona, tc.wantPresent)
			}
		})
	}
}

func TestReadKeepsRejectingNonObjectAndTrailingDocuments(t *testing.T) {
	for _, raw := range []string{`[]`, `"persona"`, `1`, `{} {}`, `{"persona":"neutral"} null`, `{"persona":`} {
		home := newStateHome(t)
		writeRawState(t, home, raw)
		if _, err := Read(home); err == nil {
			t.Fatalf("Read(%q) returned nil, want an error", raw)
		}
	}
}

func TestWriteCreatesStateDir(t *testing.T) {
	home := newStateHome(t)
	writeState(t, home, InstallState{InstalledAgents: []string{"opencode"}})
	if _, err := os.Stat(filepath.Join(home, stateDir)); err != nil {
		t.Errorf("state dir missing after Write: %v", err)
	}
}

func TestWriteStateFilePath(t *testing.T) {
	home := newStateHome(t)
	want := filepath.Join(home, ".lsh", "state.json")
	if got := Path(home); got != want {
		t.Errorf("Path() = %q, want %q", got, want)
	}
}

func TestReadMissing(t *testing.T) {
	_, err := Read(newStateHome(t))
	if err == nil {
		t.Fatal("Read without a state file returned nil, want an error")
	}
	if !os.IsNotExist(err) {
		t.Logf("missing-state error is not an os.IsNotExist error: %v", err)
	}
}

func TestReadCorrupt(t *testing.T) {
	home := newStateHome(t)
	writeRawState(t, home, "not valid json {{{{")
	if _, err := Read(home); err == nil {
		t.Fatal("Read of corrupt JSON returned nil, want an error")
	}
}

func TestWriteOverwrite(t *testing.T) {
	home := newStateHome(t)
	writeState(t, home, InstallState{InstalledAgents: []string{"claude-code"}})
	writeState(t, home, InstallState{InstalledAgents: []string{"opencode", "gemini-cli"}})
	got := readState(t, home)
	if want := []string{"opencode", "gemini-cli"}; !reflect.DeepEqual(got.InstalledAgents, want) {
		t.Errorf("InstalledAgents = %#v, want %#v", got.InstalledAgents, want)
	}
}

func TestWriteFailurePreservesExistingState(t *testing.T) {
	home := newStateHome(t)
	original := InstallState{InstalledAgents: []string{"opencode"}, Persona: "neutral", PersonaPresent: true}
	writeState(t, home, original)
	replaceStateWithSymlink(t, home)

	if err := Write(home, InstallState{InstalledAgents: []string{"claude-code"}}); err == nil {
		t.Fatal("Write through a symlinked state file returned nil; want atomic replacement refusal")
	}
	got := readState(t, home)
	if !reflect.DeepEqual(got, original) {
		t.Errorf("state after refused write = %#v, want %#v", got, original)
	}
}

func TestWriteEmptyAgents(t *testing.T) {
	got := writeThenRead(t, newStateHome(t), InstallState{InstalledAgents: []string{}})
	if len(got.InstalledAgents) != 0 {
		t.Errorf("InstalledAgents = %#v, want empty", got.InstalledAgents)
	}
}

func TestModelAssignmentsRoundTrip(t *testing.T) {
	assignments := map[string]string{
		"orchestrator": "opus",
		"sdd-explore":  "sonnet",
		"sdd-propose":  "fable",
		"sdd-archive":  "haiku",
	}
	got := writeThenRead(t, newStateHome(t), InstallState{InstalledAgents: []string{"claude-code"}, ClaudeModelAssignments: assignments})
	if !reflect.DeepEqual(got.ClaudeModelAssignments, assignments) {
		t.Errorf("ClaudeModelAssignments = %#v, want %#v", got.ClaudeModelAssignments, assignments)
	}
}

func TestClaudePhaseAssignmentsRoundTrip(t *testing.T) {
	assignments := map[string]ClaudePhaseAssignmentState{
		"sdd-apply":   {Model: "sonnet", Effort: "max"},
		"sdd-archive": {Model: "haiku"},
	}
	got := writeThenRead(t, newStateHome(t), InstallState{InstalledAgents: []string{"claude-code"}, ClaudePhaseAssignments: assignments})
	if !reflect.DeepEqual(got.ClaudePhaseAssignments, assignments) {
		t.Errorf("ClaudePhaseAssignments = %#v, want %#v", got.ClaudePhaseAssignments, assignments)
	}
}

func TestLegacyModelAssignmentsFieldIsIgnored(t *testing.T) {
	home := newStateHome(t)
	writeRawState(t, home, `{"installed_agents":["opencode"],"model_assignments":{"sdd-apply":{"provider_id":"anthropic","model_id":"claude-opus-4"}}}`+"\n")
	got := readState(t, home)
	if want := []string{"opencode"}; !reflect.DeepEqual(got.InstalledAgents, want) {
		t.Errorf("InstalledAgents = %#v, want %#v", got.InstalledAgents, want)
	}
}

func TestBackwardCompatNoAssignments(t *testing.T) {
	home := newStateHome(t)
	writeRawState(t, home, legacyAgentsOnlyState)
	got := readState(t, home)
	if want := []string{"claude-code"}; !reflect.DeepEqual(got.InstalledAgents, want) {
		t.Errorf("InstalledAgents = %#v, want %#v", got.InstalledAgents, want)
	}
	if got.ClaudeModelAssignments != nil {
		t.Errorf("ClaudeModelAssignments = %#v, want nil", got.ClaudeModelAssignments)
	}
}

func TestLastUpdateCheck_RoundTrip(t *testing.T) {
	home := newStateHome(t)
	ts := *utcAt(2026, time.June, 14, 12, 0)
	got := writeThenRead(t, home, InstallState{InstalledAgents: []string{"claude-code"}, LastUpdateCheck: &ts})
	if got.LastUpdateCheck == nil || !got.LastUpdateCheck.Equal(ts) {
		t.Errorf("LastUpdateCheck = %v, want %v", got.LastUpdateCheck, ts)
	}
	if text := readRawState(t, home); !strings.Contains(text, "last_update_check") {
		t.Errorf("state file lacks last_update_check:\n%s", text)
	}
}

func TestLastUpdateCheck_OmitWhenZero(t *testing.T) {
	home := newStateHome(t)
	writeState(t, home, InstallState{InstalledAgents: []string{"claude-code"}})
	if text := readRawState(t, home); strings.Contains(text, "last_update_check") {
		t.Errorf("state file contains last_update_check:\n%s", text)
	}
}

func TestLastUpdateCheck_BackwardCompat(t *testing.T) {
	home := newStateHome(t)
	writeRawState(t, home, legacyAgentsOnlyState)
	if got := readState(t, home); got.LastUpdateCheck != nil {
		t.Errorf("LastUpdateCheck = %v, want nil", got.LastUpdateCheck)
	}
}

func TestMergeAgents_PreservesLastUpdateCheck(t *testing.T) {
	ts := *utcAt(2026, time.June, 14, 10, 0)
	got := MergeAgents(InstallState{InstalledAgents: []string{"claude-code"}, LastUpdateCheck: &ts}, []string{"opencode"})
	if got.LastUpdateCheck == nil || !got.LastUpdateCheck.Equal(ts) {
		t.Errorf("LastUpdateCheck = %v, want %v", got.LastUpdateCheck, ts)
	}
}

func TestPendingSync_RoundTrip(t *testing.T) {
	home := newStateHome(t)
	got := writeThenRead(t, home, InstallState{InstalledAgents: []string{"claude-code"}, PendingSync: true})
	if !got.PendingSync {
		t.Error("PendingSync = false, want true")
	}
	if text := readRawState(t, home); !strings.Contains(text, "pending_sync") {
		t.Errorf("state file lacks pending_sync:\n%s", text)
	}
}

func TestPendingSync_OmitWhenFalse(t *testing.T) {
	home := newStateHome(t)
	writeState(t, home, InstallState{InstalledAgents: []string{"claude-code"}})
	if text := readRawState(t, home); strings.Contains(text, "pending_sync") {
		t.Errorf("state file contains pending_sync:\n%s", text)
	}
}

func TestPendingSync_BackwardCompat(t *testing.T) {
	home := newStateHome(t)
	writeRawState(t, home, legacyAgentsOnlyState)
	if got := readState(t, home); got.PendingSync {
		t.Error("PendingSync = true, want false")
	}
}

func TestMergeAgents_PreservesPendingSync(t *testing.T) {
	got := MergeAgents(InstallState{InstalledAgents: []string{"claude-code"}, PendingSync: true}, []string{"opencode"})
	if !got.PendingSync {
		t.Error("PendingSync = false after MergeAgents, want true")
	}
}

func TestRDDMode_RoundTrip(t *testing.T) {
	home := newStateHome(t)
	recorded := time.Now().UTC().Truncate(time.Second)
	got := writeThenRead(t, home, InstallState{InstalledAgents: []string{"claude-code"}, RDDMode: "off", RDDModeRecordedAt: &recorded})
	if got.RDDMode != "off" {
		t.Errorf("RDDMode = %q, want off", got.RDDMode)
	}
	if got.RDDModeRecordedAt == nil || !got.RDDModeRecordedAt.Equal(recorded) {
		t.Errorf("RDDModeRecordedAt = %v, want %v", got.RDDModeRecordedAt, recorded)
	}
	text := readRawState(t, home)
	for _, key := range []string{"rdd_mode", "rdd_mode_recorded_at"} {
		if !strings.Contains(text, key) {
			t.Errorf("state file lacks %s:\n%s", key, text)
		}
	}
}

func TestRDDMode_BackwardCompat(t *testing.T) {
	home := newStateHome(t)
	writeRawState(t, home, legacyAgentsOnlyState)
	got := readState(t, home)
	if got.RDDMode != "" {
		t.Errorf("RDDMode = %q, want empty", got.RDDMode)
	}
	if got.RDDModeRecordedAt != nil {
		t.Errorf("RDDModeRecordedAt = %v, want nil", got.RDDModeRecordedAt)
	}
	if text := readRawState(t, home); strings.Contains(text, "rdd_mode") {
		t.Errorf("Read rewrote the state file with rdd_mode:\n%s", text)
	}
}

func TestMergeAgents_PreservesRDDMode(t *testing.T) {
	recorded := time.Now().UTC()
	got := MergeAgents(InstallState{InstalledAgents: []string{"claude-code"}, RDDMode: "off", RDDModeRecordedAt: &recorded}, []string{"opencode"})
	if got.RDDMode != "off" {
		t.Errorf("RDDMode = %q, want off", got.RDDMode)
	}
	if got.RDDModeRecordedAt == nil || !got.RDDModeRecordedAt.Equal(recorded) {
		t.Errorf("RDDModeRecordedAt = %v, want %v", got.RDDModeRecordedAt, recorded)
	}
}

func TestLastSyncedAt_RoundTrip(t *testing.T) {
	home := newStateHome(t)
	ts := *utcAt(2026, time.August, 30, 12, 0)
	got := writeThenRead(t, home, InstallState{InstalledAgents: []string{"codex"}, LastSyncedAt: &ts})
	if got.LastSyncedAt == nil || !got.LastSyncedAt.Equal(ts) {
		t.Errorf("LastSyncedAt = %v, want %v", got.LastSyncedAt, ts)
	}
	if text := readRawState(t, home); !strings.Contains(text, "last_synced_at") {
		t.Errorf("state file lacks last_synced_at:\n%s", text)
	}
}

func TestLastSyncedAt_OmitWhenZero(t *testing.T) {
	home := newStateHome(t)
	writeState(t, home, InstallState{InstalledAgents: []string{"codex"}})
	if text := readRawState(t, home); strings.Contains(text, "last_synced_at") {
		t.Errorf("state file contains last_synced_at:\n%s", text)
	}
}

func TestLastSyncedAt_BackwardCompat(t *testing.T) {
	home := newStateHome(t)
	writeRawState(t, home, "{\"installed_agents\":[\"codex\"]}\n")
	if got := readState(t, home); got.LastSyncedAt != nil {
		t.Errorf("LastSyncedAt = %v, want nil", got.LastSyncedAt)
	}
}

func TestMergeAgents_PreservesLastSyncedAt(t *testing.T) {
	ts := *utcAt(2026, time.August, 30, 10, 0)
	got := MergeAgents(InstallState{InstalledAgents: []string{"codex"}, LastSyncedAt: &ts}, []string{"opencode"})
	if got.LastSyncedAt == nil || !got.LastSyncedAt.Equal(ts) {
		t.Errorf("LastSyncedAt = %v, want %v", got.LastSyncedAt, ts)
	}
}

// assertRewriteDropsKeys loads home, writes the result back and fails for
// every retired key still present in the rewritten file.
func assertRewriteDropsKeys(t *testing.T, home string, keys []string, fatal bool) {
	t.Helper()
	got := readState(t, home)
	if !slices.Contains(got.InstalledAgents, "claude-code") {
		t.Fatalf("InstalledAgents = %#v, want claude-code listed", got.InstalledAgents)
	}
	writeState(t, home, got)
	text := readRawState(t, home)
	for _, key := range keys {
		if strings.Contains(text, key) {
			if fatal {
				t.Fatalf("rewritten state still contains %s:\n%s", key, text)
			}
			t.Errorf("rewritten state still contains %s:\n%s", key, text)
		}
	}
}

func TestLegacyStateWithPiAndOpenCodeFieldsLoadsAndDropsThem(t *testing.T) {
	home := newStateHome(t)
	writeRawState(t, home, `{"installed_agents":["pi","claude-code"],"pi_background_subagents":"on","opencode_background_subagents":"off"}`)
	assertRewriteDropsKeys(t, home, []string{"pi_background_subagents", "opencode_background_subagents"}, true)
}

func TestLegacyStateWithOpenCodeFieldsLoads(t *testing.T) {
	home := newStateHome(t)
	writeRawState(t, home, `{"installed_agents":["opencode","claude-code"],"opencode_background_subagents":"on","model_assignments":{"gentle-orchestrator":{"provider_id":"anthropic","model_id":"claude-opus-4"}}}`)
	got := readState(t, home)
	if !slices.Contains(got.InstalledAgents, "claude-code") {
		t.Fatalf("InstalledAgents = %#v, want claude-code listed", got.InstalledAgents)
	}
}

func TestLegacyStateWithCodexFieldsLoads(t *testing.T) {
	home := newStateHome(t)
	writeRawState(t, home, `{"installed_agents":["codex","claude-code"],"codexModelAssignments":{"sdd-apply":"high"},"codexOrchestratorAssignment":{"model":"gpt-5.6","effort":"high"},"codexServiceTier":"priority","codexCarrilModelAssignments":{"sdd-strong":"gpt-5.6-sol"},"codexPhaseModelAssignments":{"sdd-init":"gpt-5.6-luna"}}`)
	assertRewriteDropsKeys(t, home, []string{
		"codexModelAssignments",
		"codexOrchestratorAssignment",
		"codexServiceTier",
		"codexCarrilModelAssignments",
		"codexPhaseModelAssignments",
	}, false)
}

func TestReadDropsRetiredComponentIDs(t *testing.T) {
	home := newStateHome(t)
	writeRawState(t, home, `{"installed_agents":["claude-code"],"components":["persona","opencode-gentle-logo","sdd","skills"]}`)
	got := readState(t, home)
	want := []model.ComponentID{model.ComponentPersona, model.ComponentSDD, model.ComponentSkills}
	if !reflect.DeepEqual(got.Components, want) {
		t.Errorf("Components = %#v, want %#v", got.Components, want)
	}
}

func TestReadDropsRetiredThemeComponentIDs(t *testing.T) {
	home := newStateHome(t)
	writeRawState(t, home, `{"installed_agents":["claude-code"],"components":["persona","theme","claude-theme","skills"]}`)
	got := readState(t, home)
	want := []model.ComponentID{model.ComponentPersona, model.ComponentSkills}
	if !reflect.DeepEqual(got.Components, want) {
		t.Errorf("Components = %#v, want %#v", got.Components, want)
	}
}

func TestEffectiveOrchestratorMode(t *testing.T) {
	for _, stored := range []string{"", "organic", "full-delegation", "bogus", "Organic"} {
		if got := (InstallState{OrchestratorMode: stored}).EffectiveOrchestratorMode(); got != "full-delegation" {
			t.Errorf("EffectiveOrchestratorMode() with stored %q = %q, want full-delegation", stored, got)
		}
	}
}
