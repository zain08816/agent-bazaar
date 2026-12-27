# HTTP API

Start the Go server from the repository root:

```bash
go run ./cmd/agent-bazaar serve
```

The default base URL is `http://127.0.0.1:8080`. Send request bodies as JSON with `Content-Type: application/json`. Request bodies are limited to 1 MiB, and unknown fields are rejected.

| Method | Path | Description |
| --- | --- | --- |
| `GET` | `/v1/health` | Check server availability |
| `GET` | `/v1/scenarios` | List demo scenarios and their mandates |
| `GET` | `/v1/merchants` | Discover merchants |
| `POST` | `/v1/negotiations` | Create a negotiation |
| `GET` | `/v1/negotiations/{id}` | Get a negotiation |
| `POST` | `/v1/negotiations/{id}/step` | Advance one timeline step |
| `POST` | `/v1/negotiations/{id}/run` | Run until approval is required or the negotiation ends |
| `POST` | `/v1/negotiations/{id}/approve` | Approve the selected offer and create a deal record |
| `POST` | `/v1/negotiations/{id}/decline` | Decline the selected offer |
| `POST` | `/v1/deals/verify` | Verify a deal record |

The Python services have a separate [HTTP API](python/http-api.md).

## Health and scenarios

```bash
curl -s http://127.0.0.1:8080/v1/health
```

```json
{
  "ok": true,
  "service": "agent-bazaar",
  "time": "2026-12-19T12:00:00Z"
}
```

`GET /v1/scenarios` returns a `scenarios` array. Each scenario contains an `id`, `name`, `description`, `expectedOutcome`, `mandate`, and `buyerAgentId`.

## Discover merchants

```bash
curl -s 'http://127.0.0.1:8080/v1/merchants?sku=WH-1000XM5'
curl -s 'http://127.0.0.1:8080/v1/merchants?q=warranty'
```

The response contains a `merchants` array with each merchant's identifier, name, endpoint, strategy, and policy. Both query parameters are optional and can be combined:

- `sku` matches the merchant's product identifier exactly.
- `q` performs a case-insensitive substring search over the merchant name, SKU, product title, and tags.

The endpoint values are descriptive metadata for the sample merchants; the Go engine runs those merchants in process.

## Create a negotiation

```bash
curl -s -X POST http://127.0.0.1:8080/v1/negotiations \
  -H 'Content-Type: application/json' \
  -d '{
    "scenarioId": "needs-approval",
    "mandate": {
      "maxUnitPriceCents": 9000,
      "autoApproveMaxCents": 7000,
      "minWarrantyMonths": 12
    },
    "autoRun": true
  }'
```

All request fields are optional. Send `{}` to use the default scenario.

| Field | Description |
| --- | --- |
| `scenarioId` | Scenario preset. Defaults to `within-mandate` if neither a scenario nor a mandate is supplied. |
| `mandate` | Buyer [mandate](protocol.md#buyer-mandates). When combined with `scenarioId`, overrides fields of that scenario's mandate. |
| `buyerAgentId` | Buyer identifier. Defaults to the scenario's buyer, or `buyer-demo-001` for a custom mandate. |
| `idempotencyKey` | Reuse an existing negotiation when repeating a request with the same key. |
| `autoRun` | If `true`, advance immediately until approval is required or the negotiation ends. Otherwise, reveal only the initial step. |

When overriding a scenario, omitted or zero values for `maxUnitPriceCents`, `autoApproveMaxCents`, `quantity`, and `minWarrantyMonths` retain the scenario's values. Empty strings also retain existing values.

Reusing an idempotency key returns the existing negotiation. If the new request specifies a different `maxUnitPriceCents`, the server returns `409 Conflict`. Other differences between requests are not compared.

A successful creation returns `201 Created`, including when reusing an idempotency key. A negotiation rejected by a mandate also returns `201`; inspect its `status` and `error` fields.

### Negotiation response

A negotiation contains:

| Field | Description |
| --- | --- |
| `id` | Negotiation identifier |
| `contextId` | Context shared by the merchant sessions |
| `scenarioId` | Scenario identifier, if a scenario was used |
| `status` | `running`, `approval_required`, `completed`, `rejected`, or `declined` |
| `mandate` | Buyer mandate |
| `buyerAgentId` | Buyer identifier |
| `steps` | Timeline steps revealed so far |
| `cursor` | Index of the next timeline step |
| `sessions` | Precomputed sessions keyed by merchant identifier, including each transcript |
| `winnerMerchantId`, `winnerTerms` | Selected merchant and terms, once the selection step is revealed |
| `deal` | [Deal record](protocol.md#deal-records), once its timeline step is revealed |
| `error` | Error details for a rejected or declined negotiation |
| `plainEnglish` | Summary of the outcome |
| `createdAt`, `updatedAt` | Creation and update timestamps |

## Advance, approve, or decline

The following endpoints take no request body and return the updated negotiation:

```bash
curl -s http://127.0.0.1:8080/v1/negotiations/$ID
curl -s -X POST http://127.0.0.1:8080/v1/negotiations/$ID/step
curl -s -X POST http://127.0.0.1:8080/v1/negotiations/$ID/run
curl -s -X POST http://127.0.0.1:8080/v1/negotiations/$ID/approve
curl -s -X POST http://127.0.0.1:8080/v1/negotiations/$ID/decline
```

Approval and decline are valid only when the status is `approval_required`. Calling `step` or `run` while awaiting approval or after completion leaves the negotiation unchanged.

## Verify a deal record

Send the complete `deal` object from a completed negotiation:

```bash
go run ./cmd/agent-bazaar demo --json \
  | python3 -c 'import json,sys; print(json.dumps({"deal": json.load(sys.stdin)["deal"]}))' \
  | curl -s -X POST http://127.0.0.1:8080/v1/deals/verify \
      -H 'Content-Type: application/json' \
      --data-binary @-
```

Response:

```json
{
  "valid": true,
  "recordHash": "<64 hexadecimal characters>",
  "computedHash": "<64 hexadecimal characters>",
  "verifiedAt": "2026-12-19T12:00:01Z"
}
```

A well-formed record with a mismatched hash returns `200 OK` with `valid` set to `false`.

## Errors

HTTP errors use this format:

```json
{
  "error": {
    "code": "NOT_FOUND",
    "message": "Negotiation not found"
  }
}
```

An optional `details` object may provide additional information.

| Code | HTTP status | Cause |
| --- | --- | --- |
| `INVALID_REQUEST` | 400 | Malformed request, unknown scenario, or approval or decline in the wrong state |
| `NOT_FOUND` | 404 | Unknown negotiation identifier |
| `IDEMPOTENCY_CONFLICT` | 409 | Idempotency key reused with a different maximum price |
| `INTERNAL` | 500 | Unexpected server error |

The following errors are stored in the negotiation object:

| Code | Cause |
| --- | --- |
| `MANDATE_EXCEEDED` | No offer satisfies the buyer mandate |
| `MANDATE_EXPIRED` | The mandate expired before the negotiation started |
| `AGENT_UNREGISTERED` | The buyer agent is not permitted by the mandate |
| `DECLINED` | The user declined the selected offer |

## Cross-origin requests

The server allows cross-origin browser requests from HTTP origins on `localhost` and `127.0.0.1`, on any port. The Vite development server uses a same-origin proxy.
