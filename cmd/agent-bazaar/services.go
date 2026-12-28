package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/zain08816/agent-bazaar/internal/advisor"
	"github.com/zain08816/agent-bazaar/internal/api"
	"github.com/zain08816/agent-bazaar/internal/auth"
	"github.com/zain08816/agent-bazaar/internal/engine"
	"github.com/zain08816/agent-bazaar/internal/market"
	"github.com/zain08816/agent-bazaar/internal/store"
	"github.com/zain08816/agent-bazaar/pkg/agentbazaar"
)

type multiFlag []string

func (m *multiFlag) String() string         { return strings.Join(*m, ",") }
func (m *multiFlag) Set(value string) error { *m = append(*m, value); return nil }

type commonFlags struct {
	addr, static, db, directory, credentials string
	timeout                                  time.Duration
	allowUnauthenticated                     bool
}

func (c *commonFlags) register(fs *flag.FlagSet, addr string) {
	fs.StringVar(&c.addr, "addr", addr, "listen address")
	fs.StringVar(&c.static, "static", "", "optional directory of built web assets (apps/web/dist)")
	fs.StringVar(&c.db, "db", os.Getenv("AGENT_BAZAAR_DB"), "SQLite database file; omit for in-memory storage")
	fs.StringVar(&c.directory, "directory", os.Getenv("AGENT_BAZAAR_DIRECTORY"), "directory service URL")
	fs.StringVar(&c.credentials, "credentials", os.Getenv("AGENT_BAZAAR_CREDENTIALS"), "JSON file containing API keys for other services")
	fs.DurationVar(&c.timeout, "timeout", 5*time.Second, "timeout for requests to other services")
	fs.BoolVar(&c.allowUnauthenticated, "allow-unauthenticated", false, "allow unauthenticated access on a non-loopback address")
}

func readFileJSON(path string, dst any) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := market.Decode(f, dst); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

func (c *commonFlags) loadCredentials() (market.Credentials, error) {
	var creds market.Credentials
	if c.credentials != "" {
		if err := readFileJSON(c.credentials, &creds); err != nil {
			return creds, err
		}
	}
	if v := os.Getenv("AGENT_BAZAAR_DIRECTORY_KEY"); v != "" {
		creds.Directory = v
	}
	if v := os.Getenv("AGENT_BAZAAR_MERCHANT_KEY"); v != "" {
		creds.Default = v
	}
	if c.directory != "" {
		if err := market.ValidateURL(c.directory); err != nil {
			return creds, err
		}
	}
	if c.timeout <= 0 {
		return creds, errors.New("timeout must be positive")
	}
	return creds, nil
}

func openStore(path string) (store.Store, error) {
	if path == "" {
		return store.NewMemory(), nil
	}
	return store.Open(path)
}

func loopback(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return false
	}
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func (c *commonFlags) authentication(db store.Store) (*auth.Manager, error) {
	m, err := auth.New(os.Getenv("AGENT_BAZAAR_API_KEY"), db)
	if err != nil {
		return nil, err
	}
	if path := os.Getenv("AGENT_BAZAAR_AGENT_KEYS"); path != "" {
		var entries []agentKey
		if err := readFileJSON(path, &entries); err != nil {
			return nil, err
		}
		for _, e := range entries {
			secret := os.Getenv(e.KeyEnv)
			if e.KeyFile != "" {
				if e.KeyEnv != "" {
					return nil, errors.New("agent key must use either keyEnv or keyFile")
				}
				var err error
				secret, err = readSecret(e.KeyFile)
				if err != nil {
					return nil, fmt.Errorf("agent key for %s: %w", e.AgentID, err)
				}
			}
			if err := m.AddBootstrap(e.Role, e.AgentID, secret); err != nil {
				return nil, fmt.Errorf("agent key for %s: %w", e.AgentID, err)
			}
		}
	}
	if !m.Enabled() && !loopback(c.addr) && !c.allowUnauthenticated {
		return nil, errors.New("listening on a non-loopback address requires AGENT_BAZAAR_API_KEY (or --allow-unauthenticated)")
	}
	return m, nil
}

func staticHandler(dir string) http.Handler {
	if dir == "" {
		return nil
	}
	if abs, err := filepath.Abs(dir); err == nil {
		dir = abs
	}
	files := http.FileServer(http.Dir(dir))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/v1/") || strings.HasPrefix(r.URL.Path, "/a2a") {
			http.NotFound(w, r)
			return
		}
		path := filepath.Join(dir, filepath.Clean("/"+r.URL.Path))
		if info, err := os.Stat(path); err != nil || info.IsDir() {
			http.ServeFile(w, r, filepath.Join(dir, "index.html"))
			return
		}
		files.ServeHTTP(w, r)
	})
}

