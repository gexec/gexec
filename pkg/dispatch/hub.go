package dispatch

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"
	"github.com/gexec/gexec/pkg/metrics"
	"github.com/gexec/gexec/pkg/model"
	"github.com/gexec/gexec/pkg/queue"
	"github.com/gexec/gexec/pkg/store"
	"github.com/gexec/gexec/pkg/tracing"
	"github.com/prometheus/client_golang/prometheus"
	"go.opentelemetry.io/otel/attribute"
)

// WatchdogInterval is how often the dispatch watchdog sweeps for stale
// executions. WatchdogDeadline is how long a claimed execution can go
// without an acknowledgment before the watchdog considers it stuck (lost
// job.assign publish, or a runner that vanished at exactly the wrong
// moment) and reverts it back to waiting for another attempt.
const (
	WatchdogInterval = 30 * time.Second
	WatchdogDeadline = 60 * time.Second
)

// connection tracks one runner's live websocket connection on this server
// instance.
type connection struct {
	id                        string
	conn                      *websocket.Conn
	unsubscribe               func() error
	runner                    *model.Runner
	session                   *seqState
	acked                     uint64
	currentExecutionID        string
	currentExecutionStartedAt time.Time
}

// seqState remembers how far the messages of one runner session were
// processed. It outlives single connections, so what a runner repeats after
// a reconnect can be told apart from what is new.
type seqState struct {
	id   string
	last atomic.Uint64
}

// Hub owns the runner-facing websocket protocol and the in-process registry
// of live connections for this server instance. It uses a queue.Broker to
// route a dispatch decision to whichever process actually holds the target
// runner's connection — in a single-instance deployment that's always this
// instance, routed through the embedded broker to itself; in a multi-
// instance deployment it may be a different process entirely. Same code
// path either way.
type Hub struct {
	broker  queue.Broker
	storage *store.Store

	mu       sync.Mutex
	conns    map[string]*connection
	sessions map[string]*seqState

	dispatchTotal    *prometheus.CounterVec
	connectionsTotal *prometheus.CounterVec
	jobDuration      *prometheus.HistogramVec
	watchdogReset    *prometheus.CounterVec
}

// NewHub builds a Hub around the given broker, registering its metrics
// against registry. Call SetStore once the store is constructed, before
// accepting any connection — the two are interdependent (the store needs a
// Dispatcher to construct, the Hub needs the store to do anything), so
// construction happens in two steps.
func NewHub(broker queue.Broker, registry *metrics.Metrics) *Hub {
	return &Hub{
		broker:   broker,
		conns:    make(map[string]*connection),
		sessions: make(map[string]*seqState),

		dispatchTotal: registry.RegisterCounter(prometheus.NewCounterVec(
			prometheus.CounterOpts{
				Namespace: registry.Namespace,
				Name:      "dispatch_total",
				Help:      "Total number of dispatch attempts, by outcome.",
			},
			[]string{"result"},
		)),
		connectionsTotal: registry.RegisterCounter(prometheus.NewCounterVec(
			prometheus.CounterOpts{
				Namespace: registry.Namespace,
				Name:      "runner_connections_total",
				Help:      "Total number of runner websocket connection lifecycle events.",
			},
			[]string{"result"},
		)),
		jobDuration: registry.RegisterHistogram(prometheus.NewHistogramVec(
			prometheus.HistogramOpts{
				Namespace: registry.Namespace,
				Name:      "job_duration_seconds",
				Help:      "Duration of a job from assignment to a terminal status, by outcome.",
			},
			[]string{"result"},
		)),
		watchdogReset: registry.RegisterCounter(prometheus.NewCounterVec(
			prometheus.CounterOpts{
				Namespace: registry.Namespace,
				Name:      "watchdog_reset_total",
				Help:      "Total number of executions reset by the dispatch watchdog after going unacknowledged past the deadline.",
			},
			[]string{},
		)),
	}
}

