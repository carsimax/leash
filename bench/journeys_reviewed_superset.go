package main

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
)

// Journeys j82 and j83: an approved receipt over a two-commit feature
// candidate must authorize an outgoing subset at pre-push, and a pre-PR
// validation against an advertised main that moved on a disjoint path.

const (
	reviewedSupersetJourneyID           = "j82-reviewed-superset-pre-push-allows-unpublished-subset"
	reviewedSupersetMovingBaseJourneyID = "j83-pre-pr-moving-advertised-base-binds-merge-base"
	reviewedSupersetLineage             = "reviewed-superset-pre-push"
	reviewedSupersetPathA               = "docs/reviewed-a.md"
	reviewedSupersetPathB               = "docs/reviewed-b.md"
	reviewedSupersetBaseAdvancePath     = "docs/disjoint-base-advance.md"
)

var reviewedSupersetFinalizeCapability = &Capability{
	Verb:  []string{"review", "finalize"},
	Flags: []string{"--cwd", "--lineage"},
}

// reviewedSupersetStatus is the slice of a STATUS envelope the receipt proofs
// read.
type reviewedSupersetStatus struct {
	Authority *struct {
		LineageID string `json:"lineage_id"`
		State     string `json:"state"`
	} `json:"authority"`
	Receipt struct {
		Status   string `json:"status"`
		Identity string `json:"identity"`
	} `json:"receipt"`
	Projection struct {
		BaseTree             string   `json:"base_tree"`
		CurrentCandidateTree string   `json:"current_candidate_tree"`
		PathsDigest          string   `json:"paths_digest"`
		Paths                []string `json:"paths"`
	} `json:"projection"`
}

// b8SupersetKey names a Scratch slot of the j82/j83 fixtures.
func b8SupersetKey(name string) string {
	return "reviewed-superset-" + name
}

func reviewedSupersetJourneys() []Journey {
	finalize := productArgs("review", "finalize", "--lineage", reviewedSupersetLineage)
	fixture := Step{Name: "fixture: feature tracks origin and commits reviewed paths A and B", Fixture: reviewedSupersetFixture}
	return []Journey{
		{
			ID:     reviewedSupersetJourneyID,
			Title:  "Approved full receipt: pre-push allows the unpublished reviewed subset",
			Source: "#2127 ratified content-addressed authorization: an outgoing subset of the exact approved candidate remains authorized",
			Review: reviewOptedIn,
			Steps: []Step{
				fixture,
				{Name: "negotiate and execute review start for the full candidate against main", Requires: statusCapability, Composite: startReviewedSupersetBaseDiff},
				{Name: "review finalize the full candidate", Requires: reviewedSupersetFinalizeCapability, Args: finalize},
				{Name: "native status proves the approved receipt covers the exact full candidate and paths A and B", Requires: statusCapability, Composite: proveReviewedSupersetReceipt},
				{Name: "fixture: publish only reviewed prefix A and prove B remains unpublished", Fixture: publishReviewedPrefix},
				{Name: "pre-push allows the one-path unpublished subset B", Requires: validateCapability, Args: productArgs("review", "validate", "--gate", "pre-push"), After: requireReviewedSupersetPrePushAllow},
			},
		},
		{
			ID:     reviewedSupersetMovingBaseJourneyID,
			Title:  "Approved feature receipt: pre-PR binds the merge-base after advertised main advances",
			Source: "#2127 R2 ratified content proof: an advertised ref is a publication boundary, while the unique merge-base binds candidate comparison",
			Review: reviewOptedIn,
			Steps: []Step{
				fixture,
				{Name: "negotiate and execute review start for the full feature candidate", Requires: statusCapability, Composite: startReviewedSupersetBaseDiff},
				{Name: "review finalize the full feature candidate", Requires: reviewedSupersetFinalizeCapability, Args: finalize},
				{Name: "fixture: sibling clone advances advertised main on a disjoint path and feature fetches it", Fixture: advanceReviewedSupersetAdvertisedMain},
				{Name: "negotiated pre-PR STATUS executes its exact printed validation for origin/main", Requires: statusCapability, Composite: executeReviewedSupersetMovingBaseTransition},
				{Name: "unqualified pre-PR validation against origin/main allows the approved feature candidate", Requires: validateCapability,
					Args: productArgs("review", "validate", "--gate", "pre-pr", "--base-ref", "origin/main"), After: requireReviewedSupersetPrePRAllow},
			},
		},
	}
}

