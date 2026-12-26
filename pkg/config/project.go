package config

import (
	"time"
)

// The names of this project, the shared code uses them for the defaults.
const (
	projectName     = "gexec"
	projectTitle    = "Gexec"
	projectCertName = "Server"
)

// Project defines what this project adds to the shared platform baseline, it
// is embedded in Config.
type Project struct {
	// Terraform and OpenTofu remote state.
	State State `mapstructure:"state"`
	// Schedule triggers.
	Scheduler Scheduler `mapstructure:"scheduler"`
	// Runner connection and capacity.
	Runner Runner `mapstructure:"runner"`
	// Isolation of job execution.
	Sandbox Sandbox `mapstructure:"sandbox"`
}

// RateLimits extends the shared rate limits with the classes of this project.
type RateLimits struct {
	RateLimit `mapstructure:",squash"`

	// State limits the Terraform and OpenTofu state endpoints.
	State RateClass `mapstructure:"state"`
	// Execute limits the triggering of executions.
	Execute RateClass `mapstructure:"execute"`
}

// Scheduler defines the schedule trigger configuration.
type Scheduler struct {
	// Trigger schedules.
	Enabled bool `mapstructure:"enabled"`
	// Time between two looks for due schedules.
	Interval time.Duration `mapstructure:"interval"`
	// Window in which a missed schedule is still triggered after downtime.
	Catchup time.Duration `mapstructure:"catchup"`
}

// State defines the Terraform and OpenTofu remote state.
type State struct {
	// Serve Terraform and OpenTofu remote state.
	Enabled bool `mapstructure:"enabled"`
	// Largest state in bytes that is kept inline in the database.
	InlineMax int `mapstructure:"inline_max"`
	// Number of versions of a state to keep.
	Retain int `mapstructure:"retain"`
}

// Runner defines the runner configuration.
type Runner struct {
	// URL of the server the runner connects to, the runner only dials out.
	Server string `mapstructure:"server"`
	// Token of the runner, supports file:// and base64://.
	Token string `mapstructure:"token" secret:"true"`

	// Path to an additional CA bundle to trust.
	CA string `mapstructure:"ca"`

	// How long the server waits for a silent runner before it hands the job
	// to another one.
	Lease time.Duration `mapstructure:"lease"`

	// Number of jobs a runner executes at once.
	Concurrency int `mapstructure:"concurrency"`

	// Labels of the runner, for example site=berlin.
	Tags []string `mapstructure:"tags"`
}

// SandboxBubblewrap defines settings specific to the bubblewrap sandbox
// driver.
type SandboxBubblewrap struct {
	// Path or name of the bwrap binary.
	Binary string `mapstructure:"binary"`
	// Share the network namespace with the host, false unshares it.
	Network bool `mapstructure:"network"`
}

// SandboxContainer defines settings specific to the container sandbox
// driver.
type SandboxContainer struct {
	// Container runtime: docker or podman.
	Runtime string `mapstructure:"runtime" jsonschema:"enum=docker,enum=podman"`
	// Give the container network access, false passes --network none.
	Network bool `mapstructure:"network"`
}

// SandboxImages defines the container images job tools run in, shared by the
// "container" and "kubernetes" sandbox drivers. Default is a kitchen-sink
// fallback used whenever a job's executor (ansible/terraform/opentofu/asdf)
// has no dedicated image of its own configured — at least one of Default or
// the per-executor fields must be set for a driver that needs images.
type SandboxImages struct {
	// Kitchen-sink fallback for executors without a dedicated image.
	Default string `mapstructure:"default"`
	// Image used for the executor ansible, falls back to the default.
	Ansible string `mapstructure:"ansible"`
	// Image used for the executor terraform, falls back to the default.
	Terraform string `mapstructure:"terraform"`
	// Image used for the executor opentofu, falls back to the default.
	Opentofu string `mapstructure:"opentofu"`
	// Image used for the executor asdf, falls back to the default.
	Asdf string `mapstructure:"asdf"`
}

// Resolve returns the image for the given executor, falling back to Default
// when no dedicated one is configured (or the executor name isn't one of the
// known types). Returns "" if nothing applies at all.
func (i SandboxImages) Resolve(executor string) string {
	var specific string

	switch executor {
	case "ansible":
		specific = i.Ansible
	case "terraform":
		specific = i.Terraform
	case "opentofu":
		specific = i.Opentofu
	case "asdf":
		specific = i.Asdf
	}

	if specific != "" {
		return specific
	}

	return i.Default
}

