package cli

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// contractR2SHA returns a well-formed "sha256:" identity made of one repeated
// hex digit.
func contractR2SHA(digit string) string {
	return "sha256:" + strings.Repeat(digit, 64)
}

func contractR2Tree(digit string) string {
	return strings.Repeat(digit, 40)
}

// contractR2UnrelatedStatus is the smallest negotiated STATUS envelope that
// validates: a fresh target with no transition.
func contractR2UnrelatedStatus() ReviewTargetStatusResult {
	identity := contractR2SHA("1")
	return ReviewTargetStatusResult{
		Schema: ReviewIntegrationStatusSchemaV9, Contract: ReviewIntegrationContractV2, Operation: "review.status",
		Applicability: reviewtransaction.TargetApplicabilityUnrelated, Action: reviewtransaction.TargetStatusActionStart,
		Replayability: reviewtransaction.ReplayabilityExactReplaySafe, TargetIdentity: identity, Candidates: []string{},
		Repair: reviewtransaction.UnsupportedAuthorityRepairAssessment(),
		Projection: ReviewTargetStatusProjection{
			Schema: ReviewIntegrationProjectionSchema, Kind: reviewtransaction.TargetCurrentChanges,
			Projection: reviewtransaction.ProjectionWorkspace, BaseTree: contractR2Tree("a"), InitialReviewTree: contractR2Tree("b"),
			CurrentCandidateTree: contractR2Tree("c"), PathsDigest: contractR2SHA("2"), Paths: []string{"a.go", "b/c.go"},
			IntendedUntracked: []string{}, IntendedUntrackedProof: contractR2SHA("3"),
			InitialSnapshotIdentity: identity, CurrentSnapshotIdentity: identity,
		},
	}
}

// contractR2CurrentStatus is a valid current-target compact authority that
// stops.
func contractR2CurrentStatus() ReviewTargetStatusResult {
	status := contractR2UnrelatedStatus()
	status.Applicability = reviewtransaction.TargetApplicabilityCurrent
	status.Action = reviewtransaction.TargetStatusActionStop
	status.Replayability = reviewtransaction.ReplayabilityNotReplayable
	status.Authority = &ReviewTargetStatusAuthority{
		Version: reviewtransaction.AuthorityVersionCompact, LineageID: "review-0123456789abcdef",
		State: reviewtransaction.StateReviewing, Generation: 1, Revision: contractR2SHA("4"),
	}
	status.Frozen = &ReviewTargetStatusFrozen{Tier: reviewtransaction.RiskMedium, OriginalChangedLines: 9, CorrectionBudget: 5}
	status.NextTransition = &ReviewNextTransition{Kind: reviewNextTransitionStop, ReasonCode: "contract_stop"}
	return status
}

func contractR2ErrorText(err error) string {
	if err == nil {
		return "<nil>"
	}
	return err.Error()
}

func TestContractR2SchemaIdentities(t *testing.T) {
	pairs := []struct{ got, want string }{
		{ReviewIntegrationStatusSchemaV3, "lsh.review-integration.status/v3"},
		{ReviewIntegrationStatusSchemaV4, "lsh.review-integration.status/v4"},
		{ReviewIntegrationStatusSchemaV5, "lsh.review-integration.status/v5"},
		{ReviewIntegrationStatusSchemaV6, "lsh.review-integration.status/v6"},
		{ReviewIntegrationStatusSchemaV7, "lsh.review-integration.status/v7"},
		{ReviewIntegrationStatusSchemaV8, "lsh.review-integration.status/v8"},
		{ReviewIntegrationStatusSchemaV9, "lsh.review-integration.status/v9"},
		{ReviewIntegrationStatusSchema, "lsh.review-integration.status/v9"},
		{ReviewIntegrationStatusSchemaID, "https://lsh.dev/contracts/review-integration/v2/schemas/status-v9.schema.json"},
		{ReviewIntegrationProjectionSchema, "lsh.review-integration.projection/v1"},
		{ReviewIntegrationStartSchemaV3, "lsh.review-integration.start/v3"},
		{ReviewIntegrationStartSchemaV4, "lsh.review-integration.start/v4"},
		{ReviewIntegrationStartSchema, "lsh.review-integration.start/v4"},
		{ReviewIntegrationStartSchemaID, "https://lsh.dev/contracts/review-integration/v2/schemas/start-v4.schema.json"},
	}
	for _, pair := range pairs {
		if pair.got != pair.want {
			t.Errorf("constant = %q, want %q", pair.got, pair.want)
		}
	}
	// Every schema id names a published file whose $id and schema const agree.
	files := []struct{ id, schema, file string }{
		{ReviewIntegrationStatusSchemaIDV3, ReviewIntegrationStatusSchemaV3, "v2/schemas/status.schema.json"},
		{ReviewIntegrationStatusSchemaIDV4, ReviewIntegrationStatusSchemaV4, "v2/schemas/status-v4.schema.json"},
		{ReviewIntegrationStatusSchemaIDV5, ReviewIntegrationStatusSchemaV5, "v2/schemas/status-v5.schema.json"},
		{ReviewIntegrationStatusSchemaIDV6, ReviewIntegrationStatusSchemaV6, "v2/schemas/status-v6.schema.json"},
		{ReviewIntegrationStatusSchemaIDV7, ReviewIntegrationStatusSchemaV7, "v2/schemas/status-v7.schema.json"},
		{ReviewIntegrationStatusSchemaIDV8, ReviewIntegrationStatusSchemaV8, "v2/schemas/status-v8.schema.json"},
		{ReviewIntegrationStatusSchemaIDV9, ReviewIntegrationStatusSchemaV9, "v2/schemas/status-v9.schema.json"},
		{ReviewIntegrationProjectionSchemaID, ReviewIntegrationProjectionSchema, "v1/schemas/projection.schema.json"},
		{ReviewIntegrationStartSchemaIDV3, ReviewIntegrationStartSchemaV3, "v2/schemas/start.schema.json"},
		{ReviewIntegrationStartSchemaIDV4, ReviewIntegrationStartSchemaV4, "v2/schemas/start-v4.schema.json"},
	}
	for _, entry := range files {
		payload, err := os.ReadFile(filepath.Join("..", "..", "contracts", "review-integration", filepath.FromSlash(entry.file)))
		if err != nil {
			t.Fatal(err)
		}
		var document struct {
			ID         string `json:"$id"`
			Properties struct {
				Schema struct {
					Const string `json:"const"`
				} `json:"schema"`
			} `json:"properties"`
		}
		if err := json.Unmarshal(payload, &document); err != nil {
			t.Fatal(err)
		}
		if document.ID != entry.id || document.Properties.Schema.Const != entry.schema {
			t.Errorf("%s: $id %q const %q, want %q %q", entry.file, document.ID, document.Properties.Schema.Const, entry.id, entry.schema)
		}
	}
}

func TestContractR2StatusProjectionFromNativeResult(t *testing.T) {
	identity := contractR2SHA("1")
	native := reviewtransaction.TargetStatusResult{
		Applicability: reviewtransaction.TargetApplicabilityUnrelated, Action: reviewtransaction.TargetStatusActionStart,
		Replayability: reviewtransaction.ReplayabilityExactReplaySafe, TargetIdentity: identity,
		Projection: reviewtransaction.TargetProjectionStatus{
			Kind: reviewtransaction.TargetCurrentChanges, BaseTree: contractR2Tree("a"), InitialReviewTree: contractR2Tree("b"),
			CurrentCandidateTree: contractR2Tree("c"), PathsDigest: contractR2SHA("2"), IntendedUntrackedProof: contractR2SHA("3"),
			InitialSnapshotIdentity: identity, CurrentSnapshotIdentity: identity,
		},
	}
	result := newReviewTargetStatusResultForContract(native, ReviewIntegrationContractV2)
	payload, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	repair, err := json.Marshal(reviewtransaction.UnsupportedAuthorityRepairAssessment())
	if err != nil {
		t.Fatal(err)
	}
	want := `{"schema":"lsh.review-integration.status/v9","contract":"lsh.review-integration/v2","operation":"review.status",` +
		`"applicability":"unrelated","action":"start","replayability":"exact_replay_safe","target_identity":"` + identity + `",` +
		`"projection":{"schema":"lsh.review-integration.projection/v1","kind":"current-changes","projection":"workspace",` +
		`"base_tree":"` + contractR2Tree("a") + `","initial_review_tree":"` + contractR2Tree("b") + `","current_candidate_tree":"` + contractR2Tree("c") + `",` +
		`"paths_digest":"` + contractR2SHA("2") + `","paths":[],"intended_untracked":[],"intended_untracked_proof":"` + contractR2SHA("3") + `",` +
		`"initial_snapshot_identity":"` + identity + `","current_snapshot_identity":"` + identity + `"},` +
		`"repair":` + string(repair) + `,"candidates":[]}`
	if string(payload) != want {
		t.Fatalf("status JSON =\n%s\nwant\n%s", payload, want)
	}
	if result.Authority != nil || result.Frozen != nil {
		t.Fatal("an unrelated target must carry no authority or frozen inputs")
	}

	// A current compact authority adds authority and frozen inputs; the
	// correction budget is the legacy half-rounded-up formula.
	native.Applicability = reviewtransaction.TargetApplicabilityCurrent
	native.AuthorityVersion = reviewtransaction.AuthorityVersionCompact
	native.LineageID, native.State, native.Generation, native.Revision = "review-x", reviewtransaction.StateReviewing, 2, contractR2SHA("4")
	native.Tier, native.OriginalChangedLines = reviewtransaction.RiskHigh, 9
	native.AuthorityTargetIdentity = contractR2SHA("5")
	native.Escalation = &reviewtransaction.CompactEscalationEvidence{}
	current := newReviewTargetStatusResultForContract(native, "custom-contract")
	if current.Contract != "custom-contract" || current.Schema != ReviewIntegrationStatusSchemaV9 {
		t.Fatalf("identity = %q %q", current.Schema, current.Contract)
	}
	if current.Authority == nil || *current.Authority != (ReviewTargetStatusAuthority{
		Version: reviewtransaction.AuthorityVersionCompact, LineageID: "review-x", State: reviewtransaction.StateReviewing,
		Generation: 2, Revision: contractR2SHA("4"),
	}) {
		t.Fatalf("authority = %#v", current.Authority)
	}
	if current.Frozen == nil || *current.Frozen != (ReviewTargetStatusFrozen{Tier: reviewtransaction.RiskHigh, OriginalChangedLines: 9, CorrectionBudget: 5}) {
		t.Fatalf("frozen = %#v", current.Frozen)
	}
	if current.AuthorityTargetIdentity != contractR2SHA("5") || current.Escalation == nil {
		t.Fatalf("authority target %q escalation %v", current.AuthorityTargetIdentity, current.Escalation)
	}
	// An authority target equal to the live target is not repeated.
	native.AuthorityTargetIdentity = identity
	if same := newReviewTargetStatusResultForContract(native, ReviewIntegrationContractV2); same.AuthorityTargetIdentity != "" {
		t.Fatalf("equal authority target published as %q", same.AuthorityTargetIdentity)
	}
	// An empty native projection is published as workspace.
	if current.Projection.Projection != reviewtransaction.ProjectionWorkspace {
		t.Fatalf("projection = %q", current.Projection.Projection)
	}
	if reviewAuthorityTargetIdentity(current) != contractR2SHA("5") || reviewAuthorityTargetIdentity(result) != identity {
		t.Fatal("reviewAuthorityTargetIdentity must prefer the authority target")
	}
}

