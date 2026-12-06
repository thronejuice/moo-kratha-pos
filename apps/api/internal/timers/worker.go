// Package timers raises the alerts a dining session is due to raise: a warning before it runs out of time, and
// the end itself. The schedule lives in PostgreSQL (session_timer_jobs); there is no goroutine or sleep per table.
// A single loop polls the due rows, so it keeps working across restarts and with several instances.
package timers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"moo-kratha-pos/api/internal/notify"
	"moo-kratha-pos/api/internal/sessions"
)

const (
	batchSize = 50
	// A warning that is this late is no longer useful ("10 minutes left", said 20 minutes after the fact).
	// The end of the session is still announced however late the worker is.
	defaultStaleAfter = 5 * time.Minute
)

// Worker polls for due timer jobs and turns them into notification events.
type Worker struct {
	db         *gorm.DB
	log        *slog.Logger
	interval   time.Duration
	staleAfter time.Duration
	now        func() time.Time
	// onEvent is told about each event stored by this worker, after its transaction committed.
	onEvent func(notify.Event)
}

// New creates a worker that polls every interval.
func New(db *gorm.DB, log *slog.Logger, interval time.Duration) *Worker {
	return &Worker{db: db, log: log, interval: interval, staleAfter: defaultStaleAfter, now: func() time.Time { return time.Now().UTC() }}
}

// OnEvent registers a callback for newly stored events (the WebSocket hub, in a later part).
func (w *Worker) OnEvent(fn func(notify.Event)) { w.onEvent = fn }

// WithClock replaces the clock; for tests.
func (w *Worker) WithClock(now func() time.Time) *Worker {
	w.now = now
	return w
}

// Run polls until ctx is cancelled. The first pass runs at once, which catches up on whatever came due while the
// process was down.
func (w *Worker) Run(ctx context.Context) {
	t := time.NewTicker(w.interval)
	defer t.Stop()
	for {
		if _, err := w.Drain(ctx); err != nil && ctx.Err() == nil {
			w.log.Error("timer worker pass failed", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// Drain processes due jobs until none are left and returns how many events were raised.
func (w *Worker) Drain(ctx context.Context) (int, error) {
	total := 0
	for {
		n, handled, err := w.Tick(ctx)
		total += n
		if err != nil {
			return total, err
		}
		if handled < batchSize {
			return total, nil
		}
	}
}

type job struct {
	ID        uuid.UUID
	SessionID uuid.UUID `gorm:"column:dining_session_id"`
	Kind      string
	Offset    *int `gorm:"column:offset_minutes"`
	EventKey  string
	FireAt    time.Time
}

// Tick processes one batch of due jobs. It returns the events raised and the jobs handled (raised or skipped).
// Rows are locked with SKIP LOCKED, so two workers never take the same job.
func (w *Worker) Tick(ctx context.Context) (raised, handled int, err error) {
	var events []notify.Event
	now := w.now()
	err = w.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var jobs []job
		if err := tx.Raw(`
			SELECT id, dining_session_id, kind, offset_minutes, event_key, fire_at
			FROM session_timer_jobs
			WHERE status = 'pending' AND fire_at <= ?
			ORDER BY fire_at, id
			LIMIT ? FOR UPDATE SKIP LOCKED`, now, batchSize).Scan(&jobs).Error; err != nil {
			return fmt.Errorf("load due jobs: %w", err)
		}
		for _, j := range jobs {
			ev, skip, err := w.handle(ctx, tx, j, now)
			if err != nil {
				return err
			}
			status, note := "fired", ""
			if skip != "" {
				status, note = "skipped", skip
			}
			if err := tx.Exec(`UPDATE session_timer_jobs SET status = ?, note = NULLIF(?, ''), processed_at = ? WHERE id = ?`,
				status, note, now, j.ID).Error; err != nil {
				return fmt.Errorf("mark job: %w", err)
			}
			handled++
			if ev != nil {
				events = append(events, *ev)
			}
		}
		return nil
	})
	if err != nil {
		return 0, 0, err
	}
	if w.onEvent != nil {
		for _, ev := range events {
			w.onEvent(ev)
		}
	}
	return len(events), handled, nil
}

// handle decides what a due job means. The session is read again (PostgreSQL is the truth, not the schedule):
// a job for a session that is no longer active, or whose end moved, raises nothing.
func (w *Worker) handle(ctx context.Context, tx *gorm.DB, j job, now time.Time) (*notify.Event, string, error) {
	var ss sessions.Session
	err := tx.WithContext(ctx).Where("id = ?", j.SessionID).Take(&ss).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, "session missing", nil
	}
	if err != nil {
		return nil, "", fmt.Errorf("load session: %w", err)
	}
	if ss.Status != sessions.StatusActive {
		return nil, "session " + ss.Status, nil
	}
	want := ss.ExpiresAt
	if j.Kind == sessions.JobWarning && j.Offset != nil {
		want = ss.ExpiresAt.Add(-time.Duration(*j.Offset) * time.Minute)
	}
	if d := want.Sub(j.FireAt); d > time.Millisecond || d < -time.Millisecond {
		return nil, "superseded", nil
	}
	if j.Kind == sessions.JobWarning {
		if !now.Before(ss.ExpiresAt) {
			return nil, "already expired", nil
		}
		if now.Sub(j.FireAt) > w.staleAfter {
			return nil, "stale", nil
		}
	}

	var table struct{ Code string }
	if err := tx.WithContext(ctx).Table("tables").Select("code").Where("id = ?", ss.TableID).Take(&table).Error; err != nil {
		return nil, "", fmt.Errorf("load table: %w", err)
	}
	payload := map[string]any{
		"session_id": ss.ID, "table_id": ss.TableID, "table_code": table.Code,
		"package_name": ss.PackageName, "expires_at": ss.ExpiresAt,
	}
	kind := notify.KindSessionExpired
	if j.Kind == sessions.JobWarning {
		kind = notify.KindSessionWarning
		payload["minutes_left"] = *j.Offset
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return nil, "", fmt.Errorf("marshal payload: %w", err)
	}
	sid := ss.ID
	ev := notify.Event{RestaurantID: ss.RestaurantID, BranchID: ss.BranchID, SessionID: &sid, Kind: kind, EventKey: j.EventKey, Payload: raw}
	created, err := notify.Insert(ctx, tx, &ev)
	if err != nil {
		return nil, "", err
	}
	if !created {
		return nil, "duplicate", nil
	}
	return &ev, "", nil
}
