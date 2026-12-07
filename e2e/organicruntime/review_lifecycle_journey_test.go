package organicruntime_test

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// k8Contains reports whether text contains every fragment.
func k8Contains(text string, fragments ...string) bool {
	for _, fragment := range fragments {
		if !strings.Contains(text, fragment) {
			return false
		}
	}
	return true
}

func TestOrganicDirectoryIdentityAcceptsCanonicalAliases(t *testing.T) {
	t.Parallel()
	h := newOrganicHarness(t)
	canonical := h.commonDir()

	relative := h.git("rev-parse", "--git-common-dir")
	if !filepath.IsAbs(relative) {
		relative = filepath.Join(h.repo.worktree, relative)
	}
	if !sameOrganicDirectory(relative, canonical) {
		t.Fatalf("relative and absolute common-dir forms denote different repositories: %q vs %q", relative, canonical)
	}

	viaFlag, err := organicGitOutput(context.Background(), h.repo.worktree, "rev-parse", "--absolute-git-dir")
	if err != nil {
		t.Fatal(err)
	}
	if !sameOrganicDirectory(viaFlag, canonical) {
		t.Fatalf("git -C form denotes a different repository: %q vs %q", viaFlag, canonical)
	}

	alias := filepath.Join(t.TempDir(), "alias")
	if err := os.Symlink(h.repo.worktree, alias); err != nil {
		t.Skipf("directory aliases are unavailable: %v", err)
	}
	viaAlias, err := organicGitOutput(context.Background(), alias, "rev-parse", "--absolute-git-dir")
	if err != nil {
		t.Fatal(err)
	}
	if !sameOrganicDirectory(viaAlias, canonical) {
		t.Fatalf("aliased worktree denotes a different repository: %q vs %q", viaAlias, canonical)
	}

	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, []byte("not a directory"), 0o600); err != nil {
		t.Fatal(err)
	}
	if sameOrganicDirectory(file, canonical) {
		t.Fatal("a regular file was accepted as the repository directory")
	}
}

func TestOrganicReviewTierIsSelectedByEvidenceNotSize(t *testing.T) {
	t.Parallel()
	rows := []struct {
		name     string
		files    map[string]string
		risk     string
		lenses   int
		prompt   bool
		minLines int
	}{
		{
			name:  "tier 0 passive documentation",
			files: map[string]string{"docs/note.md": organicLines("documentation line", 12)},
			risk:  organicRiskLow,
		},
		{
			name:     "tier 0 large passive documentation",
			files:    map[string]string{"docs/handbook.md": organicLines("handbook line", 2000)},
			risk:     organicRiskLow,
			minLines: 2000,
		},
		{
			name:   "tier 1 ordinary source",
			files:  map[string]string{"internal/feature/flag.go": "package feature\n\nfunc Enabled() bool { return true }\n"},
			risk:   organicRiskMedium,
			lenses: 1,
			prompt: true,
		},
		{
			name:     "tier 1 large mechanical source",
			files:    organicMechanicalFiles(12, 100),
			risk:     organicRiskMedium,
			lenses:   1,
			prompt:   true,
			minLines: 1200,
		},
		{
			name:   "tier 2 authorization hot path",
			files:  map[string]string{"internal/auth/session.go": "package auth\n\nfunc Session() bool { return true }\n"},
			risk:   organicRiskHigh,
			lenses: 4,
			prompt: true,
		},
		{
			name:   "tier 2 shell process source",
			files:  map[string]string{"scripts/deploy.sh": "#!/bin/sh\nset -eu\necho deploy\n"},
			risk:   organicRiskHigh,
			lenses: 4,
			prompt: true,
		},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			t.Parallel()
			h := newOrganicHarness(t)
			h.writeFiles(row.files)
			started, stderr := h.startReview("organic-tier")
			if started.RiskLevel != row.risk || len(started.SelectedLenses) != row.lenses {
				t.Fatalf("tier = %q with %d lenses, want %q with %d", started.RiskLevel, len(started.SelectedLenses), row.risk, row.lenses)
			}
			if started.LensesRequired != (row.lenses > 0) {
				t.Fatalf("lenses_required = %t for %d selected lenses", started.LensesRequired, len(started.SelectedLenses))
			}
			if row.minLines > 0 && started.ChangedLines < row.minLines {
				t.Fatalf("changed lines = %d, want at least %d for the volume claim to mean anything", started.ChangedLines, row.minLines)
			}
			if prompted := strings.TrimSpace(stderr) != ""; prompted != row.prompt {
				t.Fatalf("consent prompt emitted = %t, want %t; stderr:\n%s", prompted, row.prompt, stderr)
			}
			if finalized := h.approveReview("organic-tier", started); finalized.State != organicStateApproved {
				t.Fatalf("tier %q did not reach approved terminal burn: %#v", row.risk, finalized)
			}
			h.assertNoSDDArtifacts()
		})
	}
}

