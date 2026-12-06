// Package health exposes liveness and readiness endpoints.
package health

import (
	"context"
	"time"

	"github.com/gofiber/fiber/v3"

	"moo-kratha-pos/api/internal/httpx"
)

// Pinger checks connectivity to a dependency such as the database.
type Pinger interface {
	PingContext(ctx context.Context) error
}

// Handler serves /health and /ready.
type Handler struct {
	db      Pinger
	timeout time.Duration
	now     func() time.Time
}

// New creates a health handler that checks db on readiness.
func New(db Pinger) *Handler {
	return &Handler{db: db, timeout: 2 * time.Second, now: time.Now}
}

// Status is the payload returned by both endpoints.
type Status struct {
	Status     string            `json:"status"`
	ServerTime time.Time         `json:"server_time"`
	Checks     map[string]string `json:"checks,omitempty"`
}

// Register mounts the endpoints on the router.
func (h *Handler) Register(r fiber.Router) {
	r.Get("/health", h.Live)
	r.Get("/ready", h.Ready)
}

// Live reports that the process is running. It does not touch dependencies.
func (h *Handler) Live(c fiber.Ctx) error {
	return httpx.OK(c, fiber.StatusOK, Status{Status: "ok", ServerTime: h.now().UTC()})
}

// Ready reports whether the API can serve traffic (database reachable).
func (h *Handler) Ready(c fiber.Ctx) error {
	ctx, cancel := context.WithTimeout(c.Context(), h.timeout)
	defer cancel()

	if err := h.db.PingContext(ctx); err != nil {
		return httpx.Fail(c, fiber.StatusServiceUnavailable, "DATABASE_UNAVAILABLE", "Database is not reachable")
	}
	return httpx.OK(c, fiber.StatusOK, Status{
		Status:     "ready",
		ServerTime: h.now().UTC(),
		Checks:     map[string]string{"database": "ok"},
	})
}
