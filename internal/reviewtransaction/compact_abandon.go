package reviewtransaction

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// CompactAbandonAuthorizationSchema names the only maintainer authorization
// binding an abandonment accepts.
const CompactAbandonAuthorizationSchema = "lsh.review-abandon-authorization/v2"

// compactLegacyAbandonAuthorizationSchema is the retired binding prefix; a
// request carrying it is refused with the V2 text to sign instead.
const compactLegacyAbandonAuthorizationSchema = "lsh.review-abandon-authorization/v1"

// compactAbandonUnavailable stands in for a revision or snapshot identity that
// cannot be read from the entry being abandoned.
const compactAbandonUnavailable = "unavailable"

// The reasons an abandonment may record.
const (
	CompactAbandonReasonOperatorDisposition = "operator_disposition"
	CompactAbandonReasonRetiredSchema       = "retired_schema"
)

// CompactAbandonRequest asks to declare one compact lineage lost.
type CompactAbandonRequest struct {
	LineageID               string
	ExpectedRevision        string
	Reason                  string
	Actor                   string
	MaintainerAuthorization string
	AbandonedAt             time.Time
}

// CompactAbandonResult carries the requested lineage's reclaim record and the
// records of every recovery successor that moved with it.
type CompactAbandonResult struct {
	CompactReclaimRecord
	Cascaded []CompactReclaimRecord
}

// CompactDiscardedWorkSummary describes the reviewer work an abandonment
// throws away.
type CompactDiscardedWorkSummary struct {
	CapturedLensResults []string `json:"captured_lens_results"`
	FindingsPresent     bool     `json:"findings_present"`
	Unverifiable        bool     `json:"unverifiable,omitempty"`
}

// CompactAbandonmentProof is persisted in a reclaim record for every entry an
// abandonment moves.
type CompactAbandonmentProof struct {
	Schema               string                      `json:"schema"`
	LineageID            string                      `json:"lineage_id"`
	Revision             string                      `json:"revision"`
	SnapshotIdentity     string                      `json:"snapshot_identity"`
	DiscardedWork        CompactDiscardedWorkSummary `json:"discarded_work"`
	AuthorizationBinding string                      `json:"authorization_binding,omitempty"`
}

// CompactPristineAbandonmentProof is kept only so older reclaim records still
// decode; nothing writes it any more.
type CompactPristineAbandonmentProof struct {
	LineageID          string `json:"lineage_id"`
	Revision           string `json:"revision"`
	SnapshotIdentity   string `json:"snapshot_identity"`
	State              State  `json:"state"`
	InvalidationReason string `json:"invalidation_reason,omitempty"`
}

// CompactIncompleteAbandonmentProof is kept only so older reclaim records
// still decode; nothing writes it any more.
type CompactIncompleteAbandonmentProof struct {
	LineageID        string   `json:"lineage_id"`
	Revision         string   `json:"revision"`
	SnapshotIdentity string   `json:"snapshot_identity"`
	CapturedLenses   []string `json:"captured_lenses"`
	UncapturedLenses []string `json:"uncaptured_lenses"`
}

// CompactAbandonEligibility is the read-only answer to "could this lineage be
// abandoned now, and what would the operator have to sign".
type CompactAbandonEligibility struct {
	Eligible         bool
	Revision         string
	SnapshotIdentity string
	DiscardedWork    CompactDiscardedWorkSummary
	Cascade          []string
	suffix           string
}

// Authorization renders the exact binding an abandonment of lineage by actor
// for reason would have to carry.
func (eligibility CompactAbandonEligibility) Authorization(lineage, actor, reason string) string {
	return compactAbandonAuthorizationBindingV2(lineage, eligibility.Revision, eligibility.SnapshotIdentity, actor, reason, eligibility.DiscardedWork) + eligibility.suffix
}

// RenderCompactAbandonAuthorization renders the V2 binding without any cascade
// lines.
func RenderCompactAbandonAuthorization(lineage, revision, snapshotIdentity, actor, reason string, discarded CompactDiscardedWorkSummary) string {
	return compactAbandonAuthorizationBindingV2(lineage, revision, snapshotIdentity, actor, reason, discarded)
}

