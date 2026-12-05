package agentguidance

import (
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents/capabilitymanifest"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/filemerge"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

// OrchestratorSectionID is the managed marker section that owns the
// orchestrator instructions in the single-file delivery. The ODD protocol
// itself is owned by the routing section that follows it.
const OrchestratorSectionID = "orchestrator"

// ErrMissingReviewContract fails closed when a runtime that advertises the
// native review transport would receive an orchestrator without its review
// execution contract: installing a review lifecycle with no procedure in it is
// worse than refusing the install.
var ErrMissingReviewContract = errors.New("review execution contract source is not configured")

// ReviewContractSource renders the runtime-bound native review execution
// contract. It is reviewassets.ReviewContractFor in production; the seam exists
// only because reviewassets already imports this package. Callers pass it
// through RoutingOptions.ReviewContract or RenderOrchestratorWithSource.
type ReviewContractSource func(model.AgentID) (ReviewContract, error)

var (
	reviewContractMu     sync.RWMutex
	reviewContractSource ReviewContractSource
)

// reviewExecutionContract returns the contract for a runtime that receives
// receipt-driven development. A non-nil source wins over the package-level
// fallback.
func reviewExecutionContract(agent model.AgentID, source ReviewContractSource) (ReviewContract, error) {
	if _, err := capabilitymanifest.ForAgent(agent); err != nil {
		return ReviewContract{}, err
	}
	if !model.SupportsReceiptDrivenDevelopment(agent) {
		return ReviewContract{}, fmt.Errorf("the orchestrator prompt includes the review contract, which %q does not receive", agent)
	}
	if source == nil {
		reviewContractMu.RLock()
		source = reviewContractSource
		reviewContractMu.RUnlock()
	}
	if source == nil {
		return ReviewContract{}, fmt.Errorf("review contract source was not wired for %q (set RoutingOptions.ReviewContract): %w", agent, ErrMissingReviewContract)
	}
	contract, err := source(agent)
	if err != nil {
		return ReviewContract{}, err
	}
	if strings.TrimSpace(contract.BeforeStopCodes) == "" || strings.TrimSpace(contract.StopCodes) == "" {
		return ReviewContract{}, ErrMissingReviewContract
	}
	return contract, nil
}

// RenderOrchestratorWithSource renders the orchestrator section of the
// single-file delivery with an explicit review contract source, which takes
// precedence over the package-level fallback. Only Claude Code has an
// orchestrator; any other runtime is rejected.
func RenderOrchestratorWithSource(agent model.AgentID, source ReviewContractSource) (string, error) {
	orchestrator, _, err := renderPromptSections(agent, RoutingOptions{ReviewContract: source})
	return orchestrator, err
}

// injectOrchestratorSection merges the orchestrator block into existing
// guidance: the orchestrator sits ahead of the routing block it points to.
// Content outside managed markers is never touched.
func injectOrchestratorSection(existing, orchestrator string) string {
	open := managedOpenMarker(OrchestratorSectionID)
	if strings.Contains(existing, open) {
		return filemerge.InjectMarkdownSection(existing, OrchestratorSectionID, orchestrator)
	}

	routing := lineStartIndex(existing, managedOpenMarker(RoutingSectionID))
	if routing < 0 {
		return filemerge.InjectMarkdownSection(existing, OrchestratorSectionID, orchestrator)
	}
	block := open + "\n" + strings.TrimRight(orchestrator, "\n") + "\n" + managedCloseMarker(OrchestratorSectionID) + "\n\n"
	return existing[:routing] + block + existing[routing:]
}

func managedOpenMarker(sectionID string) string  { return "<!-- lsh:" + sectionID + " -->" }
func managedCloseMarker(sectionID string) string { return "<!-- /lsh:" + sectionID + " -->" }

// lineStartIndex returns the first index of needle that starts a line.
func lineStartIndex(content, needle string) int {
	offset := 0
	for {
		idx := strings.Index(content[offset:], needle)
		if idx < 0 {
			return -1
		}
		abs := offset + idx
		if abs == 0 || content[abs-1] == '\n' {
			return abs
		}
		offset = abs + 1
	}
}
