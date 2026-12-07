package reviewtransaction

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"strings"
)

// GateRequestSchema names the published v1 gate request record.
const GateRequestSchema = "lsh.review-gate-request/v1"

// PrePRBoundarySource says how a pre-PR boundary was chosen.
type PrePRBoundarySource string

const (
	PrePRBoundaryExplicit             PrePRBoundarySource = "explicit"
	PrePRBoundaryPublicationDefault   PrePRBoundarySource = "publication-default"
	PrePRBoundaryEmptyRemoteBootstrap PrePRBoundarySource = "empty-remote-bootstrap"
)

// shellUnsafeBoundaryRefCharacters may never appear in a boundary selector.
const shellUnsafeBoundaryRefCharacters = "|&;<>()$`\\\"'*?[]{}!"

var errCommandLikeBoundaryRef = errors.New("boundary ref must be a structured ref, not a command")

// ErrMalformedAdvertisedRemoteOutput matches every malformed ls-remote
// answer.
//
// refusal:by-design world-action: the remote's advertisement has to change; no local command repairs it
var ErrMalformedAdvertisedRemoteOutput = errors.New("malformed advertised remote output")

// ErrReviewedDeliveryNotOneCommit is kept as published vocabulary.
var ErrReviewedDeliveryNotOneCommit = errors.New("reviewed delivery is not exactly one commit from its reviewed base")

// Hooks kept as published seams; nothing calls or replaces them.
var (
	finalGateAuthorizationHook = func() {}
	artifactPreimagesReadHook  = func() {}
)

// GateRequest is the published v1 gate request.
type GateRequest struct {
	Schema           string                      `json:"schema"`
	Gate             GateKind                    `json:"gate"`
	Target           Target                      `json:"target"`
	StoreDir         string                      `json:"store_dir,omitempty"`
	StoreRevision    string                      `json:"store_revision"`
	GenesisRevision  string                      `json:"genesis_revision"`
	ChainIdentity    string                      `json:"chain_identity"`
	BundleDigest     string                      `json:"bundle_digest"`
	PolicyArtifact   string                      `json:"policy_artifact"`
	PolicyContent    string                      `json:"policy_content,omitempty"`
	LedgerArtifact   string                      `json:"ledger_artifact"`
	LedgerContent    string                      `json:"ledger_content,omitempty"`
	FixDeltaArtifact string                      `json:"fix_delta_artifact,omitempty"`
	FixDeltaContent  string                      `json:"fix_delta_content,omitempty"`
	EvidenceArtifact string                      `json:"evidence_artifact"`
	EvidenceContent  string                      `json:"evidence_content,omitempty"`
	ExternalEvidence ExternalEvidenceDisposition `json:"external_evidence,omitempty"`
	Push             *PushRequest                `json:"push,omitempty"`
	PrePR            *PrePRRequest               `json:"pre_pr,omitempty"`
	Release          *ReleaseRequest             `json:"release,omitempty"`
	preimages        *gateArtifactPreimages
}

// PrePRRequest carries the pre-PR boundary and push target.
type PrePRRequest struct {
	CIAttestationArtifact string                  `json:"ci_attestation_artifact"`
	Boundary              *PrePRBoundarySelection `json:"boundary,omitempty"`
	PushRemote            string                  `json:"push_remote,omitempty"`
	PushRemoteIdentity    string                  `json:"push_remote_identity,omitempty"`
}

// PushRequest carries the pre-push boundary and push target.
type PushRequest struct {
	Boundary           PrePRBoundarySelection `json:"boundary"`
	MergeBase          string                 `json:"merge_base"`
	PushRemote         string                 `json:"push_remote"`
	PushRemoteIdentity string                 `json:"push_remote_identity"`
	DeliveryBaseTree   string                 `json:"delivery_base_tree,omitempty"`
	ReviewedBaseTree   string                 `json:"reviewed_base_tree,omitempty"`
}

// PrePRBoundarySelection is a resolved publication boundary.
type PrePRBoundarySelection struct {
	Source         PrePRBoundarySource `json:"source"`
	Selector       string              `json:"selector"`
	Commit         string              `json:"commit"`
	MergeBase      string              `json:"merge_base"`
	Remote         string              `json:"remote,omitempty"`
	RemoteRef      string              `json:"remote_ref,omitempty"`
	RemoteIdentity string              `json:"remote_identity,omitempty"`
}

