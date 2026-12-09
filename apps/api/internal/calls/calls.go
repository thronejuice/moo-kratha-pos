// Package calls lets a guest ask for staff or for the bill, and lets staff acknowledge it. A call is stored in
// staff_calls (who acknowledged it and when) and announced as a "staff.call" notification.
package calls

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	"gorm.io/gorm"

	"moo-kratha-pos/api/internal/authz"
	"moo-kratha-pos/api/internal/httpx"
	"moo-kratha-pos/api/internal/id"
	"moo-kratha-pos/api/internal/notify"
	"moo-kratha-pos/api/internal/sessions"
)

// Reasons a guest can give.
const (
	ReasonStaff = "staff"
	ReasonBill  = "bill"
)

// ackVisible is how long a guest still sees "the staff know" after an acknowledgement.
const ackVisible = 60 * time.Second

// Service stores and reads calls.
type Service struct{ db *gorm.DB }

// NewService creates the calls service.
func NewService(db *gorm.DB) *Service { return &Service{db: db} }

// Create records a call from a guest. It returns the notification to announce, or nil when the same reason is
// already waiting for this session (pressing twice does not ring twice).
func (s *Service) Create(ctx context.Context, ss *sessions.Session, reason string) (*notify.Event, error) {
	var ev *notify.Event
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		callID := id.New()
		res := tx.Exec(`
			INSERT INTO staff_calls (id, restaurant_id, branch_id, dining_session_id, reason)
			VALUES (?, ?, ?, ?, ?)
			ON CONFLICT (dining_session_id, reason) WHERE acknowledged_at IS NULL DO NOTHING`,
			callID, ss.RestaurantID, ss.BranchID, ss.ID, reason)
		if res.Error != nil {
			return fmt.Errorf("insert staff call: %w", res.Error)
		}
		if res.RowsAffected == 0 {
			return nil
		}
		var code string
		if err := tx.Table("tables").Select("code").Where("id = ?", ss.TableID).Scan(&code).Error; err != nil {
			return fmt.Errorf("load table: %w", err)
		}
		payload, err := json.Marshal(map[string]any{"session_id": ss.ID, "table_id": ss.TableID, "table_code": code, "reason": reason, "call_id": callID})
		if err != nil {
			return fmt.Errorf("marshal payload: %w", err)
		}
		sid := ss.ID
		e := notify.Event{RestaurantID: ss.RestaurantID, BranchID: ss.BranchID, SessionID: &sid,
			Kind: notify.KindStaffCall, EventKey: "call:" + callID.String(), Payload: payload}
		if _, err := notify.Insert(ctx, tx, &e); err != nil {
			return err
		}
		ev = &e
		return nil
	})
	return ev, err
}

// GuestCall is what a guest sees of a call: waiting, or acknowledged within the last minute.
type GuestCall struct {
	Reason       string `json:"reason"`
	Acknowledged bool   `json:"acknowledged"`
}

// ForGuest returns the newest call of each reason that is still waiting or was acknowledged a moment ago.
func (s *Service) ForGuest(ctx context.Context, sessionID uuid.UUID) ([]GuestCall, error) {
	out := []GuestCall{}
	err := s.db.WithContext(ctx).Raw(`
		SELECT DISTINCT ON (reason) reason, acknowledged_at IS NOT NULL AS acknowledged
		FROM staff_calls
		WHERE dining_session_id = ? AND (acknowledged_at IS NULL OR acknowledged_at > ?)
		ORDER BY reason, created_at DESC`, sessionID, time.Now().Add(-ackVisible)).Scan(&out).Error
	if err != nil {
		return nil, fmt.Errorf("list guest calls: %w", err)
	}
	return out, nil
}

// Item is a waiting call as staff see it.
type Item struct {
	ID        uuid.UUID `json:"id"`
	SessionID uuid.UUID `json:"session_id"`
	TableCode string    `json:"table_code"`
	Reason    string    `json:"reason"`
	CreatedAt time.Time `json:"created_at"`
}

// Waiting lists the unacknowledged calls of a branch whose session is still open, oldest first.
func (s *Service) Waiting(ctx context.Context, branchID uuid.UUID) ([]Item, error) {
	out := []Item{}
	err := s.db.WithContext(ctx).Raw(`
		SELECT c.id, c.dining_session_id AS session_id, t.code AS table_code, c.reason, c.created_at
		FROM staff_calls c
		JOIN dining_sessions s ON s.id = c.dining_session_id
		JOIN tables t ON t.id = s.table_id
		WHERE c.branch_id = ? AND c.acknowledged_at IS NULL AND s.status IN ?
		ORDER BY c.created_at, c.id`, branchID, []string{sessions.StatusActive, sessions.StatusPaymentPending}).Scan(&out).Error
	if err != nil {
		return nil, fmt.Errorf("list staff calls: %w", err)
	}
	return out, nil
}

// Acknowledge marks a call as seen by the caller. Acknowledging twice is harmless.
func (s *Service) Acknowledge(ctx context.Context, p *authz.Principal, callID uuid.UUID) error {
	res := s.db.WithContext(ctx).Exec(`
		UPDATE staff_calls SET acknowledged_at = NOW(), acknowledged_by = ?
		WHERE id = ? AND branch_id = ? AND acknowledged_at IS NULL`, p.UserID, callID, p.BranchID)
	if res.Error != nil {
		return fmt.Errorf("acknowledge staff call: %w", res.Error)
	}
	if res.RowsAffected > 0 {
		return nil
	}
	var n int64
	if err := s.db.WithContext(ctx).Table("staff_calls").Where("id = ? AND branch_id = ?", callID, p.BranchID).Count(&n).Error; err != nil {
		return fmt.Errorf("find staff call: %w", err)
	}
	if n == 0 {
		return httpx.NewError(fiber.StatusNotFound, "NOT_FOUND", "Call not found")
	}
	return nil
}

// Handler serves the staff endpoints under /pos.
type Handler struct{ svc *Service }

// NewHandler creates the staff handler.
func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// Register mounts the routes on the authenticated /pos group.
func (h *Handler) Register(r fiber.Router) {
	r.Get("/staff-calls", authz.Require("sessions.read"), func(c fiber.Ctx) error {
		p, _ := authz.From(c)
		out, err := h.svc.Waiting(c.Context(), p.BranchID)
		if err != nil {
			return err
		}
		return httpx.OK(c, fiber.StatusOK, out)
	})
	r.Post("/staff-calls/:id/acknowledge", authz.Require("sessions.write"), func(c fiber.Ctx) error {
		p, _ := authz.From(c)
		callID, err := uuid.Parse(c.Params("id"))
		if err != nil {
			return httpx.NewError(fiber.StatusBadRequest, "VALIDATION_ERROR", "id must be a UUID")
		}
		if err := h.svc.Acknowledge(c.Context(), p, callID); err != nil {
			return err
		}
		return c.SendStatus(fiber.StatusNoContent)
	})
}
