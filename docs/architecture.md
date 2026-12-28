# Architecture

Agent Bazaar provides a Go server and command-line interface, a React web app, and the original Python implementation. This document describes the Go implementation. For Python, see the [Python architecture](python/architecture.md).

## Components

```mermaid
flowchart LR
    Web[Web app] --> API[HTTP API]
    API --> Engine[Buyer negotiation engine]
    CLI[Command line] --> Engine
    Engine --> Directory[Merchant directory]
    Engine -->|A2A| Remote[Independent merchant agents]
    Engine --> Local[Local merchant agents]
    Remote -->|Register| Directory
    Engine --> DB[(SQLite)]
```

| Component | Responsibility |
| --- | --- |
| `cmd/agent-bazaar` | Starts buyer, directory, and merchant services and runs command-line negotiations |
| `internal/api` | Exposes merchant discovery, management, negotiations, approvals, and deal verification over HTTP |
| `internal/engine` | Coordinates negotiations, selects a quote, and handles approvals |
| `internal/market` | Implements merchant agents, catalogs, the directory, and A2A communication |
| `internal/merchants` | Defines sample merchants |
| `internal/store` | Stores data in SQLite or memory |
| `internal/auth` | Authenticates API requests and enforces roles |
| `internal/advisor` | Requests optional language-model suggestions |
| `pkg/agentbazaar` | Defines protocol types, enforces session rules, evaluates mandates and policies, and creates and signs deal records |
| `apps/web` | Provides the project website, negotiation demo, and management pages |

## Negotiation flow

1. The engine checks that the buyer agent is permitted by the mandate and that the mandate has not expired.
2. The buyer finds merchants whose public catalogs contain the requested product and category.
3. The buyer opens a separate session with each merchant and negotiates concurrently. Merchants return quotes without completing a deal.
4. The buyer filters the quotes against its mandate and selects the lowest unit price. Ties favor a longer warranty, then faster shipping. If the mandate includes term preferences, the buyer ranks quotes by price adjusted for the value of their terms.
5. If the mandate requires approval or the selected price exceeds a positive `autoApproveMaxCents`, the negotiation waits for approval.
6. The buyer rechecks the mandate and quote expiration, then accepts the selected quote. Both parties sign the deal record, and the buyer withdraws from the other sessions.

If the selected merchant definitively refuses acceptance, the buyer can try another quote. If the result of an acceptance is uncertain because of a network failure, the buyer retries the same acceptance to avoid completing two deals.

## Privacy

The directory publishes product names, list prices, terms, availability, and merchant public keys. Merchant minimum prices and buyer mandates remain with their respective agents. The buyer derives its offers from public list prices, and merchants derive their quotes from their list prices and concession schedules.

## Sample merchants

| Merchant | Strategy |
| --- | --- |
| Premium Audio Co | Higher prices and faster shipping |
| Budget Electronics | Lower prices and standard shipping |
| Warranty Plus Shop | A longer default warranty |

## Playback and storage

The engine starts a negotiation when it is created. If approval is required, it stops before accepting a quote. The HTTP API reveals timeline steps individually or runs to the next pause. Approval or decline completes a paused negotiation.

Use `--db` to persist data in SQLite. Without it, data is stored in memory. See [Running independent agents](deployment.md) for deployment and authentication.

## A2A transport

Each independent merchant publishes an agent card at `/.well-known/agent-card.json` and its public catalog at `/v1/catalog`. The card advertises the extension `https://agent-bazaar.dev/extensions/negotiate/v1`.

The merchant accepts A2A 1.0 JSON-RPC requests at `POST /a2a` and HTTP+JSON requests at `POST /a2a/message:send`. Requests include `A2A-Version: 1.0`. Each message contains one data part with the buyer identifier, buyer public key, context identifier, and negotiation act. The merchant creates a task for each session, and subsequent messages refer to that task. A completed task contains the signed deal record as an artifact.
