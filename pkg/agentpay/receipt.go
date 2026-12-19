package agentpay

import (
	"crypto/rand"
	"encoding/hex"
	"time"
)

const ReceiptSchema = "urn:agent-pay:receipt:v1"

// BuildDealDraft builds the hashable deal map (without receiptHash / payment).
func BuildDealDraft(session *NegotiationSession, contextID string) (map[string]any, string, error) {
	if session.AcceptedTerms == nil {
		return nil, "", &APIError{Code: ErrInvalidAct, Message: "Session has no accepted terms"}
	}
	var accept *Act
	for i := len(session.Transcript) - 1; i >= 0; i-- {
		if session.Transcript[i].Kind == ActAccept {
			a := session.Transcript[i]
			accept = &a
			break
		}
	}
	if accept == nil {
		return nil, "", &APIError{Code: ErrInvalidAct, Message: "Session has no accept act"}
	}
	th, err := TranscriptHash(session.Transcript)
	if err != nil {
		return nil, "", err
	}
	draft := map[string]any{
		"schema":        "urn:agent-bazaar:negotiation:v1:deal-record",
		"sessionId":     session.SessionID,
		"contextId":     contextID,
		"acceptedActId": accept.ActID,
		"terms":         TermsToWire(*session.AcceptedTerms),
		"parties": map[string]any{
			"buyer":    map[string]any{"agentId": session.BuyerAgentID},
			"merchant": map[string]any{"agentId": session.MerchantAgentID},
		},
		"transcriptHash": th,
	}
	dealHash, err := HashCanonical(draft)
	if err != nil {
		return nil, "", err
	}
	return draft, dealHash, nil
}

// MintPaymentAuthorization creates a simulated single-use scoped token.
func MintPaymentAuthorization(
	dealHash string,
	terms GoodsTerms,
	buyerAgentID, merchantAgentID, idempotencyKey string,
	now time.Time,
) PaymentAuthorization {
	token := "ap_tok_" + randomHex(12)
	return PaymentAuthorization{
		Token:           token,
		DealHash:        dealHash,
		AmountCents:     terms.UnitPriceCents * terms.Quantity,
		Currency:        terms.Currency,
		MerchantAgentID: merchantAgentID,
		BuyerAgentID:    buyerAgentID,
		SKU:             terms.SKU,
		SingleUse:       true,
		Status:          "minted",
		CreatedAt:       now.UTC(),
		ExpiresAt:       now.UTC().Add(15 * time.Minute),
		IdempotencyKey:  idempotencyKey,
	}
}

// SettleLedger creates a simulated settlement ledger entry and marks the token settled.
func SettleLedger(auth *PaymentAuthorization, now time.Time) LedgerEntry {
	auth.Status = "settled"
	return LedgerEntry{
		EntryID:     "led_" + randomHex(8),
		Token:       auth.Token,
		AmountCents: auth.AmountCents,
		Currency:    auth.Currency,
		MerchantID:  auth.MerchantAgentID,
		Status:      "settled",
		CreatedAt:   now.UTC(),
	}
}

// BuildReceipt constructs a verifiable receipt and computes receiptHash.
func BuildReceipt(
	negotiationID, contextID string,
	session *NegotiationSession,
	auth *PaymentAuthorization,
	ledger *LedgerEntry,
) (*Receipt, error) {
	draft, dealHash, err := BuildDealDraft(session, contextID)
	if err != nil {
		return nil, err
	}
	_ = draft
	var acceptID string
	for i := len(session.Transcript) - 1; i >= 0; i-- {
		if session.Transcript[i].Kind == ActAccept {
			acceptID = session.Transcript[i].ActID
			break
		}
	}
	th, err := TranscriptHash(session.Transcript)
	if err != nil {
		return nil, err
	}
	r := &Receipt{
		Schema:         ReceiptSchema,
		NegotiationID:  negotiationID,
		SessionID:      session.SessionID,
		ContextID:      contextID,
		AcceptedActID:  acceptID,
		Terms:          *session.AcceptedTerms,
		Parties: ReceiptParties{
			Buyer:    AgentIdentity{AgentID: session.BuyerAgentID, Role: "buyer"},
			Merchant: AgentIdentity{AgentID: session.MerchantAgentID, Role: "merchant"},
		},
		TranscriptHash:       th,
		DealHash:             dealHash,
		PaymentAuthorization: auth,
		LedgerEntry:          ledger,
	}
	hash, err := HashCanonical(receiptHashPayload(r))
	if err != nil {
		return nil, err
	}
	r.ReceiptHash = hash
	return r, nil
}

