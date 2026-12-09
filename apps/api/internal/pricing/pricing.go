// Package pricing calculates a bill for a buffet table. It is pure (no database, no HTTP) so every rule
// can be tested directly.
//
// Rules (decided in Phase 1 planning):
//   - Menu and package prices already include VAT. VAT is therefore reported, not added.
//   - A guest pays the package price times their guest type's percentage (100 = adult, 50 = half, 0 = free).
//   - Each line is rounded to 2 decimals (half up); the subtotal is the sum of the displayed lines.
//   - An optional discount (fixed amount or percent of the subtotal, never more than the subtotal) comes off the
//     subtotal before the service charge.
//   - The service charge is a percentage of the subtotal (after discount) and is added on top. It also carries VAT, so the
//     VAT portion is taken from subtotal + service charge.
//   - Optional rounding (rounding_mode "baht") applies to the final total only, to the nearest whole baht.
package pricing

import (
	"errors"
	"fmt"

	"github.com/shopspring/decimal"
)

// Rounding modes.
const (
	RoundNone = "none"
	RoundBaht = "baht"
)

var (
	hundred = decimal.NewFromInt(100)
	zero    = decimal.Zero
)

// Settings are the restaurant's money rules.
type Settings struct {
	VATRate           decimal.Decimal // percent, e.g. 7
	ServiceChargeRate decimal.Decimal // percent, e.g. 10
	RoundingMode      string
}

// Package is the buffet package being sold.
type Package struct {
	Name  string
	Price decimal.Decimal // adult price per head, VAT included
}

// Guests is a head count of one guest type.
type Guests struct {
	TypeName string
	Percent  decimal.Decimal // share of the package price, 0-100
	Count    int
}

// Extra is a menu item charged on top of the package.
type Extra struct {
	Name      string
	UnitPrice decimal.Decimal // VAT included
	Quantity  int
}

// Line is one row of the quote.
type Line struct {
	Kind        string // package | extra
	Description string
	UnitPrice   decimal.Decimal
	Quantity    int
	Amount      decimal.Decimal
}

// Discount kinds.
const (
	DiscountAmount  = "amount"
	DiscountPercent = "percent"
)

// Discount is one reduction of the bill.
type Discount struct {
	Kind  string          // amount | percent
	Value decimal.Decimal // baht, or percent 0-100
}

// Quote is the result of Calculate. All amounts are in baht.
type Quote struct {
	Lines              []Line
	Subtotal           decimal.Decimal
	Discount           decimal.Decimal // taken off the subtotal; zero when there is none
	ServiceCharge      decimal.Decimal
	RoundingAdjustment decimal.Decimal
	Total              decimal.Decimal
	VATIncluded        decimal.Decimal // VAT contained in Total (before rounding adjustment)
}

// Validation errors.
var (
	ErrNoGuests     = errors.New("at least one guest is required")
	ErrBadQuantity  = errors.New("quantities must be positive")
	ErrBadRate      = errors.New("rates must be between 0 and 100")
	ErrBadRounding  = errors.New("unknown rounding mode")
	ErrBadPercent   = errors.New("guest percentage must be between 0 and 100")
	ErrNegativeCost = errors.New("prices must not be negative")
	ErrBadDiscount  = errors.New("discount must be positive, and a percent discount at most 100")
)

func round2(d decimal.Decimal) decimal.Decimal { return d.Round(2) }

func validRate(d decimal.Decimal) bool {
	return d.GreaterThanOrEqual(zero) && d.LessThanOrEqual(hundred)
}

// Calculate prices the package, guests and extras without a discount.
func Calculate(s Settings, pkg Package, guests []Guests, extras []Extra) (*Quote, error) {
	return CalculateWith(s, pkg, guests, extras, nil)
}

// CalculateWith prices the bill and applies an optional discount.
func CalculateWith(s Settings, pkg Package, guests []Guests, extras []Extra, disc *Discount) (*Quote, error) {
	if !validRate(s.VATRate) || !validRate(s.ServiceChargeRate) {
		return nil, ErrBadRate
	}
	if s.RoundingMode != RoundNone && s.RoundingMode != RoundBaht {
		return nil, ErrBadRounding
	}
	if pkg.Price.IsNegative() {
		return nil, ErrNegativeCost
	}

	heads := 0
	q := &Quote{}
	for _, g := range guests {
		if g.Count < 0 {
			return nil, ErrBadQuantity
		}
		if !validRate(g.Percent) {
			return nil, ErrBadPercent
		}
		if g.Count == 0 {
			continue
		}
		heads += g.Count
		unit := round2(pkg.Price.Mul(g.Percent).Div(hundred))
		q.Lines = append(q.Lines, Line{
			Kind: "package", Description: fmt.Sprintf("%s — %s", pkg.Name, g.TypeName),
			UnitPrice: unit, Quantity: g.Count, Amount: unit.Mul(decimal.NewFromInt(int64(g.Count))),
		})
	}
	if heads == 0 {
		return nil, ErrNoGuests
	}
	for _, e := range extras {
		if e.Quantity <= 0 {
			return nil, ErrBadQuantity
		}
		if e.UnitPrice.IsNegative() {
			return nil, ErrNegativeCost
		}
		unit := round2(e.UnitPrice)
		q.Lines = append(q.Lines, Line{
			Kind: "extra", Description: e.Name, UnitPrice: unit, Quantity: e.Quantity,
			Amount: unit.Mul(decimal.NewFromInt(int64(e.Quantity))),
		})
	}

	q.Subtotal = zero
	for _, l := range q.Lines {
		q.Subtotal = q.Subtotal.Add(l.Amount)
	}
	q.Discount = zero
	if disc != nil {
		switch {
		case !disc.Value.IsPositive():
			return nil, ErrBadDiscount
		case disc.Kind == DiscountPercent && disc.Value.GreaterThan(hundred):
			return nil, ErrBadDiscount
		case disc.Kind == DiscountPercent:
			q.Discount = round2(q.Subtotal.Mul(disc.Value).Div(hundred))
		case disc.Kind == DiscountAmount:
			q.Discount = round2(disc.Value)
		default:
			return nil, ErrBadDiscount
		}
		if q.Discount.GreaterThan(q.Subtotal) {
			q.Discount = q.Subtotal
		}
	}
	net := q.Subtotal.Sub(q.Discount)
	q.ServiceCharge = round2(net.Mul(s.ServiceChargeRate).Div(hundred))
	beforeRounding := net.Add(q.ServiceCharge)
	q.VATIncluded = round2(beforeRounding.Mul(s.VATRate).Div(hundred.Add(s.VATRate)))

	q.Total = beforeRounding
	if s.RoundingMode == RoundBaht {
		q.Total = beforeRounding.Round(0)
	}
	q.RoundingAdjustment = q.Total.Sub(beforeRounding)
	return q, nil
}
