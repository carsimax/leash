package reviewtransaction

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	RDDModeStatusSchema = "lsh.review-mode-status/v1"

	rddModeOverrideSchema   = "lsh.review-mode-override/v1"
	rddModeDigestDomain     = "lsh.review-mode-override-digest/v1"
	rddModeDirectory        = "rdd-mode"
	rddModeLockName         = "LOCK"
	rddModeGenerationPrefix = "gen-"
	rddModeGenerationSuffix = ".json"
	rddModeGenerationDigits = 10
	rddModeMaxGeneration    = 999_999_999
	rddModeOverrideInherit  = "inherit"
	rddConsentSchema        = "lsh.review-consent-asked/v1"
	rddConsentName          = "asked.json"
	rddModeSwitchDirectory  = "review-mode"
)

// RDDMode is a review-mode value: unset, on, or off.
type RDDMode string

const (
	RDDModeUnset RDDMode = ""
	RDDModeOn    RDDMode = "on"
	RDDModeOff   RDDMode = "off"
)

// RDDModeSource names which setting decided the effective mode.
type RDDModeSource string

const (
	RDDModeSourceDefault    RDDModeSource = "default"
	RDDModeSourceGlobal     RDDModeSource = "global"
	RDDModeSourceCloneLocal RDDModeSource = "clone_local"
)

// RDDOperation classifies what a caller wants to do with review authority.
type RDDOperation string

const (
	RDDOperationStart   RDDOperation = "start"
	RDDOperationMutate  RDDOperation = "mutate"
	RDDOperationAbandon RDDOperation = "abandon"
	RDDOperationRead    RDDOperation = "read"
)

// RDDDelivery names how delivery is governed; the CLI prints these values.
type RDDDelivery string

const (
	RDDDeliveryReceiptGoverned            RDDDelivery = "receipt_governed"
	RDDDeliveryDisabledUnmanaged          RDDDelivery = "disabled/unmanaged"
	RDDDeliveryUnmanaged                  RDDDelivery = "unmanaged"
	RDDDeliveryCandidateDeclinedUnmanaged RDDDelivery = "candidate_declined/unmanaged"
)

var (
	// refusal:by-design human-authority: the user deliberately turned reviews off; RDDDisabledError names the enable command
	ErrRDDDisabled               = errors.New("receipt-driven development is disabled")
	ErrRDDModeUnknown            = errors.New("unknown review mode value")
	ErrRDDModeCorrupt            = errors.New("clone-local review mode override is corrupt")
	ErrRDDModeRevisionMismatch   = errors.New("clone-local review mode revision mismatch")
	ErrRDDModeRepositoryForcedOn = errors.New("clone-local review mode override may only disable")
	ErrRDDConsentCorrupt         = errors.New("clone-local review consent latch is corrupt")
)

var rddConsentPayload = []byte(`{"schema":"` + rddConsentSchema + `"}` + "\n")

// acquireCloneLocalRDDModeLock takes the clone-local override lock; tests swap it.
var acquireCloneLocalRDDModeLock func(context.Context, string) (*storeLock, error) = acquireRARAuthorityLock

const psReviewModeEnable = "lsh review mode enable --scope="

// RDDGlobalMode is the user's global review-mode setting.
type RDDGlobalMode struct {
	Value      string
	RecordedAt time.Time
}

// RDDModeStatus is the resolved review mode (lsh.review-mode-status/v1).
type RDDModeStatus struct {
	Schema     string        `json:"schema"`
	Global     RDDMode       `json:"global"`
	CloneLocal RDDMode       `json:"clone_local"`
	Effective  RDDMode       `json:"effective"`
	Source     RDDModeSource `json:"source"`
	Revision   string        `json:"revision,omitempty"`
}

func (status RDDModeStatus) Enabled() bool { return status.Effective == RDDModeOn }

// RDDDisabledError refuses an operation while the effective mode is off.
type RDDDisabledError struct {
	Operation RDDOperation
	Source    RDDModeSource
}

