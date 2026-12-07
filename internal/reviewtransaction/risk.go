package reviewtransaction

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

// This file decides how much review a frozen candidate needs and explains the
// decision. It is security gating: whenever the evidence is ambiguous the
// decision falls toward the higher tier.

// LargeChangeLines is the authored-line volume at which a change to the
// review-authority files counts as a hot path on its own.
const LargeChangeLines = 400

// MaxCorrectionChangedLines caps the lines a bounded correction may change.
const MaxCorrectionChangedLines = 200

// RiskLevel is the review tier of a candidate.
type RiskLevel string

const (
	RiskLow    RiskLevel = "low"
	RiskMedium RiskLevel = "medium"
	RiskHigh   RiskLevel = "high"
)

// RiskSignal names a category of evidence that forces the high tier.
type RiskSignal string

const (
	SignalAuth            RiskSignal = "auth"
	SignalUpdate          RiskSignal = "update"
	SignalSecurity        RiskSignal = "security"
	SignalPayments        RiskSignal = "payments"
	SignalDataExposure    RiskSignal = "data_exposure"
	SignalDataLoss        RiskSignal = "data_loss"
	SignalPermissions     RiskSignal = "permissions"
	SignalShellProcess    RiskSignal = "shell_process"
	SignalDangerousSink   RiskSignal = "dangerous_sink"
	SignalAgentEscalation RiskSignal = "agent_escalation"
)

// RiskReasonCode names the kind of evidence a RiskReason carries. The codes
// are published contract strings.
type RiskReasonCode string

const (
	RiskReasonHotPath             RiskReasonCode = "hot_path"
	RiskReasonServiceToken        RiskReasonCode = "service_token"
	RiskReasonShellSource         RiskReasonCode = "shell_source"
	RiskReasonProcessBoundary     RiskReasonCode = "process_boundary"
	RiskReasonDangerousSink       RiskReasonCode = "dangerous_sink"
	RiskReasonProcessScanLimit    RiskReasonCode = "process_scan_limit"
	RiskReasonExecutableMode      RiskReasonCode = "executable_mode"
	RiskReasonLargeChange         RiskReasonCode = "large_change"
	RiskReasonNonExecutableOnly   RiskReasonCode = "non_executable_only"
	RiskReasonConfigurationChange RiskReasonCode = "configuration_change"
	RiskReasonExecutableChange    RiskReasonCode = "executable_change"
	RiskReasonEmptyContent        RiskReasonCode = "empty_content"
	RiskReasonAgentEscalation     RiskReasonCode = "agent_escalation"
)

// DiffStat is the per-path line and mode summary of a frozen candidate.
// Modes are six-digit octal Git modes, 000000 for an absent side.
type DiffStat struct {
	Path      string
	Additions int
	Deletions int
	Binary    bool
	Generated bool
	ModeOnly  bool
	OldMode   string
	NewMode   string
}

// RiskReason is one human-readable piece of evidence behind a tier.
type RiskReason struct {
	Code    RiskReasonCode `json:"code"`
	Signal  RiskSignal     `json:"signal,omitempty"`
	Path    string         `json:"path,omitempty"`
	OldMode string         `json:"old_mode,omitempty"`
	NewMode string         `json:"new_mode,omitempty"`
}

// RiskAssessment is the tier of a candidate with its line count and reasons.
// DominantLens is never derived here; it is only carried by frozen records.
type RiskAssessment struct {
	Level        RiskLevel    `json:"level"`
	ChangedLines int          `json:"changed_lines"`
	Reasons      []RiskReason `json:"reasons"`
	DominantLens string       `json:"-"`
}

// RiskInput is the evidence ClassifyRisk turns into a tier.
type RiskInput struct {
	Stats                     []DiffStat
	Signals                   []RiskSignal
	OnlyPassiveContentChanges bool
	TouchesConfiguration      bool
}

// processBoundaryScanByteLimit bounds how many blob and diff bytes one
// assessment reads. Tests lower it.
var processBoundaryScanByteLimit int64 = 8 << 20

// ---------------------------------------------------------------------------
// Lens policy

// rkFocusLenses maps a review focus word to its canonical lens.
var rkFocusLenses = map[string]string{
	"risk":        LensRisk,
	"resilience":  LensResilience,
	"readability": LensReadability,
	"reliability": LensReliability,
}

// reviewFocusLens resolves a focus word, trimmed of white space.
func reviewFocusLens(focus string) (string, bool) {
	lens, ok := rkFocusLenses[strings.TrimSpace(focus)]
	return lens, ok
}

// rkUnsupportedFocus is the single refusal for a focus that names no lens.
func rkUnsupportedFocus(focus string) error {
	return fmt.Errorf("unsupported review focus %q", focus)
}

// SelectReviewLenses applies the 0/1/4 lens policy: no reviewer for low, the
// focused lens for medium and every lens for high.
func SelectReviewLenses(assessment RiskAssessment, focus string) ([]string, error) {
	if assessment.DominantLens != "" {
		if assessment.Level != RiskMedium || assessment.DominantLens != LensReadability {
			return nil, fmt.Errorf("unsupported dominant review lens %q for risk %q", assessment.DominantLens, assessment.Level)
		}
		if _, ok := reviewFocusLens(focus); !ok {
			return nil, rkUnsupportedFocus(focus)
		}
		return []string{assessment.DominantLens}, nil
	}
	switch assessment.Level {
	case RiskLow:
		return []string{}, nil
	case RiskMedium:
		lens, ok := reviewFocusLens(focus)
		if !ok {
			return nil, rkUnsupportedFocus(focus)
		}
		return []string{lens}, nil
	case RiskHigh:
		return append([]string(nil), supportedLenses...), nil
	default:
		return nil, fmt.Errorf("unsupported review risk %q", assessment.Level)
	}
}

// ReviewLensFor resolves a focus word or an exact canonical lens name.
func ReviewLensFor(name string) (string, bool) {
	trimmed := strings.TrimSpace(name)
	if lens, ok := reviewFocusLens(trimmed); ok {
		return lens, true
	}
	if stringIndex(supportedLenses, trimmed) >= 0 {
		return trimmed, true
	}
	return "", false
}

// SelectAgentReviewLenses validates an explicit lens choice and returns it in
// canonical order.
func SelectAgentReviewLenses(assessment RiskAssessment, lenses []string) ([]string, error) {
	if assessment.Level != RiskMedium && assessment.Level != RiskHigh {
		return nil, fmt.Errorf("an agent lens selection needs a medium or high risk review, not %q", assessment.Level) // refusal:by-design world-action: the tier comes from the candidate; the exit is a different change or no explicit lens choice
	}
	chosen := map[string]bool{}
	for _, name := range lenses {
		lens, ok := ReviewLensFor(name)
		if !ok {
			return nil, fmt.Errorf("unknown review lens %q", name) // refusal:by-design world-action: the exit is to name a supported lens
		}
		if chosen[lens] {
			return nil, fmt.Errorf("repeated review lens %q", lens) // refusal:by-design world-action: the exit is to name each lens once
		}
		chosen[lens] = true
	}
	selected := []string{}
	for _, lens := range supportedLenses {
		if chosen[lens] {
			selected = append(selected, lens)
		}
	}
	if len(selected) == 0 {
		return nil, errors.New("an agent lens selection names no lens") // refusal:by-design world-action: the exit is to name at least one lens
	}
	return selected, nil
}

