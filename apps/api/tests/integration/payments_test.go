//go:build integration

package integration

import (
	"strings"
	"testing"
	"time"
)

type paymentBody struct {
	ID           string   `json:"id"`
	Method       string   `json:"method"`
	Amount       float64  `json:"amount"`
	Received     *float64 `json:"received"`
	ChangeAmount float64  `json:"change_amount"`
	Reference    string   `json:"reference"`
	Status       string   `json:"status"`
	VoidReason   *string  `json:"void_reason"`
}

type billBody struct {
	quoteBody
	Discount     float64 `json:"discount"`
	DiscountInfo *struct {
		Kind   string  `json:"kind"`
		Value  float64 `json:"value"`
		Reason string  `json:"reason"`
	} `json:"discount_info"`
	Paid      float64 `json:"paid"`
	Remaining float64 `json:"remaining"`
}

type receiptBody struct {
	ReceiptNumber  string        `json:"receipt_number"`
	SessionNumber  string        `json:"session_number"`
	RestaurantName string        `json:"restaurant_name"`
	BranchName     string        `json:"branch_name"`
	TableCode      string        `json:"table_code"`
	ClosedBy       string        `json:"closed_by"`
	Bill           billBody      `json:"bill"`
	Payments       []paymentBody `json:"payments"`
}

func (o orderFixture) post(t *testing.T, token, path string, body any) response {
	t.Helper()
	return o.f.do(t, "POST", "/pos/sessions/"+o.sess.ID+path, token, body)
}

func (o orderFixture) sessionBill(t *testing.T) billBody {
	t.Helper()
	return decode[billBody](t, o.f.do(t, "GET", "/pos/sessions/"+o.sess.ID+"/bill", o.admin.token, nil))
}

// readyToPay orders 2 beers (130) on top of the 747.50 package, so the bill is 877.50, and requests payment.
func (o orderFixture) readyToPay(t *testing.T) {
	t.Helper()
	o.mustPlace(t, line(o.pf.beer, 2), line(o.pf.water, 1))
	if r := o.post(t, o.admin.token, "/request-payment", nil); r.status != 200 {
		t.Fatalf("request payment: %d %s", r.status, r.raw)
	}
}

func TestPaymentPermissionMatrix(t *testing.T) {
	o := newOrderFixture(t)
	o.readyToPay(t)
	type expect struct{ read, write, discount, void int }
	want := map[string]expect{
		"owner": {200, 201, 200, 200}, "admin": {200, 201, 200, 200}, "manager": {200, 201, 200, 200},
		"cashier": {200, 201, 403, 403}, "staff": {403, 403, 403, 403}, "kitchen": {403, 403, 403, 403},
	}
	for role, e := range want {
		name, _ := o.f.addUser(t, role)
		s := o.f.mustLogin(t, name)
		if r := o.f.do(t, "GET", "/pos/sessions/"+o.sess.ID+"/payments", s.token, nil); r.status != e.read {
			t.Errorf("%s list: got %d, want %d", role, r.status, e.read)
		}
		disc := map[string]any{"kind": "percent", "value": 5, "reason": "regular"}
		if r := o.f.do(t, "PUT", "/pos/sessions/"+o.sess.ID+"/discount", s.token, disc); (r.status == 403) != (e.discount == 403) {
			t.Errorf("%s discount: got %d, want %d (%s)", role, r.status, e.discount, r.raw)
		}
		if r := o.f.do(t, "POST", "/pos/payments/"+uuidZero+"/void", s.token, map[string]any{"reason": "x"}); (r.status == 403) != (e.void == 403) {
			t.Errorf("%s void: got %d", role, r.status)
		}
	}
	// Pay only once: the first role allowed to write settles the bill, later ones see ALREADY_PAID, not 403.
	staffName, _ := o.f.addUser(t, "staff")
	staff := o.f.mustLogin(t, staffName)
	if r := o.post(t, staff.token, "/payments", map[string]any{"method": "transfer"}); r.status != 403 {
		t.Errorf("staff pay: %d", r.status)
	}
	cashierName, _ := o.f.addUser(t, "cashier")
	cashier := o.f.mustLogin(t, cashierName)
	if r := o.post(t, cashier.token, "/payments", map[string]any{"method": "transfer"}); r.status != 201 {
		t.Errorf("cashier pay: %d %s", r.status, r.raw)
	}
}

const uuidZero = "0198a000-0000-7000-8000-000000000000"

