package command

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/gexec/gexec/pkg/authz"
	"github.com/gexec/gexec/pkg/config"
	"github.com/gexec/gexec/pkg/dispatch"
	"github.com/gexec/gexec/pkg/metrics"
	"github.com/gexec/gexec/pkg/model"
	"github.com/gexec/gexec/pkg/queue"
	"github.com/gexec/gexec/pkg/scheduler"
	"github.com/gexec/gexec/pkg/store"
	"github.com/nats-io/nats-server/v2/server"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// instance is one complete server process: its own broker connection, hub
// and http server, sharing the database with the other instances.
type instance struct {
	name    string
	broker  queue.Broker
	hub     *dispatch.Hub
	storage *store.Store
	srv     *httptest.Server
	stopped bool
}

// haEnv is a highly available setup in one process: two server instances on
// one database and one external NATS server, with a proxy in front that
// stands for the load balancer and can be pointed to either instance.
type haEnv struct {
	t       *testing.T
	nats    *server.Server
	natsURL string
	natsLoc string
	checker authz.Checker
	dbPath  string
	a, b    *instance
	proxy   *httptest.Server
	backend atomic.Pointer[string]
	project *model.Project
	runner  *model.Runner
}

// natsStores holds one JetStream directory per test, so that a NATS server
// that is started again, like after an outage, finds the streams it had.
var natsStores sync.Map

func natsStore(t *testing.T) string {
	t.Helper()

	dir, _ := natsStores.LoadOrStore(t.Name(), t.TempDir())

	return dir.(string)
}

func startNATS(t *testing.T, addr string) *server.Server {
	t.Helper()

	host, port, err := net.SplitHostPort(addr)
	require.NoError(t, err)

	var number int

	_, err = fmt.Sscanf(port, "%d", &number)
	require.NoError(t, err)

	srv, err := server.NewServer(&server.Options{Host: host, Port: number, NoLog: true, NoSigs: true, JetStream: true, StoreDir: natsStore(t)})
	require.NoError(t, err)

	go srv.Start()

	require.True(t, srv.ReadyForConnections(5*time.Second), "nats did not start")

	return srv
}

func freeAddr(t *testing.T) string {
	t.Helper()

	l, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)

	defer func() { _ = l.Close() }()

	return l.Addr().String()
}

func newHAEnv(t *testing.T) *haEnv {
	t.Helper()

	dir := t.TempDir()
	ctx := context.Background()

	e := &haEnv{t: t, dbPath: filepath.Join(dir, "gexec.sqlite3")}

	e.natsLoc = freeAddr(t)
	e.natsURL = "nats://" + e.natsLoc
	e.nats = startNATS(t, e.natsLoc)

	t.Cleanup(func() {
		e.nats.Shutdown()
		e.nats.WaitForShutdown()
	})

	checker, err := authz.New(config.Authz{
		Driver:  "sqlite3",
		Name:    filepath.Join(dir, "authz.sqlite3"),
		Options: map[string]string{"_pragma": "journal_mode(DELETE)"},
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = checker.Close() })

	e.checker = checker

	e.a = e.newInstance("a", true)
	e.b = e.newInstance("b", false)

	admin, err := e.a.storage.Users.Show(ctx, "admin")
	require.NoError(t, err)
	require.NoError(t, e.a.storage.Demo(ctx, admin))

	// The demo brings executions of its own, which must not be handed out.
	_, err = e.a.storage.Handle().NewUpdate().
		Model((*model.Execution)(nil)).
		Set("status = ?", model.ExecutionStatusSuccess).
		Where("1 = 1").
		Exec(ctx)
	require.NoError(t, err)

	e.project, err = e.a.storage.Projects.Show(ctx, "demo")
	require.NoError(t, err)

	e.runner, err = e.a.storage.Runners.ShowByTokenHash(ctx, model.HashToken(store.DemoRunnerToken))
	require.NoError(t, err)

	e.setBackend(e.a)

	e.proxy = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		target, err := url.Parse(*e.backend.Load())

		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)

			return
		}

		httputil.NewSingleHostReverseProxy(target).ServeHTTP(w, r)
	}))
	t.Cleanup(e.proxy.Close)

	return e
}

