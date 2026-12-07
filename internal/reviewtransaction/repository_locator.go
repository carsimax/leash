package reviewtransaction

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

const (
	ReviewRepositoryContextCapability = "review.opaque_repository_context"
	ReviewRepositoryContextSchema     = "lsh.review-repository-context/v1"

	reviewRepositoryContextHandlePrefix = "rctx1_"
	reviewRepositoryLocatorMaxBytes     = 64 << 10

	reviewRepositoryContextV2Schema          = "lsh.review-repository-context/v2"
	reviewRepositoryContextV2HandlePrefix    = "rctx2_"
	reviewRepositoryContextV2MaxDecodedBytes = 64 << 10
	reviewRepositoryContextV2DigestBytes     = 64
	reviewRepositoryContextV2MaxEncodedBytes = len(reviewRepositoryContextV2HandlePrefix) + reviewRepositoryContextV2DigestBytes
)

// ErrRepositoryIdentityChanged reports that a pinned worktree no longer has
// the filesystem identity it was captured with.
var ErrRepositoryIdentityChanged = errors.New("repository identity changed")

// ErrReviewRepositoryContextV2BindingUnusable is the single refusal of the
// rctx2 path; it never names a path.
var ErrReviewRepositoryContextV2BindingUnusable = errors.New("invalid rctx2 repository context") // refusal:by-design operator-knowledge: only the relaying caller knows which repository and binding the opaque handle was derived for

var errInvalidReviewRepositoryContextV2 = ErrReviewRepositoryContextV2BindingUnusable

// resolveReviewRepositoryContextLoadedHook is a test seam that runs after
// authority is loaded during resolution. Nothing installs or invokes it.
var resolveReviewRepositoryContextLoadedHook = func() {}

// ReviewRepositoryContextBinding is the lineage, target and capture-phase
// revision a repository context handle is bound to.
type ReviewRepositoryContextBinding struct {
	LineageID      string `json:"lineage_id"`
	TargetIdentity string `json:"target_identity"`
	Revision       string `json:"revision"`
}

// RepositoryIdentity names one exact worktree by its canonical paths and
// their digest.
type RepositoryIdentity struct {
	RepositoryRoot string
	GitCommonDir   string
	GitDir         string
	RepositoryRef  string
}

// RepositoryIdentityLease pins a worktree's directories and Git control
// entries so later checks fail closed when any of them is replaced.
type RepositoryIdentityLease struct {
	identity      RepositoryIdentity
	storageKey    string
	root          reviewRepositoryDirectoryIdentity
	commonDir     reviewRepositoryDirectoryIdentity
	gitDir        reviewRepositoryDirectoryIdentity
	gitControl    reviewRepositoryControlIdentity
	commonControl *reviewRepositoryControlIdentity
}

type reviewRepositoryDirectoryIdentity struct {
	path string
	info fs.FileInfo
}

type reviewRepositoryControlIdentity struct {
	path       string
	info       fs.FileInfo
	payload    []byte
	hasPayload bool
}

type reviewRepositoryIdentityRecord struct {
	RepositoryRoot     string `json:"repository_root"`
	GitCommonDir       string `json:"git_common_dir"`
	GitDir             string `json:"git_dir"`
	RepositoryIdentity string `json:"repository_identity"`
}

type reviewTargetedValidationContext struct {
	RequestHash             string `json:"request_hash"`
	CorrectionCandidateTree string `json:"correction_candidate_tree"`
}

// reviewRepositoryContextFile is the archived rctx1 locator record. Nothing
// writes it any more; it is only read.
type reviewRepositoryContextFile struct {
	Schema             string                           `json:"schema"`
	Handle             string                           `json:"handle"`
	LineageID          string                           `json:"lineage_id"`
	TargetIdentity     string                           `json:"target_identity"`
	Revision           string                           `json:"revision"`
	RepositoryIdentity string                           `json:"repository_identity"`
	RepositoryRoot     string                           `json:"repository_root"`
	GitCommonDir       string                           `json:"git_common_dir"`
	GitDir             string                           `json:"git_dir"`
	TargetedValidation *reviewTargetedValidationContext `json:"targeted_validation,omitempty"`
}

// reviewRepositoryContextV2Token is the rctx2 digest preimage. It is never
// stored or transported.
type reviewRepositoryContextV2Token struct {
	Schema               string `json:"schema"`
	RepositoryRoot       string `json:"repository_root"`
	GitCommonDir         string `json:"git_common_dir"`
	GitDir               string `json:"git_dir"`
	RepositoryRef        string `json:"repository_ref"`
	LineageID            string `json:"lineage_id"`
	TargetIdentity       string `json:"target_identity"`
	CapturePhaseRevision string `json:"capture_phase_revision"`
}

// ReviewRepositoryContextV2ResolutionError is an rctx2 refusal that keeps
// its cause reachable while showing only the sentinel text.
type ReviewRepositoryContextV2ResolutionError struct {
	cause error
}

func (err *ReviewRepositoryContextV2ResolutionError) Error() string {
	return ErrReviewRepositoryContextV2BindingUnusable.Error()
}

func (err *ReviewRepositoryContextV2ResolutionError) Unwrap() error {
	return err.cause
}

type reviewRepositoryContextIdentityError struct {
	cause error
}

func (err *reviewRepositoryContextIdentityError) Error() string {
	// refusal:by-design world-action: the archived worktree has to exist again at its recorded place
	return "review repository context identity changed"
}

func (err *reviewRepositoryContextIdentityError) Unwrap() error {
	return err.cause
}

type reviewRepositoryContextTargetedValidationError struct {
	cause error
}

func (err *reviewRepositoryContextTargetedValidationError) Error() string {
	return "review repository context is stale or has no live matching authority"
}

func (err *reviewRepositoryContextTargetedValidationError) Unwrap() error {
	return err.cause
}

