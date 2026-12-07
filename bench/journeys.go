package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	// rejectedRecaptureLineage is the fixed lineage j12 starts and rejects on.
	rejectedRecaptureLineage = "rejected-capture-recapture"
	// correctionPlanStatusContinuationKeyPrefix keys remembered correction
	// STATUS bytes in the sandbox scratch map, one entry per lineage.
	correctionPlanStatusContinuationKeyPrefix = "last-event-correction-plan-status:"
)

// statusEnvelope is the slice of `review status --next-transition` output the
// corpus reads. Fields it does not name are ignored when decoding.
type statusEnvelope struct {
	// rawJSON holds the exact STATUS bytes when the envelope came from a
	// correction continuation; it is empty otherwise.
	rawJSON string

	Schema                     string `json:"schema"`
	EligibleUntrackedInventory string `json:"eligible_untracked_inventory"`
	Authority                  struct {
		LineageID string `json:"lineage_id"`
		State     string `json:"state"`
		Revision  string `json:"revision"`
	} `json:"authority"`
	TargetIdentity string `json:"target_identity"`
	Projection     struct {
		BaseTree             string   `json:"base_tree"`
		CurrentCandidateTree string   `json:"current_candidate_tree"`
		PathsDigest          string   `json:"paths_digest"`
		Paths                []string `json:"paths"`
	} `json:"projection"`
	NextTransition struct {
		Kind       string `json:"kind"`
		ReasonCode string `json:"reason_code"`
		Collect    struct {
			Inputs []struct {
				Name             string `json:"name"`
				CaptureOperation string `json:"capture_operation"`
				Arguments        []struct {
					Name  string `json:"name"`
					Value string `json:"value"`
					Token string `json:"token"`
				} `json:"arguments"`
				ArtifactSubject struct {
					SubjectHash string `json:"subject_hash"`
				} `json:"artifact_subject"`
				ChangedPathManifest []struct {
					Path string `json:"path"`
				} `json:"changed_path_manifest"`
			} `json:"inputs"`
		} `json:"collect"`
		Execute struct {
			Operation string `json:"operation"`
			Command   string `json:"command"`
			Arguments []struct {
				Name  string `json:"name"`
				Value string `json:"value"`
				Token string `json:"token"`
			} `json:"arguments"`
		} `json:"execute"`
		Continuation *struct {
			Operation   string   `json:"operation"`
			Command     string   `json:"command"`
			Agent       string   `json:"agent"`
			StaleAssets []string `json:"stale_assets"`
		} `json:"continuation"`
	} `json:"next_transition"`
}

// argument is the value of the first argument called name in the first
// collect input, or "".
func (e statusEnvelope) argument(name string) string {
	inputs := e.NextTransition.Collect.Inputs
	if len(inputs) == 0 {
		return ""
	}
	for _, arg := range inputs[0].Arguments {
		if arg.Name == name {
			return arg.Value
		}
	}
	return ""
}

// executeArgument is the value of the first execute argument called name.
func (e statusEnvelope) executeArgument(name string) string {
	for _, arg := range e.NextTransition.Execute.Arguments {
		if arg.Name == name {
			return arg.Value
		}
	}
	return ""
}

// paths is the projected candidate path list, falling back to the first
// collect input's changed-path manifest.
func (e statusEnvelope) paths() []string {
	if len(e.Projection.Paths) > 0 {
		return append([]string(nil), e.Projection.Paths...)
	}
	inputs := e.NextTransition.Collect.Inputs
	if len(inputs) == 0 {
		return nil
	}
	out := make([]string, 0, len(inputs[0].ChangedPathManifest))
	for _, entry := range inputs[0].ChangedPathManifest {
		out = append(out, entry.Path)
	}
	return out
}

