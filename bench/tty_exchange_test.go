package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/charmbracelet/x/xpty"
)

// TestT1TTYHelperProcess is the child the pty tests start. It does nothing in
// an ordinary run.
func TestT1TTYHelperProcess(t *testing.T) {
	if os.Getenv("T1_TTY_HELPER") != "1" {
		return
	}
	switch mode := os.Getenv("T1_TTY_HELPER_MODE"); mode {
	case "hang":
		for {
			time.Sleep(time.Hour)
		}
	case "burst":
		fmt.Print("ready\n")
		one := make([]byte, 1)
		if _, err := os.Stdin.Read(one); err != nil {
			t.Fatalf("read stdin: %v", err)
		}
		fmt.Print(strings.Repeat("x", 128*1024) + "done\n")
	default:
		t.Fatalf("unknown T1_TTY_HELPER_MODE %q", mode)
	}
}

// t1StartTTYHelper starts this test binary as a helper on a fresh pty.
func t1StartTTYHelper(t *testing.T, mode string) (*exec.Cmd, xpty.Pty) {
	t.Helper()
	terminal, err := xpty.NewPty(80, 24)
	if err != nil {
		t.Fatalf("open pty: %v", err)
	}
	cmd := exec.Command(os.Args[0], "-test.run=TestT1TTYHelperProcess")
	cmd.Env = append(os.Environ(), "T1_TTY_HELPER=1", "T1_TTY_HELPER_MODE="+mode)
	if err := terminal.Start(cmd); err != nil {
		_ = terminal.Close()
		t.Fatalf("start helper: %v", err)
	}
	t.Cleanup(func() {
		if cmd.ProcessState == nil && cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
	})
	return cmd, terminal
}

// t1TTYOutcome is what runTTYWithTimeout returned.
type t1TTYOutcome struct {
	observation Observation
	err         error
}

// t1RunTTY runs runTTYWithTimeout in a goroutine and returns its result channel.
func t1RunTTY(cmd *exec.Cmd, terminal io.ReadWriteCloser, exchange func(*bufio.Reader, io.WriteCloser) error, timeout time.Duration, wait func(context.Context, *exec.Cmd) error) <-chan t1TTYOutcome {
	done := make(chan t1TTYOutcome, 1)
	go func() {
		observation, err := runTTYWithTimeout(cmd, terminal, []string{"welcome"}, exchange, timeout, wait)
		done <- t1TTYOutcome{observation, err}
	}()
	return done
}

// t1Await waits for the runner or fails after limit.
func t1Await(t *testing.T, done <-chan t1TTYOutcome, limit time.Duration) t1TTYOutcome {
	t.Helper()
	select {
	case outcome := <-done:
		return outcome
	case <-time.After(limit):
		t.Fatalf("runTTYWithTimeout did not return within %s", limit)
		return t1TTYOutcome{}
	}
}

func t1WaitNil(context.Context, *exec.Cmd) error { return nil }

// t1BlockedTerminal blocks reads until Close; Close then waits until the
// exchange signals that it has finished.
type t1BlockedTerminal struct {
	closed    chan struct{}
	closeOnce sync.Once
	finished  <-chan struct{}
	served    bool
}

func (f *t1BlockedTerminal) Read(p []byte) (int, error) {
	<-f.closed
	if f.served {
		return 0, io.EOF
	}
	f.served = true
	return copy(p, "ready\n"), nil
}

func (f *t1BlockedTerminal) Write(p []byte) (int, error) { return len(p), nil }

func (f *t1BlockedTerminal) Close() error {
	f.closeOnce.Do(func() { close(f.closed) })
	<-f.finished
	return nil
}

func TestRunTTYClosesTheTerminalToReleaseABlockedExchange(t *testing.T) {
	finished := make(chan struct{})
	terminal := &t1BlockedTerminal{closed: make(chan struct{}), finished: finished}
	exchange := func(reader *bufio.Reader, _ io.WriteCloser) error {
		defer close(finished)
		_, err := reader.ReadString('\n')
		return err
	}
	outcome := t1Await(t, t1RunTTY(&exec.Cmd{}, terminal, exchange, time.Second, t1WaitNil), 5*time.Second)
	if outcome.err != nil {
		t.Fatalf("runTTYWithTimeout error = %v, want nil", outcome.err)
	}
}

// t1DrainTerminal blocks reads until Close, then reports the drain and holds
// it until the test releases it.
type t1DrainTerminal struct {
	closed       chan struct{}
	closeOnce    sync.Once
	drainStarted chan struct{}
	startOnce    sync.Once
	release      chan struct{}
}

