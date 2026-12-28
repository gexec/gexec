package v1

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/gexec/gexec/pkg/authz"
	"github.com/gexec/gexec/pkg/middleware/current"
	"github.com/gexec/gexec/pkg/model"
	"github.com/go-chi/chi/v5"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

const authorizeSpec = `
openapi: "3.0.0"
info: {title: test, version: "1"}
paths:
  /open:
    get:
      operationId: Open
      x-authz: {public: true}
      responses: {"200": {description: ok}}
  /me:
    get:
      operationId: Me
      x-authz: {authenticated: true}
      responses: {"200": {description: ok}}
  /projects:
    get:
      operationId: Projects
      x-authz: {authenticated: true, list: project}
      responses: {"200": {description: ok}}
  /projects/{project_id}:
    get:
      operationId: Project
      x-authz: {relation: user, object: "project:{project_id}"}
      responses: {"200": {description: ok}}
    put:
      operationId: Both
      x-authz:
        relation: admin
        object: "project:{project_id}"
        also:
          - {relation: user, object: "group:{project_id}"}
      responses: {"200": {description: ok}}
  /runners:
    get:
      operationId: Runners
      x-authz: {relation: admin, object: "platform:gexec"}
      responses: {"200": {description: ok}}
`

func authorizeOperations(t *testing.T) Operations {
	t.Helper()

	spec, err := openapi3.NewLoader().LoadFromData([]byte(authorizeSpec))
	require.NoError(t, err)

	operations, err := LoadOperations(spec)
	require.NoError(t, err)

	return operations
}

func TestEveryOperationOfTheContractHasARule(t *testing.T) {
	spec, err := GetSpec()
	require.NoError(t, err)

	operations, err := LoadOperations(spec)
	require.NoError(t, err)
	require.NotEmpty(t, operations)

	for _, op := range operations {
		require.NotEmpty(t, op.ID)

		if op.Public {
			continue
		}

		// An operation of a project always names the project as its object.
		if len(op.Params) > 0 && op.Params[0] == "project_id" {
			require.Equal(t, "project:{project_id}", op.Rule.Object, op.ID)
		}
	}
}

func TestOperationWithoutRuleIsRefused(t *testing.T) {
	spec, err := openapi3.NewLoader().LoadFromData([]byte(`
openapi: "3.0.0"
info: {title: test, version: "1"}
paths:
  /open:
    get:
      operationId: Open
      responses: {"200": {description: ok}}
`))
	require.NoError(t, err)

	_, err = LoadOperations(spec)
	require.ErrorIs(t, err, ErrNoAuthz)
}

func TestInvalidRulesAreRefused(t *testing.T) {
	for name, rule := range map[string]string{
		"nothing":       "{}",
		"two kinds":     "{public: true, authenticated: true}",
		"relation only": "{relation: user}",
		"list only":     "{relation: user, object: 'project:1', list: project}",
		"no type":       "{relation: user, object: '1'}",
	} {
		t.Run(name, func(t *testing.T) {
			spec, err := openapi3.NewLoader().LoadFromData([]byte(`
openapi: "3.0.0"
info: {title: test, version: "1"}
paths:
  /open:
    get:
      operationId: Open
      x-authz: ` + rule + `
      responses: {"200": {description: ok}}
`))
			require.NoError(t, err)

			_, err = LoadOperations(spec)
			require.ErrorIs(t, err, ErrInvalidAuthz)
		})
	}
}

