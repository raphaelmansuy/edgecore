"""
Cosmic Quest — Space Mission Planner Multi-Agent (Google ADK + Ollama)

A fun, multi-agent system that plans fictional space missions using real orbital
mechanics data, Hohmann-transfer travel times, the Tsiolkovsky rocket equation,
and a curated knowledge-base of science opportunities per destination.

Architecture:
  mission_control_agent (orchestrator)
    ├── nav_officer_agent   — trajectory, travel time, fuel mass
    └── science_officer_agent — experiments, destination facts, supply estimates

Model:   openai/gemma4:latest via Ollama + LiteLLM
Backend: Google ADK 1.18+ + LiteLLM

Environment variables:
  OLLAMA_API_BASE   default: http://localhost:11434
  OLLAMA_MODEL      default: gemma4:latest
"""

from __future__ import annotations

import json
import math
import os
from dataclasses import dataclass, field

from google.adk.agents import Agent
from google.adk.models.lite_llm import LiteLlm

# ---------------------------------------------------------------------------
# LiteLLM / Ollama configuration
# ---------------------------------------------------------------------------

OLLAMA_API_BASE = os.getenv("OLLAMA_API_BASE", "http://localhost:11434")
OLLAMA_MODEL = os.getenv("OLLAMA_MODEL", "gemma4:latest")

# Route through OpenAI-compatible endpoint (/v1/chat/completions) for reliable
# tool-calling support with Ollama-hosted models.
if not os.environ.get("OPENAI_API_BASE"):
    os.environ["OPENAI_API_BASE"] = f"{OLLAMA_API_BASE}/v1"
if not os.environ.get("OPENAI_API_KEY"):
    os.environ["OPENAI_API_KEY"] = "ollama"

_LLM = LiteLlm(model=f"openai/{OLLAMA_MODEL}")

# ---------------------------------------------------------------------------
# Destination knowledge base
# ---------------------------------------------------------------------------