// ---------------------------------------------------------------------------
// Counting, budgets and logical paths

// normalizeLogicalPath accepts only clean, relative, slash-separated paths.
func normalizeLogicalPath(value string) (string, error) {
	if value == "" || strings.ContainsRune(value, 0) || strings.ContainsRune(value, '\\') || strings.HasPrefix(value, "/") {
		return "", fmt.Errorf("invalid logical path %q", value)
	}
	cleaned := path.Clean(value)
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") || cleaned != value {
		return "", fmt.Errorf("logical path is not canonical: %q", value)
	}
	return value, nil
}

// CountChangedLines sums authored additions and deletions, skipping binary,
// mode-only and generated golden stats.
func CountChangedLines(stats []DiffStat) (int, error) {
	seen := make(map[string]struct{}, len(stats))
	total := 0
	for _, stat := range stats {
		logicalPath, err := normalizeLogicalPath(stat.Path)
		if err != nil {
			return 0, err
		}
		if _, duplicate := seen[logicalPath]; duplicate {
			return 0, fmt.Errorf("duplicate diff stat path %q", logicalPath)
		}
		seen[logicalPath] = struct{}{}
		if stat.Additions < 0 || stat.Deletions < 0 {
			return 0, fmt.Errorf("negative diff stat for %q", logicalPath)
		}
		if isGeneratedGoldenPath(logicalPath) || stat.Binary || stat.ModeOnly {
			continue
		}
		total += stat.Additions + stat.Deletions
	}
	return total, nil
}

// CorrectionBudget is half the original changed lines, rounded up, capped at
// MaxCorrectionChangedLines.
func CorrectionBudget(originalChangedLines int) (int, error) {
	if originalChangedLines < 0 {
		return 0, errors.New("original changed lines cannot be negative")
	}
	half := originalChangedLines/2 + originalChangedLines%2
	return min(MaxCorrectionChangedLines, half), nil
}

// CompactCorrectionBudget is CorrectionBudget with a floor of two lines for
// any non-empty original change.
func CompactCorrectionBudget(originalChangedLines int) (int, error) {
	budget, err := CorrectionBudget(originalChangedLines)
	if err != nil {
		return 0, err
	}
	if originalChangedLines > 0 && budget < 2 {
		budget = 2
	}
	return budget, nil
}

// ---------------------------------------------------------------------------
// Tier classification

// validRiskSignal reports whether the classifier accepts signal.
func validRiskSignal(signal RiskSignal) bool {
	switch signal {
	case SignalAuth, SignalUpdate, SignalSecurity, SignalPayments, SignalDataExposure,
		SignalDataLoss, SignalPermissions, SignalShellProcess, SignalDangerousSink:
		return true
	}
	return false
}

// hasHighSignal reports whether any signal is present.
func hasHighSignal(signals []RiskSignal) bool {
	return len(signals) > 0
}

// ClassifyRisk turns evidence into a tier. Volume never changes the tier.
func ClassifyRisk(input RiskInput) (RiskLevel, error) {
	if _, err := CountChangedLines(input.Stats); err != nil {
		return "", err
	}
	for _, signal := range input.Signals {
		if !validRiskSignal(signal) {
			return "", fmt.Errorf("unknown risk signal %q", signal)
		}
	}
	if hasHighSignal(input.Signals) || touchesHotPath(input.Stats) {
		return RiskHigh, nil
	}
	if input.OnlyPassiveContentChanges && !input.TouchesConfiguration {
		return RiskLow, nil
	}
	return RiskMedium, nil
}

// touchesHotPath reports a hot-path name outside generated goldens, or a
// large change to the review-authority files.
func touchesHotPath(stats []DiffStat) bool {
	for _, stat := range stats {
		if !isGeneratedGoldenPath(stat.Path) && len(hotPathRiskSignals(stat.Path)) > 0 {
			return true
		}
	}
	return isLargeAuthorityChange(stats)
}

// isLargeAuthorityChange reports whether the counted lines of the
// review-authority files reach LargeChangeLines.
func isLargeAuthorityChange(stats []DiffStat) bool {
	total := 0
	for _, stat := range stats {
		if isCountedAuthorityStat(stat) {
			total += stat.Additions + stat.Deletions
		}
	}
	return total >= LargeChangeLines
}

// isCountedAuthorityStat reports a textual change to a review-authority file.
func isCountedAuthorityStat(stat DiffStat) bool {
	return isNativeReviewAuthorityPath(stat.Path) && !stat.Binary && !stat.ModeOnly
}

// riskLevelFromReasons derives the tier the reasons alone explain.
func riskLevelFromReasons(reasons []RiskReason) RiskLevel {
	for _, reason := range reasons {
		if reason.Signal != "" {
			return RiskHigh
		}
	}
	if len(reasons) == 1 && reasons[0].Code == RiskReasonNonExecutableOnly {
		return RiskLow
	}
	return RiskMedium
}

// ---------------------------------------------------------------------------
// Path classification

// asciiLower lowers A-Z only and keeps every other byte.
func asciiLower(value string) string {
	buffer := []byte(value)
	for index, character := range buffer {
		if character >= 'A' && character <= 'Z' {
			buffer[index] = character + ('a' - 'A')
		}
	}
	return string(buffer)
}

// isTestRiskPath reports test files by directory or file-name convention.
func isTestRiskPath(logicalPath string) bool {
	segments := strings.Split(asciiLower(logicalPath), "/")
	name := segments[len(segments)-1]
	for _, directory := range segments[:len(segments)-1] {
		if directory == "__tests__" || directory == "testdata" {
			return true
		}
	}
	return strings.HasSuffix(name, "_test.go") ||
		strings.Contains(name, ".test.") ||
		strings.Contains(name, ".spec.") ||
		(strings.HasPrefix(name, "test_") && strings.HasSuffix(name, ".py")) ||
		strings.HasSuffix(name, "_test.py")
}

var rkConfigurationNames = map[string]struct{}{
	"go.mod": {}, "go.sum": {}, "package.json": {}, "package-lock.json": {}, "pnpm-lock.yaml": {},
	"yarn.lock": {}, "dockerfile": {}, "makefile": {},
}

var rkConfigurationExtensions = map[string]struct{}{
	".json": {}, ".yaml": {}, ".yml": {}, ".toml": {}, ".ini": {}, ".env": {},
}

// isConfigurationReviewPath reports configuration files by name or extension.
func isConfigurationReviewPath(logicalPath string) bool {
	base := strings.ToLower(path.Base(logicalPath))
	if base == ".env" || strings.HasPrefix(base, ".env.") {
		return true
	}
	if _, ok := rkConfigurationNames[base]; ok {
		return true
	}
	_, ok := rkConfigurationExtensions[path.Ext(base)]
	return ok
}

// isShellReviewPath reports shell sources and workflow definitions.
func isShellReviewPath(logicalPath string) bool {
	switch asciiLower(path.Ext(logicalPath)) {
	case ".sh", ".bash", ".zsh":
		return true
	case ".yml", ".yaml":
		return strings.HasPrefix(logicalPath, ".github/workflows/")
	}
	return false
}

