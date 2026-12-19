#!/usr/bin/env python3
"""CLI demo: buyer agent negotiates with multiple merchants in-process."""

from __future__ import annotations

import argparse
import json
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
sys.path[:0] = [
    str(ROOT / "packages" / "protocol" / "src"),
    str(ROOT / "packages" / "merchant-agent" / "src"),
    str(ROOT / "packages" / "buyer-agent" / "src"),
    str(Path(__file__).resolve().parent),
]

from agent_bazaar import BuyerMandate  # noqa: E402
from agent_bazaar_buyer import BuyerAgent  # noqa: E402
from catalogs import SKU, default_merchants  # noqa: E402


def format_money(cents: int) -> str:
    return f"${cents / 100:.2f}"


def main() -> int:
    parser = argparse.ArgumentParser(description="Agent Bazaar negotiation demo")
    parser.add_argument("--sku", default=SKU)
    parser.add_argument("--max-cents", type=int, default=8000)
    parser.add_argument("--warranty", type=int, default=24, dest="min_warranty")
    parser.add_argument("--json", action="store_true", help="Print machine-readable result")
    args = parser.parse_args()

    mandate = BuyerMandate(
        sku=args.sku,
        max_unit_price_cents=args.max_cents,
        min_warranty_months=args.min_warranty,
    )
    merchants = default_merchants()
    buyer = BuyerAgent()
    result = buyer.shop(mandate, merchants)

    if args.json:
        payload = {
            "contextId": result.context_id,
            "mandate": {
                "sku": mandate.sku,
                "maxUnitPriceCents": mandate.max_unit_price_cents,
                "minWarrantyMonths": mandate.min_warranty_months,
            },
            "timeline": [
                {
                    "merchant": e.merchant_name,
                    "kind": e.kind,
                    "act": e.act,
                    "commentary": e.commentary,
                    "deal": e.deal,
                    "error": e.error,
                }
                for e in result.timeline
            ],
            "winner": None
            if result.winner is None
            else {
                "merchant": result.winner_merchant_name,
                "deal": result.winner.to_wire(),
            },
        }
        print(json.dumps(payload, indent=2))
        return 0 if result.winner else 1

    print("Agent Bazaar — negotiation demo")
    print("=" * 40)
    print(
        f"Mandate: {mandate.sku} · max {format_money(mandate.max_unit_price_cents)} · "
        f"warranty ≥ {mandate.min_warranty_months} mo"
    )
    print(f"Context: {result.context_id}")
    print()
    print("Offer timeline")
    print("-" * 40)
    for event in result.timeline:
        if event.kind == "deal-record" and event.deal:
            print(
                f"[{event.merchant_name}] DEAL "
                f"{format_money(event.deal['terms']['unitPriceCents'])} · "
                f"hash {event.deal['recordHash'][:12]}…"
            )
            continue
        if event.error:
            print(f"[{event.merchant_name}] ERROR {event.error['code']}: {event.error['message']}")
            continue
        price = ""
        if event.act and event.act.get("payload", {}).get("terms"):
            price = f" @ {format_money(event.act['payload']['terms']['unitPriceCents'])}"
        note = f" — {event.commentary}" if event.commentary else ""
        print(f"[{event.merchant_name}] {event.kind}{price}{note}")

    print()
    if result.winner is None:
        print("No mandate-compliant deal.")
        return 1

    terms = result.winner.terms
    print(
        f"Winner: {result.winner_merchant_name} · "
        f"{format_money(terms.unit_price_cents)} · "
        f"{terms.warranty_months} mo warranty"
    )
    print(f"Deal record hash: {result.winner.record_hash}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
