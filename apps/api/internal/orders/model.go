// Package orders handles dishes ordered for a dining session and the running bill.
package orders

import (
	"time"

	"github.com/google/uuid"

	"moo-kratha-pos/api/internal/packages"
)

// Statuses of an order item (and of the order, derived from its items).
const (
	StatusPending   = "pending"
	StatusPreparing = "preparing"
	StatusReady     = "ready"
	StatusServed    = "served"
	StatusCancelled = "cancelled"
)

// Order is one batch of items sent for a session.
type Order struct {
	ID           uuid.UUID  `gorm:"type:uuid;primaryKey" json:"id"`
	RestaurantID uuid.UUID  `gorm:"type:uuid" json:"-"`
	BranchID     uuid.UUID  `gorm:"type:uuid" json:"-"`
	SessionID    uuid.UUID  `gorm:"column:dining_session_id;type:uuid" json:"session_id"`
	OrderNumber  string     `json:"order_number"`
	Source       string     `json:"source"`
	Status       string     `json:"status"`
	Note         string     `json:"note"`
	CreatedBy    *uuid.UUID `gorm:"type:uuid" json:"created_by"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
	Items        []Item     `gorm:"-" json:"items"`
}

// TableName maps Order to orders.
func (Order) TableName() string { return "orders" }

// Item is one line of an order. Name, type and price are frozen when the item is ordered.
type Item struct {
	ID           uuid.UUID  `gorm:"type:uuid;primaryKey" json:"id"`
	OrderID      uuid.UUID  `gorm:"type:uuid" json:"order_id"`
	MenuItemID   uuid.UUID  `gorm:"type:uuid" json:"menu_item_id"`
	Name         string     `gorm:"column:item_name" json:"name"`
	PricingType  string     `json:"pricing_type"`
	UnitPrice    float64    `json:"unit_price"`
	Quantity     int        `json:"quantity"`
	LineTotal    float64    `json:"line_total"`
	Note         string     `json:"note"`
	Status       string     `json:"status"`
	CancelReason *string    `json:"cancel_reason"`
	CancelledBy  *uuid.UUID `gorm:"type:uuid" json:"cancelled_by"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
}

// TableName maps Item to order_items.
func (Item) TableName() string { return "order_items" }

// DiscountInfo describes the discount applied to a bill.
type DiscountInfo struct {
	Kind   string  `json:"kind"`
	Value  float64 `json:"value"`
	Reason string  `json:"reason"`
}

// Bill is the running total of a session: package lines for each guest type, plus extra items ordered, less
// any discount. Paid is the sum of payments not voided; Remaining is what is still owed. Once the session is
// completed the bill is the snapshot stored at closing.
type Bill struct {
	SessionID uuid.UUID `json:"session_id"`
	packages.QuoteResult
	DiscountInfo *DiscountInfo `json:"discount_info"`
	Paid         float64       `json:"paid"`
	Remaining    float64       `json:"remaining"`
}

// orderStatus derives an order's status from its items: cancelled when all are, served when all remaining are
// served, ready when what is left is waiting to be carried out, preparing once any remaining item has started,
// otherwise pending.
func orderStatus(items []Item) string {
	live, served, ready, started := 0, 0, 0, 0
	for _, it := range items {
		switch it.Status {
		case StatusCancelled:
			continue
		case StatusServed:
			served++
			started++
		case StatusReady:
			ready++
			started++
		case StatusPreparing:
			started++
		}
		live++
	}
	switch {
	case live == 0:
		return StatusCancelled
	case served == live:
		return StatusServed
	case served+ready == live:
		return StatusReady
	case started > 0:
		return StatusPreparing
	default:
		return StatusPending
	}
}
