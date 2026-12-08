package orders

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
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
	"moo-kratha-pos/api/internal/menu"
	"moo-kratha-pos/api/internal/packages"
	"moo-kratha-pos/api/internal/pricing"
	"moo-kratha-pos/api/internal/sessions"
)

// Service implements ordering rules. Every record is scoped to the actor's branch.
type Service struct {
	db  *gorm.DB
	loc *time.Location
	now func() time.Time
}

// NewService creates the orders service.
func NewService(db *gorm.DB, loc *time.Location) *Service {
	return &Service{db: db, loc: loc, now: func() time.Time { return time.Now().UTC() }}
}

// ItemInput is one requested line.
type ItemInput struct {
	MenuItemID uuid.UUID
	Quantity   int
	Note       string
}

// CreateInput is a new order.
type CreateInput struct {
	Note  string
	Items []ItemInput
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

func errSessionNotFound() error {
	return httpx.NewError(fiber.StatusNotFound, "SESSION_NOT_FOUND", "Session not found")
}

func errItemNotFound() error {
	return httpx.NewError(fiber.StatusNotFound, "ORDER_ITEM_NOT_FOUND", "Order item not found")
}

func entry(p *authz.Principal, action, entity string, entityID uuid.UUID, before, after any, meta audit.Meta) audit.Entry {
	return audit.Entry{
		RestaurantID: p.RestaurantID, BranchID: &p.BranchID, ActorUserID: &p.UserID,
		Action: action, EntityType: entity, EntityID: entityID.String(), Before: before, After: after, Meta: meta,
	}
}

func money(d decimal.Decimal) float64 {
	v, _ := d.Round(2).Float64()
	return v
}

func (s *Service) session(ctx context.Context, tx *gorm.DB, p *authz.Principal, sid uuid.UUID, lock bool) (*sessions.Session, error) {
	return s.sessionIn(ctx, tx, p.BranchID, sid, lock)
}

func (s *Service) sessionIn(ctx context.Context, tx *gorm.DB, branchID, sid uuid.UUID, lock bool) (*sessions.Session, error) {
	q := tx.WithContext(ctx)
	if lock {
		q = q.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	var ss sessions.Session
	err := q.Where("id = ? AND branch_id = ?", sid, branchID).Take(&ss).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, errSessionNotFound()
	}
	if err != nil {
		return nil, fmt.Errorf("load session: %w", err)
	}
	return &ss, nil
}

func (s *Service) loadItems(ctx context.Context, tx *gorm.DB, orders []Order) error {
	if len(orders) == 0 {
		return nil
	}
	ids := make([]uuid.UUID, len(orders))
	pos := map[uuid.UUID]int{}
	for i := range orders {
		ids[i] = orders[i].ID
		pos[orders[i].ID] = i
		orders[i].Items = []Item{}
	}
	var items []Item
	if err := tx.WithContext(ctx).Where("order_id IN ?", ids).Order("created_at, id").Find(&items).Error; err != nil {
		return fmt.Errorf("load order items: %w", err)
	}
	for _, it := range items {
		i := pos[it.OrderID]
		orders[i].Items = append(orders[i].Items, it)
	}
	return nil
}

// List returns a session's orders, oldest first.
func (s *Service) List(ctx context.Context, p *authz.Principal, sid uuid.UUID) ([]Order, error) {
	if _, err := s.session(ctx, s.db, p, sid, false); err != nil {
		return nil, err
	}
	orders := []Order{}
	if err := s.db.WithContext(ctx).Where("dining_session_id = ?", sid).Order("created_at, id").Find(&orders).Error; err != nil {
		return nil, fmt.Errorf("list orders: %w", err)
	}
	if err := s.loadItems(ctx, s.db, orders); err != nil {
		return nil, err
	}
	return orders, nil
}

func (s *Service) order(ctx context.Context, tx *gorm.DB, id uuid.UUID) (*Order, error) {
	orders := []Order{{}}
	if err := tx.WithContext(ctx).Where("id = ?", id).Take(&orders[0]).Error; err != nil {
		return nil, fmt.Errorf("load order: %w", err)
	}
	if err := s.loadItems(ctx, tx, orders); err != nil {
		return nil, err
	}
	return &orders[0], nil
}

// Create places an order for an active session. Included items must be part of the session's package.
// After the session has expired only users with orders.cancel (managers) may still order.
func (s *Service) Create(ctx context.Context, p *authz.Principal, sid uuid.UUID, key *uuid.UUID, in CreateInput, meta audit.Meta) (order *Order, replayed bool, err error) {
	if err := validateLines(in); err != nil {
		return nil, false, err
	}
	hash := requestHash(in)
	var out *Order
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		ss, err := s.session(ctx, tx, p, sid, true)
		if err != nil {
			return err
		}
		if key != nil {
			if out, err = s.replay(ctx, tx, ss.ID, *key, hash); err != nil || out != nil {
				replayed = out != nil
				return err
			}
		}
		if ss.Status != sessions.StatusActive {
			return httpx.NewError(fiber.StatusConflict, "SESSION_NOT_ACTIVE", "Orders can only be placed while the session is active")
		}
		now := s.now()
		if !now.Before(ss.ExpiresAt) && !p.Has("orders.cancel") {
			return httpx.NewError(fiber.StatusConflict, "SESSION_EXPIRED", "This session has run out of time; ask a manager to approve the order")
		}
		if out, err = s.place(ctx, tx, ss, in, "pos", &p.UserID, now); err != nil {
			return err
		}
		if key != nil {
			if err := remember(ctx, tx, ss.ID, *key, hash, out.ID); err != nil {
				return err
			}
		}
		return audit.Record(ctx, tx, entry(p, "order.create", "order", out.ID, nil, out, meta))
	})
	if err != nil {
		return nil, false, wrap(err, "create order")
	}
	return out, replayed, nil
}

