package cli

// Contract tests for unit R1 (review_facade.go, review_facade_exec.go,
// review_facade_input_unix.go). They pin the behaviors docs/specs/go/cli-r1a.md
// and docs/specs/go/cli-r1b.md state that the existing tests do not already
// cover: the flag surfaces of every facade verb, the payload hash pre-images,
// the dispatch and preflight refusals, the negotiated runner goroutine, and
// the exact refusal and result texts the facade builds itself.

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

const contractR1RootUsage = "Usage: lsh review <acknowledge-approved|capture-result|capture-correction-plan|capture-refuter|capture-unachievable|capture-validation|lens-context|capabilities|assess|start|validate|status|run|repair|invalidate|abandon|recover|reclaim|store-reset|inspect-authority|inspect-candidate|reopen-results|schema> [flags]\n\nOrdinary review facade; repository scope, authority, canonical artifacts, and lifecycle transitions are derived by Go. Provider transports relay opaque bytes only; Go materializes, admits, captures, and closes review on its final causal event. Generic review recover remains unchanged. Use review repair --preflight to inspect damaged authority and its leaf disposition plan. Manage the remembered 'Review and allow this session' consent answer with review consent <status|revoke>.\n"

const contractR1StatusUsage = "Usage: lsh review status [flags]\n" +
	"\n" +
	"Read every compact-v2 authority from the shared Git common directory; initialize local Git only for a genuinely unversioned workspace.\n" +
	"\n" +
	"Flags:\n" +
	"  --action-eligibility\n" +
	"      include optional machine-readable review action eligibility in negotiated output (default \"false\")\n" +
	"  --agent <value>\n" +
	"      generated active runtime identity for negotiated lifecycle routing\n" +
	"  --base-ref <value>\n" +
	"      optional negotiated immutable base-to-HEAD target\n" +
	"  --base-tree <value>\n" +
	"      optional negotiated resolved immutable overlay base tree\n" +
	"  --committed-only\n" +
	"      acknowledge that --base-ref selects committed-only review scope (default \"false\")\n" +
	"  --contract <value>\n" +
	"      optional negotiated review integration contract\n" +
	"  --cwd <value>\n" +
	"      repository path (default \".\")\n" +
	"  --escalate-item <value>\n" +
	"      preflight review start --escalate-item (1-6) and render it into the fresh START next transition\n" +
	"  --escalate-reason <value>\n" +
	"      preflight review start --escalate-reason and render it into the fresh START next transition\n" +
	"  --expected-untracked-inventory <value>\n" +
	"      sha256 inventory digest from review status\n" +
	"  --gate <value>\n" +
	"      lifecycle gate for an approved receipt transition (default \"pre-commit\")\n" +
	"  --intended-untracked <value>\n" +
	"      repo-relative untracked path to include; repeat for each path\n" +
	"  --intended-untracked-selection <value>\n" +
	"      provider-bound intended-untracked selection JSON; replay the submission's target and lineage selectors unchanged\n" +
	"  --lenses <value>\n" +
	"      preflight review start --lenses; an exact reviewing recovery may resume its matching frozen selection\n" +
	"  --lenses-reason <value>\n" +
	"      preflight review start --lenses-reason; a resumed recovery keeps its matching frozen reason\n" +
	"  --lineage <value>\n" +
	"      optional explicit lineage selector for negotiated target status\n" +
	"  --next-transition\n" +
	"      include the optional canonical native next transition in negotiated output (default \"false\")\n" +
	"  --non-blocking-findings\n" +
	"      include the optional non_blocking_findings (with claims) of a correction_required or escalated authority in negotiated output; requires --contract lsh.review-integration/v2 (default \"false\")\n" +
	"  --phase-timings\n" +
	"      emit opt-in native STATUS phase timing diagnostics (default \"false\")\n" +
	"  --projection <value>\n" +
	"      negotiated target projection: workspace or staged (default \"workspace\")\n" +
	"  --recovery-actor <value>\n" +
	"      authorized recovery actor\n" +
	"  --recovery-authorization <value>\n" +
	"      exact authorized recovery binding\n" +
	"  --recovery-reason <value>\n" +
	"      authorized recovery reason\n" +
	"  --recovery-successor-lineage <value>\n" +
	"      authorized successor lineage for a recovery transition\n" +
	"  --repair-actor <value>\n" +
	"      authorized leaf authority disposition actor\n" +
	"  --repair-authorization <value>\n" +
	"      exact leaf authority disposition authorization binding\n" +
	"  --repair-reason <value>\n" +
	"      authorized leaf authority disposition reason\n" +
	"  --repository-context <value>\n" +
	"      opaque repository context START published for the lineage being resumed\n" +
	"  --request-context <value>\n" +
	"      preflight review start --request-context: validate the request file without creating authority and render it into the fresh START next transition\n" +
	"  --untracked-scope <value>\n" +
	"      explicit untracked scope: exclude or select\n" +
	"  --workspace-overlay\n" +
	"      select a negotiated base-ref workspace overlay target (default \"false\")\n" +
	"  -h, --help\n" +
	"      show this help\n"

const contractR1StartUsage = "Usage: lsh review start [flags]\n" +
	"\n" +
	"Freeze live Git scope and derive the bounded review tier, lenses, and correction budget.\n" +
	"\n" +
	"Flags:\n" +
	"  --agent <value>\n" +
	"      generated active runtime identity for negotiated lifecycle routing\n" +
	"  --base-ref <value>\n" +
	"      optional base revision for immutable base-to-HEAD review\n" +
	"  --committed-only\n" +
	"      acknowledge that --base-ref excludes dirty tracked changes (default \"false\")\n" +
	"  --consent <value>\n" +
	"      negotiated consent declaration: relay to receive the typed blocking consent question, granted, granted-session (review and allow this Claude Code session) or declined to answer it for the exact frozen candidate\n" +
	"  --contract <value>\n" +
	"      optional negotiated review integration contract\n" +
	"  --cwd <value>\n" +
	"      repository path (default \".\")\n" +
	"  --escalate-item <value>\n" +
	"      raise the risk to high by citing one high-risk item (1-6), exactly like review assess; never lowers a tier and is frozen with the review\n" +
	"  --escalate-reason <value>\n" +
	"      one-line reason for --escalate-item\n" +
	"  --expected-untracked-inventory <value>\n" +
	"      sha256 inventory digest from review status\n" +
	"  --focus <value>\n" +
	"      dominant standard-risk focus: risk, resilience, readability, or reliability; large pure documentation always uses readability (default \"reliability\")\n" +
	"  --intended-untracked <value>\n" +
	"      repo-relative untracked path to include; repeat for each path\n" +
	"  --lenses <value>\n" +
	"      comma-separated 4R lenses the agent selected for what it touched and how (risk, resilience, readability, reliability); replaces --focus and is frozen with the authority\n" +
	"  --lenses-reason <value>\n" +
	"      one-line reason for --lenses\n" +
	"  --lineage <value>\n" +
	"      optional explicit review lineage identifier\n" +
	"  --locale <value>\n" +
	"      optional consent-envelope locale: en or es\n" +
	"  --policy <value>\n" +
	"      optional review policy file; the native bounded policy is used by default\n" +
	"  --projection <value>\n" +
	"      candidate projection: workspace or staged; staged base-diff records post-commit delivery provenance (default \"workspace\")\n" +
	"  --request-context <value>\n" +
	"      optional file with the verbatim request or feature specs this candidate was built for, plus an optional `## Verify` section with per-spec verdicts and probes; frozen with the review and shown to every lens\n" +
	"  --target <value>\n" +
	"      exact frozen target identity for negotiated START\n" +
	"  --target-evidence <value>\n" +
	"      self-describing negotiated candidate evidence (v1:kind:projection:base_tree:candidate_tree:paths_digest) bound to --target, so a stale refusal names the truthful cause (#4494)\n" +
	"  --trace <value>\n" +
	"      optional diagnostic operation metadata trace path\n" +
	"  --untracked-scope <value>\n" +
	"      explicit untracked scope: exclude or select\n" +
	"  --workspace-overlay\n" +
	"      include branch commits and the live workspace over --base-ref (default \"false\")\n" +
	"  -h, --help\n" +
	"      show this help\n"

const contractR1RecoverUsage = "Usage: lsh review recover [flags]\n" +
	"\n" +
	"Create an auditable successor authority without changing its predecessor.\n" +
	"\n" +
	"Flags:\n" +
	"  --actor <value>\n" +
	"      recovery actor\n" +
	"  --base-ref <value>\n" +
	"      optional base revision for immutable base-to-HEAD review\n" +
	"  --committed-only\n" +
	"      acknowledge that --base-ref excludes dirty tracked changes (default \"false\")\n" +
	"  --cwd <value>\n" +
	"      repository path (default \".\")\n" +
	"  --disposition <value>\n" +
	"      scope_changed, invalidated, or escalated\n" +
	"  --expected-predecessor-revision <value>\n" +
	"      exact predecessor revision\n" +
	"  --expected-untracked-inventory <value>\n" +
	"      sha256 inventory digest from review status\n" +
	"  --focus <value>\n" +
	"      dominant standard-risk focus; large pure documentation always uses readability (default \"reliability\")\n" +
	"  --intended-untracked <value>\n" +
	"      repo-relative untracked path to include; repeat for each path\n" +
	"  --maintainer-authorization <value>\n" +
	"      exact LF-only lsh.review-recovery-authorization/v1 binding: predecessor_lineage, predecessor_revision, target_identity, optional native successor_lineage, actor, reason\n" +
	"  --policy <value>\n" +
	"      optional review policy file\n" +
	"  --predecessor-lineage <value>\n" +
	"      explicit predecessor lineage\n" +
	"  --projection <value>\n" +
	"      successor projection: workspace or staged (default: predecessor projection)\n" +
	"  --reason <value>\n" +
	"      recovery reason\n" +
	"  --release-scope\n" +
	"      recover an approved current-changes review into the immutable HEAD first-parent release scope (default \"false\")\n" +
	"  --successor-lineage <value>\n" +
	"      identifier for the successor authority this creates; you choose a new one, it only has to differ from every existing lineage\n" +
	"  --untracked-scope <value>\n" +
	"      explicit untracked scope for a current-changes successor: exclude or select (default: inherit the predecessor's frozen declaration)\n" +
	"  --workspace-overlay\n" +
	"      recover an approved base-diff into the exact staged index over --base-ref (default \"false\")\n" +
	"  -h, --help\n" +
	"      show this help\n"

const contractR1InvalidateUsage = "Usage: lsh review invalidate [flags]\n" +
	"\n" +
	"Terminally invalidate one explicit pristine reviewing authority. An approved compact authority is no longer invalidated by this verb -- invalidated is a derived verdict `review validate --gate <gate>` reports directly, never a write.\n" +
	"\n" +
	"Flags:\n" +
	"  --cwd <value>\n" +
	"      repository path\n" +
	"  --expected-revision <value>\n" +
	"      exact current authority revision\n" +
	"  --gate <value>\n" +
	"      retained only to name the runnable `review validate --gate <gate>` alternative for an approved compact authority; performs no gate-derived invalidation\n" +
	"  --lineage <value>\n" +
	"      explicit review lineage identifier\n" +
	"  --reason <value>\n" +
	"      non-empty terminal invalidation reason for a pristine reviewing authority\n" +
	"  -h, --help\n" +
	"      show this help\n"

