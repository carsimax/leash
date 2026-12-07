package assets

import (
	"strings"
	"testing"
)

// The skill-registry skill hands registry generation to the CLI and allows a
// hand scan only as a fallback.
func TestSkillRegistrySkillDelegatesGenerationToTheCLI(t *testing.T) {
	content, err := Read("skills/skill-registry/SKILL.md")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(content, "lsh skill-registry refresh --cwd <project>") {
		t.Fatal("skill-registry SKILL.md must generate the registry with `lsh skill-registry refresh --cwd <project>`")
	}
	if !strings.Contains(content, "Scan by hand only when that command is unavailable") {
		t.Fatal("skill-registry SKILL.md must limit the hand scan to when the CLI is unavailable")
	}
}
