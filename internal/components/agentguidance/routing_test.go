package agentguidance

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents/capabilitymanifest"
	"github.com/gentleman-programming/gentle-ai/v5/internal/catalog"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

func TestRoutingIncludesApplicableTestFirstPolicy(t *testing.T) {
	for _, agent := range []model.AgentID{model.AgentClaudeCode} {
		rendered, err := RenderRouting(agent)
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{"relevant runnable deterministic test", "observe RED before implementation", "GREEN", "refactor", "passive documentation", "no meaningful runnable RED", "Tests or frameworks being present do not by themselves establish applicability"} {
			if !strings.Contains(rendered, want) {
				t.Errorf("%s missing %q", agent, want)
			}
		}
		if strings.Contains(rendered, "configured TDD mode") || strings.Contains(rendered, "Resolve effective TDD on/off") {
			t.Errorf("%s retains toggle-gated ODD guidance", agent)
		}
	}
}

// C7: blind reviewers flagged test scratch and tool caches in delivered diffs,
// so the shared test-first policy keeps scratch outside the worktree and
// forwards that rule to workers with the rest of the test discipline.
func TestRenderRoutingKeepsTestScratchOutOfTheWorktree(t *testing.T) {
	t.Parallel()

	const rule = "Keep test scratch state (temporary directories, `HOME`, `TMPDIR`, tool caches) outside the worktree in a `mktemp -d` directory; when it must live inside the worktree, use a path git excludes and remove it before finishing, so that no tool cache or scratch path remains in the change. Subagents never delete scratch: they report its exact paths, and the parent removes the scratch outside the worktree after use, including the paths a worker or verifier reports. Forward the applicable runner, this test discipline"
	for _, agent := range catalog.AllAgents() {
		rendered, err := RenderRouting(agent.ID)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(rendered, rule) {
			t.Errorf("%s routing is missing the test scratch rule", agent.ID)
		}
		for _, retired := range []string{".test-tmp", "TMPDIR=$PWD"} {
			if strings.Contains(rendered, retired) {
				t.Errorf("%s routing still points scratch into the worktree: %q", agent.ID, retired)
			}
		}
	}
}

// pain-point-iteration S14: commit per reviewable slice, not per task. A
// per-task commit rule made models commit every small task (branch plus seven
// commits on a six-task feature); about 400-line slices keep the native review
// candidate inside the reviewer context, and a high-risk unit still gets its
// own commit so review can take it alone. Review runtimes carry the canon byte
// for byte; runtimes without review name verification instead of native review,
// as step 7 already does.
func TestRenderRoutingCommitsWorkUnitsInReviewableSlices(t *testing.T) {
	t.Parallel()

	const rule = "Commit work units in reviewable slices of about 400 authored changed lines on the feature branch (branch first when on the default branch), with tests and docs alongside the behavior and a Conventional Commit message. A unit whose Risk line names a high-risk item gets its own commit so native review can take it alone, and the last slice closes the feature. Record the commit that holds each task in the feature document as evidence."
	oddRule := strings.Replace(rule, "so native review can take it alone", "so verification can take it alone", 1)
	for _, agent := range catalog.AllAgents() {
		rendered, err := RenderRouting(agent.ID)
		if err != nil {
			t.Fatal(err)
		}
		want := oddRule
		if model.SupportsReceiptDrivenDevelopment(agent.ID) {
			want = rule
		}
		if !strings.Contains(rendered, want) {
			t.Errorf("%s routing is missing the reviewable-slice commit rule", agent.ID)
		}
		if strings.Contains(rendered, "Every tracked task closes with at least one work-unit commit") {
			t.Errorf("%s routing still commits per task", agent.ID)
		}
	}
}

// supportedAgentCount guards the catalog itself: routing renders for every
// supported adapter, so a silently shrinking catalog must fail here instead of
// quietly reducing coverage of the table-driven tests below.
const supportedAgentCount = 1

// retiredRemoteControlPlaneVocabulary is the wire and ceremony vocabulary the
// organic routing projection must never carry. Rendering any of these would
// reintroduce the removed remote control plane into always-on adapter guidance.
var retiredRemoteControlPlaneVocabulary = []string{
	"work-capabilities",
	"work-start",
	"work-advance",
	"work-route",
	"work-status",
	"work-transition",
	"work-reconcile",
	"work-verification-decide",
	"workrun",
	"connector",
	"LSH_PRODUCTIVE_RUNTIME",
	"dormant",
	"advertised",
	"exposure",
	"authorizedTransition",
	"expected-revision",
	"--contract",
	"http://",
	"https://",
	"token",
	"certificate authority",
	"daemon",
}

// Every adapter must receive only the ODD workflow, not a selectable legacy route.
func TestRenderRoutingOffersOnlyODD(t *testing.T) {
	t.Parallel()
	for _, agent := range catalog.AllAgents() {
		t.Run(string(agent.ID), func(t *testing.T) {
			t.Parallel()
			rendered, err := RenderRouting(agent.ID)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(rendered, "Organic Driven Development (ODD) is the predefined workflow") {
				t.Fatal("ODD workflow is missing")
			}
			if strings.Contains(strings.ToLower(rendered), "sdd") {
				t.Fatalf("agent %q still offers SDD routing", agent.ID)
			}
		})
	}
}