const contractR1ValidateUsage = "Usage: lsh review validate [flags]\n" +
	"\n" +
	"Validate delivery-gate syntax and report the repository policy that governs delivery.\n" +
	"\n" +
	"Flags:\n" +
	"  --base-ref <value>\n" +
	"      accepted historical pre-pr publication base\n" +
	"  --contract <value>\n" +
	"      optional negotiated review integration contract\n" +
	"  --cwd <value>\n" +
	"      repository path (default \".\")\n" +
	"  --gate <value>\n" +
	"      lifecycle gate: post-apply, pre-commit, pre-push, pre-pr, or release\n" +
	"  --lineage <value>\n" +
	"      accepted historical lineage selector; gates do not read authority\n" +
	"  --policy <value>\n" +
	"      accepted historical policy artifact\n" +
	"  --pre-pr-ci-attestation <value>\n" +
	"      accepted historical pre-pr CI attestation\n" +
	"  --release-configuration <value>\n" +
	"      accepted historical release configuration artifact\n" +
	"  --release-evidence-freshness <value>\n" +
	"      accepted historical current release evidence artifact\n" +
	"  --release-generated <value>\n" +
	"      accepted historical generated artifact manifest\n" +
	"  --release-provenance <value>\n" +
	"      accepted historical release provenance artifact\n" +
	"  --release-publication-boundary <value>\n" +
	"      accepted historical sealed publication boundary artifact\n" +
	"  -h, --help\n" +
	"      show this help\n"

func contractR1ErrorText(err error) string {
	if err == nil {
		return "<nil>"
	}
	return err.Error()
}

// contractR1Code returns the preflight classification code of err, or "".
func contractR1Code(err error) string {
	var preflight *reviewIntegrationPreflightError
	if !errors.As(err, &preflight) {
		return ""
	}
	return preflight.classification().Code
}

// contractR1Keys returns the top-level keys of one JSON object in order.
func contractR1Keys(t *testing.T, payload []byte) []string {
	t.Helper()
	decoder := json.NewDecoder(bytes.NewReader(payload))
	if token, err := decoder.Token(); err != nil || token != json.Delim('{') {
		t.Fatalf("not an object: %s", payload)
	}
	var keys []string
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			t.Fatal(err)
		}
		keys = append(keys, token.(string))
		var skip json.RawMessage
		if err := decoder.Decode(&skip); err != nil {
			t.Fatal(err)
		}
	}
	return keys
}

func contractR1SHA(payload string) string {
	sum := sha256.Sum256([]byte(payload))
	return "sha256:" + hex.EncodeToString(sum[:])
}

// contractR1Refusal checks one refusal's exact text and classification code
// ("" means: not a preflight refusal).
func contractR1Refusal(t *testing.T, label string, err error, text, code string) {
	t.Helper()
	if got := contractR1ErrorText(err); got != text {
		t.Errorf("%s: error = %q, want %q", label, got, text)
	}
	if got := contractR1Code(err); got != code {
		t.Errorf("%s: classification code = %q, want %q", label, got, code)
	}
}

func contractR1DecodeFailure(t *testing.T, payload []byte) ReviewIntegrationFailure {
	t.Helper()
	var failure ReviewIntegrationFailure
	if err := json.Unmarshal(payload, &failure); err != nil {
		t.Fatalf("decode failure envelope %q: %v", payload, err)
	}
	return failure
}

func TestContractR1ConstantsAndDeadlines(t *testing.T) {
	v2 := "lsh.review-integration/v2"
	values := map[string][2]string{
		"reviewContractRequiredForActionEligibilityReason": {reviewContractRequiredForActionEligibilityReason, "--action-eligibility and --next-transition require --contract " + v2},
		"reviewNonBlockingFindingsRequiresContractReason":  {reviewNonBlockingFindingsRequiresContractReason, "--non-blocking-findings requires --contract " + v2},
		"reviewStatusTargetSelectorsRequireContractReason": {reviewStatusTargetSelectorsRequireContractReason, "review status target selectors require --contract " + v2},
		"reviewStartTargetRequiresContractReason":          {reviewStartTargetRequiresContractReason, "review start --target requires --contract " + v2},
		"reviewStartConsentRequiresContractReason":         {reviewStartConsentRequiresContractReason, "review start --consent requires the negotiated form; rerun as lsh review start --contract " + v2 + " with the bound --target and --projection"},
		"reviewStartConsentValueReason":                    {reviewStartConsentValueReason, "review start --consent accepts exactly relay, granted, or declined (or granted-session when a Claude Code session is resolved); rerun lsh review start with one of those values"},
		"reviewTraceRetryGuidance":                         {reviewTraceRetryGuidance, "rerun the same command with a writable --trace path; the authority is already committed and an identical retry is idempotent"},
		"ReviewStartConsentDeclinedThisCandidate":          {ReviewStartConsentDeclinedThisCandidate, "declined_this_candidate"},
		"reviewStartEmptyCandidateHint":                    {reviewStartEmptyCandidateHint, "the candidate has no pending changes; already-committed work can be reviewed by rerunning review start with --base-ref <commit> naming the base to compare against"},
		"reviewUndeclaredRuntimeIdentitySlot":              {reviewUndeclaredRuntimeIdentitySlot, "<your-runtime-identity>"},
		"reviewChangeTheCandidate":                         {reviewChangeTheCandidate, "change the candidate first (edit the files you want reviewed, and stage them if you review the staged projection)"},
		"reviewDisabledUnmanagedReason":                    {reviewDisabledUnmanagedReason, "receipt-driven development is disabled and no receipt governs this candidate, so delivery follows ordinary repository policy"},
		"reviewEnabledUnmanagedReason":                     {reviewEnabledUnmanagedReason, "review enforcement is enabled but no review authority governs this candidate, so delivery follows ordinary repository policy"},
		"facadeReviewPolicy":                               {facadeReviewPolicy, "lsh native bounded review policy.\n\nOnly candidate-caused BLOCKER or CRITICAL findings may require correction. Pre-existing and base-only findings are follow-ups. One correction is bounded by the frozen original scope. Gates are informational and unmanaged; ordinary repository policy decides delivery.\n"},
		"errReviewTargetedValidationInconclusive":          {errReviewTargetedValidationInconclusive.Error(), "targeted validation is inconclusive"},
		"errFacadeArtifactManifestInputNotRegular":         {errFacadeArtifactManifestInputNotRegular.Error(), "artifact manifest input must be a regular file"},
	}
	for name, pair := range values {
		if pair[0] != pair[1] {
			t.Errorf("%s = %q, want %q", name, pair[0], pair[1])
		}
	}
	kinds := map[ReviewReceiptDiscoveryKind]string{
		ReviewReceiptMissing: "receipt_missing", ReviewReceiptUnrelated: "receipt_unrelated",
		ReviewReceiptScopeChanged: "receipt_scope_changed", ReviewReceiptAmbiguous: "receipt_ambiguous",
		ReviewAuthorityCorrupted: "authority_corrupted", ReviewReceiptTargetUnresolvable: "target_unresolvable",
		ReviewGateRemoteFetchRequired: "remote_fetch_required", ReviewAuthorityInventoryBusy: "inventory_busy",
		ReviewAuthorityLockUnverifiable: "lock_holder_unverifiable",
	}
	for kind, want := range kinds {
		if string(kind) != want {
			t.Errorf("discovery kind %q, want %q", kind, want)
		}
	}
	if derivedRangeNone != 0 || derivedRangeCandidate != 1 || derivedRangeBoundaryReachesHead != 2 {
		t.Errorf("derived range outcomes = %d %d %d, want 0 1 2", derivedRangeNone, derivedRangeCandidate, derivedRangeBoundaryReachesHead)
	}
	if reviewFacadeOperationTimeout != 25*time.Second {
		t.Errorf("reviewFacadeOperationTimeout = %s, want 25s", reviewFacadeOperationTimeout)
	}
	if reviewFacadeStartOperationTimeout != 120*time.Second {
		t.Errorf("reviewFacadeStartOperationTimeout = %s, want 2m0s", reviewFacadeStartOperationTimeout)
	}
	original := reviewFacadeOperationTimeout
	t.Cleanup(func() { reviewFacadeOperationTimeout = original })
	reviewFacadeOperationTimeout = 7 * time.Millisecond
	for operation, want := range map[string]time.Duration{
		"review.start": 120 * time.Second, "review.status": 7 * time.Millisecond, "review.repair": 7 * time.Millisecond,
		"review.validate": 7 * time.Millisecond, "": 7 * time.Millisecond, "start": 7 * time.Millisecond,
	} {
		if got := reviewFacadeOperationDeadline(operation, []string{"--anything"}); got != want {
			t.Errorf("reviewFacadeOperationDeadline(%q) = %s, want %s", operation, got, want)
		}
	}
	// The recovery hook and the start seams default to inert or real behavior.
	reviewRecoverBeforePersist()
	if reviewFacadeBuildStartSnapshot == nil || renderReviewStartFrozenCandidateContext == nil || reviewFacadeCommandRunner == nil {
		t.Fatal("a facade seam variable is nil")
	}
}

func TestContractR1PayloadHashLiterals(t *testing.T) {
	for payload, want := range map[string]string{
		"":    "sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855",
		"abc": "sha256:ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad",
	} {
		if got := facadePayloadHash([]byte(payload)); got != want {
			t.Errorf("facadePayloadHash(%q) = %s, want %s", payload, got, want)
		}
	}
	if got := facadePayloadHash(nil); got != contractR1SHA("") {
		t.Errorf("facadePayloadHash(nil) = %s", got)
	}
	// The default policy hash is what an authority started without --policy freezes.
	if got, want := facadePayloadHash([]byte(facadeReviewPolicy)), "sha256:e85907233ae3148e4c1a2cf0d67c15981b6d371d624fc610a1a03d6a06cac718"; got != want {
		t.Errorf("default policy hash = %s, want %s", got, want)
	}
	// facadeValueHash pre-image: "lsh.facade-" + domain + "/v1" + NUL + compact JSON.
	check := facadeValidationCheck{Passed: true, Evidence: []string{"e"}}
	if got, want := facadeValueHash("original-criteria", check), "sha256:5012855412fbe864ae120a06097bdafe0eeb74f57f7aa421d2d1daa449476117"; got != want {
		t.Errorf("facadeValueHash(original-criteria) = %s, want %s", got, want)
	}
	if got := facadeValueHash("original-criteria", check); got != contractR1SHA("lsh.facade-original-criteria/v1\x00"+`{"passed":true,"evidence":["e"]}`) {
		t.Errorf("facadeValueHash pre-image differs: %s", got)
	}
	if got, want := facadeValueHash("correction-regression", facadeValidationCheck{}), "sha256:17e389517f541f301645519e289e996a1100cd656995aba085244b257008ab41"; got != want {
		t.Errorf("facadeValueHash(correction-regression, zero) = %s, want %s", got, want)
	}
	// A value JSON cannot encode hashes the prefix alone (the marshal error is dropped).
	if got, want := facadeValueHash("x", make(chan int)), "sha256:886c2431b4ff973a77fc93ccf1fe5aa055ee1b17fe5f57819f6263e131a2f74e"; got != want {
		t.Errorf("facadeValueHash(unencodable) = %s, want %s", got, want)
	}
	if got := facadeValueHash("x", make(chan int)); got != contractR1SHA("lsh.facade-x/v1\x00") {
		t.Errorf("facadeValueHash(unencodable) pre-image differs: %s", got)
	}
	trace := reviewTraceOutcomeResult("abc", &reviewtransaction.CompactTraceOutcome{Persisted: true, Revision: "rev-1", Operation: "review/start"})
	if trace == nil || trace.RequestedPath != "sha256:ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad" {
		t.Fatalf("trace requested path = %+v", trace)
	}
}

