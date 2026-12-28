// Package engine implements deterministic multi-merchant negotiation,
// mandate checks, human approval, and deal records.
package engine

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/zain08816/agent-bazaar/internal/advisor"
	"github.com/zain08816/agent-bazaar/internal/market"
	"github.com/zain08816/agent-bazaar/internal/merchants"
	"github.com/zain08816/agent-bazaar/internal/store"
	"github.com/zain08816/agent-bazaar/pkg/agentbazaar"
)

// StepKind classifies a timeline step for the demo UI.
type StepKind string

const (
	StepStart            StepKind = "start"
	StepOffer            StepKind = "offer"
	StepCounteroffer     StepKind = "counteroffer"
	StepAccept           StepKind = "accept"
	StepQuote            StepKind = "quote"
	StepWithdraw         StepKind = "withdraw"
	StepReject           StepKind = "reject"
	StepPolicyCheck      StepKind = "policy_check"
	StepApprovalRequired StepKind = "approval_required"
	StepApproved         StepKind = "approved"
	StepDeclined         StepKind = "declined"
	StepDeal             StepKind = "deal-record"
	StepError            StepKind = "error"
	StepSelectWinner     StepKind = "select_winner"
	StepDone             StepKind = "done"
)

// Step is one explainable unit of progress in a negotiation.
type Step struct {
	Index        int                       `json:"index"`
	Kind         StepKind                  `json:"kind"`
	MerchantID   string                    `json:"merchantId,omitempty"`
	MerchantName string                    `json:"merchantName,omitempty"`
	Summary      string                    `json:"summary"`
	Detail       string                    `json:"detail,omitempty"`
	Act          *agentbazaar.Act          `json:"act,omitempty"`
	Terms        *agentbazaar.GoodsTerms   `json:"terms,omitempty"`
	Checks       []agentbazaar.PolicyCheck `json:"checks,omitempty"`
	Error        *agentbazaar.APIError     `json:"error,omitempty"`
	Payload      map[string]any            `json:"payload,omitempty"`
}

// NegotiationStatus is the aggregate lifecycle for a shopping trip.
type NegotiationStatus string

const (
	StatusRunning          NegotiationStatus = "running"
	StatusApprovalRequired NegotiationStatus = "approval_required"
	StatusCompleted        NegotiationStatus = "completed"
	StatusRejected         NegotiationStatus = "rejected"
	StatusDeclined         NegotiationStatus = "declined"
)

// Negotiation is a multi-merchant shopping trip under one mandate.
type Negotiation struct {
	ID               string                                     `json:"id"`
	ContextID        string                                     `json:"contextId"`
	ScenarioID       ScenarioID                                 `json:"scenarioId,omitempty"`
	Status           NegotiationStatus                          `json:"status"`
	Mandate          agentbazaar.Mandate                        `json:"mandate"`
	BuyerAgentID     string                                     `json:"buyerAgentId"`
	IdempotencyKey   string                                     `json:"idempotencyKey,omitempty"`
	CreatedAt        time.Time                                  `json:"createdAt"`
	UpdatedAt        time.Time                                  `json:"updatedAt"`
	Steps            []Step                                     `json:"steps"`
	Cursor           int                                        `json:"cursor"` // next step index to reveal (for step-by-step)
	PendingSteps     []Step                                     `json:"-"`
	Sessions         map[string]*agentbazaar.NegotiationSession `json:"sessions,omitempty"`
	WinnerMerchantID string                                     `json:"winnerMerchantId,omitempty"`
	WinnerTerms      *agentbazaar.GoodsTerms                    `json:"winnerTerms,omitempty"`
	Deal             *agentbazaar.DealRecord                    `json:"deal,omitempty"`
	Error            *agentbazaar.APIError                      `json:"error,omitempty"`
	PlainEnglish     string                                     `json:"plainEnglish,omitempty"`
	Peers            map[string]*Peer                           `json:"-"`
	candidates       []string
	requestHash      string
}

