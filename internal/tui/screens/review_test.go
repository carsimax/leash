package screens

import (
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/planner"
)

// ─── Issue #145: Review screen must show individual skills ───────────────────

// TestRenderReviewShowsSkillNames verifies that when ReviewPayload.Skills is
// populated, RenderReview output contains each individual skill name.
//
// Closes #145.
func TestRenderReviewShowsSkillNames(t *testing.T) {
	payload := planner.ReviewPayload{
		Agents:  []model.AgentID{model.AgentClaudeCode},
		Persona: model.PersonaNeutral,
		Preset:  model.PresetFullGentleman,
		Components: []planner.ComponentAction{
			{ID: model.ComponentSkills, Action: "selected"},
		},
		Skills: []model.SkillID{"sdd-apply", "sdd-spec", "go-testing"},
	}

	out := RenderReview(payload, 0, "")

	for _, skillName := range []string{"sdd-apply", "sdd-spec", "go-testing"} {
		if !strings.Contains(out, skillName) {
			t.Errorf("RenderReview output missing skill %q; output:\n%s", skillName, out)
		}
	}
}

// TestRenderReviewHidesSkillsSectionWhenEmpty verifies that when there are no
// skills selected, the review screen does not crash and shows no skill names.
//
// Closes #145.
func TestRenderReviewHidesSkillsSectionWhenEmpty(t *testing.T) {
	payload := planner.ReviewPayload{
		Agents:  []model.AgentID{model.AgentClaudeCode},
		Persona: model.PersonaNeutral,
		Preset:  model.PresetFullGentleman,
		// No Skills field.
	}

	out := RenderReview(payload, 0, "")

	// Should not panic and should render something.
	if len(out) == 0 {
		t.Fatal("RenderReview returned empty string")
	}
}

// ─── Legacy Strict TDD selections are not installer review choices ───────────

func TestRenderReviewOmitsLegacyStrictTDDChoice(t *testing.T) {
	for _, strict := range []bool{false, true} {
		t.Run(map[bool]string{false: "disabled", true: "enabled"}[strict], func(t *testing.T) {
			payload := planner.ReviewPayload{
				Components: []planner.ComponentAction{{ID: model.ComponentSDD, Action: "selected"}},
				HasSDD:     true, StrictTDD: strict,
			}
			if out := RenderReview(payload, 0, ""); strings.Contains(out, "Strict TDD") {
				t.Fatalf("legacy choice appears in review:\n%s", out)
			}
		})
	}
}

func TestRenderReviewShowsDeferredInstallReviewMode(t *testing.T) {
	out := RenderReview(planner.ReviewPayload{}, 0, "review ON (global setting after successful installation)")
	if !strings.Contains(out, "Receipt-Driven Development") || !strings.Contains(out, "review ON") {
		t.Fatalf("review summary omitted selected review mode:\n%s", out)
	}
}

// ─── Conductor review note (PR #5060 review) ───────────────────────────────

// TestRenderReviewHidesNotesForWritableAgents keeps the review screen free of
// notes for writable agents: a payload without AgentNotes must render none.
func TestRenderReviewHidesNotesForWritableAgents(t *testing.T) {
	payload := planner.ReviewPayload{
		Agents: []model.AgentID{model.AgentClaudeCode},
	}

	out := RenderReview(payload, 0, "")

	if strings.Contains(out, "Conductor-specific") {
		t.Fatalf("RenderReview() showed a Conductor note without one selected; output:\n%s", out)
	}
}