// invalidReviewRepositoryContextV2Resolution returns the bare sentinel for a
// nil cause and a typed resolution error otherwise.
func invalidReviewRepositoryContextV2Resolution(cause error) error {
	if cause == nil {
		return ErrReviewRepositoryContextV2BindingUnusable
	}
	return &ReviewRepositoryContextV2ResolutionError{cause: cause}
}

// repositoryIdentityChanged wraps the sentinel; the cause only contributes
// text.
func repositoryIdentityChanged(cause error) error {
	if cause == nil {
		return ErrRepositoryIdentityChanged
	}
	return fmt.Errorf("%w: %v", ErrRepositoryIdentityChanged, cause)
}

// identityHash is the lowercase hex SHA-256 of value.
func identityHash(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

// rcMarshalPreimage encodes a digest preimage with encoding/json defaults.
func rcMarshalPreimage(value any) []byte {
	payload, err := json.Marshal(value)
	if err != nil {
		return nil
	}
	return payload
}

// reviewRepositoryIdentityHash digests the three cleaned paths of identity.
// The record's own RepositoryIdentity field is ignored.
func reviewRepositoryIdentityHash(identity reviewRepositoryIdentityRecord) string {
	payload := rcMarshalPreimage(struct {
		RepositoryRoot string `json:"repository_root"`
		GitCommonDir   string `json:"git_common_dir"`
		GitDir         string `json:"git_dir"`
	}{
		RepositoryRoot: filepath.Clean(identity.RepositoryRoot),
		GitCommonDir:   filepath.Clean(identity.GitCommonDir),
		GitDir:         filepath.Clean(identity.GitDir),
	})
	return "sha256:" + identityHash(string(payload))
}

// reviewRepositoryContextHandle is the historical rctx1 handle formula.
func reviewRepositoryContextHandle(binding ReviewRepositoryContextBinding, identity reviewRepositoryIdentityRecord) string {
	payload := rcMarshalPreimage(struct {
		Schema             string `json:"schema"`
		LineageID          string `json:"lineage_id"`
		TargetIdentity     string `json:"target_identity"`
		Revision           string `json:"revision"`
		RepositoryIdentity string `json:"repository_identity"`
	}{
		Schema:             ReviewRepositoryContextSchema,
		LineageID:          binding.LineageID,
		TargetIdentity:     binding.TargetIdentity,
		Revision:           binding.Revision,
		RepositoryIdentity: identity.RepositoryIdentity,
	})
	return reviewRepositoryContextHandlePrefix + identityHash(string(payload))
}

// rcValidDigestHandle checks prefix, fixed length and a lowercase hex digest.
func rcValidDigestHandle(handle, prefix string) bool {
	if !strings.HasPrefix(handle, prefix) || len(handle) != len(prefix)+reviewRepositoryContextV2DigestBytes {
		return false
	}
	digest := handle[len(prefix):]
	if digest != strings.ToLower(digest) {
		return false
	}
	_, err := hex.DecodeString(digest)
	return err == nil
}

func validReviewRepositoryContextHandle(handle string) bool {
	return rcValidDigestHandle(handle, reviewRepositoryContextHandlePrefix)
}

func validReviewRepositoryContextV2Handle(handle string) bool {
	return rcValidDigestHandle(handle, reviewRepositoryContextV2HandlePrefix)
}

// ValidateReviewRepositoryContextHandle accepts the rctx1 and rctx2 shapes.
func ValidateReviewRepositoryContextHandle(handle string) error {
	if validReviewRepositoryContextHandle(handle) || validReviewRepositoryContextV2Handle(handle) {
		return nil
	}
	return errors.New("invalid review repository context handle")
}

// validateReviewRepositoryContextBinding checks the lineage and both SHA
// identities of a binding.
func validateReviewRepositoryContextBinding(binding ReviewRepositoryContextBinding) error {
	if validateLineageID(binding.LineageID) != nil || !validSHA256(binding.TargetIdentity) || !validSHA256(binding.Revision) {
		return errors.New("invalid review repository context binding")
	}
	return nil
}

// validReviewRepositoryContextV2Path accepts a non-empty, NUL-free, absolute
// and already clean path.
func validReviewRepositoryContextV2Path(path string) bool {
	return path != "" && !strings.ContainsRune(path, 0) && filepath.IsAbs(path) && filepath.Clean(path) == path
}

// canonicalReviewRepositoryContextV2Payload returns the preimage bytes of a
// well-formed token.
func canonicalReviewRepositoryContextV2Payload(token reviewRepositoryContextV2Token) ([]byte, error) {
	if token.Schema != reviewRepositoryContextV2Schema {
		return nil, errInvalidReviewRepositoryContextV2
	}
	for _, path := range []string{token.RepositoryRoot, token.GitCommonDir, token.GitDir} {
		if !validReviewRepositoryContextV2Path(path) {
			return nil, errInvalidReviewRepositoryContextV2
		}
	}
	identity := reviewRepositoryIdentityRecord{RepositoryRoot: token.RepositoryRoot, GitCommonDir: token.GitCommonDir, GitDir: token.GitDir}
	if !validSHA256(token.RepositoryRef) || token.RepositoryRef != reviewRepositoryIdentityHash(identity) {
		return nil, errInvalidReviewRepositoryContextV2
	}
	binding := ReviewRepositoryContextBinding{LineageID: token.LineageID, TargetIdentity: token.TargetIdentity, Revision: token.CapturePhaseRevision}
	if validateReviewRepositoryContextBinding(binding) != nil {
		return nil, errInvalidReviewRepositoryContextV2
	}
	payload := rcMarshalPreimage(token)
	if payload == nil || len(payload) > reviewRepositoryContextV2MaxDecodedBytes {
		return nil, errInvalidReviewRepositoryContextV2
	}
	return payload, nil
}

// encodeReviewRepositoryContextV2Token derives the rctx2 handle of token.
func encodeReviewRepositoryContextV2Token(token reviewRepositoryContextV2Token) (string, error) {
	payload, err := canonicalReviewRepositoryContextV2Payload(token)
	if err != nil {
		return "", errInvalidReviewRepositoryContextV2
	}
	return reviewRepositoryContextV2HandlePrefix + identityHash(string(payload)), nil
}

// rcReviewRepositoryContextV2TokenFor builds the preimage for a live
// identity and a binding.
func rcReviewRepositoryContextV2TokenFor(identity RepositoryIdentity, binding ReviewRepositoryContextBinding) reviewRepositoryContextV2Token {
	return reviewRepositoryContextV2Token{
		Schema:               reviewRepositoryContextV2Schema,
		RepositoryRoot:       identity.RepositoryRoot,
		GitCommonDir:         identity.GitCommonDir,
		GitDir:               identity.GitDir,
		RepositoryRef:        identity.RepositoryRef,
		LineageID:            binding.LineageID,
		TargetIdentity:       binding.TargetIdentity,
		CapturePhaseRevision: binding.Revision,
	}
}

// matchReviewRepositoryContextV2Handle re-derives the handle from the live
// identity and the caller's binding and compares it in constant time.
func matchReviewRepositoryContextV2Handle(identity RepositoryIdentity, handle string, binding ReviewRepositoryContextBinding) error {
	if !validReviewRepositoryContextV2Handle(handle) {
		return errInvalidReviewRepositoryContextV2
	}
	expected, err := encodeReviewRepositoryContextV2Token(rcReviewRepositoryContextV2TokenFor(identity, binding))
	if err != nil {
		return errInvalidReviewRepositoryContextV2
	}
	if subtle.ConstantTimeCompare([]byte(expected), []byte(handle)) != 1 {
		return errInvalidReviewRepositoryContextV2
	}
	return nil
}

// DeriveReviewRepositoryContextHandle derives the opaque rctx2 handle for
// the worktree that contains repo.
func DeriveReviewRepositoryContextHandle(ctx context.Context, repo string, binding ReviewRepositoryContextBinding) (string, error) {
	return deriveReviewRepositoryContextV2Token(ctx, repo, binding)
}

// deriveReviewRepositoryContextV2Token pins the worktree and encodes its
// handle. It reads only; every failure is the bare sentinel.
func deriveReviewRepositoryContextV2Token(ctx context.Context, repo string, binding ReviewRepositoryContextBinding) (string, error) {
	if ctx == nil || ctx.Err() != nil || validateReviewRepositoryContextBinding(binding) != nil {
		return "", errInvalidReviewRepositoryContextV2
	}
	lease, err := OpenRepositoryIdentityLease(ctx, repo)
	if err != nil {
		return "", errInvalidReviewRepositoryContextV2
	}
	if err := lease.Validate(ctx); err != nil {
		return "", errInvalidReviewRepositoryContextV2
	}
	return encodeReviewRepositoryContextV2Token(rcReviewRepositoryContextV2TokenFor(lease.Identity(), binding))
}

// rcResolveReviewRepositoryContextV2 is the shared rctx2 resolution: pin the
// worktree, match the handle, load compact authority, run check on the
// record and re-validate the pin. check returns the final error to report.
func rcResolveReviewRepositoryContextV2(ctx context.Context, repo, handle string, binding ReviewRepositoryContextBinding, check func(root string, record CompactRecord) error) (string, ReviewRepositoryContextBinding, error) {
	if ctx == nil || ctx.Err() != nil || validateReviewRepositoryContextBinding(binding) != nil {
		return "", ReviewRepositoryContextBinding{}, errInvalidReviewRepositoryContextV2
	}
	lease, err := OpenRepositoryIdentityLease(ctx, repo)
	if err != nil {
		return "", ReviewRepositoryContextBinding{}, invalidReviewRepositoryContextV2Resolution(err)
	}
	if err := lease.Validate(ctx); err != nil {
		return "", ReviewRepositoryContextBinding{}, invalidReviewRepositoryContextV2Resolution(err)
	}
	identity := lease.Identity()
	if err := matchReviewRepositoryContextV2Handle(identity, handle, binding); err != nil {
		return "", ReviewRepositoryContextBinding{}, errInvalidReviewRepositoryContextV2
	}
	root := identity.RepositoryRoot
	store, err := CompactAuthoritativeStore(ctx, root, binding.LineageID)
	if err != nil {
		return "", ReviewRepositoryContextBinding{}, invalidReviewRepositoryContextV2Resolution(err)
	}
	record, err := store.LoadContext(ctx)
	if err != nil {
		return "", ReviewRepositoryContextBinding{}, invalidReviewRepositoryContextV2Resolution(err)
	}
	if err := check(root, record); err != nil {
		return "", ReviewRepositoryContextBinding{}, err
	}
	if err := lease.Validate(ctx); err != nil {
		return "", ReviewRepositoryContextBinding{}, invalidReviewRepositoryContextV2Resolution(err)
	}
	return root, binding, nil
}

// resolveReviewRepositoryContextV2Token resolves an rctx2 handle for the
// lifecycle: the live authority must match the binding in its state.
func resolveReviewRepositoryContextV2Token(ctx context.Context, repo, handle string, binding ReviewRepositoryContextBinding) (string, ReviewRepositoryContextBinding, error) {
	return rcResolveReviewRepositoryContextV2(ctx, repo, handle, binding, func(root string, record CompactRecord) error {
		if err := validateReviewRepositoryContextRecord(ctx, root, binding, record); err != nil {
			return invalidReviewRepositoryContextV2Resolution(err)
		}
		return nil
	})
}

// resolveReviewRepositoryContextV2TokenForCorrectedInspection resolves an
// rctx2 handle only while a forecast correction is still open.
func resolveReviewRepositoryContextV2TokenForCorrectedInspection(ctx context.Context, repo, handle string, binding ReviewRepositoryContextBinding) (string, ReviewRepositoryContextBinding, error) {
	return rcResolveReviewRepositoryContextV2(ctx, repo, handle, binding, func(_ string, record CompactRecord) error {
		if !correctedInspectionAuthorityOpen(binding, record) {
			return errInvalidReviewRepositoryContextV2
		}
		return nil
	})
}

// correctedInspectionAuthorityOpen reports whether record is the binding's
// correction with a forecast and no consumed attempt.
func correctedInspectionAuthorityOpen(binding ReviewRepositoryContextBinding, record CompactRecord) bool {
	state := record.State
	return state.LineageID == binding.LineageID &&
		state.CapturePhaseRevision == binding.Revision &&
		state.State == StateCorrectionRequired &&
		state.ProposedCorrectionLines != nil &&
		!state.CorrectionAttemptConsumed()
}

// resolveReviewRepositoryContext dispatches on the handle prefix; only rctx2
// handles can resolve.
func resolveReviewRepositoryContext(ctx context.Context, repo, handle string, binding ReviewRepositoryContextBinding) (string, ReviewRepositoryContextBinding, error) {
	if strings.HasPrefix(handle, reviewRepositoryContextV2HandlePrefix) {
		return resolveReviewRepositoryContextV2Token(ctx, repo, handle, binding)
	}
	return "", ReviewRepositoryContextBinding{}, errInvalidReviewRepositoryContextV2
}

// ResolveReviewRepositoryContextBinding resolves a handle to its worktree
// root and binding.
func ResolveReviewRepositoryContextBinding(ctx context.Context, repo, handle string, binding ReviewRepositoryContextBinding) (string, ReviewRepositoryContextBinding, error) {
	return resolveReviewRepositoryContext(ctx, repo, handle, binding)
}

// ResolveReviewRepositoryContext resolves a handle to its worktree root.
func ResolveReviewRepositoryContext(ctx context.Context, repo, handle string, binding ReviewRepositoryContextBinding) (string, error) {
	if err := validateReviewRepositoryContextBinding(binding); err != nil {
		if strings.HasPrefix(handle, reviewRepositoryContextV2HandlePrefix) {
			return "", errInvalidReviewRepositoryContextV2
		}
		return "", err
	}
	root, resolved, err := resolveReviewRepositoryContext(ctx, repo, handle, binding)
	if err != nil {
		return "", err
	}
	if resolved != binding {
		return "", errors.New("review repository context binding is invalid") // refusal:by-design operator-knowledge: the caller alone holds the binding it asked to resolve
	}
	return root, nil
}

// resolveTargetedValidationReviewRepositoryContext resolves an rctx2 handle
// and binds it to the live targeted validation request of a correction.
func resolveTargetedValidationReviewRepositoryContext(ctx context.Context, repo, handle string, requested ReviewRepositoryContextBinding) (string, ReviewRepositoryContextBinding, reviewTargetedValidationContext, error) {
	root, binding, err := resolveReviewRepositoryContext(ctx, repo, handle, requested)
	if err != nil {
		return "", ReviewRepositoryContextBinding{}, reviewTargetedValidationContext{}, err
	}
	store, err := CompactAuthoritativeStore(ctx, root, binding.LineageID)
	if err != nil {
		return "", ReviewRepositoryContextBinding{}, reviewTargetedValidationContext{}, errInvalidReviewRepositoryContextV2
	}
	record, err := store.LoadContext(ctx)
	if err != nil {
		return "", ReviewRepositoryContextBinding{}, reviewTargetedValidationContext{}, errInvalidReviewRepositoryContextV2
	}
	request, err := BuildTargetedValidationRequest(ctx, root, record.State, binding.Revision)
	if err != nil || request.CorrectionTargetIdentity != binding.TargetIdentity {
		return "", ReviewRepositoryContextBinding{}, reviewTargetedValidationContext{}, errInvalidReviewRepositoryContextV2
	}
	return root, binding, reviewTargetedValidationContext{RequestHash: request.RequestHash, CorrectionCandidateTree: request.CorrectionCandidateTree}, nil
}

// validateReviewRepositoryContextRecord checks that the live compact record
// still carries the binding's lineage, revision and target for its state.
func validateReviewRepositoryContextRecord(ctx context.Context, repo string, binding ReviewRepositoryContextBinding, record CompactRecord) error {
	state := record.State
	if state.LineageID != binding.LineageID || state.CapturePhaseRevision != binding.Revision {
		return errors.New("review repository context is stale or has no live matching authority")
	}
	target := ""
	switch {
	case state.State == StateReviewing:
		target = state.InitialSnapshot.Identity
	case state.State == StateValidating:
		target = state.CurrentSnapshot.Identity
	case state.State == StateCorrectionRequired && state.ProposedCorrectionLines == nil:
		target = state.CurrentSnapshot.Identity
	case state.State == StateCorrectionRequired:
		request, err := BuildTargetedValidationRequest(ctx, repo, state, state.CapturePhaseRevision)
		if err != nil {
			return &reviewRepositoryContextTargetedValidationError{cause: err}
		}
		target = request.CorrectionTargetIdentity
	default:
		return errors.New("review repository context is stale or has no live matching authority")
	}
	if target != binding.TargetIdentity {
		return errors.New("review repository context is stale or has no live matching authority")
	}
	return nil
}

// ResolveHistoricalReviewRepositoryContextBinding reads an archived rctx1
// locator without writing anything.
func ResolveHistoricalReviewRepositoryContextBinding(ctx context.Context, handle string) (string, ReviewRepositoryContextBinding, error) {
	if !validReviewRepositoryContextHandle(handle) {
		return "", ReviewRepositoryContextBinding{}, errInvalidReviewRepositoryContextV2
	}
	return resolveOpaqueReviewRepositoryContext(ctx, handle)
}

// resolveOpaqueReviewRepositoryContext returns the live root and the stored
// binding of an archived locator.
func resolveOpaqueReviewRepositoryContext(ctx context.Context, handle string) (string, ReviewRepositoryContextBinding, error) {
	root, record, err := resolveOpaqueReviewRepositoryContextRecord(ctx, handle)
	if err != nil {
		return "", ReviewRepositoryContextBinding{}, err
	}
	return root, ReviewRepositoryContextBinding{LineageID: record.LineageID, TargetIdentity: record.TargetIdentity, Revision: record.Revision}, nil
}

func resolveOpaqueReviewRepositoryContextRecord(ctx context.Context, handle string) (string, reviewRepositoryContextFile, error) {
	if err := ctx.Err(); err != nil {
		return "", reviewRepositoryContextFile{}, err
	}
	if err := ValidateReviewRepositoryContextHandle(handle); err != nil {
		return "", reviewRepositoryContextFile{}, err
	}
	path, err := reviewRepositoryContextPath(handle)
	if err != nil {
		return "", reviewRepositoryContextFile{}, err
	}
	home, err := reviewRepositoryContextHome()
	if err != nil {
		return "", reviewRepositoryContextFile{}, err
	}
	storageRoot, err := ensureReviewRepositoryContextStorageRoot(home)
	if err != nil {
		return "", reviewRepositoryContextFile{}, err
	}
	if err := validatePrivateLocatorDirectory(storageRoot, filepath.Dir(path)); err != nil {
		return "", reviewRepositoryContextFile{}, err
	}
	payload, err := readReviewRepositoryContext(path)
	if err != nil {
		return "", reviewRepositoryContextFile{}, err
	}
	record, err := decodeReviewRepositoryContext(payload)
	if err != nil {
		return "", reviewRepositoryContextFile{}, err
	}
	if record.Handle != handle {
		return "", reviewRepositoryContextFile{}, errors.New("review repository context binding is invalid") // refusal:by-design world-action: the archived locator would have to be restored to its original bytes
	}
	stored := reviewRepositoryIdentityRecord{
		RepositoryRoot:     record.RepositoryRoot,
		GitCommonDir:       record.GitCommonDir,
		GitDir:             record.GitDir,
		RepositoryIdentity: record.RepositoryIdentity,
	}
	binding := ReviewRepositoryContextBinding{LineageID: record.LineageID, TargetIdentity: record.TargetIdentity, Revision: record.Revision}
	if reviewRepositoryIdentityHash(stored) != record.RepositoryIdentity || reviewRepositoryContextHandle(binding, stored) != handle {
		return "", reviewRepositoryContextFile{}, errors.New("review repository context identity is invalid") // refusal:by-design world-action: the archived locator would have to be restored to its original bytes
	}
	live, err := reviewRepositoryIdentity(ctx, record.RepositoryRoot)
	if err != nil {
		return "", reviewRepositoryContextFile{}, &reviewRepositoryContextIdentityError{cause: err}
	}
	if !sameLocatorDirectory(record.RepositoryRoot, live.RepositoryRoot) ||
		!sameLocatorDirectory(record.GitCommonDir, live.GitCommonDir) ||
		!sameLocatorDirectory(record.GitDir, live.GitDir) ||
		live.RepositoryIdentity != record.RepositoryIdentity {
		return "", reviewRepositoryContextFile{}, errors.New("review repository context identity changed") // refusal:by-design world-action: the archived worktree has to exist again at its recorded place
	}
	return live.RepositoryRoot, record, nil
}

// reviewRepositoryContextPath names the archived locator file of an rctx1
// handle under the canonical home directory.
func reviewRepositoryContextPath(handle string) (string, error) {
	if !validReviewRepositoryContextHandle(handle) {
		return "", errors.New("invalid historical review repository context handle") // refusal:by-design operator-knowledge: only the operator knows which archived handle was meant
	}
	home, err := reviewRepositoryContextHome()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".lsh", "review-contexts", "v1", handle+".json"), nil
}

