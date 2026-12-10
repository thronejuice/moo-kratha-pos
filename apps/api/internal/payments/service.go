package payments

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"moo-kratha-pos/api/internal/audit"
	"moo-kratha-pos/api/internal/authz"
	"moo-kratha-pos/api/internal/docnum"
	"moo-kratha-pos/api/internal/httpx"
	"moo-kratha-pos/api/internal/id"
	"moo-kratha-pos/api/internal/orders"
	"moo-kratha-pos/api/internal/pricing"
	"moo-kratha-pos/api/internal/sessions"
)

// Service implements payment rules. Every record is scoped to the actor's branch.
type Service struct {
	db       *gorm.DB
	loc      *time.Location
	orders   *orders.Service
	sessions *sessions.Service
	now      func() time.Time
}

// NewService creates the payments service.
func NewService(db *gorm.DB, loc *time.Location) *Service {
	return &Service{
		db: db, loc: loc, orders: orders.NewService(db, loc), sessions: sessions.NewService(db, loc),
		now: func() time.Time { return time.Now().UTC() },
	}
}

// PayInput is a payment to record. Amount may be omitted; it must equal the balance when given.
type PayInput struct {
	Method    string
	Amount    *float64
	Received  *float64
	Reference string
}

// DiscountInput is a bill discount.
type DiscountInput struct {
	Kind   string
	Value  float64
	Reason string
}

func wrap(err error, what string) error {
	if err == nil {
		return nil
	}
	var app *httpx.AppError
	if errors.As(err, &app) {
		return err
	}
	return fmt.Errorf("%s: %w", what, err)
}

func errValidation(msg string) error {
	return httpx.NewError(fiber.StatusBadRequest, "VALIDATION_ERROR", msg)
}

func conflict(code, msg string) error { return httpx.NewError(fiber.StatusConflict, code, msg) }

func entry(p *authz.Principal, action, entity string, entityID uuid.UUID, before, after any, meta audit.Meta) audit.Entry {
	return audit.Entry{
		RestaurantID: p.RestaurantID, BranchID: &p.BranchID, ActorUserID: &p.UserID,
		Action: action, EntityType: entity, EntityID: entityID.String(), Before: before, After: after, Meta: meta,
	}
}

func isOpen(ss *sessions.Session) bool {
	return ss.Status == sessions.StatusActive || ss.Status == sessions.StatusPaymentPending
}

func twoDecimals(v float64) bool {
	d := decimal.NewFromFloat(v)
	return d.Equal(d.Round(2))
}

// lock loads and row-locks a session of the actor's branch.
func (s *Service) lock(ctx context.Context, tx *gorm.DB, p *authz.Principal, sid uuid.UUID) (*sessions.Session, error) {
	var ss sessions.Session
	err := tx.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND branch_id = ?", sid, p.BranchID).Take(&ss).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, httpx.NewError(fiber.StatusNotFound, "SESSION_NOT_FOUND", "Session not found")
	}
	if err != nil {
		return nil, fmt.Errorf("load session: %w", err)
	}
	return &ss, nil
}

func hasPayments(tx *gorm.DB, sid uuid.UUID) (bool, error) {
	var n int64
	err := tx.Table("payments").Where("dining_session_id = ? AND status = ?", sid, StatusPaid).Count(&n).Error
	return n > 0, err
}

func (s *Service) requireNoPayments(tx *gorm.DB, sid uuid.UUID) error {
	paid, err := hasPayments(tx, sid)
	if err != nil {
		return fmt.Errorf("check payments: %w", err)
	}
	if paid {
		return conflict("SESSION_HAS_PAYMENTS", "Void the payment first")
	}
	return nil
}

