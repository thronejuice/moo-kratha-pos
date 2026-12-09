package realtime

import (
	"context"
	"fmt"
	"time"

	"gorm.io/gorm"

	"moo-kratha-pos/api/internal/notify"
)

// BacklogWindow is how far back a reconnecting client may ask for notifications it missed.
const BacklogWindow = 10 * time.Minute

const backlogLimit = 100

// AudienceFor says who a stored notification is for. Time warnings go to the floor staff and to the guests of
// that table; "guests ordered" is for staff only.
func AudienceFor(e notify.Event) Audience {
	a := Audience{BranchID: e.BranchID, SessionID: e.SessionID}
	switch e.Kind {
	case notify.KindSessionWarning, notify.KindSessionExpired:
		a.Perm, a.Guests = "sessions.read", true
	case notify.KindOrderCreated:
		a.Perm = "orders.read"
	default:
		a.Perm = "sessions.read"
	}
	return a
}

// MessageFor turns a stored notification into what clients receive.
func MessageFor(e notify.Event) Message {
	created := e.CreatedAt
	return Message{Type: TypeNotification, ID: e.ID, Kind: e.Kind, SessionID: e.SessionID, Payload: e.Payload, CreatedAt: &created}
}

// Notify pushes a stored notification to everyone entitled to it who is connected.
func (h *Hub) Notify(e notify.Event) { h.Publish(AudienceFor(e), MessageFor(e)) }

// Backlog returns the notifications id may see that were stored after the given id, within BacklogWindow, oldest
// first. after = 0 means "nothing seen yet": it still returns the recent ones.
func Backlog(ctx context.Context, db *gorm.DB, id *Identity, after int64, now time.Time) ([]notify.Event, error) {
	var rows []notify.Event
	q := db.WithContext(ctx).Where("branch_id = ? AND id > ? AND created_at >= ?", id.BranchID, after, now.Add(-BacklogWindow))
	if !id.Staff {
		q = q.Where("dining_session_id = ?", id.SessionID)
	}
	if err := q.Order("id ASC").Limit(backlogLimit * 3).Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("load notification backlog: %w", err)
	}
	out := rows[:0]
	for _, e := range rows {
		if AudienceFor(e).Matches(id) {
			out = append(out, e)
		}
	}
	if len(out) > backlogLimit {
		out = out[len(out)-backlogLimit:]
	}
	return out, nil
}

// LatestOrderEvent returns the newest "guests ordered" notification of a session, if any.
func LatestOrderEvent(ctx context.Context, db *gorm.DB, sessionID any) (*notify.Event, error) {
	var e notify.Event
	res := db.WithContext(ctx).Where("dining_session_id = ? AND kind = ?", sessionID, notify.KindOrderCreated).
		Order("id DESC").Limit(1).Find(&e)
	if res.Error != nil {
		return nil, fmt.Errorf("load order event: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		return nil, nil
	}
	return &e, nil
}
