//go:build integration

package integration

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"testing"

	"github.com/google/uuid"

	"moo-kratha-pos/api/internal/id"
	"moo-kratha-pos/api/internal/users"
)

// addBranch creates another branch in the fixture's restaurant.
func (f *fixture) addBranch(t *testing.T, name string) uuid.UUID {
	t.Helper()
	bid := id.New()
	must(t, f.db.Exec(`INSERT INTO branches (id, restaurant_id, name) VALUES (?, ?, ?)`, bid, f.restaurantID, name).Error)
	return bid
}

// assignBranch lets a user enter a branch.
func (f *fixture) assignBranch(t *testing.T, userID, branchID uuid.UUID) {
	t.Helper()
	must(t, f.db.Exec(`INSERT INTO user_branches (user_id, branch_id) VALUES (?, ?)`, userID, branchID).Error)
}

func branchIDs(list []users.BranchView) map[uuid.UUID]bool {
	out := map[uuid.UUID]bool{}
	for _, b := range list {
		out[b.ID] = true
	}
	return out
}

func TestBranchesFor(t *testing.T) {
	f := newFixture(t)
	other := newFixture(t)
	other.addBranch(t, "Foreign")
	second := f.addBranch(t, "Second")
	_, cashier := f.addUser(t, "cashier")
	store := users.NewStore(f.db)
	ctx := context.Background()

	got, err := store.BranchesFor(ctx, cashier, f.restaurantID, false)
	must(t, err)
	if len(got) != 1 || got[0].ID != f.branchID {
		t.Fatalf("cashier should only see the home branch: %+v", got)
	}
	f.assignBranch(t, cashier, second)
	got, err = store.BranchesFor(ctx, cashier, f.restaurantID, false)
	must(t, err)
	if ids := branchIDs(got); len(got) != 2 || !ids[f.branchID] || !ids[second] {
		t.Fatalf("cashier should see both: %+v", got)
	}
	all, err := store.BranchesFor(ctx, cashier, f.restaurantID, true)
	must(t, err)
	if len(all) != 2 {
		t.Fatalf("all=true must list every branch of this restaurant only: %+v", all)
	}
}

func TestLoadPrincipalInRejectsForeignBranch(t *testing.T) {
	f := newFixture(t)
	second := f.addBranch(t, "Second")
	third := f.addBranch(t, "Third")
	_, cashier := f.addUser(t, "cashier")
	_, owner := f.addUser(t, "owner")
	f.assignBranch(t, cashier, second)
	store := users.NewStore(f.db)
	ctx := context.Background()

	if p, err := store.LoadPrincipalIn(ctx, cashier, second); err != nil || p.BranchID != second {
		t.Fatalf("assigned branch: %v %+v", err, p)
	}
	if p, err := store.LoadPrincipalIn(ctx, cashier, uuid.Nil); err != nil || p.BranchID != f.branchID {
		t.Fatalf("nil means home: %v %+v", err, p)
	}
	if _, err := store.LoadPrincipalIn(ctx, cashier, third); !errors.Is(err, users.ErrBranchForbidden) {
		t.Fatalf("unassigned branch must be forbidden, got %v", err)
	}
	if _, err := store.LoadPrincipalIn(ctx, cashier, id.New()); !errors.Is(err, users.ErrBranchForbidden) {
		t.Fatalf("unknown branch must be forbidden, got %v", err)
	}
	if p, err := store.LoadPrincipalIn(ctx, owner, third); err != nil || p.BranchID != third {
		t.Fatalf("owner may enter any branch of the restaurant: %v %+v", err, p)
	}
}

