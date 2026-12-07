package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewerprovider"
	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// providerTestAdapter is a reviewer provider that answers every invocation
// with a canned payload.
type providerTestAdapter struct {
	raw []byte
}

func (adapter providerTestAdapter) Review(context.Context, reviewerprovider.Invocation) ([]byte, error) {
	return adapter.raw, nil
}

// providerTestAdapterFunc lets a plain function act as a reviewer provider.
type providerTestAdapterFunc func(context.Context, reviewerprovider.Invocation) ([]byte, error)

func (review providerTestAdapterFunc) Review(ctx context.Context, invocation reviewerprovider.Invocation) ([]byte, error) {
	return review(ctx, invocation)
}

// stubClaudeProviderResult makes every Claude Code role execution answer raw
// without spawning a reviewer; any other runtime is unexpected.
func stubClaudeProviderResult(t *testing.T, raw []byte) {
	t.Helper()
	saved := reviewProviderAdapterFor
	reviewProviderAdapterFor = func(_ reviewerprovider.Contract, agent model.AgentID) (reviewerprovider.Adapter, error) {
		if agent == model.AgentClaudeCode {
			return providerTestAdapter{raw: raw}, nil
		}
		return nil, errors.New("unexpected runtime")
	}
	t.Cleanup(func() { reviewProviderAdapterFor = saved })
}

// reviewProviderRequestHashForTest extracts the refuter request hash from the
// prompt a provider received: the JSON between the Input and Output schema
// sections.
func reviewProviderRequestHashForTest(t *testing.T, prompt []byte) string {
	t.Helper()
	_, afterInput, found := strings.Cut(string(prompt), "\n\nInput:\n")
	if !found {
		t.Fatalf("provider prompt does not contain input: %s", prompt)
	}
	input, _, found := strings.Cut(afterInput, "\n\nOutput schema:\n")
	if !found {
		t.Fatalf("provider prompt does not contain output schema: %s", prompt)
	}
	var request reviewProviderRefuterRequest
	if err := json.Unmarshal([]byte(input), &request); err != nil {
		t.Fatal(err)
	}
	if request.RequestHash == "" {
		t.Fatal("provider refuter request hash is empty")
	}
	return request.RequestHash
}

// providerTargetedValidationPayload is a targeted validator answer that
// passes both checks for request.
func providerTargetedValidationPayload(t *testing.T, request reviewtransaction.TargetedValidationRequest) []byte {
	t.Helper()
	payload, err := json.Marshal(facadeValidationResult{
		TargetedValidationRequestHash: request.RequestHash,
		CorrectionTargetIdentity:      request.CorrectionTargetIdentity,
		OriginalCriteria:              facadeValidationCheck{Passed: true, Evidence: []string{"original criteria passed"}},
		CorrectionRegression:          facadeValidationCheck{Passed: true, Evidence: []string{"correction regression passed"}},
		FollowUps:                     []reviewtransaction.FollowUp{},
	})
	if err != nil {
		t.Fatal(err)
	}
	return payload
}

// corroborateRefuterClaimsForTest submits the single refuter batch a
// reviewing lineage needs once every lens holds a severe candidate-caused
// finding, corroborating every claim, and returns the terminal closure. When
// the lineage has already left reviewing and its runtime has no deterministic
// refuter, the last capture closed it and the zero result is returned.
func corroborateRefuterClaimsForTest(t *testing.T, repo, lineage string) reviewLastEventClosureResult {
	t.Helper()
	root, err := reviewtransaction.SnapshotBuilder{Repo: repo}.ResolveRepositoryRoot(t.Context())
	if err != nil {
		t.Fatalf("resolve refuter repository root: %v", err)
	}
	store, record, err := discoverCompactFacadeReview(t.Context(), root, lineage, false)
	if err != nil {
		t.Fatalf("discover refuter authority: %v", err)
	}
	state := record.State
	if state.State != reviewtransaction.StateReviewing && !reviewProviderRefutesDeterministic(state.RuntimeAgent) {
		return reviewLastEventClosureResult{}
	}
	request, err := reviewProviderNewRefuterRequest(t.Context(), root, store.Dir, state, state.CapturePhaseRevision)
	if err != nil {
		t.Fatalf("build required refuter request: %v", err)
	}
	outcomes := make([]facadeRefuterOutcome, 0, len(request.Claims))
	for _, claim := range request.Claims {
		outcomes = append(outcomes, facadeRefuterOutcome{
			FindingID: claim.FindingID,
			Outcome:   reviewtransaction.OutcomeCorroborated,
			ProofRefs: []string{"independent reproduction of " + claim.FindingID},
		})
	}
	raw, err := json.Marshal(facadeRefuterResult{RequestHash: request.RequestHash, Results: outcomes})
	if err != nil {
		t.Fatal(err)
	}
	stubClaudeProviderResult(t, raw)

	var output bytes.Buffer
	args := []string{
		"capture-refuter",
		"--cwd", root,
		"--lineage", lineage,
		"--target", state.InitialSnapshot.Identity,
		"--expected-revision", state.CapturePhaseRevision,
		"--agent", "claude-code",
		"--execute=true",
	}
	if err := RunReview(args, &output); err != nil {
		t.Fatalf("capture corroborating refuter: %v\n%s", err, output.String())
	}
	var closure reviewLastEventClosureResult
	decodeStrictReviewJSON(t, output.Bytes(), &closure)
	return closure
}
