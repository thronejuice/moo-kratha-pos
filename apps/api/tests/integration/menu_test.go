//go:build integration

package integration

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"
)

type categoryBody struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type itemBody struct {
	ID          string  `json:"id"`
	CategoryID  string  `json:"category_id"`
	Name        string  `json:"name"`
	PricingType string  `json:"pricing_type"`
	Price       float64 `json:"price"`
	ImageURL    *string `json:"image_url"`
	IsActive    bool    `json:"is_active"`
}

func (f *fixture) newCategory(t *testing.T, token, name string) categoryBody {
	t.Helper()
	r := f.do(t, "POST", "/admin/menu-categories", token, map[string]any{"name": name})
	if r.status != 201 {
		t.Fatalf("create category: %d %s", r.status, r.raw)
	}
	var c categoryBody
	must(t, json.Unmarshal(r.env.Data, &c))
	return c
}

func (f *fixture) newItem(t *testing.T, token string, body map[string]any) itemBody {
	t.Helper()
	r := f.do(t, "POST", "/admin/menu-items", token, body)
	if r.status != 201 {
		t.Fatalf("create item: %d %s", r.status, r.raw)
	}
	var it itemBody
	must(t, json.Unmarshal(r.env.Data, &it))
	return it
}

func testPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.NRGBA{R: 200, G: 30, B: 30, A: 255})
		}
	}
	var b bytes.Buffer
	must(t, png.Encode(&b, img))
	return b.Bytes()
}

func TestMenuPermissionMatrix(t *testing.T) {
	f := newFixture(t)
	type expect struct{ read, write int }
	want := map[string]expect{
		"owner": {200, 201}, "admin": {200, 201}, "manager": {200, 201},
		"cashier": {200, 403}, "staff": {200, 403}, "kitchen": {200, 403},
	}
	for role, e := range want {
		name, _ := f.addUser(t, role)
		s := f.mustLogin(t, name)
		for _, path := range []string{"/admin/menu-categories", "/admin/menu-items"} {
			if r := f.do(t, "GET", path, s.token, nil); r.status != e.read {
				t.Errorf("%s GET %s: got %d, want %d", role, path, r.status, e.read)
			}
		}
		if r := f.do(t, "POST", "/admin/menu-categories", s.token, map[string]any{"name": "C-" + role}); r.status != e.write {
			t.Errorf("%s POST category: got %d, want %d", role, r.status, e.write)
		}
	}
	if r := f.do(t, "GET", "/admin/menu-items", "", nil); r.status != 401 {
		t.Errorf("unauthenticated: %d", r.status)
	}
}

func TestCategoryRules(t *testing.T) {
	f := newFixture(t)
	s := adminSession(t, f)
	cat := f.newCategory(t, s.token, "  เนื้อหมู ")
	if cat.Name != "เนื้อหมู" {
		t.Errorf("name should be trimmed: %q", cat.Name)
	}
	if r := f.do(t, "POST", "/admin/menu-categories", s.token, map[string]any{"name": "เนื้อหมู"}); r.status != 409 || r.env.code() != "CATEGORY_NAME_TAKEN" {
		t.Errorf("duplicate: %d %s", r.status, r.raw)
	}
	if r := f.do(t, "POST", "/admin/menu-categories", s.token, map[string]any{"name": "  "}); r.status != 400 {
		t.Errorf("blank: %d", r.status)
	}
	f.newItem(t, s.token, map[string]any{"category_id": cat.ID, "name": "สามชั้น"})
	if r := f.do(t, "DELETE", "/admin/menu-categories/"+cat.ID, s.token, nil); r.status != 409 || r.env.code() != "CATEGORY_NOT_EMPTY" {
		t.Errorf("delete non-empty: %d %s", r.status, r.raw)
	}
	empty := f.newCategory(t, s.token, "ว่าง")
	if r := f.do(t, "DELETE", "/admin/menu-categories/"+empty.ID, s.token, nil); r.status != 204 {
		t.Errorf("delete empty: %d", r.status)
	}
	if r := f.do(t, "PATCH", "/admin/menu-categories/"+cat.ID, s.token, map[string]any{"is_active": false, "sort_order": 3}); r.status != 200 {
		t.Errorf("update: %d %s", r.status, r.raw)
	}
}

