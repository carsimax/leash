package engram

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os/exec"
	"slices"
	"strings"
	"time"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents"
	"github.com/gentleman-programming/gentle-ai/v5/internal/agents/claude"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/filemerge"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

// ErrNotInstalled says the bare `engram` command is not on PATH.
var ErrNotInstalled = errors.New("engram binary not found on PATH")

// StdioCommand is an MCP server command as an agent persisted it.
type StdioCommand struct {
	Command string
	Args    []string
	// Source is the file the command was read from.
	Source string
	// Timeout is the configured start-up timeout; zero means none.
	Timeout time.Duration
}

const initializeRequest = `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05","capabilities":{},"clientInfo":{"name":"lsh-doctor","version":"0"}}}` + "\n"

// Seams of the probe.
var (
	// stdioProbeTimeout is the deadline for process start plus handshake. A
	// healthy store has been measured at five seconds for the handshake
	// alone, so the default leaves generous room.
	stdioProbeTimeout = 15 * time.Second

	stdioHandshakeFn = stdioHandshake

	writeStdioInitializeRequest = io.WriteString
)

// StdioProbeDeadline returns the probe deadline for a configured timeout.
func StdioProbeDeadline(configured time.Duration) time.Duration {
	return stdioProbeDeadline(configured)
}

func stdioProbeDeadline(configured time.Duration) time.Duration {
	if configured > 0 {
		return configured
	}
	return stdioProbeTimeout
}

// ProbeStdio starts the MCP command and checks that it answers an
// initialize request. A bare `engram` that is not on PATH is reported as
// ErrNotInstalled; a configured path that is missing keeps its own error.
func ProbeStdio(ctx context.Context, timeout time.Duration, command string, args ...string) error {
	err := stdioHandshakeFn(ctx, stdioProbeDeadline(timeout), command, args...)
	if errors.Is(err, exec.ErrNotFound) && strings.TrimSpace(command) == engramBinaryName {
		return ErrNotInstalled
	}
	return err
}

// stdioFrame is one line the server wrote to stdout, or the read failure
// that ended the stream.
type stdioFrame struct {
	text string
	err  error
}

// stdioHandshake runs one initialize exchange with the command and leaves no
// process behind. When the deadline passes or ctx ends, it returns the
// context's cause.
func stdioHandshake(ctx context.Context, timeout time.Duration, name string, args ...string) error {
	ctx, cancel := context.WithTimeout(ctx, stdioProbeDeadline(timeout))
	defer cancel()

	cmd := execCommandContext(ctx, name, args...)
	startInOwnProcessGroup(cmd)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return fmt.Errorf("open engram mcp stdin: %w", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("open engram mcp stdout: %w", err)
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start %s: %w", name, err)
	}

	frames := make(chan stdioFrame)
	readerGone := make(chan struct{})
	go readStdioFrames(stdout, frames, ctx.Done(), readerGone)

	err = exchangeInitialize(ctx, cmd, stdin, frames)
	killProcessGroup(cmd)
	if ctx.Err() == nil {
		// Let the reader finish before Wait closes the pipe under it.
		drainStdioFrames(ctx, frames)
	}
	waitErr := cmd.Wait()
	<-readerGone

	switch {
	case err != nil && ctx.Err() != nil:
		return context.Cause(ctx)
	case err != nil:
		return err
	case waitErr != nil && !endedByKill(waitErr) && ctx.Err() == nil:
		return fmt.Errorf("wait for engram mcp process: %w", waitErr)
	}
	return nil
}

// readStdioFrames sends each stdout line, then closes frames at the end of
// the stream. It gives up when stop closes.
func readStdioFrames(stdout io.Reader, frames chan<- stdioFrame, stop <-chan struct{}, gone chan<- struct{}) {
	defer close(gone)
	defer close(frames)
	send := func(frame stdioFrame) bool {
		select {
		case frames <- frame:
			return true
		case <-stop:
			return false
		}
	}
	reader := bufio.NewReader(stdout)
	for {
		line, err := reader.ReadString('\n')
		if line != "" && !send(stdioFrame{text: line}) {
			return
		}
		if err != nil {
			if err != io.EOF {
				send(stdioFrame{err: err})
			}
			return
		}
	}
}

func drainStdioFrames(ctx context.Context, frames <-chan stdioFrame) {
	for {
		select {
		case _, open := <-frames:
			if !open {
				return
			}
		case <-ctx.Done():
			return
		}
	}
}

