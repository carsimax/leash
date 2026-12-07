package reviewtransaction

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/gentleman-programming/gentle-ai/v5/internal/pathquote"
)

// refusal:by-design human-authority: an unclassifiable closure shape needs a maintainer's diagnosis, not a command
var errAuthorityDispositionShape = errors.New("authority disposition execution refused: closure shape is not admissible")

// AuthorityDispositionProof is the disposition evidence stored in every
// quarantined member's reclaim record. It binds the authorization by digest
// only; the text itself is not stored.
type AuthorityDispositionProof struct {
	Schema                     string                        `json:"schema"`
	PlanDigest                 string                        `json:"plan_digest"`
	AuthorityInventoryRevision string                        `json:"authority_inventory_revision"`
	AnomalyClass               string                        `json:"anomaly_class"`
	Selector                   *AuthorityDispositionSelector `json:"selector,omitempty"`
	SeedSet                    []string                      `json:"ordered_seed_set"`
	Closure                    []string                      `json:"ordered_closure"`
	ExpectedRevisions          map[string]string             `json:"expected_revisions"`
	AuthorizationSHA256        string                        `json:"authorization_sha256"`
}

// AuthorityDispositionClosureManifest is the forensic record written into
// the seed's quarantine directory once every closure member committed.
type AuthorityDispositionClosureManifest struct {
	Schema                     string   `json:"schema"`
	PlanDigest                 string   `json:"plan_digest"`
	AuthorityInventoryRevision string   `json:"authority_inventory_revision"`
	AnomalyClass               string   `json:"anomaly_class"`
	OrderedClosure             []string `json:"ordered_closure"`
	Disposed                   []string `json:"disposed"`
}

// admitClosureDisposition admits only a closure that ends with its sole seed.
func admitClosureDisposition(plan AuthorityDispositionPlan) error {
	if len(plan.SeedSet) == 1 && len(plan.Closure) > 0 && plan.Closure[len(plan.Closure)-1] == plan.SeedSet[0] {
		return nil
	}
	return fmt.Errorf("%w: closure has %d member(s) and does not end with the sole seed; an unclassifiable or malformed multi-lineage shape (#1656) needs a maintainer's diagnosis, with no delivery-date commitment",
		errAuthorityDispositionShape, len(plan.Closure))
}

// AdmitAuthorityDispositionClosure is the exported closure admission.
func AdmitAuthorityDispositionClosure(plan AuthorityDispositionPlan) error {
	return admitClosureDisposition(plan)
}

// RepairAuthorityDisposition executes the authorized plan: it resumes an
// interrupted plan with the same digest, or derives a fresh plan that must
// match the submitted digest and inventory revision.
func RepairAuthorityDisposition(ctx context.Context, repo, planDigest, inventoryRevision, actor, reason, authorization string, selectors ...AuthorityDispositionSelector) (CompactReclaimRecord, error) {
	if len(selectors) > 1 {
		return CompactReclaimRecord{}, adNotDerivable("multiple exact selectors supplied")
	}
	var selector *AuthorityDispositionSelector
	if len(selectors) == 1 {
		selector = &selectors[0]
	}
	return repairAuthorityDispositionAtRepo(ctx, repo, planDigest, inventoryRevision, actor, reason, authorization, selector)
}

func repairAuthorityDispositionAtRepo(ctx context.Context, repo, planDigest, inventoryRevision, actor, reason, authorization string, selector *AuthorityDispositionSelector) (CompactReclaimRecord, error) {
	plan, found, err := reconstructAuthorityDispositionPlanForResume(ctx, repo, planDigest, actor, reason)
	if err != nil {
		return CompactReclaimRecord{}, err
	}
	if found {
		if selector != nil && (plan.Selector == nil || *plan.Selector != *selector) {
			return CompactReclaimRecord{}, adDrift("submitted exact selector does not match the in-progress plan")
		}
		plan.Authorization = authorization
		return executeAuthorityDisposition(ctx, repo, plan)
	}
	var requested []AuthorityDispositionSelector
	if selector != nil {
		requested = append(requested, *selector)
	}
	plan, err = deriveAuthorityDispositionPlanAtRepo(ctx, repo, actor, reason, requested...)
	if err != nil {
		return CompactReclaimRecord{}, err
	}
	if err := admitClosureDisposition(plan); err != nil {
		return CompactReclaimRecord{}, err
	}
	if plan.PlanDigest != planDigest || plan.AuthorityInventoryRevision != inventoryRevision {
		return CompactReclaimRecord{}, adDrift("submitted plan_digest/inventory_revision does not match the current provider-derived plan; run `lsh review repair --preflight` again for the current values")
	}
	plan.Authorization = authorization
	return executeAuthorityDisposition(ctx, repo, plan)
}

