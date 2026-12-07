package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// Go map would sort the keys and decoding into a struct would require this file
// to mirror internal types — the thing it must not do. So a record is decoded
// into an ordered tree that preserves key order and numeric literals verbatim,
// edited in place, and re-emitted with the same rules the product marshals by.
//
// Whether that reproduction is still exact is not assumed: loadStoreRecord
// checks it against the revision the product itself wrote.

type jsonMember struct {
	Key   string
	Value any
}

type jsonObject []jsonMember

type jsonArray []any

func decodeOrderedJSON(payload []byte) (any, error) {
	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.UseNumber()
	value, err := decodeOrderedValue(decoder)
	if err != nil {
		return nil, err
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		return nil, errors.New("more than one JSON value in the record")
	}
	return value, nil
}

func decodeOrderedValue(decoder *json.Decoder) (any, error) {
	token, err := decoder.Token()
	if err != nil {
		return nil, err
	}
	delimiter, isDelimiter := token.(json.Delim)
	if !isDelimiter {
		return token, nil
	}
	switch delimiter {
	case '{':
		object := jsonObject{}
		for decoder.More() {
			keyToken, err := decoder.Token()
			if err != nil {
				return nil, err
			}
			key, ok := keyToken.(string)
			if !ok {
				return nil, errors.New("object key is not a string")
			}
			value, err := decodeOrderedValue(decoder)
			if err != nil {
				return nil, err
			}
			object = append(object, jsonMember{Key: key, Value: value})
		}
		_, err := decoder.Token()
		return object, err
	case '[':
		array := jsonArray{}
		for decoder.More() {
			value, err := decodeOrderedValue(decoder)
			if err != nil {
				return nil, err
			}
			array = append(array, value)
		}
		_, err := decoder.Token()
		return array, err
	}
	return nil, fmt.Errorf("unexpected delimiter %v", delimiter)
}

// encodeOrderedJSON writes the compact form the product hashes: no whitespace,
// declaration order preserved, scalars marshalled by encoding/json itself so
// string escaping is the product's escaping and not an imitation of it.
func encodeOrderedJSON(value any, out *bytes.Buffer) error {
	switch typed := value.(type) {
	case jsonObject:
		out.WriteByte('{')
		for index, member := range typed {
			if index > 0 {
				out.WriteByte(',')
			}
			if err := encodeOrderedJSON(member.Key, out); err != nil {
				return err
			}
			out.WriteByte(':')
			if err := encodeOrderedJSON(member.Value, out); err != nil {
				return err
			}
		}
		out.WriteByte('}')
		return nil
	case jsonArray:
		out.WriteByte('[')
		for index, item := range typed {
			if index > 0 {
				out.WriteByte(',')
			}
			if err := encodeOrderedJSON(item, out); err != nil {
				return err
			}
		}
		out.WriteByte(']')
		return nil
	case json.Number:
		out.WriteString(typed.String())
		return nil
	default:
		encoded, err := json.Marshal(typed)
		if err != nil {
			return err
		}
		out.Write(encoded)
		return nil
	}
}

func orderedMember(value any, key string) (any, bool) {
	object, ok := value.(jsonObject)
	if !ok {
		return nil, false
	}
	for _, member := range object {
		if member.Key == key {
			return member.Value, true
		}
	}
	return nil, false
}

func orderedString(value any, key string) (string, bool) {
	member, ok := orderedMember(value, key)
	if !ok {
		return "", false
	}
	text, ok := member.(string)
	return text, ok
}

func setOrderedMember(value any, key string, next any) bool {
	object, ok := value.(jsonObject)
	if !ok {
		return false
	}
	for index := range object {
		if object[index].Key == key {
			object[index].Value = next
			return true
		}
	}
	return false
}

// storeStatePrefix is the domain separator the product hashes the state under.
// It is part of the persisted format, which is what this axis depends on.
const storeStatePrefix = "lsh.review-state/v2\x00"

// storeRecord is one loaded `review-state.json`, still in the shape it was
// persisted in.
type storeRecord struct {
	path  string
	root  any
	state any
}