func TestAuthorizerMiddleware(t *testing.T) {
	admin := &model.User{ID: "root", Admin: true}
	member := &model.User{ID: "member"}

	tests := []struct {
		name      string
		method    string
		path      string
		user      *model.User
		allowed   bool
		checkErr  error
		checked   int
		status    int
		loaded    bool
		failCount float64
	}{
		{name: "public without a user", method: "GET", path: "/open", status: 200},
		{name: "authenticated without a user", method: "GET", path: "/me", status: 401},
		{name: "authenticated", method: "GET", path: "/me", user: member, status: 200},
		{name: "list is scoped by the handler", method: "GET", path: "/projects", user: member, status: 200},
		{name: "relation allowed", method: "GET", path: "/projects/p1", user: member, allowed: true, checked: 1, status: 200, loaded: true},
		{name: "relation denied is not found", method: "GET", path: "/projects/p1", user: member, checked: 1, status: 404, loaded: true},
		{name: "backend error never passes", method: "GET", path: "/projects/p1", user: member, checkErr: errors.New("down"), checked: 1, status: 503, failCount: 1, loaded: true},
		{name: "admin passes without a check", method: "GET", path: "/projects/p1", user: admin, status: 200, loaded: true},
		{name: "also needs both", method: "PUT", path: "/projects/p1", user: member, allowed: true, checked: 2, status: 200, loaded: true},
		{name: "platform for admins", method: "GET", path: "/runners", user: admin, status: 200},
		{name: "platform for members is forbidden", method: "GET", path: "/runners", user: member, status: 403},
		{name: "unknown operation fails closed", method: "DELETE", path: "/open", user: admin, status: 405},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			checker := authz.NewMockChecker(ctrl)

			checker.EXPECT().
				Check(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).
				Return(tt.allowed, tt.checkErr).
				Times(tt.checked)

			failures := prometheus.NewCounterVec(prometheus.CounterOpts{Name: "failures"}, []string{"relation"})
			loaded := false

			authorizer := NewAuthorizer(
				authorizeOperations(t),
				checker,
				func(ctx context.Context, _ *http.Request, _ *Operation) (context.Context, int, string) {
					loaded = true

					return ctx, 0, ""
				},
				nil,
				"/api/v1",
				failures,
			)

			router := chi.NewRouter()
			router.Use(current.Middleware)
			router.Use(func(next http.Handler) http.Handler {
				return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					if tt.user != nil {
						current.SetUser(r.Context(), tt.user)
					}

					next.ServeHTTP(w, r)
				})
			})

			router.Route("/api/v1", func(r chi.Router) {
				// Like the generated wrapper, the middleware runs inside the
				// route so that the pattern of the route is known.
				ok := authorizer.Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
					w.WriteHeader(http.StatusOK)
				})).ServeHTTP

				r.Get("/open", ok)
				r.Get("/me", ok)
				r.Get("/projects", ok)
				r.Get("/projects/{project_id}", ok)
				r.Put("/projects/{project_id}", ok)
				r.Get("/runners", ok)
			})

			res := httptest.NewRecorder()
			router.ServeHTTP(res, httptest.NewRequest(tt.method, "/api/v1"+tt.path, nil))

			require.Equal(t, tt.status, res.Code)
			require.Equal(t, tt.loaded, loaded)
			require.Equal(t, tt.failCount, testutil.ToFloat64(failures.WithLabelValues("user")))
		})
	}
}

func TestAuthorizerRefusesARouteOutsideTheContract(t *testing.T) {
	authorizer := NewAuthorizer(authorizeOperations(t), nil, nil, nil, "/api/v1", nil)

	router := chi.NewRouter()
	router.Use(current.Middleware)
	router.Get("/api/v1/unknown", authorizer.Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})).ServeHTTP)

	res := httptest.NewRecorder()
	router.ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/api/v1/unknown", nil))

	require.Equal(t, http.StatusForbidden, res.Code)
}

func TestAuthorizerAnswersTheStatusOfTheLoader(t *testing.T) {
	authorizer := NewAuthorizer(
		authorizeOperations(t),
		nil,
		func(ctx context.Context, _ *http.Request, _ *Operation) (context.Context, int, string) {
			return ctx, http.StatusNotFound, "Failed to find project"
		},
		nil,
		"/api/v1",
		nil,
	)

	router := chi.NewRouter()
	router.Use(current.Middleware)
	router.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			current.SetUser(r.Context(), &model.User{ID: "root", Admin: true})
			next.ServeHTTP(w, r)
		})
	})
	router.Get("/api/v1/projects/{project_id}", authorizer.Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})).ServeHTTP)

	res := httptest.NewRecorder()
	router.ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/api/v1/projects/p1", nil))

	require.Equal(t, http.StatusNotFound, res.Code)
}

func TestAuthorizerResolvesEveryGeneratedRoute(t *testing.T) {
	spec, err := GetSpec()
	require.NoError(t, err)

	operations, err := LoadOperations(spec)
	require.NoError(t, err)

	for _, root := range []string{"/", "/gexec"} {
		t.Run(root, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			checker := authz.NewMockChecker(ctrl)
			checker.EXPECT().
				Check(gomock.Any(), "user:member", gomock.Any(), gomock.Any()).
				Return(false, nil).
				AnyTimes()

			base := path.Join(root, "api", "v1")
			authorizer := NewAuthorizer(operations, checker, nil, nil, base, nil)

			router := chi.NewRouter()
			router.Use(current.Middleware)
			router.Use(func(next http.Handler) http.Handler {
				return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					current.SetUser(r.Context(), &model.User{ID: "member"})
					next.ServeHTTP(w, r)
				})
			})

			router.Route(root, func(rt chi.Router) {
				rt.Route("/api/v1", func(rt chi.Router) {
					HandlerWithOptions(&API{}, ChiServerOptions{
						BaseRouter:  rt,
						Middlewares: []MiddlewareFunc{authorizer.Middleware},
					})
				})
			})

			// Every project route is refused with 404 for a member without
			// access, which only happens if the rule was found.
			for _, op := range operations {
				if op.Public || len(op.Params) == 0 || op.Params[0] != "project_id" {
					continue
				}

				target := paramPattern.ReplaceAllString(op.Path, "x")
				res := httptest.NewRecorder()
				router.ServeHTTP(res, httptest.NewRequest(op.Method, base+target, nil))

				require.Equal(t, http.StatusNotFound, res.Code, op.ID)
			}
		})
	}
}

