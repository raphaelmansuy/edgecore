"""
Tests for Cosmic Quest — Space Mission Planner.

Test strategy:
  - Unit tests  : all 6 tool functions, fully deterministic, no LLM required.
  - Server tests : FastAPI endpoints via httpx AsyncClient (no LLM needed for /health
                   and /destinations; /mission and /chat are skipped in unit mode).
  - Integration  : @pytest.mark.integration — requires Ollama + gemma4:latest running
                   at OLLAMA_API_BASE (default http://localhost:11434).

Run unit tests only:
    pytest test_agent.py -v

Run all tests (needs Ollama):
    pytest test_agent.py -v -m "not integration"
    pytest test_agent.py -v  # includes integration
"""

from __future__ import annotations

import json
import math
import os

import pytest
import pytest_asyncio
from httpx import ASGITransport, AsyncClient

from agent import (
    DESTINATIONS,
    MissionRequest,
    _V_EXHAUST_KM_S,
    calculate_fuel_requirement,
    calculate_travel_time,
    estimate_mission_supplies,
    get_destination_overview,
    list_destinations,
    plan_mission,
    suggest_experiments,
)
from server import app


# ===========================================================================
# Helpers
# ===========================================================================

def load(raw: str) -> dict | list:
    """Parse a JSON string returned by a tool function."""
    return json.loads(raw)


# ===========================================================================
# list_destinations
# ===========================================================================

class TestListDestinations:
    def test_returns_list(self):
        result = load(list_destinations())
        assert isinstance(result, list)

    def test_all_known_destinations_present(self):
        result = load(list_destinations())
        for dest_id in ["moon", "mars", "europa", "titan", "enceladus"]:
            assert dest_id in result, f"Expected '{dest_id}' in destination list"

    def test_no_duplicates(self):
        result = load(list_destinations())
        assert len(result) == len(set(result))


# ===========================================================================
# get_destination_overview
# ===========================================================================

class TestGetDestinationOverview:
    @pytest.mark.parametrize("dest_id", list(DESTINATIONS.keys()))
    def test_valid_destination(self, dest_id: str):
        result = load(get_destination_overview(dest_id))
        assert "error" not in result
        assert result["id"] == dest_id
        assert "fun_facts" in result
        assert isinstance(result["fun_facts"], list)
        assert len(result["fun_facts"]) >= 1

    def test_unknown_destination_returns_error(self):
        result = load(get_destination_overview("pluto"))
        assert "error" in result

    def test_case_insensitive(self):
        lower = load(get_destination_overview("mars"))
        upper = load(get_destination_overview("MARS"))
        assert lower["name"] == upper["name"]

    def test_moon_has_correct_gravity(self):
        result = load(get_destination_overview("moon"))
        assert abs(result["gravity_g"] - 0.165) < 0.001

    def test_mars_has_water_ice(self):
        result = load(get_destination_overview("mars"))
        assert result["has_water_ice"] is True


# ===========================================================================
# calculate_travel_time
# ===========================================================================

class TestCalculateTravelTime:
    @pytest.mark.parametrize("dest_id", list(DESTINATIONS.keys()))
    def test_all_destinations_return_travel_days(self, dest_id: str):
        result = load(calculate_travel_time(dest_id))
        assert "error" not in result
        assert "travel_days" in result
        td = result["travel_days"]
        assert "optimistic" in td and "typical" in td and "pessimistic" in td

    def test_moon_typical_under_10_days(self):
        result = load(calculate_travel_time("moon"))
        assert result["travel_days"]["typical"] < 10

    def test_mars_typical_over_100_days(self):
        result = load(calculate_travel_time("mars"))
        assert result["travel_days"]["typical"] > 100

    def test_outer_planet_takes_longer_than_mars(self):
        mars_days    = load(calculate_travel_time("mars"))["travel_days"]["typical"]
        europa_days  = load(calculate_travel_time("europa"))["travel_days"]["typical"]
        titan_days   = load(calculate_travel_time("titan"))["travel_days"]["typical"]
        assert europa_days > mars_days
        assert titan_days  > mars_days

    def test_unknown_destination(self):
        result = load(calculate_travel_time("neptune"))
        assert "error" in result

    def test_pessimistic_gte_typical_gte_optimistic(self):
        for dest_id in DESTINATIONS:
            result = load(calculate_travel_time(dest_id))
            td = result["travel_days"]
            assert td["optimistic"] <= td["typical"] <= td["pessimistic"], (
                f"Travel time ordering violated for {dest_id}: {td}"
            )

    def test_includes_mission_window_notes(self):
        result = load(calculate_travel_time("mars"))
        assert "mission_window_notes" in result
        assert len(result["mission_window_notes"]) > 0


