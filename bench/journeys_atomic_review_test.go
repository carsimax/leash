package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// allDeclaredJourneys returns the core corpus plus every registered axis's
// journeys, so the declaration checks below cover both.
func allDeclaredJourneys() []Journey {
	journeys := append([]Journey{}, Journeys()...)
	for _, axis := range Axes() {
		journeys = append(journeys, axis.Journeys()...)
	}
	return journeys
}

func TestCorpusJourneysDeclareReviewMode(t *testing.T) {
	for _, journey := range allDeclaredJourneys() {
		if journey.Review != reviewOptedIn && journey.Review != reviewUntouched {
			t.Errorf("journey %q declares review mode %q; every runnable journey must explicitly opt in or remain untouched", journey.ID, journey.Review)
		}
	}
}

func TestRetiredSDDReplacementsRemainActive(t *testing.T) {
	active := make(map[string]bool)
	for _, journey := range allDeclaredJourneys() {
		active[journey.ID] = true
	}
	for _, id := range []string{
		"j47-disabled-mode-archives-discovered-scope-changed-authority",
		"j49-status-without-cwd-honors-kill-switch",
		"j96-sdd-same-parent-repository-edit-authority",
		"j98-sdd-flat-root-spec-is-discovered",
		"j107-sdd-approved-active-change-allows-shared-openspec-scaffolding",
		"j128-historical-verification-does-not-block-apply",
	} {
		replacement, ok := retiredAtomicJourneyReplacements[id]
		if !ok || !active[replacement] || active[id] {
			t.Errorf("retired %q: replacement %q, mapped=%t active=%t retired active=%t", id, replacement, ok, active[replacement], active[id])
		}
	}
}

func TestCorpusRejectsRetiredOrdinaryPathReviewJourneys(t *testing.T) {
	for _, journey := range allDeclaredJourneys() {
		if replacement, stale := retiredAtomicJourneyReplacements[journey.ID]; stale {
			t.Errorf("retired lifecycle journey %q is still registered; #3417/#3587 replaces it with %q", journey.ID, replacement)
		}
	}
}

func TestCorpusDoesNotReintroduceRetiredReceiptAndGatePins(t *testing.T) {
	retiredPins := []string{
		"receipt survives",
		"receipt preserves",
		"receipt allows",
		"pre-push allows",
		"pre-pr binds",
		"gate allows",
		"gate denies",
		"gate blocks",
		"delivery is discovered selector-free",
		"staged delivery candidate can validate",
	}
	for _, journey := range allDeclaredJourneys() {
		if journey.ID == "j85-review-parse-refusals-are-preflight" {
			// TestHistoricalCompatibilityJourneysAreNarrowlyNamed constrains the
			// retained historical parser/refusal compatibility fixture.
			continue
		}
		declaration := strings.ToLower(journey.Title)
		for _, step := range journey.Steps {
			declaration += " " + strings.ToLower(step.Name)
		}
		for _, pin := range retiredPins {
			if strings.Contains(declaration, pin) {
				t.Errorf("journey %q reintroduced retired #3417 receipt/gate pin %q: %s", journey.ID, pin, declaration)
			}
		}
	}
}

func TestActiveJourneyAndAxisDeclarationsExcludeRetiredLifecyclePins(t *testing.T) {
	for _, journey := range allDeclaredJourneys() {
		for _, step := range journey.Steps {
			if step.Requires == nil {
				continue
			}
			verb := strings.Join(step.Requires.Verb, " ")
			if verb == "review finalize" || verb == "review capture-evidence" || verb == "review retry-final-verification" {
				t.Errorf("active journey %q still requires retired lifecycle verb %q", journey.ID, verb)
			}
		}
	}
}

func TestRetiredLifecycleImplementationsArePhysicallyRemoved(t *testing.T) {
	for path, forbidden := range map[string][]string{
		"journeys_provider_capture.go": {"finalizeProviderCaptureRetry"},
		"journeys_atomic_review.go": {
			"atomicBurnFinalizeCapability",
			"finalizeAtomicBurnReviewerSlots",
			"captureAtomicFinalEvidenceDescriptorFor",
			"captureAtomicBurnEvidence",
			"captureJ02FinalEvidence",
			"finalizeAtomicBurnEvidence",
		},
	} {
		payload, err := os.ReadFile(filepath.Clean(path))
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		for _, token := range forbidden {
			if strings.Contains(string(payload), token) {
				t.Errorf("%s retains retired lifecycle residue %q", path, token)
			}
		}
	}
}

func TestHistoricalCompatibilityJourneysAreNarrowlyNamed(t *testing.T) {
	for _, journey := range allDeclaredJourneys() {
		if journey.ID != "j85-review-parse-refusals-are-preflight" {
			continue
		}
		declaration := strings.ToLower(journey.ID + " " + journey.Title + " " + journey.Source)
		if !strings.Contains(declaration, "historical") || !strings.Contains(declaration, "compatibility") {
			t.Errorf("historical compatibility journey %q must say historical and compatibility: %s", journey.ID, declaration)
		}
	}
}

