//go:build integration

package integration

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"moo-kratha-pos/api/internal/notify"
	"moo-kratha-pos/api/internal/timers"
)

type jobRow struct {
	Kind          string
	OffsetMinutes *int
	Generation    int
	EventKey      string
	FireAt        time.Time
	Status        string
	Note          *string
}

type eventRow struct {
	ID       int64
	Kind     string
	EventKey string
	Payload  json.RawMessage
}

func (o orderFixture) jobs(t *testing.T) []jobRow {
	t.Helper()
	var rows []jobRow
	must(t, o.f.db.Raw(`SELECT kind, offset_minutes, generation, event_key, fire_at, status, note FROM session_timer_jobs
		WHERE dining_session_id = ? ORDER BY generation, fire_at`, o.sess.ID).Scan(&rows).Error)
	return rows
}

func (o orderFixture) events(t *testing.T) []eventRow {
	t.Helper()
	var rows []eventRow
	must(t, o.f.db.Raw(`SELECT id, kind, event_key, payload FROM notification_events WHERE dining_session_id = ? ORDER BY id`, o.sess.ID).Scan(&rows).Error)
	return rows
}

func countStatus(rows []jobRow, status string) int {
	n := 0
	for _, r := range rows {
		if r.Status == status {
			n++
		}
	}
	return n
}

// worker returns a timer worker whose clock the test controls.
func (o orderFixture) worker(at *time.Time) *timers.Worker {
	return timers.New(o.f.db, slog.New(slog.NewTextHandler(io.Discard, nil)), time.Second).WithClock(func() time.Time { return *at })
}

func TestOpeningASessionSchedulesItsAlerts(t *testing.T) {
	o := newOrderFixture(t)
	jobs := o.jobs(t)
	if len(jobs) != 4 || countStatus(jobs, "pending") != 4 {
		t.Fatalf("want 4 pending jobs (30, 10, 5 and the end), got %+v", jobs)
	}
	want := map[string]time.Duration{
		fmt.Sprintf("%s:warning_30:g1", o.sess.ID): 60 * time.Minute,
		fmt.Sprintf("%s:warning_10:g1", o.sess.ID): 80 * time.Minute,
		fmt.Sprintf("%s:warning_5:g1", o.sess.ID):  85 * time.Minute,
		fmt.Sprintf("%s:expired:g1", o.sess.ID):    90 * time.Minute,
	}
	for _, j := range jobs {
		d, ok := want[j.EventKey]
		if !ok {
			t.Errorf("unexpected job %q", j.EventKey)
			continue
		}
		if got := j.FireAt.Sub(o.sess.StartedAt); got < d-time.Second || got > d+time.Second {
			t.Errorf("%s fires %v after the start, want %v", j.EventKey, got, d)
		}
	}
}

func TestWorkerRaisesEachAlertOnceAtItsTime(t *testing.T) {
	o := newOrderFixture(t)
	start := o.sess.StartedAt
	now := start.Add(59 * time.Minute)
	w := o.worker(&now)
	ctx := context.Background()

	if n, err := w.Drain(ctx); err != nil || n != 0 {
		t.Fatalf("nothing is due yet: %d %v", n, err)
	}
	now = start.Add(60*time.Minute + 2*time.Second)
	if n, err := w.Drain(ctx); err != nil || n != 1 {
		t.Fatalf("the 30 minute warning is due: %d %v", n, err)
	}
	if n, _ := w.Drain(ctx); n != 0 {
		t.Fatalf("a second pass must raise nothing, got %d", n)
	}
	ev := o.events(t)
	if len(ev) != 1 || ev[0].Kind != "session.warning" {
		t.Fatalf("events: %+v", ev)
	}
	var p struct {
		TableCode   string `json:"table_code"`
		MinutesLeft int    `json:"minutes_left"`
		SessionID   string `json:"session_id"`
	}
	must(t, json.Unmarshal(ev[0].Payload, &p))
	if p.TableCode != "T1" || p.MinutesLeft != 30 || p.SessionID != o.sess.ID {
		t.Errorf("payload: %+v", p)
	}

	// 10 and 5 minutes left, then the end; the 5 minute warning is skipped if the worker only wakes after the end
	now = start.Add(80*time.Minute + time.Second)
	if n, _ := w.Drain(ctx); n != 1 {
		t.Errorf("10 minute warning: %d", n)
	}
	now = start.Add(91 * time.Minute)
	if n, _ := w.Drain(ctx); n != 1 {
		t.Errorf("the end: %d", n)
	}
	last := o.events(t)
	if len(last) != 3 || last[2].Kind != "session.expired" || last[2].ID <= last[1].ID {
		t.Errorf("events in order: %+v", last)
	}
	jobs := o.jobs(t)
	if countStatus(jobs, "pending") != 0 || countStatus(jobs, "fired") != 3 || countStatus(jobs, "skipped") != 1 {
		t.Errorf("jobs: %+v", jobs)
	}
}

