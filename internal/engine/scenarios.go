package engine

import (
	"time"

	"github.com/zain08816/agent-bazaar/internal/merchants"
	"github.com/zain08816/agent-bazaar/pkg/agentpay"
)

// ScenarioID identifies a demo preset.
type ScenarioID string

const (
	ScenarioWithinMandate ScenarioID = "within-mandate"
	ScenarioNeedsApproval ScenarioID = "needs-approval"
	ScenarioHardCap       ScenarioID = "hard-cap-exceeded"
	ScenarioExpired       ScenarioID = "expired-mandate"
	ScenarioUnknownAgent  ScenarioID = "unknown-agent"
)

// Scenario is a named demo preset with a starting mandate.
type Scenario struct {
	ID          ScenarioID       `json:"id"`
	Name        string           `json:"name"`
	Description string           `json:"description"`
	Expected    string           `json:"expectedOutcome"`
	Mandate     agentpay.Mandate `json:"mandate"`
	BuyerAgentID string          `json:"buyerAgentId"`
}

// Scenarios returns the five interactive demo presets.
func Scenarios(now time.Time) []Scenario {
	maxShip := 7
	expired := now.Add(-2 * time.Hour)
	return []Scenario{
		{
			ID:          ScenarioWithinMandate,
			Name:        "Within mandate — auto-pay",
			Description: "Price lands under the auto-approve soft cap. Negotiation completes and a scoped token is minted automatically.",
			Expected:    "completed + payment minted",
			BuyerAgentID: "buyer-demo-001",
			Mandate: agentpay.Mandate{
				SKU:                 merchants.DefaultSKU,
				MaxUnitPriceCents:   8500,
				AutoApproveMaxCents: 8000,
				Currency:            "USD",
				Quantity:            1,
				MinWarrantyMonths:   12,
				MaxShippingDays:     &maxShip,
				AllowedAgentID:      "buyer-demo-001",
				Category:            "audio",
			},
		},
		{
			ID:          ScenarioNeedsApproval,
			Name:        "Over soft limit — human approval",
			Description: "Best deal is above the auto-approve soft cap but within the hard max. Flow pauses for Approve / Decline.",
			Expected:    "approval_required → approve → payment",
			BuyerAgentID: "buyer-demo-001",
			Mandate: agentpay.Mandate{
				SKU:                 merchants.DefaultSKU,
				MaxUnitPriceCents:   9000,
				AutoApproveMaxCents: 7000, // below every merchant floor → winner always needs consent
				Currency:            "USD",
				Quantity:            1,
				MinWarrantyMonths:   12,
				MaxShippingDays:     &maxShip,
				AllowedAgentID:      "buyer-demo-001",
				Category:            "audio",
			},
		},
		{
			ID:          ScenarioHardCap,
			Name:        "Hard cap exceeded — declined",
			Description: "Mandate hard max is below every merchant floor. Negotiation ends with MANDATE_EXCEEDED.",
			Expected:    "rejected with MANDATE_EXCEEDED",
			BuyerAgentID: "buyer-demo-001",
			Mandate: agentpay.Mandate{
				SKU:                 merchants.DefaultSKU,
				MaxUnitPriceCents:   7000,
				AutoApproveMaxCents: 6500,
				Currency:            "USD",
				Quantity:            1,
				MinWarrantyMonths:   12,
				MaxShippingDays:     &maxShip,
				AllowedAgentID:      "buyer-demo-001",
				Category:            "audio",
			},
		},
		{
			ID:          ScenarioExpired,
			Name:        "Expired mandate — rejected",
			Description: "Mandate expiry is in the past. Engine rejects before payment with MANDATE_EXPIRED.",
			Expected:    "rejected with MANDATE_EXPIRED",
			BuyerAgentID: "buyer-demo-001",
			Mandate: agentpay.Mandate{
				SKU:                 merchants.DefaultSKU,
				MaxUnitPriceCents:   9000,
				AutoApproveMaxCents: 8500,
				Currency:            "USD",
				Quantity:            1,
				MinWarrantyMonths:   12,
				MaxShippingDays:     &maxShip,
				ExpiresAt:           &expired,
				AllowedAgentID:      "buyer-demo-001",
				Category:            "audio",
			},
		},
		{
			ID:          ScenarioUnknownAgent,
			Name:        "Unknown agent — blocked",
			Description: "Buyer agent ID is not on the mandate allow-list. Engine returns AGENT_UNREGISTERED.",
			Expected:    "rejected with AGENT_UNREGISTERED",
			BuyerAgentID: "buyer-unknown-999",
			Mandate: agentpay.Mandate{
				SKU:                 merchants.DefaultSKU,
				MaxUnitPriceCents:   9000,
				AutoApproveMaxCents: 8500,
				Currency:            "USD",
				Quantity:            1,
				MinWarrantyMonths:   12,
				MaxShippingDays:     &maxShip,
				AllowedAgentID:      "buyer-demo-001",
				Category:            "audio",
			},
		},
	}
}

// ScenarioByID finds a scenario preset.
func ScenarioByID(id ScenarioID, now time.Time) (Scenario, bool) {
	for _, s := range Scenarios(now) {
		if s.ID == id {
			return s, true
		}
	}
	return Scenario{}, false
}
