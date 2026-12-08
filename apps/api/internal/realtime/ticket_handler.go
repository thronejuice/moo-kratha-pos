package realtime

import (
	"strconv"
	"time"

	"github.com/gofiber/fiber/v3"
	"gorm.io/gorm"

	"moo-kratha-pos/api/internal/authz"
	"moo-kratha-pos/api/internal/httpx"
)

// TicketResponse is returned by the ticket endpoints.
type TicketResponse struct {
	Ticket    string    `json:"ticket"`
	ExpiresAt time.Time `json:"expires_at"`
}

// RegisterStaffTicket mounts POST /ws-ticket on the authenticated /pos group.
func (h *Hub) RegisterStaffTicket(r fiber.Router) {
	r.Post("/ws-ticket", func(c fiber.Ctx) error {
		p, ok := authz.From(c)
		if !ok {
			return httpx.NewError(fiber.StatusUnauthorized, "UNAUTHORIZED", "Authentication required")
		}
		if !p.Has("sessions.read") && !p.Has("orders.read") {
			return httpx.NewError(fiber.StatusForbidden, "FORBIDDEN", "You do not have permission to perform this action")
		}
		return h.respond(c, staffIdentity(p))
	})
}

func staffIdentity(p *authz.Principal) *Identity {
	perms := make(map[string]bool, len(p.Permissions))
	for _, code := range p.Permissions {
		perms[code] = true
	}
	return &Identity{Staff: true, UserID: p.UserID, BranchID: p.BranchID, Perms: perms}
}

// RegisterNotifications mounts GET /notifications?after=ID on the authenticated /pos group: what the caller may
// see from the last ten minutes, or since the restaurant's midnight with today=true.
func RegisterNotifications(r fiber.Router, db *gorm.DB, loc *time.Location) {
	r.Get("/notifications", func(c fiber.Ctx) error {
		p, ok := authz.From(c)
		if !ok {
			return httpx.NewError(fiber.StatusUnauthorized, "UNAUTHORIZED", "Authentication required")
		}
		after, _ := strconv.ParseInt(c.Query("after"), 10, 64)
		since := time.Now().Add(-BacklogWindow)
		if c.Query("today") == "true" {
			y, m, d := time.Now().In(loc).Date()
			since = time.Date(y, m, d, 0, 0, 0, 0, loc)
		}
		events, err := Backlog(c.Context(), db, staffIdentity(p), max(after, 0), since)
		if err != nil {
			return err
		}
		out := make([]Message, len(events))
		for i, e := range events {
			out[i] = MessageFor(e)
		}
		return httpx.OK(c, fiber.StatusOK, out)
	})
}

// GuestTicket issues a ticket for an already authenticated guest.
func (h *Hub) GuestTicket(c fiber.Ctx, id *Identity) error { return h.respond(c, id) }

func (h *Hub) respond(c fiber.Ctx, id *Identity) error {
	tok, exp, err := h.IssueTicket(id)
	if err != nil {
		return err
	}
	return httpx.OK(c, fiber.StatusCreated, TicketResponse{Ticket: tok, ExpiresAt: exp})
}
