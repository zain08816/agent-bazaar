package advisor

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSuggestions(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/chat/completions" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer test-key" {
			t.Errorf("missing authorization")
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []any{map[string]any{
				"message": map[string]string{"content": "```json\n{\"unitPriceCents\":1200,\"commentary\":\"Proposed price\"}\n```"},
			}},
		})
	}))
	defer srv.Close()

	t.Setenv("AGENT_BAZAAR_LLM_ENABLED", "false")
	if c, err := FromEnv(); err != nil || c != nil {
		t.Fatalf("disabled advisor: %v, %v", c, err)
	}
	t.Setenv("AGENT_BAZAAR_LLM_ENABLED", "true")
	t.Setenv("AGENT_BAZAAR_LLM_BASE_URL", srv.URL)
	t.Setenv("AGENT_BAZAAR_LLM_MODEL", "test-model")
	t.Setenv("AGENT_BAZAAR_LLM_API_KEY", "test-key")
	c, err := FromEnv()
	if err != nil {
		t.Fatal(err)
	}
	s, err := c.Suggest(context.Background(), Input{Role: "buyer"})
	if err != nil {
		t.Fatal(err)
	}
	if s.UnitPriceCents == nil || *s.UnitPriceCents != 1200 || s.Commentary != "Proposed price" {
		t.Fatalf("unexpected suggestion: %+v", s)
	}
}
