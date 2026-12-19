import { useState } from "react";
import { Link } from "react-router-dom";
import { ArrowRight, Check, Copy } from "lucide-react";

const lifecycle = [
  {
    label: "Mandate",
    body: "Set hard and soft bounds: SKU, max price, auto-approve cap, warranty, shipping, expiry, allowed agent.",
    artifact: "maxUnitPriceCents: 8500",
  },
  {
    label: "Negotiate",
    body: "Buyer agent exchanges structured acts — offer, counteroffer, accept — with registered merchants.",
    artifact: 'kind: "counteroffer"',
  },
  {
    label: "Policy check",
    body: "Auto-approve under the soft cap; pause for human consent between soft and hard; reject with structured codes.",
    artifact: "APPROVAL_REQUIRED",
  },
  {
    label: "Scoped token",
    body: "Mint a single-use, merchant-locked, amount-capped payment token bound to the deal hash.",
    artifact: "ap_tok_…",
  },
  {
    label: "Receipt",
    body: "Seal a deterministic RFC 8785 + SHA-256 receipt either party can independently recompute.",
    artifact: "receiptHash: sha256",
  },
];

const requestSnippet = `{
  "scenarioId": "within-mandate",
  "mandate": {
    "sku": "WH-1000XM5",
    "maxUnitPriceCents": 8500,
    "autoApproveMaxCents": 8000,
    "minWarrantyMonths": 12
  }
}`;

const responseSnippet = `{
  "status": "completed",
  "payment": {
    "token": "ap_tok_9f2c…",
    "amountCents": 7400,
    "singleUse": true
  },
  "receipt": {
    "receiptHash": "87ed26be…",
    "dealHash": "a1c3…"
  }
}`;

const artifactSteps = [
  {
    label: "Mandate",
    primary: "WH-1000XM5",
    secondary: "max $85.00 · auto ≤ $80.00",
  },
  {
    label: "Winning deal",
    primary: "Budget Warehouse",
    secondary: "$74.00 · 12 mo · 5d ship",
  },
  {
    label: "Scoped token",
    primary: "ap_tok_9f2c1a…",
    secondary: "single-use · merchant-locked",
    mono: true,
  },
  {
    label: "Receipt",
    primary: "87ed26bee26b…",
    secondary: "SHA-256 verified",
    mono: true,
    verified: true,
  },
];

