package cli

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// k13NextTransitionRepoRoot is the repository root the pure routing tests pin
// on the status before building a transition.
const k13NextTransitionRepoRoot = "/review-next-transition-repo"

// k13Hash is a sha256-shaped identity made of one repeated character.
func k13Hash(c string) string {
	return "sha256:" + strings.Repeat(c, 64)
}

// k13Tree is a git-tree-shaped id made of one repeated character.
func k13Tree(c string) string {
	return strings.Repeat(c, 40)
}

// k13RecoveryAuthorizationText spells the recovery authorization document
// without a successor line.
func k13RecoveryAuthorizationText(lineage, revision, target, actor, reason string) string {
	return strings.Join([]string{
		"lsh.review-recovery-authorization/v1",
		"predecessor_lineage=" + lineage,
		"predecessor_revision=" + revision,
		"target_identity=" + target,
		"actor=" + actor,
		"reason=" + reason,
	}, "\n")
}

// nextTransitionTestCaptureContext builds the frozen capture context of a
// reviewing status with one modified path.
func nextTransitionTestCaptureContext(t *testing.T, status ReviewTargetStatusResult, lenses []string) *reviewCaptureContext {
	t.Helper()
	frozen := reviewtransaction.FrozenCandidateContext{
		BaseTree:      k13Tree("c"),
		CandidateTree: k13Tree("d"),
		ChangedPathManifest: []reviewtransaction.ChangedPathManifestEntry{{
			Path:    "tracked.txt",
			Status:  "M",
			OldMode: "100644",
			NewMode: "100644",
		}},
	}
	state := reviewtransaction.CompactState{
		LineageID: status.Authority.LineageID,
		InitialSnapshot: reviewtransaction.Snapshot{
			Identity:      status.TargetIdentity,
			BaseTree:      k13Tree("c"),
			CandidateTree: k13Tree("d"),
			Paths:         []string{"tracked.txt"},
		},
		SelectedLenses: append([]string(nil), lenses...),
	}
	captureContext, err := newReviewCaptureContext(state, status.Authority.Revision, frozen)
	if err != nil {
		t.Fatalf("capture context: %v", err)
	}
	return captureContext
}

