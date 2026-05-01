"""
Tests for the invoice-classifier agent.

Run with:
  pytest examples/invoice-classifier/test_agent.py -v

These tests use pydantic-ai's TestModel to avoid real LLM calls,
plus a live integration test (marked 'integration') that requires Ollama running.
"""

from __future__ import annotations

import os
import pytest
from pydantic_ai import models
from pydantic_ai.models.test import TestModel

from agent import (
    InvoiceCategory,
    InvoiceContext,
    InvoiceResult,
    LineItem,
    invoice_agent,
)

# ---------------------------------------------------------------------------
# Fixtures
# ---------------------------------------------------------------------------

@pytest.fixture
def basic_context() -> InvoiceContext:
    return InvoiceContext(
        known_vendors=["AWS", "Google Cloud", "GitHub"],
        monthly_budget_usd=50_000.0,
    )


SAMPLE_AWS_INVOICE = """
INVOICE
Invoice #: INV-2024-0042
Date: 2024-03-15
Vendor: Amazon Web Services (AWS)

Services rendered for March 2024:
  EC2 Compute (t3.medium × 3):   $432.00
  S3 Storage (500 GB):            $11.50
  RDS PostgreSQL:                 $186.20
  Data Transfer:                   $28.30

Subtotal:   $658.00
Tax (0%):     $0.00
TOTAL:      $658.00
"""

SAMPLE_UNKNOWN_VENDOR_INVOICE = """
INVOICE #99999
Vendor: ShadyConsulting LLC
Service: Strategic consulting
Total Due: $10,000.00
"""


# ---------------------------------------------------------------------------
# Unit tests (no LLM — use TestModel)
# ---------------------------------------------------------------------------

def test_invoice_result_schema():
    """InvoiceResult schema validates correctly."""
    result = InvoiceResult(
        vendor_name="AWS",
        invoice_number="INV-001",
        invoice_date="2024-03-15",
        category=InvoiceCategory.SOFTWARE,
        total_amount=658.00,
        line_items=[
            LineItem(description="EC2 Compute", quantity=1, unit_price=432.00, total=432.00)
        ],
        anomalies=[],
        confidence=0.95,
        summary="AWS invoice for compute and storage services totaling $658.00",
    )
    assert result.vendor_name == "AWS"
    assert result.total_amount == 658.00
    assert result.confidence == 0.95


def test_invoice_category_enum():
    """All expected categories are defined."""
    assert InvoiceCategory.SOFTWARE == "software"
    assert InvoiceCategory.UTILITIES == "utilities"
    assert InvoiceCategory.HARDWARE == "hardware"


def test_line_item_schema():
    """LineItem schema validates correctly."""
    item = LineItem(description="EC2", quantity=3, unit_price=144.00, total=432.00)
    assert item.total == 432.00


@pytest.mark.asyncio
async def test_agent_with_test_model(basic_context):
    """
    Agent runs to completion using TestModel (no network required).
    TestModel returns a synthetic InvoiceResult via custom_output_args.
    custom_output_args must match the output_type schema fields.
    """
    # For structured output_type, TestModel expects custom_output_args (a dict of
    # schema fields), not custom_output_text (which is for plain-text agents).
    with invoice_agent.override(model=TestModel(custom_output_args={
        "vendor_name": "AWS",
        "invoice_number": "INV-2024-0042",
        "invoice_date": "2024-03-15",
        "category": "software",
        "total_amount": 658.00,
        "currency": "USD",
        "line_items": [
            {"description": "EC2 Compute", "quantity": 3, "unit_price": 144.00, "total": 432.00},
            {"description": "S3 Storage", "quantity": 1, "unit_price": 11.50, "total": 11.50},
        ],
        "anomalies": [],
        "confidence": 0.97,
        "summary": "AWS cloud services invoice for March 2024, totaling $658.00.",
    })):
        result = await invoice_agent.run(SAMPLE_AWS_INVOICE, deps=basic_context)

    assert result.output.vendor_name == "AWS"
    assert result.output.total_amount == 658.00
    assert result.output.confidence >= 0.9


def test_context_known_vendors():
    """InvoiceContext stores known vendors correctly."""
    ctx = InvoiceContext(known_vendors=["AWS", "GitHub"])
    assert "AWS" in ctx.known_vendors
    assert len(ctx.known_vendors) == 2


# ---------------------------------------------------------------------------
# Server health endpoint tests (no LLM)
# ---------------------------------------------------------------------------

def test_health_endpoint_sync():
    """
    The /health endpoint returns 200 with expected fields.
    We test this at the FastAPI level without starting a real server.
    """
    from fastapi.testclient import TestClient
    from server import app

    client = TestClient(app)
    response = client.get("/health")
    assert response.status_code == 200
    body = response.json()
    assert body["status"] == "ok"
    assert "agent" in body
    assert "uptime_seconds" in body


# ---------------------------------------------------------------------------
# Integration tests (require running Ollama with gemma4)
# ---------------------------------------------------------------------------

@pytest.mark.integration
@pytest.mark.asyncio
async def test_classify_aws_invoice_live(basic_context):
    """
    INTEGRATION: classify a realistic AWS invoice using real gemma4 via Ollama.
    Requires: Ollama running at localhost:11434 with gemma4:latest.
    Run with: pytest -m integration
    """
    from agent import classify_invoice

    result = await classify_invoice(SAMPLE_AWS_INVOICE, basic_context)

    # Vendor should be recognized
    assert "aws" in result.vendor_name.lower() or "amazon" in result.vendor_name.lower()
    # Amount should be in the right ballpark ($650–$660)
    assert 600.0 <= result.total_amount <= 720.0, f"Unexpected total: {result.total_amount}"
    # No anomalies for a known vendor
    unknown_anomalies = [a for a in result.anomalies if "unknown vendor" in a.lower()]
    assert len(unknown_anomalies) == 0, f"Unexpected anomaly: {unknown_anomalies}"
    # Should have reasonable confidence
    assert result.confidence >= 0.7, f"Low confidence: {result.confidence}"


@pytest.mark.integration
@pytest.mark.asyncio
async def test_classify_unknown_vendor_flags_anomaly(basic_context):
    """
    INTEGRATION: unknown vendor invoice should trigger an anomaly.
    """
    from agent import classify_invoice

    result = await classify_invoice(SAMPLE_UNKNOWN_VENDOR_INVOICE, basic_context)

    anomaly_text = " ".join(result.anomalies).lower()
    assert "unknown" in anomaly_text or "shadyconsulting" in anomaly_text.replace(" ", "").lower(), \
        f"Expected unknown-vendor anomaly, got: {result.anomalies}"