// RequestPayment freezes ordering and moves the session to payment_pending.
func (s *Service) RequestPayment(ctx context.Context, p *authz.Principal, sid uuid.UUID, meta audit.Meta) (*sessions.Session, error) {
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		ss, err := s.lock(ctx, tx, p, sid)
		if err != nil {
			return err
		}
		if ss.Status != sessions.StatusActive {
			return conflict("SESSION_NOT_ACTIVE", "Payment can only be requested for an active session")
		}
		if err := tx.Model(&sessions.Session{}).Where("id = ?", sid).Update("status", sessions.StatusPaymentPending).Error; err != nil {
			return err
		}
		return audit.Record(ctx, tx, entry(p, "session.request_payment", "dining_session", sid,
			map[string]any{"status": ss.Status}, map[string]any{"status": sessions.StatusPaymentPending}, meta))
	})
	if err != nil {
		return nil, wrap(err, "request payment")
	}
	return s.sessions.Get(ctx, p, sid)
}

// Resume returns a session waiting for payment to active so more can be ordered. Void payments first.
func (s *Service) Resume(ctx context.Context, p *authz.Principal, sid uuid.UUID, meta audit.Meta) (*sessions.Session, error) {
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		ss, err := s.lock(ctx, tx, p, sid)
		if err != nil {
			return err
		}
		if ss.Status != sessions.StatusPaymentPending {
			return conflict("SESSION_NOT_PENDING_PAYMENT", "This session is not waiting for payment")
		}
		if err := s.requireNoPayments(tx, sid); err != nil {
			return err
		}
		if err := tx.Model(&sessions.Session{}).Where("id = ?", sid).Update("status", sessions.StatusActive).Error; err != nil {
			return err
		}
		return audit.Record(ctx, tx, entry(p, "session.resume", "dining_session", sid,
			map[string]any{"status": ss.Status}, map[string]any{"status": sessions.StatusActive}, meta))
	})
	if err != nil {
		return nil, wrap(err, "resume session")
	}
	return s.sessions.Get(ctx, p, sid)
}

// SetDiscount sets or replaces the bill's single discount. An amount larger than the subtotal is refused.
func (s *Service) SetDiscount(ctx context.Context, p *authz.Principal, sid uuid.UUID, in DiscountInput, meta audit.Meta) (*orders.Bill, error) {
	var out *orders.Bill
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) (err error) {
		out, err = s.SetDiscountTx(ctx, tx, p, sid, in, meta)
		return err
	})
	if err != nil {
		return nil, wrap(err, "set discount")
	}
	return out, nil
}

// SetDiscountTx is SetDiscount inside the caller's transaction; errors are not wrapped.
func (s *Service) SetDiscountTx(ctx context.Context, tx *gorm.DB, p *authz.Principal, sid uuid.UUID, in DiscountInput, meta audit.Meta) (*orders.Bill, error) {
	in.Reason = strings.TrimSpace(in.Reason)
	switch {
	case in.Reason == "":
		return nil, errValidation("a reason is required")
	case in.Kind != pricing.DiscountAmount && in.Kind != pricing.DiscountPercent:
		return nil, errValidation("kind must be amount or percent")
	case in.Value <= 0 || !twoDecimals(in.Value):
		return nil, errValidation("value must be positive with at most 2 decimals")
	case in.Kind == pricing.DiscountPercent && in.Value > 100:
		return nil, errValidation("a percent discount cannot exceed 100")
	}
	var out *orders.Bill
	err := func() error {
		ss, err := s.lock(ctx, tx, p, sid)
		if err != nil {
			return err
		}
		if !isOpen(ss) {
			return conflict("SESSION_NOT_OPEN", "This session is already closed")
		}
		if err := s.requireNoPayments(tx, sid); err != nil {
			return err
		}
		before, err := s.orders.BillIn(ctx, tx, p, sid)
		if err != nil {
			return err
		}
		if in.Kind == pricing.DiscountAmount && in.Value > before.Subtotal {
			return httpx.NewError(fiber.StatusBadRequest, "DISCOUNT_TOO_LARGE", "The discount is larger than the bill")
		}
		row := map[string]any{"session_id": sid, "kind": in.Kind, "value": in.Value, "reason": in.Reason, "created_by": p.UserID}
		err = tx.Table("session_discounts").Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "session_id"}}, DoUpdates: clause.AssignmentColumns([]string{"kind", "value", "reason", "created_by"}),
		}).Create(row).Error
		if err != nil {
			return err
		}
		if out, err = s.orders.BillIn(ctx, tx, p, sid); err != nil {
			return err
		}
		return audit.Record(ctx, tx, entry(p, "discount.set", "dining_session", sid,
			before.DiscountInfo, map[string]any{"kind": in.Kind, "value": in.Value, "reason": in.Reason, "total": out.Total}, meta))
	}()
	if err != nil {
		return nil, err
	}
	return out, nil
}

