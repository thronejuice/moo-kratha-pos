//go:build integration

package integration

import (
	"testing"
)

type salesBody struct {
	Days []struct {
		Date  string  `json:"date"`
		Total float64 `json:"total"`
	} `json:"days"`
	Totals struct {
		Bills    int     `json:"bills"`
		Guests   int     `json:"guests"`
		Subtotal float64 `json:"subtotal"`
		Discount float64 `json:"discount"`
		Total    float64 `json:"total"`
		Cash     float64 `json:"cash"`
		Transfer float64 `json:"transfer"`
	} `json:"totals"`
	Voids []struct {
		Amount float64 `json:"amount"`
		Method string  `json:"method"`
		Reason string  `json:"reason"`
	} `json:"voids"`
}

type menuReportBody struct {
	Items []struct {
		MenuItemID string  `json:"menu_item_id"`
		Quantity   int     `json:"quantity"`
		Revenue    float64 `json:"revenue"`
	} `json:"items"`
}

type usageBody struct {
	Tables []struct {
		TableCode string `json:"table_code"`
	} `json:"tables"`
	Totals struct {
		Sessions   int     `json:"sessions"`
		AvgMinutes float64 `json:"avg_minutes"`
		Overtime   int     `json:"overtime"`
		Extended   int     `json:"extended"`
	} `json:"totals"`
}

func TestReportsCoverCompletedSessionsByBusinessDay(t *testing.T) {
	o := newOrderFixture(t)
	o.readyToPay(t) // 2 beers + 1 water, total 877.50
	disc := map[string]any{"kind": "amount", "value": 77.5, "reason": "birthday"}
	if r := o.f.do(t, "PUT", "/pos/sessions/"+o.sess.ID+"/discount", o.admin.token, disc); r.status != 200 {
		t.Fatalf("discount: %d %s", r.status, r.raw)
	}
	// a cash payment that was a mistake, voided, then paid by transfer
	wrong := decode[paymentBody](t, o.post(t, o.admin.token, "/payments", map[string]any{"method": "cash", "received": 800}))
	if r := o.f.do(t, "POST", "/pos/payments/"+wrong.ID+"/void", o.admin.token, map[string]any{"reason": "ผิดช่องทาง"}); r.status != 200 {
		t.Fatalf("void: %d %s", r.status, r.raw)
	}
	o.post(t, o.admin.token, "/payments", map[string]any{"method": "transfer"})
	if r := o.post(t, o.admin.token, "/close", nil); r.status != 200 {
		t.Fatalf("close: %d %s", r.status, r.raw)
	}
	// 01:30 on 6 March (tests run in UTC) still belongs to 5 March; the sitting lasted 100 minutes, past its end
	must(t, o.f.db.Exec(`UPDATE dining_sessions SET started_at = '2026-03-05T23:50:00Z', expires_at = '2026-03-06T01:20:00Z',
		closed_at = '2026-03-06T01:30:00Z' WHERE id = ?`, o.sess.ID).Error)
	must(t, o.f.db.Exec(`UPDATE payments SET voided_at = '2026-03-06T01:00:00Z' WHERE id = ?`, wrong.ID).Error)

	get := func(path, day string) response {
		r := o.f.do(t, "GET", "/reports/"+path+"?from="+day+"&to="+day, o.admin.token, nil)
		if r.status != 200 {
			t.Fatalf("%s: %d %s", path, r.status, r.raw)
		}
		return r
	}

	s := decode[salesBody](t, get("sales", "2026-03-05"))
	if len(s.Days) != 1 || s.Days[0].Date != "2026-03-05" || s.Days[0].Total != 800 {
		t.Fatalf("days: %+v", s.Days)
	}
	tot := s.Totals
	if tot.Bills != 1 || tot.Guests == 0 || tot.Subtotal != 877.5 || tot.Discount != 77.5 || tot.Total != 800 ||
		tot.Cash != 0 || tot.Transfer != 800 {
		t.Fatalf("totals: %+v", tot)
	}
	if len(s.Voids) != 1 || s.Voids[0].Method != "cash" || s.Voids[0].Amount != 800 || s.Voids[0].Reason != "ผิดช่องทาง" {
		t.Fatalf("voids: %+v", s.Voids)
	}

	m := decode[menuReportBody](t, get("menu-performance", "2026-03-05"))
	if len(m.Items) != 2 || m.Items[0].MenuItemID != o.pf.beer || m.Items[0].Quantity != 2 || m.Items[0].Revenue != 130 ||
		m.Items[1].Quantity != 1 || m.Items[1].Revenue != 0 {
		t.Fatalf("menu: %+v", m.Items)
	}

	u := decode[usageBody](t, get("table-usage", "2026-03-05"))
	if len(u.Tables) != 1 || u.Tables[0].TableCode != "T1" || u.Totals.Sessions != 1 || u.Totals.AvgMinutes != 100 ||
		u.Totals.Overtime != 1 || u.Totals.Extended != 0 {
		t.Fatalf("usage: %+v", u)
	}

	// the day after holds nothing
	if next := decode[salesBody](t, get("sales", "2026-03-06")); len(next.Days) != 0 || next.Totals.Bills != 0 || len(next.Voids) != 0 {
		t.Fatalf("next day: %+v", next)
	}
	if empty := decode[usageBody](t, get("table-usage", "2026-03-06")); len(empty.Tables) != 0 || empty.Totals.Sessions != 0 {
		t.Fatalf("empty usage: %+v", empty)
	}

	// another restaurant sees none of it
	other := newOrderFixture(t)
	r := other.f.do(t, "GET", "/reports/sales?from=2026-03-05&to=2026-03-05", other.admin.token, nil)
	if got := decode[salesBody](t, r); got.Totals.Bills != 0 || len(got.Voids) != 0 {
		t.Fatalf("leaked across restaurants: %s", r.raw)
	}
}

