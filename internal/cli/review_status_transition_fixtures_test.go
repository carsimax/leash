package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// selectorTransitionStatus runs negotiated STATUS with a next transition and
// the given selectors, and returns the strictly decoded envelope.
func selectorTransitionStatus(t *testing.T, repo string, selectors ...string) ReviewTargetStatusResult {
	t.Helper()
	args := append([]string{"status", "--cwd", repo, "--contract", ReviewIntegrationContractV2, "--next-transition"}, selectors...)
	var output bytes.Buffer
	if err := RunReview(args, &output); err != nil {
		t.Fatalf("STATUS: %v\n%s", err, output.String())
	}
	var status ReviewTargetStatusResult
	decodeStrictReviewJSON(t, output.Bytes(), &status)
	return status
}

// selectorTransitionArguments returns the execute arguments of status by name.
func selectorTransitionArguments(t *testing.T, status ReviewTargetStatusResult) map[string]string {
	t.Helper()
	if status.NextTransition == nil || status.NextTransition.Execute == nil {
		t.Fatal("status lacks execute transition")
	}
	arguments, err := reviewTransitionArgumentMap(status.NextTransition.Execute.Arguments)
	if err != nil {
		t.Fatalf("execute arguments: %v", err)
	}
	return arguments
}

// executeSelectorTransition runs the execute transition status offers and
// returns its output.
func executeSelectorTransition(t *testing.T, repo string, status ReviewTargetStatusResult) []byte {
	t.Helper()
	payload, err := runSelectorTransition(repo, status)
	if err != nil {
		t.Fatalf("execute selector transition: %v\n%s", err, payload)
	}
	return payload
}

// runSelectorTransition runs the execute transition of status and returns its
// output whether or not it failed.
func runSelectorTransition(repo string, status ReviewTargetStatusResult) ([]byte, error) {
	args, err := selectorTransitionCommandArguments(repo, status)
	if err != nil {
		return nil, err
	}
	var output bytes.Buffer
	err = RunReview(args, &output)
	return output.Bytes(), err
}

// selectorTransitionCommandArguments builds the RunReview argv of the execute
// transition of status from its literal tokens.
func selectorTransitionCommandArguments(repo string, status ReviewTargetStatusResult) ([]string, error) {
	if status.NextTransition == nil || status.NextTransition.Execute == nil {
		reason := "<no transition>"
		if status.NextTransition != nil {
			reason = status.NextTransition.Kind + "/" + status.NextTransition.ReasonCode
		}
		return nil, fmt.Errorf("selector transition is not executable: %s; collect recovery authorization and re-query STATUS before execution", reason)
	}
	execute := status.NextTransition.Execute
	args := []string{strings.TrimPrefix(execute.Operation, "review."), "--cwd=" + repo}
	for _, argument := range execute.Arguments {
		if argument.Token == "" {
			return nil, fmt.Errorf("selector transition argument %q has no executable token", argument.Name)
		}
		args = append(args, argument.Token)
	}
	return args, nil
}

// setSelectorTransitionArgument sets the value of every argument named name,
// recomputing its token when it had one.
func setSelectorTransitionArgument(arguments []ReviewTransitionArgument, name, value string) []ReviewTransitionArgument {
	for index := range arguments {
		if arguments[index].Name != name {
			continue
		}
		arguments[index].Value = value
		if arguments[index].Token != "" {
			arguments[index].Token = reviewTransitionArgumentToken(arguments[index])
		}
	}
	return arguments
}

// derivedRangeTerminalStatus runs negotiated STATUS and requires the envelope
// to satisfy the whole published status-v9 schema.
func derivedRangeTerminalStatus(t *testing.T, repo string) ReviewTargetStatusResult {
	t.Helper()
	var output bytes.Buffer
	args := []string{"status", "--cwd", repo, "--contract", ReviewIntegrationContractV2, "--next-transition"}
	if err := RunReview(args, &output); err != nil {
		t.Fatalf("derived range STATUS: %v\n%s", err, output.String())
	}
	var status ReviewTargetStatusResult
	decodeStrictReviewJSON(t, output.Bytes(), &status)
	validatePublishedReviewSchema(t, compileWholeNativeStatusSchema(t, "status-v9.schema.json"), output.Bytes())
	return status
}

// derivedRangeAssess runs a committed-range assessment against base.
func derivedRangeAssess(t *testing.T, repo, base string) ReviewAssessmentResult {
	t.Helper()
	var output bytes.Buffer
	if err := RunReview([]string{"assess", "--cwd", repo, "--base-ref", base, "--committed-only", "--json"}, &output); err != nil {
		t.Fatalf("review assess: %v\n%s", err, output.String())
	}
	var assessment ReviewAssessmentResult
	if err := json.Unmarshal(output.Bytes(), &assessment); err != nil {
		t.Fatalf("decode review assess: %v\n%s", err, output.String())
	}
	return assessment
}

