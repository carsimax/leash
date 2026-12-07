package main

import (
	"fmt"
	"strconv"
	"strings"
)

const compatibilityAxis = "compatibility"

func init() {
	RegisterAxis(Axis{
		Name:     compatibilityAxis,
		Title:    "Non-negotiated, legacy-facing surfaces a real user (or a script, or an old integration) can still reach directly",
		BlackBox: true,
		Properties: []string{
			"Black-box: every journey drives the product's own CLI only, exactly like the core corpus; nothing product-owned is read or written.",
			"Opt-in anyway: the core and every prior axis measure the NEGOTIATED lifecycle exclusively. This axis measures the DIRECT/manual compatibility surfaces the execution contract explicitly keeps alongside it. \"N core journeys\" and \"N plus compatibility\" must never look alike, because the whole point of #2447 is that the two populations are not interchangeable.",
			"cw01 pins the issue #2447 fix: a direct `review start --base-ref ... --committed-only` over a candidate large enough to select a reviewer lens now refuses before creating any lineage, naming the negotiated form. Before the fix (verified by running this exact journey against a pre-fix binary) it exited 0, created a lineage, and no reviewer lens could ever complete it -- the trap the issue reports. The journey also proves the refusal is idempotent (repeating the identical call produces byte-identical output), which is this benchmark's only black-box way to show nothing was persisted on the first attempt.",
			"cw03 proves the surface #2447's fix deliberately leaves open still completes a review end to end: `review capture-result --cwd` (review-ledger-contract.md: \"Capture follows the native transition; opaque handles are cwd-independent and legacy bindings need --cwd\") drives a negotiated-started review through the terminal capture WITHOUT ever supplying --repository-context. This is the direct/manual capture path the execution contract still names as supported, and #3797 makes its final capture expose an exact acknowledgement before burn.",
			"cw04 reproduces issue #2885 at the public direct-route boundary, extracts the exact unbound recovery command from the refusal, and executes it without an agent guess or transport-admission failure.",
			"Surveyed from internal/app/app.go: no hyphenated review verbs remain (`review-resume`, the bundle verbs and `review-validate` were removed with legacy v1). The hyphenated `review-start` and `review-step` verbs no longer exist (legacy v1 is unsupported). The retired `--result` finalize flag no longer exists in the flag set at all (internal/cli/review_facade.go), so it is not a surface a caller can reach and is not a corpus member.",
		},
		Review:   reviewOptedIn,
		Journeys: compatibilityJourneys,
	})
}

// compatibilityJourneys is the compatibility axis: direct, non-negotiated
// review surfaces that a caller can still reach.
func compatibilityJourneys() []Journey {
	journeys := []Journey{
		{
			ID:     "cw01-direct-start-refuses-uncompletable-base-diff",
			Title:  "Direct `review start --base-ref ... --committed-only` over a real candidate refuses up front and names the negotiated exit",
			Source: "issue #2447: the direct route created a lineage no reviewer lens could ever capture a result against, because its own response type never carries repository_context and the negotiated facade never rediscovers a lineage it did not create",
			Review: reviewOptedIn,
			Steps: []Step{
				{Name: "fixture: base commit, feature branch, committed candidate", Fixture: compatBaseDiffCandidate},
				{
					Name:      "direct base-diff start refuses twice, identically, naming the negotiated form",
					Requires:  startCapability,
					Composite: compatDirectBaseDiffRefusesTwice,
				},
			},
		},
		{
			ID:     "cw03-negotiated-start-then-direct-cwd-capture-completes",
			Title:  "#3587: a negotiated-started review closes on the final direct --cwd capture, never touching a repository-context handle",
			Source: "review-ledger-contract.md: \"Capture follows the native transition; opaque handles are cwd-independent and legacy bindings need --cwd\"; #3587 makes that final capture the terminal event for direct/manual callers",
			Review: reviewOptedIn,
			Steps: []Step{
				{Name: "fixture: repo", Fixture: baseRepo},
				{Name: "fixture: stage auth code", Fixture: stageAuthCode},
				{
					Name:      "negotiated review start, run verbatim from next-transition",
					Requires:  statusCapability,
					Composite: executeNextTransitionVerbatim,
				},
				{
					Name:      "capture every lens directly via --cwd, never --repository-context; the last capture closes",
					Requires:  captureResultCapability,
					Composite: compatCaptureAllLensesDirectCwd,
				},
				{
					Name:     "the direct final capture exposes acknowledgement before the negotiated lineage burns",
					Requires: statusCapability,
					Composite: func(r *journeyRun) error {
						return requireAtomicLineageAcknowledged(r, r.sandbox.Lineage)
					},
				},
			},
		},
	}
	return append(journeys, compatibilityRuntimeIdentityJourneys()...)
}