# ===========================================================================
# calculate_fuel_requirement
# ===========================================================================

class TestCalculateFuelRequirement:
    def test_moon_fuel_positive(self):
        result = load(calculate_fuel_requirement("moon", 45_000))
        assert "error" not in result
        assert result["fuel_mass_kg"] > 0

    def test_tsiolkovsky_equation_accuracy(self):
        """
        Manually verify the Tsiolkovsky calculation for Mars with a 10,000 kg spacecraft.
        Expected: m_fuel = 10000 * (exp(5.6 / 4.513) - 1)
        """
        dry_mass = 10_000.0
        delta_v  = DESTINATIONS["mars"]["delta_v_km_s"]
        expected_fuel = dry_mass * (math.exp(delta_v / _V_EXHAUST_KM_S) - 1)

        result = load(calculate_fuel_requirement("mars", dry_mass))
        assert abs(result["fuel_mass_kg"] - round(expected_fuel, 1)) < 1.0

    def test_total_mass_equals_dry_plus_fuel(self):
        result = load(calculate_fuel_requirement("moon", 30_000))
        assert (
            abs(result["total_launch_mass_kg"] - (result["spacecraft_dry_mass_kg"] + result["fuel_mass_kg"]))
            < 0.5
        )

    def test_fuel_fraction_between_0_and_100(self):
        for dest_id in DESTINATIONS:
            result = load(calculate_fuel_requirement(dest_id, 50_000))
            assert 0 < result["fuel_fraction_percent"] < 100

    def test_heavier_spacecraft_needs_more_fuel(self):
        light = load(calculate_fuel_requirement("mars", 30_000))
        heavy = load(calculate_fuel_requirement("mars", 60_000))
        assert heavy["fuel_mass_kg"] > light["fuel_mass_kg"]

    def test_further_destination_needs_more_fuel(self):
        moon_fuel  = load(calculate_fuel_requirement("moon",  45_000))["fuel_mass_kg"]
        mars_fuel  = load(calculate_fuel_requirement("mars",  45_000))["fuel_mass_kg"]
        titan_fuel = load(calculate_fuel_requirement("titan", 45_000))["fuel_mass_kg"]
        assert mars_fuel  > moon_fuel
        assert titan_fuel > mars_fuel

    def test_zero_mass_returns_error(self):
        result = load(calculate_fuel_requirement("moon", 0))
        assert "error" in result

    def test_negative_mass_returns_error(self):
        result = load(calculate_fuel_requirement("moon", -1000))
        assert "error" in result

    def test_unknown_destination(self):
        result = load(calculate_fuel_requirement("neptune", 45_000))
        assert "error" in result

    def test_includes_fun_fact(self):
        result = load(calculate_fuel_requirement("mars", 45_000))
        assert "fun_fact" in result
        assert "blue whale" in result["fun_fact"].lower()


# ===========================================================================
# suggest_experiments
# ===========================================================================

