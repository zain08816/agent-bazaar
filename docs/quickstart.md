# Quickstart

## Requirements

- Go 1.24 or later
- Node.js 22.12 or later, for the web app

Run the following commands from the repository root unless stated otherwise.

## Command-line demo

```bash
go run ./cmd/agent-bazaar demo
```

| Option | Default | Description |
| --- | --- | --- |
| `--scenario` | `within-mandate` | Scenario to run |
| `--json` | Off | Print the full negotiation as JSON |
| `--approve` | Off | Approve the selected offer if human approval is required |

| Scenario | Outcome |
| --- | --- |
| `within-mandate` | Completes automatically and creates a deal record |
| `needs-approval` | Requires human approval before creating a deal record |
| `hard-cap-exceeded` | Ends without a deal because every merchant's minimum price exceeds the maximum |
| `expired-mandate` | Rejects the negotiation because the mandate has expired |
| `unknown-agent` | Rejects the negotiation because the buyer is not permitted by the mandate |

The command exits with status `1` if the negotiation does not complete, including when approval is still required.

```bash
go run ./cmd/agent-bazaar demo --scenario needs-approval --approve --json
```

## Web demo

Start the server:

```bash
go run ./cmd/agent-bazaar serve
```

The server listens on `127.0.0.1:8080` by default. In a second terminal:

```bash
cd apps/web
npm ci
npm run dev
```

Open http://localhost:5173/demo for the demo or http://localhost:5173/manage to manage merchants, mandates, and deals. The Vite development server proxies `/v1` requests to port 8080.

To serve the built web app directly from the Go server:

```bash
cd apps/web
npm ci
npm run build
cd ../..
go run ./cmd/agent-bazaar serve --static apps/web/dist
```

Open http://127.0.0.1:8080.

## Persistent data and independent agents

Pass `--db data/agent-bazaar.db` to `serve` to keep data across restarts. See [Running independent agents](deployment.md) to run separate services or use Docker Compose.

## HTTP example

With the server running:

```bash
curl -s http://127.0.0.1:8080/v1/merchants
curl -s -X POST http://127.0.0.1:8080/v1/negotiations \
  -H 'Content-Type: application/json' \
  -d '{"scenarioId":"within-mandate","autoRun":true}'
```

See the [HTTP API reference](http-api.md) for all endpoints.

## Building the binary

```bash
go build -o agent-bazaar ./cmd/agent-bazaar
./agent-bazaar help
```

Use `serve --addr` to change the listening address.

## Python implementation

The original Python command-line demo and services are documented in the [Python guide](python/README.md).