func TestContractR2ActionEligibility(t *testing.T) {
	forbiddenFor := func(eligibility *ReviewActionEligibility) map[string]string {
		reasons := map[string]string{}
		for _, forbidden := range eligibility.ForbiddenActions {
			reasons[forbidden.Action] = forbidden.ReasonCode
		}
		return reasons
	}
	managed := []string{"review.abandon", "review.invalidate", "review.quarantine-legacy", "review.reclaim", "review.reconcile-authority",
		"review.reconcile-authority-batch", "review.recover", "review.repair", "review.start", "review.validate"}

	unrelated, current := reviewtransaction.TargetApplicabilityUnrelated, reviewtransaction.TargetApplicabilityCurrent
	cases := []struct {
		name            string
		applicability   reviewtransaction.TargetApplicability
		mutate          func(*ReviewTargetStatusResult)
		allowedAction   string
		allowedReason   string
		forbiddenReason string
	}{
		// A fresh target is unrelated, and unrelated outranks every later
		// forbidden reason, the disabled mode included.
		{"fresh start", unrelated, func(s *ReviewTargetStatusResult) {}, "review.start", "eligible_current_target", "forbidden_unrelated_target"},
		{"disabled fresh start", unrelated, func(s *ReviewTargetStatusResult) { s.rddModeResolved = true }, "stop", "forbidden_rdd_disabled", "forbidden_unrelated_target"},
		{"current start", current, func(s *ReviewTargetStatusResult) {}, "review.start", "eligible_current_target", "forbidden_not_selected_by_native_status"},
		{"disabled current start", current, func(s *ReviewTargetStatusResult) { s.rddModeResolved = true }, "stop", "forbidden_rdd_disabled", "forbidden_rdd_disabled"},
		{"validate", current, func(s *ReviewTargetStatusResult) {
			s.Action = reviewtransaction.TargetStatusActionValidate
		}, "stop", "forbidden_required_inputs_unavailable", "forbidden_required_inputs_unavailable"},
		{"repair", current, func(s *ReviewTargetStatusResult) {
			s.Action = reviewtransaction.TargetStatusActionRepairAuthority
		}, "stop", "forbidden_manual_intervention_required", "forbidden_not_selected_by_native_status"},
		{"maintainer", current, func(s *ReviewTargetStatusResult) {
			s.Action = reviewtransaction.TargetStatusActionMaintainer
		}, "stop", "forbidden_manual_intervention_required", "forbidden_not_selected_by_native_status"},
		{"ambiguous", reviewtransaction.TargetApplicabilityAmbiguous, func(s *ReviewTargetStatusResult) {
			s.Action = reviewtransaction.TargetStatusActionSelectLineage
		}, "stop", "forbidden_manual_intervention_required", "forbidden_ambiguous_authority"},
		{"corrupted", reviewtransaction.TargetApplicabilityCorrupted, func(s *ReviewTargetStatusResult) {
			s.Action = reviewtransaction.TargetStatusActionRepairAuthority
		}, "stop", "forbidden_manual_intervention_required", "forbidden_corrupted_authority"},
		{"unrelated stop", unrelated, func(s *ReviewTargetStatusResult) {
			s.Action = reviewtransaction.TargetStatusActionStop
		}, "stop", "forbidden_manual_intervention_required", "forbidden_unrelated_target"},
		{"escalated stop", current, func(s *ReviewTargetStatusResult) {
			s.Action = reviewtransaction.TargetStatusActionStop
			s.Authority = &ReviewTargetStatusAuthority{State: reviewtransaction.StateEscalated}
		}, "stop", "forbidden_manual_intervention_required", "forbidden_terminal_escalated_authority"},
		{"correction stop", current, func(s *ReviewTargetStatusResult) {
			s.Action = reviewtransaction.TargetStatusActionStop
			s.Authority = &ReviewTargetStatusAuthority{State: reviewtransaction.StateCorrectionRequired}
		}, "stop", "forbidden_manual_intervention_required", "forbidden_unchanged_escalated_candidate"},
	}
	for _, testCase := range cases {
		status := contractR2UnrelatedStatus()
		status.Applicability = testCase.applicability
		testCase.mutate(&status)
		eligibility := newReviewActionEligibility(status)
		if len(eligibility.AllowedActions) != 1 {
			t.Fatalf("%s: allowed = %#v", testCase.name, eligibility.AllowedActions)
		}
		allowed := eligibility.AllowedActions[0]
		if allowed.Action != testCase.allowedAction || allowed.ReasonCode != testCase.allowedReason || allowed.RequiredInputs == nil || len(allowed.RequiredInputs) != 0 {
			t.Errorf("%s: allowed = %#v", testCase.name, allowed)
		}
		reasons := forbiddenFor(eligibility)
		wantCount := len(managed)
		if allowed.Action != "stop" {
			wantCount--
		}
		if len(eligibility.ForbiddenActions) != wantCount {
			t.Errorf("%s: %d forbidden actions, want %d", testCase.name, len(eligibility.ForbiddenActions), wantCount)
		}
		for index, action := range managed {
			if action == allowed.Action {
				continue
			}
			if reasons[action] != testCase.forbiddenReason {
				t.Errorf("%s: %s reason = %q, want %q", testCase.name, action, reasons[action], testCase.forbiddenReason)
			}
			if eligibility.ForbiddenActions[0].Action != "review.abandon" {
				t.Errorf("%s: forbidden order starts with %q", testCase.name, eligibility.ForbiddenActions[0].Action)
			}
			_ = index
		}
	}

	// Recover is allowed with its four inputs, its disposition and a binding.
	status := contractR2CurrentStatus()
	status.Action = reviewtransaction.TargetStatusActionRecover
	status.ActionDisposition = reviewtransaction.RecoveryEscalated
	eligibility := newReviewActionEligibility(status)
	allowed := eligibility.AllowedActions[0]
	wantInputs := []string{"predecessor_lineage", "expected_predecessor_revision", "successor_lineage", "disposition"}
	if allowed.Action != "review.recover" || allowed.ReasonCode != "eligible_recovery_escalated" ||
		allowed.Disposition != reviewtransaction.RecoveryEscalated || strings.Join(allowed.RequiredInputs, ",") != strings.Join(wantInputs, ",") ||
		allowed.Binding == nil || *allowed.Binding != (ReviewActionBinding{LineageID: status.Authority.LineageID, Revision: status.Authority.Revision, TargetIdentity: status.TargetIdentity}) {
		t.Fatalf("recover allowed = %#v", allowed)
	}
	if err := eligibility.Validate(status); err != nil {
		t.Fatalf("recover eligibility rejected: %v", err)
	}
	status.ActionDisposition = reviewtransaction.RecoveryScopeChanged
	if got := newReviewActionEligibility(status).AllowedActions[0].ReasonCode; got != "eligible_recovery" {
		t.Fatalf("scope-changed recover reason = %q", got)
	}
	payload, err := json.Marshal(newReviewActionEligibility(contractR2UnrelatedStatus()))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(payload), `{"allowed_actions":[{"action":"review.start","reason_code":"eligible_current_target","required_inputs":[]}],"forbidden_actions":[{"action":"review.abandon","reason_code":"forbidden_unrelated_target"},`) {
		t.Fatalf("eligibility JSON = %s", payload)
	}
}

func TestContractR2EligibilityValidateRefusals(t *testing.T) {
	status := contractR2UnrelatedStatus()
	valid := newReviewActionEligibility(status)
	cases := []struct {
		mutate func(*ReviewActionEligibility)
		want   string
	}{
		{func(e *ReviewActionEligibility) { e.AllowedActions = nil }, "review action eligibility is incomplete"},
		{func(e *ReviewActionEligibility) { e.ForbiddenActions = nil }, "review action eligibility is incomplete"},
		{func(e *ReviewActionEligibility) { e.AllowedActions[0].RequiredInputs = nil }, "review action eligibility has an invalid allowed action"},
		{func(e *ReviewActionEligibility) { e.AllowedActions[0].Action = "stop" }, "fresh target eligibility does not allow START"},
		{func(e *ReviewActionEligibility) {
			e.AllowedActions[0].Disposition = reviewtransaction.RecoveryEscalated
		}, "only provider recovery eligibility may contain a binding or disposition"},
		{func(e *ReviewActionEligibility) {
			e.ForbiddenActions = append(e.ForbiddenActions, ReviewForbiddenAction{Action: "review.start", ReasonCode: "x"})
		}, "review action eligibility has overlapping or invalid actions"},
		{func(e *ReviewActionEligibility) { e.ForbiddenActions = e.ForbiddenActions[1:] }, "review action eligibility does not classify every managed action"},
	}
	for _, testCase := range cases {
		copy := *valid
		copy.AllowedActions = append([]ReviewEligibleAction{}, valid.AllowedActions...)
		copy.ForbiddenActions = append([]ReviewForbiddenAction{}, valid.ForbiddenActions...)
		testCase.mutate(&copy)
		if got := contractR2ErrorText(copy.Validate(status)); got != testCase.want {
			t.Errorf("Validate = %q, want %q", got, testCase.want)
		}
	}
	disabled := status
	disabled.rddModeResolved = true
	if got := contractR2ErrorText(valid.Validate(disabled)); got != "disabled fresh target eligibility does not stop START" {
		t.Fatalf("disabled START eligibility = %q", got)
	}
}

