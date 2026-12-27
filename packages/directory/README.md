# Agent Bazaar directory

An in-memory FastAPI service for registering merchants and searching their catalogs by SKU, title, or tag.

After [installing the Python packages](../../docs/python/README.md#installation), run:

```bash
uvicorn agent_bazaar_directory.app:app --host 127.0.0.1 --port 8000
```

See the [HTTP API reference](../../docs/python/http-api.md#directory-service) for endpoints and examples.
