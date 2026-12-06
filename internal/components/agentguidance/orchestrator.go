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

// OrchestratorSectionID names the managed section of the single-file delivery
// that holds the orchestrator text.
const OrchestratorSectionID = "orchestrator"

// ErrMissingReviewContract reports that no usable review execution contract
// reached the renderer.
var ErrMissingReviewContract = errors.New("review execution contract source is not configured")

// ReviewContractSource returns the review execution contract of one runtime.
// It is a function value because the package that owns the contract imports
// this one.
type ReviewContractSource func(model.AgentID) (ReviewContract, error)

// reviewContractSource is the fallback used when a caller passes no source.
// Production never sets it; tests do, under reviewContractMu.
var (
	reviewContractMu     sync.RWMutex
	reviewContractSource ReviewContractSource
)

// RenderOrchestratorWithSource returns the orchestrator section of the
// single-file delivery for agent, with the review contract taken from source.
func RenderOrchestratorWithSource(agent model.AgentID, source ReviewContractSource) (string, error) {
	orchestrator, _, err := renderPromptSections(agent, RoutingOptions{ReviewContract: source})
	if err != nil {
		return "", err
	}
	return orchestrator, nil
}

// reviewExecutionContract resolves the contract the prompt of agent includes.
// It fails when the runtime does not receive one, when no source is wired, and
// when the source returns a contract without its first part or its stop codes.
func reviewExecutionContract(agent model.AgentID, source ReviewContractSource) (ReviewContract, error) {
	if _, err := capabilitymanifest.ForAgent(agent); err != nil {
		return ReviewContract{}, err
	}
	if !model.SupportsReceiptDrivenDevelopment(agent) {
		return ReviewContract{}, fmt.Errorf("the orchestrator prompt includes the review contract, which %q does not receive", agent)
	}
	if source == nil {
		source = fallbackReviewContractSource()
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

func fallbackReviewContractSource() ReviewContractSource {
	reviewContractMu.RLock()
	defer reviewContractMu.RUnlock()
	return reviewContractSource
}

func managedOpenMarker(sectionID string) string  { return "<!-- lsh:" + sectionID + " -->" }
func managedCloseMarker(sectionID string) string { return "<!-- /lsh:" + sectionID + " -->" }

// injectOrchestratorSection puts the orchestrator text into existing as its
// managed section. An existing section is replaced where it stands. A new one
// goes directly ahead of a routing section that starts a line, so the prompt
// reads orchestrator first, and at the end of the text otherwise.
func injectOrchestratorSection(existing, orchestrator string) string {
	if strings.Contains(existing, managedOpenMarker(OrchestratorSectionID)) {
		return filemerge.InjectMarkdownSection(existing, OrchestratorSectionID, orchestrator)
	}
	at := lineStartIndex(existing, managedOpenMarker(RoutingSectionID))
	if at < 0 {
		return filemerge.InjectMarkdownSection(existing, OrchestratorSectionID, orchestrator)
	}
	block := managedOpenMarker(OrchestratorSectionID) + "\n" +
		strings.TrimRight(orchestrator, "\n") + "\n" +
		managedCloseMarker(OrchestratorSectionID) + "\n\n"
	return existing[:at] + block + existing[at:]
}

// lineStartIndex returns the offset of the first occurrence of marker that
// begins a line of text, or -1.
func lineStartIndex(text, marker string) int {
	if strings.HasPrefix(text, marker) {
		return 0
	}
	if at := strings.Index(text, "\n"+marker); at >= 0 {
		return at + 1
	}
	return -1
}
