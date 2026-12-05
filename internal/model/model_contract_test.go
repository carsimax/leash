package model_test

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

func TestContractStringConstantValues(t *testing.T) {
	tests := []struct {
		name string
		got  string
		want string
	}{
		{"AgentClaudeCode", string(model.AgentClaudeCode), "claude-code"},
		{"TierFull", string(model.TierFull), "full"},
		{"ComponentEngram", string(model.ComponentEngram), "engram"},
		{"ComponentSDD", string(model.ComponentSDD), "sdd"},
		{"ComponentSkills", string(model.ComponentSkills), "skills"},
		{"ComponentPersona", string(model.ComponentPersona), "persona"},
		{"ComponentPermission", string(model.ComponentPermission), "permissions"},
		{"ComponentGGA", string(model.ComponentGGA), "gga"},
		{"ComponentContext7", string(model.ComponentContext7), "context7"},
		{"UninstallModePartial", string(model.UninstallModePartial), "partial"},
		{"UninstallModeFull", string(model.UninstallModeFull), "full"},
		{"UninstallModeFullRemove", string(model.UninstallModeFullRemove), "full-remove"},
		{"UninstallModeCleanInstall", string(model.UninstallModeCleanInstall), "clean-install"},
		{"EngramUninstallScopeGlobal", string(model.EngramUninstallScopeGlobal), "global"},
		{"EngramUninstallScopeProject", string(model.EngramUninstallScopeProject), "project"},
		{"SkillSDDInit", string(model.SkillSDDInit), "sdd-init"},
		{"SkillSDDApply", string(model.SkillSDDApply), "sdd-apply"},
		{"SkillSDDVerify", string(model.SkillSDDVerify), "sdd-verify"},
		{"SkillSDDExplore", string(model.SkillSDDExplore), "sdd-explore"},
		{"SkillSDDResearch", string(model.SkillSDDResearch), "sdd-research"},
		{"SkillSDDPropose", string(model.SkillSDDPropose), "sdd-propose"},
		{"SkillSDDSpec", string(model.SkillSDDSpec), "sdd-spec"},
		{"SkillSDDDesign", string(model.SkillSDDDesign), "sdd-design"},
		{"SkillSDDTasks", string(model.SkillSDDTasks), "sdd-tasks"},
		{"SkillSDDArchive", string(model.SkillSDDArchive), "sdd-archive"},
		{"SkillSDDOnboard", string(model.SkillSDDOnboard), "sdd-onboard"},
		{"SkillGoTesting", string(model.SkillGoTesting), "go-testing"},
		{"SkillCreator", string(model.SkillCreator), "skill-creator"},
		{"SkillImprover", string(model.SkillImprover), "skill-improver"},
		{"SkillJudgmentDay", string(model.SkillJudgmentDay), "lsh-judgment"},
		{"SkillSkillRegistry", string(model.SkillSkillRegistry), "skill-registry"},
		{"SkillChainedPR", string(model.SkillChainedPR), "chained-pr"},
		{"SkillCognitiveDoc", string(model.SkillCognitiveDoc), "cognitive-doc-design"},
		{"SkillWorkUnitCommits", string(model.SkillWorkUnitCommits), "work-unit-commits"},
		{"SkillRDDDefectWorkflow", string(model.SkillRDDDefectWorkflow), "lsh-review-defect-workflow"},
		{"SkillLshBench", string(model.SkillLshBench), "lsh-bench"},
		{"SkillTUIDesign", string(model.SkillTUIDesign), "tui-design"},
		{"SkillDebugging", string(model.SkillDebugging), "lsh-debugging"},
		{"SkillDiagnose", string(model.SkillDiagnose), "lsh-diagnose"},
		{"PersonaNeutral", string(model.PersonaNeutral), "neutral"},
		{"PresetFullGentleman", string(model.PresetFullGentleman), "full-gentleman"},
		{"SDDModeSingle", string(model.SDDModeSingle), "single"},
		{"SDDModeMulti", string(model.SDDModeMulti), "multi"},
		{"CommunityToolCodeGraph", string(model.CommunityToolCodeGraph), "codegraph"},
		{"ClaudeModelFable", string(model.ClaudeModelFable), "fable"},
		{"ClaudeModelOpus", string(model.ClaudeModelOpus), "opus"},
		{"ClaudeModelSonnet", string(model.ClaudeModelSonnet), "sonnet"},
		{"ClaudeModelHaiku", string(model.ClaudeModelHaiku), "haiku"},
		{"ClaudeEffortDefault", string(model.ClaudeEffortDefault), ""},
		{"ClaudeEffortLow", string(model.ClaudeEffortLow), "low"},
		{"ClaudeEffortMedium", string(model.ClaudeEffortMedium), "medium"},
		{"ClaudeEffortHigh", string(model.ClaudeEffortHigh), "high"},
		{"ClaudeEffortXHigh", string(model.ClaudeEffortXHigh), "xhigh"},
		{"ClaudeEffortMax", string(model.ClaudeEffortMax), "max"},
		{"PlanStatusPending", string(model.PlanStatusPending), "pending"},
		{"PlanStatusRunning", string(model.PlanStatusRunning), "running"},
		{"PlanStatusSucceeded", string(model.PlanStatusSucceeded), "succeeded"},
		{"PlanStatusFailed", string(model.PlanStatusFailed), "failed"},
		{"RunResultSkipped", string(model.RunResultSkipped), "skipped"},
		{"RunResultSuccess", string(model.RunResultSuccess), "success"},
		{"RunResultFailed", string(model.RunResultFailed), "failed"},
	}
	for _, tt := range tests {
		if tt.got != tt.want {
			t.Errorf("%s = %q, want %q", tt.name, tt.got, tt.want)
		}
	}
}

