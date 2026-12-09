package orders

import (
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	"gorm.io/gorm"

	"moo-kratha-pos/api/internal/audit"
	"moo-kratha-pos/api/internal/authz"
	"moo-kratha-pos/api/internal/httpx"
)

// Handler serves the order endpoints under /pos.
type Handler struct{ svc *Service }

// NewHandler creates the orders handler.
func NewHandler(db *gorm.DB, loc *time.Location) *Handler { return &Handler{svc: NewService(db, loc)} }

// Register mounts the routes on the authenticated /pos group.
func (h *Handler) Register(r fiber.Router) {
	r.Get("/kitchen", authz.Require("orders.read"), h.kitchen)
	r.Get("/sessions/:id/orders", authz.Require("orders.read"), h.list)
	r.Post("/sessions/:id/orders", authz.Require("orders.write"), h.create)
	r.Get("/sessions/:id/bill", authz.Require("sessions.read"), h.bill)
	r.Patch("/order-items/:id/status", authz.Require("orders.write"), h.setStatus)
	r.Post("/order-items/:id/cancel", authz.Require("orders.write"), h.cancel)
}

type itemRequest struct {
	MenuItemID uuid.UUID `json:"menu_item_id" validate:"required"`
	Quantity   int       `json:"quantity" validate:"required,gte=1,lte=99"`
	Note       string    `json:"note" validate:"max=200"`
}

type createRequest struct {
	Note  string        `json:"note" validate:"max=500"`
	Items []itemRequest `json:"items" validate:"required,min=1,max=50,dive"`
}

type statusRequest struct {
	Status string `json:"status" validate:"required,oneof=preparing ready served"`
}

type cancelRequest struct {
	Reason string `json:"reason" validate:"max=500"`
}

func parseID(c fiber.Ctx) (uuid.UUID, error) {
	uid, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return uuid.Nil, httpx.NewError(fiber.StatusBadRequest, "VALIDATION_ERROR", "id must be a UUID")
	}
	return uid, nil
}

func (h *Handler) kitchen(c fiber.Ctx) error {
	p, _ := authz.From(c)
	out, err := h.svc.Kitchen(c.Context(), p)
	if err != nil {
		return err
	}
	return httpx.OK(c, fiber.StatusOK, out)
}

func (h *Handler) list(c fiber.Ctx) error {
	p, _ := authz.From(c)
	sid, err := parseID(c)
	if err != nil {
		return err
	}
	out, err := h.svc.List(c.Context(), p, sid)
	if err != nil {
		return err
	}
	return httpx.OK(c, fiber.StatusOK, out)
}

func (h *Handler) create(c fiber.Ctx) error {
	p, _ := authz.From(c)
	sid, err := parseID(c)
	if err != nil {
		return err
	}
	var req createRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		return err
	}
	in := CreateInput{Note: req.Note, Items: make([]ItemInput, len(req.Items))}
	for i, it := range req.Items {
		in.Items[i] = ItemInput(it)
	}
	// Optional: a screen that sends one makes a retry after a dropped connection safe.
	var key *uuid.UUID
	if raw := c.Get("Idempotency-Key"); raw != "" {
		k, err := uuid.Parse(raw)
		if err != nil {
			return httpx.NewError(fiber.StatusBadRequest, "VALIDATION_ERROR", "Idempotency-Key must be a UUID")
		}
		key = &k
	}
	o, replayed, err := h.svc.Create(c.Context(), p, sid, key, in, audit.MetaFrom(c))
	if err != nil {
		return err
	}
	if replayed {
		c.Set("Idempotent-Replayed", "true")
		return httpx.OK(c, fiber.StatusOK, o)
	}
	return httpx.OK(c, fiber.StatusCreated, o)
}

func (h *Handler) bill(c fiber.Ctx) error {
	p, _ := authz.From(c)
	sid, err := parseID(c)
	if err != nil {
		return err
	}
	b, err := h.svc.Bill(c.Context(), p, sid)
	if err != nil {
		return err
	}
	return httpx.OK(c, fiber.StatusOK, b)
}

func (h *Handler) setStatus(c fiber.Ctx) error {
	p, _ := authz.From(c)
	iid, err := parseID(c)
	if err != nil {
		return err
	}
	var req statusRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		return err
	}
	o, err := h.svc.SetItemStatus(c.Context(), p, iid, req.Status, audit.MetaFrom(c))
	if err != nil {
		return err
	}
	return httpx.OK(c, fiber.StatusOK, o)
}

func (h *Handler) cancel(c fiber.Ctx) error {
	p, _ := authz.From(c)
	iid, err := parseID(c)
	if err != nil {
		return err
	}
	var req cancelRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		return err
	}
	o, err := h.svc.CancelItem(c.Context(), p, iid, req.Reason, audit.MetaFrom(c))
	if err != nil {
		return err
	}
	return httpx.OK(c, fiber.StatusOK, o)
}
