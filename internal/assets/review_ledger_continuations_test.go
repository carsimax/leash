package assets

import (
	"io/fs"
	"regexp"
	"strings"
	"testing"
)

// TestReviewLedgerKeepsContinuationConditions pins stop-code continuations and
// entry conditions the review tooling relies on. Each case names the change
// that breaks it: dropping the quoted condition from the contract wording.
func TestReviewLedgerKeepsContinuationConditions(t *testing.T) {
	data, err := fs.ReadFile(FS, "skills/_shared/review-ledger-contract.md")
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	row := func(code string) string {
		m := regexp.MustCompile("(?m)^\\| [^\\n]*`" + code + "`[^\\n]*\\|$").FindString(text)
		if m == "" {
			t.Fatalf("no stop-code row for %s", code)
		}
		return m
	}
	checks := []struct{ name, hay, want string }{
		// Breaks if the budget row stops pointing at smaller candidates.
		{"budget row points at smaller candidates", row("correction_context_budget_exceeded"), "smaller"},
		// Breaks if the no-continuation path of a release row disappears.
		{"release row keeps the no-continuation path", row("correction_request_unavailable"), "Without a continuation"},
		{"release row abandons only through a continuation", row("correction_request_unavailable"), "only through that continuation"},
		// Breaks if the committed-only commit/amend rule is dropped.
		{"corrected candidate keeps committed-only rule", row("corrected_candidate_unavailable"), "committed-only"},
		// Breaks if recovery is routed through S instead of the returned command.
		{"recovery scope retries the returned recover", row("recovery_scope_unchanged"), "lsh review recover"},
		// Breaks if the staged overlay row stops telling the agent to start fresh.
		{"staged overlay row starts fresh", row("staged_workspace_overlay_recovery_unavailable"), "start fresh"},
		// Breaks if the consent resume loses the committed-range flags.
		{"consent resume keeps committed-range flags", regexp.MustCompile("(?m)^- `consent-required`.*$").FindString(text), "--committed-only"},
		// Breaks if the entry rule loses the explicit-opt-out qualifier.
		{"entry rule needs an explicit opt-out", text, "the user explicitly chose to leave the candidate unreviewed"},
	}
	for _, c := range checks {
		if !strings.Contains(c.hay, c.want) {
			t.Errorf("%s: missing %q", c.name, c.want)
		}
	}
	// Breaks if S is reintroduced: it replays the captured --workspace-overlay command and loops.
	if strings.Contains(row("staged_workspace_overlay_recovery_unavailable"), "then `S`") {
		t.Errorf("staged overlay row routes through S, which re-runs the captured --workspace-overlay command")
	}
	// Breaks if the entry rule again forbids running START, contradicting lifecycle step 2.
	if strings.Contains(text, "leave it to the preflight") {
		t.Errorf("entry rule tells the agent not to run START, contradicting the atomic lifecycle step 2")
	}
}
