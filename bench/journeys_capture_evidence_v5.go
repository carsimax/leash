package main

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
)

const (
	captureEvidenceDescriptorNormalLineage     = "capture-evidence-v5-normal"
	captureEvidenceDescriptorCorrectionLineage = "capture-evidence-v5-correction"
	targetedInspectionLineage                  = "targeted-validator-inspection"

	// statusSchemaV6 is kept for reference only; the descriptor drive below
	// requires the v9 status schema.
	statusSchemaV6                     = "lsh.review-integration.status/v6"
	statusSchemaV9                     = "lsh.review-integration.status/v9"
	verificationEvidenceSchemaV1       = "https://lsh.dev/schema/review/verification-evidence/v1"
	verificationEvidenceRecordSchemaV2 = "lsh.review-verification-evidence/v2"
)

var (
	captureEvidenceDescriptorCapability = &Capability{
		Verb:  []string{"review", "capture-evidence"},
		Flags: []string{"--repository-context", "--lineage", "--target", "--expected-revision", "--outcome", "--input"},
	}
	targetedInspectionCapability = &Capability{
		Verb: []string{"review", "inspect-candidate"},
		Flags: []string{"--repository-context", "--lineage", "--target", "--expected-revision", "--purpose",
			"--request-hash", "--operation", "--path-index", "--side"},
	}
)

const (
	b6RawVerificationEvidence = "go test ./... passed\nraw verification evidence\n"
	b6ReturnThreeCandidate    = "package candidate\n\nfunc value() int { return 3 }\n"
	b6ReturnTwoMarker         = "func value() int { return 2 }"
)

