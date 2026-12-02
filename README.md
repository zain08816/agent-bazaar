# Agent Bazaar

A marketplace where buyer agents discover merchant agents and **negotiate price and terms** using [A2A](https://a2a-protocol.org/) plus a thin negotiation extension.

> Checkout protocols buy at list price. Agent Bazaar talks you down.

## Status

**v1 demo ready** — protocol package, three merchant personas, buyer agent, CLI demo, and marketing/docs site. Not production-ready (no payments, no public multi-tenant hosting).

**North star:** Structured offers bind; chat persuades. Parallel haggling under one shopping-trip `contextId`. Matching Deal Record hashes on accept.

## Quick start

```bash
# Negotiation CLI (three merchants, one mandate)
PYTHONPATH=packages/protocol/src:packages/merchant-agent/src:packages/buyer-agent/src:apps/demo \
  python apps/demo/run_negotiation.py --sku WH-1000XM5 --max-cents 8000 --warranty 24

# Protocol tests
cd packages/protocol && PYTHONPATH=src python3 -m pytest tests/ -q

# Website
cd apps/web && npm install && npm run dev
```

See [docs/quickstart.md](./docs/quickstart.md).

## What this is

- **Directory** — find merchant agents and what they sell
- **Bazaar negotiation profile** — structured offers/counters/accepts in A2A-shaped `data` parts
- **Buyer + merchant agents** — deterministic strategy + policy (LLM optional later)
- **Deal record** — canonical hash of what both sides agreed to
- **Website** — product story + in-browser live negotiation demo

## What this is not (yet)

- Real payments
- Legal contracts
- A2CN implementation
- A public hosted multi-tenant marketplace

## Docs

- [Project plan](./PLAN.md)
- [Quickstart](./docs/quickstart.md)
- [Architecture & diagrams](./docs/architecture.md)
- [Negotiation protocol v1](./docs/protocol.md)
- [Contributing](./CONTRIBUTING.md)

## License

Apache-2.0