func TestRenderRoutingSucceedsForEverySupportedAgent(t *testing.T) {
	t.Parallel()

	all := catalog.AllAgents()
	if len(all) != supportedAgentCount {
		t.Fatalf("catalog.AllAgents() returned %d agents, want %d", len(all), supportedAgentCount)
	}

	routing := capabilitymanifest.CanonicalImplementationRouting()

	for _, agent := range all {
		t.Run(string(agent.ID), func(t *testing.T) {
			t.Parallel()

			rendered, err := RenderRouting(agent.ID)
			if err != nil {
				t.Fatalf("RenderRouting(%q) error = %v", agent.ID, err)
			}
			if strings.TrimSpace(rendered) == "" {
				t.Fatalf("RenderRouting(%q) returned blank guidance", agent.ID)
			}

			for _, want := range []string{
				"Evidence budget",
				"Delegation Triggers",
			} {
				if !strings.Contains(rendered, want) {
					t.Fatalf("RenderRouting(%q) is missing route %q:\n%s", agent.ID, want, rendered)
				}
			}

			// The rendered thresholds must come from the canonical manifest, not
			// from prose invented by the renderer.
			lookups := fmt.Sprintf("more than approximately %d sequential lookups", routing.DelegatedDirect.ApproxSequentialLookupLimit)
			for _, want := range []string{
				fmt.Sprintf("one parallel batch (%d maximum)", routing.DirectInline.MaxEvidenceBatches),
				fmt.Sprintf("at most %d calls", routing.DirectInline.MaxEvidenceCalls),
				fmt.Sprintf("approximately %dk tokens", routing.DirectInline.ApproxEvidenceTokens/1000),
				lookups,
				fmt.Sprintf("at most approximately %dk tokens", routing.DelegatedDirect.ApproxHandoffTokens/1000),
				fmt.Sprintf("one parent spot check (%d maximum)", routing.DelegatedDirect.MaxParentSpotChecks),
				fmt.Sprintf("approximately %dk parent-context tokens", routing.DelegatedDirect.ApproxParentContextTokens/1000),
			} {
				if !strings.Contains(rendered, want) {
					t.Fatalf("RenderRouting(%q) is missing canonical threshold %q:\n%s", agent.ID, want, rendered)
				}
			}
		})
	}
}

// These tests prove the delivered instruction contract, not model compliance.
// The existing injector tests separately read back this complete rendered block.
func TestRenderRoutingTaskContinuity(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		clauses []string
	}{
		{"authorized large work", []string{
			"Explore the existing code and requirements in proportion to the request before proposing or writing",
			"For a large authorized implementation, create the feature document automatically after exploration",
			"with no permission prompt for tasks or storage",
			"small work creates no durable task artifacts",
		}},
		{"optional research within ODD", []string{
			"Offer optional research only for a named uncertainty",
			"When the user declines, continue within the authorized scope only where that is safe without the missing evidence",
			"disclose the unresolved uncertainty, and pause the affected unsafe decisions",
			"Neither research nor a proposal is mandatory",
		}},
		{"adaptive research and product questions", []string{
			"Frame the problem before building: the intended outcome, the constraints and the current evidence, reading the relevant code",
			"Scale the depth to uncertainty and consequence; there is no fixed questionnaire and no mandatory number of rounds",
			"The parent owns product decisions",
			"ask one focused user question only for a real unresolved product decision, then stop and wait",
			"Workers return gaps to the parent instead of assuming a choice",
			"forward these research instructions to a fresh general exploration or research worker through the existing delegation",
			"no specialized research agent is created",
		}},
		{"external evidence and useful research handoff", []string{
			"use the authorized documentation or web tools that are available and prefer primary sources",
			"Attribute material claims to source URLs or code locations",
			"keep verified facts, assumptions, contradictions, freshness and gaps apart",
			"Research returns concise findings, a recommendation, tradeoffs, open questions and implementation implications",
			"If the tools are unavailable, state the limitation without inventing access or evidence",
			"pause only the unsafe decisions that depend on the missing evidence",
		}},
		{"native web research for library and API docs", []string{
			"call WebSearch with `allowed_domains` set to the official docs host and the project's version in the query",
			"WebSearch returns only titles and URLs, so read the page with WebFetch before stating a fact, and cite its URL",
			"Send multi-page reading to a fresh worker so fetched pages stay out of the parent context",
			"the per-session search budget is shared with subagents",
		}},
		{"durable feature identity", []string{
			"lsh/tasks/<feature-name>.md",
			"lsh/<feature-name>/tasks",
			"current project",
			"the full current document and its repository-relative file locator",
			"a stable task ID",
			"authorized scope, acceptance criteria and applicable checks",
			"reuse the same feature identity, and never overwrite another feature",
		}},
		{"unified intent and implementation handoff", []string{
			"There is one feature document, not a separate plan file or topic",
			"verification evidence, progress and the next step",
			"the rationale for meaningful accepted changes",
			"Routine corrections stay brief; there is no exhaustive decision journal",
			"An accepted user, review or verification change",
			"genuinely new tasks are added or invalidated items reopened with a reason",
			"Findings alone never authorize scope expansion or automatic acceptance",
			"Before implementation or resume, the parent reads both the actual file and the full observation",
			"passes the locator, task IDs and linked `S#`. Workers read the document until `## Log` before editing",
		}},
		// Gentleman-Programming/gentle-shell#1713: handoffs paraphrased the user's
		// request and the feature document summarized it. The document is now the
		// specification subagents read by reference, in a fixed order.
		{"feature document is the verbatim specification read by reference", []string{
			"the specification the subagents read",
			"stable content first and the growing log last",
			"`## Specs`",
			"`## Tasks`",
			"`## Log`",
			"exact strings, error messages and examples verbatim",
			"never summarize or reword those fragments",
			"add no requirement the user never asked for",
			"`L1` holds the user's original request verbatim",
			"rewrites only the affected `S#` and reopens only its linked task",
			"Hand off by reference, not by paraphrase",
			"read until `## Log`",
			"Without a feature document, include the user's request verbatim",
			"a verdict per `S#`",
			"runs the spec's examples that the parent authorized (against isolated state when they mutate data)",
			"reproduce it before deciding that it already works",
		}},
		{"default applicable test-first policy", []string{
			"relevant runnable deterministic test and a clear expected outcome",
			"observe RED before implementation, implement GREEN, then refactor",
			"Tests or frameworks being present do not by themselves establish applicability",
			"passive documentation, an unavailable runner, or no meaningful runnable RED",
			"explain the exception and run proportionate functional or structural checks",
			"never invent RED/GREEN evidence or a runner",
		}},
		{"updates require proof", []string{
			"updates the affected intent and TODOs automatically",
			"Valid completed and unrelated work stays",
			"invalidated items reopened",
			"business scope changes still need user authorization",
			"Check off only observed outcomes that have applicable proof",
			"failed, unavailable, skipped or pending checks",
			"Checkboxes grant no approval",
		}},
		{"advisory coherent task size", []string{
			"Treat about 400 authored changed lines per ODD task (additions plus deletions) only as a planning heuristic",
			"smallest coherent behavior with its tests and docs",
			"not a task acceptance criterion, hard cap, counter-trigger, automatic stop",
			"naturally exceeds it, say briefly why and continue without size-only rework loops",
			"Do not delete spaces, blank lines or comments for cosmetic line savings",
			"do not omit tests, minify, add gratuitous abstractions or split artificially to fit the heuristic",
			"Forward this same advisory-only instruction when delegating tasks to subagents",
			"existing PR size gates stay as they are",
			// lsh#6067 (GS-03): a user's line limit caps, it does not gate.
			"A user's line limit is a ceiling, never an exact-count gate, and no acceptance gate is invented that the user did not ask for",
		}},
		{"recover the right feature", []string{
			"mem_context",
			"mem_search",
			"mem_get_observation",
			"read the actual task file",
			"Do not infer active work from the newest global memory",
			"Reconcile current requirements, code and proof before resuming",
		}},
		{"partial persistence and conflict", []string{
			// lsh#6067 (GS-03): a plain read-back, no reconciliation script.
			"Read both writes back with the normal read tool. They are not atomic, and no comparison or reconciliation script or gate is written for them",
			// lsh#6067 (GS-03): the file is the source; never replay.
			"After a partial or failed sync, check which writes already applied and continue from that state; an applied write is never replayed",
			"The file is the source: a mirror that differs from the file just written is refreshed from the file and never blocks",
			// lsh#6067 (GS-10): Engram mirror cadence.
			"Refresh the mirror once per task transition (a task starts, finishes, is blocked, reopened or dropped), on a material plan change, and at close; `## Log` entries and evidence added between those points go to the file only and reach the mirror at the next one",
			// Sentences the port did not replace stay.
			"When Engram is unavailable, keep the local progress and mark the mirror pending explicitly",
			"Resynchronize when it is available",
			"When a file write is unsafe or unavailable, keep the existing state and report the limitation",
			"do not claim success and do not block unrelated safe work",
			"On irreconcilable edits, preserve both versions and ask only about the real conflict",
		}},
		{"selective independent challenge", []string{
			"at most one scoped, independent, read-only challenge",
			"high-consequence premise that is unproven, even in a small security-critical change",
			"deterministic failures need fixes, not model debate",
		}},
		{"spend-proportional implementation and verification", []string{
			"Validate consequential premises against the available evidence before building",
			"reuse relevant sibling investigation instead of repeating it",
			"Run focused checks while iterating and all applicable full checks at task closure",
			"with no hard spend or line gate",
			"keep the applicable test-first policy",
		}},
		{"existing checks", []string{
			"applicable functional verification",
			"Run applicable functional checks per task",
			"no existing delivery gate is skipped",
		}},
	}
	// rddTests hold the receipt-driven development clauses: only runtimes in
	// model.SupportsReceiptDrivenDevelopment receive them.
	rddTests := []struct {
		name    string
		clauses []string
	}{
		{"receipt-bound checkboxes and task size", []string{
			"Checkboxes grant no approval or receipt",
			"not a task acceptance criterion, hard cap, counter-trigger, automatic stop, forced split, or review trigger",
		}},
		{"refuter owns native review claims", []string{
			"The native review refuter owns native review claims, so the challenge neither duplicates nor bypasses it",
			"keep the applicable test-first policy, native review, safety and consent requirements intact",
		}},
		{"existing checks and ownership", []string{
			"Keep the existing native risk selection and the applicable functional verification",
			"Run applicable functional checks per task, not a review cycle per TODO checkbox",
			"The native review candidate is a work-unit commit or a PR slice, never a TODO checkbox and never the accumulated feature branch",
			"Existing risk, consent and authority stay unchanged",
			"no existing delivery gate is skipped",
			"A task list or an assumption challenge never enables review",
			"never enable receipt-driven development on the user's behalf",
		}},
		{"native risk before candidate consent", []string{
			"When review is enabled, start from the existing native candidate risk assessment",
			"lsh review assess --cwd <repo> --agent <runtime> --json",
			"A passive or low result uses silent structural checks, with no reviewer and no consent ceremony",
			"A medium or high result relays the existing candidate consent",
			"native review runs only on grant",
			"a decline continues under ordinary policy",
			"Model judgment, task size and defect severity do not lower a prospective candidate's risk",
			"a failed assessment never implies low risk",
			"When review is disabled, start no review and prompt for none; ordinary checks remain",
		}},
	}
	for _, agent := range catalog.AllAgents() {
		t.Run(string(agent.ID), func(t *testing.T) {
			t.Parallel()
			rendered, err := RenderRouting(agent.ID)
			if err != nil {
				t.Fatal(err)
			}
			guard := strings.Index(rendered, "Decide first whether the request explicitly authorizes a change.")
			organic := strings.Index(rendered, "### Organic Driven Development")
			if guard < 0 || organic <= guard {
				t.Fatal("ODD must follow the mutation-authorization guard")
			}
			applicable := tests
			if model.SupportsReceiptDrivenDevelopment(agent.ID) {
				applicable = append(append(applicable[:0:0], tests...), rddTests...)
			}
			for _, tt := range applicable {
				t.Run(tt.name, func(t *testing.T) {
					for _, clause := range tt.clauses {
						clause = strings.ReplaceAll(clause, "<runtime>", string(agent.ID))
						if !strings.Contains(rendered, clause) {
							t.Errorf("missing ODD instruction %q", clause)
						}
					}
				})
			}
		})
	}
}