func validateLines(in CreateInput) error {
	if len(in.Items) == 0 {
		return errValidation("an order needs at least one item")
	}
	for _, it := range in.Items {
		if it.Quantity < 1 || it.Quantity > 99 {
			return errValidation("quantity must be between 1 and 99")
		}
	}
	return nil
}

// place writes an order and its items for a locked, active session. source is "pos" or "qr"; by is the staff
// member, or nil for a guest.
func (s *Service) place(ctx context.Context, tx *gorm.DB, ss *sessions.Session, in CreateInput, source string, by *uuid.UUID, now time.Time) (*Order, error) {
	number, err := docnum.Next(tx, ss.BranchID, "order", "O", now, s.loc)
	if err != nil {
		return nil, err
	}
	o := Order{ID: id.New(), RestaurantID: ss.RestaurantID, BranchID: ss.BranchID, SessionID: ss.ID, OrderNumber: number,
		Source: source, Status: StatusPending, Note: strings.TrimSpace(in.Note), CreatedBy: by}
	if err := tx.Create(&o).Error; err != nil {
		return nil, err
	}
	for _, line := range in.Items {
		var mi menu.Item
		err := tx.WithContext(ctx).Where("id = ? AND restaurant_id = ?", line.MenuItemID, ss.RestaurantID).Take(&mi).Error
		if err != nil || !mi.IsActive {
			if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
				return nil, fmt.Errorf("load menu item: %w", err)
			}
			return nil, httpx.NewError(fiber.StatusBadRequest, "INVALID_ITEM", "Menu item does not exist or is not available")
		}
		if mi.PricingType == menu.PricingIncluded {
			var n int64
			if err := tx.Table("package_items").Where("package_id = ? AND menu_item_id = ?", ss.PackageID, mi.ID).Count(&n).Error; err != nil {
				return nil, fmt.Errorf("check package item: %w", err)
			}
			if n == 0 {
				return nil, httpx.NewError(fiber.StatusBadRequest, "ITEM_NOT_IN_PACKAGE", mi.Name+" is not part of this session's package")
			}
		}
		unit := decimal.NewFromFloat(mi.Price)
		row := Item{
			ID: id.New(), OrderID: o.ID, MenuItemID: mi.ID, Name: mi.Name, PricingType: mi.PricingType,
			UnitPrice: money(unit), Quantity: line.Quantity, LineTotal: money(unit.Round(2).Mul(decimal.NewFromInt(int64(line.Quantity)))),
			Note: strings.TrimSpace(line.Note), Status: StatusPending,
		}
		if err := tx.Create(&row).Error; err != nil {
			return nil, err
		}
	}
	return s.order(ctx, tx, o.ID)
}