// Capability declarations: each names only the flags its steps pass.
var (
	statusCapability               = &Capability{Verb: []string{"review", "status"}, Flags: []string{"--next-transition", "--contract", "--cwd"}}
	captureResultCapability        = &Capability{Verb: []string{"review", "capture-result"}, Flags: []string{"--lineage", "--target", "--expected-revision", "--lens", "--order", "--input"}}
	captureEvidenceCapability      = &Capability{Verb: []string{"review", "capture-evidence"}, Flags: []string{"--lineage", "--target", "--expected-revision", "--input"}}
	startCapability                = &Capability{Verb: []string{"review", "start"}, Flags: []string{"--cwd"}}
	startParseRefusalCapability    = &Capability{Verb: []string{"review", "start"}, Flags: []string{"--cwd", "--contract", "--committed-only"}}
	finalizeParseRefusalCapability = &Capability{Verb: []string{"review", "finalize"}, Flags: []string{"--cwd", "--contract", "--captured-results"}}
	finalizeCapability             = &Capability{Verb: []string{"review", "finalize"}, Flags: []string{"--cwd"}}
	finalizeResultsCapability      = &Capability{Verb: []string{"review", "finalize"}, Flags: []string{"--cwd", "--captured-results"}}
	finalizeEvidenceCapability     = &Capability{Verb: []string{"review", "finalize"}, Flags: []string{"--cwd", "--captured-evidence"}}
	validateCapability             = &Capability{Verb: []string{"review", "validate"}, Flags: []string{"--cwd", "--gate"}}
	validateBaseRefCapability      = &Capability{Verb: []string{"review", "validate"}, Flags: []string{"--cwd", "--gate", "--base-ref", "--lineage"}}
	modeCapability                 = &Capability{Verb: []string{"review", "mode"}, Flags: []string{"--cwd", "--json"}}
	abandonCapability              = &Capability{Verb: []string{"review", "abandon"}, Flags: []string{"--lineage", "--expected-revision", "--reason", "--actor", "--maintainer-authorization"}}
)

// ---------------------------------------------------------------------------
// Corpus assembly
// ---------------------------------------------------------------------------

// Journeys is the live core corpus: every contributing file's journeys in a
// fixed order, retired IDs dropped, review modes taken from the declarations.
func Journeys() []Journey {
	sources := []func() []Journey{
		coreJourneys,
		edgeJourneys,
		reviewRecoveryJourneys,
		captureEvidenceDescriptorJourneys,
		scopeChangedFixtureJourneys,
		waveOneJourneys,
		waveThreeJourneys,
		atomicReviewJourneys,
		waveFiveJourneys,
		zeroDeltaJourneys,
		lensContextBudgetJourneys,
		localGateBaseAdvanceJourneys,
		captureResultDryRunJourneys,
		issue2031Journeys,
		findingIDPrefixJourneys,
		reviewedSupersetJourneys,
		stagedDeliveryJourneys,
		frozenLineageResumeJourneys,
		issue1800Journeys,
		issue2879Journeys,
		issue2906Journeys,
		issue3565Journeys,
		repositoryContextJourneys,
		providerCaptureRetryJourneys,
		issue3587Journeys,
		issue3772Journeys,
		issue3776Journeys,
		issue3813Journeys,
		stopHookJourneys,
		issue2995Journeys,
	}
	var all []Journey
	for _, source := range sources {
		all = append(all, source()...)
	}
	return declareCoreJourneyReviewModes(removeRetiredAtomicJourneys(all))
}

// b3StartStep is the plain `review start` step that remembers the lineage.
func b3StartStep(name string) Step {
	return Step{
		Name:     name,
		Requires: startCapability,
		Args:     productArgs("review", "start"),
		After:    rememberLineage,
	}
}

// b3Step is a product step with no After check.
func b3Step(name string, requires *Capability, parts ...string) Step {
	return Step{Name: name, Requires: requires, Args: productArgs(parts...)}
}

func b3Gate(name, gate string) Step {
	return b3Step(name, validateCapability, "review", "validate", "--gate", gate)
}

func b3Mode(name, action string) Step {
	return b3Step(name, modeCapability, "review", "mode", action, "--json")
}

func b3Aborting(step Step) Step {
	step.AbortOnBlock = true
	return step
}

func b3Fixture(name string, fixture func(*Sandbox) error) Step {
	return Step{Name: name, Fixture: fixture}
}