// reconstructAuthorityDispositionPlanForResume rebuilds the plan of an
// interrupted disposition from the first quarantined member whose proof
// carries planDigest, bound to the current actor and reason.
func reconstructAuthorityDispositionPlanForResume(ctx context.Context, repo, planDigest, actor, reason string) (AuthorityDispositionPlan, bool, error) {
	root, err := (SnapshotBuilder{Repo: repo}).ResolveRepositoryRoot(ctx)
	if err != nil {
		return AuthorityDispositionPlan{}, false, err
	}
	base, binding, err := authorityRepairRoot(root)
	if err != nil {
		return AuthorityDispositionPlan{}, false, err
	}
	quarantineRoot := filepath.Join(base, adQuarantineDirName)
	entries, err := os.ReadDir(quarantineRoot)
	if os.IsNotExist(err) {
		return AuthorityDispositionPlan{}, false, nil
	}
	if err != nil {
		return AuthorityDispositionPlan{}, false, fmt.Errorf("inspect authority disposition quarantine for resume: %w", err)
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		if err := ctx.Err(); err != nil {
			return AuthorityDispositionPlan{}, false, err
		}
		record, ok := adReadQuarantineRecord(filepath.Join(quarantineRoot, entry.Name()))
		if !ok || record.AuthorityDisposition == nil || record.AuthorityDisposition.PlanDigest != planDigest {
			continue
		}
		return adPlanFromProof(*record.AuthorityDisposition, binding, actor, reason), true, nil
	}
	return AuthorityDispositionPlan{}, false, nil
}

// adPlanFromProof rebuilds a plan from a stored proof.
func adPlanFromProof(proof AuthorityDispositionProof, binding, actor, reason string) AuthorityDispositionPlan {
	plan := AuthorityDispositionPlan{
		Schema: AuthorityDispositionPlanSchema, RepositoryBinding: binding,
		AuthorityInventoryRevision: proof.AuthorityInventoryRevision, AnomalyClass: proof.AnomalyClass,
		SeedSet: slices.Clone(proof.SeedSet), Closure: slices.Clone(proof.Closure),
		ExpectedRevisions: maps.Clone(proof.ExpectedRevisions), PlanDigest: proof.PlanDigest,
		Actor: strings.TrimSpace(actor), Reason: strings.TrimSpace(reason),
	}
	if proof.Selector != nil {
		selector := *proof.Selector
		plan.Selector = &selector
	}
	return plan
}

// adReadQuarantineRecord reads and decodes a quarantine directory's record;
// ok is false when either fails.
func adReadQuarantineRecord(dir string) (CompactReclaimRecord, bool) {
	payload, err := os.ReadFile(filepath.Join(dir, adReclaimRecordFileName))
	if err != nil {
		return CompactReclaimRecord{}, false
	}
	var record CompactReclaimRecord
	if err := json.Unmarshal(payload, &record); err != nil {
		return CompactReclaimRecord{}, false
	}
	return record, true
}

