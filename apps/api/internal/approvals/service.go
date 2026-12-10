// Package approvals lets staff ask for a discount or a time extension they may not give themselves; a manager
// approves or rejects. Approving runs the normal discount or extension logic in the same transaction.
package approvals

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"moo-kratha-pos/api/internal/audit"
	"moo-kratha-pos/api/internal/authz"
	"moo-kratha-pos/api/internal/httpx"
	"moo-kratha-pos/api/internal/id"
	"moo-kratha-pos/api/internal/payments"
	"moo-kratha-pos/api/internal/pricing"
	"moo-kratha-pos/api/internal/sessions"
)

// Kinds and statuses of a request.
const (
	KindDiscount = "discount"
	KindExtend   = "extend"

	StatusPending   = "pending"
	StatusApproved  = "approved"
	StatusRejected  = "rejected"
	StatusCancelled = "cancelled"
)

// Service stores and decides approval requests.
type Service struct {
	db       *gorm.DB
	payments *payments.Service
	sessions *sessions.Service
}

// NewService creates the service.
func NewService(db *gorm.DB, loc *time.Location) *Service {
	return &Service{db: db, payments: payments.NewService(db, loc), sessions: sessions.NewService(db, loc)}
}

// CreateInput is a request. DiscountKind and Value are for discounts, Minutes for extensions.
type CreateInput struct {
	Kind         string
	DiscountKind string
	Value        float64
	Minutes      int
	Reason       string
}

// View is a request as the API returns it.
type View struct {
	ID              uuid.UUID       `json:"id"`
	Kind            string          `json:"kind"`
	Status          string          `json:"status"`
	SessionID       uuid.UUID       `json:"session_id"`
	TableCode       string          `json:"table_code"`
	RequestedByName string          `json:"requested_by_name"`
	Payload         json.RawMessage `json:"payload"`
	Reason          string          `json:"reason"`
	Note            *string         `json:"note"`
	DecidedByName   *string         `json:"decided_by_name"`
	CreatedAt       time.Time       `json:"created_at"`
	DecidedAt       *time.Time      `json:"decided_at"`
}

type row struct {
	View
	RequestedBy uuid.UUID
}

const selectView = `SELECT r.id, r.kind, r.status, r.dining_session_id AS session_id, t.code AS table_code,
	u.display_name AS requested_by_name, r.payload, COALESCE(r.payload->>'reason', '') AS reason, r.note,
	d.display_name AS decided_by_name, r.created_at, r.decided_at, r.requested_by
FROM approval_requests r
JOIN dining_sessions s ON s.id = r.dining_session_id
JOIN tables t ON t.id = s.table_id
JOIN users u ON u.id = r.requested_by
LEFT JOIN users d ON d.id = r.decided_by`

func errValidation(msg string) error {
	return httpx.NewError(fiber.StatusBadRequest, "VALIDATION_ERROR", msg)
}

func conflict(code, msg string) error { return httpx.NewError(fiber.StatusConflict, code, msg) }

func notFound() error {
	return httpx.NewError(fiber.StatusNotFound, "REQUEST_NOT_FOUND", "Request not found")
}

func entry(p *authz.Principal, action string, rid uuid.UUID, after any, meta audit.Meta) audit.Entry {
	return audit.Entry{
		RestaurantID: p.RestaurantID, BranchID: &p.BranchID, ActorUserID: &p.UserID,
		Action: action, EntityType: "approval_request", EntityID: rid.String(), After: after, Meta: meta,
	}
}

func validate(in CreateInput) (map[string]any, error) {
	reason := trim(in.Reason)
	if reason == "" {
		return nil, errValidation("a reason is required")
	}
	switch in.Kind {
	case KindDiscount:
		switch {
		case in.DiscountKind != pricing.DiscountAmount && in.DiscountKind != pricing.DiscountPercent:
			return nil, errValidation("discount_kind must be amount or percent")
		case in.Value <= 0 || !decimal.NewFromFloat(in.Value).Equal(decimal.NewFromFloat(in.Value).Round(2)):
			return nil, errValidation("value must be positive with at most 2 decimals")
		case in.DiscountKind == pricing.DiscountPercent && in.Value > 100:
			return nil, errValidation("a percent discount cannot exceed 100")
		}
		return map[string]any{"discount_kind": in.DiscountKind, "value": in.Value, "reason": reason}, nil
	case KindExtend:
		for _, m := range sessions.AllowedExtensions {
			if m == in.Minutes {
				return map[string]any{"minutes": in.Minutes, "reason": reason}, nil
			}
		}
		return nil, errValidation("minutes must be 15, 30 or 60")
	}
	return nil, errValidation("kind must be discount or extend")
}

