package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"
	"testing"
	"time"
)

// --- helpers ---------------------------------------------------------------

func contractR9Home(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("LSH_HOME", "")
	return home
}

func contractR9Git(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=contract", "-c", "user.email=contract@example.invalid"}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func contractR9Repo(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	contractR9Git(t, dir, "init", "-q")
	contractR9Git(t, dir, "config", "core.autocrlf", "false")
	if err := os.WriteFile(filepath.Join(dir, "tracked.txt"), []byte("base\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	contractR9Git(t, dir, "add", "tracked.txt")
	contractR9Git(t, dir, "commit", "-qm", "base")
	return dir
}

// contractR9StubIdentity pins the build information and executable bytes the
// capabilities command reports.
func contractR9StubIdentity(t *testing.T, version string, settings []debug.BuildSetting) string {
	t.Helper()
	previousVersion, previousReader, previousPath := AppVersion, reviewCapabilitiesBuildInfoReader, reviewCapabilitiesExecutablePath
	t.Cleanup(func() {
		AppVersion, reviewCapabilitiesBuildInfoReader, reviewCapabilitiesExecutablePath = previousVersion, previousReader, previousPath
	})
	exe := filepath.Join(t.TempDir(), "lsh")
	if err := os.WriteFile(exe, []byte("contract executable bytes"), 0o755); err != nil {
		t.Fatal(err)
	}
	AppVersion = version
	reviewCapabilitiesBuildInfoReader = func() (*debug.BuildInfo, bool) {
		return &debug.BuildInfo{GoVersion: "go1.99", Main: debug.Module{Version: "v9.9.9"}, Settings: settings}, true
	}
	reviewCapabilitiesExecutablePath = func() (string, error) { return exe, nil }
	return exe
}

var contractR9Settings = []debug.BuildSetting{
	{Key: "vcs", Value: "git"},
	{Key: "vcs.revision", Value: "abc"},
	{Key: "vcs.time", Value: "2026-01-01T00:00:00Z"},
	{Key: "vcs.modified", Value: "true"},
	{Key: "-ldflags", Value: "ignored"},
}

const contractR9CapabilitiesJSON = `{
  "schema": "lsh.review-integration.capabilities/v2.6",
  "contract": "lsh.review-integration/v2",
  "protocol": {
    "major": 2,
    "minor": 6
  },
  "package": {
    "name": "lsh",
    "version": "9.9.9",
    "release_channel": "stable"
  },
  "build": {
    "id": "sha256:ffec7e95561a0bd8f2ad66f4389d57f6dce417b299f3ae51d01b43a7a0e95a54",
    "go_version": "go1.99",
    "module_version": "v9.9.9",
    "vcs": "git",
    "vcs_revision": "abc",
    "vcs_time": "2026-01-01T00:00:00Z",
    "vcs_modified": "true"
  },
  "executable": {
    "sha256": "sha256:da8c30814ba8ca4952152a85b4399ddcc66c52256330abf6c2de67251bf2e365",
    "evidence": "self-reported",
    "verification": "compare-with-published-manifest"
  },
  "operations": [
    "review.capabilities",
    "review.repair",
    "review.start",
    "review.status",
    "review.validate"
  ],
  "gates": [
    "post-apply",
    "pre-commit",
    "pre-push",
    "pre-pr",
    "release"
  ],
  "projections": [
    "staged",
    "workspace"
  ],
  "schemas": [
    "lsh.review-admitted-result/v2",
    "lsh.review-artifact-subject/v2",
    "lsh.review-authority-repair-assessment/v1",
    "lsh.review-authority-status/v1",
    "lsh.review-gate-request/v1",
    "lsh.review-integration.capabilities/v2.6",
    "lsh.review-integration.failure/v2",
    "lsh.review-integration.operation/v2",
    "lsh.review-integration.projection/v1",
    "lsh.review-integration.repair/v2",
    "lsh.review-integration.start/v4",
    "lsh.review-integration.status/v5",
    "lsh.review-receipt/v1",
    "lsh.review-result-artifact/v2",
    "lsh.review-targeted-validation-request/v1",
    "https://lsh.dev/schema/review/refuter/v1",
    "https://lsh.dev/schema/review/reviewer/v1",
    "https://lsh.dev/schema/review/validator/v1",
    "lsh.review-integration.status/v6",
    "lsh.review-integration.consent/v3",
    "lsh.review-intended-untracked-selection/v1",
    "lsh.review-integration.status/v7",
    "lsh.review-integration.status/v8"
  ],
  "features": {
    "mandatory": [
      {
        "name": "compact_v2_authority",
        "supported": true,
        "requires": []
      },
      {
        "name": "immutable_snapshot",
        "supported": true,
        "requires": []
      },
      {
        "name": "repository_independent_capabilities",
        "supported": true,
        "requires": []
      },
      {
        "name": "restart_safe_projection",
        "supported": true,
        "requires": [
          "target_scoped_status"
        ]
      },
      {
        "name": "target_scoped_status",
        "supported": true,
        "requires": [
          "repository_independent_capabilities"
        ]
      },
      {
        "name": "uniform_failure_envelope",
        "supported": true,
        "requires": [
          "repository_independent_capabilities"
        ]
      }
    ],
    "optional": [
      {
        "name": "base_ref_workspace_overlay",
        "supported": true,
        "requires": [
          "immutable_snapshot",
          "restart_safe_projection"
        ]
      },
      {
        "name": "bounded_process_waits",
        "supported": true,
        "requires": [
          "uniform_failure_envelope"
        ]
      },
      {
        "name": "classified_authority_repair",
        "supported": true,
        "requires": [
          "native_next_transition",
          "uniform_failure_envelope"
        ]
      },
      {
        "name": "native_frozen_candidate_context",
        "supported": true,
        "requires": [
          "immutable_snapshot"
        ]
      },
      {
        "name": "native_low_risk_verification",
        "supported": true,
        "requires": [
          "compact_v2_authority"
        ]
      },
      {
        "name": "native_next_transition",
        "supported": true,
        "requires": [
          "target_scoped_status"
        ]
      },
      {
        "name": "opaque_repository_context",
        "supported": true,
        "requires": [
          "compact_v2_authority",
          "native_next_transition"
        ]
      },
      {
        "name": "provider_artifact_admission",
        "supported": true,
        "requires": [
          "compact_v2_authority",
          "native_frozen_candidate_context",
          "opaque_repository_context"
        ]
      },
      {
        "name": "provider_targeted_validation_request",
        "supported": true,
        "requires": [
          "compact_v2_authority",
          "native_next_transition"
        ]
      },
      {
        "name": "recovered_correction_evidence",
        "supported": true,
        "requires": [
          "compact_v2_authority",
          "provider_targeted_validation_request"
        ]
      },
      {
        "name": "risk_reasons",
        "supported": true,
        "requires": [
          "repository_independent_capabilities"
        ]
      },
      {
        "name": "scope_change_diagnostics",
        "supported": true,
        "requires": [
          "uniform_failure_envelope"
        ]
      },
      {
        "name": "start_agent_escalation",
        "supported": true,
        "requires": [
          "risk_reasons"
        ]
      },
      {
        "name": "start_lens_selection",
        "supported": true,
        "requires": [
          "start_options_preflight"
        ]
      },
      {
        "name": "start_options_preflight",
        "supported": true,
        "requires": [
          "native_next_transition",
          "start_agent_escalation",
          "start_request_context"
        ]
      },
      {
        "name": "start_request_context",
        "supported": true,
        "requires": [
          "compact_v2_authority"
        ]
      },
      {
        "name": "validating_result_reopen",
        "supported": true,
        "requires": [
          "compact_v2_authority",
          "provider_artifact_admission"
        ]
      },
      {
        "name": "provider_bound_native_git_context",
        "supported": true,
        "requires": [
          "native_frozen_candidate_context",
          "opaque_repository_context",
          "provider_artifact_admission"
        ]
      },
      {
        "name": "provider_submission_descriptors",
        "supported": true,
        "requires": [
          "native_next_transition",
          "opaque_repository_context",
          "provider_targeted_validation_request"
        ]
      }
    ]
  },
  "bootstrap": {
    "command": "lsh review status --cwd \u003crepo\u003e --contract lsh.review-integration/v2 --next-transition",
    "target_selector_variants": [
      {
        "target_type": "staged",
        "arguments": [
          "--projection",
          "staged"
        ]
      },
      {
        "target_type": "base_ref",
        "arguments": [
          "--base-ref",
          "\u003cref\u003e"
        ]
      },
      {
        "target_type": "workspace_overlay_base_ref",
        "arguments": [
          "--workspace-overlay",
          "--base-ref",
          "\u003cref\u003e"
        ]
      },
      {
        "target_type": "workspace_overlay_base_tree",
        "arguments": [
          "--workspace-overlay",
          "--base-tree",
          "\u003ctree\u003e"
        ]
      }
    ],
    "required_feature": "native_next_transition",
    "unsupported_outcome": "unsupported-capability",
    "parent_only": true
  },
  "compatibility": {
    "minimum_protocol_major": 2,
    "maximum_protocol_major": 2,
    "additive_minor_policy": "optional-fields-only",
    "unknown_mandatory": "reject",
    "unknown_optional": "ignore",
    "modes": [
      "compact-v2"
    ]
  }
}
`

// --- review_capabilities.go -------------------------------------------------

func TestContractR9CapabilitiesExactDocument(t *testing.T) {
	contractR9StubIdentity(t, "9.9.9", contractR9Settings)
	var out bytes.Buffer
	if err := RunReviewCapabilities(nil, &out); err != nil {
		t.Fatal(err)
	}
	if out.String() != contractR9CapabilitiesJSON {
		t.Fatalf("capabilities:\n%s", out.String())
	}
	out.Reset()
	if err := RunReviewCapabilities([]string{"--contract", "lsh.review-integration/v2"}, &out); err != nil || out.String() != contractR9CapabilitiesJSON {
		t.Fatalf("explicit contract: %v", err)
	}
	if reviewNextTransitionRefreshCommand != "lsh review status --cwd <repo> --contract lsh.review-integration/v2 --next-transition" {
		t.Fatal(reviewNextTransitionRefreshCommand)
	}
}

func TestContractR9CapabilitiesIdentityRules(t *testing.T) {
	for version, channel := range map[string]string{
		"dev": "development", "1.0.0-devel": "development", "v2-DEVEL": "development",
		"1.2.3-rc.1": "prerelease", "1.2.3": "stable", "Dev": "stable",
	} {
		contractR9StubIdentity(t, version, nil)
		result, err := buildReviewCapabilities()
		if err != nil {
			t.Fatalf("%q: %v", version, err)
		}
		if result.Package.ReleaseChannel != channel || result.Package.Version != version || result.Package.Name != "lsh" {
			t.Fatalf("%q: package %+v, want channel %q", version, result.Package, channel)
		}
		if result.Build.VCSModified != "unknown" || result.Build.VCS != "" || result.Build.ModuleVersion != "v9.9.9" || result.Build.GoVersion != "go1.99" {
			t.Fatalf("%q: build %+v", version, result.Build)
		}
	}

	contractR9StubIdentity(t, "  1.0.0 ", nil)
	if result, err := buildReviewCapabilities(); err != nil || result.Package.Version != "1.0.0" {
		t.Fatalf("version is trimmed: %+v %v", result.Package, err)
	}
	contractR9StubIdentity(t, " ", nil)
	if _, err := buildReviewCapabilities(); err == nil || err.Error() != "lsh package version is unavailable" {
		t.Fatalf("blank version: %v", err)
	}

	contractR9StubIdentity(t, "1.0.0", []debug.BuildSetting{{Key: "vcs.modified", Value: "maybe"}})
	if _, err := buildReviewCapabilities(); err == nil || err.Error() != `invalid vcs.modified build setting "maybe"` {
		t.Fatalf("bad vcs.modified: %v", err)
	}

	contractR9StubIdentity(t, "1.0.0", nil)
	reviewCapabilitiesBuildInfoReader = func() (*debug.BuildInfo, bool) { return nil, false }
	build, err := reviewCapabilitiesBuildIdentity("1.0.0")
	if err != nil || build.GoVersion != runtime.Version() || build.VCSModified != "unknown" || build.ModuleVersion != "" || !validReviewCapabilitySHA256(build.ID) {
		t.Fatalf("no build info: %+v %v", build, err)
	}
	reviewCapabilitiesBuildInfoReader = func() (*debug.BuildInfo, bool) {
		return &debug.BuildInfo{GoVersion: "  "}, true
	}
	if build, err := reviewCapabilitiesBuildIdentity("1.0.0"); err != nil || build.GoVersion != runtime.Version() {
		t.Fatalf("blank go version falls back: %+v %v", build, err)
	}

	reviewCapabilitiesExecutablePath = func() (string, error) { return "", errors.New("boom") }
	if _, err := buildReviewCapabilities(); err == nil || err.Error() != "resolve lsh executable: boom" {
		t.Fatalf("executable path: %v", err)
	}
	reviewCapabilitiesExecutablePath = func() (string, error) { return filepath.Join(t.TempDir(), "missing"), nil }
	if _, err := buildReviewCapabilities(); err == nil || !strings.HasPrefix(err.Error(), "open lsh executable: ") {
		t.Fatalf("missing executable: %v", err)
	}
}

func TestContractR9CapabilitiesRefusalsAndHelp(t *testing.T) {
	contractR9StubIdentity(t, "1.0.0", nil)
	err := RunReviewCapabilities([]string{"extra"}, io.Discard)
	var preflight *reviewIntegrationPreflightError
	if err == nil || err.Error() != `unexpected review capabilities argument "extra"` || !errors.As(err, &preflight) {
		t.Fatalf("positional: %v", err)
	}
	err = RunReviewCapabilities([]string{"--contract", "v1"}, io.Discard)
	if err == nil || err.Error() != `unsupported review integration contract "v1"; retry with lsh review capabilities --contract lsh.review-integration/v2` || errors.As(err, &preflight) {
		t.Fatalf("contract: %v", err)
	}
	if validateReviewIntegrationContract(ReviewIntegrationContractV2) != nil || ReviewIntegrationContractV2 != "lsh.review-integration/v2" {
		t.Fatal("v2 contract")
	}
	var out bytes.Buffer
	if err := RunReviewCapabilities([]string{"-h"}, &out); err != nil {
		t.Fatal(err)
	}
	want := "Usage: lsh review capabilities [flags]\n\nReport the repository-independent negotiated review provider surface and self-reported executable identity.\n\nFlags:\n  --contract <value>\n      review integration contract to negotiate (default \"lsh.review-integration/v2\")\n  -h, --help\n      show this help\n"
	if out.String() != want {
		t.Fatalf("help:\n%q", out.String())
	}
}

func TestContractR9CapabilitiesValidate(t *testing.T) {
	contractR9StubIdentity(t, "9.9.9", contractR9Settings)
	good, err := buildReviewCapabilities()
	if err != nil {
		t.Fatal(err)
	}
	if err := good.Validate(); err != nil {
		t.Fatal(err)
	}
	for name, tc := range map[string]struct {
		mutate func(*ReviewCapabilitiesResult)
		want   string
	}{
		"schema":       {func(r *ReviewCapabilitiesResult) { r.Schema = ReviewIntegrationCapabilitiesSchemaV25 }, "capability surface does not match the negotiated contract"},
		"operations":   {func(r *ReviewCapabilitiesResult) { r.Operations = r.Operations[1:] }, "capability surface does not match the negotiated contract"},
		"protocol":     {func(r *ReviewCapabilitiesResult) { r.Protocol = ReviewCapabilitiesProtocol{Major: 2, Minor: 5} }, "capability surface does not match the negotiated contract"},
		"bootstrap":    {func(r *ReviewCapabilitiesResult) { r.Bootstrap = &ReviewCapabilitiesBootstrap{} }, "capability bootstrap does not match the negotiated contract"},
		"package name": {func(r *ReviewCapabilitiesResult) { r.Package.Name = "gentle-ai" }, "capability package identity is invalid"},
		"channel":      {func(r *ReviewCapabilitiesResult) { r.Package.ReleaseChannel = "development" }, "capability package identity is invalid"},
		"build id":     {func(r *ReviewCapabilitiesResult) { r.Build.VCSRevision = "def" }, "capability build identity is invalid"},
		"modified":     {func(r *ReviewCapabilitiesResult) { r.Build.VCSModified = "yes" }, "capability build identity is invalid"},
		"sha":          {func(r *ReviewCapabilitiesResult) { r.Executable.SHA256 = "sha256:xyz" }, "capability executable identity is invalid"},
		"evidence":     {func(r *ReviewCapabilitiesResult) { r.Executable.Evidence = "verified" }, "capability executable identity is invalid"},
	} {
		candidate := good
		candidate.Operations = append([]string{}, good.Operations...)
		tc.mutate(&candidate)
		if err := candidate.Validate(); err == nil || err.Error() != tc.want {
			t.Fatalf("%s: %v, want %q", name, err, tc.want)
		}
	}
	withoutBootstrap := good
	withoutBootstrap.Bootstrap = nil
	if err := withoutBootstrap.Validate(); err != nil {
		t.Fatalf("an absent bootstrap is accepted: %v", err)
	}
	surface := reviewCapabilitiesStaticSurface()
	if surface.Package.Name != "" || surface.Build.ID != "" || surface.Bootstrap == nil {
		t.Fatalf("static surface carries no identity: %+v", surface.Package)
	}
}

func TestContractR9CapabilitySHA256Shape(t *testing.T) {
	for value, want := range map[string]bool{
		"sha256:" + strings.Repeat("a", 64):       true,
		"sha256:" + strings.Repeat("A", 64):       true,
		"sha256:" + strings.Repeat("a", 63):       false,
		"sha256:" + strings.Repeat("g", 64):       false,
		"SHA256:" + strings.Repeat("a", 64):       false,
		strings.Repeat("a", 71):                   false,
		"sha256:" + strings.Repeat("0", 64) + " ": false,
	} {
		if got := validReviewCapabilitySHA256(value); got != want {
			t.Fatalf("validReviewCapabilitySHA256(%q) = %v", value, got)
		}
	}
}

// --- review_run.go ----------------------------------------------------------

type contractR9Provider struct {
	mu     sync.Mutex
	calls  [][]string
	handle func(args []string) ([]byte, error)
}

func (provider *contractR9Provider) install(t *testing.T) {
	t.Helper()
	previous := reviewRunDispatch
	t.Cleanup(func() { reviewRunDispatch = previous })
	reviewRunDispatch = func(_ context.Context, args []string) ([]byte, error) {
		provider.mu.Lock()
		provider.calls = append(provider.calls, append([]string{}, args...))
		provider.mu.Unlock()
		return provider.handle(args)
	}
}

var contractR9Elapsed = regexp.MustCompile(`"elapsed_ms": [0-9]+`)

func contractR9Run(t *testing.T, args ...string) string {
	t.Helper()
	var out bytes.Buffer
	if err := RunReviewRun(args, &out); err != nil {
		t.Fatalf("review run %v: %v", args, err)
	}
	return contractR9Elapsed.ReplaceAllString(out.String(), `"elapsed_ms": 0`)
}

func contractR9Compact(t *testing.T, raw json.RawMessage) string {
	t.Helper()
	if len(raw) == 0 {
		return ""
	}
	var out bytes.Buffer
	if err := json.Compact(&out, raw); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

func contractR9Decode(t *testing.T, text string) ReviewRunResult {
	t.Helper()
	var result ReviewRunResult
	if err := json.Unmarshal([]byte(text), &result); err != nil {
		t.Fatalf("decode run result: %v\n%s", err, text)
	}
	return result
}

const contractR9DueAssessment = `{"schema":"lsh.review-assessment/v1","review_due":true,"review_due_reason":"high_risk","next_transition":{"operation":"review.status","arguments":[{"name":"cwd","value":"/r","token":"--cwd=/r"},{"name":"next-transition","value":"true","token":"--next-transition=true"}]}}`

func TestContractR9RunFlagRefusals(t *testing.T) {
	provider := &contractR9Provider{handle: func([]string) ([]byte, error) { t.Fatal("no operation may run"); return nil, nil }}
	provider.install(t)
	const form = "; run `lsh review run --help` for the closed command form"
	consent := "review run never answers consent: when it returns consent-required, show the provider envelope to the human, run the selected invocation yourself, then resume with `lsh review run --lineage <id>`"
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"x"}, `unexpected review run argument "x"` + form},
		{[]string{"--consent=relay"}, consent},
		{[]string{"--consent="}, consent},
		{[]string{"-consent", "x"}, consent},
		{[]string{"--consent=false"}, consent},
		{[]string{"--base-ref", "main"}, "--base-ref and --committed-only must be supplied together" + form},
		{[]string{"--committed-only"}, "--base-ref and --committed-only must be supplied together" + form},
		{[]string{"--lenses", "risk"}, "--lenses and --lenses-reason must be supplied together" + form},
		{[]string{"--escalate-reason", "why"}, "--escalate-item and --escalate-reason must be supplied together" + form},
		{[]string{"--lineage", "l", "--lenses", "a", "--lenses-reason", "b"}, "--lenses and --escalate-item apply to a fresh review; an existing lineage keeps its frozen choices" + form},
		{[]string{"--lineage", "l", "--escalate-item", "2", "--escalate-reason", "b"}, "--lenses and --escalate-item apply to a fresh review; an existing lineage keeps its frozen choices" + form},
		{[]string{"--committed-only", "true"}, `boolean flag --committed-only takes --committed-only or --committed-only=true, not a separate value; got "true"`},
	} {
		var out bytes.Buffer
		err := RunReviewRun(tc.args, &out)
		var preflight *reviewIntegrationPreflightError
		if err == nil || err.Error() != tc.want || !errors.As(err, &preflight) {
			t.Fatalf("%v:\n got %v\nwant %q", tc.args, err, tc.want)
		}
		if out.Len() != 0 {
			t.Fatalf("%v: nothing printed, got %q", tc.args, out.String())
		}
	}
	var out bytes.Buffer
	if err := RunReviewRun([]string{"--help"}, &out); err != nil || !strings.HasPrefix(out.String(), "Usage: lsh review run [flags]\n\nDrive one native review in one call: assess, then follow only the provider's next_transition (start, status, concurrent captures, acknowledge) and print one lsh.review-run/v1 JSON result.") {
		t.Fatalf("help: %v\n%s", err, out.String())
	}
	if !strings.Contains(out.String(), "  --agent <value>\n      runtime identity carried on the lifecycle (default \"claude-code\")\n") {
		t.Fatalf("agent default:\n%s", out.String())
	}
	if len(provider.calls) != 0 {
		t.Fatalf("calls %v", provider.calls)
	}
}