// coreJourneys returns the journeys declared in this file, including the
// retired ones that Journeys() later removes.
func coreJourneys() []Journey {
	finalize := func(name string) Step { return b3Step(name, finalizeCapability, "review", "finalize") }
	finalizeRemembering := func(name string) Step {
		step := finalize(name)
		step.After = rememberLineage
		return step
	}
	finalizeResults := b3Step("finalize with captured results", finalizeResultsCapability, "review", "finalize", "--captured-results=true")
	captureLenses := Step{Name: "capture every lens", Requires: captureResultCapability, Composite: captureAllLenses}

	return []Journey{
		{
			ID:     "j01-docs-happy-path",
			Title:  "Documentation change: review, approve, commit, push gate",
			Source: "guide flow 3 + flow 9 step 2",
			Review: reviewOptedIn,
			Steps: []Step{
				b3Fixture("fixture: repo with remote", baseRepoWithRemote),
				b3Fixture("fixture: stage docs", stageDocs("intro")),
				b3StartStep("review start"),
				finalizeRemembering("review finalize"),
				b3Gate("gate post-apply", "post-apply"),
				b3Gate("gate pre-commit", "pre-commit"),
				b3Fixture("fixture: commit", commitStaged("docs: intro")),
				b3Gate("gate pre-push", "pre-push"),
			},
		},
		{
			ID:     "j03-kill-switch",
			Title:  "Kill switch: disable, start refused, re-enable, review",
			Source: "guide flow 2",
			Review: reviewUntouched,
			Steps: []Step{
				b3Fixture("fixture: repo", baseRepo),
				b3Mode("mode status", "status"),
				b3Mode("mode disable", "disable"),
				b3Mode("mode status after disable", "status"),
				b3Fixture("fixture: stage docs", stageDocs("switch")),
				b3Step("review start while disabled", startCapability, "review", "start"),
				b3Mode("mode enable", "enable"),
				b3StartStep("review start after enable"),
				finalize("review finalize"),
			},
		},
		{
			ID:     "j04-size-does-not-escalate",
			Title:  "#3417: 1200 lines of prose remain low risk and burn their terminal transaction",
			Source: "#3417 atomic review keeps risk selection separate from durable delivery authorization",
			Review: reviewOptedIn,
			Steps: []Step{
				b3Fixture("fixture: repo", baseRepo),
				b3Fixture("fixture: stage 1200 lines of docs", stageLargeDocs),
				b3StartStep("review start"),
				{
					Name:     "low-risk finalization burns the transaction",
					Requires: finalizeCapability,
					Args:     productArgs("review", "finalize"),
					// The lineage is read when the check runs, not when the
					// journey is declared.
					After: func(sandbox *Sandbox, observation Observation) error {
						return requirePendingApproval(sandbox.Lineage)(sandbox, observation)
					},
				},
			},
		},
		{
			ID:     "j05-gate-without-any-review",
			Title:  "#3417: lifecycle validation before review is informational and unmanaged",
			Source: "#3417 removes ordinary-path receipt gates; delivery remains under repository policy",
			Review: reviewOptedIn,
			Steps: []Step{
				b3Fixture("fixture: repo", baseRepo),
				b3Fixture("fixture: stage docs", stageDocs("ungated")),
				{
					Name:     "pre-commit validation is informational without a review",
					Requires: validateCapability,
					Args:     productArgs("review", "validate", "--gate", "pre-commit"),
					After: func(_ *Sandbox, observation Observation) error {
						return requireUnmanagedShippedGate(observation, "pre-commit")
					},
				},
			},
		},
		{
			ID:     "j06-pre-push-after-publication",
			Title:  "Failure path: pre-push after the reviewed commit was already pushed",
			Source: "guide flow 9",
			Review: reviewOptedIn,
			Steps: []Step{
				b3Fixture("fixture: repo with remote", baseRepoWithRemote),
				b3Fixture("fixture: stage docs", stageDocs("published")),
				b3StartStep("review start"),
				finalize("review finalize"),
				b3Gate("gate pre-commit", "pre-commit"),
				b3Fixture("fixture: commit", commitStaged("docs: published")),
				b3Gate("gate pre-push before publishing", "pre-push"),
				b3Fixture("fixture: push", pushHead),
				b3Aborting(b3Gate("gate pre-push after publishing", "pre-push")),
			},
		},
		b3Issue1890Journey(
			"j97-pre-push-preserves-ls-remote-failure",
			"Failure path: pre-push preserves an advertised remote query failure",
			"issue #1890: advertised remote identity and ls-remote failures must not become semantic selector errors",
			"remote-failure", "docs: remote failure",
			"fixture: make origin unavailable", breakRemoteForIssue1890,
			"gate pre-push preserves ls-remote failure", "origin/main", assertIssue1890RemoteFailure,
		),
		b3Issue1890Journey(
			"j100-pre-push-unqualified-selector-ignores-unreachable-remote",
			"Failure path: pre-push selects the valid remote for an unqualified selector",
			"issue #1890: an unqualified advertised branch ignores unrelated remote identity or query failures when exactly one valid match remains",
			"unqualified-remote-failure", "docs: unqualified remote failure",
			"fixture: add unrelated unreachable remote", addUnreachableRemoteForIssue1890,
			"gate pre-push selects valid advertised remote", "main", assertIssue1890ValidRemoteWins,
		),
		{
			ID:     "j07-disabled-with-stale-receipts",
			Title:  "Failure path: reviews disabled with two stale receipts present",
			Source: "guide flow 6 + flow 9 step 5",
			Review: reviewOptedIn,
			Steps: []Step{
				b3Fixture("fixture: repo with remote", baseRepoWithRemote),
				b3Fixture("fixture: stage first docs", stageDocs("first")),
				b3Step("review start (first)", startCapability, "review", "start"),
				finalize("review finalize (first)"),
				b3Fixture("fixture: commit first", commitStaged("docs: first")),
				b3Fixture("fixture: stage second docs", stageDocs("second")),
				b3Step("review start (second)", startCapability, "review", "start"),
				finalize("review finalize (second)"),
				b3Fixture("fixture: commit second", commitStaged("docs: second")),
				b3Mode("mode disable", "disable"),
				b3Fixture("fixture: stage third docs", stageDocs("third")),
				b3Fixture("fixture: commit third", commitStaged("docs: third")),
				b3Aborting(b3Gate("gate pre-push while disabled", "pre-push")),
			},
		},
		{
			ID:     "j08-finalize-without-reviewer-results",
			Title:  "Failure path: finalize a high-risk review with no reviewer results",
			Source: "community failure path",
			Review: reviewOptedIn,
			Steps: []Step{
				b3Fixture("fixture: repo", baseRepo),
				b3Fixture("fixture: stage auth code", stageAuthCode),
				b3StartStep("review start"),
				b3Aborting(finalize("finalize with no results")),
			},
		},
		{
			ID:     "j09-finalize-without-evidence",
			Title:  "Failure path: finalize with results but no captured evidence",
			Source: "guide flow 12",
			Review: reviewOptedIn,
			Steps: []Step{
				b3Fixture("fixture: repo", baseRepo),
				b3Fixture("fixture: stage auth code", stageAuthCode),
				b3StartStep("review start"),
				captureLenses,
				finalizeResults,
				b3Aborting(finalize("finalize without evidence")),
			},
		},
		{
			ID:     "j10-invalid-flag-combination",
			Title:  "Failure path: staged projection combined with a base ref",
			Source: "guide flow 13",
			Review: reviewOptedIn,
			Steps: []Step{
				b3Fixture("fixture: repo", baseRepo),
				b3Fixture("fixture: stage docs", stageDocs("ambiguous")),
				b3Aborting(b3Step("start with staged projection and base ref",
					&Capability{Verb: []string{"review", "start"}, Flags: []string{"--projection", "--base-ref"}},
					"review", "start", "--projection", "staged", "--base-ref", "HEAD")),
			},
		},
		{
			ID:     "j11-unborn-head",
			Title:  "Failure path: first commit in a repository with no history",
			Source: "guide flow 10",
			Review: reviewOptedIn,
			Steps: []Step{
				b3Fixture("fixture: unborn repo with staged code", unbornRepo),
				b3StartStep("review start on unborn HEAD"),
				captureLenses,
				finalizeResults,
				{Name: "capture final evidence", Requires: captureEvidenceCapability, Composite: captureFinalEvidence},
				b3Step("finalize with captured evidence", finalizeEvidenceCapability, "review", "finalize", "--captured-evidence=true"),
			},
		},
		{
			ID:     "j12-rejected-capture-then-recapture",
			Title:  "#3587: an exact active-lineage reviewer result is rejected, then the full selected set recaptures",
			Source: "#2614 under #3587: incomplete inspection coverage refuses on its exact active lineage, then an unordered complete manifest recaptures",
			Review: reviewOptedIn,
			Steps: []Step{
				b3Fixture("fixture: repo", baseRepo),
				b3Fixture("fixture: stage ordinary code", stageOrdinaryCode),
				{
					Name:     "review start with an exact active lineage",
					Requires: startNamedCapability,
					Args:     productArgs("review", "start", "--lineage", rejectedRecaptureLineage),
					After:    rememberLineage,
				},
				{
					Name:     "exact active-lineage rejected capture then full selected-set recapture",
					Requires: captureResultCapability,
					Composite: func(r *journeyRun) error {
						return rejectedThenRecaptureFor(r, rejectedRecaptureLineage)
					},
				},
				{
					Name:     "the final accepted capture exposes acknowledgement before the exact active-lineage transaction burns",
					Requires: statusCapability,
					Composite: func(r *journeyRun) error {
						return requireAtomicLineageAcknowledged(r, rejectedRecaptureLineage)
					},
				},
			},
		},
		{
			ID:     "j13-next-transition-runs-verbatim",
			Title:  "Agent path: the printed transition executes exactly as printed",
			Source: "guide flow 11",
			Review: reviewOptedIn,
			Steps: []Step{
				b3Fixture("fixture: repo", baseRepo),
				b3Fixture("fixture: stage auth code", stageAuthCode),
				b3StartStep("review start"),
				captureLenses,
				{Name: "run the printed transition verbatim", Requires: statusCapability, Composite: executeNextTransitionVerbatim},
			},
		},
		{
			ID:     "j14-abandon-needs-a-hand-built-token",
			Title:  "Maintainer path: abandoning a non-terminal lineage binds its discarded work",
			Source: "review abandon contract",
			Review: reviewOptedIn,
			Steps: []Step{
				b3Fixture("fixture: repo", baseRepo),
				b3Fixture("fixture: stage high-risk code", stageAuthCode),
				b3StartStep("review start"),
				{Name: "abandon a non-terminal lineage with its V2 binding", Requires: abandonCapability, Composite: abandonNonTerminalLineage},
			},
		},
		{
			ID:     "j85-review-parse-refusals-are-preflight",
			Title:  "Historical parser/refusal compatibility: START and FINALIZE remain preflight and non-mutating",
			Source: "#1956 historical parser/refusal compatibility: argv parsing happens before review authority can mutate",
			Review: reviewOptedIn,
			Steps: []Step{
				b3Fixture("fixture: repo", baseRepo),
				{
					Name:     "START parser refusals preserve their preflight contract",
					Requires: startParseRefusalCapability,
					Composite: func(r *journeyRun) error {
						return assertReviewParseRefusalsPreflight(r, "start", "committed-only")
					},
				},
				{
					Name:     "FINALIZE parser refusals preserve their preflight contract",
					Requires: finalizeParseRefusalCapability,
					Composite: func(r *journeyRun) error {
						return assertReviewParseRefusalsPreflight(r, "finalize", "captured-results")
					},
				},
			},
		},
	}
}

