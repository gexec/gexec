package v1

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"testing"
	"time"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/gexec/gexec/pkg/authn"
	"github.com/gexec/gexec/pkg/authn/dex"
	"github.com/gexec/gexec/pkg/authz"
	"github.com/gexec/gexec/pkg/config"
	"github.com/gexec/gexec/pkg/middleware/current"
	"github.com/gexec/gexec/pkg/model"
	"github.com/gexec/gexec/pkg/store"
	"github.com/gexec/gexec/pkg/token"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/render"
	cgmw "github.com/oapi-codegen/nethttp-middleware"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"
)

const sessionSecret = "0123456789abcdef0123456789abcdef"

// testPassword is the password of every local user of the test issuer.
const testPassword = "correct-horse-battery"

type tokenEnv struct {
	t       *testing.T
	storage *store.Store
	router  http.Handler
	admin   *model.User
	member  *model.User
	issuer  *dex.Embedded
	api     *API
}

func newTokenEnv(t *testing.T) *tokenEnv {
	t.Helper()

	return newTokenEnvWith(t, nil)
}

// newTokenEnvWith changes the configuration before the server is built.
func newTokenEnvWith(t *testing.T, mutate func(*config.Config)) *tokenEnv {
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
		config.Encrypt{Passphrase: sessionSecret},
		nil,
		checker,
		nil,
	)
	require.NoError(t, err)

	_, err = storage.Open()
	require.NoError(t, err)
	t.Cleanup(func() { _, _ = storage.Close() })

	_, err = storage.Migrate(context.Background())
	require.NoError(t, err)

	cfg := config.Defaults()
	cfg.Server.Host = "http://gexec.test"
	cfg.Auth.Mode = config.AuthModeEmbedded
	cfg.Auth.Dex.LocalUsers = true

	if mutate != nil {
		mutate(cfg)
	}

	issuer, err := dex.New(context.Background(), cfg, storage.Handle(), dex.Options{PasswordGrant: true, Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
	require.NoError(t, err)
	t.Cleanup(issuer.Close)

	issuers, err := authn.Issuers(cfg)
	require.NoError(t, err)

	identity, err := authn.New(issuers, issuer.Client())
	require.NoError(t, err)

	api := New(cfg, nil, identity, issuers, nil, storage, nil, nil)

	spec, err := GetSpec()
	require.NoError(t, err)

	spec.Servers = openapi3.Servers{{URL: "/api/v1"}}

	operations, err := LoadOperations(spec)
	require.NoError(t, err)

	router := chi.NewRouter()
	router.Use(render.SetContentType(render.ContentTypeJSON))
	router.Use(current.Middleware)
	router.Route("/api/v1", func(r chi.Router) {
		validated := r.With(cgmw.OapiRequestValidatorWithOptions(spec, &cgmw.Options{
			SilenceServersWarning: true,
			Options:               openapi3filter.Options{AuthenticationFunc: api.Authentication},
			ErrorHandler: func(w http.ResponseWriter, message string, statusCode int) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(statusCode)
				_ = json.NewEncoder(w).Encode(Notification{Message: ToPtr(message), Status: ToPtr(statusCode)})
			},
		}))

		HandlerWithOptions(api, ChiServerOptions{
			BaseRouter:  validated,
			Middlewares: []MiddlewareFunc{api.Authorizer(operations, "/api/v1").Middleware},
		})
	})

	ctx := context.Background()

	admin, err := storage.Users.Create(ctx, &model.User{Username: "admin1", Email: "a@example.com", Active: true, Admin: true})
	require.NoError(t, err)

	member, err := storage.Users.Create(ctx, &model.User{Username: "member1", Email: "m@example.com", Active: true})
	require.NoError(t, err)

	hash, err := bcrypt.GenerateFromPassword([]byte(testPassword), 10)
	require.NoError(t, err)

	for _, user := range []*model.User{admin, member} {
		require.NoError(t, issuer.SetPassword(ctx, "", user.Username, user.Email, string(hash), false))
	}

	return &tokenEnv{t: t, storage: storage, router: router, admin: admin, member: member, issuer: issuer, api: api}
}

