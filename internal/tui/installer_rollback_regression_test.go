package tui

import (
	"errors"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/pipeline"
	"github.com/gentleman-programming/gentle-ai/v5/internal/planner"
	"github.com/gentleman-programming/gentle-ai/v5/internal/system"
)

// scriptedStep records its id in a shared run log and returns a fixed error.
type scriptedStep struct {
	id    string
	err   error
	order *[]string
}

func (s scriptedStep) ID() string { return s.id }

func (s scriptedStep) Run() error {
	*s.order = append(*s.order, s.id)
	return s.err
}

// scriptedRollbackStep is a scriptedStep that also records its compensation.
type scriptedRollbackStep struct {
	scriptedStep
	rolledBack *[]string
}

func (s scriptedRollbackStep) Rollback() error {
	*s.rolledBack = append(*s.rolledBack, s.id)
	return nil
}

// #4509: an install whose apply stage fails but whose rollback succeeds must
// hand control back to the user. It must not restart the executor, install
// anything more or touch user configuration.
func TestInstallerFailureWithSuccessfulRollbackReturnsControl(t *testing.T) {
	labels := []string{
		"prepare:check-dependencies",
		"prepare:backup-snapshot",
		"apply:rollback-restore",
		"opencode:background-activation",
		"agent:claude-code",
		"agent:hermes",
		"agent:opencode",
		"community-tool:codegraph",
		"opencode-plugin:sdd-engram-plugin",
		"opencode-plugin:sub-agent-statusline",
		"component:context7",
		"component:persona",
		"component:engram",
		"component:gga",
		"component:opencode-gentle-logo",
		"component:permissions",
		"component:sdd",
		"component:skills",
		"agent-guidance:claude-code",
		"agent-guidance:hermes",
		"agent-guidance:opencode",
		"component:compatibility-skills-refresh",
	}
	rollbackIDs := []string{
		"component:compatibility-skills-refresh",
		"opencode:background-activation",
		"apply:rollback-restore",
	}
	failure := errors.New("controlled CodeGraph probe failure")
	rollbackCapable := map[string]bool{
		"apply:rollback-restore":                 true,
		"opencode:background-activation":         true,
		"component:compatibility-skills-refresh": true,
	}

	var order, rolledBack []string
	plan := pipeline.StagePlan{}
	for index, label := range labels {
		step := scriptedStep{id: label, order: &order}
		if label == "community-tool:codegraph" {
			step.err = failure
		}
		switch {
		case index < 2:
			plan.Prepare = append(plan.Prepare, step)
		case rollbackCapable[label]:
			plan.Apply = append(plan.Apply, scriptedRollbackStep{scriptedStep: step, rolledBack: &rolledBack})
		default:
			plan.Apply = append(plan.Apply, step)
		}
	}

	const runID = 1
	m := installingModel(labels, runID)
	if !m.pipelineRunning || m.progressRun == nil || m.installRunID != runID {
		t.Fatalf("precondition: running=%v progressRun=%v runID=%d", m.pipelineRunning, m.progressRun != nil, m.installRunID)
	}
	// Having an executor turns off the manual development fallback; a restart
	// after completion would call it and panic.
	m.ExecuteFn = func(model.Selection, planner.ResolvedPlan, system.DetectionResult, pipeline.ProgressFunc) pipeline.ExecutionResult {
		panic("executor must not restart after completion")
	}

	orchestrator := pipeline.NewOrchestrator(
		pipeline.DefaultRollbackPolicy(),
		pipeline.WithFailurePolicy(pipeline.ContinueOnError),
		pipeline.WithProgressFunc(func(event pipeline.ProgressEvent) {
			next, _ := m.Update(StepProgressMsg{RunID: runID, StepID: event.StepID, Status: event.Status, Err: event.Err})
			m = next.(Model)
		}),
	)
	result := orchestrator.Execute(plan)

	if !errors.Is(result.Err, failure) {
		t.Fatalf("result.Err = %v, want the controlled failure", result.Err)
	}
	if result.Apply.Success {
		t.Fatal("apply stage reported success despite the failing step")
	}
	if !slices.Equal(order, labels) {
		t.Fatalf("run order = %q, want every step in order %q", order, labels)
	}
	if !result.Rollback.Success {
		t.Fatalf("rollback stage failed: %v", result.Rollback.Err)
	}
	if !slices.Equal(rolledBack, rollbackIDs) {
		t.Fatalf("rolled back %q, want %q", rolledBack, rollbackIDs)
	}
	if !m.pipelineRunning || m.progressRun == nil {
		t.Fatalf("run ended before completion was delivered: running=%v progressRun=%v", m.pipelineRunning, m.progressRun != nil)
	}

	m.progressRun.complete(result)
	msg := m.nextProgressCommand()()
	done, ok := msg.(PipelineDoneMsg)
	if !ok {
		t.Fatalf("next progress message = %T, want PipelineDoneMsg", msg)
	}
	if done.RunID != runID {
		t.Fatalf("PipelineDoneMsg.RunID = %d, want %d", done.RunID, runID)
	}

	next, cmd := m.Update(done)
	m = next.(Model)
	if m.pipelineRunning || m.progressRun != nil {
		t.Fatalf("run still active after done: running=%v progressRun=%v", m.pipelineRunning, m.progressRun != nil)
	}
	if cmd != nil {
		t.Fatal("done message scheduled another command")
	}
	if !errors.Is(m.Execution.Err, failure) {
		t.Fatalf("Execution.Err = %v, want the controlled failure", m.Execution.Err)
	}
	if logs := strings.Join(m.Progress.Logs, "\n"); !strings.Contains(logs, "pipeline completed with errors") {
		t.Fatalf("logs do not report completion with errors:\n%s", logs)
	}
	if got, want := len(m.Progress.Items), len(labels)+len(rollbackIDs); got != want {
		t.Fatalf("progress items = %d, want %d", got, want)
	}

	t.Logf("progress percent = %d, rollback rows = %q", m.Progress.Percent(), rollbackIDs)
	if m.Progress.Percent() != 100 || !m.Progress.Done() {
		t.Errorf("progress percent = %d, done = %v; want 100 and done", m.Progress.Percent(), m.Progress.Done())
	}

	view := m.View()
	for _, id := range rollbackIDs {
		if !strings.Contains(view, "↶ "+id+" (rolled back)") {
			t.Errorf("view does not show %q as rolled back", id)
		}
		if strings.Contains(view, "· "+id) {
			t.Errorf("view still shows %q as pending", id)
		}
	}
	for _, want := range []string{"Completed with errors:", "Press Enter to continue."} {
		if !strings.Contains(view, want) {
			t.Errorf("view does not contain %q", want)
		}
	}
	if strings.Contains(view, "completed successfully") {
		t.Error("view claims the install completed successfully")
	}

	orderBefore := slices.Clone(order)
	rolledBackBefore := slices.Clone(rolledBack)
	next, cmd = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(Model)
	if cmd != nil {
		t.Fatal("Enter after a failed install scheduled a command")
	}
	if m.pipelineRunning || m.progressRun != nil || m.installRunID != runID {
		t.Fatalf("Enter restarted the run: running=%v progressRun=%v runID=%d", m.pipelineRunning, m.progressRun != nil, m.installRunID)
	}
	if !slices.Equal(order, orderBefore) || !slices.Equal(rolledBack, rolledBackBefore) {
		t.Fatalf("Enter ran steps again: order=%q rolledBack=%q", order, rolledBack)
	}
	if m.Screen != ScreenComplete {
		t.Errorf("screen = %v, want ScreenComplete", m.Screen)
	}
	final := m.View()
	for _, want := range []string{"Installation completed with errors.", "controlled CodeGraph probe failure"} {
		if !strings.Contains(final, want) {
			t.Errorf("complete screen does not contain %q", want)
		}
	}
}
