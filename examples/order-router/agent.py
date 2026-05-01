"""
Order Routing Multi-Agent — Google ADK + Ollama (gemma4:latest)

Business value: Routes customer orders to the optimal fulfillment center
based on inventory availability, shipping cost, and SLA requirements —
replacing a 15-minute manual dispatch decision with a sub-second recommendation.

Architecture:
  orchestrator_agent
    ├── inventory_agent  (checks stock at each warehouse)
    └── shipping_agent   (calculates cost and ETA per route)

Model:   ollama_chat/gemma4:latest (via LiteLLM + Ollama)
Backend: Google ADK 1.18 + LiteLLM

Environment variables:
  OLLAMA_API_BASE   default: http://localhost:11434
  OLLAMA_MODEL      default: gemma4:latest
"""

from __future__ import annotations

import json
import os
from dataclasses import dataclass
from typing import Optional

from google.adk.agents import Agent
from google.adk.models.lite_llm import LiteLlm

# ---------------------------------------------------------------------------
# Configuration
# ---------------------------------------------------------------------------

OLLAMA_API_BASE = os.getenv("OLLAMA_API_BASE", "http://localhost:11434")
OLLAMA_MODEL = os.getenv("OLLAMA_MODEL", "gemma4:latest")

# Use openai provider prefix — routes to /v1/chat/completions (more reliable with tools).
# Requires OPENAI_API_BASE and OPENAI_API_KEY env vars (set below if not already set).
if not os.environ.get("OPENAI_API_BASE"):
    os.environ["OPENAI_API_BASE"] = f"{OLLAMA_API_BASE}/v1"
if not os.environ.get("OPENAI_API_KEY"):
    os.environ["OPENAI_API_KEY"] = "ollama"

_LLM = LiteLlm(model=f"openai/{OLLAMA_MODEL}")


# ---------------------------------------------------------------------------
# Simulated warehouse data (in production this would call a real inventory API)
# ---------------------------------------------------------------------------

WAREHOUSES = {
    "WH-WEST": {
        "location": "Los Angeles, CA",
        "region": "west",
        "base_shipping_cost_per_kg": 2.50,
        "sla_days": {"standard": 5, "express": 2},
    },
    "WH-EAST": {
        "location": "New York, NY",
        "region": "east",
        "base_shipping_cost_per_kg": 2.80,
        "sla_days": {"standard": 4, "express": 2},
    },
    "WH-CENTRAL": {
        "location": "Chicago, IL",
        "region": "central",
        "base_shipping_cost_per_kg": 2.30,
        "sla_days": {"standard": 3, "express": 1},
    },
}

# Simulated inventory database
INVENTORY_DB: dict[str, dict[str, int]] = {
    "WH-WEST":    {"SKU-001": 150, "SKU-002": 0,   "SKU-003": 45},
    "WH-EAST":    {"SKU-001": 80,  "SKU-002": 200, "SKU-003": 12},
    "WH-CENTRAL": {"SKU-001": 200, "SKU-002": 50,  "SKU-003": 300},
}


# ---------------------------------------------------------------------------
# Inventory agent tools
# ---------------------------------------------------------------------------

def check_inventory(warehouse_id: str, sku: str, quantity: int) -> str:
    """
    Check if a warehouse has sufficient inventory for a given SKU.

    Args:
        warehouse_id: Warehouse identifier (e.g., WH-WEST, WH-EAST, WH-CENTRAL)
        sku: Product SKU identifier
        quantity: Required quantity

    Returns:
        JSON string with availability status and current stock level.
    """
    wh_stock = INVENTORY_DB.get(warehouse_id, {})
    available = wh_stock.get(sku, 0)
    return json.dumps({
        "warehouse_id": warehouse_id,
        "sku": sku,
        "requested": quantity,
        "available": available,
        "in_stock": available >= quantity,
    })


def list_warehouses() -> str:
    """
    Return all available warehouses with their regions and locations.

    Returns:
        JSON string with warehouse metadata.
    """
    return json.dumps(list(WAREHOUSES.keys()))


inventory_agent = Agent(
    name="inventory_agent",
    model=_LLM,
    description="Checks warehouse stock levels and reports SKU availability per warehouse.",
    instruction=(
        "You are a warehouse inventory specialist. "
        "When asked about availability, use check_inventory to verify stock at each warehouse. "
        "Use list_warehouses to get warehouse IDs. "
        "Always check ALL warehouses and report which ones have sufficient stock. "
        "Be factual — report exact numbers from the tools, do not estimate."
    ),
    tools=[check_inventory, list_warehouses],
)


# ---------------------------------------------------------------------------
# Shipping agent tools
# ---------------------------------------------------------------------------

