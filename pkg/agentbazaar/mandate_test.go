package agentbazaar

import (
	"testing"
	"time"
)

func TestMandateAllowsAndBlocks(t *testing.T) {
	maxShip := 5
	m := Mandate{
		SKU:                 "WH-1000XM5",
		MaxUnitPriceCents:   8000,
		AutoApproveMaxCents: 7500,
		Currency:            "USD",
		Quantity:            1,
		MinWarrantyMonths:   12,
		MaxShippingDays:     &maxShip,
		AllowedAgentID:      "buyer-1",
	}
	w, s := 24, 3
	terms := GoodsTerms{
		DealType: "goods", SKU: "WH-1000XM5", Quantity: 1,
		UnitPriceCents: 7800, Currency: "USD",
		WarrantyMonths: &w, ShippingDays: &s,
	}
	if !m.Allows(terms, time.Now().UTC(), "buyer-1") {
		t.Fatal("expected allows")
	}
	terms.UnitPriceCents = 9000
	if m.Allows(terms, time.Now().UTC(), "buyer-1") {
		t.Fatal("expected hard cap fail")
	}
}

func TestNeedsHumanApproval(t *testing.T) {
	m := Mandate{MaxUnitPriceCents: 9000, AutoApproveMaxCents: 7500}
	terms := GoodsTerms{UnitPriceCents: 8000}
	if !m.NeedsHumanApproval(terms) {
		t.Fatal("expected approval needed")
	}
	terms.UnitPriceCents = 7000
	if m.NeedsHumanApproval(terms) {
		t.Fatal("expected auto-approve")
	}
}

func TestExpiredAndUnregistered(t *testing.T) {
	past := time.Now().UTC().Add(-time.Hour)
	m := Mandate{
		SKU: "X", MaxUnitPriceCents: 100, Currency: "USD", Quantity: 1,
		ExpiresAt: &past, AllowedAgentID: "buyer-1",
	}
	terms := GoodsTerms{DealType: "goods", SKU: "X", Quantity: 1, UnitPriceCents: 50, Currency: "USD"}
	err := m.AssertAllows(terms, time.Now().UTC(), "buyer-1")
	if err == nil || err.(*APIError).Code != ErrMandateExpired {
		t.Fatalf("expected MANDATE_EXPIRED, got %v", err)
	}
	future := time.Now().UTC().Add(time.Hour)
	m.ExpiresAt = &future
	err = m.AssertAllows(terms, time.Now().UTC(), "buyer-other")
	if err == nil || err.(*APIError).Code != ErrAgentUnregistered {
		t.Fatalf("expected AGENT_UNREGISTERED, got %v", err)
	}
}