func TestContractR9RunClosesAReviewWithConcurrentCaptures(t *testing.T) {
	var started sync.WaitGroup
	started.Add(2)
	overlapped := make(chan bool, 2)
	provider := &contractR9Provider{handle: func(args []string) ([]byte, error) {
		switch args[0] {
		case "assess":
			return []byte(contractR9DueAssessment), nil
		case "status":
			if len(args) > 1 && args[1] == "--cwd=/r" && len(args) == 5 {
				return []byte(`{"schema":"s","target_identity":"t1","next_transition":{"kind":"execute","execute":{"operation":"review.start","arguments":[{"token":"--cwd=/r"},{"token":"--consent=relay"}]}}}`), nil
			}
			return []byte(`{"lineage_id":"lin-1","target_identity":"t1","next_transition":{"kind":"execute","execute":{"operation":"review.acknowledge-approved","arguments":[{"token":"--lineage=lin-1"}]}}}`), nil
		case "start":
			return []byte(`{"lineage_id":"lin-1","target_identity":"t1","next_transition":{"kind":"collect","collect":{"inputs":[` +
				`{"capture_operation":"review.capture-result","arguments":[{"token":"--lens=risk"}]},` +
				`{"capture_operation":"review.capture-result","arguments":[{"token":"--lens=resilience"}]}]}}}`), nil
		case "capture-result":
			started.Done()
			done := make(chan struct{})
			go func() { started.Wait(); close(done) }()
			select {
			case <-done:
				overlapped <- true
			case <-time.After(5 * time.Second):
				overlapped <- false
			}
			if args[1] == "--lens=resilience" {
				return []byte(`{"status_continuation":{"operation":"review.status","arguments":[{"token":"--cwd=/r"},{"token":"--lineage=lin-1"}]}}`), nil
			}
			return []byte(`{}`), nil
		case "acknowledge-approved":
			return []byte(`{"schema":"lsh.review-acknowledged/v1","lineage_id":"lin-1","target_identity":"t1","authority":"burned","note":"<ok>"}`), nil
		}
		return nil, fmt.Errorf("unexpected %v", args)
	}}
	provider.install(t)

	got := contractR9Run(t, "--cwd", "/r", "--lenses", "risk,resilience", "--lenses-reason", "why")
	want := `{
  "schema": "lsh.review-run/v1",
  "outcome": "closed",
  "lineage_id": "lin-1",
  "target_identity": "t1",
  "result": {
    "schema": "lsh.review-acknowledged/v1",
    "lineage_id": "lin-1",
    "target_identity": "t1",
    "authority": "burned",
    "note": "\u003cok\u003e"
  },
  "steps": [
    {
      "operation": "assess",
      "elapsed_ms": 0
    },
    {
      "operation": "status",
      "elapsed_ms": 0
    },
    {
      "operation": "start",
      "elapsed_ms": 0
    },
    {
      "operation": "capture-result",
      "elapsed_ms": 0
    },
    {
      "operation": "capture-result",
      "elapsed_ms": 0
    },
    {
      "operation": "status",
      "elapsed_ms": 0
    },
    {
      "operation": "acknowledge-approved",
      "elapsed_ms": 0
    }
  ]
}
`
	if got != want {
		t.Fatalf("closed run:\n%s\nwant:\n%s", got, want)
	}
	if !<-overlapped || !<-overlapped {
		t.Fatal("the captures of one collect transition run concurrently")
	}
	wantCalls := [][]string{
		{"assess", "--cwd=/r", "--agent=claude-code", "--json=true"},
		{"status", "--cwd=/r", "--next-transition=true", "--lenses=risk,resilience", "--lenses-reason=why"},
		{"start", "--cwd=/r", "--consent=relay"},
	}
	for index, call := range wantCalls {
		if strings.Join(provider.calls[index], " ") != strings.Join(call, " ") {
			t.Fatalf("call %d = %v, want %v", index, provider.calls[index], call)
		}
	}
	if last := provider.calls[len(provider.calls)-2]; strings.Join(last, " ") != "status --cwd=/r --lineage=lin-1" {
		t.Fatalf("the capture's status continuation is followed: %v", last)
	}
	if last := provider.calls[len(provider.calls)-1]; strings.Join(last, " ") != "acknowledge-approved --lineage=lin-1" {
		t.Fatalf("acknowledge call: %v", last)
	}
}