// TestRenderRoutingClosesEachTaskWithAWorkUnitCommitAndReviewsIt pins the
// work-unit commit contract: work units are committed in reviewable slices on
// the feature branch, and the native review candidate is that commit or the PR slice it
// belongs to, bounded to the previous reviewed boundary, rather than a TODO
// checkbox or the accumulated branch. It also pins the per-tier assessment
// contract (passive/low stays silent, high or an unavailable assessment
// reviews the commit immediately, medium defers to the PR slice bounded by
// the delivery budget) and delivery follows the running authored line count
// using the shared delivery-strategy vocabulary and named skill registry
// lookups.
func TestRenderRoutingClosesEachTaskWithAWorkUnitCommitAndReviewsIt(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		clauses []string
	}{
		// S14: commit per reviewable slice, not per task.
		{"work units are committed in reviewable slices", []string{
			"Commit work units in reviewable slices of about 400 authored changed lines on the feature branch",
			"branch first when on the default branch",
			"tests and docs alongside the behavior",
			"a Conventional Commit message",
			"A unit whose Risk line names a high-risk item gets its own commit so",
			"Record the commit that holds each task in the feature document as evidence",
			"Work-unit commits on the feature branch belong to an authorized large ODD implementation",
			"Push, pull request creation and merge stay the user's decisions under ordinary repository policy",
		}},
		{"delivery strategy vocabulary and skill resolution", []string{
			"Delivery follows work units",
			"forecast the authored changed lines (additions plus deletions, generated files excluded) from the task list",
			"keep a running count from work-unit commits",
			"`ask-on-risk` (default), `auto-chain`, `single-pr`, or `exception-ok`",
			// harness-continuity S7: the menu belongs to publishing.
			"apply the chosen strategy only when the user asks to publish (push or PR), never before a local work-unit commit",
			"`ask-on-risk` asks once for the chain strategy, `stacked-to-main` or `feature-branch-chain`",
			"`auto-chain` asks only for a missing chain strategy and slices automatically",
			"record the slice boundaries, meaning which commits each pull request holds, in the feature document",
			"Resolve the `work-unit-commits` and `chained-pr` skills by registry name before planning or creating any pull request, and never hardcode their paths",
		}},
	}
	// rddTests hold the native review assessment clauses: only runtimes in
	// model.SupportsReceiptDrivenDevelopment receive them.
	rddTests := []struct {
		name    string
		clauses []string
	}{
		{"native review candidate is a commit or a slice, never the checkbox or branch", []string{
			"The native review candidate is a work-unit commit or a PR slice, never a TODO checkbox and never the accumulated feature branch",
		}},
		{"assess each commit against the last reviewed boundary", []string{
			"Run applicable functional checks per task, not a review cycle per TODO checkbox",
			"run `lsh review assess --cwd <repo> --agent <runtime> --base-ref <last reviewed boundary> --committed-only --json` on that commit and read `review_due` and `review_due_reason`",
		}},
		{"a due assessment hands over the exact preflight transition", []string{
			"When `review_due` is true (`high_risk`), or when the user explicitly asks for a review, execute the returned `next_transition.command` verbatim with your `--lenses`/`--lenses-reason` selection appended",
			"it is the exact preflight STATUS for the same `--base-ref`/`--committed-only` selectors",
			"the reviewed boundary advances to this commit once that review is acknowledged",
		}},
		{"a non-due assessment records its reason and continues", []string{
			"When `review_due` is false, record `review_due_reason` and continue: `passive` needs no review and the boundary advances",
			"`under_budget` (medium risk, not a size cap) is not auto-reviewed and stays pending until a high-risk commit or the user asks",
			"`already_reviewed` means this exact range is already covered by terminal authority",
		}},
		// A task boundary must preserve the provider's due decision and must not
		// turn an unreviewed pending slice into a reviewed boundary.
		{"a high-risk boundary preserves the provider due decision", []string{
			"When a high-risk unit follows pending `under_budget` commits, assess the open slice first. Review the pending slice only when `review_due` is true or the user explicitly asks; otherwise keep the pending boundary and proceed without starting a review. A task boundary neither authorizes review nor advances a reviewed boundary",
		}},
		// S14: commit per reviewable slice; a commit may hold several tasks,
		// so the assessment outcome is recorded per commit.
		{"boundaries advance and outcomes are recorded per commit", []string{
			"The first boundary is the branch point, and every reviewed boundary becomes the next base",
			"Record per commit the assessed tier and outcome: granted, declined, passive, medium, already reviewed, or unavailable",
			"An unavailable or failed assessment never lowers the tier: report the missing assessment proof, and never infer `review_due` or construct a preflight transition",
			"Existing risk, consent and authority stay unchanged",
		}},
	}
	// Runtimes without receipt-driven development verify each work unit by
	// risk instead of assessing it for native review. pain-point-iteration S9
	// C1 changed the verifier clauses: only a named high-risk item adds the
	// independent verifier, and an unclear change no longer counts as high.
	oddTests := []struct {
		name    string
		clauses []string
	}{
		{"verify each work unit by risk", []string{
			"Verification covers a work-unit commit or a PR slice, not a TODO checkbox and not the accumulated feature branch.",
			"Verify each work-unit commit in proportion to its risk",
			"an added independent verifier only when a named Task Size high-risk item applies",
			"Record per task the risk tier you applied and the checks you observed",
			"an unclear change never adds a verifier by itself",
		}},
	}

	for _, agent := range catalog.AllAgents() {
		t.Run(string(agent.ID), func(t *testing.T) {
			t.Parallel()

			rendered, err := RenderRouting(agent.ID)
			if err != nil {
				t.Fatal(err)
			}
			applicable := append(tests[:0:0], tests...)
			if model.SupportsReceiptDrivenDevelopment(agent.ID) {
				applicable = append(applicable, rddTests...)
			} else {
				applicable = append(applicable, oddTests...)
			}
			for _, tt := range applicable {
				t.Run(tt.name, func(t *testing.T) {
					for _, clause := range tt.clauses {
						clause = strings.ReplaceAll(clause, "<runtime>", string(agent.ID))
						if !strings.Contains(rendered, clause) {
							t.Errorf("missing work-unit commit instruction %q", clause)
						}
					}
				})
			}
		})
	}
}

