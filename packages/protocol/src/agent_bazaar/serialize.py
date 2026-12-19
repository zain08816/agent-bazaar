from __future__ import annotations

from datetime import datetime, timedelta, timezone
from typing import Any
from uuid import uuid4

from agent_bazaar.deal import terms_to_wire
from agent_bazaar.session import ActKind, GoodsTerms, NegotiationAct, Party

SCHEMA_PREFIX = "urn:agent-bazaar:negotiation:v1"


def _utc_now() -> datetime:
    return datetime.now(timezone.utc)


def terms_from_wire(data: dict[str, Any]) -> GoodsTerms:
    return GoodsTerms(
        sku=data["sku"],
        quantity=int(data["quantity"]),
        unit_price_cents=int(data["unitPriceCents"]),
        currency=data["currency"],
        deal_type=data.get("dealType", "goods"),
        title=data.get("title"),
        warranty_months=data.get("warrantyMonths"),
        shipping_days=data.get("shippingDays"),
        returns_days=data.get("returnsDays"),
    )


def act_to_wire(
    act: NegotiationAct,
    *,
    timestamp: datetime | None = None,
    expires_at: datetime | None = None,
) -> dict[str, Any]:
    ts = timestamp or _utc_now()
    exp = expires_at
    if exp is None and act.kind in {"offer", "counteroffer"}:
        exp = ts + timedelta(hours=1)

    payload: dict[str, Any] = {}
    if act.terms is not None:
        payload["terms"] = terms_to_wire(act.terms)

    body: dict[str, Any] = {
        "schema": f"{SCHEMA_PREFIX}:{act.kind}",
        "actId": act.act_id,
        "sessionId": act.session_id,
        "inReplyTo": act.in_reply_to,
        "round": act.round,
        "sequence": act.sequence,
        "timestamp": ts.isoformat().replace("+00:00", "Z"),
        "payload": payload,
        "sender": act.sender,
    }
    if exp is not None:
        body["expiresAt"] = exp.isoformat().replace("+00:00", "Z")
    return body


def act_from_wire(data: dict[str, Any], *, default_sender: Party | None = None) -> NegotiationAct:
    schema = data["schema"]
    kind = schema.rsplit(":", 1)[-1]
    if kind not in {"offer", "counteroffer", "accept", "reject", "withdraw"}:
        raise ValueError(f"Unknown act schema: {schema}")

    terms = None
    payload = data.get("payload") or {}
    if "terms" in payload:
        terms = terms_from_wire(payload["terms"])

    sender = data.get("sender") or default_sender
    if sender not in {"buyer", "merchant"}:
        raise ValueError("Act requires sender buyer|merchant")

    return NegotiationAct(
        kind=kind,  # type: ignore[arg-type]
        act_id=data["actId"],
        session_id=data["sessionId"],
        round=int(data["round"]),
        sequence=int(data["sequence"]),
        sender=sender,
        in_reply_to=data.get("inReplyTo"),
        terms=terms,
    )


def new_act_id() -> str:
    return str(uuid4())


def make_act(
    *,
    kind: ActKind,
    session_id: str,
    sequence: int,
    round: int,
    sender: Party,
    in_reply_to: str | None = None,
    terms: GoodsTerms | None = None,
    act_id: str | None = None,
) -> NegotiationAct:
    return NegotiationAct(
        kind=kind,
        act_id=act_id or new_act_id(),
        session_id=session_id,
        round=round,
        sequence=sequence,
        sender=sender,
        in_reply_to=in_reply_to,
        terms=terms,
    )
