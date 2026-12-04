package agentguidance_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/components/agentguidance"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/reviewassets"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

// renderT12 installs the split Claude delivery into a temp home and returns
// every generated file by its path relative to ~/.claude.
func renderT12(t *testing.T) map[string]string {
	t.Helper()
	home := t.TempDir()
	if _, err := agentguidance.InjectRoutingWithOptions(home, model.AgentClaudeCode, agentguidance.RoutingOptions{
		ClaudeGlobalModules: true, ReviewContract: reviewassets.ReviewExecutionContractFor,
	}); err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	root := filepath.Join(home, ".claude")
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		out[rel] = string(data)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// T12 S2/L9/L11: the orchestrator is one full-delegation text, carries no
// provider defect handoff, and keeps the inventory 2.9 contracts.
func TestT12OrchestratorRenderContracts(t *testing.T) {
	full := renderT12(t)
	for _, name := range []string{"rules/lsh-orchestrator.md", "skills/lsh-blocking-prompts/SKILL.md", "skills/lsh-writer-handoff/SKILL.md", "skills/lsh-verification/SKILL.md", "skills/lsh-skill-discovery/SKILL.md", "skills/lsh-maintenance-workflows/SKILL.md"} {
		if full[name] == "" {
			t.Errorf("%s is missing", name)
		}
	}
	for name, body := range full {
		for _, gone := range []string{"provider-defect-report", "Provider Defect Handoff", "report_and_continue", "fails with a defect", "(ODD only)", "Reduced Form", "do it directly", "work inline by default"} {
			if strings.Contains(body, gone) {
				t.Errorf("%s still carries %q", name, gone)
			}
		}
	}
	want := map[string][]string{
		"rules/lsh-orchestrator.md": {
			"you never implement",
			"Run authorized in-scope steps. Work through failures with a permitted route. A pending child is a wait: completion resumes the turn without asking. Only a real human decision, explicit user stop, denial, missing consent, exhausted limit, or failure without a permitted route stops only affected work.",
			"Contextual approval never substitutes for provider-owned consent, exact-token authorization, or separate publishing and destructive-action permission.",
			"`--escalate-item <1-6> --escalate-reason \"<one line>\"`",
			// The gate's decisive facts stay always-on; its detail moved to lsh-verification.
			"An independent verifier runs only for a change that names a high-risk item",
			"native review runs only when the assessment reports `review_due`",
			"the user owns the review switch (`lsh review mode enable|disable|status`)",
			"Generated technical artifacts default to English",
			"except ODD work-unit commits on the feature branch",
		},
		"skills/lsh-blocking-prompts/SKILL.md": {
			"every group and question in original order, including every group header",
			"Never summarize, abbreviate, reorder, relabel, merge, or omit choices",
			"`AskUserQuestion`",
			"EXACTLY ONE presented option: reject zero matches and reject multiple matches",
			"the bare numeral `N`, `la N` and `opción N`; `first` is additionally accepted for index 1",
			"Return a valid answer to the same blocked actor exactly once.",
		},
		"skills/lsh-verification/SKILL.md": {"A second correction runs only when the recheck shows the same blocker still failing; a new finding never earns one.",
			"give the verifier the whole feature document (every `S#`, never one task), the baseline commit, and the probe command forms",
			"before review START and its identity freeze, run every source-mutating normalizer", "After START, only check-only formatting, typechecking, tests, and native gates may run."},
		"skills/lsh-writer-handoff/SKILL.md":  {"Hand off by reference, not by paraphrase.", "tell the writer to read until `## Log`", "`## Skills to load before work`", "Forward the differential check of the test-first policy (PRESERVE)", "Writers never commit, push, or run repository-wide formatters, generators or installs.", "relaunch the same prompt unchanged"},
		"skills/lsh-skill-discovery/SKILL.md": {"`paths-injected`, `paths-invalid` or `none`", "`fallback-registry`", "a child that will not commit gets no commit skill"},
	}
	for name, phrases := range want {
		for _, phrase := range phrases {
			if !strings.Contains(full[name], phrase) {
				t.Errorf("%s lost %q", name, phrase)
			}
		}
	}
	core := full["skills/lsh-verification/SKILL.md"]
	if i, j := strings.Index(core, "Risk tier"), strings.Index(core, "Correction bounds"); i < 0 || j < i {
		t.Error("Delegated Verification Gate order: risk tier must precede correction bounds")
	}
}