func TestReportPermissionsAndRange(t *testing.T) {
	o := newOrderFixture(t)
	url := "/reports/sales?from=2026-03-05&to=2026-03-05"
	for role, want := range map[string]int{"owner": 200, "admin": 200, "manager": 200, "cashier": 403, "staff": 403, "kitchen": 403} {
		name, _ := o.f.addUser(t, role)
		if r := o.f.do(t, "GET", url, o.f.mustLogin(t, name).token, nil); r.status != want {
			t.Errorf("%s: got %d, want %d", role, r.status, want)
		}
	}
	if r := o.f.do(t, "GET", url, "", nil); r.status != 401 {
		t.Errorf("anonymous: %d", r.status)
	}
	if r := o.f.do(t, "GET", "/reports/sales", o.admin.token, nil); r.status != 400 {
		t.Errorf("no range: %d %s", r.status, r.raw)
	}
}

func TestAuditLogDateFilter(t *testing.T) {
	o := newOrderFixture(t) // opening the table and the setup already wrote audit records
	count := func(query string) int {
		r := o.f.do(t, "GET", "/admin/audit-logs"+query, o.admin.token, nil)
		if r.status != 200 {
			t.Fatalf("audit %s: %d %s", query, r.status, r.raw)
		}
		return len(decode[[]struct{}](t, r))
	}
	if count("") == 0 || count("?from=2000-01-01&to=2999-01-01") != count("") {
		t.Fatalf("a wide range must keep everything")
	}
	if count("?to=2000-01-01") != 0 || count("?from=2999-01-01") != 0 {
		t.Fatalf("a range outside the records must be empty")
	}
	// each record names who did it, and can be narrowed to that person
	name, uid := o.f.addUser(t, "manager")
	manager := o.f.mustLogin(t, name).token
	r := o.f.do(t, "GET", "/admin/audit-logs?actor_user_id="+uid.String(), manager, nil)
	logs := decode[[]struct {
		ActorName string `json:"actor_name"`
	}](t, r)
	var want string
	must(t, o.f.db.Raw(`SELECT display_name FROM users WHERE id = ?`, uid).Scan(&want).Error)
	if len(logs) != 1 || logs[0].ActorName != want { // the sign-in
		t.Fatalf("manager's records: %s", r.raw)
	}
	if r := o.f.do(t, "GET", "/admin/audit-logs?from=yesterday", o.admin.token, nil); r.status != 400 {
		t.Errorf("bad date: %d", r.status)
	}
}
