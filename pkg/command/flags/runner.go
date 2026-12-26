package flags

import (
	"github.com/gexec/gexec/pkg/config"
	"github.com/spf13/cobra"
)

var runnerTexts = map[string]string{
	"runner.ca":          "Path to an additional CA bundle for the server connection",
	"runner.concurrency": "Jobs a runner executes at once",
	"runner.lease":       "Time the server waits for a silent runner",
	"runner.server":      "Access to the server instance",
	"runner.tags":        "Tags of the runner",
	"runner.token":       "Access token for runner on server",
}

// Runner registers the flags of the runner section.
func Runner(cmd *cobra.Command, d *config.Config) {
	register(cmd, d, "runner", runnerTexts)
}