func TestContractStrategyConstantsAreZero(t *testing.T) {
	if model.StrategyMarkdownSections != 0 {
		t.Errorf("StrategyMarkdownSections = %d, want 0", model.StrategyMarkdownSections)
	}
	if model.StrategySeparateMCPFiles != 0 {
		t.Errorf("StrategySeparateMCPFiles = %d, want 0", model.StrategySeparateMCPFiles)
	}
	var prompt model.SystemPromptStrategy
	var mcp model.MCPStrategy
	if prompt != model.StrategyMarkdownSections || mcp != model.StrategySeparateMCPFiles {
		t.Error("zero values of the strategy types must equal the only declared strategies")
	}
}

func TestContractDefaultComponentsOrderAndFreshness(t *testing.T) {
	want := []model.ComponentID{"engram", "skills", "permissions", "persona"}
	got := model.DefaultComponents()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("DefaultComponents() = %v, want %v", got, want)
	}
	got[0] = "mutated"
	_ = append(got[:1], "extra")
	if again := model.DefaultComponents(); !reflect.DeepEqual(again, want) {
		t.Fatalf("DefaultComponents() after caller mutation = %v, want %v", again, want)
	}
}

func TestContractClaudeModelAliasString(t *testing.T) {
	for _, value := range []string{"fable", "opus", "sonnet", "haiku", "", "Anything Else"} {
		if got := model.ClaudeModelAlias(value).String(); got != value {
			t.Errorf("ClaudeModelAlias(%q).String() = %q", value, got)
		}
	}
}

func TestContractClaudeEffortValid(t *testing.T) {
	tests := []struct {
		effort model.ClaudeEffort
		want   bool
	}{
		{"", true}, {"low", true}, {"medium", true}, {"high", true}, {"xhigh", true}, {"max", true},
		{"default", false}, {"LOW", false}, {" low", false}, {"minimal", false}, {"none", false},
	}
	for _, tt := range tests {
		if got := tt.effort.Valid(); got != tt.want {
			t.Errorf("ClaudeEffort(%q).Valid() = %v, want %v", tt.effort, got, tt.want)
		}
	}
}