func (err *RDDDisabledError) Error() string {
	mutate := err.Operation == RDDOperationMutate
	var message strings.Builder
	fmt.Fprintf(&message, "%v: %s is rejected because the %s mode source keeps it off", ErrRDDDisabled, rddOperationSubject(err.Operation), err.Source)
	if mutate {
		message.WriteString("; the review is frozen, not discarded")
	}
	message.WriteString("; turn reviews on with ")
	message.WriteString(reviewModeEnableForSource(err.Source))
	if mutate {
		message.WriteString(" to continue it from where it stopped")
	}
	return message.String()
}

func (err *RDDDisabledError) Unwrap() error { return ErrRDDDisabled }

func rddOperationSubject(operation RDDOperation) string {
	if operation == RDDOperationMutate {
		return "advancing an existing review"
	}
	return string(operation)
}

func reviewModeEnableForSource(source RDDModeSource) string {
	global := psReviewModeEnable + "global"
	if source == RDDModeSourceCloneLocal {
		return global + " then " + psReviewModeEnable + "clone"
	}
	return global
}

// rddModeOverrideRecord is one immutable clone-local override generation.
type rddModeOverrideRecord struct {
	Schema           string `json:"schema"`
	Generation       int    `json:"generation"`
	PreviousRevision string `json:"previous_revision,omitempty"`
	Mode             string `json:"mode"`
	RecordedAt       string `json:"recorded_at"`
	Revision         string `json:"revision"`
}

func (record rddModeOverrideRecord) validate() error {
	if record.Schema != rddModeOverrideSchema {
		return errors.New("invalid clone-local review mode schema")
	}
	if record.Generation < 1 || record.Generation > rddModeMaxGeneration {
		return errors.New("invalid clone-local review mode generation")
	}
	if record.Mode != string(RDDModeOff) && record.Mode != rddModeOverrideInherit {
		return fmt.Errorf("%w: %q", ErrRDDModeUnknown, record.Mode)
	}
	if _, err := time.Parse(time.RFC3339Nano, record.RecordedAt); err != nil {
		return fmt.Errorf("invalid clone-local review mode timestamp: %w", err)
	}
	if !psSHAIdentity(record.Revision) {
		return errors.New("invalid clone-local review mode revision")
	}
	if record.PreviousRevision != "" && !psSHAIdentity(record.PreviousRevision) {
		return errors.New("invalid clone-local review mode predecessor revision")
	}
	digest, err := rddModeOverrideDigest(record)
	if err != nil {
		return err
	}
	if digest != record.Revision {
		return errors.New("clone-local review mode revision does not match its content")
	}
	return nil
}

// psSHAIdentity accepts exactly "sha256:" followed by 64 lowercase hex digits.
func psSHAIdentity(value string) bool {
	digest, ok := strings.CutPrefix(value, "sha256:")
	if !ok || len(digest) != sha256.Size*2 {
		return false
	}
	for _, character := range digest {
		if (character < '0' || character > '9') && (character < 'a' || character > 'f') {
			return false
		}
	}
	return true
}

// rddModeOverrideDigest hashes the domain, a NUL byte, and the compact JSON of
// the record with an empty revision.
func rddModeOverrideDigest(record rddModeOverrideRecord) (string, error) {
	record.Revision = ""
	preimage, err := json.Marshal(record)
	if err != nil {
		return "", err
	}
	hash := sha256.New()
	hash.Write([]byte(rddModeDigestDomain))
	hash.Write([]byte{0})
	hash.Write(preimage)
	return "sha256:" + hex.EncodeToString(hash.Sum(nil)), nil
}

func canonicalRDDModeOverridePayload(record rddModeOverrideRecord) ([]byte, error) {
	payload, err := json.Marshal(record)
	if err != nil {
		return nil, err
	}
	return append(payload, '\n'), nil
}

