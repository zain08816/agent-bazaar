package market

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/zain08816/agent-bazaar/internal/auth"
	"github.com/zain08816/agent-bazaar/internal/store"
	"github.com/zain08816/agent-bazaar/pkg/agentbazaar"
)

type Interface struct {
	URL             string `json:"url"`
	ProtocolBinding string `json:"protocolBinding"`
	ProtocolVersion string `json:"protocolVersion"`
	Tenant          string `json:"tenant,omitempty"`
}

type Extension struct {
	URI         string         `json:"uri"`
	Description string         `json:"description,omitempty"`
	Required    bool           `json:"required,omitempty"`
	Params      map[string]any `json:"params,omitempty"`
}

type Card struct {
	Name                 string         `json:"name"`
	Description          string         `json:"description"`
	SupportedInterfaces  []Interface    `json:"supportedInterfaces"`
	Version              string         `json:"version"`
	Capabilities         map[string]any `json:"capabilities"`
	DefaultInputModes    []string       `json:"defaultInputModes"`
	DefaultOutputModes   []string       `json:"defaultOutputModes"`
	Skills               []Skill        `json:"skills"`
	SecuritySchemes      map[string]any `json:"securitySchemes,omitempty"`
	SecurityRequirements []any          `json:"securityRequirements,omitempty"`
}

type Skill struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Tags        []string `json:"tags"`
}

type Part struct {
	Data      json.RawMessage `json:"data,omitempty"`
	Text      *string         `json:"text,omitempty"`
	MediaType string          `json:"mediaType,omitempty"`
}

type Message struct {
	MessageID  string   `json:"messageId"`
	ContextID  string   `json:"contextId,omitempty"`
	TaskID     string   `json:"taskId,omitempty"`
	Role       string   `json:"role"`
	Parts      []Part   `json:"parts"`
	Extensions []string `json:"extensions,omitempty"`
}

type TaskStatus struct {
	State     string   `json:"state"`
	Message   *Message `json:"message,omitempty"`
	Timestamp string   `json:"timestamp,omitempty"`
}

type Artifact struct {
	ArtifactID string `json:"artifactId"`
	Name       string `json:"name,omitempty"`
	Parts      []Part `json:"parts"`
}

type Task struct {
	ID        string     `json:"id"`
	ContextID string     `json:"contextId"`
	Status    TaskStatus `json:"status"`
	Artifacts []Artifact `json:"artifacts,omitempty"`
}

func dataPart(v any) Part {
	b, _ := json.Marshal(v)
	return Part{Data: b, MediaType: "application/json"}
}

