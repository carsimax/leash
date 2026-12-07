package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	rt "github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// End-to-end coverage of how STATUS offers (or truthfully refuses) a
// correction request for a correction_required lineage.

func TestNegotiatedCorrectionPlanningExposesProviderOwnedFindings(t *testing.T) {
	reviewEnabledHome(t)

	cases := []struct {
		name       string
		path       string
		content    string
		forecast   int
		wantRisk   rt.RiskLevel
		wantKind   string
		wantReason string
		wantBudget int
		lenses     int
	}{
		{
			name:       "medium risk before correction forecast",
			path:       "candidate.go",
			content:    "package candidate\n\nfunc value() int { return 1 }\n",
			wantRisk:   rt.RiskMedium,
			wantKind:   reviewNextTransitionCollect,
			wantReason: "correction_plan_required",
			lenses:     1,
		},
		{
			name:       "high risk after accepted correction forecast",
			path:       "service-token.ts",
			content:    strings.Repeat("export const candidate = 1;\n", 400),
			forecast:   120,
			wantRisk:   rt.RiskHigh,
			wantKind:   reviewNextTransitionStop,
			wantReason: "corrected_candidate_unavailable",
			wantBudget: 200,
			lenses:     4,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := initReviewCLIRepo(t)
			writeReviewStartCandidate(t, repo, tc.path, tc.content, 0o644)
			started := runNegotiatedReviewStart(t, repo, "correction-findings-"+strings.ReplaceAll(tc.name, " ", "-"))
			if started.RiskLevel != tc.wantRisk || len(started.SelectedLenses) != tc.lenses {
				t.Fatalf("review routing = risk %s lenses %v, want risk %s with %d lenses",
					started.RiskLevel, started.SelectedLenses, tc.wantRisk, tc.lenses)
			}

			if err := captureReviewCLIResultFiles(t, repo, started.LineageID, k17WriteSevereResultFiles(t, started.SelectedLenses, tc.path)); err != nil {
				t.Fatal(err)
			}
			corroborateRefuterClaimsForTest(t, repo, started.LineageID)
			if tc.forecast > 0 {
				captureCorrectionPlanFromCurrentStatus(t, repo, started.LineageID, tc.forecast)
			}

			store, record := k17LoadAuthority(t, repo, started.LineageID)
			state := record.State
			if tc.wantBudget != 0 && state.CorrectionBudget != tc.wantBudget {
				t.Fatalf("correction budget = %d, want %d", state.CorrectionBudget, tc.wantBudget)
			}
			before, err := os.ReadFile(store.StatePath())
			if err != nil {
				t.Fatal(err)
			}

			args := []string{"status", "--cwd", repo, "--contract", ReviewIntegrationContractV2, "--next-transition", "--lineage", started.LineageID}
			first, err := k17RunReview(args...)
			if err != nil {
				t.Fatalf("first STATUS: %v\n%s", err, first)
			}
			restarted, err := k17RunReview(args...)
			if err != nil {
				t.Fatalf("restarted STATUS: %v\n%s", err, restarted)
			}
			var status ReviewTargetStatusResult
			decodeStrictReviewJSON(t, first, &status)
			if err := status.Validate(); err != nil {
				t.Fatalf("STATUS failed validation: %v", err)
			}

			transition := status.NextTransition
			if transition == nil || transition.Kind != tc.wantKind || transition.ReasonCode != tc.wantReason || transition.CorrectionRequest == nil {
				t.Fatalf("correction transition = %+v", transition)
			}

			request := transition.CorrectionRequest
			view, err := state.CompactReviewView()
			if err != nil {
				t.Fatal(err)
			}
			fixID := state.FixFindingIDs[0]
			classification := view.Classifications[fixID]
			bound := request.LineageID == state.LineageID &&
				request.ExpectedRevision == state.CapturePhaseRevision &&
				request.TargetIdentity == state.CurrentSnapshot.Identity &&
				request.CorrectionBudget == state.CorrectionBudget &&
				reflect.DeepEqual(request.FixFindingIDs, state.FixFindingIDs) &&
				len(request.Findings) == 1
			if bound {
				finding := request.Findings[0]
				bound = finding.ID == fixID &&
					finding.Location == tc.path+":1" &&
					finding.Claim == "candidate exposes the wrong behavior" &&
					finding.Evidence == classification.Proof &&
					finding.EvidenceClass == classification.Class &&
					finding.CausalDisposition == classification.Causality &&
					rt.ValidateCorrectionPlanRequest(*request) == nil
			}
			if !bound {
				t.Fatalf("correction request = %+v, authority = %+v", request, state)
			}

			tampered := *request
			tampered.Findings = slices.Clone(request.Findings)
			tampered.Findings[0].Claim = "different claim"
			if rt.ValidateCorrectionPlanRequest(tampered) == nil {
				t.Fatal("content-bound correction request accepted a changed finding")
			}

			if !bytes.Equal(first, restarted) {
				t.Fatalf("restarted correction request changed:\nfirst:\n%s\nrestarted:\n%s", first, restarted)
			}

			marshalled, err := json.Marshal(transition)
			if err != nil {
				t.Fatal(err)
			}
			validateAgainstPublishedNextTransitionSchemaV5(t, marshalled)

			after, err := os.ReadFile(store.StatePath())
			if err != nil || !bytes.Equal(after, before) || len(state.CorrectionAttempts) != 0 || state.CumulativeCorrectionLines != 0 {
				t.Fatalf("read-only correction request consumed authority or budget: err=%v changed=%v attempts=%d lines=%d",
					err, !bytes.Equal(after, before), len(state.CorrectionAttempts), state.CumulativeCorrectionLines)
			}
		})
	}
}