// session signs the user in at the issuer and returns the access token, the
// credential of a signed in user.
func (e *tokenEnv) session(user *model.User) string {
	e.t.Helper()

	res, err := e.issuer.Client().PostForm(e.issuer.Issuer()+"/token", url.Values{
		"grant_type": {"password"},
		"client_id":  {authn.WebClientID},
		"username":   {user.Email},
		"password":   {testPassword},
		"scope":      {"openid email profile groups"},
	})
	require.NoError(e.t, err)

	defer func() { _ = res.Body.Close() }()

	var body struct {
		AccessToken string `json:"access_token"`
	}

	require.NoError(e.t, json.NewDecoder(res.Body).Decode(&body))
	require.NotEmpty(e.t, body.AccessToken)

	return body.AccessToken
}

func (e *tokenEnv) do(bearer, method, target string, body any) *httptest.ResponseRecorder {
	e.t.Helper()

	var payload bytes.Buffer

	if body != nil {
		require.NoError(e.t, json.NewEncoder(&payload).Encode(body))
	}

	req := httptest.NewRequest(method, "/api/v1"+target, &payload)
	req.Header.Set("Content-Type", "application/json")

	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}

	res := httptest.NewRecorder()
	e.router.ServeHTTP(res, req)

	return res
}

func (e *tokenEnv) mint(user *model.User, scope string) (*model.UserToken, string) {
	e.t.Helper()

	record, secret, err := e.storage.Tokens.Create(context.Background(), user, "test", scope, time.Now().Add(time.Hour))
	require.NoError(e.t, err)

	return record, secret
}

func TestSessionCreatesListsAndRevokesPersonalTokens(t *testing.T) {
	env := newTokenEnv(t)
	jwt := env.session(env.member)

	res := env.do(jwt, http.MethodPost, "/profile/tokens", map[string]any{"name": "laptop", "scope": "read"})
	require.Equal(t, http.StatusOK, res.Code, res.Body.String())
	require.Equal(t, "no-store", res.Header().Get("Cache-Control"))

	var created AccessTokenCreated
	require.NoError(t, json.Unmarshal(res.Body.Bytes(), &created))
	require.True(t, token.IsAccess(created.Token))
	require.Contains(t, created.Token, "gxt_pat_")
	require.NoError(t, token.ValidAccess(created.Token))
	require.EqualValues(t, "read", created.Scope)
	require.NotNil(t, created.ExpiresAt, "a token without an expiry gets the longest lifetime")

	res = env.do(jwt, http.MethodGet, "/profile/tokens", nil)
	require.Equal(t, http.StatusOK, res.Code)
	require.NotContains(t, res.Body.String(), created.Token, "the secret is shown once")
	require.NotContains(t, res.Body.String(), token.HashAccess(created.Token), "nor its hash")

	var listed AccessTokensResponse
	require.NoError(t, json.Unmarshal(res.Body.Bytes(), &listed))
	require.Len(t, listed.Tokens, 1)
	require.Equal(t, created.Token[:14], listed.Tokens[0].Prefix)

	// The token works as its owner.
	res = env.do(created.Token, http.MethodGet, "/profile/self", nil)
	require.Equal(t, http.StatusOK, res.Code, res.Body.String())
	require.Contains(t, res.Body.String(), "member1")

	res = env.do(jwt, http.MethodDelete, "/profile/tokens/"+created.ID, nil)
	require.Equal(t, http.StatusOK, res.Code)

	res = env.do(created.Token, http.MethodGet, "/profile/self", nil)
	require.Equal(t, http.StatusUnauthorized, res.Code)

	res = env.do(jwt, http.MethodDelete, "/profile/tokens/unknown", nil)
	require.Equal(t, http.StatusNotFound, res.Code)
}

func TestTokenLifetimeIsBounded(t *testing.T) {
	env := newTokenEnv(t)
	jwt := env.session(env.member)

	for name, expires := range map[string]time.Time{
		"past":   time.Now().Add(-time.Hour),
		"beyond": time.Now().Add(400 * 24 * time.Hour),
	} {
		res := env.do(jwt, http.MethodPost, "/profile/tokens", map[string]any{"name": name, "expires_at": expires})
		require.Equal(t, http.StatusUnprocessableEntity, res.Code, name)
	}

	res := env.do(jwt, http.MethodPost, "/profile/tokens", map[string]any{"name": "ok", "expires_at": time.Now().Add(24 * time.Hour)})
	require.Equal(t, http.StatusOK, res.Code)

	res = env.do(jwt, http.MethodPost, "/profile/tokens", map[string]any{"name": ""})
	require.Equal(t, http.StatusUnprocessableEntity, res.Code)
}