func TestLateWorkerSkipsStaleWarningsButStillAnnouncesTheEnd(t *testing.T) {
	o := newOrderFixture(t)
	now := o.sess.StartedAt.Add(2 * time.Hour) // the worker was down all evening
	n, err := o.worker(&now).Drain(context.Background())
	if err != nil || n != 1 {
		t.Fatalf("want only the end announced, got %d %v", n, err)
	}
	if ev := o.events(t); len(ev) != 1 || ev[0].Kind != "session.expired" {
		t.Errorf("events: %+v", ev)
	}
	if jobs := o.jobs(t); countStatus(jobs, "skipped") != 3 {
		t.Errorf("warnings after the end are skipped: %+v", jobs)
	}

	// a warning that is merely late by more than 5 minutes is stale too
	o2 := newOrderFixture(t)
	now = o2.sess.StartedAt.Add(70 * time.Minute) // 30 minute warning was due 10 minutes ago
	if n, _ := o2.worker(&now).Drain(context.Background()); n != 0 {
		t.Errorf("a stale warning must not be raised, got %d", n)
	}
	jobs := o2.jobs(t)
	if jobs[0].Status != "skipped" || jobs[0].Note == nil || *jobs[0].Note != "stale" {
		t.Errorf("stale job: %+v", jobs[0])
	}
}

func TestWorkersNeverRaiseTheSameAlertTwice(t *testing.T) {
	o := newOrderFixture(t)
	now := o.sess.StartedAt.Add(90*time.Minute + time.Second)
	var wg sync.WaitGroup
	raised := make(chan int, 6)
	for range 6 { // six instances at once
		wg.Add(1)
		go func() {
			defer wg.Done()
			n, err := o.worker(&now).Drain(context.Background())
			if err != nil {
				t.Error(err)
			}
			raised <- n
		}()
	}
	wg.Wait()
	close(raised)
	total := 0
	for n := range raised {
		total += n
	}
	if total != 1 || len(o.events(t)) != 1 {
		t.Errorf("one end event expected, got %d raised and %d stored", total, len(o.events(t)))
	}

	// an event that already exists under the same key makes the job a duplicate, not a second row
	o2 := newOrderFixture(t)
	key := fmt.Sprintf("%s:expired:g1", o2.sess.ID)
	must(t, o2.f.db.Exec(`INSERT INTO notification_events (restaurant_id, branch_id, dining_session_id, kind, event_key)
		VALUES (?, ?, ?, 'session.expired', ?)`, o2.f.restaurantID, o2.f.branchID, o2.sess.ID, key).Error)
	now = o2.sess.StartedAt.Add(91 * time.Minute)
	if n, _ := o2.worker(&now).Drain(context.Background()); n != 0 {
		t.Errorf("duplicate raised %d", n)
	}
	if len(o2.events(t)) != 1 {
		t.Error("duplicate event stored")
	}
	for _, j := range o2.jobs(t) {
		if j.EventKey == key && (j.Note == nil || *j.Note != "duplicate") {
			t.Errorf("job note: %+v", j)
		}
	}
}