class TestSuggestExperiments:
    @pytest.mark.parametrize("dest_id", list(DESTINATIONS.keys()))
    def test_returns_experiments_for_all_destinations(self, dest_id: str):
        result = load(suggest_experiments(dest_id, 3))
        assert "error" not in result
        assert "experiments" in result
        assert result["total_experiments"] >= 1

    def test_experiment_has_required_fields(self):
        result = load(suggest_experiments("mars", 4))
        for exp in result["experiments"]:
            assert "name" in exp
            assert "priority" in exp
            assert "data_gb_per_day" in exp
            assert "description" in exp

    def test_feasibility_string_present(self):
        result = load(suggest_experiments("moon", 5))
        assert "feasibility" in result
        assert isinstance(result["feasibility"], str)

    def test_daily_data_volume_positive(self):
        result = load(suggest_experiments("europa", 3))
        assert result["daily_data_volume_gb"] > 0

    def test_invalid_crew_size_returns_error(self):
        result = load(suggest_experiments("mars", 0))
        assert "error" in result

    def test_crew_too_large_returns_error(self):
        result = load(suggest_experiments("mars", 100))
        assert "error" in result

    def test_unknown_destination(self):
        result = load(suggest_experiments("pluto", 3))
        assert "error" in result


# ===========================================================================
# estimate_mission_supplies
# ===========================================================================

class TestEstimateMissionSupplies:
    def test_basic_calculation(self):
        result = load(estimate_mission_supplies(3, 30))
        assert "error" not in result
        assert result["total_supplies_kg"] > 0

    def test_larger_crew_needs_more_supplies(self):
        small = load(estimate_mission_supplies(2, 100))
        large = load(estimate_mission_supplies(6, 100))
        assert large["total_supplies_kg"] > small["total_supplies_kg"]

    def test_longer_mission_needs_more_supplies(self):
        short = load(estimate_mission_supplies(4, 30))
        long_ = load(estimate_mission_supplies(4, 210))
        assert long_["total_supplies_kg"] > short["total_supplies_kg"]

    def test_spares_are_15_percent_of_subtotal(self):
        result = load(estimate_mission_supplies(4, 50))
        subtotal = result["food_kg"] + result["water_kg"] + result["oxygen_kg"]
        expected_spares = round(subtotal * 0.15, 1)
        assert abs(result["spare_parts_kg"] - expected_spares) < 0.5

    def test_totals_match_components(self):
        result = load(estimate_mission_supplies(3, 90))
        component_sum = (
            result["food_kg"]
            + result["water_kg"]
            + result["oxygen_kg"]
            + result["spare_parts_kg"]
        )
        assert abs(result["total_supplies_kg"] - round(component_sum, 1)) < 1.0

    def test_includes_pizza_comparison(self):
        result = load(estimate_mission_supplies(4, 210))
        assert "fun_comparison" in result
        assert "pizza" in result["fun_comparison"].lower()

    def test_zero_crew_returns_error(self):
        result = load(estimate_mission_supplies(0, 30))
        assert "error" in result

    def test_zero_days_returns_error(self):
        result = load(estimate_mission_supplies(3, 0))
        assert "error" in result

    def test_single_crew_single_day_minimum(self):
        """Even a 1-person, 1-day mission should produce positive supply numbers."""
        result = load(estimate_mission_supplies(1, 1))
        assert result["total_supplies_kg"] > 0


# ===========================================================================
# Server endpoint tests (no LLM)
# ===========================================================================

@pytest_asyncio.fixture
async def client():
    async with AsyncClient(
        transport=ASGITransport(app=app), base_url="http://test"
    ) as ac:
        yield ac


class TestHealthEndpoints:
    @pytest.mark.asyncio
    async def test_health_live(self, client: AsyncClient):
        resp = await client.get("/health")
        assert resp.status_code == 200
        data = resp.json()
        assert data["status"] == "ok"
        assert "uptime_seconds" in data

    @pytest.mark.asyncio
    async def test_health_live_alias(self, client: AsyncClient):
        resp = await client.get("/health/live")
        assert resp.status_code == 200

    @pytest.mark.asyncio
    async def test_health_ready(self, client: AsyncClient):
        resp = await client.get("/health/ready")
        assert resp.status_code == 200
        assert resp.json()["status"] == "ready"


