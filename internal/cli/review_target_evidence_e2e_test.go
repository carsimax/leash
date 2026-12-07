package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// The consent answer re-enters negotiated START, which rebuilds the live
// snapshot. These tests pin how the target evidence token that travels beside
// the identity hash explains a stale refusal.

const targetEvidenceLineage = "review-target-evidence"

// reviewTargetEvidenceRelaySetup stages a high-risk candidate and returns the
// consent question a relayed START asks. Choices[0] grants, Choices[1]
// declines.
func reviewTargetEvidenceRelaySetup(t *testing.T) (string, ReviewIntegrationConsentResult) {
	t.Helper()
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	writeReviewStartCandidate(t, repo, "scripts/deploy.sh", "echo deploy\n", 0o755)
	output := runConsentRelayStart(t, boundNegotiatedStartArgs(t, []string{
		"start", "--contract", ReviewIntegrationContractV2, "--cwd", repo,
		"--lineage", targetEvidenceLineage, "--consent", "relay",
	}))
	question := decodeConsentQuestion(t, output.Bytes())
	if len(question.Choices) < 2 {
		t.Fatalf("consent question has %d choices", len(question.Choices))
	}
	return repo, question
}

// testStripFlagFromInvocation removes one flag and its value from a printed
// invocation; an invocation without the flag is returned unchanged.
func testStripFlagFromInvocation(t *testing.T, invocation, flag string) string {
	t.Helper()
	marker := " " + flag + " "
	index := strings.Index(invocation, marker)
	if index < 0 {
		return invocation
	}
	rest := invocation[index+len(marker):]
	end := strings.Index(rest, " ")
	if end < 0 {
		return invocation[:index]
	}
	return invocation[:index] + rest[end:]
}

func decodeReviewFailureMap(t *testing.T, payload []byte) map[string]any {
	t.Helper()
	var failure map[string]any
	if err := json.Unmarshal(payload, &failure); err != nil {
		t.Fatalf("decode failure %q: %v", payload, err)
	}
	return failure
}

// moveTargetEvidenceCandidate simulates a concurrent write that adds a staged
// file after negotiation.
func moveTargetEvidenceCandidate(t *testing.T, repo string) {
	t.Helper()
	writeReviewStartCandidate(t, repo, "scripts/second.sh", "echo more\n", 0o755)
}

func objectField(t *testing.T, object map[string]any, key string) map[string]any {
	t.Helper()
	value, ok := object[key].(map[string]any)
	if !ok {
		t.Fatalf("%q is not an object: %#v", key, object[key])
	}
	return value
}

func TestReviewConsentAnswerNamesMovedCandidate(t *testing.T) {
	repo, question := reviewTargetEvidenceRelaySetup(t)
	granted := question.Choices[0].Invocation
	token := testTargetEvidenceFromInvocation(t, granted)
	if declined := question.Choices[1].Invocation; !strings.Contains(declined, " --target-evidence "+token+" ") {
		t.Fatalf("decline invocation lacks the same evidence token: %q", declined)
	}
	moveTargetEvidenceCandidate(t, repo)

	var output bytes.Buffer
	if err := RunReview(invocationArgs(t, granted), &output); err == nil {
		t.Fatalf("granted answer started on a moved candidate: %s", output.String())
	}
	failure := decodeReviewFailureMap(t, output.Bytes())
	if failure["code"] != "stale_target_identity" || failure["next_action"] != "review.status" || failure["retry_safe"] != true {
		t.Fatalf("failure code/next_action/retry_safe = %v/%v/%v", failure["code"], failure["next_action"], failure["retry_safe"])
	}
	cause, _ := failure["cause"].(string)
	if !strings.Contains(cause, "moved between negotiation and answer") {
		t.Fatalf("cause = %q", cause)
	}
	drift := objectField(t, objectField(t, failure, "context"), "target_drift")
	expected := objectField(t, drift, "expected")
	actual := objectField(t, drift, "actual")
	parts := strings.SplitN(token, ":", 6)
	if len(parts) != 6 {
		t.Fatalf("evidence token %q has %d parts", token, len(parts))
	}
	if expected["candidate_tree"] != parts[4] {
		t.Fatalf("expected candidate_tree = %v, want %q", expected["candidate_tree"], parts[4])
	}
	if actual["candidate_tree"] == expected["candidate_tree"] {
		t.Fatalf("actual candidate_tree did not move: %v", actual["candidate_tree"])
	}
	components, _ := drift["differing_components"].([]any)
	found := false
	for _, component := range components {
		if component == "candidate_tree" {
			found = true
		}
	}
	if !found {
		t.Fatalf("differing_components = %#v, want candidate_tree", drift["differing_components"])
	}
}