// parseRDDModeOverride accepts only a valid record in its exact canonical bytes.
func parseRDDModeOverride(payload []byte) (rddModeOverrideRecord, error) {
	var record rddModeOverrideRecord
	if err := decodeStrictRARJSON(payload, &record); err != nil {
		return rddModeOverrideRecord{}, err
	}
	if err := record.validate(); err != nil {
		return rddModeOverrideRecord{}, err
	}
	canonical, err := canonicalRDDModeOverridePayload(record)
	if err != nil {
		return rddModeOverrideRecord{}, err
	}
	if !bytes.Equal(canonical, payload) {
		return rddModeOverrideRecord{}, errors.New("clone-local review mode record is not canonical")
	}
	return record, nil
}

func rddModeGenerationName(generation int) string {
	return fmt.Sprintf("%s%0*d%s", rddModeGenerationPrefix, rddModeGenerationDigits, generation, rddModeGenerationSuffix)
}

// rddModeGenerationOf parses a generation file name. strconv.Atoi accepts a
// leading sign, so "gen-+000000005.json" counts as generation 5 (pinned).
func rddModeGenerationOf(name string) (int, bool) {
	if len(name) != len(rddModeGenerationPrefix)+rddModeGenerationDigits+len(rddModeGenerationSuffix) ||
		!strings.HasPrefix(name, rddModeGenerationPrefix) || !strings.HasSuffix(name, rddModeGenerationSuffix) {
		return 0, false
	}
	generation, err := strconv.Atoi(name[len(rddModeGenerationPrefix) : len(name)-len(rddModeGenerationSuffix)])
	if err != nil || generation < 1 || generation > rddModeMaxGeneration {
		return 0, false
	}
	return generation, true
}

// normalizeRDDMode trims value and maps it to a mode; anything unknown fails
// closed as off.
func normalizeRDDMode(value string) (RDDMode, error) {
	switch strings.TrimSpace(value) {
	case "":
		return RDDModeUnset, nil
	case string(RDDModeOn):
		return RDDModeOn, nil
	case string(RDDModeOff):
		return RDDModeOff, nil
	}
	return RDDModeOff, fmt.Errorf("%w: %q", ErrRDDModeUnknown, value)
}

// RDDModeValueUnintelligible reports whether value is not a review-mode value.
func RDDModeValueUnintelligible(value string) bool {
	_, err := normalizeRDDMode(value)
	return err != nil
}

// cloneLocalRDDOverrideValue maps a requested clone-local mode to the stored
// override value. A clone may only disable, never force on.
func cloneLocalRDDOverrideValue(mode RDDMode) (string, error) {
	switch mode {
	case RDDModeOff:
		return string(RDDModeOff), nil
	case RDDModeUnset:
		return rddModeOverrideInherit, nil
	case RDDModeOn:
		return "", fmt.Errorf("%w: a repository may disable receipt-driven development but never require it", ErrRDDModeRepositoryForcedOn)
	}
	return "", fmt.Errorf("%w: %q", ErrRDDModeUnknown, string(mode))
}

func rddModeStatus(globalMode RDDMode, override rddModeOverrideRecord, present bool) RDDModeStatus {
	status := RDDModeStatus{Schema: RDDModeStatusSchema, Global: globalMode}
	if present {
		status.Revision = override.Revision
		if override.Mode == string(RDDModeOff) {
			status.CloneLocal = RDDModeOff
		}
	}
	switch {
	case status.CloneLocal == RDDModeOff:
		status.Effective, status.Source = RDDModeOff, RDDModeSourceCloneLocal
	case globalMode == RDDModeOff:
		status.Effective, status.Source = RDDModeOff, RDDModeSourceGlobal
	case globalMode == RDDModeOn:
		status.Effective, status.Source = RDDModeOn, RDDModeSourceGlobal
	default:
		status.Effective, status.Source = RDDModeOn, RDDModeSourceDefault
	}
	return status
}

func failedClosedRDDModeStatus(source RDDModeSource) RDDModeStatus {
	return RDDModeStatus{Schema: RDDModeStatusSchema, Effective: RDDModeOff, Source: source}
}

