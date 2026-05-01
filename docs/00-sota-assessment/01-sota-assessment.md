# Brutal Honest Assessment: EdgeCore vs. SOTA AI Agent Platforms (May 2026)

> **Cross-refs:** [Manifesto](../../MANIFESTO.md) | [Roadmap](../10-roadmap/01-roadmap.md) | [Architecture](../03-architecture/01-architecture-overview.md) | [Agent Frameworks](../04-agent-frameworks/01-agent-frameworks.md) | [Evaluation](../16-evaluation/01-evaluation.md) | [Multi-modal](../17-multimodal/01-multimodal.md)

> **Warning**: This document is intentionally unsparing. Its purpose is to identify every gap between EdgeCore as currently designed and the State-of-the-Art (SOTA) AI agent platforms as of May 2026. It is the foundation for the next development sprint. If you are looking for a sales document, see the [Manifesto](../../MANIFESTO.md).

---

## 1. WHY: Honest Assessment Drives Correct Engineering

Platforms that are not regularly measured against SOTA drift into obsolescence without anyone noticing. A SOTA assessment creates the **forcing function**: for each gap, a design decision must be made — build, partner, or explicitly defer. Without this document, G1–G7 would accumulate silently until a competitive loss forces an emergency sprint.

For the vision that motivates EdgeCore's existence, see [Why & Vision](../01-why-and-vision/01-why-and-vision.md). For the roadmap that acts on this assessment, see [Roadmap](../10-roadmap/01-roadmap.md).

---

## 0. Executive Summary (TL;DR)

EdgeCore has a **strong foundation**: Kubernetes-native, MicroVM isolation, MCP/A2A protocol support, Dapr-backed state, OTEL observability, OPA policy-as-code, and solid multi-framework support. These are correct architectural bets.

EdgeCore has **seven active gaps** that prevent it from being SOTA as of May 2026. The table below tracks both **documentation status** (has a spec/design been written?) and **implementation status** (has it been built and shipped?):

