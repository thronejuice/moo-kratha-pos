package audit

import (
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	"gorm.io/gorm"

	"moo-kratha-pos/api/internal/authz"
	"moo-kratha-pos/api/internal/httpx"
)

// Handler serves the audit log API.
type Handler struct {
	db  *gorm.DB
	loc *time.Location
}

// NewHandler creates the audit handler.
func NewHandler(db *gorm.DB, loc *time.Location) *Handler { return &Handler{db: db, loc: loc} }

// Register mounts the routes on the /admin group, which already requires authentication.
func (h *Handler) Register(r fiber.Router) {
	r.Get("/audit-logs", authz.Require("audit.read"), h.list)
}

func (h *Handler) list(c fiber.Ctx) error {
	p, _ := authz.From(c)
	limit, offset := httpx.ParsePage(c)
	f := Filter{
		EntityType: c.Query("entity_type"),
		Action:     c.Query("action"),
		Limit:      limit,
		Offset:     offset,
	}
	if raw := c.Query("actor_user_id"); raw != "" {
		actor, err := uuid.Parse(raw)
		if err != nil {
			return httpx.Fail(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "actor_user_id must be a UUID")
		}
		f.ActorUserID = &actor
	}
	// from and to are calendar dates in the restaurant's time zone, both inclusive.
	for name, bound := range map[string]*time.Time{"from": &f.From, "to": &f.Before} {
		raw := c.Query(name)
		if raw == "" {
			continue
		}
		day, err := time.ParseInLocation(time.DateOnly, raw, h.loc)
		if err != nil {
			return httpx.Fail(c, fiber.StatusBadRequest, "VALIDATION_ERROR", name+" must be a date (YYYY-MM-DD)")
		}
		if name == "to" {
			day = day.AddDate(0, 0, 1)
		}
		*bound = day
	}
	logs, total, err := List(c.Context(), h.db, p.RestaurantID, f)
	if err != nil {
		return err
	}
	return httpx.OKPage(c, logs, httpx.Page{Total: total, Limit: limit, Offset: offset})
}
