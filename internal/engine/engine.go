// Package engine implements deterministic multi-merchant negotiation,
// mandate/policy checks, human approval, scoped payment minting, and receipts.
package engine

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/zain08816/agent-bazaar/internal/merchants"
	"github.com/zain08816/agent-bazaar/pkg/agentpay"
)

// StepKind classifies a timeline step for the demo UI.
type StepKind string

const (
	StepStart            StepKind = "start"
	StepOffer            StepKind = "offer"
	StepCounteroffer     StepKind = "counteroffer"
	StepAccept           StepKind = "accept"
	StepReject           StepKind = "reject"
	StepPolicyCheck      StepKind = "policy_check"
	StepApprovalRequired StepKind = "approval_required"
	StepApproved         StepKind = "approved"
	StepDeclined         StepKind = "declined"
	StepPaymentMinted    StepKind = "payment_minted"
	StepReceipt          StepKind = "receipt"
	StepError            StepKind = "error"
	StepSelectWinner     StepKind = "select_winner"
	StepDone             StepKind = "done"
)

// Step is one explainable unit of progress in a negotiation.
type Step struct {
	Index        int                   `json:"index"`
	Kind         StepKind              `json:"kind"`
	MerchantID   string                `json:"merchantId,omitempty"`
	MerchantName string                `json:"merchantName,omitempty"`
	Summary      string                `json:"summary"`
	Detail       string                `json:"detail,omitempty"`
	Act          *agentpay.Act         `json:"act,omitempty"`
	Terms        *agentpay.GoodsTerms  `json:"terms,omitempty"`
	Checks       []agentpay.PolicyCheck `json:"checks,omitempty"`
	Error        *agentpay.APIError    `json:"error,omitempty"`
	Payload      map[string]any        `json:"payload,omitempty"`
}

// NegotiationStatus is the aggregate lifecycle for a shopping trip.
type NegotiationStatus string

const (
	StatusRunning           NegotiationStatus = "running"
	StatusApprovalRequired  NegotiationStatus = "approval_required"
	StatusCompleted         NegotiationStatus = "completed"
	StatusRejected          NegotiationStatus = "rejected"
	StatusDeclined          NegotiationStatus = "declined"
)

// Negotiation is a multi-merchant shopping trip under one mandate.
type Negotiation struct {
	ID               string                     `json:"id"`
	ContextID        string                     `json:"contextId"`
	ScenarioID       ScenarioID                 `json:"scenarioId,omitempty"`
	Status           NegotiationStatus          `json:"status"`
	Mandate          agentpay.Mandate           `json:"mandate"`
	BuyerAgentID     string                     `json:"buyerAgentId"`
	IdempotencyKey   string                     `json:"idempotencyKey,omitempty"`
	CreatedAt        time.Time                  `json:"createdAt"`
	UpdatedAt        time.Time                  `json:"updatedAt"`
	Steps            []Step                     `json:"steps"`
	Cursor           int                        `json:"cursor"` // next step index to reveal (for step-by-step)
	PendingSteps     []Step                     `json:"-"`
	Sessions         map[string]*agentpay.NegotiationSession `json:"sessions,omitempty"`
	WinnerMerchantID string                     `json:"winnerMerchantId,omitempty"`
	WinnerTerms      *agentpay.GoodsTerms       `json:"winnerTerms,omitempty"`
	Payment          *agentpay.PaymentAuthorization `json:"payment,omitempty"`
	Ledger           *agentpay.LedgerEntry      `json:"ledger,omitempty"`
	Receipt          *agentpay.Receipt          `json:"receipt,omitempty"`
	Webhook          map[string]any             `json:"webhook,omitempty"`
	Error            *agentpay.APIError         `json:"error,omitempty"`
	PlainEnglish     string                     `json:"plainEnglish,omitempty"`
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
	if !revealedKinds[StepSelectWinner] && !revealedKinds[StepPaymentMinted] && !revealedKinds[StepReceipt] && !revealedKinds[StepDone] {
		out.WinnerMerchantID = ""
		out.WinnerTerms = nil
	}
	if !revealedKinds[StepPaymentMinted] && !revealedKinds[StepReceipt] && !revealedKinds[StepDone] {
		out.Payment = nil
		out.Ledger = nil
	}
	if !revealedKinds[StepReceipt] && !revealedKinds[StepDone] {
		out.Receipt = nil
		out.Webhook = nil
	}
	if !revealedKinds[StepDone] && !revealedKinds[StepError] && !revealedKinds[StepDeclined] {
		out.PlainEnglish = ""
	}
	return out
}

