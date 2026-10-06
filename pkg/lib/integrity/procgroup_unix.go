//go:build !windows

package integrity

import (
	"os/exec"
	"syscall"
)

// killTree makes cmd start its own process group and kill the whole group when
// the context ends, so a mutation tool's children cannot outlive the cap.
func killTree(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
}
