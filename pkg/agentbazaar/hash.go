package agentbazaar

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
)

// SHA256Hex returns the lowercase hex SHA-256 of data.
func SHA256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// HashCanonical hashes the canonical JSON of v.
func HashCanonical(v any) (string, error) {
	b, err := CanonicalJSON(v)
	if err != nil {
		return "", err
	}
	return SHA256Hex(b), nil
}

// MustHashCanonical panics on error.
func MustHashCanonical(v any) string {
	h, err := HashCanonical(v)
	if err != nil {
		panic(err)
	}
	return h
}

// ActFingerprint is the deterministic fingerprint of an act for transcript hashing.
func ActFingerprint(act Act) map[string]any {
	body := map[string]any{
		"actId":     act.ActID,
		"kind":      string(act.Kind),
		"sequence":  act.Sequence,
		"round":     act.Round,
		"sender":    string(act.Sender),
		"inReplyTo": nil,
	}
	if act.InReplyTo != nil {
		body["inReplyTo"] = *act.InReplyTo
	}
	if act.Terms != nil {
		body["terms"] = TermsToWire(*act.Terms)
	}
	if act.ExpiresAt != "" {
		body["expiresAt"] = act.ExpiresAt
	}
	return body
}

// TranscriptHash hashes the ordered act fingerprints.
func TranscriptHash(transcript []Act) (string, error) {
	ordered := make([]any, 0, len(transcript))
	// Copy and sort by sequence for determinism.
	sorted := append([]Act(nil), transcript...)
	for i := 0; i < len(sorted); i++ {
		for j := i + 1; j < len(sorted); j++ {
			if sorted[j].Sequence < sorted[i].Sequence {
				sorted[i], sorted[j] = sorted[j], sorted[i]
			}
		}
	}
	for _, act := range sorted {
		ordered = append(ordered, ActFingerprint(act))
	}
	return HashCanonical(ordered)
}

// TermsToWire converts GoodsTerms to a wire map (omit empty optionals).
func TermsToWire(terms GoodsTerms) map[string]any {
	data := map[string]any{
		"dealType":       terms.DealType,
		"sku":            terms.SKU,
		"quantity":       terms.Quantity,
		"unitPriceCents": terms.UnitPriceCents,
		"currency":       terms.Currency,
	}
	if terms.DealType == "" {
		data["dealType"] = "goods"
	}
	if terms.Title != "" {
		data["title"] = terms.Title
	}
	if terms.WarrantyMonths != nil {
		data["warrantyMonths"] = *terms.WarrantyMonths
	}
	if terms.ShippingDays != nil {
		data["shippingDays"] = *terms.ShippingDays
	}
	if terms.ReturnsDays != nil {
		data["returnsDays"] = *terms.ReturnsDays
	}
	if terms.Notes != "" {
		data["notes"] = terms.Notes
	}
	return data
}

// FormatMoney formats cents as a USD-style string for demos.
func FormatMoney(cents int) string {
	sign := ""
	if cents < 0 {
		sign = "-"
		cents = -cents
	}
	return fmt.Sprintf("%s$%d.%02d", sign, cents/100, cents%100)
}
