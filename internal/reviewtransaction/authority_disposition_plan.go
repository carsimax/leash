package reviewtransaction

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// Disposition record identities and the anomaly classes a plan can close.
const (
	AuthorityDispositionPlanSchema            = "lsh.review-authority-disposition-plan/v1"
	AuthorityDispositionProofSchema           = "lsh.review-authority-disposition-proof/v1"
	AuthorityDispositionClosureManifestSchema = "lsh.review-authority-disposition-closure-manifest/v1"

	authorityDispositionAuthorizationSchema = "lsh.review-disposition-authorization/v1"
	// AuthorityDispositionAuthorizationSchema is the first line of the
	// maintainer authorization for a disposition plan.
	AuthorityDispositionAuthorizationSchema = authorityDispositionAuthorizationSchema

	compactContentMismatchedRecoveryAuthorizationClass = "content_mismatched_recovery_authorization"
	compactHistoricalSnapshotIdentityClass             = "retired_compact_snapshot_identity"
	RejectedValidatorDispositionClass                  = "rejected_targeted_validator_terminal"
)

const (
	adPlanDigestDomain        = "lsh.review-disposition-plan-digest/v1"
	adInventoryRevisionDomain = "lsh.review-authority-inventory-revision/v1"
	adRejectedValidatorFailed = "failed"
)

// refusal:by-design human-authority: the anomaly is not one closed class, so only a maintainer's diagnosis can decide its disposition
var errAuthorityDispositionPlanNotDerivable = errors.New("authority disposition plan refused: anomaly classification is not closed")

// AuthorityDispositionPlan is a digest-bound plan to quarantine one closed
// class of authority anomaly.
type AuthorityDispositionPlan struct {
	Schema                     string                        `json:"schema"`
	RepositoryBinding          string                        `json:"repository_id"`
	AuthorityInventoryRevision string                        `json:"authority_inventory_revision"`
	AnomalyClass               string                        `json:"anomaly_class"`
	Selector                   *AuthorityDispositionSelector `json:"selector,omitempty"`
	SeedSet                    []string                      `json:"ordered_seed_set"`
	Closure                    []string                      `json:"ordered_closure"`
	ExpectedRevisions          map[string]string             `json:"expected_revisions"`
	PlanDigest                 string                        `json:"plan_digest"`
	Actor                      string                        `json:"actor"`
	Reason                     string                        `json:"reason"`
	Authorization              string                        `json:"authorization"`
}

// AuthorityDispositionSelector names one anomaly exactly. A selector with
// only successor fields names a single entry.
type AuthorityDispositionSelector struct {
	PredecessorLineageID        string `json:"predecessor_lineage_id"`
	PredecessorExpectedRevision string `json:"predecessor_expected_revision"`
	SuccessorLineageID          string `json:"successor_lineage_id"`
	SuccessorExpectedRevision   string `json:"successor_expected_revision"`
}

// adPlanDigestInput is the digested part of a plan, in its field order.
type adPlanDigestInput struct {
	Schema                     string                        `json:"schema"`
	RepositoryBinding          string                        `json:"repository_id"`
	AuthorityInventoryRevision string                        `json:"authority_inventory_revision"`
	AnomalyClass               string                        `json:"anomaly_class"`
	Selector                   *AuthorityDispositionSelector `json:"selector,omitempty"`
	SeedSet                    []string                      `json:"ordered_seed_set"`
	Closure                    []string                      `json:"ordered_closure"`
	ExpectedRevisions          map[string]string             `json:"expected_revisions"`
}

// authorityDispositionDigest is the domain-separated digest of value's JSON.
func authorityDispositionDigest(domain string, value any) (string, error) {
	payload, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	hash := sha256.New()
	hash.Write([]byte(domain))
	hash.Write([]byte{0})
	hash.Write(payload)
	return "sha256:" + hex.EncodeToString(hash.Sum(nil)), nil
}

// authorityDispositionPlanDigest digests everything but the digest itself,
// the actor, the reason and the authorization.
func authorityDispositionPlanDigest(plan AuthorityDispositionPlan) (string, error) {
	return authorityDispositionDigest(adPlanDigestDomain, adPlanDigestInput{
		Schema: plan.Schema, RepositoryBinding: plan.RepositoryBinding, AuthorityInventoryRevision: plan.AuthorityInventoryRevision,
		AnomalyClass: plan.AnomalyClass, Selector: plan.Selector, SeedSet: plan.SeedSet, Closure: plan.Closure,
		ExpectedRevisions: plan.ExpectedRevisions,
	})
}

