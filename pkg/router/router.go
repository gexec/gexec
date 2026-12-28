package router

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"os"
	"path"
	"strings"
	"time"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	v1 "github.com/gexec/gexec/pkg/api/v1"
	"github.com/gexec/gexec/pkg/authn"
	"github.com/gexec/gexec/pkg/config"
	"github.com/gexec/gexec/pkg/dispatch"
	"github.com/gexec/gexec/pkg/handler"
	"github.com/gexec/gexec/pkg/health"
	"github.com/gexec/gexec/pkg/metrics"
	"github.com/gexec/gexec/pkg/middleware/current"
	"github.com/gexec/gexec/pkg/middleware/header"
	"github.com/gexec/gexec/pkg/queue"
	"github.com/gexec/gexec/pkg/scim"
	"github.com/gexec/gexec/pkg/store"
	"github.com/gexec/gexec/pkg/tracing"
	"github.com/gexec/gexec/pkg/upload"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/render"
	"github.com/go-openapi/runtime/server-middleware/docui"
	cgmw "github.com/oapi-codegen/nethttp-middleware"
)

// Server initializes the routing of the server.
func Server(
	cfg *config.Config,
	registry *metrics.Metrics,
	identity *authn.Authn,
	uploads upload.Upload,
	storage *store.Store,
	hub *dispatch.Hub,
	jobs queue.Broker,
) *chi.Mux {
	mux := chi.NewRouter()

	mux.Use(timeoutExceptStreams(60 * time.Second))
	mux.Use(middleware.RequestID)
	mux.Use(tracing.Middleware)
	mux.Use(middleware.ClientIPFromRemoteAddr)
	mux.Use(middleware.Recoverer)
	mux.Use(header.Version)
	mux.Use(header.Cache)
	mux.Use(header.Secure)
	mux.Use(header.Options)

	mux.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
			start := time.Now()

			defer func() {
				duration := time.Since(start)

				slog.Debug(
					"",
					slog.Duration("duration", duration),
					slog.String("ip", r.RemoteAddr),
					slog.String("method", r.Method),
					slog.String("path", r.URL.Path),
					slog.String("request_id", middleware.GetReqID(r.Context())),
					slog.Int("size", ww.BytesWritten()),
					slog.Int("status", ww.Status()),
					slog.String("trace_id", tracing.TraceID(r.Context())),
				)
			}()

			next.ServeHTTP(ww, r)
		})
	})

	mux.Use(render.SetContentType(render.ContentTypeJSON))
	mux.Use(current.Middleware)

	mux.Route(cfg.Server.Root, func(root chi.Router) {
		if cfg.Scim.Enabled {
			srv, err := scim.New(
				scim.WithRoot(
					path.Join(
						cfg.Server.Root,
						"api",
						"scim",
						"v2",
					),
				),
				scim.WithStore(
					storage.Handle(),
				),
				scim.WithConfig(
					cfg.Scim,
				),
			).Server()

			if err != nil {
				slog.Error(
					"Failed to linitialize scim server",
					slog.Any("error", err),
				)
			}

			root.Mount("/api/scim/v2", srv)
		}

		root.Route("/api/v1", func(r chi.Router) {
			swagger, err := v1.GetSpec()

			if err != nil {
				slog.Error(
					"Failed to load openapi spec",
					slog.Any("error", err),
					slog.String("version", "v1"),
				)
			}

			swagger.Servers = openapi3.Servers{
				{
					URL: path.Join(
						cfg.Server.Root,
						"api",
						"v1",
					),
				},
			}

			if cfg.Server.Docs {
				r.Get("/spec", func(w http.ResponseWriter, r *http.Request) {
					render.Status(r, http.StatusOK)
					render.JSON(w, r, swagger)
				})

				r.Handle("/docs", docui.SwaggerUI(
					nil,
					docui.WithUIBasePath(
						path.Join(
							cfg.Server.Root,
							"api",
							"v1",
						),
					),
					docui.WithSpecURL(
						path.Join(
							cfg.Server.Root,
							"api",
							"v1",
							"spec",
						),
					),
				))
			}

			apiv1 := v1.New(
				cfg,
				registry,
				identity,
				uploads,
				storage,
				hub,
				jobs,
			)

			operations, err := v1.LoadOperations(swagger)

			if err != nil {
				slog.Error(
					"Failed to load the authorization of the openapi spec",
					slog.Any("error", err),
					slog.String("version", "v1"),
				)

				os.Exit(1)
			}

			authorizer := apiv1.Authorizer(
				operations,
				path.Join(
					cfg.Server.Root,
					"api",
					"v1",
				),
			)

			validated := r.With(cgmw.OapiRequestValidatorWithOptions(
				swagger,
				&cgmw.Options{
					SilenceServersWarning: true,
					Options: openapi3filter.Options{
						AuthenticationFunc: apiv1.Authentication,
					},
					ErrorHandler: func(w http.ResponseWriter, message string, statusCode int) {
						w.Header().Set("Content-Type", "application/json")
						w.WriteHeader(statusCode)

						_ = json.NewEncoder(w).Encode(v1.Notification{
							Message: v1.ToPtr(message),
							Status:  v1.ToPtr(statusCode),
						})
					},
				},
			))

			// The route table is the contract: every route is registered
			// from the generated server interface, authorization and the
			// loading of the records of the path come from the x-authz rule
			// of the operation.
			v1.HandlerWithOptions(apiv1, v1.ChiServerOptions{
				BaseRouter: validated,
				Middlewares: []v1.MiddlewareFunc{
					htmlProviders,
					authorizer.Middleware,
				},
				ErrorHandlerFunc: func(w http.ResponseWriter, r *http.Request, err error) {
					apiv1.RenderNotify(w, r, v1.Notification{
						Message: v1.ToPtr(err.Error()),
						Status:  v1.ToPtr(http.StatusBadRequest),
					})
				},
			})

			r.Handle("/storage/*", uploads.Handler(
				path.Join(
					cfg.Server.Root,
					"api",
					"v1",
					"storage",
				),
			))
		})

		// Runner websocket connections are wired directly here rather than
		// through the OpenAPI-generated v1 API below — websockets aren't
		// expressible in openapi/v1.yaml the same way REST endpoints are.
		// The connection is long-lived by design; its lifetime is governed
		// by dispatch.Hub using its own context, not the request context
		// mux.Use(middleware.Timeout(...)) above attaches to r.Context().
		root.Get("/runners/connect", hub.ServeWS)

		handlers := handler.New(cfg)
		root.Get("/", handlers.Index())
		root.Get("/favicon.svg", handlers.Favicon())
		root.Get("/config.json", handlers.Config())
		root.Get("/manifest.json", handlers.Manifest())
		root.Handle("/assets/*", handlers.Assets())
		root.NotFound(handlers.Index())
	})

	return mux
}