// ReleaseRequest carries the release evidence artifacts.
type ReleaseRequest struct {
	Revision                    string                 `json:"revision"`
	ConfigurationArtifact       string                 `json:"configuration_artifact"`
	ConfigurationContent        string                 `json:"configuration_content,omitempty"`
	GeneratedArtifact           string                 `json:"generated_artifact"`
	GeneratedContent            string                 `json:"generated_content,omitempty"`
	ProvenanceArtifact          string                 `json:"provenance_artifact"`
	ProvenanceContent           string                 `json:"provenance_content,omitempty"`
	PublicationBoundaryArtifact string                 `json:"publication_boundary_artifact"`
	PublicationBoundaryContent  string                 `json:"publication_boundary_content,omitempty"`
	PublicationState            PublicationState       `json:"publication_state"`
	EvidenceFreshnessArtifact   string                 `json:"evidence_freshness_artifact"`
	EvidenceFreshnessContent    string                 `json:"evidence_freshness_content,omitempty"`
	EvidenceFreshnessState      EvidenceFreshnessState `json:"evidence_freshness_state"`
}

// gateArtifactPreimages holds the raw bytes of each gate artifact.
type gateArtifactPreimages struct {
	policy, ledger, fixDelta, evidence                    []byte
	configuration, generated, provenance                  []byte
	publicationBoundary, evidenceFreshness, ciAttestation []byte
}

// NativeGateEvaluation is a gate verdict with its context.
type NativeGateEvaluation struct {
	Result    GateResult
	Reason    string
	Context   GateContext
	Cause     error             `json:"-"`
	Contended bool              `json:"-"`
	Relation  CandidateRelation `json:"relation,omitempty"`
	Next      *GateNextStep     `json:"next,omitempty"`
}

// GateNextStep names the transition that follows a gate verdict.
type GateNextStep struct {
	Transition string `json:"transition,omitempty"`
	ReasonCode string `json:"reason_code"`
}

// resolvedPrePRRefs is kept as published vocabulary.
type resolvedPrePRRefs struct {
	Selection, TrackingBoundary PrePRBoundarySelection
	TrackingPresent             bool
	HeadCommit, BaseCommit      string
	DeliveredCommitCount        int
	PushRemote                  string
}

// GateTargetResolutionError reports which input a gate target needs.
type GateTargetResolutionError struct {
	RequiredInput string
	Err           error
}

func (err *GateTargetResolutionError) Error() string {
	if err == nil || err.Err == nil {
		// refusal:by-design world-action: an empty resolution error has no cause to act on; the caller supplies the cause
		return "review gate target resolution failed"
	}
	return err.Err.Error()
}

func (err *GateTargetResolutionError) Unwrap() error {
	if err == nil {
		return nil
	}
	return err.Err
}

// GateRemoteFetchRequiredError says an advertised commit is missing locally.
type GateRemoteFetchRequiredError struct {
	Remote string
}

func (*GateRemoteFetchRequiredError) Error() string {
	return "advertised base commit is not available locally; fetch before validation"
}

// GitAdvertisedRemoteOutputError reports an ls-remote answer that is not one
// exact advertisement.
type GitAdvertisedRemoteOutputError struct {
	Remote string
	Ref    string
	Output string
}

func (err *GitAdvertisedRemoteOutputError) Error() string {
	return fmt.Sprintf("git ls-remote --heads %s %s returned malformed advertised remote output: %q", err.Remote, err.Ref, err.Output)
}

func (err *GitAdvertisedRemoteOutputError) Unwrap() error {
	return ErrMalformedAdvertisedRemoteOutput
}

// baseRefTargetResolutionError asks the caller for an explicit base ref.
func baseRefTargetResolutionError(message string) error {
	return &GateTargetResolutionError{RequiredInput: "base_ref", Err: errors.New(message)}
}

// validateBoundaryRefSelector refuses anything a shell or Git option parser
// could treat as more than a ref name.
func validateBoundaryRefSelector(name, value string) error {
	refused := value == "" || value != strings.TrimSpace(value) || len(value) > 512 ||
		strings.ContainsAny(value, shellUnsafeBoundaryRefCharacters) || strings.HasPrefix(value, "-") ||
		strings.Contains(value, "..") || strings.Contains(value, "@{")
	if !refused {
		for _, r := range value {
			if r < 0x21 || r > 0x7e {
				refused = true
				break
			}
		}
	}
	if refused {
		return fmt.Errorf("%w: %s", errCommandLikeBoundaryRef, name)
	}
	return nil
}

