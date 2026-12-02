import pytest

from agent_bazaar import (
    BuyerMandate,
    GoodsTerms,
    MerchantPolicy,
    NegotiationAct,
    NegotiationSession,
    ProtocolError,
    SessionState,
    build_deal_record,
    verify_deal_record_hash,
)


def _terms(price: int = 8999, warranty: int = 12) -> GoodsTerms:
    return GoodsTerms(
        sku="WH-1000XM5",
        quantity=1,
        unit_price_cents=price,
        currency="USD",
        warranty_months=warranty,
        shipping_days=5,
        returns_days=30,
        title="Sony WH-1000XM5",
    )


def _offer(session: NegotiationSession, seq: int, price: int, kind: str = "offer") -> NegotiationAct:
    return NegotiationAct(
        kind=kind,  # type: ignore[arg-type]
        act_id=f"act-{seq}",
        session_id=session.session_id,
        round=1 if kind == "offer" else session.round + 1,
        sequence=seq,
        sender="buyer",
        in_reply_to=None if kind == "offer" else session.latest_offer_act_id,
        terms=_terms(price),
    )


def test_happy_path_offer_counter_accept() -> None:
    session = NegotiationSession(
        session_id="sess-1",
        buyer_agent_id="buyer",
        merchant_agent_id="merchant",
        initiator="buyer",
    )

    session.apply(_offer(session, 1, 8500))
    assert session.state == SessionState.NEGOTIATING
    assert session.current_turn == "merchant"

    counter = NegotiationAct(
        kind="counteroffer",
        act_id="act-2",
        session_id="sess-1",
        round=2,
        sequence=2,
        sender="merchant",
        in_reply_to="act-1",
        terms=_terms(8200),
    )
    session.apply(counter)
    assert session.current_turn == "buyer"

    accept = NegotiationAct(
        kind="accept",
        act_id="act-3",
        session_id="sess-1",
        round=2,
        sequence=3,
        sender="buyer",
        in_reply_to="act-2",
    )
    session.apply(accept)
    assert session.state == SessionState.COMPLETED
    assert session.accepted_terms is not None
    assert session.accepted_terms.unit_price_cents == 8200

    deal = build_deal_record(session, context_id="ctx-1")
    assert verify_deal_record_hash(deal)
    again = build_deal_record(session, context_id="ctx-1")
    assert deal.record_hash == again.record_hash


def test_not_your_turn() -> None:
    session = NegotiationSession(
        session_id="sess-1",
        buyer_agent_id="buyer",
        merchant_agent_id="merchant",
        initiator="buyer",
    )
    session.apply(_offer(session, 1, 8500))

    bad_counter = NegotiationAct(
        kind="counteroffer",
        act_id="act-2",
        session_id="sess-1",
        round=2,
        sequence=2,
        sender="buyer",
        in_reply_to="act-1",
        terms=_terms(8000),
    )
    with pytest.raises(ProtocolError) as exc:
        session.apply(bad_counter)
    assert exc.value.code == "NOT_YOUR_TURN"


def test_withdraw_and_reject() -> None:
    session = NegotiationSession(
        session_id="sess-2",
        buyer_agent_id="buyer",
        merchant_agent_id="merchant",
        initiator="buyer",
        max_rounds=2,
    )
    session.apply(_offer(session, 1, 8500))
    session.apply(
        NegotiationAct(
            kind="reject",
            act_id="act-2",
            session_id="sess-2",
            round=1,
            sequence=2,
            sender="merchant",
            in_reply_to="act-1",
        )
    )
    assert session.state == SessionState.NEGOTIATING
    assert session.current_turn == "merchant"

    session.apply(
        NegotiationAct(
            kind="counteroffer",
            act_id="act-3",
            session_id="sess-2",
            round=2,
            sequence=3,
            sender="merchant",
            in_reply_to="act-1",
            terms=_terms(8400),
        )
    )
    session.apply(
        NegotiationAct(
            kind="reject",
            act_id="act-4",
            session_id="sess-2",
            round=2,
            sequence=4,
            sender="buyer",
            in_reply_to="act-3",
        )
    )
    assert session.state == SessionState.REJECTED


def test_mandate_and_policy() -> None:
    mandate = BuyerMandate(
        sku="WH-1000XM5",
        max_unit_price_cents=8000,
        min_warranty_months=24,
    )
    assert mandate.allows(_terms(7900, warranty=24))
    assert not mandate.allows(_terms(8100, warranty=24))
    assert not mandate.allows(_terms(7900, warranty=12))

    policy = MerchantPolicy(
        sku="WH-1000XM5",
        list_unit_price_cents=8999,
        floor_unit_price_cents=7500,
        title="Sony WH-1000XM5",
    )
    policy.assert_within_policy(_terms(7600))
    with pytest.raises(ProtocolError) as exc:
        policy.assert_within_policy(_terms(7000))
    assert exc.value.code == "POLICY_VIOLATION"


def test_currency_lock() -> None:
    session = NegotiationSession(
        session_id="sess-3",
        buyer_agent_id="buyer",
        merchant_agent_id="merchant",
        initiator="buyer",
    )
    session.apply(_offer(session, 1, 8500))
    bad = NegotiationAct(
        kind="counteroffer",
        act_id="act-2",
        session_id="sess-3",
        round=2,
        sequence=2,
        sender="merchant",
        in_reply_to="act-1",
        terms=GoodsTerms(
            sku="WH-1000XM5",
            quantity=1,
            unit_price_cents=8200,
            currency="EUR",
        ),
    )
    with pytest.raises(ProtocolError) as exc:
        session.apply(bad)
    assert exc.value.code == "INVALID_ACT"
