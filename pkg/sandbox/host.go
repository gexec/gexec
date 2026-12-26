package sandbox

import (
	"bufio"
	"context"
	"io"
	"os"
	"os/exec"
	"syscall"
	"time"
)

// host implements Sandbox by running the tool invocation directly as a
// child process of the runner itself — no isolation at all. This is the
// baseline backend; bubblewrap/container/kubernetes backends add real
// isolation on top of the same Spec/Sandbox contract.
type host struct{}

func newHost() *host {
	return &host{}
}

// Run executes spec.Command as a direct child process. Output is streamed
// line-by-line as it's produced. Cancelling ctx sends SIGTERM to the whole
// process group (the tool itself may spawn children — ansible/terraform
// commonly do), then SIGKILL after a short grace period if it hasn't
// exited, so a hung or ignoring child doesn't outlive cancellation.
func (h *host) Run(ctx context.Context, spec Spec, output func(line string)) error {
	cmd := exec.Command(spec.Command, spec.Args...)
	cmd.Dir = spec.WorkDir
	cmd.Env = mergeEnv(os.Environ(), spec.Env)

	return runCommand(ctx, cmd, output)
}

// runCommand starts cmd with its own process group, streams its combined
// stdout/stderr line-by-line as it's produced, and kills the whole group
// (SIGTERM then, after a grace period, SIGKILL) if ctx is cancelled before
// it exits on its own. Shared by every Sandbox backend that ultimately
// shells out to a local child process (host directly, bubblewrap via the
// bwrap wrapper process — killing bwrap tears down whatever it's
// sandboxing, since it waits on its own child and shares this process
// group).
func runCommand(ctx context.Context, cmd *exec.Cmd, output func(line string)) error {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}

	stdout, err := cmd.StdoutPipe()

	if err != nil {
		return err
	}

	cmd.Stderr = cmd.Stdout

	if err := cmd.Start(); err != nil {
		return err
	}

	done := make(chan struct{})
	defer close(done)

	go watchCancellation(ctx, cmd, done)

	streamLines(stdout, output)

	return cmd.Wait()
}

// watchCancellation kills the process group if ctx is cancelled before the
// command finishes on its own (signalled by done being closed).
func watchCancellation(ctx context.Context, cmd *exec.Cmd, done <-chan struct{}) {
	select {
	case <-done:
		return
	case <-ctx.Done():
	}

	pgid := cmd.Process.Pid

	_ = syscall.Kill(-pgid, syscall.SIGTERM)

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		_ = syscall.Kill(-pgid, syscall.SIGKILL)
	}
}

func streamLines(r io.Reader, output func(line string)) {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	for scanner.Scan() {
		output(scanner.Text() + "\n")
	}
}

func mergeEnv(base []string, overlay map[string]string) []string {
	if len(overlay) == 0 {
		return base
	}

	env := make([]string, 0, len(base)+len(overlay))
	env = append(env, base...)

	for key, val := range overlay {
		env = append(env, key+"="+val)
	}

	return env
}
