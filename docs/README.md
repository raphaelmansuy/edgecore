# EdgeCore Documentation

**EdgeCore** is an open-source, Kubernetes-native, framework-agnostic AI Agent Platform — the self-hosted equivalent of AWS Bedrock AgentCore or Google Gemini Enterprise Agent Platform.

> **New here?** Start with the [Manifesto](../MANIFESTO.md) — it explains why EdgeCore exists and what we're building together.
>
> **SOTA check?** See [SOTA Assessment](./00-sota-assessment/01-sota-assessment.md) for a brutal honest gap analysis vs Google ADK 2.0, OpenAI Agents SDK, and CrewAI as of May 2026.

---

## Quick Navigation

| # | Document | What It Covers |
|---|----------|----------------|
| ⭐ | [**Manifesto**](../MANIFESTO.md) | **Why EdgeCore exists. The community call to action. Apache 2 License.** |
| 🔍 **NEW** | [**SOTA Assessment**](./00-sota-assessment/01-sota-assessment.md) | **Brutal honest gap analysis vs May 2026 SOTA. 7 critical gaps. Action plan.** |
| 1 | [Why & Vision](./01-why-and-vision/01-why-and-vision.md) | First principles: why this platform needs to exist |
| 2 | [Problem Space](./02-problem-space/01-problem-space.md) | The 7 hard problems and key roadblocks |
| 3 | [Architecture Overview](./03-architecture/01-architecture-overview.md) | 7-layer system design, CRDs, LLM Gateway, data flows |
| 4 | [Agent Frameworks](./04-agent-frameworks/01-agent-frameworks.md) | ADK 2.0 Beta, LangGraph, CrewAI, Strands, Hermes, AutoGen, OpenAI Agents SDK v0.14.8 |
| 5 | [Compute Plane](./05-compute-plane/01-compute-plane.md) | Kata+Firecracker MicroVMs, KEDA scale-to-zero, Ambient mode, WASM |
| 6 | [Gateway & Protocols](./06-gateway-and-protocols/01-gateway-and-protocols.md) | MCP, A2A, Kagent gateway, CLI-as-MCP |
| 7 | [Memory & State](./07-memory-and-state/01-memory-and-state.md) | Three-tier state, Dapr, JuiceFS, pgvector, Context Compression, Artifacts API |
| 8 | [Security & Identity](./08-security-and-identity/01-security-and-identity.md) | Four-layer security pyramid, Keycloak, OPA, CLI sandbox |
| 9 | [Observability](./09-observability/01-observability.md) | LGTM stack, agent tracing, evaluation pipeline, quality gating |
| 10 | [Roadmap](./10-roadmap/01-roadmap.md) | Six delivery phases, SOTA gap closure plan, MVP definition |
| 11 | [CLI Tools](./11-cli-tools/01-cli-tools.md) | CLI tools as first-class citizens: CRDs, credential injection, sandboxing |
| 12 | [Agent Exposition](./12-agent-exposition/01-agent-exposition.md) | Surfacing agents to OpenWebUI, developer APIs, identity governance, multi-tenant routing |
| 13 | [Agent Catalog](./13-agent-catalog/01-agent-catalog.md) | Governance and discovery: AgentCatalogEntry CRD, skill-based semantic search, dependency graph, lifecycle management |
| 14 | [Delegated Authentication](./14-delegated-auth/01-delegated-auth.md) | Short-lived delegated credentials for agent-on-behalf-of-user: RFC 8693 Token Exchange, Transaction Tokens (draft-08), DPoP key binding, task-scoped delegation, confused deputy prevention |
| 15 | [Local Development](./15-local-dev/01-local-dev.md) | Top-class developer experience: OrbStack+K3S on macOS, K3S on Linux, three dev tiers, DevRuntimeClass, Tilt hot-reload (<5s), `edgecore dev` CLI, dev identity tokens, local observability (Jaeger+Prometheus), single-command bootstrap |
| 🆕 16 | [**Evaluation Framework**](./16-evaluation/01-evaluation.md) | **AgentEvalJob CRD, LLM-as-judge, evals-as-CI, golden datasets, quality gating, Braintrust/Phoenix/PromptFoo integration** |
| 🆕 17 | [**Multi-modal Agents**](./17-multimodal/01-multimodal.md) | **Voice (STT/LLM/TTS pipeline), vision (image analysis), Gemini Live API, OpenAI Realtime, WebSocket routing, local/offline options** |
| 🆕 18 | [**Bring Your Own Agent (BYOA)**](./18-byoa/01-byoa.md) | **First-class support for Claude Code, OpenAI Codex CLI, GitHub Copilot CLI, Pi (pi.dev), OpenClaw, Nous Hermes (vLLM). CodingAgentDeployment CRD, AgentWorkspace CRD, three BYOA integration modes, security model, multi-agent orchestration** |
| ▶ 19 | [**Tutorials**](../tutorial/README.md) | **Step-by-step local stack usage: bootstrap, first agent, governance, and operations** |

---

## Architecture Summary

