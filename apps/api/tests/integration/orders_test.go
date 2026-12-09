//go:build integration

package integration

import (
	"strings"
	"testing"

	"github.com/google/uuid"
)

type orderItemBody struct {
	ID           string  `json:"id"`
	Name         string  `json:"name"`
	PricingType  string  `json:"pricing_type"`
	UnitPrice    float64 `json:"unit_price"`
	Quantity     int     `json:"quantity"`
	LineTotal    float64 `json:"line_total"`
	Status       string  `json:"status"`
	CancelReason *string `json:"cancel_reason"`
}

type orderBody struct {
	ID          string          `json:"id"`
	OrderNumber string          `json:"order_number"`
	Status      string          `json:"status"`
	Items       []orderItemBody `json:"items"`
}

// orderFixture is a POS fixture with a session at table 0 and the package including water but not beer.
type orderFixture struct {
	posFixture
	sess sessionBody
}

func newOrderFixture(t *testing.T) orderFixture {
	t.Helper()
	px := newPOS(t, 2)
	r := px.f.do(t, "PUT", "/admin/packages/"+px.pf.pkg+"/items", px.admin.token, map[string]any{"item_ids": []string{px.pf.water}})
	if r.status != 200 {
		t.Fatalf("set package items: %d %s", r.status, r.raw)
	}
	return orderFixture{posFixture: px, sess: px.mustOpen(t, px.tables[0])}
}

func (o orderFixture) place(t *testing.T, token string, items ...map[string]any) response {
	t.Helper()
	return o.f.do(t, "POST", "/pos/sessions/"+o.sess.ID+"/orders", token, map[string]any{"items": items})
}

func (o orderFixture) mustPlace(t *testing.T, items ...map[string]any) orderBody {
	t.Helper()
	r := o.place(t, o.admin.token, items...)
	if r.status != 201 {
		t.Fatalf("place order: %d %s", r.status, r.raw)
	}
	return decode[orderBody](t, r)
}

func line(item string, qty int) map[string]any {
	return map[string]any{"menu_item_id": item, "quantity": qty}
}

func (o orderFixture) bill(t *testing.T) quoteBody {
	t.Helper()
	r := o.f.do(t, "GET", "/pos/sessions/"+o.sess.ID+"/bill", o.admin.token, nil)
	if r.status != 200 {
		t.Fatalf("bill: %d %s", r.status, r.raw)
	}
	return decode[quoteBody](t, r)
}

func TestOrderPermissionMatrix(t *testing.T) {
	o := newOrderFixture(t)
	type expect struct{ read, write, bill int }
	want := map[string]expect{
		"owner": {200, 201, 200}, "admin": {200, 201, 200}, "manager": {200, 201, 200},
		"cashier": {200, 201, 200}, "staff": {200, 201, 200}, "kitchen": {200, 201, 403},
	}
	for role, e := range want {
		name, _ := o.f.addUser(t, role)
		s := o.f.mustLogin(t, name)
		if r := o.f.do(t, "GET", "/pos/sessions/"+o.sess.ID+"/orders", s.token, nil); r.status != e.read {
			t.Errorf("%s list: got %d, want %d", role, r.status, e.read)
		}
		if r := o.place(t, s.token, line(o.pf.water, 1)); r.status != e.write {
			t.Errorf("%s place: got %d, want %d (%s)", role, r.status, e.write, r.raw)
		}
		if r := o.f.do(t, "GET", "/pos/sessions/"+o.sess.ID+"/bill", s.token, nil); r.status != e.bill {
			t.Errorf("%s bill: got %d, want %d", role, r.status, e.bill)
		}
	}
	if r := o.f.do(t, "GET", "/pos/sessions/"+o.sess.ID+"/orders", "", nil); r.status != 401 {
		t.Errorf("anonymous: %d", r.status)
	}
}

