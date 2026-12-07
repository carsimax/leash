package reviewtransaction

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// Characterization tests for unit T11 (docs/specs/go/reviewtransaction-t11.md):
// target_status.go and target_status_projection.go.

func contractT11JSON(t *testing.T, value any) string {
	t.Helper()
	payload, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return string(payload)
}

func contractT11Same(t *testing.T, label, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("%s:\n got: %s\nwant: %s", label, got, want)
	}
}

func contractT11SHA(digit string) string { return "sha256:" + strings.Repeat(digit, 64) }

func contractT11Tree(digit string) string { return strings.Repeat(digit, 40) }

func TestContractT11Constants(t *testing.T) {
	got := []string{
		string(TargetApplicabilityCurrent), string(TargetApplicabilityUnrelated),
		string(TargetApplicabilityAmbiguous), string(TargetApplicabilityCorrupted),
		string(TargetStatusActionStart), string(TargetStatusActionValidate), string(TargetStatusActionRecover),
		string(TargetStatusActionMaintainer), string(TargetStatusActionSelectLineage),
		string(TargetStatusActionRepairAuthority), string(TargetStatusActionStop),
		string(TargetStatusActionCollect), string(TargetStatusActionExecute),
		string(ReplayabilityNotReplayable), string(ReplayabilityExactReplaySafe),
		string(ReplayabilityStatusRequired), string(ReplayabilityManualActionRequired),
	}
	want := []string{
		"current_target", "unrelated", "ambiguous", "corrupted",
		"start", "validate", "recover", "maintainer_action", "select_lineage", "repair_authority", "stop",
		"collect", "execute",
		"not_replayable", "exact_replay_safe", "status_required", "manual_action_required",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("constants = %q", got)
	}
	if targetStatusCompactAuthorityReadAttempts != 3 || selectorlessCommittedBaseDiffAncestorLimit != 64 {
		t.Errorf("limits = %d, %d", targetStatusCompactAuthorityReadAttempts, selectorlessCommittedBaseDiffAncestorLimit)
	}
}

func TestContractT11ResultFormat(t *testing.T) {
	contractT11Same(t, "zero result", contractT11JSON(t, TargetStatusResult{}),
		`{"applicability":"","action":"","replayability":"","target_identity":"","projection":{"kind":"","projection":"","base_tree":"","initial_review_tree":"","current_candidate_tree":"","paths_digest":"","paths":null,"intended_untracked":null,"intended_untracked_proof":"","initial_snapshot_identity":"","current_snapshot_identity":""},"candidate_lineage_ids":null}`)
	full := TargetStatusResult{
		Applicability: TargetApplicabilityCurrent, AuthorityVersion: AuthorityVersionCompact, LineageID: "lineage-one",
		State: StateEscalated, Generation: 2, Revision: contractT11SHA("1"), Action: TargetStatusActionRecover,
		ActionDisposition: RecoveryEscalated, Replayability: ReplayabilityManualActionRequired,
		OriginalChangedLines: 12, Tier: RiskHigh, CorrectionBudget: 3, CorrectionBudgetPolicy: "floor",
		SelectedLenses: []string{"risk"}, TargetIdentity: contractT11SHA("2"), AuthorityTargetIdentity: contractT11SHA("3"),
		Projection: TargetProjectionStatus{
			Kind: TargetBaseDiff, Projection: ProjectionStaged, BaseTree: contractT11Tree("a"),
			InitialReviewTree: contractT11Tree("b"), CurrentCandidateTree: contractT11Tree("c"),
			PathsDigest: contractT11SHA("4"), Paths: []string{"a.go"}, IntendedUntracked: []string{},
			IntendedUntrackedProof: contractT11SHA("5"), InitialSnapshotIdentity: contractT11SHA("6"),
			CurrentSnapshotIdentity: contractT11SHA("7"),
		},
		CandidateLineageIDs: []string{},
		Escalation:          &CompactEscalationEvidence{Cause: "correction_budget_exceeded", FindingIDs: []string{"f1"}},
		Decision:            TargetStatusDecision{CandidateRelation: TargetApplicabilityCurrent},
		authorityTargetKind: TargetBaseDiff, frozenReviewing: true,
	}
	contractT11Same(t, "full result", contractT11JSON(t, full),
		`{"applicability":"current_target","authority_version":"compact-v2","lineage_id":"lineage-one","state":"escalated","generation":2,"revision":"sha256:1111111111111111111111111111111111111111111111111111111111111111","action":"recover","action_disposition":"escalated","replayability":"manual_action_required","original_changed_lines":12,"tier":"high","correction_budget":3,"correction_budget_policy":"floor","selected_lenses":["risk"],"target_identity":"sha256:2222222222222222222222222222222222222222222222222222222222222222","authority_target_identity":"sha256:3333333333333333333333333333333333333333333333333333333333333333","projection":{"kind":"base-diff","projection":"staged","base_tree":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","initial_review_tree":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb","current_candidate_tree":"cccccccccccccccccccccccccccccccccccccccc","paths_digest":"sha256:4444444444444444444444444444444444444444444444444444444444444444","paths":["a.go"],"intended_untracked":[],"intended_untracked_proof":"sha256:5555555555555555555555555555555555555555555555555555555555555555","initial_snapshot_identity":"sha256:6666666666666666666666666666666666666666666666666666666666666666","current_snapshot_identity":"sha256:7777777777777777777777777777777777777777777777777777777777777777"},"candidate_lineage_ids":[],"escalation":{"cause":"correction_budget_exceeded","finding_ids":["f1"]}}`)
	empty := TargetStatusResult{SelectedLenses: []string{}}
	if strings.Contains(contractT11JSON(t, empty), "selected_lenses") {
		t.Error("an empty selected_lenses slice must be omitted")
	}
}

