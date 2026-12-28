import json
from datetime import timedelta
from pathlib import Path

import pytest

from agent_bazaar import NegotiationSession, ProtocolError, build_deal_record
from agent_bazaar.serialize import act_from_wire, act_to_wire, make_act
from agent_bazaar.session import parse_time

ROOT = Path(__file__).resolve().parents[1]


def test_shared_schemas_match():
    canonical = ROOT / "schemas" / "negotiation" / "v1"
    bundled = ROOT / "packages" / "protocol" / "src" / "agent_bazaar" / "schemas"
    names = sorted(p.name for p in canonical.glob("*.json"))
    assert names == sorted(p.name for p in bundled.glob("*.json"))
    for name in names:
        assert (canonical / name).read_bytes() == (bundled / name).read_bytes()


def test_shared_protocol_fixture():
    fixture = json.loads((ROOT / "schemas" / "testdata" / "negotiation.json").read_text())
    expected = fixture["deal"]
    session = NegotiationSession(
        session_id=expected["sessionId"],
        buyer_agent_id=fixture["buyerAgentId"],
        merchant_agent_id=fixture["merchantAgentId"],
        initiator="buyer",
        max_rounds=12,
    )
    for wire in fixture["transcript"]:
        act = act_from_wire(wire)
        session.apply(act, now=parse_time(act.timestamp))
        assert act_to_wire(act) == wire
    deal = build_deal_record(session, context_id=expected["contextId"])
    assert deal.to_wire() == expected


def test_expired_offer_cannot_be_accepted():
    fixture = json.loads((ROOT / "schemas" / "testdata" / "negotiation.json").read_text())
    offer = act_from_wire(fixture["transcript"][0])
    session = NegotiationSession(offer.session_id, "buyer", "merchant", "buyer")
    session.apply(offer, now=parse_time(offer.timestamp))
    accept = make_act(
        kind="accept",
        session_id=offer.session_id,
        sequence=2,
        round=1,
        sender="merchant",
        in_reply_to=offer.act_id,
    )
    with pytest.raises(ProtocolError) as error:
        session.apply(accept, now=parse_time(offer.expires_at) + timedelta(seconds=0))
    assert error.value.code == "OFFER_EXPIRED"
    assert session.sequence == 1


@pytest.mark.parametrize("field", ["sender", "timestamp", "expiresAt", "sessionId"])
def test_required_message_fields(field):
    fixture = json.loads((ROOT / "schemas" / "testdata" / "negotiation.json").read_text())
    wire = fixture["transcript"][0]
    del wire[field]
    with pytest.raises(ValueError):
        act_from_wire(wire)
