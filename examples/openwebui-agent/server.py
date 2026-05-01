"""
Open WebUI-compatible FastAPI server for the AP Assistant agent.

Implements the OpenAI Chat Completions protocol so that Open WebUI (or any
OpenAI-compatible frontend) can connect directly — no plugins or middleware needed.

Required endpoints (per Open WebUI docs):
  GET  /v1/models              — model discovery (Open WebUI calls this on connect)
  POST /v1/chat/completions    — chat, supports stream=true (SSE) and stream=false

EdgeCore health contract:
  GET  /health                 — liveness probe
  GET  /health/live            — liveness probe (alias)
  GET  /health/ready           — readiness probe (checks Ollama reachability)

Usage:
  python server.py                          # starts on :8080
  OPENWEBUI_API_KEY=secret python server.py # enable Bearer token auth

Connect Open WebUI:
  Admin Settings → Connections → OpenAI → Add Connection
  URL:     http://<host>:8080/v1
  API Key: (leave blank, or set OPENWEBUI_API_KEY and use it here)
"""

from __future__ import annotations

import json
import os
import time
import uuid
from contextlib import asynccontextmanager
from typing import AsyncIterator, Optional

import httpx
from fastapi import FastAPI, Header, HTTPException, Request
from fastapi.middleware.cors import CORSMiddleware
from fastapi.responses import JSONResponse, StreamingResponse
from pydantic import BaseModel

from agent import OLLAMA_MODEL, OLLAMA_BASE_URL, chat, stream_chat

# ---------------------------------------------------------------------------
# Config
# ---------------------------------------------------------------------------
AGENT_NAME = os.getenv("AGENT_DEPLOYMENT_NAME", "ap-assistant")
MODEL_ID = os.getenv("MODEL_ID", "ap-assistant")          # shown in Open WebUI's model picker
NAMESPACE = os.getenv("POD_NAMESPACE", "default")
POD_NAME = os.getenv("POD_NAME", "")

# Optional API key guard — set OPENWEBUI_API_KEY to require a Bearer token
_API_KEY: str | None = os.getenv("OPENWEBUI_API_KEY")

STARTUP_TIME = time.time()

# ---------------------------------------------------------------------------
# Request / response Pydantic models
# ---------------------------------------------------------------------------

class ChatMessage(BaseModel):
    role: str
    content: str


class ChatCompletionRequest(BaseModel):
    model: Optional[str] = None
    messages: list[ChatMessage]
    stream: bool = False
    temperature: Optional[float] = None     # accepted but passed to Ollama indirectly
    max_tokens: Optional[int] = None        # accepted, ignored (Ollama controls)


# ---------------------------------------------------------------------------
# Auth guard
# ---------------------------------------------------------------------------

def _check_api_key(authorization: str | None) -> None:
    """If OPENWEBUI_API_KEY is set, require a matching Bearer token."""
    if _API_KEY is None:
        return
    if not authorization or not authorization.startswith("Bearer "):
        raise HTTPException(status_code=401, detail="Missing Bearer token")
    token = authorization.removeprefix("Bearer ").strip()
    if token != _API_KEY:
        raise HTTPException(status_code=401, detail="Invalid API key")


# ---------------------------------------------------------------------------
# SSE helpers
# ---------------------------------------------------------------------------

def _chunk_payload(chunk_id: str, delta_content: str, finish_reason=None) -> str:
    """Build an OpenAI SSE chunk string."""
    data = {
        "id": chunk_id,
        "object": "chat.completion.chunk",
        "created": int(time.time()),
        "model": MODEL_ID,
        "choices": [
            {
                "index": 0,
                "delta": {"content": delta_content},
                "finish_reason": finish_reason,
            }
        ],
    }
    return f"data: {json.dumps(data)}\n\n"


async def _sse_stream(messages: list[dict]) -> AsyncIterator[str]:
    """
    Yield SSE-formatted chunks from the agent's streaming output.

    Open WebUI (and any OpenAI-compatible client) expects:
      data: {"id":"chatcmpl-xxx","object":"chat.completion.chunk",...}
      ...
      data: [DONE]
    """
    chunk_id = f"chatcmpl-{uuid.uuid4().hex[:12]}"

    # Opening chunk: role delta (required by OpenAI spec)
    role_chunk = {
        "id": chunk_id,
        "object": "chat.completion.chunk",
        "created": int(time.time()),
        "model": MODEL_ID,
        "choices": [
            {"index": 0, "delta": {"role": "assistant"}, "finish_reason": None}
        ],
    }
    yield f"data: {json.dumps(role_chunk)}\n\n"

    # Content deltas
    async for delta in stream_chat(messages):
        yield _chunk_payload(chunk_id, delta, finish_reason=None)

    # Final chunk: finish_reason=stop, empty delta
    yield _chunk_payload(chunk_id, "", finish_reason="stop")

    # SSE stream terminator
    yield "data: [DONE]\n\n"


