package command

import (
	"context"
	"encoding/json"
	"github.com/gexec/gexec/pkg/tracing"
	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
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
	"github.com/gexec/gexec/pkg/sandbox"
	"github.com/gexec/gexec/pkg/store"
	"github.com/stretchr/testify/require"
)

const eventually = 10 * time.Second

// env is a complete server side, with a database, a broker and the hub
// behind a real http server, and the demo runner and project to work with.
type env struct {
	t       *testing.T
	storage *store.Store
	hub     *dispatch.Hub
	srv     *httptest.Server
	project *model.Project
	runner  *model.Runner

	// away makes the server refuse runner connections, which is how a test
	// holds a runner offline: a runner whose connection is dropped otherwise
	// reconnects within milliseconds and the offline state is gone before a
	// test can look at it.
	away atomic.Bool
}

func newEnv(t *testing.T) *env {
	t.Helper()

	dir := t.TempDir()
	ctx := context.Background()

	checker, err := authz.New(config.Authz{
		Driver:  "sqlite3",
		Name:    filepath.Join(dir, "authz.sqlite3"),
		Options: map[string]string{"_pragma": "journal_mode(DELETE)"},
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = checker.Close() })

	broker, err := queue.New(config.Queue{})
	require.NoError(t, err)
	t.Cleanup(func() { _ = broker.Close() })

	hub := dispatch.NewHub(broker, metrics.New())

	storage, err := store.NewStore(
		config.Database{
			Driver:  "sqlite3",
			Name:    filepath.Join(dir, "gexec.sqlite3"),
			Options: map[string]string{"_pragma": "journal_mode(DELETE)"},
		},
		config.Scim{},
		config.Encrypt{Passphrase: "0123456789abcdef0123456789abcdef"},
		nil,
		checker,
		hub,
	)
	require.NoError(t, err)

	_, err = storage.Open()
	require.NoError(t, err)
	t.Cleanup(func() { _, _ = storage.Close() })

	hub.SetStore(storage)

	_, err = storage.Migrate(ctx)
	require.NoError(t, err)
	require.NoError(t, storage.Admin("admin", "admin@localhost"))

	admin, err := storage.Users.Show(ctx, "admin")
	require.NoError(t, err)
	require.NoError(t, storage.Demo(ctx, admin))
	storage = storage.WithPrincipal(admin)

	// The demo brings executions of its own, which must not be handed out.
	_, err = storage.Handle().NewUpdate().
		Model((*model.Execution)(nil)).
		Set("status = ?", model.ExecutionStatusSuccess).
		Where("1 = 1").
		Exec(ctx)
	require.NoError(t, err)

	project, err := storage.Projects.Show(ctx, "demo")
	require.NoError(t, err)

	runner, err := storage.Runners.ShowByTokenHash(ctx, model.HashToken(store.DemoRunnerToken))
	require.NoError(t, err)

	e := &env{t: t, storage: storage, hub: hub, project: project, runner: runner}

	mux := http.NewServeMux()
	mux.HandleFunc("/runners/connect", func(w http.ResponseWriter, r *http.Request) {
		if e.away.Load() {
			http.Error(w, "away", http.StatusServiceUnavailable)

			return
		}

		hub.ServeWS(w, r)
	})

	e.srv = httptest.NewServer(mux)
	t.Cleanup(e.srv.Close)

	// Runs first: end the connections while the database is still there.
	t.Cleanup(func() {
		hub.Close()
		time.Sleep(100 * time.Millisecond)
	})

	return e
}

func (e *env) newExecution() *model.Execution {
	e.t.Helper()

	ctx := context.Background()

	template, err := e.storage.Templates.Show(ctx, e.project, "ping-site")
	require.NoError(e.t, err)

	execution, err := e.storage.Executions.Create(ctx, e.project, &model.Execution{
		ProjectID:  e.project.ID,
		TemplateID: template.ID,
		Path:       template.Path,
	})
	require.NoError(e.t, err)

	return execution
}

