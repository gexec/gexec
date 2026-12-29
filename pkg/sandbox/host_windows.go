//go:build windows

package sandbox

import (
	"os/exec"
	"strconv"
	"syscall"
)

// isolate gives cmd a process group of its own, so that it does not share
// the console signals of the runner.
func isolate(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP,
	}
}

// terminate ends cmd and the children it spawned. Windows has no signal that
// asks a process to exit, so this is already the forced end.
func terminate(cmd *exec.Cmd) {
	kill(cmd)
}

// kill ends cmd and the children it spawned. The process tree is ended by
// taskkill, since ending the process alone would leave its children running.
func kill(cmd *exec.Cmd) {
	tree := exec.Command(
		"taskkill",
		"/T",
		"/F",
		"/PID",
		strconv.Itoa(cmd.Process.Pid),
	)

	if err := tree.Run(); err != nil {
		_ = cmd.Process.Kill()
	}
}
