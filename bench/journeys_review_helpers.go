package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// proveJSON reads the product back without counting the call and decodes its
// trimmed stdout into target.
func proveJSON(sandbox *Sandbox, target any, args ...string) error {
	observation := sandbox.readBack(args...)
	if err := json.Unmarshal([]byte(strings.TrimSpace(observation.Stdout)), target); err != nil {
		return fmt.Errorf("%s: %w (stderr: %s)", strings.Join(args, " "), err, firstLine(observation.Stderr))
	}
	return nil
}

// ---------------------------------------------------------------------------
// Status reads
// ---------------------------------------------------------------------------

// readStatus asks for the next transition with no selectors.
func readStatus(r *journeyRun) (statusEnvelope, error) {
	return readStatusFor(r)
}

// readStatusFor asks for the next transition under the v2 contract.
func readStatusFor(r *journeyRun, selectors ...string) (statusEnvelope, error) {
	return readStatusForContract(r, reviewContractV2, selectors...)
}

// readStatusForContract runs one counted status read and decodes it. The exit
// code is deliberately ignored: only the JSON decides.
func readStatusForContract(r *journeyRun, contract string, selectors ...string) (statusEnvelope, error) {
	args := []string{"review", "status", "--cwd", r.sandbox.Repo, "--contract", contract, "--next-transition"}
	args = append(args, selectors...)
	observation := r.run(args, false)
	var envelope statusEnvelope
	if err := json.Unmarshal([]byte(strings.TrimSpace(observation.Stdout)), &envelope); err != nil {
		return envelope, fmt.Errorf("parse review status: %w (stderr: %s)", err, firstLine(observation.Stderr))
	}
	return envelope, nil
}

// ---------------------------------------------------------------------------
// Reviewer results and capture loops
// ---------------------------------------------------------------------------

// synthesizeReviewerResult builds a completed, finding-free reviewer result
// for the given subject. The inspected paths are listed back to front.
func synthesizeReviewerResult(subjectHash string, paths []string) ([]byte, error) {
	if subjectHash == "" {
		return nil, errors.New("collect envelope carried no subject hash")
	}
	reversed := make([]string, 0, len(paths))
	for i := len(paths) - 1; i >= 0; i-- {
		reversed = append(reversed, paths[i])
	}
	return json.Marshal(map[string]any{
		"evidence": []string{"inspected the complete frozen candidate scope named by the capture binding"},
		"findings": []any{},
		"inspection": map[string]any{
			"paths":  reversed,
			"status": "completed",
		},
		"subject_hash": subjectHash,
	})
}

// writeScratch stores content under the sandbox root and returns its path.
func writeScratch(sandbox *Sandbox, name string, content []byte) (string, error) {
	path := filepath.Join(sandbox.Root, name)
	if err := os.WriteFile(path, content, 0o644); err != nil {
		return "", err
	}
	return path, nil
}

// b3CaptureResultArgs is the capture-result argv bound to the first collect
// input of status.
func b3CaptureResultArgs(sandbox *Sandbox, status statusEnvelope, input string) []string {
	return []string{
		"review", "capture-result", "--cwd", sandbox.Repo,
		"--lineage", status.argument("lineage"),
		"--target", status.argument("target"),
		"--expected-revision", status.argument("expected-revision"),
		"--lens", status.argument("lens"),
		"--order", status.argument("order"),
		"--input", input,
	}
}

func captureAllLenses(r *journeyRun) error {
	return captureAllLensesFor(r)
}

func captureAllLensesFor(r *journeyRun, selectors ...string) error {
	_, err := captureAllLensesWithLastCaptureFor(r, selectors...)
	return err
}

// captureAllLensesWithLastCaptureFor answers every reviewer-result collect the
// product asks for and returns the last capture made. A capture whose closure
// reports correction_required ends the loop at once.
func captureAllLensesWithLastCaptureFor(r *journeyRun, selectors ...string) (Observation, error) {
	var last Observation
	for round := 0; round < 8; round++ {
		status, err := readStatusFor(r, selectors...)
		if err != nil {
			return Observation{}, err
		}
		// The first input is indexed without a length check (pinned as-is).
		if status.NextTransition.Kind != "collect" || status.NextTransition.Collect.Inputs[0].Name != "reviewer_result" {
			return last, nil
		}
		subject := status.NextTransition.Collect.Inputs[0].ArtifactSubject.SubjectHash
		result, err := synthesizeReviewerResult(subject, status.paths())
		if err != nil {
			return Observation{}, err
		}
		input, err := writeScratch(r.sandbox, "reviewer-"+strconv.Itoa(round)+".json", result)
		if err != nil {
			return Observation{}, err
		}
		capture := r.run(b3CaptureResultArgs(r.sandbox, status, input), true)
		if capture.ExitCode != 0 {
			return Observation{}, fmt.Errorf("capture reviewer result: %s", firstLine(capture.Stderr))
		}
		var closure lastEventClosure
		if json.Unmarshal([]byte(strings.TrimSpace(capture.Stdout)), &closure) == nil && closure.State == "correction_required" {
			return capture, nil
		}
		last = capture
	}
	return Observation{}, errors.New("lens capture loop did not converge")
}

