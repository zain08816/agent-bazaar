import { motion, useReducedMotion } from "framer-motion";
import { useMemo, useState } from "react";
import type { FormEvent } from "react";
import { DEFAULT_MANDATE, money, runShoppingTrip } from "./lib/negotiate";
import type { DemoResult } from "./lib/negotiate";

const HERO_TICKER = [
  { who: "Buyer", text: "Offer WH-1000XM5", price: "$77.00" },
  { who: "Budget", text: "Accept · 24 mo warranty", price: "$77.00" },
  { who: "Premium", text: "Counter · floor holds", price: "$84.00" },
  { who: "Warranty+", text: "Counter · longer cover", price: "$77.40" },
  { who: "Deal", text: "recordHash sealed", price: "2314…ab5e" },
];

const STEPS = [
  {
    title: "Set a mandate",
    body: "SKU, max price, required warranty. The buyer agent cannot auto-accept outside these bounds.",
  },
  {
    title: "Discover merchants",
    body: "Directory returns Agent Cards for sellers who stock the SKU and speak the Bazaar extension.",
  },
  {
    title: "Haggle in parallel",
    body: "One shopping trip, many Tasks. Structured offers and counters bind; prose is optional commentary.",
  },
  {
    title: "Seal the deal",
    body: "Accept emits a Deal Record. Both sides recompute the same hash from the canonical transcript.",
  },
];