func TestInvalidTokensAreRefused(t *testing.T) {
	env := newTokenEnv(t)

	expired, expiredSecret, err := env.storage.Tokens.Create(context.Background(), env.member, "old", "", time.Now().Add(-time.Minute))
	require.NoError(t, err)
	require.NotNil(t, expired)

	revoked, revokedSecret := env.mint(env.member, "")
	require.NoError(t, env.storage.Tokens.Revoke(context.Background(), env.member, revoked.ID))

	_, gone := env.mint(env.member, "")
	env.member.Active = false
	_, err = env.storage.Users.Update(context.Background(), env.member)
	require.NoError(t, err)

	for name, secret := range map[string]string{
		"expired":           expiredSecret,
		"revoked":           revokedSecret,
		"deactivated owner": gone,
		"garbage":           "gxt_garbage",
	} {
		res := env.do(secret, http.MethodGet, "/profile/self", nil)
		require.Equal(t, http.StatusUnauthorized, res.Code, name)
		require.NotContains(t, res.Body.String(), secret, name)
	}
}

func TestTokenCannotMintOrListCredentials(t *testing.T) {
	env := newTokenEnv(t)
	_, secret := env.mint(env.member, "")

	for _, call := range []struct{ method, target string }{
		{http.MethodPost, "/profile/tokens"},
		{http.MethodGet, "/profile/tokens"},
		{http.MethodDelete, "/profile/tokens/x"},
	} {
		res := env.do(secret, call.method, call.target, map[string]any{"name": "x"})
		require.Equal(t, http.StatusForbidden, res.Code, call.method+" "+call.target)
	}
}

func TestTokenNeverExceedsItsOwner(t *testing.T) {
	env := newTokenEnv(t)
	_, secret := env.mint(env.member, "")

	// A member is no platform admin, with or without a token.
	require.Equal(t, http.StatusForbidden, env.do(env.session(env.member), http.MethodGet, "/runners", nil).Code)
	require.Equal(t, http.StatusForbidden, env.do(secret, http.MethodGet, "/runners", nil).Code)

	// And a project of somebody else is not found.
	require.Equal(t, http.StatusNotFound, env.do(secret, http.MethodGet, "/projects/unknown", nil).Code)

	// The token of an admin is as powerful as the admin and no more.
	_, adminSecret := env.mint(env.admin, "")
	require.Equal(t, http.StatusOK, env.do(adminSecret, http.MethodGet, "/runners", nil).Code)
}

func TestReadScopeOnlyReads(t *testing.T) {
	env := newTokenEnv(t)
	_, secret := env.mint(env.admin, model.UserTokenScopeRead)

	require.Equal(t, http.StatusOK, env.do(secret, http.MethodGet, "/projects", nil).Code)
	require.Equal(t, http.StatusOK, env.do(secret, http.MethodGet, "/runners", nil).Code)
	require.Equal(t, http.StatusForbidden, env.do(secret, http.MethodPost, "/projects", map[string]any{"name": "x"}).Code)
	require.Equal(t, http.StatusForbidden, env.do(secret, http.MethodGet, "/projects/x/executions/y/purge", nil).Code)

	_, write := env.mint(env.admin, model.UserTokenScopeWrite)
	require.Equal(t, http.StatusOK, env.do(write, http.MethodPost, "/projects", map[string]any{"name": "created", "slug": "created"}).Code)
}

