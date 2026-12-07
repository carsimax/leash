package cli

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"testing"

	rt "github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// RECOVER without --actor, --reason or --maintainer-authorization derives its
// own binding, but only where the predecessor really allows a fresh
// successor; every other case stays refused and creates nothing.

// k17SelfDerivedRecover runs RECOVER with only the predecessor binding,
// the successor lineage and the disposition.
func k17SelfDerivedRecover(repo string, predecessor rt.CompactRecord, successor, disposition string, out io.Writer) error {
	return RunReviewRecover([]string{
		"--cwd", repo,
		"--predecessor-lineage", predecessor.State.LineageID,
		"--expected-predecessor-revision", predecessor.Revision,
		"--successor-lineage", successor,
		"--disposition", disposition,
	}, out)
}

// k17SuccessorRecovery loads the successor and returns its recovery
// provenance, failing when none was recorded.
func k17SuccessorRecovery(t *testing.T, repo, successor string) rt.CompactRecoveryProvenance {
	t.Helper()
	_, record := k17LoadAuthority(t, repo, successor)
	if record.State.Recovery == nil {
		t.Fatalf("successor %s recorded no recovery provenance", successor)
	}
	return *record.State.Recovery
}

func TestReviewRecoverSelfDerivesBindingForInvalidatedPredecessor(t *testing.T) {
	reviewEnabledHome(t)
	repo, predecessor := invalidatedRecoverySelfDerivationPredecessor(t, "self-derive-invalidated")
	runReviewCLIGit(t, repo, "config", "user.name", "Ada Lovelace")
	runReviewCLIGit(t, repo, "config", "user.email", "ada@example.com")

	const successor = "self-derive-invalidated-successor"
	var out bytes.Buffer
	if err := k17SelfDerivedRecover(repo, predecessor, successor, "invalidated", &out); err != nil {
		t.Fatalf("self-derived invalidated recovery rejected: %v\n%s", err, out.String())
	}
	var result ReviewRecoverResult
	if err := json.Unmarshal(out.Bytes(), &result); err != nil {
		t.Fatalf("decode recover result: %v", err)
	}

	recovery := k17SuccessorRecovery(t, repo, successor)
	if recovery.Actor != "Ada Lovelace <ada@example.com>" {
		t.Fatalf("derived actor = %q, want the Git identity", recovery.Actor)
	}
	if recovery.Reason != "self-recovery: invalidated authority, fresh successor lineage required" {
		t.Fatalf("derived reason = %q, want the closed machine reason", recovery.Reason)
	}
}

func TestReviewRecoverSelfDerivedBindingFallsBackToEnvActor(t *testing.T) {
	reviewEnabledHome(t)
	repo, predecessor := invalidatedRecoverySelfDerivationPredecessor(t, "self-derive-env-actor")
	runReviewCLIGit(t, repo, "config", "--unset", "user.name")
	runReviewCLIGit(t, repo, "config", "--unset", "user.email")
	// With no configured identity anywhere, only the author email remains.
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(t.TempDir(), "unused-gitconfig"))
	t.Setenv("GIT_AUTHOR_EMAIL", "author@example.com")
	t.Setenv("GIT_COMMITTER_EMAIL", "")

	const successor = "self-derive-env-actor-successor"
	if err := k17SelfDerivedRecover(repo, predecessor, successor, "invalidated", io.Discard); err != nil {
		t.Fatalf("self-derived recovery with an environment actor rejected: %v", err)
	}
	if actor := k17SuccessorRecovery(t, repo, successor).Actor; actor != "author@example.com" {
		t.Fatalf("derived actor = %q, want author@example.com", actor)
	}
}

func TestReviewRecoverSelfDerivationExplicitWrongBindingStillRefuses(t *testing.T) {
	reviewEnabledHome(t)
	repo, baseRef, predecessor := escalatedCurrentChangesRecoveryFixture(t, "self-derive-wrong-binding")

	const successor = "self-derive-wrong-binding-successor"
	err := RunReviewRecover([]string{
		"--cwd", repo,
		"--predecessor-lineage", predecessor.State.LineageID,
		"--expected-predecessor-revision", predecessor.Revision,
		"--successor-lineage", successor,
		"--disposition", "escalated",
		"--base-ref", baseRef, "--committed-only",
		"--actor", "maintainer",
		"--reason", "manual recovery",
		"--maintainer-authorization", "not the exact binding",
	}, io.Discard)
	if err == nil {
		t.Fatal("explicit wrong maintainer-authorization was silently accepted by self-derivation")
	}
	k17RequireSuccessorAbsent(t, repo, successor)
}

func TestReviewRecoverSelfDerivationCorruptedAuthorityStillRefuses(t *testing.T) {
	reviewEnabledHome(t)
	repo, predecessor := invalidatedRecoverySelfDerivationPredecessor(t, "self-derive-corrupted")
	store, _ := k17LoadAuthority(t, repo, predecessor.State.LineageID)
	if err := os.WriteFile(store.StatePath(), []byte("{not valid json"), 0o644); err != nil {
		t.Fatal(err)
	}

	const successor = "self-derive-corrupted-successor"
	if err := k17SelfDerivedRecover(repo, predecessor, successor, "invalidated", io.Discard); err == nil {
		t.Fatal("self-derivation recovered from a corrupted predecessor authority")
	}
	k17RequireSuccessorAbsent(t, repo, successor)
}

func TestReviewRecoverSelfDerivationActiveAttemptNeverAutoResets(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	const lineage = "self-derive-active-attempt"
	writeReviewStartCandidate(t, repo, "docs/active-attempt.md", "# active attempt\n\nplain prose, no executable content.\n", 0o644)
	if err := runLegacyFacadeStartForTest(t, []string{"--cwd", repo, "--lineage", lineage}, io.Discard); err != nil {
		t.Fatalf("start active attempt: %v", err)
	}
	_, predecessor := k17LoadAuthority(t, repo, lineage)
	if predecessor.State.State != rt.StateReviewing {
		t.Fatalf("predecessor fixture is not an ACTIVE attempt: %s", predecessor.State.State)
	}

	const successor = "self-derive-active-attempt-successor"
	if err := k17SelfDerivedRecover(repo, predecessor, successor, "invalidated", io.Discard); err == nil {
		t.Fatal("self-derivation auto-reset an ACTIVE attempt")
	}
	k17RequireSuccessorAbsent(t, repo, successor)
}

func TestReviewRecoverSelfDerivationFailedCriteriaEscalationNeverAutoRecovers(t *testing.T) {
	reviewEnabledHome(t)
	repo, _, predecessor := escalatedCurrentChangesRecoveryFixture(t, "self-derive-failed-criteria")

	const successor = "self-derive-failed-criteria-successor"
	if err := k17SelfDerivedRecover(repo, predecessor, successor, "escalated", io.Discard); err == nil {
		t.Fatal("self-derivation recovered a failed-criteria escalation without a maintainer")
	}
	k17RequireSuccessorAbsent(t, repo, successor)
}

func TestReviewRecoverSelfDerivationNoDriftElectiveResetStillRefuses(t *testing.T) {
	reviewEnabledHome(t)
	repo, predecessor := approvedWorkspaceOverlayRecoveryPredecessor(t, "self-derive-no-drift")

	const successor = "self-derive-no-drift-successor"
	err := k17SelfDerivedRecover(repo, predecessor, successor, "scope_changed", io.Discard)
	if err == nil || err.Error() != "recovery scope has not changed" {
		t.Fatalf("no-drift elective reset error = %v, want \"recovery scope has not changed\"", err)
	}
	k17RequireSuccessorAbsent(t, repo, successor)
}
