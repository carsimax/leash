package cli

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// r2StartLineageDomain separates the START lineage derivation from every
// other digest.
const r2StartLineageDomain = "lsh.review-start-lineage/v3"

// reviewAtomicStartLineage derives the deterministic lineage of a fresh
// atomic START for one worktree and target.
func reviewAtomicStartLineage(ctx context.Context, root, targetIdentity string) (string, error) {
	target := strings.TrimSpace(targetIdentity)
	lease, err := reviewtransaction.OpenRepositoryIdentityLease(ctx, root)
	if err != nil {
		return "", err
	}
	preimage, err := json.Marshal(struct {
		WorktreeIdentity string `json:"worktree_identity"`
		TargetIdentity   string `json:"target_identity"`
	}{WorktreeIdentity: lease.Identity().RepositoryRef, TargetIdentity: target})
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(append([]byte(r2StartLineageDomain+"\x00"), preimage...))
	return "review-" + hex.EncodeToString(sum[:])[:16], nil
}

// reviewStatusStartLineage picks the lineage a fresh START will use: a
// recovery successor, then an explicit lineage, then the derived one.
func reviewStatusStartLineage(ctx context.Context, root, targetIdentity, lineage, recoverySuccessor string) (string, error) {
	if successor := strings.TrimSpace(recoverySuccessor); successor != "" {
		return successor, nil
	}
	if explicit := strings.TrimSpace(lineage); explicit != "" {
		return explicit, nil
	}
	return reviewAtomicStartLineage(ctx, root, targetIdentity)
}

// reviewStatusContinuationAuthority loads the authority in the derived START
// slot when it continues this target: a pending approved acknowledgement, or
// (contract v2) a reviewing recovery successor frozen on this target. An empty
// slot or an unreadable record is no continuation; an operational failure is
// returned.
func reviewStatusContinuationAuthority(ctx context.Context, root, targetIdentity, contract string) (reviewtransaction.CompactRecord, error) {
	lineage, err := reviewAtomicStartLineage(ctx, root, targetIdentity)
	if err != nil {
		return reviewtransaction.CompactRecord{}, err
	}
	record, err := r2LoadStartSlot(ctx, root, lineage)
	if err != nil || record.State.LineageID == "" {
		return reviewtransaction.CompactRecord{}, err
	}
	if acknowledgement, pending := reviewtransaction.PendingApprovedCompactAcknowledgement(record); pending && acknowledgement.TargetIdentity == targetIdentity {
		return record, nil
	}
	state := record.State
	if contract == ReviewIntegrationContractV2 && state.State == reviewtransaction.StateReviewing && state.Recovery != nil &&
		state.InitialSnapshot.Identity == targetIdentity {
		return record, nil
	}
	return reviewtransaction.CompactRecord{}, nil
}

func r2LoadStartSlot(ctx context.Context, root, lineage string) (reviewtransaction.CompactRecord, error) {
	store, err := reviewtransaction.CompactAuthoritativeStore(ctx, root, lineage)
	if err != nil {
		return r2OperationalOnly(err)
	}
	record, err := store.LoadContext(ctx)
	if err != nil {
		return r2OperationalOnly(err)
	}
	return record, nil
}

func r2OperationalOnly(err error) (reviewtransaction.CompactRecord, error) {
	if reviewtransaction.IsCompactAuthorityOperationalFailure(err) {
		return reviewtransaction.CompactRecord{}, err
	}
	return reviewtransaction.CompactRecord{}, nil
}
