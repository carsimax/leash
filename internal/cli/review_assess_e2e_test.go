package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// k14RunAssess runs review assess for repo with args.
func k14RunAssess(repo string, args ...string) (*bytes.Buffer, error) {
	var out bytes.Buffer
	err := RunReview(append([]string{"assess", "--cwd", repo}, args...), &out)
	return &out, err
}

// k14AssessJSON runs review assess with --json and leniently decodes the
// envelope.
func k14AssessJSON(t *testing.T, repo string, args ...string) ReviewAssessmentResult {
	t.Helper()
	if len(args) == 0 {
		args = []string{"--json"}
	}
	out, err := k14RunAssess(repo, args...)
	if err != nil {
		t.Fatalf("review assess %q: %v\n%s", args, err, out.String())
	}
	var result ReviewAssessmentResult
	if err := json.Unmarshal(out.Bytes(), &result); err != nil {
		t.Fatalf("decode review assess envelope: %v\n%s", err, out.String())
	}
	return result
}

// assertReviewAssessNextTransition checks the STATUS preflight a review-due
// assessment hands back.
func assertReviewAssessNextTransition(t *testing.T, transition *ReviewAssessmentNextTransition, repo, agent, baseRef string) {
	t.Helper()
	if transition == nil {
		t.Fatal("review_due=true result published no next_transition")
	}
	if transition.Operation != "review.status" {
		t.Fatalf("next_transition operation = %q", transition.Operation)
	}
	names := []string{"cwd", "contract"}
	if agent != "" {
		names = append(names, "agent")
	}
	names = append(names, "next-transition")
	if baseRef != "" {
		names = append(names, "base-ref", "committed-only")
	}
	if len(transition.Arguments) != len(names) {
		t.Fatalf("next_transition arguments = %#v, want names %q", transition.Arguments, names)
	}
	values := map[string]string{}
	words := make([]string, 0, len(transition.Arguments))
	for i, argument := range transition.Arguments {
		if argument.Name != names[i] {
			t.Fatalf("argument %d name = %q, want %q", i, argument.Name, names[i])
		}
		if want := "--" + argument.Name + "=" + argument.Value; argument.Token != want {
			t.Fatalf("argument %d token = %q, want %q", i, argument.Token, want)
		}
		values[argument.Name] = argument.Value
		words = append(words, reviewTransitionShellWord(argument.Token))
	}
	if want := "lsh review status " + strings.Join(words, " "); transition.Command != want {
		t.Fatalf("next_transition command = %q, want %q", transition.Command, want)
	}
	if values["cwd"] != repo || values["contract"] != ReviewIntegrationContractV2 || values["next-transition"] != "true" {
		t.Fatalf("next_transition values = %#v", values)
	}
	if agent != "" && values["agent"] != agent {
		t.Fatalf("next_transition agent = %q, want %q", values["agent"], agent)
	}
	if baseRef != "" && (values["base-ref"] != baseRef || values["committed-only"] != "true") {
		t.Fatalf("next_transition range = %#v, want base-ref %q", values, baseRef)
	}
}

func TestReviewAssessPassiveDocumentationCandidate(t *testing.T) {
	repo := initReviewCLIRepo(t)
	writeReviewStartCandidate(t, repo, "docs/guide.md", "ordinary documentation prose.\n", 0o644)

	result := k14AssessJSON(t, repo)
	if result.Schema != "lsh.review-assessment/v1" || result.Risk != "passive" || result.ChangedPaths != 1 ||
		result.Candidate.Kind != "current-changes" || result.Candidate.BaseRef != "" {
		t.Fatalf("passive assessment = %#v", result)
	}
	if len(result.Reasons) != 1 || result.Reasons[0].Code != "non_executable_only" {
		t.Fatalf("passive reasons = %#v", result.Reasons)
	}
	if result.Candidate.Consumed || result.ReviewDue || result.ReviewDueReason != "passive" || result.NextTransition != nil {
		t.Fatalf("passive due = %#v", result)
	}
}

func TestReviewAssessExecutableChangeCandidate(t *testing.T) {
	repo := initReviewCLIRepo(t)
	writeReviewStartCandidate(t, repo, "notes/scratch.txt", "some plain scratch content\n", 0o644)

	result := k14AssessJSON(t, repo)
	if result.Risk != "medium" {
		t.Fatalf("risk = %q", result.Risk)
	}
	if len(result.Reasons) != 1 || result.Reasons[0].Code != "executable_change" || result.Reasons[0].Path != "notes/scratch.txt" {
		t.Fatalf("reasons = %#v", result.Reasons)
	}
	if result.ChangedLines >= 400 || result.ReviewDue || result.ReviewDueReason != "under_budget" || result.NextTransition != nil {
		t.Fatalf("medium assessment = %#v", result)
	}
}

