// Package reviewassets owns runtime review contract rendering independently of SDD.
package reviewassets

import (
	"fmt"
	"strings"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents/capabilitymanifest"
	"github.com/gentleman-programming/gentle-ai/v5/internal/assets"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/agentguidance"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewerprovider"
)

const identityPlaceholder = "{{LSH_RUNTIME_AGENT_ID}}"

const concurrentGroup = "### Concurrent Reviewer Group\n\n" +
	"A fresh `collect.inputs` set can return several distinct, independent `review.capture-result` reviewer slots. Launch every returned capture operation concurrently, in provider order: start all of them without waiting between launches, then wait for every result. For canonical 4R the order is `review-risk`, `review-resilience`, `review-readability`, `review-reliability`.\n\n" +
	"Each launch runs only its own provider-issued `review.capture-result` argument tokens, exactly as returned. The order in which results complete carries no authority: shared Go admission and election own reduction and semantics, and the final admitted capture owns reduction and closure. On `approved`, authority is already burned, so do not FINALIZE and do not issue a trailing STATUS. On `correction_required`, continue only through the exact bound STATUS and the provider-issued `review.capture-correction-plan` binding. After a malformed or nonterminal capture, reconcile through the exact bound STATUS and retry only an identically reoffered slot."

// ReviewExecutionContractFor returns the runtime-bound provider-owned contract.
func ReviewExecutionContractFor(agent model.AgentID) (string, error) {
	manifest, err := capabilitymanifest.ForAgent(agent)
	if err != nil || !manifest.Advertises(capabilitymanifest.ContractReviewTransportV1) {
		return "", fmt.Errorf("%s does not render the review execution contract", agent)
	}
	return strings.ReplaceAll(ContractFor(agent), identityPlaceholder, string(agent)), nil
}

// stopCodesHeading opens the block of the contract that lists every stop reason
// code. It is the one place the contract is cut: the orchestrator delivery puts
// the block in a skill of its own.
const stopCodesHeading = "### Continue after a stop reason code"

// ReviewContractFor returns the runtime-bound contract cut around its stop
// reason code block, which ends before the next heading of the same or a higher
// level. It fails when the heading is missing or the parts do not rebuild the
// contract, so a reworded contract cannot silently lose its stop codes.
func ReviewContractFor(agent model.AgentID) (agentguidance.ReviewContract, error) {
	rendered, err := ReviewExecutionContractFor(agent)
	if err != nil {
		return agentguidance.ReviewContract{}, err
	}
	contract := strings.TrimSpace(rendered)
	start := strings.Index(contract, "\n"+stopCodesHeading+"\n")
	if start < 0 {
		return agentguidance.ReviewContract{}, fmt.Errorf("review execution contract has no %q block", stopCodesHeading)
	}
	start++
	end := len(contract)
	offset := start + len(stopCodesHeading)
	for _, next := range []string{"\n### ", "\n## ", "\n# "} {
		if at := strings.Index(contract[offset:], next); at >= 0 && offset+at+1 < end {
			end = offset + at + 1
		}
	}
	parts := agentguidance.ReviewContract{
		BeforeStopCodes: strings.TrimSpace(contract[:start]),
		StopCodes:       strings.TrimSpace(contract[start:end]),
		AfterStopCodes:  strings.TrimSpace(contract[end:]),
	}
	if parts.BeforeStopCodes == "" || parts.AfterStopCodes == "" || parts.Whole() != contract {
		return agentguidance.ReviewContract{}, fmt.Errorf("review execution contract does not split cleanly around %q", stopCodesHeading)
	}
	return parts, nil
}

// ContractFor renders the shared review contract for an agent's transport.
func ContractFor(agent model.AgentID) string {
	contract := strings.TrimSpace(assets.MustRead("skills/_shared/review-ledger-contract.md"))
	switch {
	case reviewerprovider.RegisteredRuntime(agent):
		return contract + "\n\n" + concurrentGroup
	}
	return contract
}
