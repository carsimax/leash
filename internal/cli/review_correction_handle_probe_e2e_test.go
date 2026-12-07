package cli

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	rt "github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// TestCorrectionPhaseRepositoryContextStaysExecutable probes, for a bounded
// number of hops, that once a correction moves the authority revision every
// STATUS publishes a repository context bound to the corrected target, and
// that running the tokens STATUS issues never reports "binding is invalid".
// The host process deliberately sits in an unrelated repository and STATUS
// is asked from an empty nested directory of the reviewed one.
func TestCorrectionPhaseRepositoryContextStaysExecutable(t *testing.T) {
	reviewEnabledHome(t)
	sessionRoot := initReviewCLIRepo(t)
	repo := initReviewCLIRepo(t)
	nested := filepath.Join(repo, "nested", "requested")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(sessionRoot)

	k17WriteRepoFile(t, repo, "alpha.go", "package candidate\n\nfunc Alpha() int { return 1 }\n")
	k17WriteRepoFile(t, repo, "beta.go", "package candidate\n\nfunc Beta() int { return 2 }\n")
	if err := os.Chmod(filepath.Join(repo, "alpha.go"), 0o755); err != nil {
		t.Fatal(err)
	}
	runReviewCLIGit(t, repo, "add", "alpha.go", "beta.go")

	snapshot, err := rt.SnapshotBuilder{Repo: repo}.Build(context.Background(), rt.Target{
		Kind:              rt.TargetCurrentChanges,
		Projection:        rt.ProjectionStaged,
		IntendedUntracked: []string{},
	})
	if err != nil {
		t.Fatal(err)
	}
	out, err := k17RunReview("start", "--contract", ReviewIntegrationContractV2, "--cwd", nested,
		"--lineage", "probe-2541", "--projection", "staged", "--target", snapshot.Identity)
	if err != nil {
		t.Fatalf("start: %v\n%s", err, out)
	}
	started := decodeNegotiatedReviewStart(t, out)

	finding := k17SevereFinding("alpha.go:1", "candidate exposes the wrong behavior")
	finding.EvidenceClass, finding.CausalDisposition = "deterministic", "introduced"
	if err := captureReviewCLIResultFiles(t, repo, started.LineageID, k17WriteResultFiles(t, started.SelectedLenses, finding)); err != nil {
		t.Fatalf("capture results: %v", err)
	}
	captureCorrectionPlanFromCurrentStatus(t, nested, started.LineageID, 2)

	kind, reason, _, _ := reviewNegotiatedTransition(t, nested, "--lineage", started.LineageID, "--projection", "staged")
	t.Logf("pre-correction transition: %s/%s", kind, reason)

	k17WriteRepoFile(t, repo, "alpha.go", "package candidate\n\nfunc Alpha() int { return 10 }\n")
	runReviewCLIGit(t, repo, "add", "alpha.go")

	statusArgs := []string{"status", "--cwd", nested, "--contract", ReviewIntegrationContractV2, "--agent", "claude-code",
		"--next-transition", "--lineage", started.LineageID, "--projection", "staged"}
	for hop := 1; hop <= 8; hop++ {
		out, err := k17RunReview(statusArgs...)
		if err != nil {
			t.Fatalf("status hop %d: %v", hop, err)
		}
		var parsed ReviewTargetStatusResult
		decodeStrictReviewJSON(t, out, &parsed)

		if parsed.RepositoryContext == nil || parsed.ValidationRequest == nil ||
			parsed.RepositoryContext.TargetIdentity != parsed.ValidationRequest.CorrectionTargetIdentity {
			t.Fatalf("hop %d: correction STATUS context target = %+v, validation request = %+v", hop, parsed.RepositoryContext, parsed.ValidationRequest)
		}

		// The envelope must refuse a context pinned to any other target. Each
		// probe works on its own copy of the context.
		withContextTarget := func(target string) ReviewTargetStatusResult {
			probe := parsed
			reference := *parsed.RepositoryContext
			reference.TargetIdentity = target
			probe.RepositoryContext = &reference
			return probe
		}
		if withContextTarget(reviewAuthorityTargetIdentity(parsed)).Validate() == nil {
			t.Fatalf("hop %d: STATUS accepted pre-correction repository context target", hop)
		}
		if withContextTarget("sha256:"+strings.Repeat("f", 64)).Validate() == nil {
			t.Fatalf("hop %d: STATUS accepted unrelated repository context target", hop)
		}

		transition := parsed.NextTransition
		if transition == nil {
			t.Fatalf("hop %d: no transition", hop)
		}

		if transition.Kind == "collect" && transition.ReasonCode == "targeted_validation_required" {
			if transition.Collect == nil || len(transition.Collect.Inputs) == 0 {
				t.Fatalf("hop %d: targeted validation collect has no inputs", hop)
			}
			inspect := []string{"inspect-candidate"}
			for _, argument := range transition.Collect.Inputs[0].Arguments {
				token := argument.Token
				if token == "" {
					token = "--" + argument.Name + "=" + argument.Value
				}
				inspect = append(inspect, token)
			}
			inspect = append(inspect, "--operation", "name-status")
			out, err := k17RunReview(inspect...)
			if strings.Contains(string(out), "binding is invalid") || strings.Contains(fmt.Sprint(err), "binding is invalid") {
				t.Fatalf("REPRODUCED at hop %d: inspect-candidate rejected the correction binding: %v\n%s", hop, err, out)
			}
			t.Logf("hop %d: inspect-candidate finished (err=%v)", hop, err)
			return
		}
		if transition.Kind != "execute" {
			t.Logf("hop %d: probe ends at %s/%s", hop, transition.Kind, transition.ReasonCode)
			return
		}

		run := []string{strings.TrimPrefix(transition.Execute.Operation, "review.")}
		for _, argument := range transition.Execute.Arguments {
			run = append(run, argument.Token)
		}
		out, err = k17RunReview(run...)
		if err != nil || strings.Contains(string(out), "binding is invalid") {
			if strings.Contains(string(out)+fmt.Sprint(err), "binding is invalid") {
				t.Fatalf("REPRODUCED: exact transition rejected its own repository-context binding at hop %d: %v\n%s", hop, err, out)
			}
			t.Logf("hop %d: %s stopped the probe: %v", hop, run[0], err)
			return
		}
	}
}