func TestItemPricingRules(t *testing.T) {
	f := newFixture(t)
	s := adminSession(t, f)
	cat := f.newCategory(t, s.token, "เครื่องดื่ม")

	included := f.newItem(t, s.token, map[string]any{"category_id": cat.ID, "name": "น้ำเปล่า"})
	if included.PricingType != "included" || included.Price != 0 || included.ImageURL != nil || !included.IsActive {
		t.Errorf("defaults wrong: %+v", included)
	}
	extra := f.newItem(t, s.token, map[string]any{"category_id": cat.ID, "name": "เบียร์", "pricing_type": "extra", "price": 65.5})
	if extra.Price != 65.5 {
		t.Errorf("price: %v", extra.Price)
	}

	for name, tc := range map[string]struct {
		body   map[string]any
		status int
		code   string
	}{
		"included with price":   {map[string]any{"category_id": cat.ID, "name": "a", "price": 10}, 400, "VALIDATION_ERROR"},
		"three decimals":        {map[string]any{"category_id": cat.ID, "name": "b", "pricing_type": "extra", "price": 10.001}, 400, "VALIDATION_ERROR"},
		"negative":              {map[string]any{"category_id": cat.ID, "name": "c", "pricing_type": "extra", "price": -1}, 400, "VALIDATION_ERROR"},
		"too expensive":         {map[string]any{"category_id": cat.ID, "name": "d", "pricing_type": "extra", "price": 1000001}, 400, "VALIDATION_ERROR"},
		"bad pricing type":      {map[string]any{"category_id": cat.ID, "name": "e", "pricing_type": "free"}, 400, "VALIDATION_ERROR"},
		"unknown category":      {map[string]any{"category_id": "0198a000-0000-7000-8000-000000000000", "name": "f"}, 400, "INVALID_CATEGORY"},
		"missing category":      {map[string]any{"name": "g"}, 400, "VALIDATION_ERROR"},
		"blank name":            {map[string]any{"category_id": cat.ID, "name": "  "}, 400, "VALIDATION_ERROR"},
		"duplicate name in cat": {map[string]any{"category_id": cat.ID, "name": "เบียร์"}, 409, "ITEM_NAME_TAKEN"},
		"unknown field":         {map[string]any{"category_id": cat.ID, "name": "h", "stock": 1}, 400, "INVALID_JSON"},
		"description too long":  {map[string]any{"category_id": cat.ID, "name": "i", "description": strings.Repeat("x", 1001)}, 400, "VALIDATION_ERROR"},
	} {
		if r := f.do(t, "POST", "/admin/menu-items", s.token, tc.body); r.status != tc.status || r.env.code() != tc.code {
			t.Errorf("%s: got %d %s, want %d %s", name, r.status, r.env.code(), tc.status, tc.code)
		}
	}

	// Switching an extra item to included resets its price; including a price at the same time is rejected.
	if r := f.do(t, "PATCH", "/admin/menu-items/"+extra.ID, s.token, map[string]any{"pricing_type": "included", "price": 5}); r.status != 400 {
		t.Errorf("included+price: %d", r.status)
	}
	r := f.do(t, "PATCH", "/admin/menu-items/"+extra.ID, s.token, map[string]any{"pricing_type": "included"})
	var upd itemBody
	must(t, json.Unmarshal(r.env.Data, &upd))
	if r.status != 200 || upd.Price != 0 || upd.PricingType != "included" {
		t.Errorf("switch to included: %d %+v", r.status, upd)
	}
	// An included item cannot be given a price without becoming extra.
	if r := f.do(t, "PATCH", "/admin/menu-items/"+included.ID, s.token, map[string]any{"price": 9}); r.status != 400 {
		t.Errorf("price on included: %d", r.status)
	}
	if r := f.do(t, "PATCH", "/admin/menu-items/"+included.ID, s.token, map[string]any{"pricing_type": "extra", "price": 9.25}); r.status != 200 {
		t.Errorf("become extra: %d %s", r.status, r.raw)
	}
}

func TestItemListFilters(t *testing.T) {
	f := newFixture(t)
	s := adminSession(t, f)
	a, b := f.newCategory(t, s.token, "A"), f.newCategory(t, s.token, "B")
	f.newItem(t, s.token, map[string]any{"category_id": a.ID, "name": "หมูสามชั้น"})
	f.newItem(t, s.token, map[string]any{"category_id": b.ID, "name": "โค้ก", "pricing_type": "extra", "price": 20})
	off := f.newItem(t, s.token, map[string]any{"category_id": b.ID, "name": "สไปรท์", "pricing_type": "extra", "price": 20})
	f.do(t, "PATCH", "/admin/menu-items/"+off.ID, s.token, map[string]any{"is_active": false})

	count := func(query string) int {
		r := f.do(t, "GET", "/admin/menu-items"+query, s.token, nil)
		if r.status != 200 {
			t.Fatalf("%s: %d %s", query, r.status, r.raw)
		}
		var items []itemBody
		must(t, json.Unmarshal(r.env.Data, &items))
		return len(items)
	}
	for q, want := range map[string]int{
		"": 3, "?category_id=" + b.ID: 2, "?pricing_type=extra": 2, "?pricing_type=included": 1,
		"?active=true": 2, "?active=false": 1, "?q=" + "หมู": 1, "?q=%25": 0,
	} {
		if got := count(q); got != want {
			t.Errorf("%q: got %d, want %d", q, got, want)
		}
	}
	for _, bad := range []string{"?pricing_type=x", "?active=maybe", "?category_id=nope"} {
		if r := f.do(t, "GET", "/admin/menu-items"+bad, s.token, nil); r.status != 400 {
			t.Errorf("%s: %d", bad, r.status)
		}
	}
}

