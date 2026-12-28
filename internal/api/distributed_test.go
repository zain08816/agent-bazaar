package api

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/zain08816/agent-bazaar/internal/auth"
	"github.com/zain08816/agent-bazaar/internal/engine"
	"github.com/zain08816/agent-bazaar/internal/market"
	"github.com/zain08816/agent-bazaar/internal/store"
	"github.com/zain08816/agent-bazaar/pkg/agentbazaar"
)

const testAdmin = "test-administrator-key-001"

func openTestDB(t *testing.T, path string) store.Store {
	t.Helper()
	db, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func testAuth(t *testing.T, db store.Store) *auth.Manager {
	t.Helper()
	a, err := auth.New(testAdmin, db)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func callAPI(t *testing.T, base, method, path, key string, body any, want int, out any) []byte {
	t.Helper()
	var reader io.Reader
	if body != nil {
		if raw, ok := body.(string); ok {
			reader = strings.NewReader(raw)
		} else {
			b, err := json.Marshal(body)
			if err != nil {
				t.Fatal(err)
			}
			reader = bytes.NewReader(b)
		}
	}
	req, err := http.NewRequest(method, base+path, reader)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != want {
		t.Fatalf("%s %s: status %d, want %d: %s", method, path, resp.StatusCode, want, data)
	}
	if out != nil {
		if err := json.Unmarshal(data, out); err != nil {
			t.Fatalf("%s %s: %v: %s", method, path, err, data)
		}
	}
	return data
}

func TestDistributedNegotiationPersistsAndAuthenticates(t *testing.T) {
	dir := t.TempDir()
	ctx := context.Background()

	dirDB := openTestDB(t, filepath.Join(dir, "directory.db"))
	directory, err := market.NewDirectory(dirDB, market.NewClient(time.Second, market.Credentials{}))
	if err != nil {
		t.Fatal(err)
	}
	dirServer := httptest.NewServer((&DirectoryServer{Directory: directory, Auth: testAuth(t, dirDB)}).NewMux())
	defer dirServer.Close()

	type remote struct {
		merchant *market.Merchant
		server   *httptest.Server
		offline  atomic.Bool
	}
	remotes := map[string]*remote{}
	for i, id := range []string{"merchant-a", "merchant-b", "merchant-c"} {
		db := openTestDB(t, filepath.Join(dir, id+".db"))
		keys, err := market.NewKeyring(db)
		if err != nil {
			t.Fatal(err)
		}
		key, err := keys.Get("merchant:" + id)
		if err != nil {
			t.Fatal(err)
		}
		srv := httptest.NewUnstartedServer(nil)
		endpoint := "http://" + srv.Listener.Addr().String()
		stock := 5
		cfg := market.Config{
			AgentID: id, Name: id, Style: "budget", ConcessionCents: 100,
			Products: []market.Product{{
				MerchantPolicy: agentbazaar.MerchantPolicy{
					SKU: "BOOK-1", Title: "Book", ListUnitPriceCents: 4000 + i*200,
					FloorUnitPriceCents: 2713, Currency: "USD", DefaultShippingDays: 2,
					DefaultReturnsDays: 30,
				},
				Category: "books", Stock: &stock,
			}},
		}
		m, err := market.NewMerchant(cfg, endpoint, key, db)
		if err != nil {
			t.Fatal(err)
		}
		a := testAuth(t, db)
		if err := a.AddBootstrap("buyer-gateway", "buyer-service", "gateway-key-for-testing-001"); err != nil {
			t.Fatal(err)
		}
		r := &remote{merchant: m, server: srv}
		handler := (&MerchantServer{Merchant: m, Auth: a}).NewMux()
		srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			if r.offline.Load() {
				http.Error(w, "unavailable", http.StatusServiceUnavailable)
				return
			}
			handler.ServeHTTP(w, req)
		})
		srv.Start()
		defer srv.Close()
		remotes[id] = r
		client := market.NewClient(time.Second, market.Credentials{Directory: testAdmin})
		if err := client.Publish(ctx, dirServer.URL, m); err != nil {
			t.Fatal(err)
		}
	}

	buyerPath := filepath.Join(dir, "buyer.db")
	buyerDB, err := store.Open(buyerPath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if buyerDB != nil {
			_ = buyerDB.Close()
		}
	}()

	startBuyer := func(db store.Store) *httptest.Server {
		e, err := engine.Open(engine.Options{
			Store: db, DirectoryURL: dirServer.URL, DisableDemo: true, Timeout: time.Second,
			Credentials: market.Credentials{Directory: testAdmin, Default: "gateway-key-for-testing-001"},
		})
		if err != nil {
			t.Fatal(err)
		}
		return httptest.NewServer((&Server{Engine: e, Auth: testAuth(t, db)}).NewMux())
	}
	buyer := startBuyer(buyerDB)
	defer func() { buyer.Close() }()

	public := callAPI(t, buyer.URL, "GET", "/v1/merchants", "", nil, 200, nil)
	if bytes.Contains(public, []byte("floorUnitPriceCents")) || bytes.Contains(public, []byte("2713")) {
		t.Fatalf("public directory exposes merchant minimum prices: %s", public)
	}
	callAPI(t, buyer.URL, "GET", "/v1/negotiations", "", nil, 401, nil)

	issue := func(agent string) (string, string) {
		var result struct {
			Key    auth.Key `json:"key"`
			Secret string   `json:"secret"`
		}
		callAPI(t, buyer.URL, "POST", "/v1/keys", testAdmin, map[string]string{"role": "buyer", "agentId": agent}, 201, &result)
		return result.Key.ID, result.Secret
	}
	aliceKeyID, alice := issue("alice")
	_, bob := issue("bob")

	callAPI(t, buyer.URL, "GET", "/v1/manage/merchants", alice, nil, 403, nil)

	mandate := agentbazaar.Mandate{
		SKU: "BOOK-1", Quantity: 2, MaxUnitPriceCents: 3991, Currency: "USD", Category: "books",
	}
	var saved engine.SavedMandate
	callAPI(t, buyer.URL, "POST", "/v1/mandates", alice, map[string]any{"name": "Books", "mandate": mandate}, 201, &saved)

	remotes["merchant-c"].offline.Store(true)
	var n engine.Negotiation
	callAPI(t, buyer.URL, "POST", "/v1/negotiations", alice,
		engine.CreateRequest{MandateID: saved.ID, AutoRun: true}, 201, &n)
	if n.Status != engine.StatusCompleted || n.Deal == nil {
		t.Fatalf("negotiation status %s: %+v", n.Status, n.Error)
	}
	if err := agentbazaar.VerifySignatures(n.Deal); err != nil {
		t.Fatal(err)
	}
	if n.WinnerMerchantID != "merchant-a" {
		t.Fatalf("winner = %s, want merchant-a", n.WinnerMerchantID)
	}
	winner := remotes["merchant-a"].merchant
	deals := winner.Deals()
	if len(deals) != 1 || deals[0].RecordHash != n.Deal.RecordHash {
		t.Fatal("merchant and buyer did not save the same deal")
	}
	if stock := *winner.Config().Products[0].Stock; stock != 3 {
		t.Fatalf("remaining stock = %d, want 3", stock)
	}
	if len(remotes["merchant-b"].merchant.Deals()) != 0 {
		t.Fatal("unselected merchant recorded a deal")
	}
	callAPI(t, buyer.URL, "GET", "/v1/negotiations/"+n.ID, bob, nil, 404, nil)
	callAPI(t, buyer.URL, "POST", "/v1/negotiations", bob,
		engine.CreateRequest{MandateID: saved.ID, AutoRun: true}, 403, nil)

	approval := mandate
	approval.RequireApproval = true
	var pending engine.Negotiation
	callAPI(t, buyer.URL, "POST", "/v1/negotiations", alice,
		engine.CreateRequest{Mandate: &approval, AutoRun: true}, 201, &pending)
	if pending.Status != engine.StatusApprovalRequired {
		t.Fatalf("pending status = %s", pending.Status)
	}

	wrongCategory := mandate
	wrongCategory.Category = "audio"
	var rejected engine.Negotiation
	callAPI(t, buyer.URL, "POST", "/v1/negotiations", alice,
		engine.CreateRequest{Mandate: &wrongCategory, AutoRun: true}, 201, &rejected)
	if rejected.Status != engine.StatusRejected {
		t.Fatalf("category mismatch status = %s", rejected.Status)
	}

	buyer.Close()
	if err := buyerDB.Close(); err != nil {
		t.Fatal(err)
	}
	buyerDB, err = store.Open(buyerPath)
	if err != nil {
		t.Fatal(err)
	}
	buyer = startBuyer(buyerDB)

	var restored engine.Negotiation
	callAPI(t, buyer.URL, "GET", "/v1/negotiations/"+n.ID, alice, nil, 200, &restored)
	if restored.Deal == nil || restored.Deal.RecordHash != n.Deal.RecordHash {
		t.Fatal("completed deal was not restored")
	}
	var approved engine.Negotiation
	callAPI(t, buyer.URL, "POST", "/v1/negotiations/"+pending.ID+"/approve", alice, nil, 200, &approved)
	if approved.Status != engine.StatusCompleted || approved.Deal == nil {
		t.Fatalf("approval after restart: %s %+v", approved.Status, approved.Error)
	}

	tampered := *approved.Deal
	tampered.Terms.UnitPriceCents++
	var verification struct {
		Valid bool `json:"valid"`
	}
	callAPI(t, buyer.URL, "POST", "/v1/deals/verify", alice, map[string]any{"deal": tampered}, 200, &verification)
	if verification.Valid {
		t.Fatal("tampered deal passed verification")
	}

	callAPI(t, buyer.URL, "DELETE", "/v1/keys/"+aliceKeyID, testAdmin, nil, 204, nil)
	callAPI(t, buyer.URL, "GET", "/v1/negotiations", alice, nil, 401, nil)
}