func receiptHashPayload(r *Receipt) map[string]any {
	payload := map[string]any{
		"schema":         r.Schema,
		"negotiationId":  r.NegotiationID,
		"sessionId":      r.SessionID,
		"contextId":      r.ContextID,
		"acceptedActId":  r.AcceptedActID,
		"terms":          TermsToWire(r.Terms),
		"parties": map[string]any{
			"buyer":    map[string]any{"agentId": r.Parties.Buyer.AgentID, "role": "buyer"},
			"merchant": map[string]any{"agentId": r.Parties.Merchant.AgentID, "role": "merchant"},
		},
		"transcriptHash": r.TranscriptHash,
		"dealHash":       r.DealHash,
	}
	if r.PaymentAuthorization != nil {
		payload["paymentAuthorization"] = map[string]any{
			"token":           r.PaymentAuthorization.Token,
			"dealHash":        r.PaymentAuthorization.DealHash,
			"amountCents":     r.PaymentAuthorization.AmountCents,
			"currency":        r.PaymentAuthorization.Currency,
			"merchantAgentId": r.PaymentAuthorization.MerchantAgentID,
			"buyerAgentId":    r.PaymentAuthorization.BuyerAgentID,
			"sku":             r.PaymentAuthorization.SKU,
			"singleUse":       r.PaymentAuthorization.SingleUse,
			"status":          r.PaymentAuthorization.Status,
			"createdAt":       r.PaymentAuthorization.CreatedAt.UTC().Format(time.RFC3339Nano),
			"expiresAt":       r.PaymentAuthorization.ExpiresAt.UTC().Format(time.RFC3339Nano),
		}
		if r.PaymentAuthorization.IdempotencyKey != "" {
			payload["paymentAuthorization"].(map[string]any)["idempotencyKey"] = r.PaymentAuthorization.IdempotencyKey
		}
	}
	if r.LedgerEntry != nil {
		payload["ledgerEntry"] = map[string]any{
			"entryId":     r.LedgerEntry.EntryID,
			"token":       r.LedgerEntry.Token,
			"amountCents": r.LedgerEntry.AmountCents,
			"currency":    r.LedgerEntry.Currency,
			"merchantId":  r.LedgerEntry.MerchantID,
			"status":      r.LedgerEntry.Status,
			"createdAt":   r.LedgerEntry.CreatedAt.UTC().Format(time.RFC3339Nano),
		}
	}
	return payload
}

// VerifyReceipt recomputes the receipt hash and returns whether it matches.
func VerifyReceipt(r *Receipt) (bool, string, error) {
	computed, err := HashCanonical(receiptHashPayload(r))
	if err != nil {
		return false, "", err
	}
	return computed == r.ReceiptHash, computed, nil
}

// WebhookPayload is the simulated settlement webhook body.
func WebhookPayload(r *Receipt) map[string]any {
	return map[string]any{
		"type":      "payment.settled",
		"createdAt": time.Now().UTC().Format(time.RFC3339),
		"data": map[string]any{
			"negotiationId": r.NegotiationID,
			"receiptHash":   r.ReceiptHash,
			"dealHash":      r.DealHash,
			"token":         nilOrToken(r.PaymentAuthorization),
			"amountCents":   r.Terms.UnitPriceCents * r.Terms.Quantity,
			"currency":      r.Terms.Currency,
			"merchantId":    r.Parties.Merchant.AgentID,
		},
	}
}

func nilOrToken(a *PaymentAuthorization) any {
	if a == nil {
		return nil
	}
	return a.Token
}

func randomHex(nBytes int) string {
	b := make([]byte, nBytes)
	if _, err := rand.Read(b); err != nil {
		// Extremely unlikely; fall back to time-based.
		return hex.EncodeToString([]byte(time.Now().Format("150405.000000000")))[:nBytes*2]
	}
	return hex.EncodeToString(b)
}