func TestReviewNextTransitionStateTable(t *testing.T) {
	t.Parallel()

	build := func(applicability reviewtransaction.TargetApplicability, state reviewtransaction.State, action reviewtransaction.TargetStatusAction, replayability reviewtransaction.Replayability) ReviewTargetStatusResult {
		return ReviewTargetStatusResult{
			Applicability:  applicability,
			Action:         action,
			Replayability:  replayability,
			TargetIdentity: k13Hash("b"),
			Candidates:     []string{"first", "second"},
			Authority: &ReviewTargetStatusAuthority{
				LineageID: "review-next-transition",
				Revision:  k13Hash("a"),
				State:     state,
			},
			Frozen: &ReviewTargetStatusFrozen{Tier: reviewtransaction.RiskMedium},
			Projection: ReviewTargetStatusProjection{
				Projection:           reviewtransaction.ProjectionWorkspace,
				BaseTree:             k13Tree("c"),
				CurrentCandidateTree: k13Tree("d"),
			},
		}
	}
	unreviewed := build(reviewtransaction.TargetApplicabilityUnrelated, "", reviewtransaction.TargetStatusActionStart, reviewtransaction.ReplayabilityNotReplayable)
	reliability := []string{reviewtransaction.LensReliability}

	cases := []struct {
		name      string
		status    ReviewTargetStatusResult
		lenses    []string
		artifacts []ReviewTransitionArtifact
		wantKind  string
		wantOp    string
	}{
		{name: "unreviewed workspace", status: unreviewed, wantKind: reviewNextTransitionExecute, wantOp: "review.start"},
		{name: "unreviewed staged", status: unreviewed, wantKind: reviewNextTransitionExecute, wantOp: "review.start"},
		{name: "unreviewed base ref", status: unreviewed, wantKind: reviewNextTransitionExecute, wantOp: "review.start"},
		{name: "unreviewed overlay", status: unreviewed, wantKind: reviewNextTransitionExecute, wantOp: "review.start"},
		{
			name:     "reviewing low partial",
			status:   build(reviewtransaction.TargetApplicabilityCurrent, reviewtransaction.StateReviewing, "", reviewtransaction.ReplayabilityNotReplayable),
			lenses:   reliability,
			wantKind: reviewNextTransitionCollect,
		},
		{
			name:      "reviewing all captured",
			status:    build(reviewtransaction.TargetApplicabilityCurrent, reviewtransaction.StateReviewing, "", reviewtransaction.ReplayabilityNotReplayable),
			lenses:    reliability,
			artifacts: []ReviewTransitionArtifact{{}},
			wantKind:  reviewNextTransitionStop,
		},
		{
			name:     "reviewing high partial",
			status:   build(reviewtransaction.TargetApplicabilityCurrent, reviewtransaction.StateReviewing, "", reviewtransaction.ReplayabilityNotReplayable),
			lenses:   reliability,
			wantKind: reviewNextTransitionCollect,
		},
		{
			name:     "correction required without provider request",
			status:   build(reviewtransaction.TargetApplicabilityCurrent, reviewtransaction.StateCorrectionRequired, "", reviewtransaction.ReplayabilityNotReplayable),
			wantKind: reviewNextTransitionStop,
		},
		{
			name:     "unchanged corrected authority",
			status:   build(reviewtransaction.TargetApplicabilityCurrent, reviewtransaction.StateCorrectionRequired, reviewtransaction.TargetStatusActionStop, reviewtransaction.ReplayabilityManualActionRequired),
			wantKind: reviewNextTransitionStop,
		},
		{
			name:     "validating",
			status:   build(reviewtransaction.TargetApplicabilityCurrent, reviewtransaction.StateValidating, "", reviewtransaction.ReplayabilityNotReplayable),
			wantKind: reviewNextTransitionStop,
		},
		{
			name:     "reviewing without selected lenses is terminal",
			status:   build(reviewtransaction.TargetApplicabilityCurrent, reviewtransaction.StateReviewing, "", reviewtransaction.ReplayabilityStatusRequired),
			wantKind: reviewNextTransitionStop,
		},
		{
			name:     "approved authority is terminal",
			status:   build(reviewtransaction.TargetApplicabilityCurrent, reviewtransaction.StateApproved, reviewtransaction.TargetStatusActionValidate, reviewtransaction.ReplayabilityNotReplayable),
			wantKind: reviewNextTransitionStop,
		},
		{
			name:     "invalidated",
			status:   build(reviewtransaction.TargetApplicabilityCurrent, reviewtransaction.StateInvalidated, reviewtransaction.TargetStatusActionRecover, reviewtransaction.ReplayabilityManualActionRequired),
			wantKind: reviewNextTransitionExecute,
			wantOp:   "review.recover",
		},
		{
			name:     "escalated unchanged",
			status:   build(reviewtransaction.TargetApplicabilityCurrent, reviewtransaction.StateEscalated, reviewtransaction.TargetStatusActionStop, reviewtransaction.ReplayabilityManualActionRequired),
			wantKind: reviewNextTransitionStop,
		},
		{
			name:     "ambiguous",
			status:   build(reviewtransaction.TargetApplicabilityAmbiguous, "", reviewtransaction.TargetStatusActionSelectLineage, reviewtransaction.ReplayabilityStatusRequired),
			wantKind: reviewNextTransitionCollect,
		},
		{
			name:     "corrupt",
			status:   build(reviewtransaction.TargetApplicabilityCorrupted, "", reviewtransaction.TargetStatusActionRepairAuthority, reviewtransaction.ReplayabilityManualActionRequired),
			wantKind: reviewNextTransitionStop,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			status := tc.status
			input := reviewNextTransitionInput{}
			if status.Authority.State == reviewtransaction.StateReviewing {
				input.RepositoryContext = "rctx1_" + strings.Repeat("d", 64)
				input.CaptureContext = nextTransitionTestCaptureContext(t, status, tc.lenses)
			}
			if status.Action == reviewtransaction.TargetStatusActionRecover {
				input = reviewNextTransitionInput{
					Successor:     "review-next-successor",
					Reason:        "authorized recovery",
					Actor:         "maintainer",
					Authorization: k13RecoveryAuthorizationText("review-next-transition", k13Hash("a"), k13Hash("b"), "maintainer", "authorized recovery"),
				}
			}
			status.repositoryRoot = k13NextTransitionRepoRoot

			got := newReviewNextTransition(status, tc.lenses, tc.artifacts, nil, input)
			if tc.wantKind == "" {
				if !reflect.DeepEqual(got, ReviewNextTransition{}) {
					t.Fatalf("transition = %#v, want none", got)
				}
				return
			}
			if got.Kind != tc.wantKind {
				t.Fatalf("kind = %q (%s), want %q", got.Kind, got.ReasonCode, tc.wantKind)
			}
			if got.Execute != nil && got.Execute.Operation != tc.wantOp {
				t.Fatalf("operation = %q, want %q", got.Execute.Operation, tc.wantOp)
			}
			if err := got.Validate(); err != nil {
				t.Fatalf("transition does not validate: %v", err)
			}
			if got.Kind == reviewNextTransitionStop && (got.Execute != nil || got.Collect != nil) {
				t.Fatalf("stop transition carries a command or a collection: %#v", got)
			}
		})
	}
}

func TestReviewNextTransitionDefaultWorkspaceOverlayCollectsTargetBeforeAuthorization(t *testing.T) {
	status := ReviewTargetStatusResult{
		Applicability:           reviewtransaction.TargetApplicabilityCurrent,
		Action:                  reviewtransaction.TargetStatusActionRecover,
		ActionDisposition:       reviewtransaction.RecoveryEscalated,
		TargetIdentity:          k13Hash("b"),
		AuthorityTargetIdentity: k13Hash("a"),
		Authority: &ReviewTargetStatusAuthority{
			LineageID: "review-overlay",
			Revision:  k13Hash("c"),
			State:     reviewtransaction.StateEscalated,
		},
		Projection: ReviewTargetStatusProjection{
			Kind:       reviewtransaction.TargetBaseWorkspaceOverlay,
			Projection: reviewtransaction.ProjectionWorkspace,
		},
	}
	input := reviewNextTransitionInput{
		Successor: "review-overlay-successor",
		Reason:    "recover workspace overlay",
		Actor:     "maintainer",
		Selector: &reviewTransitionSelector{
			Kind:       reviewtransaction.TargetBaseWorkspaceOverlay,
			Projection: reviewtransaction.ProjectionWorkspace,
			BaseRef:    "main",
			Recovery: &reviewtransaction.Target{
				Kind:       reviewtransaction.TargetBaseWorkspaceOverlay,
				Projection: reviewtransaction.ProjectionWorkspace,
				BaseRef:    "main",
			},
		},
	}
	input.Authorization = reviewTransitionRecoveryAuthorization(
		reviewTransitionBinding(status.Authority, status.TargetIdentity, ""),
		input.Successor, input.Actor, input.Reason,
	)
	status.repositoryRoot = k13NextTransitionRepoRoot

	got := newReviewNextTransition(status, nil, nil, nil, input)
	if got.Kind != reviewNextTransitionCollect {
		t.Fatalf("kind = %q (%s), want collect", got.Kind, got.ReasonCode)
	}
	if got.ReasonCode != "recovery_target_unrepresentable" {
		t.Fatalf("reason = %q, want recovery_target_unrepresentable", got.ReasonCode)
	}
	if got.Collect == nil || len(got.Collect.Inputs) != 1 || got.Collect.Inputs[0].Name != "recovery_target_selector" {
		t.Fatalf("collection = %#v, want one recovery_target_selector input", got.Collect)
	}
}