func TestAuthorizerAlsoChecksFailLikeTheFirst(t *testing.T) {
	tests := []struct {
		name   string
		second func() (bool, error)
		status int
		failed float64
	}{
		{name: "denied", second: func() (bool, error) { return false, nil }, status: 404},
		{name: "undecidable", second: func() (bool, error) { return false, errors.New("down") }, status: 503, failed: 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			checker := authz.NewMockChecker(ctrl)

			gomock.InOrder(
				checker.EXPECT().Check(gomock.Any(), "user:member", "admin", "project:p1").Return(true, nil),
				checker.EXPECT().Check(gomock.Any(), "user:member", "user", "group:p1").DoAndReturn(
					func(context.Context, string, string, string) (bool, error) { return tt.second() },
				),
			)

			failures := prometheus.NewCounterVec(prometheus.CounterOpts{Name: "failures"}, []string{"relation"})
			authorizer := NewAuthorizer(authorizeOperations(t), checker, nil, nil, "/api/v1", failures)

			router := chi.NewRouter()
			router.Use(current.Middleware)
			router.Use(func(next http.Handler) http.Handler {
				return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					current.SetUser(r.Context(), &model.User{ID: "member"})
					next.ServeHTTP(w, r)
				})
			})
			router.Put("/api/v1/projects/{project_id}", authorizer.Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusOK)
			})).ServeHTTP)

			res := httptest.NewRecorder()
			router.ServeHTTP(res, httptest.NewRequest(http.MethodPut, "/api/v1/projects/p1", nil))

			require.Equal(t, tt.status, res.Code)
			require.Equal(t, tt.failed, testutil.ToFloat64(failures.WithLabelValues("user")))
		})
	}
}

func TestListingAnswersUnavailableWhenTheBackendFails(t *testing.T) {
	failures := prometheus.NewCounterVec(prometheus.CounterOpts{Name: "failures"}, []string{"relation"})
	api := &API{failures: failures}

	res := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/projects", nil)

	require.False(t, api.undecidable(res, req, errors.New("database is gone")))
	require.Equal(t, float64(0), testutil.ToFloat64(failures.WithLabelValues("list")))

	err := fmt.Errorf("%w: %w", authz.ErrUndecidable, errors.New("down"))

	require.True(t, api.undecidable(res, req, err))
	require.Equal(t, http.StatusServiceUnavailable, res.Code)
	require.Equal(t, float64(1), testutil.ToFloat64(failures.WithLabelValues("list")))
}

func TestSessionOperationsAreTheCredentialOnes(t *testing.T) {
	spec, err := GetSpec()
	require.NoError(t, err)

	operations, err := LoadOperations(spec)
	require.NoError(t, err)

	found := []string{}

	for _, op := range operations {
		if op.Rule.Session {
			found = append(found, op.ID)
		}
	}

	require.ElementsMatch(t, []string{
		"ListProfileTokens", "CreateProfileToken", "DeleteProfileToken",
		"ListServiceAccounts", "CreateServiceAccount", "UpdateServiceAccount", "DeleteServiceAccount",
		"ListServiceAccountTokens", "CreateServiceAccountToken", "DeleteServiceAccountToken",
	}, found)
}