func (m *Merchant) Card(secured bool) Card {
	l := m.Listing()
	skus := []string{}
	for _, p := range l.Catalog {
		skus = append(skus, p.SKU)
	}
	c := Card{
		Name:        l.Name,
		Description: "Negotiates prices and terms for goods.",
		SupportedInterfaces: []Interface{
			{URL: l.Endpoint + "/a2a", ProtocolBinding: "JSONRPC", ProtocolVersion: "1.0"},
			{URL: l.Endpoint + "/a2a", ProtocolBinding: "HTTP+JSON", ProtocolVersion: "1.0"},
		},
		Version: "1.0.0",
		Capabilities: map[string]any{
			"streaming": false, "pushNotifications": false,
			"extensions": []Extension{{
				URI: ExtensionURI, Description: "Agent Bazaar negotiation", Required: true,
				Params: map[string]any{"agentId": l.AgentID, "publicKey": l.PublicKey, "dealTypes": []string{"goods"}, "skus": skus},
			}},
		},
		DefaultInputModes:  []string{"application/json"},
		DefaultOutputModes: []string{"application/json"},
		Skills: []Skill{{
			ID: "negotiate-goods", Name: "Negotiate goods",
			Description: "Returns quotes and signs agreements for catalog products.",
			Tags:        append([]string{"goods", "negotiation"}, skus...),
		}},
	}
	if secured {
		c.SecuritySchemes = map[string]any{"bearer": map[string]any{"httpAuthSecurityScheme": map[string]any{"scheme": "Bearer"}}}
		c.SecurityRequirements = []any{map[string]any{"schemes": map[string]any{"bearer": map[string]any{"list": []string{}}}}}
	}
	return c
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

func (e *rpcError) Error() string { return e.Message }

func toRPCError(err error) *rpcError {
	var r *rpcError
	if errors.As(err, &r) {
		return r
	}
	var a *agentbazaar.APIError
	if errors.As(err, &a) {
		code := -32602
		if a.Code == agentbazaar.ErrNotFound {
			code = -32001
		}
		return &rpcError{Code: code, Message: a.Message, Data: a}
	}
	return &rpcError{Code: -32603, Message: "Internal error"}
}

func terminal(s agentbazaar.SessionState) bool {
	return s != agentbazaar.StateActive && s != agentbazaar.StateNegotiating
}

func makeTask(s *MerchantSession) Task {
	state := "TASK_STATE_INPUT_REQUIRED"
	switch s.Session.State {
	case agentbazaar.StateCompleted:
		state = "TASK_STATE_COMPLETED"
	case agentbazaar.StateWithdrawn:
		state = "TASK_STATE_CANCELED"
	case agentbazaar.StateRejected:
		state = "TASK_STATE_REJECTED"
	case agentbazaar.StateExpired:
		state = "TASK_STATE_FAILED"
	}
	part := dataPart(s.LastResponse)
	t := Task{
		ID: s.TaskID, ContextID: s.ContextID,
		Status: TaskStatus{
			State: state, Timestamp: s.UpdatedAt.UTC().Format(time.RFC3339Nano),
			Message: &Message{
				MessageID: NewID("msg_"), ContextID: s.ContextID, TaskID: s.TaskID,
				Role: "ROLE_AGENT", Parts: []Part{part}, Extensions: []string{ExtensionURI},
			},
		},
	}
	if s.Deal != nil {
		t.Artifacts = []Artifact{{ArtifactID: "deal", Name: "Deal record", Parts: []Part{dataPart(s.Deal)}}}
	}
	return t
}

func owns(p auth.Principal, s *MerchantSession) bool {
	return p.Admin() || p.Role == "buyer-gateway" || (p.Role == "buyer" && p.AgentID == s.Session.BuyerAgentID)
}

func (m *Merchant) task(id string, p auth.Principal) (*MerchantSession, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	sid, ok := m.tasks[id]
	if !ok || !owns(p, m.sessions[sid]) {
		return nil, &rpcError{Code: -32001, Message: "Task not found"}
	}
	return store.Clone(m.sessions[sid]), nil
}

func (m *Merchant) send(ctx context.Context, params json.RawMessage) (Task, error) {
	var body struct {
		Message Message `json:"message"`
	}
	if err := json.Unmarshal(params, &body); err != nil {
		return Task{}, &rpcError{Code: -32602, Message: "Invalid SendMessage parameters"}
	}
	msg := body.Message
	if msg.MessageID == "" || msg.Role != "ROLE_USER" || len(msg.Parts) != 1 || len(msg.Parts[0].Data) == 0 {
		return Task{}, &rpcError{Code: -32602, Message: "Message requires a messageId, ROLE_USER, and one data part"}
	}
	var req Request
	dec := json.NewDecoder(strings.NewReader(string(msg.Parts[0].Data)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		return Task{}, &rpcError{Code: -32602, Message: "Invalid negotiation data: " + err.Error()}
	}
	p := auth.From(ctx)
	if !p.Admin() && p.Role != "buyer-gateway" && (p.Role != "buyer" || p.AgentID != req.BuyerAgentID) {
		return Task{}, &agentbazaar.APIError{Code: "FORBIDDEN", Message: "API key does not authorize this buyer"}
	}
	if msg.ContextID != "" && msg.ContextID != req.ContextID {
		return Task{}, &rpcError{Code: -32602, Message: "Context identifiers do not match"}
	}
	if msg.TaskID != "" {
		s, err := m.task(msg.TaskID, p)
		if err != nil {
			return Task{}, err
		}
		if terminal(s.Session.State) {
			// Allow an identical retry of the final act to recover a lost response.
			var a struct {
				ActID string `json:"actId"`
			}
			_ = json.Unmarshal(req.Act, &a)
			if a.ActID != s.LastActID {
				return Task{}, &rpcError{Code: -32004, Message: "Task is already terminated"}
			}
		}
	}
	_, taskID, err := m.Handle(ctx, req, msg.TaskID, time.Time{})
	if err != nil {
		return Task{}, err
	}
	s, err := m.task(taskID, p)
	if err != nil {
		return Task{}, err
	}
	return makeTask(s), nil
}

func (m *Merchant) cancel(ctx context.Context, id string) (Task, error) {
	p := auth.From(ctx)
	s, err := m.task(id, p)
	if err != nil {
		return Task{}, err
	}
	if terminal(s.Session.State) {
		return Task{}, &rpcError{Code: -32002, Message: "Task cannot be canceled"}
	}
	act := agentbazaar.Act{
		Kind: agentbazaar.ActWithdraw, ActID: NewID("act_"), SessionID: s.Session.SessionID,
		Round: s.Session.Round, Sequence: s.Session.Sequence + 1, Sender: agentbazaar.PartyBuyer,
		Commentary: "Buyer canceled the task",
	}
	act.Stamp(m.Now(), agentbazaar.DefaultOfferTTL)
	b, _ := json.Marshal(act)
	_, _, err = m.Handle(ctx, Request{
		BuyerAgentID: s.Session.BuyerAgentID, BuyerPublicKey: s.BuyerPublicKey,
		ContextID: s.ContextID, Act: b,
	}, id, time.Time{})
	if err != nil {
		return Task{}, err
	}
	s, err = m.task(id, p)
	if err != nil {
		return Task{}, err
	}
	return makeTask(s), nil
}

func checkVersion(r *http.Request) error {
	v := r.Header.Get("A2A-Version")
	if v == "" {
		v = r.URL.Query().Get("A2A-Version")
	}
	if v != "1.0" {
		return &rpcError{Code: -32009, Message: "Supported A2A version is 1.0"}
	}
	return nil
}

func httpStatus(err error) int {
	var a *agentbazaar.APIError
	if errors.As(err, &a) && a.Code == "FORBIDDEN" {
		return http.StatusForbidden
	}
	r := toRPCError(err)
	switch r.Code {
	case -32001:
		return http.StatusNotFound
	case -32603:
		return http.StatusInternalServerError
	default:
		return http.StatusBadRequest
	}
}

func writeA2AError(w http.ResponseWriter, err error) {
	r := toRPCError(err)
	code := "INVALID_REQUEST"
	if a, ok := r.Data.(*agentbazaar.APIError); ok {
		code = a.Code
	}
	writeJSON(w, httpStatus(err), map[string]any{"error": map[string]string{"code": code, "message": r.Message}})
}

// RegisterA2A mounts the merchant's A2A 1.0 endpoints.
func (m *Merchant) RegisterA2A(mux *http.ServeMux, secured bool) {
	mux.HandleFunc("GET /.well-known/agent-card.json", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, m.Card(secured))
	})
	mux.HandleFunc("GET /v1/catalog", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, m.Listing())
	})
	mux.HandleFunc("POST /a2a", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			JSONRPC string          `json:"jsonrpc"`
			ID      json.RawMessage `json:"id"`
			Method  string          `json:"method"`
			Params  json.RawMessage `json:"params"`
		}
		respond := func(result any, err error) {
			out := map[string]any{"jsonrpc": "2.0", "id": req.ID}
			if len(req.ID) == 0 {
				out["id"] = nil
			}
			if err != nil {
				out["error"] = toRPCError(err)
			} else {
				out["result"] = result
			}
			writeJSON(w, 200, out)
		}
		b, err := readLimited(r.Body)
		if err != nil {
			respond(nil, &rpcError{Code: -32600, Message: err.Error()})
			return
		}
		if err := json.Unmarshal(b, &req); err != nil {
			respond(nil, &rpcError{Code: -32700, Message: "Parse error"})
			return
		}
		if req.JSONRPC != "2.0" || req.Method == "" {
			respond(nil, &rpcError{Code: -32600, Message: "Invalid request"})
			return
		}
		if err := checkVersion(r); err != nil {
			respond(nil, err)
			return
		}
		var id struct {
			ID string `json:"id"`
		}
		switch req.Method {
		case "SendMessage":
			t, err := m.send(r.Context(), req.Params)
			respond(map[string]any{"task": t}, err)
		case "GetTask", "CancelTask":
			if json.Unmarshal(req.Params, &id) != nil || id.ID == "" {
				respond(nil, &rpcError{Code: -32602, Message: "Task id is required"})
				return
			}
			if req.Method == "GetTask" {
				s, err := m.task(id.ID, auth.From(r.Context()))
				if err != nil {
					respond(nil, err)
					return
				}
				respond(makeTask(s), nil)
			} else {
				t, err := m.cancel(r.Context(), id.ID)
				respond(t, err)
			}
		default:
			respond(nil, &rpcError{Code: -32601, Message: "Method not found"})
		}
	})
	mux.HandleFunc("POST /a2a/message:send", func(w http.ResponseWriter, r *http.Request) {
		if err := checkVersion(r); err != nil {
			writeA2AError(w, err)
			return
		}
		b, err := readLimited(r.Body)
		if err != nil {
			writeA2AError(w, invalid("%s", err))
			return
		}
		t, err := m.send(r.Context(), b)
		if err != nil {
			writeA2AError(w, err)
			return
		}
		writeJSON(w, 200, map[string]any{"task": t})
	})
	mux.HandleFunc("GET /a2a/tasks/{id}", func(w http.ResponseWriter, r *http.Request) {
		if err := checkVersion(r); err != nil {
			writeA2AError(w, err)
			return
		}
		s, err := m.task(r.PathValue("id"), auth.From(r.Context()))
		if err != nil {
			writeA2AError(w, err)
			return
		}
		writeJSON(w, 200, makeTask(s))
	})
	mux.HandleFunc("POST /a2a/tasks/{action}", func(w http.ResponseWriter, r *http.Request) {
		if err := checkVersion(r); err != nil {
			writeA2AError(w, err)
			return
		}
		id, ok := strings.CutSuffix(r.PathValue("action"), ":cancel")
		if !ok {
			http.NotFound(w, r)
			return
		}
		t, err := m.cancel(r.Context(), id)
		if err != nil {
			writeA2AError(w, err)
			return
		}
		writeJSON(w, 200, t)
	})
}

