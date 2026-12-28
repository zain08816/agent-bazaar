from __future__ import annotations

from dataclasses import dataclass, field
from uuid import uuid4

from agent_bazaar import (
    BuyerMandate,
    DealRecord,
    GoodsTerms,
    NegotiationSession,
    SessionState,
    build_deal_record,
    make_act,
    verify_deal_record_hash,
)
from agent_bazaar.deal import deal_record_from_wire
from agent_bazaar_merchant.runtime import MerchantAgent
from agent_bazaar_merchant.strategy import MerchantPersona


@dataclass
class TimelineEvent:
    merchant_id: str
    merchant_name: str
    kind: str
    act: dict | None = None
    commentary: str | None = None
    deal: dict | None = None
    error: dict | None = None


@dataclass
class ShoppingTripResult:
    context_id: str
    mandate: BuyerMandate
    timeline: list[TimelineEvent]
    deals: list[DealRecord]
    winner: DealRecord | None
    winner_merchant_name: str | None


@dataclass
class BuyerAgent:
    agent_id: str = "buyer-agent-1"
    max_rounds_per_merchant: int = 6
    timeline: list[TimelineEvent] = field(default_factory=list)

    def shop(
        self,
        mandate: BuyerMandate,
        merchants: list[MerchantAgent],
        *,
        opening_price_cents: int | None = None,
    ) -> ShoppingTripResult:
        context_id = f"ctx-{uuid4()}"
        self.timeline = []
        quotes: list[tuple[MerchantAgent, str, GoodsTerms]] = []
        opened: list[tuple[MerchantAgent, str]] = []
        for merchant in merchants:
            session_id = f"task-{uuid4()}"
            opened.append((merchant, session_id))
            terms = self._negotiate_one(
                mandate, merchant, session_id, context_id, opening_price_cents
            )
            if terms is not None and mandate.allows(terms):
                quotes.append((merchant, session_id, terms))

        def key(item: tuple[MerchantAgent, str, GoodsTerms]):
            terms = item[2]
            return (
                terms.unit_price_cents,
                -(terms.warranty_months or 0),
                terms.shipping_days if terms.shipping_days is not None else 10**9,
            )

        winner = None
        winner_name = None
        winner_session = None
        for merchant, session_id, _ in sorted(quotes, key=key):
            session = merchant.sessions[session_id].session
            accept = make_act(
                kind="accept",
                session_id=session_id,
                sequence=session.sequence + 1,
                round=session.round,
                sender="buyer",
                in_reply_to=session.latest_offer_act_id,
            )
            winner = self._exchange(merchant.persona, merchant, session_id, context_id, accept)
            if winner is not None:
                winner_name = merchant.persona.name
                winner_session = session_id
                break

        for merchant, session_id in opened:
            if session_id == winner_session:
                continue
            neg = merchant.sessions.get(session_id)
            if neg and neg.session.state in {SessionState.ACTIVE, SessionState.NEGOTIATING}:
                withdraw = make_act(
                    kind="withdraw",
                    session_id=session_id,
                    sequence=neg.session.sequence + 1,
                    round=neg.session.round,
                    sender="buyer",
                )
                self._exchange(merchant.persona, merchant, session_id, context_id, withdraw)

        return ShoppingTripResult(
            context_id=context_id,
            mandate=mandate,
            timeline=self.timeline,
            deals=[winner] if winner is not None else [],
            winner=winner,
            winner_merchant_name=winner_name,
        )

    def _negotiate_one(
        self,
        mandate: BuyerMandate,
        merchant: MerchantAgent,
        session_id: str,
        context_id: str,
        opening_price_cents: int | None,
    ) -> GoodsTerms | None:
        persona = merchant.persona
        merchant.start_session(session_id, context_id, self.agent_id)

        open_price = opening_price_cents
        if open_price is None:
            open_price = min(
                mandate.max_unit_price_cents,
                max(persona.policy.floor_unit_price_cents, mandate.max_unit_price_cents - 300),
            )

        opening_terms = GoodsTerms(
            sku=mandate.sku,
            quantity=mandate.quantity,
            unit_price_cents=open_price,
            currency=mandate.currency,
            title=persona.policy.title,
            warranty_months=max(mandate.min_warranty_months, persona.policy.default_warranty_months),
            shipping_days=persona.policy.default_shipping_days,
            returns_days=persona.policy.default_returns_days,
        )
        offer = make_act(
            kind="offer",
            session_id=session_id,
            sequence=1,
            round=1,
            sender="buyer",
            terms=opening_terms,
        )
        self._exchange(persona, merchant, session_id, context_id, offer)

        for _ in range(self.max_rounds_per_merchant):
            remote = merchant.sessions[session_id].session
            if remote.state != SessionState.NEGOTIATING:
                break
            if remote.current_turn != "buyer":
                break

            latest = self._latest_terms(remote)
            if latest is None:
                break

            response = self._buyer_decide(mandate, persona, remote, latest)
            if response.kind == "accept":
                return latest
            self._exchange(persona, merchant, session_id, context_id, response)
            if response.kind == "withdraw":
                break

        return None

    def _exchange(
        self,
        persona: MerchantPersona,
        merchant: MerchantAgent,
        session_id: str,
        context_id: str,
        act,
    ) -> DealRecord | None:
        events = merchant.handle(
            session_id,
            act,
            context_id=context_id,
            buyer_agent_id=self.agent_id,
        )
        deal = self._ingest(persona, events)
        if deal is None:
            return None

        remote_session = merchant.sessions[session_id].session
        buyer_view = build_deal_record(
            remote_session,
            context_id=context_id,
            merchant_endpoint=persona.endpoint,
        )
        assert buyer_view.record_hash == deal.record_hash
        assert verify_deal_record_hash(deal)
        return deal

    def _buyer_decide(
        self,
        mandate: BuyerMandate,
        persona: MerchantPersona,
        session: NegotiationSession,
        latest: GoodsTerms,
    ):
        seq = session.sequence + 1
        if mandate.allows(latest):
            return make_act(
                kind="accept",
                session_id=session.session_id,
                sequence=seq,
                round=session.round,
                sender="buyer",
                in_reply_to=session.latest_offer_act_id,
            )

        if session.round >= self.max_rounds_per_merchant - 1:
            return make_act(
                kind="withdraw",
                session_id=session.session_id,
                sequence=seq,
                round=session.round,
                sender="buyer",
                in_reply_to=session.latest_offer_act_id,
            )

        next_price = min(
            mandate.max_unit_price_cents,
            max(
                persona.policy.floor_unit_price_cents,
                (latest.unit_price_cents + mandate.max_unit_price_cents) // 2,
            ),
        )
        next_price = min(next_price, mandate.max_unit_price_cents)

        terms = GoodsTerms(
            sku=mandate.sku,
            quantity=mandate.quantity,
            unit_price_cents=next_price,
            currency=mandate.currency,
            title=latest.title,
            warranty_months=max(mandate.min_warranty_months, latest.warranty_months or 0),
            shipping_days=latest.shipping_days,
            returns_days=latest.returns_days,
        )
        return make_act(
            kind="counteroffer",
            session_id=session.session_id,
            sequence=seq,
            round=session.round + 1,
            sender="buyer",
            in_reply_to=session.latest_offer_act_id,
            terms=terms,
        )

    def _ingest(self, persona: MerchantPersona, events: list[dict]) -> DealRecord | None:
        deal: DealRecord | None = None
        for event in events:
            if event["type"] == "act":
                kind = event["act"]["schema"].rsplit(":", 1)[-1]
                self.timeline.append(
                    TimelineEvent(
                        merchant_id=persona.agent_id,
                        merchant_name=persona.name,
                        kind=kind,
                        act=event["act"],
                        commentary=event.get("commentary"),
                    )
                )
            elif event["type"] == "deal":
                deal = deal_record_from_wire(event["deal"])
                self.timeline.append(
                    TimelineEvent(
                        merchant_id=persona.agent_id,
                        merchant_name=persona.name,
                        kind="deal-record",
                        deal=event["deal"],
                    )
                )
            elif event["type"] == "error":
                self.timeline.append(
                    TimelineEvent(
                        merchant_id=persona.agent_id,
                        merchant_name=persona.name,
                        kind="error",
                        error={"code": event["code"], "message": event["message"]},
                    )
                )
        return deal

    def _latest_terms(self, session: NegotiationSession) -> GoodsTerms | None:
        for act in reversed(session.transcript):
            if act.terms is not None:
                return act.terms
        return None

    def _pick_winner(
        self,
        mandate: BuyerMandate,
        deals: list[tuple[str, DealRecord]],
    ) -> tuple[str, DealRecord] | None:
        eligible = [(name, d) for name, d in deals if mandate.allows(d.terms)]
        if not eligible:
            return None

        def key(item: tuple[str, DealRecord]):
            terms = item[1].terms
            return (
                terms.unit_price_cents,
                -(terms.warranty_months or 0),
                terms.shipping_days if terms.shipping_days is not None else 10**9,
            )

        return sorted(eligible, key=key)[0]
