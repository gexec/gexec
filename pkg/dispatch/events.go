package dispatch

import (
	"context"
	"encoding/json"
	"log/slog"

	"github.com/gexec/gexec/pkg/model"
)

const (
	// ExecutionEventStatus announces a status transition of an execution.
	ExecutionEventStatus = "status"

	// ExecutionEventOutput announces one new chunk of log output.
	ExecutionEventOutput = "output"
)

// ExecutionEvent is a change of an execution made visible to clients that
// follow it live, e.g. via the server-sent events stream of the API.
type ExecutionEvent struct {
	Type    string `json:"type"`
	Status  string `json:"status,omitempty"`
	ID      string `json:"id,omitempty"`
	Content string `json:"content,omitempty"`
}

// IsTerminal reports whether the event announces a final status, after which
// nothing further happens to the execution.
func (e ExecutionEvent) IsTerminal() bool {
	if e.Type != ExecutionEventStatus {
		return false
	}

	return IsTerminalStatus(model.ExecutionStatus(e.Status))
}

// IsTerminalStatus reports whether status is a final one.
func IsTerminalStatus(status model.ExecutionStatus) bool {
	switch status {
	case model.ExecutionStatusSuccess, model.ExecutionStatusFailure, model.ExecutionStatusStopped, model.ExecutionStatusRejected:
		return true
	default:
		return false
	}
}

func executionSubject(executionID string) string {
	return "execution." + executionID
}

// SubscribeExecution registers handler for every event published about an
// execution, on any server instance sharing the same broker, returning a
// function to stop receiving them. Events are notifications only, the
// database stays the source of truth, so callers are expected to load the
// current state themselves after subscribing.
func (h *Hub) SubscribeExecution(ctx context.Context, executionID string, handler func(ExecutionEvent)) (func() error, error) {
	return h.broker.Subscribe(ctx, executionSubject(executionID), func(payload []byte) {
		var event ExecutionEvent

		if err := json.Unmarshal(payload, &event); err != nil {
			return
		}

		handler(event)
	})
}

func (h *Hub) publishExecution(ctx context.Context, executionID string, event ExecutionEvent) {
	data, err := json.Marshal(event)

	if err != nil {
		return
	}

	if err := h.broker.Publish(ctx, executionSubject(executionID), data); err != nil {
		slog.Error(
			"Failed to publish execution event",
			slog.Any("error", err),
			slog.String("execution", executionID),
		)
	}
}

// recordStatus stores a status transition and announces it to followers. It
// reports whether the status actually changed, which it does not if the
// execution is already in a final state or already has that status.
func (h *Hub) recordStatus(ctx context.Context, executionID string, status model.ExecutionStatus) (bool, error) {
	changed, err := h.storage.Executions.TransitionStatus(ctx, executionID, status)

	if err != nil || !changed {
		return false, err
	}

	h.publishExecution(ctx, executionID, ExecutionEvent{
		Type:   ExecutionEventStatus,
		Status: string(status),
	})

	return true, nil
}