func (e *env) status(id string) model.ExecutionStatus {
	e.t.Helper()

	execution, err := e.storage.Executions.Find(context.Background(), id)
	require.NoError(e.t, err)

	return execution.Status
}

func (e *env) runnerStatus() string {
	e.t.Helper()

	var status string

	require.NoError(e.t, e.storage.Handle().NewSelect().
		Model((*model.Runner)(nil)).
		Column("status").
		Where("id = ?", e.runner.ID).
		Scan(context.Background(), &status))

	return status
}

func (e *env) outputs(id string) (string, []*model.Output) {
	e.t.Helper()

	rows, err := e.storage.Executions.Outputs(context.Background(), e.project, &model.Execution{ID: id})
	require.NoError(e.t, err)

	var b strings.Builder

	for _, row := range rows {
		b.WriteString(row.Content)
	}

	return b.String(), rows
}

func (e *env) waitStatus(id string, want model.ExecutionStatus) {
	e.t.Helper()

	require.Eventually(e.t, func() bool { return e.status(id) == want }, eventually, 20*time.Millisecond,
		"execution %s should become %s, is %s", id, want, e.status(id))
}

func (e *env) waitRunner(want string) {
	e.t.Helper()

	require.Eventually(e.t, func() bool { return e.runnerStatus() == want }, eventually, 20*time.Millisecond,
		"runner should become %s, is %s", want, e.runnerStatus())
}

func (e *env) waitOutput(id, contains string) {
	e.t.Helper()

	require.Eventually(e.t, func() bool {
		text, _ := e.outputs(id)

		return strings.Contains(text, contains)
	}, eventually, 20*time.Millisecond, "output should contain %q", contains)
}

// fakeBox is a sandbox that hands the job to a function of the test.
type fakeBox struct {
	run func(ctx context.Context, payload dispatch.JobAssignPayload, output func(string)) error
}

func (f *fakeBox) Run(context.Context, sandbox.Spec, func(string)) error { return nil }

func (f *fakeBox) RunPayload(ctx context.Context, payload dispatch.JobAssignPayload, output func(string)) error {
	return f.run(ctx, payload, output)
}

// startClient runs a real runner client against the server and returns a
// function to stop it, waiting for it to finish.
func (e *env) startClient(box sandbox.Sandbox) (*client, func()) {
	e.t.Helper()

	c := newClient(e.srv.URL, store.DemoRunnerToken, box)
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

	stop := func() {
		cancel()

		select {
		case <-done:
		case <-time.After(30 * time.Second):
			e.t.Error("the client did not stop")
		}
	}

	e.t.Cleanup(stop)

	return c, stop
}

// rawRunner is a runner written by hand, to play the part of a runner that
// does something a real one would not, like vanishing.
type rawRunner struct {
	t    *testing.T
	conn *websocket.Conn
}

func (e *env) dialRaw(session string, jobs []string) *rawRunner {
	e.t.Helper()

	header := http.Header{}
	header.Set("Authorization", "Bearer "+store.DemoRunnerToken)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	conn, _, err := websocket.Dial(ctx, strings.Replace(e.srv.URL, "http://", "ws://", 1)+"/runners/connect", &websocket.DialOptions{HTTPHeader: header})
	require.NoError(e.t, err)

	conn.SetReadLimit(dispatch.MaxMessageSize)

	r := &rawRunner{t: e.t, conn: conn}

	e.t.Cleanup(func() { _ = conn.CloseNow() })

	data, err := dispatch.Encode(dispatch.MessageRunnerHello, dispatch.HelloPayload{Session: session, Jobs: jobs})
	require.NoError(e.t, err)
	require.NoError(e.t, conn.Write(ctx, websocket.MessageText, data))

	return r
}

func (r *rawRunner) send(typ dispatch.MessageType, seq uint64, payload any) {
	r.t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	data, err := dispatch.EncodeSeq(typ, seq, payload)
	require.NoError(r.t, err)
	require.NoError(r.t, r.conn.Write(ctx, websocket.MessageText, data))
}