// reviewedSupersetFixture puts a feature branch that tracks origin/feature at
// the base, then commits path A (the prefix) and path B on it.
func reviewedSupersetFixture(sandbox *Sandbox) error {
	if err := baseRepoWithRemote(sandbox); err != nil {
		return err
	}
	repo := sandbox.Repo
	if err := sandbox.git(repo, "checkout", "-q", "-b", "feature"); err != nil {
		return err
	}
	if err := sandbox.git(repo, "push", "-q", "-u", "origin", "feature"); err != nil {
		return err
	}
	upstream, err := gitOut(sandbox, repo, "rev-parse", "--abbrev-ref", "@{upstream}")
	if err != nil {
		return err
	}
	if upstream != "origin/feature" {
		return fmt.Errorf("fixture feature upstream = %q, want origin/feature", upstream)
	}
	if sandbox.Scratch == nil {
		sandbox.Scratch = map[string]string{}
	}
	if err := b8StoreGit(sandbox, b8SupersetKey("base"), "rev-parse", "HEAD"); err != nil {
		return err
	}
	if err := b8StoreGit(sandbox, b8SupersetKey("base-tree"), "rev-parse", "HEAD^{tree}"); err != nil {
		return err
	}
	if err := sandbox.write(filepath.Join(repo, reviewedSupersetPathA), "# reviewed A\n\nFirst reviewed path.\n"); err != nil {
		return err
	}
	if err := sandbox.write(filepath.Join(repo, reviewedSupersetPathB), "# reviewed B\n\nSecond reviewed path.\n"); err != nil {
		return err
	}
	if err := sandbox.git(repo, "add", "--", reviewedSupersetPathA); err != nil {
		return err
	}
	if err := sandbox.git(repo, "commit", "-qm", "docs: reviewed A"); err != nil {
		return err
	}
	if err := b8StoreGit(sandbox, b8SupersetKey("prefix"), "rev-parse", "HEAD"); err != nil {
		return err
	}
	if err := sandbox.git(repo, "add", "--", reviewedSupersetPathB); err != nil {
		return err
	}
	if err := sandbox.git(repo, "commit", "-qm", "docs: reviewed B"); err != nil {
		return err
	}
	paths, err := gitOut(sandbox, repo, "diff", "--name-only", sandbox.Scratch[b8SupersetKey("base")]+"..HEAD")
	if err != nil {
		return err
	}
	if paths != reviewedSupersetPathA+"\n"+reviewedSupersetPathB {
		return fmt.Errorf("fixture candidate paths = %q, want {%s,%s}", paths, reviewedSupersetPathA, reviewedSupersetPathB)
	}
	return b8StoreGit(sandbox, b8SupersetKey("tree"), "write-tree")
}

// b8StoreGit runs git in Repo and stores its trimmed output under key.
func b8StoreGit(sandbox *Sandbox, key string, args ...string) error {
	value, err := gitOut(sandbox, sandbox.Repo, args...)
	if err != nil {
		return err
	}
	sandbox.Scratch[key] = value
	return nil
}

// publishReviewedPrefix pushes only commit A to origin/feature and proves
// that B alone stays outgoing on an unchanged, clean candidate.
func publishReviewedPrefix(sandbox *Sandbox) error {
	repo := sandbox.Repo
	prefix := sandbox.Scratch[b8SupersetKey("prefix")]
	if err := sandbox.git(repo, "push", "-q", "origin", prefix+":feature"); err != nil {
		return err
	}
	if err := sandbox.git(repo, "fetch", "-q", "origin", "feature"); err != nil {
		return err
	}
	answers := make([]string, 0, 6)
	for _, args := range [][]string{
		{"rev-parse", "HEAD"},
		{"rev-parse", "HEAD^{tree}"},
		{"rev-parse", "@{upstream}"},
		{"diff", "--name-only", "@{upstream}..HEAD"},
		{"rev-list", "--count", "@{upstream}..HEAD"},
		{"status", "--porcelain"},
	} {
		answer, err := gitOut(sandbox, repo, args...)
		if err != nil {
			return err
		}
		answers = append(answers, answer)
	}
	head, headTree, upstream, outgoing, unpublished, status := answers[0], answers[1], answers[2], answers[3], answers[4], answers[5]
	receiptTree := sandbox.Scratch[b8SupersetKey("tree")]
	if head == prefix || headTree != receiptTree || upstream != prefix || outgoing != reviewedSupersetPathB || unpublished != "1" || status != "" {
		return fmt.Errorf("reviewed-prefix publication proof failed: head=%s prefix=%s head_tree=%s receipt_tree=%s upstream=%s outgoing_paths=%q unpublished=%s status=%q",
			head, prefix, headTree, receiptTree, upstream, outgoing, unpublished, status)
	}
	sandbox.Scratch[b8SupersetKey("head-tree")] = headTree
	sandbox.Scratch[b8SupersetKey("outgoing-paths")] = outgoing
	return nil
}

