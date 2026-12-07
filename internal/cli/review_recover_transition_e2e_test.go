package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// k13WithExecuteArguments returns a copy of status whose execute transition
// carries arguments; status itself is left untouched.
func k13WithExecuteArguments(status ReviewTargetStatusResult, arguments []ReviewTransitionArgument) ReviewTargetStatusResult {
	copied := status
	next := *status.NextTransition
	execute := *status.NextTransition.Execute
	execute.Arguments = arguments
	next.Execute = &execute
	copied.NextTransition = &next
	return copied
}

// assertSelectorTransitionMutationRejected requires the status envelope to
// refuse the execute arguments mutate produces from a fresh copy.
func assertSelectorTransitionMutationRejected(t *testing.T, status ReviewTargetStatusResult, mutate func([]ReviewTransitionArgument) []ReviewTransitionArgument) {
	t.Helper()
	mutated := k13WithExecuteArguments(status, mutate(slices.Clone(status.NextTransition.Execute.Arguments)))
	if err := mutated.Validate(); err == nil {
		t.Fatal("status accepted invalid transition arguments")
	}
}

// removeSelectorTransitionArgument drops every argument named name, in place.
func removeSelectorTransitionArgument(arguments []ReviewTransitionArgument, name string) []ReviewTransitionArgument {
	kept := arguments[:0]
	for _, argument := range arguments {
		if argument.Name != name {
			kept = append(kept, argument)
		}
	}
	return kept
}

// recoveryAuthorizationFromStatus spells the maintainer authorization for the
// recovery status offers, after checking that its binding names the authority.
func recoveryAuthorizationFromStatus(t *testing.T, status ReviewTargetStatusResult, successor, actor, reason string) string {
	t.Helper()
	arguments := selectorTransitionArguments(t, status)
	binding := status.NextTransition.Execute.Binding
	if status.Action != reviewtransaction.TargetStatusActionRecover ||
		status.Authority == nil ||
		binding.LineageID != status.Authority.LineageID ||
		binding.Revision != status.Authority.Revision ||
		binding.TargetIdentity != status.TargetIdentity ||
		arguments["disposition"] != string(status.ActionDisposition) {
		t.Fatalf("recovery provider binding: %#v for status %#v", binding, status)
	}
	return strings.Join([]string{
		"lsh.review-recovery-authorization/v1",
		"predecessor_lineage=" + binding.LineageID,
		"predecessor_revision=" + binding.Revision,
		"target_identity=" + binding.TargetIdentity,
		"successor_lineage=" + successor,
		"actor=" + actor,
		"reason=" + reason,
	}, "\n")
}

// requestedCorrectionSnapshot builds the fix-diff snapshot of the correction
// the workspace currently holds on top of state.
func requestedCorrectionSnapshot(t *testing.T, repo string, state reviewtransaction.CompactState) reviewtransaction.Snapshot {
	t.Helper()
	snapshot, err := reviewtransaction.SnapshotBuilder{Repo: repo}.Build(context.Background(), reviewtransaction.Target{
		Kind:              reviewtransaction.TargetFixDiff,
		Projection:        state.InitialSnapshot.Projection,
		BaseRef:           state.CurrentSnapshot.CandidateTree,
		IntendedUntracked: state.InitialSnapshot.IntendedUntracked,
		LedgerIDs:         state.FixFindingIDs,
	})
	if err != nil {
		t.Fatalf("correction snapshot: %v", err)
	}
	return snapshot
}

// k13RecoveryFlags are the STATUS flags that request an authorized recovery.
func k13RecoveryFlags(successor, reason, actor, authorization string) []string {
	return []string{
		"--recovery-successor-lineage", successor,
		"--recovery-reason", reason,
		"--recovery-actor", actor,
		"--recovery-authorization", authorization,
	}
}

// k13RecoveryAuthorizationWithSuccessor spells the recovery authorization
// document with a successor line.
func k13RecoveryAuthorizationWithSuccessor(lineage, revision, target, successor, actor, reason string) string {
	return strings.Join([]string{
		"lsh.review-recovery-authorization/v1",
		"predecessor_lineage=" + lineage,
		"predecessor_revision=" + revision,
		"target_identity=" + target,
		"successor_lineage=" + successor,
		"actor=" + actor,
		"reason=" + reason,
	}, "\n")
}

// k13DecodeRecover strictly decodes a review recover result.
func k13DecodeRecover(t *testing.T, payload []byte) ReviewRecoverResult {
	t.Helper()
	var result ReviewRecoverResult
	decodeStrictReviewJSON(t, payload, &result)
	return result
}

// k13RequireBytes fails when the stored record of store no longer equals want.
func k13RequireBytes(t *testing.T, store reviewtransaction.CompactStore, want []byte, message string) {
	t.Helper()
	if !bytes.Equal(k13StateBytes(store), want) {
		t.Fatal(message)
	}
}

// k13RequireRecoverTransition checks a STATUS that offers review.recover bound
// to target.
func k13RequireRecoverTransition(t *testing.T, status ReviewTargetStatusResult, target string) {
	t.Helper()
	if status.TargetIdentity != target {
		t.Fatalf("status target = %q, want %q", status.TargetIdentity, target)
	}
	if status.NextTransition == nil || status.NextTransition.Kind != reviewNextTransitionExecute || status.NextTransition.Execute == nil {
		t.Fatalf("next transition = %#v, want execute", status.NextTransition)
	}
	if status.NextTransition.Execute.Operation != "review.recover" {
		t.Fatalf("operation = %q, want review.recover", status.NextTransition.Execute.Operation)
	}
	if status.NextTransition.Execute.Binding.TargetIdentity != target {
		t.Fatalf("binding target = %q, want %q", status.NextTransition.Execute.Binding.TargetIdentity, target)
	}
}

