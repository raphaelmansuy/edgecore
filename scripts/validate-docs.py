#!/usr/bin/env python3
"""Validate documentation invariants for EdgeCore.

The repository is currently documentation-first: the phase plans are the
implementation contract. These checks keep that contract executable by catching
broken links, stale status claims, and phase drift before readers treat a target
architecture as shipped runtime code.
"""

from __future__ import annotations

import argparse
import re
import sys
from dataclasses import dataclass
from pathlib import Path


ROOT = Path(__file__).resolve().parents[1]


REQUIRED_DOCS = [
    "MANIFESTO.md",
    "docs/README.md",
    "docs/00-sota-assessment/01-sota-assessment.md",
    "docs/01-why-and-vision/01-why-and-vision.md",
    "docs/02-problem-space/01-problem-space.md",
    "docs/03-architecture/01-architecture-overview.md",
    "docs/04-agent-frameworks/01-agent-frameworks.md",
    "docs/05-compute-plane/01-compute-plane.md",
    "docs/06-gateway-and-protocols/01-gateway-and-protocols.md",
    "docs/07-memory-and-state/01-memory-and-state.md",
    "docs/08-security-and-identity/01-security-and-identity.md",
    "docs/09-observability/01-observability.md",
    "docs/10-roadmap/01-roadmap.md",
    "docs/11-cli-tools/01-cli-tools.md",
    "docs/12-agent-exposition/01-agent-exposition.md",
    "docs/13-agent-catalog/01-agent-catalog.md",
    "docs/14-delegated-auth/01-delegated-auth.md",
    "docs/15-local-dev/01-local-dev.md",
    "docs/16-evaluation/01-evaluation.md",
    "docs/17-multimodal/01-multimodal.md",
    "docs/18-byoa/01-byoa.md",
    "technical/README.md",
    "technical/00-why-first-principles.md",
    "technical/01-phase-1-core-operator.md",
    "technical/02-phase-2-state-parity.md",
    "technical/03-phase-3-gateway-quality.md",
    "technical/04-phase-4-identity.md",
    "technical/05-phase-5-scale-state.md",
    "technical/06-phase-6-observability.md",
    "technical/07-sota-coverage-matrix.md",
]


CANONICAL_GAPS = {
    "G1": ("Ambient", "Phase 2", "technical/02-phase-2-state-parity.md"),
    "G2": ("LLM Gateway", "Phase 2", "technical/02-phase-2-state-parity.md"),
    "G3": ("Human-in-the-Loop", "Phase 2", "technical/02-phase-2-state-parity.md"),
    "G4": ("Context", "Phase 2", "technical/02-phase-2-state-parity.md"),
    "G5": ("Evaluation", "Phase 3", "technical/03-phase-3-gateway-quality.md"),
    "G6": ("Multi-modal", "Phase 3", "technical/03-phase-3-gateway-quality.md"),
    "G7": ("WASM", "Phase 4", "technical/04-phase-4-identity.md"),
}


FORBIDDEN_STATUS_CLAIMS = [
    # WHY: This tree has no operator/chart/runtime implementation, so these
    # phrases would mislead users into trying commands that cannot exist yet.
    "Core operator, Kata+KEDA integration, and Kagent MCP gateway are implemented",
    "helm install edgecore` chart is available",
    "Platform design is SOTA as of July 2026",
    "Status (July 2026)",
]


PHASE_DRIFT_PATTERNS = [
    # WHY: Phase ownership controls CRD immutability. If a CRD moves phases in
    # prose without updating the phase docs, implementers create incompatible
    # schemas in the wrong release.
    (re.compile(r"CodingAgentDeployment[^\n]{0,80}\[?P2\]?"), "CodingAgentDeployment belongs to Phase 5"),
    (re.compile(r"AgentWorkspace[^\n]{0,80}\[?P2\]?"), "AgentWorkspace belongs to Phase 5"),
    (re.compile(r"CodingAgentDeployment \(Phase 2"), "CodingAgentDeployment belongs to Phase 5"),
    (re.compile(r"AgentWorkspace \(Phase 2"), "AgentWorkspace belongs to Phase 5"),
    (re.compile(r"WASM / Spin Runtime \[Phase 3\]"), "WASM/Spin belongs to Phase 4"),
    (re.compile(r"Phase 3 WASM Strategy"), "WASM/Spin belongs to Phase 4"),
    (re.compile(r"WASM/Spin integration is Phase 3"), "WASM/Spin belongs to Phase 4"),
]


MARKDOWN_LINK = re.compile(r"(?<!!)\[[^\]]+\]\(([^)]+)\)")
HEADING = re.compile(r"^(#{1,6})\s+(.+?)\s*$", re.MULTILINE)


