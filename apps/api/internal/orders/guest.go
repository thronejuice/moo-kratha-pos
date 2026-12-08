package orders

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	"gorm.io/gorm"

	"moo-kratha-pos/api/internal/audit"
	"moo-kratha-pos/api/internal/httpx"
	"moo-kratha-pos/api/internal/notify"
	"moo-kratha-pos/api/internal/sessions"
)

// SourceQR marks orders placed by guests.
const SourceQR = "qr"

// GuestLimits are the restaurant's rules for orders placed through a QR code.
type GuestLimits struct {
	MaxItemQuantity int
	MaxPendingItems int
	CancelWindow    time.Duration
}

func guestEntry(ss *sessions.Session, action, entity string, entityID uuid.UUID, before, after any, meta audit.Meta) audit.Entry {
	return audit.Entry{
		RestaurantID: ss.RestaurantID, BranchID: &ss.BranchID,
		Action: action, EntityType: entity, EntityID: entityID.String(), Before: before, After: after, Meta: meta,
	}
}

// requestHash identifies a basket so a reused Idempotency-Key with different contents is caught.
func requestHash(in CreateInput) string {
	type line struct {
		Item uuid.UUID `json:"i"`
		Qty  int       `json:"q"`
		Note string    `json:"n"`
	}
	lines := make([]line, len(in.Items))
	for i, it := range in.Items {
		lines[i] = line{it.MenuItemID, it.Quantity, it.Note}
	}
	b, _ := json.Marshal(struct {
		Note  string `json:"note"`
		Lines []line `json:"lines"`
	}{in.Note, lines})
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// replay returns the order already made with this key in the session, or nil when the key is new. Call it after
// locking the session, so two submits with one key are serialised and the second sees the first.
func (s *Service) replay(ctx context.Context, tx *gorm.DB, sid, key uuid.UUID, hash string) (*Order, error) {
	var prev struct {
		RequestHash string
		OrderID     uuid.UUID
	}
	err := tx.WithContext(ctx).Table("order_requests").Select("request_hash, order_id").
		Where("dining_session_id = ? AND idempotency_key = ?", sid, key).Take(&prev).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("find idempotency key: %w", err)
	}
	if prev.RequestHash != hash {
		return nil, httpx.NewError(fiber.StatusUnprocessableEntity, "IDEMPOTENCY_KEY_REUSED", "This request key was already used for a different order")
	}
	return s.order(ctx, tx, prev.OrderID)
}

func remember(ctx context.Context, tx *gorm.DB, sid, key uuid.UUID, hash string, orderID uuid.UUID) error {
	err := tx.WithContext(ctx).Exec(`INSERT INTO order_requests (dining_session_id, idempotency_key, request_hash, order_id) VALUES (?, ?, ?, ?)`,
		sid, key, hash, orderID).Error
	if err != nil {
		return fmt.Errorf("store idempotency key: %w", err)
	}
	return nil
}

// CreateAsGuest places an order on behalf of a table's guests. key makes the submit idempotent: repeating it for
// the same session returns the first order (replayed = true) and creates nothing. Guests cannot order after the
// session has run out of time; a manager has to do that.
func (s *Service) CreateAsGuest(ctx context.Context, ss *sessions.Session, key uuid.UUID, in CreateInput, lim GuestLimits, meta audit.Meta) (order *Order, replayed bool, err error) {
	if err := validateLines(in); err != nil {
		return nil, false, err
	}
	for _, it := range in.Items {
		if it.Quantity > lim.MaxItemQuantity {
			return nil, false, httpx.NewError(fiber.StatusBadRequest, "QUANTITY_LIMIT",
				fmt.Sprintf("You can order at most %d of one item at a time", lim.MaxItemQuantity))
		}
	}
	hash := requestHash(in)
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		locked, err := s.sessionIn(ctx, tx, ss.BranchID, ss.ID, true)
		if err != nil {
			return err
		}
		if order, err = s.replay(ctx, tx, locked.ID, key, hash); err != nil || order != nil {
			replayed = order != nil
			return err
		}
		if locked.Status != sessions.StatusActive {
			return httpx.NewError(fiber.StatusConflict, "SESSION_NOT_ACTIVE", "Ordering is closed for this table; please ask the staff")
		}
		now := s.now()
		if !now.Before(locked.ExpiresAt) {
			return httpx.NewError(fiber.StatusConflict, "SESSION_EXPIRED", "Your time is up; please ask the staff to order for you")
		}
		var pending int64
		err = tx.WithContext(ctx).Table("order_items").Joins("JOIN orders o ON o.id = order_items.order_id").
			Where("o.dining_session_id = ? AND order_items.status = ?", locked.ID, StatusPending).Count(&pending).Error
		if err != nil {
			return fmt.Errorf("count pending items: %w", err)
		}
		if int(pending)+len(in.Items) > lim.MaxPendingItems {
			return httpx.NewError(fiber.StatusConflict, "TOO_MANY_PENDING", "Too many dishes are still waiting; please wait for some to be served")
		}
		if order, err = s.place(ctx, tx, locked, in, SourceQR, nil, now); err != nil {
			return err
		}
		if err := raiseOrderEvent(ctx, tx, locked, order); err != nil {
			return err
		}
		if err := remember(ctx, tx, locked.ID, key, hash, order.ID); err != nil {
			return err
		}
		return audit.Record(ctx, tx, guestEntry(locked, "order.create", "order", order.ID, nil, order, meta))
	})
	if err != nil {
		return nil, false, wrap(err, "create guest order")
	}
	return order, replayed, nil
}