func TestStatusRecoverTransitionExecutesExactBaseDiffSelectors(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	base := k13Git(t, repo, "rev-parse", "HEAD")
	writeReviewStartCandidate(t, repo, "candidate.go", "package candidate\n\nfunc value() int { return 1 }\n", 0o644)
	runReviewCLIGit(t, repo, "add", "candidate.go")
	runReviewCLIGit(t, repo, "commit", "-qm", "add candidate")

	const lineage = "selector-recover"
	started := k13LegacyStart(t, "--cwd", repo, "--lineage", lineage, "--base-ref", base, "--committed-only")
	k13CaptureAllLenses(t, repo, started, 0, "candidate.go:3", "candidate requires a helper")
	corroborateRefuterClaimsForTest(t, repo, lineage)
	store := k13Store(t, repo, lineage)
	predecessor := k13Load(t, store)

	writeReviewStartCandidate(t, repo, "helper.go", "package candidate\n", 0o644)
	runReviewCLIGit(t, repo, "add", "helper.go")
	runReviewCLIGit(t, repo, "commit", "-qm", "expand candidate scope")

	probe := selectorTransitionStatus(t, repo, "--lineage", lineage, "--base-ref", base)
	const reason, actor, successor = "approved scope expansion", "maintainer", "selector-recovered"
	auth := recoveryAuthorizationFromStatus(t, probe, successor, actor, reason)

	status := selectorTransitionStatus(t, repo, append([]string{"--lineage", lineage, "--base-ref", "  " + base + "  "},
		k13RecoveryFlags(successor, reason, actor, auth)...)...)
	k13RequireRecoverTransition(t, status, probe.TargetIdentity)
	arguments := selectorTransitionArguments(t, status)
	if arguments["base-ref"] != base || arguments["committed-only"] != "true" {
		t.Fatalf("selectors = base-ref %q committed-only %q, want %q/true", arguments["base-ref"], arguments["committed-only"], base)
	}
	if _, ok := arguments["projection"]; ok {
		t.Fatalf("committed recovery carries a projection: %q", arguments["projection"])
	}

	for _, mutate := range []func([]ReviewTransitionArgument) []ReviewTransitionArgument{
		func(a []ReviewTransitionArgument) []ReviewTransitionArgument {
			return setSelectorTransitionArgument(a, "committed-only", "false")
		},
		func(a []ReviewTransitionArgument) []ReviewTransitionArgument {
			return setSelectorTransitionArgument(a, "base-ref", "HEAD")
		},
		func(a []ReviewTransitionArgument) []ReviewTransitionArgument {
			return setSelectorTransitionArgument(a, "base-ref", " "+base)
		},
		func(a []ReviewTransitionArgument) []ReviewTransitionArgument {
			return append(a, ReviewTransitionArgument{Name: "base-ref", Value: base})
		},
		func(a []ReviewTransitionArgument) []ReviewTransitionArgument {
			return removeSelectorTransitionArgument(a, "committed-only")
		},
		func(a []ReviewTransitionArgument) []ReviewTransitionArgument {
			return setSelectorTransitionArgument(a, "predecessor-lineage", "wrong-lineage")
		},
		func(a []ReviewTransitionArgument) []ReviewTransitionArgument {
			return append(a, ReviewTransitionArgument{Name: "projection", Value: "staged"})
		},
		func(a []ReviewTransitionArgument) []ReviewTransitionArgument {
			return removeSelectorTransitionArgument(a, "reason")
		},
	} {
		assertSelectorTransitionMutationRejected(t, status, mutate)
	}

	before := k13StateBytes(store)
	storesBefore := k13StoreCount(repo)
	substituted := k13WithExecuteArguments(status, setSelectorTransitionArgument(
		slices.Clone(status.NextTransition.Execute.Arguments), "successor-lineage", "selector-substituted"))
	if payload, err := runSelectorTransition(repo, substituted); err == nil {
		t.Fatalf("substituted successor was executed: %s", payload)
	}
	if k13StoreCount(repo) != storesBefore {
		t.Fatal("substituted successor created a store")
	}
	k13RequireBytes(t, store, before, "substituted successor changed the predecessor")

	mixed, err := selectorTransitionCommandArguments(repo, status)
	if err != nil {
		t.Fatal(err)
	}
	mixed = append(mixed, "-base-ref=HEAD")
	if err := RunReview(mixed, io.Discard); err == nil || !strings.Contains(err.Error(), "repeats --base-ref") {
		t.Fatalf("mixed aliases error = %v, want repeats --base-ref", err)
	}
	if k13StoreCount(repo) != storesBefore {
		t.Fatal("mixed aliases created a store")
	}
	k13RequireBytes(t, store, before, "mixed aliases changed the predecessor")

	native := selectorTransitionStatus(t, repo, "--lineage", lineage, "--base-ref", base, "--recovery-successor-lineage", successor)
	if native.NextTransition == nil || native.NextTransition.Execute == nil || len(native.NextTransition.Execute.Arguments) != 6 {
		t.Fatalf("native recovery = %#v, want 6 execute arguments", native.NextTransition)
	}
	recovered := k13DecodeRecover(t, executeSelectorTransition(t, repo, native))
	if recovered.LineageID != successor || recovered.TargetIdentity != status.TargetIdentity {
		t.Fatalf("recovered = %s/%s, want %s/%s", recovered.LineageID, recovered.TargetIdentity, successor, status.TargetIdentity)
	}

	k13RequireBytes(t, store, before, "recovery changed the predecessor")
	if predecessor.Revision != probe.Authority.Revision {
		t.Fatalf("predecessor revision %q, probe authority %q", predecessor.Revision, probe.Authority.Revision)
	}
}

// accountingRecoveryScenario is one row of the accounting-only recovery test.
type accountingRecoveryScenario struct {
	name               string
	focus              string
	customPolicy       bool
	implicit           bool
	compatible         bool
	conflictFocus      bool
	conflictPolicy     bool
	changedTarget      bool
	hashOnly           bool
	emptyFocus         bool
	wrongAuthorization bool
	emptyAuthorization bool
}

// An accounting-only escalation (a legacy correction that overflowed its
// budget on the same target) recovers through negotiated STATUS without any
// target selector, keeping frozen policy and lenses and refreshing risk. Bad
// overrides are refused read-only with a runnable continuation.
func TestStatusRecoverTransitionExecutesAccountingOnlyRecoveryWithoutSelectors(t *testing.T) {
	for _, scenario := range []accountingRecoveryScenario{
		{name: "default"},
		{name: "nondefault-focus", focus: "resilience"},
		{name: "custom-policy", customPolicy: true},
		{name: "implicit-frozen-shape", focus: "resilience", customPolicy: true, implicit: true},
		{name: "compatible-overrides", focus: "resilience", customPolicy: true, compatible: true},
		{name: "incompatible-focus", focus: "resilience", conflictFocus: true},
		{name: "incompatible-policy", customPolicy: true, conflictPolicy: true},
		{name: "changed-target", focus: "resilience", customPolicy: true, changedTarget: true},
		{name: "nullable-policy", focus: "resilience", hashOnly: true},
		{name: "empty-focus", focus: "resilience", emptyFocus: true},
		{name: "wrong-authorization", focus: "resilience", customPolicy: true, wrongAuthorization: true},
		{name: "empty-authorization", focus: "resilience", customPolicy: true, emptyAuthorization: true},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			testAccountingOnlyRecoveryShape(t, scenario)
		})
	}
}

