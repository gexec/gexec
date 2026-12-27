package command

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/cenkalti/backoff/v7"
	"github.com/coder/websocket"
	"github.com/gexec/gexec/pkg/dispatch"
	"github.com/gexec/gexec/pkg/executor"
	"github.com/gexec/gexec/pkg/model"
	"github.com/gexec/gexec/pkg/sandbox"
	"github.com/gexec/gexec/pkg/tracing"
	"go.opentelemetry.io/otel/attribute"
)

const (
	dialTimeout = 15 * time.Second

	// stableAfter is how long a connection has to last to count as working,
	// from then on reconnecting starts with short delays again.
	stableAfter = 30 * time.Second

	// shutdownJobGrace is how long jobs get to wind down and report on a
	// shutdown, shutdownFlushGrace how long the server gets to take it all.
	shutdownJobGrace   = 15 * time.Second
	shutdownFlushGrace = 5 * time.Second
)

// client keeps a runner connected to the server and runs the jobs it
// receives. Jobs do not depend on the connection: they report into the
// outbox, whatever the state of the network is, and the connection delivers
// from there, again and again, until the server confirmed it. The connection
// itself is recreated forever, with backoff, however long the server stays
// away.
type client struct {
	server  string
	token   string
	box     sandbox.Sandbox
	session string
	out     *outbox

	pingInterval   time.Duration
	pingTimeout    time.Duration
	initialBackoff time.Duration
	maxBackoff     time.Duration

	jobBase context.Context

	mu   sync.Mutex
	jobs map[string]context.CancelFunc
	wg   sync.WaitGroup
}

func newClient(server, token string, box sandbox.Sandbox) *client {
	return &client{
		server:         server,
		token:          token,
		box:            box,
		session:        model.NewID(),
		out:            newOutbox(outboxMaxBytes),
		pingInterval:   dispatch.PingInterval,
		pingTimeout:    dispatch.PingTimeout,
		initialBackoff: time.Second,
		maxBackoff:     30 * time.Second,
		jobs:           make(map[string]context.CancelFunc),
	}
}

// run serves until ctx is cancelled, then gives running jobs the chance to
// report how they ended before it returns.
func (c *client) run(ctx context.Context) {
	c.jobBase = ctx

	connCtx, stop := context.WithCancel(context.WithoutCancel(ctx))
	done := make(chan struct{})

	go func() {
		defer close(done)

		c.connectLoop(connCtx)
	}()

	<-ctx.Done()

	slog.Info("Shutting down, waiting for running jobs to report")

	if !waitTimeout(&c.wg, shutdownJobGrace) {
		slog.Warn("Some jobs did not stop in time")
	}

	if !c.out.drained(shutdownFlushGrace) {
		slog.Warn(
			"Not everything could be delivered to the server",
			slog.Int("messages", c.out.len()),
		)
	}

	stop()
	<-done
}

func waitTimeout(wg *sync.WaitGroup, timeout time.Duration) bool {
	done := make(chan struct{})

	go func() {
		wg.Wait()
		close(done)
	}()

	select {
	case <-done:
		return true
	case <-time.After(timeout):
		return false
	}
}

// connectLoop connects, and reconnects whenever the connection ends, for as
// long as ctx lives. It never gives up: a server that is away for a minute or
// for a week is the same, the runner is there when it returns.
func (c *client) connectLoop(ctx context.Context) {
	bo := backoff.NewExponentialBackOff()
	bo.InitialInterval = c.initialBackoff
	bo.MaxInterval = c.maxBackoff

	for ctx.Err() == nil {
		started := time.Now()
		connected := false

		err := c.connectOnce(ctx, &connected)

		if ctx.Err() != nil {
			return
		}

		if time.Since(started) > stableAfter {
			bo.Reset()
		}

		delay := bo.NextBackOff()

		if delay <= 0 {
			delay = c.maxBackoff
		}

		message := "Failed to connect to server"

		if connected {
			message = "Lost connection to server"
		}

		slog.Warn(
			message,
			slog.Any("error", err),
			slog.Duration("retry", delay.Round(time.Millisecond)),
		)

		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
	}
}

