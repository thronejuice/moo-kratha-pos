//go:build integration

package integration

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"moo-kratha-pos/api/internal/demo"
)

type packageBody struct {
	ID             string   `json:"id"`
	Name           string   `json:"name"`
	Price          float64  `json:"price"`
	DurationMin    int      `json:"duration_minutes"`
	WarningOffsets []int    `json:"warning_offsets_minutes"`
	IsActive       bool     `json:"is_active"`
	ItemIDs        []string `json:"item_ids"`
}

type guestTypeBody struct {
	ID           string  `json:"id"`
	Name         string  `json:"name"`
	PricePercent float64 `json:"price_percent"`
	MinHeightCM  *int    `json:"min_height_cm"`
	MaxHeightCM  *int    `json:"max_height_cm"`
}

type quoteBody struct {
	Lines []struct {
		Kind        string  `json:"kind"`
		Description string  `json:"description"`
		UnitPrice   float64 `json:"unit_price"`
		Quantity    int     `json:"quantity"`
		Amount      float64 `json:"amount"`
	} `json:"lines"`
	Subtotal           float64 `json:"subtotal"`
	ServiceCharge      float64 `json:"service_charge"`
	RoundingAdjustment float64 `json:"rounding_adjustment"`
	Total              float64 `json:"total"`
	VATIncluded        float64 `json:"vat_included"`
}

func (f *fixture) newPackage(t *testing.T, token string, body map[string]any) packageBody {
	t.Helper()
	r := f.do(t, "POST", "/admin/packages", token, body)
	if r.status != 201 {
		t.Fatalf("create package: %d %s", r.status, r.raw)
	}
	var p packageBody
	must(t, json.Unmarshal(r.env.Data, &p))
	return p
}

func (f *fixture) newGuestType(t *testing.T, token string, body map[string]any) guestTypeBody {
	t.Helper()
	r := f.do(t, "POST", "/admin/guest-types", token, body)
	if r.status != 201 {
		t.Fatalf("create guest type: %d %s", r.status, r.raw)
	}
	var g guestTypeBody
	must(t, json.Unmarshal(r.env.Data, &g))
	return g
}

func TestPackagesPermissionMatrix(t *testing.T) {
	f := newFixture(t)
	type expect struct{ read, write int }
	want := map[string]expect{
		"owner": {200, 201}, "admin": {200, 201}, "manager": {200, 201},
		"cashier": {200, 403}, "staff": {200, 403}, "kitchen": {403, 403},
	}
	for role, e := range want {
		name, _ := f.addUser(t, role)
		s := f.mustLogin(t, name)
		for _, path := range []string{"/admin/packages", "/admin/guest-types"} {
			if r := f.do(t, "GET", path, s.token, nil); r.status != e.read {
				t.Errorf("%s GET %s: got %d, want %d", role, path, r.status, e.read)
			}
		}
		body := map[string]any{"name": "P-" + role, "price": 100, "duration_minutes": 60}
		if r := f.do(t, "POST", "/admin/packages", s.token, body); r.status != e.write {
			t.Errorf("%s POST package: got %d, want %d", role, r.status, e.write)
		}
	}
}