// compatBaseDiffCandidate leaves a base commit on main, recorded in the
// scratch map, and one committed change on a feature branch.
func compatBaseDiffCandidate(sandbox *Sandbox) error {
	if err := baseRepo(sandbox); err != nil {
		return err
	}
	base, err := gitOut(sandbox, sandbox.Repo, "rev-parse", "HEAD")
	if err != nil {
		return err
	}
	if sandbox.Scratch == nil {
		sandbox.Scratch = map[string]string{}
	}
	sandbox.Scratch["compat-base"] = base
	if err := sandbox.git(sandbox.Repo, "checkout", "-q", "-b", "feature/change"); err != nil {
		return err
	}
	source := "package feature\n\nfunc Compute(x int) int {\n\tif x > 10 {\n\t\treturn x * 2\n\t}\n\treturn x + 1\n}\n"
	if err := sandbox.write(sandbox.Repo+"/feature.go", source); err != nil {
		return err
	}
	if err := sandbox.git(sandbox.Repo, "add", "-A"); err != nil {
		return err
	}
	return sandbox.git(sandbox.Repo, "commit", "-qm", "add a method")
}

// compatDirectBaseDiffStartArgs is the direct (non-negotiated) base-diff start.
func compatDirectBaseDiffStartArgs(sandbox *Sandbox) []string {
	return []string{"review", "start", "--cwd", sandbox.Repo, "--base-ref", sandbox.Scratch["compat-base"], "--committed-only=true"}
}

// compatAssertNamedRefusal requires a nonzero exit whose output names a
// runnable lsh command to continue with.
func compatAssertNamedRefusal(observation Observation, what string) error {
	if observation.ExitCode == 0 {
		return fmt.Errorf("%s succeeded, want an up-front refusal: %s", what, observation.Stdout)
	}
	if !HasRunnableCommand(observation.Stdout + "\n" + observation.Stderr) {
		return fmt.Errorf("%s refused but named no runnable `lsh` continuation: stdout=%q stderr=%q", what, observation.Stdout, observation.Stderr)
	}
	return nil
}

// compatAssertNoRepositoryContext fails when a capture passed the
// --repository-context flag in either spelling.
func compatAssertNoRepositoryContext(_ *Sandbox, observation Observation) error {
	for _, arg := range observation.Args {
		if arg == "--repository-context" || strings.HasPrefix(arg, "--repository-context=") {
			return fmt.Errorf("capture used --repository-context (args %v); this journey must complete on --cwd alone", observation.Args)
		}
	}
	return nil
}

// compatDirectBaseDiffRefusesTwice runs the direct start twice and requires
// a named refusal that repeats byte for byte.
func compatDirectBaseDiffRefusesTwice(r *journeyRun) error {
	args := compatDirectBaseDiffStartArgs(r.sandbox)
	first := r.run(args, false)
	if err := compatAssertNamedRefusal(first, "direct base-diff start with a real candidate"); err != nil {
		return err
	}
	second := r.run(args, false)
	if first.ExitCode != second.ExitCode || first.Stdout != second.Stdout || first.Stderr != second.Stderr {
		return fmt.Errorf("repeating the identical refused start changed the result, which means the first attempt left something behind:\nfirst:  exit=%d stdout=%q stderr=%q\nsecond: exit=%d stdout=%q stderr=%q",
			first.ExitCode, first.Stdout, first.Stderr, second.ExitCode, second.Stdout, second.Stderr)
	}
	return nil
}

// compatCaptureAllLensesDirectCwd captures every requested reviewer result
// through the --cwd binding only. Unlike the core loop it does not stop on a
// correction closure and reports the whole stderr of a failed capture.
func compatCaptureAllLensesDirectCwd(r *journeyRun) error {
	for round := 0; round < 8; round++ {
		status, err := readStatus(r)
		if err != nil {
			return err
		}
		inputs := status.NextTransition.Collect.Inputs
		if status.NextTransition.Kind != "collect" || len(inputs) == 0 || inputs[0].Name != "reviewer_result" {
			return nil
		}
		result, err := synthesizeReviewerResult(inputs[0].ArtifactSubject.SubjectHash, status.paths())
		if err != nil {
			return err
		}
		input, err := writeScratch(r.sandbox, "compat-reviewer-"+strconv.Itoa(round)+".json", result)
		if err != nil {
			return err
		}
		capture := r.run(b3CaptureResultArgs(r.sandbox, status, input), true)
		if capture.ExitCode != 0 {
			return fmt.Errorf("direct --cwd capture-result failed: %s", capture.Stderr)
		}
		if err := compatAssertNoRepositoryContext(r.sandbox, capture); err != nil {
			return err
		}
	}
	return fmt.Errorf("direct --cwd capture loop did not converge")
}
