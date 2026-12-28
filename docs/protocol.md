# Negotiation protocol

Agent Bazaar defines a JSON-based protocol for bilateral negotiation over goods. Each session is between one buyer and one merchant. Sessions belonging to the same shopping trip share a `contextId`.

Go and Python use the same versioned message format, defined by the [JSON Schema files](../schemas/negotiation/v1).

## Messages

```json
{
  "schema": "urn:agent-bazaar:negotiation:v1:counteroffer",
  "actId": "act_6924f57cb599",
  "sessionId": "sess_merchant-budget_8098ff54",
  "inReplyTo": "act_ce6db6eece7a",
  "round": 2,
  "sequence": 2,
  "timestamp": "2026-12-27T08:34:45.993785Z",
  "expiresAt": "2026-12-27T09:34:45.993785Z",
  "sender": "merchant",
  "payload": {
    "terms": {
      "currency": "USD",
      "dealType": "goods",
      "quantity": 1,
      "returnsDays": 30,
      "shippingDays": 5,
      "sku": "WH-1000XM5",
      "title": "Sony WH-1000XM5",
      "unitPriceCents": 7400,
      "warrantyMonths": 12
    }
  }
}
```

| Field | Description |
| --- | --- |
| `schema` | `urn:agent-bazaar:negotiation:v1:` followed by the act type: `offer`, `counteroffer`, `accept`, `reject`, or `withdraw` |
| `actId` | Unique identifier for the act |
| `sessionId` | Identifier of the negotiation session |
| `round` | Negotiation round, starting at 1 |
| `sequence` | Position in the session, starting at 1 and increasing by 1 for every act |
| `timestamp` | RFC 3339 time at which the act was created |
| `expiresAt` | RFC 3339 expiration time; required for offers and counteroffers. The default lifetime is one hour. |
| `sender` | `buyer` or `merchant` |
| `inReplyTo` | Identifier of the latest offer or counteroffer; required for counteroffers, acceptances, and rejections |
| `payload.terms` | Goods terms; required for offers and counteroffers |
| `payload.commentary` | Optional natural-language commentary, which does not affect the negotiation or its hashes |

Agents validate incoming messages against these schemas and reject unknown fields. An offer expires at the time specified by `expiresAt`. An expired offer cannot be accepted or countered, but either party can still withdraw from the session.

## Shopping trips

The buyer negotiates separately with each merchant. Merchants respond with quotes, which are counteroffers. The buyer compares the quotes, accepts only the selected quote, and withdraws from the other sessions. A merchant's quote creates no agreement until the buyer accepts it.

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

The default limit is 10 rounds; the Go engine creates sessions with a limit of 12 and allows up to four response iterations per merchant, or five when the mandate includes term preferences. An invalid act leaves the session unchanged.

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
| `category` | Optional product category; the buyer considers only products in this category |
| `maxTotalCents` | Optional maximum total price for the purchase |
| `minReturnsDays` | Optional minimum return period |
| `openingPriceCents` | Optional opening unit price offered by the buyer |
| `requireApproval` | If `true`, every deal requires human approval |
| `allowedMerchants` | Optional list of merchant identifiers the buyer may negotiate with |
| `preferences` | Optional [term preferences](#term-preferences) |

The engine checks expiration and the buyer agent when creating a negotiation and again before accepting a quote. Human approval cannot override the mandate's hard limits.

### Term preferences

`preferences` lets a buyer weigh warranty, shipping, and returns against price. These values remain private to the buyer. See [`examples/mandate-preferences.json`](../examples/mandate-preferences.json).

| Field | Description |
| --- | --- |
| `warrantyMonthValueCents` | Value per unit of one additional warranty month |
| `shippingDayValueCents` | Value per unit of shipping one day sooner |
| `returnsDayValueCents` | Value per unit of one additional return day |
| `preferredWarrantyMonths` | Optional warranty the buyer would like |
| `preferredShippingDays` | Optional shipping time the buyer would like |
| `preferredReturnsDays` | Optional return period the buyer would like |

The buyer ranks eligible quotes by unit price minus the value of their terms. When a preferred term is set, improvements beyond that term add no further value.

After receiving an eligible quote, the buyer asks for its preferred terms. It keeps those terms if the resulting quote satisfies the mandate and is worth at least as much as the earlier quote. Otherwise it returns to the earlier terms. If no values are set, the buyer keeps any preferred terms that satisfy the mandate. If a quote remains above the buyer's limit, the buyer may offer to reduce terms it has not valued or preferred, within the mandate's limits, in exchange for a lower price.

## Merchant policies

A merchant policy defines the product, currency, list price, minimum price, maximum warranty, and minimum shipping time. Each merchant also defines default warranty, shipping, and return terms. Products can also set a maximum return period and prices for additional warranty, faster shipping, and a longer return period. These prices raise both the quote and the minimum acceptable price for upgraded terms. Reduced terms can lower a quote by up to 10% of the list price, without going below the minimum price. See [merchant catalogs](deployment.md#merchant-catalogs) for the fields and [`internal/merchants/merchants.go`](../internal/merchants/merchants.go) for the sample policies and strategies.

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

`transcriptHash` is the SHA-256 hash of the selected session's transcript ordered by sequence number. Each entry contains `actId`, `kind`, `sequence`, `round`, `sender`, `inReplyTo` (`null` if absent), and, when present, `terms` and `expiresAt`. Commentary is excluded.

`recordHash` is the SHA-256 hash of the deal record with `recordHash` and `signatures` omitted.

Both hashes use UTF-8 encoded JSON with object keys sorted, no insignificant whitespace, and non-ASCII characters escaped as Unicode sequences. In Python:

```python
json.dumps(value, sort_keys=True, separators=(",", ":"), ensure_ascii=True)
```

Verify a record with [`POST /v1/deals/verify`](http-api.md#verify-a-deal-record). To check the transcript, recompute its hash from the selected session.

### Signatures

Go agents add an Ed25519 signature from both the buyer and the merchant in the `signatures` array. Each signature contains `party`, `agentId`, `algorithm`, `publicKey`, and `value`. Public keys and signatures are base64-encoded. The signed data is the canonical JSON of:

```json
{
  "agentId": "buyer-demo-001",
  "domain": "agent-bazaar:deal-signature:v1",
  "party": "buyer",
  "recordHash": "<record hash>"
}
```

Verify both signatures offline with `agent-bazaar verify DEAL_FILE`. To establish who signed a record, compare the signing public keys with keys obtained from a trusted source.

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
| `OFFER_EXPIRED` | The offer or message has expired |
| `MAX_ROUNDS` | A counteroffer exceeds the round limit |