func TestReviewStaleWithoutTargetEvidenceKeepsLegacyEnvelope(t *testing.T) {
	repo, question := reviewTargetEvidenceRelaySetup(t)
	granted := testStripFlagFromInvocation(t, question.Choices[0].Invocation, "--target-evidence")
	moveTargetEvidenceCandidate(t, repo)

	var output bytes.Buffer
	if err := RunReview(invocationArgs(t, granted), &output); err == nil {
		t.Fatalf("granted answer started on a moved candidate: %s", output.String())
	}
	failure := decodeReviewFailureMap(t, output.Bytes())
	if failure["code"] != "stale_target_identity" {
		t.Fatalf("code = %v", failure["code"])
	}
	if failure["cause"] != "review start target does not match the freshly built snapshot" {
		t.Fatalf("cause = %v", failure["cause"])
	}
	if _, present := failure["context"]; present {
		t.Fatalf("legacy envelope carries context: %#v", failure["context"])
	}
}

func TestReviewStartRejectsTargetEvidenceIdentityMismatch(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	writeReviewStartCandidate(t, repo, "scripts/deploy.sh", "echo deploy\n", 0o755)
	snapshot := workspaceCurrentChangesSnapshot(t, repo)
	token := formatReviewTargetEvidence(snapshot)
	tampered := "sha256:" + strings.Repeat("b", 64)

	var output bytes.Buffer
	err := RunReview([]string{
		"start", "--contract", ReviewIntegrationContractV2, "--cwd", repo, "--lineage", targetEvidenceLineage,
		"--target", tampered, "--projection", "workspace", "--target-evidence", token, "--consent", "relay",
	}, &output)
	if err == nil {
		t.Fatalf("START accepted evidence for another identity: %s", output.String())
	}
	failure := decodeReviewFailureMap(t, output.Bytes())
	cause, _ := failure["cause"].(string)
	if failure["code"] != "invalid_request" || !strings.Contains(cause, "--target-evidence") {
		t.Fatalf("code = %v, cause = %q", failure["code"], cause)
	}
}

func TestReviewStartRejectsMalformedTargetEvidence(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	writeReviewStartCandidate(t, repo, "scripts/deploy.sh", "echo deploy\n", 0o755)
	snapshot := workspaceCurrentChangesSnapshot(t, repo)

	var output bytes.Buffer
	err := RunReview([]string{
		"start", "--contract", ReviewIntegrationContractV2, "--cwd", repo, "--lineage", targetEvidenceLineage,
		"--target", snapshot.Identity, "--projection", "workspace", "--target-evidence", "garbage", "--consent", "relay",
	}, &output)
	if err == nil {
		t.Fatalf("START accepted malformed evidence: %s", output.String())
	}
	if failure := decodeReviewFailureMap(t, output.Bytes()); failure["code"] != "invalid_request" {
		t.Fatalf("code = %v", failure["code"])
	}
}