func TestRenderRoutingAuthorizesOutcomesBeforeSelectingTopology(t *testing.T) {
	t.Parallel()

	for _, agent := range catalog.AllAgents() {
		t.Run(string(agent.ID), func(t *testing.T) {
			t.Parallel()

			rendered, err := RenderRouting(agent.ID)
			if err != nil {
				t.Fatalf("RenderRouting(%q) error = %v", agent.ID, err)
			}

			guard := "Decide first whether the request explicitly authorizes a change."
			guardOffset := strings.Index(rendered, guard)
			topologyOffset := strings.Index(rendered, "**Evidence budget:**")
			if guardOffset < 0 || topologyOffset < 0 || guardOffset > topologyOffset {
				t.Fatalf("RenderRouting(%q) must place outcome authorization before topology:\n%s", agent.ID, rendered)
			}

			for _, want := range []string{
				"Investigation, explanation, review, audit, comparison, and proposal or planning-only requests are read-only",
				"It writes no files, launches no writer, runs no apply step and creates no implementation artifact",
				"When change intent is ambiguous or conditional, ask one clarifying question and stay read-only until it is answered.",
				"After explicit change intent is established",
				"the Delegation Triggers below decide who acts",
			} {
				if !strings.Contains(rendered, want) {
					t.Fatalf("RenderRouting(%q) is missing outcome-authorization clause %q:\n%s", agent.ID, want, rendered)
				}
			}
		})
	}
}

