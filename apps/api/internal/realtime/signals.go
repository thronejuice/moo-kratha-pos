package realtime

import (
	"strings"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	"gorm.io/gorm"

	"moo-kratha-pos/api/internal/authz"
)

// SignalOnWrite returns middleware for an authenticated route group: after a request that changed something
// (a non-GET that succeeded) it tells the branch, and the guests of the session involved, to look again. One
// place covers every mutation, including ones added later. It runs after authentication.
func (h *Hub) SignalOnWrite(db *gorm.DB, config bool) fiber.Handler {
	return func(c fiber.Ctx) error {
		err := c.Next()
		if err != nil || c.Method() == fiber.MethodGet || c.Method() == fiber.MethodHead || c.Response().StatusCode() >= 300 || strings.HasSuffix(c.Path(), "/ws-ticket") {
			return err
		}
		p, ok := authz.From(c)
		if !ok {
			return nil
		}
		if config {
			h.Signal(p.BranchID, nil, TopicConfig)
			return nil
		}
		sid := sessionOf(c, db, p.BranchID)
		h.Signal(p.BranchID, sid, TopicTable)
		h.Signal(p.BranchID, sid, TopicOrder)
		return nil
	}
}

// sessionOf finds the dining session a /pos request touched, so its guests hear about it too.
func sessionOf(c fiber.Ctx, db *gorm.DB, branchID uuid.UUID) *uuid.UUID {
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return nil
	}
	path := c.Path()
	var sid uuid.UUID
	switch {
	case strings.Contains(path, "/sessions/"):
		return &id
	case strings.Contains(path, "/order-items/"):
		// Row().Scan, not gorm's Scan: gorm reads a uuid.UUID destination as a byte array.
		err = db.WithContext(c.Context()).Raw(`
			SELECT o.dining_session_id FROM order_items i JOIN orders o ON o.id = i.order_id
			WHERE i.id = ? AND o.branch_id = ?`, id, branchID).Row().Scan(&sid)
	case strings.Contains(path, "/staff-calls/"):
		err = db.WithContext(c.Context()).Raw(
			`SELECT dining_session_id FROM staff_calls WHERE id = ? AND branch_id = ?`, id, branchID).Row().Scan(&sid)
	case strings.Contains(path, "/payments/"):
		err = db.WithContext(c.Context()).Raw(
			`SELECT dining_session_id FROM payments WHERE id = ? AND branch_id = ?`, id, branchID).Row().Scan(&sid)
	default:
		return nil
	}
	if err != nil || sid == uuid.Nil {
		return nil
	}
	return &sid
}