// PublicView returns a copy safe for JSON responses (unrevealed steps redacted).
func (n *Negotiation) PublicView() Negotiation {
	out := *n
	if n.Cursor < len(n.Steps) {
		out.Steps = append([]Step(nil), n.Steps[:n.Cursor]...)
	} else {
		out.Steps = append([]Step(nil), n.Steps...)
	}

	revealedKinds := map[StepKind]bool{}
	for _, s := range out.Steps {
		revealedKinds[s.Kind] = true
	}
	if !revealedKinds[StepSelectWinner] && !revealedKinds[StepDeal] && !revealedKinds[StepDone] {
		out.WinnerMerchantID = ""
		out.WinnerTerms = nil
	}
	if !revealedKinds[StepDeal] && !revealedKinds[StepDone] {
		out.Deal = nil
	}
	if !revealedKinds[StepDone] && !revealedKinds[StepError] && !revealedKinds[StepDeclined] {
		out.PlainEnglish = ""
	}
	if n.Cursor < len(n.Steps) {
		out.Sessions = nil
		if !revealedKinds[StepError] {
			out.Error = nil
		}
	}
	return out
}

// CreateRequest starts a negotiation.
type CreateRequest struct {
	ScenarioID     ScenarioID           `json:"scenarioId,omitempty"`
	Mandate        *agentbazaar.Mandate `json:"mandate,omitempty"`
	BuyerAgentID   string               `json:"buyerAgentId,omitempty"`
	IdempotencyKey string               `json:"idempotencyKey,omitempty"`
	AutoRun        bool                 `json:"autoRun,omitempty"`
	MandateID      string               `json:"mandateId,omitempty"`
}

// Engine owns buyer negotiations and locally hosted merchants.
type Engine struct {
	mu           sync.RWMutex
	localMu      sync.RWMutex
	createMu     sync.Mutex
	negotiations map[string]*Negotiation
	idempotency  map[string]string // key -> negotiation id
	now          func() time.Time
	db           store.Store
	keys         *market.Keyring
	local        map[string]*market.Merchant
	mandates     map[string]SavedMandate
	Directory    *market.Directory
	DirectoryURL string
	Client       *market.Client
	Advisor      advisor.Advisor
	timeout      time.Duration
}

// New creates an Engine with default merchants.
func New() *Engine {
	e, err := Open(Options{})
	if err != nil {
		panic(err)
	}
	return e
}

