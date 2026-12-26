package command

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/gexec/gexec/pkg/dispatch"
	"github.com/stretchr/testify/require"
)

func decode(t *testing.T, data []byte) dispatch.Envelope {
	t.Helper()

	var envelope dispatch.Envelope

	require.NoError(t, json.Unmarshal(data, &envelope))

	return envelope
}

func next(t *testing.T, o *outbox, cursor uint64) (dispatch.Envelope, uint64) {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	data, seq, err := o.next(ctx, cursor)
	require.NoError(t, err)

	return decode(t, data), seq
}

func TestOutboxNumbersMessagesInOrder(t *testing.T) {
	o := newOutbox(1 << 20)

	o.push(dispatch.MessageJobAck, "e1", struct{}{})
	o.push(dispatch.MessageJobStatus, "e1", dispatch.JobStatusPayload{ExecutionID: "e1", Status: "running"})

	first, cursor := next(t, o, 0)
	second, _ := next(t, o, cursor)

	require.Equal(t, dispatch.MessageJobAck, first.Type)
	require.Equal(t, uint64(1), first.Seq)
	require.Equal(t, dispatch.MessageJobStatus, second.Type)
	require.Equal(t, uint64(2), second.Seq)
}

func TestOutboxResendsUnconfirmedMessagesToANewConnection(t *testing.T) {
	o := newOutbox(1 << 20)

	o.push(dispatch.MessageJobAck, "e1", struct{}{})
	o.push(dispatch.MessageJobStatus, "e1", dispatch.JobStatusPayload{Status: "running"})

	// The first connection sent both, but only the first was confirmed.
	_, c1 := next(t, o, 0)
	_, c2 := next(t, o, c1)
	require.Equal(t, uint64(2), c2)

	o.ack(1)

	// A new connection starts at zero and gets what is left.
	again, _ := next(t, o, 0)

	require.Equal(t, uint64(2), again.Seq)
	require.Equal(t, dispatch.MessageJobStatus, again.Type)
}

func TestOutboxAckForgetsConfirmedMessages(t *testing.T) {
	o := newOutbox(1 << 20)

	for range 5 {
		o.push(dispatch.MessageJobAck, "e1", struct{}{})
	}

	o.ack(3)
	require.Equal(t, 2, o.len())

	o.ack(100)
	require.Equal(t, 0, o.len())
	require.Equal(t, 0, o.bytes)
}

func TestOutboxNextWaitsForNewMessages(t *testing.T) {
	o := newOutbox(1 << 20)

	got := make(chan dispatch.Envelope, 1)

	go func() {
		envelope, _ := next(t, o, 0)
		got <- envelope
	}()

	time.Sleep(50 * time.Millisecond)
	o.push(dispatch.MessageJobAck, "e1", struct{}{})

	select {
	case envelope := <-got:
		require.Equal(t, dispatch.MessageJobAck, envelope.Type)
	case <-time.After(2 * time.Second):
		t.Fatal("next did not wake up for a new message")
	}
}

func TestOutboxNextStopsWithTheContext(t *testing.T) {
	o := newOutbox(1 << 20)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, _, err := o.next(ctx, 0)

	require.ErrorIs(t, err, context.Canceled)
}

func TestOutboxCoalescesOutputThatWasNotSentYet(t *testing.T) {
	o := newOutbox(1 << 20)

	o.pushOutput("e1", "one\n")
	o.pushOutput("e1", "two\n")
	o.pushOutput("e1", "three\n")

	require.Equal(t, 1, o.len())

	envelope, _ := next(t, o, 0)

	var chunk dispatch.JobOutputPayload

	require.NoError(t, json.Unmarshal(envelope.Payload, &chunk))
	require.Equal(t, "one\ntwo\nthree\n", chunk.Content)
	require.NotEmpty(t, chunk.ID)
	require.Equal(t, "e1", chunk.ExecutionID)
}

func TestOutboxNeverChangesOutputThatWasSentBefore(t *testing.T) {
	// The server may have stored the message already, so a repeat has to be
	// byte for byte the same, new output goes into a message of its own.
	o := newOutbox(1 << 20)

	o.pushOutput("e1", "one\n")
	first, cursor := next(t, o, 0)

	o.pushOutput("e1", "two\n")

	require.Equal(t, 2, o.len())

	var a, b dispatch.JobOutputPayload

	require.NoError(t, json.Unmarshal(first.Payload, &a))

	second, _ := next(t, o, cursor)
	require.NoError(t, json.Unmarshal(second.Payload, &b))

	require.Equal(t, "one\n", a.Content)
	require.Equal(t, "two\n", b.Content)
	require.NotEqual(t, a.ID, b.ID)
}

func TestOutboxKeepsOutputOfDifferentJobsApart(t *testing.T) {
	o := newOutbox(1 << 20)

	o.pushOutput("e1", "a\n")
	o.pushOutput("e2", "b\n")

	require.Equal(t, 2, o.len())
}

func TestOutboxDoesNotCoalesceBeyondTheLimit(t *testing.T) {
	o := newOutbox(1 << 30)

	big := strings.Repeat("x", outboxCoalesceBytes)

	o.pushOutput("e1", big)
	o.pushOutput("e1", "more\n")

	require.Equal(t, 2, o.len())
}

func TestOutboxDropsOldOutputButNeverStatusWhenFull(t *testing.T) {
	o := newOutbox(10_000)

	o.push(dispatch.MessageJobStatus, "e1", dispatch.JobStatusPayload{ExecutionID: "e1", Status: "running"})

	for range 200 {
		// Sent once, so that every line is a message of its own.
		o.pushOutput("e1", strings.Repeat("y", 400))
		_, _ = next(t, o, o.nextSeq-2)
	}

	o.push(dispatch.MessageJobStatus, "e1", dispatch.JobStatusPayload{ExecutionID: "e1", Status: "success"})

	require.LessOrEqual(t, o.bytes, 10_000+1_000)

	statuses := 0
	notes := 0

	for _, m := range o.items {
		if m.typ == dispatch.MessageJobStatus {
			statuses++
		}

		if m.output != nil && strings.Contains(m.output.Content, "were dropped") {
			notes++
		}
	}

	require.Equal(t, 2, statuses, "status messages are never dropped")
	require.Positive(t, notes, "the loss is announced in the output")
}

func TestOutboxListsTheJobsWithPendingMessages(t *testing.T) {
	o := newOutbox(1 << 20)

	o.push(dispatch.MessageJobAck, "e2", struct{}{})
	o.pushOutput("e1", "x")
	o.push(dispatch.MessageJobStatus, "e2", struct{}{})

	require.ElementsMatch(t, []string{"e1", "e2"}, o.executions())

	o.ack(100)

	require.Empty(t, o.executions())
}

func TestOutboxDrained(t *testing.T) {
	o := newOutbox(1 << 20)

	require.True(t, o.drained(10*time.Millisecond))

	o.push(dispatch.MessageJobAck, "e1", struct{}{})

	require.False(t, o.drained(60*time.Millisecond))

	go func() {
		time.Sleep(40 * time.Millisecond)
		o.ack(1)
	}()

	require.True(t, o.drained(2*time.Second))
}
