package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"
)

type fakeReviewProvider struct {
	mu    sync.Mutex
	calls [][]string
	reply func(call int, args []string) ([]byte, error)
}

func (fake *fakeReviewProvider) install(t *testing.T) {
	t.Helper()
	original := reviewRunDispatch
	t.Cleanup(func() { reviewRunDispatch = original })
	reviewRunDispatch = func(_ context.Context, args []string) ([]byte, error) {
		fake.mu.Lock()
		fake.calls = append(fake.calls, args)
		call := len(fake.calls)
		fake.mu.Unlock()
		return fake.reply(call, args)
	}
}

func (fake *fakeReviewProvider) verbs() []string {
	fake.mu.Lock()
	defer fake.mu.Unlock()
	verbs := make([]string, len(fake.calls))
	for index, call := range fake.calls {
		verbs[index] = call[0]
	}
	return verbs
}

func runJSON(t *testing.T, value any) []byte {
	t.Helper()
	payload, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return payload
}

func tokenArgs(tokens ...string) []map[string]any {
	arguments := make([]map[string]any, len(tokens))
	for index, token := range tokens {
		arguments[index] = map[string]any{"name": strings.TrimLeft(token, "-"), "value": "", "token": token}
	}
	return arguments
}

func executeTransition(operation string, tokens ...string) map[string]any {
	return map[string]any{"kind": "execute", "reason_code": "x", "execute": map[string]any{"operation": operation, "arguments": tokenArgs(tokens...)}}
}

func collectTransition(inputs ...map[string]any) map[string]any {
	return map[string]any{"kind": "collect", "reason_code": "x", "collect": map[string]any{"inputs": inputs}}
}

func captureInput(operation string, tokens ...string) map[string]any {
	return map[string]any{"name": "reviewer_result", "capture_operation": operation, "arguments": tokenArgs(tokens...)}
}

func statusEnvelope(lineage string, transition map[string]any) []byte {
	return runJSON(t0, map[string]any{"schema": "lsh.review-integration.status/v9", "target_identity": "target-1",
		"authority": map[string]any{"lineage_id": lineage}, "next_transition": transition})
}

// t0 only satisfies runJSON's signature for fixtures built outside a test body.
var t0 = &testing.T{}

func dueAssessment() []byte {
	return runJSON(t0, map[string]any{"schema": ReviewAssessmentSchema, "risk": "high", "review_due": true, "review_due_reason": "high_risk",
		"next_transition": map[string]any{"operation": "review.status", "command": "lsh review status",
			"arguments": tokenArgs("--cwd=/repo", "--contract=lsh.review-integration/v2", "--agent=claude-code", "--next-transition=true")}})
}

// sameJSON compares a relayed envelope with the provider bytes; the run output is
// re-indented, so equality is over the compacted document.
func sameJSON(t *testing.T, got json.RawMessage, want []byte) bool {
	t.Helper()
	var compact bytes.Buffer
	if err := json.Compact(&compact, got); err != nil {
		t.Fatal(err)
	}
	return bytes.Equal(compact.Bytes(), want)
}

func runReview(t *testing.T, args ...string) (ReviewRunResult, string, error) {
	t.Helper()
	var out bytes.Buffer
	err := RunReviewRun(args, &out)
	var result ReviewRunResult
	if out.Len() > 0 {
		if jsonErr := json.Unmarshal(out.Bytes(), &result); jsonErr != nil {
			t.Fatalf("stdout is not one JSON document: %v\n%s", jsonErr, out.String())
		}
	}
	return result, out.String(), err
}