func TestCashAndTransferPayments(t *testing.T) {
	o := newOrderFixture(t)
	o.readyToPay(t)
	if b := o.sessionBill(t); b.Total != 877.5 || b.Remaining != 877.5 || b.Paid != 0 {
		t.Fatalf("bill before payment: %+v", b)
	}
	pay := func(body map[string]any) response { return o.post(t, o.admin.token, "/payments", body) }

	for name, tc := range map[string]struct {
		body   map[string]any
		status int
		code   string
	}{
		"bad method":      {map[string]any{"method": "card"}, 400, "VALIDATION_ERROR"},
		"partial":         {map[string]any{"method": "cash", "amount": 100}, 400, "PARTIAL_PAYMENT_NOT_SUPPORTED"},
		"short cash":      {map[string]any{"method": "cash", "received": 800}, 400, "INSUFFICIENT_CASH"},
		"fractional cash": {map[string]any{"method": "cash", "received": 900.001}, 400, "VALIDATION_ERROR"},
	} {
		if r := pay(tc.body); r.status != tc.status || r.env.code() != tc.code {
			t.Errorf("%s: got %d %s, want %d %s (%s)", name, r.status, r.env.code(), tc.status, tc.code, r.raw)
		}
	}

	r := pay(map[string]any{"method": "cash", "received": 1000})
	if r.status != 201 {
		t.Fatalf("cash: %d %s", r.status, r.raw)
	}
	p := decode[paymentBody](t, r)
	if p.Amount != 877.5 || p.Received == nil || *p.Received != 1000 || p.ChangeAmount != 122.5 || p.Status != "paid" {
		t.Errorf("cash payment: %+v", p)
	}
	if b := o.sessionBill(t); b.Paid != 877.5 || b.Remaining != 0 {
		t.Errorf("bill after payment: %+v", b)
	}
	if r := pay(map[string]any{"method": "transfer"}); r.status != 409 || r.env.code() != "ALREADY_PAID" {
		t.Errorf("pay twice: %d %s", r.status, r.raw)
	}
}

func TestPayingRequiresPaymentPending(t *testing.T) {
	o := newOrderFixture(t)
	o.mustPlace(t, line(o.pf.beer, 1))
	if r := o.post(t, o.admin.token, "/payments", map[string]any{"method": "transfer"}); r.status != 409 || r.env.code() != "SESSION_NOT_PENDING_PAYMENT" {
		t.Errorf("pay while active: %d %s", r.status, r.raw)
	}
	if r := o.post(t, o.admin.token, "/request-payment", nil); r.status != 200 {
		t.Fatalf("request: %d %s", r.status, r.raw)
	}
	if r := o.post(t, o.admin.token, "/request-payment", nil); r.status != 409 {
		t.Errorf("request twice: %d", r.status)
	}
	// Ordering is frozen while waiting for payment...
	if r := o.place(t, o.admin.token, line(o.pf.beer, 1)); r.status != 409 {
		t.Errorf("order while pending: %d", r.status)
	}
	// ...until the table goes back to active.
	if r := o.post(t, o.admin.token, "/resume", nil); r.status != 200 {
		t.Fatalf("resume: %d %s", r.status, r.raw)
	}
	if r := o.place(t, o.admin.token, line(o.pf.beer, 1)); r.status != 201 {
		t.Errorf("order after resume: %d %s", r.status, r.raw)
	}
	if r := o.post(t, o.admin.token, "/resume", nil); r.status != 409 {
		t.Errorf("resume an active session: %d", r.status)
	}
}

