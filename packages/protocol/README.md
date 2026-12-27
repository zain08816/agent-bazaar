# Agent Bazaar protocol

A Python library containing the negotiation state machine, buyer mandates, merchant policies, message serialization, and deal record hashing. It depends only on the Python standard library.

From the repository root:

```bash
python -m pip install -e "./packages/protocol[dev]"
python -m pytest packages/protocol/tests -q
```

See the [protocol documentation](../../docs/python/protocol.md) for message formats and negotiation rules.
