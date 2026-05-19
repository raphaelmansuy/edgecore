"""
Cosmic Quest — FastAPI server wrapping the space mission planner multi-agent.

Endpoints:
  GET  /health          — liveness probe
  GET  /health/live     — liveness probe (alias)
  GET  /health/ready    — readiness probe
  GET  /destinations    — list all available mission destinations
  GET  /destinations/{id} — full details for one destination
  POST /mission         — plan a complete space mission (multi-agent)
  POST /chat            — OpenAI-compatible conversational interface
"""

from __future__ import annotations

import json
import os
import time
from contextlib import asynccontextmanager
from typing import Optional

from fastapi import FastAPI, HTTPException
from pydantic import BaseModel

from agent import (
    DESTINATIONS,
    MissionRequest,
    get_destination_overview,
    plan_mission,
)

AGENT_NAME = os.getenv("AGENT_DEPLOYMENT_NAME", "cosmic-quest")
NAMESPACE   = os.getenv("POD_NAMESPACE", "default")
POD_NAME    = os.getenv("POD_NAME", "")
OTEL_ENABLED = bool(os.getenv("OTEL_EXPORTER_OTLP_ENDPOINT"))
STARTUP_TIME = time.time()

PORT = int(os.getenv("PORT", "8080"))


# ---------------------------------------------------------------------------
# Request / response models
# ---------------------------------------------------------------------------

class MissionPlanRequest(BaseModel):
    destination: str
    crew_size: int
    mission_name: str = "Cosmic Quest-1"
    spacecraft_dry_mass_kg: float = 45_000.0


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
    print(
        f"[{AGENT_NAME}] Mission Control online — "
        f"namespace={NAMESPACE} pod={POD_NAME} "
        f"destinations={list(DESTINATIONS.keys())}"
    )
    yield
    print(f"[{AGENT_NAME}] Mission Control shutting down. Godspeed.")


# ---------------------------------------------------------------------------
# App
# ---------------------------------------------------------------------------

app = FastAPI(
    title="Cosmic Quest — Space Mission Planner",
    description=(
        "A fun multi-agent space mission planner powered by Google ADK + Ollama (gemma4). "
        "Plan missions to the Moon, Mars, Europa, Titan, and Enceladus!"
    ),
    version="1.0.0",
    lifespan=lifespan,
)


# ---------------------------------------------------------------------------
# Health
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
        "destinations_loaded": len(DESTINATIONS),
    }


@app.get("/health/ready")
async def health_ready():
    return {"status": "ready"}


# ---------------------------------------------------------------------------
# Destinations catalogue (no LLM required)
# ---------------------------------------------------------------------------

@app.get("/destinations")
async def list_destinations_endpoint():
    """Return a summary of all available mission destinations."""
    summaries = []
    for dest_id, dest in DESTINATIONS.items():
        summaries.append({
            "id": dest_id,
            "name": dest["name"],
            "distance_avg_km": dest["distance_avg_km"],
            "travel_days_typical": dest["travel_days"]["typical"],
            "gravity_g": dest["gravity_g"],
        })
    return {"destinations": summaries, "count": len(summaries)}


@app.get("/destinations/{destination_id}")
async def get_destination_endpoint(destination_id: str):
    """Return full details for one destination (no LLM needed)."""
    result = json.loads(get_destination_overview(destination_id))
    if "error" in result:
        raise HTTPException(status_code=404, detail=result["error"])
    return result


# ---------------------------------------------------------------------------
# Mission planner (calls LLM via multi-agent pipeline)
# ---------------------------------------------------------------------------

@app.post("/mission")
async def plan_mission_endpoint(req: MissionPlanRequest):
    """
    Plan a complete space mission using the Cosmic Quest multi-agent system.

    The orchestrator delegates to:
    - nav_officer_agent: travel time + fuel requirements
    - science_officer_agent: experiments + supply manifest

    Returns a full mission brief as formatted text.

    Example request:
    ```json
    {
      "destination": "mars",
      "crew_size": 4,
      "mission_name": "Project Ares",
      "spacecraft_dry_mass_kg": 50000
    }
    ```
    """
    destination_id = req.destination.lower()
    if destination_id not in DESTINATIONS:
        available = list(DESTINATIONS.keys())
        raise HTTPException(
            status_code=400,
            detail=f"Unknown destination '{req.destination}'. Available: {available}",
        )

    if not (1 <= req.crew_size <= 12):
        raise HTTPException(status_code=400, detail="crew_size must be between 1 and 12.")

    if req.spacecraft_dry_mass_kg <= 0:
        raise HTTPException(status_code=400, detail="spacecraft_dry_mass_kg must be positive.")

    mission = MissionRequest(
        destination=destination_id,
        crew_size=req.crew_size,
        mission_name=req.mission_name,
        spacecraft_dry_mass_kg=req.spacecraft_dry_mass_kg,
    )

    brief = await plan_mission(mission)

    return {
        "mission_name": req.mission_name,
        "destination": DESTINATIONS[destination_id]["name"],
        "crew_size": req.crew_size,
        "brief": brief,
    }


# ---------------------------------------------------------------------------
# OpenAI-compatible chat interface
# ---------------------------------------------------------------------------

@app.post("/chat")
async def chat_endpoint(req: ChatRequest):
    """
    OpenAI-compatible chat endpoint. Extracts the last user message and sends it
    to the mission_control_agent for a conversational response.
    """
    user_messages = [m for m in req.messages if m.role == "user"]
    if not user_messages:
        raise HTTPException(status_code=400, detail="No user message provided.")

    last_user_message = user_messages[-1].content

    # Wrap as a minimal mission planning prompt if it looks like one,
    # otherwise just forward as-is via plan_mission as a free-form query.
    # For simplicity we build a synthetic MissionRequest from keywords if possible.
    # A production system would use a proper NL->structured extraction step.
    mission = MissionRequest(
        destination="mars",          # default destination
        crew_size=3,
        mission_name="Chat Mission",
        spacecraft_dry_mass_kg=45_000,
    )

    # Try to detect destination from the message
    for dest_id in DESTINATIONS:
        if dest_id in last_user_message.lower():
            mission.destination = dest_id
            break

    brief = await plan_mission(mission)

    return {
        "id": "cosmic-quest-chat",
        "object": "chat.completion",
        "choices": [
            {
                "index": 0,
                "message": {"role": "assistant", "content": brief},
                "finish_reason": "stop",
            }
        ],
        "model": req.model or "cosmic-quest/gemma4",
    }


# ---------------------------------------------------------------------------
# Entry point
# ---------------------------------------------------------------------------

if __name__ == "__main__":
    import uvicorn

    uvicorn.run("server:app", host="0.0.0.0", port=PORT, reload=False)
