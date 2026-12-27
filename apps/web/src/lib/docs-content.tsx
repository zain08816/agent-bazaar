import type { ReactNode } from "react";
import { Callout, CodeBlock, CodeTabs } from "../components/DocWidgets";

export type DocId =
  | "overview"
  | "quickstart"
  | "local-setup"
  | "mandates"
  | "agent-identity"
  | "negotiation-acts"
  | "approvals"
  | "deal-records"
  | "register-merchant"
  | "customize-policies"
  | "testing"
  | "errors";

type DocItem = { id: DocId; title: string };
type DocSection = { title: string; items: DocItem[] };

export const docSections: DocSection[] = [
  {
    title: "Getting Started",
    items: [
      { id: "overview", title: "Overview" },
      { id: "quickstart", title: "Quickstart" },
      { id: "local-setup", title: "Local Setup" },
    ],
  },
  {
    title: "Core Concepts",
    items: [
      { id: "mandates", title: "Mandates & Limits" },
      { id: "agent-identity", title: "Agent Identity" },
      { id: "negotiation-acts", title: "Structured Negotiation Acts" },
      { id: "approvals", title: "Human-in-the-Loop Approvals" },
      { id: "deal-records", title: "Deal Records" },
    ],
  },
  {
    title: "Guides",
    items: [
      { id: "register-merchant", title: "Merchant Directory" },
      { id: "customize-policies", title: "Customizing Policies" },
      { id: "testing", title: "Testing & Scenarios" },
      { id: "errors", title: "Error Codes Reference" },
    ],
  },
];

type DocPage = {
  id: DocId;
  section: string;
  title: string;
  lede: string;
  body: ReactNode;
};

