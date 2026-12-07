package reviewtransaction

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// compatHistoricalRctx1Fixture gives the test its own HOME (rctx1 locators
// live under it) and a pristine reviewing lineage to bind a handle to.
func compatHistoricalRctx1Fixture(t *testing.T, lineage string) (string, ReviewRepositoryContextBinding) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	repo := initSnapshotRepo(t)
	record, _ := pristineReviewingFixture(t, repo, lineage)
	return repo, ReviewRepositoryContextBinding{
		LineageID:      record.State.LineageID,
		TargetIdentity: record.State.InitialSnapshot.Identity,
		Revision:       record.State.CapturePhaseRevision,
	}
}

// compatSeedArchivedRctx1Locator writes an rctx1 locator the way older
// releases did; production no longer writes them.
func compatSeedArchivedRctx1Locator(ctx context.Context, repo string, binding ReviewRepositoryContextBinding) (string, error) {
	identity, err := reviewRepositoryIdentity(ctx, repo)
	if err != nil {
		return "", err
	}
	handle := reviewRepositoryContextHandle(binding, identity)
	path, err := reviewRepositoryContextPath(handle)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return "", err
	}
	payload, err := json.Marshal(reviewRepositoryContextFile{
		Schema:             ReviewRepositoryContextSchema,
		Handle:             handle,
		LineageID:          binding.LineageID,
		TargetIdentity:     binding.TargetIdentity,
		Revision:           binding.Revision,
		RepositoryIdentity: identity.RepositoryIdentity,
		RepositoryRoot:     identity.RepositoryRoot,
		GitCommonDir:       identity.GitCommonDir,
		GitDir:             identity.GitDir,
	})
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(path, append(payload, '\n'), 0o600); err != nil {
		return "", err
	}
	return handle, nil
}

// compatFixtureBinding reads the binding of a capture fixture's stored state.
func compatFixtureBinding(t *testing.T, fixture compactReviewerCaptureFixture) (CompactRecord, ReviewRepositoryContextBinding) {
	t.Helper()
	record, err := fixture.store.Load()
	if err != nil {
		t.Fatalf("load fixture state: %v", err)
	}
	return record, ReviewRepositoryContextBinding{
		LineageID:      record.State.LineageID,
		TargetIdentity: record.State.InitialSnapshot.Identity,
		Revision:       record.State.CapturePhaseRevision,
	}
}

func compatReadStateFile(t *testing.T, store CompactStore) []byte {
	t.Helper()
	payload, err := os.ReadFile(store.StatePath())
	if err != nil {
		t.Fatalf("read state file: %v", err)
	}
	return payload
}

func TestCompatHistoricalRctx1ContextIsReadOnly(t *testing.T) {
	repo, binding := compatHistoricalRctx1Fixture(t, "historical-rctx1")
	handle, err := compatSeedArchivedRctx1Locator(t.Context(), repo, binding)
	if err != nil {
		t.Fatalf("seed rctx1 locator: %v", err)
	}
	locator := filepath.Join(os.Getenv("HOME"), ".lsh", "review-contexts", "v1", handle+".json")
	before, err := os.ReadFile(locator)
	if err != nil {
		t.Fatalf("read rctx1 locator: %v", err)
	}

	root, resolved, err := ResolveHistoricalReviewRepositoryContextBinding(t.Context(), handle)
	if err != nil {
		t.Fatalf("ResolveHistoricalReviewRepositoryContextBinding: %v", err)
	}
	if root != repo {
		t.Fatalf("historical root = %q, want %q", root, repo)
	}
	if resolved != binding {
		t.Fatalf("historical binding = %+v, want %+v", resolved, binding)
	}
	if _, err := ResolveReviewRepositoryContext(t.Context(), repo, handle, binding); err == nil {
		t.Fatalf("ResolveReviewRepositoryContext accepted an rctx1 handle")
	}
	after, err := os.ReadFile(locator)
	if err != nil {
		t.Fatalf("re-read rctx1 locator: %v", err)
	}
	if !bytes.Equal(after, before) {
		t.Fatalf("rctx1 locator changed:\nbefore %s\nafter  %s", before, after)
	}
}

