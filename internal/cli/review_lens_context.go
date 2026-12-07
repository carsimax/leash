package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewerprovider"
	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// Lens-context block markers. The two header markers and the terminator are
// owned by reviewtransaction; the section markers belong to this command.
const (
	reviewLensContextBindingHeader = reviewtransaction.ReviewerBindingMarker
	reviewLensContextContextHeader = reviewtransaction.ReviewerContextMarker
	reviewLensContextTerminator    = reviewtransaction.ReviewerContextTerminator
	reviewLensContextInstruction   = "LSH_REVIEW_INSTRUCTION"
	reviewLensContextResultSchema  = "LSH_REVIEW_RESULT_SCHEMA"
	reviewLensContextNameStatus    = "LSH_REVIEW_NAME_STATUS"
	reviewLensContextNumstat       = "LSH_REVIEW_NUMSTAT"
	reviewLensContextPatch         = "LSH_REVIEW_PATCH"
	reviewLensContextGenerated     = "LSH_REVIEW_GENERATED"

	r7LensContextSectionEnd = "_END"
)

// Capture preflight identity, shared with the capture-result preflight.
const (
	reviewCapturePreflightSchema     = "lsh.review-capture-preflight/v1"
	reviewCapturePreflightCapability = "review.native_capture_preflight"
)

// reviewLensContextTimeout bounds one whole lens-context assembly.
const reviewLensContextTimeout = 120 * time.Second

// reviewLensContextByteBudget is the absolute ceiling of one block; the
// per-runtime budget is never larger than this.
const reviewLensContextByteBudget = reviewtransaction.MaxFrozenCandidateDiffBytes

// Typed refusal codes produced by the lens-context block and its authority.
const (
	r7LensCodeNotSelected          = "lens_context_lens_not_selected"
	r7LensCodeAmbiguous            = "lens_context_lens_ambiguous"
	r7LensCodeInspectionFailed     = "lens_context_inspection_failed"
	r7LensCodeEmptyPatch           = "lens_context_empty_patch"
	r7LensCodeBudgetExceeded       = "lens_context_budget_exceeded"
	r7LensCodeDeadlineExceeded     = "lens_context_deadline_exceeded"
	r7LensCodeCanceled             = "lens_context_canceled"
	r7LensCodeAuthorityUnavailable = "lens_context_authority_unavailable"
	r7LensCodeBindingStale         = "lens_context_binding_stale"
	r7LensCodeAfterCollection      = "lens_context_unavailable_after_collection"
)

// Recovery actions carried by lens-context refusals.
const (
	reviewLensContextRefreshAction = "ask the parent orchestrator to refresh the exact native next transition by running " +
		reviewNextTransitionRefreshCommand + ", then run this operation again with the tokens it returns"
	reviewLensContextBudgetAction = "immutable candidate evidence is never truncated and retrying this candidate cannot succeed; split the candidate into a chained sequence of smaller reviewable commits, each under the budget, then refresh the exact native next transition by running " +
		reviewNextTransitionRefreshCommand + " and execute the returned transition for the reduced scope"
	reviewLensContextStartBudgetRefreshCommand = "lsh review status --contract lsh.review-integration/v2 --next-transition --base-ref HEAD~1 --committed-only"
	reviewLensContextStartBudgetAction         = "no review authority was created, so nothing has to be abandoned or repaired; immutable candidate evidence is never truncated and retrying this exact candidate cannot succeed, so split it into a chained sequence of smaller reviewable commits, each under the budget; " +
		"from the repository with a smaller commit checked out, refresh the exact native next transition by running `" + reviewLensContextStartBudgetRefreshCommand + "` and execute the returned transition for the reduced scope"
	reviewLensContextStartRequestBudgetAction = "no review authority was created, so nothing has to be abandoned or repaired; the candidate alone fits the budget and the --request-context file is the oversized part, and it is never truncated, so shorten the request file or omit --request-context, then run this same review start again"
	reviewLensContextStartRequestShareAction  = "; the --request-context file counts against the same budget, so also shorten it or omit the flag"
	reviewLensContextEmptyPatchAction         = "one content-changing path produced no patch bytes at all, which no legitimate candidate does; refresh the exact native next transition by running " + reviewNextTransitionRefreshCommand +
		" and run this operation again, and if the same path keeps producing no patch treat it as a native inspection defect and stop retrying"
	reviewLensContextDeadlineAction = "refresh the exact native next transition by running " + reviewNextTransitionRefreshCommand +
		", then execute the returned transition once; if the same lens slot reaches the same deadline again, an identical retry cannot change its frozen scope or deadline, so split the candidate into a chained sequence of smaller reviewable commits, then refresh the exact native next transition by running " +
		reviewNextTransitionRefreshCommand + " and execute the returned transition for the reduced scope"
	// reviewLensContextConflictAction is kept for vocabulary parity; nothing
	// produces it today.
	reviewLensContextConflictAction         = "this frozen lens slot already recorded a reviewer context produced by a different mechanism, and audit history is never rewritten; produce this lens context by the same mechanism that already recorded one, or start a review for a fresh candidate by running " + reviewNextTransitionRefreshCommand
	reviewLensContextCollectionClosedAction = "reviewer lens context is produced only while its capture is still open; a capture already closed to correction, validation, escalation, or approval has no lens-context tokens to refresh -- run " +
		reviewNextTransitionRefreshCommand + " and read the admitted findings from its next_transition.correction_request.findings instead of retrying lens-context"
)

