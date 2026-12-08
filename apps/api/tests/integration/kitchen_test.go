//go:build integration

package integration

import (
	"testing"
)

type kitchenBody struct {
	Orders []kitchenOrder `json:"orders"`
	Served []kitchenOrder `json:"served"`
}

type kitchenOrder struct {
	TableCode string `json:"table_code"`
	Status    string `json:"status"`
	Items     []struct {
		ID      string `json:"id"`
		Status  string `json:"status"`
		Station string `json:"station"`
	} `json:"items"`
}

func (o orderFixture) kitchen(t *testing.T, token string) kitchenBody {
	t.Helper()
	r := o.f.do(t, "GET", "/pos/kitchen", token, nil)
	if r.status != 200 {
		t.Fatalf("kitchen: %d %s", r.status, r.raw)
	}
	return decode[kitchenBody](t, r)
}

func (o orderFixture) move(t *testing.T, token, itemID, status string) response {
	t.Helper()
	return o.f.do(t, "PATCH", "/pos/order-items/"+itemID+"/status", token, map[string]any{"status": status})
}

func TestKitchenBoardFollowsOrdersThroughReady(t *testing.T) {
	o := newOrderFixture(t)
	name, _ := o.f.addUser(t, "kitchen")
	cook := o.f.mustLogin(t, name).token
	must(t, o.f.db.Exec(`UPDATE menu_categories SET station = 'บาร์' WHERE restaurant_id = ?`, o.f.restaurantID).Error)

	placed := o.mustPlace(t, line(o.pf.water, 1), line(o.pf.beer, 1))
	b := o.kitchen(t, cook)
	if len(b.Orders) != 1 || b.Orders[0].TableCode != "T1" || len(b.Orders[0].Items) != 2 || b.Orders[0].Items[0].Station != "บาร์" {
		t.Fatalf("board: %+v", b)
	}
	first, second := placed.Items[0].ID, placed.Items[1].ID

	if r := o.move(t, cook, first, "ready"); r.env.code() != "INVALID_TRANSITION" {
		t.Fatalf("pending cannot jump to ready: %d %s", r.status, r.raw)
	}
	for _, id := range []string{first, second} {
		for _, s := range []string{"preparing", "ready"} {
			if r := o.move(t, cook, id, s); r.status != 200 {
				t.Fatalf("%s: %d %s", s, r.status, r.raw)
			}
		}
	}
	if b = o.kitchen(t, cook); b.Orders[0].Status != "ready" {
		t.Fatalf("all ready: %+v", b.Orders[0])
	}
	// a started dish that gets cancelled stays visible for a while; one never started does not
	if r := o.f.do(t, "POST", "/pos/order-items/"+second+"/cancel", o.admin.token, map[string]any{"reason": "ลูกค้าเปลี่ยนใจ"}); r.status != 200 {
		t.Fatalf("cancel: %d %s", r.status, r.raw)
	}
	fresh := o.mustPlace(t, line(o.pf.water, 1))
	o.f.do(t, "POST", "/pos/order-items/"+fresh.Items[0].ID+"/cancel", o.admin.token, map[string]any{})
	if b = o.kitchen(t, cook); len(b.Orders) != 1 || len(b.Orders[0].Items) != 2 || b.Orders[0].Items[1].Status != "cancelled" {
		t.Fatalf("after cancelling: %+v", b.Orders)
	}

	if r := o.move(t, cook, first, "served"); r.status != 200 {
		t.Fatalf("served: %d %s", r.status, r.raw)
	}
	b = o.kitchen(t, cook)
	if len(b.Served) != 1 || b.Served[0].Status != "served" {
		t.Fatalf("served list: %+v", b)
	}
}

func TestCategoryStationIsSaved(t *testing.T) {
	o := newOrderFixture(t)
	r := o.f.do(t, "POST", "/admin/menu-categories", o.admin.token, map[string]any{"name": "เครื่องดื่มสด", "station": " บาร์ "})
	got := decode[struct {
		ID      string `json:"id"`
		Station string `json:"station"`
	}](t, r)
	if r.status != 201 || got.Station != "บาร์" {
		t.Fatalf("create: %d %s", r.status, r.raw)
	}
	r = o.f.do(t, "PATCH", "/admin/menu-categories/"+got.ID, o.admin.token, map[string]any{"station": ""})
	if r.status != 200 || decode[struct {
		Station string `json:"station"`
	}](t, r).Station != "" {
		t.Fatalf("clear: %d %s", r.status, r.raw)
	}
}