// loadStoreRecord reads one record AND proves this file can still reproduce the
// exact bytes the product hashed.
//
// The fidelity check is the load-bearing half. Everything else in this axis
// assumes it can write a store the product will read; the moment the persisted
// marshalling moves, that assumption is false, and a fixture that went ahead
// would write a record the product rejects as a checksum mismatch — a symptom
// that looks nothing like its cause. Failing here, by name, is the whole point.
func loadStoreRecord(path string) (*storeRecord, error) {
	payload, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	root, err := decodeOrderedJSON(payload)
	if err != nil {
		return nil, fmt.Errorf("decode %s: %w", filepath.Base(path), err)
	}
	state, ok := orderedMember(root, "state")
	if !ok {
		return nil, fmt.Errorf("%s carries no state object", filepath.Base(path))
	}
	recorded, ok := orderedString(root, "revision")
	if !ok {
		return nil, fmt.Errorf("%s carries no revision", filepath.Base(path))
	}
	record := &storeRecord{path: path, root: root, state: state}
	derived, err := record.deriveRevision()
	if err != nil {
		return nil, err
	}
	if derived != recorded {
		return nil, fmt.Errorf(
			"this axis can no longer reproduce the product's canonical state bytes: %s records revision %s and re-derives as %s. "+
				"The persisted compact-v2 marshalling has moved, so every fixture in the damaged-store axis is writing bytes the product would refuse. "+
				"Fix the reproduction in axis_damaged_store.go, or delete the axis; do not let it report numbers",
			filepath.Base(path), recorded, derived)
	}
	return record, nil
}

func (r *storeRecord) deriveRevision() (string, error) {
	var buffer bytes.Buffer
	if err := encodeOrderedJSON(r.state, &buffer); err != nil {
		return "", err
	}
	sum := sha256.Sum256(append([]byte(storeStatePrefix), buffer.Bytes()...))
	return "sha256:" + hex.EncodeToString(sum[:]), nil
}

// save re-derives the revision over the edited state and writes the record
// back. The revision has to be recomputed, not preserved: the product verifies
// it on every load, so a record carrying a stale one is a malformed entry — a
// completely different state from the damaged edge these journeys are about.
func (r *storeRecord) save() (string, error) {
	revision, err := r.deriveRevision()
	if err != nil {
		return "", err
	}
	if !setOrderedMember(r.root, "revision", revision) {
		return "", errors.New("record carries no revision to replace")
	}
	var compact bytes.Buffer
	if err := encodeOrderedJSON(r.root, &compact); err != nil {
		return "", err
	}
	var indented bytes.Buffer
	if err := json.Indent(&indented, compact.Bytes(), "", "  "); err != nil {
		return "", err
	}
	if err := os.WriteFile(r.path, append(indented.Bytes(), '\n'), 0o644); err != nil {
		return "", err
	}
	return revision, nil
}

// ---------------------------------------------------------------------------
// Where the store lives
// ---------------------------------------------------------------------------

// storeStatePath is derived through git rather than assumed, so a linked
// worktree or a separate git dir resolves the same way the product resolves it.
func storeStatePath(sandbox *Sandbox, lineage string) (string, error) {
	directory, err := storeLineageDir(sandbox, lineage)
	if err != nil {
		return "", err
	}
	return filepath.Join(directory, "review-state.json"), nil
}

func storeLineageDir(sandbox *Sandbox, lineage string) (string, error) {
	common, err := gitCommonDir(sandbox, sandbox.Repo)
	if err != nil {
		return "", err
	}
	return filepath.Join(common, "lsh", "review-transactions", "v2", lineage), nil
}

// ---------------------------------------------------------------------------
// Reading the product back — uncounted proofs and uncounted fixture work
// ---------------------------------------------------------------------------

