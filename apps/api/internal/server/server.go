// Package server wires the Fiber application.
package server

import (
	"log/slog"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/recover"
	"github.com/gofiber/fiber/v3/middleware/requestid"

	"moo-kratha-pos/api/internal/health"
	"moo-kratha-pos/api/internal/httpx"
)

// Deps are the dependencies the HTTP layer needs.
type Deps struct {
	DB     health.Pinger
	Logger *slog.Logger
}

// New builds the Fiber app with all routes under /api/v1.
func New(d Deps) *fiber.App {
	app := fiber.New(fiber.Config{
		AppName:      "moo-kratha-pos-api",
		ErrorHandler: httpx.ErrorHandler,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 10 * time.Second,
	})

	app.Use(recover.New())
	app.Use(requestid.New())
	app.Use(requestLogger(d.Logger))

	v1 := app.Group("/api/v1")
	health.New(d.DB).Register(v1)

	return app
}

func requestLogger(log *slog.Logger) fiber.Handler {
	return func(c fiber.Ctx) error {
		start := time.Now()
		err := c.Next()
		log.Info("request",
			"method", c.Method(),
			"path", c.Path(),
			"status", c.Response().StatusCode(),
			"duration_ms", time.Since(start).Milliseconds(),
			"request_id", requestid.FromContext(c),
		)
		return err
	}
}
