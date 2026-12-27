# Agent Bazaar merchant agent

The merchant agent accepts or counters offers using deterministic pricing rules and a merchant policy.

After [installing the Python packages](../../docs/python/README.md#installation), start the HTTP service:

```bash
BAZAAR_STYLE=budget uvicorn agent_bazaar_merchant.app:app --host 127.0.0.1 --port 8002
```

Available strategies are `premium`, `budget`, and `warranty`. See the [HTTP API reference](../../docs/python/http-api.md#merchant-service) for configuration and request examples.