func TestLocalMerchantManagement(t *testing.T) {
	db := openTestDB(t, filepath.Join(t.TempDir(), "market.db"))
	e, err := engine.Open(engine.Options{Store: db, DisableDemo: true})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer((&Server{Engine: e, Auth: testAuth(t, db)}).NewMux())
	defer srv.Close()

	cfg := market.Config{AgentID: "shop", Name: "Shop", Products: []market.Product{}}
	callAPI(t, srv.URL, "POST", "/v1/manage/merchants", testAdmin, cfg, 201, nil)
	callAPI(t, srv.URL, "POST", "/v1/manage/merchants", testAdmin, cfg, 409, nil)

	csv := "sku,title,listUnitPriceCents,floorUnitPriceCents,defaultShippingDays,stock\nTEA,Tea,1200,800,2,4\n"
	var imported market.Config
	callAPI(t, srv.URL, "POST", "/v1/manage/merchants/shop/import", testAdmin, csv, 200, &imported)
	if len(imported.Products) != 1 || imported.Products[0].SKU != "TEA" {
		t.Fatalf("unexpected imported catalog: %+v", imported)
	}
	callAPI(t, srv.URL, "POST", "/v1/manage/merchants/shop/import", testAdmin,
		"sku,listUnitPriceCents,floorUnitPriceCents\nTEA,100,800\n", 400, nil)

	m, _ := e.LocalMerchant("shop")
	if got := m.Config().Products[0].ListUnitPriceCents; got != 1200 {
		t.Fatalf("invalid import changed the catalog: %d", got)
	}
	callAPI(t, srv.URL, "DELETE", "/v1/manage/merchants/shop", testAdmin, nil, 204, nil)
	callAPI(t, srv.URL, "PUT", "/v1/manage/merchants/shop", testAdmin, cfg, 404, nil)
}
