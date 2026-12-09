package customer

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"moo-kratha-pos/api/internal/audit"
	"moo-kratha-pos/api/internal/authz"
	"moo-kratha-pos/api/internal/calls"
	"moo-kratha-pos/api/internal/httpx"
	"moo-kratha-pos/api/internal/menu"
	"moo-kratha-pos/api/internal/orders"
	"moo-kratha-pos/api/internal/sessions"
)

var qrTokenPattern = regexp.MustCompile(`^[0-9a-f]{32}$`)

// Service implements the guest-facing rules. A guest is identified only by a token bound to one dining session.
type Service struct {
	db     *gorm.DB
	signer *Signer
	orders *orders.Service
	calls  *calls.Service
	now    func() time.Time
}

// NewService creates the customer service.
func NewService(db *gorm.DB, signer *Signer, loc *time.Location) *Service {
	return &Service{db: db, signer: signer, orders: orders.NewService(db, loc), calls: calls.NewService(db), now: func() time.Time { return time.Now().UTC() }}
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

func errQRNotFound() error {
	return httpx.NewError(fiber.StatusNotFound, "QR_NOT_FOUND", "This QR code is not valid")
}

func errEnded() error {
	return httpx.NewError(fiber.StatusUnauthorized, "SESSION_ENDED", "This table session has ended; scan the QR code again")
}

// tableRow is the part of a table the guest flow needs.
type tableRow struct {
	ID       uuid.UUID
	Code     string
	IsActive bool
}

// SessionView is what a guest may know about the session.
type SessionView struct {
	TableCode           string            `json:"table_code"`
	PackageName         string            `json:"package_name"`
	GuestTotal          int               `json:"guest_total"`
	Timer               sessions.Timer    `json:"timer"`
	MaxItemQuantity     int               `json:"max_item_quantity"`
	CancelWindowSeconds int               `json:"cancel_window_seconds"`
	Calls               []calls.GuestCall `json:"calls"`
}

// ResolveResult is returned when a QR code is scanned.
type ResolveResult struct {
	Token   string      `json:"token"`
	Session SessionView `json:"session"`
}

// Resolve turns a scanned QR token into a customer token bound to the table's current session. It fails when
// the code is unknown, the table is disabled, or no session is open and active.
func (s *Service) Resolve(ctx context.Context, qr string) (*ResolveResult, error) {
	if !qrTokenPattern.MatchString(qr) {
		return nil, errQRNotFound()
	}
	var t tableRow
	err := s.db.WithContext(ctx).Table("tables").Select("id, code, is_active").Where("qr_token = ?", qr).Take(&t).Error
	if errors.Is(err, gorm.ErrRecordNotFound) || (err == nil && !t.IsActive) {
		return nil, errQRNotFound()
	}
	if err != nil {
		return nil, fmt.Errorf("find table: %w", err)
	}
	var ss sessions.Session
	err = s.db.WithContext(ctx).Where("table_id = ? AND status IN ?", t.ID,
		[]string{sessions.StatusActive, sessions.StatusPaymentPending}).Take(&ss).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, httpx.NewError(fiber.StatusConflict, "NO_ACTIVE_SESSION", "This table is not open yet; please ask the staff")
	}
	if err != nil {
		return nil, fmt.Errorf("find session: %w", err)
	}
	if ss.Status != sessions.StatusActive {
		return nil, httpx.NewError(fiber.StatusConflict, "SESSION_NOT_ACTIVE", "This table is being billed; please ask the staff")
	}
	token, err := s.signer.Issue(ss.ID)
	if err != nil {
		return nil, err
	}
	view, err := s.view(ctx, &ss, t.Code)
	if err != nil {
		return nil, err
	}
	return &ResolveResult{Token: token, Session: *view}, nil
}

func (s *Service) view(ctx context.Context, ss *sessions.Session, code string) (*SessionView, error) {
	var total int64
	if err := s.db.WithContext(ctx).Table("session_guests").Select("COALESCE(SUM(guest_count), 0)").
		Where("session_id = ?", ss.ID).Scan(&total).Error; err != nil {
		return nil, fmt.Errorf("count guests: %w", err)
	}
	lim, err := s.limits(ctx, ss)
	if err != nil {
		return nil, err
	}
	gc, err := s.calls.ForGuest(ctx, ss.ID)
	if err != nil {
		return nil, err
	}
	return &SessionView{TableCode: code, PackageName: ss.PackageName, GuestTotal: int(total), Timer: sessions.NewTimer(ss, s.now()),
		MaxItemQuantity: lim.MaxItemQuantity, CancelWindowSeconds: int(lim.CancelWindow / time.Second), Calls: gc}, nil
}

