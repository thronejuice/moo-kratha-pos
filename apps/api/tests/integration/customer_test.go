//go:build integration

package integration

import (
	"strings"
	"testing"
	"time"
)

type qrBody struct {
	TableID string `json:"table_id"`
	Code    string `json:"code"`
	Token   string `json:"token"`
	Path    string `json:"path"`
}

type customerSessionBody struct {
	TableCode   string `json:"table_code"`
	PackageName string `json:"package_name"`
	GuestTotal  int    `json:"guest_total"`
	Timer       struct {
		Status           string `json:"status"`
		RemainingSeconds int64  `json:"remaining_seconds"`
	} `json:"timer"`
}

type resolveBody struct {
	Token   string              `json:"token"`
	Session customerSessionBody `json:"session"`
}

type customerFixture struct {
	orderFixture
	qr qrBody
}

func newCustomerFixture(t *testing.T) customerFixture {
	t.Helper()
	o := newOrderFixture(t)
	r := o.f.do(t, "GET", "/admin/tables/"+o.tables[0]+"/qr", o.admin.token, nil)
	if r.status != 200 {
		t.Fatalf("qr: %d %s", r.status, r.raw)
	}
	return customerFixture{orderFixture: o, qr: decode[qrBody](t, r)}
}

func (c customerFixture) resolve(t *testing.T, token string) response {
	t.Helper()
	return c.f.do(t, "POST", "/customer/resolve", "", map[string]any{"token": token})
}

func (c customerFixture) mustResolve(t *testing.T) resolveBody {
	t.Helper()
	r := c.resolve(t, c.qr.Token)
	if r.status != 200 {
		t.Fatalf("resolve: %d %s", r.status, r.raw)
	}
	return decode[resolveBody](t, r)
}

func TestQRTokenIsCreatedOnceAndRotated(t *testing.T) {
	c := newCustomerFixture(t)
	if len(c.qr.Token) != 32 || c.qr.Path != "/t/"+c.qr.Token || c.qr.Code != "T1" {
		t.Fatalf("unexpected qr: %+v", c.qr)
	}
	again := decode[qrBody](t, c.f.do(t, "GET", "/admin/tables/"+c.tables[0]+"/qr", c.admin.token, nil))
	if again.Token != c.qr.Token {
		t.Fatal("GET must keep the existing token")
	}
	r := c.f.do(t, "POST", "/admin/tables/"+c.tables[0]+"/qr/rotate", c.admin.token, nil)
	if r.status != 200 {
		t.Fatalf("rotate: %d %s", r.status, r.raw)
	}
	rotated := decode[qrBody](t, r)
	if rotated.Token == c.qr.Token {
		t.Fatal("rotate must change the token")
	}
	if r := c.resolve(t, c.qr.Token); r.status != 404 || r.env.code() != "QR_NOT_FOUND" {
		t.Errorf("old token after rotate: %d %s", r.status, r.raw)
	}
	if r := c.resolve(t, rotated.Token); r.status != 200 {
		t.Errorf("new token: %d %s", r.status, r.raw)
	}
	var n int64
	must(t, c.f.db.Raw(`SELECT COUNT(*) FROM audit_logs WHERE action IN ('table.qr.create','table.qr.rotate')`).Scan(&n).Error)
	if n != 2 {
		t.Errorf("want create + rotate audited, got %d", n)
	}
}

func TestQRStaffPermissions(t *testing.T) {
	c := newCustomerFixture(t)
	for role, want := range map[string]int{"manager": 200, "cashier": 403, "staff": 403, "kitchen": 403} {
		name, _ := c.f.addUser(t, role)
		s := c.f.mustLogin(t, name)
		if r := c.f.do(t, "GET", "/admin/tables/"+c.tables[0]+"/qr", s.token, nil); r.status != want {
			t.Errorf("%s: got %d, want %d", role, r.status, want)
		}
	}
	if r := c.f.do(t, "GET", "/admin/tables/"+c.tables[0]+"/qr", "", nil); r.status != 401 {
		t.Errorf("anonymous: %d", r.status)
	}
}