// advanceReviewedSupersetAdvertisedMain moves origin's main on a disjoint path
// from a sibling clone and fetches it into the untouched feature checkout.
func advanceReviewedSupersetAdvertisedMain(sandbox *Sandbox) error {
	sibling := filepath.Join(sandbox.Root, "main-advance")
	if err := sandbox.git(sandbox.Root, "clone", "-q", "--no-checkout", sandbox.Remote, sibling); err != nil {
		return err
	}
	for _, args := range [][]string{
		{"checkout", "-q", "-B", "main", "origin/main"},
		{"config", "user.email", "bench@example.invalid"},
		{"config", "user.name", "Bench"},
	} {
		if err := sandbox.git(sibling, args...); err != nil {
			return err
		}
	}
	if err := sandbox.write(filepath.Join(sibling, reviewedSupersetBaseAdvancePath), "# Disjoint base advance\n"); err != nil {
		return err
	}
	for _, args := range [][]string{
		{"add", "--", reviewedSupersetBaseAdvancePath},
		{"commit", "-qm", "docs: advance main"},
		{"push", "-q", "origin", "main"},
	} {
		if err := sandbox.git(sibling, args...); err != nil {
			return err
		}
	}
	if err := sandbox.git(sandbox.Repo, "fetch", "-q", "origin", "main"); err != nil {
		return err
	}
	paths, err := gitOut(sandbox, sandbox.Repo, "diff", "--name-only", sandbox.Scratch[b8SupersetKey("base")]+"..origin/main")
	if err != nil {
		return err
	}
	if paths != reviewedSupersetBaseAdvancePath {
		return fmt.Errorf("advertised main paths = %q, want %q", paths, reviewedSupersetBaseAdvancePath)
	}
	return nil
}

func startReviewedSupersetBaseDiff(r *journeyRun) error {
	status, err := readStatusFor(r, "--lineage", reviewedSupersetLineage, "--base-ref", r.sandbox.Scratch[b8SupersetKey("base")])
	if err != nil {
		return err
	}
	if status.NextTransition.Kind != "execute" || status.NextTransition.Execute.Operation != "review.start" {
		return fmt.Errorf("committed reviewed-superset start transition = %+v", status.NextTransition)
	}
	observation, err := runPrintedTransition(r, status)
	if err != nil {
		return err
	}
	if observation.ExitCode != 0 {
		return fmt.Errorf("committed reviewed-superset start exited %d: %s", observation.ExitCode, firstLine(observation.Stderr))
	}
	if err := rememberLineage(r.sandbox, observation); err != nil {
		return err
	}
	if r.sandbox.Lineage != reviewedSupersetLineage {
		return fmt.Errorf("committed reviewed-superset start lineage = %q, want %q", r.sandbox.Lineage, reviewedSupersetLineage)
	}
	return nil
}

func readReviewedSupersetStatus(r *journeyRun) (reviewedSupersetStatus, error) {
	var status reviewedSupersetStatus
	observation := r.run(productArgsFor(r, "review", "status", "--contract", reviewContractV2, "--next-transition",
		"--lineage", reviewedSupersetLineage, "--base-ref", r.sandbox.Scratch[b8SupersetKey("base")]), false)
	if observation.ExitCode != 0 {
		return status, fmt.Errorf("reviewed-superset receipt status exited %d: %s", observation.ExitCode, firstLine(observation.Stderr))
	}
	if err := json.Unmarshal([]byte(strings.TrimSpace(observation.Stdout)), &status); err != nil {
		return status, fmt.Errorf("parse reviewed-superset receipt status: %v (stderr: %s)", err, firstLine(observation.Stderr))
	}
	return status, nil
}

