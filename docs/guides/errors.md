# Error Codes

| Code | When |
| --- | --- |
| `MANDATE_EXCEEDED` | Hard price/warranty/shipping/SKU rule failed |
| `MANDATE_EXPIRED` | `expiresAt` is in the past |
| `AGENT_UNREGISTERED` | Buyer agent not on allow-list |
| `IDEMPOTENCY_CONFLICT` | Same idempotency key, different mandate |
| `DECLINED` | Human declined consent |
| `NOT_FOUND` | Unknown negotiation id |
| `INVALID_REQUEST` | Malformed body or wrong state |

Envelope: `{ "error": { "code", "message", "details" } }`.
