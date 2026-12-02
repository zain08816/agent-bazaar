from __future__ import annotations

from dataclasses import dataclass

from agent_bazaar.session import GoodsTerms, ProtocolError


@dataclass(frozen=True)
class BuyerMandate:
    sku: str
    max_unit_price_cents: int
    currency: str = "USD"
    quantity: int = 1
    min_warranty_months: int = 0
    max_shipping_days: int | None = None

    def allows(self, terms: GoodsTerms) -> bool:
        if terms.sku != self.sku:
            return False
        if terms.currency != self.currency:
            return False
        if terms.quantity != self.quantity:
            return False
        if terms.unit_price_cents > self.max_unit_price_cents:
            return False
        warranty = terms.warranty_months or 0
        if warranty < self.min_warranty_months:
            return False
        if self.max_shipping_days is not None:
            shipping = terms.shipping_days if terms.shipping_days is not None else 10**9
            if shipping > self.max_shipping_days:
                return False
        return True

    def assert_allows(self, terms: GoodsTerms) -> None:
        if not self.allows(terms):
            raise ProtocolError(
                "MANDATE_EXCEEDED",
                "Terms violate buyer mandate (price, warranty, shipping, or identity)",
            )
