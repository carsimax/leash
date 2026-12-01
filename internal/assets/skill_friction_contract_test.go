package assets

import (
	"strings"
	"testing"
)

func TestBranchPRAndCollaborationDecisionBoundaries(t *testing.T) {
	for name, text := range map[string]string{
		"embedded branch PR": MustRead("skills/branch-pr/SKILL.md"),
	} {
		t.Run(name, func(t *testing.T) {
			for _, marker := range []string{
				"remote destination", "credential/session", "Before any target-host read",
				"fresh target-bound", "Refs #N", "human-selected", "REQUIRED",
				"rulesets/branch protection", "CodeRabbit", "MAINTAIN", "ADMIN",
				"current direct human instruction", "size:exception", "comparable isolated clean base",
				"native RDD consent",
			} {
				if !strings.Contains(text, marker) {
					t.Errorf("missing decision boundary %q", marker)
				}
			}
			for _, contradiction := range []string{
				"Refs #N does NOT satisfy", "Never `Refs`", "git stash", "git pull",
				"git push -u origin", "gh pr create --title", "All automated checks must pass",
			} {
				if strings.Contains(text, contradiction) {
					t.Errorf("unsafe instruction %q", contradiction)
				}
			}
		})
	}
}

func TestBranchPRGuidanceDoesNotOverrideHumanOrEvidence(t *testing.T) {
	texts := map[string]string{
		"embedded": MustRead("skills/branch-pr/SKILL.md"),
	}
	for name, text := range texts {
		t.Run(name, func(t *testing.T) {
			for _, forbidden := range []string{
				"linked PR uses `Closes/Fixes/Resolves`", "rationale and verified policy authority",
				"All boxes must be checked:", "- [x] Scripts run without errors",
				"gh pr create \\\n", "gh pr view <N> --json", "gh issue view <N> --json",
			} {
				if strings.Contains(text, forbidden) {
					t.Errorf("unconditional or untargeted guidance %q", forbidden)
				}
			}
		})
	}
}

// TestBranchPRChecklistsKeepEveryTemplateGateSeparate pins checklist parity
// with the destination template: repository-specific gates stay in the repo
// skill, while the portable skill preserves each target-required item.
func TestBranchPRChecklistsKeepEveryTemplateGateSeparate(t *testing.T) {
	checklists := map[string]struct {
		text, start, end string
		items            []string
	}{
		"embedded asset": {
			text: MustRead("skills/branch-pr/SKILL.md"), start: "## Execution Steps", end: "## Output Contract",
			items: []string{
				"Keep each required template checklist item separate",
				"Mark checkboxes only after observed evidence",
				"Leave unsupported claims unchecked",
			},
		},
	}
	for name, checklist := range checklists {
		t.Run(name, func(t *testing.T) {
			start := strings.Index(checklist.text, checklist.start)
			end := strings.Index(checklist.text[max(start, 0):], checklist.end)
			if start < 0 || end < 0 {
				t.Fatalf("missing contributor checklist between %q and %q", checklist.start, checklist.end)
			}
			section := checklist.text[start : start+end]
			for _, item := range checklist.items {
				if !strings.Contains(section, item) {
					t.Errorf("checklist omits separate template gate %q", item)
				}
			}
			if strings.Contains(section, "Unit tests, Go format and E2E tests pass") {
				t.Error("checklist merges independent gates into one item")
			}
		})
	}
}
