package upgrade

import (
	"fmt"
	"io"
	"strings"
	"time"
)

const spinnerInterval = 80 * time.Millisecond

var spinnerFrames = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

// CLISpinner animates one progress line until it is finished. It must be
// finished exactly once.
type CLISpinner struct {
	w       io.Writer
	message string
	stop    chan struct{}
	stopped chan struct{}
}

// NewSpinner writes the first frame and keeps animating in the background.
func NewSpinner(w io.Writer, message string) *CLISpinner {
	s := &CLISpinner{w: w, message: message, stop: make(chan struct{}), stopped: make(chan struct{})}
	s.writeFrame("", 0)
	go s.animate()
	return s
}

func (s *CLISpinner) animate() {
	defer close(s.stopped)
	ticker := time.NewTicker(spinnerInterval)
	defer ticker.Stop()
	for frame := 1; ; frame++ {
		select {
		case <-s.stop:
			return
		case <-ticker.C:
			s.writeFrame("\r", frame)
		}
	}
}

func (s *CLISpinner) writeFrame(prefix string, frame int) {
	fmt.Fprintf(s.w, "%s  %s %s...", prefix, spinnerFrames[frame%len(spinnerFrames)], s.message)
}

// Finish replaces the animation with a success or failure line.
func (s *CLISpinner) Finish(success bool) {
	if success {
		s.finish("✓")
		return
	}
	s.finish("✗")
}

// FinishSkipped replaces the animation with a skipped line.
func (s *CLISpinner) FinishSkipped() {
	s.finish("--")
}

// finish stops the animation before writing, so the final line is the last
// thing written and no two writes overlap.
func (s *CLISpinner) finish(mark string) {
	close(s.stop)
	<-s.stopped
	blank := strings.Repeat(" ", len(s.message)+20)
	fmt.Fprintf(s.w, "\r%s\r  %s %s\n", blank, mark, s.message)
}