func TestReviewAssessProcessBoundaryCandidate(t *testing.T) {
	repo := initReviewCLIRepo(t)
	writeReviewStartCandidate(t, repo, "internal/auth/login.go", "package auth\n", 0o644)

	result := k14AssessJSON(t, repo)
	if result.Risk != "high" {
		t.Fatalf("risk = %q", result.Risk)
	}
	hotPath := false
	for _, reason := range result.Reasons {
		if reason.Code == "hot_path" && strings.Contains(reason.Detail, "signal: auth") {
			hotPath = true
		}
	}
	if !hotPath {
		t.Fatalf("no auth hot_path reason: %#v", result.Reasons)
	}
	if !result.ReviewDue || result.ReviewDueReason != "high_risk" {
		t.Fatalf("high assessment due = %v %q", result.ReviewDue, result.ReviewDueReason)
	}
	assertReviewAssessNextTransition(t, result.NextTransition, repo, "", "")
}

func TestReviewAssessCommittedOnlyBaseDiffMatchesStart(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	baseRef := strings.TrimSpace(runReviewCLIGit(t, repo, "rev-parse", "HEAD"))
	writeReviewStartCandidate(t, repo, "scripts/deploy.sh", "echo deploy\n", 0o644)
	runReviewCLIGit(t, repo, "commit", "-qm", "add deploy script")

	assessed := k14AssessJSON(t, repo, "--base-ref", baseRef, "--committed-only", "--json")
	if assessed.Candidate.Kind != "base-diff" || assessed.Candidate.BaseRef != baseRef {
		t.Fatalf("assessed candidate = %#v", assessed.Candidate)
	}

	started := runNegotiatedReviewStartWith(t, repo, "review-assess-equivalence", "--base-ref", baseRef)
	wantRisk, err := reviewAssessPublicRisk(started.RiskLevel)
	if err != nil {
		t.Fatalf("public risk of %q: %v", started.RiskLevel, err)
	}
	if assessed.Risk != wantRisk || assessed.ChangedLines != started.ChangedLines {
		t.Fatalf("assess risk=%q lines=%d, START risk=%q lines=%d", assessed.Risk, assessed.ChangedLines, wantRisk, started.ChangedLines)
	}
}

func TestReviewAssessUnbuildableCandidateNamesResolution(t *testing.T) {
	repo := initReviewCLIRepo(t)
	out, err := k14RunAssess(repo, "--base-ref", "not-a-real-ref-4295")
	if err == nil {
		t.Fatalf("assess over an unknown base succeeded\n%s", out.String())
	}
	if !strings.Contains(err.Error(), "lsh review assess") {
		t.Fatalf("assess refusal names no resolution: %v", err)
	}
}

func TestReviewAssessJSONEnvelopeValidatesAgainstPublishedSchema(t *testing.T) {
	schema := compileWholePublishedReviewSchema(t, "v2", "assess.schema.json")
	for _, row := range []struct {
		name, path, contents string
	}{
		{"passive", "docs/guide.md", "ordinary documentation prose.\n"},
		{"medium", "notes/scratch.txt", "some plain scratch content\n"},
		{"high", "internal/auth/login.go", "package auth\n"},
	} {
		t.Run(row.name, func(t *testing.T) {
			repo := initReviewCLIRepo(t)
			writeReviewStartCandidate(t, repo, row.path, row.contents, 0o644)
			out, err := k14RunAssess(repo, "--json")
			if err != nil {
				t.Fatalf("assess: %v\n%s", err, out.String())
			}
			validatePublishedReviewSchema(t, schema, out.Bytes())
		})
	}
}

func TestReviewAssessHumanReadableOutputOmitsJSON(t *testing.T) {
	repo := initReviewCLIRepo(t)
	writeReviewStartCandidate(t, repo, "docs/guide.md", "ordinary documentation prose.\n", 0o644)
	out, err := k14RunAssess(repo)
	if err != nil {
		t.Fatalf("assess: %v\n%s", err, out.String())
	}
	text := out.String()
	if strings.Contains(text, "{") {
		t.Fatalf("human output carries JSON:\n%s", text)
	}
	for _, want := range []string{"Risk: passive", "Candidate: current-changes", "review due: no (passive)"} {
		if !strings.Contains(text, want) {
			t.Fatalf("human output lacks %q:\n%s", want, text)
		}
	}
}

func TestReviewAssessHumanReadableOutputNamesDueTransition(t *testing.T) {
	repo := initReviewCLIRepo(t)
	writeReviewStartCandidate(t, repo, "internal/auth/login.go", "package auth\n", 0o644)
	out, err := k14RunAssess(repo)
	if err != nil {
		t.Fatalf("assess: %v\n%s", err, out.String())
	}
	want := "review due: yes (high_risk) -> lsh review status " + reviewTransitionShellWord("--cwd="+repo) +
		" --contract=" + ReviewIntegrationContractV2 + " --next-transition=true"
	if !strings.Contains(out.String(), want) {
		t.Fatalf("human output lacks %q:\n%s", want, out.String())
	}
}