// executeAuthorityDisposition executes an authorized plan under the
// exclusive maintenance lock and reads the retained graph back.
func executeAuthorityDisposition(ctx context.Context, repo string, plan AuthorityDispositionPlan) (CompactReclaimRecord, error) {
	if err := ctx.Err(); err != nil {
		return CompactReclaimRecord{}, err
	}
	if err := admitClosureDisposition(plan); err != nil {
		return CompactReclaimRecord{}, err
	}
	root, err := (SnapshotBuilder{Repo: repo}).ResolveRepositoryRoot(ctx)
	if err != nil {
		return CompactReclaimRecord{}, err
	}
	base, binding, err := authorityRepairRoot(root)
	if err != nil {
		return CompactReclaimRecord{}, err
	}
	if plan.RepositoryBinding != binding {
		// refusal:by-design operator-knowledge: only the operator knows which repository the plan was derived for
		return CompactReclaimRecord{}, errors.New("authority disposition execution refused: plan is bound to a different repository")
	}
	lock, err := acquireMaintenanceLock(ctx, compactMaintenanceLockPath(base), maintenanceExclusive)
	if err != nil {
		return CompactReclaimRecord{}, err
	}
	report, _, err := loadCompactRecoveryRecordsUnderMaintenanceHold(ctx, root)
	if err != nil {
		_ = lock.Release()
		return CompactReclaimRecord{}, err
	}
	retained := make(map[string]string, len(report.EntryDiagnostics))
	for _, diagnostic := range report.EntryDiagnostics {
		retained[diagnostic.LineageID] = diagnostic.Problem
	}
	mutation := adDispositionMutation{root: root, base: base, binding: binding, plan: plan}
	record, err := lockedAuthorityDispositionMutation(ctx, &mutation)
	_ = lock.Release()
	if err != nil {
		return record, err
	}
	return readBackAuthorityDisposition(ctx, root, record, retained)
}

// adDispositionMutation is the locked mutation of one execution.
type adDispositionMutation struct {
	root, base, binding string
	plan                AuthorityDispositionPlan
	loaded              bool
	report              CompactRecoveryInspectionReport
	records             map[string]CompactRecord
}

func (mutation *adDispositionMutation) load(ctx context.Context) error {
	if mutation.loaded {
		return nil
	}
	report, records, err := loadCompactRecoveryRecordsUnderMaintenanceHold(ctx, mutation.root)
	if err != nil {
		return err
	}
	mutation.report, mutation.records, mutation.loaded = report, records, true
	return nil
}

// lockedAuthorityDispositionMutation replays, re-derives, validates,
// compares and quarantines the closure descendant-first, then writes the
// closure manifest. A partial failure leaves earlier members committed.
func lockedAuthorityDispositionMutation(ctx context.Context, mutation *adDispositionMutation) (CompactReclaimRecord, error) {
	plan := mutation.plan
	seed := plan.SeedSet[0]
	if existing, found, err := discoverAuthorityDispositionRecord(ctx, mutation.base, seed, plan.PlanDigest); err != nil || found {
		return existing, err
	}
	fresh, err := authorityDispositionClosureIsFresh(ctx, mutation.base, plan)
	if err != nil {
		return CompactReclaimRecord{}, err
	}
	comparison := plan.AuthorityInventoryRevision
	if fresh {
		if comparison, err = mutation.rederive(ctx); err != nil {
			return CompactReclaimRecord{}, err
		}
	}
	if err := validateAuthorityDispositionAuthorization(plan, comparison); err != nil {
		return CompactReclaimRecord{}, err
	}
	if err := mutation.compareAndSet(ctx, fresh); err != nil {
		return CompactReclaimRecord{}, err
	}
	last, err := mutation.quarantineClosure(ctx)
	if err != nil {
		return last, err
	}
	err = writeAuthorityDispositionClosureManifest(last.QuarantinePath, AuthorityDispositionClosureManifest{
		Schema: AuthorityDispositionClosureManifestSchema, PlanDigest: plan.PlanDigest,
		AuthorityInventoryRevision: plan.AuthorityInventoryRevision, AnomalyClass: plan.AnomalyClass,
		OrderedClosure: slices.Clone(plan.Closure), Disposed: slices.Clone(plan.Closure),
	})
	return last, err
}

// rederive derives the plan again under the lock and returns the current
// inventory revision when it reproduces the plan's digest.
func (mutation *adDispositionMutation) rederive(ctx context.Context) (string, error) {
	if err := mutation.load(ctx); err != nil {
		return "", err
	}
	plan := mutation.plan
	var requested []AuthorityDispositionSelector
	if plan.Selector != nil {
		requested = append(requested, *plan.Selector)
	}
	derived, err := deriveAuthorityDispositionPlan(mutation.report, mutation.records, mutation.binding, plan.Actor, plan.Reason, requested...)
	if err != nil {
		return "", fmt.Errorf("authority disposition execution refused: re-derivation under lock did not reproduce a closed classification: %w", err)
	}
	if err := admitClosureDisposition(derived); err != nil {
		return "", err
	}
	if derived.PlanDigest != plan.PlanDigest {
		return "", adDrift("plan digest drifted under lock re-derivation (expected_revisions or authority_inventory_revision changed)")
	}
	return derived.AuthorityInventoryRevision, nil
}