// Preflight reasons for START and provider-capture budget stops.
var (
	reviewLensContextStartBudgetReason = reviewPreflightReason{
		Code:       r7LensCodeBudgetExceeded,
		Message:    "The candidate's complete reviewer evidence exceeds the native context budget, so no review authority was created; review this change as smaller candidates that each fit under it.",
		NextAction: "stop",
	}
	reviewLensContextStartRequestBudgetReason = reviewPreflightReason{
		Code: r7LensCodeBudgetExceeded,
		// refusal:by-design operator-knowledge: only the operator can shorten or drop the request file they supplied
		Message:    "The candidate fits the native context budget, but with the --request-context file it does not, so no review authority was created; shorten the request file or omit --request-context.",
		NextAction: "stop",
	}
	reviewProviderCaptureBudgetReason = reviewPreflightReason{
		Code:       r7LensCodeBudgetExceeded,
		Message:    "The provider role request exceeds the native context budget and is never truncated, so retrying this candidate cannot succeed.",
		NextAction: "stop",
	}
)

// reviewLensContextProbeOutcome is the tri-state answer of a budget probe.
type reviewLensContextProbeOutcome int

const (
	r7LensContextRepresentable reviewLensContextProbeOutcome = iota
	r7LensContextOverBudget
	reviewLensContextUnproven
)

// reviewLensCandidateInspector is the read surface of a prepared frozen
// candidate.
type reviewLensCandidateInspector interface {
	FrozenCandidateContext() reviewtransaction.FrozenCandidateContext
	Inspect(context.Context, string, int, string) ([]byte, error)
	Close() error
}

// reviewLensContextDeps are the replaceable seams of lens-context assembly.
type reviewLensContextDeps struct {
	timeout  time.Duration
	resolve  func(context.Context, string, string, reviewtransaction.ReviewRepositoryContextBinding) (string, reviewtransaction.ReviewRepositoryContextBinding, error)
	discover func(context.Context, string, string, bool) (reviewtransaction.CompactStore, reviewtransaction.CompactRecord, error)
	prepare  func(reviewtransaction.SnapshotBuilder, context.Context, reviewtransaction.Snapshot) (reviewLensCandidateInspector, error)
	inspect  func(context.Context, reviewLensCandidateInspector, string, int, string) ([]byte, error)
	close    func(reviewLensCandidateInspector) error
}

// reviewLensContextBinding is the binding line of a lens block. The request
// context travels with it but is never serialized.
type reviewLensContextBinding struct {
	Lineage           string `json:"lineage"`
	Target            string `json:"target"`
	Lens              string `json:"lens"`
	Order             int    `json:"order"`
	Revision          string `json:"revision"`
	RepositoryContext string `json:"repository_context"`
	SubjectHash       string `json:"subject_hash"`
	requestContext    string
}

// reviewLensAuthority is a resolved lens slot with its open inspector. The
// caller owns the inspector and must close it.
type reviewLensAuthority struct {
	Store        reviewtransaction.CompactStore
	Binding      reviewLensContextBinding
	Subject      reviewtransaction.ArtifactSubject
	Frozen       reviewtransaction.FrozenCandidateContext
	Inspector    reviewLensCandidateInspector
	RuntimeAgent string
}

// reviewCapturePreflightResult describes the frozen capture surface of one
// lens slot.
type reviewCapturePreflightResult struct {
	Schema              string                                       `json:"schema"`
	Capability          string                                       `json:"capability"`
	RepositoryRoot      string                                       `json:"repository_root,omitempty"`
	LineageID           string                                       `json:"lineage_id"`
	TargetIdentity      string                                       `json:"target_identity"`
	Lens                string                                       `json:"lens"`
	SelectedOrder       int                                          `json:"selected_order"`
	ArtifactSubject     reviewtransaction.ArtifactSubject            `json:"artifact_subject"`
	BaseTree            string                                       `json:"base_tree"`
	CandidateTree       string                                       `json:"candidate_tree"`
	ChangedPathManifest []reviewtransaction.ChangedPathManifestEntry `json:"changed_path_manifest"`
}

// reviewLensContextNumstatEntry holds the counts numstat reported for a path.
type reviewLensContextNumstatEntry struct {
	additions int
	deletions int
	binary    bool
}

