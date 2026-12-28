// Package agentbazaar provides the Agent Bazaar protocol types, canonical hashing,
// and deal record verification helpers used by the Go engine and HTTP API.
package agentbazaar

import "time"

// Error codes returned by the engine and HTTP API.
const (
	ErrMandateExceeded     = "MANDATE_EXCEEDED"
	ErrMandateExpired      = "MANDATE_EXPIRED"
	ErrAgentUnregistered   = "AGENT_UNREGISTERED"
	ErrIdempotencyConflict = "IDEMPOTENCY_CONFLICT"
	ErrApprovalRequired    = "APPROVAL_REQUIRED"
	ErrSessionTerminal     = "SESSION_TERMINAL"
	ErrInvalidSequence     = "INVALID_SEQUENCE"
	ErrNotYourTurn         = "NOT_YOUR_TURN"
	ErrInvalidReply        = "INVALID_REPLY"
	ErrSessionWrongState   = "SESSION_WRONG_STATE"
	ErrMaxRounds           = "MAX_ROUNDS"
	ErrUnknownAct          = "UNKNOWN_ACT"
	ErrInvalidAct          = "INVALID_ACT"
	ErrUnknownSKU          = "UNKNOWN_SKU"
	ErrPolicyViolation     = "POLICY_VIOLATION"
	ErrNotFound            = "NOT_FOUND"
	ErrInvalidRequest      = "INVALID_REQUEST"
	ErrDeclined            = "DECLINED"
)

// Party is a negotiation participant.
type Party string

const (
	PartyBuyer    Party = "buyer"
	PartyMerchant Party = "merchant"
)

// ActKind is a structured negotiation act.
type ActKind string

const (
	ActOffer        ActKind = "offer"
	ActCounteroffer ActKind = "counteroffer"
	ActAccept       ActKind = "accept"
	ActReject       ActKind = "reject"
	ActWithdraw     ActKind = "withdraw"
)

// SessionState is the lifecycle of a negotiation session.
type SessionState string

const (
	StateActive           SessionState = "active"
	StateNegotiating      SessionState = "negotiating"
	StateApprovalRequired SessionState = "approval_required"
	StateCompleted        SessionState = "completed"
	StateRejected         SessionState = "rejected"
	StateWithdrawn        SessionState = "withdrawn"
	StateExpired          SessionState = "expired"
	StateDeclined         SessionState = "declined"
)

// GoodsTerms are the commercial terms of a goods deal.
type GoodsTerms struct {
	DealType       string `json:"dealType"`
	SKU            string `json:"sku"`
	Title          string `json:"title,omitempty"`
	Quantity       int    `json:"quantity"`
	UnitPriceCents int    `json:"unitPriceCents"`
	Currency       string `json:"currency"`
	WarrantyMonths *int   `json:"warrantyMonths,omitempty"`
	ShippingDays   *int   `json:"shippingDays,omitempty"`
	ReturnsDays    *int   `json:"returnsDays,omitempty"`
	Notes          string `json:"notes,omitempty"`
}

// AgentIdentity identifies a registered agent.
type AgentIdentity struct {
	AgentID  string `json:"agentId"`
	Name     string `json:"name,omitempty"`
	Endpoint string `json:"endpoint,omitempty"`
	Role     string `json:"role,omitempty"` // buyer | merchant
}

// Mandate is the hard/soft authority bound given to a buyer agent.
type Mandate struct {
	SKU                 string           `json:"sku"`
	MaxUnitPriceCents   int              `json:"maxUnitPriceCents"`
	AutoApproveMaxCents int              `json:"autoApproveMaxCents"`
	Currency            string           `json:"currency"`
	Quantity            int              `json:"quantity"`
	MinWarrantyMonths   int              `json:"minWarrantyMonths"`
	MaxShippingDays     *int             `json:"maxShippingDays,omitempty"`
	ExpiresAt           *time.Time       `json:"expiresAt,omitempty"`
	AllowedAgentID      string           `json:"allowedAgentId,omitempty"`
	Category            string           `json:"category,omitempty"`
	MaxTotalCents       int              `json:"maxTotalCents,omitempty"`
	MinReturnsDays      int              `json:"minReturnsDays,omitempty"`
	OpeningPriceCents   int              `json:"openingPriceCents,omitempty"`
	RequireApproval     bool             `json:"requireApproval,omitempty"`
	AllowedMerchants    []string         `json:"allowedMerchants,omitempty"`
	Preferences         *TermPreferences `json:"preferences,omitempty"`
}

// TermPreferences describe how a buyer values terms beyond the mandate's limits.
// Values are amounts per unit that the buyer considers each improvement worth.
type TermPreferences struct {
	WarrantyMonthValueCents int  `json:"warrantyMonthValueCents,omitempty"`
	ShippingDayValueCents   int  `json:"shippingDayValueCents,omitempty"`
	ReturnsDayValueCents    int  `json:"returnsDayValueCents,omitempty"`
	PreferredWarrantyMonths *int `json:"preferredWarrantyMonths,omitempty"`
	PreferredShippingDays   *int `json:"preferredShippingDays,omitempty"`
	PreferredReturnsDays    *int `json:"preferredReturnsDays,omitempty"`
}

