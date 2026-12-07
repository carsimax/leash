package assets

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

// The review defect workflow skill keeps its section order, a word budget,
// the contract phrases its users rely on, and no machine-specific paths.
func TestRDDDefectWorkflowSkillContract(t *testing.T) {
	const path = "skills/lsh-review-defect-workflow/SKILL.md"
	content, err := Read(path)
	if err != nil {
		t.Fatalf("Read(%q) error = %v", path, err)
	}
	source, err := os.ReadFile("../../skills/lsh-review-defect-workflow/SKILL.md")
	if err != nil {
		t.Fatalf("ReadFile(source skill) error = %v", err)
	}
	if !bytes.Equal(source, []byte(content)) {
		t.Fatal("public source skill and embedded distribution asset differ")
	}

	previous := -1
	for _, section := range []string{
		"## Activation Contract",
		"## Hard Rules",
		"## Decision Gates",
		"## Execution Steps",
		"## Output Contract",
		"## References",
	} {
		index := strings.Index(content, section)
		if index <= previous {
			t.Fatalf("section %q missing or out of order", section)
		}
		previous = index
	}

	if words := len(strings.Fields(content)); words > 700 {
		t.Fatalf("skill has %d words, want at most 700", words)
	}

	for _, s := range []string{
		"does not grant issue approval, label, review, exception, or merge authority",
		"`disabled/unmanaged`",
		"do not start receipt reviews or fabricate approval",
		"current `main`",
		"`status:approved`",
		"superseded or conflicting",
		"causal authority invariant",
		"rollback boundary",
		"every operator flow",
		"one truthful black-box bench journey",
		"actual runtime E2E proof",
		"Synthetic proxy coverage",
		"CodeGraph-first",
		"dedicated worktree",
		"behavior-first tests",
		"source-mutating normalization",
		"400 additions plus deletions",
		"independent read-only",
		"maintainer-owned",
		"unresolved_authority_decisions",
	} {
		if !strings.Contains(content, s) {
			t.Errorf("skill missing contract %q", s)
		}
	}

	for _, s := range []string{"/home/", `C:\Users\`, "local memory"} {
		if strings.Contains(content, s) {
			t.Errorf("skill contains environment-specific dependency %q", s)
		}
	}
}