func TestContractR2StatusValidateRefusals(t *testing.T) {
	if err := contractR2UnrelatedStatus().Validate(); err != nil {
		t.Fatalf("unrelated base status rejected: %v", err)
	}
	if err := contractR2CurrentStatus().Validate(); err != nil {
		t.Fatalf("current base status rejected: %v", err)
	}
	unrelated := func(mutate func(*ReviewTargetStatusResult)) ReviewTargetStatusResult {
		status := contractR2UnrelatedStatus()
		mutate(&status)
		return status
	}
	current := func(mutate func(*ReviewTargetStatusResult)) ReviewTargetStatusResult {
		status := contractR2CurrentStatus()
		mutate(&status)
		return status
	}
	cases := []struct {
		name   string
		status ReviewTargetStatusResult
		want   string
	}{
		{"schema", unrelated(func(s *ReviewTargetStatusResult) { s.Schema = "lsh.review-integration.status/v2" }), "invalid negotiated review status identity"},
		{"contract", unrelated(func(s *ReviewTargetStatusResult) { s.Contract = "lsh.review-integration/v1" }), "invalid negotiated review status identity"},
		{"operation", unrelated(func(s *ReviewTargetStatusResult) { s.Operation = "review.start" }), "invalid negotiated review status identity"},
		{"target identity", unrelated(func(s *ReviewTargetStatusResult) { s.TargetIdentity = "sha256:abc" }), "invalid negotiated review target identity"},
		{"candidates nil", unrelated(func(s *ReviewTargetStatusResult) { s.Candidates = nil }), "invalid negotiated review target identity"},
		{"projection schema", unrelated(func(s *ReviewTargetStatusResult) { s.Projection.Schema = "x" }), "restart projection is incomplete"},
		{"projection paths nil", unrelated(func(s *ReviewTargetStatusResult) { s.Projection.Paths = nil }), "restart projection is incomplete"},
		{"projection untracked nil", unrelated(func(s *ReviewTargetStatusResult) { s.Projection.IntendedUntracked = nil }), "restart projection is incomplete"},
		{"projection digest", unrelated(func(s *ReviewTargetStatusResult) { s.Projection.PathsDigest = "" }), "restart projection contains an invalid content identity"},
		{"projection tree", unrelated(func(s *ReviewTargetStatusResult) { s.Projection.BaseTree = strings.Repeat("A", 40) }), "restart projection contains an invalid Git tree"},
		{"projection sha256 tree", unrelated(func(s *ReviewTargetStatusResult) { s.Projection.BaseTree = strings.Repeat("a", 64) }), "<nil>"},
		{"projection absolute path", unrelated(func(s *ReviewTargetStatusResult) { s.Projection.Paths = []string{"/etc/passwd"} }), `restart projection path "/etc/passwd" is not repository-relative`},
		{"projection drive path", unrelated(func(s *ReviewTargetStatusResult) { s.Projection.Paths = []string{"C:x"} }), `restart projection path "C:x" is not repository-relative`},
		{"projection backslash", unrelated(func(s *ReviewTargetStatusResult) { s.Projection.Paths = []string{`a\b`} }), `restart projection path "a\\b" is not repository-relative`},
		{"projection unclean", unrelated(func(s *ReviewTargetStatusResult) { s.Projection.IntendedUntracked = []string{"a/./b"} }), `restart projection path "a/./b" is not repository-relative`},
		{"projection parent", unrelated(func(s *ReviewTargetStatusResult) { s.Projection.Paths = []string{"../x"} }), `restart projection path "../x" is not repository-relative`},
		{"projection kind", unrelated(func(s *ReviewTargetStatusResult) { s.Projection.Projection = "index" }), "restart projection kind is invalid"},
		{"projection order", unrelated(func(s *ReviewTargetStatusResult) { s.Projection.Paths = []string{"b", "a"} }), "restart projection paths are not canonical"},
		{"projection duplicate allowed", unrelated(func(s *ReviewTargetStatusResult) { s.Projection.Paths = []string{"a", "a"} }), "<nil>"},
		{"current identity", unrelated(func(s *ReviewTargetStatusResult) { s.Projection.CurrentSnapshotIdentity = contractR2SHA("9") }), "negotiated review target identity differs from its current projection"},
		{"unrelated authority", unrelated(func(s *ReviewTargetStatusResult) { s.Authority = &ReviewTargetStatusAuthority{} }), "unrelated target status is inconsistent"},
		{"unrelated validate", unrelated(func(s *ReviewTargetStatusResult) { s.Action = reviewtransaction.TargetStatusActionValidate }), "unrelated target status is inconsistent"},
		{"unrelated consumed", unrelated(func(s *ReviewTargetStatusResult) {
			s.Action, s.Replayability = reviewtransaction.TargetStatusActionStop, reviewtransaction.ReplayabilityNotReplayable
		}), "<nil>"},
		{"unrelated candidates", unrelated(func(s *ReviewTargetStatusResult) { s.Candidates = []string{"review-a"} }), "<nil>"},
		{"ambiguous one candidate", unrelated(func(s *ReviewTargetStatusResult) {
			s.Applicability, s.Action, s.Candidates = reviewtransaction.TargetApplicabilityAmbiguous, reviewtransaction.TargetStatusActionSelectLineage, []string{"review-a"}
		}), "ambiguous target status is inconsistent"},
		{"ambiguous two candidates", unrelated(func(s *ReviewTargetStatusResult) {
			s.Applicability, s.Action, s.Candidates = reviewtransaction.TargetApplicabilityAmbiguous, reviewtransaction.TargetStatusActionSelectLineage, []string{"review-a", "review-b"}
		}), "<nil>"},
		{"corrupted action", unrelated(func(s *ReviewTargetStatusResult) { s.Applicability = reviewtransaction.TargetApplicabilityCorrupted }), "corrupted target status is inconsistent"},
		{"applicability", unrelated(func(s *ReviewTargetStatusResult) { s.Applicability = "other" }), "unsupported target applicability"},
		{"replayability", unrelated(func(s *ReviewTargetStatusResult) { s.Replayability = "sometimes" }), "unsupported review status replayability"},
		{"disposition on start", unrelated(func(s *ReviewTargetStatusResult) { s.ActionDisposition = reviewtransaction.RecoveryEscalated }), "only recover status may carry a recovery disposition"},
		{"unknown disposition", unrelated(func(s *ReviewTargetStatusResult) { s.ActionDisposition = "other" }), "unsupported review status recovery disposition"},
		{"current no authority", current(func(s *ReviewTargetStatusResult) { s.Authority = nil }), "current-target status authority is incomplete"},
		{"current generation", current(func(s *ReviewTargetStatusResult) { s.Authority.Generation = 0 }), "current-target status authority is incomplete"},
		{"current revision", current(func(s *ReviewTargetStatusResult) { s.Authority.Revision = "x" }), "current-target status authority is incomplete"},
		{"current lineage", current(func(s *ReviewTargetStatusResult) { s.Authority.LineageID = " " }), "current-target status authority is incomplete"},
		{"current candidates", current(func(s *ReviewTargetStatusResult) { s.Candidates = []string{"review-a"} }), "current-target status authority is incomplete"},
		{"current frozen", current(func(s *ReviewTargetStatusResult) { s.Frozen = nil }), "compact current-target status requires frozen inputs"},
		{"current authority target", current(func(s *ReviewTargetStatusResult) { s.AuthorityTargetIdentity = "x" }), "compact current-target status requires frozen inputs"},
		{"current tier", current(func(s *ReviewTargetStatusResult) { s.Frozen.Tier = "extreme" }), "current-target frozen tier is invalid"},
		{"current budget", current(func(s *ReviewTargetStatusResult) { s.Frozen.CorrectionBudget = 4 }), "current-target frozen budget is invalid"},
		{"current version", current(func(s *ReviewTargetStatusResult) { s.Authority.Version = "legacy-v1" }), "current-target authority version is unsupported"},
		{"current empty action", current(func(s *ReviewTargetStatusResult) { s.Action = " " }), "negotiated review status requires exactly one action"},
		{"recover without disposition", current(func(s *ReviewTargetStatusResult) {
			s.Action = reviewtransaction.TargetStatusActionRecover
		}), "recover status requires the recovery disposition recovery accepts"},
		{"escalated without evidence", current(func(s *ReviewTargetStatusResult) { s.Authority.State = reviewtransaction.StateEscalated }), "status escalation must match escalated authority"},
		{"escalated v6 without evidence", current(func(s *ReviewTargetStatusResult) {
			s.Schema, s.Authority.State = ReviewIntegrationStatusSchemaV6, reviewtransaction.StateEscalated
		}), "<nil>"},
		{"evidence on v6", current(func(s *ReviewTargetStatusResult) {
			s.Schema, s.Escalation = ReviewIntegrationStatusSchemaV6, &reviewtransaction.CompactEscalationEvidence{}
		}), "status escalation requires review status schema v7"},
		{"evidence without escalation", current(func(s *ReviewTargetStatusResult) {
			s.Escalation = &reviewtransaction.CompactEscalationEvidence{}
		}), "status escalation must match escalated authority"},
		{"validation request without correction", current(func(s *ReviewTargetStatusResult) {
			s.NextTransition = nil
			s.ValidationRequest = &reviewtransaction.TargetedValidationRequest{}
		}), "negotiated status validation request is invalid"},
		{"forecast without transition", current(func(s *ReviewTargetStatusResult) {
			s.NextTransition = nil
			s.Forecast = &ReviewForecast{Horizon: ForecastHorizonTerminal}
		}), "forecast without next_transition is invalid"},
		{"forecast horizon", current(func(s *ReviewTargetStatusResult) {
			s.Forecast = &ReviewForecast{Horizon: "far"}
		}), `invalid forecast horizon "far"`},
		{"forecast steps", current(func(s *ReviewTargetStatusResult) {
			s.Forecast = &ReviewForecast{Horizon: ForecastHorizonTerminal}
		}), "forecast must contain exactly one step"},
		{"forecast step number", current(func(s *ReviewTargetStatusResult) {
			s.Forecast = &ReviewForecast{Horizon: ForecastHorizonTerminal, Steps: []ReviewForecastItem{{Step: 2}}}
		}), "forecast step must be 1, got 2"},
		{"forecast kind", current(func(s *ReviewTargetStatusResult) {
			s.Forecast = &ReviewForecast{Horizon: ForecastHorizonTerminal, Steps: []ReviewForecastItem{{Step: 1, Kind: "wait"}}}
		}), `forecast step 1 has invalid kind "wait"`},
		{"forecast reason", current(func(s *ReviewTargetStatusResult) {
			s.Forecast = &ReviewForecast{Horizon: ForecastHorizonTerminal, Steps: []ReviewForecastItem{{Step: 1, Kind: "stop", ReasonCode: " "}}}
		}), "forecast step 1 has empty reason_code"},
		{"forecast description", current(func(s *ReviewTargetStatusResult) {
			s.Forecast = &ReviewForecast{Horizon: ForecastHorizonTerminal, Steps: []ReviewForecastItem{{Step: 1, Kind: "stop", ReasonCode: "r"}}}
		}), "forecast step 1 has empty description"},
		{"forecast divergence", current(func(s *ReviewTargetStatusResult) {
			s.Forecast = &ReviewForecast{Horizon: ForecastHorizonTerminal, Steps: []ReviewForecastItem{{Step: 1, Kind: "stop", ReasonCode: "other", Description: "d"}}}
		}), "forecast head (stop/other) diverges from next_transition (stop/contract_stop)"},
		{"forecast partial stop", current(func(s *ReviewTargetStatusResult) {
			s.Forecast = &ReviewForecast{Horizon: ForecastHorizonPartial, Steps: []ReviewForecastItem{{Step: 1, Kind: "stop", ReasonCode: "contract_stop", Description: "d"}}}
		}), "stop transition requires a terminal forecast"},
		{"forecast valid", current(func(s *ReviewTargetStatusResult) {
			s.Forecast = &ReviewForecast{Horizon: ForecastHorizonTerminal, Steps: []ReviewForecastItem{{Step: 1, Kind: "stop", ReasonCode: "contract_stop", Description: "d"}}}
		}), "<nil>"},
		{"transition reason", current(func(s *ReviewTargetStatusResult) { s.NextTransition.ReasonCode = "" }), "review next transition requires a reason code"},
		{"continuation on stop", current(func(s *ReviewTargetStatusResult) {
			s.NextTransition.Continuation = &ReviewStopContinuation{}
		}), "next_transition.continuation is valid only on a managed_assets_outdated, correction_context_budget_exceeded or correction_request_unavailable stop"},
		{"repository context without authority", unrelated(func(s *ReviewTargetStatusResult) {
			s.RepositoryContext = &ReviewRepositoryContextReference{}
		}), "negotiated STATUS repository context is invalid"},
	}
	for _, testCase := range cases {
		if got := contractR2ErrorText(testCase.status.Validate()); got != testCase.want {
			t.Errorf("%s: Validate = %q, want %q", testCase.name, got, testCase.want)
		}
	}
}