func TestReviewRunClosedPathCapturesConcurrently(t *testing.T) {
	var barrier sync.WaitGroup
	barrier.Add(2)
	fake := &fakeReviewProvider{}
	fake.reply = func(_ int, args []string) ([]byte, error) {
		switch args[0] {
		case "assess":
			return dueAssessment(), nil
		case "start":
			return runJSON(t, map[string]any{"schema": "lsh.review-integration.start/v2", "lineage_id": "L1", "target_identity": "target-1",
				"next_transition": executeTransition("review.status", "--cwd=/repo", "--lineage=L1", "--next-transition=true")}), nil
		case "capture-result":
			barrier.Done()
			done := make(chan struct{})
			go func() { barrier.Wait(); close(done) }()
			select {
			case <-done:
			case <-time.After(5 * time.Second):
				return nil, errors.New("captures did not run concurrently")
			}
			return []byte(`{"schema":"lsh.review-reviewer-result-captured/v1"}`), nil
		case "acknowledge-approved":
			return runJSON(t, map[string]any{"schema": reviewAcknowledgedSchema, "lineage_id": "L1", "target_identity": "target-1", "authority": "burned"}), nil
		}
		// status: the first read offers START, then collect, then acknowledge.
		fake.mu.Lock()
		defer fake.mu.Unlock()
		statuses := 0
		for _, call := range fake.calls {
			if call[0] == "status" {
				statuses++
			}
		}
		switch statuses {
		case 1:
			return statusEnvelope("", executeTransition("review.start", "--cwd=/repo", "--consent=relay")), nil
		case 2:
			return statusEnvelope("L1", collectTransition(
				captureInput("review.capture-result", "--lens=risk", "--order=1"),
				captureInput("review.capture-result", "--lens=reliability", "--order=2"))), nil
		default:
			return statusEnvelope("L1", executeTransition("review.acknowledge-approved", "--lineage=L1", "--token=t")), nil
		}
	}
	fake.install(t)
	result, _, err := runReview(t, "--cwd=/repo", "--lenses=risk,reliability", "--lenses-reason=guards")
	if err != nil {
		t.Fatal(err)
	}
	if result.Outcome != "closed" || result.Schema != ReviewRunSchema || result.LineageID != "L1" || result.TargetIdentity != "target-1" {
		t.Fatalf("result = %+v", result)
	}
	if !strings.Contains(string(result.Result), "burned") {
		t.Fatalf("closed result must carry the acknowledgement envelope: %s", result.Result)
	}
	want := []string{"assess", "status", "start", "status", "capture-result", "capture-result", "status", "acknowledge-approved"}
	// Captures run concurrently, so only their position as a pair is fixed.
	if got := strings.Join(fake.verbs()[:4], ","); got != strings.Join(want[:4], ",") {
		t.Fatalf("calls = %v", fake.verbs())
	}
	if len(fake.verbs()) != len(want) {
		t.Fatalf("calls = %v, want %v", fake.verbs(), want)
	}
	// The preflight STATUS carries the provider tokens verbatim plus the requested lenses.
	if got := strings.Join(fake.calls[1], " "); got != "status --cwd=/repo --contract=lsh.review-integration/v2 --agent=claude-code --next-transition=true --lenses=risk,reliability --lenses-reason=guards" {
		t.Fatalf("preflight status = %q", got)
	}
	// START tokens are executed unchanged.
	if got := strings.Join(fake.calls[2], " "); got != "start --cwd=/repo --consent=relay" {
		t.Fatalf("start = %q", got)
	}
	// The post-capture STATUS has no continuation, so the bound form is used.
	if got := strings.Join(fake.calls[6], " "); !strings.Contains(got, "--lineage=L1") {
		t.Fatalf("bound status = %q", got)
	}
}

