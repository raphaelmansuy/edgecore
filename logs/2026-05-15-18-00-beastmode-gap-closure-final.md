# Task Log — 2026-05-15-18-00 — SOTA Gap Closure: Official Resources + First Principles + HITL

## Actions
- Added `## Official Resources` section to all 18 docs (18/18 coverage confirmed with `grep -c` check)
  - Docs 00-11: completed in prior batch (session context)
  - Docs 12-17: completed this turn in a single `multi_replace_string_in_file` call
- Fixed critical version bug: LangGraph "High v2.x" → "High v1.1" in docs/04 comparison matrix
- Fixed LangGraph overview text: "At v1.2" → "At v1.1.10 stable (v1.2.0a2 alpha)" in docs/04 section 4.1
- Added `## 0. First Principles` (P1-P6 tables) to docs/03-architecture, docs/04-agent-frameworks, docs/09-observability, docs/16-evaluation, docs/17-multimodal
- Added `### 3.6 ApprovalRequest [Phase 2] — G3: HITL First-Class` to docs/03-architecture with full YAML CRD spec, ASCII flow diagram, SDK integration pattern, and cross-framework compatibility matrix (ADK/LangGraph/CrewAI/OpenAI)
- Validated DRY consistency: no Cedar/LangGraph/Kagent version regressions found

## Decisions
- Kept MANIFESTO "MCP v1" shorthand (philosophical doc; date-based versioning in technical docs is sufficient)
- Docs 05/06/07/08/10/11 have "Why" WHY sections serving as implicit first principles — no extra tables needed
- HITL section placed at 3.6 in architecture (consistent with roadmap cross-ref to "Architecture doc sec 3.6")

## Next Steps
- Monitor for any MCP 2025-11-25 spec errata
- Phase 2 implementation: ApprovalRequest controller + AgentEvalJob operator
- If new doc is added, template requires: WHY + First Principles table + cross-refs + Official Resources section

## Lessons/Insights
- Multi-replace on 6 files in one call is reliable and avoids merge conflicts between anchor-text dependent edits
- The LangGraph v2.x phantom version was in the comparison matrix (line 48) AND the overview text (line 264) — always check both the table and narrative for version references
