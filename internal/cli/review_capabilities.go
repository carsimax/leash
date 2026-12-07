package cli

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"reflect"
	"runtime"
	"runtime/debug"
	"strings"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// ReviewIntegrationContractV2 is the only review integration contract this
// provider negotiates.
const ReviewIntegrationContractV2 = "lsh.review-integration/v2"

// Capabilities document identities, one pair per published minor version.
const (
	ReviewIntegrationCapabilitiesSchemaV2    = "lsh.review-integration.capabilities/v2"
	ReviewIntegrationCapabilitiesSchemaIDV2  = "https://lsh.dev/contracts/review-integration/v2/schemas/capabilities.schema.json"
	ReviewIntegrationCapabilitiesSchemaV21   = "lsh.review-integration.capabilities/v2.1"
	ReviewIntegrationCapabilitiesSchemaIDV21 = "https://lsh.dev/contracts/review-integration/v2/schemas/capabilities-v2.1.schema.json"
	ReviewIntegrationCapabilitiesSchemaV22   = "lsh.review-integration.capabilities/v2.2"
	ReviewIntegrationCapabilitiesSchemaIDV22 = "https://lsh.dev/contracts/review-integration/v2/schemas/capabilities-v2.2.schema.json"
	ReviewIntegrationCapabilitiesSchemaV23   = "lsh.review-integration.capabilities/v2.3"
	ReviewIntegrationCapabilitiesSchemaIDV23 = "https://lsh.dev/contracts/review-integration/v2/schemas/capabilities-v2.3.schema.json"
	ReviewIntegrationCapabilitiesSchemaV24   = "lsh.review-integration.capabilities/v2.4"
	ReviewIntegrationCapabilitiesSchemaIDV24 = "https://lsh.dev/contracts/review-integration/v2/schemas/capabilities-v2.4.schema.json"
	ReviewIntegrationCapabilitiesSchemaV25   = "lsh.review-integration.capabilities/v2.5"
	ReviewIntegrationCapabilitiesSchemaIDV25 = "https://lsh.dev/contracts/review-integration/v2/schemas/capabilities-v2.5.schema.json"
	ReviewIntegrationCapabilitiesSchemaV26   = "lsh.review-integration.capabilities/v2.6"
	ReviewIntegrationCapabilitiesSchemaIDV26 = "https://lsh.dev/contracts/review-integration/v2/schemas/capabilities-v2.6.schema.json"
)

// reviewNextTransitionRefreshCommand is the selectorless STATUS preflight a
// parent runs to learn its next native transition.
const reviewNextTransitionRefreshCommand = "lsh review status --cwd <repo> --contract lsh.review-integration/v2 --next-transition"

// Schema identities of the reviewer, refuter and validator capture payloads.
const (
	reviewRefuterSchemaID   = "https://lsh.dev/schema/review/refuter/v1"
	reviewReviewerSchemaID  = "https://lsh.dev/schema/review/reviewer/v1"
	reviewValidatorSchemaID = "https://lsh.dev/schema/review/validator/v1"
)

const (
	r9CapabilitiesDetails         = "Report the repository-independent negotiated review provider surface and self-reported executable identity."
	r9BuildIdentityDomain         = "lsh.review-build-identity/v1"
	r9ExecutableEvidence          = "self-reported"
	r9ExecutableVerification      = "compare-with-published-manifest"
	r9VCSModifiedUnknown          = "unknown"
	r9SHA256Prefix                = "sha256:"
	r9ReleaseChannelDevelopment   = "development"
	r9ReleaseChannelPrerelease    = "prerelease"
	r9ReleaseChannelStable        = "stable"
	r9CapabilitiesPackageName     = "lsh"
	r9NativeNextTransitionFeature = "native_next_transition"
)

// reviewCapabilitiesBuildInfoReader and reviewCapabilitiesExecutablePath are
// the identity sources; tests replace them.
var (
	reviewCapabilitiesBuildInfoReader = debug.ReadBuildInfo
	reviewCapabilitiesExecutablePath  = os.Executable
)

type ReviewCapabilitiesResult struct {
	Schema        string                          `json:"schema"`
	Contract      string                          `json:"contract"`
	Protocol      ReviewCapabilitiesProtocol      `json:"protocol"`
	Package       ReviewCapabilitiesPackage       `json:"package"`
	Build         ReviewCapabilitiesBuild         `json:"build"`
	Executable    ReviewCapabilitiesExecutable    `json:"executable"`
	Operations    []string                        `json:"operations"`
	Gates         []string                        `json:"gates"`
	Projections   []string                        `json:"projections"`
	Schemas       []string                        `json:"schemas"`
	Features      ReviewCapabilitiesFeatures      `json:"features"`
	Bootstrap     *ReviewCapabilitiesBootstrap    `json:"bootstrap,omitempty"`
	Compatibility ReviewCapabilitiesCompatibility `json:"compatibility"`
}

