package main

// Shared helpers for the journeys that replay compact review authority
// persisted in review-state.json: an ordered-JSON codec that rewrites a record
// byte for byte and re-derives its SHA-256 revision the way the product does,
// the store paths under the git common directory, the abandon and disposition
// bindings, and the subsets of the product's JSON envelopes the journeys read.
// They survive the retired damaged-store axis, which is why some messages and
// scratch keys still carry its name.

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

const (
	// storeStatePrefix is the domain prefix hashed in front of the compact
	// state bytes to form a record's revision.
	storeStatePrefix = "lsh.review-state/v2\x00"

	authorityDispositionPlanSchema              = "lsh.review-authority-disposition-plan/v1"
	authorityDispositionAuthorizationSchema     = "lsh.review-disposition-authorization/v1"
	contentMismatchedRecoveryAuthorizationClass = "content_mismatched_recovery_authorization"
	dispositionRepositoryBindingDomain          = "lsh.review-repository-binding/v1\n"

	// Scratch keys shared by the disposition steps.
	scratchDispositionPlanDigest        = "damaged-store/disposition-plan-digest"
	scratchDispositionInventoryRevision = "damaged-store/disposition-inventory-revision"
	scratchDispositionSelector          = "damaged-store/disposition-selector"
	scratchDispositionRemainingSelector = "damaged-store/disposition-remaining-selector"
)

var (
	inspectAuthorityCapability         = &Capability{Verb: []string{"review", "inspect-authority"}, Flags: []string{"--cwd"}}
	repairPreflightCapability          = &Capability{Verb: []string{"review", "repair"}, Flags: []string{"--cwd", "--preflight"}}
	repairDispositionExecuteCapability = &Capability{Verb: []string{"review", "repair"}, Flags: []string{"--cwd", "--plan-digest", "--inventory-revision", "--actor", "--reason", "--authorization"}}
)

// ---------------------------------------------------------------------------
// Ordered JSON
// ---------------------------------------------------------------------------

// jsonMember is one key/value pair of a decoded object.
type jsonMember struct {
	Key   string
	Value any
}

// jsonObject keeps an object's members in document order, duplicates included.
type jsonObject []jsonMember

// jsonArray is a decoded JSON array.
type jsonArray []any

// decodeOrderedJSON decodes exactly one JSON value, keeping member order and
// number literals, and refuses anything but whitespace after it.
func decodeOrderedJSON(payload []byte) (any, error) {
	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.UseNumber()
	value, err := decodeOrderedValue(decoder)
	if err != nil {
		return nil, err
	}
	if _, err := decoder.Token(); err != io.EOF {
		return nil, errors.New("more than one JSON value in the record")
	}
	return value, nil
}

// decodeOrderedValue reads the next value from decoder.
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
			key, isString := keyToken.(string)
			if !isString {
				return nil, errors.New("object key is not a string")
			}
			member, err := decodeOrderedValue(decoder)
			if err != nil {
				return nil, err
			}
			object = append(object, jsonMember{Key: key, Value: member})
		}
		if _, err := decoder.Token(); err != nil {
			return nil, err
		}
		return object, nil
	case '[':
		array := jsonArray{}
		for decoder.More() {
			element, err := decodeOrderedValue(decoder)
			if err != nil {
				return nil, err
			}
			array = append(array, element)
		}
		if _, err := decoder.Token(); err != nil {
			return nil, err
		}
		return array, nil
	default:
		return nil, fmt.Errorf("unexpected delimiter %v", delimiter)
	}
}

// encodeOrderedJSON writes value in the compact form the product hashes.
func encodeOrderedJSON(value any, out *bytes.Buffer) error {
	switch typed := value.(type) {
	case jsonObject:
		out.WriteByte('{')
		for index, member := range typed {
			if index > 0 {
				out.WriteByte(',')
			}
			key, err := json.Marshal(member.Key)
			if err != nil {
				return err
			}
			out.Write(key)
			out.WriteByte(':')
			if err := encodeOrderedJSON(member.Value, out); err != nil {
				return err
			}
		}
		out.WriteByte('}')
		return nil
	case jsonArray:
		out.WriteByte('[')
		for index, element := range typed {
			if index > 0 {
				out.WriteByte(',')
			}
			if err := encodeOrderedJSON(element, out); err != nil {
				return err
			}
		}
		out.WriteByte(']')
		return nil
	case json.Number:
		out.WriteString(string(typed))
		return nil
	default:
		raw, err := json.Marshal(typed)
		if err != nil {
			return err
		}
		out.Write(raw)
		return nil
	}
}

// orderedMember returns the value of the first member named key.
func orderedMember(value any, key string) (any, bool) {
	object, isObject := value.(jsonObject)
	if !isObject {
		return nil, false
	}
	for _, member := range object {
		if member.Key == key {
			return member.Value, true
		}
	}
	return nil, false
}

