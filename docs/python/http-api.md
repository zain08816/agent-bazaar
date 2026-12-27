# HTTP API

Agent Bazaar includes two optional FastAPI services. Both store data in memory and lose that data when restarted. They are intended for local development and do not implement authentication. See the [quickstart](README.md) for installation and startup instructions.

## Directory service

The directory starts empty. Registering an existing `agent_id` replaces its previous entry.

| Method | Path | Description |
| --- | --- | --- |
| `GET` | `/health` | Check service health |
| `GET` | `/merchants` | List registered merchants |
| `POST` | `/merchants` | Register or replace a merchant |
| `GET` | `/merchants/{agent_id}` | Get a merchant, or return 404 if it is unknown |
| `GET` | `/search` | Search merchant catalogs |

Register a merchant using the card returned by a running merchant service:

```bash
curl -fsS http://127.0.0.1:8002/.well-known/agent-card.json \
  | python3 -c 'import json, sys; print(json.dumps({"agent_id": "merchant-budget", "card": json.load(sys.stdin)}))' \
  | curl -fsS http://127.0.0.1:8000/merchants \
      -H 'Content-Type: application/json' \
      --data-binary @-
```

Search by SKU or by text:

```bash
curl -fsS 'http://127.0.0.1:8000/search?sku=WH-1000XM5'
curl -fsS 'http://127.0.0.1:8000/search?q=audio'
```

- `sku` matches a catalog item's SKU exactly.
- `q` performs a case-insensitive substring search across SKUs, titles, and tags.
- If both parameters are provided, a merchant matches when either condition is satisfied.
- If neither parameter is provided, the service returns all merchants.

## Merchant service

| Method | Path | Description |
| --- | --- | --- |
| `GET` | `/health` | Check service health and get the merchant's agent ID |
| `GET` | `/.well-known/agent-card.json` | Get the merchant description and catalog |
| `POST` | `/negotiate` | Submit a buyer negotiation act |

The merchant creates a session when it receives a request with a new `sessionId`. Subsequent acts for that session use the same ID.

The following Python script sends an offer using the installed packages:

```python
import json
from urllib.request import Request, urlopen

from agent_bazaar import GoodsTerms, act_to_wire, make_act

terms = GoodsTerms(
    sku="WH-1000XM5",
    quantity=1,
    unit_price_cents=7700,
    currency="USD",
    warranty_months=24,
    shipping_days=5,
)
act = make_act(
    kind="offer",
    session_id="example-session",
    sequence=1,
    round=1,
    sender="buyer",
    terms=terms,
)
body = {
    "contextId": "example-trip",
    "buyerAgentId": "buyer-agent-1",
    "act": act_to_wire(act),
}
request = Request(
    "http://127.0.0.1:8002/negotiate",
    data=json.dumps(body).encode(),
    headers={"Content-Type": "application/json"},
)
with urlopen(request) as response:
    print(json.dumps(json.load(response), indent=2))
```

The response contains an `events` array. Each event has one of the following types:

| Type | Contents |
| --- | --- |
| `act` | A negotiation `act` and optional `commentary` |
| `deal` | The completed `deal` record |
| `error` | A protocol error `code` and `message` |

Malformed acts that cannot be parsed return HTTP 400. Protocol errors encountered during a negotiation are returned as `error` events in an HTTP 200 response.

### Configuration

| Variable | Default | Description |
| --- | --- | --- |
| `BAZAAR_STYLE` | `budget` | Pricing strategy: `premium`, `budget`, or `warranty`. Unknown values use `budget`. |
| `BAZAAR_AGENT_ID` | `merchant-<style>` | Agent identifier |
| `BAZAAR_NAME` | `Budget Electronics` | Display name |
| `HOST` | `127.0.0.1` | Host advertised in the merchant card |
| `PORT` | `8002` | Port advertised in the merchant card |

Set the actual listening address with Uvicorn's `--host` and `--port` options. If you change those options, set `HOST` and `PORT` to the corresponding advertised address.
