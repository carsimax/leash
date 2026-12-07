package reviewtransaction

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gentleman-programming/gentle-ai/v5/internal/pathquote"
)

// Reclaim record identity and statuses.
const (
	CompactReclaimRecordSchema = "lsh.review-reclaim-record/v1"
	CompactReclaimPrepared     = "prepared"
	CompactReclaimCommitted    = "committed"
)

// Phases of the two-phase quarantine, reported to compactReclaimPhaseHook.
const (
	compactReclaimPhasePrepared  = "prepared"
	compactReclaimPhaseRenamed   = "renamed"
	compactReclaimPhaseCommitted = "committed"
)

const (
	adReclaimRecordFileName   = "reclaim-record.json"
	adClosureManifestFileName = "closure-manifest.json"
	adQuarantineDirName       = "quarantine"
	adResidueDirName          = "residue"
)

// CompactReclaimRecord is the audit record kept inside every quarantine
// directory. The four legacy fields are history written by retired
// providers: they stay opaque JSON and are re-encoded without
// interpretation.
type CompactReclaimRecord struct {
	Schema                         string                                      `json:"schema"`
	Status                         string                                      `json:"status"`
	LineageID                      string                                      `json:"lineage_id"`
	Reason                         string                                      `json:"reason"`
	Actor                          string                                      `json:"actor"`
	ReclaimedAt                    time.Time                                   `json:"reclaimed_at"`
	SourcePath                     string                                      `json:"source_path"`
	QuarantinePath                 string                                      `json:"quarantine_path"`
	Residue                        []string                                    `json:"residue"`
	InvalidRecoveryEdge            *CompactInvalidRecoveryEdgeProof            `json:"invalid_recovery_edge,omitempty"`
	MalformedRecoveryAuthorization *CompactMalformedRecoveryAuthorizationProof `json:"malformed_recovery_authorization,omitempty"`
	PristineAbandonment            *CompactPristineAbandonmentProof            `json:"pristine_abandonment,omitempty"`
	IncompleteAbandonment          *CompactIncompleteAbandonmentProof          `json:"incomplete_abandonment,omitempty"`
	Abandonment                    *CompactAbandonmentProof                    `json:"abandonment,omitempty"`
	MalformedLegacyFreeze          json.RawMessage                             `json:"malformed_legacy_freeze,omitempty"`
	LegacyAliasRepair              json.RawMessage                             `json:"legacy_alias_repair,omitempty"`
	ClassifiedAuthorityRepair      json.RawMessage                             `json:"classified_authority_repair,omitempty"`
	LegacyFixScopeQuarantine       json.RawMessage                             `json:"legacy_fix_scope_quarantine,omitempty"`
	AuthorityDisposition           *AuthorityDispositionProof                  `json:"authority_disposition,omitempty"`
}

// CompactReclaimRequest names the store entry to reclaim and who reclaims it.
type CompactReclaimRequest struct {
	LineageID   string
	Reason      string
	Actor       string
	ReclaimedAt time.Time
}

// Package hooks; tests reassign them to interrupt the two-phase quarantine.
var (
	reclaimQuarantineResidue = os.Rename
	persistReclaimRecord     = persistCompactReclaimRecord
	compactReclaimPhaseHook  = func(ctx context.Context, _ string, _ CompactReclaimRecord) error {
		return ctx.Err()
	}
)

// persistCompactReclaimRecord writes the record atomically into its
// quarantine directory.
func persistCompactReclaimRecord(record CompactReclaimRecord) error {
	payload, err := json.MarshalIndent(record, "", "  ")
	if err == nil {
		err = writeAtomic(filepath.Join(record.QuarantinePath, adReclaimRecordFileName), append(payload, '\n'), 0o644)
	}
	if err != nil {
		return fmt.Errorf("persist %s reclaim audit record: %w", record.Status, err)
	}
	return nil
}

// compactAuthoritativeArtifact reports whether a store entry file is one the
// compact store writes as authority.
func compactAuthoritativeArtifact(name string) bool {
	switch name {
	case compactStateFileName, compactReceiptFileName, compactFinalizeJournalFileName:
		return true
	}
	return strings.HasPrefix(name, ".atomic-")
}

// compactStoreHoldsAuthority reports whether any item is an authority
// artifact.
func compactStoreHoldsAuthority(items []os.DirEntry) bool {
	for _, item := range items {
		if compactAuthoritativeArtifact(item.Name()) {
			return true
		}
	}
	return false
}

