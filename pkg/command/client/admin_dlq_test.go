package command

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	v1 "github.com/gexec/gexec/pkg/api/v1"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/require"
)

func dlqClient(t *testing.T, handler http.HandlerFunc) (*Client, *cobra.Command) {
	t.Helper()

	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)

	child, err := v1.NewClientWithResponses(srv.URL)
	require.NoError(t, err)

	ccmd := &cobra.Command{Use: "test"}
	ccmd.SetContext(t.Context())

	return &Client{ClientWithResponses: child}, ccmd
}

func TestAdminDlqList(t *testing.T) {
	client, ccmd := dlqClient(t, func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/admin/dead-letters", r.URL.Path)
		require.Equal(t, "desc", r.URL.Query().Get("order"))

		w.Header().Set("Content-Type", "application/json")

		_ = json.NewEncoder(w).Encode(v1.DeadLettersResponse{
			Total: 1,
			DeadLetters: []v1.DeadLetter{
				{Sequence: 7, Queue: "cleanup", Error: "boom", Attempts: 5, Size: 3},
			},
		})
	})

	var out bytes.Buffer

	require.NoError(t, adminDlqList(ccmd, client, &out, adminDlqListBind{Format: tmplAdminDlqList, Order: "desc"}))
	require.Contains(t, out.String(), "7")
	require.Contains(t, out.String(), "cleanup")
	require.Contains(t, out.String(), "boom")

	require.Error(t, adminDlqList(ccmd, client, &out, adminDlqListBind{Format: tmplAdminDlqList, Order: "sideways"}))
}

func TestAdminDlqListForbidden(t *testing.T) {
	client, ccmd := dlqClient(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		_ = json.NewEncoder(w).Encode(v1.Notification{Message: v1.ToPtr("Only admins can access this resource")})
	})

	err := adminDlqList(ccmd, client, &bytes.Buffer{}, adminDlqListBind{Format: tmplAdminDlqList, Order: "asc"})
	require.EqualError(t, err, "Only admins can access this resource")
}

func TestAdminDlqRetryAndDiscard(t *testing.T) {
	var calls []string

	client, ccmd := dlqClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, r.Method+" "+r.URL.Path)

		w.Header().Set("Content-Type", "application/json")

		if r.URL.Path == "/admin/dead-letters/9" || r.URL.Path == "/admin/dead-letters/9/retry" {
			w.WriteHeader(http.StatusNotFound)
			_ = json.NewEncoder(w).Encode(v1.Notification{Message: v1.ToPtr("Failed to find dead letter")})

			return
		}

		_ = json.NewEncoder(w).Encode(v1.Notification{Message: v1.ToPtr("ok")})
	})

	require.NoError(t, adminDlqRetryAction(ccmd, []string{"3"}, client))
	require.NoError(t, adminDlqDiscardAction(ccmd, []string{"4"}, client))
	require.EqualError(t, adminDlqRetryAction(ccmd, []string{"9"}, client), "Failed to find dead letter")
	require.EqualError(t, adminDlqDiscardAction(ccmd, []string{"9"}, client), "Failed to find dead letter")
	require.Error(t, adminDlqRetryAction(ccmd, []string{"x"}, client))
	require.Error(t, adminDlqDiscardAction(ccmd, []string{"0"}, client))

	require.Equal(t, []string{
		"POST /admin/dead-letters/3/retry",
		"DELETE /admin/dead-letters/4",
		"POST /admin/dead-letters/9/retry",
		"DELETE /admin/dead-letters/9",
	}, calls)
}

func TestAdminDlqCommandsAreRegistered(t *testing.T) {
	found, _, err := rootCmd.Find([]string{"admin", "dlq", "retry"})
	require.NoError(t, err)
	require.Equal(t, "retry", found.Name())
}

func TestWithTokenAuthSendsAccessTokensAsBearer(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	require.NoError(t, WithTokenAuth("gxt_abc")(t.Context(), req))
	require.Equal(t, "Bearer gxt_abc", req.Header.Get("Authorization"))
	require.Empty(t, req.Header.Get("X-API-Key"))

	req = httptest.NewRequest(http.MethodGet, "/", nil)
	require.NoError(t, WithTokenAuth("session")(t.Context(), req))
	require.Equal(t, "session", req.Header.Get("X-API-Key"))
	require.Empty(t, req.Header.Get("Authorization"))

	req = httptest.NewRequest(http.MethodGet, "/", nil)
	require.NoError(t, WithTokenAuth("")(t.Context(), req))
	require.Empty(t, req.Header)

	require.Equal(t, "b", firstNonEmpty("", "b", "c"))
}