// CreateRequest starts a negotiation.
type CreateRequest struct {
	ScenarioID     ScenarioID       `json:"scenarioId,omitempty"`
	Mandate        *agentpay.Mandate `json:"mandate,omitempty"`
	BuyerAgentID   string           `json:"buyerAgentId,omitempty"`
	IdempotencyKey string           `json:"idempotencyKey,omitempty"`
	AutoRun        bool             `json:"autoRun,omitempty"`
}

// Engine owns in-memory negotiations.
type Engine struct {
	mu            sync.RWMutex
	negotiations  map[string]*Negotiation
	idempotency   map[string]string // key -> negotiation id
	now           func() time.Time
	personas      []merchants.Persona
}

// New creates an Engine with default merchants.
func New() *Engine {
	return &Engine{
		negotiations: make(map[string]*Negotiation),
		idempotency:  make(map[string]string),
		now:          func() time.Time { return time.Now().UTC() },
		personas:     merchants.Default(),
	}
}

// Create starts a negotiation and precomputes the full step plan.
func (e *Engine) Create(req CreateRequest) (*Negotiation, error) {
	e.mu.Lock()
	defer e.mu.Unlock()

	now := e.now()

	if req.IdempotencyKey != "" {
		if existingID, ok := e.idempotency[req.IdempotencyKey]; ok {
			existing := e.negotiations[existingID]
			if existing == nil {
				return nil, &agentpay.APIError{Code: agentpay.ErrNotFound, Message: "Idempotent negotiation missing"}
			}
			// Conflict if mandate materially differs.
			if req.Mandate != nil && existing.Mandate.MaxUnitPriceCents != req.Mandate.MaxUnitPriceCents {
				return nil, &agentpay.APIError{
					Code:    agentpay.ErrIdempotencyConflict,
					Message: "Idempotency key reused with a different mandate",
					Details: map[string]any{"negotiationId": existingID},
				}
			}
			cp := existing.PublicView()
			return &cp, nil
		}
	}

	var mandate agentpay.Mandate
	buyerID := req.BuyerAgentID
	var scenarioID ScenarioID

	if req.ScenarioID != "" {
		sc, ok := ScenarioByID(req.ScenarioID, now)
		if !ok {
			return nil, &agentpay.APIError{Code: agentpay.ErrInvalidRequest, Message: "Unknown scenario: " + string(req.ScenarioID)}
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
	if mandate.Currency == "" {
		mandate.Currency = "USD"
	}
	if mandate.Quantity <= 0 {
		mandate.Quantity = 1
	}
	if mandate.SKU == "" {
		mandate.SKU = merchants.DefaultSKU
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
		Steps:          nil,
		Cursor:         0,
		Sessions:       map[string]*agentpay.NegotiationSession{},
	}

	if err := e.plan(n); err != nil {
		return nil, err
	}

	if req.IdempotencyKey != "" {
		e.idempotency[req.IdempotencyKey] = id
	}
	e.negotiations[id] = n

	if req.AutoRun {
		n.Cursor = len(n.Steps)
	} else if len(n.Steps) > 0 {
		// Reveal the start step immediately.
		n.Cursor = 1
	}
	e.syncStatus(n)

	cp := n.PublicView()
	return &cp, nil
}

func mergeMandate(base, over agentpay.Mandate) agentpay.Mandate {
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
	return out
}

// Get returns a negotiation by ID.
func (e *Engine) Get(id string) (*Negotiation, error) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	n, ok := e.negotiations[id]
	if !ok {
		return nil, &agentpay.APIError{Code: agentpay.ErrNotFound, Message: "Negotiation not found"}
	}
	cp := n.PublicView()
	return &cp, nil
}

// Step advances one step (or finishes if already at end while waiting).
func (e *Engine) Step(id string) (*Negotiation, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	n, ok := e.negotiations[id]
	if !ok {
		return nil, &agentpay.APIError{Code: agentpay.ErrNotFound, Message: "Negotiation not found"}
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
	cp := n.PublicView()
	return &cp, nil
}

// RunToPause advances until approval_required, terminal, or end.
func (e *Engine) RunToPause(id string) (*Negotiation, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	n, ok := e.negotiations[id]
	if !ok {
		return nil, &agentpay.APIError{Code: agentpay.ErrNotFound, Message: "Negotiation not found"}
	}
	for n.Cursor < len(n.Steps) {
		n.Cursor++
		e.syncStatus(n)
		if n.Status != StatusRunning {
			break
		}
	}
	n.UpdatedAt = e.now()
	cp := n.PublicView()
	return &cp, nil
}

// Approve continues from approval_required, minting payment + receipt.
func (e *Engine) Approve(id string) (*Negotiation, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	n, ok := e.negotiations[id]
	if !ok {
		return nil, &agentpay.APIError{Code: agentpay.ErrNotFound, Message: "Negotiation not found"}
	}
	if n.Status != StatusApprovalRequired {
		return nil, &agentpay.APIError{Code: agentpay.ErrInvalidRequest, Message: "Negotiation is not awaiting approval"}
	}
	now := e.now()
	n.Steps = append(n.Steps, Step{
		Index:   len(n.Steps),
		Kind:    StepApproved,
		Summary: "Human approved the deal",
		Detail:  "Consent recorded. Minting a scoped payment token bound to the deal hash.",
	})
	n.Cursor = len(n.Steps)
	if err := e.appendPaymentSteps(n, now); err != nil {
		return nil, err
	}
	n.Status = StatusCompleted
	n.UpdatedAt = now
	n.PlainEnglish = fmt.Sprintf(
		"You approved %s from %s. Agent Pay minted %s and sealed receipt %s.",
		agentpay.FormatMoney(n.WinnerTerms.UnitPriceCents),
		merchantName(e.personas, n.WinnerMerchantID),
		n.Payment.Token,
		shortHash(n.Receipt.ReceiptHash),
	)
	n.Steps = append(n.Steps, Step{
		Index:   len(n.Steps),
		Kind:    StepDone,
		Summary: "Done",
		Detail:  n.PlainEnglish,
	})
	n.Cursor = len(n.Steps)
	cp := n.PublicView()
	return &cp, nil
}

// Decline rejects a negotiation awaiting approval.
func (e *Engine) Decline(id string) (*Negotiation, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	n, ok := e.negotiations[id]
	if !ok {
		return nil, &agentpay.APIError{Code: agentpay.ErrNotFound, Message: "Negotiation not found"}
	}
	if n.Status != StatusApprovalRequired {
		return nil, &agentpay.APIError{Code: agentpay.ErrInvalidRequest, Message: "Negotiation is not awaiting approval"}
	}
	n.Status = StatusDeclined
	n.Error = &agentpay.APIError{Code: agentpay.ErrDeclined, Message: "Human declined the payment"}
	n.PlainEnglish = "You declined the deal. No payment token was minted."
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
	n.Cursor = len(n.Steps)
	n.UpdatedAt = e.now()
	cp := n.PublicView()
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
		if n.Receipt != nil {
			n.Status = StatusCompleted
		} else if n.Error != nil {
			n.Status = StatusRejected
		} else {
			n.Status = StatusDeclined
		}
		return
	}

	// Mid-flight: still running even if payment/receipt are already planned ahead.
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
			agentpay.FormatMoney(n.Mandate.MaxUnitPriceCents),
			agentpay.FormatMoney(n.Mandate.AutoApproveMaxCents),
		),
		Payload: map[string]any{"mandate": n.Mandate, "buyerAgentId": n.BuyerAgentID},
	}}

	// Early agent check
	if n.Mandate.AllowedAgentID != "" && n.BuyerAgentID != n.Mandate.AllowedAgentID {
		err := &agentpay.APIError{
			Code:    agentpay.ErrAgentUnregistered,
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
			Checks: []agentpay.PolicyCheck{{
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
		err := &agentpay.APIError{Code: agentpay.ErrMandateExpired, Message: "Mandate has expired"}
		n.Error = err
		n.PlainEnglish = "Rejected: the mandate expired before negotiation started."
		steps = append(steps, Step{
			Index:   1,
			Kind:    StepError,
			Summary: "Mandate expired",
			Detail:  n.PlainEnglish,
			Error:   err,
			Checks: []agentpay.PolicyCheck{{
				Rule:   "expiresAt",
				Passed: false,
				Detail: fmt.Sprintf("expires %s, now %s", n.Mandate.ExpiresAt.UTC().Format(time.RFC3339), now.Format(time.RFC3339)),
			}},
		}, Step{Index: 2, Kind: StepDone, Summary: "Done", Detail: n.PlainEnglish})
		n.Steps = steps
		return nil
	}

	type candidate struct {
		persona merchants.Persona
		session *agentpay.NegotiationSession
		terms   agentpay.GoodsTerms
		ok      bool
	}
	var candidates []candidate

	openingPrice := n.Mandate.AutoApproveMaxCents
	if openingPrice <= 0 || openingPrice > n.Mandate.MaxUnitPriceCents {
		openingPrice = n.Mandate.MaxUnitPriceCents - 200
		if openingPrice < 0 {
			openingPrice = n.Mandate.MaxUnitPriceCents
		}
	}
	// Aim a bit under soft cap when possible so merchants have room to counter.
	if openingPrice > 7200 {
		openingPrice = 7200
	}

	for _, persona := range e.personas {
		// Skip merchants whose floor already exceeds the hard mandate max.
		if persona.Policy.FloorUnitPriceCents > n.Mandate.MaxUnitPriceCents {
			steps = append(steps, Step{
				Index:        len(steps),
				Kind:         StepReject,
				MerchantID:   persona.AgentID,
				MerchantName: persona.Name,
				Summary:      persona.Name + " skipped — floor above hard max",
				Detail: fmt.Sprintf(
					"Merchant floor %s exceeds mandate max %s.",
					agentpay.FormatMoney(persona.Policy.FloorUnitPriceCents),
					agentpay.FormatMoney(n.Mandate.MaxUnitPriceCents),
				),
				Error: &agentpay.APIError{
					Code:    agentpay.ErrMandateExceeded,
					Message: "Merchant floor exceeds mandate max",
					Details: map[string]any{
						"floorUnitPriceCents": persona.Policy.FloorUnitPriceCents,
						"maxUnitPriceCents":   n.Mandate.MaxUnitPriceCents,
					},
				},
			})
			continue
		}

		sessionID := "sess_" + persona.AgentID + "_" + randomID(4)
		session := agentpay.NewSession(sessionID, n.BuyerAgentID, persona.AgentID, agentpay.PartyBuyer, 12)
		n.Sessions[persona.AgentID] = session

		w := n.Mandate.MinWarrantyMonths
		if w < persona.Policy.DefaultWarrantyMonths {
			w = persona.Policy.DefaultWarrantyMonths
		}
		ship := persona.Policy.DefaultShippingDays
		if n.Mandate.MaxShippingDays != nil && ship > *n.Mandate.MaxShippingDays {
			ship = *n.Mandate.MaxShippingDays
		}
		buyerOffer := agentpay.GoodsTerms{
			DealType:       "goods",
			SKU:            n.Mandate.SKU,
			Title:          persona.Policy.Title,
			Quantity:       n.Mandate.Quantity,
			UnitPriceCents: openingPrice,
			Currency:       n.Mandate.Currency,
			WarrantyMonths: &w,
			ShippingDays:   &ship,
			ReturnsDays:    agentpay.IntPtr(persona.Policy.DefaultReturnsDays),
		}

		offerAct := agentpay.Act{
			Kind:      agentpay.ActOffer,
			ActID:     "act_" + randomID(6),
			SessionID: sessionID,
			Round:     1,
			Sequence:  1,
			Sender:    agentpay.PartyBuyer,
			Terms:     &buyerOffer,
			Commentary: fmt.Sprintf(
				"Opening bid vs list %s / floor %s · warranty ≥ %d mo · ship ≤ %d d",
				agentpay.FormatMoney(persona.Policy.ListUnitPriceCents),
				agentpay.FormatMoney(persona.Policy.FloorUnitPriceCents),
				deref(buyerOffer.WarrantyMonths),
				deref(buyerOffer.ShippingDays),
			),
		}
		if err := session.Apply(offerAct); err != nil {
			return err
		}
		steps = append(steps, Step{
			Index:        len(steps),
			Kind:         StepOffer,
			MerchantID:   persona.AgentID,
			MerchantName: persona.Name,
			Summary:      fmt.Sprintf("Offered %s to %s", agentpay.FormatMoney(openingPrice), persona.Name),
			Detail:       offerAct.Commentary,
			Act:          &offerAct,
			Terms:        &buyerOffer,
		})

		// Merchant responds with up to a few counters.
		finalTerms := buyerOffer
		reachedDeal := false
		for round := 0; round < 4; round++ {
			counter, err := merchants.CounterTerms(persona, finalTerms)
			if err != nil {
				apiErr, ok := err.(*agentpay.APIError)
				if !ok {
					apiErr = &agentpay.APIError{Code: agentpay.ErrPolicyViolation, Message: err.Error()}
				}
				steps = append(steps, Step{
					Index:        len(steps),
					Kind:         StepReject,
					MerchantID:   persona.AgentID,
					MerchantName: persona.Name,
					Summary:      persona.Name + " rejected (policy)",
					Detail:       apiErr.Message,
					Error:        apiErr,
				})
				break
			}
			if counter == nil {
				// Merchant accepts buyer terms → shortlist candidate (not paid yet).
				replyTo := session.LatestOfferActID
				accept := agentpay.Act{
					Kind:      agentpay.ActAccept,
					ActID:     "act_" + randomID(6),
					SessionID: sessionID,
					Round:     session.Round,
					Sequence:  session.Sequence + 1,
					Sender:    agentpay.PartyMerchant,
					InReplyTo: replyTo,
					Commentary: "Binding quote — shortlist candidate (not paid yet)",
				}
				if err := session.Apply(accept); err != nil {
					return err
				}
				steps = append(steps, Step{
					Index:        len(steps),
					Kind:         StepAccept,
					MerchantID:   persona.AgentID,
					MerchantName: persona.Name,
					Summary:      fmt.Sprintf("Shortlist quote from %s", persona.Name),
					Detail: fmt.Sprintf(
						"Binding candidate · %s · warranty %d mo · ship %d d · floor %s — awaiting winner selection",
						agentpay.FormatMoney(finalTerms.UnitPriceCents),
						deref(finalTerms.WarrantyMonths),
						deref(finalTerms.ShippingDays),
						agentpay.FormatMoney(persona.Policy.FloorUnitPriceCents),
					),
					Act:   &accept,
					Terms: &finalTerms,
				})
				reachedDeal = true
				break
			}

			replyTo := session.LatestOfferActID
			cAct := agentpay.Act{
				Kind:      agentpay.ActCounteroffer,
				ActID:     "act_" + randomID(6),
				SessionID: sessionID,
				Round:     session.Round + 1,
				Sequence:  session.Sequence + 1,
				Sender:    agentpay.PartyMerchant,
				InReplyTo: replyTo,
				Terms:     counter,
				Commentary: fmt.Sprintf(
					"List %s → counter %s (floor %s) · warranty %d mo · ship %d d",
					agentpay.FormatMoney(persona.Policy.ListUnitPriceCents),
					agentpay.FormatMoney(counter.UnitPriceCents),
					agentpay.FormatMoney(persona.Policy.FloorUnitPriceCents),
					deref(counter.WarrantyMonths),
					deref(counter.ShippingDays),
				),
			}
			if err := session.Apply(cAct); err != nil {
				return err
			}
			steps = append(steps, Step{
				Index:        len(steps),
				Kind:         StepCounteroffer,
				MerchantID:   persona.AgentID,
				MerchantName: persona.Name,
				Summary:      fmt.Sprintf("%s counters at %s", persona.Name, agentpay.FormatMoney(counter.UnitPriceCents)),
				Detail:       cAct.Commentary,
				Act:          &cAct,
				Terms:        counter,
			})

			// Buyer considers counter: accept if within mandate hard cap and attractive enough.
			okMandate := n.Mandate.Allows(*counter, now, n.BuyerAgentID)
			if okMandate && counter.UnitPriceCents <= n.Mandate.MaxUnitPriceCents {
				// Accept if within soft cap, or if close enough to floor+concession,
				// or if we've already exchanged a couple of rounds (settle).
				comfort := persona.Policy.FloorUnitPriceCents + persona.ConcessionCents
				if counter.UnitPriceCents <= n.Mandate.AutoApproveMaxCents ||
					counter.UnitPriceCents <= comfort+150 ||
					round >= 1 {
					replyTo2 := session.LatestOfferActID
					accept := agentpay.Act{
						Kind:      agentpay.ActAccept,
						ActID:     "act_" + randomID(6),
						SessionID: sessionID,
						Round:     session.Round,
						Sequence:  session.Sequence + 1,
						Sender:    agentpay.PartyBuyer,
						InReplyTo: replyTo2,
						Commentary: "Buyer locks binding shortlist quote",
					}
					if err := session.Apply(accept); err != nil {
						return err
					}
					finalTerms = *counter
					steps = append(steps, Step{
						Index:        len(steps),
						Kind:         StepAccept,
						MerchantID:   persona.AgentID,
						MerchantName: persona.Name,
						Summary:      fmt.Sprintf("Shortlist quote from %s", persona.Name),
						Detail: fmt.Sprintf(
							"Binding candidate · %s · warranty %d mo · ship %d d — not paid until a single winner is selected",
							agentpay.FormatMoney(finalTerms.UnitPriceCents),
							deref(finalTerms.WarrantyMonths),
							deref(finalTerms.ShippingDays),
						),
						Act:   &accept,
						Terms: &finalTerms,
					})
					reachedDeal = true
					break
				}
			}

			// Buyer counters lower toward soft cap / floor.
			nextPrice := (counter.UnitPriceCents + openingPrice) / 2
			if nextPrice > n.Mandate.MaxUnitPriceCents {
				nextPrice = n.Mandate.MaxUnitPriceCents
			}
			if nextPrice < persona.Policy.FloorUnitPriceCents {
				nextPrice = persona.Policy.FloorUnitPriceCents
			}
			if nextPrice >= counter.UnitPriceCents || counter.UnitPriceCents > n.Mandate.MaxUnitPriceCents {
				// Cannot improve, or merchant is still above hard max — walk away.
				replyTo2 := session.LatestOfferActID
				rej := agentpay.Act{
					Kind:      agentpay.ActReject,
					ActID:     "act_" + randomID(6),
					SessionID: sessionID,
					Round:     session.Round,
					Sequence:  session.Sequence + 1,
					Sender:    agentpay.PartyBuyer,
					InReplyTo: replyTo2,
					Commentary: "Buyer walks away — terms not improving within mandate",
				}
				_ = session.Apply(rej)
				steps = append(steps, Step{
					Index:        len(steps),
					Kind:         StepReject,
					MerchantID:   persona.AgentID,
					MerchantName: persona.Name,
					Summary:      "Buyer rejects " + persona.Name,
					Detail:       rej.Commentary,
					Act:          &rej,
				})
				break
			}
			bw := counter.WarrantyMonths
			bs := counter.ShippingDays
			buyerCounter := agentpay.GoodsTerms{
				DealType:       "goods",
				SKU:            n.Mandate.SKU,
				Title:          persona.Policy.Title,
				Quantity:       n.Mandate.Quantity,
				UnitPriceCents: nextPrice,
				Currency:       n.Mandate.Currency,
				WarrantyMonths: bw,
				ShippingDays:   bs,
				ReturnsDays:    counter.ReturnsDays,
			}
			replyTo2 := session.LatestOfferActID
			bAct := agentpay.Act{
				Kind:      agentpay.ActCounteroffer,
				ActID:     "act_" + randomID(6),
				SessionID: sessionID,
				Round:     session.Round + 1,
				Sequence:  session.Sequence + 1,
				Sender:    agentpay.PartyBuyer,
				InReplyTo: replyTo2,
				Terms:     &buyerCounter,
				Commentary: fmt.Sprintf(
					"Pushing toward soft cap %s / floor %s",
					agentpay.FormatMoney(n.Mandate.AutoApproveMaxCents),
					agentpay.FormatMoney(persona.Policy.FloorUnitPriceCents),
				),
			}
			if err := session.Apply(bAct); err != nil {
				return err
			}
			steps = append(steps, Step{
				Index:        len(steps),
				Kind:         StepCounteroffer,
				MerchantID:   persona.AgentID,
				MerchantName: persona.Name,
				Summary:      fmt.Sprintf("Buyer counters %s at %s", persona.Name, agentpay.FormatMoney(nextPrice)),
				Detail:       bAct.Commentary,
				Act:          &bAct,
				Terms:        &buyerCounter,
			})
			finalTerms = buyerCounter
		}

		if reachedDeal && session.AcceptedTerms != nil {
			candidates = append(candidates, candidate{
				persona: persona,
				session: session,
				terms:   *session.AcceptedTerms,
				ok:      true,
			})
		}
	}

	// Select winner among mandate-compliant deals.
	var compliant []candidate
	for _, c := range candidates {
		if n.Mandate.Allows(c.terms, now, n.BuyerAgentID) {
			compliant = append(compliant, c)
		}
	}

	if len(compliant) == 0 {
		// Explain with policy checks against best non-compliant or list prices.
		var probe agentpay.GoodsTerms
		if len(candidates) > 0 {
			sort.Slice(candidates, func(i, j int) bool {
				return candidates[i].terms.UnitPriceCents < candidates[j].terms.UnitPriceCents
			})
			probe = candidates[0].terms
		} else {
			probe = e.personas[0].Policy.ListTerms(n.Mandate.Quantity)
		}
		ok, checks := agentpay.EvaluateMandate(n.Mandate, probe, now, n.BuyerAgentID)
		_ = ok
		err := &agentpay.APIError{
			Code:    agentpay.ErrMandateExceeded,
			Message: "No merchant deal satisfies the mandate",
			Details: map[string]any{"checks": checks},
		}
		n.Error = err
		n.PlainEnglish = "Declined: every merchant deal broke a hard mandate limit (price, warranty, or shipping)."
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
		// Fix indices
		for i := range steps {
			steps[i].Index = i
		}
		n.Steps = steps
		return nil
	}

	sort.Slice(compliant, func(i, j int) bool {
		a, b := compliant[i].terms, compliant[j].terms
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
	n.WinnerMerchantID = winner.persona.AgentID
	termsCopy := winner.terms
	n.WinnerTerms = &termsCopy

	runnerUpNote := fmt.Sprintf(
		"%d shortlisted quote(s); paying only %s",
		len(compliant),
		winner.persona.Name,
	)
	if len(compliant) > 1 {
		second := compliant[1]
		saved := second.terms.UnitPriceCents - winner.terms.UnitPriceCents
		runnerUpNote = fmt.Sprintf(
			"Selected over %s at %s — saves %s · %d shortlisted quotes, only one is paid",
			second.persona.Name,
			agentpay.FormatMoney(second.terms.UnitPriceCents),
			agentpay.FormatMoney(saved),
			len(compliant),
		)
	}

	steps = append(steps, Step{
		Index:        len(steps),
		Kind:         StepSelectWinner,
		MerchantID:   winner.persona.AgentID,
		MerchantName: winner.persona.Name,
		Summary: fmt.Sprintf(
			"Winner selected: %s · %s",
			winner.persona.Name,
			agentpay.FormatMoney(winner.terms.UnitPriceCents),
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

	ok, checks := agentpay.EvaluateMandate(n.Mandate, winner.terms, now, n.BuyerAgentID)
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
		err := &agentpay.APIError{Code: agentpay.ErrMandateExceeded, Message: "Winner violates mandate", Details: map[string]any{"checks": checks}}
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
				agentpay.FormatMoney(winner.terms.UnitPriceCents),
				winner.persona.Name,
				agentpay.FormatMoney(winner.terms.UnitPriceCents),
				agentpay.FormatMoney(n.Mandate.AutoApproveMaxCents),
				agentpay.FormatMoney(n.Mandate.MaxUnitPriceCents),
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
		n.PlainEnglish = "Paused for your approval — the deal is within your hard limit but above the auto-pay soft cap."
		return nil
	}

	// Auto-pay path: append payment + receipt into the planned steps.
	n.Steps = steps
	if err := e.appendPaymentSteps(n, now); err != nil {
		return err
	}
	n.PlainEnglish = fmt.Sprintf(
		"Auto-approved %s from %s. Minted %s. Receipt %s verified.",
		agentpay.FormatMoney(n.WinnerTerms.UnitPriceCents),
		winner.persona.Name,
		n.Payment.Token,
		shortHash(n.Receipt.ReceiptHash),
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

func (e *Engine) appendPaymentSteps(n *Negotiation, now time.Time) error {
	if n.WinnerTerms == nil || n.WinnerMerchantID == "" {
		return &agentpay.APIError{Code: agentpay.ErrInvalidRequest, Message: "No winning deal to pay"}
	}
	session := n.Sessions[n.WinnerMerchantID]
	if session == nil || session.AcceptedTerms == nil {
		return &agentpay.APIError{Code: agentpay.ErrInvalidRequest, Message: "Winning session incomplete"}
	}
	_, dealHash, err := agentpay.BuildDealDraft(session, n.ContextID)
	if err != nil {
		return err
	}
	auth := agentpay.MintPaymentAuthorization(dealHash, *n.WinnerTerms, n.BuyerAgentID, n.WinnerMerchantID, n.IdempotencyKey, now)
	ledger := agentpay.SettleLedger(&auth, now)
	receipt, err := agentpay.BuildReceipt(n.ID, n.ContextID, session, &auth, &ledger)
	if err != nil {
		return err
	}
	n.Payment = &auth
	n.Ledger = &ledger
	n.Receipt = receipt
	n.Webhook = agentpay.WebhookPayload(receipt)

	n.Steps = append(n.Steps, Step{
		Index:        len(n.Steps),
		Kind:         StepPaymentMinted,
		MerchantID:   n.WinnerMerchantID,
		MerchantName: merchantName(e.personas, n.WinnerMerchantID),
		Summary:      "Scoped payment token minted",
		Detail:       fmt.Sprintf("%s · amount %s · merchant-locked · single-use", auth.Token, agentpay.FormatMoney(auth.AmountCents)),
		Payload: map[string]any{
			"paymentAuthorization": auth,
			"ledgerEntry":          ledger,
		},
	})
	n.Steps = append(n.Steps, Step{
		Index:   len(n.Steps),
		Kind:    StepReceipt,
		Summary: "Verifiable receipt sealed",
		Detail:  "SHA-256 over RFC 8785 canonical JSON. Either party can recompute and verify.",
		Payload: map[string]any{
			"receipt":       receipt,
			"receiptHash":   receipt.ReceiptHash,
			"dealHash":      receipt.DealHash,
			"webhook":       n.Webhook,
		},
	})
	return nil
}

func policyDetail(ok bool, m agentpay.Mandate, terms agentpay.GoodsTerms) string {
	if ok {
		if m.NeedsHumanApproval(terms) {
			return fmt.Sprintf(
				"%s > %s auto-approve cap, ≤ %s hard cap — human consent required before payment",
				agentpay.FormatMoney(terms.UnitPriceCents),
				agentpay.FormatMoney(m.AutoApproveMaxCents),
				agentpay.FormatMoney(m.MaxUnitPriceCents),
			)
		}
		return fmt.Sprintf(
			"All hard rules pass · %s ≤ auto-approve %s — eligible for auto-pay",
			agentpay.FormatMoney(terms.UnitPriceCents),
			agentpay.FormatMoney(m.AutoApproveMaxCents),
		)
	}
	return "One or more hard mandate rules failed."
}

func merchantName(personas []merchants.Persona, id string) string {
	for _, p := range personas {
		if p.AgentID == id {
			return p.Name
		}
	}
	return id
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
	_, _ = rand.Read(b)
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