def calculate_shipping_cost(
    warehouse_id: str,
    destination_zip: str,
    weight_kg: float,
    service_level: str = "standard",
) -> str:
    """
    Calculate shipping cost and estimated delivery time from a warehouse to a destination.

    Args:
        warehouse_id: Source warehouse identifier
        destination_zip: Destination ZIP code (used to estimate region surcharge)
        weight_kg: Total shipment weight in kilograms
        service_level: "standard" or "express"

    Returns:
        JSON string with cost estimate and SLA.
    """
    wh = WAREHOUSES.get(warehouse_id)
    if not wh:
        return json.dumps({"error": f"Unknown warehouse: {warehouse_id}"})

    base_cost = wh["base_shipping_cost_per_kg"] * weight_kg

    # Simple ZIP-based regional surcharge
    try:
        zip_prefix = int(destination_zip[:3])
    except (ValueError, IndexError):
        zip_prefix = 500

    if zip_prefix < 300:         # East coast
        surcharge = 1.20 if wh["region"] == "west" else 1.05
    elif zip_prefix > 700:       # West coast
        surcharge = 1.20 if wh["region"] == "east" else 1.05
    else:                        # Central
        surcharge = 1.00

    total_cost = round(base_cost * surcharge * (1.8 if service_level == "express" else 1.0), 2)
    sla_days = wh["sla_days"].get(service_level, 5)

    return json.dumps({
        "warehouse_id": warehouse_id,
        "destination_zip": destination_zip,
        "weight_kg": weight_kg,
        "service_level": service_level,
        "shipping_cost_usd": total_cost,
        "estimated_days": sla_days,
    })


shipping_agent = Agent(
    name="shipping_agent",
    model=_LLM,
    description="Calculates shipping costs and delivery ETAs from warehouses to customer destinations.",
    instruction=(
        "You are a logistics cost analyst. "
        "When asked to compare shipping options, call calculate_shipping_cost for each warehouse. "
        "Return a clear comparison table with cost and delivery days. "
        "Always use the exact numbers from the tool — do not estimate."
    ),
    tools=[calculate_shipping_cost],
)


# ---------------------------------------------------------------------------
# Orchestrator agent (calls the sub-agents via ADK's agent-as-tool pattern)
# ---------------------------------------------------------------------------

orchestrator_agent = Agent(
    name="orchestrator_agent",
    model=_LLM,
    description=(
        "Routes customer orders to the optimal fulfillment warehouse by "
        "checking inventory availability and comparing shipping costs."
    ),
    instruction=(
        "You are an order fulfillment orchestrator. Your goal is to find the BEST warehouse "
        "to fulfill a customer order — balancing stock availability, shipping cost, and SLA.\n\n"
        "Step 1: Ask inventory_agent which warehouses have the required SKU in sufficient quantity.\n"
        "Step 2: For each warehouse that has stock, ask shipping_agent to calculate the cost.\n"
        "Step 3: Pick the warehouse with the lowest total cost that meets the SLA requirement.\n"
        "Step 4: Return a final routing decision as a JSON object with these fields:\n"
        "  - recommended_warehouse: the chosen warehouse ID\n"
        "  - reason: one sentence explaining the choice\n"
        "  - shipping_cost_usd: the shipping cost\n"
        "  - estimated_days: delivery days\n"
        "  - alternatives: list of other feasible warehouses considered"
    ),
    sub_agents=[inventory_agent, shipping_agent],
)


# ---------------------------------------------------------------------------
# Public API
# ---------------------------------------------------------------------------

@dataclass
class OrderRequest:
    sku: str
    quantity: int
    destination_zip: str
    weight_kg: float
    service_level: str = "standard"   # "standard" or "express"
    max_cost_usd: Optional[float] = None


async def route_order(order: OrderRequest) -> str:
    """
    Route an order to the optimal warehouse.

    Args:
        order: OrderRequest with SKU, quantity, destination, weight, and SLA.

    Returns:
        Routing decision as a string (may include structured JSON or natural language).
    """
    from google.adk.runners import Runner
    from google.adk.sessions import InMemorySessionService
    from google.genai import types as genai_types

    session_service = InMemorySessionService()
    runner = Runner(
        agent=orchestrator_agent,
        app_name="order-router",
        session_service=session_service,
    )

    session = await session_service.create_session(
        app_name="order-router",
        user_id="system",
    )

    prompt = (
        f"Route this order:\n"
        f"  SKU: {order.sku}\n"
        f"  Quantity: {order.quantity} units\n"
        f"  Destination ZIP: {order.destination_zip}\n"
        f"  Weight: {order.weight_kg} kg\n"
        f"  Service level: {order.service_level}\n"
    )
    if order.max_cost_usd:
        prompt += f"  Max shipping budget: ${order.max_cost_usd:.2f}\n"

    message = genai_types.Content(
        role="user",
        parts=[genai_types.Part(text=prompt)],
    )

    # Collect text from all events; prefer the orchestrator's last non-empty response.
    all_text_by_author: dict[str, str] = {}
    async for event in runner.run_async(
        user_id="system",
        session_id=session.id,
        new_message=message,
    ):
        if event.content:
            for part in event.content.parts:
                if hasattr(part, "text") and part.text:
                    all_text_by_author[event.author] = (
                        all_text_by_author.get(event.author, "") + part.text
                    )

    # Return orchestrator's response first; fall back to any agent's response
    return (
        all_text_by_author.get("orchestrator_agent")
        or all_text_by_author.get("inventory_agent")
        or all_text_by_author.get("shipping_agent")
        or next(iter(all_text_by_author.values()), "No routing decision produced.")
    )
