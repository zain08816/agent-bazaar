// Package auth authenticates API requests with API keys.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/zain08816/agent-bazaar/internal/store"
)

type Principal struct {
	Role    string `json:"role"`
	AgentID string `json:"agentId,omitempty"`
}

func (p Principal) Admin() bool { return p.Role == "admin" }

// Key describes an issued API key. The secret itself is returned only once.
type Key struct {
	ID        string    `json:"id"`
	Role      string    `json:"role"`
	AgentID   string    `json:"agentId"`
	CreatedAt time.Time `json:"createdAt"`
	Hash      string    `json:"hash"`
}

type Manager struct {
	mu      sync.RWMutex
	admin   string
	db      store.Store
	keys    map[string]Key
	enabled bool
}

func hash(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:])
}

func equal(a, b string) bool {
	x, y := sha256.Sum256([]byte(a)), sha256.Sum256([]byte(b))
	return subtle.ConstantTimeCompare(x[:], y[:]) == 1
}

func Secret() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return "ab_" + base64.RawURLEncoding.EncodeToString(b)
}

// New creates a manager. An empty admin key disables authentication for local use.
func New(admin string, db store.Store) (*Manager, error) {
	if admin != "" && len(admin) < 16 {
		return nil, fmt.Errorf("API key must contain at least 16 characters")
	}
	m := &Manager{admin: admin, db: db, enabled: admin != "", keys: map[string]Key{}}
	if db != nil {
		keys, err := store.ReadAll[Key](db, "api_keys")
		if err != nil {
			return nil, err
		}
		m.keys = keys
	}
	return m, nil
}

func (m *Manager) Enabled() bool { return m != nil && m.enabled }

func (m *Manager) Issue(role, agentID string) (Key, string, error) {
	if !m.Enabled() {
		return Key{}, "", fmt.Errorf("set AGENT_BAZAAR_API_KEY to enable authentication")
	}
	if role != "buyer" && role != "merchant" {
		return Key{}, "", fmt.Errorf("role must be buyer or merchant")
	}
	if agentID == "" {
		return Key{}, "", fmt.Errorf("agentId is required")
	}
	secret := Secret()
	idBytes := make([]byte, 8)
	if _, err := rand.Read(idBytes); err != nil {
		return Key{}, "", err
	}
	k := Key{ID: "key_" + hex.EncodeToString(idBytes), Role: role, AgentID: agentID, CreatedAt: time.Now().UTC(), Hash: hash(secret)}
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.db.Put(store.Entry{Collection: "api_keys", ID: k.ID, Value: k}); err != nil {
		return Key{}, "", err
	}
	m.keys[k.ID] = k
	k.Hash = ""
	return k, secret, nil
}

func (m *Manager) List() []Key {
	out := []Key{}
	if m == nil {
		return out
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, k := range m.keys {
		k.Hash = ""
		out = append(out, k)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func (m *Manager) Revoke(id string) error {
	if !m.Enabled() {
		return fmt.Errorf("authentication is disabled")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.keys[id]; !ok {
		return fmt.Errorf("API key not found")
	}
	if err := m.db.Put(store.Entry{Collection: "api_keys", ID: id, Delete: true}); err != nil {
		return err
	}
	delete(m.keys, id)
	return nil
}

func Token(r *http.Request) string {
	if h := r.Header.Get("Authorization"); h != "" {
		scheme, value, ok := strings.Cut(h, " ")
		if ok && strings.EqualFold(scheme, "Bearer") {
			return strings.TrimSpace(value)
		}
		return ""
	}
	return r.Header.Get("X-API-Key")
}

func (m *Manager) Authenticate(r *http.Request) (Principal, bool) {
	if !m.Enabled() {
		return Principal{Role: "admin"}, true
	}
	token := Token(r)
	if token == "" {
		return Principal{}, false
	}
	if equal(token, m.admin) {
		return Principal{Role: "admin"}, true
	}
	h := hash(token)
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, k := range m.keys {
		if subtle.ConstantTimeCompare([]byte(h), []byte(k.Hash)) == 1 {
			return Principal{Role: k.Role, AgentID: k.AgentID}, true
		}
	}
	return Principal{}, false
}

type contextKey struct{}

func From(ctx context.Context) Principal {
	if p, ok := ctx.Value(contextKey{}).(Principal); ok {
		return p
	}
	return Principal{}
}

func With(ctx context.Context, p Principal) context.Context {
	return context.WithValue(ctx, contextKey{}, p)
}

func WriteError(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if status == http.StatusUnauthorized {
		w.Header().Set("WWW-Authenticate", "Bearer")
	}
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]string{"code": code, "message": message}})
}

// Public reports whether a request exposes only public information.
func Public(r *http.Request) bool {
	if r.Method == http.MethodOptions {
		return true
	}
	path := r.URL.Path
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		switch path {
		case "/v1/health", "/v1/merchants", "/v1/directory/merchants", "/v1/catalog", "/.well-known/agent-card.json":
			return true
		}
		if !strings.HasPrefix(path, "/v1/") && path != "/a2a" && !strings.HasPrefix(path, "/a2a/") {
			return true // web application assets
		}
	}
	return false
}