func TestWorkerRaisesNothingForASessionThatIsNotActive(t *testing.T) {
	o := newOrderFixture(t)
	must(t, o.f.db.Exec(`UPDATE dining_sessions SET status = 'payment_pending' WHERE id = ?`, o.sess.ID).Error)
	now := o.sess.StartedAt.Add(91 * time.Minute)
	if n, _ := o.worker(&now).Drain(context.Background()); n != 0 {
		t.Errorf("raised %d for a session being billed", n)
	}
	if jobs := o.jobs(t); countStatus(jobs, "skipped") != 4 || countStatus(jobs, "pending") != 0 {
		t.Errorf("jobs: %+v", jobs)
	}
}

func TestExtendingReplacesTheAlerts(t *testing.T) {
	o := newOrderFixture(t)
	r := o.f.do(t, "POST", "/pos/sessions/"+o.sess.ID+"/extend", o.admin.token, map[string]any{"minutes": 30})
	if r.status != 200 {
		t.Fatalf("extend: %d %s", r.status, r.raw)
	}
	jobs := o.jobs(t)
	if countStatus(jobs, "cancelled") != 4 || countStatus(jobs, "pending") != 4 || len(jobs) != 8 {
		t.Fatalf("want 4 cancelled and 4 new pending, got %+v", jobs)
	}
	for _, j := range jobs {
		if j.Status == "pending" && j.Generation != 2 {
			t.Errorf("new jobs are generation 2: %+v", j)
		}
		if j.Status == "pending" && j.Kind == "expired" {
			if d := j.FireAt.Sub(o.sess.StartedAt); d < 119*time.Minute+50*time.Second || d > 120*time.Minute+10*time.Second {
				t.Errorf("the end moves to 120 minutes, got %v", d)
			}
		}
	}

	// The old schedule can no longer raise the end at 90 minutes. What is due at 91 minutes belongs to the new
	// generation: with the end at 120 minutes, "30 minutes left" falls at 90.
	now := o.sess.StartedAt.Add(91 * time.Minute)
	if n, _ := o.worker(&now).Drain(context.Background()); n != 1 {
		t.Errorf("want exactly the new 30 minute warning, got %d", n)
	}
	ev := o.events(t)
	if len(ev) != 1 || ev[0].Kind != "session.warning" || ev[0].EventKey != fmt.Sprintf("%s:warning_30:g2", o.sess.ID) {
		t.Errorf("events: %+v", ev)
	}
	// ...and the new end is announced under a fresh key
	now = o.sess.StartedAt.Add(121 * time.Minute)
	if n, _ := o.worker(&now).Drain(context.Background()); n != 1 {
		t.Errorf("want the new end announced, got %d", n)
	}
	if ev := o.events(t); len(ev) != 2 || ev[1].EventKey != fmt.Sprintf("%s:expired:g2", o.sess.ID) {
		t.Errorf("events: %+v", ev)
	}
}

func TestShortExtensionSkipsWarningsAlreadyInThePast(t *testing.T) {
	o := newOrderFixture(t)
	must(t, o.f.db.Exec(`UPDATE dining_sessions SET expires_at = NOW() + interval '5 minutes' WHERE id = ?`, o.sess.ID).Error)
	r := o.f.do(t, "POST", "/pos/sessions/"+o.sess.ID+"/extend", o.admin.token, map[string]any{"minutes": 15})
	if r.status != 200 {
		t.Fatalf("extend: %d %s", r.status, r.raw)
	}
	var fresh []jobRow
	for _, j := range o.jobs(t) {
		if j.Status == "pending" {
			fresh = append(fresh, j)
		}
	}
	// 20 minutes left: the 30 minute warning is already past, 10 and 5 and the end are still ahead
	if len(fresh) != 3 {
		t.Fatalf("want 3 pending jobs, got %+v", fresh)
	}
	for _, j := range fresh {
		if j.Kind == "warning" && j.OffsetMinutes != nil && *j.OffsetMinutes == 30 {
			t.Error("the 30 minute warning is in the past and must not be scheduled")
		}
	}
}

