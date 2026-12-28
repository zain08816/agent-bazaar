package agentbazaar

import (
	"fmt"
	"time"
)

// EvaluateMandate checks terms against a mandate and returns per-rule results.
func EvaluateMandate(m Mandate, terms GoodsTerms, now time.Time, buyerAgentID string) (ok bool, checks []PolicyCheck) {
	checks = make([]PolicyCheck, 0, 8)

	skuOK := terms.SKU == m.SKU
	checks = append(checks, PolicyCheck{
		Rule:   "sku",
		Passed: skuOK,
		Detail: fmt.Sprintf("required %s, got %s", m.SKU, terms.SKU),
	})

	currency := m.Currency
	if currency == "" {
		currency = "USD"
	}
	curOK := terms.Currency == currency
	checks = append(checks, PolicyCheck{
		Rule:   "currency",
		Passed: curOK,
		Detail: fmt.Sprintf("required %s, got %s", currency, terms.Currency),
	})

	qty := m.Quantity
	if qty <= 0 {
		qty = 1
	}
	qtyOK := terms.Quantity == qty
	checks = append(checks, PolicyCheck{
		Rule:   "quantity",
		Passed: qtyOK,
		Detail: fmt.Sprintf("required %d, got %d", qty, terms.Quantity),
	})

	priceOK := terms.UnitPriceCents <= m.MaxUnitPriceCents
	checks = append(checks, PolicyCheck{
		Rule:   "maxUnitPriceCents",
		Passed: priceOK,
		Detail: fmt.Sprintf("max %s, got %s", FormatMoney(m.MaxUnitPriceCents), FormatMoney(terms.UnitPriceCents)),
	})

	warranty := 0
	if terms.WarrantyMonths != nil {
		warranty = *terms.WarrantyMonths
	}
	warrantyOK := warranty >= m.MinWarrantyMonths
	checks = append(checks, PolicyCheck{
		Rule:   "minWarrantyMonths",
		Passed: warrantyOK,
		Detail: fmt.Sprintf("min %d mo, got %d mo", m.MinWarrantyMonths, warranty),
	})

	if m.MaxShippingDays != nil {
		shipping := 1_000_000_000
		if terms.ShippingDays != nil {
			shipping = *terms.ShippingDays
		}
		shipOK := shipping <= *m.MaxShippingDays
		checks = append(checks, PolicyCheck{
			Rule:   "maxShippingDays",
			Passed: shipOK,
			Detail: fmt.Sprintf("max %d days, got %d days", *m.MaxShippingDays, shipping),
		})
	}

	if m.ExpiresAt != nil {
		expOK := !now.After(*m.ExpiresAt)
		checks = append(checks, PolicyCheck{
			Rule:   "expiresAt",
			Passed: expOK,
			Detail: fmt.Sprintf("expires %s, now %s", m.ExpiresAt.UTC().Format(time.RFC3339), now.UTC().Format(time.RFC3339)),
		})
	}

	if m.AllowedAgentID != "" {
		agentOK := buyerAgentID == m.AllowedAgentID
		checks = append(checks, PolicyCheck{
			Rule:   "allowedAgentId",
			Passed: agentOK,
			Detail: fmt.Sprintf("allowed %s, got %s", m.AllowedAgentID, buyerAgentID),
		})
	}

	if m.MaxTotalCents > 0 {
		totalOK := terms.Quantity > 0 && terms.UnitPriceCents >= 0 &&
			(terms.UnitPriceCents == 0 || terms.Quantity <= m.MaxTotalCents/terms.UnitPriceCents)
		checks = append(checks, PolicyCheck{
			Rule: "maxTotalCents", Passed: totalOK,
			Detail: fmt.Sprintf("maximum total %s", FormatMoney(m.MaxTotalCents)),
		})
	}
	if m.MinReturnsDays > 0 {
		returns := 0
		if terms.ReturnsDays != nil {
			returns = *terms.ReturnsDays
		}
		checks = append(checks, PolicyCheck{
			Rule: "minReturnsDays", Passed: returns >= m.MinReturnsDays,
			Detail: fmt.Sprintf("min %d days, got %d days", m.MinReturnsDays, returns),
		})
	}
	if terms.UnitPriceCents < 0 {
		checks = append(checks, PolicyCheck{Rule: "unitPriceCents", Passed: false, Detail: "price must not be negative"})
	}

	ok = true
	for _, c := range checks {
		if !c.Passed {
			ok = false
			break
		}
	}
	return ok, checks
}

