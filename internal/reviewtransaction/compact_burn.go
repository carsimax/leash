package reviewtransaction

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

const compactApprovedAcknowledgementTokenBytes = 32

// compactAcknowledgementRandomReader is the entropy source of approved
// acknowledgement tokens; tests replace it.
var compactAcknowledgementRandomReader io.Reader = rand.Reader

var ErrApprovedAcknowledgementAuthorityAbsent = errors.New("approved acknowledgement names no live compact authority; it was already acknowledged and burned, and no further lifecycle operation applies to it") // refusal:by-design operator-knowledge: only the operator knows which acknowledgement it already delivered

// ApprovedCompactAcknowledgement is what a caller must present to burn an
// approved authority. ExpectedRevision is the record revision.
type ApprovedCompactAcknowledgement struct {
	LineageID        string
	TargetIdentity   string
	ExpectedRevision string
	Token            string
	TraceOutcome     *CompactTraceOutcome
}

// ReviewAuthorityBurnStateError refuses a burn of an authority that is not in
// the state a burn requires.
type ReviewAuthorityBurnStateError struct {
	LineageID string
	Version   string
	State     string
	Required  string
}

func (err *ReviewAuthorityBurnStateError) Error() string {
	return fmt.Sprintf("review authority burn refused for %s lineage %q: state %q is not %q", err.Version, err.LineageID, err.State, err.Required)
}

// ReviewAuthorityBurnIncompleteError reports owned paths a burn could not
// remove.
type ReviewAuthorityBurnIncompleteError struct {
	LineageID string
	Residue   []string
	Cause     error
}

func (err *ReviewAuthorityBurnIncompleteError) Error() string {
	return fmt.Sprintf("review authority burn for lineage %q is incomplete: owned residue remains at %s: %v", err.LineageID, strings.Join(err.Residue, ", "), err.Cause)
}

func (err *ReviewAuthorityBurnIncompleteError) Unwrap() error { return err.Cause }

// validCompactAcknowledgementToken accepts exactly 64 lowercase hex digits.
func validCompactAcknowledgementToken(token string) bool {
	if len(token) != 2*compactApprovedAcknowledgementTokenBytes {
		return false
	}
	decoded, err := hex.DecodeString(token)
	return err == nil && len(decoded) == compactApprovedAcknowledgementTokenBytes && hex.EncodeToString(decoded) == token
}

func newCompactApprovedAcknowledgementToken() (string, error) {
	buffer := make([]byte, compactApprovedAcknowledgementTokenBytes)
	if _, err := io.ReadFull(compactAcknowledgementRandomReader, buffer); err != nil {
		return "", fmt.Errorf("read approved acknowledgement randomness: %w", err)
	}
	return hex.EncodeToString(buffer), nil
}

func approvedCompactAcknowledgementForRecord(record CompactRecord) ApprovedCompactAcknowledgement {
	return ApprovedCompactAcknowledgement{
		LineageID:        record.State.LineageID,
		TargetIdentity:   record.State.CurrentSnapshot.Identity,
		ExpectedRevision: record.Revision,
		Token:            record.State.ApprovedAckToken,
	}
}

// PendingApprovedCompactAcknowledgement projects the acknowledgement an
// approved record still waits for. It performs no I/O.
func PendingApprovedCompactAcknowledgement(record CompactRecord) (ApprovedCompactAcknowledgement, bool) {
	if record.State.State != StateApproved || !validCompactAcknowledgementToken(record.State.ApprovedAckToken) {
		return ApprovedCompactAcknowledgement{}, false
	}
	return approvedCompactAcknowledgementForRecord(record), true
}

// CommitApprovedCompactAcknowledgement mints a fresh token, stores it in the
// approved successor and commits it with a compare-and-swap on the record
// revision.
func CommitApprovedCompactAcknowledgement(ctx context.Context, store CompactStore, expectedRevision, operation string, next CompactState) (ApprovedCompactAcknowledgement, error) {
	if next.State != StateApproved || next.ApprovedAckToken != "" {
		return ApprovedCompactAcknowledgement{}, errors.New("approved acknowledgement commit requires a tokenless approved successor") // refusal:by-design world-action: the caller must build an approved successor without a token; the exit is a code change
	}
	token, err := newCompactApprovedAcknowledgementToken()
	if err != nil {
		return ApprovedCompactAcknowledgement{}, err
	}
	next.ApprovedAckToken = token
	var outcome *CompactTraceOutcome
	if store.TracePath != "" {
		outcome = &CompactTraceOutcome{}
		store.TraceOutcome = outcome
	}
	revision, err := store.ReplaceContext(ctx, expectedRevision, operation, next)
	if err != nil {
		return ApprovedCompactAcknowledgement{}, err
	}
	return ApprovedCompactAcknowledgement{
		LineageID:        next.LineageID,
		TargetIdentity:   next.CurrentSnapshot.Identity,
		ExpectedRevision: revision,
		Token:            token,
		TraceOutcome:     outcome,
	}, nil
}

