package agentbazaar

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/zain08816/agent-bazaar/schemas"
)

const (
	SchemaPrefix    = "urn:agent-bazaar:negotiation:v1:"
	DefaultOfferTTL = time.Hour
	ErrOfferExpired = "OFFER_EXPIRED"
)

var loadSchemas = sync.OnceValues(func() (map[string]map[string]any, error) {
	result := map[string]map[string]any{}
	entries, err := schemas.Negotiation.ReadDir("negotiation/v1")
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		data, err := schemas.Negotiation.ReadFile("negotiation/v1/" + entry.Name())
		if err != nil {
			return nil, err
		}
		var schema map[string]any
		if err := json.Unmarshal(data, &schema); err != nil {
			return nil, err
		}
		id, _ := schema["$id"].(string)
		result[id] = schema
	}
	return result, nil
})

// ValidateSchema validates a JSON value against a named negotiation schema.
func ValidateSchema(name string, data []byte) error {
	all, err := loadSchemas()
	if err != nil {
		return err
	}
	schema, ok := all[SchemaPrefix+name]
	if !ok {
		return fmt.Errorf("unknown schema %q", name)
	}
	var value any
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	if err := dec.Decode(&value); err != nil {
		return err
	}
	if err := dec.Decode(new(any)); err != io.EOF {
		return fmt.Errorf("unexpected data after JSON value")
	}
	return validateValue(schema, value, "$", all)
}

func equalJSON(a, b any) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return bytes.Equal(x, y)
}

func number(v any) (float64, bool) {
	switch n := v.(type) {
	case json.Number:
		f, err := n.Float64()
		return f, err == nil
	case float64:
		return n, true
	}
	return 0, false
}

func matchesType(t string, v any) bool {
	switch t {
	case "object":
		_, ok := v.(map[string]any)
		return ok
	case "array":
		_, ok := v.([]any)
		return ok
	case "string":
		_, ok := v.(string)
		return ok
	case "boolean":
		_, ok := v.(bool)
		return ok
	case "null":
		return v == nil
	case "number":
		_, ok := number(v)
		return ok
	case "integer":
		n, ok := number(v)
		return ok && !math.IsInf(n, 0) && n == math.Trunc(n)
	}
	return false
}

func validateValue(s map[string]any, v any, path string, all map[string]map[string]any) error {
	fail := func(format string, args ...any) error {
		return fmt.Errorf("%s: %s", path, fmt.Sprintf(format, args...))
	}
	if ref, ok := s["$ref"].(string); ok {
		target, ok := all[ref]
		if !ok {
			return fail("unknown schema reference %s", ref)
		}
		if err := validateValue(target, v, path, all); err != nil {
			return err
		}
	}
	if t, ok := s["type"]; ok {
		matched := false
		switch types := t.(type) {
		case string:
			matched = matchesType(types, v)
		case []any:
			for _, item := range types {
				if name, ok := item.(string); ok && matchesType(name, v) {
					matched = true
				}
			}
		}
		if !matched {
			return fail("expected %v", t)
		}
	}
	if c, ok := s["const"]; ok && !equalJSON(c, v) {
		return fail("expected %v", c)
	}
	if values, ok := s["enum"].([]any); ok {
		matched := false
		for _, item := range values {
			if equalJSON(item, v) {
				matched = true
			}
		}
		if !matched {
			return fail("value is not allowed")
		}
	}
	if alternatives, ok := s["anyOf"].([]any); ok {
		matched := false
		for _, item := range alternatives {
			if sub, ok := item.(map[string]any); ok && validateValue(sub, v, path, all) == nil {
				matched = true
				break
			}
		}
		if !matched {
			return fail("value does not match any allowed form")
		}
	}
	switch value := v.(type) {
	case map[string]any:
		if required, ok := s["required"].([]any); ok {
			for _, r := range required {
				key := r.(string)
				if _, exists := value[key]; !exists {
					return fail("missing required field %s", key)
				}
			}
		}
		props, _ := s["properties"].(map[string]any)
		keys := make([]string, 0, len(value))
		for key := range value {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			if sub, ok := props[key].(map[string]any); ok {
				if err := validateValue(sub, value[key], path+"."+key, all); err != nil {
					return err
				}
			} else if allowed, ok := s["additionalProperties"].(bool); ok && !allowed {
				return fail("unknown field %s", key)
			}
		}
	case []any:
		if sub, ok := s["items"].(map[string]any); ok {
			for i, item := range value {
				if err := validateValue(sub, item, fmt.Sprintf("%s[%d]", path, i), all); err != nil {
					return err
				}
			}
		}
	case string:
		if min, ok := number(s["minLength"]); ok && float64(utf8.RuneCountInString(value)) < min {
			return fail("string is too short")
		}
		if pattern, ok := s["pattern"].(string); ok {
			re, err := regexp.Compile(pattern)
			if err != nil {
				return err
			}
			if !re.MatchString(value) {
				return fail("value does not match %s", pattern)
			}
		}
		if s["format"] == "date-time" {
			if _, err := time.Parse(time.RFC3339Nano, value); err != nil {
				return fail("expected an RFC 3339 timestamp")
			}
		}
	case json.Number, float64:
		n, _ := number(value)
		if min, ok := number(s["minimum"]); ok && n < min {
			return fail("must be at least %v", min)
		}
		if max, ok := number(s["maximum"]); ok && n > max {
			return fail("must be at most %v", max)
		}
	}
	return nil
}

