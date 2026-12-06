package main

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/app"
)

const contractProcessEnv = "LSH_MAIN_CONTRACT_PROCESS"

// TestContractMainProcess is the child half of contractMain: it runs main with
// the arguments that follow "--" and exits 0 when main returns.
func TestContractMainProcess(t *testing.T) {
	if os.Getenv(contractProcessEnv) != "1" {
		return
	}
	for index, argument := range os.Args {
		if argument == "--" {
			os.Args = append([]string{"lsh"}, os.Args[index+1:]...)
			main()
			os.Exit(0)
		}
	}
	os.Exit(97)
}

// contractMain runs main in a child process with a throwaway home directory.
func contractMain(t *testing.T, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	home := t.TempDir()
	command := exec.Command(os.Args[0], append([]string{"-test.run=^TestContractMainProcess$", "--"}, args...)...)
	command.Dir = t.TempDir()
	command.Env = []string{contractProcessEnv + "=1", "HOME=" + home, "USERPROFILE=" + home, "TMPDIR=" + t.TempDir(), "PATH=" + t.TempDir()}
	var out, errOut bytes.Buffer
	command.Stdout, command.Stderr = &out, &errOut
	if err := command.Run(); err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			t.Fatalf("run main: %v", err)
		}
		code = exit.ExitCode()
	}
	return code, out.String(), errOut.String()
}

func TestContractDefaultVersionVariable(t *testing.T) {
	if version != app.DefaultVersion {
		t.Fatalf("version = %q, want the default %q", version, app.DefaultVersion)
	}
}

func TestContractMainReportsTheBuildVersion(t *testing.T) {
	for _, argument := range []string{"version", "--version", "-v"} {
		code, stdout, stderr := contractMain(t, argument)
		if code != 0 || stdout != "lsh 1.0.2\n" || stderr != "" {
			t.Errorf("lsh %s = exit %d, %q, %q", argument, code, stdout, stderr)
		}
	}
	code, stdout, _ := contractMain(t, "help")
	if code != 0 || !strings.HasPrefix(stdout, "lsh — leash: a managed Claude Code setup (1.0.2)\n") {
		t.Fatalf("lsh help = exit %d, %.80q", code, stdout)
	}
}

func TestContractMainPrintsAnErrorAndExitsOne(t *testing.T) {
	for _, tc := range []struct {
		args   []string
		stderr string
	}{
		{[]string{"skill-registry"}, "Error: usage: lsh skill-registry <refresh|list> [flags]\n"},
		{[]string{"orchestrator", "nope"}, "Error: usage: lsh orchestrator mode <full-delegation|status> [--json]\n"},
		{[]string{"upgrade", "--help"}, "Error: unsupported upgrade argument: \"--help\"\n"},
		// Standard input of the child is not a terminal.
		{nil, "Error: lsh requires both stdin and stdout to be terminals (TTYs); use --version, lsh update, or --help for non-interactive use\n"},
	} {
		code, stdout, stderr := contractMain(t, tc.args...)
		if code != 1 || stdout != "" || stderr != tc.stderr {
			t.Errorf("lsh %q = exit %d, %q, %q; want exit 1 and %q", tc.args, code, stdout, stderr, tc.stderr)
		}
	}
}

func TestContractMainKeepsACommandsOwnExitCode(t *testing.T) {
	// The floor guard reports a usage failure itself and asks for exit code 2;
	// main adds no "Error:" line of its own.
	code, stdout, stderr := contractMain(t, "guard", "floor", "--bogus")
	if code != 2 || stdout != "" || strings.Contains(stderr, "Error:") || strings.Count(stderr, "\n") != 1 || !strings.HasPrefix(stderr, "lsh guard floor: ") {
		t.Fatalf("lsh guard floor --bogus = exit %d, %q, %q", code, stdout, stderr)
	}
}
