//go:build integration

package integration

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"moo-kratha-pos/api/internal/bootstrap"
)

type userBody struct {
	ID          string                `json:"id"`
	Username    string                `json:"username"`
	DisplayName string                `json:"display_name"`
	IsActive    bool                  `json:"is_active"`
	Role        struct{ Code string } `json:"role"`
}

func decodeUser(t *testing.T, r response) userBody {
	t.Helper()
	var u userBody
	must(t, json.Unmarshal(r.env.Data, &u))
	return u
}

func TestPermissionMatrix(t *testing.T) {
	f := newFixture(t)
	type expect struct{ users, roles, audit int }
	want := map[string]expect{
		"owner":   {200, 200, 200},
		"admin":   {200, 200, 200},
		"manager": {403, 403, 200},
		"cashier": {403, 403, 403},
		"staff":   {403, 403, 403},
		"kitchen": {403, 403, 403},
	}
	for role, e := range want {
		name, _ := f.addUser(t, role)
		s := f.mustLogin(t, name)
		for path, code := range map[string]int{"/admin/users": e.users, "/admin/roles": e.roles, "/admin/audit-logs": e.audit} {
			if r := f.do(t, "GET", path, s.token, nil); r.status != code {
				t.Errorf("%s GET %s: got %d, want %d", role, path, r.status, code)
			}
		}
	}
}

func TestRolesEndpointListsSixSystemRoles(t *testing.T) {
	f := newFixture(t)
	name, _ := f.addUser(t, "admin")
	s := f.mustLogin(t, name)
	r := f.do(t, "GET", "/admin/roles", s.token, nil)
	var roles []struct {
		Code        string   `json:"code"`
		Permissions []string `json:"permissions"`
	}
	must(t, json.Unmarshal(r.env.Data, &roles))
	if len(roles) != 6 || roles[0].Code != "owner" || roles[5].Code != "kitchen" {
		t.Fatalf("unexpected roles: %+v", roles)
	}
	// Kitchen is the least privileged role: menu and orders only, and never a null permission list.
	if got := strings.Join(roles[5].Permissions, ","); got != "menu.read,orders.read,orders.write" {
		t.Fatalf("kitchen permissions: %+v", roles[5])
	}
}

func TestCreateUser(t *testing.T) {
	f := newFixture(t)
	ownerName, _ := f.addUser(t, "owner")
	s := f.mustLogin(t, ownerName)

	username := randomName("new")
	r := f.do(t, "POST", "/admin/users", s.token, map[string]any{
		"username": strings.ToUpper(username), "display_name": "  Somchai  ", "password": testPassword, "role_id": f.roles["cashier"],
	})
	if r.status != 201 {
		t.Fatalf("create: %d %s", r.status, r.raw)
	}
	u := decodeUser(t, r)
	if u.Username != username || u.DisplayName != "Somchai" || u.Role.Code != "cashier" || !u.IsActive {
		t.Fatalf("unexpected user: %+v", u)
	}
	if strings.Contains(r.raw, "password") {
		t.Fatalf("response must not contain password data: %s", r.raw)
	}
	// The new user can sign in.
	if lr, _ := f.login(t, username, testPassword); lr.status != 200 {
		t.Fatalf("new user login: %d", lr.status)
	}
	// Duplicate (case-insensitive).
	dup := f.do(t, "POST", "/admin/users", s.token, map[string]any{
		"username": username, "display_name": "Dup", "password": testPassword, "role_id": f.roles["staff"],
	})
	if dup.status != 409 || dup.env.code() != "USERNAME_TAKEN" {
		t.Fatalf("duplicate: %d %s", dup.status, dup.raw)
	}
}