type ReviewCapabilitiesProtocol struct {
	Major int `json:"major"`
	Minor int `json:"minor"`
}

type ReviewCapabilitiesPackage struct {
	Name           string `json:"name"`
	Version        string `json:"version"`
	ReleaseChannel string `json:"release_channel"`
}

type ReviewCapabilitiesBuild struct {
	ID            string `json:"id"`
	GoVersion     string `json:"go_version"`
	ModuleVersion string `json:"module_version"`
	VCS           string `json:"vcs"`
	VCSRevision   string `json:"vcs_revision"`
	VCSTime       string `json:"vcs_time"`
	VCSModified   string `json:"vcs_modified"`
}

type ReviewCapabilitiesExecutable struct {
	SHA256       string `json:"sha256"`
	Evidence     string `json:"evidence"`
	Verification string `json:"verification"`
}

type ReviewCapabilityFeature struct {
	Name      string   `json:"name"`
	Supported bool     `json:"supported"`
	Requires  []string `json:"requires"`
}

type ReviewCapabilitiesFeatures struct {
	Mandatory []ReviewCapabilityFeature `json:"mandatory"`
	Optional  []ReviewCapabilityFeature `json:"optional"`
}

type ReviewCapabilitiesBootstrap struct {
	Command                string                             `json:"command"`
	TargetSelectorVariants []ReviewCapabilitiesTargetSelector `json:"target_selector_variants"`
	RequiredFeature        string                             `json:"required_feature"`
	UnsupportedOutcome     string                             `json:"unsupported_outcome"`
	ParentOnly             bool                               `json:"parent_only"`
}

type ReviewCapabilitiesTargetSelector struct {
	TargetType string   `json:"target_type"`
	Arguments  []string `json:"arguments"`
}

type ReviewCapabilitiesCompatibility struct {
	MinimumProtocolMajor int      `json:"minimum_protocol_major"`
	MaximumProtocolMajor int      `json:"maximum_protocol_major"`
	AdditiveMinorPolicy  string   `json:"additive_minor_policy"`
	UnknownMandatory     string   `json:"unknown_mandatory"`
	UnknownOptional      string   `json:"unknown_optional"`
	Modes                []string `json:"modes"`
}

// RunReviewCapabilities is `lsh review capabilities`.
func RunReviewCapabilities(args []string, stdout io.Writer) error {
	flags := newReviewFlagSet("review capabilities", stdout, r9CapabilitiesDetails)
	contract := flags.String("contract", ReviewIntegrationContractV2, "review integration contract to negotiate")
	if err := parseReviewFlags(flags, args); err != nil {
		return err
	}
	if reviewHelpRequested(args) {
		return nil
	}
	if flags.NArg() > 0 {
		return reviewPreflightError(fmt.Errorf("unexpected review capabilities argument %q", flags.Arg(0)))
	}
	if err := validateReviewIntegrationContract(*contract); err != nil {
		return err
	}
	result, err := buildReviewCapabilities()
	if err != nil {
		return err
	}
	return encodeReviewJSON(stdout, result)
}

// validateReviewIntegrationContract accepts exactly the v2 contract.
func validateReviewIntegrationContract(contract string) error {
	if contract != ReviewIntegrationContractV2 {
		return fmt.Errorf("unsupported review integration contract %q; retry with lsh review capabilities --contract %s", contract, ReviewIntegrationContractV2)
	}
	return nil
}

// buildReviewCapabilities assembles the static surface plus this binary's
// self-reported identity, and validates the result.
func buildReviewCapabilities() (ReviewCapabilitiesResult, error) {
	version := strings.TrimSpace(AppVersion)
	if version == "" {
		return ReviewCapabilitiesResult{}, errors.New("lsh package version is unavailable")
	}
	build, err := reviewCapabilitiesBuildIdentity(version)
	if err != nil {
		return ReviewCapabilitiesResult{}, err
	}
	digest, err := r9ExecutableDigest()
	if err != nil {
		return ReviewCapabilitiesResult{}, err
	}
	result := reviewCapabilitiesStaticSurface()
	result.Package = ReviewCapabilitiesPackage{Name: r9CapabilitiesPackageName, Version: version, ReleaseChannel: r9ReleaseChannel(version)}
	result.Build = build
	result.Executable = ReviewCapabilitiesExecutable{SHA256: digest, Evidence: r9ExecutableEvidence, Verification: r9ExecutableVerification}
	if err := result.Validate(); err != nil {
		return ReviewCapabilitiesResult{}, fmt.Errorf("validate review capabilities: %w", err)
	}
	return result, nil
}