func TestReviewTransitionArgumentToken(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		status     ReviewTargetStatusResult
		input      reviewNextTransitionInput
		wantTokens map[string]string
	}{
		{
			name: "fresh start token",
			status: ReviewTargetStatusResult{
				Applicability:  reviewtransaction.TargetApplicabilityUnrelated,
				TargetIdentity: k13Hash("b"),
				Projection:     ReviewTargetStatusProjection{Projection: reviewtransaction.ProjectionWorkspace},
			},
			input: reviewNextTransitionInput{StartLineage: "review-token-start"},
			wantTokens: map[string]string{
				"target":  "--target=" + k13Hash("b"),
				"lineage": "--lineage=review-token-start",
			},
		},
		{
			name: "recovery token",
			status: ReviewTargetStatusResult{
				Applicability:  reviewtransaction.TargetApplicabilityCurrent,
				Action:         reviewtransaction.TargetStatusActionRecover,
				TargetIdentity: k13Hash("b"),
				Authority: &ReviewTargetStatusAuthority{
					LineageID: "review-token",
					Revision:  k13Hash("a"),
					State:     reviewtransaction.StateInvalidated,
				},
				Frozen:     &ReviewTargetStatusFrozen{Tier: reviewtransaction.RiskMedium},
				Projection: ReviewTargetStatusProjection{Projection: reviewtransaction.ProjectionWorkspace},
			},
			input: reviewNextTransitionInput{
				Successor:     "review-token-successor",
				Reason:        "authorized recovery",
				Actor:         "maintainer",
				Authorization: k13RecoveryAuthorizationText("review-token", k13Hash("a"), k13Hash("b"), "maintainer", "authorized recovery"),
			},
			wantTokens: map[string]string{
				"predecessor-lineage": "--predecessor-lineage=review-token",
				"successor-lineage":   "--successor-lineage=review-token-successor",
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			status := tc.status
			status.repositoryRoot = k13NextTransitionRepoRoot
			got := newReviewNextTransition(status, nil, nil, nil, tc.input)
			if got.Kind != reviewNextTransitionExecute || got.Execute == nil {
				t.Fatalf("transition = %#v, want execute", got)
			}
			seen := map[string]bool{}
			for _, argument := range got.Execute.Arguments {
				if want, ok := tc.wantTokens[argument.Name]; ok {
					seen[argument.Name] = true
					if argument.Token != want {
						t.Fatalf("argument %q token = %q, want %q", argument.Name, argument.Token, want)
					}
				}
				if strings.TrimSpace(argument.Token) == "" {
					t.Fatalf("argument %q has a blank token", argument.Name)
				}
			}
			for name := range tc.wantTokens {
				if !seen[name] {
					t.Fatalf("execute arguments lack %q: %#v", name, got.Execute.Arguments)
				}
			}
			for _, precondition := range got.Execute.Preconditions {
				if precondition.Token != "" {
					t.Fatalf("precondition %q carries token %q", precondition.Name, precondition.Token)
				}
			}
		})
	}
}

func TestReviewCaptureTransitionArgumentToken(t *testing.T) {
	t.Parallel()

	status := ReviewTargetStatusResult{
		Applicability:  reviewtransaction.TargetApplicabilityCurrent,
		TargetIdentity: k13Hash("b"),
		Authority: &ReviewTargetStatusAuthority{
			LineageID: "review-capture",
			Revision:  k13Hash("a"),
			State:     reviewtransaction.StateReviewing,
		},
		Frozen:     &ReviewTargetStatusFrozen{Tier: reviewtransaction.RiskMedium},
		Projection: ReviewTargetStatusProjection{Projection: reviewtransaction.ProjectionWorkspace},
	}
	lenses := []string{reviewtransaction.LensReliability}
	status.repositoryRoot = k13NextTransitionRepoRoot
	input := reviewNextTransitionInput{CaptureContext: nextTransitionTestCaptureContext(t, status, lenses)}

	got := newReviewNextTransition(status, lenses, nil, nil, input)
	if got.Kind != reviewNextTransitionCollect || got.Collect == nil || len(got.Collect.Inputs) != 1 {
		t.Fatalf("transition = %#v, want one collect input", got)
	}
	for _, argument := range got.Collect.Inputs[0].Arguments {
		if strings.TrimSpace(argument.Token) == "" {
			t.Fatalf("collect argument %q has a blank token", argument.Name)
		}
	}
}

