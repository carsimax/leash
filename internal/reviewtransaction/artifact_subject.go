package reviewtransaction

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
)

// ArtifactSubjectSchema names the only accepted artifact-subject layout.
const ArtifactSubjectSchema = "lsh.review-artifact-subject/v2"

// aaChangedPathManifestDomain separates the manifest digest from every other
// SHA-256 the package computes.
const aaChangedPathManifestDomain = "lsh.review-changed-path-manifest/v1"

// ArtifactSubject is the identity of one reviewer execution: the lineage and
// authority revision it ran under, the frozen trees and changed-path manifest
// it inspected, the lens slot it filled, and an optional correction target.
// Every field is a string or an int so the value is comparable with ==.
type ArtifactSubject struct {
	Schema                    string `json:"schema"`
	SubjectHash               string `json:"subject_hash"`
	LineageID                 string `json:"lineage_id"`
	AuthorityRevision         string `json:"authority_revision"`
	TargetIdentity            string `json:"target_identity"`
	CandidateDiffSHA256       string `json:"candidate_diff_sha256,omitempty"`
	BaseTree                  string `json:"base_tree,omitempty"`
	CandidateTree             string `json:"candidate_tree,omitempty"`
	ChangedPathManifestSHA256 string `json:"changed_path_manifest_sha256"`
	Lens                      string `json:"lens"`
	SelectedOrder             int    `json:"selected_order"`
	CorrectionTargetIdentity  string `json:"correction_target_identity,omitempty"`
}

// aaSubjectPreimage is the exact key layout hashed into a subject hash. The
// trees are always present; the correction target only when set.
type aaSubjectPreimage struct {
	Schema                    string `json:"schema"`
	LineageID                 string `json:"lineage_id"`
	AuthorityRevision         string `json:"authority_revision"`
	TargetIdentity            string `json:"target_identity"`
	BaseTree                  string `json:"base_tree"`
	CandidateTree             string `json:"candidate_tree"`
	ChangedPathManifestSHA256 string `json:"changed_path_manifest_sha256"`
	Lens                      string `json:"lens"`
	SelectedOrder             int    `json:"selected_order"`
	CorrectionTargetIdentity  string `json:"correction_target_identity,omitempty"`
}

// newArtifactSubjectIdentity projects a subject onto its hashed fields; the
// subject hash itself and the retired candidate diff digest are left out.
func newArtifactSubjectIdentity(subject ArtifactSubject) aaSubjectPreimage {
	return aaSubjectPreimage{
		Schema:                    subject.Schema,
		LineageID:                 subject.LineageID,
		AuthorityRevision:         subject.AuthorityRevision,
		TargetIdentity:            subject.TargetIdentity,
		BaseTree:                  subject.BaseTree,
		CandidateTree:             subject.CandidateTree,
		ChangedPathManifestSHA256: subject.ChangedPathManifestSHA256,
		Lens:                      subject.Lens,
		SelectedOrder:             subject.SelectedOrder,
		CorrectionTargetIdentity:  subject.CorrectionTargetIdentity,
	}
}

// aaDomainDigest hashes domain, one NUL byte, then payload.
func aaDomainDigest(domain string, payload []byte) string {
	hasher := sha256.New()
	hasher.Write([]byte(domain))
	hasher.Write([]byte{0})
	hasher.Write(payload)
	return "sha256:" + hex.EncodeToString(hasher.Sum(nil))
}

// artifactSubjectHash is the domain-separated self-hash of a subject.
func artifactSubjectHash(subject ArtifactSubject) string {
	payload, _ := json.Marshal(newArtifactSubjectIdentity(subject))
	return aaDomainDigest(ArtifactSubjectSchema, payload)
}

// ChangedPathManifestDigest validates a frozen changed-path manifest and
// returns its domain-separated digest.
func ChangedPathManifestDigest(entries []ChangedPathManifestEntry) (string, error) {
	if err := ValidateChangedPathManifest(entries); err != nil {
		return "", err
	}
	payload, err := json.Marshal(entries)
	if err != nil {
		return "", fmt.Errorf("encode changed-path manifest: %w", err)
	}
	return aaDomainDigest(aaChangedPathManifestDomain, payload), nil
}

