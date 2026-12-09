package floor

import (
	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	"gorm.io/gorm"

	"moo-kratha-pos/api/internal/audit"
	"moo-kratha-pos/api/internal/authz"
	"moo-kratha-pos/api/internal/httpx"
)

// Handler serves /admin/zones and /admin/tables.
type Handler struct{ svc *Service }

// NewHandler creates the floor handler.
func NewHandler(db *gorm.DB) *Handler { return &Handler{svc: NewService(db)} }

// Register mounts the routes on the authenticated /admin group.
func (h *Handler) Register(r fiber.Router) {
	r.Get("/zones", authz.Require("tables.read"), h.listZones)
	r.Post("/zones", authz.Require("tables.write"), h.createZone)
	r.Patch("/zones/:id", authz.Require("tables.write"), h.updateZone)
	r.Delete("/zones/:id", authz.Require("tables.write"), h.deleteZone)

	r.Get("/tables", authz.Require("tables.read"), h.listTables)
	r.Post("/tables", authz.Require("tables.write"), h.createTable)
	r.Get("/tables/:id", authz.Require("tables.read"), h.getTable)
	r.Patch("/tables/:id", authz.Require("tables.write"), h.updateTable)
	r.Delete("/tables/:id", authz.Require("tables.write"), h.deleteTable)
}

type zoneCreateRequest struct {
	Name      string `json:"name" validate:"required,max=100"`
	SortOrder int    `json:"sort_order" validate:"gte=0,lte=100000"`
}

type zoneUpdateRequest struct {
	Name      *string `json:"name" validate:"omitempty,min=1,max=100"`
	SortOrder *int    `json:"sort_order" validate:"omitempty,gte=0,lte=100000"`
	IsActive  *bool   `json:"is_active"`
}

type tableCreateRequest struct {
	Code      string     `json:"code" validate:"required,max=20"`
	Seats     int        `json:"seats" validate:"required,gte=1,lte=100"`
	ZoneID    *uuid.UUID `json:"zone_id"`
	SortOrder int        `json:"sort_order" validate:"gte=0,lte=100000"`
}

type tableUpdateRequest struct {
	Code      *string    `json:"code" validate:"omitempty,min=1,max=20"`
	Seats     *int       `json:"seats" validate:"omitempty,gte=1,lte=100"`
	ZoneID    *uuid.UUID `json:"zone_id"`
	ClearZone bool       `json:"clear_zone"`
	SortOrder *int       `json:"sort_order" validate:"omitempty,gte=0,lte=100000"`
	IsActive  *bool      `json:"is_active"`
}

func parseID(c fiber.Ctx) (uuid.UUID, error) {
	uid, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return uuid.Nil, httpx.NewError(fiber.StatusBadRequest, "VALIDATION_ERROR", "id must be a UUID")
	}
	return uid, nil
}

func (h *Handler) listZones(c fiber.Ctx) error {
	p, _ := authz.From(c)
	zones, err := h.svc.ListZones(c.Context(), p)
	if err != nil {
		return err
	}
	return httpx.OK(c, fiber.StatusOK, zones)
}

func (h *Handler) createZone(c fiber.Ctx) error {
	p, _ := authz.From(c)
	var req zoneCreateRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		return err
	}
	z, err := h.svc.CreateZone(c.Context(), p, ZoneInput(req), audit.MetaFrom(c))
	if err != nil {
		return err
	}
	return httpx.OK(c, fiber.StatusCreated, z)
}

func (h *Handler) updateZone(c fiber.Ctx) error {
	p, _ := authz.From(c)
	zid, err := parseID(c)
	if err != nil {
		return err
	}
	var req zoneUpdateRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		return err
	}
	z, err := h.svc.UpdateZone(c.Context(), p, zid, ZoneUpdate(req), audit.MetaFrom(c))
	if err != nil {
		return err
	}
	return httpx.OK(c, fiber.StatusOK, z)
}

func (h *Handler) deleteZone(c fiber.Ctx) error {
	p, _ := authz.From(c)
	zid, err := parseID(c)
	if err != nil {
		return err
	}
	if err := h.svc.DeleteZone(c.Context(), p, zid, audit.MetaFrom(c)); err != nil {
		return err
	}
	return c.SendStatus(fiber.StatusNoContent)
}

func (h *Handler) listTables(c fiber.Ctx) error {
	p, _ := authz.From(c)
	f := TableFilter{Query: c.Query("q")}
	if raw := c.Query("zone_id"); raw != "" {
		zid, err := uuid.Parse(raw)
		if err != nil {
			return httpx.Fail(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "zone_id must be a UUID")
		}
		f.ZoneID = &zid
	}
	if raw := c.Query("active"); raw != "" {
		if raw != "true" && raw != "false" {
			return httpx.Fail(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "active must be true or false")
		}
		active := raw == "true"
		f.Active = &active
	}
	tables, err := h.svc.ListTables(c.Context(), p, f)
	if err != nil {
		return err
	}
	return httpx.OK(c, fiber.StatusOK, tables)
}

func (h *Handler) getTable(c fiber.Ctx) error {
	p, _ := authz.From(c)
	tid, err := parseID(c)
	if err != nil {
		return err
	}
	t, err := h.svc.GetTable(c.Context(), p, tid)
	if err != nil {
		return err
	}
	return httpx.OK(c, fiber.StatusOK, t)
}

func (h *Handler) createTable(c fiber.Ctx) error {
	p, _ := authz.From(c)
	var req tableCreateRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		return err
	}
	t, err := h.svc.CreateTable(c.Context(), p, TableInput(req), audit.MetaFrom(c))
	if err != nil {
		return err
	}
	return httpx.OK(c, fiber.StatusCreated, t)
}

func (h *Handler) updateTable(c fiber.Ctx) error {
	p, _ := authz.From(c)
	tid, err := parseID(c)
	if err != nil {
		return err
	}
	var req tableUpdateRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		return err
	}
	t, err := h.svc.UpdateTable(c.Context(), p, tid, TableUpdate(req), audit.MetaFrom(c))
	if err != nil {
		return err
	}
	return httpx.OK(c, fiber.StatusOK, t)
}

func (h *Handler) deleteTable(c fiber.Ctx) error {
	p, _ := authz.From(c)
	tid, err := parseID(c)
	if err != nil {
		return err
	}
	if err := h.svc.DeleteTable(c.Context(), p, tid, audit.MetaFrom(c)); err != nil {
		return err
	}
	return c.SendStatus(fiber.StatusNoContent)
}
