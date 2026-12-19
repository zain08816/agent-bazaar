# merchant-agent

Merchant runtime + deterministic counter strategy. Optional FastAPI server:

```bash
BAZAAR_STYLE=budget PORT=8002 PYTHONPATH=packages/protocol/src:packages/merchant-agent/src \
  uvicorn agent_bazaar_merchant.app:app --host 127.0.0.1 --port 8002
```