func TestReviewNegotiatedStartCommandCarriesTargetEvidence(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	writeReviewStartCandidate(t, repo, "scripts/deploy.sh", "echo deploy\n", 0o755)
	snapshot := workspaceCurrentChangesSnapshot(t, repo)

	command := reviewNegotiatedStartCommand(snapshot, "claude-code")
	const flag = " --target-evidence "
	index := strings.Index(command, flag)
	if index < 0 {
		t.Fatalf("command lacks --target-evidence: %q", command)
	}
	token := command[index+len(flag):]
	if end := strings.Index(token, " "); end >= 0 {
		token = token[:end]
	}
	evidence, err := parseReviewTargetEvidenceToken(token)
	if err != nil {
		t.Fatalf("parse %q: %v", token, err)
	}
	if evidence.Kind != string(snapshot.Kind) ||
		evidence.Projection != string(facadeProjection(snapshot.Projection)) ||
		evidence.BaseTree != snapshot.BaseTree ||
		evidence.CandidateTree != snapshot.CandidateTree ||
		evidence.PathsDigest != snapshot.PathsDigest {
		t.Fatalf("evidence %#v does not match snapshot %#v", evidence, snapshot)
	}
	if evidence.identity() != snapshot.Identity {
		t.Fatalf("evidence identity %q, want %q", evidence.identity(), snapshot.Identity)
	}
}

func TestReviewConsentStaleMarkerRecordsMovedConsentRefusal(t *testing.T) {
	repo, question := reviewTargetEvidenceRelaySetup(t)
	moveTargetEvidenceCandidate(t, repo)
	if err := RunReview(invocationArgs(t, question.Choices[0].Invocation), &bytes.Buffer{}); err == nil {
		t.Fatal("granted answer started on a moved candidate")
	}
	marker, ok, err := readReviewConsentStaleMarker(repo)
	if err != nil || !ok {
		t.Fatalf("stale marker ok=%v err=%v", ok, err)
	}
	if marker.Schema != "lsh.review-consent-stale-marker/v1" ||
		marker.RefusedTargetIdentity != question.TargetIdentity || marker.LastRefusedAt.IsZero() {
		t.Fatalf("stale marker = %#v", marker)
	}
}

func TestReviewConsentStaleMarkerSkipsNonConsentStale(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	writeReviewStartCandidate(t, repo, "scripts/deploy.sh", "echo deploy\n", 0o755)
	snapshot := workspaceCurrentChangesSnapshot(t, repo)
	token := formatReviewTargetEvidence(snapshot)
	moveTargetEvidenceCandidate(t, repo)

	err := RunReview([]string{
		"start", "--contract", ReviewIntegrationContractV2, "--cwd", repo, "--lineage", targetEvidenceLineage,
		"--target", snapshot.Identity, "--projection", "workspace", "--target-evidence", token,
	}, &bytes.Buffer{})
	if err == nil {
		t.Fatal("START accepted a moved candidate")
	}
	if _, ok, err := readReviewConsentStaleMarker(repo); err != nil || ok {
		t.Fatalf("stale marker ok=%v err=%v, want absent", ok, err)
	}
}

func TestReviewNegotiatedStaleIdentityOnlyDriftStopsInsteadOfRetrying(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	writeReviewStartCandidate(t, repo, "scripts/deploy.sh", "echo deploy\n", 0o755)
	snapshot := workspaceCurrentChangesSnapshot(t, repo)

	honest := reviewtransaction.IdentityForComponents(snapshot.Kind, facadeProjection(snapshot.Projection),
		snapshot.BaseTree, snapshot.CandidateTree, snapshot.PathsDigest)
	corrupted := snapshot
	corrupted.Identity = "sha256:" + strings.Repeat("9", 64)
	token := formatReviewTargetEvidence(corrupted)

	err := reviewNegotiatedStaleTargetRefusal(honest, token, corrupted, reviewConsentModeGranted, repo)
	if err == nil {
		t.Fatal("identity-only drift was not refused")
	}
	var preflight *reviewIntegrationPreflightError
	if !errors.As(err, &preflight) {
		t.Fatalf("refusal %T is not a preflight error", err)
	}
	reason := preflight.classification()
	if reason.Code != "stale_target_identity" || reason.NextAction != "stop" || !reason.RetrySafeFalse {
		t.Fatalf("classification = %#v", reason)
	}
	if !strings.Contains(err.Error(), "derivation defect") {
		t.Fatalf("refusal %q does not name a derivation defect", err.Error())
	}
	if _, ok, err := readReviewConsentStaleMarker(repo); err != nil || ok {
		t.Fatalf("stale marker ok=%v err=%v, want absent", ok, err)
	}
}