func TestPackageRules(t *testing.T) {
	f := newFixture(t)
	s := adminSession(t, f)

	p := f.newPackage(t, s.token, map[string]any{
		"name": " Standard ", "price": 299, "duration_minutes": 90, "warning_offsets_minutes": []int{15, 5},
	})
	if p.Name != "Standard" || p.Price != 299 || !p.IsActive || len(p.ItemIDs) != 0 || len(p.WarningOffsets) != 2 {
		t.Fatalf("unexpected package: %+v", p)
	}
	bare := f.newPackage(t, s.token, map[string]any{"name": "Bare", "price": 0, "duration_minutes": 30})
	if bare.WarningOffsets == nil || len(bare.WarningOffsets) != 0 {
		t.Errorf("warnings should default to an empty list, got %v", bare.WarningOffsets)
	}

	for name, tc := range map[string]struct {
		body   map[string]any
		status int
		code   string
	}{
		"duplicate name":      {map[string]any{"name": "standard", "price": 1, "duration_minutes": 60}, 409, "PACKAGE_NAME_TAKEN"},
		"three decimals":      {map[string]any{"name": "a", "price": 1.001, "duration_minutes": 60}, 400, "VALIDATION_ERROR"},
		"negative price":      {map[string]any{"name": "b", "price": -1, "duration_minutes": 60}, 400, "VALIDATION_ERROR"},
		"duration too short":  {map[string]any{"name": "c", "price": 1, "duration_minutes": 5}, 400, "VALIDATION_ERROR"},
		"missing duration":    {map[string]any{"name": "d", "price": 1}, 400, "VALIDATION_ERROR"},
		"blank name":          {map[string]any{"name": " ", "price": 1, "duration_minutes": 60}, 400, "VALIDATION_ERROR"},
		"warning past end":    {map[string]any{"name": "e", "price": 1, "duration_minutes": 60, "warning_offsets_minutes": []int{60}}, 400, "VALIDATION_ERROR"},
		"warnings ascending":  {map[string]any{"name": "f", "price": 1, "duration_minutes": 60, "warning_offsets_minutes": []int{5, 15}}, 400, "VALIDATION_ERROR"},
		"warnings duplicated": {map[string]any{"name": "g", "price": 1, "duration_minutes": 60, "warning_offsets_minutes": []int{10, 10}}, 400, "VALIDATION_ERROR"},
		"too many warnings":   {map[string]any{"name": "h", "price": 1, "duration_minutes": 120, "warning_offsets_minutes": []int{60, 50, 40, 30, 20, 10}}, 400, "VALIDATION_ERROR"},
		"zero warning":        {map[string]any{"name": "i", "price": 1, "duration_minutes": 60, "warning_offsets_minutes": []int{0}}, 400, "VALIDATION_ERROR"},
		"unknown field":       {map[string]any{"name": "j", "price": 1, "duration_minutes": 60, "discount": 1}, 400, "INVALID_JSON"},
	} {
		if r := f.do(t, "POST", "/admin/packages", s.token, tc.body); r.status != tc.status || r.env.code() != tc.code {
			t.Errorf("%s: got %d %s, want %d %s", name, r.status, r.env.code(), tc.status, tc.code)
		}
	}

	// Shortening a package must not leave warnings past its new end.
	if r := f.do(t, "PATCH", "/admin/packages/"+p.ID, s.token, map[string]any{"duration_minutes": 10}); r.status != 400 {
		t.Errorf("shorten below warnings: %d %s", r.status, r.raw)
	}
	r := f.do(t, "PATCH", "/admin/packages/"+p.ID, s.token, map[string]any{"duration_minutes": 20, "warning_offsets_minutes": []int{10}, "price": 310.5, "is_active": false})
	var upd packageBody
	must(t, json.Unmarshal(r.env.Data, &upd))
	if r.status != 200 || upd.DurationMin != 20 || upd.Price != 310.5 || upd.IsActive || len(upd.WarningOffsets) != 1 {
		t.Errorf("update: %d %s", r.status, r.raw)
	}
	if r := f.do(t, "PATCH", "/admin/packages/"+p.ID, s.token, map[string]any{"warning_offsets_minutes": []int{}}); r.status != 200 {
		t.Errorf("clearing warnings: %d %s", r.status, r.raw)
	}
	if r := f.do(t, "GET", "/admin/packages/"+p.ID, s.token, nil); r.status != 200 {
		t.Errorf("get: %d", r.status)
	}
	if r := f.do(t, "DELETE", "/admin/packages/"+p.ID, s.token, nil); r.status != 204 {
		t.Errorf("delete: %d", r.status)
	}
	if r := f.do(t, "GET", "/admin/packages/"+p.ID, s.token, nil); r.status != 404 {
		t.Errorf("get deleted: %d", r.status)
	}
}

