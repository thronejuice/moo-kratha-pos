// Command api runs the HTTP API server.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"moo-kratha-pos/api/internal/config"
	"moo-kratha-pos/api/internal/database"
	"moo-kratha-pos/api/internal/push"
	"moo-kratha-pos/api/internal/realtime"
	"moo-kratha-pos/api/internal/server"
	"moo-kratha-pos/api/internal/timers"
)

func main() {
	// Probe mode for container health checks (distroless image has no curl).
	if len(os.Args) > 1 && os.Args[1] == "-healthcheck" {
		os.Exit(probe())
	}

	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(log); err != nil {
		log.Error("api stopped", "error", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	db, err := database.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()

	hub := realtime.New(realtime.Options{})
	pushSvc := push.New(db.Gorm, push.Keys{Public: cfg.VAPIDPublicKey, Private: cfg.VAPIDPrivateKey, Subject: cfg.VAPIDSubject}, log)
	app, err := server.New(server.Deps{Pinger: db, Gorm: db.Gorm, Config: cfg, Logger: log, Hub: hub, Push: pushSvc})
	if err != nil {
		return err
	}

	if cfg.TimerWorkerEnabled {
		w := timers.New(db.Gorm, log, cfg.TimerWorkerInterval)
		w.OnEvent(hub.Notify)
		go w.Run(ctx)
	}

	if pushSvc.Enabled() {
		go pushSvc.Run(ctx, cfg.TimerWorkerInterval)
	}

	errCh := make(chan error, 1)
	go func() {
		log.Info("api listening", "port", cfg.APIPort, "env", cfg.AppEnv)
		errCh <- app.Listen(fmt.Sprintf(":%d", cfg.APIPort))
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		log.Info("shutting down")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
		defer cancel()
		return app.ShutdownWithContext(shutdownCtx)
	}
}
