//go:build integration

package integration

import (
	"sync"
	"testing"
	"time"
)

type approvalBody struct {
	ID              string  `json:"id"`
	Kind            string  `json:"kind"`
	Status          string  `json:"status"`
	SessionID       string  `json:"session_id"`
	TableCode       string  `json:"table_code"`
	RequestedByName string  `json:"requested_by_name"`
	DecidedByName   *string `json:"decided_by_name"`
	Reason          string  `json:"reason"`
	Note            *string `json:"note"`
}

type approvalFixture struct {
	orderFixture
	cashier, staff, manager session
}

func newApprovalFixture(t *testing.T) approvalFixture {
	t.Helper()
	o := newOrderFixture(t)
	a := approvalFixture{orderFixture: o}
	a.cashier, a.staff, a.manager = a.loginAs(t, "cashier"), a.loginAs(t, "staff"), a.loginAs(t, "manager")
	return a
}

func (a approvalFixture) loginAs(t *testing.T, role string) session {
	t.Helper()
	name, _ := a.f.addUser(t, role)
	return a.f.mustLogin(t, name)
}

func (a approvalFixture) request(t *testing.T, token string, body map[string]any) response {
	t.Helper()
	return a.f.do(t, "POST", "/pos/sessions/"+a.sess.ID+"/approval-requests", token, body)
}

func (a approvalFixture) mustRequest(t *testing.T, token string, body map[string]any) approvalBody {
	t.Helper()
	r := a.request(t, token, body)
	if r.status != 201 {
		t.Fatalf("request: %d %s", r.status, r.raw)
	}
	return decode[approvalBody](t, r)
}

func (a approvalFixture) decide(t *testing.T, token, id, action string, body any) response {
	t.Helper()
	return a.f.do(t, "POST", "/pos/approval-requests/"+id+"/"+action, token, body)
}

func (a approvalFixture) list(t *testing.T, token string) []approvalBody {
	t.Helper()
	r := a.f.do(t, "GET", "/pos/approval-requests?status=pending", token, nil)
	if r.status != 200 {
		t.Fatalf("list: %d %s", r.status, r.raw)
	}
	return decode[[]approvalBody](t, r)
}

func discountReq(kind string, value float64) map[string]any {
	return map[string]any{"kind": "discount", "discount_kind": kind, "value": value, "reason": "regular customer"}
}

func extendReq(minutes int) map[string]any {
	return map[string]any{"kind": "extend", "minutes": minutes, "reason": "slow kitchen"}
}

func TestApprovedDiscountIsApplied(t *testing.T) {
	a := newApprovalFixture(t)
	req := a.mustRequest(t, a.cashier.token, discountReq("percent", 10))
	if req.Status != "pending" || req.Kind != "discount" {
		t.Fatalf("request: %+v", req)
	}
	if got := a.list(t, a.manager.token); len(got) != 1 || got[0].ID != req.ID || got[0].TableCode == "" || got[0].RequestedByName == "" {
		t.Fatalf("manager list: %+v", got)
	}
	// Nothing changes until a manager decides.
	if b := a.sessionBill(t); b.DiscountInfo != nil {
		t.Fatalf("discount applied early: %+v", b.DiscountInfo)
	}
	if r := a.decide(t, a.manager.token, req.ID, "approve", map[string]any{"note": "ok"}); r.status != 200 {
		t.Fatalf("approve: %d %s", r.status, r.raw)
	}
	if b := a.sessionBill(t); b.DiscountInfo == nil || b.DiscountInfo.Kind != "percent" || b.DiscountInfo.Value != 10 {
		t.Fatalf("bill after approve: %+v", b.DiscountInfo)
	}
	if got := a.list(t, a.manager.token); len(got) != 0 {
		t.Fatalf("decided request still pending: %+v", got)
	}
	var status, by string
	must(t, a.f.db.Raw(`SELECT status, decided_by::text FROM approval_requests WHERE id = ?`, req.ID).Row().Scan(&status, &by))
	if status != "approved" || by == "" {
		t.Fatalf("row: %s %s", status, by)
	}
}

func TestApprovedExtensionMovesTheEnd(t *testing.T) {
	a := newApprovalFixture(t)
	before := a.sess.ExpiresAt
	req := a.mustRequest(t, a.staff.token, extendReq(30))
	if r := a.decide(t, a.manager.token, req.ID, "approve", nil); r.status != 200 {
		t.Fatalf("approve: %d %s", r.status, r.raw)
	}
	r := a.f.do(t, "GET", "/pos/sessions/"+a.sess.ID, a.manager.token, nil)
	got := decode[sessionBody](t, r)
	if d := got.ExpiresAt.Sub(before); d < 29*time.Minute || d > 31*time.Minute {
		t.Fatalf("expires moved by %v", d)
	}
}