// SetStore wires the store into the hub after both have been constructed.
func (h *Hub) SetStore(storage *store.Store) {
	h.storage = storage
}

func dispatchSubject(runnerID string) string {
	return "gexec.runner." + runnerID + ".dispatch"
}

// ServeWS upgrades an authenticated runner connection to a websocket and
// serves it until it disconnects.
func (h *Hub) ServeWS(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	auth := r.Header.Get("Authorization")

	if !strings.HasPrefix(auth, "Bearer ") {
		http.Error(w, "missing bearer token", http.StatusUnauthorized)

		return
	}

	token := strings.TrimPrefix(auth, "Bearer ")

	runner, err := h.storage.Runners.ShowByTokenHash(ctx, model.HashToken(token))

	if err != nil {
		http.Error(w, "unauthorized", http.StatusUnauthorized)

		return
	}

	// The http.Server this handler runs under sets ReadTimeout/WriteTimeout
	// deadlines on the raw connection before the handler even starts. Those
	// deadlines survive Hijack (which websocket.Accept performs internally)
	// and coder/websocket never clears them itself, so without this the
	// connection would fail a few seconds in, well before any real timeout.
	// Clearing them now, before the deadline is reached, is required for
	// "setting after it's exceeded" doesn't apply here.
	rc := http.NewResponseController(w)
	_ = rc.SetReadDeadline(time.Time{})
	_ = rc.SetWriteDeadline(time.Time{})

	conn, err := websocket.Accept(w, r, nil)

	if err != nil {
		slog.Error(
			"Failed to accept runner websocket connection",
			slog.Any("error", err),
			slog.String("runner", runner.ID),
		)

		return
	}

	conn.SetReadLimit(MaxMessageSize)

	runCtx, cancel := context.WithCancel(context.Background())
	defer cancel()

	hello, err := readHello(runCtx, conn)

	if err != nil {
		slog.Warn(
			"Runner did not introduce itself",
			slog.Any("error", err),
			slog.String("runner", runner.ID),
		)

		_ = conn.Close(websocket.StatusPolicyViolation, "expected runner.hello")

		return
	}

	h.mu.Lock()
	session := h.sessions[runner.ID]

	if session == nil || session.id != hello.Session {
		session = &seqState{id: hello.Session}
		h.sessions[runner.ID] = session
	}
	h.mu.Unlock()

	c := &connection{id: model.NewID(), runner: runner, conn: conn, session: session}

	unsubscribe, err := h.broker.Subscribe(runCtx, dispatchSubject(runner.ID), func(payload []byte) {
		// While a runner reconnects, the connection it replaces may still
		// be subscribed. Only the current one forwards, the new one gets
		// the same message from the broker itself.
		if !h.isCurrent(c) {
			return
		}

		h.trackAssignment(c, payload)

		if err := writeTimeout(runCtx, conn, payload); err != nil {
			slog.Error(
				"Failed to forward dispatch message to runner, dropping the connection so it reconnects",
				slog.Any("error", err),
				slog.String("runner", runner.ID),
			)

			// The assignment is lost for this connection. Dropping it makes
			// the runner come back, the watchdog hands the job out again.
			_ = conn.Close(websocket.StatusInternalError, "write failed")
		}
	})

	if err != nil {
		slog.Error(
			"Failed to subscribe for runner dispatch",
			slog.Any("error", err),
			slog.String("runner", runner.ID),
		)

		_ = conn.Close(websocket.StatusInternalError, "subscribe failed")

		return
	}

	c.unsubscribe = unsubscribe

	// A runner that reconnects while its old connection is still around,
	// e.g. because that one is half-open and not yet noticed as dead, takes
	// over.
	h.mu.Lock()
	previous := h.conns[runner.ID]
	h.conns[runner.ID] = c
	h.mu.Unlock()

	if previous != nil {
		slog.Warn(
			"Runner reconnected, dropping its previous connection",
			slog.String("runner", runner.ID),
		)

		_ = previous.conn.Close(websocket.StatusPolicyViolation, "replaced by a new connection")
	}

	defer h.cleanup(runner, c, unsubscribe)

	h.connectionsTotal.WithLabelValues("connected").Inc()

	if err := h.reconcile(runCtx, c, hello); err != nil {
		slog.Error(
			"Failed to reconcile runner state",
			slog.Any("error", err),
			slog.String("runner", runner.ID),
		)
	}

	// Tell the runner right away how far its messages got processed, it can
	// forget those it was unsure about.
	h.sendAck(runCtx, c)

	if err := h.TryDispatch(runCtx, runner.ProjectID); err != nil {
		slog.Error(
			"Failed to dispatch after runner came online",
			slog.Any("error", err),
			slog.String("runner", runner.ID),
		)
	}

	go h.keepAlive(runCtx, cancel, c)
	go h.ackLoop(runCtx, c)

	for {
		_, data, err := conn.Read(runCtx)

		if err != nil {
			return
		}

		var envelope Envelope

		if err := json.Unmarshal(data, &envelope); err != nil {
			slog.Error(
				"Failed to decode runner message",
				slog.Any("error", err),
				slog.String("runner", runner.ID),
			)

			continue
		}

		// Everything a runner sends after a reconnect that it is not sure
		// has arrived is sent again. What was processed already is skipped,
		// handlers are idempotent on top of this for the cases where the
		// server restarted in between.
		if envelope.Seq != 0 {
			if envelope.Seq <= session.last.Load() {
				continue
			}

			h.handleMessage(runCtx, runner, c, envelope)
			session.last.Store(envelope.Seq)

			continue
		}

		h.handleMessage(runCtx, runner, c, envelope)
	}
}

