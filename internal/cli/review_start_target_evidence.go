package cli

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

const r5TargetEvidenceVersion = "v1"

// reviewTargetEvidenceTreePattern matches a SHA-1 or SHA-256 Git tree hash.
var reviewTargetEvidenceTreePattern = regexp.MustCompile(`^[0-9a-f]{40}(?:[0-9a-f]{24})?$`)

var r5TargetEvidenceDigestPattern = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

// reviewTargetDriftComponentNames is the closed set of component names a
// drift report may list.
var reviewTargetDriftComponentNames = map[string]bool{
	"kind":           true,
	"projection":     true,
	"base_tree":      true,
	"candidate_tree": true,
	"paths_digest":   true,
}

// reviewTargetEvidence holds the five identity components a negotiated
// continuation carries in its evidence token.
type reviewTargetEvidence struct {
	Kind          string
	Projection    string
	BaseTree      string
	CandidateTree string
	PathsDigest   string
}

func r5TargetEvidenceOf(snapshot reviewtransaction.Snapshot) reviewTargetEvidence {
	return reviewTargetEvidence{
		Kind:          string(snapshot.Kind),
		Projection:    string(facadeProjection(snapshot.Projection)),
		BaseTree:      snapshot.BaseTree,
		CandidateTree: snapshot.CandidateTree,
		PathsDigest:   snapshot.PathsDigest,
	}
}

// formatReviewTargetEvidence renders the evidence token of snapshot.
func formatReviewTargetEvidence(snapshot reviewtransaction.Snapshot) string {
	evidence := r5TargetEvidenceOf(snapshot)
	return strings.Join([]string{r5TargetEvidenceVersion, evidence.Kind, evidence.Projection, evidence.BaseTree, evidence.CandidateTree, evidence.PathsDigest}, ":")
}

// parseReviewTargetEvidenceToken reads an evidence token back.
func parseReviewTargetEvidenceToken(token string) (reviewTargetEvidence, error) {
	fields := strings.SplitN(strings.TrimSpace(token), ":", 6)
	if len(fields) != 6 || fields[0] != r5TargetEvidenceVersion {
		return reviewTargetEvidence{}, fmt.Errorf("--target-evidence must be %s:kind:projection:base_tree:candidate_tree:paths_digest", r5TargetEvidenceVersion)
	}
	evidence := reviewTargetEvidence{Kind: fields[1], Projection: fields[2], BaseTree: fields[3], CandidateTree: fields[4], PathsDigest: fields[5]}
	if evidence.Kind == "" || evidence.Projection == "" {
		return reviewTargetEvidence{}, errors.New("--target-evidence carries an empty kind or projection")
	}
	if evidence.BaseTree != "" && !reviewTargetEvidenceTreePattern.MatchString(evidence.BaseTree) {
		return reviewTargetEvidence{}, errors.New("--target-evidence base_tree is not a Git tree hash")
	}
	if !reviewTargetEvidenceTreePattern.MatchString(evidence.CandidateTree) {
		return reviewTargetEvidence{}, errors.New("--target-evidence candidate_tree is not a Git tree hash")
	}
	if !r5TargetEvidenceDigestPattern.MatchString(evidence.PathsDigest) {
		return reviewTargetEvidence{}, errors.New("--target-evidence paths_digest is not a sha256 digest")
	}
	return evidence, nil
}

// identity recomputes the snapshot identity from the components alone.
func (e reviewTargetEvidence) identity() string {
	return reviewtransaction.IdentityForComponents(reviewtransaction.TargetKind(e.Kind), reviewtransaction.Projection(e.Projection),
		e.BaseTree, e.CandidateTree, e.PathsDigest)
}

func (e reviewTargetEvidence) r5Components() ReviewIntegrationNegotiatedComponents {
	return ReviewIntegrationNegotiatedComponents{
		Kind:          e.Kind,
		Projection:    e.Projection,
		BaseTree:      e.BaseTree,
		CandidateTree: e.CandidateTree,
		PathsDigest:   e.PathsDigest,
	}
}

// reviewTargetEvidenceDifferences names the components that differ, in token
// order; nil when none does.
func reviewTargetEvidenceDifferences(expected, actual reviewTargetEvidence) []string {
	var names []string
	if expected.Kind != actual.Kind {
		names = append(names, "kind")
	}
	if expected.Projection != actual.Projection {
		names = append(names, "projection")
	}
	if expected.BaseTree != actual.BaseTree {
		names = append(names, "base_tree")
	}
	if expected.CandidateTree != actual.CandidateTree {
		names = append(names, "candidate_tree")
	}
	if expected.PathsDigest != actual.PathsDigest {
		names = append(names, "paths_digest")
	}
	return names
}

// validReviewTargetDriftComponents checks the shape of reported components.
func validReviewTargetDriftComponents(components ReviewIntegrationNegotiatedComponents) bool {
	if components.Kind == "" || components.Projection == "" {
		return false
	}
	if components.BaseTree != "" && !reviewTargetEvidenceTreePattern.MatchString(components.BaseTree) {
		return false
	}
	return reviewTargetEvidenceTreePattern.MatchString(components.CandidateTree) &&
		r5TargetEvidenceDigestPattern.MatchString(components.PathsDigest)
}