func TestContractClaudeEffortsForModelReturnsFreshSlice(t *testing.T) {
	for _, alias := range []model.ClaudeModelAlias{"opus", "bogus", ""} {
		first := model.ClaudeEffortsForModel(alias)
		want := append([]model.ClaudeEffort(nil), first...)
		first[0] = "mutated"
		if got := model.ClaudeEffortsForModel(alias); !reflect.DeepEqual(got, want) {
			t.Errorf("ClaudeEffortsForModel(%q) after caller mutation = %v, want %v", alias, got, want)
		}
	}
	if got := model.ClaudeEffortsForModel(""); !reflect.DeepEqual(got, []model.ClaudeEffort{""}) {
		t.Errorf("ClaudeEffortsForModel(\"\") = %v, want only the default effort", got)
	}
}

func TestContractClaudeEffortAllowedForModel(t *testing.T) {
	tests := []struct {
		alias  model.ClaudeModelAlias
		effort model.ClaudeEffort
		want   bool
	}{
		{"fable", "", true},
		{"fable", "max", true},
		{"opus", "xhigh", true},
		{"sonnet", "low", true},
		{"haiku", "high", true},
		{"haiku", "medium", true},
		{"opus", "bogus", false},
		{"opus", "MAX", false},
		// An unknown model still allows the inherit-default effort, and only that.
		{"bogus", "", true},
		{"", "", true},
		{"bogus", "low", false},
		{"", "max", false},
		{"bogus", "bogus", false},
	}
	for _, tt := range tests {
		if got := model.ClaudeEffortAllowedForModel(tt.alias, tt.effort); got != tt.want {
			t.Errorf("ClaudeEffortAllowedForModel(%q, %q) = %v, want %v", tt.alias, tt.effort, got, tt.want)
		}
	}
}

func TestContractClaudePhaseAssignmentValid(t *testing.T) {
	tests := []struct {
		assignment model.ClaudePhaseAssignment
		want       bool
	}{
		{model.ClaudePhaseAssignment{Model: "opus"}, true},
		{model.ClaudePhaseAssignment{Model: "haiku", Effort: "max"}, true},
		{model.ClaudePhaseAssignment{Model: "fable", Effort: "xhigh"}, true},
		{model.ClaudePhaseAssignment{}, false},
		{model.ClaudePhaseAssignment{Effort: "low"}, false},
		{model.ClaudePhaseAssignment{Model: "bogus"}, false},
		{model.ClaudePhaseAssignment{Model: "opus", Effort: "bogus"}, false},
	}
	for _, tt := range tests {
		if got := tt.assignment.Valid(); got != tt.want {
			t.Errorf("%+v.Valid() = %v, want %v", tt.assignment, got, tt.want)
		}
	}
}

func TestContractClaudePhaseAssignmentJSON(t *testing.T) {
	tests := []struct {
		assignment model.ClaudePhaseAssignment
		want       string
	}{
		{model.ClaudePhaseAssignment{Model: "opus", Effort: "high"}, `{"model":"opus","effort":"high"}`},
		{model.ClaudePhaseAssignment{Model: "sonnet"}, `{"model":"sonnet"}`},
		{model.ClaudePhaseAssignment{}, `{"model":""}`},
	}
	for _, tt := range tests {
		raw, err := json.Marshal(tt.assignment)
		if err != nil {
			t.Fatalf("Marshal(%+v): %v", tt.assignment, err)
		}
		if string(raw) != tt.want {
			t.Errorf("Marshal(%+v) = %s, want %s", tt.assignment, raw, tt.want)
		}
		var back model.ClaudePhaseAssignment
		if err := json.Unmarshal(raw, &back); err != nil {
			t.Fatalf("Unmarshal(%s): %v", raw, err)
		}
		if back != tt.assignment {
			t.Errorf("round trip of %+v = %+v", tt.assignment, back)
		}
	}
}

