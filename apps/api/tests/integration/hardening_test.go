//go:build integration

package integration

import "testing"

func TestStaffOrderRetryWithTheSameKeyOrdersOnce(t *testing.T) {
	o := newOrderFixture(t)
	url := "/pos/sessions/" + o.sess.ID + "/orders"
	send := func(key string, qty int) response {
		return o.f.doWithHeaders(t, "POST", url, o.admin.token, map[string]string{"Idempotency-Key": key},
			map[string]any{"items": []map[string]any{line(o.pf.beer, qty)}})
	}
	first := send(uuidZero, 2)
	again := send(uuidZero, 2)
	if first.status != 201 || again.status != 200 || decode[orderBody](t, first).ID != decode[orderBody](t, again).ID {
		t.Fatalf("retry: %d %s then %d %s", first.status, first.raw, again.status, again.raw)
	}
	if r := send(uuidZero, 3); r.status != 422 || r.env.code() != "IDEMPOTENCY_KEY_REUSED" {
		t.Errorf("same key, other basket: %d %s", r.status, r.raw)
	}
	if r := send("not-a-uuid", 1); r.status != 400 {
		t.Errorf("bad key: %d", r.status)
	}
	if b := o.bill(t); b.Subtotal != 747.5+130 {
		t.Errorf("billed twice: %+v", b)
	}
}

func TestGuestSubmitsAreRateLimitedPerTable(t *testing.T) {
	c := newCustomerFixture(t)
	token := c.mustResolve(t).Token
	// refused for the missing key, but still counted: the limit runs before the handler
	for i := 1; i <= 21; i++ {
		r := c.f.do(t, "POST", "/customer/orders", token, map[string]any{})
		if want := map[bool]int{true: 429, false: 400}[i > 20]; r.status != want {
			t.Fatalf("submit %d: got %d, want %d (%s)", i, r.status, want, r.raw)
		}
	}
}