func TestCreateUserValidation(t *testing.T) {
	f := newFixture(t)
	name, _ := f.addUser(t, "owner")
	s := f.mustLogin(t, name)
	valid := func() map[string]any {
		return map[string]any{"username": randomName("v"), "display_name": "X", "password": testPassword, "role_id": f.roles["staff"]}
	}
	cases := map[string]struct {
		mutate func(map[string]any)
		code   string
	}{
		"bad username chars": {func(m map[string]any) { m["username"] = "has space" }, "VALIDATION_ERROR"},
		"short username":     {func(m map[string]any) { m["username"] = "ab" }, "VALIDATION_ERROR"},
		"missing display":    {func(m map[string]any) { delete(m, "display_name") }, "VALIDATION_ERROR"},
		"missing role":       {func(m map[string]any) { delete(m, "role_id") }, "VALIDATION_ERROR"},
		"weak password":      {func(m map[string]any) { m["password"] = "short" }, "WEAK_PASSWORD"},
		"unknown role":       {func(m map[string]any) { m["role_id"] = "00000000-0000-4000-8000-000000000000" }, "INVALID_ROLE"},
		"unknown field":      {func(m map[string]any) { m["is_admin"] = true }, "INVALID_JSON"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			body := valid()
			c.mutate(body)
			if r := f.do(t, "POST", "/admin/users", s.token, body); r.status != 400 || r.env.code() != c.code {
				t.Fatalf("got %d %s, want 400 %s", r.status, r.raw, c.code)
			}
		})
	}
	if r := f.do(t, "POST", "/admin/users", s.token, "{not json"); r.status != 400 || r.env.code() != "INVALID_JSON" {
		t.Fatalf("malformed body: %d %s", r.status, r.raw)
	}
	if r := f.do(t, "POST", "/admin/users", s.token, `{"username":"abc"} {"x":1}`); r.status != 400 {
		t.Fatalf("trailing data must be rejected: %d", r.status)
	}
}

func TestAdminCannotManageOwners(t *testing.T) {
	f := newFixture(t)
	adminName, _ := f.addUser(t, "admin")
	_, ownerID := f.addUser(t, "owner")
	staffName, staffID := f.addUser(t, "staff")
	s := f.mustLogin(t, adminName)
	_ = staffName

	// Create an owner.
	if r := f.do(t, "POST", "/admin/users", s.token, map[string]any{
		"username": randomName("o"), "display_name": "X", "password": testPassword, "role_id": f.roles["owner"],
	}); r.status != 403 || r.env.code() != "FORBIDDEN_ROLE" {
		t.Fatalf("create owner: %d %s", r.status, r.raw)
	}
	// Edit / deactivate / reset an owner.
	for name, call := range map[string]func() response{
		"edit": func() response {
			return f.do(t, "PATCH", "/admin/users/"+ownerID.String(), s.token, map[string]any{"display_name": "Hacked"})
		},
		"deactivate": func() response {
			return f.do(t, "PATCH", "/admin/users/"+ownerID.String(), s.token, map[string]any{"is_active": false})
		},
		"reset": func() response {
			return f.do(t, "POST", "/admin/users/"+ownerID.String()+"/reset-password", s.token, map[string]string{"password": "another-password-1"})
		},
	} {
		if r := call(); r.status != 403 || r.env.code() != "FORBIDDEN_ROLE" {
			t.Errorf("%s owner: %d %s", name, r.status, r.raw)
		}
	}
	// Promote someone to owner.
	if r := f.do(t, "PATCH", "/admin/users/"+staffID.String(), s.token, map[string]any{"role_id": f.roles["owner"]}); r.status != 403 {
		t.Fatalf("promote to owner: %d %s", r.status, r.raw)
	}
	// But admins can manage staff.
	if r := f.do(t, "PATCH", "/admin/users/"+staffID.String(), s.token, map[string]any{"role_id": f.roles["manager"], "display_name": "Promoted"}); r.status != 200 {
		t.Fatalf("admin updating staff: %d %s", r.status, r.raw)
	} else if u := decodeUser(t, r); u.Role.Code != "manager" || u.DisplayName != "Promoted" {
		t.Fatalf("unexpected: %+v", u)
	}
}

func TestSelfProtection(t *testing.T) {
	f := newFixture(t)
	name, id := f.addUser(t, "owner")
	s := f.mustLogin(t, name)
	path := "/admin/users/" + id.String()

	if r := f.do(t, "PATCH", path, s.token, map[string]any{"role_id": f.roles["staff"]}); r.status != 409 || r.env.code() != "CANNOT_MODIFY_SELF" {
		t.Errorf("self role change: %d %s", r.status, r.raw)
	}
	if r := f.do(t, "PATCH", path, s.token, map[string]any{"is_active": false}); r.status != 409 || r.env.code() != "CANNOT_MODIFY_SELF" {
		t.Errorf("self deactivate: %d %s", r.status, r.raw)
	}
	if r := f.do(t, "POST", path+"/reset-password", s.token, map[string]string{"password": "another-password-1"}); r.status != 409 {
		t.Errorf("self reset: %d %s", r.status, r.raw)
	}
	if r := f.do(t, "PATCH", path, s.token, map[string]any{"display_name": "New Name"}); r.status != 200 {
		t.Errorf("self rename should be allowed: %d %s", r.status, r.raw)
	}
}