// storeInspection is the subset of `review inspect-authority` these fixtures
// read. Unknown fields are ignored so an older or newer envelope still parses.
type storeInspection struct {
	Complete bool `json:"complete"`
	Valid    bool `json:"valid"`
	Totals   struct {
		CompactEntries   int `json:"compact_entries"`
		LoadedEntries    int `json:"loaded_entries"`
		Edges            int `json:"edges"`
		ValidEdges       int `json:"valid_edges"`
		InvalidEdges     int `json:"invalid_edges"`
		EntryDiagnostics int `json:"entry_diagnostics"`
	} `json:"totals"`
	Edges []struct {
		PredecessorLineageID string   `json:"predecessor_lineage_id"`
		SuccessorLineageID   string   `json:"successor_lineage_id"`
		SuccessorRevision    string   `json:"successor_revision"`
		Valid                bool     `json:"valid"`
		AnomalyClasses       []string `json:"anomaly_classes"`
		Problems             []string `json:"problems"`
	} `json:"edges"`
	EntryDiagnostics []struct {
		LineageID string `json:"lineage_id"`
		Problem   string `json:"problem"`
	} `json:"entry_diagnostics"`
	SanctionedExits []struct {
		LineageID string `json:"successor_lineage_id"`
		Operation string `json:"operation"`
	} `json:"sanctioned_exits"`
}

// storeStatus is the subset of `review status` that says whether the store
// still governs anything.
type storeStatus struct {
	Complete      bool   `json:"complete"`
	Authoritative bool   `json:"authoritative"`
	Status        string `json:"status"`
	Entries       []struct {
		LineageID        string                 `json:"lineage_id"`
		State            string                 `json:"state"`
		Status           string                 `json:"status"`
		Revision         string                 `json:"revision"`
		SnapshotIdentity string                 `json:"snapshot_identity"`
		DiscardedWork    authorityDiscardedWork `json:"discarded_work"`
		Problems         []string               `json:"problems"`
	} `json:"entries"`
}

func proveStoreStatus(sandbox *Sandbox) (storeStatus, error) {
	var status storeStatus
	err := proveJSON(sandbox, &status, "review", "status", "--cwd", sandbox.Repo)
	return status, err
}

func scratchValue(sandbox *Sandbox, key string) (string, error) {
	value, ok := sandbox.Scratch[key]
	if !ok || strings.TrimSpace(value) == "" {
		return "", fmt.Errorf("the fixture published no %q, so this step has nothing to act on", key)
	}
	return value, nil
}

// abandonArgs assembles the V2 exit from the product's current status row. The
// summary must not be inferred from the fixture: it is part of the binding.
func abandonArgs(lineageKey, revisionKey, snapshotKey, _ string) func(*Sandbox) ([]string, error) {
	return func(sandbox *Sandbox) ([]string, error) {
		lineage, err := scratchValue(sandbox, lineageKey)
		if err != nil {
			return nil, err
		}
		revision, err := scratchValue(sandbox, revisionKey)
		if err != nil {
			return nil, err
		}
		snapshot, err := scratchValue(sandbox, snapshotKey)
		if err != nil {
			return nil, err
		}
		status, err := proveStoreStatus(sandbox)
		if err != nil {
			return nil, err
		}
		for _, entry := range status.Entries {
			if entry.LineageID != lineage {
				continue
			}
			if entry.Revision != revision || entry.SnapshotIdentity != snapshot {
				return nil, fmt.Errorf("review status changed %q from %q/%q to %q/%q before abandonment",
					lineage, revision, snapshot, entry.Revision, entry.SnapshotIdentity)
			}
			const actor = "bench"
			const reason = "operator_disposition"
			authorization := renderAbandonAuthorization(authorityEntry{
				LineageID: lineage, Revision: revision, SnapshotIdentity: snapshot, DiscardedWork: entry.DiscardedWork,
			}, actor, reason)
			return []string{
				"review", "abandon", "--cwd", sandbox.Repo,
				"--lineage", lineage,
				"--expected-revision", revision,
				"--reason", reason,
				"--actor", actor,
				"--maintainer-authorization", authorization,
			}, nil
		}
		return nil, fmt.Errorf("review status no longer lists %q for abandonment", lineage)
	}
}

// ---------------------------------------------------------------------------
// Assertions attached to steps that do not block
// ---------------------------------------------------------------------------

// inspectionAssertion turns an expectation about `review inspect-authority`
// into an After hook, so a journey whose interesting answer is "the product
// still describes the damage correctly" fails loudly rather than passing
// quietly.
func inspectionAssertion(name string, check func(storeInspection) error) func(*Sandbox, Observation) error {
	return func(_ *Sandbox, observation Observation) error {
		var inspection storeInspection
		if err := json.Unmarshal([]byte(strings.TrimSpace(observation.Stdout)), &inspection); err != nil {
			return fmt.Errorf("parse inspect-authority: %w (stderr: %s)", err, firstLine(observation.Stderr))
		}
		if err := check(inspection); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		return nil
	}
}