func TestContractR2NextTransitionValidateRefusals(t *testing.T) {
	cases := []struct {
		name       string
		transition ReviewNextTransition
		want       string
	}{
		{"reason", ReviewNextTransition{Kind: reviewNextTransitionStop, ReasonCode: "  "}, "review next transition requires a reason code"},
		{"correction request missing", ReviewNextTransition{Kind: reviewNextTransitionStop, ReasonCode: "correction_plan_required"}, "correction transition must carry exactly one provider-owned request"},
		{"corrected candidate missing", ReviewNextTransition{Kind: reviewNextTransitionStop, ReasonCode: "corrected_candidate_unavailable"}, "correction transition must carry exactly one provider-owned request"},
		{"correction request misplaced", ReviewNextTransition{Kind: reviewNextTransitionStop, ReasonCode: "r", CorrectionRequest: &reviewtransaction.CorrectionPlanRequest{}}, "correction transition must carry exactly one provider-owned request"},
		{"correction request invalid", ReviewNextTransition{Kind: reviewNextTransitionStop, ReasonCode: "correction_plan_required", CorrectionRequest: &reviewtransaction.CorrectionPlanRequest{}}, "correction transition request is invalid"},
		{"slots missing", ReviewNextTransition{Kind: reviewNextTransitionStop, ReasonCode: "unachievable_lens_slot"}, "unachievable lens slot transition must carry exactly one recoverable withdraw binding per declared slot"},
		{"slots empty", ReviewNextTransition{Kind: reviewNextTransitionStop, ReasonCode: "unachievable_lens_slot", UnachievableLensSlots: &[]ReviewUnachievableLensSlot{}}, "unachievable lens slot transition carries an empty slot list"},
		{"slot incomplete", ReviewNextTransition{Kind: reviewNextTransitionStop, ReasonCode: "unachievable_lens_slot", UnachievableLensSlots: &[]ReviewUnachievableLensSlot{{Lens: "review-risk"}}}, "unachievable lens slot entry is incomplete"},
		{"stop with execute", ReviewNextTransition{Kind: reviewNextTransitionStop, ReasonCode: "r", Execute: &ReviewTransitionExecution{}}, "stop transition contains routing data"},
		{"collect empty", ReviewNextTransition{Kind: reviewNextTransitionCollect, ReasonCode: "r", Collect: &ReviewTransitionCollection{}}, "collection transition is incomplete"},
		{"collect incomplete input", ReviewNextTransition{Kind: reviewNextTransitionCollect, ReasonCode: "r", Collect: &ReviewTransitionCollection{Inputs: []ReviewTransitionInput{{Name: "x"}}}}, "collection transition has an incomplete input"},
		{"collect incomplete argument", ReviewNextTransition{Kind: reviewNextTransitionCollect, ReasonCode: "r", Collect: &ReviewTransitionCollection{Inputs: []ReviewTransitionInput{{
			Name: "x", Schema: "s", CaptureOperation: "external.select_x", Arguments: []ReviewTransitionArgument{{Name: "a", Value: " "}},
		}}}}, "collection transition has an incomplete argument"},
		{"collect repeated argument", ReviewNextTransition{Kind: reviewNextTransitionCollect, ReasonCode: "r", Collect: &ReviewTransitionCollection{Inputs: []ReviewTransitionInput{{
			Name: "x", Schema: "s", CaptureOperation: "external.select_x", Arguments: []ReviewTransitionArgument{{Name: "a", Value: "1"}, {Name: "a", Value: "2"}},
		}}}}, "review transition repeats an argument"},
		{"collect valid external", ReviewNextTransition{Kind: reviewNextTransitionCollect, ReasonCode: "r", Collect: &ReviewTransitionCollection{Inputs: []ReviewTransitionInput{{
			Name: "x", Schema: "s", CaptureOperation: "external.select_x", Arguments: []ReviewTransitionArgument{{Name: "a", Value: "1"}},
		}}}}, "<nil>"},
		{"collect frozen context on external", ReviewNextTransition{Kind: reviewNextTransitionCollect, ReasonCode: "r", Collect: &ReviewTransitionCollection{Inputs: []ReviewTransitionInput{{
			Name: "x", Schema: "s", CaptureOperation: "external.select_x", Arguments: []ReviewTransitionArgument{{Name: "a", Value: "1"}}, BaseTree: contractR2Tree("a"),
		}}}}, "non-reviewer collection transition contains frozen reviewer context"},
		{"targeted validation request missing", ReviewNextTransition{Kind: reviewNextTransitionCollect, ReasonCode: "r", Collect: &ReviewTransitionCollection{Inputs: []ReviewTransitionInput{{
			Name: "x", Schema: "s", CaptureOperation: "external.run_targeted_validation", Arguments: []ReviewTransitionArgument{{Name: "a", Value: "1"}},
		}}}}, "targeted validation transition lacks its provider-owned request"},
		{"execute incomplete", ReviewNextTransition{Kind: reviewNextTransitionExecute, ReasonCode: "r", Execute: &ReviewTransitionExecution{}}, "execution transition is incomplete"},
		{"execute operation", ReviewNextTransition{Kind: reviewNextTransitionExecute, ReasonCode: "r", Execute: &ReviewTransitionExecution{
			Operation: "review.abandon", Arguments: []ReviewTransitionArgument{}, Preconditions: []ReviewTransitionArgument{{Name: "a", Value: "b"}},
			Binding: ReviewTransitionBinding{TargetIdentity: contractR2SHA("1"), LineageID: "review-a", Revision: contractR2SHA("2")},
		}}, "execution transition operation or binding is invalid"},
		{"execute non-start without lineage", ReviewNextTransition{Kind: reviewNextTransitionExecute, ReasonCode: "r", Execute: &ReviewTransitionExecution{
			Operation: "review.status", Arguments: []ReviewTransitionArgument{}, Preconditions: []ReviewTransitionArgument{{Name: "a", Value: "b"}},
			Binding: ReviewTransitionBinding{TargetIdentity: contractR2SHA("1")},
		}}, "execution transition operation or binding is invalid"},
		{"execute context", ReviewNextTransition{Kind: reviewNextTransitionExecute, ReasonCode: "r", Execute: &ReviewTransitionExecution{
			Operation: "review.start", Arguments: []ReviewTransitionArgument{}, Preconditions: []ReviewTransitionArgument{{Name: "a", Value: "b"}},
			Binding: ReviewTransitionBinding{TargetIdentity: contractR2SHA("1"), RepositoryContext: "nope"},
		}}, "execution transition repository context is invalid"},
		{"execute incomplete argument", ReviewNextTransition{Kind: reviewNextTransitionExecute, ReasonCode: "r", Execute: &ReviewTransitionExecution{
			Operation: "review.start", Arguments: []ReviewTransitionArgument{{Name: "cwd"}}, Preconditions: []ReviewTransitionArgument{{Name: "a", Value: "b"}},
			Binding: ReviewTransitionBinding{TargetIdentity: contractR2SHA("1")},
		}}, "execution transition has an incomplete argument"},
		{"execute incomplete precondition", ReviewNextTransition{Kind: reviewNextTransitionExecute, ReasonCode: "r", Execute: &ReviewTransitionExecution{
			Operation: "review.start", Arguments: []ReviewTransitionArgument{}, Preconditions: []ReviewTransitionArgument{{Name: "a"}},
			Binding: ReviewTransitionBinding{TargetIdentity: contractR2SHA("1")},
		}}, "execution transition has an incomplete precondition"},
		{"execute command mismatch", ReviewNextTransition{Kind: reviewNextTransitionExecute, ReasonCode: "r", Execute: &ReviewTransitionExecution{
			Operation: "review.start", Command: "lsh review start", Arguments: []ReviewTransitionArgument{{Name: "cwd", Value: "/repo"}}, Preconditions: []ReviewTransitionArgument{{Name: "a", Value: "b"}},
			Binding: ReviewTransitionBinding{TargetIdentity: contractR2SHA("1")},
		}}, "execution transition command does not match its arguments"},
		{"unknown kind", ReviewNextTransition{Kind: "wait", ReasonCode: "r"}, "unsupported review next transition kind"},
	}
	for _, testCase := range cases {
		if got := contractR2ErrorText(testCase.transition.Validate()); got != testCase.want {
			t.Errorf("%s: Validate = %q, want %q", testCase.name, got, testCase.want)
		}
	}
}