func TestPlaceOrderRulesAndSnapshot(t *testing.T) {
	o := newOrderFixture(t)
	cat := o.f.newCategory(t, o.admin.token, "Other")
	outside := o.f.newItem(t, o.admin.token, map[string]any{"category_id": cat.ID, "name": "Outside"}).ID
	off := o.f.newItem(t, o.admin.token, map[string]any{"category_id": cat.ID, "name": "Off", "pricing_type": "extra", "price": 10}).ID
	o.f.do(t, "PATCH", "/admin/menu-items/"+off, o.admin.token, map[string]any{"is_active": false})

	for name, tc := range map[string]struct {
		items  []map[string]any
		status int
		code   string
	}{
		"not in package": {[]map[string]any{line(outside, 1)}, 400, "ITEM_NOT_IN_PACKAGE"},
		"inactive item":  {[]map[string]any{line(off, 1)}, 400, "INVALID_ITEM"},
		"unknown item":   {[]map[string]any{line(uuid.NewString(), 1)}, 400, "INVALID_ITEM"},
		"zero quantity":  {[]map[string]any{line(o.pf.beer, 0)}, 400, "VALIDATION_ERROR"},
		"huge quantity":  {[]map[string]any{line(o.pf.beer, 100)}, 400, "VALIDATION_ERROR"},
		"no items":       {[]map[string]any{}, 400, "VALIDATION_ERROR"},
	} {
		r := o.place(t, o.admin.token, tc.items...)
		if r.status != tc.status || r.env.code() != tc.code {
			t.Errorf("%s: got %d %s, want %d %s (%s)", name, r.status, r.env.code(), tc.status, tc.code, r.raw)
		}
	}
	// A rejected order leaves nothing behind.
	if list := decode[[]orderBody](t, o.f.do(t, "GET", "/pos/sessions/"+o.sess.ID+"/orders", o.admin.token, nil)); len(list) != 0 {
		t.Errorf("rejected orders were stored: %+v", list)
	}

	first := o.mustPlace(t, line(o.pf.water, 2), line(o.pf.beer, 3))
	if !strings.HasPrefix(first.OrderNumber, "O-") || !strings.HasSuffix(first.OrderNumber, "-0001") || first.Status != "pending" || len(first.Items) != 2 {
		t.Fatalf("order: %+v", first)
	}
	byName := map[string]orderItemBody{}
	for _, it := range first.Items {
		byName[it.Name] = it
	}
	if beer := byName["เบียร์"]; beer.UnitPrice != 65 || beer.LineTotal != 195 || beer.PricingType != "extra" {
		t.Errorf("beer: %+v", beer)
	}
	if water := byName["น้ำ"]; water.UnitPrice != 0 || water.LineTotal != 0 {
		t.Errorf("water: %+v", water)
	}
	if second := o.mustPlace(t, line(o.pf.beer, 1)); !strings.HasSuffix(second.OrderNumber, "-0002") {
		t.Errorf("second number: %s", second.OrderNumber)
	}

	// Later price edits do not touch an order that was already placed.
	o.f.do(t, "PATCH", "/admin/menu-items/"+o.pf.beer, o.admin.token, map[string]any{"price": 500})
	list := decode[[]orderBody](t, o.f.do(t, "GET", "/pos/sessions/"+o.sess.ID+"/orders", o.admin.token, nil))
	for _, it := range list[0].Items {
		if it.Name == "เบียร์" && it.UnitPrice != 65 {
			t.Errorf("snapshot changed: %+v", it)
		}
	}
}

func TestOrderingIsBlockedWhenExpiredOrClosed(t *testing.T) {
	o := newOrderFixture(t)
	staffName, _ := o.f.addUser(t, "staff")
	staff := o.f.mustLogin(t, staffName)
	mgrName, _ := o.f.addUser(t, "manager")
	mgr := o.f.mustLogin(t, mgrName)

	must(t, o.f.db.Exec(`UPDATE dining_sessions SET expires_at = NOW() - interval '1 minute' WHERE id = ?`, o.sess.ID).Error)
	if r := o.place(t, staff.token, line(o.pf.beer, 1)); r.status != 409 || r.env.code() != "SESSION_EXPIRED" {
		t.Errorf("staff after expiry: %d %s", r.status, r.raw)
	}
	if r := o.place(t, mgr.token, line(o.pf.beer, 1)); r.status != 201 {
		t.Errorf("manager after expiry: %d %s", r.status, r.raw)
	}

	must(t, o.f.db.Exec(`UPDATE dining_sessions SET status = 'payment_pending' WHERE id = ?`, o.sess.ID).Error)
	if r := o.place(t, mgr.token, line(o.pf.beer, 1)); r.status != 409 || r.env.code() != "SESSION_NOT_ACTIVE" {
		t.Errorf("payment pending: %d %s", r.status, r.raw)
	}
	missing := uuid.NewString()
	if r := o.f.do(t, "POST", "/pos/sessions/"+missing+"/orders", o.admin.token, map[string]any{"items": []map[string]any{line(o.pf.beer, 1)}}); r.status != 404 {
		t.Errorf("unknown session: %d", r.status)
	}
}