func TestContractR1HelpSurfaces(t *testing.T) {
	ctx := context.Background()
	for _, testCase := range []struct {
		name string
		run  func(io.Writer) error
		want string
	}{
		{"status", func(out io.Writer) error { return runReviewStatus(ctx, []string{"--help"}, out) }, contractR1StatusUsage},
		{"start", func(out io.Writer) error { return runReviewFacadeStart(ctx, []string{"--help"}, out) }, contractR1StartUsage},
		{"recover", func(out io.Writer) error { return RunReviewRecover([]string{"-h"}, out) }, contractR1RecoverUsage},
		{"invalidate", func(out io.Writer) error { return RunReviewInvalidate([]string{"--help"}, out) }, contractR1InvalidateUsage},
		{"validate", func(out io.Writer) error { return runReviewFacadeValidateNonDeciding(ctx, []string{"--help"}, out) }, contractR1ValidateUsage},
	} {
		var out bytes.Buffer
		if err := testCase.run(&out); err != nil {
			t.Errorf("%s --help error = %v", testCase.name, err)
		}
		if out.String() != testCase.want {
			t.Errorf("%s usage =\n%s\nwant\n%s", testCase.name, out.String(), testCase.want)
		}
	}
	for _, args := range [][]string{nil, {}, {"help"}, {"-h"}, {"--help"}, {"help", "status"}} {
		var out bytes.Buffer
		if err := RunReview(args, &out); err != nil {
			t.Errorf("RunReview(%q) error = %v", args, err)
		}
		if out.String() != contractR1RootUsage {
			t.Errorf("RunReview(%q) usage = %q", args, out.String())
		}
	}
}

func TestContractR1DispatchRefusals(t *testing.T) {
	var out bytes.Buffer
	err := runReviewCommand([]string{"bogus"}, &out)
	contractR1Refusal(t, "runReviewCommand bogus", err, `unknown review command "bogus"`, "")
	// runReviewCommandContext falls back to runReviewCommand for every other verb.
	err = runReviewCommandContext(context.Background(), []string{"mode"}, &out)
	contractR1Refusal(t, "runReviewCommandContext mode", err, `unknown review command "mode"`, "")
	if out.Len() != 0 {
		t.Errorf("unknown verbs wrote %q", out.String())
	}
	// The plain route returns the native error untouched (no envelope, no clause).
	out.Reset()
	err = RunReview([]string{"bogus", "--x"}, &out)
	contractR1Refusal(t, "RunReview bogus", err, `unknown review command "bogus"`, "")
	if out.Len() != 0 {
		t.Errorf("plain unknown verb wrote %q", out.String())
	}
	out.Reset()
	err = RunReview([]string{"validate", "--cwd", t.TempDir(), "--gate", "pre-commit", "extra"}, &out)
	contractR1Refusal(t, "RunReview validate extra", err, `unexpected review validate argument "extra"`, reviewIntegrationInvalidRequestCode)
	if out.Len() != 0 {
		t.Errorf("plain validate refusal wrote %q", out.String())
	}
	out.Reset()
	err = RunReview([]string{"invalidate", "extra"}, &out)
	contractR1Refusal(t, "RunReview invalidate extra", err, `unexpected review invalidate argument "extra"`, "")
	out.Reset()
	err = RunReview([]string{"recover", "extra"}, &out)
	contractR1Refusal(t, "RunReview recover extra", err, `unexpected review recover argument "extra"`, "")

	// Collect-capture verbs always answer a refusal with one failure envelope
	// on stdout (the flag package's usage prose is buffered and dropped) and
	// keep the native text on the operator error.
	out.Reset()
	err = RunReview([]string{"capture-result", "--bogus"}, &out)
	var typed *ReviewIntegrationFailureError
	if !errors.As(err, &typed) {
		t.Fatalf("capture-result refusal = %T %v, want *ReviewIntegrationFailureError", err, err)
	}
	if got, want := err.Error(), "flag provided but not defined: -bogus ["+reviewIntegrationInvalidRequestCode+"]"; got != want {
		t.Errorf("capture-result refusal text = %q, want %q", got, want)
	}
	if contractR1Code(err) != reviewIntegrationInvalidRequestCode {
		t.Errorf("capture-result refusal does not unwrap to the native preflight error: %v", err)
	}
	failure := contractR1DecodeFailure(t, out.Bytes())
	if failure.Operation != "review.capture-result" || failure.Code != reviewIntegrationInvalidRequestCode || failure.MutationOutcome != ReviewMutationNotStarted || failure.Phase != "preflight" {
		t.Errorf("capture-result envelope = %+v", failure)
	}
	if !strings.HasPrefix(out.String(), "{\n") || strings.Count(out.String(), "\n{") != 0 {
		t.Errorf("capture-result stdout is not exactly one document: %q", out.String())
	}

	// A dead stdout keeps the refusal primary and joins the write error.
	err = RunReview([]string{"capture-refuter", "--bogus"}, contractR1FailingWriter{})
	if !errors.As(err, &typed) || !strings.Contains(err.Error(), "flag provided but not defined: -bogus [invalid_request]") || !strings.Contains(err.Error(), "contract r1 closed writer") {
		t.Errorf("dead stdout capture refusal = %v", err)
	}
}

type contractR1FailingWriter struct{}

func (contractR1FailingWriter) Write([]byte) (int, error) {
	return 0, errors.New("contract r1 closed writer")
}

func TestContractR1NegotiatedRunnerGoroutine(t *testing.T) {
	originalRunner, originalTimeout := reviewFacadeCommandRunner, reviewFacadeOperationTimeout
	t.Cleanup(func() { reviewFacadeCommandRunner, reviewFacadeOperationTimeout = originalRunner, originalTimeout })
	statusArgs := []string{"status", "--contract", ReviewIntegrationContractV2, "--cwd", t.TempDir()}

	// Success: the runner's bytes reach stdout only after it returned.
	reviewFacadeOperationTimeout = 5 * time.Second
	var seenArgs []string
	reviewFacadeCommandRunner = func(ctx context.Context, args []string, out io.Writer) error {
		seenArgs = args
		if _, ok := ctx.Deadline(); !ok {
			t.Error("negotiated runner context has no deadline")
		}
		_, _ = io.WriteString(out, "payload")
		return nil
	}
	var out bytes.Buffer
	if err := RunReview(statusArgs, &out); err != nil || out.String() != "payload" {
		t.Fatalf("negotiated success = %v %q", err, out.String())
	}
	if !reflect.DeepEqual(seenArgs, statusArgs) {
		t.Errorf("runner args = %q, want the whole argument list %q", seenArgs, statusArgs)
	}

	// A runner that has not returned when the deadline passes is abandoned for
	// a non-joining operation; its later output never reaches stdout.
	reviewFacadeOperationTimeout = 20 * time.Millisecond
	release := make(chan struct{})
	finished := make(chan struct{})
	reviewFacadeCommandRunner = func(ctx context.Context, _ []string, out io.Writer) error {
		<-release
		_, _ = io.WriteString(out, "late")
		close(finished)
		return nil
	}
	out.Reset()
	err := RunReview(statusArgs, &out)
	select {
	case <-finished:
		t.Fatal("RunReview waited for a non-joining runner")
	default:
	}
	close(release)
	<-finished
	var typed *ReviewIntegrationFailureError
	if !errors.As(err, &typed) || typed.Failure.Code != "operation_timeout" || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("abandoned runner error = %T %v", err, err)
	}
	failure := contractR1DecodeFailure(t, out.Bytes())
	if failure.Code != "operation_timeout" || failure.Operation != "review.status" || failure.MutationOutcome != ReviewMutationNotStarted || !failure.RetrySafe || failure.NextAction != "retry" {
		t.Errorf("status timeout envelope = %+v", failure)
	}
	if strings.Contains(out.String(), "late") {
		t.Errorf("abandoned runner output leaked: %q", out.String())
	}

	// A runner that returns nil after the deadline is still a timeout.
	reviewFacadeCommandRunner = func(ctx context.Context, _ []string, out io.Writer) error {
		<-ctx.Done()
		_, _ = io.WriteString(out, "ignored")
		return nil
	}
	out.Reset()
	err = RunReview(statusArgs, &out)
	if !errors.As(err, &typed) || typed.Failure.Code != "operation_timeout" || strings.Contains(out.String(), "ignored") {
		t.Errorf("nil-after-deadline = %v %q", err, out.String())
	}

	// A mutating repair joins its runner after the deadline and classifies the
	// runner's own error.
	var joined atomic.Bool
	reviewFacadeCommandRunner = func(ctx context.Context, _ []string, _ io.Writer) error {
		<-ctx.Done()
		time.Sleep(30 * time.Millisecond)
		joined.Store(true)
		return fmt.Errorf("contract r1 late runner: %w", ctx.Err())
	}
	out.Reset()
	err = RunReview([]string{"repair", "--contract", ReviewIntegrationContractV2, "--cwd", t.TempDir(), "--lineage", "contract-r1"}, &out)
	if !joined.Load() {
		t.Fatal("mutating repair did not join its runner")
	}
	if !errors.As(err, &typed) || !strings.Contains(typed.Failure.Cause, "contract r1 late runner") {
		t.Fatalf("joined repair error = %v", err)
	}
	failure = contractR1DecodeFailure(t, out.Bytes())
	if failure.Code != "operation_timeout" || failure.MutationOutcome != ReviewMutationUnknown || failure.NextAction != "review.status" || failure.LineageID != "contract-r1" {
		t.Errorf("joined repair envelope = %+v", failure)
	}

	// A read-only repair (--preflight) does not join.
	reviewFacadeCommandRunner = func(ctx context.Context, _ []string, _ io.Writer) error {
		<-ctx.Done()
		time.Sleep(200 * time.Millisecond)
		return errors.New("never observed")
	}
	out.Reset()
	started := time.Now()
	err = RunReview([]string{"repair", "--contract", ReviewIntegrationContractV2, "--cwd", t.TempDir(), "--preflight"}, &out)
	if elapsed := time.Since(started); elapsed > 150*time.Millisecond {
		t.Errorf("read-only repair waited %s for its runner", elapsed)
	}
	if !errors.As(err, &typed) || strings.Contains(typed.Failure.Cause, "never observed") {
		t.Errorf("read-only repair error = %v", err)
	}
}

func TestContractR1ReceiptDiscoveryErrorText(t *testing.T) {
	for _, testCase := range []struct {
		err  ReviewReceiptDiscoveryError
		want string
	}{
		{ReviewReceiptDiscoveryError{}, "review receipt discovery failed"},
		{ReviewReceiptDiscoveryError{Kind: "other"}, "review receipt discovery failed"},
		{ReviewReceiptDiscoveryError{Kind: ReviewReceiptMissing}, "no terminal review receipt exists for gate validation"},
		{ReviewReceiptDiscoveryError{Kind: ReviewReceiptUnrelated}, "no approved review receipt covers this candidate; review it with lsh review start"},
		{ReviewReceiptDiscoveryError{Kind: ReviewReceiptScopeChanged}, "terminal review receipts do not exactly match the live gate target"},
		{ReviewReceiptDiscoveryError{Kind: ReviewReceiptAmbiguous, DeterministicallyStaleOnly: true}, "no terminal review receipt governs this candidate"},
		{ReviewReceiptDiscoveryError{Kind: ReviewReceiptAmbiguous, DeterministicallyStaleOnly: true, Candidates: []string{"a", "b"}}, "no terminal review receipt governs this candidate; review it directly with lsh review start, or optionally recover a prior lineage instead: a, b"},
		{ReviewReceiptDiscoveryError{Kind: ReviewReceiptAmbiguous}, "multiple terminal review receipts require explicit target selection"},
		{ReviewReceiptDiscoveryError{Kind: ReviewReceiptAmbiguous, Candidates: []string{"a", "b"}}, "multiple terminal review receipts require explicit target selection; select one with lsh review validate --lineage <id>, from: a, b"},
		{ReviewReceiptDiscoveryError{Kind: ReviewAuthorityCorrupted}, "complete review authority inventory is unavailable or corrupted"},
		{ReviewReceiptDiscoveryError{Kind: ReviewReceiptTargetUnresolvable}, "review gate target could not be resolved"},
		{ReviewReceiptDiscoveryError{Kind: ReviewGateRemoteFetchRequired}, "advertised publication base commit is not available locally"},
		{ReviewReceiptDiscoveryError{Kind: ReviewAuthorityInventoryBusy}, "review authority store is busy"},
		{ReviewReceiptDiscoveryError{Kind: ReviewAuthorityLockUnverifiable}, "review authority store lock records a holder this host cannot verify"},
		{ReviewReceiptDiscoveryError{Kind: ReviewReceiptMissing, Detail: "why"}, "no terminal review receipt exists for gate validation: why"},
		{ReviewReceiptDiscoveryError{Kind: ReviewReceiptAmbiguous, Candidates: []string{"a"}, Detail: "d"}, "multiple terminal review receipts require explicit target selection; select one with lsh review validate --lineage <id>, from: a: d"},
	} {
		err := testCase.err
		if got := err.Error(); got != testCase.want {
			t.Errorf("%+v Error() = %q, want %q", testCase.err, got, testCase.want)
		}
	}
}