// Create starts a negotiation and precomputes the full step plan.
func (e *Engine) Create(req CreateRequest) (*Negotiation, error) {
	e.createMu.Lock()
	defer e.createMu.Unlock()
	e.mu.Lock()
	defer e.mu.Unlock()

	now := e.now()
	requestHash, err := agentbazaar.HashCanonical(req)
	if err != nil {
		return nil, err
	}

	var mandate agentbazaar.Mandate
	buyerID := req.BuyerAgentID
	var scenarioID ScenarioID

	if req.MandateID != "" {
		saved, ok := e.mandates[req.MandateID]
		if !ok {
			return nil, &agentbazaar.APIError{Code: agentbazaar.ErrNotFound, Message: "Saved mandate not found"}
		}
		if req.ScenarioID != "" || req.Mandate != nil {
			return nil, badRequest("mandateId cannot be combined with scenarioId or mandate")
		}
		mandate = store.Clone(saved.Mandate)
		if buyerID == "" {
			buyerID = saved.BuyerAgentID
		}
	} else if req.ScenarioID != "" {
		sc, ok := ScenarioByID(req.ScenarioID, now)
		if !ok {
			return nil, &agentbazaar.APIError{Code: agentbazaar.ErrInvalidRequest, Message: "Unknown scenario: " + string(req.ScenarioID)}
		}
		mandate = sc.Mandate
		if buyerID == "" {
			buyerID = sc.BuyerAgentID
		}
		scenarioID = sc.ID
		if req.Mandate != nil {
			// Allow UI overrides on top of scenario defaults.
			mandate = mergeMandate(sc.Mandate, *req.Mandate)
		}
	} else if req.Mandate != nil {
		mandate = *req.Mandate
	} else {
		sc, _ := ScenarioByID(ScenarioWithinMandate, now)
		mandate = sc.Mandate
		scenarioID = sc.ID
		if buyerID == "" {
			buyerID = sc.BuyerAgentID
		}
	}
	if buyerID == "" {
		buyerID = "buyer-demo-001"
	}
	if mandate.SKU == "" && scenarioID != "" {
		mandate.SKU = merchants.DefaultSKU
	}

	if req.IdempotencyKey != "" {
		if existingID, ok := e.idempotency[idempotencyID(buyerID, req.IdempotencyKey)]; ok {
			existing := e.negotiations[existingID]
			if existing == nil {
				return nil, &agentbazaar.APIError{Code: agentbazaar.ErrNotFound, Message: "Idempotent negotiation missing"}
			}
			if existing.requestHash != requestHash {
				return nil, &agentbazaar.APIError{
					Code:    agentbazaar.ErrIdempotencyConflict,
					Message: "Idempotency key reused with a different request",
					Details: map[string]any{"negotiationId": existingID},
				}
			}
			cp := view(existing)
			return &cp, nil
		}
	}
	if err := normalizeMandate(&mandate); err != nil {
		return nil, err
	}

	id := "neg_" + randomID(8)
	ctx := "ctx_" + randomID(6)
	n := &Negotiation{
		ID:             id,
		ContextID:      ctx,
		ScenarioID:     scenarioID,
		Status:         StatusRunning,
		Mandate:        mandate,
		BuyerAgentID:   buyerID,
		IdempotencyKey: req.IdempotencyKey,
		CreatedAt:      now,
		UpdatedAt:      now,
		Sessions:       map[string]*agentbazaar.NegotiationSession{},
		Peers:          map[string]*Peer{},
		requestHash:    requestHash,
	}

	// The new negotiation is not visible until planning finishes.
	// Release the engine lock so other requests can read existing negotiations.
	e.mu.Unlock()
	planErr := e.plan(n)
	e.mu.Lock()
	if planErr != nil {
		return nil, planErr
	}

	if req.AutoRun {
		n.Cursor = len(n.Steps)
	} else if len(n.Steps) > 0 {
		// Reveal the start step immediately.
		n.Cursor = 1
	}
	e.syncStatus(n)
	if err := e.save(n); err != nil {
		return nil, err
	}
	if req.IdempotencyKey != "" {
		e.idempotency[idempotencyID(buyerID, req.IdempotencyKey)] = id
	}
	e.negotiations[id] = n

	cp := view(n)
	return &cp, nil
}

func mergeMandate(base, over agentbazaar.Mandate) agentbazaar.Mandate {
	out := base
	if over.SKU != "" {
		out.SKU = over.SKU
	}
	if over.MaxUnitPriceCents > 0 {
		out.MaxUnitPriceCents = over.MaxUnitPriceCents
	}
	if over.AutoApproveMaxCents > 0 {
		out.AutoApproveMaxCents = over.AutoApproveMaxCents
	}
	if over.Currency != "" {
		out.Currency = over.Currency
	}
	if over.Quantity > 0 {
		out.Quantity = over.Quantity
	}
	if over.MinWarrantyMonths > 0 {
		out.MinWarrantyMonths = over.MinWarrantyMonths
	}
	if over.MaxShippingDays != nil {
		out.MaxShippingDays = over.MaxShippingDays
	}
	if over.ExpiresAt != nil {
		out.ExpiresAt = over.ExpiresAt
	}
	if over.AllowedAgentID != "" {
		out.AllowedAgentID = over.AllowedAgentID
	}
	if over.Category != "" {
		out.Category = over.Category
	}
	if over.MaxTotalCents > 0 {
		out.MaxTotalCents = over.MaxTotalCents
	}
	if over.MinReturnsDays > 0 {
		out.MinReturnsDays = over.MinReturnsDays
	}
	if over.OpeningPriceCents > 0 {
		out.OpeningPriceCents = over.OpeningPriceCents
	}
	if over.RequireApproval {
		out.RequireApproval = true
	}
	if over.AllowedMerchants != nil {
		out.AllowedMerchants = over.AllowedMerchants
	}
	if over.Preferences != nil {
		out.Preferences = over.Preferences
	}
	return out
}