// itemForUpdate loads an order item of the actor's branch and locks its order.
func (s *Service) itemForUpdate(ctx context.Context, tx *gorm.DB, branchID, itemID uuid.UUID) (*Item, *Order, *sessions.Session, error) {
	var it Item
	err := tx.WithContext(ctx).Where("id = ?", itemID).Take(&it).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil, nil, errItemNotFound()
	}
	if err != nil {
		return nil, nil, nil, fmt.Errorf("load item: %w", err)
	}
	var o Order
	err = tx.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND branch_id = ?", it.OrderID, branchID).Take(&o).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil, nil, errItemNotFound()
	}
	if err != nil {
		return nil, nil, nil, fmt.Errorf("load order: %w", err)
	}
	// Re-read the item now that the order is locked, so a concurrent change is not overwritten.
	if err := tx.WithContext(ctx).Where("id = ?", itemID).Take(&it).Error; err != nil {
		return nil, nil, nil, fmt.Errorf("reload item: %w", err)
	}
	ss, err := s.sessionIn(ctx, tx, branchID, o.SessionID, true)
	if err != nil {
		return nil, nil, nil, err
	}
	return &it, &o, ss, nil
}

// refreshStatus recomputes and stores the order status from its items and returns the order.
func (s *Service) refreshStatus(ctx context.Context, tx *gorm.DB, orderID uuid.UUID) (*Order, error) {
	o, err := s.order(ctx, tx, orderID)
	if err != nil {
		return nil, err
	}
	if next := orderStatus(o.Items); next != o.Status {
		if err := tx.Model(&Order{}).Where("id = ?", orderID).Update("status", next).Error; err != nil {
			return nil, err
		}
		o.Status = next
	}
	return o, nil
}

var nextStatuses = map[string][]string{
	StatusPending:   {StatusPreparing},
	StatusPreparing: {StatusReady, StatusServed},
	StatusReady:     {StatusServed},
}

// SetItemStatus moves an item forward: pending -> preparing -> ready -> served. Ready may be skipped.
func (s *Service) SetItemStatus(ctx context.Context, p *authz.Principal, itemID uuid.UUID, status string, meta audit.Meta) (*Order, error) {
	var out *Order
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		it, _, ss, err := s.itemForUpdate(ctx, tx, p.BranchID, itemID)
		if err != nil {
			return err
		}
		if ss.Status == sessions.StatusCancelled {
			return httpx.NewError(fiber.StatusConflict, "SESSION_NOT_OPEN", "This session was cancelled")
		}
		if !slices.Contains(nextStatuses[it.Status], status) {
			return httpx.NewError(fiber.StatusConflict, "INVALID_TRANSITION", fmt.Sprintf("Cannot change an item from %s to %s", it.Status, status))
		}
		upd := map[string]any{"status": status}
		if status == StatusPreparing {
			upd["started_at"] = gorm.Expr("NOW()")
		}
		if err := tx.Model(&Item{}).Where("id = ?", itemID).Updates(upd).Error; err != nil {
			return err
		}
		if out, err = s.refreshStatus(ctx, tx, it.OrderID); err != nil {
			return err
		}
		return audit.Record(ctx, tx, entry(p, "order.item.status", "order_item", itemID,
			map[string]any{"status": it.Status}, map[string]any{"status": status, "order_id": it.OrderID}, meta))
	})
	if err != nil {
		return nil, wrap(err, "set item status")
	}
	return out, nil
}