func loadAdvisor() (advisor.Advisor, error) {
	a, err := advisor.FromEnv()
	if err != nil || a == nil {
		return nil, err
	}
	return a, nil
}

func report(err error) int {
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}
	return 0
}

func runServer(ctx context.Context, addr string, handler http.Handler, started func()) error {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	srv := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      3 * time.Minute,
		IdleTimeout:       60 * time.Second,
	}
	done := make(chan error, 1)
	go func() { done <- srv.Serve(ln) }()
	fmt.Printf("Agent Bazaar listening on %s\n", ln.Addr().String())
	if started != nil {
		started()
	}
	select {
	case err := <-done:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return srv.Shutdown(shutdown)
	}
}

func signalContext() (context.Context, context.CancelFunc) {
	return signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
}

func cmdServe(args []string) int {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	var c commonFlags
	c.register(fs, "127.0.0.1:8080")
	var configs multiFlag
	fs.Var(&configs, "merchant-config", "JSON configuration for a locally hosted merchant (repeatable)")
	noDemo := fs.Bool("no-demo-merchants", false, "start without the built-in demo merchants")
	replace := fs.Bool("replace-catalogs", false, "replace stored catalogs with the supplied merchant configuration files")
	sources := fs.String("catalog-sources", "", "JSON file mapping local merchant IDs to catalog sources")
	syncEvery := fs.Duration("sync-interval", 0, "interval for synchronizing catalog sources (0 disables periodic synchronization)")
	_ = fs.Parse(args)
	return report(func() error {
		creds, err := c.loadCredentials()
		if err != nil {
			return err
		}
		db, err := openStore(c.db)
		if err != nil {
			return err
		}
		defer db.Close()
		a, err := c.authentication(db)
		if err != nil {
			return err
		}
		adv, err := loadAdvisor()
		if err != nil {
			return err
		}
		opts := engine.Options{
			Store: db, DirectoryURL: c.directory, Credentials: creds, Timeout: c.timeout,
			DisableDemo: *noDemo, ReplaceCatalogs: *replace, Advisor: adv,
		}
		for _, path := range configs {
			cfg, err := market.ReadConfig(path)
			if err != nil {
				return err
			}
			opts.Merchants = append(opts.Merchants, cfg)
		}
		eng, err := engine.Open(opts)
		if err != nil {
			return err
		}
		catalogSources := map[string]market.CatalogSource{}
		if *sources != "" {
			if err := readFileJSON(*sources, &catalogSources); err != nil {
				return err
			}
		}
		for id := range catalogSources {
			if _, ok := eng.LocalMerchant(id); !ok {
				return fmt.Errorf("catalog source refers to unknown local merchant %s", id)
			}
		}
		ctx, cancel := signalContext()
		defer cancel()
		srv := &api.Server{Engine: eng, Static: staticHandler(c.static), Auth: a, CatalogSources: catalogSources}
		var wg sync.WaitGroup
		defer wg.Wait()
		defer cancel()
		if len(catalogSources) > 0 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				syncAll := func() {
					for id, src := range catalogSources {
						if m, ok := eng.LocalMerchant(id); ok {
							if err := m.SyncCatalog(ctx, src, eng.Client.HTTP); err != nil {
								log.Printf("catalog sync for %s: %v", id, err)
							}
						}
					}
				}
				syncAll()
				periodic(ctx, *syncEvery, syncAll)
			}()
		}
		return runServer(ctx, c.addr, srv.NewMux(), nil)
	}())
}

func periodic(ctx context.Context, interval time.Duration, fn func()) {
	if interval <= 0 {
		return
	}
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			fn()
		}
	}
}

func cmdDirectory(args []string) int {
	fs := flag.NewFlagSet("directory", flag.ExitOnError)
	var c commonFlags
	c.register(fs, "127.0.0.1:8090")
	_ = fs.Parse(args)
	return report(func() error {
		creds, err := c.loadCredentials()
		if err != nil {
			return err
		}
		db, err := openStore(c.db)
		if err != nil {
			return err
		}
		defer db.Close()
		a, err := c.authentication(db)
		if err != nil {
			return err
		}
		d, err := market.NewDirectory(db, market.NewClient(c.timeout, creds))
		if err != nil {
			return err
		}
		ctx, cancel := signalContext()
		defer cancel()
		return runServer(ctx, c.addr, (&api.DirectoryServer{Directory: d, Auth: a}).NewMux(), nil)
	}())
}