// RemoveDiscount takes the discount off the bill.
func (s *Service) RemoveDiscount(ctx context.Context, p *authz.Principal, sid uuid.UUID, meta audit.Meta) (*orders.Bill, error) {
	var out *orders.Bill
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		ss, err := s.lock(ctx, tx, p, sid)
		if err != nil {
			return err
		}
		if !isOpen(ss) {
			return conflict("SESSION_NOT_OPEN", "This session is already closed")
		}
		if err := s.requireNoPayments(tx, sid); err != nil {
			return err
		}
		before, err := s.orders.BillIn(ctx, tx, p, sid)
		if err != nil {
			return err
		}
		if before.DiscountInfo == nil {
			return httpx.NewError(fiber.StatusNotFound, "DISCOUNT_NOT_FOUND", "This bill has no discount")
		}
		if err := tx.Exec("DELETE FROM session_discounts WHERE session_id = ?", sid).Error; err != nil {
			return err
		}
		if out, err = s.orders.BillIn(ctx, tx, p, sid); err != nil {
			return err
		}
		return audit.Record(ctx, tx, entry(p, "discount.remove", "dining_session", sid, before.DiscountInfo, nil, meta))
	})
	if err != nil {
		return nil, wrap(err, "remove discount")
	}
	return out, nil
}

// Pay records a payment for the full balance. Partial payments are not supported yet.
func (s *Service) Pay(ctx context.Context, p *authz.Principal, sid uuid.UUID, in PayInput, meta audit.Meta) (*Payment, error) {
	if in.Method != MethodCash && in.Method != MethodTransfer {
		return nil, errValidation("method must be cash or transfer")
	}
	ref := strings.TrimSpace(in.Reference)
	var out Payment
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		ss, err := s.lock(ctx, tx, p, sid)
		if err != nil {
			return err
		}
		if ss.Status != sessions.StatusPaymentPending {
			return conflict("SESSION_NOT_PENDING_PAYMENT", "Request payment before taking money")
		}
		bill, err := s.orders.BillIn(ctx, tx, p, sid)
		if err != nil {
			return err
		}
		remaining := decimal.NewFromFloat(bill.Remaining)
		if !remaining.IsPositive() {
			return conflict("ALREADY_PAID", "There is nothing left to pay")
		}
		if in.Amount != nil && !decimal.NewFromFloat(*in.Amount).Equal(remaining) {
			return httpx.NewError(fiber.StatusBadRequest, "PARTIAL_PAYMENT_NOT_SUPPORTED", "The payment must cover the whole balance")
		}
		row := Payment{
			ID: id.New(), RestaurantID: p.RestaurantID, BranchID: p.BranchID, SessionID: sid, Method: in.Method,
			Amount: bill.Remaining, Reference: ref, Status: StatusPaid, CreatedBy: &p.UserID,
		}
		if in.Method == MethodCash {
			received := decimal.NewFromFloat(bill.Remaining)
			if in.Received != nil {
				if !twoDecimals(*in.Received) {
					return errValidation("received must have at most 2 decimals")
				}
				received = decimal.NewFromFloat(*in.Received)
			}
			if received.LessThan(remaining) {
				return httpx.NewError(fiber.StatusBadRequest, "INSUFFICIENT_CASH", "The cash received is less than the balance")
			}
			r, _ := received.Float64()
			c, _ := received.Sub(remaining).Float64()
			row.Received, row.ChangeAmount = &r, c
		}
		if err := tx.Create(&row).Error; err != nil {
			return err
		}
		out = row
		return audit.Record(ctx, tx, entry(p, "payment.create", "payment", row.ID, nil, row, meta))
	})
	if err != nil {
		return nil, wrap(err, "pay")
	}
	return &out, nil
}

