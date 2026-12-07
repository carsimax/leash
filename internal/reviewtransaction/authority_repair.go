package reviewtransaction

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Assessment identity, stop statuses and scan bounds.
const (
	AuthorityRepairAssessmentSchema    = "lsh.review-authority-repair-assessment/v1"
	AuthorityRepairAssessmentSchemaID  = "https://lsh.dev/contracts/review-integration/v1/schemas/authority-repair-assessment.schema.json"
	AuthorityRepairAuthorizationSchema = "lsh.review-repair-authorization/v1"

	AuthorityRepairUnsupported AuthorityRepairStatus = "unsupported"
	AuthorityRepairAmbiguous   AuthorityRepairStatus = "ambiguous"
	AuthorityRepairConflicting AuthorityRepairStatus = "conflicting"
	AuthorityRepairTruncated   AuthorityRepairStatus = "truncated"

	authorityRepairMaxLineages       = 256
	authorityRepairMaxEvents         = 1024
	authorityRepairMaxEventBytes     = 1 << 20
	authorityRepairMaxTotalBytes     = 8 << 20
	authorityRepairMaxOperations     = 1024
	authorityRepairMaxProofReads     = 4*1024 + 4*256
	authorityRepairMaxProofReadBytes = 3 * (8 << 20)
)

var authorityRepairSupportedOperations = []string{"review/complete-fix", "review/validate-fix"}

var (
	errAuthorityRepairTruncated  = errors.New("authority repair assessment limit exceeded")
	errAuthorityRepairConcurrent = errors.New("authority repair assessment changed during proof")
)

const adRepositoryBindingDomain = "lsh.review-repository-binding/v1\n"

const adGitMetadataMaxBytes = 4096

type (
	AuthorityRepairStatus      string
	AuthorityRepairClass       string
	AuthorityRepairCause       string
	AuthorityRepairDisposition string
)

// AuthorityRepairAssessment is the bounded, path-free, read-only
// classification of the review authority store.
type AuthorityRepairAssessment struct {
	Schema              string                     `json:"schema"`
	Status              AuthorityRepairStatus      `json:"status"`
	Class               AuthorityRepairClass       `json:"class,omitempty"`
	Cause               AuthorityRepairCause       `json:"cause,omitempty"`
	Disposition         AuthorityRepairDisposition `json:"disposition,omitempty"`
	RepositoryBinding   string                     `json:"repository_binding,omitempty"`
	Candidate           *AuthorityRepairCandidate  `json:"candidate,omitempty"`
	Counts              AuthorityRepairCounts      `json:"counts"`
	SupportedOperations []string                   `json:"supported_operations"`
	AuthorizationSchema string                     `json:"authorization_schema"`
	Truncated           bool                       `json:"truncated,omitempty"`
	TruncationCap       int                        `json:"truncation_cap,omitempty"`
	TruncationScanned   int                        `json:"truncation_scanned,omitempty"`
}

// AuthorityRepairCandidate describes an executable repair candidate.
type AuthorityRepairCandidate struct {
	LineageID       string   `json:"lineage_id"`
	Revision        string   `json:"revision"`
	ChainIdentity   string   `json:"chain_identity"`
	EventCount      int      `json:"event_count"`
	AliasEventCount int      `json:"alias_event_count"`
	Operations      []string `json:"operations"`
}

// AuthorityRepairCounts are the scan counters of an assessment.
type AuthorityRepairCounts struct {
	Lineages            int `json:"lineages"`
	CompactLineages     int `json:"compact_lineages"`
	LegacyLineages      int `json:"legacy_lineages"`
	Events              int `json:"events"`
	Bytes               int `json:"bytes"`
	EligibleCandidates  int `json:"eligible_candidates"`
	UnsupportedLineages int `json:"unsupported_lineages"`
	Conflicts           int `json:"conflicts"`
}

// UnsupportedAuthorityRepairAssessment returns the healthy, empty assessment.
func UnsupportedAuthorityRepairAssessment() AuthorityRepairAssessment {
	return AuthorityRepairAssessment{
		Schema:              AuthorityRepairAssessmentSchema,
		Status:              AuthorityRepairUnsupported,
		SupportedOperations: slices.Clone(authorityRepairSupportedOperations),
		AuthorizationSchema: AuthorityRepairAuthorizationSchema,
	}
}