// meBranch returns the branch id and branch ids reported by /auth/me.
func (f *fixture) meBranch(t *testing.T, token string) (uuid.UUID, []uuid.UUID) {
	t.Helper()
	r := f.do(t, "GET", "/auth/me", token, nil)
	if r.status != 200 {
		t.Fatalf("me: %d %s", r.status, r.raw)
	}
	var me struct {
		Branch   users.BranchView   `json:"branch"`
		Branches []users.BranchView `json:"branches"`
	}
	must(t, json.Unmarshal(r.env.Data, &me))
	var ids []uuid.UUID
	for _, b := range me.Branches {
		ids = append(ids, b.ID)
	}
	return me.Branch.ID, ids
}

func (f *fixture) selectBranch(t *testing.T, token string, branch uuid.UUID, cookie *http.Cookie) response {
	t.Helper()
	return f.do(t, "POST", "/auth/select-branch", token, map[string]string{"branch_id": branch.String()}, cookie)
}

func TestSelectBranchSwitchesScope(t *testing.T) {
	f := newFixture(t)
	second := f.addBranch(t, "Second")
	name, cashier := f.addUser(t, "cashier")
	f.assignBranch(t, cashier, second)
	s := f.mustLogin(t, name)

	if cur, all := f.meBranch(t, s.token); cur != f.branchID || len(all) != 2 {
		t.Fatalf("login must start in the home branch with both listed: %v %v", cur, all)
	}
	r := f.selectBranch(t, s.token, second, s.refresh)
	if r.status != 200 {
		t.Fatalf("select: %d %s", r.status, r.raw)
	}
	var out struct {
		AccessToken string `json:"access_token"`
	}
	must(t, json.Unmarshal(r.env.Data, &out))
	if cur, _ := f.meBranch(t, out.AccessToken); cur != second {
		t.Fatalf("token must now work in the second branch, got %v", cur)
	}
	// The rotated refresh cookie remembers the branch.
	var rotated *http.Cookie
	for _, c := range r.cookies {
		if c.Name == "refresh_token" {
			rotated = c
		}
	}
	if rotated == nil {
		t.Fatal("select-branch must rotate the refresh cookie")
	}
	rr := f.do(t, "POST", "/auth/refresh", "", nil, rotated)
	must(t, json.Unmarshal(rr.env.Data, &out))
	if cur, _ := f.meBranch(t, out.AccessToken); cur != second {
		t.Fatalf("refresh must keep the chosen branch, got %v", cur)
	}
}

func TestSelectBranchForbidden(t *testing.T) {
	f := newFixture(t)
	other := newFixture(t)
	foreign := other.addBranch(t, "Foreign")
	unassigned := f.addBranch(t, "Unassigned")
	name, _ := f.addUser(t, "cashier")
	s := f.mustLogin(t, name)

	for _, b := range []uuid.UUID{unassigned, foreign} {
		if r := f.selectBranch(t, s.token, b, s.refresh); r.status != 403 || r.env.code() != "BRANCH_FORBIDDEN" {
			t.Fatalf("branch %v: %d %s", b, r.status, r.raw)
		}
	}
	if cur, _ := f.meBranch(t, s.token); cur != f.branchID {
		t.Fatal("a refused switch must not change anything")
	}
	if r := f.do(t, "POST", "/auth/select-branch", s.token, map[string]string{"branch_id": "nope"}, s.refresh); r.status != 400 {
		t.Fatalf("bad id: %d", r.status)
	}
}

func TestRemovedBranchFallsBackHome(t *testing.T) {
	f := newFixture(t)
	second := f.addBranch(t, "Second")
	name, cashier := f.addUser(t, "cashier")
	f.assignBranch(t, cashier, second)
	s := f.mustLogin(t, name)
	r := f.selectBranch(t, s.token, second, s.refresh)
	var out struct {
		AccessToken string `json:"access_token"`
	}
	must(t, json.Unmarshal(r.env.Data, &out))
	var rotated *http.Cookie
	for _, c := range r.cookies {
		if c.Name == "refresh_token" {
			rotated = c
		}
	}

	must(t, f.db.Exec(`DELETE FROM user_branches WHERE user_id = ?`, cashier).Error)
	if r := f.do(t, "GET", "/auth/me", out.AccessToken, nil); r.status != 401 {
		t.Fatalf("a token for a removed branch must be refused: %d %s", r.status, r.raw)
	}
	rr := f.do(t, "POST", "/auth/refresh", "", nil, rotated)
	if rr.status != 200 {
		t.Fatalf("refresh: %d %s", rr.status, rr.raw)
	}
	must(t, json.Unmarshal(rr.env.Data, &out))
	if cur, _ := f.meBranch(t, out.AccessToken); cur != f.branchID {
		t.Fatalf("refresh must fall back to the home branch, got %v", cur)
	}
}