// reviewLensContextGeneratedSummary is the one-line metadata stand-in for a
// generated path whose content hunks are withheld.
type reviewLensContextGeneratedSummary struct {
	Path              string                                `json:"path"`
	Status            reviewtransaction.CandidatePathStatus `json:"status"`
	Additions         int                                   `json:"additions"`
	Deletions         int                                   `json:"deletions"`
	OldMode           string                                `json:"old_mode"`
	NewMode           string                                `json:"new_mode"`
	Deleted           bool                                  `json:"deleted"`
	TypeChanged       bool                                  `json:"type_changed"`
	ModeOnly          bool                                  `json:"mode_only"`
	IntendedUntracked bool                                  `json:"intended_untracked"`
	Binary            bool                                  `json:"binary"`
	OldObjectID       string                                `json:"old_object_id"`
	NewObjectID       string                                `json:"new_object_id"`
	Generated         bool                                  `json:"generated"`
	ContentOmitted    bool                                  `json:"content_omitted"`
	Disclosure        string                                `json:"content_disclosure"`
}

const r7GeneratedContentDisclosure = "the reviewer did not receive and did not examine content hunks; blob IDs identify bytes, not their correctness"

// reviewLensContextError is the typed lens-context refusal.
type reviewLensContextError struct {
	Code   string
	Action string
}

func (err *reviewLensContextError) Error() string {
	return err.Code + ": provider-owned reviewer lens context was not produced; " + err.Action
}

// reviewLensContextRefusal returns a preflight-classified typed refusal.
func reviewLensContextRefusal(code, action string) error {
	return reviewPreflightError(&reviewLensContextError{Code: code, Action: action})
}

// reviewLensContextDeadline reports a deadline or cancellation seen either on
// the context or in err; a deadline takes precedence.
func reviewLensContextDeadline(ctx context.Context, err error) error {
	var ctxErr error
	if ctx != nil {
		ctxErr = ctx.Err()
	}
	if errors.Is(ctxErr, context.DeadlineExceeded) || errors.Is(err, context.DeadlineExceeded) {
		return reviewLensContextRefusal(r7LensCodeDeadlineExceeded, reviewLensContextDeadlineAction)
	}
	if errors.Is(ctxErr, context.Canceled) || errors.Is(err, context.Canceled) {
		return reviewLensContextRefusal(r7LensCodeCanceled, reviewLensContextRefreshAction)
	}
	return nil
}

// reviewLensContextInspectionFailure classifies a failed read of the frozen
// candidate.
func reviewLensContextInspectionFailure(ctx context.Context, err error) error {
	if refusal := reviewLensContextDeadline(ctx, err); refusal != nil {
		return refusal
	}
	return reviewLensContextRefusal(r7LensCodeInspectionFailed, reviewLensContextRefreshAction)
}

// reviewLensContextCleanup closes the inspector exactly once. A failed close
// discards the result; on its own it is reported as an inspection failure no
// matter what state the operation context is in.
func reviewLensContextCleanup[T any](_ context.Context, result T, operationErr error, close func() error) (T, error) {
	closeErr := close()
	if closeErr == nil {
		return result, operationErr
	}
	var zero T
	if operationErr != nil {
		return zero, errors.Join(operationErr, closeErr)
	}
	return zero, errors.Join(reviewLensContextRefusal(r7LensCodeInspectionFailed, reviewLensContextRefreshAction), closeErr)
}

// reviewIsLensContextBudgetRefusal reports whether err carries the lens
// budget refusal.
func reviewIsLensContextBudgetRefusal(err error) bool {
	var refusal *reviewLensContextError
	return errors.As(err, &refusal) && refusal.Code == r7LensCodeBudgetExceeded
}

// reviewLensContextRuntimeBudget is the byte budget of one block for runtime.
func reviewLensContextRuntimeBudget(runtime string) int {
	return min(reviewLensContextByteBudget, reviewerprovider.RuntimeContextBudget(model.AgentID(runtime)))
}

// reviewEffectiveRuntime prefers the declared runtime over the frozen one.
func reviewEffectiveRuntime(declared model.AgentID, frozen string) model.AgentID {
	if declared != "" {
		return declared
	}
	return model.AgentID(frozen)
}

// reviewLensContextDependencies returns the production seams.
func reviewLensContextDependencies() reviewLensContextDeps {
	return reviewLensContextDeps{
		timeout:  reviewLensContextTimeout,
		resolve:  reviewtransaction.ResolveReviewRepositoryContextBinding,
		discover: discoverCompactFacadeReview,
		prepare: func(builder reviewtransaction.SnapshotBuilder, ctx context.Context, snapshot reviewtransaction.Snapshot) (reviewLensCandidateInspector, error) {
			inspector, err := builder.PrepareCandidateInspector(ctx, snapshot)
			if err != nil {
				return nil, err
			}
			return inspector, nil
		},
		inspect: func(ctx context.Context, inspector reviewLensCandidateInspector, operation string, pathIndex int, side string) ([]byte, error) {
			return inspector.Inspect(ctx, operation, pathIndex, side)
		},
		close: func(inspector reviewLensCandidateInspector) error {
			return inspector.Close()
		},
	}
}

const r7LensContextDetails = "Emit the finished reviewer lens context for one selected lens.\n\n" +
	"Form: --cwd <repo> --repository-context <handle> --lineage <id> --target <sha256> --expected-revision <sha256> --lens <lens>\n\n" +
	"Every token is carried verbatim by the collect transition; nothing else is accepted, and nothing is left for the caller to assemble."

