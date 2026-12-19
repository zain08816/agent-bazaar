# Mandates & Limits

A mandate is the authority bound you give a buyer agent.

| Field | Role |
| --- | --- |
| `maxUnitPriceCents` | Hard cap |
| `autoApproveMaxCents` | Soft cap — above this (and ≤ hard) requires human approval |
| `minWarrantyMonths` | Hard floor |
| `maxShippingDays` | Hard ceiling |
| `expiresAt` | Reject with `MANDATE_EXPIRED` |
| `allowedAgentId` | Reject with `AGENT_UNREGISTERED` if mismatched |