func compactAbandonAuthorizationBindingV2(lineage, revision, snapshotIdentity, actor, reason string, discarded CompactDiscardedWorkSummary) string {
	lines := []string{
		CompactAbandonAuthorizationSchema,
		"lineage=" + lineage,
		"revision=" + revision,
		"snapshot_identity=" + snapshotIdentity,
		"reason=" + reason,
		"captured_lens_results=" + strings.Join(discarded.CapturedLensResults, ","),
		fmt.Sprintf("findings_present=%t", discarded.FindingsPresent),
		"actor=" + strings.TrimSpace(actor),
	}
	if discarded.Unverifiable {
		lines = append(lines, "discarded_work=unverifiable")
	}
	return strings.Join(lines, "\n")
}

func compactAbandonV2Rerun(repo, lineage, revision, actor, reason, binding string) string {
	return fmt.Sprintf("Re-run `lsh review abandon --cwd %q --lineage %q --expected-revision %q --reason %q --actor %q --maintainer-authorization <the exact binding below>` using schema lsh.review-abandon-authorization/v2:\n%s",
		repo, lineage, revision, reason, strings.TrimSpace(actor), binding)
}

func validCompactAbandonReason(reason string) bool {
	return reason == CompactAbandonReasonOperatorDisposition || reason == CompactAbandonReasonRetiredSchema
}

// compactAbandonStep is one entry the abandonment moves into quarantine.
type compactAbandonStep struct {
	lineage string
	dir     string
	primary bool
	residue []string
	proof   CompactAbandonmentProof
}

// compactAbandonPlan is everything an abandonment decided before it mutates.
type compactAbandonPlan struct {
	revision  string
	snapshot  string
	discarded CompactDiscardedWorkSummary
	steps     []compactAbandonStep
	cascade   []string
	suffix    string
}

func ttUnverifiableDiscardedWork() CompactDiscardedWorkSummary {
	return CompactDiscardedWorkSummary{CapturedLensResults: []string{}, Unverifiable: true}
}

// InspectCompactPristineAbandonment reports, without locking or writing,
// whether lineage could be abandoned and what binding it would need.
func InspectCompactPristineAbandonment(ctx context.Context, repo, lineage string) (CompactAbandonEligibility, error) {
	if err := ctx.Err(); err != nil {
		return CompactAbandonEligibility{}, err
	}
	if validateLineageID(lineage) != nil {
		return CompactAbandonEligibility{}, nil
	}
	base, _, err := reviewAuthorityRoot(ctx, repo)
	if err != nil {
		return CompactAbandonEligibility{}, err
	}
	if _, err := os.Lstat(filepath.Join(base, "v2", lineage)); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return CompactAbandonEligibility{}, nil
		}
		return CompactAbandonEligibility{}, fmt.Errorf("inspect abandon target: %w", err)
	}
	plan, err := planCompactAbandon(ctx, repo, base, lineage, true)
	if err != nil {
		return CompactAbandonEligibility{}, err
	}
	return CompactAbandonEligibility{
		Eligible:         true,
		Revision:         plan.revision,
		SnapshotIdentity: plan.snapshot,
		DiscardedWork:    plan.discarded,
		Cascade:          plan.cascade,
		suffix:           plan.suffix,
	}, nil
}

// compactAbandonDiscardedWork never fails on its own account: a summary that
// cannot be derived is reported as unverifiable. Only cancellation surfaces.
func compactAbandonDiscardedWork(ctx context.Context, store CompactStore, record CompactRecord) (CompactDiscardedWorkSummary, error) {
	if err := ctx.Err(); err != nil {
		return CompactDiscardedWorkSummary{}, err
	}
	summary, err := compactDiscardedWorkSummary(ctx, store, record)
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return CompactDiscardedWorkSummary{}, ctxErr
		}
		return ttUnverifiableDiscardedWork(), nil
	}
	return summary, nil
}

