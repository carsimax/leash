package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

const (
	k19DispositionActor  = "maintainer@example.com"
	k19DispositionReason = "quarantine content-mismatched leaf"
)

func k19SHA(c string) string { return "sha256:" + strings.Repeat(c, 64) }

// k19RepairPreflight runs `repair --preflight` and strictly decodes it,
// validating the result when validate is set.
func k19RepairPreflight(t *testing.T, repo string, validate bool) (ReviewRepairResult, []byte) {
	t.Helper()
	var out bytes.Buffer
	if err := RunReview([]string{"repair", "--preflight", "--cwd", repo}, &out); err != nil {
		t.Fatalf("repair preflight: %v\n%s", err, out.String())
	}
	var result ReviewRepairResult
	decodeStrictReviewJSON(t, out.Bytes(), &result)
	if validate {
		if err := result.Validate(); err != nil {
			t.Fatalf("repair preflight does not validate: %v\n%s", err, out.String())
		}
	}
	return result, out.Bytes()
}

func k19SeedLeafPair(t *testing.T, repo, prefix string) {
	t.Helper()
	writeInspectCLIRecoveryPair(t, repo, prefix, false, k19ForgedDispositionAuthorization)
}

func k19DerivePlan(t *testing.T, repo string) (reviewtransaction.AuthorityDispositionPlan, string) {
	t.Helper()
	plan, err := reviewtransaction.DeriveAuthorityDispositionPlanAtRepo(context.Background(), repo, k19DispositionActor, k19DispositionReason)
	if err != nil {
		t.Fatalf("derive disposition plan: %v", err)
	}
	return plan, authorityDispositionAuthorization(plan)
}

func k19DispositionExecuteArgs(repo, digest, inventory, authorization string) []string {
	return []string{
		"repair", "--cwd", repo,
		"--plan-digest", digest,
		"--inventory-revision", inventory,
		"--actor", k19DispositionActor,
		"--reason", k19DispositionReason,
		"--authorization", authorization,
	}
}

func TestReviewRepairHelpRecommendsGenericClassifiedFlow(t *testing.T) {
	var out bytes.Buffer
	if err := RunReview([]string{"repair", "--help"}, &out); err != nil {
		t.Fatal(err)
	}
	help := out.String()
	for _, want := range []string{"--preflight", "provider-owned", "leaf authority disposition plan"} {
		if !strings.Contains(help, want) {
			t.Fatalf("generic repair help missing %q: %s", want, help)
		}
	}
	if strings.Contains(help, "repair-legacy-alias") {
		t.Fatalf("generic repair help still advertises the retired repair-legacy-alias verb: %s", help)
	}
}

