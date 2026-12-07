package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/charmbracelet/x/xpty"
)

// Budgets of one pty conversation.
const (
	// ttyTimeout is how long the terminal may stay silent.
	ttyTimeout = 10 * time.Second
	// ttyOverallTimeout caps the whole exchange however chatty it is.
	ttyOverallTimeout = 2 * time.Minute
	// ttyCleanupGrace bounds each cleanup wait after a budget fired.
	ttyCleanupGrace = 250 * time.Millisecond
)

// errTTYWaitCleanupTimeout reports a process wait that was abandoned.
var errTTYWaitCleanupTimeout = errors.New("TTY wait cleanup timed out")

// Sandbox is the isolated world of one journey: its own HOME, XDG dirs, temp
// dir and git trace, plus free-form state the journey's steps share.
type Sandbox struct {
	Binary                    string
	PathOverride              string
	LoginShell                string
	Root, Home, Repo          string
	Remote                    string
	TracePath                 string
	BenchCrashAtPhase         string
	Lineage, Target, Revision string
	Scratch                   map[string]string
	UnavailableProcessTemp    string
	traceOffset               int64
}

// newSandbox lays out the directory tree under root.
func newSandbox(binary, root string) (*Sandbox, error) {
	home := filepath.Join(root, "home")
	for _, dir := range []string{
		home,
		filepath.Join(root, "tmp"),
		filepath.Join(home, ".config"),
		filepath.Join(home, ".cache"),
		filepath.Join(home, ".local", "share"),
		filepath.Join(home, ".local", "state"),
	} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, err
		}
	}
	return &Sandbox{
		Binary:    binary,
		Root:      root,
		Home:      home,
		Repo:      filepath.Join(home, "demo"),
		TracePath: filepath.Join(root, "git-trace.log"),
		Scratch:   map[string]string{},
	}, nil
}

// env is the closed environment every child of the sandbox receives.
func (s *Sandbox) env() []string {
	path := os.Getenv("PATH")
	if s.PathOverride != "" {
		path = s.PathOverride + string(os.PathListSeparator) + path
	}
	temp := filepath.Join(s.Root, "tmp")
	vars := []string{
		"PATH=" + path,
		"HOME=" + s.Home,
		"USERPROFILE=" + s.Home,
		"XDG_CONFIG_HOME=" + filepath.Join(s.Home, ".config"),
		"XDG_CACHE_HOME=" + filepath.Join(s.Home, ".cache"),
		"XDG_DATA_HOME=" + filepath.Join(s.Home, ".local", "share"),
		"XDG_STATE_HOME=" + filepath.Join(s.Home, ".local", "state"),
		"TMP=" + temp,
		"TEMP=" + temp,
		"TMPDIR=" + temp,
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_TERMINAL_PROMPT=0",
		"GIT_TRACE=" + s.TracePath,
		"NO_COLOR=1",
		"TERM=dumb",
		"LANG=C",
	}
	if s.LoginShell != "" {
		vars = append(vars, "SHELL="+s.LoginShell)
	}
	if s.BenchCrashAtPhase != "" {
		vars = append(vars, "LSH_BENCH_CRASH_AT_PHASE="+s.BenchCrashAtPhase)
	}
	if s.UnavailableProcessTemp != "" {
		// Appended last so exec's last-value-wins rule overrides the
		// sandbox temp directory.
		vars = append(vars,
			"TEMP="+s.UnavailableProcessTemp,
			"TMP="+s.UnavailableProcessTemp,
			"TMPDIR="+s.UnavailableProcessTemp)
	}
	return vars
}

// b2UntracedEnv is env with git tracing switched off.
func (s *Sandbox) b2UntracedEnv() []string {
	vars := s.env()
	for i, entry := range vars {
		if strings.HasPrefix(entry, "GIT_TRACE=") {
			vars[i] = "GIT_TRACE="
		}
	}
	return vars
}

