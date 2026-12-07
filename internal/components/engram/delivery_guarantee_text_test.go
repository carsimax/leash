package engram

import (
	"strings"
	"testing"
)

// The semantic-match vocabulary below is shared by the engram protocol text
// tests in this package.

// normalizeForSemanticMatch lowercases s and collapses every whitespace run to
// one space, so line wraps never hide a phrase.
func normalizeForSemanticMatch(s string) string {
	return strings.ToLower(strings.Join(strings.Fields(s), " "))
}

// invariant names a phrase a protocol surface must carry.
type invariant struct {
	name   string
	phrase string
}

var commonDeliveryInvariants = []invariant{
	{"memory-is-bookkeeping", "bookkeeping"},
	{"saving-never-counts-as-answering", "never counts as answering"},
	{"turn-ends-with-answer-as-final-message", "final message"},
	{"save-before-composing-the-reply", "before composing"},
}

var fullFailureContract = []invariant{
	{"failure-delivers-complete-answer", "fails or times out, deliver the complete answer anyway and note the failure briefly"},
	{"failure-never-blocks-truncates-or-replaces", "failed or slow memory operation never blocks, truncates, or replaces the reply"},
}

const positiveFailureSentence = "If a memory call (`mem_save`, `mem_judge`, `mem_session_summary`) fails or times out, deliver the complete answer anyway and note the failure briefly — a failed or slow memory operation never blocks, truncates, or replaces the reply."

const oppositeFailureSentence = "If a memory call (`mem_save`, `mem_judge`, `mem_session_summary`) fails or times out, do not deliver the complete answer anyway; a failed or slow memory operation may block, truncate, or replace the reply."

func missingDelivery(content string, failure []invariant) []string {
	normalized := normalizeForSemanticMatch(content)
	missing := []string{}
	for _, group := range [][]invariant{commonDeliveryInvariants, failure} {
		for _, inv := range group {
			if !strings.Contains(normalized, inv.phrase) {
				missing = append(missing, inv.name)
			}
		}
	}
	return missing
}

func TestDeliveryGuaranteeSemantics_RenderedSurfaces(t *testing.T) {
	for _, name := range missingDelivery(protocolFull(), fullFailureContract) {
		t.Errorf("surface %q violates delivery-guarantee invariant %q", "full", name)
	}
}

func TestDeliveryGuaranteeSemantics_RejectsOppositeFailureContract(t *testing.T) {
	t.Run("full", func(t *testing.T) {
		normalized := normalizeForSemanticMatch(protocolFull())
		mutated := strings.Replace(normalized,
			normalizeForSemanticMatch(positiveFailureSentence),
			normalizeForSemanticMatch(oppositeFailureSentence), 1)
		if mutated == normalized {
			t.Fatalf("positive failure contract was not found in %s surface", "full")
		}
		if len(missingDelivery(mutated, fullFailureContract)) == 0 {
			t.Fatalf("opposite failure contract retained weak fragments and was incorrectly accepted")
		}
	})
}

func TestDeliveryGuaranteeSemantics_SlimDefersToMCPInstructions(t *testing.T) {
	slim := normalizeForSemanticMatch(protocolSlim())
	for _, phrase := range []string{
		"never counts as answering",
		"final message",
		"before composing",
		"memory failures never block",
		"mem_session_summary` for a significant",
		"call `mem_save` proactively",
	} {
		if strings.Contains(slim, phrase) {
			t.Errorf("slim protocol restates MCP-injected rule %q", phrase)
		}
	}
}