// readHello waits for the introduction every runner connection starts with.
func readHello(ctx context.Context, conn *websocket.Conn) (HelloPayload, error) {
	ctx, cancel := context.WithTimeout(ctx, HelloTimeout)
	defer cancel()

	_, data, err := conn.Read(ctx)

	if err != nil {
		return HelloPayload{}, err
	}

	var envelope Envelope

	if err := json.Unmarshal(data, &envelope); err != nil {
		return HelloPayload{}, err
	}

	if envelope.Type != MessageRunnerHello {
		return HelloPayload{}, errors.New("first message is not runner.hello")
	}

	var hello HelloPayload

	if err := json.Unmarshal(envelope.Payload, &hello); err != nil {
		return HelloPayload{}, err
	}

	if hello.Session == "" {
		return HelloPayload{}, errors.New("runner.hello without a session")
	}

	return hello, nil
}

func writeTimeout(ctx context.Context, conn *websocket.Conn, data []byte) error {
	ctx, cancel := context.WithTimeout(ctx, WriteTimeout)
	defer cancel()

	return conn.Write(ctx, websocket.MessageText, data)
}

func (h *Hub) isCurrent(c *connection) bool {
	h.mu.Lock()
	defer h.mu.Unlock()

	return h.conns[c.runner.ID] == c
}

// keepAlive pings the runner for as long as the connection lives and drops it
// if the runner stops answering, which is how a connection that silently died
// (no FIN, a NAT that forgot it) gets noticed. Every answer also counts as a
// sign of life for the runner in the database.
func (h *Hub) keepAlive(ctx context.Context, cancel context.CancelFunc, c *connection) {
	ticker := time.NewTicker(PingInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}

		pingCtx, stop := context.WithTimeout(ctx, PingTimeout)
		err := c.conn.Ping(pingCtx)
		stop()

		if err != nil {
			if ctx.Err() == nil {
				slog.Warn(
					"Runner did not answer a ping, dropping the connection",
					slog.Any("error", err),
					slog.String("runner", c.runner.ID),
				)

				_ = c.conn.Close(websocket.StatusGoingAway, "ping timeout")
				cancel()
			}

			return
		}

		if err := h.storage.Runners.Heartbeat(ctx, c.runner.ID); err != nil {
			slog.Error(
				"Failed to record runner heartbeat",
				slog.Any("error", err),
				slog.String("runner", c.runner.ID),
			)
		}
	}
}