// EffectiveCost returns the unit price adjusted by the buyer's value of the terms.
// A lower result is preferable. Without preferences it equals the unit price.
func (m Mandate) EffectiveCost(t GoodsTerms) int {
	p := m.Preferences
	if p == nil {
		return t.UnitPriceCents
	}
	value := func(v *int) int {
		if v == nil {
			return 0
		}
		return min(*v, 100000)
	}
	warranty := value(t.WarrantyMonths)
	if p.PreferredWarrantyMonths != nil {
		warranty = min(warranty, *p.PreferredWarrantyMonths)
	}
	returns := value(t.ReturnsDays)
	if p.PreferredReturnsDays != nil {
		returns = min(returns, *p.PreferredReturnsDays)
	}
	shipping := value(t.ShippingDays)
	if p.PreferredShippingDays != nil {
		shipping = max(shipping, *p.PreferredShippingDays)
	}
	return t.UnitPriceCents - warranty*p.WarrantyMonthValueCents -
		returns*p.ReturnsDayValueCents + shipping*p.ShippingDayValueCents
}

// MerchantPolicy is a merchant's transparent pricing and term levers.
type MerchantPolicy struct {
	SKU                   string   `json:"sku"`
	Title                 string   `json:"title,omitempty"`
	ListUnitPriceCents    int      `json:"listUnitPriceCents"`
	FloorUnitPriceCents   int      `json:"floorUnitPriceCents"`
	Currency              string   `json:"currency"`
	DefaultWarrantyMonths int      `json:"defaultWarrantyMonths"`
	DefaultShippingDays   int      `json:"defaultShippingDays"`
	DefaultReturnsDays    int      `json:"defaultReturnsDays"`
	MaxWarrantyMonths     int      `json:"maxWarrantyMonths"`
	MinShippingDays       int      `json:"minShippingDays"`
	AllowedLevers         []string `json:"allowedLevers,omitempty"`
	Tags                  []string `json:"tags,omitempty"`
}

// Act is a structured negotiation message.
type Act struct {
	Kind       ActKind     `json:"kind"`
	ActID      string      `json:"actId"`
	SessionID  string      `json:"sessionId"`
	Round      int         `json:"round"`
	Sequence   int         `json:"sequence"`
	Sender     Party       `json:"sender"`
	InReplyTo  *string     `json:"inReplyTo,omitempty"`
	Terms      *GoodsTerms `json:"terms,omitempty"`
	Commentary string      `json:"commentary,omitempty"`
	Timestamp  string      `json:"timestamp,omitempty"`
	ExpiresAt  string      `json:"expiresAt,omitempty"`
}

// NegotiationSession is one bilateral buyer↔merchant negotiation.
type NegotiationSession struct {
	SessionID        string       `json:"sessionId"`
	BuyerAgentID     string       `json:"buyerAgentId"`
	MerchantAgentID  string       `json:"merchantAgentId"`
	Initiator        Party        `json:"initiator"`
	MaxRounds        int          `json:"maxRounds"`
	State            SessionState `json:"state"`
	Round            int          `json:"round"`
	Sequence         int          `json:"sequence"`
	CurrentTurn      *Party       `json:"currentTurn,omitempty"`
	LatestOfferActID *string      `json:"latestOfferActId,omitempty"`
	Transcript       []Act        `json:"transcript"`
	AcceptedTerms    *GoodsTerms  `json:"acceptedTerms,omitempty"`
	Currency         string       `json:"currency,omitempty"`
	SKU              string       `json:"sku,omitempty"`
}

// DealRecord records the terms agreed by the buyer and merchant.
type DealRecord struct {
	Schema         string      `json:"schema"`
	SessionID      string      `json:"sessionId"`
	ContextID      string      `json:"contextId"`
	AcceptedActID  string      `json:"acceptedActId"`
	Terms          GoodsTerms  `json:"terms"`
	Parties        DealParties `json:"parties"`
	TranscriptHash string      `json:"transcriptHash"`
	RecordHash     string      `json:"recordHash"`
	Signatures     []Signature `json:"signatures,omitempty"`
}

// DealParties identifies the buyer and merchant in a deal.
type DealParties struct {
	Buyer    AgentIdentity `json:"buyer"`
	Merchant AgentIdentity `json:"merchant"`
}

// PolicyCheck is one mandate rule evaluation result.
type PolicyCheck struct {
	Rule   string `json:"rule"`
	Passed bool   `json:"passed"`
	Detail string `json:"detail"`
}

// APIError is the structured error envelope.
type APIError struct {
	Code    string         `json:"code"`
	Message string         `json:"message"`
	Details map[string]any `json:"details,omitempty"`
}

func (e *APIError) Error() string {
	if e == nil {
		return ""
	}
	return e.Code + ": " + e.Message
}

// IntPtr returns a pointer to n.
func IntPtr(n int) *int { return &n }

// StringPtr returns a pointer to s.
func StringPtr(s string) *string { return &s }

// PartyPtr returns a pointer to p.
func PartyPtr(p Party) *Party { return &p }