func TestPackageItems(t *testing.T) {
	f := newFixture(t)
	s := adminSession(t, f)
	cat := f.newCategory(t, s.token, "C")
	a := f.newItem(t, s.token, map[string]any{"category_id": cat.ID, "name": "A"})
	b := f.newItem(t, s.token, map[string]any{"category_id": cat.ID, "name": "B"})
	extra := f.newItem(t, s.token, map[string]any{"category_id": cat.ID, "name": "Beer", "pricing_type": "extra", "price": 60})
	p := f.newPackage(t, s.token, map[string]any{"name": "P", "price": 100, "duration_minutes": 60})
	path := "/admin/packages/" + p.ID + "/items"

	r := f.do(t, "PUT", path, s.token, map[string]any{"item_ids": []string{a.ID, b.ID, a.ID}})
	var got packageBody
	must(t, json.Unmarshal(r.env.Data, &got))
	if r.status != 200 || len(got.ItemIDs) != 2 {
		t.Fatalf("set items: %d %s", r.status, r.raw)
	}
	if r := f.do(t, "PUT", path, s.token, map[string]any{"item_ids": []string{extra.ID}}); r.status != 400 || r.env.code() != "INVALID_ITEM" {
		t.Errorf("extra item must be rejected: %d %s", r.status, r.raw)
	}
	if r := f.do(t, "PUT", path, s.token, map[string]any{"item_ids": []string{"0198a000-0000-7000-8000-000000000000"}}); r.status != 400 {
		t.Errorf("unknown item: %d", r.status)
	}
	// A rejected request leaves the previous set intact.
	r = f.do(t, "GET", "/admin/packages/"+p.ID, s.token, nil)
	must(t, json.Unmarshal(r.env.Data, &got))
	if len(got.ItemIDs) != 2 {
		t.Errorf("failed update changed items: %v", got.ItemIDs)
	}
	// Deleting a menu item removes it from packages instead of blocking.
	if r := f.do(t, "DELETE", "/admin/menu-items/"+a.ID, s.token, nil); r.status != 204 {
		t.Errorf("delete item in package: %d %s", r.status, r.raw)
	}
	r = f.do(t, "GET", "/admin/packages/"+p.ID, s.token, nil)
	must(t, json.Unmarshal(r.env.Data, &got))
	if len(got.ItemIDs) != 1 || got.ItemIDs[0] != b.ID {
		t.Errorf("items after delete: %v", got.ItemIDs)
	}
	if r := f.do(t, "PUT", path, s.token, map[string]any{"item_ids": []string{}}); r.status != 200 {
		t.Errorf("clearing items: %d", r.status)
	}
	if r := f.do(t, "PUT", path, s.token, map[string]any{}); r.status != 400 {
		t.Errorf("missing item_ids: %d", r.status)
	}
}