func TestResolveGivesASessionView(t *testing.T) {
	c := newCustomerFixture(t)
	res := c.mustResolve(t)
	if res.Token == "" || res.Session.TableCode != "T1" || res.Session.GuestTotal != 3 || res.Session.Timer.Status != "occupied" {
		t.Fatalf("unexpected resolve: %+v", res)
	}
	if res.Session.Timer.RemainingSeconds <= 0 {
		t.Errorf("want time left, got %d", res.Session.Timer.RemainingSeconds)
	}
	r := c.f.do(t, "GET", "/customer/session", res.Token, nil)
	if r.status != 200 || decode[customerSessionBody](t, r).PackageName == "" {
		t.Errorf("session: %d %s", r.status, r.raw)
	}
}

func TestResolveRejectsBadAndUnusableCodes(t *testing.T) {
	c := newCustomerFixture(t)
	for name, tok := range map[string]string{
		"not hex":    strings.Repeat("z", 32),
		"too short":  "abc",
		"unknown":    strings.Repeat("a", 32),
		"upper case": strings.ToUpper(c.qr.Token),
	} {
		if r := c.resolve(t, tok); r.status != 404 || r.env.code() != "QR_NOT_FOUND" {
			t.Errorf("%s: %d %s", name, r.status, r.raw)
		}
	}
	if r := c.f.do(t, "POST", "/customer/resolve", "", map[string]any{}); r.status != 400 {
		t.Errorf("missing token: %d", r.status)
	}

	must(t, c.f.db.Exec(`UPDATE dining_sessions SET status = 'payment_pending' WHERE id = ?`, c.sess.ID).Error)
	if r := c.resolve(t, c.qr.Token); r.status != 409 || r.env.code() != "SESSION_NOT_ACTIVE" {
		t.Errorf("payment pending: %d %s", r.status, r.raw)
	}
	must(t, c.f.db.Exec(`UPDATE dining_sessions SET status = 'cancelled' WHERE id = ?`, c.sess.ID).Error)
	if r := c.resolve(t, c.qr.Token); r.status != 409 || r.env.code() != "NO_ACTIVE_SESSION" {
		t.Errorf("no session: %d %s", r.status, r.raw)
	}
}

func TestDisabledTableCodeStopsWorking(t *testing.T) {
	c := newCustomerFixture(t)
	must(t, c.f.db.Exec(`UPDATE tables SET is_active = false WHERE id = ?`, c.tables[0]).Error)
	if r := c.resolve(t, c.qr.Token); r.status != 404 {
		t.Errorf("disabled table: %d %s", r.status, r.raw)
	}
}

func TestCustomerTokenIsBoundToItsSession(t *testing.T) {
	c := newCustomerFixture(t)
	res := c.mustResolve(t)
	for _, path := range []string{"/customer/session", "/customer/menu", "/customer/orders"} {
		if r := c.f.do(t, "GET", path, res.Token, nil); r.status != 200 {
			t.Errorf("%s: %d %s", path, r.status, r.raw)
		}
		if r := c.f.do(t, "GET", path, "", nil); r.status != 401 {
			t.Errorf("%s without token: %d", path, r.status)
		}
		if r := c.f.do(t, "GET", path, "garbage", nil); r.status != 401 {
			t.Errorf("%s bad token: %d", path, r.status)
		}
		// a staff access token is not a customer token
		if r := c.f.do(t, "GET", path, c.admin.token, nil); r.status != 401 {
			t.Errorf("%s with staff token: %d", path, r.status)
		}
	}
	// a customer token is not a staff token either
	if r := c.f.do(t, "GET", "/pos/tables", res.Token, nil); r.status != 401 {
		t.Errorf("customer token on staff API: %d", r.status)
	}

	// payment pending: the guest can still look; closed: the token is dead
	must(t, c.f.db.Exec(`UPDATE dining_sessions SET status = 'payment_pending' WHERE id = ?`, c.sess.ID).Error)
	if r := c.f.do(t, "GET", "/customer/orders", res.Token, nil); r.status != 200 {
		t.Errorf("payment pending read: %d", r.status)
	}
	must(t, c.f.db.Exec(`UPDATE dining_sessions SET status = 'completed', closed_at = ? WHERE id = ?`, time.Now(), c.sess.ID).Error)
	if r := c.f.do(t, "GET", "/customer/orders", res.Token, nil); r.status != 401 || r.env.code() != "SESSION_ENDED" {
		t.Errorf("after close: %d %s", r.status, r.raw)
	}
	// a new party at the same table gets a fresh session; the old token must not reach it
	second := c.f.do(t, "POST", "/pos/tables/"+c.tables[0]+"/open", c.admin.token, c.openBody())
	if second.status != 201 && second.status != 409 {
		t.Fatalf("reopen: %d %s", second.status, second.raw)
	}
	if r := c.f.do(t, "GET", "/customer/orders", res.Token, nil); r.status != 401 {
		t.Errorf("old token on a later session: %d", r.status)
	}
}