func TestContractR9RunFailedCaptureIsReofferedOnceThenStops(t *testing.T) {
	longCause := strings.Repeat("c", 600)
	attempt := 0
	collect := `{"lineage_id":"lin-1","target_identity":"t1","next_transition":{"kind":"collect","collect":{"inputs":[{"capture_operation":"review.capture-refuter","arguments":[{"token":"--lineage=lin-1"}]}]}}}`
	provider := &contractR9Provider{handle: func(args []string) ([]byte, error) {
		switch args[0] {
		case "assess":
			return []byte(contractR9DueAssessment), nil
		case "status":
			return []byte(collect), nil
		case "capture-refuter":
			attempt++
			if attempt == 1 {
				return []byte(`{"schema":"lsh.review-integration.failure/v2","cause":"` + longCause + `"}`), nil
			}
			return []byte("not json"), errors.New("transport missing")
		}
		return nil, fmt.Errorf("unexpected %v", args)
	}}
	provider.install(t)
	result := contractR9Decode(t, contractR9Run(t, "--base-ref", "main", "--committed-only", "--agent", "codex"))
	if result.Outcome != "repeated-capture" || result.LineageID != "lin-1" || result.TargetIdentity != "t1" || contractR9Compact(t, result.Result) != collect {
		t.Fatalf("result %+v", result)
	}
	firstCause := (`{"schema":"lsh.review-integration.failure/v2","cause":"` + longCause)[:500] + "..."
	if len(result.Failures) != 2 || result.Failures[0] != (reviewRunFailure{Operation: "capture-refuter", Cause: firstCause}) ||
		result.Failures[1] != (reviewRunFailure{Operation: "capture-refuter", Cause: "transport missing"}) {
		t.Fatalf("failures %+v", result.Failures)
	}
	var operations []string
	for _, step := range result.Steps {
		operations = append(operations, fmt.Sprintf("%s:%v", step.Operation, step.Failed))
	}
	if strings.Join(operations, " ") != "assess:false status:false capture-refuter:true status:false capture-refuter:true status:false" {
		t.Fatalf("steps %v", operations)
	}
	if got := strings.Join(provider.calls[0], " "); got != "assess --cwd=. --agent=codex --json=true --base-ref=main --committed-only=true" {
		t.Fatalf("assess call %q", got)
	}
	if got := strings.Join(provider.calls[3], " "); got != "status --cwd=. --contract=lsh.review-integration/v2 --agent=codex --next-transition=true --lineage=lin-1 --base-ref=main --committed-only=true" {
		t.Fatalf("bound status call %q", got)
	}
}