type wireAct struct {
	Schema    string         `json:"schema"`
	ActID     string         `json:"actId"`
	SessionID string         `json:"sessionId"`
	InReplyTo *string        `json:"inReplyTo"`
	Round     int            `json:"round"`
	Sequence  int            `json:"sequence"`
	Timestamp string         `json:"timestamp"`
	ExpiresAt *string        `json:"expiresAt,omitempty"`
	Sender    Party          `json:"sender"`
	Payload   map[string]any `json:"payload"`
}

func formatTime(t time.Time) string {
	return t.UTC().Format(time.RFC3339Nano)
}

// Stamp adds a timestamp and, for offers, an expiration time.
func (a *Act) Stamp(now time.Time, ttl time.Duration) {
	if ttl <= 0 {
		ttl = DefaultOfferTTL
	}
	a.Timestamp = formatTime(now)
	if a.Kind == ActOffer || a.Kind == ActCounteroffer {
		a.ExpiresAt = formatTime(now.Add(ttl))
	}
}

// MarshalJSON encodes an act using the shared negotiation envelope.
func (a Act) MarshalJSON() ([]byte, error) {
	payload := map[string]any{}
	if a.Terms != nil {
		payload["terms"] = TermsToWire(*a.Terms)
	}
	if a.Commentary != "" {
		payload["commentary"] = a.Commentary
	}
	w := wireAct{
		Schema:    SchemaPrefix + string(a.Kind),
		ActID:     a.ActID,
		SessionID: a.SessionID,
		InReplyTo: a.InReplyTo,
		Round:     a.Round,
		Sequence:  a.Sequence,
		Timestamp: a.Timestamp,
		Sender:    a.Sender,
		Payload:   payload,
	}
	if a.ExpiresAt != "" {
		exp := a.ExpiresAt
		w.ExpiresAt = &exp
	}
	return json.Marshal(w)
}

