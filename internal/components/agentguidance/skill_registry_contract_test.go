package agentguidance_test

import (
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/assets"
)

// Guards S3: SessionStart lists only the skills Claude Code does not list, so
// the instructions that consume it must resolve native skills through the path
// pattern and must not call the table complete. Dropping the pattern, or
// restoring "the table covers every skill" wording, fails this test.
func TestSkillResolutionInstructionsCoverNativeSkillsThroughPathPattern(t *testing.T) {
	const pattern = "<root>/<name>/SKILL.md"
	staleWording := []string{
		"The registry table from session start (Skill / Trigger / Path)",
		"Use the table loaded at session start",
		"the exact `SKILL.md` path of each",
		"Match the task against the `Trigger / description` column",
		"Use the registry from session start, otherwise",
	}
	for _, path := range []string{
		"skills/_shared/skill-resolver.md",
		"skills/_shared/lsh-orchestrator-sections.md",
	} {
		t.Run(path, func(t *testing.T) {
			text, err := assets.Read(path)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(text, pattern) {
				t.Errorf("%s does not mention the native-skill path pattern %q", path, pattern)
			}
			if !strings.Contains(text, "Without a table, native skills still resolve through the pattern") &&
				!strings.Contains(text, "With no table, native skills still resolve through the pattern") {
				t.Errorf("%s does not say native skills resolve without a table", path)
			}
			for _, stale := range staleWording {
				if strings.Contains(text, stale) {
					t.Errorf("%s still describes the session-start table as covering every skill: %q", path, stale)
				}
			}
		})
	}
}

// The installed lsh-skill-discovery skill is rendered from the shared
// sections; it must carry the same two-source contract.
func TestInstalledSkillDiscoveryMentionsNativePathPattern(t *testing.T) {
	files := renderT12(t)
	text, ok := files["skills/lsh-skill-discovery/SKILL.md"]
	if !ok {
		t.Fatal("installed lsh-skill-discovery/SKILL.md missing")
	}
	if !strings.Contains(text, "<root>/<name>/SKILL.md") {
		t.Error("installed lsh-skill-discovery does not mention the native-skill path pattern")
	}
	if strings.Contains(text, "The registry table from session start (Skill / Trigger / Path)") {
		t.Error("installed lsh-skill-discovery still calls the session-start table the whole registry")
	}
}
