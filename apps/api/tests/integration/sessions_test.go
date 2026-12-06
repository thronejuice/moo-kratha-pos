//go:build integration

package integration

import (
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
)

type sessionBody struct {
	ID            string    `json:"id"`
	TableID       string    `json:"table_id"`
	SessionNumber string    `json:"session_number"`
	PackageName   string    `json:"package_name"`
	PackagePrice  float64   `json:"package_price"`
	StartedAt     time.Time `json:"started_at"`
	DurationMin   int       `json:"duration_minutes"`
	ExpiresAt     time.Time `json:"expires_at"`
	Status        string    `json:"status"`
	Guests        []struct {
		GuestTypeID  string  `json:"guest_type_id"`
		TypeName     string  `json:"type_name"`
		PricePercent float64 `json:"price_percent"`
		Count        int     `json:"count"`
	} `json:"guests"`
	Extensions []struct {
		Minutes int `json:"minutes"`
	} `json:"extensions"`
	Moves []struct {
		FromTableID string `json:"from_table_id"`
		ToTableID   string `json:"to_table_id"`
	} `json:"moves"`
}

type dashboardBody struct {
	ServerTime time.Time `json:"server_time"`
	Zones      []struct {
		Name string `json:"name"`
	} `json:"zones"`
	Tables []struct {
		ID      string `json:"id"`
		Code    string `json:"code"`
		Status  string `json:"status"`
		Session *struct {
			ID               string `json:"id"`
			GuestTotal       int    `json:"guest_total"`
			RemainingSeconds int64  `json:"remaining_seconds"`
		} `json:"session"`
	} `json:"tables"`
}

type timerBody struct {
	Status           string     `json:"status"`
	RemainingSeconds int64      `json:"remaining_seconds"`
	OverdueSeconds   int64      `json:"overdue_seconds"`
	NextWarningAt    *time.Time `json:"next_warning_at"`
}

type posFixture struct {
	f      *fixture
	admin  session
	pf     pricingFixture
	tables []string
}

func newPOS(t *testing.T, tableCount int) posFixture {
	t.Helper()
	f := newFixture(t)
	s := adminSession(t, f)
	pf := setupPricing(t, f, s.token)
	px := posFixture{f: f, admin: s, pf: pf}
	if r := f.do(t, "PATCH", "/admin/packages/"+pf.pkg, s.token, map[string]any{"warning_offsets_minutes": []int{30, 10, 5}}); r.status != 200 {
		t.Fatalf("set warnings: %d %s", r.status, r.raw)
	}
	for i := range tableCount {
		r := f.do(t, "POST", "/admin/tables", s.token, map[string]any{"code": "T" + string(rune('1'+i)), "seats": 4})
		if r.status != 201 {
			t.Fatalf("create table: %d %s", r.status, r.raw)
		}
		var tb tableBody
		must(t, json.Unmarshal(r.env.Data, &tb))
		px.tables = append(px.tables, tb.ID)
	}
	return px
}

func (px posFixture) openBody() map[string]any {
	return map[string]any{
		"package_id": px.pf.pkg,
		"guests":     []map[string]any{{"guest_type_id": px.pf.adult, "count": 2}, {"guest_type_id": px.pf.child, "count": 1}},
	}
}

func (px posFixture) open(t *testing.T, token, tableID string) response {
	t.Helper()
	return px.f.do(t, "POST", "/pos/tables/"+tableID+"/open", token, px.openBody())
}

func decode[T any](t *testing.T, r response) T {
	t.Helper()
	var v T
	must(t, json.Unmarshal(r.env.Data, &v))
	return v
}

func (px posFixture) mustOpen(t *testing.T, tableID string) sessionBody {
	t.Helper()
	r := px.open(t, px.admin.token, tableID)
	if r.status != 201 {
		t.Fatalf("open: %d %s", r.status, r.raw)
	}
	return decode[sessionBody](t, r)
}

func (px posFixture) status(t *testing.T, tableID string) string {
	t.Helper()
	d := decode[dashboardBody](t, px.f.do(t, "GET", "/pos/tables", px.admin.token, nil))
	for _, tb := range d.Tables {
		if tb.ID == tableID {
			return tb.Status
		}
	}
	t.Fatalf("table %s not on dashboard", tableID)
	return ""
}