// BuildPrePRTarget resolves the pre-PR boundary and returns the base-diff
// target with its pre-PR request.
func BuildPrePRTarget(ctx context.Context, repo string, selector string, ciAttestation string, intendedUntracked []string) (Target, *PrePRRequest, error) {
	return buildPrePRTarget(ctx, repo, selector, ciAttestation, intendedUntracked)
}

func buildPrePRTarget(ctx context.Context, repo string, selector string, ciAttestation string, intendedUntracked []string) (Target, *PrePRRequest, error) {
	selection, err := selectPrePRBoundary(ctx, repo, selector)
	if err != nil {
		return Target{}, nil, err
	}
	pushRemote, _, _ := publicationRemote(ctx, repo)
	pushIdentity, err := pushRepositoryIdentity(ctx, repo, pushRemote)
	if err != nil {
		return Target{}, nil, err
	}
	var untracked []string
	if intendedUntracked != nil {
		untracked = append([]string{}, intendedUntracked...)
	}
	target := Target{Kind: TargetBaseDiff, BaseRef: selection.MergeBase, IntendedUntracked: untracked}
	request := &PrePRRequest{
		CIAttestationArtifact: ciAttestation,
		Boundary:              &selection,
		PushRemote:            pushRemote,
		PushRemoteIdentity:    pushIdentity,
	}
	return target, request, nil
}

// selectPrePRBoundary resolves an explicit selector, or the publication
// remote's default branch when the selector is blank, and binds the merge
// base with HEAD.
func selectPrePRBoundary(ctx context.Context, repo, selector string) (PrePRBoundarySelection, error) {
	selector = strings.TrimSpace(selector)
	var selection PrePRBoundarySelection
	if selector != "" {
		if filepath.IsAbs(selector) {
			return PrePRBoundarySelection{}, errors.New("explicit pre-PR base selector must not be an absolute path")
		}
		if err := validateBoundaryRefSelector("pre-PR base selector", selector); err != nil {
			return PrePRBoundarySelection{}, err
		}
		resolved, err := resolveAdvertisedSelector(ctx, repo, selector, PrePRBoundaryExplicit)
		if err != nil {
			return PrePRBoundarySelection{}, err
		}
		selection = resolved
	} else {
		ref, remote, commit, baseErr := resolveAuthoritativePublicationBase(ctx, repo)
		identity, identityErr := remoteRepositoryIdentity(ctx, repo, remote)
		if baseErr != nil {
			return PrePRBoundarySelection{}, baseErr
		}
		if identityErr != nil {
			return PrePRBoundarySelection{}, identityErr
		}
		selection = PrePRBoundarySelection{
			Source:         PrePRBoundaryPublicationDefault,
			Selector:       ref,
			Commit:         commit,
			Remote:         remote,
			RemoteRef:      ref,
			RemoteIdentity: identity,
		}
	}

	head, err := resolveCommit(ctx, repo, "HEAD")
	if err != nil {
		return PrePRBoundarySelection{}, err
	}
	output, err := runGit(ctx, repo, nil, nil, "merge-base", "--all", head, selection.Commit)
	bases := strings.Fields(string(output))
	if err != nil || len(bases) != 1 {
		message := fmt.Sprintf("publication base has %d merge bases; pass --base-ref <remote>/<branch>", len(bases))
		if err != nil {
			return PrePRBoundarySelection{}, errors.New(message)
		}
		return PrePRBoundarySelection{}, baseRefTargetResolutionError(message)
	}
	selection.MergeBase = strings.TrimSpace(string(output))
	return selection, nil
}

// resolveAuthoritativePublicationBase reads the default branch the
// publication remote advertises and resolves it locally.
func resolveAuthoritativePublicationBase(ctx context.Context, repo string) (string, string, string, error) {
	remote, configured, _ := publicationRemote(ctx, repo)
	if !configured {
		return "", "", "", baseRefTargetResolutionError("publication target remote is not configured; pass --base-ref <remote>/<branch>")
	}
	output, err := runGit(ctx, repo, nil, nil, "ls-remote", "--symref", remote, "HEAD")
	if err != nil {
		return "", "", "", fmt.Errorf("query publication target default branch: %w", err)
	}
	ref := ""
	for _, line := range strings.Split(string(output), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 3 && fields[0] == "ref:" && strings.HasPrefix(fields[1], "refs/heads/") && fields[2] == "HEAD" {
			ref = fields[1]
		}
	}
	if ref == "" {
		return "", "", "", baseRefTargetResolutionError("publication target default branch is unavailable; pass --base-ref <remote>/<branch>")
	}
	selector := remote + "/" + strings.TrimPrefix(ref, "refs/heads/")
	selection, err := advertisedRemoteRef(ctx, repo, remote, ref, selector, PrePRBoundaryPublicationDefault)
	if err != nil {
		return "", "", "", err
	}
	return selection.RemoteRef, selection.Remote, selection.Commit, nil
}