// compareAndSet checks every closure member's current revision against the
// plan before anything moves. On resume a member already gone is skipped.
func (mutation *adDispositionMutation) compareAndSet(ctx context.Context, fresh bool) error {
	if err := mutation.load(ctx); err != nil {
		return err
	}
	for _, member := range mutation.plan.Closure {
		var actual string
		if entry, ok := mutation.report.historical[member]; ok {
			actual = entry.RawDigest
		} else if record, ok := mutation.records[member]; ok {
			actual = record.Revision
		} else if fresh {
			return adDrift("expected revision for closure member %q drifted", member)
		} else {
			continue
		}
		if expected, ok := mutation.plan.ExpectedRevisions[member]; !ok || expected != actual {
			return adDrift("expected revision for closure member %q drifted", member)
		}
	}
	return nil
}

// quarantineClosure quarantines each member in closure order, taking an
// existing record under the plan digest as committed, and returns the last
// committed record.
func (mutation *adDispositionMutation) quarantineClosure(ctx context.Context) (CompactReclaimRecord, error) {
	plan := mutation.plan
	proof := AuthorityDispositionProof{
		Schema: AuthorityDispositionProofSchema, PlanDigest: plan.PlanDigest,
		AuthorityInventoryRevision: plan.AuthorityInventoryRevision, AnomalyClass: plan.AnomalyClass,
		AuthorizationSHA256: adTextSHA256(plan.Authorization),
	}
	if plan.Selector != nil {
		selector := *plan.Selector
		proof.Selector = &selector
	}
	var last CompactReclaimRecord
	for _, member := range plan.Closure {
		existing, found, err := discoverAuthorityDispositionRecord(ctx, mutation.base, member, plan.PlanDigest)
		if err != nil {
			return existing, err
		}
		if found {
			last = existing
			continue
		}
		dir := filepath.Join(mutation.base, "v2", member)
		items, err := os.ReadDir(dir)
		if os.IsNotExist(err) {
			return CompactReclaimRecord{}, authorityDispositionResumeDigestMismatchRefusal(mutation.base, plan.Closure[len(plan.Closure)-1], member, plan.PlanDigest)
		}
		if err != nil {
			return CompactReclaimRecord{}, fmt.Errorf("inspect authority disposition target %q: %w", member, err)
		}
		residue := make([]string, 0, len(items))
		for _, item := range items {
			residue = append(residue, item.Name())
		}
		slices.Sort(residue)
		memberProof := proof
		memberProof.SeedSet = slices.Clone(plan.SeedSet)
		memberProof.Closure = slices.Clone(plan.Closure)
		memberProof.ExpectedRevisions = maps.Clone(plan.ExpectedRevisions)
		record, err := quarantineCompactStoreEntry(ctx, mutation.base, dir, CompactReclaimRecord{
			Schema: CompactReclaimRecordSchema, Status: CompactReclaimPrepared, LineageID: member,
			Reason: plan.Reason, Actor: plan.Actor, ReclaimedAt: time.Now().UTC(), SourcePath: dir, Residue: residue,
			AuthorityDisposition: &memberProof,
		})
		if err != nil {
			return record, err
		}
		last = record
	}
	return last, nil
}

// authorityDispositionClosureIsFresh reports a first execution: the first
// closure member has no record under the plan digest and is still in the
// store.
func authorityDispositionClosureIsFresh(ctx context.Context, base string, plan AuthorityDispositionPlan) (bool, error) {
	first := plan.Closure[0]
	if _, found, err := discoverAuthorityDispositionRecord(ctx, base, first, plan.PlanDigest); err != nil || found {
		return false, err
	}
	_, err := os.Stat(filepath.Join(base, "v2", first))
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("inspect authority disposition target %q: %w", first, err)
	}
	return true, nil
}