func captureFinalEvidence(r *journeyRun) error {
	return captureFinalEvidenceFor(r)
}

// captureFinalEvidenceFor answers a pending evidence collect with a fixed
// passing transcript. The capture's own outcome is not inspected.
func captureFinalEvidenceFor(r *journeyRun, selectors ...string) error {
	status, err := readStatusFor(r, selectors...)
	if err != nil {
		return err
	}
	if status.NextTransition.Kind != "collect" {
		return nil
	}
	input, err := writeScratch(r.sandbox, "final-evidence.txt", []byte("go build ./... ok\ngo test ./... ok\nall packages passed\n"))
	if err != nil {
		return err
	}
	r.run([]string{
		"review", "capture-evidence", "--cwd", r.sandbox.Repo,
		"--lineage", status.argument("lineage"),
		"--target", status.argument("target"),
		"--expected-revision", status.argument("expected-revision"),
		"--outcome", "passed",
		"--input", input,
	}, false)
	return nil
}

// rejectedThenRecaptureFor submits a reviewer result with no inspected paths
// on the exact active lineage, requires the product to refuse it, and then
// captures the full selected slot set.
func rejectedThenRecaptureFor(r *journeyRun, lineage string) error {
	status, err := readAtomicReviewStatus(r, lineage)
	if err != nil {
		return err
	}
	inputs := status.NextTransition.Collect.Inputs
	if status.Authority.LineageID != lineage || status.NextTransition.Kind != "collect" || len(inputs) == 0 || inputs[0].Name != "reviewer_result" {
		return errors.New("expected an exact active-lineage reviewer-result collect transition")
	}
	result, err := synthesizeReviewerResult(inputs[0].ArtifactSubject.SubjectHash, nil)
	if err != nil {
		return err
	}
	input, err := writeScratch(r.sandbox, "reviewer-rejected.json", result)
	if err != nil {
		return err
	}
	if r.run(b3CaptureResultArgs(r.sandbox, status, input), true).ExitCode == 0 {
		return errors.New("incomplete exact active-lineage reviewer inspection was accepted")
	}
	return captureExactSelectedReviewerSlots(r, lineage, false)
}

// ---------------------------------------------------------------------------
// Correction-plan continuation
// ---------------------------------------------------------------------------

// lastEventClosure is the part of a terminal capture's closure that names the
// status read to continue with.
type lastEventClosure struct {
	LineageID          string `json:"lineage_id"`
	State              string `json:"state"`
	StatusContinuation *struct {
		Operation string `json:"operation"`
		Arguments []struct {
			Token string `json:"token"`
		} `json:"arguments"`
	} `json:"status_continuation"`
}

// correctionStatusFromLastEventCapture follows the status continuation a
// correction_required closure carries and returns the STATUS it produced,
// keeping its exact bytes. Any other closure state yields false and nil.
func correctionStatusFromLastEventCapture(r *journeyRun, capture Observation) (statusEnvelope, bool, error) {
	if capture.ExitCode != 0 {
		return statusEnvelope{}, false, fmt.Errorf("terminal reviewer capture failed: %s", firstLine(capture.Stderr))
	}
	var closure lastEventClosure
	if err := json.Unmarshal([]byte(strings.TrimSpace(capture.Stdout)), &closure); err != nil {
		return statusEnvelope{}, false, fmt.Errorf("decode last-event closure: %w", err)
	}
	if closure.State != "correction_required" {
		return statusEnvelope{}, false, nil
	}
	continuation := closure.StatusContinuation
	if strings.TrimSpace(closure.LineageID) == "" || continuation == nil || continuation.Operation != "review.status" {
		return statusEnvelope{}, false, fmt.Errorf("correction closure omitted its status continuation: %+v", closure)
	}
	args := []string{"review", "status"}
	for _, argument := range continuation.Arguments {
		if argument.Token == "" {
			return statusEnvelope{}, false, errors.New("correction status continuation omitted an argument token")
		}
		args = append(args, argument.Token)
	}
	observation := r.run(args, false)
	if observation.ExitCode != 0 {
		return statusEnvelope{}, false, fmt.Errorf("execute correction status continuation: %s", firstLine(observation.Stderr))
	}
	var status statusEnvelope
	if err := json.Unmarshal([]byte(observation.Stdout), &status); err != nil {
		return statusEnvelope{}, false, fmt.Errorf("decode correction status continuation: %w", err)
	}
	status.rawJSON = observation.Stdout
	if status.Authority.LineageID != closure.LineageID || status.Authority.State != "correction_required" ||
		status.NextTransition.ReasonCode != "correction_plan_required" {
		return statusEnvelope{}, false, fmt.Errorf("correction status continuation = authority=%+v transition=%+v, want lineage %q and correction_plan_required",
			status.Authority, status.NextTransition, closure.LineageID)
	}
	return status, true, nil
}