func TestNewReviewNextTransitionEscalatedRouting(t *testing.T) {
	t.Parallel()

	unchanged := k13Hash("b")
	changed := k13Hash("e")
	base := func(target, authorityTarget string) ReviewTargetStatusResult {
		return ReviewTargetStatusResult{
			Applicability:           reviewtransaction.TargetApplicabilityCurrent,
			Action:                  reviewtransaction.TargetStatusActionRecover,
			Replayability:           reviewtransaction.ReplayabilityManualActionRequired,
			TargetIdentity:          target,
			AuthorityTargetIdentity: authorityTarget,
			Authority: &ReviewTargetStatusAuthority{
				LineageID: "review-escalated",
				Revision:  k13Hash("a"),
				State:     reviewtransaction.StateEscalated,
			},
			Frozen: &ReviewTargetStatusFrozen{Tier: reviewtransaction.RiskMedium},
			Projection: ReviewTargetStatusProjection{
				Projection:           reviewtransaction.ProjectionWorkspace,
				BaseTree:             k13Tree("c"),
				CurrentCandidateTree: k13Tree("d"),
			},
			repositoryRoot: k13NextTransitionRepoRoot,
		}
	}
	recoveryInput := func(target string) reviewNextTransitionInput {
		return reviewNextTransitionInput{
			Successor:     "review-escalated-successor",
			Reason:        "authorized recovery",
			Actor:         "maintainer",
			Authorization: k13RecoveryAuthorizationText("review-escalated", k13Hash("a"), target, "maintainer", "authorized recovery"),
		}
	}
	requireEscalatedRecovery := func(t *testing.T, got ReviewNextTransition) {
		t.Helper()
		if got.Kind != reviewNextTransitionExecute || got.Execute == nil || got.Execute.Operation != "review.recover" {
			t.Fatalf("transition = %#v, want review.recover", got)
		}
		arguments, err := reviewTransitionArgumentMap(got.Execute.Arguments)
		if err != nil {
			t.Fatalf("argument map: %v", err)
		}
		if arguments["disposition"] != string(reviewtransaction.RecoveryEscalated) {
			t.Fatalf("disposition = %q, want escalated", arguments["disposition"])
		}
	}

	t.Run("changed target routes to recovery with disposition forced to escalated", func(t *testing.T) {
		got := newReviewNextTransition(base(changed, unchanged), nil, nil, nil, recoveryInput(changed))
		requireEscalatedRecovery(t, got)
		if err := got.Validate(); err != nil {
			t.Fatalf("transition does not validate: %v", err)
		}
	})

	t.Run("unchanged target without a selector still routes to recovery (accounting-only edge)", func(t *testing.T) {
		got := newReviewNextTransition(base(unchanged, unchanged), nil, nil, nil, recoveryInput(unchanged))
		requireEscalatedRecovery(t, got)
	})

	t.Run("unchanged target with a selector still stops via the generic recovery_scope_unchanged guard", func(t *testing.T) {
		input := reviewNextTransitionInput{Selector: &reviewTransitionSelector{
			Recovery: &reviewtransaction.Target{Kind: reviewtransaction.TargetCurrentChanges},
		}}
		got := newReviewNextTransition(base(unchanged, unchanged), nil, nil, nil, input)
		if got.Kind != reviewNextTransitionStop || got.Execute != nil || got.Collect != nil {
			t.Fatalf("transition = %#v, want a bare stop", got)
		}
		if got.ReasonCode != "recovery_scope_unchanged" {
			t.Fatalf("reason = %q, want recovery_scope_unchanged", got.ReasonCode)
		}
	})
}