func TestContractR1StartContextErrors(t *testing.T) {
	boom := errors.New("boom")
	contractR1Refusal(t, "unselected", &reviewStartContextError{LineageID: "lin", Cause: boom},
		`render frozen context before START authority creation for "lin": boom`, "")
	contractR1Refusal(t, "selected", &reviewStartContextError{AuthoritySelected: true, LineageID: "lin", StoreRevision: "rev-9", Cause: boom},
		`render frozen context for selected durable START authority "lin" at revision rev-9: boom`, "")
	if !errors.Is(&reviewStartContextError{Cause: boom}, boom) {
		t.Error("reviewStartContextError does not unwrap its cause")
	}
	limited := &reviewtransaction.GitOutputLimitError{Args: []string{"diff"}, Limit: 100}
	measured := &reviewtransaction.GitOutputLimitError{Args: []string{"diff"}, Limit: 100, Actual: 250}
	if got, want := reviewStartContextBoundRemedy(limited), "It exceeds the 100-byte reviewer-context bound; review this change as smaller candidates that each render under it."; got != want {
		t.Errorf("remedy without actual = %q, want %q", got, want)
	}
	if got, want := reviewStartContextBoundRemedy(fmt.Errorf("wrapped: %w", measured)), "It renders 250 bytes against a 100-byte reviewer-context bound; review this change as smaller candidates that each render under it."; got != want {
		t.Errorf("remedy with actual = %q, want %q", got, want)
	}
	if got := reviewStartContextBoundRemedy(boom); got != "" {
		t.Errorf("remedy for an unrelated cause = %q", got)
	}
	if got := reviewStartContextBoundRemedy(nil); got != "" {
		t.Errorf("remedy for nil = %q", got)
	}
	withRemedy := &reviewStartContextError{LineageID: "lin", Cause: measured}
	if got, want := withRemedy.Error(), fmt.Sprintf("render frozen context before START authority creation for %q: %v. %s", "lin", measured, reviewStartContextBoundRemedy(measured)); got != want {
		t.Errorf("error with remedy = %q, want %q", got, want)
	}
	if got := reviewStartContextFailureMessage("Head.", ""); got != "Head." {
		t.Errorf("failure message without remedy = %q", got)
	}
	if got := reviewStartContextFailureMessage("Head.", "Fix it."); got != "Head. Fix it." {
		t.Errorf("failure message with remedy = %q", got)
	}
	contractR1Refusal(t, "absent named", reviewCompactFacadeLineageAbsent("  lin-1  "),
		`no compact facade review lineage "lin-1" was found; run lsh review start --lineage lin-1 to begin a fresh compact review`, "")
	contractR1Refusal(t, "absent unnamed", reviewCompactFacadeLineageAbsent(" "),
		"no discoverable compact facade review lineage found; run lsh review start to begin one", "")
	var absent *reviewCompactFacadeLineageAbsentError
	if !errors.As(reviewCompactFacadeLineageAbsent("x"), &absent) || absent.LineageID != "x" {
		t.Errorf("absent error type = %#v", absent)
	}
}

func TestContractR1StartResultShapes(t *testing.T) {
	if reviewTraceOutcomeResult("p", nil) != nil {
		t.Error("trace outcome without a commit outcome is not nil")
	}
	outcome := &reviewtransaction.CompactTraceOutcome{Persisted: false, ErrorClass: "open_failed", Revision: "rev-2", Operation: "review/start"}
	trace := reviewTraceOutcomeResult("/private/trace.jsonl", outcome)
	want := &ReviewTraceOutcome{RequestedPath: contractR1SHA("/private/trace.jsonl"), Persisted: false, ErrorClass: "open_failed",
		CommittedRevision: "rev-2", EventIdentity: outcome.Identity(), Retry: reviewTraceRetryGuidance}
	if !reflect.DeepEqual(trace, want) {
		t.Errorf("unpersisted trace = %+v, want %+v", trace, want)
	}
	payload, _ := json.Marshal(trace)
	if got := contractR1Keys(t, payload); !reflect.DeepEqual(got, []string{"requested_path", "persisted", "error_class", "committed_revision", "event_identity", "retry"}) {
		t.Errorf("trace keys = %q", got)
	}
	persisted := reviewTraceOutcomeResult("", &reviewtransaction.CompactTraceOutcome{Persisted: true, Revision: "r"})
	if persisted.Retry != "" || persisted.RequestedPath != contractR1SHA("") || !persisted.Persisted {
		t.Errorf("persisted trace = %+v", persisted)
	}

	bindings := facadeLensBindings([]string{reviewtransaction.LensReliability, reviewtransaction.LensResilience})
	if len(bindings) != 2 || bindings[0].Lens != reviewtransaction.LensReliability || bindings[0].Order != 0 || bindings[1].Order != 1 ||
		bindings[1].FindingIDPrefix != reviewtransaction.FindingIDPrefixForLens(reviewtransaction.LensResilience) {
		t.Errorf("lens bindings = %+v", bindings)
	}
	if got := facadeLensBindings(nil); got == nil || len(got) != 0 {
		t.Errorf("lens bindings for none = %#v, want an empty non-nil slice", got)
	}
	payload, _ = json.Marshal(bindings[0])
	if got := contractR1Keys(t, payload); !reflect.DeepEqual(got, []string{"lens", "order", "finding_id_prefix"}) {
		t.Errorf("lens binding keys = %q", got)
	}
	if facadeProjection("") != reviewtransaction.ProjectionWorkspace || facadeProjection(reviewtransaction.ProjectionStaged) != reviewtransaction.ProjectionStaged || facadeProjection("odd") != "odd" {
		t.Error("facadeProjection defaulting differs")
	}

	authority := reviewtransaction.CompactState{
		LineageID: "lin", State: reviewtransaction.StateReviewing, RiskLevel: reviewtransaction.RiskLevel("medium"),
		SelectedLenses: []string{reviewtransaction.LensRisk}, OriginalChangedLines: 40,
		InitialSnapshot: reviewtransaction.Snapshot{Identity: "sha256:t", Paths: []string{"a", "b"}, Kind: reviewtransaction.TargetCurrentChanges, BaseTree: "base", CandidateTree: "cand"},
	}
	budget, _ := reviewtransaction.CorrectionBudget(40)
	result := reviewFacadeStartResultFor("created", true, authority)
	if result.Operation != "review/start" || result.Action != "created" || !result.LensesRequired || result.LineageID != "lin" ||
		result.Projection != reviewtransaction.ProjectionWorkspace || result.ChangedFiles != 2 || result.ChangedLines != 40 ||
		result.CorrectionBudget != budget || result.TargetIdentity != "sha256:t" || result.TargetMode != "" || result.BaseTree != "" || result.CandidateTree != "" ||
		!reflect.DeepEqual(result.SelectedLenses, []string{reviewtransaction.LensRisk}) || len(result.LensBindings) != 1 {
		t.Errorf("start result = %+v", result)
	}
	payload, _ = json.Marshal(result)
	if got := contractR1Keys(t, payload); !reflect.DeepEqual(got, []string{"operation", "action", "lenses_required", "lineage_id", "state", "risk_level", "selected_lenses", "lens_bindings", "projection", "target_identity", "changed_files", "changed_lines", "correction_budget"}) {
		t.Errorf("start result keys = %q", got)
	}
	authority.InitialSnapshot.Kind = reviewtransaction.TargetBaseWorkspaceOverlay
	overlay := reviewFacadeStartResultFor("closed", false, authority)
	if overlay.TargetMode != reviewtransaction.TargetBaseWorkspaceOverlay || overlay.BaseTree != "base" || overlay.CandidateTree != "cand" {
		t.Errorf("overlay start result = %+v", overlay)
	}
	payload, _ = json.Marshal(overlay)
	if got := contractR1Keys(t, payload); !reflect.DeepEqual(got, []string{"operation", "action", "lenses_required", "lineage_id", "state", "risk_level", "selected_lenses", "lens_bindings", "projection", "target_mode", "target_identity", "base_tree", "candidate_tree", "changed_files", "changed_lines", "correction_budget"}) {
		t.Errorf("overlay start result keys = %q", got)
	}

	declined := reviewFacadeStartDeclinedResult(reviewtransaction.Snapshot{Identity: "sha256:d", Paths: []string{"x"}}, reviewtransaction.RiskAssessment{Level: reviewtransaction.RiskLevel("high"), ChangedLines: 9})
	if declined.Operation != "review/start" || declined.Action != "declined" || declined.Consent != ReviewStartConsentDeclinedThisCandidate ||
		declined.LineageID != "" || declined.State != "" || declined.SelectedLenses == nil || len(declined.SelectedLenses) != 0 || declined.LensBindings == nil ||
		declined.Projection != reviewtransaction.ProjectionWorkspace || declined.ChangedFiles != 1 || declined.ChangedLines != 9 || declined.CorrectionBudget != 0 ||
		declined.RiskLevel != "high" || declined.TargetIdentity != "sha256:d" {
		t.Errorf("declined result = %+v", declined)
	}
	payload, _ = json.Marshal(declined)
	wantKeys := []string{"operation", "action", "lenses_required", "lineage_id", "state", "risk_level", "selected_lenses", "lens_bindings", "projection", "target_identity", "changed_files", "changed_lines", "correction_budget"}
	if len(declined.RiskEvidence) > 0 {
		wantKeys = append(wantKeys, "risk_evidence")
	}
	wantKeys = append(wantKeys, "consent")
	if got := contractR1Keys(t, payload); !reflect.DeepEqual(got, wantKeys) {
		t.Errorf("declined keys = %q, want %q", got, wantKeys)
	}
	full := ReviewFacadeStartResult{RiskEvidence: []string{"e"}, Hint: "h", Consent: "c", Acknowledgement: &ReviewTransitionExecution{}, Trace: &ReviewTraceOutcome{}, TargetMode: "m", TargetIdentity: "i", BaseTree: "b", CandidateTree: "c"}
	payload, _ = json.Marshal(full)
	if got := contractR1Keys(t, payload); !reflect.DeepEqual(got, []string{"operation", "action", "lenses_required", "lineage_id", "state", "risk_level", "selected_lenses", "lens_bindings", "projection", "target_mode", "target_identity", "base_tree", "candidate_tree", "changed_files", "changed_lines", "correction_budget", "risk_evidence", "hint", "consent", "acknowledgement", "trace"}) {
		t.Errorf("full start result keys = %q", got)
	}
	for _, value := range []any{ReviewInvalidateResult{}, ReviewRecoverResult{}} {
		payload, _ = json.Marshal(value)
		got := contractR1Keys(t, payload)
		switch value.(type) {
		case ReviewInvalidateResult:
			if !reflect.DeepEqual(got, []string{"operation", "lineage_id", "state", "store_revision"}) {
				t.Errorf("invalidate result keys = %q", got)
			}
		case ReviewRecoverResult:
			if !reflect.DeepEqual(got, []string{"operation", "lineage_id", "state", "store_revision", "projection", "target_identity", "recovery"}) {
				t.Errorf("recover result keys = %q", got)
			}
		}
	}
}