func TestReviewRepairPreflightBlocksHistoricalPlanForAdditionalAuthorityDiagnostic(t *testing.T) {
	for _, row := range []struct {
		name, problem string
		prepare       func(t *testing.T, path string)
		unchanged     func(path string) bool
	}{
		{
			name:    "malformed",
			problem: "malformed_compact_state",
			prepare: func(t *testing.T, path string) {
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte("{\n"), 0o644); err != nil {
					t.Fatal(err)
				}
			},
			unchanged: func(path string) bool {
				payload, err := os.ReadFile(path)
				return err == nil && string(payload) == "{\n"
			},
		},
		{
			name:    "missing",
			problem: "missing_compact_state",
			prepare: func(t *testing.T, path string) {
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}
			},
			unchanged: func(path string) bool {
				_, err := os.Stat(path)
				return errors.Is(err, os.ErrNotExist)
			},
		},
		{
			name:    "unreadable",
			problem: "unreadable_compact_state",
			prepare: func(t *testing.T, path string) {
				if err := os.MkdirAll(path, 0o755); err != nil {
					t.Fatal(err)
				}
			},
			unchanged: func(path string) bool {
				info, err := os.Stat(path)
				return err == nil && info.IsDir()
			},
		},
	} {
		t.Run(row.name, func(t *testing.T) {
			repo, _, store, record := newArtifactReview(t, true)
			historical := record.State.LineageID
			fixture := retireCompactAuthorityForReviewRepairTest(t, store, record)
			lineageDir := filepath.Dir(store.StatePath())
			sibling := filepath.Join(filepath.Dir(lineageDir), "z-unrelated", "review-state.json")
			row.prepare(t, sibling)

			var inspected bytes.Buffer
			if err := RunReviewInspectAuthority([]string{"--cwd", repo}, &inspected); err != nil {
				t.Fatal(err)
			}
			var inspection ReviewInspectAuthorityResult
			decodeStrictReviewJSON(t, inspected.Bytes(), &inspection)
			want := []reviewtransaction.CompactRecoveryEntryDiagnostic{
				{LineageID: historical, Problem: "outdated_compact_state"},
				{LineageID: "z-unrelated", Problem: row.problem},
			}
			if !reflect.DeepEqual(inspection.EntryDiagnostics, want) {
				t.Fatalf("inspection diagnostics = %+v, want %+v", inspection.EntryDiagnostics, want)
			}

			result, payload := k19RepairPreflight(t, repo, true)
			if result.DispositionProviderInputs != nil || len(result.DispositionSelectors) != 0 || result.ProviderInputs != nil ||
				len(result.RequiredInputs) != 0 || result.DispositionExecution != nil {
				t.Fatalf("additional %s diagnostic published a repair plan or mutation: %s", row.problem, payload)
			}
			current, err := os.ReadFile(store.StatePath())
			if err != nil || !bytes.Equal(current, fixture) {
				t.Fatalf("historical authority changed after read-only preflight: %v\n%s", err, current)
			}
			if !row.unchanged(sibling) {
				t.Fatalf("%s authority state changed after preflight: %s", row.name, sibling)
			}
		})
	}
}

func TestReviewRepairPreflightSurfacesAuthorityDispositionPlanForEligibleLeaf(t *testing.T) {
	repo := initReviewCLIRepo(t)
	k19SeedLeafPair(t, repo, "leaf-disposition")

	_, first := k19RepairPreflight(t, repo, false)
	_, second := k19RepairPreflight(t, repo, false)
	if !bytes.Equal(first, second) {
		t.Fatalf("disposition preflight changed between reads:\n%s\n%s", first, second)
	}
	var result ReviewRepairResult
	decodeStrictReviewJSON(t, first, &result)
	if err := result.Validate(); err != nil {
		t.Fatal(err)
	}
	inputs := result.DispositionProviderInputs
	if result.Mode != ReviewRepairModePreflight || result.Assessment.Status != reviewtransaction.AuthorityRepairUnsupported ||
		inputs == nil || !validReviewCapabilitySHA256(inputs.PlanDigest) || !validReviewCapabilitySHA256(inputs.AuthorityInventoryRevision) {
		t.Fatalf("disposition preflight = %s", first)
	}
	if bytes.Contains(first, []byte(repo)) || bytes.Contains(first, []byte("leaf-disposition-successor")) {
		t.Fatalf("disposition preflight leaked path or lineage identity: %s", first)
	}
}

