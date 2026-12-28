// Package api exposes the Agent Bazaar REST JSON HTTP API.
package api

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/zain08816/agent-bazaar/internal/auth"
	"github.com/zain08816/agent-bazaar/internal/engine"
	"github.com/zain08816/agent-bazaar/internal/market"
	"github.com/zain08816/agent-bazaar/pkg/agentbazaar"
)

// Server wires HTTP routes to the negotiation engine.
type Server struct {
	Engine         *engine.Engine
	Static         http.Handler // optional SPA / dist
	Auth           *auth.Manager
	CatalogSources map[string]market.CatalogSource
}

// NewMux returns an http.Handler with /v1 routes and optional static SPA.
func (s *Server) NewMux() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/health", s.handleHealth)
	mux.HandleFunc("GET /v1/scenarios", s.handleScenarios)
	mux.HandleFunc("GET /v1/merchants", s.handleMerchants)
	mux.HandleFunc("POST /v1/negotiations", s.handleCreateNegotiation)
	mux.HandleFunc("GET /v1/negotiations/{id}", s.handleGetNegotiation)
	mux.HandleFunc("POST /v1/negotiations/{id}/step", s.handleStep)
	mux.HandleFunc("POST /v1/negotiations/{id}/run", s.handleRun)
	mux.HandleFunc("POST /v1/negotiations/{id}/approve", s.handleApprove)
	mux.HandleFunc("POST /v1/negotiations/{id}/decline", s.handleDecline)
	mux.HandleFunc("POST /v1/deals/verify", s.handleVerifyDeal)
	s.manageRoutes(mux)

	if s.Static != nil {
		mux.Handle("/", s.Static)
	} else {
		mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, http.StatusOK, map[string]any{
				"name":    "Agent Bazaar",
				"message": "Agent Bazaar negotiation API",
				"docs":    "/v1/health",
			})
		})
	}

	return withCORS(s.Auth.Wrap(s.authorize(mux)))
}

// authorize restricts buyer and merchant keys to their own resources.
func (s *Server) authorize(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := auth.From(r.Context())
		if p.Role == "" || p.Admin() {
			next.ServeHTTP(w, r)
			return
		}
		path := r.URL.Path
		if strings.HasPrefix(path, "/v1/negotiations/") {
			id := strings.Split(strings.TrimPrefix(path, "/v1/negotiations/"), "/")[0]
			n, err := s.Engine.Get(id)
			if err != nil || !canAccess(p, n.BuyerAgentID) {
				writeErr(w, http.StatusNotFound, &agentbazaar.APIError{Code: agentbazaar.ErrNotFound, Message: "Negotiation not found"})
				return
			}
		}
		if p.Role == "merchant" && (path == "/v1/negotiations" || path == "/v1/mandates" || path == "/v1/deals") {
			auth.WriteError(w, http.StatusForbidden, "FORBIDDEN", "Merchant API key cannot access buyer resources")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":           true,
		"service":      "agent-bazaar",
		"time":         time.Now().UTC().Format(time.RFC3339),
		"authRequired": s.Auth.Enabled(),
	})
}

func (s *Server) handleScenarios(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"scenarios": engine.Scenarios(time.Now().UTC()),
	})
}

func (s *Server) handleMerchants(w http.ResponseWriter, r *http.Request) {
	list, err := s.Engine.Listings(r.Context(), r.URL.Query().Get("sku"))
	result := market.Filter(list, r.URL.Query().Get("sku"), r.URL.Query().Get("q"))
	body := map[string]any{"merchants": result}
	if err != nil {
		body["warning"] = "The external directory is unavailable"
	}
	writeJSON(w, http.StatusOK, body)
}

func (s *Server) handleCreateNegotiation(w http.ResponseWriter, r *http.Request) {
	var req engine.CreateRequest
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, &agentbazaar.APIError{Code: agentbazaar.ErrInvalidRequest, Message: err.Error()})
		return
	}
	p := auth.From(r.Context())
	if !p.Admin() {
		if p.Role != "buyer" {
			auth.WriteError(w, http.StatusForbidden, "FORBIDDEN", "Buyer access is required")
			return
		}
		if req.BuyerAgentID != "" && req.BuyerAgentID != p.AgentID {
			auth.WriteError(w, http.StatusForbidden, "FORBIDDEN", "API key does not authorize this buyer")
			return
		}
		req.BuyerAgentID = p.AgentID
		if req.MandateID != "" {
			for _, m := range s.Engine.Mandates() {
				if m.ID == req.MandateID && !canAccess(p, m.BuyerAgentID) {
					auth.WriteError(w, http.StatusForbidden, "FORBIDDEN", "API key does not authorize this mandate")
					return
				}
			}
		}
	}
	n, err := s.Engine.Create(req)
	if err != nil {
		writeEngineErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, n)
}

