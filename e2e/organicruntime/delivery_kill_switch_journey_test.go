package organicruntime_test

import (
	"errors"
	"io/fs"
	"os"
	"slices"
	"testing"
)

// k8RequireDisabledReport checks that a gate run while review is disabled
// reports instead of approving, and names the unmanaged disposition.
func k8RequireDisabledReport(t *testing.T, gate k8GateResult, subject string) {
	t.Helper()
	if gate.Schema != organicGateSchema || gate.Allowed || gate.Result == organicGateAllow {
		t.Fatalf("%s fabricated an approval: %#v", subject, gate)
	}
	if gate.Delivery != "disabled/unmanaged" {
		t.Fatalf("%s did not report the promised disposition: %q", subject, gate.Delivery)
	}
	if gate.Context.Denial != nil {
		t.Fatalf("%s leaked discovery-kind detail: %#v", subject, gate)
	}
}

// k8RequireUnpublished checks that nothing reached the remote and no
// retired artifact appeared.
func k8RequireUnpublished(t *testing.T, h *organicHarness) {
	t.Helper()
	if remote := h.bareGit("rev-parse", "refs/heads/main"); remote != h.repo.baseRevision {
		t.Fatalf("the remote moved while review was disabled: %s != %s", remote, h.repo.baseRevision)
	}
	h.assertOnlyMainRef()
	h.assertNoSDDArtifacts()
}

func k8RequireModeOff(t *testing.T, mode k8ModeResult, message string) {
	t.Helper()
	if mode.Status.Effective != organicModeOff {
		t.Fatalf("%s: %#v", message, mode)
	}
}

func k8RequireModeOn(t *testing.T, mode k8ModeResult, message string) {
	t.Helper()
	if mode.Status.Effective != organicModeOn {
		t.Fatalf("%s: %#v", message, mode)
	}
}

func TestOrganicFlexibleDeliveryReusesOneReceipt(t *testing.T) {
	t.Parallel()
	const (
		lineage = "organic-delivery"
		path    = "docs/delivery-note.md"
	)
	body := organicLines("delivery line", 10)
	h := newOrganicHarness(t)
	h.writeFiles(map[string]string{path: body})
	h.git("add", "--", path)
	started, _ := h.startReview(lineage, "--projection", "staged")
	if finalized := h.approveReview(lineage, started); finalized.State != organicStateApproved {
		t.Fatalf("staged candidate did not approve: %#v", finalized)
	}

	h.assertInvalidatedUnmanagedGate(h.gate("pre-commit"))
	h.git("commit", "-q", "-m", "docs: add a delivery note")
	h.assertInvalidatedUnmanagedGate(h.gate("pre-push"))
	h.assertInvalidatedUnmanagedGate(h.gate("pre-pr", "--base-ref", "origin/main"))

	h.git("checkout", "-q", "-b", "organic-pr-with-issue")
	h.git("commit", "-q", "--amend", "--allow-empty", "-m", "docs: add a delivery note\n\nRefs: #17")
	h.assertInvalidatedUnmanagedGate(h.gate("pre-pr", "--base-ref", "origin/main"))

	h.git("checkout", "-q", "main")
	h.pushWithLease(h.repo.baseRevision)
	h.assertRemoteBlob(path, body)
	h.assertNoSDDArtifacts()
	// The pull-request branch was never pushed.
	h.assertOnlyMainRef()
}