// authorityInventoryRevision digests the revision of every loaded record
// and the raw digest of every historical entry; a historical entry wins over
// a loaded record of the same lineage.
func authorityInventoryRevision(records map[string]CompactRecord, historical map[string]historicalCompactForensicRecord) (string, error) {
	inventory := make(map[string]string, len(records)+len(historical))
	for lineage, record := range records {
		inventory[lineage] = record.Revision
	}
	for lineage, entry := range historical {
		inventory[lineage] = entry.RawDigest
	}
	return authorityDispositionDigest(adInventoryRevisionDomain, inventory)
}

// authorityDispositionAuthorizationBinding is the exact text a maintainer
// supplies to authorize plan.
func authorityDispositionAuthorizationBinding(plan AuthorityDispositionPlan) string {
	return strings.Join([]string{
		authorityDispositionAuthorizationSchema,
		"schema=" + plan.Schema,
		"repository=" + plan.RepositoryBinding,
		"class=" + plan.AnomalyClass,
		"plan_digest=" + plan.PlanDigest,
		"inventory_revision=" + plan.AuthorityInventoryRevision,
		"actor=" + plan.Actor,
		"reason=" + plan.Reason,
	}, "\n")
}

// validateAuthorityDispositionAuthorization checks the plan against the
// caller's inventory revision and its authorization text.
func validateAuthorityDispositionAuthorization(plan AuthorityDispositionPlan, callerAuthorityInventoryRevision string) error {
	if plan.AuthorityInventoryRevision != callerAuthorityInventoryRevision {
		return fmt.Errorf("%w: authority inventory revision drifted from %q to %q", ErrConcurrentUpdate, plan.AuthorityInventoryRevision, callerAuthorityInventoryRevision)
	}
	if plan.Authorization != authorityDispositionAuthorizationBinding(plan) {
		// refusal:by-design human-authority: only the maintainer can issue an authorization bound to this plan
		return errors.New("authority disposition plan refused: authorization does not bind to plan_digest and authority_inventory_revision")
	}
	return nil
}

// authorityDispositionClosure is the post-order walk of seed's successors,
// children in sorted order; the seed is always last.
func authorityDispositionClosure(report CompactRecoveryInspectionReport, seed string) []string {
	children := map[string][]string{}
	for _, edge := range report.Edges {
		children[edge.PredecessorLineageID] = append(children[edge.PredecessorLineageID], edge.SuccessorLineageID)
	}
	for lineage := range children {
		slices.Sort(children[lineage])
	}
	visited := map[string]bool{}
	closure := []string{}
	var walk func(string)
	walk = func(lineage string) {
		visited[lineage] = true
		for _, child := range children[lineage] {
			if !visited[child] {
				walk(child)
			}
		}
		closure = append(closure, lineage)
	}
	walk(seed)
	return closure
}

// authorityDispositionSelectors lists one selector per invalid edge between
// two loaded records whose classification is the content-mismatch class.
func authorityDispositionSelectors(report CompactRecoveryInspectionReport, records map[string]CompactRecord) ([]AuthorityDispositionSelector, error) {
	selectors := []AuthorityDispositionSelector{}
	for _, edge := range report.Edges {
		if edge.Valid {
			continue
		}
		predecessor, foundPredecessor := records[edge.PredecessorLineageID]
		successor, foundSuccessor := records[edge.SuccessorLineageID]
		if !foundPredecessor || !foundSuccessor {
			continue
		}
		if classifyCompactRecoveryEdgeAnomalies(predecessor, successor).DispositionClass != compactContentMismatchedRecoveryAuthorizationClass {
			continue
		}
		selectors = append(selectors, AuthorityDispositionSelector{
			PredecessorLineageID: edge.PredecessorLineageID, PredecessorExpectedRevision: predecessor.Revision,
			SuccessorLineageID: edge.SuccessorLineageID, SuccessorExpectedRevision: successor.Revision,
		})
	}
	adSortSelectors(selectors)
	return selectors, nil
}

func adSortSelectors(selectors []AuthorityDispositionSelector) {
	slices.SortStableFunc(selectors, func(left, right AuthorityDispositionSelector) int {
		return cmp.Or(cmp.Compare(left.PredecessorLineageID, right.PredecessorLineageID),
			cmp.Compare(left.SuccessorLineageID, right.SuccessorLineageID))
	})
}