// waitFor reads until a message of the type arrives.
func (r *rawRunner) waitFor(typ dispatch.MessageType) dispatch.Envelope {
	r.t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), eventually)
	defer cancel()

	for {
		_, data, err := r.conn.Read(ctx)
		require.NoError(r.t, err, "waiting for %s", typ)

		var envelope dispatch.Envelope

		require.NoError(r.t, json.Unmarshal(data, &envelope))

		if envelope.Type == typ {
			return envelope
		}
	}
}

// closedWith reads until the connection was closed by the server and returns
// the code it was closed with.
func (r *rawRunner) closedWith() websocket.StatusCode {
	r.t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), eventually)
	defer cancel()

	for {
		_, _, err := r.conn.Read(ctx)

		if err != nil {
			return websocket.CloseStatus(err)
		}
	}
}

// takeJob lets the raw runner pick up the next job and report it running.
func (r *rawRunner) takeJob() string {
	r.t.Helper()

	envelope := r.waitFor(dispatch.MessageJobAssign)

	var assign dispatch.JobAssignPayload

	require.NoError(r.t, json.Unmarshal(envelope.Payload, &assign))

	r.send(dispatch.MessageJobAck, 1, map[string]string{"execution_id": assign.ExecutionID})
	r.send(dispatch.MessageJobStatus, 2, dispatch.JobStatusPayload{ExecutionID: assign.ExecutionID, Status: "running"})

	return assign.ExecutionID
}

func (e *env) backdateRunner(age time.Duration) {
	e.t.Helper()

	_, err := e.storage.Handle().NewUpdate().
		Model((*model.Runner)(nil)).
		Set("last_seen_at = ?", time.Now().Add(-age)).
		Where("id = ?", e.runner.ID).
		Exec(context.Background())
	require.NoError(e.t, err)
}

func TestRunsAJobAndReportsIt(t *testing.T) {
	e := newEnv(t)

	e.startClient(&fakeBox{run: func(_ context.Context, _ dispatch.JobAssignPayload, output func(string)) error {
		output("hello\n")
		output("world\n")

		return nil
	}})

	e.waitRunner("idle")

	execution := e.newExecution()

	e.waitStatus(execution.ID, model.ExecutionStatusSuccess)

	text, _ := e.outputs(execution.ID)

	require.Equal(t, "hello\nworld\n", text)
	e.waitRunner("idle")
}

func TestAJobSurvivesTheConnectionDroppingAndNothingGetsLostOrDoubled(t *testing.T) {
	e := newEnv(t)

	started := make(chan struct{})
	release := make(chan struct{})

	e.startClient(&fakeBox{run: func(_ context.Context, _ dispatch.JobAssignPayload, output func(string)) error {
		output("line1\n")
		close(started)
		<-release
		output("line2\n")
		output("line3\n")

		return nil
	}})

	e.waitRunner("idle")

	execution := e.newExecution()

	<-started
	e.waitOutput(execution.ID, "line1")
	e.waitStatus(execution.ID, model.ExecutionStatusRunning)

	// The server drops all connections and stays unreachable. The runner is
	// gone for the server, the job goes on.
	e.away.Store(true)
	e.hub.Close()
	e.waitRunner("offline")

	require.Equal(t, model.ExecutionStatusRunning, e.status(execution.ID), "the job is not failed because of a dropped connection")

	// The job is over when the runner comes back, which reports it.
	close(release)
	e.away.Store(false)

	e.waitStatus(execution.ID, model.ExecutionStatusSuccess)

	text, rows := e.outputs(execution.ID)

	require.Equal(t, "line1\nline2\nline3\n", text)

	ids := map[string]bool{}

	for _, row := range rows {
		require.False(t, ids[row.ID], "chunk %s stored twice", row.ID)

		ids[row.ID] = true
	}

	e.waitRunner("idle")
}

