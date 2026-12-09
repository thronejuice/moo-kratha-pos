// Package sessions runs dining sessions: opening a table, the timer, extending, moving and cancelling.
package sessions

import (
	"time"

	"github.com/google/uuid"

	"moo-kratha-pos/api/internal/packages"
)

// Session statuses stored in the database. "expired" and "warning" are not stored: they are derived from
// the clock (see Phase), so nothing has to run for a session to run out of time.
const (
	StatusActive         = "active"
	StatusPaymentPending = "payment_pending"
	StatusCompleted      = "completed"
	StatusCancelled      = "cancelled"
)

// Session is one party at one table.
type Session struct {
	ID             uuid.UUID        `gorm:"type:uuid;primaryKey" json:"id"`
	RestaurantID   uuid.UUID        `gorm:"type:uuid" json:"-"`
	BranchID       uuid.UUID        `gorm:"type:uuid" json:"-"`
	TableID        uuid.UUID        `gorm:"type:uuid" json:"table_id"`
	SessionNumber  string           `json:"session_number"`
	PackageID      uuid.UUID        `gorm:"type:uuid" json:"package_id"`
	PackageName    string           `json:"package_name"`
	PackagePrice   float64          `json:"package_price"`
	StartedAt      time.Time        `json:"started_at"`
	DurationMin    int              `gorm:"column:duration_minutes" json:"duration_minutes"`
	WarningOffsets packages.IntList `gorm:"column:warning_offsets_minutes;type:jsonb" json:"warning_offsets_minutes"`
	ExpiresAt      time.Time        `json:"expires_at"`
	ClosedAt       *time.Time       `json:"closed_at"`
	Status         string           `json:"status"`
	CancelReason   *string          `json:"cancel_reason"`
	ReceiptNumber  *string          `json:"receipt_number"`
	OpenedBy       *uuid.UUID       `gorm:"type:uuid" json:"opened_by"`
	ClosedBy       *uuid.UUID       `gorm:"type:uuid" json:"closed_by"`
	CreatedAt      time.Time        `json:"created_at"`
	UpdatedAt      time.Time        `json:"updated_at"`

	Guests     []Guest     `gorm:"-" json:"guests"`
	Extensions []Extension `gorm:"-" json:"extensions"`
	Moves      []Move      `gorm:"-" json:"moves"`
}

// TableName maps Session to dining_sessions.
func (Session) TableName() string { return "dining_sessions" }

// Guest is a head count of one guest type, with the type's name and percentage frozen at the time it was added.
type Guest struct {
	ID           uuid.UUID `gorm:"type:uuid;primaryKey" json:"id"`
	SessionID    uuid.UUID `gorm:"type:uuid" json:"-"`
	GuestTypeID  uuid.UUID `gorm:"type:uuid" json:"guest_type_id"`
	TypeName     string    `json:"type_name"`
	PricePercent float64   `json:"price_percent"`
	Count        int       `gorm:"column:guest_count" json:"count"`
	CreatedAt    time.Time `json:"-"`
	UpdatedAt    time.Time `json:"-"`
}

// TableName maps Guest to session_guests.
func (Guest) TableName() string { return "session_guests" }

// Extension records one time extension.
type Extension struct {
	ID                uuid.UUID  `gorm:"type:uuid;primaryKey" json:"id"`
	SessionID         uuid.UUID  `gorm:"type:uuid" json:"-"`
	Minutes           int        `json:"minutes"`
	Reason            string     `json:"reason"`
	PreviousExpiresAt time.Time  `json:"previous_expires_at"`
	NewExpiresAt      time.Time  `json:"new_expires_at"`
	CreatedBy         *uuid.UUID `gorm:"type:uuid" json:"created_by"`
	CreatedAt         time.Time  `json:"created_at"`
}

// TableName maps Extension to session_extensions.
func (Extension) TableName() string { return "session_extensions" }

// Move records a change of table.
type Move struct {
	ID          uuid.UUID  `gorm:"type:uuid;primaryKey" json:"id"`
	SessionID   uuid.UUID  `gorm:"type:uuid" json:"-"`
	FromTableID uuid.UUID  `gorm:"type:uuid" json:"from_table_id"`
	ToTableID   uuid.UUID  `gorm:"type:uuid" json:"to_table_id"`
	MovedBy     *uuid.UUID `gorm:"type:uuid" json:"moved_by"`
	CreatedAt   time.Time  `json:"created_at"`
}