// ---------------------------------------------------------------------------
// Wave 2 leaf authority disposition plan (Slice S4)
// ---------------------------------------------------------------------------
//
// review repair --preflight (Slice S3, internal/cli/review_repair.go) now
// surfaces a SECOND, unrelated surface beside the legacy classified-repair
// assessment above: disposition_provider_inputs{plan_digest,
// authority_inventory_revision} for a cardinality-one closed content-mismatch
// leaf (rdd-authority-disposition-plan). It deliberately never publishes the
// plan's repository binding or anomaly class — see apply-progress's S3
// Implementation Notes ("Building a valid --authorization requires
// reviewtransaction.DeriveAuthorityDispositionPlanAtRepo (Go API)") — so this
// axis, which already couples itself to the persisted store format (file doc
// comment above), extends that same coupling to the one product-internal
// value the CLI output never carries: the sha256 repository binding
// authorityRepairRoot (internal/reviewtransaction/authority_repair.go)
// derives from the resolved git common directory.
//
// plan_digest is directly reusable from --preflight output: the digest's
// pre-image excludes actor and reason (execution-time provenance, not plan
// identity — authority_disposition_plan.go), so --preflight's published
// plan_digest (always derived with actor="" reason="") is exactly the digest
// execution re-derives with the real --actor/--reason. This axis drives the
// documented two-step CLI flow for real: run --preflight, remember its
// plan_digest and authority_inventory_revision, then execute with exactly
// those values (fixed by the disposition-plan-digest pre-image narrowing;
// previously this axis had to re-derive plan_digest itself because the two
// values could never match — see git history for the prior workaround).

// dispositionRepairResult is the subset of review repair's JSON envelope
// Slice S3 added for the plan-bound leaf authority disposition surface
// (internal/cli/review_repair.go ReviewRepairResult): the plan-bound
// preflight preview and the committed execution's safe, path-free
// projection.
type dispositionRepairResult struct {
	DispositionProviderInputs *struct {
		PlanDigest                 string `json:"plan_digest"`
		AuthorityInventoryRevision string `json:"authority_inventory_revision"`
	} `json:"disposition_provider_inputs"`
	DispositionExecution *struct {
		Status                     string `json:"status"`
		LineageID                  string `json:"lineage_id"`
		PlanDigest                 string `json:"plan_digest"`
		AuthorityInventoryRevision string `json:"authority_inventory_revision"`
	} `json:"disposition_execution"`
	DispositionSelectors []struct {
		PredecessorLineageID        string `json:"predecessor_lineage_id"`
		PredecessorExpectedRevision string `json:"predecessor_expected_revision"`
		SuccessorLineageID          string `json:"successor_lineage_id"`
		SuccessorExpectedRevision   string `json:"successor_expected_revision"`
	} `json:"disposition_selectors"`
}

// authorityDispositionPlanSchema and authorityDispositionAuthorizationSchema
// mirror reviewtransaction.AuthorityDispositionPlanSchema and the exported
// disposition authorization schema constant
// (internal/reviewtransaction/authority_disposition_plan.go).
// contentMismatchedRecoveryAuthorizationClass mirrors that package's
// unexported compactContentMismatchedRecoveryAuthorizationClass value — the
// one closed anomaly class Wave 2 derives a plan for.
const (
	authorityDispositionPlanSchema              = "lsh.review-authority-disposition-plan/v1"
	authorityDispositionAuthorizationSchema     = "lsh.review-disposition-authorization/v1"
	contentMismatchedRecoveryAuthorizationClass = "content_mismatched_recovery_authorization"
	dispositionRepositoryBindingDomain          = "lsh.review-repository-binding/v1\n"
	scratchDispositionPlanDigest                = "damaged-store/disposition-plan-digest"
	scratchDispositionInventoryRevision         = "damaged-store/disposition-inventory-revision"
	scratchDispositionSelector                  = "damaged-store/disposition-selector"
	scratchDispositionRemainingSelector         = "damaged-store/disposition-remaining-selector"
)