@dataclass
class Finding:
    path: Path
    message: str

    def format(self) -> str:
        return f"{self.path.relative_to(ROOT)}: {self.message}"


def slugify_heading(text: str) -> str:
    """GitHub-style anchor slug, close enough for local docs link checks."""

    text = re.sub(r"<[^>]+>", "", text)
    text = re.sub(r"`([^`]+)`", r"\1", text)
    text = text.strip().lower()
    text = re.sub(r"[^\w\s-]", "", text)
    text = re.sub(r"\s+", "-", text)
    return text


def markdown_files() -> list[Path]:
    return sorted(
        p
        for base in ("docs", "technical")
        for p in (ROOT / base).rglob("*.md")
    ) + [ROOT / "MANIFESTO.md"]


def read(path: Path) -> str:
    return path.read_text(encoding="utf-8")


def check_required_files(findings: list[Finding]) -> None:
    for rel in REQUIRED_DOCS:
        path = ROOT / rel
        if not path.is_file():
            findings.append(Finding(path, "required documentation file is missing"))


def check_relative_links(findings: list[Finding]) -> None:
    anchor_cache: dict[Path, set[str]] = {}

    def anchors_for(path: Path) -> set[str]:
        if path not in anchor_cache:
            text = read(path)
            anchors = {slugify_heading(match.group(2)) for match in HEADING.finditer(text)}
            anchor_cache[path] = anchors
        return anchor_cache[path]

    for path in markdown_files():
        text = read(path)
        for match in MARKDOWN_LINK.finditer(text):
            target = match.group(1).strip()
            if target.startswith(("http://", "https://", "mailto:", "#")):
                continue
            if "://" in target:
                continue

            # WHY: Markdown links often include anchors. Resolve the file first,
            # then validate the anchor so renamed headings fail fast.
            target_file, _, anchor = target.partition("#")
            if not target_file:
                continue

            target_path = (path.parent / target_file).resolve()
            if not target_path.exists():
                findings.append(Finding(path, f"broken link target: {target}"))
                continue
            if anchor and target_path.suffix == ".md":
                if anchor not in anchors_for(target_path):
                    findings.append(Finding(path, f"broken link anchor: {target}"))


def check_technical_diagrams(findings: list[Finding]) -> None:
    for path in sorted((ROOT / "technical").glob("*.md")):
        text = read(path)
        has_code_fence = "```" in text
        has_ascii_lines = bool(re.search(r"(^|\n)[+|].{10,}[+|]", text))
        if not (has_code_fence and has_ascii_lines):
            findings.append(Finding(path, "technical docs must include at least one ASCII diagram"))


def check_gap_traceability(findings: list[Finding]) -> None:
    sota = read(ROOT / "docs/00-sota-assessment/01-sota-assessment.md")
    matrix = read(ROOT / "technical/07-sota-coverage-matrix.md")

    for gap, (keyword, phase, technical_doc) in CANONICAL_GAPS.items():
        for path, text in [
            (ROOT / "docs/00-sota-assessment/01-sota-assessment.md", sota),
            (ROOT / "technical/07-sota-coverage-matrix.md", matrix),
            (ROOT / technical_doc, read(ROOT / technical_doc)),
        ]:
            if gap not in text:
                findings.append(Finding(path, f"{gap} is missing from its canonical trace"))
            if keyword.lower() not in text.lower():
                findings.append(Finding(path, f"{gap} keyword '{keyword}' is missing"))
        if phase not in matrix:
            findings.append(Finding(ROOT / "technical/07-sota-coverage-matrix.md", f"{gap} phase owner {phase} missing"))


def check_status_and_phase_drift(findings: list[Finding]) -> None:
    for path in markdown_files():
        text = read(path)
        for phrase in FORBIDDEN_STATUS_CLAIMS:
            if phrase in text:
                findings.append(Finding(path, f"forbidden stale status claim: {phrase}"))
        for pattern, message in PHASE_DRIFT_PATTERNS:
            if pattern.search(text):
                findings.append(Finding(path, message))


def run() -> int:
    findings: list[Finding] = []
    check_required_files(findings)
    check_relative_links(findings)
    check_technical_diagrams(findings)
    check_gap_traceability(findings)
    check_status_and_phase_drift(findings)

    if findings:
        print("Documentation validation failed:")
        for finding in findings:
            print(f"  - {finding.format()}")
        return 1

    print("Documentation validation passed.")
    return 0


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.parse_args()
    return run()


if __name__ == "__main__":
    sys.exit(main())