// UnmarshalJSON reads the shared negotiation envelope.
// It also reads the flat representation used by earlier Go versions.
func (a *Act) UnmarshalJSON(data []byte) error {
	type plain Act
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	if _, ok := fields["schema"]; !ok {
		var p plain
		if err := json.Unmarshal(data, &p); err != nil {
			return err
		}
		*a = Act(p)
		return nil
	}
	var w wireAct
	if err := json.Unmarshal(data, &w); err != nil {
		return err
	}
	if !strings.HasPrefix(w.Schema, SchemaPrefix) {
		return fmt.Errorf("unknown act schema %q", w.Schema)
	}
	out := Act{
		Kind:      ActKind(strings.TrimPrefix(w.Schema, SchemaPrefix)),
		ActID:     w.ActID,
		SessionID: w.SessionID,
		Round:     w.Round,
		Sequence:  w.Sequence,
		Sender:    w.Sender,
		InReplyTo: w.InReplyTo,
		Timestamp: w.Timestamp,
	}
	if w.ExpiresAt != nil {
		out.ExpiresAt = *w.ExpiresAt
	}
	if raw, ok := w.Payload["terms"]; ok {
		b, err := json.Marshal(raw)
		if err != nil {
			return err
		}
		var terms GoodsTerms
		if err := json.Unmarshal(b, &terms); err != nil {
			return err
		}
		out.Terms = &terms
	}
	if c, ok := w.Payload["commentary"].(string); ok {
		out.Commentary = c
	} else if reason, ok := w.Payload["reason"].(string); ok {
		out.Commentary = reason
	}
	*a = out
	return nil
}

// ParseAct validates an incoming negotiation message against its JSON Schema.
func ParseAct(data []byte) (Act, error) {
	var head struct {
		Schema string `json:"schema"`
	}
	if err := json.Unmarshal(data, &head); err != nil {
		return Act{}, &APIError{Code: ErrInvalidAct, Message: err.Error()}
	}
	kind := strings.TrimPrefix(head.Schema, SchemaPrefix)
	if kind == head.Schema {
		return Act{}, &APIError{Code: ErrInvalidAct, Message: "Unknown negotiation schema"}
	}
	name := kind
	switch ActKind(kind) {
	case ActOffer, ActCounteroffer:
		name = "offer"
	case ActAccept, ActReject, ActWithdraw:
	default:
		return Act{}, &APIError{Code: ErrUnknownAct, Message: "Unknown act type"}
	}
	if err := ValidateSchema(name, data); err != nil {
		return Act{}, &APIError{Code: ErrInvalidAct, Message: err.Error()}
	}
	var a Act
	if err := json.Unmarshal(data, &a); err != nil {
		return Act{}, &APIError{Code: ErrInvalidAct, Message: err.Error()}
	}
	if a.ExpiresAt != "" {
		ts, _ := time.Parse(time.RFC3339Nano, a.Timestamp)
		exp, _ := time.Parse(time.RFC3339Nano, a.ExpiresAt)
		if !exp.After(ts) {
			return Act{}, &APIError{Code: ErrInvalidAct, Message: "expiresAt must be after timestamp"}
		}
	}
	return a, nil
}

// Expired reports whether the latest offer in the session has expired.
func (s *NegotiationSession) Expired(now time.Time) bool {
	if s.State != StateNegotiating {
		return false
	}
	for i := len(s.Transcript) - 1; i >= 0; i-- {
		a := s.Transcript[i]
		if a.Kind == ActOffer || a.Kind == ActCounteroffer {
			if a.ExpiresAt == "" {
				return false
			}
			exp, err := time.Parse(time.RFC3339Nano, a.ExpiresAt)
			return err != nil || !now.Before(exp)
		}
	}
	return false
}

// ApplyAt applies an act and enforces offer expiration at the given time.
func (s *NegotiationSession) ApplyAt(act Act, now time.Time) error {
	if act.Kind != ActWithdraw {
		if s.Expired(now) {
			return &APIError{Code: ErrOfferExpired, Message: "The current offer has expired"}
		}
		if act.ExpiresAt != "" {
			exp, err := time.Parse(time.RFC3339Nano, act.ExpiresAt)
			if err != nil {
				return &APIError{Code: ErrInvalidAct, Message: "Invalid expiresAt"}
			}
			if !now.Before(exp) {
				return &APIError{Code: ErrOfferExpired, Message: "The message has expired"}
			}
		}
	}
	return s.Apply(act)
}