func TestReviewRecoveryCollectionSameTargetSelectorGuard(t *testing.T) {
	t.Parallel()

	status := ReviewTargetStatusResult{
		Applicability: reviewtransaction.TargetApplicabilityCurrent,
		Action:        reviewtransaction.TargetStatusActionRecover,
		Replayability: reviewtransaction.ReplayabilityManualActionRequired,
		Authority: &ReviewTargetStatusAuthority{
			LineageID: "same-target-selector",
			Revision:  k13Hash("a"),
			State:     reviewtransaction.StateInvalidated,
		},
		TargetIdentity:          k13Hash("b"),
		AuthorityTargetIdentity: k13Hash("b"),
		ActionDisposition:       reviewtransaction.RecoveryInvalidated,
		Frozen:                  &ReviewTargetStatusFrozen{Tier: reviewtransaction.RiskMedium},
		Projection:              ReviewTargetStatusProjection{Projection: reviewtransaction.ProjectionWorkspace},
	}

	cases := []struct {
		name       string
		kind       reviewtransaction.TargetKind
		wantKind   string
		wantReason string
	}{
		{"invalidated current changes executes native recovery", reviewtransaction.TargetCurrentChanges, reviewNextTransitionExecute, "recovery_authorized"},
		{"unchanged base diff stops", reviewtransaction.TargetBaseDiff, reviewNextTransitionStop, "recovery_scope_unchanged"},
		{"unchanged workspace overlay stops", reviewtransaction.TargetBaseWorkspaceOverlay, reviewNextTransitionStop, "recovery_scope_unchanged"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			recovery := reviewtransaction.Target{Kind: tc.kind}
			got := newReviewNextTransition(status, nil, nil, nil, reviewNextTransitionInput{
				Selector:  &reviewTransitionSelector{Recovery: &recovery},
				Successor: "native-successor",
			})
			if got.Kind != tc.wantKind || got.ReasonCode != tc.wantReason {
				t.Fatalf("transition = %s/%s, want %s/%s", got.Kind, got.ReasonCode, tc.wantKind, tc.wantReason)
			}
			if tc.wantKind != reviewNextTransitionExecute {
				return
			}
			if err := got.Validate(); err != nil {
				t.Fatalf("native recovery does not validate: %v", err)
			}
			if len(got.Execute.Arguments) != 4 {
				t.Fatalf("native recovery arguments = %#v, want 4", got.Execute.Arguments)
			}

			// validate rebuilds the transition so tokens and command follow the
			// arguments, leaving only argument semantics to be judged.
			validate := func(arguments []ReviewTransitionArgument) error {
				return reviewExecuteTransition(got.ReasonCode, got.Execute.Operation, arguments, got.Execute.Preconditions, got.Execute.Binding, nil).Validate()
			}
			core := func() []ReviewTransitionArgument { return slices.Clone(got.Execute.Arguments) }

			for _, extra := range []ReviewTransitionArgument{
				{Name: "actor", Value: "maintainer"},
				{Name: "reason", Value: "partial"},
				{Name: "maintainer-authorization", Value: "wrong"},
				{Name: "extra", Value: "extraneous"},
			} {
				if err := validate(append(core(), extra)); err == nil {
					t.Fatalf("partial or extraneous argument %q was accepted", extra.Name)
				}
			}

			explicit := append(core(),
				ReviewTransitionArgument{Name: "actor", Value: "maintainer"},
				ReviewTransitionArgument{Name: "reason", Value: "compatibility"},
				ReviewTransitionArgument{Name: "maintainer-authorization", Value: reviewTransitionRecoveryAuthorization(got.Execute.Binding, "", "maintainer", "compatibility")},
			)
			if err := validate(explicit); err != nil {
				t.Fatalf("seven-argument compatibility form rejected: %v", err)
			}
			for _, value := range []string{"", "wrong"} {
				mutated := setSelectorTransitionArgument(slices.Clone(explicit), "maintainer-authorization", value)
				if err := validate(mutated); err == nil {
					t.Fatalf("maintainer-authorization %q was accepted", value)
				}
			}

			for _, replacement := range []struct{ name, value string }{
				{"predecessor-lineage", "wrong"},
				{"expected-predecessor-revision", "wrong"},
				{"successor-lineage", "same-target-selector"},
				{"disposition", "wrong"},
			} {
				mutated := setSelectorTransitionArgument(core(), replacement.name, replacement.value)
				if err := validate(mutated); err == nil {
					t.Fatalf("%s = %q was accepted", replacement.name, replacement.value)
				}
			}
		})
	}
}

// k13ReviewingStatus is a reviewing status of the given lineage.
func k13ReviewingStatus(lineage string) ReviewTargetStatusResult {
	return ReviewTargetStatusResult{
		Applicability:  reviewtransaction.TargetApplicabilityCurrent,
		Replayability:  reviewtransaction.ReplayabilityNotReplayable,
		TargetIdentity: k13Hash("b"),
		Authority: &ReviewTargetStatusAuthority{
			LineageID: lineage,
			Revision:  k13Hash("a"),
			State:     reviewtransaction.StateReviewing,
		},
		Frozen: &ReviewTargetStatusFrozen{Tier: reviewtransaction.RiskMedium},
		Projection: ReviewTargetStatusProjection{
			Projection:           reviewtransaction.ProjectionWorkspace,
			BaseTree:             k13Tree("c"),
			CurrentCandidateTree: k13Tree("d"),
		},
	}
}

// k13ReviewingCollect builds the collect transition of a reviewing status with
// the reliability lens.
func k13ReviewingCollect(t *testing.T, status ReviewTargetStatusResult) ReviewNextTransition {
	t.Helper()
	lenses := []string{reviewtransaction.LensReliability}
	status.repositoryRoot = k13NextTransitionRepoRoot
	input := reviewNextTransitionInput{CaptureContext: nextTransitionTestCaptureContext(t, status, lenses)}
	return newReviewNextTransition(status, lenses, nil, nil, input)
}

// k13MarshalTransition encodes a transition for schema validation.
func k13MarshalTransition(t *testing.T, transition ReviewNextTransition) []byte {
	t.Helper()
	payload, err := json.Marshal(transition)
	if err != nil {
		t.Fatalf("encode transition: %v", err)
	}
	return payload
}

func TestReviewNextTransitionCollectArgumentsValidateAgainstPublishedSchema(t *testing.T) {
	got := k13ReviewingCollect(t, k13ReviewingStatus("review-schema"))
	if got.Kind != reviewNextTransitionCollect || got.Collect == nil || len(got.Collect.Inputs) != 1 {
		t.Fatalf("transition = %#v, want one collect input", got)
	}
	if got.Collect.Inputs[0].CaptureOperation != reviewCaptureResultCaptureOperation {
		t.Fatalf("capture operation = %q", got.Collect.Inputs[0].CaptureOperation)
	}
	validateAgainstPublishedNextTransitionSchemaV5(t, k13MarshalTransition(t, got))
}

