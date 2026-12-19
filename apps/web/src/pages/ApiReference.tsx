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
    desc: "List merchant personas and transparent policies.",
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
    desc: "Human consent — mint scoped token + receipt.",
    status: "200",
  },
  {
    method: "POST",
    path: "/v1/negotiations/{id}/decline",
    desc: "Human decline — no payment minted.",
    status: "200",
  },
  {
    method: "POST",
    path: "/v1/receipts/verify",
    desc: "Recompute SHA-256 over canonical receipt payload. Body: { receipt }.",
    status: "200",
  },
];

export function ApiReference() {
  return (
    <main className="mx-auto max-w-4xl px-4 py-10 sm:px-6">
      <p className="font-mono text-[11px] uppercase tracking-[0.12em] text-muted">API Reference</p>
      <h1 className="mt-2 text-[1.85rem] font-semibold tracking-tight">REST endpoints</h1>
      <p className="mt-3 max-w-2xl text-[15px] text-muted">
        JSON over HTTP. Errors return{" "}
        <code className="font-mono text-[12px]">{"{ error: { code, message, details } }"}</code>.
        Local CORS allows localhost origins.
      </p>

      <div className="mt-8 divide-y divide-hairline border-y border-hairline">
        {endpoints.map((ep) => (
          <div key={ep.path + ep.method} className="grid gap-2 py-5 sm:grid-cols-[100px_1fr_60px]">
            <span className="font-mono text-[12px] font-medium text-accent">{ep.method}</span>
            <div>
              <code className="font-mono text-[13px] text-ink">{ep.path}</code>
              <p className="mt-1 text-[13px] text-muted">{ep.desc}</p>
            </div>
            <span className="font-mono text-[12px] tabular text-muted">{ep.status}</span>
          </div>
        ))}
      </div>

      <h2 className="mt-10 text-[1.15rem] font-semibold">Example create body</h2>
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