// connectOnce opens one connection and serves it until it ends, returning why.
func (c *client) connectOnce(ctx context.Context, connected *bool) error {
	conn, err := c.dial(ctx)

	if err != nil {
		return err
	}

	conn.SetReadLimit(dispatch.MaxMessageSize)

	connCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	jobs := c.activeJobs()

	hello, err := dispatch.Encode(dispatch.MessageRunnerHello, dispatch.HelloPayload{
		Session: c.session,
		Jobs:    jobs,
	})

	if err != nil {
		_ = conn.CloseNow()

		return err
	}

	if err := writeWithTimeout(connCtx, conn, hello); err != nil {
		_ = conn.CloseNow()

		return fmt.Errorf("failed to introduce to server: %w", err)
	}

	*connected = true

	slog.Info(
		"Connected to server",
		slog.Int("jobs", len(jobs)),
		slog.Int("pending", c.out.len()),
	)

	results := make(chan error, 3)

	go func() { results <- c.readLoop(connCtx, conn) }()
	go func() { results <- c.writeLoop(connCtx, conn) }()
	go func() { results <- c.pingLoop(connCtx, conn) }()

	err = <-results

	cancel()

	if ctx.Err() != nil {
		_ = conn.Close(websocket.StatusNormalClosure, "")
	} else {
		_ = conn.CloseNow()
	}

	// Wait for the other loops to finish, their errors follow from the first
	// one, so they are only of interest when debugging.
	for range 2 {
		if loopErr := <-results; loopErr != nil {
			slog.Debug(
				"Connection loop ended",
				slog.Any("error", loopErr),
			)
		}
	}

	return err
}

// dial opens one websocket connection to the server, authenticated with this
// runner's token.
func (c *client) dial(ctx context.Context) (*websocket.Conn, error) {
	target := strings.TrimSuffix(c.server, "/") + "/runners/connect"
	target = strings.Replace(target, "http://", "ws://", 1)
	target = strings.Replace(target, "https://", "wss://", 1)

	header := http.Header{}
	header.Set("Authorization", "Bearer "+c.token)

	dialCtx, cancel := context.WithTimeout(ctx, dialTimeout)
	defer cancel()

	conn, resp, err := websocket.Dial(dialCtx, target, &websocket.DialOptions{
		HTTPHeader: header,
	})

	if err != nil {
		if resp != nil && resp.StatusCode == http.StatusUnauthorized {
			return nil, fmt.Errorf("failed to dial server, the runner token was rejected: %w", err)
		}

		return nil, fmt.Errorf("failed to dial server: %w", err)
	}

	return conn, nil
}

func writeWithTimeout(ctx context.Context, conn *websocket.Conn, data []byte) error {
	ctx, cancel := context.WithTimeout(ctx, dispatch.WriteTimeout)
	defer cancel()

	return conn.Write(ctx, websocket.MessageText, data)
}

// activeJobs lists the jobs the server has to know about: those still
// running, and those that ended but whose last report is not confirmed yet.
func (c *client) activeJobs() []string {
	seen := make(map[string]struct{})

	c.mu.Lock()
	for id := range c.jobs {
		seen[id] = struct{}{}
	}
	c.mu.Unlock()

	for _, id := range c.out.executions() {
		seen[id] = struct{}{}
	}

	ids := make([]string, 0, len(seen))

	for id := range seen {
		ids = append(ids, id)
	}

	sort.Strings(ids)

	return ids
}

// writeLoop delivers the outbox, beginning with everything the server has not
// confirmed yet.
func (c *client) writeLoop(ctx context.Context, conn *websocket.Conn) error {
	var cursor uint64

	for {
		data, seq, err := c.out.next(ctx, cursor)

		if err != nil {
			return err
		}

		if err := writeWithTimeout(ctx, conn, data); err != nil {
			return fmt.Errorf("failed to send to server: %w", err)
		}

		cursor = seq
	}
}

// pingLoop checks that the server still answers, which reveals a connection
// that died without anyone noticing, e.g. through a NAT that forgot it.
func (c *client) pingLoop(ctx context.Context, conn *websocket.Conn) error {
	ticker := time.NewTicker(c.pingInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}

		pingCtx, cancel := context.WithTimeout(ctx, c.pingTimeout)
		err := conn.Ping(pingCtx)
		cancel()

		if err != nil {
			return fmt.Errorf("server did not answer a ping: %w", err)
		}
	}
}