func TestContractR1NegotiatedStartCommand(t *testing.T) {
	v2 := ReviewIntegrationContractV2
	current := reviewtransaction.Snapshot{Identity: "sha256:c", Kind: reviewtransaction.TargetCurrentChanges}
	if got, want := reviewNegotiatedStartCommand(current, "  "), "lsh review start --contract "+v2+" --target sha256:c --target-evidence "+formatReviewTargetEvidence(current)+" --projection workspace --consent relay"; got != want {
		t.Errorf("current-changes command = %q, want %q", got, want)
	}
	diff := reviewtransaction.Snapshot{Identity: "sha256:d", Kind: reviewtransaction.TargetBaseDiff, BaseTree: "tree-1", Projection: reviewtransaction.ProjectionStaged}
	if got, want := reviewNegotiatedStartCommand(diff, " runtime-x "), "lsh review start --contract "+v2+" --agent runtime-x --target sha256:d --target-evidence "+formatReviewTargetEvidence(diff)+" --projection staged --base-ref tree-1 --committed-only --consent relay"; got != want {
		t.Errorf("base-diff command = %q, want %q", got, want)
	}
	overlay := reviewtransaction.Snapshot{Identity: "sha256:o", Kind: reviewtransaction.TargetBaseWorkspaceOverlay, BaseTree: "tree-2"}
	if got, want := reviewNegotiatedStartCommand(overlay, "r"), "lsh review start --contract "+v2+" --agent r --target sha256:o --target-evidence "+formatReviewTargetEvidence(overlay)+" --projection workspace --base-ref tree-2 --workspace-overlay --consent relay"; got != want {
		t.Errorf("overlay command = %q, want %q", got, want)
	}
}

func TestContractR1StartBindingRefusals(t *testing.T) {
	v2 := ReviewIntegrationContractV2
	target := "sha256:" + strings.Repeat("a", 64)
	ctx := context.Background()
	cwd := t.TempDir()
	run := func(args ...string) error {
		var out bytes.Buffer
		return runReviewFacadeStart(ctx, append([]string{"--cwd", cwd}, args...), &out)
	}
	invalid := reviewIntegrationInvalidRequestCode
	for _, testCase := range []struct {
		args []string
		text string
		code string
	}{
		{[]string{"extra"}, `unexpected review start argument "extra"`, invalid},
		{[]string{"--request-context", "a", "--request-context", "b"}, "review start repeats --request-context", invalid},
		{[]string{"--escalate-item", "1", "--escalate-item", "2"}, "review start repeats --escalate-item", invalid},
		{[]string{"--escalate-reason", "a", "--escalate-reason", "b"}, "review start repeats --escalate-reason", invalid},
		{[]string{"--lenses", "risk", "--lenses", "risk"}, "review start repeats --lenses", invalid},
		{[]string{"--lenses-reason", "a", "--lenses-reason", "b"}, "review start repeats --lenses-reason", invalid},
		{[]string{"--consent", "maybe"}, reviewStartConsentValueReason, invalid},
		{[]string{"--target", target}, reviewStartTargetRequiresContractReason, invalid},
		{[]string{"--consent", "relay"}, reviewStartConsentRequiresContractReason, invalid},
		{[]string{"--locale", "en"}, "review start --locale requires a negotiated --contract", invalid},
		{[]string{"--agent", "claude-code"}, "review start --agent requires a negotiated --contract", invalid},
		{[]string{"--contract", v2, "--agent", "a", "--agent", "b"}, "negotiated START requires exactly one generated runtime identity", reviewImmutableTransportUnsupportedCode},
		{[]string{"--contract", v2}, "negotiated review start requires exactly one --contract, --target, and --projection", invalid},
		{[]string{"--contract", v2, "--contract", v2}, "review start repeats --contract", invalid},
		{[]string{"--contract", v2, "--target", "x", "--projection", "workspace"}, "negotiated review start requires an exact sha256 --target", invalid},
		{[]string{"--contract", v2, "--target", target, "--projection", "bogus"}, "negotiated review start requires an exact supported --projection", invalid},
		{[]string{"--contract", v2, "--target", target, "--projection", "workspace", "--lineage", "Bad"}, "negotiated review start lineage is not canonical", invalid},
		{[]string{"--contract", v2, "--target", target, "--projection", "workspace", "--base-ref", "main"}, "negotiated base-diff START requires exactly --base-ref and --committed-only", invalid},
		{[]string{"--contract", v2, "--target", target, "--projection", "workspace", "--workspace-overlay"}, "negotiated workspace-overlay START requires exactly --base-ref and --workspace-overlay", invalid},
		{[]string{"--contract", v2, "--target", target, "--projection", "workspace", "--committed-only"}, "negotiated current-changes START contains a partial base selector", invalid},
		{[]string{"--contract", v2, "--projection", "workspace", "--target-evidence", "v1:x"}, "review start --target-evidence requires --target", invalid},
	} {
		contractR1Refusal(t, strings.Join(testCase.args, " "), run(testCase.args...), testCase.text, testCase.code)
	}
	err := run("--agent", "contract-r1-unknown-runtime")
	if contractR1Code(err) != reviewTransportCapabilityUnsupportedCode || !strings.HasPrefix(contractR1ErrorText(err), `unrecognised review runtime capability claim for "contract-r1-unknown-runtime": `) {
		t.Errorf("unknown runtime START = %q (%s)", contractR1ErrorText(err), contractR1Code(err))
	}

	// --target-evidence is never counted, so its two count-based refusals
	// cannot fire: the plain route ignores the flag and a repeated negotiated
	// value is parsed as its last occurrence.
	if err := validateReviewStartBinding([]string{"--target-evidence", "v1:x"}, false, "", "workspace", "", "", false, false, "", "", "v1:x"); err != nil {
		t.Errorf("plain --target-evidence = %v, want accepted", err)
	}
	repeated := []string{"--contract", v2, "--target", target, "--projection", "workspace", "--target-evidence", "v1:x", "--target-evidence", "v1:y"}
	if err := validateReviewStartBinding(repeated, true, target, "workspace", "", "", false, false, "", "", "v1:y"); err == nil || strings.Contains(err.Error(), "repeats") {
		t.Errorf("repeated negotiated --target-evidence = %v, want the token parse refusal", err)
	} else if _, parseErr := parseReviewTargetEvidenceToken("v1:y"); parseErr == nil || err.Error() != parseErr.Error() {
		t.Errorf("repeated negotiated --target-evidence = %v, want %v", err, parseErr)
	}

	counts := reviewStartBindingFlagCounts([]string{"--contract=v", "-target", "t", "--committed-only", "--bogus", "--lineage", "l", "--cwd", "c", "--lenses", "x", "positional", "--target", "late"})
	if !reflect.DeepEqual(counts, map[string]int{"contract": 1, "target": 1, "committed-only": 1, "lineage": 1, "lenses": 1}) {
		t.Errorf("start binding counts = %v", counts)
	}
	if got := reviewStartBindingFlagCounts([]string{"--target-evidence", "x", "--trace", "t", "--policy", "p"}); len(got) != 0 {
		t.Errorf("uncounted start flags = %v", got)
	}

	for _, testCase := range []struct {
		args      []string
		operation string
		want      string
	}{
		{[]string{"--base-ref", "a", "--base-ref=b"}, "review.validate", "review validate repeats --base-ref"},
		{[]string{"--base-ref", "a", "--", "--base-ref", "b"}, "review.validate", "<nil>"},
		{[]string{"--lineage", "--base-ref", "--base-ref", "b"}, "review.validate", "<nil>"},
		{[]string{"--committed-only", "--committed-only"}, "review.recover", "review recover repeats --committed-only"},
		{[]string{"--projection=workspace", "--projection", "staged"}, "review.recover", "review recover repeats --projection"},
		{[]string{"--workspace-overlay", "-workspace-overlay"}, "review.recover", "review recover repeats --workspace-overlay"},
		{[]string{"--release-scope", "--release-scope"}, "review.recover", "<nil>"},
		{[]string{"--committed-only", "--committed-only"}, "review.validate", "<nil>"},
	} {
		if got := contractR1ErrorText(validateReviewTransitionSelectorFlagCounts(testCase.args, testCase.operation)); got != testCase.want {
			t.Errorf("selector counts %q %s = %q, want %q", testCase.args, testCase.operation, got, testCase.want)
		}
	}
}

func TestContractR1ConsentFollowUpBase(t *testing.T) {
	v2 := ReviewIntegrationContractV2
	scope := reviewIntendedUntrackedScope{Intended: []string{"new file.txt"}, Declared: true}
	suffix := ""
	for _, argument := range reviewStartIntendedUntrackedArguments(scope) {
		suffix += " " + reviewTransitionShellWord("--"+argument.Name+"="+argument.Value)
	}
	got := reviewConsentFollowUpBase("/tmp/a b", "sha256:t", "v1:e", reviewtransaction.ProjectionStaged, "lin", "main", "/p/pol icy", "risk", "/t/tr", true, true, v2, "claude-code", "es", scope)
	want := "lsh review start --contract " + v2 + " --cwd " + reviewTransitionShellWord("/tmp/a b") + " --target sha256:t --target-evidence v1:e --projection staged --agent claude-code --lineage lin --base-ref main --committed-only --workspace-overlay --policy " +
		reviewTransitionShellWord("/p/pol icy") + " --focus risk --trace /t/tr --locale es" + suffix
	if got != want {
		t.Errorf("full follow-up = %q, want %q", got, want)
	}
	minimal := reviewConsentFollowUpBase(".", "sha256:t", "", reviewtransaction.ProjectionWorkspace, "", "", "", "reliability", "", false, false, v2, "", "", reviewIntendedUntrackedScope{})
	minimalSuffix := ""
	for _, argument := range reviewStartIntendedUntrackedArguments(reviewIntendedUntrackedScope{}) {
		minimalSuffix += " " + reviewTransitionShellWord("--"+argument.Name+"="+argument.Value)
	}
	if want := "lsh review start --contract " + v2 + " --cwd . --target sha256:t --projection workspace" + minimalSuffix; minimal != want {
		t.Errorf("minimal follow-up = %q, want %q", minimal, want)
	}
}