func TestContractR2TransitionHelpers(t *testing.T) {
	// Argument maps refuse every repeat except a distinct intended-untracked
	// value on START or RECOVER.
	repeated := []ReviewTransitionArgument{{Name: "intended-untracked", Value: "a"}, {Name: "intended-untracked", Value: "b"}}
	for _, operation := range [][]string{nil, {"review.status"}, {"review.validate"}} {
		if _, err := reviewTransitionArgumentMap(repeated, operation...); contractR2ErrorText(err) != "review transition repeats an argument" {
			t.Errorf("%v: err = %v", operation, err)
		}
	}
	for _, operation := range []string{"review.start", "review.recover"} {
		values, err := reviewTransitionArgumentMap(repeated, operation)
		if err != nil || values["intended-untracked"] != "b" || len(values) != 1 {
			t.Errorf("%s: values = %v err = %v", operation, values, err)
		}
		same := []ReviewTransitionArgument{{Name: "intended-untracked", Value: "a"}, {Name: "intended-untracked", Value: "a"}}
		if _, err := reviewTransitionArgumentMap(same, operation); contractR2ErrorText(err) != "review transition repeats an argument" {
			t.Errorf("%s: identical repeat err = %v", operation, err)
		}
	}
	if _, err := reviewTransitionArgumentMap(repeated, "review.start", "review.recover"); err == nil {
		t.Error("two operation names must not relax the repeat rule")
	}

	for value, want := range map[string]bool{
		strings.Repeat("a", 40): true, strings.Repeat("0", 64): true, strings.Repeat("a", 39): false,
		strings.Repeat("A", 40): false, strings.Repeat("g", 40): false, "": false,
	} {
		if validReviewGitTree(value) != want {
			t.Errorf("validReviewGitTree(%q) = %v", value, !want)
		}
	}
	for value, want := range map[string]bool{
		"main": true, "origin/main": true, "": false, " main": false, "a b": false, "/abs": false, "-x": false, "a\x00b": false,
	} {
		if validReviewTransitionSelector(value) != want {
			t.Errorf("validReviewTransitionSelector(%q) = %v", value, !want)
		}
	}
	for value, want := range map[string]bool{
		"a b.txt": true, "dir/x": true, "": false, " a": false, "/a": false, "-a": false, "a\nb": false, "a\rb": false, "a\x00": false,
	} {
		if validReviewIntendedUntrackedPath(value) != want {
			t.Errorf("validReviewIntendedUntrackedPath(%q) = %v", value, !want)
		}
	}
	for value, want := range map[string]bool{
		strings.Repeat("f", 64): true, strings.Repeat("F", 64): false, strings.Repeat("f", 63): false, "sha256:" + strings.Repeat("f", 57): false,
	} {
		if validReviewAcknowledgementToken(value) != want {
			t.Errorf("validReviewAcknowledgementToken(%q) = %v", value, !want)
		}
	}
	if got := strings.Join(sortedReviewStatusStrings([]string{"b", "B", "a", "a"}), ","); got != "B,a,a,b" {
		t.Errorf("sorted = %s", got)
	}

	tree := contractR2Tree("a")
	selectorCases := []struct {
		tokens   []string
		lineage  string
		selector string
		valid    bool
	}{
		{[]string{"--contract=c", "--next-transition=true", "--agent=claude-code", "--projection=workspace", "--x=__VALUE__"}, "", "--projection=workspace", true},
		{[]string{"--contract=c", "--next-transition=true", "--agent=claude-code", "--projection=staged", "--x"}, "", "--projection=staged", false},
		{[]string{"--contract=c", "--next-transition=true", "--agent=claude-code", "--base-ref=" + tree, "--committed-only=true", "--x"}, "", "--base-ref=" + tree + " --committed-only=true", true},
		{[]string{"--contract=c", "--next-transition=true", "--agent=claude-code", "--base-ref=" + tree, "--workspace-overlay=true", "--x"}, "", "--base-ref=" + tree + " --workspace-overlay=true", true},
		{[]string{"--contract=c", "--next-transition=true", "--agent=claude-code", "--base-ref=main", "--committed-only=true", "--x"}, "", "--base-ref=main --committed-only=true", false},
		{[]string{"--contract=c", "--next-transition=true", "--agent=claude-code", "--lineage=review-0123456789abcdef", "--projection=workspace", "--x"}, "review-0123456789abcdef", "--projection=workspace", true},
		{[]string{"--contract=c", "--next-transition=true", "--agent=claude-code", "--lineage=Bad Lineage", "--projection=workspace", "--x"}, "", "", false},
		{[]string{"--a", "--b", "--c", "--x"}, "", "", false},
	}
	for _, testCase := range selectorCases {
		lineage, selector, valid := reviewIntendedUntrackedSubmissionSelectors(testCase.tokens)
		if lineage != testCase.lineage || strings.Join(selector, " ") != testCase.selector || valid != testCase.valid {
			t.Errorf("%v: lineage %q selector %q valid %v", testCase.tokens, lineage, selector, valid)
		}
	}

	if got := contractR2ErrorText(ReviewTransitionSubmission{OperationToken: "capture-result"}.Validate()); got != "submission descriptor operation is unsupported" {
		t.Errorf("unsupported submission = %q", got)
	}
	if got := contractR2ErrorText(ReviewTransitionSubmission{OperationToken: "capture-correction-plan"}.Validate()); got != "correction-plan submission descriptor is invalid" {
		t.Errorf("empty correction-plan submission = %q", got)
	}
	if got := contractR2ErrorText(ReviewTransitionSubmission{OperationToken: "status"}.Validate()); got != "intended-untracked submission descriptor is invalid" {
		t.Errorf("empty status submission = %q", got)
	}
	unsafe := ReviewTransitionSubmission{OperationToken: "capture-correction-plan", ArgumentTokens: []string{"--a", "--b", "--c", "--d", "--cwd=/x", "--f"},
		Value: &ReviewTransitionSubmissionValue{Slot: "correction_lines", Domain: "positive_correction_lines", Minimum: 1, Maximum: 3, SubstitutionLocation: 5}}
	if got := contractR2ErrorText(unsafe.Validate()); got != "correction-plan submission descriptor contains an unsafe argument token" {
		t.Errorf("unsafe correction-plan submission = %q", got)
	}
	unsafe.ArgumentTokens[4] = "--e"
	if got := contractR2ErrorText(unsafe.Validate()); got != "correction-plan submission descriptor bindings are invalid" {
		t.Errorf("unbound correction-plan submission = %q", got)
	}

	if _, err := (ReviewTransitionInput{}).submissionRepositoryContext(); contractR2ErrorText(err) != "submission descriptor is missing" {
		t.Errorf("missing descriptor = %v", err)
	}
	if _, err := (ReviewTransitionInput{Submission: &ReviewTransitionSubmission{ArgumentTokens: []string{"--a=b"}}}).submissionRepositoryContext(); contractR2ErrorText(err) != "submission descriptor has no repository context" {
		t.Errorf("context-free descriptor = %v", err)
	}
	if value, err := (ReviewTransitionInput{Submission: &ReviewTransitionSubmission{ArgumentTokens: []string{"--repository-context=one", "--repository-context=two"}}}).submissionRepositoryContext(); value != "one" || err != nil {
		t.Errorf("first context = %q %v", value, err)
	}

	request := &reviewtransaction.TargetedValidationRequest{RequestHash: "h"}
	other := &reviewtransaction.TargetedValidationRequest{RequestHash: "g"}
	agreement := []struct {
		transition, status *reviewtransaction.TargetedValidationRequest
		collectsElse       bool
		want               bool
	}{
		{nil, nil, false, true}, {nil, request, false, false}, {nil, request, true, true},
		{request, nil, true, false}, {request, request, false, true}, {request, other, true, false},
	}
	for index, testCase := range agreement {
		if got := reviewValidationRequestCopiesAgree(testCase.transition, testCase.status, testCase.collectsElse); got != testCase.want {
			t.Errorf("agreement case %d = %v", index, got)
		}
	}
	single := &ReviewNextTransition{Collect: &ReviewTransitionCollection{Inputs: []ReviewTransitionInput{{ValidationRequest: request}}}}
	if reviewTransitionValidationRequest(single) != request || reviewTransitionValidationRequest(nil) != nil {
		t.Error("single collect input must expose its validation request")
	}
	double := &ReviewNextTransition{Collect: &ReviewTransitionCollection{Inputs: []ReviewTransitionInput{{ValidationRequest: request}, {}}}}
	if reviewTransitionValidationRequest(double) != nil {
		t.Error("two collect inputs expose no validation request")
	}

	if reasonCode := reviewConsumedStopReason(ReviewTargetStatusResult{}); reasonCode != "target_already_acknowledged" {
		t.Errorf("default consumed stop = %q", reasonCode)
	}
	if reasonCode := reviewConsumedStopReason(ReviewTargetStatusResult{passiveDeltaAfterAcknowledgement: true, acknowledgedBoundaryReachesHead: true}); reasonCode != "acknowledged_predecessor_passive_delta" {
		t.Errorf("passive consumed stop = %q", reasonCode)
	}
	if reasonCode := reviewConsumedStopReason(ReviewTargetStatusResult{acknowledgedBoundaryReachesHead: true}); reasonCode != "acknowledged_boundary_reaches_head" {
		t.Errorf("boundary consumed stop = %q", reasonCode)
	}

	manifest := []reviewtransaction.ChangedPathManifestEntry{{Path: "a.go"}}
	if _, err := frozenManifestDigestForProjection(manifest, []string{"b.go"}); contractR2ErrorText(err) != "frozen candidate manifest paths differ from the published projection paths" {
		t.Errorf("manifest mismatch = %v", err)
	}
}

// contractR2LowRiskStart is a valid negotiated START with no lenses and no
// active reviewing authority.
func contractR2LowRiskStart() ReviewIntegrationStartResult {
	return ReviewIntegrationStartResult{
		Schema: ReviewIntegrationStartSchemaV4, Contract: ReviewIntegrationContractV2, Operation: "review.start",
		Action: "created", LineageID: "review-0123456789abcdef", State: reviewtransaction.StateInvalidated,
		RiskLevel: reviewtransaction.RiskLow, SelectedLenses: []string{}, Projection: reviewtransaction.ProjectionWorkspace,
		ChangedFiles: 1, ChangedLines: 3, CorrectionBudget: 2,
		RiskReasons:      []reviewtransaction.RiskReason{{Code: reviewtransaction.RiskReasonNonExecutableOnly}},
		ArtifactSubjects: []reviewtransaction.ArtifactSubject{},
	}
}

