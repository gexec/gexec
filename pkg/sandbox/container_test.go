package sandbox

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gexec/gexec/pkg/config"
)

func TestNewContainer_MissingImage(t *testing.T) {
	_, err := newContainer(config.Sandbox{Container: config.SandboxContainer{Runtime: "docker"}})

	if err == nil {
		t.Fatal("expected an error when no image is configured, got nil")
	}

	if !strings.Contains(err.Error(), "sandbox.images.default") {
		t.Fatalf("expected error to mention the missing config field, got: %v", err)
	}
}

func TestNewContainer_MissingBinary(t *testing.T) {
	_, err := newContainer(config.Sandbox{
		Images: config.SandboxImages{Default: "alpine"},
		Container: config.SandboxContainer{
			Runtime: "gexec-nonexistent-runtime-xyz",
		},
	})

	if err == nil {
		t.Fatal("expected an error when the configured runtime binary doesn't exist, got nil")
	}

	if !strings.Contains(err.Error(), "gexec-nonexistent-runtime-xyz") {
		t.Fatalf("expected error to name the missing binary, got: %v", err)
	}
}

func TestContainer_BuildArgs(t *testing.T) {
	c := &container{
		binary:  "docker",
		images:  config.SandboxImages{Default: "alpine", Terraform: "hashicorp/terraform"},
		network: "none",
	}

	args, err := c.buildArgs("/tmp/cid123", Spec{
		WorkDir:  "/tmp/job1",
		Executor: "ansible",
		Command:  "/bin/echo",
		Args:     []string{"hi"},
		Env:      map[string]string{"FOO": "bar"},
	})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	joined := strings.Join(args, " ")

	for _, want := range []string{
		"run --rm",
		"--cidfile /tmp/cid123",
		"-v /tmp/job1:/tmp/job1",
		"-w /tmp/job1",
		"--network none",
		"-e FOO=bar",
		"--entrypoint /bin/echo alpine hi",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("expected constructed args to contain %q, got: %s", want, joined)
		}
	}
}

func TestContainer_BuildArgs_PicksImagePerExecutor(t *testing.T) {
	c := &container{
		binary: "docker",
		images: config.SandboxImages{Terraform: "hashicorp/terraform:1"},
	}

	args, err := c.buildArgs("/tmp/cid", Spec{WorkDir: "/tmp/job", Executor: "terraform", Command: "terraform", Args: []string{"init"}})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !strings.Contains(strings.Join(args, " "), "--entrypoint terraform hashicorp/terraform:1 init") {
		t.Fatalf("expected the terraform image, got: %v", args)
	}

	if _, err := c.buildArgs("/tmp/cid", Spec{WorkDir: "/tmp/job", Executor: "ansible", Command: "ansible-playbook"}); err == nil {
		t.Fatal("expected an error for an executor without image and without default")
	}
}

func dockerAvailable(t *testing.T) string {
	t.Helper()

	path, err := exec.LookPath("docker")

	if err != nil {
		t.Skip("docker not found on PATH, skipping live container smoke test")
	}

	if err := exec.Command(path, "info").Run(); err != nil {
		t.Skip("docker daemon not reachable, skipping live container smoke test")
	}

	// The image is pulled up front, a pull during the run would mix its
	// progress into the output the tests assert on.
	if err := exec.Command(path, "pull", "--quiet", "alpine").Run(); err != nil {
		t.Skip("image not pullable, skipping live container smoke test")
	}

	return path
}

func TestContainer_RunAndStream_Live(t *testing.T) {
	dockerAvailable(t)

	box, err := newContainer(config.Sandbox{Images: config.SandboxImages{Default: "alpine"}, Container: config.SandboxContainer{Network: true}})

	if err != nil {
		t.Fatalf("newContainer failed: %v", err)
	}

	workDir := t.TempDir()

	var lines []string

	err = box.Run(context.Background(), Spec{
		WorkDir: workDir,
		Command: "/bin/echo",
		Args:    []string{"hello"},
	}, func(line string) {
		lines = append(lines, line)
	})

	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	if len(lines) != 1 || lines[0] != "hello\n" {
		t.Fatalf("expected output [\"hello\\n\"], got: %#v", lines)
	}
}