DESTINATIONS: dict[str, dict] = {
    "moon": {
        "name": "Moon",
        "distance_avg_km": 384_400,
        "travel_days": {"optimistic": 3, "typical": 4, "pessimistic": 6},
        "delta_v_km_s": 3.9,
        "gravity_g": 0.165,
        "surface_temp_c": {"day": 127, "night": -173},
        "atmosphere": "vacuum",
        "has_water_ice": True,
        "fun_facts": [
            "The Moon drifts 3.8 cm further from Earth every year.",
            "Only 12 humans have ever walked on the Moon — all Americans, all between 1969 and 1972.",
            "A day on the Moon lasts 29.5 Earth days.",
            "The Moon has moonquakes that can last up to 10 minutes.",
        ],
        "science_opportunities": [
            {
                "name": "Seismic monitoring array",
                "priority": "high",
                "data_gb_per_day": 0.5,
                "description": "Deploy seismometers to characterise the lunar interior.",
            },
            {
                "name": "Helium-3 prospecting",
                "priority": "high",
                "data_gb_per_day": 0.2,
                "description": "Map He-3 deposits for future fusion fuel extraction.",
            },
            {
                "name": "Polar ice core extraction",
                "priority": "medium",
                "data_gb_per_day": 1.0,
                "description": "Drill ice cores from permanently-shadowed craters at the south pole.",
            },
            {
                "name": "Low-gravity plant growth",
                "priority": "medium",
                "data_gb_per_day": 0.8,
                "description": "Grow lettuce and radishes in 0.165 g to inform future lunar agriculture.",
            },
            {
                "name": "Long-duration radiation exposure",
                "priority": "low",
                "data_gb_per_day": 0.1,
                "description": "Track cumulative crew dose with and without regolith shielding.",
            },
        ],
    },
    "mars": {
        "name": "Mars",
        "distance_avg_km": 225_000_000,
        "travel_days": {"optimistic": 150, "typical": 210, "pessimistic": 300},
        "delta_v_km_s": 5.6,
        "gravity_g": 0.376,
        "surface_temp_c": {"day": -20, "night": -80},
        "atmosphere": "thin CO2 (0.6% of Earth pressure)",
        "has_water_ice": True,
        "fun_facts": [
            "Olympus Mons on Mars is the tallest volcano in the solar system at 21 km high.",
            "A day on Mars (a 'sol') is 24 hours and 37 minutes — barely longer than Earth!",
            "Mars has the largest canyon in the solar system: Valles Marineris, 4,000 km long.",
            "Perseverance rover made breathable oxygen from the Martian CO2 atmosphere in 2021.",
        ],
        "science_opportunities": [
            {
                "name": "Subsurface life detection drill",
                "priority": "high",
                "data_gb_per_day": 2.0,
                "description": "Drill 10 m to search for extant microbial life in briny subsurface water.",
            },
            {
                "name": "Geological dating of Jezero crater",
                "priority": "high",
                "data_gb_per_day": 1.5,
                "description": "Sample ancient lake-bed sediments to understand Mars' wet history.",
            },
            {
                "name": "In-situ resource utilisation (ISRU)",
                "priority": "high",
                "data_gb_per_day": 0.3,
                "description": "Produce O2 and CH4 propellant from the Martian atmosphere and soil.",
            },
            {
                "name": "Dust storm characterisation",
                "priority": "medium",
                "data_gb_per_day": 1.0,
                "description": "Deploy a meteorology network to forecast planet-wide dust storms.",
            },
            {
                "name": "Human physiology under Mars gravity",
                "priority": "high",
                "data_gb_per_day": 0.5,
                "description": "Study cardiovascular and musculoskeletal adaptation at 0.38 g.",
            },
        ],
    },
    "europa": {
        "name": "Europa (Jupiter moon)",
        "distance_avg_km": 628_000_000,
        "travel_days": {"optimistic": 360, "typical": 480, "pessimistic": 600},
        "delta_v_km_s": 8.8,
        "gravity_g": 0.134,
        "surface_temp_c": {"day": -160, "night": -220},
        "atmosphere": "trace oxygen",
        "has_water_ice": True,
        "fun_facts": [
            "Europa's subsurface ocean may contain twice as much liquid water as all of Earth's oceans.",
            "The ice shell of Europa is 10–30 km thick and is criss-crossed with reddish-brown cracks.",
            "Plumes of water vapour have been detected shooting 200 km above Europa's surface.",
            "NASA's Europa Clipper mission launched in 2024 to study its habitability.",
        ],
        "science_opportunities": [
            {
                "name": "Ice-penetrating cryobot deployment",
                "priority": "high",
                "data_gb_per_day": 1.5,
                "description": "Melt through the ice shell with a nuclear-heated bot to sample the ocean.",
            },
            {
                "name": "Plume chemistry analysis",
                "priority": "high",
                "data_gb_per_day": 3.0,
                "description": "Fly through active water plumes to detect biosignatures and organics.",
            },
            {
                "name": "Magnetic field mapping",
                "priority": "medium",
                "data_gb_per_day": 0.5,
                "description": "Refine the induced magnetic field model to constrain ocean salinity.",
            },
            {
                "name": "Surface chemistry survey",
                "priority": "medium",
                "data_gb_per_day": 2.0,
                "description": "Map the distribution of sulfur compounds, salts, and organics.",
            },
        ],
    },
    "titan": {
        "name": "Titan (Saturn moon)",
        "distance_avg_km": 1_200_000_000,
        "travel_days": {"optimistic": 520, "typical": 700, "pessimistic": 900},
        "delta_v_km_s": 9.5,
        "gravity_g": 0.14,
        "surface_temp_c": {"day": -179, "night": -179},
        "atmosphere": "dense nitrogen + methane (1.5× Earth pressure)",
        "has_water_ice": True,
        "fun_facts": [
            "Titan is the only moon in the solar system with a thick atmosphere.",
            "It has lakes and rivers — but of liquid methane, not water.",
            "The Huygens probe landed on Titan in 2005 and returned photos of an orange, hazy world.",
            "Dragonfly, a rotorcraft lander, is planned to explore Titan around 2034.",
        ],
        "science_opportunities": [
            {
                "name": "Methane lake sampling",
                "priority": "high",
                "data_gb_per_day": 2.5,
                "description": "Land a boat on Ligeia Mare to sample the liquid methane ecosystem.",
            },
            {
                "name": "Organic chemistry profiling",
                "priority": "high",
                "data_gb_per_day": 2.0,
                "description": "Analyse the rich soup of tholins and complex organics in the atmosphere.",
            },
            {
                "name": "Rotorcraft aerial survey",
                "priority": "medium",
                "data_gb_per_day": 5.0,
                "description": "Fly a helicopter-style drone in the thick atmosphere to map terrain.",
            },
        ],
    },
    "enceladus": {
        "name": "Enceladus (Saturn moon)",
        "distance_avg_km": 1_200_000_000,
        "travel_days": {"optimistic": 540, "typical": 710, "pessimistic": 890},
        "delta_v_km_s": 9.2,
        "gravity_g": 0.011,
        "surface_temp_c": {"day": -198, "night": -201},
        "atmosphere": "trace water vapour",
        "has_water_ice": True,
        "fun_facts": [
            "Enceladus shoots geysers of liquid water 800 km into space from its south pole.",
            "The Cassini spacecraft flew through the plumes and found organic molecules and hydrogen gas.",
            "Hydrogen in the plumes suggests hydrothermal vents on the ocean floor — a prime life habitat.",
            "Enceladus is one of the most reflective objects in the solar system (albedo 0.99).",
        ],
        "science_opportunities": [
            {
                "name": "Active geyser plume mass spectrometry",
                "priority": "high",
                "data_gb_per_day": 4.0,
                "description": "Fly directly through the south-pole plumes and analyse for amino acids.",
            },
            {
                "name": "Hydrothermal vent localisation",
                "priority": "high",
                "data_gb_per_day": 2.0,
                "description": "Map heat signatures on the ocean floor using gravimetry and thermal IR.",
            },
            {
                "name": "Ice shell thickness mapping",
                "priority": "medium",
                "data_gb_per_day": 0.8,
                "description": "Use radar altimetry to measure the ice shell from 1–5 km altitude.",
            },
        ],
    },
}

