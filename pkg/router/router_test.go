package router

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/gexec/gexec/pkg/api/v1"
	"github.com/gexec/gexec/pkg/authn"
	"github.com/gexec/gexec/pkg/authn/dex"
	"github.com/gexec/gexec/pkg/authz"
	"github.com/gexec/gexec/pkg/config"
	"github.com/gexec/gexec/pkg/store"
	"github.com/gexec/gexec/pkg/upload"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"
)

// The embedded issuer is served by the router, a user signs in there with the
// password of the bootstrap admin and the API accepts the token.
func TestEmbeddedIssuerThroughTheRouter(t *testing.T) {
	ctx := context.Background()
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

	_, err = storage.Migrate(ctx)
	require.NoError(t, err)
	require.NoError(t, storage.Admin("root", "root@example.com"))

	cfg := config.Defaults()
	cfg.Server.Host = "http://gexec.test"
	cfg.Auth.Mode = config.AuthModeEmbedded

	embedded, err := dex.New(ctx, cfg, storage.Handle(), dex.Options{
		PasswordGrant: true,
		Logger:        slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	require.NoError(t, err)
	t.Cleanup(embedded.Close)

	hash, err := bcrypt.GenerateFromPassword([]byte("correct-horse-battery"), 10)
	require.NoError(t, err)
	require.NoError(t, embedded.SetPassword(ctx, "", "root", "root@example.com", string(hash), false))

	issuers, err := authn.Issuers(cfg)
	require.NoError(t, err)

	identity, err := authn.New(issuers, embedded.Client())
	require.NoError(t, err)

	cfg.Upload.Driver = "file"
	cfg.Upload.Path = filepath.Join(dir, "uploads")

	uploads, err := upload.NewFileUpload(cfg.Upload)
	require.NoError(t, err)

	handler, err := Server(cfg, nil, identity, issuers, embedded.Handler(), uploads, storage, nil, nil)
	require.NoError(t, err)

	get := func(target, bearer string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "http://gexec.test"+target, nil)

		if bearer != "" {
			req.Header.Set("Authorization", "Bearer "+bearer)
		}

		res := httptest.NewRecorder()
		handler.ServeHTTP(res, req)

		return res
	}

	// The discovery document names the issuer the SPA is told about.
	res := get("/dex/.well-known/openid-configuration", "")
	require.Equal(t, http.StatusOK, res.Code)
	require.Contains(t, res.Body.String(), `"issuer": "http://gexec.test/dex"`)

	res = get("/api/v1/auth/config", "")
	require.Equal(t, http.StatusOK, res.Code)
	require.Contains(t, res.Body.String(), "http://gexec.test/dex")
	require.Contains(t, res.Body.String(), `"client_id":"web"`)

	// Sign in with the password of the admin at the issuer.
	form := url.Values{
		"grant_type": {"password"},
		"client_id":  {authn.WebClientID},
		"username":   {"root@example.com"},
		"password":   {"correct-horse-battery"},
		"scope":      {"openid email profile groups"},
	}

	req := httptest.NewRequest(http.MethodPost, "http://gexec.test/dex/token", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	res = httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	require.Equal(t, http.StatusOK, res.Code)

	var body struct {
		IDToken     string `json:"id_token"`
		AccessToken string `json:"access_token"`
	}

	require.NoError(t, json.Unmarshal(res.Body.Bytes(), &body))

	for _, bearer := range []string{body.IDToken, body.AccessToken} {
		res = get("/api/v1/profile/self", bearer)
		require.Equal(t, http.StatusOK, res.Code)
		require.Contains(t, res.Body.String(), `"username":"root"`)
		require.Contains(t, res.Body.String(), `"admin":true`)
	}

	require.Equal(t, http.StatusUnauthorized, get("/api/v1/profile/self", "").Code)
	require.Equal(t, http.StatusUnauthorized, get("/api/v1/profile/self", body.IDToken+"x").Code)
}

// A contract whose operations cannot be authorized must not be served, the
// router reports it and the start command ends the process.
func TestServerFailsWhenTheContractCannotBeLoaded(t *testing.T) {
	cfg := config.Defaults()

	for name, tc := range map[string]struct {
		change func(*openapi3.T)
		want   error
	}{
		"operation without a rule": {
			change: func(spec *openapi3.T) {
				delete(spec.Paths.Find("/projects").Get.Extensions, v1.ExtensionAuthz)
			},
			want: v1.ErrNoAuthz,
		},
		"rule with an unknown key": {
			change: func(spec *openapi3.T) {
				spec.Paths.Find("/projects").Get.Extensions[v1.ExtensionAuthz] = map[string]any{"authenticated": true, "bogus": 1}
			},
			want: v1.ErrInvalidAuthz,
		},
	} {
		t.Run(name, func(t *testing.T) {
			original := loadContract

			t.Cleanup(func() { loadContract = original })

			loadContract = func() (*openapi3.T, error) {
				spec, err := original()

				if err == nil {
					tc.change(spec)
				}

				return spec, err
			}

			mux, err := Server(cfg, nil, nil, nil, nil, nil, nil, nil, nil)

			require.Error(t, err)
			require.Nil(t, mux)
			require.ErrorIs(t, err, tc.want)
		})
	}
}
