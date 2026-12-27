package engine

import (
	"time"

	"github.com/zain08816/agent-bazaar/internal/merchants"
	"github.com/zain08816/agent-bazaar/pkg/agentbazaar"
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
	ID           ScenarioID          `json:"id"`
	Name         string              `json:"name"`
	Description  string              `json:"description"`
	Expected     string              `json:"expectedOutcome"`
	Mandate      agentbazaar.Mandate `json:"mandate"`
	BuyerAgentID string              `json:"buyerAgentId"`
}

// Scenarios returns the five interactive demo presets.
func Scenarios(now time.Time) []Scenario {
	maxShip := 7
	expired := now.Add(-2 * time.Hour)
	return []Scenario{
		{
			ID:           ScenarioWithinMandate,
			Name:         "Within mandate — automatic acceptance",
			Description:  "The selected offer is within the automatic approval threshold, and the negotiation completes with a deal record.",
			Expected:     "completed with a deal record",
			BuyerAgentID: "buyer-demo-001",
			Mandate: agentbazaar.Mandate{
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
			ID:           ScenarioNeedsApproval,
			Name:         "Human approval required",
			Description:  "The best offer exceeds the automatic approval threshold but is within the maximum price. Approve or decline the deal.",
			Expected:     "approval_required → approve → deal record",
			BuyerAgentID: "buyer-demo-001",
			Mandate: agentbazaar.Mandate{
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
			ID:           ScenarioHardCap,
			Name:         "Maximum price exceeded",
			Description:  "The maximum price is below every merchant's minimum price. The negotiation ends without a deal.",
			Expected:     "rejected with MANDATE_EXCEEDED",
			BuyerAgentID: "buyer-demo-001",
			Mandate: agentbazaar.Mandate{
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
			ID:           ScenarioExpired,
			Name:         "Expired mandate — rejected",
			Description:  "The mandate has expired, so the negotiation is rejected.",
			Expected:     "rejected with MANDATE_EXPIRED",
			BuyerAgentID: "buyer-demo-001",
			Mandate: agentbazaar.Mandate{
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
			ID:           ScenarioUnknownAgent,
			Name:         "Unknown agent — blocked",
			Description:  "The buyer agent is not permitted by the mandate, so the negotiation is rejected.",
			Expected:     "rejected with AGENT_UNREGISTERED",
			BuyerAgentID: "buyer-unknown-999",
			Mandate: agentbazaar.Mandate{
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
