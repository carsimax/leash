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

const ReviewIntegrationContractV2 = "gentle-ai.review-integration/v2"
const ReviewIntegrationCapabilitiesSchemaV2 = "gentle-ai.review-integration.capabilities/v2"
const ReviewIntegrationCapabilitiesSchemaIDV2 = "https://gentle-ai.dev/contracts/review-integration/v2/schemas/capabilities.schema.json"
const ReviewIntegrationCapabilitiesSchemaV21 = "gentle-ai.review-integration.capabilities/v2.1"
const ReviewIntegrationCapabilitiesSchemaIDV21 = "https://gentle-ai.dev/contracts/review-integration/v2/schemas/capabilities-v2.1.schema.json"
const ReviewIntegrationCapabilitiesSchemaV22 = "gentle-ai.review-integration.capabilities/v2.2"
const ReviewIntegrationCapabilitiesSchemaIDV22 = "https://gentle-ai.dev/contracts/review-integration/v2/schemas/capabilities-v2.2.schema.json"
const ReviewIntegrationCapabilitiesSchemaV23 = "gentle-ai.review-integration.capabilities/v2.3"
const ReviewIntegrationCapabilitiesSchemaIDV23 = "https://gentle-ai.dev/contracts/review-integration/v2/schemas/capabilities-v2.3.schema.json"
const ReviewIntegrationCapabilitiesSchemaV24 = "gentle-ai.review-integration.capabilities/v2.4"
const ReviewIntegrationCapabilitiesSchemaIDV24 = "https://gentle-ai.dev/contracts/review-integration/v2/schemas/capabilities-v2.4.schema.json"
const ReviewIntegrationCapabilitiesSchemaV25 = "gentle-ai.review-integration.capabilities/v2.5"
const ReviewIntegrationCapabilitiesSchemaIDV25 = "https://gentle-ai.dev/contracts/review-integration/v2/schemas/capabilities-v2.5.schema.json"
const ReviewIntegrationCapabilitiesSchemaV26 = "gentle-ai.review-integration.capabilities/v2.6"
const ReviewIntegrationCapabilitiesSchemaIDV26 = "https://gentle-ai.dev/contracts/review-integration/v2/schemas/capabilities-v2.6.schema.json"

const (
	reviewRefuterSchemaID   = "https://gentle-ai.dev/schema/review/refuter/v1"
	reviewReviewerSchemaID  = "https://gentle-ai.dev/schema/review/reviewer/v1"
	reviewValidatorSchemaID = "https://gentle-ai.dev/schema/review/validator/v1"
)

// reviewNextTransitionRefreshCommand is the single wording source for the
// exact command that refreshes the canonical native next transition. The
// capabilities bootstrap advertisement below and the opaque
// repository-context capture-binding mismatch refusal in review_artifact.go
// both name this same runnable command instead of only describing the
// concept, so they cannot drift from each other.
const reviewNextTransitionRefreshCommand = "gentle-ai review status --cwd <repo> --contract " + ReviewIntegrationContractV2 + " --next-transition"

var reviewCapabilitiesBuildInfoReader = debug.ReadBuildInfo
var reviewCapabilitiesExecutablePath = os.Executable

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

// ReviewCapabilitiesBootstrap is optional capability metadata. Consumers that
// do not understand it retain the existing v1 capability surface.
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

