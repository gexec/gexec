//go:build !windows

package sandbox

import (
	"os/exec"
	"syscall"
)

// isolate gives cmd a process group of its own, so that the children it
// spawns can be signalled together with it.
func isolate(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

// terminate asks the process group of cmd to exit.
func terminate(cmd *exec.Cmd) {
	_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM)
}

// kill ends the process group of cmd, it cannot be ignored.
func kill(cmd *exec.Cmd) {
	_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
}
