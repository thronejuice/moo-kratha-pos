package orders

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"moo-kratha-pos/api/internal/authz"
)

const (
	// How long a dish cancelled after the kitchen started it stays on the screen, so the cook notices.
	cancelledStaysFor = "2 minutes"
	servedShown       = 30
)

// KitchenItem is a dish on the kitchen screen. No prices: the kitchen does not need them.
type KitchenItem struct {
	ID       uuid.UUID `json:"id"`
	Name     string    `json:"name"`
	Quantity int       `json:"quantity"`
	Note     string    `json:"note"`
	Status   string    `json:"status"`
	Station  string    `json:"station"`
}

// KitchenOrder is one card on the kitchen screen.
type KitchenOrder struct {
	ID          uuid.UUID     `json:"id"`
	SessionID   uuid.UUID     `json:"session_id"`
	OrderNumber string        `json:"order_number"`
	TableCode   string        `json:"table_code"`
	Source      string        `json:"source"`
	Status      string        `json:"status"`
	Note        string        `json:"note"`
	CreatedAt   time.Time     `json:"created_at"`
	Items       []KitchenItem `json:"items"`
}

// KitchenBoard is everything the kitchen screen shows.
type KitchenBoard struct {
	ServerTime time.Time      `json:"server_time"`
	Orders     []KitchenOrder `json:"orders"` // still to be dealt with, oldest first
	Served     []KitchenOrder `json:"served"` // finished today, newest first
}

type kitchenRow struct {
	OrderID     uuid.UUID
	SessionID   uuid.UUID
	OrderNumber string
	TableCode   string
	Source      string
	OrderStatus string
	OrderNote   string
	CreatedAt   time.Time
	ItemID      uuid.UUID
	Name        string
	Quantity    int
	Note        string
	Status      string
	Station     string
}

// kitchenSelect lists items of the chosen orders. Items cancelled before anyone started them are left out, and so
// are those cancelled a while ago.
const kitchenSelect = `
	SELECT o.id AS order_id, o.dining_session_id AS session_id, o.order_number, t.code AS table_code, o.source,
		o.status AS order_status, o.note AS order_note, o.created_at,
		i.id AS item_id, i.item_name AS name, i.quantity, i.note, i.status, c.station
	FROM orders o
	JOIN dining_sessions s ON s.id = o.dining_session_id
	JOIN tables t ON t.id = s.table_id
	JOIN order_items i ON i.order_id = o.id
		AND (i.status <> 'cancelled' OR (i.started_at IS NOT NULL AND i.updated_at > NOW() - INTERVAL '` + cancelledStaysFor + `'))
	JOIN menu_items m ON m.id = i.menu_item_id
	JOIN menu_categories c ON c.id = m.category_id
	WHERE o.id IN (?)`

// Kitchen returns the branch's open orders and what was served since midnight.
func (s *Service) Kitchen(ctx context.Context, p *authz.Principal) (*KitchenBoard, error) {
	now := time.Now()
	db := s.db.WithContext(ctx)
	open := db.Raw(`
		SELECT o.id FROM orders o JOIN dining_sessions s ON s.id = o.dining_session_id
		WHERE o.branch_id = ? AND s.status IN ('active', 'payment_pending') AND EXISTS (
			SELECT 1 FROM order_items i WHERE i.order_id = o.id AND (i.status IN ('pending', 'preparing', 'ready')
				OR (i.status = 'cancelled' AND i.started_at IS NOT NULL AND i.updated_at > NOW() - INTERVAL '`+cancelledStaysFor+`')))`,
		p.BranchID)
	y, m, d := now.In(s.loc).Date()
	served := db.Raw(`SELECT id FROM orders WHERE branch_id = ? AND status = 'served' AND updated_at >= ?
		ORDER BY updated_at DESC LIMIT ?`, p.BranchID, time.Date(y, m, d, 0, 0, 0, 0, s.loc), servedShown)

	out := &KitchenBoard{ServerTime: now.UTC()}
	for _, part := range []struct {
		ids   any
		order string
		into  *[]KitchenOrder
	}{
		{open, "o.created_at, o.id, i.created_at, i.id", &out.Orders},
		{served, "o.updated_at DESC, o.id, i.created_at, i.id", &out.Served},
	} {
		var rows []kitchenRow
		if err := db.Raw(kitchenSelect+" ORDER BY "+part.order, part.ids).Scan(&rows).Error; err != nil {
			return nil, fmt.Errorf("load kitchen board: %w", err)
		}
		*part.into = groupKitchen(rows)
	}
	return out, nil
}

// groupKitchen turns rows already sorted by order into cards.
func groupKitchen(rows []kitchenRow) []KitchenOrder {
	out := []KitchenOrder{}
	for _, r := range rows {
		if len(out) == 0 || out[len(out)-1].ID != r.OrderID {
			out = append(out, KitchenOrder{ID: r.OrderID, SessionID: r.SessionID, OrderNumber: r.OrderNumber,
				TableCode: r.TableCode, Source: r.Source, Status: r.OrderStatus, Note: r.OrderNote, CreatedAt: r.CreatedAt})
		}
		last := &out[len(out)-1]
		last.Items = append(last.Items, KitchenItem{ID: r.ItemID, Name: r.Name, Quantity: r.Quantity, Note: r.Note,
			Status: r.Status, Station: r.Station})
	}
	return out
}
