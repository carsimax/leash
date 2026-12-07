package cli

import (
	"bytes"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// A candidate declined at START and then gated with reviews disabled must
// produce output byte-identical to the same candidate never declined: a
// decline leaves no durable trace.
func TestCandidateDecline_UnmanagedDelivery_ByteIdenticalToDisabled(t *testing.T) {
	const (
		candidatePath     = "scripts/deploy.sh"
		candidateContents = "#!/bin/sh\necho deploy\n"
		lineage           = "review-decline-downgrade-byte-identical"
	)

	reviewEnabledHome(t)
	declinedRepo := initReviewCLIRepo(t)
	stubReviewConsole(t, false, "")
	writeReviewStartCandidate(t, declinedRepo, candidatePath, candidateContents, 0o644)
	question := decodeConsentQuestion(t, runConsentRelayStart(t, boundNegotiatedStartArgs(t, []string{
		"start", "--contract", ReviewIntegrationContractV2, "--cwd", declinedRepo,
		"--lineage", lineage, "--consent", "relay",
	})).Bytes())
	// Choice 0 grants consent; choice 1 declines it.
	declineOutput := runConsentRelayStart(t, invocationArgs(t, question.Choices[1].Invocation))
	var declined ReviewFacadeStartResult
	decodeStrictReviewJSON(t, declineOutput.Bytes(), &declined)
	if declined.Action != "declined" {
		t.Fatalf("decline did not record: %#v", declined)
	}
	runReviewCLIGit(t, declinedRepo, "add", candidatePath)
	disableReviewForClone(t, declinedRepo)

	// A second HOME stays current for the gates below, as it always has.
	reviewEnabledHome(t)
	controlRepo := initReviewCLIRepo(t)
	writeReviewStartCandidate(t, controlRepo, candidatePath, candidateContents, 0o644)
	runReviewCLIGit(t, controlRepo, "add", candidatePath)
	disableReviewForClone(t, controlRepo)

	gate := func(repo string) []byte {
		var buf bytes.Buffer
		err := RunReviewFacadeValidate([]string{"--cwd", repo, "--gate", string(reviewtransaction.GatePreCommit)}, &buf)
		assertDisabledUnmanagedGate(t, err, buf.Bytes())
		return buf.Bytes()
	}
	declinedGate := gate(declinedRepo)
	controlGate := gate(controlRepo)
	if !bytes.Equal(declinedGate, controlGate) {
		t.Fatalf("declined candidate's disabled-unmanaged output is not byte-identical to a never-declined candidate's:\ndeclined:\n%s\ncontrol:\n%s", declinedGate, controlGate)
	}
}
