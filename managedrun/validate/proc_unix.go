//go:build !windows

package validate

import (
	"os"
	"os/exec"
	"syscall"
)

// openNoBlock opens a file for reading without waiting for a writer (a
// FIFO put in place after the type check).
func openNoBlock(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
}

// prepareTree makes the command the leader of a new process group and, on
// cancel, kills the whole group so grandchildren do not outlive a timeout.
func prepareTree(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
}

// prepareCheck is prepareTree for a check. Here the two are the same: the
// process group exists from the start, there is nothing to wait for.
func prepareCheck(cmd *exec.Cmd) { prepareTree(cmd) }

// afterStart has nothing to do here: the process group was set before the
// start.
func afterStart(*exec.Cmd) error { return nil }

// killTree ends whatever is left of the check's process group after the
// check itself exited (servers or watchers it started in the background).
func killTree(cmd *exec.Cmd) {
	if cmd.Process != nil {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
}