// validDispositionSHA256 is this axis's own check for the shape
// review_repair.go's validReviewCapabilitySHA256 enforces on the product
// side — this axis is a separate Go module and cannot import internal/cli.
func validDispositionSHA256(value string) bool {
	const prefix = "sha256:"
	return strings.HasPrefix(value, prefix) && len(value) == len(prefix)+64
}

// dispositionRepositoryBinding re-derives the sha256 repository binding
// authorityRepairRoot computes over the resolved git common directory. It
// mirrors deriveRevision above: a value this axis reproduces independently
// and proves correct only by the product accepting the resulting
// authorization, never assumed.
func dispositionRepositoryBinding(sandbox *Sandbox) (string, error) {
	common, err := gitCommonDir(sandbox, sandbox.Repo)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(dispositionRepositoryBindingDomain + common))
	return "sha256:" + hex.EncodeToString(sum[:]), nil
}

// dispositionAuthorization renders the exact seven-line
// lsh.review-disposition-authorization/v1 binding
// authorityDispositionAuthorizationBinding
// (authority_disposition_plan.go) computes internally, mirroring how
// reconcileArgs and abandonArgs above hand-render their own authorization
// bindings rather than depending on an exported production helper.
func dispositionAuthorization(binding, planDigest, inventoryRevision, actor, reason string, class ...string) string {
	authorizationClass := contentMismatchedRecoveryAuthorizationClass
	if len(class) == 1 {
		authorizationClass = class[0]
	}
	return strings.Join([]string{
		authorityDispositionAuthorizationSchema,
		"schema=" + authorityDispositionPlanSchema,
		"repository=" + binding,
		"class=" + authorizationClass,
		"plan_digest=" + planDigest,
		"inventory_revision=" + inventoryRevision,
		"actor=" + actor,
		"reason=" + reason,
	}, "\n")
}

// requireDispositionPlanEligible is the After hook for the plan-bound
// preflight step: proves review repair --preflight surfaced a disposition
// plan for exactly this content-mismatched leaf, and remembers the plan
// digest and inventory revision the execution step then binds.
func requireDispositionPlanEligible(sandbox *Sandbox, observation Observation) error {
	var result dispositionRepairResult
	if err := decodeWaveObservation(observation, &result, "review repair --preflight disposition plan"); err != nil {
		return err
	}
	if result.DispositionProviderInputs == nil ||
		!validDispositionSHA256(result.DispositionProviderInputs.PlanDigest) ||
		!validDispositionSHA256(result.DispositionProviderInputs.AuthorityInventoryRevision) {
		return fmt.Errorf("review repair --preflight did not surface an eligible leaf authority disposition plan: %+v", result)
	}
	sandbox.Scratch[scratchDispositionPlanDigest] = result.DispositionProviderInputs.PlanDigest
	sandbox.Scratch[scratchDispositionInventoryRevision] = result.DispositionProviderInputs.AuthorityInventoryRevision
	return nil
}

// ---------------------------------------------------------------------------
// Capabilities
// ---------------------------------------------------------------------------

var inspectAuthorityCapability = &Capability{
	Verb:  []string{"review", "inspect-authority"},
	Flags: []string{"--cwd"},
}

var repairPreflightCapability = &Capability{
	Verb:  []string{"review", "repair"},
	Flags: []string{"--cwd", "--preflight"},
}

var repairDispositionExecuteCapability = &Capability{
	Verb:  []string{"review", "repair"},
	Flags: []string{"--cwd", "--plan-digest", "--inventory-revision", "--actor", "--reason", "--authorization"},
}

// reviewTransactionsBase resolves the same base directory
// internal/reviewtransaction's reviewAuthorityRoot derives — the git common
// directory's lsh/review-transactions subtree — so ds11 can author a
// crash-position quarantine state directly, exactly like this axis's other
// fixtures author review-state.json directly (file doc comment above): this
// state (a real forward-only resume mid-transaction) is unreachable through
// the CLI, because a clean `review repair` run never stops halfway.
func reviewTransactionsBase(sandbox *Sandbox) (string, error) {
	common, err := gitCommonDir(sandbox, sandbox.Repo)
	if err != nil {
		return "", err
	}
	return filepath.Join(common, "lsh", "review-transactions"), nil
}
