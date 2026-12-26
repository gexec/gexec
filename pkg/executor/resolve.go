package executor

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/gexec/gexec/pkg/dispatch"
	"github.com/gexec/gexec/pkg/sandbox"
	"github.com/google/shlex"
)

// resolveSteps turns a job into one or more sandbox.Spec invocations to run
// in sequence (stopping at the first failure). This is a best-effort first
// pass at the actual CLI conventions for each tool — ansible's is the most
// confidently specified; terraform/opentofu's credential story is
// intentionally limited to environment variables (gexec's shell/login
// Credential shape doesn't map to cloud-provider auth); asdf's is the least
// specified of the four and will likely need real-world adjustment.
func resolveSteps(payload dispatch.JobAssignPayload, workDir, repoDir, inventoryPath, varsPath string, vaultPaths []string) ([]sandbox.Spec, error) {
	extraArgs, err := shlex.Split(payload.Arguments)

	if err != nil {
		return nil, fmt.Errorf("failed to parse template arguments: %w", err)
	}

	// Output is a pipe, so tools would drop their colors; ask them to keep
	// them, the web UI renders the escape sequences. Values from the job's
	// environment below take precedence, e.g. to turn colors off again.
	env := map[string]string{
		"ANSIBLE_FORCE_COLOR": "1",
		"CLICOLOR_FORCE":      "1",
		"FORCE_COLOR":         "1",
	}

	if payload.Environment != nil {
		for key, value := range payload.Environment.Env {
			env[key] = value
		}
	}

	switch payload.Executor {
	case "ansible":
		return resolveAnsible(payload, workDir, repoDir, inventoryPath, varsPath, vaultPaths, extraArgs, env)
	case "terraform", "opentofu":
		return resolveTerraform(payload, workDir, repoDir, extraArgs, env)
	case "asdf":
		return resolveAsdf(payload, workDir, repoDir, extraArgs, env)
	default:
		return nil, fmt.Errorf("unsupported executor: %q", payload.Executor)
	}
}

func resolveAnsible(payload dispatch.JobAssignPayload, workDir, repoDir, inventoryPath, varsPath string, vaultPaths, extraArgs []string, env map[string]string) ([]sandbox.Spec, error) {
	dir := repoDir

	if payload.Repository == nil {
		dir = workDir
	}

	// The tool starts in dir, so paths are given relative to it, which keeps
	// the command line short and readable.
	args := make([]string, 0, 8+len(extraArgs))

	if inventoryPath != "" {
		args = append(args, "-i", relativeTo(dir, inventoryPath))
	}

	if varsPath != "" {
		args = append(args, "-e", "@"+relativeTo(dir, varsPath))
	}

	if payload.Limit != "" {
		args = append(args, "--limit", payload.Limit)
	}

	for _, vaultPath := range vaultPaths {
		args = append(args, "--vault-password-file", relativeTo(dir, vaultPath))
	}

	playbook, err := resolveWithinRoot(repoDir, payload.Path)

	if err != nil {
		return nil, err
	}

	args = append(args, relativeTo(dir, playbook))
	args = append(args, extraArgs...)

	return []sandbox.Spec{{
		Root:     workDir,
		WorkDir:  dir,
		Executor: "ansible",
		Command:  "ansible-playbook",
		Args:     args,
		Env:      env,
	}}, nil
}

// resolveTerraform handles both "terraform" and "opentofu" executors — same
// CLI shape, different binary name. Cloud-provider authentication is
// expected via the job's own "env"-kind environment values (e.g.
// AWS_ACCESS_KEY_ID) rather than gexec's Credential objects, which model
// shell/login access for checkout and ansible connections, not cloud APIs.
func resolveTerraform(payload dispatch.JobAssignPayload, workDir, repoDir string, extraArgs []string, env map[string]string) ([]sandbox.Spec, error) {
	binary := "terraform"

	if payload.Executor == "opentofu" {
		binary = "tofu"
	}

	dir, err := resolveWithinRoot(repoDir, payload.Path)

	if err != nil {
		return nil, err
	}

	applyArgs := append([]string{"apply", "-auto-approve", "-input=false"}, extraArgs...)

	return []sandbox.Spec{
		{Root: workDir, WorkDir: dir, Executor: payload.Executor, Command: binary, Args: []string{"init", "-input=false"}, Env: env},
		{Root: workDir, WorkDir: dir, Executor: payload.Executor, Command: binary, Args: applyArgs, Env: env},
	}, nil
}

// resolveAsdf installs tool versions from the repository's .tool-versions
// file, then runs payload.Path (a script/command within the repository)
// directly. This executor is the least specified of the four — asdf's own
// shim-based version switching is normally driven by shell integration, and
// how reliably that applies to a non-interactive subprocess invocation here
// has not been validated against a real asdf installation; treat this as a
// starting point to refine once exercised against real jobs.
func resolveAsdf(payload dispatch.JobAssignPayload, workDir, repoDir string, extraArgs []string, env map[string]string) ([]sandbox.Spec, error) {
	script, err := resolveWithinRoot(repoDir, payload.Path)

	if err != nil {
		return nil, err
	}

	return []sandbox.Spec{
		{Root: workDir, WorkDir: repoDir, Executor: "asdf", Command: "asdf", Args: []string{"install"}, Env: env},
		{Root: workDir, WorkDir: repoDir, Executor: "asdf", Command: relativeCommand(repoDir, script), Args: extraArgs, Env: env},
	}, nil
}

// relativeTo renders target relative to base, falling back to target itself
// if there is no sensible relative form.
func relativeTo(base, target string) string {
	rel, err := filepath.Rel(base, target)

	if err != nil {
		return target
	}

	return rel
}

// relativeCommand is relativeTo for something to be executed, which needs a
// leading "./" to not be looked up on the PATH when it has no directory part.
func relativeCommand(base, target string) string {
	rel := relativeTo(base, target)

	if !strings.Contains(rel, string(filepath.Separator)) {
		return "." + string(filepath.Separator) + rel
	}

	return rel
}