// exchangeInitialize sends the request and judges what the server answers.
// After a valid response it kills the process tree and requires that nothing
// else was written.
func exchangeInitialize(ctx context.Context, cmd *exec.Cmd, stdin io.WriteCloser, frames <-chan stdioFrame) error {
	sendErr := sendInitialize(stdin)

	response, err := nextStdioFrame(ctx, frames)
	if err != nil {
		return err
	}
	if response == nil {
		return errors.New("engram mcp exited without answering initialize")
	}
	if err := validateInitializeResponse(*response); err != nil {
		return err
	}
	// A server that answered although the request could not be delivered
	// did not answer this request.
	if sendErr != nil {
		return sendErr
	}

	killProcessGroup(cmd)
	extra, err := nextStdioFrame(ctx, frames)
	if err != nil {
		return err
	}
	if extra == nil {
		return nil
	}
	if _, err := decodeFrame(*extra); err != nil {
		return err
	}
	return errors.New("engram mcp wrote an unexpected stdout frame after initialize response")
}

func sendInitialize(stdin io.WriteCloser) error {
	_, writeErr := writeStdioInitializeRequest(stdin, initializeRequest)
	closeErr := stdin.Close()
	if writeErr != nil {
		return fmt.Errorf("write engram mcp initialize request: %w", writeErr)
	}
	if closeErr != nil {
		return fmt.Errorf("close engram mcp stdin: %w", closeErr)
	}
	return nil
}

// nextStdioFrame returns the next stdout line, or nil at the end of the
// stream.
func nextStdioFrame(ctx context.Context, frames <-chan stdioFrame) (*string, error) {
	select {
	case frame, open := <-frames:
		switch {
		case !open:
			return nil, nil
		case frame.err != nil:
			return nil, fmt.Errorf("read engram mcp output: %w", frame.err)
		}
		return &frame.text, nil
	case <-ctx.Done():
		return nil, context.Cause(ctx)
	}
}

func decodeFrame(frame string) (map[string]json.RawMessage, error) {
	if strings.TrimSpace(frame) == "" {
		return nil, errors.New("invalid MCP stdout: empty frame")
	}
	var envelope map[string]json.RawMessage
	if err := json.Unmarshal([]byte(frame), &envelope); err != nil {
		return nil, fmt.Errorf("invalid MCP stdout: malformed JSON-RPC frame: %w", err)
	}
	if envelope == nil {
		return nil, errors.New("invalid MCP stdout: malformed JSON-RPC frame: not an object")
	}
	return envelope, nil
}

// validateInitializeResponse checks that frame is the JSON-RPC response to
// request 1 and carries a usable initialize result.
func validateInitializeResponse(frame string) error {
	envelope, err := decodeFrame(frame)
	if err != nil {
		return err
	}
	if !rawEquals(envelope["jsonrpc"], `"2.0"`) {
		return errors.New(`invalid MCP stdout: jsonrpc must be "2.0"`)
	}
	if !rawEquals(envelope["id"], "1") {
		return errors.New("invalid MCP stdout: unexpected response id")
	}
	if _, present := envelope["method"]; present {
		return errors.New("invalid MCP stdout: initialize response must not include method")
	}
	if rpcError, present := envelope["error"]; present {
		if isJSONNull(rpcError) {
			return errors.New("invalid MCP stdout: error must be absent or a JSON-RPC error object")
		}
		return fmt.Errorf("engram mcp initialize returned error: %s", rpcError)
	}
	if err := validateInitializeResult(envelope); err != nil {
		return fmt.Errorf("engram mcp initialize returned invalid result: %w", err)
	}
	return nil
}

func validateInitializeResult(envelope map[string]json.RawMessage) error {
	raw, present := envelope["result"]
	if !present {
		return errors.New("result is required")
	}
	result, ok := rawObject(raw)
	if !ok {
		return errors.New("result must be an object")
	}
	if !isNonBlankString(result["protocolVersion"]) {
		return errors.New("protocolVersion must be a non-empty string")
	}
	if _, ok := rawObject(result["capabilities"]); !ok {
		return errors.New("capabilities must be an object")
	}
	rawInfo, present := result["serverInfo"]
	if !present {
		return errors.New("serverInfo is required")
	}
	info, ok := rawObject(rawInfo)
	if !ok {
		return errors.New("serverInfo must be an object")
	}
	if !isNonBlankString(info["name"]) || !isNonBlankString(info["version"]) {
		return errors.New("serverInfo.name and serverInfo.version must be non-empty strings")
	}
	return nil
}

func rawEquals(raw json.RawMessage, want string) bool {
	return string(bytes.TrimSpace(raw)) == want
}

func isJSONNull(raw json.RawMessage) bool { return rawEquals(raw, "null") }

func rawObject(raw json.RawMessage) (map[string]json.RawMessage, bool) {
	var object map[string]json.RawMessage
	if len(raw) == 0 || json.Unmarshal(raw, &object) != nil || object == nil {
		return nil, false
	}
	return object, true
}

func isNonBlankString(raw json.RawMessage) bool {
	var text string
	return len(raw) > 0 && !isJSONNull(raw) && json.Unmarshal(raw, &text) == nil && strings.TrimSpace(text) != ""
}

