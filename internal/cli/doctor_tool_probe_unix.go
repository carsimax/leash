package cli

import (
	"errors"
	"os/exec"
	"syscall"
)

// startInOwnProcessGroup makes cmd the leader of a new process group, so
// the probe and everything it starts can be killed together.
func startInOwnProcessGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

// killProcessGroup kills every process of the group led by pid. A group
// that is already gone is not an error.
func killProcessGroup(pid int) error {
	if err := syscall.Kill(-pid, syscall.SIGKILL); err != nil && !errors.Is(err, syscall.ESRCH) {
		return err
	}
	return nil
}
