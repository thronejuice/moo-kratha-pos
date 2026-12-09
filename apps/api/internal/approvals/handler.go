package approvals

import (
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	"gorm.io/gorm"

	"moo-kratha-pos/api/internal/audit"
	"moo-kratha-pos/api/internal/authz"
	"moo-kratha-pos/api/internal/httpx"
)

func trim(s string) string { return strings.TrimSpace(s) }

// Handler serves the approval endpoints under /pos.
type Handler struct{ svc *Service }

// NewHandler creates the approvals handler.
func NewHandler(db *gorm.DB, loc *time.Location) *Handler { return &Handler{svc: NewService(db, loc)} }

// Register mounts the routes on the authenticated /pos group.
func (h *Handler) Register(r fiber.Router) {
	r.Post("/sessions/:id/approval-requests", authz.Require("approvals.request"), h.create)
	r.Get("/approval-requests", h.list)
	r.Post("/approval-requests/:id/approve", authz.Require("approvals.decide"), h.decide(true))
	r.Post("/approval-requests/:id/reject", authz.Require("approvals.decide"), h.decide(false))
	r.Post("/approval-requests/:id/cancel", authz.Require("approvals.request"), h.cancel)
}

type createRequest struct {
	Kind         string  `json:"kind" validate:"required,oneof=discount extend"`
	DiscountKind string  `json:"discount_kind" validate:"omitempty,oneof=amount percent"`
	Value        float64 `json:"value" validate:"omitempty,gt=0,lte=10000000"`
	Minutes      int     `json:"minutes" validate:"omitempty,oneof=15 30 60"`
	Reason       string  `json:"reason" validate:"required,max=500"`
}

type noteRequest struct {
	Note string `json:"note" validate:"max=500"`
}

func parseID(c fiber.Ctx) (uuid.UUID, error) {
	uid, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return uuid.Nil, httpx.NewError(fiber.StatusBadRequest, "VALIDATION_ERROR", "id must be a UUID")
	}
	return uid, nil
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
	out, err := h.svc.Create(c.Context(), p, sid, CreateInput(req), audit.MetaFrom(c))
	if err != nil {
		return err
	}
	return httpx.OK(c, fiber.StatusCreated, out)
}

func (h *Handler) list(c fiber.Ctx) error {
	p, _ := authz.From(c)
	if !p.Has("approvals.request") && !p.Has("approvals.decide") {
		return httpx.NewError(fiber.StatusForbidden, "FORBIDDEN", "You do not have permission to perform this action")
	}
	status := c.Query("status")
	switch status {
	case "", StatusPending, StatusApproved, StatusRejected, StatusCancelled:
	default:
		return httpx.NewError(fiber.StatusBadRequest, "VALIDATION_ERROR", "status must be pending, approved, rejected or cancelled")
	}
	out, err := h.svc.List(c.Context(), p, status)
	if err != nil {
		return err
	}
	return httpx.OK(c, fiber.StatusOK, out)
}

func (h *Handler) decide(approve bool) fiber.Handler {
	return func(c fiber.Ctx) error {
		p, _ := authz.From(c)
		rid, err := parseID(c)
		if err != nil {
			return err
		}
		var req noteRequest
		if len(c.Body()) > 0 {
			if err := httpx.BindJSON(c, &req); err != nil {
				return err
			}
		}
		out, err := h.svc.Decide(c.Context(), p, rid, approve, req.Note, audit.MetaFrom(c))
		if err != nil {
			return err
		}
		return httpx.OK(c, fiber.StatusOK, out)
	}
}

func (h *Handler) cancel(c fiber.Ctx) error {
	p, _ := authz.From(c)
	rid, err := parseID(c)
	if err != nil {
		return err
	}
	out, err := h.svc.Cancel(c.Context(), p, rid, audit.MetaFrom(c))
	if err != nil {
		return err
	}
	return httpx.OK(c, fiber.StatusOK, out)
}
