# Python implementation

The packages in `packages/` and the command-line demo in `apps/demo/` are the original Python implementation of Agent Bazaar. They provide an in-process negotiation demo and standalone HTTP services for the merchant and directory. The web app uses the [Go implementation](../architecture.md).

## Installation

Requires Python 3.11 or later. From the repository root:

```bash
python3 -m venv .venv
source .venv/bin/activate
python -m pip install \
  -e ./packages/protocol \
  -e ./packages/merchant-agent \
  -e ./packages/buyer-agent \
  -e ./packages/directory
```

## Command-line demo

The demo uses only the Python standard library and can also run without installing the packages:

```bash
python3 apps/demo/run_negotiation.py --sku WH-1000XM5 --max-cents 8000 --warranty 24
```

| Option | Default | Description |
| --- | --- | --- |
| `--sku` | `WH-1000XM5` | Product identifier. The sample merchants sell only `WH-1000XM5`. |
| `--max-cents` | `8000` | Maximum unit price in US cents |
| `--warranty` | `24` | Minimum warranty in months |
| `--json` | Off | Print the timeline, mandate, and selected deal as JSON |

The command exits with status `1` if no deal satisfies the mandate.

## HTTP services

With the virtual environment activated, start the directory:

```bash
uvicorn agent_bazaar_directory.app:app --host 127.0.0.1 --port 8000
```

In another terminal, activate the same environment and start a merchant:

```bash
BAZAAR_STYLE=budget uvicorn agent_bazaar_merchant.app:app --host 127.0.0.1 --port 8002
```

Interactive API documentation is available at `http://127.0.0.1:8000/docs` and `http://127.0.0.1:8002/docs`.

## Documentation

- [Architecture](architecture.md)
- [Negotiation protocol](protocol.md)
- [HTTP API](http-api.md)
