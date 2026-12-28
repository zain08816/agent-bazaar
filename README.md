# Agent Bazaar

Agent Bazaar is an open-source toolkit for negotiating prices and terms between buyer and merchant agents. It includes a negotiation protocol, buyer and merchant agents, a merchant directory, a command-line interface, and a web app.

A buyer agent receives a mandate specifying a product, a maximum price, and required terms such as a minimum warranty. It negotiates with several merchants, each with its own pricing policy, and selects the lowest-priced offer that satisfies the mandate, or the offer that best matches the buyer's term preferences. If the selected price exceeds the buyer's automatic approval threshold, the negotiation pauses for human approval. A successful negotiation ends with a deal record containing the agreed terms, signed by both parties.

> Agent Bazaar is experimental software. The protocol and APIs may change before a stable release.

## Quick start

The command-line demo and server require Go 1.24 or later.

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

To start a directory, three independent merchants, and the buyer web app with Docker Compose:

```bash
docker compose up --build -d
docker compose exec buyer cat /run/agent-bazaar/admin
```

Open http://127.0.0.1:8080/manage and sign in with the printed key. See [Running independent agents](docs/deployment.md) for details.

## How it works

1. The buyer receives a mandate defining the acceptable product, price, and terms.
2. The buyer discovers merchants and negotiates separately with each one. Merchants respond with quotes.
3. The buyer selects the eligible offer with the lowest unit price, breaking ties by longer warranty and then faster shipping. With term preferences, the buyer ranks offers by price adjusted for the value of their terms.
4. After any required approval, the buyer accepts the selected quote, withdraws from the other negotiations, and both parties sign a deal record.

Independent agents communicate using the [Agent2Agent (A2A) protocol](https://a2a-protocol.org/) with a negotiation extension. The demo can also run all agents in one process.

## Repository layout

| Directory | Description |
| --- | --- |
| [`cmd/agent-bazaar`](cmd/agent-bazaar) | Go command-line interface and HTTP services |
| [`pkg/agentbazaar`](pkg/agentbazaar) | Go negotiation protocol, mandates, merchant policies, and deal records |
| [`internal/engine`](internal/engine) | Multi-merchant negotiation engine and demo scenarios |
| [`internal/market`](internal/market) | Merchant agents, catalogs, directory, and A2A transport |
| [`internal/merchants`](internal/merchants) | Sample merchant agents and pricing strategies |
| [`internal/store`](internal/store) | SQLite and in-memory storage |
| [`internal/api`](internal/api) | HTTP API used by the web app |
| [`apps/web`](apps/web) | Project website, documentation, and interactive demo |
| [`packages`](packages) | Original Python implementation of the protocol, agents, and directory |
| [`apps/demo`](apps/demo) | Python command-line demo |
| [`schemas/negotiation/v1`](schemas/negotiation/v1) | JSON Schema definitions for goods terms, deal records, and Python negotiation messages |

## Documentation

- [Quickstart](docs/quickstart.md)
- [Running independent agents](docs/deployment.md)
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