func TestDiscountRules(t *testing.T) {
	o := newOrderFixture(t)
	o.readyToPay(t)
	put := func(body map[string]any) response {
		return o.f.do(t, "PUT", "/pos/sessions/"+o.sess.ID+"/discount", o.admin.token, body)
	}
	for name, tc := range map[string]struct {
		body   map[string]any
		status int
		code   string
	}{
		"no reason":        {map[string]any{"kind": "percent", "value": 10, "reason": "  "}, 400, "VALIDATION_ERROR"},
		"over 100 pct":     {map[string]any{"kind": "percent", "value": 101, "reason": "x"}, 400, "VALIDATION_ERROR"},
		"fractional":       {map[string]any{"kind": "amount", "value": 10.005, "reason": "x"}, 400, "VALIDATION_ERROR"},
		"bigger than bill": {map[string]any{"kind": "amount", "value": 900, "reason": "x"}, 400, "DISCOUNT_TOO_LARGE"},
		"unknown kind":     {map[string]any{"kind": "coupon", "value": 5, "reason": "x"}, 400, "VALIDATION_ERROR"},
	} {
		if r := put(tc.body); r.status != tc.status || r.env.code() != tc.code {
			t.Errorf("%s: got %d %s, want %d %s (%s)", name, r.status, r.env.code(), tc.status, tc.code, r.raw)
		}
	}

	// 877.50 less 10% = 87.75 -> 789.75
	r := put(map[string]any{"kind": "percent", "value": 10, "reason": "birthday"})
	if r.status != 200 {
		t.Fatalf("percent discount: %d %s", r.status, r.raw)
	}
	if b := decode[billBody](t, r); b.Discount != 87.75 || b.Total != 789.75 || b.DiscountInfo == nil || b.DiscountInfo.Reason != "birthday" {
		t.Errorf("percent bill: %+v", b)
	}
	// A second discount replaces the first: only one per bill.
	if b := decode[billBody](t, put(map[string]any{"kind": "amount", "value": 77.5, "reason": "complaint"})); b.Discount != 77.5 || b.Total != 800 {
		t.Errorf("replaced bill: %+v", b)
	}

	if r := o.f.do(t, "DELETE", "/pos/sessions/"+o.sess.ID+"/discount", o.admin.token, nil); r.status != 200 || decode[billBody](t, r).Total != 877.5 {
		t.Errorf("remove discount: %d %s", r.status, r.raw)
	}
	if r := o.f.do(t, "DELETE", "/pos/sessions/"+o.sess.ID+"/discount", o.admin.token, nil); r.status != 404 || r.env.code() != "DISCOUNT_NOT_FOUND" {
		t.Errorf("remove twice: %d %s", r.status, r.raw)
	}

	// Once money has been taken the bill is frozen until the payment is voided.
	put(map[string]any{"kind": "percent", "value": 10, "reason": "birthday"})
	pay := decode[paymentBody](t, o.post(t, o.admin.token, "/payments", map[string]any{"method": "transfer", "reference": "SCB-1"}))
	if r := put(map[string]any{"kind": "percent", "value": 20, "reason": "again"}); r.status != 409 || r.env.code() != "SESSION_HAS_PAYMENTS" {
		t.Errorf("discount after payment: %d %s", r.status, r.raw)
	}
	if r := o.f.do(t, "POST", "/pos/payments/"+pay.ID+"/void", o.admin.token, map[string]any{"reason": "wrong amount"}); r.status != 200 {
		t.Fatalf("void: %d %s", r.status, r.raw)
	}
	if r := put(map[string]any{"kind": "percent", "value": 20, "reason": "again"}); r.status != 200 {
		t.Errorf("discount after void: %d %s", r.status, r.raw)
	}
}

func TestVoidPayment(t *testing.T) {
	o := newOrderFixture(t)
	o.readyToPay(t)
	pay := decode[paymentBody](t, o.post(t, o.admin.token, "/payments", map[string]any{"method": "transfer", "reference": " REF-9 "}))
	if pay.Reference != "REF-9" || pay.Received != nil {
		t.Errorf("transfer: %+v", pay)
	}
	void := func(id string, body map[string]any) response {
		return o.f.do(t, "POST", "/pos/payments/"+id+"/void", o.admin.token, body)
	}
	if r := void(pay.ID, map[string]any{"reason": " "}); r.status != 400 {
		t.Errorf("blank reason: %d", r.status)
	}
	if r := void(uuidZero, map[string]any{"reason": "x"}); r.status != 404 {
		t.Errorf("unknown payment: %d", r.status)
	}
	r := void(pay.ID, map[string]any{"reason": "customer paid cash instead"})
	if r.status != 200 {
		t.Fatalf("void: %d %s", r.status, r.raw)
	}
	if v := decode[paymentBody](t, r); v.Status != "voided" || v.VoidReason == nil || *v.VoidReason != "customer paid cash instead" {
		t.Errorf("voided: %+v", v)
	}
	if r := void(pay.ID, map[string]any{"reason": "again"}); r.status != 409 || r.env.code() != "PAYMENT_ALREADY_VOIDED" {
		t.Errorf("void twice: %d %s", r.status, r.raw)
	}
	if b := o.sessionBill(t); b.Paid != 0 || b.Remaining != 877.5 {
		t.Errorf("bill after void: %+v", b)
	}
	// The voided payment stays on record, and the table can be paid again.
	list := decode[[]paymentBody](t, o.f.do(t, "GET", "/pos/sessions/"+o.sess.ID+"/payments", o.admin.token, nil))
	if len(list) != 1 || list[0].Status != "voided" {
		t.Errorf("history: %+v", list)
	}
	if r := o.post(t, o.admin.token, "/payments", map[string]any{"method": "cash"}); r.status != 201 {
		t.Errorf("pay again: %d %s", r.status, r.raw)
	}
}

