// Package payments takes payments, applies discounts, closes a session and produces the receipt.
package payments

import (
	"time"

	"github.com/google/uuid"

	"moo-kratha-pos/api/internal/orders"
	"moo-kratha-pos/api/internal/sessions"
)

// Payment methods and statuses.
const (
	MethodCash     = "cash"
	MethodTransfer = "transfer"

	StatusPaid   = "paid"
	StatusVoided = "voided"
)

// Payment is money received for a session. Payments are never deleted; a wrong one is voided.
type Payment struct {
	ID           uuid.UUID  `gorm:"type:uuid;primaryKey" json:"id"`
	RestaurantID uuid.UUID  `gorm:"type:uuid" json:"-"`
	BranchID     uuid.UUID  `gorm:"type:uuid" json:"-"`
	SessionID    uuid.UUID  `gorm:"column:dining_session_id;type:uuid" json:"session_id"`
	Method       string     `json:"method"`
	Amount       float64    `json:"amount"`
	Received     *float64   `json:"received"`
	ChangeAmount float64    `json:"change_amount"`
	Reference    string     `json:"reference"`
	Status       string     `json:"status"`
	VoidReason   *string    `json:"void_reason"`
	VoidedBy     *uuid.UUID `gorm:"type:uuid" json:"voided_by"`
	VoidedAt     *time.Time `json:"voided_at"`
	CreatedBy    *uuid.UUID `gorm:"type:uuid" json:"created_by"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
}

// TableName maps Payment to payments.
func (Payment) TableName() string { return "payments" }

// CloseResult is returned when a session is closed.
type CloseResult struct {
	SessionID     uuid.UUID `json:"session_id"`
	ReceiptNumber string    `json:"receipt_number"`
	ClosedAt      time.Time `json:"closed_at"`
}

// Receipt is everything printed on the receipt. It is built from the bill stored at closing.
type Receipt struct {
	ReceiptNumber  string           `json:"receipt_number"`
	SessionNumber  string           `json:"session_number"`
	RestaurantName string           `json:"restaurant_name"`
	BranchName     string           `json:"branch_name"`
	BranchAddress  string           `json:"branch_address"`
	BranchPhone    string           `json:"branch_phone"`
	TableCode      string           `json:"table_code"`
	StartedAt      time.Time        `json:"started_at"`
	ClosedAt       time.Time        `json:"closed_at"`
	ClosedBy       string           `json:"closed_by"`
	Guests         []sessions.Guest `json:"guests"`
	Bill           orders.Bill      `json:"bill"`
	Payments       []Payment        `json:"payments"`
}