// semanticSourceExtensions lists the extensions whose names and contents are
// scanned as source code.
var semanticSourceExtensions = map[string]struct{}{
	".bash": {}, ".c": {}, ".cc": {}, ".cpp": {}, ".cs": {}, ".go": {}, ".h": {}, ".hpp": {},
	".java": {}, ".js": {}, ".jsx": {}, ".kt": {}, ".kts": {}, ".php": {}, ".py": {}, ".rb": {},
	".rs": {}, ".sh": {}, ".ts": {}, ".tsx": {}, ".zsh": {},
}

func rkSemanticSourceExtension(logicalPath string) bool {
	_, ok := semanticSourceExtensions[asciiLower(path.Ext(logicalPath))]
	return ok
}

var rkExcludedRiskSegments = map[string]struct{}{
	"docs": {}, "testdata": {}, "fixture": {}, "fixtures": {}, "__fixtures__": {},
}

// hasExcludedRiskSegment reports documentation and fixture locations.
func hasExcludedRiskSegment(logicalPath string) bool {
	for _, segment := range strings.Split(logicalPath, "/") {
		if _, ok := rkExcludedRiskSegments[asciiLower(segment)]; ok {
			return true
		}
	}
	return false
}

// stripSemanticPathExtension removes a segment's extension when it is a
// source extension or the segment names a configuration file.
func stripSemanticPathExtension(segment string) string {
	extension := path.Ext(segment)
	if extension == "" {
		return segment
	}
	if _, ok := semanticSourceExtensions[asciiLower(extension)]; ok || isConfigurationReviewPath(segment) {
		return strings.TrimSuffix(segment, extension)
	}
	return segment
}

// hasAdjacentServiceTokenTokens reports a "service" token directly followed
// by a "token" token.
func hasAdjacentServiceTokenTokens(tokens []string) bool {
	for index := 0; index+1 < len(tokens); index++ {
		if tokens[index] == "service" && tokens[index+1] == "token" {
			return true
		}
	}
	return false
}

// isServiceTokenReviewPath reports a path segment naming a service token.
func isServiceTokenReviewPath(logicalPath string) bool {
	for _, segment := range strings.Split(logicalPath, "/") {
		stem := asciiLower(stripSemanticPathExtension(segment))
		tokens := strings.FieldsFunc(stem, func(r rune) bool { return r == '-' || r == '_' })
		if hasAdjacentServiceTokenTokens(tokens) {
			return true
		}
	}
	return false
}

var rkHotPathTokens = map[string]RiskSignal{
	"auth":     SignalAuth,
	"security": SignalSecurity,
	"webhook":  SignalSecurity,
	"payments": SignalPayments,
}

// hotPathRiskSignals returns the signals a non-test path name carries.
func hotPathRiskSignals(logicalPath string) []RiskSignal {
	if isTestRiskPath(logicalPath) {
		return nil
	}
	tokens := strings.FieldsFunc(asciiLower(logicalPath), func(r rune) bool {
		return r == '/' || r == '\\' || r == '.' || r == '-' || r == '_'
	})
	var signals []RiskSignal
	for _, token := range tokens {
		if signal, ok := rkHotPathTokens[token]; ok {
			signals = append(signals, signal)
		}
	}
	return canonicalRiskSignals(signals)
}

// executableModeChanged reports a change of the executable bits between two
// parseable octal modes.
func executableModeChanged(oldMode, newMode string) bool {
	if oldMode == "" || newMode == "" {
		return false
	}
	oldValue, err := strconv.ParseUint(oldMode, 8, 32)
	if err != nil {
		return false
	}
	newValue, err := strconv.ParseUint(newMode, 8, 32)
	if err != nil {
		return false
	}
	return oldValue&0o111 != newValue&0o111
}

var rkReviewAuthorityPaths = map[string]struct{}{
	"internal/reviewtransaction/compact.go":       {},
	"internal/reviewtransaction/transaction.go":   {},
	"internal/reviewtransaction/compact_store.go": {},
	"internal/reviewtransaction/store.go":         {},
	"internal/reviewtransaction/compact_gate.go":  {},
	"internal/reviewtransaction/gate.go":          {},
}

// isNativeReviewAuthorityPath reports the files that hold review authority.
func isNativeReviewAuthorityPath(logicalPath string) bool {
	_, ok := rkReviewAuthorityPaths[logicalPath]
	return ok
}

// isInspectableStat reports a textual, authored change with lines.
func isInspectableStat(stat DiffStat) bool {
	return stat.Additions+stat.Deletions != 0 && !stat.Binary && !stat.ModeOnly && !stat.Generated && !isGeneratedGoldenPath(stat.Path)
}

// isSemanticRiskEligible reports stats whose names are classified.
func isSemanticRiskEligible(stat DiffStat) bool {
	if !isInspectableStat(stat) || hasExcludedRiskSegment(stat.Path) {
		return false
	}
	if strings.HasPrefix(asciiLower(path.Base(stat.Path)), "readme") {
		return false
	}
	return rkSemanticSourceExtension(stat.Path) || isConfigurationReviewPath(stat.Path)
}

// isContentScanEligible reports stats whose added lines are scanned.
func isContentScanEligible(stat DiffStat) bool {
	if !isInspectableStat(stat) || hasExcludedRiskSegment(stat.Path) {
		return false
	}
	return rkSemanticSourceExtension(stat.Path) || asciiLower(path.Ext(stat.Path)) == ".txt" || isConfigurationReviewPath(stat.Path)
}

// isEmptyContentStat reports a textual stat without changed lines.
func isEmptyContentStat(stat DiffStat) bool {
	return !stat.Binary && !stat.ModeOnly && stat.Additions+stat.Deletions == 0
}

// isPassiveDocumentExtension reports document and image extensions that may
// qualify as passive content.
func isPassiveDocumentExtension(logicalPath string) bool {
	switch strings.ToLower(path.Ext(logicalPath)) {
	case ".md":
		return !isOperationalMarkdownPath(logicalPath)
	case ".mdx", ".rst", ".adoc", ".png", ".jpg", ".jpeg", ".gif":
		return true
	}
	return false
}

var rkOperationalSegments = map[string]struct{}{
	".agent": {}, ".agents": {}, ".claude": {}, "openspec": {}, "runtime": {},
}

var rkOperationalTokens = map[string]struct{}{
	"agent": {}, "agents": {}, "skill": {}, "skills": {}, "prompt": {}, "prompts": {},
	"instruction": {}, "instructions": {}, "orchestrator": {}, "orchestrators": {},
	"workflow": {}, "workflows": {},
}

// isOperationalMarkdownPath reports markdown that steers agents rather than
// informing readers.
func isOperationalMarkdownPath(logicalPath string) bool {
	segments := strings.Split(asciiLower(logicalPath), "/")
	switch segments[len(segments)-1] {
	case "agents.md", "claude.md", "skill.md":
		return true
	}
	if len(segments) >= 2 && segments[0] == "internal" {
		switch segments[1] {
		case "runtime", "assets", "templates":
			return true
		}
	}
	for _, segment := range segments {
		if _, ok := rkOperationalSegments[segment]; ok {
			return true
		}
		stem := strings.TrimSuffix(segment, path.Ext(segment))
		tokens := strings.FieldsFunc(stem, func(r rune) bool {
			return (r < 'a' || r > 'z') && (r < '0' || r > '9')
		})
		for _, token := range tokens {
			if _, ok := rkOperationalTokens[token]; ok {
				return true
			}
		}
	}
	return false
}