func TestContractR9RunOutcomes(t *testing.T) {
	type step struct {
		out string
		err error
	}
	for name, tc := range map[string]struct {
		args          []string
		assess        *step
		status        step
		outcome       string
		reasonCode    string
		message       string
		lineage       string
		target        string
		resultIsInput bool
	}{
		"not due":                {assess: &step{out: `{"schema":"lsh.review-assessment/v1","review_due":false,"review_due_reason":"under_budget"}`}, outcome: "not-due", reasonCode: "under_budget"},
		"assess wrong schema":    {assess: &step{out: `{"schema":"other"}`}, outcome: "blocked"},
		"assess error text":      {assess: &step{out: "plain failure", err: errors.New("assess exploded")}, outcome: "blocked", message: "assess exploded"},
		"assess plain text":      {assess: &step{out: "plain failure"}, outcome: "blocked", message: "plain failure"},
		"due without transition": {assess: &step{out: `{"schema":"lsh.review-assessment/v1","review_due":true}`}, outcome: "blocked", message: "assessment is due but returned no next_transition"},
		"due without token":      {assess: &step{out: `{"schema":"lsh.review-assessment/v1","review_due":true,"next_transition":{"arguments":[{"name":"cwd","value":"/r"}]}}`}, outcome: "blocked", message: "assessment next_transition carries an argument without a token"},
		"consent": {status: step{out: `{"schema":"lsh.review-integration.consent/v3","target_identity":"t9"}`}, outcome: "consent-required", target: "t9",
			message: "nothing was persisted and no lineage exists yet: run the human's chosen invocation, then resume with `lsh review run --lineage <lineage_id from its output>`", resultIsInput: true},
		"consent action": {status: step{out: `{"schema":"x","action":"consent_required"}`}, outcome: "consent-required",
			message: "nothing was persisted and no lineage exists yet: run the human's chosen invocation, then resume with `lsh review run --lineage <lineage_id from its output>`", resultIsInput: true},
		"stop":                   {status: step{out: `{"lineage_id":"l1","target_identity":"t1","next_transition":{"kind":"stop","reason_code":"already_reviewed"}}`}, outcome: "stopped", reasonCode: "already_reviewed", lineage: "l1", target: "t1", resultIsInput: true},
		"authority lineage":      {status: step{out: `{"authority":{"lineage_id":"l2"},"next_transition":{"kind":"stop"}}`}, outcome: "stopped", lineage: "l2", resultIsInput: true},
		"no transition":          {status: step{out: `{"lineage_id":"l1"}`}, outcome: "blocked", lineage: "l1", message: "provider returned no next_transition", resultIsInput: true},
		"execute without body":   {status: step{out: `{"next_transition":{"kind":"execute"}}`}, outcome: "blocked", message: "execute transition has no execute body", resultIsInput: true},
		"unknown operation":      {status: step{out: `{"next_transition":{"kind":"execute","execute":{"operation":"review.bogus","arguments":[{"token":"--x"}]}}}`}, outcome: "handoff", resultIsInput: true},
		"known but not followed": {status: step{out: `{"next_transition":{"kind":"execute","execute":{"operation":"review.recover","arguments":[{"token":"--x"}]}}}`}, outcome: "handoff", resultIsInput: true},
		"missing execute token":  {status: step{out: `{"next_transition":{"kind":"execute","execute":{"operation":"review.status","arguments":[{"name":"x"}]}}}`}, outcome: "handoff", resultIsInput: true},
		"ack before binding": {status: step{out: `{"lineage_id":"l1","next_transition":{"kind":"execute","execute":{"operation":"review.acknowledge-approved","arguments":[{"token":"--x"}]}}}`}, outcome: "blocked", lineage: "l1",
			message: "acknowledgement offered before a lineage and target were bound", resultIsInput: true},
		"correction request":             {status: step{out: `{"next_transition":{"kind":"collect","correction_request":{},"collect":{"inputs":[{"capture_operation":"review.capture-result","arguments":[{"token":"--x"}]}]}}}`}, outcome: "input-required", resultIsInput: true},
		"empty collect":                  {status: step{out: `{"next_transition":{"kind":"collect","collect":{"inputs":[]}}}`}, outcome: "input-required", resultIsInput: true},
		"correction plan":                {status: step{out: `{"next_transition":{"kind":"collect","collect":{"inputs":[{"capture_operation":"review.capture-correction-plan","arguments":[{"token":"--x"}]}]}}}`}, outcome: "input-required", resultIsInput: true},
		"unachievable":                   {status: step{out: `{"next_transition":{"kind":"collect","collect":{"inputs":[{"capture_operation":"review.capture-unachievable","arguments":[{"token":"--x"}]}]}}}`}, outcome: "input-required", resultIsInput: true},
		"selection":                      {status: step{out: `{"next_transition":{"kind":"collect","collect":{"inputs":[{"capture_operation":"external.select_lenses","arguments":[]}]}}}`}, outcome: "selection-required", resultIsInput: true},
		"external":                       {status: step{out: `{"next_transition":{"kind":"collect","collect":{"inputs":[{"capture_operation":"external.reviewer","arguments":[]}]}}}`}, outcome: "handoff", resultIsInput: true},
		"capture without tokens":         {status: step{out: `{"next_transition":{"kind":"collect","collect":{"inputs":[{"capture_operation":"review.capture-result","arguments":[]}]}}}`}, outcome: "handoff", resultIsInput: true},
		"duplicate slot":                 {status: step{out: `{"next_transition":{"kind":"collect","collect":{"inputs":[{"capture_operation":"review.capture-result","arguments":[{"token":"--a"}]},{"capture_operation":"review.capture-result","arguments":[{"token":"--a"}]}]}}}`}, outcome: "repeated-capture", resultIsInput: true},
		"unknown kind":                   {status: step{out: `{"next_transition":{"kind":"wait"}}`}, outcome: "blocked", message: `unknown next_transition kind "wait"`, resultIsInput: true},
		"failure envelope":               {status: step{out: `{"schema":"lsh.review-integration.failure/v2"}`, err: errors.New("refused")}, outcome: "blocked", message: "refused", resultIsInput: true},
		"failure envelope without error": {status: step{out: `{"schema":"lsh.review-integration.failure/v2"}`}, outcome: "blocked", resultIsInput: true},
		"not an object":                  {status: step{out: `[1]`}, outcome: "blocked", message: "json: cannot unmarshal array into Go value of type cli.reviewRunEnvelope", resultIsInput: true},
		"status error text":              {status: step{out: "boom", err: errors.New("status failed")}, outcome: "blocked", message: "status failed"},
		"drift":                          {args: []string{"--lineage", "lin-a"}, status: step{out: `{"lineage_id":"lin-b","next_transition":{"kind":"stop"}}`}, outcome: "binding-drift", lineage: "lin-a", resultIsInput: true},
		"start after resume":             {args: []string{"--lineage", "lin-a"}, status: step{out: `{"next_transition":{"kind":"execute","execute":{"operation":"review.start","arguments":[{"token":"--x"}]}}}`}, outcome: "handoff", lineage: "lin-a", resultIsInput: true},
	} {
		t.Run(name, func(t *testing.T) {
			provider := &contractR9Provider{handle: func(args []string) ([]byte, error) {
				switch args[0] {
				case "assess":
					if tc.assess != nil {
						return []byte(tc.assess.out), tc.assess.err
					}
					return []byte(contractR9DueAssessment), nil
				case "status":
					return []byte(tc.status.out), tc.status.err
				}
				return []byte(`{"next_transition":{"kind":"stop"}}`), nil
			}}
			provider.install(t)
			result := contractR9Decode(t, contractR9Run(t, tc.args...))
			if result.Schema != "lsh.review-run/v1" || result.Outcome != tc.outcome || result.ReasonCode != tc.reasonCode || result.Message != tc.message ||
				result.LineageID != tc.lineage || result.TargetIdentity != tc.target {
				t.Fatalf("result %+v", result)
			}
			if tc.resultIsInput && contractR9Compact(t, result.Result) != tc.status.out {
				t.Fatalf("result document %s, want %s", result.Result, tc.status.out)
			}
			if tc.assess != nil && tc.assess.err == nil && json.Valid([]byte(tc.assess.out)) && contractR9Compact(t, result.Result) != tc.assess.out {
				t.Fatalf("assess document %s", result.Result)
			}
			if len(result.Steps) == 0 {
				t.Fatal("steps are always reported")
			}
		})
	}
}

