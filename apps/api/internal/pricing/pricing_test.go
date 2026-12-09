package pricing

import (
	"errors"
	"testing"

	"github.com/shopspring/decimal"
)

func d(s string) decimal.Decimal { return decimal.RequireFromString(s) }

func eq(t *testing.T, name string, got decimal.Decimal, want string) {
	t.Helper()
	if !got.Equal(d(want)) {
		t.Errorf("%s: got %s, want %s", name, got, want)
	}
}

var (
	std    = Package{Name: "Standard", Price: d("299")}
	adult  = Guests{TypeName: "ผู้ใหญ่", Percent: d("100"), Count: 2}
	half   = Guests{TypeName: "เด็ก", Percent: d("50"), Count: 1}
	free   = Guests{TypeName: "เด็กเล็ก", Percent: d("0"), Count: 1}
	plain  = Settings{VATRate: d("7"), ServiceChargeRate: d("0"), RoundingMode: RoundNone}
	beer   = Extra{Name: "เบียร์", UnitPrice: d("65"), Quantity: 2}
	svc10  = Settings{VATRate: d("7"), ServiceChargeRate: d("10"), RoundingMode: RoundNone}
	svc10r = Settings{VATRate: d("7"), ServiceChargeRate: d("10"), RoundingMode: RoundBaht}
)

func TestAdultsChildrenAndFreeGuests(t *testing.T) {
	q, err := Calculate(plain, std, []Guests{adult, half, free}, nil)
	if err != nil {
		t.Fatal(err)
	}
	// 2 x 299 + 1 x 149.50 + 1 x 0
	eq(t, "subtotal", q.Subtotal, "747.50")
	eq(t, "total", q.Total, "747.50")
	eq(t, "service", q.ServiceCharge, "0")
	if len(q.Lines) != 3 || q.Lines[1].Quantity != 1 {
		t.Fatalf("lines: %+v", q.Lines)
	}
	eq(t, "half unit", q.Lines[1].UnitPrice, "149.5")
	eq(t, "free amount", q.Lines[2].Amount, "0")
}