func TestGuestTypeRulesAndHeightOverlap(t *testing.T) {
	f := newFixture(t)
	s := adminSession(t, f)

	adult := f.newGuestType(t, s.token, map[string]any{"name": "ผู้ใหญ่", "price_percent": 100})
	if adult.MinHeightCM != nil || adult.MaxHeightCM != nil {
		t.Errorf("adult should have no bounds: %+v", adult)
	}
	mid := f.newGuestType(t, s.token, map[string]any{"name": "เด็ก", "price_percent": 50, "min_height_cm": 100, "max_height_cm": 130})
	small := f.newGuestType(t, s.token, map[string]any{"name": "เด็กเล็ก", "price_percent": 0, "max_height_cm": 100}) // [0,100) touches [100,130)

	for name, tc := range map[string]struct {
		body   map[string]any
		status int
		code   string
	}{
		"overlap":            {map[string]any{"name": "x1", "price_percent": 10, "min_height_cm": 120, "max_height_cm": 140}, 409, "HEIGHT_RANGE_OVERLAP"},
		"inside":             {map[string]any{"name": "x2", "price_percent": 10, "min_height_cm": 105, "max_height_cm": 110}, 409, "HEIGHT_RANGE_OVERLAP"},
		"open ended overlap": {map[string]any{"name": "x3", "price_percent": 10, "min_height_cm": 125}, 409, "HEIGHT_RANGE_OVERLAP"},
		"duplicate name":     {map[string]any{"name": "เด็ก", "price_percent": 10}, 409, "GUEST_TYPE_NAME_TAKEN"},
		"percent over 100":   {map[string]any{"name": "x4", "price_percent": 101}, 400, "VALIDATION_ERROR"},
		"three decimals":     {map[string]any{"name": "x5", "price_percent": 33.333}, 400, "VALIDATION_ERROR"},
		"max below min":      {map[string]any{"name": "x6", "price_percent": 10, "min_height_cm": 150, "max_height_cm": 140}, 400, "VALIDATION_ERROR"},
		"equal bounds":       {map[string]any{"name": "x7", "price_percent": 10, "min_height_cm": 150, "max_height_cm": 150}, 400, "VALIDATION_ERROR"},
		"height over 300":    {map[string]any{"name": "x8", "price_percent": 10, "min_height_cm": 301}, 400, "VALIDATION_ERROR"},
	} {
		if r := f.do(t, "POST", "/admin/guest-types", s.token, tc.body); r.status != tc.status || r.env.code() != tc.code {
			t.Errorf("%s: got %d %s, want %d %s", name, r.status, r.env.code(), tc.status, tc.code)
		}
	}

	// A fitting range is fine; an inactive type does not block, but cannot be reactivated into an overlap.
	if r := f.do(t, "PATCH", "/admin/guest-types/"+mid.ID, s.token, map[string]any{"is_active": false}); r.status != 200 {
		t.Fatalf("deactivate: %d", r.status)
	}
	other := f.newGuestType(t, s.token, map[string]any{"name": "ช่วง", "price_percent": 70, "min_height_cm": 110, "max_height_cm": 125})
	if r := f.do(t, "PATCH", "/admin/guest-types/"+mid.ID, s.token, map[string]any{"is_active": true}); r.status != 409 {
		t.Errorf("reactivating into overlap: %d %s", r.status, r.raw)
	}
	// Clearing a bound turns a bounded type into an unbounded one.
	r := f.do(t, "PATCH", "/admin/guest-types/"+other.ID, s.token, map[string]any{"clear_min_height": true, "clear_max_height": true})
	var cleared guestTypeBody
	must(t, json.Unmarshal(r.env.Data, &cleared))
	if r.status != 200 || cleared.MinHeightCM != nil || cleared.MaxHeightCM != nil {
		t.Errorf("clear bounds: %d %s", r.status, r.raw)
	}
	if r := f.do(t, "PATCH", "/admin/guest-types/"+other.ID, s.token, map[string]any{"min_height_cm": 1, "clear_min_height": true}); r.status != 400 {
		t.Errorf("set+clear: %d", r.status)
	}
	if r := f.do(t, "DELETE", "/admin/guest-types/"+small.ID, s.token, nil); r.status != 204 {
		t.Errorf("delete: %d", r.status)
	}
}

// setupPricing creates the demo-like data used by the quote tests and returns the ids.
type pricingFixture struct {
	pkg, adult, child, small, beer, water string
}

func setupPricing(t *testing.T, f *fixture, token string) pricingFixture {
	t.Helper()
	cat := f.newCategory(t, token, "C")
	return pricingFixture{
		pkg:   f.newPackage(t, token, map[string]any{"name": "Standard", "price": 299, "duration_minutes": 90}).ID,
		adult: f.newGuestType(t, token, map[string]any{"name": "ผู้ใหญ่", "price_percent": 100}).ID,
		child: f.newGuestType(t, token, map[string]any{"name": "เด็ก", "price_percent": 50, "min_height_cm": 100, "max_height_cm": 130}).ID,
		small: f.newGuestType(t, token, map[string]any{"name": "เด็กเล็ก", "price_percent": 0, "max_height_cm": 100}).ID,
		beer:  f.newItem(t, token, map[string]any{"category_id": cat.ID, "name": "เบียร์", "pricing_type": "extra", "price": 65}).ID,
		water: f.newItem(t, token, map[string]any{"category_id": cat.ID, "name": "น้ำ"}).ID,
	}
}

func decodeQuote(t *testing.T, r response) quoteBody {
	t.Helper()
	var q quoteBody
	must(t, json.Unmarshal(r.env.Data, &q))
	return q
}

