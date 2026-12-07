package cli

import (
	"bytes"
	"context"
	"io"
	"reflect"
	"strings"
	"testing"

	rt "github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// Recovery of an escalated predecessor whose frozen untracked selection
// differs from the selection the maintainer authorizes for the successor.

// escalatedSelectionReplayFixture escalates a review that froze only
// notes-a.txt while notes-b.txt sat eligible and unselected beside it.
func escalatedSelectionReplayFixture(t *testing.T, lineage string) (string, rt.CompactRecord) {
	t.Helper()
	repo := initReviewCLIRepo(t)
	k17WriteRepoFile(t, repo, "tracked.txt", "base\none\ntwo\nthree\nfour\n")
	k17WriteRepoFile(t, repo, "notes-a.txt", "untracked but explicitly eligible\n")
	k17WriteRepoFile(t, repo, "notes-b.txt", "untracked but explicitly eligible\n")
	started := k17LegacyStart(t, []string{
		"--cwd", repo, "--lineage", lineage,
		"--untracked-scope=select",
		"--expected-untracked-inventory=" + k17InventoryDigest(t, repo),
		"--intended-untracked", "notes-a.txt",
	})
	escalateReviewForRecovery(t, repo, started)

	_, record := k17LoadAuthority(t, repo, lineage)
	if record.State.State != rt.StateEscalated || len(record.State.InitialSnapshot.IntendedUntracked) != 1 {
		t.Fatalf("fixture did not reach an escalated authority declaring only notes-a.txt: state=%s intended=%v",
			record.State.State, record.State.InitialSnapshot.IntendedUntracked)
	}
	return repo, record
}

// k17CorrectTrackedFile applies the post-escalation correction.
func k17CorrectTrackedFile(t *testing.T, repo string) {
	t.Helper()
	k17WriteRepoFile(t, repo, "tracked.txt", "base\none\ntwo\nthree\ncorrected\n")
}

// k17WorkspaceTarget builds the current-changes workspace snapshot of repo
// with the given intended-untracked paths.
func k17WorkspaceTarget(t *testing.T, repo string, intended []string) rt.Snapshot {
	t.Helper()
	snapshot, err := rt.SnapshotBuilder{Repo: repo}.Build(context.Background(), rt.Target{
		Kind:              rt.TargetCurrentChanges,
		Projection:        rt.ProjectionWorkspace,
		IntendedUntracked: intended,
	})
	if err != nil {
		t.Fatalf("build workspace target: %v", err)
	}
	return snapshot
}

// k17EscalatedRecoverArgs is the explicit maintainer RECOVER argv for an
// escalated predecessor, before any untracked-scope flags.
func k17EscalatedRecoverArgs(repo string, predecessor rt.CompactRecord, successor, reason, authorization string) []string {
	return []string{
		"--cwd", repo,
		"--predecessor-lineage", predecessor.State.LineageID,
		"--expected-predecessor-revision", predecessor.Revision,
		"--successor-lineage", successor,
		"--disposition", "escalated",
		"--reason", reason,
		"--actor", "maintainer",
		"--maintainer-authorization", authorization,
	}
}

func TestRecoveryTransitionReplaysAuthorizedUntrackedSelection(t *testing.T) {
	reviewEnabledHome(t)
	repo, predecessor := escalatedSelectionReplayFixture(t, "recover-1972")
	lineage := predecessor.State.LineageID
	k17CorrectTrackedFile(t, repo)
	digest := k17InventoryDigest(t, repo)
	selection := []string{
		"--untracked-scope=select",
		"--intended-untracked", "notes-a.txt",
		"--intended-untracked", "notes-b.txt",
		"--expected-untracked-inventory", digest,
	}

	probe := selectorTransitionStatus(t, repo, append([]string{"--lineage", lineage}, selection...)...)
	if probe.Action != rt.TargetStatusActionRecover || probe.ActionDisposition != rt.RecoveryEscalated || probe.Authority == nil {
		t.Fatalf("selection probe = action %s disposition %s authority %+v, want an escalated recover", probe.Action, probe.ActionDisposition, probe.Authority)
	}

	const (
		successor = "successor-1972"
		actor     = "maintainer"
		reason    = "recover the complete authorized candidate"
	)
	authorization := strings.Join([]string{
		"lsh.review-recovery-authorization/v1",
		"predecessor_lineage=" + lineage,
		"predecessor_revision=" + probe.Authority.Revision,
		"target_identity=" + probe.TargetIdentity,
		"successor_lineage=" + successor,
		"actor=" + actor,
		"reason=" + reason,
	}, "\n")

	authorized := append([]string{"--lineage", lineage}, selection...)
	authorized = append(authorized,
		"--recovery-successor-lineage", successor,
		"--recovery-reason", reason,
		"--recovery-actor", actor,
		"--recovery-authorization", authorization)
	status := selectorTransitionStatus(t, repo, authorized...)
	next := status.NextTransition
	if next == nil || next.Execute == nil || next.Execute.Operation != "review.recover" || next.ReasonCode != "recovery_authorized" {
		t.Fatalf("authorized STATUS transition = %+v, want an authorized review.recover", next)
	}

	executeSelectorTransition(t, repo, status)

	want := []ReviewTransitionArgument{
		{Name: "untracked-scope", Value: "select"},
		{Name: "expected-untracked-inventory", Value: digest},
		{Name: "intended-untracked", Value: "notes-a.txt"},
		{Name: "intended-untracked", Value: "notes-b.txt"},
	}
	selectors := next.Execute.SelectorArguments
	if selectors == nil || len(*selectors) == 0 || !reflect.DeepEqual(*selectors, want) {
		t.Fatalf("selector_arguments = %+v, want %+v", selectors, want)
	}

	_, record := k17LoadAuthority(t, repo, successor)
	initial := record.State.InitialSnapshot
	if initial.Identity != probe.TargetIdentity {
		t.Fatalf("successor target = %s, want the authorized %s", initial.Identity, probe.TargetIdentity)
	}
	if got := strings.Join(initial.IntendedUntracked, ","); got != "notes-a.txt,notes-b.txt" {
		t.Fatalf("successor intended untracked = %s, want notes-a.txt,notes-b.txt", got)
	}
}

// k17ArgumentPairs drops tokens so rendered arguments compare by name and
// value only.
func k17ArgumentPairs(arguments []ReviewTransitionArgument) []ReviewTransitionArgument {
	pairs := make([]ReviewTransitionArgument, 0, len(arguments))
	for _, argument := range arguments {
		pairs = append(pairs, ReviewTransitionArgument{Name: argument.Name, Value: argument.Value})
	}
	return pairs
}

func TestRecoveryArgumentsReplayUntrackedSelection(t *testing.T) {
	t.Parallel()

	both := []string{"notes-a.txt", "notes-b.txt"}
	selector := reviewTransitionSelector{Recovery: &rt.Target{Kind: rt.TargetCurrentChanges, Projection: rt.ProjectionWorkspace, IntendedUntracked: both}}
	exclude := reviewTransitionSelector{Recovery: &rt.Target{Kind: rt.TargetCurrentChanges, Projection: rt.ProjectionWorkspace}}

	arguments, ok := selector.recoveryArguments(reviewIntendedUntrackedScope{Intended: both, Digest: "sha256:0123", Declared: true})
	wantSelect := []ReviewTransitionArgument{
		{Name: "untracked-scope", Value: "select"},
		{Name: "expected-untracked-inventory", Value: "sha256:0123"},
		{Name: "intended-untracked", Value: "notes-a.txt"},
		{Name: "intended-untracked", Value: "notes-b.txt"},
	}
	if !ok || !reflect.DeepEqual(k17ArgumentPairs(arguments), wantSelect) {
		t.Fatalf("declared selection = %+v (representable %v), want %+v", arguments, ok, wantSelect)
	}

	arguments, ok = exclude.recoveryArguments(reviewIntendedUntrackedScope{Digest: "sha256:0123", Declared: true})
	wantExclude := []ReviewTransitionArgument{
		{Name: "untracked-scope", Value: "exclude"},
		{Name: "expected-untracked-inventory", Value: "sha256:0123"},
	}
	if !ok || !reflect.DeepEqual(k17ArgumentPairs(arguments), wantExclude) {
		t.Fatalf("declared exclusion = %+v (representable %v), want %+v", arguments, ok, wantExclude)
	}

	inherited := exclude
	if arguments, ok = inherited.recoveryArguments(reviewIntendedUntrackedScope{}); !ok || len(arguments) != 0 {
		t.Fatalf("inherited scope = %+v (representable %v), want no arguments", arguments, ok)
	}

	if _, ok = selector.recoveryArguments(reviewIntendedUntrackedScope{Intended: []string{"notes-a.txt"}, Declared: true}); ok {
		t.Fatal("declared selection without an inventory digest was rendered")
	}
}

func TestReviewRecoverAcceptsDeclaredUntrackedSelection(t *testing.T) {
	reviewEnabledHome(t)
	repo, predecessor := escalatedSelectionReplayFixture(t, "recover-1972-flags")
	k17CorrectTrackedFile(t, repo)
	digest := k17InventoryDigest(t, repo)
	complete := k17WorkspaceTarget(t, repo, []string{"notes-a.txt", "notes-b.txt"})
	const (
		successor = "recover-1972-flags-successor"
		reason    = "recover the complete authorized candidate"
	)
	authorization := reviewRecoveryAuthorization(predecessor.State.LineageID, predecessor.Revision, complete.Identity, "maintainer", reason)

	args := append(k17EscalatedRecoverArgs(repo, predecessor, successor, reason, authorization),
		"--untracked-scope=select", "--expected-untracked-inventory="+digest,
		"--intended-untracked", "notes-a.txt", "--intended-untracked", "notes-b.txt")
	var out bytes.Buffer
	if err := RunReviewRecover(args, &out); err != nil {
		t.Fatalf("recovery with the declared selection was refused: %v\n%s", err, out.String())
	}

	_, record := k17LoadAuthority(t, repo, successor)
	initial := record.State.InitialSnapshot
	if initial.Identity != complete.Identity || strings.Join(initial.IntendedUntracked, ",") != "notes-a.txt,notes-b.txt" {
		t.Fatalf("successor snapshot = identity %s intended %v, want %s with notes-a.txt,notes-b.txt", initial.Identity, initial.IntendedUntracked, complete.Identity)
	}
}

func TestReviewRecoverExcludeSelectionOverridesInheritance(t *testing.T) {
	reviewEnabledHome(t)
	repo, predecessor := escalatedSelectionReplayFixture(t, "recover-1972-exclude")
	k17CorrectTrackedFile(t, repo)
	digest := k17InventoryDigest(t, repo)
	trackedOnly := k17WorkspaceTarget(t, repo, []string{})
	const (
		successor = "recover-1972-exclude-successor"
		reason    = "recover the tracked-only candidate"
	)
	authorization := reviewRecoveryAuthorization(predecessor.State.LineageID, predecessor.Revision, trackedOnly.Identity, "maintainer", reason)

	args := append(k17EscalatedRecoverArgs(repo, predecessor, successor, reason, authorization),
		"--untracked-scope=exclude", "--expected-untracked-inventory="+digest)
	if err := RunReviewRecover(args, io.Discard); err != nil {
		t.Fatalf("recovery with an explicit exclusion was refused: %v", err)
	}

	_, record := k17LoadAuthority(t, repo, successor)
	initial := record.State.InitialSnapshot
	if initial.Identity != trackedOnly.Identity || len(initial.IntendedUntracked) != 0 {
		t.Fatalf("successor snapshot = identity %s intended %v, want tracked-only %s", initial.Identity, initial.IntendedUntracked, trackedOnly.Identity)
	}
}

func TestReviewRecoverDivergentSelectionStillRefused(t *testing.T) {
	reviewEnabledHome(t)
	repo, predecessor := escalatedSelectionReplayFixture(t, "recover-1972-divergent")
	k17CorrectTrackedFile(t, repo)
	digest := k17InventoryDigest(t, repo)
	complete := k17WorkspaceTarget(t, repo, []string{"notes-a.txt", "notes-b.txt"})
	const (
		successor = "recover-1972-divergent-successor"
		reason    = "recover the complete authorized candidate"
	)
	authorization := reviewRecoveryAuthorization(predecessor.State.LineageID, predecessor.Revision, complete.Identity, "maintainer", reason)

	// The authorization names the complete target, but the declared selection
	// only covers notes-a.txt.
	args := append(k17EscalatedRecoverArgs(repo, predecessor, successor, reason, authorization),
		"--untracked-scope=select", "--expected-untracked-inventory="+digest,
		"--intended-untracked", "notes-a.txt")
	if err := RunReviewRecover(args, io.Discard); err == nil {
		t.Fatal("recovery whose declared selection diverges from the authorized target was admitted")
	}
	k17RequireSuccessorAbsent(t, repo, successor)
}