class TestDestinationsEndpoints:
    @pytest.mark.asyncio
    async def test_list_destinations(self, client: AsyncClient):
        resp = await client.get("/destinations")
        assert resp.status_code == 200
        data = resp.json()
        assert "destinations" in data
        assert data["count"] == len(DESTINATIONS)
        names = [d["id"] for d in data["destinations"]]
        assert "moon" in names and "mars" in names

    @pytest.mark.asyncio
    async def test_get_moon(self, client: AsyncClient):
        resp = await client.get("/destinations/moon")
        assert resp.status_code == 200
        data = resp.json()
        assert data["id"] == "moon"
        assert "fun_facts" in data

    @pytest.mark.asyncio
    async def test_unknown_destination_404(self, client: AsyncClient):
        resp = await client.get("/destinations/pluto")
        assert resp.status_code == 404

    @pytest.mark.asyncio
    async def test_case_insensitive_route(self, client: AsyncClient):
        resp = await client.get("/destinations/MARS")
        assert resp.status_code == 200
        assert resp.json()["id"] == "mars"


class TestMissionEndpointValidation:
    @pytest.mark.asyncio
    async def test_invalid_destination_400(self, client: AsyncClient):
        resp = await client.post("/mission", json={
            "destination": "pluto",
            "crew_size": 3,
        })
        assert resp.status_code == 400

    @pytest.mark.asyncio
    async def test_crew_size_zero_400(self, client: AsyncClient):
        resp = await client.post("/mission", json={
            "destination": "mars",
            "crew_size": 0,
        })
        assert resp.status_code == 400

    @pytest.mark.asyncio
    async def test_crew_size_too_large_400(self, client: AsyncClient):
        resp = await client.post("/mission", json={
            "destination": "mars",
            "crew_size": 50,
        })
        assert resp.status_code == 400

    @pytest.mark.asyncio
    async def test_negative_mass_400(self, client: AsyncClient):
        resp = await client.post("/mission", json={
            "destination": "mars",
            "crew_size": 3,
            "spacecraft_dry_mass_kg": -1,
        })
        assert resp.status_code == 400


# ===========================================================================
# Integration tests (requires Ollama + gemma4:latest)
# ===========================================================================

@pytest.mark.integration
class TestMissionPlanningIntegration:
    @pytest.mark.asyncio
    async def test_plan_moon_mission(self):
        """Full end-to-end: multi-agent pipeline calls Ollama and returns a brief."""
        mission = MissionRequest(
            destination="moon",
            crew_size=2,
            mission_name="Artemis Test",
            spacecraft_dry_mass_kg=30_000,
        )
        brief = await plan_mission(mission)
        assert isinstance(brief, str)
        assert len(brief) > 100, "Brief should be a substantial response"
        # Destination should be mentioned
        assert "moon" in brief.lower() or "lunar" in brief.lower()

    @pytest.mark.asyncio
    async def test_plan_mars_mission_mentions_key_sections(self):
        """The mission brief should contain expected section headers."""
        mission = MissionRequest(
            destination="mars",
            crew_size=4,
            mission_name="Project Ares",
            spacecraft_dry_mass_kg=50_000,
        )
        brief = await plan_mission(mission)
        # At least some key words from the requested sections should appear
        brief_lower = brief.lower()
        assert any(
            kw in brief_lower
            for kw in ["mission", "crew", "travel", "fuel", "experiment", "supply"]
        ), f"Brief missing expected content keywords:\n{brief}"

    @pytest.mark.asyncio
    async def test_plan_mission_server_endpoint(self):
        """Full round-trip through the FastAPI /mission endpoint."""
        async with AsyncClient(
            transport=ASGITransport(app=app), base_url="http://test"
        ) as ac:
            resp = await ac.post("/mission", json={
                "destination": "moon",
                "crew_size": 2,
                "mission_name": "Quick E2E Test",
                "spacecraft_dry_mass_kg": 25_000,
            })
        assert resp.status_code == 200
        data = resp.json()
        assert "brief" in data
        brief = data["brief"]
        # The fallback "Mission planning failed — no response from agents." is 50 chars.
        # A real LLM response should be substantially longer.
        assert brief != "Mission planning failed — no response from agents.", (
            "Agents produced no output. Possible cause: Ollama is under load after "
            "the previous integration tests. Try running this test in isolation: "
            "pytest test_agent.py::TestMissionPlanningIntegration::test_plan_mission_server_endpoint -v"
        )
        assert len(brief) > 100, f"Brief too short ({len(brief)} chars): {brief!r}"