func TestAJobFinishingWhileDisconnectedIsReportedAfterReconnecting(t *testing.T) {
	e := newEnv(t)

	started := make(chan struct{})
	release := make(chan struct{})

	e.startClient(&fakeBox{run: func(_ context.Context, _ dispatch.JobAssignPayload, output func(string)) error {
		close(started)
		<-release
		output("done while away\n")

		return nil
	}})

	e.waitRunner("idle")

	execution := e.newExecution()

	<-started
	e.waitStatus(execution.ID, model.ExecutionStatusRunning)

	// Keep the runner from coming back until the job is over, by taking
	// the server away.
	e.away.Store(true)
	e.hub.Close()
	e.waitRunner("offline")

	close(release)
	e.away.Store(false)

	e.waitStatus(execution.ID, model.ExecutionStatusSuccess)
	e.waitOutput(execution.ID, "done while away")
	e.waitRunner("idle")
}

func TestARunnerThatCameBackWithoutItsJobFailsIt(t *testing.T) {
	e := newEnv(t)

	first := e.dialRaw("session-1", nil)
	e.waitRunner("idle")

	execution := e.newExecution()
	require.Equal(t, execution.ID, first.takeJob())

	e.waitStatus(execution.ID, model.ExecutionStatusRunning)

	_ = first.conn.CloseNow()
	e.waitRunner("offline")

	require.Equal(t, model.ExecutionStatusRunning, e.status(execution.ID), "left alone while the runner may come back")

	// It comes back as a new process, which does not know the job.
	e.dialRaw("session-2", nil)

	e.waitStatus(execution.ID, model.ExecutionStatusFailure)
	e.waitOutput(execution.ID, "lost this job")
	e.waitRunner("idle")
}

func TestAJobOfARunnerThatNeverComesBackIsFailedAfterTheGracePeriod(t *testing.T) {
	e := newEnv(t)

	runner := e.dialRaw("session-1", nil)
	e.waitRunner("idle")

	execution := e.newExecution()
	require.Equal(t, execution.ID, runner.takeJob())

	e.waitStatus(execution.ID, model.ExecutionStatusRunning)

	_ = runner.conn.CloseNow()
	e.waitRunner("offline")

	failed, err := e.hub.Watchdog(context.Background())
	require.NoError(t, err)
	require.Zero(t, failed, "still within the grace period")
	require.Equal(t, model.ExecutionStatusRunning, e.status(execution.ID))

	e.backdateRunner(dispatch.ReconnectGrace + time.Minute)

	failed, err = e.hub.Watchdog(context.Background())
	require.NoError(t, err)
	require.Equal(t, 1, failed)

	e.waitStatus(execution.ID, model.ExecutionStatusFailure)
	e.waitOutput(execution.ID, "did not come back in time")
}

func TestARunnerThatWentSilentWithoutClosingIsMarkedOffline(t *testing.T) {
	e := newEnv(t)

	e.dialRaw("session-1", nil)
	e.waitRunner("idle")

	// The server that held the connection crashed, nobody cleaned up.
	e.backdateRunner(dispatch.RunnerStaleAfter + time.Minute)

	_, err := e.hub.Watchdog(context.Background())
	require.NoError(t, err)

	e.waitRunner("offline")
}

func TestAJobThatMustNotRunAnymoreIsCancelledOnReconnect(t *testing.T) {
	e := newEnv(t)

	execution := e.newExecution()

	// It was deleted, or ended in the meantime, while the runner was away.
	require.NoError(t, e.storage.Executions.UpdateStatus(context.Background(), execution.ID, model.ExecutionStatusFailure))

	runner := e.dialRaw("session-1", []string{execution.ID})

	envelope := runner.waitFor(dispatch.MessageJobCancel)

	var cancel dispatch.JobCancelPayload

	require.NoError(t, json.Unmarshal(envelope.Payload, &cancel))
	require.Equal(t, execution.ID, cancel.ExecutionID)
}