// Validate checks the assessment's identity, bounds and stop shape.
func (assessment AuthorityRepairAssessment) Validate() error {
	if assessment.Schema != AuthorityRepairAssessmentSchema || assessment.AuthorizationSchema != AuthorityRepairAuthorizationSchema ||
		!slices.Equal(assessment.SupportedOperations, authorityRepairSupportedOperations) {
		return errors.New("authority repair assessment identity is invalid")
	}
	counts := assessment.Counts
	for _, count := range []int{counts.Lineages, counts.CompactLineages, counts.LegacyLineages, counts.Events, counts.Bytes,
		counts.EligibleCandidates, counts.UnsupportedLineages, counts.Conflicts} {
		if count < 0 {
			return errors.New("authority repair assessment count is invalid")
		}
	}
	if counts.Lineages > authorityRepairMaxLineages || counts.Events > authorityRepairMaxEvents || counts.Bytes > authorityRepairMaxTotalBytes ||
		counts.UnsupportedLineages > authorityRepairMaxOperations || counts.Conflicts > authorityRepairMaxOperations ||
		counts.CompactLineages+counts.LegacyLineages != counts.Lineages || counts.EligibleCandidates > counts.LegacyLineages {
		return errors.New("authority repair assessment count exceeds its bound")
	}
	switch assessment.Status {
	case AuthorityRepairUnsupported, AuthorityRepairAmbiguous, AuthorityRepairConflicting, AuthorityRepairTruncated:
	default:
		return errors.New("authority repair assessment status is invalid")
	}
	if assessment.Class != "" || assessment.Cause != "" || assessment.Disposition != "" || assessment.RepositoryBinding != "" || assessment.Candidate != nil {
		return errors.New("stopped authority repair assessment contains an executable candidate")
	}
	if assessment.Status == AuthorityRepairTruncated {
		if !assessment.Truncated || assessment.TruncationCap != authorityRepairMaxLineages || assessment.TruncationScanned < 1 {
			// refusal:by-design world-action: a malformed assessment is a producer defect; the exit is fixing the code that built it
			return errors.New("truncated authority repair assessment is missing its scan bound")
		}
		return nil
	}
	if assessment.Truncated || assessment.TruncationCap != 0 || assessment.TruncationScanned != 0 {
		// refusal:by-design world-action: a malformed assessment is a producer defect; the exit is fixing the code that built it
		return errors.New("authority repair assessment truncation fields require a truncated status")
	}
	return nil
}

// AssessAuthorityRepair resolves the repository root of repo and assesses it.
func AssessAuthorityRepair(ctx context.Context, repo string) (AuthorityRepairAssessment, error) {
	root, err := (SnapshotBuilder{Repo: repo}).ResolveRepositoryRoot(ctx)
	if err != nil {
		return AuthorityRepairAssessment{}, err
	}
	return AssessAuthorityRepairAtRepositoryRoot(ctx, root)
}

// AssessAuthorityRepairAtRepositoryRoot assesses the authority store of an
// already resolved repository root. It is read-only and creates nothing.
func AssessAuthorityRepairAtRepositoryRoot(ctx context.Context, root string) (AuthorityRepairAssessment, error) {
	return assessAuthorityRepairAtRepositoryRoot(ctx, root, false)
}

// assessAuthorityRepairAtRepositoryRoot is the assessment; maintenanceOwned
// says the caller already holds the maintenance lock, so it is not probed.
func assessAuthorityRepairAtRepositoryRoot(ctx context.Context, root string, maintenanceOwned bool) (AuthorityRepairAssessment, error) {
	base, _, err := authorityRepairRoot(root)
	if err != nil {
		return AuthorityRepairAssessment{}, err
	}
	assessment := UnsupportedAuthorityRepairAssessment()
	if err := ctx.Err(); err != nil {
		return assessment, err
	}
	if _, err := os.Stat(base); os.IsNotExist(err) {
		return assessment, assessment.Validate()
	} else if err != nil {
		return assessment, err
	}
	scan := authorityRepairScan{ctx: ctx, base: base}
	scan.budget.counts = &scan.counts
	if !maintenanceOwned && probeAuthorityRepairLock(compactMaintenanceLockPath(base)).conflicts() {
		scan.conflicts++
	}
	if _, err := os.Lstat(compactBatchReconcileMarkerPath(base)); err == nil || !os.IsNotExist(err) {
		scan.conflicts++
	}
	if err := scan.scanCompact(); err != nil {
		return assessment, err
	}
	scan.finish(&assessment)
	if err := assessment.Validate(); err != nil {
		return assessment, err
	}
	return assessment, nil
}

// authorityRepairScan accumulates the compact store scan.
type authorityRepairScan struct {
	ctx         context.Context
	base        string
	counts      AuthorityRepairCounts
	budget      authorityRepairBudget
	unsupported int
	conflicts   int
	truncated   bool
	listed      int
}