func TestImageUploadServeReplaceRemove(t *testing.T) {
	f := newFixture(t)
	s := adminSession(t, f)
	cat := f.newCategory(t, s.token, "C")
	it := f.newItem(t, s.token, map[string]any{"category_id": cat.ID, "name": "I"})

	r := f.upload(t, "PUT", "/admin/menu-items/"+it.ID+"/image", s.token, "image", "pic.png", testPNG(t, 1600, 900))
	if r.status != 200 {
		t.Fatalf("upload: %d %s", r.status, r.raw)
	}
	var got itemBody
	must(t, json.Unmarshal(r.env.Data, &got))
	if got.ImageURL == nil || !strings.HasPrefix(*got.ImageURL, "/api/v1/media/menu/") || !strings.HasSuffix(*got.ImageURL, ".jpg") {
		t.Fatalf("image url: %v", got.ImageURL)
	}
	first := strings.TrimPrefix(*got.ImageURL, "/api/v1")

	// Public, served as JPEG with safe headers, no auth needed.
	img := f.do(t, "GET", first, "", nil)
	if img.status != 200 {
		t.Fatalf("serve: %d", img.status)
	}
	cfg, format, err := image.DecodeConfig(strings.NewReader(img.raw))
	if err != nil || format != "jpeg" || cfg.Width != 800 || cfg.Height != 450 {
		t.Errorf("served image: %v %q %+v", err, format, cfg)
	}

	// Replacing swaps the file; the old one disappears.
	r = f.upload(t, "PUT", "/admin/menu-items/"+it.ID+"/image", s.token, "image", "new.png", testPNG(t, 100, 100))
	must(t, json.Unmarshal(r.env.Data, &got))
	if r.status != 200 || strings.TrimPrefix(*got.ImageURL, "/api/v1") == first {
		t.Fatalf("replace: %d %s", r.status, r.raw)
	}
	if old := f.do(t, "GET", first, "", nil); old.status != 404 {
		t.Errorf("old image should be gone: %d", old.status)
	}

	r = f.do(t, "DELETE", "/admin/menu-items/"+it.ID+"/image", s.token, nil)
	must(t, json.Unmarshal(r.env.Data, &got))
	if r.status != 200 || got.ImageURL != nil {
		t.Errorf("remove: %d %s", r.status, r.raw)
	}
	if r := f.do(t, "DELETE", "/admin/menu-items/"+it.ID+"/image", s.token, nil); r.status != 200 {
		t.Errorf("removing again should be a no-op: %d", r.status)
	}
}