func contractT11ProjectionSnapshot() Snapshot {
	return Snapshot{
		Kind: TargetBaseDiff, Projection: ProjectionStaged, BaseTree: contractT11Tree("a"), CandidateTree: contractT11Tree("c"),
		PathsDigest: contractT11SHA("4"), Paths: []string{"a.go"}, IntendedUntracked: []string{"u.txt"},
		IntendedUntrackedProof: contractT11SHA("5"), Identity: contractT11SHA("7"), LedgerIDs: []string{"x"},
	}
}

func TestContractT11ProjectionMapping(t *testing.T) {
	live := contractT11ProjectionSnapshot()
	projection := targetProjectionFromSnapshot(live)
	want := TargetProjectionStatus{
		Kind: TargetBaseDiff, Projection: ProjectionStaged, BaseTree: contractT11Tree("a"),
		InitialReviewTree: contractT11Tree("c"), CurrentCandidateTree: contractT11Tree("c"),
		PathsDigest: contractT11SHA("4"), Paths: []string{"a.go"}, IntendedUntracked: []string{"u.txt"},
		IntendedUntrackedProof: contractT11SHA("5"), InitialSnapshotIdentity: contractT11SHA("7"), CurrentSnapshotIdentity: contractT11SHA("7"),
	}
	if !reflect.DeepEqual(projection, want) {
		t.Errorf("targetProjectionFromSnapshot = %+v", projection)
	}
	live.Paths[0] = "mutated"
	if projection.Paths[0] != "a.go" {
		t.Error("projection paths alias the snapshot")
	}
	nilPaths := targetProjectionFromSnapshot(Snapshot{})
	if nilPaths.Paths != nil || nilPaths.IntendedUntracked != nil {
		t.Errorf("nil slices must stay nil: %#v", nilPaths)
	}
	state := CompactState{InitialSnapshot: Snapshot{CandidateTree: contractT11Tree("b"), Identity: contractT11SHA("6")}}
	compact := targetProjectionFromCompact(state, projection)
	want.InitialReviewTree, want.InitialSnapshotIdentity = contractT11Tree("b"), contractT11SHA("6")
	if !reflect.DeepEqual(compact, want) {
		t.Errorf("targetProjectionFromCompact = %+v", compact)
	}
}

func TestContractT11StateActionTable(t *testing.T) {
	type row struct {
		action      TargetStatusAction
		replay      Replayability
		disposition RecoveryDisposition
	}
	stop := row{TargetStatusActionStop, ReplayabilityManualActionRequired, ""}
	table := map[State]row{
		StateReviewing: stop, StateCorrectionRequired: stop, StateValidating: stop, StateApproved: stop,
		StateInvalidated: {TargetStatusActionRecover, ReplayabilityManualActionRequired, RecoveryInvalidated},
		StateEscalated:   {TargetStatusActionMaintainer, ReplayabilityManualActionRequired, ""},
		StateUnreviewed:  stop, StateFixRequired: stop, "": stop, "other": stop,
	}
	for state, want := range table {
		action, replay, disposition := targetStatusAction(state)
		if (row{action, replay, disposition}) != want {
			t.Errorf("%q: got %q %q %q", state, action, replay, disposition)
		}
	}
}

func contractT11Record(state State) CompactRecord {
	return CompactRecord{Revision: contractT11SHA("9"), State: CompactState{
		LineageID: "lineage-one", Generation: 3, State: state,
		InitialSnapshot: Snapshot{Kind: TargetBaseDiff, Projection: ProjectionStaged, CandidateTree: contractT11Tree("b"), Identity: contractT11SHA("6"),
			BaseTree: contractT11Tree("a"), Paths: []string{"frozen.go"}},
		CurrentSnapshot:      Snapshot{Identity: contractT11SHA("8")},
		RiskLevel:            RiskMedium,
		SelectedLenses:       []string{"risk", "reliability"},
		OriginalChangedLines: 40, CorrectionBudget: 3, CorrectionBudgetPolicy: "floor",
		FixFindingIDs: []string{"f1"}, CumulativeCorrectionLines: 5,
	}}
}

