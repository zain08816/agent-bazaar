# Python negotiation protocol v1

This document describes the original Python implementation. For the Go implementation, see the [Go negotiation protocol](../protocol.md).

Agent Bazaar defines a JSON-based protocol for bilateral negotiation over goods. Each negotiation is a session between one buyer and one merchant. Multiple sessions can share a `contextId` to represent a single shopping trip.

Extension identifier: `https://agent-bazaar.dev/extensions/negotiate/v1`

The [JSON Schema files](../../schemas/negotiation/v1) define the message formats. The Python implementation is in [`packages/protocol`](../../packages/protocol).

## Messages

Example offer:

```json
{
  "schema": "urn:agent-bazaar:negotiation:v1:offer",
  "actId": "550e8400-e29b-41d4-a716-446655440000",
  "sessionId": "task-001",
  "inReplyTo": null,
  "round": 1,
  "sequence": 1,
  "timestamp": "2026-08-19T05:00:00Z",
  "payload": {
    "terms": {
      "dealType": "goods",
      "sku": "WH-1000XM5",
      "title": "Sony WH-1000XM5",
      "quantity": 1,
      "unitPriceCents": 7700,
      "currency": "USD",
      "warrantyMonths": 24,
      "shippingDays": 5,
      "returnsDays": 30
    }
  },
  "sender": "buyer",
  "expiresAt": "2026-08-19T06:00:00Z"
}
```

| Field | Description |
| --- | --- |
| `schema` | Message type, prefixed with `urn:agent-bazaar:negotiation:v1:` |
| `actId` | Unique identifier for the act. The Python serializer generates UUIDs by default. |
| `sessionId` | Identifier of the negotiation session |
| `inReplyTo` | Identifier of the latest offer or counteroffer, or `null` for an opening offer |
| `round` | Negotiation round, starting at 1 |
| `sequence` | Position in the session, starting at 1 and increasing by 1 for every act |
| `timestamp` | Time the message was serialized, in ISO 8601 format |
| `expiresAt` | Expiration time included with offers and counteroffers. The serializer defaults to one hour after the timestamp. |
| `sender` | `buyer` or `merchant`. The parser also accepts a default sender supplied by the caller. |
| `payload` | Act-specific content. Offers and counteroffers contain `terms`. |

Agents may attach natural-language commentary to an event. Only the structured act affects the negotiation.

## Act types

| Act | Effect |
| --- | --- |
| `offer` | Opens a session. Only the session initiator can send it. |
| `counteroffer` | Replaces the previous offer with new terms and passes the turn to the other party |
| `accept` | Accepts the latest offer and completes the session |
| `reject` | Declines the current offer. The rejecting party receives the turn, unless the round limit has been reached, in which case the session ends. |
| `withdraw` | Ends an active or negotiating session. Either party can withdraw. |

## Goods terms

| Field | Required | Description |
| --- | --- | --- |
| `dealType` | Yes | Must be `goods` |
| `sku` | Yes | Product identifier |
| `quantity` | Yes | Positive integer |
| `unitPriceCents` | Yes | Nonnegative integer price in minor currency units |
| `currency` | Yes | Three-letter uppercase currency code |
| `title` | No | Product name |
| `warrantyMonths` | No | Warranty period in months |
| `shippingDays` | No | Shipping time in days |
| `returnsDays` | No | Return period in days |
| `notes` | No | Non-binding notes defined by the schema; omitted by the Python serializer |

The first offer establishes the session's SKU and currency. Later offers must use the same values.

## Session rules

A session starts in `active` and moves to `negotiating` after the opening offer. The recipient of an offer or counteroffer must make the next response, except that either party may withdraw.

The default limit is 10 rounds. Each counteroffer increases the round by one. A counteroffer beyond the limit raises an error.

`completed`, `rejected`, `withdrawn`, and `expired` are terminal states. The current state machine reserves `expired` but does not enforce message timestamps or expiration times. Numeric and other field constraints are defined in the JSON Schema files; the state machine does not automatically validate incoming messages against those files. An invalid act that raises a protocol error leaves the session unchanged.

## Buyer mandates and merchant policies

Both are local to their respective agents and are not included in negotiation messages.

A buyer mandate contains:

- `sku`, `currency`, and `quantity`, which must match the offered terms
- `max_unit_price_cents`, the maximum acceptable unit price
- `min_warranty_months`, the minimum acceptable warranty
- `max_shipping_days`, an optional maximum shipping time

A merchant policy defines the product, currency, list price, minimum price, maximum warranty, and minimum shipping time. The merchant agent checks incoming offers against this policy before accepting or countering.

## Deal records

Accepting an offer produces a deal record:

```json
{
  "schema": "urn:agent-bazaar:negotiation:v1:deal-record",
  "sessionId": "task-001",
  "contextId": "trip-001",
  "acceptedActId": "...",
  "terms": {},
  "parties": {
    "buyer": { "agentId": "buyer-agent-1" },
    "merchant": {
      "agentId": "merchant-budget",
      "endpoint": "http://127.0.0.1:8002"
    }
  },
  "transcriptHash": "<64 hexadecimal characters>",
  "recordHash": "<64 hexadecimal characters>"
}
```

The `terms` object contains the accepted goods terms. Party endpoints are optional.

### Hashing

`transcriptHash` is the SHA-256 hash of the transcript ordered by sequence number. Each transcript entry contains `actId`, `kind`, `sequence`, `round`, `sender`, `inReplyTo`, and, when present, `terms`.

`recordHash` is the SHA-256 hash of the deal record with `recordHash` omitted.

Both hashes use UTF-8 encoded JSON with object keys sorted, no insignificant whitespace, and non-ASCII characters escaped as Unicode sequences. In Python, this is equivalent to:

```python
json.dumps(value, sort_keys=True, separators=(",", ":"), ensure_ascii=True)
```

The same transcript, participants, and context produce the same hashes. These hashes allow detection of changes to a record. They are unsigned and do not authenticate either participant.

## Errors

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
| `MANDATE_EXCEEDED` | Terms violate the buyer mandate |
| `POLICY_VIOLATION` | Terms violate the merchant policy |
| `UNKNOWN_SKU` | The merchant does not sell the requested SKU |
