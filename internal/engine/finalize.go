package engine

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/zain08816/agent-bazaar/internal/market"
	"github.com/zain08816/agent-bazaar/internal/store"
	"github.com/zain08816/agent-bazaar/pkg/agentbazaar"
)

func (e *Engine) closeSessions(n *Negotiation, keep string, now time.Time) ([]Step, error) {
	ids := make([]string, 0, len(n.Sessions))
	for id := range n.Sessions {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	results := make([]*Step, len(ids))
	var wg sync.WaitGroup
	for i, id := range ids {
		session := n.Sessions[id]
		if id == keep || (session.State != agentbazaar.StateActive && session.State != agentbazaar.StateNegotiating) {
			continue
		}
		peer := n.Peers[id]
		act := agentbazaar.Act{
			Kind: agentbazaar.ActWithdraw, ActID: "act_" + randomID(6),
			SessionID: session.SessionID, Round: session.Round, Sequence: session.Sequence + 1,
			Sender: agentbazaar.PartyBuyer, Commentary: "Buyer closed this negotiation",
		}
		act.Stamp(now, agentbazaar.DefaultOfferTTL)
		if err := session.ApplyAt(act, now); err != nil {
			wg.Wait()
			return nil, err
		}
		step := &Step{
			Kind: StepWithdraw, MerchantID: id, MerchantName: e.name(n, id),
			Summary: "Buyer withdrew from " + e.name(n, id), Act: &act,
		}
		results[i] = step
		if peer == nil {
			continue
		}
		if peer.Failed {
			step.Detail = "The merchant was unavailable; its quote will expire."
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			ctx, cancel := context.WithTimeout(context.Background(), e.timeout)
			defer cancel()
			if _, err := e.exchange(ctx, n, peer, act, nil); err != nil {
				step.Detail = "Withdrawal could not be delivered; the merchant's quote will expire."
			}
		}()
	}
	wg.Wait()
	var steps []Step
	for _, step := range results {
		if step != nil {
			steps = append(steps, *step)
		}
	}
	return steps, nil
}

func (e *Engine) checkFinal(n *Negotiation, now time.Time) error {
	if n.WinnerTerms == nil || n.WinnerMerchantID == "" {
		return &agentbazaar.APIError{Code: agentbazaar.ErrInvalidRequest, Message: "No winning deal"}
	}
	session := n.Sessions[n.WinnerMerchantID]
	if session == nil {
		return &agentbazaar.APIError{Code: agentbazaar.ErrInvalidRequest, Message: "Winning session incomplete"}
	}
	if err := n.Mandate.AssertAllows(*n.WinnerTerms, now, n.BuyerAgentID); err != nil {
		return err
	}
	if session.Expired(now) {
		return &agentbazaar.APIError{Code: agentbazaar.ErrOfferExpired, Message: "The selected offer has expired"}
	}
	return nil
}

func (e *Engine) finalize(n *Negotiation, now time.Time) error {
	err := e.finalizeWinner(n, now)
	if err == nil {
		return nil
	}
	// Try the next quote only when the merchant definitely refused the acceptance.
	if !errors.Is(err, errRefused) {
		return err
	}
	firstErr := err
	for _, id := range n.candidates {
		if id == n.WinnerMerchantID {
			continue
		}
		s := n.Sessions[id]
		if s == nil || s.State != agentbazaar.StateNegotiating || len(s.Transcript) == 0 {
			continue
		}
		last := s.Transcript[len(s.Transcript)-1]
		if last.Sender != agentbazaar.PartyMerchant || last.Terms == nil {
			continue
		}
		// A fallback quote must not bypass human approval.
		if n.Mandate.NeedsHumanApproval(*last.Terms) {
			continue
		}
		n.Steps = append(n.Steps, Step{
			Kind: StepSelectWinner, MerchantID: id, MerchantName: e.name(n, id),
			Summary: "Selected next quote from " + e.name(n, id),
			Detail:  firstErr.Error(), Terms: last.Terms,
		})
		n.WinnerMerchantID = id
		t := *last.Terms
		n.WinnerTerms = &t
		err = e.finalizeWinner(n, e.now())
		if err == nil {
			return nil
		}
		if !errors.Is(err, errRefused) {
			return err
		}
	}
	return err
}

var errRefused = errors.New("merchant refused acceptance")

type refusal struct{ error }

func (r refusal) Unwrap() []error { return []error{r.error, errRefused} }

func (e *Engine) finalizeWinner(n *Negotiation, now time.Time) error {
	if err := e.checkFinal(n, now); err != nil {
		return err
	}
	session := store.Clone(n.Sessions[n.WinnerMerchantID])
	peer := n.Peers[n.WinnerMerchantID]
	if peer == nil {
		return badRequest("Winning merchant is missing")
	}
	accept := agentbazaar.Act{
		Kind: agentbazaar.ActAccept, ActID: "act_" + randomID(6),
		SessionID: session.SessionID, Round: session.Round, Sequence: session.Sequence + 1,
		Sender: agentbazaar.PartyBuyer, InReplyTo: session.LatestOfferActID,
		Commentary: "Buyer accepted the selected merchant's quote",
	}
	accept.Stamp(now, agentbazaar.DefaultOfferTTL)
	if err := session.ApplyAt(accept, now); err != nil {
		return err
	}
	deal, err := agentbazaar.BuildDealRecord(session, n.ContextID)
	if err != nil {
		return err
	}
	key, err := e.keys.Get("buyer:" + n.BuyerAgentID)
	if err != nil {
		return err
	}
	if err := agentbazaar.SignDeal(deal, agentbazaar.PartyBuyer, key); err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(), e.timeout*2)
	defer cancel()
	resp, err := e.exchange(ctx, n, peer, accept, deal)
	if err != nil && peer.Listing.Remote && !isDefinitive(err) {
		// The merchant may have completed the deal before the response was lost.
		// Retrying the same act returns the original result.
		resp, err = e.exchange(ctx, n, peer, accept, deal)
	}
	if err != nil {
		if isDefinitive(err) {
			return refusal{fmt.Errorf("%s did not complete the deal: %w", peer.Listing.Name, err)}
		}
		return fmt.Errorf("could not confirm acceptance with %s: %w", peer.Listing.Name, err)
	}
	signed := resp.Deal
	if signed == nil || signed.RecordHash != deal.RecordHash {
		return fmt.Errorf("merchant returned a different deal record")
	}
	if err := agentbazaar.VerifySignatures(signed); err != nil {
		return fmt.Errorf("merchant deal verification failed: %w", err)
	}
	if err := agentbazaar.VerifySignature(signed, agentbazaar.PartyMerchant, peer.Listing.PublicKey); err != nil {
		return err
	}
	if err := agentbazaar.VerifySignature(signed, agentbazaar.PartyBuyer, agentbazaar.PublicKey(key)); err != nil {
		return err
	}

	n.Sessions[n.WinnerMerchantID] = session
	name := e.name(n, n.WinnerMerchantID)
	n.Steps = append(n.Steps, Step{
		Kind: StepAccept, MerchantID: n.WinnerMerchantID, MerchantName: name,
		Summary: "Buyer accepted offer from " + name, Act: &accept, Terms: n.WinnerTerms,
	})
	n.Deal = signed
	closing, err := e.closeSessions(n, n.WinnerMerchantID, e.now())
	if err != nil {
		return err
	}
	n.Steps = append(n.Steps, closing...)
	n.Steps = append(n.Steps, Step{
		Kind: StepDeal, MerchantID: n.WinnerMerchantID, MerchantName: name,
		Summary: "Deal record created",
		Detail:  "Deal record signed by the buyer and the merchant.",
		Payload: map[string]any{"deal": signed},
	})
	reindex(n)
	return nil
}

func isDefinitive(err error) bool {
	var apiErr *agentbazaar.APIError
	if errors.As(err, &apiErr) {
		return true
	}
	var httpErr *market.HTTPError
	if errors.As(err, &httpErr) {
		return httpErr.Status >= 400 && httpErr.Status < 500
	}
	return false
}
