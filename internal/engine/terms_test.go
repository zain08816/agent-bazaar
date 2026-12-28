package engine

import (
	"testing"

	"github.com/zain08816/agent-bazaar/internal/market"
	"github.com/zain08816/agent-bazaar/pkg/agentbazaar"
)

func termMerchant(id string, list, warranty, warrantyPrice int) market.Config {
	return market.Config{
		AgentID: id, Name: id, Style: "standard", ConcessionCents: 100,
		Products: []market.Product{{
			MerchantPolicy: agentbazaar.MerchantPolicy{
				SKU: "ITEM", ListUnitPriceCents: list, FloorUnitPriceCents: list * 7 / 10, Currency: "USD",
				DefaultWarrantyMonths: warranty, MaxWarrantyMonths: 36,
				DefaultShippingDays: 5, MinShippingDays: 1, DefaultReturnsDays: 30,
			},
			WarrantyMonthPriceCents: warrantyPrice,
		}},
	}
}

func negotiateTerms(t *testing.T, m agentbazaar.Mandate, merchants ...market.Config) *Negotiation {
	t.Helper()
	e, err := Open(Options{DisableDemo: true, Merchants: merchants})
	if err != nil {
		t.Fatal(err)
	}
	n, err := e.Create(CreateRequest{Mandate: &m, BuyerAgentID: "buyer", AutoRun: true})
	if err != nil {
		t.Fatal(err)
	}
	if n.Status != StatusCompleted || n.Deal == nil {
		t.Fatalf("status %s error %v", n.Status, n.Error)
	}
	return n
}

func TestPreferencesRankQuotes(t *testing.T) {
	m := agentbazaar.Mandate{SKU: "ITEM", MaxUnitPriceCents: 12000, Currency: "USD", Quantity: 1}
	cheap, lasting := termMerchant("cheap", 10000, 6, 0), termMerchant("lasting", 10500, 36, 0)
	if n := negotiateTerms(t, m, cheap, lasting); n.WinnerMerchantID != "cheap" {
		t.Fatalf("winner %s, want cheap", n.WinnerMerchantID)
	}
	m.Preferences = &agentbazaar.TermPreferences{WarrantyMonthValueCents: 100}
	if n := negotiateTerms(t, m, cheap, lasting); n.WinnerMerchantID != "lasting" {
		t.Fatalf("winner %s, want lasting", n.WinnerMerchantID)
	}
}

func TestBuyerTradesTerms(t *testing.T) {
	m := agentbazaar.Mandate{
		SKU: "ITEM", MaxUnitPriceCents: 12000, Currency: "USD", Quantity: 1,
		Preferences: &agentbazaar.TermPreferences{
			WarrantyMonthValueCents: 100, PreferredWarrantyMonths: agentbazaar.IntPtr(24),
		},
	}
	n := negotiateTerms(t, m, termMerchant("shop", 10000, 12, 40))
	if got := deref(n.Deal.Terms.WarrantyMonths); got != 24 {
		t.Fatalf("warranty %d, want 24", got)
	}
	n = negotiateTerms(t, m, termMerchant("shop", 10000, 12, 200))
	if got := deref(n.Deal.Terms.WarrantyMonths); got != 12 {
		t.Fatalf("warranty %d, want 12", got)
	}

	m.MaxUnitPriceCents = 9600
	m.Preferences = &agentbazaar.TermPreferences{PreferredWarrantyMonths: agentbazaar.IntPtr(24)}
	n = negotiateTerms(t, m, termMerchant("shop", 10000, 12, 100))
	if got := deref(n.Deal.Terms.WarrantyMonths); got != 12 {
		t.Fatalf("warranty %d, want 12", got)
	}
}

func TestBuyerReducesTermsForPrice(t *testing.T) {
	m := agentbazaar.Mandate{
		SKU: "ITEM", MaxUnitPriceCents: 9000, Currency: "USD", Quantity: 1,
		Preferences: &agentbazaar.TermPreferences{ShippingDayValueCents: 10},
	}
	shop := termMerchant("shop", 10000, 12, 50)
	shop.Products[0].FloorUnitPriceCents = 8500
	shop.ConcessionCents = 1
	n := negotiateTerms(t, m, shop)
	if got := deref(n.Deal.Terms.WarrantyMonths); got != 0 {
		t.Fatalf("warranty %d, want 0", got)
	}
}

func TestInvalidPreferences(t *testing.T) {
	m := agentbazaar.Mandate{
		SKU: "ITEM", MaxUnitPriceCents: 100, MinWarrantyMonths: 12,
		Preferences: &agentbazaar.TermPreferences{PreferredWarrantyMonths: agentbazaar.IntPtr(6)},
	}
	if normalizeMandate(&m) == nil {
		t.Fatal("expected invalid preferences")
	}
}