// Metrics initializes the routing of metrics and health. The readiness probe
// reports unavailable as long as any of the given checks fails.
func Metrics(
	cfg *config.Config,
	registry *metrics.Metrics,
	checks ...health.Check,
) *chi.Mux {
	mux := chi.NewRouter()

	registry.Registry.MustRegister(health.NewCollector(registry.Namespace, checks...))

	mux.Use(middleware.Timeout(60 * time.Second))
	mux.Use(middleware.RequestID)
	mux.Use(middleware.ClientIPFromRemoteAddr)
	mux.Use(middleware.Recoverer)
	mux.Use(header.Version)
	mux.Use(header.Cache)
	mux.Use(header.Secure)
	mux.Use(header.Options)

	mux.Route("/", func(root chi.Router) {
		root.Get("/metrics", registry.Handler())

		if cfg.Metrics.Pprof {
			root.Mount("/debug", middleware.Profiler())
		}

		root.Get("/healthz", health.Live())
		root.Get("/readyz", health.Ready(checks...))
	})

	return mux
}

// htmlProviders answers the browser redirects of the identity provider flow
// as html, everything else of the contract is json.
func htmlProviders(next http.Handler) http.Handler {
	html := render.SetContentType(render.ContentTypeHTML)(next)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		route := chi.RouteContext(r.Context()).RoutePattern()

		if strings.HasSuffix(route, "/callback") || strings.HasSuffix(route, "/request") {
			html.ServeHTTP(w, r)

			return
		}

		next.ServeHTTP(w, r)
	})
}

// timeoutExceptStreams applies the regular request timeout to everything but
// the long-lived server-sent event streams, which end on their own once the
// followed execution is done or the client goes away.
func timeoutExceptStreams(timeout time.Duration) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		limited := middleware.Timeout(timeout)(next)

		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.HasSuffix(r.URL.Path, "/stream") {
				next.ServeHTTP(w, r)

				return
			}

			limited.ServeHTTP(w, r)
		})
	}
}
