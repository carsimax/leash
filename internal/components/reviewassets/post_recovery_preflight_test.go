package reviewassets

import (
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

// After a successful recover, the rendered v2 contract sends the agent back
// through the lens-free STATUS preflight and its returned next_transition.
func TestRenderedV2ContractsNamePostRecoveryPreflight(t *testing.T) {
	for _, agent := range []model.AgentID{model.AgentClaudeCode} {
		t.Run(string(agent), func(t *testing.T) {
			contract, err := ReviewExecutionContractFor(agent)
			if err != nil {
				t.Fatal(err)
			}
			instruction := "After successful `review recover` into `reviewing` under the derived successor name, run the same selectorless v2 preflight from the same worktree: " +
				"`lsh review status --contract lsh.review-integration/v2 --agent " + string(agent) + " --next-transition`, retaining target selectors but omitting START lens flags. " +
				"It binds the successor in that slot; follow only its returned `next_transition`."
			if !strings.Contains(contract, instruction) {
				t.Errorf("rendered contract does not name the lens-free post-recovery entry and routing rule")
			}
			if strings.Contains(contract, "**Preflight only.**") {
				t.Errorf("rendered contract still describes selectorless STATUS as START-only")
			}
		})
	}
}