func testAccountingOnlyRecoveryShape(t *testing.T, scenario accountingRecoveryScenario) {
	const lineage = "selector-accounting-only"
	ctx := context.Background()

	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	writeReviewStartCandidate(t, repo, "candidate.go", "package candidate\n\nfunc value() int { return 1 }\n\n// historical candidate\n", 0o644)
	startArgs := []string{"--cwd", repo, "--lineage", lineage}
	if scenario.focus != "" {
		startArgs = append(startArgs, "--focus", scenario.focus)
	}
	policyPath := filepath.Join(t.TempDir(), "policy.txt")
	if scenario.customPolicy {
		if err := os.WriteFile(policyPath, []byte("private fixture policy bytes\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		startArgs = append(startArgs, "--policy", policyPath)
	}
	started := k13LegacyStart(t, startArgs...)

	k13CaptureAllLenses(t, repo, started, 0, "candidate.go:3", "candidate requires a larger correction")
	store := k13Store(t, repo, lineage)
	predecessor := k13Load(t, store)

	captureCorrectionPlanFromCurrentStatus(t, repo, lineage, predecessor.State.CorrectionBudget)
	predecessor = k13Load(t, store)

	writeReviewStartCandidate(t, repo, "candidate.go", "package candidate\n\nfunc value() int { return 2 }\n\n// historical candidate\n// corrected candidate\n", 0o644)
	correction := requestedCorrectionSnapshot(t, repo, predecessor.State)
	lines, err := reviewtransaction.SnapshotBuilder{Repo: repo}.ChangedLines(ctx, correction)
	if err != nil || lines <= 0 || lines > predecessor.State.CorrectionBudget {
		t.Fatalf("correction lines = %d, %v; want 1..%d", lines, err, predecessor.State.CorrectionBudget)
	}

	request, err := reviewtransaction.BuildTargetedValidationRequestFromSnapshot(ctx, repo, predecessor.State, predecessor.State.CapturePhaseRevision, correction)
	if err != nil {
		t.Fatalf("targeted validation request: %v", err)
	}
	if err := store.CaptureAdmittedTargetedValidatorResult(ctx, reviewtransaction.CompactAdmittedTargetedValidatorResultRequest{
		ExpectedRequest: request,
		Payload:         []byte(`{"outcome":"passed"}`),
	}); err != nil {
		t.Fatalf("capture targeted validator result: %v", err)
	}
	predecessor = k13Load(t, store)

	// Seed the historical over-budget state directly; current completion
	// refuses to produce it.
	state := predecessor.State
	policyHash := state.PolicyHash
	policyContent := state.FrozenPolicyContent
	actual := state.CorrectionBudget + 1
	fixHash := reviewtransaction.FixDeltaHashForSnapshot(correction)
	original := reviewtransaction.ValidationCheck{EvidenceHash: facadePayloadHash([]byte("historical acceptance")), FixDeltaHash: fixHash, Passed: true}
	regression := reviewtransaction.ValidationCheck{EvidenceHash: facadePayloadHash([]byte("historical regression")), FixDeltaHash: fixHash, Passed: true}
	state.CorrectionAttempts = []reviewtransaction.CompactCorrectionAttempt{{
		Snapshot:                      correction,
		ProposedLines:                 *state.ProposedCorrectionLines,
		ActualLines:                   actual,
		FixDeltaHash:                  fixHash,
		OriginalCriteria:              original,
		CorrectionRegression:          regression,
		TargetedValidationRequestHash: request.RequestHash,
		CorrectionTargetIdentity:      correction.Identity,
	}}
	state.CumulativeCorrectionLines = actual
	state.CurrentSnapshot = correction
	state.FixDeltaHash = fixHash
	state.ActualCorrectionLines = &actual
	state.OriginalCriteria = &original
	state.CorrectionRegression = &regression
	state.State = reviewtransaction.StateEscalated
	if err := state.Validate(); err != nil {
		t.Fatalf("seeded escalated state: %v", err)
	}
	if policyHash != "" && (state.PolicyHash != policyHash ||
		(policyContent != nil && (state.FrozenPolicyContent == nil || *state.FrozenPolicyContent != *policyContent))) {
		t.Fatal("historical/legacy fixture changed frozen policy content")
	}
	if scenario.hashOnly {
		state.FrozenPolicyContent = nil
	}

	revision, err := reviewtransaction.CompactRevisionForState(state)
	if err != nil {
		t.Fatalf("revision: %v", err)
	}
	encoded, err := json.MarshalIndent(reviewtransaction.CompactRecord{Schema: "lsh.review-state-record/v2", Revision: revision, State: state}, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(store.StatePath(), append(encoded, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
	predecessor = k13Load(t, store)
	if predecessor.State.State != reviewtransaction.StateEscalated {
		t.Fatalf("seeded state = %q, want escalated", predecessor.State.State)
	}
	if _, err := reviewtransaction.AssessTargetStatus(ctx, repo, reviewtransaction.TargetStatusRequest{
		Target:    reviewtransaction.Target{Kind: reviewtransaction.TargetCurrentChanges, IntendedUntracked: []string{}},
		LineageID: lineage,
	}); err != nil {
		t.Fatalf("assess seeded authority: %v", err)
	}

	if scenario.changedTarget {
		writeReviewStartCandidate(t, repo, "candidate.go", "package candidate\n\nfunc value() int { return 3 }\n", 0o644)
	}
	before := k13MustStateBytes(t, store)

	if scenario.hashOnly {
		output, err := k13RunStatus("status", "--cwd", repo, "--contract", ReviewIntegrationContractV2, "--next-transition", "--lineage", lineage)
		var failure ReviewIntegrationFailure
		decodeStrictReviewJSON(t, output, &failure)
		if err == nil || !strings.Contains(failure.Cause, "no frozen policy content") {
			t.Fatalf("hash-only STATUS = %v, cause %q; want no frozen policy content", err, failure.Cause)
		}
		err = RunReviewRecover([]string{"--cwd", repo, "--predecessor-lineage", lineage,
			"--expected-predecessor-revision", predecessor.Revision, "--successor-lineage", "hash-only-successor",
			"--disposition", "escalated"}, io.Discard)
		if err == nil || !strings.Contains(err.Error(), "no frozen policy content") {
			t.Fatalf("hash-only RECOVER = %v, want no frozen policy content", err)
		}
		k13RequireBytes(t, store, before, "hash-only refusal changed the predecessor")
		if count := k13StoreCount(repo); count != 1 {
			t.Fatalf("store count = %d, want 1", count)
		}
		return
	}

	probe := selectorTransitionStatus(t, repo, "--lineage", lineage)
	if probe.NextTransition == nil || probe.NextTransition.Execute == nil {
		t.Fatalf("probe offers no execution: %#v", probe.NextTransition)
	}
	if probe.Action != reviewtransaction.TargetStatusActionRecover || probe.ActionDisposition != reviewtransaction.RecoveryEscalated {
		t.Fatalf("probe = %s/%s, want recover/escalated", probe.Action, probe.ActionDisposition)
	}
	const successorLineage = "selector-accounting-successor"
	const actor, reason = "maintainer", "recover accounting-only escalation"

	if scenario.changedTarget {
		if err := RunReviewRecover([]string{"--cwd", repo, "--predecessor-lineage", lineage,
			"--expected-predecessor-revision", predecessor.Revision, "--successor-lineage", successorLineage,
			"--disposition", "escalated"}, io.Discard); err != nil {
			t.Fatalf("changed-target RECOVER: %v", err)
		}
		successor := k13Load(t, k13Store(t, repo, successorLineage))
		if successor.State.Recovery != nil && successor.State.Recovery.Evidence != nil {
			t.Fatal("changed-target successor inherited accounting evidence")
		}
		if successor.State.PolicyHash == predecessor.State.PolicyHash {
			t.Fatal("changed-target successor kept the frozen policy")
		}
		if reflect.DeepEqual(successor.State.SelectedLenses, predecessor.State.SelectedLenses) {
			t.Fatal("changed-target successor kept the frozen lenses")
		}
		k13RequireBytes(t, store, before, "changed-target recovery changed the predecessor")
		return
	}

	status := selectorTransitionStatus(t, repo, append([]string{"--lineage", lineage},
		k13RecoveryFlags(successorLineage, reason, actor,
			k13RecoveryAuthorizationText(lineage, probe.Authority.Revision, probe.TargetIdentity, actor, reason))...)...)
	arguments := selectorTransitionArguments(t, status)
	for _, name := range []string{"base-ref", "committed-only", "projection", "workspace-overlay"} {
		if _, ok := arguments[name]; ok {
			t.Fatalf("accounting-only recovery carries selector %q", name)
		}
	}
	if status.NextTransition.Execute.SelectorArguments != nil {
		t.Fatalf("accounting-only recovery carries selector arguments %#v", *status.NextTransition.Execute.SelectorArguments)
	}
	recoverArgs, err := selectorTransitionCommandArguments(repo, status)
	if err != nil {
		t.Fatal(err)
	}

	if scenario.implicit {
		status = selectorTransitionStatus(t, repo, "--lineage", lineage, "--recovery-successor-lineage", successorLineage)
		recoverArgs, err = selectorTransitionCommandArguments(repo, status)
		if err != nil || len(status.NextTransition.Execute.Arguments) != 4 {
			t.Fatalf("implicit recovery = %v, %#v; want 4 execute arguments", err, status.NextTransition)
		}
	}
	if scenario.compatible {
		recoverArgs = append(recoverArgs, "--focus", scenario.focus, "--policy", policyPath)
	}

	conflictFlag := ""
	switch {
	case scenario.conflictFocus:
		recoverArgs = append(recoverArgs, "--focus", "reliability")
		conflictFlag = "--focus"
	case scenario.conflictPolicy:
		recoverArgs = append(recoverArgs, "--policy", "")
		conflictFlag = "--policy"
	case scenario.emptyFocus:
		t.Chdir(repo)
		for index, arg := range recoverArgs {
			if strings.HasPrefix(arg, "--cwd=") {
				recoverArgs = append(recoverArgs[:index:index], recoverArgs[index+1:]...)
				break
			}
		}
		recoverArgs = append(recoverArgs, "--focus", "")
		conflictFlag = "--focus"
	}

	inventory := ""
	if scenario.conflictFocus || scenario.conflictPolicy || scenario.emptyFocus {
		output, err := k13RunStatus("status", "--cwd", repo, "--contract", ReviewIntegrationContractV2, "--projection", "workspace")
		if err != nil {
			t.Fatalf("inventory STATUS: %v\n%s", err, output)
		}
		var inventoryStatus ReviewTargetStatusResult
		decodeStrictReviewJSON(t, output, &inventoryStatus)
		inventory = inventoryStatus.EligibleUntrackedInventory
		if inventory == "" {
			t.Fatal("v2 STATUS must provide the explicit-selection inventory")
		}
		recoverArgs = append(recoverArgs, "--projection", "workspace", "--untracked-scope", "exclude", "--expected-untracked-inventory", inventory)
	}

	if scenario.wrongAuthorization || scenario.emptyAuthorization {
		executeArguments := setSelectorTransitionArgument(slices.Clone(status.NextTransition.Execute.Arguments), "maintainer-authorization", "")
		conflictFlag = "maintainer authorization"
		if scenario.wrongAuthorization {
			executeArguments = setSelectorTransitionArgument(executeArguments, "maintainer-authorization", "wrong")
			conflictFlag = "--maintainer-authorization"
		}
		recoverArgs = []string{"recover", "--cwd", repo}
		for _, argument := range executeArguments {
			recoverArgs = append(recoverArgs, "--"+argument.Name, argument.Value)
		}
	}

	var output bytes.Buffer
	err = RunReview(recoverArgs, &output)
	k13RequireBytes(t, store, before, "RECOVER changed predecessor authority")

	if conflictFlag != "" {
		if err == nil || !strings.Contains(err.Error(), conflictFlag) {
			t.Fatalf("RECOVER error = %v, want one naming %q", err, conflictFlag)
		}
		if strings.Contains(err.Error(), "private fixture policy bytes") {
			t.Fatalf("RECOVER refusal leaks the frozen policy: %v", err)
		}
		stores, discoverErr := reviewtransaction.DiscoverCompactStores(ctx, repo)
		if discoverErr != nil || len(stores) != 1 {
			t.Fatalf("stores after refusal = %d, %v; want 1", len(stores), discoverErr)
		}
		if scenario.wrongAuthorization || scenario.emptyAuthorization {
			return
		}

		message := err.Error()
		command := ""
		if _, after, ok := strings.Cut(message, "re-run: "); ok {
			command = strings.TrimSpace(after)
		} else if _, after, ok := strings.Cut(message, "rerun `"); ok {
			command = strings.TrimSuffix(strings.TrimSpace(after), "`")
		} else {
			t.Fatalf("conflict refusal names no continuation: %v", err)
		}
		words := reviewShellWords(t, command)
		if len(words) < 3 || words[0] != "lsh" || words[1] != "review" {
			t.Fatalf("continuation %q is not an lsh review command", command)
		}
		recoverArgs = words[2:]
		output.Reset()
		if err := RunReview(recoverArgs, &output); err != nil {
			t.Fatalf("continuation %q: %v\n%s", command, err, output.String())
		}
		want := []string{"recover", "--predecessor-lineage", lineage, "--expected-predecessor-revision", predecessor.Revision,
			"--successor-lineage", successorLineage, "--disposition", "escalated"}
		if !scenario.emptyFocus {
			want = append(want, "--cwd", repo)
		}
		want = append(want, "--expected-untracked-inventory="+inventory, "--projection=workspace", "--untracked-scope=exclude")
		if !reflect.DeepEqual(recoverArgs, want) {
			t.Fatalf("continuation args = %q, want %q", recoverArgs, want)
		}
		k13RequireBytes(t, store, before, "continuation changed the predecessor")
	} else if err != nil {
		t.Fatalf("RECOVER: %v\n%s", err, output.String())
	}

	recovered := k13DecodeRecover(t, output.Bytes())
	if recovered.LineageID != successorLineage || recovered.State != reviewtransaction.StateValidating || recovered.Recovery.Evidence == nil {
		t.Fatalf("recovered = %#v, want a validating successor with accounting evidence", recovered)
	}

	successorStore := k13Store(t, repo, successorLineage)
	successor := k13Load(t, successorStore)
	assessment, err := reviewtransaction.SnapshotBuilder{Repo: repo}.AssessSnapshotRisk(ctx, successor.State.InitialSnapshot)
	if err != nil {
		t.Fatalf("assess successor risk: %v", err)
	}
	if successor.State.RiskLevel != assessment.Level || successor.State.OriginalChangedLines != assessment.ChangedLines {
		t.Fatalf("successor risk = %s/%d, want fresh %s/%d", successor.State.RiskLevel, successor.State.OriginalChangedLines, assessment.Level, assessment.ChangedLines)
	}
	if successor.State.OriginalChangedLines == predecessor.State.OriginalChangedLines {
		t.Fatalf("successor kept the predecessor's changed lines %d", successor.State.OriginalChangedLines)
	}

	if successor.State.PolicyHash != predecessor.State.PolicyHash ||
		!reflect.DeepEqual(successor.State.FrozenPolicyContent, predecessor.State.FrozenPolicyContent) ||
		!reflect.DeepEqual(successor.State.SelectedLenses, predecessor.State.SelectedLenses) {
		t.Fatal("successor did not keep the frozen policy and lenses")
	}

	if len(successor.State.AdmittedRoleResults) != len(predecessor.State.AdmittedRoleResults) {
		t.Fatalf("successor admitted results = %d, want %d", len(successor.State.AdmittedRoleResults), len(predecessor.State.AdmittedRoleResults))
	}
	for index, reference := range recovered.Recovery.Evidence.AdmittedRoleReferences {
		admitted := successor.State.AdmittedRoleResults[index]
		if admitted.Role != reference.Role || admitted.Lens != reference.Lens || admitted.SelectedOrder != reference.SelectedOrder ||
			admitted.TargetIdentity != reference.TargetIdentity || admitted.CapturePhaseRevision != reference.CapturePhaseRevision ||
			admitted.RequestHash != reference.RequestHash || admitted.ArtifactDigest != reference.ArtifactDigest {
			t.Fatalf("admitted result %d = %#v does not match reference %#v", index, admitted, reference)
		}
	}

	beforeReplay := k13StateBytes(successorStore)
	output.Reset()
	if err := RunReview(recoverArgs, &output); err != nil {
		t.Fatalf("replay RECOVER: %v\n%s", err, output.String())
	}
	replayed := k13DecodeRecover(t, output.Bytes())
	if replayed.StoreRevision != recovered.StoreRevision {
		t.Fatalf("replay revision = %q, want %q", replayed.StoreRevision, recovered.StoreRevision)
	}
	k13RequireBytes(t, successorStore, beforeReplay, "replay changed the successor")
}

func TestStatusStopsFreshStagedWorkspaceOverlay(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	base := k13Git(t, repo, "rev-parse", "HEAD")
	writeReviewStartCandidate(t, repo, "docs/fresh.md", "# Fresh\n", 0o644)
	runReviewCLIGit(t, repo, "add", "docs/fresh.md")

	status := selectorTransitionStatus(t, repo, "--action-eligibility", "--base-ref", base, "--projection", "staged", "--workspace-overlay")
	if status.Applicability != reviewtransaction.TargetApplicabilityUnrelated ||
		status.Action != reviewtransaction.TargetStatusActionStop ||
		status.Replayability != reviewtransaction.ReplayabilityManualActionRequired {
		t.Fatalf("status = %s/%s/%s, want unrelated/stop/manual_action_required", status.Applicability, status.Action, status.Replayability)
	}
	if status.NextTransition == nil || status.NextTransition.Kind != reviewNextTransitionStop ||
		status.NextTransition.ReasonCode != "staged_workspace_overlay_recovery_unavailable" {
		t.Fatalf("next transition = %#v, want stop/staged_workspace_overlay_recovery_unavailable", status.NextTransition)
	}
	if status.Eligibility == nil || len(status.Eligibility.AllowedActions) == 0 || status.Eligibility.AllowedActions[0].Action != "stop" {
		t.Fatalf("eligibility = %#v, want stop first", status.Eligibility)
	}
}

func TestStatusRecoverTransitionExecutesCorrectionRequiredStagedScopeExpansion(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	base := k13Git(t, repo, "rev-parse", "HEAD")
	writeReviewStartCandidate(t, repo, "candidate.go", "package candidate\n\nfunc value() int {\n\treturn 1\n}\n", 0o644)
	runReviewCLIGit(t, repo, "add", "candidate.go")
	runReviewCLIGit(t, repo, "commit", "-qm", "add reviewed candidate")

	const predecessorLineage = "correction-staged-root"
	started := k13LegacyStart(t, "--cwd", repo, "--lineage", predecessorLineage, "--base-ref", base, "--committed-only")
	if len(started.SelectedLenses) == 0 {
		t.Fatal("base-diff fixture selected no reviewer lenses")
	}
	k13CaptureAllLenses(t, repo, started, 0, "candidate.go:4", "candidate returns the wrong value")
	captureCorrectionPlanFromCurrentStatus(t, repo, predecessorLineage, 3)

	store := k13Store(t, repo, predecessorLineage)
	predecessor := k13Load(t, store)
	stateBefore := k13StateBytes(store)

	writeReviewStartCandidate(t, repo, "candidate.go", "package candidate\n\nfunc value() int {\n\treturn 2\n}\n", 0o644)
	writeReviewStartCandidate(t, repo, "migration.sql", "CREATE TABLE recovered (id INTEGER);\n", 0o644)
	runReviewCLIGit(t, repo, "add", "candidate.go", "migration.sql")
	writeReviewStartCandidate(t, repo, "tracked.txt", "unstaged divergence\n", 0o644)
	writeUndeclaredWorkspaceFile(t, repo, "scratch.txt", "untracked noise\n", 0o644)
	wantTree := k13Git(t, repo, "write-tree")

	selectors := []string{"--lineage", predecessorLineage, "--base-ref", base, "--projection", "staged", "--workspace-overlay"}
	probe := selectorTransitionStatus(t, repo, selectors...)
	if probe.Action != reviewtransaction.TargetStatusActionRecover || probe.ActionDisposition != reviewtransaction.RecoveryScopeChanged ||
		probe.NextTransition == nil || probe.NextTransition.Execute == nil {
		t.Fatalf("probe = %s/%s %#v, want an executable scope_changed recovery", probe.Action, probe.ActionDisposition, probe.NextTransition)
	}

	const successorLineage, actor, reason = "correction-staged-successor", "maintainer", "authorize staged correction scope expansion"
	auth := recoveryAuthorizationFromStatus(t, probe, successorLineage, actor, reason)
	status := selectorTransitionStatus(t, repo, append(slices.Clone(selectors), k13RecoveryFlags(successorLineage, reason, actor, auth)...)...)
	k13RequireRecoverTransition(t, status, probe.TargetIdentity)
	arguments := selectorTransitionArguments(t, status)
	if arguments["base-ref"] != base || arguments["projection"] != "staged" || arguments["workspace-overlay"] != "true" {
		t.Fatalf("selectors = %#v, want base-ref %s, staged projection and workspace overlay", arguments, base)
	}
	if _, ok := arguments["committed-only"]; ok {
		t.Fatal("staged overlay recovery carries committed-only")
	}

	native := selectorTransitionStatus(t, repo, append(slices.Clone(selectors), "--recovery-successor-lineage", successorLineage)...)
	if native.NextTransition == nil || native.NextTransition.Execute == nil || len(native.NextTransition.Execute.Arguments) != 7 {
		t.Fatalf("native recovery = %#v, want 7 execute arguments", native.NextTransition)
	}
	recovered := k13DecodeRecover(t, executeSelectorTransition(t, repo, native))
	if recovered.TargetIdentity != status.TargetIdentity {
		t.Fatalf("recovered target = %q, want %q", recovered.TargetIdentity, status.TargetIdentity)
	}

	successorStore, _ := reviewtransaction.CompactAuthoritativeStore(context.Background(), repo, successorLineage)
	successor := k13Load(t, successorStore).State
	if successor.State != reviewtransaction.StateReviewing {
		t.Fatalf("successor state = %q, want reviewing", successor.State)
	}
	if successor.InitialSnapshot.Kind != reviewtransaction.TargetBaseWorkspaceOverlay ||
		successor.InitialSnapshot.Projection != reviewtransaction.ProjectionStaged ||
		successor.InitialSnapshot.CandidateTree != wantTree {
		t.Fatalf("successor snapshot = %#v, want a staged overlay of tree %s", successor.InitialSnapshot, wantTree)
	}
	if !reflect.DeepEqual(successor.GenesisPaths, []string{"candidate.go", "migration.sql"}) {
		t.Fatalf("genesis paths = %v", successor.GenesisPaths)
	}

	if successor.CorrectionBudget != predecessor.State.CorrectionBudget || !successor.CorrectionAttemptConsumed() ||
		len(successor.CorrectionAttempts) != 0 || successor.CumulativeCorrectionLines != 0 {
		t.Fatalf("successor correction accounting = budget %d consumed %v attempts %d lines %d",
			successor.CorrectionBudget, successor.CorrectionAttemptConsumed(), len(successor.CorrectionAttempts), successor.CumulativeCorrectionLines)
	}
	if successor.Recovery == nil || successor.Recovery.ConsumedCorrectionAttempts != 1 || successor.Recovery.ConsumedCorrectionLines != 3 {
		t.Fatalf("successor recovery = %#v, want 1 consumed attempt of 3 lines", successor.Recovery)
	}
	if len(successor.AdmittedRoleResults) != 0 || successor.EvidenceHash != "" ||
		successor.ProposedCorrectionLines != nil || successor.ActualCorrectionLines != nil {
		t.Fatal("successor inherited review or verification evidence")
	}

	k13RequireBytes(t, store, stateBefore, "staged recovery changed the predecessor")
	if tree := k13Git(t, repo, "write-tree"); tree != wantTree {
		t.Fatalf("index tree = %s, want %s", tree, wantTree)
	}
}

func TestCurrentChangesRecoverSelectorPresenceSurvivesJSONRoundTrip(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	writeReviewStartCandidate(t, repo, "candidate.go", "package candidate\n\nfunc value() int { return 1 }\n", 0o644)
	started := k13LegacyStart(t, "--cwd", repo, "--lineage", "selector-current")
	k13CaptureAllLenses(t, repo, started, 0, "candidate.go:3", "candidate requires a helper")
	corroborateRefuterClaimsForTest(t, repo, "selector-current")
	store := k13Store(t, repo, "selector-current")
	record := k13Load(t, store)
	lineage := record.State.LineageID

	writeReviewStartCandidate(t, repo, "helper.go", "package candidate\n", 0o644)

	probe := selectorTransitionStatus(t, repo, "--lineage", lineage)
	if probe.Authority == nil || probe.Action != reviewtransaction.TargetStatusActionRecover {
		t.Fatalf("probe = %s authority %#v, want recover", probe.Action, probe.Authority)
	}

	const reason, actor, successor = "approved current scope", "maintainer", "selector-current-successor"
	status := selectorTransitionStatus(t, repo, append([]string{"--lineage", lineage}, k13RecoveryFlags(successor, reason, actor,
		k13RecoveryAuthorizationWithSuccessor(lineage, probe.Authority.Revision, probe.TargetIdentity, successor, actor, reason))...)...)
	if status.NextTransition == nil || status.NextTransition.Execute == nil || status.NextTransition.Execute.Operation != "review.recover" {
		t.Fatalf("next transition = %#v, want review.recover", status.NextTransition)
	}
	if selectors := status.NextTransition.Execute.SelectorArguments; selectors == nil || len(*selectors) != 0 {
		t.Fatalf("selector arguments = %#v, want present and empty", selectors)
	}

	payload, err := json.Marshal(status)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(payload, []byte(`"selector_arguments":[]`)) {
		t.Fatalf("encoded status drops the empty selector list: %s", payload)
	}
	var decoded ReviewTargetStatusResult
	if err := json.Unmarshal(payload, &decoded); err != nil {
		t.Fatal(err)
	}
	if selectors := decoded.NextTransition.Execute.SelectorArguments; selectors == nil || len(*selectors) != 0 {
		t.Fatalf("decoded selector arguments = %#v, want present and empty", selectors)
	}
	if err := decoded.Validate(); err != nil {
		t.Fatalf("decoded status does not validate: %v", err)
	}

	before := k13StateBytes(store)
	recovered := k13DecodeRecover(t, executeSelectorTransition(t, repo, decoded))
	if recovered.LineageID != successor || recovered.TargetIdentity != decoded.TargetIdentity {
		t.Fatalf("recovered = %s/%s, want %s/%s", recovered.LineageID, recovered.TargetIdentity, successor, decoded.TargetIdentity)
	}
	k13RequireBytes(t, store, before, "recovery changed the predecessor")
}

func TestStatusExecutesInvalidatedSameTargetCurrentChangesRecovery(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	writeReviewStartCandidate(t, repo, "candidate.go", "package candidate\n\nfunc value() int { return 1 }\n", 0o644)
	const lineage = "selector-current-invalidated"
	var out bytes.Buffer
	if err := RunReviewFacadeStart([]string{"--cwd", repo, "--lineage", lineage}, &out); err != nil {
		t.Fatalf("START: %v\n%s", err, out.String())
	}
	var started ReviewFacadeStartResult
	decodeStrictReviewJSON(t, out.Bytes(), &started)
	store := k13Store(t, repo, lineage)
	record := k13Load(t, store)

	if err := RunReviewInvalidate([]string{"--cwd", repo, "--lineage", lineage, "--expected-revision", record.Revision,
		"--reason", "replace invalidated current-changes review"}, io.Discard); err != nil {
		t.Fatalf("invalidate: %v", err)
	}
	k13Load(t, store)
	before := k13StateBytes(store)
	storesBefore := k13StoreCount(repo)

	status := selectorTransitionStatus(t, repo, "--lineage", lineage)
	if status.Action != reviewtransaction.TargetStatusActionRecover || status.ActionDisposition != reviewtransaction.RecoveryInvalidated {
		t.Fatalf("status = %s/%s, want recover/invalidated", status.Action, status.ActionDisposition)
	}
	if status.TargetIdentity != reviewAuthorityTargetIdentity(status) {
		t.Fatalf("status target %q differs from the authority target %q", status.TargetIdentity, reviewAuthorityTargetIdentity(status))
	}
	if status.NextTransition == nil || status.NextTransition.Kind != reviewNextTransitionExecute ||
		status.NextTransition.Execute == nil || status.NextTransition.Execute.Operation != "review.recover" {
		t.Fatalf("next transition = %#v, want review.recover", status.NextTransition)
	}

	arguments := selectorTransitionArguments(t, status)
	if len(arguments) != 4 {
		t.Fatalf("arguments = %#v, want 4", arguments)
	}
	for _, name := range []string{"actor", "reason", "maintainer-authorization"} {
		if _, ok := arguments[name]; ok {
			t.Fatalf("self-derived recovery carries %q", name)
		}
	}

	repeated := selectorTransitionStatus(t, repo, "--lineage", lineage)
	if !reflect.DeepEqual(repeated.NextTransition, status.NextTransition) {
		t.Fatalf("repeated STATUS transition differs:\n%#v\n%#v", repeated.NextTransition, status.NextTransition)
	}
	k13RequireBytes(t, store, before, "STATUS changed the predecessor")
	if k13StoreCount(repo) != storesBefore {
		t.Fatal("STATUS created a store")
	}

	recovered := k13DecodeRecover(t, executeSelectorTransition(t, repo, status))
	if recovered.LineageID != arguments["successor-lineage"] || recovered.TargetIdentity != status.TargetIdentity {
		t.Fatalf("recovered = %s/%s, want %s/%s", recovered.LineageID, recovered.TargetIdentity, arguments["successor-lineage"], status.TargetIdentity)
	}
	k13RequireBytes(t, store, before, "recovery changed the predecessor")
}

func TestStatusStopsUnrepresentableRecoveryWithoutMutation(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	base := k13Git(t, repo, "rev-parse", "HEAD")
	writeReviewStartCandidate(t, repo, "candidate.go", "package candidate\n\nfunc value() int { return 1 }\n", 0o644)
	const lineage = "selector-unrepresentable"
	started := k13LegacyStart(t, "--cwd", repo, "--lineage", lineage)
	k13CaptureAllLenses(t, repo, started, 0, "candidate.go:3", "candidate requires a helper")
	corroborateRefuterClaimsForTest(t, repo, lineage)
	store := k13Store(t, repo, lineage)
	k13Load(t, store)

	writeReviewStartCandidate(t, repo, "helper.go", "package candidate\n", 0o644)
	runReviewCLIGit(t, repo, "add", "candidate.go", "helper.go")
	runReviewCLIGit(t, repo, "commit", "-qm", "commit candidate")

	before := k13StateBytes(store)
	storesBefore := k13StoreCount(repo)
	status := selectorTransitionStatus(t, repo, "--lineage", lineage, "--base-ref", base)
	if status.Action != reviewtransaction.TargetStatusActionRecover {
		t.Fatalf("action = %q, want recover", status.Action)
	}
	next := status.NextTransition
	if next == nil || next.Kind != reviewNextTransitionCollect || next.ReasonCode != "recovery_target_unrepresentable" {
		t.Fatalf("next transition = %#v, want collect/recovery_target_unrepresentable", next)
	}
	if next.Collect == nil || len(next.Collect.Inputs) != 1 || next.Collect.Inputs[0].Name != "recovery_target_selector" {
		t.Fatalf("collection = %#v, want one recovery_target_selector input", next.Collect)
	}

	k13RequireBytes(t, store, before, "STATUS changed the predecessor")
	if k13StoreCount(repo) != storesBefore {
		t.Fatal("STATUS created a store")
	}
}

func TestStatusStopsUnchangedBaseDiffRecoveryWithoutSuccessor(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	base := k13Git(t, repo, "rev-parse", "HEAD")
	writeReviewStartCandidate(t, repo, "candidate.go", "package candidate\n", 0o644)
	runReviewCLIGit(t, repo, "add", "candidate.go")
	runReviewCLIGit(t, repo, "commit", "-qm", "add candidate")
	const lineage = "selector-unchanged"
	if err := runLegacyFacadeStartForTest(t, []string{"--cwd", repo, "--lineage", lineage, "--base-ref", base, "--committed-only"}, io.Discard); err != nil {
		t.Fatalf("legacy START: %v", err)
	}
	store := k13Store(t, repo, lineage)
	record := k13Load(t, store)
	if err := RunReviewInvalidate([]string{"--cwd", repo, "--lineage", lineage, "--expected-revision", record.Revision,
		"--reason", "invalidate unchanged target"}, io.Discard); err != nil {
		t.Fatalf("invalidate: %v", err)
	}
	record, _ = store.Load()
	before := k13StateBytes(store)

	probe := selectorTransitionStatus(t, repo, "--lineage", lineage, "--base-ref", base)
	const successor, reason, actor = "selector-unchanged-successor", "unchanged recovery", "maintainer"
	status := selectorTransitionStatus(t, repo, append([]string{"--lineage", lineage, "--base-ref", base}, k13RecoveryFlags(successor, reason, actor,
		k13RecoveryAuthorizationText(lineage, record.Revision, probe.TargetIdentity, actor, reason))...)...)

	if status.NextTransition == nil || status.NextTransition.Kind != reviewNextTransitionStop || status.NextTransition.ReasonCode != "recovery_scope_unchanged" {
		t.Fatalf("next transition = %#v, want stop/recovery_scope_unchanged", status.NextTransition)
	}
	k13RequireBytes(t, store, before, "STATUS changed the predecessor")
	if count := k13StoreCount(repo); count != 1 {
		t.Fatalf("store count = %d, want 1", count)
	}
}

func TestNativeRecoveryIgnoresUnrelatedAuthorityDamage(t *testing.T) {
	reviewEnabledHome(t)
	for _, tc := range []struct{ name, version, file string }{
		{"malformed-compact-record", "v2", "review-state.json"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo, predecessor := invalidatedRecoverySelfDerivationPredecessor(t, "healthy-recovery")
			lineage := predecessor.State.LineageID
			store, err := reviewtransaction.CompactAuthoritativeStore(t.Context(), repo, lineage)
			if err != nil {
				t.Fatal(err)
			}
			before := k13MustStateBytes(t, store)

			foreignDir := filepath.Join(filepath.Dir(filepath.Dir(store.Dir)), tc.version, "unrelated-damaged")
			if err := os.MkdirAll(foreignDir, 0o755); err != nil {
				t.Fatal(err)
			}
			foreignPath := filepath.Join(foreignDir, tc.file)
			if err := os.WriteFile(foreignPath, []byte("not-json\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			foreign, err := reviewtransaction.CompactAuthoritativeStore(t.Context(), repo, "unrelated-damaged")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := foreign.LoadContext(t.Context()); err == nil || reviewtransaction.IsCompactAuthorityOperationalFailure(err) {
				t.Fatalf("foreign load = %v, want a non-operational failure", err)
			}

			status := selectorTransitionStatus(t, repo, "--lineage", lineage)
			if status.Action != reviewtransaction.TargetStatusActionRecover || status.NextTransition == nil ||
				status.NextTransition.Execute == nil || len(status.NextTransition.Execute.Arguments) != 4 {
				t.Fatalf("status = %s %#v, want a 4-argument recovery", status.Action, status.NextTransition)
			}

			recovered := k13DecodeRecover(t, executeSelectorTransition(t, repo, status))
			if after := k13MustStateBytes(t, store); !bytes.Equal(after, before) {
				t.Fatal("recovery changed the predecessor")
			}
			foreignBytes, err := os.ReadFile(foreignPath)
			if err != nil {
				t.Fatal(err)
			}
			if string(foreignBytes) != "not-json\n" {
				t.Fatalf("foreign record = %q, want untouched", foreignBytes)
			}
			if recovered.TargetIdentity != status.TargetIdentity {
				t.Fatalf("recovered target = %q, want %q", recovered.TargetIdentity, status.TargetIdentity)
			}

			output, err := k13RunStatus("status", "--cwd", repo, "--contract", ReviewIntegrationContractV2, "--next-transition", "--lineage", lineage)
			if err == nil {
				t.Fatalf("STATUS after recovery succeeded: %s", output)
			}
			var failure ReviewIntegrationFailure
			decodeStrictReviewJSON(t, output, &failure)
			if want := "predecessor already has successor " + recovered.LineageID; !strings.Contains(failure.Cause, want) {
				t.Fatalf("cause = %q, want it to contain %q", failure.Cause, want)
			}
		})
	}
}

func TestNativeRecoveryPropagatesOperationalAuthorityFailure(t *testing.T) {
	reviewEnabledHome(t)
	repo, predecessor := invalidatedRecoverySelfDerivationPredecessor(t, "healthy-operational-probe")
	status := selectorTransitionStatus(t, repo, "--lineage", predecessor.State.LineageID)
	if status.NextTransition == nil || status.NextTransition.Execute == nil {
		t.Fatalf("status offers no execution: %#v", status.NextTransition)
	}

	store, err := reviewtransaction.CompactAuthoritativeStore(t.Context(), repo, "unobservable-foreign")
	if err != nil {
		t.Fatal(err)
	}
	// A directory where the record file belongs makes every read fail.
	if err := os.MkdirAll(store.StatePath(), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := store.LoadContext(t.Context()); err == nil || !reviewtransaction.IsCompactAuthorityOperationalFailure(err) {
		t.Fatalf("foreign load = %v, want an operational failure", err)
	}

	successor, err := reviewStatusRecoverySuccessor(t.Context(), repo, status.NextTransition.Execute.Binding, "")
	if successor != "" || err == nil || !reviewtransaction.IsCompactAuthorityOperationalFailure(err) {
		t.Fatalf("recovery successor = %q, %v; want an operational failure", successor, err)
	}
}

func TestNativeRecoveryStatusRefusalsAreReadOnlyAndDiagnosticRuns(t *testing.T) {
	reviewEnabledHome(t)
	repo, predecessor := invalidatedRecoverySelfDerivationPredecessor(t, "native-recovery-refusals")
	lineage := predecessor.State.LineageID
	t.Chdir(repo)
	store := k13Store(t, repo, lineage)
	before := k13StateBytes(store)

	assertRefusal := func(extra ...string) {
		t.Helper()
		args := append([]string{"status", "--contract", ReviewIntegrationContractV2, "--next-transition", "--lineage", lineage}, extra...)
		output, err := k13RunStatus(args...)
		if err == nil {
			t.Fatalf("STATUS %v succeeded: %s", extra, output)
		}
		var failure ReviewIntegrationFailure
		decodeStrictReviewJSON(t, output, &failure)
		if err := failure.Validate(); err != nil {
			t.Fatalf("failure does not validate: %v", err)
		}
		if failure.Code != "invalid_request" || failure.Phase != "preflight" {
			t.Fatalf("failure = %s/%s, want invalid_request/preflight", failure.Code, failure.Phase)
		}
		_, command, ok := strings.Cut(failure.Cause, "re-run: ")
		if !ok || command != "lsh review inspect-authority" {
			t.Fatalf("cause %q does not name lsh review inspect-authority", failure.Cause)
		}
		if err := RunReview(reviewShellWords(t, command)[2:], io.Discard); err != nil {
			t.Fatalf("diagnostic %q: %v", command, err)
		}
		k13RequireBytes(t, store, before, "refused STATUS changed the predecessor")
	}

	for _, extra := range []string{
		"--recovery-authorization=",
		"--recovery-authorization=wrong",
		"--recovery-actor=maintainer",
		"--recovery-reason=only-reason",
		"--recovery-actor=",
		"--recovery-successor-lineage=" + lineage,
	} {
		assertRefusal(extra)
	}

	status := selectorTransitionStatus(t, repo, "--lineage", lineage)
	derived := selectorTransitionArguments(t, status)["successor-lineage"]
	// An unrelated authority now occupies the derived name; STATUS must not
	// search for a suffixed alternative.
	if err := runLegacyFacadeStartForTest(t, []string{"--cwd", repo, "--lineage", derived}, io.Discard); err != nil {
		t.Fatalf("legacy START %s: %v", derived, err)
	}
	assertRefusal()
	assertRefusal("--recovery-successor-lineage=" + derived)

	available := selectorTransitionStatus(t, repo, "--lineage", lineage, "--recovery-successor-lineage=explicit-available")
	executeSelectorTransition(t, repo, available)

	assertRefusal("--recovery-successor-lineage=another-name")

	stores, err := reviewtransaction.DiscoverCompactStores(context.Background(), repo)
	if err != nil || len(stores) != 3 {
		t.Fatalf("stores = %d, %v; want 3", len(stores), err)
	}
}
