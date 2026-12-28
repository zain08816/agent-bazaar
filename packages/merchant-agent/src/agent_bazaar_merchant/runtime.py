from __future__ import annotations

from dataclasses import dataclass, field

from agent_bazaar import (
    GoodsTerms,
    NegotiationAct,
    NegotiationSession,
    ProtocolError,
    SessionState,
    act_to_wire,
    build_deal_record,
    make_act,
)
from agent_bazaar_merchant.strategy import MerchantPersona, counter_terms


@dataclass
class MerchantNegotiation:
    persona: MerchantPersona
    session: NegotiationSession
    context_id: str
    commentary: list[str] = field(default_factory=list)

    def handle_buyer_act(self, act: NegotiationAct) -> list[dict]:
        """Apply buyer act and return zero or more merchant wire acts (+ optional deal)."""
        out: list[dict] = []
        self.session.apply(act)
        out.append({"type": "act", "act": act_to_wire(act), "commentary": None})

        if self.session.state == SessionState.COMPLETED:
            deal = build_deal_record(
                self.session,
                context_id=self.context_id,
                buyer_endpoint=None,
                merchant_endpoint=self.persona.endpoint,
            )
            out.append({"type": "deal", "deal": deal.to_wire()})
            return out

        if self.session.state != SessionState.NEGOTIATING:
            return out
        if self.session.current_turn != "merchant":
            return out

        response = self._decide(act)
        if response is None:
            return out

        self.session.apply(response)
        text = self._phrase(response)
        self.commentary.append(text)
        out.append({"type": "act", "act": act_to_wire(response), "commentary": text})

        if self.session.state == SessionState.COMPLETED:
            deal = build_deal_record(
                self.session,
                context_id=self.context_id,
                merchant_endpoint=self.persona.endpoint,
            )
            out.append({"type": "deal", "deal": deal.to_wire()})
        return out

    def _decide(self, incoming: NegotiationAct) -> NegotiationAct | None:
        latest_terms = self._latest_terms()
        if latest_terms is None:
            return None

        if incoming.kind in {"offer", "counteroffer"}:
            counter = counter_terms(self.persona, latest_terms)
            seq = self.session.sequence + 1
            if counter is None:
                # Confirm the buyer's terms with a quote; the buyer makes the final acceptance.
                counter = latest_terms
            return make_act(
                kind="counteroffer",
                session_id=self.session.session_id,
                sequence=seq,
                round=self.session.round + 1,
                sender="merchant",
                in_reply_to=self.session.latest_offer_act_id,
                terms=counter,
            )

        if incoming.kind == "reject":
            # Re-open with list-ish terms slightly softened.
            policy = self.persona.policy
            softened = GoodsTerms(
                sku=policy.sku,
                quantity=latest_terms.quantity,
                unit_price_cents=max(
                    policy.floor_unit_price_cents,
                    (policy.list_unit_price_cents + policy.floor_unit_price_cents) // 2,
                ),
                currency=policy.currency,
                title=policy.title,
                warranty_months=policy.default_warranty_months,
                shipping_days=policy.default_shipping_days,
                returns_days=policy.default_returns_days,
            )
            return make_act(
                kind="counteroffer",
                session_id=self.session.session_id,
                sequence=self.session.sequence + 1,
                round=self.session.round + 1,
                sender="merchant",
                in_reply_to=self.session.latest_offer_act_id,
                terms=softened,
            )
        return None

    def _latest_terms(self) -> GoodsTerms | None:
        for act in reversed(self.session.transcript):
            if act.terms is not None:
                return act.terms
        return None

    def _phrase(self, act: NegotiationAct) -> str:
        name = self.persona.name
        if act.kind == "accept":
            return f"{name}: Agreed — locking these terms."
        if act.kind == "counteroffer" and act.terms:
            t = act.terms
            dollars = t.unit_price_cents / 100
            return (
                f"{name}: Counter at ${dollars:.2f}, "
                f"{t.warranty_months or 0} mo warranty, ships in {t.shipping_days or '?'}d."
            )
        return f"{name}: {act.kind}"


@dataclass
class MerchantAgent:
    persona: MerchantPersona
    sessions: dict[str, MerchantNegotiation] = field(default_factory=dict)

    def agent_card(self) -> dict:
        p = self.persona.policy
        return {
            "name": self.persona.name,
            "description": f"Negotiates goods for {p.sku} within published policy floors.",
            "version": "0.1.0",
            "protocol": "agent-bazaar",
            "url": self.persona.endpoint,
            "skills": [
                {
                    "id": "negotiate-goods",
                    "tags": list(p.tags) or [self.persona.style, p.sku],
                }
            ],
            "capabilities": {
                "extensions": [
                    {
                        "uri": "https://agent-bazaar.dev/extensions/negotiate/v1",
                        "params": {
                            "dealTypes": ["goods"],
                            "skus": [p.sku],
                            "style": self.persona.style,
                        },
                    }
                ]
            },
            "catalog": [
                {
                    "sku": p.sku,
                    "title": p.title,
                    "listUnitPriceCents": p.list_unit_price_cents,
                    "currency": p.currency,
                    "tags": list(p.tags),
                }
            ],
        }

    def start_session(self, session_id: str, context_id: str, buyer_agent_id: str) -> MerchantNegotiation:
        session = NegotiationSession(
            session_id=session_id,
            buyer_agent_id=buyer_agent_id,
            merchant_agent_id=self.persona.agent_id,
            initiator="buyer",
        )
        neg = MerchantNegotiation(persona=self.persona, session=session, context_id=context_id)
        self.sessions[session_id] = neg
        return neg

    def handle(self, session_id: str, act: NegotiationAct, *, context_id: str, buyer_agent_id: str) -> list[dict]:
        try:
            if act.sender != "buyer":
                raise ProtocolError("NOT_YOUR_TURN", "Merchant service accepts buyer acts")
            neg = self.sessions.get(session_id)
            if neg is None:
                neg = self.start_session(session_id, context_id, buyer_agent_id)
            elif neg.context_id != context_id or neg.session.buyer_agent_id != buyer_agent_id:
                raise ProtocolError("INVALID_ACT", "Session belongs to a different buyer or context")
            return neg.handle_buyer_act(act)
        except ProtocolError as exc:
            return [{"type": "error", "code": exc.code, "message": str(exc)}]