func TestSessionPermissionMatrix(t *testing.T) {
	px := newPOS(t, 1)
	sess := px.mustOpen(t, px.tables[0])
	type expect struct{ read, write, extend, cancel int }
	want := map[string]expect{
		"owner": {200, 200, 200, 200}, "admin": {200, 200, 200, 200}, "manager": {200, 200, 200, 200},
		"cashier": {200, 200, 200, 403}, "staff": {200, 200, 403, 403}, "kitchen": {403, 403, 403, 403},
	}
	for role, e := range want {
		name, _ := px.f.addUser(t, role)
		s := px.f.mustLogin(t, name)
		if r := px.f.do(t, "GET", "/pos/tables", s.token, nil); r.status != e.read {
			t.Errorf("%s dashboard: got %d, want %d", role, r.status, e.read)
		}
		guests := map[string]any{"guests": []map[string]any{{"guest_type_id": px.pf.adult, "count": 2}}}
		if r := px.f.do(t, "PUT", "/pos/sessions/"+sess.ID+"/guests", s.token, guests); r.status != e.write {
			t.Errorf("%s guests: got %d, want %d (%s)", role, r.status, e.write, r.raw)
		}
		if r := px.f.do(t, "POST", "/pos/sessions/"+sess.ID+"/extend", s.token, map[string]any{"minutes": 15}); r.status != e.extend {
			t.Errorf("%s extend: got %d, want %d (%s)", role, r.status, e.extend, r.raw)
		}
		// Cancel last and only with a body that would otherwise succeed, so a 403 is the permission and not validation.
		if e.cancel == 403 {
			if r := px.f.do(t, "POST", "/pos/sessions/"+sess.ID+"/cancel", s.token, map[string]any{"reason": "x"}); r.status != 403 {
				t.Errorf("%s cancel: got %d, want 403", role, r.status)
			}
		}
	}
	if r := px.f.do(t, "GET", "/pos/tables", "", nil); r.status != 401 {
		t.Errorf("anonymous dashboard: got %d, want 401", r.status)
	}
}

func TestOpenTableCreatesSessionWithServerTimes(t *testing.T) {
	px := newPOS(t, 2)
	before := time.Now().Add(-2 * time.Second)
	sess := px.mustOpen(t, px.tables[0])

	if !strings.HasPrefix(sess.SessionNumber, "S-") || !strings.HasSuffix(sess.SessionNumber, "-0001") {
		t.Errorf("session number: %q", sess.SessionNumber)
	}
	if sess.Status != "active" || sess.PackageName != "Standard" || sess.PackagePrice != 299 || sess.DurationMin != 90 {
		t.Errorf("session: %+v", sess)
	}
	if sess.StartedAt.Before(before) || sess.ExpiresAt.Sub(sess.StartedAt) != 90*time.Minute {
		t.Errorf("times: started %v expires %v", sess.StartedAt, sess.ExpiresAt)
	}
	if len(sess.Guests) != 2 {
		t.Fatalf("guests: %+v", sess.Guests)
	}
	if second := px.mustOpen(t, px.tables[1]); !strings.HasSuffix(second.SessionNumber, "-0002") {
		t.Errorf("second number: %q", second.SessionNumber)
	}

	d := decode[dashboardBody](t, px.f.do(t, "GET", "/pos/tables", px.admin.token, nil))
	if len(d.Tables) != 2 || d.Tables[0].Status != "occupied" || d.Tables[0].Session == nil || d.Tables[0].Session.GuestTotal != 3 {
		t.Errorf("dashboard: %+v", d.Tables)
	}
	if rem := d.Tables[0].Session.RemainingSeconds; rem < 89*60 || rem > 90*60 {
		t.Errorf("remaining: %d", rem)
	}

	// The package price is frozen: changing the package afterwards leaves the session alone.
	px.f.do(t, "PATCH", "/admin/packages/"+px.pf.pkg, px.admin.token, map[string]any{"price": 999})
	got := decode[sessionBody](t, px.f.do(t, "GET", "/pos/sessions/"+sess.ID, px.admin.token, nil))
	if got.PackagePrice != 299 {
		t.Errorf("snapshot changed: %v", got.PackagePrice)
	}
}

