package reviewtransaction

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const abandonAuthorizationActor = "maintainer@example.com"

// abandonQuarantineCount counts the entries of the review authority's
// quarantine folder; a missing folder counts as empty.
func abandonQuarantineCount(t *testing.T, repo string) int {
	t.Helper()
	base, _, err := reviewAuthorityRoot(context.Background(), repo)
	if err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(filepath.Join(base, "quarantine"))
	if errors.Is(err, os.ErrNotExist) {
		return 0
	}
	if err != nil {
		t.Fatal(err)
	}
	return len(entries)
}

// handBinding writes the documented authorization binding out line by line
// instead of asking production code to render it.
func handBinding(lineage, revision, snapshot string, extra ...string) string {
	lines := []string{
		CompactAbandonAuthorizationSchema,
		"lineage=" + lineage,
		"revision=" + revision,
		"snapshot_identity=" + snapshot,
		"reason=operator_disposition",
		"captured_lens_results=",
		"findings_present=false",
		"actor=" + abandonAuthorizationActor,
	}
	return strings.Join(append(lines, extra...), "\n")
}

// k23CascadeLine is the binding line naming one cascaded record.
func k23CascadeLine(record CompactRecord) string {
	return "cascade=" + record.State.LineageID + "@" + record.Revision +
		" snapshot_identity=" + record.State.InitialSnapshot.Identity +
		" captured_lens_results= findings_present=false"
}

func TestAbandonRequiresTheMaintainerAuthorizationBinding(t *testing.T) {
	ctx := context.Background()
	repo := initSnapshotRepo(t)
	chain := recoveryChainFixture(t, repo, "abandon-auth", 3)
	target, middle, leaf := chain[0], chain[1], chain[2]
	lineage := target.State.LineageID
	snapshot := target.State.InitialSnapshot.Identity

	base := handBinding(lineage, target.Revision, snapshot)
	exact := handBinding(lineage, target.Revision, snapshot, k23CascadeLine(leaf), k23CascadeLine(middle))
	request := CompactAbandonRequest{
		LineageID:        lineage,
		ExpectedRevision: target.Revision,
		Reason:           "operator_disposition",
		Actor:            abandonAuthorizationActor,
	}

	untouched := func(t *testing.T) {
		t.Helper()
		for _, record := range chain {
			if abandonEntryAbsent(t, repo, record.State.LineageID) {
				t.Fatalf("refused abandonment removed %s", record.State.LineageID)
			}
		}
		if count := abandonQuarantineCount(t, repo); count != 0 {
			t.Fatalf("refused abandonment quarantined %d entries", count)
		}
	}

	refusals := map[string]string{
		"no authorization":                          "",
		"eight-line binding that omits the cascade": base,
		"cascade in the wrong order":                handBinding(lineage, target.Revision, snapshot, k23CascadeLine(middle), k23CascadeLine(leaf)),
		"binding with a trailing newline":           exact + "\n",
	}
	for name, authorization := range refusals {
		t.Run(name, func(t *testing.T) {
			attempt := request
			attempt.MaintainerAuthorization = authorization
			result, err := AbandonCompactStore(ctx, repo, attempt)
			if err == nil || !strings.Contains(err.Error(), "requires an exact maintainer authorization binding") {
				t.Fatalf("abandon with %s = %v", name, err)
			}
			if result.QuarantinePath != "" || len(result.Cascaded) != 0 {
				t.Fatalf("refused abandonment returned a result: %#v", result)
			}
			for _, record := range []CompactRecord{middle, leaf} {
				if want := "cascade=" + record.State.LineageID + "@" + record.Revision; !strings.Contains(err.Error(), want) {
					t.Fatalf("refusal does not name %q: %v", want, err)
				}
			}
			if !strings.Contains(err.Error(), exact) {
				t.Fatalf("refusal does not print the exact binding:\n%v\nwant\n%s", err, exact)
			}
			untouched(t)
		})
	}

	stale := request
	stale.ExpectedRevision = "not-the-revision"
	stale.MaintainerAuthorization = exact
	if _, err := AbandonCompactStore(ctx, repo, stale); !errors.Is(err, ErrConcurrentUpdate) {
		t.Fatalf("stale abandonment = %v, want ErrConcurrentUpdate", err)
	}
	untouched(t)

	badReason := request
	badReason.Reason = "because"
	badReason.MaintainerAuthorization = exact
	if _, err := AbandonCompactStore(ctx, repo, badReason); err == nil || !strings.Contains(err.Error(), "requires reason") {
		t.Fatalf("abandonment with an unknown reason = %v", err)
	}
	untouched(t)

	commit := request
	commit.MaintainerAuthorization = exact
	result, err := AbandonCompactStore(ctx, repo, commit)
	if err != nil {
		t.Fatalf("abandonment with the exact binding: %v", err)
	}
	if result.Status != CompactReclaimCommitted || result.LineageID != lineage || len(result.Cascaded) != 2 ||
		result.Cascaded[0].LineageID != leaf.State.LineageID || result.Cascaded[1].LineageID != middle.State.LineageID {
		t.Fatalf("committed abandonment = %#v", result)
	}
	for _, record := range chain {
		if !abandonEntryAbsent(t, repo, record.State.LineageID) {
			t.Fatalf("committed abandonment left %s in the store", record.State.LineageID)
		}
	}
	if result.Abandonment == nil || result.Abandonment.AuthorizationBinding != exact {
		t.Fatalf("abandonment proof = %#v, want binding %q", result.Abandonment, exact)
	}

	replay, err := AbandonCompactStore(ctx, repo, commit)
	if err != nil || replay.QuarantinePath != result.QuarantinePath {
		t.Fatalf("exact replay = %#v, %v; want quarantine %q", replay, err, result.QuarantinePath)
	}

	mismatched := request
	mismatched.MaintainerAuthorization = base
	if _, err := AbandonCompactStore(ctx, repo, mismatched); err == nil ||
		!strings.Contains(err.Error(), "no committed abandonment record matches") {
		t.Fatalf("replay with another binding = %v", err)
	}
}

func TestAbandonBindingStaysEightLinesWhenNothingElseMoves(t *testing.T) {
	ctx := context.Background()
	repo := initSnapshotRepo(t)
	record := recoveryChainFixture(t, repo, "abandon-eight", 1)[0]
	lineage := record.State.LineageID

	eligibility, err := InspectCompactPristineAbandonment(ctx, repo, lineage)
	if err != nil || !eligibility.Eligible {
		t.Fatalf("eligibility = %#v, %v", eligibility, err)
	}
	want := handBinding(lineage, record.Revision, record.State.InitialSnapshot.Identity)
	got := eligibility.Authorization(lineage, abandonAuthorizationActor, "operator_disposition")
	if got != want || strings.Count(got, "\n") != 7 {
		t.Fatalf("authorization binding =\n%s\nwant\n%s", got, want)
	}
	if _, err := AbandonCompactStore(ctx, repo, CompactAbandonRequest{
		LineageID:               lineage,
		ExpectedRevision:        record.Revision,
		Reason:                  "operator_disposition",
		Actor:                   abandonAuthorizationActor,
		MaintainerAuthorization: want,
	}); err != nil {
		t.Fatalf("abandonment with the eight-line binding: %v", err)
	}
}
