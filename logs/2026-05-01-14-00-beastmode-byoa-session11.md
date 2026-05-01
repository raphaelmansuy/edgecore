# Session 11 — BYOA First-Class Citizens

## Actions
- Created `docs/18-byoa/01-byoa.md` (1002 lines): WHY, First Principles, 3 BYOA categories, CodingAgentDeployment CRD, AgentWorkspace CRD, per-agent profiles (Claude Code, Codex CLI, Copilot CLI, Pi, OpenClaw), Category 2 (Nous Hermes/vLLM), Category 3 (AgentProxyBinding), BYOA threat model, multi-agent orchestration, SOTA comparison, FAQ, Official Resources
- Updated `docs/04-agent-frameworks`: added BYOA cross-ref, BYOA section 14 with comparison matrix (Claude Code, Codex, Copilot CLI, Pi, Hermes), decision tree BYOA branches
- Updated `docs/12-agent-exposition`: added BYOA cross-ref, section 16 with CodingAgent headless exposition pattern and AgentExpositionBinding YAML
- Updated `docs/13-agent-catalog`: added BYOA cross-ref, section 18 with mandatory Kyverno admission flow + AgentCatalogEntry examples for Claude Code and Nous Hermes
- Updated `docs/03-architecture`: added BYOA cross-ref, CodingAgentDeployment and AgentWorkspace to CRD diagram, sections 3.7 and 3.8 with CRD specs, FAQ CRD count updated 16→18
- Updated `docs/15-local-dev`: added BYOA cross-ref, section 21 with `edgecore dev byoa` CLI and devcontainer integration
- Updated `docs/11-cli-tools`: added BYOA cross-ref, section 16 with CLI tool vs CLI coding agent architectural distinction diagram
- Updated `docs/README.md`: added doc 18 row, CodingAgentDeployment to architecture diagram, BYOA to decision tree, BYOA to key technology table, BYOA to status section

## Decisions
- Three BYOA categories: Category 1=CLI Coding Agents (CodingAgentDeployment), Category 2=Local LLM (ModelCatalogEntry+vLLM), Category 3=External API (AgentProxyBinding)
- All BYOA agents mandatory Kata+Firecracker MicroVM isolation — non-negotiable
- Credentials injected via ESO tmpfs env vars — never in image or workspace
- Per-session git branch isolation via AgentWorkspace CRD
- Catalog registration enforced by Kyverno admission webhook

## Next steps
- Implement CodingAgentDeployment controller in Kubebuilder (Phase 2 roadmap item)
- Add `edgecore dev byoa` sub-command to the CLI (Phase 2)
- Build canonical agent images for Claude Code, Codex CLI, Copilot CLI, Pi

## Lessons/insights
- CLI coding agents are NOT framework agents — they are complete agents that own their reasoning loop; they need CodingAgentDeployment, not AgentDeployment
- The BYOA pattern splits cleanly into 3 categories by integration surface: CLI binary, HTTP API, or external proxy