// CancelItem cancels an item. Pending items can be cancelled by anyone who can order; items already being
// prepared or served need orders.cancel and a reason.
func (s *Service) CancelItem(ctx context.Context, p *authz.Principal, itemID uuid.UUID, reason string, meta audit.Meta) (*Order, error) {
	reason = strings.TrimSpace(reason)
	var out *Order
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		it, _, ss, err := s.itemForUpdate(ctx, tx, p.BranchID, itemID)
		if err != nil {
			return err
		}
		if ss.Status != sessions.StatusActive && ss.Status != sessions.StatusPaymentPending {
			return httpx.NewError(fiber.StatusConflict, "SESSION_NOT_OPEN", "This session is already closed")
		}
		var paid int64
		if err := tx.Table("payments").Where("dining_session_id = ? AND status = 'paid'", ss.ID).Count(&paid).Error; err != nil {
			return fmt.Errorf("count payments: %w", err)
		}
		if paid > 0 {
			return httpx.NewError(fiber.StatusConflict, "SESSION_HAS_PAYMENTS", "Void the payment before changing the order")
		}
		if it.Status == StatusCancelled {
			return httpx.NewError(fiber.StatusConflict, "ITEM_ALREADY_CANCELLED", "This item is already cancelled")
		}
		if it.Status != StatusPending {
			if !p.Has("orders.cancel") {
				return httpx.NewError(fiber.StatusForbidden, "FORBIDDEN", "Cancelling an item that is being prepared needs manager permission")
			}
			if reason == "" {
				return errValidation("a reason is required to cancel an item that is being prepared or served")
			}
		}
		upd := map[string]any{"status": StatusCancelled, "cancelled_by": p.UserID}
		if reason != "" {
			upd["cancel_reason"] = reason
		}
		if err := tx.Model(&Item{}).Where("id = ?", itemID).Updates(upd).Error; err != nil {
			return err
		}
		if out, err = s.refreshStatus(ctx, tx, it.OrderID); err != nil {
			return err
		}
		return audit.Record(ctx, tx, entry(p, "order.item.cancel", "order_item", itemID,
			map[string]any{"status": it.Status}, map[string]any{"status": StatusCancelled, "reason": reason, "order_id": it.OrderID}, meta))
	})
	if err != nil {
		return nil, wrap(err, "cancel item")
	}
	return out, nil
}

// Bill prices the session: package lines from the frozen guest counts and percentages, plus every
// extra item not cancelled, at the price it was ordered at, less any discount. Rates come from the current
// settings, except for a completed session, whose stored snapshot is returned unchanged.
func (s *Service) Bill(ctx context.Context, p *authz.Principal, sid uuid.UUID) (*Bill, error) {
	return s.BillIn(ctx, s.db, p, sid)
}

