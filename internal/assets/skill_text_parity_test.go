package assets

import (
	"strings"
	"testing"
)

// The work-unit review budget is about 400 authored changed lines; no
// session setting overrides it, so the skill must not name one.
func TestWorkUnitCommitsBudgetNamesNoSessionSetting(t *testing.T) {
	skill := MustRead("skills/work-unit-commits/SKILL.md")
	if !strings.Contains(skill, "to fit the review budget (about 400 authored changed lines)") {
		t.Error("work-unit-commits does not state the review budget as about 400 authored changed lines")
	}
	if strings.Contains(skill, "review_budget_lines") {
		t.Error("work-unit-commits still names the nonexistent review_budget_lines setting")
	}
}

// work-unit-commits loads for commit planning, not for every implementation.
func TestWorkUnitCommitsTriggerOmitsBareImplementation(t *testing.T) {
	const want = `description: "Plan commits as reviewable work units. Trigger: commit splitting, chained PRs, or keeping tests and docs with code."`
	for name, skill := range map[string]string{
		"embedded": MustRead("skills/work-unit-commits/SKILL.md"),
		"root":     readRepoRootFile(t, "skills/work-unit-commits/SKILL.md"),
	} {
		if !strings.Contains(skill, want+"\n") {
			t.Errorf("%s work-unit-commits description is not %s", name, want)
		}
		if strings.Contains(skill, "Trigger: implementation") {
			t.Errorf("%s work-unit-commits still triggers on bare implementation", name)
		}
	}
}

// lsh-review-defect-workflow is for fixing review defects, not for using or toggling review.
func TestRDDDefectWorkflowDescriptionIsNarrow(t *testing.T) {
	skill := MustRead("skills/lsh-review-defect-workflow/SKILL.md")
	want := "name: lsh-review-defect-workflow\ndescription: \"Trigger: fixing review defects (review authority, receipts/lineage, correction/recovery, delivery gate). Not for using or toggling review.\"\n"
	if !strings.Contains(skill, want) {
		t.Error("lsh-review-defect-workflow lacks the narrow fixing-review-defects description under its own name")
	}
	for _, old := range []string{"Trigger: review, receipt-driven development", "Guide work."} {
		if strings.Contains(skill, old) {
			t.Errorf("lsh-review-defect-workflow still contains %q", old)
		}
	}
}
