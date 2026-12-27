# Command-line demo

This demo runs a negotiation between one buyer agent and three sample merchants in a single process. It requires Python 3.11 or later.

From the repository root:

```bash
python3 apps/demo/run_negotiation.py --sku WH-1000XM5 --max-cents 8000 --warranty 24
```

Add `--json` to print the negotiation timeline and selected deal as JSON. The sample merchant catalog is defined in [`catalogs.py`](catalogs.py). See the [quickstart](../../docs/python/README.md) for all command-line options.