func TestContractR2StartValidateRefusals(t *testing.T) {
	if err := contractR2LowRiskStart().Validate(); err != nil {
		t.Fatalf("low-risk base START rejected: %v", err)
	}
	payload, err := json.Marshal(contractR2LowRiskStart())
	if err != nil {
		t.Fatal(err)
	}
	wantJSON := `{"schema":"lsh.review-integration.start/v4","contract":"lsh.review-integration/v2","operation":"review.start","action":"created",` +
		`"lenses_required":false,"lineage_id":"review-0123456789abcdef","state":"invalidated","risk_level":"low","selected_lenses":[],` +
		`"projection":"workspace","changed_files":1,"changed_lines":3,"correction_budget":2,"risk_reasons":[{"code":"non_executable_only"}],"artifact_subjects":[]}`
	if string(payload) != wantJSON {
		t.Fatalf("START JSON =\n%s\nwant\n%s", payload, wantJSON)
	}
	start := func(mutate func(*ReviewIntegrationStartResult)) ReviewIntegrationStartResult {
		result := contractR2LowRiskStart()
		mutate(&result)
		return result
	}
	tree := contractR2Tree("a")
	cases := []struct {
		name   string
		result ReviewIntegrationStartResult
		want   string
	}{
		{"v3 accepted", start(func(r *ReviewIntegrationStartResult) { r.Schema = ReviewIntegrationStartSchemaV3 }), "<nil>"},
		{"schema", start(func(r *ReviewIntegrationStartResult) { r.Schema = "lsh.review-integration.start/v2" }), "invalid negotiated START identity"},
		{"operation", start(func(r *ReviewIntegrationStartResult) { r.Operation = "review.status" }), "invalid negotiated START identity"},
		{"lineage", start(func(r *ReviewIntegrationStartResult) { r.LineageID = " " }), "negotiated START response is incomplete"},
		{"lenses nil", start(func(r *ReviewIntegrationStartResult) { r.SelectedLenses = nil }), "negotiated START response is incomplete"},
		{"action", start(func(r *ReviewIntegrationStartResult) { r.Action = "resumed" }), `unsupported negotiated v2 START action "resumed"`},
		{"projection", start(func(r *ReviewIntegrationStartResult) { r.Projection = "index" }), `unsupported negotiated START projection "index"`},
		{"target mode", start(func(r *ReviewIntegrationStartResult) { r.TargetMode = reviewtransaction.TargetBaseDiff }), `unsupported negotiated START target mode "base-diff"`},
		{"overlay incomplete", start(func(r *ReviewIntegrationStartResult) { r.TargetMode = reviewtransaction.TargetBaseWorkspaceOverlay }), "negotiated overlay START target identity is incomplete"},
		{"non-overlay identity", start(func(r *ReviewIntegrationStartResult) { r.TargetIdentity = contractR2SHA("1") }), "negotiated non-overlay START cannot contain overlay target identity"},
		{"negative counts", start(func(r *ReviewIntegrationStartResult) { r.ChangedFiles = -1 }), "negotiated START change counts cannot be negative"},
		{"budget", start(func(r *ReviewIntegrationStartResult) { r.CorrectionBudget = 3 }), "negotiated START correction budget is inconsistent"},
		{"no reasons", start(func(r *ReviewIntegrationStartResult) { r.RiskReasons = []reviewtransaction.RiskReason{} }), "negotiated START requires at least one risk reason"},
		{"tier", start(func(r *ReviewIntegrationStartResult) { r.RiskLevel = reviewtransaction.RiskMedium }), "negotiated START risk reasons do not match the frozen tier"},
		{"low lenses", start(func(r *ReviewIntegrationStartResult) { r.SelectedLenses = []string{reviewtransaction.LensRisk} }), "low-risk negotiated START cannot select lenses"},
		{"half trees", start(func(r *ReviewIntegrationStartResult) { r.BaseTree = tree }), "negotiated START candidate tree context is incomplete"},
		{"trees without manifest", start(func(r *ReviewIntegrationStartResult) { r.BaseTree, r.CandidateTree = tree, tree }), "negotiated START candidate context is incomplete"},
		{"repository context without reviewing", start(func(r *ReviewIntegrationStartResult) {
			r.RepositoryContext = &ReviewRepositoryContextReference{}
		}), "negotiated START repository context does not match the active reviewing authority"},
		{"reviewing without context", start(func(r *ReviewIntegrationStartResult) { r.State = reviewtransaction.StateReviewing }), "negotiated START repository context does not match the active reviewing authority"},
		{"continuation on non-reviewing", start(func(r *ReviewIntegrationStartResult) {
			r.NextTransition = &ReviewNextTransition{}
		}), "negotiated START status continuation does not match the active reviewing authority"},
		{"approved without acknowledgement", start(func(r *ReviewIntegrationStartResult) {
			r.Action, r.State = "closed", reviewtransaction.StateApproved
		}), "negotiated START acknowledgement does not match the approved zero-lens authority"},
		{"acknowledgement on created", start(func(r *ReviewIntegrationStartResult) {
			r.Acknowledgement = &ReviewTransitionExecution{}
		}), "negotiated START acknowledgement does not match the approved zero-lens authority"},
		{"subjects outside reviewing", start(func(r *ReviewIntegrationStartResult) {
			r.ArtifactSubjects = []reviewtransaction.ArtifactSubject{{}}
		}), "negotiated START cannot expose artifact subjects outside an active reviewing authority"},
	}
	for _, testCase := range cases {
		if got := contractR2ErrorText(testCase.result.Validate()); got != testCase.want {
			t.Errorf("%s: Validate = %q, want %q", testCase.name, got, testCase.want)
		}
	}
}

func TestContractR2StartRiskRules(t *testing.T) {
	reason := func(code reviewtransaction.RiskReasonCode, signal reviewtransaction.RiskSignal, path string) reviewtransaction.RiskReason {
		return reviewtransaction.RiskReason{Code: code, Signal: signal, Path: path}
	}
	levels := []struct {
		reasons []reviewtransaction.RiskReason
		want    reviewtransaction.RiskLevel
	}{
		{[]reviewtransaction.RiskReason{reason(reviewtransaction.RiskReasonNonExecutableOnly, "", "")}, reviewtransaction.RiskLow},
		{[]reviewtransaction.RiskReason{reason(reviewtransaction.RiskReasonExecutableChange, "", "a.go")}, reviewtransaction.RiskMedium},
		{[]reviewtransaction.RiskReason{reason(reviewtransaction.RiskReasonLargeChange, "", "")}, reviewtransaction.RiskHigh},
		{[]reviewtransaction.RiskReason{reason(reviewtransaction.RiskReasonLargeChange, "", ""), reason(reviewtransaction.RiskReasonNonExecutableOnly, "", "")}, reviewtransaction.RiskMedium},
		{[]reviewtransaction.RiskReason{reason(reviewtransaction.RiskReasonExecutableChange, "", "a.go"), reason(reviewtransaction.RiskReasonHotPath, reviewtransaction.SignalAuth, "a.go")}, reviewtransaction.RiskHigh},
		{[]reviewtransaction.RiskReason{}, reviewtransaction.RiskMedium},
	}
	for index, testCase := range levels {
		if got := reviewStartRiskLevel(testCase.reasons); got != testCase.want {
			t.Errorf("level case %d = %q, want %q", index, got, testCase.want)
		}
	}

	refusals := []struct {
		reasons []reviewtransaction.RiskReason
		want    string
	}{
		{nil, "negotiated START requires at least one risk reason"},
		{[]reviewtransaction.RiskReason{reason(reviewtransaction.RiskReasonNonExecutableOnly, "", ""), reason(reviewtransaction.RiskReasonLargeChange, "", "")}, "negotiated START risk reasons are not canonical"},
		{[]reviewtransaction.RiskReason{reason(reviewtransaction.RiskReasonLargeChange, "", ""), reason(reviewtransaction.RiskReasonLargeChange, "", "")}, "negotiated START risk reasons are not canonical"},
		{[]reviewtransaction.RiskReason{reason(reviewtransaction.RiskReasonHotPath, reviewtransaction.SignalShellProcess, "a")}, `invalid hot-path risk reason reviewtransaction.RiskReason{Code:"hot_path", Signal:"shell_process", Path:"a", OldMode:"", NewMode:""}`},
		{[]reviewtransaction.RiskReason{reason(reviewtransaction.RiskReasonServiceToken, reviewtransaction.SignalAuth, "")}, `invalid service-token risk reason reviewtransaction.RiskReason{Code:"service_token", Signal:"auth", Path:"", OldMode:"", NewMode:""}`},
		{[]reviewtransaction.RiskReason{reason(reviewtransaction.RiskReasonShellSource, reviewtransaction.SignalAuth, "a")}, `invalid shell/process risk reason reviewtransaction.RiskReason{Code:"shell_source", Signal:"auth", Path:"a", OldMode:"", NewMode:""}`},
		{[]reviewtransaction.RiskReason{reason(reviewtransaction.RiskReasonDangerousSink, reviewtransaction.SignalDangerousSink, "")}, `invalid dangerous-sink risk reason reviewtransaction.RiskReason{Code:"dangerous_sink", Signal:"dangerous_sink", Path:"", OldMode:"", NewMode:""}`},
		{[]reviewtransaction.RiskReason{reason(reviewtransaction.RiskReasonAgentEscalation, reviewtransaction.SignalAgentEscalation, "a")}, `invalid agent-escalation risk reason reviewtransaction.RiskReason{Code:"agent_escalation", Signal:"agent_escalation", Path:"a", OldMode:"", NewMode:""}`},
		{[]reviewtransaction.RiskReason{{Code: reviewtransaction.RiskReasonExecutableMode, Signal: reviewtransaction.SignalPermissions, Path: "a", OldMode: "100644", NewMode: "100644"}}, `invalid executable-mode risk reason reviewtransaction.RiskReason{Code:"executable_mode", Signal:"permissions", Path:"a", OldMode:"100644", NewMode:"100644"}`},
		{[]reviewtransaction.RiskReason{reason(reviewtransaction.RiskReasonLargeChange, "", "a")}, `invalid large-change risk reason reviewtransaction.RiskReason{Code:"large_change", Signal:"", Path:"a", OldMode:"", NewMode:""}`},
		{[]reviewtransaction.RiskReason{reason(reviewtransaction.RiskReasonNonExecutableOnly, reviewtransaction.SignalAuth, "")}, `invalid non-executable-only risk reason reviewtransaction.RiskReason{Code:"non_executable_only", Signal:"auth", Path:"", OldMode:"", NewMode:""}`},
		{[]reviewtransaction.RiskReason{reason(reviewtransaction.RiskReasonEmptyContent, "", "")}, `invalid fallback risk reason reviewtransaction.RiskReason{Code:"empty_content", Signal:"", Path:"", OldMode:"", NewMode:""}`},
		{[]reviewtransaction.RiskReason{reason("novel", "", "")}, `unsupported negotiated START risk reason "novel"`},
		{[]reviewtransaction.RiskReason{reason(reviewtransaction.RiskReasonHotPath, reviewtransaction.SignalUpdate, "a"), reason(reviewtransaction.RiskReasonHotPath, reviewtransaction.SignalPayments, "a")}, "negotiated START risk reasons are not canonical"},
		{[]reviewtransaction.RiskReason{reason(reviewtransaction.RiskReasonHotPath, reviewtransaction.SignalAuth, "a"), reason(reviewtransaction.RiskReasonHotPath, reviewtransaction.SignalAuth, "b")}, "<nil>"},
	}
	for index, testCase := range refusals {
		if got := contractR2ErrorText(validateReviewStartRiskReasons(testCase.reasons)); got != testCase.want {
			t.Errorf("reasons case %d = %q, want %q", index, got, testCase.want)
		}
	}

	lenses := []struct {
		risk   reviewtransaction.RiskLevel
		lenses []string
		prefix string
	}{
		{reviewtransaction.RiskLow, nil, "<nil>"},
		{reviewtransaction.RiskLow, []string{reviewtransaction.LensRisk}, "low-risk negotiated START cannot select lenses"},
		{reviewtransaction.RiskMedium, []string{reviewtransaction.LensReadability}, "<nil>"},
		{reviewtransaction.RiskHigh, []string{reviewtransaction.LensRisk, reviewtransaction.LensResilience, reviewtransaction.LensReadability, reviewtransaction.LensReliability}, "<nil>"},
		{reviewtransaction.RiskMedium, []string{}, "medium-risk negotiated START requires one to four supported lenses in canonical 4R order: "},
		{reviewtransaction.RiskHigh, []string{reviewtransaction.LensResilience, reviewtransaction.LensRisk}, "high-risk negotiated START requires one to four supported lenses in canonical 4R order: "},
		{"extreme", nil, `unsupported negotiated START risk "extreme"`},
	}
	for index, testCase := range lenses {
		got := contractR2ErrorText(validateReviewStartLenses(testCase.risk, testCase.lenses))
		if testCase.prefix == "<nil>" || !strings.HasSuffix(testCase.prefix, ": ") {
			if got != testCase.prefix {
				t.Errorf("lens case %d = %q, want %q", index, got, testCase.prefix)
			}
		} else if !strings.HasPrefix(got, testCase.prefix) || len(got) == len(testCase.prefix) {
			t.Errorf("lens case %d = %q, want prefix %q", index, got, testCase.prefix)
		}
	}
	for lens, want := range map[string]bool{
		"review-risk": true, "review-resilience": true, "review-readability": true, "review-reliability": true, "risk": false, "": false,
	} {
		if reviewStartSupportedLens(lens) != want {
			t.Errorf("reviewStartSupportedLens(%q) = %v", lens, !want)
		}
	}
	for _, testCase := range []struct {
		lines, budget int
		want          bool
	}{{0, 0, true}, {1, 1, true}, {9, 5, true}, {9, 4, false}, {-1, 0, false}} {
		if got := reviewContractCorrectionBudgetValid(testCase.lines, testCase.budget); got != testCase.want {
			t.Errorf("budget(%d,%d) = %v", testCase.lines, testCase.budget, got)
		}
	}
}