// advertisedRemoteRef reads one full branch ref from a remote and requires
// its commit to exist locally.
func advertisedRemoteRef(ctx context.Context, repo, remote, ref, selector string, source PrePRBoundarySource) (PrePRBoundarySelection, error) {
	identity, err := remoteRepositoryIdentity(ctx, repo, remote)
	if err != nil {
		return PrePRBoundarySelection{}, err
	}
	output, err := runGit(ctx, repo, nil, nil, "ls-remote", "--heads", remote, ref)
	if err != nil {
		return PrePRBoundarySelection{}, fmt.Errorf("query base remote %q: %w", remote, err)
	}
	trimmed := strings.TrimSpace(string(output))
	if trimmed == "" {
		return PrePRBoundarySelection{}, baseRefTargetResolutionError(fmt.Sprintf("base selector %q is not a current advertised remote branch; pass --base-ref <remote>/<branch>", selector))
	}
	malformed := &GitAdvertisedRemoteOutputError{Remote: remote, Ref: ref, Output: trimmed}
	if strings.ContainsAny(trimmed, "\r\n\x00") {
		return PrePRBoundarySelection{}, malformed
	}
	fields := strings.Fields(trimmed)
	if len(fields) != 2 || fields[1] != ref || !validGitTree(fields[0]) {
		return PrePRBoundarySelection{}, malformed
	}
	if commit, err := resolveCommit(ctx, repo, fields[0]); err != nil || commit != fields[0] {
		return PrePRBoundarySelection{}, &GateRemoteFetchRequiredError{Remote: remote}
	}
	return PrePRBoundarySelection{
		Source:         source,
		Selector:       selector,
		Commit:         fields[0],
		Remote:         remote,
		RemoteRef:      ref,
		RemoteIdentity: identity,
	}, nil
}

// resolveAdvertisedSelector finds exactly one advertised remote branch for
// an explicit selector, either "<remote>/<branch>" or a bare branch name.
func resolveAdvertisedSelector(ctx context.Context, repo, selector string, source PrePRBoundarySource) (PrePRBoundarySelection, error) {
	if validGitTree(selector) {
		return PrePRBoundarySelection{}, baseRefTargetResolutionError(fmt.Sprintf("explicit pre-PR base %q must name an advertised remote branch; pass --base-ref <remote>/<branch>", selector))
	}
	output, err := runGit(ctx, repo, nil, nil, "remote")
	if err != nil {
		return PrePRBoundarySelection{}, err
	}
	qualified := strings.Contains(selector, "/")
	var candidates []PrePRBoundarySelection
	var skipped []error
	for _, remote := range strings.Fields(string(output)) {
		branch := selector
		if strings.HasPrefix(selector, remote+"/") {
			branch = strings.TrimPrefix(selector, remote+"/")
		} else if qualified {
			continue
		}
		if _, err := runGit(ctx, repo, nil, nil, "check-ref-format", "--branch", branch); err != nil {
			continue
		}
		identity, err := remoteRepositoryIdentity(ctx, repo, remote)
		if err != nil {
			if qualified {
				return PrePRBoundarySelection{}, err
			}
			skipped = append(skipped, err)
			continue
		}
		listed, err := runGit(ctx, repo, nil, nil, "ls-remote", "--heads", remote, branch)
		if err != nil {
			if qualified {
				return PrePRBoundarySelection{}, err
			}
			skipped = append(skipped, err)
			continue
		}
		trimmed := strings.TrimSpace(string(listed))
		if trimmed == "" {
			continue
		}
		ref := "refs/heads/" + branch
		for _, line := range strings.Split(trimmed, "\n") {
			line = strings.TrimSpace(line)
			fields := strings.Fields(line)
			if len(fields) != 2 || !validGitTree(fields[0]) || fields[1] != ref {
				return PrePRBoundarySelection{}, &GitAdvertisedRemoteOutputError{Remote: remote, Ref: branch, Output: line}
			}
			candidates = append(candidates, PrePRBoundarySelection{
				Source:         source,
				Selector:       selector,
				Commit:         fields[0],
				Remote:         remote,
				RemoteRef:      ref,
				RemoteIdentity: identity,
			})
		}
	}
	if len(candidates) == 0 && len(skipped) > 0 {
		return PrePRBoundarySelection{}, errors.Join(skipped...)
	}
	if len(candidates) != 1 {
		return PrePRBoundarySelection{}, baseRefTargetResolutionError(fmt.Sprintf("explicit pre-PR base %q is missing or ambiguous on advertised remote branches; pass --base-ref <remote>/<branch>", selector))
	}
	selection := candidates[0]
	if commit, err := resolveCommit(ctx, repo, selection.Commit); err != nil || commit != selection.Commit {
		return PrePRBoundarySelection{}, &GateRemoteFetchRequiredError{Remote: selection.Remote}
	}
	return selection, nil
}

