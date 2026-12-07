package main

import (
	"fmt"
	"path/filepath"
	"strings"
)

// Journey j94 (#2031): once an escalated review's target changes bytes and
// delivery scope, STATUS must negotiate a maintainer recovery authorization
// before any delivery-scope matching.

const issue2031EscalatedPredecessor = "issue-2031-escalated-predecessor"

const (
	b8Issue2031Successor = "issue-2031-escalated-successor"
	b8Issue2031Actor     = "bench-maintainer"
	b8Issue2031Reason    = "authorize corrected escalated target with expanded delivery scope"
)

func issue2031Journeys() []Journey {
	return []Journey{{
		ID:     "j94-escalated-changed-scope-negotiates-recovery",
		Title:  "Escalated changed target: expanded scope negotiates recovery authorization",
		Source: "issue #2031: changed-target recovery must precede delivery-scope matching",
		Review: reviewOptedIn,
		Steps: []Step{
			{Name: "fixture: repository", Fixture: baseRepo},
			{Name: "fixture: stage high-risk candidate", Fixture: stageAuthCode},
			{Name: "start high-risk review", Requires: startNamedCapability, Args: productArgs("review", "start", "--lineage", issue2031EscalatedPredecessor)},
			{Name: "capture every review lens", Requires: captureResultCapability, Composite: captureAllLenses},
			{Name: "finalize captured review results", Requires: finalizeResultsCapability,
				Args: productArgs("review", "finalize", "--lineage", issue2031EscalatedPredecessor, "--captured-results=true")},
			{Name: "finalize failed verification", Requires: finalizeFailedCapability, Composite: finalizeAsFailedVerification},
			{Name: "fixture: change candidate bytes and delivery scope", Fixture: stageIssue2031RecoveryTarget},
			{Name: "negotiate and execute escalated recovery authorization", Requires: statusCapability, Composite: negotiateIssue2031Recovery},
		},
	}}
}

// stageIssue2031RecoveryTarget stages different session bytes plus a second
// delivery path.
func stageIssue2031RecoveryTarget(sandbox *Sandbox) error {
	files := [][2]string{
		{"internal/auth/session.go", "package auth\n\nfunc CheckToken(token string) bool {\n\treturn len(token) >= 16\n}\n"},
		{"docs/recovery.md", "# Recovery scope\n"},
	}
	for _, file := range files {
		if err := sandbox.write(filepath.Join(sandbox.Repo, file[0]), file[1]); err != nil {
			return err
		}
	}
	return sandbox.git(sandbox.Repo, "add", files[0][0], files[1][0])
}

// b8Issue2031Authorization renders the maintainer recovery authorization for
// the predecessor's revision and target.
func b8Issue2031Authorization(revision, target string) string {
	return strings.Join([]string{
		"lsh.review-recovery-authorization/v1",
		"predecessor_lineage=" + issue2031EscalatedPredecessor,
		"predecessor_revision=" + revision,
		"target_identity=" + target,
		"successor_lineage=" + b8Issue2031Successor,
		"actor=" + b8Issue2031Actor,
		"reason=" + b8Issue2031Reason,
	}, "\n")
}

func negotiateIssue2031Recovery(r *journeyRun) error {
	tree, err := gitOut(r.sandbox, r.sandbox.Repo, "write-tree")
	if err != nil {
		return fmt.Errorf("derive staged issue #2031 recovery tree: %w", err)
	}
	escalated, err := readStatusFor(r, "--lineage", issue2031EscalatedPredecessor)
	if err != nil {
		return err
	}
	revision, target := escalated.Authority.Revision, escalated.TargetIdentity
	if tree == "" || revision == "" || target == "" {
		return fmt.Errorf("escalated changed-scope recovery anchors = tree=%q revision=%q target=%q, want non-empty", tree, revision, target)
	}
	paths := escalated.Projection.Paths
	next := escalated.NextTransition
	if escalated.Authority.LineageID != issue2031EscalatedPredecessor || escalated.Authority.State != "escalated" ||
		escalated.Projection.CurrentCandidateTree != tree ||
		len(paths) != 2 || paths[0] != "docs/recovery.md" || paths[1] != "internal/auth/session.go" ||
		next.Kind != "collect" || next.ReasonCode != "recovery_authorization_required" || len(next.Collect.Inputs) != 1 {
		return fmt.Errorf("escalated changed-scope status = %+v", escalated)
	}
	input := next.Collect.Inputs[0]
	if input.CaptureOperation != "external.authorize_recovery" ||
		escalated.argument("lineage") != issue2031EscalatedPredecessor ||
		escalated.argument("expected-revision") != revision ||
		escalated.argument("target") != target ||
		escalated.argument("disposition") != "escalated" {
		return fmt.Errorf("escalated recovery collection = %+v", input)
	}

	authorization := b8Issue2031Authorization(revision, target)
	continuation, err := readStatusFor(r, "--lineage", issue2031EscalatedPredecessor,
		"--recovery-successor-lineage", b8Issue2031Successor,
		"--recovery-reason", b8Issue2031Reason,
		"--recovery-actor", b8Issue2031Actor,
		"--recovery-authorization", authorization)
	if err != nil || continuation.NextTransition.Kind != "execute" || continuation.NextTransition.Execute.Operation != "review.recover" {
		return fmt.Errorf("authorized escalated recovery continuation = %+v, %v", continuation.NextTransition, err)
	}
	if continuation.Authority.Revision != revision || continuation.TargetIdentity != target ||
		continuation.executeArgument("predecessor-lineage") != issue2031EscalatedPredecessor ||
		continuation.executeArgument("expected-predecessor-revision") != revision ||
		continuation.executeArgument("successor-lineage") != b8Issue2031Successor ||
		continuation.executeArgument("disposition") != "escalated" ||
		continuation.executeArgument("maintainer-authorization") != authorization {
		return fmt.Errorf("authorized escalated recovery binding = %+v", continuation.NextTransition.Execute)
	}

	observation, err := runPrintedTransition(r, continuation)
	if err != nil {
		return err
	}
	operation, err := decodeWaveOperation(observation, "escalated changed-scope recovery")
	if err != nil || operation.LineageID != b8Issue2031Successor || operation.State != "reviewing" || operation.TargetIdentity != target {
		return fmt.Errorf("escalated recovery successor = %+v, %v", operation, err)
	}

	successor, err := readStatusFor(r, "--lineage", b8Issue2031Successor)
	if err != nil || successor.Authority.LineageID != b8Issue2031Successor || successor.Authority.State != "reviewing" || successor.TargetIdentity != target {
		return fmt.Errorf("escalated recovery successor status = %+v, %v", successor, err)
	}
	return nil
}