func TestContractT11CandidateResultTable(t *testing.T) {
	base := TargetStatusResult{TargetIdentity: contractT11SHA("2"), Projection: targetProjectionFromSnapshot(contractT11ProjectionSnapshot()), CandidateLineageIDs: []string{}}
	type want struct {
		action      TargetStatusAction
		replay      Replayability
		disposition RecoveryDisposition
	}
	cases := []struct {
		name   string
		state  State
		adjust func(*targetStatusCandidate)
		want   want
	}{
		{"approved", StateApproved, nil, want{TargetStatusActionStop, ReplayabilityManualActionRequired, ""}},
		{"reviewing", StateReviewing, nil, want{TargetStatusActionStop, ReplayabilityManualActionRequired, ""}},
		{"invalidated", StateInvalidated, nil, want{TargetStatusActionRecover, ReplayabilityManualActionRequired, RecoveryInvalidated}},
		{"escalated stops", StateEscalated, nil, want{TargetStatusActionStop, ReplayabilityManualActionRequired, ""}},
		{"correction open", StateCorrectionRequired, nil, want{TargetStatusActionStop, ReplayabilityManualActionRequired, ""}},
		{"correction consumed", StateCorrectionRequired, func(c *targetStatusCandidate) {
			c.compact.State.CorrectionAttempts = []CompactCorrectionAttempt{{}}
		}, want{TargetStatusActionStop, ReplayabilityManualActionRequired, ""}},
		{"recovery", StateApproved, func(c *targetStatusCandidate) {
			c.correctionRecovery, c.recoveryDisposition = true, RecoveryScopeChanged
		}, want{TargetStatusActionRecover, ReplayabilityManualActionRequired, RecoveryScopeChanged}},
		{"escalated recovery", StateEscalated, func(c *targetStatusCandidate) {
			c.correctionRecovery, c.recoveryDisposition, c.selectorFreeAccountingOnlyRecovery = true, RecoveryEscalated, true
		}, want{TargetStatusActionRecover, ReplayabilityManualActionRequired, RecoveryEscalated}},
		{"frozen drifted", StateReviewing, func(c *targetStatusCandidate) {
			c.frozenReviewing, c.frozenReviewingDrifted, c.correctionRecovery, c.recoveryDisposition = true, true, true, RecoveryInvalidated
		}, want{TargetStatusActionStop, ReplayabilityManualActionRequired, ""}},
		{"frozen pending", StateReviewing, func(c *targetStatusCandidate) {
			c.frozenReviewing, c.frozenReviewingPendingSlots, c.frozenReviewingDrifted = true, true, true
		}, want{TargetStatusActionStop, ReplayabilityManualActionRequired, ""}},
		{"frozen pending invalidated", StateInvalidated, func(c *targetStatusCandidate) {
			c.frozenReviewing, c.frozenReviewingPendingSlots = true, true
		}, want{TargetStatusActionRecover, ReplayabilityManualActionRequired, RecoveryInvalidated}},
	}
	for _, tc := range cases {
		record := contractT11Record(tc.state)
		candidate := targetStatusCandidate{version: AuthorityVersionCompact, lineage: "lineage-one", compact: &record}
		if tc.adjust != nil {
			tc.adjust(&candidate)
		}
		got := targetStatusForCandidate(base, candidate)
		if got.Action != tc.want.action || got.Replayability != tc.want.replay || got.ActionDisposition != tc.want.disposition {
			t.Errorf("%s: got %q %q %q", tc.name, got.Action, got.Replayability, got.ActionDisposition)
		}
		if got.Applicability != TargetApplicabilityCurrent || got.AuthorityVersion != AuthorityVersionCompact || got.LineageID != "lineage-one" ||
			got.State != tc.state || got.Generation != 3 || got.Revision != contractT11SHA("9") || got.AuthorityTargetIdentity != contractT11SHA("8") ||
			got.OriginalChangedLines != 40 || got.Tier != RiskMedium || got.CorrectionBudget != 3 || got.CorrectionBudgetPolicy != "floor" ||
			!reflect.DeepEqual(got.SelectedLenses, []string{"risk", "reliability"}) {
			t.Errorf("%s: copied fields = %+v", tc.name, got)
		}
		if got.Projection.InitialReviewTree != contractT11Tree("b") || got.Projection.InitialSnapshotIdentity != contractT11SHA("6") {
			t.Errorf("%s: projection = %+v", tc.name, got.Projection)
		}
		if got.authorityTargetKind != TargetBaseDiff || got.authorityProjection != ProjectionStaged {
			t.Errorf("%s: authority selector = %q %q", tc.name, got.authorityTargetKind, got.authorityProjection)
		}
		if candidate.frozenReviewing {
			if got.TargetIdentity != contractT11SHA("6") || got.Projection.CurrentCandidateTree != contractT11Tree("b") || !got.frozenReviewing {
				t.Errorf("%s: frozen projection = %s %+v", tc.name, got.TargetIdentity, got.Projection)
			}
		} else if got.TargetIdentity != contractT11SHA("2") || got.Projection.CurrentCandidateTree != contractT11Tree("c") {
			t.Errorf("%s: live projection = %s %+v", tc.name, got.TargetIdentity, got.Projection)
		}
		if (tc.state == StateEscalated) != (got.Escalation != nil) {
			t.Errorf("%s: escalation = %+v", tc.name, got.Escalation)
		}
		if got.selectorFreeAccountingOnlyRecovery != (tc.name == "escalated recovery") {
			t.Errorf("%s: selector-free flag = %v", tc.name, got.selectorFreeAccountingOnlyRecovery)
		}
	}
	escalated := contractT11Record(StateEscalated)
	got := targetStatusForCandidate(base, targetStatusCandidate{compact: &escalated})
	contractT11Same(t, "escalation", contractT11JSON(t, got.Escalation), `{"cause":"correction_budget_exceeded","finding_ids":["f1"]}`)
}