func TestReviewRepairPreflightOmitsAuthorityDispositionPlanForMultiNodeShape(t *testing.T) {
	repo := initReviewCLIRepo(t)
	k19SeedLeafPair(t, repo, "leaf-alpha")
	k19SeedLeafPair(t, repo, "leaf-bravo")

	result, payload := k19RepairPreflight(t, repo, true)
	if result.DispositionProviderInputs != nil || len(result.DispositionSelectors) != 2 {
		t.Fatalf("multi-edge preflight = %s, want two exact selectors", payload)
	}
	digest := result.DispositionSelectors[0].PredecessorExpectedRevision

	for _, row := range []struct {
		name   string
		mutate func(*ReviewRepairResult)
	}{
		{"stopped assessment", func(r *ReviewRepairResult) { r.Assessment.Status = reviewtransaction.AuthorityRepairAmbiguous }},
		{"provider inputs", func(r *ReviewRepairResult) {
			r.DispositionProviderInputs = &ReviewRepairDispositionProviderInputs{PlanDigest: digest, AuthorityInventoryRevision: digest}
		}},
		{"malformed lineage", func(r *ReviewRepairResult) { r.DispositionSelectors[0].PredecessorLineageID = "alpha--invalid" }},
		{"missing revision", func(r *ReviewRepairResult) { r.DispositionSelectors[0].SuccessorExpectedRevision = "" }},
		{"duplicate edge", func(r *ReviewRepairResult) {
			r.DispositionSelectors = append(r.DispositionSelectors, r.DispositionSelectors[0])
		}},
		{"inconsistent revision", func(r *ReviewRepairResult) {
			r.DispositionSelectors[1].PredecessorLineageID = r.DispositionSelectors[0].SuccessorLineageID
			r.DispositionSelectors[1].PredecessorExpectedRevision = k19SHA("b")
		}},
		{"unordered edges", func(r *ReviewRepairResult) {
			r.DispositionSelectors[0], r.DispositionSelectors[1] = r.DispositionSelectors[1], r.DispositionSelectors[0]
		}},
		{"execute mode", func(r *ReviewRepairResult) { r.Mode = ReviewRepairModeExecute }},
	} {
		t.Run(row.name, func(t *testing.T) {
			variant := result
			variant.DispositionSelectors = slices.Clone(result.DispositionSelectors)
			row.mutate(&variant)
			if variant.Validate() == nil {
				t.Fatal("invalid disposition selectors accepted")
			}
		})
	}
}

func TestReviewRepairPreflightRejectsAuthorityDispositionExecutionInputs(t *testing.T) {
	repo := initReviewCLIRepo(t)
	var out bytes.Buffer
	if err := RunReview([]string{"repair", "--preflight", "--cwd", repo, "--plan-digest", k19SHA("a")}, &out); err == nil {
		t.Fatalf("preflight accepted a disposition execution input: %s", out.String())
	}
}

func TestReviewRepairDispositionExecutionRequiresAllFlagsBeforeLockAcquisition(t *testing.T) {
	repo := initReviewCLIRepo(t)
	k19SeedLeafPair(t, repo, "leaf-missing-flags")
	preflight, payload := k19RepairPreflight(t, repo, false)
	if preflight.DispositionProviderInputs == nil {
		t.Fatalf("preflight surfaced no disposition plan: %s", payload)
	}

	flags := [][2]string{
		{"--plan-digest", preflight.DispositionProviderInputs.PlanDigest},
		{"--inventory-revision", preflight.DispositionProviderInputs.AuthorityInventoryRevision},
		{"--actor", k19DispositionActor},
		{"--reason", k19DispositionReason},
		{"--authorization", "placeholder-authorization"},
	}
	for skip, omitted := range flags {
		args := []string{"repair", "--cwd", repo}
		for i, pair := range flags {
			if i != skip {
				args = append(args, pair[0], pair[1])
			}
		}
		var out bytes.Buffer
		err := RunReview(args, &out)
		if err == nil {
			t.Fatalf("disposition execution proceeded without %s: %s", omitted[0], out.String())
		}
		if strings.Contains(out.String(), repo) {
			t.Fatalf("missing-flag disposition refusal leaked repo path: %s", out.String())
		}
	}
}