func TestPaidSessionIsFrozen(t *testing.T) {
	o := newOrderFixture(t)
	ord := o.mustPlace(t, line(o.pf.beer, 1))
	o.post(t, o.admin.token, "/request-payment", nil)
	o.post(t, o.admin.token, "/payments", map[string]any{"method": "transfer"})

	if r := o.f.do(t, "POST", "/pos/order-items/"+ord.Items[0].ID+"/cancel", o.admin.token, map[string]any{}); r.status != 409 || r.env.code() != "SESSION_HAS_PAYMENTS" {
		t.Errorf("cancel item after payment: %d %s", r.status, r.raw)
	}
	guests := map[string]any{"guests": []map[string]any{{"guest_type_id": o.pf.adult, "count": 5}}}
	if r := o.f.do(t, "PUT", "/pos/sessions/"+o.sess.ID+"/guests", o.admin.token, guests); r.status != 409 {
		t.Errorf("change guests after payment: %d %s", r.status, r.raw)
	}
	if r := o.post(t, o.admin.token, "/cancel", map[string]any{"reason": "x"}); r.status != 409 || r.env.code() != "SESSION_HAS_PAYMENTS" {
		t.Errorf("cancel session after payment: %d %s", r.status, r.raw)
	}
	if r := o.post(t, o.admin.token, "/resume", nil); r.status != 409 || r.env.code() != "SESSION_HAS_PAYMENTS" {
		t.Errorf("resume after payment: %d %s", r.status, r.raw)
	}
}

func TestCloseTableIssuesReceiptAndStartsCleaning(t *testing.T) {
	o := newOrderFixture(t)
	o.readyToPay(t)
	if r := o.post(t, o.admin.token, "/close", nil); r.status != 409 || r.env.code() != "BALANCE_DUE" {
		t.Fatalf("close unpaid: %d %s", r.status, r.raw)
	}
	if r := o.f.do(t, "GET", "/pos/sessions/"+o.sess.ID+"/receipt", o.admin.token, nil); r.status != 409 || r.env.code() != "SESSION_NOT_CLOSED" {
		t.Errorf("receipt before close: %d %s", r.status, r.raw)
	}

	o.f.do(t, "PUT", "/pos/sessions/"+o.sess.ID+"/discount", o.admin.token, map[string]any{"kind": "amount", "value": 77.5, "reason": "promo"})
	o.post(t, o.admin.token, "/payments", map[string]any{"method": "cash", "received": 1000})
	r := o.post(t, o.admin.token, "/close", nil)
	if r.status != 200 {
		t.Fatalf("close: %d %s", r.status, r.raw)
	}
	res := decode[struct {
		ReceiptNumber string    `json:"receipt_number"`
		ClosedAt      time.Time `json:"closed_at"`
	}](t, r)
	if !strings.HasPrefix(res.ReceiptNumber, "R-") || !strings.HasSuffix(res.ReceiptNumber, "-0001") {
		t.Errorf("receipt number: %s", res.ReceiptNumber)
	}
	if o.status(t, o.tables[0]) != "cleaning" {
		t.Errorf("table after close: %s", o.status(t, o.tables[0]))
	}
	if r := o.post(t, o.admin.token, "/close", nil); r.status != 409 || r.env.code() != "SESSION_NOT_OPEN" {
		t.Errorf("close twice: %d %s", r.status, r.raw)
	}
	if r := o.place(t, o.admin.token, line(o.pf.beer, 1)); r.status != 409 {
		t.Errorf("order after close: %d", r.status)
	}

	// The receipt is built from what was settled: later price or rate changes do not alter it.
	o.f.do(t, "PATCH", "/admin/settings/restaurant", o.admin.token, map[string]any{"service_charge_rate": 10, "vat_rate": 0})
	rc := decode[receiptBody](t, o.f.do(t, "GET", "/pos/sessions/"+o.sess.ID+"/receipt", o.admin.token, nil))
	if rc.ReceiptNumber != res.ReceiptNumber || rc.TableCode != "T1" || rc.RestaurantName != "Test Restaurant" || rc.BranchName != "Test Branch" || rc.ClosedBy == "" {
		t.Errorf("receipt header: %+v", rc)
	}
	if rc.Bill.Subtotal != 877.5 || rc.Bill.Discount != 77.5 || rc.Bill.Total != 800 || rc.Bill.ServiceCharge != 0 || rc.Bill.Remaining != 0 {
		t.Errorf("receipt bill: %+v", rc.Bill)
	}
	if len(rc.Payments) != 1 || rc.Payments[0].ChangeAmount != 200 {
		t.Errorf("receipt payments: %+v", rc.Payments)
	}
	if b := o.sessionBill(t); b.Total != 800 { // the bill endpoint also returns the settled snapshot
		t.Errorf("bill after close: %+v", b)
	}

	// Staff mark the table ready, and the next session gets the next receipt number.
	o.f.do(t, "POST", "/pos/tables/"+o.tables[0]+"/ready", o.admin.token, nil)
	o2 := orderFixture{posFixture: o.posFixture, sess: o.mustOpen(t, o.tables[0])}
	o2.mustPlace(t, line(o.pf.water, 1))
	o2.post(t, o.admin.token, "/request-payment", nil)
	o2.f.do(t, "PATCH", "/admin/settings/restaurant", o.admin.token, map[string]any{"service_charge_rate": 0})
	o2.post(t, o.admin.token, "/payments", map[string]any{"method": "transfer"})
	if got := decode[struct {
		ReceiptNumber string `json:"receipt_number"`
	}](t, o2.post(t, o.admin.token, "/close", nil)); !strings.HasSuffix(got.ReceiptNumber, "-0002") {
		t.Errorf("second receipt: %s", got.ReceiptNumber)
	}
}