// ReclaimIncompleteCompactStore quarantines a store entry that never held
// authority, keeping an audited record of what moved.
func ReclaimIncompleteCompactStore(ctx context.Context, repo string, request CompactReclaimRequest) (CompactReclaimRecord, error) {
	if err := ctx.Err(); err != nil {
		return CompactReclaimRecord{}, err
	}
	if err := validateLineageID(request.LineageID); err != nil {
		return CompactReclaimRecord{}, err
	}
	reason, actor := strings.TrimSpace(request.Reason), strings.TrimSpace(request.Actor)
	if reason == "" || actor == "" {
		return CompactReclaimRecord{}, errors.New("review reclaim requires a non-empty reason and actor")
	}
	base, _, err := reviewAuthorityRoot(ctx, repo)
	if err != nil {
		return CompactReclaimRecord{}, err
	}
	reclaimedAt := request.ReclaimedAt
	if reclaimedAt.IsZero() {
		reclaimedAt = time.Now()
	}
	record := CompactReclaimRecord{
		Schema: CompactReclaimRecordSchema, Status: CompactReclaimPrepared, LineageID: request.LineageID,
		Reason: reason, Actor: actor, ReclaimedAt: reclaimedAt.UTC(),
	}
	record, artifact, err := adReclaimUnderStoreLock(ctx, base, record)
	if artifact != "" {
		return CompactReclaimRecord{}, compactReclaimAuthorityRefusal(ctx, repo, request.LineageID, artifact)
	}
	return record, err
}

// adReclaimUnderStoreLock runs the reclaim while holding the store lock. It
// returns the first authority artifact instead of a record when the entry
// holds authority, so the refusal is composed after the lock is released.
func adReclaimUnderStoreLock(ctx context.Context, base string, record CompactReclaimRecord) (CompactReclaimRecord, string, error) {
	lock, err := acquireStoreLock(filepath.Join(base, "v2", "LOCK"))
	if err != nil {
		return CompactReclaimRecord{}, "", err
	}
	defer func() { _ = lock.release() }()
	dir := filepath.Join(base, "v2", record.LineageID)
	items, err := os.ReadDir(dir)
	if err != nil {
		return CompactReclaimRecord{}, "", fmt.Errorf("inspect reclaim target: %w", err)
	}
	residue := make([]string, 0, len(items))
	for _, item := range items {
		if compactAuthoritativeArtifact(item.Name()) {
			return CompactReclaimRecord{}, item.Name(), nil
		}
		residue = append(residue, item.Name())
	}
	record.SourcePath = dir
	record.Residue = residue
	record, err = quarantineCompactStoreEntry(ctx, base, dir, record)
	return record, "", err
}

// compactReclaimAuthorityRefusal explains why an entry holding authority
// cannot be reclaimed, naming the abandonment when it applies.
func compactReclaimAuthorityRefusal(ctx context.Context, repo, lineageID, artifact string) error {
	message := fmt.Sprintf("review reclaim refused: store entry %q holds authoritative artifact %q, and reclaim only quarantines entries that never held authority.", lineageID, artifact)
	eligibility, err := InspectCompactPristineAbandonment(ctx, repo, lineageID)
	if err != nil || !eligibility.Eligible {
		return errors.New(message + " Capture the complete machine-readable diagnosis with `lsh review inspect-authority --cwd " +
			pathquote.Quote(repo) + "` and escalate that report")
	}
	return errors.New(message + " `lsh review abandon` declares it lost and quarantines it whole: " + compactAbandonCommandText(repo, lineageID, eligibility))
}

