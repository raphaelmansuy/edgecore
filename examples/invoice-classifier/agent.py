"""
Invoice Classification Agent — PydanticAI + Ollama (gemma4:latest)

Business value: Automatically classifies vendor invoices, extracts line items,
flags potential anomalies (duplicate amounts, unusual vendors), and returns a
structured audit-ready result — replacing 10 minutes of manual review per invoice.

Model:   ollama:gemma4  (via Ollama OpenAI-compatible endpoint)
Backend: PydanticAI 1.89+

Environment variables:
  OLLAMA_BASE_URL   default: http://localhost:11434/v1
  OLLAMA_MODEL      default: gemma4:latest
"""

from __future__ import annotations

import os
from dataclasses import dataclass
from enum import Enum
from typing import Optional

from pydantic import BaseModel, Field
from pydantic_ai import Agent, RunContext
from pydantic_ai.models.ollama import OllamaModel
from pydantic_ai.providers.ollama import OllamaProvider


# ---------------------------------------------------------------------------
# Output schema
# ---------------------------------------------------------------------------

class InvoiceCategory(str, Enum):
    UTILITIES = "utilities"
    SOFTWARE = "software"
    HARDWARE = "hardware"
    PROFESSIONAL_SERVICES = "professional_services"
    TRAVEL = "travel"
    OFFICE_SUPPLIES = "office_supplies"
    MARKETING = "marketing"
    OTHER = "other"


class LineItem(BaseModel):
    description: str = Field(description="Item description")
    quantity: float = Field(description="Quantity (units)")
    unit_price: float = Field(description="Unit price in USD")
    total: float = Field(description="Line total in USD")


class InvoiceResult(BaseModel):
    vendor_name: str = Field(description="Name of the vendor/supplier")
    invoice_number: Optional[str] = Field(None, description="Invoice reference number if found")
    invoice_date: Optional[str] = Field(None, description="Invoice date (YYYY-MM-DD) if found")
    category: InvoiceCategory = Field(description="Primary expense category")
    total_amount: float = Field(description="Total invoice amount in USD")
    currency: str = Field(default="USD", description="Currency code")
    line_items: list[LineItem] = Field(default_factory=list, description="Extracted line items")
    anomalies: list[str] = Field(
        default_factory=list,
        description="Potential anomalies: duplicate amounts, unusual vendors, round numbers, etc.",
    )
    confidence: float = Field(
        ge=0.0, le=1.0,
        description="Model confidence in extraction accuracy (0–1)",
    )
    summary: str = Field(description="One-sentence human-readable summary for approvers")


# ---------------------------------------------------------------------------
# Dependencies
# ---------------------------------------------------------------------------

@dataclass
class InvoiceContext:
    """Injected context: known vendors list helps the model flag unknown vendors."""
    known_vendors: list[str]
    monthly_budget_usd: float = 50_000.0


# ---------------------------------------------------------------------------
# Agent definition
# ---------------------------------------------------------------------------

def _build_model() -> OllamaModel:
    base_url = os.getenv("OLLAMA_BASE_URL", "http://localhost:11434/v1")
    model_name = os.getenv("OLLAMA_MODEL", "gemma4:latest")
    return OllamaModel(model_name, provider=OllamaProvider(base_url=base_url))


invoice_agent = Agent(
    _build_model(),
    deps_type=InvoiceContext,
    output_type=InvoiceResult,
    instructions=(
        "You are a professional accounts-payable auditor. "
        "Given raw invoice text, extract structured information and flag anomalies. "
        "Be precise with amounts — prefer numbers exactly as stated. "
        "If a vendor is not in the known-vendors list, add an anomaly entry 'Unknown vendor: <name>'. "
        "If total_amount is a round number ≥ $5 000, add anomaly 'Round-number total may warrant extra scrutiny'. "
        "Return confidence between 0.8 and 1.0 only when you have high certainty."
    ),
)


@invoice_agent.instructions
async def inject_vendor_context(ctx: RunContext[InvoiceContext]) -> str:
    vendors = ", ".join(ctx.deps.known_vendors) if ctx.deps.known_vendors else "none on file"
    return (
        f"Known approved vendors: {vendors}. "
        f"Monthly budget cap: ${ctx.deps.monthly_budget_usd:,.0f}."
    )


# ---------------------------------------------------------------------------
# Public API
# ---------------------------------------------------------------------------

async def classify_invoice(text: str, ctx: InvoiceContext) -> InvoiceResult:
    """
    Classify a raw invoice text and return a structured InvoiceResult.

    Args:
        text: Raw invoice content (plain text, OCR output, or copy-pasted text).
        ctx:  InvoiceContext with known vendors and budget.

    Returns:
        InvoiceResult with category, line items, anomalies, and confidence.
    """
    result = await invoice_agent.run(text, deps=ctx)
    return result.output