# ---------------------------------------------------------------------------
# Lifespan
# ---------------------------------------------------------------------------

@asynccontextmanager
async def lifespan(app: FastAPI):
    print(
        f"[{AGENT_NAME}] started — model={MODEL_ID} ollama={OLLAMA_BASE_URL} "
        f"namespace={NAMESPACE} pod={POD_NAME} api_key={'set' if _API_KEY else 'none'}"
    )
    yield
    print(f"[{AGENT_NAME}] shutting down")


app = FastAPI(
    title="AP Assistant — Open WebUI Compatible Agent",
    description=(
        "PydanticAI accounts-payable assistant. "
        "Exposes the OpenAI Chat Completions API so Open WebUI can connect directly."
    ),
    version="1.0.0",
    lifespan=lifespan,
)

# Allow cross-origin requests from browser-based test pages and Open WebUI
app.add_middleware(
    CORSMiddleware,
    allow_origins=["*"],
    allow_methods=["GET", "POST", "OPTIONS"],
    allow_headers=["*"],
)


# ---------------------------------------------------------------------------
# EdgeCore health endpoints
# ---------------------------------------------------------------------------

@app.get("/health")
@app.get("/health/live")
async def health_live():
    return {
        "status": "ok",
        "agent": AGENT_NAME,
        "model": MODEL_ID,
        "uptime_seconds": round(time.time() - STARTUP_TIME, 1),
    }


@app.get("/health/ready")
async def health_ready():
    """Readiness check: verify Ollama is reachable."""
    try:
        async with httpx.AsyncClient(timeout=3.0) as client:
            # Check Ollama's tag list endpoint to confirm it's up
            base = OLLAMA_BASE_URL.rstrip("/v1").rstrip("/")
            r = await client.get(f"{base}/api/tags")
            r.raise_for_status()
        return {"status": "ready", "ollama": "reachable"}
    except Exception as exc:
        raise HTTPException(status_code=503, detail=f"Ollama unreachable: {exc}")


# ---------------------------------------------------------------------------
# OpenAI-compatible: GET /v1/models
# Open WebUI calls this endpoint immediately after you save a connection.
# It uses the returned model IDs to populate the model picker.
# ---------------------------------------------------------------------------

@app.get("/v1/models")
async def list_models(authorization: Optional[str] = Header(default=None)):
    _check_api_key(authorization)
    return {
        "object": "list",
        "data": [
            {
                "id": MODEL_ID,
                "object": "model",
                "created": 1_700_000_000,
                "owned_by": "edgecore",
                "description": (
                    "AP Assistant — conversational accounts-payable agent. "
                    f"Backed by {OLLAMA_MODEL} running locally via Ollama."
                ),
            }
        ],
    }


# ---------------------------------------------------------------------------
# OpenAI-compatible: POST /v1/chat/completions
# Supports both stream=true (SSE) and stream=false (batch JSON).
# Open WebUI always sends stream=true for the chat interface.
# ---------------------------------------------------------------------------

@app.post("/v1/chat/completions")
async def chat_completions(
    req: ChatCompletionRequest,
    authorization: Optional[str] = Header(default=None),
):
    _check_api_key(authorization)

    if not req.messages:
        raise HTTPException(status_code=400, detail="messages array is empty")

    messages = [{"role": m.role, "content": m.content} for m in req.messages]

    # ----- Streaming (SSE) path — used by Open WebUI chat interface -----
    if req.stream:
        return StreamingResponse(
            _sse_stream(messages),
            media_type="text/event-stream",
            headers={
                "Cache-Control": "no-cache",
                "X-Accel-Buffering": "no",     # disables nginx buffering for SSE
            },
        )

    # ----- Non-streaming path (used by API clients, curl, tests) -----
    response_text = await chat(messages)
    completion_id = f"chatcmpl-{uuid.uuid4().hex[:12]}"
    return {
        "id": completion_id,
        "object": "chat.completion",
        "created": int(time.time()),
        "model": MODEL_ID,
        "choices": [
            {
                "index": 0,
                "message": {"role": "assistant", "content": response_text},
                "finish_reason": "stop",
            }
        ],
        "usage": {
            "prompt_tokens": sum(len(m["content"].split()) for m in messages),
            "completion_tokens": len(response_text.split()),
            "total_tokens": sum(len(m["content"].split()) for m in messages)
                            + len(response_text.split()),
        },
    }


# ---------------------------------------------------------------------------
# Entry point
# ---------------------------------------------------------------------------

if __name__ == "__main__":
    import uvicorn
    _port = int(os.environ.get("PORT", 8080))
    uvicorn.run("server:app", host="0.0.0.0", port=_port, reload=False)