// RunReviewLensContext prints the finished reviewer block for one selected
// lens. It persists nothing: no audit note and no delivery state.
func RunReviewLensContext(args []string, stdout io.Writer) error {
	payload, err := runReviewLensContext(args, stdout, reviewLensContextDependencies())
	if err != nil || len(payload) == 0 {
		return err
	}
	_, err = stdout.Write(payload)
	return err
}

func runReviewLensContext(args []string, help io.Writer, deps reviewLensContextDeps) (payload []byte, err error) {
	flags := newReviewFlagSet("review lens-context", help, r7LensContextDetails)
	cwd := flags.String("cwd", ".", "repository path the provider-issued context is verified against")
	revisionFlag := flags.String("expected-revision", "", "exact reviewing authority revision")
	lensFlag := flags.String("lens", "", "exact selected lens")
	lineageFlag := flags.String("lineage", "", "exact review lineage identifier")
	contextFlag := flags.String("repository-context", "", "opaque provider-issued repository context")
	targetFlag := flags.String("target", "", "exact frozen target identity")
	if err := parseReviewFlags(flags, args); err != nil {
		return nil, err
	}
	if reviewHelpRequested(args) {
		return nil, nil
	}
	handle := strings.TrimSpace(*contextFlag)
	lens := strings.TrimSpace(*lensFlag)
	lineage := strings.TrimSpace(*lineageFlag)
	target := strings.TrimSpace(*targetFlag)
	revision := strings.TrimSpace(*revisionFlag)
	if flags.NArg() != 0 || handle == "" || lens == "" || lineage == "" || target == "" || revision == "" {
		return nil, reviewPreflightError(errors.New("review lens-context requires the exact provider-issued repository context, lineage, target, expected revision, and lens carried by the collect transition; run `lsh review lens-context --help` for the closed command form"))
	}

	ctx, cancel := context.WithTimeout(reviewtransaction.WithGitIdentityMemo(context.Background()), deps.timeout)
	defer cancel()
	authority, err := resolveReviewLensAuthority(ctx, deps, *cwd, handle, lens, reviewtransaction.ReviewRepositoryContextBinding{
		LineageID: lineage, TargetIdentity: target, Revision: revision,
	})
	if err != nil {
		return nil, err
	}
	block, blockErr := reviewLensContextBlock(ctx, deps, authority.Inspector, authority.Binding, authority.Subject, authority.Frozen, authority.RuntimeAgent)
	if blockErr == nil {
		if late := reviewLensContextDeadline(ctx, nil); late != nil {
			block, blockErr = nil, late
		}
	}
	return reviewLensContextCleanup(ctx, block, blockErr, func() error { return deps.close(authority.Inspector) })
}

// reviewLensContextSelectedOrder recovers the selected order of lens.
func reviewLensContextSelectedOrder(selected []string, lens string) (int, error) {
	order, matches := -1, 0
	for index, candidate := range selected {
		if candidate != lens {
			continue
		}
		if matches == 0 {
			order = index
		}
		matches++
	}
	switch {
	case matches == 0:
		return 0, reviewLensContextRefusal(r7LensCodeNotSelected, reviewLensContextRefreshAction)
	case matches > 1:
		return 0, reviewLensContextRefusal(r7LensCodeAmbiguous, reviewLensContextRefreshAction)
	}
	return order, nil
}

// resolveReviewLensAuthority verifies the opaque binding against the live
// reviewing authority and opens the frozen candidate for the selected lens.
func resolveReviewLensAuthority(ctx context.Context, deps reviewLensContextDeps, repo, repositoryContext, lens string, requested reviewtransaction.ReviewRepositoryContextBinding) (reviewLensAuthority, error) {
	root, resolved, err := deps.resolve(ctx, repo, repositoryContext, requested)
	if err != nil {
		if refusal := reviewLensContextDeadline(ctx, err); refusal != nil {
			return reviewLensAuthority{}, refusal
		}
		return reviewLensAuthority{}, reviewRepositoryContextResolutionFailure(err)
	}
	store, record, err := deps.discover(ctx, root, resolved.LineageID, false)
	if err != nil {
		if refusal := reviewLensContextDeadline(ctx, err); refusal != nil {
			return reviewLensAuthority{}, refusal
		}
		return reviewLensAuthority{}, reviewLensContextRefusal(r7LensCodeAuthorityUnavailable, reviewLensContextRefreshAction)
	}
	state := record.State
	if state.InitialSnapshot.Identity != resolved.TargetIdentity {
		return reviewLensAuthority{}, reviewLensContextRefusal(r7LensCodeBindingStale, reviewLensContextRefreshAction)
	}
	if state.State != reviewtransaction.StateReviewing {
		return reviewLensAuthority{}, reviewLensContextRefusal(r7LensCodeAfterCollection, reviewLensContextCollectionClosedAction)
	}
	if state.CapturePhaseRevision != resolved.Revision {
		return reviewLensAuthority{}, reviewLensContextRefusal(r7LensCodeBindingStale, reviewLensContextRefreshAction)
	}
	order, err := reviewLensContextSelectedOrder(state.SelectedLenses, lens)
	if err != nil {
		return reviewLensAuthority{}, err
	}
	inspector, err := deps.prepare(reviewtransaction.SnapshotBuilder{Repo: root}, ctx, state.InitialSnapshot)
	if err != nil {
		return reviewLensAuthority{}, reviewLensContextInspectionFailure(ctx, err)
	}
	frozen := inspector.FrozenCandidateContext()
	subject, err := reviewtransaction.NewArtifactSubject(state, state.CapturePhaseRevision, frozen, lens, order, "")
	if err != nil {
		return reviewLensAuthority{}, reviewLensContextInspectionFailure(ctx, errors.Join(err, inspector.Close()))
	}
	return reviewLensAuthority{
		Store: store,
		Binding: reviewLensContextBinding{
			Lineage:           resolved.LineageID,
			Target:            resolved.TargetIdentity,
			Lens:              lens,
			Order:             order,
			Revision:          resolved.Revision,
			RepositoryContext: repositoryContext,
			SubjectHash:       subject.SubjectHash,
			requestContext:    reviewFrozenRequestContext(state),
		},
		Subject:      subject,
		Frozen:       frozen,
		Inspector:    inspector,
		RuntimeAgent: state.RuntimeAgent,
	}, nil
}