export function Overview() {
  const [copied, setCopied] = useState(false);

  const copyInstall = async () => {
    await navigator.clipboard.writeText("go run ./cmd/agentpay serve");
    setCopied(true);
    window.setTimeout(() => setCopied(false), 1600);
  };

  return (
    <main>
      <section className="mx-auto max-w-6xl px-4 pb-14 pt-10 sm:px-6 sm:pb-16 sm:pt-16">
        <div className="grid items-start gap-10 lg:grid-cols-[minmax(0,1.15fr)_minmax(280px,0.85fr)] lg:gap-12">
          <div>
            <p className="mb-4 font-mono text-[11px] font-medium uppercase tracking-[0.14em] text-accent">
              Agent Pay
            </p>
            <h1 className="text-[2rem] font-semibold leading-[1.12] tracking-tight text-ink sm:text-[2.75rem]">
              Let AI agents negotiate and pay on your behalf — strictly within limits you set, with a
              verifiable receipt.
            </h1>
            <p className="mt-5 max-w-xl text-[15px] leading-relaxed text-muted sm:text-[16px]">
              Mandates bound authority. Structured negotiation finds a deal. Policy checks decide
              auto-pay, human approval, or a hard reject. Then Agent Pay mints a scoped token and
              seals a receipt.
            </p>

            <div className="mt-8 flex flex-col gap-3 sm:flex-row sm:items-center">
              <Link
                to="/demo"
                className="inline-flex items-center justify-center gap-2 rounded-[5px] bg-accent px-4 py-2.5 text-[14px] font-medium text-white no-underline transition-opacity hover:opacity-90"
              >
                Try the Live Demo
                <ArrowRight className="h-4 w-4" />
              </Link>
              <Link
                to="/docs/quickstart"
                className="inline-flex items-center justify-center gap-2 rounded-[5px] border border-hairline bg-surface px-4 py-2.5 text-[14px] font-medium text-ink no-underline hover:bg-canvas"
              >
                5-minute Quickstart
              </Link>
            </div>

            <div className="mt-8 inline-flex max-w-full items-center gap-2 overflow-x-auto rounded-[5px] border border-hairline bg-surface px-3 py-2 font-mono text-[12px] text-ink">
              <span className="text-muted">$</span>
              <span className="whitespace-nowrap">go run ./cmd/agentpay serve</span>
              <button
                type="button"
                onClick={() => void copyInstall()}
                className="ml-2 inline-flex items-center gap-1 rounded-[4px] border border-hairline bg-canvas px-2 py-1 text-[11px] text-muted hover:text-ink"
              >
                {copied ? <Check className="h-3 w-3 text-accent" /> : <Copy className="h-3 w-3" />}
                {copied ? "Copied" : "Copy"}
              </button>
            </div>
          </div>

          {/* Compact product artifact — Mandate → Deal → Token → Receipt */}
          <aside className="surface overflow-hidden rounded-[6px]">
            <div className="border-b border-hairline bg-canvas px-4 py-2.5">
              <p className="font-mono text-[10px] uppercase tracking-[0.12em] text-muted">
                Live artifact
              </p>
              <p className="mt-0.5 text-[13px] font-medium text-ink">Mandate → Deal → Token → Receipt</p>
            </div>
            <ol className="divide-y divide-hairline">
              {artifactSteps.map((step, i) => (
                <li key={step.label} className="flex gap-3 px-4 py-3">
                  <span className="mt-0.5 font-mono text-[11px] tabular text-muted">
                    0{i + 1}
                  </span>
                  <div className="min-w-0 flex-1">
                    <div className="font-mono text-[10px] uppercase tracking-wide text-muted">
                      {step.label}
                    </div>
                    <div
                      className={[
                        "mt-0.5 truncate text-[13px] font-medium text-ink",
                        step.mono ? "font-mono text-[12px]" : "",
                        step.verified ? "text-accent" : "",
                      ].join(" ")}
                    >
                      {step.primary}
                    </div>
                    <div className="mt-0.5 font-mono text-[11px] text-muted">{step.secondary}</div>
                  </div>
                  {step.verified && (
                    <span className="mt-1 inline-flex h-5 shrink-0 items-center rounded-[4px] bg-accent-soft px-1.5 font-mono text-[10px] text-accent">
                      verified
                    </span>
                  )}
                </li>
              ))}
            </ol>
          </aside>
        </div>
      </section>

      <section className="border-y border-hairline bg-surface">
        <div className="mx-auto grid max-w-6xl gap-0 lg:grid-cols-2">
          <div className="border-b border-hairline px-4 py-12 sm:px-6 lg:border-b-0 lg:border-r">
            <p className="font-mono text-[11px] uppercase tracking-[0.12em] text-muted">Request</p>
            <h2 className="mt-3 text-[1.6rem] font-semibold tracking-tight">
              One POST starts the shopping trip
            </h2>
            <p className="mt-3 max-w-md text-[14px] leading-relaxed text-muted">
              Create a negotiation from a scenario or your own mandate. The engine runs merchant
              personas, policy checks, and optional human consent — then returns a scoped token and
              receipt.
            </p>
            <Link
              to="/docs/quickstart"
              className="mt-5 inline-flex items-center gap-1 text-[14px] font-medium text-accent no-underline"
            >
              View the docs <ArrowRight className="h-3.5 w-3.5" />
            </Link>
          </div>
          <div className="bg-code px-4 py-8 font-mono text-[12px] leading-relaxed text-[#d7dde3] sm:px-6">
            <div className="mb-4 flex items-center gap-3 text-[11px] uppercase tracking-[0.1em] text-[#8b95a1]">
              <span>Query</span>
              <span className="text-[#3d4652]">·</span>
              <span>POST /v1/negotiations</span>
            </div>
            <pre className="overflow-x-auto whitespace-pre-wrap break-words text-[#c8d0d8]">
              {requestSnippet}
            </pre>
            <div className="my-5 border-t border-[#2a323c]" />
            <div className="mb-4 text-[11px] uppercase tracking-[0.1em] text-[#8b95a1]">Response</div>
            <pre className="overflow-x-auto whitespace-pre-wrap break-words text-[#c8d0d8]">
              {responseSnippet}
            </pre>
          </div>
        </div>
      </section>

      <section className="mx-auto max-w-6xl px-4 py-16 sm:px-6">
        <p className="font-mono text-[11px] uppercase tracking-[0.12em] text-muted">Lifecycle</p>
        <h2 className="mt-2 text-[1.75rem] font-semibold tracking-tight">
          Five steps from mandate to receipt
        </h2>
        <p className="mt-2 max-w-2xl text-[15px] text-muted">
          Each step produces a real product artifact — not a metaphor.
        </p>

        <ol className="mt-10 divide-y divide-hairline border-y border-hairline">
          {lifecycle.map((step, i) => (
            <li
              key={step.label}
              className="grid gap-4 py-6 sm:grid-cols-[140px_1fr_220px] sm:items-start"
            >
              <div className="flex items-baseline gap-3">
                <span className="font-mono text-[12px] tabular text-muted">0{i + 1}</span>
                <span className="text-[15px] font-semibold">{step.label}</span>
              </div>
              <p className="text-[14px] leading-relaxed text-muted">{step.body}</p>
              <code className="rounded-[5px] border border-hairline bg-surface px-3 py-2 font-mono text-[12px] text-ink">
                {step.artifact}
              </code>
            </li>
          ))}
        </ol>
      </section>

      <section className="border-t border-hairline bg-surface">
        <div className="mx-auto flex max-w-6xl flex-col gap-6 px-4 py-14 sm:flex-row sm:items-end sm:justify-between sm:px-6">
          <div>
            <h2 className="text-[1.5rem] font-semibold tracking-tight">
              See it run against the Go engine
            </h2>
            <p className="mt-2 max-w-xl text-[14px] text-muted">
              The Live Demo workbench calls the same API as the CLI — one engine, zero drift.
            </p>
          </div>
          <Link
            to="/demo"
            className="inline-flex items-center gap-2 rounded-[5px] bg-ink px-4 py-2.5 text-[14px] font-medium text-canvas no-underline"
          >
            Open Live Demo <ArrowRight className="h-4 w-4" />
          </Link>
        </div>
      </section>
    </main>
  );
}
