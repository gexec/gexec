package router

import (
	"encoding/json"
	"log/slog"
	"net/http"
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
			)

			wrapper := v1.ServerInterfaceWrapper{
				Handler: apiv1,
				ErrorHandlerFunc: func(w http.ResponseWriter, r *http.Request, err error) {
					apiv1.RenderNotify(w, r, v1.Notification{
						Message: v1.ToPtr(err.Error()),
						Status:  v1.ToPtr(http.StatusBadRequest),
					})
				},
			}

			r.With(cgmw.OapiRequestValidatorWithOptions(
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
			)).Route("/", func(r chi.Router) {
				r.Route("/auth", func(r chi.Router) {
					r.Group(func(r chi.Router) {
						r.Post("/redirect", wrapper.RedirectAuth)
						r.Post("/login", wrapper.LoginAuth)
						r.Get("/refresh", wrapper.RefreshAuth)
						r.Get("/verify", wrapper.VerifyAuth)
					})

					r.Group(func(r chi.Router) {
						r.Get("/providers", wrapper.ListProviders)

						r.Route("/{provider}", func(r chi.Router) {
							r.Use(render.SetContentType(render.ContentTypeHTML))

							r.Get("/callback", wrapper.CallbackProvider)
							r.Get("/request", wrapper.RequestProvider)
						})
					})
				})

				r.Route("/profile", func(r chi.Router) {
					r.Get("/self", wrapper.ShowProfile)
					r.Put("/self", wrapper.UpdateProfile)
					r.Get("/token", wrapper.TokenProfile)
				})

				r.Route("/projects", func(r chi.Router) {
					r.Get("/", wrapper.ListProjects)
					r.Post("/", wrapper.CreateProject)

					r.Route("/{project_id}", func(r chi.Router) {
						r.Use(apiv1.ProjectToContext)

						r.Get("/", wrapper.ShowProject)
						r.With(apiv1.AllowOwnerProject).Delete("/", wrapper.DeleteProject)
						r.With(apiv1.AllowOwnerProject).Put("/", wrapper.UpdateProject)

						r.Route("/events", func(r chi.Router) {
							r.Use(apiv1.AllowShowProject)
							r.Get("/", wrapper.ListProjectEvents)
						})

						r.Route("/groups", func(r chi.Router) {
							r.Use(apiv1.AllowManageProject)

							r.Get("/", wrapper.ListProjectGroups)
							r.Delete("/", wrapper.DeleteProjectFromGroup)
							r.Post("/", wrapper.AttachProjectToGroup)
							r.Put("/", wrapper.PermitProjectGroup)
						})

						r.Route("/users", func(r chi.Router) {
							r.Use(apiv1.AllowManageProject)

							r.Get("/", wrapper.ListProjectUsers)
							r.Delete("/", wrapper.DeleteProjectFromUser)
							r.Post("/", wrapper.AttachProjectToUser)
							r.Put("/", wrapper.PermitProjectUser)
						})

						r.Route("/executions", func(r chi.Router) {
							r.Use(apiv1.AllowShowProject)

							r.Get("/", wrapper.ListProjectExecutions)
							r.With(apiv1.AllowManageProjectExecution).Post("/", wrapper.CreateProjectExecution)

							r.Route("/{execution_id}", func(r chi.Router) {
								r.Use(apiv1.ProjectExecutionToContext)

								r.With(apiv1.AllowShowProjectExecution).Get("/", wrapper.ShowProjectExecution)
								r.With(apiv1.AllowManageProjectExecution).Delete("/", wrapper.DeleteProjectExecution)
								r.With(apiv1.AllowManageProjectExecution).Get("/purge", wrapper.PurgeProjectExecution)
								r.With(apiv1.AllowShowProjectExecution).Get("/output", wrapper.OutputProjectExecution)
								r.With(apiv1.AllowShowProjectExecution).Get("/stream", wrapper.StreamProjectExecution)
							})
						})

						r.Route("/schedules", func(r chi.Router) {
							r.Use(apiv1.AllowShowProject)

							r.Get("/", wrapper.ListProjectSchedules)
							r.With(apiv1.AllowManageProjectSchedule).Post("/", wrapper.CreateProjectSchedule)

							r.Route("/{schedule_id}", func(r chi.Router) {
								r.Use(apiv1.ProjectScheduleToContext)

								r.With(apiv1.AllowShowProjectSchedule).Get("/", wrapper.ShowProjectSchedule)
								r.With(apiv1.AllowManageProjectSchedule).Delete("/", wrapper.DeleteProjectSchedule)
								r.With(apiv1.AllowManageProjectSchedule).Put("/", wrapper.UpdateProjectSchedule)
							})
						})

						r.Route("/runners", func(r chi.Router) {
							r.Use(apiv1.AllowShowProject)

							r.Get("/", wrapper.ListProjectRunners)
							r.With(apiv1.AllowManageProjectRunner).Post("/", wrapper.CreateProjectRunner)

							r.Route("/{runner_id}", func(r chi.Router) {
								r.Use(apiv1.ProjectRunnerToContext)

								r.With(apiv1.AllowShowProjectRunner).Get("/", wrapper.ShowProjectRunner)
								r.With(apiv1.AllowManageProjectRunner).Delete("/", wrapper.DeleteProjectRunner)
								r.With(apiv1.AllowManageProjectRunner).Put("/", wrapper.UpdateProjectRunner)
							})
						})

						r.Route("/credentials", func(r chi.Router) {
							r.Use(apiv1.AllowShowProject)

							r.Get("/", wrapper.ListProjectCredentials)
							r.With(apiv1.AllowManageProjectCredential).Post("/", wrapper.CreateProjectCredential)

							r.Route("/{credential_id}", func(r chi.Router) {
								r.Use(apiv1.ProjectCredentialToContext)

								r.With(apiv1.AllowShowProjectCredential).Get("/", wrapper.ShowProjectCredential)
								r.With(apiv1.AllowManageProjectCredential).Delete("/", wrapper.DeleteProjectCredential)
								r.With(apiv1.AllowManageProjectCredential).Put("/", wrapper.UpdateProjectCredential)
							})
						})

						r.Route("/inventories", func(r chi.Router) {
							r.Use(apiv1.AllowShowProject)

							r.Get("/", wrapper.ListProjectInventories)
							r.With(apiv1.AllowManageProjectInventory).Post("/", wrapper.CreateProjectInventory)

							r.Route("/{inventory_id}", func(r chi.Router) {
								r.Use(apiv1.ProjectInventoryToContext)

								r.With(apiv1.AllowShowProjectInventory).Get("/", wrapper.ShowProjectInventory)
								r.With(apiv1.AllowManageProjectInventory).Delete("/", wrapper.DeleteProjectInventory)
								r.With(apiv1.AllowManageProjectInventory).Put("/", wrapper.UpdateProjectInventory)
							})
						})

						r.Route("/repositories", func(r chi.Router) {
							r.Use(apiv1.AllowShowProject)

							r.Get("/", wrapper.ListProjectRepositories)
							r.With(apiv1.AllowManageProjectRepository).Post("/", wrapper.CreateProjectRepository)

							r.Route("/{repository_id}", func(r chi.Router) {
								r.Use(apiv1.ProjectRepositoryToContext)

								r.With(apiv1.AllowShowProjectRepository).Get("/", wrapper.ShowProjectRepository)
								r.With(apiv1.AllowManageProjectRepository).Delete("/", wrapper.DeleteProjectRepository)
								r.With(apiv1.AllowManageProjectRepository).Put("/", wrapper.UpdateProjectRepository)
							})
						})

						r.Route("/environments", func(r chi.Router) {
							r.Use(apiv1.AllowShowProject)

							r.Get("/", wrapper.ListProjectEnvironments)
							r.With(apiv1.AllowManageProjectEnvironment).Post("/", wrapper.CreateProjectEnvironment)

							r.Route("/{environment_id}", func(r chi.Router) {
								r.Use(apiv1.ProjectEnvironmentToContext)

								r.With(apiv1.AllowShowProjectEnvironment).Get("/", wrapper.ShowProjectEnvironment)
								r.With(apiv1.AllowManageProjectEnvironment).Delete("/", wrapper.DeleteProjectEnvironment)
								r.With(apiv1.AllowManageProjectEnvironment).Put("/", wrapper.UpdateProjectEnvironment)

								r.Route("/secrets", func(r chi.Router) {
									r.Use(apiv1.AllowManageProjectEnvironment)
									r.Post("/", wrapper.CreateProjectEnvironmentSecret)

									r.Route("/{secret_id}", func(r chi.Router) {
										r.Use(apiv1.ProjectEnvironmentSecretToContext)

										r.Delete("/", wrapper.DeleteProjectEnvironmentSecret)
										r.Put("/", wrapper.UpdateProjectEnvironmentSecret)
									})
								})

								r.Route("/values", func(r chi.Router) {
									r.Use(apiv1.AllowManageProjectEnvironment)
									r.Post("/", wrapper.CreateProjectEnvironmentValue)

									r.Route("/{value_id}", func(r chi.Router) {
										r.Use(apiv1.ProjectEnvironmentValueToContext)

										r.Delete("/", wrapper.DeleteProjectEnvironmentValue)
										r.Put("/", wrapper.UpdateProjectEnvironmentValue)
									})
								})
							})
						})

						r.Route("/templates", func(r chi.Router) {
							r.Use(apiv1.AllowShowProject)

							r.Get("/", wrapper.ListProjectTemplates)
							r.With(apiv1.AllowManageProjectTemplate).Post("/", wrapper.CreateProjectTemplate)

							r.Route("/{template_id}", func(r chi.Router) {
								r.Use(apiv1.ProjectTemplateToContext)

								r.With(apiv1.AllowShowProjectTemplate).Get("/", wrapper.ShowProjectTemplate)
								r.With(apiv1.AllowManageProjectTemplate).Delete("/", wrapper.DeleteProjectTemplate)
								r.With(apiv1.AllowManageProjectTemplate).Put("/", wrapper.UpdateProjectTemplate)

								r.Route("/surveys", func(r chi.Router) {
									r.Use(apiv1.AllowManageProjectTemplate)
									r.Post("/", wrapper.CreateProjectTemplateSurvey)

									r.Route("/{survey_id}", func(r chi.Router) {
										r.Use(apiv1.ProjectTemplateSurveyToContext)

										r.Delete("/", wrapper.DeleteProjectTemplateSurvey)
										r.Put("/", wrapper.UpdateProjectTemplateSurvey)
									})
								})

								r.Route("/vaults", func(r chi.Router) {
									r.Use(apiv1.AllowManageProjectTemplate)
									r.Post("/", wrapper.CreateProjectTemplateVault)

									r.Route("/{vault_id}", func(r chi.Router) {
										r.Use(apiv1.ProjectTemplateVaultToContext)

										r.Delete("/", wrapper.DeleteProjectTemplateVault)
										r.Put("/", wrapper.UpdateProjectTemplateVault)
									})
								})
							})
						})
					})
				})

				r.Route("/events", func(r chi.Router) {
					r.Get("/", wrapper.ListGlobalEvents)
				})

				r.Route("/runners", func(r chi.Router) {
					r.Use(apiv1.AllowAdminAccessOnly)

					r.Get("/", wrapper.ListGlobalRunners)
					r.Post("/", wrapper.CreateGlobalRunner)

					r.Route("/{runner_id}", func(r chi.Router) {
						r.Use(apiv1.GlobalRunnerToContext)

						r.Get("/", wrapper.ShowGlobalRunner)
						r.Delete("/", wrapper.DeleteGlobalRunner)
						r.Put("/", wrapper.UpdateGlobalRunner)
					})
				})

				r.Route("/groups", func(r chi.Router) {
					r.Get("/", wrapper.ListGroups)
					r.With(apiv1.AllowAdminAccessOnly).Post("/", wrapper.CreateGroup)

					r.Route("/{group_id}", func(r chi.Router) {
						r.Use(apiv1.AllowAdminAccessOnly)
						r.Use(apiv1.GroupToContext)

						r.Get("/", wrapper.ShowGroup)
						r.Delete("/", wrapper.DeleteGroup)
						r.Put("/", wrapper.UpdateGroup)

						r.Route("/projects", func(r chi.Router) {
							r.Get("/", wrapper.ListGroupProjects)
							r.Delete("/", wrapper.DeleteGroupFromProject)
							r.Post("/", wrapper.AttachGroupToProject)
							r.Put("/", wrapper.PermitGroupProject)
						})

						r.Route("/users", func(r chi.Router) {
							r.Get("/", wrapper.ListGroupUsers)
							r.Delete("/", wrapper.DeleteGroupFromUser)
							r.Post("/", wrapper.AttachGroupToUser)
							r.Put("/", wrapper.PermitGroupUser)
						})
					})
				})

				r.Route("/users", func(r chi.Router) {
					r.Get("/", wrapper.ListUsers)
					r.With(apiv1.AllowAdminAccessOnly).Post("/", wrapper.CreateUser)

					r.Route("/{user_id}", func(r chi.Router) {
						r.Use(apiv1.AllowAdminAccessOnly)
						r.Use(apiv1.UserToContext)

						r.Get("/", wrapper.ShowUser)
						r.Delete("/", wrapper.DeleteUser)
						r.Put("/", wrapper.UpdateUser)

						r.Route("/projects", func(r chi.Router) {
							r.Get("/", wrapper.ListUserProjects)
							r.Delete("/", wrapper.DeleteUserFromProject)
							r.Post("/", wrapper.AttachUserToProject)
							r.Put("/", wrapper.PermitUserProject)
						})

						r.Route("/groups", func(r chi.Router) {
							r.Get("/", wrapper.ListUserGroups)
							r.Delete("/", wrapper.DeleteUserFromGroup)
							r.Post("/", wrapper.AttachUserToGroup)
							r.Put("/", wrapper.PermitUserGroup)
						})
					})
				})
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