// compactDiscardedWorkSummary lists the captured lens results of a record and
// re-proves each of them against the frozen reviewer context.
func compactDiscardedWorkSummary(ctx context.Context, store CompactStore, record CompactRecord) (CompactDiscardedWorkSummary, error) {
	view, err := record.State.CompactReviewView()
	if err != nil {
		return CompactDiscardedWorkSummary{}, fmt.Errorf("derive admitted discarded work: %w", err)
	}
	captured := []string{}
	for _, admitted := range record.State.AdmittedRoleResults {
		if record.State.IsAccountingOnlyAdmittedRoleResult(admitted) || admitted.Role != CompactRoleLens {
			continue
		}
		captured = append(captured, fmt.Sprintf("%02d-%s", admitted.SelectedOrder, admitted.Lens))
	}
	sort.Strings(captured)
	summary := CompactDiscardedWorkSummary{CapturedLensResults: captured, FindingsPresent: len(view.Findings) > 0}
	if len(captured) == 0 {
		return summary, nil
	}
	if store.repo == "" {
		return CompactDiscardedWorkSummary{}, errors.New("reviewer result store has no repository") // refusal:by-design world-action: a store built without its repository is a programming error; the exit is fixing the caller
	}
	frozen, err := SnapshotBuilder{Repo: store.repo}.FrozenCandidateContext(ctx, record.State.InitialSnapshot)
	if err != nil {
		return CompactDiscardedWorkSummary{}, fmt.Errorf("derive frozen reviewer context: %w", err)
	}
	for _, admitted := range record.State.AdmittedRoleResults {
		if admitted.Role != CompactRoleLens {
			continue
		}
		if err := ttVerifyAdmittedLensResult(ctx, record.State, admitted, frozen); err != nil {
			return CompactDiscardedWorkSummary{}, err
		}
	}
	return summary, nil
}

func ttVerifyAdmittedLensResult(ctx context.Context, state CompactState, admitted CompactAdmittedRoleResult, frozen FrozenCandidateContext) error {
	canonical, err := canonicalCompactRoleValue(admitted.Value)
	if err != nil || compactPreservedPayloadDigest(append(append([]byte{}, canonical...), '\n')) != admitted.ArtifactDigest {
		return errors.New("admitted reviewer record value is invalid") // refusal:by-design world-action: the stored bytes disagree with their digest; the exit is inspecting the store, not a command
	}
	var envelope compactAdmittedReviewerResult
	decoder := json.NewDecoder(bytes.NewReader(canonical))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&envelope); err != nil || !ttDecoderExhausted(decoder) {
		return errors.New("decode admitted reviewer record value") // refusal:by-design world-action: the stored envelope does not decode; the exit is inspecting the store, not a command
	}
	expected, err := NewArtifactSubject(state, admitted.CapturePhaseRevision, frozen, admitted.Lens, admitted.SelectedOrder, envelope.Subject.CorrectionTargetIdentity)
	if err != nil || envelope.Schema != AdmittedReviewerResultSchema || envelope.Subject != expected ||
		envelope.Admission.Validate(expected, append(append([]byte{}, envelope.Result...), '\n')) != nil {
		return errors.New("admit captured reviewer record value") // refusal:by-design world-action: the captured result no longer binds to its subject; the exit is inspecting the store, not a command
	}
	result, admittedAgain := reAdmitCompactReviewerResult(ctx, envelope, expected, frozen)
	if !admittedAgain || result.ResultHash != admitted.ResultHash {
		return errors.New("admit captured reviewer record value") // refusal:by-design world-action: the captured result cannot be re-admitted; the exit is inspecting the store, not a command
	}
	return nil
}

// ttDecoderExhausted reports whether nothing but whitespace follows the value
// the decoder already read.
func ttDecoderExhausted(decoder *json.Decoder) bool {
	var extra json.RawMessage
	return errors.Is(decoder.Decode(&extra), io.EOF)
}