func (e *haEnv) newInstance(name string, first bool) *instance {
	e.t.Helper()

	ctx := context.Background()

	broker, err := queue.New(config.Queue{Driver: "nats", Address: e.natsURL})
	require.NoError(e.t, err)

	hub := dispatch.NewHub(broker, metrics.New())

	storage, err := store.NewStore(
		config.Database{Driver: "sqlite3", Name: e.dbPath},
		config.Scim{},
		config.Encrypt{Passphrase: "0123456789abcdef0123456789abcdef"},
		nil,
		e.checker,
		hub,
	)
	require.NoError(e.t, err)

	_, err = storage.Open()
	require.NoError(e.t, err)

	hub.SetStore(storage)

	if first {
		_, err = storage.Migrate(ctx)
		require.NoError(e.t, err)
		require.NoError(e.t, storage.Admin("admin", "secret", "admin@localhost", config.PasswordPolicyInitial))
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/runners/connect", hub.ServeWS)

	inst := &instance{name: name, broker: broker, hub: hub, storage: storage, srv: httptest.NewServer(mux)}

	e.t.Cleanup(func() {
		inst.stop()
		_, _ = storage.Close()
		_ = broker.Close()
	})

	return inst
}

// stop takes the instance down like a deploy would, its connections are told
// to go away.
func (i *instance) stop() {
	if i.stopped {
		return
	}

	i.stopped = true

	i.hub.Close()
	i.srv.CloseClientConnections()
	i.srv.Close()
}

func (e *haEnv) setBackend(i *instance) {
	target := i.srv.URL

	e.backend.Store(&target)
}

func (e *haEnv) newExecution(i *instance) *model.Execution {
	e.t.Helper()

	ctx := context.Background()

	template, err := i.storage.Templates.Show(ctx, e.project, "ping-site")
	require.NoError(e.t, err)

	execution, err := i.storage.Executions.Create(ctx, e.project, &model.Execution{
		ProjectID:  e.project.ID,
		TemplateID: template.ID,
		Path:       template.Path,
	})
	require.NoError(e.t, err)

	return execution
}

func (e *haEnv) status(id string) model.ExecutionStatus {
	e.t.Helper()

	execution, err := e.b.storage.Executions.Find(context.Background(), id)
	require.NoError(e.t, err)

	return execution.Status
}

func (e *haEnv) runnerStatus() string {
	e.t.Helper()

	var status string

	require.NoError(e.t, e.b.storage.Handle().NewSelect().
		Model((*model.Runner)(nil)).
		Column("status").
		Where("id = ?", e.runner.ID).
		Scan(context.Background(), &status))

	return status
}

func (e *haEnv) output(id string) (string, []*model.Output) {
	e.t.Helper()

	rows, err := e.b.storage.Executions.Outputs(context.Background(), e.project, &model.Execution{ID: id})
	require.NoError(e.t, err)

	var b strings.Builder

	for _, row := range rows {
		b.WriteString(row.Content)
	}

	return b.String(), rows
}

func (e *haEnv) waitStatus(id string, want model.ExecutionStatus) {
	e.t.Helper()

	require.Eventually(e.t, func() bool { return e.status(id) == want }, 20*time.Second, 20*time.Millisecond,
		"execution %s should become %s, is %s", id, want, e.status(id))
}

func (e *haEnv) waitRunner(want string) {
	e.t.Helper()

	require.Eventually(e.t, func() bool { return e.runnerStatus() == want }, 20*time.Second, 20*time.Millisecond,
		"runner should become %s, is %s", want, e.runnerStatus())
}

func (e *haEnv) waitOutput(id, contains string) {
	e.t.Helper()

	require.Eventually(e.t, func() bool {
		text, _ := e.output(id)

		return strings.Contains(text, contains)
	}, 20*time.Second, 20*time.Millisecond, "output should contain %q", contains)
}

// startClient runs a real runner client against the load balancer.
func (e *haEnv) startClient(run func(ctx context.Context, payload dispatch.JobAssignPayload, output func(string)) error) {
	e.t.Helper()

	c := newClient(e.proxy.URL, store.DemoRunnerToken, &fakeBox{run: run})
	c.initialBackoff = 20 * time.Millisecond
	c.maxBackoff = 100 * time.Millisecond
	c.pingInterval = 200 * time.Millisecond
	c.pingTimeout = 2 * time.Second

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})

	go func() {
		defer close(done)

		c.run(ctx)
	}()

	e.t.Cleanup(func() {
		cancel()

		select {
		case <-done:
		case <-time.After(30 * time.Second):
			e.t.Error("the client did not stop")
		}
	})
}

// dialRunner connects a hand written runner straight to an instance.
func (e *haEnv) dialRunner(i *instance, session string) *websocket.Conn {
	e.t.Helper()

	header := http.Header{}
	header.Set("Authorization", "Bearer "+store.DemoRunnerToken)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	conn, _, err := websocket.Dial(ctx, strings.Replace(i.srv.URL, "http://", "ws://", 1)+"/runners/connect", &websocket.DialOptions{HTTPHeader: header})
	require.NoError(e.t, err)

	conn.SetReadLimit(dispatch.MaxMessageSize)
	e.t.Cleanup(func() { _ = conn.CloseNow() })

	data, err := dispatch.Encode(dispatch.MessageRunnerHello, dispatch.HelloPayload{Session: session})
	require.NoError(e.t, err)
	require.NoError(e.t, conn.Write(ctx, websocket.MessageText, data))

	// Answers pings, which only happens while the connection is read.
	go func() {
		for {
			if _, _, err := conn.Read(context.Background()); err != nil {
				return
			}
		}
	}()

	return conn
}

