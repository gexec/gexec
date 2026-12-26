package flags

import (
	"github.com/gexec/gexec/pkg/config"
	"github.com/spf13/cobra"
)

var schedulerTexts = map[string]string{
	"scheduler.catchup":  "Timeframe to catch up on missed schedules",
	"scheduler.enabled":  "Trigger schedules",
	"scheduler.interval": "Interval to look for due schedules",
}

// Scheduler registers the flags of the scheduler section.
func Scheduler(cmd *cobra.Command, d *config.Config) {
	register(cmd, d, "scheduler", schedulerTexts)
}
