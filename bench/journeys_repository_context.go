package main

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
)

// Journey j104 (#3797): the opaque rctx2 repository-context handle that START
// issues stays identical across fresh STATUS processes, never carries a
// filesystem path, and a foreign handle is refused without disturbing it.

// repositoryContextReference is the repository_context object START and
// STATUS print.
type repositoryContextReference struct {
	Capability     string `json:"capability"`
	Handle         string `json:"handle"`
	Revision       string `json:"revision"`
	TargetIdentity string `json:"target_identity"`
}

type repositoryContextStart struct {
	LineageID         string                     `json:"lineage_id"`
	RepositoryContext repositoryContextReference `json:"repository_context"`
}

type repositoryContextStatus struct {
	Authority struct {
		LineageID string `json:"lineage_id"`
		Revision  string `json:"revision"`
	} `json:"authority"`
	TargetIdentity    string                      `json:"target_identity"`
	RepositoryContext *repositoryContextReference `json:"repository_context"`
}

// b8ForeignRepositoryContext is the invented handle the journey offers; its
// uppercase digest is not canonical.
var b8ForeignRepositoryContext = "rctx2_" + strings.Repeat("A", 64)

func repositoryContextJourneys() []Journey {
	return []Journey{{
		ID:     "j104-repository-context-survives-fresh-process",
		Title:  "#3797: opaque rctx2 digest preserves target, repository/worktree, and subject integrity across fresh START and STATUS processes",
		Source: "issue #3797: active rctx2 is an opaque authority-derived digest across fresh processes, carrying no filesystem path; rctx1 locators remain historical read-only only",
		Review: reviewOptedIn,
		Steps: []Step{
			{Name: "fixture: repository", Fixture: baseRepo},
			{Name: "fixture: staged ordinary-code candidate", Fixture: stageOrdinaryCode},
			{Name: "drive fresh START, exact active-lineage STATUS retries, and foreign-handle refusal", Requires: frozenLineageStatusCapability, Composite: driveRepositoryContextFreshProcesses},
		},
	}}
}

// assertOpaqueRepositoryContext requires handle to be rctx2_ followed by a
// canonical lowercase sha256 digest that is not structured data and does not
// contain any of secrets.
func assertOpaqueRepositoryContext(handle string, secrets ...string) error {
	digest, ok := strings.CutPrefix(handle, "rctx2_")
	if !ok {
		return fmt.Errorf("repository context is not an rctx2 handle: %q", handle)
	}
	decoded, err := hex.DecodeString(digest)
	if err != nil || len(decoded) != 32 {
		return fmt.Errorf("rctx2 handle is not a bare sha256 digest: %q", handle)
	}
	if digest != strings.ToLower(digest) {
		return fmt.Errorf("rctx2 handle is not canonical lowercase hex: %q", handle)
	}
	if json.Valid(decoded) {
		return fmt.Errorf("rctx2 handle decodes to structured data: %q", handle)
	}
	for _, secret := range secrets {
		if secret != "" && strings.Contains(handle, secret) {
			return fmt.Errorf("rctx2 handle is not opaque: %q leaks %q", handle, secret)
		}
	}
	return nil
}