// quarantineCompactStoreEntry moves dir into a fresh quarantine directory in
// two audited phases: the record is persisted as prepared before the move
// and rewritten as committed after it.
func quarantineCompactStoreEntry(ctx context.Context, base, dir string, record CompactReclaimRecord) (CompactReclaimRecord, error) {
	if err := ctx.Err(); err != nil {
		return CompactReclaimRecord{}, err
	}
	quarantineRoot := filepath.Join(base, adQuarantineDirName)
	if err := adPrepareQuarantineRoot(base, quarantineRoot); err != nil {
		return CompactReclaimRecord{}, err
	}
	quarantineDir, err := os.MkdirTemp(quarantineRoot, record.LineageID+"-")
	if err != nil {
		return CompactReclaimRecord{}, err
	}
	if err := SyncReviewDirectory(quarantineRoot); err != nil {
		return CompactReclaimRecord{}, adDiscardQuarantineDir(quarantineRoot, quarantineDir,
			fmt.Errorf("sync quarantine root after reclaim directory creation: %w", err))
	}
	record.QuarantinePath = quarantineDir
	if err := persistReclaimRecord(record); err != nil {
		return CompactReclaimRecord{}, adDiscardQuarantineDir(quarantineRoot, quarantineDir, err)
	}
	if err := compactReclaimPhaseHook(ctx, compactReclaimPhasePrepared, record); err != nil {
		return record, fmt.Errorf("reclaim prepared before residue mutation: %w", err)
	}
	if err := reclaimQuarantineResidue(dir, filepath.Join(quarantineDir, adResidueDirName)); err != nil {
		return record, fmt.Errorf("reclaim was prepared at %s but quarantining the residue failed: %w", quarantineDir, err)
	}
	if err := SyncReviewDirectory(filepath.Dir(dir)); err != nil {
		return record, fmt.Errorf("residue was quarantined at %s but syncing the source version root failed: %w", quarantineDir, err)
	}
	if err := SyncReviewDirectory(quarantineDir); err != nil {
		return record, fmt.Errorf("residue was quarantined at %s but syncing the quarantine directory failed: %w", quarantineDir, err)
	}
	if err := compactReclaimPhaseHook(ctx, compactReclaimPhaseRenamed, record); err != nil {
		return record, fmt.Errorf("residue was quarantined before audit commit: %w", err)
	}
	committed := record
	committed.Status = CompactReclaimCommitted
	if err := persistReclaimRecord(committed); err != nil {
		return record, fmt.Errorf("residue was quarantined at %s but the reclaim audit record could not be marked committed: %w", quarantineDir, err)
	}
	if err := compactReclaimPhaseHook(ctx, compactReclaimPhaseCommitted, committed); err != nil {
		return committed, fmt.Errorf("reclaim audit committed before readback: %w", err)
	}
	return committed, nil
}

// adPrepareQuarantineRoot creates the quarantine root after checking every
// component of it, checks again, and makes the creation durable.
func adPrepareQuarantineRoot(base, quarantineRoot string) error {
	if err := ensureCanonicalReviewQuarantineRoot(base, quarantineRoot); err != nil {
		return err
	}
	if err := os.MkdirAll(quarantineRoot, 0o755); err != nil {
		return err
	}
	if err := ensureCanonicalReviewQuarantineRoot(base, quarantineRoot); err != nil {
		return err
	}
	if err := SyncReviewDirectory(base); err != nil {
		return fmt.Errorf("sync review authority root after quarantine creation: %w", err)
	}
	return nil
}

// adDiscardQuarantineDir removes a quarantine directory that never received
// an identifying record, joining any cleanup failure to cause.
func adDiscardQuarantineDir(quarantineRoot, quarantineDir string, cause error) error {
	removeErr := os.RemoveAll(quarantineDir)
	syncErr := SyncReviewDirectory(quarantineRoot)
	return errors.Join(cause, removeErr, syncErr)
}

// ensureCanonicalReviewQuarantineRoot refuses a quarantine root that is not
// <common>/lsh/review-transactions/quarantine or that reaches through a
// symlink or a non-directory component.
func ensureCanonicalReviewQuarantineRoot(base, quarantineRoot string) error {
	common := filepath.Dir(filepath.Dir(base))
	if base != filepath.Join(common, "lsh", "review-transactions") || quarantineRoot != filepath.Join(base, adQuarantineDirName) {
		return errors.New("review quarantine refused noncanonical authority root")
	}
	components := []struct{ path, name string }{
		{filepath.Join(common, "lsh"), "lsh"},
		{base, "review-transactions"},
		{quarantineRoot, adQuarantineDirName},
	}
	for _, component := range components {
		info, err := os.Lstat(component.path)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return fmt.Errorf("inspect review quarantine root component %q: %w", component.name, err)
		}
		if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
			return fmt.Errorf("review quarantine refused unsafe authority root component %q", component.name)
		}
		if resolved, err := filepath.EvalSymlinks(component.path); err != nil || resolved != component.path {
			return fmt.Errorf("review quarantine refused noncanonical authority root component %q", component.name)
		}
	}
	return nil
}
