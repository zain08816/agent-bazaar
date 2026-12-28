package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"time"

	"github.com/zain08816/agent-bazaar/internal/advisor"
	"github.com/zain08816/agent-bazaar/internal/market"
	"github.com/zain08816/agent-bazaar/internal/merchants"
	"github.com/zain08816/agent-bazaar/internal/store"
	"github.com/zain08816/agent-bazaar/pkg/agentbazaar"
)

// Options configures a buyer engine.
type Options struct {
	Store           store.Store
	DirectoryURL    string
	Credentials     market.Credentials
	Timeout         time.Duration
	DisableDemo     bool
	Merchants       []market.Config
	ReplaceCatalogs bool
	Advisor         advisor.Advisor
}

// Peer records the merchant and transport state of one negotiation.
type Peer struct {
	Listing market.Listing `json:"listing"`
	TaskID  string         `json:"taskId,omitempty"`
	Failed  bool           `json:"failed,omitempty"`
}

// SavedMandate is a buyer mandate stored for reuse.
type SavedMandate struct {
	ID           string              `json:"id"`
	Name         string              `json:"name"`
	BuyerAgentID string              `json:"buyerAgentId"`
	Mandate      agentbazaar.Mandate `json:"mandate"`
	UpdatedAt    time.Time           `json:"updatedAt"`
}

type storedNegotiation struct {
	Negotiation Negotiation      `json:"negotiation"`
	Peers       map[string]*Peer `json:"peers"`
	Candidates  []string         `json:"candidates,omitempty"`
	RequestHash string           `json:"requestHash,omitempty"`
}

// Open creates an engine with the given storage and merchants.
func Open(opts Options) (*Engine, error) {
	db := opts.Store
	if db == nil {
		db = store.NewMemory()
	}
	if opts.Timeout <= 0 {
		opts.Timeout = 5 * time.Second
	}
	keys, err := market.NewKeyring(db)
	if err != nil {
		return nil, err
	}
	client := market.NewClient(opts.Timeout, opts.Credentials)
	dir, err := market.NewDirectory(db, client)
	if err != nil {
		return nil, err
	}
	e := &Engine{
		negotiations: map[string]*Negotiation{},
		idempotency:  map[string]string{},
		now:          func() time.Time { return time.Now().UTC() },
		db:           db,
		keys:         keys,
		local:        map[string]*market.Merchant{},
		Directory:    dir,
		DirectoryURL: opts.DirectoryURL,
		Client:       client,
		Advisor:      opts.Advisor,
		timeout:      opts.Timeout,
		mandates:     map[string]SavedMandate{},
	}
	configs, err := store.ReadAll[market.Config](db, "local_merchants")
	if err != nil {
		return nil, err
	}
	meta, err := db.Load("metadata")
	if err != nil {
		return nil, err
	}
	var writes []store.Entry
	if _, initialized := meta["initialized"]; !initialized {
		if !opts.DisableDemo {
			for _, p := range merchants.Default() {
				c := market.FromPersona(p)
				configs[c.AgentID] = c
			}
		}
		writes = append(writes, store.Entry{Collection: "metadata", ID: "initialized", Value: true})
	}
	for _, c := range opts.Merchants {
		if _, exists := configs[c.AgentID]; !exists || opts.ReplaceCatalogs {
			configs[c.AgentID] = c
		}
	}
	for id, c := range configs {
		key, err := keys.Get("merchant:" + id)
		if err != nil {
			return nil, err
		}
		m, err := market.NewMerchant(c, "", key, db)
		if err != nil {
			return nil, fmt.Errorf("merchant %s: %w", id, err)
		}
		m.Advisor = opts.Advisor
		e.local[id] = m
		writes = append(writes, store.Entry{Collection: "local_merchants", ID: id, Value: m.Config()})
	}
	if err := db.Put(writes...); err != nil {
		return nil, err
	}
	stored, err := store.ReadAll[storedNegotiation](db, "negotiations")
	if err != nil {
		return nil, err
	}
	for id, s := range stored {
		n := s.Negotiation
		n.Peers = s.Peers
		n.candidates = s.Candidates
		n.requestHash = s.RequestHash
		if n.Peers == nil {
			n.Peers = map[string]*Peer{}
		}
		e.negotiations[id] = &n
		if n.IdempotencyKey != "" {
			e.idempotency[idempotencyID(n.BuyerAgentID, n.IdempotencyKey)] = id
		}
	}
	e.mandates, err = store.ReadAll[SavedMandate](db, "mandates")
	if err != nil {
		return nil, err
	}
	return e, nil
}

func idempotencyID(buyer, key string) string {
	return buyer + "\x00" + key
}

func (e *Engine) save(n *Negotiation) error {
	err := e.db.Put(store.Entry{Collection: "negotiations", ID: n.ID, Value: storedNegotiation{
		Negotiation: *n, Peers: n.Peers, Candidates: n.candidates, RequestHash: n.requestHash,
	}})
	if err != nil {
		return &agentbazaar.APIError{Code: "STORAGE_ERROR", Message: "Could not save negotiation: " + err.Error()}
	}
	return nil
}

