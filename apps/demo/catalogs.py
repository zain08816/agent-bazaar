from __future__ import annotations

from agent_bazaar import MerchantPolicy
from agent_bazaar_merchant.runtime import MerchantAgent
from agent_bazaar_merchant.strategy import MerchantPersona

SKU = "WH-1000XM5"
TITLE = "Sony WH-1000XM5"


def default_merchants() -> list[MerchantAgent]:
    premium = MerchantAgent(
        MerchantPersona(
            agent_id="merchant-premium",
            name="Premium Audio Co",
            endpoint="http://127.0.0.1:8001",
            style="premium",
            concession_cents=250,
            policy=MerchantPolicy(
                sku=SKU,
                title=TITLE,
                list_unit_price_cents=8999,
                floor_unit_price_cents=8200,
                default_warranty_months=12,
                default_shipping_days=2,
                tags=("audio", "premium", SKU),
            ),
        )
    )
    budget = MerchantAgent(
        MerchantPersona(
            agent_id="merchant-budget",
            name="Budget Electronics",
            endpoint="http://127.0.0.1:8002",
            style="budget",
            concession_cents=100,
            policy=MerchantPolicy(
                sku=SKU,
                title=TITLE,
                list_unit_price_cents=8499,
                floor_unit_price_cents=7400,
                default_warranty_months=12,
                default_shipping_days=5,
                tags=("audio", "budget", SKU),
            ),
        )
    )
    warranty = MerchantAgent(
        MerchantPersona(
            agent_id="merchant-warranty",
            name="Warranty Plus Shop",
            endpoint="http://127.0.0.1:8003",
            style="warranty",
            concession_cents=180,
            policy=MerchantPolicy(
                sku=SKU,
                title=TITLE,
                list_unit_price_cents=8799,
                floor_unit_price_cents=7600,
                default_warranty_months=24,
                max_warranty_months=36,
                default_shipping_days=4,
                tags=("audio", "warranty", SKU),
            ),
        )
    )
    return [premium, budget, warranty]
