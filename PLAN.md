# Agent Bazaar — Project Plan

An open marketplace where buyer agents discover merchant agents and negotiate price and terms over [A2A](https://a2a-protocol.org/). Natural language is for persuasion; structured offers are the contract.

## North star

**Checkout protocols buy at list price. Agent Bazaar talks you down — openly, between your buyer agent and my merchant agent.**

v1 proves bilateral agent haggling end-to-end: mandate → discover → parallel structured negotiation → select winner → seal a tamper-evident Deal Record. No payments, no DIDs, no public multi-tenant marketplace.

### Locked product decisions

| Question | Decision | Rationale |
| --- | --- | --- |
| **Name** | `agent-bazaar` | URNs and package names already wired |
| **First deal type** | goods only | Headphones SKU is the golden path |
| **Directory** | centralized registry for demo | Search is required; Agent Card crawl later |
| **License** | Apache-2.0 | Aligns with A2A; already in `LICENSE` |
| **Initiator** | buyer opens | Merchant counters; either party may withdraw |
| **Winner rule** | lowest `unitPriceCents` among mandate-compliant deals | Ties → higher warranty → faster shipping |
| **Strategy in v1** | deterministic rule engine first | LLM optional plug-in; keeps hashes reproducible |
| **Human-in-the-loop UI** | Phase 3 | Phase 1 blocks auto-accept on mandate miss |

### Requirements in (v1)

- Structured acts bind; text parts are non-binding commentary
- Turn-taking enforced in `packages/protocol`, never by prompt
- Parallel negotiations under one shopping-trip `contextId`
- Offer timeline visible as typed acts
- Same transcript → identical Deal Record hash on both sides
- Buyer MUST NOT auto-accept terms that violate mandate

### Explicit non-goals (v1)

- Real payments / AP2 (stub `settlement_pending` only)
- DIDs, VCs, or legally binding contracts
- Public hosted multi-tenant marketplace
- A2CN wire compatibility (ideas only)
- Services deal type
- LLM required to run the demo

## Problem

Agentic commerce today (UCP, ACP, AP2) covers discovery → cart → checkout → payment. It does **not** cover bilateral haggling: counter-offers, term tradeoffs, mandate limits, or a tamper-evident deal record.

Enterprise buyers already negotiate via closed platforms (Pactum, Fairmarkit). There is no open, merchant-facing protocol for **your** buyer agent to talk to **my** merchant agent.

## Product vision (v1)

A **closed demo** that proves the loop:

1. Human sets a **mandate** (product, max price, required terms).
2. **Buyer agent** searches the directory, opens parallel negotiations with 2–3 merchant agents.
3. **Merchant agents** counter within policy (floor price, allowed term levers).
4. UI shows the **offer timeline** (structured JSON), not just chat.
5. Buyer agent picks the best deal; both sides emit a **Deal Record** artifact.

No real money, no legal binding, no DIDs in v1.

### Definition of done — first shippable demo (Phase 1)

From a clean checkout, one CLI command opens a buyer mandate against **at least one** merchant agent over A2A, prints each offer/counter/accept as structured JSON, ends in a COMPLETED Task with a Deal Record, and recomputes the same `recordHash` on both sides. Two merchants with different floors is the stretch goal for the same milestone; directory + web UI wait for Phase 2.

## Architecture

See **[docs/architecture.md](./docs/architecture.md)** for full diagrams (protocol stack, sequences, state machine, deployment).

High-level:

```
Human → Buyer Agent → Directory (discover merchants)
              ├── A2A + Bazaar extension → Merchant A
              ├── A2A + Bazaar extension → Merchant B
              └── A2A + Bazaar extension → Merchant C
                                              └── MCP → inventory / pricing
```

### Layers

| Layer | Responsibility |
| --- | --- |
| **A2A** | Transport: Agent Cards, Tasks, Messages, `input-required`, streaming |
| **Bazaar extension** | Typed negotiation acts in `data` parts (offer, counter, accept, reject) |
| **Directory** | Registry of merchant Agent Cards + product catalog index |
| **Policy engine** | Deterministic floor/ceiling checks (not LLM) |
| **LLM** | Strategy only: which lever to move, how to phrase the counter |

### What we are NOT building in v1

- Payment (AP2 / Stripe) — stub a `settlement_pending` state only
- Cross-org identity (DIDs, VCs) — use API keys + signed deal hashes
- Full A2CN compatibility — borrow ideas, define our own thin schema
- Public multi-tenant marketplace — local/demo only

## Negotiation protocol (Bazaar profile)

One A2A **Task** = one negotiation session. Same `taskId` until terminal state.

### States

```
invited → offering → countering ⇄ countering → accepted
                                      ↘ rejected
                                      ↘ withdrawn
                                      ↘ expired
                                      ↘ input_required  (human / mandate)
```

### Message acts (`data` part, `schema`: `urn:agent-bazaar:negotiation:v1`)

| Act | Purpose |
| --- | --- |
| `offer` | Opening or counter proposal |
| `accept` | Unconditional yes to the latest offer |
| `reject` | Decline without new terms |
| `withdraw` | End session with no deal |

### Terms (v1 — goods)

```json
{
  "sku": "WH-1000XM5",
  "quantity": 1,
  "unitPriceCents": 7900,
  "currency": "USD",
  "warrantyMonths": 24,
  "shippingDays": 3,
  "returnsDays": 30
}
```

### Rules (from A2CN, simplified)

- Strict **turn-taking**: only the party that received the last offer may respond commercially.
- **One response** per open offer: counter, accept, reject, or withdraw.
- **Integer money** only (cents).
- **Completed tasks are immutable**; refinements = new Task, same `contextId`.
- Text `parts` are non-binding; only `data` acts count.

### Agent Card extension

```json
{
  "uri": "https://agent-bazaar.dev/extensions/negotiate/v1",
  "required": false,
  "params": {
    "dealTypes": ["goods"],
    "directoryUrl": "https://directory.agent-bazaar.dev"
  }
}
```

## Repo layout

```
agent-bazaar/
├── PLAN.md                 ← this file
├── README.md
├── docs/
│   ├── architecture.md
│   └── protocol.md         ← normative schema + state machine
├── schemas/
│   └── negotiation/v1/     ← JSON Schema for acts + terms
├── packages/
│   ├── protocol/           ← validation, state machine (Python)
│   ├── directory/          ← FastAPI registry + search
│   ├── buyer-agent/
│   └── merchant-agent/
└── apps/
    └── demo/               ← CLI or minimal web UI for offer timeline
```

## Phases

### Phase 0 — Foundation (current)

- [x] Plan + protocol sketch + north-star decisions
- [x] JSON schemas for offer + goods terms
- [x] Python `NegotiationSession` state machine (happy path + turn tests)
- [x] GitHub repo public
- [x] JSON schemas for accept / reject / withdraw / deal-record
- [x] Deal hashing in `packages/protocol` (+ mandate/policy types)
- [x] Expanded session tests (reject, mandate/policy, currency lock, deal hash)

### Phase 1 — Two agents, one deal

- [x] Merchant agent (runtime + FastAPI negotiate endpoint + Agent Card + floor policy)
- [x] Buyer agent (mandate + rule-based strategy)
- [x] CLI demo: `run_negotiation.py --max-cents 8000 --warranty 24`
- [x] Deal Record artifact (SHA-256 of canonical JSON, both agent IDs)
- [x] Stretch: three merchants with different floors in one CLI run
- [x] Marketing/docs website with live in-browser demo (`apps/web`)

### Phase 2 — Mini marketplace

- [x] Directory service: register merchants, search by SKU/tag (FastAPI stub)
- [x] 3 merchant agents with different policies (premium / discounter / warranty-focused)
- [x] Parallel negotiations in one `contextId`; buyer picks winner
- [x] Web UI: offer timeline + mandate display (site live demo)
- [ ] Wire CLI buyer to HTTP directory + remote merchant `/negotiate` (today: in-process)

### Phase 3 — Human in the loop

- [ ] Mandate object on buyer side (max spend, required terms)
- [ ] `input-required` when offer exceeds mandate → human approve in UI
- [ ] Merchant-side policy engine extracted from prompts

### Phase 4 — Hardening (optional)

- [ ] Ed25519 signatures on deal records
- [ ] A2A extension URI registered / aligned with community
- [ ] Services deal type (SLA, timeline, revisions)
- [ ] AP2 handoff stub after `accepted`

## Tech choices

| Choice | Rationale |
| --- | --- |
| **Python 3.12+** | Best A2A SDK story (`a2a-sdk`), FastAPI for directory |
| **JSON Schema** | Portable act definitions; TS/Python codegen later |
| **FastAPI** | Directory + optional merchant HTTP in one stack |
| **No LLM vendor lock** | OpenAI-compatible API interface; mock for tests |

## Open questions (deferred)

Workshop items below are **settled** for v1 (see [Locked product decisions](#locked-product-decisions)). Reopen only if a demo blocker appears:

1. ~~**Name**~~ → `agent-bazaar`
2. ~~**First deal type**~~ → goods
3. ~~**Directory**~~ → centralized for demo
4. ~~**License**~~ → Apache-2.0

Still open for later phases (not blocking build):

- When to introduce LLM strategy vs keep rules-only for demos
- Whether Phase 2 web UI is React or a thinner static timeline
- AP2 handoff shape after `accepted` (Phase 4)

## Success criteria for v1 demo

- **Phase 1 bar:** ≥1 merchant negotiation completes with matching deal hashes and a structured timeline.
- **Phase 2 bar:** Two merchant agents counter differently on the same SKU; buyer runs both in parallel and selects lowest price meeting mandate.
- Every step visible as structured acts, not prose-only.
- Re-running the demo produces identical deal hashes for the same transcript.

## References

- [A2A Protocol](https://a2a-protocol.org/)
- [Life of a Task](https://a2a-protocol.org/latest/topics/life-of-a-task/) — `input-required`, `contextId`
- [A2A Discussion #1737](https://github.com/a2aproject/A2A/discussions/1737) — negotiation as extension
- [A2CN](https://a2cn.io/) — ideas to borrow, not to implement wholesale
- [UCP](https://ucp.dev/) / [AP2](https://ap2-protocol.org/) — downstream checkout/payment
