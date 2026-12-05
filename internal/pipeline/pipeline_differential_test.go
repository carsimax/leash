package pipeline_test

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/pipeline"
)

var updatePipelineGolden = flag.Bool("update-pipeline-golden", false, "rewrite testdata/execution_matrix.golden")

type matrixSkip string

func (s matrixSkip) Error() string      { return string(s) }
func (s matrixSkip) SkipReason() string { return string(s) }

// matrixStep logs calls by plan position, so steps sharing an ID stay apart.
type matrixStep struct {
	id          string
	position    int
	log         *[]string
	runErr      error
	rollbackErr error
}

func (s matrixStep) ID() string { return s.id }

func (s matrixStep) Run() error {
	*s.log = append(*s.log, fmt.Sprintf("run#%d", s.position))
	return s.runErr
}

func (s matrixStep) Rollback() error {
	*s.log = append(*s.log, fmt.Sprintf("undo#%d", s.position))
	return s.rollbackErr
}

// TestDifferentialExecutionMatrix executes three apply steps for every
// combination of step outcome, failure policy, rollback policy and ID scheme
// (unique and duplicated IDs), and compares the rendering with a golden file
// produced by a reference implementation. A clean Execute is followed by an
// explicit Rollback.
func TestDifferentialExecutionMatrix(t *testing.T) {
	outcomes := []string{"ok", "ok-undo-fails", "fail", "skip"}
	idSchemes := [][3]string{{"a", "b", "c"}, {"a", "a", "b"}, {"a", "b", "a"}, {"a", "a", "a"}}
	failurePolicies := map[string]pipeline.FailurePolicy{"stop": pipeline.StopOnError, "continue": pipeline.ContinueOnError}

	var out strings.Builder
	cases := 0
	for _, ids := range idSchemes {
		for _, failure := range []string{"stop", "continue"} {
			for _, rollbackOn := range []bool{true, false} {
				for combo := 0; combo < len(outcomes)*len(outcomes)*len(outcomes); combo++ {
					cases++
					picked := [3]string{outcomes[combo%4], outcomes[combo/4%4], outcomes[combo/16%4]}

					var log []string
					cleanups := 0
					plan := pipeline.StagePlan{}
					for i, outcome := range picked {
						step := matrixStep{id: ids[i], position: i, log: &log}
						switch outcome {
						case "ok-undo-fails":
							step.rollbackErr = fmt.Errorf("undo %d failed", i)
						case "fail":
							step.runErr = fmt.Errorf("run %d failed", i)
						case "skip":
							step.runErr = fmt.Errorf("wrapped: %w", matrixSkip(fmt.Sprintf("skip %d", i)))
						}
						plan.Apply = append(plan.Apply, step)
					}

					o := pipeline.NewOrchestrator(pipeline.RollbackPolicy{OnApplyFailure: rollbackOn},
						pipeline.WithFailurePolicy(failurePolicies[failure]),
						pipeline.WithTerminalCleanup(func() { cleanups++ }))
					result := o.Execute(plan)

					fmt.Fprintf(&out, "ids=%v policy=%s rollback=%t outcomes=%v\n", ids, failure, rollbackOn, picked)
					fmt.Fprintf(&out, "  calls=%v cleanups=%d err=%q\n", log, cleanups, errText(result.Err))
					fmt.Fprintf(&out, "  apply=%s\n", renderStage(result.Apply))
					fmt.Fprintf(&out, "  rollback=%s\n", renderStage(result.Rollback))
					if result.Err == nil {
						explicit := o.Rollback(result)
						fmt.Fprintf(&out, "  explicit calls=%v cleanups=%d rollback=%s\n", log, cleanups, renderStage(explicit))
					}
				}
			}
		}
	}
	t.Logf("%d cases", cases)

	path := filepath.Join("testdata", "execution_matrix.golden")
	got := out.String()
	if *updatePipelineGolden {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("golden file %s is missing or unreadable (%v); generate it from the reference implementation with: go test ./internal/pipeline -run %s -update-pipeline-golden",
			path, err, t.Name())
	}
	if got == string(want) {
		return
	}
	gotLines, wantLines := strings.Split(got, "\n"), strings.Split(string(want), "\n")
	differing, first := 0, ""
	currentCase, lastCounted := "", ""
	for i := 0; i < len(gotLines) || i < len(wantLines); i++ {
		var g, w string
		if i < len(gotLines) {
			g = gotLines[i]
		}
		if i < len(wantLines) {
			w = wantLines[i]
		}
		if !strings.HasPrefix(g, "  ") {
			currentCase = g
		}
		if g == w {
			continue
		}
		if currentCase != lastCounted {
			differing++
			lastCounted = currentCase
		}
		if first == "" {
			first = fmt.Sprintf("line %d\n case: %s\n  got: %s\n want: %s", i+1, currentCase, g, w)
		}
	}
	t.Fatalf("output differs from %s in about %d cases; first at %s", path, differing, first)
}

func errText(err error) string {
	if err == nil {
		return "<nil>"
	}
	return strings.ReplaceAll(err.Error(), "\n", " | ")
}

func renderStage(stage pipeline.StageResult) string {
	var b strings.Builder
	fmt.Fprintf(&b, "{stage=%q success=%t err=%q steps=", stage.Stage, stage.Success, errText(stage.Err))
	if stage.Steps == nil {
		b.WriteString("nil")
	}
	for i, step := range stage.Steps {
		if i > 0 {
			b.WriteByte(' ')
		}
		fmt.Fprintf(&b, "%s:%s", step.StepID, step.Status)
		if step.Err != nil {
			fmt.Fprintf(&b, "(%s)", errText(step.Err))
		}
		// Each cause must stay reachable through the overall stage error.
		if step.Status == pipeline.StepStatusFailed && !errors.Is(stage.Err, step.Err) {
			b.WriteString("!unreachable")
		}
	}
	b.WriteByte('}')
	return b.String()
}