// List returns every payment of a session, voided ones included.
func (s *Service) List(ctx context.Context, p *authz.Principal, sid uuid.UUID) ([]Payment, error) {
	if _, err := s.sessions.Get(ctx, p, sid); err != nil {
		return nil, err
	}
	out := []Payment{}
	if err := s.db.WithContext(ctx).Where("dining_session_id = ?", sid).Order("created_at, id").Find(&out).Error; err != nil {
		return nil, fmt.Errorf("list payments: %w", err)
	}
	return out, nil
}

// Void cancels a payment while its session is still open. A reason is required.
func (s *Service) Void(ctx context.Context, p *authz.Principal, paymentID uuid.UUID, reason string, meta audit.Meta) (*Payment, error) {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return nil, errValidation("a reason is required")
	}
	var out Payment
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var pay Payment
		err := tx.WithContext(ctx).Where("id = ? AND branch_id = ?", paymentID, p.BranchID).Take(&pay).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return httpx.NewError(fiber.StatusNotFound, "PAYMENT_NOT_FOUND", "Payment not found")
		}
		if err != nil {
			return fmt.Errorf("load payment: %w", err)
		}
		ss, err := s.lock(ctx, tx, p, pay.SessionID)
		if err != nil {
			return err
		}
		if err := tx.WithContext(ctx).Where("id = ?", paymentID).Take(&pay).Error; err != nil {
			return fmt.Errorf("reload payment: %w", err)
		}
		if pay.Status != StatusPaid {
			return conflict("PAYMENT_ALREADY_VOIDED", "This payment was already voided")
		}
		if !isOpen(ss) {
			return conflict("SESSION_NOT_OPEN", "A payment cannot be voided after the table is closed")
		}
		now := s.now()
		upd := map[string]any{"status": StatusVoided, "void_reason": reason, "voided_by": p.UserID, "voided_at": now}
		if err := tx.Model(&Payment{}).Where("id = ?", paymentID).Updates(upd).Error; err != nil {
			return err
		}
		if err := tx.WithContext(ctx).Where("id = ?", paymentID).Take(&out).Error; err != nil {
			return fmt.Errorf("reload payment: %w", err)
		}
		return audit.Record(ctx, tx, entry(p, "payment.void", "payment", paymentID,
			map[string]any{"status": pay.Status, "amount": pay.Amount}, map[string]any{"status": StatusVoided, "reason": reason}, meta))
	})
	if err != nil {
		return nil, wrap(err, "void payment")
	}
	return &out, nil
}

