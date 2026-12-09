package payments

import (
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	"gorm.io/gorm"

	"moo-kratha-pos/api/internal/audit"
	"moo-kratha-pos/api/internal/authz"
	"moo-kratha-pos/api/internal/httpx"
)

// Handler serves the payment endpoints under /pos.
type Handler struct{ svc *Service }

// NewHandler creates the payments handler.
func NewHandler(db *gorm.DB, loc *time.Location) *Handler { return &Handler{svc: NewService(db, loc)} }

// Register mounts the routes on the authenticated /pos group.
func (h *Handler) Register(r fiber.Router) {
	r.Post("/sessions/:id/request-payment", authz.Require("payments.write"), h.requestPayment)
	r.Post("/sessions/:id/resume", authz.Require("payments.write"), h.resume)
	r.Put("/sessions/:id/discount", authz.Require("payments.discount"), h.setDiscount)
	r.Delete("/sessions/:id/discount", authz.Require("payments.discount"), h.removeDiscount)
	r.Get("/sessions/:id/payments", authz.Require("payments.read"), h.list)
	r.Post("/sessions/:id/payments", authz.Require("payments.write"), h.pay)
	r.Post("/sessions/:id/close", authz.Require("payments.write"), h.close)
	r.Get("/sessions/:id/receipt", authz.Require("payments.read"), h.receipt)
	r.Post("/payments/:id/void", authz.Require("payments.void"), h.void)
}

type discountRequest struct {
	Kind   string  `json:"kind" validate:"required,oneof=amount percent"`
	Value  float64 `json:"value" validate:"required,gt=0,lte=10000000"`
	Reason string  `json:"reason" validate:"required,max=500"`
}

type payRequest struct {
	Method    string   `json:"method" validate:"required,oneof=cash transfer"`
	Amount    *float64 `json:"amount" validate:"omitempty,gt=0"`
	Received  *float64 `json:"received" validate:"omitempty,gt=0"`
	Reference string   `json:"reference" validate:"max=100"`
}

type voidRequest struct {
	Reason string `json:"reason" validate:"required,max=500"`
}

func parseID(c fiber.Ctx) (uuid.UUID, error) {
	uid, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return uuid.Nil, httpx.NewError(fiber.StatusBadRequest, "VALIDATION_ERROR", "id must be a UUID")
	}
	return uid, nil
}

func (h *Handler) requestPayment(c fiber.Ctx) error {
	p, _ := authz.From(c)
	sid, err := parseID(c)
	if err != nil {
		return err
	}
	out, err := h.svc.RequestPayment(c.Context(), p, sid, audit.MetaFrom(c))
	if err != nil {
		return err
	}
	return httpx.OK(c, fiber.StatusOK, out)
}

func (h *Handler) resume(c fiber.Ctx) error {
	p, _ := authz.From(c)
	sid, err := parseID(c)
	if err != nil {
		return err
	}
	out, err := h.svc.Resume(c.Context(), p, sid, audit.MetaFrom(c))
	if err != nil {
		return err
	}
	return httpx.OK(c, fiber.StatusOK, out)
}

func (h *Handler) setDiscount(c fiber.Ctx) error {
	p, _ := authz.From(c)
	sid, err := parseID(c)
	if err != nil {
		return err
	}
	var req discountRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		return err
	}
	out, err := h.svc.SetDiscount(c.Context(), p, sid, DiscountInput(req), audit.MetaFrom(c))
	if err != nil {
		return err
	}
	return httpx.OK(c, fiber.StatusOK, out)
}

func (h *Handler) removeDiscount(c fiber.Ctx) error {
	p, _ := authz.From(c)
	sid, err := parseID(c)
	if err != nil {
		return err
	}
	out, err := h.svc.RemoveDiscount(c.Context(), p, sid, audit.MetaFrom(c))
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

func (h *Handler) pay(c fiber.Ctx) error {
	p, _ := authz.From(c)
	sid, err := parseID(c)
	if err != nil {
		return err
	}
	var req payRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		return err
	}
	out, err := h.svc.Pay(c.Context(), p, sid, PayInput(req), audit.MetaFrom(c))
	if err != nil {
		return err
	}
	return httpx.OK(c, fiber.StatusCreated, out)
}

func (h *Handler) close(c fiber.Ctx) error {
	p, _ := authz.From(c)
	sid, err := parseID(c)
	if err != nil {
		return err
	}
	out, err := h.svc.Close(c.Context(), p, sid, audit.MetaFrom(c))
	if err != nil {
		return err
	}
	return httpx.OK(c, fiber.StatusOK, out)
}

func (h *Handler) receipt(c fiber.Ctx) error {
	p, _ := authz.From(c)
	sid, err := parseID(c)
	if err != nil {
		return err
	}
	out, err := h.svc.Receipt(c.Context(), p, sid)
	if err != nil {
		return err
	}
	return httpx.OK(c, fiber.StatusOK, out)
}

func (h *Handler) void(c fiber.Ctx) error {
	p, _ := authz.From(c)
	pid, err := parseID(c)
	if err != nil {
		return err
	}
	var req voidRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		return err
	}
	out, err := h.svc.Void(c.Context(), p, pid, req.Reason, audit.MetaFrom(c))
	if err != nil {
		return err
	}
	return httpx.OK(c, fiber.StatusOK, out)
}