func TestQuoteUsesRestaurantSettings(t *testing.T) {
	f := newFixture(t)
	s := adminSession(t, f)
	pf := setupPricing(t, f, s.token)
	body := map[string]any{
		"package_id": pf.pkg,
		"guests": []map[string]any{
			{"guest_type_id": pf.adult, "count": 2}, {"guest_type_id": pf.child, "count": 1}, {"guest_type_id": pf.small, "count": 1},
		},
		"extras": []map[string]any{{"menu_item_id": pf.beer, "quantity": 2}},
	}

	// Defaults: VAT 7% included, no service charge, no rounding. 2x299 + 149.50 + 0 + 2x65 = 877.50
	r := f.do(t, "POST", "/admin/pricing/quote", s.token, body)
	if r.status != 200 {
		t.Fatalf("quote: %d %s", r.status, r.raw)
	}
	q := decodeQuote(t, r)
	if q.Subtotal != 877.5 || q.Total != 877.5 || q.ServiceCharge != 0 || q.RoundingAdjustment != 0 || len(q.Lines) != 4 {
		t.Errorf("default quote: %+v", q)
	}
	if q.VATIncluded != 57.41 { // 877.50 * 7 / 107
		t.Errorf("vat included: %v", q.VATIncluded)
	}

	// 10% service charge and rounding to the baht: 877.50 + 87.75 = 965.25 -> 965.
	if r := f.do(t, "PATCH", "/admin/settings/restaurant", s.token, map[string]any{"service_charge_rate": 10, "rounding_mode": "baht"}); r.status != 200 {
		t.Fatalf("settings: %d %s", r.status, r.raw)
	}
	q = decodeQuote(t, f.do(t, "POST", "/admin/pricing/quote", s.token, body))
	if q.Subtotal != 877.5 || q.ServiceCharge != 87.75 || q.Total != 965 || q.RoundingAdjustment != -0.25 {
		t.Errorf("quote with service and rounding: %+v", q)
	}
}

func TestQuoteValidation(t *testing.T) {
	f := newFixture(t)
	s := adminSession(t, f)
	pf := setupPricing(t, f, s.token)
	one := []map[string]any{{"guest_type_id": pf.adult, "count": 1}}

	// Make a deactivated package, guest type and item to check they are refused.
	off := f.newPackage(t, s.token, map[string]any{"name": "Off", "price": 1, "duration_minutes": 60}).ID
	f.do(t, "PATCH", "/admin/packages/"+off, s.token, map[string]any{"is_active": false})
	offType := f.newGuestType(t, s.token, map[string]any{"name": "Off", "price_percent": 10}).ID
	f.do(t, "PATCH", "/admin/guest-types/"+offType, s.token, map[string]any{"is_active": false})
	cat := f.newCategory(t, s.token, "D")
	offItem := f.newItem(t, s.token, map[string]any{"category_id": cat.ID, "name": "Off", "pricing_type": "extra", "price": 5}).ID
	f.do(t, "PATCH", "/admin/menu-items/"+offItem, s.token, map[string]any{"is_active": false})
	missing := "0198a000-0000-7000-8000-000000000000"

	for name, tc := range map[string]struct {
		body   map[string]any
		status int
		code   string
	}{
		"no guests":         {map[string]any{"package_id": pf.pkg, "guests": []map[string]any{}}, 400, "VALIDATION_ERROR"},
		"zero heads":        {map[string]any{"package_id": pf.pkg, "guests": []map[string]any{{"guest_type_id": pf.adult, "count": 0}}}, 400, "VALIDATION_ERROR"},
		"duplicate type":    {map[string]any{"package_id": pf.pkg, "guests": []map[string]any{{"guest_type_id": pf.adult, "count": 1}, {"guest_type_id": pf.adult, "count": 1}}}, 400, "VALIDATION_ERROR"},
		"huge count":        {map[string]any{"package_id": pf.pkg, "guests": []map[string]any{{"guest_type_id": pf.adult, "count": 1000}}}, 400, "VALIDATION_ERROR"},
		"unknown package":   {map[string]any{"package_id": missing, "guests": one}, 404, "PACKAGE_NOT_FOUND"},
		"inactive package":  {map[string]any{"package_id": off, "guests": one}, 400, "PACKAGE_INACTIVE"},
		"unknown guest":     {map[string]any{"package_id": pf.pkg, "guests": []map[string]any{{"guest_type_id": missing, "count": 1}}}, 400, "INVALID_GUEST_TYPE"},
		"inactive guest":    {map[string]any{"package_id": pf.pkg, "guests": []map[string]any{{"guest_type_id": offType, "count": 1}}}, 400, "INVALID_GUEST_TYPE"},
		"included as extra": {map[string]any{"package_id": pf.pkg, "guests": one, "extras": []map[string]any{{"menu_item_id": pf.water, "quantity": 1}}}, 400, "INVALID_ITEM"},
		"inactive extra":    {map[string]any{"package_id": pf.pkg, "guests": one, "extras": []map[string]any{{"menu_item_id": offItem, "quantity": 1}}}, 400, "INVALID_ITEM"},
		"unknown extra":     {map[string]any{"package_id": pf.pkg, "guests": one, "extras": []map[string]any{{"menu_item_id": missing, "quantity": 1}}}, 400, "INVALID_ITEM"},
		"zero quantity":     {map[string]any{"package_id": pf.pkg, "guests": one, "extras": []map[string]any{{"menu_item_id": pf.beer, "quantity": 0}}}, 400, "VALIDATION_ERROR"},
		"duplicate extra":   {map[string]any{"package_id": pf.pkg, "guests": one, "extras": []map[string]any{{"menu_item_id": pf.beer, "quantity": 1}, {"menu_item_id": pf.beer, "quantity": 1}}}, 400, "VALIDATION_ERROR"},
	} {
		if r := f.do(t, "POST", "/admin/pricing/quote", s.token, tc.body); r.status != tc.status || r.env.code() != tc.code {
			t.Errorf("%s: got %d %s, want %d %s", name, r.status, r.env.code(), tc.status, tc.code)
		}
	}

	// Quotes never change anything.
	var n int64
	must(t, f.db.Raw(`SELECT count(*) FROM audit_logs WHERE restaurant_id = ? AND action LIKE 'pricing%'`, f.restaurantID).Scan(&n).Error)
	if n != 0 {
		t.Errorf("quotes must not write audit rows: %d", n)
	}
}