// reviewRepositoryContextHome is the canonical user home directory.
func reviewRepositoryContextHome() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return canonicalLocatorDirectory(home)
}

// ensureReviewRepositoryContextStorageRoot checks that <home>/.lsh is a real
// directory inside home and returns its path. It creates nothing.
func ensureReviewRepositoryContextStorageRoot(home string) (string, error) {
	root := filepath.Join(home, ".lsh")
	if !locatorPathWithin(home, root) {
		return "", errors.New("review repository context storage root escapes HOME")
	}
	info, err := os.Lstat(root)
	if err != nil || info.Mode()&fs.ModeSymlink != 0 || !info.IsDir() {
		return "", errors.New("review repository context storage root is unavailable") // refusal:by-design world-action: the archived locator store has to be restored on disk
	}
	return root, nil
}

// validatePrivateLocatorDirectory requires every directory from below base
// down to dir to be a real directory without group or other permissions.
// The mode of base itself is not checked.
func validatePrivateLocatorDirectory(base, dir string) error {
	base, err := filepath.Abs(base)
	if err != nil {
		return err
	}
	dir, err = filepath.Abs(dir)
	if err != nil {
		return err
	}
	if !locatorPathWithin(base, dir) {
		return errors.New("review repository context directory escapes its private root")
	}
	info, err := os.Lstat(base)
	if err != nil || info.Mode()&fs.ModeSymlink != 0 || !info.IsDir() {
		return errors.New("review repository context private root is unsafe")
	}
	if dir == base {
		return nil
	}
	relative, err := filepath.Rel(base, dir)
	if err != nil {
		return errors.New("review repository context directory escapes its private root")
	}
	current := base
	for _, component := range strings.Split(relative, string(filepath.Separator)) {
		if component == "" || component == "." || component == ".." {
			return errors.New("review repository context directory is invalid")
		}
		current = filepath.Join(current, component)
		info, err := os.Lstat(current)
		if err != nil || info.Mode()&fs.ModeSymlink != 0 || !info.IsDir() || !privateLocatorDirectoryModeSafe(info.Mode()) {
			return errors.New("review repository context directory is unsafe")
		}
	}
	return nil
}

