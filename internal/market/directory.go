package market

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"

	"github.com/zain08816/agent-bazaar/internal/auth"
	"github.com/zain08816/agent-bazaar/internal/store"
	"github.com/zain08816/agent-bazaar/pkg/agentbazaar"
)

// Directory stores registered independent merchants.
type Directory struct {
	mu      sync.RWMutex
	db      store.Store
	entries map[string]Listing
	Client  *Client
}

func NewDirectory(db store.Store, client *Client) (*Directory, error) {
	entries, err := store.ReadAll[Listing](db, "directory")
	if err != nil {
		return nil, err
	}
	return &Directory{db: db, entries: entries, Client: client}, nil
}

func (d *Directory) Register(ctx context.Context, id, endpoint string) (Listing, error) {
	l, err := d.Client.Discover(ctx, endpoint)
	if err != nil {
		return Listing{}, invalid("could not read merchant: %v", err)
	}
	if id != "" && l.AgentID != id {
		return Listing{}, invalid("merchant agentId is %s, expected %s", l.AgentID, id)
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if old, ok := d.entries[l.AgentID]; ok && old.PublicKey != l.PublicKey {
		return Listing{}, &agentbazaar.APIError{
			Code: "CONFLICT", Message: "Merchant signing key changed; remove the existing registration before registering a new key",
		}
	}
	if err := d.db.Put(store.Entry{Collection: "directory", ID: l.AgentID, Value: l}); err != nil {
		return Listing{}, err
	}
	d.entries[l.AgentID] = store.Clone(l)
	return l, nil
}

func (d *Directory) Remove(id string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if _, ok := d.entries[id]; !ok {
		return &agentbazaar.APIError{Code: agentbazaar.ErrNotFound, Message: "Merchant is not registered"}
	}
	if err := d.db.Put(store.Entry{Collection: "directory", ID: id, Delete: true}); err != nil {
		return err
	}
	delete(d.entries, id)
	return nil
}

func (d *Directory) Get(id string) (Listing, bool) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	l, ok := d.entries[id]
	return store.Clone(l), ok
}

func (d *Directory) List() []Listing {
	d.mu.RLock()
	defer d.mu.RUnlock()
	out := make([]Listing, 0, len(d.entries))
	for _, l := range d.entries {
		out = append(out, store.Clone(l))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].AgentID < out[j].AgentID })
	return out
}

// Filter selects merchants and products matching a SKU and search query.
func Filter(list []Listing, sku, query string) []Listing {
	query = strings.ToLower(strings.TrimSpace(query))
	out := []Listing{}
	for _, l := range list {
		if sku == "" && query == "" {
			out = append(out, l)
			continue
		}
		products := []PublicProduct{}
		for _, p := range l.Catalog {
			if sku != "" && p.SKU != sku {
				continue
			}
			text := strings.ToLower(strings.Join([]string{l.Name, l.AgentID, p.SKU, p.Title, p.Category, strings.Join(p.Tags, " ")}, " "))
			if query != "" && !strings.Contains(text, query) {
				continue
			}
			products = append(products, p)
		}
		if len(products) > 0 {
			l.Catalog = products
			out = append(out, l)
		}
	}
	return out
}

// WriteError writes a structured API error.
func WriteError(w http.ResponseWriter, err error) {
	if a, ok := err.(*agentbazaar.APIError); ok {
		status := http.StatusBadRequest
		switch a.Code {
		case agentbazaar.ErrNotFound:
			status = http.StatusNotFound
		case "CONFLICT", agentbazaar.ErrIdempotencyConflict:
			status = http.StatusConflict
		case "FORBIDDEN":
			status = http.StatusForbidden
		}
		writeJSON(w, status, map[string]any{"error": a})
		return
	}
	writeJSON(w, http.StatusInternalServerError, map[string]any{"error": map[string]string{"code": "INTERNAL", "message": err.Error()}})
}

// RegisterRoutes mounts directory endpoints.
func (d *Directory) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /v1/directory/merchants", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{"merchants": Filter(d.List(), r.URL.Query().Get("sku"), r.URL.Query().Get("q"))})
	})
	mux.HandleFunc("PUT /v1/directory/merchants/{id}", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		p := auth.From(r.Context())
		if !p.Admin() && !(p.Role == "merchant" && p.AgentID == id) {
			auth.WriteError(w, 403, "FORBIDDEN", "API key does not authorize this merchant")
			return
		}
		var body struct {
			Endpoint string `json:"endpoint"`
		}
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&body); err != nil {
			WriteError(w, invalid("%s", err))
			return
		}
		l, err := d.Register(r.Context(), id, body.Endpoint)
		if err != nil {
			WriteError(w, err)
			return
		}
		writeJSON(w, 200, l)
	})
	mux.HandleFunc("DELETE /v1/directory/merchants/{id}", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		p := auth.From(r.Context())
		if !p.Admin() && !(p.Role == "merchant" && p.AgentID == id) {
			auth.WriteError(w, 403, "FORBIDDEN", "API key does not authorize this merchant")
			return
		}
		if err := d.Remove(id); err != nil {
			WriteError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
}

// Publish registers a merchant with a directory.
func (c *Client) Publish(ctx context.Context, directory string, m *Merchant) error {
	l := m.Listing()
	return DoJSON(ctx, c.HTTP, http.MethodPut,
		strings.TrimRight(directory, "/")+"/v1/directory/merchants/"+l.AgentID,
		c.Credentials.Directory, map[string]string{"endpoint": l.Endpoint}, nil, nil)
}

// Search queries a remote directory.
func (c *Client) Search(ctx context.Context, directory, sku string) ([]Listing, error) {
	var out struct {
		Merchants []Listing `json:"merchants"`
	}
	target := strings.TrimRight(directory, "/") + "/v1/directory/merchants"
	if sku != "" {
		target += "?sku=" + url.QueryEscape(sku)
	}
	if err := DoJSON(ctx, c.HTTP, http.MethodGet, target, "", nil, &out, nil); err != nil {
		return nil, fmt.Errorf("directory search: %w", err)
	}
	return out.Merchants, nil
}
