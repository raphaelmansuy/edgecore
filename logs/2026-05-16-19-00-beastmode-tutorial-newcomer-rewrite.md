# Task Log — 2026-05-16-19-00 — Tutorial Newcomer Rewrite

## Actions
- Rewrote tutorial 01 (Bootstrap): full newcomer-friendly rewrite with WHY, Key Concepts (Kubernetes/CRD/Operator analogies), numbered steps, service purpose table, troubleshooting with exact error names, FAQ
- Rewrote tutorial 02 (First Agent): WHY in human terms (deploy → operator acts → verified → governed), explained Pod/Deployment/Service/AgentDeployment/eval/catalog in plain language before commands
- Rewrote tutorial 03 (Governance): WHY as "running ≠ governed", added Key Concepts for HITL/CLIToolRegistry/AgentAccessPolicy/AgentExpositionBinding/AgentAPIKey/Token Exchange before any commands
- Rewrote tutorial 04 (Operations): WHY as practical operator questions, Key Concepts for reconcile/health score/PVC/OTel, step-by-step with live reconcile demo, BusyBox persistence proof
- Updated tutorial README: added Foundation + Advanced topics tables, full learning path, "Before You Start" prerequisites, Key Concepts glossary table
- Updated tutorials 05-08: renamed to "Tutorial N — ..." format, added Key Concepts (Plain English) section to each, renumbered all sections to avoid duplicates introduced by insertion
- Removed all duplicate old-content appendages from files (caused by replace_string_in_file only replacing first line of header)

## Decisions
- Key Concepts section placed after WHY (section 2) in all tutorials — user understands motivation before learning vocabulary
- Used plain analogies: Kubernetes = OS for containers, CRD = teach K8s new vocabulary, Operator = the brain, PVC = a hard drive that outlives containers
- Advanced tutorials (05-08) kept their original content but gained new title prefix and Key Concepts section

## Next Steps
- Create tutorial/09-security/01-advanced-security-tutorial.md (DPoP, Keycloak, OPA in practice)
- Create tutorial/10-cli-tools/01-cli-tools-tutorial.md (CLIToolRegistry, pipelines, composable tools)

## Lessons/Insights
- When replace_string_in_file is used to replace only the first heading line, the old content remains appended after the new content; always verify with grep and truncate if needed