func (m *Manager) Wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, ok := m.Authenticate(r)
		if !ok {
			if Public(r) {
				next.ServeHTTP(w, r)
				return
			}
			WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "A valid API key is required")
			return
		}
		next.ServeHTTP(w, r.WithContext(With(r.Context(), p)))
	})
}

// RegisterKeyRoutes adds administrator endpoints for managing API keys.
func (m *Manager) RegisterKeyRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /v1/keys", func(w http.ResponseWriter, r *http.Request) {
		if !RequireAdmin(w, r) {
			return
		}
		write(w, http.StatusOK, map[string]any{"keys": m.List(), "enabled": m.Enabled()})
	})
	mux.HandleFunc("POST /v1/keys", func(w http.ResponseWriter, r *http.Request) {
		if !RequireAdmin(w, r) {
			return
		}
		if m == nil {
			WriteError(w, 400, "INVALID_REQUEST", "Authentication is disabled")
			return
		}
		var body struct {
			Role    string `json:"role"`
			AgentID string `json:"agentId"`
		}
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&body); err != nil {
			WriteError(w, 400, "INVALID_REQUEST", err.Error())
			return
		}
		k, secret, err := m.Issue(body.Role, body.AgentID)
		if err != nil {
			WriteError(w, 400, "INVALID_REQUEST", err.Error())
			return
		}
		write(w, http.StatusCreated, map[string]any{"key": k, "secret": secret})
	})
	mux.HandleFunc("DELETE /v1/keys/{id}", func(w http.ResponseWriter, r *http.Request) {
		if !RequireAdmin(w, r) {
			return
		}
		if err := m.Revoke(r.PathValue("id")); err != nil {
			WriteError(w, 404, "NOT_FOUND", err.Error())
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("GET /v1/auth", func(w http.ResponseWriter, r *http.Request) {
		write(w, http.StatusOK, map[string]any{"enabled": m.Enabled(), "principal": From(r.Context())})
	})
}

func RequireAdmin(w http.ResponseWriter, r *http.Request) bool {
	if From(r.Context()).Admin() {
		return true
	}
	WriteError(w, http.StatusForbidden, "FORBIDDEN", "Administrator access is required")
	return false
}

func write(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// AddBootstrap adds a key supplied by the service configuration.
// Bootstrap keys are not written to the database.
func (m *Manager) AddBootstrap(role, agentID, secret string) error {
	if !m.Enabled() {
		return fmt.Errorf("bootstrap agent keys require an administrator API key")
	}
	if role != "buyer" && role != "merchant" && role != "buyer-gateway" {
		return fmt.Errorf("bootstrap key role must be buyer, buyer-gateway, or merchant")
	}
	if agentID == "" || len(secret) < 16 {
		return fmt.Errorf("bootstrap keys require an agentId and a secret of at least 16 characters")
	}
	id := "bootstrap_" + role + "_" + agentID
	m.mu.Lock()
	defer m.mu.Unlock()
	m.keys[id] = Key{ID: id, Role: role, AgentID: agentID, CreatedAt: time.Now().UTC(), Hash: hash(secret)}
	return nil
}
