package cli

import (
	"reflect"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

func TestReviewTargetEvidenceTokenRoundTrip(t *testing.T) {
	snapshot := reviewtransaction.Snapshot{
		Kind:          reviewtransaction.TargetCurrentChanges,
		Projection:    reviewtransaction.ProjectionWorkspace,
		BaseTree:      strings.Repeat("a", 40),
		CandidateTree: strings.Repeat("b", 40),
		PathsDigest:   "sha256:" + strings.Repeat("c", 64),
		Identity:      "sha256:" + strings.Repeat("d", 64),
	}
	token := formatReviewTargetEvidence(snapshot)
	if !strings.HasPrefix(token, "v1:") {
		t.Fatalf("token %q lacks the v1 prefix", token)
	}
	if strings.Contains(strings.TrimPrefix(token, "v1:"), "::") {
		t.Fatalf("token %q has an empty component", token)
	}
	parsed, err := parseReviewTargetEvidenceToken(token)
	if err != nil {
		t.Fatalf("parse %q: %v", token, err)
	}
	want := reviewTargetEvidence{
		Kind:          string(snapshot.Kind),
		Projection:    string(snapshot.Projection),
		BaseTree:      snapshot.BaseTree,
		CandidateTree: snapshot.CandidateTree,
		PathsDigest:   snapshot.PathsDigest,
	}
	if parsed != want {
		t.Fatalf("parsed = %#v, want %#v", parsed, want)
	}
	if _, err := parseReviewTargetEvidenceToken("v1:wrong"); err == nil {
		t.Fatal("truncated token parsed")
	}
}

func TestReviewTargetEvidenceDifferences(t *testing.T) {
	negotiated := reviewTargetEvidence{
		Kind:          "current-changes",
		Projection:    "workspace",
		BaseTree:      strings.Repeat("a", 40),
		CandidateTree: strings.Repeat("b", 40),
		PathsDigest:   strings.Repeat("c", 64),
	}
	if got := reviewTargetEvidenceDifferences(negotiated, negotiated); len(got) != 0 {
		t.Fatalf("identical evidence differs: %v", got)
	}

	moved := negotiated
	moved.CandidateTree = strings.Repeat("e", 40)
	moved.PathsDigest = strings.Repeat("f", 64)
	if got := reviewTargetEvidenceDifferences(negotiated, moved); !reflect.DeepEqual(got, []string{"candidate_tree", "paths_digest"}) {
		t.Fatalf("moved candidate differences = %v", got)
	}

	rebased := negotiated
	rebased.BaseTree = strings.Repeat("1", 40)
	if got := reviewTargetEvidenceDifferences(negotiated, rebased); !reflect.DeepEqual(got, []string{"base_tree"}) {
		t.Fatalf("rebased differences = %v", got)
	}
}