// r7LensContextBlockWriter accumulates sections while charging each one
// against the remaining byte budget.
type r7LensContextBlockWriter struct {
	buffer    bytes.Buffer
	remaining int
}

func (writer *r7LensContextBlockWriter) section(header, footer, body string) error {
	rendered := header + "\n" + strings.TrimSpace(body) + "\n" + footer + "\n"
	writer.remaining -= len(rendered)
	if writer.remaining < 0 {
		return reviewLensContextRefusal(r7LensCodeBudgetExceeded, reviewLensContextBudgetAction)
	}
	writer.buffer.WriteString(rendered)
	return nil
}

// reviewLensContextBlock renders the complete reviewer block for one lens,
// or refuses without returning any part of it.
func reviewLensContextBlock(ctx context.Context, deps reviewLensContextDeps, inspector reviewLensCandidateInspector, binding reviewLensContextBinding, subject reviewtransaction.ArtifactSubject, frozen reviewtransaction.FrozenCandidateContext, runtime string) ([]byte, error) {
	manifest := frozen.ChangedPathManifest
	instruction, err := reviewLensContextInstructionText(binding, len(manifest))
	if err != nil {
		return nil, err
	}
	bindingJSON, err := json.Marshal(binding)
	if err != nil {
		return nil, reviewLensContextInspectionFailure(ctx, err)
	}
	preflightJSON, err := json.Marshal(reviewCapturePreflightResult{
		Schema:              reviewCapturePreflightSchema,
		Capability:          reviewCapturePreflightCapability,
		LineageID:           binding.Lineage,
		TargetIdentity:      binding.Target,
		Lens:                binding.Lens,
		SelectedOrder:       binding.Order,
		ArtifactSubject:     subject,
		BaseTree:            frozen.BaseTree,
		CandidateTree:       frozen.CandidateTree,
		ChangedPathManifest: append([]reviewtransaction.ChangedPathManifestEntry(nil), manifest...),
	})
	if err != nil {
		return nil, reviewLensContextInspectionFailure(ctx, err)
	}

	writer := &r7LensContextBlockWriter{remaining: reviewLensContextRuntimeBudget(runtime)}
	bindingLine := reviewLensContextBindingHeader + " " + string(bindingJSON) + "\n"
	contextLine := reviewLensContextContextHeader + " " + string(preflightJSON) + "\n"
	writer.remaining -= len(bindingLine) + len(contextLine) + len(reviewLensContextTerminator) + 1
	if writer.remaining < 0 {
		return nil, reviewLensContextRefusal(r7LensCodeBudgetExceeded, reviewLensContextBudgetAction)
	}
	writer.buffer.WriteString(bindingLine)
	writer.buffer.WriteString(contextLine)

	if err := writer.section(reviewLensContextInstruction, reviewLensContextInstruction+r7LensContextSectionEnd, instruction); err != nil {
		return nil, err
	}
	if binding.requestContext != "" {
		if err := writer.section(reviewLensContextRequestContext, reviewLensContextRequestContext+r7LensContextSectionEnd, binding.requestContext); err != nil {
			return nil, err
		}
	}
	if err := writer.section(reviewLensContextResultSchema, reviewLensContextResultSchema+r7LensContextSectionEnd, reviewtransaction.ReviewerResultSchema); err != nil {
		return nil, err
	}
	nameStatus, err := deps.inspect(ctx, inspector, "name-status", -1, "")
	if err != nil {
		return nil, reviewLensContextInspectionFailure(ctx, err)
	}
	if err := writer.section(reviewLensContextNameStatus, reviewLensContextNameStatus+r7LensContextSectionEnd, string(nameStatus)); err != nil {
		return nil, err
	}
	numstat, err := deps.inspect(ctx, inspector, "numstat", -1, "")
	if err != nil {
		return nil, reviewLensContextInspectionFailure(ctx, err)
	}
	stats, err := reviewLensContextParseNumstat(numstat, manifest)
	if err != nil {
		return nil, reviewLensContextInspectionFailure(ctx, err)
	}
	if err := writer.section(reviewLensContextNumstat, reviewLensContextNumstat+r7LensContextSectionEnd, string(numstat)); err != nil {
		return nil, err
	}
	for index, entry := range manifest {
		if reviewLensContextOmitsContent(entry) {
			summary, err := reviewLensContextGeneratedSummaryFor(index, entry, frozen, stats)
			if err != nil {
				return nil, reviewLensContextInspectionFailure(ctx, err)
			}
			header := fmt.Sprintf("%s %d %s", reviewLensContextGenerated, index, entry.Path)
			if err := writer.section(header, reviewLensContextGenerated+r7LensContextSectionEnd, string(summary)); err != nil {
				return nil, err
			}
			continue
		}
		patch, err := deps.inspect(ctx, inspector, "patch", index, "")
		if err != nil {
			return nil, reviewLensContextInspectionFailure(ctx, err)
		}
		if len(bytes.TrimSpace(patch)) == 0 && !entry.ModeOnly && !entry.Deleted {
			return nil, reviewLensContextRefusal(r7LensCodeEmptyPatch, reviewLensContextEmptyPatchAction)
		}
		header := fmt.Sprintf("%s %d %s", reviewLensContextPatch, index, entry.Path)
		if err := writer.section(header, reviewLensContextPatch+r7LensContextSectionEnd, string(patch)); err != nil {
			return nil, err
		}
	}
	writer.buffer.WriteString(reviewLensContextTerminator + "\n")
	return writer.buffer.Bytes(), nil
}

