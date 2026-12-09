package customer

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestQRTokenIsRandomAndLong(t *testing.T) {
	a, err := NewQRToken()
	if err != nil {
		t.Fatal(err)
	}
	b, _ := NewQRToken()
	if len(a) != 32 || a == b {
		t.Fatalf("want two distinct 32-char tokens, got %q and %q", a, b)
	}
}

func TestSignerRoundTripAndRejections(t *testing.T) {
	s := NewSigner("0123456789abcdef0123456789abcdef")
	sid := uuid.New()
	raw, err := s.Issue(sid)
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.Parse(raw)
	if err != nil || got != sid {
		t.Fatalf("round trip: %v %v", got, err)
	}
	if _, err := NewSigner("another-secret-another-secret-123456").Parse(raw); err == nil {
		t.Fatal("a token signed with another secret must be rejected")
	}
	if _, err := s.Parse("garbage"); err == nil {
		t.Fatal("garbage must be rejected")
	}
	late := NewSigner("0123456789abcdef0123456789abcdef")
	late.now = func() time.Time { return time.Now().Add(CustomerTokenTTL + time.Minute) }
	if _, err := late.Parse(raw); err == nil {
		t.Fatal("an expired token must be rejected")
	}
}