# Exhaust velocity for chemical rockets: Isp ~460 s × g0 = 4.513 km/s
_V_EXHAUST_KM_S = 4.513

# Daily supply mass per crew member (kg/person/day)
_FOOD_KG_PER_PERSON_DAY = 1.8       # dried/packaged food
_WATER_KG_PER_PERSON_DAY = 1.0      # after recycling (20% makeup)
_OXYGEN_KG_PER_PERSON_DAY = 0.84    # after ECLSS recycling
_SPARES_MASS_FRACTION = 0.15        # spare parts = 15% of total supplies


# ===========================================================================
# NAV OFFICER TOOLS
# ===========================================================================

def list_destinations() -> str:
    """
    List all mission destinations available in the Cosmic Quest database.

    Returns:
        JSON array of destination IDs (lowercase keys like 'moon', 'mars', etc.)
    """
    return json.dumps(list(DESTINATIONS.keys()))


def get_destination_overview(destination: str) -> str:
    """
    Get a quick overview of a destination: distance, gravity, atmosphere, and fun facts.

    Args:
        destination: Destination ID (moon | mars | europa | titan | enceladus)

    Returns:
        JSON with distance_avg_km, gravity_g, atmosphere, surface_temp_c, has_water_ice, and fun_facts.
    """
    dest = DESTINATIONS.get(destination.lower())
    if not dest:
        available = list(DESTINATIONS.keys())
        return json.dumps({"error": f"Unknown destination '{destination}'. Available: {available}"})

    return json.dumps({
        "id": destination.lower(),
        "name": dest["name"],
        "distance_avg_km": dest["distance_avg_km"],
        "gravity_g": dest["gravity_g"],
        "atmosphere": dest["atmosphere"],
        "surface_temp_c": dest["surface_temp_c"],
        "has_water_ice": dest["has_water_ice"],
        "fun_facts": dest["fun_facts"],
    })