// planCompactAbandon decides, read-only, which entries an abandonment of
// lineage moves and what each proof says. The caller decides about locks.
func planCompactAbandon(ctx context.Context, repo, base, lineage string, v2Present bool) (compactAbandonPlan, error) {
	plan := compactAbandonPlan{
		revision:  compactAbandonUnavailable,
		snapshot:  compactAbandonUnavailable,
		discarded: ttUnverifiableDiscardedWork(),
	}
	if !v2Present {
		return plan, nil
	}
	scan, err := scanCompactAuthority(ctx, repo)
	if err != nil {
		return compactAbandonPlan{}, err
	}
	var lines []string
	for _, victim := range compactAbandonDescendants(scan.records, lineage) {
		record := scan.records[victim]
		store := scan.stores[victim]
		discarded, err := compactAbandonDiscardedWork(ctx, store, record)
		if err != nil {
			return compactAbandonPlan{}, err
		}
		residue, err := compactAbandonResidue(store.Dir)
		if err != nil {
			return compactAbandonPlan{}, err
		}
		proof := CompactAbandonmentProof{
			Schema:           CompactAbandonAuthorizationSchema,
			LineageID:        victim,
			Revision:         record.Revision,
			SnapshotIdentity: record.State.InitialSnapshot.Identity,
			DiscardedWork:    discarded,
		}
		plan.steps = append(plan.steps, compactAbandonStep{lineage: victim, dir: store.Dir, residue: residue, proof: proof})
		plan.cascade = append(plan.cascade, victim)
		line := fmt.Sprintf("cascade=%s@%s snapshot_identity=%s captured_lens_results=%s findings_present=%t",
			victim, proof.Revision, proof.SnapshotIdentity, strings.Join(discarded.CapturedLensResults, ","), discarded.FindingsPresent)
		if discarded.Unverifiable {
			line += " discarded_work=unverifiable"
		}
		lines = append(lines, line)
	}

	dir := filepath.Join(base, "v2", lineage)
	target := compactAbandonStep{
		lineage: lineage,
		dir:     dir,
		primary: true,
		proof: CompactAbandonmentProof{
			Schema:           CompactAbandonAuthorizationSchema,
			LineageID:        lineage,
			Revision:         compactAbandonUnavailable,
			SnapshotIdentity: compactAbandonUnavailable,
			DiscardedWork:    ttUnverifiableDiscardedWork(),
		},
	}
	store := CompactStore{Dir: dir, lineageID: lineage, repo: repo}
	record, loadErr := store.LoadContext(ctx)
	switch {
	case loadErr == nil:
		discarded, err := compactAbandonDiscardedWork(ctx, store, record)
		if err != nil {
			return compactAbandonPlan{}, err
		}
		target.proof.Revision = record.Revision
		target.proof.SnapshotIdentity = record.State.InitialSnapshot.Identity
		target.proof.DiscardedWork = discarded
	case errors.Is(loadErr, os.ErrNotExist) || !IsCompactAuthorityOperationalFailure(loadErr):
		// The entry moves without being interpreted.
	default:
		return compactAbandonPlan{}, fmt.Errorf("load abandon target: %w", loadErr)
	}
	residue, err := compactAbandonResidue(dir)
	if err != nil {
		return compactAbandonPlan{}, err
	}
	target.residue = residue
	plan.steps = append(plan.steps, target)

	plan.revision = target.proof.Revision
	plan.snapshot = target.proof.SnapshotIdentity
	plan.discarded = target.proof.DiscardedWork

	remaining := scan.records
	for _, step := range plan.steps {
		remaining = compactRecordsWithout(remaining, step.lineage)
	}
	if err := compactAuthorityRemovalRegression(scan.records, remaining); err != nil {
		return compactAbandonPlan{}, fmt.Errorf("review abandon refused: %w", err)
	}
	if len(lines) > 0 {
		plan.suffix = "\n" + strings.Join(lines, "\n")
	}
	return plan, nil
}

// compactAbandonDescendants returns every recovery successor reachable from
// lineage, deepest first and then by name.
func compactAbandonDescendants(records map[string]CompactRecord, lineage string) []string {
	children := map[string][]string{}
	for name, record := range records {
		if record.State.Recovery != nil {
			parent := record.State.Recovery.PredecessorLineageID
			children[parent] = append(children[parent], name)
		}
	}
	for parent := range children {
		sort.Strings(children[parent])
	}
	depth := map[string]int{lineage: 0}
	queue := []string{lineage}
	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]
		for _, child := range children[current] {
			if _, seen := depth[child]; seen {
				continue
			}
			depth[child] = depth[current] + 1
			queue = append(queue, child)
		}
	}
	result := []string{}
	for name := range depth {
		if name != lineage {
			result = append(result, name)
		}
	}
	sort.Slice(result, func(i, j int) bool {
		if depth[result[i]] != depth[result[j]] {
			return depth[result[i]] > depth[result[j]]
		}
		return result[i] < result[j]
	})
	return result
}

