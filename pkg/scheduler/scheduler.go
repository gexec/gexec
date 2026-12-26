package scheduler

import (
	"context"
	"log/slog"
	"time"

	"github.com/gexec/gexec/pkg/model"
	"github.com/gexec/gexec/pkg/store"
)

// batch limits how many due schedules a single tick works through.
const batch = 100

// Store defines what the scheduler needs from the database, which is
// provided by store.Schedules.
type Store interface {
	Due(ctx context.Context, now time.Time, limit int) ([]*model.Schedule, error)
	Claim(ctx context.Context, record *model.Schedule, next time.Time, ran *time.Time) (bool, error)
	Trigger(ctx context.Context, record *model.Schedule) (*model.Execution, error)
}

// Scheduler triggers executions for schedules at their planned time.
//
// The plan lives in the database (next_run_at of every schedule) instead of
// in memory or on the queue, which doesn't persist anything. Every server
// instance ticks, whichever wins the compare-and-swap on next_run_at of a
// due schedule triggers it, so no leader is needed and a run is never
// triggered twice. A server that was down simply finds the schedule due when
// it comes back.
type Scheduler struct {
	store    Store
	interval time.Duration
	catchup  time.Duration
	now      func() time.Time
}

// New builds a scheduler looking for due schedules every interval. A run that
// was missed is still triggered, once, if it is at most catchup old, anything
// older is skipped. Whatever is configured, runs less than two intervals late
// are always triggered, otherwise a regular delay of a tick would skip them.
func New(storage Store, interval, catchup time.Duration) *Scheduler {
	return &Scheduler{
		store:    storage,
		interval: interval,
		catchup:  catchup,
		now:      time.Now,
	}
}

func (s *Scheduler) grace() time.Duration {
	return max(s.catchup, 2*s.interval)
}

// Run ticks until the context is cancelled.
func (s *Scheduler) Run(ctx context.Context) {
	ticker := time.NewTicker(s.interval)
	defer ticker.Stop()

	for {
		if _, err := s.Tick(ctx); err != nil {
			slog.Error(
				"Failed to run scheduler",
				slog.Any("error", err),
			)
		}

		select {
		case <-ticker.C:
		case <-ctx.Done():
			return
		}
	}
}

// Tick handles all schedules that are due right now and returns how many
// executions it has triggered.
func (s *Scheduler) Tick(ctx context.Context) (int, error) {
	now := s.now().UTC()

	records, err := s.store.Due(ctx, now, batch)

	if err != nil {
		return 0, err
	}

	triggered := 0

	for _, record := range records {
		if s.handle(ctx, record, now) {
			triggered++
		}
	}

	return triggered, nil
}

func (s *Scheduler) handle(ctx context.Context, record *model.Schedule, now time.Time) bool {
	logger := slog.With(
		slog.String("schedule", record.ID),
		slog.String("project", record.ProjectID),
	)

	next, err := store.NextRun(record.Cron, now)

	if err != nil {
		logger.Error(
			"Failed to compute next run of schedule",
			slog.Any("error", err),
		)

		return false
	}

	// Nothing has been planned yet, e.g. for schedules from before the plan
	// was stored. There is nothing to catch up on, so just plan.
	if record.NextRunAt == nil {
		if _, err := s.store.Claim(ctx, record, next, nil); err != nil {
			logger.Error(
				"Failed to plan schedule",
				slog.Any("error", err),
			)
		}

		return false
	}

	// Many occurrences can be missed after a longer downtime, those are
	// caught up as one run, judged by the most recent of them.
	latest, err := store.PreviousRun(record.Cron, now)

	if err != nil || latest.Before(*record.NextRunAt) {
		latest = *record.NextRunAt
	}

	if late := now.Sub(latest); late > s.grace() {
		if _, err := s.store.Claim(ctx, record, next, nil); err != nil {
			logger.Error(
				"Failed to skip missed schedule",
				slog.Any("error", err),
			)

			return false
		}

		logger.Warn(
			"Skipped missed schedule beyond the catch-up timeframe",
			slog.Time("due", latest),
			slog.Duration("late", late),
			slog.Duration("catchup", s.grace()),
		)

		return false
	}

	won, err := s.store.Claim(ctx, record, next, &now)

	if err != nil {
		logger.Error(
			"Failed to claim schedule",
			slog.Any("error", err),
		)

		return false
	}

	if !won {
		return false
	}

	execution, err := s.store.Trigger(ctx, record)

	if err != nil {
		logger.Error(
			"Failed to trigger schedule",
			slog.Any("error", err),
		)
	}

	if execution == nil {
		return false
	}

	logger.Info(
		"Triggered schedule",
		slog.String("execution", execution.ID),
		slog.Time("due", latest),
	)

	return true
}