// isHistoricalDispositionSelector reports a successor-only selector.
func isHistoricalDispositionSelector(selector AuthorityDispositionSelector) bool {
	return selector.PredecessorLineageID == "" && selector.PredecessorExpectedRevision == "" && selector.SuccessorLineageID != ""
}

// historicalDispositionSelectors lists one selector per historical entry.
func historicalDispositionSelectors(report CompactRecoveryInspectionReport) []AuthorityDispositionSelector {
	selectors := []AuthorityDispositionSelector{}
	for lineage, entry := range report.historical {
		selectors = append(selectors, AuthorityDispositionSelector{SuccessorLineageID: lineage, SuccessorExpectedRevision: entry.RawDigest})
	}
	slices.SortFunc(selectors, func(left, right AuthorityDispositionSelector) int {
		return cmp.Compare(left.SuccessorLineageID, right.SuccessorLineageID)
	})
	return selectors
}

// historicalAuthorityDispositionPlanRecord returns the single historical
// entry when it is the only anomaly in the report.
func historicalAuthorityDispositionPlanRecord(report CompactRecoveryInspectionReport) (string, historicalCompactForensicRecord, bool) {
	if len(report.historical) != 1 || len(report.EntryDiagnostics) != 1 {
		return "", historicalCompactForensicRecord{}, false
	}
	for lineage, entry := range report.historical {
		diagnostic := report.EntryDiagnostics[0]
		if diagnostic.LineageID != lineage || diagnostic.Problem != compactInspectionEntryOutdated || historicalLineageEdgeReferenced(report, lineage) {
			return "", historicalCompactForensicRecord{}, false
		}
		return lineage, entry, true
	}
	return "", historicalCompactForensicRecord{}, false
}

// adNotDerivable refuses a plan because the anomaly is not one closed class.
func adNotDerivable(format string, args ...any) error {
	return fmt.Errorf("%w: %s", errAuthorityDispositionPlanNotDerivable, fmt.Sprintf(format, args...))
}

// adDrift reports that the store no longer matches what was inspected.
func adDrift(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrConcurrentUpdate, fmt.Sprintf(format, args...))
}

// adSingleEntryPlan builds a digest-set plan whose seed and closure are the
// single lineage.
func adSingleEntryPlan(report CompactRecoveryInspectionReport, records map[string]CompactRecord, binding, actor, reason, class string,
	selector *AuthorityDispositionSelector, lineage, revision string) (AuthorityDispositionPlan, error) {
	return adBuildPlan(report, records, binding, actor, reason, class, selector, []string{lineage}, map[string]string{lineage: revision})
}

// adBuildPlan assembles a plan with its inventory revision and digest.
func adBuildPlan(report CompactRecoveryInspectionReport, records map[string]CompactRecord, binding, actor, reason, class string,
	selector *AuthorityDispositionSelector, closure []string, expected map[string]string) (AuthorityDispositionPlan, error) {
	inventory, err := authorityInventoryRevision(records, report.historical)
	if err != nil {
		return AuthorityDispositionPlan{}, err
	}
	plan := AuthorityDispositionPlan{
		Schema: AuthorityDispositionPlanSchema, RepositoryBinding: binding, AuthorityInventoryRevision: inventory,
		AnomalyClass: class, Selector: selector, SeedSet: []string{closure[len(closure)-1]}, Closure: closure,
		ExpectedRevisions: expected, Actor: actor, Reason: reason,
	}
	if plan.PlanDigest, err = authorityDispositionPlanDigest(plan); err != nil {
		return AuthorityDispositionPlan{}, err
	}
	return plan, nil
}

