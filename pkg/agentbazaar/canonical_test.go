package agentbazaar

import (
	"testing"
)

func TestCanonicalJSONSortsKeys(t *testing.T) {
	input := map[string]any{
		"b": 2,
		"a": map[string]any{"z": 1, "y": 0},
		"c": []any{3, 1},
	}
	got, err := CanonicalJSON(input)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"a":{"y":0,"z":1},"b":2,"c":[3,1]}`
	if string(got) != want {
		t.Fatalf("got %s want %s", got, want)
	}
}

func TestHashCanonicalStable(t *testing.T) {
	a := map[string]any{"sku": "WH-1000XM5", "unitPriceCents": 7800}
	b := map[string]any{"unitPriceCents": 7800, "sku": "WH-1000XM5"}
	ha, err := HashCanonical(a)
	if err != nil {
		t.Fatal(err)
	}
	hb, err := HashCanonical(b)
	if err != nil {
		t.Fatal(err)
	}
	if ha != hb {
		t.Fatalf("hashes differ: %s vs %s", ha, hb)
	}
	if len(ha) != 64 {
		t.Fatalf("expected 64 hex chars, got %d", len(ha))
	}
}
