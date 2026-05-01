# Task Log — 2026-05-15 — Delegated Auth (Doc 14)

## Actions
- Fetched DPoP RFC 9449 full spec from ietf.org
- Read existing docs 08/12/13/README for cross-ref patterns
- Created `docs/14-delegated-auth/01-delegated-auth.md` (1174 lines, 18 sections)
- Added row 14 to `docs/README.md`
- Added cross-ref to doc 14 in docs 08, 12, 13

## Decisions
- Used Transaction Tokens draft-08 (March 2026) as primary multi-hop identity mechanism
- Applied DPoP RFC 9449 for key binding at every hop
- RFC 8693 Token Exchange as foundational standard
- RAR RFC 9396 for fine-grained `authorization_details` in tctx
- `Txn-Token` header (not Authorization) for inter-service propagation
- DelegatedCredential + TaskScope as EdgeCore CRDs for policy and audit

## Next Steps
- Implement TTS as Keycloak extension
- Add DPoP support to agent runtime SDK
- Add delegation metrics to Grafana dashboards

## Lessons/Insights
- Transaction Tokens draft-08 is the SOTA standard for multi-hop AI agent identity propagation as of May 2026
- DPoP solves the stolen token problem for delegated agent credentials
- Confused deputy prevention requires DelegatedCredential CRD tying SPIFFE ID to exact tool allowlist