func privateLocatorDirectoryModeSafe(mode fs.FileMode) bool {
	return mode.Perm()&0o077 == 0
}

func privateLocatorFileModeSafe(mode fs.FileMode) bool {
	return mode.Perm() == 0o600
}

// locatorPathWithin reports whether candidate is base or below it.
func locatorPathWithin(base, candidate string) bool {
	relative, err := filepath.Rel(filepath.Clean(base), filepath.Clean(candidate))
	if err != nil {
		return false
	}
	return relative != ".." &&
		!strings.HasPrefix(relative, ".."+string(filepath.Separator)) &&
		!filepath.IsAbs(relative)
}

// locatorPathStrictlyWithin reports whether candidate is below base.
func locatorPathStrictlyWithin(base, candidate string) bool {
	if !locatorPathWithin(base, candidate) {
		return false
	}
	relative, err := filepath.Rel(filepath.Clean(base), filepath.Clean(candidate))
	return err == nil && relative != "."
}

// sameLocatorDirectory reports whether both paths are the same directory.
func sameLocatorDirectory(left, right string) bool {
	leftInfo, err := os.Stat(left)
	if err != nil || !leftInfo.IsDir() {
		return false
	}
	rightInfo, err := os.Stat(right)
	if err != nil || !rightInfo.IsDir() {
		return false
	}
	return os.SameFile(leftInfo, rightInfo)
}

