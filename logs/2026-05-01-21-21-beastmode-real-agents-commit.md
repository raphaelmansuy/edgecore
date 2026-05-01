# Task Log — 2026-05-01-21-21 — Real Agent Examples + Tutorial Updates

## Actions
- Updated tutorial/02-first-agent: added Section 12 with PydanticAI invoice-classifier walkthrough (code, tests, deploy steps)
- Updated tutorial/05-multi-agent: added Section 12 with Google ADK order-router multi-agent walkthrough
- Updated tutorial/07-evaluation: added Section 13 with pytest-to-AgentEvalJob integration guide
- Created tutorial/09-security/01-advanced-security-tutorial.md (four-layer security: Kata MicroVM + Istio mTLS + OPA Rego + ContentPolicy)
- Created tutorial/10-cli-tools/01-cli-tools-tutorial.md (CLIToolRegistry, CLIToolBinding, AmbientAgentTrigger)
- Updated tutorial/README.md: added tutorials 09-10 to learning path, added examples table with quick-start commands
- Committed all changes: commit 910bb25

## Decisions
- Tutorials 09 and 10 follow the same newcomer-friendly pattern (WHY section, Key Concepts table, numbered steps, FAQ)
- Tutorial 02 and 05 additions were appended as new sections (no renumbering of existing sections)
- Tutorial 07 addition shows pytest integration as a companion to CRD-based AgentEvalJob

## Next Steps
- Run integration tests for both examples to verify continued correctness: `pytest -m integration`
- Consider adding tutorial/09-security OPA policy unit tests using `opa test`
- Consider adding a tutorial/11 for multimodal agents

## Lessons/Insights
- Appending new sections to existing tutorials (rather than inserting/renumbering) avoids breaking cross-references
- README examples table with quick-start commands is the highest-value addition for developer onboarding