function App() {
  const reduceMotion = useReducedMotion();
  const [maxCents, setMaxCents] = useState(80);
  const [warranty, setWarranty] = useState(24);
  const [sku, setSku] = useState(DEFAULT_MANDATE.sku);
  const [result, setResult] = useState<DemoResult | null>(null);
  const [running, setRunning] = useState(false);

  const fade = useMemo(
    () =>
      reduceMotion
        ? { initial: false, animate: { opacity: 1 }, transition: { duration: 0 } }
        : {
            initial: { opacity: 0, y: 16 },
            animate: { opacity: 1, y: 0 },
            transition: { duration: 0.55, ease: [0.22, 1, 0.36, 1] as const },
          },
    [reduceMotion],
  );

  async function onRun(event?: FormEvent) {
    event?.preventDefault();
    setRunning(true);
    const next = await runShoppingTrip({
      sku,
      maxUnitPriceCents: Math.round(maxCents * 100),
      minWarrantyMonths: warranty,
      currency: "USD",
      quantity: 1,
    });
    setResult(next);
    setRunning(false);
  }

  return (
    <>
      <header className="site-header">
        <div className="shell site-header__inner">
          <a className="brand" href="#top">
            <span className="brand__mark" aria-hidden />
            Agent Bazaar
          </a>
          <nav className="nav" aria-label="Primary">
            <a href="#how">How it works</a>
            <a href="#demo">Live demo</a>
            <a href="#protocol">Protocol</a>
            <a href="#docs">Docs</a>
            <a className="nav__cta" href="#demo">
              Run a deal
            </a>
          </nav>
        </div>
      </header>

      <main id="top">
        <section className="hero">
          <div className="shell hero__grid">
            <motion.div {...fade}>
              <h1 className="hero__brand">
                Agent
                <span>Bazaar</span>
              </h1>
              <p className="hero__lede">
                Checkout protocols buy at list price. Agent Bazaar talks you down —
                buyer and merchant agents negotiate over A2A with structured offers as
                the contract.
              </p>
              <div className="hero__actions">
                <a className="btn btn--primary" href="#demo">
                  Negotiate live
                </a>
                <a className="btn btn--ghost" href="#docs">
                  Read the docs
                </a>
              </div>
              <p className="hero__meta">v1 demo · goods · Apache-2.0 · no payments</p>
            </motion.div>

            <motion.div
              className="hero-stage"
              aria-label="Sample offer timeline"
              initial={reduceMotion ? false : { opacity: 0, x: 24 }}
              animate={{ opacity: 1, x: 0 }}
              transition={{ duration: 0.7, delay: 0.12, ease: [0.22, 1, 0.36, 1] }}
            >
              <div className="hero-stage__label">Live offer strip · WH-1000XM5</div>
              <div className="ticker">
                {HERO_TICKER.map((row, index) => (
                  <motion.div
                    className="ticker__row"
                    key={row.who + row.text}
                    initial={reduceMotion ? false : { opacity: 0, y: 10 }}
                    animate={{ opacity: 1, y: 0 }}
                    transition={{ delay: 0.25 + index * 0.08, duration: 0.4 }}
                  >
                    <span className="ticker__who">{row.who}</span>
                    <span>{row.text}</span>
                    <span className="ticker__price">{row.price}</span>
                  </motion.div>
                ))}
              </div>
            </motion.div>
          </div>
        </section>

        <section className="section" id="how">
          <div className="shell split">
            <div>
              <p className="section__eyebrow">Problem</p>
              <h2 className="section__title">Haggling was missing from agentic commerce.</h2>
              <p className="section__copy">
                UCP, ACP, and AP2 cover discovery through payment. They do not cover
                bilateral counters, term tradeoffs, mandate limits, or a tamper-evident
                deal record. Agent Bazaar is the open negotiation layer between your
                buyer agent and my merchant agent.
              </p>
            </div>
            <ol className="steps">
              {STEPS.map((step, index) => (
                <li key={step.title}>
                  <div className="steps__num">{String(index + 1).padStart(2, "0")}</div>
                  <div>
                    <h3>{step.title}</h3>
                    <p>{step.body}</p>
                  </div>
                </li>
              ))}
            </ol>
          </div>
        </section>

        <section className="section section--ink">
          <div className="shell">
            <p className="section__eyebrow">Principle</p>
            <h2 className="section__title" style={{ maxWidth: "22ch" }}>
              Structured acts are the contract. Chat is theater.
            </h2>
            <p className="section__copy">
              LLMs suggest which lever to move. Deterministic code owns turn-taking,
              floors, mandates, and the Deal Record hash.
            </p>
          </div>
        </section>

        <section className="section" id="demo">
          <div className="shell">
            <p className="section__eyebrow">Interactive</p>
            <h2 className="section__title">Watch three merchants compete.</h2>
            <p className="section__copy">
              Same mandate, three policies: premium floor, budget discounter, warranty
              specialist. The buyer picks the lowest compliant price.
            </p>

            <form className="demo-panel" onSubmit={onRun}>
              <div className="demo-controls">
                <div className="field">
                  <label htmlFor="sku">SKU</label>
                  <input id="sku" value={sku} onChange={(e) => setSku(e.target.value)} />
                </div>
                <div className="field">
                  <label htmlFor="max">Max price (USD)</label>
                  <input
                    id="max"
                    type="number"
                    min={50}
                    max={120}
                    step={1}
                    value={maxCents}
                    onChange={(e) => setMaxCents(Number(e.target.value))}
                  />
                </div>
                <div className="field">
                  <label htmlFor="warranty">Min warranty (mo)</label>
                  <input
                    id="warranty"
                    type="number"
                    min={0}
                    max={36}
                    value={warranty}
                    onChange={(e) => setWarranty(Number(e.target.value))}
                  />
                </div>
                <button className="btn btn--primary" type="submit" disabled={running}>
                  {running ? "Negotiating…" : "Run negotiation"}
                </button>
              </div>

              {result && (
                <motion.div
                  initial={reduceMotion ? false : { opacity: 0 }}
                  animate={{ opacity: 1 }}
                >
                  <div className="timeline" aria-live="polite">
                    {result.timeline.map((item, index) => (
                      <motion.div
                        className="timeline__item"
                        key={`${item.merchantId}-${item.kind}-${index}`}
                        initial={reduceMotion ? false : { opacity: 0, y: 8 }}
                        animate={{ opacity: 1, y: 0 }}
                        transition={{ delay: Math.min(index * 0.03, 0.4) }}
                      >
                        <div className="timeline__merchant">{item.merchantName}</div>
                        <div className="timeline__kind">
                          {item.kind}
                          {item.commentary ? <span>{item.commentary}</span> : null}
                          {item.recordHash ? (
                            <span>hash {item.recordHash.slice(0, 16)}…</span>
                          ) : null}
                        </div>
                        <div className="timeline__price">
                          {item.terms ? money(item.terms.unitPriceCents) : "—"}
                        </div>
                      </motion.div>
                    ))}
                  </div>

                  <div className="winner">
                    {result.winnerName && result.winnerTerms ? (
                      <>
                        <div>
                          <strong>
                            Winner · {result.winnerName} · {money(result.winnerTerms.unitPriceCents)}
                          </strong>
                        </div>
                        <div className="muted" style={{ marginTop: "0.35rem" }}>
                          {result.winnerTerms.warrantyMonths} mo warranty · ships in{" "}
                          {result.winnerTerms.shippingDays}d
                        </div>
                        <div style={{ marginTop: "0.65rem" }}>
                          <code>{result.winnerHash}</code>
                        </div>
                      </>
                    ) : (
                      <strong>No mandate-compliant deal this run.</strong>
                    )}
                  </div>
                </motion.div>
              )}
            </form>
          </div>
        </section>

        <section className="section" id="protocol">
          <div className="shell split">
            <div>
              <p className="section__eyebrow">Protocol</p>
              <h2 className="section__title">Natural language persuades. Data parts bind.</h2>
              <p className="section__copy">
                Every commercial turn is a typed act in an A2A message data part.
                Turn-taking lives in code, not in prompts. Integer cents only.
              </p>
            </div>
            <div className="protocol">
              <pre className="codeblock">{`{
  "schema": "urn:agent-bazaar:negotiation:v1:counteroffer",
  "actId": "…",
  "sessionId": "task-…",
  "round": 2,
  "sequence": 2,
  "payload": {
    "terms": {
      "sku": "WH-1000XM5",
      "unitPriceCents": 7740,
      "currency": "USD",
      "warrantyMonths": 24
    }
  }
}`}</pre>
            </div>
          </div>
        </section>

        <section className="section" id="docs">
          <div className="shell">
            <p className="section__eyebrow">Docs</p>
            <h2 className="section__title">Start local in one command.</h2>
            <p className="section__copy">
              The Python CLI runs the same three-merchant trip with matching Deal Record
              hashes on both sides.
            </p>
            <pre className="codeblock">{`python apps/demo/run_negotiation.py \\
  --sku WH-1000XM5 --max-cents 8000 --warranty 24`}</pre>
            <div className="docs-grid" style={{ marginTop: "2rem" }}>
              <a className="doc-link" href="https://github.com/zain08816/agent-bazaar/blob/main/PLAN.md">
                <h3>Project plan</h3>
                <p>North star, phases, and locked v1 decisions.</p>
              </a>
              <a
                className="doc-link"
                href="https://github.com/zain08816/agent-bazaar/blob/main/docs/protocol.md"
              >
                <h3>Negotiation protocol</h3>
                <p>Acts, state machine, mandate, and deal records.</p>
              </a>
              <a
                className="doc-link"
                href="https://github.com/zain08816/agent-bazaar/blob/main/docs/architecture.md"
              >
                <h3>Architecture</h3>
                <p>Stack diagrams, sequences, and package map.</p>
              </a>
            </div>
          </div>
        </section>
      </main>

      <footer className="site-footer">
        <div className="shell site-footer__inner">
          <div>Agent Bazaar · open negotiation for A2A agents</div>
          <div>
            <a href="https://github.com/zain08816/agent-bazaar">GitHub</a>
            {" · "}
            Apache-2.0
          </div>
        </div>
      </footer>
    </>
  );
}

export default App;