func TestContractClaudePhaseAssignmentsFromLegacy(t *testing.T) {
	if got := model.ClaudePhaseAssignmentsFromLegacy(nil); got != nil {
		t.Errorf("nil legacy map = %#v, want a nil map", got)
	}
	empty := model.ClaudePhaseAssignmentsFromLegacy(map[string]model.ClaudeModelAlias{})
	if empty == nil || len(empty) != 0 {
		t.Errorf("empty legacy map = %#v, want a non-nil empty map", empty)
	}
	onlyInvalid := model.ClaudePhaseAssignmentsFromLegacy(map[string]model.ClaudeModelAlias{"a": "bogus", "b": ""})
	if onlyInvalid == nil || len(onlyInvalid) != 0 {
		t.Errorf("legacy map with only invalid aliases = %#v, want a non-nil empty map", onlyInvalid)
	}

	legacy := map[string]model.ClaudeModelAlias{"": "fable", "any key": "haiku", "bad": "OPUS"}
	got := model.ClaudePhaseAssignmentsFromLegacy(legacy)
	want := map[string]model.ClaudePhaseAssignment{"": {Model: "fable"}, "any key": {Model: "haiku"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("converted = %#v, want %#v", got, want)
	}
	if len(legacy) != 3 || legacy["bad"] != "OPUS" {
		t.Errorf("input map was modified: %#v", legacy)
	}
}

func TestContractResolveClaudeAssignment(t *testing.T) {
	sonnetMedium := model.ClaudePhaseAssignment{Model: "sonnet", Effort: "medium"}
	opusMedium := model.ClaudePhaseAssignment{Model: "opus", Effort: "medium"}
	tests := []struct {
		name   string
		legacy map[string]model.ClaudeModelAlias
		phases map[string]model.ClaudePhaseAssignment
		role   string
		want   model.ClaudePhaseAssignment
	}{
		{name: "unknown role uses the built-in default row", role: "no-such-role", want: sonnetMedium},
		{name: "empty role uses the built-in default row", role: "", want: sonnetMedium},
		{name: "role names are case-sensitive", role: "RISK", want: sonnetMedium},
		{name: "known role uses its own row", role: "risk", want: opusMedium},
		{
			name:   "legacy replaces the whole row, dropping the built-in effort",
			legacy: map[string]model.ClaudeModelAlias{"risk": "haiku"},
			role:   "risk",
			want:   model.ClaudePhaseAssignment{Model: "haiku"},
		},
		{
			name:   "invalid legacy alias is ignored",
			legacy: map[string]model.ClaudeModelAlias{"risk": "bogus"},
			role:   "risk",
			want:   opusMedium,
		},
		{
			name:   "legacy default row serves unknown roles",
			legacy: map[string]model.ClaudeModelAlias{"default": "fable"},
			role:   "no-such-role",
			want:   model.ClaudePhaseAssignment{Model: "fable"},
		},
		{
			name:   "phase default row serves unknown roles",
			legacy: map[string]model.ClaudeModelAlias{"default": "fable"},
			phases: map[string]model.ClaudePhaseAssignment{"default": {Model: "haiku", Effort: "low"}},
			role:   "no-such-role",
			want:   model.ClaudePhaseAssignment{Model: "haiku", Effort: "low"},
		},
		{
			name:   "custom role outside the built-in table resolves from legacy",
			legacy: map[string]model.ClaudeModelAlias{"sdd-apply": "opus"},
			role:   "sdd-apply",
			want:   model.ClaudePhaseAssignment{Model: "opus"},
		},
		{
			name:   "custom role outside the built-in table resolves from phases",
			phases: map[string]model.ClaudePhaseAssignment{"sdd-apply": {Model: "fable", Effort: "max"}},
			role:   "sdd-apply",
			want:   model.ClaudePhaseAssignment{Model: "fable", Effort: "max"},
		},
		{
			name:   "invalid phase leaves the legacy choice in place",
			legacy: map[string]model.ClaudeModelAlias{"risk": "haiku"},
			phases: map[string]model.ClaudePhaseAssignment{"risk": {Model: "opus", Effort: "bogus"}},
			role:   "risk",
			want:   model.ClaudePhaseAssignment{Model: "haiku"},
		},
		{
			name:   "valid phase with default effort wins over legacy",
			legacy: map[string]model.ClaudeModelAlias{"risk": "haiku"},
			phases: map[string]model.ClaudePhaseAssignment{"risk": {Model: "sonnet"}},
			role:   "risk",
			want:   model.ClaudePhaseAssignment{Model: "sonnet"},
		},
		{
			name:   "empty maps behave like nil",
			legacy: map[string]model.ClaudeModelAlias{},
			phases: map[string]model.ClaudePhaseAssignment{},
			role:   "lsh-explore",
			want:   model.ClaudePhaseAssignment{Model: "haiku", Effort: "medium"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			legacyBefore := len(tt.legacy)
			phasesBefore := len(tt.phases)
			if got := model.ResolveClaudeAssignment(tt.legacy, tt.phases, tt.role); got != tt.want {
				t.Errorf("ResolveClaudeAssignment(%q) = %+v, want %+v", tt.role, got, tt.want)
			}
			if len(tt.legacy) != legacyBefore || len(tt.phases) != phasesBefore {
				t.Errorf("inputs were modified: legacy=%v phases=%v", tt.legacy, tt.phases)
			}
		})
	}
	if got := model.ClaudeDefaultAssignments()["risk"]; got != opusMedium {
		t.Errorf("built-in table changed after resolving with overrides: risk = %+v", got)
	}
}

func TestContractRenderClaudeODDAssignmentsExactOutput(t *testing.T) {
	header := "| ODD worker class | Model | Effort |\n|---|---|---|\n"
	tests := []struct {
		name   string
		legacy map[string]model.ClaudeModelAlias
		phases map[string]model.ClaudePhaseAssignment
		want   string
	}{
		{
			name: "defaults",
			want: header +
				"| `lsh-explore` | `haiku` | `medium` |\n" +
				"| `lsh-work` | `sonnet` | `medium` |\n" +
				"| `lsh-verify` | `opus` | `medium` |\n",
		},
		{
			name:   "legacy rows render the word default for the inherited effort",
			legacy: map[string]model.ClaudeModelAlias{"lsh-explore": "fable", "lsh-fix": "haiku"},
			phases: map[string]model.ClaudePhaseAssignment{"lsh-verify": {Model: "haiku", Effort: "max"}},
			want: header +
				"| `lsh-explore` | `fable` | `default` |\n" +
				"| `lsh-work` | `sonnet` | `medium` |\n" +
				"| `lsh-verify` | `haiku` | `max` |\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := model.RenderClaudeODDAssignments(tt.legacy, tt.phases); got != tt.want {
				t.Errorf("RenderClaudeODDAssignments() =\n%q\nwant\n%q", got, tt.want)
			}
		})
	}
}

