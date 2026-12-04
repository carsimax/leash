// Package reviewassets owns runtime review contract rendering independently of SDD.
package reviewassets

import (
	"fmt"
	"strings"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents/capabilitymanifest"
	"github.com/gentleman-programming/gentle-ai/v5/internal/assets"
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

// ContractFor renders the shared review contract for an agent's transport.
func ContractFor(agent model.AgentID) string {
	contract := strings.TrimSpace(assets.MustRead("skills/_shared/review-ledger-contract.md"))
	switch {
	case reviewerprovider.RegisteredRuntime(agent):
		return contract + "\n\n" + concurrentGroup
	}
	return contract
}