func TestOrganicImplementationRoutesReachDelivery(t *testing.T) {
	t.Parallel()
	rows := []struct {
		name, role, marker, path, body string
	}{
		{
			name: "direct inline", role: organicActorRoleDirect, marker: organicDirectActorMarker,
			path: "docs/direct-note.md", body: organicLines("direct implementation line", 10),
		},
		{
			name: "delegated direct", role: organicActorRoleDelegated, marker: organicDelegatedActorMarker,
			path: "docs/delegated-note.md", body: organicLines("delegated implementation line", 10),
		},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			t.Parallel()
			h := newOrganicHarness(t)
			base := h.repo.baseRevision
			h.runActor(row.role, row.path, row.body, "docs: add an organic note", row.marker)
			if h.git("rev-parse", "HEAD") == base {
				t.Fatal("the actor never created a candidate commit")
			}

			lineage := "organic-" + strings.ReplaceAll(row.name, " ", "-")
			started, _ := h.startReview(lineage, "--base-ref", "origin/main")
			if finalized := h.approveReview(lineage, started); finalized.State != organicStateApproved {
				t.Fatalf("%s route did not approve its candidate: %#v", row.name, finalized)
			}
			h.assertInvalidatedUnmanagedGate(h.gate("pre-push"))
			h.pushWithLease(base)
			h.assertRemoteBlob(row.path, row.body)
			h.assertOnlyMainRef()
			h.assertStaleLeaseIsRejected(base)
			h.assertNoSDDArtifacts()
		})
	}
}

func TestOrganicDirectRouteCreatesNoSDDArtifacts(t *testing.T) {
	t.Parallel()
	h := newOrganicHarness(t)
	h.runActor(organicActorRoleDirect, "docs/direct.md", organicLines("direct line", 8), "docs: implement directly", organicDirectActorMarker)
	const lineage = "organic-direct-no-sdd-artifacts"
	started, _ := h.startReview(lineage, "--base-ref", "origin/main")
	if finalized := h.approveReview(lineage, started); finalized.State != organicStateApproved {
		t.Fatalf("direct route did not approve: %#v", finalized)
	}
	h.assertNoSDDArtifacts()
	if _, err := os.Stat(filepath.Join(h.repo.worktree, "openspec")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("declined route created OpenSpec artifacts: %v", err)
	}
}

