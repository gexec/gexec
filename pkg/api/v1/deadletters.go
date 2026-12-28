package v1

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"sort"

	"github.com/gexec/gexec/pkg/queue"
	"github.com/go-chi/render"
)

// maxDeadLetters bounds how many dead letters one listing reads, the queue
// keeps the jobs of a few weeks at most and is meant to stay close to empty.
const maxDeadLetters = 10000

// DeadLetterQueue is the part of the broker the dead letter endpoints use.
type DeadLetterQueue interface {
	DeadLetters(ctx context.Context, limit int, cursor uint64) ([]queue.DeadLetter, uint64, error)
	RetryDead(ctx context.Context, sequence uint64) error
	DiscardDead(ctx context.Context, sequence uint64) error
}

// ListDeadLetters implements the v1.ServerInterface.
func (a *API) ListDeadLetters(w http.ResponseWriter, r *http.Request, params ListDeadLettersParams) {
	ctx := r.Context()

	_, limit, offset, _ := toPageParams(nil, params.Limit, params.Offset, nil)

	all := []queue.DeadLetter{}
	cursor := uint64(0)

	for len(all) < maxDeadLetters {
		page, next, err := a.jobs.DeadLetters(ctx, 500, cursor)

		if err != nil {
			slog.Error(
				"Failed to load dead letters",
				slog.Any("error", err),
				slog.String("action", "ListDeadLetters"),
			)

			a.RenderNotify(w, r, Notification{
				Message: ToPtr("Failed to load dead letters"),
				Status:  ToPtr(http.StatusInternalServerError),
			})

			return
		}

		all = append(all, page...)

		if next == 0 {
			break
		}

		cursor = next
	}

	descending := params.Order != nil && FromPtr(params.Order) == ListDeadLettersParamsOrderDesc

	sort.SliceStable(all, func(i, j int) bool {
		if descending {
			return all[i].FailedAt.After(all[j].FailedAt)
		}

		return all[i].FailedAt.Before(all[j].FailedAt)
	})

	total := int64(len(all))
	start := min(offset, total)
	end := min(start+limit, total)

	payload := make([]DeadLetter, 0, end-start)

	for _, record := range all[start:end] {
		payload = append(payload, convertDeadLetter(record))
	}

	render.JSON(w, r, DeadLettersResponse{
		Total:       total,
		Limit:       limit,
		Offset:      offset,
		DeadLetters: payload,
	})
}

// RetryDeadLetter implements the v1.ServerInterface.
func (a *API) RetryDeadLetter(w http.ResponseWriter, r *http.Request, sequence DeadLetterParam) {
	err := a.jobs.RetryDead(r.Context(), uint64(sequence))

	a.settleDeadLetter(w, r, err, "RetryDeadLetter", sequence, "Successfully queued dead letter again", "Failed to retry dead letter")
}

// DiscardDeadLetter implements the v1.ServerInterface.
func (a *API) DiscardDeadLetter(w http.ResponseWriter, r *http.Request, sequence DeadLetterParam) {
	err := a.jobs.DiscardDead(r.Context(), uint64(sequence))

	a.settleDeadLetter(w, r, err, "DiscardDeadLetter", sequence, "Successfully discarded dead letter", "Failed to discard dead letter")
}

func (a *API) settleDeadLetter(w http.ResponseWriter, r *http.Request, err error, action string, sequence DeadLetterParam, success, failure string) {
	if err != nil {
		if errors.Is(err, queue.ErrDeadLetterNotFound) {
			a.RenderNotify(w, r, Notification{
				Message: ToPtr("Failed to find dead letter"),
				Status:  ToPtr(http.StatusNotFound),
			})

			return
		}

		slog.Error(
			failure,
			slog.Any("error", err),
			slog.String("action", action),
			slog.Int64("sequence", sequence),
		)

		a.RenderNotify(w, r, Notification{
			Message: ToPtr(failure),
			Status:  ToPtr(http.StatusInternalServerError),
		})

		return
	}

	a.RenderNotify(w, r, Notification{
		Message: ToPtr(success),
		Status:  ToPtr(http.StatusOK),
	})
}

// convertDeadLetter maps a dead letter of the queue, which has no payload, to
// the API.
func convertDeadLetter(record queue.DeadLetter) DeadLetter {
	result := DeadLetter{
		Sequence: int64(record.Sequence),
		Queue:    record.Queue,
		Error:    record.Error,
		Attempts: record.Attempts,
		FailedAt: record.FailedAt,
		Size:     int64(record.Size),
	}

	if record.TraceID != "" {
		result.TraceID = ToPtr(record.TraceID)
	}

	if record.MessageID != "" {
		result.MessageID = ToPtr(record.MessageID)
	}

	return result
}
