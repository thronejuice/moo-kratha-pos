package reports

import (
	"context"
	"time"

	"github.com/gofiber/fiber/v3"
	"gorm.io/gorm"

	"moo-kratha-pos/api/internal/authz"
	"moo-kratha-pos/api/internal/httpx"
)

// Handler serves the report API.
type Handler struct {
	svc *Service
	loc *time.Location
}

// NewHandler creates the report handler.
func NewHandler(db *gorm.DB, loc *time.Location) *Handler {
	return &Handler{svc: NewService(db, loc), loc: loc}
}

// Register mounts the routes on the /reports group, which already requires authentication.
func (h *Handler) Register(r fiber.Router) {
	read := authz.Require("reports.read")
	r.Get("/sales", read, report(h, h.svc.Sales))
	r.Get("/menu-performance", read, report(h, h.svc.Menu))
	r.Get("/table-usage", read, report(h, h.svc.Usage))
}

func report[T any](h *Handler, build func(context.Context, *authz.Principal, Period) (T, error)) fiber.Handler {
	return func(c fiber.Ctx) error {
		p, _ := authz.From(c)
		per, err := parsePeriod(c.Query("from"), c.Query("to"), h.loc)
		if err != nil {
			return err
		}
		out, err := build(c.Context(), p, per)
		if err != nil {
			return err
		}
		return httpx.OK(c, fiber.StatusOK, out)
	}
}