func TestServiceAccountsAreManagedByAdminsAndUseTokens(t *testing.T) {
	env := newTokenEnv(t)
	adminJWT := env.session(env.admin)

	require.Equal(t, http.StatusForbidden, env.do(env.session(env.member), http.MethodPost, "/service-accounts", map[string]any{"username": "bot-one"}).Code)

	res := env.do(adminJWT, http.MethodPost, "/service-accounts", map[string]any{"username": "bot-one", "fullname": "Bot"})
	require.Equal(t, http.StatusOK, res.Code, res.Body.String())

	var account ServiceAccount
	require.NoError(t, json.Unmarshal(res.Body.Bytes(), &account))
	require.True(t, account.Active)

	res = env.do(adminJWT, http.MethodPost, "/service-accounts/"+account.ID+"/tokens", map[string]any{"name": "ci"})
	require.Equal(t, http.StatusOK, res.Code, res.Body.String())

	var created AccessTokenCreated
	require.NoError(t, json.Unmarshal(res.Body.Bytes(), &created))

	require.Contains(t, created.Token, "gxt_sat_")

	// The service account is its own principal.
	res = env.do(created.Token, http.MethodGet, "/profile/self", nil)
	require.Equal(t, http.StatusOK, res.Code)
	require.Contains(t, res.Body.String(), "bot-one")

	// It has no access until it is given some, and cannot manage anything.
	require.Equal(t, http.StatusNotFound, env.do(created.Token, http.MethodGet, "/projects/unknown", nil).Code)
	require.Equal(t, http.StatusForbidden, env.do(created.Token, http.MethodGet, "/service-accounts", nil).Code)
	require.Equal(t, http.StatusForbidden, env.do(created.Token, http.MethodPost, "/service-accounts/"+account.ID+"/tokens", map[string]any{"name": "x"}).Code)

	// People are not listed as service accounts and vice versa.
	res = env.do(adminJWT, http.MethodGet, "/service-accounts", nil)
	require.Equal(t, http.StatusOK, res.Code)
	require.Contains(t, res.Body.String(), "bot-one")
	require.NotContains(t, res.Body.String(), "member1")

	// A user route only addresses people, a service account id is unknown there.
	require.Equal(t, http.StatusNotFound, env.do(adminJWT, http.MethodGet, "/users/"+account.ID, nil).Code)
	require.Equal(t, http.StatusNotFound, env.do(adminJWT, http.MethodGet, "/users/bot-one", nil).Code)
	require.Equal(t, http.StatusOK, env.do(adminJWT, http.MethodGet, "/users/"+env.member.ID, nil).Code)

	// Deactivating revokes the access at once.
	res = env.do(adminJWT, http.MethodPut, "/service-accounts/"+account.ID, map[string]any{"active": false})
	require.Equal(t, http.StatusOK, res.Code, res.Body.String())
	require.Equal(t, http.StatusUnauthorized, env.do(created.Token, http.MethodGet, "/profile/self", nil).Code)

	res = env.do(adminJWT, http.MethodDelete, "/service-accounts/"+account.ID, nil)
	require.Equal(t, http.StatusOK, res.Code)
	require.Equal(t, http.StatusNotFound, env.do(adminJWT, http.MethodGet, "/service-accounts/"+account.ID+"/tokens", nil).Code)
}

func TestAccessTokenWorksAsHeaderAndBearerOnly(t *testing.T) {
	env := newTokenEnv(t)
	_, secret := env.mint(env.member, "")

	for name, set := range map[string]func(*http.Request){
		"header": func(r *http.Request) { r.Header.Set("X-API-Key", secret) },
		"bearer": func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+secret) },
	} {
		t.Run(name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/api/v1/profile/self", nil)
			set(req)

			res := httptest.NewRecorder()
			env.router.ServeHTTP(res, req)

			require.Equal(t, http.StatusOK, res.Code)

			// Credentials of a session are still refused for a token.
			req = httptest.NewRequest(http.MethodGet, "/api/v1/profile/tokens", nil)
			set(req)

			res = httptest.NewRecorder()
			env.router.ServeHTTP(res, req)

			require.Equal(t, http.StatusForbidden, res.Code)
		})
	}

	// Basic authentication is no scheme of the contract any more.
	req := httptest.NewRequest(http.MethodGet, "/api/v1/profile/self", nil)
	req.SetBasicAuth("member", secret)

	res := httptest.NewRecorder()
	env.router.ServeHTTP(res, req)

	require.Equal(t, http.StatusUnauthorized, res.Code)
}

// A path names a record by its id or its slug, the nested ones too.
func TestPathsAcceptIDOrSlug(t *testing.T) {
	env := newTokenEnv(t)
	adminJWT := env.session(env.admin)
	ctx := context.Background()

	storage := env.storage.WithPrincipal(env.admin)

	project, err := storage.Projects.Create(ctx, &model.Project{Name: "Slugged", Slug: "slugged"})
	require.NoError(t, err)

	repository, err := storage.Repositories.Create(ctx, project, &model.Repository{ProjectID: project.ID, Name: "Repo", Slug: "the-repo", URL: "https://example.com/r.git", Branch: "main"})
	require.NoError(t, err)

	for _, target := range []string{
		"/projects/" + project.ID,
		"/projects/slugged",
		"/projects/slugged/repositories/" + repository.ID,
		"/projects/" + project.ID + "/repositories/the-repo",
	} {
		require.Equal(t, http.StatusOK, env.do(adminJWT, http.MethodGet, target, nil).Code, target)
	}

	require.Equal(t, http.StatusNotFound, env.do(adminJWT, http.MethodGet, "/projects/unknown", nil).Code)
	require.Equal(t, http.StatusNotFound, env.do(adminJWT, http.MethodGet, "/projects/slugged/repositories/unknown", nil).Code)
}