```
EdgeCore Platform — 7-Layer Architecture (Updated May 2026)

External World (Users, Other AI Systems, Event Sources)
    |
    v
[Layer 1: Ingress]
    Istio Gateway + JWT validation
    mTLS termination
    |
    v
[Layer 2: Control Plane]
    EdgeCore Operator (Kubebuilder v4.4)
    AgentDeployment / AgentSession / AgentPolicy CRDs
    AmbientAgentTrigger CRD [Phase 2]
    AgentEvalJob CRD [Phase 3]
    CodingAgentDeployment CRD [Phase 5]
    AgentWorkspace CRD [Phase 5]
    Kagent MCP+A2A Gateway
    Keycloak Identity Provider
    |
    v
[Layer 3: Compute Plane]
    Kata Containers + Firecracker MicroVMs
    One kernel per agent (hardware isolation)
    KEDA scale-to-zero autoscaling
    Ambient mode (event-driven, no HTTP listener) [Phase 2]
    |
    v
[Layer 4: Agent Container]
    Any framework: ADK 2.0 / LangGraph / CrewAI / Strands / Custom
    Minimal contract: GET /health + OTEL export
    Dapr sidecar for state + pub/sub
    |
    v
[Layer 5: Service Mesh]
    Istio mTLS between all services
    OPA policy enforcement on all tool calls
    |
    v
[Layer 6: LLM Gateway]  [Phase 2]
    LiteLLM Proxy (100+ providers)
    ModelCatalogEntry CRD
    Cost tracking / rate limiting / fallback
    |
    v
[Layer 7: Platform Services]
    State: Dapr + Redis / PostgreSQL
    Files: JuiceFS + MinIO
    Memory: pgvector + Artifacts API
    Secrets: External Secrets Operator + Vault
    Observability: OTel + LGTM stack + AgentEvalJob
    Eval: Braintrust / Phoenix / PromptFoo [Phase 3]
```

---

## Design Principles

1. **Framework Agnosticism** — Any agent, any language. Contract is minimal.
2. **Defense in Depth** — 4-layer security: MicroVM → mTLS → OPA → Guardrails.
3. **Observable by Default** — Every LLM call and tool call traced with OpenTelemetry.
4. **DRY Infrastructure** — Tools, secrets, policies registered once, used by all agents.
5. **SOLID Architecture** — CRDs with single responsibility, open for extension.
6. **Quality by Default** — Evaluation is built into deployment, not bolted on.

---

## Key Technology Choices

| Problem | Solution | Why |
|---------|----------|-----|
| Agent isolation | Kata Containers + Firecracker | Hardware VM boundary, OCI-compatible |
| Scale-to-zero | KEDA v2.15+ | Event-driven, 0 replicas when idle |
| Ambient/event agents | AmbientAgentTrigger + KEDA | Event-driven without HTTP listener |
| Tool governance | Kagent v0.9+ | MCP + A2A + K8s RBAC in one |
| LLM routing + cost | LiteLLM Proxy v1.72 [P2] | 100+ providers, rate limiting, cost tracking |
| App state | Dapr v1.14+ | Backend-agnostic state and pub/sub |
| File-based state | JuiceFS + MinIO | POSIX filesystem over object storage |
| Agent identity | Keycloak v26.1 | Short-lived JWTs, OIDC standard |
| Tool authorization | OPA + Rego | Declarative, auditable policies |
| Observability | OTel + LGTM | Agent-aware tracing and evaluation |
| Quality gating | AgentEvalJob CRD [P3] | LLM-as-judge, evals-as-CI |
| Voice agents | Deepgram + OpenAI TTS [P3] | STT/LLM/TTS pipeline, low latency |
| BYOA coding agents | CodingAgentDeployment + AgentWorkspace [P5] | Claude Code, Codex, Copilot CLI, Pi inside MicroVMs |

---

## Start Here Decision Tree

```
What do you need?
|
+-- Understand WHY this platform exists
|   --> 01-why-and-vision
|
+-- Understand WHAT problems it solves
|   --> 02-problem-space
|
+-- Understand HOW it is designed
|   --> 03-architecture-overview
|
+-- Integrate a specific agent framework
|   --> 04-agent-frameworks
|
+-- Understand compute/isolation model
|   --> 05-compute-plane
|
+-- Understand tool access model
|   --> 06-gateway-and-protocols
|
+-- Understand state management
|   --> 07-memory-and-state
|
+-- Understand security model
|   --> 08-security-and-identity
|
+-- Set up monitoring and evaluation
|   --> 09-observability
|
+-- Plan your deployment phases
|   --> 10-roadmap
|
+-- Use Claude Code / Codex / Copilot / Pi as platform agents
    --> 18-byoa
```

---

## Documentation Test Gate

Run the docs contract validator after changing `docs/` or `technical/`:

```bash
scripts/validate-docs.py
```

It checks required documents, relative links, heading anchors, SOTA gap traceability, phase ownership, and ASCII diagrams in the technical specs.

---

## Source Material Placeholders

The `raw_doc/` files are reserved for imported source notes. They are currently empty in this repository, so the authoritative material is the curated `docs/` and `technical/` tree.

---

## Status (May 2026)

Documentation is complete for the target architecture and phase plan. Runtime implementation is not present in this repository yet; see the phase checklists in [technical/](../technical/README.md) for executable work items and verification gates.

Platform design is SOTA as of May 2026, incorporating:
- A2A v1.0 (Linux Foundation, stable — released 2026-03-12)
- MCP spec `2025-11-25` (Linux Foundation; community shorthand "v1.1" ≈ `2025-06-18` spec)
- Google ADK v2.0 Beta / v1.0 GA (Python / TypeScript, Go, Java — A2A-native)
- Kagent v0.9.0 (CNCF Sandbox, MCP+A2A gateway — adds agent sandbox, OIDC proxy auth, token-exchange)
- AWS Strands Agents SDK (open-source agent harness)
- BYOA: Claude Code, OpenAI Codex CLI, GitHub Copilot CLI, Pi (pi.dev), Hermes Agent, OpenClaw, and self-hosted model backends as first-class platform citizens (doc 18)
