package command

import (
	"context"
	"github.com/gexec/gexec/pkg/command/flags"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gexec/gexec/pkg/config"
	"github.com/gexec/gexec/pkg/metrics"
	"github.com/gexec/gexec/pkg/router"
	"github.com/gexec/gexec/pkg/sandbox"
	"github.com/gexec/gexec/pkg/tracing"
	"github.com/gexec/gexec/pkg/version"
	"github.com/oklog/run"
	"github.com/spf13/cobra"
)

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

	d := config.RunnerDefaults()

	flags.Metrics(serverCmd, d)
	flags.Tracing(serverCmd, d)
	flags.Runner(serverCmd, d)
	flags.Sandbox(serverCmd, d)
}

func serverAction(_ *cobra.Command, _ []string) {
	token := cfg.Metrics.Token
	runnerToken := cfg.Runner.Token

	if runnerToken == "" {
		slog.Error(
			"Missing runner token, create a runner on the server and pass its token via --runner-token or GEXEC_RUNNER_TOKEN",
		)

		os.Exit(1)
	}

	cfg.Runner.Token = runnerToken

	ctx, stop := context.WithCancel(context.Background())
	defer stop()

	shutdownTracing, err := tracing.Setup(
		ctx,
		cfg.Tracing,
		"gexec-runner",
		version.String,
	)

	if err != nil {
		slog.Error(
			"Failed to set up tracing",
			slog.Any("error", err),
		)

		os.Exit(1)
	}

	defer tracing.Flusher(shutdownTracing)()

	box, err := sandbox.New(cfg.Sandbox)

	if err != nil {
		slog.Error(
			"Failed to setup sandbox",
			slog.Any("error", err),
		)

		os.Exit(1)
	}

	registry := metrics.New(
		metrics.WithNamespace("gexec_runner"),
		metrics.WithToken(token),
	)

	gr := run.Group{}

	setupReload(registry, &gr)

	{
		server := &http.Server{
			Addr: cfg.Metrics.Addr,
			Handler: router.Metrics(
				cfg,
				registry,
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

	{
		runnerCtx, cancel := context.WithCancel(context.Background())
		done := make(chan struct{})

		gr.Add(func() error {
			defer close(done)

			newClient(cfg.Runner.Server, cfg.Runner.Token, box).run(runnerCtx)

			return nil
		}, func(_ error) {
			cancel()

			// Give the runner the time to report its jobs before the
			// process ends.
			<-done
		})
	}

	{
		stop := make(chan os.Signal, 1)

		gr.Add(func() error {
			signal.Notify(stop, os.Interrupt, syscall.SIGTERM)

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