func TestOrganicKillSwitchStopsAtTheDeliveryBoundary(t *testing.T) {
	t.Parallel()
	h := newOrganicHarness(t)
	h.runActor(organicActorRoleDirect, "docs/killed.md", organicLines("killed line", 8), "docs: implement before the switch", organicDirectActorMarker)

	mode := h.disableReview()
	if mode.Schema != organicModeSchema || mode.Status.Effective != organicModeOff || mode.Status.Source != "clone_local" {
		t.Fatalf("kill switch produced no typed outcome: %#v", mode)
	}
	generations := h.reviewModeGenerations()
	if h.git("rev-parse", "HEAD") == h.repo.baseRevision {
		t.Fatal("the kill-switch journey never reached a committed candidate")
	}

	// A pending change is needed: the empty-candidate guard would refuse a
	// clean tree before the kill switch gets to answer.
	h.writeFiles(map[string]string{"docs/disabled-attempt.md": organicLines("pending while disabled", 3)})
	h.git("add", "--", "docs/disabled-attempt.md")
	_, stderr, err := h.gentleAllowFailure("review", "start", "--cwd", h.repo.worktree, "--lineage", "organic-killed")
	if err == nil {
		t.Fatal("review start succeeded while receipt-driven development was disabled")
	}
	if !k8Contains(stderr, "receipt-driven development is disabled", "clone_local") {
		t.Fatalf("disabled start was refused without naming the deciding source: %s", stderr)
	}
	h.git("rm", "-f", "-q", "--", "docs/disabled-attempt.md")

	gate := h.gateAllowFailure("pre-push")
	if gate.Schema != organicGateSchema || gate.Allowed || gate.Result == organicGateAllow {
		t.Fatalf("disabled delivery gate did not fail closed: %#v", gate)
	}
	if gate.Context.Denial != nil {
		t.Fatalf("disabled delivery gate leaked discovery-kind detail: %#v", gate)
	}
	if gate.Delivery != "disabled/unmanaged" {
		t.Fatalf("disabled delivery gate did not report the promised disposition: %q", gate.Delivery)
	}

	if _, err := os.Stat(h.k8LshPath("review-transactions", "v2")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("a disabled start still created review authority: %v", err)
	}
	if after := h.reviewModeGenerations(); !slices.Equal(after, generations) {
		t.Fatalf("a disabled start advanced review-mode CAS generations: %v -> %v", generations, after)
	}
	k8RequireUnpublished(t, h)
}

func TestOrganicKillSwitchReportsUnmanagedDeliveryOverPriorReceipts(t *testing.T) {
	t.Parallel()
	const (
		lineage = "organic-killed-prior"
		path    = "docs/prior-note.md"
	)
	h := newOrganicHarness(t)
	h.writeFiles(map[string]string{path: organicLines("prior line", 8)})
	h.git("add", "--", path)
	h.git("commit", "-q", "-m", "docs: reviewed before the switch")
	started, _ := h.startReview(lineage, "--base-ref", h.repo.baseRevision, "--committed-only")
	if finalized := h.approveReview(lineage, started); finalized.State != organicStateApproved {
		t.Fatalf("the prior reviewed flow did not approve its candidate: %#v", finalized)
	}

	k8RequireModeOff(t, h.disableReview(), "kill switch produced no typed outcome")
	k8CommitWhileDisabled(h)

	// The gate must exit 0: while disabled it reports, it does not veto.
	k8RequireDisabledReport(t, h.gate("pre-push"), "disabled delivery over a prior receipt")
	k8RequireUnpublished(t, h)
}

func TestOrganicKillSwitchReportsUnmanagedDeliveryOverWorkspaceReceipt(t *testing.T) {
	t.Parallel()
	const (
		lineage = "organic-killed-workspace"
		path    = "docs/workspace-note.md"
	)
	h := newOrganicHarness(t)
	h.writeFiles(map[string]string{path: organicLines("workspace line", 8)})
	started, _ := h.startReview(lineage)
	if finalized := h.approveReview(lineage, started); finalized.State != organicStateApproved {
		t.Fatalf("the workspace reviewed flow did not approve its candidate: %#v", finalized)
	}
	h.git("add", "--", path)
	h.git("commit", "-q", "-m", "docs: reviewed workspace delivery")

	k8RequireModeOff(t, h.disableReview(), "kill switch produced no typed outcome")
	k8CommitWhileDisabled(h)

	k8RequireDisabledReport(t, h.gate("pre-push"), "disabled delivery over a workspace receipt")
	k8RequireUnpublished(t, h)
}

// k8CommitWhileDisabled authors a second commit after the kill switch.
func k8CommitWhileDisabled(h *organicHarness) {
	h.t.Helper()
	h.writeFiles(map[string]string{"docs/disabled-note.md": organicLines("disabled line", 6)})
	h.git("add", "--", "docs/disabled-note.md")
	h.git("commit", "-q", "-m", "docs: authored while disabled")
}