// readReviewRepositoryContext reads one private, bounded locator file and
// checks that it decodes.
func readReviewRepositoryContext(path string) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if info.Mode()&fs.ModeSymlink != 0 || !info.Mode().IsRegular() || !privateLocatorFileModeSafe(info.Mode()) {
		return nil, errors.New("review repository context is not a private regular file")
	}
	file, err := openReviewRepositoryContext(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()
	opened, err := file.Stat()
	if err != nil || !opened.Mode().IsRegular() || !privateLocatorFileModeSafe(opened.Mode()) || !os.SameFile(info, opened) {
		return nil, errors.New("review repository context changed while opening")
	}
	payload, err := io.ReadAll(io.LimitReader(file, reviewRepositoryLocatorMaxBytes+1))
	if err != nil || len(payload) > reviewRepositoryLocatorMaxBytes {
		return nil, errors.New("review repository context is oversized")
	}
	if _, err := decodeReviewRepositoryContext(payload); err != nil {
		return nil, err
	}
	return payload, nil
}

// decodeReviewRepositoryContext decodes exactly one locator record and
// checks its fields. A shape violation is fs.ErrInvalid.
func decodeReviewRepositoryContext(payload []byte) (reviewRepositoryContextFile, error) {
	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.DisallowUnknownFields()
	var record reviewRepositoryContextFile
	if err := decoder.Decode(&record); err != nil {
		return reviewRepositoryContextFile{}, err
	}
	var trailing json.RawMessage
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		return reviewRepositoryContextFile{}, fs.ErrInvalid
	}
	binding := ReviewRepositoryContextBinding{LineageID: record.LineageID, TargetIdentity: record.TargetIdentity, Revision: record.Revision}
	if record.Schema != ReviewRepositoryContextSchema ||
		!validReviewRepositoryContextHandle(record.Handle) ||
		validateReviewRepositoryContextBinding(binding) != nil ||
		!validSHA256(record.RepositoryIdentity) ||
		!filepath.IsAbs(record.RepositoryRoot) ||
		!filepath.IsAbs(record.GitCommonDir) ||
		!filepath.IsAbs(record.GitDir) {
		return reviewRepositoryContextFile{}, fs.ErrInvalid
	}
	if targeted := record.TargetedValidation; targeted != nil &&
		(!validSHA256(targeted.RequestHash) || !validGitTree(targeted.CorrectionCandidateTree)) {
		return reviewRepositoryContextFile{}, fs.ErrInvalid
	}
	return record, nil
}