func captureEvidenceDescriptorJourneys() []Journey {
	normal := captureEvidenceDescriptorNormalLineage
	correction := captureEvidenceDescriptorCorrectionLineage
	inspected := targetedInspectionLineage
	return []Journey{
		{
			ID:     "j66-v5-capture-evidence-descriptors-execute",
			Title:  "#3417: a normal STATUS v5 evidence descriptor captures the full selected lens set for its exact active lineage",
			Source: "issue #2248 under #3417: provider-owned capture-evidence advances normal verification, then finalization burns the exact transaction",
			Review: reviewOptedIn,
			Steps: []Step{
				{Name: "fixture: repo", Fixture: baseRepo},
				{Name: "fixture: stage normal code candidate", Fixture: stageWaveCandidate},
				{
					Name:     "start normal review with an exact active lineage",
					Requires: startNamedCapability,
					Args:     productArgs("review", "start", "--lineage", normal),
				},
				{
					Name:     "capture the full selected lens set in STATUS order for the exact active lineage",
					Requires: captureResultCapability,
					Composite: func(r *journeyRun) error {
						return captureExactSelectedReviewerSlots(r, normal, false)
					},
				},
				{
					Name:     "finalize exact active-lineage reviewer results into validation",
					Requires: finalizeResultsCapability,
					Args:     productArgs("review", "finalize", "--lineage", normal, "--captured-results=true"),
					After:    requireReviewState("validating", normal),
				},
				{
					Name:      "execute the exact active-lineage normal STATUS v5 capture-evidence descriptor",
					Requires:  captureEvidenceDescriptorCapability,
					Composite: captureV5NormalEvidenceDescriptor,
				},
				{
					Name:      "final evidence burns the advanced normal transaction",
					Requires:  finalizeEvidenceCapability,
					Composite: finalizeV5NormalReview,
				},
			},
		},
		{
			ID:     "j67-v5-capture-evidence-correction-descriptor-executes",
			Title:  "#3417: a STATUS v5 correction evidence descriptor continues only the exact active lineage",
			Source: "issue #2248 under #3417: provider-owned capture-evidence advances correction verification without selectorless authority reuse",
			Review: reviewOptedIn,
			Steps: []Step{
				{Name: "fixture: repo", Fixture: baseRepo},
				{Name: "fixture: stage correction candidate", Fixture: stageCaptureEvidenceDescriptorCorrection},
				{
					Name:     "start correction review with an exact active lineage",
					Requires: startNamedCapability,
					Args:     productArgs("review", "start", "--lineage", correction),
				},
				{
					Name:     "capture correction finding and the full selected lens set for the exact active lineage",
					Requires: captureResultCapability,
					Composite: func(r *journeyRun) error {
						return captureExactSelectedReviewerSlots(r, correction, true)
					},
				},
				{
					Name:     "finalize reviewer results into correction-required",
					Requires: finalizeResultsCapability,
					Args:     productArgs("review", "finalize", "--lineage", correction, "--captured-results=true"),
					After:    requireReviewState("correction_required", correction),
				},
				{
					Name:     "forecast the bounded correction",
					Requires: finalizeCorrectionCapability,
					Args:     productArgs("review", "finalize", "--lineage", correction, "--correction-lines", "2"),
				},
				{Name: "fixture: correct the reviewed candidate", Fixture: writeCorrectedCandidate},
				{
					Name:      "execute the correction STATUS v5 capture-evidence descriptor",
					Requires:  captureEvidenceDescriptorCapability,
					Composite: captureV5CorrectionEvidenceDescriptor,
				},
				{
					Name:      "execute the advanced targeted-validation finalize descriptor",
					Requires:  finalizeValidationCapability,
					Composite: completeV5DescriptorCorrection,
				},
			},
		},
		{
			ID:     "j95-targeted-validator-inspects-provider-bound-corrected-tree",
			Title:  "#3417: a targeted validator inspects an exact active-lineage corrected tree through live worktree drift",
			Source: "issue #2945 under #3417: corrected targeted validation inspects only the provider-bound immutable candidate of its exact active lineage",
			Review: reviewOptedIn,
			Steps: []Step{
				{Name: "fixture: repo", Fixture: baseRepo},
				{Name: "fixture: stage correction candidate", Fixture: stageCaptureEvidenceDescriptorCorrection},
				{
					Name:     "start correction review with an exact active lineage",
					Requires: startNamedCapability,
					Args:     productArgs("review", "start", "--lineage", inspected),
				},
				{
					Name:     "capture correction finding and the full selected lens set for the exact active lineage",
					Requires: captureResultCapability,
					Composite: func(r *journeyRun) error {
						return captureExactSelectedReviewerSlots(r, inspected, true)
					},
				},
				{
					Name:     "finalize reviewer results into correction-required",
					Requires: finalizeResultsCapability,
					Args:     productArgs("review", "finalize", "--lineage", inspected, "--captured-results=true"),
				},
				{
					Name:     "forecast the bounded correction",
					Requires: finalizeCorrectionCapability,
					Args:     productArgs("review", "finalize", "--lineage", inspected, "--correction-lines", "2"),
				},
				{Name: "fixture: correct the reviewed candidate", Fixture: writeCorrectedCandidate},
				{
					Name:      "execute the correction STATUS v5 capture-evidence descriptor",
					Requires:  captureEvidenceDescriptorCapability,
					Composite: captureJ95Evidence,
				},
				{
					Name:      "inspect frozen correction after live drift and refuse drifted FINALIZE",
					Requires:  targetedInspectionCapability,
					Composite: inspectJ95CorrectedCandidate,
				},
				{
					Name:      "finalize after restoring the corrected candidate",
					Requires:  finalizeValidationCapability,
					Composite: completeJ95Correction,
				},
			},
		},
	}
}

// stageCaptureEvidenceDescriptorCorrection stages the reviewed candidate the
// correction journeys start from and proves it is the only staged path.
func stageCaptureEvidenceDescriptorCorrection(sandbox *Sandbox) error {
	if err := sandbox.write(filepath.Join(sandbox.Repo, "candidate.go"), b6ReturnThreeCandidate); err != nil {
		return err
	}
	if err := sandbox.git(sandbox.Repo, "add", "--", "candidate.go"); err != nil {
		return err
	}
	staged, err := gitOut(sandbox, sandbox.Repo, "diff", "--cached", "--name-only")
	if err != nil || staged != "candidate.go" {
		return fmt.Errorf("v5 correction fixture paths = %q, %v", staged, err)
	}
	return nil
}

// b6EvidenceDescriptor returns the submission of the first collect input, or
// nil when the status publishes none.
func b6EvidenceDescriptor(status waveCorrectionStatus) *waveSubmissionDescriptor {
	transition := status.NextTransition
	if transition == nil || transition.Collect == nil || len(transition.Collect.Inputs) == 0 {
		return nil
	}
	return transition.Collect.Inputs[0].Submission
}

func b6AuthorityBinding(status waveCorrectionStatus) (lineage, revision string) {
	if status.Authority == nil {
		return "", ""
	}
	return status.Authority.LineageID, status.Authority.Revision
}