// Get returns a negotiation by ID.
func (e *Engine) Get(id string) (*Negotiation, error) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	n, ok := e.negotiations[id]
	if !ok {
		return nil, &agentbazaar.APIError{Code: agentbazaar.ErrNotFound, Message: "Negotiation not found"}
	}
	cp := view(n)
	return &cp, nil
}

// Step advances one step (or finishes if already at end while waiting).
func (e *Engine) Step(id string) (*Negotiation, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	n, ok := e.negotiations[id]
	if !ok {
		return nil, &agentbazaar.APIError{Code: agentbazaar.ErrNotFound, Message: "Negotiation not found"}
	}
	e.syncStatus(n)
	// Pause on human consent; further progress requires Approve/Decline.
	if n.Status == StatusApprovalRequired || n.Cursor >= len(n.Steps) {
		cp := n.PublicView()
		return &cp, nil
	}
	n.Cursor++
	n.UpdatedAt = e.now()
	e.syncStatus(n)
	if err := e.save(n); err != nil {
		return nil, err
	}
	cp := view(n)
	return &cp, nil
}

// RunToPause advances until approval_required, terminal, or end.
func (e *Engine) RunToPause(id string) (*Negotiation, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	n, ok := e.negotiations[id]
	if !ok {
		return nil, &agentbazaar.APIError{Code: agentbazaar.ErrNotFound, Message: "Negotiation not found"}
	}
	for n.Cursor < len(n.Steps) {
		n.Cursor++
		e.syncStatus(n)
		if n.Status != StatusRunning {
			break
		}
	}
	n.UpdatedAt = e.now()
	if err := e.save(n); err != nil {
		return nil, err
	}
	cp := view(n)
	return &cp, nil
}

// Approve continues from approval_required and creates the deal record.
func (e *Engine) Approve(id string) (*Negotiation, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	n, ok := e.negotiations[id]
	if !ok {
		return nil, &agentbazaar.APIError{Code: agentbazaar.ErrNotFound, Message: "Negotiation not found"}
	}
	if n.Status != StatusApprovalRequired {
		return nil, &agentbazaar.APIError{Code: agentbazaar.ErrInvalidRequest, Message: "Negotiation is not awaiting approval"}
	}
	now := e.now()
	if err := e.checkFinal(n, now); err != nil {
		return nil, err
	}
	previousSteps := append([]Step(nil), n.Steps...)
	previousWinner := n.WinnerMerchantID
	previousTerms := n.WinnerTerms
	n.Steps = append(n.Steps, Step{
		Index:   len(n.Steps),
		Kind:    StepApproved,
		Summary: "Human approved the deal",
		Detail:  "Approval recorded. Creating the deal record.",
	})
	n.Cursor = len(n.Steps)
	if err := e.finalize(n, now); err != nil {
		n.Steps = previousSteps
		n.Cursor = len(previousSteps)
		n.WinnerMerchantID = previousWinner
		n.WinnerTerms = previousTerms
		var apiErr *agentbazaar.APIError
		if errors.As(err, &apiErr) {
			return nil, apiErr
		}
		return nil, &agentbazaar.APIError{Code: "MERCHANT_UNAVAILABLE", Message: err.Error()}
	}
	n.Status = StatusCompleted
	n.UpdatedAt = now
	n.PlainEnglish = fmt.Sprintf(
		"You approved %s from %s. Deal record %s created.",
		agentbazaar.FormatMoney(n.WinnerTerms.UnitPriceCents),
		e.name(n, n.WinnerMerchantID),
		shortHash(n.Deal.RecordHash),
	)
	n.Steps = append(n.Steps, Step{
		Index:   len(n.Steps),
		Kind:    StepDone,
		Summary: "Done",
		Detail:  n.PlainEnglish,
	})
	n.Cursor = len(n.Steps)
	if err := e.save(n); err != nil {
		return nil, err
	}
	cp := view(n)
	return &cp, nil
}

