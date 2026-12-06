package audit

import (
	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	"gorm.io/gorm"

	"moo-kratha-pos/api/internal/authz"
	"moo-kratha-pos/api/internal/httpx"
)

// Handler serves the audit log API.
type Handler struct{ db *gorm.DB }

// NewHandler creates the audit handler.
func NewHandler(db *gorm.DB) *Handler { return &Handler{db: db} }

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
	logs, total, err := List(c.Context(), h.db, p.RestaurantID, f)
	if err != nil {
		return err
	}
	return httpx.OKPage(c, logs, httpx.Page{Total: total, Limit: limit, Offset: offset})
}
