package main

import (
	"bufio"
	"fmt"
	"io"
	"strings"
)

// welcomeTTYExchange watches the Welcome screen byte by byte and types q as
// soon as its stable menu is fully drawn.
func welcomeTTYExchange(reader *bufio.Reader, writer io.WriteCloser) error {
	var screen strings.Builder
	for {
		b, err := reader.ReadByte()
		if err != nil {
			return fmt.Errorf("read Welcome TUI before its stable menu: %w; output: %q", err, screen.String())
		}
		screen.WriteByte(b)
		drawn := screen.String()
		if strings.Contains(drawn, "Start installation") && strings.Contains(drawn, "q: quit") {
			_, err := writer.Write([]byte("q"))
			return err
		}
	}
}

// issue3776Journeys runs the Welcome TUI on a real pty.
func issue3776Journeys() []Journey {
	return []Journey{{
		ID:     "j120-welcome-tui-runs-under-a-real-tty",
		Title:  "#3776: Welcome TUI renders its stable menu under a real TTY and q exits",
		Source: "#3776: PTY-backed benchmark smoke journey",
		Review: reviewUntouched,
		Steps: []Step{
			b4FixtureStep("fixture: repository", baseRepo),
			{Name: "Welcome TUI renders its menu and quits", Composite: func(r *journeyRun) error {
				observation, err := r.runTTY(nil, false, welcomeTTYExchange)
				if err != nil {
					return err
				}
				if observation.ExitCode != 0 {
					return fmt.Errorf("Welcome TUI exited %d: %s", observation.ExitCode, strings.TrimSpace(observation.Stderr))
				}
				return nil
			}},
		},
	}}
}
