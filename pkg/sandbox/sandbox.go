package sandbox

//go:generate mockgen -source sandbox.go -destination mock.go -package sandbox

import (
	"context"
	"fmt"

	"github.com/gexec/gexec/pkg/config"
	"github.com/gexec/gexec/pkg/dispatch"
)

// Spec describes one tool invocation to run, already fully prepared — the
// workspace directory contains the checked-out repository plus any
// generated inventory/vars/vault files (see pkg/executor for how it's
// built). Only the resolved tool invocation itself is handed to a Sandbox;
// checkout and file preparation always run unsandboxed, directly on the
// runner host, since that step only ever runs the trusted git binary. The
// Sandbox is the isolation boundary for the part that runs arbitrary code
// from the checked-out repository.
type Spec struct {
	Root     string // job workspace holding everything prepared for the job (repository, inventory, vars and vault files), must be reachable inside the sandbox
	WorkDir  string // directory within Root the sandbox starts in
	Executor string // job executor the step belongs to (ansible/terraform/opentofu/asdf), selects the container image
	Command  string // resolved binary name (e.g. "ansible-playbook")
	Args     []string
	Env      map[string]string // merged into the invocation's environment
}

// workspace returns the directory a sandbox has to make available: the job
// workspace root, or the working directory if no root is set.
func (s Spec) workspace() string {
	if s.Root != "" {
		return s.Root
	}

	return s.WorkDir
}

// Sandbox runs one tool invocation to completion, streaming output as it's
// produced and respecting ctx cancellation (killing the underlying process/
// container/pod promptly). Backends: host (no isolation), bubblewrap,
// container, and kubernetes (which instead implements PayloadRunner — see
// below) — operators choose per the Driver config field.
type Sandbox interface {
	Run(ctx context.Context, spec Spec, output func(line string)) error
}

// PayloadRunner is implemented by sandbox backends that need the full,
// unprepared job payload rather than a pre-built workspace — currently only
// the kubernetes backend, which must perform its own checkout inside the pod
// since it has no access to the runner host's filesystem. pkg/executor
// checks for this interface and, when present, skips host-side prep
// entirely and hands the whole payload to RunPayload instead of the normal
// Run path.
type PayloadRunner interface {
	RunPayload(ctx context.Context, payload dispatch.JobAssignPayload, output func(line string)) error
}

// New builds a Sandbox for the given config, choosing a backend by
// cfg.Driver. "host", "bubblewrap", "container" and "kubernetes" are
// implemented — any other value is a clear, explicit error for now rather
// than silently falling back, so a misconfigured driver fails loudly at
// startup instead of surprising an operator mid-job. Backend construction
// itself fails fast too (e.g. bubblewrap checks for the bwrap binary
// immediately, container/kubernetes check for a configured image and a
// reachable runtime/cluster) rather than lazily on the first job.
func New(cfg config.Sandbox) (Sandbox, error) {
	switch cfg.Driver {
	case "", "host":
		return newHost(), nil
	case "bubblewrap":
		return newBubblewrap(cfg)
	case "container":
		return newContainer(cfg)
	case "kubernetes":
		return newKubernetes(cfg)
	default:
		return nil, fmt.Errorf("unsupported sandbox driver: %s (only \"host\", \"bubblewrap\", \"container\" and \"kubernetes\" are implemented)", cfg.Driver)
	}
}