// b3Issue1890Journey builds the shared shape of j97 and j100: review and
// commit some docs, disturb the remotes, then run a pre-push gate against a
// base ref.
func b3Issue1890Journey(id, title, source, marker, message, breakName string, breakRemote func(*Sandbox) error,
	gateName, baseRef string, after func(*Sandbox, Observation) error) Journey {
	return Journey{
		ID:     id,
		Title:  title,
		Source: source,
		Review: reviewOptedIn,
		Steps: []Step{
			b3Fixture("fixture: repo with remote", baseRepoWithRemote),
			b3Fixture("fixture: stage docs", stageDocs(marker)),
			b3StartStep("review start"),
			b3Step("review finalize", finalizeCapability, "review", "finalize"),
			b3Gate("gate pre-commit", "pre-commit"),
			b3Fixture("fixture: commit", commitStaged(message)),
			b3Fixture(breakName, breakRemote),
			{
				Name:         gateName,
				Requires:     validateBaseRefCapability,
				Args:         issue1890PrePushArgs(baseRef),
				After:        after,
				AbortOnBlock: true,
			},
		},
	}
}

// ---------------------------------------------------------------------------
// Fixtures
// ---------------------------------------------------------------------------

// b3WriteAndStage writes each file (relative to the repository) and stages
// everything.
func b3WriteAndStage(sandbox *Sandbox, files ...[2]string) error {
	for _, file := range files {
		if err := sandbox.write(filepath.Join(sandbox.Repo, file[0]), file[1]); err != nil {
			return err
		}
	}
	return sandbox.git(sandbox.Repo, "add", "-A")
}

