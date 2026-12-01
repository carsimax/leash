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

const identityPlaceholder = "{{GENTLE_AI_RUNTIME_AGENT_ID}}"

const concurrentGroup = "### Concurrent Reviewer Group (MANDATORY)\n\n" +
	"When one fresh `collect.inputs` set contains multiple distinct independent `review.capture-result` reviewer slots, launch every returned capture operation concurrently in provider order: start all without waiting between launches, then wait for every result. For canonical 4R, preserve `review-risk`, `review-resilience`, `review-readability`, `review-reliability` order.\n\n" +
	"Each launch runs only its own provider-issued `review.capture-result` argument tokens exactly as returned. Completion order is not authority: shared Go admission/election owns reduction and semantics. The final admitted capture owns reduction and closure. On `approved`, authority is already burned: do not FINALIZE or issue a trailing STATUS. On `correction_required`, continue only through exact bound STATUS and the provider-issued `review.capture-correction-plan` binding. After a malformed or nonterminal capture, reconcile through exact bound STATUS and retry only an identically reoffered slot."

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