// grantedDerivedRangeStart runs the START that offered proposes and, when the
// consent envelope offers a granted choice, runs that invocation too.
func grantedDerivedRangeStart(t *testing.T, repo string, offered ReviewTargetStatusResult) ReviewFacadeStartResult {
	t.Helper()
	if offered.NextTransition == nil || offered.NextTransition.Execute == nil {
		t.Fatal("offered STATUS has no execute transition")
	}
	args := []string{"start"}
	for _, argument := range offered.NextTransition.Execute.Arguments {
		args = append(args, argument.Token)
	}
	var output bytes.Buffer
	if err := RunReview(args, &output); err != nil {
		t.Fatalf("execute offered START: %v\n%s", err, output.String())
	}
	var consent struct {
		Choices []struct {
			Answer     string `json:"answer"`
			Invocation string `json:"invocation"`
		} `json:"choices"`
	}
	decodeStrictReviewJSONLoose(t, output.Bytes(), &consent)
	for _, choice := range consent.Choices {
		if choice.Answer != "granted" {
			continue
		}
		output.Reset()
		if err := RunReview(invocationArgs(t, choice.Invocation), &output); err != nil {
			t.Fatalf("granted START: %v\n%s", err, output.String())
		}
		break
	}
	var started ReviewFacadeStartResult
	decodeStrictReviewJSONLoose(t, output.Bytes(), &started)
	if started.LineageID == "" {
		t.Fatal("START created no lineage")
	}
	return started
}

// decodeStrictReviewJSONLoose decodes payload without refusing unknown fields.
func decodeStrictReviewJSONLoose(t *testing.T, payload []byte, target any) {
	t.Helper()
	if err := json.Unmarshal(payload, target); err != nil {
		t.Fatalf("decode %s: %v", payload, err)
	}
}

// k13CriticalFinding is a deterministic, introduced CRITICAL finding at loc.
func k13CriticalFinding(loc, claim string) facadeFinding {
	return facadeFinding{
		Location:          loc,
		Severity:          "CRITICAL",
		Claim:             claim,
		ProofRefs:         []string{loc + " changed hunk"},
		EvidenceClass:     reviewtransaction.EvidenceDeterministic,
		CausalDisposition: reviewtransaction.CausalIntroduced,
	}
}

// k13CaptureAllLenses captures a reviewer result for every selected lens of
// started: clean everywhere except at order findingOrder, which reports one
// CRITICAL finding.
func k13CaptureAllLenses(t *testing.T, repo string, started ReviewFacadeStartResult, findingOrder int, loc, claim string) {
	t.Helper()
	for order := range started.SelectedLenses {
		findings := []facadeFinding{}
		if order == findingOrder {
			findings = []facadeFinding{k13CriticalFinding(loc, claim)}
		}
		captureCLIReviewerResultWithFindings(t, repo, started, order, findings, &bytes.Buffer{})
	}
}

// k13LegacyStart runs the legacy START seam and decodes its result strictly.
func k13LegacyStart(t *testing.T, args ...string) ReviewFacadeStartResult {
	t.Helper()
	payload, err := runLegacyFacadeStartForTestBytes(t, args)
	if err != nil {
		t.Fatalf("legacy START %v: %v\n%s", args, err, payload)
	}
	var started ReviewFacadeStartResult
	decodeStrictReviewJSON(t, payload, &started)
	return started
}

// k13Store opens the compact authoritative store of lineage.
func k13Store(t *testing.T, repo, lineage string) reviewtransaction.CompactStore {
	t.Helper()
	store, err := reviewtransaction.CompactAuthoritativeStore(context.Background(), repo, lineage)
	if err != nil {
		t.Fatalf("open store %s: %v", lineage, err)
	}
	return store
}

// k13Load loads the record of store.
func k13Load(t *testing.T, store reviewtransaction.CompactStore) reviewtransaction.CompactRecord {
	t.Helper()
	record, err := store.Load()
	if err != nil {
		t.Fatalf("load %s: %v", store.Dir, err)
	}
	return record
}

// k13StateBytes reads the stored record of store, ignoring read errors.
func k13StateBytes(store reviewtransaction.CompactStore) []byte {
	payload, _ := os.ReadFile(store.StatePath())
	return payload
}

// k13MustStateBytes reads the stored record of store and fails on error.
func k13MustStateBytes(t *testing.T, store reviewtransaction.CompactStore) []byte {
	t.Helper()
	payload, err := os.ReadFile(store.StatePath())
	if err != nil {
		t.Fatalf("read %s: %v", store.StatePath(), err)
	}
	return payload
}

// k13StoreCount counts the compact stores of repo, ignoring errors.
func k13StoreCount(repo string) int {
	stores, _ := reviewtransaction.DiscoverCompactStores(context.Background(), repo)
	return len(stores)
}

// k13Git runs git in repo and returns its trimmed output.
func k13Git(t *testing.T, repo string, args ...string) string {
	t.Helper()
	return strings.TrimSpace(runReviewCLIGit(t, repo, args...))
}

// k13BareOrigin publishes HEAD as main of a fresh bare origin and points
// origin/HEAD at it.
func k13BareOrigin(t *testing.T, repo string) {
	t.Helper()
	origin := t.TempDir()
	runReviewCLIGit(t, origin, "init", "--bare", "-q")
	runReviewCLIGit(t, repo, "remote", "add", "origin", origin)
	runReviewCLIGit(t, repo, "push", "-q", "origin", "HEAD:refs/heads/main")
	runReviewCLIGit(t, repo, "fetch", "-q", "origin")
	runReviewCLIGit(t, repo, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/main")
}

// k13FakeOrigin points origin/main and origin/HEAD at HEAD without a remote.
func k13FakeOrigin(t *testing.T, repo string) {
	t.Helper()
	runReviewCLIGit(t, repo, "update-ref", "refs/remotes/origin/main", "HEAD")
	runReviewCLIGit(t, repo, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/main")
}

// k13RunStatus runs STATUS with args (which start with "status") and returns
// the output together with the error.
func k13RunStatus(args ...string) ([]byte, error) {
	var output bytes.Buffer
	err := RunReview(args, &output)
	return output.Bytes(), err
}
