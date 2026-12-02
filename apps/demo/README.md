# Demo CLI

In-process shopping trip: one buyer agent negotiates with three merchant personas.

```bash
# from repo root
PYTHONPATH=packages/protocol/src:packages/merchant-agent/src:packages/buyer-agent/src:apps/demo \
  python apps/demo/run_negotiation.py --sku WH-1000XM5 --max-cents 8000 --warranty 24
```

Add `--json` for a machine-readable timeline + deal record.
