# Running independent agents

Agent Bazaar can run as a single server or as separate buyer, directory, and merchant services. Independent merchants publish their catalogs to a directory. The buyer discovers merchants there and negotiates with them over [A2A](https://a2a-protocol.org/) 1.0.

## Docker Compose

```bash
docker compose up --build -d
docker compose exec buyer cat /run/agent-bazaar/admin
```

The second command prints the administrator API key. Open http://127.0.0.1:8080/manage and sign in with that key.

Compose starts a directory, three independent merchants, and a buyer server with the web app. On first start, it generates separate credentials for each service. Each service stores its data in its own volume. Published ports are bound to `127.0.0.1`:

| Service | Address |
| --- | --- |
| Buyer and web app | http://127.0.0.1:8080 |
| Directory | http://127.0.0.1:8090 |
| Premium Audio Co | http://127.0.0.1:8001 |
| Budget Electronics | http://127.0.0.1:8002 |
| Warranty Plus Shop | http://127.0.0.1:8003 |

Each merchant also serves its own management page. Read a merchant's administrator key with, for example:

```bash
docker compose exec merchant-premium cat /run/agent-bazaar/admin
```

Stop the services with `docker compose down`. Adding `--volumes` also deletes stored data and credentials.

The Compose buyer server can register merchants in the directory on behalf of its administrator. For this purpose, its credentials include the directory administrator key. Use this configuration when the same operator controls all of these services.

## Run services directly

Build the binary:

```bash
go build -o bin/agent-bazaar ./cmd/agent-bazaar
```

Start a directory:

```bash
./bin/agent-bazaar directory --addr 127.0.0.1:8090 --db data/directory.db
```

In another terminal, start a merchant:

```bash
./bin/agent-bazaar merchant --config examples/merchant-budget.json \
  --addr 127.0.0.1:8002 --directory http://127.0.0.1:8090 \
  --db data/merchant-budget.db --static apps/web/dist
```

Start additional merchants on other ports with separate databases. Then negotiate from the command line:

```bash
./bin/agent-bazaar buy --directory http://127.0.0.1:8090 \
  --db data/buyer.db --mandate examples/mandate.json
```

Or start the buyer web server:

```bash
./bin/agent-bazaar serve --directory http://127.0.0.1:8090 \
  --db data/buyer.db --static apps/web/dist --no-demo-merchants
```

Build the web app first as described in the [quickstart](quickstart.md). Run any command with `--help` to list its options.

Merchants register when they start, after catalog changes, and every 30 seconds. Use `--public-url` when other agents reach a merchant at an address different from its listening address. The buyer contacts up to 16 merchants concurrently. `--timeout` sets the timeout for requests to other services and defaults to 5 seconds. If a merchant is unavailable, the buyer records the failure and continues with the other merchants.

## Merchant catalogs

The files in [`examples/`](../examples) show merchant configurations. Each merchant has an `agentId`, a `name`, and a list of `products`. A product contains:

| Field | Description |
| --- | --- |
| `sku`, `title`, `category`, `tags` | Product identification and search information |
| `listUnitPriceCents`, `currency` | Public list price and currency |
| `floorUnitPriceCents` | Private minimum price |
| `defaultWarrantyMonths`, `maxWarrantyMonths` | Warranty terms |
| `defaultShippingDays`, `minShippingDays` | Shipping terms |
| `defaultReturnsDays`, `maxReturnsDays` | Return period and its maximum; 0 uses 30 days for the default and at least 60 days for the maximum |
| `warrantyMonthPriceCents` | Optional price added per unit for each warranty month beyond the included warranty |
| `expediteDayPriceCents` | Optional price added per unit for each day of faster shipping |
| `returnsDayPriceCents` | Optional price added per unit for each additional return day |
| `stock` | Optional inventory count, reduced when a deal completes |
| `concessionCents` | Optional price reduction per round for this product |
| `volumeDiscounts` | Array of `{"minQuantity": 10, "discountPercent": 5}` entries |

Merchant-level `concessionCents` sets the default reduction per round. `offerTtlSeconds` sets how long quotes remain valid; the default is one hour. `style` is `standard`, `premium`, `budget`, or `warranty`.

To host merchants inside the buyer server, pass `--merchant-config FILE` to `serve`; repeat the option for multiple merchants. Configuration files initialize stored catalogs. Later changes made through the web app or API persist across restarts. Pass `--replace-catalogs` to replace stored catalogs with the contents of the files.

## Buyer mandates

```bash
./bin/agent-bazaar buy --sku BOOK-GO --quantity 2 \
  --max-price-cents 4000 --auto-approve-cents 3500 \
  --merchant-config examples/merchant-budget.json
```

See [buyer mandates](protocol.md#buyer-mandates) for all mandate fields. [`examples/mandate-preferences.json`](../examples/mandate-preferences.json) shows a mandate that weighs terms against price. To use a running buyer server:

```bash
./bin/agent-bazaar buy --server http://127.0.0.1:8080 --mandate examples/mandate.json
./bin/agent-bazaar approve --server http://127.0.0.1:8080 NEGOTIATION_ID
./bin/agent-bazaar decline --server http://127.0.0.1:8080 NEGOTIATION_ID
```

The `Manage` page of the web app provides forms for merchants, catalogs, saved mandates, approvals, deals, and API keys.

## Persistence

Pass `--db FILE` or set `AGENT_BAZAAR_DB` to store data in SQLite. Without a database, data is kept in memory. The database contains catalogs, inventory, mandates, negotiations, deals, API key hashes, and signing keys. Protect it and its backups as confidential data.

Each service keeps its working state in memory. Use a separate database for each service, and stop a service before opening its database with another command.

## Authentication

Generate an API key and enable authentication:

```bash
export AGENT_BAZAAR_API_KEY="$(./bin/agent-bazaar keygen)"
./bin/agent-bazaar serve --db data/buyer.db
```

`AGENT_BAZAAR_API_KEY` is the administrator key and must contain at least 16 characters. Without it, authentication is disabled. Unauthenticated servers listen only on loopback addresses unless `--allow-unauthenticated` is specified.

Authenticated requests use `Authorization: Bearer KEY` or `X-API-Key: KEY`. Administrators can issue buyer and merchant keys through the web app or `POST /v1/keys`. A buyer key grants access only to that buyer's mandates, negotiations, and deals. A merchant key allows that merchant to register itself in the directory.

To preconfigure agent keys, set `AGENT_BAZAAR_AGENT_KEYS` to a JSON file:

```json
[
  {"role": "buyer", "agentId": "buyer-demo-001", "keyEnv": "BUYER_KEY"},
  {"role": "buyer-gateway", "agentId": "buyer-service", "keyFile": "/run/secrets/buyer-service"}
]
```

A `buyer-gateway` key is used by a merchant to trust a buyer service that negotiates on behalf of several buyers. The merchant still binds each session to the buyer and signing key that opened it.

A buyer service authenticates to other services with a credentials file passed through `--credentials` or `AGENT_BAZAAR_CREDENTIALS`:

```json
{
  "directory": "<directory API key>",
  "default": "<default key for merchants>",
  "merchants": {
    "merchant-budget": "<key for merchant-budget>"
  }
}
```

`AGENT_BAZAAR_DIRECTORY_KEY` and `AGENT_BAZAAR_MERCHANT_KEY` override the directory key and the default merchant key. A merchant uses `AGENT_BAZAAR_DIRECTORY_KEY` to register itself.

For Docker or other secret files, append `_FILE` to `AGENT_BAZAAR_API_KEY`, `AGENT_BAZAAR_DIRECTORY_KEY`, `AGENT_BAZAAR_MERCHANT_KEY`, or `AGENT_BAZAAR_LLM_API_KEY` and set it to the file path.

The services use HTTP. When exposing them beyond a trusted network, terminate TLS at a reverse proxy.

## Signing identities

Each Go service generates Ed25519 signing keys and stores them in its database. The buyer and merchant both sign a completed deal. The directory rejects a change to a registered merchant's signing key until the existing registration is removed.

By default, a merchant records the buyer signing key supplied at the start of a session. To restrict a merchant to known buyer keys, pass `--trusted-buyers FILE`, containing a JSON object that maps buyer identifiers to base64-encoded public keys.

## Catalog synchronization

A merchant can load its catalog from a JSON or CSV file or from an HTTP(S) endpoint:

```bash
./bin/agent-bazaar merchant --config examples/merchant-budget.json \
  --db data/merchant-budget.db \
  --catalog-source https://inventory.example.com/catalog.csv \
  --catalog-token-env INVENTORY_TOKEN \
  --sync-interval 5m
```

For merchants hosted by the buyer server, pass `--catalog-sources FILE` to `serve`:

```json
{
  "merchant-budget": {
    "source": "https://inventory.example.com/catalog.csv",
    "tokenEnv": "INVENTORY_TOKEN"
  }
}
```

The source replaces the entire catalog. A JSON source is an array of products. A CSV source uses the JSON field names as column headers and requires `sku`, `listUnitPriceCents`, and `floorUnitPriceCents`. Separate multiple tags with `|`. An invalid source leaves the existing catalog unchanged.

## Language-model suggestions

Language-model suggestions are disabled by default. To enable them with a Chat Completions-compatible API:

```bash
export AGENT_BAZAAR_LLM_ENABLED=true
export AGENT_BAZAAR_LLM_BASE_URL=https://api.x.ai/v1
export AGENT_BAZAAR_LLM_MODEL=<model-name>
export AGENT_BAZAAR_LLM_API_KEY=<api-key>
```

The model can suggest prices and write commentary. The agents apply a suggested price only if it satisfies their limits. If the model request fails or returns an invalid response, the agent uses its rule-based price. Requests to the model contain the proposed terms; they do not contain the buyer mandate or the merchant's minimum price.

## Limitations

- Negotiations cover goods. Agent Bazaar records agreements and does not process payments or arrange delivery.
- Offers and counteroffers are visible to the counterparty. The agents avoid sending their private limits, but a counterparty can still infer information from the offers it receives and from whether a negotiation succeeds.
- The A2A implementation supports the negotiation extension, task retrieval, and cancellation. Streaming and push notifications are not supported.
- SQLite storage is intended for one process per database.
- The original Python implementation shares the negotiation message format, but independent A2A services, API authentication, and deal signing are implemented in Go.