// canonicalLocatorDirectory trims, absolutizes and resolves path, which must
// name a directory.
func canonicalLocatorDirectory(path string) (string, error) {
	absolute, err := filepath.Abs(strings.TrimSpace(path))
	if err != nil {
		return "", err
	}
	resolved, err := filepath.EvalSymlinks(absolute)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(resolved)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", errors.New("review repository identity path is not a directory")
	}
	return filepath.Clean(resolved), nil
}

// captureReviewRepositoryDirectory records the canonical path of a directory
// with its file identity.
func captureReviewRepositoryDirectory(path string) (reviewRepositoryDirectoryIdentity, error) {
	canonical, err := canonicalLocatorDirectory(path)
	if err != nil {
		return reviewRepositoryDirectoryIdentity{}, err
	}
	info, err := os.Stat(canonical)
	if err != nil {
		return reviewRepositoryDirectoryIdentity{}, err
	}
	if !info.IsDir() {
		return reviewRepositoryDirectoryIdentity{}, errors.New("review repository identity path is not a directory")
	}
	return reviewRepositoryDirectoryIdentity{path: canonical, info: info}, nil
}

// resolveReviewRepositoryDirectory asks Git for one directory and captures it.
func resolveReviewRepositoryDirectory(ctx context.Context, root, selector string) (reviewRepositoryDirectoryIdentity, error) {
	path, err := resolveGitDirectory(ctx, root, selector)
	if err != nil {
		return reviewRepositoryDirectoryIdentity{}, err
	}
	return captureReviewRepositoryDirectory(path)
}

// resolveReviewRepositoryDirectories captures the top level, the common
// directory and the Git directory of root from one Git query.
func resolveReviewRepositoryDirectories(ctx context.Context, root string) ([]reviewRepositoryDirectoryIdentity, error) {
	output, err := runGit(ctx, root, nil, nil, "rev-parse", "--show-toplevel", "--git-common-dir", "--git-dir")
	if err != nil {
		return nil, bareRepositoryFailure(ctx, root, err)
	}
	records := strings.Split(strings.TrimSuffix(string(output), "\n"), "\n")
	if len(records) != 3 {
		return nil, errors.New("Git repository selection must return exactly three path records")
	}
	directories := make([]reviewRepositoryDirectoryIdentity, 0, len(records))
	for _, record := range records {
		path, err := canonicalGitDirectory(root, []byte(strings.TrimSuffix(record, "\r")))
		if err != nil {
			return nil, err
		}
		directory, err := captureReviewRepositoryDirectory(path)
		if err != nil {
			return nil, err
		}
		directories = append(directories, directory)
	}
	return directories, nil
}