// r7LensContextInstructionFormat is the reviewer charge. Its verbs are the
// lens title, lens focus, patch marker, manifest path count, context marker,
// severity rules, request paragraph and result-schema marker.
const r7LensContextInstructionFormat = `You are the %s lens of one bounded lsh review. %s

Scope. The %s sections below are the complete and only view of this candidate: all %d changed paths are represented in the canonical manifest order carried by %s. Authored paths and dependency lockfiles carry full immutable patches; other generated paths carry immutable metadata summaries without content hunks. Do not read the working tree, the index, HEAD, or any other file, and do not run any command. Nothing outside these sections is part of this candidate, and anything you cannot see here is not evidence.

Causality. Report only what this candidate caused. Give every BLOCKER or CRITICAL finding an evidence_class and a causal_disposition, and mark what the base already contained as pre-existing or base-only rather than as a blocker.

%s%s

Return. Emit exactly one JSON object and nothing else: no prose before or after it, no markdown fence, no task envelope. It must validate against the schema in %s. When you inspected the complete candidate, set inspection.status to "completed" and inspection.paths to the complete unique unordered set of every manifest path. When you could not inspect the candidate, set inspection.status to "unavailable", leave inspection.paths empty, and set inspection.reason to a non-empty explanation -- inspection.status and inspection.reason are the typed signal admission reads for this decision; evidence prose is not a substitute for them. Each finding location is one path:line or path:start-end inclusive span. findings and evidence must both be present, and evidence must be non-empty.

Citations. Every finding location, and every path cited inside an evidence string or a proof_refs entry, must be a repository-relative path exactly as it appears in the changed-path manifest, optionally with :line or :start-end. Never cite absolute paths, bare file basenames without their directory, or non-path colon-number shapes such as host:port. Any token shaped like path:line is validated against the frozen repository, and one unknown path rejects the entire result. A finding whose causal_disposition is introduced, behavior-activated, or worsened must anchor its location entirely within lines this candidate changed: every line of a path:start-end span is validated as candidate-changed, one unchanged context line in the span rejects the entire result, and observations about unchanged code belong under pre-existing or base-only instead. When the candidate's own content contains a path-shaped literal that is not a real repository path (for example a traversal or fixture token inside a test), never reproduce that token in evidence or proof_refs: describe it in words and cite the manifest file and line that contain it.

Honesty. If you could not inspect the candidate, set inspection.status to "unavailable" with a non-empty inspection.reason explaining why, and do not return a clean result: an access failure is not a completed inspection. Describing the failure only in evidence while leaving inspection.status as "completed" is a false completion: admission refuses it when the prose reports an inaccessible candidate, and otherwise cannot recover from it.`

// reviewLensContextInstructionText renders the reviewer instruction for the
// binding's lens over a manifest of paths entries.
func reviewLensContextInstructionText(binding reviewLensContextBinding, paths int) (string, error) {
	title, focus, ok := reviewtransaction.LensMandate(binding.Lens)
	if !ok {
		return "", reviewLensContextRefusal(r7LensCodeNotSelected, reviewLensContextRefreshAction)
	}
	request := ""
	if binding.requestContext != "" {
		request = reviewRequestContextInstruction(binding.requestContext)
	}
	return fmt.Sprintf(r7LensContextInstructionFormat, title, focus, reviewLensContextPatch, paths, reviewLensContextContextHeader,
		reviewerprovider.SeverityRules, request, reviewLensContextResultSchema), nil
}

