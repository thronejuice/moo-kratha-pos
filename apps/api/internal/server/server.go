// Package server wires the Fiber application.
package server

import (
	"context"
	"log/slog"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/recover"
	"github.com/gofiber/fiber/v3/middleware/requestid"
	"gorm.io/gorm"

	"moo-kratha-pos/api/internal/approvals"
	"moo-kratha-pos/api/internal/audit"
	"moo-kratha-pos/api/internal/auth"
	"moo-kratha-pos/api/internal/branches"
	"moo-kratha-pos/api/internal/calls"
	"moo-kratha-pos/api/internal/config"
	"moo-kratha-pos/api/internal/customer"
	"moo-kratha-pos/api/internal/floor"
	"moo-kratha-pos/api/internal/health"
	"moo-kratha-pos/api/internal/httpx"
	"moo-kratha-pos/api/internal/imaging"
	"moo-kratha-pos/api/internal/menu"
	"moo-kratha-pos/api/internal/notify"
	"moo-kratha-pos/api/internal/orders"
	"moo-kratha-pos/api/internal/packages"
	"moo-kratha-pos/api/internal/payments"
	"moo-kratha-pos/api/internal/push"
	"moo-kratha-pos/api/internal/realtime"
	"moo-kratha-pos/api/internal/reports"
	"moo-kratha-pos/api/internal/sessions"
	"moo-kratha-pos/api/internal/settings"
	"moo-kratha-pos/api/internal/users"
)

// Deps are the dependencies the HTTP layer needs.
type Deps struct {
	Pinger health.Pinger
	Gorm   *gorm.DB
	Config config.Config
	Logger *slog.Logger
	// Hub is the WebSocket hub. The caller keeps it to publish notifications from outside a request (the timer
	// worker); when nil, the server makes its own.
	Hub *realtime.Hub
	// Push delivers Web Push; the caller keeps it to run its loop. When nil, the server makes its own.
	Push *push.Service
}

// New builds the Fiber app with all routes under /api/v1.
func New(d Deps) (*fiber.App, error) {
	app := fiber.New(fiber.Config{
		AppName:      "moo-kratha-pos-api",
		ErrorHandler: httpx.ErrorHandler,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 10 * time.Second,
		// nginx (private Docker network) sets X-Real-IP; only trust it from private/loopback peers.
		ProxyHeader:      "X-Real-IP",
		TrustProxy:       true,
		TrustProxyConfig: fiber.TrustProxyConfig{Loopback: true, Private: true},
	})

	hub := d.Hub
	if hub == nil {
		hub = realtime.New(realtime.Options{})
	}

	app.Use(recover.New())
	app.Use(requestid.New())
	app.Use(requestLogger(d.Logger))

	v1 := app.Group("/api/v1")
	health.New(d.Pinger).Register(v1)

	tokens := auth.NewTokenIssuer(d.Config.JWTSecret, d.Config.AccessTTL)
	store := users.NewStore(d.Gorm)
	authSvc := auth.NewService(d.Gorm, tokens, d.Config.RefreshTTL)
	authH := auth.NewHandler(authSvc, store, tokens, d.Config.CookieSecure)
	authH.Register(v1)

	admin := v1.Group("/admin", authH.Authenticate(), hub.SignalOnWrite(d.Gorm, true))
	users.NewHandler(d.Gorm).Register(admin)
	settings.NewHandler(d.Gorm).Register(admin)
	floor.NewHandler(d.Gorm).Register(admin)
	branches.NewHandler(d.Gorm).Register(admin)

	loc, err := time.LoadLocation(d.Config.Timezone)
	if err != nil {
		return nil, err
	}
	audit.NewHandler(d.Gorm, loc).Register(admin)
	reports.NewHandler(d.Gorm, loc).Register(v1.Group("/reports", authH.Authenticate()))
	pos := v1.Group("/pos", authH.Authenticate(), hub.SignalOnWrite(d.Gorm, false))
	sessions.NewHandler(d.Gorm, loc).Register(pos)
	orders.NewHandler(d.Gorm, loc).Register(pos)
	calls.NewHandler(calls.NewService(d.Gorm)).Register(pos)
	payments.NewHandler(d.Gorm, loc).Register(pos)
	approvals.NewHandler(d.Gorm, loc).Register(pos)
	hub.RegisterStaffTicket(pos)
	realtime.RegisterNotifications(pos, d.Gorm, loc)
	hub.Register(v1, func(ctx context.Context, id *realtime.Identity, after int64) ([]notify.Event, error) {
		return realtime.Backlog(ctx, d.Gorm, id, after, time.Now().Add(-realtime.BacklogWindow))
	}, d.Logger)

	images, err := imaging.NewStore(d.Config.UploadDir)
	if err != nil {
		return nil, err
	}
	menuH := menu.NewHandler(d.Gorm, images)
	menuH.RegisterAdmin(admin)
	menuH.RegisterPublic(v1)
	packages.NewHandler(d.Gorm).Register(admin)
	customerH := customer.NewHandler(d.Gorm, d.Config.JWTSecret, loc)
	customerH.OnChange(func(c fiber.Ctx, ss *sessions.Session, newOrder bool) {
		hub.Signal(ss.BranchID, &ss.ID, realtime.TopicTable)
		hub.Signal(ss.BranchID, &ss.ID, realtime.TopicOrder)
		if !newOrder {
			return
		}
		if e, err := realtime.LatestOrderEvent(c.Context(), d.Gorm, ss.ID); err != nil {
			d.Logger.Error("load order event", "error", err)
		} else if e != nil {
			hub.Notify(*e)
		}
	})
	customerH.OnCall(func(_ fiber.Ctx, ss *sessions.Session, e *notify.Event) {
		hub.Signal(ss.BranchID, &ss.ID, realtime.TopicTable)
		hub.Notify(*e)
	})
	customerH.WithTicket(func(c fiber.Ctx, ss *sessions.Session) error {
		return hub.GuestTicket(c, &realtime.Identity{BranchID: ss.BranchID, SessionID: ss.ID})
	})
	pushSvc := d.Push
	if pushSvc == nil {
		pushSvc = push.New(d.Gorm, push.Keys{Public: d.Config.VAPIDPublicKey, Private: d.Config.VAPIDPrivateKey, Subject: d.Config.VAPIDSubject}, d.Logger)
	}
	customerH.WithPush(pushSvc)
	customerH.RegisterAdmin(admin)
	customerH.RegisterPublic(v1)

	return app, nil
}

func requestLogger(log *slog.Logger) fiber.Handler {
	return func(c fiber.Ctx) error {
		start := time.Now()
		// Write the error response before logging, or a failed request is logged as 200.
		if err := c.Next(); err != nil {
			if err := c.App().ErrorHandler(c, err); err != nil {
				return err
			}
		}
		log.Info("request",
			"method", c.Method(),
			"path", c.Path(),
			"status", c.Response().StatusCode(),
			"duration_ms", time.Since(start).Milliseconds(),
			"request_id", requestid.FromContext(c),
		)
		return nil
	}
}