// Decline rejects a negotiation awaiting approval.
func (e *Engine) Decline(id string) (*Negotiation, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	n, ok := e.negotiations[id]
	if !ok {
		return nil, &agentbazaar.APIError{Code: agentbazaar.ErrNotFound, Message: "Negotiation not found"}
	}
	if n.Status != StatusApprovalRequired {
		return nil, &agentbazaar.APIError{Code: agentbazaar.ErrInvalidRequest, Message: "Negotiation is not awaiting approval"}
	}
	closing, err := e.closeSessions(n, "", e.now())
	if err != nil {
		return nil, err
	}
	n.Steps = append(n.Steps, closing...)
	n.Status = StatusDeclined
	n.Error = &agentbazaar.APIError{Code: agentbazaar.ErrDeclined, Message: "Buyer declined the deal"}
	n.PlainEnglish = "You declined the deal. No deal record was created."
	n.Steps = append(n.Steps, Step{
		Index:   len(n.Steps),
		Kind:    StepDeclined,
		Summary: "Human declined",
		Detail:  n.PlainEnglish,
		Error:   n.Error,
	}, Step{
		Index:   len(n.Steps) + 1,
		Kind:    StepDone,
		Summary: "Done",
		Detail:  n.PlainEnglish,
	})
	reindex(n)
	n.Cursor = len(n.Steps)
	n.UpdatedAt = e.now()
	if err := e.save(n); err != nil {
		return nil, err
	}
	cp := view(n)
	return &cp, nil
}

// syncStatus derives Status from the revealed prefix of Steps (up to Cursor).
// Planned-but-unrevealed terminal outcomes must not leak into the public status.
func (e *Engine) syncStatus(n *Negotiation) {
	if n.Cursor <= 0 || len(n.Steps) == 0 {
		if n.Status == "" {
			n.Status = StatusRunning
		}
		return
	}
	// Preserve terminal human decline once recorded.
	if n.Status == StatusDeclined {
		return
	}

	revealed := n.Steps[:n.Cursor]
	last := revealed[len(revealed)-1]

	switch last.Kind {
	case StepApprovalRequired:
		n.Status = StatusApprovalRequired
		return
	case StepError:
		n.Status = StatusRejected
		if last.Error != nil {
			n.Error = last.Error
		}
		return
	case StepDeclined:
		n.Status = StatusDeclined
		return
	case StepDone:
		if n.Deal != nil {
			n.Status = StatusCompleted
		} else if n.Error != nil {
			n.Status = StatusRejected
		} else {
			n.Status = StatusDeclined
		}
		return
	}

	// Mid-flight: still running even if the deal record has already been planned.
	n.Status = StatusRunning
}

