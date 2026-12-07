package cli

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
	"github.com/gentleman-programming/gentle-ai/v5/internal/state"
)

// k19ForgedDispositionAuthorization carries the recovery-authorization schema
// prefix but binds to content no real edge has, so the store sees a
// content-mismatched (and therefore eligible) leaf.
const k19ForgedDispositionAuthorization = "lsh.review-recovery-authorization/v1\n" +
	"predecessor_lineage=impossible-mismatch\n" +
	"predecessor_revision=impossible\n" +
	"target_identity=impossible\n" +
	"actor=maintainer@example.com\n" +
	"reason=impossible"

// newCandidateInspectionReview starts a negotiated review on a fresh repo
// whose tracked.txt holds tracked (plus a hostile-named new file when hostile
// is set) and returns the repo, the provider-issued binding arguments, the
// started compact record and tracked.txt's index in the frozen snapshot.
func newCandidateInspectionReview(t *testing.T, tracked string, hostile bool) (string, []string, reviewtransaction.CompactRecord, int) {
	t.Helper()
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	writeReviewStartCandidate(t, repo, "tracked.txt", tracked, 0o644)
	if hostile {
		writeReviewStartCandidate(t, repo, "drive name 'quote';$.txt", "hostile path\n", 0o644)
	}
	started := runNegotiatedReviewStart(t, repo, "inspect-candidate")

	store, err := reviewtransaction.CompactAuthoritativeStore(context.Background(), repo, started.LineageID)
	if err != nil {
		t.Fatal(err)
	}
	record, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}

	paths := record.State.InitialSnapshot.Paths
	index := slices.Index(paths, "tracked.txt")
	if index < 0 {
		t.Fatalf("snapshot paths omit tracked.txt: %v", paths)
	}

	ctx := started.RepositoryContext
	args := []string{
		"--cwd", repo,
		"--cwd", repo,
		"--repository-context", ctx.Handle,
		"--expected-revision", ctx.Revision,
		"--lineage", started.LineageID,
		"--target", ctx.TargetIdentity,
		"--lens", started.SelectedLenses[0],
		"--order", "0",
	}
	return repo, args, record, index
}

// staleManagedReviewerAssets makes the home's install state record a digest
// this binary never embeds, leaving every other recorded field in place.
func staleManagedReviewerAssets(t *testing.T, home string) {
	t.Helper()
	k19RecordManagedAssetDigest(t, home, "sha256:stale")
}

// k19ConvergeManagedReviewerAssets records the digest this binary embeds.
func k19ConvergeManagedReviewerAssets(t *testing.T, home string) {
	t.Helper()
	digest, err := managedAssetDigest()
	if err != nil {
		t.Fatal(err)
	}
	k19RecordManagedAssetDigest(t, home, digest)
}

// k19RecordManagedAssetDigest rewrites only the managed-asset digest of the
// install state under home; a home without state starts from zero.
func k19RecordManagedAssetDigest(t *testing.T, home, digest string) {
	t.Helper()
	current, err := state.Read(home)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("read install state: %v", err)
		}
		current = state.InstallState{}
	}
	current.ManagedAssetDigest = digest
	if err := state.Write(home, current); err != nil {
		t.Fatalf("write install state: %v", err)
	}
}

// retireCompactAuthorityForReviewRepairTest rewrites record on disk the way
// an older build persisted it: snapshot identities in the retired format and
// a revision recomputed over the rewritten state.
func retireCompactAuthorityForReviewRepairTest(t *testing.T, store reviewtransaction.CompactStore, record reviewtransaction.CompactRecord) []byte {
	t.Helper()
	retired := record.State
	retired.InitialSnapshot.Identity = k19RetiredSnapshotIdentity(retired.InitialSnapshot)
	retired.CurrentSnapshot.Identity = k19RetiredSnapshotIdentity(retired.CurrentSnapshot)

	stateJSON, err := json.Marshal(retired)
	if err != nil {
		t.Fatalf("marshal retired state: %v", err)
	}
	revisionSum := sha256.Sum256(append([]byte("lsh.review-state/v2\x00"), stateJSON...))

	rewritten := record
	rewritten.State = retired
	rewritten.Revision = "sha256:" + hex.EncodeToString(revisionSum[:])
	payload, err := json.MarshalIndent(rewritten, "", "  ")
	if err != nil {
		t.Fatalf("marshal retired record: %v", err)
	}
	payload = append(payload, '\n')
	if err := os.WriteFile(store.StatePath(), payload, 0o644); err != nil {
		t.Fatalf("write retired record: %v", err)
	}
	return payload
}

// k19RetiredSnapshotIdentity computes the snapshot identity format retired
// builds wrote: a domain prefix, then length-framed values.
func k19RetiredSnapshotIdentity(snapshot reviewtransaction.Snapshot) string {
	var prefix string
	var values []string
	switch {
	case snapshot.Kind == reviewtransaction.TargetBaseWorkspaceOverlay:
		prefix = "lsh.review-snapshot/base-workspace-overlay/v1\x00"
	case snapshot.Projection == reviewtransaction.ProjectionStaged:
		prefix = "lsh.review-snapshot/v2\x00"
	default:
		prefix = "lsh.review-snapshot/v1\x00"
	}
	if snapshot.Projection == reviewtransaction.ProjectionStaged {
		values = []string{string(snapshot.Kind), string(snapshot.Projection), snapshot.BaseTree, snapshot.CandidateTree, snapshot.PathsDigest, snapshot.IntendedUntrackedProof}
	} else {
		values = []string{string(snapshot.Kind), snapshot.BaseTree, snapshot.CandidateTree, snapshot.PathsDigest, snapshot.IntendedUntrackedProof}
	}
	values = append(values, snapshot.IntendedUntracked...)
	values = append(values, snapshot.LedgerIDs...)

	hash := sha256.New()
	hash.Write([]byte(prefix))
	for _, value := range values {
		hash.Write([]byte(strconv.Itoa(len(value)) + "\x00" + value + "\x00"))
	}
	return "sha256:" + hex.EncodeToString(hash.Sum(nil))
}

// authorityDispositionAuthorization renders the maintainer authorization a
// leaf disposition plan expects. It is built independently of production.
func authorityDispositionAuthorization(plan reviewtransaction.AuthorityDispositionPlan) string {
	return strings.Join([]string{
		"lsh.review-disposition-authorization/v1",
		"schema=" + plan.Schema,
		"repository=" + plan.RepositoryBinding,
		"class=" + plan.AnomalyClass,
		"plan_digest=" + plan.PlanDigest,
		"inventory_revision=" + plan.AuthorityInventoryRevision,
		"actor=" + plan.Actor,
		"reason=" + plan.Reason,
	}, "\n")
}