// TestRenderRoutingMakesTheReviewKillSwitchDiscoverable guards the product
// promise that configuring an agent tells it what it may do. The kill switch is
// only real for the user if every review runtime can name it, so the exact command
// surface must be projected into its routing block. A runtime without
// receipt-driven development has no switch to name and receives none.
func TestRenderRoutingMakesTheReviewKillSwitchDiscoverable(t *testing.T) {
	t.Parallel()

	all := catalog.AllAgents()
	if len(all) != supportedAgentCount {
		t.Fatalf("catalog.AllAgents() returned %d agents, want %d", len(all), supportedAgentCount)
	}

	for _, agent := range all {
		t.Run(string(agent.ID), func(t *testing.T) {
			t.Parallel()

			rendered, err := RenderRouting(agent.ID)
			if err != nil {
				t.Fatalf("RenderRouting(%q) error = %v", agent.ID, err)
			}
			if !model.SupportsReceiptDrivenDevelopment(agent.ID) {
				if strings.Contains(rendered, "lsh review mode") {
					t.Fatalf("RenderRouting(%q) names the review switch on a runtime without review:\n%s", agent.ID, rendered)
				}
				return
			}

			for _, want := range []string{
				"lsh review mode enable|disable|status",
				"`status` is read-only",
				"deciding source and the effective mode",
			} {
				if !strings.Contains(rendered, want) {
					t.Fatalf("RenderRouting(%q) hides the kill switch, missing %q:\n%s", agent.ID, want, rendered)
				}
			}
		})
	}
}

// TestRenderRoutingObeysTheUserOnReviewMode asserts the specific instructional
// phrases, not merely the topic, so that prose drift which softens "run disable"
// into a negotiation, or which lets an agent switch review back on unbidden,
// fails here instead of shipping to every configured agent.
func TestRenderRoutingObeysTheUserOnReviewMode(t *testing.T) {
	t.Parallel()

	rendered, err := RenderRouting(model.AgentClaudeCode)
	if err != nil {
		t.Fatalf("RenderRouting error = %v", err)
	}

	for _, want := range []string{
		"It is **on by default and opt-out**.",
		"A `default` deciding source means nobody has chosen, so the effective mode is on.",
		"Never toggle the mode automatically",
		"When the user asks to stop using receipt-driven development, run `disable`.",
		"Do not argue, do not work around it, and do not propose alternatives first.",
		"never enable receipt-driven development on the user's behalf unless the user explicitly asks for it.",
		"do not start reviews, do not retry, do not reactivate it, and do not fall back to any retired path",
		"reports `disabled/unmanaged`",
		"never a fabricated approval",
	} {
		if !strings.Contains(rendered, want) {
			t.Fatalf("rendered routing is missing the exact instruction %q:\n%s", want, rendered)
		}
	}
}

func routingVocabularyForGuard(block, forbidden string) string {
	if forbidden == "token" {
		return routingBlockWithoutEvidenceSizes(block)
	}
	return block
}

func TestRenderRoutingOmitsRetiredRemoteControlPlaneVocabulary(t *testing.T) {
	t.Parallel()

	for _, forbidden := range retiredRemoteControlPlaneVocabulary {
		t.Run(forbidden, func(t *testing.T) {
			t.Parallel()

			needle := strings.ToLower(forbidden)
			for _, agent := range catalog.AllAgents() {
				rendered, err := RenderRouting(agent.ID)
				if err != nil {
					t.Fatalf("RenderRouting(%q) error = %v", agent.ID, err)
				}
				// Evidence sizes are not retired remote authorization tokens.
				checked := routingVocabularyForGuard(rendered, forbidden)
				if strings.Contains(strings.ToLower(checked), needle) {
					t.Fatalf("RenderRouting(%q) leaks retired vocabulary %q:\n%s", agent.ID, forbidden, rendered)
				}
			}
		})
	}
}

func TestRenderRoutingIsSemanticallyEqualAcrossAgents(t *testing.T) {
	t.Parallel()

	// Routing is semantically equal across every runtime that shares a review
	// capability: review runtimes carry the review clauses, the rest do not.
	type routingGroup struct{ rdd bool }
	referenceAgent := map[routingGroup]model.AgentID{}
	references := map[routingGroup][]string{}

	for _, agent := range catalog.AllAgents() {
		rendered, err := RenderRouting(agent.ID)
		if err != nil {
			t.Fatalf("RenderRouting(%q) error = %v", agent.ID, err)
		}

		// Each runtime declares its own identity on review commands; that is
		// the one intended difference between runtimes of the same group.
		rendered = strings.ReplaceAll(rendered, "--agent "+string(agent.ID)+" ", "--agent <runtime> ")
		semantics := routingSemantics(rendered)
		if len(semantics) == 0 {
			t.Fatalf("RenderRouting(%q) carries no routing semantics", agent.ID)
		}

		group := routingGroup{rdd: model.SupportsReceiptDrivenDevelopment(agent.ID)}
		reference := references[group]
		if reference == nil {
			referenceAgent[group] = agent.ID
			references[group] = semantics
			continue
		}
		if len(semantics) != len(reference) {
			t.Fatalf("agent %q renders %d routing facts, agent %q renders %d",
				agent.ID, len(semantics), referenceAgent[group], len(reference))
		}
		for i := range semantics {
			if semantics[i] != reference[i] {
				t.Fatalf("agent %q drifted from %q:\n got: %q\nwant: %q",
					agent.ID, referenceAgent[group], semantics[i], reference[i])
			}
		}
	}
}

func TestRenderRoutingIsDeterministic(t *testing.T) {
	t.Parallel()

	for _, agent := range catalog.AllAgents() {
		first, err := RenderRouting(agent.ID)
		if err != nil {
			t.Fatalf("RenderRouting(%q) error = %v", agent.ID, err)
		}
		second, err := RenderRouting(agent.ID)
		if err != nil {
			t.Fatalf("RenderRouting(%q) second call error = %v", agent.ID, err)
		}
		if first != second {
			t.Fatalf("RenderRouting(%q) is not deterministic", agent.ID)
		}
	}
}

