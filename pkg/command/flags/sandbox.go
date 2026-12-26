package flags

import (
	"github.com/gexec/gexec/pkg/config"
	"github.com/spf13/cobra"
)

var sandboxTexts = map[string]string{
	"sandbox.bubblewrap.binary":       "Path or name of the bwrap binary (bubblewrap driver only)",
	"sandbox.bubblewrap.network":      "Share the host network namespace with sandboxed jobs (bubblewrap driver only)",
	"sandbox.container.network":       "Give sandboxed job containers network access (container driver only)",
	"sandbox.container.runtime":       "Container runtime binary to use (container driver only: docker or podman)",
	"sandbox.driver":                  "Driver for job execution isolation (host, bubblewrap, container, kubernetes)",
	"sandbox.images.ansible":          "Image for ansible jobs (container and kubernetes drivers, falls back to sandbox-images-default)",
	"sandbox.images.asdf":             "Image for asdf jobs (container and kubernetes drivers, falls back to sandbox-images-default)",
	"sandbox.images.default":          "Kitchen-sink fallback image for sandboxed jobs (container and kubernetes drivers, used when no per-executor image matches)",
	"sandbox.images.opentofu":         "Image for opentofu jobs (container and kubernetes drivers, falls back to sandbox-images-default)",
	"sandbox.images.terraform":        "Image for terraform jobs (container and kubernetes drivers, falls back to sandbox-images-default)",
	"sandbox.kubernetes.kubeconfig":   "Path to a kubeconfig file (kubernetes driver only, empty tries in-cluster config)",
	"sandbox.kubernetes.namespace":    "Namespace to run sandboxed job pods in (kubernetes driver only)",
	"sandbox.kubernetes.pod_template": "Path to a YAML file with pod-level overrides (kubernetes driver only, optional)",
}

// Sandbox registers the flags of the sandbox section.
func Sandbox(cmd *cobra.Command, d *config.Config) {
	register(cmd, d, "sandbox", sandboxTexts)
}