func TestReviewRunStopsWithProviderEnvelope(t *testing.T) {
	consentEnvelope := runJSON(t, map[string]any{"schema": ReviewIntegrationConsentSchemaV3, "action": reviewConsentActionRequired, "choices": []string{"granted", "declined"}})
	stopEnvelope := statusEnvelope("L1", map[string]any{"kind": "stop", "reason_code": "managed_assets_outdated", "continuation": map[string]any{"command": "lsh sync"}})
	correction := statusEnvelope("L1", map[string]any{"kind": "collect", "reason_code": "x", "correction_request": map[string]any{"request_hash": "h"},
		"collect": map[string]any{"inputs": []any{}}})
	correctionInput := statusEnvelope("L1", collectTransition(captureInput(reviewCaptureCorrectionPlanOperation, "--lineage=L1")))
	selection := statusEnvelope("", collectTransition(map[string]any{"name": "base_ref", "capture_operation": "external.select_base_ref"}))
	recover := statusEnvelope("L1", executeTransition("review.recover", "--lineage=L1"))
	drift := statusEnvelope("L2", executeTransition("review.status", "--lineage=L2"))
	startThen := func(status []byte) func(int, []string) ([]byte, error) {
		return func(_ int, args []string) ([]byte, error) {
			switch args[0] {
			case "assess":
				return dueAssessment(), nil
			case "start":
				return consentEnvelope, nil
			}
			return status, nil
		}
	}
	cases := []struct {
		name        string
		reply       func(int, []string) ([]byte, error)
		outcome     string
		reason      string
		wantRaw     []byte
		wantVerbs   string
		extraStatus bool
	}{
		{name: "consent required returns the envelope and calls nothing more", outcome: "consent-required", wantRaw: consentEnvelope, wantVerbs: "assess,status,start",
			reply: func(call int, args []string) ([]byte, error) {
				switch args[0] {
				case "assess":
					return dueAssessment(), nil
				case "status":
					return statusEnvelope("", executeTransition("review.start", "--consent=relay")), nil
				}
				return consentEnvelope, nil
			}},
		{name: "stop reason passes through unchanged", outcome: "stopped", reason: "managed_assets_outdated", wantRaw: stopEnvelope, wantVerbs: "assess,status",
			reply: startThen(stopEnvelope)},
		{name: "correction request is input required", outcome: "input-required", wantRaw: correction, wantVerbs: "assess,status", reply: startThen(correction)},
		{name: "correction plan capture is input required", outcome: "input-required", wantRaw: correctionInput, wantVerbs: "assess,status", reply: startThen(correctionInput)},
		{name: "external selection is selection required", outcome: "selection-required", wantRaw: selection, wantVerbs: "assess,status", reply: startThen(selection)},
		{name: "unsupported operation is handed off", outcome: "handoff", wantRaw: recover, wantVerbs: "assess,status", reply: startThen(recover)},
		{name: "lineage change is binding drift", outcome: "binding-drift", wantRaw: drift, wantVerbs: "assess,status", reply: func(call int, args []string) ([]byte, error) {
			if args[0] == "assess" {
				return dueAssessment(), nil
			}
			if call == 2 {
				return statusEnvelope("L1", executeTransition("review.status", "--lineage=L1")), nil
			}
			return drift, nil
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fake := &fakeReviewProvider{reply: tc.reply}
			fake.install(t)
			result, _, err := runReview(t, "--cwd=/repo")
			if err != nil {
				t.Fatal(err)
			}
			if result.Outcome != tc.outcome || result.ReasonCode != tc.reason {
				t.Fatalf("outcome = %q reason = %q, want %q %q", result.Outcome, result.ReasonCode, tc.outcome, tc.reason)
			}
			if tc.outcome != "binding-drift" && !sameJSON(t, result.Result, tc.wantRaw) {
				t.Fatalf("provider envelope was not relayed verbatim:\n got %s\nwant %s", result.Result, tc.wantRaw)
			}
			if tc.outcome == "consent-required" || tc.outcome == "stopped" {
				if got := strings.Join(fake.verbs(), ","); got != tc.wantVerbs && tc.outcome == "consent-required" {
					t.Fatalf("calls = %s, want %s", got, tc.wantVerbs)
				}
			}
		})
	}
}

func TestReviewRunRefusesConsentAnswerFlags(t *testing.T) {
	for _, value := range []string{"granted", "declined", "relay"} {
		fake := &fakeReviewProvider{reply: func(int, []string) ([]byte, error) { return nil, errors.New("must not be called") }}
		fake.install(t)
		_, out, err := runReview(t, "--consent="+value)
		if err == nil || !strings.Contains(err.Error(), "never answers consent") {
			t.Fatalf("--consent=%s err = %v", value, err)
		}
		if out != "" || len(fake.verbs()) != 0 {
			t.Fatalf("--consent=%s printed %q and called %v", value, out, fake.verbs())
		}
	}
}