func (f *t1DrainTerminal) Read([]byte) (int, error) {
	<-f.closed
	f.startOnce.Do(func() { close(f.drainStarted) })
	<-f.release
	return 0, io.EOF
}

func (f *t1DrainTerminal) Write(p []byte) (int, error) { return len(p), nil }

func (f *t1DrainTerminal) Close() error {
	f.closeOnce.Do(func() { close(f.closed) })
	return nil
}

func TestRunTTYWaitsForTheTranscriptDrain(t *testing.T) {
	terminal := &t1DrainTerminal{closed: make(chan struct{}), drainStarted: make(chan struct{}), release: make(chan struct{})}
	exchange := func(*bufio.Reader, io.WriteCloser) error { return nil }
	done := t1RunTTY(&exec.Cmd{}, terminal, exchange, time.Second, t1WaitNil)

	select {
	case <-terminal.drainStarted:
	case <-time.After(5 * time.Second):
		close(terminal.release)
		t.Fatal("the drain never started")
	}
	select {
	case outcome := <-done:
		close(terminal.release)
		t.Fatalf("runTTYWithTimeout returned before the drain finished (err %v)", outcome.err)
	case <-time.After(ttyCleanupGrace + 100*time.Millisecond):
	}
	close(terminal.release)
	if outcome := t1Await(t, done, 5*time.Second); outcome.err != nil {
		t.Fatalf("runTTYWithTimeout error = %v, want nil", outcome.err)
	}
}

func TestRunTTYInactivityKillsAndReapsARealChild(t *testing.T) {
	cmd, terminal := t1StartTTYHelper(t, "hang")
	var waits atomic.Int32
	wait := func(ctx context.Context, cmd *exec.Cmd) error {
		waits.Add(1)
		if _, ok := ctx.Deadline(); ok {
			return errors.New("WaitProcess context has a deadline")
		}
		return xpty.WaitProcess(ctx, cmd)
	}
	exchange := func(*bufio.Reader, io.WriteCloser) error { return nil }

	started := time.Now()
	outcome := t1Await(t, t1RunTTY(cmd, terminal, exchange, 100*time.Millisecond, wait), 5*time.Second)
	elapsed := time.Since(started)

	if !errors.Is(outcome.err, context.DeadlineExceeded) {
		t.Errorf("error = %v, want context.DeadlineExceeded", outcome.err)
	}
	if elapsed > time.Second {
		t.Errorf("runTTYWithTimeout took %s, want under 1s", elapsed)
	}
	if got := waits.Load(); got != 1 {
		t.Errorf("wait called %d times, want 1", got)
	}
	if cmd.ProcessState == nil {
		t.Error("the child was not reaped")
	}
	if outcome.observation.ExitCode != -1 {
		t.Errorf("exit code = %d, want -1", outcome.observation.ExitCode)
	}
}

func TestRunTTYDrainsOutputAfterTheExchange(t *testing.T) {
	cmd, terminal := t1StartTTYHelper(t, "burst")
	exchange := func(reader *bufio.Reader, writer io.WriteCloser) error {
		line, err := reader.ReadString('\n')
		if err != nil {
			return err
		}
		if line != "ready\r\n" {
			return fmt.Errorf("first line = %q, want %q", line, "ready\r\n")
		}
		_, err = io.WriteString(writer, "q\n")
		return err
	}
	outcome := t1Await(t, t1RunTTY(cmd, terminal, exchange, 5*time.Second, xpty.WaitProcess), 30*time.Second)
	if outcome.err != nil {
		t.Fatalf("runTTYWithTimeout error = %v, want nil", outcome.err)
	}
	stdout := outcome.observation.Stdout
	if !strings.Contains(stdout, "done") {
		t.Error("transcript lacks the final done line")
	}
	if len(stdout) < 128*1024 {
		t.Errorf("transcript holds %d bytes, want at least %d", len(stdout), 128*1024)
	}
	if cmd.ProcessState == nil {
		t.Error("the child was not reaped")
	}
}

// t1Frame is a silence followed by the text the fake child prints.
type t1Frame struct {
	silence time.Duration
	text    string
}

// t1ScriptedTerminal plays frames; a write containing q quits the fake child.
type t1ScriptedTerminal struct {
	frames    []t1Frame
	pending   string
	closed    chan struct{}
	closeOnce sync.Once
	quit      chan struct{}
	quitOnce  sync.Once
}