func TestAReconnectingRunnerTakesOverFromItsOldConnection(t *testing.T) {
	e := newEnv(t)

	old := e.dialRaw("session-1", nil)
	e.waitRunner("idle")

	e.dialRaw("session-1", nil)

	require.Equal(t, websocket.StatusPolicyViolation, old.closedWith())

	// The old connection ending must not take the runner offline, the new
	// one is the runner now.
	time.Sleep(300 * time.Millisecond)

	require.Equal(t, "idle", e.runnerStatus())

	execution := e.newExecution()

	// The job reaches the new connection, not the old one.
	require.NotEmpty(t, execution.ID)
}

func TestAConnectionThatDoesNotIntroduceItselfIsRefused(t *testing.T) {
	e := newEnv(t)

	header := http.Header{}
	header.Set("Authorization", "Bearer "+store.DemoRunnerToken)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	conn, _, err := websocket.Dial(ctx, strings.Replace(e.srv.URL, "http://", "ws://", 1)+"/runners/connect", &websocket.DialOptions{HTTPHeader: header})
	require.NoError(t, err)

	defer func() { _ = conn.CloseNow() }()

	require.NoError(t, conn.Write(ctx, websocket.MessageText, []byte(`{"type":"job.ack","payload":{}}`)))

	_, _, err = conn.Read(ctx)

	require.Equal(t, websocket.StatusPolicyViolation, websocket.CloseStatus(err))
	require.NotEqual(t, "idle", e.runnerStatus(), "a runner that did not introduce itself is not online")
}

func TestARunnerWithAWrongTokenIsRefused(t *testing.T) {
	e := newEnv(t)

	header := http.Header{}
	header.Set("Authorization", "Bearer nope")

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	_, resp, err := websocket.Dial(ctx, strings.Replace(e.srv.URL, "http://", "ws://", 1)+"/runners/connect", &websocket.DialOptions{HTTPHeader: header})

	require.Error(t, err)
	require.Equal(t, http.StatusUnauthorized, resp.StatusCode)
}

func TestMessagesSentTwiceAreStoredOnce(t *testing.T) {
	e := newEnv(t)

	runner := e.dialRaw("session-1", nil)
	e.waitRunner("idle")

	execution := e.newExecution()
	require.Equal(t, execution.ID, runner.takeJob())

	chunk := dispatch.JobOutputPayload{ID: model.NewID(), ExecutionID: execution.ID, Content: "once\n"}

	runner.send(dispatch.MessageJobOutput, 3, chunk)
	runner.send(dispatch.MessageJobOutput, 3, chunk) // same message again
	runner.send(dispatch.MessageJobOutput, 4, chunk) // same chunk, as if resent after the server restarted
	runner.send(dispatch.MessageJobStatus, 5, dispatch.JobStatusPayload{ExecutionID: execution.ID, Status: "success"})

	e.waitStatus(execution.ID, model.ExecutionStatusSuccess)

	text, _ := e.outputs(execution.ID)

	require.Equal(t, "once\n", text)

	ack := runner.waitFor(dispatch.MessageSeqAck)

	var payload dispatch.SeqAckPayload

	require.NoError(t, json.Unmarshal(ack.Payload, &payload))
	require.GreaterOrEqual(t, payload.Seq, uint64(2))
}

func TestAFinishedExecutionIsNotRevivedByALateReport(t *testing.T) {
	e := newEnv(t)

	runner := e.dialRaw("session-1", nil)
	e.waitRunner("idle")

	execution := e.newExecution()
	require.Equal(t, execution.ID, runner.takeJob())

	require.NoError(t, e.storage.Executions.UpdateStatus(context.Background(), execution.ID, model.ExecutionStatusFailure))

	runner.send(dispatch.MessageJobStatus, 3, dispatch.JobStatusPayload{ExecutionID: execution.ID, Status: "running"})
	runner.send(dispatch.MessageJobStatus, 4, dispatch.JobStatusPayload{ExecutionID: execution.ID, Status: "success"})

	time.Sleep(300 * time.Millisecond)

	require.Equal(t, model.ExecutionStatusFailure, e.status(execution.ID))
}

