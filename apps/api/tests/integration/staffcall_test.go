//go:build integration

package integration

import "testing"

type waitingCall struct {
	ID        string `json:"id"`
	SessionID string `json:"session_id"`
	TableCode string `json:"table_code"`
	Reason    string `json:"reason"`
}

func (c customerFixture) call(t *testing.T, token, reason string) response {
	t.Helper()
	return c.f.do(t, "POST", "/customer/calls", token, map[string]any{"reason": reason})
}

func (c customerFixture) waiting(t *testing.T, token string) []waitingCall {
	t.Helper()
	r := c.f.do(t, "GET", "/pos/staff-calls", token, nil)
	if r.status != 200 {
		t.Fatalf("list calls: %d %s", r.status, r.raw)
	}
	return decode[[]waitingCall](t, r)
}

func (c customerFixture) guestCalls(t *testing.T, token string) []struct {
	Reason       string `json:"reason"`
	Acknowledged bool   `json:"acknowledged"`
} {
	t.Helper()
	r := c.f.do(t, "GET", "/customer/session", token, nil)
	if r.status != 200 {
		t.Fatalf("guest session: %d %s", r.status, r.raw)
	}
	return decode[struct {
		Calls []struct {
			Reason       string `json:"reason"`
			Acknowledged bool   `json:"acknowledged"`
		} `json:"calls"`
	}](t, r).Calls
}

func TestGuestCallsStaffAndStaffAcknowledges(t *testing.T) {
	c := newCustomerFixture(t)
	guest := c.mustResolve(t).Token

	if r := c.call(t, guest, "bill"); r.status != 204 {
		t.Fatalf("call: %d %s", r.status, r.raw)
	}
	list := c.waiting(t, c.admin.token)
	if len(list) != 1 || list[0].TableCode != "T1" || list[0].Reason != "bill" || list[0].SessionID != c.sess.ID {
		t.Fatalf("want one bill call for T1, got %+v", list)
	}
	if g := c.guestCalls(t, guest); len(g) != 1 || g[0].Reason != "bill" || g[0].Acknowledged {
		t.Fatalf("guest should see a waiting call, got %+v", g)
	}

	// Pressing again changes nothing: one row, one notification.
	if r := c.call(t, guest, "bill"); r.status != 204 {
		t.Fatalf("repeat: %d %s", r.status, r.raw)
	}
	var calls, events int64
	must(t, c.f.db.Raw(`SELECT COUNT(*) FROM staff_calls WHERE dining_session_id = ?`, c.sess.ID).Scan(&calls).Error)
	must(t, c.f.db.Raw(`SELECT COUNT(*) FROM notification_events WHERE dining_session_id = ? AND kind = 'staff.call'`, c.sess.ID).Scan(&events).Error)
	if calls != 1 || events != 1 {
		t.Fatalf("want 1 call and 1 event after a repeat, got %d and %d", calls, events)
	}
	if r := c.call(t, guest, "staff"); r.status != 204 || len(c.waiting(t, c.admin.token)) != 2 {
		t.Fatalf("another reason must be its own call: %d %s", r.status, r.raw)
	}

	// Acknowledge: floor staff may, the kitchen may not, and doing it twice is harmless.
	kitchen, _ := c.f.addUser(t, "kitchen")
	if r := c.f.do(t, "POST", "/pos/staff-calls/"+list[0].ID+"/acknowledge", c.f.mustLogin(t, kitchen).token, nil); r.status != 403 {
		t.Errorf("kitchen acknowledge: got %d, want 403", r.status)
	}
	staff, staffID := c.f.addUser(t, "staff")
	st := c.f.mustLogin(t, staff)
	for i := 0; i < 2; i++ {
		if r := c.f.do(t, "POST", "/pos/staff-calls/"+list[0].ID+"/acknowledge", st.token, nil); r.status != 204 {
			t.Fatalf("acknowledge #%d: %d %s", i+1, r.status, r.raw)
		}
	}
	var by string
	must(t, c.f.db.Raw(`SELECT acknowledged_by::text FROM staff_calls WHERE id = ?`, list[0].ID).Scan(&by).Error)
	if by != staffID.String() {
		t.Errorf("acknowledged_by = %s, want %s", by, staffID)
	}
	if left := c.waiting(t, c.admin.token); len(left) != 1 || left[0].Reason != "staff" {
		t.Errorf("want only the staff call waiting, got %+v", left)
	}
	acked := false
	for _, g := range c.guestCalls(t, guest) {
		if g.Reason == "bill" {
			acked = g.Acknowledged
		}
	}
	if !acked {
		t.Error("guest should see the bill call as acknowledged")
	}
	if r := c.f.do(t, "POST", "/pos/staff-calls/00000000-0000-7000-8000-000000000000/acknowledge", st.token, nil); r.status != 404 {
		t.Errorf("unknown call: got %d, want 404", r.status)
	}

	// After an acknowledgement the guest may call again.
	if r := c.call(t, guest, "bill"); r.status != 204 || len(c.waiting(t, c.admin.token)) != 2 {
		t.Errorf("a new call after an acknowledgement must wait again: %d", r.status)
	}
}

func TestStaffCallRules(t *testing.T) {
	c := newCustomerFixture(t)
	guest := c.mustResolve(t).Token

	if r := c.call(t, guest, "coffee"); r.status != 422 && r.status != 400 {
		t.Errorf("unknown reason: got %d %s", r.status, r.raw)
	}
	if r := c.call(t, "", "staff"); r.status != 401 {
		t.Errorf("no token: got %d", r.status)
	}
	if r := c.f.do(t, "GET", "/pos/staff-calls", "", nil); r.status != 401 {
		t.Errorf("anonymous list: got %d", r.status)
	}
	kitchen, _ := c.f.addUser(t, "kitchen")
	if r := c.f.do(t, "GET", "/pos/staff-calls", c.f.mustLogin(t, kitchen).token, nil); r.status != 403 {
		t.Errorf("kitchen list: got %d, want 403", r.status)
	}

	// Calls are allowed while the bill is being paid.
	if r := c.f.do(t, "POST", "/pos/sessions/"+c.sess.ID+"/request-payment", c.admin.token, nil); r.status != 200 {
		t.Fatalf("request payment: %d %s", r.status, r.raw)
	}
	if r := c.call(t, guest, "staff"); r.status != 204 {
		t.Errorf("call during payment_pending: %d %s", r.status, r.raw)
	}

	// Once the session is cancelled the call disappears and the guest token stops working.
	if r := c.f.do(t, "POST", "/pos/sessions/"+c.sess.ID+"/resume", c.admin.token, nil); r.status != 200 {
		t.Fatalf("resume: %d %s", r.status, r.raw)
	}
	if r := c.f.do(t, "POST", "/pos/sessions/"+c.sess.ID+"/cancel", c.admin.token, map[string]any{"reason": "test"}); r.status != 200 {
		t.Fatalf("cancel: %d %s", r.status, r.raw)
	}
	if left := c.waiting(t, c.admin.token); len(left) != 0 {
		t.Errorf("an ended session's calls must not be listed, got %+v", left)
	}
	if r := c.call(t, guest, "staff"); r.status != 401 {
		t.Errorf("call after the session ended: got %d, want 401", r.status)
	}
}