// baseRepo creates the demo repository with one initial commit.
func baseRepo(sandbox *Sandbox) error {
	if err := sandbox.initRepo(sandbox.Repo); err != nil {
		return err
	}
	if err := b3WriteAndStage(sandbox, [2]string{"README.md", "# demo\n\nhello\n"}); err != nil {
		return err
	}
	return sandbox.git(sandbox.Repo, "commit", "-qm", "initial")
}

// withRemote adds a bare origin under the sandbox home and pushes HEAD to it
// with upstream tracking.
func withRemote(sandbox *Sandbox) error {
	sandbox.Remote = filepath.Join(sandbox.Home, "demo-remote.git")
	if err := sandbox.git(sandbox.Home, "init", "--bare", "-q", sandbox.Remote); err != nil {
		return err
	}
	if err := sandbox.git(sandbox.Repo, "remote", "add", "origin", sandbox.Remote); err != nil {
		return err
	}
	return sandbox.git(sandbox.Repo, "push", "-q", "-u", "origin", "HEAD")
}

func baseRepoWithRemote(sandbox *Sandbox) error {
	if err := baseRepo(sandbox); err != nil {
		return err
	}
	return withRemote(sandbox)
}

// stageDocs stages one plain prose file named after marker.
func stageDocs(marker string) func(*Sandbox) error {
	return func(sandbox *Sandbox) error {
		return b3WriteAndStage(sandbox, [2]string{
			filepath.Join("docs", marker+".md"),
			"# " + marker + "\n\nplain prose, no executable content.\n",
		})
	}
}

