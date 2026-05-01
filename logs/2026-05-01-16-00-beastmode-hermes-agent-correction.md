# Session 12 — Hermes Agent Correction (NousResearch/hermes-agent)

## Actions
- Fetched https://hermes-agent.nousresearch.com/ and https://github.com/NousResearch/hermes-agent
- Fetched architecture docs and ACP internals
- Corrected critical misclassification: Hermes Agent (application) moved from Category 2 → Category 1
- Updated doc 18 (01-byoa.md): taxonomy, P2, P5, WHY, Section 3.6 (new Hermes Agent profile), Section 3.5 (OpenClaw migration), Section 4 (Hermes 3 disambiguation), SOTA table, Official Resources
- Updated doc 04 (agent-frameworks): BYOA matrix — added Hermes Agent row, naming note
- Updated doc 13 (agent-catalog): added full AgentCatalogEntry for Hermes Agent (Category 1)

## Decisions
- Hermes Agent v0.12.0 (MIT, 127k stars) = autonomous agent application = Category 1 CodingAgentDeployment
- Hermes 3 (model weights, HuggingFace) = inference server = Category 2 ModelCatalogEntry
- OpenClaw = predecessor to Hermes Agent; `hermes claw migrate` is the migration path
- ACP (Hermes) = IDE integration protocol (VS Code/Zed/JetBrains), stdio/JSON-RPC; NOT the same as A2A
- Hermes Agent integration mode: API server via `hermes gateway --platform=api_server --port=8080 --yolo`
- `--yolo` flag safe inside Kata+Firecracker MicroVM

## Next steps
- No further structural changes needed; all docs consistent
- Future: add Hermes Agent's memory PVC size guidance to doc 07 (memory-and-state)
- Future: add Hermes Agent to doc 16 (evaluation) as supported agent for trajectory generation

## Lessons/insights
- Nous Research publishes TWO products sharing "Hermes" name: the model weights (Hermes 3) and the agent application (Hermes Agent). These are in completely different architectural categories.
- OpenClaw is NOT a separate competitor — it's the predecessor to Hermes Agent with a built-in migration command.
- Hermes Agent's ACP protocol is IDE-specific (stdio/JSON-RPC), completely distinct from A2A.