// reviewNegotiatedStaleTargetRefusal explains why the negotiated target no
// longer matches the live snapshot, using the evidence token when it can.
func reviewNegotiatedStaleTargetRefusal(targetIdentity, evidenceToken string, snapshot reviewtransaction.Snapshot, consentMode reviewStartConsentMode, repo string) error {
	expected, parseErr := parseReviewTargetEvidenceToken(evidenceToken)
	if strings.TrimSpace(evidenceToken) == "" || parseErr != nil || expected.identity() != targetIdentity {
		return reviewPreflightRefusal(reviewPreflightStaleTargetReason, errors.New("review start target does not match the freshly built snapshot"))
	}
	actual := r5TargetEvidenceOf(snapshot)
	differing := reviewTargetEvidenceDifferences(expected, actual)
	reason := reviewPreflightStaleTargetReason
	if len(differing) == 0 {
		reason.NextAction = "stop"
		reason.RetrySafeFalse = true
		return reviewPreflightRefusal(reason, errors.New("the negotiated identity hash drifted while every evidence component matches the live workspace; this is a review derivation defect, do not retry the same request; report it"))
	}
	reason.Context = &ReviewIntegrationFailureContext{TargetDrift: &ReviewIntegrationTargetDrift{
		Expected:            expected.r5Components(),
		Actual:              actual.r5Components(),
		DifferingComponents: differing,
	}}
	switch consentMode {
	case reviewConsentModeGranted, reviewConsentModeGrantedSession, reviewConsentModeDeclined:
		_ = recordReviewConsentStaleRefusal(repo, targetIdentity)
	}
	return reviewPreflightRefusal(reason, fmt.Errorf("the negotiated candidate moved between negotiation and answer: %s changed; wait for concurrent writes to settle, then re-derive the next transition with review.status before spending another consent answer", strings.Join(differing, ", ")))
}

// --- Stale consent marker -------------------------------------------------

const reviewConsentStaleMarkerSchema = "lsh.review-consent-stale-marker/v1"

// reviewConsentStaleMarkerWindow is how long the stop hook honours a marker.
const reviewConsentStaleMarkerWindow = 15 * time.Minute

// reviewConsentStaleMarker records that a consent answer was spent on a
// candidate that had moved.
type reviewConsentStaleMarker struct {
	Schema                string    `json:"schema"`
	RefusedTargetIdentity string    `json:"refused_target_identity"`
	FirstRefusedAt        time.Time `json:"first_refused_at"`
	LastRefusedAt         time.Time `json:"last_refused_at"`
}

// reviewConsentStaleMarkerPath is keyed by the canonical repository path.
func reviewConsentStaleMarkerPath(home, repo string) string {
	canonical, err := filepath.Abs(repo)
	if err != nil {
		canonical = repo
	}
	canonical = filepath.Clean(canonical)
	if resolved, err := filepath.EvalSymlinks(canonical); err == nil {
		canonical = filepath.Clean(resolved)
	}
	sum := sha256.Sum256([]byte(canonical))
	return filepath.Join(home, ".lsh", "review-stop-hook", "v1", "consent-stale", hex.EncodeToString(sum[:])+".json")
}

// recordReviewConsentStaleRefusal writes or refreshes the marker of repo.
func recordReviewConsentStaleRefusal(repo, targetIdentity string) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return fmt.Errorf("resolve user home directory: %w", err)
	}
	now := time.Now().UTC()
	marker := reviewConsentStaleMarker{Schema: reviewConsentStaleMarkerSchema, RefusedTargetIdentity: targetIdentity, FirstRefusedAt: now, LastRefusedAt: now}
	if previous, ok, readErr := readReviewConsentStaleMarker(repo); readErr == nil && ok {
		marker.FirstRefusedAt = previous.FirstRefusedAt
	}
	payload, err := json.Marshal(marker)
	if err != nil {
		return fmt.Errorf("encode the consent stale marker: %w", err)
	}
	path := reviewConsentStaleMarkerPath(home, repo)
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create the consent stale marker directory: %w", err)
	}
	temporary, err := os.CreateTemp(dir, ".consent-stale-*")
	if err != nil {
		return fmt.Errorf("create the consent stale marker: %w", err)
	}
	cleanup := func() { _ = os.Remove(temporary.Name()) }
	if _, err := temporary.Write(payload); err != nil {
		_ = temporary.Close()
		cleanup()
		return fmt.Errorf("write the consent stale marker: %w", err)
	}
	if err := temporary.Chmod(0o600); err != nil {
		_ = temporary.Close()
		cleanup()
		return fmt.Errorf("set the consent stale marker mode: %w", err)
	}
	if err := temporary.Close(); err != nil {
		cleanup()
		return fmt.Errorf("close the consent stale marker: %w", err)
	}
	if err := os.Rename(temporary.Name(), path); err != nil {
		cleanup()
		return fmt.Errorf("publish the consent stale marker: %w", err)
	}
	return nil
}

// readReviewConsentStaleMarker reads the marker of repo; a missing, invalid
// or foreign-schema marker reads as absent.
func readReviewConsentStaleMarker(repo string) (reviewConsentStaleMarker, bool, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return reviewConsentStaleMarker{}, false, fmt.Errorf("resolve user home directory: %w", err)
	}
	payload, err := os.ReadFile(reviewConsentStaleMarkerPath(home, repo))
	if errors.Is(err, os.ErrNotExist) {
		return reviewConsentStaleMarker{}, false, nil
	}
	if err != nil {
		return reviewConsentStaleMarker{}, false, fmt.Errorf("read the consent stale marker: %w", err)
	}
	var marker reviewConsentStaleMarker
	if json.Unmarshal(payload, &marker) != nil || marker.Schema != reviewConsentStaleMarkerSchema {
		return reviewConsentStaleMarker{}, false, nil
	}
	return marker, true, nil
}