func (f *t1ScriptedTerminal) Read(p []byte) (int, error) {
	if f.pending == "" && len(f.frames) > 0 {
		frame := f.frames[0]
		f.frames = f.frames[1:]
		timer := time.NewTimer(frame.silence)
		select {
		case <-f.closed:
			timer.Stop()
			return 0, os.ErrClosed
		case <-timer.C:
		}
		f.pending = frame.text
	}
	if f.pending != "" {
		n := copy(p, f.pending)
		f.pending = f.pending[n:]
		return n, nil
	}
	select {
	case <-f.closed:
		return 0, os.ErrClosed
	case <-f.quit:
		return 0, io.EOF
	}
}

func (f *t1ScriptedTerminal) Write(p []byte) (int, error) {
	if strings.Contains(string(p), "q") {
		f.quitOnce.Do(func() { close(f.quit) })
	}
	return len(p), nil
}

func (f *t1ScriptedTerminal) Close() error {
	f.closeOnce.Do(func() { close(f.closed) })
	return nil
}

// Issue #3971 with every duration scaled down: the whole exchange outlasts
// the inactivity budget, but no single silence does.
func TestRunTTYTreatsPTYBytesAsProgress(t *testing.T) {
	const banner = "review is currently ENABLED globally."
	terminal := &t1ScriptedTerminal{
		frames: []t1Frame{
			{400 * time.Millisecond, "\x1b[2J\x1b[HReceipt-Driven Development\r\n"},
			{400 * time.Millisecond, "review is currently "},
			{700 * time.Millisecond, "ENABLED globally.\r\n"},
		},
		closed: make(chan struct{}),
		quit:   make(chan struct{}),
	}
	wait := func(context.Context, *exec.Cmd) error {
		select {
		case <-terminal.quit:
		case <-terminal.closed:
		}
		return nil
	}
	exchange := func(reader *bufio.Reader, writer io.WriteCloser) error {
		var screen strings.Builder
		for !strings.Contains(screen.String(), banner) {
			b, err := reader.ReadByte()
			if err != nil {
				return err
			}
			screen.WriteByte(b)
		}
		_, err := io.WriteString(writer, "q")
		return err
	}
	outcome := t1Await(t, t1RunTTY(&exec.Cmd{}, terminal, exchange, time.Second, wait), 10*time.Second)
	if outcome.err != nil {
		t.Fatalf("runTTYWithTimeout error = %v, want nil", outcome.err)
	}
	if !strings.Contains(outcome.observation.Stdout, banner) {
		t.Errorf("transcript %q lacks the banner", outcome.observation.Stdout)
	}
	if outcome.observation.ExitCode != 0 {
		t.Errorf("exit code = %d, want 0", outcome.observation.ExitCode)
	}
}

var (
	t1ErrCloseFailed = errors.New("close failed")
	t1ErrWaitFailed  = errors.New("wait failed")
)

// t1FailingClose counts Close calls, closes the real pty and reports a failure.
type t1FailingClose struct {
	io.ReadWriteCloser
	closes atomic.Int32
}

func (f *t1FailingClose) Close() error {
	f.closes.Add(1)
	_ = f.ReadWriteCloser.Close()
	return t1ErrCloseFailed
}

func TestRunTTYJoinsCloseAndWaitFailures(t *testing.T) {
	cmd, pty := t1StartTTYHelper(t, "hang")
	terminal := &t1FailingClose{ReadWriteCloser: pty}
	var waits atomic.Int32
	wait := func(ctx context.Context, cmd *exec.Cmd) error {
		waits.Add(1)
		_ = xpty.WaitProcess(ctx, cmd)
		return t1ErrWaitFailed
	}
	exchange := func(*bufio.Reader, io.WriteCloser) error { return errors.New("exchange failed") }

	outcome := t1Await(t, t1RunTTY(cmd, terminal, exchange, time.Second, wait), 10*time.Second)
	if !errors.Is(outcome.err, t1ErrWaitFailed) {
		t.Errorf("error %v does not carry %q", outcome.err, t1ErrWaitFailed)
	}
	if !errors.Is(outcome.err, t1ErrCloseFailed) {
		t.Errorf("error %v does not carry %q", outcome.err, t1ErrCloseFailed)
	}
	if outcome.observation.ExitCode != -1 {
		t.Errorf("exit code = %d, want -1", outcome.observation.ExitCode)
	}
	if !strings.Contains(outcome.observation.Stderr, "wait failed") {
		t.Errorf("stderr %q does not mention wait failed", outcome.observation.Stderr)
	}
	if got := waits.Load(); got != 1 {
		t.Errorf("wait called %d times, want 1", got)
	}
	if got := terminal.closes.Load(); got != 1 {
		t.Errorf("Close called %d times, want 1", got)
	}
	if cmd.ProcessState == nil {
		t.Error("the child was not reaped")
	}
}
