# Session 13 — OpenClaw Correction + Hermes LLM Removal

## Actions
- Fetched https://openclaw.ai/ and https://docs.openclaw.ai/getting-started to get real product facts
- Rewrote doc 18 §3.5: OpenClaw is an ACTIVE, INDEPENDENT product (MIT, Node.js, @steipete / OpenAI-backed) — not legacy or related to Hermes Agent
- Removed doc 18 §4 (Category 2: Self-Hosted LLM Model Weights — Hermes 3 and others) entirely
- Renumbered doc 18 sections 5→4, 6→5, 7→6, 8→7, 9→8, 10→9; fixed subsection 5.1→4.1
- Updated BYOA taxonomy ASCII: removed "OpenClaw (legacy)" → "OpenClaw", removed "Hermes 3 (vLLM)" from Category 2 box
- Updated doc 18 P5: removed Hermes 3 specific reference; made it generic (Llama, Mistral, Qwen)
- Updated doc 18 SOTA table: replaced "Self-hosted LLM (Hermes 3, Llama)" → "Self-hosted LLM (Llama, Mistral, Qwen)"; added OpenClaw row
- Updated doc 18 FAQ: replaced Hermes 3 LLM FAQ with generic local LLM FAQ
- Updated doc 18 Official Resources: removed Hermes 3 model/vLLM/report rows; added OpenClaw + ClawHub rows
- Updated doc 04 BYOA matrix: removed "OpenClaw (legacy)" and "Hermes 3 (model weights)" rows; added proper OpenClaw daemon row
- Updated doc 04 naming note to not reference §4 (now gone)
- Removed doc 13 hermes-3-8b-model AgentCatalogEntry; added full OpenClaw AgentCatalogEntry

## Decisions
- OpenClaw by @steipete is a completely separate product from NousResearch/Hermes Agent — they are independent projects
- OpenClaw = personal AI assistant daemon (MIT, Node.js, port 18789, messaging gateway)
- OpenClaw is Category 1 (agent daemon), NOT deprecated; actively maintained with OpenAI/GitHub/NVIDIA/Vercel backing
- hermes claw migrate imports ~/.openclaw config into Hermes Agent — OpenClaw is NOT superseded, just an alternative
- Hermes 3 LLM model weights are removed per user request; disambiguation note kept briefly in taxonomy
- Section numbering corrected: Category 2 removed → everything after renumbered

## Next steps
- doc 18 final line count: 1200 lines
- Doc 07 (memory-and-state): could add OpenClaw persistent memory PVC guidance
- Doc 15 (local-dev): could update BYOA dev workflow for OpenClaw daemon mode

## Lessons/insights
- OpenClaw (openclaw.ai) and Hermes Agent (hermes-agent.nousresearch.com) are distinct, active products from different organizations
- OpenClaw is a "personal AI OS" / daemon that orchestrates other agents; Hermes Agent is an autonomous coding agent
- The `hermes claw migrate` command only imports config FROM ~/.openclaw, not a product supersession