// AcknowledgeApprovedCompactAuthority verifies the acknowledgement against the
// live approved authority, publishes the terminal consumption fact and burns
// the authority.
func AcknowledgeApprovedCompactAuthority(ctx context.Context, repo, lineageID, targetIdentity, expectedRevision, token string) error {
	if err := validateLineageID(lineageID); err != nil {
		return err
	}
	if !validSHA256(targetIdentity) || !validSHA256(expectedRevision) {
		return errors.New("approved acknowledgement requires canonical target and live compact revision") // refusal:by-design operator-knowledge: only the operator holds the acknowledgement values it was given
	}
	if !validCompactAcknowledgementToken(token) {
		return errors.New("approved acknowledgement token is malformed") // refusal:by-design operator-knowledge: only the operator holds the token it was given
	}
	base, root, err := reviewAuthorityRoot(ctx, repo)
	if err != nil {
		return err
	}
	lockCtx, cancel := context.WithTimeout(ctx, storeResetLockTimeout)
	defer cancel()
	lease, err := storeResetAcquireLease(lockCtx, repo)
	if err != nil {
		return fmt.Errorf("acquire review maintenance lease: %w", err)
	}
	defer func() {
		if lease != nil {
			_ = lease.Release()
		}
	}()
	if err := ensureNoPreparedCompactBatchReconciliation(base); err != nil {
		return err
	}
	versionLock, err := acquireLocalStoreLock(filepath.Join(base, "v2", "LOCK"))
	if err != nil {
		return fmt.Errorf("acquire compact authority version lock: %w", err)
	}
	defer func() { _ = versionLock.release() }()

	store := CompactStore{Dir: filepath.Join(base, "v2", lineageID), lineageID: lineageID}
	record, err := store.loadCompactRecordLocked()
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			if _, statErr := os.Lstat(store.StatePath()); errors.Is(statErr, fs.ErrNotExist) {
				return ErrApprovedAcknowledgementAuthorityAbsent
			}
		}
		return fmt.Errorf("load compact authority: %w", err)
	}
	if record.Revision != expectedRevision {
		return &CompactRevisionConflictError{LineageID: lineageID, Expected: expectedRevision, Current: record.Revision}
	}
	if record.State.State != StateApproved {
		return &ReviewAuthorityBurnStateError{LineageID: lineageID, Version: "v2", State: string(record.State.State), Required: string(StateApproved)}
	}
	if record.State.CurrentSnapshot.Identity != targetIdentity {
		return errors.New("approved acknowledgement target does not match active compact authority") // refusal:by-design operator-knowledge: only the operator knows which target it acknowledged
	}
	if !validCompactAcknowledgementToken(record.State.ApprovedAckToken) {
		return errors.New("approved compact authority has no valid pending acknowledgement") // refusal:by-design human-authority: an approved record without a valid token needs a maintainer decision
	}
	if subtle.ConstantTimeCompare([]byte(record.State.ApprovedAckToken), []byte(token)) != 1 {
		return errors.New("approved acknowledgement token does not match active compact authority") // refusal:by-design operator-knowledge: only the operator holds the token it was given
	}
	if err := prepareCompactTerminalConsumption(base, root, record); err != nil {
		return fmt.Errorf("prepare terminal consumption evidence: %w", err)
	}
	return burnApprovedCompactAuthorityLocked(base, lineageID, store)
}

// burnApprovedCompactAuthorityLocked removes the lineage's effect markers and
// then its authority directory; the first failure is returned.
func burnApprovedCompactAuthorityLocked(base, lineageID string, store CompactStore) error {
	for _, path := range []string{filepath.Join(base, "effect-markers", "v1", lineageID), store.Dir} {
		if err := removeExactCompactBurnPath(lineageID, path); err != nil {
			return err
		}
	}
	return nil
}

func removeExactCompactBurnPath(lineageID, path string) error {
	if err := storeResetRemoveTree(path); err != nil {
		return &ReviewAuthorityBurnIncompleteError{LineageID: lineageID, Residue: []string{path}, Cause: err}
	}
	_, err := os.Lstat(path)
	switch {
	case err == nil:
		return &ReviewAuthorityBurnIncompleteError{LineageID: lineageID, Residue: []string{path}, Cause: errors.New("owned burn path remains after deletion")} // refusal:by-design world-action: something outside the product holds the path; the exit is to free it and retry
	case errors.Is(err, fs.ErrNotExist):
		return nil
	default:
		return &ReviewAuthorityBurnIncompleteError{LineageID: lineageID, Residue: []string{path}, Cause: err}
	}
}