// Create files a request for an open session of the principal's branch.
func (s *Service) Create(ctx context.Context, p *authz.Principal, sid uuid.UUID, in CreateInput, meta audit.Meta) (*View, error) {
	payload, err := validate(in)
	if err != nil {
		return nil, err
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("encode payload: %w", err)
	}
	rid := id.New()
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var status string
		q := tx.Raw("SELECT status FROM dining_sessions WHERE id = ? AND branch_id = ?", sid, p.BranchID).Scan(&status)
		if q.Error != nil {
			return q.Error
		}
		if q.RowsAffected == 0 {
			return httpx.NewError(fiber.StatusNotFound, "SESSION_NOT_FOUND", "Session not found")
		}
		if status != sessions.StatusActive && status != sessions.StatusPaymentPending {
			return conflict("SESSION_NOT_OPEN", "This session is already closed")
		}
		if in.Kind == KindExtend && status != sessions.StatusActive {
			return conflict("SESSION_NOT_ACTIVE", "Only an active session can be extended")
		}
		err := tx.Exec(`INSERT INTO approval_requests (id, restaurant_id, branch_id, dining_session_id, kind, payload, requested_by)
			VALUES (?, ?, ?, ?, ?, ?::jsonb, ?)`, rid, p.RestaurantID, p.BranchID, sid, in.Kind, string(raw), p.UserID).Error
		var pg *pgconn.PgError
		if errors.As(err, &pg) && pg.Code == "23505" {
			return conflict("REQUEST_PENDING", "A request of this kind is already waiting for a decision")
		}
		if err != nil {
			return err
		}
		return audit.Record(ctx, tx, entry(p, "approval.request", rid, map[string]any{"session_id": sid, "kind": in.Kind, "request": payload}, meta))
	})
	if err != nil {
		return nil, err
	}
	return s.get(ctx, s.db, p, rid)
}

func (s *Service) get(ctx context.Context, db *gorm.DB, p *authz.Principal, rid uuid.UUID) (*View, error) {
	var r row
	q := db.WithContext(ctx).Raw(selectView+" WHERE r.id = ? AND r.branch_id = ?", rid, p.BranchID).Scan(&r)
	if q.Error != nil {
		return nil, fmt.Errorf("load request: %w", q.Error)
	}
	if q.RowsAffected == 0 {
		return nil, notFound()
	}
	return &r.View, nil
}

// List returns requests of the branch, newest first. Deciders see everyone's; others only their own. Pending
// requests of sessions that are no longer open are hidden.
func (s *Service) List(ctx context.Context, p *authz.Principal, status string) ([]View, error) {
	if status == "" {
		status = StatusPending
	}
	// shortcut: requests of closed sessions are cancelled lazily here, not when the session closes; move it to the
	// close/cancel paths if a request's final state is ever needed before someone lists them.
	if err := s.db.WithContext(ctx).Exec(`UPDATE approval_requests r SET status = 'cancelled', note = 'session closed'
		FROM dining_sessions s WHERE s.id = r.dining_session_id AND r.branch_id = ? AND r.status = 'pending'
		AND s.status NOT IN ('active', 'payment_pending')`, p.BranchID).Error; err != nil {
		return nil, fmt.Errorf("expire requests: %w", err)
	}
	where, args := " WHERE r.branch_id = ? AND r.status = ?", []any{p.BranchID, status}
	if !p.Has("approvals.decide") {
		where += " AND r.requested_by = ?"
		args = append(args, p.UserID)
	}
	var rows []row
	if err := s.db.WithContext(ctx).Raw(selectView+where+" ORDER BY r.created_at DESC LIMIT 200", args...).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("list requests: %w", err)
	}
	out := make([]View, len(rows))
	for i, r := range rows {
		out[i] = r.View
	}
	return out, nil
}