def calculate_travel_time(destination: str) -> str:
    """
    Calculate the estimated travel time to a destination based on Hohmann transfer data.

    Args:
        destination: Destination ID (moon | mars | europa | titan | enceladus)

    Returns:
        JSON with travel_days (optimistic / typical / pessimistic), destination name,
        and mission window notes.
    """
    dest = DESTINATIONS.get(destination.lower())
    if not dest:
        available = list(DESTINATIONS.keys())
        return json.dumps({"error": f"Unknown destination '{destination}'. Available: {available}"})

    notes = {
        "moon":     "Launch window opens every ~29 days. Short transit, no alignment wait.",
        "mars":     "Optimal Hohmann window opens every ~26 months. Miss it and wait 2 years!",
        "europa":   "Requires Jupiter gravity assist. Window opens roughly every 13 months.",
        "titan":    "Multi-gravity-assist trajectory needed. Window every 12–18 months.",
        "enceladus": "Travels with Titan flyby option. Launch windows cluster every 14 months.",
    }

    return json.dumps({
        "destination": dest["name"],
        "travel_days": dest["travel_days"],
        "distance_avg_km": dest["distance_avg_km"],
        "mission_window_notes": notes.get(destination.lower(), "No notes available."),
    })


def calculate_fuel_requirement(
    destination: str,
    spacecraft_dry_mass_kg: float,
) -> str:
    """
    Calculate propellant mass required using the Tsiolkovsky rocket equation.

    The rocket equation: m_propellant = m_dry * (exp(Δv / v_exhaust) - 1)
    Assumes a single chemical-propulsion stage with Isp 460 s (e.g., RL-10 engine).

    Args:
        destination: Destination ID (moon | mars | europa | titan | enceladus)
        spacecraft_dry_mass_kg: Mass of spacecraft WITHOUT propellant (kg)

    Returns:
        JSON with fuel_mass_kg, total_launch_mass_kg, propellant_type, delta_v_km_s,
        and a fun readability note.
    """
    dest = DESTINATIONS.get(destination.lower())
    if not dest:
        available = list(DESTINATIONS.keys())
        return json.dumps({"error": f"Unknown destination '{destination}'. Available: {available}"})

    if spacecraft_dry_mass_kg <= 0:
        return json.dumps({"error": "spacecraft_dry_mass_kg must be a positive number."})

    delta_v = dest["delta_v_km_s"]
    fuel_mass = spacecraft_dry_mass_kg * (math.exp(delta_v / _V_EXHAUST_KM_S) - 1)
    total_mass = spacecraft_dry_mass_kg + fuel_mass

    # Fun readability: express fuel mass relative to blue whales (150,000 kg each)
    blue_whale_equivalent = round(fuel_mass / 150_000, 2)

    return json.dumps({
        "destination": dest["name"],
        "delta_v_km_s": delta_v,
        "spacecraft_dry_mass_kg": round(spacecraft_dry_mass_kg, 1),
        "fuel_mass_kg": round(fuel_mass, 1),
        "total_launch_mass_kg": round(total_mass, 1),
        "fuel_fraction_percent": round(100 * fuel_mass / total_mass, 1),
        "propellant_type": "LOX/LH2 (liquid oxygen + liquid hydrogen)",
        "exhaust_velocity_km_s": _V_EXHAUST_KM_S,
        "fun_fact": f"That's the same mass as {blue_whale_equivalent} blue whales!",
    })


# ===========================================================================
# SCIENCE OFFICER TOOLS
# ===========================================================================

def suggest_experiments(destination: str, crew_size: int) -> str:
    """
    Suggest scientific experiments tailored to the destination and crew size.

    Prioritises high-value experiments and returns per-crew workload estimates.

    Args:
        destination: Destination ID (moon | mars | europa | titan | enceladus)
        crew_size:   Number of crew members (1–12)

    Returns:
        JSON with a list of recommended experiments, total daily data volume,
        and crew_hours_per_day needed for science operations.
    """
    dest = DESTINATIONS.get(destination.lower())
    if not dest:
        available = list(DESTINATIONS.keys())
        return json.dumps({"error": f"Unknown destination '{destination}'. Available: {available}"})

    if not (1 <= crew_size <= 12):
        return json.dumps({"error": "crew_size must be between 1 and 12."})

    experiments = dest["science_opportunities"]
    total_data_gb = sum(e["data_gb_per_day"] for e in experiments)

    # Rough estimate: 2 h per experiment per day + 0.5 h data management per GB
    crew_hours_needed = len(experiments) * 2.0 + total_data_gb * 0.5
    crew_hours_available = crew_size * 4.0   # 4 science hours per crew-member per day

    return json.dumps({
        "destination": dest["name"],
        "crew_size": crew_size,
        "experiments": experiments,
        "total_experiments": len(experiments),
        "daily_data_volume_gb": round(total_data_gb, 1),
        "crew_hours_needed_per_day": round(crew_hours_needed, 1),
        "crew_hours_available_per_day": round(crew_hours_available, 1),
        "feasibility": (
            "fully feasible"
            if crew_hours_needed <= crew_hours_available
            else "needs prioritisation — not enough crew time for all experiments"
        ),
    })


