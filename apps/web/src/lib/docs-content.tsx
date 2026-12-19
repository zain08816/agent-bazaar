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
  | "scoped-tokens"
  | "receipts"
  | "register-merchant"
  | "customize-policies"
  | "webhooks"
  | "testing"
  | "errors";

type DocItem = { id: DocId; title: string };
type DocSection = { title: string; items: DocItem[] };

export const docSections: DocSection[] = [
  {
    title: "Getting Started",
    items: [
      { id: "overview", title: "Overview" },
      { id: "quickstart", title: "5-Minute Quickstart" },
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
      { id: "scoped-tokens", title: "Scoped Payment Tokens" },
      { id: "receipts", title: "Verifiable Receipts" },
    ],
  },
  {
    title: "Guides",
    items: [
      { id: "register-merchant", title: "Registering a Merchant Agent" },
      { id: "customize-policies", title: "Customizing Policies" },
      { id: "webhooks", title: "Handling Webhooks" },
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
    title: "What Agent Pay does",
    lede: "Let AI agents negotiate and pay on your behalf — strictly within limits you set, with a verifiable receipt.",
    body: (
      <>
        <p>
          Agent Pay is a sandbox protocol and Go engine for agentic commerce. You define a{" "}
          <strong>mandate</strong> (hard and soft bounds). A buyer agent negotiates structured acts
          with merchant agents. Policy checks decide auto-pay, human approval, or reject. Then the
          engine mints a <strong>scoped payment token</strong> and seals a{" "}
          <strong>verifiable receipt</strong>.
        </p>
        <Callout>
          Payments are simulated only. No real money, card networks, or Mastercard affiliation.
        </Callout>
        <h2 className="text-[1.15rem] font-semibold">End-to-end lifecycle</h2>
        <ol className="list-decimal space-y-2 pl-5 text-muted">
          <li>
            <span className="text-ink">Mandate</span> — SKU, max price, auto-approve cap, warranty,
            shipping, expiry, allowed agent.
          </li>
          <li>
            <span className="text-ink">Negotiation</span> — offer / counteroffer / accept / reject
            across Premium Direct, Budget Warehouse, Extended Care.
          </li>
          <li>
            <span className="text-ink">Policy & consent</span> — auto-approve,{" "}
            <code className="font-mono text-[12px]">APPROVAL_REQUIRED</code>, or structured errors.
          </li>
          <li>
            <span className="text-ink">Scoped token</span> — single-use{" "}
            <code className="font-mono text-[12px]">ap_tok_…</code> locked to merchant + amount +
            deal hash.
          </li>
          <li>
            <span className="text-ink">Receipt</span> — RFC 8785 canonical JSON + SHA-256 either
            party can recompute.
          </li>
        </ol>
      </>
    ),
  },
  {
    id: "quickstart",
    section: "Getting Started",
    title: "5-Minute Quickstart",
    lede: "From a clean checkout to a verified receipt in two commands — then call the same flow over HTTP.",
    body: (
      <>
        <h2 className="text-[1.15rem] font-semibold">1. Run the API</h2>
        <CodeTabs
          tabs={[
            {
              label: "curl",
              code: `curl -s http://127.0.0.1:8080/v1/health`,
            },
            {
              label: "Go",
              code: `go run ./cmd/agentpay serve
# listening on :8080`,
            },
            {
              label: "TypeScript",
              code: `await fetch('/v1/health').then((r) => r.json());
// { ok: true, service: "agentpay" }`,
            },
          ]}
          response={`{
  "ok": true,
  "service": "agentpay",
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
n, err := eng.Demo(engine.ScenarioWithinMandate, true)
if err != nil {
  log.Fatal(err)
}
fmt.Println(n.Payment.Token, n.Receipt.ReceiptHash)`,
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

console.log(n.payment.token, n.receipt.receiptHash);`,
            },
          ]}
          response={`{
  "status": "completed",
  "payment": {
    "token": "ap_tok_9f2c1a…",
    "amountCents": 7400,
    "singleUse": true
  },
  "receipt": {
    "receiptHash": "87ed26bee26b…",
    "dealHash": "a1c3f0…"
  }
}`}
        />
        <h2 className="mt-8 text-[1.15rem] font-semibold">3. Verify the receipt</h2>
        <CodeTabs
          tabs={[
            {
              label: "curl",
              code: `curl -s -X POST http://127.0.0.1:8080/v1/receipts/verify \\
  -H 'Content-Type: application/json' \\
  -d '{
    "receipt": { "...": "paste receipt object from step 2" }
  }'`,
            },
            {
              label: "Go",
              code: `ok, computed, err := agentpay.VerifyReceipt(n.Receipt)
if err != nil {
  log.Fatal(err)
}
fmt.Println(ok, computed)`,
            },
            {
              label: "TypeScript",
              code: `const res = await fetch('/v1/receipts/verify', {
  method: 'POST',
  headers: { 'Content-Type': 'application/json' },
  body: JSON.stringify({ receipt: n.receipt }),
}).then((r) => r.json());

console.log(res.valid, res.computedHash);`,
            },
          ]}
          response={`{
  "valid": true,
  "receiptHash": "87ed26bee26b…",
  "computedHash": "87ed26bee26b…",
  "verifiedAt": "2026-12-19T12:00:01Z"
}`}
        />
        <Callout>
          Open the Live Demo at <code className="font-mono text-[12px]">/demo</code> for step-by-step
          playback against this same engine.
        </Callout>
      </>
    ),
  },
  {
    id: "local-setup",
    section: "Getting Started",
    title: "Local Setup",
    lede: "Go 1.22+ for the engine; Node 20+ for the web app.",
    body: (
      <>
        <h2 className="text-[1.15rem] font-semibold">Backend</h2>
        <CodeBlock
          code={`go test ./...
go vet ./...
go build -o agentpay ./cmd/agentpay
./agentpay serve --addr :8080`}
        />
        <h2 className="mt-8 text-[1.15rem] font-semibold">Web app</h2>
        <CodeBlock
          code={`cd apps/web
npm install
npm run dev          # proxies /v1 → :8080
npm run build
npx tsc --noEmit`}
        />
        <p className="text-muted">
          Serve the built SPA from the Go binary with{" "}
          <code className="font-mono text-[12px]">agentpay serve --static apps/web/dist</code>.
        </p>
        <h2 className="mt-8 text-[1.15rem] font-semibold">Python prototype</h2>
        <p className="text-muted">
          The original Python packages under <code className="font-mono text-[12px]">packages/</code>{" "}
          and <code className="font-mono text-[12px]">apps/demo/</code> are archived reference
          prototypes. The primary backend is Go — prefer{" "}
          <code className="font-mono text-[12px]">cmd/agentpay</code> for all new work.
        </p>
      </>
    ),
  },
  {
    id: "mandates",
    section: "Core Concepts",
    title: "Mandates & Limits",
    lede: "A mandate is the authority you give a buyer agent — hard caps that must never break, and a soft auto-approve threshold.",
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
            <span className="text-ink">Hard max</span> — deals above{" "}
            <code className="font-mono text-[12px]">maxUnitPriceCents</code> are rejected with{" "}
            <code className="font-mono text-[12px]">MANDATE_EXCEEDED</code>.
          </li>
          <li>
            <span className="text-ink">Soft cap</span> — between auto-approve and hard max, the flow
            pauses for human consent.
          </li>
          <li>
            <span className="text-ink">Terms</span> — warranty floor, shipping ceiling, SKU, currency,
            quantity, expiry, allowed agent ID.
          </li>
        </ul>
      </>
    ),
  },
  {
    id: "agent-identity",
    section: "Core Concepts",
    title: "Agent Identity",
    lede: "Every negotiation names a buyer agent and a merchant agent. Mandates can allow-list a specific buyer.",
    body: (
      <>
        <p className="text-muted">
          If <code className="font-mono text-[12px]">allowedAgentId</code> is set and the caller
          does not match, Agent Pay returns{" "}
          <code className="font-mono text-[12px]">AGENT_UNREGISTERED</code> before any offer is sent.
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
    lede: "Chat persuades; structured acts bind. The session state machine enforces turn-taking.",
    body: (
      <>
        <p className="text-muted">
          Supported kinds: <code className="font-mono text-[12px]">offer</code>,{" "}
          <code className="font-mono text-[12px]">counteroffer</code>,{" "}
          <code className="font-mono text-[12px]">accept</code>,{" "}
          <code className="font-mono text-[12px]">reject</code>,{" "}
          <code className="font-mono text-[12px]">withdraw</code>. JSON Schemas live under{" "}
          <code className="font-mono text-[12px]">schemas/negotiation/v1/</code>.
        </p>
      </>
    ),
  },
  {
    id: "approvals",
    section: "Core Concepts",
    title: "Human-in-the-Loop Approvals",
    lede: "When a winning deal sits between the soft and hard caps, status becomes approval_required.",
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
          Decline mints nothing. Approve mints the scoped token and seals the receipt.
        </p>
      </>
    ),
  },
  {
    id: "scoped-tokens",
    section: "Core Concepts",
    title: "Scoped Payment Tokens",
    lede: "A simulated single-use credential bound to merchant, amount, SKU, and deal hash.",
    body: (
      <>
        <CodeBlock
          code={`{
  "token": "ap_tok_9f2c1a…",
  "dealHash": "a1c3…",
  "amountCents": 7400,
  "currency": "USD",
  "merchantAgentId": "merchant-budget",
  "singleUse": true,
  "status": "settled"
}`}
        />
        <Callout>These tokens never hit a real card network. They exist for demos and integration tests.</Callout>
      </>
    ),
  },
  {
    id: "receipts",
    section: "Core Concepts",
    title: "Verifiable Receipts",
    lede: "Receipts hash RFC 8785-style canonical JSON with SHA-256. Either party recomputes and compares.",
    body: (
      <>
        <p className="text-muted">
          Call <code className="font-mono text-[12px]">POST /v1/receipts/verify</code> with the
          receipt object, or use <code className="font-mono text-[12px]">agentpay.VerifyReceipt</code>{" "}
          in Go.
        </p>
      </>
    ),
  },
  {
    id: "register-merchant",
    section: "Guides",
    title: "Registering a Merchant Agent",
    lede: "Demo merchants live in internal/merchants. Each persona exposes a transparent policy.",
    body: (
      <>
        <p className="text-muted">
          Default personas: <strong>Premium Direct</strong>, <strong>Budget Warehouse</strong>,{" "}
          <strong>Extended Care</strong>. List them via{" "}
          <code className="font-mono text-[12px]">GET /v1/merchants</code>.
        </p>
      </>
    ),
  },
  {
    id: "customize-policies",
    section: "Guides",
    title: "Customizing Policies",
    lede: "MerchantPolicy sets list price, floor, warranty/shipping levers, and allowed term knobs.",
    body: (
      <>
        <p className="text-muted">
          Edit <code className="font-mono text-[12px]">internal/merchants/merchants.go</code> or pass
          mandate overrides when creating a negotiation from the Live Demo.
        </p>
      </>
    ),
  },
  {
    id: "webhooks",
    section: "Guides",
    title: "Handling Webhooks (Simulated)",
    lede: "Completed negotiations include a simulated payment.settled webhook payload on the negotiation object.",
    body: (
      <>
        <CodeBlock
          code={`{
  "type": "payment.settled",
  "data": {
    "negotiationId": "neg_…",
    "token": "ap_tok_…",
    "receiptHash": "…",
    "amountCents": 7400
  }
}`}
        />
      </>
    ),
  },
  {
    id: "testing",
    section: "Guides",
    title: "Testing & Scenarios",
    lede: "Five presets cover the happy path, human approval, hard reject, expiry, and unknown agents.",
    body: (
      <>
        <ul className="list-disc space-y-2 pl-5 text-muted">
          <li>
            <code className="font-mono text-[12px]">within-mandate</code> — auto-pay
          </li>
          <li>
            <code className="font-mono text-[12px]">needs-approval</code> — soft cap pause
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
    lede: "All errors use a structured envelope: { code, message, details }.",
    body: (
      <>
        <div className="overflow-x-auto rounded-[6px] border border-hairline">
          <table className="w-full text-left text-[13px]">
            <thead className="border-b border-hairline bg-canvas font-mono text-[11px] uppercase tracking-wide text-muted">
              <tr>
                <th className="px-3 py-2">Code</th>
                <th className="px-3 py-2">When</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-hairline">
              {[
                ["MANDATE_EXCEEDED", "Hard price/warranty/shipping/SKU rule failed"],
                ["MANDATE_EXPIRED", "expiresAt is in the past"],
                ["AGENT_UNREGISTERED", "Buyer agent not on allow-list"],
                ["IDEMPOTENCY_CONFLICT", "Same key, different mandate"],
                ["APPROVAL_REQUIRED", "Soft cap exceeded (status, not always error)"],
                ["DECLINED", "Human declined consent"],
                ["NOT_FOUND", "Unknown negotiation id"],
                ["INVALID_REQUEST", "Malformed body or wrong state transition"],
              ].map(([code, when]) => (
                <tr key={code}>
                  <td className="px-3 py-2 font-mono text-[12px]">{code}</td>
                  <td className="px-3 py-2 text-muted">{when}</td>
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