func TestBenchRunnerDoesNotRestoreNewLineageEnvironmentActivation(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("runner.go"))
	if err != nil {
		t.Fatalf("read runner.go: %v", err)
	}
	if strings.Contains(string(content), "LSH_RDD_NEW_LINEAGE") {
		t.Fatal("bench runner restored retired LSH_RDD_NEW_LINEAGE ambient-authority activation")
	}
}

func TestFinalAtomicMigrationJourneysRatifyIssue3417(t *testing.T) {
	journeys := map[string]Journey{}
	for _, journey := range Journeys() {
		journeys[journey.ID] = journey
	}

	for id, required := range map[string][]string{
		"j12-rejected-capture-then-recapture":  {"#3587", "exact active lineage", "recapture"},
		"j78-lens-finding-id-prefix-discovery": {"#3587", "exact active lineage", "finding"},
	} {
		journey, ok := journeys[id]
		if !ok {
			t.Errorf("missing final #3417 migration journey %q", id)
			continue
		}
		declaration := strings.ToLower(journey.Source + " " + journey.Title)
		for _, step := range journey.Steps {
			declaration += " " + strings.ToLower(step.Name)
		}
		for _, phrase := range required {
			if !strings.Contains(declaration, strings.ToLower(phrase)) {
				t.Errorf("final #3417 migration journey %q declaration does not name %q: %s", id, phrase, declaration)
			}
		}
	}
}

func TestCurrentTerminalJourneysRequireAcknowledgementBeforeBurn(t *testing.T) {
	journeys := map[string]Journey{}
	for _, journey := range Journeys() {
		journeys[journey.ID] = journey
	}
	for _, id := range []string{
		"j105-compiled-provider-capture-retries-same-binding",
		"j111-approved-transaction-burns-and-shipped-gates-are-unmanaged",
		"j114-last-reviewer-capture-closes-and-burns",
	} {
		journey, ok := journeys[id]
		if !ok {
			t.Errorf("missing acknowledgement journey %q", id)
			continue
		}
		declaration := strings.ToLower(journey.Source + " " + journey.Title)
		for _, step := range journey.Steps {
			declaration += " " + strings.ToLower(step.Name)
		}
		if !strings.Contains(declaration, "acknowledgement") {
			t.Errorf("terminal journey %q omits the pending acknowledgement continuation: %s", id, declaration)
		}
	}
}

func TestAtomicBurnFinalStepPinsTerminalSelectorlessStatus(t *testing.T) {
	journey := atomicReviewJourneys()[0]
	last := journey.Steps[len(journey.Steps)-1]
	if last.Name != "repeat selectorless STATUS for the exact unchanged target: terminal STOP target_already_acknowledged without START" ||
		last.Requires != atomicReviewStatusCapability || last.Composite == nil {
		t.Fatalf("j111 final step must prove #4405 terminal selectorless STATUS, got %+v", last)
	}
}

func TestAtomicReviewJourneysRatifyAcknowledgementContract(t *testing.T) {
	journeys := map[string]Journey{}
	for _, journey := range Journeys() {
		journeys[journey.ID] = journey
	}

	for id, required := range map[string][]string{
		"j59-current-status-and-start-ignore-sibling-worktree-transaction": {
			"#3587", "selectorless STATUS", "START", "sibling worktree",
		},
		"j111-approved-transaction-burns-and-shipped-gates-are-unmanaged": {
			"#3797", "#4453", "#4405", "selectorless STATUS", "printed START", "acknowledgement",
			"target_already_acknowledged", "exact unchanged target", "intentionally independent review", "unmanaged",
		},
		"j114-last-reviewer-capture-closes-and-burns": {
			"#3797", "last admitted reviewer capture", "acknowledgement",
		},
		"j89-staged-validation-is-informational-and-unmanaged": {
			"#3587", "staged", "informational", "unmanaged",
		},
	} {
		journey, ok := journeys[id]
		if !ok {
			t.Errorf("missing #3417 journey %q", id)
			continue
		}
		if journey.Review != reviewOptedIn {
			t.Errorf("acknowledgement journey %q review mode = %q, want %q", id, journey.Review, reviewOptedIn)
		}
		declaration := journey.Source + " " + journey.Title
		for _, step := range journey.Steps {
			declaration += " " + step.Name
		}
		for _, phrase := range required {
			if !strings.Contains(strings.ToLower(declaration), strings.ToLower(phrase)) {
				t.Errorf("acknowledgement journey %q declaration does not name %q: %s", id, phrase, declaration)
			}
		}
	}
}