func TestContractT11FailureAndCorruption(t *testing.T) {
	base := TargetStatusResult{TargetIdentity: contractT11SHA("2"), CandidateLineageIDs: []string{"x"}, Projection: TargetProjectionStatus{Kind: TargetCurrentChanges}}
	corrupted := corruptedTargetStatus(base)
	if corrupted.Applicability != TargetApplicabilityCorrupted || corrupted.Action != TargetStatusActionRepairAuthority ||
		corrupted.Replayability != ReplayabilityManualActionRequired || corrupted.TargetIdentity != base.TargetIdentity ||
		!reflect.DeepEqual(corrupted.CandidateLineageIDs, []string{"x"}) {
		t.Errorf("corruptedTargetStatus = %+v", corrupted)
	}
	result, err := targetStatusFailure(base, errors.New("damaged record"))
	if err != nil || !reflect.DeepEqual(result, corrupted) {
		t.Errorf("content failure = %+v, %v", result, err)
	}
	for _, operational := range []error{context.Canceled, context.DeadlineExceeded, ErrConcurrentUpdate} {
		result, err := targetStatusFailure(base, operational)
		if !errors.Is(err, operational) || !reflect.DeepEqual(result, TargetStatusResult{}) {
			t.Errorf("operational %v = %+v, %v", operational, result, err)
		}
	}
}