var rkPassiveExcludedWords = map[string]struct{}{
	"agent": {}, "agents": {}, "command": {}, "commands": {}, "prompt": {}, "prompts": {},
	"rule": {}, "rules": {}, "runtime": {}, "runtimes": {}, "skill": {}, "skills": {},
	"workflow": {}, "workflows": {},
}

// isPassiveContentCandidatePath reports a path that may be proven passive by
// its content.
func isPassiveContentCandidatePath(logicalPath string) bool {
	if !isPassiveDocumentExtension(logicalPath) || isConfigurationReviewPath(logicalPath) {
		return false
	}
	lowered := asciiLower(logicalPath)
	if strings.HasPrefix(lowered, "internal/assets/") {
		return false
	}
	segments := strings.Split(lowered, "/")
	base := segments[len(segments)-1]
	switch base {
	case "agents.md", "claude.md", "tools.md", "skill.md":
		return false
	}
	stem := strings.TrimSuffix(base, path.Ext(base))
	for _, token := range strings.FieldsFunc(stem, func(r rune) bool {
		return r == '-' || r == '_' || r == '.' || r == ' '
	}) {
		if _, ok := rkPassiveExcludedWords[token]; ok {
			return false
		}
	}
	for _, segment := range segments {
		if segment == ".github" || segment == ".claude" {
			return false
		}
		if _, ok := rkPassiveExcludedWords[segment]; ok {
			return false
		}
	}
	return true
}

// isPassiveImageExtension reports the image formats proven by signature.
func isPassiveImageExtension(logicalPath string) bool {
	switch strings.ToLower(path.Ext(logicalPath)) {
	case ".png", ".jpg", ".jpeg", ".gif":
		return true
	}
	return false
}

// isRegularNonExecutableGitMode reports an absent side or a plain file.
func isRegularNonExecutableGitMode(mode string) bool {
	return mode == "" || mode == "000000" || mode == "100644"
}

// isPassiveContentCandidateStat reports a stat that may be proven passive.
func isPassiveContentCandidateStat(stat DiffStat) bool {
	if stat.Binary && !isPassiveImageExtension(stat.Path) {
		return false
	}
	if stat.ModeOnly || !isPassiveContentCandidatePath(stat.Path) {
		return false
	}
	return isRegularNonExecutableGitMode(stat.OldMode) && isRegularNonExecutableGitMode(stat.NewMode)
}

// ---------------------------------------------------------------------------
// Reason derivation

// deriveSnapshotRiskReasons collects the name and mode evidence of the stats.
// activeContent holds paths whose bytes contradicted a passive nomination.
func deriveSnapshotRiskReasons(stats []DiffStat, activeContent map[string]struct{}) []RiskReason {
	largeAuthority := isLargeAuthorityChange(stats)
	var reasons []RiskReason
	for _, stat := range stats {
		if isSemanticRiskEligible(stat) {
			if isServiceTokenReviewPath(stat.Path) && !isTestRiskPath(stat.Path) {
				reasons = append(reasons, RiskReason{Code: RiskReasonServiceToken, Signal: SignalAuth, Path: stat.Path})
			}
			if isShellReviewPath(stat.Path) {
				reasons = append(reasons, RiskReason{Code: RiskReasonShellSource, Signal: SignalShellProcess, Path: stat.Path})
			}
		}
		if executableModeChanged(stat.OldMode, stat.NewMode) {
			reasons = append(reasons, RiskReason{Code: RiskReasonExecutableMode, Signal: SignalPermissions, Path: stat.Path, OldMode: stat.OldMode, NewMode: stat.NewMode})
		}
		if !isGeneratedGoldenPath(stat.Path) {
			for _, signal := range hotPathRiskSignals(stat.Path) {
				reasons = append(reasons, RiskReason{Code: RiskReasonHotPath, Signal: signal, Path: stat.Path})
			}
		}
		if largeAuthority && isCountedAuthorityStat(stat) {
			reasons = append(reasons, RiskReason{Code: RiskReasonHotPath, Signal: SignalAuth, Path: stat.Path})
		}
	}
	if len(reasons) == 0 {
		reasons = append(reasons, fallbackRiskReason(stats, activeContent))
	}
	return canonicalRiskReasons(reasons)
}

// fallbackRiskReason explains a tier that no signal raised.
func fallbackRiskReason(stats []DiffStat, activeContent map[string]struct{}) RiskReason {
	for _, stat := range stats {
		if isGeneratedGoldenPath(stat.Path) {
			continue
		}
		if isConfigurationReviewPath(stat.Path) {
			return RiskReason{Code: RiskReasonConfigurationChange, Path: stat.Path}
		}
		_, active := activeContent[stat.Path]
		if active || !isPassiveContentCandidateStat(stat) {
			if isEmptyContentStat(stat) {
				return RiskReason{Code: RiskReasonEmptyContent, Path: stat.Path}
			}
			return RiskReason{Code: RiskReasonExecutableChange, Path: stat.Path}
		}
	}
	return RiskReason{Code: RiskReasonNonExecutableOnly}
}

// canonicalRiskReasons sorts the reasons and keeps the first one of each
// code and signal pair. The result is never nil.
func canonicalRiskReasons(reasons []RiskReason) []RiskReason {
	sorted := append([]RiskReason(nil), reasons...)
	sort.SliceStable(sorted, func(left, right int) bool {
		a, b := sorted[left], sorted[right]
		if a.Code != b.Code {
			return a.Code < b.Code
		}
		if a.Signal != b.Signal {
			return a.Signal < b.Signal
		}
		if a.Path != b.Path {
			return a.Path < b.Path
		}
		if a.OldMode != b.OldMode {
			return a.OldMode < b.OldMode
		}
		return a.NewMode < b.NewMode
	})
	canonical := make([]RiskReason, 0, len(sorted))
	for _, reason := range sorted {
		if len(canonical) > 0 {
			last := canonical[len(canonical)-1]
			if last.Code == reason.Code && last.Signal == reason.Signal {
				continue
			}
		}
		canonical = append(canonical, reason)
	}
	return canonical
}

// removeFallbackRiskReasons drops the reasons that only explain an absence
// of signals.
func removeFallbackRiskReasons(reasons []RiskReason) []RiskReason {
	kept := make([]RiskReason, 0, len(reasons))
	for _, reason := range reasons {
		switch reason.Code {
		case RiskReasonNonExecutableOnly, RiskReasonConfigurationChange, RiskReasonExecutableChange, RiskReasonEmptyContent:
			continue
		}
		kept = append(kept, reason)
	}
	return kept
}

// riskSignalsFromReasons lists the distinct signals of the reasons.
func riskSignalsFromReasons(reasons []RiskReason) []RiskSignal {
	var signals []RiskSignal
	for _, reason := range reasons {
		if reason.Signal != "" {
			signals = append(signals, reason.Signal)
		}
	}
	return canonicalRiskSignals(signals)
}

// canonicalRiskSignals sorts and de-duplicates; the result is never nil.
func canonicalRiskSignals(signals []RiskSignal) []RiskSignal {
	sorted := append([]RiskSignal(nil), signals...)
	sort.Slice(sorted, func(left, right int) bool { return sorted[left] < sorted[right] })
	canonical := make([]RiskSignal, 0, len(sorted))
	for _, signal := range sorted {
		if len(canonical) > 0 && canonical[len(canonical)-1] == signal {
			continue
		}
		canonical = append(canonical, signal)
	}
	return canonical
}