// ackLoop confirms processed messages to the runner in batches.
func (h *Hub) ackLoop(ctx context.Context, c *connection) {
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			h.sendAck(ctx, c)
		}
	}
}

func (h *Hub) sendAck(ctx context.Context, c *connection) {
	last := c.session.last.Load()

	h.mu.Lock()
	changed := last != c.acked || last == 0
	c.acked = last
	h.mu.Unlock()

	if !changed {
		return
	}

	data, err := Encode(MessageSeqAck, SeqAckPayload{Seq: last})

	if err != nil {
		return
	}

	if err := writeTimeout(ctx, c.conn, data); err != nil && ctx.Err() == nil {
		slog.Debug(
			"Failed to confirm runner messages",
			slog.Any("error", err),
			slog.String("runner", c.runner.ID),
		)
	}
}

// reconcile brings the database and the runner back in line after it
// connected: jobs it still runs continue, jobs it reports that must not run
// anymore are cancelled, and jobs the database sees as running on it that it
// does not know anymore failed.
func (h *Hub) reconcile(ctx context.Context, c *connection, hello HelloPayload) error {
	runner := c.runner

	reported := make(map[string]bool, len(hello.Jobs))

	for _, id := range hello.Jobs {
		reported[id] = true
	}

	inFlight, err := h.storage.Executions.ListInFlightByRunner(ctx, runner.ID)

	if err != nil {
		return err
	}

	holding := make(map[string]*model.Execution, len(inFlight))

	for _, execution := range inFlight {
		holding[execution.ID] = execution
	}

	busy := false

	for _, id := range hello.Jobs {
		if _, ok := holding[id]; ok {
			h.mu.Lock()
			c.currentExecutionID = id
			c.currentExecutionStartedAt = time.Now()
			h.mu.Unlock()

			busy = true

			slog.Info(
				"Runner reconnected with a running job",
				slog.String("runner", runner.ID),
				slog.String("execution", id),
			)

			continue
		}

		// The job is finished, deleted or was given to someone else, e.g.
		// because the runner was away for too long. It must not go on.
		slog.Warn(
			"Runner reports a job that must not run anymore, cancelling it",
			slog.String("runner", runner.ID),
			slog.String("execution", id),
		)

		data, err := Encode(MessageJobCancel, JobCancelPayload{ExecutionID: id})

		if err != nil {
			continue
		}

		if err := writeTimeout(ctx, c.conn, data); err != nil {
			return err
		}
	}

	for _, execution := range inFlight {
		if reported[execution.ID] {
			continue
		}

		// A job just handed over may not have reached the runner yet, it
		// is covered by the watchdog. Anything further along is gone.
		if execution.Status == model.ExecutionStatusStarting {
			busy = true

			continue
		}

		slog.Warn(
			"Runner does not know a running job anymore, failing it",
			slog.String("runner", runner.ID),
			slog.String("execution", execution.ID),
		)

		h.failExecution(ctx, execution.ID, "The runner lost this job, it was restarted or reconnected without it.")
	}

	if err := h.storage.Runners.MarkOnline(ctx, runner.ID, c.id); err != nil {
		return err
	}

	if busy {
		return h.storage.Runners.MarkBusy(ctx, runner.ID)
	}

	return h.storage.Runners.Release(ctx, runner.ID)
}

