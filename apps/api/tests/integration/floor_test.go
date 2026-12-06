//go:build integration

package integration

import (
	"encoding/json"
	"testing"
)

type zoneBody struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	IsActive bool   `json:"is_active"`
}

type tableBody struct {
	ID     string  `json:"id"`
	Code   string  `json:"code"`
	Seats  int     `json:"seats"`
	ZoneID *string `json:"zone_id"`
}

func adminSession(t *testing.T, f *fixture) session {
	t.Helper()
	name, _ := f.addUser(t, "admin")
	return f.mustLogin(t, name)
}

func TestFloorPermissionMatrix(t *testing.T) {
	f := newFixture(t)
	type expect struct{ read, write int }
	want := map[string]expect{
		"owner": {200, 201}, "admin": {200, 201}, "manager": {200, 201},
		"cashier": {200, 403}, "staff": {200, 403}, "kitchen": {403, 403},
	}
	for role, e := range want {
		name, _ := f.addUser(t, role)
		s := f.mustLogin(t, name)
		if r := f.do(t, "GET", "/admin/tables", s.token, nil); r.status != e.read {
			t.Errorf("%s GET tables: got %d, want %d", role, r.status, e.read)
		}
		if r := f.do(t, "GET", "/admin/zones", s.token, nil); r.status != e.read {
			t.Errorf("%s GET zones: got %d, want %d", role, r.status, e.read)
		}
		body := map[string]any{"code": "T-" + role, "seats": 4}
		if r := f.do(t, "POST", "/admin/tables", s.token, body); r.status != e.write {
			t.Errorf("%s POST table: got %d, want %d (%s)", role, r.status, e.write, r.raw)
		}
	}
	if r := f.do(t, "GET", "/admin/tables", "", nil); r.status != 401 {
		t.Errorf("unauthenticated: got %d, want 401", r.status)
	}
}

func TestZoneLifecycle(t *testing.T) {
	f := newFixture(t)
	s := adminSession(t, f)

	r := f.do(t, "POST", "/admin/zones", s.token, map[string]any{"name": "  Indoor ", "sort_order": 1})
	if r.status != 201 {
		t.Fatalf("create zone: %d %s", r.status, r.raw)
	}
	var z zoneBody
	must(t, json.Unmarshal(r.env.Data, &z))
	if z.Name != "Indoor" || !z.IsActive {
		t.Fatalf("unexpected zone: %+v", z)
	}

	if r := f.do(t, "POST", "/admin/zones", s.token, map[string]any{"name": "INDOOR"}); r.status != 409 || r.env.code() != "ZONE_NAME_TAKEN" {
		t.Errorf("duplicate name (case-insensitive): %d %s", r.status, r.raw)
	}
	if r := f.do(t, "POST", "/admin/zones", s.token, map[string]any{"name": "   "}); r.status != 400 {
		t.Errorf("blank name: %d", r.status)
	}
	if r := f.do(t, "PATCH", "/admin/zones/"+z.ID, s.token, map[string]any{"name": "Terrace", "is_active": false}); r.status != 200 {
		t.Errorf("update zone: %d %s", r.status, r.raw)
	}

	// A zone with tables cannot be deleted.
	tr := f.do(t, "POST", "/admin/tables", s.token, map[string]any{"code": "A1", "seats": 2, "zone_id": z.ID})
	if tr.status != 201 {
		t.Fatalf("create table: %d %s", tr.status, tr.raw)
	}
	var tb tableBody
	must(t, json.Unmarshal(tr.env.Data, &tb))
	if r := f.do(t, "DELETE", "/admin/zones/"+z.ID, s.token, nil); r.status != 409 || r.env.code() != "ZONE_NOT_EMPTY" {
		t.Errorf("delete non-empty zone: %d %s", r.status, r.raw)
	}
	if r := f.do(t, "DELETE", "/admin/tables/"+tb.ID, s.token, nil); r.status != 204 {
		t.Errorf("delete table: %d", r.status)
	}
	if r := f.do(t, "DELETE", "/admin/zones/"+z.ID, s.token, nil); r.status != 204 {
		t.Errorf("delete empty zone: %d %s", r.status, r.raw)
	}
	if r := f.do(t, "GET", "/admin/zones", s.token, nil); r.status != 200 || string(r.env.Data) != "[]" {
		t.Errorf("zones should be an empty list: %d %s", r.status, r.raw)
	}
}