func TestContractR1ValidateGate(t *testing.T) {
	ctx := context.Background()
	run := func(args ...string) (string, error) {
		var out bytes.Buffer
		err := runReviewFacadeValidateNonDeciding(ctx, args, &out)
		return out.String(), err
	}
	gates := "post-apply, pre-commit, pre-push, pre-pr, release"
	cwd := t.TempDir()
	for _, testCase := range []struct {
		args []string
		text string
		code string
	}{
		{[]string{"--cwd", cwd}, "review validate requires --gate: one of " + gates, reviewIntegrationInvalidRequestCode},
		{[]string{"--cwd", cwd, "--gate", "  "}, "review validate requires --gate: one of " + gates, reviewIntegrationInvalidRequestCode},
		{[]string{"--cwd", cwd, "--gate", "Pre-Commit"}, "review validate requires --gate: one of " + gates, reviewIntegrationInvalidRequestCode},
		{[]string{"--cwd", cwd, "--gate", "pre-commit", "extra"}, `unexpected review validate argument "extra"`, reviewIntegrationInvalidRequestCode},
		{[]string{"--base-ref", "a", "--base-ref", "b", "--gate", "pre-pr"}, "review validate repeats --base-ref", ""},
	} {
		_, err := run(testCase.args...)
		contractR1Refusal(t, strings.Join(testCase.args, " "), err, testCase.text, testCase.code)
	}

	disabled := "{\n  \"schema\": \"lsh.review-gate-result/v1\",\n  \"result\": \"invalidated\",\n  \"allowed\": false,\n  \"action\": \"repository-policy\",\n  \"reason\": \"" + reviewDisabledUnmanagedReason + "\",\n  \"context\": {\n    \"gate\": \"pre-push\"\n  },\n  \"delivery\": \"disabled/unmanaged\"\n}\n"
	var out bytes.Buffer
	if err := emitDisabledUnmanagedDelivery(&out, reviewtransaction.GatePrePush, false); err != nil || out.String() != disabled {
		t.Errorf("disabled delivery = %v\n%s", err, out.String())
	}
	enabled := strings.Replace(strings.Replace(disabled, reviewDisabledUnmanagedReason, reviewEnabledUnmanagedReason, 1), "disabled/unmanaged", "unmanaged", 1)
	out.Reset()
	if err := emitEnabledUnmanagedDelivery(&out, reviewtransaction.GatePrePush, false); err != nil || out.String() != enabled {
		t.Errorf("enabled delivery = %v\n%s", err, out.String())
	}
	out.Reset()
	if err := emitEnabledUnmanagedDelivery(&out, reviewtransaction.GatePrePush, true); err != nil {
		t.Fatal(err)
	}
	var envelope ReviewIntegrationOperationResult
	if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
		t.Fatal(err)
	}
	if envelope.Schema != ReviewIntegrationOperationSchemaV2 || envelope.Contract != ReviewIntegrationContractV2 || envelope.Operation != "review.validate" {
		t.Errorf("negotiated envelope = %+v", envelope)
	}
	if got := contractR1Keys(t, envelope.Result); !reflect.DeepEqual(got, []string{"schema", "result", "allowed", "action", "reason", "context", "delivery"}) {
		t.Errorf("negotiated gate result keys = %q", got)
	}

	// On a real repository the route reads only the review mode.
	root := contractR6Repo(t)
	got, err := run("--cwd", root, "--gate", "pre-push", "--lineage", "ignored", "--policy", "/missing")
	if err != nil {
		t.Fatal(err)
	}
	disabledMode, modeErr := reviewDrivenDevelopmentDisabled(ctx, root)
	if modeErr != nil {
		t.Fatal(modeErr)
	}
	want := enabled
	if disabledMode {
		want = disabled
	}
	if got != want {
		t.Errorf("validate on a repository =\n%s\nwant\n%s", got, want)
	}
	if _, err := run("--cwd", filepath.Join(root, "missing-dir"), "--gate", "pre-push"); err == nil || !strings.HasPrefix(err.Error(), "resolve review repository root: ") {
		t.Errorf("validate on a missing directory = %v", err)
	}
}

func TestContractR1ReviewerResultConversion(t *testing.T) {
	for input, want := range map[string]string{
		"risk": reviewtransaction.LensRisk, reviewtransaction.LensRisk: reviewtransaction.LensRisk,
		"resilience": reviewtransaction.LensResilience, reviewtransaction.LensResilience: reviewtransaction.LensResilience,
		"readability": reviewtransaction.LensReadability, reviewtransaction.LensReadability: reviewtransaction.LensReadability,
		"reliability": reviewtransaction.LensReliability, reviewtransaction.LensReliability: reviewtransaction.LensReliability,
	} {
		if got, err := nativeFacadeReviewerLens(input); err != nil || got != want {
			t.Errorf("nativeFacadeReviewerLens(%q) = %q %v", input, got, err)
		}
	}
	for _, input := range []string{"", "Risk", " risk", "review-other"} {
		if _, err := nativeFacadeReviewerLens(input); contractR1ErrorText(err) != fmt.Sprintf("unsupported reviewer lens %q", input) {
			t.Errorf("nativeFacadeReviewerLens(%q) error = %v", input, err)
		}
	}
	for severity, want := range map[string]bool{"BLOCKER": true, " critical ": true, "Blocker": true, "MAJOR": false, "": false, "BLOCKER!": false} {
		if facadeSevere(severity) != want {
			t.Errorf("facadeSevere(%q) != %v", severity, want)
		}
	}

	reviewer := facadeReviewerResult{Lens: "risk", Evidence: []string{"ev"}, Findings: []facadeFinding{{ID: "R1-1", Lens: "l", Location: "a.go:1", Severity: "MAJOR", Claim: "c", ProofRefs: []string{"p1"}}}}
	native := reviewer.nativeLensResult()
	if native.Lens != "risk" || len(native.Findings) != 1 || native.Findings[0].ID != "R1-1" || native.Findings[0].Location != "a.go:1" || !reflect.DeepEqual(native.Evidence, []string{"ev"}) {
		t.Errorf("native lens result = %+v", native)
	}
	native.Findings[0].ProofRefs[0] = "changed"
	if reviewer.Findings[0].ProofRefs[0] != "p1" {
		t.Error("nativeLensResult shares the proof reference slice")
	}
	refuter := facadeRefuterResult{Results: []facadeRefuterOutcome{{FindingID: "f", Outcome: reviewtransaction.EvidenceOutcome("refuted"), ProofRefs: []string{"a", "b"}}}}
	if got := refuter.native(); len(got) != 1 || got[0].FindingID != "f" || got[0].Proof != "a; b" || got[0].Outcome != "refuted" {
		t.Errorf("refuter native = %+v", got)
	}
	if got := (facadeRefuterResult{}).native(); got == nil || len(got) != 0 {
		t.Errorf("empty refuter native = %#v", got)
	}
	payload, _ := json.Marshal(facadeRefuterResult{})
	if string(payload) != `{"results":null}` {
		t.Errorf("empty refuter JSON = %s", payload)
	}
	payload, _ = json.Marshal(facadeReviewerResult{})
	if got := contractR1Keys(t, payload); !reflect.DeepEqual(got, []string{"subject_hash", "inspection", "findings", "evidence"}) {
		t.Errorf("reviewer result keys = %q", got)
	}
	payload, _ = json.Marshal(facadeValidationResult{})
	if got := contractR1Keys(t, payload); !reflect.DeepEqual(got, []string{"targeted_validation_request_hash", "correction_target_identity", "original_criteria", "correction_regression", "follow_ups"}) {
		t.Errorf("validation result keys = %q", got)
	}

	view := reviewtransaction.CompactReviewView{
		LensResults: []reviewtransaction.LensResult{{Findings: []reviewtransaction.Finding{{ID: "a"}, {ID: "b"}}}, {Findings: []reviewtransaction.Finding{{ID: "c"}}}},
		Classifications: map[string]reviewtransaction.FindingEvidence{
			"c": {FindingID: "c"}, "a": {FindingID: "a"}, "z": {FindingID: "z"},
		},
		RefuterOutcomes: []reviewtransaction.EvidenceResult{{FindingID: "a"}},
	}
	input := compactReviewInputFromView(view)
	if len(input.Classifications) != 2 || input.Classifications[0].FindingID != "a" || input.Classifications[1].FindingID != "c" ||
		len(input.LensResults) != 2 || len(input.RefuterOutcomes) != 1 {
		t.Errorf("compact review input = %+v", input)
	}

	state := reviewtransaction.CompactState{SelectedLenses: []string{reviewtransaction.LensRisk, reviewtransaction.LensReliability}}
	_, err := prepareCompactReviewerResults(state, nil, facadeRefuterResult{})
	if want := fmt.Sprintf("last-event closure requires all 2 original reviewer result(s); capture each missing one with `%s` (see `%s` for the exact lineage/target/lens/order bindings)", reviewCaptureResultCommandName(), reviewNextTransitionRefreshCommand); contractR1ErrorText(err) != want {
		t.Errorf("count mismatch = %q, want %q", contractR1ErrorText(err), want)
	}
	state.SelectedLenses = []string{reviewtransaction.LensRisk}
	_, err = prepareCompactReviewerResults(state, []facadeReviewerResult{{Lens: "readability"}}, facadeRefuterResult{})
	contractR1Refusal(t, "lens mismatch", err, `reviewer result 1 lens "readability" does not match selected lens "review-risk"`, "")
	_, err = prepareCompactReviewerResults(state, []facadeReviewerResult{{Lens: "bogus"}}, facadeRefuterResult{})
	contractR1Refusal(t, "unsupported lens", err, `reviewer result 1: unsupported reviewer lens "bogus"`, "")
}

func TestContractR1TargetedValidationAdmission(t *testing.T) {
	evidence := facadeValidationCheck{Passed: true, Evidence: []string{"ran the probe"}}
	complete := facadeValidationResult{OriginalCriteria: evidence, CorrectionRegression: evidence}
	missing := "targeted validation requires original_criteria and correction_regression evidence"
	for _, result := range []facadeValidationResult{{}, {OriginalCriteria: evidence}, {CorrectionRegression: evidence}} {
		_, err := result.native(reviewtransaction.Transaction{})
		contractR1Refusal(t, "native missing evidence", err, missing, "")
		_, err = result.compact("fix", nil, reviewtransaction.TargetedValidationRequest{})
		contractR1Refusal(t, "compact missing evidence", err, missing, "")
	}
	unavailable := complete
	unavailable.CorrectionRegression.Inspection = &reviewtransaction.ValidationInspection{Status: reviewtransaction.ValidationInspectionUnavailable, Reason: "trees unreadable"}
	err := unavailable.conclusive()
	if !errors.Is(err, errReviewTargetedValidationInconclusive) {
		t.Errorf("typed unavailable inspection is not the inconclusive sentinel: %v", err)
	}
	if want := "targeted validation is inconclusive: correction_regression inspection.status reports the immutable candidate could not be inspected (trees unreadable), so no verdict was produced and the correction attempt was not consumed; restore validator access to the frozen trees and run the same targeted validation again"; contractR1ErrorText(err) != want {
		t.Errorf("typed inconclusive text = %q", contractR1ErrorText(err))
	}
	invalid := complete
	invalid.OriginalCriteria.Inspection = &reviewtransaction.ValidationInspection{Status: "bogus"}
	err = invalid.conclusive()
	if !strings.HasPrefix(contractR1ErrorText(err), `original_criteria targeted validator inspection.status "bogus" is invalid`) || errors.Is(err, errReviewTargetedValidationInconclusive) {
		t.Errorf("invalid inspection status = %v", err)
	}
	if err := complete.conclusive(); err != nil {
		t.Errorf("complete validation is inconclusive: %v", err)
	}

	tx := reviewtransaction.Transaction{FixFindingIDs: []string{"R1-1"}, FixDeltaHash: "sha256:fix"}
	scoped, err := complete.native(tx)
	if err != nil {
		t.Fatal(err)
	}
	if scoped.FollowUps == nil || len(scoped.FollowUps) != 0 || scoped.FixCausedFindings == nil || !reflect.DeepEqual(scoped.LedgerIDs, []string{"R1-1"}) ||
		scoped.OriginalCriteria.EvidenceHash != facadeValueHash("original-criteria", evidence) ||
		scoped.CorrectionRegression.EvidenceHash != facadeValueHash("correction-regression", evidence) ||
		scoped.OriginalCriteria.FixDeltaHash != "sha256:fix" || !scoped.OriginalCriteria.Passed {
		t.Errorf("native scoped validation = %+v", scoped)
	}
	request := reviewtransaction.TargetedValidationRequest{RequestHash: "sha256:req", CorrectionTargetIdentity: "sha256:target"}
	bound := complete
	bound.TargetedValidationRequestHash, bound.CorrectionTargetIdentity = "sha256:req", "sha256:other"
	_, err = bound.compact("fix", []string{"R1-1"}, request)
	contractR1Refusal(t, "unbound compact", err, "targeted validation result does not bind the provider-owned correction request", "")
	bound.CorrectionTargetIdentity = "sha256:target"
	scoped, err = bound.compact("sha256:fix", []string{"R1-1"}, request)
	if err != nil {
		t.Fatal(err)
	}
	if scoped.TargetedValidationRequestHash != "sha256:req" || scoped.CorrectionTargetIdentity != "sha256:target" || scoped.OriginalCriteria.FixDeltaHash != "sha256:fix" || !reflect.DeepEqual(scoped.LedgerIDs, []string{"R1-1"}) {
		t.Errorf("compact scoped validation = %+v", scoped)
	}
}

