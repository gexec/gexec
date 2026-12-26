package executor

import (
	"context"
	"errors"
	"os/exec"
	"strings"
	"testing"

	"github.com/gexec/gexec/pkg/dispatch"
	"github.com/gexec/gexec/pkg/sandbox"
)

// payloadRunnerStub implements sandbox.PayloadRunner (and the base
// sandbox.Sandbox interface, trivially, since Run should never be called
// when PayloadRunner is present) to confirm Run detects the interface and
// takes the payload-based path, skipping host-side workspace prep entirely.
type payloadRunnerStub struct {
	called  bool
	payload dispatch.JobAssignPayload
	runErr  error

	runCalled bool
}

func (p *payloadRunnerStub) Run(context.Context, sandbox.Spec, func(string)) error {
	p.runCalled = true

	return nil
}

func (p *payloadRunnerStub) RunPayload(_ context.Context, payload dispatch.JobAssignPayload, output func(line string)) error {
	p.called = true
	p.payload = payload

	output("payload runner invoked\n")

	return p.runErr
}

func TestRun_UsesPayloadRunnerWhenImplemented(t *testing.T) {
	stub := &payloadRunnerStub{}

	payload := dispatch.JobAssignPayload{ExecutionID: "exec1", Executor: "ansible"}

	var (
		lines    []string
		statuses []string
	)

	err := Run(context.Background(), payload, stub, func(line string) {
		lines = append(lines, line)
	}, func(status string) {
		statuses = append(statuses, status)
	})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !stub.called {
		t.Fatal("expected RunPayload to be called")
	}

	if stub.runCalled {
		t.Fatal("expected the normal Run path (workspace prep) to be skipped entirely when PayloadRunner is implemented")
	}

	if stub.payload.ExecutionID != "exec1" {
		t.Fatalf("expected the full payload to be passed through, got: %+v", stub.payload)
	}

	if len(lines) != 1 || lines[0] != "payload runner invoked\n" {
		t.Fatalf("expected output to flow through from RunPayload, got: %#v", lines)
	}

	if len(statuses) != 2 || statuses[0] != "running" || statuses[1] != "success" {
		t.Fatalf("expected [running, success] status transitions, got: %#v", statuses)
	}
}

func TestRun_PayloadRunnerFailureReportsFailureStatus(t *testing.T) {
	stub := &payloadRunnerStub{runErr: errors.New("boom")}

	var statuses []string

	err := Run(context.Background(), dispatch.JobAssignPayload{}, stub, func(string) {}, func(status string) {
		statuses = append(statuses, status)
	})

	if err == nil || err.Error() != "boom" {
		t.Fatalf("expected the RunPayload error to propagate, got: %v", err)
	}

	if len(statuses) != 2 || statuses[0] != "running" || statuses[1] != "failure" {
		t.Fatalf("expected [running, failure] status transitions, got: %#v", statuses)
	}
}

func TestRun_PayloadRunnerCancellationReportsStopped(t *testing.T) {
	stub := &payloadRunnerStub{runErr: context.Canceled}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	var statuses []string

	err := Run(ctx, dispatch.JobAssignPayload{}, stub, func(string) {}, func(status string) {
		statuses = append(statuses, status)
	})

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected ctx.Err() to propagate, got: %v", err)
	}

	if len(statuses) != 2 || statuses[0] != "running" || statuses[1] != "stopped" {
		t.Fatalf("expected [running, stopped] status transitions, got: %#v", statuses)
	}
}

func TestRun_FailureIsStreamedToOutput(t *testing.T) {
	stub := &payloadRunnerStub{runErr: errors.New("boom")}

	var lines []string

	_ = Run(context.Background(), dispatch.JobAssignPayload{}, stub, func(line string) {
		lines = append(lines, line)
	}, func(string) {})

	joined := strings.Join(lines, "")

	if !strings.Contains(joined, "ERROR: boom") {
		t.Fatalf("expected the failure reason in the job output, got: %q", joined)
	}
}

func TestRun_MissingToolGetsHint(t *testing.T) {
	stub := &payloadRunnerStub{runErr: &exec.Error{Name: "ansible-playbook", Err: exec.ErrNotFound}}

	var lines []string

	_ = Run(context.Background(), dispatch.JobAssignPayload{}, stub, func(line string) {
		lines = append(lines, line)
	}, func(string) {})

	joined := strings.Join(lines, "")

	if !strings.Contains(joined, `ERROR: exec: "ansible-playbook": executable file not found in $PATH`) {
		t.Fatalf("expected the exec error in the job output, got: %q", joined)
	}

	if !strings.Contains(joined, `HINT: "ansible-playbook" is not installed on the runner`) {
		t.Fatalf("expected an install hint in the job output, got: %q", joined)
	}
}

