// Command agent-bazaar is the Agent Bazaar CLI: serve the HTTP API and run terminal demos.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/zain08816/agent-bazaar/internal/auth"
	"github.com/zain08816/agent-bazaar/internal/engine"
	"github.com/zain08816/agent-bazaar/pkg/agentbazaar"
)

func main() {
	if err := loadSecretFiles(); err != nil {
		os.Exit(report(err))
	}
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(2)
	}
	switch os.Args[1] {
	case "serve":
		os.Exit(cmdServe(os.Args[2:]))
	case "demo":
		os.Exit(cmdDemo(os.Args[2:]))
	case "directory":
		os.Exit(cmdDirectory(os.Args[2:]))
	case "merchant":
		os.Exit(cmdMerchant(os.Args[2:]))
	case "buy":
		os.Exit(cmdBuy(os.Args[2:]))
	case "approve", "decline":
		os.Exit(cmdDecision(os.Args[1], os.Args[2:]))
	case "verify":
		os.Exit(cmdVerify(os.Args[2:]))
	case "healthcheck":
		os.Exit(cmdHealthcheck(os.Args[2:]))
	case "init-secrets":
		os.Exit(cmdInitSecrets(os.Args[2:]))
	case "keygen":
		fmt.Println(auth.Secret())
	case "help", "-h", "--help":
		printUsage()
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n", os.Args[1])
		printUsage()
		os.Exit(2)
	}
}

func printUsage() {
	fmt.Fprintf(os.Stderr, `Agent Bazaar — negotiate prices and terms between buyer and merchant agents.

Usage:
  agent-bazaar serve     [--addr 127.0.0.1:8080] [--db FILE] [--directory URL] [--static apps/web/dist]
  agent-bazaar directory [--addr 127.0.0.1:8090] [--db FILE]
  agent-bazaar merchant  --config FILE [--addr 127.0.0.1:8001] [--directory URL] [--db FILE]
  agent-bazaar buy       --sku SKU --max-price-cents N [options]
  agent-bazaar buy       --mandate FILE [--server URL] [--approve] [--json]
  agent-bazaar approve   [--server URL | --db FILE] NEGOTIATION_ID
  agent-bazaar decline   [--server URL | --db FILE] NEGOTIATION_ID
  agent-bazaar verify    DEAL_FILE
  agent-bazaar keygen
  agent-bazaar demo      [--scenario within-mandate] [--json] [--approve]

Run a command with --help to see its options.

Scenarios:
  within-mandate       complete a negotiation automatically
  needs-approval       request human approval (use --approve to approve)
  hard-cap-exceeded    all offers exceed the maximum price
  expired-mandate      mandate has expired
  unknown-agent        buyer agent is not permitted by the mandate
`)
}

func cmdDemo(args []string) int {
	fs := flag.NewFlagSet("demo", flag.ExitOnError)
	scenario := fs.String("scenario", string(engine.ScenarioWithinMandate), "scenario preset id")
	asJSON := fs.Bool("json", false, "print machine-readable JSON")
	approve := fs.Bool("approve", false, "approve the deal if human approval is required")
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

	fmt.Println("Agent Bazaar — negotiation demo")
	fmt.Println(strings.Repeat("=", 48))
	fmt.Printf("Scenario:  %s\n", n.ScenarioID)
	fmt.Printf("Mandate:   %s · max %s · auto ≤ %s · warranty ≥ %d mo\n",
		n.Mandate.SKU,
		agentbazaar.FormatMoney(n.Mandate.MaxUnitPriceCents),
		agentbazaar.FormatMoney(n.Mandate.AutoApproveMaxCents),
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
	if n.Deal != nil {
		t := n.Deal.Terms
		fmt.Printf("Agreed price: %s %s\n", agentbazaar.FormatMoney(t.UnitPriceCents), t.Currency)
		fmt.Printf("Deal record:  %s\n", n.Deal.RecordHash)
		ok, _, err := agentbazaar.VerifyDealRecord(n.Deal)
		fmt.Printf("Hash verified: %v\n", err == nil && ok)
	}
	if n.Status == engine.StatusApprovalRequired {
		fmt.Println("Run again with --approve to approve this deal.")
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
