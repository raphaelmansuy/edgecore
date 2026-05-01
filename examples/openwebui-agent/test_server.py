"""
Tests for the Open WebUI-compatible AP Assistant agent.

Unit tests (no Ollama required):
  - /v1/models returns correct schema
  - /v1/chat/completions (stream=false) returns valid OpenAI response
  - /v1/chat/completions (stream=true) returns valid SSE chunks
  - Auth guard rejects requests with wrong key
  - Health endpoints return 200

Integration tests (require Ollama + gemma4:latest):
  - Real conversation: ask about an invoice, verify coherent response
  - Real SSE stream: verify chunks arrive and reassemble correctly
"""

from __future__ import annotations

import json
import os
import pytest
import pytest_asyncio
from unittest.mock import AsyncMock, patch

from httpx import AsyncClient, ASGITransport

# Set env before importing server
os.environ.setdefault("OLLAMA_BASE_URL", "http://localhost:11434/v1")
os.environ.setdefault("MODEL_ID", "ap-assistant")

from server import app


# ---------------------------------------------------------------------------
# Helpers
# ---------------------------------------------------------------------------

async def _collect_sse(response) -> list[dict]:
    """Parse SSE response body into a list of data payloads."""
    chunks = []
    raw = response.content.decode()
    for line in raw.splitlines():
        line = line.strip()
        if line.startswith("data:") and line != "data: [DONE]":
            payload = line[len("data:"):].strip()
            chunks.append(json.loads(payload))
    return chunks


# ---------------------------------------------------------------------------
# Unit tests — no real LLM calls
# ---------------------------------------------------------------------------

@pytest.mark.asyncio
async def test_list_models():
    """GET /v1/models returns a valid model list."""
    async with AsyncClient(transport=ASGITransport(app=app), base_url="http://test") as client:
        r = await client.get("/v1/models")
    assert r.status_code == 200
    body = r.json()
    assert body["object"] == "list"
    assert len(body["data"]) == 1
    model = body["data"][0]
    assert model["id"] == "ap-assistant"
    assert model["object"] == "model"
    assert "owned_by" in model


@pytest.mark.asyncio
async def test_health_live():
    """GET /health returns 200 with status ok."""
    async with AsyncClient(transport=ASGITransport(app=app), base_url="http://test") as client:
        r = await client.get("/health")
    assert r.status_code == 200
    body = r.json()
    assert body["status"] == "ok"
    assert "uptime_seconds" in body


@pytest.mark.asyncio
async def test_health_live_alias():
    """GET /health/live is an alias for /health."""
    async with AsyncClient(transport=ASGITransport(app=app), base_url="http://test") as client:
        r = await client.get("/health/live")
    assert r.status_code == 200


@pytest.mark.asyncio
async def test_chat_completions_non_streaming():
    """POST /v1/chat/completions with stream=false returns a valid batch response."""
    mock_response = "AWS is categorised as a **software** vendor (cloud services)."

    with patch("server.chat", new_callable=AsyncMock, return_value=mock_response):
        async with AsyncClient(transport=ASGITransport(app=app), base_url="http://test") as client:
            r = await client.post(
                "/v1/chat/completions",
                json={
                    "model": "ap-assistant",
                    "messages": [{"role": "user", "content": "What category is AWS?"}],
                    "stream": False,
                },
            )
    assert r.status_code == 200
    body = r.json()
    assert body["object"] == "chat.completion"
    assert body["model"] == "ap-assistant"
    choices = body["choices"]
    assert len(choices) == 1
    assert choices[0]["message"]["role"] == "assistant"
    assert choices[0]["message"]["content"] == mock_response
    assert choices[0]["finish_reason"] == "stop"
    assert "usage" in body


@pytest.mark.asyncio
async def test_chat_completions_streaming():
    """POST /v1/chat/completions with stream=true returns valid SSE chunks."""

    async def _fake_stream(messages):
        for token in ["AWS ", "is ", "a ", "cloud ", "vendor."]:
            yield token

    with patch("server.stream_chat", side_effect=_fake_stream):
        async with AsyncClient(transport=ASGITransport(app=app), base_url="http://test") as client:
            r = await client.post(
                "/v1/chat/completions",
                json={
                    "model": "ap-assistant",
                    "messages": [{"role": "user", "content": "What is AWS?"}],
                    "stream": True,
                },
            )
    assert r.status_code == 200
    assert "text/event-stream" in r.headers["content-type"]

    chunks = await _collect_sse(r)
    # First chunk: role delta
    assert chunks[0]["choices"][0]["delta"].get("role") == "assistant"
    # Content chunks
    content_chunks = [
        c["choices"][0]["delta"].get("content", "")
        for c in chunks
        if c["choices"][0]["delta"].get("content")
    ]
    full_text = "".join(content_chunks)
    assert "AWS" in full_text

    # Last real chunk: finish_reason=stop
    last = chunks[-1]
    assert last["choices"][0]["finish_reason"] == "stop"