func TestCloseSkipsCleaningWhenNotRequired(t *testing.T) {
	o := newOrderFixture(t)
	o.f.do(t, "PATCH", "/admin/settings/restaurant", o.admin.token, map[string]any{"require_cleaning": false})
	o.readyToPay(t)
	o.post(t, o.admin.token, "/payments", map[string]any{"method": "transfer"})
	if r := o.post(t, o.admin.token, "/close", nil); r.status != 200 {
		t.Fatalf("close: %d %s", r.status, r.raw)
	}
	if s := o.status(t, o.tables[0]); s != "available" {
		t.Errorf("table after close: %s", s)
	}
}

func TestFreeBillCanBeClosedWithoutPayment(t *testing.T) {
	o := newOrderFixture(t)
	o.f.do(t, "PATCH", "/admin/packages/"+o.pf.pkg, o.admin.token, map[string]any{"price": 0})
	free := o.mustOpen(t, o.tables[1])
	if r := o.f.do(t, "POST", "/pos/sessions/"+free.ID+"/close", o.admin.token, nil); r.status != 200 {
		t.Errorf("close free bill: %d %s", r.status, r.raw)
	}
}

func TestPaymentsAreScopedAndAudited(t *testing.T) {
	o := newOrderFixture(t)
	o.readyToPay(t)
	o.f.do(t, "PUT", "/pos/sessions/"+o.sess.ID+"/discount", o.admin.token, map[string]any{"kind": "percent", "value": 5, "reason": "r"})
	pay := decode[paymentBody](t, o.post(t, o.admin.token, "/payments", map[string]any{"method": "transfer"}))
	o.f.do(t, "POST", "/pos/payments/"+pay.ID+"/void", o.admin.token, map[string]any{"reason": "oops"})
	o.post(t, o.admin.token, "/payments", map[string]any{"method": "transfer"})
	o.post(t, o.admin.token, "/close", nil)

	other := newFixture(t)
	name, _ := other.addUser(t, "owner")
	s := other.mustLogin(t, name)
	for _, tc := range []struct{ method, path string }{
		{"GET", "/pos/sessions/" + o.sess.ID + "/payments"},
		{"GET", "/pos/sessions/" + o.sess.ID + "/receipt"},
		{"POST", "/pos/sessions/" + o.sess.ID + "/close"},
		{"POST", "/pos/payments/" + pay.ID + "/void"},
	} {
		var body any
		if strings.HasSuffix(tc.path, "/void") {
			body = map[string]any{"reason": "x"}
		}
		if r := other.do(t, tc.method, tc.path, s.token, body); r.status != 404 {
			t.Errorf("%s %s from another restaurant: %d %s", tc.method, tc.path, r.status, r.raw)
		}
	}

	var actions []string
	must(t, o.f.db.Raw(`SELECT action FROM audit_logs WHERE restaurant_id = ? AND (action LIKE 'payment.%' OR action LIKE 'discount.%' OR action IN ('session.request_payment', 'session.close')) ORDER BY created_at`,
		o.f.restaurantID).Scan(&actions).Error)
	want := "session.request_payment,discount.set,payment.create,payment.void,payment.create,session.close"
	if got := strings.Join(actions, ","); got != want {
		t.Errorf("audit actions: %s\nwant %s", got, want)
	}
}
