// Package notify stores notification events: warnings that a table is running out of time, that it has, and
// that guests ordered by QR. Each event has a unique key, so raising the same one twice (a worker restart, two
// instances) stores it once.
package notify

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Event kinds.
const (
	KindSessionWarning = "session.warning"
	KindSessionExpired = "session.expired"
	KindOrderCreated   = "order.created"
	KindStaffCall      = "staff.call"
)

// Event is a stored notification.
type Event struct {
	ID           int64           `gorm:"primaryKey" json:"id"`
	RestaurantID uuid.UUID       `gorm:"type:uuid" json:"-"`
	BranchID     uuid.UUID       `gorm:"type:uuid" json:"-"`
	SessionID    *uuid.UUID      `gorm:"column:dining_session_id;type:uuid" json:"session_id"`
	Kind         string          `json:"kind"`
	EventKey     string          `json:"event_key"`
	Payload      json.RawMessage `gorm:"type:jsonb" json:"payload"`
	CreatedAt    time.Time       `json:"created_at"`
}

// TableName maps Event to notification_events.
func (Event) TableName() string { return "notification_events" }

// Insert stores the event inside tx. created is false when an event with the same key already exists, in which
// case nothing changes and e is left as given.
func Insert(ctx context.Context, tx *gorm.DB, e *Event) (created bool, err error) {
	payload := e.Payload
	if len(payload) == 0 {
		payload = json.RawMessage(`{}`)
	}
	var row struct {
		ID        int64
		CreatedAt time.Time
	}
	res := tx.WithContext(ctx).Raw(`
		INSERT INTO notification_events (restaurant_id, branch_id, dining_session_id, kind, event_key, payload)
		VALUES (?, ?, ?, ?, ?, ?::jsonb)
		ON CONFLICT (event_key) DO NOTHING
		RETURNING id, created_at`,
		e.RestaurantID, e.BranchID, e.SessionID, e.Kind, e.EventKey, string(payload)).Scan(&row)
	if res.Error != nil {
		return false, fmt.Errorf("insert notification event: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		return false, nil
	}
	e.ID, e.CreatedAt, e.Payload = row.ID, row.CreatedAt, payload
	return true, nil
}