// cloneLocalRDDModeIdentity returns the Git common directory of repo.
func cloneLocalRDDModeIdentity(ctx context.Context, repo string) (string, error) {
	lease, err := OpenRepositoryIdentityLease(ctx, repo)
	if err != nil {
		var bare *BareRepositoryError
		if errors.As(err, &bare) {
			return "", err
		}
		return "", fmt.Errorf("resolve review mode repository identity: %w", err)
	}
	return reviewRepositoryIdentityRecordFromLease(lease).GitCommonDir, nil
}

// cloneLocalRDDModeRoot validates (and with create, builds) the private
// rdd-mode directory of repo and returns its path.
func cloneLocalRDDModeRoot(ctx context.Context, repo string, create bool) (string, error) {
	common, err := cloneLocalRDDModeIdentity(ctx, repo)
	if err != nil {
		return "", err
	}
	return cloneLocalRDDModeRootAt(common, create)
}

func cloneLocalRDDModeRootAt(common string, create bool) (string, error) {
	root := filepath.Join(common, "lsh", rddModeSwitchDirectory, rarAuthorityDirectory, rarAuthorityVersion)
	if err := ensureRARSwitchRoot(common, root, create); err != nil {
		return "", err
	}
	dir := filepath.Join(root, rddModeDirectory)
	if err := ensurePrivateRARDirectoryTree(root, dir, create); err != nil {
		return "", err
	}
	return dir, nil
}

// cloneLocalRDDModeReadRoot returns the rdd-mode directory for a read, or
// present=false when the clone holds no switch state. Nothing is validated
// while the switch location does not exist.
func cloneLocalRDDModeReadRoot(ctx context.Context, repo string) (string, bool, error) {
	common, err := cloneLocalRDDModeIdentity(ctx, repo)
	if err != nil {
		return "", false, err
	}
	if !cloneLocalRDDModeLocationExists(common) {
		return "", false, nil
	}
	dir, err := cloneLocalRDDModeRootAt(common, false)
	if errors.Is(err, fs.ErrNotExist) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return dir, true, nil
}

// cloneLocalRDDModeLocationExists is false only when an lstat of the switch
// location reports that it does not exist; any other answer proceeds to full
// validation.
func cloneLocalRDDModeLocationExists(common string) bool {
	_, err := os.Lstat(filepath.Join(common, "lsh", rddModeSwitchDirectory, rarAuthorityDirectory))
	return !errors.Is(err, fs.ErrNotExist)
}

// cloneLocalRDDOverrideHeadGeneration returns the largest generation named in
// dir, or 0 when there is none.
func cloneLocalRDDOverrideHeadGeneration(dir string) (int, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return 0, nil
		}
		return 0, err
	}
	head := 0
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		if generation, ok := rddModeGenerationOf(entry.Name()); ok && generation > head {
			head = generation
		}
	}
	return head, nil
}

// readCloneLocalRDDOverrideHead reads the head generation of dir. The head
// number is returned even when its record is corrupt.
func readCloneLocalRDDOverrideHead(dir string) (rddModeOverrideRecord, int, bool, error) {
	head, err := cloneLocalRDDOverrideHeadGeneration(dir)
	if err != nil {
		return rddModeOverrideRecord{}, 0, false, err
	}
	if head == 0 {
		return rddModeOverrideRecord{}, 0, false, nil
	}
	payload, err := readPrivateRARFile(filepath.Join(dir, rddModeGenerationName(head)))
	if err != nil {
		var unsafe *UnsafeRARPathError
		if errors.As(err, &unsafe) {
			return rddModeOverrideRecord{}, head, false, err
		}
		return rddModeOverrideRecord{}, head, false, fmt.Errorf("%w: read generation %d: %v", ErrRDDModeCorrupt, head, err)
	}
	record, err := parseRDDModeOverride(payload)
	if err != nil {
		return rddModeOverrideRecord{}, head, false, fmt.Errorf("%w: %v", ErrRDDModeCorrupt, err)
	}
	if record.Generation != head {
		return rddModeOverrideRecord{}, head, false, fmt.Errorf("%w: generation %d is stored as %d", ErrRDDModeCorrupt, record.Generation, head)
	}
	return record, head, true, nil
}