func TestNegotiatedStatusRoutesCorrectionRequiredDriftCorrectly(t *testing.T) {
	reviewEnabledHome(t)

	t.Run("drift outside the frozen manifest routes to recovery", func(t *testing.T) {
		repo := initReviewCLIRepo(t)
		k17WriteRepoFile(t, repo, "unrelated.go", "package unrelated\n\nfunc Value() int { return 1 }\n")
		runReviewCLIGit(t, repo, "add", "unrelated.go")
		runReviewCLIGit(t, repo, "commit", "-qm", "add unrelated tracked file")
		lineage := closeReviewLineageIntoCorrectionRequired(t, repo, "drift-outside-manifest")

		k17WriteRepoFile(t, repo, "unrelated.go", "package unrelated\n\nfunc Value() int { return 2 }\n")
		status := negotiatedReviewStatusForLineage(t, repo, lineage)
		next := status.NextTransition
		recovers := status.Action == rt.TargetStatusActionRecover &&
			status.ActionDisposition == rt.RecoveryScopeChanged &&
			status.Authority != nil && status.Authority.LineageID == lineage &&
			next != nil && next.Kind == reviewNextTransitionExecute &&
			next.Execute != nil && next.Execute.Operation == "review.recover"
		if !recovers {
			t.Fatalf("out-of-manifest drift status = action %s disposition %s authority %+v transition %+v",
				status.Action, status.ActionDisposition, status.Authority, next)
		}
	})

	t.Run("drift inside the frozen manifest still offers the correction plan", func(t *testing.T) {
		repo := initReviewCLIRepo(t)
		lineage := closeReviewLineageIntoCorrectionRequired(t, repo, "drift-inside-manifest")

		k17WriteRepoFile(t, repo, "candidate.go", "package candidate\n\nfunc value() int { return 3 }\n")
		status := negotiatedReviewStatusForLineage(t, repo, lineage)
		next := status.NextTransition
		offers := status.Authority != nil && status.Authority.LineageID == lineage &&
			next != nil && next.Kind == reviewNextTransitionCollect &&
			next.ReasonCode == "correction_plan_required" && next.CorrectionRequest != nil
		if !offers {
			t.Fatalf("in-manifest drift status = authority %+v transition %+v", status.Authority, next)
		}
	})
}

// k17ContinuationMutations are the ways the v9 schema must refuse to read a
// manual-release continuation, in subtest order. "absent" is the one
// accepted shape: a stop may carry no continuation at all.
var k17ContinuationMutations = []struct {
	name  string
	apply func(transition, continuation map[string]any)
}{
	{"absent", func(transition, _ map[string]any) { delete(transition, "continuation") }},
	{"wrong reason", func(transition, _ map[string]any) { transition["reason_code"] = "manual_intervention_required" }},
	{"non-stop", func(transition, _ map[string]any) { transition["kind"] = "execute" }},
	{"extra", func(_, continuation map[string]any) { continuation["stale_assets"] = []any{} }},
	{"wrong operation", func(_, continuation map[string]any) { continuation["operation"] = "sync" }},
	{"missing detail", func(_, continuation map[string]any) { delete(continuation, "detail") }},
	{"blank detail", func(_, continuation map[string]any) { continuation["detail"] = "  " }},
	{"multiline", func(_, continuation map[string]any) {
		continuation["command"] = continuation["command"].(string) + "\n"
	}},
	{"authorization", func(_, continuation map[string]any) {
		continuation["command"] = continuation["command"].(string) + " --maintainer-authorization invented"
	}},
}