// captureReviewRepositoryControl records a Git control entry (.git or
// commondir) with its type, identity and, for non-directories, its payload.
func captureReviewRepositoryControl(path string, allowDirectory, allowSymlink bool) (reviewRepositoryControlIdentity, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return reviewRepositoryControlIdentity{}, err
	}
	mode := info.Mode()
	supported := mode.IsRegular() ||
		(mode.IsDir() && allowDirectory) ||
		(mode&fs.ModeSymlink != 0 && allowSymlink)
	if !supported {
		return reviewRepositoryControlIdentity{}, errors.New("repository Git control entry has an unsupported type")
	}
	control := reviewRepositoryControlIdentity{path: filepath.Clean(path), info: info}
	if !mode.IsDir() {
		payload, err := readReviewRepositoryControlPayload(control.path, info)
		if err != nil {
			return reviewRepositoryControlIdentity{}, err
		}
		control.payload = payload
		control.hasPayload = true
	}
	if err := validateReviewRepositoryControl(control); err != nil {
		return reviewRepositoryControlIdentity{}, err
	}
	return control, nil
}

// readReviewRepositoryControlPayload reads a symlink target or a bounded
// regular file, refusing an entry that changes while it is read.
func readReviewRepositoryControlPayload(path string, info fs.FileInfo) ([]byte, error) {
	if info.Mode()&fs.ModeSymlink != 0 {
		target, err := os.Readlink(path)
		if err != nil || len(target) > reviewRepositoryLocatorMaxBytes {
			return nil, errors.New("repository Git control link is invalid")
		}
		after, err := os.Lstat(path)
		if err != nil || !os.SameFile(info, after) {
			return nil, errors.New("repository Git control link changed while reading")
		}
		return []byte(target), nil
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("repository Git control entry has no bounded payload")
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	opened, err := file.Stat()
	if err != nil || !opened.Mode().IsRegular() || !os.SameFile(info, opened) {
		_ = file.Close()
		return nil, errors.New("repository Git control file changed while opening")
	}
	payload, readErr := io.ReadAll(io.LimitReader(file, reviewRepositoryLocatorMaxBytes+1))
	closeErr := file.Close()
	if readErr != nil || closeErr != nil || len(payload) > reviewRepositoryLocatorMaxBytes {
		return nil, errors.New("repository Git control file is unreadable or oversized")
	}
	after, err := os.Lstat(path)
	if err != nil || !os.SameFile(info, after) {
		return nil, errors.New("repository Git control file changed while reading")
	}
	return payload, nil
}

// validateReviewRepositoryControl re-checks a captured control entry's type,
// identity and payload.
func validateReviewRepositoryControl(control reviewRepositoryControlIdentity) error {
	info, err := os.Lstat(control.path)
	if err != nil || control.info == nil || info.Mode().Type() != control.info.Mode().Type() || !os.SameFile(control.info, info) {
		return errors.New("repository Git control entry identity changed")
	}
	if control.hasPayload {
		payload, err := readReviewRepositoryControlPayload(control.path, info)
		if err != nil || !bytes.Equal(payload, control.payload) {
			return errors.New("repository Git control entry payload changed")
		}
	}
	return nil
}

// captureReviewGitCommonDirectoryControl captures <gitDir>/commondir of a
// linked worktree and checks that it names the common directory. It returns
// nil when the Git directory is the common directory.
func captureReviewGitCommonDirectoryControl(gitDir, commonDir reviewRepositoryDirectoryIdentity) (*reviewRepositoryControlIdentity, error) {
	if os.SameFile(gitDir.info, commonDir.info) {
		return nil, nil
	}
	control, err := captureReviewRepositoryControl(filepath.Join(gitDir.path, "commondir"), false, false)
	if err != nil {
		return nil, errors.New("Git common directory relationship is invalid")
	}
	value := strings.TrimSuffix(string(control.payload), "\n")
	value = strings.TrimSuffix(value, "\r")
	if value == "" || strings.ContainsAny(value, "\x00\r\n") || strings.TrimSpace(value) == "" || strings.HasPrefix(value, "--") {
		return nil, errors.New("Git common directory relationship is invalid")
	}
	if !filepath.IsAbs(value) {
		value = filepath.Join(gitDir.path, value)
	}
	target, err := captureReviewRepositoryDirectory(value)
	if err != nil || !os.SameFile(target.info, commonDir.info) {
		return nil, errors.New("Git common directory relationship is invalid")
	}
	return &control, nil
}

// OpenRepositoryIdentityLease pins the worktree that contains repo. It only
// reads.
func OpenRepositoryIdentityLease(ctx context.Context, repo string) (*RepositoryIdentityLease, error) {
	defer StartStatusPhase(ctx, StatusPhaseRepositoryIdentityResolution)()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	root, err := (SnapshotBuilder{Repo: repo}).ResolveRepositoryRoot(ctx)
	if err != nil {
		return nil, err
	}
	return openRepositoryIdentityLeaseAtRoot(ctx, root)
}

// openRepositoryIdentityLeaseAtRoot pins the worktree whose root is root.
func openRepositoryIdentityLeaseAtRoot(ctx context.Context, root string) (*RepositoryIdentityLease, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	rootDirectory, err := captureReviewRepositoryDirectory(root)
	if err != nil {
		return nil, err
	}
	gitControl, err := captureReviewRepositoryControl(filepath.Join(rootDirectory.path, ".git"), true, true)
	if err != nil {
		return nil, err
	}
	directories, err := resolveReviewRepositoryDirectories(ctx, rootDirectory.path)
	if err != nil {
		return nil, err
	}
	topLevel, commonDir, gitDir := directories[0], directories[1], directories[2]
	if !os.SameFile(topLevel.info, rootDirectory.info) {
		return nil, errors.New("repository root identity changed")
	}
	commonControl, err := captureReviewGitCommonDirectoryControl(gitDir, commonDir)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	for _, directory := range []reviewRepositoryDirectoryIdentity{rootDirectory, topLevel, commonDir, gitDir} {
		info, err := os.Stat(directory.path)
		if err != nil || !info.IsDir() || !os.SameFile(directory.info, info) {
			return nil, errors.New("repository directory identity changed during resolution")
		}
	}
	if err := validateReviewRepositoryControl(gitControl); err != nil {
		return nil, errors.New("repository Git control entry changed during resolution")
	}
	if commonControl != nil {
		if err := validateReviewRepositoryControl(*commonControl); err != nil {
			return nil, errors.New("repository common-directory control entry changed during resolution")
		}
	}
	identity := RepositoryIdentity{
		RepositoryRoot: rootDirectory.path,
		GitCommonDir:   commonDir.path,
		GitDir:         gitDir.path,
	}
	identity.RepositoryRef = reviewRepositoryIdentityHash(reviewRepositoryIdentityRecord{
		RepositoryRoot: identity.RepositoryRoot,
		GitCommonDir:   identity.GitCommonDir,
		GitDir:         identity.GitDir,
	})
	return &RepositoryIdentityLease{
		identity:      identity,
		storageKey:    strings.TrimPrefix(identity.RepositoryRef, "sha256:"),
		root:          rootDirectory,
		commonDir:     commonDir,
		gitDir:        gitDir,
		gitControl:    gitControl,
		commonControl: commonControl,
	}, nil
}

// Identity returns the pinned identity; a nil lease has none.
func (lease *RepositoryIdentityLease) Identity() RepositoryIdentity {
	if lease == nil {
		return RepositoryIdentity{}
	}
	return lease.identity
}

// StorageKey returns the hex digest of the repository reference.
func (lease *RepositoryIdentityLease) StorageKey() string {
	if lease == nil {
		return ""
	}
	return lease.storageKey
}

// Validate fails closed when any pinned directory or control entry was
// replaced, or when the worktree no longer resolves to the same identity.
// It only reads, so concurrent calls are safe.
func (lease *RepositoryIdentityLease) Validate(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if lease == nil || !validRepositoryIdentityLease(lease) {
		return errors.New("repository identity lease is not initialized")
	}
	if err := lease.validateCapturedIdentity(); err != nil {
		return repositoryIdentityChanged(err)
	}
	reopened, err := openRepositoryIdentityLeaseAtRoot(ctx, lease.identity.RepositoryRoot)
	if err != nil {
		if ctx.Err() != nil {
			return err
		}
		return repositoryIdentityChanged(err)
	}
	if reopened.identity != lease.identity || reopened.storageKey != lease.storageKey {
		return repositoryIdentityChanged(errors.New("canonical repository reference changed"))
	}
	if err := lease.validateCapturedIdentity(); err != nil {
		return repositoryIdentityChanged(err)
	}
	return nil
}

// validRepositoryIdentityLease checks that the lease is well formed.
func validRepositoryIdentityLease(lease *RepositoryIdentityLease) bool {
	identity := lease.identity
	if !filepath.IsAbs(identity.RepositoryRoot) || !filepath.IsAbs(identity.GitCommonDir) || !filepath.IsAbs(identity.GitDir) {
		return false
	}
	if !validSHA256(identity.RepositoryRef) || len(lease.storageKey) != 64 || lease.storageKey != strings.ToLower(lease.storageKey) {
		return false
	}
	if _, err := hex.DecodeString(lease.storageKey); err != nil {
		return false
	}
	return identity.RepositoryRef == "sha256:"+lease.storageKey
}

// validateCapturedIdentity re-checks the pinned directories and controls.
func (lease *RepositoryIdentityLease) validateCapturedIdentity() error {
	for _, directory := range []reviewRepositoryDirectoryIdentity{lease.root, lease.commonDir, lease.gitDir} {
		info, err := os.Stat(directory.path)
		if err != nil || !info.IsDir() || !os.SameFile(directory.info, info) {
			return errors.New("repository directory identity changed")
		}
	}
	if err := validateReviewRepositoryControl(lease.gitControl); err != nil {
		return err
	}
	if lease.commonControl != nil {
		if err := validateReviewRepositoryControl(*lease.commonControl); err != nil {
			return err
		}
	}
	return nil
}

// reviewRepositoryIdentity returns the identity record of the worktree that
// contains repo.
func reviewRepositoryIdentity(ctx context.Context, repo string) (reviewRepositoryIdentityRecord, error) {
	lease, err := OpenRepositoryIdentityLease(ctx, repo)
	if err != nil {
		return reviewRepositoryIdentityRecord{}, err
	}
	return reviewRepositoryIdentityRecordFromLease(lease), nil
}

// reviewRepositoryIdentityAtRoot returns the identity record of the worktree
// rooted at root.
func reviewRepositoryIdentityAtRoot(ctx context.Context, root string) (reviewRepositoryIdentityRecord, error) {
	lease, err := openRepositoryIdentityLeaseAtRoot(ctx, root)
	if err != nil {
		return reviewRepositoryIdentityRecord{}, err
	}
	return reviewRepositoryIdentityRecordFromLease(lease), nil
}

// reviewRepositoryIdentityRecordFromLease copies the lease identity into a
// record.
func reviewRepositoryIdentityRecordFromLease(lease *RepositoryIdentityLease) reviewRepositoryIdentityRecord {
	identity := lease.Identity()
	return reviewRepositoryIdentityRecord{
		RepositoryRoot:     identity.RepositoryRoot,
		GitCommonDir:       identity.GitCommonDir,
		GitDir:             identity.GitDir,
		RepositoryIdentity: identity.RepositoryRef,
	}
}
