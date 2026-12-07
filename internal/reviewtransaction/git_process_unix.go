package reviewtransaction

import (
	"os/exec"
	"syscall"
)

// startGitProcessTree starts command as the leader of a fresh process group
// and returns a release function that sends SIGKILL to that whole group.
//
// Any SysProcAttr the caller set is replaced: the group is the containment
// boundary, so nothing else may decide how the child is attached. Release may
// be called repeatedly; once the group is gone it reports ESRCH, which callers
// ignore.
func startGitProcessTree(command *exec.Cmd) (func() error, error) {
	command.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := command.Start(); err != nil {
		return nil, err
	}
	release := func() error {
		return syscall.Kill(-command.Process.Pid, syscall.SIGKILL)
	}
	return release, nil
}
