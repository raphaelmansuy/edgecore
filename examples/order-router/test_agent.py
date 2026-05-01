"""
Tests for the order-router multi-agent.

Run all unit tests (no LLM):
  pytest examples/order-router/test_agent.py -v -m "not integration"

Run live integration tests (requires Ollama):
  OLLAMA_API_BASE=http://localhost:11434 pytest examples/order-router/test_agent.py -v -m integration
"""

from __future__ import annotations

import json
import pytest

from agent import (
    INVENTORY_DB,
    WAREHOUSES,
    OrderRequest,
    check_inventory,
    calculate_shipping_cost,
    list_warehouses,
)


# ---------------------------------------------------------------------------
# Unit tests for individual tools (pure Python, no LLM)
# ---------------------------------------------------------------------------

def test_list_warehouses_returns_all():
    """list_warehouses returns all three warehouse IDs."""
    result = json.loads(list_warehouses())
    assert "WH-WEST" in result
    assert "WH-EAST" in result
    assert "WH-CENTRAL" in result
    assert len(result) == 3


def test_check_inventory_in_stock():
    """check_inventory returns in_stock=True when stock is sufficient."""
    result = json.loads(check_inventory("WH-CENTRAL", "SKU-001", 100))
    assert result["in_stock"] is True
    assert result["available"] == 200


def test_check_inventory_out_of_stock():
    """check_inventory returns in_stock=False when stock is zero."""
    result = json.loads(check_inventory("WH-WEST", "SKU-002", 1))
    assert result["in_stock"] is False
    assert result["available"] == 0


def test_check_inventory_partial():
    """check_inventory returns in_stock=False when requested > available."""
    result = json.loads(check_inventory("WH-EAST", "SKU-001", 200))
    assert result["in_stock"] is False
    assert result["available"] == 80


def test_calculate_shipping_standard():
    """calculate_shipping_cost returns positive cost and days > 0."""
    result = json.loads(calculate_shipping_cost("WH-CENTRAL", "10001", 10.0, "standard"))
    assert result["shipping_cost_usd"] > 0
    assert result["estimated_days"] > 0
    assert result["service_level"] == "standard"


def test_calculate_shipping_express_costs_more():
    """Express shipping costs more than standard."""
    std = json.loads(calculate_shipping_cost("WH-CENTRAL", "10001", 10.0, "standard"))
    exp = json.loads(calculate_shipping_cost("WH-CENTRAL", "10001", 10.0, "express"))
    assert exp["shipping_cost_usd"] > std["shipping_cost_usd"]
    assert exp["estimated_days"] <= std["estimated_days"]


def test_calculate_shipping_unknown_warehouse():
    """calculate_shipping_cost returns error for unknown warehouse."""
    result = json.loads(calculate_shipping_cost("WH-UNKNOWN", "10001", 5.0))
    assert "error" in result


def test_order_request_schema():
    """OrderRequest validates correctly."""
    order = OrderRequest(sku="SKU-001", quantity=50, destination_zip="10001", weight_kg=12.5)
    assert order.sku == "SKU-001"
    assert order.service_level == "standard"  # default


def test_order_request_express():
    """OrderRequest accepts express service level."""
    order = OrderRequest(
        sku="SKU-003",
        quantity=10,
        destination_zip="90210",
        weight_kg=5.0,
        service_level="express",
        max_cost_usd=100.0,
    )
    assert order.service_level == "express"
    assert order.max_cost_usd == 100.0


# ---------------------------------------------------------------------------
# Server health endpoint tests (no LLM)
# ---------------------------------------------------------------------------

def test_health_endpoint():
    """The /health endpoint returns 200 with expected fields."""
    from fastapi.testclient import TestClient
    from server import app

    client = TestClient(app)
    response = client.get("/health")
    assert response.status_code == 200
    body = response.json()
    assert body["status"] == "ok"
    assert "agent" in body


# ---------------------------------------------------------------------------
# Integration tests (require Ollama + gemma4)
# ---------------------------------------------------------------------------

@pytest.mark.integration
@pytest.mark.asyncio
async def test_route_order_sku001_to_ny():
    """
    INTEGRATION: Route 50 units of SKU-001 to New York (10001).
    All 3 warehouses have SKU-001 in stock.
    The result should mention at least one warehouse or location.
    """
    order = OrderRequest(
        sku="SKU-001",
        quantity=50,
        destination_zip="10001",  # New York
        weight_kg=25.0,
        service_level="standard",
    )
    from agent import route_order
    result = await route_order(order)

    assert len(result) > 20, f"Response too short: {repr(result)}"
    # Result should mention a warehouse ID or city name
    has_warehouse = any(
        term in result
        for term in ["WH-WEST", "WH-EAST", "WH-CENTRAL",
                     "Los Angeles", "New York", "Chicago",
                     "west", "east", "central"]
    )
    assert has_warehouse, f"Expected warehouse mention in result, got: {result[:300]}"


@pytest.mark.integration
@pytest.mark.asyncio
async def test_route_order_sku002_only_east_has_stock():
    """
    INTEGRATION: SKU-002 — only WH-EAST has stock (200 units).
    Routing must recommend WH-EAST or New York.
    """
    order = OrderRequest(
        sku="SKU-002",
        quantity=100,
        destination_zip="90210",  # Beverly Hills — west coast
        weight_kg=15.0,
        service_level="standard",
    )
    from agent import route_order
    result = await route_order(order)

    assert len(result) > 20, f"Response too short: {repr(result)}"
    # Only WH-EAST has SKU-002 stock — should mention east or New York
    has_east = any(
        term in result
        for term in ["WH-EAST", "New York", "east", "East"]
    )
    assert has_east, (
        f"Expected WH-EAST or New York (only warehouse with SKU-002 stock). "
        f"Got: {result[:300]}"
    )