func b6SameStrings(left, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if left[index] != right[index] {
			return false
		}
	}
	return true
}

// captureEvidenceDescriptorArguments turns the provider-bound capture-evidence
// descriptor into an argv with the outcome and input substituted.
func captureEvidenceDescriptorArguments(status waveCorrectionStatus, outcome, input string) ([]string, error) {
	descriptor := b6EvidenceDescriptor(status)
	lineage, revision := b6AuthorityBinding(status)
	bound := descriptor != nil && descriptor.OperationToken == "capture-evidence" && descriptor.Value == nil &&
		len(descriptor.ArgumentTokens) == 6 && len(descriptor.Values) == 2
	if bound {
		tokens := descriptor.ArgumentTokens
		bound = tokens[0] == "--lineage="+lineage &&
			tokens[1] == "--expected-revision="+revision &&
			strings.HasPrefix(tokens[2], "--target=") &&
			strings.HasPrefix(tokens[3], "--repository-context=") &&
			tokens[4] == "--outcome={{outcome}}" &&
			tokens[5] == "--input={{input}}"
	}
	if !bound {
		return nil, fmt.Errorf("capture-evidence descriptor is not provider-bound: %+v", descriptor)
	}

	tokens := descriptor.ArgumentTokens
	if strings.TrimPrefix(tokens[2], "--target=") == "" || strings.TrimPrefix(tokens[3], "--repository-context=") == "" {
		return nil, fmt.Errorf("capture-evidence descriptor omitted target or repository context: %+v", tokens)
	}
	for _, token := range tokens {
		if strings.ContainsAny(token, " \t\r\n") || strings.HasPrefix(token, "--cwd=") {
			return nil, fmt.Errorf("capture-evidence descriptor leaked a caller-owned token: %q", token)
		}
	}

	outcomeSlot, inputSlot := descriptor.Values[0], descriptor.Values[1]
	outcomeValid := outcomeSlot.Slot == "outcome" && outcomeSlot.Domain == "verification_outcome" &&
		outcomeSlot.Schema == "" && outcomeSlot.SubstitutionLocation == 4 &&
		b6SameStrings(outcomeSlot.AllowedValues, []string{"passed", "verification_failed", "procedural_tooling_failed"})
	inputValid := inputSlot.Slot == "input" && inputSlot.Domain == "artifact_path_or_stdin" &&
		inputSlot.Schema == verificationEvidenceSchemaV1 && len(inputSlot.AllowedValues) == 0 &&
		inputSlot.SubstitutionLocation == 5
	if !outcomeValid || !inputValid {
		return nil, fmt.Errorf("capture-evidence descriptor values are invalid: %+v", descriptor.Values)
	}

	argv := append([]string{"review", descriptor.OperationToken}, tokens...)
	const offset = 2
	outcomeAt := offset + outcomeSlot.SubstitutionLocation
	inputAt := offset + inputSlot.SubstitutionLocation
	argv[outcomeAt] = strings.Replace(argv[outcomeAt], "{{outcome}}", outcome, 1)
	argv[inputAt] = strings.Replace(argv[inputAt], "{{input}}", input, 1)
	if strings.Contains(argv[outcomeAt], "{{outcome}}") || strings.Contains(argv[inputAt], "{{input}}") {
		return nil, fmt.Errorf("capture-evidence descriptor did not substitute outcome and input: %v", argv)
	}
	return argv, nil
}

