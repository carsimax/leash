package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// An untracked, unignored workspace file is not a declaration of review
// scope (#2394), and a lineage frozen with that exclusion keeps it on every
// re-entry (#3120).

// startWithUnrelatedUntrackedCredential starts a review of a tracked edit
// while an undeclared credential-shaped file sits in the workspace.
func startWithUnrelatedUntrackedCredential(t *testing.T, lineage string) (string, ReviewIntegrationStartResult) {
	t.Helper()
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	writeReviewStartCandidate(t, repo, "tracked.txt", "reviewed candidate\n", 0o644)
	writeUndeclaredWorkspaceFile(t, repo, unrelatedCredentialPath, unrelatedCredentialContents, 0o600)
	return repo, runNegotiatedReviewStartExcludingUntracked(t, repo, lineage)
}

func TestNegotiatedStartKeepsUndeclaredUntrackedFileOutOfCandidate(t *testing.T) {
	reviewEnabledHome(t)
	_, started := startWithUnrelatedUntrackedCredential(t, "untracked-scope-excluded")
	manifest := startedChangedPathManifest(t, started)
	for _, entry := range manifest {
		if entry.Path == unrelatedCredentialPath {
			t.Fatalf("manifest includes the undeclared credential file: %#v", entry)
		}
		if entry.IntendedUntracked {
			t.Fatalf("manifest marks an entry as intended untracked: %#v", entry)
		}
	}
	if len(manifest) != 1 || manifest[0].Path != "tracked.txt" {
		t.Fatalf("manifest = %#v, want only tracked.txt", manifest)
	}
}

func TestNegotiatedStartKeepsDeclaredUntrackedFileInCandidate(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	writeReviewStartCandidate(t, repo, "tracked.txt", "reviewed candidate\n", 0o644)
	writeReviewStartCandidate(t, repo, "declared-helper.txt", "declared new file\n", 0o644)
	writeUndeclaredWorkspaceFile(t, repo, unrelatedCredentialPath, unrelatedCredentialContents, 0o600)
	runReviewCLIGit(t, repo, "add", "declared-helper.txt")

	started := runNegotiatedReviewStartExcludingUntracked(t, repo, "untracked-scope-declared")
	declared := false
	for _, entry := range startedChangedPathManifest(t, started) {
		if entry.Path == unrelatedCredentialPath {
			t.Fatalf("manifest includes the undeclared credential file: %#v", entry)
		}
		if entry.Path == "declared-helper.txt" {
			declared = true
		}
	}
	if !declared {
		t.Fatal("manifest omits the declared new file")
	}
}

func TestReviewerLensContextOmitsUndeclaredUntrackedBytes(t *testing.T) {
	reviewEnabledHome(t)
	repo, started := startWithUnrelatedUntrackedCredential(t, "untracked-scope-delivery")
	if started.RepositoryContext == nil || len(started.SelectedLenses) == 0 {
		t.Fatalf("start result lacks repository context or lenses: %#v", started)
	}
	repoContext := started.RepositoryContext
	block := lensContextBlock(t, []string{
		"--cwd", repo, "--cwd", repo,
		"--repository-context", repoContext.Handle,
		"--lineage", started.LineageID,
		"--target", repoContext.TargetIdentity,
		"--expected-revision", repoContext.Revision,
	}, started.SelectedLenses[0])
	if strings.Contains(block, unrelatedCredentialMarker) {
		t.Fatal("lens context leaks the undeclared credential bytes")
	}
	if strings.Contains(block, unrelatedCredentialPath) {
		t.Fatal("lens context names the undeclared credential file")
	}
	if _, err := os.Stat(filepath.Join(repo, unrelatedCredentialPath)); err != nil {
		t.Fatalf("credential fixture missing on disk: %v", err)
	}
}

func TestExcludedUntrackedDeclarationSurvivesReviewingReentry(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	writeReviewStartCandidate(t, repo, "candidate.go", "package candidate\n\nfunc Candidate() int { return 1 }\n", 0o644)
	writeUndeclaredWorkspaceFile(t, repo, "scratch/mockup.txt", "kept outside the candidate\n", 0o644)

	started := runNegotiatedReviewStartExcludingUntracked(t, repo, "excluded-untracked-reentry")
	if started.Action != "created" || started.State != reviewtransaction.StateReviewing {
		t.Fatalf("start = %q/%q", started.Action, started.State)
	}

	previous, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(repo); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := os.Chdir(previous); err != nil {
			t.Errorf("restore working directory: %v", err)
		}
	}()

	reenter := func(route string, args []string) {
		t.Helper()
		var output bytes.Buffer
		if err := RunReview(args, &output); err != nil {
			t.Fatalf("%s: %v\n%s", route, err, output.String())
		}
		var status ReviewTargetStatusResult
		decodeStrictReviewJSON(t, output.Bytes(), &status)
		if status.Authority == nil || status.Authority.LineageID != started.LineageID {
			t.Fatalf("%s authority = %#v", route, status.Authority)
		}
		if status.NextTransition == nil || status.NextTransition.ReasonCode != "reviewer_results_required" {
			t.Fatalf("%s next transition = %#v", route, status.NextTransition)
		}
	}
	continuation := func(result ReviewIntegrationStartResult) []string {
		t.Helper()
		if result.NextTransition == nil || result.NextTransition.Execute == nil {
			t.Fatalf("start result has no continuation: %#v", result.NextTransition)
		}
		fields := strings.Fields(result.NextTransition.Execute.Command)
		if len(fields) < 3 || fields[0] != "lsh" || fields[1] != "review" {
			t.Fatalf("continuation command %q is not an lsh review command", result.NextTransition.Execute.Command)
		}
		return fields[2:]
	}

	reenter("START-published continuation", continuation(started))
	reenter("exact-lineage STATUS", []string{
		"status", "--contract", ReviewIntegrationContractV2, "--next-transition", "--lineage", started.LineageID,
	})

	replayed := runNegotiatedReviewStartExcludingUntracked(t, repo, started.LineageID)
	if replayed.Action != "replayed" || replayed.LineageID != started.LineageID {
		t.Fatalf("replay = %q/%q", replayed.Action, replayed.LineageID)
	}
	reenter("replayed START continuation", continuation(replayed))
}
