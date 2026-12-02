package model_test

import (
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

// TestClaudeModelAliasValid verifies that Valid accepts exactly the four
// known aliases and rejects empty, unknown, uppercase, and full-model-ID inputs.
func TestClaudeModelAliasValid(t *testing.T) {
	tests := []struct {
		name  string
		input model.ClaudeModelAlias
		want  bool
	}{
		{"fable", model.ClaudeModelFable, true},
		{"opus", model.ClaudeModelOpus, true},
		{"sonnet", model.ClaudeModelSonnet, true},
		{"haiku", model.ClaudeModelHaiku, true},
		{"empty", model.ClaudeModelAlias(""), false},
		{"junk", model.ClaudeModelAlias("junk"), false},
		{"uppercase", model.ClaudeModelAlias("FABLE"), false},
		{"full model id", model.ClaudeModelAlias("claude-fable-5"), false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.input.Valid(); got != tc.want {
				t.Errorf("ClaudeModelAlias(%q).Valid() = %v, want %v", tc.input, got, tc.want)
			}
		})
	}
}

// TestClaudeModelAliasString verifies that the fable alias renders as its
// literal string value.
func TestClaudeModelAliasString(t *testing.T) {
	if got := model.ClaudeModelFable.String(); got != "fable" {
		t.Errorf("ClaudeModelFable.String() = %q, want %q", got, "fable")
	}
}

// TestClaudeDefaultAssignmentsMatchRoleTable pins the installed per-role
// defaults: every role ships with an explicit model and medium effort.
func TestClaudeDefaultAssignmentsMatchRoleTable(t *testing.T) {
	want := map[string]model.ClaudeModelAlias{
		"risk":         model.ClaudeModelOpus,
		"readability":  model.ClaudeModelSonnet,
		"reliability":  model.ClaudeModelSonnet,
		"resilience":   model.ClaudeModelSonnet,
		"refuter":      model.ClaudeModelOpus,
		"validator":    model.ClaudeModelOpus,
		"jd-judge-a":   model.ClaudeModelOpus,
		"jd-judge-b":   model.ClaudeModelSonnet,
		"jd-fix-agent": model.ClaudeModelSonnet,
		"odd-explorer": model.ClaudeModelHaiku,
		"odd-worker":   model.ClaudeModelSonnet,
		"odd-verify":   model.ClaudeModelOpus,
		"default":      model.ClaudeModelSonnet,
	}
	got := model.ClaudeDefaultAssignments()
	if len(got) != len(want) {
		t.Fatalf("default table has %d roles, want %d: %v", len(got), len(want), got)
	}
	for role, alias := range want {
		assignment := model.ClaudePhaseAssignment{Model: alias, Effort: model.ClaudeEffortMedium}
		if got[role] != assignment {
			t.Errorf("default[%q] = %+v, want %+v", role, got[role], assignment)
		}
		if resolved := model.ResolveClaudeAssignment(nil, nil, role); resolved != assignment {
			t.Errorf("ResolveClaudeAssignment(%q) = %+v, want %+v", role, resolved, assignment)
		}
	}
	got["risk"] = model.ClaudePhaseAssignment{Model: model.ClaudeModelHaiku}
	if model.ClaudeDefaultAssignments()["risk"].Model != model.ClaudeModelOpus {
		t.Fatal("ClaudeDefaultAssignments returned a shared map")
	}
}

func TestClaudeEffortsForModelOfficialMatrix(t *testing.T) {
	tests := []struct {
		name  string
		alias model.ClaudeModelAlias
		want  []model.ClaudeEffort
	}{
		{"fable", model.ClaudeModelFable, []model.ClaudeEffort{"", "low", "medium", "high", "xhigh", "max"}},
		{"opus", model.ClaudeModelOpus, []model.ClaudeEffort{"", "low", "medium", "high", "xhigh", "max"}},
		{"sonnet", model.ClaudeModelSonnet, []model.ClaudeEffort{"", "low", "medium", "high", "xhigh", "max"}},
		{"haiku", model.ClaudeModelHaiku, []model.ClaudeEffort{"", "low", "medium", "high", "xhigh", "max"}},
		{"invalid", model.ClaudeModelAlias("bogus"), []model.ClaudeEffort{""}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := model.ClaudeEffortsForModel(tc.alias)
			if len(got) != len(tc.want) {
				t.Fatalf("ClaudeEffortsForModel(%q) len = %d, want %d (%v)", tc.alias, len(got), len(tc.want), got)
			}
			for i := range tc.want {
				if got[i] != tc.want[i] {
					t.Fatalf("ClaudeEffortsForModel(%q)[%d] = %q, want %q (all: %v)", tc.alias, i, got[i], tc.want[i], got)
				}
			}
		})
	}
}