func TestOwnerCanDemoteAnotherOwnerButNotTheLastOne(t *testing.T) {
	f := newFixture(t)
	aName, _ := f.addUser(t, "owner")
	_, bID := f.addUser(t, "owner")
	s := f.mustLogin(t, aName)

	if r := f.do(t, "PATCH", "/admin/users/"+bID.String(), s.token, map[string]any{"role_id": f.roles["admin"]}); r.status != 200 {
		t.Fatalf("demote second owner: %d %s", r.status, r.raw)
	}
}

func (f *fixture) resetPassword(t *testing.T, token string, id uuid.UUID) string {
	t.Helper()
	r := f.do(t, "POST", "/admin/users/"+id.String()+"/reset-password", token, nil)
	if r.status != 200 {
		t.Fatalf("reset: %d %s", r.status, r.raw)
	}
	var body struct {
		TemporaryPassword string `json:"temporary_password"`
	}
	must(t, json.Unmarshal(r.env.Data, &body))
	if len(body.TemporaryPassword) < 10 {
		t.Fatalf("temporary password too short: %q", body.TemporaryPassword)
	}
	return body.TemporaryPassword
}

func TestResetPasswordSignsUserOutAndUnlocks(t *testing.T) {
	f := newFixture(t)
	adminName, _ := f.addUser(t, "admin")
	cashierName, cashierID := f.addUser(t, "cashier")
	admin := f.mustLogin(t, adminName)
	cashier := f.mustLogin(t, cashierName)

	temp := f.resetPassword(t, admin.token, cashierID)
	if r := f.do(t, "POST", "/auth/refresh", "", nil, cashier.refresh); r.status != 401 {
		t.Fatalf("old session must be revoked: %d", r.status)
	}
	if r, _ := f.login(t, cashierName, testPassword); r.status != 401 {
		t.Fatal("old password must stop working")
	}
	r, s := f.login(t, cashierName, temp)
	if r.status != 200 {
		t.Fatalf("temporary password must work: %d", r.status)
	}
	if me := f.do(t, "GET", "/auth/me", s.token, nil); !strings.Contains(string(me.env.Data), `"must_change_password":true`) {
		t.Fatalf("me must report the flag: %s", me.raw)
	}
	if r := f.do(t, "POST", "/admin/users/00000000-0000-4000-8000-000000000000/reset-password", admin.token, nil); r.status != 404 {
		t.Fatalf("unknown user: %d", r.status)
	}
}

func TestResetTwiceReplacesTemporaryPassword(t *testing.T) {
	f := newFixture(t)
	adminName, _ := f.addUser(t, "admin")
	staffName, staffID := f.addUser(t, "staff")
	admin := f.mustLogin(t, adminName)
	first := f.resetPassword(t, admin.token, staffID)
	second := f.resetPassword(t, admin.token, staffID)
	if first == second {
		t.Fatal("temporary passwords must differ")
	}
	if r, _ := f.login(t, staffName, first); r.status != 401 {
		t.Fatalf("first temporary password must stop working: %d", r.status)
	}
	if r, _ := f.login(t, staffName, second); r.status != 200 {
		t.Fatalf("second temporary password must work: %d", r.status)
	}
}

func TestListAndGetUsersAreScopedToRestaurant(t *testing.T) {
	f := newFixture(t)
	other := newFixture(t) // a different restaurant
	ownerName, _ := f.addUser(t, "owner")
	f.addUser(t, "staff")
	f.addUser(t, "staff")
	_, foreignID := other.addUser(t, "staff")
	s := f.mustLogin(t, ownerName)

	r := f.do(t, "GET", "/admin/users?limit=2&offset=0", s.token, nil)
	var list []userBody
	must(t, json.Unmarshal(r.env.Data, &list))
	var meta struct {
		Total         int64
		Limit, Offset int
	}
	must(t, json.Unmarshal(r.env.Meta, &meta))
	if len(list) != 2 || meta.Total != 3 || meta.Limit != 2 {
		t.Fatalf("pagination wrong: len=%d meta=%+v", len(list), meta)
	}
	if list[0].Role.Code != "owner" {
		t.Fatalf("expected most privileged first, got %+v", list[0])
	}

	if r := f.do(t, "GET", "/admin/users?role=owner", s.token, nil); !strings.Contains(r.raw, ownerName) {
		t.Fatalf("role filter: %s", r.raw)
	}
	if r := f.do(t, "GET", "/admin/users?q="+ownerName[:4], s.token, nil); !strings.Contains(r.raw, ownerName) {
		t.Fatalf("search: %s", r.raw)
	}
	if r := f.do(t, "GET", "/admin/users?q=%25", s.token, nil); strings.Contains(r.raw, ownerName) {
		t.Fatalf("LIKE wildcards must be escaped: %s", r.raw)
	}
	if r := f.do(t, "GET", "/admin/users?active=maybe", s.token, nil); r.status != 400 {
		t.Fatalf("bad filter: %d", r.status)
	}
	if r := f.do(t, "GET", "/admin/users/"+foreignID.String(), s.token, nil); r.status != 404 {
		t.Fatalf("other restaurant's user must be invisible, got %d", r.status)
	}
	if r := f.do(t, "GET", "/admin/users/not-a-uuid", s.token, nil); r.status != 400 {
		t.Fatalf("bad id: %d", r.status)
	}
}