// Client communicates with merchant agents over A2A.
type Client struct {
	HTTP        *http.Client
	Credentials Credentials
}

func NewClient(timeout time.Duration, credentials Credentials) *Client {
	return &Client{HTTP: NewHTTPClient(timeout), Credentials: credentials}
}

// Discover reads and checks a merchant's agent card and public catalog.
func (c *Client) Discover(ctx context.Context, endpoint string) (Listing, error) {
	endpoint = strings.TrimRight(endpoint, "/")
	if err := ValidateURL(endpoint); err != nil {
		return Listing{}, err
	}
	var card Card
	if err := DoJSON(ctx, c.HTTP, http.MethodGet, endpoint+"/.well-known/agent-card.json", "", nil, &card, nil); err != nil {
		return Listing{}, err
	}
	var listing Listing
	if err := DoJSON(ctx, c.HTTP, http.MethodGet, endpoint+"/v1/catalog", "", nil, &listing, nil); err != nil {
		return Listing{}, err
	}
	exts, _ := card.Capabilities["extensions"].([]any)
	found := false
	for _, raw := range exts {
		ext, _ := raw.(map[string]any)
		if ext["uri"] != ExtensionURI {
			continue
		}
		params, _ := ext["params"].(map[string]any)
		if params["agentId"] != listing.AgentID || params["publicKey"] != listing.PublicKey {
			return Listing{}, fmt.Errorf("agent card and catalog identities do not match")
		}
		found = true
	}
	if !found {
		return Listing{}, fmt.Errorf("agent does not support Agent Bazaar negotiation")
	}
	if !ValidID(listing.AgentID) || listing.PublicKey == "" {
		return Listing{}, fmt.Errorf("merchant published an invalid identity")
	}
	if _, err := selectInterface(card, endpoint); err != nil {
		return Listing{}, err
	}
	listing.Endpoint = endpoint
	listing.Remote = true
	return listing, nil
}