func TestItemStatusFlowAndOrderStatus(t *testing.T) {
	o := newOrderFixture(t)
	ord := o.mustPlace(t, line(o.pf.water, 1), line(o.pf.beer, 1))
	a, b := ord.Items[0].ID, ord.Items[1].ID
	set := func(id, status string) response {
		return o.f.do(t, "PATCH", "/pos/order-items/"+id+"/status", o.admin.token, map[string]any{"status": status})
	}

	if r := set(a, "served"); r.status != 409 || r.env.code() != "INVALID_TRANSITION" {
		t.Errorf("skip preparing: %d %s", r.status, r.raw)
	}
	if r := set(a, "pending"); r.status != 400 {
		t.Errorf("bad status: %d", r.status)
	}
	if got := decode[orderBody](t, set(a, "preparing")); got.Status != "preparing" {
		t.Errorf("after first start: %s", got.Status)
	}
	set(a, "served")
	list := decode[[]orderBody](t, o.f.do(t, "GET", "/pos/sessions/"+o.sess.ID+"/orders", o.admin.token, nil))
	if list[0].Status != "preparing" { // one served, one still pending
		t.Errorf("mixed order status: %s", list[0].Status)
	}
	set(b, "preparing")
	if got := decode[orderBody](t, set(b, "served")); got.Status != "served" {
		t.Errorf("all served: %s", got.Status)
	}
	if r := set(b, "served"); r.status != 409 {
		t.Errorf("serve twice: %d", r.status)
	}
}

func TestCancelOrderItem(t *testing.T) {
	o := newOrderFixture(t)
	ord := o.mustPlace(t, line(o.pf.beer, 2), line(o.pf.beer, 1), line(o.pf.water, 1))
	staffName, _ := o.f.addUser(t, "staff")
	staff := o.f.mustLogin(t, staffName)
	cancel := func(token, id string, body map[string]any) response {
		return o.f.do(t, "POST", "/pos/order-items/"+id+"/cancel", token, body)
	}

	// Anyone who can order may cancel a pending item, no reason needed.
	r := cancel(staff.token, ord.Items[0].ID, map[string]any{})
	if r.status != 200 {
		t.Fatalf("cancel pending: %d %s", r.status, r.raw)
	}
	if r := cancel(staff.token, ord.Items[0].ID, map[string]any{}); r.status != 409 || r.env.code() != "ITEM_ALREADY_CANCELLED" {
		t.Errorf("cancel twice: %d %s", r.status, r.raw)
	}

	// Once preparing it needs orders.cancel and a reason.
	o.f.do(t, "PATCH", "/pos/order-items/"+ord.Items[1].ID+"/status", o.admin.token, map[string]any{"status": "preparing"})
	if r := cancel(staff.token, ord.Items[1].ID, map[string]any{"reason": "customer left"}); r.status != 403 {
		t.Errorf("staff cancel started: %d %s", r.status, r.raw)
	}
	if r := cancel(o.admin.token, ord.Items[1].ID, map[string]any{}); r.status != 400 {
		t.Errorf("no reason: %d %s", r.status, r.raw)
	}
	got := decode[orderBody](t, cancel(o.admin.token, ord.Items[1].ID, map[string]any{"reason": "customer left"}))
	if got.Items[1].Status != "cancelled" || got.Items[1].CancelReason == nil || *got.Items[1].CancelReason != "customer left" {
		t.Errorf("cancelled item: %+v", got.Items[1])
	}
	if got.Status != "pending" { // the water is still pending
		t.Errorf("order status: %s", got.Status)
	}
	if r := cancel(o.admin.token, uuid.NewString(), map[string]any{}); r.status != 404 {
		t.Errorf("unknown item: %d", r.status)
	}
	if got := decode[orderBody](t, cancel(o.admin.token, ord.Items[2].ID, map[string]any{})); got.Status != "cancelled" {
		t.Errorf("all cancelled: %s", got.Status)
	}
}

