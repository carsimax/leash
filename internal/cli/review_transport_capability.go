package cli

import (
	"errors"
	"fmt"
	"strings"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents/capabilitymanifest"
	"github.com/gentleman-programming/gentle-ai/v5/internal/catalog"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

const reviewImmutableTransportUnsupportedCode = "immutable_review_transport_unsupported"

// reviewImmutableTransportUnsupportedReason classifies a refusal raised
// because the runtime cannot carry immutable receipt review.
var reviewImmutableTransportUnsupportedReason = reviewPreflightReason{
	Code:       reviewImmutableTransportUnsupportedCode,
	Message:    "The active runtime cannot provide immutable receipt-review transport; to keep working without receipt review here, run `lsh review mode disable --scope clone --cwd <repo>`.",
	NextAction: r4NextStop,
}

// reviewImmutableTransport names how a runtime carries immutable review.
type reviewImmutableTransport string

const (
	reviewImmutableTransportUnsupported         reviewImmutableTransport = "unsupported"
	reviewImmutableTransportClaudePromptCarried reviewImmutableTransport = "claude_prompt_carried"
)

// reviewImmutableRuntimePolicy is the fixed immutable review policy of one
// runtime.
type reviewImmutableRuntimePolicy struct {
	Eligible  bool
	Transport reviewImmutableTransport
	Refusal   error
}

// reviewImmutableRuntimeCapability answers the policy of a runtime from its
// compiled manifest. Only claude-code is eligible.
func reviewImmutableRuntimeCapability(agent model.AgentID) reviewImmutableRuntimePolicy {
	policy := reviewImmutableRuntimePolicy{Transport: reviewImmutableTransportUnsupported}
	if agent != model.AgentClaudeCode {
		return policy
	}
	policy.Eligible = true
	if manifest, err := capabilitymanifest.ForAgent(agent); err == nil && manifest.Advertises(capabilitymanifest.ContractImmutableReviewExecutorV1) {
		policy.Transport = reviewImmutableTransportClaudePromptCarried
	}
	return policy
}

func (capability reviewImmutableRuntimePolicy) supportsImmutableReceiptReview() bool {
	return capability.Transport == reviewImmutableTransportClaudePromptCarried
}

// reviewTransportSupportedRuntimeIDs lists, in catalog order, the runtimes
// that support immutable review.
func reviewTransportSupportedRuntimeIDs() []string {
	ids := []string{}
	for _, agent := range catalog.AllAgents() {
		if reviewImmutableRuntimeCapability(agent.ID).supportsImmutableReceiptReview() {
			ids = append(ids, string(agent.ID))
		}
	}
	return ids
}

// reviewTransportRefusalExitGuidance is the way out appended to transport
// refusals.
func reviewTransportRefusalExitGuidance() string {
	return "; exit receipt-driven review with `lsh review mode disable --scope clone --cwd <repo>`; supported immutable review runtimes: " +
		strings.Join(reviewTransportSupportedRuntimeIDs(), ", ")
}

// reviewRuntimeWithImmutableTransport admits only a runtime that can carry
// immutable receipt review.
func reviewRuntimeWithImmutableTransport(agent string) (model.AgentID, error) {
	if strings.TrimSpace(agent) == "" || agent != strings.TrimSpace(agent) {
		// refusal:by-design operator-knowledge: only the operator knows which runtime hosts this session
		return "", errors.New("the active review runtime is unknown")
	}
	runtimeID := model.AgentID(agent)
	policy := reviewImmutableRuntimeCapability(runtimeID)
	if policy.Refusal != nil {
		return "", policy.Refusal
	}
	if !policy.Eligible {
		// refusal:by-design world-action: runtimes outside the fixed policy cannot receive immutable review authority
		return "", fmt.Errorf("the active runtime is not eligible for immutable receipt review%s", reviewTransportRefusalExitGuidance())
	}
	if !policy.supportsImmutableReceiptReview() {
		// refusal:by-design world-action: the transport comes from the compiled manifest, so the exit is a build change
		return "", fmt.Errorf("the active runtime lacks immutable receipt-review transport%s", reviewTransportRefusalExitGuidance())
	}
	return runtimeID, nil
}

// reviewRuntimeAgentCount counts --agent flags before a "--" terminator.
// Only the agent flag consumes a following value.
func reviewRuntimeAgentCount(args []string) int {
	count := 0
	for index := 0; index < len(args); index++ {
		arg := args[index]
		if arg == "--" {
			break
		}
		name := arg
		for stripped := 0; stripped < 2 && strings.HasPrefix(name, "-"); stripped++ {
			name = name[1:]
		}
		if name == arg || strings.Trim(arg, "-") == "" {
			continue
		}
		key, _, hasValue := strings.Cut(name, "=")
		if key != "agent" {
			continue
		}
		count++
		if !hasValue {
			index++
		}
	}
	return count
}
