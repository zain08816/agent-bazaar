# Negotiation protocol

Agent Bazaar defines a JSON-based protocol for bilateral negotiation over goods. Each session is between one buyer and one merchant. Sessions belonging to the same shopping trip share a `contextId`.

This document describes the Go implementation. The [Python protocol documentation](python/protocol.md) describes the original Python message format.

## Messages

Go negotiation acts use a flat structure:

```json
{
  "kind": "counteroffer",
  "actId": "act_8f77f12b0805",
  "sessionId": "sess_merchant-budget_6c18c13e",
  "round": 2,
  "sequence": 2,
  "sender": "merchant",
  "inReplyTo": "act_d6dd423a22a6",
  "terms": {
    "dealType": "goods",
    "sku": "WH-1000XM5",
    "title": "Sony WH-1000XM5",
    "quantity": 1,
    "unitPriceCents": 7400,
    "currency": "USD",
    "warrantyMonths": 12,
    "shippingDays": 5,
    "returnsDays": 30
  },
  "commentary": "List $84.99 \u2192 counter $74.00 (floor $74.00) \u00b7 warranty 12 mo \u00b7 ship 5 d"
}
```

| Field | Description |
| --- | --- |
| `kind` | Act type: `offer`, `counteroffer`, `accept`, `reject`, or `withdraw` |
| `actId` | Unique identifier for the act |
| `sessionId` | Identifier of the negotiation session |
| `round` | Negotiation round, starting at 1 |
| `sequence` | Position in the session, starting at 1 and increasing by 1 for every act |
| `sender` | `buyer` or `merchant` |
| `inReplyTo` | Identifier of the latest offer or counteroffer; required for counteroffers, acceptances, and rejections |
| `terms` | Goods terms; required for offers and counteroffers |
| `commentary` | Optional natural-language commentary, which does not affect the negotiation or its hashes |

The Python implementation wraps acts in an envelope with a `schema` field and a `payload` object, as defined by the [JSON Schema files](../schemas/negotiation/v1). Both implementations use the same formats for goods terms and deal records.

## Act types

| Act | Effect |
| --- | --- |
| `offer` | Opens a session. Only the session initiator can send it. |
| `counteroffer` | Replaces the previous offer with new terms and passes the turn to the other party |
| `accept` | Accepts the latest offer and completes the session |
| `reject` | Declines the current offer. The rejecting party receives the turn, unless the round limit has been reached, in which case the session ends. |
| `withdraw` | Ends a session that has not yet terminated |

## Goods terms

| Field | Required | Description |
| --- | --- | --- |
| `dealType` | Yes | `goods` |
| `sku` | Yes | Product identifier |
| `quantity` | Yes | Number of units |
| `unitPriceCents` | Yes | Price per unit in minor currency units |
| `currency` | Yes | Currency code, such as `USD` |
| `title` | No | Product name |
| `warrantyMonths` | No | Warranty period in months |
| `shippingDays` | No | Shipping time in days |
| `returnsDays` | No | Return period in days |
| `notes` | No | Additional notes |

See the [goods terms schema](../schemas/negotiation/v1/goods-terms.schema.json) for field constraints. The first offer establishes the session's SKU and currency. Later offers must use the same values.

## Session rules

A session starts in `active` and moves to `negotiating` after the opening offer. The recipient of an offer or counteroffer must respond, except that either party may withdraw. Each counteroffer increases the round by one.

The default limit is 10 rounds; the Go engine creates sessions with a limit of 12 and allows up to four response iterations per merchant. An invalid act leaves the session unchanged.

## Buyer mandates

| Field | Description |
| --- | --- |
| `sku` | Requested product |
| `maxUnitPriceCents` | Maximum acceptable unit price |
| `autoApproveMaxCents` | If positive, prices above this threshold require human approval |
| `currency` | Currency; defaults to `USD` |
| `quantity` | Requested quantity; defaults to 1 |
| `minWarrantyMonths` | Minimum acceptable warranty |
| `maxShippingDays` | Optional maximum shipping time |
| `expiresAt` | Optional RFC 3339 expiration time |
| `allowedAgentId` | Optional identifier of the only buyer agent permitted to use the mandate |
| `category` | Optional product category metadata |

The engine checks expiration and the buyer agent when creating a negotiation. Human approval cannot override the mandate's hard limits.

## Merchant policies

A merchant policy defines the product, currency, list price, minimum price, maximum warranty, and minimum shipping time. Each merchant also defines default warranty, shipping, and return terms. See [`internal/merchants/merchants.go`](../internal/merchants/merchants.go) for the sample policies and strategies.

## Deal records

A completed negotiation produces one deal record for the selected merchant:

```json
{
  "schema": "urn:agent-bazaar:negotiation:v1:deal-record",
  "sessionId": "sess_merchant-budget_6c18c13e",
  "contextId": "ctx_81021a9aa5c4",
  "acceptedActId": "act_e1d8b5c78104",
  "terms": {
    "dealType": "goods",
    "sku": "WH-1000XM5",
    "title": "Sony WH-1000XM5",
    "quantity": 1,
    "unitPriceCents": 7400,
    "currency": "USD",
    "warrantyMonths": 12,
    "shippingDays": 5,
    "returnsDays": 30
  },
  "parties": {
    "buyer": {
      "agentId": "buyer-demo-001"
    },
    "merchant": {
      "agentId": "merchant-budget"
    }
  },
  "transcriptHash": "a1d7a64b6d960899c2635aa9058440df2b655b6f27413f0af27180c135fd1b7d",
  "recordHash": "e5b29a2f5476ebd65dab01523d149b0e51222dca8ab0f515a83a547559dfb61c"
}
```

The record contains the accepted terms, the participants, the identifier of the acceptance, and two hashes. See the [deal record schema](../schemas/negotiation/v1/deal-record.schema.json).

### Hashing

`transcriptHash` is the SHA-256 hash of the selected session's transcript ordered by sequence number. Each entry contains `actId`, `kind`, `sequence`, `round`, `sender`, `inReplyTo` (`null` if absent), and, when present, `terms`. Commentary is excluded.

`recordHash` is the SHA-256 hash of the deal record with `recordHash` omitted.

Both hashes use UTF-8 encoded JSON with object keys sorted, no insignificant whitespace, and non-ASCII characters escaped as Unicode sequences. In Python:

```python
json.dumps(value, sort_keys=True, separators=(",", ":"), ensure_ascii=True)
```

Verify a record with [`POST /v1/deals/verify`](http-api.md#verify-a-deal-record). The endpoint checks the record hash. To check the transcript, recompute its hash from the selected session. These hashes detect changes to a record; they are unsigned and do not authenticate either participant.

## Session errors

| Code | Cause |
| --- | --- |
| `SESSION_TERMINAL` | The session has already ended |
| `SESSION_WRONG_STATE` | The act is invalid for the current state |
| `NOT_YOUR_TURN` | The sender is not allowed to send the act |
| `INVALID_SEQUENCE` | The sequence number is not the next expected number |
| `INVALID_REPLY` | The act does not reference the latest offer |
| `INVALID_ACT` | Required terms are missing, or the SKU or currency changed |
| `UNKNOWN_ACT` | The act type is unknown |
| `MAX_ROUNDS` | A counteroffer exceeds the round limit |
