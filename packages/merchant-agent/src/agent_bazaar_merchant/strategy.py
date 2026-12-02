from __future__ import annotations

from dataclasses import dataclass

from agent_bazaar import GoodsTerms, MerchantPolicy


@dataclass(frozen=True)
class MerchantPersona:
    agent_id: str
    name: str
    endpoint: str
    policy: MerchantPolicy
    style: str  # premium | budget | warranty
    concession_cents: int = 150


def counter_terms(persona: MerchantPersona, incoming: GoodsTerms) -> GoodsTerms | None:
    """Deterministic counter within floor/policy. None means accept incoming."""
    policy = persona.policy
    policy.assert_within_policy(
        GoodsTerms(
            sku=incoming.sku,
            quantity=incoming.quantity,
            unit_price_cents=max(incoming.unit_price_cents, policy.floor_unit_price_cents),
            currency=incoming.currency,
            title=policy.title or incoming.title,
            warranty_months=incoming.warranty_months or policy.default_warranty_months,
            shipping_days=incoming.shipping_days or policy.default_shipping_days,
            returns_days=incoming.returns_days or policy.default_returns_days,
        )
    )

    # Accept if buyer already at/above a comfortable band.
    comfort = policy.floor_unit_price_cents + persona.concession_cents
    if incoming.unit_price_cents >= comfort:
        if persona.style == "warranty":
            want_warranty = max(incoming.warranty_months or 0, 24)
            if (incoming.warranty_months or 0) >= want_warranty:
                return None
        else:
            return None

    # Counter: move halfway toward comfort, never below floor.
    target = max(policy.floor_unit_price_cents, (incoming.unit_price_cents + comfort) // 2)
    if target < incoming.unit_price_cents:
        # Buyer offered higher than our target — accept by returning None after clamp
        if incoming.unit_price_cents >= policy.floor_unit_price_cents:
            return None

    warranty = incoming.warranty_months or policy.default_warranty_months
    shipping = incoming.shipping_days or policy.default_shipping_days

    if persona.style == "premium":
        target = max(target, policy.floor_unit_price_cents + 200)
        warranty = max(warranty, policy.default_warranty_months)
    elif persona.style == "budget":
        target = max(policy.floor_unit_price_cents, min(target, comfort))
        shipping = max(policy.min_shipping_days, min(shipping, 7))
    elif persona.style == "warranty":
        warranty = max(warranty, 24, policy.default_warranty_months)
        target = max(policy.floor_unit_price_cents, target)

    return GoodsTerms(
        sku=policy.sku,
        quantity=incoming.quantity,
        unit_price_cents=target,
        currency=policy.currency,
        title=policy.title or incoming.title,
        warranty_months=min(warranty, policy.max_warranty_months),
        shipping_days=max(shipping, policy.min_shipping_days),
        returns_days=incoming.returns_days or policy.default_returns_days,
    )


def opening_counter(persona: MerchantPersona, buyer_offer: GoodsTerms) -> GoodsTerms | None:
    return counter_terms(persona, buyer_offer)
