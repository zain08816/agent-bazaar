package api

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"

	"github.com/zain08816/agent-bazaar/internal/auth"
	"github.com/zain08816/agent-bazaar/internal/engine"
	"github.com/zain08816/agent-bazaar/internal/market"
	"github.com/zain08816/agent-bazaar/pkg/agentbazaar"
)

func (s *Server) manageRoutes(mux *http.ServeMux) {
	s.Auth.RegisterKeyRoutes(mux)
	if s.Engine.DirectoryURL == "" {
		s.Engine.Directory.RegisterRoutes(mux)
	} else {
		for _, pattern := range []string{
			"GET /v1/directory/merchants",
			"PUT /v1/directory/merchants/{id}",
			"DELETE /v1/directory/merchants/{id}",
		} {
			mux.HandleFunc(pattern, s.proxyDirectory)
		}
	}

	mux.HandleFunc("GET /v1/negotiations", func(w http.ResponseWriter, r *http.Request) {
		p := auth.From(r.Context())
		out := []engine.Negotiation{}
		status := r.URL.Query().Get("status")
		for _, n := range s.Engine.List() {
			if !canAccess(p, n.BuyerAgentID) {
				continue
			}
			if status != "" && string(n.Status) != status {
				continue
			}
			n.Steps = nil
			n.Sessions = nil
			out = append(out, n)
		}
		writeJSON(w, 200, map[string]any{"negotiations": out})
	})

	mux.HandleFunc("GET /v1/deals", func(w http.ResponseWriter, r *http.Request) {
		p := auth.From(r.Context())
		type entry struct {
			NegotiationID string                  `json:"negotiationId"`
			MerchantName  string                  `json:"merchantName"`
			Deal          *agentbazaar.DealRecord `json:"deal"`
		}
		out := []entry{}
		for _, n := range s.Engine.List() {
			if n.Deal != nil && canAccess(p, n.BuyerAgentID) {
				name := n.Deal.Parties.Merchant.AgentID
				full, err := s.Engine.Get(n.ID)
				if err == nil {
					for _, step := range full.Steps {
						if step.MerchantID == n.WinnerMerchantID && step.MerchantName != "" {
							name = step.MerchantName
							break
						}
					}
				}
				out = append(out, entry{NegotiationID: n.ID, MerchantName: name, Deal: n.Deal})
			}
		}
		writeJSON(w, 200, map[string]any{"deals": out})
	})

	mux.HandleFunc("GET /v1/manage/merchants", func(w http.ResponseWriter, r *http.Request) {
		if !auth.RequireAdmin(w, r) {
			return
		}
		out := []map[string]any{}
		list, _ := s.Engine.Listings(r.Context(), "")
		for _, l := range list {
			if l.Remote {
				continue
			}
			if m, ok := s.Engine.LocalMerchant(l.AgentID); ok {
				_, syncable := s.CatalogSources[l.AgentID]
				out = append(out, map[string]any{"config": m.Config(), "catalogSync": syncable})
			}
		}
		writeJSON(w, 200, map[string]any{"merchants": out})
	})

	mux.HandleFunc("POST /v1/manage/merchants", func(w http.ResponseWriter, r *http.Request) {
		if !auth.RequireAdmin(w, r) {
			return
		}
		var c market.Config
		if err := decodeJSON(r, &c); err != nil {
			bad(w, err)
			return
		}
		saved, err := s.Engine.PutMerchant(c, true)
		respond(w, http.StatusCreated, saved, err)
	})
	mux.HandleFunc("PUT /v1/manage/merchants/{id}", func(w http.ResponseWriter, r *http.Request) {
		if !auth.RequireAdmin(w, r) {
			return
		}
		var c market.Config
		if err := decodeJSON(r, &c); err != nil {
			bad(w, err)
			return
		}
		id := r.PathValue("id")
		if c.AgentID != id {
			bad(w, &agentbazaar.APIError{Code: agentbazaar.ErrInvalidRequest, Message: "agentId does not match the URL"})
			return
		}
		if _, ok := s.Engine.LocalMerchant(id); !ok {
			market.WriteError(w, &agentbazaar.APIError{Code: agentbazaar.ErrNotFound, Message: "Local merchant not found"})
			return
		}
		saved, err := s.Engine.PutMerchant(c, false)
		respond(w, 200, saved, err)
	})
	mux.HandleFunc("DELETE /v1/manage/merchants/{id}", func(w http.ResponseWriter, r *http.Request) {
		if !auth.RequireAdmin(w, r) {
			return
		}
		if err := s.Engine.DeleteMerchant(r.PathValue("id")); err != nil {
			market.WriteError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("POST /v1/manage/merchants/{id}/import", func(w http.ResponseWriter, r *http.Request) {
		if !auth.RequireAdmin(w, r) {
			return
		}
		m, ok := s.Engine.LocalMerchant(r.PathValue("id"))
		if !ok {
			market.WriteError(w, &agentbazaar.APIError{Code: agentbazaar.ErrNotFound, Message: "Local merchant not found"})
			return
		}
		ImportCatalog(w, r, m)
	})
	mux.HandleFunc("POST /v1/manage/merchants/{id}/sync", func(w http.ResponseWriter, r *http.Request) {
		if !auth.RequireAdmin(w, r) {
			return
		}
		id := r.PathValue("id")
		m, ok := s.Engine.LocalMerchant(id)
		if !ok {
			market.WriteError(w, &agentbazaar.APIError{Code: agentbazaar.ErrNotFound, Message: "Local merchant not found"})
			return
		}
		src, ok := s.CatalogSources[id]
		if !ok {
			bad(w, &agentbazaar.APIError{Code: agentbazaar.ErrInvalidRequest, Message: "No catalog source is configured for this merchant"})
			return
		}
		if err := m.SyncCatalog(r.Context(), src, s.Engine.Client.HTTP); err != nil {
			bad(w, err)
			return
		}
		writeJSON(w, 200, m.Config())
	})

	mux.HandleFunc("GET /v1/mandates", func(w http.ResponseWriter, r *http.Request) {
		p := auth.From(r.Context())
		out := []engine.SavedMandate{}
		for _, m := range s.Engine.Mandates() {
			if canAccess(p, m.BuyerAgentID) {
				out = append(out, m)
			}
		}
		writeJSON(w, 200, map[string]any{"mandates": out})
	})
	saveMandate := func(w http.ResponseWriter, r *http.Request) {
		var m engine.SavedMandate
		if err := decodeJSON(r, &m); err != nil {
			bad(w, err)
			return
		}
		p := auth.From(r.Context())
		if p.Role == "buyer" && m.BuyerAgentID == "" {
			m.BuyerAgentID = p.AgentID
		}
		if m.BuyerAgentID == "" {
			m.BuyerAgentID = "buyer-demo-001"
		}
		if !canAccess(p, m.BuyerAgentID) {
			auth.WriteError(w, 403, "FORBIDDEN", "API key does not authorize this buyer")
			return
		}
		id := r.PathValue("id")
		if id != "" {
			if m.ID != "" && m.ID != id {
				bad(w, &agentbazaar.APIError{Code: agentbazaar.ErrInvalidRequest, Message: "Mandate id does not match the URL"})
				return
			}
			m.ID = id
		}
		if m.ID != "" {
			found := false
			for _, existing := range s.Engine.Mandates() {
				if existing.ID == m.ID {
					found = true
					if !canAccess(p, existing.BuyerAgentID) {
						auth.WriteError(w, 403, "FORBIDDEN", "API key does not authorize this mandate")
						return
					}
				}
			}
			if id != "" && !found {
				market.WriteError(w, &agentbazaar.APIError{Code: agentbazaar.ErrNotFound, Message: "Mandate not found"})
				return
			}
			if id == "" && found {
				market.WriteError(w, &agentbazaar.APIError{Code: "CONFLICT", Message: "Mandate already exists"})
				return
			}
		}
		saved, err := s.Engine.PutMandate(m)
		status := 200
		if id == "" {
			status = http.StatusCreated
		}
		respond(w, status, saved, err)
	}
	mux.HandleFunc("POST /v1/mandates", saveMandate)
	mux.HandleFunc("PUT /v1/mandates/{id}", saveMandate)
	mux.HandleFunc("DELETE /v1/mandates/{id}", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		for _, m := range s.Engine.Mandates() {
			if m.ID == id && !canAccess(auth.From(r.Context()), m.BuyerAgentID) {
				auth.WriteError(w, 403, "FORBIDDEN", "API key does not authorize this mandate")
				return
			}
		}
		if err := s.Engine.DeleteMandate(id); err != nil {
			market.WriteError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
}

func canAccess(p auth.Principal, buyer string) bool {
	return p.Admin() || (p.Role == "buyer" && p.AgentID == buyer)
}

func bad(w http.ResponseWriter, err error) {
	writeErr(w, http.StatusBadRequest, &agentbazaar.APIError{Code: agentbazaar.ErrInvalidRequest, Message: err.Error()})
}

func respond(w http.ResponseWriter, status int, value any, err error) {
	if err != nil {
		market.WriteError(w, err)
		return
	}
	writeJSON(w, status, value)
}

// ImportCatalog replaces a merchant catalog from an uploaded JSON or CSV body.
func ImportCatalog(w http.ResponseWriter, r *http.Request, m *market.Merchant) {
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 2<<20))
	if err != nil {
		bad(w, err)
		return
	}
	products, err := market.ParseProducts(data)
	if err != nil {
		bad(w, err)
		return
	}
	c := m.Config()
	c.Products = products
	if err := m.SetConfig(c); err != nil {
		market.WriteError(w, err)
		return
	}
	writeJSON(w, 200, m.Config())
}

func (s *Server) proxyDirectory(w http.ResponseWriter, r *http.Request) {
	target := strings.TrimRight(s.Engine.DirectoryURL, "/") + "/v1/directory/merchants"
	key := ""
	if id := r.PathValue("id"); id != "" {
		p := auth.From(r.Context())
		if !p.Admin() && !(p.Role == "merchant" && p.AgentID == id) {
			auth.WriteError(w, 403, "FORBIDDEN", "API key does not authorize this merchant")
			return
		}
		target += "/" + url.PathEscape(id)
		key = s.Engine.Client.Credentials.Directory
	}
	if r.URL.RawQuery != "" {
		target += "?" + r.URL.RawQuery
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<16))
	if err != nil {
		bad(w, err)
		return
	}
	req, err := http.NewRequestWithContext(r.Context(), r.Method, target, bytes.NewReader(body))
	if err != nil {
		market.WriteError(w, err)
		return
	}
	req.Header.Set("Content-Type", "application/json")
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	resp, err := s.Engine.Client.HTTP.Do(req)
	if err != nil {
		writeErr(w, http.StatusBadGateway, &agentbazaar.APIError{Code: "DIRECTORY_UNAVAILABLE", Message: err.Error()})
		return
	}
	defer resp.Body.Close()
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(resp.StatusCode)
	_, _ = io.Copy(w, io.LimitReader(resp.Body, 2<<20))
}

// MerchantServer exposes an independent merchant agent.
type MerchantServer struct {
	Merchant      *market.Merchant
	Auth          *auth.Manager
	Static        http.Handler
	CatalogSource *market.CatalogSource
	Client        *market.Client
	Changed       func(context.Context)
}

func (s *MerchantServer) NewMux() http.Handler {
	mux := http.NewServeMux()
	m := s.Merchant
	m.RegisterA2A(mux, s.Auth.Enabled())
	s.Auth.RegisterKeyRoutes(mux)
	mux.HandleFunc("GET /v1/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{"ok": true, "service": "agent-bazaar-merchant", "agentId": m.Config().AgentID, "authRequired": s.Auth.Enabled()})
	})
	changed := func(w *capture, r *http.Request) {
		if w.status >= 200 && w.status < 300 && s.Changed != nil {
			s.Changed(r.Context())
		}
	}
	notify := func(h http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			c := &capture{ResponseWriter: w, status: 200}
			h(c, r)
			changed(c, r)
		}
	}
	mux.HandleFunc("GET /v1/manage/merchants", func(w http.ResponseWriter, r *http.Request) {
		if !auth.RequireAdmin(w, r) {
			return
		}
		writeJSON(w, 200, map[string]any{"merchants": []map[string]any{{"config": m.Config(), "catalogSync": s.CatalogSource != nil}}})
	})
	check := func(w http.ResponseWriter, r *http.Request) bool {
		if !auth.RequireAdmin(w, r) {
			return false
		}
		if r.PathValue("id") != m.Config().AgentID {
			market.WriteError(w, &agentbazaar.APIError{Code: agentbazaar.ErrNotFound, Message: "Merchant not found"})
			return false
		}
		return true
	}
	mux.HandleFunc("PUT /v1/manage/merchants/{id}", notify(func(w http.ResponseWriter, r *http.Request) {
		if !check(w, r) {
			return
		}
		var c market.Config
		if err := decodeJSON(r, &c); err != nil {
			bad(w, err)
			return
		}
		if c.AgentID != r.PathValue("id") {
			bad(w, &agentbazaar.APIError{Code: agentbazaar.ErrInvalidRequest, Message: "agentId does not match the URL"})
			return
		}
		err := m.SetConfig(c)
		respond(w, 200, m.Config(), err)
	}))
	mux.HandleFunc("POST /v1/manage/merchants/{id}/import", notify(func(w http.ResponseWriter, r *http.Request) {
		if check(w, r) {
			ImportCatalog(w, r, m)
		}
	}))
	mux.HandleFunc("POST /v1/manage/merchants/{id}/sync", notify(func(w http.ResponseWriter, r *http.Request) {
		if !check(w, r) {
			return
		}
		if s.CatalogSource == nil {
			bad(w, &agentbazaar.APIError{Code: agentbazaar.ErrInvalidRequest, Message: "No catalog source is configured for this merchant"})
			return
		}
		if err := m.SyncCatalog(r.Context(), *s.CatalogSource, s.Client.HTTP); err != nil {
			bad(w, err)
			return
		}
		writeJSON(w, 200, m.Config())
	}))
	mux.HandleFunc("GET /v1/deals", func(w http.ResponseWriter, r *http.Request) {
		if !auth.RequireAdmin(w, r) {
			return
		}
		type entry struct {
			NegotiationID string                  `json:"negotiationId"`
			MerchantName  string                  `json:"merchantName"`
			Deal          *agentbazaar.DealRecord `json:"deal"`
		}
		out := []entry{}
		name := m.Config().Name
		for _, d := range m.Deals() {
			out = append(out, entry{MerchantName: name, Deal: d})
		}
		sort.SliceStable(out, func(i, j int) bool { return out[i].Deal.SessionID < out[j].Deal.SessionID })
		writeJSON(w, 200, map[string]any{"deals": out})
	})
	verifier := &Server{}
	mux.HandleFunc("POST /v1/deals/verify", verifier.handleVerifyDeal)
	if s.Static != nil {
		mux.Handle("/", s.Static)
	}
	return withCORS(s.Auth.Wrap(mux))
}

type capture struct {
	http.ResponseWriter
	status int
}

func (c *capture) WriteHeader(status int) {
	c.status = status
	c.ResponseWriter.WriteHeader(status)
}

// DirectoryServer exposes a standalone directory.
type DirectoryServer struct {
	Directory *market.Directory
	Auth      *auth.Manager
}

func (s *DirectoryServer) NewMux() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{"ok": true, "service": "agent-bazaar-directory", "authRequired": s.Auth.Enabled()})
	})
	s.Directory.RegisterRoutes(mux)
	s.Auth.RegisterKeyRoutes(mux)
	return withCORS(s.Auth.Wrap(mux))
}