func (e *Engine) plan(n *Negotiation) error {
	now := e.now()
	steps := []Step{{
		Index:   0,
		Kind:    StepStart,
		Summary: "Mandate loaded",
		Detail: fmt.Sprintf(
			"Buyer %s may buy %s up to %s (auto-approve ≤ %s).",
			n.BuyerAgentID,
			n.Mandate.SKU,
			agentbazaar.FormatMoney(n.Mandate.MaxUnitPriceCents),
			agentbazaar.FormatMoney(n.Mandate.AutoApproveMaxCents),
		),
		Payload: map[string]any{"mandate": n.Mandate, "buyerAgentId": n.BuyerAgentID},
	}}

	// Early agent check
	if n.Mandate.AllowedAgentID != "" && n.BuyerAgentID != n.Mandate.AllowedAgentID {
		err := &agentbazaar.APIError{
			Code:    agentbazaar.ErrAgentUnregistered,
			Message: "Buyer agent is not registered for this mandate",
			Details: map[string]any{"allowedAgentId": n.Mandate.AllowedAgentID, "buyerAgentId": n.BuyerAgentID},
		}
		n.Error = err
		n.PlainEnglish = "Blocked: the buyer agent ID is not on the mandate allow-list."
		steps = append(steps, Step{
			Index:   1,
			Kind:    StepError,
			Summary: "Agent blocked",
			Detail:  n.PlainEnglish,
			Error:   err,
			Checks: []agentbazaar.PolicyCheck{{
				Rule:   "allowedAgentId",
				Passed: false,
				Detail: fmt.Sprintf("allowed %s, got %s", n.Mandate.AllowedAgentID, n.BuyerAgentID),
			}},
		}, Step{Index: 2, Kind: StepDone, Summary: "Done", Detail: n.PlainEnglish})
		n.Steps = steps
		return nil
	}

	// Early expiry check
	if n.Mandate.ExpiresAt != nil && now.After(*n.Mandate.ExpiresAt) {
		err := &agentbazaar.APIError{Code: agentbazaar.ErrMandateExpired, Message: "Mandate has expired"}
		n.Error = err
		n.PlainEnglish = "Rejected: the mandate expired before negotiation started."
		steps = append(steps, Step{
			Index:   1,
			Kind:    StepError,
			Summary: "Mandate expired",
			Detail:  n.PlainEnglish,
			Error:   err,
			Checks: []agentbazaar.PolicyCheck{{
				Rule:   "expiresAt",
				Passed: false,
				Detail: fmt.Sprintf("expires %s, now %s", n.Mandate.ExpiresAt.UTC().Format(time.RFC3339), now.Format(time.RFC3339)),
			}},
		}, Step{Index: 2, Kind: StepDone, Summary: "Done", Detail: n.PlainEnglish})
		n.Steps = steps
		return nil
	}

	listings, discoveryErr := e.listings(context.Background(), n.Mandate.SKU)
	if discoveryErr != nil {
		steps = append(steps, Step{
			Kind: StepPolicyCheck, Summary: "Directory unavailable", Detail: discoveryErr.Error(),
		})
	}
	n.Steps = steps
	candidates := e.collect(n, listings)
	steps = n.Steps

	// Select winner among mandate-compliant deals.
	var compliant []candidate
	for _, c := range candidates {
		if n.Mandate.Allows(c.terms, now, n.BuyerAgentID) {
			compliant = append(compliant, c)
		}
	}

	if len(compliant) == 0 {
		// Explain with policy checks against best non-compliant or list prices.
		var probe agentbazaar.GoodsTerms
		if len(candidates) > 0 {
			sort.Slice(candidates, func(i, j int) bool {
				return candidates[i].terms.UnitPriceCents < candidates[j].terms.UnitPriceCents
			})
			probe = candidates[0].terms
		} else {
			found := false
			for _, listing := range listings {
				if session := n.Sessions[listing.AgentID]; session != nil {
					for _, act := range session.Transcript {
						if act.Sender == agentbazaar.PartyMerchant && act.Terms != nil {
							if !found || act.Terms.UnitPriceCents < probe.UnitPriceCents {
								probe = *act.Terms
								found = true
							}
						}
					}
				}
			}
			if !found {
				probe = agentbazaar.GoodsTerms{
					DealType: "goods", SKU: n.Mandate.SKU, Quantity: n.Mandate.Quantity,
					Currency: n.Mandate.Currency,
				}
			}
		}
		ok, checks := agentbazaar.EvaluateMandate(n.Mandate, probe, now, n.BuyerAgentID)
		_ = ok
		err := &agentbazaar.APIError{
			Code:    agentbazaar.ErrMandateExceeded,
			Message: "No merchant deal satisfies the mandate",
			Details: map[string]any{"checks": checks},
		}
		n.Error = err
		n.PlainEnglish = "No merchant offered terms that satisfy the buyer mandate."
		steps = append(steps, Step{
			Index:   len(steps),
			Kind:    StepPolicyCheck,
			Summary: "Policy check — no compliant deals",
			Detail:  n.PlainEnglish,
			Checks:  checks,
			Terms:   &probe,
			Error:   err,
		}, Step{
			Index:   len(steps) + 1,
			Kind:    StepError,
			Summary: "Hard cap / mandate exceeded",
			Detail:  n.PlainEnglish,
			Error:   err,
			Checks:  checks,
		}, Step{Index: len(steps) + 2, Kind: StepDone, Summary: "Done", Detail: n.PlainEnglish})
		closing, closeErr := e.closeSessions(n, "", now)
		if closeErr != nil {
			return closeErr
		}
		tail := append([]Step(nil), steps[len(steps)-2:]...)
		steps = append(append(steps[:len(steps)-2], closing...), tail...)
		// Fix indices
		for i := range steps {
			steps[i].Index = i
		}
		n.Steps = steps
		return nil
	}

	sort.Slice(compliant, func(i, j int) bool {
		a, b := compliant[i].terms, compliant[j].terms
		if ca, cb := n.Mandate.EffectiveCost(a), n.Mandate.EffectiveCost(b); ca != cb {
			return ca < cb
		}
		if a.UnitPriceCents != b.UnitPriceCents {
			return a.UnitPriceCents < b.UnitPriceCents
		}
		aw, bw := deref(a.WarrantyMonths), deref(b.WarrantyMonths)
		if aw != bw {
			return aw > bw
		}
		return deref(a.ShippingDays) < deref(b.ShippingDays)
	})
	winner := compliant[0]
	for _, c := range compliant {
		n.candidates = append(n.candidates, c.persona.AgentID)
	}
	n.WinnerMerchantID = winner.persona.AgentID
	termsCopy := winner.terms
	n.WinnerTerms = &termsCopy

	runnerUpNote := fmt.Sprintf(
		"%d eligible offer(s); selected %s",
		len(compliant),
		winner.persona.Name,
	)
	if len(compliant) > 1 {
		second := compliant[1]
		saved := second.terms.UnitPriceCents - winner.terms.UnitPriceCents
		if saved < 0 {
			runnerUpNote = fmt.Sprintf(
				"Selected over %s at %s based on the buyer's term preferences · %d eligible offers",
				second.persona.Name,
				agentbazaar.FormatMoney(second.terms.UnitPriceCents),
				len(compliant),
			)
		} else {
			runnerUpNote = fmt.Sprintf(
				"Selected over %s at %s — saves %s · %d eligible offers",
				second.persona.Name,
				agentbazaar.FormatMoney(second.terms.UnitPriceCents),
				agentbazaar.FormatMoney(saved),
				len(compliant),
			)
		}
	}

	steps = append(steps, Step{
		Index:        len(steps),
		Kind:         StepSelectWinner,
		MerchantID:   winner.persona.AgentID,
		MerchantName: winner.persona.Name,
		Summary: fmt.Sprintf(
			"Winner selected: %s · %s",
			winner.persona.Name,
			agentbazaar.FormatMoney(winner.terms.UnitPriceCents),
		),
		Detail: fmt.Sprintf(
			"%s · warranty %d mo · ship %d d",
			runnerUpNote,
			deref(winner.terms.WarrantyMonths),
			deref(winner.terms.ShippingDays),
		),
		Terms: &termsCopy,
		Payload: map[string]any{
			"shortlistCount": len(compliant),
			"winnerOnly":     true,
		},
	})

	ok, checks := agentbazaar.EvaluateMandate(n.Mandate, winner.terms, now, n.BuyerAgentID)
	steps = append(steps, Step{
		Index:        len(steps),
		Kind:         StepPolicyCheck,
		MerchantID:   winner.persona.AgentID,
		MerchantName: winner.persona.Name,
		Summary:      "Policy & consent check",
		Detail:       policyDetail(ok, n.Mandate, winner.terms),
		Checks:       checks,
		Terms:        &termsCopy,
	})

	if !ok {
		err := &agentbazaar.APIError{Code: agentbazaar.ErrMandateExceeded, Message: "Winner violates mandate", Details: map[string]any{"checks": checks}}
		n.Error = err
		n.PlainEnglish = "Rejected after policy check."
		steps = append(steps, Step{Index: len(steps), Kind: StepError, Summary: "Mandate exceeded", Error: err, Checks: checks},
			Step{Index: len(steps) + 1, Kind: StepDone, Summary: "Done", Detail: n.PlainEnglish})
		for i := range steps {
			steps[i].Index = i
		}
		n.Steps = steps
		return nil
	}

	if n.Mandate.NeedsHumanApproval(winner.terms) {
		steps = append(steps, Step{
			Index:        len(steps),
			Kind:         StepApprovalRequired,
			MerchantID:   winner.persona.AgentID,
			MerchantName: winner.persona.Name,
			Summary:      "Human approval required",
			Detail: fmt.Sprintf(
				"%s from %s: %s > %s auto-approve, ≤ %s hard cap · warranty %d mo · ship %d d",
				agentbazaar.FormatMoney(winner.terms.UnitPriceCents),
				winner.persona.Name,
				agentbazaar.FormatMoney(winner.terms.UnitPriceCents),
				agentbazaar.FormatMoney(n.Mandate.AutoApproveMaxCents),
				agentbazaar.FormatMoney(n.Mandate.MaxUnitPriceCents),
				deref(winner.terms.WarrantyMonths),
				deref(winner.terms.ShippingDays),
			),
			Checks: checks,
			Terms:  &termsCopy,
		})
		for i := range steps {
			steps[i].Index = i
		}
		n.Steps = steps
		n.PlainEnglish = "Approval is required because the price exceeds the automatic approval threshold."
		return nil
	}

	// Append the deal record for an automatically approved negotiation.
	n.Steps = steps
	if err := e.finalize(n, e.now()); err != nil {
		n.Error = &agentbazaar.APIError{Code: "MERCHANT_UNAVAILABLE", Message: err.Error()}
		n.PlainEnglish = "The selected merchant could not complete the deal."
		closing, closeErr := e.closeSessions(n, "", e.now())
		if closeErr != nil {
			return closeErr
		}
		n.Steps = append(n.Steps, closing...)
		n.Steps = append(n.Steps,
			Step{Kind: StepError, Summary: "Deal not completed", Detail: err.Error(), Error: n.Error},
			Step{Kind: StepDone, Summary: "Done", Detail: n.PlainEnglish})
		reindex(n)
		return nil
	}
	n.PlainEnglish = fmt.Sprintf(
		"Agreed on %s with %s. Deal record %s created.",
		agentbazaar.FormatMoney(n.WinnerTerms.UnitPriceCents),
		winner.persona.Name,
		shortHash(n.Deal.RecordHash),
	)
	n.Steps = append(n.Steps, Step{
		Index:   len(n.Steps),
		Kind:    StepDone,
		Summary: "Done",
		Detail:  n.PlainEnglish,
	})
	for i := range n.Steps {
		n.Steps[i].Index = i
	}
	return nil
}