// executeV5CaptureEvidenceDescriptor runs the published capture-evidence
// descriptor from the sandbox root and returns the STATUS that follows it.
func executeV5CaptureEvidenceDescriptor(r *journeyRun, lineage, evidenceName string) (waveCorrectionStatus, error) {
	status, err := readCorrectionStatusForContract(r, lineage, reviewContractV2)
	if err != nil {
		return waveCorrectionStatus{}, err
	}
	transition := status.NextTransition
	publishes := status.Schema == statusSchemaV9 && status.Authority != nil && transition != nil &&
		transition.Kind == "collect" && transition.Collect != nil && len(transition.Collect.Inputs) == 1 &&
		transition.Collect.Inputs[0].CaptureOperation == "review.capture-evidence"
	if !publishes {
		return waveCorrectionStatus{}, fmt.Errorf("v5 status did not publish capture-evidence: %+v", status)
	}

	evidencePath, err := writeScratch(r.sandbox, evidenceName, []byte(b6RawVerificationEvidence))
	if err != nil {
		return waveCorrectionStatus{}, err
	}
	argv, err := captureEvidenceDescriptorArguments(status, "passed", evidencePath)
	if err != nil {
		return waveCorrectionStatus{}, err
	}
	observation := r.runAt(r.sandbox.Root, argv, false)
	if observation.ExitCode != 0 {
		return waveCorrectionStatus{}, fmt.Errorf("execute v5 capture-evidence descriptor: %s", firstLine(observation.Stderr))
	}

	var record struct {
		Schema            string `json:"schema"`
		Version           int    `json:"version"`
		LineageID         string `json:"lineage_id"`
		AuthorityRevision string `json:"authority_revision"`
		TargetIdentity    string `json:"target_identity"`
		Outcome           string `json:"outcome"`
		RawPayloadSHA256  string `json:"raw_payload_sha256"`
		RawPayloadBytes   int64  `json:"raw_payload_bytes"`
		RecordDigest      string `json:"record_digest"`
	}
	if err := json.Unmarshal([]byte(strings.TrimSpace(observation.Stdout)), &record); err != nil {
		return waveCorrectionStatus{}, fmt.Errorf("decode captured verification-evidence record: %w", err)
	}
	descriptorTarget := strings.TrimPrefix(transition.Collect.Inputs[0].Submission.ArgumentTokens[2], "--target=")
	if record.Schema != verificationEvidenceRecordSchemaV2 || record.Version != 2 ||
		record.LineageID != status.Authority.LineageID || record.AuthorityRevision != status.Authority.Revision ||
		record.TargetIdentity != descriptorTarget || record.Outcome != "passed" ||
		record.RawPayloadSHA256 == "" || record.RawPayloadBytes <= 0 || record.RecordDigest == "" {
		return waveCorrectionStatus{}, fmt.Errorf("capture-evidence did not publish a bound v2 record: %+v", record)
	}
	return readCorrectionStatusForContract(r, lineage, reviewContractV2)
}

func captureV5NormalEvidenceDescriptor(r *journeyRun) error {
	after, err := executeV5CaptureEvidenceDescriptor(r, captureEvidenceDescriptorNormalLineage, "normal-v5-evidence.txt")
	if err != nil {
		return err
	}
	transition := after.NextTransition
	if transition == nil || transition.Kind != "execute" || transition.Execute == nil || transition.Execute.Operation != "review.finalize" {
		return fmt.Errorf("normal capture evidence did not advance to review.finalize: %+v", transition)
	}
	return nil
}

func captureV5CorrectionEvidenceDescriptor(r *journeyRun) error {
	return captureV5CorrectionEvidenceDescriptorFor(r, captureEvidenceDescriptorCorrectionLineage)
}

func captureJ95Evidence(r *journeyRun) error {
	return captureV5CorrectionEvidenceDescriptorFor(r, targetedInspectionLineage)
}

func captureV5CorrectionEvidenceDescriptorFor(r *journeyRun, lineage string) error {
	after, err := executeV5CaptureEvidenceDescriptor(r, lineage, "correction-v5-evidence.txt")
	if err != nil {
		return err
	}
	transition := after.NextTransition
	advanced := transition != nil && transition.Kind == "collect" && transition.ReasonCode == "targeted_validation_required" &&
		transition.Collect != nil && len(transition.Collect.Inputs) == 1 &&
		transition.Collect.Inputs[0].Submission != nil && transition.Collect.Inputs[0].Submission.OperationToken == "finalize"
	if !advanced {
		return fmt.Errorf("correction capture evidence did not advance to a review.finalize descriptor: %+v", transition)
	}
	return nil
}

func finalizeV5NormalReview(r *journeyRun) error {
	lineage := captureEvidenceDescriptorNormalLineage
	observation := r.run(productArgsFor(r, "review", "finalize", "--lineage", lineage, "--captured-evidence=true"), false)
	if observation.ExitCode != 0 {
		return fmt.Errorf("finalize normal v5 evidence: %s", firstLine(observation.Stderr))
	}
	if err := requirePendingApproval(lineage)(r.sandbox, observation); err != nil {
		return err
	}
	return requireAtomicLineageAcknowledged(r, lineage)
}

