package health

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func ok(context.Context) error { return nil }

func TestLiveChecksNothing(t *testing.T) {
	rec := httptest.NewRecorder()

	Live()(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))

	require.Equal(t, http.StatusOK, rec.Code)
}

func TestReadyIsOKWithoutFailures(t *testing.T) {
	rec := httptest.NewRecorder()

	Ready(Check{Name: "database", Fn: ok})(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))

	require.Equal(t, http.StatusOK, rec.Code)
}

func TestReadyNamesTheFailingChecks(t *testing.T) {
	rec := httptest.NewRecorder()

	Ready(
		Check{Name: "queue", Fn: func(context.Context) error { return errors.New("not connected") }},
		Check{Name: "database", Fn: ok},
		Check{Name: "storage", Fn: func(context.Context) error { return errors.New("denied") }},
	)(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))

	require.Equal(t, http.StatusServiceUnavailable, rec.Code)
	require.Equal(t, "queue: not connected\nstorage: denied", rec.Body.String())
}

func TestRunGivesUpOnHangingChecks(t *testing.T) {
	release := make(chan struct{})
	defer close(release)

	start := time.Now()

	failures := Run(context.Background(), 50*time.Millisecond, []Check{
		{Name: "storage", Fn: func(context.Context) error {
			<-release

			return nil
		}},
	})

	require.Less(t, time.Since(start), time.Second)
	require.Len(t, failures, 1)
	require.ErrorIs(t, failures[0].Err, context.DeadlineExceeded)
}