func TestCancellingOrClosingStopsTheAlerts(t *testing.T) {
	o := newOrderFixture(t)
	if r := o.f.do(t, "POST", "/pos/sessions/"+o.sess.ID+"/cancel", o.admin.token, map[string]any{"reason": "customers left"}); r.status != 200 {
		t.Fatalf("cancel: %d %s", r.status, r.raw)
	}
	if jobs := o.jobs(t); countStatus(jobs, "pending") != 0 || countStatus(jobs, "cancelled") != 4 {
		t.Errorf("after cancel: %+v", jobs)
	}

	c := newOrderFixture(t)
	total := c.bill(t).Total
	if r := c.f.do(t, "POST", "/pos/sessions/"+c.sess.ID+"/request-payment", c.admin.token, nil); r.status != 200 {
		t.Fatalf("request payment: %d %s", r.status, r.raw)
	}
	if r := c.f.do(t, "POST", "/pos/sessions/"+c.sess.ID+"/payments", c.admin.token, map[string]any{"method": "cash", "received": total}); r.status != 201 {
		t.Fatalf("pay: %d %s", r.status, r.raw)
	}
	if r := c.f.do(t, "POST", "/pos/sessions/"+c.sess.ID+"/close", c.admin.token, nil); r.status != 200 {
		t.Fatalf("close: %d %s", r.status, r.raw)
	}
	if jobs := c.jobs(t); countStatus(jobs, "pending") != 0 {
		t.Errorf("after close: %+v", jobs)
	}
}

func TestRunProcessesDueJobsAndStopsWithItsContext(t *testing.T) {
	o := newOrderFixture(t)
	must(t, o.f.db.Exec(`UPDATE dining_sessions SET expires_at = NOW() - interval '1 second' WHERE id = ?`, o.sess.ID).Error)
	must(t, o.f.db.Exec(`UPDATE session_timer_jobs SET fire_at = (SELECT expires_at FROM dining_sessions WHERE id = ?)
		WHERE dining_session_id = ? AND kind = 'expired'`, o.sess.ID, o.sess.ID).Error)
	// the three warnings now lie in the future of nothing: they are not due, so only the end is raised
	w := timers.New(o.f.db, slog.New(slog.NewTextHandler(io.Discard, nil)), 50*time.Millisecond)
	var mu sync.Mutex
	var got []string
	w.OnEvent(func(e notify.Event) { mu.Lock(); got = append(got, e.Kind); mu.Unlock() })
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { w.Run(ctx); close(done) }()
	deadline := time.Now().Add(5 * time.Second)
	for len(o.events(t)) == 0 && time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("the worker did not stop")
	}
	mu.Lock()
	defer mu.Unlock()
	if len(got) != 1 || got[0] != "session.expired" {
		t.Errorf("callback saw %v", got)
	}
}

func TestGuestOrdersRaiseANotificationButStaffOrdersDoNot(t *testing.T) {
	c := newCustomerFixture(t)
	c.mustPlace(t, line(c.pf.beer, 1))
	if ev := c.events(t); len(ev) != 0 {
		t.Fatalf("a staff order raises no event: %+v", ev)
	}
	tok := c.mustResolve(t).Token
	key := "0a1b2c3d-0000-4000-8000-000000000001"
	first := c.submit(t, tok, key, line(c.pf.beer, 2), line(c.pf.water, 1))
	if first.status != 201 {
		t.Fatalf("submit: %d %s", first.status, first.raw)
	}
	c.submit(t, tok, key, line(c.pf.beer, 2), line(c.pf.water, 1)) // a replay
	ev := c.events(t)
	if len(ev) != 1 || ev[0].Kind != "order.created" {
		t.Fatalf("want one order.created, got %+v", ev)
	}
	var p struct {
		TableCode   string `json:"table_code"`
		OrderNumber string `json:"order_number"`
		ItemCount   int    `json:"item_count"`
	}
	must(t, json.Unmarshal(ev[0].Payload, &p))
	if p.TableCode != "T1" || p.ItemCount != 3 || p.OrderNumber != decode[guestOrderBody](t, first).OrderNumber {
		t.Errorf("payload: %+v", p)
	}
}