func selectInterface(card Card, endpoint string) (Interface, error) {
	for _, i := range card.SupportedInterfaces {
		if i.ProtocolVersion != "1.0" || (i.ProtocolBinding != "JSONRPC" && i.ProtocolBinding != "HTTP+JSON") {
			continue
		}
		if err := ValidateURL(i.URL); err != nil {
			return Interface{}, err
		}
		if !sameOrigin(i.URL, endpoint) {
			return Interface{}, fmt.Errorf("agent card interface belongs to a different origin")
		}
		return i, nil
	}
	return Interface{}, fmt.Errorf("agent has no supported A2A 1.0 interface")
}

// Send sends a negotiation act and returns the merchant's response and A2A task ID.
func (c *Client) Send(ctx context.Context, peer Listing, taskID string, req Request) (Response, string, error) {
	var card Card
	if err := DoJSON(ctx, c.HTTP, http.MethodGet, peer.Endpoint+"/.well-known/agent-card.json", "", nil, &card, nil); err != nil {
		return Response{}, "", err
	}
	iface, err := selectInterface(card, peer.Endpoint)
	if err != nil {
		return Response{}, "", err
	}
	matched := false
	exts, _ := card.Capabilities["extensions"].([]any)
	for _, raw := range exts {
		ext, _ := raw.(map[string]any)
		if ext["uri"] == ExtensionURI {
			params, _ := ext["params"].(map[string]any)
			matched = params["agentId"] == peer.AgentID && params["publicKey"] == peer.PublicKey
		}
	}
	if !matched {
		return Response{}, "", invalid("merchant identity changed since discovery")
	}
	msg := Message{
		MessageID: NewID("msg_"), ContextID: req.ContextID, TaskID: taskID,
		Role: "ROLE_USER", Parts: []Part{dataPart(req)}, Extensions: []string{ExtensionURI},
	}
	headers := map[string]string{"A2A-Version": "1.0", "A2A-Extensions": ExtensionURI}
	key := c.Credentials.Merchant(peer.AgentID)
	var result struct {
		Task *Task `json:"task"`
	}
	params := map[string]any{"message": msg}
	if iface.Tenant != "" {
		params["tenant"] = iface.Tenant
	}
	if iface.ProtocolBinding == "JSONRPC" {
		id := NewID("rpc_")
		var rpc struct {
			JSONRPC string          `json:"jsonrpc"`
			ID      string          `json:"id"`
			Result  json.RawMessage `json:"result"`
			Error   *rpcError       `json:"error"`
		}
		err = DoJSON(ctx, c.HTTP, http.MethodPost, iface.URL, key,
			map[string]any{"jsonrpc": "2.0", "id": id, "method": "SendMessage", "params": params}, &rpc, headers)
		if err != nil {
			return Response{}, "", err
		}
		if rpc.Error != nil {
			if data, ok := rpc.Error.Data.(map[string]any); ok {
				if code, ok := data["code"].(string); ok {
					return Response{}, "", &agentbazaar.APIError{Code: code, Message: rpc.Error.Message}
				}
			}
			return Response{}, "", &agentbazaar.APIError{Code: "REMOTE_ERROR", Message: rpc.Error.Message}
		}
		if rpc.JSONRPC != "2.0" || rpc.ID != id {
			return Response{}, "", fmt.Errorf("invalid JSON-RPC response")
		}
		if err := json.Unmarshal(rpc.Result, &result); err != nil {
			return Response{}, "", err
		}
	} else {
		headers["Content-Type"] = "application/a2a+json"
		err = DoJSON(ctx, c.HTTP, http.MethodPost, strings.TrimRight(iface.URL, "/")+"/message:send", key, params, &result, headers)
		if err != nil {
			return Response{}, "", err
		}
	}
	t := result.Task
	if t == nil || t.ID == "" || t.Status.Message == nil || len(t.Status.Message.Parts) != 1 {
		return Response{}, "", fmt.Errorf("merchant returned no negotiation task")
	}
	if t.ContextID != req.ContextID || (taskID != "" && t.ID != taskID) {
		return Response{}, "", fmt.Errorf("merchant returned a mismatched task")
	}
	var raw struct {
		Act  json.RawMessage         `json:"act"`
		Deal *agentbazaar.DealRecord `json:"deal"`
	}
	if err := json.Unmarshal(t.Status.Message.Parts[0].Data, &raw); err != nil {
		return Response{}, "", err
	}
	var out Response
	if len(raw.Act) > 0 && string(raw.Act) != "null" {
		a, err := agentbazaar.ParseAct(raw.Act)
		if err != nil {
			return Response{}, "", err
		}
		if a.Sender != agentbazaar.PartyMerchant {
			return Response{}, "", invalid("merchant response has an invalid sender")
		}
		out.Act = &a
	}
	out.Deal = raw.Deal
	return out, t.ID, nil
}
