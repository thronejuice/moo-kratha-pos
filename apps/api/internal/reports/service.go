package reports

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"moo-kratha-pos/api/internal/authz"
)

// SalesRow sums completed bills. Money comes from the bill stored at closing, so later price changes never
// alter a past report.
type SalesRow struct {
	Date          string  `json:"date,omitempty"`
	Bills         int     `json:"bills"`
	Guests        int     `json:"guests"`
	Subtotal      float64 `json:"subtotal"`
	Discount      float64 `json:"discount"`
	ServiceCharge float64 `json:"service_charge"`
	Rounding      float64 `json:"rounding"`
	Total         float64 `json:"total"`
	Cash          float64 `json:"cash"`
	Transfer      float64 `json:"transfer"`
}

// VoidRow is a payment voided during the period.
type VoidRow struct {
	VoidedAt  time.Time `json:"voided_at"`
	TableCode string    `json:"table_code"`
	Method    string    `json:"method"`
	Amount    float64   `json:"amount"`
	Reason    string    `json:"reason"`
	VoidedBy  string    `json:"voided_by"`
}

// Sales is the daily sales and payment summary.
type Sales struct {
	From   string     `json:"from"`
	To     string     `json:"to"`
	Days   []SalesRow `json:"days"`
	Totals SalesRow   `json:"totals"`
	Voids  []VoidRow  `json:"voids"`
}

// MenuRow is how much one dish was ordered. Revenue counts only items charged on top of the package, before
// any bill discount or service charge.
type MenuRow struct {
	MenuItemID  uuid.UUID `json:"menu_item_id"`
	Name        string    `json:"name"`
	PricingType string    `json:"pricing_type"`
	Quantity    int       `json:"quantity"`
	Revenue     float64   `json:"revenue"`
}

// Menu is the menu performance report, most ordered first.
type Menu struct {
	From  string    `json:"from"`
	To    string    `json:"to"`
	Items []MenuRow `json:"items"`
}

// UsageRow describes completed sittings. Minutes run from opening the table to closing the bill.
type UsageRow struct {
	TableCode  string  `json:"table_code,omitempty"`
	Sessions   int     `json:"sessions"`
	Guests     int     `json:"guests"`
	AvgMinutes float64 `json:"avg_minutes"`
	MinMinutes int     `json:"min_minutes"`
	MaxMinutes int     `json:"max_minutes"`
	Overtime   int     `json:"overtime"` // closed after the (extended) end time
	Extended   int     `json:"extended"` // sittings that were extended at least once
}

// Usage is the table use and session duration report. A moved party counts at its last table.
type Usage struct {
	From   string     `json:"from"`
	To     string     `json:"to"`
	Tables []UsageRow `json:"tables"`
	Totals UsageRow   `json:"totals"`
}

// Service builds the reports for the actor's branch.
type Service struct {
	db  *gorm.DB
	loc *time.Location
}

// NewService creates the report service.
func NewService(db *gorm.DB, loc *time.Location) *Service { return &Service{db: db, loc: loc} }

// closed selects the sessions completed in the period; every report starts from it.
const closed = `closed AS (
	SELECT s.*, (SELECT COALESCE(SUM(g.guest_count), 0) FROM session_guests g WHERE g.session_id = s.id) AS guests
	FROM dining_sessions s
	WHERE s.branch_id = @branch AND s.status = 'completed' AND s.closed_at >= @start AND s.closed_at < @end
)`

func (s *Service) args(p *authz.Principal, per Period) map[string]any {
	return map[string]any{"branch": p.BranchID, "start": per.Start, "end": per.End, "tz": s.loc.String(), "hour": dayStartHour}
}

func (s *Service) query(ctx context.Context, out any, sql string, args map[string]any, what string) error {
	if err := s.db.WithContext(ctx).Raw(sql, args).Scan(out).Error; err != nil {
		return fmt.Errorf("%s report: %w", what, err)
	}
	return nil
}