type branchBody struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func TestBranchCrud(t *testing.T) {
	f := newFixture(t)
	other := newFixture(t)
	foreign := other.addBranch(t, "Foreign")
	ownerName, _ := f.addUser(t, "owner")
	cashierName, _ := f.addUser(t, "cashier")
	owner := f.mustLogin(t, ownerName)
	cashier := f.mustLogin(t, cashierName)

	r := f.do(t, "POST", "/admin/branches", owner.token, map[string]string{"name": "สาขา 2"})
	if r.status != 201 {
		t.Fatalf("create: %d %s", r.status, r.raw)
	}
	var created branchBody
	must(t, json.Unmarshal(r.env.Data, &created))
	if r := f.do(t, "PATCH", "/admin/branches/"+created.ID, owner.token, map[string]string{"name": "สาขาใหม่"}); r.status != 200 {
		t.Fatalf("rename: %d %s", r.status, r.raw)
	}
	r = f.do(t, "GET", "/admin/branches", owner.token, nil)
	var list []branchBody
	must(t, json.Unmarshal(r.env.Data, &list))
	if len(list) != 2 {
		t.Fatalf("list must show this restaurant's two branches: %+v", list)
	}
	if r := f.do(t, "PATCH", "/admin/branches/"+foreign.String(), owner.token, map[string]string{"name": "x"}); r.status != 404 {
		t.Fatalf("foreign branch: %d", r.status)
	}
	if r := f.do(t, "POST", "/admin/branches", owner.token, map[string]string{"name": " "}); r.status != 400 {
		t.Fatalf("empty name: %d", r.status)
	}
	for _, c := range []struct{ method, path string }{{"GET", "/admin/branches"}, {"POST", "/admin/branches"}} {
		if r := f.do(t, c.method, c.path, cashier.token, map[string]string{"name": "x"}); r.status != 403 {
			t.Fatalf("cashier %s %s: %d", c.method, c.path, r.status)
		}
	}
}

