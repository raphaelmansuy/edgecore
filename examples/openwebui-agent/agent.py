"""
AP Assistant — a conversational accounts-payable agent backed by gemma4 (Ollama).

Designed to be surfaced through Open WebUI (or any OpenAI-compatible chat frontend).
The agent answers questions, classifies invoices, checks policy compliance, and
explains vendor charges — all in natural language.

Model: gemma4:latest via Ollama (local, no cloud API keys)
Framework: PydanticAI 1.89
"""

from __future__ import annotations

import os
from pydantic_ai import Agent
from pydantic_ai.models.ollama import OllamaModel
from pydantic_ai.providers.ollama import OllamaProvider

# ---------------------------------------------------------------------------
# Ollama connection — set OLLAMA_BASE_URL to override
# ---------------------------------------------------------------------------
OLLAMA_BASE_URL = os.getenv("OLLAMA_BASE_URL", "http://localhost:11434/v1")
OLLAMA_MODEL = os.getenv("OLLAMA_MODEL", "gemma4:latest")

_model = OllamaModel(
    OLLAMA_MODEL,
    provider=OllamaProvider(base_url=OLLAMA_BASE_URL),
)

# ---------------------------------------------------------------------------
# AP Assistant system prompt
# ---------------------------------------------------------------------------
_SYSTEM_PROMPT = """\
You are a knowledgeable and concise Accounts Payable assistant.

You help finance and operations teams by:
- Classifying vendor invoices (category, line items, anomalies)
- Answering questions about expense policies (e.g., "Is $5,000 AWS cloud OK?")
- Identifying unusual or potentially fraudulent charges
- Explaining what specific vendor charges mean in plain language
- Summarising monthly spend by category

Guidelines:
- Be concise and factual. No filler phrases like "Great question!".
- When given invoice text, always extract: vendor name, total amount, category, and any anomalies.
- Flag round numbers (multiples of $1,000), unknown vendors, or unusually high amounts.
- If you don't have enough information, say so clearly.
- Format structured results as a neat Markdown table or list.
"""

# ---------------------------------------------------------------------------
# Agent (plain text output — conversational, not structured)
# ---------------------------------------------------------------------------
ap_assistant = Agent(
    _model,
    system_prompt=_SYSTEM_PROMPT,
)


# ---------------------------------------------------------------------------
# Public helpers
# ---------------------------------------------------------------------------

async def chat(messages: list[dict]) -> str:
    """
    Run the agent with a conversation history (list of {role, content} dicts).
    Returns the assistant's text response.

    Args:
        messages: OpenAI-format message list, e.g.:
            [{"role": "user", "content": "Classify this invoice: ..."}]
    """
    # Build a flat prompt from the conversation history
    # PydanticAI handles system_prompt internally; we pass user + assistant turns
    prompt_parts: list[str] = []
    for msg in messages:
        role = msg.get("role", "user")
        content = msg.get("content", "")
        if role == "system":
            # extra system context — prepend
            prompt_parts.insert(0, f"[System context]: {content}")
        elif role == "user":
            prompt_parts.append(f"User: {content}")
        elif role == "assistant":
            prompt_parts.append(f"Assistant: {content}")

    prompt = "\n".join(prompt_parts)
    result = await ap_assistant.run(prompt)
    return result.output


async def stream_chat(messages: list[dict]):
    """
    Async generator — yields text delta strings from the agent.
    Used by the SSE streaming endpoint in server.py.

    Args:
        messages: OpenAI-format message list

    Yields:
        str: incremental text chunks from the model
    """
    prompt_parts: list[str] = []
    for msg in messages:
        role = msg.get("role", "user")
        content = msg.get("content", "")
        if role == "system":
            prompt_parts.insert(0, f"[System context]: {content}")
        elif role == "user":
            prompt_parts.append(f"User: {content}")
        elif role == "assistant":
            prompt_parts.append(f"Assistant: {content}")

    prompt = "\n".join(prompt_parts)

    async with ap_assistant.run_stream(prompt) as result:
        async for delta in result.stream_text(delta=True):
            yield delta
