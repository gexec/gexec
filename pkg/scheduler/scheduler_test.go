package scheduler

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/gexec/gexec/pkg/model"
	"github.com/stretchr/testify/require"
)

type claim struct {
	next time.Time
	ran  *time.Time
}

type fakeStore struct {
	due      []*model.Schedule
	claims   []claim
	lose     bool
	triggers int
	failures bool
}

func (f *fakeStore) Due(context.Context, time.Time, int) ([]*model.Schedule, error) {
	return f.due, nil
}

func (f *fakeStore) Claim(_ context.Context, _ *model.Schedule, next time.Time, ran *time.Time) (bool, error) {
	f.claims = append(f.claims, claim{next: next, ran: ran})

	return !f.lose, nil
}

func (f *fakeStore) Trigger(_ context.Context, record *model.Schedule) (*model.Execution, error) {
	f.triggers++

	if f.failures {
		return nil, errors.New("database is gone")
	}

	return &model.Execution{ID: "execution", TemplateID: record.TemplateID}, nil
}

var now = time.Date(2026, 10, 30, 12, 0, 20, 0, time.UTC)

func run(t *testing.T, catchup time.Duration, cron string, planned *time.Time, fake *fakeStore) int {
	t.Helper()

	fake.due = []*model.Schedule{{ID: "schedule", ProjectID: "project", Cron: cron, Active: true, NextRunAt: planned}}

	sched := New(fake, 15*time.Second, catchup)
	sched.now = func() time.Time { return now }

	triggered, err := sched.Tick(context.Background())
	require.NoError(t, err)

	return triggered
}

func at(minute, second int) *time.Time {
	value := time.Date(2026, 10, 30, 12, minute, second, 0, time.UTC)

	return &value
}

func TestPlansSchedulesWithoutPlan(t *testing.T) {
	fake := &fakeStore{}

	require.Zero(t, run(t, time.Hour, "* * * * *", nil, fake))
	require.Zero(t, fake.triggers)
	require.Len(t, fake.claims, 1)
	require.Equal(t, *at(1, 0), fake.claims[0].next)
	require.Nil(t, fake.claims[0].ran)
}

func TestTriggersARunThatIsJustDue(t *testing.T) {
	fake := &fakeStore{}

	// Even without any catch-up, the regular delay of a tick must not skip
	// a run.
	require.Equal(t, 1, run(t, 0, "* * * * *", at(0, 0), fake))
	require.Equal(t, 1, fake.triggers)
	require.Len(t, fake.claims, 1)
	require.Equal(t, *at(1, 0), fake.claims[0].next)
	require.Equal(t, now, *fake.claims[0].ran)
}

func TestCatchesUpMissedRunsAsOneRun(t *testing.T) {
	fake := &fakeStore{}

	// Planned for 11:50, so ten occurrences were missed, the latest of them
	// 20 seconds ago.
	planned := time.Date(2026, 10, 30, 11, 50, 0, 0, time.UTC)

	require.Equal(t, 1, run(t, 15*time.Minute, "* * * * *", &planned, fake))
	require.Equal(t, 1, fake.triggers)
	require.Equal(t, *at(1, 0), fake.claims[0].next)
}

func TestSkipsRunsBeyondTheCatchupTimeframe(t *testing.T) {
	fake := &fakeStore{}

	planned := time.Date(2026, 10, 30, 2, 0, 0, 0, time.UTC)

	require.Zero(t, run(t, 10*time.Minute, "0 2 * * *", &planned, fake))
	require.Zero(t, fake.triggers)
	require.Len(t, fake.claims, 1)
	require.Nil(t, fake.claims[0].ran, "a skipped run must not count as run")
	require.Equal(t, time.Date(2026, 10, 31, 2, 0, 0, 0, time.UTC), fake.claims[0].next)
}

func TestCatchupReachesBackExactlyAsFarAsConfigured(t *testing.T) {
	planned := time.Date(2026, 10, 30, 11, 55, 0, 0, time.UTC)

	// Five minutes and 20 seconds late.
	require.Equal(t, 1, run(t, 6*time.Minute, "55 11 * * *", &planned, &fakeStore{}))
	require.Zero(t, run(t, 5*time.Minute, "55 11 * * *", &planned, &fakeStore{}))
}

func TestDoesNotTriggerWhenAnotherServerWon(t *testing.T) {
	fake := &fakeStore{lose: true}

	require.Zero(t, run(t, time.Hour, "* * * * *", at(0, 0), fake))
	require.Zero(t, fake.triggers)
}

func TestFailedTriggerIsNotCounted(t *testing.T) {
	fake := &fakeStore{failures: true}

	require.Zero(t, run(t, time.Hour, "* * * * *", at(0, 0), fake))
	require.Equal(t, 1, fake.triggers)
}

func TestInvalidCronIsLeftAlone(t *testing.T) {
	fake := &fakeStore{}

	require.Zero(t, run(t, time.Hour, "not a cron", at(0, 0), fake))
	require.Empty(t, fake.claims)
	require.Zero(t, fake.triggers)
}
