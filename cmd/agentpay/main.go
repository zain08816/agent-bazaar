// Command agentpay is the Agent Pay CLI: serve the HTTP API and run terminal demos.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/zain08816/agent-bazaar/internal/api"
	"github.com/zain08816/agent-bazaar/internal/engine"
	"github.com/zain08816/agent-bazaar/pkg/agentpay"
)

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(2)
	}
	switch os.Args[1] {
	case "serve":
		os.Exit(cmdServe(os.Args[2:]))
	case "demo":
		os.Exit(cmdDemo(os.Args[2:]))
	case "help", "-h", "--help":
		printUsage()
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n", os.Args[1])
		printUsage()
		os.Exit(2)
	}
}

func printUsage() {
	fmt.Fprintf(os.Stderr, `Agent Pay — negotiate and pay within mandate limits, with a verifiable receipt.

Usage:
  agentpay serve [--addr :8080] [--static apps/web/dist]
  agentpay demo [--scenario within-mandate] [--json] [--approve]

Scenarios:
  within-mandate       auto-pay happy path
  needs-approval       pauses for human consent (use --approve in CLI)
  hard-cap-exceeded    every deal breaks the hard max
  expired-mandate      mandate already expired
  unknown-agent        buyer agent not on allow-list
`)
}

func cmdServe(args []string) int {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	addr := fs.String("addr", ":8080", "listen address")
	static := fs.String("static", "", "optional directory of built web assets (apps/web/dist)")
	_ = fs.Parse(args)

	eng := engine.New()
	srv := &api.Server{Engine: eng}
	if *static != "" {
		dir := *static
		if !filepath.IsAbs(dir) {
			if wd, err := os.Getwd(); err == nil {
				dir = filepath.Join(wd, dir)
			}
		}
		fs := http.FileServer(http.Dir(dir))
		srv.Static = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.HasPrefix(r.URL.Path, "/v1/") {
				http.NotFound(w, r)
				return
			}
			// SPA fallback: serve index.html for non-file routes.
			path := filepath.Join(dir, filepath.Clean(r.URL.Path))
			if info, err := os.Stat(path); err != nil || info.IsDir() {
				http.ServeFile(w, r, filepath.Join(dir, "index.html"))
				return
			}
			fs.ServeHTTP(w, r)
		})
	}

	fmt.Printf("Agent Pay listening on http://127.0.0.1%s\n", normalizeAddr(*addr))
	fmt.Printf("  GET  /v1/health\n")
	fmt.Printf("  GET  /v1/scenarios\n")
	fmt.Printf("  POST /v1/negotiations\n")
	if *static != "" {
		fmt.Printf("  SPA  %s\n", *static)
	}
	if err := http.ListenAndServe(*addr, srv.NewMux()); err != nil {
		fmt.Fprintf(os.Stderr, "serve error: %v\n", err)
		return 1
	}
	return 0
}

func normalizeAddr(addr string) string {
	if strings.HasPrefix(addr, ":") {
		return addr
	}
	return addr
}

func cmdDemo(args []string) int {
	fs := flag.NewFlagSet("demo", flag.ExitOnError)
	scenario := fs.String("scenario", string(engine.ScenarioWithinMandate), "scenario preset id")
	asJSON := fs.Bool("json", false, "print machine-readable JSON")
	approve := fs.Bool("approve", true, "auto-approve when scenario pauses for consent")
	_ = fs.Parse(args)

	eng := engine.New()
	n, err := eng.Demo(engine.ScenarioID(*scenario), *approve)
	if err != nil {
		fmt.Fprintf(os.Stderr, "demo error: %v\n", err)
		return 1
	}

	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		enc.SetEscapeHTML(false)
		_ = enc.Encode(n)
		if n.Status == engine.StatusCompleted {
			return 0
		}
		return 1
	}

	fmt.Println("Agent Pay — demo")
	fmt.Println(strings.Repeat("=", 48))
	fmt.Printf("Scenario:  %s\n", n.ScenarioID)
	fmt.Printf("Mandate:   %s · max %s · auto ≤ %s · warranty ≥ %d mo\n",
		n.Mandate.SKU,
		agentpay.FormatMoney(n.Mandate.MaxUnitPriceCents),
		agentpay.FormatMoney(n.Mandate.AutoApproveMaxCents),
		n.Mandate.MinWarrantyMonths,
	)
	fmt.Printf("Buyer:     %s\n", n.BuyerAgentID)
	fmt.Printf("Status:    %s\n", n.Status)
	fmt.Println()
	fmt.Println("Timeline")
	fmt.Println(strings.Repeat("-", 48))
	for _, step := range n.Steps {
		prefix := step.MerchantName
		if prefix == "" {
			prefix = "system"
		}
		fmt.Printf("[%s] %s — %s\n", prefix, step.Kind, step.Summary)
		if step.Detail != "" && step.Detail != step.Summary {
			fmt.Printf("         %s\n", step.Detail)
		}
	}
	fmt.Println()
	if n.Payment != nil {
		fmt.Printf("Token:     %s\n", n.Payment.Token)
		fmt.Printf("Amount:    %s %s\n", agentpay.FormatMoney(n.Payment.AmountCents), n.Payment.Currency)
	}
	if n.Receipt != nil {
		fmt.Printf("Receipt:   %s\n", n.Receipt.ReceiptHash)
		ok, _, _ := agentpay.VerifyReceipt(n.Receipt)
		fmt.Printf("Verified:  %v\n", ok)
	}
	if n.Error != nil {
		fmt.Printf("Error:     %s — %s\n", n.Error.Code, n.Error.Message)
	}
	if n.PlainEnglish != "" {
		fmt.Println()
		fmt.Println(n.PlainEnglish)
	}
	fmt.Printf("\nFinished at %s\n", time.Now().UTC().Format(time.RFC3339))
	if n.Status == engine.StatusCompleted {
		return 0
	}
	return 1
}
