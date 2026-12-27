// Package merchants provides the three demo merchant agent personas.
package merchants

import "github.com/zain08816/agent-bazaar/pkg/agentbazaar"

const (
	DefaultSKU   = "WH-1000XM5"
	DefaultTitle = "Sony WH-1000XM5"
)

// Persona is a named merchant with a deterministic negotiation style.
type Persona struct {
	AgentID         string                     `json:"agentId"`
	Name            string                     `json:"name"`
	Endpoint        string                     `json:"endpoint"`
	Style           string                     `json:"style"` // premium | budget | warranty
	ConcessionCents int                        `json:"concessionCents"`
	Policy          agentbazaar.MerchantPolicy `json:"policy"`
}

// Default returns Premium Audio Co, Budget Electronics, and Warranty Plus Shop.
func Default() []Persona {
	sku := DefaultSKU
	title := DefaultTitle
	return []Persona{
		{
			AgentID:         "merchant-premium",
			Name:            "Premium Audio Co",
			Endpoint:        "http://127.0.0.1:8001",
			Style:           "premium",
			ConcessionCents: 250,
			Policy: agentbazaar.MerchantPolicy{
				SKU:                   sku,
				Title:                 title,
				ListUnitPriceCents:    8999,
				FloorUnitPriceCents:   8200,
				Currency:              "USD",
				DefaultWarrantyMonths: 12,
				DefaultShippingDays:   2,
				DefaultReturnsDays:    30,
				MaxWarrantyMonths:     36,
				MinShippingDays:       1,
				AllowedLevers:         []string{"unitPriceCents", "warrantyMonths", "shippingDays"},
				Tags:                  []string{"audio", "premium", sku},
			},
		},
		{
			AgentID:         "merchant-budget",
			Name:            "Budget Electronics",
			Endpoint:        "http://127.0.0.1:8002",
			Style:           "budget",
			ConcessionCents: 100,
			Policy: agentbazaar.MerchantPolicy{
				SKU:                   sku,
				Title:                 title,
				ListUnitPriceCents:    8499,
				FloorUnitPriceCents:   7400,
				Currency:              "USD",
				DefaultWarrantyMonths: 12,
				DefaultShippingDays:   5,
				DefaultReturnsDays:    30,
				MaxWarrantyMonths:     24,
				MinShippingDays:       1,
				AllowedLevers:         []string{"unitPriceCents", "warrantyMonths", "shippingDays"},
				Tags:                  []string{"audio", "budget", sku},
			},
		},
		{
			AgentID:         "merchant-warranty",
			Name:            "Warranty Plus Shop",
			Endpoint:        "http://127.0.0.1:8003",
			Style:           "warranty",
			ConcessionCents: 180,
			Policy: agentbazaar.MerchantPolicy{
				SKU:                   sku,
				Title:                 title,
				ListUnitPriceCents:    8799,
				FloorUnitPriceCents:   7600,
				Currency:              "USD",
				DefaultWarrantyMonths: 24,
				DefaultShippingDays:   4,
				DefaultReturnsDays:    45,
				MaxWarrantyMonths:     36,
				MinShippingDays:       1,
				AllowedLevers:         []string{"unitPriceCents", "warrantyMonths", "shippingDays"},
				Tags:                  []string{"audio", "warranty", sku},
			},
		},
	}
}

// ByID looks up a persona by agent ID.
func ByID(id string) (Persona, bool) {
	for _, p := range Default() {
		if p.AgentID == id {
			return p, true
		}
	}
	return Persona{}, false
}

// CounterTerms returns a counter-offer, or nil to accept the incoming terms.
func CounterTerms(persona Persona, incoming agentbazaar.GoodsTerms) (*agentbazaar.GoodsTerms, error) {
	policy := persona.Policy
	clampedPrice := incoming.UnitPriceCents
	if clampedPrice < policy.FloorUnitPriceCents {
		clampedPrice = policy.FloorUnitPriceCents
	}
	warranty := policy.DefaultWarrantyMonths
	if incoming.WarrantyMonths != nil {
		warranty = *incoming.WarrantyMonths
	}
	shipping := policy.DefaultShippingDays
	if incoming.ShippingDays != nil {
		shipping = *incoming.ShippingDays
	}
	returns := policy.DefaultReturnsDays
	if returns == 0 {
		returns = 30
	}
	if incoming.ReturnsDays != nil {
		returns = *incoming.ReturnsDays
	}

	probe := agentbazaar.GoodsTerms{
		DealType:       "goods",
		SKU:            incoming.SKU,
		Quantity:       incoming.Quantity,
		UnitPriceCents: clampedPrice,
		Currency:       incoming.Currency,
		Title:          policy.Title,
		WarrantyMonths: &warranty,
		ShippingDays:   &shipping,
		ReturnsDays:    &returns,
	}
	if err := policy.AssertWithinPolicy(probe); err != nil {
		return nil, err
	}

	comfort := policy.FloorUnitPriceCents + persona.ConcessionCents
	if incoming.UnitPriceCents >= comfort {
		if persona.Style == "warranty" {
			want := 24
			if incoming.WarrantyMonths != nil && *incoming.WarrantyMonths >= want {
				return nil, nil
			}
		} else {
			return nil, nil
		}
	}

	target := (incoming.UnitPriceCents + comfort) / 2
	if target < policy.FloorUnitPriceCents {
		target = policy.FloorUnitPriceCents
	}
	if target < incoming.UnitPriceCents && incoming.UnitPriceCents >= policy.FloorUnitPriceCents {
		return nil, nil
	}

	w := warranty
	s := shipping
	switch persona.Style {
	case "premium":
		floorPlus := policy.FloorUnitPriceCents + 200
		if target < floorPlus {
			target = floorPlus
		}
		if w < policy.DefaultWarrantyMonths {
			w = policy.DefaultWarrantyMonths
		}
	case "budget":
		if target > comfort {
			target = comfort
		}
		if target < policy.FloorUnitPriceCents {
			target = policy.FloorUnitPriceCents
		}
		if s > 7 {
			s = 7
		}
		if s < policy.MinShippingDays {
			s = policy.MinShippingDays
		}
	case "warranty":
		if w < 24 {
			w = 24
		}
		if w < policy.DefaultWarrantyMonths {
			w = policy.DefaultWarrantyMonths
		}
		if target < policy.FloorUnitPriceCents {
			target = policy.FloorUnitPriceCents
		}
	}
	if w > policy.MaxWarrantyMonths && policy.MaxWarrantyMonths > 0 {
		w = policy.MaxWarrantyMonths
	}
	if s < policy.MinShippingDays {
		s = policy.MinShippingDays
	}

	out := agentbazaar.GoodsTerms{
		DealType:       "goods",
		SKU:            policy.SKU,
		Title:          policy.Title,
		Quantity:       incoming.Quantity,
		UnitPriceCents: target,
		Currency:       policy.Currency,
		WarrantyMonths: &w,
		ShippingDays:   &s,
		ReturnsDays:    &returns,
	}
	return &out, nil
}
