package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/gentleman-programming/gentle-ai/v5/internal/doctor"
)

const (
	// doctorToolProbeTimeout bounds one version probe.
	doctorToolProbeTimeout = 5 * time.Second
	// doctorProbePipeGrace is how long a probe waits for pipes descendants
	// hold open after the process ended.
	doctorProbePipeGrace = 100 * time.Millisecond
)

// doctorToolProbeFn runs the version probe of a resolved tool.
var doctorToolProbeFn = probeDoctorTool

// checkOneToolContext checks that tool resolves on PATH, has one copy there
// and answers its version probe.
func checkOneToolContext(ctx context.Context, tool string, pathDirs []string) CheckResult {
	result := evaluateDoctorTool(ctx, tool, pathDirs)
	result.Name = doctor.ToolCheckID(tool)
	return result
}

func evaluateDoctorTool(ctx context.Context, tool string, pathDirs []string) CheckResult {
	resolved, err := lookPathFn(tool)
	clause := ""
	if tool == "lsh" {
		if err == nil {
			clause = doctorInvokedLshClause(resolved)
		} else {
			clause = doctorInvokedLshClause("")
		}
	}
	if err != nil {
		return CheckResult{
			Status: CheckStatusFail,
			Detail: tool + " not found in PATH" + clause,
			Remedy: doctor.NewRemedy(doctor.RemedyInstallTool, fmt.Sprintf("Install %s or add its directory to PATH", tool)),
		}
	}
	if copies := doctorToolCopies(tool, pathDirs); len(copies) > 1 {
		return CheckResult{
			Status: CheckStatusWarn,
			Detail: fmt.Sprintf("%s resolved to %s but %d copies found in PATH: %s%s", tool, resolved, len(copies), strings.Join(copies, ", "), clause),
			Remedy: doctor.NewRemedy(doctor.RemedyRemoveDuplicates, fmt.Sprintf("Remove duplicate binaries; keep only one copy of %s in PATH", tool)),
		}
	}
	if err := doctorToolProbeFn(ctx, tool, resolved); err != nil {
		return CheckResult{
			Status: CheckStatusWarn,
			Detail: fmt.Sprintf("%s found at %s%s; version probe failed: %v", tool, resolved, clause, err),
			Remedy: doctor.NewRemedy(doctor.RemedyInstallTool, fmt.Sprintf("Repair or reinstall %s at %s, then run 'lsh doctor' again", tool, resolved)),
		}
	}
	return CheckResult{Status: CheckStatusPass, Detail: fmt.Sprintf("%s found at %s%s", tool, resolved, clause)}
}

// doctorInvokedLshClause names the running executable and its version, and
// says when it is not the PATH-resolved copy. An empty pathResolved skips
// the comparison; an unknown executable gives no clause.
func doctorInvokedLshClause(pathResolved string) string {
	executable, err := osExecutableDoctor()
	if err != nil {
		return ""
	}
	version, _ := reviewLshVersionAndCommit()
	clause := fmt.Sprintf("; invoked executable: %s (version %s)", executable, version)
	if pathResolved != "" && !sameDoctorFile(pathResolved, executable) {
		clause += " -- this differs from the PATH-resolved copy above; the PATH copy's health does not describe the build actually running"
	}
	return clause
}

// doctorToolCopies lists, in PATH order, every <dir>/<tool> that is an
// executable regular file, each underlying file once.
func doctorToolCopies(tool string, pathDirs []string) []string {
	var copies []string
	var seen []os.FileInfo
	for _, dir := range pathDirs {
		candidate := filepath.Join(dir, tool)
		info, err := os.Stat(candidate)
		if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0o111 == 0 {
			continue
		}
		if sameAsAny(info, seen) {
			continue
		}
		seen = append(seen, info)
		copies = append(copies, candidate)
	}
	return copies
}

func sameAsAny(info os.FileInfo, seen []os.FileInfo) bool {
	for _, other := range seen {
		if os.SameFile(info, other) {
			return true
		}
	}
	return false
}

// probeDoctorTool runs `<path> --version` (`<path> version` for engram)
// with no stdio, bounded by doctorToolProbeTimeout. The probe's whole
// process group is killed when it ends.
func probeDoctorTool(parent context.Context, tool, path string) error {
	if err := parent.Err(); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(parent, doctorToolProbeTimeout)
	defer cancel()

	arg := "--version"
	if tool == "engram" {
		arg = "version"
	}
	cmd := exec.CommandContext(ctx, path, arg)
	startInOwnProcessGroup(cmd)
	cmd.Cancel = func() error { return killProcessGroup(cmd.Process.Pid) }
	cmd.WaitDelay = doctorProbePipeGrace

	runErr := cmd.Run()
	if cmd.Process != nil {
		_ = killProcessGroup(cmd.Process.Pid)
	}
	if runErr == nil {
		return nil
	}
	if err := parent.Err(); err != nil {
		return err
	}
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return fmt.Errorf("did not complete within %s: %w", doctorToolProbeTimeout, ctx.Err())
	}
	return runErr
}