// Allows is a convenience wrapper around EvaluateMandate.
func (m Mandate) Allows(terms GoodsTerms, now time.Time, buyerAgentID string) bool {
	ok, _ := EvaluateMandate(m, terms, now, buyerAgentID)
	return ok
}

// AssertAllows returns a structured APIError when the mandate is violated.
func (m Mandate) AssertAllows(terms GoodsTerms, now time.Time, buyerAgentID string) error {
	if m.ExpiresAt != nil && now.After(*m.ExpiresAt) {
		return &APIError{Code: ErrMandateExpired, Message: "Mandate has expired"}
	}
	if m.AllowedAgentID != "" && buyerAgentID != m.AllowedAgentID {
		return &APIError{
			Code:    ErrAgentUnregistered,
			Message: "Buyer agent is not registered for this mandate",
			Details: map[string]any{"allowedAgentId": m.AllowedAgentID, "buyerAgentId": buyerAgentID},
		}
	}
	ok, checks := EvaluateMandate(m, terms, now, buyerAgentID)
	if ok {
		return nil
	}
	failed := make([]string, 0)
	for _, c := range checks {
		if !c.Passed {
			failed = append(failed, c.Rule)
		}
	}
	return &APIError{
		Code:    ErrMandateExceeded,
		Message: "Terms violate buyer mandate",
		Details: map[string]any{"failedRules": failed, "checks": checks},
	}
}

// NeedsHumanApproval is true when price is above the auto-approve soft cap
// but still within the hard max.
func (m Mandate) NeedsHumanApproval(terms GoodsTerms) bool {
	if m.RequireApproval {
		return true
	}
	if m.AutoApproveMaxCents <= 0 {
		return false
	}
	return terms.UnitPriceCents > m.AutoApproveMaxCents && terms.UnitPriceCents <= m.MaxUnitPriceCents
}

// ListTerms builds list-price terms from a merchant policy.
func (p MerchantPolicy) ListTerms(quantity int) GoodsTerms {
	if quantity <= 0 {
		quantity = 1
	}
	w := p.DefaultWarrantyMonths
	s := p.DefaultShippingDays
	r := p.DefaultReturnsDays
	if r == 0 {
		r = 30
	}
	title := p.Title
	if title == "" {
		title = p.SKU
	}
	currency := p.Currency
	if currency == "" {
		currency = "USD"
	}
	return GoodsTerms{
		DealType:       "goods",
		SKU:            p.SKU,
		Title:          title,
		Quantity:       quantity,
		UnitPriceCents: p.ListUnitPriceCents,
		Currency:       currency,
		WarrantyMonths: &w,
		ShippingDays:   &s,
		ReturnsDays:    &r,
	}
}

// AssertWithinPolicy validates terms against merchant floor/lever limits.
func (p MerchantPolicy) AssertWithinPolicy(terms GoodsTerms) error {
	if terms.SKU != p.SKU {
		return &APIError{Code: ErrUnknownSKU, Message: fmt.Sprintf("SKU %s not in catalog", terms.SKU)}
	}
	currency := p.Currency
	if currency == "" {
		currency = "USD"
	}
	if terms.Currency != currency {
		return &APIError{Code: ErrPolicyViolation, Message: "Currency mismatch"}
	}
	if terms.UnitPriceCents < p.FloorUnitPriceCents {
		return &APIError{
			Code:    ErrPolicyViolation,
			Message: "Price does not satisfy the merchant's pricing policy",
		}
	}
	warranty := 0
	if terms.WarrantyMonths != nil {
		warranty = *terms.WarrantyMonths
	}
	maxW := p.MaxWarrantyMonths
	if maxW == 0 {
		maxW = 36
	}
	if warranty > maxW {
		return &APIError{Code: ErrPolicyViolation, Message: "Warranty above merchant max"}
	}
	shipping := p.DefaultShippingDays
	if terms.ShippingDays != nil {
		shipping = *terms.ShippingDays
	}
	minS := p.MinShippingDays
	if minS == 0 {
		minS = 1
	}
	if shipping < minS {
		return &APIError{Code: ErrPolicyViolation, Message: "Shipping faster than merchant allows"}
	}
	return nil
}
