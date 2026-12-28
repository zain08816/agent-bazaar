// Package market implements merchant agents, discovery, and A2A communication.
package market

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/zain08816/agent-bazaar/internal/advisor"
	"github.com/zain08816/agent-bazaar/internal/merchants"
	"github.com/zain08816/agent-bazaar/internal/store"
	"github.com/zain08816/agent-bazaar/pkg/agentbazaar"
)

const ExtensionURI = "https://agent-bazaar.dev/extensions/negotiate/v1"

// VolumeDiscount reduces a product's quoted price for larger orders.
// The resulting price never falls below the product's minimum price.
type VolumeDiscount struct {
	MinQuantity     int `json:"minQuantity"`
	DiscountPercent int `json:"discountPercent"`
}

// Product is a merchant's private configuration for one catalog item.
type Product struct {
	agentbazaar.MerchantPolicy
	Category        string           `json:"category,omitempty"`
	Stock           *int             `json:"stock,omitempty"`
	ConcessionCents *int             `json:"concessionCents,omitempty"`
	VolumeDiscounts []VolumeDiscount `json:"volumeDiscounts,omitempty"`

	MaxReturnsDays          int `json:"maxReturnsDays,omitempty"`
	WarrantyMonthPriceCents int `json:"warrantyMonthPriceCents,omitempty"`
	ExpediteDayPriceCents   int `json:"expediteDayPriceCents,omitempty"`
	ReturnsDayPriceCents    int `json:"returnsDayPriceCents,omitempty"`
}

// Config is the private configuration of a merchant agent.
type Config struct {
	AgentID         string    `json:"agentId"`
	Name            string    `json:"name"`
	Style           string    `json:"style,omitempty"`
	ConcessionCents int       `json:"concessionCents,omitempty"`
	OfferTTLSeconds int       `json:"offerTtlSeconds,omitempty"`
	Products        []Product `json:"products"`
}

// PublicProduct contains the catalog information published to buyers.
type PublicProduct struct {
	SKU                   string   `json:"sku"`
	Title                 string   `json:"title,omitempty"`
	ListUnitPriceCents    int      `json:"listUnitPriceCents"`
	Currency              string   `json:"currency"`
	DefaultWarrantyMonths int      `json:"defaultWarrantyMonths"`
	DefaultShippingDays   int      `json:"defaultShippingDays"`
	DefaultReturnsDays    int      `json:"defaultReturnsDays"`
	Category              string   `json:"category,omitempty"`
	Tags                  []string `json:"tags,omitempty"`
	Available             bool     `json:"available"`
}

// Listing is a merchant's public directory entry.
type Listing struct {
	AgentID   string          `json:"agentId"`
	Name      string          `json:"name"`
	Endpoint  string          `json:"endpoint"`
	PublicKey string          `json:"publicKey,omitempty"`
	Catalog   []PublicProduct `json:"catalog"`
	Remote    bool            `json:"remote,omitempty"`
}

func (l Listing) Product(sku string) (PublicProduct, bool) {
	for _, p := range l.Catalog {
		if p.SKU == sku {
			return p, true
		}
	}
	return PublicProduct{}, false
}

var idPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,127}$`)
var currencyPattern = regexp.MustCompile(`^[A-Z]{3}$`)

func ValidID(id string) bool { return idPattern.MatchString(id) }

func invalid(format string, args ...any) *agentbazaar.APIError {
	return &agentbazaar.APIError{Code: agentbazaar.ErrInvalidRequest, Message: fmt.Sprintf(format, args...)}
}

func NewID(prefix string) string {
	b := make([]byte, 12)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return prefix + hex.EncodeToString(b)
}

// Validate normalizes and checks a merchant configuration.
func (c *Config) Validate() error {
	if !ValidID(c.AgentID) {
		return invalid("agentId must contain 1-128 letters, digits, dots, underscores, or hyphens")
	}
	if strings.TrimSpace(c.Name) == "" {
		return invalid("merchant name is required")
	}
	switch c.Style {
	case "":
		c.Style = "standard"
	case "standard", "premium", "budget", "warranty":
	default:
		return invalid("style must be standard, premium, budget, or warranty")
	}
	const limit = 1_000_000_000_000
	if c.ConcessionCents < 0 || c.ConcessionCents > limit {
		return invalid("concessionCents is out of range")
	}
	if c.OfferTTLSeconds < 0 || c.OfferTTLSeconds > 7*24*3600 {
		return invalid("offerTtlSeconds must be between 0 and 604800")
	}
	seen := map[string]bool{}
	for i := range c.Products {
		p := &c.Products[i]
		if strings.TrimSpace(p.SKU) == "" {
			return invalid("product SKU is required")
		}
		if seen[p.SKU] {
			return invalid("duplicate product SKU %s", p.SKU)
		}
		seen[p.SKU] = true
		if p.Currency == "" {
			p.Currency = "USD"
		}
		if !currencyPattern.MatchString(p.Currency) {
			return invalid("product %s has an invalid currency", p.SKU)
		}
		if p.FloorUnitPriceCents < 0 || p.ListUnitPriceCents < p.FloorUnitPriceCents || p.ListUnitPriceCents > limit {
			return invalid("product %s requires 0 <= minimum price <= list price", p.SKU)
		}
		for _, v := range []int{p.DefaultWarrantyMonths, p.DefaultShippingDays, p.DefaultReturnsDays, p.MaxWarrantyMonths, p.MinShippingDays} {
			if v < 0 || v > 100000 {
				return invalid("product %s has invalid warranty, shipping, or return terms", p.SKU)
			}
		}
		if p.MaxWarrantyMonths == 0 {
			p.MaxWarrantyMonths = 36
		}
		if p.MinShippingDays == 0 {
			p.MinShippingDays = 1
		}
		if p.DefaultWarrantyMonths > p.MaxWarrantyMonths {
			return invalid("product %s default warranty exceeds its maximum", p.SKU)
		}
		if p.DefaultShippingDays < p.MinShippingDays {
			return invalid("product %s default shipping is faster than its minimum", p.SKU)
		}
		if p.MaxReturnsDays < 0 || p.MaxReturnsDays > 100000 {
			return invalid("product %s has an invalid maximum return period", p.SKU)
		}
		if p.MaxReturnsDays > 0 && p.MaxReturnsDays < p.defaultReturns() {
			return invalid("product %s default return period exceeds its maximum", p.SKU)
		}
		for _, v := range []int{p.WarrantyMonthPriceCents, p.ExpediteDayPriceCents, p.ReturnsDayPriceCents} {
			if v < 0 || v > 1_000_000_000 {
				return invalid("product %s has an invalid term price", p.SKU)
			}
		}
		if p.Stock != nil && (*p.Stock < 0 || *p.Stock > limit) {
			return invalid("product %s has invalid stock", p.SKU)
		}
		if p.ConcessionCents != nil && (*p.ConcessionCents < 0 || *p.ConcessionCents > limit) {
			return invalid("product %s has invalid concessionCents", p.SKU)
		}
		for _, d := range p.VolumeDiscounts {
			if d.MinQuantity < 1 || d.DiscountPercent < 0 || d.DiscountPercent > 100 {
				return invalid("product %s has an invalid volume discount", p.SKU)
			}
		}
	}
	if c.Products == nil {
		c.Products = []Product{}
	}
	return nil
}

// FromPersona converts a built-in demo merchant to a merchant configuration.
func FromPersona(p merchants.Persona) Config {
	return Config{
		AgentID: p.AgentID, Name: p.Name, Style: p.Style,
		ConcessionCents: p.ConcessionCents,
		Products:        []Product{{MerchantPolicy: p.Policy, Category: "audio"}},
	}
}

// Request is a negotiation message sent to a merchant.
type Request struct {
	BuyerAgentID   string                  `json:"buyerAgentId"`
	BuyerPublicKey string                  `json:"buyerPublicKey,omitempty"`
	ContextID      string                  `json:"contextId"`
	Act            json.RawMessage         `json:"act"`
	Deal           *agentbazaar.DealRecord `json:"deal,omitempty"`
}

// Response is a merchant's reply.
type Response struct {
	Act  *agentbazaar.Act        `json:"act,omitempty"`
	Deal *agentbazaar.DealRecord `json:"deal,omitempty"`
}

// MerchantSession is the merchant's persistent record of a negotiation.
type MerchantSession struct {
	TaskID         string                          `json:"taskId"`
	Session        *agentbazaar.NegotiationSession `json:"session"`
	ContextID      string                          `json:"contextId"`
	BuyerPublicKey string                          `json:"buyerPublicKey,omitempty"`
	Deal           *agentbazaar.DealRecord         `json:"deal,omitempty"`
	LastRequest    string                          `json:"lastRequest,omitempty"`
	LastActID      string                          `json:"lastActId,omitempty"`
	LastResponse   Response                        `json:"lastResponse"`
	UpdatedAt      time.Time                       `json:"updatedAt"`
}

// Merchant is an independent merchant agent.
type Merchant struct {
	mu            sync.Mutex
	config        Config
	endpoint      string
	key           ed25519.PrivateKey
	db            store.Store
	sessions      map[string]*MerchantSession
	tasks         map[string]string
	Advisor       advisor.Advisor
	Now           func() time.Time
	TrustedBuyers map[string]string
}

// Keyring loads or creates persistent signing keys.
type Keyring struct {
	mu   sync.Mutex
	db   store.Store
	keys map[string]ed25519.PrivateKey
}

func NewKeyring(db store.Store) (*Keyring, error) {
	k := &Keyring{db: db, keys: map[string]ed25519.PrivateKey{}}
	seeds, err := store.ReadAll[[]byte](db, "signing_keys")
	if err != nil {
		return nil, err
	}
	for id, seed := range seeds {
		if len(seed) != ed25519.SeedSize {
			return nil, fmt.Errorf("invalid stored signing key for %s", id)
		}
		k.keys[id] = ed25519.NewKeyFromSeed(seed)
	}
	return k, nil
}

func (k *Keyring) Get(id string) (ed25519.PrivateKey, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if key, ok := k.keys[id]; ok {
		return key, nil
	}
	key := agentbazaar.NewSigningKey()
	if err := k.db.Put(store.Entry{Collection: "signing_keys", ID: id, Value: key.Seed()}); err != nil {
		return nil, err
	}
	k.keys[id] = key
	return key, nil
}

func NewMerchant(c Config, endpoint string, key ed25519.PrivateKey, db store.Store) (*Merchant, error) {
	c = store.Clone(c)
	if err := c.Validate(); err != nil {
		return nil, err
	}
	m := &Merchant{
		config: c, endpoint: strings.TrimRight(endpoint, "/"), key: key, db: db,
		sessions: map[string]*MerchantSession{}, tasks: map[string]string{},
		Now: func() time.Time { return time.Now().UTC() },
	}
	sessions, err := store.ReadAll[*MerchantSession](db, m.collection())
	if err != nil {
		return nil, err
	}
	for id, s := range sessions {
		if s == nil || s.Session == nil {
			return nil, fmt.Errorf("invalid stored merchant session %s", id)
		}
		m.sessions[id] = s
		m.tasks[s.TaskID] = id
	}
	return m, nil
}

func (m *Merchant) collection() string { return "merchant_sessions:" + m.config.AgentID }

func (m *Merchant) Config() Config {
	m.mu.Lock()
	defer m.mu.Unlock()
	return store.Clone(m.config)
}

func (m *Merchant) SetConfig(c Config) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	c = store.Clone(c)
	if err := c.Validate(); err != nil {
		return err
	}
	if c.AgentID != m.config.AgentID {
		return invalid("merchant agentId cannot be changed")
	}
	if err := m.db.Put(store.Entry{Collection: "local_merchants", ID: c.AgentID, Value: c}); err != nil {
		return err
	}
	m.config = c
	return nil
}

func (m *Merchant) saveConfig(c Config) error {
	return m.db.Put(store.Entry{Collection: "local_merchants", ID: c.AgentID, Value: c})
}

func (m *Merchant) Listing() Listing {
	m.mu.Lock()
	defer m.mu.Unlock()
	l := Listing{
		AgentID: m.config.AgentID, Name: m.config.Name, Endpoint: m.endpoint,
		PublicKey: agentbazaar.PublicKey(m.key), Catalog: []PublicProduct{},
	}
	for _, p := range m.config.Products {
		returns := p.DefaultReturnsDays
		if returns == 0 {
			returns = 30
		}
		l.Catalog = append(l.Catalog, PublicProduct{
			SKU: p.SKU, Title: p.Title, ListUnitPriceCents: p.ListUnitPriceCents,
			Currency: p.Currency, DefaultWarrantyMonths: p.DefaultWarrantyMonths,
			DefaultShippingDays: p.DefaultShippingDays, DefaultReturnsDays: returns,
			Category: p.Category, Tags: append([]string(nil), p.Tags...),
			Available: p.Stock == nil || *p.Stock > 0,
		})
	}
	return l
}

func (m *Merchant) Deals() []*agentbazaar.DealRecord {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []*agentbazaar.DealRecord{}
	for _, s := range m.sessions {
		if s.Deal != nil {
			out = append(out, store.Clone(s.Deal))
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].SessionID < out[j].SessionID })
	return out
}

func (m *Merchant) productIndex(sku string) int {
	for i := range m.config.Products {
		if m.config.Products[i].SKU == sku {
			return i
		}
	}
	return -1
}

func policyError(message string) *agentbazaar.APIError {
	return &agentbazaar.APIError{Code: agentbazaar.ErrPolicyViolation, Message: message}
}

func (p Product) defaultReturns() int {
	if p.DefaultReturnsDays == 0 {
		return 30
	}
	return p.DefaultReturnsDays
}

func (p Product) maxReturns() int {
	if p.MaxReturnsDays == 0 {
		return max(p.defaultReturns(), 60)
	}
	return p.MaxReturnsDays
}

// includedWarranty is the warranty covered by the list price.
func (p Product) includedWarranty(style string) int {
	if style == "warranty" && p.DefaultWarrantyMonths < 24 {
		return min(24, p.MaxWarrantyMonths)
	}
	return p.DefaultWarrantyMonths
}

// termAdjustment is the change in unit price for terms that differ from those
// included in the list price. Credits for reduced terms are limited to 10% of
// the list price.
func (p Product) termAdjustment(style string, t agentbazaar.GoodsTerms) int {
	adj := 0
	if t.WarrantyMonths != nil {
		adj += (min(*t.WarrantyMonths, 100000) - p.includedWarranty(style)) * p.WarrantyMonthPriceCents
	}
	if t.ShippingDays != nil {
		adj += (p.DefaultShippingDays - min(*t.ShippingDays, 100000)) * p.ExpediteDayPriceCents
	}
	if t.ReturnsDays != nil {
		adj += (min(*t.ReturnsDays, 100000) - p.defaultReturns()) * p.ReturnsDayPriceCents
	}
	return max(adj, -p.ListUnitPriceCents/10)
}

func (p Product) minimumPrice(adj int) int {
	return p.FloorUnitPriceCents + max(adj, 0)
}

func (p Product) checkTerms(style string, t agentbazaar.GoodsTerms) error {
	if err := p.AssertWithinPolicy(t); err != nil {
		return err
	}
	if t.ReturnsDays != nil && *t.ReturnsDays > p.maxReturns() {
		return policyError("Return period above merchant max")
	}
	if t.UnitPriceCents < p.minimumPrice(p.termAdjustment(style, t)) {
		return policyError("Price does not satisfy the merchant's pricing policy")
	}
	return nil
}

func (m *Merchant) quote(ctx context.Context, p Product, incoming agentbazaar.GoodsTerms, round int, previous *agentbazaar.GoodsTerms) (agentbazaar.GoodsTerms, string, error) {
	if incoming.Currency != p.Currency {
		return incoming, "", policyError("Currency mismatch")
	}
	if p.Stock != nil && incoming.Quantity > *p.Stock {
		return incoming, "", policyError("Requested quantity is not available")
	}
	concession := m.config.ConcessionCents
	if p.ConcessionCents != nil {
		concession = *p.ConcessionCents
	}
	style := m.config.Style
	out := p.MerchantPolicy.ListTerms(incoming.Quantity)
	if incoming.WarrantyMonths != nil {
		out.WarrantyMonths = agentbazaar.IntPtr(min(*incoming.WarrantyMonths, p.MaxWarrantyMonths))
	}
	if style == "warranty" && *out.WarrantyMonths < 24 {
		out.WarrantyMonths = agentbazaar.IntPtr(min(24, p.MaxWarrantyMonths))
	}
	if incoming.ShippingDays != nil {
		out.ShippingDays = agentbazaar.IntPtr(max(*incoming.ShippingDays, p.MinShippingDays))
	}
	if style == "budget" && *out.ShippingDays > 7 {
		out.ShippingDays = agentbazaar.IntPtr(max(7, p.MinShippingDays))
	}
	if incoming.ReturnsDays != nil {
		out.ReturnsDays = agentbazaar.IntPtr(min(*incoming.ReturnsDays, p.maxReturns()))
	}
	adj := p.termAdjustment(style, out)

	// Quotes start from the public list price. The private minimum only limits
	// how far the merchant lowers its price.
	list := p.ListUnitPriceCents
	initial := 5
	switch style {
	case "premium":
		initial = 2
	case "budget":
		initial = 8
	case "warranty":
		initial = 6
	}
	step := concession
	if step <= 0 {
		step = max(1, list/50)
	}
	round = min(max(round, 0), 100)
	price := list - list*initial/100 - round*step

	discount := 0
	threshold := 0
	for _, d := range p.VolumeDiscounts {
		if incoming.Quantity >= d.MinQuantity && d.MinQuantity >= threshold {
			threshold = d.MinQuantity
			discount = d.DiscountPercent
		}
	}
	if discount > 0 && price > 0 {
		price -= price * discount / 100
	}
	previousBase := 0
	if previous != nil {
		previousBase = previous.UnitPriceCents - p.termAdjustment(style, *previous)
	}
	if price < p.FloorUnitPriceCents {
		if previous != nil && previousBase >= p.FloorUnitPriceCents {
			price = previousBase
		} else {
			// Use the lowest price on a schedule derived from the list price
			// that still satisfies the merchant's minimum.
			price = list
			for _, pct := range []int{1, 2, 3, 4, 5, 6, 7, 8, 10, 12, 15, 20, 25, 30, 40, 50, 60, 70, 80, 90} {
				candidate := list - list*pct/100
				if candidate < p.FloorUnitPriceCents {
					break
				}
				price = candidate
			}
		}
	}
	// Meet a buyer offer that is higher than the scheduled quote.
	offered := incoming.UnitPriceCents - adj
	if offered > price && offered >= p.FloorUnitPriceCents {
		if previous == nil {
			price = min(offered, list)
		} else if offered < previousBase {
			price = offered
		}
	}
	floor := p.minimumPrice(adj)
	out.UnitPriceCents = max(floor, price+adj)
	commentary := ""
	if m.Advisor != nil {
		suggestion, err := m.Advisor.Suggest(ctx, advisor.Input{
			Role: "merchant", Terms: out,
		})
		if err == nil {
			if suggestion.UnitPriceCents != nil {
				candidate := out
				candidate.UnitPriceCents = *suggestion.UnitPriceCents
				if candidate.UnitPriceCents >= floor &&
					candidate.UnitPriceCents <= p.ListUnitPriceCents+max(adj, 0) &&
					p.checkTerms(style, candidate) == nil {
					out = candidate
				}
			}
			commentary = suggestion.Commentary
		}
	}
	if err := p.checkTerms(style, out); err != nil {
		return incoming, "", err
	}
	if commentary == "" {
		commentary = fmt.Sprintf("%s offers %s", m.config.Name, agentbazaar.FormatMoney(out.UnitPriceCents))
	}
	return out, commentary, nil
}

// Handle processes one buyer act. taskID is the optional A2A task identifier.
func (m *Merchant) Handle(ctx context.Context, req Request, taskID string, now time.Time) (Response, string, error) {
	act, err := agentbazaar.ParseAct(req.Act)
	if err != nil {
		return Response{}, "", err
	}
	if act.Sender != agentbazaar.PartyBuyer {
		return Response{}, "", invalid("merchant accepts only buyer acts")
	}
	if req.BuyerAgentID == "" || req.ContextID == "" {
		return Response{}, "", invalid("buyerAgentId and contextId are required")
	}
	if now.IsZero() {
		now = m.Now()
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.TrustedBuyers != nil {
		trusted, ok := m.TrustedBuyers[req.BuyerAgentID]
		if !ok || trusted != req.BuyerPublicKey {
			return Response{}, "", &agentbazaar.APIError{Code: "FORBIDDEN", Message: "Buyer identity is not trusted by this merchant"}
		}
	}

	var current *MerchantSession
	if taskID != "" {
		id, ok := m.tasks[taskID]
		if !ok {
			return Response{}, "", &agentbazaar.APIError{Code: agentbazaar.ErrNotFound, Message: "Task not found"}
		}
		if id != act.SessionID {
			return Response{}, "", invalid("task and negotiation session do not match")
		}
	}
	current = m.sessions[act.SessionID]
	requestHash, err := agentbazaar.HashCanonical(req)
	if err != nil {
		return Response{}, "", err
	}
	if current == nil {
		if act.Kind != agentbazaar.ActOffer {
			return Response{}, "", &agentbazaar.APIError{Code: agentbazaar.ErrNotFound, Message: "Negotiation session not found"}
		}
		current = &MerchantSession{
			TaskID:         NewID("task_"),
			Session:        agentbazaar.NewSession(act.SessionID, req.BuyerAgentID, m.config.AgentID, agentbazaar.PartyBuyer, 12),
			ContextID:      req.ContextID,
			BuyerPublicKey: req.BuyerPublicKey,
		}
	} else {
		current = store.Clone(current)
		if current.Session.BuyerAgentID != req.BuyerAgentID || current.ContextID != req.ContextID ||
			current.BuyerPublicKey != req.BuyerPublicKey {
			return Response{}, "", &agentbazaar.APIError{Code: "FORBIDDEN", Message: "Session belongs to a different buyer or context"}
		}
		if current.LastActID == act.ActID {
			if current.LastRequest == requestHash {
				return store.Clone(current.LastResponse), current.TaskID, nil
			}
			return Response{}, "", invalid("actId reused with different content")
		}
	}

	s := current.Session
	config := m.config
	inventoryChanged := false
	var response Response

	switch act.Kind {
	case agentbazaar.ActOffer, agentbazaar.ActCounteroffer, agentbazaar.ActWithdraw:
	case agentbazaar.ActAccept:
		if len(s.Transcript) == 0 || s.Transcript[len(s.Transcript)-1].Sender != agentbazaar.PartyMerchant {
			return Response{}, "", invalid("buyer must accept a merchant quote")
		}
		terms := *s.Transcript[len(s.Transcript)-1].Terms
		i := m.productIndex(terms.SKU)
		if i < 0 {
			return Response{}, "", &agentbazaar.APIError{Code: agentbazaar.ErrUnknownSKU, Message: "Product is no longer available"}
		}
		p := m.config.Products[i]
		if err := p.checkTerms(m.config.Style, terms); err != nil {
			return Response{}, "", err
		}
		if p.Stock != nil && *p.Stock < terms.Quantity {
			return Response{}, "", policyError("Requested quantity is not available")
		}
	default:
		return Response{}, "", invalid("unsupported buyer act")
	}

	if err := s.ApplyAt(act, now); err != nil {
		return Response{}, "", err
	}

	switch act.Kind {
	case agentbazaar.ActOffer, agentbazaar.ActCounteroffer:
		reply := agentbazaar.Act{
			ActID: NewID("act_"), SessionID: s.SessionID, Sequence: s.Sequence + 1,
			Round: s.Round, Sender: agentbazaar.PartyMerchant,
		}
		i := m.productIndex(act.Terms.SKU)
		var quoteErr error
		var terms agentbazaar.GoodsTerms
		var commentary string
		if i < 0 {
			quoteErr = &agentbazaar.APIError{Code: agentbazaar.ErrUnknownSKU, Message: "Product is not in the merchant's catalog"}
		} else if s.Round >= s.MaxRounds {
			quoteErr = policyError("Maximum negotiation rounds reached")
		} else {
			var previous *agentbazaar.GoodsTerms
			count := 0
			for _, prior := range s.Transcript {
				if prior.Sender == agentbazaar.PartyMerchant && prior.Terms != nil {
					previous = prior.Terms
					count++
				}
			}
			terms, commentary, quoteErr = m.quote(ctx, m.config.Products[i], *act.Terms, count, previous)
			if quoteErr == nil {
				for j := len(s.Transcript) - 1; j >= 0; j-- {
					previous := s.Transcript[j]
					if previous.Sender == agentbazaar.PartyMerchant && previous.Terms != nil {
						p := m.config.Products[i]
						style := m.config.Style
						adj := p.termAdjustment(style, terms)
						prior := previous.Terms.UnitPriceCents - p.termAdjustment(style, *previous.Terms)
						if prior < terms.UnitPriceCents-adj && prior >= p.FloorUnitPriceCents {
							terms.UnitPriceCents = max(p.minimumPrice(adj), prior+adj)
							commentary = fmt.Sprintf("%s offers %s", m.config.Name, agentbazaar.FormatMoney(terms.UnitPriceCents))
						}
						break
					}
				}
			}
		}
		ttl := agentbazaar.DefaultOfferTTL
		if m.config.OfferTTLSeconds > 0 {
			ttl = time.Duration(m.config.OfferTTLSeconds) * time.Second
		}
		if quoteErr != nil {
			reply.Kind = agentbazaar.ActWithdraw
			reply.Commentary = publicError(quoteErr)
		} else {
			reply.Kind = agentbazaar.ActCounteroffer
			reply.Round = s.Round + 1
			reply.InReplyTo = s.LatestOfferActID
			reply.Terms = &terms
			reply.Commentary = commentary
		}
		reply.Stamp(now, ttl)
		if err := s.ApplyAt(reply, now); err != nil {
			return Response{}, "", err
		}
		response.Act = &reply

	case agentbazaar.ActAccept:
		deal, err := agentbazaar.BuildDealRecord(s, current.ContextID)
		if err != nil {
			return Response{}, "", err
		}
		if req.Deal == nil || req.Deal.RecordHash != deal.RecordHash {
			return Response{}, "", invalid("accepted deal does not match the negotiation")
		}
		ok, _, err := agentbazaar.VerifyDealRecord(req.Deal)
		if err != nil || !ok {
			return Response{}, "", invalid("invalid deal record")
		}
		if current.BuyerPublicKey == "" {
			return Response{}, "", invalid("buyer public key is required")
		}
		if len(req.Deal.Signatures) != 1 {
			return Response{}, "", invalid("acceptance requires one buyer signature")
		}
		if err := agentbazaar.VerifySignature(req.Deal, agentbazaar.PartyBuyer, current.BuyerPublicKey); err != nil {
			return Response{}, "", invalid("%s", err.Error())
		}
		deal.Signatures = append([]agentbazaar.Signature(nil), req.Deal.Signatures...)
		if err := agentbazaar.SignDeal(deal, agentbazaar.PartyMerchant, m.key); err != nil {
			return Response{}, "", err
		}
		current.Deal = deal
		response.Deal = deal
		i := m.productIndex(deal.Terms.SKU)
		if m.config.Products[i].Stock != nil {
			config = store.Clone(m.config)
			remaining := *config.Products[i].Stock - deal.Terms.Quantity
			config.Products[i].Stock = &remaining
			inventoryChanged = true
		}
	}

	current.LastActID = act.ActID
	current.LastRequest = requestHash
	current.LastResponse = response
	current.UpdatedAt = now
	entries := []store.Entry{{Collection: m.collection(), ID: s.SessionID, Value: current}}
	if inventoryChanged {
		entries = append(entries, store.Entry{Collection: "local_merchants", ID: config.AgentID, Value: config})
	}
	if err := m.db.Put(entries...); err != nil {
		return Response{}, "", err
	}
	m.sessions[s.SessionID] = current
	m.tasks[current.TaskID] = s.SessionID
	if inventoryChanged {
		m.config = config
	}
	return store.Clone(response), current.TaskID, nil
}

func publicError(err error) string {
	if e, ok := err.(*agentbazaar.APIError); ok {
		return e.Message
	}
	return "Merchant cannot offer these terms"
}

// EqualTerms compares commercial terms.
func EqualTerms(a, b agentbazaar.GoodsTerms) bool {
	return reflect.DeepEqual(agentbazaar.TermsToWire(a), agentbazaar.TermsToWire(b))
}