func TestVATIsIncludedNotAdded(t *testing.T) {
	q, err := Calculate(plain, Package{Name: "P", Price: d("107")}, []Guests{{TypeName: "A", Percent: d("100"), Count: 1}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	eq(t, "total stays the menu price", q.Total, "107")
	eq(t, "vat portion", q.VATIncluded, "7")
}

func TestExtrasAreAddedToTheBill(t *testing.T) {
	q, err := Calculate(plain, std, []Guests{{TypeName: "A", Percent: d("100"), Count: 1}}, []Extra{beer})
	if err != nil {
		t.Fatal(err)
	}
	eq(t, "subtotal", q.Subtotal, "429")
	if q.Lines[1].Kind != "extra" || q.Lines[1].Quantity != 2 {
		t.Errorf("extra line: %+v", q.Lines[1])
	}
}

func TestServiceChargeIsOnTopAndCarriesVAT(t *testing.T) {
	q, err := Calculate(svc10, std, []Guests{{TypeName: "A", Percent: d("100"), Count: 1}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	eq(t, "subtotal", q.Subtotal, "299")
	eq(t, "service", q.ServiceCharge, "29.90") // 10% of 299
	eq(t, "total", q.Total, "328.90")
	eq(t, "vat", q.VATIncluded, "21.52") // 328.90 * 7 / 107
}

func TestRoundingAppliesToFinalTotalOnly(t *testing.T) {
	q, err := Calculate(svc10r, std, []Guests{{TypeName: "A", Percent: d("100"), Count: 1}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	eq(t, "subtotal untouched", q.Subtotal, "299")
	eq(t, "service untouched", q.ServiceCharge, "29.90")
	eq(t, "total rounded", q.Total, "329")
	eq(t, "adjustment", q.RoundingAdjustment, "0.10")

	// Half rounds up, and rounding down gives a negative adjustment.
	up, _ := Calculate(Settings{VATRate: d("7"), RoundingMode: RoundBaht}, Package{Name: "P", Price: d("100.50")}, []Guests{{TypeName: "A", Percent: d("100"), Count: 1}}, nil)
	eq(t, "x.50 rounds up", up.Total, "101")
	down, _ := Calculate(Settings{VATRate: d("7"), RoundingMode: RoundBaht}, Package{Name: "P", Price: d("100.40")}, []Guests{{TypeName: "A", Percent: d("100"), Count: 1}}, nil)
	eq(t, "x.40 rounds down", down.Total, "100")
	eq(t, "negative adjustment", down.RoundingAdjustment, "-0.40")
}

func TestNoRoundingKeepsSatang(t *testing.T) {
	q, _ := Calculate(plain, Package{Name: "P", Price: d("100.33")}, []Guests{{TypeName: "A", Percent: d("100"), Count: 1}}, nil)
	eq(t, "total", q.Total, "100.33")
	eq(t, "adjustment", q.RoundingAdjustment, "0")
}

func TestOddPercentagesRoundEachLine(t *testing.T) {
	// 299 * 33.33% = 99.6567 -> 99.66 per head; 3 heads = 298.98 (the sum of the displayed lines).
	q, err := Calculate(plain, std, []Guests{{TypeName: "Odd", Percent: d("33.33"), Count: 3}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	eq(t, "unit", q.Lines[0].UnitPrice, "99.66")
	eq(t, "subtotal", q.Subtotal, "298.98")
}

func TestZeroCountGuestsAreIgnored(t *testing.T) {
	q, err := Calculate(plain, std, []Guests{{TypeName: "A", Percent: d("100"), Count: 1}, {TypeName: "B", Percent: d("50"), Count: 0}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(q.Lines) != 1 {
		t.Errorf("zero-count guests should not produce lines: %+v", q.Lines)
	}
}

func TestValidation(t *testing.T) {
	one := []Guests{{TypeName: "A", Percent: d("100"), Count: 1}}
	cases := map[string]struct {
		s      Settings
		pkg    Package
		guests []Guests
		extras []Extra
		want   error
	}{
		"no guests":        {plain, std, nil, nil, ErrNoGuests},
		"only zero guests": {plain, std, []Guests{{TypeName: "A", Percent: d("100"), Count: 0}}, nil, ErrNoGuests},
		"negative guests":  {plain, std, []Guests{{TypeName: "A", Percent: d("100"), Count: -1}}, nil, ErrBadQuantity},
		"percent over 100": {plain, std, []Guests{{TypeName: "A", Percent: d("101"), Count: 1}}, nil, ErrBadPercent},
		"negative percent": {plain, std, []Guests{{TypeName: "A", Percent: d("-1"), Count: 1}}, nil, ErrBadPercent},
		"zero extra qty":   {plain, std, one, []Extra{{Name: "x", UnitPrice: d("1"), Quantity: 0}}, ErrBadQuantity},
		"negative extra":   {plain, std, one, []Extra{{Name: "x", UnitPrice: d("-1"), Quantity: 1}}, ErrNegativeCost},
		"negative package": {plain, Package{Name: "P", Price: d("-1")}, one, nil, ErrNegativeCost},
		"bad vat":          {Settings{VATRate: d("101"), RoundingMode: RoundNone}, std, one, nil, ErrBadRate},
		"bad service":      {Settings{ServiceChargeRate: d("-1"), RoundingMode: RoundNone}, std, one, nil, ErrBadRate},
		"bad rounding":     {Settings{RoundingMode: "ceil"}, std, one, nil, ErrBadRounding},
	}
	for name, c := range cases {
		if _, err := Calculate(c.s, c.pkg, c.guests, c.extras); !errors.Is(err, c.want) {
			t.Errorf("%s: got %v, want %v", name, err, c.want)
		}
	}
}

func TestFreePackageWithPaidExtras(t *testing.T) {
	q, err := Calculate(plain, Package{Name: "Free", Price: d("0")}, []Guests{{TypeName: "A", Percent: d("100"), Count: 4}}, []Extra{beer})
	if err != nil {
		t.Fatal(err)
	}
	eq(t, "total", q.Total, "130")
}

func TestDiscountComesOffTheSubtotalBeforeServiceCharge(t *testing.T) {
	g := []Guests{adult, half}
	// subtotal 747.50; 10% off = 74.75; net 672.75; service 10% = 67.28 (67.275 rounds half up); total 740.03
	q, err := CalculateWith(svc10, std, g, nil, &Discount{Kind: DiscountPercent, Value: d("10")})
	if err != nil {
		t.Fatal(err)
	}
	eq(t, "subtotal", q.Subtotal, "747.50")
	eq(t, "discount", q.Discount, "74.75")
	eq(t, "service", q.ServiceCharge, "67.28")
	eq(t, "total", q.Total, "740.03")

	q, err = CalculateWith(svc10r, std, g, nil, &Discount{Kind: DiscountAmount, Value: d("47.50")})
	if err != nil {
		t.Fatal(err)
	}
	// 700 + 70 = 770, already whole baht
	eq(t, "amount total", q.Total, "770")
	eq(t, "amount discount", q.Discount, "47.50")
}

func TestDiscountIsCappedAndValidated(t *testing.T) {
	q, err := CalculateWith(plain, std, []Guests{adult}, nil, &Discount{Kind: DiscountAmount, Value: d("5000")})
	if err != nil {
		t.Fatal(err)
	}
	eq(t, "capped discount", q.Discount, "598")
	eq(t, "free bill", q.Total, "0")

	for name, disc := range map[string]*Discount{
		"zero":         {Kind: DiscountAmount, Value: d("0")},
		"negative":     {Kind: DiscountAmount, Value: d("-1")},
		"over 100 pct": {Kind: DiscountPercent, Value: d("101")},
		"unknown kind": {Kind: "coupon", Value: d("5")},
	} {
		if _, err := CalculateWith(plain, std, []Guests{adult}, nil, disc); !errors.Is(err, ErrBadDiscount) {
			t.Errorf("%s: got %v", name, err)
		}
	}
	// No discount behaves exactly like Calculate.
	a, _ := Calculate(svc10, std, []Guests{adult}, nil)
	b, _ := CalculateWith(svc10, std, []Guests{adult}, nil, nil)
	if !a.Total.Equal(b.Total) || !b.Discount.IsZero() {
		t.Errorf("nil discount differs: %v vs %v", a.Total, b.Total)
	}
}