type menuCatBody struct {
	Name  string `json:"name"`
	Items []struct {
		ID          string  `json:"id"`
		Name        string  `json:"name"`
		PricingType string  `json:"pricing_type"`
		Price       float64 `json:"price"`
	} `json:"items"`
}

func TestCustomerMenuShowsPackageAndExtrasOnly(t *testing.T) {
	c := newCustomerFixture(t)
	cat := c.f.newCategory(t, c.admin.token, "Empty")
	outside := c.f.newItem(t, c.admin.token, map[string]any{"category_id": cat.ID, "name": "Outside"}).ID
	off := c.f.newItem(t, c.admin.token, map[string]any{"category_id": cat.ID, "name": "Off", "pricing_type": "extra", "price": 10}).ID
	c.f.do(t, "PATCH", "/admin/menu-items/"+off, c.admin.token, map[string]any{"is_active": false})

	res := c.mustResolve(t)
	r := c.f.do(t, "GET", "/customer/menu", res.Token, nil)
	if r.status != 200 {
		t.Fatalf("menu: %d %s", r.status, r.raw)
	}
	cats := decode[[]menuCatBody](t, r)
	seen := map[string]float64{}
	types := map[string]string{}
	for _, cc := range cats {
		if cc.Name == "Empty" {
			t.Error("a category with nothing orderable must be hidden")
		}
		for _, it := range cc.Items {
			seen[it.ID] = it.Price
			types[it.ID] = it.PricingType
		}
	}
	if _, ok := seen[outside]; ok {
		t.Error("an included item outside the package must be hidden")
	}
	if _, ok := seen[off]; ok {
		t.Error("an inactive item must be hidden")
	}
	if p, ok := seen[c.pf.water]; !ok || p != 0 || types[c.pf.water] != "included" {
		t.Errorf("package item must show as included at 0, got %v %v", p, ok)
	}
	if p, ok := seen[c.pf.beer]; !ok || p <= 0 || types[c.pf.beer] != "extra" {
		t.Errorf("extra item must show its price, got %v %v", p, ok)
	}
}

func TestCustomerSeesTableOrdersWithoutStaffDetails(t *testing.T) {
	c := newCustomerFixture(t)
	res := c.mustResolve(t)
	if r := c.f.do(t, "GET", "/customer/orders", res.Token, nil); r.status != 200 || strings.TrimSpace(string(r.env.Data)) != "[]" {
		t.Fatalf("empty history: %d %s", r.status, r.raw)
	}
	c.mustPlace(t, line(c.pf.water, 2), line(c.pf.beer, 1))
	r := c.f.do(t, "GET", "/customer/orders", res.Token, nil)
	if r.status != 200 {
		t.Fatalf("orders: %d %s", r.status, r.raw)
	}
	for _, leak := range []string{"created_by", "cancelled_by", "cancel_reason", "restaurant_id", "branch_id"} {
		if strings.Contains(string(r.env.Data), leak) {
			t.Errorf("response leaks %s: %s", leak, r.raw)
		}
	}
	got := decode[[]struct {
		OrderNumber string `json:"order_number"`
		Source      string `json:"source"`
		Items       []struct {
			Name     string `json:"name"`
			Quantity int    `json:"quantity"`
			Status   string `json:"status"`
		} `json:"items"`
	}](t, r)
	if len(got) != 1 || !strings.HasPrefix(got[0].OrderNumber, "O-") || got[0].Source != "pos" || len(got[0].Items) != 2 || got[0].Items[0].Status != "pending" {
		t.Errorf("unexpected orders: %+v", got)
	}
}

func TestResolveIsRateLimited(t *testing.T) {
	c := newCustomerFixture(t)
	limited := false
	for range 80 {
		if r := c.resolve(t, strings.Repeat("a", 32)); r.status == 429 {
			limited = true
			break
		}
	}
	if !limited {
		t.Error("expected a 429 after a burst of resolve calls")
	}
}