func TestRejectedRequestChangesNothing(t *testing.T) {
	a := newApprovalFixture(t)
	req := a.mustRequest(t, a.cashier.token, discountReq("amount", 50))
	r := a.decide(t, a.manager.token, req.ID, "reject", map[string]any{"note": "no"})
	if r.status != 200 || decode[approvalBody](t, r).Status != "rejected" {
		t.Fatalf("reject: %d %s", r.status, r.raw)
	}
	if b := a.sessionBill(t); b.DiscountInfo != nil {
		t.Fatalf("discount applied: %+v", b.DiscountInfo)
	}
	// A decided request cannot be decided again.
	if r := a.decide(t, a.manager.token, req.ID, "approve", nil); r.status != 409 || r.env.code() != "REQUEST_NOT_PENDING" {
		t.Fatalf("second decision: %d %s", r.status, r.raw)
	}
}

func TestOnePendingRequestPerKind(t *testing.T) {
	a := newApprovalFixture(t)
	a.mustRequest(t, a.cashier.token, discountReq("percent", 5))
	if r := a.request(t, a.staff.token, discountReq("percent", 7)); r.status != 409 || r.env.code() != "REQUEST_PENDING" {
		t.Fatalf("duplicate: %d %s", r.status, r.raw)
	}
	// Another kind is fine.
	a.mustRequest(t, a.cashier.token, extendReq(15))
}

func TestRequestValidation(t *testing.T) {
	a := newApprovalFixture(t)
	for name, body := range map[string]map[string]any{
		"unknown kind":     {"kind": "void", "reason": "x"},
		"no reason":        {"kind": "extend", "minutes": 15},
		"bad minutes":      {"kind": "extend", "minutes": 20, "reason": "x"},
		"zero value":       {"kind": "discount", "discount_kind": "amount", "value": 0, "reason": "x"},
		"percent over 100": {"kind": "discount", "discount_kind": "percent", "value": 101, "reason": "x"},
		"bad discount":     {"kind": "discount", "discount_kind": "free", "value": 5, "reason": "x"},
	} {
		if r := a.request(t, a.cashier.token, body); r.status != 400 {
			t.Errorf("%s: got %d %s", name, r.status, r.raw)
		}
	}
}

func TestApprovalPermissions(t *testing.T) {
	a := newApprovalFixture(t)
	req := a.mustRequest(t, a.cashier.token, discountReq("percent", 5))
	if r := a.request(t, a.manager.token, discountReq("percent", 5)); r.status != 403 {
		t.Errorf("manager request: %d", r.status)
	}
	for _, act := range []string{"approve", "reject"} {
		if r := a.decide(t, a.cashier.token, req.ID, act, nil); r.status != 403 {
			t.Errorf("cashier %s: %d", act, r.status)
		}
	}
	// Requesters see only their own requests; the staff member sees none of the cashier's.
	if got := a.list(t, a.staff.token); len(got) != 0 {
		t.Errorf("staff sees %+v", got)
	}
	if got := a.list(t, a.cashier.token); len(got) != 1 {
		t.Errorf("cashier sees %+v", got)
	}
	// The direct routes stay closed to the requester.
	if r := a.f.do(t, "PUT", "/pos/sessions/"+a.sess.ID+"/discount", a.cashier.token, map[string]any{"kind": "percent", "value": 5, "reason": "x"}); r.status != 403 {
		t.Errorf("direct discount: %d", r.status)
	}
}

func TestNobodyDecidesOwnRequest(t *testing.T) {
	a := newApprovalFixture(t)
	// A role may hold both permissions after a custom setup; give managers request rights for this test only.
	must(t, a.f.db.Exec(`INSERT INTO role_permissions (role_id, permission_code) VALUES (?, 'approvals.request')`, a.f.roles["manager"]).Error)
	t.Cleanup(func() {
		a.f.db.Exec(`DELETE FROM role_permissions WHERE role_id = ? AND permission_code = 'approvals.request'`, a.f.roles["manager"])
	})
	req := a.mustRequest(t, a.manager.token, extendReq(15))
	if r := a.decide(t, a.manager.token, req.ID, "approve", nil); r.status != 409 || r.env.code() != "CANNOT_DECIDE_OWN" {
		t.Fatalf("self approve: %d %s", r.status, r.raw)
	}
}