func TestContractSupportsReceiptDrivenDevelopmentIsExactMatch(t *testing.T) {
	for _, agent := range []model.AgentID{"", "Claude-Code", " claude-code", "claude-code ", "claude"} {
		if model.SupportsReceiptDrivenDevelopment(agent) {
			t.Errorf("SupportsReceiptDrivenDevelopment(%q) = true, want false", agent)
		}
	}
	if !model.SupportsReceiptDrivenDevelopment("claude-code") {
		t.Error(`SupportsReceiptDrivenDevelopment("claude-code") = false, want true`)
	}
}

func TestContractSelectionMembership(t *testing.T) {
	var zero model.Selection
	if zero.HasAgent("claude-code") || zero.HasComponent("engram") || zero.HasCommunityTool("codegraph") {
		t.Error("the zero Selection must contain nothing")
	}
	if zero.HasAgent("") || zero.HasComponent("") || zero.HasCommunityTool("") {
		t.Error("the zero Selection must not contain the empty ID")
	}

	selection := model.Selection{
		Agents:         []model.AgentID{"other", model.AgentClaudeCode},
		Components:     []model.ComponentID{model.ComponentEngram, model.ComponentSkills, ""},
		CommunityTools: []model.CommunityToolID{model.CommunityToolCodeGraph},
	}
	checks := []struct {
		name string
		got  bool
		want bool
	}{
		{"HasAgent present last", selection.HasAgent(model.AgentClaudeCode), true},
		{"HasAgent present first", selection.HasAgent("other"), true},
		{"HasAgent absent", selection.HasAgent("cursor"), false},
		{"HasAgent case-sensitive", selection.HasAgent("Claude-Code"), false},
		{"HasComponent present", selection.HasComponent(model.ComponentSkills), true},
		{"HasComponent absent", selection.HasComponent(model.ComponentPersona), false},
		{"HasComponent empty ID listed", selection.HasComponent(""), true},
		{"HasComponent case-sensitive", selection.HasComponent("ENGRAM"), false},
		{"HasCommunityTool present", selection.HasCommunityTool(model.CommunityToolCodeGraph), true},
		{"HasCommunityTool absent", selection.HasCommunityTool("other"), false},
	}
	for _, check := range checks {
		if check.got != check.want {
			t.Errorf("%s = %v, want %v", check.name, check.got, check.want)
		}
	}
}