func readCloneLocalRDDOverride(ctx context.Context, repo string) (rddModeOverrideRecord, bool, error) {
	dir, present, err := cloneLocalRDDModeReadRoot(ctx, repo)
	if err != nil || !present {
		return rddModeOverrideRecord{}, false, err
	}
	record, _, present, err := readCloneLocalRDDOverrideHead(dir)
	return record, present, err
}

// resolveRDDModeSources is the strict resolution: every failure fails closed.
func resolveRDDModeSources(ctx context.Context, repo string, global RDDGlobalMode) (RDDModeStatus, error) {
	if err := ctx.Err(); err != nil {
		return failedClosedRDDModeStatus(RDDModeSourceDefault), err
	}
	globalMode, err := normalizeRDDMode(global.Value)
	if err != nil {
		return failedClosedRDDModeStatus(RDDModeSourceGlobal), err
	}
	record, present, err := readCloneLocalRDDOverride(ctx, repo)
	if err != nil {
		return failedClosedRDDModeStatus(RDDModeSourceCloneLocal), err
	}
	return rddModeStatus(globalMode, record, present), nil
}

// ResolveRDDMode resolves the effective review mode of repo. It never creates
// state. With the global mode off, an override that cannot be read cannot
// change the answer, so its failure is dropped.
func ResolveRDDMode(ctx context.Context, repo string, global RDDGlobalMode) (RDDModeStatus, error) {
	status, err := resolveRDDModeSources(ctx, repo, global)
	if err == nil || ctx.Err() != nil {
		return status, err
	}
	if globalMode, normalizeErr := normalizeRDDMode(global.Value); normalizeErr == nil && globalMode == RDDModeOff {
		return rddModeStatus(RDDModeOff, rddModeOverrideRecord{}, false), nil
	}
	return status, err
}

// AuthorizeRDDOperation lets reads and abandonment through and refuses starts
// and mutations while the effective mode is off.
func AuthorizeRDDOperation(ctx context.Context, repo string, global RDDGlobalMode, operation RDDOperation) (RDDModeStatus, error) {
	status, err := ResolveRDDMode(ctx, repo, global)
	if err != nil {
		return status, err
	}
	switch operation {
	case RDDOperationRead, RDDOperationAbandon:
		return status, nil
	case RDDOperationStart, RDDOperationMutate:
		if status.Enabled() {
			return status, nil
		}
		return status, &RDDDisabledError{Operation: operation, Source: status.Source}
	}
	// refusal:by-design world-action: only a caller code defect passes an unknown operation; no operator command can change it
	return failedClosedRDDModeStatus(status.Source), fmt.Errorf("unknown receipt-driven development operation %q", operation)
}

// AuthorizeRDDCandidate refuses a new review while the effective mode is off.
// When the candidate was authored is deliberately not considered.
func AuthorizeRDDCandidate(status RDDModeStatus) error {
	if status.Enabled() {
		return nil
	}
	return &RDDDisabledError{Operation: RDDOperationStart, Source: status.Source}
}

func psRevisionMismatch(expected, current string) error {
	return fmt.Errorf("%w: expected %q but the clone-local head is %q", ErrRDDModeRevisionMismatch, expected, current)
}

