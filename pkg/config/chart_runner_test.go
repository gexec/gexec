package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The runner gets a file of its own, with its token as a reference and
// nothing of the server settings.
func TestChartRendersRunnerConfig(t *testing.T) {
	files := renderedConfigs(t, "ci/standalone-values.yaml")
	require.Contains(t, files, "runner.yaml")

	runner := load(t, files["runner.yaml"])
	_, err := ResolveSecrets(runner)
	require.NoError(t, err)

	assert.NotEmpty(t, runner.Runner.Token)
	assert.NotEmpty(t, runner.Runner.Server)
	assert.NotContains(t, files["runner.yaml"], "database")
}
