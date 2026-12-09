package sessions

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"moo-kratha-pos/api/internal/id"
)

// Timer job kinds.
const (
	JobWarning = "warning"
	JobExpired = "expired"
)

// ScheduleTimerJobs writes the alerts a session is due to raise: one warning per configured offset that is still
// in the future, and one for the end. generation is 1 when the session opens and grows with each extension, which
// keeps the event keys of an extended session distinct from the ones already raised.
func ScheduleTimerJobs(ctx context.Context, tx *gorm.DB, ss *Session, generation int, now time.Time) error {
	insert := func(kind string, offset *int, key string, at time.Time) error {
		err := tx.WithContext(ctx).Exec(`
			INSERT INTO session_timer_jobs (id, restaurant_id, branch_id, dining_session_id, kind, offset_minutes, generation, event_key, fire_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			id.New(), ss.RestaurantID, ss.BranchID, ss.ID, kind, offset, generation, key, at).Error
		if err != nil {
			return fmt.Errorf("schedule %s: %w", key, err)
		}
		return nil
	}
	for _, m := range ss.WarningOffsets {
		at := ss.ExpiresAt.Add(-time.Duration(m) * time.Minute)
		if !at.After(now) {
			continue // already past (a short extension): nothing to warn about
		}
		off := m
		if err := insert(JobWarning, &off, fmt.Sprintf("%s:warning_%d:g%d", ss.ID, m, generation), at); err != nil {
			return err
		}
	}
	return insert(JobExpired, nil, fmt.Sprintf("%s:expired:g%d", ss.ID, generation), ss.ExpiresAt)
}

// CancelTimerJobs cancels the alerts of a session that have not been processed yet.
func CancelTimerJobs(ctx context.Context, tx *gorm.DB, sessionID uuid.UUID) error {
	err := tx.WithContext(ctx).Exec(`
		UPDATE session_timer_jobs SET status = 'cancelled', processed_at = NOW()
		WHERE dining_session_id = ? AND status = 'pending'`, sessionID).Error
	if err != nil {
		return fmt.Errorf("cancel timer jobs: %w", err)
	}
	return nil
}
