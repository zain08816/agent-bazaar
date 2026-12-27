import { useState } from "react";
import { Link } from "react-router-dom";
import { ArrowRight, Check, Copy } from "lucide-react";

const lifecycle = [
  {
    label: "Mandate",
    body: "Specify the product, maximum price, warranty, shipping requirements, and when approval is needed.",
    artifact: "maxUnitPriceCents: 8500",
  },
  {
    label: "Discovery",
    body: "Find merchants that sell the requested product through the merchant directory.",
    artifact: "GET /v1/merchants",
  },
  {
    label: "Negotiation",
    body: "The buyer exchanges structured offers and counteroffers with each merchant.",
    artifact: 'kind: "counteroffer"',
  },
  {
    label: "Selection",
    body: "The buyer selects the best offer that satisfies the mandate, requesting approval if required.",
    artifact: 'kind: "accept"',
  },
  {
    label: "Deal record",
    body: "The agreed terms, participants, and negotiation transcript are recorded with a SHA-256 hash.",
    artifact: "recordHash: SHA-256",
  },
];

const requestSnippet = `{
  "scenarioId": "within-mandate",
  "mandate": {
    "sku": "WH-1000XM5",
    "maxUnitPriceCents": 8500,
    "autoApproveMaxCents": 8000,
    "minWarrantyMonths": 12
  },
  "autoRun": true
}`;

const responseSnippet = `{
  "status": "completed",
  "winnerMerchantId": "merchant-budget",
  "deal": {
    "schema": "urn:agent-bazaar:negotiation:v1:deal-record",
    "recordHash": "87ed26be…"
  }
}`;

export function Overview() {
  const [copied, setCopied] = useState(false);

  const copyInstall = async () => {
    await navigator.clipboard.writeText("go run ./cmd/agent-bazaar serve");
    setCopied(true);
    window.setTimeout(() => setCopied(false), 1600);
  };

  return (
    <main>
      <section className="mx-auto max-w-6xl px-4 pb-12 pt-10 sm:px-6 sm:pb-14 sm:pt-14">
        <div className="grid items-start gap-8 lg:grid-cols-[minmax(0,1.1fr)_minmax(300px,0.9fr)] lg:gap-10">
          <div>
            <span className="plaque mb-4">Open-source agent negotiation</span>
            <h1 className="font-display max-w-2xl text-[2rem] font-semibold leading-[1.15] text-fg sm:text-[2.65rem]">
              Buyer and merchant agents negotiate prices and terms.
            </h1>
            <p className="mt-5 max-w-xl text-[15px] leading-relaxed text-fg3 sm:text-[16px]">
              Agent Bazaar lets a buyer agent discover merchants, exchange offers within
              limits you define, and record the agreed deal.
            </p>

            <div className="mt-8 flex flex-col gap-3 sm:flex-row sm:items-center">
              <Link to="/demo" className="btn btn-brass no-underline">
                Try the demo
                <ArrowRight className="h-4 w-4" />
              </Link>
              <Link to="/docs/quickstart" className="btn btn-timber no-underline">
                Quickstart
              </Link>
            </div>

            <div className="tray mt-8 inline-flex max-w-full items-center gap-2 overflow-x-auto rounded-[5px] px-3 py-2 font-mono text-[12px] text-fg2">
              <span className="text-fg4">$</span>
              <span className="whitespace-nowrap text-brass-bright">go run ./cmd/agent-bazaar serve</span>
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

          {/* Example negotiation */}
          <aside className="parchment parchment-edge rounded-[4px] px-4 pb-5 pt-4">
            <div className="mb-3 flex items-start justify-between gap-3">
              <div>
                <p className="font-mono text-[10px] font-semibold uppercase tracking-[0.14em] text-[#7c6f64]">
                  Example negotiation
                </p>
                <p className="font-display mt-0.5 text-[15px] font-semibold text-ink-dark">
                  Mandate → Negotiation → Deal
                </p>
              </div>
              <span className="seal">Agreed</span>
            </div>
            <ol className="space-y-3 border-t border-dashed border-[#d5c4a1] pt-3">
              {[
                { n: "01", label: "Mandate", primary: "WH-1000XM5", secondary: "max $85.00 · auto ≤ $80.00" },
                {
                  n: "02",
                  label: "Selected merchant",
                  primary: "Budget Electronics",
                  secondary: "$74.00 · 12 mo · 5d ship",
                },
                {
                  n: "03",
                  label: "Agreement",
                  primary: "Offer accepted",
                  secondary: "buyer and merchant agreed on terms",
                },
                {
                  n: "04",
                  label: "Deal record hash",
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
              Start a negotiation
            </h2>
            <p className="mt-3 max-w-md text-[14px] leading-relaxed text-fg3">
              Create a negotiation from a sample scenario or your own mandate. The server
              negotiates with the merchants, checks the buyer's limits, and returns the
              resulting deal record.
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
              <span>Request</span>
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
          From discovery to agreement
        </h2>
        <p className="mt-2 max-w-2xl text-[15px] text-fg3">
          Structured messages define each step of the negotiation.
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
              Run an interactive negotiation
            </h2>
            <p className="mt-2 max-w-xl text-[14px] text-fg3">
              Explore different scenarios and step through each offer using the same engine as the command-line demo.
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