// Store returns the engine's storage.
func (e *Engine) Store() store.Store { return e.db }

// LocalMerchant returns a merchant hosted by this engine.
func (e *Engine) LocalMerchant(id string) (*market.Merchant, bool) {
	e.localMu.RLock()
	defer e.localMu.RUnlock()
	m, ok := e.local[id]
	return m, ok
}

// PutMerchant creates or replaces a locally hosted merchant.
func (e *Engine) PutMerchant(c market.Config, createOnly bool) (market.Config, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.localMu.Lock()
	defer e.localMu.Unlock()
	if err := c.Validate(); err != nil {
		return market.Config{}, err
	}
	if m, ok := e.local[c.AgentID]; ok {
		if createOnly {
			return market.Config{}, &agentbazaar.APIError{Code: "CONFLICT", Message: "Merchant already exists"}
		}
		if err := m.SetConfig(c); err != nil {
			return market.Config{}, err
		}
		return m.Config(), nil
	}
	if _, ok := e.Directory.Get(c.AgentID); ok {
		return market.Config{}, &agentbazaar.APIError{Code: "CONFLICT", Message: "A registered remote merchant uses this agentId"}
	}
	key, err := e.keys.Get("merchant:" + c.AgentID)
	if err != nil {
		return market.Config{}, err
	}
	m, err := market.NewMerchant(c, "", key, e.db)
	if err != nil {
		return market.Config{}, err
	}
	m.Advisor = e.Advisor
	if err := m.SetConfig(c); err != nil {
		return market.Config{}, err
	}
	e.local[c.AgentID] = m
	return m.Config(), nil
}

// DeleteMerchant removes a locally hosted merchant.
func (e *Engine) DeleteMerchant(id string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.localMu.Lock()
	defer e.localMu.Unlock()
	if _, ok := e.local[id]; !ok {
		return &agentbazaar.APIError{Code: agentbazaar.ErrNotFound, Message: "Local merchant not found"}
	}
	if err := e.db.Put(store.Entry{Collection: "local_merchants", ID: id, Delete: true}); err != nil {
		return err
	}
	delete(e.local, id)
	return nil
}

// Listings returns public information about local and discovered merchants.
func (e *Engine) Listings(ctx context.Context, sku string) ([]market.Listing, error) {
	return e.listings(ctx, sku)
}

func (e *Engine) listings(ctx context.Context, sku string) ([]market.Listing, error) {
	out := []market.Listing{}
	seen := map[string]bool{}
	e.localMu.RLock()
	for id, m := range e.local {
		out = append(out, m.Listing())
		seen[id] = true
	}
	e.localMu.RUnlock()
	remote := e.Directory.List()
	var err error
	if e.DirectoryURL != "" {
		var external []market.Listing
		external, err = e.Client.Search(ctx, e.DirectoryURL, sku)
		remote = append(remote, external...)
	}
	for _, l := range remote {
		if !seen[l.AgentID] {
			l.Remote = true
			out = append(out, l)
			seen[l.AgentID] = true
		}
	}
	sort.Slice(out, func(i, j int) bool {
		// Keep the built-in demo merchants in their familiar order.
		order := map[string]int{"merchant-premium": 0, "merchant-budget": 1, "merchant-warranty": 2}
		a, aok := order[out[i].AgentID]
		b, bok := order[out[j].AgentID]
		if aok && bok {
			return a < b
		}
		if aok != bok {
			return aok
		}
		return out[i].AgentID < out[j].AgentID
	})
	return out, err
}

func (e *Engine) exchange(ctx context.Context, n *Negotiation, peer *Peer, act agentbazaar.Act, deal *agentbazaar.DealRecord) (market.Response, error) {
	b, err := json.Marshal(act)
	if err != nil {
		return market.Response{}, err
	}
	key, err := e.keys.Get("buyer:" + n.BuyerAgentID)
	if err != nil {
		return market.Response{}, err
	}
	req := market.Request{
		BuyerAgentID: n.BuyerAgentID, BuyerPublicKey: agentbazaar.PublicKey(key),
		ContextID: n.ContextID, Act: b, Deal: deal,
	}
	if !peer.Listing.Remote {
		m, ok := e.LocalMerchant(peer.Listing.AgentID)
		if !ok {
			return market.Response{}, &agentbazaar.APIError{Code: agentbazaar.ErrNotFound, Message: "Local merchant was removed"}
		}
		resp, task, err := m.Handle(ctx, req, peer.TaskID, e.now())
		if err == nil {
			peer.TaskID = task
		}
		return resp, err
	}
	resp, task, err := e.Client.Send(ctx, peer.Listing, peer.TaskID, req)
	if err == nil {
		peer.TaskID = task
	}
	return resp, err
}