func TestContractR2StartAssessmentForFrozenAuthority(t *testing.T) {
	legacy := ReviewFacadeStartResult{Action: "replayed", RiskLevel: reviewtransaction.RiskMedium, ChangedLines: 10, SelectedLenses: []string{reviewtransaction.LensRisk}}
	if _, err := reviewStartAssessmentForFrozenAuthority(legacy, reviewtransaction.RiskAssessment{Level: reviewtransaction.RiskMedium, ChangedLines: 11}); contractR2ErrorText(err) != "negotiated START changed lines do not match frozen authority" {
		t.Fatalf("lines mismatch = %v", err)
	}
	same := reviewtransaction.RiskAssessment{Level: reviewtransaction.RiskMedium, ChangedLines: 10, Reasons: []reviewtransaction.RiskReason{{Code: reviewtransaction.RiskReasonConfigurationChange, Path: "x"}}}
	if got, err := reviewStartAssessmentForFrozenAuthority(legacy, same); err != nil || got.Reasons[0].Code != reviewtransaction.RiskReasonConfigurationChange {
		t.Fatalf("equal tier = %#v %v", got, err)
	}
	// A replayed medium authority keeps its tier against a later high
	// assessment, with one executable-change reason on the first path.
	raised := reviewtransaction.RiskAssessment{Level: reviewtransaction.RiskHigh, ChangedLines: 10, DominantLens: reviewtransaction.LensRisk,
		Reasons: []reviewtransaction.RiskReason{{Code: reviewtransaction.RiskReasonHotPath, Signal: reviewtransaction.SignalAuth, Path: "auth.go"}}}
	got, err := reviewStartAssessmentForFrozenAuthority(legacy, raised)
	if err != nil || got.Level != reviewtransaction.RiskMedium || got.DominantLens != "" || len(got.Reasons) != 1 ||
		got.Reasons[0] != (reviewtransaction.RiskReason{Code: reviewtransaction.RiskReasonExecutableChange, Path: "auth.go"}) {
		t.Fatalf("replayed medium = %#v %v", got, err)
	}
	created := legacy
	created.Action = "created"
	if _, err := reviewStartAssessmentForFrozenAuthority(created, raised); contractR2ErrorText(err) != "negotiated START risk assessment does not match frozen authority" {
		t.Fatalf("created mismatch = %v", err)
	}
	// A frozen high documentation authority keeps high against the later
	// medium readability assessment.
	high := ReviewFacadeStartResult{Action: "created", RiskLevel: reviewtransaction.RiskHigh, ChangedLines: 10,
		SelectedLenses: []string{reviewtransaction.LensRisk, reviewtransaction.LensResilience, reviewtransaction.LensReadability, reviewtransaction.LensReliability}}
	docs := reviewtransaction.RiskAssessment{Level: reviewtransaction.RiskMedium, ChangedLines: 10, DominantLens: reviewtransaction.LensReadability,
		Reasons: []reviewtransaction.RiskReason{{Code: reviewtransaction.RiskReasonLargeChange}, {Code: reviewtransaction.RiskReasonNonExecutableOnly}}}
	got, err = reviewStartAssessmentForFrozenAuthority(high, docs)
	if err != nil || got.Level != reviewtransaction.RiskHigh || got.DominantLens != "" || len(got.Reasons) != 1 || got.Reasons[0].Code != reviewtransaction.RiskReasonLargeChange {
		t.Fatalf("frozen high docs = %#v %v", got, err)
	}

	if _, err := newReviewIntegrationStartResult(ReviewFacadeStartResult{ChangedLines: 2}, reviewtransaction.RiskAssessment{ChangedLines: 3}, "", nil, nil, nil); contractR2ErrorText(err) != "negotiated START changed lines do not match frozen authority" {
		t.Fatalf("newReviewIntegrationStartResult mismatch = %v", err)
	}
	lowLegacy := ReviewFacadeStartResult{Action: "created", LineageID: "review-0123456789abcdef", State: reviewtransaction.StateInvalidated,
		RiskLevel: reviewtransaction.RiskLow, Projection: reviewtransaction.ProjectionWorkspace, ChangedFiles: 1, ChangedLines: 3, CorrectionBudget: 2}
	lowAssessment := reviewtransaction.RiskAssessment{Level: reviewtransaction.RiskLow, ChangedLines: 3, Reasons: []reviewtransaction.RiskReason{{Code: reviewtransaction.RiskReasonNonExecutableOnly}}}
	result, err := newReviewIntegrationStartResult(lowLegacy, lowAssessment, reviewtransaction.TargetCurrentChanges, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	encoded, _ := json.Marshal(result)
	want, _ := json.Marshal(contractR2LowRiskStart())
	if string(encoded) != string(want) {
		t.Fatalf("projected START =\n%s\nwant\n%s", encoded, want)
	}
	lowLegacy.CorrectionBudget = 9
	if _, err := newReviewIntegrationStartResult(lowLegacy, lowAssessment, reviewtransaction.TargetCurrentChanges, nil, nil, nil); contractR2ErrorText(err) != "validate negotiated START response: negotiated START correction budget is inconsistent" {
		t.Fatalf("invalid projection = %v", err)
	}
}

func TestContractR2StatusPhaseTimings(t *testing.T) {
	t.Setenv("LSH_STATUS_PHASE_TIMINGS", "")
	cases := []struct {
		env  string
		args []string
		want bool
	}{
		{"", nil, false},
		{"", []string{"--phase-timings"}, true},
		{"", []string{"--phase-timings=true"}, true},
		{"", []string{"--phase-timings=1"}, true},
		{"", []string{"--phase-timings=maybe"}, false},
		{"", []string{"--", "--phase-timings"}, false},
		{"", []string{"-phase-timings"}, false},
		{" true ", nil, true},
		{"1", []string{"--phase-timings=false"}, false},
		{"true", []string{"--phase-timings=maybe"}, true},
		{"yes", nil, false},
	}
	for _, testCase := range cases {
		t.Setenv(reviewStatusPhaseTimingsEnvVar, testCase.env)
		if got := reviewStatusPhaseTimingsEnabled(testCase.args); got != testCase.want {
			t.Errorf("env %q args %v = %v, want %v", testCase.env, testCase.args, got, testCase.want)
		}
	}
	if reviewStatusPhaseTimingsEnvVar != "LSH_STATUS_PHASE_TIMINGS" {
		t.Fatalf("env var = %q", reviewStatusPhaseTimingsEnvVar)
	}
	original := reviewStatusPhaseTimingsWriter
	t.Cleanup(func() { reviewStatusPhaseTimingsWriter = original })
	var buffer bytes.Buffer
	reviewStatusPhaseTimingsWriter = &buffer
	emitReviewStatusPhaseTimings(nil)
	if buffer.Len() != 0 {
		t.Fatalf("nil timings wrote %q", buffer.String())
	}
	timings := reviewtransaction.NewStatusPhaseTimings()
	emitReviewStatusPhaseTimings(timings)
	if buffer.String() != timings.Snapshot().FormatSummary()+"\n" {
		t.Fatalf("timings line = %q", buffer.String())
	}
	reviewStatusPhaseTimingsWriter = nil
	emitReviewStatusPhaseTimings(timings)
}

func TestContractR2StatusStartOptionsPreflight(t *testing.T) {
	contract := ReviewIntegrationContractV2
	if reviewStatusStartOptionsDeclared([]string{"--cwd", "/repo", "--next-transition"}) {
		t.Fatal("no START option declared")
	}
	for _, args := range [][]string{{"--lenses="}, {"-escalate-item", "1"}, {"--request-context", "x"}, {"--next-transition", "--lenses-reason=r"}} {
		if !reviewStatusStartOptionsDeclared(args) {
			t.Errorf("%v must declare a START option", args)
		}
	}
	// Counting stops at the first non-flag and at "--"; a value-taking flag
	// consumes the following argument.
	for _, args := range [][]string{{"positional", "--lenses", "x"}, {"--", "--lenses", "x"}, {"--cwd", "--lenses"}} {
		if reviewStatusStartOptionsDeclared(args) {
			t.Errorf("%v must not declare a START option", args)
		}
	}
	options, err := parseReviewStatusStartOptions([]string{"--cwd", "/repo"}, false, contract, "", "", "", "", "")
	if err != nil || options.declared() || len(options.arguments()) != 0 {
		t.Fatalf("no options = %#v %v", options, err)
	}

	requestFile := filepath.Join(t.TempDir(), "request.md")
	if err := os.WriteFile(requestFile, []byte("Please add the flag.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	refusals := []struct {
		name                                                  string
		args                                                  []string
		next                                                  bool
		source, item, reason, lenses, lensesReason, want, pre string
	}{
		{name: "needs next transition", args: []string{"--escalate-item", "3"}, item: "3",
			want: "review status --request-context, --escalate-item, --escalate-reason, --lenses, and --lenses-reason preflight the fresh START a next transition renders, so they require --next-transition; rerun `lsh review status --contract lsh.review-integration/v2 --next-transition` with them"},
		{name: "repeat", args: []string{"--lenses", "a", "--lenses", "b"}, next: true, lenses: "b", want: "review status repeats --lenses"},
		{name: "empty request", args: []string{"--request-context", " "}, next: true, source: " ", want: "review status --request-context requires the path of a request file"},
		{name: "missing request", args: []string{"--request-context", "/nonexistent/request.md"}, next: true, source: "/nonexistent/request.md", pre: "review status --request-context names a file START cannot freeze: "},
		{name: "unpaired", args: []string{"--escalate-item", "3"}, next: true, item: "3",
			want: "review status --escalate-item and --escalate-reason must be passed together; rerun `lsh review status --contract lsh.review-integration/v2 --next-transition --escalate-item <1-6> --escalate-reason <text>`"},
		{name: "bad item", args: []string{"--escalate-item", "9", "--escalate-reason", "r"}, next: true, item: "9", reason: "r",
			want: "review status --escalate-item \"9\" must be an integer from 1 to 6 naming a high-risk item; rerun `lsh review status --contract lsh.review-integration/v2 --next-transition --escalate-item <1-6> --escalate-reason <text>`"},
		{name: "bad reason", args: []string{"--escalate-item", "2", "--escalate-reason", " "}, next: true, item: "2", reason: " ",
			want: "review status --escalate-reason must be non-empty and at most " + strconv.Itoa(reviewtransaction.AgentEscalationReasonMax) + " characters; rerun `lsh review status --contract lsh.review-integration/v2 --next-transition --escalate-item <1-6> --escalate-reason <text>` with a one-line reason"},
		{name: "unpaired lenses", args: []string{"--lenses", "review-risk"}, next: true, lenses: "review-risk", pre: "review status --lenses and --lenses-reason must be passed together; "},
	}
	for _, testCase := range refusals {
		_, err := parseReviewStatusStartOptions(testCase.args, testCase.next, contract, testCase.source, testCase.item, testCase.reason, testCase.lenses, testCase.lensesReason)
		got := contractR2ErrorText(err)
		if testCase.pre != "" {
			if !strings.HasPrefix(got, testCase.pre) {
				t.Errorf("%s: %q, want prefix %q", testCase.name, got, testCase.pre)
			}
			continue
		}
		if got != testCase.want {
			t.Errorf("%s: %q, want %q", testCase.name, got, testCase.want)
		}
	}
	_, err = parseReviewStatusStartOptions([]string{"--lenses", "review-risk"}, true, contract, "", "", "", "review-risk", "")
	if got := contractR2ErrorText(err); strings.Contains(got, "review start") || !strings.Contains(got, "`lsh review status --contract lsh.review-integration/v2 --next-transition --lenses") {
		t.Fatalf("lens refusal not reworded for STATUS: %q", got)
	}

	args := []string{"--request-context", requestFile, "--escalate-item", "2", "--escalate-reason", "touches auth", "--lenses", "review-risk", "--lenses-reason", "auth only"}
	options, err = parseReviewStatusStartOptions(args, true, contract, requestFile, "2", "touches auth", "review-risk", "auth only")
	if err != nil || !options.declared() {
		t.Fatalf("valid options = %#v %v", options, err)
	}
	var rendered []string
	for _, argument := range options.arguments() {
		rendered = append(rendered, argument.Name+"="+argument.Value)
	}
	want := "request-context=" + requestFile + "|escalate-item=2|escalate-reason=touches auth|lenses=review-risk|lenses-reason=auth only"
	if strings.Join(rendered, "|") != want {
		t.Fatalf("rendered = %s\nwant %s", strings.Join(rendered, "|"), want)
	}

	if err := reviewStatusStartOptionsUnapplied(reviewStartPreflightOptions{}, nil, contract); err != nil {
		t.Fatalf("undeclared options refused: %v", err)
	}
	fresh := &ReviewNextTransition{Kind: reviewNextTransitionExecute, ReasonCode: "fresh_target_ready", Execute: &ReviewTransitionExecution{Operation: "review.start"}}
	if err := reviewStatusStartOptionsUnapplied(options, fresh, contract); err != nil {
		t.Fatalf("fresh START refused: %v", err)
	}
	if got := contractR2ErrorText(reviewStatusStartOptionsUnapplied(options, nil, contract)); got != "review status --request-context, --escalate-item, and --escalate-reason only preflight a fresh START, but the next transition is none \"none\"; rerun `lsh review status --contract lsh.review-integration/v2 --next-transition` without them and follow its transition, then pass them again to the STATUS that offers review.start" {
		t.Fatalf("unapplied none = %q", got)
	}
	stop := &ReviewNextTransition{Kind: reviewNextTransitionStop, ReasonCode: "review_disabled"}
	if got := contractR2ErrorText(reviewStatusStartOptionsUnapplied(options, stop, contract)); !strings.Contains(got, "the next transition is stop \"review_disabled\";") {
		t.Fatalf("unapplied stop = %q", got)
	}
}

func contractR2Git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	command := exec.Command("git", append([]string{"-c", "user.name=Contract", "-c", "user.email=contract@example.invalid", "-c", "commit.gpgsign=false"}, args...)...)
	command.Dir = dir
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, output)
	}
	return strings.TrimSpace(string(output))
}

