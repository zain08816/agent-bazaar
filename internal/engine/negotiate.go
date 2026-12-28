package engine

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/zain08816/agent-bazaar/internal/advisor"
	"github.com/zain08816/agent-bazaar/internal/market"
	"github.com/zain08816/agent-bazaar/pkg/agentbazaar"
)

type candidate struct {
	persona market.Listing
	session *agentbazaar.NegotiationSession
	terms   agentbazaar.GoodsTerms
	ok      bool
}

type merchantResult struct {
	peer      *Peer
	session   *agentbazaar.NegotiationSession
	steps     []Step
	candidate *candidate
}

func (e *Engine) collect(n *Negotiation, listings []market.Listing) []candidate {
	results := make([]*merchantResult, len(listings))
	limit := make(chan struct{}, 16)
	var wg sync.WaitGroup
	for i, listing := range listings {
		product, ok := listing.Product(n.Mandate.SKU)
		if !ok {
			continue
		}
		if len(n.Mandate.AllowedMerchants) > 0 && !contains(n.Mandate.AllowedMerchants, listing.AgentID) {
			continue
		}
		if n.Mandate.Category != "" && product.Category != n.Mandate.Category {
			continue
		}
		wg.Add(1)
		go func(i int, listing market.Listing, product market.PublicProduct) {
			defer wg.Done()
			limit <- struct{}{}
			defer func() { <-limit }()
			timeout := e.timeout * 4
			if n.Mandate.Preferences != nil {
				timeout += e.timeout
			}
			if e.Advisor != nil {
				timeout += 30 * time.Second
			}
			ctx, cancel := context.WithTimeout(context.Background(), timeout)
			defer cancel()
			results[i] = e.negotiate(ctx, n, listing, product)
		}(i, listing, product)
	}
	wg.Wait()

	var candidates []candidate
	for _, r := range results {
		if r == nil {
			continue
		}
		id := r.peer.Listing.AgentID
		n.Peers[id] = r.peer
		n.Sessions[id] = r.session
		n.Steps = append(n.Steps, r.steps...)
		if r.candidate != nil {
			candidates = append(candidates, *r.candidate)
		}
	}
	return candidates
}

func contains(list []string, value string) bool {
	for _, v := range list {
		if v == value {
			return true
		}
	}
	return false
}