func cmdMerchant(args []string) int {
	fs := flag.NewFlagSet("merchant", flag.ExitOnError)
	var c commonFlags
	c.register(fs, "127.0.0.1:8001")
	config := fs.String("config", "", "merchant configuration JSON file")
	publicURL := fs.String("public-url", "", "URL advertised to other agents; defaults to http://<addr>")
	replace := fs.Bool("replace-catalogs", false, "replace the stored catalog with the configuration file")
	source := fs.String("catalog-source", "", "JSON or CSV catalog file or HTTP(S) URL")
	sourceToken := fs.String("catalog-token-env", "", "environment variable containing a bearer token for the catalog source")
	syncEvery := fs.Duration("sync-interval", 0, "interval for synchronizing the catalog source")
	trusted := fs.String("trusted-buyers", "", "JSON file mapping buyer IDs to trusted Ed25519 public keys")
	_ = fs.Parse(args)
	return report(func() error {
		if *config == "" {
			return errors.New("--config is required")
		}
		creds, err := c.loadCredentials()
		if err != nil {
			return err
		}
		cfg, err := market.ReadConfig(*config)
		if err != nil {
			return err
		}
		db, err := openStore(c.db)
		if err != nil {
			return err
		}
		defer db.Close()
		a, err := c.authentication(db)
		if err != nil {
			return err
		}
		stored, err := store.ReadAll[market.Config](db, "local_merchants")
		if err != nil {
			return err
		}
		for id := range stored {
			if id != cfg.AgentID {
				return fmt.Errorf("database belongs to merchant %s", id)
			}
		}
		if old, ok := stored[cfg.AgentID]; ok && !*replace {
			cfg = old
		}
		endpoint := *publicURL
		if endpoint == "" {
			endpoint = "http://" + c.addr
		}
		if err := market.ValidateURL(endpoint); err != nil {
			return err
		}
		keys, err := market.NewKeyring(db)
		if err != nil {
			return err
		}
		key, err := keys.Get("merchant:" + cfg.AgentID)
		if err != nil {
			return err
		}
		m, err := market.NewMerchant(cfg, endpoint, key, db)
		if err != nil {
			return err
		}
		if err := m.SetConfig(cfg); err != nil {
			return err
		}
		m.Advisor, err = loadAdvisor()
		if err != nil {
			return err
		}
		if *trusted != "" {
			if err := readFileJSON(*trusted, &m.TrustedBuyers); err != nil {
				return err
			}
		}
		client := market.NewClient(c.timeout, creds)
		ctx, cancel := signalContext()
		defer cancel()
		changed := make(chan struct{}, 1)
		notify := func(context.Context) {
			select {
			case changed <- struct{}{}:
			default:
			}
		}
		srv := &api.MerchantServer{Merchant: m, Auth: a, Static: staticHandler(c.static), Client: client, Changed: notify}
		if *source != "" {
			srv.CatalogSource = &market.CatalogSource{Source: *source, TokenEnv: *sourceToken}
		}
		var wg sync.WaitGroup
		defer wg.Wait()
		defer cancel()
		return runServer(ctx, c.addr, srv.NewMux(), func() {
			wg.Add(1)
			go func() {
				defer wg.Done()
				publish := func() {
					if c.directory != "" {
						if err := client.Publish(ctx, c.directory, m); err != nil && ctx.Err() == nil {
							log.Printf("directory registration: %v", err)
						}
					}
				}
				syncCatalog := func() {
					if srv.CatalogSource != nil {
						if err := m.SyncCatalog(ctx, *srv.CatalogSource, client.HTTP); err != nil {
							log.Printf("catalog sync: %v", err)
						}
					}
				}
				syncCatalog()
				publish()
				heartbeat := time.NewTicker(30 * time.Second)
				defer heartbeat.Stop()
				var syncTick <-chan time.Time
				if *syncEvery > 0 {
					t := time.NewTicker(*syncEvery)
					defer t.Stop()
					syncTick = t.C
				}
				for {
					select {
					case <-ctx.Done():
						return
					case <-changed:
						publish()
					case <-heartbeat.C:
						publish()
					case <-syncTick:
						syncCatalog()
						publish()
					}
				}
			}()
		})
	}())
}