// reviewLensContextParseNumstat parses a numstat payload and checks that it
// covers exactly the manifest paths.
func reviewLensContextParseNumstat(payload []byte, manifest []reviewtransaction.ChangedPathManifestEntry) (map[string]reviewLensContextNumstatEntry, error) {
	known := make(map[string]bool, len(manifest))
	for _, entry := range manifest {
		known[entry.Path] = true
	}
	stats := make(map[string]reviewLensContextNumstatEntry, len(manifest))
	text := strings.TrimSuffix(string(payload), "\n")
	for _, line := range strings.Split(text, "\n") {
		if line == "" {
			continue
		}
		fields := strings.SplitN(line, "\t", 3)
		if len(fields) < 3 {
			// refusal:by-design world-action: malformed immutable Git output is a native inspection defect, not an operator input
			return nil, fmt.Errorf("immutable numstat metadata is malformed: %q", line)
		}
		path := fields[2]
		if strings.HasPrefix(path, `"`) {
			unquoted, err := strconv.Unquote(path)
			if err != nil {
				return nil, fmt.Errorf("decode immutable numstat path %q: %w", path, err)
			}
			path = unquoted
		}
		if !known[path] {
			// refusal:by-design world-action: numstat naming a path outside the frozen manifest is a native inspection defect
			return nil, fmt.Errorf("immutable numstat metadata names unexpected path %q", path)
		}
		if _, seen := stats[path]; seen {
			// refusal:by-design world-action: duplicated immutable numstat rows are a native inspection defect
			return nil, fmt.Errorf("immutable numstat metadata repeats path %q", path)
		}
		additionsText, deletionsText := fields[0], fields[1]
		if additionsText == "-" || deletionsText == "-" {
			if additionsText != deletionsText {
				// refusal:by-design world-action: half-binary immutable numstat rows are a native inspection defect
				return nil, fmt.Errorf("immutable numstat metadata has incomplete binary counts for %q", path)
			}
			stats[path] = reviewLensContextNumstatEntry{binary: true}
			continue
		}
		additions, err := strconv.Atoi(additionsText)
		if err != nil || additions < 0 {
			// refusal:by-design world-action: invalid immutable numstat counts are a native inspection defect
			return nil, fmt.Errorf("immutable numstat additions for %q are invalid", path)
		}
		deletions, err := strconv.Atoi(deletionsText)
		if err != nil || deletions < 0 {
			// refusal:by-design world-action: invalid immutable numstat counts are a native inspection defect
			return nil, fmt.Errorf("immutable numstat deletions for %q are invalid", path)
		}
		stats[path] = reviewLensContextNumstatEntry{additions: additions, deletions: deletions}
	}
	if len(stats) != len(known) {
		// refusal:by-design world-action: numstat that misses frozen manifest paths is a native inspection defect
		return nil, fmt.Errorf("immutable numstat metadata covers %d paths, want %d", len(stats), len(known))
	}
	return stats, nil
}

// reviewLensContextOmitsContent reports whether an entry is summarized
// instead of carrying its patch: generated paths other than dependency
// lockfiles.
func reviewLensContextOmitsContent(entry reviewtransaction.ChangedPathManifestEntry) bool {
	return entry.Generated && !reviewtransaction.IsDependencyLockCandidatePath(entry.Path)
}

// reviewLensContextGeneratedSummaryFor renders the compact summary line of a
// generated manifest entry.
func reviewLensContextGeneratedSummaryFor(index int, entry reviewtransaction.ChangedPathManifestEntry, frozen reviewtransaction.FrozenCandidateContext, stats map[string]reviewLensContextNumstatEntry) ([]byte, error) {
	oldObjectID, newObjectID, ok := frozen.CandidatePathObjectIDs(index)
	if !ok {
		// refusal:by-design world-action: a frozen candidate without blob identities is a native inspection defect
		return nil, errors.New("generated path has no immutable blob identities")
	}
	counts, ok := stats[entry.Path]
	if !ok {
		// refusal:by-design world-action: a generated path missing from immutable numstat is a native inspection defect
		return nil, errors.New("generated path has no immutable numstat metadata")
	}
	return json.Marshal(reviewLensContextGeneratedSummary{
		Path:              entry.Path,
		Status:            entry.Status,
		Additions:         counts.additions,
		Deletions:         counts.deletions,
		OldMode:           entry.OldMode,
		NewMode:           entry.NewMode,
		Deleted:           entry.Deleted,
		TypeChanged:       entry.TypeChanged,
		ModeOnly:          entry.ModeOnly,
		IntendedUntracked: entry.IntendedUntracked,
		Binary:            counts.binary,
		OldObjectID:       oldObjectID,
		NewObjectID:       newObjectID,
		Generated:         true,
		ContentOmitted:    true,
		Disclosure:        r7GeneratedContentDisclosure,
	})
}