// BillIn is Bill on a given connection, so a caller holding a transaction sees its own writes.
func (s *Service) BillIn(ctx context.Context, tx *gorm.DB, p *authz.Principal, sid uuid.UUID) (*Bill, error) {
	ss, err := s.session(ctx, tx, p, sid, false)
	if err != nil {
		return nil, err
	}
	if ss.Status == sessions.StatusCompleted {
		var snap struct{ BillSnapshot []byte }
		if err := tx.WithContext(ctx).Table("dining_sessions").Select("bill_snapshot").Where("id = ?", sid).Take(&snap).Error; err != nil {
			return nil, fmt.Errorf("load bill snapshot: %w", err)
		}
		var b Bill
		if err := json.Unmarshal(snap.BillSnapshot, &b); err != nil {
			return nil, fmt.Errorf("read bill snapshot: %w", err)
		}
		return &b, nil
	}
	var guests []sessions.Guest
	if err := tx.WithContext(ctx).Where("session_id = ?", sid).Order("created_at, id").Find(&guests).Error; err != nil {
		return nil, fmt.Errorf("load guests: %w", err)
	}
	var items []Item
	err = tx.WithContext(ctx).Joins("JOIN orders o ON o.id = order_items.order_id").
		Where("o.dining_session_id = ? AND order_items.pricing_type = ? AND order_items.status <> ?", sid, menu.PricingExtra, StatusCancelled).
		Order("order_items.created_at, order_items.id").Find(&items).Error
	if err != nil {
		return nil, fmt.Errorf("load extras: %w", err)
	}
	var cfg struct {
		VATRate           float64
		ServiceChargeRate float64
		RoundingMode      string
	}
	if err := tx.WithContext(ctx).Table("restaurants").Select("vat_rate, service_charge_rate, rounding_mode").
		Where("id = ?", p.RestaurantID).Take(&cfg).Error; err != nil {
		return nil, fmt.Errorf("load settings: %w", err)
	}
	var disc []DiscountInfo
	if err := tx.WithContext(ctx).Table("session_discounts").Select("kind, value, reason").Where("session_id = ?", sid).Scan(&disc).Error; err != nil {
		return nil, fmt.Errorf("load discount: %w", err)
	}
	var paid float64
	if err := tx.WithContext(ctx).Table("payments").Select("COALESCE(SUM(amount), 0)").
		Where("dining_session_id = ? AND status = 'paid'", sid).Scan(&paid).Error; err != nil {
		return nil, fmt.Errorf("sum payments: %w", err)
	}

	pg := make([]pricing.Guests, len(guests))
	for i, g := range guests {
		pg[i] = pricing.Guests{TypeName: g.TypeName, Percent: decimal.NewFromFloat(g.PricePercent), Count: g.Count}
	}
	type key struct {
		item  uuid.UUID
		price float64
	}
	var extras []pricing.Extra
	at := map[key]int{}
	for _, it := range items {
		k := key{it.MenuItemID, it.UnitPrice}
		if i, ok := at[k]; ok {
			extras[i].Quantity += it.Quantity
			continue
		}
		at[k] = len(extras)
		extras = append(extras, pricing.Extra{Name: it.Name, UnitPrice: decimal.NewFromFloat(it.UnitPrice), Quantity: it.Quantity})
	}
	var pd *pricing.Discount
	var info *DiscountInfo
	if len(disc) == 1 {
		info = &disc[0]
		pd = &pricing.Discount{Kind: info.Kind, Value: decimal.NewFromFloat(info.Value)}
	}

	q, err := pricing.CalculateWith(pricing.Settings{
		VATRate: decimal.NewFromFloat(cfg.VATRate), ServiceChargeRate: decimal.NewFromFloat(cfg.ServiceChargeRate), RoundingMode: cfg.RoundingMode,
	}, pricing.Package{Name: ss.PackageName, Price: decimal.NewFromFloat(ss.PackagePrice)}, pg, extras, pd)
	if err != nil {
		return nil, fmt.Errorf("price session: %w", err)
	}
	res := packages.QuoteResult{
		Lines: make([]packages.QuoteLine, len(q.Lines)), Subtotal: money(q.Subtotal), Discount: money(q.Discount),
		ServiceChargeRate: cfg.ServiceChargeRate, ServiceCharge: money(q.ServiceCharge),
		RoundingMode: cfg.RoundingMode, RoundingAdjustment: money(q.RoundingAdjustment),
		Total: money(q.Total), VATRate: cfg.VATRate, VATIncluded: money(q.VATIncluded),
	}
	for i, l := range q.Lines {
		res.Lines[i] = packages.QuoteLine{Kind: l.Kind, Description: l.Description, UnitPrice: money(l.UnitPrice), Quantity: l.Quantity, Amount: money(l.Amount)}
	}
	paidD := decimal.NewFromFloat(paid).Round(2)
	return &Bill{
		SessionID: sid, QuoteResult: res, DiscountInfo: info,
		Paid: money(paidD), Remaining: money(q.Total.Sub(paidD)),
	}, nil
}
