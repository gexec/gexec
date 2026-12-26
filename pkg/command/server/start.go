package command

import (
	"context"
	"github.com/gexec/gexec/pkg/command/flags"
	"github.com/gexec/gexec/pkg/secret"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"time"

	"github.com/cenkalti/backoff/v7"
	"github.com/gexec/gexec/pkg/authn"
	"github.com/gexec/gexec/pkg/authz"
	"github.com/gexec/gexec/pkg/config"
	"github.com/gexec/gexec/pkg/dispatch"
	"github.com/gexec/gexec/pkg/health"
	"github.com/gexec/gexec/pkg/metrics"
	"github.com/gexec/gexec/pkg/queue"
	"github.com/gexec/gexec/pkg/router"
	"github.com/gexec/gexec/pkg/scheduler"
	"github.com/gexec/gexec/pkg/store"
	"github.com/oklog/run"
	"github.com/spf13/cobra"
)

// cleanupInterval is how often the built-in worker removes what has expired.
const cleanupInterval = 30 * time.Minute

var (
	serverCmd = &cobra.Command{
		Use:   "start",
		Short: "Start integrated server",
		Run:   serverAction,
		Args:  cobra.NoArgs,
	}
)

func init() {
	rootCmd.AddCommand(serverCmd)

	d := config.Defaults()

	flags.Server(serverCmd, d)
	flags.Metrics(serverCmd, d)
	flags.Database(serverCmd, d)
	flags.Auth(serverCmd, d)
	flags.Authz(serverCmd, d)
	flags.Queue(serverCmd, d)
	flags.Upload(serverCmd, d)
	flags.RateLimit(serverCmd, d)
	flags.Scim(serverCmd, d)
	flags.Encrypt(serverCmd, d)
	flags.Admin(serverCmd, d)
	flags.I18n(serverCmd, d)
	flags.Scheduler(serverCmd, d)
	flags.State(serverCmd, d)
}