// rememberCorrectionStatusContinuation keeps the exact STATUS bytes for a
// lineage in the sandbox scratch map.
func rememberCorrectionStatusContinuation(r *journeyRun, lineage string, status statusEnvelope) error {
	if status.rawJSON == "" {
		return errors.New("correction status continuation omitted raw STATUS JSON")
	}
	if r.sandbox.Scratch == nil {
		r.sandbox.Scratch = map[string]string{}
	}
	r.sandbox.Scratch[correctionPlanStatusContinuationKeyPrefix+lineage] = status.rawJSON
	return nil
}

// readCorrectionPlanStatusContinuation returns the STATUS bytes remembered for
// a lineage, if any.
func readCorrectionPlanStatusContinuation(r *journeyRun, lineage string) (string, bool, error) {
	payload, found := r.sandbox.Scratch[correctionPlanStatusContinuationKeyPrefix+lineage]
	return payload, found, nil
}

// ---------------------------------------------------------------------------
// Printed commands
// ---------------------------------------------------------------------------

// splitPrintedCommandWords splits a printed command line into shell words:
// POSIX single quotes, double quotes with backslash escapes, and backslash
// escapes outside quotes. A backslash-newline is a line continuation.
func splitPrintedCommandWords(line string) ([]string, error) {
	const (
		bare = iota
		single
		double
	)
	words := []string{}
	var current strings.Builder
	started := false
	mode := bare
	escaped := false
	for _, ch := range line {
		switch {
		case escaped:
			escaped = false
			if mode == double {
				switch ch {
				case '$', '`', '"', '\\':
					current.WriteRune(ch)
				case '\n':
				default:
					current.WriteRune('\\')
					current.WriteRune(ch)
				}
			} else if ch != '\n' {
				current.WriteRune(ch)
			}
		case mode == single:
			if ch == '\'' {
				mode = bare
			} else {
				current.WriteRune(ch)
			}
		case mode == double:
			switch ch {
			case '"':
				mode = bare
			case '\\':
				escaped = true
			default:
				current.WriteRune(ch)
			}
		default:
			switch ch {
			case ' ', '\t', '\n', '\r':
				if started {
					words = append(words, current.String())
					current.Reset()
					started = false
				}
			case '\\':
				escaped = true
				started = true
			case '\'':
				mode = single
				started = true
			case '"':
				mode = double
				started = true
			default:
				current.WriteRune(ch)
				started = true
			}
		}
	}
	if mode != bare {
		return nil, fmt.Errorf("printed a command with an unterminated quote: %q", line)
	}
	if escaped {
		return nil, fmt.Errorf("printed a command with a trailing escape: %q", line)
	}
	if started {
		words = append(words, current.String())
	}
	return words, nil
}

// printedCommandArguments turns a printed `lsh ...` command into the argv
// that follows the product name, refusing anything not runnable as printed.
func printedCommandArguments(command string) ([]string, error) {
	words, err := splitPrintedCommandWords(command)
	if err != nil {
		return nil, err
	}
	if len(words) == 0 {
		return nil, errors.New("carried no command to run")
	}
	if words[0] != productName {
		return nil, fmt.Errorf("printed a command that starts with %q, not %q", words[0], productName)
	}
	if len(words) == 1 {
		return nil, fmt.Errorf("printed a command that names no arguments: %q", command)
	}
	if !HasRunnableCommand(command) {
		return nil, fmt.Errorf("printed a command that is not runnable as printed: %q", command)
	}
	return words[1:], nil
}

// printedTransitionArguments is the argv of an execute transition's printed
// command. The verb is never rebuilt from the operation name.
func printedTransitionArguments(envelope statusEnvelope) ([]string, error) {
	transition := envelope.NextTransition
	if transition.Kind != "execute" {
		return nil, fmt.Errorf("expected an execute transition, got %q", transition.Kind)
	}
	args, err := printedCommandArguments(transition.Execute.Command)
	if err != nil {
		return nil, fmt.Errorf("execute transition for %q %w", transition.Execute.Operation, err)
	}
	return args, nil
}

// runPrintedTransition runs the printed execute command in the repository.
func runPrintedTransition(r *journeyRun, envelope statusEnvelope) (Observation, error) {
	args, err := printedTransitionArguments(envelope)
	if err != nil {
		return Observation{}, err
	}
	return r.run(args, false), nil
}

// runPrintedTransitionAt runs the printed execute command in cwd.
func runPrintedTransitionAt(r *journeyRun, cwd string, envelope statusEnvelope) (Observation, error) {
	args, err := printedTransitionArguments(envelope)
	if err != nil {
		return Observation{}, err
	}
	return r.runAt(cwd, args, false), nil
}

// runNextTransitionVerbatim reads the next transition and runs what it printed.
func runNextTransitionVerbatim(r *journeyRun) (Observation, error) {
	status, err := readStatus(r)
	if err != nil {
		return Observation{}, err
	}
	return runPrintedTransition(r, status)
}

func executeNextTransitionVerbatim(r *journeyRun) error {
	_, err := runNextTransitionVerbatim(r)
	return err
}