// failExecution ends an execution as failed and tells why in its output.
func (h *Hub) failExecution(ctx context.Context, executionID, reason string) {
	if id, created, err := h.storage.Executions.CreateOutputOnce(ctx, executionID, "", "\nERROR: "+reason+"\n"); err != nil {
		slog.Error(
			"Failed to store failure reason",
			slog.Any("error", err),
			slog.String("execution", executionID),
		)
	} else if created {
		h.publishExecution(ctx, executionID, ExecutionEvent{
			Type:    ExecutionEventOutput,
			ID:      id,
			Content: "\nERROR: " + reason + "\n",
		})
	}

	if _, err := h.recordStatus(ctx, executionID, model.ExecutionStatusFailure); err != nil {
		slog.Error(
			"Failed to fail execution",
			slog.Any("error", err),
			slog.String("execution", executionID),
		)
	}
}

// trackAssignment records which execution was just handed to a runner, so a
// cancel request knows where to go.
func (h *Hub) trackAssignment(c *connection, payload []byte) {
	var envelope Envelope

	if err := json.Unmarshal(payload, &envelope); err != nil || envelope.Type != MessageJobAssign {
		return
	}

	var assign JobAssignPayload

	if err := json.Unmarshal(envelope.Payload, &assign); err != nil {
		return
	}

	h.mu.Lock()
	c.currentExecutionID = assign.ExecutionID
	c.currentExecutionStartedAt = time.Now()
	h.mu.Unlock()
}

// cleanup runs when a runner connection ended. The runner goes offline, but
// a job it was running is not failed right away: the runner keeps it going
// while it reconnects and reports what happened in the meantime. Only a
// runner that stays away for longer than ReconnectGrace loses it, see
// Watchdog.
func (h *Hub) cleanup(runner *model.Runner, c *connection, unsubscribe func() error) {
	h.mu.Lock()
	current := h.conns[runner.ID] == c

	if current {
		delete(h.conns, runner.ID)
	}
	h.mu.Unlock()

	_ = unsubscribe()

	h.connectionsTotal.WithLabelValues("disconnected").Inc()

	// A connection that was replaced by a new one of the same runner must
	// not touch what the new one is responsible for now.
	if !current {
		return
	}

	if err := h.storage.Runners.MarkOffline(context.Background(), runner.ID, c.id); err != nil {
		slog.Error(
			"Failed to mark runner offline",
			slog.Any("error", err),
			slog.String("runner", runner.ID),
		)
	}
}

// Close ends all runner connections, telling the runners that the server goes
// away, so they start reconnecting right away instead of waiting for a
// timeout.
func (h *Hub) Close() {
	h.mu.Lock()
	conns := make([]*connection, 0, len(h.conns))

	for _, c := range h.conns {
		conns = append(conns, c)
	}
	h.mu.Unlock()

	for _, c := range conns {
		_ = c.conn.Close(websocket.StatusGoingAway, "server shutting down")
	}
}

