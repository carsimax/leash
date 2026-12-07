package assets

import (
	"strings"
	"testing"
)

const workUnitCommitsSkillPath = "skills/work-unit-commits/SKILL.md"

func TestWorkUnitCommitsBudgetNamesNoSessionSetting(t *testing.T) {
	skill := MustRead(workUnitCommitsSkillPath)
	if !strings.Contains(skill, "to fit the review budget (about 400 authored changed lines)") {
		t.Error("work-unit-commits does not state the review budget as about 400 authored changed lines")
	}
	if strings.Contains(skill, "review_budget_lines") {
		t.Error("work-unit-commits still names the nonexistent review_budget_lines setting")
	}
}

func TestWorkUnitCommitsTriggerOmitsBareImplementation(t *testing.T) {
	want := `description: "Plan commits as reviewable work units. Trigger: commit splitting, chained PRs, or keeping tests and docs with code."`
	copies := []struct {
		name    string
		content string
	}{
		{"embedded", MustRead(workUnitCommitsSkillPath)},
		{"root", readRepoRootFile(t, workUnitCommitsSkillPath)},
	}
	for _, c := range copies {
		if !strings.Contains(c.content, want+"\n") {
			t.Errorf("%s work-unit-commits description is not %s", c.name, want)
		}
		if strings.Contains(c.content, "Trigger: implementation") {
			t.Errorf("%s work-unit-commits still triggers on bare implementation", c.name)
		}
	}
}

func TestRDDDefectWorkflowDescriptionIsNarrow(t *testing.T) {
	skill := MustRead("skills/lsh-review-defect-workflow/SKILL.md")
	block := "name: lsh-review-defect-workflow\n" +
		`description: "Trigger: fixing review defects (review authority, receipts/lineage, correction/recovery, delivery gate). Not for using or toggling review."` + "\n"
	if !strings.Contains(skill, block) {
		t.Error("lsh-review-defect-workflow lacks the narrow fixing-review-defects description under its own name")
	}
	for _, old := range []string{"Trigger: review, receipt-driven development", "Guide work."} {
		if strings.Contains(skill, old) {
			t.Errorf("lsh-review-defect-workflow still contains %q", old)
		}
	}
}

func TestChainedPRDeliveryMenuAndDefaultBranch(t *testing.T) {
	skill := MustRead("skills/chained-pr/SKILL.md")
	details := MustRead("skills/chained-pr/references/chaining-details.md")

	for _, want := range []string{
		"## Oversized Delivery Menu",
		"`delivery_strategy=single-pr`",
		"`chain_strategy=feature-branch-chain`",
		"`chain_strategy=stacked-to-main`",
		"verify the target repository's default branch",
		"not a universal label requirement",
		"A selected single PR may contain multiple coherent work-unit commits.",
	} {
		if !strings.Contains(skill, want) {
			t.Errorf("chained-pr skill missing %q", want)
		}
	}
	for _, want := range []string{"<default branch>", "One single PR"} {
		if !strings.Contains(details, want) {
			t.Errorf("chained-pr chaining-details missing %q", want)
		}
	}
	if strings.Contains(skill, "Split PRs over **400 changed lines** unless") {
		t.Error("chained-pr still treats size:exception as a universal gate")
	}
}

func TestWorkUnitCommitsDeliveryAndBudget(t *testing.T) {
	skill := MustRead(workUnitCommitsSkillPath)
	for _, want := range []string{
		"## Delivery And Budget",
		"Delivery workload guard",
		"`ask-on-risk`",
		"`auto-chain`",
		"`single-pr`",
		"`exception-ok`",
	} {
		if !strings.Contains(skill, want) {
			t.Errorf("work-unit-commits skill missing %q", want)
		}
	}
}