func TestReviewRepairDispositionExecutionQuarantinesEligibleLeaf(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	k19SeedLeafPair(t, repo, "leaf-execute")
	successor := filepath.Join(reviewCLIAuthorityRoot(t, repo), "v2", "leaf-execute-successor")
	if _, err := os.Stat(successor); err != nil {
		t.Fatal(err)
	}
	plan, authorization := k19DerivePlan(t, repo)

	var out bytes.Buffer
	if err := RunReview(k19DispositionExecuteArgs(repo, plan.PlanDigest, plan.AuthorityInventoryRevision, authorization), &out); err != nil {
		t.Fatalf("disposition execution refused an eligible leaf: %v\n%s", err, out.String())
	}
	var result ReviewRepairResult
	decodeStrictReviewJSON(t, out.Bytes(), &result)
	if err := result.Validate(); err != nil {
		t.Fatal(err)
	}
	execution := result.DispositionExecution
	if result.Mode != ReviewRepairModeExecute || execution == nil || execution.Status != "committed" ||
		execution.LineageID != "leaf-execute-successor" || execution.PlanDigest != plan.PlanDigest ||
		execution.AuthorityInventoryRevision != plan.AuthorityInventoryRevision {
		t.Fatalf("disposition execution = %s", out.String())
	}
	if strings.Contains(out.String(), repo) || strings.Contains(out.String(), authorization) {
		t.Fatalf("disposition execution leaked path or authorization: %s", out.String())
	}
	if _, err := os.Stat(successor); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("disposition execution left the source entry: %v", err)
	}
	// Replaying the same plan bytes is covered where the engine lives:
	// TestAuthorityDispositionExecuteReplayConvergesWithoutDoubleMove in
	// internal/reviewtransaction. Here only the CLI round trip is pinned.
	followOn, payload := k19RepairPreflight(t, repo, true)
	if followOn.DispositionProviderInputs != nil {
		t.Fatalf("follow-on preflight still surfaced a plan for an already-quarantined leaf: %s", payload)
	}
}

func TestReviewRepairDispositionExecutionDigestMismatchRefusesWithoutDefectReport(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	k19SeedLeafPair(t, repo, "leaf-digest-mismatch")
	plan, authorization := k19DerivePlan(t, repo)

	var out bytes.Buffer
	err := RunReview(k19DispositionExecuteArgs(repo, k19SHA("a"), plan.AuthorityInventoryRevision, authorization), &out)
	if err == nil {
		t.Fatal("digest-mismatched disposition execution was admitted")
	}
	if !errors.Is(err, reviewtransaction.ErrConcurrentUpdate) {
		t.Fatalf("digest-mismatch execution error = %v, want it to wrap ErrConcurrentUpdate", err)
	}
	if !strings.Contains(err.Error(), "does not match the current provider-derived plan") {
		t.Fatalf("digest-mismatch execution error dropped its real cause: %v", err)
	}
	for _, word := range []string{"defect report", "tool-internal fault", "operation_outcome_unknown"} {
		if strings.Contains(err.Error(), word) {
			t.Fatalf("by-design digest-mismatch refusal was misclassified as an unexpected tool fault (%s present): %v", word, err)
		}
	}
}

func TestReviewRepairDispositionExecutionAcceptsPreflightPublishedDigest(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	k19SeedLeafPair(t, repo, "leaf-preflight-digest")
	preflight, payload := k19RepairPreflight(t, repo, false)
	published := preflight.DispositionProviderInputs
	if published == nil {
		t.Fatalf("preflight surfaced no disposition plan: %s", payload)
	}
	plan, authorization := k19DerivePlan(t, repo)
	if plan.PlanDigest != published.PlanDigest {
		t.Fatalf("execution-time digest %s does not match preflight-published digest %s — actor/reason leaked into plan identity", plan.PlanDigest, published.PlanDigest)
	}

	var out bytes.Buffer
	if err := RunReview(k19DispositionExecuteArgs(repo, published.PlanDigest, published.AuthorityInventoryRevision, authorization), &out); err != nil {
		t.Fatalf("disposition execution refused the exact preflight-published plan_digest/inventory_revision: %v\n%s", err, out.String())
	}
	var result ReviewRepairResult
	decodeStrictReviewJSON(t, out.Bytes(), &result)
	if err := result.Validate(); err != nil {
		t.Fatal(err)
	}
	if result.Mode != ReviewRepairModeExecute || result.DispositionExecution == nil ||
		result.DispositionExecution.Status != "committed" || result.DispositionExecution.PlanDigest != published.PlanDigest {
		t.Fatalf("disposition execution = %s", out.String())
	}
}