func TestReviewAssessMediumAtBudgetIsNotReviewDue(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	base := strings.TrimSpace(runReviewCLIGit(t, repo, "rev-parse", "HEAD"))
	var lines strings.Builder
	for i := 1; i <= 400; i++ {
		fmt.Fprintf(&lines, "scratch change line %03d\n", i)
	}
	writeReviewStartCandidate(t, repo, "notes/scratch-large.txt", lines.String(), 0o644)
	runReviewCLIGit(t, repo, "commit", "-qm", "add large scratch file")

	for _, row := range []struct {
		name  string
		extra []string
	}{
		{"without agent", nil},
		{"with agent", []string{"--agent", "claude-code"}},
	} {
		t.Run(row.name, func(t *testing.T) {
			args := append([]string{"--base-ref", base, "--committed-only", "--json"}, row.extra...)
			result := k14AssessJSON(t, repo, args...)
			if result.Risk != "medium" || result.ChangedLines < 400 {
				t.Fatalf("large medium assessment risk=%q lines=%d", result.Risk, result.ChangedLines)
			}
			if result.ReviewDue || result.ReviewDueReason != "under_budget" || result.NextTransition != nil || result.Candidate.Consumed {
				t.Fatalf("large medium assessment = %#v", result)
			}
		})
	}
}

func TestReviewAssessConsumedCandidateReportsAlreadyReviewed(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	lineage := startLowRiskFacadeReview(t, repo)
	store, err := reviewtransaction.CompactAuthoritativeStore(t.Context(), repo, lineage)
	if err != nil {
		t.Fatalf("open compact store: %v", err)
	}
	assertApprovedCompactAuthorityBurned(t, store, lineage)

	result := k14AssessJSON(t, repo)
	if !result.Candidate.Consumed || result.ReviewDue || result.ReviewDueReason != "already_reviewed" || result.NextTransition != nil {
		t.Fatalf("consumed assessment = %#v", result)
	}
}

func TestReviewAssessInvalidAgentRefusesTyped(t *testing.T) {
	repo := initReviewCLIRepo(t)
	writeReviewStartCandidate(t, repo, "docs/guide.md", "ordinary documentation prose.\n", 0o644)
	_, err := k14RunAssess(repo, "--agent", "unknown-runtime")
	if err == nil {
		t.Fatal("assess accepted an unknown runtime")
	}
	var typed *reviewIntegrationPreflightError
	if !errors.As(err, &typed) {
		t.Fatalf("refusal is %T, want *reviewIntegrationPreflightError: %v", err, err)
	}
	if code := typed.classification().Code; code != "immutable_review_transport_unsupported" {
		t.Fatalf("refusal code = %q", code)
	}
}

func TestReviewAssessDispatchedFromReviewCommand(t *testing.T) {
	source, err := os.ReadFile("review_facade.go")
	if err != nil {
		t.Fatalf("read review_facade.go: %v", err)
	}
	if !reviewCommandDispatchVerbsFromSource(t, source)["assess"] {
		t.Fatal("review command does not dispatch assess")
	}
}

func TestReviewAssessJSONFailsClosedOnCandidateErrors(t *testing.T) {
	schema := compileWholePublishedReviewSchema(t, "v2", "assess.schema.json")
	repo := initReviewCLIRepo(t)

	out, err := k14RunAssess(repo, "--json")
	if err == nil || out.Len() == 0 {
		t.Fatalf("clean assess = %v\n%s", err, out.String())
	}
	validatePublishedReviewSchema(t, schema, out.Bytes())
	var clean ReviewAssessmentResult
	if err := json.Unmarshal(out.Bytes(), &clean); err != nil {
		t.Fatalf("decode clean assess: %v", err)
	}
	if clean.Risk != "high" || clean.Candidate.Kind != "current-changes" || len(clean.Reasons) == 0 || clean.Reasons[0].Code != "unassessable" {
		t.Fatalf("clean assess envelope = %#v", clean)
	}

	out, err = k14RunAssess(repo, "--base-ref", "nonexistent-ref", "--json")
	if err == nil || out.Len() == 0 {
		t.Fatalf("unknown base assess = %v\n%s", err, out.String())
	}
	validatePublishedReviewSchema(t, schema, out.Bytes())
	var unknown ReviewAssessmentResult
	if err := json.Unmarshal(out.Bytes(), &unknown); err != nil {
		t.Fatalf("decode unknown base assess: %v", err)
	}
	if unknown.Risk != "high" || unknown.Candidate.Kind != "base-diff" || unknown.Candidate.BaseRef != "nonexistent-ref" {
		t.Fatalf("unknown base assess envelope = %#v", unknown)
	}

	out, err = k14RunAssess(repo, "--json=false", "unexpected")
	if err == nil || out.Len() != 0 {
		t.Fatalf("usage error assess = %v, output %q", err, out.String())
	}
}
