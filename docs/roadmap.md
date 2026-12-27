# Roadmap

## Available

- Negotiation state machines and hashed deal records in Go and Python
- Rule-based buyer and merchant agents with buyer mandates and merchant pricing policies
- Merchant discovery by product and text
- Human approval for offers above a buyer's automatic approval threshold
- Command-line demos with three sample merchants
- Interactive web demo backed by the Go HTTP API
- Standalone Python HTTP services for merchant discovery and merchant negotiations

## Planned

- Connect the buyer agent to independently running directory and merchant services over HTTP
- Add A2A transport for discovery and negotiation
- Unify the Go and Python negotiation message formats
- Enforce offer expiration and validate messages against the JSON Schema definitions
- Sign deal records with Ed25519
- Add authentication and persistent storage to the HTTP services
- Support negotiation for services
- Integrate with a payment protocol

This roadmap describes possible future work. Priorities may change based on feedback in [GitHub issues](https://github.com/zain08816/agent-bazaar/issues).