func waitFor(timeout time.Duration, condition func() bool) bool {
	deadline := time.Now().Add(timeout)

	for time.Now().Before(deadline) {
		if condition() {
			return true
		}

		time.Sleep(20 * time.Millisecond)
	}

	return condition()
}

func TestHADispatchReachesARunnerConnectedToAnotherInstance(t *testing.T) {
	e := newHAEnv(t)

	e.startClient(func(_ context.Context, _ dispatch.JobAssignPayload, output func(string)) error {
		output("hello\n")

		return nil
	})

	e.waitRunner("idle")

	// The runner is connected to a, the execution is created on b.
	execution := e.newExecution(e.b)

	e.waitStatus(execution.ID, model.ExecutionStatusSuccess)

	text, _ := e.output(execution.ID)

	require.Equal(t, "hello\n", text)
	e.waitRunner("idle")
}

func TestHALiveOutputIsStreamedToAnotherInstance(t *testing.T) {
	e := newHAEnv(t)

	release := make(chan struct{})

	e.startClient(func(_ context.Context, _ dispatch.JobAssignPayload, output func(string)) error {
		output("one\n")
		<-release
		output("two\n")

		return nil
	})

	e.waitRunner("idle")

	execution := e.newExecution(e.a)

	var (
		mu     sync.Mutex
		events []dispatch.ExecutionEvent
	)

	unsubscribe, err := e.b.hub.SubscribeExecution(context.Background(), execution.ID, func(event dispatch.ExecutionEvent) {
		mu.Lock()
		defer mu.Unlock()

		events = append(events, event)
	})
	require.NoError(t, err)

	defer func() { _ = unsubscribe() }()

	e.waitOutput(execution.ID, "one")
	close(release)
	e.waitStatus(execution.ID, model.ExecutionStatusSuccess)

	require.Eventually(t, func() bool {
		mu.Lock()
		defer mu.Unlock()

		var content strings.Builder

		for _, event := range events {
			if event.Type == dispatch.ExecutionEventOutput {
				content.WriteString(event.Content)
			}
		}

		return strings.Contains(content.String(), "two\n")
	}, 10*time.Second, 20*time.Millisecond, "events of a job on another instance should arrive")
}

func TestHAAJobSurvivesTheInstanceHoldingItsRunnerGoingAway(t *testing.T) {
	e := newHAEnv(t)

	started := make(chan struct{})
	release := make(chan struct{})

	var jobs atomic.Int32

	e.startClient(func(_ context.Context, _ dispatch.JobAssignPayload, output func(string)) error {
		if jobs.Add(1) > 1 {
			return nil
		}

		output("line1\n")
		close(started)
		<-release
		output("line2\n")
		output("line3\n")

		return nil
	})

	e.waitRunner("idle")

	execution := e.newExecution(e.a)

	<-started
	e.waitOutput(execution.ID, "line1")
	e.waitStatus(execution.ID, model.ExecutionStatusRunning)

	// a goes away, the load balancer sends the runner to b.
	e.setBackend(e.b)
	e.a.stop()

	require.Eventually(t, func() bool { return e.runnerStatus() == "busy" }, 20*time.Second, 20*time.Millisecond,
		"the runner reconnected to b with its job, so it is busy, not %s", e.runnerStatus())
	require.Equal(t, model.ExecutionStatusRunning, e.status(execution.ID), "the job is not failed by the failover")

	close(release)

	e.waitStatus(execution.ID, model.ExecutionStatusSuccess)

	text, rows := e.output(execution.ID)

	require.Equal(t, "line1\nline2\nline3\n", text)

	ids := map[string]bool{}

	for _, row := range rows {
		require.False(t, ids[row.ID], "chunk %s stored twice", row.ID)

		ids[row.ID] = true
	}

	e.waitRunner("idle")

	// And the runner is usable on b afterwards.
	next := e.newExecution(e.b)

	e.waitStatus(next.ID, model.ExecutionStatusSuccess)
}