func TestReviewNextTransitionCollectContextValidatesAgainstPublishedSchema(t *testing.T) {
	got := k13ReviewingCollect(t, k13ReviewingStatus("review-context-schema"))
	if got.Collect == nil || len(got.Collect.Inputs) != 1 {
		t.Fatalf("transition = %#v, want one collect input", got)
	}
	input := got.Collect.Inputs[0]
	if input.ArtifactSubject == nil {
		t.Fatal("collect input has no artifact subject")
	}
	if input.ChangedPathManifest != nil {
		t.Fatalf("collect input still inlines the changed path manifest: %#v", *input.ChangedPathManifest)
	}
	validateAgainstPublishedNextTransitionSchemaV5(t, k13MarshalTransition(t, got))
}

func TestReviewNextTransitionRecoverySelectorArgumentsValidateAgainstPublishedSchema(t *testing.T) {
	t.Run("authorized recovery selector executes and validates", func(t *testing.T) {
		status := ReviewTargetStatusResult{
			Applicability:           reviewtransaction.TargetApplicabilityCurrent,
			Action:                  reviewtransaction.TargetStatusActionRecover,
			ActionDisposition:       reviewtransaction.RecoveryScopeChanged,
			Replayability:           reviewtransaction.ReplayabilityNotReplayable,
			TargetIdentity:          k13Hash("b"),
			AuthorityTargetIdentity: k13Hash("c"),
			Authority: &ReviewTargetStatusAuthority{
				LineageID: "review-selector-schema",
				Revision:  k13Hash("a"),
				State:     reviewtransaction.StateApproved,
			},
			Frozen: &ReviewTargetStatusFrozen{Tier: reviewtransaction.RiskMedium},
			Projection: ReviewTargetStatusProjection{
				Projection:           reviewtransaction.ProjectionWorkspace,
				Kind:                 reviewtransaction.TargetBaseDiff,
				BaseTree:             k13Tree("d"),
				CurrentCandidateTree: k13Tree("e"),
			},
		}
		input := reviewNextTransitionInput{
			Gate:      reviewtransaction.GatePrePR,
			Successor: "review-selector-successor",
			Reason:    "expand approved scope",
			Actor:     "maintainer",
			Selector: &reviewTransitionSelector{
				Kind:               reviewtransaction.TargetBaseDiff,
				BaseRef:            "main",
				PrePRRepresentable: true,
				Recovery: &reviewtransaction.Target{
					Kind:       reviewtransaction.TargetBaseDiff,
					BaseRef:    "main",
					Projection: reviewtransaction.ProjectionWorkspace,
				},
			},
		}
		input.Authorization = reviewTransitionRecoveryAuthorization(
			reviewTransitionBinding(status.Authority, status.TargetIdentity, ""),
			input.Successor, input.Actor, input.Reason,
		)
		status.repositoryRoot = k13NextTransitionRepoRoot

		got := newReviewNextTransition(status, nil, nil, nil, input)
		if got.Kind != reviewNextTransitionExecute || got.Execute == nil || got.Execute.Operation != "review.recover" {
			t.Fatalf("transition = %#v, want review.recover", got)
		}
		want := []ReviewTransitionArgument{
			{Name: "base-ref", Value: "main"},
			{Name: "committed-only", Value: "true"},
		}
		if got.Execute.SelectorArguments == nil || !reflect.DeepEqual(*got.Execute.SelectorArguments, want) {
			t.Fatalf("selector arguments = %#v, want %#v", got.Execute.SelectorArguments, want)
		}
		validateAgainstPublishedNextTransitionSchemaV2(t, k13MarshalTransition(t, got))
	})
}

func TestReviewNextTransitionCollectArgumentsValidateAgainstPublishedV2Schema(t *testing.T) {
	status := k13ReviewingStatus("review-schema-v2")
	status.Contract = ReviewIntegrationContractV2
	got := k13ReviewingCollect(t, status)
	if got.Kind != reviewNextTransitionCollect || got.Collect == nil || len(got.Collect.Inputs) != 1 {
		t.Fatalf("transition = %#v, want one collect input", got)
	}
	validateAgainstPublishedNextTransitionSchemaV5(t, k13MarshalTransition(t, got))
}

func TestReviewNextTransitionRefusesTargetDriftAndUnverifiableCaptures(t *testing.T) {
	status := ReviewTargetStatusResult{
		Applicability: reviewtransaction.TargetApplicabilityCurrent,
		Authority: &ReviewTargetStatusAuthority{
			LineageID: "target-drift",
			Revision:  k13Hash("a"),
			State:     reviewtransaction.StateReviewing,
		},
		TargetIdentity: k13Hash("b"),
		Frozen:         &ReviewTargetStatusFrozen{Tier: reviewtransaction.RiskHigh},
		repositoryRoot: k13NextTransitionRepoRoot,
	}
	got := newReviewNextTransition(status, []string{reviewtransaction.LensRisk}, nil, errors.New("tampered capture"), reviewNextTransitionInput{})
	if got.Kind != reviewNextTransitionStop || got.ReasonCode != "captured_artifacts_unverifiable" {
		t.Fatalf("transition = %s/%s, want stop/captured_artifacts_unverifiable", got.Kind, got.ReasonCode)
	}
	if got.Execute != nil || got.Collect != nil {
		t.Fatalf("unverifiable capture stop carries a command or a collection: %#v", got)
	}
}