func TestRun_PrepareFailureReportsFailureStatusAndOutput(t *testing.T) {
	var (
		lines    []string
		statuses []string
	)

	err := Run(context.Background(), dispatch.JobAssignPayload{Executor: "nope"}, &hostStub{}, func(line string) {
		lines = append(lines, line)
	}, func(status string) {
		statuses = append(statuses, status)
	})

	if err == nil {
		t.Fatal("expected an error for an unsupported executor")
	}

	if len(statuses) != 1 || statuses[0] != "failure" {
		t.Fatalf("expected a failure status even though the tool never started, got: %#v", statuses)
	}

	if !strings.Contains(strings.Join(lines, ""), `unsupported executor: "nope"`) {
		t.Fatalf("expected the reason in the job output, got: %#v", lines)
	}
}

func TestRun_CancellationIsStreamedToOutput(t *testing.T) {
	stub := &payloadRunnerStub{runErr: context.Canceled}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	var lines []string

	_ = Run(ctx, dispatch.JobAssignPayload{}, stub, func(line string) {
		lines = append(lines, line)
	}, func(string) {})

	if !strings.Contains(strings.Join(lines, ""), "Execution stopped") {
		t.Fatalf("expected a stop notice in the job output, got: %#v", lines)
	}
}

// hostStub is a plain sandbox without the PayloadRunner interface.
type hostStub struct{}

func (*hostStub) Run(context.Context, sandbox.Spec, func(string)) error { return nil }

func TestFormatCommand(t *testing.T) {
	got := formatCommand("ansible-playbook", []string{"-i", "/tmp/inv.yml", "-e", "msg=hello world", "it's"})
	want := "$ ansible-playbook -i /tmp/inv.yml -e 'msg=hello world' 'it'\\''s'\n"

	if got != want {
		t.Fatalf("unexpected command line:\n got: %q\nwant: %q", got, want)
	}
}

func TestRedactURL(t *testing.T) {
	if got := redactURL("https://user:s3cr3t@example.com/repo.git"); strings.Contains(got, "s3cr3t") {
		t.Fatalf("expected the password to be redacted, got: %q", got)
	}

	if got := redactURL("https://example.com/repo.git"); got != "https://example.com/repo.git" {
		t.Fatalf("expected a plain URL to stay untouched, got: %q", got)
	}

	if got := redactURL("git@github.com:org/repo.git"); got != "git@github.com:org/repo.git" {
		t.Fatalf("expected an scp-style URL to stay untouched, got: %q", got)
	}
}

func TestRun_PrintsExecutedCommands(t *testing.T) {
	var lines []string

	err := Run(context.Background(), dispatch.JobAssignPayload{Executor: "opentofu"}, &hostStub{}, func(line string) {
		lines = append(lines, line)
	}, func(string) {})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	joined := strings.Join(lines, "")

	for _, want := range []string{"$ tofu init -input=false\n", "$ tofu apply -auto-approve -input=false\n"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("expected %q in the job output, got: %q", want, joined)
		}
	}
}

// recordingSandbox remembers the steps it was asked to run.
type recordingSandbox struct {
	steps []sandbox.Spec
}

func (r *recordingSandbox) Run(_ context.Context, spec sandbox.Spec, _ func(string)) error {
	r.steps = append(r.steps, spec)

	return nil
}

func TestRun_EveryStepCarriesTheWorkspaceRoot(t *testing.T) {
	// Inventory, vars and vault files are prepared in the workspace root, next
	// to the repository checkout, so a sandbox mounting only the working
	// directory would not find them.
	for _, executor := range []string{"ansible", "terraform", "opentofu", "asdf"} {
		box := &recordingSandbox{}

		err := Run(context.Background(), dispatch.JobAssignPayload{
			Executor:  executor,
			Path:      "run.sh",
			Inventory: &dispatch.InventorySpec{Kind: "static", Content: "[all]\nlocalhost\n"},
			Vaults:    []dispatch.VaultSpec{{Name: "default", Kind: "password", Password: "secret"}},
		}, box, func(string) {}, func(string) {})

		if err != nil {
			t.Fatalf("%s: unexpected error: %v", executor, err)
		}

		if len(box.steps) == 0 {
			t.Fatalf("%s: expected at least one step", executor)
		}

		for _, step := range box.steps {
			if step.Root == "" {
				t.Fatalf("%s: step %q has no workspace root", executor, step.Command)
			}

			if step.WorkDir != step.Root && !strings.HasPrefix(step.WorkDir, step.Root+"/") {
				t.Fatalf("%s: work dir %q is not within the root %q", executor, step.WorkDir, step.Root)
			}
		}
	}
}