// writeAuthorityDispositionClosureManifest writes the closure manifest into
// the seed's quarantine directory.
func writeAuthorityDispositionClosureManifest(quarantineDir string, manifest AuthorityDispositionClosureManifest) error {
	payload, err := json.MarshalIndent(manifest, "", "  ")
	if err == nil {
		err = writeAtomic(filepath.Join(quarantineDir, adClosureManifestFileName), append(payload, '\n'), 0o644)
	}
	if err != nil {
		return fmt.Errorf("persist authority disposition closure manifest: %w", err)
	}
	return nil
}

// discoverAuthorityDispositionRecord finds the quarantine record of lineage
// under planDigest. A prepared record is resumed forward to committed.
func discoverAuthorityDispositionRecord(ctx context.Context, base, seed, planDigest string) (CompactReclaimRecord, bool, error) {
	quarantineRoot := filepath.Join(base, adQuarantineDirName)
	if err := ensureCanonicalReviewQuarantineRoot(base, quarantineRoot); err != nil {
		return CompactReclaimRecord{}, false, err
	}
	entries, err := os.ReadDir(quarantineRoot)
	if os.IsNotExist(err) {
		return CompactReclaimRecord{}, false, nil
	}
	if err != nil {
		return CompactReclaimRecord{}, false, fmt.Errorf("inspect authority disposition quarantine: %w", err)
	}
	var match *CompactReclaimRecord
	for _, entry := range entries {
		if !entry.IsDir() || !strings.HasPrefix(entry.Name(), seed+"-") {
			continue
		}
		if err := ctx.Err(); err != nil {
			return CompactReclaimRecord{}, false, err
		}
		payload, err := os.ReadFile(filepath.Join(quarantineRoot, entry.Name(), adReclaimRecordFileName))
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return CompactReclaimRecord{}, false, fmt.Errorf("read authority disposition quarantine record: %w", err)
		}
		var record CompactReclaimRecord
		if err := json.Unmarshal(payload, &record); err != nil {
			return CompactReclaimRecord{}, false, fmt.Errorf("decode authority disposition quarantine record: %w", err)
		}
		if record.LineageID != seed || record.AuthorityDisposition == nil || record.AuthorityDisposition.PlanDigest != planDigest {
			continue
		}
		if match != nil {
			return CompactReclaimRecord{}, false, errors.New("authority disposition execution refused: duplicate quarantine records for the same plan digest; run `lsh review inspect-authority` and escalate the report")
		}
		match = &record
	}
	if match == nil {
		return CompactReclaimRecord{}, false, nil
	}
	if match.Status == CompactReclaimCommitted {
		return *match, true, nil
	}
	record, err := resumeAuthorityDispositionRecord(ctx, *match)
	return record, true, err
}

// resumeAuthorityDispositionRecord carries a prepared member forward: the
// source moves into residue/ if it has not yet, and the record is
// rewritten as committed.
func resumeAuthorityDispositionRecord(ctx context.Context, record CompactReclaimRecord) (CompactReclaimRecord, error) {
	residue := filepath.Join(record.QuarantinePath, adResidueDirName)
	sourceExists, err := canonicalPreparedQuarantineDirectory(record.SourcePath)
	if err != nil {
		return record, err
	}
	residueExists, err := canonicalPreparedQuarantineDirectory(residue)
	if err != nil {
		return record, err
	}
	if sourceExists == residueExists {
		return record, errors.New("authority disposition execution refused: ambiguous prepared residue state; run `lsh review inspect-authority` and escalate the report")
	}
	if sourceExists {
		if err := reclaimQuarantineResidue(record.SourcePath, residue); err != nil {
			return record, fmt.Errorf("resume authority disposition residue quarantine: %w", err)
		}
		if err := SyncReviewDirectory(filepath.Dir(record.SourcePath)); err != nil {
			return record, fmt.Errorf("resume authority disposition source root sync: %w", err)
		}
		if err := SyncReviewDirectory(record.QuarantinePath); err != nil {
			return record, fmt.Errorf("resume authority disposition quarantine directory sync: %w", err)
		}
		if err := compactReclaimPhaseHook(ctx, compactReclaimPhaseRenamed, record); err != nil {
			return record, err
		}
	}
	committed := record
	committed.Status = CompactReclaimCommitted
	if err := persistReclaimRecord(committed); err != nil {
		return record, err
	}
	if err := compactReclaimPhaseHook(ctx, compactReclaimPhaseCommitted, committed); err != nil {
		return committed, err
	}
	return committed, nil
}

