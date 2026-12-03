package reviewassets

import (
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

func TestRuntimeContracts(t *testing.T) {
	for _, tc := range []struct {
		agent              model.AgentID
		required, excluded string
	}{
		{model.AgentClaudeCode, "lsh review status --cwd <repo> --contract lsh.review-integration/v2 --agent claude-code --next-transition", "gentle_review_capture_group"},
	} {
		t.Run(string(tc.agent), func(t *testing.T) {
			got, err := ReviewExecutionContractFor(tc.agent)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(got, tc.required) || strings.Contains(got, tc.excluded) || strings.Contains(got, identityPlaceholder) {
				t.Fatalf("incorrect runtime contract for %s", tc.agent)
			}
		})
	}
	if _, err := ReviewExecutionContractFor(model.AgentID("unsupported-runtime")); err == nil {
		t.Fatal("unsupported runtime accepted")
	}
}