func TestContractR9RunTransitionLimit(t *testing.T) {
	provider := &contractR9Provider{handle: func(args []string) ([]byte, error) {
		return []byte(`{"lineage_id":"lin-1","next_transition":{"kind":"execute","execute":{"operation":"review.status","arguments":[{"token":"--lineage=lin-1"}]}}}`), nil
	}}
	provider.install(t)
	result := contractR9Decode(t, contractR9Run(t, "--lineage", "lin-1"))
	if result.Outcome != "transition-limit" || len(result.Steps) != reviewRunTransitionLimit+1 || reviewRunTransitionLimit != 24 {
		t.Fatalf("outcome %q steps %d", result.Outcome, len(result.Steps))
	}
	if got := strings.Join(provider.calls[0], " "); got != "status --cwd=. --contract=lsh.review-integration/v2 --agent=claude-code --next-transition=true --lineage=lin-1" {
		t.Fatalf("resume status call %q", got)
	}
	if ReviewRunSchema != "lsh.review-run/v1" {
		t.Fatal(ReviewRunSchema)
	}
}

// --- review_stop_hook.go and review_stop_hook_verifier.go -------------------

func contractR9Transcript(t *testing.T, lines ...string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "transcript.jsonl")
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func contractR9Payload(t *testing.T, fields map[string]any) *strings.Reader {
	t.Helper()
	payload, err := json.Marshal(fields)
	if err != nil {
		t.Fatal(err)
	}
	return strings.NewReader(string(payload))
}

