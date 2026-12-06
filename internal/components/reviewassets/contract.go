// Package reviewassets installs what the native review flow needs inside
// Claude Code's config root: the review contract text, the worker and judge
// agent files with their ownership ledger, the leash themes and the status
// line script with its setting.
package reviewassets

import (
	"errors"
	"fmt"
	"strings"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents/capabilitymanifest"
	"github.com/gentleman-programming/gentle-ai/v5/internal/assets"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/agentguidance"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewerprovider"
)

const (
	contractAssetPath   = "skills/_shared/review-ledger-contract.md"
	identityPlaceholder = "{{LSH_RUNTIME_AGENT_ID}}"
	stopCodesHeading    = "### Continue after a stop reason code"
)

// concurrentGroup is appended to the contract of a runtime that is a
// registered reviewer provider. Its level 3 heading keeps it out of the stop
// code block when ReviewContractFor cuts the contract.
const concurrentGroup = "### Concurrent Reviewer Group\n\n" +
	"A fresh `collect.inputs` set can return several independent `review.capture-result` reviewer slots. " +
	"Launch every returned capture operation concurrently, in provider order: start all of them without waiting between launches, then wait for every result. " +
	"For the canonical four lenses that order is `review-risk`, `review-resilience`, `review-readability`, `review-reliability`. " +
	"Each launch runs only its own provider-issued capture argument tokens, exactly as returned.\n\n" +
	"The order in which results complete carries no authority: admission and election in the engine own the semantics, and the final admitted capture owns reduction and closure. " +
	"On `approved`, authority is already burned, so do not FINALIZE and do not issue a trailing STATUS. " +
	"On `correction_required`, continue only through the exact bound STATUS and the provider-issued `review.capture-correction-plan` binding. " +
	"After a malformed or nonterminal capture, reconcile through the bound STATUS and retry only an identically reoffered slot."

// ContractFor returns the review contract text for agent with the runtime
// identity placeholder still in place.
func ContractFor(agent model.AgentID) string {
	contract := strings.TrimSpace(assets.MustRead(contractAssetPath))
	if reviewerprovider.RegisteredRuntime(agent) {
		contract += "\n\n" + concurrentGroup
	}
	return contract
}

// ReviewExecutionContractFor returns the contract bound to agent's runtime
// id. It fails for a runtime that does not advertise the review transport.
func ReviewExecutionContractFor(agent model.AgentID) (string, error) {
	manifest, err := capabilitymanifest.ForAgent(agent)
	if err != nil || !manifest.Advertises(capabilitymanifest.ContractReviewTransportV1) {
		return "", fmt.Errorf("%s does not render the review execution contract", agent)
	}
	return strings.ReplaceAll(ContractFor(agent), identityPlaceholder, string(agent)), nil
}

// ReviewContractFor returns the execution contract cut into the text before
// its stop reason code block, the block, and the text after it. The cut must
// be lossless: the three parts joined by blank lines rebuild the contract.
func ReviewContractFor(agent model.AgentID) (agentguidance.ReviewContract, error) {
	contract, err := ReviewExecutionContractFor(agent)
	if err != nil {
		return agentguidance.ReviewContract{}, err
	}
	contract = strings.TrimSpace(contract)
	start, end, found := stopCodesBlock(contract)
	if !found {
		return agentguidance.ReviewContract{}, fmt.Errorf("review execution contract has no %q block", stopCodesHeading)
	}
	parts := agentguidance.ReviewContract{
		BeforeStopCodes: strings.TrimSpace(contract[:start]),
		StopCodes:       strings.TrimSpace(contract[start:end]),
		AfterStopCodes:  strings.TrimSpace(contract[end:]),
	}
	if parts.BeforeStopCodes == "" || parts.AfterStopCodes == "" || parts.Whole() != contract {
		return agentguidance.ReviewContract{}, errors.New(`review execution contract does not split cleanly around "` + stopCodesHeading + `"`)
	}
	return parts, nil
}

// stopCodesBlock returns the byte range of the stop reason code block: from
// its heading line, which may not be the first line, up to the next heading
// of level 1 to 3 or the end of the document.
func stopCodesBlock(contract string) (start, end int, found bool) {
	offset := 0
	for _, line := range strings.SplitAfter(contract, "\n") {
		text := strings.TrimSuffix(line, "\n")
		switch {
		case !found:
			if offset > 0 && text == stopCodesHeading {
				start, found = offset, true
			}
		case startsSectionHeading(text):
			return start, offset, true
		}
		offset += len(line)
	}
	return start, len(contract), found
}

func startsSectionHeading(line string) bool {
	return strings.HasPrefix(line, "# ") || strings.HasPrefix(line, "## ") || strings.HasPrefix(line, "### ")
}