// stageAuthCode stages a small file under an authentication path.
func stageAuthCode(sandbox *Sandbox) error {
	return b3WriteAndStage(sandbox, [2]string{
		filepath.Join("internal", "auth", "session.go"),
		"package auth\n\n// CheckToken reports whether a session token is present.\nfunc CheckToken(token string) bool {\n\treturn token != \"\"\n}\n",
	})
}

// stageOrdinaryCode stages two ordinary Go files. text.go does not import
// strings, so it would not compile; only the paths matter.
func stageOrdinaryCode(sandbox *Sandbox) error {
	return b3WriteAndStage(sandbox,
		[2]string{
			filepath.Join("internal", "format", "text.go"),
			"package format\n\n// Title upper-cases the first rune of a label.\nfunc Title(label string) string {\n\tif label == \"\" {\n\t\treturn label\n\t}\n\treturn strings.ToUpper(label[:1]) + label[1:]\n}\n",
		},
		[2]string{
			filepath.Join("internal", "format", "whitespace.go"),
			"package format\n\n// IsBlank reports whether a label contains no characters.\nfunc IsBlank(label string) bool {\n\treturn label == \"\"\n}\n",
		},
	)
}

// stageLargeDocs stages four 300-paragraph chapters (1200 lines of prose).
func stageLargeDocs(sandbox *Sandbox) error {
	var files [][2]string
	for chapter := 0; chapter < 4; chapter++ {
		var body strings.Builder
		fmt.Fprintf(&body, "# chapter %d\n\n", chapter)
		for paragraph := 0; paragraph < 300; paragraph++ {
			fmt.Fprintf(&body, "Paragraph %d of chapter %d, ordinary prose with no executable content.\n", paragraph, chapter)
		}
		files = append(files, [2]string{filepath.Join("docs", fmt.Sprintf("chapter-%d.md", chapter)), body.String()})
	}
	return b3WriteAndStage(sandbox, files...)
}

// commitStaged commits whatever is staged.
func commitStaged(message string) func(*Sandbox) error {
	return func(sandbox *Sandbox) error {
		return sandbox.git(sandbox.Repo, "commit", "-qm", message)
	}
}