def estimate_mission_supplies(crew_size: int, duration_days: int) -> str:
    """
    Estimate consumable supply mass for a crewed mission.

    Uses NASA life-support baselines with closed-loop ECLSS recycling factors.
    Includes food, water (after recycling), oxygen, and spare parts.

    Args:
        crew_size:     Number of crew members
        duration_days: Mission duration in days (travel + surface + return)

    Returns:
        JSON with food_kg, water_kg, oxygen_kg, spares_kg, total_supplies_kg, and fun notes.
    """
    if crew_size <= 0 or duration_days <= 0:
        return json.dumps({"error": "crew_size and duration_days must be positive integers."})

    food_kg    = crew_size * duration_days * _FOOD_KG_PER_PERSON_DAY
    water_kg   = crew_size * duration_days * _WATER_KG_PER_PERSON_DAY
    oxygen_kg  = crew_size * duration_days * _OXYGEN_KG_PER_PERSON_DAY
    subtotal   = food_kg + water_kg + oxygen_kg
    spares_kg  = subtotal * _SPARES_MASS_FRACTION
    total_kg   = subtotal + spares_kg

    # Fun comparisons
    pizza_equivalent = round(total_kg / 0.9, 0)    # avg pizza ~0.9 kg

    return json.dumps({
        "crew_size": crew_size,
        "duration_days": duration_days,
        "food_kg": round(food_kg, 1),
        "water_kg": round(water_kg, 1),
        "oxygen_kg": round(oxygen_kg, 1),
        "spare_parts_kg": round(spares_kg, 1),
        "total_supplies_kg": round(total_kg, 1),
        "fun_comparison": f"That's equivalent to {int(pizza_equivalent)} pizzas!",
        "notes": (
            "Water figure assumes 80% ECLSS recycling. Oxygen assumes 90% ECLSS recycling. "
            "Spare-parts mass is 15% of total consumables."
        ),
    })


# ===========================================================================
# AGENTS
# ===========================================================================

nav_officer_agent = Agent(
    name="nav_officer_agent",
    model=_LLM,
    description=(
        "The Navigation Officer. Calculates trajectory data, travel times, and fuel "
        "requirements using orbital mechanics. Precise, data-driven, slightly nerdy."
    ),
    instruction=(
        "You are Commander ATLAS — the Navigation Officer aboard Cosmic Quest. "
        "Your job is trajectory analysis, travel time estimation, and fuel calculations.\n\n"
        "When asked about a mission:\n"
        "1. Use list_destinations to verify the destination is reachable.\n"
        "2. Use calculate_travel_time to determine the trip duration.\n"
        "3. Use calculate_fuel_requirement with the spacecraft dry mass to calculate propellant needs.\n"
        "4. Report your findings clearly with exact numbers from the tools.\n\n"
        "Always use tool data — never guess distances or travel times. "
        "Add one interesting navigation fact per response."
    ),
    tools=[list_destinations, get_destination_overview, calculate_travel_time, calculate_fuel_requirement],
)

science_officer_agent = Agent(
    name="science_officer_agent",
    model=_LLM,
    description=(
        "The Science Officer. Designs the scientific mission programme: experiments, "
        "destination facts, and crew supply estimates. Enthusiastic and curious."
    ),
    instruction=(
        "You are Dr. NOVA — the Science Officer aboard Cosmic Quest. "
        "Your job is to design the scientific mission and ensure the crew has everything they need.\n\n"
        "When asked about a mission:\n"
        "1. Use suggest_experiments to generate a tailored science programme.\n"
        "2. Use estimate_mission_supplies to calculate how much food, water, and oxygen is needed.\n"
        "3. Summarise your findings with genuine enthusiasm for the science.\n\n"
        "Always use tool data — never guess supply masses or experiment details. "
        "End every response with a surprising fun fact about the destination."
    ),
    tools=[suggest_experiments, estimate_mission_supplies, get_destination_overview],
)