func compactAbandonResidue(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if info, statErr := os.Lstat(dir); statErr == nil && !info.IsDir() {
			return []string{}, nil
		}
		return nil, fmt.Errorf("inspect abandon target: %w", err)
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	sort.Strings(names)
	return names, nil
}

func compactAbandonEntryPresent(path string) (bool, error) {
	if _, err := os.Lstat(path); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		return false, fmt.Errorf("inspect abandon target: %w", err)
	}
	return true, nil
}

// AbandonCompactStore declares one compact lineage lost and moves it, with
// every recovery successor, into the audited quarantine. The request must
// carry the exact V2 maintainer authorization binding.
func AbandonCompactStore(ctx context.Context, repo string, request CompactAbandonRequest) (CompactAbandonResult, error) {
	if err := ctx.Err(); err != nil {
		return CompactAbandonResult{}, err
	}
	if err := validateLineageID(request.LineageID); err != nil {
		return CompactAbandonResult{}, err
	}
	if strings.TrimSpace(request.Reason) == "" || strings.TrimSpace(request.Actor) == "" {
		return CompactAbandonResult{}, errors.New("review abandon requires a non-empty reason and actor")
	}
	if strings.TrimSpace(request.ExpectedRevision) == "" {
		return CompactAbandonResult{}, errors.New("review abandon requires the exact current store revision")
	}
	base, _, err := reviewAuthorityRoot(ctx, repo)
	if err != nil {
		return CompactAbandonResult{}, err
	}
	lock, err := acquireStoreLock(filepath.Join(base, "v2", "LOCK"))
	if err != nil {
		return CompactAbandonResult{}, err
	}
	defer func() { _ = lock.release() }()

	lineage := request.LineageID
	present, err := compactAbandonEntryPresent(filepath.Join(base, "v2", lineage))
	if err != nil {
		return CompactAbandonResult{}, err
	}
	if !present {
		record, err := replayCommittedCompactAbandonment(base, request)
		return CompactAbandonResult{CompactReclaimRecord: record}, err
	}
	plan, err := planCompactAbandon(ctx, repo, base, lineage, true)
	if err != nil {
		return CompactAbandonResult{}, err
	}
	if plan.revision != request.ExpectedRevision {
		return CompactAbandonResult{}, fmt.Errorf("%w: expected compact revision %q, current %q", ErrConcurrentUpdate, request.ExpectedRevision, plan.revision)
	}
	binding := compactAbandonAuthorizationBindingV2(lineage, plan.revision, plan.snapshot, request.Actor, request.Reason, plan.discarded) + plan.suffix
	if strings.HasPrefix(request.MaintainerAuthorization, compactLegacyAbandonAuthorizationSchema) {
		resigned := compactAbandonAuthorizationBindingV2(lineage, plan.revision, plan.snapshot, request.Actor, CompactAbandonReasonOperatorDisposition, plan.discarded) + plan.suffix
		// refusal:by-design human-authority: only a maintainer can sign the V2 binding; the text to sign is appended
		return CompactAbandonResult{}, fmt.Errorf("review abandon refused: v1 maintainer authorization is retired. %s",
			compactAbandonV2Rerun(repo, lineage, plan.revision, request.Actor, CompactAbandonReasonOperatorDisposition, resigned))
	}
	if !validCompactAbandonReason(request.Reason) {
		// refusal:by-design human-authority: the maintainer must choose one of the two recorded reasons
		return CompactAbandonResult{}, errors.New(`review abandon requires reason "operator_disposition" or "retired_schema"`)
	}
	if request.MaintainerAuthorization != binding {
		// refusal:by-design human-authority: only a maintainer can sign the exact binding; the text to sign is appended
		return CompactAbandonResult{}, fmt.Errorf("review abandon requires an exact maintainer authorization binding (schema lsh.review-abandon-authorization/v2 over lineage %s@%s, snapshot %s, reason, discarded work, and every entry that moves with it). %s",
			lineage, plan.revision, plan.snapshot, compactAbandonV2Rerun(repo, lineage, plan.revision, request.Actor, request.Reason, binding))
	}

	abandonedAt := request.AbandonedAt
	if abandonedAt.IsZero() {
		abandonedAt = time.Now().UTC()
	}
	records := make([]CompactReclaimRecord, 0, len(plan.steps))
	for _, step := range plan.steps {
		proof := step.proof
		if step.primary && plan.suffix != "" {
			proof.AuthorizationBinding = binding
		}
		record := CompactReclaimRecord{
			Schema:      CompactReclaimRecordSchema,
			Status:      CompactReclaimPrepared,
			LineageID:   step.lineage,
			Reason:      strings.TrimSpace(request.Reason),
			Actor:       strings.TrimSpace(request.Actor),
			ReclaimedAt: abandonedAt.UTC(),
			SourcePath:  step.dir,
			Residue:     step.residue,
			Abandonment: &proof,
		}
		committed, err := quarantineCompactStoreEntry(ctx, base, step.dir, record)
		if err != nil {
			return compactAbandonResult(lineage, base, append(records, committed)), err
		}
		records = append(records, committed)
	}
	return compactAbandonResult(lineage, base, records), nil
}

