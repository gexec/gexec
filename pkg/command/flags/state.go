package flags

import (
	"github.com/gexec/gexec/pkg/config"
	"github.com/spf13/cobra"
)

var stateTexts = map[string]string{
	"state.enabled":    "Serve the Terraform and OpenTofu remote state",
	"state.inline_max": "Largest state kept inline in the database, in bytes",
	"state.retain":     "Versions of a state to keep",
}

// State registers the flags of the state section.
func State(cmd *cobra.Command, d *config.Config) {
	register(cmd, d, "state", stateTexts)
}