func (s *Server) handleGetNegotiation(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	n, err := s.Engine.Get(id)
	if err != nil {
		writeEngineErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, n)
}

func (s *Server) handleStep(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	n, err := s.Engine.Step(id)
	if err != nil {
		writeEngineErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, n)
}

func (s *Server) handleRun(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	n, err := s.Engine.RunToPause(id)
	if err != nil {
		writeEngineErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, n)
}

func (s *Server) handleApprove(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	n, err := s.Engine.Approve(id)
	if err != nil {
		writeEngineErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, n)
}

func (s *Server) handleDecline(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	n, err := s.Engine.Decline(id)
	if err != nil {
		writeEngineErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, n)
}

type verifyRequest struct {
	Deal              *agentbazaar.DealRecord `json:"deal"`
	RequireSignatures bool                    `json:"requireSignatures,omitempty"`
}

func (s *Server) handleVerifyDeal(w http.ResponseWriter, r *http.Request) {
	var req verifyRequest
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, &agentbazaar.APIError{Code: agentbazaar.ErrInvalidRequest, Message: err.Error()})
		return
	}
	if req.Deal == nil {
		writeErr(w, http.StatusBadRequest, &agentbazaar.APIError{Code: agentbazaar.ErrInvalidRequest, Message: "deal is required"})
		return
	}
	ok, computed, err := agentbazaar.VerifyDealRecord(req.Deal)
	if err != nil {
		writeEngineErr(w, err)
		return
	}
	sigErr := agentbazaar.VerifySignatures(req.Deal)
	signed := sigErr == nil
	if len(req.Deal.Signatures) > 0 || req.RequireSignatures {
		ok = ok && signed
	}
	body := map[string]any{
		"valid":           ok,
		"signaturesValid": signed,
		"recordHash":      req.Deal.RecordHash,
		"computedHash":    computed,
		"verifiedAt":      time.Now().UTC().Format(time.RFC3339),
	}
	if sigErr != nil && (len(req.Deal.Signatures) > 0 || req.RequireSignatures) {
		body["signatureError"] = sigErr.Error()
	}
	if s.Engine != nil && signed {
		// Compare signature keys with the identities known to this server.
		list, _ := s.Engine.Listings(r.Context(), "")
		for _, l := range list {
			if l.AgentID == req.Deal.Parties.Merchant.AgentID {
				if err := agentbazaar.VerifySignature(req.Deal, agentbazaar.PartyMerchant, l.PublicKey); err != nil {
					body["valid"] = false
					body["signaturesValid"] = false
					body["signatureError"] = err.Error()
				}
			}
		}
	}
	writeJSON(w, http.StatusOK, body)
}

func decodeJSON(r *http.Request, dst any) error {
	defer r.Body.Close()
	dec := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

func writeErr(w http.ResponseWriter, status int, err *agentbazaar.APIError) {
	writeJSON(w, status, map[string]any{"error": err})
}

func writeEngineErr(w http.ResponseWriter, err error) {
	if apiErr, ok := err.(*agentbazaar.APIError); ok {
		status := http.StatusBadRequest
		switch apiErr.Code {
		case agentbazaar.ErrNotFound:
			status = http.StatusNotFound
		case agentbazaar.ErrIdempotencyConflict, "CONFLICT":
			status = http.StatusConflict
		case "STORAGE_ERROR":
			status = http.StatusInternalServerError
		case agentbazaar.ErrMandateExceeded, agentbazaar.ErrMandateExpired, agentbazaar.ErrAgentUnregistered, agentbazaar.ErrDeclined:
			status = http.StatusUnprocessableEntity
		}
		writeErr(w, status, apiErr)
		return
	}
	writeErr(w, http.StatusInternalServerError, &agentbazaar.APIError{Code: "INTERNAL", Message: err.Error()})
}

func withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin != "" {
			w.Header().Add("Vary", "Origin")
			u, err := url.Parse(origin)
			if err == nil && u.Scheme == "http" && (u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1") && u.User == nil && u.Path == "" && u.RawQuery == "" && u.Fragment == "" {
				w.Header().Set("Access-Control-Allow-Origin", origin)
			}
		}
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Idempotency-Key, Authorization, X-API-Key, A2A-Version, A2A-Extensions")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}