func printJSON(v any) {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

func cmdBuy(args []string) int {
	fs := flag.NewFlagSet("buy", flag.ExitOnError)
	var c commonFlags
	c.register(fs, "127.0.0.1:8080")
	server := fs.String("server", "", "buyer server URL; omit to run a local buyer")
	mandateFile := fs.String("mandate", "", "JSON file containing a buyer mandate")
	sku := fs.String("sku", "", "product SKU")
	quantity := fs.Int("quantity", 1, "quantity")
	maxPrice := fs.Int("max-price-cents", 0, "maximum unit price in cents")
	autoApprove := fs.Int("auto-approve-cents", 0, "automatic approval threshold in cents")
	requireApproval := fs.Bool("require-approval", false, "require human approval for any deal")
	currency := fs.String("currency", "USD", "currency code")
	warranty := fs.Int("min-warranty", 0, "minimum warranty in months")
	shipping := fs.Int("max-shipping", -1, "maximum shipping time in days")
	returns := fs.Int("min-returns", 0, "minimum return period in days")
	warrantyValue := fs.Int("warranty-value-cents", 0, "value of each additional warranty month in cents")
	shippingValue := fs.Int("shipping-value-cents", 0, "value of each day of faster shipping in cents")
	returnsValue := fs.Int("returns-value-cents", 0, "value of each additional return day in cents")
	preferWarranty := fs.Int("prefer-warranty", -1, "preferred warranty in months")
	preferShipping := fs.Int("prefer-shipping", -1, "preferred shipping time in days")
	preferReturns := fs.Int("prefer-returns", -1, "preferred return period in days")
	buyer := fs.String("buyer", "buyer-demo-001", "buyer agent ID")
	approve := fs.Bool("approve", false, "approve the deal if human approval is required")
	asJSON := fs.Bool("json", false, "print machine-readable JSON")
	var configs multiFlag
	fs.Var(&configs, "merchant-config", "JSON configuration for a locally hosted merchant (repeatable)")
	_ = fs.Parse(args)

	var n *engine.Negotiation
	err := func() error {
		var m agentbazaar.Mandate
		if *mandateFile != "" {
			if err := readFileJSON(*mandateFile, &m); err != nil {
				return err
			}
		} else {
			if *sku == "" || *maxPrice <= 0 {
				return errors.New("provide --mandate or both --sku and --max-price-cents")
			}
			m = agentbazaar.Mandate{
				SKU: *sku, Quantity: *quantity, MaxUnitPriceCents: *maxPrice,
				AutoApproveMaxCents: *autoApprove, RequireApproval: *requireApproval,
				Currency: *currency, MinWarrantyMonths: *warranty,
			}
			if *shipping >= 0 {
				m.MaxShippingDays = shipping
			}
			m.MinReturnsDays = *returns
			if *warrantyValue != 0 || *shippingValue != 0 || *returnsValue != 0 ||
				*preferWarranty >= 0 || *preferShipping >= 0 || *preferReturns >= 0 {
				p := &agentbazaar.TermPreferences{
					WarrantyMonthValueCents: *warrantyValue,
					ShippingDayValueCents:   *shippingValue,
					ReturnsDayValueCents:    *returnsValue,
				}
				if *preferWarranty >= 0 {
					p.PreferredWarrantyMonths = preferWarranty
				}
				if *preferShipping >= 0 {
					p.PreferredShippingDays = preferShipping
				}
				if *preferReturns >= 0 {
					p.PreferredReturnsDays = preferReturns
				}
				m.Preferences = p
			}
		}
		req := engine.CreateRequest{Mandate: &m, BuyerAgentID: *buyer, AutoRun: true}
		if *server != "" {
			buyerSet := false
			fs.Visit(func(f *flag.Flag) {
				if f.Name == "buyer" {
					buyerSet = true
				}
			})
			if !buyerSet {
				req.BuyerAgentID = ""
			}
			if err := market.ValidateURL(*server); err != nil {
				return err
			}
			client := market.NewHTTPClient(3 * time.Minute)
			key := os.Getenv("AGENT_BAZAAR_API_KEY")
			base := strings.TrimRight(*server, "/")
			n = &engine.Negotiation{}
			if err := market.DoJSON(context.Background(), client, http.MethodPost, base+"/v1/negotiations", key, req, n, nil); err != nil {
				return err
			}
			if n.Status == engine.StatusApprovalRequired && *approve {
				return market.DoJSON(context.Background(), client, http.MethodPost, base+"/v1/negotiations/"+n.ID+"/approve", key, nil, n, nil)
			}
			return nil
		}
		creds, err := c.loadCredentials()
		if err != nil {
			return err
		}
		db, err := openStore(c.db)
		if err != nil {
			return err
		}
		defer db.Close()
		adv, err := loadAdvisor()
		if err != nil {
			return err
		}
		opts := engine.Options{Store: db, DirectoryURL: c.directory, Credentials: creds, Timeout: c.timeout,
			DisableDemo: c.directory != "" || len(configs) > 0, Advisor: adv}
		for _, path := range configs {
			cfg, err := market.ReadConfig(path)
			if err != nil {
				return err
			}
			opts.Merchants = append(opts.Merchants, cfg)
		}
		eng, err := engine.Open(opts)
		if err != nil {
			return err
		}
		n, err = eng.Create(req)
		if err != nil {
			return err
		}
		if n.Status == engine.StatusApprovalRequired && *approve {
			n, err = eng.Approve(n.ID)
		}
		return err
	}()
	if err != nil {
		return report(err)
	}
	if *asJSON {
		printJSON(n)
	} else {
		fmt.Printf("Negotiation: %s\nStatus:      %s\n", n.ID, n.Status)
		for _, step := range n.Steps {
			fmt.Printf("[%s] %s\n", step.Kind, step.Summary)
		}
		if n.Deal != nil {
			fmt.Printf("Deal record: %s\n", n.Deal.RecordHash)
			fmt.Printf("Signatures verified: %v\n", agentbazaar.VerifySignatures(n.Deal) == nil)
		}
		if n.PlainEnglish != "" {
			fmt.Println(n.PlainEnglish)
		}
	}
	if n.Status == engine.StatusCompleted {
		return 0
	}
	return 1
}

func cmdDecision(command string, args []string) int {
	fs := flag.NewFlagSet(command, flag.ExitOnError)
	server := fs.String("server", "", "buyer server URL")
	dbPath := fs.String("db", os.Getenv("AGENT_BAZAAR_DB"), "local SQLite database (stop the server before using its database)")
	_ = fs.Parse(args)
	return report(func() error {
		if fs.NArg() != 1 {
			return fmt.Errorf("usage: agent-bazaar %s [--server URL | --db FILE] NEGOTIATION_ID", command)
		}
		id := fs.Arg(0)
		var n *engine.Negotiation
		if *server != "" {
			if err := market.ValidateURL(*server); err != nil {
				return err
			}
			n = &engine.Negotiation{}
			client := market.NewHTTPClient(time.Minute)
			if err := market.DoJSON(context.Background(), client, http.MethodPost,
				strings.TrimRight(*server, "/")+"/v1/negotiations/"+id+"/"+command,
				os.Getenv("AGENT_BAZAAR_API_KEY"), nil, n, nil); err != nil {
				return err
			}
		} else {
			if *dbPath == "" {
				return errors.New("--server or --db is required")
			}
			db, err := store.Open(*dbPath)
			if err != nil {
				return err
			}
			defer db.Close()
			creds := market.Credentials{Directory: os.Getenv("AGENT_BAZAAR_DIRECTORY_KEY"), Default: os.Getenv("AGENT_BAZAAR_MERCHANT_KEY")}
			eng, err := engine.Open(engine.Options{Store: db, Credentials: creds, DirectoryURL: os.Getenv("AGENT_BAZAAR_DIRECTORY")})
			if err != nil {
				return err
			}
			if command == "approve" {
				n, err = eng.Approve(id)
			} else {
				n, err = eng.Decline(id)
			}
			if err != nil {
				return err
			}
		}
		printJSON(n)
		return nil
	}())
}

func cmdVerify(args []string) int {
	return report(func() error {
		if len(args) != 1 {
			return errors.New("usage: agent-bazaar verify DEAL_FILE")
		}
		data, err := os.ReadFile(args[0])
		if err != nil {
			return err
		}
		var wrapper struct {
			Deal *agentbazaar.DealRecord `json:"deal"`
		}
		_ = json.Unmarshal(data, &wrapper)
		deal := wrapper.Deal
		if deal == nil {
			deal = &agentbazaar.DealRecord{}
			if err := json.Unmarshal(data, deal); err != nil {
				return err
			}
		}
		if err := agentbazaar.VerifySignatures(deal); err != nil {
			return err
		}
		fmt.Println("Deal hash and both signatures are valid.")
		return nil
	}())
}