func TestUsersAreAssignedToBranches(t *testing.T) {
	f := newFixture(t)
	other := newFixture(t)
	foreign := other.addBranch(t, "Foreign")
	second := f.addBranch(t, "Second")
	ownerName, _ := f.addUser(t, "owner")
	owner := f.mustLogin(t, ownerName)

	create := func(branches []uuid.UUID) response {
		return f.do(t, "POST", "/admin/users", owner.token, map[string]any{
			"username": randomName("b"), "display_name": "Nok", "password": testPassword, "role_id": f.roles["cashier"], "branch_ids": branches,
		})
	}
	r := create([]uuid.UUID{second, f.branchID})
	if r.status != 201 {
		t.Fatalf("create: %d %s", r.status, r.raw)
	}
	var u struct {
		ID       string       `json:"id"`
		Branches []branchBody `json:"branches"`
	}
	must(t, json.Unmarshal(r.env.Data, &u))
	if len(u.Branches) != 2 {
		t.Fatalf("both branches must be listed: %+v", u.Branches)
	}
	uid := uuid.MustParse(u.ID)
	store := users.NewStore(f.db)
	if p, err := store.LoadPrincipal(context.Background(), uid); err != nil || p.BranchID != second {
		t.Fatalf("the first id is the home branch: %v %+v", err, p)
	}

	if r := create([]uuid.UUID{foreign}); r.status != 400 {
		t.Fatalf("foreign branch must be refused: %d %s", r.status, r.raw)
	}
	if r := create([]uuid.UUID{}); r.status != 201 {
		t.Fatalf("no list = the actor's branch: %d %s", r.status, r.raw)
	}

	if r := f.do(t, "PATCH", "/admin/users/"+u.ID, owner.token, map[string]any{"branch_ids": []uuid.UUID{f.branchID}}); r.status != 200 {
		t.Fatalf("patch: %d %s", r.status, r.raw)
	}
	got, err := store.BranchesFor(context.Background(), uid, f.restaurantID, false)
	must(t, err)
	if len(got) != 1 || got[0].ID != f.branchID {
		t.Fatalf("only the first branch must remain: %+v", got)
	}
	if r := f.do(t, "PATCH", "/admin/users/"+u.ID, owner.token, map[string]any{"branch_ids": []uuid.UUID{}}); r.status != 400 {
		t.Fatalf("empty list: %d", r.status)
	}
	if r := f.do(t, "PATCH", "/admin/users/"+u.ID, owner.token, map[string]any{"branch_ids": []uuid.UUID{foreign}}); r.status != 400 {
		t.Fatalf("foreign branch on patch: %d", r.status)
	}
	before := len(got)
	got, _ = store.BranchesFor(context.Background(), uid, f.restaurantID, false)
	if len(got) != before {
		t.Fatal("refused updates must change nothing")
	}
}

func TestBranchIDsNeedBranchesWrite(t *testing.T) {
	f := newFixture(t)
	second := f.addBranch(t, "Second")
	// A role with users.write but not branches.write: grant it to the manager for this test only.
	must(t, f.db.Exec(`INSERT INTO role_permissions (role_id, permission_code) VALUES (?, 'users.write') ON CONFLICT DO NOTHING`, f.roles["manager"]).Error)
	t.Cleanup(func() {
		_ = f.db.Exec(`DELETE FROM role_permissions WHERE role_id = ? AND permission_code = 'users.write'`, f.roles["manager"]).Error
	})
	name, _ := f.addUser(t, "manager")
	m := f.mustLogin(t, name)
	r := f.do(t, "POST", "/admin/users", m.token, map[string]any{
		"username": randomName("b"), "display_name": "Nok", "password": testPassword, "role_id": f.roles["staff"], "branch_ids": []uuid.UUID{second},
	})
	if r.status != 403 {
		t.Fatalf("assigning branches needs branches.write: %d %s", r.status, r.raw)
	}
}

func TestSelectBranchNeedsYourOwnLiveRefreshCookie(t *testing.T) {
	f := newFixture(t)
	second := f.addBranch(t, "Second")
	aName, aID := f.addUser(t, "cashier")
	bName, bID := f.addUser(t, "cashier")
	f.assignBranch(t, aID, second)
	f.assignBranch(t, bID, second)
	a := f.mustLogin(t, aName)
	b := f.mustLogin(t, bName)

	if r := f.selectBranch(t, a.token, second, b.refresh); r.status != 401 {
		t.Fatalf("another user's refresh cookie must not be accepted: %d %s", r.status, r.raw)
	}
	if r := f.do(t, "POST", "/auth/select-branch", a.token, map[string]string{"branch_id": second.String()}); r.status != 401 {
		t.Fatalf("no refresh cookie: %d", r.status)
	}
	// A rotated (revoked) cookie is refused.
	r := f.selectBranch(t, a.token, second, a.refresh)
	if r.status != 200 {
		t.Fatalf("select: %d %s", r.status, r.raw)
	}
	if r := f.selectBranch(t, a.token, second, a.refresh); r.status != 401 {
		t.Fatalf("a used refresh cookie must be refused: %d", r.status)
	}
}
