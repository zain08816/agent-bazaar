# Agent Pay

**Let AI agents negotiate and pay on your behalf — strictly within limits you set, with a verifiable receipt.**

Agent Pay (this repo: `agent-bazaar`) is a sandbox for agentic commerce: mandates bound authority, structured negotiation finds a deal, policy checks decide auto-pay vs human approval vs reject, then the engine mints a scoped payment token (`ap_tok_…`) and seals a SHA-256 receipt either party can verify.

> Simulated payments only — no real money or card networks.

## Quick start (2 commands)

```bash
# Terminal 1 — Go API (:8080)
go run ./cmd/agentpay serve

# Terminal 2 — Web app (proxies /v1 → :8080)
cd apps/web && npm install && npm run dev
```

Open [http://127.0.0.1:5173](http://127.0.0.1:5173) → **Live Demo**.

Or run the full flow in the terminal:

```bash
go run ./cmd/agentpay demo --scenario within-mandate
go run ./cmd/agentpay demo --scenario needs-approval --approve --json
```

## How it works

1. **Mandate** — hard/soft bounds (SKU, max price, auto-approve cap, warranty, shipping, expiry, allowed agent).
2. **Negotiate** — structured acts (`offer`, `counteroffer`, `accept`, `reject`) with merchant agents.
3. **Policy & consent** — auto-approve, pause on `APPROVAL_REQUIRED`, or reject with `MANDATE_EXCEEDED` / `MANDATE_EXPIRED` / `AGENT_UNREGISTERED`.
4. **Scoped token** — single-use, merchant-locked, amount-capped `ap_tok_…` bound to the deal hash.
5. **Receipt** — RFC 8785-style canonical JSON + SHA-256; `POST /v1/receipts/verify` recomputes it.

## Project layout

| Path | Role |
| --- | --- |
| `cmd/agentpay` | CLI: `serve`, `demo` |
| `pkg/agentpay` | Reusable Go types, canonical JSON, hashing, `VerifyReceipt` |
| `internal/engine` | Deterministic negotiation + payment engine + scenarios |
| `internal/merchants` | Premium Direct, Budget Warehouse, Extended Care |
| `internal/api` | REST JSON API (`/v1/...`) |
| `apps/web` | Vite + React interactive demo + docs |
| `schemas/` | JSON Schemas for negotiation acts (aligned with Go structs) |
| `packages/` | **Archived** Python Phase-0/v1 prototype — not the primary backend |

## API (local)

```
GET  /v1/health
GET  /v1/scenarios
GET  /v1/merchants
POST /v1/negotiations
GET  /v1/negotiations/{id}
POST /v1/negotiations/{id}/step
POST /v1/negotiations/{id}/run
POST /v1/negotiations/{id}/approve
POST /v1/negotiations/{id}/decline
POST /v1/receipts/verify
```

## Verify

```bash
go test ./...
go vet ./...
go build ./cmd/agentpay
cd apps/web && npm run build && npx tsc --noEmit
```

## Docs

- In-app: [/docs](http://127.0.0.1:5173/docs) (Getting Started · Core Concepts · Guides · API Reference)
- Markdown mirrors: [`docs/`](./docs/)

## License

Apache-2.0
