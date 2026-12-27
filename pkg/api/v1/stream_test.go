package v1

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gexec/gexec/pkg/authz"
	"github.com/gexec/gexec/pkg/config"
	"github.com/gexec/gexec/pkg/dispatch"
	"github.com/gexec/gexec/pkg/middleware/current"
	"github.com/gexec/gexec/pkg/model"
	"github.com/gexec/gexec/pkg/store"
	"github.com/stretchr/testify/require"
)

type fakeStream struct {
	registered chan func(dispatch.ExecutionEvent)
}

func (f *fakeStream) SubscribeExecution(_ context.Context, _ string, handler func(dispatch.ExecutionEvent)) (func() error, error) {
	f.registered <- handler

	return func() error { return nil }, nil
}

func newStreamAPI(t *testing.T) (*API, *store.Store, *model.Project, *model.User) {
	t.Helper()

	dir := t.TempDir()

	checker, err := authz.New(config.Authz{
		Driver:  "sqlite3",
		Name:    filepath.Join(dir, "authz.sqlite3"),
		Options: map[string]string{"_pragma": "journal_mode(DELETE)"},
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = checker.Close() })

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
		nil,
	)
	require.NoError(t, err)

	_, err = storage.Open()
	require.NoError(t, err)
	t.Cleanup(func() { _, _ = storage.Close() })

	ctx := context.Background()

	_, err = storage.Migrate(ctx)
	require.NoError(t, err)
	require.NoError(t, storage.Admin("admin", "secret", "admin@localhost", config.PasswordPolicyInitial))

	admin, err := storage.Users.Show(ctx, "admin")
	require.NoError(t, err)
	require.NoError(t, storage.Demo(ctx, admin))

	project, err := storage.Projects.Show(ctx, "demo")
	require.NoError(t, err)

	return &API{storage: storage, stream: &fakeStream{registered: make(chan func(dispatch.ExecutionEvent), 1)}}, storage, project, admin
}

func serveStream(api *API, rec http.ResponseWriter, project *model.Project, execution *model.Execution, admin *model.User) {
	ctx := context.WithValue(context.Background(), projectContext, project)
	ctx = context.WithValue(ctx, executionContext, execution)

	current.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		current.SetUser(r.Context(), admin)

		api.StreamProjectExecution(w, r, "", "")
	})).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/stream", nil).WithContext(ctx))
}

func executionWithStatus(t *testing.T, storage *store.Store, project *model.Project, status model.ExecutionStatus) *model.Execution {
	t.Helper()

	records, _, err := storage.Executions.List(context.Background(), project.ID, model.ListParams{})
	require.NoError(t, err)

	for _, record := range records {
		if record.Status == status {
			return record
		}
	}

	t.Fatalf("no execution with status %s", status)

	return nil
}

func TestStreamProjectExecution_FinishedReplaysAndEnds(t *testing.T) {
	api, storage, project, admin := newStreamAPI(t)
	execution := executionWithStatus(t, storage, project, model.ExecutionStatusSuccess)

	rec := httptest.NewRecorder()
	serveStream(api, rec, project, execution, admin)

	body := rec.Body.String()

	require.Equal(t, "text/event-stream", rec.Header().Get("Content-Type"))
	require.Contains(t, body, "event: output")
	require.Contains(t, body, "Cloning")
	require.Contains(t, body, `event: status`)
	require.Contains(t, body, `"status":"success"`)
	require.True(t, strings.HasSuffix(body, "event: done\ndata: {}\n\n"), body)
}

func TestStreamProjectExecution_FollowsLiveEventsUntilDone(t *testing.T) {
	api, storage, project, admin := newStreamAPI(t)
	execution := executionWithStatus(t, storage, project, model.ExecutionStatusRunning)
	stream := api.stream.(*fakeStream)

	rec := httptest.NewRecorder()
	finished := make(chan struct{})

	go func() {
		defer close(finished)

		serveStream(api, rec, project, execution, admin)
	}()

	var handler func(dispatch.ExecutionEvent)

	select {
	case handler = <-stream.registered:
	case <-time.After(5 * time.Second):
		t.Fatal("handler never subscribed")
	}

	handler(dispatch.ExecutionEvent{Type: dispatch.ExecutionEventOutput, ID: "live1", Content: "live line\n"})
	handler(dispatch.ExecutionEvent{Type: dispatch.ExecutionEventStatus, Status: "success"})

	select {
	case <-finished:
	case <-time.After(5 * time.Second):
		t.Fatal("stream did not end after the terminal status")
	}

	body := rec.Body.String()

	require.Contains(t, body, "live line")
	require.Contains(t, body, `"status":"running"`, "the current status is announced first")
	require.Contains(t, body, `"status":"success"`)
	require.True(t, strings.HasSuffix(body, "event: done\ndata: {}\n\n"), body)
}

func TestStreamProjectExecution_DropsDuplicatesOfReplayedOutput(t *testing.T) {
	api, storage, project, admin := newStreamAPI(t)
	execution := executionWithStatus(t, storage, project, model.ExecutionStatusRunning)
	stream := api.stream.(*fakeStream)

	outputs, err := storage.Executions.Outputs(context.Background(), project, execution)
	require.NoError(t, err)
	require.NotEmpty(t, outputs)

	rec := httptest.NewRecorder()
	finished := make(chan struct{})

	go func() {
		defer close(finished)

		serveStream(api, rec, project, execution, admin)
	}()

	handler := <-stream.registered

	handler(dispatch.ExecutionEvent{Type: dispatch.ExecutionEventOutput, ID: outputs[0].ID, Content: "DUPLICATE-MARKER"})
	handler(dispatch.ExecutionEvent{Type: dispatch.ExecutionEventStatus, Status: "failure"})

	<-finished

	require.NotContains(t, rec.Body.String(), "DUPLICATE-MARKER")
}