const contractR9ReminderItem3 = "Verification reminder: your final message declares `Risk: item 3`, but no independent verifier was launched for this prompt. Now launch `lsh-verify` with the `Risk: item 3` line in its prompt. A user's visual or manual approval does not replace technical verification. If verification is unavailable, report the missing proof and do not claim the change complete."

func TestContractR9StopHookArgumentsAndPayload(t *testing.T) {
	contractR9Home(t)
	for _, tc := range []struct {
		args []string
		want string
	}{
		{nil, `review stop-hook requires --agent to be claude-code; got ""`},
		{[]string{"--agent", " codex "}, `review stop-hook requires --agent to be claude-code; got "codex"`},
		{[]string{"--agent", "claude-code", "x"}, `unexpected review stop-hook argument "x"`},
	} {
		var stdout, stderr bytes.Buffer
		err := runReviewStopHook(tc.args, strings.NewReader("{}"), &stdout, &stderr)
		var preflight *reviewIntegrationPreflightError
		if err == nil || err.Error() != tc.want || !errors.As(err, &preflight) || stdout.Len() != 0 {
			t.Fatalf("%v: %v (stdout %q)", tc.args, err, stdout.String())
		}
	}
	var stdout, stderr bytes.Buffer
	if err := runReviewStopHook([]string{"--help"}, strings.NewReader(""), &stdout, &stderr); err != nil {
		t.Fatal(err)
	}
	if stdout.Len() != 0 || !strings.HasPrefix(stderr.String(), "Usage: lsh review stop-hook [flags]\n") ||
		!strings.Contains(stderr.String(), "  --agent <value>\n      required; generated active runtime identity (only claude-code is accepted today)\n  --cwd <value>\n      optional; overrides the hook payload's cwd\n") {
		t.Fatalf("help goes to stderr only: stdout %q stderr %q", stdout.String(), stderr.String())
	}
	for input, want := range map[string]string{
		"":        "review stop-hook: decode hook payload: unexpected end of JSON input",
		"[1]":     "review stop-hook: decode hook payload: json: cannot unmarshal array into Go value of type cli.reviewStopHookPayload",
		`{"x":1}`: "",
	} {
		stdout.Reset()
		err := runReviewStopHook([]string{"--agent", "claude-code"}, strings.NewReader(input), &stdout, io.Discard)
		if (want == "" && err != nil) || (want != "" && (err == nil || err.Error() != want)) || stdout.Len() != 0 {
			t.Fatalf("payload %q: %v", input, err)
		}
	}
}

