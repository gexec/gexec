package config

import (
	"testing"
	"time"

	"github.com/spf13/viper"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The keys of the runner, the state and the sandbox have defaults of their
// own next to the shared baseline.
func TestProjectDefaults(t *testing.T) {
	viper.Reset()

	for key, val := range DefaultMap(Defaults()) {
		viper.SetDefault(key, val)
	}

	cfg := Load()
	require.NoError(t, viper.Unmarshal(cfg, DecodeOption()))

	assert.Equal(t, 1, cfg.Runner.Concurrency)
	assert.Equal(t, 2*time.Minute, cfg.Runner.Lease)
	assert.Equal(t, 10, cfg.State.Retain)
	assert.Equal(t, 12*time.Hour, cfg.Auth.Session.Expire)
	assert.InDelta(t, 5.0, cfg.RateLimit.Execute.Rate, 0.001)
	assert.Len(t, DefaultsFor("runner."), 6)
}

func TestSandboxImagesResolve(t *testing.T) {
	images := SandboxImages{Default: "base", Ansible: "ansible"}

	assert.Equal(t, "ansible", images.Resolve("ansible"))
	assert.Equal(t, "base", images.Resolve("terraform"))
	assert.True(t, images.Any())
	assert.False(t, SandboxImages{}.Any())
}