func (h *Hub) handleMessage(ctx context.Context, runner *model.Runner, c *connection, envelope Envelope) {
	switch envelope.Type {
	case MessageJobAck:
		var payload struct {
			ExecutionID string `json:"execution_id"`
		}

		if err := json.Unmarshal(envelope.Payload, &payload); err != nil {
			return
		}

		if err := h.storage.Executions.MarkAcked(ctx, payload.ExecutionID); err != nil {
			slog.Error(
				"Failed to record job ack",
				slog.Any("error", err),
				slog.String("execution", payload.ExecutionID),
			)
		}

	case MessageJobStatus:
		var payload JobStatusPayload

		if err := json.Unmarshal(envelope.Payload, &payload); err != nil {
			return
		}

		status := model.ExecutionStatus(payload.Status)

		changed, err := h.recordStatus(ctx, payload.ExecutionID, status)

		if err != nil {
			slog.Error(
				"Failed to record job status",
				slog.Any("error", err),
				slog.String("execution", payload.ExecutionID),
			)

			return
		}

		// A final status that did not change anything is one the server saw
		// before (a repeat after a reconnect) or a late report for an
		// execution that was already ended, the runner is not busy with it.
		if !changed || !IsTerminalStatus(status) {
			return
		}

		h.mu.Lock()
		startedAt := c.currentExecutionStartedAt

		if c.currentExecutionID == payload.ExecutionID {
			c.currentExecutionID = ""
			c.currentExecutionStartedAt = time.Time{}
		}
		h.mu.Unlock()

		if !startedAt.IsZero() {
			h.jobDuration.WithLabelValues(string(status)).Observe(time.Since(startedAt).Seconds())
		}

		if err := h.storage.Runners.Release(ctx, runner.ID); err != nil {
			slog.Error(
				"Failed to release runner",
				slog.Any("error", err),
				slog.String("runner", runner.ID),
			)
		}

		if err := h.TryDispatch(ctx, runner.ProjectID); err != nil {
			slog.Error(
				"Failed to dispatch after runner became idle",
				slog.Any("error", err),
				slog.String("runner", runner.ID),
			)
		}

	case MessageJobOutput:
		var payload JobOutputPayload

		if err := json.Unmarshal(envelope.Payload, &payload); err != nil {
			return
		}

		id, created, err := h.storage.Executions.CreateOutputOnce(ctx, payload.ExecutionID, payload.ID, payload.Content)

		if err != nil {
			slog.Error(
				"Failed to store job output",
				slog.Any("error", err),
				slog.String("execution", payload.ExecutionID),
			)

			return
		}

		if !created {
			return
		}

		h.publishExecution(ctx, payload.ExecutionID, ExecutionEvent{
			Type:    ExecutionEventOutput,
			ID:      id,
			Content: payload.Content,
		})

	case MessageJobAssign, MessageJobCancel, MessageSeqAck, MessageRunnerHello:
		// server -> runner only, or only valid as the first message, which
		// was handled when the connection came up.
	}
}

// TryDispatch implements store.Dispatcher: it attempts to claim one idle
// runner and hand it the oldest execution still waiting. A claimed runner
// with nothing to run is released back to idle immediately. No runner
// available, or no execution waiting, are both normal no-ops, not errors —
// the execution simply stays waiting until the next trigger.
func (h *Hub) TryDispatch(ctx context.Context, projectID string) (err error) {
	ctx, span := tracing.Start(ctx, "dispatch", attribute.String("project.id", projectID))

	defer func() {
		tracing.Fail(span, err)
		span.End()
	}()

	runner, err := h.storage.Runners.ClaimIdle(ctx, projectID)

	if err != nil {
		if errors.Is(err, store.ErrNoRunnerAvailable) {
			h.dispatchTotal.WithLabelValues("no_runner").Inc()

			return nil
		}

		return err
	}

	execution, err := h.storage.Executions.NextWaiting(ctx, runner.ProjectID, runner.ID)

	if err != nil {
		if releaseErr := h.storage.Runners.Release(ctx, runner.ID); releaseErr != nil {
			slog.Error(
				"Failed to release runner with nothing to run",
				slog.Any("error", releaseErr),
				slog.String("runner", runner.ID),
			)
		}

		if errors.Is(err, store.ErrExecutionNotFound) {
			h.dispatchTotal.WithLabelValues("no_job").Inc()

			return nil
		}

		return err
	}

	h.publishExecution(ctx, execution.ID, ExecutionEvent{
		Type:   ExecutionEventStatus,
		Status: string(model.ExecutionStatusStarting),
	})

	carrier := map[string]string{}
	tracing.Inject(ctx, carrier)

	payload := JobAssignPayload{
		Traceparent: carrier[tracing.HeaderTraceParent],
		ExecutionID: execution.ID,
		Name:        execution.Name,
		Debug:       execution.Debug,
		Limit:       execution.Limit,
		Branch:      execution.Branch,
	}

	if execution.Template != nil {
		payload.Executor = execution.Template.Executor
		payload.Path = execution.Template.Path
		payload.Arguments = execution.Template.Arguments

		if payload.Branch == "" {
			payload.Branch = execution.Template.Branch
		}

		payload.Repository = buildRepositorySpec(execution.Template.Repository)
		payload.Inventory = buildInventorySpec(execution.Template.Inventory)
		payload.Environment = buildEnvironmentSpec(execution.Template.Environment)
		payload.Vaults = buildVaultSpecs(execution.Template.Vaults)
	}

	data, err := Encode(MessageJobAssign, payload)

	if err != nil {
		h.abortClaim(ctx, runner.ID, execution.ID)

		return err
	}

	if err := h.broker.Publish(ctx, dispatchSubject(runner.ID), data); err != nil {
		h.abortClaim(ctx, runner.ID, execution.ID)

		return err
	}

	h.dispatchTotal.WithLabelValues("assigned").Inc()

	return nil
}

