import json
import subprocess
import sys
from pathlib import Path

import pytest
from jsonschema import Draft202012Validator
from referencing import Registry, Resource

from agent_bazaar import (
    GoodsTerms,
    NegotiationSession,
    ProtocolError,
    SessionState,
    act_to_wire,
    make_act,
)
from agent_bazaar_directory import app as directory
from agent_bazaar_merchant import app as merchant

ROOT = Path(__file__).resolve().parents[1]


@pytest.fixture(scope="module")
def schemas():
    loaded = {
        path.name.removesuffix(".schema.json"): json.loads(path.read_text())
        for path in (ROOT / "schemas" / "negotiation" / "v1").glob("*.schema.json")
    }
    registry = Registry().with_resources(
        (schema["$id"], Resource.from_contents(schema)) for schema in loaded.values()
    )
    return {
        name: Draft202012Validator(schema, registry=registry)
        for name, schema in loaded.items()
    }


def run_demo(*args):
    return subprocess.run(
        [sys.executable, str(ROOT / "apps" / "demo" / "run_negotiation.py"), "--json", *args],
        capture_output=True,
        text=True,
        check=False,
    )


def test_demo_messages_match_schemas(schemas):
    result = run_demo()
    assert result.returncode == 0, result.stderr
    data = json.loads(result.stdout)
    assert data["winner"]["merchant"] == "Budget Electronics"

    for event in data["timeline"]:
        if event["act"] is not None:
            kind = event["kind"]
            schemas["offer" if kind == "counteroffer" else kind].validate(event["act"])
        if event["deal"] is not None:
            schemas["deal-record"].validate(event["deal"])


def test_demo_without_eligible_deal():
    result = run_demo("--max-cents", "1000")
    assert result.returncode == 1
    assert json.loads(result.stdout)["winner"] is None


def test_invalid_act_does_not_change_session():
    session = NegotiationSession(
        session_id="session",
        buyer_agent_id="buyer",
        merchant_agent_id="merchant",
        initiator="buyer",
        max_rounds=1,
    )
    with pytest.raises(ProtocolError):
        session.apply(
            make_act(kind="offer", session_id="session", sequence=1, round=1, sender="buyer")
        )
    assert session.state == SessionState.ACTIVE
    assert session.current_turn is None
    assert session.transcript == []

    terms = GoodsTerms(sku="WH-1000XM5", quantity=1, unit_price_cents=7700, currency="USD")
    offer = make_act(
        kind="offer", session_id="session", sequence=1, round=1, sender="buyer", terms=terms
    )
    session.apply(offer)
    counter = make_act(
        kind="counteroffer",
        session_id="session",
        sequence=2,
        round=2,
        sender="merchant",
        in_reply_to=offer.act_id,
        terms=terms,
    )
    with pytest.raises(ProtocolError) as exc:
        session.apply(counter)
    assert exc.value.code == "MAX_ROUNDS"
    assert session.round == 1
    assert session.transcript == [offer]


def test_directory_registration_and_search():
    directory.reset_registry()
    try:
        card = merchant.agent.agent_card()
        directory.register(directory.RegisterBody(agent_id="merchant-budget", card=card))
        assert directory.search(sku="WH-1000XM5", q=None) == [
            {"agentId": "merchant-budget", "card": card}
        ]
        assert directory.search(sku=None, q="audio")[0]["agentId"] == "merchant-budget"
        assert directory.search(sku="unknown", q=None) == []
    finally:
        directory.reset_registry()


def test_merchant_http_negotiation(schemas):
    terms = GoodsTerms(
        sku="WH-1000XM5",
        quantity=1,
        unit_price_cents=7700,
        currency="USD",
        warranty_months=24,
    )
    act = make_act(
        kind="offer",
        session_id="http-test",
        sequence=1,
        round=1,
        sender="buyer",
        terms=terms,
    )
    body = merchant.NegotiateBody(
        contextId="http-trip", buyerAgentId="buyer", act=act_to_wire(act)
    )
    try:
        events = merchant.negotiate(body)["events"]
        assert [event["type"] for event in events] == ["act", "act"]
        quote = events[-1]["act"]
        assert quote["schema"].endswith(":counteroffer")
        accept = make_act(
            kind="accept",
            session_id="http-test",
            sequence=3,
            round=quote["round"],
            sender="buyer",
            in_reply_to=quote["actId"],
        )
        events = merchant.negotiate(
            merchant.NegotiateBody(contextId="http-trip", buyerAgentId="buyer", act=act_to_wire(accept))
        )["events"]
        assert [event["type"] for event in events] == ["act", "deal"]
        schemas["deal-record"].validate(events[-1]["deal"])
    finally:
        merchant.agent.sessions.pop("http-test", None)