// reviewCapabilitiesBuildIdentity reads the Go build information and derives
// the build identity digest for packageVersion.
func reviewCapabilitiesBuildIdentity(packageVersion string) (ReviewCapabilitiesBuild, error) {
	build := ReviewCapabilitiesBuild{GoVersion: runtime.Version(), VCSModified: r9VCSModifiedUnknown}
	if info, ok := reviewCapabilitiesBuildInfoReader(); ok && info != nil {
		if strings.TrimSpace(info.GoVersion) != "" {
			build.GoVersion = info.GoVersion
		}
		build.ModuleVersion = info.Main.Version
		for _, setting := range info.Settings {
			switch setting.Key {
			case "vcs":
				build.VCS = setting.Value
			case "vcs.revision":
				build.VCSRevision = setting.Value
			case "vcs.time":
				build.VCSTime = setting.Value
			case "vcs.modified":
				if setting.Value != "true" && setting.Value != "false" {
					return ReviewCapabilitiesBuild{}, fmt.Errorf("invalid vcs.modified build setting %q", setting.Value)
				}
				build.VCSModified = setting.Value
			}
		}
	}
	if strings.TrimSpace(build.GoVersion) == "" {
		return ReviewCapabilitiesBuild{}, errors.New("Go build version is unavailable")
	}
	build.ID = r9BuildDigest(packageVersion, build)
	return build, nil
}

// r9BuildDigest is the build identity: SHA-256 over the domain tag, a NUL
// byte and the compact JSON of the identity fields in a fixed order.
func r9BuildDigest(packageVersion string, build ReviewCapabilitiesBuild) string {
	payload, err := json.Marshal(struct {
		PackageVersion string `json:"package_version"`
		GoVersion      string `json:"go_version"`
		ModuleVersion  string `json:"module_version"`
		VCS            string `json:"vcs"`
		VCSRevision    string `json:"vcs_revision"`
		VCSTime        string `json:"vcs_time"`
		VCSModified    string `json:"vcs_modified"`
	}{packageVersion, build.GoVersion, build.ModuleVersion, build.VCS, build.VCSRevision, build.VCSTime, build.VCSModified})
	if err != nil {
		// A struct of strings always marshals.
		panic(err)
	}
	hash := sha256.New()
	hash.Write([]byte(r9BuildIdentityDomain))
	hash.Write([]byte{0})
	hash.Write(payload)
	return r9SHA256Prefix + hex.EncodeToString(hash.Sum(nil))
}

// r9ExecutableDigest hashes the bytes of the running executable.
func r9ExecutableDigest() (string, error) {
	path, err := reviewCapabilitiesExecutablePath()
	if err != nil {
		return "", fmt.Errorf("resolve lsh executable: %w", err)
	}
	file, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf("open lsh executable: %w", err)
	}
	defer file.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return "", fmt.Errorf("hash lsh executable: %w", err)
	}
	return r9SHA256Prefix + hex.EncodeToString(hash.Sum(nil)), nil
}

// r9ReleaseChannel derives the release channel a version belongs to.
func r9ReleaseChannel(version string) string {
	switch {
	case version == "dev" || strings.Contains(strings.ToLower(version), "devel"):
		return r9ReleaseChannelDevelopment
	case strings.Contains(version, "-"):
		return r9ReleaseChannelPrerelease
	default:
		return r9ReleaseChannelStable
	}
}

// r9Feature builds one supported feature; requires is never nil.
func r9Feature(name string, requires ...string) ReviewCapabilityFeature {
	return ReviewCapabilityFeature{Name: name, Supported: true, Requires: append([]string{}, requires...)}
}

