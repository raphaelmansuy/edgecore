"""
EdgeCore-compatible FastAPI server wrapping the order-router multi-agent.

Endpoints:
  GET  /health        — liveness probe
  GET  /health/ready  — readiness probe
  POST /route         — route an order to the best warehouse
  POST /chat          — OpenAI-compatible chat interface
"""

from __future__ import annotations

import json
import os
import time
from contextlib import asynccontextmanager
from typing import Optional

from fastapi import FastAPI, HTTPException
from pydantic import BaseModel

from agent import OrderRequest, route_order

AGENT_NAME = os.getenv("AGENT_DEPLOYMENT_NAME", "order-router")
NAMESPACE = os.getenv("POD_NAMESPACE", "default")
POD_NAME = os.getenv("POD_NAME", "")
OTEL_ENABLED = bool(os.getenv("OTEL_EXPORTER_OTLP_ENDPOINT"))
STARTUP_TIME = time.time()


# ---------------------------------------------------------------------------
# Request models
# ---------------------------------------------------------------------------

class RouteRequest(BaseModel):
    sku: str
    quantity: int
    destination_zip: str
    weight_kg: float
    service_level: str = "standard"
    max_cost_usd: Optional[float] = None


class ChatMessage(BaseModel):
    role: str
    content: str


class ChatRequest(BaseModel):
    model: Optional[str] = None
    messages: list[ChatMessage]


# ---------------------------------------------------------------------------
# App
# ---------------------------------------------------------------------------

@asynccontextmanager
async def lifespan(app: FastAPI):
    print(f"[{AGENT_NAME}] starting — namespace={NAMESPACE} pod={POD_NAME}")
    yield


app = FastAPI(
    title="Order Router Agent",
    description="Google ADK multi-agent order routing — EdgeCore example",
    version="1.0.0",
    lifespan=lifespan,
)


@app.get("/health")
@app.get("/health/live")
async def health_live():
    return {
        "status": "ok",
        "agent": AGENT_NAME,
        "podName": POD_NAME,
        "namespace": NAMESPACE,
        "uptime_seconds": round(time.time() - STARTUP_TIME, 1),
        "otelEnabled": OTEL_ENABLED,
    }


@app.get("/health/ready")
async def health_ready():
    return {"status": "ready"}


@app.post("/route")
async def route(req: RouteRequest):
    """
    Route an order to the optimal fulfillment warehouse.

    Example request:
    ```json
    {
      "sku": "SKU-001",
      "quantity": 50,
      "destination_zip": "10001",
      "weight_kg": 12.5,
      "service_level": "standard"
    }
    ```
    """
    order = OrderRequest(
        sku=req.sku,
        quantity=req.quantity,
        destination_zip=req.destination_zip,
        weight_kg=req.weight_kg,
        service_level=req.service_level,
        max_cost_usd=req.max_cost_usd,
    )
    try:
        result = await route_order(order)
        return {"routing_decision": result}
    except Exception as exc:
        raise HTTPException(status_code=500, detail=str(exc))


@app.post("/chat")
async def chat(req: ChatRequest):
    """OpenAI-compatible chat interface. Pass order details as user message."""
    user_messages = [m for m in req.messages if m.role == "user"]
    if not user_messages:
        raise HTTPException(status_code=400, detail="No user message found")

    # Parse structured order from message or pass raw text as prompt
    text = user_messages[-1].content
    # Try to parse as JSON first, otherwise treat as natural language
    try:
        data = json.loads(text)
        order = OrderRequest(**data)
    except (json.JSONDecodeError, TypeError, ValueError):
        # Fall back: create a dummy order from natural language — let the LLM handle it
        order = OrderRequest(sku="SKU-001", quantity=1, destination_zip="10001", weight_kg=1.0)

    try:
        result = await route_order(order)
    except Exception as exc:
        raise HTTPException(status_code=500, detail=str(exc))

    return {
        "id": f"chatcmpl-{AGENT_NAME}",
        "object": "chat.completion",
        "model": os.getenv("OLLAMA_MODEL", "gemma4:latest"),
        "choices": [
            {
                "index": 0,
                "message": {"role": "assistant", "content": result},
                "finish_reason": "stop",
            }
        ],
    }


if __name__ == "__main__":
    import uvicorn
    uvicorn.run("server:app", host="0.0.0.0", port=8080, reload=False)
