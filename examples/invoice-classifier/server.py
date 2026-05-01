"""
EdgeCore-compatible FastAPI server wrapping the invoice-classifier agent.

Endpoints:
  GET  /health         — liveness probe (always 200)
  GET  /health/ready   — readiness probe (checks Ollama reachability)
  POST /chat           — OpenAI-compatible chat/completions (plain text → InvoiceResult JSON)
  POST /classify       — direct structured endpoint

EdgeCore injects environment variables:
  AGENT_DEPLOYMENT_NAME, POD_NAMESPACE, POD_NAME, OTEL_EXPORTER_OTLP_ENDPOINT
"""

from __future__ import annotations

import json
import os
import time
from contextlib import asynccontextmanager
from typing import Optional

import httpx
from fastapi import FastAPI, HTTPException
from fastapi.responses import JSONResponse
from pydantic import BaseModel

from agent import InvoiceContext, classify_invoice

# ---------------------------------------------------------------------------
# Config from EdgeCore-injected environment
# ---------------------------------------------------------------------------
AGENT_NAME = os.getenv("AGENT_DEPLOYMENT_NAME", "invoice-classifier")
NAMESPACE = os.getenv("POD_NAMESPACE", "default")
POD_NAME = os.getenv("POD_NAME", "")
OLLAMA_BASE_URL = os.getenv("OLLAMA_BASE_URL", "http://localhost:11434")
OTEL_ENABLED = bool(os.getenv("OTEL_EXPORTER_OTLP_ENDPOINT"))

# Default approved vendors (override via KNOWN_VENDORS env var, comma-separated)
_KNOWN_VENDORS = [v.strip() for v in os.getenv(
    "KNOWN_VENDORS",
    "AWS,Google Cloud,Microsoft Azure,GitHub,Stripe,Twilio,Datadog,PagerDuty,Atlassian"
).split(",") if v.strip()]

STARTUP_TIME = time.time()


# ---------------------------------------------------------------------------
# Request / response models
# ---------------------------------------------------------------------------

class ClassifyRequest(BaseModel):
    invoice_text: str
    known_vendors: Optional[list[str]] = None
    monthly_budget_usd: float = 50_000.0


class ChatMessage(BaseModel):
    role: str
    content: str


class ChatRequest(BaseModel):
    model: Optional[str] = None
    messages: list[ChatMessage]


# ---------------------------------------------------------------------------
# Lifespan
# ---------------------------------------------------------------------------

@asynccontextmanager
async def lifespan(app: FastAPI):
    print(f"[{AGENT_NAME}] starting — namespace={NAMESPACE} pod={POD_NAME} otel={OTEL_ENABLED}")
    yield
    print(f"[{AGENT_NAME}] shutting down")


app = FastAPI(
    title="Invoice Classifier Agent",
    description="PydanticAI invoice classification agent — EdgeCore example",
    version="1.0.0",
    lifespan=lifespan,
)


# ---------------------------------------------------------------------------
# Health endpoints (required by EdgeCore operator)
# ---------------------------------------------------------------------------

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
    """
    Readiness: verify we can reach Ollama.
    Returns 503 if Ollama is unreachable so Kubernetes stops routing traffic.
    """
    try:
        async with httpx.AsyncClient(timeout=3.0) as client:
            r = await client.get(f"{OLLAMA_BASE_URL}/api/tags")
            r.raise_for_status()
        return {"status": "ready", "ollama": "reachable"}
    except Exception as exc:
        raise HTTPException(status_code=503, detail=f"Ollama unreachable: {exc}")


# ---------------------------------------------------------------------------
# Direct structured endpoint
# ---------------------------------------------------------------------------

@app.post("/classify")
async def classify(req: ClassifyRequest):
    """
    Classify a vendor invoice and return structured audit data.

    Example request:
    ```json
    {
      "invoice_text": "Invoice #INV-2024-001\\nVendor: AWS\\nEC2 Compute: $1,234.56\\nS3 Storage: $89.12\\nTotal: $1,323.68"
    }
    ```
    """
    vendors = req.known_vendors if req.known_vendors is not None else _KNOWN_VENDORS
    ctx = InvoiceContext(known_vendors=vendors, monthly_budget_usd=req.monthly_budget_usd)
    try:
        result = await classify_invoice(req.invoice_text, ctx)
        return result.model_dump()
    except Exception as exc:
        raise HTTPException(status_code=500, detail=str(exc))


# ---------------------------------------------------------------------------
# OpenAI-compatible /chat endpoint (for EdgeCore gateway routing)
# ---------------------------------------------------------------------------

@app.post("/chat")
async def chat(req: ChatRequest):
    """
    OpenAI-compatible chat interface. Pass invoice text as the last user message.
    Returns a chat completion response where `content` is the JSON InvoiceResult.
    """
    user_messages = [m for m in req.messages if m.role == "user"]
    if not user_messages:
        raise HTTPException(status_code=400, detail="No user message found")

    invoice_text = user_messages[-1].content
    ctx = InvoiceContext(known_vendors=_KNOWN_VENDORS)

    try:
        result = await classify_invoice(invoice_text, ctx)
        content = result.model_dump_json(indent=2)
    except Exception as exc:
        raise HTTPException(status_code=500, detail=str(exc))

    return {
        "id": f"chatcmpl-{AGENT_NAME}",
        "object": "chat.completion",
        "model": os.getenv("OLLAMA_MODEL", "gemma4:latest"),
        "choices": [
            {
                "index": 0,
                "message": {"role": "assistant", "content": content},
                "finish_reason": "stop",
            }
        ],
    }


# ---------------------------------------------------------------------------
# Entry point
# ---------------------------------------------------------------------------

if __name__ == "__main__":
    import uvicorn
    uvicorn.run("server:app", host="0.0.0.0", port=8080, reload=False)
