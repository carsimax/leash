package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// For the same candidate, STATUS plus assess and the Stop hook must agree on
// whether a review is due. Only high risk is due; medium and passive
// candidates are not.

// reviewDueStatusOffersStart is necessary for a due review, not sufficient.
func reviewDueStatusOffersStart(status ReviewTargetStatusResult) bool {
	next := status.NextTransition
	return next != nil && next.Kind == reviewNextTransitionExecute && next.Execute != nil && next.Execute.Operation == "review.start"
}

func reviewDueAssessSelectors(status ReviewTargetStatusResult) []string {
	var baseRef, committedOnly string
	for _, argument := range status.NextTransition.Execute.Arguments {
		switch argument.Name {
		case "base-ref":
			baseRef = argument.Value
		case "committed-only":
			committedOnly = argument.Value
		}
	}
	baseRef = strings.TrimSpace(baseRef)
	if baseRef == "" || committedOnly != "true" {
		return nil
	}
	return []string{"--base-ref", baseRef, "--committed-only"}
}

func reviewDueAssess(t *testing.T, repo string, status ReviewTargetStatusResult) ReviewAssessmentResult {
	t.Helper()
	args := []string{"assess", "--cwd", repo, "--json"}
	if reviewDueStatusOffersStart(status) {
		args = append(args, reviewDueAssessSelectors(status)...)
	}
	var buf bytes.Buffer
	if err := RunReview(args, &buf); err != nil {
		t.Fatalf("review assess: %v\n%s", err, buf.String())
	}
	var result ReviewAssessmentResult
	if err := json.Unmarshal(buf.Bytes(), &result); err != nil {
		t.Fatalf("decode review assess: %v\n%s", err, buf.String())
	}
	return result
}

func TestReviewDueHasOneSourceOfTruth(t *testing.T) {
	writeMedium := func(t *testing.T, repo string) {
		writeReviewStartCandidate(t, repo, "tracked.txt", "changed\n", 0o644)
	}
	writePassive := func(t *testing.T, repo string) {
		writeReviewStartCandidate(t, repo, "docs/guide.md", "hello\n", 0o644)
	}
	rows := []struct {
		name      string
		committed bool
		stage     func(t *testing.T, repo string)
		wantDue   bool
	}{
		{name: "medium workspace (#2997, stays not due)", stage: writeMedium},
		{name: "medium committed range (#4815)", committed: true, stage: writeMedium},
		{name: "high workspace", stage: stageReviewStopHookCandidate, wantDue: true},
		{name: "high committed range", committed: true, stage: stageReviewStopHookCandidate, wantDue: true},
		{name: "passive workspace", stage: writePassive},
		{name: "passive committed range (fresh docs-only commit, not due)", committed: true, stage: writePassive},
		{name: "clean committed tree", committed: true},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			home := reviewModeHome(t)
			repo := initReviewCLIRepo(t)
			enableReviewStopHookRDD(t, repo)

			if row.committed {
				origin := filepath.Join(t.TempDir(), "origin.git")
				runReviewCLIGit(t, repo, "init", "-q", "--bare", origin)
				runReviewCLIGit(t, repo, "remote", "add", "origin", origin)
				runReviewCLIGit(t, repo, "push", "-q", "origin", "HEAD:refs/heads/main")
				runReviewCLIGit(t, repo, "remote", "set-head", "origin", "main")
			}
			if row.stage != nil {
				row.stage(t, repo)
			}
			if row.committed {
				runReviewCLIGit(t, repo, "add", "-A")
				runReviewCLIGit(t, repo, "commit", "-qm", "work unit", "--allow-empty")
			}

			status := derivedRangeTerminalStatus(t, repo)
			due := reviewDueStatusOffersStart(status) && reviewDueAssess(t, repo, status).ReviewDue
			if due != row.wantDue {
				t.Fatalf("due = %v, want %v: %#v", due, row.wantDue, status.NextTransition)
			}

			const sessionID = "sess-single-truth"
			stdin := reviewStopHookTestPayload(t, sessionID, repo, false, nil)
			var stdout, stderr bytes.Buffer
			if err := runReviewStopHook([]string{"--agent", "claude-code"}, strings.NewReader(stdin), &stdout, &stderr); err != nil {
				t.Fatalf("Stop run: %v\nstderr: %s", err, stderr.String())
			}
			blocked := strings.TrimSpace(stdout.String()) != ""
			if blocked != due {
				t.Fatalf("Stop blocked = %v but STATUS due = %v: %s", blocked, due, stdout.String())
			}

			_, statErr := os.Stat(reviewStopHookStateFile(home, sessionID))
			recorded := statErr == nil
			if recorded != due {
				t.Fatalf("reminder recorded = %v but STATUS due = %v", recorded, due)
			}
		})
	}
}
