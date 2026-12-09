//go:build integration

package integration

import (
	"encoding/json"
	"testing"
)

type settingsBody struct {
	Restaurant struct {
		Name              string  `json:"name"`
		VATRate           float64 `json:"vat_rate"`
		ServiceChargeRate float64 `json:"service_charge_rate"`
		RoundingMode      string  `json:"rounding_mode"`
	} `json:"restaurant"`
	Branch struct {
		Name    string `json:"name"`
		Address string `json:"address"`
		Phone   string `json:"phone"`
	} `json:"branch"`
}

func TestSettingsPermissionMatrix(t *testing.T) {
	f := newFixture(t)
	want := map[string][2]int{
		"owner": {200, 200}, "admin": {200, 200}, "manager": {200, 403},
		"cashier": {403, 403}, "staff": {403, 403}, "kitchen": {403, 403},
	}
	for role, e := range want {
		name, _ := f.addUser(t, role)
		s := f.mustLogin(t, name)
		if r := f.do(t, "GET", "/admin/settings", s.token, nil); r.status != e[0] {
			t.Errorf("%s GET settings: got %d, want %d", role, r.status, e[0])
		}
		if r := f.do(t, "PATCH", "/admin/settings/restaurant", s.token, map[string]any{"vat_rate": 7}); r.status != e[1] {
			t.Errorf("%s PATCH restaurant: got %d, want %d", role, r.status, e[1])
		}
		if r := f.do(t, "PATCH", "/admin/settings/branch", s.token, map[string]any{"phone": "02"}); r.status != e[1] {
			t.Errorf("%s PATCH branch: got %d, want %d", role, r.status, e[1])
		}
	}
}

func TestSettingsReadUpdateAndAudit(t *testing.T) {
	f := newFixture(t)
	s := adminSession(t, f)

	var cur settingsBody
	r := f.do(t, "GET", "/admin/settings", s.token, nil)
	must(t, json.Unmarshal(r.env.Data, &cur))
	if cur.Restaurant.VATRate != 7 || cur.Restaurant.ServiceChargeRate != 0 || cur.Restaurant.RoundingMode != "none" {
		t.Fatalf("unexpected defaults: %+v", cur.Restaurant)
	}

	r = f.do(t, "PATCH", "/admin/settings/restaurant", s.token, map[string]any{"name": " หมูกระทะ ", "service_charge_rate": 10, "rounding_mode": "baht"})
	if r.status != 200 {
		t.Fatalf("update restaurant: %d %s", r.status, r.raw)
	}
	var upd settingsBody
	must(t, json.Unmarshal(r.env.Data, &upd))
	if upd.Restaurant.Name != "หมูกระทะ" || upd.Restaurant.ServiceChargeRate != 10 || upd.Restaurant.VATRate != 7 || upd.Restaurant.RoundingMode != "baht" {
		t.Errorf("partial update should only change given fields: %+v", upd.Restaurant)
	}

	r = f.do(t, "PATCH", "/admin/settings/branch", s.token, map[string]any{"address": "1 Main St", "phone": "021234567"})
	if r.status != 200 {
		t.Fatalf("update branch: %d %s", r.status, r.raw)
	}
	must(t, json.Unmarshal(r.env.Data, &upd))
	if upd.Branch.Address != "1 Main St" || upd.Branch.Phone != "021234567" || upd.Branch.Name != "Test Branch" {
		t.Errorf("unexpected branch: %+v", upd.Branch)
	}

	for _, action := range []string{"settings.restaurant.update", "settings.branch.update"} {
		var n int64
		must(t, f.db.Raw(`SELECT count(*) FROM audit_logs WHERE restaurant_id = ? AND action = ?`, f.restaurantID, action).Scan(&n).Error)
		if n != 1 {
			t.Errorf("%s audit entries: %d, want 1", action, n)
		}
	}
}

func TestSettingsValidation(t *testing.T) {
	f := newFixture(t)
	s := adminSession(t, f)
	for name, body := range map[string]map[string]any{
		"negative vat":        {"vat_rate": -1},
		"vat over 100":        {"vat_rate": 100.5},
		"service over 100":    {"service_charge_rate": 101},
		"bad rounding":        {"rounding_mode": "ceil"},
		"blank name":          {"name": "   "},
		"unknown field":       {"currency": "USD"},
		"empty name (length)": {"name": ""},
	} {
		if r := f.do(t, "PATCH", "/admin/settings/restaurant", s.token, body); r.status != 400 {
			t.Errorf("%s: got %d, want 400 (%s)", name, r.status, r.raw)
		}
	}
	if r := f.do(t, "PATCH", "/admin/settings/branch", s.token, map[string]any{"name": " "}); r.status != 400 {
		t.Errorf("blank branch name: %d", r.status)
	}
}

func TestSettingsAreScopedToOwnRestaurant(t *testing.T) {
	a, b := newFixture(t), newFixture(t)
	sa, sb := adminSession(t, a), adminSession(t, b)
	a.do(t, "PATCH", "/admin/settings/restaurant", sa.token, map[string]any{"name": "Restaurant A"})
	var got settingsBody
	r := b.do(t, "GET", "/admin/settings", sb.token, nil)
	must(t, json.Unmarshal(r.env.Data, &got))
	if got.Restaurant.Name != "Test Restaurant" {
		t.Errorf("restaurant B leaked/changed: %q", got.Restaurant.Name)
	}
}
