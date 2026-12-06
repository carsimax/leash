package skills

import (
	"strings"

	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

const retiredSDDPrefix = "sdd-"

// IsSDDSkill reports whether id belongs to the retired sdd-* family, which
// is never installed.
func IsSDDSkill(id model.SkillID) bool {
	return strings.HasPrefix(string(id), retiredSDDPrefix)
}

// AllSkillIDs returns every skill the binary can install, in install order.
func AllSkillIDs() []model.SkillID {
	return []model.SkillID{
		model.SkillJudgmentDay,
		model.SkillGoTesting,
		model.SkillDebugging,
		model.SkillDiagnose,
		model.SkillLshBench,
		model.SkillCreator,
		model.SkillImprover,
		model.SkillSkillRegistry,
		model.SkillChainedPR,
		model.SkillCognitiveDoc,
		model.SkillTUIDesign,
		model.SkillWorkUnitCommits,
		model.SkillRDDDefectWorkflow,
	}
}

// DefaultSkills returns the skills installed by default: every skill except
// the ones meant for contributors to this repository.
func DefaultSkills() []model.SkillID {
	all := AllSkillIDs()
	defaults := make([]model.SkillID, 0, len(all))
	for _, id := range all {
		if id != model.SkillLshBench && id != model.SkillRDDDefectWorkflow {
			defaults = append(defaults, id)
		}
	}
	return defaults
}
