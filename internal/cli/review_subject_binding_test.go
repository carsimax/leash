package cli

import (
	"bytes"
	"path/filepath"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

func writeReviewerOutputWithOptionalEcho(t *testing.T, result facadeReviewerResult, echo string) string {
	t.Helper()
	fields := map[string]any{"inspection": result.Inspection, "findings": result.Findings, "evidence": result.Evidence}
	if echo != "" {
		fields["subject_hash"] = echo
	}
	input := filepath.Join(t.TempDir(), "result.json")
	writeReviewCLIJSON(t, input, fields)
	return input
}

func TestReviewCaptureResultSubjectSelection(t *testing.T) {
	reviewEnabledHome(t)
	for _, test := range []struct {
		name string
		host string
		echo string
		want string
	}{
		{name: "manual without echo", want: "current"},
		{name: "current echo", echo: "current", want: "current"},
		{name: "current host", host: "current", want: "current"},
	} {
		t.Run(test.name, func(t *testing.T) {
			repo, started, _, record := newArtifactReview(t, true)
			lens := record.State.SelectedLenses[0]
			result := admittedReviewerResultForTest(t, repo, record, lens, 0)
			hashes := map[string]string{"current": result.SubjectHash}
			input := writeReviewerOutputWithOptionalEcho(t, result, hashes[test.echo])
			argv := []string{
				"capture-result", "--cwd", repo, "--lineage", started.LineageID,
				"--target", started.TargetIdentity, "--lens", lens, "--order", "0", "--input", input,
			}
			if test.host != "" {
				argv = append(argv, "--subject-hash", hashes[test.host])
			}
			var output bytes.Buffer
			if err := RunReview(argv, &output); err != nil {
				t.Fatalf("capture refused: %v\nstdout: %s", err, &output)
			}
			var artifact reviewResultArtifact
			decodeStrictReviewJSON(t, output.Bytes(), &artifact)
			if artifact.Schema != reviewResultArtifactSchema || artifact.AdmissionDecision != reviewtransaction.ArtifactAdmissionCompleted ||
				artifact.LineageID != started.LineageID || artifact.Lens != lens || artifact.SelectedOrder != 0 || artifact.SubjectHash != hashes[test.want] {
				t.Fatalf("capture = %#v, want completed capture for %s (%s)", artifact, test.want, hashes[test.want])
			}
			status := explicitFrozenReviewingStatus(t, repo, started.LineageID)
			if status.NextTransition == nil || status.NextTransition.Collect == nil ||
				len(status.NextTransition.Collect.Inputs) != len(record.State.SelectedLenses)-1 {
				t.Fatalf("STATUS did not retain partial capture: %#v", status.NextTransition)
			}
		})
	}
}
