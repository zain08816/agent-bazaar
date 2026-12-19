package agentpay

import (
	"testing"
	"time"
)

func TestBuildAndVerifyReceipt(t *testing.T) {
	s := NewSession("sess-r", "buyer-1", "merchant-1", PartyBuyer, 5)
	w, ship := 24, 4
	terms := GoodsTerms{
		DealType: "goods", SKU: "WH-1000XM5", Title: "Sony WH-1000XM5", Quantity: 1,
		UnitPriceCents: 7800, Currency: "USD", WarrantyMonths: &w, ShippingDays: &ship,
	}
	offerID := "o1"
	_ = s.Apply(Act{Kind: ActOffer, ActID: offerID, SessionID: "sess-r", Round: 1, Sequence: 1, Sender: PartyBuyer, Terms: &terms})
	_ = s.Apply(Act{Kind: ActAccept, ActID: "a1", SessionID: "sess-r", Round: 1, Sequence: 2, Sender: PartyMerchant, InReplyTo: &offerID})

	now := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)
	_, dealHash, err := BuildDealDraft(s, "ctx-1")
	if err != nil {
		t.Fatal(err)
	}
	auth := MintPaymentAuthorization(dealHash, terms, "buyer-1", "merchant-1", "idem-1", now)
	ledger := SettleLedger(&auth, now)
	receipt, err := BuildReceipt("neg-1", "ctx-1", s, &auth, &ledger)
	if err != nil {
		t.Fatal(err)
	}
	if receipt.ReceiptHash == "" || len(receipt.ReceiptHash) != 64 {
		t.Fatalf("bad receipt hash %q", receipt.ReceiptHash)
	}
	ok, computed, err := VerifyReceipt(receipt)
	if err != nil {
		t.Fatal(err)
	}
	if !ok || computed != receipt.ReceiptHash {
		t.Fatalf("verify failed ok=%v computed=%s", ok, computed)
	}
	// Tamper
	receipt.Terms.UnitPriceCents = 1
	ok, _, err = VerifyReceipt(receipt)
	if err != nil {
		t.Fatal(err)
	}
	if ok {
		t.Fatal("tampered receipt should not verify")
	}
}
