package reviewtransaction

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"
)

// CompactUnachievableLensAttemptRequest declares that one selected lens slot
// cannot be completed. ExpectedRevision is the capture-phase revision, not the
// record revision.
type CompactUnachievableLensAttemptRequest struct {
	ExpectedRevision string
	TargetIdentity   string
	Lens             string
	SelectedOrder    int
	SubjectHash      string
	Reason           string
	Detail           string
}

// CompactUnachievableLensWithdrawalRequest withdraws a declaration by subject
// hash. ExpectedRevision is the capture-phase revision.
type CompactUnachievableLensWithdrawalRequest struct {
	ExpectedRevision string
	TargetIdentity   string
	SubjectHash      string
}

// cbUnachievableLockRetry is the pause between attempts on a busy store lock.
const cbUnachievableLockRetry = 10 * time.Millisecond

// RecordUnachievableLensAttempt stores the declaration under the authority
// lock. It writes the state file directly, without the record-revision
// compare-and-swap of ReplaceContext. An identical existing declaration is a
// replay and reports false.
func (store CompactStore) RecordUnachievableLensAttempt(ctx context.Context, request CompactUnachievableLensAttemptRequest) (recorded bool, err error) {
	if ctx == nil {
		return false, errors.New("unachievable lens attempt context is nil") // refusal:by-design world-action: the exit is a code change in the caller that passes a context
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	if request.SelectedOrder < 0 || strings.TrimSpace(request.Lens) == "" || !validSHA256(request.ExpectedRevision) ||
		!validSHA256(request.TargetIdentity) || !validSHA256(request.SubjectHash) || strings.TrimSpace(request.Reason) == "" {
		return false, errors.New("unachievable lens attempt requires a valid binding and reason") // refusal:by-design world-action: the caller must supply the slot binding and a reason it already holds
	}
	return store.cbUnderUnachievableLock(ctx, func(record CompactRecord) (bool, error) {
		state := record.State
		if state.State != StateReviewing || state.CapturePhaseRevision != request.ExpectedRevision ||
			state.InitialSnapshot.Identity != request.TargetIdentity || request.SelectedOrder >= len(state.SelectedLenses) ||
			state.SelectedLenses[request.SelectedOrder] != request.Lens {
			return false, errors.New("unachievable lens attempt does not match the current reviewing authority; refresh the binding with lsh review status --cwd <repo> --contract lsh.review-integration/v2 --next-transition")
		}
		_, found, err := state.ActiveAdmittedLensResult(request.SelectedOrder)
		if err != nil {
			return false, err
		}
		if found {
			return false, errors.New("this lens slot already holds a captured reviewer result; run lsh review status --cwd <repo> --contract lsh.review-integration/v2 --next-transition to see its admitted artifact")
		}
		reason := strings.TrimSpace(request.Reason)
		for _, existing := range state.UnachievableLensAttempts {
			if existing.SelectedOrder != request.SelectedOrder {
				continue
			}
			// The stored detail is trimmed but the request detail is compared as
			// given, so a padded detail never counts as a replay.
			if existing.SubjectHash == request.SubjectHash && existing.Reason == reason && existing.Detail == request.Detail {
				return false, nil
			}
			return false, errors.New("a different unachievable declaration already exists for this lens slot; refresh the negotiated collection with lsh review status --cwd <repo> --contract lsh.review-integration/v2 --next-transition")
		}
		next := cloneCompactStateInitialAtomicStart(state)
		next.UnachievableLensAttempts = append(slices.Clone(state.UnachievableLensAttempts), CompactUnachievableLensAttempt{
			CapturePhaseRevision: request.ExpectedRevision,
			TargetIdentity:       request.TargetIdentity,
			Lens:                 request.Lens,
			SelectedOrder:        request.SelectedOrder,
			SubjectHash:          request.SubjectHash,
			Reason:               reason,
			Detail:               strings.TrimSpace(request.Detail),
		})
		return true, store.cbWriteUnachievableState(next)
	})
}

// WithdrawUnachievableLensAttempt removes the first declaration with the
// subject hash, whatever its order or lens. An unknown subject reports false.
func (store CompactStore) WithdrawUnachievableLensAttempt(ctx context.Context, request CompactUnachievableLensWithdrawalRequest) (removed bool, err error) {
	if ctx == nil {
		return false, errors.New("unachievable lens withdrawal context is nil") // refusal:by-design world-action: the exit is a code change in the caller that passes a context
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	if !validSHA256(request.ExpectedRevision) || !validSHA256(request.TargetIdentity) || !validSHA256(request.SubjectHash) {
		return false, errors.New("unachievable lens withdrawal requires a valid binding") // refusal:by-design world-action: the caller must supply the slot binding it already holds
	}
	return store.cbUnderUnachievableLock(ctx, func(record CompactRecord) (bool, error) {
		state := record.State
		if state.State != StateReviewing || state.CapturePhaseRevision != request.ExpectedRevision ||
			state.InitialSnapshot.Identity != request.TargetIdentity {
			return false, errors.New("unachievable lens withdrawal does not match the current reviewing authority; refresh the binding with lsh review status --cwd <repo> --contract lsh.review-integration/v2 --next-transition")
		}
		index := slices.IndexFunc(state.UnachievableLensAttempts, func(attempt CompactUnachievableLensAttempt) bool {
			return attempt.SubjectHash == request.SubjectHash
		})
		if index < 0 {
			return false, nil
		}
		_, found, err := state.ActiveAdmittedLensResult(state.UnachievableLensAttempts[index].SelectedOrder)
		if err != nil {
			return false, err
		}
		if found {
			return false, errors.New("this lens slot now holds a captured reviewer result; run lsh review status --cwd <repo> --contract lsh.review-integration/v2 --next-transition to see its admitted artifact and continue")
		}
		next := cloneCompactStateInitialAtomicStart(state)
		var remaining []CompactUnachievableLensAttempt
		remaining = append(remaining, state.UnachievableLensAttempts[:index]...)
		remaining = append(remaining, state.UnachievableLensAttempts[index+1:]...)
		next.UnachievableLensAttempts = remaining
		return true, store.cbWriteUnachievableState(next)
	})
}

// cbUnderUnachievableLock takes the shared maintenance lease and the store
// lock (retrying while it is busy, up to maintenanceLockTimeout), loads the
// record and runs apply on it.
func (store CompactStore) cbUnderUnachievableLock(ctx context.Context, apply func(CompactRecord) (bool, error)) (bool, error) {
	lease, err := store.acquireReadMaintenance(ctx)
	if err != nil {
		return false, err
	}
	if lease != nil {
		defer func() { _ = lease.Release() }()
	}

	timeout := maintenanceLockTimeout
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	var lock *storeLock
	for {
		acquired, err := acquireStoreLock(store.lockPath)
		if err == nil {
			lock = acquired
			break
		}
		if !errors.Is(err, ErrConcurrentUpdate) {
			return false, err
		}
		select {
		case <-timer.C:
			return false, &AuthorityLockTimeoutError{Timeout: timeout}
		case <-time.After(cbUnachievableLockRetry):
		}
	}
	defer func() { _ = lock.release() }()

	record, err := store.loadCompactRecordLocked()
	if err != nil {
		return false, err
	}
	return apply(record)
}

func (store CompactStore) cbWriteUnachievableState(next CompactState) error {
	_, payload, err := makeCompactRecord(next)
	if err != nil {
		return err
	}
	return writeAtomic(store.StatePath(), payload, 0o644)
}
