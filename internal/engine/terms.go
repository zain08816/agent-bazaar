package engine

import (
	"github.com/zain08816/agent-bazaar/pkg/agentbazaar"
)

type termSet struct {
	warranty, shipping, returns int
}

func termsOf(t agentbazaar.GoodsTerms) termSet {
	return termSet{deref(t.WarrantyMonths), deref(t.ShippingDays), deref(t.ReturnsDays)}
}

func (s termSet) apply(t agentbazaar.GoodsTerms) agentbazaar.GoodsTerms {
	t.WarrantyMonths = agentbazaar.IntPtr(s.warranty)
	t.ShippingDays = agentbazaar.IntPtr(s.shipping)
	t.ReturnsDays = agentbazaar.IntPtr(s.returns)
	return t
}

func preferredTerms(m agentbazaar.Mandate, base termSet) termSet {
	p := m.Preferences
	out := base
	if p.PreferredWarrantyMonths != nil {
		out.warranty = max(out.warranty, *p.PreferredWarrantyMonths)
	}
	if p.PreferredShippingDays != nil {
		out.shipping = min(out.shipping, *p.PreferredShippingDays)
	}
	if p.PreferredReturnsDays != nil {
		out.returns = max(out.returns, *p.PreferredReturnsDays)
	}
	return out
}

// reducedTerms relaxes terms the buyer does not value, within the mandate's limits.
func reducedTerms(m agentbazaar.Mandate, base termSet) termSet {
	p := m.Preferences
	out := base
	if p.WarrantyMonthValueCents == 0 && p.PreferredWarrantyMonths == nil {
		out.warranty = m.MinWarrantyMonths
	}
	if p.ShippingDayValueCents == 0 && p.PreferredShippingDays == nil {
		if m.MaxShippingDays != nil {
			out.shipping = *m.MaxShippingDays
		} else {
			out.shipping = base.shipping + 3
		}
	}
	if p.ReturnsDayValueCents == 0 && p.PreferredReturnsDays == nil {
		out.returns = max(m.MinReturnsDays, min(base.returns, 14))
	}
	return out
}

// termPlan tracks which non-price terms the buyer requests from one merchant.
type termPlan struct {
	mandate   agentbazaar.Mandate
	ceiling   int
	base      termSet
	preferred termSet
	reduced   termSet
	current   termSet
	baseline  *agentbazaar.GoodsTerms
	probed    bool
	probing   bool
	relaxed   bool
}

func newTermPlan(m agentbazaar.Mandate, opening agentbazaar.GoodsTerms, ceiling int) *termPlan {
	if m.Preferences == nil {
		return nil
	}
	base := termsOf(opening)
	return &termPlan{
		mandate: m, ceiling: ceiling, base: base, current: base,
		preferred: preferredTerms(m, base),
		reduced:   reducedTerms(m, base),
	}
}

// next chooses the terms for the following offer. It reports whether the buyer
// should continue negotiating to evaluate those terms.
func (p *termPlan) next(quote agentbazaar.GoodsTerms, eligible bool, remaining int) (string, bool) {
	if p.probing {
		p.probing = false
		if eligible && p.worthUpgrade(*p.baseline, quote) {
			p.current = termsOf(quote)
			return "", false
		}
		p.current = termsOf(*p.baseline)
		return "Buyer returns to the standard terms", true
	}
	if !p.probed && p.preferred != p.base && eligible && remaining >= 2 {
		b := quote
		p.baseline = &b
		p.probed, p.probing = true, true
		p.current = p.preferred
		return "Buyer requests improved terms", true
	}
	if !eligible && !p.relaxed && p.reduced != p.base && remaining == 1 &&
		quote.UnitPriceCents > p.ceiling {
		p.relaxed = true
		p.probed = true
		p.current = p.reduced
		return "Buyer accepts reduced terms for a lower price", true
	}
	p.current = termsOf(quote)
	return "", false
}

func (p *termPlan) worthUpgrade(base, upgraded agentbazaar.GoodsTerms) bool {
	prefs := p.mandate.Preferences
	b, u := termsOf(base), termsOf(upgraded)
	if u.warranty <= b.warranty && u.shipping >= b.shipping && u.returns <= b.returns {
		return false
	}
	if prefs.WarrantyMonthValueCents == 0 && prefs.ShippingDayValueCents == 0 && prefs.ReturnsDayValueCents == 0 {
		return true
	}
	return p.mandate.EffectiveCost(upgraded) <= p.mandate.EffectiveCost(base)
}