// SetCloneLocalRDDMode publishes a new clone-local override generation (off,
// or unset as inherit) guarded by a compare-and-set on expectedRevision.
func SetCloneLocalRDDMode(ctx context.Context, repo string, mode RDDMode, expectedRevision string, global RDDGlobalMode) (RDDModeStatus, error) {
	closed := failedClosedRDDModeStatus(RDDModeSourceCloneLocal)
	if err := ctx.Err(); err != nil {
		return closed, err
	}
	value, err := cloneLocalRDDOverrideValue(mode)
	if err != nil {
		return closed, err
	}
	globalMode, err := normalizeRDDMode(global.Value)
	if err != nil {
		return failedClosedRDDModeStatus(RDDModeSourceGlobal), err
	}
	expected := strings.TrimSpace(expectedRevision)

	current, err := resolveRDDModeSources(ctx, repo, global)
	switch {
	case err == nil:
		if expected != current.Revision {
			return closed, psRevisionMismatch(expectedRevision, current.Revision)
		}
		if mode == RDDModeUnset && globalMode == RDDModeOff {
			return current, &RDDDisabledError{Operation: RDDOperationStart, Source: RDDModeSourceGlobal}
		}
		if mode == current.CloneLocal {
			return current, nil
		}
	case !errors.Is(err, ErrRDDModeCorrupt):
		return closed, err
	}

	dir, err := cloneLocalRDDModeRoot(ctx, repo, true)
	if err != nil {
		return closed, err
	}
	lock, err := acquireCloneLocalRDDModeLock(ctx, filepath.Join(dir, rddModeLockName))
	if err != nil {
		return closed, err
	}
	defer func() { _ = lock.release() }()

	head, headGeneration, present, err := readCloneLocalRDDOverrideHead(dir)
	if err != nil && !errors.Is(err, ErrRDDModeCorrupt) {
		return closed, err
	}
	headRevision := ""
	if err == nil && present {
		headRevision = head.Revision
	}
	if expected != headRevision {
		return closed, psRevisionMismatch(expectedRevision, headRevision)
	}
	next := headGeneration + 1
	if next > rddModeMaxGeneration {
		return closed, errors.New("clone-local review mode generation space is exhausted")
	}
	record, payload, err := psBuildRDDModeOverride(next, headRevision, value)
	if err != nil {
		return closed, err
	}
	if err := publishPrivateRARImmutable(filepath.Join(dir, rddModeGenerationName(next)), payload); err != nil {
		return closed, err
	}
	return rddModeStatus(globalMode, record, true), nil
}

func psBuildRDDModeOverride(generation int, previous, mode string) (rddModeOverrideRecord, []byte, error) {
	record := rddModeOverrideRecord{
		Schema:           rddModeOverrideSchema,
		Generation:       generation,
		PreviousRevision: previous,
		Mode:             mode,
		RecordedAt:       time.Now().UTC().Format(time.RFC3339Nano),
	}
	revision, err := rddModeOverrideDigest(record)
	if err != nil {
		return rddModeOverrideRecord{}, nil, err
	}
	record.Revision = revision
	if err := record.validate(); err != nil {
		return rddModeOverrideRecord{}, nil, err
	}
	payload, err := canonicalRDDModeOverridePayload(record)
	if err != nil {
		return rddModeOverrideRecord{}, nil, err
	}
	return record, payload, nil
}

// CloneLocalRDDModeRecordPath names the head generation file, or "" when the
// clone holds no override. It never creates state.
func CloneLocalRDDModeRecordPath(ctx context.Context, repo string) (string, error) {
	dir, present, err := cloneLocalRDDModeReadRoot(ctx, repo)
	if err != nil || !present {
		return "", err
	}
	head, err := cloneLocalRDDOverrideHeadGeneration(dir)
	if err != nil || head == 0 {
		return "", err
	}
	return filepath.Join(dir, rddModeGenerationName(head)), nil
}

// RDDConsentAsked reports whether the one-shot consent question was recorded
// for this clone.
func RDDConsentAsked(ctx context.Context, repo string) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	dir, err := cloneLocalRDDModeRoot(ctx, repo, false)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return false, nil
		}
		return false, err
	}
	payload, err := readPrivateRARFile(filepath.Join(dir, rddConsentName))
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return false, nil
		}
		return false, fmt.Errorf("%w: %v", ErrRDDConsentCorrupt, err)
	}
	if !bytes.Equal(payload, rddConsentPayload) {
		return false, fmt.Errorf("%w: unexpected latch content", ErrRDDConsentCorrupt)
	}
	return true, nil
}

// RecordRDDConsentAsked records the consent latch; recording it again is a
// no-op.
func RecordRDDConsentAsked(ctx context.Context, repo string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	dir, err := cloneLocalRDDModeRoot(ctx, repo, true)
	if err != nil {
		return err
	}
	return publishPrivateRARImmutable(filepath.Join(dir, rddConsentName), rddConsentPayload)
}