func TestContainer_BindMount_Live(t *testing.T) {
	dockerAvailable(t)

	box, err := newContainer(config.Sandbox{Images: config.SandboxImages{Default: "alpine"}, Container: config.SandboxContainer{Network: true}})

	if err != nil {
		t.Fatalf("newContainer failed: %v", err)
	}

	workDir := t.TempDir()
	marker := filepath.Join(workDir, "marker.txt")

	err = box.Run(context.Background(), Spec{
		WorkDir: workDir,
		Command: "/bin/sh",
		Args:    []string{"-c", "echo from-container > " + filepath.Join(workDir, "marker.txt")},
	}, func(string) {})

	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	data, err := os.ReadFile(marker)

	if err != nil {
		t.Fatalf("expected marker file written inside the container to be visible on the host: %v", err)
	}

	if strings.TrimSpace(string(data)) != "from-container" {
		t.Fatalf("unexpected marker file content: %q", data)
	}
}

func TestContainer_Cancellation_Live(t *testing.T) {
	dockerAvailable(t)

	box, err := newContainer(config.Sandbox{Images: config.SandboxImages{Default: "alpine"}, Container: config.SandboxContainer{Network: true}})

	if err != nil {
		t.Fatalf("newContainer failed: %v", err)
	}

	workDir := t.TempDir()
	ctx, cancel := context.WithCancel(context.Background())

	go func() {
		time.Sleep(1 * time.Second)
		cancel()
	}()

	start := time.Now()

	_ = box.Run(ctx, Spec{
		WorkDir: workDir,
		Command: "/bin/sleep",
		Args:    []string{"30"},
	}, func(string) {})

	elapsed := time.Since(start)

	// If cancellation actually stopped the container, Run returns well
	// before the full 30s sleep would otherwise block it — the explicit
	// "docker stop --time 10" grace period plus keyscan/poll overhead gives
	// some slack, but 20s is a safe upper bound that would fail if
	// cancellation silently didn't work and the full sleep ran to
	// completion.
	if elapsed > 20*time.Second {
		t.Fatalf("Run took %s after cancellation — expected it to stop the container well before the 30s sleep completed", elapsed)
	}
}

func TestContainer_BuildArgs_MountsTheWholeWorkspace(t *testing.T) {
	c := &container{binary: "docker", images: config.SandboxImages{Default: "alpine"}}

	args, err := c.buildArgs("/tmp/cid", Spec{
		Root:    "/tmp/job",
		WorkDir: "/tmp/job/repo",
		Command: "ansible-playbook",
	})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	joined := strings.Join(args, " ")

	if !strings.Contains(joined, "-v /tmp/job:/tmp/job -w /tmp/job/repo") {
		t.Fatalf("expected the job root to be mounted and the work dir used, got: %s", joined)
	}

	if strings.Contains(joined, "-v /tmp/job/repo:") {
		t.Fatalf("expected the work dir alone not to be mounted, got: %s", joined)
	}
}

func TestContainer_CanReadWorkspaceFilesOutsideTheWorkDir_Live(t *testing.T) {
	dockerAvailable(t)

	box, err := newContainer(config.Sandbox{Images: config.SandboxImages{Default: "alpine"}, Container: config.SandboxContainer{Network: true}})

	if err != nil {
		t.Fatalf("newContainer failed: %v", err)
	}

	root := t.TempDir()
	workDir := filepath.Join(root, "repo")

	if err := os.Mkdir(workDir, 0o755); err != nil {
		t.Fatal(err)
	}

	vault := filepath.Join(root, "vault_0_password")

	if err := os.WriteFile(vault, []byte("from-the-root\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	var lines []string

	err = box.Run(context.Background(), Spec{
		Root:    root,
		WorkDir: workDir,
		Command: "/bin/cat",
		Args:    []string{vault},
	}, func(line string) {
		lines = append(lines, line)
	})

	if err != nil {
		t.Fatalf("expected the file next to the work dir to be readable, got: %v (output: %v)", err, lines)
	}

	if len(lines) != 1 || lines[0] != "from-the-root\n" {
		t.Fatalf("unexpected output: %#v", lines)
	}
}
