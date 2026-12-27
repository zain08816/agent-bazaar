# Agent Bazaar

Agent Bazaar is an open-source toolkit for negotiating prices and terms between buyer and merchant agents. It includes a negotiation protocol, rule-based agents, a merchant directory, and command-line and web demos.

A buyer agent receives a mandate specifying a product, a maximum price, and required terms such as a minimum warranty. It negotiates with several merchants, each with its own pricing policy, and selects the lowest-priced offer that satisfies the mandate. If the selected price exceeds the buyer's automatic approval threshold, the negotiation pauses for human approval. A successful negotiation ends with a deal record containing the agreed terms and a SHA-256 hash.

> Agent Bazaar is experimental software. The protocol and APIs may change before a stable release.

## Quick start

The command-line demo and server require Go 1.22 or later. The Go module uses only the standard library.

```bash
git clone https://github.com/zain08816/agent-bazaar.git
cd agent-bazaar
go run ./cmd/agent-bazaar demo
```

This runs a negotiation with three sample merchants for a pair of headphones. To try human approval:

```bash
go run ./cmd/agent-bazaar demo --scenario needs-approval
go run ./cmd/agent-bazaar demo --scenario needs-approval --approve
```

To run the web demo, start the server:

```bash
go run ./cmd/agent-bazaar serve
```

In another terminal, with Node.js 22.12 or later:

```bash
cd apps/web
npm ci
npm run dev
```

Open http://localhost:5173. See the [quickstart guide](docs/quickstart.md) for more options.

## How it works

1. The buyer receives a mandate defining the acceptable product, price, and terms.
2. The buyer negotiates separately with each merchant using structured offers and counteroffers.
3. The buyer selects the eligible offer with the lowest unit price, breaking ties by longer warranty and then faster shipping.
4. After any required approval, the engine creates a deal record for the selected offer.

The original design uses the [Agent2Agent (A2A) protocol](https://a2a-protocol.org/) with a negotiation extension. The current implementations run negotiations in process and expose their own HTTP APIs. A2A transport is on the [roadmap](docs/roadmap.md).

## Repository layout

| Directory | Description |
| --- | --- |
| [`cmd/agent-bazaar`](cmd/agent-bazaar) | Go command-line demo and HTTP server |
| [`pkg/agentbazaar`](pkg/agentbazaar) | Go negotiation protocol, mandates, merchant policies, and deal records |
| [`internal/engine`](internal/engine) | Multi-merchant negotiation engine and demo scenarios |
| [`internal/merchants`](internal/merchants) | Sample merchant agents and pricing strategies |
| [`internal/api`](internal/api) | HTTP API used by the web app |
| [`apps/web`](apps/web) | Project website, documentation, and interactive demo |
| [`packages`](packages) | Original Python implementation of the protocol, agents, and directory |
| [`apps/demo`](apps/demo) | Python command-line demo |
| [`schemas/negotiation/v1`](schemas/negotiation/v1) | JSON Schema definitions for goods terms, deal records, and Python negotiation messages |

## Documentation

- [Quickstart](docs/quickstart.md)
- [Architecture](docs/architecture.md)
- [Negotiation protocol](docs/protocol.md)
- [HTTP API](docs/http-api.md)
- [Python implementation](docs/python/README.md)
- [Roadmap](docs/roadmap.md)

## Development

```bash
go test ./...
go vet ./...
```

See [CONTRIBUTING.md](CONTRIBUTING.md) for development and testing instructions.

## License

Agent Bazaar is licensed under the [Apache License 2.0](LICENSE).