func serverAction(ccmd *cobra.Command, _ []string) {
	checkConfig()

	identity, err := authn.New(
		authn.WithProviders(cfg.Auth.Providers),
	)

	if err != nil {
		slog.Error(
			"Failed to setup identity",
			slog.Any("error", err),
		)

		os.Exit(1)
	}

	uploads, err := setupUploads(cfg)

	if err != nil {
		slog.Error(
			"Failed to setup uploads",
			slog.Any("error", err),
		)

		os.Exit(1)
	}

	slog.Info(
		"Preparing uploads",
		uploads.Info()...,
	)

	defer func() { _ = uploads.Close() }()

	checker, err := authz.New(cfg.Authz)

	if err != nil {
		slog.Error(
			"Failed to setup authz",
			slog.Any("error", err),
		)

		os.Exit(1)
	}

	defer func() { _ = checker.Close() }()

	broker, err := queue.New(cfg.Queue)

	if err != nil {
		slog.Error(
			"Failed to setup queue",
			slog.Any("error", err),
		)

		os.Exit(1)
	}

	defer func() { _ = broker.Close() }()

	registry := metrics.New(
		metrics.WithNamespace("gexec_server"),
		metrics.WithToken(cfg.Metrics.Token),
	)

	hub := dispatch.NewHub(broker, registry)

	storage, err := store.NewStore(
		cfg.Database,
		cfg.Scim,
		cfg.Encrypt,
		uploads,
		checker,
		hub,
	)

	if err != nil {
		slog.Error(
			"Failed to setup database",
			slog.Any("error", err),
		)

		os.Exit(1)
	}

	hub.SetStore(storage)

	slog.Info(
		"Preparing database",
		storage.Info()...,
	)

	defer func() { _, _ = storage.Close() }()

	if val, err := backoff.Retry(
		ccmd.Context(),
		storage.Open,
		backoff.WithBackOff(backoff.NewExponentialBackOff()),
		backoff.WithNotify(func(err error, dur time.Duration) {
			slog.Warn(
				"Database open failed",
				slog.Any("error", err),
				slog.Duration("retry", dur),
			)
		}),
	); err != nil || !val {
		slog.Error(
			"Giving up to connect to db",
			slog.Any("error", err),
		)

		os.Exit(1)
	}

	if val, err := backoff.Retry(
		ccmd.Context(),
		storage.Ping,
		backoff.WithBackOff(backoff.NewExponentialBackOff()),
		backoff.WithNotify(func(err error, dur time.Duration) {
			slog.Warn(
				"Database ping failed",
				slog.Any("error", err),
				slog.Duration("retry", dur),
			)
		}),
	); err != nil || !val {
		slog.Error(
			"Giving up to ping the db",
			slog.Any("error", err),
		)

		os.Exit(1)
	}

	if _, err := storage.Migrate(ccmd.Context()); err != nil {
		slog.Error(
			"Failed to migrate database",
			slog.Any("error", err),
		)
	}

	if cfg.Admin.Create {
		username, err := config.Value(cfg.Admin.Username)

		if err != nil {
			slog.Error(
				"Failed to parse admin username secret",
				slog.Any("error", err),
			)

			os.Exit(1)
		}

		password, err := config.Value(cfg.Admin.Password)

		if err != nil {
			slog.Error(
				"Failed to parse admin password secret",
				slog.Any("error", err),
			)

			os.Exit(1)
		}

		if password == "" {
			password = secret.Generate(24)

			slog.Warn(
				"No admin password configured, generated a random one, it is shown only once",
				slog.String("username", username),
				slog.String("password", password),
			)
		}

		email, err := config.Value(cfg.Admin.Email)

		if err != nil {
			slog.Error(
				"Failed to parse admin email secret",
				slog.Any("error", err),
			)

			os.Exit(1)
		}

		if err := storage.Admin(
			username,
			password,
			email,
		); err != nil {
			slog.Warn(
				"Failed to create admin",
				slog.Any("error", err),
				slog.String("username", username),
				slog.String("email", email),
			)
		} else {
			slog.Info(
				"Admin successfully stored",
				slog.String("username", username),
				slog.String("email", email),
			)
		}
	}

	if cfg.Admin.Demo {
		if err := seedDemo(ccmd.Context(), storage); err != nil {
			slog.Warn(
				"Failed to bootstrap demo data",
				slog.Any("error", err),
			)
		}
	}

	gr := run.Group{}

	setupReload(registry, &gr)

	{
		server := &http.Server{
			Addr: cfg.Server.Addr,
			Handler: router.Server(
				cfg,
				registry,
				identity,
				uploads,
				storage,
				hub,
			),
			ReadTimeout:  5 * time.Second,
			WriteTimeout: 10 * time.Second,
		}

		gr.Add(func() error {
			slog.Info(
				"Starting application server",
				slog.String("addr", cfg.Server.Addr),
			)

			if cfg.Server.Cert != "" && cfg.Server.Key != "" {
				return server.ListenAndServeTLS(
					cfg.Server.Cert,
					cfg.Server.Key,
				)
			}

			return server.ListenAndServe()
		}, func(reason error) {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()

			hub.Close()

			if err := server.Shutdown(ctx); err != nil {
				slog.Error(
					"Failed to shutdown application gracefully",
					slog.Any("error", err),
				)

				return
			}

			slog.Info(
				"Shutdown application gracefully",
				slog.Any("reason", reason),
			)
		})
	}

	{
		server := &http.Server{
			Addr: cfg.Metrics.Addr,
			Handler: router.Metrics(
				cfg,
				registry,
				health.Check{
					Name: "database",
					Fn:   storage.Handle().PingContext,
				},
				health.Check{
					Name: "authz",
					Fn:   checker.Ready,
				},
				health.Check{
					Name: "queue",
					Fn:   broker.Ready,
				},
				health.Check{
					Name: "storage",
					Fn:   uploads.Check,
				},
			),
			ReadTimeout:  5 * time.Second,
			WriteTimeout: 10 * time.Second,
		}

		gr.Add(func() error {
			slog.Info(
				"Starting metrics server",
				slog.String("addr", cfg.Metrics.Addr),
			)

			return server.ListenAndServe()
		}, func(reason error) {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()

			if err := server.Shutdown(ctx); err != nil {
				slog.Error(
					"Failed to shutdown metrics gracefully",
					slog.Any("error", err),
				)

				return
			}

			slog.Info(
				"Metrics shutdown gracefully",
				slog.Any("reason", reason),
			)
		})
	}

	if cfg.Scheduler.Enabled {
		interval := cfg.Scheduler.Interval

		if interval <= 0 {
			interval = config.Defaults().Scheduler.Interval
		}

		runner := scheduler.New(
			storage.Schedules,
			interval,
			cfg.Scheduler.Catchup,
		)

		ctx, cancel := context.WithCancel(context.Background())

		gr.Add(func() error {
			slog.Info(
				"Starting scheduler",
				slog.Duration("interval", interval),
				slog.Duration("catchup", cfg.Scheduler.Catchup),
			)

			runner.Run(ctx)

			slog.Info(
				"Shutdown scheduler",
			)

			return nil
		}, func(_ error) {
			cancel()
		})
	}

	ticker := time.NewTicker(cleanupInterval)
	stop := make(chan struct{})

	gr.Add(func() error {
		defer ticker.Stop()

		slog.Info(
			"Starting periodic cleanup",
			slog.Duration("interval", cleanupInterval),
		)

		for {
			select {
			case <-ticker.C:
				slog.Debug(
					"Running periodic cleanup",
				)

				if err := storage.Users.CleanupRedirectTokens(
					context.Background(),
				); err != nil {
					slog.Error(
						"Failed to cleanup redirect tokens",
						slog.Any("error", err),
					)
				}
			case <-stop:
				slog.Info(
					"Shutdown periodic cleanup",
				)

				return nil
			}
		}
	}, func(_ error) {
		close(stop)
	})

	{
		ticker := time.NewTicker(dispatch.WatchdogInterval)
		stop := make(chan struct{})

		gr.Add(func() error {
			defer ticker.Stop()

			slog.Info(
				"Starting dispatch watchdog",
				slog.Duration("interval", dispatch.WatchdogInterval),
				slog.Duration("deadline", dispatch.WatchdogDeadline),
			)

			for {
				select {
				case <-ticker.C:
					if reset, err := hub.Watchdog(context.Background()); err != nil {
						slog.Error(
							"Failed to run dispatch watchdog",
							slog.Any("error", err),
						)
					} else if reset > 0 {
						slog.Info(
							"Dispatch watchdog reset stale executions",
							slog.Int("count", reset),
						)
					}
				case <-stop:
					slog.Info(
						"Shutdown dispatch watchdog",
					)

					return nil
				}
			}
		}, func(_ error) {
			close(stop)
		})
	}

	{
		stop := make(chan os.Signal, 1)

		gr.Add(func() error {
			signal.Notify(stop, os.Interrupt)

			<-stop

			return nil
		}, func(_ error) {
			close(stop)
		})
	}

	if err := gr.Run(); err != nil {
		os.Exit(1)
	}
}
