# Task Log: SOTA Battle-Check Session 7

**Date**: 2026-05-01 11:23

## Actions
- Fixed 3x Kagent v0.7 → v0.9 in `docs/06-gateway-and-protocols/01-gateway-and-protocols.md` (intro text, version table, roadblocks table)
- Updated MCP version table in gateway doc from community shorthand "1.1" to date-based "2025-11-25" (consistent with the FAQ already rewritten in session 6)
- Updated SOTA audit table (`docs/00-sota-assessment/01-sota-assessment.md`): Kagent status ⚠️→✅, LangGraph status updated to reflect v1.1 fix, Summary paragraph rewritten to reflect all fixes complete
- Validated FAQ + Roadblocks quality in: docs/02, docs/05, docs/07, docs/09, docs/11, docs/12, docs/13 — all practitioner-grade, no changes needed
- Final clean-pass confirmed all prior session fixes intact: OPA/Rego (0 Cedar refs), 16 CRDs (0 "15 core CRD" refs), SPIFFE section in security doc (13 sections), TaskScope in arch canonical list

## Decisions
- SOTA table "Documented in EdgeCore" column now reflects current post-fix state (not the pre-audit baseline); this makes the SOTA doc a living current-state reference, not a historical snapshot
- Kagent graduation estimate updated to H1 2027 in gateway roadblocks (from H2 2026) to be realistic about CNCF Sandbox→Incubating timeline
- MCP version table: added "Streamable HTTP" as primary transport alongside SSE/stdio to reflect the 2025-11-25 transport model

## Next Steps
- Review `docs/03-architecture/01-architecture-overview.md` — check if the WASM/SpinToolRunner section needs updating given Phase 4 TaskScope addition
- Consider adding `MemoryStore` CRD (Phase 5) placeholder to canonical CRD list with explicit note it is not yet implemented

## Lessons/Insights
- SOTA doc version audit tables accumulate drift as individual docs are fixed; always update the SOTA summary row when fixing a version elsewhere
- A gateway doc's protocol version table is a user-facing quick reference and must be consistent with the FAQ that describes the same versions in prose
- All 17 topic docs confirmed to have both FAQ and Roadblocks sections (SOTA uses "FAQ" label, all others use "Frequently Asked Questions" — both valid)