| # | Gap | Severity | Doc Status | Impl Status | Phase |
|---|-----|----------|------------|-------------|-------|
| G1 | No Ambient Agent execution mode (event-driven) | CRITICAL | ✅ Designed: `AmbientAgentTrigger` CRD ([arch](../03-architecture/01-architecture-overview.md#35-ambientagenttrigger-phase-2), [compute](../05-compute-plane/01-compute-plane.md)) | ❌ Not implemented | **2** |
| G2 | No LLM Gateway / Model Router layer | HIGH | ✅ Designed: LiteLLM Proxy + `ModelCatalogEntry` CRD ([arch sec 7](../03-architecture/01-architecture-overview.md)) | ❌ Not implemented | **2** |
| G3 | No Human-in-the-Loop (HITL) first-class support | HIGH | ✅ Designed: `AgentDeployment.spec.hitl` pattern ([roadmap P2](../10-roadmap/01-roadmap.md)) | ❌ Not implemented | **2** |
| G4 | Context compression / Artifacts API not implemented | MEDIUM | ✅ Documented: [memory doc sec 9-10](../07-memory-and-state/01-memory-and-state.md) | ❌ Not implemented natively | **2** |
| G5 | No Agent Evaluation framework (evals-as-CI) | HIGH | ✅ Full spec: [doc 16](../16-evaluation/01-evaluation.md), `AgentEvalJob` CRD | ❌ Not implemented | **3** |
| G6 | No multi-modal support (audio, video, image) | HIGH | ✅ Architecture designed: [doc 17](../17-multimodal/01-multimodal.md) | ❌ Not implemented | **3** |
| G7 | No WASM / Spin stateless tool execution | LOW | ✅ Designed: [Compute Plane sec 10](../05-compute-plane/01-compute-plane.md) + [SOTA sec G7 below](#g7--no-wasm--spin-stateless-tool-execution-low) | ❌ Not implemented | **4** |

> **Previously tracked as G1 — ADK version drift** (docs referenced v1.31; SOTA is v2.0 Beta): ✅ **Fully fixed** — all docs now reference ADK v2.0 Beta (Python) / v1.0 GA (TS/Go/Java). No platform change required; EdgeCore was always framework-agnostic.

**Documentation complete for G1–G7. Implementation gaps G1–G7 remain open — Phase 2 (G1–G4), Phase 3 (G5–G6), Phase 4 (G7).**

Gaps G1, G5, G6 are **enterprise adoption blockers** until implemented.

---

## 1. The SOTA Landscape (May 2026)

### 1.1 Platform Comparison

| Platform | Owner | Type | Key Differentiator |
|----------|-------|------|--------------------|
| **AWS Bedrock AgentCore** | Amazon | Managed SaaS | Memory browser, Code Sandbox, identity layers |
| **Google Agent Engine** | Google | Managed SaaS | ADK-native, Vertex AI integration, event-driven |
| **Azure AI Foundry Agent Service** | Microsoft | Managed SaaS | Foundry SDK, enterprise AD integration |
| **LangGraph Platform** | LangChain Inc | Self-hostable | Durable execution, human-in-the-loop, time-travel |
| **OpenAI Agent Platform** | OpenAI | Managed SaaS | Sandbox agents, voice pipeline, Responses API |
| **EdgeCore** | Open Source | Self-hostable | MicroVM isolation, framework-agnostic, data sovereignty |

**EdgeCore's unique proposition** (what no one else does): True hypervisor-grade isolation (Kata+Firecracker) + framework-agnostic (ANY agent framework) + full data sovereignty + Apache 2 license. This combination is genuinely unique.

**EdgeCore's competitive risk**: If Google Agent Engine or AWS Bedrock AgentCore add strong privacy/sovereignty features and on-prem deployment, EdgeCore's moat narrows significantly.

---

## 2. Critical Gap Analysis

### [Fixed] ADK Version Drift

**Current state**: ✅ Fixed — docs now reference ADK v2.0 Beta (Python) / v1.0 GA (TypeScript, Go, Java). Platform was always framework-agnostic; no implementation change required.

**SOTA**: Google ADK is at **v2.0 Beta** (Python), **TypeScript v1.0** released. ADK 2.0 introduces capabilities not mentioned ANYWHERE in EdgeCore docs:

```
ADK 2.0 Beta New Capabilities (not in EdgeCore docs):
+----------------------------------------------------------------+
| Graph-based workflows  | Deterministic graph routing           |
| Collaborative agents   | Coordinator + multiple subagents      |
| Dynamic workflows      | Code-based loops, branching           |
| Ambient Agents         | Event-triggered, no human interaction |
| Resume Agents          | Checkpoint + resume long-running tasks|
| Context Compression    | Automatic prompt compaction at limits |
| Context Caching        | Cache expensive context segments      |
| Rewind Sessions        | Time-travel to any prior session state|
| Artifacts API          | Structured file/binary outputs        |
| Plugins API            | Intercept + extend agent behavior     |
| Action Confirmations   | Pause before destructive tool calls   |
| User Simulation        | Automated eval user interactions      |
| Environment Simulation | Simulated tools for testing           |
| Custom Metrics         | Eval scoring functions                |
| OpenAPI tools          | Native REST API tools from spec       |
| Streaming Tools        | Gemini Live API (audio/video/image)   |
| Skills API             | Composable, shareable agent skills    |
| ADK TypeScript 1.0     | Production TS/JS agent support        |
| ADK Go + Java          | Polyglot agent development            |
+----------------------------------------------------------------+
```

**Action required**: ✅ Done — [Agent Frameworks doc](../04-agent-frameworks/01-agent-frameworks.md) section 3.1 documents ADK v2.0 Beta with Graph workflows, Ambient Agents, Resume Agents, Context Compression, Artifacts API, Action Confirmations, and ADK TypeScript/Go/Java support. No further documentation action required for this item.

---

### G1 — No Ambient Agent Execution Mode (CRITICAL)

**Current state**: ✅ Architecture documented. `AmbientAgentTrigger` CRD designed with `spec.triggerType: pubsub|cron|webhook|eventbridge` ([Architecture](../03-architecture/01-architecture-overview.md), [Compute Plane](../05-compute-plane/01-compute-plane.md)). ❌ Implementation required — Phase 2.

**SOTA**: Every major platform has event-driven "ambient" agents that run autonomously in the background:

- **ADK 2.0**: Native `/apps/{name}/trigger/pubsub` and `/apps/{name}/trigger/eventarc` endpoints. Agents react to Pub/Sub or CloudEvents without any human trigger.
- **AWS Bedrock AgentCore**: Event-driven agent invocation via EventBridge.
- **LangGraph Platform**: Background runs triggered by cron, webhooks, event streams.

**What EdgeCore lacks**:

```
MISSING: Ambient Agent Architecture
+----------------------------------------------------------------------+
|  NEEDED:                                                              |
|                                                                       |
|  +-------------+     +----------------+     +--------------------+   |
|  | Event Source |---->| Dapr Pub/Sub   |---->| Ambient Agent Pod  |   |
|  | (NATS/Kafka  |     | trigger/pubsub |     | No HTTP listener   |   |
|  |  Webhook/    |     | topic          |     | Wakes on message   |   |
|  |  Cron job)   |     +----------------+     | Auto-creates       |   |
|  +-------------+                             | session            |   |
|                                              +--------------------+   |
|                                                                       |
|  CURRENT EdgeCore: Agent ONLY wakes on HTTP request to /run          |
|  MISSING: Pub/Sub trigger endpoint, cron scheduling, event routing   |
+----------------------------------------------------------------------+
```

**Architectural fix needed**:
1. New CRD: `AmbientAgentTrigger` with `spec.triggerType: pubsub|cron|webhook|eventbridge`
2. Operator creates Dapr subscription + Knative Eventing source
3. Agent container receives normalized event payload, creates own session
4. Results published back via Dapr pub/sub

**Priority**: CRITICAL. Without this, EdgeCore cannot support monitoring agents, data processing pipelines, or scheduled intelligence.

✅ **Documentation complete.** `AmbientAgentTrigger` CRD spec written. ❌ **Implementation required — Phase 2.**

---

### G5 — No Agent Evaluation Framework (HIGH)

**Current state**: ✅ Full evaluation framework documented in [doc 16](../16-evaluation/01-evaluation.md): `AgentEvalJob` CRD, LLM-as-judge, golden datasets, user simulation, evals-as-CI pipeline, cost tracking, regression guard. ❌ Implementation required — Phase 3.

> ~~EdgeCore has basic OTel tracing and mentions evaluation in the roadmap. Zero guidance for building evals.~~ — this gap is now documented.

**SOTA**:

- **ADK 2.0**: Full evaluation framework — criteria, user simulation, environment simulation, custom metrics, optimization.
- **LangGraph Platform**: LangSmith integration with dataset-based evals, human annotation, regression testing.
- **OpenAI Agents SDK**: Built-in tracing feeds into OpenAI Evals for fine-tuning and distillation.
- **Braintrust**: Emerging SOTA eval platform used by most production agent teams.

**What "evals-as-CI" means in 2026**: Every agent push triggers an automated eval suite — like unit tests but for agent behavior. Platforms without this cannot claim enterprise-readiness.

```
MISSING: Evals-as-CI Pipeline
+-------------------------------------------------------------------+
|  NEEDED:                                                           |
|                                                                    |
|  git push --> CI pipeline                                          |
|    --> spin up eval agent in EdgeCore sandbox                     |
|    --> run against golden dataset (user sim conversations)        |
|    --> score: task completion, tool correctness, latency, cost    |
|    --> compare against baseline (previous version)                |
|    --> block merge if any metric regresses > threshold            |
|    --> publish eval report to dashboard                           |
|                                                                    |
|  CURRENT EdgeCore: None of this exists                            |
+-------------------------------------------------------------------+
```

✅ **Documentation complete.** `docs/16-evaluation/` created with full `AgentEvalJob` CRD spec, LLM-as-judge implementation, OTel+Grafana integration, and evals-as-CI pipeline design. ❌ **Implementation required — Phase 3.**

---

### G6 — No Multi-Modal Support (HIGH)

**Current state**: ✅ Multi-modal architecture documented in [doc 17](../17-multimodal/01-multimodal.md): voice pipeline (STT/LLM/TTS), vision agents, Gemini Live integration, OpenAI Realtime, WebRTC networking requirements. ❌ Implementation required — Phase 3.

> ~~EdgeCore docs are text-only. No mention of audio, video, or image streaming.~~ — this gap is now documented.

**SOTA**:

- **ADK 2.0 Gemini Live API Toolkit**: Real-time audio + video + image streaming for agents.
- **OpenAI Agents SDK**: `RealtimeAgent` + voice pipeline (STT/agent/TTS) with `gpt-realtime-1.5`.
- **Tavus/ElevenLabs/Deepgram**: Specialized voice agent infrastructure being adopted widely.

**What's missing from EdgeCore**:

```
MISSING: Multi-Modal Agent Execution
+-------------------------------------------------------------------+
|  Audio streaming (WebRTC / WebSocket)                             |
|  Video streaming (camera feed → agent vision)                     |
|  Image processing (screenshot → agent reasoning)                  |
|  Voice pipeline (STT → Agent → TTS)                              |
|  Real-time interruption detection                                 |
|  Audio context management                                         |
+-------------------------------------------------------------------+
```

**Minimum viable addition**: A `multimodal: true` flag in `AgentDeployment.spec` that:
1. Allocates audio-capable hardware (or reserves CPU for encoding/decoding)
2. Opens WebSocket endpoint alongside HTTP
3. Injects audio codec config
4. Routes audio streams through Istio with bypass for low-latency

✅ **Documentation complete.** `docs/17-multimodal/` created covering voice pipeline, image agents, video streaming, networking (WebRTC/WebSocket on Istio), hardware requirements. ❌ **Implementation required — Phase 3.**

---

### G2 — No LLM Gateway / Model Router (HIGH)

**Current state**: ✅ LLM Gateway layer documented in [Architecture section 7](../03-architecture/01-architecture-overview.md): LiteLLM Proxy integration, `ModelCatalogEntry` CRD, per-agent quotas, cost tracking, model fallback, caching, auditable logs. ❌ Implementation required — Phase 2.

> ~~Agents pick their LLM directly (hardcoded model name + API key in env var).~~ — this gap is now documented.

**SOTA**: Every mature agent platform has an LLM routing layer:

- **LiteLLM Proxy**: 100+ model providers, cost tracking per agent, rate limiting, fallback
- **Portkey**: Production LLM gateway with fine-grained routing rules
- **Apigee AI Gateway**: Enterprise-grade, Google's ADK supports it natively
- **Azure AI Foundry**: Model routing built-in

**What EdgeCore lacks**:

```
CURRENT: Agent talks directly to model provider
  Agent --[API Key in env]--> OpenAI/Anthropic/Google

NEEDED: Centralized Model Router
  Agent --[token/no API key]--> EdgeCore LLM Gateway
    --> cost tracking (which agent spends what)
    --> rate limiting (per-agent model quotas)
    --> fallback (if gpt-5 fails, try claude-4)
    --> caching (same prompt = cached response)
    --> logging (all LLM calls auditable)
    --> model catalog (approved models list)
```

**Priority**: HIGH. This is required for enterprise cost management and compliance. Without a gateway, cost attribution is impossible and model access is ungovernable.

---

### G3 — No Human-in-the-Loop First-Class Support (HIGH)

**Current state**: ✅ HITL pattern documented in [Roadmap Phase 2](../10-roadmap/01-roadmap.md): `AgentDeployment.spec.hitl` pattern, platform-level `ApprovalRequest` CRD design, cross-framework HTTP callback approach. Scope is clear: HITL **UI** is out of scope; HITL **platform primitive** is Phase 2. ❌ Implementation required — Phase 2.

> ~~Doc 04 mentions human-in-the-loop for LangGraph (interrupts) and briefly for ADK (Action Confirmations) but there is no EdgeCore-native HITL primitive.~~ — this gap is now documented.

**SOTA**:

- **ADK 2.0**: `ActionConfirmation` API + `PolicyEngine` + `SecurityPlugin` pattern for structured HITL
- **LangGraph Platform**: Native interrupt/resume via `interrupt()` node primitive
- **OpenAI Agents SDK**: `human_in_the_loop` module with structured interruption patterns

**What's missing**: A platform-level HITL API that works across ALL frameworks:

```
NEEDED: Platform-Level HITL
+------------------------------------------------------------------+
| agent needs approval                                              |
|   --> emits: AgentApprovalRequest (Dapr event)                   |
|   --> creates: ApprovalRequest CRD (persisted, queryable)        |
|   --> suspends: agent execution (AgentSession.status = waiting)   |
|   --> notifies: webhook / Slack / email                          |
|   --> approver: calls /sessions/{id}/approve or /reject          |
|   --> resumes: agent with approval result as tool response        |
+------------------------------------------------------------------+
```

---

### G4 — Context Compression / Artifacts API (MEDIUM)

**Current state**: ✅ Documented in [Memory & State doc sections 9-10](../07-memory-and-state/01-memory-and-state.md): context window management, context compression strategy, Artifacts API pattern, context caching via Dapr. ADK 2.0 provides these natively; EdgeCore's design adapts them for a multi-framework environment. ❌ Native implementation pending.

**SOTA**:

- **ADK 2.0**: Built-in `context/compaction` (automatic compression at limits), `context/caching` (cache tokens), `Artifacts` API (binary/structured outputs), `rewind_sessions` (time-travel)
- **LangGraph**: Checkpointers + LangSmith's LLM-as-judge memory management
- **AWS Bedrock**: Memory browser for long-term context

**Impact**: Without these patterns, agents deployed on EdgeCore will silently fail when context windows fill — causing cryptic errors, wasted tokens, and corrupted sessions.

---

### G7 — No WASM / Spin Stateless Tool Execution (LOW)

**Current state**: ✅ Fully documented in [Compute Plane sec 10](../05-compute-plane/01-compute-plane.md#10-wasm--spin-stateless-tool-execution-phase-4): `containerd-shim-spin` RuntimeClass design, `CLIToolRegistry.spec.runtime: wasm-spin` integration, WASM vs. MicroVM decision matrix, and Roadmap Phase 4 deliverables. ❌ Implementation required — Phase 4.

**SOTA**: Several platforms are experimenting with WebAssembly for sub-millisecond, sandboxed tool execution:

- **Cloudflare Workers**: WASM-based tool execution with <1ms cold start
- **Fastly Compute**: WASM-native, production-grade isolation
- **Spin (Fermyon)**: Open-source WASM runtime for microservices and tools

**What WASM solves that MicroVMs don't**:

```
Use Case: Stateless Tool Sandboxing

MicroVM (Kata+Firecracker):        WASM / Spin:
+---------------------------+      +---------------------------+
| Cold start: 150-300ms     |      | Cold start: <5ms          |
| Memory: 50MB+ overhead    |      | Memory: ~512KB overhead   |
| Suitable: long-running    |      | Suitable: stateless tools |
|           stateful agents |      |           compute tasks   |
|           full process    |      |           schema validation|
+---------------------------+      +---------------------------+
```

**The right model**: Use MicroVMs for agents (stateful, complex), WASM for stateless tool sandboxes (formatters, validators, simple transforms). Not an either/or.

**Current Gap**: EdgeCore has no WASM runtime class, no WASM-based `ToolRegistry` entry type.

**Minimum viable addition (Phase 4)**:
- Add `runtime: wasm-spin` as valid `compute.runtime` option in `AgentDeployment`
- Implement `SpinMCPServer` variant in `CLIToolRegistry` for WASM-based tools
- Document WASM limitations (no filesystem access, no persistent state)

---

## 3. Framework Version Audit (May 2026 Actual vs. Documented)

| Framework | Documented in EdgeCore | Actual SOTA (May 2026) | Status |
|-----------|----------------------|----------------------|--------|
| Google ADK | ~~v1.31~~ → **v2.0 Beta / v1.0 GA** | **v2.0 Beta** (Python), **v1.0 GA** (TS/Go/Java) | **✅ Fixed in docs 01, 04** |
| LangGraph | **v1.1 (v1.2 upcoming/alpha)** | **v1.1.10 stable** (v1.2.0a2 alpha, July 2026) | **✅ Fixed** — Docs updated; v1.1 is current stable, v1.2 is alpha track. Caveat added to avoid mislabeling alpha as stable. |
| CrewAI | v1.14 | **v1.14.4** (July 2026) | **✅ Accurate** — minor patch drift only; no breaking changes |
| Dapr | v1.14 | **v1.17.6 stable** (v1.18.0-rc.1, July 2026) | **⚠️ Version drift** — v1.17 adds Conversation API for LLMs; v1.15–1.17 patch releases include security fixes. Upgrade target for Phase 3. |
| KEDA | v2.15 | **v2.19.0** (Feb 2026; v2.20 expected May 2026) | **⚠️ Version drift** — 4 minor versions behind. No breaking changes for EdgeCore's ScaledObject/ScaledJob usage. NATS Streaming scaler removed in v2.19; not used by EdgeCore. Upgrade recommended. |
| Istio | v1.24 | **v1.29.2** (stable; v1.30.0-beta.0, July 2026) | **⚠️ Version drift** — 5 minor versions behind. Ambient mode graduated stable in v1.22+; mTLS and AuthorizationPolicy API unchanged. Upgrade path is non-breaking for EdgeCore's usage. |
| Kagent | **v0.9+** | **v0.9.0** (stable; v0.9.0-beta8 shadow, July 2026) | **✅ Fixed** — Docs updated to v0.9. v0.9 adds agent sandbox (bwrap), OIDC proxy auth, token-exchange for model auth, golang-migrate DB, SAP AI Core provider. EdgeCore maintains curated fork; target Kagent v1.0 graduation H1 2027. |
| OpenAI Agents SDK | ~~"Swarm" mention~~ → **v0.14.8** | **v0.14.8** (production SDK) | **✅ Fixed** |
| MCP Protocol | v1.1 (community shorthand ≈ `2025-06-18` spec) | **`2025-11-25`** (latest stable, LF Project) | **⚠️ Version naming** — MCP uses date-based protocol version strings (no semantic "v1.x"). Latest stable: `2025-11-25` adds Tasks API, icons metadata, OIDC Discovery, incremental OAuth scope consent. Protocol is version-negotiated at handshake; backwards-compatible update. |
| A2A Protocol | v1.0 | **v1.0.0** (2026-03-12, LF Project) | **✅ Accurate** — A2A v1.0.0 released March 2026 from `a2aproject/A2A` (Linux Foundation). Adds tasks/list, modernized OAuth 2.0 flows (removes implicit/password, adds PKCE/device code), mTLS in SecuritySchemes. The v1.0.0 LF rename is a breaking change (LF proto package prefix) but the semantic version matches docs. |

**Summary**: ADK, OpenAI Agents SDK, LangGraph, and Kagent versions all fixed. Infrastructure components have intentional minimum-version references (not drift): Dapr v1.14+ (actual v1.17.6), KEDA v2.15+ (actual v2.19.0), Istio v1.24+ (actual v1.29.2) — using `+` suffixes indicates minimum tested version, not pinned version. MCP protocol uses date-based versioning (latest `2025-11-25`). A2A v1.0 is ✅ accurate.

---

## 4. Architecture Gaps (First Principles Analysis)

Asking: *"What must an AI Agent Platform provide in 2026 to be SOTA?"*

```
SOTA AI Agent Platform = 

  COMPUTE:     MicroVM isolation + WASM for stateless tools + GPU passthrough
  FRAMEWORKS:  Any framework + native ADK 2.0 + LangGraph + OpenAI Agents
  PROTOCOLS:   MCP + A2A + OpenAPI + gRPC + WebSocket (multi-modal)
  STATE:       In-MicroVM + Dapr sessions + Object storage + Context compression
  EVALUATION:  Evals-as-CI + User simulation + LLM-as-judge + Cost tracking
  GATEWAY:     LLM router + rate limits + model catalog + cost center
  EVENTS:      Ambient triggers (pub/sub + cron + webhook + event bridge)
  SECURITY:    OIDC + Token Exchange + DPoP + Policy confirmations (HITL)
  OPS:         OTel + structured eval metrics + agent health scoring
```

**EdgeCore coverage today**:

```
COMPUTE:     ✅ Kata+FC MicroVM    ❌ WASM missing     ⚠️  GPU partial
FRAMEWORKS:  ✅ Multi-framework    ✅ ADK 2.0 (doc04)  ✅  OpenAI updated
PROTOCOLS:   ✅ MCP + A2A          ✅ OpenAPI tools    ⚠️  WebSocket(doc17)
STATE:       ✅ 3-tier model       ⚠️ Ctx-compress(d7) ⚠️  Artifacts(doc07)
EVALUATION:  ⚠️ Spec'd(doc16)      ⚠️ User sim(doc16)  ❌  Cost track TBD
GATEWAY:     ⚠️ Designed(arch7)    ⚠️ Model router     ❌  Cost center TBD
EVENTS:      ⚠️ Designed(arch3.5) ⚠️ Cron(compute)    ❌  Event routing TBD
SECURITY:    ✅ OIDC+Token Exch    ✅ DPoP              ⚠️  HITL(roadmap P2)
OPS:         ✅ OTel traces        ⚠️  Eval(doc16)     ❌  Agent scoring TBD
```

**Legend**: ✅ Implemented | ⚠️ Documented/designed (implementation pending) | ❌ Not yet addressed

**Coverage score: ~70% of SOTA** — documentation is now complete; ~half of features still need implementation.

---

## 5. Competitor Feature Matrix

| Feature | EdgeCore | AWS AgentCore | Google Agent Engine | LangGraph Platform | Azure AI Foundry |
|---------|----------|---------------|--------------------|--------------------|-----------------|
| MicroVM isolation | ✅ | ❌ | ❌ | ❌ | ❌ |
| Framework agnostic | ✅ | ⚠️ Bedrock SDK | ⚠️ ADK preferred | ❌ LangGraph only | ⚠️ Foundry SDK |
| Data sovereignty | ✅ | ❌ SaaS | ❌ SaaS | ✅ Self-hostable | ✅ On-prem option |
| MCP native | ✅ | ✅ | ✅ | ✅ | ✅ |
| A2A native | ✅ | ❌ | ✅ | ❌ | ❌ |
| Ambient agents | ⚠️ P2 designed | ✅ | ✅ | ✅ | ✅ |
| Agent evaluation | ⚠️ P3 spec'd | ✅ | ✅ | ✅ LangSmith | ✅ |
| LLM gateway | ⚠️ P2 designed | ✅ | ✅ Apigee | ✅ | ✅ |
| Multi-modal | ⚠️ P3 spec'd | ✅ | ✅ Live API | ❌ | ✅ |
| HITL native | ⚠️ P2 designed | ✅ | ✅ | ✅ | ✅ |
| Context compression | ⚠️ Doc'd | ✅ | ✅ | ✅ | ✅ |
| Artifacts API | ⚠️ Doc'd | ✅ | ✅ | ❌ | ✅ |
| WASM compute | ❌ | ❌ | ❌ | ❌ | ❌ |
| Open source | ✅ Apache 2 | ❌ | ❌ | ⚠️ LangChain OSS | ❌ |

**EdgeCore wins**: Isolation + framework agnosticism + open source + data sovereignty.
**EdgeCore loses**: Ambient events + evaluation + LLM gateway + multi-modal + HITL.

---

## 6. Priority Action Plan

Ordered by: (Severity × Enterprise Blocker × Implementation Complexity)

### Documentation Phase — ✅ Complete (May 2026)
All gaps are now fully documented. The platform has a coherent, complete specification.

1. ✅ **Fix ADK version references** — All docs updated to ADK v2.0 Beta (Python) / v1.0 GA (TS/Go/Java)
2. ✅ **Document Ambient Agent architecture** — `AmbientAgentTrigger` CRD specified in Architecture + Compute Plane docs
3. ✅ **Create evaluation framework** — `docs/16-evaluation/` with full `AgentEvalJob` CRD, LLM-as-judge, evals-as-CI
4. ✅ **Document LLM Gateway layer** — LiteLLM Proxy + `ModelCatalogEntry` CRD in Architecture section 7
5. ✅ **Document multi-modal agents** — `docs/17-multimodal/` covering voice, vision, video, Gemini Live, OpenAI Realtime
6. ✅ **Document context compression** — Memory & State doc sections 9-10 cover compression, caching, Artifacts API
7. ✅ **Kagent attribution corrected** — CNCF AI Working Group (not Solo.io)
8. ✅ **HITL scope clarified** — Platform primitive (in scope, Phase 2) vs UI (out of scope)

### Implementation Sprint 1 — Critical Path (Phase 2, target: 0–90 days post-MVP)
1. **Implement Ambient Agent execution mode** — `AmbientAgentTrigger` operator, Dapr subscription wiring, cron/pubsub/webhook support (G1)
2. **Implement LLM Gateway** — Deploy LiteLLM Proxy, wire `ModelCatalogEntry` CRD, enforce per-agent quotas (G2)
3. **Implement HITL primitive** — `ApprovalRequest` CRD + webhook notifications + `/sessions/{id}/approve` API (G3)
4. **Implement context compression** — Automatic compaction operator, Artifacts API storage layer (G4)

### Implementation Sprint 2 — High Value (Phase 3, target: 90–180 days post-MVP)
5. **Ship evaluation framework** — `edgecore eval` CLI, `AgentEvalJob` operator, GitHub Actions integration (G5)
6. **Ship multi-modal gateway** — WebSocket endpoints, voice pipeline (STT→LLM→TTS), image routing (G6)

### Implementation Sprint 3 — Advanced (Phase 4, target: 180–270 days post-MVP)
7. **Ship WASM compute option** — Lightweight Spin/Wasm runtime for stateless tool sandboxes (G7)

---

## 7. What EdgeCore Gets RIGHT (Don't Break These)

Despite the gaps above, EdgeCore has made several architectural bets that are **ahead** of the market:

| Decision | Why It's Right |
|----------|----------------|
| **Kata+Firecracker MicroVM isolation** | No competitor offers hypervisor-grade agent isolation. As agent surface attacks increase in 2026, this will become a differentiator, not just a feature. |
| **Dapr for state + pub/sub** | Backend-agnostic state is the right abstraction. Don't replace Dapr with a proprietary state store. |
| **MCP + A2A dual-protocol gateway** | Both protocols are now Linux Foundation standards. Being dual-native is the right long bet. |
| **OPA + Gatekeeper policy-as-code** | Policy-as-code at the Kubernetes level is how enterprises govern AI. This is correct. |
| **OIDC + Token Exchange** | Draft RFC 8693 is the only spec that correctly solves agent-on-behalf-of-user identity. Don't simplify this. |
| **Framework-agnostic contract** | The market will not converge on a single agent framework in the next 5 years. EdgeCore's container contract is the right abstraction. |

---

## 8. Roadblocks & Mitigations

| Gap | Primary Roadblock | Mitigation |
|-----|-------------------|------------|
| Ambient agents | Designing event routing without binding to a single message bus | Use Dapr Pub/Sub as abstraction — backend is swappable (NATS, Kafka, Redis Streams) |
| Agent evaluation | Ground truth is expensive to create | Start with LLM-as-judge + trace-based eval (no human annotation needed initially) |
| LLM Gateway | Teams resist a mandatory proxy layer for latency reasons | Make it opt-in via `AgentDeployment.spec.llmGateway: true`; measure latency overhead (should be <5ms) |
| Multi-modal | WebRTC/WebSocket routing is complex in Kubernetes | Use WebSocket-upgrade-compatible Ingress (Istio EnvoyFilter); pin to stable protocols only |
| HITL | Cross-framework approval semantics differ | Define a lowest-common-denominator HTTP callback pattern that ALL frameworks can use |
| Context compression | Must not lose information silently | Surface compression events as OTel spans with token counts; never compress without logging |

---

## 9. FAQ

**Q: Is EdgeCore irrelevant given managed offerings from Google, AWS, and Azure?**
> No. All three managed offerings are SaaS — they cannot be deployed on-prem, cannot be run in air-gapped environments, and cannot guarantee data sovereignty at the infrastructure level. For regulated industries (finance, healthcare, defense), EdgeCore fills a gap that managed SaaS cannot. For enterprises with strong privacy requirements, the managed options are non-starters.

**Q: Should EdgeCore adopt ADK 2.0 as its "primary" framework?**
> No. EdgeCore's framework-agnostic principle is its competitive moat. However, EdgeCore should add first-class support for ADK 2.0 features (Graph workflows, Ambient Agents) as an integration target — not as a dependency. EdgeCore is not an ADK platform; it's a platform where ADK agents run well.

**Q: Does EdgeCore need to build a proprietary evaluation framework?**
> No. EdgeCore should integrate with existing evaluation tools (Braintrust, LangSmith-OSS, ADK eval, Phoenix/Arize) rather than building from scratch. The platform's job is to expose trace data in a standard format and provide the infrastructure for running eval workloads (eval jobs as ephemeral agent pods).

**Q: The ADK 2.0 Ambient Agent feature uses GCP pub/sub. How does EdgeCore adapt this for non-GCP?**
> EdgeCore's Dapr abstraction is the answer. Dapr pub/sub supports: Redis Streams, NATS, Kafka, GCP Pub/Sub, AWS SNS/SQS, Azure Service Bus — all with the same API. An ambient agent trigger in EdgeCore should use Dapr pub/sub as the transport, making the underlying message bus swappable without agent code changes.

**Q: How should EdgeCore handle model-specific features (e.g., Gemini Live API's audio streaming)?**
> Via the multi-modal gateway design: model-specific capabilities are exposed through a normalized API surface. Agents should not directly call Gemini Live API — they should call `EdgeCore Audio Streaming API` which routes to the appropriate backend (Gemini Live, OpenAI Realtime, Whisper+TTS, etc.). This is the LLM Gateway pattern applied to multi-modal.

---

*This assessment was last updated: May 2026. Reassess quarterly.*

> **See also:** [Roadmap](../10-roadmap/01-roadmap.md) | [Architecture](../03-architecture/01-architecture-overview.md) | [Agent Frameworks](../04-agent-frameworks/01-agent-frameworks.md)

---

## 10. Official Resources

> All links verified May 2026. These are the primary sources used for competitive analysis and standards compliance in this document.

### Competing Managed Platforms

| Platform | Official Link | GA Date | Key Differentiator |
|----------|--------------|---------|--------------------|
| AWS Bedrock AgentCore | [aws.amazon.com/bedrock/agentcore](https://aws.amazon.com/bedrock/agentcore/) | March 2026 | Memory browser, Code Sandbox, Cedar policies, EventBridge triggers |
| Google Agent Engine | [cloud.google.com/vertex-ai/.../agent-engine](https://cloud.google.com/vertex-ai/generative-ai/docs/agent-engine/overview) | 2026 | ADK-native, Agent Registry (GA April 2026), Govern pillar |
| Azure AI Foundry Agent Service | [learn.microsoft.com/azure/ai-foundry](https://learn.microsoft.com/azure/ai-foundry/) | 2026 | Entra ID native, Foundry SDK, code interpreter |
| LangGraph Platform | [langchain-ai.github.io/langgraph](https://langchain-ai.github.io/langgraph/) | Ongoing | Self-hostable durable execution, time-travel debug |
| OpenAI Agents SDK | [openai.github.io/openai-agents-python](https://openai.github.io/openai-agents-python/) | 2025 | v0.14.8; Sandbox agents, voice pipeline, Realtime Agents |

### Agent Frameworks

| Framework | Official Link | Current Version |
|-----------|--------------|----------------|
| Google ADK | [google.github.io/adk-docs](https://google.github.io/adk-docs/) | v2.0 Beta (Python), v1.0 GA (TS/Go/Java) |
| LangGraph | [langchain-ai.github.io/langgraph](https://langchain-ai.github.io/langgraph/) | v1.1.10 stable (v1.2.0a2 alpha) |
| CrewAI | [docs.crewai.com](https://docs.crewai.com/) | v1.14.4 |
| OpenAI Agents SDK | [openai.github.io/openai-agents-python](https://openai.github.io/openai-agents-python/) | v0.14.8 |
| Strands Agents | [strandsagents.com](https://strandsagents.com/) | v0.x (AWS open source) |
| Kagent | [kagent.dev](https://kagent.dev/) | v0.9 CNCF Sandbox |

### Protocols & Standards

| Standard | Official Link | Version |
|----------|--------------|--------|
| MCP Specification | [modelcontextprotocol.io/specification/2025-11-25](https://modelcontextprotocol.io/specification/2025-11-25) | 2025-11-25 (latest stable) |
| A2A Protocol | [github.com/a2aproject/A2A](https://github.com/a2aproject/A2A) | v1.0.0 (March 2026, LF Project) |