// git runs fixture git in dir. It is never traced.
func (s *Sandbox) git(dir string, args ...string) error {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = s.b2UntracedEnv()
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, stderr.String())
	}
	return nil
}

// initRepo creates a throwaway repository on main with a fixed identity.
func (s *Sandbox) initRepo(path string) error {
	if err := os.MkdirAll(path, 0o755); err != nil {
		return err
	}
	for _, args := range [][]string{
		{"init", "-b", "main", "-q"},
		{"config", "user.email", "bench@example.invalid"},
		{"config", "user.name", "Bench"},
		{"config", "commit.gpgsign", "false"},
	} {
		if err := s.git(path, args...); err != nil {
			return err
		}
	}
	return s.write(filepath.Join(path, ".gitignore"), ".claude/\n.lsh/\n")
}

// write creates path's directory and writes content to it.
func (s *Sandbox) write(path, content string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(content), 0o644)
}

// gitCallsSince counts the git subprocesses traced since the previous call.
func (s *Sandbox) gitCallsSince() *int {
	info, err := os.Stat(s.TracePath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			zero := 0
			return &zero
		}
		return nil
	}
	file, err := os.Open(s.TracePath)
	if err != nil {
		return nil
	}
	defer file.Close()
	if _, err := file.Seek(s.traceOffset, io.SeekStart); err != nil {
		return nil
	}
	size := info.Size()
	buffer := make([]byte, size-s.traceOffset)
	n, _ := file.Read(buffer)
	s.traceOffset = size
	chunk := buffer[:n]
	count := bytes.Count(chunk, []byte("trace: built-in: git ")) + bytes.Count(chunk, []byte("trace: exec: git "))
	return &count
}

// b2Execute runs the product once in dir with the given environment.
func (s *Sandbox) b2Execute(dir string, args []string, stdin string, env []string) Observation {
	cmd := exec.Command(s.Binary, args...)
	cmd.Dir = dir
	cmd.Env = env
	cmd.Stdin = strings.NewReader(stdin)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	exitCode := 0
	if err := cmd.Run(); err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			exitCode = exitErr.ExitCode()
		} else {
			exitCode = -1
			stderr.WriteString("\nbench: " + err.Error())
		}
	}
	return Observation{
		Args:           args,
		ExitCode:       exitCode,
		Stdout:         stdout.String(),
		Stderr:         stderr.String(),
		StdoutCaptured: true,
		StderrCaptured: true,
	}
}

func (s *Sandbox) invoke(args []string) Observation { return s.invokeAt(s.Repo, args) }

func (s *Sandbox) invokeWithStdin(args []string, stdin string) Observation {
	return s.invokeAtWithStdin(s.Repo, args, stdin)
}

func (s *Sandbox) invokeAt(dir string, args []string) Observation {
	return s.invokeAtWithStdin(dir, args, "")
}

// invokeAtWithStdin is a traced product run in dir.
func (s *Sandbox) invokeAtWithStdin(dir string, args []string, stdin string) Observation {
	return s.b2Execute(dir, args, stdin, s.env())
}

// readBack reads product state without tracing; it is never counted.
func (s *Sandbox) readBack(args ...string) Observation { return s.readBackAt(s.Repo, args...) }

func (s *Sandbox) readBackAt(dir string, args ...string) Observation {
	return s.b2Execute(dir, args, "", s.b2UntracedEnv())
}

// invokeTTY runs the product on a fresh pty and drives it with exchange.
func (s *Sandbox) invokeTTY(dir string, args []string, exchange func(*bufio.Reader, io.WriteCloser) error) (Observation, error) {
	cmd := exec.Command(s.Binary, args...)
	cmd.Dir = dir
	cmd.Env = s.env()
	terminal, err := xpty.NewPty(80, 24)
	if err != nil {
		return interactiveObservation(args, -1, "", "bench: "+err.Error()), err
	}
	if err := terminal.Start(cmd); err != nil {
		_ = terminal.Close()
		return interactiveObservation(args, -1, "", "bench: "+err.Error()), err
	}
	return runTTY(cmd, terminal, args, exchange, xpty.WaitProcess)
}

