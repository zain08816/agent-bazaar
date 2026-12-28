from __future__ import annotations

from datetime import datetime, timedelta, timezone
from typing import Any
from uuid import uuid4

from agent_bazaar.deal import terms_to_wire
from agent_bazaar.session import ActKind, GoodsTerms, NegotiationAct, Party, parse_time
from agent_bazaar.validation import validate_schema

SCHEMA_PREFIX = "urn:agent-bazaar:negotiation:v1"


def _utc_now() -> datetime:
    return datetime.now(timezone.utc)


def terms_from_wire(data: dict[str, Any]) -> GoodsTerms:
    validate_schema("goods-terms", data)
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
        notes=data.get("notes"),
    )


def _format(value: datetime) -> str:
    return value.astimezone(timezone.utc).isoformat().replace("+00:00", "Z")


def act_to_wire(
    act: NegotiationAct,
    *,
    timestamp: datetime | None = None,
    expires_at: datetime | None = None,
) -> dict[str, Any]:
    if timestamp is not None:
        act.timestamp = _format(timestamp)
        if expires_at is None and act.kind in {"offer", "counteroffer"}:
            act.expires_at = _format(timestamp + timedelta(hours=1))
    elif act.timestamp is None:
        ts = _utc_now()
        act.timestamp = _format(ts)
        if expires_at is None and act.kind in {"offer", "counteroffer"} and act.expires_at is None:
            act.expires_at = _format(ts + timedelta(hours=1))
    if expires_at is not None:
        act.expires_at = _format(expires_at)

    payload: dict[str, Any] = {}
    if act.terms is not None:
        payload["terms"] = terms_to_wire(act.terms)
    if act.commentary:
        payload["commentary"] = act.commentary

    body: dict[str, Any] = {
        "schema": f"{SCHEMA_PREFIX}:{act.kind}",
        "actId": act.act_id,
        "sessionId": act.session_id,
        "inReplyTo": act.in_reply_to,
        "round": act.round,
        "sequence": act.sequence,
        "timestamp": act.timestamp,
        "payload": payload,
        "sender": act.sender,
    }
    if act.expires_at is not None:
        body["expiresAt"] = act.expires_at
    return body


def act_from_wire(data: dict[str, Any], *, default_sender: Party | None = None) -> NegotiationAct:
    if not isinstance(data, dict):
        raise ValueError("Act must be a JSON object")
    data = dict(data)
    schema = data.get("schema")
    if not isinstance(schema, str) or not schema.startswith(SCHEMA_PREFIX + ":"):
        raise ValueError(f"Unknown act schema: {schema}")
    kind = schema[len(SCHEMA_PREFIX) + 1 :]
    if kind not in {"offer", "counteroffer", "accept", "reject", "withdraw"}:
        raise ValueError(f"Unknown act schema: {schema}")
    if "sender" not in data and default_sender is not None:
        data["sender"] = default_sender
    validate_schema("offer" if kind == "counteroffer" else kind, data)

    payload = data["payload"]
    terms = terms_from_wire(payload["terms"]) if "terms" in payload else None
    expires = data.get("expiresAt")
    if expires is not None and parse_time(expires) <= parse_time(data["timestamp"]):
        raise ValueError("expiresAt must be after timestamp")

    return NegotiationAct(
        kind=kind,  # type: ignore[arg-type]
        act_id=data["actId"],
        session_id=data["sessionId"],
        round=int(data["round"]),
        sequence=int(data["sequence"]),
        sender=data["sender"],
        in_reply_to=data.get("inReplyTo"),
        terms=terms,
        timestamp=data["timestamp"],
        expires_at=expires,
        commentary=payload.get("commentary") or payload.get("reason"),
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
    now = _utc_now()
    return NegotiationAct(
        timestamp=_format(now),
        expires_at=_format(now + timedelta(hours=1)) if kind in {"offer", "counteroffer"} else None,
        kind=kind,
        act_id=act_id or new_act_id(),
        session_id=session_id,
        round=round,
        sequence=sequence,
        sender=sender,
        in_reply_to=in_reply_to,
        terms=terms,
    )
