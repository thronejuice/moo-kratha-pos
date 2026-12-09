//go:build integration

package integration

import (
	"context"
	"errors"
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