// leaksRepositoryPath reports whether output names repo, plainly or with its
// backslashes JSON-escaped.
func leaksRepositoryPath(output, repo string) bool {
	return strings.Contains(output, repo) || strings.Contains(output, strings.ReplaceAll(repo, `\`, `\\`))
}

// decodeRepositoryContextObservation decodes a successful invocation's
// trimmed stdout into value. The run is not used.
func decodeRepositoryContextObservation(r *journeyRun, observation Observation, value any, label string) error {
	if observation.ExitCode != 0 {
		return fmt.Errorf("%s exited %d: %s", label, observation.ExitCode, firstLine(observation.Stderr))
	}
	if err := json.Unmarshal([]byte(strings.TrimSpace(observation.Stdout)), value); err != nil {
		return fmt.Errorf("parse %s: %v", label, err)
	}
	return nil
}

// b8ReadContextStatus runs one fresh STATUS process for lineage and decodes
// its repository-context view.
func b8ReadContextStatus(r *journeyRun, lineage, label string) (Observation, repositoryContextStatus, error) {
	var status repositoryContextStatus
	observation := r.run(productArgsFor(r, "review", "status", "--contract", reviewContractV2, "--lineage", lineage, "--next-transition"), false)
	err := decodeRepositoryContextObservation(r, observation, &status, label)
	return observation, status, err
}

func driveRepositoryContextFreshProcesses(r *journeyRun) error {
	negotiated, err := readStatusForContract(r, reviewContractV2)
	if err != nil {
		return err
	}
	if negotiated.NextTransition.Kind != "execute" || negotiated.NextTransition.Execute.Operation != "review.start" {
		return fmt.Errorf("repository-context START transition = %+v", negotiated.NextTransition)
	}
	argv, err := printedCommandArguments(negotiated.NextTransition.Execute.Command)
	if err != nil {
		return err
	}
	for index, word := range argv {
		if word == "--consent=relay" {
			argv[index] = "--consent=granted"
		}
	}
	startObservation := r.run(argv, false)
	var start repositoryContextStart
	if err := decodeRepositoryContextObservation(r, startObservation, &start, "START"); err != nil {
		return err
	}
	context := start.RepositoryContext
	lineage := start.LineageID
	if lineage == "" || context.Capability != "review.opaque_repository_context" || !strings.HasPrefix(context.Handle, "rctx2_") ||
		context.Revision == "" || context.TargetIdentity == "" {
		return fmt.Errorf("START repository context = %+v, lineage=%q", context, lineage)
	}
	if err := assertOpaqueRepositoryContext(context.Handle, r.sandbox.Repo, r.sandbox.Home); err != nil {
		return err
	}
	if leaksRepositoryPath(startObservation.Stdout, r.sandbox.Repo) {
		return fmt.Errorf("START leaked repository path in its public envelope")
	}

	var envelope statusEnvelope
	for attempt := 1; attempt <= 2; attempt++ {
		observation, status, err := b8ReadContextStatus(r, lineage, fmt.Sprintf("STATUS retry %d", attempt))
		if err != nil {
			return err
		}
		if status.RepositoryContext == nil || *status.RepositoryContext != context ||
			status.Authority.LineageID != lineage || status.Authority.Revision == "" ||
			status.TargetIdentity != context.TargetIdentity {
			return fmt.Errorf("STATUS retry %d changed repository context: authority=%+v context=%+v", attempt, status.Authority, status.RepositoryContext)
		}
		if leaksRepositoryPath(observation.Stdout, r.sandbox.Repo) {
			return fmt.Errorf("STATUS retry %d leaked repository path in its public envelope", attempt)
		}
		envelope = statusEnvelope{}
		if err := json.Unmarshal([]byte(strings.TrimSpace(observation.Stdout)), &envelope); err != nil {
			return fmt.Errorf("parse STATUS capture binding: %v", err)
		}
	}

	next := envelope.NextTransition
	preserved := next.Kind == "collect" && len(next.Collect.Inputs) == 1 &&
		envelope.Authority.LineageID == lineage &&
		envelope.TargetIdentity == context.TargetIdentity &&
		envelope.argument("lineage") == lineage &&
		envelope.argument("target") == context.TargetIdentity &&
		envelope.argument("expected-revision") == context.Revision &&
		envelope.argument("repository-context") == context.Handle &&
		next.Collect.Inputs[0].ArtifactSubject.SubjectHash != ""
	if !preserved {
		return fmt.Errorf("STATUS did not preserve target, repository/worktree context, and subject binding: %+v", envelope)
	}

	payload, err := synthesizeReviewerResult(next.Collect.Inputs[0].ArtifactSubject.SubjectHash, envelope.paths())
	if err != nil {
		return err
	}
	input, err := writeScratch(r.sandbox, "foreign-context-reviewer.json", payload)
	if err != nil {
		return err
	}
	refusal := r.run([]string{"review", "capture-result",
		"--lineage", envelope.argument("lineage"),
		"--target", envelope.argument("target"),
		"--expected-revision", envelope.argument("expected-revision"),
		"--lens", envelope.argument("lens"),
		"--order", envelope.argument("order"),
		"--repository-context", b8ForeignRepositoryContext,
		"--input", input,
	}, false)
	if refusal.ExitCode == 0 || !strings.Contains(refusal.Stderr, "repository context") {
		return fmt.Errorf("foreign repository context was not rejected: exit=%d stderr=%q", refusal.ExitCode, firstLine(refusal.Stderr))
	}

	_, settled, err := b8ReadContextStatus(r, lineage, "STATUS after foreign handle")
	if err != nil {
		return err
	}
	if settled.RepositoryContext == nil || *settled.RepositoryContext != context {
		return fmt.Errorf("foreign-handle refusal changed repository context: %+v", settled.RepositoryContext)
	}
	return nil
}
