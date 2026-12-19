from __future__ import annotations

import os
from typing import Any

from fastapi import FastAPI, HTTPException
from pydantic import BaseModel, Field

from agent_bazaar import MerchantPolicy, act_from_wire
from agent_bazaar_merchant.runtime import MerchantAgent
from agent_bazaar_merchant.strategy import MerchantPersona

STYLE = os.getenv("BAZAAR_STYLE", "budget")
HOST = os.getenv("HOST", "127.0.0.1")
PORT = int(os.getenv("PORT", "8002"))
AGENT_ID = os.getenv("BAZAAR_AGENT_ID", f"merchant-{STYLE}")
NAME = os.getenv("BAZAAR_NAME", "Budget Electronics")


def _persona() -> MerchantPersona:
    floors = {
        "premium": (8999, 8200, 250, 12, 2),
        "budget": (8499, 7400, 100, 12, 5),
        "warranty": (8799, 7600, 180, 24, 4),
    }
    list_price, floor, concession, warranty, shipping = floors.get(STYLE, floors["budget"])
    return MerchantPersona(
        agent_id=AGENT_ID,
        name=NAME,
        endpoint=f"http://{HOST}:{PORT}",
        style=STYLE if STYLE in {"premium", "budget", "warranty"} else "budget",
        concession_cents=concession,
        policy=MerchantPolicy(
            sku="WH-1000XM5",
            title="Sony WH-1000XM5",
            list_unit_price_cents=list_price,
            floor_unit_price_cents=floor,
            default_warranty_months=warranty,
            default_shipping_days=shipping,
            tags=("audio", STYLE, "WH-1000XM5"),
        ),
    )


agent = MerchantAgent(_persona())
app = FastAPI(title=f"Agent Bazaar Merchant ({NAME})", version="0.1.0")


class NegotiateBody(BaseModel):
    context_id: str = Field(alias="contextId")
    buyer_agent_id: str = Field(alias="buyerAgentId")
    act: dict[str, Any]


@app.get("/health")
def health() -> dict:
    return {"ok": True, "agentId": agent.persona.agent_id}


@app.get("/.well-known/agent-card.json")
def agent_card() -> dict:
    return agent.agent_card()


@app.post("/negotiate")
def negotiate(body: NegotiateBody) -> dict:
    try:
        act = act_from_wire(body.act, default_sender="buyer")
    except Exception as exc:  # noqa: BLE001
        raise HTTPException(status_code=400, detail=str(exc)) from exc
    events = agent.handle(
        act.session_id,
        act,
        context_id=body.context_id,
        buyer_agent_id=body.buyer_agent_id,
    )
    return {"events": events}
