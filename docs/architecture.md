# Architecture

Agent Bazaar provides a Go server and command-line interface, a React web app, and the original Python implementation. This document describes the Go implementation. For Python, see the [Python architecture](python/architecture.md).

## Components

```mermaid
flowchart LR
    Web[Web app] --> API[HTTP API]
    API --> Engine[Negotiation engine]
    CLI[Command-line demo] --> Engine
    Engine --> Merchants[Merchant agents]
    Engine --> Protocol[Negotiation protocol]
    Merchants --> Protocol
    API --> Directory[Merchant directory]
```

| Component | Responsibility |
| --- | --- |
| `cmd/agent-bazaar` | Starts the HTTP server or runs a terminal demo |
| `internal/api` | Exposes merchant discovery, negotiations, approvals, and deal verification over HTTP |
| `internal/engine` | Coordinates negotiations, selects an offer, and handles approvals |
| `internal/merchants` | Defines sample merchants and their negotiation strategies |
| `pkg/agentbazaar` | Defines protocol types, enforces session rules, evaluates mandates and policies, and creates deal records |
| `apps/web` | Displays the project website and lets users step through negotiations |

## Negotiation flow

1. The engine checks that the buyer agent is permitted by the mandate and that the mandate has not expired.
2. The buyer opens a separate session with each merchant. Merchants whose minimum price exceeds the buyer's maximum are skipped.
3. The buyer and each merchant exchange offers and counteroffers according to their rules.
4. The engine filters the resulting offers against the buyer mandate and selects the lowest unit price. Ties favor a longer warranty, then faster shipping.
5. If the selected price exceeds a positive `autoApproveMaxCents`, the negotiation waits for approval.
6. The engine creates a deal record for the selected offer.

All included agents are deterministic and rule-based. The engine runs all agents in one process.

## Sample merchants

| Merchant | Strategy |
| --- | --- |
| Premium Audio Co | Higher prices and faster shipping |
| Budget Electronics | Lower prices and standard shipping |
| Warranty Plus Shop | A longer default warranty |

The directory endpoint, `GET /v1/merchants`, lists these merchants and supports filtering by SKU or text. The engine reads the same built-in merchant definitions. For demonstration purposes, the directory and negotiation timeline expose the merchants' pricing policies.

## Playback and storage

The engine computes a negotiation when it is created, stopping before the final deal record if approval is required. The HTTP API reveals timeline steps individually or runs to the next pause. Approval or decline completes a paused negotiation.

Negotiations are stored in memory and are lost when the server restarts. The server has no authentication and listens on the loopback interface by default. It is intended for local development and demonstrations.

## Relationship to A2A

The protocol uses concepts from [A2A](https://a2a-protocol.org/): a negotiation corresponds to a task, a group of negotiations corresponds to a context, and structured acts can be carried as message data parts. The current Go implementation uses direct function calls between agents and a custom HTTP API for clients.