// proveReviewedSupersetReceipt requires the approved receipt of the
// remembered lineage to cover the full candidate and exactly paths A and B.
func proveReviewedSupersetReceipt(r *journeyRun) error {
	status, err := readReviewedSupersetStatus(r)
	if err != nil {
		return err
	}
	scratch := r.sandbox.Scratch
	paths := status.Projection.Paths
	proven := status.Authority != nil &&
		status.Authority.LineageID == r.sandbox.Lineage &&
		status.Authority.State == "approved" &&
		status.Receipt.Status == "present" && status.Receipt.Identity != "" &&
		status.Projection.BaseTree == scratch[b8SupersetKey("base-tree")] &&
		status.Projection.CurrentCandidateTree == scratch[b8SupersetKey("tree")] &&
		status.Projection.PathsDigest != "" &&
		len(paths) == 2 && paths[0] == reviewedSupersetPathA && paths[1] == reviewedSupersetPathB
	if !proven {
		return fmt.Errorf("approved full receipt was not proven: %+v", status)
	}
	return nil
}

// b8DecodeGate decodes a validation result; an undecodable one becomes an
// error worded with the caller's labels.
func b8DecodeGate(observation Observation, exitedLabel, parseLabel string) (waveGateResult, error) {
	var gate waveGateResult
	if err := json.Unmarshal([]byte(strings.TrimSpace(observation.Stdout)), &gate); err != nil {
		if observation.ExitCode != 0 {
			return gate, fmt.Errorf("%s exited %d: %s", exitedLabel, observation.ExitCode, firstLine(observation.Stderr))
		}
		return gate, fmt.Errorf("parse %s result: %v (stderr: %s)", parseLabel, err, firstLine(observation.Stderr))
	}
	return gate, nil
}

// b8GateAllows is the shared decision of both gate checks; the exit code is
// not part of it.
func b8GateAllows(sandbox *Sandbox, gate waveGateResult) bool {
	return gate.Allowed && gate.Result == "allow" && gate.Context.LineageID == sandbox.Lineage
}

func b8GateDenial(gate waveGateResult) (stage, code string) {
	if gate.Context.Denial != nil {
		return gate.Context.Denial.Stage, gate.Context.Denial.Code
	}
	return "", ""
}

func requireReviewedSupersetPrePushAllow(sandbox *Sandbox, observation Observation) error {
	gate, err := b8DecodeGate(observation, "reviewed supersets pre-push", "reviewed-superset pre-push")
	if err != nil {
		return err
	}
	if b8GateAllows(sandbox, gate) {
		return nil
	}
	stage, code := b8GateDenial(gate)
	return fmt.Errorf("reviewed supersets pre-push rejected: exit=%d result=%q allowed=%t receipt_tree=%s local_head_tree=%s receipt_paths={%s,%s} outgoing_paths={%s} denial_stage=%q denial_code=%q gate=%+v; want allow for the monotonic unpublished subset",
		observation.ExitCode, gate.Result, gate.Allowed,
		sandbox.Scratch[b8SupersetKey("tree")], sandbox.Scratch[b8SupersetKey("head-tree")],
		reviewedSupersetPathA, reviewedSupersetPathB, sandbox.Scratch[b8SupersetKey("outgoing-paths")],
		stage, code, gate)
}

func requireReviewedSupersetPrePRAllow(sandbox *Sandbox, observation Observation) error {
	gate, err := b8DecodeGate(observation, "moving-base pre-PR", "moving-base pre-PR")
	if err != nil {
		return err
	}
	if b8GateAllows(sandbox, gate) {
		return nil
	}
	stage, code := b8GateDenial(gate)
	return fmt.Errorf("moving advertised base pre-PR rejected: exit=%d result=%q allowed=%t denial_stage=%q denial_code=%q gate=%+v",
		observation.ExitCode, gate.Result, gate.Allowed, stage, code, gate)
}

// executeReviewedSupersetMovingBaseTransition asks STATUS for pre-PR against
// origin/main and runs the exact validation it prints.
func executeReviewedSupersetMovingBaseTransition(r *journeyRun) error {
	status, err := readStatusFor(r, "--gate", "pre-pr", "--base-ref", "origin/main")
	if err != nil {
		return err
	}
	next := status.NextTransition
	if next.Kind != "execute" || next.Execute.Operation != "review.validate" ||
		status.executeArgument("gate") != "pre-pr" || status.executeArgument("base-ref") != "origin/main" {
		return fmt.Errorf("moving-base pre-PR transition = %+v, want review.validate --gate pre-pr --base-ref origin/main", next)
	}
	observation, err := runPrintedTransition(r, status)
	if err != nil {
		return err
	}
	return requireReviewedSupersetPrePRAllow(r.sandbox, observation)
}