func TestOpenTableRules(t *testing.T) {
	px := newPOS(t, 3)
	px.mustOpen(t, px.tables[0])
	missing := uuid.NewString()

	off := px.f.newPackage(t, px.admin.token, map[string]any{"name": "Off", "price": 1, "duration_minutes": 30}).ID
	px.f.do(t, "PATCH", "/admin/packages/"+off, px.admin.token, map[string]any{"is_active": false})
	px.f.do(t, "PATCH", "/admin/tables/"+px.tables[1], px.admin.token, map[string]any{"is_active": false})
	one := []map[string]any{{"guest_type_id": px.pf.adult, "count": 1}}

	for name, tc := range map[string]struct {
		table  string
		body   map[string]any
		status int
		code   string
	}{
		"already open":     {px.tables[0], px.openBody(), 409, "TABLE_OCCUPIED"},
		"disabled table":   {px.tables[1], px.openBody(), 409, "TABLE_DISABLED"},
		"unknown table":    {missing, px.openBody(), 404, "TABLE_NOT_FOUND"},
		"no guests":        {px.tables[2], map[string]any{"package_id": px.pf.pkg, "guests": []map[string]any{}}, 400, "VALIDATION_ERROR"},
		"duplicate type":   {px.tables[2], map[string]any{"package_id": px.pf.pkg, "guests": []map[string]any{one[0], one[0]}}, 400, "VALIDATION_ERROR"},
		"inactive package": {px.tables[2], map[string]any{"package_id": off, "guests": one}, 400, "INVALID_PACKAGE"},
		"unknown package":  {px.tables[2], map[string]any{"package_id": missing, "guests": one}, 400, "INVALID_PACKAGE"},
		"unknown type":     {px.tables[2], map[string]any{"package_id": px.pf.pkg, "guests": []map[string]any{{"guest_type_id": missing, "count": 1}}}, 400, "INVALID_GUEST_TYPE"},
	} {
		r := px.f.do(t, "POST", "/pos/tables/"+tc.table+"/open", px.admin.token, tc.body)
		if r.status != tc.status || r.env.code() != tc.code {
			t.Errorf("%s: got %d %s, want %d %s (%s)", name, r.status, r.env.code(), tc.status, tc.code, r.raw)
		}
	}
}

func TestConcurrentOpenCreatesOneSession(t *testing.T) {
	px := newPOS(t, 1)
	var wg sync.WaitGroup
	results := make([]int, 6)
	for i := range results {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results[i] = px.open(t, px.admin.token, px.tables[0]).status
		}()
	}
	wg.Wait()
	created := 0
	for _, s := range results {
		switch s {
		case 201:
			created++
		case 409:
		default:
			t.Errorf("unexpected status %d", s)
		}
	}
	if created != 1 {
		t.Errorf("created %d sessions, want 1 (%v)", created, results)
	}
}

func TestSessionsAreScopedToTheirRestaurant(t *testing.T) {
	px := newPOS(t, 1)
	sess := px.mustOpen(t, px.tables[0])
	other := newFixture(t)
	name, _ := other.addUser(t, "owner")
	s := other.mustLogin(t, name)
	for _, tc := range []struct{ method, path string }{
		{"GET", "/pos/sessions/" + sess.ID}, {"GET", "/pos/sessions/" + sess.ID + "/timer"},
	} {
		if r := other.do(t, tc.method, tc.path, s.token, nil); r.status != 404 || r.env.code() != "SESSION_NOT_FOUND" {
			t.Errorf("%s %s: %d %s", tc.method, tc.path, r.status, r.raw)
		}
	}
	if r := other.do(t, "POST", "/pos/tables/"+px.tables[0]+"/open", s.token, px.openBody()); r.status != 404 {
		t.Errorf("open foreign table: %d %s", r.status, r.raw)
	}
}

func TestTimerStateDerivesFromClock(t *testing.T) {
	px := newPOS(t, 1)
	sess := px.mustOpen(t, px.tables[0])
	timer := func() timerBody {
		return decode[timerBody](t, px.f.do(t, "GET", "/pos/sessions/"+sess.ID+"/timer", px.admin.token, nil))
	}
	tb := timer()
	if tb.Status != "occupied" || tb.RemainingSeconds < 89*60 || tb.NextWarningAt == nil || tb.OverdueSeconds != 0 {
		t.Errorf("fresh timer: %+v", tb)
	}

	setExpiry := func(d time.Duration) {
		must(t, px.f.db.Exec(`UPDATE dining_sessions SET expires_at = NOW() + make_interval(secs => ?) WHERE id = ?`, d.Seconds(), sess.ID).Error)
	}
	setExpiry(20 * time.Minute) // inside the 30 minute warning window of the default package
	if tb := timer(); tb.Status != "warning" || tb.RemainingSeconds > 20*60 {
		t.Errorf("warning timer: %+v", tb)
	}
	setExpiry(-5 * time.Minute)
	tb = timer()
	if tb.Status != "expired" || tb.RemainingSeconds != 0 || tb.OverdueSeconds < 299 {
		t.Errorf("expired timer: %+v", tb)
	}
	if px.status(t, px.tables[0]) != "expired" {
		t.Error("dashboard should show expired")
	}
}

