// Package api exposes the Agent Pay REST JSON HTTP API.
package api

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/zain08816/agent-bazaar/internal/engine"
	"github.com/zain08816/agent-bazaar/internal/merchants"
	"github.com/zain08816/agent-bazaar/pkg/agentpay"
)

// Server wires HTTP routes to the negotiation engine.
type Server struct {
	Engine *engine.Engine
	Static http.Handler // optional SPA / dist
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
	mux.HandleFunc("POST /v1/receipts/verify", s.handleVerifyReceipt)

	if s.Static != nil {
		mux.Handle("/", s.Static)
	} else {
		mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, http.StatusOK, map[string]any{
				"name":    "Agent Pay",
				"message": "API is up. Point apps/web at this server or build the SPA and pass -static.",
				"docs":    "/v1/health",
			})
		})
	}

	return withCORS(mux)
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"service": "agentpay",
		"time":    time.Now().UTC().Format(time.RFC3339),
	})
}

func (s *Server) handleScenarios(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"scenarios": engine.Scenarios(time.Now().UTC()),
	})
}

func (s *Server) handleMerchants(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"merchants": merchants.Default(),
	})
}

func (s *Server) handleCreateNegotiation(w http.ResponseWriter, r *http.Request) {
	var req engine.CreateRequest
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, &agentpay.APIError{Code: agentpay.ErrInvalidRequest, Message: err.Error()})
		return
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
	Receipt *agentpay.Receipt `json:"receipt"`
}

func (s *Server) handleVerifyReceipt(w http.ResponseWriter, r *http.Request) {
	var req verifyRequest
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, &agentpay.APIError{Code: agentpay.ErrInvalidRequest, Message: err.Error()})
		return
	}
	if req.Receipt == nil {
		writeErr(w, http.StatusBadRequest, &agentpay.APIError{Code: agentpay.ErrInvalidRequest, Message: "receipt is required"})
		return
	}
	ok, computed, err := agentpay.VerifyReceipt(req.Receipt)
	if err != nil {
		writeEngineErr(w, err)
		return
	}
	now := time.Now().UTC()
	writeJSON(w, http.StatusOK, map[string]any{
		"valid":         ok,
		"receiptHash":   req.Receipt.ReceiptHash,
		"computedHash":  computed,
		"verifiedAt":    now.Format(time.RFC3339),
	})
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

func writeErr(w http.ResponseWriter, status int, err *agentpay.APIError) {
	writeJSON(w, status, map[string]any{"error": err})
}

func writeEngineErr(w http.ResponseWriter, err error) {
	if apiErr, ok := err.(*agentpay.APIError); ok {
		status := http.StatusBadRequest
		switch apiErr.Code {
		case agentpay.ErrNotFound:
			status = http.StatusNotFound
		case agentpay.ErrIdempotencyConflict:
			status = http.StatusConflict
		case agentpay.ErrMandateExceeded, agentpay.ErrMandateExpired, agentpay.ErrAgentUnregistered, agentpay.ErrDeclined:
			status = http.StatusUnprocessableEntity
		}
		writeErr(w, status, apiErr)
		return
	}
	writeErr(w, http.StatusInternalServerError, &agentpay.APIError{Code: "INTERNAL", Message: err.Error()})
}

func withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin == "" || strings.HasPrefix(origin, "http://localhost") || strings.HasPrefix(origin, "http://127.0.0.1") {
			if origin == "" {
				w.Header().Set("Access-Control-Allow-Origin", "*")
			} else {
				w.Header().Set("Access-Control-Allow-Origin", origin)
			}
		}
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Idempotency-Key")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}
