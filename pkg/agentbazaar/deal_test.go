package agentbazaar

import (
	"testing"
)

func TestBuildAndVerifyDealRecord(t *testing.T) {
	s := NewSession("sess-r", "buyer-1", "merchant-1", PartyBuyer, 5)
	w, ship := 24, 4
	terms := GoodsTerms{
		DealType: "goods", SKU: "WH-1000XM5", Title: "Sony WH-1000XM5", Quantity: 1,
		UnitPriceCents: 7800, Currency: "USD", WarrantyMonths: &w, ShippingDays: &ship,
	}
	offerID := "o1"
	_ = s.Apply(Act{Kind: ActOffer, ActID: offerID, SessionID: "sess-r", Round: 1, Sequence: 1, Sender: PartyBuyer, Terms: &terms})
	_ = s.Apply(Act{Kind: ActAccept, ActID: "a1", SessionID: "sess-r", Round: 1, Sequence: 2, Sender: PartyMerchant, InReplyTo: &offerID})

	deal, err := BuildDealRecord(s, "ctx-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(deal.RecordHash) != 64 {
		t.Fatalf("bad deal hash %q", deal.RecordHash)
	}
	ok, computed, err := VerifyDealRecord(deal)
	if err != nil {
		t.Fatal(err)
	}
	if !ok || computed != deal.RecordHash {
		t.Fatalf("verify failed ok=%v computed=%s", ok, computed)
	}
	// Tamper
	deal.Terms.UnitPriceCents = 1
	ok, _, err = VerifyDealRecord(deal)
	if err != nil {
		t.Fatal(err)
	}
	if ok {
		t.Fatal("tampered deal record should not verify")
	}
}