// Cancel implements store.Dispatcher: it finds whichever connection on this
// instance currently has executionID assigned and sends it a job.cancel. If
// no live connection has that execution (already finished, or the runner
// disconnected and cleanup already failed it), this is a normal no-op, not
// an error.
func (h *Hub) Cancel(ctx context.Context, executionID string) error {
	h.mu.Lock()
	var target *connection

	for _, c := range h.conns {
		if c.currentExecutionID == executionID {
			target = c

			break
		}
	}
	h.mu.Unlock()

	if target == nil {
		return nil
	}

	data, err := Encode(MessageJobCancel, JobCancelPayload{ExecutionID: executionID})

	if err != nil {
		return err
	}

	return writeTimeout(ctx, target.conn, data)
}

// Watchdog runs one sweep for executions stuck at "starting" past
// WatchdogDeadline with no acknowledgment, reverts them to "waiting", frees
// whichever runner was holding each one, and retries dispatch for their
// projects. Returns how many it reset, for metrics/logging. Intended to be
// called on a ticker (see WatchdogInterval) for as long as the server runs.
func (h *Hub) Watchdog(ctx context.Context) (int, error) {
	stale, err := h.storage.Executions.ResetStale(ctx, WatchdogDeadline)

	if err != nil {
		return 0, err
	}

	for _, entry := range stale {
		h.publishExecution(ctx, entry.ExecutionID, ExecutionEvent{
			Type:   ExecutionEventStatus,
			Status: string(model.ExecutionStatusWaiting),
		})

		if entry.RunnerID != "" {
			if err := h.storage.Runners.Release(ctx, entry.RunnerID); err != nil {
				slog.Error(
					"Failed to release runner holding a stale execution",
					slog.Any("error", err),
					slog.String("runner", entry.RunnerID),
					slog.String("execution", entry.ExecutionID),
				)
			}
		}

		if err := h.TryDispatch(ctx, entry.ProjectID); err != nil {
			slog.Error(
				"Failed to redispatch after resetting a stale execution",
				slog.Any("error", err),
				slog.String("execution", entry.ExecutionID),
			)
		}
	}

	if len(stale) > 0 {
		h.watchdogReset.WithLabelValues().Add(float64(len(stale)))
	}

	failed, err := h.sweepOrphans(ctx)

	return len(stale) + failed, err
}

// sweepOrphans takes care of runners that vanished without their connection
// being closed properly, e.g. because the server holding it crashed, and of
// the jobs they leave behind. A job whose runner stays away for longer than
// ReconnectGrace is failed, a runner that comes back earlier simply goes on,
// see reconcile. Returns how many executions it failed.
func (h *Hub) sweepOrphans(ctx context.Context) (int, error) {
	gone, err := h.storage.Runners.MarkStaleOffline(ctx, RunnerStaleAfter)

	if err != nil {
		return 0, err
	}

	for _, id := range gone {
		slog.Warn(
			"Runner stopped answering, marked it offline",
			slog.String("runner", id),
		)
	}

	orphans, err := h.storage.Executions.ListOrphaned(ctx, ReconnectGrace)

	if err != nil {
		return 0, err
	}

	for _, execution := range orphans {
		slog.Warn(
			"Runner did not come back in time, failing its job",
			slog.String("runner", execution.RunnerID),
			slog.String("execution", execution.ID),
		)

		h.failExecution(ctx, execution.ID, "The runner lost its connection and did not come back in time.")
	}

	return len(orphans), nil
}