// raiseOrderEvent tells the floor and the kitchen that guests ordered. Staff orders raise none: they know.
func raiseOrderEvent(ctx context.Context, tx *gorm.DB, ss *sessions.Session, o *Order) error {
	var table struct{ Code string }
	if err := tx.WithContext(ctx).Table("tables").Select("code").Where("id = ?", ss.TableID).Take(&table).Error; err != nil {
		return fmt.Errorf("load table: %w", err)
	}
	lines := 0
	for _, it := range o.Items {
		lines += it.Quantity
	}
	payload, err := json.Marshal(map[string]any{
		"session_id": ss.ID, "table_id": ss.TableID, "table_code": table.Code,
		"order_id": o.ID, "order_number": o.OrderNumber, "item_count": lines,
	})
	if err != nil {
		return fmt.Errorf("marshal payload: %w", err)
	}
	sid := ss.ID
	ev := notify.Event{RestaurantID: ss.RestaurantID, BranchID: ss.BranchID, SessionID: &sid,
		Kind: notify.KindOrderCreated, EventKey: "order:" + o.ID.String(), Payload: payload}
	_, err = notify.Insert(ctx, tx, &ev)
	return err
}

// CancelItemAsGuest lets guests undo a mistake: a pending item of a QR order can be cancelled within the
// restaurant's window after it was ordered. Anything later needs staff.
func (s *Service) CancelItemAsGuest(ctx context.Context, ss *sessions.Session, itemID uuid.UUID, window time.Duration, meta audit.Meta) (*Order, error) {
	var out *Order
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		it, o, locked, err := s.itemForUpdate(ctx, tx, ss.BranchID, itemID)
		if err != nil {
			return err
		}
		if o.SessionID != ss.ID {
			return errItemNotFound()
		}
		if locked.Status != sessions.StatusActive {
			return httpx.NewError(fiber.StatusConflict, "SESSION_NOT_ACTIVE", "Ordering is closed for this table; please ask the staff")
		}
		if o.Source != SourceQR || it.Status != StatusPending || s.now().Sub(it.CreatedAt) > window {
			return httpx.NewError(fiber.StatusConflict, "CANCEL_NOT_ALLOWED", "This dish can no longer be cancelled here; please ask the staff")
		}
		upd := map[string]any{"status": StatusCancelled, "cancel_reason": "cancelled by guest"}
		if err := tx.Model(&Item{}).Where("id = ?", itemID).Updates(upd).Error; err != nil {
			return err
		}
		if out, err = s.refreshStatus(ctx, tx, it.OrderID); err != nil {
			return err
		}
		return audit.Record(ctx, tx, guestEntry(locked, "order.item.cancel", "order_item", itemID,
			map[string]any{"status": it.Status}, map[string]any{"status": StatusCancelled, "by": "guest", "order_id": it.OrderID}, meta))
	})
	if err != nil {
		return nil, wrap(err, "guest cancel item")
	}
	return out, nil
}