func TestStatusReportsUnbuildableCorrectionRequestTruthfully(t *testing.T) {
	reviewEnabledHome(t)
	ctx := context.Background()
	repo := initReviewCLIRepo(t)

	// A mode-only change plus a golden-only change: the candidate counts zero
	// changed lines, so its correction budget is zero.
	writeReviewStartCandidate(t, repo, "candidate.go", "package candidate\n\nfunc value() int { return 1 }\n", 0o644)
	writeReviewStartCandidate(t, repo, "testdata/golden/output.golden", "before\n", 0o644)
	runReviewCLIGit(t, repo, "commit", "-qm", "add candidate")
	if err := os.Chmod(filepath.Join(repo, "candidate.go"), 0o755); err != nil {
		t.Fatal(err)
	}
	k17WriteRepoFile(t, repo, "testdata/golden/output.golden", "after\n")

	started := runNegotiatedReviewStart(t, repo, "correction-request-unavailable")
	golden := k17SevereFinding("testdata/golden/output.golden:1", "candidate records the wrong output")
	if err := captureReviewCLIResultFiles(t, repo, started.LineageID, k17WriteResultFiles(t, started.SelectedLenses, golden)); err != nil {
		t.Fatal(err)
	}
	corroborateRefuterClaimsForTest(t, repo, started.LineageID)

	store, before := k17LoadAuthority(t, repo, started.LineageID)
	if before.State.State != rt.StateCorrectionRequired || before.State.CorrectionBudget != 0 || before.State.Validate() != nil {
		t.Fatalf("fixture authority = state %s budget %d validation %v, want valid correction_required with a zero budget",
			before.State.State, before.State.CorrectionBudget, before.State.Validate())
	}
	if _, err := rt.BuildCorrectionPlanRequest(before.State, before.State.CapturePhaseRevision); !errors.Is(err, rt.ErrCorrectionPlanRequestUnbuildable) {
		t.Fatalf("fixture builder error = %v, want ErrCorrectionPlanRequestUnbuildable", err)
	}

	status := negotiatedReviewStatusForLineage(t, repo, started.LineageID)
	payload, err := json.Marshal(status)
	if err != nil {
		t.Fatal(err)
	}

	t.Run("v9 whole envelope", func(t *testing.T) {
		schema := compileWholeNativeStatusSchema(t, "status-v9.schema.json")
		validatePublishedReviewSchema(t, schema, payload)

		for _, reason := range []string{"correction_request_unavailable", reviewCorrectionContextBudgetCode} {
			for _, mutation := range k17ContinuationMutations {
				t.Run(reason+"/"+mutation.name, func(t *testing.T) {
					var doc map[string]any
					if err := json.Unmarshal(payload, &doc); err != nil {
						t.Fatal(err)
					}
					transition := doc["next_transition"].(map[string]any)
					transition["reason_code"] = reason
					continuation, ok := transition["continuation"].(map[string]any)
					if !ok {
						t.Fatalf("payload carries no continuation: %s", payload)
					}
					mutation.apply(transition, continuation)

					err := schema.Validate(doc)
					if mutation.name == "absent" {
						if err != nil {
							t.Fatal(err)
						}
						return
					}
					if err == nil {
						t.Fatal("invalid continuation accepted")
					}
				})
			}
		}
	})

	next := status.NextTransition
	if next == nil || next.Kind != reviewNextTransitionStop || next.ReasonCode != "correction_request_unavailable" {
		t.Fatalf("next_transition = %+v, want correction_request_unavailable stop", next)
	}

	eligibility, err := rt.InspectCompactPristineAbandonment(ctx, repo, started.LineageID)
	if err != nil || !eligibility.Eligible {
		t.Fatalf("pristine abandonment eligibility = %+v, %v; want eligible", eligibility, err)
	}

	continuation := next.Continuation
	if continuation == nil || continuation.Operation != "abandon" || !strings.Contains(continuation.Detail, "--maintainer-authorization") {
		t.Fatalf("eligible stop must offer authorization-aware manual release, got %+v", continuation)
	}

	forecast := status.Forecast
	if forecast == nil || forecast.Horizon != ForecastHorizonTerminal || len(forecast.Steps) != 1 ||
		forecast.Steps[0].ReasonCode != "correction_request_unavailable" || status.ValidationRequest != nil {
		t.Fatalf("forecast = %+v, validation request = %+v; want one terminal correction_request_unavailable step", forecast, status.ValidationRequest)
	}

	if status.Repair.Status != rt.AuthorityRepairUnsupported || status.Repair.Candidate != nil || status.Disposition != nil {
		t.Fatalf("repair = %+v, disposition = %+v; want unsupported repair without candidate or disposition", status.Repair, status.Disposition)
	}

	after, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if after.Revision != before.Revision {
		t.Fatalf("read-only STATUS moved the authority from %s to %s", before.Revision, after.Revision)
	}
}