type stored struct {
	ID          uuid.UUID
	SessionID   uuid.UUID `gorm:"column:dining_session_id"`
	Kind        string
	Payload     []byte
	Status      string
	RequestedBy uuid.UUID
}

func (s *Service) lock(ctx context.Context, tx *gorm.DB, p *authz.Principal, rid uuid.UUID) (*stored, error) {
	var r stored
	err := tx.WithContext(ctx).Table("approval_requests").Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id = ? AND branch_id = ?", rid, p.BranchID).Take(&r).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, notFound()
	}
	if err != nil {
		return nil, fmt.Errorf("load request: %w", err)
	}
	if r.Status != StatusPending {
		return nil, conflict("REQUEST_NOT_PENDING", "This request was already decided")
	}
	return &r, nil
}

// Decide approves or rejects a pending request. Approving applies the change as the approver; if the change is
// no longer possible its error comes back and the request stays pending.
func (s *Service) Decide(ctx context.Context, p *authz.Principal, rid uuid.UUID, approve bool, note string, meta audit.Meta) (*View, error) {
	note = trim(note)
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		r, err := s.lock(ctx, tx, p, rid)
		if err != nil {
			return err
		}
		if r.RequestedBy == p.UserID {
			return conflict("CANNOT_DECIDE_OWN", "You cannot decide your own request")
		}
		status, action := StatusRejected, "approval.reject"
		if approve {
			status, action = StatusApproved, "approval.approve"
			if err := s.apply(ctx, tx, p, r, meta); err != nil {
				var app *httpx.AppError
				if errors.As(err, &app) {
					return err
				}
				return fmt.Errorf("apply approved request: %w", err)
			}
		}
		if err := tx.Exec(`UPDATE approval_requests SET status = ?, decided_by = ?, decided_at = NOW(), note = NULLIF(?, '') WHERE id = ?`,
			status, p.UserID, note, rid).Error; err != nil {
			return err
		}
		return audit.Record(ctx, tx, entry(p, action, rid, map[string]any{"session_id": r.SessionID, "kind": r.Kind, "requested_by": r.RequestedBy, "note": note}, meta))
	})
	if err != nil {
		return nil, err
	}
	return s.get(ctx, s.db, p, rid)
}

func (s *Service) apply(ctx context.Context, tx *gorm.DB, p *authz.Principal, r *stored, meta audit.Meta) error {
	var pl struct {
		DiscountKind string  `json:"discount_kind"`
		Value        float64 `json:"value"`
		Minutes      int     `json:"minutes"`
		Reason       string  `json:"reason"`
	}
	if err := json.Unmarshal(r.Payload, &pl); err != nil {
		return fmt.Errorf("decode payload: %w", err)
	}
	if r.Kind == KindDiscount {
		_, err := s.payments.SetDiscountTx(ctx, tx, p, r.SessionID, payments.DiscountInput{Kind: pl.DiscountKind, Value: pl.Value, Reason: pl.Reason}, meta)
		return err
	}
	_, err := s.sessions.ExtendTx(ctx, tx, p, r.SessionID, pl.Minutes, pl.Reason, meta)
	return err
}

// Cancel withdraws the caller's own pending request.
func (s *Service) Cancel(ctx context.Context, p *authz.Principal, rid uuid.UUID, meta audit.Meta) (*View, error) {
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		r, err := s.lock(ctx, tx, p, rid)
		if err != nil {
			return err
		}
		if r.RequestedBy != p.UserID {
			return notFound()
		}
		if err := tx.Exec(`UPDATE approval_requests SET status = ?, decided_at = NOW() WHERE id = ?`, StatusCancelled, rid).Error; err != nil {
			return err
		}
		return audit.Record(ctx, tx, entry(p, "approval.cancel", rid, map[string]any{"session_id": r.SessionID, "kind": r.Kind}, meta))
	})
	if err != nil {
		return nil, err
	}
	return s.get(ctx, s.db, p, rid)
}
