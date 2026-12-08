// Package reports reads completed dining sessions into sales, menu and table-usage reports.
package reports

import (
	"time"

	"github.com/gofiber/fiber/v3"

	"moo-kratha-pos/api/internal/httpx"
)

// A business day runs from 04:00 to 04:00 the next day, so a bill closed after midnight still counts for the
// evening it belongs to.
// shortcut: fixed hour, make it a restaurant setting when a shop is open past 04:00.
const dayStartHour = 4

const maxDays = 92

// Period is a range of business days: [Start, End) in real time.
type Period struct {
	From, To   string // business dates, inclusive, YYYY-MM-DD
	Start, End time.Time
}

func parsePeriod(from, to string, loc *time.Location) (Period, error) {
	invalid := func(msg string) error { return httpx.NewError(fiber.StatusBadRequest, "VALIDATION_ERROR", msg) }
	a, errA := time.Parse(time.DateOnly, from)
	b, errB := time.Parse(time.DateOnly, to)
	if errA != nil || errB != nil {
		return Period{}, invalid("from and to must be dates (YYYY-MM-DD)")
	}
	if b.Before(a) {
		return Period{}, invalid("to must not be before from")
	}
	if b.Sub(a) >= maxDays*24*time.Hour {
		return Period{}, invalid("a report covers at most 92 days")
	}
	at := func(d time.Time) time.Time {
		return time.Date(d.Year(), d.Month(), d.Day(), dayStartHour, 0, 0, 0, loc)
	}
	return Period{From: from, To: to, Start: at(a), End: at(b.AddDate(0, 0, 1))}, nil
}
