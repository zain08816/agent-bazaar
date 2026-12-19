package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/zain08816/agent-bazaar/internal/engine"
	"github.com/zain08816/agent-bazaar/pkg/agentpay"
)

func TestHealthAndScenarios(t *testing.T) {
	srv := &Server{Engine: engine.New()}
	mux := srv.NewMux()

	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/v1/health", nil))
	if rr.Code != http.StatusOK {
		t.Fatalf("health %d", rr.Code)
	}

	rr = httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/v1/scenarios", nil))
	if rr.Code != http.StatusOK {
		t.Fatalf("scenarios %d", rr.Code)
	}
	var body map[string]any
	_ = json.Unmarshal(rr.Body.Bytes(), &body)
	scenarios, _ := body["scenarios"].([]any)
	if len(scenarios) < 5 {
		t.Fatalf("expected >=5 scenarios, got %d", len(scenarios))
	}
}

func TestNegotiationFlowHTTP(t *testing.T) {
	srv := &Server{Engine: engine.New()}
	mux := srv.NewMux()

	payload := []byte(`{"scenarioId":"within-mandate","autoRun":true}`)
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/v1/negotiations", bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	mux.ServeHTTP(rr, req)
	if rr.Code != http.StatusCreated {
		t.Fatalf("create %d %s", rr.Code, rr.Body.String())
	}
	var n engine.Negotiation
	if err := json.Unmarshal(rr.Body.Bytes(), &n); err != nil {
		t.Fatal(err)
	}
	if n.Status != engine.StatusCompleted || n.Receipt == nil {
		t.Fatalf("status %s receipt=%v", n.Status, n.Receipt)
	}

	rr = httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/v1/negotiations/"+n.ID, nil))
	if rr.Code != http.StatusOK {
		t.Fatalf("get %d", rr.Code)
	}

	verifyBody, _ := json.Marshal(map[string]any{"receipt": n.Receipt})
	rr = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/v1/receipts/verify", bytes.NewReader(verifyBody))
	req.Header.Set("Content-Type", "application/json")
	mux.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("verify %d %s", rr.Code, rr.Body.String())
	}
	var v map[string]any
	_ = json.Unmarshal(rr.Body.Bytes(), &v)
	if v["valid"] != true {
		t.Fatalf("valid=%v", v["valid"])
	}
}

func TestApprovalHTTP(t *testing.T) {
	srv := &Server{Engine: engine.New()}
	mux := srv.NewMux()

	payload := []byte(`{"scenarioId":"needs-approval","autoRun":true}`)
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/v1/negotiations", bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	mux.ServeHTTP(rr, req)
	var n engine.Negotiation
	_ = json.Unmarshal(rr.Body.Bytes(), &n)
	if n.Status != engine.StatusApprovalRequired {
		t.Fatalf("status %s", n.Status)
	}

	rr = httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodPost, "/v1/negotiations/"+n.ID+"/approve", nil))
	if rr.Code != http.StatusOK {
		t.Fatalf("approve %d %s", rr.Code, rr.Body.String())
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &n)
	if n.Status != engine.StatusCompleted || n.Payment == nil {
		t.Fatalf("status %s", n.Status)
	}
}

func TestCORSPreflight(t *testing.T) {
	srv := &Server{Engine: engine.New()}
	mux := srv.NewMux()
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodOptions, "/v1/health", nil)
	req.Header.Set("Origin", "http://localhost:5173")
	mux.ServeHTTP(rr, req)
	if rr.Code != http.StatusNoContent {
		t.Fatalf("cors %d", rr.Code)
	}
	if rr.Header().Get("Access-Control-Allow-Origin") != "http://localhost:5173" {
		t.Fatalf("origin %s", rr.Header().Get("Access-Control-Allow-Origin"))
	}
}

func TestMerchants(t *testing.T) {
	srv := &Server{Engine: engine.New()}
	mux := srv.NewMux()
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/v1/merchants", nil))
	if rr.Code != http.StatusOK {
		t.Fatal(rr.Code)
	}
}

func TestUnknownNegotiation(t *testing.T) {
	srv := &Server{Engine: engine.New()}
	mux := srv.NewMux()
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/v1/negotiations/nope", nil))
	if rr.Code != http.StatusNotFound {
		t.Fatalf("code %d", rr.Code)
	}
	var body map[string]any
	_ = json.Unmarshal(rr.Body.Bytes(), &body)
	errObj, _ := body["error"].(map[string]any)
	if errObj["code"] != agentpay.ErrNotFound {
		t.Fatalf("error %v", body)
	}
}