func TestContractR1InputReaders(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "input.json")
	if err := os.WriteFile(path, []byte("from file"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := readFacadeBytes(path); err != nil || string(got) != "from file" {
		t.Errorf("readFacadeBytes(file) = %q %v", got, err)
	}
	if _, err := readFacadeBytes(filepath.Join(dir, "missing")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("readFacadeBytes(missing) = %v", err)
	}
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	original := os.Stdin
	t.Cleanup(func() { os.Stdin = original })
	os.Stdin = reader
	if _, err := writer.WriteString("from stdin"); err != nil {
		t.Fatal(err)
	}
	_ = writer.Close()
	if got, err := readFacadeBytes("-"); err != nil || string(got) != "from stdin" {
		t.Errorf("readFacadeBytes(-) = %q %v", got, err)
	}
	_ = reader.Close()

	for _, source := range []string{"", "   "} {
		if got, err := facadePolicyBytes(source); err != nil || string(got) != facadeReviewPolicy {
			t.Errorf("facadePolicyBytes(%q) = %q %v", source, got, err)
		}
	}
	if got, err := facadePolicyBytes(path); err != nil || string(got) != "from file" {
		t.Errorf("facadePolicyBytes(file) = %q %v", got, err)
	}
	_, err = facadePolicyBytes(filepath.Join(dir, "missing"))
	if !errors.Is(err, os.ErrNotExist) || !strings.HasPrefix(err.Error(), "read facade review policy: ") {
		t.Errorf("facadePolicyBytes(missing) = %v", err)
	}
}

func TestContractR1DiscoverCompactFacadeReview(t *testing.T) {
	root := contractR6Repo(t)
	ctx := context.Background()
	_, _, err := discoverCompactFacadeReview(ctx, root, "contract-r1-missing", true)
	contractR1Refusal(t, "missing lineage", err, `no compact facade review lineage "contract-r1-missing" was found; run lsh review start --lineage contract-r1-missing to begin a fresh compact review`, "")
	_, _, err = discoverCompactFacadeReview(ctx, root, "  ", false)
	contractR1Refusal(t, "no authority", err, "no discoverable compact facade review lineage found; run lsh review start to begin one", "")
	var out bytes.Buffer
	err = RunReviewInvalidate([]string{"--cwd", root, "--lineage", "contract-r1-missing", "--expected-revision", "r"}, &out)
	if err == nil || !strings.HasPrefix(err.Error(), "load explicit compact review lineage: ") || out.Len() != 0 {
		t.Errorf("invalidate of a missing lineage = %v %q", err, out.String())
	}
}

func TestContractR1StatusPreflightRefusals(t *testing.T) {
	v2 := ReviewIntegrationContractV2
	ctx := context.Background()
	cwd := t.TempDir()
	run := func(args ...string) error {
		var out bytes.Buffer
		err := runReviewStatus(ctx, append([]string{"--cwd", cwd}, args...), &out)
		if out.Len() != 0 {
			t.Errorf("status %q wrote %q", args, out.String())
		}
		return err
	}
	invalid := reviewIntegrationInvalidRequestCode
	tree := strings.Repeat("b", 40)
	for _, testCase := range []struct {
		args []string
		text string
		code string
	}{
		{[]string{"extra"}, `unexpected review status argument "extra"`, invalid},
		{[]string{"--intended-untracked-selection", "{}", "--untracked-scope", "exclude"}, "--intended-untracked-selection is mutually exclusive with legacy untracked selection flags", invalid},
		{[]string{"--escalate-item", "1"}, "review status --request-context, --escalate-item, and --escalate-reason preflight a negotiated START, so they require --contract and --next-transition; rerun `lsh review status --contract " + v2 + " --next-transition` with them", invalid},
		{[]string{"--action-eligibility"}, reviewContractRequiredForActionEligibilityReason, ""},
		{[]string{"--next-transition"}, reviewContractRequiredForActionEligibilityReason, ""},
		{[]string{"--non-blocking-findings"}, reviewNonBlockingFindingsRequiresContractReason, ""},
		{[]string{"--agent", "claude-code"}, reviewStatusTargetSelectorsRequireContractReason, ""},
		{[]string{"--repository-context", "h"}, reviewStatusTargetSelectorsRequireContractReason, ""},
		{[]string{"--base-ref", "main"}, reviewStatusTargetSelectorsRequireContractReason, ""},
		{[]string{"--base-tree", tree}, reviewStatusTargetSelectorsRequireContractReason, ""},
		{[]string{"--committed-only=false"}, reviewStatusTargetSelectorsRequireContractReason, ""},
		{[]string{"--workspace-overlay"}, reviewStatusTargetSelectorsRequireContractReason, ""},
		{[]string{"--projection", "staged"}, reviewStatusTargetSelectorsRequireContractReason, ""},
		{[]string{"--gate", "pre-push"}, reviewStatusTargetSelectorsRequireContractReason, ""},
		{[]string{"--recovery-reason", "r"}, reviewStatusTargetSelectorsRequireContractReason, ""},
		{[]string{"--repair-authorization", "a"}, reviewStatusTargetSelectorsRequireContractReason, ""},
		{[]string{"--untracked-scope", "exclude"}, reviewStatusTargetSelectorsRequireContractReason, ""},
		{[]string{"--contract", v2, "--agent", "a", "--agent", "b"}, "negotiated lifecycle STATUS requires exactly one generated runtime identity", reviewImmutableTransportUnsupportedCode},
		{[]string{"--contract", v2, "--gate", "bogus"}, `unsupported review lifecycle gate "bogus"`, ""},
		{[]string{"--contract", v2, "--projection", "bogus"}, `unsupported review projection "bogus"`, ""},
		{[]string{"--contract", v2, "--committed-only"}, "review status --committed-only requires --base-ref without --workspace-overlay; rerun `lsh review status --base-ref <ref> --committed-only`", invalid},
		{[]string{"--contract", v2, "--base-ref", "main", "--committed-only", "--workspace-overlay"}, "review status --committed-only requires --base-ref without --workspace-overlay; rerun `lsh review status --base-ref <ref> --committed-only`", invalid},
		{[]string{"--contract", v2, "--base-ref", "main", "--committed-only=false"}, "review status --base-ref requires --committed-only; rerun `lsh review status --base-ref <ref> --committed-only`", invalid},
		{[]string{"--contract", v2, "--workspace-overlay", "--projection", "staged"}, "review status --workspace-overlay --projection staged requires exactly --base-ref and no --base-tree; rerun `lsh review status --base-ref <ref> --workspace-overlay --projection staged`", invalid},
		{[]string{"--contract", v2, "--workspace-overlay"}, "review status --workspace-overlay requires exactly one of --base-ref or --base-tree with --projection workspace; rerun `lsh review status --base-ref <ref> --workspace-overlay`", invalid},
		{[]string{"--contract", v2, "--workspace-overlay", "--base-ref", "main", "--base-tree", tree}, "review status --workspace-overlay requires exactly one of --base-ref or --base-tree with --projection workspace; rerun `lsh review status --base-ref <ref> --workspace-overlay`", invalid},
		{[]string{"--contract", v2, "--base-tree", tree}, "review status --base-tree requires --workspace-overlay; rerun `lsh review status --base-tree <tree> --workspace-overlay`", invalid},
		{[]string{"--contract", v2, "--workspace-overlay", "--base-tree", "not-a-tree"}, "review status --base-tree requires an exact Git tree object ID; rerun `lsh review status --base-tree <tree> --workspace-overlay` with the frozen tree ID", invalid},
	} {
		contractR1Refusal(t, strings.Join(testCase.args, " "), run(testCase.args...), testCase.text, testCase.code)
	}
	// An unsupported contract is refused by the shared validator, unchanged.
	err := run("--contract", "lsh.review-integration/v1")
	if want := validateReviewIntegrationContract("lsh.review-integration/v1"); want == nil || contractR1ErrorText(err) != want.Error() {
		t.Errorf("status with a bad contract = %v, want %v", err, want)
	}
	// The repository is resolved only after every selector check.
	err = run("--contract", v2, "--cwd", filepath.Join(cwd, "missing"))
	if err == nil || !strings.HasPrefix(err.Error(), "resolve negotiated review repository root: ") {
		t.Errorf("status outside a repository = %v", err)
	}
}

func TestContractR1RecoverAndInvalidateRefusals(t *testing.T) {
	run := func(args ...string) error {
		var out bytes.Buffer
		err := RunReviewRecover(args, &out)
		if out.Len() != 0 {
			t.Errorf("recover %q wrote %q", args, out.String())
		}
		return err
	}
	required := []string{"--predecessor-lineage", "p", "--expected-predecessor-revision", "r", "--successor-lineage", "s", "--disposition", "escalated"}
	for _, testCase := range []struct {
		args []string
		text string
	}{
		{[]string{"--base-ref", "a", "--base-ref", "b"}, "review recover repeats --base-ref"},
		{[]string{"--projection=workspace", "--projection", "staged", "--bogus"}, "review recover repeats --projection"},
		{[]string{"extra"}, `unexpected review recover argument "extra"`},
		{nil, "review recover requires --predecessor-lineage, --expected-predecessor-revision, --successor-lineage, and --disposition"},
		{[]string{"--predecessor-lineage", "p", "--expected-predecessor-revision", "r", "--successor-lineage", " ", "--disposition", "d"}, "review recover requires --predecessor-lineage, --expected-predecessor-revision, --successor-lineage, and --disposition"},
		{append(append([]string{}, required...), "--maintainer-authorization", "x"), "review recover requires --reason and --actor when --maintainer-authorization is supplied"},
		{append(append([]string{}, required...), "--maintainer-authorization", "", "--reason", "r"), "review recover requires --reason and --actor when --maintainer-authorization is supplied"},
	} {
		contractR1Refusal(t, strings.Join(testCase.args, " "), run(testCase.args...), testCase.text, "")
	}
	err := run(append(append([]string{}, required...), "--cwd", filepath.Join(t.TempDir(), "missing"))...)
	if err == nil {
		t.Error("recover outside a repository succeeded")
	}

	for _, testCase := range []struct {
		args []string
		text string
	}{
		{[]string{"extra"}, `unexpected review invalidate argument "extra"`},
		{nil, "review invalidate requires --cwd, --lineage, and --expected-revision"},
		{[]string{"--cwd", ".", "--lineage", "l"}, "review invalidate requires --cwd, --lineage, and --expected-revision"},
		{[]string{"--cwd", " ", "--lineage", "l", "--expected-revision", "r"}, "review invalidate requires --cwd, --lineage, and --expected-revision"},
	} {
		var out bytes.Buffer
		contractR1Refusal(t, "invalidate "+strings.Join(testCase.args, " "), RunReviewInvalidate(testCase.args, &out), testCase.text, "")
	}
}

func TestContractR1RecoveryRefusalTexts(t *testing.T) {
	base := "lsh review recover --predecessor-lineage p --expected-predecessor-revision sha256:r --successor-lineage s --disposition escalated"
	if got := reviewRecoverCommand("", "p", "sha256:r", "s", "escalated"); got != base {
		t.Errorf("recover command = %q", got)
	}
	if got, want := reviewRecoverCommand("/tmp/a b", "p", "sha256:r", "s", "escalated"), base+" --cwd "+reviewTransitionShellWord("/tmp/a b"); got != want {
		t.Errorf("recover command with cwd = %q, want %q", got, want)
	}
	cause := errors.New("native refusal")
	err := reviewUnchangedRecoveryRefusal(cause, "", "p", "sha256:r", "s", "escalated")
	if want := "native refusal: the candidate is byte-identical to the escalated predecessor, so this successor would carry the exact content whose verification failed and there is nothing to re-review; change the candidate first (apply the fix that verification asked for, and stage it if you review the staged projection), then re-run: " + base; contractR1ErrorText(err) != want || !errors.Is(err, cause) {
		t.Errorf("unchanged recovery = %q", contractR1ErrorText(err))
	}
	scopeChanged := "lsh review recover --predecessor-lineage p --expected-predecessor-revision sha256:r --successor-lineage s --disposition scope_changed --cwd repo"
	err = reviewUnchangedApprovedScopeRefusal(cause, "repo", "p", "sha256:r", "s")
	if want := "native refusal: lineage p already approved exactly the candidate in your working tree, so this successor would re-freeze bytes that are already approved and there is nothing to re-review; " + reviewChangeTheCandidate + ", then re-run: " + scopeChanged; contractR1ErrorText(err) != want || !errors.Is(err, cause) {
		t.Errorf("unchanged approved scope = %q", contractR1ErrorText(err))
	}
	err = reviewNotInvalidatedPredecessorRefusal(cause, "repo", "p", "sha256:r", "s", reviewtransaction.StateReviewing)
	if want := "native refusal: --disposition invalidated is only for a lineage that is already invalidated, and lineage p is " + string(reviewtransaction.StateReviewing); contractR1ErrorText(err) != want {
		t.Errorf("not invalidated (reviewing) = %q", contractR1ErrorText(err))
	}
	err = reviewNotInvalidatedPredecessorRefusal(cause, "repo", "p", "sha256:r", "s", reviewtransaction.StateApproved)
	if want := "native refusal: --disposition invalidated is only for a lineage that is already invalidated, and lineage p is " + string(reviewtransaction.StateApproved) + "; it cannot be invalidated on the way either, because its approval still covers the candidate in your working tree, so " + reviewChangeTheCandidate + ", then re-run with the disposition an approved predecessor accepts: " + scopeChanged; contractR1ErrorText(err) != want || !errors.Is(err, cause) {
		t.Errorf("not invalidated (approved) = %q", contractR1ErrorText(err))
	}
	err = reviewInexactRecoveryAuthorizationRefusal(cause, "p", "sha256:r", "s", "escalated", []string{"--projection=staged", "--intended-untracked=a b"})
	if want := "native refusal: an accepted binding is the LF-joined text `lsh.review-recovery-authorization/v1` followed by one key=value line each for predecessor_lineage, predecessor_revision, target_identity (the successor target this command derived, echoed above), actor, and reason; a target derived by a status query with different selectors never binds here. This recovery shape derives its own binding, so omit --maintainer-authorization, --actor, and --reason and, with the repository as the working directory, re-run: " + base + " --projection=staged --intended-untracked=a b"; contractR1ErrorText(err) != want || !errors.Is(err, cause) {
		t.Errorf("inexact authorization = %q", contractR1ErrorText(err))
	}

	flags := flag.NewFlagSet("contract-r1", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.String("cwd", ".", "")
	flags.String("projection", "", "")
	flags.String("base-ref", "", "")
	flags.String("policy", "", "")
	flags.Bool("committed-only", false, "")
	var intended reviewRepeatedPathFlag
	flags.Var(&intended, "intended-untracked", "")
	if err := flags.Parse([]string{"--policy", "p", "--projection", "staged", "--intended-untracked", "x y", "--intended-untracked", "z", "--committed-only", "--cwd", " /w d "}); err != nil {
		t.Fatal(err)
	}
	tokens := reviewRecoverSelectorTokens(flags)
	if want := []string{"--committed-only=true", "--intended-untracked=x y", "--intended-untracked=z", "--projection=staged"}; !reflect.DeepEqual(tokens, want) {
		t.Errorf("selector tokens = %q, want %q", tokens, want)
	}
	err = reviewFrozenShapeConflictRefusal(flags, "--policy", " /w d ", "p", "sha256:r", "s", "escalated")
	quoted := []string{}
	for _, token := range tokens {
		quoted = append(quoted, reviewTransitionShellWord(token))
	}
	if want := "--policy conflicts with the frozen recovery review shape; omit --focus and --policy and use the bound lsh review recover command in the same repository context; re-run: " + base + " --cwd " + reviewTransitionShellWord("/w d") + " " + strings.Join(quoted, " "); contractR1ErrorText(err) != want {
		t.Errorf("frozen shape conflict = %q, want %q", contractR1ErrorText(err), want)
	}
	unset := flag.NewFlagSet("contract-r1-unset", flag.ContinueOnError)
	unset.String("cwd", ".", "")
	if want := "--focus conflicts with the frozen recovery review shape; omit --focus and --policy and use the bound lsh review recover command in the same repository context; re-run: " + base; contractR1ErrorText(reviewFrozenShapeConflictRefusal(unset, "--focus", "repo", "p", "sha256:r", "s", "escalated")) != want {
		t.Errorf("frozen shape conflict without --cwd = %q", contractR1ErrorText(reviewFrozenShapeConflictRefusal(unset, "--focus", "repo", "p", "sha256:r", "s", "escalated")))
	}

	refusal := reviewRecoveryStatusRefusal("detail here")
	contractR1Refusal(t, "recovery status refusal", refusal, "detail here; inspect the existing authority with the requested repository as the working directory; re-run: lsh review inspect-authority", reviewIntegrationInvalidRequestCode)
	ctx := context.Background()
	binding := ReviewTransitionBinding{LineageID: "pred", TargetIdentity: "sha256:t"}
	for _, requested := range []string{"Bad", " pred ", "a--b"} {
		_, err := reviewStatusRecoverySuccessor(ctx, t.TempDir(), binding, requested)
		contractR1Refusal(t, "successor "+requested, err, "recovery successor must be a distinct canonical lineage; inspect the existing authority with the requested repository as the working directory; re-run: lsh review inspect-authority", reviewIntegrationInvalidRequestCode)
	}
}

func TestContractR1FreshStatusClassification(t *testing.T) {
	for _, testCase := range []struct {
		snapshot reviewtransaction.Snapshot
		action   reviewtransaction.TargetStatusAction
		replay   reviewtransaction.Replayability
		empty    bool
	}{
		{reviewtransaction.Snapshot{Kind: reviewtransaction.TargetBaseWorkspaceOverlay, Projection: reviewtransaction.ProjectionStaged, Paths: []string{"a"}}, reviewtransaction.TargetStatusActionStop, reviewtransaction.ReplayabilityManualActionRequired, false},
		{reviewtransaction.Snapshot{Kind: reviewtransaction.TargetBaseWorkspaceOverlay, Projection: reviewtransaction.ProjectionWorkspace}, reviewtransaction.TargetStatusActionStart, reviewtransaction.ReplayabilityNotReplayable, false},
		{reviewtransaction.Snapshot{Kind: reviewtransaction.TargetBaseDiff}, reviewtransaction.TargetStatusActionStop, reviewtransaction.ReplayabilityManualActionRequired, true},
		{reviewtransaction.Snapshot{Kind: reviewtransaction.TargetBaseDiff, Paths: []string{"a"}}, reviewtransaction.TargetStatusActionStart, reviewtransaction.ReplayabilityNotReplayable, false},
		{reviewtransaction.Snapshot{Kind: reviewtransaction.TargetCurrentChanges}, reviewtransaction.TargetStatusActionStart, reviewtransaction.ReplayabilityNotReplayable, true},
		{reviewtransaction.Snapshot{Kind: reviewtransaction.TargetCurrentChanges, Paths: []string{"a"}}, reviewtransaction.TargetStatusActionStart, reviewtransaction.ReplayabilityNotReplayable, false},
	} {
		action, replay := reviewFreshStatusPreflight(testCase.snapshot)
		if action != testCase.action || replay != testCase.replay {
			t.Errorf("fresh preflight %+v = %s/%s, want %s/%s", testCase.snapshot, action, replay, testCase.action, testCase.replay)
		}
		if got := reviewStartEmptyCandidateScope(testCase.snapshot); got != testCase.empty {
			t.Errorf("empty candidate %+v = %v, want %v", testCase.snapshot, got, testCase.empty)
		}
	}
	target := reviewtransaction.Target{Kind: reviewtransaction.TargetCurrentChanges, Projection: reviewtransaction.ProjectionWorkspace}
	snapshot := reviewtransaction.Snapshot{Identity: "sha256:s", Kind: reviewtransaction.TargetCurrentChanges, BaseTree: "base", CandidateTree: "cand", PathsDigest: "sha256:p", Paths: []string{"a"}, IntendedUntracked: []string{"u"}}
	status := reviewFreshAtomicTargetStatus(target, snapshot)
	if status.Applicability != reviewtransaction.TargetApplicabilityUnrelated || status.Action != reviewtransaction.TargetStatusActionStart ||
		status.Replayability != reviewtransaction.ReplayabilityNotReplayable || status.TargetIdentity != "sha256:s" || status.CandidateLineageIDs == nil || len(status.CandidateLineageIDs) != 0 ||
		status.Projection.Projection != reviewtransaction.ProjectionWorkspace || status.Projection.InitialReviewTree != "cand" || status.Projection.CurrentCandidateTree != "cand" ||
		status.Projection.InitialSnapshotIdentity != "sha256:s" || status.Projection.CurrentSnapshotIdentity != "sha256:s" || status.Projection.PathsDigest != "sha256:p" ||
		status.Decision.CandidateRelation != reviewtransaction.TargetApplicabilityUnrelated || status.Decision.SemanticTransition != reviewtransaction.TargetStatusActionStart ||
		status.Decision.TargetIdentity != "sha256:s" || !reflect.DeepEqual(status.Decision.Selector, target) || status.LineageID != "" {
		t.Errorf("fresh atomic status = %+v", status)
	}
	status.Projection.Paths[0] = "changed"
	status.Projection.IntendedUntracked[0] = "changed"
	if snapshot.Paths[0] != "a" || snapshot.IntendedUntracked[0] != "u" {
		t.Error("fresh atomic status shares the snapshot's slices")
	}
	for _, live := range []reviewtransaction.Snapshot{
		{Kind: reviewtransaction.TargetBaseDiff},
		{Kind: reviewtransaction.TargetCurrentChanges, Paths: []string{"a"}},
	} {
		derived, derivedTarget, outcome := reviewDerivedCommittedRangeSnapshot(context.Background(), t.TempDir(), reviewtransaction.SnapshotBuilder{}, live, target)
		if outcome != derivedRangeNone || !reflect.DeepEqual(derived, reviewtransaction.Snapshot{}) || !reflect.DeepEqual(derivedTarget, reviewtransaction.Target{}) {
			t.Errorf("derived range for %+v = %v", live, outcome)
		}
	}
	// A repository without a resolvable committed range keeps the fallback.
	root := contractR6Repo(t)
	derived, _, outcome := reviewDerivedCommittedRangeSnapshot(context.Background(), root, reviewtransaction.SnapshotBuilder{Repo: root}, reviewtransaction.Snapshot{Kind: reviewtransaction.TargetCurrentChanges}, target)
	if outcome != derivedRangeNone || derived.Identity != "" {
		t.Errorf("derived range on a single-commit repository = %v %+v", outcome, derived)
	}
}
