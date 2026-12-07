package main

import (
	"os"
	"testing"
)

// TestPortableReviewAuthorityJourneys is the driven pin for B5 and B6: it
// runs the native review authority journeys against a real lsh binary.
func TestPortableReviewAuthorityJourneys(t *testing.T) {
	binary := os.Getenv("LSH_BENCH_BINARY")
	if binary == "" {
		t.Skip("set LSH_BENCH_BINARY to run the native review authority journeys")
	}
	wanted := map[string]bool{
		"j59-current-status-and-start-ignore-sibling-worktree-transaction": false,
		"j111-approved-transaction-burns-and-shipped-gates-are-unmanaged":  false,
	}
	for _, journey := range Journeys() {
		if _, ok := wanted[journey.ID]; !ok {
			continue
		}
		wanted[journey.ID] = true
		t.Run(journey.ID, func(t *testing.T) {
			result := runJourney(binary, journey)
			if result.Status != StatusCompleted {
				t.Errorf("status = %q (%s; unsupported %v), want %q", result.Status, result.FailureReason, result.UnsupportedSteps, StatusCompleted)
			}
		})
	}
	for id, found := range wanted {
		if !found {
			t.Errorf("journey %q is not registered in Journeys()", id)
		}
	}
}