func TestContractT11DecisionProjectionTable(t *testing.T) {
	result := func(kind TargetKind, projection Projection, action TargetStatusAction) TargetStatusResult {
		return TargetStatusResult{
			Applicability: TargetApplicabilityCurrent, Action: action, TargetIdentity: contractT11SHA("2"),
			Projection: TargetProjectionStatus{Kind: kind, Projection: projection, BaseTree: contractT11Tree("a"), IntendedUntracked: []string{"u.txt"}},
		}
	}
	selector := func(kind TargetKind, projection Projection, base string) Target {
		value := Target{Kind: kind, Projection: projection, IntendedUntracked: []string{"u.txt"}}
		value.BaseRef = base
		return value
	}
	type input struct {
		name      string
		result    TargetStatusResult
		authority TargetKind
		authProj  Projection
		state     State
		disp      RecoveryDisposition
		free      bool
		frozen    bool
	}
	type output struct {
		selector Target
		recovery *Target
		free     bool
	}
	tree := contractT11Tree("a")
	ptr := func(value Target) *Target { return &value }
	cases := []struct {
		in   input
		want output
	}{
		{input{name: "start current", result: result(TargetCurrentChanges, "", TargetStatusActionStart)},
			output{selector: selector(TargetCurrentChanges, ProjectionWorkspace, "")}},
		{input{name: "start base-diff", result: result(TargetBaseDiff, ProjectionStaged, TargetStatusActionStart)},
			output{selector: selector(TargetBaseDiff, ProjectionStaged, tree)}},
		{input{name: "stop overlay", result: result(TargetBaseWorkspaceOverlay, "", TargetStatusActionStop), frozen: true},
			output{selector: selector(TargetBaseWorkspaceOverlay, ProjectionWorkspace, tree)}},
		{input{name: "fix-diff keeps no base", result: result(TargetFixDiff, "", TargetStatusActionStop)},
			output{selector: selector(TargetFixDiff, ProjectionWorkspace, "")}},
		{input{name: "selector-free", result: result(TargetCurrentChanges, "", TargetStatusActionRecover), free: true, authority: TargetBaseDiff},
			output{selector: selector(TargetCurrentChanges, ProjectionWorkspace, ""), free: true}},
		{input{name: "same kind defaults", result: result(TargetCurrentChanges, "", TargetStatusActionRecover), disp: RecoveryInvalidated},
			output{selector: selector(TargetCurrentChanges, ProjectionWorkspace, ""), recovery: ptr(selector(TargetCurrentChanges, ProjectionWorkspace, ""))}},
		{input{name: "kind mismatch", result: result(TargetBaseDiff, "", TargetStatusActionRecover), authority: TargetCurrentChanges, disp: RecoveryScopeChanged, state: StateCorrectionRequired},
			output{selector: selector(TargetBaseDiff, ProjectionWorkspace, tree)}},
		{input{name: "approved rebased", result: result(TargetBaseDiff, "", TargetStatusActionRecover), authority: TargetCurrentChanges, disp: RecoveryScopeChanged, state: StateApproved},
			output{selector: selector(TargetBaseDiff, ProjectionWorkspace, tree), recovery: ptr(selector(TargetBaseDiff, ProjectionWorkspace, tree))}},
		{input{name: "approved rebased staged authority", result: result(TargetBaseDiff, "", TargetStatusActionRecover), authority: TargetCurrentChanges, authProj: ProjectionStaged, disp: RecoveryScopeChanged, state: StateApproved},
			output{selector: selector(TargetBaseDiff, ProjectionWorkspace, tree), recovery: ptr(selector(TargetBaseDiff, ProjectionWorkspace, tree))}},
		{input{name: "staged scope recovery", result: result(TargetBaseWorkspaceOverlay, ProjectionStaged, TargetStatusActionRecover), authority: TargetBaseDiff, disp: RecoveryScopeChanged, state: StateCorrectionRequired},
			output{selector: selector(TargetBaseWorkspaceOverlay, ProjectionStaged, tree), recovery: ptr(selector(TargetBaseWorkspaceOverlay, ProjectionStaged, tree))}},
		{input{name: "staged scope wrong state", result: result(TargetBaseWorkspaceOverlay, ProjectionStaged, TargetStatusActionRecover), authority: TargetBaseDiff, disp: RecoveryScopeChanged, state: StateEscalated},
			output{selector: selector(TargetBaseWorkspaceOverlay, ProjectionStaged, tree)}},
		{input{name: "escalated staged overlay", result: result(TargetBaseWorkspaceOverlay, ProjectionStaged, TargetStatusActionRecover), authority: TargetBaseDiff, disp: RecoveryEscalated, state: StateEscalated},
			output{selector: selector(TargetBaseWorkspaceOverlay, ProjectionStaged, tree), recovery: ptr(selector(TargetBaseWorkspaceOverlay, ProjectionStaged, tree))}},
		{input{name: "invalidated staged overlay", result: result(TargetBaseWorkspaceOverlay, ProjectionStaged, TargetStatusActionRecover), authority: TargetBaseWorkspaceOverlay, disp: RecoveryInvalidated},
			output{selector: selector(TargetBaseWorkspaceOverlay, ProjectionStaged, tree), recovery: ptr(selector(TargetBaseWorkspaceOverlay, ProjectionStaged, tree))}},
		{input{name: "projection mismatch", result: result(TargetCurrentChanges, "", TargetStatusActionRecover), authority: TargetCurrentChanges, authProj: ProjectionStaged, disp: RecoveryInvalidated},
			output{selector: selector(TargetCurrentChanges, ProjectionWorkspace, "")}},
		{input{name: "projection mismatch escalated", result: result(TargetCurrentChanges, "", TargetStatusActionRecover), authority: TargetCurrentChanges, authProj: ProjectionStaged, disp: RecoveryEscalated},
			output{selector: selector(TargetCurrentChanges, ProjectionWorkspace, ""), recovery: ptr(selector(TargetCurrentChanges, ProjectionWorkspace, ""))}},
	}
	for _, tc := range cases {
		value := tc.in.result
		value.authorityTargetKind, value.authorityProjection = tc.in.authority, tc.in.authProj
		value.State, value.ActionDisposition = tc.in.state, tc.in.disp
		value.selectorFreeAccountingOnlyRecovery, value.frozenReviewing = tc.in.free, tc.in.frozen
		got := projectTargetStatusDecision(value).Decision
		want := TargetStatusDecision{
			CandidateRelation: TargetApplicabilityCurrent, SemanticTransition: value.Action, TargetIdentity: contractT11SHA("2"),
			Selector: tc.want.selector, RecoverySelector: tc.want.recovery,
			SelectorFreeAccountingOnlyRecovery: tc.want.free, FrozenReviewing: tc.in.frozen,
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s:\n got %+v (recovery %+v)\nwant %+v (recovery %+v)", tc.in.name, got, got.RecoverySelector, want, want.RecoverySelector)
		}
	}
	empty := projectTargetStatusDecision(TargetStatusResult{}).Decision
	if empty.Selector.IntendedUntracked == nil || len(empty.Selector.IntendedUntracked) != 0 || empty.Selector.Projection != ProjectionWorkspace {
		t.Errorf("empty selector = %#v", empty.Selector)
	}
}

