import { CodeBlock } from "../components/DocWidgets";

const endpoints = [
  {
    method: "GET",
    path: "/v1/health",
    desc: "Liveness check.",
    status: "200",
  },
  {
    method: "GET",
    path: "/v1/scenarios",
    desc: "List demo scenario presets with default mandates.",
    status: "200",
  },
  {
    method: "GET",
    path: "/v1/merchants",
    desc: "Discover merchants and their policies. Optional query parameters: sku and q.",
    status: "200",
  },
  {
    method: "POST",
    path: "/v1/negotiations",
    desc: "Create a negotiation. Body: scenarioId?, mandate?, buyerAgentId?, autoRun?, idempotencyKey?.",
    status: "201",
  },
  {
    method: "GET",
    path: "/v1/negotiations/{id}",
    desc: "Fetch negotiation state and revealed steps.",
    status: "200",
  },
  {
    method: "POST",
    path: "/v1/negotiations/{id}/step",
    desc: "Reveal the next planned step.",
    status: "200",
  },
  {
    method: "POST",
    path: "/v1/negotiations/{id}/run",
    desc: "Advance until approval_required or terminal state.",
    status: "200",
  },
  {
    method: "POST",
    path: "/v1/negotiations/{id}/approve",
    desc: "Approve the selected offer and create a deal record.",
    status: "200",
  },
  {
    method: "POST",
    path: "/v1/negotiations/{id}/decline",
    desc: "Decline the selected offer and end the negotiation.",
    status: "200",
  },
  {
    method: "POST",
    path: "/v1/deals/verify",
    desc: "Recompute the SHA-256 hash of a deal record. Body: { deal }.",
    status: "200",
  },
];

export function ApiReference() {
  return (
    <main className="mx-auto max-w-4xl px-4 py-10 sm:px-6">
      <p className="font-mono text-[11px] uppercase tracking-[0.12em] text-brass">API Reference</p>
      <h1 className="font-display mt-2 text-[1.85rem] font-semibold tracking-tight text-fg">
        REST endpoints
      </h1>
      <p className="mt-3 max-w-2xl text-[15px] text-fg3">
        JSON over HTTP. Errors return{" "}
        <code className="rounded bg-bg1 px-1 py-0.5 font-mono text-[12px] text-brass-bright">
          {"{ error: { code, message, details } }"}
        </code>
        . Local CORS allows localhost origins.
      </p>

      <div className="mt-8 divide-y divide-bg2 border-y border-bg2">
        {endpoints.map((ep) => (
          <div key={ep.path + ep.method} className="grid gap-2 py-5 sm:grid-cols-[100px_1fr_60px]">
            <span className="font-mono text-[12px] font-medium text-brass-bright">{ep.method}</span>
            <div>
              <code className="font-mono text-[13px] text-fg">{ep.path}</code>
              <p className="mt-1 text-[13px] text-fg3">{ep.desc}</p>
            </div>
            <span className="font-mono text-[12px] tabular text-fg4">{ep.status}</span>
          </div>
        ))}
      </div>

      <h2 className="font-display mt-10 text-[1.15rem] font-semibold text-fg">Example create body</h2>
      <div className="mt-3">
        <CodeBlock
          code={`{
  "scenarioId": "needs-approval",
  "mandate": {
    "maxUnitPriceCents": 9000,
    "autoApproveMaxCents": 7000,
    "minWarrantyMonths": 12
  },
  "autoRun": false,
  "idempotencyKey": "demo-key-1"
}`}
        />
      </div>
    </main>
  );
}
