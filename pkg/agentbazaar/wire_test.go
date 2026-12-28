package agentbazaar

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"
	"time"
)

func TestSharedProtocolFixture(t *testing.T) {
	data, err := os.ReadFile("../../schemas/testdata/negotiation.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Transcript []json.RawMessage `json:"transcript"`
		Deal       DealRecord        `json:"deal"`
		Buyer      string            `json:"buyerAgentId"`
		Merchant   string            `json:"merchantAgentId"`
	}
	if err := json.Unmarshal(data, &fixture); err != nil {
		t.Fatal(err)
	}
	s := NewSession(fixture.Deal.SessionID, fixture.Buyer, fixture.Merchant, PartyBuyer, 12)
	for _, raw := range fixture.Transcript {
		a, err := ParseAct(raw)
		if err != nil {
			t.Fatal(err)
		}
		now, _ := time.Parse(time.RFC3339Nano, a.Timestamp)
		if err := s.ApplyAt(a, now); err != nil {
			t.Fatal(err)
		}
		encoded, err := json.Marshal(a)
		if err != nil {
			t.Fatal(err)
		}
		var before, after any
		_ = json.Unmarshal(raw, &before)
		_ = json.Unmarshal(encoded, &after)
		if !reflect.DeepEqual(before, after) {
			t.Fatalf("round trip changed message:\n%s\n%s", raw, encoded)
		}
	}
	deal, err := BuildDealRecord(s, fixture.Deal.ContextID)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(*deal, fixture.Deal) {
		t.Fatalf("deal mismatch:\n%+v\n%+v", *deal, fixture.Deal)
	}
}

func TestParseActRejectsInvalidMessages(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	a := Act{Kind: ActOffer, ActID: "a1", SessionID: "s1", Round: 1, Sequence: 1, Sender: PartyBuyer,
		Terms: &GoodsTerms{DealType: "goods", SKU: "BOOK-1", Quantity: 1, UnitPriceCents: 1000, Currency: "USD"}}
	a.Stamp(now, time.Minute)
	cases := map[string]func(map[string]any){
		"missing sender":     func(m map[string]any) { delete(m, "sender") },
		"unknown field":      func(m map[string]any) { m["budget"] = 100 },
		"missing expiration": func(m map[string]any) { delete(m, "expiresAt") },
		"invalid timestamp":  func(m map[string]any) { m["timestamp"] = "yesterday" },
		"reversed expiration": func(m map[string]any) {
			m["expiresAt"] = m["timestamp"]
		},
		"negative price": func(m map[string]any) {
			m["payload"].(map[string]any)["terms"].(map[string]any)["unitPriceCents"] = -1
		},
		"unknown schema": func(m map[string]any) { m["schema"] = "urn:other" },
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			b, _ := json.Marshal(a)
			var m map[string]any
			_ = json.Unmarshal(b, &m)
			change(m)
			b, _ = json.Marshal(m)
			if _, err := ParseAct(b); err == nil {
				t.Fatal("expected validation error")
			}
		})
	}
}

func TestOfferExpiration(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	s := NewSession("s1", "b", "m", PartyBuyer, 10)
	a := Act{Kind: ActOffer, ActID: "a1", SessionID: "s1", Round: 1, Sequence: 1, Sender: PartyBuyer,
		Terms: &GoodsTerms{DealType: "goods", SKU: "BOOK-1", Quantity: 1, UnitPriceCents: 1000, Currency: "USD"}}
	a.Stamp(now, time.Minute)
	if err := s.ApplyAt(a, now); err != nil {
		t.Fatal(err)
	}
	accept := Act{Kind: ActAccept, ActID: "a2", SessionID: "s1", Round: 1, Sequence: 2, Sender: PartyMerchant, InReplyTo: StringPtr("a1")}
	err := s.ApplyAt(accept, now.Add(time.Minute))
	if e, ok := err.(*APIError); !ok || e.Code != ErrOfferExpired {
		t.Fatalf("expected expired offer, got %v", err)
	}
	if s.Sequence != 1 {
		t.Fatal("expired act changed the session")
	}
	withdraw := Act{Kind: ActWithdraw, ActID: "a3", SessionID: "s1", Round: 1, Sequence: 2, Sender: PartyBuyer}
	if err := s.ApplyAt(withdraw, now.Add(2*time.Minute)); err != nil {
		t.Fatal(err)
	}
}