// TestRenderRoutingOpensWithTheODDProtocol pins Organic Driven Development
// (ODD) as the orchestrator's predefined, mandatory default workflow: the
// ordered protocol must render before topology selection, in step order, for
// every supported agent, and the reference detail section must still follow
// it rather than duplicate or replace it.
func TestRenderRoutingOpensWithTheODDProtocol(t *testing.T) {
	t.Parallel()

	for _, agent := range catalog.AllAgents() {
		t.Run(string(agent.ID), func(t *testing.T) {
			t.Parallel()

			rendered, err := RenderRouting(agent.ID)
			if err != nil {
				t.Fatalf("RenderRouting(%q) error = %v", agent.ID, err)
			}

			orderedSubstrings := []string{
				"Organic Driven Development (ODD) is the predefined workflow of this orchestrator",
				"### ODD protocol (in this order, on every request)",
				"1. **Authorize.** Decide first whether the request explicitly authorizes a change.",
				"2. **Explore.**",
				"3. **Resolve uncertainty.**",
				"4. **Classify.**",
				"5. **Track before the first write.**",
				"6. **Implement task by task.**",
				"7. **Close.** Close only when no runnable authorized step remains. Then report the verified outcome, every failed, skipped, or pending check, and the next step.",
				"**Evidence budget:**",
			}
			previous := -1
			for _, want := range orderedSubstrings {
				at := strings.Index(rendered, want)
				if at < 0 {
					t.Fatalf("RenderRouting(%q) is missing %q:\n%s", agent.ID, want, rendered)
				}
				if at <= previous {
					t.Fatalf("RenderRouting(%q) has %q out of order (at %d, previous %d):\n%s", agent.ID, want, at, previous, rendered)
				}
				previous = at
			}

			for _, want := range []string{
				"Size the task with the Task Size section below",
				"before the first source write",
				"Tell the user in one line which feature document was created and how many tasks it holds",
				"Run the workflow; describe it only when asked.",
				"To resume an interrupted feature, call `mem_context`",
			} {
				if !strings.Contains(rendered, want) {
					t.Fatalf("RenderRouting(%q) is missing ODD default-workflow clause %q:\n%s", agent.ID, want, rendered)
				}
			}

			protocolHeading := strings.Index(rendered, "### ODD protocol")
			detailHeading := strings.Index(rendered, "### Organic Driven Development")
			if protocolHeading < 0 || detailHeading < 0 || protocolHeading >= detailHeading {
				t.Fatalf("RenderRouting(%q) must render the ODD protocol heading before the detail section:\n%s", agent.ID, rendered)
			}
		})
	}
}

// TestRenderRoutingMakesDelegationMandatory pins the ODD delegation contract
// as behavioral, not advisory: the rendered block must carry a mandatory
// trigger table (mapping, writer, preparation, long-session backstop), a
// per-task route declaration recorded in the feature document, and the
// explicit statement that executing past a fired trigger inline is a routing
// defect. Without this, the permissive "smallest useful topology" framing
// wins and the orchestrator executes everything inline.
func TestRenderRoutingMakesDelegationMandatory(t *testing.T) {
	t.Parallel()

	for _, agent := range catalog.AllAgents() {
		t.Run(string(agent.ID), func(t *testing.T) {
			t.Parallel()

			rendered, err := RenderRouting(agent.ID)
			if err != nil {
				t.Fatalf("RenderRouting(%q) error = %v", agent.ID, err)
			}

			for _, want := range []string{
				// pain-point-iteration S9 C4: a trigger is mandatory only once its
				// condition truly holds; none holds by default, inline when in doubt.
				"### Delegation Triggers",
				"Each trigger applies only when its condition holds, and none holds by default.",
				"delegate through the runtime's subagent mechanism before continuing",
				"the parent context has to stay thin enough to orchestrate",
				"**Mapping trigger:** when understanding goes beyond the evidence budget",
				"**Writer trigger:** every authorized mutation of repository content goes to a bounded `lsh-work` writer",
				"File count, changed lines, size and perceived risk never decide who writes",
				"**Preparation trigger:**",
				"**Long-session backstop:**",
				"delegate the next multi-step unit",
				"**Route declaration:**",
				"record the writer and the trigger evidence per task",
				"so a skipped delegation is observable instead of silent",
				"follow the Delegation Triggers below",
			} {
				if !strings.Contains(rendered, want) {
					t.Fatalf("RenderRouting(%q) is missing mandatory delegation clause %q:\n%s", agent.ID, want, rendered)
				}
			}
		})
	}
}

func TestRenderRoutingRejectsUnregisteredAgent(t *testing.T) {
	t.Parallel()

	rendered, err := RenderRouting(model.AgentID("totally-unregistered-agent"))
	if err == nil {
		t.Fatalf("RenderRouting accepted an unregistered agent and rendered:\n%s", rendered)
	}
	if !errors.Is(err, capabilitymanifest.ErrUnsupportedAgent) {
		t.Fatalf("RenderRouting error = %v, want it to wrap ErrUnsupportedAgent", err)
	}
	if rendered != "" {
		t.Fatalf("RenderRouting invented guidance for an unregistered agent:\n%s", rendered)
	}
}

// routingSemantics strips markdown formatting so two adapters may present the
// same routing facts differently without the parity check reading formatting
// as a semantic difference.
func routingSemantics(rendered string) []string {
	var facts []string
	for _, line := range strings.Split(rendered, "\n") {
		stripped := strings.Map(func(r rune) rune {
			if unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsSpace(r) {
				return unicode.ToLower(r)
			}
			return -1
		}, line)
		stripped = strings.Join(strings.Fields(stripped), " ")
		if stripped != "" {
			facts = append(facts, stripped)
		}
	}
	return facts
}

