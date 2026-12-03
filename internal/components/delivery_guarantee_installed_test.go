package components_test

import (
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents/claude"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/engram"
)

type installedDeliveryGuaranteeInvariant struct {
	name   string
	phrase string
}

// deliveryGuaranteePhrases are the common semantic rules that every installed
// protocol output must state so memory bookkeeping can never replace the final
// user-facing reply (issue #1042 acceptance scope). Matching is done on
// whitespace-normalized, lowercased content so assertions survive reformatting
// and line wraps, unlike golden byte-equality.
var deliveryGuaranteePhrases = []installedDeliveryGuaranteeInvariant{
	{"memory-is-bookkeeping", "bookkeeping"},
	{"saving-never-counts-as-answering", "never counts as answering"},
	{"turn-ends-with-answer-as-final-message", "final message"},
	{"save-before-composing-the-reply", "before composing"},
}

var installedFullFailureContract = []installedDeliveryGuaranteeInvariant{
	{"failure-delivers-complete-answer", "fails or times out, deliver the complete answer anyway and note the failure briefly"},
	{"failure-never-blocks-truncates-or-replaces", "failed or slow memory operation never blocks, truncates, or replaces the reply"},
}

const fullPositiveFailureContract = "If a memory call (`mem_save`, `mem_judge`, `mem_session_summary`) fails or times out, deliver the complete answer anyway and note the failure briefly — a failed or slow memory operation never blocks, truncates, or replaces the reply."
const fullOppositeFailureContract = "If a memory call (`mem_save`, `mem_judge`, `mem_session_summary`) fails or times out, do not deliver the complete answer anyway; a failed or slow memory operation may block, truncate, or replace the reply."

func normalizeInstalledDeliveryGuarantee(content string) string {
	return strings.ToLower(strings.Join(strings.Fields(content), " "))
}

func missingInstalledDeliveryGuarantees(content []byte, failureContract []installedDeliveryGuaranteeInvariant) []string {
	normalized := normalizeInstalledDeliveryGuarantee(string(content))
	invariants := append(append([]installedDeliveryGuaranteeInvariant{}, deliveryGuaranteePhrases...), failureContract...)
	missing := make([]string, 0)
	for _, inv := range invariants {
		if !strings.Contains(normalized, inv.phrase) {
			missing = append(missing, inv.name)
		}
	}
	return missing
}

func assertDeliveryGuarantee(t *testing.T, surface string, content []byte, failureContract []installedDeliveryGuaranteeInvariant) {
	t.Helper()
	for _, missing := range missingInstalledDeliveryGuarantees(content, failureContract) {
		t.Errorf("installed output %q violates delivery-guarantee invariant %q", surface, missing)
	}
}

func assertRejectsOppositeFailureContract(t *testing.T, surface string, content []byte, failureContract []installedDeliveryGuaranteeInvariant, positive, opposite string) {
	t.Helper()
	normalizedContent := normalizeInstalledDeliveryGuarantee(string(content))
	mutated := []byte(strings.Replace(
		normalizedContent,
		normalizeInstalledDeliveryGuarantee(positive),
		normalizeInstalledDeliveryGuarantee(opposite),
		1,
	))
	if string(mutated) == normalizedContent {
		t.Fatalf("positive failure contract was not found in installed output %q", surface)
	}
	if missing := missingInstalledDeliveryGuarantees(mutated, failureContract); len(missing) == 0 {
		t.Fatalf("installed output %q accepted opposite failure wording that retained weak fragments", surface)
	}
}

// TestDeliveryGuarantee_InstalledOutputs runs the real injection into a temp
// home and asserts the delivery-guarantee semantics on representative
// installed outputs, one per protocol variant:
//   - Claude Code rule file — slim section (engram version above the
//     Decision 1 floor): defers delivery guarantee to the MCP instructions
//   - Claude Code CLAUDE.md with an engram below the floor — full section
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

		claudeMD := readTestFile(t, claude.RulePath(home, claude.RuleEngram))
		// The slim section leaves the delivery guarantee to the Engram MCP
		// server instructions; it must not restate it, and must keep the
		// project-resolution cascade and ambiguous_project handling.
		normalized := normalizeInstalledDeliveryGuarantee(string(claudeMD))
		for _, restated := range []string{"never counts as answering", "before composing", "memory failures never block"} {
			if strings.Contains(normalized, restated) {
				t.Errorf("installed slim rule restates MCP-injected rule %q", restated)
			}
		}
		for _, kept := range []string{
			"call `mem_current_project` and wait for it",
			"(4) otherwise pass the exact returned `project` as `project`",
			"project_choice_reason=user_selected_after_ambiguous_project",
			"`recovery_token`",
		} {
			if !strings.Contains(normalized, kept) {
				t.Errorf("installed slim rule lost %q", kept)
			}
		}
	})

	t.Run("claude-full", func(t *testing.T) {
		home := t.TempDir()
		engram.SetLookPathForTest(t, "/opt/homebrew/bin/engram", "")

		// An engram below the Decision 1 floor falls back to the full section.
		result, err := engram.InjectWithOptions(home, claudeAdapter(), engram.InjectOptions{Version: "1.3.0"})
		if err != nil {
			t.Fatalf("engram.InjectWithOptions(claude, below floor) error = %v", err)
		}
		if !result.Changed {
			t.Fatal("engram.InjectWithOptions(claude, below floor) changed = false")
		}

		claudeMD := readTestFile(t, claude.RulePath(home, claude.RuleEngram))
		assertDeliveryGuarantee(t, "claude CLAUDE.md (full)", claudeMD, installedFullFailureContract)
		assertRejectsOppositeFailureContract(t, "claude CLAUDE.md (full)", claudeMD, installedFullFailureContract, fullPositiveFailureContract, fullOppositeFailureContract)
	})
}