func TestContractR9StopHookVerifierReminder(t *testing.T) {
	home := contractR9Home(t)
	notRepo := t.TempDir()
	risky := contractR9Transcript(t,
		`{"type":"user","message":{"content":"please change it"}}`,
		`{"type":"assistant","message":{"content":[{"type":"text","text":"Done. "},{"type":"text","text":"Risk: item 3 (auth)"}]}}`,
		`{"type":"assistant","isSidechain":true,"message":{"content":[{"type":"tool_use","name":"Agent","input":{"subagent_type":"lsh-verify"}}]}}`,
		`not json`,
		`{"type":"user","message":{"content":[{"type":"tool_result","content":"ok"}]}}`,
	)
	run := func(fields map[string]any) string {
		t.Helper()
		var stdout bytes.Buffer
		if err := runReviewStopHook([]string{"--agent", "claude-code"}, contractR9Payload(t, fields), &stdout, io.Discard); err != nil {
			t.Fatal(err)
		}
		return stdout.String()
	}
	want := `{"decision":"block","reason":"` + contractR9ReminderItem3 + `"}` + "\n"
	if got := run(map[string]any{"hook_event_name": "Stop", "session_id": "s1", "cwd": notRepo, "transcript_path": risky}); got != want {
		t.Fatalf("verifier reminder:\n%q\nwant\n%q", got, want)
	}
	if got := run(map[string]any{"hook_event_name": "Stop", "transcript_path": risky}); got != want {
		t.Fatalf("no cwd: %q", got)
	}
	if got := run(map[string]any{"hook_event_name": "Stop", "transcript_path": risky, "stop_hook_active": true}); got != "" {
		t.Fatalf("stop_hook_active silences everything: %q", got)
	}
	if got := run(map[string]any{"hook_event_name": "SubagentStop", "transcript_path": risky}); got != "" {
		t.Fatalf("other events are silent: %q", got)
	}
	if got := run(map[string]any{"hook_event_name": "SessionStart", "session_id": "s1", "cwd": notRepo}); got != "" {
		t.Fatalf("session start is silent: %q", got)
	}
	if _, err := os.Stat(filepath.Join(home, ".lsh", "review-stop-hook")); !os.IsNotExist(err) {
		t.Fatalf("no state is written outside a repository: %v", err)
	}

	verified := contractR9Transcript(t,
		`{"type":"user","message":{"content":"go"}}`,
		`{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Task","input":{"subagent_type":"lsh-verify"}}]}}`,
		`{"type":"assistant","message":{"content":[{"type":"text","text":"Risk: item 2"}]}}`,
	)
	if got := run(map[string]any{"hook_event_name": "Stop", "transcript_path": verified}); got != "" {
		t.Fatalf("a launched verifier settles the prompt: %q", got)
	}
	newPrompt := contractR9Transcript(t,
		`{"type":"user","message":{"content":"go"}}`,
		`{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Agent","input":{"subagent_type":"lsh-verify"}}]}}`,
		`{"type":"user","message":{"content":[{"type":"text","text":"again"}]}}`,
		`{"type":"assistant","message":{"content":[{"type":"text","text":"Risk: item 6"}]}}`,
		`{"type":"assistant","message":{"content":[{"type":"text","text":""}]}}`,
	)
	if got := run(map[string]any{"hook_event_name": "Stop", "transcript_path": newPrompt}); !strings.Contains(got, "`Risk: item 6`") {
		t.Fatalf("a new typed prompt resets the verifier attempt: %q", got)
	}
	for name, lines := range map[string][]string{
		"no risk line":  {`{"type":"assistant","message":{"content":[{"type":"text","text":"Risk: none"}]}}`},
		"item 7":        {`{"type":"assistant","message":{"content":[{"type":"text","text":"Risk: item 7"}]}}`},
		"string answer": {`{"type":"assistant","message":{"content":"Risk: item 1"}}`},
	} {
		if got := run(map[string]any{"hook_event_name": "Stop", "transcript_path": contractR9Transcript(t, lines...)}); got != "" {
			t.Fatalf("%s: %q", name, got)
		}
	}
	if got := run(map[string]any{"hook_event_name": "Stop", "transcript_path": filepath.Join(t.TempDir(), "missing.jsonl")}); got != "" {
		t.Fatalf("unreadable transcript: %q", got)
	}
}