func TestAuthorizerLoadsTheRecordsBeforeItAsksForTheRelation(t *testing.T) {
	ctrl := gomock.NewController(t)
	checker := authz.NewMockChecker(ctrl)

	// A record that does not exist answers 404 and never reaches the check.
	checker.EXPECT().Check(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Times(0)

	authorizer := NewAuthorizer(
		authorizeOperations(t),
		checker,
		func(ctx context.Context, _ *http.Request, _ *Operation) (context.Context, int, string) {
			return ctx, http.StatusNotFound, "Failed to find project"
		},
		nil,
		"/api/v1",
		nil,
	)

	res := serveAs(t, authorizer, &model.User{ID: "member"}, "/api/v1/projects/{project_id}", "/api/v1/projects/ghost")

	require.Equal(t, http.StatusNotFound, res.Code)
}

func TestAuthorizerAsksForTheIDOfTheRecordNotTheSlugOfThePath(t *testing.T) {
	ctrl := gomock.NewController(t)
	checker := authz.NewMockChecker(ctrl)

	checker.EXPECT().
		Check(gomock.Any(), "user:member", "user", "project:01JPROJECT").
		Return(true, nil).
		Times(1)

	authorizer := NewAuthorizer(
		authorizeOperations(t),
		checker,
		nil,
		func(_ context.Context, kind, fallback string) string {
			if kind == "project" && fallback == "my-slug" {
				return "01JPROJECT"
			}

			return fallback
		},
		"/api/v1",
		nil,
	)

	res := serveAs(t, authorizer, &model.User{ID: "member"}, "/api/v1/projects/{project_id}", "/api/v1/projects/my-slug")

	require.Equal(t, http.StatusOK, res.Code)
}

func TestAuthorizerRefusesNonAdminsOnPlatformObjectsBeforeLoading(t *testing.T) {
	loaded := false

	authorizer := NewAuthorizer(
		authorizeOperations(t),
		nil,
		func(ctx context.Context, _ *http.Request, _ *Operation) (context.Context, int, string) {
			loaded = true

			return ctx, 0, ""
		},
		nil,
		"/api/v1",
		nil,
	)

	res := serveAs(t, authorizer, &model.User{ID: "member"}, "/api/v1/runners", "/api/v1/runners")

	require.Equal(t, http.StatusForbidden, res.Code)
	require.False(t, loaded)
}

func serveAs(t *testing.T, authorizer *Authorizer, user *model.User, pattern, target string) *httptest.ResponseRecorder {
	t.Helper()

	router := chi.NewRouter()
	router.Use(current.Middleware)
	router.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			current.SetUser(r.Context(), user)
			next.ServeHTTP(w, r)
		})
	})
	router.Get(pattern, authorizer.Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})).ServeHTTP)

	res := httptest.NewRecorder()
	router.ServeHTTP(res, httptest.NewRequest(http.MethodGet, target, nil))

	return res
}

func TestStrictRulesRefuseWhatTheModelDoesNotKnow(t *testing.T) {
	for name, tc := range map[string]struct{ authz, path, security string }{
		"unknown key":          {"{authenticated: true, bogus: 1}", "/x", ""},
		"unknown object type":  {"{relation: user, object: 'pack:{id}'}", "/x/{id}", ""},
		"unknown relation":     {"{relation: viewer, object: 'project:{id}'}", "/x/{id}", ""},
		"param not in path":    {"{relation: user, object: 'project:{id}'}", "/x", ""},
		"platform needs admin": {"{relation: user, object: 'platform:gexec'}", "/x", ""},
		"public with security": {"{public: true}", "/x", "security: [{Bearer: []}]"},
		"security dropped":     {"{authenticated: true}", "/x", "security: []"},
		"session on public":    {"{public: true, session: true}", "/x", ""},
	} {
		t.Run(name, func(t *testing.T) {
			spec, err := openapi3.NewLoader().LoadFromData([]byte(`
openapi: "3.0.0"
info: {title: test, version: "1"}
paths:
  ` + tc.path + `:
    get:
      operationId: Op
      x-authz: ` + tc.authz + `
      ` + tc.security + `
      responses: {"200": {description: ok}}
components:
  securitySchemes:
    Bearer: {type: http, scheme: bearer}
`))
			require.NoError(t, err)

			_, err = LoadOperations(spec)
			require.ErrorIs(t, err, ErrInvalidAuthz)
		})
	}
}

func TestABadContractListsAllItsProblems(t *testing.T) {
	spec, err := openapi3.NewLoader().LoadFromData([]byte(`
openapi: "3.0.0"
info: {title: test, version: "1"}
paths:
  /a:
    get:
      operationId: A
      responses: {"200": {description: ok}}
  /b:
    get:
      operationId: B
      x-authz: {relation: viewer, object: "project:{id}"}
      responses: {"200": {description: ok}}
`))
	require.NoError(t, err)

	_, err = LoadOperations(spec)
	require.ErrorIs(t, err, ErrNoAuthz)
	require.ErrorIs(t, err, ErrInvalidAuthz)
}

func TestTheObjectTypesAreTheOnesOfTheAuthorizationModel(t *testing.T) {
	model, err := os.ReadFile("../../authz/model.fga")
	require.NoError(t, err)

	for kind := range ruleObjectTypes {
		require.Contains(t, string(model), "type "+kind+"\n", kind)
	}
}