func TestPackagesAreScopedToRestaurant(t *testing.T) {
	a, b := newFixture(t), newFixture(t)
	sa, sb := adminSession(t, a), adminSession(t, b)
	pf := setupPricing(t, a, sa.token)

	if r := b.do(t, "GET", "/admin/packages/"+pf.pkg, sb.token, nil); r.status != 404 {
		t.Errorf("cross-tenant package get: %d", r.status)
	}
	if r := b.do(t, "PATCH", "/admin/guest-types/"+pf.adult, sb.token, map[string]any{"name": "x"}); r.status != 404 {
		t.Errorf("cross-tenant guest type patch: %d", r.status)
	}
	body := map[string]any{"package_id": pf.pkg, "guests": []map[string]any{{"guest_type_id": pf.adult, "count": 1}}}
	if r := b.do(t, "POST", "/admin/pricing/quote", sb.token, body); r.status != 404 {
		t.Errorf("cross-tenant quote: %d", r.status)
	}
	if r := b.do(t, "PUT", "/admin/packages/"+pf.pkg+"/items", sb.token, map[string]any{"item_ids": []string{pf.water}}); r.status != 404 {
		t.Errorf("cross-tenant items: %d", r.status)
	}
	// B's list is empty, and B can reuse A's names.
	if r := b.do(t, "GET", "/admin/packages", sb.token, nil); string(r.env.Data) != "[]" {
		t.Errorf("B sees A's packages: %s", r.raw)
	}
	b.newPackage(t, sb.token, map[string]any{"name": "Standard", "price": 1, "duration_minutes": 60})
}

func TestPackageChangesAreAudited(t *testing.T) {
	f := newFixture(t)
	s := adminSession(t, f)
	p := f.newPackage(t, s.token, map[string]any{"name": "A", "price": 1, "duration_minutes": 60})
	f.do(t, "PATCH", "/admin/packages/"+p.ID, s.token, map[string]any{"price": 2})
	f.do(t, "DELETE", "/admin/packages/"+p.ID, s.token, nil)
	g := f.newGuestType(t, s.token, map[string]any{"name": "G", "price_percent": 50})
	for _, c := range []struct{ action, id string }{
		{"package.create", p.ID}, {"package.update", p.ID}, {"package.delete", p.ID}, {"guest_type.create", g.ID},
	} {
		var n int64
		must(t, f.db.Raw(`SELECT count(*) FROM audit_logs WHERE restaurant_id = ? AND action = ? AND entity_id = ?`,
			f.restaurantID, c.action, c.id).Scan(&n).Error)
		if n != 1 {
			t.Errorf("%s audit entries: %d, want 1", c.action, n)
		}
	}
}

