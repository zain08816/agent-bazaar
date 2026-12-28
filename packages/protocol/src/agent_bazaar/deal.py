from __future__ import annotations

import hashlib
import json
from dataclasses import dataclass
from typing import Any

from agent_bazaar.session import GoodsTerms, NegotiationAct, NegotiationSession


def _canonical_dumps(value: Any) -> str:
    """Deterministic JSON for hashing (sorted keys, no whitespace)."""
    return json.dumps(value, sort_keys=True, separators=(",", ":"), ensure_ascii=True)


def sha256_hex(value: Any) -> str:
    payload = value if isinstance(value, str) else _canonical_dumps(value)
    return hashlib.sha256(payload.encode("utf-8")).hexdigest()


def terms_to_wire(terms: GoodsTerms) -> dict[str, Any]:
    data: dict[str, Any] = {
        "dealType": terms.deal_type,
        "sku": terms.sku,
        "quantity": terms.quantity,
        "unitPriceCents": terms.unit_price_cents,
        "currency": terms.currency,
    }
    if terms.title:
        data["title"] = terms.title
    if terms.warranty_months is not None:
        data["warrantyMonths"] = terms.warranty_months
    if terms.shipping_days is not None:
        data["shippingDays"] = terms.shipping_days
    if terms.returns_days is not None:
        data["returnsDays"] = terms.returns_days
    if terms.notes:
        data["notes"] = terms.notes
    return data


def act_fingerprint(act: NegotiationAct) -> dict[str, Any]:
    body: dict[str, Any] = {
        "actId": act.act_id,
        "kind": act.kind,
        "sequence": act.sequence,
        "round": act.round,
        "sender": act.sender,
        "inReplyTo": act.in_reply_to,
    }
    if act.terms is not None:
        body["terms"] = terms_to_wire(act.terms)
    if act.expires_at is not None:
        body["expiresAt"] = act.expires_at
    return body


def transcript_hash(transcript: list[NegotiationAct]) -> str:
    ordered = [act_fingerprint(act) for act in sorted(transcript, key=lambda a: a.sequence)]
    return sha256_hex(ordered)


@dataclass
class DealRecord:
    session_id: str
    context_id: str
    accepted_act_id: str
    terms: GoodsTerms
    buyer_agent_id: str
    merchant_agent_id: str
    transcript_hash: str
    record_hash: str
    buyer_endpoint: str | None = None
    merchant_endpoint: str | None = None

    def to_wire(self) -> dict[str, Any]:
        parties = {
            "buyer": {"agentId": self.buyer_agent_id},
            "merchant": {"agentId": self.merchant_agent_id},
        }
        if self.buyer_endpoint:
            parties["buyer"]["endpoint"] = self.buyer_endpoint
        if self.merchant_endpoint:
            parties["merchant"]["endpoint"] = self.merchant_endpoint
        return {
            "schema": "urn:agent-bazaar:negotiation:v1:deal-record",
            "sessionId": self.session_id,
            "contextId": self.context_id,
            "acceptedActId": self.accepted_act_id,
            "terms": terms_to_wire(self.terms),
            "parties": parties,
            "transcriptHash": self.transcript_hash,
            "recordHash": self.record_hash,
        }


def build_deal_record(
    session: NegotiationSession,
    *,
    context_id: str,
    buyer_endpoint: str | None = None,
    merchant_endpoint: str | None = None,
) -> DealRecord:
    if session.accepted_terms is None:
        raise ValueError("Session has no accepted terms")
    accept = next((a for a in reversed(session.transcript) if a.kind == "accept"), None)
    if accept is None:
        raise ValueError("Session has no accept act")

    th = transcript_hash(session.transcript)
    draft = {
        "schema": "urn:agent-bazaar:negotiation:v1:deal-record",
        "sessionId": session.session_id,
        "contextId": context_id,
        "acceptedActId": accept.act_id,
        "terms": terms_to_wire(session.accepted_terms),
        "parties": {
            "buyer": {"agentId": session.buyer_agent_id},
            "merchant": {"agentId": session.merchant_agent_id},
        },
        "transcriptHash": th,
    }
    if buyer_endpoint:
        draft["parties"]["buyer"]["endpoint"] = buyer_endpoint
    if merchant_endpoint:
        draft["parties"]["merchant"]["endpoint"] = merchant_endpoint

    rh = sha256_hex(draft)
    return DealRecord(
        session_id=session.session_id,
        context_id=context_id,
        accepted_act_id=accept.act_id,
        terms=session.accepted_terms,
        buyer_agent_id=session.buyer_agent_id,
        merchant_agent_id=session.merchant_agent_id,
        transcript_hash=th,
        record_hash=rh,
        buyer_endpoint=buyer_endpoint,
        merchant_endpoint=merchant_endpoint,
    )


def deal_record_from_wire(data: dict[str, Any]) -> DealRecord:
    terms_data = data["terms"]
    terms = GoodsTerms(
        sku=terms_data["sku"],
        quantity=terms_data["quantity"],
        unit_price_cents=terms_data["unitPriceCents"],
        currency=terms_data["currency"],
        deal_type=terms_data.get("dealType", "goods"),
        title=terms_data.get("title"),
        warranty_months=terms_data.get("warrantyMonths"),
        shipping_days=terms_data.get("shippingDays"),
        returns_days=terms_data.get("returnsDays"),
        notes=terms_data.get("notes"),
    )
    return DealRecord(
        session_id=data["sessionId"],
        context_id=data["contextId"],
        accepted_act_id=data["acceptedActId"],
        terms=terms,
        buyer_agent_id=data["parties"]["buyer"]["agentId"],
        merchant_agent_id=data["parties"]["merchant"]["agentId"],
        transcript_hash=data["transcriptHash"],
        record_hash=data["recordHash"],
        buyer_endpoint=data["parties"]["buyer"].get("endpoint"),
        merchant_endpoint=data["parties"]["merchant"].get("endpoint"),
    )


def verify_deal_record_hash(record: DealRecord) -> bool:
    wire = record.to_wire()
    without_hash = {k: v for k, v in wire.items() if k != "recordHash"}
    return sha256_hex(without_hash) == record.record_hash