// NewArtifactSubject binds one selected lens slot of state, at revision, to
// the frozen candidate context the reviewer will inspect.
func NewArtifactSubject(state CompactState, revision string, frozen FrozenCandidateContext, lens string, order int, correctionTargetIdentity string) (ArtifactSubject, error) {
	snapshot := state.InitialSnapshot
	if validateLineageID(state.LineageID) != nil || !validSHA256(revision) || !validSHA256(snapshot.Identity) {
		return ArtifactSubject{}, errors.New("artifact subject authority binding is incomplete")
	}
	if order < 0 || order >= len(state.SelectedLenses) || state.SelectedLenses[order] != lens || !isSupportedLens(lens) {
		return ArtifactSubject{}, errors.New("artifact subject does not bind a selected lens slot")
	}
	if correctionTargetIdentity != "" && !validSHA256(correctionTargetIdentity) {
		return ArtifactSubject{}, errors.New("artifact subject correction identity is invalid")
	}
	if !validGitTree(frozen.BaseTree) || !validGitTree(frozen.CandidateTree) ||
		frozen.BaseTree != snapshot.BaseTree || frozen.CandidateTree != snapshot.CandidateTree {
		// refusal:by-design world-action: a frozen context built from other trees is a caller defect; the exit is rebuilding it from the recorded snapshot
		return ArtifactSubject{}, errors.New("artifact subject trees do not match the frozen snapshot")
	}
	manifestDigest, err := ChangedPathManifestDigest(frozen.ChangedPathManifest)
	if err != nil {
		return ArtifactSubject{}, err
	}
	manifestPaths := make([]string, 0, len(frozen.ChangedPathManifest))
	for _, entry := range frozen.ChangedPathManifest {
		manifestPaths = append(manifestPaths, entry.Path)
	}
	if !reflect.DeepEqual(manifestPaths, snapshot.Paths) {
		return ArtifactSubject{}, errors.New("artifact subject manifest does not match the frozen snapshot paths")
	}
	subject := ArtifactSubject{
		Schema:                    ArtifactSubjectSchema,
		LineageID:                 state.LineageID,
		AuthorityRevision:         revision,
		TargetIdentity:            snapshot.Identity,
		BaseTree:                  frozen.BaseTree,
		CandidateTree:             frozen.CandidateTree,
		ChangedPathManifestSHA256: manifestDigest,
		Lens:                      lens,
		SelectedOrder:             order,
		CorrectionTargetIdentity:  correctionTargetIdentity,
	}
	subject.SubjectHash = artifactSubjectHash(subject)
	if err := ValidateArtifactSubject(subject); err != nil {
		return ArtifactSubject{}, err
	}
	return subject, nil
}

// ValidateArtifactSubject checks a subject's shape and self-hash without
// consulting any repository.
func ValidateArtifactSubject(subject ArtifactSubject) error {
	if validateLineageID(subject.LineageID) != nil || !validSHA256(subject.AuthorityRevision) ||
		!validSHA256(subject.TargetIdentity) || !validSHA256(subject.ChangedPathManifestSHA256) ||
		!isSupportedLens(subject.Lens) || subject.SelectedOrder < 0 ||
		(subject.CorrectionTargetIdentity != "" && !validSHA256(subject.CorrectionTargetIdentity)) {
		return errors.New("artifact subject identity is incomplete")
	}
	if subject.Schema != ArtifactSubjectSchema {
		// refusal:by-design world-action: only one subject schema exists; another value is a producer defect fixed in code
		return errors.New("artifact subject schema is unsupported")
	}
	if subject.CandidateDiffSHA256 != "" || !validGitTree(subject.BaseTree) || !validGitTree(subject.CandidateTree) {
		// refusal:by-design world-action: a subject without both frozen trees is a producer defect fixed in code
		return errors.New("artifact subject tree identity is incomplete")
	}
	if !validSHA256(subject.SubjectHash) || subject.SubjectHash != artifactSubjectHash(subject) {
		return errors.New("artifact subject hash does not match its binding")
	}
	return nil
}