// orderedString returns the first member named key when it is a string.
func orderedString(value any, key string) (string, bool) {
	member, found := orderedMember(value, key)
	if !found {
		return "", false
	}
	text, isString := member.(string)
	if !isString {
		return "", false
	}
	return text, true
}

// setOrderedMember replaces, in place, the value of the first member named
// key. It never adds a member.
func setOrderedMember(value any, key string, next any) bool {
	object, isObject := value.(jsonObject)
	if !isObject {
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

// ---------------------------------------------------------------------------
// Store record
// ---------------------------------------------------------------------------

// storeRecord is a decoded review-state.json that can be edited and saved.
type storeRecord struct {
	path  string // the file it was loaded from and is saved to
	root  any    // the whole decoded record
	state any    // the root's "state" member (the same subtree, not a copy)
}

// deriveRevision hashes the compact state behind storeStatePrefix.
func (record *storeRecord) deriveRevision() (string, error) {
	var compact bytes.Buffer
	if err := encodeOrderedJSON(record.state, &compact); err != nil {
		return "", err
	}
	digest := sha256.New()
	digest.Write([]byte(storeStatePrefix))
	digest.Write(compact.Bytes())
	return "sha256:" + hex.EncodeToString(digest.Sum(nil)), nil
}

// loadStoreRecord reads a record and proves the codec still reproduces the
// revision the product recorded for it.
func loadStoreRecord(path string) (*storeRecord, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	name := filepath.Base(path)
	root, err := decodeOrderedJSON(raw)
	if err != nil {
		return nil, fmt.Errorf("decode %s: %w", name, err)
	}
	state, found := orderedMember(root, "state")
	if !found {
		return nil, fmt.Errorf("%s carries no state object", name)
	}
	recorded, found := orderedString(root, "revision")
	if !found {
		return nil, fmt.Errorf("%s carries no revision", name)
	}
	record := &storeRecord{path: path, root: root, state: state}
	derived, err := record.deriveRevision()
	if err != nil {
		return nil, err
	}
	if derived != recorded {
		return nil, fmt.Errorf("this axis can no longer reproduce the product's canonical state bytes: %s records revision %s and re-derives as %s. The persisted compact-v2 marshalling has moved, so every fixture in the damaged-store axis is writing bytes the product would refuse. Fix the reproduction in axis_damaged_store.go, or delete the axis; do not let it report numbers", name, recorded, derived)
	}
	return record, nil
}

// save stamps a fresh revision over the current state and writes the record
// back indented by two spaces with a final newline. It is not atomic.
func (record *storeRecord) save() (string, error) {
	revision, err := record.deriveRevision()
	if err != nil {
		return "", err
	}
	if !setOrderedMember(record.root, "revision", revision) {
		return "", errors.New("record carries no revision to replace")
	}
	var compact bytes.Buffer
	if err := encodeOrderedJSON(record.root, &compact); err != nil {
		return "", err
	}
	var indented bytes.Buffer
	if err := json.Indent(&indented, compact.Bytes(), "", "  "); err != nil {
		return "", err
	}
	indented.WriteByte('\n')
	if err := os.WriteFile(record.path, indented.Bytes(), 0o644); err != nil {
		return "", err
	}
	return revision, nil
}

// b7RecordDigest is the "sha256:<hex>" digest of a whole record file.
func b7RecordDigest(payload []byte) string {
	sum := sha256.Sum256(payload)
	return "sha256:" + hex.EncodeToString(sum[:])
}

// b7WriteRecord places payload as the state file of lineage, creating the
// lineage directory.
func b7WriteRecord(sandbox *Sandbox, lineage string, payload []byte) error {
	path, err := storeStatePath(sandbox, lineage)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, payload, 0o644)
}

// ---------------------------------------------------------------------------
// Store paths
// ---------------------------------------------------------------------------

// reviewTransactionsBase is <common dir>/lsh/review-transactions.
func reviewTransactionsBase(sandbox *Sandbox) (string, error) {
	common, err := gitCommonDir(sandbox, sandbox.Repo)
	if err != nil {
		return "", err
	}
	return filepath.Join(common, "lsh", "review-transactions"), nil
}

// storeLineageDir is the directory that holds one lineage's authority.
func storeLineageDir(sandbox *Sandbox, lineage string) (string, error) {
	base, err := reviewTransactionsBase(sandbox)
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "v2", lineage), nil
}

// storeStatePath is one lineage's review-state.json.
func storeStatePath(sandbox *Sandbox, lineage string) (string, error) {
	dir, err := storeLineageDir(sandbox, lineage)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "review-state.json"), nil
}

// ---------------------------------------------------------------------------
// Product reads
// ---------------------------------------------------------------------------

// storeInspection is the subset of `review inspect-authority` the journeys read.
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

// storeStatus is the subset of plain `review status` the journeys read.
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

// dispositionRepairResult is the subset of `review repair` the journeys read.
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

