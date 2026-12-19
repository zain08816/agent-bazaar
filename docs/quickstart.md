# Quickstart

## Requirements

- Python 3.11+
- Node 20+ (website only)

## Run the negotiation demo

```bash
cd /path/to/agent-bazaar
PYTHONPATH=packages/protocol/src:packages/merchant-agent/src:packages/buyer-agent/src:apps/demo \
  python apps/demo/run_negotiation.py --max-cents 8000 --warranty 24
```

You should see an offer timeline across three merchants and a winner with a Deal Record hash.

## Run protocol tests

```bash
cd packages/protocol
PYTHONPATH=src python3 -m pytest tests/ -q
```

## Run the website

```bash
cd apps/web
npm install
npm run dev
```

Open the printed localhost URL. Use **Run negotiation** on the Live demo section.

## Optional HTTP services

Directory:

```bash
PYTHONPATH=packages/directory/src \
  uvicorn agent_bazaar_directory.app:app --port 8000
```

Merchant:

```bash
BAZAAR_STYLE=budget PORT=8002 \
PYTHONPATH=packages/protocol/src:packages/merchant-agent/src \
  uvicorn agent_bazaar_merchant.app:app --port 8002
```
