package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// reviewCaptureOperationConstants binds the identifiers the transition source
// uses for capture operations to the production constants themselves.
var reviewCaptureOperationConstants = map[string]string{
	"reviewCaptureCorrectionPlanOperation":    reviewCaptureCorrectionPlanOperation,
	"reviewCaptureResultCaptureOperation":     reviewCaptureResultCaptureOperation,
	"reviewCaptureRefuterCaptureOperation":    reviewCaptureRefuterCaptureOperation,
	"reviewCaptureValidationCaptureOperation": reviewCaptureValidationCaptureOperation,
}

// reviewCaptureOperationsFromSource lists, in first-seen order, every capture
// operation review_next_transition.go assigns.
func reviewCaptureOperationsFromSource(t *testing.T) []string {
	t.Helper()
	source, err := os.ReadFile("review_next_transition.go")
	if err != nil {
		t.Fatal(err)
	}
	pattern := regexp.MustCompile(`CaptureOperation(?:\s*:\s*|\s*=\s*)(?:"([^"]*)"|([A-Za-z_][A-Za-z0-9_.]*))`)
	seen := map[string]bool{}
	var operations []string
	for _, match := range pattern.FindAllStringSubmatch(string(source), -1) {
		operation := match[1]
		if operation == "" {
			ident := match[2]
			value, ok := reviewCaptureOperationConstants[ident]
			if !ok {
				t.Fatalf("capture operation constant %q is not resolvable by this test", ident)
			}
			operation = value
		}
		if !seen[operation] {
			seen[operation] = true
			operations = append(operations, operation)
		}
	}
	return operations
}

// reviewVerbFlagNames returns the flags `lsh review <verb> --help` lists.
func reviewVerbFlagNames(t *testing.T, verb string) map[string]struct{} {
	t.Helper()
	var buf bytes.Buffer
	if err := RunReview([]string{verb, "--help"}, &buf); err != nil {
		t.Fatalf("review %s --help: %v\n%s", verb, err, buf.String())
	}
	flagLine := regexp.MustCompile(`^--([a-z][a-z0-9-]*)( <value>)?$`)
	names := map[string]struct{}{}
	for _, line := range strings.Split(buf.String(), "\n") {
		if match := flagLine.FindStringSubmatch(strings.TrimSpace(line)); match != nil {
			names[match[1]] = struct{}{}
		}
	}
	return names
}

func sortedReviewFlagNames(names map[string]struct{}) []string {
	out := make([]string, 0, len(names))
	for name := range names {
		out = append(out, name)
	}
	sortStrings(out)
	return out
}

func TestNativeCaptureCollectArgumentsCarryRunnableTokens(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	writeReviewStartCandidate(t, repo, "candidate.go", "package candidate\n\nfunc collect() {}\n", 0o644)
	started := runNegotiatedReviewStart(t, repo, "collect-token-binding")

	var out bytes.Buffer
	if err := RunReview([]string{"status", "--cwd", repo, "--contract", ReviewIntegrationContractV2, "--lineage", started.LineageID, "--next-transition"}, &out); err != nil {
		t.Fatal(err)
	}
	var status ReviewTargetStatusResult
	decodeStrictReviewJSON(t, out.Bytes(), &status)

	next := status.NextTransition
	if next == nil || next.Collect == nil || len(next.Collect.Inputs) == 0 {
		t.Fatalf("next transition = %#v", next)
	}
	input := next.Collect.Inputs[0]
	if input.CaptureOperation != reviewCaptureResultCaptureOperation {
		t.Fatalf("capture operation = %q, want %q", input.CaptureOperation, reviewCaptureResultCaptureOperation)
	}
	accepted := reviewVerbFlagNames(t, "capture-result")
	for _, argument := range input.Arguments {
		if want := "--" + argument.Name + "=" + argument.Value; argument.Token != want {
			t.Errorf("collect argument %q token = %q, want %q", argument.Name, argument.Token, want)
		}
		if _, ok := accepted[argument.Name]; !ok {
			t.Errorf("collect argument %q is not a flag `lsh review capture-result` accepts: %v", argument.Name, sortedReviewFlagNames(accepted))
		}
	}
}

func TestExternalCaptureCollectArgumentsStayUntokenized(t *testing.T) {
	status := ReviewTargetStatusResult{
		Applicability:  reviewtransaction.TargetApplicabilityAmbiguous,
		TargetIdentity: "sha256:" + strings.Repeat("a", 64),
		Candidates:     []string{"review-one", "review-two"},
	}
	transition := newReviewNextTransition(status, nil, nil, nil, reviewNextTransitionInput{})
	if transition.Kind != reviewNextTransitionCollect || transition.Collect == nil || len(transition.Collect.Inputs) != 1 {
		t.Fatalf("ambiguous transition = %#v", transition)
	}
	input := transition.Collect.Inputs[0]
	if !strings.HasPrefix(input.CaptureOperation, "external.") {
		t.Fatalf("capture operation = %q, want an external one", input.CaptureOperation)
	}
	for _, argument := range input.Arguments {
		if argument.Token != "" {
			t.Errorf("external collect argument %q carries token %q; it is a value to hand elsewhere, not argv", argument.Name, argument.Token)
		}
	}
	payload, err := json.Marshal(transition)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(payload, []byte(`"token"`)) {
		t.Fatalf("external collect payload = %s, want no token field", payload)
	}
}

func TestCollectCaptureOperationKindsAreClassifiedFromSource(t *testing.T) {
	operations := reviewCaptureOperationsFromSource(t)
	if len(operations) == 0 {
		t.Fatal("found no capture operations in the transition source")
	}
	native, external := 0, 0
	for _, op := range operations {
		transition := reviewCollectTransition("capture_operation_kind_probe", ReviewTransitionInput{
			Name:             "probe",
			Schema:           "lsh.review-capture-operation-probe/v1",
			CaptureOperation: op,
			Arguments:        []ReviewTransitionArgument{{Name: "lineage", Value: "review-probe"}},
		})
		if transition.Collect == nil || len(transition.Collect.Inputs) == 0 || len(transition.Collect.Inputs[0].Arguments) == 0 {
			t.Fatalf("probe transition for %q = %#v, want one input with one argument", op, transition)
		}
		token := transition.Collect.Inputs[0].Arguments[0].Token
		switch {
		case strings.HasPrefix(op, "review."):
			native++
			if token != "--lineage=review-probe" {
				t.Errorf("native capture operation %q argument token = %q, want %q", op, token, "--lineage=review-probe")
			}
			verb := strings.TrimPrefix(op, "review.")
			if len(reviewVerbFlagNames(t, verb)) == 0 {
				t.Errorf("native capture operation %q names no runnable `lsh review %s` command", op, verb)
			}
		case strings.HasPrefix(op, "external."):
			external++
			if token != "" {
				t.Errorf("external capture operation %q argument token = %q, want none", op, token)
			}
		default:
			t.Errorf("capture operation %q belongs to no classified kind", op)
		}
	}
	if native == 0 || external == 0 {
		t.Fatalf("capture operation kinds found: %d native, %d external; want both represented", native, external)
	}
}