// pushHead publishes HEAD to origin.
func pushHead(sandbox *Sandbox) error {
	return sandbox.git(sandbox.Repo, "push", "-q", "origin", "HEAD")
}

// breakRemoteForIssue1890 points origin at a repository that does not exist.
func breakRemoteForIssue1890(sandbox *Sandbox) error {
	return sandbox.git(sandbox.Repo, "remote", "set-url", "origin", filepath.Join(sandbox.Root, "missing-remote.git"))
}

// addUnreachableRemoteForIssue1890 adds a second remote that cannot answer.
func addUnreachableRemoteForIssue1890(sandbox *Sandbox) error {
	return sandbox.git(sandbox.Repo, "remote", "add", "backup", filepath.Join(sandbox.Root, "missing-remote.git"))
}

// unbornRepo creates a repository with staged code and no commit.
func unbornRepo(sandbox *Sandbox) error {
	sandbox.Repo = filepath.Join(sandbox.Home, "unborn")
	if err := sandbox.initRepo(sandbox.Repo); err != nil {
		return err
	}
	return b3WriteAndStage(sandbox, [2]string{"main.go", "package main\n\nfunc main() {\n\tprintln(\"hello\")\n}\n"})
}

// ---------------------------------------------------------------------------
// Argument builders and After checks
// ---------------------------------------------------------------------------

// productArgs builds parts followed by --cwd <Repo>, fresh on every call.
func productArgs(parts ...string) func(*Sandbox) ([]string, error) {
	return func(sandbox *Sandbox) ([]string, error) {
		args := make([]string, 0, len(parts)+2)
		args = append(args, parts...)
		return append(args, "--cwd", sandbox.Repo), nil
	}
}

// rememberLineage copies the lineage, target and store revision a command
// reported at the top level of its JSON stdout into the sandbox.
func rememberLineage(sandbox *Sandbox, observation Observation) error {
	if value, ok := envelopeString(observation.Stdout, "lineage_id"); ok {
		sandbox.Lineage = value
	}
	if value, ok := envelopeString(observation.Stdout, "target_identity"); ok {
		sandbox.Target = value
	}
	if value, ok := envelopeString(observation.Stdout, "store_revision"); ok {
		sandbox.Revision = value
	}
	return nil
}

// issue1890PrePushArgs is the pre-push gate bound to the remembered lineage.
func issue1890PrePushArgs(baseRef string) func(*Sandbox) ([]string, error) {
	return func(sandbox *Sandbox) ([]string, error) {
		if strings.TrimSpace(sandbox.Lineage) == "" {
			return nil, errors.New("review start did not leave a lineage for the pre-push gate")
		}
		return []string{"review", "validate", "--lineage", sandbox.Lineage, "--gate", "pre-push", "--base-ref", baseRef, "--cwd", sandbox.Repo}, nil
	}
}

func assertIssue1890RemoteFailure(_ *Sandbox, observation Observation) error {
	if observation.ExitCode != 0 && strings.Contains(observation.Stderr, "git ls-remote --heads origin main failed") {
		return nil
	}
	return fmt.Errorf("pre-push did not preserve the qualified ls-remote failure: %s", observation.Stderr)
}

func assertIssue1890ValidRemoteWins(_ *Sandbox, observation Observation) error {
	if observation.ExitCode == 0 {
		return nil
	}
	return fmt.Errorf("pre-push did not use the valid advertised remote: %s", observation.Stderr)
}

// ---------------------------------------------------------------------------
// Journey composites
// ---------------------------------------------------------------------------

// abandonNonTerminalLineage finds the single open authority and abandons it,
// first without and then with a maintainer authorization. The product's
// answers to the two abandon calls are not inspected.
func abandonNonTerminalLineage(r *journeyRun) error {
	observation := r.run([]string{"review", "status", "--cwd", r.sandbox.Repo}, false)
	var head authorityHead
	if err := json.Unmarshal([]byte(strings.TrimSpace(observation.Stdout)), &head); err != nil {
		return fmt.Errorf("parse review status: %w (stderr: %s)", err, firstLine(observation.Stderr))
	}
	if len(head.Entries) != 1 {
		return fmt.Errorf("review status listed %d authorities, want exactly one", len(head.Entries))
	}
	entry := head.Entries[0]
	const actor, reason = "bench", "operator_disposition"
	plain := []string{
		"review", "abandon", "--cwd", r.sandbox.Repo,
		"--lineage", entry.LineageID,
		"--expected-revision", entry.Revision,
		"--reason", reason,
		"--actor", actor,
	}
	r.run(plain, false)
	authorized := append(append([]string{}, plain...), "--maintainer-authorization", renderAbandonAuthorization(entry, actor, reason))
	r.run(authorized, false)
	return nil
}