func TestRequesterCancelsOwnRequest(t *testing.T) {
	a := newApprovalFixture(t)
	req := a.mustRequest(t, a.cashier.token, extendReq(15))
	if r := a.decide(t, a.staff.token, req.ID, "cancel", nil); r.status != 404 {
		t.Errorf("someone else's cancel: %d", r.status)
	}
	if r := a.decide(t, a.cashier.token, req.ID, "cancel", nil); r.status != 200 {
		t.Fatalf("cancel: %d %s", r.status, r.raw)
	}
	if r := a.decide(t, a.cashier.token, req.ID, "cancel", nil); r.status != 409 {
		t.Errorf("second cancel: %d", r.status)
	}
	// A cancelled request frees the slot.
	a.mustRequest(t, a.cashier.token, extendReq(15))
}

func TestConcurrentApprovalsApplyOnce(t *testing.T) {
	a := newApprovalFixture(t)
	req := a.mustRequest(t, a.cashier.token, extendReq(30))
	other := a.loginAs(t, "manager")
	var wg sync.WaitGroup
	codes := make([]int, 2)
	for i, tok := range []string{a.manager.token, other.token} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes[i] = a.decide(t, tok, req.ID, "approve", nil).status
		}()
	}
	wg.Wait()
	if (codes[0] != 200 || codes[1] != 409) && (codes[0] != 409 || codes[1] != 200) {
		t.Fatalf("codes: %v", codes)
	}
	var n int64
	must(t, a.f.db.Raw(`SELECT COUNT(*) FROM session_extensions WHERE session_id = ?`, a.sess.ID).Row().Scan(&n))
	if n != 1 {
		t.Fatalf("extensions applied %d times", n)
	}
}

func TestApprovalFailsWhenSessionNoLongerAllowsIt(t *testing.T) {
	a := newApprovalFixture(t)
	req := a.mustRequest(t, a.cashier.token, discountReq("percent", 10))
	a.readyToPay(t)
	if r := a.post(t, a.admin.token, "/payments", map[string]any{"method": "cash", "received": 2000}); r.status != 201 && r.status != 200 {
		t.Fatalf("pay: %d %s", r.status, r.raw)
	}
	r := a.decide(t, a.manager.token, req.ID, "approve", nil)
	if r.status < 400 {
		t.Fatalf("approve after payment: %d %s", r.status, r.raw)
	}
	var status string
	must(t, a.f.db.Raw(`SELECT status FROM approval_requests WHERE id = ?`, req.ID).Row().Scan(&status))
	if status != "pending" {
		t.Fatalf("request is %s, want pending", status)
	}
	if r := a.decide(t, a.manager.token, req.ID, "reject", nil); r.status != 200 {
		t.Fatalf("reject: %d %s", r.status, r.raw)
	}
}

func TestApprovalsStayInTheirBranch(t *testing.T) {
	a := newApprovalFixture(t)
	req := a.mustRequest(t, a.cashier.token, extendReq(15))
	other := newApprovalFixture(t) // separate restaurant
	if r := other.decide(t, other.manager.token, req.ID, "approve", nil); r.status != 404 {
		t.Errorf("foreign approve: %d %s", r.status, r.raw)
	}
	if r := other.f.do(t, "POST", "/pos/sessions/"+a.sess.ID+"/approval-requests", other.cashier.token, extendReq(15)); r.status != 404 {
		t.Errorf("foreign session request: %d %s", r.status, r.raw)
	}
}

func TestExtendNeedsAnActiveSession(t *testing.T) {
	a := newApprovalFixture(t)
	a.readyToPay(t) // payment_pending
	if r := a.request(t, a.staff.token, extendReq(15)); r.status != 409 || r.env.code() != "SESSION_NOT_ACTIVE" {
		t.Fatalf("extend on payment_pending: %d %s", r.status, r.raw)
	}
	a.mustRequest(t, a.cashier.token, discountReq("percent", 5)) // a discount is fine
}

func TestRequestsOfClosedSessionsAreCancelled(t *testing.T) {
	a := newApprovalFixture(t)
	req := a.mustRequest(t, a.cashier.token, discountReq("percent", 5))
	must(t, a.f.db.Exec(`UPDATE dining_sessions SET status = 'cancelled' WHERE id = ?`, a.sess.ID).Error)
	if got := a.list(t, a.manager.token); len(got) != 0 {
		t.Fatalf("still pending: %+v", got)
	}
	var status string
	must(t, a.f.db.Raw(`SELECT status FROM approval_requests WHERE id = ?`, req.ID).Row().Scan(&status))
	if status != "cancelled" {
		t.Fatalf("status %s", status)
	}
}
