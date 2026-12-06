package reviewerprovider

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"

	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

// claudeSystemPrompt replaces the client's default system prompt so the
// reviewer follows the invocation prompt and nothing else.
const claudeSystemPrompt = "You are an isolated code reviewer. Your only instructions are the ones in the user message."

// ClaudeAdapter runs the claude binary as a one-shot process with no tools,
// no settings and no saved session. The prompt goes in on standard input and
// standard output comes back untouched.
type ClaudeAdapter struct {
	// LookPath resolves the binary; nil means exec.LookPath.
	LookPath func(string) (string, error)
	// Model and Effort are passed to the client only when valid.
	Model  model.ClaudeModelAlias
	Effort model.ClaudeEffort

	// commandContext builds the process; nil means exec.CommandContext.
	commandContext func(context.Context, string, ...string) *exec.Cmd
}

// NewClaudeAdapter returns an adapter that finds claude on PATH.
func NewClaudeAdapter() *ClaudeAdapter {
	return &ClaudeAdapter{LookPath: exec.LookPath, commandContext: exec.CommandContext}
}

// Review runs one reviewer process in an empty scratch directory and returns
// its standard output, or a transport error and no bytes.
func (adapter *ClaudeAdapter) Review(ctx context.Context, invocation Invocation) ([]byte, error) {
	lookPath := adapter.LookPath
	if lookPath == nil {
		lookPath = exec.LookPath
	}
	binary, err := lookPath("claude")
	if err != nil {
		return nil, fmt.Errorf("claude reviewer transport unavailable: %w", err)
	}

	scratch, err := os.MkdirTemp("", "lsh-claude-reviewer-*")
	if err != nil {
		return nil, fmt.Errorf("claude reviewer transport unavailable: create scratch directory: %w", err)
	}
	defer os.RemoveAll(scratch)

	newCommand := adapter.commandContext
	if newCommand == nil {
		newCommand = exec.CommandContext
	}
	var stdout, stderr bytes.Buffer
	command := newCommand(ctx, binary, adapter.arguments()...)
	command.Dir = scratch
	command.Stdin = bytes.NewReader(invocation.Prompt())
	command.Stdout = &stdout
	command.Stderr = &stderr
	if err := command.Run(); err != nil {
		return nil, fmt.Errorf("claude reviewer transport failed: %w: %s", err, transportFailureDetail(stderr.Bytes(), stdout.Bytes()))
	}
	return stdout.Bytes(), nil
}

// arguments returns the client flags: print mode, plain text, no tools, no
// permission prompts, no saved session, no settings, a fixed system prompt,
// and the configured model and effort when they are valid.
func (adapter *ClaudeAdapter) arguments() []string {
	arguments := []string{
		"--print",
		"--output-format", "text",
		"--tools", "",
		"--permission-mode", "dontAsk",
		"--no-session-persistence",
		"--setting-sources", "",
		"--system-prompt", claudeSystemPrompt,
	}
	if !adapter.Model.Valid() {
		return arguments
	}
	arguments = append(arguments, "--model", adapter.Model.String())
	if adapter.Effort != model.ClaudeEffortDefault && model.ClaudeEffortAllowedForModel(adapter.Model, adapter.Effort) {
		arguments = append(arguments, "--effort", string(adapter.Effort))
	}
	return arguments
}