func contractR2Repo(t *testing.T) string {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("LSH_HOME", "")
	repo := t.TempDir()
	contractR2Git(t, repo, "init", "-q", "-b", "main")
	if err := os.WriteFile(filepath.Join(repo, "a.txt"), []byte("one\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	contractR2Git(t, repo, "add", "a.txt")
	contractR2Git(t, repo, "commit", "-q", "-m", "init")
	return repo
}

func TestContractR2AtomicStartLineageDerivation(t *testing.T) {
	repo := contractR2Repo(t)
	ctx := reviewtransaction.WithGitIdentityMemo(context.Background())
	target := contractR2SHA("7")
	lineage, err := reviewAtomicStartLineage(ctx, repo, "  "+target+"\n")
	if err != nil {
		t.Fatal(err)
	}
	lease, err := reviewtransaction.OpenRepositoryIdentityLease(ctx, repo)
	if err != nil {
		t.Fatal(err)
	}
	preimage := []byte(`{"worktree_identity":` + string(mustContractR2JSON(t, lease.Identity().RepositoryRef)) + `,"target_identity":` + string(mustContractR2JSON(t, target)) + `}`)
	sum := sha256.Sum256(append([]byte("lsh.review-start-lineage/v3\x00"), preimage...))
	if want := "review-" + hex.EncodeToString(sum[:])[:16]; lineage != want {
		t.Fatalf("lineage = %q, want %q", lineage, want)
	}
	again, err := reviewAtomicStartLineage(ctx, repo, target)
	if err != nil || again != lineage {
		t.Fatalf("derivation not stable: %q %v", again, err)
	}
	other, _ := reviewAtomicStartLineage(ctx, repo, contractR2SHA("8"))
	if other == lineage || !strings.HasPrefix(other, "review-") || len(other) != len("review-")+16 {
		t.Fatalf("other target lineage = %q", other)
	}

	// An explicit free selector wins, a recovery successor wins over it, and
	// blank selectors fall back to the derivation.
	if got, err := reviewStatusStartLineage(ctx, repo, target, " review-explicit ", ""); err != nil || got != "review-explicit" {
		t.Fatalf("explicit = %q %v", got, err)
	}
	if got, err := reviewStatusStartLineage(ctx, repo, target, "review-explicit", " review-successor "); err != nil || got != "review-successor" {
		t.Fatalf("successor = %q %v", got, err)
	}
	if got, err := reviewStatusStartLineage(ctx, repo, target, " ", ""); err != nil || got != lineage {
		t.Fatalf("derived = %q %v", got, err)
	}
	if record, err := reviewStatusContinuationAuthority(ctx, repo, target, ReviewIntegrationContractV2); err != nil || record.State.LineageID != "" {
		t.Fatalf("empty slot continuation = %#v %v", record.State.LineageID, err)
	}
	if _, err := reviewAtomicStartLineage(ctx, t.TempDir(), target); err == nil {
		t.Fatal("a directory outside git must not derive a lineage")
	}
	if findings, err := reviewStatusNonBlockingFindings(ctx, repo, reviewtransaction.TargetStatusResult{Applicability: reviewtransaction.TargetApplicabilityUnrelated}); findings != nil || err != nil {
		t.Fatalf("non-blocking findings outside a current authority = %v %v", findings, err)
	}
	if findings, err := reviewStatusNonBlockingFindings(ctx, repo, reviewtransaction.TargetStatusResult{
		Applicability: reviewtransaction.TargetApplicabilityCurrent, AuthorityVersion: reviewtransaction.AuthorityVersionCompact, State: reviewtransaction.StateReviewing,
	}); findings != nil || err != nil {
		t.Fatalf("non-blocking findings while reviewing = %v %v", findings, err)
	}
}

func mustContractR2JSON(t *testing.T, value string) []byte {
	t.Helper()
	encoded, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return encoded
}

func TestContractR2NegotiatedStatusEmitsV9(t *testing.T) {
	repo := contractR2Repo(t)
	if err := os.WriteFile(filepath.Join(repo, "a.txt"), []byte("two\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	before := contractR2Git(t, repo, "status", "--porcelain=v1")
	var stdout bytes.Buffer
	err := RunReview([]string{"status", "--cwd", repo, "--contract", ReviewIntegrationContractV2, "--next-transition"}, &stdout)
	if err != nil {
		t.Fatalf("status: %v\n%s", err, stdout.String())
	}
	var document map[string]json.RawMessage
	if err := json.Unmarshal(stdout.Bytes(), &document); err != nil {
		t.Fatalf("decode %s: %v", stdout.String(), err)
	}
	var schema, operation, contractValue string
	_ = json.Unmarshal(document["schema"], &schema)
	_ = json.Unmarshal(document["operation"], &operation)
	_ = json.Unmarshal(document["contract"], &contractValue)
	if schema != "lsh.review-integration.status/v9" || operation != "review.status" || contractValue != "lsh.review-integration/v2" {
		t.Fatalf("identity = %q %q %q", schema, operation, contractValue)
	}
	keys := contractR2TopLevelKeys(t, stdout.Bytes())
	if len(keys) < 4 || strings.Join(keys[:4], ",") != "schema,contract,operation,applicability" {
		t.Fatalf("key order = %v", keys)
	}
	var decoded ReviewTargetStatusResult
	if err := json.Unmarshal(stdout.Bytes(), &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.Projection.Schema != ReviewIntegrationProjectionSchema || decoded.TargetIdentity != decoded.Projection.CurrentSnapshotIdentity {
		t.Fatalf("projection = %#v", decoded.Projection)
	}
	if after := contractR2Git(t, repo, "status", "--porcelain=v1"); after != before {
		t.Fatalf("STATUS changed the worktree: %q -> %q", before, after)
	}
}

func contractR2TopLevelKeys(t *testing.T, payload []byte) []string {
	t.Helper()
	decoder := json.NewDecoder(bytes.NewReader(payload))
	if _, err := decoder.Token(); err != nil {
		t.Fatal(err)
	}
	var keys []string
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			t.Fatal(err)
		}
		keys = append(keys, token.(string))
		var skip json.RawMessage
		if err := decoder.Decode(&skip); err != nil {
			t.Fatal(err)
		}
	}
	return keys
}
