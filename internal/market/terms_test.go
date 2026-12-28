package market

import (
	"context"
	"testing"

	"github.com/zain08816/agent-bazaar/pkg/agentbazaar"
)

func pricedProduct() Product {
	return Product{
		MerchantPolicy: agentbazaar.MerchantPolicy{
			SKU: "ITEM", ListUnitPriceCents: 10000, FloorUnitPriceCents: 8000, Currency: "USD",
			DefaultWarrantyMonths: 12, MaxWarrantyMonths: 36,
			DefaultShippingDays: 5, MinShippingDays: 1, DefaultReturnsDays: 30,
		},
		MaxReturnsDays: 60, WarrantyMonthPriceCents: 50, ExpediteDayPriceCents: 200, ReturnsDayPriceCents: 10,
	}
}

func TestQuotePricesTerms(t *testing.T) {
	p := pricedProduct()
	m := &Merchant{config: Config{Name: "Shop", Style: "standard", ConcessionCents: 100}}
	offer := p.ListTerms(1)
	offer.UnitPriceCents = 100
	base, _, err := m.quote(context.Background(), p, offer, 0, nil)
	if err != nil {
		t.Fatal(err)
	}

	upgraded := offer
	upgraded.WarrantyMonths = agentbazaar.IntPtr(24)
	upgraded.ShippingDays = agentbazaar.IntPtr(3)
	upgraded.ReturnsDays = agentbazaar.IntPtr(90)
	q, _, err := m.quote(context.Background(), p, upgraded, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	if *q.ReturnsDays != 60 {
		t.Fatalf("returns = %d, want 60", *q.ReturnsDays)
	}
	want := base.UnitPriceCents + 12*50 + 2*200 + 30*10
	if q.UnitPriceCents != want {
		t.Fatalf("upgraded price = %d, want %d", q.UnitPriceCents, want)
	}

	next, _, err := m.quote(context.Background(), p, upgraded, 1, &base)
	if err != nil {
		t.Fatal(err)
	}
	if next.UnitPriceCents != want-100 {
		t.Fatalf("next price = %d, want %d", next.UnitPriceCents, want-100)
	}

	reduced := offer
	reduced.WarrantyMonths = agentbazaar.IntPtr(6)
	r, _, err := m.quote(context.Background(), p, reduced, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	if r.UnitPriceCents != base.UnitPriceCents-6*50 {
		t.Fatalf("reduced price = %d", r.UnitPriceCents)
	}

	q.UnitPriceCents = p.FloorUnitPriceCents
	if p.checkTerms("standard", q) == nil {
		t.Fatal("upgraded terms accepted at the base minimum price")
	}
}

func TestTermPriceValidation(t *testing.T) {
	p := pricedProduct()
	p.MaxReturnsDays = 10
	c := Config{AgentID: "shop", Name: "Shop", Products: []Product{p}}
	if c.Validate() == nil {
		t.Fatal("expected invalid maximum return period")
	}
	products, err := ParseProducts([]byte("sku,listUnitPriceCents,floorUnitPriceCents,maxReturnsDays,warrantyMonthPriceCents,expediteDayPriceCents,returnsDayPriceCents\nA,1000,800,45,5,6,7\n"))
	if err != nil {
		t.Fatal(err)
	}
	got := products[0]
	if got.MaxReturnsDays != 45 || got.WarrantyMonthPriceCents != 5 || got.ExpediteDayPriceCents != 6 || got.ReturnsDayPriceCents != 7 {
		t.Fatalf("unexpected product %+v", got)
	}
}