// Any reports whether at least one image is configured.
func (i SandboxImages) Any() bool {
	return i.Default != "" || i.Ansible != "" || i.Terraform != "" || i.Opentofu != "" || i.Asdf != ""
}

// SandboxKubernetes defines settings specific to the kubernetes sandbox
// driver. PodTemplate optionally points at a YAML file with a narrow set of
// operator-controlled pod settings (resources, tolerations,
// imagePullSecrets, service account, node selector) merged into the
// generated pod spec; it can never override the container/volumes/command
// gexec itself controls.
type SandboxKubernetes struct {
	// Namespace the job pods run in.
	Namespace string `mapstructure:"namespace"`
	// Path to a kubeconfig file, empty tries the in-cluster configuration.
	Kubeconfig string `mapstructure:"kubeconfig"`
	// Path to a YAML file with pod level overrides, see the type comment.
	PodTemplate string `mapstructure:"pod_template"`
}

// Sandbox defines the job-execution isolation configuration, used by
// gexec-runner to decide how a job's tool invocation (ansible/terraform/
// opentofu/asdf) gets executed. "host" runs it directly on the runner's own
// process with no isolation; "bubblewrap", "container" and "kubernetes" are
// additional backends, each with their own isolation/trust tradeoffs and own
// settings below.
type Sandbox struct {
	// Isolation of the job tools: host, bubblewrap, container or kubernetes.
	Driver string `mapstructure:"driver" jsonschema:"enum=host,enum=bubblewrap,enum=container,enum=kubernetes"`
	// Images for the container and kubernetes drivers.
	Images SandboxImages `mapstructure:"images"`
	// Settings of the bubblewrap driver.
	Bubblewrap SandboxBubblewrap `mapstructure:"bubblewrap"`
	// Settings of the container driver.
	Container SandboxContainer `mapstructure:"container"`
	// Settings of the kubernetes driver.
	Kubernetes SandboxKubernetes `mapstructure:"kubernetes"`
}

// projectHotKeys are the settings of this project that a running process
// applies without a restart, on top of the shared ones.
var projectHotKeys = []string{
	"ratelimit.execute.burst",
	"ratelimit.execute.rate",
	"ratelimit.state.burst",
	"ratelimit.state.rate",
}

// projectDefaults sets what this project changes or adds to the shared
// defaults.
func projectDefaults(c *Config) {
	c.Auth.Session.Expire = 12 * time.Hour

	c.RateLimit.Auth = RateClass{Rate: 0.5, Burst: 10}
	c.RateLimit.Read = RateClass{Rate: 50, Burst: 100}
	c.RateLimit.Write = RateClass{Rate: 20, Burst: 40}
	c.RateLimit.Upload = RateClass{Rate: 5, Burst: 10}
	c.RateLimit.Scim = RateClass{Rate: 20, Burst: 40}
	c.RateLimit.State = RateClass{Rate: 10, Burst: 20}
	c.RateLimit.Execute = RateClass{Rate: 5, Burst: 10}

	c.Scheduler = Scheduler{Enabled: true, Interval: 15 * time.Second, Catchup: 10 * time.Minute}
	c.State = State{InlineMax: 65536, Retain: 10}
	c.Runner = Runner{Server: "http://localhost:8080", Lease: 2 * time.Minute, Concurrency: 1, Tags: []string{}}
	c.Sandbox = Sandbox{
		Driver:     "host",
		Bubblewrap: SandboxBubblewrap{Binary: "bwrap", Network: true},
		Container:  SandboxContainer{Runtime: "docker", Network: true},
		Kubernetes: SandboxKubernetes{Namespace: "default"},
	}
}

// RunnerDefaults returns the defaults of the runner process, which differ from
// the ones of the server in the address of its metrics.
func RunnerDefaults() *Config {
	c := Defaults()
	c.Metrics.Addr = "0.0.0.0:8001"

	return c
}

// normalizeProject fills the defaults of the project that depend on other keys.
func (c *Config) normalizeProject() {}

// validateProject adds the problems of the project sections.
func (c *Config) validateProject(_ func(format string, args ...any)) {}