func interactiveObservation(args []string, exitCode int, stdout, stderr string) Observation {
	return Observation{
		Args:           args,
		ExitCode:       exitCode,
		Stdout:         stdout,
		Stderr:         stderr,
		StdoutCaptured: true,
		StderrCaptured: true,
	}
}

func runTTY(cmd *exec.Cmd, terminal io.ReadWriteCloser, args []string, exchange func(*bufio.Reader, io.WriteCloser) error, wait func(context.Context, *exec.Cmd) error) (Observation, error) {
	return runTTYWithTimeout(cmd, terminal, args, exchange, ttyTimeout, wait)
}

func runTTYWithTimeout(cmd *exec.Cmd, terminal io.ReadWriteCloser, args []string, exchange func(*bufio.Reader, io.WriteCloser) error, timeout time.Duration, wait func(context.Context, *exec.Cmd) error) (Observation, error) {
	return runTTYWithDeadlines(cmd, terminal, args, exchange, timeout, ttyOverallTimeout, wait)
}

// ttyWatchdog cancels its context when the terminal stays silent for the
// inactivity budget or the exchange outlives the overall budget.
type ttyWatchdog struct {
	epoch      time.Time
	inactivity time.Duration
	overall    time.Duration
	progress   atomic.Int64 // offset from epoch of the last read with data
	ctx        context.Context
	cancel     context.CancelCauseFunc
	stopped    chan struct{}
	finished   chan struct{}
	stopOnce   sync.Once
}

func newTTYWatchdog(inactivity, overall time.Duration) *ttyWatchdog {
	ctx, cancel := context.WithCancelCause(context.Background())
	w := &ttyWatchdog{
		epoch:      time.Now(),
		inactivity: inactivity,
		overall:    overall,
		ctx:        ctx,
		cancel:     cancel,
		stopped:    make(chan struct{}),
		finished:   make(chan struct{}),
	}
	go w.loop()
	return w
}

