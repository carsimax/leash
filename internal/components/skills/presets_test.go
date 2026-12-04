package skills

import (
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

func TestPresetAndPickerNeverOfferRetiredSDDSkills(t *testing.T) {
	for _, id := range DefaultSkills() {
		if IsSDDSkill(id) {
			t.Errorf("defaults offer retired skill %q", id)
		}
	}
	for _, id := range AllSkillIDs() {
		if IsSDDSkill(id) {
			t.Errorf("picker offers retired skill %q", id)
		}
	}
}

func TestDefaultSkillsIncludeAllButContributors(t *testing.T) {
	preset := DefaultSkills()
	all := AllSkillIDs()

	presetSet := make(map[model.SkillID]bool, len(preset))
	for _, id := range preset {
		presetSet[id] = true
	}

	var selectableOnly []model.SkillID
	for _, id := range all {
		if !presetSet[id] {
			selectableOnly = append(selectableOnly, id)
		}
	}

	contributorOnly := map[model.SkillID]bool{
		model.SkillLshBench:          true,
		model.SkillRDDDefectWorkflow: true,
	}
	if len(selectableOnly) != len(contributorOnly) {
		t.Fatalf("selectable inventory has %d skills outside the full preset (%v), want exactly the %d contributor skills", len(selectableOnly), selectableOnly, len(contributorOnly))
	}
	for _, id := range selectableOnly {
		if !contributorOnly[id] {
			t.Fatalf("selectable inventory contains unexpected non-preset skill %q; only contributor skills may live outside the presets", id)
		}
	}
}

func TestDefaultSkillsExcludeContributorSkills(t *testing.T) {
	present := make(map[model.SkillID]bool)
	for _, skill := range DefaultSkills() {
		present[skill] = true
	}
	for _, skill := range []model.SkillID{model.SkillRDDDefectWorkflow, model.SkillLshBench} {
		if present[skill] {
			t.Errorf("DefaultSkills() includes contributor skill %q", skill)
		}
	}
	for _, skill := range []model.SkillID{
		model.SkillChainedPR,
		model.SkillSkillRegistry,
		model.SkillWorkUnitCommits,
		model.SkillCognitiveDoc,
		model.SkillCreator,
		model.SkillJudgmentDay,
		model.SkillImprover,
		model.SkillDebugging,
		model.SkillDiagnose,
	} {
		if !present[skill] {
			t.Errorf("DefaultSkills() missing product skill %q", skill)
		}
	}
}

func TestAllSkillIDsIncludesEveryKnownSkill(t *testing.T) {
	all := AllSkillIDs()

	required := []model.SkillID{
		model.SkillCreator,
		model.SkillSkillRegistry,
		model.SkillCognitiveDoc,
		model.SkillJudgmentDay,
		model.SkillImprover,
		model.SkillGoTesting,
		model.SkillLshBench,
		model.SkillTUIDesign,
	}

	skillSet := make(map[model.SkillID]struct{}, len(all))
	for _, skill := range all {
		skillSet[skill] = struct{}{}
	}

	for _, req := range required {
		if _, ok := skillSet[req]; !ok {
			t.Fatalf("AllSkillIDs() missing %q", req)
		}
	}
}