// deriveSemanticRiskSignals returns the name and mode signals of the stats,
// without hot-path signals.
func deriveSemanticRiskSignals(stats []DiffStat) []RiskSignal {
	var signals []RiskSignal
	for _, reason := range deriveSnapshotRiskReasons(stats, nil) {
		switch reason.Code {
		case RiskReasonServiceToken, RiskReasonShellSource, RiskReasonExecutableMode:
			signals = append(signals, reason.Signal)
		}
	}
	return canonicalRiskSignals(signals)
}

// ---------------------------------------------------------------------------
// Snapshot assessment

// AssessSnapshotRisk classifies a frozen candidate and explains the tier.
func (builder SnapshotBuilder) AssessSnapshotRisk(ctx context.Context, snapshot Snapshot) (RiskAssessment, error) {
	stats, err := builder.DiffStats(ctx, snapshot)
	if err != nil {
		return RiskAssessment{}, err
	}
	changedLines, err := CountChangedLines(stats)
	if err != nil {
		return RiskAssessment{}, err
	}
	active, err := builder.activePassiveContentPaths(ctx, snapshot, stats)
	if err != nil {
		return RiskAssessment{}, err
	}
	reasons := deriveSnapshotRiskReasons(stats, active)
	processReasons, err := builder.processBoundaryRiskReasons(ctx, snapshot, stats)
	if err != nil {
		return RiskAssessment{}, err
	}
	if len(processReasons) > 0 {
		reasons = canonicalRiskReasons(append(removeFallbackRiskReasons(reasons), processReasons...))
	}
	onlyPassive, touchesConfiguration := true, false
	for _, stat := range stats {
		if isGeneratedGoldenPath(stat.Path) {
			continue
		}
		if _, isActive := active[stat.Path]; isActive || !isPassiveContentCandidateStat(stat) {
			onlyPassive = false
		}
		if isConfigurationReviewPath(stat.Path) {
			touchesConfiguration = true
		}
	}
	level, err := ClassifyRisk(RiskInput{
		Stats:                     stats,
		Signals:                   riskSignalsFromReasons(reasons),
		OnlyPassiveContentChanges: onlyPassive,
		TouchesConfiguration:      touchesConfiguration,
	})
	if err != nil {
		return RiskAssessment{}, err
	}
	if explained := riskLevelFromReasons(reasons); explained != level {
		return RiskAssessment{}, fmt.Errorf("review tier %q is not explained by its reasons (%q)", level, explained)
	}
	return RiskAssessment{Level: level, ChangedLines: changedLines, Reasons: reasons}, nil
}

// ClassifySnapshotRisk returns the tier and plain changed-line count.
func (builder SnapshotBuilder) ClassifySnapshotRisk(ctx context.Context, snapshot Snapshot) (RiskLevel, int, error) {
	assessment, err := builder.AssessSnapshotRisk(ctx, snapshot)
	if err != nil {
		return "", 0, err
	}
	return assessment.Level, assessment.ChangedLines, nil
}

// ---------------------------------------------------------------------------
// Passive content proof

// activePassiveContentPaths reads the blobs of passive nominations and
// returns the paths whose bytes are not passive. Over the byte budget every
// nomination is treated as active.
func (builder SnapshotBuilder) activePassiveContentPaths(ctx context.Context, snapshot Snapshot, stats []DiffStat) (map[string]struct{}, error) {
	var candidates []DiffStat
	for _, stat := range stats {
		if !isGeneratedGoldenPath(stat.Path) && isPassiveContentCandidateStat(stat) {
			candidates = append(candidates, stat)
		}
	}
	if len(candidates) == 0 {
		return nil, nil
	}
	repo, err := builder.repositoryRoot(ctx)
	if err != nil {
		return nil, err
	}
	paths := make([]string, len(candidates))
	for index, candidate := range candidates {
		paths[index] = candidate.Path
	}
	allActive := func() map[string]struct{} {
		active := make(map[string]struct{}, len(candidates))
		for _, candidate := range candidates {
			active[candidate.Path] = struct{}{}
		}
		return active
	}
	trees := [2]string{snapshot.BaseTree, snapshot.CandidateTree}
	var listings [2]map[string]treeBlob
	var listedBytes int64
	for side, tree := range trees {
		blobs, err := treeBlobSizes(ctx, repo, tree, paths)
		if err != nil {
			return nil, err
		}
		listings[side] = make(map[string]treeBlob, len(blobs))
		for _, blob := range blobs {
			listedBytes += blob.size
			listings[side][blob.path] = blob
		}
	}
	if listedBytes > processBoundaryScanByteLimit {
		return allActive(), nil
	}
	var reserved int64
	var oids []string
	for _, candidate := range candidates {
		for side, mode := range [2]string{candidate.OldMode, candidate.NewMode} {
			if mode == "" || mode == "000000" {
				continue
			}
			blob, ok := listings[side][candidate.Path]
			if !ok {
				return nil, fmt.Errorf("read immutable passive candidate %q: blob is absent from tree inventory", candidate.Path) // refusal:by-design world-action: Git contradicted its own tree listing; the exit is to repair the object store
			}
			record := catFileBatchRecordBytes(blob.oid, blob.size)
			if record >= processBoundaryScanByteLimit-reserved {
				return allActive(), nil
			}
			reserved += record
			oids = append(oids, blob.oid)
		}
	}
	contents, err := batchBlobContents(ctx, repo, oids, int(reserved))
	if err != nil {
		return nil, err
	}
	active := map[string]struct{}{}
	for _, candidate := range candidates {
		for side, mode := range [2]string{candidate.OldMode, candidate.NewMode} {
			if mode == "" || mode == "000000" {
				continue
			}
			if !isPassiveDocumentContent(candidate.Path, contents[listings[side][candidate.Path].oid]) {
				active[candidate.Path] = struct{}{}
			}
		}
	}
	return active, nil
}

// isPassiveDocumentContent reports whether the bytes of a passive nomination
// hold only static document content.
func isPassiveDocumentContent(logicalPath string, content []byte) bool {
	if isPassiveImageExtension(logicalPath) {
		return hasPassiveImageSignature(content)
	}
	if bytes.IndexByte(content, 0) >= 0 || !utf8.Valid(content) {
		return false
	}
	if hasInterpreterDirective(content) {
		return false
	}
	if strings.ToLower(path.Ext(logicalPath)) == ".mdx" {
		return isStaticMDXDocument(content)
	}
	return true
}

var rkImageSignatures = [][]byte{
	{0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A},
	{0xFF, 0xD8, 0xFF},
	[]byte("GIF87a"),
	[]byte("GIF89a"),
}

// hasPassiveImageSignature reports a PNG, JPEG or GIF file signature.
func hasPassiveImageSignature(content []byte) bool {
	for _, signature := range rkImageSignatures {
		if bytes.HasPrefix(content, signature) {
			return true
		}
	}
	return false
}

const rkByteOrderMark = "\uFEFF"

// hasInterpreterDirective reports content that starts with "#!", after one
// optional byte order mark.
func hasInterpreterDirective(content []byte) bool {
	return bytes.HasPrefix(bytes.TrimPrefix(content, []byte(rkByteOrderMark)), []byte("#!"))
}