func TestTableRules(t *testing.T) {
	f := newFixture(t)
	s := adminSession(t, f)

	create := func(body map[string]any) response { return f.do(t, "POST", "/admin/tables", s.token, body) }
	r := create(map[string]any{"code": "A1", "seats": 4})
	if r.status != 201 {
		t.Fatalf("create: %d %s", r.status, r.raw)
	}
	var tb tableBody
	must(t, json.Unmarshal(r.env.Data, &tb))
	if tb.ZoneID != nil {
		t.Errorf("zone should default to null")
	}

	for name, tc := range map[string]struct {
		body   map[string]any
		status int
		code   string
	}{
		"duplicate code ignoring case": {map[string]any{"code": "a1", "seats": 2}, 409, "TABLE_CODE_TAKEN"},
		"zero seats":                   {map[string]any{"code": "B1", "seats": 0}, 400, "VALIDATION_ERROR"},
		"too many seats":               {map[string]any{"code": "B2", "seats": 101}, 400, "VALIDATION_ERROR"},
		"blank code":                   {map[string]any{"code": "  ", "seats": 2}, 400, "VALIDATION_ERROR"},
		"long code":                    {map[string]any{"code": "123456789012345678901", "seats": 2}, 400, "VALIDATION_ERROR"},
		"unknown zone":                 {map[string]any{"code": "B3", "seats": 2, "zone_id": "0198a000-0000-7000-8000-000000000000"}, 400, "INVALID_ZONE"},
		"unknown field":                {map[string]any{"code": "B4", "seats": 2, "bogus": 1}, 400, "INVALID_JSON"},
	} {
		if r := create(tc.body); r.status != tc.status || r.env.code() != tc.code {
			t.Errorf("%s: got %d %s, want %d %s", name, r.status, r.env.code(), tc.status, tc.code)
		}
	}

	// Update: zone assign / clear, rename, deactivate, conflicts.
	zr := f.do(t, "POST", "/admin/zones", s.token, map[string]any{"name": "Z"})
	var z zoneBody
	must(t, json.Unmarshal(zr.env.Data, &z))
	if r := f.do(t, "PATCH", "/admin/tables/"+tb.ID, s.token, map[string]any{"zone_id": z.ID, "seats": 6}); r.status != 200 {
		t.Fatalf("assign zone: %d %s", r.status, r.raw)
	}
	if r := f.do(t, "GET", "/admin/tables?zone_id="+z.ID, s.token, nil); r.status != 200 || len(r.env.Data) < 10 {
		t.Errorf("filter by zone: %d %s", r.status, r.raw)
	}
	if r := f.do(t, "PATCH", "/admin/tables/"+tb.ID, s.token, map[string]any{"zone_id": z.ID, "clear_zone": true}); r.status != 400 {
		t.Errorf("zone_id+clear_zone: %d", r.status)
	}
	if r := f.do(t, "PATCH", "/admin/tables/"+tb.ID, s.token, map[string]any{"clear_zone": true, "is_active": false}); r.status != 200 {
		t.Fatalf("clear zone: %d %s", r.status, r.raw)
	}
	if r := f.do(t, "GET", "/admin/tables?active=true", s.token, nil); string(r.env.Data) != "[]" {
		t.Errorf("inactive table should be filtered out: %s", r.raw)
	}
	if r := f.do(t, "GET", "/admin/tables?active=maybe", s.token, nil); r.status != 400 {
		t.Errorf("bad active filter: %d", r.status)
	}
	if r := f.do(t, "GET", "/admin/tables?q=a", s.token, nil); r.status != 200 || string(r.env.Data) == "[]" {
		t.Errorf("search: %d %s", r.status, r.raw)
	}
	if r := f.do(t, "GET", "/admin/tables/not-a-uuid", s.token, nil); r.status != 400 {
		t.Errorf("bad id: %d", r.status)
	}
	if r := f.do(t, "GET", "/admin/tables/0198a000-0000-7000-8000-000000000000", s.token, nil); r.status != 404 {
		t.Errorf("missing table: %d", r.status)
	}
}

func TestFloorIsScopedToBranch(t *testing.T) {
	a, b := newFixture(t), newFixture(t)
	sa, sb := adminSession(t, a), adminSession(t, b)

	var za zoneBody
	r := a.do(t, "POST", "/admin/zones", sa.token, map[string]any{"name": "Private"})
	must(t, json.Unmarshal(r.env.Data, &za))
	r = a.do(t, "POST", "/admin/tables", sa.token, map[string]any{"code": "X1", "seats": 2})
	var ta tableBody
	must(t, json.Unmarshal(r.env.Data, &ta))

	// B cannot see, modify or delete A's records, nor attach its tables to A's zone.
	if r := b.do(t, "GET", "/admin/tables/"+ta.ID, sb.token, nil); r.status != 404 {
		t.Errorf("cross-tenant get: %d", r.status)
	}
	if r := b.do(t, "PATCH", "/admin/tables/"+ta.ID, sb.token, map[string]any{"seats": 9}); r.status != 404 {
		t.Errorf("cross-tenant patch: %d", r.status)
	}
	if r := b.do(t, "DELETE", "/admin/zones/"+za.ID, sb.token, nil); r.status != 404 {
		t.Errorf("cross-tenant zone delete: %d", r.status)
	}
	if r := b.do(t, "POST", "/admin/tables", sb.token, map[string]any{"code": "X1", "seats": 2, "zone_id": za.ID}); r.status != 400 {
		t.Errorf("cross-tenant zone assign: %d %s", r.status, r.raw)
	}
	if r := b.do(t, "POST", "/admin/tables", sb.token, map[string]any{"code": "X1", "seats": 2}); r.status != 201 {
		t.Errorf("same code in another branch must be allowed: %d %s", r.status, r.raw)
	}
}

func TestFloorChangesAreAudited(t *testing.T) {
	f := newFixture(t)
	s := adminSession(t, f)
	r := f.do(t, "POST", "/admin/tables", s.token, map[string]any{"code": "AU1", "seats": 2})
	var tb tableBody
	must(t, json.Unmarshal(r.env.Data, &tb))
	f.do(t, "PATCH", "/admin/tables/"+tb.ID, s.token, map[string]any{"seats": 3})
	f.do(t, "DELETE", "/admin/tables/"+tb.ID, s.token, nil)
	for _, action := range []string{"table.create", "table.update", "table.delete"} {
		var n int64
		must(t, f.db.Raw(`SELECT count(*) FROM audit_logs WHERE restaurant_id = ? AND action = ? AND entity_id = ?`,
			f.restaurantID, action, tb.ID).Scan(&n).Error)
		if n != 1 {
			t.Errorf("%s audit entries: %d, want 1", action, n)
		}
	}
}
