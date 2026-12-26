package sandbox

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/gexec/gexec/pkg/config"
)

// container implements Sandbox by running the tool invocation inside a
// Docker or Podman container — both expose CLI-compatible flags for what's
// needed here, so one backend covers both, parameterized by which binary to
// invoke.
type container struct {
	binary  string // resolved path to "docker" or "podman"
	images  config.SandboxImages
	network string // "" (default bridge) or "none"
}

func newContainer(cfg config.Sandbox) (*container, error) {
	runtime := cfg.Container.Runtime

	if runtime == "" {
		runtime = "docker"
	}

	resolved, err := exec.LookPath(runtime)

	if err != nil {
		return nil, fmt.Errorf("container sandbox selected but %q was not found on PATH: %w", runtime, err)
	}

	if !cfg.Images.Any() {
		return nil, fmt.Errorf("container sandbox selected but no image is configured — set sandbox.images.default (a kitchen-sink fallback) or at least one of the per-executor images")
	}

	network := ""

	if !cfg.Container.Network {
		network = "none"
	}

	return &container{binary: resolved, images: cfg.Images, network: network}, nil
}

// Run starts spec.Command inside a container built from the image configured
// for spec.Executor, with
// spec.WorkDir bind-mounted at the same path and used as the working
// directory, and spec.Env passed through as container environment
// variables.
//
// Cancellation is the subtle part of this backend: `docker run`/`podman
// run` (without -d) is just a CLI process that attaches to and streams a
// container's lifecycle — sending SIGTERM/SIGKILL to that CLI process does
// NOT reliably stop the container itself, since the daemon keeps it running
// independently of its CLI client. Instead, this captures the container ID
// via --cidfile as soon as the container is created, and on ctx
// cancellation issues an explicit `docker stop`/`podman stop` against that
// ID — delegating graceful shutdown (SIGTERM, then SIGKILL after a timeout)
// to the container runtime itself rather than reimplementing it. Only if
// the container ID never shows up in time (e.g. the image is still being
// pulled) does this fall back to killing the CLI process directly, as a
// last resort to avoid hanging forever — that fallback may leave the
// container running, which is logged as a warning. Do not "simplify" this
// back to a plain process kill; it will silently stop working whenever a
// job sandbox is actually running at cancellation time.
func (c *container) Run(ctx context.Context, spec Spec, output func(line string)) error {
	cidPath, err := cidfilePath(spec.workspace())

	if err != nil {
		return err
	}

	defer func() { _ = os.Remove(cidPath) }()

	args, err := c.buildArgs(cidPath, spec)

	if err != nil {
		return err
	}

	cmd := exec.Command(c.binary, args...)

	stdout, err := cmd.StdoutPipe()

	if err != nil {
		return err
	}

	cmd.Stderr = cmd.Stdout

	if err := cmd.Start(); err != nil {
		return err
	}

	done := make(chan struct{})

	go c.watchCancellation(ctx, cmd, cidPath, done)

	streamLines(stdout, output)

	err = cmd.Wait()
	close(done)

	return err
}

// watchCancellation waits for either the run command to finish on its own
// (done closed) or ctx to be cancelled first. On cancellation, it polls for
// the container ID to appear in cidPath and stops that container; if the ID
// never appears within the poll timeout, it falls back to killing the CLI
// process directly.
func (c *container) watchCancellation(ctx context.Context, cmd *exec.Cmd, cidPath string, done <-chan struct{}) {
	select {
	case <-done:
		return
	case <-ctx.Done():
	}

	id, err := waitForCidfile(cidPath, 10*time.Second)

	if err != nil {
		slog.Warn(
			"Container ID never appeared before cancellation deadline, killing the CLI process directly — the container itself may be left running",
			slog.Any("error", err),
		)

		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}

		return
	}

	stopCmd := exec.Command(c.binary, "stop", "--time", "10", id)

	if err := stopCmd.Run(); err != nil {
		slog.Warn(
			"Failed to stop sandboxed container after cancellation",
			slog.Any("error", err),
			slog.String("container", id),
		)
	}
}

func (c *container) buildArgs(cidPath string, spec Spec) ([]string, error) {
	image := c.images.Resolve(spec.Executor)

	if image == "" {
		return nil, fmt.Errorf("no container image configured for executor %q and no sandbox.images.default fallback", spec.Executor)
	}

	// The whole job workspace is mounted, not just the working directory, as
	// the inventory, vars and vault files are prepared next to the repository.
	mount := fmt.Sprintf("%s:%s", spec.workspace(), spec.workspace())

	args := []string{
		"run", "--rm",
		"--cidfile", cidPath,
		"-v", mount,
		"-w", spec.WorkDir,
	}

	if c.network != "" {
		args = append(args, "--network", c.network)
	}

	for key, val := range spec.Env {
		args = append(args, "-e", fmt.Sprintf("%s=%s", key, val))
	}

	// The command is passed as the entrypoint instead of as the image's
	// command, since tool images such as hashicorp/terraform define their own
	// entrypoint that would otherwise swallow it as an argument.
	args = append(args, "--entrypoint", spec.Command, image)
	args = append(args, spec.Args...)

	return args, nil
}

// cidfilePath returns a fresh path suitable for --cidfile: docker/podman
// both require the path not already exist, so this creates then removes a
// temp file to reserve a unique name without leaving it behind.
func cidfilePath(workDir string) (string, error) {
	f, err := os.CreateTemp(filepath.Dir(workDir), "gexec-cid-*")

	if err != nil {
		return "", fmt.Errorf("failed to reserve cidfile path: %w", err)
	}

	path := f.Name()

	if err := f.Close(); err != nil {
		return "", err
	}

	if err := os.Remove(path); err != nil {
		return "", fmt.Errorf("failed to prepare cidfile path: %w", err)
	}

	return path, nil
}

// waitForCidfile polls for path to appear and returns its (trimmed)
// contents, the container ID docker/podman write once the container is
// actually created. The write is asynchronous relative to the run command
// starting, hence the poll rather than a single read.
func waitForCidfile(path string, timeout time.Duration) (string, error) {
	deadline := time.Now().Add(timeout)

	for time.Now().Before(deadline) {
		data, err := os.ReadFile(path)

		if err == nil && len(data) > 0 {
			return trimmedCidfile(data), nil
		}

		time.Sleep(100 * time.Millisecond)
	}

	return "", fmt.Errorf("timed out waiting for cidfile %q", path)
}

func trimmedCidfile(data []byte) string {
	end := len(data)

	for end > 0 && (data[end-1] == '\n' || data[end-1] == '\r' || data[end-1] == ' ') {
		end--
	}

	return string(data[:end])
}