func TestContractSelectionEnsureComponent(t *testing.T) {
	var selection model.Selection
	selection.EnsureComponent(model.ComponentEngram)
	selection.EnsureComponent(model.ComponentSkills)
	selection.EnsureComponent(model.ComponentEngram)
	want := []model.ComponentID{model.ComponentEngram, model.ComponentSkills}
	if !reflect.DeepEqual(selection.Components, want) {
		t.Fatalf("Components = %v, want %v (appended once, in call order)", selection.Components, want)
	}

	existing := model.Selection{Components: []model.ComponentID{model.ComponentPersona, model.ComponentPersona}}
	existing.EnsureComponent(model.ComponentPersona)
	if len(existing.Components) != 2 {
		t.Fatalf("EnsureComponent of a present component changed the list: %v", existing.Components)
	}
	existing.EnsureComponent(model.ComponentSDD)
	wantExisting := []model.ComponentID{model.ComponentPersona, model.ComponentPersona, model.ComponentSDD}
	if !reflect.DeepEqual(existing.Components, wantExisting) {
		t.Fatalf("Components = %v, want %v (existing order and duplicates kept)", existing.Components, wantExisting)
	}
	if existing.Agents != nil || existing.Skills != nil || existing.Persona != "" {
		t.Fatalf("EnsureComponent touched other fields: %+v", existing)
	}
}

// TestContractStructShapes pins the field sets that importers build with
// keyed and positional access; a missing or retyped field fails to compile.
func TestContractStructShapes(t *testing.T) {
	strict := true
	selection := model.Selection{
		Agents:                 []model.AgentID{model.AgentClaudeCode},
		Components:             []model.ComponentID{model.ComponentEngram},
		Skills:                 []model.SkillID{model.SkillGoTesting},
		Persona:                model.PersonaNeutral,
		Preset:                 model.PresetFullGentleman,
		SDDMode:                model.SDDModeSingle,
		StrictTDD:              true,
		ClaudeModelAssignments: map[string]model.ClaudeModelAlias{"risk": model.ClaudeModelOpus},
		ClaudePhaseAssignments: map[string]model.ClaudePhaseAssignment{"risk": {Model: model.ClaudeModelOpus}},
		CommunityTools:         []model.CommunityToolID{model.CommunityToolCodeGraph},
	}
	overrides := model.SyncOverrides{
		TargetAgents:           []model.AgentID{model.AgentClaudeCode},
		ClaudeModelAssignments: map[string]model.ClaudeModelAlias{},
		ClaudePhaseAssignments: map[string]model.ClaudePhaseAssignment{},
		SDDMode:                model.SDDModeMulti,
		StrictTDD:              &strict,
	}
	plan := model.Plan{
		ID:        "plan",
		Selection: selection,
		Status:    model.PlanStatusRunning,
		Steps: []model.PlanStep{{
			ID:     "step",
			Name:   "Step",
			Status: model.PlanStatusFailed,
			Result: model.RunResultFailed,
			Error:  "boom",
		}},
	}
	counts := []struct {
		name string
		typ  reflect.Type
		want int
	}{
		{"Selection", reflect.TypeOf(selection), 10},
		{"SyncOverrides", reflect.TypeOf(overrides), 5},
		{"Plan", reflect.TypeOf(plan), 4},
		{"PlanStep", reflect.TypeOf(plan.Steps[0]), 5},
		{"ClaudePhaseAssignment", reflect.TypeOf(model.ClaudePhaseAssignment{}), 2},
	}
	for _, c := range counts {
		if got := c.typ.NumField(); got != c.want {
			t.Errorf("%s has %d fields, want %d", c.name, got, c.want)
		}
	}
}
