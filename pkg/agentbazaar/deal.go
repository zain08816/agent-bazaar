package agentbazaar

import "errors"

// DealSchema identifies the Agent Bazaar deal record format.
const DealSchema = "urn:agent-bazaar:negotiation:v1:deal-record"

func dealPayload(d *DealRecord) map[string]any {
	party := func(a AgentIdentity) map[string]any {
		m := map[string]any{"agentId": a.AgentID}
		if a.Endpoint != "" {
			m["endpoint"] = a.Endpoint
		}
		return m
	}
	return map[string]any{
		"schema":        d.Schema,
		"sessionId":     d.SessionID,
		"contextId":     d.ContextID,
		"acceptedActId": d.AcceptedActID,
		"terms":         TermsToWire(d.Terms),
		"parties": map[string]any{
			"buyer":    party(d.Parties.Buyer),
			"merchant": party(d.Parties.Merchant),
		},
		"transcriptHash": d.TranscriptHash,
	}
}

// BuildDealRecord creates a deal record for a completed negotiation.
func BuildDealRecord(session *NegotiationSession, contextID string) (*DealRecord, error) {
	if session.AcceptedTerms == nil {
		return nil, &APIError{Code: ErrInvalidRequest, Message: "Session has no accepted terms"}
	}
	var accept *Act
	for i := len(session.Transcript) - 1; i >= 0; i-- {
		if session.Transcript[i].Kind == ActAccept {
			accept = &session.Transcript[i]
			break
		}
	}
	if accept == nil {
		return nil, &APIError{Code: ErrInvalidRequest, Message: "Session has no accept act"}
	}
	th, err := TranscriptHash(session.Transcript)
	if err != nil {
		return nil, err
	}
	d := &DealRecord{
		Schema:        DealSchema,
		SessionID:     session.SessionID,
		ContextID:     contextID,
		AcceptedActID: accept.ActID,
		Terms:         *session.AcceptedTerms,
		Parties: DealParties{
			Buyer:    AgentIdentity{AgentID: session.BuyerAgentID},
			Merchant: AgentIdentity{AgentID: session.MerchantAgentID},
		},
		TranscriptHash: th,
	}
	h, err := HashCanonical(dealPayload(d))
	if err != nil {
		return nil, err
	}
	d.RecordHash = h
	return d, nil
}

// VerifyDealRecord recomputes the deal record hash.
func VerifyDealRecord(d *DealRecord) (bool, string, error) {
	if d == nil {
		return false, "", errors.New("deal record is required")
	}
	computed, err := HashCanonical(dealPayload(d))
	if err != nil {
		return false, "", err
	}
	return d.Schema == DealSchema && computed == d.RecordHash, computed, nil
}