// reviewCapabilitiesStaticSurface is the negotiated surface without any
// package, build or executable identity.
func reviewCapabilitiesStaticSurface() ReviewCapabilitiesResult {
	return ReviewCapabilitiesResult{
		Schema:     ReviewIntegrationCapabilitiesSchemaV26,
		Contract:   ReviewIntegrationContractV2,
		Protocol:   ReviewCapabilitiesProtocol{Major: 2, Minor: 6},
		Operations: reviewIntegrationOperationNames(),
		Gates: []string{
			string(reviewtransaction.GatePostApply), string(reviewtransaction.GatePreCommit), string(reviewtransaction.GatePrePush),
			string(reviewtransaction.GatePrePR), string(reviewtransaction.GateRelease),
		},
		Projections: []string{string(reviewtransaction.ProjectionStaged), string(reviewtransaction.ProjectionWorkspace)},
		Schemas: []string{
			reviewtransaction.AdmittedReviewerResultSchema,
			reviewtransaction.ArtifactSubjectSchema,
			reviewtransaction.AuthorityRepairAssessmentSchema,
			reviewtransaction.ReviewAuthorityStatusSchema,
			reviewtransaction.GateRequestSchema,
			ReviewIntegrationCapabilitiesSchemaV26,
			ReviewIntegrationFailureSchemaV2,
			ReviewIntegrationOperationSchemaV2,
			ReviewIntegrationProjectionSchema,
			ReviewIntegrationRepairSchemaV2,
			ReviewIntegrationStartSchema,
			ReviewIntegrationStatusSchemaV5,
			reviewtransaction.ReceiptSchema,
			reviewResultArtifactSchema,
			reviewtransaction.TargetedValidationRequestSchema,
			reviewRefuterSchemaID,
			reviewReviewerSchemaID,
			reviewValidatorSchemaID,
			ReviewIntegrationStatusSchemaV6,
			ReviewIntegrationConsentSchemaV3,
			reviewIntendedUntrackedSelectionSchema,
			ReviewIntegrationStatusSchemaV7,
			ReviewIntegrationStatusSchemaV8,
		},
		Features: ReviewCapabilitiesFeatures{
			Mandatory: []ReviewCapabilityFeature{
				r9Feature("compact_v2_authority"),
				r9Feature("immutable_snapshot"),
				r9Feature("repository_independent_capabilities"),
				r9Feature("restart_safe_projection", "target_scoped_status"),
				r9Feature("target_scoped_status", "repository_independent_capabilities"),
				r9Feature("uniform_failure_envelope", "repository_independent_capabilities"),
			},
			Optional: []ReviewCapabilityFeature{
				r9Feature("base_ref_workspace_overlay", "immutable_snapshot", "restart_safe_projection"),
				r9Feature("bounded_process_waits", "uniform_failure_envelope"),
				r9Feature("classified_authority_repair", r9NativeNextTransitionFeature, "uniform_failure_envelope"),
				r9Feature("native_frozen_candidate_context", "immutable_snapshot"),
				r9Feature("native_low_risk_verification", "compact_v2_authority"),
				r9Feature(r9NativeNextTransitionFeature, "target_scoped_status"),
				r9Feature("opaque_repository_context", "compact_v2_authority", r9NativeNextTransitionFeature),
				r9Feature("provider_artifact_admission", "compact_v2_authority", "native_frozen_candidate_context", "opaque_repository_context"),
				r9Feature("provider_targeted_validation_request", "compact_v2_authority", r9NativeNextTransitionFeature),
				r9Feature("recovered_correction_evidence", "compact_v2_authority", "provider_targeted_validation_request"),
				r9Feature("risk_reasons", "repository_independent_capabilities"),
				r9Feature("scope_change_diagnostics", "uniform_failure_envelope"),
				r9Feature("start_agent_escalation", "risk_reasons"),
				r9Feature("start_lens_selection", "start_options_preflight"),
				r9Feature("start_options_preflight", r9NativeNextTransitionFeature, "start_agent_escalation", "start_request_context"),
				r9Feature("start_request_context", "compact_v2_authority"),
				r9Feature("validating_result_reopen", "compact_v2_authority", "provider_artifact_admission"),
				r9Feature("provider_bound_native_git_context", "native_frozen_candidate_context", "opaque_repository_context", "provider_artifact_admission"),
				r9Feature("provider_submission_descriptors", r9NativeNextTransitionFeature, "opaque_repository_context", "provider_targeted_validation_request"),
			},
		},
		Bootstrap: &ReviewCapabilitiesBootstrap{
			Command: reviewNextTransitionRefreshCommand,
			TargetSelectorVariants: []ReviewCapabilitiesTargetSelector{
				{TargetType: "staged", Arguments: []string{"--projection", "staged"}},
				{TargetType: "base_ref", Arguments: []string{"--base-ref", "<ref>"}},
				{TargetType: "workspace_overlay_base_ref", Arguments: []string{"--workspace-overlay", "--base-ref", "<ref>"}},
				{TargetType: "workspace_overlay_base_tree", Arguments: []string{"--workspace-overlay", "--base-tree", "<tree>"}},
			},
			RequiredFeature:    r9NativeNextTransitionFeature,
			UnsupportedOutcome: "unsupported-capability",
			ParentOnly:         true,
		},
		Compatibility: ReviewCapabilitiesCompatibility{
			MinimumProtocolMajor: 2,
			MaximumProtocolMajor: 2,
			AdditiveMinorPolicy:  "optional-fields-only",
			UnknownMandatory:     "reject",
			UnknownOptional:      "ignore",
			Modes:                []string{"compact-v2"},
		},
	}
}