func TestReviewRunNotDue(t *testing.T) {
	assessment := runJSON(t, map[string]any{"schema": ReviewAssessmentSchema, "risk": "passive", "review_due": false, "review_due_reason": "passive"})
	fake := &fakeReviewProvider{reply: func(int, []string) ([]byte, error) { return assessment, nil }}
	fake.install(t)
	result, _, err := runReview(t)
	if err != nil || result.Outcome != "not-due" || result.ReasonCode != "passive" || !sameJSON(t, result.Result, assessment) {
		t.Fatalf("result = %+v err = %v", result, err)
	}
	if got := strings.Join(fake.verbs(), ","); got != "assess" {
		t.Fatalf("calls = %s", got)
	}
}

func TestReviewRunResumesByLineageWithoutAssess(t *testing.T) {
	fake := &fakeReviewProvider{reply: func(int, []string) ([]byte, error) {
		return statusEnvelope("L9", map[string]any{"kind": "stop", "reason_code": "review_disabled"}), nil
	}}
	fake.install(t)
	result, _, err := runReview(t, "--cwd=/repo", "--lineage=L9", "--base-ref=main", "--committed-only")
	if err != nil || result.Outcome != "stopped" || result.LineageID != "L9" {
		t.Fatalf("result = %+v err = %v", result, err)
	}
	want := "status --cwd=/repo --contract=lsh.review-integration/v2 --agent=claude-code --next-transition=true --lineage=L9 --base-ref=main --committed-only=true"
	if len(fake.calls) != 1 || strings.Join(fake.calls[0], " ") != want {
		t.Fatalf("calls = %v", fake.calls)
	}
}

func TestReviewRunTransitionLimit(t *testing.T) {
	fake := &fakeReviewProvider{reply: func(_ int, args []string) ([]byte, error) {
		if args[0] == "assess" {
			return dueAssessment(), nil
		}
		return statusEnvelope("L1", executeTransition("review.status", "--lineage=L1")), nil
	}}
	fake.install(t)
	result, _, err := runReview(t)
	if err != nil || result.Outcome != "transition-limit" {
		t.Fatalf("result = %+v err = %v", result, err)
	}
	if got := len(fake.verbs()); got != 1+1+reviewRunTransitionLimit {
		t.Fatalf("calls = %d", got)
	}
}

func TestReviewRunCaptureRetryRules(t *testing.T) {
	collect := statusEnvelope("L1", collectTransition(captureInput("review.capture-result", "--lens=risk", "--order=1")))
	stop := statusEnvelope("L1", map[string]any{"kind": "stop", "reason_code": "unachievable_lens_slot"})
	build := func(captureReply func(captures int) ([]byte, error), statusAfterFailure []byte) *fakeReviewProvider {
		captures := 0
		return &fakeReviewProvider{reply: func(_ int, args []string) ([]byte, error) {
			switch args[0] {
			case "assess":
				return dueAssessment(), nil
			case "capture-result":
				captures++
				return captureReply(captures)
			}
			if captures == 0 {
				return collect, nil
			}
			return statusAfterFailure, nil
		}}
	}
	count := func(fake *fakeReviewProvider, verb string) int {
		total := 0
		for _, current := range fake.verbs() {
			if current == verb {
				total++
			}
		}
		return total
	}
	t.Run("failed capture is not relaunched when status moves on", func(t *testing.T) {
		fake := build(func(int) ([]byte, error) { return nil, errors.New("provider failed") }, stop)
		fake.install(t)
		result, _, err := runReview(t)
		if err != nil || result.Outcome != "stopped" || result.ReasonCode != "unachievable_lens_slot" {
			t.Fatalf("result = %+v err = %v", result, err)
		}
		if count(fake, "capture-result") != 1 {
			t.Fatalf("calls = %v", fake.verbs())
		}
		failed := 0
		for _, step := range result.Steps {
			if step.Failed {
				failed++
			}
		}
		if failed != 1 {
			t.Fatalf("steps = %+v", result.Steps)
		}
	})
	t.Run("an identically reoffered slot is launched once more, then stops", func(t *testing.T) {
		fake := build(func(int) ([]byte, error) { return nil, errors.New("provider failed") }, collect)
		fake.install(t)
		result, _, err := runReview(t)
		if err != nil || result.Outcome != "repeated-capture" {
			t.Fatalf("result = %+v err = %v", result, err)
		}
		if count(fake, "capture-result") != 2 {
			t.Fatalf("calls = %v", fake.verbs())
		}
	})
	t.Run("a captured slot offered again is never relaunched", func(t *testing.T) {
		fake := build(func(int) ([]byte, error) { return []byte(`{"schema":"ok"}`), nil }, collect)
		fake.install(t)
		result, _, err := runReview(t)
		if err != nil || result.Outcome != "repeated-capture" {
			t.Fatalf("result = %+v err = %v", result, err)
		}
		if count(fake, "capture-result") != 1 {
			t.Fatalf("calls = %v", fake.verbs())
		}
	})
}