func TestOrganicBoundedCorrectionAllowsExactlyOne(t *testing.T) {
	t.Parallel()
	const (
		lineage = "organic-correction"
		path    = "internal/feature/limit.go"
	)
	h := newOrganicHarness(t)
	h.writeFiles(map[string]string{path: organicLimitSource()})
	started, _ := h.startReview(lineage)
	if started.RiskLevel != organicRiskMedium || len(started.SelectedLenses) != 1 || started.CorrectionBudget <= 0 {
		t.Fatalf("correction journey needs one consolidated review with a budget: %#v", started)
	}

	stdout, stderr, err := h.captureReviewerResult(lineage, started, 0, k8ReviewerResult{
		Lens: started.SelectedLenses[0],
		Findings: []k8Finding{{
			Location:          "internal/feature/limit.go:5",
			Severity:          "CRITICAL",
			Claim:             "the candidate returns the wrong terminal value",
			ProofRefs:         []string{"a differential test passes on base and fails on the candidate"},
			EvidenceClass:     "deterministic",
			CausalDisposition: "introduced",
		}},
		Evidence: []string{"the focused differential test failed on the candidate"},
	})
	if err != nil {
		t.Fatalf("capture candidate-caused result: %v\n%s", err, stderr)
	}
	var captured organicFinalizeResult
	if err := json.Unmarshal([]byte(stdout), &captured); err != nil {
		t.Fatalf("decode correction-required capture: %v\n%s", err, stdout)
	}
	if captured.Operation != "review/capture-result" || captured.State != organicStateCorrectionRequired {
		t.Fatalf("candidate-caused blocker did not require a correction: %#v", captured)
	}

	status := harnessCorrectionStatus(t, h, lineage)
	next := status.NextTransition
	if next == nil || next.Kind != "collect" || next.ReasonCode != "correction_plan_required" ||
		next.Collect == nil || len(next.Collect.Inputs) != 1 {
		t.Fatalf("correction-required review did not request a bound correction plan: %#v", status)
	}
	input := next.Collect.Inputs[0]
	if input.CaptureOperation != "review.capture-correction-plan" {
		t.Fatalf("correction-plan capture operation = %q", input.CaptureOperation)
	}

	plan := []string{"review", "capture-correction-plan"}
	hasContext := false
	for _, argument := range input.Arguments {
		plan = append(plan, "--"+argument.Name, argument.Value)
		if argument.Name == "repository-context" && argument.Value != "" {
			hasContext = true
		}
	}
	if !hasContext {
		plan = append(plan, "--cwd", h.repo.worktree)
	}
	plan = append(plan, "--correction-lines", "2")

	payload := h.gentle(plan...)
	var planned organicFinalizeResult
	if err := json.Unmarshal(payload, &planned); err != nil {
		t.Fatalf("decode correction plan capture: %v\n%s", err, payload)
	}
	if planned.Operation != "review.capture-correction-plan" || planned.State != organicStateCorrectionRequired {
		t.Fatalf("in-budget correction plan did not retain the correction authority: %#v", planned)
	}
	if _, _, err := h.gentleAllowFailure(plan...); err == nil {
		t.Fatal("a second correction plan was accepted after the one bounded forecast")
	}

	h.writeFiles(map[string]string{"docs/correction-follow-up.md": organicLines("fresh correction follow-up", 3)})
	fresh, _ := h.startReview("organic-correction-fresh")
	h.approveReview("organic-correction-fresh", fresh)
}

// k8CurrentStart follows a provider START transition the way the current v2
// contract describes it, with optional extra arguments.
func k8CurrentStart(h *organicHarness, execute *k8Execute, lineage string, extra ...string) (string, string, error) {
	h.t.Helper()
	args := []string{
		"review", "start", "--cwd", h.repo.worktree, "--contract", k8ReviewContract,
		"--target", execute.argument("target"), "--projection", execute.argument("projection"),
		"--lineage", lineage, "--agent", "claude-code", "--consent", "granted",
	}
	return h.gentleAllowFailure(append(args, extra...)...)
}

func k8RequireNoDefectReports(t *testing.T, h *organicHarness, message string) {
	t.Helper()
	if _, err := os.Stat(h.k8LshPath("defect-reports")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("%s: %v", message, err)
	}
}

