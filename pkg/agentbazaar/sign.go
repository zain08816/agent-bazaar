package agentbazaar

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"fmt"
)

// Signature is one participant's Ed25519 signature over a deal record.
type Signature struct {
	Party     Party  `json:"party"`
	AgentID   string `json:"agentId"`
	Algorithm string `json:"algorithm"`
	PublicKey string `json:"publicKey"`
	Value     string `json:"value"`
}

// NewSigningKey generates an Ed25519 private key.
func NewSigningKey() ed25519.PrivateKey {
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		panic(err)
	}
	return key
}

// PublicKey encodes the public half of a signing key.
func PublicKey(key ed25519.PrivateKey) string {
	if len(key) != ed25519.PrivateKeySize {
		return ""
	}
	return base64.StdEncoding.EncodeToString(key.Public().(ed25519.PublicKey))
}

func signaturePayload(d *DealRecord, party Party, agentID string) ([]byte, error) {
	return CanonicalJSON(map[string]any{
		"domain":     "agent-bazaar:deal-signature:v1",
		"party":      string(party),
		"agentId":    agentID,
		"recordHash": d.RecordHash,
	})
}

func dealParty(d *DealRecord, party Party) string {
	switch party {
	case PartyBuyer:
		return d.Parties.Buyer.AgentID
	case PartyMerchant:
		return d.Parties.Merchant.AgentID
	}
	return ""
}

// SignDeal adds or replaces one party's signature.
func SignDeal(d *DealRecord, party Party, key ed25519.PrivateKey) error {
	if len(key) != ed25519.PrivateKeySize {
		return fmt.Errorf("invalid Ed25519 private key")
	}
	ok, _, err := VerifyDealRecord(d)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("cannot sign a deal with an invalid hash")
	}
	id := dealParty(d, party)
	if id == "" {
		return fmt.Errorf("unknown signing party")
	}
	payload, err := signaturePayload(d, party, id)
	if err != nil {
		return err
	}
	sig := Signature{
		Party: party, AgentID: id, Algorithm: "Ed25519",
		PublicKey: PublicKey(key),
		Value:     base64.StdEncoding.EncodeToString(ed25519.Sign(key, payload)),
	}
	out := make([]Signature, 0, 2)
	for _, existing := range d.Signatures {
		if existing.Party != party {
			out = append(out, existing)
		}
	}
	d.Signatures = append(out, sig)
	return nil
}

// VerifySignature checks one party's signature. If expectedKey is non-empty,
// the signature must have been made by that key.
func VerifySignature(d *DealRecord, party Party, expectedKey string) error {
	if d == nil {
		return fmt.Errorf("deal record is required")
	}
	var found *Signature
	for i := range d.Signatures {
		if d.Signatures[i].Party == party {
			if found != nil {
				return fmt.Errorf("duplicate %s signature", party)
			}
			found = &d.Signatures[i]
		}
	}
	if found == nil {
		return fmt.Errorf("missing %s signature", party)
	}
	if found.Algorithm != "Ed25519" || found.AgentID != dealParty(d, party) {
		return fmt.Errorf("invalid %s signature identity", party)
	}
	if expectedKey != "" && found.PublicKey != expectedKey {
		return fmt.Errorf("%s signature was made by an unexpected key", party)
	}
	pub, err := base64.StdEncoding.DecodeString(found.PublicKey)
	if err != nil || len(pub) != ed25519.PublicKeySize {
		return fmt.Errorf("invalid %s public key", party)
	}
	sig, err := base64.StdEncoding.DecodeString(found.Value)
	if err != nil || len(sig) != ed25519.SignatureSize {
		return fmt.Errorf("invalid %s signature", party)
	}
	payload, err := signaturePayload(d, party, found.AgentID)
	if err != nil {
		return err
	}
	if !ed25519.Verify(pub, payload, sig) {
		return fmt.Errorf("invalid %s signature", party)
	}
	return nil
}

// VerifySignatures checks that both parties signed the deal.
func VerifySignatures(d *DealRecord) error {
	if d == nil {
		return fmt.Errorf("deal record is required")
	}
	ok, _, err := VerifyDealRecord(d)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("deal record hash mismatch")
	}
	if len(d.Signatures) != 2 {
		return fmt.Errorf("deal requires signatures from both parties")
	}
	for _, p := range []Party{PartyBuyer, PartyMerchant} {
		if err := VerifySignature(d, p, ""); err != nil {
			return err
		}
	}
	return nil
}
