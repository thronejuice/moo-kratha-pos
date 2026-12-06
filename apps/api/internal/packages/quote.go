package packages

import (
	"context"
	"errors"
	"fmt"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"moo-kratha-pos/api/internal/authz"
	"moo-kratha-pos/api/internal/httpx"
	"moo-kratha-pos/api/internal/pricing"
)

// QuoteGuests is a head count for one guest type.
type QuoteGuests struct {
	GuestTypeID uuid.UUID
	Count       int
}

// QuoteExtra is a quantity of one extra menu item.
type QuoteExtra struct {
	MenuItemID uuid.UUID
	Quantity   int
}

// QuoteInput describes a table's package, guests and extras.
type QuoteInput struct {
	PackageID uuid.UUID
	Guests    []QuoteGuests
	Extras    []QuoteExtra
}

// QuoteLine is one priced row.
type QuoteLine struct {
	Kind        string  `json:"kind"`
	Description string  `json:"description"`
	UnitPrice   float64 `json:"unit_price"`
	Quantity    int     `json:"quantity"`
	Amount      float64 `json:"amount"`
}

// QuoteResult is the priced bill.
type QuoteResult struct {
	Lines              []QuoteLine `json:"lines"`
	Subtotal           float64     `json:"subtotal"`
	Discount           float64     `json:"discount"`
	ServiceChargeRate  float64     `json:"service_charge_rate"`
	ServiceCharge      float64     `json:"service_charge"`
	RoundingMode       string      `json:"rounding_mode"`
	RoundingAdjustment float64     `json:"rounding_adjustment"`
	Total              float64     `json:"total"`
	VATRate            float64     `json:"vat_rate"`
	VATIncluded        float64     `json:"vat_included"`
}

func dec(v float64) decimal.Decimal { return decimal.NewFromFloat(v) }
func f(d decimal.Decimal) float64   { v, _ := d.Float64(); return v }

// Quote prices a package for a group using the restaurant's current settings. It changes nothing.
func (s *Service) Quote(ctx context.Context, p *authz.Principal, in QuoteInput) (*QuoteResult, error) {
	seenTypes := map[uuid.UUID]bool{}
	for _, g := range in.Guests {
		if seenTypes[g.GuestTypeID] {
			return nil, errValidation("each guest type may appear only once")
		}
		seenTypes[g.GuestTypeID] = true
	}
	seenItems := map[uuid.UUID]bool{}
	for _, e := range in.Extras {
		if seenItems[e.MenuItemID] {
			return nil, errValidation("each extra item may appear only once")
		}
		seenItems[e.MenuItemID] = true
	}

	pk, err := s.pkg(ctx, s.db, p, in.PackageID, false)
	if err != nil {
		return nil, err
	}
	if !pk.IsActive {
		return nil, httpx.NewError(fiber.StatusBadRequest, "PACKAGE_INACTIVE", "This package is not available")
	}

	var settings struct {
		VATRate           float64
		ServiceChargeRate float64
		RoundingMode      string
	}
	if err := s.db.WithContext(ctx).Table("restaurants").
		Select("vat_rate, service_charge_rate, rounding_mode").Where("id = ?", p.RestaurantID).Take(&settings).Error; err != nil {
		return nil, fmt.Errorf("load settings: %w", err)
	}

	guests := make([]pricing.Guests, 0, len(in.Guests))
	for _, g := range in.Guests {
		gt, err := s.guestType(ctx, s.db, p, g.GuestTypeID, false)
		if err != nil {
			var app *httpx.AppError
			if errors.As(err, &app) && app.Code == "GUEST_TYPE_NOT_FOUND" {
				return nil, httpx.NewError(fiber.StatusBadRequest, "INVALID_GUEST_TYPE", "Guest type does not exist")
			}
			return nil, err
		}
		if !gt.IsActive {
			return nil, httpx.NewError(fiber.StatusBadRequest, "INVALID_GUEST_TYPE", "Guest type is not available")
		}
		guests = append(guests, pricing.Guests{TypeName: gt.Name, Percent: dec(gt.PricePercent), Count: g.Count})
	}

	extras := make([]pricing.Extra, 0, len(in.Extras))
	for _, e := range in.Extras {
		var it struct {
			Name        string
			Price       float64
			PricingType string
			IsActive    bool
		}
		err := s.db.WithContext(ctx).Table("menu_items").Select("name, price, pricing_type, is_active").
			Where("id = ? AND restaurant_id = ?", e.MenuItemID, p.RestaurantID).Take(&it).Error
		if err != nil || it.PricingType != "extra" || !it.IsActive {
			return nil, httpx.NewError(fiber.StatusBadRequest, "INVALID_ITEM", "Extras must be active menu items priced as extra")
		}
		extras = append(extras, pricing.Extra{Name: it.Name, UnitPrice: dec(it.Price), Quantity: e.Quantity})
	}

	q, err := pricing.Calculate(pricing.Settings{
		VATRate: dec(settings.VATRate), ServiceChargeRate: dec(settings.ServiceChargeRate), RoundingMode: settings.RoundingMode,
	}, pricing.Package{Name: pk.Name, Price: dec(pk.Price)}, guests, extras)
	if err != nil {
		return nil, errValidation(err.Error())
	}

	res := &QuoteResult{
		Lines: make([]QuoteLine, len(q.Lines)), Subtotal: f(q.Subtotal),
		ServiceChargeRate: settings.ServiceChargeRate, ServiceCharge: f(q.ServiceCharge),
		RoundingMode: settings.RoundingMode, RoundingAdjustment: f(q.RoundingAdjustment),
		Discount: f(q.Discount), Total: f(q.Total), VATRate: settings.VATRate, VATIncluded: f(q.VATIncluded),
	}
	for i, l := range q.Lines {
		res.Lines[i] = QuoteLine{Kind: l.Kind, Description: l.Description, UnitPrice: f(l.UnitPrice), Quantity: l.Quantity, Amount: f(l.Amount)}
	}
	return res, nil
}
