package v1

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/gexec/gexec/pkg/model"
	"github.com/stretchr/testify/require"
)

func TestConvertScheduleExposesTheRunTimes(t *testing.T) {
	api := &API{}

	next := time.Date(2026, 10, 31, 2, 0, 0, 0, time.UTC)
	last := time.Date(2026, 10, 30, 2, 0, 0, 0, time.UTC)

	result := api.convertSchedule(&model.Schedule{
		ID:        "schedule",
		NextRunAt: &next,
		LastRunAt: &last,
	})

	require.Equal(t, next, *result.NextRunAt)
	require.Equal(t, last, *result.LastRunAt)
}

func TestConvertScheduleOmitsRunTimesThatDontExist(t *testing.T) {
	api := &API{}

	result := api.convertSchedule(&model.Schedule{ID: "schedule"})

	require.Nil(t, result.NextRunAt)
	require.Nil(t, result.LastRunAt)

	encoded, err := json.Marshal(result)
	require.NoError(t, err)
	require.NotContains(t, string(encoded), "next_run_at")
	require.NotContains(t, string(encoded), "last_run_at")
}