func RunReviewCapabilities(args []string, stdout io.Writer) error {
	flags := newReviewFlagSet("review capabilities", stdout, "Report the repository-independent negotiated review provider surface and self-reported executable identity.")
	contract := flags.String("contract", ReviewIntegrationContractV2, "review integration contract to negotiate")
	if err := parseReviewFlags(flags, args); err != nil {
		return err
	}
	if reviewHelpRequested(args) {
		return nil
	}
	if flags.NArg() != 0 {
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

func validateReviewIntegrationContract(contract string) error {
	if contract != ReviewIntegrationContractV2 {
		return fmt.Errorf("unsupported review integration contract %q; retry with gentle-ai review capabilities --contract %s", contract, ReviewIntegrationContractV2)
	}
	return nil
}

func buildReviewCapabilities() (ReviewCapabilitiesResult, error) {
	version := strings.TrimSpace(AppVersion)
	if version == "" {
		return ReviewCapabilitiesResult{}, errors.New("gentle-ai package version is unavailable")
	}
	build, err := reviewCapabilitiesBuildIdentity(version)
	if err != nil {
		return ReviewCapabilitiesResult{}, err
	}
	executableDigest, err := reviewCapabilitiesExecutableDigest()
	if err != nil {
		return ReviewCapabilitiesResult{}, err
	}
	result := reviewCapabilitiesStaticSurface()
	result.Package = ReviewCapabilitiesPackage{Name: "gentle-ai", Version: version, ReleaseChannel: reviewReleaseChannel(version)}
	result.Build = build
	result.Executable = ReviewCapabilitiesExecutable{
		SHA256: executableDigest, Evidence: "self-reported", Verification: "compare-with-published-manifest",
	}
	if err := result.Validate(); err != nil {
		return ReviewCapabilitiesResult{}, fmt.Errorf("validate review capabilities: %w", err)
	}
	return result, nil
}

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
			// issue #4040: status/v7 publishes eligible_untracked_inventory
			// unconditionally at the STATUS top level (design decision 5).
			// The published capabilities-v2.6.schema.json advertisement is a
			// closed enum (issue #4765's shipped surface); status/v9 (#4611) is
			// additive to the status contract but is not yet advertised through
			// capabilities, which stays its own separately versioned contract.
			ReviewIntegrationStatusSchemaV6,
			ReviewIntegrationConsentSchemaV3,
			reviewIntendedUntrackedSelectionSchema,
			ReviewIntegrationStatusSchemaV7,
			ReviewIntegrationStatusSchemaV8,
		},
		Features: ReviewCapabilitiesFeatures{
			Mandatory: []ReviewCapabilityFeature{
				{Name: "compact_v2_authority", Supported: true, Requires: []string{}},
				{Name: "immutable_snapshot", Supported: true, Requires: []string{}},
				{Name: "repository_independent_capabilities", Supported: true, Requires: []string{}},
				{Name: "restart_safe_projection", Supported: true, Requires: []string{"target_scoped_status"}},
				{Name: "target_scoped_status", Supported: true, Requires: []string{"repository_independent_capabilities"}},
				{Name: "uniform_failure_envelope", Supported: true, Requires: []string{"repository_independent_capabilities"}},
			},
			Optional: []ReviewCapabilityFeature{
				{Name: "base_ref_workspace_overlay", Supported: true, Requires: []string{"immutable_snapshot", "restart_safe_projection"}},
				{Name: "bounded_process_waits", Supported: true, Requires: []string{"uniform_failure_envelope"}},
				{Name: "classified_authority_repair", Supported: true, Requires: []string{"native_next_transition", "uniform_failure_envelope"}},
				{Name: "native_frozen_candidate_context", Supported: true, Requires: []string{"immutable_snapshot"}},
				{Name: "native_low_risk_verification", Supported: true, Requires: []string{"compact_v2_authority"}},
				{Name: "native_next_transition", Supported: true, Requires: []string{"target_scoped_status"}},
				{Name: "opaque_repository_context", Supported: true, Requires: []string{"compact_v2_authority", "native_next_transition"}},
				{Name: "provider_artifact_admission", Supported: true, Requires: []string{"compact_v2_authority", "native_frozen_candidate_context", "opaque_repository_context"}},
				{Name: "provider_targeted_validation_request", Supported: true, Requires: []string{"compact_v2_authority", "native_next_transition"}},
				{Name: "recovered_correction_evidence", Supported: true, Requires: []string{"compact_v2_authority", "provider_targeted_validation_request"}},
				{Name: "risk_reasons", Supported: true, Requires: []string{"repository_independent_capabilities"}},
				{Name: "scope_change_diagnostics", Supported: true, Requires: []string{"uniform_failure_envelope"}},
				{Name: "start_agent_escalation", Supported: true, Requires: []string{"risk_reasons"}},
				// START --lenses/--lenses-reason and their STATUS preflight
				// (verify-always-rdd-high S8); older binaries refuse the flags.
				{Name: "start_lens_selection", Supported: true, Requires: []string{"start_options_preflight"}},
				// The two START input features promise direct START only;
				// this one promises that a --next-transition STATUS
				// preflights both inputs and renders them into its fresh
				// review.start (rdd-risk-gated S17).
				{Name: "start_options_preflight", Supported: true, Requires: []string{"native_next_transition", "start_agent_escalation", "start_request_context"}},
				{Name: "start_request_context", Supported: true, Requires: []string{"compact_v2_authority"}},
				{Name: "validating_result_reopen", Supported: true, Requires: []string{"compact_v2_authority", "provider_artifact_admission"}},
				{Name: "provider_bound_native_git_context", Supported: true, Requires: []string{"native_frozen_candidate_context", "opaque_repository_context", "provider_artifact_admission"}},
				{Name: "provider_submission_descriptors", Supported: true, Requires: []string{"native_next_transition", "opaque_repository_context", "provider_targeted_validation_request"}},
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
			RequiredFeature: "native_next_transition", UnsupportedOutcome: "unsupported-capability", ParentOnly: true,
		},
		Compatibility: ReviewCapabilitiesCompatibility{
			MinimumProtocolMajor: 2, MaximumProtocolMajor: 2,
			AdditiveMinorPolicy: "optional-fields-only", UnknownMandatory: "reject", UnknownOptional: "ignore",
			Modes: []string{"compact-v2"},
		},
	}
}

func reviewCapabilitiesBuildIdentity(packageVersion string) (ReviewCapabilitiesBuild, error) {
	build := ReviewCapabilitiesBuild{GoVersion: runtime.Version(), VCSModified: "unknown"}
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
	build.ID = reviewCapabilitiesBuildDigest(packageVersion, build)
	return build, nil
}

