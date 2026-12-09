package sessions

import (
	"testing"
	"time"
)

func TestPhaseAndTimer(t *testing.T) {
	now := time.Date(2026, 12, 6, 18, 0, 0, 0, time.UTC)
	mk := func(status string, expiresIn time.Duration) *Session {
		return &Session{Status: status, StartedAt: now.Add(-time.Hour), ExpiresAt: now.Add(expiresIn), DurationMin: 90, WarningOffsets: []int{30, 10, 5}}
	}
	cases := []struct {
		name string
		s    *Session
		want string
	}{
		{"plenty of time", mk(StatusActive, 45*time.Minute), PhaseOccupied},
		{"exactly at the first warning", mk(StatusActive, 30*time.Minute), PhaseWarning},
		{"last minutes", mk(StatusActive, 2*time.Minute), PhaseWarning},
		{"expired at the deadline", mk(StatusActive, 0), PhaseExpired},
		{"long expired", mk(StatusActive, -3*time.Hour), PhaseExpired},
		{"payment pending ignores the clock", mk(StatusPaymentPending, -time.Hour), PhasePaymentPending},
		{"completed stays completed", mk(StatusCompleted, 10*time.Minute), StatusCompleted},
		{"cancelled stays cancelled", mk(StatusCancelled, 10*time.Minute), StatusCancelled},
	}
	for _, c := range cases {
		if got := Phase(c.s, now); got != c.want {
			t.Errorf("%s: got %s, want %s", c.name, got, c.want)
		}
	}

	tm := NewTimer(mk(StatusActive, 12*time.Minute), now)
	if tm.RemainingSeconds != 720 || tm.OverdueSeconds != 0 {
		t.Errorf("remaining: %+v", tm)
	}
	if tm.NextWarningAt == nil || !tm.NextWarningAt.Equal(now.Add(2*time.Minute)) { // the 10-minute warning is next
		t.Errorf("next warning: %v", tm.NextWarningAt)
	}
	late := NewTimer(mk(StatusActive, -90*time.Second), now)
	if late.RemainingSeconds != 0 || late.OverdueSeconds != 90 || late.NextWarningAt != nil {
		t.Errorf("overdue: %+v", late)
	}
	if done := NewTimer(mk(StatusCancelled, 10*time.Minute), now); done.NextWarningAt != nil {
		t.Errorf("closed session must not schedule warnings: %+v", done)
	}
}
