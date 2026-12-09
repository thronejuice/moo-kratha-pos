package reports

import (
	"testing"
	"time"
)

func TestParsePeriod(t *testing.T) {
	loc, err := time.LoadLocation("Asia/Bangkok")
	if err != nil {
		t.Fatal(err)
	}
	p, err := parsePeriod("2026-01-31", "2026-01-31", loc)
	if err != nil {
		t.Fatal(err)
	}
	// 04:00 in Bangkok is 21:00 UTC the day before
	if got := p.Start.UTC().Format(time.RFC3339); got != "2026-01-30T21:00:00Z" {
		t.Errorf("start: %s", got)
	}
	if got := p.End.UTC().Format(time.RFC3339); got != "2026-01-31T21:00:00Z" {
		t.Errorf("end: %s", got)
	}
	if _, err := parsePeriod("2026-01-01", "2026-04-02", loc); err != nil { // 92 days
		t.Errorf("92 days must pass: %v", err)
	}
	for name, r := range map[string][2]string{
		"missing": {"", ""}, "not a date": {"2026-13-01", "2026-13-01"},
		"reversed": {"2026-01-02", "2026-01-01"}, "93 days": {"2026-01-01", "2026-04-03"},
	} {
		if _, err := parsePeriod(r[0], r[1], loc); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