// resolveCommit peels a revision to a commit object name.
func resolveCommit(ctx context.Context, repo string, revision string) (string, error) {
	output, err := runGit(ctx, repo, nil, nil, "rev-parse", "--verify", strings.TrimSpace(revision)+"^{commit}")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(output)), nil
}

// publicationRemote picks the remote a push would publish to. It never
// fails, and it does not check that the chosen name is a configured remote.
func publicationRemote(ctx context.Context, repo string) (string, bool, error) {
	branch := ""
	if output, err := runGit(ctx, repo, nil, nil, "symbolic-ref", "--quiet", "--short", "HEAD"); err == nil {
		branch = strings.TrimSpace(string(output))
	}
	var keys []string
	if branch != "" {
		keys = append(keys, "branch."+branch+".pushRemote")
	}
	keys = append(keys, "remote.pushDefault")
	if branch != "" {
		keys = append(keys, "branch."+branch+".remote")
	}
	for _, key := range keys {
		if value, ok := txGitConfigValue(ctx, repo, key); ok {
			return value, true, nil
		}
	}
	if _, ok := txGitConfigValue(ctx, repo, "remote.origin.url"); ok {
		return "origin", true, nil
	}
	return "", false, nil
}

// txGitConfigValue reads a config key and reports whether it holds a
// non-blank value.
func txGitConfigValue(ctx context.Context, repo, key string) (string, bool) {
	output, err := runGit(ctx, repo, nil, nil, "config", "--get", key)
	if err != nil {
		return "", false
	}
	value := strings.TrimSpace(string(output))
	return value, value != ""
}

func publicationRemoteConfigured(ctx context.Context, repo string) (bool, error) {
	_, configured, err := publicationRemote(ctx, repo)
	return configured, err
}

// remoteRepositoryIdentity digests the location a remote's URL names.
func remoteRepositoryIdentity(ctx context.Context, repo, remote string) (string, error) {
	output, err := runGit(ctx, repo, nil, nil, "config", "--get", "remote."+remote+".url")
	if err != nil {
		return "", err
	}
	value := strings.TrimSpace(string(output))
	if value == "" {
		return "", errors.New("publication remote URL is not configured")
	}
	return repositoryLocationIdentity(ctx, repo, value)
}

// pushRepositoryIdentity prefers the remote's push URL over its URL.
func pushRepositoryIdentity(ctx context.Context, repo, remote string) (string, error) {
	if value, ok := txGitConfigValue(ctx, repo, "remote."+remote+".pushurl"); ok {
		return repositoryLocationIdentity(ctx, repo, value)
	}
	return remoteRepositoryIdentity(ctx, repo, remote)
}

// repositoryLocationIdentity normalizes a URL, scp-like address or path and
// returns the plain digest of the result.
func repositoryLocationIdentity(ctx context.Context, repo, value string) (string, error) {
	var location string
	if parsed, err := url.Parse(value); err == nil && parsed.Scheme != "" && parsed.Opaque == "" {
		location = strings.ToLower(parsed.Host) + "/" + strings.Trim(parsed.Path, "/")
	} else if colon := strings.Index(value, ":"); colon > 0 && !strings.Contains(value[:colon], "/") {
		host := value[:colon]
		if at := strings.LastIndex(host, "@"); at >= 0 {
			host = host[at+1:]
		}
		location = strings.ToLower(host) + "/" + value[colon+1:]
	} else if !filepath.IsAbs(value) {
		output, err := runGit(ctx, repo, nil, nil, "rev-parse", "--show-toplevel")
		if err != nil {
			return "", errors.New("publication remote identity cannot be derived")
		}
		location = filepath.Clean(filepath.Join(strings.TrimSpace(string(output)), value))
	} else {
		location = value
	}
	location = strings.TrimSuffix(strings.TrimRight(location, "/"), ".git")
	return txPlainDigest([]byte(location)), nil
}