// proveStoreStatus reads plain `review status` back, uncounted.
func proveStoreStatus(sandbox *Sandbox) (storeStatus, error) {
	var status storeStatus
	err := proveJSON(sandbox, &status, "review", "status", "--cwd", sandbox.Repo)
	return status, err
}

// ---------------------------------------------------------------------------
// Bindings
// ---------------------------------------------------------------------------

// scratchValue returns a non-blank scratch value as stored.
func scratchValue(sandbox *Sandbox, key string) (string, error) {
	value, present := sandbox.Scratch[key]
	if !present || strings.TrimSpace(value) == "" {
		return "", fmt.Errorf("the fixture published no %q, so this step has nothing to act on", key)
	}
	return value, nil
}

// abandonArgs builds the exact `review abandon` argv for the lineage the
// scratch keys name, provided review status still lists it unchanged. The
// fourth parameter is not used.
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
		for _, listed := range status.Entries {
			if listed.LineageID != lineage {
				continue
			}
			if listed.Revision != revision || listed.SnapshotIdentity != snapshot {
				return nil, fmt.Errorf("review status changed %q from %q/%q to %q/%q before abandonment", lineage, revision, snapshot, listed.Revision, listed.SnapshotIdentity)
			}
			entry := authorityEntry{LineageID: lineage, Revision: revision, SnapshotIdentity: snapshot, DiscardedWork: listed.DiscardedWork}
			return []string{
				"review", "abandon", "--cwd", sandbox.Repo,
				"--lineage", lineage,
				"--expected-revision", revision,
				"--reason", "operator_disposition",
				"--actor", "bench",
				"--maintainer-authorization", renderAbandonAuthorization(entry, "bench", "operator_disposition"),
			}, nil
		}
		return nil, fmt.Errorf("review status no longer lists %q for abandonment", lineage)
	}
}

// dispositionRepositoryBinding binds a disposition to the repository's git
// common directory.
func dispositionRepositoryBinding(sandbox *Sandbox) (string, error) {
	common, err := gitCommonDir(sandbox, sandbox.Repo)
	if err != nil {
		return "", err
	}
	return b7RecordDigest([]byte(dispositionRepositoryBindingDomain + common)), nil
}

// dispositionAuthorization renders the seven-line disposition authorization
// text. The class is the single extra argument when exactly one is given.
func dispositionAuthorization(binding, planDigest, inventoryRevision, actor, reason string, class ...string) string {
	chosen := contentMismatchedRecoveryAuthorizationClass
	if len(class) == 1 {
		chosen = class[0]
	}
	return strings.Join([]string{
		authorityDispositionAuthorizationSchema,
		"schema=" + authorityDispositionPlanSchema,
		"repository=" + binding,
		"class=" + chosen,
		"plan_digest=" + planDigest,
		"inventory_revision=" + inventoryRevision,
		"actor=" + actor,
		"reason=" + reason,
	}, "\n")
}

// validDispositionSHA256 checks only the prefix and the byte length.
func validDispositionSHA256(value string) bool {
	return strings.HasPrefix(value, "sha256:") && len(value) == len("sha256:")+64
}

// ---------------------------------------------------------------------------
// Checks
// ---------------------------------------------------------------------------

// inspectionAssertion decodes an inspect-authority observation and runs check
// on it, naming the check in its failure.
func inspectionAssertion(name string, check func(storeInspection) error) func(*Sandbox, Observation) error {
	return func(_ *Sandbox, observation Observation) error {
		var report storeInspection
		if err := json.Unmarshal([]byte(strings.TrimSpace(observation.Stdout)), &report); err != nil {
			return fmt.Errorf("parse inspect-authority: %w (stderr: %s)", err, firstLine(observation.Stderr))
		}
		if err := check(report); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		return nil
	}
}

// requireDispositionPlanEligible needs a preflight that minted a disposition
// plan and remembers its digest and inventory revision.
func requireDispositionPlanEligible(sandbox *Sandbox, observation Observation) error {
	var result dispositionRepairResult
	if err := decodeWaveObservation(observation, &result, "review repair --preflight disposition plan"); err != nil {
		return err
	}
	inputs := result.DispositionProviderInputs
	if inputs == nil || !validDispositionSHA256(inputs.PlanDigest) || !validDispositionSHA256(inputs.AuthorityInventoryRevision) {
		return fmt.Errorf("review repair --preflight did not surface an eligible leaf authority disposition plan: %+v", result)
	}
	sandbox.Scratch[scratchDispositionPlanDigest] = inputs.PlanDigest
	sandbox.Scratch[scratchDispositionInventoryRevision] = inputs.AuthorityInventoryRevision
	return nil
}

// b7SharedOpening is the two steps every issue journey starts with.
func b7SharedOpening() []Step {
	return []Step{
		{Name: "fixture: repository", Fixture: baseRepo},
		{
			Name:     "clear any clone-local review override (a clone may only ever assert off)",
			Requires: modeCapability,
			Args:     productArgs("review", "mode", "enable", "--scope", "clone", "--json"),
		},
	}
}
