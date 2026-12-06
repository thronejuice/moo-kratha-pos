package id

import "testing"

func TestNewIsV7AndOrdered(t *testing.T) {
	a, b := New(), New()
	if a.Version() != 7 || b.Version() != 7 {
		t.Fatalf("expected v7, got %d and %d", a.Version(), b.Version())
	}
	if a.String() >= b.String() {
		t.Fatalf("expected time-ordered ids: %s >= %s", a, b)
	}
}