func (e *Engine) negotiate(ctx context.Context, n *Negotiation, listing market.Listing, product market.PublicProduct) *merchantResult {
	sessionID := "sess_" + listing.AgentID + "_" + randomID(4)
	r := &merchantResult{
		peer:    &Peer{Listing: listing},
		session: agentbazaar.NewSession(sessionID, n.BuyerAgentID, listing.AgentID, agentbazaar.PartyBuyer, 12),
	}
	s := r.session
	add := func(kind StepKind, summary, detail string, act *agentbazaar.Act, terms *agentbazaar.GoodsTerms) {
		r.steps = append(r.steps, Step{
			Kind: kind, MerchantID: listing.AgentID, MerchantName: listing.Name,
			Summary: summary, Detail: detail, Act: act, Terms: terms,
		})
	}
	fail := func(err error) *merchantResult {
		r.peer.Failed = true
		r.steps = append(r.steps, Step{
			Kind: StepWithdraw, MerchantID: listing.AgentID, MerchantName: listing.Name,
			Summary: listing.Name + " unavailable",
			Detail:  err.Error(),
			Error:   &agentbazaar.APIError{Code: "MERCHANT_UNAVAILABLE", Message: err.Error()},
		})
		return r
	}

	m := n.Mandate
	ceiling := m.MaxUnitPriceCents
	if m.MaxTotalCents > 0 && m.MaxTotalCents/m.Quantity < ceiling {
		ceiling = m.MaxTotalCents / m.Quantity
	}
	opening := m.OpeningPriceCents
	if opening <= 0 {
		opening = buyerOffer(product.ListUnitPriceCents, 0, ceiling)
	}
	if opening > ceiling {
		opening = buyerOffer(product.ListUnitPriceCents, 0, ceiling)
	}

	w := max(m.MinWarrantyMonths, product.DefaultWarrantyMonths)
	ship := product.DefaultShippingDays
	if m.MaxShippingDays != nil && ship > *m.MaxShippingDays {
		ship = *m.MaxShippingDays
	}
	returns := max(m.MinReturnsDays, product.DefaultReturnsDays)
	offer := agentbazaar.GoodsTerms{
		DealType: "goods", SKU: m.SKU, Title: product.Title,
		Quantity: m.Quantity, UnitPriceCents: opening, Currency: m.Currency,
		WarrantyMonths: &w, ShippingDays: &ship, ReturnsDays: &returns,
	}
	commentary := "Buyer requests a quote"
	if e.Advisor != nil && m.OpeningPriceCents == 0 {
		if suggestion, err := e.Advisor.Suggest(ctx, advisor.Input{Role: "buyer", Terms: offer}); err == nil {
			if suggestion.UnitPriceCents != nil && *suggestion.UnitPriceCents >= 0 && *suggestion.UnitPriceCents <= m.MaxUnitPriceCents {
				offer.UnitPriceCents = *suggestion.UnitPriceCents
				opening = offer.UnitPriceCents
			}
			if suggestion.Commentary != "" {
				commentary = suggestion.Commentary
			}
		}
	}

	buyerTerms := offer
	plan := newTermPlan(m, offer, ceiling)
	rounds := 4
	if plan != nil {
		rounds = 5
	}
	for round := 0; round < rounds; round++ {
		now := e.now()
		act := agentbazaar.Act{
			Kind: agentbazaar.ActOffer, ActID: "act_" + randomID(6), SessionID: sessionID,
			Round: 1, Sequence: s.Sequence + 1, Sender: agentbazaar.PartyBuyer,
			Commentary: commentary,
		}
		terms := buyerTerms
		act.Terms = &terms
		kind := StepOffer
		summary := fmt.Sprintf("Offered %s to %s", agentbazaar.FormatMoney(terms.UnitPriceCents), listing.Name)
		if round > 0 {
			act.Kind = agentbazaar.ActCounteroffer
			act.Round = s.Round + 1
			act.InReplyTo = s.LatestOfferActID
			kind = StepCounteroffer
			summary = fmt.Sprintf("Buyer counters %s at %s", listing.Name, agentbazaar.FormatMoney(terms.UnitPriceCents))
			if plan != nil && termsOf(terms) != termsOf(*s.Transcript[len(s.Transcript)-1].Terms) {
				summary += fmt.Sprintf(" with %d-month warranty, %d-day shipping, and %d-day returns",
					deref(terms.WarrantyMonths), deref(terms.ShippingDays), deref(terms.ReturnsDays))
			}
		}
		act.Stamp(now, agentbazaar.DefaultOfferTTL)
		if err := s.ApplyAt(act, now); err != nil {
			return fail(err)
		}
		add(kind, summary, act.Commentary, &act, &terms)

		resp, err := e.exchange(ctx, n, r.peer, act, nil)
		if err != nil {
			return fail(err)
		}
		if resp.Act == nil {
			return fail(fmt.Errorf("merchant returned no quote"))
		}
		reply := *resp.Act
		if reply.Kind != agentbazaar.ActCounteroffer && reply.Kind != agentbazaar.ActWithdraw {
			return fail(fmt.Errorf("merchant returned an unexpected %s", reply.Kind))
		}
		if reply.Kind == agentbazaar.ActCounteroffer {
			t := reply.Terms
			if t == nil || t.SKU != m.SKU || t.Quantity != m.Quantity || t.Currency != m.Currency {
				return fail(fmt.Errorf("merchant quote does not match the requested product, quantity, or currency"))
			}
		}
		if err := s.ApplyAt(reply, e.now()); err != nil {
			return fail(err)
		}
		if reply.Kind == agentbazaar.ActWithdraw {
			add(StepWithdraw, listing.Name+" withdrew", reply.Commentary, &reply, nil)
			return r
		}
		quote := *reply.Terms
		add(StepCounteroffer, fmt.Sprintf("%s quotes %s", listing.Name, agentbazaar.FormatMoney(quote.UnitPriceCents)), reply.Commentary, &reply, &quote)

		eligible := m.Allows(quote, e.now(), n.BuyerAgentID)
		shortlist := func() *merchantResult {
			add(StepQuote, "Shortlist quote from "+listing.Name,
				fmt.Sprintf("Candidate offer · %s · warranty %d mo · ship %d d",
					agentbazaar.FormatMoney(quote.UnitPriceCents), deref(quote.WarrantyMonths), deref(quote.ShippingDays)),
				nil, &quote)
			r.candidate = &candidate{persona: listing, session: s, terms: quote, ok: true}
			return r
		}
		termNote, explore := "", false
		if plan != nil && round < rounds-1 {
			termNote, explore = plan.next(quote, eligible, rounds-1-round)
		}
		if eligible && !explore && (quote.UnitPriceCents <= m.AutoApproveMaxCents || round >= 1) {
			return shortlist()
		}
		if !eligible && !explore && round > 0 {
			// Stop if the merchant repeated its previous quote.
			previous := s.Transcript
			for j := len(previous) - 2; j >= 0; j-- {
				if previous[j].Sender == agentbazaar.PartyMerchant && previous[j].Terms != nil {
					if previous[j].Terms.UnitPriceCents == quote.UnitPriceCents && quote.UnitPriceCents > m.MaxUnitPriceCents {
						return r
					}
					break
				}
			}
		}
		if round == rounds-1 {
			if eligible {
				return shortlist()
			}
			return r
		}

		next := buyerOffer(product.ListUnitPriceCents, round+1, ceiling)
		if next <= buyerTerms.UnitPriceCents && m.OpeningPriceCents > 0 {
			// Continue from an explicit opening offer using the merchant's public list price.
			next = (buyerTerms.UnitPriceCents + min(quote.UnitPriceCents, product.ListUnitPriceCents)) / 2
			if next >= ceiling {
				next = buyerOffer(product.ListUnitPriceCents, round+1, ceiling)
			}
		}
		if next > ceiling {
			next = ceiling
		}
		if next >= quote.UnitPriceCents || next <= buyerTerms.UnitPriceCents {
			if eligible && !explore {
				return shortlist()
			}
			// Keep the previous buyer offer so the merchant can make further concessions.
			next = buyerTerms.UnitPriceCents
		}
		buyerTerms = quote
		buyerTerms.UnitPriceCents = next
		commentary = "Buyer proposes a lower price"
		if plan != nil {
			buyerTerms = plan.current.apply(buyerTerms)
			if termNote != "" {
				commentary = termNote
			}
		}
		if e.Advisor != nil {
			if suggestion, err := e.Advisor.Suggest(ctx, advisor.Input{Role: "buyer", Terms: buyerTerms}); err == nil {
				if p := suggestion.UnitPriceCents; p != nil && *p >= 0 && *p <= ceiling && *p < quote.UnitPriceCents {
					buyerTerms.UnitPriceCents = *p
				}
				if suggestion.Commentary != "" && termNote == "" {
					commentary = suggestion.Commentary
				}
			}
		}
	}
	return r
}

// buyerOffer derives an offer from the merchant's public list price.
// When that offer exceeds the buyer's private limit, the buyer uses a lower
// price from a coarse schedule instead of disclosing the limit.
func buyerOffer(list, round, ceiling int) int {
	percentages := []int{80, 86, 91, 95}
	pct := percentages[min(max(round, 0), len(percentages)-1)]
	offer := list * pct / 100
	if offer <= ceiling {
		return offer
	}
	for p := pct - pct%10; p > 0; p -= 10 {
		candidate := list * p / 100
		if candidate < ceiling {
			return candidate
		}
	}
	return 0
}