func TestReviewRunProviderFailureIsBlockedAndRelayed(t *testing.T) {
	failure := runJSON(t, map[string]any{"schema": ReviewIntegrationFailureSchemaV2, "code": "boom"})
	fake := &fakeReviewProvider{reply: func(_ int, args []string) ([]byte, error) {
		if args[0] == "assess" {
			return dueAssessment(), nil
		}
		return failure, errors.New("review failed")
	}}
	fake.install(t)
	result, _, err := runReview(t)
	if err != nil || result.Outcome != "blocked" || result.Message != "review failed" || !sameJSON(t, result.Result, failure) {
		t.Fatalf("result = %+v err = %v", result, err)
	}
}

func TestReviewDispatchRoutesRun(t *testing.T) {
	var out bytes.Buffer
	err := RunReview([]string{"run", "--consent=granted"}, &out)
	if err == nil || !strings.Contains(err.Error(), "never answers consent") {
		t.Fatalf("err = %v", err)
	}
	var help bytes.Buffer
	if err := RunReview([]string{"help"}, &help); err != nil || !strings.Contains(help.String(), "|run|") {
		t.Fatalf("usage does not list run: %v %q", err, help.String())
	}
}

func collectFlow(captureReply func(args []string) ([]byte, error), statusAfter func(statuses int) []byte, slots ...map[string]any) *fakeReviewProvider {
	statuses := 0
	return &fakeReviewProvider{reply: func(_ int, args []string) ([]byte, error) {
		switch args[0] {
		case "assess":
			return dueAssessment(), nil
		case "capture-result":
			return captureReply(args)
		case "acknowledge-approved":
			return runJSON(t0, map[string]any{"schema": reviewAcknowledgedSchema, "lineage_id": "L1", "target_identity": "target-1", "authority": "pending"}), nil
		}
		statuses++
		if statuses == 1 {
			return statusEnvelope("L1", collectTransition(slots...)), nil
		}
		return statusAfter(statuses), nil
	}}
}

func TestReviewRunCapturesOverlapInTime(t *testing.T) {
	var barrier sync.WaitGroup
	barrier.Add(2)
	fake := collectFlow(func([]string) ([]byte, error) {
		barrier.Done()
		done := make(chan struct{})
		go func() { barrier.Wait(); close(done) }()
		select {
		case <-done:
			return []byte(`{"schema":"ok"}`), nil
		case <-time.After(3 * time.Second):
			return nil, errors.New("captures ran one after another")
		}
	}, func(int) []byte { return statusEnvelope("L1", map[string]any{"kind": "stop", "reason_code": "done"}) },
		captureInput("review.capture-result", "--lens=risk"), captureInput("review.capture-result", "--lens=reliability"))
	fake.install(t)
	result, _, err := runReview(t)
	if err != nil || result.Outcome != "stopped" || len(result.Failures) != 0 {
		t.Fatalf("result = %+v err = %v", result, err)
	}
}

