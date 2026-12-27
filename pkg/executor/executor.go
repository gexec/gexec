// Package executor prepares a job's workspace (checkout, inventory, vars,
// vault files) and resolves it into one or more tool invocations, handed to
// a pluggable pkg/sandbox.Sandbox for the actually-risky part: running
// arbitrary code from the checked-out repository. Checkout and file
// preparation always run directly on the runner host (they only ever
// invoke the trusted git binary); only the resolved tool invocation itself
// goes through the Sandbox.
package executor

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/gexec/gexec/pkg/dispatch"
	"github.com/gexec/gexec/pkg/sandbox"
	"github.com/gexec/gexec/pkg/tracing"
	"go.opentelemetry.io/otel/attribute"
)

// Run prepares a job's workspace then hands its resolved tool invocation(s)
// to box. Blocks until the job finishes or ctx is cancelled (cancellation
// propagates into the sandbox, which is responsible for killing whatever
// it's running). output/status report incremental log lines and status
// transitions back to the caller, which wires them onto the websocket
// connection back to the server.
func Run(ctx context.Context, payload dispatch.JobAssignPayload, box sandbox.Sandbox, output func(line string), status func(status string)) error {
	if pr, ok := box.(sandbox.PayloadRunner); ok {
		status("running")

		return finalizeStatus(ctx, output, status, pr.RunPayload(ctx, payload, output))
	}

	workDir, err := os.MkdirTemp("", "gexec-job-*")

	if err != nil {
		return finalizeStatus(ctx, output, status, fmt.Errorf("failed to create job workspace: %w", err))
	}

	defer func() {
		if payload.Debug {
			slog.Info(
				"Workspace retained for debugging",
				slog.String("execution", payload.ExecutionID),
				slog.String("workspace", workDir),
			)

			return
		}

		if err := os.RemoveAll(workDir); err != nil {
			slog.Error(
				"Failed to remove job workspace",
				slog.Any("error", err),
				slog.String("execution", payload.ExecutionID),
			)
		}
	}()

	slog.Info(
		"Prepared job workspace",
		slog.String("execution", payload.ExecutionID),
		slog.String("executor", payload.Executor),
		slog.String("workspace", workDir),
	)

	repoDir := workDir

	if payload.Repository != nil {
		repoDir = filepath.Join(workDir, "repo")

		branch := payload.Repository.Branch

		if payload.Branch != "" {
			branch = payload.Branch
		}

		slog.Info(
			"Checking out repository",
			slog.String("execution", payload.ExecutionID),
			slog.String("url", redactURL(payload.Repository.URL)),
			slog.String("branch", branch),
		)

		checkoutCtx, span := tracing.Start(ctx, "checkout")
		err := checkout(checkoutCtx, workDir, repoDir, payload.Repository, branch, output)

		tracing.Fail(span, err)
		span.End()

		if err != nil {
			return finalizeStatus(ctx, output, status, fmt.Errorf("checkout failed: %w", err))
		}
	}

	inventoryPath, err := writeInventory(workDir, repoDir, payload.Inventory)

	if err != nil {
		return finalizeStatus(ctx, output, status, fmt.Errorf("failed to prepare inventory: %w", err))
	}

	varsPath, err := writeVarsFile(workDir, payload)

	if err != nil {
		return finalizeStatus(ctx, output, status, fmt.Errorf("failed to prepare vars file: %w", err))
	}

	vaultPaths, err := writeVaultFiles(workDir, payload.Vaults)

	if err != nil {
		return finalizeStatus(ctx, output, status, fmt.Errorf("failed to prepare vault files: %w", err))
	}

	steps, err := resolveSteps(payload, workDir, repoDir, inventoryPath, varsPath, vaultPaths)

	if err != nil {
		return finalizeStatus(ctx, output, status, fmt.Errorf("failed to resolve tool invocation: %w", err))
	}

	status("running")

	var runErr error

	for i, step := range steps {
		if step.Root != "" && step.WorkDir != step.Root {
			output(formatCommand("cd", []string{relativeTo(step.Root, step.WorkDir)}))
		}

		output(formatCommand(step.Command, step.Args))

		slog.Info(
			"Running step",
			slog.String("execution", payload.ExecutionID),
			slog.String("step", fmt.Sprintf("%d/%d", i+1, len(steps))),
			slog.String("command", step.Command),
			slog.String("workdir", step.WorkDir),
		)

		began := time.Now()

		// The span names the tool, never its arguments: they can hold secrets.
		stepCtx, span := tracing.Start(ctx, "step "+step.Command, attribute.String("step.command", step.Command))
		runErr = box.Run(stepCtx, step, output)

		tracing.Fail(span, runErr)
		span.End()

		slog.Info(
			"Step finished",
			slog.String("execution", payload.ExecutionID),
			slog.String("step", fmt.Sprintf("%d/%d", i+1, len(steps))),
			slog.String("command", step.Command),
			slog.Duration("duration", time.Since(began).Round(time.Millisecond)),
			slog.Bool("failed", runErr != nil),
		)

		if runErr != nil {
			break
		}
	}

	return finalizeStatus(ctx, output, status, runErr)
}

// finalizeStatus reports the job's terminal status based on how it ended —
// stopped if ctx was cancelled (regardless of what runErr says, since a
// cancelled run isn't meaningfully a "failure"), failure if it returned an
// error, success otherwise — and returns the same error (or ctx.Err()) for
// the caller to log. The reason for a stop or failure is also streamed to
// the job's output, so it is visible next to the log it belongs to instead
// of only in the runner's own logs. Shared by every exit path of Run so they
// all report identically.
func finalizeStatus(ctx context.Context, output func(string), status func(string), runErr error) error {
	if ctx.Err() != nil {
		output("\nExecution stopped\n")
		status("stopped")

		return ctx.Err()
	}

	if runErr != nil {
		output(describeFailure(runErr))
		status("failure")

		return runErr
	}

	status("success")

	return nil
}

// describeFailure renders an error for the job output, adding a hint for the
// most common cause of a failing job on a fresh runner: a missing tool.
func describeFailure(err error) string {
	msg := fmt.Sprintf("\nERROR: %s\n", err)

	var execErr *exec.Error

	if errors.As(err, &execErr) && errors.Is(execErr.Err, exec.ErrNotFound) {
		msg += fmt.Sprintf("HINT: %q is not installed on the runner or not in its PATH\n", execErr.Name)
	}

	return msg
}

// resolveWithinRoot joins root and rel, rejecting any result that escapes
// root via ".." traversal.
func resolveWithinRoot(root, rel string) (string, error) {
	if rel == "" {
		return root, nil
	}

	cleaned := filepath.Clean(filepath.Join(root, rel))
	rootClean := filepath.Clean(root)

	if cleaned != rootClean && !isWithin(rootClean, cleaned) {
		return "", fmt.Errorf("path %q escapes the workspace root", rel)
	}

	return cleaned, nil
}

func isWithin(root, path string) bool {
	rel, err := filepath.Rel(root, path)

	if err != nil {
		return false
	}

	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