// deriveAuthorityDispositionPlan derives, read-only and deterministically,
// the plan for the one closed anomaly the report carries, or for the exact
// requested selector.
func deriveAuthorityDispositionPlan(report CompactRecoveryInspectionReport, records map[string]CompactRecord, binding, actor, reason string, requested ...AuthorityDispositionSelector) (AuthorityDispositionPlan, error) {
	actor, reason = strings.TrimSpace(actor), strings.TrimSpace(reason)
	if len(requested) > 1 {
		return AuthorityDispositionPlan{}, adNotDerivable("multiple exact content-mismatch selectors supplied")
	}
	if len(requested) == 1 && isHistoricalDispositionSelector(requested[0]) {
		if _, loaded := records[requested[0].SuccessorLineageID]; loaded {
			return rejectedValidatorDispositionPlanForSelector(report, records, binding, actor, reason, requested[0])
		}
		return historicalDispositionPlanForSelector(report, records, binding, actor, reason, requested[0])
	}
	edges, err := authorityDispositionSelectors(report, records)
	if err != nil {
		return AuthorityDispositionPlan{}, err
	}
	if len(requested) == 0 && len(edges) == 0 {
		if lineage, entry, ok := historicalAuthorityDispositionPlanRecord(report); ok {
			return adSingleEntryPlan(report, records, binding, actor, reason, compactHistoricalSnapshotIdentityClass, nil, lineage, entry.RawDigest)
		}
	}
	var selector AuthorityDispositionSelector
	var requestedSelector *AuthorityDispositionSelector
	if len(requested) == 1 {
		if !slices.Contains(edges, requested[0]) {
			return AuthorityDispositionPlan{}, adDrift("exact content-mismatch selector no longer matches the inspected graph")
		}
		selector = requested[0]
		requestedSelector = &selector
	} else {
		if len(edges) != 1 {
			return AuthorityDispositionPlan{}, adNotDerivable("found %d closed content-mismatch edge(s), want exactly 1 or an exact selector", len(edges))
		}
		selector = edges[0]
	}
	closure := authorityDispositionClosure(report, selector.SuccessorLineageID)
	for _, diagnostic := range report.EntryDiagnostics {
		if slices.Contains(closure, diagnostic.LineageID) {
			return AuthorityDispositionPlan{}, adNotDerivable("inspection carries %q diagnostic for closure member %q", diagnostic.Problem, diagnostic.LineageID)
		}
	}
	expected := make(map[string]string, len(closure))
	for _, member := range closure {
		record, ok := records[member]
		if !ok {
			return AuthorityDispositionPlan{}, adNotDerivable("closure member %q has no loaded record", member)
		}
		expected[member] = record.Revision
	}
	return adBuildPlan(report, records, binding, actor, reason, compactContentMismatchedRecoveryAuthorizationClass, requestedSelector, closure, expected)
}

// historicalDispositionPlanForSelector plans the quarantine of the single
// outdated historical entry the selector names.
func historicalDispositionPlanForSelector(report CompactRecoveryInspectionReport, records map[string]CompactRecord, binding, actor, reason string, selector AuthorityDispositionSelector) (AuthorityDispositionPlan, error) {
	lineage := selector.SuccessorLineageID
	entry, historical := report.historical[lineage]
	if !historical {
		for _, diagnostic := range report.EntryDiagnostics {
			if diagnostic.LineageID == lineage && diagnostic.Problem != compactInspectionEntryOutdated {
				return AuthorityDispositionPlan{}, adNotDerivable("exact historical selector names %s entry %q; only an outdated historical entry admits this plan", diagnostic.Problem, lineage)
			}
		}
		if _, loaded := records[lineage]; loaded {
			return AuthorityDispositionPlan{}, adNotDerivable("exact historical selector names loadable operational authority %q; this plan is scoped to outdated historical entries", lineage)
		}
		return AuthorityDispositionPlan{}, adNotDerivable("exact historical selector names lineage %q, which carries no authority entry in this store", lineage)
	}
	if selector.SuccessorExpectedRevision != entry.RawDigest {
		return AuthorityDispositionPlan{}, adDrift("exact historical selector no longer matches the inspected entry %q", lineage)
	}
	for _, edge := range report.Edges {
		if edge.PredecessorLineageID == lineage || edge.SuccessorLineageID == lineage {
			return AuthorityDispositionPlan{}, adNotDerivable("exact historical selector names entry %q, which retained recovery edge %s -> %s still references; resolve that edge before any per-entry disposition",
				lineage, edge.PredecessorLineageID, edge.SuccessorLineageID)
		}
	}
	return adSingleEntryPlan(report, records, binding, actor, reason, compactHistoricalSnapshotIdentityClass, &selector, lineage, entry.RawDigest)
}

