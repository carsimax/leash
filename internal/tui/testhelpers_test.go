package tui

import "github.com/gentleman-programming/gentle-ai/v5/internal/system"

// installingModel returns a model parked on the installing screen with a
// fresh progress run. A non-zero runID marks the pipeline as running.
func installingModel(labels []string, runID uint64) Model {
	m := NewModel(system.DetectionResult{}, "dev")
	m.Screen = ScreenInstalling
	m.pipelineRunning = runID != 0
	m.installRunID = runID
	m.progressRun = newInstallProgressRun()
	m.Progress = NewProgressState(labels)
	return m
}
