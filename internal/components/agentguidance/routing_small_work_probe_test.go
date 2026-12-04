package agentguidance

import (
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

// Break: small work demands RED unconditionally, or step 6 loses "applicable".
func TestRoutingSmallWorkKeepsTestFirstApplicability(t *testing.T) {
	rendered, err := RenderRouting(model.AgentClaudeCode)
	if err != nil {
		t.Fatal(err)
	}
	for _, banned := range []string{"it observes RED before the fix", "observe RED inline"} {
		if strings.Contains(rendered, banned) {
			t.Errorf("routing makes RED unconditional: %q", banned)
		}
	}
	if !strings.Contains(rendered, "applicable test-first policy") {
		t.Error("step 6 lost the applicability qualifier of the test-first policy")
	}
}