func TestContractR9StopHookOutputMerging(t *testing.T) {
	var out bytes.Buffer
	if err := writeStopHookOutput(&out, "", ""); err != nil || out.Len() != 0 {
		t.Fatalf("nothing due: %q %v", out.String(), err)
	}
	review := `{"schema":"lsh.review-stop-hook/v1","decision":"block","reason":"review <now>"}` + "\n"
	if err := writeStopHookOutput(&out, "", review); err != nil || out.String() != review {
		t.Fatalf("review only passes through: %q %v", out.String(), err)
	}
	out.Reset()
	if err := writeStopHookOutput(&out, "verify", review); err != nil {
		t.Fatal(err)
	}
	if want := `{"decision":"block","reason":"verify\n\nreview \u003cnow\u003e","schema":"lsh.review-stop-hook/v1"}` + "\n"; out.String() != want {
		t.Fatalf("merged:\n%q\nwant\n%q", out.String(), want)
	}
	out.Reset()
	if err := writeStopHookOutput(&out, "verify", "not json"); err == nil || out.Len() != 0 {
		t.Fatalf("an undecodable review reminder is an error: %v %q", err, out.String())
	}
}

func TestContractR9StopHookReviewReminderOncePerSessionAndCandidate(t *testing.T) {
	home := contractR9Home(t)
	repo := contractR9Repo(t)
	if err := RunReviewMode([]string{"enable", "--cwd", repo, "--scope", "global"}, io.Discard); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "tracked.txt"), []byte("changed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "service-token.ts"), []byte("export const token = 1;\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	contractR9Git(t, repo, "add", "--", "service-token.ts")

	hook := func(fields map[string]any) string {
		t.Helper()
		var stdout bytes.Buffer
		if err := runReviewStopHook([]string{"--agent", "claude-code"}, contractR9Payload(t, fields), &stdout, io.Discard); err != nil {
			t.Fatal(err)
		}
		return stdout.String()
	}

	// A session that started with this candidate never reminds about it.
	if got := hook(map[string]any{"hook_event_name": "SessionStart", "session_id": "sess-base", "cwd": repo}); got != "" {
		t.Fatalf("session start output %q", got)
	}
	raw, err := os.ReadFile(filepath.Join(home, ".lsh", "review-stop-hook", "v1", "sess-base.json"))
	if err != nil {
		t.Fatal(err)
	}
	var baseline map[string]string
	if err := json.Unmarshal(raw, &baseline); err != nil || len(baseline) != 2 || baseline["schema"] != "lsh.review-stop-hook-reminder/v1" || baseline["baseline_target_identity"] == "" {
		t.Fatalf("baseline record %s", raw)
	}
	if got := hook(map[string]any{"hook_event_name": "Stop", "session_id": "sess-base", "cwd": repo}); got != "" {
		t.Fatalf("baseline candidate reminded: %q", got)
	}

	// A fresh session is reminded exactly once.
	first := hook(map[string]any{"hook_event_name": "Stop", "session_id": "sess-new", "cwd": repo})
	var reminder reviewStopHookOutput
	if err := json.Unmarshal([]byte(first), &reminder); err != nil || !strings.HasSuffix(first, "}\n") {
		t.Fatalf("reminder %q: %v", first, err)
	}
	if !strings.HasPrefix(first, `{"schema":"lsh.review-stop-hook/v1","decision":"block","reason":"`) {
		t.Fatalf("reminder field order: %q", first)
	}
	target := baseline["baseline_target_identity"]
	lines := strings.Split(reminder.Reason, "\n")
	if len(lines) != 6 ||
		lines[0] != "Receipt-driven development is enabled for this repository, and it holds an unreviewed candidate (target_identity "+target+")." ||
		lines[1] != "By the review contract entry rule, you must run the selectorless STATUS preflight below and route only from its returned next_transition before reporting completion; never infer a command from prose or a stale reply." ||
		lines[2] != "Run: lsh review status --cwd "+repo+" --contract lsh.review-integration/v2 --agent claude-code --next-transition" ||
		!strings.HasPrefix(lines[3], "STATUS returned this exact provider-issued START (carrying --consent=relay); run it unchanged: ") ||
		!strings.Contains(lines[3], "review start") ||
		lines[4] != "If that START returns a consent envelope, relay it to the human losslessly and never answer it on the human's behalf." ||
		lines[5] != "This hook never runs review start itself, and it reminds once per session and candidate." {
		t.Fatalf("reminder reason:\n%s", reminder.Reason)
	}
	raw, err = os.ReadFile(filepath.Join(home, ".lsh", "review-stop-hook", "v1", "sess-new.json"))
	if err != nil || string(raw) != `{"schema":"lsh.review-stop-hook-reminder/v1","target_identity":"`+target+`"}` {
		t.Fatalf("reminder record %s %v", raw, err)
	}
	if got := hook(map[string]any{"hook_event_name": "Stop", "session_id": "sess-new", "cwd": repo}); got != "" {
		t.Fatalf("second Stop for the same candidate: %q", got)
	}

	// An unsafe session id still reminds, but records nothing.
	if got := hook(map[string]any{"hook_event_name": "Stop", "session_id": "../escape", "cwd": repo}); got != first {
		t.Fatalf("unsafe session id: %q", got)
	}
	entries, _ := os.ReadDir(filepath.Join(home, ".lsh", "review-stop-hook", "v1"))
	if len(entries) != 2 {
		t.Fatalf("only the two safe sessions have records: %v", entries)
	}

	// --cwd overrides the payload's cwd.
	if got := hook(map[string]any{"hook_event_name": "Stop", "session_id": "sess-other", "cwd": t.TempDir()}); got != "" {
		t.Fatalf("non-repository payload cwd: %q", got)
	}
	var stdout bytes.Buffer
	if err := runReviewStopHook([]string{"--agent", "claude-code", "--cwd", repo}, contractR9Payload(t, map[string]any{"hook_event_name": "Stop", "session_id": "sess-other", "cwd": t.TempDir()}), &stdout, io.Discard); err != nil || stdout.String() != first {
		t.Fatalf("--cwd override: %q %v", stdout.String(), err)
	}
}
