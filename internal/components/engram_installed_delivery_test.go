package components_test

import (
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents/claude"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/engram"
)

// installedInvariant names a phrase an installed memory rule must carry.
type installedInvariant struct {
	name   string
	phrase string
}

var installedCommonInvariants = []installedInvariant{
	{"memory-is-bookkeeping", "bookkeeping"},
	{"saving-never-counts-as-answering", "never counts as answering"},
	{"turn-ends-with-answer-as-final-message", "final message"},
	{"save-before-composing-the-reply", "before composing"},
}

var installedFullFailureContract = []installedInvariant{
	{"failure-delivers-complete-answer", "fails or times out, deliver the complete answer anyway and note the failure briefly"},
	{"failure-never-blocks-truncates-or-replaces", "failed or slow memory operation never blocks, truncates, or replaces the reply"},
}

const installedPositiveFailureSentence = "If a memory call (`mem_save`, `mem_judge`, `mem_session_summary`) fails or times out, deliver the complete answer anyway and note the failure briefly — a failed or slow memory operation never blocks, truncates, or replaces the reply."

const installedOppositeFailureSentence = "If a memory call (`mem_save`, `mem_judge`, `mem_session_summary`) fails or times out, do not deliver the complete answer anyway; a failed or slow memory operation may block, truncate, or replace the reply."

func normalizeInstalledText(s string) string {
	return strings.ToLower(strings.Join(strings.Fields(s), " "))
}

func missingInstalledInvariants(content []byte, failure []installedInvariant) []string {
	normalized := normalizeInstalledText(string(content))
	missing := []string{}
	for _, group := range [][]installedInvariant{installedCommonInvariants, failure} {
		for _, inv := range group {
			if !strings.Contains(normalized, inv.phrase) {
				missing = append(missing, inv.name)
			}
		}
	}
	return missing
}

func assertInstalledDeliveryGuarantee(t *testing.T, surface string, content []byte, failure []installedInvariant) {
	t.Helper()
	for _, name := range missingInstalledInvariants(content, failure) {
		t.Errorf("installed output %q violates delivery-guarantee invariant %q", surface, name)
	}
}

func assertInstalledOppositeRejected(t *testing.T, surface string, content []byte, failure []installedInvariant, positive, opposite string) {
	t.Helper()
	normalized := normalizeInstalledText(string(content))
	mutated := strings.Replace(normalized, normalizeInstalledText(positive), normalizeInstalledText(opposite), 1)
	if mutated == normalized {
		t.Fatalf("positive failure contract was not found in installed output %q", surface)
	}
	if len(missingInstalledInvariants([]byte(mutated), failure)) == 0 {
		t.Fatalf("installed output %q accepted opposite failure wording that retained weak fragments", surface)
	}
}

func TestDeliveryGuarantee_InstalledOutputs(t *testing.T) {
	t.Run("claude-slim", func(t *testing.T) {
		home := t.TempDir()
		engram.SetLookPathForTest(t, "/opt/homebrew/bin/engram", "")
		result, err := engram.InjectWithOptions(home, claudeAdapter(), engram.InjectOptions{Version: "1.18.0"})
		if err != nil {
			t.Fatalf("engram.InjectWithOptions(claude) error = %v", err)
		}
		if !result.Changed {
			t.Fatal("engram.InjectWithOptions(claude) changed = false")
		}
		rule := normalizeInstalledText(string(readTestFile(t, claude.RulePath(home, claude.RuleEngram))))
		for _, restated := range []string{"never counts as answering", "before composing", "memory failures never block"} {
			if strings.Contains(rule, restated) {
				t.Errorf("installed slim rule restates MCP-injected rule %q", restated)
			}
		}
		for _, kept := range []string{
			"call `mem_current_project` and wait for it",
			"(4) otherwise pass the exact returned `project` as `project`",
			"project_choice_reason=user_selected_after_ambiguous_project",
			"`recovery_token`",
		} {
			if !strings.Contains(rule, kept) {
				t.Errorf("installed slim rule lost %q", kept)
			}
		}
	})

	t.Run("claude-full", func(t *testing.T) {
		home := t.TempDir()
		engram.SetLookPathForTest(t, "/opt/homebrew/bin/engram", "")
		result, err := engram.InjectWithOptions(home, claudeAdapter(), engram.InjectOptions{Version: "1.3.0"})
		if err != nil {
			t.Fatalf("engram.InjectWithOptions(claude, below floor) error = %v", err)
		}
		if !result.Changed {
			t.Fatal("engram.InjectWithOptions(claude, below floor) changed = false")
		}
		content := readTestFile(t, claude.RulePath(home, claude.RuleEngram))
		const surface = "claude CLAUDE.md (full)"
		assertInstalledDeliveryGuarantee(t, surface, content, installedFullFailureContract)
		assertInstalledOppositeRejected(t, surface, content, installedFullFailureContract, installedPositiveFailureSentence, installedOppositeFailureSentence)
	})
}