@pytest.mark.asyncio
async def test_chat_completions_empty_messages():
    """POST with empty messages returns 400."""
    async with AsyncClient(transport=ASGITransport(app=app), base_url="http://test") as client:
        r = await client.post(
            "/v1/chat/completions",
            json={"messages": [], "stream": False},
        )
    assert r.status_code == 400


@pytest.mark.asyncio
async def test_api_key_guard_blocks_wrong_key(monkeypatch):
    """When OPENWEBUI_API_KEY is set, wrong key returns 401."""
    import server as srv
    original = srv._API_KEY
    srv._API_KEY = "secret-token"
    try:
        async with AsyncClient(transport=ASGITransport(app=app), base_url="http://test") as client:
            r = await client.get("/v1/models", headers={"Authorization": "Bearer wrong"})
        assert r.status_code == 401
    finally:
        srv._API_KEY = original


@pytest.mark.asyncio
async def test_api_key_guard_allows_correct_key(monkeypatch):
    """Correct API key passes the guard."""
    import server as srv
    original = srv._API_KEY
    srv._API_KEY = "secret-token"
    try:
        async with AsyncClient(transport=ASGITransport(app=app), base_url="http://test") as client:
            r = await client.get("/v1/models", headers={"Authorization": "Bearer secret-token"})
        assert r.status_code == 200
    finally:
        srv._API_KEY = original


@pytest.mark.asyncio
async def test_api_key_guard_allows_no_key_when_unset():
    """When no key is configured, unauthenticated requests are allowed."""
    import server as srv
    original = srv._API_KEY
    srv._API_KEY = None
    try:
        async with AsyncClient(transport=ASGITransport(app=app), base_url="http://test") as client:
            r = await client.get("/v1/models")
        assert r.status_code == 200
    finally:
        srv._API_KEY = original


# ---------------------------------------------------------------------------
# Integration tests — require running Ollama + gemma4:latest
# ---------------------------------------------------------------------------

@pytest.mark.integration
@pytest.mark.asyncio
async def test_real_conversation_invoice_question():
    """
    Ask the agent a real question about an invoice.
    Verify the response is coherent and mentions relevant terms.
    Requires: OLLAMA_BASE_URL reachable, gemma4:latest pulled.
    """
    async with AsyncClient(transport=ASGITransport(app=app), base_url="http://test") as client:
        r = await client.post(
            "/v1/chat/completions",
            json={
                "model": "ap-assistant",
                "messages": [
                    {
                        "role": "user",
                        "content": (
                            "Here is an invoice:\n\n"
                            "Invoice #INV-2024-042\n"
                            "Vendor: Amazon Web Services\n"
                            "EC2 Compute (t3.medium × 3): $432.00\n"
                            "S3 Storage (500 GB):         $11.50\n"
                            "Total: $443.50\n\n"
                            "What category does this fall under and are there any concerns?"
                        ),
                    }
                ],
                "stream": False,
            },
            timeout=120.0,
        )
    assert r.status_code == 200
    body = r.json()
    content = body["choices"][0]["message"]["content"].lower()
    # Should mention cloud or software category
    assert any(word in content for word in ["cloud", "software", "aws", "amazon"]), (
        f"Expected vendor/category recognition, got: {content[:200]}"
    )


@pytest.mark.integration
@pytest.mark.asyncio
async def test_real_streaming_response():
    """
    Send a question and verify SSE chunks arrive and reassemble into a sensible response.
    Requires: OLLAMA_BASE_URL reachable, gemma4:latest pulled.
    """
    async with AsyncClient(transport=ASGITransport(app=app), base_url="http://test") as client:
        r = await client.post(
            "/v1/chat/completions",
            json={
                "messages": [
                    {"role": "user", "content": "What expense categories do you support?"}
                ],
                "stream": True,
            },
            timeout=120.0,
        )
    assert r.status_code == 200
    assert "text/event-stream" in r.headers["content-type"]

    chunks = await _collect_sse(r)
    assert len(chunks) > 1, "Expected multiple SSE chunks"

    full_text = "".join(
        c["choices"][0]["delta"].get("content", "")
        for c in chunks
    )
    assert len(full_text) > 20, f"Response too short: {full_text!r}"
    # Should mention at least one expense category
    assert any(
        word in full_text.lower()
        for word in ["software", "hardware", "utilities", "travel", "vendor", "expense"]
    ), f"No category keywords in: {full_text[:300]}"
