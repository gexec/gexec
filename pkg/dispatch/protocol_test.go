package dispatch

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/gexec/gexec/pkg/config"
	"github.com/gexec/gexec/pkg/metrics"
	"github.com/gexec/gexec/pkg/model"
	"github.com/gexec/gexec/pkg/queue"
	"github.com/stretchr/testify/require"
)

func TestEncodeRoundTrip(t *testing.T) {
	raw, err := Encode(MessageType("job.cancel"), JobCancelPayload{ExecutionID: "e1"})
	require.NoError(t, err)

	var env Envelope
	require.NoError(t, json.Unmarshal(raw, &env))
	require.Equal(t, MessageType("job.cancel"), env.Type)

	var payload JobCancelPayload
	require.NoError(t, json.Unmarshal(env.Payload, &payload))
	require.Equal(t, "e1", payload.ExecutionID)
}

func TestEncodeUnmarshalableFails(t *testing.T) {
	_, err := Encode(MessageType("x"), make(chan int))
	require.Error(t, err)
}

func TestExecutionEventsRoundTripOverTheBroker(t *testing.T) {
	broker, err := queue.New(config.Queue{})
	require.NoError(t, err)
	t.Cleanup(func() { _ = broker.Close() })

	hub := NewHub(broker, metrics.New())
	ctx := context.Background()

	got := make(chan ExecutionEvent, 2)

	unsub, err := hub.SubscribeExecution(ctx, "exec1", func(e ExecutionEvent) { got <- e })
	require.NoError(t, err)
	t.Cleanup(func() { _ = unsub() })

	other := make(chan ExecutionEvent, 1)

	unsubOther, err := hub.SubscribeExecution(ctx, "exec2", func(e ExecutionEvent) { other <- e })
	require.NoError(t, err)
	t.Cleanup(func() { _ = unsubOther() })

	hub.publishExecution(ctx, "exec1", ExecutionEvent{Type: ExecutionEventOutput, ID: "o1", Content: "hi\n"})
	hub.publishExecution(ctx, "exec1", ExecutionEvent{Type: ExecutionEventStatus, Status: "success"})

	first := waitEvent(t, got)
	require.Equal(t, ExecutionEvent{Type: ExecutionEventOutput, ID: "o1", Content: "hi\n"}, first)
	require.False(t, first.IsTerminal())

	second := waitEvent(t, got)
	require.Equal(t, "success", second.Status)
	require.True(t, second.IsTerminal())

	select {
	case e := <-other:
		t.Fatalf("event for another execution leaked: %+v", e)
	case <-time.After(100 * time.Millisecond):
	}
}

func TestIsTerminalStatus(t *testing.T) {
	for _, status := range []model.ExecutionStatus{model.ExecutionStatusSuccess, model.ExecutionStatusFailure, model.ExecutionStatusStopped, model.ExecutionStatusRejected} {
		require.True(t, IsTerminalStatus(status), status)
	}

	for _, status := range []model.ExecutionStatus{model.ExecutionStatusWaiting, model.ExecutionStatusStarting, model.ExecutionStatusRunning, model.ExecutionStatusStopping} {
		require.False(t, IsTerminalStatus(status), status)
	}
}

func waitEvent(t *testing.T, ch <-chan ExecutionEvent) ExecutionEvent {
	t.Helper()

	select {
	case e := <-ch:
		return e
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for event")

		return ExecutionEvent{}
	}
}
