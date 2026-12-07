package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// SessionRecord is one line of the observed-mode session log.
type SessionRecord struct {
	Sequence       int      `json:"sequence"`
	TimestampNanos int64    `json:"timestamp_nanos"`
	Argv           []string `json:"argv"`
	Cwd            string   `json:"cwd"`
	ExitCode       int      `json:"exit_code"`
	Stdout         string   `json:"stdout"`
	Stderr         string   `json:"stderr"`
	StdoutCaptured bool     `json:"stdout_captured"`
	StderrCaptured bool     `json:"stderr_captured"`
	Envelope       string   `json:"envelope"`
	GitCalls       *int     `json:"git_calls,omitempty"`
}

// knownEnvelopes lists the envelope schemas the product is known to emit.
// It is informational: envelopeName returns any schema string it finds.
var knownEnvelopes = []string{
	"lsh.review-gate-result/v1",
	"lsh.review-integration.status/v2",
	"lsh.review-capture-preflight/v1",
	"lsh.review-result-artifact/v2",
	"lsh.review-verification-evidence/v2",
	"lsh.review-mode/v1",
	"lsh.review-mode-status/v1",
}

// envelopeName names the JSON envelope on stdout: its schema, else its
// operation, else "json". Output that is not a JSON object has no name.
func envelopeName(stdout string) string {
	var envelope map[string]any
	if err := json.Unmarshal([]byte(strings.TrimSpace(stdout)), &envelope); err != nil || envelope == nil {
		return ""
	}
	if schema, ok := envelope["schema"].(string); ok {
		return schema
	}
	if operation, ok := envelope["operation"].(string); ok {
		return operation
	}
	return "json"
}

// shellQuote wraps text in single quotes for /bin/sh.
func shellQuote(text string) string {
	return "'" + strings.ReplaceAll(text, "'", `'\''`) + "'"
}

// setupRecording writes the recording shim next to the session log, empties
// the log and prints how to use them.
func setupRecording(realBinary, outPath string) error {
	realPath, err := filepath.Abs(realBinary)
	if err != nil {
		return err
	}
	if _, err := os.Stat(realPath); err != nil {
		return fmt.Errorf("real binary: %w", err)
	}
	out, err := filepath.Abs(outPath)
	if err != nil {
		return err
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}

	shimDir := out + ".shim"
	if err := os.MkdirAll(shimDir, 0o755); err != nil {
		return err
	}
	script := "#!/bin/sh\nexec " + shellQuote(self) + " __shim --real " + shellQuote(realPath) +
		" --log " + shellQuote(out) + " -- \"$@\"\n"
	if err := os.WriteFile(filepath.Join(shimDir, productName), []byte(script), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(out, nil, 0o644); err != nil {
		return err
	}
	if err := os.MkdirAll(out+".gittrace", 0o755); err != nil {
		return err
	}

	fmt.Printf(`Recording shim ready.

1. Put the shim first on PATH in the shell your agent runs in:

   export PATH=%[1]s:$PATH

   (fish: set -gx PATH %[1]s $PATH)

2. Run your agent through the testing guide as usual. Every lsh
   invocation is appended to:

   %[2]s

3. When the session is over, compute the friction dimensions:

   %[3]s analyze --session %[2]s --out results-observed.json

The shim delegates to %[4]s and preserves argv, stdin, stdout, stderr and
the exit code exactly. Terminal streams are passed through untouched
rather than teed, so the product's own interactivity detection is
unchanged; the affected dimension is reported as null, never guessed.
`, shimDir, out, self, realPath)
	return nil
}

// isCharDevice reports whether the file is a character device such as a
// terminal.
func isCharDevice(file *os.File) bool {
	info, err := file.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

// b1Stream connects one output stream of the child: a character device is
// passed through untouched, anything else is teed into a buffer.
func b1Stream(target *os.File, buffer *bytes.Buffer) (io.Writer, bool) {
	if isCharDevice(target) {
		return target, false
	}
	return io.MultiWriter(target, buffer), true
}

// runShim runs the real binary transparently and appends what it saw to the
// session log. It returns the exit code to exit with.
func runShim(real, logPath string, args []string) int {
	var stdout, stderr bytes.Buffer
	command := exec.Command(real, args...)
	command.Stdin = os.Stdin
	var stdoutCaptured, stderrCaptured bool
	command.Stdout, stdoutCaptured = b1Stream(os.Stdout, &stdout)
	command.Stderr, stderrCaptured = b1Stream(os.Stderr, &stderr)

	command.Env = os.Environ()
	tracePath := ""
	if os.Getenv("GIT_TRACE") == "" {
		tracePath = fmt.Sprintf("%s.gittrace/%d.log", logPath, time.Now().UnixNano())
		command.Env = append(command.Env, "GIT_TRACE="+tracePath)
	}

	// A child that ran reports its own code (-1 after a signal); one that
	// never started is reported on the terminal and exits 126.
	exitCode := 0
	runErr := command.Run()
	if command.ProcessState != nil {
		exitCode = command.ProcessState.ExitCode()
	} else if runErr != nil {
		fmt.Fprintf(os.Stderr, "lsh-bench shim: %v\n", runErr)
		exitCode = 126
	}

	cwd, err := os.Getwd()
	if err != nil {
		cwd = ""
	}
	record := SessionRecord{
		TimestampNanos: time.Now().UnixNano(),
		Argv:           args,
		Cwd:            cwd,
		ExitCode:       exitCode,
		Stdout:         stdout.String(),
		Stderr:         stderr.String(),
		StdoutCaptured: stdoutCaptured,
		StderrCaptured: stderrCaptured,
		Envelope:       envelopeName(stdout.String()),
	}
	if tracePath != "" {
		record.GitCalls = countTrace(tracePath)
		_ = os.Remove(tracePath)
	}
	appendSessionRecord(logPath, record)
	return exitCode
}

// countTrace counts the git invocations a GIT_TRACE file recorded, or nil
// when the file cannot be read.
func countTrace(path string) *int {
	content, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	text := string(content)
	count := strings.Count(text, "trace: built-in: git ") + strings.Count(text, "trace: exec: git ")
	return &count
}

// appendSessionRecord appends one JSON line to the log under an exclusive
// lock. Every failure is dropped: the shim must never disturb the caller.
func appendSessionRecord(logPath string, record SessionRecord) {
	line, err := json.Marshal(record)
	if err != nil {
		return
	}
	file, err := os.OpenFile(logPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer file.Close()
	unlock := lockFile(file)
	_, _ = file.Write(append(line, '\n'))
	unlock()
}

// readSession loads a session log, orders it by timestamp and numbers it.
func readSession(path string) ([]SessionRecord, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var records []SessionRecord
	for _, line := range strings.Split(string(content), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var record SessionRecord
		if err := json.Unmarshal([]byte(line), &record); err != nil {
			return nil, fmt.Errorf("session line %d: %w", len(records)+1, err)
		}
		records = append(records, record)
	}
	if len(records) == 0 {
		return nil, errors.New("session contains no recorded invocations")
	}
	sort.SliceStable(records, func(i, j int) bool {
		return records[i].TimestampNanos < records[j].TimestampNanos
	})
	for index := range records {
		records[index].Sequence = index + 1
	}
	return records, nil
}