// canonicalPreparedQuarantineDirectory reports whether path is a real,
// canonical directory; a missing path is (false, nil).
func canonicalPreparedQuarantineDirectory(path string) (bool, error) {
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	unsafe := errors.New("authority disposition execution refused unsafe source or residue directory; run `lsh review inspect-authority` and escalate the report")
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return false, unsafe
	}
	if resolved, err := filepath.EvalSymlinks(path); err != nil || resolved != path {
		return false, unsafe
	}
	return true, nil
}

// authorityDispositionResumeDigestMismatchRefusal refuses a closure member
// that left the store without a record under this plan digest, naming the
// most concrete quarantine artifact available.
func authorityDispositionResumeDigestMismatchRefusal(base, seedLineage, memberLineage, planDigest string) error {
	quarantineRoot := filepath.Join(base, adQuarantineDirName)
	entries, err := os.ReadDir(quarantineRoot)
	if err != nil {
		// refusal:by-design human-authority: a member gone without an audit record is a maintainer's diagnosis, never a narrowing re-derivation
		return fmt.Errorf("authority disposition execution refused: closure member %q is missing from the authority store with no matching quarantine record for plan_digest %q; escalate — resume never attempts a narrowing re-derivation", memberLineage, planDigest)
	}
	for _, entry := range entries {
		if !entry.IsDir() || !strings.HasPrefix(entry.Name(), seedLineage+"-") || !quarantineDirectoryLineageMatches(quarantineRoot, entry.Name(), seedLineage) {
			continue
		}
		manifest := filepath.Join(quarantineRoot, entry.Name(), adClosureManifestFileName)
		if _, err := os.Stat(manifest); err == nil {
			// refusal:by-design human-authority: a member quarantined under another plan is a maintainer's diagnosis, never a narrowing re-derivation
			return fmt.Errorf("authority disposition execution refused: closure member %q was already quarantined under a different plan_digest than %q; inspect %s and escalate — resume never attempts a narrowing re-derivation", memberLineage, planDigest, manifest)
		}
	}
	for _, entry := range entries {
		if !entry.IsDir() || !strings.HasPrefix(entry.Name(), memberLineage+"-") || !quarantineDirectoryLineageMatches(quarantineRoot, entry.Name(), memberLineage) {
			continue
		}
		// refusal:by-design human-authority: a member quarantined under another plan is a maintainer's diagnosis, never a narrowing re-derivation
		return fmt.Errorf("authority disposition execution refused: closure member %q was already quarantined under a different plan_digest than %q; inspect %s and escalate — resume never attempts a narrowing re-derivation", memberLineage, planDigest, filepath.Join(quarantineRoot, entry.Name()))
	}
	// refusal:by-design human-authority: a member gone without an audit record is a maintainer's diagnosis, never a narrowing re-derivation
	return fmt.Errorf("authority disposition execution refused: closure member %q is missing from the authority store with no matching quarantine record for plan_digest %q; escalate — resume never attempts a narrowing re-derivation", memberLineage, planDigest)
}

// quarantineDirectoryLineageMatches reports whether the directory's record
// reads, decodes and names expectedLineage.
func quarantineDirectoryLineageMatches(quarantineRoot, entryName, expectedLineage string) bool {
	record, ok := adReadQuarantineRecord(filepath.Join(quarantineRoot, entryName))
	return ok && record.LineageID == expectedLineage
}

// authorityDispositionClosureMembers is the record's lineage plus its
// proof's closure.
func authorityDispositionClosureMembers(record CompactReclaimRecord) map[string]bool {
	members := map[string]bool{record.LineageID: true}
	if record.AuthorityDisposition != nil {
		for _, member := range record.AuthorityDisposition.Closure {
			members[member] = true
		}
	}
	return members
}