// --- persisted commands ---

// ReadPersistedStdioCommands returns the engram server command each given
// agent has on disk, without duplicates. Unknown agents and agents without
// MCP support are skipped; a missing file contributes nothing.
func ReadPersistedStdioCommands(homeDir string, installedAgentIDs []string) ([]StdioCommand, error) {
	commands := []StdioCommand{}
	var sources, signatures []string
	for _, id := range installedAgentIDs {
		adapter, err := agents.NewAdapter(model.AgentID(id))
		if err != nil || !adapter.SupportsMCP() {
			continue
		}
		path := persistedServerPath(homeDir, adapter)
		if path == "" || slices.Contains(sources, path) {
			continue
		}
		sources = append(sources, path)
		command, found, err := readPersistedCommand(path)
		if err != nil {
			return nil, err
		}
		signature := strings.Join(append([]string{command.Command}, command.Args...), "\x00")
		if !found || slices.Contains(signatures, signature) {
			continue
		}
		signatures = append(signatures, signature)
		commands = append(commands, command)
	}
	return commands, nil
}

// persistedServerPath is the file in which the agent keeps the server at
// user scope.
func persistedServerPath(homeDir string, adapter agents.Adapter) string {
	if adapter.Agent() == model.AgentClaudeCode {
		return claude.UserConfigPath(homeDir)
	}
	return adapter.MCPConfigPath(homeDir, engramServerName)
}

func readPersistedCommand(path string) (StdioCommand, bool, error) {
	data, err := osReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return StdioCommand{}, false, nil
	}
	if err != nil {
		return StdioCommand{}, false, fmt.Errorf("read persisted engram MCP configuration %q: %w", path, err)
	}
	document, err := filemerge.UnmarshalJSONObject(data)
	if err != nil {
		return StdioCommand{}, false, fmt.Errorf("parse persisted engram MCP configuration %q: %w", path, err)
	}
	server := document
	if _, direct := document["command"]; !direct {
		servers, _ := document["mcpServers"].(map[string]any)
		entry, ok := servers[engramServerName].(map[string]any)
		if !ok {
			return StdioCommand{}, false, nil
		}
		server = entry
	}
	command, err := stdioCommandFromServer(server)
	if err != nil {
		return StdioCommand{}, false, fmt.Errorf("parse persisted engram MCP configuration %q: %w", path, err)
	}
	command.Source = path
	return command, true, nil
}

// stdioCommandFromServer reads command, args and timeout of a server entry.
func stdioCommandFromServer(server map[string]any) (StdioCommand, error) {
	var command StdioCommand
	_, hasArgs := server["args"]
	switch value := server["command"].(type) {
	case nil:
		if _, present := server["command"]; !present {
			return command, errors.New("command is required")
		}
		return command, errors.New("command must be a non-empty string or string array")
	case string:
		if strings.TrimSpace(value) == "" {
			return command, errors.New("command must be a non-empty string")
		}
		command.Command = value
		if hasArgs {
			args, ok := stringSlice(server["args"])
			if !ok {
				return command, errors.New("args: must be a string array")
			}
			command.Args = args
		}
	case []any:
		parts, ok := stringSlice(value)
		if !ok || len(parts) == 0 {
			return command, errors.New("command must be a non-empty string or string array")
		}
		if hasArgs {
			return command, errors.New("command array must not also define args")
		}
		command.Command, command.Args = parts[0], parts[1:]
	default:
		return command, errors.New("command must be a non-empty string or string array")
	}
	command.Timeout = serverTimeout(server["timeout"])
	return command, nil
}

func stringSlice(value any) ([]string, bool) {
	items, ok := value.([]any)
	if !ok {
		return nil, false
	}
	out := make([]string, 0, len(items))
	for _, item := range items {
		text, ok := item.(string)
		if !ok {
			return nil, false
		}
		out = append(out, text)
	}
	return out, true
}

// serverTimeout reads a timeout given as seconds or as a Go duration string.
// A value that is not usable counts as no timeout.
func serverTimeout(value any) time.Duration {
	var seconds float64
	switch v := value.(type) {
	case string:
		duration, err := time.ParseDuration(strings.TrimSpace(v))
		if err != nil || duration <= 0 {
			return 0
		}
		return duration
	case json.Number:
		parsed, err := v.Float64()
		if err != nil {
			return 0
		}
		seconds = parsed
	case float64:
		seconds = v
	case int:
		seconds = float64(v)
	case int64:
		seconds = float64(v)
	default:
		return 0
	}
	if math.IsNaN(seconds) || seconds <= 0 || seconds > float64(math.MaxInt64/int64(time.Second)) {
		return 0
	}
	return time.Duration(seconds * float64(time.Second))
}