// scanCompact walks base/v2. Only a context error is returned; every other
// failure is counted.
func (scan *authorityRepairScan) scanCompact() error {
	versionRoot := filepath.Join(scan.base, "v2")
	entries, err := adReadDirectoryCapped(versionRoot, authorityRepairMaxLineages)
	if os.IsNotExist(err) {
		return nil
	}
	scan.listed = len(entries)
	if errors.Is(err, errAuthorityRepairTruncated) {
		scan.truncated = true
		return nil
	}
	if err != nil {
		scan.unsupported++
		return nil
	}
	slices.SortFunc(entries, func(left, right os.DirEntry) int { return strings.Compare(left.Name(), right.Name()) })
	if probeAuthorityRepairLock(filepath.Join(versionRoot, "LOCK")).conflicts() {
		scan.conflicts++
	}
	records := map[string]CompactRecord{}
	for _, entry := range entries {
		if err := scan.ctx.Err(); err != nil {
			return err
		}
		if !entry.IsDir() && entry.Name() == "LOCK" {
			continue
		}
		scan.budget.entries++
		if scan.budget.entries > authorityRepairMaxLineages {
			scan.truncated = true
			return nil
		}
		stop, err := scan.scanEntry(filepath.Join(versionRoot, entry.Name()), entry, records)
		if err != nil || stop {
			return err
		}
	}
	violations, _ := compactAuthorityGraphViolations(records)
	scan.unsupported += len(violations)
	return nil
}

// scanEntry classifies one v2 entry. stop reports a tripped bound.
func (scan *authorityRepairScan) scanEntry(dir string, entry os.DirEntry, records map[string]CompactRecord) (bool, error) {
	if !entry.IsDir() || validateLineageID(entry.Name()) != nil {
		scan.unsupported++
		return false, nil
	}
	scan.counts.Lineages++
	scan.counts.CompactLineages++
	names, err := readAuthorityRepairDirectory(dir)
	if errors.Is(err, errAuthorityRepairTruncated) {
		scan.truncated = true
		return true, nil
	}
	if err != nil || authorityRepairHasAtomicResidue(names) {
		scan.unsupported++
		return false, nil
	}
	payload, err := scan.budget.read(scan.ctx, filepath.Join(dir, compactStateFileName))
	switch {
	case errors.Is(err, errAuthorityRepairTruncated):
		scan.truncated = true
		return true, nil
	case err != nil && scan.ctx.Err() != nil:
		return true, err
	case err != nil:
		scan.unsupported++
		return false, nil
	}
	record, err := parseCompactRecord(payload, entry.Name())
	if err != nil {
		scan.unsupported++
		return false, nil
	}
	records[entry.Name()] = record
	return false, nil
}

// finish sets the counters and the stop status.
func (scan *authorityRepairScan) finish(assessment *AuthorityRepairAssessment) {
	scan.counts.UnsupportedLineages = scan.unsupported
	scan.counts.Conflicts = scan.conflicts
	assessment.Counts = scan.counts
	switch {
	case scan.truncated:
		assessment.Status = AuthorityRepairTruncated
		assessment.Truncated = true
		assessment.TruncationCap = authorityRepairMaxLineages
		assessment.TruncationScanned = max(scan.listed, scan.budget.entries)
	case scan.conflicts > 0:
		assessment.Status = AuthorityRepairConflicting
	default:
		assessment.Status = AuthorityRepairUnsupported
	}
}

// authorityRepairBudget bounds the proof reads of one assessment.
type authorityRepairBudget struct {
	counts     *AuthorityRepairCounts
	reads      int
	proofBytes int
	entries    int
	seen       map[string]bool
}

// read returns the bytes of one regular file within the budget.
func (budget *authorityRepairBudget) read(ctx context.Context, path string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	budget.reads++
	if budget.reads > authorityRepairMaxProofReads {
		return nil, errAuthorityRepairTruncated
	}
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	size := int(info.Size())
	if !info.Mode().IsRegular() || size > authorityRepairMaxEventBytes {
		return nil, errAuthorityRepairTruncated
	}
	budget.proofBytes += size
	first := !budget.seen[path]
	if budget.proofBytes > authorityRepairMaxProofReadBytes || first && budget.counts.Bytes+size > authorityRepairMaxTotalBytes {
		return nil, errAuthorityRepairTruncated
	}
	payload, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if len(payload) != size {
		return nil, errAuthorityRepairConcurrent
	}
	if first {
		if budget.seen == nil {
			budget.seen = map[string]bool{}
		}
		budget.seen[path] = true
		budget.counts.Bytes += len(payload)
	}
	return payload, nil
}

// authorityRepairLockStatus is the observed state of a lock file.
type authorityRepairLockStatus int

const (
	authorityRepairLockAbsent authorityRepairLockStatus = iota
	authorityRepairLockReleased
	authorityRepairLockHeld
	authorityRepairLockUnknown
)

func (status authorityRepairLockStatus) conflicts() bool {
	return status == authorityRepairLockHeld || status == authorityRepairLockUnknown
}