func TestHALateCleanupOfTheOldInstanceKeepsTheRunnerOnline(t *testing.T) {
	e := newHAEnv(t)

	// The runner is connected to a, then shows up at b, e.g. because the
	// load balancer moved it, while a has not noticed yet that its old
	// connection is gone.
	old := e.dialRunner(e.a, "session")

	e.waitRunner("idle")

	e.dialRunner(e.b, "session")

	time.Sleep(300 * time.Millisecond)

	// Now a notices, and cleans up after the connection.
	_ = old.CloseNow()

	time.Sleep(500 * time.Millisecond)

	require.Never(t, func() bool { return e.runnerStatus() == "offline" }, time.Second, 20*time.Millisecond,
		"the runner is connected to b, a must not take it offline")

	// Which shows in the work it gets.
	execution := e.newExecution(e.b)

	require.Eventually(t, func() bool { return e.status(execution.ID) == model.ExecutionStatusStarting }, 10*time.Second, 20*time.Millisecond,
		"the runner should be handed the execution, is %s", e.status(execution.ID))
}

func TestHAANATSOutageDoesNotLoseDispatchesAndShowsInReadiness(t *testing.T) {
	e := newHAEnv(t)

	e.startClient(func(_ context.Context, _ dispatch.JobAssignPayload, output func(string)) error {
		output("done\n")

		return nil
	})

	e.waitRunner("idle")

	e.nats.Shutdown()
	e.nats.WaitForShutdown()

	require.Eventually(t, func() bool {
		return e.a.broker.Ready(context.Background()) != nil && e.b.broker.Ready(context.Background()) != nil
	}, 10*time.Second, 20*time.Millisecond, "both instances should notice the queue is gone")

	// Created while there is no queue at all.
	execution := e.newExecution(e.b)

	e.nats = startNATS(t, e.natsLoc)

	require.Eventually(t, func() bool {
		return e.a.broker.Ready(context.Background()) == nil && e.b.broker.Ready(context.Background()) == nil
	}, 20*time.Second, 50*time.Millisecond, "both instances should reconnect to the queue")

	// What was published meanwhile only arrives if the receiving instance
	// happened to be back before the sending one, the queue forgets
	// everything nobody listens to. The watchdog hands out what got lost.
	if !waitFor(5*time.Second, func() bool { return e.status(execution.ID) == model.ExecutionStatusSuccess }) {
		t.Log("the dispatch from the outage was lost, as the queue is allowed to, leaving it to the watchdog")

		require.Equal(t, model.ExecutionStatusStarting, e.status(execution.ID))

		_, err := e.b.storage.Handle().NewUpdate().
			Model((*model.Execution)(nil)).
			Set("updated_at = ?", time.Now().Add(-2*dispatch.WatchdogDeadline)).
			Where("id = ?", execution.ID).
			Exec(context.Background())
		require.NoError(t, err)

		reset, err := e.b.hub.Watchdog(context.Background())
		require.NoError(t, err)
		require.Equal(t, 1, reset)
	}

	e.waitStatus(execution.ID, model.ExecutionStatusSuccess)

	// And dispatching keeps working afterwards.
	next := e.newExecution(e.a)

	e.waitStatus(next.ID, model.ExecutionStatusSuccess)
}

func TestHATwoSchedulersTriggerADueRunOnce(t *testing.T) {
	e := newHAEnv(t)

	ctx := context.Background()

	var before int

	count := func() int {
		n, err := e.a.storage.Handle().NewSelect().Model((*model.Execution)(nil)).Count(ctx)
		require.NoError(t, err)

		return int(n)
	}

	before = count()

	schedules, _, err := e.a.storage.Schedules.List(ctx, e.project.ID, model.ListParams{})
	require.NoError(t, err)
	require.NotEmpty(t, schedules)

	// Due for a minute already, of a cron that runs every minute.
	_, err = e.a.storage.Handle().NewUpdate().
		Model((*model.Schedule)(nil)).
		Set("active = ?", true).
		Set("cron = ?", "* * * * *").
		Set("next_run_at = ?", time.Now().Add(-5*time.Second).UTC().Truncate(time.Second)).
		Where("id = ?", schedules[0].ID).
		Exec(ctx)
	require.NoError(t, err)

	_, err = e.a.storage.Handle().NewUpdate().
		Model((*model.Schedule)(nil)).
		Set("active = ?", false).
		Where("id != ?", schedules[0].ID).
		Exec(ctx)
	require.NoError(t, err)

	first := scheduler.New(e.a.storage.Schedules, 15*time.Second, 10*time.Minute)
	second := scheduler.New(e.b.storage.Schedules, 15*time.Second, 10*time.Minute)

	var (
		wg        sync.WaitGroup
		triggered atomic.Int32
	)

	for _, s := range []*scheduler.Scheduler{first, second, first, second} {
		wg.Add(1)

		go func() {
			defer wg.Done()

			n, err := s.Tick(ctx)

			assert.NoError(t, err)

			triggered.Add(int32(n))
		}()
	}

	wg.Wait()

	require.Equal(t, int32(1), triggered.Load(), "exactly one of the schedulers triggers the run")
	require.Equal(t, before+1, count())
}
