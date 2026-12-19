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
    body: "Buyer agent haggling across bazaar stalls — offer, counteroffer, accept — with registered merchants.",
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
    body: "Seal a deterministic RFC 8785 + SHA-256 parchment receipt either party can independently recompute.",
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

export function Overview() {
  const [copied, setCopied] = useState(false);

  const copyInstall = async () => {
    await navigator.clipboard.writeText("go run ./cmd/agentpay serve");
    setCopied(true);
    window.setTimeout(() => setCopied(false), 1600);
  };

  return (
    <main>
      <section className="mx-auto max-w-6xl px-4 pb-12 pt-10 sm:px-6 sm:pb-14 sm:pt-14">
        <div className="grid items-start gap-8 lg:grid-cols-[minmax(0,1.1fr)_minmax(300px,0.9fr)] lg:gap-10">
          <div>
            <span className="plaque mb-4">Lantern-lit bazaar</span>
            <h1 className="font-display max-w-2xl text-[2rem] font-semibold leading-[1.15] text-fg sm:text-[2.65rem]">
              Let AI agents negotiate and pay on your behalf — strictly within limits you set, with a
              verifiable receipt.
            </h1>
            <p className="mt-5 max-w-xl text-[15px] leading-relaxed text-fg3 sm:text-[16px]">
              Mandates bound authority. Your buyer agent haggles across merchant stalls. Policy
              checks decide auto-pay, human approval, or a hard reject. Then Agent Pay mints a scoped
              token and stamps a parchment receipt.
            </p>

            <div className="mt-8 flex flex-col gap-3 sm:flex-row sm:items-center">
              <Link to="/demo" className="btn btn-brass no-underline">
                Enter the Live Demo
                <ArrowRight className="h-4 w-4" />
              </Link>
              <Link to="/docs/quickstart" className="btn btn-timber no-underline">
                5-minute Quickstart
              </Link>
            </div>

            <div className="tray mt-8 inline-flex max-w-full items-center gap-2 overflow-x-auto rounded-[5px] px-3 py-2 font-mono text-[12px] text-fg2">
              <span className="text-fg4">$</span>
              <span className="whitespace-nowrap text-brass-bright">go run ./cmd/agentpay serve</span>
              <button
                type="button"
                onClick={() => void copyInstall()}
                className="btn-timber ml-2 inline-flex items-center gap-1 rounded-[4px] px-2 py-1 text-[11px]"
              >
                {copied ? <Check className="h-3 w-3 text-moss-bright" /> : <Copy className="h-3 w-3" />}
                {copied ? "Copied" : "Copy"}
              </button>
            </div>
          </div>

          {/* Parchment mandate → receipt artifact */}
          <aside className="parchment parchment-edge rounded-[4px] px-4 pb-5 pt-4">
            <div className="mb-3 flex items-start justify-between gap-3">
              <div>
                <p className="font-mono text-[10px] font-semibold uppercase tracking-[0.14em] text-[#7c6f64]">
                  Merchant ledger slip
                </p>
                <p className="font-display mt-0.5 text-[15px] font-semibold text-ink-dark">
                  Mandate → Deal → Token → Receipt
                </p>
              </div>
              <span className="seal">Verified</span>
            </div>
            <ol className="space-y-3 border-t border-dashed border-[#d5c4a1] pt-3">
              {[
                { n: "01", label: "Mandate", primary: "WH-1000XM5", secondary: "max $85.00 · auto ≤ $80.00" },
                {
                  n: "02",
                  label: "Winning stall",
                  primary: "Budget Warehouse",
                  secondary: "$74.00 · 12 mo · 5d ship",
                },
                {
                  n: "03",
                  label: "Scoped token",
                  primary: "ap_tok_9f2c1a…",
                  secondary: "single-use · merchant-locked",
                  mono: true,
                },
                {
                  n: "04",
                  label: "Receipt hash",
                  primary: "87ed26bee26b…",
                  secondary: "SHA-256 recomputed · match",
                  mono: true,
                },
              ].map((row) => (
                <li key={row.n} className="flex gap-3">
                  <span className="font-mono text-[11px] tabular text-[#7c6f64]">{row.n}</span>
                  <div className="min-w-0 flex-1">
                    <div className="font-mono text-[10px] uppercase tracking-wide text-[#7c6f64]">
                      {row.label}
                    </div>
                    <div
                      className={[
                        "mt-0.5 truncate text-[13px] font-semibold text-ink-dark",
                        row.mono ? "font-mono text-[12px]" : "font-display",
                      ].join(" ")}
                    >
                      {row.primary}
                    </div>
                    <div className="mt-0.5 font-mono text-[11px] text-[#665c54]">{row.secondary}</div>
                  </div>
                </li>
              ))}
            </ol>
          </aside>
        </div>
      </section>

      <section className="border-y border-bg2 bg-bg0">
        <div className="mx-auto grid max-w-6xl gap-0 lg:grid-cols-2">
          <div className="border-b border-bg2 px-4 py-12 sm:px-6 lg:border-b-0 lg:border-r">
            <p className="font-mono text-[11px] uppercase tracking-[0.12em] text-brass">Request</p>
            <h2 className="font-display mt-3 text-[1.55rem] font-semibold text-fg">
              One POST opens the bazaar
            </h2>
            <p className="mt-3 max-w-md text-[14px] leading-relaxed text-fg3">
              Create a negotiation from a scenario or your own mandate. The engine runs merchant
              stalls, policy checks, and optional human consent — then returns a scoped token and
              stamped receipt.
            </p>
            <Link
              to="/docs/quickstart"
              className="mt-5 inline-flex items-center gap-1 text-[14px] font-medium text-brass-bright no-underline hover:text-brass"
            >
              View the docs <ArrowRight className="h-3.5 w-3.5" />
            </Link>
          </div>
          <div className="tray px-4 py-8 font-mono text-[12px] leading-relaxed text-fg2 sm:px-6">
            <div className="mb-4 flex items-center gap-3 text-[11px] uppercase tracking-[0.1em] text-brass">
              <span>Query</span>
              <span className="text-bg3">·</span>
              <span>POST /v1/negotiations</span>
            </div>
            <pre className="overflow-x-auto whitespace-pre-wrap break-words text-fg2">{requestSnippet}</pre>
            <div className="my-5 border-t border-bg2" />
            <div className="mb-4 text-[11px] uppercase tracking-[0.1em] text-moss-bright">Response</div>
            <pre className="overflow-x-auto whitespace-pre-wrap break-words text-fg2">{responseSnippet}</pre>
          </div>
        </div>
      </section>

      <section className="mx-auto max-w-6xl px-4 py-14 sm:px-6">
        <p className="font-mono text-[11px] uppercase tracking-[0.12em] text-brass">Lifecycle</p>
        <h2 className="font-display mt-2 text-[1.7rem] font-semibold text-fg">
          Five steps from mandate to parchment
        </h2>
        <p className="mt-2 max-w-2xl text-[15px] text-fg3">
          Each step produces a real product artifact — not a metaphor.
        </p>

        <ol className="mt-10 divide-y divide-bg2 border-y border-bg2">
          {lifecycle.map((step, i) => (
            <li
              key={step.label}
              className="grid gap-4 py-6 sm:grid-cols-[140px_1fr_220px] sm:items-start"
            >
              <div className="flex items-baseline gap-3">
                <span className="font-mono text-[12px] tabular text-fg4">0{i + 1}</span>
                <span className="font-display text-[15px] font-semibold text-fg">{step.label}</span>
              </div>
              <p className="text-[14px] leading-relaxed text-fg3">{step.body}</p>
              <code className="surface-raised rounded-[4px] px-3 py-2 font-mono text-[12px] text-brass-bright">
                {step.artifact}
              </code>
            </li>
          ))}
        </ol>
      </section>

      <section className="border-t border-bg2 bg-bg0">
        <div className="mx-auto flex max-w-6xl flex-col gap-6 px-4 py-12 sm:flex-row sm:items-end sm:justify-between sm:px-6">
          <div>
            <h2 className="font-display text-[1.45rem] font-semibold text-fg">
              Walk the stalls against the Go engine
            </h2>
            <p className="mt-2 max-w-xl text-[14px] text-fg3">
              The Live Demo workbench calls the same API as the CLI — one engine, zero drift.
            </p>
          </div>
          <Link to="/demo" className="btn btn-moss no-underline">
            Open Live Demo <ArrowRight className="h-4 w-4" />
          </Link>
        </div>
      </section>
    </main>
  );
}
