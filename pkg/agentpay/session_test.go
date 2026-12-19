package agentpay

import "testing"

func TestSessionHappyPath(t *testing.T) {
	s := NewSession("sess-1", "buyer-1", "merchant-1", PartyBuyer, 5)
	w, ship := 12, 3
	terms := GoodsTerms{
		DealType: "goods", SKU: "WH-1000XM5", Quantity: 1,
		UnitPriceCents: 7800, Currency: "USD",
		WarrantyMonths: &w, ShippingDays: &ship,
	}
	offerID := "act-1"
	if err := s.Apply(Act{
		Kind: ActOffer, ActID: offerID, SessionID: "sess-1",
		Round: 1, Sequence: 1, Sender: PartyBuyer, Terms: &terms,
	}); err != nil {
		t.Fatal(err)
	}
	if s.State != StateNegotiating {
		t.Fatalf("state %s", s.State)
	}
	counter := terms
	counter.UnitPriceCents = 8000
	counterID := "act-2"
	if err := s.Apply(Act{
		Kind: ActCounteroffer, ActID: counterID, SessionID: "sess-1",
		Round: 2, Sequence: 2, Sender: PartyMerchant, InReplyTo: &offerID, Terms: &counter,
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.Apply(Act{
		Kind: ActAccept, ActID: "act-3", SessionID: "sess-1",
		Round: 2, Sequence: 3, Sender: PartyBuyer, InReplyTo: &counterID,
	}); err != nil {
		t.Fatal(err)
	}
	if s.State != StateCompleted || s.AcceptedTerms == nil {
		t.Fatalf("expected completed with terms, state=%s", s.State)
	}
	if s.AcceptedTerms.UnitPriceCents != 8000 {
		t.Fatalf("accepted price %d", s.AcceptedTerms.UnitPriceCents)
	}
}

func TestSessionTurnEnforcement(t *testing.T) {
	s := NewSession("sess-2", "b", "m", PartyBuyer, 5)
	w := 12
	terms := GoodsTerms{DealType: "goods", SKU: "X", Quantity: 1, UnitPriceCents: 100, Currency: "USD", WarrantyMonths: &w}
	offerID := "a1"
	_ = s.Apply(Act{Kind: ActOffer, ActID: offerID, SessionID: "sess-2", Round: 1, Sequence: 1, Sender: PartyBuyer, Terms: &terms})
	err := s.Apply(Act{
		Kind: ActCounteroffer, ActID: "a2", SessionID: "sess-2",
		Round: 2, Sequence: 2, Sender: PartyBuyer, InReplyTo: &offerID, Terms: &terms,
	})
	if err == nil || err.(*APIError).Code != ErrNotYourTurn {
		t.Fatalf("expected NOT_YOUR_TURN, got %v", err)
	}
}