// readLoop handles what the server sends until the connection ends.
func (c *client) readLoop(ctx context.Context, conn *websocket.Conn) error {
	for {
		_, data, err := conn.Read(ctx)

		if err != nil {
			return err
		}

		var envelope dispatch.Envelope

		if err := json.Unmarshal(data, &envelope); err != nil {
			slog.Error(
				"Failed to decode server message",
				slog.Any("error", err),
			)

			continue
		}

		switch envelope.Type {
		case dispatch.MessageJobAssign:
			var payload dispatch.JobAssignPayload

			if err := json.Unmarshal(envelope.Payload, &payload); err != nil {
				slog.Error(
					"Failed to decode job assignment",
					slog.Any("error", err),
				)

				continue
			}

			c.startJob(payload)
		case dispatch.MessageJobCancel:
			var payload dispatch.JobCancelPayload

			if err := json.Unmarshal(envelope.Payload, &payload); err != nil {
				slog.Error(
					"Failed to decode cancel request",
					slog.Any("error", err),
				)

				continue
			}

			c.cancelJob(payload.ExecutionID)
		case dispatch.MessageSeqAck:
			var payload dispatch.SeqAckPayload

			if err := json.Unmarshal(envelope.Payload, &payload); err != nil {
				continue
			}

			c.out.ack(payload.Seq)
		case dispatch.MessageJobAck, dispatch.MessageJobStatus, dispatch.MessageJobOutput, dispatch.MessageRunnerHello:
			// runner -> server only, the server should never send these.
		}
	}
}

// startJob runs a job in the background. A job that is already running is
// left alone, the server may repeat an assignment.
func (c *client) startJob(payload dispatch.JobAssignPayload) {
	c.mu.Lock()

	if _, ok := c.jobs[payload.ExecutionID]; ok {
		c.mu.Unlock()

		slog.Warn(
			"Ignoring a repeated job assignment",
			slog.String("execution", payload.ExecutionID),
		)

		return
	}

	jobCtx, cancel := context.WithCancel(c.jobBase)
	c.jobs[payload.ExecutionID] = cancel
	c.wg.Add(1)
	c.mu.Unlock()

	go func() {
		defer func() {
			c.mu.Lock()
			delete(c.jobs, payload.ExecutionID)
			c.mu.Unlock()

			cancel()
			c.wg.Done()
		}()

		c.runJob(jobCtx, payload)
	}()
}

func (c *client) cancelJob(executionID string) {
	c.mu.Lock()
	cancel, ok := c.jobs[executionID]
	c.mu.Unlock()

	if ok {
		slog.Info(
			"Cancelling job",
			slog.String("execution", executionID),
		)

		cancel()
	}
}

// runJob runs one job to completion via the configured sandbox, reporting
// ack, output and status through the outbox.
func (c *client) runJob(ctx context.Context, payload dispatch.JobAssignPayload) {
	id := payload.ExecutionID

	c.out.push(dispatch.MessageJobAck, id, struct {
		ExecutionID string `json:"execution_id"`
	}{ExecutionID: id})

	output := func(line string) {
		c.out.pushOutput(id, line)
	}

	final := ""

	status := func(value string) {
		final = value

		c.out.push(dispatch.MessageJobStatus, id, dispatch.JobStatusPayload{
			ExecutionID: id,
			Status:      value,
		})
	}

	slog.Info(
		"Job received",
		slog.String("execution", id),
		slog.String("name", payload.Name),
		slog.String("executor", payload.Executor),
		slog.String("path", payload.Path),
		slog.String("branch", payload.Branch),
		slog.String("limit", payload.Limit),
	)

	began := time.Now()

	// Whatever goes wrong inside a job must end that job, not the runner.
	defer func() {
		if r := recover(); r != nil {
			slog.Error(
				"Job crashed",
				slog.Any("panic", r),
				slog.String("execution", id),
			)

			output(fmt.Sprintf("\nERROR: the runner crashed while running this job: %v\n", r))
			status("failure")
		}
	}()

	// The trace of the dispatch continues here.
	ctx = tracing.Extract(ctx, func(key string) string {
		if key == tracing.HeaderTraceParent {
			return payload.Traceparent
		}

		return ""
	})

	ctx, span := tracing.Start(
		ctx,
		"job",
		attribute.String("execution.id", id),
		attribute.String("job.executor", payload.Executor),
	)

	err := executor.Run(ctx, payload, c.box, output, status)

	tracing.Fail(span, err)
	span.SetAttributes(attribute.String("job.status", final))
	span.End()

	attrs := []any{
		slog.String("execution", id),
		slog.String("status", final),
		slog.Duration("duration", time.Since(began).Round(time.Millisecond)),
	}

	if err != nil {
		slog.Error(
			"Job finished with an error",
			append(attrs, slog.Any("error", err))...,
		)

		return
	}

	slog.Info(
		"Job finished",
		attrs...,
	)
}
