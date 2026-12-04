package reviewassets

import (
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

// Break: dropping the group, reordering the four lenses, or losing one of the
// stop conditions (no FINALIZE or trailing STATUS after approval, reconcile
// through the bound STATUS, retry only an identically reoffered slot) changes
// how the concurrent capture slots are driven.
func TestContractForAppendsTheConcurrentReviewerGroup(t *testing.T) {
	contract := ContractFor(model.AgentClaudeCode)
	start := strings.Index(contract, "### Concurrent Reviewer Group")
	if start < 0 {
		t.Fatal("the review contract has no Concurrent Reviewer Group section")
	}
	group := contract[start:]

	previous := -1
	for _, lens := range []string{"`review-risk`", "`review-resilience`", "`review-readability`", "`review-reliability`"} {
		at := strings.Index(group, lens)
		if at <= previous {
			t.Fatalf("lens %s is missing or out of provider order in:\n%s", lens, group)
		}
		previous = at
	}
	for _, want := range []string{
		"`collect.inputs`",
		"`review.capture-result`",
		"Launch every returned capture operation concurrently, in provider order",
		"start all of them without waiting between launches, then wait for every result",
		"exactly as returned",
		"The order in which results complete carries no authority",
		"the final admitted capture owns reduction and closure",
		"On `approved`, authority is already burned, so do not FINALIZE and do not issue a trailing STATUS",
		"On `correction_required`, continue only through the exact bound STATUS and the provider-issued `review.capture-correction-plan` binding",
		"retry only an identically reoffered slot",
	} {
		if !strings.Contains(group, want) {
			t.Errorf("the concurrent reviewer group is missing %q", want)
		}
	}
}