// Validate checks a capabilities document against the negotiated surface and
// its own identity rules; the first failure wins.
func (result ReviewCapabilitiesResult) Validate() error {
	surface := reviewCapabilitiesStaticSurface()
	if !r9SameSurface(result, surface) {
		// refusal:by-design world-action: the binary itself disagrees with the contract it was built for; only a rebuild changes that
		return errors.New("capability surface does not match the negotiated contract")
	}
	if result.Bootstrap != nil && !reflect.DeepEqual(*result.Bootstrap, *surface.Bootstrap) {
		// refusal:by-design world-action: the binary itself disagrees with the contract it was built for; only a rebuild changes that
		return errors.New("capability bootstrap does not match the negotiated contract")
	}
	pkg := result.Package
	if pkg.Name != r9CapabilitiesPackageName || strings.TrimSpace(pkg.Version) == "" || pkg.ReleaseChannel != r9ReleaseChannel(pkg.Version) {
		return errors.New("capability package identity is invalid")
	}
	build := result.Build
	if strings.TrimSpace(build.GoVersion) == "" || !r9ValidVCSModified(build.VCSModified) || build.ID != r9BuildDigest(pkg.Version, build) {
		return errors.New("capability build identity is invalid")
	}
	exe := result.Executable
	if !validReviewCapabilitySHA256(exe.SHA256) || exe.Evidence != r9ExecutableEvidence || exe.Verification != r9ExecutableVerification {
		return errors.New("capability executable identity is invalid")
	}
	return r9ValidateFeatureDependencies(append(append([]ReviewCapabilityFeature{}, result.Features.Mandatory...), result.Features.Optional...))
}

func r9SameSurface(result, surface ReviewCapabilitiesResult) bool {
	return result.Schema == surface.Schema &&
		result.Contract == surface.Contract &&
		result.Protocol == surface.Protocol &&
		reflect.DeepEqual(result.Operations, surface.Operations) &&
		reflect.DeepEqual(result.Gates, surface.Gates) &&
		reflect.DeepEqual(result.Projections, surface.Projections) &&
		reflect.DeepEqual(result.Schemas, surface.Schemas) &&
		reflect.DeepEqual(result.Features.Mandatory, surface.Features.Mandatory) &&
		reflect.DeepEqual(result.Features.Optional, surface.Features.Optional) &&
		reflect.DeepEqual(result.Compatibility, surface.Compatibility)
}

func r9ValidVCSModified(value string) bool {
	return value == "true" || value == "false" || value == r9VCSModifiedUnknown
}

// r9ValidateFeatureDependencies requires complete, uniquely named features
// whose requirements all name listed features.
func r9ValidateFeatureDependencies(features []ReviewCapabilityFeature) error {
	names := make(map[string]bool, len(features))
	for _, feature := range features {
		if strings.TrimSpace(feature.Name) == "" || feature.Requires == nil {
			return errors.New("capability feature is incomplete")
		}
		if names[feature.Name] {
			return fmt.Errorf("duplicate capability feature %q", feature.Name)
		}
		names[feature.Name] = true
	}
	for _, feature := range features {
		for _, dependency := range feature.Requires {
			if !names[dependency] {
				return fmt.Errorf("capability feature %q requires unknown feature %q", feature.Name, dependency)
			}
		}
	}
	return nil
}

// validReviewCapabilitySHA256 reports whether value is "sha256:" followed by
// 64 hexadecimal digits (either letter case).
func validReviewCapabilitySHA256(value string) bool {
	if len(value) != len(r9SHA256Prefix)+64 || !strings.HasPrefix(value, r9SHA256Prefix) {
		return false
	}
	_, err := hex.DecodeString(value[len(r9SHA256Prefix):])
	return err == nil
}