// TableName maps Move to session_table_moves.
func (Move) TableName() string { return "session_table_moves" }

// Display statuses shown on the table dashboard and timer.
const (
	PhaseAvailable      = "available"
	PhaseOccupied       = "occupied"
	PhaseWarning        = "warning"
	PhaseExpired        = "expired"
	PhasePaymentPending = "payment_pending"
	PhaseCleaning       = "cleaning"
	PhaseDisabled       = "disabled"
)

// Phase derives the display status of an open session from the clock. A closed session returns its stored status.
func Phase(s *Session, now time.Time) string {
	switch s.Status {
	case StatusPaymentPending:
		return PhasePaymentPending
	case StatusActive:
		remaining := s.ExpiresAt.Sub(now)
		if remaining <= 0 {
			return PhaseExpired
		}
		warnAt := 0
		for _, m := range s.WarningOffsets {
			warnAt = max(warnAt, m)
		}
		if remaining <= time.Duration(warnAt)*time.Minute {
			return PhaseWarning
		}
		return PhaseOccupied
	default:
		return s.Status
	}
}

// Timer is the server's view of the clock for one session. Browsers count down from ExpiresAt but never decide expiry.
type Timer struct {
	SessionID        uuid.UUID  `json:"session_id"`
	Status           string     `json:"status"`
	ServerTime       time.Time  `json:"server_time"`
	StartedAt        time.Time  `json:"started_at"`
	ExpiresAt        time.Time  `json:"expires_at"`
	DurationMinutes  int        `json:"duration_minutes"`
	RemainingSeconds int64      `json:"remaining_seconds"`
	OverdueSeconds   int64      `json:"overdue_seconds"`
	WarningOffsets   []int      `json:"warning_offsets_minutes"`
	NextWarningAt    *time.Time `json:"next_warning_at"`
}

// NewTimer computes the timer state at now.
func NewTimer(s *Session, now time.Time) Timer {
	t := Timer{
		SessionID: s.ID, Status: Phase(s, now), ServerTime: now, StartedAt: s.StartedAt, ExpiresAt: s.ExpiresAt,
		DurationMinutes: s.DurationMin, WarningOffsets: append([]int{}, s.WarningOffsets...),
	}
	if left := s.ExpiresAt.Sub(now); left > 0 {
		t.RemainingSeconds = int64(left / time.Second)
	} else {
		t.OverdueSeconds = int64(-left / time.Second)
	}
	if s.Status == StatusActive {
		for _, m := range s.WarningOffsets {
			at := s.ExpiresAt.Add(-time.Duration(m) * time.Minute)
			if at.After(now) && (t.NextWarningAt == nil || at.Before(*t.NextWarningAt)) {
				a := at
				t.NextWarningAt = &a
			}
		}
	}
	return t
}

// SessionBrief is the session summary shown on a table card.
type SessionBrief struct {
	ID               uuid.UUID `json:"id"`
	SessionNumber    string    `json:"session_number"`
	PackageName      string    `json:"package_name"`
	GuestTotal       int       `json:"guest_total"`
	StartedAt        time.Time `json:"started_at"`
	ExpiresAt        time.Time `json:"expires_at"`
	RemainingSeconds int64     `json:"remaining_seconds"`
}

// TableCard is one table on the dashboard.
type TableCard struct {
	ID            uuid.UUID     `json:"id"`
	Code          string        `json:"code"`
	Seats         int           `json:"seats"`
	ZoneID        *uuid.UUID    `json:"zone_id"`
	Status        string        `json:"status"`
	CleaningSince *time.Time    `json:"cleaning_since"`
	Session       *SessionBrief `json:"session"`
}

// ZoneBrief is a zone for filtering the dashboard.
type ZoneBrief struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

// Dashboard is the table board for the actor's branch.
type Dashboard struct {
	ServerTime time.Time   `json:"server_time"`
	Zones      []ZoneBrief `json:"zones"`
	Tables     []TableCard `json:"tables"`
}
