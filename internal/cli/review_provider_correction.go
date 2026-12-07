package cli

import (
	"context"
	"fmt"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewerprovider"
)

// maxReviewerResultAdmissionAttempts bounds one provider capture: the first
// invocation plus a single corrective re-invocation.
const maxReviewerResultAdmissionAttempts = 2

// reviewProviderCorrectiveFeedbackHeader opens the block appended to the
// original prompt for the corrective attempt.
const reviewProviderCorrectiveFeedbackHeader = "LSH_REVIEW_ADMISSION_FEEDBACK"

// reviewProviderCaptureRetryable reports, for one admission error, whether a
// corrective attempt may follow. A nil predicate retries every refusal.
type reviewProviderCaptureRetryable func(error) bool

// reviewProviderCaptureRefusedError is a refusal that followed a model output:
// both attempts were refused, or the corrective attempt could not be offered.
type reviewProviderCaptureRefusedError struct {
	err error
}

func (err *reviewProviderCaptureRefusedError) Error() string { return err.err.Error() }

func (err *reviewProviderCaptureRefusedError) Unwrap() error { return err.err }

// reviewProviderCorrectivePrompt appends the admission feedback block to the
// exact original prompt.
func reviewProviderCorrectivePrompt(original []byte, admission error) []byte {
	feedback := reviewProviderCorrectiveFeedbackHeader + "\n" +
		"Your previous result for this exact binding was rejected and nothing was admitted. Admission error: " + admission.Error() + "\n" +
		"This is the single corrective attempt. Three hard rules:\n" +
		"1. Return exactly one JSON object and nothing else: no prose, no code fence, no second object.\n" +
		"2. Close every object and array; a truncated payload is rejected.\n" +
		"3. Use only the fields declared in this prompt's output schema; any other field is rejected.\n" +
		reviewProviderCorrectiveFeedbackHeader + "_END\n"
	prompt := make([]byte, 0, len(original)+2+len(feedback))
	prompt = append(prompt, original...)
	prompt = append(prompt, "\n\n"...)
	return append(prompt, feedback...)
}

// reviewProviderCaptureContinuation is the STATUS command that re-offers the
// capture after a refusal.
func reviewProviderCaptureContinuation(runtime, lineage string) string {
	return r6StatusContinuationPrefix + " --agent " + runtime + " --lineage " + lineage + " --next-transition"
}

const r6StatusContinuationPrefix = "lsh review status --cwd <repo> --contract " + ReviewIntegrationContractV2

// reviewProviderCaptureRetry runs the adapter and admits its output, granting
// one corrective re-invocation when the first output is refused.
func reviewProviderCaptureRetry[T any](
	ctx context.Context,
	adapter reviewerprovider.Adapter,
	invocation reviewerprovider.Invocation,
	runtime string,
	admit func(context.Context, []byte) (T, error),
	preserve func(context.Context, int, error, []byte) string,
	continuation func() string,
	retryable reviewProviderCaptureRetryable,
) (T, []byte, error) {
	var zero T
	raw, err := adapter.Review(ctx, invocation)
	if err != nil {
		return zero, nil, fmt.Errorf("invoke provider reviewer: %w", err)
	}
	value, firstErr := admit(ctx, raw)
	if firstErr == nil {
		return value, raw, nil
	}
	if retryable != nil && !retryable(firstErr) {
		return zero, raw, firstErr
	}
	firstClause := preserve(ctx, 1, firstErr, raw)
	corrective := reviewProviderCorrectivePrompt(invocation.Prompt(), firstErr)
	if len(corrective) > reviewLensContextRuntimeBudget(runtime) {
		return zero, raw, &reviewProviderCaptureRefusedError{err: fmt.Errorf(
			"%w%s; the corrective re-invocation was skipped because its prompt exceeds the native reviewer context budget; re-query %s and run the reoffered capture",
			firstErr, firstClause, continuation())}
	}
	secondRaw, err := adapter.Review(ctx, invocation.WithPrompt(corrective))
	if err != nil {
		return zero, nil, fmt.Errorf("invoke provider reviewer on corrective attempt %d of %d: %w (attempt 1 was refused: %s%s)",
			maxReviewerResultAdmissionAttempts, maxReviewerResultAdmissionAttempts, err, firstErr.Error(), firstClause)
	}
	value, secondErr := admit(ctx, secondRaw)
	if secondErr == nil {
		return value, secondRaw, nil
	}
	secondClause := preserve(ctx, maxReviewerResultAdmissionAttempts, secondErr, secondRaw)
	return zero, secondRaw, &reviewProviderCaptureRefusedError{err: fmt.Errorf(
		"provider reviewer result was refused on both admission attempts: attempt 1: %s%s; corrective attempt %d: %w%s; re-query %s and run the reoffered capture",
		firstErr.Error(), firstClause, maxReviewerResultAdmissionAttempts, secondErr, secondClause, continuation())}
}