func TestResolveSteps_AnsibleUsesPathsRelativeToTheRepository(t *testing.T) {
	steps, err := resolveSteps(
		dispatch.JobAssignPayload{
			Executor:   "ansible",
			Path:       "ansible/ping.yml",
			Limit:      "web",
			Repository: &dispatch.RepositorySpec{URL: "https://example.com/r.git"},
		},
		"/w", "/w/repo", "/w/inventory.ini", "/w/vars.json", []string{"/w/vault_0_password"},
	)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	got := strings.Join(steps[0].Args, " ")
	want := "-i ../inventory.ini -e @../vars.json --limit web --vault-password-file ../vault_0_password ansible/ping.yml"

	if got != want {
		t.Fatalf("unexpected arguments:\n got: %s\nwant: %s", got, want)
	}

	if steps[0].WorkDir != "/w/repo" || steps[0].Root != "/w" {
		t.Fatalf("unexpected directories: %+v", steps[0])
	}
}

func TestResolveSteps_AnsibleInventoryFromTheRepositoryStaysWithinIt(t *testing.T) {
	steps, err := resolveSteps(
		dispatch.JobAssignPayload{Executor: "ansible", Path: "site.yml", Repository: &dispatch.RepositorySpec{}},
		"/w", "/w/repo", "/w/repo/environments/dev/inventory.yml", "/w/vars.json", nil,
	)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if got := strings.Join(steps[0].Args[:2], " "); got != "-i environments/dev/inventory.yml" {
		t.Fatalf("unexpected inventory argument: %s", got)
	}
}

func TestResolveSteps_AsdfScriptIsRunFromTheRepository(t *testing.T) {
	steps, err := resolveSteps(
		dispatch.JobAssignPayload{Executor: "asdf", Path: "run.sh"},
		"/w", "/w/repo", "", "", nil,
	)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if steps[1].Command != "./run.sh" {
		t.Fatalf("expected a relative command that is not looked up on the PATH, got: %q", steps[1].Command)
	}
}

func TestRun_PrintsTheWorkingDirectoryRelativeToTheWorkspace(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not found on PATH")
	}

	source := t.TempDir()

	for _, args := range [][]string{
		{"init", "-q", "-b", "main"},
		{"-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "--allow-empty", "-m", "init"},
	} {
		cmd := exec.Command("git", args...)
		cmd.Dir = source

		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, out)
		}
	}

	var lines []string

	err := Run(context.Background(), dispatch.JobAssignPayload{
		Executor:   "ansible",
		Path:       "ping.yml",
		Repository: &dispatch.RepositorySpec{URL: "file://" + source, Branch: "main"},
		Inventory:  &dispatch.InventorySpec{Kind: "static", Content: "[all]\nlocalhost\n"},
	}, &hostStub{}, func(line string) {
		lines = append(lines, line)
	}, func(string) {})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	joined := strings.Join(lines, "")

	if !strings.Contains(joined, "$ cd repo\n$ ansible-playbook -i ../inventory.ini -e @../vars.json ping.yml\n") {
		t.Fatalf("expected a short cd and command in the job output, got: %q", joined)
	}
}

func TestResolveSteps_KeepsColorsInPipedOutputUnlessTheEnvironmentSaysOtherwise(t *testing.T) {
	payload := dispatch.JobAssignPayload{Executor: "ansible", Path: "site.yml", Repository: &dispatch.RepositorySpec{}}

	steps, err := resolveSteps(payload, "/w", "/w/repo", "", "", nil)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if got := steps[0].Env["ANSIBLE_FORCE_COLOR"]; got != "1" {
		t.Fatalf("expected colors to be forced by default, got: %q", got)
	}

	payload.Environment = &dispatch.EnvironmentSpec{Env: map[string]string{"ANSIBLE_FORCE_COLOR": "0"}}

	steps, err = resolveSteps(payload, "/w", "/w/repo", "", "", nil)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if got := steps[0].Env["ANSIBLE_FORCE_COLOR"]; got != "0" {
		t.Fatalf("expected the job environment to win, got: %q", got)
	}
}
