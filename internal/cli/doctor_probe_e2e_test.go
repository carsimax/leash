package cli

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

const (
	doctorHangHelperEnv = "GENTLE_DOCTOR_HANG_HELPER"
	doctorHangPIDEnv    = "GENTLE_DOCTOR_PID_FILE"
)

// A copy of this test binary started with doctorHangHelperEnv=1 stands in for
// a tool whose version probe never returns. This has to be an init function:
// it runs before TestMain and flag parsing, so `<copy> version` hangs at once
// instead of running the test suite.
func init() {
	if os.Getenv(doctorHangHelperEnv) != "1" {
		return
	}
	if pidFile := os.Getenv(doctorHangPIDEnv); pidFile != "" {
		_ = os.WriteFile(pidFile, []byte(strconv.Itoa(os.Getpid())), 0o600)
	}
	time.Sleep(time.Minute)
	os.Exit(0)
}

// assertDoctorProbeDescendantGone waits up to about 3 s for pid to disappear
// or become a zombie. A killed process passes through an exiting state before
// it is a zombie, so a single look can race the kernel; a probe that never
// killed its group leaves the helper sleeping for a minute and still fails.
func assertDoctorProbeDescendantGone(t *testing.T, pid int) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for {
		var stdout bytes.Buffer
		cmd := exec.Command("/bin/ps", "-o", "stat=", "-p", strconv.Itoa(pid))
		cmd.Stdout = &stdout
		err := cmd.Run()
		if err != nil {
			var exitErr *exec.ExitError
			if errors.As(err, &exitErr) && exitErr.ExitCode() == 1 {
				return
			}
			t.Fatalf("cannot inspect descendant %d: %v", pid, err)
		}
		status := strings.TrimSpace(stdout.String())
		if strings.HasPrefix(status, "Z") {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("probe descendant %d is still running: %s", pid, status)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestRunDoctorToolExecution(t *testing.T) {
	if testing.Short() {
		t.Skip("runs executable launchers")
	}

	rows := []struct {
		name, tool, arg                             string
		broken, hangs, launcher, powershell, cancel bool
	}{
		{name: "missing launcher target", tool: "engram", arg: "version", broken: true},
		{name: "valid launcher", tool: "engram", arg: "version"},
		{name: "valid engram version subcommand", tool: "engram", arg: "version"},
		{name: "valid installed agent", tool: "claude", arg: "--version"},
		{name: "hanging executable", tool: "engram", hangs: true},
		{name: "hanging launcher child", tool: "engram", hangs: true, launcher: true},
		{name: "canceled launcher child", tool: "engram", hangs: true, launcher: true, cancel: true},
		{name: "valid PowerShell launcher", tool: "engram", arg: "version", powershell: true},
		{name: "hanging PowerShell child", tool: "engram", hangs: true, launcher: true, powershell: true},
	}

	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			if row.powershell && runtime.GOOS != "windows" {
				t.Skip("Windows PowerShell shim")
			}

			home := t.TempDir()
			bin := filepath.Join(t.TempDir(), "bin with spaces & symbols")
			if err := os.Mkdir(bin, 0o755); err != nil {
				t.Fatal(err)
			}
			toolPath := filepath.Join(bin, row.tool)
			pidFile := filepath.Join(t.TempDir(), "child.pid")

			writeExecutable := func(path string, contents []byte) {
				t.Helper()
				if err := os.WriteFile(path, contents, 0o755); err != nil {
					t.Fatal(err)
				}
			}

			if row.powershell {
				// Only reachable on Windows; kept for parity with the shim rows.
				writeExecutable(filepath.Join(bin, row.tool+".ps1"), []byte("if ($args.Count -ne 1 -or $args[0] -ne '--version') { exit 2 }; exit 0\n"))
				t.Setenv("PATH", bin+string(os.PathListSeparator)+filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0"))
			}

			switch {
			case row.hangs:
				self, err := os.Executable()
				if err != nil {
					t.Fatal(err)
				}
				image, err := os.ReadFile(self)
				if err != nil {
					t.Fatal(err)
				}
				t.Setenv(doctorHangHelperEnv, "1")
				t.Setenv(doctorHangPIDEnv, pidFile)
				if row.launcher {
					child := filepath.Join(bin, "hanging-child")
					writeExecutable(child, image)
					writeExecutable(toolPath, []byte("#!/bin/sh\n\""+filepath.ToSlash(child)+"\" \"$@\"\n"))
				} else {
					writeExecutable(toolPath, image)
				}
				t.Cleanup(func() {
					data, err := os.ReadFile(pidFile)
					if err != nil {
						return
					}
					pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
					if err != nil || pid <= 0 {
						return
					}
					if process, err := os.FindProcess(pid); err == nil {
						_ = process.Kill()
					}
				})
			case row.broken:
				target := filepath.ToSlash(filepath.Join(bin, "missing-target"))
				writeExecutable(toolPath, []byte("#!/bin/sh\nexec \""+target+"\" \"$@\"\n"))
			default:
				writeExecutable(toolPath, []byte("#!/bin/sh\n[ \"$#\" = 1 ] && [ \"$1\" = \""+row.arg+"\" ]\n"))
			}

			const claudeState = `{"installed_agents":["claude-code"]}`
			statePath := filepath.Join(home, ".lsh", "state.json")
			if row.tool == "claude" {
				if err := os.Mkdir(filepath.Join(home, ".lsh"), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(statePath, []byte(claudeState), 0o644); err != nil {
					t.Fatal(err)
				}
			}

			before, err := os.ReadDir(home)
			if err != nil {
				t.Fatal(err)
			}

			if !row.powershell {
				t.Setenv("PATH", bin)
			}
			t.Setenv(engramHealthEnvVar, "http://doctor-test.invalid")

			savedHome, savedGet, savedBytes := osUserHomeDirDoctor, httpGetFn, availableBytesFn
			osUserHomeDirDoctor = func() (string, error) { return home, nil }
			httpGetFn = func(string, time.Duration) (int, error) { return 200, nil }
			availableBytesFn = func(string) (int64, error) { return diskWarnThreshold + 1, nil }
			t.Cleanup(func() {
				osUserHomeDirDoctor, httpGetFn, availableBytesFn = savedHome, savedGet, savedBytes
			})

			ctx := context.Background()
			if row.cancel {
				var cancel context.CancelFunc
				ctx, cancel = context.WithTimeout(ctx, time.Second)
				defer cancel()
			}
			var out bytes.Buffer
			started := time.Now()
			if err := RunDoctor(ctx, &out); err != nil {
				t.Fatalf("RunDoctor: %v\n%s", err, out.String())
			}
			elapsed := time.Since(started)
			output := out.String()

			var line string
			for _, candidate := range strings.Split(output, "\n") {
				if strings.Contains(candidate, "tool:"+row.tool+" ") {
					line = candidate
					break
				}
			}
			if line == "" {
				t.Fatalf("missing tool check: %s", output)
			}

			if row.broken || row.hangs {
				if strings.Contains(line, "[ok]") || !strings.Contains(line, "[!!]") || !strings.Contains(line, "version probe failed") {
					t.Fatalf("broken tool not reported as a failed probe: %q", line)
				}
				if !strings.Contains(output, "Repair or reinstall "+row.tool) {
					t.Fatalf("no repair remedy for %s:\n%s", row.tool, output)
				}
			} else if !strings.Contains(line, "[ok]") {
				t.Fatalf("valid tool not reported ok: %q", line)
			}

			if row.hangs && !row.cancel {
				if elapsed > doctorToolProbeTimeout+3*time.Second || !strings.Contains(line, "did not complete within 5s") {
					t.Fatalf("unbounded or unexplained timeout: elapsed %s, line %q", elapsed, line)
				}
			}
			if row.cancel {
				if elapsed > 3*time.Second || !strings.Contains(line, "context deadline exceeded") {
					t.Fatalf("parent cancellation not honored: elapsed %s, line %q", elapsed, line)
				}
			}

			if row.hangs {
				data, err := os.ReadFile(pidFile)
				switch {
				case row.cancel && errors.Is(err, os.ErrNotExist):
					// Under load the 1s parent deadline can cancel the probe before the
					// launcher child starts; then no descendant exists to outlive it.
					t.Logf("launcher child never started before cancellation; no descendant to check")
				case err != nil:
					t.Fatalf("read pid file: %v", err)
				default:
					pid, err := strconv.Atoi(string(data))
					if err != nil {
						t.Fatalf("parse pid file %q: %v", data, err)
					}
					assertDoctorProbeDescendantGone(t, pid)
				}
			}

			after, err := os.ReadDir(home)
			if err != nil || len(after) != len(before) {
				t.Fatalf("doctor mutated isolated home: err=%v before=%d after=%d", err, len(before), len(after))
			}
			if row.tool == "claude" {
				if got := string(readBytes(t, statePath)); got != claudeState {
					t.Fatalf("state.json = %q, want %q", got, claudeState)
				}
			}
		})
	}
}