// reviewLensContextBudgetProbe measures every selected lens block, and then
// the provider role envelope floor, against the state's frozen runtime. The
// runtime argument is not consulted.
func reviewLensContextBudgetProbe(ctx context.Context, deps reviewLensContextDeps, repo string, state reviewtransaction.CompactState, revision string, _ model.AgentID) (reviewLensContextProbeOutcome, error) {
	ctx, cancel := context.WithTimeout(ctx, deps.timeout)
	defer cancel()
	inspector, err := deps.prepare(reviewtransaction.SnapshotBuilder{Repo: repo}, ctx, state.InitialSnapshot)
	if err != nil {
		return reviewLensContextUnproven, err
	}
	defer func() { _ = deps.close(inspector) }()
	handle, err := reviewtransaction.DeriveReviewRepositoryContextHandle(ctx, repo, reviewtransaction.ReviewRepositoryContextBinding{
		LineageID: state.LineageID, TargetIdentity: state.InitialSnapshot.Identity, Revision: revision,
	})
	if err != nil {
		return reviewLensContextUnproven, err
	}
	frozen := inspector.FrozenCandidateContext()
	requestContext := reviewFrozenRequestContext(state)
	for order, lens := range state.SelectedLenses {
		subject, err := reviewtransaction.NewArtifactSubject(state, revision, frozen, lens, order, "")
		if err != nil {
			return reviewLensContextUnproven, err
		}
		binding := reviewLensContextBinding{
			Lineage: state.LineageID, Target: state.InitialSnapshot.Identity, Lens: lens, Order: order, Revision: revision,
			RepositoryContext: handle, SubjectHash: subject.SubjectHash, requestContext: requestContext,
		}
		if _, err := reviewLensContextBlock(ctx, deps, inspector, binding, subject, frozen, state.RuntimeAgent); err != nil {
			if reviewIsLensContextBudgetRefusal(err) {
				return r7LensContextOverBudget, nil
			}
			return reviewLensContextUnproven, err
		}
	}
	policy := ""
	if state.FrozenPolicyContent != nil {
		policy = *state.FrozenPolicyContent
	}
	if err := reviewProviderRoleEnvelopeFloor(ctx, repo, state.RuntimeAgent, policy, requestContext, state.InitialSnapshot); err != nil {
		if reviewIsLensContextBudgetRefusal(err) {
			return r7LensContextOverBudget, nil
		}
		return reviewLensContextUnproven, err
	}
	return r7LensContextRepresentable, nil
}

// reviewLensContextStatusBudgetExhausted is true only when the probe proves
// the candidate over budget.
func reviewLensContextStatusBudgetExhausted(ctx context.Context, repo string, state reviewtransaction.CompactState, revision string, runtime model.AgentID) bool {
	outcome, _ := reviewLensContextBudgetProbe(ctx, reviewLensContextDependencies(), repo, state, revision, runtime)
	return outcome == r7LensContextOverBudget
}

// reviewLensContextCompactAtomicStartBudgetRefusal refuses an atomic START
// whose candidate cannot be represented for some selected lens.
func reviewLensContextCompactAtomicStartBudgetRefusal(ctx context.Context, repo string, request reviewtransaction.CompactAtomicStartRequest) error {
	if len(request.Binding.SelectedLenses) == 0 && len(request.State.SelectedLenses) == 0 {
		return nil
	}
	state := request.State
	binding := request.Binding
	binding.SelectedLenses = append([]string(nil), request.Binding.SelectedLenses...)
	state.InitialAtomicStart = &binding
	revision, err := reviewtransaction.CompactRevisionForState(state)
	if err != nil {
		return reviewPreflightError(fmt.Errorf("derive compact atomic START reviewer-context binding: %w", err))
	}
	runtime := model.AgentID(state.RuntimeAgent)
	outcome, _ := reviewLensContextBudgetProbe(ctx, reviewLensContextDependencies(), repo, state, revision, runtime)
	if outcome != r7LensContextOverBudget {
		return nil
	}
	if reviewFrozenRequestContext(state) == "" {
		return reviewPreflightRefusal(reviewLensContextStartBudgetReason,
			&reviewLensContextError{Code: r7LensCodeBudgetExceeded, Action: reviewLensContextStartBudgetAction})
	}
	withoutRequest := state
	withoutRequest.FrozenRequestContext = nil
	alone, _ := reviewLensContextBudgetProbe(ctx, reviewLensContextDependencies(), repo, withoutRequest, revision, runtime)
	if alone == r7LensContextRepresentable {
		return reviewPreflightRefusal(reviewLensContextStartRequestBudgetReason,
			&reviewLensContextError{Code: r7LensCodeBudgetExceeded, Action: reviewLensContextStartRequestBudgetAction})
	}
	return reviewPreflightRefusal(reviewLensContextStartBudgetReason,
		&reviewLensContextError{Code: r7LensCodeBudgetExceeded, Action: reviewLensContextStartBudgetAction + reviewLensContextStartRequestShareAction})
}