// List returns all negotiations, newest first.
func (e *Engine) List() []Negotiation {
	e.mu.RLock()
	defer e.mu.RUnlock()
	out := make([]Negotiation, 0, len(e.negotiations))
	for _, n := range e.negotiations {
		out = append(out, view(n))
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].ID < out[j].ID
		}
		return out[i].CreatedAt.After(out[j].CreatedAt)
	})
	return out
}

func view(n *Negotiation) Negotiation {
	return store.Clone(n.PublicView())
}

func (e *Engine) Mandates() []SavedMandate {
	e.mu.RLock()
	defer e.mu.RUnlock()
	out := make([]SavedMandate, 0, len(e.mandates))
	for _, m := range e.mandates {
		out = append(out, store.Clone(m))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func (e *Engine) PutMandate(m SavedMandate) (SavedMandate, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if m.ID == "" {
		m.ID = "mandate_" + randomID(8)
	}
	if !market.ValidID(m.ID) {
		return SavedMandate{}, badRequest("Invalid mandate id")
	}
	if m.Name == "" {
		return SavedMandate{}, badRequest("Mandate name is required")
	}
	if m.BuyerAgentID == "" {
		m.BuyerAgentID = "buyer-demo-001"
	}
	if err := normalizeMandate(&m.Mandate); err != nil {
		return SavedMandate{}, err
	}
	m.UpdatedAt = e.now()
	if err := e.db.Put(store.Entry{Collection: "mandates", ID: m.ID, Value: m}); err != nil {
		return SavedMandate{}, err
	}
	e.mandates[m.ID] = store.Clone(m)
	return m, nil
}

func (e *Engine) DeleteMandate(id string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if _, ok := e.mandates[id]; !ok {
		return &agentbazaar.APIError{Code: agentbazaar.ErrNotFound, Message: "Mandate not found"}
	}
	if err := e.db.Put(store.Entry{Collection: "mandates", ID: id, Delete: true}); err != nil {
		return err
	}
	delete(e.mandates, id)
	return nil
}

func badRequest(message string) *agentbazaar.APIError {
	return &agentbazaar.APIError{Code: agentbazaar.ErrInvalidRequest, Message: message}
}

func normalizeMandate(m *agentbazaar.Mandate) error {
	if m.Currency == "" {
		m.Currency = "USD"
	}
	if len(m.Currency) != 3 {
		return badRequest("Currency must be a three-letter code")
	}
	for _, c := range m.Currency {
		if c < 'A' || c > 'Z' {
			return badRequest("Currency must be a three-letter uppercase code")
		}
	}
	if m.SKU == "" {
		return badRequest("Mandate SKU is required")
	}
	if m.Quantity == 0 {
		m.Quantity = 1
	}
	const limit = 1_000_000_000_000
	if m.Quantity < 1 || m.Quantity > 1_000_000 {
		return badRequest("Quantity must be between 1 and 1000000")
	}
	if m.MaxUnitPriceCents < 0 || m.MaxUnitPriceCents > limit ||
		m.AutoApproveMaxCents < 0 || m.AutoApproveMaxCents > limit ||
		m.MaxTotalCents < 0 || m.OpeningPriceCents < 0 {
		return badRequest("Mandate prices must be non-negative and within supported limits")
	}
	if m.OpeningPriceCents > m.MaxUnitPriceCents {
		return badRequest("Opening price exceeds the maximum unit price")
	}
	if m.MinWarrantyMonths < 0 || m.MinReturnsDays < 0 || (m.MaxShippingDays != nil && *m.MaxShippingDays < 0) {
		return badRequest("Warranty, shipping, and return limits must not be negative")
	}
	if p := m.Preferences; p != nil {
		for _, v := range []int{p.WarrantyMonthValueCents, p.ShippingDayValueCents, p.ReturnsDayValueCents} {
			if v < 0 || v > 1_000_000_000 {
				return badRequest("Term preference values are out of range")
			}
		}
		for _, v := range []*int{p.PreferredWarrantyMonths, p.PreferredShippingDays, p.PreferredReturnsDays} {
			if v != nil && (*v < 0 || *v > 100000) {
				return badRequest("Preferred terms are out of range")
			}
		}
		if v := p.PreferredWarrantyMonths; v != nil && *v < m.MinWarrantyMonths {
			return badRequest("Preferred warranty is below the minimum warranty")
		}
		if v := p.PreferredShippingDays; v != nil && m.MaxShippingDays != nil && *v > *m.MaxShippingDays {
			return badRequest("Preferred shipping time exceeds the maximum shipping time")
		}
		if v := p.PreferredReturnsDays; v != nil && *v < m.MinReturnsDays {
			return badRequest("Preferred return period is below the minimum return period")
		}
	}
	return nil
}

func (e *Engine) name(n *Negotiation, id string) string {
	if p, ok := n.Peers[id]; ok && p != nil {
		return p.Listing.Name
	}
	if m, ok := e.LocalMerchant(id); ok {
		return m.Listing().Name
	}
	return id
}