func TestReviewRepairPreflightNamesAWayForwardWhenTheStoreExceedsTheBound(t *testing.T) {
	repo := initReviewCLIRepo(t)
	base := filepath.Join(repo, ".git", "lsh", "review-transactions", "v2")
	for i := range 512 {
		if err := os.MkdirAll(filepath.Join(base, fmt.Sprintf("oversized-store-lineage-%04d", i)), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	var out bytes.Buffer
	if err := RunReview([]string{"repair", "--preflight", "--cwd", repo}, &out); err != nil {
		t.Fatalf("repair preflight over an oversized store: %v", err)
	}
	var result ReviewRepairResult
	decodeStrictReviewJSON(t, out.Bytes(), &result)
	if err := result.Validate(); err != nil {
		t.Fatal(err)
	}
	assessment := result.Assessment
	if assessment.Status != reviewtransaction.AuthorityRepairTruncated || assessment.Candidate != nil ||
		result.ProviderInputs != nil || len(result.RequiredInputs) != 0 {
		t.Fatalf("oversized-store preflight = %s", out.String())
	}
	if result.Continuation != reviewRepairTruncatedContinuation {
		t.Fatalf("truncated preflight continuation = %q, want the named way forward %q", result.Continuation, reviewRepairTruncatedContinuation)
	}
	if !assessment.Truncated || assessment.TruncationCap != 256 || assessment.TruncationScanned != 257 {
		t.Fatalf("oversized-store preflight truncation bound = %+v", assessment)
	}
	if !strings.Contains(out.String(), "lsh review inspect-authority") {
		t.Fatalf("truncated preflight named no runnable continuation:\n%s", out.String())
	}

	var inspected bytes.Buffer
	if err := RunReviewInspectAuthority([]string{"--cwd", repo}, &inspected); err != nil {
		t.Fatalf("the continuation named by a truncated preflight does not run on the store that truncated: %v", err)
	}
	var inspection ReviewInspectAuthorityResult
	decodeStrictReviewJSON(t, inspected.Bytes(), &inspection)
	if inspection.Totals.CompactEntries != 512 || inspection.Totals.EntryDiagnostics != 512 {
		t.Fatalf("the continuation classified %d of 512 entries: %+v", inspection.Totals.CompactEntries, inspection.Totals)
	}
}

func TestReviewRepairResultRejectsAMisplacedContinuation(t *testing.T) {
	truncated := reviewtransaction.UnsupportedAuthorityRepairAssessment()
	truncated.Status = reviewtransaction.AuthorityRepairTruncated
	silent := newReviewRepairPreflightResult(truncated)
	silent.Continuation = ""
	if silent.Validate() == nil {
		t.Fatal("a truncated preflight validated with no way forward at all")
	}

	complete := newReviewRepairPreflightResult(reviewtransaction.UnsupportedAuthorityRepairAssessment())
	if complete.Continuation != "" {
		t.Fatalf("a completed classification carried a truncation continuation: %q", complete.Continuation)
	}
	complete.Continuation = reviewRepairTruncatedContinuation
	if complete.Validate() == nil {
		t.Fatal("a completed classification validated while claiming it was truncated")
	}
}

func TestReviewRepairRemovedClassifiedFlagsAreUsageErrors(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	for _, flag := range []string{"--class", "--cause", "--disposition", "--repository-binding", "--maintainer-authorization", "--expected-revision"} {
		var out bytes.Buffer
		err := RunReview([]string{"repair", "--cwd", repo, flag, "x"}, &out)
		want := "flag provided but not defined: -" + strings.TrimPrefix(flag, "--")
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("review repair %s error = %v, want an unknown-flag usage error", flag, err)
		}
	}
	var out bytes.Buffer
	err := RunReview([]string{"repair", "--cwd", repo}, &out)
	if err == nil || !strings.Contains(err.Error(), "executes only a leaf authority disposition plan") ||
		!strings.Contains(err.Error(), "lsh review repair --preflight") {
		t.Fatalf("bare repair execution error = %v", err)
	}
}