func reindex(n *Negotiation) {
	for i := range n.Steps {
		n.Steps[i].Index = i
	}
}

func policyDetail(ok bool, m agentbazaar.Mandate, terms agentbazaar.GoodsTerms) string {
	if ok {
		if m.NeedsHumanApproval(terms) {
			return fmt.Sprintf(
				"%s > %s auto-approve cap, ≤ %s hard cap — human approval required to complete the deal",
				agentbazaar.FormatMoney(terms.UnitPriceCents),
				agentbazaar.FormatMoney(m.AutoApproveMaxCents),
				agentbazaar.FormatMoney(m.MaxUnitPriceCents),
			)
		}
		return fmt.Sprintf(
			"All hard rules pass · %s ≤ auto-approve %s — eligible for automatic acceptance",
			agentbazaar.FormatMoney(terms.UnitPriceCents),
			agentbazaar.FormatMoney(m.AutoApproveMaxCents),
		)
	}
	return "One or more hard mandate rules failed."
}

func deref(p *int) int {
	if p == nil {
		return 0
	}
	return *p
}

func shortHash(h string) string {
	if len(h) <= 12 {
		return h
	}
	return h[:12] + "…"
}

func randomID(nBytes int) string {
	b := make([]byte, nBytes)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

// Demo runs a full end-to-end negotiation for the CLI.
func (e *Engine) Demo(scenarioID ScenarioID, autoApprove bool) (*Negotiation, error) {
	n, err := e.Create(CreateRequest{
		ScenarioID: scenarioID,
		AutoRun:    true,
	})
	if err != nil {
		return nil, err
	}
	if n.Status == StatusApprovalRequired && autoApprove {
		return e.Approve(n.ID)
	}
	return e.Get(n.ID)
}