func TestImageRejections(t *testing.T) {
	f := newFixture(t)
	s := adminSession(t, f)
	cat := f.newCategory(t, s.token, "C")
	it := f.newItem(t, s.token, map[string]any{"category_id": cat.ID, "name": "I"})
	path := "/admin/menu-items/" + it.ID + "/image"

	cases := map[string]struct {
		field, name string
		data        []byte
		status      int
		code        string
	}{
		"html named .png":  {"image", "x.png", []byte("<html><script>alert(1)</script></html>"), 415, "IMAGE_UNSUPPORTED"},
		"svg":              {"image", "x.svg", []byte(`<svg xmlns="http://www.w3.org/2000/svg"/>`), 415, "IMAGE_UNSUPPORTED"},
		"gif":              {"image", "x.gif", []byte("GIF89a\x01\x00\x01\x00\x00\x00\x00;"), 415, "IMAGE_UNSUPPORTED"},
		"truncated png":    {"image", "x.png", testPNG(t, 50, 50)[:50], 400, "IMAGE_CORRUPT"},
		"too large":        {"image", "x.png", append(testPNG(t, 10, 10), make([]byte, 2<<20)...), 413, "IMAGE_TOO_LARGE"},
		"wrong field name": {"file", "x.png", testPNG(t, 10, 10), 400, "VALIDATION_ERROR"},
	}
	for name, c := range cases {
		r := f.upload(t, "PUT", path, s.token, c.field, c.name, c.data)
		if r.status != c.status || r.env.code() != c.code {
			t.Errorf("%s: got %d %s, want %d %s", name, r.status, r.env.code(), c.status, c.code)
		}
	}
	// None of the failed uploads may have attached an image.
	r := f.do(t, "GET", "/admin/menu-items/"+it.ID, s.token, nil)
	var got itemBody
	must(t, json.Unmarshal(r.env.Data, &got))
	if got.ImageURL != nil {
		t.Errorf("failed uploads must not set an image: %v", got.ImageURL)
	}

	// Permissions: a cashier cannot upload.
	name, _ := f.addUser(t, "cashier")
	cs := f.mustLogin(t, name)
	if r := f.upload(t, "PUT", path, cs.token, "image", "x.png", testPNG(t, 10, 10)); r.status != 403 {
		t.Errorf("cashier upload: %d", r.status)
	}
	if r := f.do(t, "GET", "/media/menu/../../etc/passwd", "", nil); r.status != 404 {
		t.Errorf("traversal: %d", r.status)
	}
	if r := f.do(t, "GET", "/media/menu/0198a000-0000-7000-8000-000000000000.jpg", "", nil); r.status != 404 {
		t.Errorf("missing image: %d", r.status)
	}
}

func TestDeleteItemRemovesImageAndAudits(t *testing.T) {
	f := newFixture(t)
	s := adminSession(t, f)
	cat := f.newCategory(t, s.token, "C")
	it := f.newItem(t, s.token, map[string]any{"category_id": cat.ID, "name": "I"})
	r := f.upload(t, "PUT", "/admin/menu-items/"+it.ID+"/image", s.token, "image", "p.png", testPNG(t, 20, 20))
	var got itemBody
	must(t, json.Unmarshal(r.env.Data, &got))
	url := strings.TrimPrefix(*got.ImageURL, "/api/v1")

	if r := f.do(t, "DELETE", "/admin/menu-items/"+it.ID, s.token, nil); r.status != 204 {
		t.Fatalf("delete: %d %s", r.status, r.raw)
	}
	if r := f.do(t, "GET", url, "", nil); r.status != 404 {
		t.Errorf("image should be removed with the item: %d", r.status)
	}
	if r := f.do(t, "GET", "/admin/menu-items/"+it.ID, s.token, nil); r.status != 404 {
		t.Errorf("item should be gone: %d", r.status)
	}
	for _, action := range []string{"menu.item.create", "menu.item.image.set", "menu.item.delete"} {
		var n int64
		must(t, f.db.Raw(`SELECT count(*) FROM audit_logs WHERE restaurant_id = ? AND action = ? AND entity_id = ?`,
			f.restaurantID, action, it.ID).Scan(&n).Error)
		if n != 1 {
			t.Errorf("%s audit entries: %d, want 1", action, n)
		}
	}
}

func TestMenuIsScopedToRestaurant(t *testing.T) {
	a, b := newFixture(t), newFixture(t)
	sa, sb := adminSession(t, a), adminSession(t, b)
	cat := a.newCategory(t, sa.token, "Private")
	it := a.newItem(t, sa.token, map[string]any{"category_id": cat.ID, "name": "Secret"})

	if r := b.do(t, "GET", "/admin/menu-items/"+it.ID, sb.token, nil); r.status != 404 {
		t.Errorf("cross-tenant get: %d", r.status)
	}
	if r := b.do(t, "PATCH", "/admin/menu-items/"+it.ID, sb.token, map[string]any{"name": "x"}); r.status != 404 {
		t.Errorf("cross-tenant patch: %d", r.status)
	}
	if r := b.upload(t, "PUT", "/admin/menu-items/"+it.ID+"/image", sb.token, "image", "p.png", testPNG(t, 10, 10)); r.status != 404 {
		t.Errorf("cross-tenant upload: %d", r.status)
	}
	if r := b.do(t, "POST", "/admin/menu-items", sb.token, map[string]any{"category_id": cat.ID, "name": "x"}); r.status != 400 {
		t.Errorf("cross-tenant category: %d", r.status)
	}
	if r := b.do(t, "DELETE", "/admin/menu-categories/"+cat.ID, sb.token, nil); r.status != 404 {
		t.Errorf("cross-tenant category delete: %d", r.status)
	}
	b.newCategory(t, sb.token, "Private") // same name in another restaurant is fine
}