// Close settles the session: the balance must be zero. It issues the receipt number, stores the bill as
// settled, completes the session and, when the restaurant requires it, sends the table to cleaning.
func (s *Service) Close(ctx context.Context, p *authz.Principal, sid uuid.UUID, meta audit.Meta) (*CloseResult, error) {
	var out CloseResult
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		ss, err := s.lock(ctx, tx, p, sid)
		if err != nil {
			return err
		}
		if !isOpen(ss) {
			return conflict("SESSION_NOT_OPEN", "This session is already closed")
		}
		bill, err := s.orders.BillIn(ctx, tx, p, sid)
		if err != nil {
			return err
		}
		if bill.Remaining > 0 {
			return conflict("BALANCE_DUE", fmt.Sprintf("There is still %.2f to pay", bill.Remaining))
		}
		now := s.now()
		number, err := docnum.Next(tx, p.BranchID, "receipt", "R", now, s.loc)
		if err != nil {
			return err
		}
		snap, err := json.Marshal(bill)
		if err != nil {
			return fmt.Errorf("marshal bill: %w", err)
		}
		upd := map[string]any{
			"status": sessions.StatusCompleted, "closed_at": now, "closed_by": p.UserID,
			"receipt_number": number, "bill_snapshot": string(snap),
		}
		if err := tx.Model(&sessions.Session{}).Where("id = ?", sid).Updates(upd).Error; err != nil {
			return err
		}
		if err := sessions.CancelTimerJobs(ctx, tx, sid); err != nil {
			return err
		}
		var cfg struct{ RequireCleaning bool }
		if err := tx.Table("restaurants").Select("require_cleaning").Where("id = ?", p.RestaurantID).Take(&cfg).Error; err != nil {
			return fmt.Errorf("load settings: %w", err)
		}
		if cfg.RequireCleaning {
			if err := tx.Table("tables").Where("id = ?", ss.TableID).Update("cleaning_since", now).Error; err != nil {
				return err
			}
		}
		out = CloseResult{SessionID: sid, ReceiptNumber: number, ClosedAt: now}
		return audit.Record(ctx, tx, entry(p, "session.close", "dining_session", sid,
			map[string]any{"status": ss.Status}, map[string]any{"status": sessions.StatusCompleted, "receipt_number": number, "total": bill.Total}, meta))
	})
	if err != nil {
		return nil, wrap(err, "close session")
	}
	return &out, nil
}

// Receipt returns the printable receipt of a closed session.
func (s *Service) Receipt(ctx context.Context, p *authz.Principal, sid uuid.UUID) (*Receipt, error) {
	ss, err := s.sessions.Get(ctx, p, sid)
	if err != nil {
		return nil, err
	}
	if ss.Status != sessions.StatusCompleted || ss.ReceiptNumber == nil || ss.ClosedAt == nil {
		return nil, conflict("SESSION_NOT_CLOSED", "The receipt is available once the table is closed")
	}
	bill, err := s.orders.Bill(ctx, p, sid)
	if err != nil {
		return nil, err
	}
	var meta struct {
		RestaurantName string
		BranchName     string
		BranchAddress  string
		BranchPhone    string
		TableCode      string
		ClosedBy       string
	}
	err = s.db.WithContext(ctx).Raw(`SELECT r.name AS restaurant_name, b.name AS branch_name, b.address AS branch_address,
			b.phone AS branch_phone, t.code AS table_code, COALESCE(u.display_name, '') AS closed_by
		FROM dining_sessions d
		JOIN restaurants r ON r.id = d.restaurant_id
		JOIN branches b ON b.id = d.branch_id
		JOIN tables t ON t.id = d.table_id
		LEFT JOIN users u ON u.id = d.closed_by
		WHERE d.id = ?`, sid).Scan(&meta).Error
	if err != nil {
		return nil, fmt.Errorf("load receipt header: %w", err)
	}
	pays := []Payment{}
	if err := s.db.WithContext(ctx).Where("dining_session_id = ? AND status = ?", sid, StatusPaid).Order("created_at, id").Find(&pays).Error; err != nil {
		return nil, fmt.Errorf("load receipt payments: %w", err)
	}
	return &Receipt{
		ReceiptNumber: *ss.ReceiptNumber, SessionNumber: ss.SessionNumber, RestaurantName: meta.RestaurantName,
		BranchName: meta.BranchName, BranchAddress: meta.BranchAddress, BranchPhone: meta.BranchPhone, TableCode: meta.TableCode,
		StartedAt: ss.StartedAt, ClosedAt: *ss.ClosedAt, ClosedBy: meta.ClosedBy, Guests: ss.Guests, Bill: *bill, Payments: pays,
	}, nil
}