// isStaticMDXDocument reports MDX without imports, exports or JSX outside
// fenced and inline code.
func isStaticMDXDocument(content []byte) bool {
	scanner := bufio.NewScanner(bytes.NewReader(content))
	scanner.Buffer(make([]byte, 0, 64*1024), 1<<20)
	fence := ""
	for scanner.Scan() {
		line := strings.TrimSpace(strings.TrimPrefix(scanner.Text(), rkByteOrderMark))
		if fence != "" {
			if strings.HasPrefix(line, fence) {
				fence = ""
			}
			continue
		}
		if strings.HasPrefix(line, "```") {
			fence = "```"
			continue
		}
		if strings.HasPrefix(line, "~~~") {
			fence = "~~~"
			continue
		}
		rest := trimLeadingJavaScriptBlockComments(stripMarkdownCodeSpans(line))
		if startsJavaScriptKeyword(rest, "import") || startsJavaScriptKeyword(rest, "export") {
			return false
		}
		if strings.ContainsAny(rest, "{}<") {
			return false
		}
	}
	return scanner.Err() == nil
}

// startsJavaScriptKeyword reports value starting with keyword as a whole
// identifier.
func startsJavaScriptKeyword(value, keyword string) bool {
	if !strings.HasPrefix(value, keyword) {
		return false
	}
	if len(value) == len(keyword) {
		return true
	}
	next := value[len(keyword)]
	identifier := (next >= 'a' && next <= 'z') || (next >= 'A' && next <= 'Z') || (next >= '0' && next <= '9') || next == '_' || next == '$'
	return !identifier
}

// escapedBacktick reports a backtick preceded by an odd run of backslashes.
func escapedBacktick(value string, index int) bool {
	backslashes := 0
	for cursor := index - 1; cursor >= 0 && value[cursor] == '\\'; cursor-- {
		backslashes++
	}
	return backslashes%2 == 1
}

// rkBacktickRun measures the run of backticks starting at index.
func rkBacktickRun(value string, index int) int {
	end := index
	for end < len(value) && value[end] == '`' {
		end++
	}
	return end - index
}

// exactBacktickRunIndex finds, from start, an unescaped run of exactly size
// backticks; -1 when there is none.
func exactBacktickRunIndex(value string, start, size int) int {
	for index := start; index < len(value); {
		if value[index] != '`' {
			index++
			continue
		}
		run := rkBacktickRun(value, index)
		touching := index > 0 && value[index-1] == '`'
		if run == size && !touching && !escapedBacktick(value, index) {
			return index
		}
		index += run
	}
	return -1
}

// stripMarkdownCodeSpans removes inline code spans and trims the result.
func stripMarkdownCodeSpans(value string) string {
	var kept strings.Builder
	cursor := 0
	for {
		opening := -1
		for index := cursor; index < len(value); index++ {
			if value[index] == '`' && !escapedBacktick(value, index) {
				opening = index
				break
			}
		}
		if opening < 0 {
			kept.WriteString(value[cursor:])
			break
		}
		run := rkBacktickRun(value, opening)
		closing := exactBacktickRunIndex(value, opening+run, run)
		if closing < 0 {
			kept.WriteString(value[cursor:])
			break
		}
		kept.WriteString(value[cursor:opening])
		cursor = closing + run
	}
	return strings.TrimSpace(kept.String())
}

// trimLeadingJavaScriptBlockComments drops complete leading block comments.
func trimLeadingJavaScriptBlockComments(value string) string {
	for strings.HasPrefix(value, "/*") {
		closing := strings.Index(value[2:], "*/")
		if closing < 0 {
			break
		}
		value = strings.TrimSpace(value[2+closing+2:])
	}
	return value
}

// ---------------------------------------------------------------------------
// Process boundary scan

const processBoundaryPattern = `((^|[^[:alnum:]_.])(subprocess|child_process|execute_process|exec)([^[:alnum:]_]|$))` +
	`|(execSync\(|getRuntime\(\)\.exec\(|ProcessBuilder|os\.system\(|os\.exec[lv]p?e?\(|posix_spawn|proc_open\(|shell_exec\(|passthru\(|popen\(|Process\.Start\()`

// processSpawnLine matches a source line that starts or names a child
// process.
var processSpawnLine = regexp.MustCompile("(?i)" + processBoundaryPattern)

// processBoundaryRiskReasons scans the frozen blobs and the added lines of
// the candidate for process boundaries and dangerous sinks.
func (builder SnapshotBuilder) processBoundaryRiskReasons(ctx context.Context, snapshot Snapshot, stats []DiffStat) ([]RiskReason, error) {
	repo, err := builder.repositoryRoot(ctx)
	if err != nil {
		return nil, err
	}
	var paths, extensionless []string
	for _, stat := range stats {
		switch {
		case isContentScanEligible(stat) && !isTestRiskPath(stat.Path):
			paths = append(paths, stat.Path)
		case path.Ext(stat.Path) == "" && (stat.NewMode == "100644" || stat.NewMode == "100755"):
			extensionless = append(extensionless, stat.Path)
		}
	}
	if len(paths) == 0 && len(extensionless) == 0 {
		return nil, nil
	}
	scanLimit := func(logicalPath string) []RiskReason {
		return []RiskReason{{Code: RiskReasonProcessScanLimit, Signal: SignalShellProcess, Path: logicalPath}}
	}
	var reasons []RiskReason

	var scanned int64
	for side, tree := range [2]string{snapshot.BaseTree, snapshot.CandidateTree} {
		blobs, err := treeBlobSizes(ctx, repo, tree, paths)
		if err != nil {
			return nil, err
		}
		for _, blob := range blobs {
			scanned += blob.size
			if scanned > processBoundaryScanByteLimit {
				return scanLimit(blob.path), nil
			}
		}
		if side == 1 && len(blobs) > 0 {
			matches, err := rkGrepInterpreterDirectives(ctx, repo, tree, paths)
			if err != nil {
				return nil, err
			}
			for _, match := range matches {
				reasons = append(reasons, RiskReason{Code: RiskReasonProcessBoundary, Signal: SignalShellProcess, Path: match})
			}
		}
	}

	diffArgs := []string{"-c", "core.quotePath=false", "diff", "--text", "--no-color", "--no-ext-diff", "--no-textconv",
		"--src-prefix=a/", "--dst-prefix=b/", "--unified=0", snapshot.BaseTree, snapshot.CandidateTree, "--"}
	logicalByPathspec := make(map[string]string, len(paths))
	for _, logicalPath := range paths {
		logicalByPathspec[literalPathspec(logicalPath)] = logicalPath
	}
	for _, batch := range batchLiteralPathspecs(paths, gitArgvPrefixLength(repo, diffArgs...)) {
		inBatch := make(map[string]struct{}, len(batch))
		for _, pathspec := range batch {
			inBatch[logicalByPathspec[pathspec]] = struct{}{}
		}
		first := logicalByPathspec[batch[0]]
		output, err := runGitCaptured(ctx, repo, nil, nil, int(processBoundaryScanByteLimit), false, true, append(append([]string(nil), diffArgs...), batch...)...)
		if err != nil {
			var limit *GitOutputLimitError
			if errors.As(err, &limit) {
				return scanLimit(first), nil
			}
			return nil, fmt.Errorf("inspect process boundary diff: %w", err)
		}
		current, inHunk, sawProcess, sawSink := "", false, false, false
		for _, line := range strings.Split(string(output), "\n") {
			if strings.HasPrefix(line, "diff --git ") {
				marker := strings.LastIndex(line, " b/")
				if marker < 0 {
					return scanLimit(first), nil
				}
				current = line[marker+len(" b/"):]
				if _, ok := inBatch[current]; !ok {
					return scanLimit(first), nil
				}
				inHunk, sawProcess, sawSink = false, false, false
				continue
			}
			if strings.HasPrefix(line, "@@") {
				inHunk = true
				continue
			}
			if !inHunk || !strings.HasPrefix(line, "+") {
				continue
			}
			added := line[1:]
			if !sawProcess && !isCommentOnlySourceLine(current, added) && processSpawnLine.MatchString(added) {
				sawProcess = true
				reasons = append(reasons, RiskReason{Code: RiskReasonProcessBoundary, Signal: SignalShellProcess, Path: current})
			}
			if !sawSink && dangerousSinkLine(current, added) {
				sawSink = true
				reasons = append(reasons, RiskReason{Code: RiskReasonDangerousSink, Signal: SignalDangerousSink, Path: current})
			}
		}
	}

	blobs, err := treeBlobSizes(ctx, repo, snapshot.CandidateTree, extensionless)
	if err != nil {
		return nil, err
	}
	for _, blob := range blobs {
		if blob.size < 2 {
			continue
		}
		directive, err := probeShebang(ctx, repo, blob)
		if err != nil {
			return nil, fmt.Errorf("probe interpreter directive for %q: %w", blob.path, err)
		}
		if directive {
			reasons = append(reasons, RiskReason{Code: RiskReasonProcessBoundary, Signal: SignalShellProcess, Path: blob.path})
		}
	}
	return canonicalRiskReasons(reasons), nil
}