// probeAuthorityRepairLock tries the lock without blocking and releases it
// at once; it never creates the file.
func probeAuthorityRepairLock(path string) authorityRepairLockStatus {
	file, err := os.OpenFile(path, os.O_RDWR, 0)
	if os.IsNotExist(err) {
		return authorityRepairLockAbsent
	}
	if err != nil {
		return authorityRepairLockUnknown
	}
	defer func() { _ = file.Close() }()
	locked, err := tryLockFile(file)
	if err != nil {
		return authorityRepairLockUnknown
	}
	if !locked {
		return authorityRepairLockHeld
	}
	if unlockFile(file) != nil {
		return authorityRepairLockUnknown
	}
	return authorityRepairLockReleased
}

// authorityRepairHasAtomicResidue reports an interrupted atomic write.
func authorityRepairHasAtomicResidue(names []string) bool {
	return slices.ContainsFunc(names, func(name string) bool { return strings.HasPrefix(name, ".atomic-") })
}

// readAuthorityRepairDirectory lists at most authorityRepairMaxEvents names.
func readAuthorityRepairDirectory(dir string) ([]string, error) {
	entries, err := adReadDirectoryCapped(dir, authorityRepairMaxEvents)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names, nil
}

// adReadDirectoryCapped lists at most limit+1 entries in directory order;
// more than limit returns the entries read and errAuthorityRepairTruncated.
func adReadDirectoryCapped(dir string, limit int) ([]os.DirEntry, error) {
	directory, err := os.Open(dir)
	if err != nil {
		return nil, err
	}
	defer func() { _ = directory.Close() }()
	entries, err := directory.ReadDir(limit + 1)
	if err != nil && err != io.EOF {
		return nil, err
	}
	if len(entries) > limit {
		return entries, errAuthorityRepairTruncated
	}
	return entries, nil
}

// authorityRepairRoot resolves the authority root and the repository binding
// of a repository root: both derive from the absolute, symlink-resolved Git
// common directory.
func authorityRepairRoot(root string) (string, string, error) {
	absolute, err := filepath.Abs(root)
	if err != nil {
		return "", "", err
	}
	resolved, err := filepath.EvalSymlinks(absolute)
	if err != nil {
		return "", "", err
	}
	common, err := adGitCommonDirectory(resolved)
	if err != nil {
		return "", "", err
	}
	if info, err := os.Stat(common); err != nil || !info.IsDir() {
		return "", "", errors.New("repository common directory is invalid")
	}
	sum := sha256.Sum256([]byte(adRepositoryBindingDomain + common))
	return filepath.Join(common, "lsh", "review-transactions"), "sha256:" + hex.EncodeToString(sum[:]), nil
}

// adGitCommonDirectory finds the Git common directory of a resolved root,
// following worktree metadata when .git is a file.
func adGitCommonDirectory(root string) (string, error) {
	dotGit := filepath.Join(root, ".git")
	info, err := os.Stat(dotGit)
	if err != nil {
		return "", err
	}
	if info.IsDir() {
		return dotGit, nil
	}
	line, ok, err := adReadGitMetadataLine(dotGit)
	if err != nil {
		return "", err
	}
	if !ok || !strings.HasPrefix(line, "gitdir: ") {
		return "", errors.New("repository worktree metadata is invalid")
	}
	gitDir, err := adResolveGitPath(root, strings.TrimPrefix(line, "gitdir: "))
	if err != nil {
		return "", err
	}
	line, ok, err = adReadGitMetadataLine(filepath.Join(gitDir, "commondir"))
	if os.IsNotExist(err) {
		return gitDir, nil
	}
	if err != nil {
		return "", err
	}
	if !ok || line == "" {
		return "", errors.New("repository common-directory metadata is invalid")
	}
	return adResolveGitPath(gitDir, line)
}

// adReadGitMetadataLine reads a small Git metadata file holding one line.
// ok is false for an oversized file, a CR, or more than one line.
func adReadGitMetadataLine(path string) (string, bool, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", false, err
	}
	defer func() { _ = file.Close() }()
	payload, err := io.ReadAll(io.LimitReader(file, adGitMetadataMaxBytes+1))
	if err != nil {
		return "", false, err
	}
	if len(payload) > adGitMetadataMaxBytes || bytes.ContainsRune(payload, '\r') {
		return "", false, nil
	}
	payload = bytes.TrimSuffix(payload, []byte("\n"))
	if bytes.ContainsRune(payload, '\n') {
		return "", false, nil
	}
	return string(payload), true, nil
}

// adResolveGitPath joins a relative metadata path to dir and resolves
// symlinks.
func adResolveGitPath(dir, path string) (string, error) {
	if !filepath.IsAbs(path) {
		path = filepath.Join(dir, path)
	}
	return filepath.EvalSymlinks(path)
}