// buildCredentialSpec carries a decrypted credential's material for
// whichever kind is actually set — nil-safe, and nil for a nil or "empty"
// credential (nothing for the runner to use either way).
func buildCredentialSpec(credential *model.Credential) *CredentialSpec {
	if credential == nil {
		return nil
	}

	switch credential.Kind {
	case "shell":
		return &CredentialSpec{
			Kind:       credential.Kind,
			Username:   credential.Shell.Username,
			Password:   credential.Shell.Password,
			PrivateKey: credential.Shell.PrivateKey,
		}
	case "login":
		return &CredentialSpec{
			Kind:     credential.Kind,
			Username: credential.Login.Username,
			Password: credential.Login.Password,
		}
	default:
		return nil
	}
}

func buildRepositorySpec(repository *model.Repository) *RepositorySpec {
	if repository == nil {
		return nil
	}

	return &RepositorySpec{
		URL:        repository.URL,
		Branch:     repository.Branch,
		Credential: buildCredentialSpec(repository.Credential),
	}
}

func buildInventorySpec(inventory *model.Inventory) *InventorySpec {
	if inventory == nil {
		return nil
	}

	return &InventorySpec{
		Kind:       inventory.Kind,
		Content:    inventory.Content,
		Credential: buildCredentialSpec(inventory.Credential),
		Become:     buildCredentialSpec(inventory.Become),
	}
}

func buildEnvironmentSpec(environment *model.Environment) *EnvironmentSpec {
	if environment == nil {
		return nil
	}

	spec := &EnvironmentSpec{
		Vars: make(map[string]string),
		Env:  make(map[string]string),
	}

	for _, row := range environment.Secrets {
		assignEnvironmentEntry(spec, row.Kind, row.Name, row.Content)
	}

	for _, row := range environment.Values {
		assignEnvironmentEntry(spec, row.Kind, row.Name, row.Content)
	}

	return spec
}

func assignEnvironmentEntry(spec *EnvironmentSpec, kind, name, content string) {
	switch kind {
	case "var":
		spec.Vars[name] = content
	case "env":
		spec.Env[name] = content
	}
}

func buildVaultSpecs(vaults []*model.TemplateVault) []VaultSpec {
	specs := make([]VaultSpec, 0, len(vaults))

	for _, vault := range vaults {
		spec := VaultSpec{
			Name: vault.Name,
			Kind: vault.Kind,
		}

		switch spec.Kind {
		case "password":
			if vault.Credential != nil {
				switch vault.Credential.Kind {
				case "login":
					spec.Password = vault.Credential.Login.Password
				case "shell":
					spec.Password = vault.Credential.Shell.Password
				}
			}
		case "script":
			spec.Script = vault.Script
		}

		specs = append(specs, spec)
	}

	return specs
}

// abortClaim undoes a runner+execution claim that couldn't be handed off
// (encoding or publish failure) — the runner goes back to idle and the
// execution back to waiting, so the next dispatch trigger can retry it
// instead of the job getting stuck in "starting" with nothing running it.
func (h *Hub) abortClaim(ctx context.Context, runnerID, executionID string) {
	if err := h.storage.Runners.Release(ctx, runnerID); err != nil {
		slog.Error(
			"Failed to release runner after aborted dispatch",
			slog.Any("error", err),
			slog.String("runner", runnerID),
		)
	}

	if _, err := h.recordStatus(ctx, executionID, model.ExecutionStatusWaiting); err != nil {
		slog.Error(
			"Failed to revert execution after aborted dispatch",
			slog.Any("error", err),
			slog.String("execution", executionID),
		)
	}
}
