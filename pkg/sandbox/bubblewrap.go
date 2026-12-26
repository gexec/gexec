package sandbox

import (
	"context"
	"fmt"
	"os"
	"os/exec"

	"github.com/gexec/gexec/pkg/config"
)

// bubblewrapRoBinds lists host paths bind-mounted read-only into the
// sandbox so the invoked tool (and its shared libraries, DNS resolution,
// TLS trust store) can actually run. Any path that doesn't exist on this
// system is skipped rather than failing the sandbox construction, since
// distros lay these out differently (e.g. /lib64 only exists on some).
var bubblewrapRoBinds = []string{
	"/usr",
	"/bin",
	"/lib",
	"/lib64",
	"/etc",
}

// bubblewrapPath is the sane, explicit PATH set inside the sandbox — bwrap
// is run with --clearenv, so nothing is inherited implicitly.
const bubblewrapPath = "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"

// bubblewrap implements Sandbox by wrapping the tool invocation with bwrap,
// giving it read-write access only to its own workspace and a minimal
// read-only view of the host filesystem needed to run the tool itself.
// Isolation: unshared PID/IPC/UTS namespaces, a private tmpfs, and (unless
// configured otherwise) a shared network namespace — ansible needs to reach
// managed hosts over SSH and terraform needs provider APIs, so full network
// isolation isn't the default here; filesystem/process isolation is the
// goal.
type bubblewrap struct {
	binary  string // resolved path to the bwrap binary
	network bool
}

func newBubblewrap(cfg config.Sandbox) (*bubblewrap, error) {
	binary := cfg.Bubblewrap.Binary

	if binary == "" {
		binary = "bwrap"
	}

	resolved, err := exec.LookPath(binary)

	if err != nil {
		return nil, fmt.Errorf("bubblewrap sandbox selected but %q was not found on PATH: %w", binary, err)
	}

	return &bubblewrap{binary: resolved, network: cfg.Bubblewrap.Network}, nil
}

// Run wraps spec.Command in a bwrap-constructed namespace and executes it.
// Cancelling ctx kills the bwrap process itself — bwrap dies together with
// whatever it's sandboxing by design (it sits in the same process group
// and waits on its child), so terminating it tears down the sandboxed
// command too. The same process-group-aware SIGTERM-then-SIGKILL handling
// and line streaming as the host backend apply, since bwrap itself is just
// another child process from this process's point of view.
func (b *bubblewrap) Run(ctx context.Context, spec Spec, output func(line string)) error {
	args := b.buildArgs(spec)

	cmd := exec.Command(b.binary, args...)
	cmd.Dir = spec.WorkDir

	return runCommand(ctx, cmd, output)
}

func (b *bubblewrap) buildArgs(spec Spec) []string {
	args := make([]string, 0, 64)

	for _, path := range bubblewrapRoBinds {
		if _, err := os.Stat(path); err != nil {
			continue
		}

		args = append(args, "--ro-bind", path, path)
	}

	args = append(args,
		"--bind", spec.workspace(), spec.workspace(),
		"--chdir", spec.WorkDir,
		"--proc", "/proc",
		"--dev", "/dev",
		"--tmpfs", "/tmp",
		"--unshare-pid",
		"--unshare-ipc",
		"--unshare-uts",
		"--die-with-parent",
	)

	if !b.network {
		args = append(args, "--unshare-net")
	}

	args = append(args,
		"--clearenv",
		"--setenv", "PATH", bubblewrapPath,
		"--setenv", "HOME", spec.WorkDir,
	)

	for key, val := range spec.Env {
		args = append(args, "--setenv", key, val)
	}

	args = append(args, "--")
	args = append(args, spec.Command)
	args = append(args, spec.Args...)

	return args
}