func TestCompatRctx2HandleIsOpaqueDigest(t *testing.T) {
	fixture := newCompactReviewerCaptureFixture(t, "rctx2-opaque")
	_, binding := compatFixtureBinding(t, fixture)
	handle, err := deriveReviewRepositoryContextV2Token(t.Context(), fixture.store.repo, binding)
	if err != nil {
		t.Fatalf("deriveReviewRepositoryContextV2Token: %v", err)
	}
	if !validReviewRepositoryContextV2Handle(handle) {
		t.Fatalf("derived handle %q is not a valid rctx2 handle", handle)
	}
	if want := len(reviewRepositoryContextV2HandlePrefix) + reviewRepositoryContextV2DigestBytes; len(handle) != want || want != 70 {
		t.Fatalf("handle length = %d, want 70 (prefix %q + 64)", len(handle), reviewRepositoryContextV2HandlePrefix)
	}

	var forbidden []string
	if lease, err := OpenRepositoryIdentityLease(t.Context(), fixture.store.repo); err == nil {
		identity := lease.Identity()
		forbidden = append(forbidden, identity.RepositoryRoot, identity.GitCommonDir, identity.GitDir)
	}
	forbidden = append(forbidden, os.Getenv("HOME"), `C:\\`)
	for _, value := range forbidden {
		if value == "" {
			continue
		}
		if strings.Contains(handle, value) {
			t.Fatalf("handle %q carries %q", handle, value)
		}
	}

	digest := strings.TrimPrefix(handle, "rctx2_")
	if decoded, err := base64.RawURLEncoding.DecodeString(digest); err == nil && json.Valid(decoded) {
		t.Fatalf("base64 body of the handle decodes to JSON: %s", decoded)
	}
	raw, err := hex.DecodeString(digest)
	if err != nil {
		t.Fatalf("handle body is not hex: %v", err)
	}
	if len(raw) != sha256.Size {
		t.Fatalf("handle digest has %d bytes, want %d", len(raw), sha256.Size)
	}
	if json.Valid(raw) {
		t.Fatalf("handle digest decodes to JSON: %s", raw)
	}
}

func TestCompatRctx2HandleResolvesWithoutMutation(t *testing.T) {
	fixture := newCompactReviewerCaptureFixture(t, "rctx2-round-trip")
	before, binding := compatFixtureBinding(t, fixture)
	stateBefore := compatReadStateFile(t, fixture.store)
	handle, err := deriveReviewRepositoryContextV2Token(t.Context(), fixture.store.repo, binding)
	if err != nil {
		t.Fatalf("deriveReviewRepositoryContextV2Token: %v", err)
	}

	requireResolved := func(step string) {
		t.Helper()
		root, resolved, err := resolveReviewRepositoryContextV2Token(t.Context(), fixture.store.repo, handle, binding)
		if err != nil {
			t.Fatalf("%s: resolve: %v", step, err)
		}
		if root != fixture.store.repo {
			t.Fatalf("%s: root = %q, want %q", step, root, fixture.store.repo)
		}
		if resolved != binding {
			t.Fatalf("%s: binding = %+v, want %+v", step, resolved, binding)
		}
	}

	requireResolved("first resolution")
	if after := compatReadStateFile(t, fixture.store); !bytes.Equal(after, stateBefore) {
		t.Fatalf("resolution mutated the authority state file")
	}
	if _, err := fixture.store.CaptureAdmittedReviewerResult(t.Context(), fixture.request); err != nil {
		t.Fatalf("CaptureAdmittedReviewerResult: %v", err)
	}
	captured, err := fixture.store.Load()
	if err != nil {
		t.Fatalf("reload after capture: %v", err)
	}
	if captured.Revision == before.Revision {
		t.Fatalf("capture did not advance the revision %q", before.Revision)
	}
	if captured.State.CapturePhaseRevision != binding.Revision {
		t.Fatalf("capture phase revision = %q, want %q", captured.State.CapturePhaseRevision, binding.Revision)
	}
	requireResolved("resolution after capture")

	locators := filepath.Join(os.Getenv("HOME"), ".lsh", "review-contexts")
	if _, err := os.Stat(locators); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("stat %s = %v, want not-exist: rctx2 must not create v1 locators", locators, err)
	}
}

