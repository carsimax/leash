package main

import (
	"fmt"
	"sort"
	"strings"
	"testing"
)

// t1JourneySource is one production file with the journeys it declares.
type t1JourneySource struct {
	file     string
	journeys []Journey
}

// t1JourneySources maps every journey constructor to its production file.
// Every journeys_*.go file must be registered here so the collision check
// covers it.
func t1JourneySources() []t1JourneySource {
	constructors := []struct {
		file        string
		constructor func() []Journey
	}{
		{"journeys.go", coreJourneys},
		{"journeys_edge.go", edgeJourneys},
		{"journeys_review_recovery.go", reviewRecoveryJourneys},
		{"journeys_stop_hook.go", stopHookJourneys},
		{"journeys_capture_evidence_v5.go", captureEvidenceDescriptorJourneys},
		{"journeys_scope_changed_fixture.go", scopeChangedFixtureJourneys},
		{"journeys_wave1.go", waveOneJourneys},
		{"journeys_wave3.go", waveThreeJourneys},
		{"journeys_atomic_review.go", atomicReviewJourneys},
		{"journeys_wave5.go", waveFiveJourneys},
		{"journeys_zero_delta.go", zeroDeltaJourneys},
		{"journeys_lens_context_budget.go", lensContextBudgetJourneys},
		{"journeys_local_gate_advance.go", localGateBaseAdvanceJourneys},
		{"journeys_capture_result_dry_run.go", captureResultDryRunJourneys},
		{"journeys_issue_2031.go", issue2031Journeys},
		{"journeys_finding_id_prefix.go", findingIDPrefixJourneys},
		{"journeys_reviewed_superset.go", reviewedSupersetJourneys},
		{"journeys_staged_delivery.go", stagedDeliveryJourneys},
		{"journeys_frozen_lineage_resume.go", frozenLineageResumeJourneys},
		{"journeys_issue1800.go", issue1800Journeys},
		{"journeys_issue2879.go", issue2879Journeys},
		{"journeys_issue2906.go", issue2906Journeys},
		{"journeys_issue_3565.go", issue3565Journeys},
		{"journeys_repository_context.go", repositoryContextJourneys},
		{"journeys_provider_capture.go", providerCaptureRetryJourneys},
		{"journeys_issue3587.go", issue3587Journeys},
		{"journeys_issue3772.go", issue3772Journeys},
		{"journeys_issue3776.go", issue3776Journeys},
		{"journeys_issue3813.go", issue3813Journeys},
		{"journeys_issue2995.go", issue2995Journeys},
	}
	sources := make([]t1JourneySource, 0, len(constructors))
	for _, c := range constructors {
		sources = append(sources, t1JourneySource{file: c.file, journeys: removeRetiredAtomicJourneys(c.constructor())})
	}
	return sources
}

// t1JourneyIDCollisions reports, in source order, every full ID defined twice
// and every numeric prefix shared by two journeys.
func t1JourneyIDCollisions(sources []t1JourneySource) []string {
	type owner struct{ id, file string }
	fullIDs := map[string]string{}
	prefixes := map[string]owner{}
	var messages []string
	for _, source := range sources {
		for _, journey := range source.journeys {
			id := journey.ID
			if first, seen := fullIDs[id]; seen {
				messages = append(messages, fmt.Sprintf("journey ID %q is defined in both %s and %s; pick an ID no journeys_*.go file uses yet", id, first, source.file))
				continue
			}
			fullIDs[id] = source.file
			prefix, _, _ := strings.Cut(id, "-")
			if first, seen := prefixes[prefix]; seen {
				messages = append(messages, fmt.Sprintf("journey numeric prefix %q is shared by %q in %s and %q in %s; pick a number no journeys_*.go file uses yet", prefix, first.id, first.file, id, source.file))
				continue
			}
			prefixes[prefix] = owner{id: id, file: source.file}
		}
	}
	return messages
}