// rejectedValidatorDispositionPlanForSelector plans the quarantine of one
// isolated, consumed escalation whose targeted validator rejected the fix.
func rejectedValidatorDispositionPlanForSelector(report CompactRecoveryInspectionReport, records map[string]CompactRecord, binding, actor, reason string, selector AuthorityDispositionSelector) (AuthorityDispositionPlan, error) {
	lineage := selector.SuccessorLineageID
	record, loaded := records[lineage]
	if !loaded || !report.Complete || len(report.EntryDiagnostics) > 0 {
		return AuthorityDispositionPlan{}, adNotDerivable("rejected-validator disposition of %q requires complete canonical authority", lineage)
	}
	if record.Revision != selector.SuccessorExpectedRevision {
		return AuthorityDispositionPlan{}, adDrift("exact rejected-validator selector no longer matches %q", lineage)
	}
	state := record.State
	if state.State != StateEscalated || !state.CorrectionAttemptConsumed() || state.Recovery != nil {
		return AuthorityDispositionPlan{}, adNotDerivable("selected authority %q is not an isolated consumed rejected-validator terminal", lineage)
	}
	for _, edge := range report.Edges {
		if edge.PredecessorLineageID == lineage || edge.SuccessorLineageID == lineage {
			return AuthorityDispositionPlan{}, adNotDerivable("rejected-validator authority %q has a retained recovery dependency", lineage)
		}
	}
	request, err := RebuildAdmittedTargetedValidationRequest(state, state.CapturePhaseRevision)
	if err != nil {
		return AuthorityDispositionPlan{}, adNotDerivable("rejected-validator request of %q is not canonical: %v", lineage, err)
	}
	if !adRejectedVerdict(state, request) {
		return AuthorityDispositionPlan{}, adNotDerivable("selected authority %q has no canonical rejected-validator verdict", lineage)
	}
	return adSingleEntryPlan(report, records, binding, actor, reason, RejectedValidatorDispositionClass, &selector, lineage, record.Revision)
}

// adRejectedVerdict reports an admitted targeted-validator result for the
// request whose outcome is failed.
func adRejectedVerdict(state CompactState, request TargetedValidationRequest) bool {
	raw, found := state.AdmittedRoleResult(CompactRoleTargetedValidator, state.CapturePhaseRevision, request.CorrectionTargetIdentity, request.RequestHash)
	if !found {
		return false
	}
	value, err := decodeCompactAdmittedTargetedValidatorValue(raw)
	return err == nil && value.Outcome == adRejectedValidatorFailed
}

// deriveAuthorityDispositionPlanAtRepo derives the plan for the repository
// containing repo with the package's read-only loader.
func deriveAuthorityDispositionPlanAtRepo(ctx context.Context, repo, actor, reason string, requested ...AuthorityDispositionSelector) (AuthorityDispositionPlan, error) {
	root, err := (SnapshotBuilder{Repo: repo}).ResolveRepositoryRoot(ctx)
	if err != nil {
		return AuthorityDispositionPlan{}, err
	}
	_, binding, err := authorityRepairRoot(root)
	if err != nil {
		return AuthorityDispositionPlan{}, err
	}
	report, records, err := loadCompactRecoveryRecords(ctx, root)
	if err != nil {
		return AuthorityDispositionPlan{}, err
	}
	return deriveAuthorityDispositionPlan(report, records, binding, actor, reason, requested...)
}

// DeriveAuthorityDispositionPlanAtRepo is the exported plan derivation.
func DeriveAuthorityDispositionPlanAtRepo(ctx context.Context, repo, actor, reason string, requested ...AuthorityDispositionSelector) (AuthorityDispositionPlan, error) {
	return deriveAuthorityDispositionPlanAtRepo(ctx, repo, actor, reason, requested...)
}

// ListAuthorityDispositionSelectorsAtRepo lists every exact selector an
// operator can choose from: content-mismatch edges, historical entries, and
// rejected-validator terminals.
func ListAuthorityDispositionSelectorsAtRepo(ctx context.Context, repo string) ([]AuthorityDispositionSelector, error) {
	root, err := (SnapshotBuilder{Repo: repo}).ResolveRepositoryRoot(ctx)
	if err != nil {
		return nil, err
	}
	report, records, err := loadCompactRecoveryRecords(ctx, root)
	if err != nil {
		return nil, err
	}
	selectors, err := authorityDispositionSelectors(report, records)
	if err != nil {
		return nil, err
	}
	selectors = append(selectors, historicalDispositionSelectors(report)...)
	_, binding, err := authorityRepairRoot(root)
	if err != nil {
		return nil, err
	}
	for lineage, record := range records {
		candidate := AuthorityDispositionSelector{SuccessorLineageID: lineage, SuccessorExpectedRevision: record.Revision}
		if _, err := rejectedValidatorDispositionPlanForSelector(report, records, binding, "", "", candidate); err == nil {
			selectors = append(selectors, candidate)
		}
	}
	adSortSelectors(selectors)
	return selectors, nil
}
