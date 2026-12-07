package tui

import (
	"fmt"
	"sync"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/gentleman-programming/gentle-ai/v5/internal/pipeline"
	"github.com/gentleman-programming/gentle-ai/v5/internal/tui/screens"
)

// ProgressItem is one install step shown on the progress screen. Nested items
// were reported by the pipeline but were not part of the planned labels.
type ProgressItem struct {
	Label  string
	Status string
	Nested bool
}

const (
	ProgressStatusPending = "pending"
	ProgressStatusRunning = "running"
)

// ProgressState tracks the install steps, the current step and the log.
type ProgressState struct {
	Items   []ProgressItem
	Current int
	Logs    []string
}

// NewProgressState returns one pending item per label and no current step.
func NewProgressState(labels []string) ProgressState {
	items := make([]ProgressItem, 0, len(labels))
	for _, label := range labels {
		items = append(items, ProgressItem{Label: label, Status: ProgressStatusPending})
	}
	return ProgressState{Items: items, Current: -1}
}

func (p *ProgressState) inRange(index int) bool {
	return index >= 0 && index < len(p.Items)
}

// Start marks the item at index as running and makes it current.
func (p *ProgressState) Start(index int) {
	if !p.inRange(index) {
		return
	}
	p.Current = index
	p.Items[index].Status = ProgressStatusRunning
}

// Mark sets the status of the item at index and moves past it.
func (p *ProgressState) Mark(index int, status string) {
	if !p.inRange(index) {
		return
	}
	p.Items[index].Status = status
	p.Current = index + 1
}

// AppendLog adds a formatted log line.
func (p *ProgressState) AppendLog(format string, args ...any) {
	p.Logs = append(p.Logs, fmt.Sprintf(format, args...))
}

// Done reports whether every item reached a final status.
func (p ProgressState) Done() bool {
	return p.Percent() >= 100
}

// Percent is the share of items with a final status, rounded down.
func (p ProgressState) Percent() int {
	if len(p.Items) == 0 {
		return 100
	}
	finished := 0
	for _, item := range p.Items {
		if isFinalStatus(item.Status) {
			finished++
		}
	}
	return finished * 100 / len(p.Items)
}

func isFinalStatus(status string) bool {
	switch pipeline.StepStatus(status) {
	case pipeline.StepStatusSucceeded, pipeline.StepStatusFailed,
		pipeline.StepStatusSkipped, pipeline.StepStatusRolledBack:
		return true
	}
	return false
}

// ProgressFromExecution rebuilds progress from a finished execution: the
// prepare, apply and rollback steps in that order, each with its status.
func ProgressFromExecution(result pipeline.ExecutionResult) ProgressState {
	var steps []pipeline.StepResult
	steps = append(steps, result.Prepare.Steps...)
	steps = append(steps, result.Apply.Steps...)
	steps = append(steps, result.Rollback.Steps...)

	labels := make([]string, len(steps))
	for i, step := range steps {
		labels[i] = step.StepID
	}
	progress := NewProgressState(labels)
	for i, step := range steps {
		progress.Mark(i, string(step.Status))
	}
	return progress
}

// HasFailures reports whether some item failed.
func (p ProgressState) HasFailures() bool {
	for _, item := range p.Items {
		if item.Status == string(pipeline.StepStatusFailed) {
			return true
		}
	}
	return false
}

// ViewModel converts the state into what the installing screen renders.
func (p ProgressState) ViewModel() screens.InstallProgress {
	current := ""
	if p.inRange(p.Current) {
		current = p.Items[p.Current].Label
	}
	items := make([]screens.ProgressItem, len(p.Items))
	for i, item := range p.Items {
		items[i] = screens.ProgressItem{Label: item.Label, Status: item.Status}
	}
	var logs []string
	if p.Logs != nil {
		logs = append([]string{}, p.Logs...)
	}
	percent := p.Percent()
	return screens.InstallProgress{
		Percent:     percent,
		CurrentStep: current,
		Items:       items,
		Logs:        logs,
		Done:        percent >= 100,
		Failed:      p.HasFailures(),
	}
}

// installProgressRun carries the progress events of one pipeline run from
// the executor goroutine to the model without dropping any of them.
type installProgressRun struct {
	mu     sync.Mutex
	events []pipeline.ProgressEvent
	result pipeline.ExecutionResult
	done   bool
	notify chan struct{}
}

func newInstallProgressRun() *installProgressRun {
	return &installProgressRun{notify: make(chan struct{}, 1)}
}

func (r *installProgressRun) signal() {
	select {
	case r.notify <- struct{}{}:
	default:
	}
}

// publish queues an event unless the run is already complete.
func (r *installProgressRun) publish(event pipeline.ProgressEvent) {
	r.mu.Lock()
	if r.done {
		r.mu.Unlock()
		return
	}
	r.events = append(r.events, event)
	r.mu.Unlock()
	r.signal()
}

// complete stores the final result; later calls are ignored.
func (r *installProgressRun) complete(result pipeline.ExecutionResult) {
	r.mu.Lock()
	if !r.done {
		r.result = result
		r.done = true
	}
	r.mu.Unlock()
	r.signal()
}

// nextMessage blocks until an event is queued or the run is complete, and
// returns the oldest event, or the done message once the queue is empty.
func (r *installProgressRun) nextMessage(runID uint64) tea.Msg {
	for {
		r.mu.Lock()
		if len(r.events) > 0 {
			event := r.events[0]
			r.events = r.events[1:]
			r.mu.Unlock()
			return StepProgressMsg{RunID: runID, StepID: event.StepID, Status: event.Status, Err: event.Err}
		}
		if r.done {
			result := r.result
			r.mu.Unlock()
			return PipelineDoneMsg{RunID: runID, Result: result}
		}
		r.mu.Unlock()
		<-r.notify
	}
}

// progressEventCommand reads the next message of run.
func progressEventCommand(run *installProgressRun, runID uint64) tea.Cmd {
	return func() tea.Msg { return run.nextMessage(runID) }
}