// Sales sums the period by business day and in total.
func (s *Service) Sales(ctx context.Context, p *authz.Principal, per Period) (*Sales, error) {
	out := &Sales{From: per.From, To: per.To, Days: []SalesRow{}, Voids: []VoidRow{}}
	var rows []struct {
		SalesRow
		IsTotal bool
	}
	// ROLLUP adds one row without a date that holds the totals.
	err := s.query(ctx, &rows, `WITH `+closed+`, bills AS (
		SELECT to_char((c.closed_at AT TIME ZONE @tz) - make_interval(hours => @hour), 'YYYY-MM-DD') AS date, c.guests,
			(c.bill_snapshot->>'subtotal')::numeric AS subtotal, (c.bill_snapshot->>'discount')::numeric AS discount,
			(c.bill_snapshot->>'service_charge')::numeric AS service_charge,
			(c.bill_snapshot->>'rounding_adjustment')::numeric AS rounding, (c.bill_snapshot->>'total')::numeric AS total,
			(SELECT COALESCE(SUM(amount), 0) FROM payments WHERE dining_session_id = c.id AND status = 'paid' AND method = 'cash') AS cash,
			(SELECT COALESCE(SUM(amount), 0) FROM payments WHERE dining_session_id = c.id AND status = 'paid' AND method = 'transfer') AS transfer
		FROM closed c
	)
	SELECT COALESCE(date, '') AS date, GROUPING(date) = 1 AS is_total, COUNT(*) AS bills,
		COALESCE(SUM(guests), 0) AS guests, COALESCE(SUM(subtotal), 0) AS subtotal, COALESCE(SUM(discount), 0) AS discount,
		COALESCE(SUM(service_charge), 0) AS service_charge, COALESCE(SUM(rounding), 0) AS rounding,
		COALESCE(SUM(total), 0) AS total, COALESCE(SUM(cash), 0) AS cash, COALESCE(SUM(transfer), 0) AS transfer
	FROM bills GROUP BY ROLLUP (date) ORDER BY date`, s.args(p, per), "sales")
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		if r.IsTotal {
			out.Totals = r.SalesRow
			out.Totals.Date = ""
			continue
		}
		out.Days = append(out.Days, r.SalesRow)
	}
	err = s.query(ctx, &out.Voids, `SELECT p.voided_at, t.code AS table_code, p.method, p.amount, p.void_reason AS reason,
		COALESCE(u.display_name, '') AS voided_by
	FROM payments p
	JOIN dining_sessions s ON s.id = p.dining_session_id
	JOIN tables t ON t.id = s.table_id
	LEFT JOIN users u ON u.id = p.voided_by
	WHERE p.branch_id = @branch AND p.status = 'voided' AND p.voided_at >= @start AND p.voided_at < @end
	ORDER BY p.voided_at`, s.args(p, per), "voided payments")
	return out, err
}

// Menu ranks dishes served to the sessions completed in the period; cancelled items do not count.
func (s *Service) Menu(ctx context.Context, p *authz.Principal, per Period) (*Menu, error) {
	out := &Menu{From: per.From, To: per.To, Items: []MenuRow{}}
	err := s.query(ctx, &out.Items, `WITH `+closed+`
	SELECT i.menu_item_id, MAX(i.item_name) AS name, i.pricing_type, SUM(i.quantity) AS quantity,
		COALESCE(SUM(i.line_total) FILTER (WHERE i.pricing_type = 'extra'), 0) AS revenue
	FROM closed c
	JOIN orders o ON o.dining_session_id = c.id
	JOIN order_items i ON i.order_id = o.id AND i.status <> 'cancelled'
	GROUP BY i.menu_item_id, i.pricing_type
	ORDER BY quantity DESC, name`, s.args(p, per), "menu")
	return out, err
}

// Usage reports sittings per table and for the whole branch.
func (s *Service) Usage(ctx context.Context, p *authz.Principal, per Period) (*Usage, error) {
	out := &Usage{From: per.From, To: per.To, Tables: []UsageRow{}}
	var rows []struct {
		UsageRow
		IsTotal bool
	}
	err := s.query(ctx, &rows, `WITH `+closed+`, sittings AS (
		SELECT t.code AS table_code, c.guests, ROUND(EXTRACT(EPOCH FROM c.closed_at - c.started_at) / 60)::int AS minutes,
			c.closed_at > c.expires_at AS overtime,
			EXISTS (SELECT 1 FROM session_extensions e WHERE e.session_id = c.id) AS extended
		FROM closed c JOIN tables t ON t.id = c.table_id
	)
	SELECT COALESCE(table_code, '') AS table_code, GROUPING(table_code) = 1 AS is_total, COUNT(*) AS sessions,
		COALESCE(SUM(guests), 0) AS guests, COALESCE(ROUND(AVG(minutes), 1), 0) AS avg_minutes,
		COALESCE(MIN(minutes), 0) AS min_minutes, COALESCE(MAX(minutes), 0) AS max_minutes,
		COUNT(*) FILTER (WHERE overtime) AS overtime, COUNT(*) FILTER (WHERE extended) AS extended
	FROM sittings GROUP BY ROLLUP (table_code) ORDER BY table_code`, s.args(p, per), "table usage")
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		if r.IsTotal {
			out.Totals = r.UsageRow
			out.Totals.TableCode = ""
			continue
		}
		out.Tables = append(out.Tables, r.UsageRow)
	}
	return out, nil
}