// b3ParseRefusalEnvelope is the negotiated refusal envelope of a parser error.
type b3ParseRefusalEnvelope struct {
	Code            string `json:"code"`
	Phase           string `json:"phase"`
	MutationOutcome string `json:"mutation_outcome"`
	RetrySafe       bool   `json:"retry_safe"`
	Replayability   string `json:"replayability"`
	NextAction      string `json:"next_action"`
	Cause           string `json:"cause"`
}

// assertReviewParseRefusalsPreflight provokes two argv parse errors on a
// review verb, negotiated and plain, and requires each refusal to be a
// preflight refusal that wrote no defect report.
func assertReviewParseRefusalsPreflight(run *journeyRun, operation, booleanFlag string) error {
	cases := []struct {
		label     string
		extra     []string
		cause     string
		wantUsage bool
	}{
		{
			label:     "unknown flag",
			extra:     []string{"--unknown-" + operation + "-flag"},
			cause:     "flag provided but not defined: -unknown-" + operation + "-flag",
			wantUsage: true,
		},
		{
			label: "detached boolean",
			extra: []string{"--" + booleanFlag, "true"},
			cause: fmt.Sprintf("boolean flag --%s takes --%s or --%s=true, not a separate value; got \"true\"", booleanFlag, booleanFlag, booleanFlag),
		},
	}
	reports := filepath.Join(run.sandbox.Repo, ".git", "lsh", "defect-reports")
	for _, c := range cases {
		for _, negotiated := range []bool{true, false} {
			mode := "plain"
			parts := []string{"review", operation}
			if negotiated {
				mode = "negotiated"
				parts = append(parts, "--contract", reviewContractV2)
			}
			parts = append(parts, c.extra...)
			observation := run.run(productArgsFor(run, parts...), false)
			if observation.ExitCode == 0 {
				return fmt.Errorf("%s %s %s accepted a parser refusal", operation, c.label, mode)
			}
			if negotiated {
				var envelope b3ParseRefusalEnvelope
				if err := json.Unmarshal([]byte(strings.TrimSpace(observation.Stdout)), &envelope); err != nil {
					return fmt.Errorf("decode %s %s %s envelope: %w (stderr: %s)", operation, c.label, mode, err, firstLine(observation.Stderr))
				}
				want := b3ParseRefusalEnvelope{
					Code: "invalid_request", Phase: "preflight", MutationOutcome: "not_started", RetrySafe: true,
					Replayability: "not_replayable", NextAction: "correct_request", Cause: c.cause,
				}
				if envelope != want {
					return fmt.Errorf("%s %s %s failure = code=%q phase=%q mutation_outcome=%q retry_safe=%t replayability=%q next_action=%q cause=%q",
						operation, c.label, mode, envelope.Code, envelope.Phase, envelope.MutationOutcome, envelope.RetrySafe,
						envelope.Replayability, envelope.NextAction, envelope.Cause)
				}
			} else {
				wantDiagnostic := "Error: " + c.cause
				if got := strings.TrimSpace(observation.Stderr); got != wantDiagnostic {
					return fmt.Errorf("%s %s plain diagnostic = %q, want %q", operation, c.label, got, wantDiagnostic)
				}
				usage := strings.Contains(observation.Stdout, "Usage: lsh review "+operation+" [flags]")
				if usage != c.wantUsage {
					return fmt.Errorf("%s %s plain usage %t, want %t", operation, c.label, usage, c.wantUsage)
				}
			}
			if _, err := os.Stat(reports); err == nil {
				return fmt.Errorf("%s %s %s refusal wrote a defect report", operation, c.label, mode)
			} else if !errors.Is(err, os.ErrNotExist) {
				return fmt.Errorf("inspect %s %s %s defect reports: %w", operation, c.label, mode, err)
			}
		}
	}
	return nil
}