func (w *ttyWatchdog) loop() {
	defer close(w.finished)
	for {
		now := time.Since(w.epoch)
		last := time.Duration(w.progress.Load())
		if now-last >= w.inactivity {
			w.cancel(fmt.Errorf("no PTY output for %s: %w", w.inactivity, context.DeadlineExceeded))
			return
		}
		if now >= w.overall {
			w.cancel(fmt.Errorf("TTY exchange exceeded its overall %s budget: %w", w.overall, context.DeadlineExceeded))
			return
		}
		sleep := last + w.inactivity - now
		if remaining := w.overall - now; remaining < sleep {
			sleep = remaining
		}
		timer := time.NewTimer(sleep)
		select {
		case <-w.stopped:
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}

// mark records that the terminal produced output now.
func (w *ttyWatchdog) mark() { w.progress.Store(int64(time.Since(w.epoch))) }

// fired is closed once the watchdog cancels (or is stopped).
func (w *ttyWatchdog) fired() <-chan struct{} { return w.ctx.Done() }

// cause is the budget that fired.
func (w *ttyWatchdog) cause() error { return context.Cause(w.ctx) }

// stop ends the loop, joins it and cancels the context with no cause.
func (w *ttyWatchdog) stop() {
	w.stopOnce.Do(func() {
		close(w.stopped)
		<-w.finished
		w.cancel(nil)
	})
}

// ttyProgressReader feeds the watchdog on every read that returns data.
type ttyProgressReader struct {
	reader   io.Reader
	watchdog *ttyWatchdog
}

func (r *ttyProgressReader) Read(p []byte) (int, error) {
	n, err := r.reader.Read(p)
	if n > 0 {
		r.watchdog.mark()
	}
	return n, err
}

// b2SyncBuffer is a transcript buffer safe for use across goroutines.
type b2SyncBuffer struct {
	mu     sync.Mutex
	buffer bytes.Buffer
}

func (b *b2SyncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buffer.Write(p)
}

func (b *b2SyncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buffer.String()
}

// awaitTTYResult waits up to grace for done; ok is false on expiry.
func awaitTTYResult(done <-chan error, grace time.Duration) (error, bool) {
	timer := time.NewTimer(grace)
	defer timer.Stop()
	select {
	case err := <-done:
		return err, true
	case <-timer.C:
		return nil, false
	}
}

// killProcess kills the child, treating an already finished one as success.
func killProcess(cmd *exec.Cmd) error {
	if cmd == nil || cmd.Process == nil {
		return nil
	}
	if err := cmd.Process.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
		return err
	}
	return nil
}

func isBenignTTYDrainError(err error) bool {
	return err == nil || errors.Is(err, io.EOF) || errors.Is(err, os.ErrClosed) ||
		strings.Contains(err.Error(), "input/output error")
}

func isBenignTTYCloseError(err error) bool {
	return err == nil || errors.Is(err, os.ErrClosed)
}

// runTTYWithDeadlines drives one pty conversation under both budgets and
// always returns: every goroutine is joined except a wait that never ends.
func runTTYWithDeadlines(cmd *exec.Cmd, terminal io.ReadWriteCloser, args []string, exchange func(*bufio.Reader, io.WriteCloser) error, inactivity, overall time.Duration, wait func(context.Context, *exec.Cmd) error) (Observation, error) {
	var closeOnce sync.Once
	var closeErr error
	closePTY := func() { closeOnce.Do(func() { closeErr = terminal.Close() }) }
	defer closePTY()

	watchdog := newTTYWatchdog(inactivity, overall)
	defer watchdog.stop()

	transcript := &b2SyncBuffer{}
	reader := bufio.NewReader(io.TeeReader(&ttyProgressReader{reader: terminal, watchdog: watchdog}, transcript))

	waitDone := make(chan error, 1)
	go func() { waitDone <- wait(context.Background(), cmd) }()
	exchangeDone := make(chan error, 1)
	go func() { exchangeDone <- exchange(reader, terminal) }()

	var exchangeErr, waitErr, timeoutErr, killErr, cleanupErr error
	exchangeFinished, waitFinished := false, false
	kill := func() { killErr = errors.Join(killErr, killProcess(cmd)) }

	select {
	case exchangeErr = <-exchangeDone:
		exchangeFinished = true
	case waitErr = <-waitDone:
		waitFinished = true
		if errors.Is(waitErr, context.DeadlineExceeded) || errors.Is(waitErr, context.Canceled) {
			timeoutErr = waitErr
			kill()
		}
	case <-watchdog.fired():
		timeoutErr = watchdog.cause()
		kill()
	}

	if !exchangeFinished {
		var ok bool
		if exchangeErr, ok = awaitTTYResult(exchangeDone, ttyCleanupGrace); !ok {
			// Closing the terminal unblocks the exchange's I/O.
			closePTY()
			exchangeErr = <-exchangeDone
		}
	}
	if exchangeErr != nil && timeoutErr == nil {
		kill()
	}

	drainDone := make(chan error, 1)
	go func() {
		_, err := io.Copy(io.Discard, reader)
		drainDone <- err
	}()

	if !waitFinished {
		select {
		case waitErr = <-waitDone:
		case <-watchdog.fired():
			if timeoutErr == nil {
				timeoutErr = watchdog.cause()
				kill()
			}
			var ok bool
			if waitErr, ok = awaitTTYResult(waitDone, ttyCleanupGrace); !ok {
				// The wait goroutine is abandoned here.
				cleanupErr = errTTYWaitCleanupTimeout
			}
		}
	}

	drainErr, ok := awaitTTYResult(drainDone, ttyCleanupGrace)
	if !ok {
		closePTY()
		drainErr = <-drainDone
	}
	closePTY()

	if isBenignTTYDrainError(drainErr) {
		drainErr = nil
	}
	finalCloseErr := closeErr
	if isBenignTTYCloseError(finalCloseErr) {
		finalCloseErr = nil
	}

	lifecycle := errors.Join(waitErr, cleanupErr)
	exitCode, stderr := 0, ""
	var exitErr *exec.ExitError
	switch {
	case errors.As(lifecycle, &exitErr):
		exitCode = exitErr.ExitCode()
	case lifecycle != nil:
		exitCode = -1
		stderr = "bench: " + lifecycle.Error()
	}
	return interactiveObservation(args, exitCode, transcript.String(), stderr),
		errors.Join(exchangeErr, killErr, drainErr, finalCloseErr, timeoutErr, lifecycle)
}

// Capability names the CLI surface a step needs: either a verb whose help
// lists the flags, or a probe argv the build must not reject.
type Capability struct {
	Verb  []string
	Flags []string
	Probe []string
}

// Step is one unit of a journey.
type Step struct {
	Name         string
	Fixture      func(*Sandbox) error
	Skip         func(*Sandbox) string
	Requires     *Capability
	Args         func(*Sandbox) ([]string, error)
	Stdin        string
	Composite    func(*journeyRun) error
	After        func(*Sandbox, Observation) error
	DeadEnd      bool
	ByDesign     *ByDesignDeclaration
	ModelRun     bool
	AbortOnBlock bool
}

// ReviewPrecondition is a journey's stated stance on the review switch.
type ReviewPrecondition string

const (
	reviewPreconditionUndeclared ReviewPrecondition = ""
	reviewOptedIn                ReviewPrecondition = "opted-in"
	reviewUntouched              ReviewPrecondition = "untouched"
)

// Journey is one driven scenario of the corpus.
type Journey struct {
	ID     string
	Title  string
	Source string
	Review ReviewPrecondition
	Steps  []Step
}

// b2UnsupportedSentinel marks a cached answer of a surface the build lacks.
const b2UnsupportedSentinel = "\x00unsupported"

// capabilityProbe answers capability questions once per key.
type capabilityProbe struct {
	sandbox *Sandbox
	cache   map[string]string
}

func newCapabilityProbe(sandbox *Sandbox) *capabilityProbe {
	return &capabilityProbe{sandbox: sandbox, cache: map[string]string{}}
}

func (p *capabilityProbe) supported(capability *Capability) (bool, string) {
	if capability == nil {
		return true, ""
	}
	if len(capability.Probe) > 0 {
		return p.probed(capability.Probe)
	}
	key := strings.Join(capability.Verb, " ")
	text, cached := p.cache[key]
	if !cached {
		argv := append(append([]string{}, capability.Verb...), "--help")
		observation := p.sandbox.invoke(argv)
		if IsUnsupported(observation) {
			text = b2UnsupportedSentinel
		} else {
			text = observation.Stdout + "\n" + observation.Stderr
		}
		p.cache[key] = text
	}
	if text == b2UnsupportedSentinel {
		return false, "verb not present: " + key
	}
	for _, flag := range capability.Flags {
		if !strings.Contains(text, flag) {
			return false, "flag not present: " + key + " " + flag
		}
	}
	return true, ""
}

func (p *capabilityProbe) probed(argv []string) (bool, string) {
	joined := strings.Join(argv, " ")
	key := "\x01" + joined
	text, cached := p.cache[key]
	if !cached {
		if IsUnsupported(p.sandbox.readBack(argv...)) {
			text = b2UnsupportedSentinel
		}
		p.cache[key] = text
	}
	if text == b2UnsupportedSentinel {
		return false, "surface not present: " + joined
	}
	return true, ""
}

// validateCorpus reports every static declaration problem of the corpus.
func validateCorpus(journeys []Journey) error {
	var problems []string
	for _, journey := range journeys {
		switch journey.Review {
		case reviewOptedIn, reviewUntouched:
		case reviewPreconditionUndeclared:
			problems = append(problems, journey.ID+": declares no review precondition, so whether it measures the review lifecycle at all would be inherited from the product's default instead of stated (set Review: reviewOptedIn or Review: reviewUntouched)")
		default:
			problems = append(problems, journey.ID+": declares an unrecognised review precondition "+string(journey.Review))
		}
		for _, step := range journey.Steps {
			for _, problem := range stepDeclarationProblems(step) {
				problems = append(problems, journey.ID+" / "+step.Name+": "+problem)
			}
		}
	}
	if len(problems) == 0 {
		return nil
	}
	return errors.New("corpus declaration errors:\n  " + strings.Join(problems, "\n  "))
}

func stepDeclarationProblems(step Step) []string {
	var problems []string
	if err := step.ByDesign.Validate(); err != nil {
		problems = append(problems, err.Error())
	}
	if step.ByDesign != nil && step.DeadEnd {
		problems = append(problems, "declares both by_design and dead_end, which are opposite claims: dead_end says there is no next action, by_design says the product already named one")
	}
	if step.Args == nil && step.ByDesign != nil {
		problems = append(problems, "declares by_design on a step that issues no invocation of its own, where the declaration never reaches the classifier")
	}
	if step.Args == nil && step.DeadEnd {
		problems = append(problems, "declares dead_end on a step that issues no invocation of its own, where the declaration never reaches the classifier")
	}
	return problems
}

// journeyRun is what composite steps drive the product through.
type journeyRun struct {
	sandbox     *Sandbox
	probe       *capabilityProbe
	accumulator *accumulator
	step        string
}

func (r *journeyRun) run(args []string, modelRun bool) Observation {
	return r.runAt(r.sandbox.Repo, args, modelRun)
}

// runAt is a counted invocation in dir.
func (r *journeyRun) runAt(dir string, args []string, modelRun bool) Observation {
	observation := r.sandbox.invokeAt(dir, args)
	r.b2Record(observation, modelRun)
	return observation
}

// runTTY is a counted pty invocation in the repository.
func (r *journeyRun) runTTY(args []string, modelRun bool, exchange func(*bufio.Reader, io.WriteCloser) error) (Observation, error) {
	observation, err := r.sandbox.invokeTTY(r.sandbox.Repo, args, exchange)
	r.b2Record(observation, modelRun)
	return observation, err
}

func (r *journeyRun) b2Record(observation Observation, modelRun bool) {
	record := r.accumulator.observe(r.step, observation, r.sandbox.gitCallsSince(), modelRun)
	r.accumulator.records = append(r.accumulator.records, record)
}

// optIntoReviewMode turns reviews on for the sandbox, uncounted and untraced.
func optIntoReviewMode(sandbox *Sandbox) error {
	anchor := filepath.Join(sandbox.Root, "review-opt-in")
	if err := os.MkdirAll(anchor, 0o755); err != nil {
		return err
	}
	if err := sandbox.git(anchor, "init", "-b", "main", "-q"); err != nil {
		return err
	}
	observation := sandbox.readBackAt(anchor, "review", "mode", "enable", "--scope", "global", "--json")
	if IsUnsupported(observation) {
		return errors.New("this build has no `review mode enable --scope global` surface to opt in with")
	}
	if observation.ExitCode != 0 {
		return fmt.Errorf("review mode enable --scope global exited %d: %s", observation.ExitCode, strings.TrimSpace(observation.Stderr))
	}
	effective, ok := envelopeString(observation.Stdout, "status", "effective")
	if !ok {
		return fmt.Errorf("review mode enable --scope global printed no status.effective: %s", strings.TrimSpace(observation.Stdout))
	}
	if effective != "on" {
		return fmt.Errorf("review mode enable --scope global left the switch %q, so this journey would measure a flow with reviews off", effective)
	}
	return nil
}

// runJourney drives one journey in a fresh sandbox that is removed afterwards.
func runJourney(binary string, journey Journey) JourneyResult {
	result := JourneyResult{ID: journey.ID, Title: journey.Title, Source: journey.Source, Status: StatusCompleted}
	fail := func(reason string) JourneyResult {
		result.Status = StatusFailed
		result.FailureReason = reason
		return result
	}

	root, err := os.MkdirTemp("", "lsh-bench-"+journey.ID+"-")
	if err != nil {
		return fail(err.Error())
	}
	defer os.RemoveAll(root)
	if resolved, err := filepath.EvalSymlinks(root); err == nil {
		root = resolved
	}
	sandbox, err := newSandbox(binary, root)
	if err != nil {
		return fail(err.Error())
	}
	acc := newAccumulator()
	probe := newCapabilityProbe(sandbox)
	run := &journeyRun{sandbox: sandbox, probe: probe, accumulator: acc}

	if journey.Review == reviewOptedIn {
		if err := optIntoReviewMode(sandbox); err != nil {
			return fail("review precondition: " + err.Error())
		}
	}

	unsupported := func(name, reason string) {
		result.Status = StatusUnsupported
		result.UnsupportedSteps = append(result.UnsupportedSteps, name+" ("+reason+")")
	}

steps:
	for _, step := range journey.Steps {
		run.step = step.Name
		if step.Skip != nil {
			if reason := step.Skip(sandbox); reason != "" {
				unsupported(step.Name, reason)
				break
			}
		}
		if step.Fixture != nil {
			if err := step.Fixture(sandbox); err != nil {
				result.Status = StatusFailed
				result.FailureReason = fmt.Sprintf("fixture %q: %v", step.Name, err)
				break
			}
		}
		if ok, reason := probe.supported(step.Requires); !ok {
			unsupported(step.Name, reason)
			if step.Args != nil || step.Composite != nil {
				break
			}
			continue
		}
		if step.Composite != nil {
			if err := step.Composite(run); err != nil {
				result.Status = StatusFailed
				result.FailureReason = fmt.Sprintf("step %q: %v", step.Name, err)
				break
			}
			continue
		}
		if step.Args == nil {
			continue
		}
		args, err := step.Args(sandbox)
		if err != nil {
			result.Status = StatusFailed
			result.FailureReason = fmt.Sprintf("step %q: %v", step.Name, err)
			break
		}
		observation := sandbox.invokeWithStdin(args, step.Stdin)
		observation.DeclaredDeadEnd = step.DeadEnd
		observation.DeclaredByDesign = step.ByDesign
		record := acc.observe(step.Name, observation, sandbox.gitCallsSince(), step.ModelRun)
		acc.records = append(acc.records, record)
		if record.Unsupported {
			unsupported(step.Name, "rejected at runtime")
			break
		}
		if step.After != nil {
			if err := step.After(sandbox, observation); err != nil {
				result.Status = StatusFailed
				result.FailureReason = fmt.Sprintf("step %q after: %v", step.Name, err)
				break steps
			}
		}
		if step.AbortOnBlock && record.Block != NotABlock && record.Block != BlockSelfRecovered {
			break
		}
	}

	if len(acc.deadTransitions) > 0 && result.Status != StatusFailed {
		result.Status = StatusFailed
		result.FailureReason = strings.Join(acc.deadTransitions, "; ")
	}
	result.Metrics = acc.metrics("")
	result.Commands = acc.records
	return result
}

// envelopeString reads the string at path in a JSON stdout.
func envelopeString(stdout string, path ...string) (string, bool) {
	var node any
	if err := json.Unmarshal([]byte(strings.TrimSpace(stdout)), &node); err != nil {
		return "", false
	}
	for _, key := range path {
		object, ok := node.(map[string]any)
		if !ok {
			return "", false
		}
		if node, ok = object[key]; !ok {
			return "", false
		}
	}
	value, ok := node.(string)
	return value, ok
}