func TestDemoSeed(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()

	// The lookup used by the seed-demo command must work against real rows (it once failed to scan the uuid).
	if id, err := demo.FirstRestaurantID(ctx, f.db); err != nil || id.String() == "00000000-0000-0000-0000-000000000000" {
		t.Fatalf("FirstRestaurantID: %v %v", id, err)
	}
	if _, err := demo.Seed(ctx, f.db, "production"); !errors.Is(err, demo.ErrNotDevelopment) {
		t.Fatalf("seeding outside development must be refused: %v", err)
	}
	res, err := demo.SeedRestaurant(ctx, f.db, f.restaurantID)
	must(t, err)
	if res.Packages != 2 || res.GuestTypes != 3 || res.Categories != 7 || res.Items != 40 || res.Zones != 3 || res.Tables != 16 {
		t.Fatalf("seeded: %+v", res)
	}
	// Standard includes pork, chicken, vegetables and meatballs (22); Premium adds beef and seafood (28).
	var standard, premium, extras int64
	must(t, f.db.Raw(`SELECT COUNT(*) FROM package_items pi JOIN packages p ON p.id = pi.package_id WHERE p.restaurant_id = ? AND p.name = 'Standard'`, f.restaurantID).Scan(&standard).Error)
	must(t, f.db.Raw(`SELECT COUNT(*) FROM package_items pi JOIN packages p ON p.id = pi.package_id WHERE p.restaurant_id = ? AND p.name = 'Premium'`, f.restaurantID).Scan(&premium).Error)
	must(t, f.db.Raw(`SELECT COUNT(*) FROM menu_items WHERE restaurant_id = ? AND pricing_type = 'extra' AND price > 0`, f.restaurantID).Scan(&extras).Error)
	if standard != 22 || premium != 28 || extras != 12 {
		t.Errorf("package items: standard %d premium %d extras %d", standard, premium, extras)
	}
	again, err := demo.SeedRestaurant(ctx, f.db, f.restaurantID)
	must(t, err)
	if again.Packages != 0 || again.GuestTypes != 0 || again.Items != 0 || again.Tables != 0 {
		t.Errorf("second run must do nothing: %+v", again)
	}

	// The seeded data produces the documented prices: Standard 299 / Premium 399, children half price
	// from 100-130 cm, free under 100 cm, VAT 7% included, no service charge.
	s := adminSession(t, f)
	var pkgs []packageBody
	must(t, json.Unmarshal(f.do(t, "GET", "/admin/packages", s.token, nil).env.Data, &pkgs))
	var types []guestTypeBody
	must(t, json.Unmarshal(f.do(t, "GET", "/admin/guest-types", s.token, nil).env.Data, &types))
	if len(pkgs) != 2 || pkgs[0].Name != "Standard" || pkgs[0].Price != 299 || pkgs[1].Name != "Premium" || pkgs[1].Price != 399 {
		t.Fatalf("packages: %+v", pkgs)
	}
	count := func(name string) map[string]any {
		for _, g := range types {
			if g.Name == name {
				return map[string]any{"guest_type_id": g.ID, "count": 1}
			}
		}
		t.Fatalf("missing guest type %q", name)
		return nil
	}
	q := decodeQuote(t, f.do(t, "POST", "/admin/pricing/quote", s.token, map[string]any{
		"package_id": pkgs[1].ID,
		"guests":     []map[string]any{count("ผู้ใหญ่"), count("เด็ก 100–130 ซม."), count("เด็กต่ำกว่า 100 ซม.")},
	}))
	if q.Total != 598.5 || q.ServiceCharge != 0 { // 399 + 199.50 + 0
		t.Errorf("premium family quote: %+v", q)
	}
}