// Authenticate verifies a customer token and returns its session if it is still open.
func (s *Service) Authenticate(ctx context.Context, raw string) (*sessions.Session, error) {
	sid, err := s.signer.Parse(raw)
	if err != nil {
		return nil, httpx.NewError(fiber.StatusUnauthorized, "UNAUTHORIZED", "Scan the QR code again")
	}
	var ss sessions.Session
	err = s.db.WithContext(ctx).Where("id = ?", sid).Take(&ss).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, errEnded()
	}
	if err != nil {
		return nil, fmt.Errorf("load session: %w", err)
	}
	if ss.Status != sessions.StatusActive && ss.Status != sessions.StatusPaymentPending {
		return nil, errEnded()
	}
	return &ss, nil
}

// Session returns the guest view of the session, including the clock.
func (s *Service) Session(ctx context.Context, ss *sessions.Session) (*SessionView, error) {
	var code string
	if err := s.db.WithContext(ctx).Table("tables").Select("code").Where("id = ?", ss.TableID).Scan(&code).Error; err != nil {
		return nil, fmt.Errorf("load table: %w", err)
	}
	return s.view(ctx, ss, code)
}

// MenuItem is a dish a guest can order.
type MenuItem struct {
	ID          uuid.UUID `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	PricingType string    `json:"pricing_type"`
	Price       float64   `json:"price"`
	ImageURL    *string   `json:"image_url"`
}

// MenuCategory groups items for display.
type MenuCategory struct {
	ID    uuid.UUID  `json:"id"`
	Name  string     `json:"name"`
	Items []MenuItem `json:"items"`
}

// Menu returns what this session can order: every active extra item, and the included items of its package.
// Categories without items are left out.
func (s *Service) Menu(ctx context.Context, ss *sessions.Session) ([]MenuCategory, error) {
	var cats []menu.Category
	if err := s.db.WithContext(ctx).Where("restaurant_id = ? AND is_active", ss.RestaurantID).
		Order("sort_order, name, id").Find(&cats).Error; err != nil {
		return nil, fmt.Errorf("list categories: %w", err)
	}
	var items []menu.Item
	err := s.db.WithContext(ctx).
		Where("restaurant_id = ? AND is_active", ss.RestaurantID).
		Where("pricing_type = ? OR id IN (?)", menu.PricingExtra,
			s.db.Table("package_items").Select("menu_item_id").Where("package_id = ?", ss.PackageID)).
		Order("sort_order, name, id").Find(&items).Error
	if err != nil {
		return nil, fmt.Errorf("list menu items: %w", err)
	}
	byCat := map[uuid.UUID][]MenuItem{}
	for i := range items {
		it := items[i]
		it.ImageURL = nil
		if it.ImageFile != nil {
			u := menu.MediaPrefix + *it.ImageFile
			it.ImageURL = &u
		}
		price := it.Price
		if it.PricingType == menu.PricingIncluded {
			price = 0
		}
		byCat[it.CategoryID] = append(byCat[it.CategoryID], MenuItem{
			ID: it.ID, Name: it.Name, Description: it.Description, PricingType: it.PricingType, Price: price, ImageURL: it.ImageURL,
		})
	}
	out := []MenuCategory{}
	for _, c := range cats {
		if list := byCat[c.ID]; len(list) > 0 {
			out = append(out, MenuCategory{ID: c.ID, Name: c.Name, Items: list})
		}
	}
	return out, nil
}

// OrderItemView is one line of an order as a guest sees it.
type OrderItemView struct {
	ID          uuid.UUID `json:"id"`
	Name        string    `json:"name"`
	PricingType string    `json:"pricing_type"`
	UnitPrice   float64   `json:"unit_price"`
	Quantity    int       `json:"quantity"`
	LineTotal   float64   `json:"line_total"`
	Note        string    `json:"note"`
	Status      string    `json:"status"`
}

// OrderView is one order of the table, whoever placed it.
type OrderView struct {
	OrderNumber string          `json:"order_number"`
	Source      string          `json:"source"`
	Status      string          `json:"status"`
	Note        string          `json:"note"`
	CreatedAt   time.Time       `json:"created_at"`
	Items       []OrderItemView `json:"items"`
}

func toView(o *orders.Order) OrderView {
	v := OrderView{OrderNumber: o.OrderNumber, Source: o.Source, Status: o.Status, Note: o.Note,
		CreatedAt: o.CreatedAt, Items: make([]OrderItemView, 0, len(o.Items))}
	for _, it := range o.Items {
		v.Items = append(v.Items, OrderItemView{ID: it.ID, Name: it.Name, PricingType: it.PricingType,
			UnitPrice: it.UnitPrice, Quantity: it.Quantity, LineTotal: it.LineTotal, Note: it.Note, Status: it.Status})
	}
	return v
}

// Orders returns every order of the session, oldest first. Staff names and cancel reasons are not exposed.
func (s *Service) Orders(ctx context.Context, ss *sessions.Session) ([]OrderView, error) {
	list, err := s.orders.List(ctx, &authz.Principal{BranchID: ss.BranchID}, ss.ID)
	if err != nil {
		return nil, err
	}
	out := make([]OrderView, 0, len(list))
	for i := range list {
		out = append(out, toView(&list[i]))
	}
	return out, nil
}

func (s *Service) limits(ctx context.Context, ss *sessions.Session) (orders.GuestLimits, error) {
	var r struct {
		QRMaxItemQuantity     int
		QRMaxPendingItems     int
		QRCancelWindowSeconds int
	}
	err := s.db.WithContext(ctx).Table("restaurants").
		Select("qr_max_item_quantity, qr_max_pending_items, qr_cancel_window_seconds").Where("id = ?", ss.RestaurantID).Take(&r).Error
	if err != nil {
		return orders.GuestLimits{}, fmt.Errorf("load order limits: %w", err)
	}
	return orders.GuestLimits{MaxItemQuantity: r.QRMaxItemQuantity, MaxPendingItems: r.QRMaxPendingItems,
		CancelWindow: time.Duration(r.QRCancelWindowSeconds) * time.Second}, nil
}

// LineInput is one requested dish.
type LineInput struct {
	MenuItemID uuid.UUID
	Quantity   int
	Note       string
}

// SubmitOrder places the guests' basket. Repeating the same key returns the first order.
func (s *Service) SubmitOrder(ctx context.Context, ss *sessions.Session, key uuid.UUID, note string, lines []LineInput, meta audit.Meta) (view *OrderView, replayed bool, err error) {
	lim, err := s.limits(ctx, ss)
	if err != nil {
		return nil, false, err
	}
	in := orders.CreateInput{Note: note, Items: make([]orders.ItemInput, len(lines))}
	for i, l := range lines {
		in.Items[i] = orders.ItemInput(l)
	}
	o, replayed, err := s.orders.CreateAsGuest(ctx, ss, key, in, lim, meta)
	if err != nil {
		return nil, false, err
	}
	v := toView(o)
	return &v, replayed, nil
}

// CancelItem lets a guest undo a pending dish shortly after ordering it.
func (s *Service) CancelItem(ctx context.Context, ss *sessions.Session, itemID uuid.UUID, meta audit.Meta) (*OrderView, error) {
	lim, err := s.limits(ctx, ss)
	if err != nil {
		return nil, err
	}
	o, err := s.orders.CancelItemAsGuest(ctx, ss, itemID, lim.CancelWindow, meta)
	if err != nil {
		return nil, err
	}
	v := toView(o)
	return &v, nil
}

// QRCode is a table's QR payload for staff to print.
type QRCode struct {
	TableID uuid.UUID `json:"table_id"`
	Code    string    `json:"code"`
	Token   string    `json:"token"`
	Path    string    `json:"path"`
}

// CustomerPath is the web route a QR code points at.
const CustomerPath = "/t/"

func (s *Service) tableForQR(ctx context.Context, tx *gorm.DB, p *authz.Principal, tableID uuid.UUID) (*tableRow, *string, error) {
	var row struct {
		ID      uuid.UUID
		Code    string
		QRToken *string
	}
	err := tx.WithContext(ctx).Table("tables").Select("id, code, qr_token").Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id = ? AND branch_id = ?", tableID, p.BranchID).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil, httpx.NewError(fiber.StatusNotFound, "TABLE_NOT_FOUND", "Table not found")
	}
	if err != nil {
		return nil, nil, fmt.Errorf("load table: %w", err)
	}
	return &tableRow{ID: row.ID, Code: row.Code}, row.QRToken, nil
}

// QR returns the table's QR token, creating it on first use.
func (s *Service) QR(ctx context.Context, p *authz.Principal, tableID uuid.UUID, meta audit.Meta) (*QRCode, error) {
	return s.qr(ctx, p, tableID, false, meta)
}

// RotateQR replaces the table's QR token. Printed codes with the old token stop working at once.
func (s *Service) RotateQR(ctx context.Context, p *authz.Principal, tableID uuid.UUID, meta audit.Meta) (*QRCode, error) {
	return s.qr(ctx, p, tableID, true, meta)
}

func (s *Service) qr(ctx context.Context, p *authz.Principal, tableID uuid.UUID, rotate bool, meta audit.Meta) (*QRCode, error) {
	var out *QRCode
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		t, cur, err := s.tableForQR(ctx, tx, p, tableID)
		if err != nil {
			return err
		}
		token := ""
		if cur != nil {
			token = *cur
		}
		if token == "" || rotate {
			if token, err = NewQRToken(); err != nil {
				return err
			}
			if err := tx.Table("tables").Where("id = ?", t.ID).Update("qr_token", token).Error; err != nil {
				return err
			}
			action := "table.qr.create"
			if rotate {
				action = "table.qr.rotate"
			}
			e := audit.Entry{RestaurantID: p.RestaurantID, BranchID: &p.BranchID, ActorUserID: &p.UserID,
				Action: action, EntityType: "table", EntityID: t.ID.String(), Meta: meta}
			if err := audit.Record(ctx, tx, e); err != nil {
				return err
			}
		}
		out = &QRCode{TableID: t.ID, Code: t.Code, Token: token, Path: CustomerPath + token}
		return nil
	})
	if err != nil {
		return nil, wrap(err, "table qr")
	}
	return out, nil
}