func TestCompatRctx2HandleRefusesTamperAndConfinement(t *testing.T) {
	fixture := newCompactReviewerCaptureFixture(t, "rctx2-refusals")
	_, binding := compatFixtureBinding(t, fixture)
	handle, err := deriveReviewRepositoryContextV2Token(t.Context(), fixture.store.repo, binding)
	if err != nil {
		t.Fatalf("deriveReviewRepositoryContextV2Token: %v", err)
	}
	other := initSnapshotRepo(t)
	digest := strings.TrimPrefix(handle, "rctx2_")

	withLineage := binding
	withLineage.LineageID = "rctx2-wrong-lineage"
	withTarget := binding
	withTarget.TargetIdentity = hash("rctx2-wrong-target")
	withRevision := binding
	withRevision.Revision = hash("rctx2-stale-phase")

	rows := []struct {
		name    string
		repo    string
		handle  string
		binding *ReviewRepositoryContextBinding
	}{
		{name: "unknown prefix", handle: "rctx3_" + digest},
		{name: "malformed alphabet", handle: "rctx2_" + strings.Repeat("%", 64)},
		{name: "uppercase digest", handle: "rctx2_" + strings.ToUpper(digest)},
		{name: "truncated digest", handle: "rctx2_" + digest[:len(digest)-1]},
		{name: "oversized digest", handle: handle + "a"},
		{name: "wrong repository", repo: other},
		{name: "traversal", repo: fixture.store.repo + string(filepath.Separator) + ".."},
		{name: "wrong lineage", binding: &withLineage},
		{name: "wrong target", binding: &withTarget},
		{name: "stale phase", binding: &withRevision},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			repo, rowHandle, rowBinding := fixture.store.repo, handle, binding
			if row.repo != "" {
				repo = row.repo
			}
			if row.handle != "" {
				rowHandle = row.handle
			}
			if row.binding != nil {
				rowBinding = *row.binding
			}
			before := compatReadStateFile(t, fixture.store)
			root, resolved, err := resolveReviewRepositoryContextV2Token(t.Context(), repo, rowHandle, rowBinding)
			if err == nil {
				t.Fatalf("resolution succeeded, want refusal")
			}
			if root != "" {
				t.Fatalf("refused resolution returned root %q", root)
			}
			if resolved != (ReviewRepositoryContextBinding{}) {
				t.Fatalf("refused resolution returned binding %+v", resolved)
			}
			for _, path := range []string{fixture.store.repo, other} {
				if strings.Contains(err.Error(), path) {
					t.Fatalf("refusal discloses path %q: %v", path, err)
				}
			}
			if after := compatReadStateFile(t, fixture.store); !bytes.Equal(after, before) {
				t.Fatalf("refused resolution mutated the authority state file")
			}
		})
	}
}

func TestCompatRctx2HandleRejectsMovedWorktree(t *testing.T) {
	fixture := newCompactReviewerCaptureFixture(t, "rctx2-moved-worktree")
	_, binding := compatFixtureBinding(t, fixture)
	original := fixture.store.repo
	handle, err := deriveReviewRepositoryContextV2Token(t.Context(), original, binding)
	if err != nil {
		t.Fatalf("deriveReviewRepositoryContextV2Token: %v", err)
	}
	moved := original + "-moved"
	if err := os.Rename(original, moved); err != nil {
		t.Fatalf("move worktree: %v", err)
	}
	t.Cleanup(func() {
		if err := os.Rename(moved, original); err != nil {
			t.Errorf("restore moved worktree: %v", err)
		}
	})

	root, resolved, err := resolveReviewRepositoryContextV2Token(t.Context(), moved, handle, binding)
	if err == nil {
		t.Fatalf("resolution in a moved worktree succeeded, want refusal")
	}
	if root != "" {
		t.Fatalf("refused resolution returned root %q", root)
	}
	if resolved != (ReviewRepositoryContextBinding{}) {
		t.Fatalf("refused resolution returned binding %+v", resolved)
	}
	for _, path := range []string{original, moved} {
		if strings.Contains(err.Error(), path) {
			t.Fatalf("refusal discloses path %q: %v", path, err)
		}
	}
}