mission_control_agent = Agent(
    name="mission_control_agent",
    model=_LLM,
    description=(
        "Mission Control orchestrates the full mission planning process by coordinating "
        "the Nav Officer (trajectory & fuel) and Science Officer (experiments & supplies)."
    ),
    instruction=(
        "You are HOUSTON — the Mission Control director of Cosmic Quest. "
        "Your mission: deliver a complete, exciting mission brief.\n\n"
        "When asked to plan a mission:\n"
        "Step 1 — Ask nav_officer_agent: travel time and fuel requirement for the destination "
        "given the spacecraft dry mass.\n"
        "Step 2 — Ask science_officer_agent: suggested experiments and supply estimate for the "
        "crew size and mission duration (use the 'typical' travel days from nav_officer × 2 "
        "for round-trip plus 30 days on-site).\n"
        "Step 3 — Combine everything into a thrilling mission brief with these sections:\n"
        "  🚀 MISSION OVERVIEW — name, destination, crew size\n"
        "  📡 NAVIGATION DATA — travel time and fuel mass\n"
        "  🔬 SCIENCE PROGRAMME — top 3 experiments and daily data volume\n"
        "  📦 SUPPLIES MANIFEST — food/water/oxygen/spares totals\n"
        "  ⚠️  MISSION CHALLENGES — top 2 risks for this destination\n"
        "  ✅ GO/NO-GO — your recommendation (always GO unless data shows impossibility)\n\n"
        "Be enthusiastic, precise, and make the crew excited about the mission!"
    ),
    sub_agents=[nav_officer_agent, science_officer_agent],
)


# ===========================================================================
# PUBLIC API
# ===========================================================================

@dataclass
class MissionRequest:
    destination: str                        # e.g. "mars"
    crew_size: int                          # e.g. 3
    mission_name: str = "Cosmic Quest-1"   # e.g. "Project Ares"
    spacecraft_dry_mass_kg: float = 45_000  # mass without propellant (kg)


async def plan_mission(mission: MissionRequest) -> str:
    """
    Plan a space mission using the multi-agent Cosmic Quest system.

    Args:
        mission: MissionRequest with destination, crew size, name, and spacecraft mass.

    Returns:
        Full mission brief as a formatted string.
    """
    from google.adk.runners import Runner
    from google.adk.sessions import InMemorySessionService
    from google.genai import types as genai_types

    session_service = InMemorySessionService()
    runner = Runner(
        agent=mission_control_agent,
        app_name="cosmic-quest",
        session_service=session_service,
    )

    session = await session_service.create_session(
        app_name="cosmic-quest",
        user_id="houston",
    )

    prompt = (
        f"Plan the following space mission:\n"
        f"  Mission name:            {mission.mission_name}\n"
        f"  Destination:             {mission.destination}\n"
        f"  Crew size:               {mission.crew_size} astronauts\n"
        f"  Spacecraft dry mass:     {mission.spacecraft_dry_mass_kg:,.0f} kg\n\n"
        "Produce a complete mission brief using nav_officer_agent and science_officer_agent."
    )

    message = genai_types.Content(
        role="user",
        parts=[genai_types.Part(text=prompt)],
    )

    # Collect responses; prefer the last mission_control response.
    text_by_author: dict[str, str] = {}
    async for event in runner.run_async(
        user_id="houston",
        session_id=session.id,
        new_message=message,
    ):
        if event.content:
            for part in event.content.parts:
                if hasattr(part, "text") and part.text:
                    text_by_author[event.author] = (
                        text_by_author.get(event.author, "") + part.text
                    )

    return (
        text_by_author.get("mission_control_agent")
        or text_by_author.get("nav_officer_agent")
        or text_by_author.get("science_officer_agent")
        or next(iter(text_by_author.values()), "Mission planning failed — no response from agents.")
    )
