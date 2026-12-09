package sessions

import (
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	"gorm.io/gorm"

	"moo-kratha-pos/api/internal/audit"
	"moo-kratha-pos/api/internal/authz"
	"moo-kratha-pos/api/internal/httpx"
)

// Handler serves the POS endpoints under /pos.
type Handler struct{ svc *Service }

// NewHandler creates the sessions handler.
func NewHandler(db *gorm.DB, loc *time.Location) *Handler { return &Handler{svc: NewService(db, loc)} }

// Register mounts the routes on the authenticated /pos group.
func (h *Handler) Register(r fiber.Router) {
	r.Get("/tables", authz.Require("sessions.read"), h.dashboard)
	r.Post("/tables/:id/open", authz.Require("sessions.write"), h.open)
	r.Post("/tables/:id/ready", authz.Require("sessions.write"), h.ready)

	r.Get("/sessions/:id", authz.Require("sessions.read"), h.get)
	r.Get("/sessions/:id/timer", authz.Require("sessions.read"), h.timer)
	r.Put("/sessions/:id/guests", authz.Require("sessions.write"), h.setGuests)
	r.Post("/sessions/:id/extend", authz.Require("sessions.extend"), h.extend)
	r.Post("/sessions/:id/move", authz.Require("sessions.write"), h.move)
	r.Post("/sessions/:id/cancel", authz.Require("sessions.cancel"), h.cancel)
}

type guestRequest struct {
	GuestTypeID uuid.UUID `json:"guest_type_id" validate:"required"`
	Count       int       `json:"count" validate:"required,gte=1,lte=500"`
}

type openRequest struct {
	PackageID uuid.UUID      `json:"package_id" validate:"required"`
	Guests    []guestRequest `json:"guests" validate:"required,min=1,max=20,dive"`
}

type guestsRequest struct {
	Guests []guestRequest `json:"guests" validate:"required,min=1,max=20,dive"`
}

type extendRequest struct {
	Minutes int    `json:"minutes" validate:"required,oneof=15 30 60"`
	Reason  string `json:"reason" validate:"max=500"`
}

type moveRequest struct {
	TableID uuid.UUID `json:"table_id" validate:"required"`
}

type cancelRequest struct {
	Reason string `json:"reason" validate:"required,max=500"`
}

func parseID(c fiber.Ctx) (uuid.UUID, error) {
	uid, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return uuid.Nil, httpx.NewError(fiber.StatusBadRequest, "VALIDATION_ERROR", "id must be a UUID")
	}
	return uid, nil
}

func toGuests(in []guestRequest) []GuestInput {
	out := make([]GuestInput, len(in))
	for i, g := range in {
		out[i] = GuestInput(g)
	}
	return out
}

func (h *Handler) dashboard(c fiber.Ctx) error {
	p, _ := authz.From(c)
	d, err := h.svc.Dashboard(c.Context(), p)
	if err != nil {
		return err
	}
	return httpx.OK(c, fiber.StatusOK, d)
}

func (h *Handler) open(c fiber.Ctx) error {
	p, _ := authz.From(c)
	tid, err := parseID(c)
	if err != nil {
		return err
	}
	var req openRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		return err
	}
	ss, err := h.svc.Open(c.Context(), p, tid, OpenInput{PackageID: req.PackageID, Guests: toGuests(req.Guests)}, audit.MetaFrom(c))
	if err != nil {
		return err
	}
	return httpx.OK(c, fiber.StatusCreated, ss)
}

func (h *Handler) ready(c fiber.Ctx) error {
	p, _ := authz.From(c)
	tid, err := parseID(c)
	if err != nil {
		return err
	}
	if err := h.svc.MarkReady(c.Context(), p, tid, audit.MetaFrom(c)); err != nil {
		return err
	}
	return c.SendStatus(fiber.StatusNoContent)
}

func (h *Handler) get(c fiber.Ctx) error {
	p, _ := authz.From(c)
	sid, err := parseID(c)
	if err != nil {
		return err
	}
	ss, err := h.svc.Get(c.Context(), p, sid)
	if err != nil {
		return err
	}
	return httpx.OK(c, fiber.StatusOK, ss)
}

func (h *Handler) timer(c fiber.Ctx) error {
	p, _ := authz.From(c)
	sid, err := parseID(c)
	if err != nil {
		return err
	}
	t, err := h.svc.Timer(c.Context(), p, sid)
	if err != nil {
		return err
	}
	return httpx.OK(c, fiber.StatusOK, t)
}

func (h *Handler) setGuests(c fiber.Ctx) error {
	p, _ := authz.From(c)
	sid, err := parseID(c)
	if err != nil {
		return err
	}
	var req guestsRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		return err
	}
	ss, err := h.svc.SetGuests(c.Context(), p, sid, toGuests(req.Guests), audit.MetaFrom(c))
	if err != nil {
		return err
	}
	return httpx.OK(c, fiber.StatusOK, ss)
}

func (h *Handler) extend(c fiber.Ctx) error {
	p, _ := authz.From(c)
	sid, err := parseID(c)
	if err != nil {
		return err
	}
	var req extendRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		return err
	}
	ss, err := h.svc.Extend(c.Context(), p, sid, req.Minutes, req.Reason, audit.MetaFrom(c))
	if err != nil {
		return err
	}
	return httpx.OK(c, fiber.StatusOK, ss)
}

func (h *Handler) move(c fiber.Ctx) error {
	p, _ := authz.From(c)
	sid, err := parseID(c)
	if err != nil {
		return err
	}
	var req moveRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		return err
	}
	ss, err := h.svc.Move(c.Context(), p, sid, req.TableID, audit.MetaFrom(c))
	if err != nil {
		return err
	}
	return httpx.OK(c, fiber.StatusOK, ss)
}

func (h *Handler) cancel(c fiber.Ctx) error {
	p, _ := authz.From(c)
	sid, err := parseID(c)
	if err != nil {
		return err
	}
	var req cancelRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		return err
	}
	ss, err := h.svc.Cancel(c.Context(), p, sid, req.Reason, audit.MetaFrom(c))
	if err != nil {
		return err
	}
	return httpx.OK(c, fiber.StatusOK, ss)
}
