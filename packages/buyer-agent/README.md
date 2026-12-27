# Agent Bazaar buyer agent

The buyer agent negotiates with merchant agents in process and selects the lowest-priced deal that satisfies the buyer's mandate. Ties are resolved in favor of a longer warranty, followed by faster shipping.

Install the packages as described in the [quickstart](../../docs/python/README.md#installation). The [command-line demo](../../apps/demo/run_negotiation.py) shows how to create a `BuyerMandate`, pass a list of merchants to `BuyerAgent.shop()`, and read the resulting deal.
