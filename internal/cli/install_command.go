package cli

import (
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/gentleman-programming/gentle-ai/v5/internal/system"
)

// executeCommand runs an external command. With streaming on, its output goes
// to the process's stdout and stderr; otherwise it is captured and attached
// to a failure.
func executeCommand(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	system.EnsureCommandDir(cmd)
	if streamCommandOutput {
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		return cmd.Run()
	}
	output, err := cmd.CombinedOutput()
	if err == nil {
		return nil
	}
	if trimmed := strings.TrimSpace(string(output)); trimmed != "" {
		return fmt.Errorf("%w\noutput:\n%s", err, trimmed)
	}
	return err
}

// SetCommandOutputStreaming turns streaming of command output on or off and
// returns a function that restores the previous setting.
func SetCommandOutputStreaming(enabled bool) func() {
	previous := streamCommandOutput
	streamCommandOutput = enabled
	return func() { streamCommandOutput = previous }
}

// defaultGoEnv runs `go env <keys>` and maps each key to its trimmed line.
func defaultGoEnv(keys ...string) (map[string]string, error) {
	cmd := exec.Command("go", append([]string{"env"}, keys...)...)
	system.EnsureCommandDir(cmd)
	output, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	lines := strings.Split(string(output), "\n")
	values := make(map[string]string, len(keys))
	for i, key := range keys {
		if i < len(lines) {
			values[key] = strings.TrimSpace(lines[i])
		} else {
			values[key] = ""
		}
	}
	return values, nil
}