// compactAbandonResult picks the requested lineage's own record as the
// primary and reports every other record as cascaded.
func compactAbandonResult(lineage, base string, records []CompactReclaimRecord) CompactAbandonResult {
	if len(records) == 0 {
		return CompactAbandonResult{}
	}
	ownSource := filepath.Join(base, "v2", lineage)
	primary := -1
	for index, record := range records {
		if record.LineageID == lineage && record.SourcePath == ownSource {
			primary = index
		}
	}
	if primary < 0 {
		for index, record := range records {
			if record.LineageID == lineage {
				primary = index
			}
		}
	}
	chosen := CompactReclaimRecord{}
	if primary < 0 {
		primary = len(records) - 1
		chosen = records[primary]
		chosen.LineageID = lineage
	} else {
		chosen = records[primary]
	}
	var cascaded []CompactReclaimRecord
	for index, record := range records {
		if index != primary {
			cascaded = append(cascaded, record)
		}
	}
	return CompactAbandonResult{CompactReclaimRecord: chosen, Cascaded: cascaded}
}

// replayCommittedCompactAbandonment finds the committed abandonment that the
// request exactly repeats, so a retried command converges instead of failing.
func replayCommittedCompactAbandonment(base string, request CompactAbandonRequest) (CompactReclaimRecord, error) {
	root := filepath.Join(base, "quarantine")
	entries, err := os.ReadDir(root)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return CompactReclaimRecord{}, fmt.Errorf("inspect quarantine for abandonment replay: %w", err)
	}
	ownSource := filepath.Join(base, "v2", request.LineageID)
	reason := strings.TrimSpace(request.Reason)
	actor := strings.TrimSpace(request.Actor)
	var match CompactReclaimRecord
	found := false
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		payload, err := os.ReadFile(filepath.Join(root, entry.Name(), "reclaim-record.json"))
		if err != nil {
			continue
		}
		var record CompactReclaimRecord
		if json.Unmarshal(payload, &record) != nil {
			continue
		}
		proof := record.Abandonment
		if record.Status != CompactReclaimCommitted || proof == nil || proof.Schema != CompactAbandonAuthorizationSchema ||
			proof.LineageID != request.LineageID || proof.Revision != request.ExpectedRevision ||
			record.Reason != reason || record.Actor != actor {
			continue
		}
		expected := proof.AuthorizationBinding
		if expected == "" {
			expected = compactAbandonAuthorizationBindingV2(proof.LineageID, proof.Revision, proof.SnapshotIdentity, request.Actor, request.Reason, proof.DiscardedWork)
		}
		if expected != request.MaintainerAuthorization {
			continue
		}
		if !found || record.SourcePath == ownSource {
			match = record
			found = true
		}
	}
	if found {
		return match, nil
	}
	// refusal:by-design operator-knowledge: only the operator knows whether an interrupted abandonment left residue to reconcile by hand
	return CompactReclaimRecord{}, fmt.Errorf("review abandon refused: lineage %q holds no review authority entry and no committed abandonment record matches the request; if a prior abandonment was interrupted, the prepared reclaim-record.json under %s locates the moved residue for manual reconciliation",
		request.LineageID, root)
}