func TestJourneyIDCollisionsNameBothOffenders(t *testing.T) {
	cases := []struct {
		name      string
		secondID  string
		wantError string
	}{
		{"same full ID", "j110-alpha", `journey ID "j110-alpha" is defined in both journeys_alpha.go and journeys_beta.go; pick an ID no journeys_*.go file uses yet`},
		{"same prefix", "j110-beta", `journey numeric prefix "j110" is shared by "j110-alpha" in journeys_alpha.go and "j110-beta" in journeys_beta.go; pick a number no journeys_*.go file uses yet`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := t1JourneyIDCollisions([]t1JourneySource{
				{file: "journeys_alpha.go", journeys: []Journey{{ID: "j110-alpha"}}},
				{file: "journeys_beta.go", journeys: []Journey{{ID: c.secondID}}},
			})
			if len(got) != 1 || got[0] != c.wantError {
				t.Errorf("collisions = %q, want exactly [%q]", got, c.wantError)
			}
		})
	}
}

func TestJourneyIDsAreUniqueAcrossSourceFiles(t *testing.T) {
	for _, message := range t1JourneyIDCollisions(t1JourneySources()) {
		t.Error(message)
	}
}

func TestJourneySourcesCoverTheWholeCorpus(t *testing.T) {
	difference := map[string]int{}
	for _, source := range t1JourneySources() {
		for _, journey := range source.journeys {
			difference[journey.ID]++
		}
	}
	for _, journey := range Journeys() {
		difference[journey.ID]--
	}
	var disagreeing []string
	for id, delta := range difference {
		if delta != 0 {
			disagreeing = append(disagreeing, fmt.Sprintf("%s (%+d)", id, delta))
		}
	}
	sort.Strings(disagreeing)
	if len(disagreeing) > 0 {
		t.Errorf("the source map and Journeys() disagree (source map count minus corpus count): %s; register every journeys_*.go file in t1JourneySources so the collision check covers it",
			strings.Join(disagreeing, ", "))
	}
}

// t1RetiredPhrases name delivery surfaces the corpus no longer exercises.
var t1RetiredPhrases = []string{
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

// t1RetiredVerbs are review verbs no journey may require.
var t1RetiredVerbs = map[string]bool{
	"review finalize":                 true,
	"review capture-evidence":         true,
	"review retry-final-verification": true,
}

// t1AllScopedJourneys is the core corpus plus every registered axis.
func t1AllScopedJourneys() []Journey {
	all := append([]Journey{}, Journeys()...)
	for _, axis := range Axes() {
		all = append(all, axis.Journeys()...)
	}
	return all
}

// These checks guard future additions: the contract tests pin today's
// declarations exactly but do not state these rules.
func TestRetiredSurfacesStayOutOfTheCorpus(t *testing.T) {
	const exempt = "j85-review-parse-refusals-are-preflight"
	for _, journey := range t1AllScopedJourneys() {
		if journey.ID != exempt {
			texts := []string{journey.Title}
			for _, step := range journey.Steps {
				texts = append(texts, step.Name)
			}
			for _, text := range texts {
				lowered := strings.ToLower(text)
				for _, phrase := range t1RetiredPhrases {
					if strings.Contains(lowered, phrase) {
						t.Errorf("%s: %q names the retired surface %q", journey.ID, text, phrase)
					}
				}
			}
		}
		for _, step := range journey.Steps {
			if step.Requires == nil || len(step.Requires.Verb) == 0 {
				continue
			}
			verb := strings.Join(step.Requires.Verb, " ")
			if t1RetiredVerbs[verb] {
				t.Errorf("%s: step %q requires the retired verb %q", journey.ID, step.Name, verb)
			}
			if strings.HasPrefix(step.Requires.Verb[0], "sdd-") {
				t.Errorf("%s: step %q requires the retired sdd verb %q", journey.ID, step.Name, verb)
			}
		}
	}
}
