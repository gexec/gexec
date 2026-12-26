package command

import (
	"context"
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/gexec/gexec/pkg/dispatch"
	"github.com/gexec/gexec/pkg/model"
)

const (
	// outboxMaxBytes bounds what a runner keeps for a server that cannot be
	// reached, so a chatty job does not exhaust its memory while the
	// connection is down.
	outboxMaxBytes = 32 << 20

	// outboxCoalesceBytes is how much output is put into one message, which
	// keeps the number of messages and database rows low for chatty jobs.
	outboxCoalesceBytes = 32 << 10
)

// outMsg is a message to the server that is kept until the server confirmed
// it.
type outMsg struct {
	seq         uint64
	typ         dispatch.MessageType
	executionID string
	payload     any

	// output carries the chunk of an output message, which is still
	// extended while the message was not sent yet.
	output *dispatch.JobOutputPayload

	// attempted is set once the message was handed to a connection, from then
	// on it is no longer changed, as the server may have processed it.
	attempted bool

	size int
}

// outbox is the ordered queue of messages from a runner to the server. A job
// only ever puts messages into it and never waits for the network, a
// connection takes them out, and keeps trying until the server confirmed
// them. This way a job survives any number of dropped connections.
type outbox struct {
	mu       sync.Mutex
	items    []*outMsg
	nextSeq  uint64
	bytes    int
	maxBytes int
	wake     chan struct{}
}

func newOutbox(maxBytes int) *outbox {
	return &outbox{
		nextSeq:  1,
		maxBytes: maxBytes,
		wake:     make(chan struct{}, 1),
	}
}

func (o *outbox) signal() {
	select {
	case o.wake <- struct{}{}:
	default:
	}
}

// push queues a message with a payload that is not output.
func (o *outbox) push(typ dispatch.MessageType, executionID string, payload any) {
	o.mu.Lock()
	o.append(&outMsg{typ: typ, executionID: executionID, payload: payload, size: 128})
	o.mu.Unlock()

	o.signal()
}

// pushOutput queues a chunk of job output. While the previous message is
// output of the same job that was not sent yet, e.g. because the server
// cannot be reached or the job is chatty, it is extended.
func (o *outbox) pushOutput(executionID, content string) {
	o.mu.Lock()

	if n := len(o.items); n > 0 {
		last := o.items[n-1]

		if last.output != nil && !last.attempted && last.output.ExecutionID == executionID && last.size < outboxCoalesceBytes {
			last.output.Content += content
			last.size += len(content)
			o.bytes += len(content)
			o.trim()
			o.mu.Unlock()

			o.signal()

			return
		}
	}

	chunk := &dispatch.JobOutputPayload{
		ID:          model.NewID(),
		ExecutionID: executionID,
		Content:     content,
	}

	o.append(&outMsg{typ: dispatch.MessageJobOutput, executionID: executionID, payload: chunk, output: chunk, size: 128 + len(content)})
	o.mu.Unlock()

	o.signal()
}

// append adds a message, the caller holds the lock.
func (o *outbox) append(m *outMsg) {
	m.seq = o.nextSeq
	o.nextSeq++

	o.items = append(o.items, m)
	o.bytes += m.size

	o.trim()
}

// trim drops the oldest output if more is queued than allowed, and leaves a
// note about it. Status messages are never dropped. The caller holds the lock.
func (o *outbox) trim() {
	if o.bytes <= o.maxBytes {
		return
	}

	target := o.maxBytes / 4 * 3
	dropped := 0
	kept := o.items[:0]

	for _, m := range o.items {
		if m.output != nil && o.bytes > target {
			o.bytes -= m.size
			dropped += len(m.output.Content)

			continue
		}

		kept = append(kept, m)
	}

	for i := len(kept); i < len(o.items); i++ {
		o.items[i] = nil
	}

	o.items = kept

	if dropped == 0 {
		return
	}

	// Attribute the note to the job the dropped output belonged to, which
	// is the one of the newest output left, if any.
	for i := len(o.items) - 1; i >= 0; i-- {
		if o.items[i].output != nil {
			note := &dispatch.JobOutputPayload{
				ID:          model.NewID(),
				ExecutionID: o.items[i].output.ExecutionID,
				Content:     fmt.Sprintf("\n[%d bytes of output were dropped, the server could not be reached for too long]\n", dropped),
			}

			m := &outMsg{typ: dispatch.MessageJobOutput, executionID: note.ExecutionID, payload: note, output: note, size: 128 + len(note.Content)}
			m.seq = o.nextSeq
			o.nextSeq++
			o.items = append(o.items, m)
			o.bytes += m.size

			return
		}
	}
}

// ack forgets everything up to and including seq.
func (o *outbox) ack(seq uint64) {
	o.mu.Lock()
	defer o.mu.Unlock()

	drop := 0

	for drop < len(o.items) && o.items[drop].seq <= seq {
		o.bytes -= o.items[drop].size
		o.items[drop] = nil
		drop++
	}

	o.items = o.items[drop:]
}

// next blocks until there is a message after cursor, which is returned as
// the encoded message, together with its sequence number. A connection starts
// with a cursor of zero, which sends everything not confirmed yet again.
func (o *outbox) next(ctx context.Context, cursor uint64) ([]byte, uint64, error) {
	for {
		o.mu.Lock()

		// The messages are ordered by their sequence number.
		if i := sort.Search(len(o.items), func(i int) bool { return o.items[i].seq > cursor }); i < len(o.items) {
			m := o.items[i]
			m.attempted = true

			data, err := dispatch.EncodeSeq(m.typ, m.seq, m.payload)

			o.mu.Unlock()

			return data, m.seq, err
		}

		o.mu.Unlock()

		select {
		case <-ctx.Done():
			return nil, 0, ctx.Err()
		case <-o.wake:
		}
	}
}

// executions returns the jobs that have messages not confirmed yet.
func (o *outbox) executions() []string {
	o.mu.Lock()
	defer o.mu.Unlock()

	seen := make(map[string]struct{})
	ids := make([]string, 0)

	for _, m := range o.items {
		if _, ok := seen[m.executionID]; ok || m.executionID == "" {
			continue
		}

		seen[m.executionID] = struct{}{}
		ids = append(ids, m.executionID)
	}

	return ids
}

// len returns the number of messages not confirmed yet.
func (o *outbox) len() int {
	o.mu.Lock()
	defer o.mu.Unlock()

	return len(o.items)
}

// drained waits until everything was confirmed, or the timeout passed, and
// reports whether it was.
func (o *outbox) drained(timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)

	for time.Now().Before(deadline) {
		if o.len() == 0 {
			return true
		}

		time.Sleep(25 * time.Millisecond)
	}

	return o.len() == 0
}
