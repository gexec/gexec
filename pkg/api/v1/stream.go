package v1

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/gexec/gexec/pkg/dispatch"
	"github.com/gexec/gexec/pkg/middleware/current"
)

const (
	// streamKeepalive keeps idle connections open through proxies.
	streamKeepalive = 15 * time.Second

	// streamMaxAge bounds a single stream, so a permission change gets
	// enforced at the next connect at the latest. Clients reconnect and are
	// served the full state again.
	streamMaxAge = 30 * time.Minute
)

// ExecutionStream provides live events about executions.
type ExecutionStream interface {
	SubscribeExecution(ctx context.Context, executionID string, handler func(dispatch.ExecutionEvent)) (func() error, error)
}

// StreamProjectExecution implements the v1.ServerInterface.
//
// The request already passed authentication and the project permission
// check like any other endpoint, the stream just hands out what the regular
// output endpoint would, so following an execution never exposes more than
// polling it does.
func (a *API) StreamProjectExecution(w http.ResponseWriter, r *http.Request, _ ProjectID, _ ExecutionID) {
	ctx := r.Context()
	project := a.ProjectFromContext(ctx)
	record := a.ProjectExecutionFromContext(ctx)

	rc := http.NewResponseController(w)

	// The server applies read and write deadlines to every connection, which
	// would cut the stream after a few seconds.
	_ = rc.SetReadDeadline(time.Time{})
	_ = rc.SetWriteDeadline(time.Time{})

	events := make(chan dispatch.ExecutionEvent, 256)
	overflow := make(chan struct{})

	// Subscribe before reading the stored state, so nothing that happens in
	// between gets lost, duplicates are dropped by output id below.
	unsubscribe, err := a.stream.SubscribeExecution(ctx, record.ID, func(event dispatch.ExecutionEvent) {
		select {
		case events <- event:
		default:
			select {
			case <-overflow:
			default:
				close(overflow)
			}
		}
	})

	if err != nil {
		slog.Error(
			"Failed to subscribe to execution",
			slog.Any("error", err),
			slog.String("project", project.ID),
			slog.String("execution", record.ID),
			slog.String("action", "StreamProjectExecution"),
		)

		a.RenderNotify(w, r, Notification{
			Message: ToPtr("Failed to follow execution"),
			Status:  ToPtr(http.StatusInternalServerError),
		})

		return
	}

	defer func() { _ = unsubscribe() }()

	execution, err := a.storage.WithPrincipal(
		current.GetUser(ctx),
	).Executions.Show(ctx, project, record.ID)

	if err != nil {
		a.RenderNotify(w, r, Notification{
			Message: ToPtr("Failed to load execution"),
			Status:  ToPtr(http.StatusInternalServerError),
		})

		return
	}

	outputs, err := a.storage.Executions.Outputs(ctx, project, execution)

	if err != nil {
		a.RenderNotify(w, r, Notification{
			Message: ToPtr("Failed to load output"),
			Status:  ToPtr(http.StatusInternalServerError),
		})

		return
	}

	header := w.Header()
	header.Set("Content-Type", "text/event-stream")
	header.Set("Cache-Control", "no-cache")
	header.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)

	send := func(name string, data any) bool {
		payload, err := json.Marshal(data)

		if err != nil {
			return false
		}

		if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", name, payload); err != nil {
			return false
		}

		return rc.Flush() == nil
	}

	seen := make(map[string]struct{}, len(outputs))

	for _, output := range outputs {
		seen[output.ID] = struct{}{}

		if !send(dispatch.ExecutionEventOutput, dispatch.ExecutionEvent{
			Type:    dispatch.ExecutionEventOutput,
			ID:      output.ID,
			Content: output.Content,
		}) {
			return
		}
	}

	if !send(dispatch.ExecutionEventStatus, dispatch.ExecutionEvent{
		Type:   dispatch.ExecutionEventStatus,
		Status: string(execution.Status),
	}) {
		return
	}

	if dispatch.IsTerminalStatus(execution.Status) {
		send("done", struct{}{})

		return
	}

	keepalive := time.NewTicker(streamKeepalive)
	defer keepalive.Stop()

	expire := time.NewTimer(streamMaxAge)
	defer expire.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-expire.C:
			return
		case <-overflow:
			// A slow client missed events; ending the stream makes it
			// reconnect and resynchronize from the stored state.
			return
		case <-keepalive.C:
			if _, err := fmt.Fprint(w, ": keepalive\n\n"); err != nil || rc.Flush() != nil {
				return
			}
		case event := <-events:
			if event.Type == dispatch.ExecutionEventOutput {
				if _, ok := seen[event.ID]; ok {
					continue
				}

				seen[event.ID] = struct{}{}
			}

			if !send(event.Type, event) {
				return
			}

			if event.IsTerminal() {
				send("done", struct{}{})

				return
			}
		}
	}
}
