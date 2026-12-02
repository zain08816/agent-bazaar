from __future__ import annotations

from fastapi import FastAPI, HTTPException, Query
from pydantic import BaseModel, Field

app = FastAPI(title="Agent Bazaar Directory", version="0.1.0")

_REGISTRY: dict[str, dict] = {}


class RegisterBody(BaseModel):
    agent_id: str = Field(min_length=1)
    card: dict


@app.get("/health")
def health() -> dict:
    return {"ok": True}


@app.get("/merchants")
def list_merchants() -> list[dict]:
    return [{"agentId": k, **v} for k, v in _REGISTRY.items()]


@app.post("/merchants")
def register(body: RegisterBody) -> dict:
    _REGISTRY[body.agent_id] = {"card": body.card}
    return {"agentId": body.agent_id, "ok": True}


@app.get("/search")
def search(sku: str | None = Query(default=None), q: str | None = Query(default=None)) -> list[dict]:
    results: list[dict] = []
    needle = (q or "").lower()
    for agent_id, row in _REGISTRY.items():
        card = row["card"]
        catalog = card.get("catalog") or []
        matched = False
        for item in catalog:
            if sku and item.get("sku") == sku:
                matched = True
            if needle and (
                needle in str(item.get("sku", "")).lower()
                or needle in str(item.get("title", "")).lower()
                or any(needle in str(t).lower() for t in item.get("tags") or [])
            ):
                matched = True
        if not sku and not needle:
            matched = True
        if matched:
            results.append({"agentId": agent_id, "card": card})
    return results


@app.get("/merchants/{agent_id}")
def get_merchant(agent_id: str) -> dict:
    if agent_id not in _REGISTRY:
        raise HTTPException(status_code=404, detail="Unknown merchant")
    return {"agentId": agent_id, "card": _REGISTRY[agent_id]["card"]}


def reset_registry() -> None:
    _REGISTRY.clear()