func TestReviewForecastMirrorsExactlyOneNextTransition(t *testing.T) {
	cases := []struct {
		name    string
		status  ReviewTargetStatusResult
		horizon ReviewForecastHorizon
	}{
		{"stop", ReviewTargetStatusResult{Applicability: reviewtransaction.TargetApplicabilityCorrupted}, ForecastHorizonTerminal},
		{"execute", ReviewTargetStatusResult{Applicability: reviewtransaction.TargetApplicabilityUnrelated, TargetIdentity: k13Hash("a")}, ForecastHorizonPartial},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			head := newReviewNextTransition(tc.status, nil, nil, nil, reviewNextTransitionInput{})
			forecast := newReviewForecast(head)
			if forecast.Horizon != tc.horizon {
				t.Fatalf("horizon = %q, want %q", forecast.Horizon, tc.horizon)
			}
			if len(forecast.Steps) != 1 {
				t.Fatalf("forecast steps = %#v, want exactly one", forecast.Steps)
			}
			step := forecast.Steps[0]
			if step.Step != 1 || step.Kind != head.Kind || step.ReasonCode != head.ReasonCode || strings.TrimSpace(step.Description) == "" {
				t.Fatalf("forecast step %#v does not mirror head %s/%s", step, head.Kind, head.ReasonCode)
			}
		})
	}
}

func TestReviewStatusValidateRejectsMalformedForecast(t *testing.T) {
	base := newReviewTargetStatusResultForContract(reviewtransaction.TargetStatusResult{
		Applicability:    reviewtransaction.TargetApplicabilityCorrupted,
		AuthorityVersion: reviewtransaction.AuthorityVersionCompact,
		Action:           reviewtransaction.TargetStatusActionStop,
		Replayability:    reviewtransaction.ReplayabilityNotReplayable,
	}, ReviewIntegrationContractV2)
	base.TargetIdentity = k13Hash("a")
	base.Projection = ReviewTargetStatusProjection{
		Schema:                  "lsh.review-integration.projection/v1",
		Projection:              reviewtransaction.ProjectionWorkspace,
		BaseTree:                k13Tree("a"),
		InitialReviewTree:       k13Tree("b"),
		CurrentCandidateTree:    k13Tree("c"),
		PathsDigest:             k13Hash("a"),
		IntendedUntrackedProof:  k13Hash("b"),
		InitialSnapshotIdentity: k13Hash("a"),
		CurrentSnapshotIdentity: k13Hash("a"),
		Paths:                   []string{"tracked.txt"},
		IntendedUntracked:       []string{},
	}
	item := ReviewForecastItem{Step: 1, Kind: "stop", ReasonCode: "corrupted_or_unverifiable_authority", Description: "desc"}
	with := func(edit func(*ReviewForecastItem)) ReviewForecastItem {
		copied := item
		edit(&copied)
		return copied
	}

	cases := []struct {
		name     string
		forecast ReviewForecast
		next     bool
		wantErr  string
	}{
		{"missing next", ReviewForecast{Horizon: ForecastHorizonTerminal, Steps: []ReviewForecastItem{item}}, false, "forecast without next_transition is invalid"},
		{"invalid horizon", ReviewForecast{Horizon: "invalid_horizon", Steps: []ReviewForecastItem{item}}, true, `invalid forecast horizon "invalid_horizon"`},
		{"complete horizon", ReviewForecast{Horizon: "complete", Steps: []ReviewForecastItem{item}}, true, `invalid forecast horizon "complete"`},
		{"multiple steps", ReviewForecast{Horizon: ForecastHorizonTerminal, Steps: []ReviewForecastItem{item, item}}, true, "forecast must contain exactly one step"},
		{"step is not one", ReviewForecast{Horizon: ForecastHorizonTerminal, Steps: []ReviewForecastItem{with(func(i *ReviewForecastItem) { i.Step = 2 })}}, true, "forecast step must be 1, got 2"},
		{"invalid kind", ReviewForecast{Horizon: ForecastHorizonTerminal, Steps: []ReviewForecastItem{with(func(i *ReviewForecastItem) { i.Kind = "invalid_kind" })}}, true, `forecast step 1 has invalid kind "invalid_kind"`},
		{"empty reason", ReviewForecast{Horizon: ForecastHorizonTerminal, Steps: []ReviewForecastItem{with(func(i *ReviewForecastItem) { i.ReasonCode = "" })}}, true, "forecast step 1 has empty reason_code"},
		{"empty description", ReviewForecast{Horizon: ForecastHorizonTerminal, Steps: []ReviewForecastItem{with(func(i *ReviewForecastItem) { i.Description = "" })}}, true, "forecast step 1 has empty description"},
		{"head divergence", ReviewForecast{Horizon: ForecastHorizonTerminal, Steps: []ReviewForecastItem{with(func(i *ReviewForecastItem) { i.Kind = "execute" })}}, true, "forecast head (execute/corrupted_or_unverifiable_authority) diverges"},
		{"stop partial", ReviewForecast{Horizon: ForecastHorizonPartial, Steps: []ReviewForecastItem{item}}, true, "stop transition requires a terminal forecast"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			status := base
			forecast := tc.forecast
			status.Forecast = &forecast
			if tc.next {
				status.NextTransition = &ReviewNextTransition{Kind: "stop", ReasonCode: "corrupted_or_unverifiable_authority"}
			}
			err := status.Validate()
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("Validate() = %v, want error containing %q", err, tc.wantErr)
			}
		})
	}
}

