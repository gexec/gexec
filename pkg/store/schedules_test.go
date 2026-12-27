package store

import (
	"context"
	"github.com/gexec/gexec/pkg/config"
	"testing"
	"time"

	"github.com/gexec/gexec/pkg/model"
	"github.com/stretchr/testify/require"
)

func newScheduleFixture(t *testing.T) (*Store, *model.Project, *model.Schedule) {
	t.Helper()

	ctx := context.Background()
	storage := newDemoStore(t)

	require.NoError(t, storage.Admin("admin", "secret", "admin@localhost", config.PasswordPolicyInitial))

	admin, err := storage.Users.Show(ctx, "admin")
	require.NoError(t, err)

	require.NoError(t, storage.Demo(ctx, admin))
	storage = storage.WithPrincipal(admin)

	project, err := storage.Projects.Show(ctx, "demo")
	require.NoError(t, err)

	schedules, _, err := storage.Schedules.List(ctx, project.ID, model.ListParams{})
	require.NoError(t, err)
	require.NotEmpty(t, schedules)

	return storage, project, schedules[0]
}

func TestNextAndPreviousRun(t *testing.T) {
	at := time.Date(2026, 10, 30, 12, 0, 30, 0, time.UTC)

	next, err := NextRun("*/5 * * * *", at)
	require.NoError(t, err)
	require.Equal(t, time.Date(2026, 10, 30, 12, 5, 0, 0, time.UTC), next)

	prev, err := PreviousRun("*/5 * * * *", at)
	require.NoError(t, err)
	require.Equal(t, time.Date(2026, 10, 30, 12, 0, 0, 0, time.UTC), prev)
}

func TestSchedulesPlanTheNextRun(t *testing.T) {
	ctx := context.Background()
	storage, project, _ := newScheduleFixture(t)

	templates, _, err := storage.Templates.List(ctx, project.ID, model.ListParams{})
	require.NoError(t, err)
	require.NotEmpty(t, templates)

	created, err := storage.Schedules.Create(ctx, project, &model.Schedule{
		ProjectID:  project.ID,
		TemplateID: templates[0].ID,
		Name:       "Every five minutes",
		Cron:       "*/5 * * * *",
		Active:     true,
	})
	require.NoError(t, err)
	require.NotNil(t, created.NextRunAt)
	require.True(t, created.NextRunAt.After(time.Now()))
	require.Nil(t, created.LastRunAt)

	// Inactive schedules are not planned at all.
	created.Active = false

	updated, err := storage.Schedules.Update(ctx, project, created)
	require.NoError(t, err)
	require.Nil(t, updated.NextRunAt)
}

func TestSchedulesClaimIsExclusive(t *testing.T) {
	ctx := context.Background()
	storage, _, record := newScheduleFixture(t)

	// Pretend the schedule has been planned and is due.
	due := time.Now().Add(-time.Minute).UTC().Truncate(time.Second)

	_, err := storage.Handle().NewUpdate().
		Model((*model.Schedule)(nil)).
		Set("active = ?", true).
		Set("next_run_at = ?", due).
		Where("id = ?", record.ID).
		Exec(ctx)
	require.NoError(t, err)

	records, err := storage.Schedules.Due(ctx, time.Now(), 10)
	require.NoError(t, err)

	var seen *model.Schedule

	for _, row := range records {
		if row.ID == record.ID {
			seen = row
		}
	}

	require.NotNil(t, seen)
	require.NotNil(t, seen.Project)

	next := time.Now().Add(time.Hour)
	ran := time.Now()

	won, err := storage.Schedules.Claim(ctx, seen, next, &ran)
	require.NoError(t, err)
	require.True(t, won)

	// Another server holding the same stale view loses.
	won, err = storage.Schedules.Claim(ctx, seen, next, &ran)
	require.NoError(t, err)
	require.False(t, won)

	project, err := storage.Projects.Show(ctx, "demo")
	require.NoError(t, err)

	claimed, err := storage.Schedules.Show(ctx, project, record.ID)
	require.NoError(t, err)
	require.NotNil(t, claimed.LastRunAt)
	require.WithinDuration(t, next, *claimed.NextRunAt, time.Second)

	// An edit keeps the record of the last run.
	claimed.Name += " renamed"

	edited, err := storage.Schedules.Update(ctx, project, claimed)
	require.NoError(t, err)
	require.NotNil(t, edited.LastRunAt)
}

func TestSchedulesPlanAnUnplannedSchedule(t *testing.T) {
	ctx := context.Background()
	storage, _, record := newScheduleFixture(t)

	_, err := storage.Handle().NewUpdate().
		Model((*model.Schedule)(nil)).
		Set("active = ?", true).
		Set("next_run_at = NULL").
		Where("id = ?", record.ID).
		Exec(ctx)
	require.NoError(t, err)

	records, err := storage.Schedules.Due(ctx, time.Now(), 10)
	require.NoError(t, err)

	var seen *model.Schedule

	for _, row := range records {
		if row.ID == record.ID {
			seen = row
		}
	}

	require.NotNil(t, seen)
	require.Nil(t, seen.NextRunAt)

	won, err := storage.Schedules.Claim(ctx, seen, time.Now().Add(time.Hour), nil)
	require.NoError(t, err)
	require.True(t, won)
}

func TestSchedulesTriggerCreatesAnExecution(t *testing.T) {
	ctx := context.Background()
	storage, project, record := newScheduleFixture(t)

	execution, err := storage.Schedules.Trigger(ctx, record)
	require.NoError(t, err)
	require.NotEmpty(t, execution.ID)
	require.Equal(t, record.TemplateID, execution.TemplateID)

	found, err := storage.Executions.Show(ctx, project, execution.ID)
	require.NoError(t, err)
	require.Equal(t, model.ExecutionStatusWaiting, found.Status)
}