func TestBillFollowsOrders(t *testing.T) {
	o := newOrderFixture(t)
	// 2 adults at 299 + 1 child at 50% = 747.50 before any extras.
	if b := o.bill(t); b.Subtotal != 747.5 || b.Total != 747.5 || len(b.Lines) != 2 {
		t.Fatalf("empty bill: %+v", b)
	}

	first := o.mustPlace(t, line(o.pf.beer, 2), line(o.pf.water, 3))
	o.mustPlace(t, line(o.pf.beer, 1))
	b := o.bill(t)
	// Included water is free; both beer orders merge into one line of 3 x 65.
	if b.Subtotal != 942.5 || b.Total != 942.5 || len(b.Lines) != 3 {
		t.Fatalf("bill with beer: %+v", b)
	}
	if last := b.Lines[2]; last.Kind != "extra" || last.Quantity != 3 || last.Amount != 195 {
		t.Errorf("extra line: %+v", last)
	}

	// Raising the menu price afterwards does not change what was ordered.
	o.f.do(t, "PATCH", "/admin/menu-items/"+o.pf.beer, o.admin.token, map[string]any{"price": 500})
	if b := o.bill(t); b.Subtotal != 942.5 {
		t.Errorf("bill after price edit: %v", b.Subtotal)
	}

	// Cancelled items drop off the bill.
	o.f.do(t, "POST", "/pos/order-items/"+first.Items[0].ID+"/cancel", o.admin.token, map[string]any{})
	if b := o.bill(t); b.Subtotal != 812.5 {
		t.Errorf("bill after cancel: %v", b.Subtotal)
	}

	// Service charge and baht rounding come from the restaurant settings: 812.50 + 81.25 = 893.75 -> 894.
	o.f.do(t, "PATCH", "/admin/settings/restaurant", o.admin.token, map[string]any{"service_charge_rate": 10, "rounding_mode": "baht"})
	b = o.bill(t)
	if b.ServiceCharge != 81.25 || b.Total != 894 || b.RoundingAdjustment != 0.25 {
		t.Errorf("bill with settings: %+v", b)
	}
}

func TestSessionWithOrdersCannotBeCancelled(t *testing.T) {
	o := newOrderFixture(t)
	ord := o.mustPlace(t, line(o.pf.beer, 1))
	if r := o.f.do(t, "POST", "/pos/sessions/"+o.sess.ID+"/cancel", o.admin.token, map[string]any{"reason": "oops"}); r.status != 409 || r.env.code() != "SESSION_HAS_ORDERS" {
		t.Fatalf("cancel with orders: %d %s", r.status, r.raw)
	}
	o.f.do(t, "POST", "/pos/order-items/"+ord.Items[0].ID+"/cancel", o.admin.token, map[string]any{})
	if r := o.f.do(t, "POST", "/pos/sessions/"+o.sess.ID+"/cancel", o.admin.token, map[string]any{"reason": "oops"}); r.status != 200 {
		t.Errorf("cancel after clearing orders: %d %s", r.status, r.raw)
	}
	// A closed session accepts no more item changes.
	if r := o.f.do(t, "POST", "/pos/order-items/"+ord.Items[0].ID+"/cancel", o.admin.token, map[string]any{}); r.status != 409 {
		t.Errorf("cancel on closed session: %d %s", r.status, r.raw)
	}
}

func TestOrdersAreScopedAndAudited(t *testing.T) {
	o := newOrderFixture(t)
	ord := o.mustPlace(t, line(o.pf.beer, 1))
	o.f.do(t, "PATCH", "/pos/order-items/"+ord.Items[0].ID+"/status", o.admin.token, map[string]any{"status": "preparing"})
	o.f.do(t, "POST", "/pos/order-items/"+ord.Items[0].ID+"/cancel", o.admin.token, map[string]any{"reason": "x"})

	other := newFixture(t)
	name, _ := other.addUser(t, "owner")
	s := other.mustLogin(t, name)
	for _, tc := range []struct{ method, path string }{
		{"GET", "/pos/sessions/" + o.sess.ID + "/orders"},
		{"GET", "/pos/sessions/" + o.sess.ID + "/bill"},
		{"POST", "/pos/order-items/" + ord.Items[0].ID + "/cancel"},
	} {
		var body any
		if tc.method == "POST" {
			body = map[string]any{"reason": "x"}
		}
		if r := other.do(t, tc.method, tc.path, s.token, body); r.status != 404 {
			t.Errorf("%s %s from another restaurant: %d %s", tc.method, tc.path, r.status, r.raw)
		}
	}

	var actions []string
	must(t, o.f.db.Raw(`SELECT action FROM audit_logs WHERE restaurant_id = ? AND action LIKE 'order.%' ORDER BY created_at`, o.f.restaurantID).Scan(&actions).Error)
	if got := strings.Join(actions, ","); got != "order.create,order.item.status,order.item.cancel" {
		t.Errorf("audit actions: %s", got)
	}
}