func TestExtendSession(t *testing.T) {
	px := newPOS(t, 1)
	sess := px.mustOpen(t, px.tables[0])

	r := px.f.do(t, "POST", "/pos/sessions/"+sess.ID+"/extend", px.admin.token, map[string]any{"minutes": 30, "reason": "slow kitchen"})
	if r.status != 200 {
		t.Fatalf("extend: %d %s", r.status, r.raw)
	}
	got := decode[sessionBody](t, r)
	if got.ExpiresAt.Sub(sess.ExpiresAt) != 30*time.Minute || len(got.Extensions) != 1 || got.Extensions[0].Minutes != 30 {
		t.Errorf("extended: %+v", got)
	}

	for _, m := range []int{0, 10, 45, -15} {
		if r := px.f.do(t, "POST", "/pos/sessions/"+sess.ID+"/extend", px.admin.token, map[string]any{"minutes": m}); r.status != 400 {
			t.Errorf("minutes %d: got %d", m, r.status)
		}
	}

	// An already-expired session is extended from now, not from the old end.
	must(t, px.f.db.Exec(`UPDATE dining_sessions SET expires_at = NOW() - interval '2 hours' WHERE id = ?`, sess.ID).Error)
	got = decode[sessionBody](t, px.f.do(t, "POST", "/pos/sessions/"+sess.ID+"/extend", px.admin.token, map[string]any{"minutes": 15}))
	if left := time.Until(got.ExpiresAt); left < 14*time.Minute || left > 15*time.Minute+5*time.Second {
		t.Errorf("remaining after late extend: %v", left)
	}
}

func TestChangeGuests(t *testing.T) {
	px := newPOS(t, 1)
	sess := px.mustOpen(t, px.tables[0])
	px.f.do(t, "PATCH", "/admin/guest-types/"+px.pf.adult, px.admin.token, map[string]any{"price_percent": 90})

	body := map[string]any{"guests": []map[string]any{
		{"guest_type_id": px.pf.adult, "count": 4}, {"guest_type_id": px.pf.small, "count": 1},
	}}
	r := px.f.do(t, "PUT", "/pos/sessions/"+sess.ID+"/guests", px.admin.token, body)
	if r.status != 200 {
		t.Fatalf("set guests: %d %s", r.status, r.raw)
	}
	got := decode[sessionBody](t, r)
	if len(got.Guests) != 2 {
		t.Fatalf("guests: %+v", got.Guests)
	}
	for _, g := range got.Guests {
		switch g.GuestTypeID {
		case px.pf.adult:
			if g.Count != 4 || g.PricePercent != 100 { // kept type is not re-priced
				t.Errorf("adult: %+v", g)
			}
		case px.pf.small:
			if g.Count != 1 {
				t.Errorf("small: %+v", g)
			}
		default:
			t.Errorf("unexpected guest type %s", g.GuestTypeID)
		}
	}
	if got.ExpiresAt != sess.ExpiresAt {
		t.Error("changing guests must not change the time")
	}
	if r := px.f.do(t, "PUT", "/pos/sessions/"+sess.ID+"/guests", px.admin.token, map[string]any{"guests": []map[string]any{}}); r.status != 400 {
		t.Errorf("empty guests: %d", r.status)
	}
}

func TestMoveSession(t *testing.T) {
	px := newPOS(t, 3)
	sess := px.mustOpen(t, px.tables[0])
	px.mustOpen(t, px.tables[1])

	for name, tc := range map[string]struct {
		to     string
		status int
		code   string
	}{
		"same table": {px.tables[0], 400, "VALIDATION_ERROR"},
		"occupied":   {px.tables[1], 409, "TABLE_OCCUPIED"},
		"unknown":    {uuid.NewString(), 404, "TABLE_NOT_FOUND"},
	} {
		r := px.f.do(t, "POST", "/pos/sessions/"+sess.ID+"/move", px.admin.token, map[string]any{"table_id": tc.to})
		if r.status != tc.status || r.env.code() != tc.code {
			t.Errorf("%s: got %d %s (%s)", name, r.status, r.env.code(), r.raw)
		}
	}

	r := px.f.do(t, "POST", "/pos/sessions/"+sess.ID+"/move", px.admin.token, map[string]any{"table_id": px.tables[2]})
	if r.status != 200 {
		t.Fatalf("move: %d %s", r.status, r.raw)
	}
	got := decode[sessionBody](t, r)
	if got.TableID != px.tables[2] || len(got.Moves) != 1 || got.Moves[0].FromTableID != px.tables[0] {
		t.Errorf("moved: %+v", got)
	}
	// Cleaning is required by default, so the old table waits to be cleaned.
	if s := px.status(t, px.tables[0]); s != "cleaning" {
		t.Errorf("old table: %s", s)
	}
	if r := px.open(t, px.admin.token, px.tables[0]); r.status != 409 || r.env.code() != "TABLE_CLEANING" {
		t.Errorf("open cleaning table: %d %s", r.status, r.raw)
	}
	if r := px.f.do(t, "POST", "/pos/tables/"+px.tables[0]+"/ready", px.admin.token, nil); r.status != 204 {
		t.Fatalf("ready: %d %s", r.status, r.raw)
	}
	if s := px.status(t, px.tables[0]); s != "available" {
		t.Errorf("after ready: %s", s)
	}
	if r := px.f.do(t, "POST", "/pos/tables/"+px.tables[0]+"/ready", px.admin.token, nil); r.status != 409 || r.env.code() != "TABLE_NOT_CLEANING" {
		t.Errorf("ready twice: %d %s", r.status, r.raw)
	}
}