func TestClaudePhaseAssignmentsFromLegacyPreservesModelsWithDefaultEffort(t *testing.T) {
	legacy := map[string]model.ClaudeModelAlias{
		"sdd-design": model.ClaudeModelOpus,
		"sdd-apply":  model.ClaudeModelSonnet,
		"bad":        model.ClaudeModelAlias("bogus"),
	}

	got := model.ClaudePhaseAssignmentsFromLegacy(legacy)
	if got["sdd-design"].Model != model.ClaudeModelOpus || got["sdd-design"].Effort != "" {
		t.Fatalf("sdd-design assignment = %+v, want opus with default effort", got["sdd-design"])
	}
	if got["sdd-apply"].Model != model.ClaudeModelSonnet || got["sdd-apply"].Effort != "" {
		t.Fatalf("sdd-apply assignment = %+v, want sonnet with default effort", got["sdd-apply"])
	}
	if _, ok := got["bad"]; ok {
		t.Fatalf("invalid legacy alias should be ignored, got %+v", got["bad"])
	}
}

func TestRenderClaudeODDAssignmentsResolvesRoleModelsAndEfforts(t *testing.T) {
	tests := []struct {
		name   string
		legacy map[string]model.ClaudeModelAlias
		phases map[string]model.ClaudePhaseAssignment
		want   []string
	}{
		{
			name: "no assignments uses the role defaults",
			want: []string{"| `odd-explorer` | `haiku` | `medium` |", "| `odd-worker` | `sonnet` | `medium` |", "| `odd-verify` | `opus` | `medium` |"},
		},
		{
			name:   "phase assignment wins over legacy and default",
			legacy: map[string]model.ClaudeModelAlias{"odd-worker": model.ClaudeModelHaiku, "default": model.ClaudeModelHaiku},
			phases: map[string]model.ClaudePhaseAssignment{"odd-worker": {Model: model.ClaudeModelOpus, Effort: model.ClaudeEffortHigh}},
			want:   []string{"| `odd-explorer` | `haiku` | `medium` |", "| `odd-worker` | `opus` | `high` |", "| `odd-verify` | `opus` | `medium` |"},
		},
		{
			name: "unassigned roles keep their role default, not the general row",
			phases: map[string]model.ClaudePhaseAssignment{
				"default":      {Model: model.ClaudeModelOpus, Effort: model.ClaudeEffortXHigh},
				"odd-explorer": {Model: model.ClaudeModelSonnet, Effort: model.ClaudeEffortLow},
			},
			want: []string{"| `odd-explorer` | `sonnet` | `low` |", "| `odd-worker` | `sonnet` | `medium` |", "| `odd-verify` | `opus` | `medium` |"},
		},
		{
			name: "role with default effort keeps its own model",
			phases: map[string]model.ClaudePhaseAssignment{
				"default":      {Model: model.ClaudeModelOpus, Effort: model.ClaudeEffortLow},
				"odd-explorer": {Model: model.ClaudeModelHaiku},
			},
			want: []string{"| `odd-explorer` | `haiku` | `default` |"},
		},
		{
			name: "invalid assignment falls back like sync restore",
			phases: map[string]model.ClaudePhaseAssignment{
				"default":    {Model: model.ClaudeModelOpus, Effort: model.ClaudeEffortLow},
				"odd-verify": {Model: model.ClaudeModelHaiku, Effort: "bogus"},
			},
			want: []string{"| `odd-verify` | `opus` | `medium` |"},
		},
		{
			name:   "invalid phase model falls back",
			phases: map[string]model.ClaudePhaseAssignment{"odd-verify": {Model: "bogus", Effort: model.ClaudeEffortMax}},
			want:   []string{"| `odd-verify` | `opus` | `medium` |"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := model.RenderClaudeODDAssignments(tt.legacy, tt.phases)
			if !strings.HasPrefix(got, "| ODD worker class | Model | Effort |\n|---|---|---|\n") {
				t.Fatalf("missing table header:\n%s", got)
			}
			for _, want := range tt.want {
				if !strings.Contains(got, want) {
					t.Errorf("missing %q in:\n%s", want, got)
				}
			}
		})
	}
}