func TestReviewStatusEscalationRequiresCurrentSchema(t *testing.T) {
	identity := k13Hash("a")
	native := reviewtransaction.TargetStatusResult{
		Applicability:        reviewtransaction.TargetApplicabilityCurrent,
		AuthorityVersion:     reviewtransaction.AuthorityVersionCompact,
		LineageID:            "compact-escalated",
		State:                reviewtransaction.StateEscalated,
		Generation:           1,
		Revision:             identity,
		Action:               reviewtransaction.TargetStatusActionStop,
		Replayability:        reviewtransaction.ReplayabilityManualActionRequired,
		OriginalChangedLines: 1,
		Tier:                 reviewtransaction.RiskLow,
		TargetIdentity:       identity,
		Escalation: &reviewtransaction.CompactEscalationEvidence{
			Cause:      "correction_budget_exceeded",
			FindingIDs: []string{"finding-1"},
		},
	}
	status := newReviewTargetStatusResultForContract(native, ReviewIntegrationContractV2)
	status.Projection = ReviewTargetStatusProjection{
		Schema:                  ReviewIntegrationProjectionSchema,
		Kind:                    reviewtransaction.TargetCurrentChanges,
		Projection:              reviewtransaction.ProjectionWorkspace,
		BaseTree:                k13Tree("a"),
		InitialReviewTree:       k13Tree("b"),
		CurrentCandidateTree:    k13Tree("c"),
		PathsDigest:             identity,
		IntendedUntrackedProof:  identity,
		InitialSnapshotIdentity: identity,
		CurrentSnapshotIdentity: identity,
		Paths:                   []string{},
		IntendedUntracked:       []string{},
	}
	payload, err := json.Marshal(status)
	if err != nil {
		t.Fatalf("encode status: %v", err)
	}
	validatePublishedReviewSchema(t, compileWholeNativeStatusSchema(t, "status-v9.schema.json"), payload)

	const wantSchema = "status escalation requires review status schema v7"
	cases := []struct {
		name        string
		schema      string
		action      reviewtransaction.TargetStatusAction
		disposition reviewtransaction.RecoveryDisposition
		escalation  *reviewtransaction.CompactEscalationEvidence
		wantErr     string
	}{
		{"v3", ReviewIntegrationStatusSchemaV3, reviewtransaction.TargetStatusActionStop, "", native.Escalation, wantSchema},
		{"v4", ReviewIntegrationStatusSchemaV4, reviewtransaction.TargetStatusActionStop, "", native.Escalation, wantSchema},
		{"v5", ReviewIntegrationStatusSchemaV5, reviewtransaction.TargetStatusActionStop, "", native.Escalation, wantSchema},
		{"v6", ReviewIntegrationStatusSchemaV6, reviewtransaction.TargetStatusActionStop, "", native.Escalation, wantSchema},
		{"v7 terminal", ReviewIntegrationStatusSchemaV7, reviewtransaction.TargetStatusActionStop, "", native.Escalation, ""},
		{"v7 terminal missing escalation", ReviewIntegrationStatusSchemaV7, reviewtransaction.TargetStatusActionStop, "", nil, "status escalation must match escalated authority"},
		{"v7 recovery", ReviewIntegrationStatusSchemaV7, reviewtransaction.TargetStatusActionRecover, reviewtransaction.RecoveryEscalated, native.Escalation, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			candidate := status
			candidate.Schema = tc.schema
			candidate.Contract = ReviewIntegrationContractV2
			candidate.Action = tc.action
			candidate.ActionDisposition = tc.disposition
			candidate.Escalation = tc.escalation
			err := candidate.Validate()
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("Validate() = %v, want nil", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("Validate() = %v, want error containing %q", err, tc.wantErr)
			}
		})
	}
}

func TestNativeStatusSchemasValidateWholeForecastEnvelope(t *testing.T) {
	fixture, err := os.ReadFile(filepath.Join("..", "..", "contracts", "review-integration", "v2", "fixtures", "status-v5.fixture.json"))
	if err != nil {
		t.Fatalf("read status fixture: %v", err)
	}
	for _, tc := range []struct{ name, schema string }{
		{"status-v4.schema.json", "lsh.review-integration.status/v4"},
		{"status-v5.schema.json", "lsh.review-integration.status/v5"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var document map[string]any
			if err := json.Unmarshal(fixture, &document); err != nil {
				t.Fatalf("decode status fixture: %v", err)
			}
			document["schema"] = tc.schema
			if tc.name == "status-v4.schema.json" {
				document["receipt"] = map[string]any{"status": "expected_missing"}
			}
			schema := compileWholeNativeStatusSchema(t, tc.name)
			if err := schema.Validate(document); err != nil {
				t.Fatalf("%s rejected the forecast envelope: %v", tc.name, err)
			}
			document["unknown"] = true
			if err := schema.Validate(document); err == nil {
				t.Fatalf("%s accepted an unknown property", tc.name)
			}
		})
	}
}

func TestTransitionSelectorFlagsRejectMixedAliases(t *testing.T) {
	cases := []struct {
		name      string
		operation string
		args      []string
	}{
		{"validate base", "review.validate", []string{"--base-ref=origin/release", "-base-ref", "origin/main"}},
		{"recover base", "review.recover", []string{"-base-ref=HEAD^", "--base-ref=HEAD"}},
		{"recover committed", "review.recover", []string{"--committed-only", "-committed-only=true"}},
		{"recover projection", "review.recover", []string{"-projection=workspace", "--projection", "staged"}},
		{"recover workspace overlay", "review.recover", []string{"--workspace-overlay", "-workspace-overlay=true"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := validateReviewTransitionSelectorFlagCounts(tc.args, tc.operation); err == nil {
				t.Fatalf("mixed aliases %v were accepted for %s", tc.args, tc.operation)
			}
		})
	}
}