// rkGrepInterpreterDirectives lists the paths of tree, among paths, that hold
// a line starting with "#!". Binary files are skipped.
func rkGrepInterpreterDirectives(ctx context.Context, repo, tree string, paths []string) ([]string, error) {
	grepArgs := []string{"grep", "-I", "-l", "-z", "-i", "-E", "^#!", tree, "--"}
	var matches []string
	for _, batch := range batchLiteralPathspecs(paths, gitArgvPrefixLength(repo, grepArgs...)) {
		output, err := runGit(ctx, repo, nil, nil, append(append([]string(nil), grepArgs...), batch...)...)
		if err != nil {
			var gitErr *GitCommandError
			if errors.As(err, &gitErr) && gitErr.ExitCode == 1 {
				continue
			}
			return nil, err
		}
		for _, record := range bytes.Split(output, []byte{0}) {
			if len(record) == 0 {
				continue
			}
			matches = append(matches, strings.TrimPrefix(string(record), tree+":"))
		}
	}
	return matches, nil
}

// probeShebang reads the first bytes of a blob and reports a first line that
// is an interpreter directive naming something.
func probeShebang(ctx context.Context, repo string, blob treeBlob) (bool, error) {
	probeCtx, cancel := context.WithTimeout(ctx, LocalGitCommandTimeout)
	defer cancel()
	command := gitCommandContext(probeCtx, "git", "--no-replace-objects", "-C", repo, "cat-file", "blob", blob.oid)
	command.Cancel = nil
	command.Env = sanitizedGitEnvironmentForRun(command.Environ(), []string{"GIT_NO_LAZY_FETCH=1"}, true)
	command.WaitDelay = gitCommandWaitDelay
	stdout, err := command.StdoutPipe()
	if err != nil {
		return false, err
	}
	release, err := gitProcessTreeStarter(command)
	if err != nil {
		if command.Process != nil {
			_ = command.Process.Kill()
			_ = command.Wait()
		}
		return false, err
	}
	released := make(chan struct{})
	go func() {
		<-probeCtx.Done()
		_ = release()
		close(released)
	}()
	head := make([]byte, min(int64(256), blob.size))
	_, readErr := io.ReadFull(stdout, head)
	probeErr := probeCtx.Err()
	cancel()
	<-released
	_ = command.Wait()
	if readErr != nil {
		return false, errors.Join(readErr, probeErr)
	}
	firstLine := head
	if newline := bytes.IndexByte(head, '\n'); newline >= 0 {
		firstLine = head[:newline]
	}
	return bytes.HasPrefix(firstLine, []byte("#!")) && len(bytes.TrimSpace(firstLine[2:])) > 0, nil
}

// ---------------------------------------------------------------------------
// Git plumbing

// gitPathspecArgvBudget bounds the combined length of the literal pathspecs
// passed to one Git call. Tests lower it.
var gitPathspecArgvBudget = 26000

// gitArgvPrefixLength is the argv length runGit spends before the pathspecs.
func gitArgvPrefixLength(repo string, fixedArgs ...string) int {
	length := len("--no-replace-objects") + 1 + len("-C") + 1 + len(repo) + 1
	for _, arg := range fixedArgs {
		length += len(arg) + 1
	}
	return length
}

// batchLiteralPathspecs groups literal pathspecs so each group fits the argv
// budget left after prefixLength. Every path appears once, in order.
func batchLiteralPathspecs(logicalPaths []string, prefixLength int) [][]string {
	if len(logicalPaths) == 0 {
		return nil
	}
	budget := max(gitPathspecArgvBudget-prefixLength, 1)
	var batches [][]string
	var current []string
	used := 0
	for _, logicalPath := range logicalPaths {
		pathspec := literalPathspec(logicalPath)
		cost := len(pathspec) + 1
		if len(current) > 0 && used+cost > budget {
			batches = append(batches, current)
			current, used = nil, 0
		}
		current = append(current, pathspec)
		used += cost
	}
	return append(batches, current)
}

// treeBlob is one blob listed by ls-tree with its size.
type treeBlob struct {
	path string
	oid  string
	size int64
}

// treeBlobSizes lists the blobs of tree among paths. Absent paths are
// simply not listed.
func treeBlobSizes(ctx context.Context, repo, tree string, paths []string) ([]treeBlob, error) {
	if len(paths) == 0 {
		return nil, nil
	}
	lsArgs := []string{"ls-tree", "-r", "-l", "-z", tree, "--"}
	var blobs []treeBlob
	for _, batch := range batchLiteralPathspecs(paths, gitArgvPrefixLength(repo, lsArgs...)) {
		output, err := runGit(ctx, repo, nil, nil, append(append([]string(nil), lsArgs...), batch...)...)
		if err != nil {
			return nil, err
		}
		for _, record := range bytes.Split(output, []byte{0}) {
			tab := bytes.IndexByte(record, '\t')
			if tab < 0 {
				continue
			}
			fields := strings.Fields(string(record[:tab]))
			if len(fields) != 4 {
				continue
			}
			size, err := strconv.ParseInt(fields[3], 10, 64)
			if err != nil {
				return nil, fmt.Errorf("parse source blob size: %w", err)
			}
			blobs = append(blobs, treeBlob{path: string(record[tab+1:]), oid: fields[2], size: size})
		}
	}
	return blobs, nil
}

// catFileBatchRecordBytes is the size of one cat-file --batch record.
func catFileBatchRecordBytes(oid string, size int64) int64 {
	return int64(len(oid)+len(" blob ")+len(strconv.FormatInt(size, 10))+2) + size
}

