package cli

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeReviewStartLargeCandidate stages big.txt with the given number of lines
// and returns the full staged binary diff.
func writeReviewStartLargeCandidate(t *testing.T, repo string, lines int) []byte {
	t.Helper()
	var contents bytes.Buffer
	for index := 0; index < lines; index++ {
		fmt.Fprintf(&contents, "line %08d payload aaaaaaaaaaaaaaaaaaaa\n", index)
	}
	if err := os.WriteFile(filepath.Join(repo, "big.txt"), contents.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	runReviewCLIGit(t, repo, "add", "big.txt")
	return []byte(runReviewCLIGit(t, repo, "diff", "--cached", "--binary", "--full-index", "--no-color",
		"--no-renames", "--no-ext-diff", "--no-textconv"))
}

// assertNoEagerCandidateDiff fails when a payload inlines the candidate diff
// in any form.
func assertNoEagerCandidateDiff(t *testing.T, surface string, payload, fullDiff []byte) {
	t.Helper()
	if bytes.Contains(payload, []byte(`"candidate_diff"`)) ||
		bytes.Contains(payload, fullDiff) ||
		bytes.Contains(payload, []byte(base64.StdEncoding.EncodeToString(fullDiff))) {
		t.Fatalf("%s eagerly contains the full candidate diff or its Base64 encoding", surface)
	}
}

func TestLargeCandidateSTARTAndStatusCarryOnlyNativeGitReferences(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	fullDiff := writeReviewStartLargeCandidate(t, repo, 110000)
	if len(fullDiff) <= 4<<20 {
		t.Fatalf("candidate diff is %d bytes, want more than the retired 4 MiB inline limit", len(fullDiff))
	}

	var startOutput bytes.Buffer
	if err := RunReview(boundNegotiatedStartArgs(t, []string{
		"start", "--contract", ReviewIntegrationContractV2, "--cwd", repo, "--lineage", "review-start-large-native-git",
	}), &startOutput); err != nil {
		t.Fatalf("START: %v\n%s", err, startOutput.String())
	}
	assertNoEagerCandidateDiff(t, "START", startOutput.Bytes(), fullDiff)
	var start ReviewIntegrationStartResult
	if err := json.Unmarshal(startOutput.Bytes(), &start); err != nil {
		t.Fatalf("decode START: %v", err)
	}
	if start.BaseTree == "" || start.CandidateTree == "" {
		t.Fatalf("START trees = %q/%q", start.BaseTree, start.CandidateTree)
	}
	if start.ChangedPathManifest == nil || len(*start.ChangedPathManifest) != 1 || (*start.ChangedPathManifest)[0].Path != "big.txt" {
		t.Fatalf("START manifest = %#v", start.ChangedPathManifest)
	}

	var statusOutput bytes.Buffer
	if err := RunReview([]string{
		"status", "--contract", ReviewIntegrationContractV2, "--cwd", repo, "--lineage", start.LineageID, "--next-transition",
	}, &statusOutput); err != nil {
		t.Fatalf("STATUS: %v\n%s", err, statusOutput.String())
	}
	assertNoEagerCandidateDiff(t, "STATUS", statusOutput.Bytes(), fullDiff)
	var status ReviewTargetStatusResult
	if err := json.Unmarshal(statusOutput.Bytes(), &status); err != nil {
		t.Fatalf("decode STATUS: %v", err)
	}
	if status.NextTransition == nil || status.NextTransition.Collect == nil || len(status.NextTransition.Collect.Inputs) == 0 {
		t.Fatalf("STATUS next transition = %#v", status.NextTransition)
	}
	for _, input := range status.NextTransition.Collect.Inputs {
		if input.BaseTree != start.BaseTree || input.CandidateTree != start.CandidateTree {
			t.Fatalf("input %q trees = %q/%q", input.Name, input.BaseTree, input.CandidateTree)
		}
		if input.ChangedPathManifest != nil {
			t.Fatalf("input %q inlines the changed path manifest", input.Name)
		}
		if input.ArtifactSubject == nil {
			t.Fatalf("input %q has no artifact subject", input.Name)
		}
	}

	nameStatus := runReviewCLIGit(t, repo, "--no-pager", "diff", "--name-status", "--no-renames", start.BaseTree, start.CandidateTree)
	if strings.TrimSpace(nameStatus) != "A\tbig.txt" {
		t.Fatalf("name-status = %q", nameStatus)
	}
	numstat := runReviewCLIGit(t, repo, "--no-pager", "diff", "--numstat", "--no-renames", start.BaseTree, start.CandidateTree)
	if !strings.Contains(numstat, "big.txt") {
		t.Fatalf("numstat = %q", numstat)
	}
	patch := runReviewCLIGit(t, repo, "--no-pager", "diff", "--no-ext-diff", "--no-textconv", "--full-index", "--no-renames",
		"--diff-algorithm=myers", start.BaseTree, start.CandidateTree, "--", ":(literal)big.txt")
	if len(patch) <= 4<<20 {
		t.Fatalf("native patch is %d bytes", len(patch))
	}
	for _, want := range []string{"line 00000000 payload", "line 00109999 payload"} {
		if !strings.Contains(patch, want) {
			t.Fatalf("native patch lacks %q", want)
		}
	}
}