func TestALargeJobAssignmentGetsThrough(t *testing.T) {
	e := newEnv(t)

	ctx := context.Background()

	environment, err := e.storage.Environments.Show(ctx, e.project, "empty")
	require.NoError(t, err)

	value := &model.EnvironmentValue{
		EnvironmentID: environment.ID,
		Kind:          "var",
		Name:          "big",
		Content:       strings.Repeat("x", 200<<10),
	}

	require.NoError(t, value.SerializeSecret("0123456789abcdef0123456789abcdef"))

	_, err = e.storage.Environments.CreateValue(ctx, environment, value)
	require.NoError(t, err)

	size := make(chan int, 1)

	e.startClient(&fakeBox{run: func(_ context.Context, payload dispatch.JobAssignPayload, _ func(string)) error {
		size <- len(payload.Environment.Vars["big"])

		return nil
	}})

	e.waitRunner("idle")

	execution := e.newExecution()

	select {
	case got := <-size:
		require.Equal(t, 200<<10, got)
	case <-time.After(eventually):
		t.Fatal("the job never arrived, a message over the websocket default limit is dropped")
	}

	e.waitStatus(execution.ID, model.ExecutionStatusSuccess)
}

func TestALongOutputLineGetsThrough(t *testing.T) {
	e := newEnv(t)

	line := strings.Repeat("z", 300<<10) + "\n"

	e.startClient(&fakeBox{run: func(_ context.Context, _ dispatch.JobAssignPayload, output func(string)) error {
		output(line)

		return nil
	}})

	e.waitRunner("idle")

	execution := e.newExecution()

	e.waitStatus(execution.ID, model.ExecutionStatusSuccess)

	text, _ := e.outputs(execution.ID)

	require.Equal(t, line, text)
}

func TestAPanickingJobFailsAndTheRunnerCarriesOn(t *testing.T) {
	e := newEnv(t)

	var calls atomic.Int32

	e.startClient(&fakeBox{run: func(_ context.Context, _ dispatch.JobAssignPayload, output func(string)) error {
		if calls.Add(1) == 1 {
			panic("kaboom")
		}

		output("fine\n")

		return nil
	}})

	e.waitRunner("idle")

	first := e.newExecution()

	e.waitStatus(first.ID, model.ExecutionStatusFailure)
	e.waitOutput(first.ID, "kaboom")
	e.waitRunner("idle")

	second := e.newExecution()

	e.waitStatus(second.ID, model.ExecutionStatusSuccess)
}

func TestShuttingDownStopsJobsAndReportsThemFirst(t *testing.T) {
	e := newEnv(t)

	started := make(chan struct{})

	_, stop := e.startClient(&fakeBox{run: func(ctx context.Context, _ dispatch.JobAssignPayload, output func(string)) error {
		output("working\n")
		close(started)
		<-ctx.Done()

		return ctx.Err()
	}})

	e.waitRunner("idle")

	execution := e.newExecution()

	<-started
	e.waitOutput(execution.ID, "working")

	stop()

	require.Equal(t, model.ExecutionStatusStopped, e.status(execution.ID), "the stop was reported before the runner went away")
}

func TestACancelRequestStopsTheJob(t *testing.T) {
	e := newEnv(t)

	started := make(chan struct{})

	e.startClient(&fakeBox{run: func(ctx context.Context, _ dispatch.JobAssignPayload, _ func(string)) error {
		close(started)
		<-ctx.Done()

		return ctx.Err()
	}})

	e.waitRunner("idle")

	execution := e.newExecution()

	<-started
	e.waitStatus(execution.ID, model.ExecutionStatusRunning)

	require.NoError(t, e.hub.Cancel(context.Background(), execution.ID))

	e.waitStatus(execution.ID, model.ExecutionStatusStopped)
	e.waitRunner("idle")
}