// batchBlobContents reads blobs with one cat-file --batch call bounded by
// outputLimit.
func batchBlobContents(ctx context.Context, repo string, oids []string, outputLimit int) (map[string][]byte, error) {
	contents := make(map[string][]byte, len(oids))
	if len(oids) == 0 {
		return contents, nil
	}
	var stdin bytes.Buffer
	for _, oid := range oids {
		stdin.WriteString(oid)
		stdin.WriteByte('\n')
	}
	output, err := runGitCaptured(ctx, repo, nil, stdin.Bytes(), outputLimit, false, true, "cat-file", "--batch")
	if err != nil {
		return nil, fmt.Errorf("read immutable passive candidate blobs: %w", err)
	}
	rest := output
	for _, oid := range oids {
		newline := bytes.IndexByte(rest, '\n')
		if newline < 0 {
			return nil, fmt.Errorf("read immutable passive candidate blob %s: truncated cat-file batch header", oid) // refusal:by-design world-action: Git broke its batch protocol; the exit is to repair the Git installation
		}
		header := bytes.Fields(rest[:newline])
		if len(header) != 3 || string(header[0]) != oid || string(header[1]) != "blob" {
			return nil, fmt.Errorf("read immutable passive candidate blob %s: unexpected cat-file batch header %q", oid, header) // refusal:by-design world-action: the object is missing or not a blob; the exit is to restore the object store
		}
		body := rest[newline+1:]
		size, err := strconv.Atoi(string(header[2]))
		if err != nil || size < 0 || size >= len(body) || body[size] != '\n' {
			return nil, fmt.Errorf("read immutable passive candidate blob %s: invalid cat-file batch content", oid) // refusal:by-design world-action: Git broke its batch protocol; the exit is to repair the Git installation
		}
		contents[oid] = body[:size]
		rest = body[size+1:]
	}
	if len(rest) > 0 {
		return nil, errors.New("read immutable passive candidate blobs: unexpected trailing cat-file batch output") // refusal:by-design world-action: Git broke its batch protocol; the exit is to repair the Git installation
	}
	return contents, nil
}

// ---------------------------------------------------------------------------
// Rename-aware changed lines

// ChangedLines is the changed-line count with a credit for pure moves. A
// failed rename lookup only withdraws the credit.
func (builder SnapshotBuilder) ChangedLines(ctx context.Context, snapshot Snapshot) (int, error) {
	stats, err := builder.DiffStats(ctx, snapshot)
	if err != nil {
		return 0, err
	}
	total, err := CountChangedLines(stats)
	if err != nil {
		return 0, err
	}
	if savings, err := builder.renameAwareSavings(ctx, snapshot, stats); err == nil {
		total -= savings
	}
	return total, nil
}

// renamePairInfo is one side of a detected rename with the lines changed
// inside the moved file.
type renamePairInfo struct {
	partner   string
	additions int
	deletions int
}

// renameAwareSavings is the delete-plus-add volume of pure moves beyond the
// lines actually changed inside them.
func (builder SnapshotBuilder) renameAwareSavings(ctx context.Context, snapshot Snapshot, stats []DiffStat) (int, error) {
	repo, err := builder.repositoryRoot(ctx)
	if err != nil {
		return 0, err
	}
	isolation, cleanup, err := isolatedImmutableTreeGit(ctx, repo)
	if err != nil {
		return 0, err
	}
	defer func() { _ = cleanup() }()
	pairs, degraded := frozenRenamePairs(ctx, repo, isolation, snapshot.BaseTree, snapshot.CandidateTree)
	if degraded {
		return 0, nil
	}
	byPath := make(map[string]DiffStat, len(stats))
	for _, stat := range stats {
		byPath[stat.Path] = stat
	}
	pureDeletion := func(stat DiffStat) bool { return stat.Additions == 0 && stat.Deletions > 0 }
	pureAddition := func(stat DiffStat) bool { return stat.Deletions == 0 && stat.Additions > 0 }
	textual := func(stat DiffStat) bool {
		return !stat.Binary && !stat.ModeOnly && !isGeneratedGoldenPath(stat.Path)
	}
	keys := make([]string, 0, len(pairs))
	for key := range pairs {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	visited := map[string]bool{}
	savings := 0
	for _, key := range keys {
		pair := pairs[key]
		if visited[key] || visited[pair.partner] {
			continue
		}
		visited[key], visited[pair.partner] = true, true
		first, firstOK := byPath[key]
		second, secondOK := byPath[pair.partner]
		if !firstOK || !secondOK || !textual(first) || !textual(second) {
			continue
		}
		var removed, added DiffStat
		switch {
		case pureDeletion(first) && pureAddition(second):
			removed, added = first, second
		case pureDeletion(second) && pureAddition(first):
			removed, added = second, first
		default:
			continue
		}
		if credit := removed.Deletions + added.Additions - (pair.additions + pair.deletions); credit > 0 {
			savings += credit
		}
	}
	return savings, nil
}

// frozenRenamePairs detects renames between two trees; any failure reports a
// degraded result instead of an error.
func frozenRenamePairs(ctx context.Context, repo string, isolation []string, baseTree, candidateTree string) (pairs map[string]renamePairInfo, degraded bool) {
	detected, err := detectRenamePairs(ctx, repo, isolation, baseTree, candidateTree)
	if err != nil {
		return nil, true
	}
	return detected, false
}

// detectRenamePairs parses a rename-aware numstat between two trees.
func detectRenamePairs(ctx context.Context, repo string, isolation []string, baseTree, candidateTree string) (map[string]renamePairInfo, error) {
	output, err := runGitIsolated(ctx, repo, isolation, nil, "diff", "--numstat", "-M", "-z", "--no-ext-diff", "--no-textconv", "--ignore-submodules=none", baseTree, candidateTree, "--")
	if err != nil {
		return nil, err
	}
	records := bytes.Split(output, []byte{0})
	pairs := map[string]renamePairInfo{}
	for index := 0; index < len(records); index++ {
		record := string(records[index])
		if record == "" {
			continue
		}
		fields := strings.Split(record, "\t")
		if len(fields) != 3 {
			return nil, fmt.Errorf("unexpected rename-aware diff stat %q", record) // refusal:by-design world-action: Git broke its numstat format; the exit is to repair the Git installation
		}
		if fields[2] != "" {
			continue
		}
		if index+2 >= len(records) {
			return nil, fmt.Errorf("truncated rename-aware diff stat %q", record) // refusal:by-design world-action: Git broke its numstat format; the exit is to repair the Git installation
		}
		oldPath, err := normalizeLogicalPath(string(records[index+1]))
		if err != nil {
			return nil, err
		}
		newPath, err := normalizeLogicalPath(string(records[index+2]))
		if err != nil {
			return nil, err
		}
		index += 2
		additions, deletions := 0, 0
		if fields[0] != "-" {
			if additions, err = strconv.Atoi(fields[0]); err != nil {
				return nil, fmt.Errorf("parse rename additions for %q: %w", newPath, err)
			}
		}
		if fields[1] != "-" {
			if deletions, err = strconv.Atoi(fields[1]); err != nil {
				return nil, fmt.Errorf("parse rename deletions for %q: %w", newPath, err)
			}
		}
		pairs[oldPath] = renamePairInfo{partner: newPath, additions: additions, deletions: deletions}
		pairs[newPath] = renamePairInfo{partner: oldPath, additions: additions, deletions: deletions}
	}
	return pairs, nil
}