const docs: DocPage[] = [
  {
    id: "overview",
    section: "Getting Started",
    title: "What Agent Bazaar does",
    lede: "Buyer and merchant agents negotiate prices and terms within limits defined by each side.",
    body: (
      <>
        <p>
          Agent Bazaar is an open-source toolkit for agent-to-agent negotiation. A buyer agent
          receives a <strong>mandate</strong>, discovers merchants, and exchanges structured offers
          with them. Each merchant follows its own pricing policy. The buyer selects the best
          eligible offer and records the agreement in a <strong>deal record</strong>.
        </p>
        <Callout>
          Agent Bazaar is experimental software. The demos run rule-based agents in a single process.
        </Callout>
        <h2 className="text-[1.15rem] font-semibold">Negotiation lifecycle</h2>
        <ol className="list-decimal space-y-2 pl-5 text-muted">
          <li>
            <span className="text-ink">Mandate</span> — Define the product, maximum price, approval
            threshold, warranty, and shipping requirements.
          </li>
          <li>
            <span className="text-ink">Discovery</span> — Find merchants through the merchant directory.
          </li>
          <li>
            <span className="text-ink">Negotiation</span> — Exchange offers and counteroffers with
            Premium Audio Co, Budget Electronics, and Warranty Plus Shop.
          </li>
          <li>
            <span className="text-ink">Selection</span> — Choose the lowest-priced offer that satisfies
            the mandate, requesting human approval if the price exceeds the automatic threshold.
          </li>
          <li>
            <span className="text-ink">Deal record</span> — Record the agreed terms, participants, and
            transcript hash, and compute a SHA-256 hash of the record.
          </li>
        </ol>
      </>
    ),
  },
  {
    id: "quickstart",
    section: "Getting Started",
    title: "Quickstart",
    lede: "Start the server from the repository root with go run ./cmd/agent-bazaar serve.",
    body: (
      <>
        <h2 className="text-[1.15rem] font-semibold">1. Check the API</h2>
        <CodeTabs
          tabs={[
            {
              label: "curl",
              code: `curl -s http://127.0.0.1:8080/v1/health`,
            },
            {
              label: "Go",
              code: `go run ./cmd/agent-bazaar serve
# listening on 127.0.0.1:8080`,
            },
            {
              label: "TypeScript",
              code: `await fetch('/v1/health').then((r) => r.json());
// { ok: true, service: "agent-bazaar", ... }`,
            },
          ]}
          response={`{
  "ok": true,
  "service": "agent-bazaar",
  "time": "2026-12-19T12:00:00Z"
}`}
        />
        <h2 className="mt-8 text-[1.15rem] font-semibold">2. Create a negotiation</h2>
        <CodeTabs
          tabs={[
            {
              label: "curl",
              code: `curl -s -X POST http://127.0.0.1:8080/v1/negotiations \\
  -H 'Content-Type: application/json' \\
  -d '{
    "scenarioId": "within-mandate",
    "autoRun": true
  }'`,
            },
            {
              label: "Go",
              code: `eng := engine.New()
n, err := eng.Demo(engine.ScenarioWithinMandate, false)
if err != nil {
  log.Fatal(err)
}
if n.Deal != nil {
  fmt.Println(n.Deal.RecordHash)
}`,
            },
            {
              label: "TypeScript",
              code: `const n = await fetch('/v1/negotiations', {
  method: 'POST',
  headers: { 'Content-Type': 'application/json' },
  body: JSON.stringify({
    scenarioId: 'within-mandate',
    autoRun: true,
  }),
}).then((r) => r.json());

console.log(n.status, n.deal?.recordHash);`,
            },
          ]}
          response={`{
  "status": "completed",
  "winnerMerchantId": "merchant-budget",
  "deal": {
    "schema": "urn:agent-bazaar:negotiation:v1:deal-record",
    "transcriptHash": "a1d7a64b6d96…",
    "recordHash": "e5b29a2f5476…"
  }
}`}
        />
        <h2 className="mt-8 text-[1.15rem] font-semibold">3. Verify the deal record</h2>
        <CodeTabs
          tabs={[
            {
              label: "curl",
              code: `curl -s -X POST http://127.0.0.1:8080/v1/deals/verify \\
  -H 'Content-Type: application/json' \\
  -d '{
    "deal": { "...": "paste the deal object from step 2" }
  }'`,
            },
            {
              label: "Go",
              code: `ok, computed, err := agentbazaar.VerifyDealRecord(n.Deal)
if err != nil {
  log.Fatal(err)
}
fmt.Println(ok, computed)`,
            },
            {
              label: "TypeScript",
              code: `const res = await fetch('/v1/deals/verify', {
  method: 'POST',
  headers: { 'Content-Type': 'application/json' },
  body: JSON.stringify({ deal: n.deal }),
}).then((r) => r.json());

console.log(res.valid, res.computedHash);`,
            },
          ]}
          response={`{
  "valid": true,
  "recordHash": "e5b29a2f5476…",
  "computedHash": "e5b29a2f5476…",
  "verifiedAt": "2026-12-19T12:00:01Z"
}`}
        />
        <Callout>
          Open the Live Demo at <code className="font-mono text-[12px]">/demo</code> to step through
          a negotiation using the same engine.
        </Callout>
      </>
    ),
  },
  {
    id: "local-setup",
    section: "Getting Started",
    title: "Local Setup",
    lede: "Use Go 1.22 or later for the server and Node.js 22.12 or later for the web app.",
    body: (
      <>
        <h2 className="text-[1.15rem] font-semibold">Backend</h2>
        <CodeBlock
          code={`go test ./...
go vet ./...
go build -o agent-bazaar ./cmd/agent-bazaar
./agent-bazaar serve --addr 127.0.0.1:8080`}
        />
        <h2 className="mt-8 text-[1.15rem] font-semibold">Web app</h2>
        <CodeBlock
          code={`cd apps/web
npm ci
npm run dev          # proxies /v1 to port 8080
npm run build
npm run lint`}
        />
        <p className="text-muted">
          Serve the built web app from the repository root with{" "}
          <code className="font-mono text-[12px]">./agent-bazaar serve --static apps/web/dist</code>.
        </p>
        <h2 className="mt-8 text-[1.15rem] font-semibold">Python implementation</h2>
        <p className="text-muted">
          The original Python implementation remains available in{" "}
          <code className="font-mono text-[12px]">packages/</code>. Run its command-line demo with{" "}
          <code className="font-mono text-[12px]">python3 apps/demo/run_negotiation.py</code>.
        </p>
      </>
    ),
  },
  {
    id: "mandates",
    section: "Core Concepts",
    title: "Mandates & Limits",
    lede: "A mandate defines the terms a buyer agent may accept and when it must ask for approval.",
    body: (
      <>
        <CodeBlock
          code={`{
  "sku": "WH-1000XM5",
  "maxUnitPriceCents": 8500,
  "autoApproveMaxCents": 8000,
  "currency": "USD",
  "quantity": 1,
  "minWarrantyMonths": 12,
  "maxShippingDays": 7,
  "allowedAgentId": "buyer-demo-001",
  "expiresAt": "2026-12-31T00:00:00Z"
}`}
        />
        <ul className="list-disc space-y-2 pl-5 text-muted">
          <li>
            <span className="text-ink">Maximum price</span> — The buyer never accepts a unit price
            above <code className="font-mono text-[12px]">maxUnitPriceCents</code>.
          </li>
          <li>
            <span className="text-ink">Approval threshold</span> — If the selected price is above{" "}
            <code className="font-mono text-[12px]">autoApproveMaxCents</code> and within the maximum,
            the negotiation pauses for human approval. A value of zero or an omitted threshold
            disables this additional approval step.
          </li>
          <li>
            <span className="text-ink">Other terms</span> — The offer must match the SKU, currency,
            and quantity, and meet the minimum warranty and optional maximum shipping time.
          </li>
          <li>
            <span className="text-ink">Authorization</span> — Optional expiration and buyer agent
            restrictions are checked when the negotiation is created.
          </li>
        </ul>
      </>
    ),
  },
  {
    id: "agent-identity",
    section: "Core Concepts",
    title: "Agent Identity",
    lede: "Every negotiation names a buyer agent and a merchant agent. A mandate can restrict which buyer agent may use it.",
    body: (
      <>
        <p className="text-muted">
          If <code className="font-mono text-[12px]">allowedAgentId</code> is set and the buyer does
          not match, Agent Bazaar ends the negotiation with{" "}
          <code className="font-mono text-[12px]">AGENT_UNREGISTERED</code>. Agent identifiers are
          labels; the local server does not authenticate agents.
        </p>
        <CodeBlock
          code={`{
  "agentId": "buyer-demo-001",
  "name": "Demo Buyer",
  "role": "buyer"
}`}
        />
      </>
    ),
  },
  {
    id: "negotiation-acts",
    section: "Core Concepts",
    title: "Structured Negotiation Acts",
    lede: "Structured acts determine the state of a negotiation. Optional commentary does not change its terms.",
    body: (
      <>
        <p className="text-muted">
          The buyer opens a separate session with each merchant. Agents take turns sending offers
          and counteroffers until one party accepts or the negotiation ends.
        </p>
        <ul className="list-disc space-y-2 pl-5 text-muted">
          <li><code>offer</code> — Opens a session with proposed terms.</li>
          <li><code>counteroffer</code> — Replaces the previous offer and passes the turn.</li>
          <li><code>accept</code> — Accepts the latest offer and completes the session.</li>
          <li><code>reject</code> — Declines the current offer.</li>
          <li><code>withdraw</code> — Ends the session.</li>
        </ul>
        <p className="text-muted">
          Go acts use a flat JSON structure with <code>kind</code>, <code>actId</code>,{" "}
          <code>sessionId</code>, <code>round</code>, <code>sequence</code>, <code>sender</code>,
          and optional <code>inReplyTo</code>, <code>terms</code>, and <code>commentary</code>.
          The Python implementation uses the envelope format in{" "}
          <code>schemas/negotiation/v1/</code>. Both implementations share the goods terms and
          deal record formats.
        </p>
      </>
    ),
  },
  {
    id: "approvals",
    section: "Core Concepts",
    title: "Human Approval",
    lede: "When the selected offer exceeds the automatic approval threshold, the negotiation pauses with status approval_required.",
    body: (
      <>
        <CodeTabs
          tabs={[
            {
              label: "Approve",
              code: `curl -X POST http://127.0.0.1:8080/v1/negotiations/$ID/approve`,
            },
            {
              label: "Decline",
              code: `curl -X POST http://127.0.0.1:8080/v1/negotiations/$ID/decline`,
            },
          ]}
        />
        <p className="mt-4 text-muted">
          Approving creates the deal record. Declining ends the negotiation with status{" "}
          <code>declined</code>. Approval applies only to offers that satisfy every hard limit in
          the mandate.
        </p>
      </>
    ),
  },
  {
    id: "deal-records",
    section: "Core Concepts",
    title: "Deal Records",
    lede: "A completed negotiation produces a deal record containing the agreed terms and the participants.",
    body: (
      <>
        <CodeBlock code={`{
  "schema": "urn:agent-bazaar:negotiation:v1:deal-record",
  "sessionId": "sess_merchant-budget_6c18c13e",
  "contextId": "ctx_81021a9aa5c4",
  "acceptedActId": "act_e1d8b5c78104",
  "terms": {
    "dealType": "goods",
    "sku": "WH-1000XM5",
    "title": "Sony WH-1000XM5",
    "quantity": 1,
    "unitPriceCents": 7400,
    "currency": "USD",
    "warrantyMonths": 12,
    "shippingDays": 5,
    "returnsDays": 30
  },
  "parties": {
    "buyer": {
      "agentId": "buyer-demo-001"
    },
    "merchant": {
      "agentId": "merchant-budget"
    }
  },
  "transcriptHash": "a1d7a64b6d960899c2635aa9058440df2b655b6f27413f0af27180c135fd1b7d",
  "recordHash": "e5b29a2f5476ebd65dab01523d149b0e51222dca8ab0f515a83a547559dfb61c"
}`} />
        <p className="text-muted">
          <code>transcriptHash</code> covers the structured acts in the selected session, excluding
          commentary. <code>recordHash</code> covers the deal record itself, excluding{" "}
          <code>recordHash</code>. Both are SHA-256 hashes of compact JSON with sorted keys and
          escaped non-ASCII characters.
        </p>
        <p className="text-muted">
          Send the deal record to <code>POST /v1/deals/verify</code> in a <code>deal</code> field,
          or call <code>agentbazaar.VerifyDealRecord</code> in Go. These hashes detect changes to
          a record; they are unsigned and do not authenticate the participants.
        </p>
      </>
    ),
  },
  {
    id: "register-merchant",
    section: "Guides",
    title: "Merchant Directory",
    lede: "The Go server includes three sample merchants, each with its own pricing and terms.",
    body: (
      <>
        <ul className="list-disc space-y-2 pl-5 text-muted">
          <li><strong>Premium Audio Co</strong> — Higher prices and faster shipping.</li>
          <li><strong>Budget Electronics</strong> — Lower prices and standard shipping.</li>
          <li><strong>Warranty Plus Shop</strong> — A longer default warranty.</li>
        </ul>
        <CodeBlock
          code={`curl -s 'http://127.0.0.1:8080/v1/merchants?sku=WH-1000XM5'
curl -s 'http://127.0.0.1:8080/v1/merchants?q=warranty'`}
        />
        <p className="text-muted">
          The <code>sku</code> parameter matches a product exactly. The <code>q</code> parameter
          performs a case-insensitive search across merchant names, products, and tags.
        </p>
        <p className="text-muted">
          To add a merchant to the Go server, append a <code>Persona</code> to{" "}
          <code>Default()</code> in <code>internal/merchants/merchants.go</code> and restart the
          server. The Python directory service also supports registering merchants over HTTP.
        </p>
      </>
    ),
  },
  {
    id: "customize-policies",
    section: "Guides",
    title: "Customizing Policies",
    lede: "Each merchant defines its list price, minimum price, warranty limits, and shipping limits.",
    body: (
      <>
        <p className="text-muted">
          Edit the merchant definitions in <code>internal/merchants/merchants.go</code>. The{" "}
          <code>CounterTerms</code> function in the same file determines whether a merchant accepts
          an offer or responds with a counteroffer.
        </p>
        <p className="text-muted">
          To change the buyer's limits, pass mandate overrides when creating a negotiation or edit
          them in the Live Demo. For demonstration purposes, the server exposes merchant policies
          and includes them in the negotiation timeline.
        </p>
      </>
    ),
  },
  {
    id: "testing",
    section: "Guides",
    title: "Testing & Scenarios",
    lede: "Five scenarios demonstrate automatic acceptance, human approval, and rejected negotiations.",
    body: (
      <>
        <ul className="list-disc space-y-2 pl-5 text-muted">
          <li>
            <code className="font-mono text-[12px]">within-mandate</code> — automatic acceptance and a deal record
          </li>
          <li>
            <code className="font-mono text-[12px]">needs-approval</code> — pauses for human approval
          </li>
          <li>
            <code className="font-mono text-[12px]">hard-cap-exceeded</code> —{" "}
            <code className="font-mono text-[12px]">MANDATE_EXCEEDED</code>
          </li>
          <li>
            <code className="font-mono text-[12px]">expired-mandate</code> —{" "}
            <code className="font-mono text-[12px]">MANDATE_EXPIRED</code>
          </li>
          <li>
            <code className="font-mono text-[12px]">unknown-agent</code> —{" "}
            <code className="font-mono text-[12px]">AGENT_UNREGISTERED</code>
          </li>
        </ul>
        <p className="mt-4 text-muted">
          Run <code className="font-mono text-[12px]">go test ./...</code> for unit and HTTP coverage.
        </p>
      </>
    ),
  },
  {
    id: "errors",
    section: "Guides",
    title: "Error Codes Reference",
    lede: "HTTP errors use the envelope { error: { code, message, details } }. Negotiation failures are also reported in the negotiation's error field.",
    body: (
      <>
        <div className="overflow-x-auto rounded-[6px] border border-bg2">
          <table className="w-full text-left text-[13px]">
            <thead className="border-b border-bg2 bg-bg0s font-mono text-[11px] uppercase tracking-wide text-fg4">
              <tr>
                <th className="px-3 py-2">Code</th>
                <th className="px-3 py-2">When</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-bg2">
              {[
                ["MANDATE_EXCEEDED", "No offer satisfies the buyer mandate"],
                ["MANDATE_EXPIRED", "expiresAt is in the past"],
                ["AGENT_UNREGISTERED", "Buyer agent not on allow-list"],
                ["IDEMPOTENCY_CONFLICT", "Idempotency key reused with a different maximum price"],
                ["POLICY_VIOLATION", "Offer violates a merchant policy"],
                ["DECLINED", "User declined the selected offer"],
                ["NOT_FOUND", "Unknown negotiation ID"],
                ["INVALID_REQUEST", "Malformed body or wrong state transition"],
              ].map(([code, when]) => (
                <tr key={code}>
                  <td className="px-3 py-2 font-mono text-[12px] text-brass-bright">{code}</td>
                  <td className="px-3 py-2 text-fg3">{when}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </>
    ),
  },
];

export function getDoc(id: string): DocPage {
  return docs.find((d) => d.id === id) ?? docs[0]!;
}