func TestOrganicRuntimeCurrentReviewHardening(t *testing.T) {
	t.Run("issue-1666-and-1807-policy-preflight", func(t *testing.T) {
		rows := []struct {
			name   string
			policy func(worktree string) string
		}{
			{name: "missing-policy-file", policy: func(worktree string) string { return filepath.Join(worktree, "missing-policy.json") }},
			{name: "directory-as-policy", policy: func(worktree string) string { return worktree }},
		}
		for _, row := range rows {
			t.Run(row.name, func(t *testing.T) {
				h := newOrganicHarness(t)
				lineage := "organic-current-policy-preflight-" + row.name
				h.writeFiles(map[string]string{"tracked.txt": "policy preflight candidate\n"})
				status := organicProviderStatus(t, h, lineage, "claude-code")
				if status.NextTransition == nil || status.NextTransition.Execute == nil {
					t.Fatalf("provider START transition = %#v", status.NextTransition)
				}
				stdout, stderr, err := k8CurrentStart(h, status.NextTransition.Execute, lineage, "--policy", row.policy(h.repo.worktree))
				if err == nil {
					t.Fatalf("START with unusable policy succeeded\nstdout:\n%s\nstderr:\n%s", stdout, stderr)
				}
				var failure struct {
					Code            string `json:"code"`
					Phase           string `json:"phase"`
					MutationOutcome string `json:"mutation_outcome"`
					Cause           string `json:"cause"`
				}
				if err := json.Unmarshal([]byte(stdout), &failure); err != nil {
					t.Fatalf("decode policy preflight failure: %v\nstdout:\n%s\nstderr:\n%s", err, stdout, stderr)
				}
				if failure.Code != "invalid_request" || failure.Phase != "preflight" || failure.MutationOutcome != "not_started" {
					t.Fatalf("policy preflight failure = %#v, want invalid_request/preflight/not_started", failure)
				}
				if !strings.Contains(failure.Cause, "read facade review policy") {
					t.Fatalf("policy preflight cause = %q, want wrapped policy read", failure.Cause)
				}
				k8RequireNoDefectReports(t, h, "policy preflight created a defect-report entry")
			})
		}
	})

	t.Run("issue-1832-disabled-no-upstream", func(t *testing.T) {
		h := newOrganicHarness(t)
		h.git("remote", "remove", "origin")
		h.disableReview()
		gate := h.gate("pre-push")
		if gate.Delivery != "disabled/unmanaged" {
			t.Fatalf("disabled pre-push without upstream = %#v, want disabled/unmanaged", gate)
		}
		if gate.Allowed || gate.Result == organicGateAllow {
			t.Fatalf("disabled pre-push without upstream fabricated an allow result: %#v", gate)
		}
		if gate.Context.Denial != nil {
			t.Fatalf("disabled pre-push without upstream leaked a denial: %#v", gate)
		}
	})

	t.Run("issue-1812-target-shape", func(t *testing.T) {
		h := newOrganicHarness(t)
		h.writeFiles(map[string]string{"tracked.txt": organicLines("staged candidate", 4)})
		h.git("add", "--", "tracked.txt")
		base := h.git("rev-parse", "HEAD")
		stdout, stderr, err := h.gentleAllowFailure("review", "start", "--cwd", h.repo.worktree,
			"--projection", "staged", "--base-ref", base, "--committed-only")
		if err == nil {
			t.Fatalf("staged base-diff START unexpectedly succeeded\nstdout:\n%s\nstderr:\n%s", stdout, stderr)
		}
		if strings.Contains(stderr, "intent is ambiguous") ||
			!k8Contains(stderr, "candidate has no pending changes", "--base-ref <commit>") {
			t.Fatalf("staged base-diff continuation = %q", stderr)
		}
	})

	t.Run("issue-1771-unborn-status-and-start", func(t *testing.T) {
		h := newOrganicHarnessForWorktree(t, initOrganicCurrentUnbornRepository(t))
		h.writeFiles(map[string]string{"candidate.txt": organicLines("unborn selector-free candidate", 4)})
		h.git("add", "--", "candidate.txt")
		status := organicProviderStatus(t, h, "", "claude-code")
		if status.TargetIdentity == "" || status.NextTransition == nil || status.NextTransition.Execute == nil {
			t.Fatalf("selector-free unborn STATUS = %#v, want target identity and START transition", status)
		}
		execute := status.NextTransition.Execute
		stdout, stderr, err := k8CurrentStart(h, execute, "organic-current-unborn")
		if err != nil {
			t.Fatalf("unborn START: %v\nstdout:\n%s\nstderr:\n%s", err, stdout, stderr)
		}
		var started organicStartResult
		if err := json.Unmarshal([]byte(stdout), &started); err != nil {
			t.Fatalf("decode unborn START: %v\n%s", err, stdout)
		}
		identity, transition := k8TargetIdentity(started), execute.argument("target")
		if identity == "" || identity != status.TargetIdentity || identity != transition {
			t.Fatalf("unborn target identities: status=%q transition=%q start=%q", status.TargetIdentity, transition, identity)
		}
	})

	t.Run("selector-free-status-is-silent", func(t *testing.T) {
		h := newOrganicHarness(t)
		h.writeFiles(map[string]string{"tracked.txt": "selector-free status base\n"})
		h.git("add", "-A")
		h.git("commit", "-qm", "selector-free status base")
		h.writeFiles(map[string]string{"tracked.txt": "selector-free status current\n"})

		statusArgs := []string{"review", "status", "--cwd", h.repo.worktree, "--contract", k8ReviewContract,
			"--agent", "claude-code", "--next-transition"}
		cases := []struct {
			label, kind, reason string
			extra               []string
		}{
			{label: "fresh", kind: "execute", reason: "fresh_target_ready"},
			{
				label: "staged-overlay", kind: "stop", reason: "staged_workspace_overlay_recovery_unavailable",
				extra: []string{"--workspace-overlay", "--projection", "staged", "--base-ref", "HEAD"},
			},
		}
		for _, c := range cases {
			stdout, stderr, err := h.gentleAllowFailure(append(statusArgs[:len(statusArgs):len(statusArgs)], c.extra...)...)
			if err != nil {
				t.Fatalf("%s selector-free STATUS: %v\nstdout:\n%s\nstderr:\n%s", c.label, err, stdout, stderr)
			}
			var status k8ProviderStatus
			if err := json.Unmarshal([]byte(stdout), &status); err != nil {
				t.Fatalf("decode %s selector-free STATUS: %v\n%s", c.label, err, stdout)
			}
			if next := status.NextTransition; next == nil || next.Kind != c.kind || next.ReasonCode != c.reason {
				t.Fatalf("%s selector-free transition = %#v", c.label, status.NextTransition)
			}
			if stderr != "" {
				t.Fatalf("%s selector-free STATUS wrote stderr: %q", c.label, stderr)
			}
		}
	})

	t.Run("occupied-reviewer-slot-has-no-report", func(t *testing.T) {
		h := newOrganicHarness(t)
		const lineage = "organic-current-occupied-slot"
		h.writeFiles(map[string]string{"internal/auth/session.go": "package auth\n\nfunc Session() bool { return true }\n"})
		status := organicProviderStatus(t, h, lineage, "claude-code")
		if status.NextTransition == nil || status.NextTransition.Execute == nil {
			t.Fatalf("high-risk START transition = %#v", status.NextTransition)
		}
		stdout, stderr, err := k8CurrentStart(h, status.NextTransition.Execute, lineage)
		if err != nil {
			t.Fatalf("high-risk START: %v\nstdout:\n%s\nstderr:\n%s", err, stdout, stderr)
		}
		var started organicStartResult
		if err := json.Unmarshal([]byte(stdout), &started); err != nil {
			t.Fatalf("decode high-risk START: %v\n%s", err, stdout)
		}
		if started.RiskLevel != organicRiskHigh || len(started.SelectedLenses) != 4 {
			t.Fatalf("occupied-slot fixture = %#v, want high-risk four-lens review", started)
		}

		first := k8ReviewerResult{Lens: started.SelectedLenses[0], Findings: []k8Finding{}, Evidence: []string{"first reviewer evidence"}}
		stdout, stderr, err = h.captureReviewerResult(lineage, started, 0, first)
		if err != nil {
			t.Fatalf("first high-risk capture: %v\nstderr:\n%s", err, stderr)
		}
		var captured struct {
			State string `json:"state"`
		}
		if err := json.Unmarshal([]byte(stdout), &captured); err != nil {
			t.Fatalf("decode first high-risk capture: %v\n%s", err, stdout)
		}
		if captured.State == organicStateApproved || captured.State == organicStateCorrectionRequired {
			t.Fatalf("first high-risk capture was terminal: %#v", captured)
		}

		second := first
		second.Evidence = []string{"second reviewer evidence"}
		if _, stderr, err = h.captureReviewerResult(lineage, started, 0, second); err == nil {
			t.Fatal("differing result replaced an occupied reviewer slot")
		}
		if !k8Contains(stderr, "reviewer_result_slot_occupied",
			"lsh review status --cwd <repo> --contract lsh.review-integration/v2 --next-transition",
			"authoritative continuation") {
			t.Fatalf("occupied-slot continuation = %q", stderr)
		}
		for _, forbidden := range []string{"retry", "review dispose-result", "review preserve-result"} {
			if strings.Contains(stderr, forbidden) {
				t.Fatalf("occupied-slot continuation advertised %q: %q", forbidden, stderr)
			}
		}

		after := organicProviderStatus(t, h, lineage, "claude-code")
		if next := after.NextTransition; next == nil || next.Kind != "collect" || next.ReasonCode != "reviewer_results_required" {
			t.Fatalf("occupied-slot STATUS continuation = %#v", after.NextTransition)
		}
		k8RequireNoDefectReports(t, h, "occupied-slot conflict created a defect-report entry")
	})
}
