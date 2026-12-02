from __future__ import annotations

from dataclasses import dataclass, field

from agent_bazaar.session import GoodsTerms, ProtocolError


@dataclass(frozen=True)
class MerchantPolicy:
    sku: str
    list_unit_price_cents: int
    floor_unit_price_cents: int
    currency: str = "USD"
    title: str = ""
    default_warranty_months: int = 12
    default_shipping_days: int = 5
    default_returns_days: int = 30
    max_warranty_months: int = 36
    min_shipping_days: int = 1
    allowed_levers: tuple[str, ...] = (
        "unitPriceCents",
        "warrantyMonths",
        "shippingDays",
    )
    requires_approval_above_cents: int | None = None
    tags: tuple[str, ...] = field(default_factory=tuple)

    def list_terms(self, quantity: int = 1) -> GoodsTerms:
        return GoodsTerms(
            sku=self.sku,
            quantity=quantity,
            unit_price_cents=self.list_unit_price_cents,
            currency=self.currency,
            title=self.title or self.sku,
            warranty_months=self.default_warranty_months,
            shipping_days=self.default_shipping_days,
            returns_days=self.default_returns_days,
        )

    def assert_within_policy(self, terms: GoodsTerms) -> None:
        if terms.sku != self.sku:
            raise ProtocolError("UNKNOWN_SKU", f"SKU {terms.sku} not in catalog")
        if terms.currency != self.currency:
            raise ProtocolError("POLICY_VIOLATION", "Currency mismatch")
        if terms.unit_price_cents < self.floor_unit_price_cents:
            raise ProtocolError(
                "POLICY_VIOLATION",
                f"Price {terms.unit_price_cents} below floor {self.floor_unit_price_cents}",
            )
        warranty = terms.warranty_months or 0
        if warranty > self.max_warranty_months:
            raise ProtocolError("POLICY_VIOLATION", "Warranty above merchant max")
        shipping = terms.shipping_days if terms.shipping_days is not None else self.default_shipping_days
        if shipping < self.min_shipping_days:
            raise ProtocolError("POLICY_VIOLATION", "Shipping faster than merchant allows")