// readBackAuthorityDisposition inspects the retained graph after the
// quarantine committed and refuses any trace of a disposed member or any
// diagnostic the plan never scoped.
func readBackAuthorityDisposition(ctx context.Context, root string, record CompactReclaimRecord, retainedDiagnostics map[string]string) (CompactReclaimRecord, error) {
	quoted := pathquote.Quote(root)
	if record.Status != CompactReclaimCommitted {
		return record, fmt.Errorf("authority disposition execution refused: readback observed a non-committed record; run `lsh review inspect-authority --cwd %s` and escalate the report", quoted)
	}
	report, err := InspectCompactRecoveryEdges(ctx, root)
	if err != nil {
		return record, fmt.Errorf("authority disposition readback: %w", err)
	}
	members := authorityDispositionClosureMembers(record)
	for _, diagnostic := range report.EntryDiagnostics {
		if members[diagnostic.LineageID] {
			return record, fmt.Errorf("authority disposition execution refused: retained graph still carries a %q diagnostic for quarantined closure member %q; run `lsh review inspect-authority --cwd %s` and escalate the report", diagnostic.Problem, diagnostic.LineageID, quoted)
		}
		if problem, ok := retainedDiagnostics[diagnostic.LineageID]; !ok || problem != diagnostic.Problem {
			return record, fmt.Errorf("authority disposition execution refused: retained-graph readback observed %q diagnostic on %q, which the disposed plan never scoped; run `lsh review inspect-authority --cwd %s` and escalate the report", diagnostic.Problem, diagnostic.LineageID, quoted)
		}
	}
	for _, edge := range report.Edges {
		for _, lineage := range []string{edge.PredecessorLineageID, edge.SuccessorLineageID} {
			if members[lineage] {
				return record, fmt.Errorf("authority disposition execution refused: retained graph still references quarantined closure member %q; run `lsh review inspect-authority --cwd %s` and escalate the report", lineage, quoted)
			}
		}
	}
	return record, nil
}

// loadCompactRecoveryRecordsUnderMaintenanceHold loads every store entry
// without the per-entry shared lock; the caller holds the exclusive
// maintenance lock.
func loadCompactRecoveryRecordsUnderMaintenanceHold(ctx context.Context, repo string) (CompactRecoveryInspectionReport, map[string]CompactRecord, error) {
	report := CompactRecoveryInspectionReport{
		Complete: true, Valid: true, Edges: []CompactRecoveryEdgeInspection{}, EntryDiagnostics: []CompactRecoveryEntryDiagnostic{},
		historical: map[string]historicalCompactForensicRecord{},
	}
	records := map[string]CompactRecord{}
	base, root, err := reviewAuthorityRoot(ctx, repo)
	if err != nil {
		return report, records, err
	}
	if err := ensureNoPreparedCompactBatchReconciliation(base); err != nil {
		return report, records, err
	}
	versionRoot := filepath.Join(base, "v2")
	entries, err := os.ReadDir(versionRoot)
	if os.IsNotExist(err) {
		return report, records, nil
	}
	if err != nil {
		return report, records, fmt.Errorf("inspect compact authority v2 root: %w", err)
	}
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return report, records, err
		}
		name := entry.Name()
		if !entry.IsDir() {
			if name != "LOCK" {
				report.EntryDiagnostics = append(report.EntryDiagnostics, CompactRecoveryEntryDiagnostic{LineageID: name, Problem: compactInspectionEntryUnexpected})
			}
			continue
		}
		report.Totals.CompactEntries++
		store := CompactStore{
			Dir: filepath.Join(versionRoot, name), lineageID: name, repo: root,
			lockPath: filepath.Join(versionRoot, "LOCK"), maintenanceLockPath: compactMaintenanceLockPath(base),
		}
		record, err := store.loadCompactRecordLocked()
		if err != nil {
			if payload, readErr := os.ReadFile(store.StatePath()); readErr == nil {
				if historical, ok := forensicHistoricalCompactRecord(payload, name); ok {
					report.historical[name] = historical
				}
			}
			report.EntryDiagnostics = append(report.EntryDiagnostics, CompactRecoveryEntryDiagnostic{LineageID: name, Problem: compactRecoveryEntryProblem(err)})
			continue
		}
		report.Totals.LoadedEntries++
		records[record.State.LineageID] = record
	}
	report, err = inspectCompactRecoveryRecordSet(ctx, records, report)
	return report, records, err
}
