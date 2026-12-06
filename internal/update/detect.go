package update

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

// Seams for the outside world; tests replace them.
var (
	execCommand = exec.Command
	lookPath    = exec.LookPath
	userHomeDir = os.UserHomeDir
	osStat      = os.Stat
)

const detectTimeout = 10 * time.Second

var versionNumber = regexp.MustCompile(`\d+\.\d+(?:\.\d+)?`)

// detectInstalledVersion returns the installed version of tool, "dev" for a
// development build, or "" when the tool is missing or does not say.
func detectInstalledVersion(ctx context.Context, tool ToolInfo, currentBuildVersion string) string {
	if tool.DetectCmd == nil {
		return currentBuildVersion
	}
	if len(tool.DetectCmd) == 0 {
		return ""
	}
	binary := locateBinary(tool)
	if binary == "" {
		return ""
	}
	output, ok := runForStdout(ctx, binary, tool.DetectCmd[1:])
	if !ok {
		return ""
	}
	return parseVersionFromOutput(output)
}

// locateBinary returns what to execute for tool: its command name when PATH
// has it, else the first fallback path that exists, else "".
func locateBinary(tool ToolInfo) string {
	name := tool.DetectCmd[0]
	if _, err := lookPath(name); err == nil {
		return name
	}
	if tool.FallbackPaths == nil {
		return ""
	}
	home, _ := userHomeDir()
	for _, candidate := range tool.FallbackPaths(home) {
		if _, err := osStat(candidate); err == nil {
			return candidate
		}
	}
	return ""
}

// runForStdout runs the command under the detect timeout and returns its
// standard output. It reports false when the command could not start, exited
// non-zero, or was killed because the context ended.
func runForStdout(ctx context.Context, name string, args []string) (string, bool) {
	ctx, cancel := context.WithTimeout(ctx, detectTimeout)
	defer cancel()
	if ctx.Err() != nil {
		return "", false
	}

	var stdout bytes.Buffer
	cmd := execCommand(name, args...)
	cmd.Stdout = &stdout
	if err := cmd.Start(); err != nil {
		return "", false
	}
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()

	select {
	case err := <-exited:
		return stdout.String(), err == nil
	case <-ctx.Done():
		_ = cmd.Process.Kill()
		<-exited
		return "", false
	}
}

// parseVersionFromOutput reads a version command's output: "dev" when the
// word dev stands alone, else the first N.N or N.N.N number, else "".
func parseVersionFromOutput(output string) string {
	for _, word := range strings.Fields(output) {
		if strings.EqualFold(word, "dev") {
			return "dev"
		}
	}
	return versionNumber.FindString(output)
}
