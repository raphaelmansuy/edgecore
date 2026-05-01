# Task Log: Framework Version Audit & SOTA Table Completion

**Date**: 2026-05-01 11:03  
**Session**: Fifth session (continuation from compacted session)

---

## Actions

- Updated Dapr row in SOTA table: v1.14 → v1.17.6 (stable), v1.18.0-rc.1 (in RC). Security note added (path traversal CVE in v1.15).
- Updated KEDA row in SOTA table: v2.15 → v2.19.0 (latest stable, Feb 2026). v2.20 expected May 2026.
- Updated Istio row in SOTA table: v1.24 → v1.29.2 (stable), v1.30.0-beta.0 in beta. 5 minor versions behind.
- Updated Kagent row in SOTA table: v0.7 → v0.9.0 (stable). Adds agent sandbox (bwrap), OIDC proxy auth, token-exchange, golang-migrate.
- Updated MCP row in SOTA table: corrected "v1.1" to reflect date-based versioning; latest stable `2025-11-25` (adds Tasks API, OIDC Discovery, incremental OAuth consent, icons metadata).
- Updated A2A row in SOTA table: confirmed v1.0.0 released 2026-03-12 from a2aproject/A2A (Linux Foundation). ✅ Accurate.
- Updated SOTA table summary line to reflect all confirmed version drifts.
- Updated docs/README.md Status section: May 2026 → July 2026; Kagent v0.7 → v0.9.0; MCP v1.1 → `2025-11-25`.
- Updated docs/README.md problem/solution table: KEDA v2.15→v2.15+, Kagent v0.7→v0.9+, Dapr v1.14→v1.14+ (minimum version notation).

## Decisions

- Infrastructure component versions in roadmap plan docs (Phase 1/2 install steps) left unchanged — they represent "minimum tested version" for those phases, not "latest available".
- MCP "v1.1" not changed in narrative docs — noted as community shorthand in SOTA table with clarification that MCP uses date-based versioning.
- A2A v1.0 confirmed correct and left unchanged.
- MemoryStore as "Phase 5 planned CRD" confirmed correct across all 5 references.
- AgentEvalJob as "Phase 3" confirmed correct in all references.

## Verified Versions (live GitHub/spec lookups, July 2026)

| Component | Docs Say | Actual Latest |
|-----------|----------|---------------|
| Dapr | v1.14 | v1.17.6 stable, v1.18.0-rc.1 in RC |
| KEDA | v2.15 | v2.19.0 stable (v2.20 due May 2026) |
| Istio | v1.24 | v1.29.2 stable, v1.30.0-beta.0 in beta |
| Kagent | v0.7 | v0.9.0 stable |
| MCP Protocol | "v1.1" | `2025-11-25` (date-based versioning) |
| A2A Protocol | v1.0 | v1.0.0 ✅ confirmed |
| LangGraph | v1.2 | v1.1.10 stable, v1.2.0a2 alpha ✅ on track |
| CrewAI | v1.14 | v1.14.4 ✅ accurate |

## Next Steps

- Consider opening "upgrade notes" section in roadmap for Phase 3 noting Dapr v1.17+, KEDA v2.19, Istio v1.29, Kagent v0.9 as recommended upgrade targets.
- Consider adding `2025-11-25` MCP spec features (Tasks API, OIDC Discovery) to gateway-and-protocols doc as forward-looking capability notes.

## Lessons/Insights

- Infrastructure dependencies (Dapr, KEDA, Istio) drift faster than framework versions; 4-5 minor version gaps accumulate over ~6 months. Using "v.X.Y+" minimum notation is cleaner than specific pinned versions in narrative docs.
- MCP uses date-based versioning; community shorthand "v1.1" is ambiguous and should be avoided in specs — prefer ISO date string (`2025-11-25`).
- A2A v1.0.0 (2026-03-12) is a real semver release with LF proto package rename as a breaking change.
