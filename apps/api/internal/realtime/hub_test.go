package realtime

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestTicketWorksOnceAndExpires(t *testing.T) {
	now := time.Now()
	h := New(Options{TicketTTL: 30 * time.Second, Now: func() time.Time { return now }})
	id := &Identity{Staff: true, UserID: uuid.New(), BranchID: uuid.New()}

	tok, exp, err := h.IssueTicket(id)
	if err != nil || !exp.Equal(now.Add(30*time.Second)) {
		t.Fatalf("issue: %v %v", err, exp)
	}
	if got, ok := h.tickets.redeem(tok); !ok || got != id {
		t.Fatal("first use must succeed with the same identity")
	}
	if _, ok := h.tickets.redeem(tok); ok {
		t.Fatal("a ticket must not work twice")
	}

	tok, _, _ = h.IssueTicket(id)
	now = now.Add(31 * time.Second)
	if _, ok := h.tickets.redeem(tok); ok {
		t.Fatal("an expired ticket must be refused")
	}
	if _, ok := h.tickets.redeem("unknown"); ok {
		t.Fatal("unknown ticket accepted")
	}
}

func TestAudienceMatches(t *testing.T) {
	branch, other, sess := uuid.New(), uuid.New(), uuid.New()
	floor := &Identity{Staff: true, BranchID: branch, Perms: map[string]bool{"sessions.read": true}}
	kitchen := &Identity{Staff: true, BranchID: branch, Perms: map[string]bool{"orders.read": true}}
	guest := &Identity{BranchID: branch, SessionID: sess}

	tableSignal := Audience{BranchID: branch, SessionID: &sess, Perm: "sessions.read", Guests: true}
	cases := []struct {
		name string
		a    Audience
		id   *Identity
		want bool
	}{
		{"floor sees table signal", tableSignal, floor, true},
		{"kitchen lacks sessions.read", tableSignal, kitchen, false},
		{"guest of that session", tableSignal, guest, true},
		{"guest of another session", tableSignal, &Identity{BranchID: branch, SessionID: uuid.New()}, false},
		{"other branch", Audience{BranchID: other, Perm: "sessions.read"}, floor, false},
		{"staff-only message never reaches guests", Audience{BranchID: branch, SessionID: &sess, Perm: "orders.read"}, guest, false},
		{"no perm means any staff", Audience{BranchID: branch}, kitchen, true},
	}
	for _, tc := range cases {
		if got := tc.a.Matches(tc.id); got != tc.want {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestJoinLimits(t *testing.T) {
	h := New(Options{MaxPerUser: 2, MaxPerBranch: 3})
	branch := uuid.New()
	u1, u2 := uuid.New(), uuid.New()
	mk := func(u uuid.UUID) *client {
		return &client{id: &Identity{Staff: true, UserID: u, BranchID: branch}, send: make(chan []byte, 1), done: make(chan struct{})}
	}
	a, b := mk(u1), mk(u1)
	if h.join(a) != nil || h.join(b) != nil {
		t.Fatal("two connections are allowed")
	}
	if err := h.join(mk(u1)); !errors.Is(err, ErrTooManyForUser) {
		t.Fatalf("third connection of one user: %v", err)
	}
	if h.join(mk(u2)) != nil {
		t.Fatal("another user is not limited by the first")
	}
	if err := h.join(mk(uuid.New())); !errors.Is(err, ErrTooManyForBranch) {
		t.Fatalf("branch room full: %v", err)
	}
	h.leave(a)
	if h.join(mk(u1)) != nil {
		t.Fatal("leaving frees a slot")
	}
	h.leave(a) // leaving twice must not count twice
	if h.Connections() != 3 {
		t.Fatalf("connections = %d", h.Connections())
	}
}

func TestSlowClientIsDroppedNotWaitedFor(t *testing.T) {
	h := New(Options{})
	branch := uuid.New()
	c := &client{id: &Identity{Staff: true, UserID: uuid.New(), BranchID: branch}, send: make(chan []byte, 1), done: make(chan struct{})}
	_ = h.join(c)
	h.Signal(branch, nil, TopicConfig)
	h.Signal(branch, nil, TopicConfig) // queue of one is full
	select {
	case <-c.done:
	default:
		t.Fatal("a client that cannot keep up must be closed")
	}
}