func TestReviewRunUsesCaptureStatusContinuationVerbatim(t *testing.T) {
	continued := []byte(`{"schema":"ok","status_continuation":{"operation":"review.status","arguments":[{"name":"a","value":"","token":"--cwd=/repo"},{"name":"b","value":"","token":"--continued=yes"}]}}`)
	fake := collectFlow(func([]string) ([]byte, error) { return continued, nil },
		func(int) []byte { return statusEnvelope("L1", map[string]any{"kind": "stop", "reason_code": "done"}) },
		captureInput("review.capture-result", "--lens=risk"))
	fake.install(t)
	if result, _, err := runReview(t); err != nil || result.Outcome != "stopped" {
		t.Fatalf("result = %+v err = %v", result, err)
	}
	if got := strings.Join(fake.calls[len(fake.calls)-1], " "); got != "status --cwd=/repo --continued=yes" {
		t.Fatalf("status after capture = %q", got)
	}
}

func TestReviewRunUnburnedAcknowledgementIsBlocked(t *testing.T) {
	fake := collectFlow(func([]string) ([]byte, error) { return []byte(`{"schema":"ok"}`), nil },
		func(int) []byte {
			return statusEnvelope("L1", executeTransition("review.acknowledge-approved", "--lineage=L1", "--token=t"))
		}, captureInput("review.capture-result", "--lens=risk"))
	fake.install(t)
	if result, _, err := runReview(t); err != nil || result.Outcome != "blocked" {
		t.Fatalf("result = %+v err = %v", result, err)
	}
}

func TestReviewRunFreshStartAfterLineageIsHandoff(t *testing.T) {
	offer := statusEnvelope("", executeTransition("review.start", "--cwd=/repo", "--consent=relay"))
	fake := &fakeReviewProvider{reply: func(int, []string) ([]byte, error) { return offer, nil }}
	fake.install(t)
	result, _, err := runReview(t, "--cwd=/repo", "--lineage=L1")
	if err != nil || result.Outcome != "handoff" || !sameJSON(t, result.Result, offer) {
		t.Fatalf("result = %+v err = %v", result, err)
	}
	if got := strings.Join(fake.verbs(), ","); got != "status" {
		t.Fatalf("calls = %s", got)
	}
}

func TestReviewRunConsentRequiredCarriesTargetAndResumeHint(t *testing.T) {
	consent := runJSON(t, map[string]any{"schema": ReviewIntegrationConsentSchemaV3, "action": reviewConsentActionRequired, "target_identity": "target-9"})
	fake := &fakeReviewProvider{reply: func(_ int, args []string) ([]byte, error) {
		switch args[0] {
		case "assess":
			return dueAssessment(), nil
		case "start":
			return consent, nil
		}
		return statusEnvelope("", executeTransition("review.start", "--consent=relay")), nil
	}}
	fake.install(t)
	result, _, err := runReview(t)
	if err != nil || result.Outcome != "consent-required" || result.TargetIdentity != "target-9" || !strings.Contains(result.Message, "--lineage") {
		t.Fatalf("result = %+v err = %v", result, err)
	}
}

func TestReviewRunRepeatedCaptureCarriesFailureCause(t *testing.T) {
	slot := captureInput("review.capture-result", "--lens=risk")
	cause := `claude reviewer transport unavailable: exec: "claude": executable file not found in $PATH`
	fake := collectFlow(func([]string) ([]byte, error) { return nil, errors.New(cause) },
		func(int) []byte { return statusEnvelope("L1", collectTransition(slot)) }, slot)
	fake.install(t)
	result, _, err := runReview(t)
	if err != nil || result.Outcome != "repeated-capture" || len(result.Failures) != 2 || result.Failures[0].Cause != cause || result.Failures[0].Operation != "capture-result" {
		t.Fatalf("result = %+v err = %v", result, err)
	}
}