// The user-facing usage guide describes the same spec-by-reference contract the
// canonical routing renders, so it cannot drift silently (review follow-up).
func TestUsageGuideDescribesTheSpecByReferenceFeatureDocument(t *testing.T) {
	t.Parallel()

	body, err := os.ReadFile(filepath.Join("..", "..", "..", "docs", "usage.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, clause := range []string{
		"`## Specs`",
		"`## Tasks`",
		"`## Log`",
		"exact strings, error messages, and examples verbatim",
		"`L1` is your original request verbatim",
		"A requirement change rewrites only the affected spec and reopens only its task",
		"never a paraphrase of your request",
		"runs the spec's examples you authorized, against isolated state when they mutate data",
		"reproduced before anyone decides it already works",
	} {
		if !strings.Contains(string(body), clause) {
			t.Errorf("docs/usage.md is missing %q", clause)
		}
	}
}

// gentle-shell#1494: task size is decided by understanding, contained risk,
// and whether the work can be resumed from the diff, never by counting files,
// commands, fixes, or a requested todo list. Each mechanism turns on only by
// its own trigger, and the agent may raise assess risk but never lower it.
func TestRenderRoutingSizesTasksByUnderstandingRiskAndResumability(t *testing.T) {
	t.Parallel()

	for _, agent := range catalog.AllAgents() {
		t.Run(string(agent.ID), func(t *testing.T) {
			t.Parallel()

			rendered, err := RenderRouting(agent.ID)
			if err != nil {
				t.Fatalf("RenderRouting(%q) error = %v", agent.ID, err)
			}
			for _, want := range []string{
				"### Task Size",
				"**Understood**",
				"no product or design decision is open",
				"**Contained risk**",
				"**Resumable from the diff**",
				"the original request and `git diff` alone",
				"A task is **large** only when the resume test fails",
				"The number of files, commands or tests, fixes, or a requested todo list never decides size",
				"runs its focused test and the suite, applying the test-first policy where it applies",
				"A bounded writer still makes the change",
				"**High risk**",
				"(1) data or irreversible effects",
				"(6) no test would catch a regression",
				"only when a bounded look cannot tell whether (1)-(5) apply",
				"**Ask trigger:**",
				"**Verification trigger:**",
				"**Tracking trigger:**",
				"File count, changed lines, size and perceived risk never decide who writes",
				"re-evaluate task size",
			} {
				if !strings.Contains(rendered, want) {
					t.Fatalf("RenderRouting(%q) is missing task-size clause %q", agent.ID, want)
				}
			}
			for _, retired := range []string{
				"two or more meaningful implementation steps",
				"non-trivial files",
				"Substantial means coordinated steps",
			} {
				if strings.Contains(rendered, retired) {
					t.Fatalf("RenderRouting(%q) keeps retired count-based sizing %q", agent.ID, retired)
				}
			}
			if model.SupportsReceiptDrivenDevelopment(agent.ID) {
				for _, want := range []string{
					"--escalate-item <1-6> --escalate-reason",
					"never lower it",
					// pain-point-iteration S9 C1: the native tier decides native
					// review only; it no longer "wins" for the independent verifier.
					"With review on, the native assess tier decides native review and you may only raise it; it never adds an independent verifier by itself, and only a named high-risk item does.",
				} {
					if !strings.Contains(rendered, want) {
						t.Fatalf("RenderRouting(%q) is missing agent escalation clause %q", agent.ID, want)
					}
				}
			}
			if strings.Contains(rendered, "that tier wins") {
				t.Fatalf("RenderRouting(%q) keeps the retired native-tier-wins clause", agent.ID)
			}
		})
	}
}

// gentle-shell#1731: a writer is delegated for a named reason, never for size;
// parallel writers stay safe without a single-writer ban; every code change
// closes with a risk line; a tracked task never pauses on hedged wording; and
// exploration exists only to decide or route.
func TestRenderRoutingDelegatesForReason(t *testing.T) {
	t.Parallel()

	specs := []struct {
		name     string
		required []string
		retired  []string
	}{
		{"S1 every mutation goes to a writer", []string{
			"**Writer trigger:** every authorized mutation of repository content goes to a bounded `lsh-work` writer, whatever its size",
			"One writer takes one unit: a piece of behavior with its code, tests and docs together. One behavior is never split across writers, and a unit is never launched while a unit it depends on still runs.",
			"Independent units with disjoint edit surfaces launch together in one turn",
			"File count, changed lines, size and perceived risk never decide who writes",
		}, []string{
			"a large task delegates one writer per task",
			"a large task delegates one bounded writer per task",
			"each clearly heavier than starting a subagent",
			"Without a reason, the parent works inline",
			"a writer is delegated only for a named reason",
		}},
		{"S2 parallel writers", []string{
			"**Parallel writers:** work in another repository goes in a fresh worktree based on that repository's main",
			"Parallel units in the same local repository share the tree, each with declared disjoint edit surfaces",
			"the parent owns git",
			"writers run no repository-wide formatters, generators or installs",
			"a shared file has one owner writer",
			"the parent checks each writer's diff against its surface before accepting it",
			"one seam check runs at the end",
			"Units that need the same file use isolated worktrees",
		}, []string{
			"single writer",
			"single-threaded",
		}},
		{"S3 risk line", []string{
			"**Risk line**: every code change closes with `Risk: item N (reason)` or `Risk: none`",
			"(3) contracts others consume: changing or removing a public API, CLI flag, config format, published export, or a mirrored prompt or contract others already consume (adding a flag, command or optional field is not included, a change the user requested is not high risk by itself, and an unrequested break in shared code is)",
			"Before writing `Risk: none`, check whether the diff changes code that existing behavior the request did not mention also uses",
		}, []string{
			"deleting or rewriting persisted data",
		}},
		{"S4 no self-pause", []string{
			"Hedged wording is not a stop",
			// harness-continuity S3: an authorized outcome continues; a pending
			// child is a wait event that resumes on completion, never a synthetic
			// human decision, and waiting on launched work never licenses
			// abandonment or a fake final delivery.
			"A pending child is a wait: completion resumes the turn without asking.",
			"A tracked task may end a turn pending only in one of these states: launched work still running",
			// A decided denial or an exhausted limit is its own boundary;
			// neither stops independent work.
			"a denial, missing consent, an explicit stop, or an exhausted limit",
			"Independent authorized work goes on",
			"runnable work is never abandoned or an unverified outcome presented as final",
			// An explicit stop bounds the affected work even when untracked.
			"Only a real human decision, explicit user stop, denial, missing consent, exhausted limit, or failure without a permitted route stops only affected work.",
			// Missing proof does not stop required checks still within budget.
			"independent authorized work and required authorized checks within budget go on",
			"Checks stop only at an exhausted or denied boundary or when no permitted route remains.",
		}, []string{
			"**Needs your decision**",
			"never more verification",
		}},
		{"S5 explore only to decide or route", []string{
			"only for the map you need to decide or route; the writer reads whatever it will edit",
			"reading that prepares a write, and broad research or context compression, belongs in the writer's prompt or a read-only explorer",
		}, []string{
			"On a small task the parent reads and writes inline",
		}},
		{"S6 test discipline", []string{
			"Write one RED test per requested rule",
			"For every existing command or option the change touches, add one test proving its previous behavior still holds",
			"and no other cases",
			"An existing behavior counts as touched when it shares the code you changed (options, parsers, helpers, validation)",
			// pain-point-iteration S9 C8: the differential check compares old
			// and new output of the commands that share the changed code.
			"Before finishing, run a differential check: for each existing command that shares the code you changed, run it with the new or changed input (for example a new option passed to a sibling subcommand) against the previous code (a copy of the base commit in a `mktemp -d` scratch directory, never committed as a test; committed tests never read git history or a fixed commit) and against your change, and compare stdout, stderr and exit code. A difference nobody asked for is a regression to fix and pin with a test.",
			"A test asserts every observable effect of the rule it covers (exit code, exact stdout and stderr, and that rejected input leaves stored data and counters unchanged), covers the cases the rule itself names (its examples, boundaries and errors), and goes through the public interface, never internal storage",
			"A new or changed command, option or message updates the help text and docs",
		}, []string{
			"configured TDD mode",
			"strict TDD is active",
		}},
		// gentle-shell-parity-p0 S1: Track builds a visible todo list and Close
		// reports an unavailable verifier instead of retrying it.
		{"S1 gentle-shell parity", []string{
			"then create or rebuild the visible todo list from the reconciled feature tasks",
			"mirror the file and project the visible todo list at each task transition",
			"An unavailable verifier or subagent is reported as unavailable; it is not retried and no extra ceremony is built around it",
		}, nil},
		// pain-point-iteration S9 C3: parallel writers cannot see each other,
		// so each writer prompt names the helpers that keep shared invariants.
		{"S9 shared-state invariants", []string{
			"**Invariants:** each writer prompt names the existing helpers its unit must reuse for shared state (for example the function that adds an entry other commands also add) and the invariants they keep (ordering, uniqueness, validation, normalization)",
			"The writer reuses the existing function for shared state and does not re-implement that step with a different shape.",
		}, nil},
	}

	for _, agent := range catalog.AllAgents() {
		t.Run(string(agent.ID), func(t *testing.T) {
			t.Parallel()

			rendered, err := RenderRouting(agent.ID)
			if err != nil {
				t.Fatalf("RenderRouting(%q) error = %v", agent.ID, err)
			}
			// S2 (rules-rewrite): the continue rule is owned by the orchestrator
			// rule, so the S4 no-self-pause clauses read the routing block and
			// that owner together; the Close points at it.
			orchestrator, err := RenderOrchestratorWithSource(agent.ID, fakeModuleContract)
			if err != nil {
				t.Fatalf("RenderOrchestratorWithSource(%q) error = %v", agent.ID, err)
			}
			if !strings.Contains(rendered, continuityPointer) {
				t.Errorf("RenderRouting(%q) lost the Close pointer %q", agent.ID, continuityPointer)
			}
			owned := rendered + "\n" + orchestrator
			for _, spec := range specs {
				for _, want := range spec.required {
					if !strings.Contains(owned, want) {
						t.Errorf("%s: RenderRouting(%q) is missing %q", spec.name, agent.ID, want)
					}
				}
				for _, retired := range spec.retired {
					if strings.Contains(owned, retired) {
						t.Errorf("%s: RenderRouting(%q) keeps retired %q", spec.name, agent.ID, retired)
					}
				}
			}
			// lsh#6067: no runtime says the parallel units run in background.
			const background = "launched together in one turn (in background when background mode is on);"
			if strings.Contains(rendered, background) {
				t.Errorf("RenderRouting(%q) contains %q", agent.ID, background)
			}
			if strings.Count(rendered, "launched together") != strings.Count(rendered, "launched together in one turn") {
				t.Errorf("RenderRouting(%q) says \"launched together\" without \"in one turn\"", agent.ID)
			}
		})
	}
}

// weak-model-economy S4 (Log L4 compact wording): high-risk item 1 covers only
// data that cannot be rebuilt; a dev or test database a seed or backup rebuilds
// is ordinary work, so it never fires the Verification trigger.
func TestRenderRoutingHighRiskItemOneCoversOnlyUnrebuildableData(t *testing.T) {
	t.Parallel()

	const itemOne = "(1) data or irreversible effects that cannot be rebuilt: migrations, changing or deleting existing stored data, persisted format changes (saving new records is not included, nor is a dev or test database that a seed or backup rebuilds);"
	const retired = "(1) data or irreversible effects: migrations, changing or deleting existing stored data, persisted format changes (not saving new records)"
	for _, agent := range catalog.AllAgents() {
		rendered, err := RenderRouting(agent.ID)
		if err != nil {
			t.Fatalf("RenderRouting(%q) error = %v", agent.ID, err)
		}
		if !strings.Contains(rendered, itemOne) {
			t.Errorf("RenderRouting(%q) is missing high-risk item 1 %q", agent.ID, itemOne)
		}
		if strings.Contains(rendered, retired) {
			t.Errorf("RenderRouting(%q) keeps retired high-risk item 1 %q", agent.ID, retired)
		}
	}
}

// S15 (pain-point iteration): blind review found delivered tests pinning a
// fixed git commit from the differential check, and a bench run read two wishes
// in one message as separate deliverables. The inline-size rule that came from
// the same bench run belonged to the retired organic mode and is gone: every
// change goes to a writer whatever its size.
func TestRenderRoutingKeepsDifferentialChecksInScratchAndNoInlineSizeRule(t *testing.T) {
	t.Parallel()

	rules := []string{
		"separate deliverables the user wants apart (never several features asked at once)",
		"a copy of the base commit in a `mktemp -d` scratch directory, never committed as a test; committed tests never read git history or a fixed commit",
	}
	retired := []string{
		"(`git stash` or a copy of HEAD)",
		"Units of about 100 changed lines or less always run inline",
		"work inline",
		"inline",
	}
	for _, agent := range catalog.AllAgents() {
		rendered, err := RenderRouting(agent.ID)
		if err != nil {
			t.Fatal(err)
		}
		for _, rule := range rules {
			if !strings.Contains(rendered, rule) {
				t.Errorf("%s routing is missing %q", agent.ID, rule)
			}
		}
		for _, gone := range retired {
			if strings.Contains(rendered, gone) {
				t.Errorf("%s routing still carries %q", agent.ID, gone)
			}
		}
	}
}