func TestContractT11BindBaseRef(t *testing.T) {
	decided := func(kind TargetKind, recoveryKind TargetKind) TargetStatusResult {
		result := TargetStatusResult{Decision: TargetStatusDecision{Selector: Target{Kind: kind, BaseRef: "tree"}}}
		if recoveryKind != "" {
			result.Decision.RecoverySelector = &Target{Kind: recoveryKind, BaseRef: "tree"}
		}
		return result
	}
	got := bindTargetStatusDecisionBaseRef(decided(TargetBaseDiff, TargetBaseWorkspaceOverlay), Target{BaseRef: "  main  "}, nil)
	if got.Decision.Selector.BaseRef != "main" || got.Decision.RecoverySelector.BaseRef != "main" {
		t.Errorf("trimmed base ref = %+v %+v", got.Decision.Selector, got.Decision.RecoverySelector)
	}
	got = bindTargetStatusDecisionBaseRef(decided(TargetCurrentChanges, TargetFixDiff), Target{BaseRef: "main"}, nil)
	if got.Decision.Selector.BaseRef != "tree" || got.Decision.RecoverySelector.BaseRef != "tree" {
		t.Errorf("non-base kinds keep their base ref: %+v", got.Decision)
	}
	prePR := &PrePRRequest{Boundary: &PrePRBoundarySelection{Selector: " origin/main ", MergeBase: "x"}}
	got = bindTargetStatusDecisionBaseRef(decided(TargetBaseWorkspaceOverlay, ""), Target{BaseRef: "main"}, prePR)
	if got.Decision.Selector.BaseRef != "origin/main" || got.Decision.RecoverySelector != nil {
		t.Errorf("pre-PR selector = %+v", got.Decision)
	}
	got = bindTargetStatusDecisionBaseRef(decided(TargetBaseDiff, ""), Target{BaseRef: "main"}, &PrePRRequest{Boundary: &PrePRBoundarySelection{Selector: "  "}})
	if got.Decision.Selector.BaseRef != "tree" {
		t.Errorf("blank pre-PR selector replaces nothing: %+v", got.Decision.Selector)
	}
	got = bindTargetStatusDecisionBaseRef(decided(TargetBaseDiff, ""), Target{BaseRef: "main"}, &PrePRRequest{})
	if got.Decision.Selector.BaseRef != "main" {
		t.Errorf("pre-PR without boundary: %+v", got.Decision.Selector)
	}
}

func TestContractT11MatchedPredecessor(t *testing.T) {
	ancestors := []selectorlessCommittedBaseDiffAncestor{{commit: "c3", tree: "t3"}, {commit: "c2", tree: "t2"}, {commit: "c1", tree: "t1"}}
	state := func(candidate, base string) CompactState {
		return CompactState{CurrentSnapshot: Snapshot{CandidateTree: candidate}, InitialSnapshot: Snapshot{BaseTree: base}}
	}
	cases := []struct {
		state CompactState
		want  string
	}{
		{state("t2", "t1"), "t2"},
		{state("t1", "t2"), ""},
		{state("t3", "t3"), "t3"},
		{state("t9", "t0"), ""},
		{state("t1", "t0"), "t1"},
	}
	for index, tc := range cases {
		if got := selectorlessCommittedBaseDiffMatchedPredecessor(ancestors, tc.state); got != tc.want {
			t.Errorf("case %d: got %q, want %q", index, got, tc.want)
		}
	}
	if got := selectorlessCommittedBaseDiffMatchedPredecessor(nil, state("t1", "")); got != "" {
		t.Errorf("no ancestors = %q", got)
	}
}

func contractT11Env(t *testing.T) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_AUTHOR_NAME", "Contract")
	t.Setenv("GIT_AUTHOR_EMAIL", "contract@example.invalid")
	t.Setenv("GIT_COMMITTER_NAME", "Contract")
	t.Setenv("GIT_COMMITTER_EMAIL", "contract@example.invalid")
	t.Setenv("GIT_AUTHOR_DATE", "2026-01-01T00:00:00Z")
	t.Setenv("GIT_COMMITTER_DATE", "2026-01-01T00:00:00Z")
}

func contractT11Git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, output)
	}
	return strings.TrimSpace(string(output))
}

