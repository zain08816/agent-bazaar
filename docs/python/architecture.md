# Python architecture

Agent Bazaar consists of a shared Python protocol package, buyer and merchant agents, and a command-line demo. The [negotiation protocol](protocol.md) defines the messages exchanged between agents.

## Components

```mermaid
flowchart LR
    CLI[Command-line demo] --> Buyer[Buyer agent]
    Buyer --> Merchant[Merchant agent]
    Buyer --> Protocol[Protocol package]
    Merchant --> Protocol
    HTTP[Merchant HTTP service] --> Merchant
    Client[HTTP client] --> HTTP
    Client --> Directory[Directory service]
```

| Component | Responsibility |
| --- | --- |
| Protocol | Validates negotiation transitions, evaluates buyer mandates and merchant policies, serializes messages, and builds deal records |
| Buyer agent | Negotiates with each supplied merchant, records a timeline, and selects the best eligible deal |
| Merchant agent | Maintains negotiation sessions and accepts or counters offers according to its pricing policy |
| Directory | Stores merchant cards in memory and searches their catalogs |
| Command-line demo | Creates three sample merchants and runs a negotiation in one process |

## Package dependencies

```mermaid
flowchart LR
    Demo[apps/demo] --> Buyer[buyer-agent]
    Demo --> Merchant[merchant-agent]
    Buyer --> Merchant
    Buyer --> Protocol[protocol]
    Merchant --> Protocol
```

The directory service is independent of the other Python packages. The command-line demo uses its built-in merchant catalog directly. The directory and merchant HTTP services can be run separately as described in the [HTTP API reference](http-api.md).

## Negotiation flow

```mermaid
sequenceDiagram
    participant B as Buyer agent
    participant M as Merchant agent
    B->>M: Offer
    alt Offer meets merchant criteria
        M->>M: Accept offer
        M-->>B: Acceptance and deal record
    else Merchant proposes different terms
        M-->>B: Counteroffer
        alt Counteroffer satisfies buyer mandate
            B->>M: Accept
            M-->>B: Deal record
        else Further negotiation is possible
            B->>M: Counteroffer
        else Round limit reached
            B->>M: Withdraw
        end
    end
```

The buyer processes merchants sequentially and groups all negotiations under one `contextId`. Each merchant stores the session for its negotiation. The buyer records the events returned by the merchant and checks the hash of each returned deal record.

After all negotiations finish, the buyer filters deals against its mandate. It chooses the lowest unit price, then the longest warranty, then the shortest shipping time.

## Agent policies

The buyer mandate specifies the SKU, currency, quantity, maximum unit price, minimum warranty, and optional maximum shipping time. The buyer accepts a merchant's counteroffer only if it satisfies the mandate.

Each merchant has a list price, a minimum price, and limits on warranty and shipping. The sample merchants use three pricing strategies:

| Merchant | Strategy |
| --- | --- |
| Premium Audio Co | Higher prices and faster shipping |
| Budget Electronics | Lower prices and slower shipping |
| Warranty Plus Shop | At least 24 months of warranty |

All included strategies are deterministic and rule-based.

## State machine

```mermaid
stateDiagram-v2
    [*] --> active
    active --> negotiating: offer
    active --> withdrawn: withdraw
    negotiating --> negotiating: counteroffer
    negotiating --> negotiating: reject before round limit
    negotiating --> completed: accept
    negotiating --> rejected: reject at round limit
    negotiating --> withdrawn: withdraw
    completed --> [*]
    rejected --> [*]
    withdrawn --> [*]
```

The protocol also defines an `expired` state, which is terminal. The current implementation does not transition sessions into this state automatically.

## Deal records

When a negotiation is accepted, the merchant creates a deal record containing the accepted terms, the participants, a hash of the negotiation transcript, and a hash of the record itself. See [Deal records](protocol.md#deal-records) for the hashing procedure.

## Relationship to A2A

The protocol uses concepts from [A2A](https://a2a-protocol.org/): a negotiation corresponds to a task, a shopping trip corresponds to a context, and structured acts can be carried as message data parts. The current CLI exchanges acts through direct Python calls, and the merchant HTTP service uses its own JSON request format. The Go implementation provides A2A transport between independent agents; see the [Go architecture](../architecture.md).