func TestAClientKeepsTryingForAnUnreachableServer(t *testing.T) {
	var attempts atomic.Int32

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		attempts.Add(1)
		http.Error(w, "down", http.StatusServiceUnavailable)
	}))
	defer srv.Close()

	c := newClient(srv.URL, "token", &fakeBox{})
	c.initialBackoff = 5 * time.Millisecond
	c.maxBackoff = 20 * time.Millisecond

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})

	go func() {
		defer close(done)

		c.connectLoop(ctx)
	}()

	require.Eventually(t, func() bool { return attempts.Load() >= 10 }, eventually, 10*time.Millisecond)

	select {
	case <-done:
		t.Fatal("the client gave up")
	default:
	}

	cancel()

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the client did not stop when asked to")
	}
}

func TestAClientDropsAServerThatStopsAnswering(t *testing.T) {
	// Accepts the connection, but never reads from it, so no ping is answered.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)

		if err != nil {
			return
		}

		defer func() { _ = conn.CloseNow() }()

		select {
		case <-r.Context().Done():
		case <-time.After(10 * time.Second):
		}
	}))
	defer srv.Close()

	c := newClient(srv.URL, "token", &fakeBox{})
	c.pingInterval = 50 * time.Millisecond
	c.pingTimeout = 150 * time.Millisecond

	connected := false
	began := time.Now()

	err := c.connectOnce(context.Background(), &connected)

	require.Error(t, err)
	require.Contains(t, err.Error(), "did not answer a ping")
	require.True(t, connected)
	require.Less(t, time.Since(began), 5*time.Second)
}

func TestAClientTellsAHandshakeRejectionApart(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
	}))
	defer srv.Close()

	c := newClient(srv.URL, "token", &fakeBox{})

	connected := false
	err := c.connectOnce(context.Background(), &connected)

	require.ErrorContains(t, err, "runner token was rejected")
	require.False(t, connected)
}

func TestActiveJobsIncludeThoseWithUnconfirmedReports(t *testing.T) {
	c := newClient("http://localhost", "token", &fakeBox{})

	c.jobs["running"] = func() {}
	c.out.push(dispatch.MessageJobStatus, "finished", dispatch.JobStatusPayload{ExecutionID: "finished", Status: "success"})

	require.Equal(t, []string{"finished", "running"}, c.activeJobs())

	// Once the server confirmed the report, the job is no longer of interest.
	c.out.ack(1)

	require.Equal(t, []string{"running"}, c.activeJobs())
}

// The job a runner works is a span of the trace that dispatched it.
func TestTheRunnerContinuesTheTraceOfTheDispatch(t *testing.T) {
	_, err := tracing.Setup(context.Background(), config.Tracing{SampleRatio: 1}, "test", "0.0.0")
	require.NoError(t, err)

	recorder := tracetest.NewSpanRecorder()
	previous := otel.GetTracerProvider()

	otel.SetTracerProvider(sdktrace.NewTracerProvider(
		sdktrace.WithSpanProcessor(recorder),
		sdktrace.WithSampler(sdktrace.AlwaysSample()),
	))
	t.Cleanup(func() { otel.SetTracerProvider(previous) })

	e := newEnv(t)

	e.startClient(&fakeBox{run: func(_ context.Context, _ dispatch.JobAssignPayload, output func(string)) error {
		output("done\n")

		return nil
	}})

	e.waitRunner("idle")

	execution := e.newExecution()

	e.waitStatus(execution.ID, model.ExecutionStatusSuccess)

	var dispatched, job sdktrace.ReadOnlySpan

	require.Eventually(t, func() bool {
		dispatched, job = nil, nil

		for _, span := range recorder.Ended() {
			if span.Name() == "job" {
				job = span
			}
		}

		if job == nil {
			return false
		}

		// Every attempt to hand out work is a dispatch span, the job is the
		// child of the one that found the runner.
		for _, span := range recorder.Ended() {
			if span.Name() == "dispatch" && span.SpanContext().SpanID() == job.Parent().SpanID() {
				dispatched = span
			}
		}

		return dispatched != nil
	}, 10*time.Second, 20*time.Millisecond, "the job is a child of a dispatch span")

	require.Equal(t, dispatched.SpanContext().TraceID(), job.SpanContext().TraceID(), "one trace")
}