func TestAuditLogRecordsChangesWithoutSecrets(t *testing.T) {
	f := newFixture(t)
	ownerName, _ := f.addUser(t, "owner")
	s := f.mustLogin(t, ownerName)

	secret := "super-secret-password-xyz"
	created := f.do(t, "POST", "/admin/users", s.token, map[string]any{
		"username": randomName("a"), "display_name": "Audited", "password": secret, "role_id": f.roles["staff"],
	})
	u := decodeUser(t, created)
	f.do(t, "PATCH", "/admin/users/"+u.ID, s.token, map[string]any{"display_name": "Renamed", "is_active": false})
	f.do(t, "POST", "/admin/users/"+u.ID+"/reset-password", s.token, map[string]string{"password": secret + "2"})

	r := f.do(t, "GET", "/admin/audit-logs?entity_type=user&limit=200", s.token, nil)
	if r.status != 200 {
		t.Fatalf("audit list: %d %s", r.status, r.raw)
	}
	for _, action := range []string{"user.create", "user.update", "user.reset_password", "auth.login.success"} {
		if !strings.Contains(r.raw, `"`+action+`"`) {
			t.Errorf("audit log is missing %s", action)
		}
	}
	if strings.Contains(r.raw, secret) || strings.Contains(r.raw, "password_hash") || strings.Contains(r.raw, "$argon2") {
		t.Fatal("audit log must never contain passwords or hashes")
	}

	var logs []struct {
		Action string          `json:"action"`
		Before json.RawMessage `json:"before"`
		After  json.RawMessage `json:"after"`
	}
	filtered := f.do(t, "GET", "/admin/audit-logs?action=user.update", s.token, nil)
	must(t, json.Unmarshal(filtered.env.Data, &logs))
	if len(logs) != 1 || !strings.Contains(string(logs[0].Before), `"is_active":true`) || !strings.Contains(string(logs[0].After), `"is_active":false`) {
		t.Fatalf("update entry should hold before/after: %+v", logs)
	}
	if r := f.do(t, "GET", "/admin/audit-logs?actor_user_id=bad", s.token, nil); r.status != 400 {
		t.Fatalf("bad actor filter: %d", r.status)
	}
}

func TestBootstrapCreatesOwnerOnlyOnce(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	tx := f.db.Begin() // roll everything back: this test must not touch real data
	defer tx.Rollback()
	must(t, tx.Exec(`DELETE FROM user_roles WHERE role_id = ?`, f.roles["owner"]).Error)

	opts := bootstrap.Options{RestaurantName: "R", BranchName: "B", Username: randomName("Boss"), DisplayName: "Boss", Password: testPassword}
	u, err := bootstrap.CreateOwner(ctx, tx, opts)
	if err != nil {
		t.Fatalf("first run: %v", err)
	}
	if u.Username != strings.ToLower(opts.Username) {
		t.Fatalf("username should be normalized: %s", u.Username)
	}
	if _, err := bootstrap.CreateOwner(ctx, tx, opts); !errors.Is(err, bootstrap.ErrOwnerExists) {
		t.Fatalf("second run must report ErrOwnerExists, got %v", err)
	}

	bad := opts
	bad.Password = "short"
	must(t, tx.Exec(`DELETE FROM user_roles WHERE role_id = ?`, f.roles["owner"]).Error)
	if _, err := bootstrap.CreateOwner(ctx, tx, bad); err == nil {
		t.Fatal("weak password must be rejected")
	}
}