func reviewCapabilitiesBuildDigest(packageVersion string, build ReviewCapabilitiesBuild) string {
	preimage := struct {
		PackageVersion string `json:"package_version"`
		GoVersion      string `json:"go_version"`
		ModuleVersion  string `json:"module_version"`
		VCS            string `json:"vcs"`
		VCSRevision    string `json:"vcs_revision"`
		VCSTime        string `json:"vcs_time"`
		VCSModified    string `json:"vcs_modified"`
	}{
		PackageVersion: packageVersion, GoVersion: build.GoVersion, ModuleVersion: build.ModuleVersion,
		VCS: build.VCS, VCSRevision: build.VCSRevision, VCSTime: build.VCSTime, VCSModified: build.VCSModified,
	}
	payload, _ := json.Marshal(preimage)
	sum := sha256.Sum256(append([]byte("gentle-ai.review-build-identity/v1\x00"), payload...))
	return "sha256:" + hex.EncodeToString(sum[:])
}

func reviewCapabilitiesExecutableDigest() (string, error) {
	path, err := reviewCapabilitiesExecutablePath()
	if err != nil {
		return "", fmt.Errorf("resolve gentle-ai executable: %w", err)
	}
	file, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf("open gentle-ai executable: %w", err)
	}
	defer file.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return "", fmt.Errorf("hash gentle-ai executable: %w", err)
	}
	return "sha256:" + hex.EncodeToString(hash.Sum(nil)), nil
}

func reviewReleaseChannel(version string) string {
	if version == "dev" || strings.Contains(strings.ToLower(version), "devel") {
		return "development"
	}
	if strings.Contains(version, "-") {
		return "prerelease"
	}
	return "stable"
}

func (result ReviewCapabilitiesResult) Validate() error {
	static := reviewCapabilitiesStaticSurface()
	if result.Schema != static.Schema || result.Contract != static.Contract || result.Protocol != static.Protocol ||
		!reflect.DeepEqual(result.Operations, static.Operations) || !reflect.DeepEqual(result.Gates, static.Gates) ||
		!reflect.DeepEqual(result.Projections, static.Projections) || !reflect.DeepEqual(result.Schemas, static.Schemas) ||
		!reflect.DeepEqual(result.Features.Mandatory, static.Features.Mandatory) || !reflect.DeepEqual(result.Features.Optional, static.Features.Optional) || !reflect.DeepEqual(result.Compatibility, static.Compatibility) {
		return errors.New("capability surface does not match the negotiated contract") // refusal:by-design world-action: provider-generated capabilities require a code fix, not an operator command
	}
	if result.Bootstrap != nil && !reflect.DeepEqual(result.Bootstrap, static.Bootstrap) {
		return errors.New("capability bootstrap does not match the negotiated contract") // refusal:by-design world-action: provider-generated bootstrap requires a code fix, not an operator command
	}
	if result.Package.Name != "gentle-ai" || strings.TrimSpace(result.Package.Version) == "" || result.Package.ReleaseChannel != reviewReleaseChannel(result.Package.Version) {
		return errors.New("capability package identity is invalid")
	}
	if strings.TrimSpace(result.Build.GoVersion) == "" || (result.Build.VCSModified != "true" && result.Build.VCSModified != "false" && result.Build.VCSModified != "unknown") ||
		result.Build.ID != reviewCapabilitiesBuildDigest(result.Package.Version, result.Build) {
		return errors.New("capability build identity is invalid")
	}
	if !validReviewCapabilitySHA256(result.Executable.SHA256) || result.Executable.Evidence != "self-reported" || result.Executable.Verification != "compare-with-published-manifest" {
		return errors.New("capability executable identity is invalid")
	}
	return validateReviewCapabilityDependencies(result.Features)
}

func validateReviewCapabilityDependencies(features ReviewCapabilitiesFeatures) error {
	known := make(map[string]struct{}, len(features.Mandatory)+len(features.Optional))
	for _, feature := range append(append([]ReviewCapabilityFeature{}, features.Mandatory...), features.Optional...) {
		if strings.TrimSpace(feature.Name) == "" || feature.Requires == nil {
			return errors.New("capability feature is incomplete")
		}
		if _, duplicate := known[feature.Name]; duplicate {
			return fmt.Errorf("duplicate capability feature %q", feature.Name)
		}
		known[feature.Name] = struct{}{}
	}
	for _, feature := range append(append([]ReviewCapabilityFeature{}, features.Mandatory...), features.Optional...) {
		for _, dependency := range feature.Requires {
			if _, ok := known[dependency]; !ok {
				return fmt.Errorf("capability feature %q requires unknown feature %q", feature.Name, dependency)
			}
		}
	}
	return nil
}

func validReviewCapabilitySHA256(value string) bool {
	if !strings.HasPrefix(value, "sha256:") || len(value) != len("sha256:")+64 {
		return false
	}
	_, err := hex.DecodeString(strings.TrimPrefix(value, "sha256:"))
	return err == nil
}