func TestMoveSkipsCleaningWhenNotRequired(t *testing.T) {
	px := newPOS(t, 2)
	r := px.f.do(t, "PATCH", "/admin/settings/restaurant", px.admin.token, map[string]any{"require_cleaning": false})
	if r.status != 200 {
		t.Fatalf("settings: %d %s", r.status, r.raw)
	}
	sess := px.mustOpen(t, px.tables[0])
	if r := px.f.do(t, "POST", "/pos/sessions/"+sess.ID+"/move", px.admin.token, map[string]any{"table_id": px.tables[1]}); r.status != 200 {
		t.Fatalf("move: %d %s", r.status, r.raw)
	}
	if s := px.status(t, px.tables[0]); s != "available" {
		t.Errorf("old table: %s", s)
	}
}

func TestCancelSession(t *testing.T) {
	px := newPOS(t, 1)
	sess := px.mustOpen(t, px.tables[0])

	if r := px.f.do(t, "POST", "/pos/sessions/"+sess.ID+"/cancel", px.admin.token, map[string]any{"reason": "  "}); r.status != 400 {
		t.Errorf("blank reason: %d", r.status)
	}
	r := px.f.do(t, "POST", "/pos/sessions/"+sess.ID+"/cancel", px.admin.token, map[string]any{"reason": "wrong table"})
	if r.status != 200 || decode[sessionBody](t, r).Status != "cancelled" {
		t.Fatalf("cancel: %d %s", r.status, r.raw)
	}
	if s := px.status(t, px.tables[0]); s != "available" {
		t.Errorf("table after cancel: %s", s)
	}
	for _, tc := range []struct {
		path string
		body map[string]any
	}{
		{"/extend", map[string]any{"minutes": 15}},
		{"/cancel", map[string]any{"reason": "again"}},
		{"/guests", map[string]any{"guests": []map[string]any{{"guest_type_id": px.pf.adult, "count": 1}}}},
	} {
		method := "POST"
		if tc.path == "/guests" {
			method = "PUT"
		}
		if r := px.f.do(t, method, "/pos/sessions/"+sess.ID+tc.path, px.admin.token, tc.body); r.status != 409 {
			t.Errorf("%s on cancelled session: %d %s", tc.path, r.status, r.raw)
		}
	}
	// The table can be opened again right away, and the history is kept.
	if second := px.mustOpen(t, px.tables[0]); second.ID == sess.ID {
		t.Error("expected a new session")
	}
}

func TestSessionActionsAreAudited(t *testing.T) {
	px := newPOS(t, 2)
	sess := px.mustOpen(t, px.tables[0])
	px.f.do(t, "POST", "/pos/sessions/"+sess.ID+"/extend", px.admin.token, map[string]any{"minutes": 15})
	px.f.do(t, "POST", "/pos/sessions/"+sess.ID+"/move", px.admin.token, map[string]any{"table_id": px.tables[1]})
	px.f.do(t, "POST", "/pos/tables/"+px.tables[0]+"/ready", px.admin.token, nil)
	px.f.do(t, "POST", "/pos/sessions/"+sess.ID+"/cancel", px.admin.token, map[string]any{"reason": "test"})

	var actions []string
	must(t, px.f.db.Raw(`SELECT action FROM audit_logs WHERE restaurant_id = ? AND (action LIKE 'session.%' OR action = 'table.ready') ORDER BY created_at`,
		px.f.restaurantID).Scan(&actions).Error)
	want := []string{"session.open", "session.extend", "session.move", "table.ready", "session.cancel"}
	if strings.Join(actions, ",") != strings.Join(want, ",") {
		t.Errorf("audit actions: %v, want %v", actions, want)
	}
}