// contractT11Chain creates a repository with commits c1..cN on main, each
// writing file.txt, and returns the repository and the commit IDs.
func contractT11Chain(t *testing.T, count int) (string, []string) {
	t.Helper()
	dir := t.TempDir()
	contractT11Git(t, dir, "init", "-q", "-b", "main")
	commits := make([]string, 0, count)
	for index := 1; index <= count; index++ {
		if err := os.WriteFile(filepath.Join(dir, "file.txt"), []byte(strings.Repeat("x", index)+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		contractT11Git(t, dir, "add", "-A")
		contractT11Git(t, dir, "commit", "-q", "-m", "c")
		commits = append(commits, contractT11Git(t, dir, "rev-parse", "HEAD"))
	}
	return dir, commits
}

func TestContractT11Ancestry(t *testing.T) {
	contractT11Env(t)
	ctx := context.Background()
	root, _ := contractT11Chain(t, 1)
	hasParent, err := selectorlessCommittedBaseDiffHasParentCommit(ctx, root)
	if err != nil || hasParent {
		t.Errorf("root commit: %v %v", hasParent, err)
	}
	ancestors, err := selectorlessCommittedBaseDiffAncestors(ctx, root)
	if err != nil || ancestors != nil {
		t.Errorf("root ancestors = %v, %v", ancestors, err)
	}
	repo, commits := contractT11Chain(t, 3)
	hasParent, err = selectorlessCommittedBaseDiffHasParentCommit(ctx, repo)
	if err != nil || !hasParent {
		t.Errorf("chain: %v %v", hasParent, err)
	}
	ancestors, err = selectorlessCommittedBaseDiffAncestors(ctx, repo)
	if err != nil {
		t.Fatal(err)
	}
	want := []selectorlessCommittedBaseDiffAncestor{
		{commit: commits[1], tree: contractT11Git(t, repo, "rev-parse", commits[1]+"^{tree}")},
		{commit: commits[0], tree: contractT11Git(t, repo, "rev-parse", commits[0]+"^{tree}")},
	}
	if !reflect.DeepEqual(ancestors, want) {
		t.Errorf("ancestors = %+v, want %+v", ancestors, want)
	}
	if _, err := selectorlessCommittedBaseDiffAncestors(ctx, t.TempDir()); err == nil {
		t.Error("a non-repository must fail closed")
	}
	candidates, err := selectorlessCommittedBaseDiffCorrections(ctx, repo)
	if err != nil || candidates != nil {
		t.Errorf("no authority corrections = %v, %v", candidates, err)
	}
}

func TestContractT11ResolveCommittedRangeBase(t *testing.T) {
	contractT11Env(t)
	ctx := context.Background()

	repo, commits := contractT11Chain(t, 4)
	if _, err := ResolveCommittedRangeBase(ctx, repo); err == nil {
		t.Error("no upstream and no origin/HEAD must fail")
	}
	contractT11Git(t, repo, "branch", "base", commits[0])
	contractT11Git(t, repo, "branch", "--set-upstream-to=base", "main")
	if base, err := ResolveCommittedRangeBase(ctx, repo); err != nil || base != commits[0] {
		t.Errorf("upstream base = %q, %v", base, err)
	}
	contractT11Git(t, repo, "branch", "-f", "base", commits[3])
	if _, err := ResolveCommittedRangeBase(ctx, repo); err == nil {
		t.Error("an upstream level with HEAD falls back to origin/HEAD, which is absent")
	}
	contractT11Git(t, repo, "branch", "--unset-upstream", "main")

	contractT11Git(t, repo, "update-ref", "refs/remotes/origin/main", commits[3])
	contractT11Git(t, repo, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/main")
	_, err := ResolveCommittedRangeBase(ctx, repo)
	if err == nil || err.Error() != "HEAD is the remote default branch merge-base" {
		t.Errorf("level with origin = %v", err)
	}
	contractT11Git(t, repo, "update-ref", "refs/remotes/origin/main", commits[0])
	if base, err := ResolveCommittedRangeBase(ctx, repo); err != nil || base != commits[0] {
		t.Errorf("origin base = %q, %v", base, err)
	}
	contractT11Git(t, repo, "remote", "add", "fork", filepath.Join(t.TempDir(), "absent"))
	contractT11Git(t, repo, "update-ref", "refs/remotes/fork/main", commits[1])
	if base, err := ResolveCommittedRangeBase(ctx, repo); err != nil || base != commits[1] {
		t.Errorf("narrowed base = %q, %v (want c2)", base, err)
	}
	contractT11Git(t, repo, "remote", "add", "mirror", filepath.Join(t.TempDir(), "absent"))
	contractT11Git(t, repo, "update-ref", "refs/remotes/mirror/main", commits[2])
	if base, err := ResolveCommittedRangeBase(ctx, repo); err != nil || base != commits[2] {
		t.Errorf("dominating tip = %q, %v (want c3)", base, err)
	}
	contractT11Git(t, repo, "update-ref", "refs/remotes/mirror/main", commits[3])
	if base, err := ResolveCommittedRangeBase(ctx, repo); err != nil || base != commits[1] {
		t.Errorf("a tip equal to HEAD is ignored: %q, %v", base, err)
	}
	contractT11Git(t, repo, "update-ref", "--no-deref", "refs/remotes/origin/HEAD", commits[0])
	if _, err := ResolveCommittedRangeBase(ctx, repo); err == nil {
		t.Error("a detached origin/HEAD is not a symbolic ref and must fail")
	}
	// An upstream that is strictly behind HEAD wins over origin/HEAD.
	contractT11Git(t, repo, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/main")
	contractT11Git(t, repo, "branch", "-f", "base", commits[2])
	contractT11Git(t, repo, "branch", "--set-upstream-to=base", "main")
	if base, err := ResolveCommittedRangeBase(ctx, repo); err != nil || base != commits[2] {
		t.Errorf("upstream preferred = %q, %v", base, err)
	}
}

func contractT11Repo(t *testing.T) string {
	t.Helper()
	repo, _ := contractT11Chain(t, 2)
	if err := os.WriteFile(filepath.Join(repo, "file.txt"), []byte("dirty\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return repo
}

func TestContractT11AssessWithoutAuthority(t *testing.T) {
	contractT11Env(t)
	ctx := context.Background()
	repo := contractT11Repo(t)

	request := TargetStatusRequest{Target: Target{Kind: TargetCurrentChanges, Projection: ProjectionWorkspace, IntendedUntracked: []string{}}}
	result, live, err := AssessTargetStatusWithSnapshot(ctx, repo, request)
	if err != nil {
		t.Fatal(err)
	}
	stored, err := (SnapshotBuilder{Repo: repo}).BuildStoredSnapshot(ctx, request.Target)
	if err != nil || !reflect.DeepEqual(live, stored) {
		t.Fatalf("returned snapshot differs from the stored snapshot: %v", err)
	}
	contractT11Same(t, "current-changes result", contractT11JSON(t, result), contractT11CurrentChangesResult)
	wantDecision := TargetStatusDecision{
		CandidateRelation: TargetApplicabilityUnrelated, SemanticTransition: TargetStatusActionStart, TargetIdentity: live.Identity,
		Selector: Target{Kind: TargetCurrentChanges, Projection: ProjectionWorkspace, IntendedUntracked: []string{}},
	}
	if !reflect.DeepEqual(result.Decision, wantDecision) {
		t.Errorf("decision = %+v", result.Decision)
	}
	plain, err := AssessTargetStatus(ctx, repo, request)
	if err != nil || !reflect.DeepEqual(plain, result) {
		t.Errorf("AssessTargetStatus differs: %v", err)
	}

	ghost := request
	ghost.LineageID = "  ghost-lineage  "
	ghostResult, err := AssessTargetStatus(ctx, repo, ghost)
	if err != nil || !reflect.DeepEqual(ghostResult, result) {
		t.Errorf("unknown lineage must reclassify without restriction: %+v, %v", ghostResult, err)
	}
	invalid := request
	invalid.LineageID = "Bad_Lineage"
	if _, err := AssessTargetStatus(ctx, repo, invalid); err == nil || err.Error() != "lineage_id must be a canonical lowercase kebab-case identifier of at most 128 bytes" {
		t.Errorf("invalid lineage = %v", err)
	}

	clean := TargetStatusRequest{Target: Target{Kind: TargetBaseDiff, BaseRef: "HEAD", IntendedUntracked: []string{}}}
	cleanResult, err := AssessTargetStatus(ctx, repo, clean)
	if err != nil {
		t.Fatal(err)
	}
	if cleanResult.Applicability != TargetApplicabilityUnrelated || cleanResult.Action != TargetStatusActionStop ||
		cleanResult.Replayability != ReplayabilityManualActionRequired || len(cleanResult.Projection.Paths) != 0 {
		t.Errorf("empty base-diff = %+v", cleanResult)
	}
	if cleanResult.Decision.Selector.BaseRef != "HEAD" || cleanResult.Decision.Selector.Projection != ProjectionWorkspace {
		t.Errorf("empty base-diff selector = %+v", cleanResult.Decision.Selector)
	}

	committed := TargetStatusRequest{
		Target: Target{Kind: TargetBaseDiff, BaseRef: "HEAD~1", IntendedUntracked: []string{}},
		PrePR:  &PrePRRequest{Boundary: &PrePRBoundarySelection{Selector: " origin/main "}},
	}
	committedResult, err := AssessTargetStatus(ctx, repo, committed)
	if err != nil {
		t.Fatal(err)
	}
	if committedResult.Action != TargetStatusActionStart || committedResult.Replayability != ReplayabilityNotReplayable ||
		!reflect.DeepEqual(committedResult.Projection.Paths, []string{"file.txt"}) {
		t.Errorf("committed base-diff = %+v", committedResult)
	}
	if committedResult.Decision.Selector.BaseRef != "origin/main" || committedResult.Decision.Selector.Kind != TargetBaseDiff {
		t.Errorf("pre-PR selector binding = %+v", committedResult.Decision.Selector)
	}
	if _, err := AssessTargetStatus(ctx, repo, TargetStatusRequest{Target: Target{Kind: TargetCurrentChanges}}); err == nil {
		t.Error("a target the snapshot builder refuses must fail")
	}
}

const contractT11CurrentChangesResult = `{"applicability":"unrelated","action":"start","replayability":"not_replayable","target_identity":"sha256:f4f357c436d25de65c948c7797e120bc3954982ecb580d43f184f1ed4bd091d7","projection":{"kind":"current-changes","projection":"","base_tree":"d6f43dd018844278d72eb4b94da6c0dca40beed5","initial_review_tree":"fa3a275a783efc226f096c1afda259c51ad95a32","current_candidate_tree":"fa3a275a783efc226f096c1afda259c51ad95a32","paths_digest":"sha256:d07bd08e032665d1e0bcc3aac82a3c2d87aa14698167f53fa5c6ca7a8341bddd","paths":["file.txt"],"intended_untracked":null,"intended_untracked_proof":"sha256:63119e0b2e8c06e61236f0804662d1a80eb6ce93641c3db522d8284f66504086","initial_snapshot_identity":"sha256:f4f357c436d25de65c948c7797e120bc3954982ecb580d43f184f1ed4bd091d7","current_snapshot_identity":"sha256:f4f357c436d25de65c948c7797e120bc3954982ecb580d43f184f1ed4bd091d7"},"candidate_lineage_ids":[]}`