func TestOrganicKillSwitchReEnableLandsOnTheFreshFullReview(t *testing.T) {
	t.Parallel()
	const lineage = "organic-reenable-baseline"
	h := newOrganicHarness(t)
	h.writeFiles(map[string]string{"docs/baseline.md": organicLines("baseline line", 6)})
	h.git("add", "--", "docs/baseline.md")
	started, _ := h.startReview(lineage)
	if finalized := h.approveReview(lineage, started); finalized.State != organicStateApproved {
		t.Fatalf("the baseline reviewed flow did not approve: %#v", finalized)
	}
	h.assertInvalidatedUnmanagedGate(h.gate("pre-commit"))
	h.git("commit", "-q", "-m", "docs: baseline reviewed delivery")

	k8RequireModeOff(t, h.disableReview(), "kill switch produced no typed outcome")
	for _, unit := range []string{"one", "two"} {
		path := "docs/unmanaged-" + unit + ".md"
		h.writeFiles(map[string]string{path: organicLines("unmanaged "+unit, 6)})
		h.git("add", "--", path)
		gate := h.gate("pre-commit")
		if gate.Allowed || gate.Result == organicGateAllow || gate.Delivery != "disabled/unmanaged" {
			t.Fatalf("disabled delivery gate for unit %s = %#v, want disabled/unmanaged", unit, gate)
		}
		h.git("commit", "-q", "-m", "docs: unmanaged delivery "+unit)
	}

	k8RequireModeOn(t, h.enableReview(), "re-enable produced no typed outcome")
	h.writeFiles(map[string]string{"docs/next.md": organicLines("next line", 6)})
	h.git("add", "--", "docs/next.md")
	h.assertInvalidatedUnmanagedGate(h.gate("pre-commit"))
	h.git("commit", "-q", "-m", "docs: managed unit after re-enable")
}

func TestOrganicTerminalAuthoritySurvivesWithdrawalAndReplaysWithoutEffect(t *testing.T) {
	t.Parallel()
	const lineage = "organic-withdrawal"
	h := newOrganicHarness(t)
	h.writeFiles(map[string]string{"docs/withdrawn.md": organicLines("withdrawal line", 10)})
	started, _ := h.startReview(lineage)
	if finalized := h.approveReview(lineage, started); finalized.State != organicStateApproved {
		t.Fatalf("withdrawal journey did not approve its candidate: %#v", finalized)
	}
	h.assertInvalidatedUnmanagedGate(h.gate("post-apply"))

	if _, _, err := h.gentleAllowFailure("review", "finalize", "--cwd", h.repo.worktree, "--lineage", lineage); err == nil {
		t.Fatal("terminal finalize replay reused burned authority")
	}
	if _, err := os.Stat(h.k8AuthorityDir(lineage)); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("terminal replay recreated authority: %v", err)
	}

	k8RequireModeOff(t, h.disableReview(), "authorization withdrawal did not take effect")
	h.writeFiles(map[string]string{"docs/withdrawn-successor.md": organicLines("withdrawn successor", 4)})
	h.git("add", "--", "docs/withdrawn-successor.md")
	if _, _, err := h.gentleAllowFailure("review", "start", "--cwd", h.repo.worktree, "--lineage", "organic-withdrawal-successor"); err == nil {
		t.Fatal("a fresh review started after the authorization was withdrawn")
	}
	gate := h.gate("post-apply")
	if gate.Allowed || gate.Result == organicGateAllow || gate.Delivery != "disabled/unmanaged" {
		t.Fatalf("withdrawn delivery gate = %#v, want disabled/unmanaged", gate)
	}

	k8RequireModeOn(t, h.enableReview(), "re-enabling did not take effect")
	h.assertInvalidatedUnmanagedGate(h.gate("post-apply"))
	// The successor file is still staged, so this is real fresh work.
	fresh, _ := h.startReview("organic-withdrawal-fresh")
	h.approveReview("organic-withdrawal-fresh", fresh)
	h.assertOnlyMainRef()
}