// b6TargetedValidationPayload is the targeted-validation result submitted to
// the finalize descriptor; map keys encode in sorted order.
func b6TargetedValidationPayload(status waveCorrectionStatus, regression, acceptance string) ([]byte, error) {
	return json.Marshal(map[string]any{
		"correction_regression":            map[string]any{"evidence": []string{regression}, "passed": true},
		"correction_target_identity":       status.ValidationRequest.CorrectionTargetIdentity,
		"follow_ups":                       []string{},
		"original_criteria":                map[string]any{"evidence": []string{acceptance}, "passed": true},
		"targeted_validation_request_hash": status.ValidationRequest.RequestHash,
	})
}

func completeV5DescriptorCorrectionFor(r *journeyRun, lineage string) error {
	status, err := readCorrectionStatusForContract(r, lineage, reviewContractV2)
	if err != nil {
		return err
	}
	if status.ValidationRequest == nil {
		return fmt.Errorf("v5 correction has no targeted validation request: %+v", status)
	}
	payload, err := b6TargetedValidationPayload(status, "targeted regression check passed", "original acceptance check passed")
	if err != nil {
		return err
	}
	path, err := writeScratch(r.sandbox, "v5-targeted-validation.json", append(payload, '\n'))
	if err != nil {
		return err
	}
	argv, err := correctionSubmissionArguments(r, status, "targeted_validation_required", "validation", path)
	if err != nil {
		return err
	}
	result, err := decodeWaveOperation(r.runAt(r.sandbox.Root, argv, false), "v5 correction finalize descriptor")
	if err != nil || result.State != "approved" || result.LineageID != lineage {
		return fmt.Errorf("v5 correction finalize descriptor result = %+v, %v", result, err)
	}
	return nil
}

func completeBurnedV5DescriptorCorrectionFor(r *journeyRun, lineage string) error {
	if err := completeV5DescriptorCorrectionFor(r, lineage); err != nil {
		return err
	}
	return requireAtomicLineageAcknowledged(r, lineage)
}

func completeV5DescriptorCorrection(r *journeyRun) error {
	return completeBurnedV5DescriptorCorrectionFor(r, captureEvidenceDescriptorCorrectionLineage)
}

func completeJ95Correction(r *journeyRun) error {
	return completeBurnedV5DescriptorCorrectionFor(r, targetedInspectionLineage)
}

// inspectJ95CorrectedCandidate inspects the provider-bound corrected tree
// while the worktree has drifted, proves a drifted FINALIZE is refused, and
// restores the correction.
func inspectJ95CorrectedCandidate(r *journeyRun) error {
	status, err := readCorrectionStatusForContract(r, targetedInspectionLineage, reviewContractV2)
	transition := status.NextTransition
	if err != nil || status.ValidationRequest == nil || transition == nil || transition.Collect == nil || len(transition.Collect.Inputs) != 1 {
		return fmt.Errorf("targeted inspection status = %+v, %v", status, err)
	}
	input := transition.Collect.Inputs[0]
	if input.CaptureOperation != "external.run_targeted_validation" || len(input.Arguments) != 6 {
		return fmt.Errorf("targeted inspection binding = %+v", input)
	}
	inspection := []string{"review", "inspect-candidate"}
	for _, argument := range input.Arguments {
		inspection = append(inspection, "--"+argument.Name, argument.Value)
	}
	inspection = append(inspection, "--operation", "object", "--path-index", "0", "--side", "candidate")

	// Live drift: the worktree goes back to the reviewed bytes.
	if err := r.sandbox.write(filepath.Join(r.sandbox.Repo, "candidate.go"), b6ReturnThreeCandidate); err != nil {
		return err
	}
	inspected := r.runAt(r.sandbox.Root, inspection, false)
	if inspected.ExitCode != 0 || !strings.Contains(inspected.Stdout, b6ReturnTwoMarker) {
		return fmt.Errorf("provider-bound corrected inspection = %q: %s", inspected.Stdout, firstLine(inspected.Stderr))
	}

	payload, err := b6TargetedValidationPayload(status, "regression passed", "acceptance passed")
	if err != nil {
		return err
	}
	path, err := writeScratch(r.sandbox, "j95-validation.json", payload)
	if err != nil {
		return err
	}
	argv, err := correctionSubmissionArguments(r, status, "targeted_validation_required", "validation", path)
	if err != nil {
		return err
	}
	drifted := r.runAt(r.sandbox.Root, argv, false)
	if drifted.ExitCode == 0 {
		return fmt.Errorf("drifted FINALIZE consumed the correction: %s", drifted.Stdout)
	}
	return writeCorrectedCandidate(r.sandbox)
}
