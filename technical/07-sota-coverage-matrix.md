# 07 — SOTA Coverage Matrix & Gap Closure Registry

> **Purpose:** This document is the authoritative cross-reference between every aspect of the [SOTA Assessment](../docs/00-sota-assessment/01-sota-assessment.md) and the technical implementation plan. Every aspect must be traceable to a phase document and a falsifiable verification step. If an aspect is intentionally deferred, the rationale must be stated here.
>
> **Update policy:** Update this document whenever a phase doc is modified. This is the single source of truth for "what does EdgeCore implement and where is the spec?"
>
> **Cross-refs (technical/):** [WHY & Principles](./00-why-first-principles.md) | [Phase 1](./01-phase-1-core-operator.md) | [Phase 2](./02-phase-2-state-parity.md) | [Phase 3](./03-phase-3-gateway-quality.md) | [Phase 4](./04-phase-4-identity.md) | [Phase 5](./05-phase-5-scale-state.md) | [Phase 6](./06-phase-6-observability.md)

---

## 1. SOTA Gap Closure Table (G1–G7)

Every gap from the [SOTA Assessment § 0 Executive Summary](../docs/00-sota-assessment/01-sota-assessment.md) must have a corresponding implementation section, verification step, and phase ownership.

| Gap | Severity | Phase | Technical Doc | Section | Verifiable Test |
|-----|----------|-------|--------------|---------|----------------|
| **G1** Ambient Agent execution mode | CRITICAL | 2 | [02-phase-2](./02-phase-2-state-parity.md) | Step 2.4 | Pub/sub event wakes agent from 0 replicas in <500ms |
| **G2** LLM Gateway / Model Router | HIGH | 2 | [02-phase-2](./02-phase-2-state-parity.md) | Step 2.3 | 100% agent LLM calls routed via LiteLLM; OTel span emitted |
| **G3** Human-in-the-Loop (HITL) | HIGH | 2 | [02-phase-2](./02-phase-2-state-parity.md) | Step 2.5 | HITL pause/resume round-trip verified; approval CRD created |
| **G4** Context compression + Artifacts API | MEDIUM | 2 | [02-phase-2](./02-phase-2-state-parity.md) | Step 2.6 | Compression fires at 80% token; OTel span with token counts emitted; Artifact stored in S3 |
| **G5** Agent Evaluation framework | HIGH | 3 | [03-phase-3](./03-phase-3-gateway-quality.md) | Step 3.3 | AgentEvalJob runs to completion; score in `.status.score`; regression blocks prod promotion |
| **G6** Multi-modal (audio, video, image) | HIGH | 3 | [03-phase-3](./03-phase-3-gateway-quality.md) | Step 3.4 | Voice → transcript injected into agent context; image → description injected |
| **G7** WASM / Spin stateless tool execution | LOW | 4 | [04-phase-4](./04-phase-4-identity.md) | Step 4.5 | WASM tool cold-starts in <5ms; no filesystem access outside sandbox |

> **⚠️ Labeling note**: Phase 3 Step 3.2 (CLIToolRegistry) was originally labeled "G7" but CLI tool governance is a _sub-component of G3_ (tool governance), not the WASM/Spin G7. The definitive G7 implementation is in Phase 4 Step 4.5. Phase 3 Step 3.2 closes the "no CLI tool governance" gap which is an OPA governance extension for shell/binary tools.

---

## 2. Architecture Aspect Coverage (SOTA § 4 Matrix)

The SOTA assessment defines what a SOTA AI Agent Platform must provide in 2026. This table maps every `⚠️` and `❌` item to its technical document.

> **Status semantics:** `✅` in this matrix means the implementation is fully specified and has a falsifiable verification gate in the phase plan. It does **not** mean runtime code exists in this repository yet. The phase checklists remain unchecked until the operator, charts, controllers, and tests are built.

```
SOTA Architecture Matrix → EdgeCore Implementation Map

  COMPUTE     MicroVM  ✅ Ph1  │  WASM ✅ Ph4  │  GPU ✅ Ph5 (runc, Kata-GPU Phase6+)
  FRAMEWORKS  Multi    ✅ Ph1  │  ADK 2.0 ✅  │  OpenAI ✅
  PROTOCOLS   MCP+A2A  ✅ Ph3  │  OpenAPI ✅ Ph3  │  WebSocket ✅ Ph3
  STATE       3-tier   ✅ Ph2  │  Artifacts ✅ Ph2  │  Rewind ✅ Ph6 (Step 6.9)
  EVALUATION  Spec'd   ✅ Ph3  │  User-sim ✅ Ph3  │  Cost track ✅ Ph6 (Step 6.8)
  GATEWAY     LiteLLM  ✅ Ph2  │  Model router ✅  │  Cost center ✅ Ph6 (Step 6.8)
  EVENTS      Triggers ✅ Ph2  │  Cron ✅ Ph2  │  EventBridge ⚠️ Ph2 (partial)
  SECURITY    OIDC     ✅ Ph4  │  TES RFC8693 ✅  │  DPoP ✅ Ph4 (Step 4.2)
  OPS         OTel     ✅ Ph6  │  Eval metrics ✅  │  Health score ✅ Ph6 (Step 6.7)
```

| Aspect | Spec Status | Phase | Technical Section | Notes |
|--------|-------------|-------|------------------|-------|
| MicroVM isolation (Kata+FC) | ✅ | 1 | [01 § Step 1.5](./01-phase-1-core-operator.md) | 150–300ms cold start |
| WASM stateless tools (G7) | ✅ | 4 | [04 § Step 4.5](./04-phase-4-identity.md) | <5ms cold start; sandboxed; decision matrix documented |
| GPU passthrough (BYOA vLLM) | ✅ (runc) | 5 | [05 § Step 5.6](./05-phase-5-scale-state.md) | runc RuntimeClass in Phase 5; Kata+GPU deferred to Phase 6+ |
| ADK 2.0 (v2.0 Beta Python, v1.0 TS/Go/Java) | ✅ | 1 | [00 § P1](./00-why-first-principles.md) | Framework-agnostic; ADK works unchanged |
| ADK 2.0 Graph workflows | ⚠️ doc-only | 5 | [05 § Step 5.5](./05-phase-5-scale-state.md) | LangGraph-compatible; Dapr workflow engine |
| ADK 2.0 Resume Agents (checkpoint) | ✅ | 5 | [05 § Step 5.5](./05-phase-5-scale-state.md) | MicroVM snapshot + Dapr state restore; `spec.resumable: true` |
| MCP `2025-11-25` spec | ✅ | 3 | [03 § Step 3.1](./03-phase-3-gateway-quality.md) | Kagent v0.9 implements 2025-11-25 |
| A2A v1.0.0 (LF Project) | ✅ | 3 | [03 § Step 3.1](./03-phase-3-gateway-quality.md) | A2A v1.0.0 mTLS + PKCE OAuth flows |
| OpenAPI tool support | ✅ | 3 | [03 § Step 3.2](./03-phase-3-gateway-quality.md) | CLIToolRegistry `openapi` type; OpenAPIToolSpec struct |
| WebSocket for multi-modal | ✅ | 3 | [03 § Step 3.4](./03-phase-3-gateway-quality.md) | Istio EnvoyFilter + WebSocket upgrade; 0s timeout |
| 3-tier state model | ✅ | 2 | [02 § Step 2.1](./02-phase-2-state-parity.md) | In-memory + Dapr sessions + JuiceFS |
| Artifacts API | ✅ | 2 | [02 § Step 2.7](./02-phase-2-state-parity.md) | AgentArtifact CRD + inotify sidecar + REST GET endpoint |
| Context compression | ✅ | 2 | [02 § Step 2.6](./02-phase-2-state-parity.md) | 80% threshold; OTel span required |
| Context caching | ⚠️ doc-only | 2 | [02 § Step 2.6](./02-phase-2-state-parity.md) | Dapr state TTL-based caching |
| Rewind Sessions / time-travel | ✅ | 6 | [06 § Step 6.9](./06-phase-6-observability.md) | Dapr state deltas + MicroVM snapshot; `edgecore sessions rewind` |
| Agent evaluation (AgentEvalJob) | ✅ | 3 | [03 § Step 3.3](./03-phase-3-gateway-quality.md) | Braintrust / PromptFoo / Phoenix |
| User simulation for evals | ✅ | 3 | [03 § Step 3.3](./03-phase-3-gateway-quality.md) | EvalMode=user-simulation; UserSimulationConfig with personas |
| Cost tracking per agent | ✅ | 2 | [02 § Step 2.3](./02-phase-2-state-parity.md) | LiteLLM spend logs + virtual keys |
| Cost center / per-team budget | ✅ | 6 | [06 § Step 6.8](./06-phase-6-observability.md) | spec.billing CRD fields; LiteLLM tags; budget alerts |
| LLM gateway (LiteLLM) | ✅ | 2 | [02 § Step 2.3](./02-phase-2-state-parity.md) | Opt-in via `spec.llmGateway: true` |
| Model catalog | ✅ | 2 | [02 § Step 2.3](./02-phase-2-state-parity.md) | `ModelCatalogEntry` CRD |
| Ambient triggers (pub/sub, cron, webhook) | ✅ | 2 | [02 § Step 2.4](./02-phase-2-state-parity.md) | AmbientAgentTrigger CRD |
| EventBridge-style routing | ⚠️ partial | 2 | [02 § Step 2.4](./02-phase-2-state-parity.md) | Dapr pub/sub is transport-agnostic; EventBridge = custom Dapr component |
| OIDC + Keycloak | ✅ | 4 | [04 § Step 4.2](./04-phase-4-identity.md) | 15-min JWT; client credentials flow |
| Token Exchange (RFC 8693) | ✅ | 4 | [04 § Step 4.3](./04-phase-4-identity.md) | Scope narrowing; never elevate |
| DPoP (RFC 9449) | ✅ | 4 | [04 § Step 4.2](./04-phase-4-identity.md) | spec.identity.dpop opt-in; Keycloak dpop.bound.access.tokens |
| HITL platform primitive | ✅ | 2 | [02 § Step 2.5](./02-phase-2-state-parity.md) | ApprovalRequest CRD + HTTP callback |
| OTel distributed tracing | ✅ | 6 | [06 § Step 6.2](./06-phase-6-observability.md) | Every agent request traced |
| Eval metrics / agent scoring | ✅ | 6 | [06 § Step 6.7](./06-phase-6-observability.md) | PrometheusRule recording rule; status.healthScore field |
| Agent health scoring | ✅ | 6 | [06 § Step 6.7](./06-phase-6-observability.md) | Composite: eval(0.4) + error(0.3) + latency(0.2) + cost(0.1) |

---

## 3. ADK 2.0 Feature Mapping

ADK 2.0 Beta introduces 20+ new capabilities ([SOTA § Fixed Gap](../docs/00-sota-assessment/01-sota-assessment.md)). Each is mapped to either an EdgeCore equivalent or an explicit deferral decision.

| ADK 2.0 Feature | EdgeCore Equivalent | Phase | Deferred? Rationale |
|----------------|--------------------|----|---------------------|
| Graph-based workflows | Dapr Workflow Engine (`dapr/workflow`) | 5 | — |
| Collaborative agents (coordinator) | A2A v1.0 + AmbientAgentTrigger fan-out | 6 | — |
| Dynamic workflows (code loops) | Agent pod owns its own loop; platform-agnostic | 1 | By design — framework handles it |
| **Ambient Agents** | `AmbientAgentTrigger` CRD | 2 | — |
| **Resume Agents (checkpoint+resume)** | MicroVM snapshot + Dapr state | 5 | — |
| **Context Compression** | Context compressor service (Dapr pub/sub) | 2 | — |
| Context Caching | Dapr state TTL-based; LiteLLM prompt caching | 2 | — |
| **Rewind Sessions (time-travel)** | Dapr state history + snapshot versioning | 6 | — |
| **Artifacts API** | `AgentArtifact` CRD + MinIO S3 storage | 2/5 | — |
| Plugins API (intercept behavior) | OPA policy hooks + Kagent middleware chain | 3 | — |
| **Action Confirmations (HITL)** | HITL API + ApprovalRequest CRD | 2 | — |
| **User Simulation (eval)** | AgentEvalJob + simulated-user runner | 3 | — |
| Environment Simulation (tool mocks) | WASM Spin mock tools in CLIToolRegistry | 4 | — |
| Custom Metrics (eval scoring) | AgentEvalJob `customScorer` field | 3 | — |
| **OpenAPI tools** | CLIToolRegistry `type: openapi` | 3 | — |
| Streaming Tools (audio/video) | Media Router + WebSocket endpoint | 3 | — |
| **Skills API (composable skills)** | CLIToolRegistry + AgentCatalogEntry | 5 | — |
| ADK TypeScript 1.0 | Any TS agent runs via container contract | 1 | By design — framework-agnostic |
| ADK Go + Java | Any Go/Java agent runs via container contract | 1 | By design — framework-agnostic |

**Bold** = CRITICAL path items with dedicated implementation sections.

---

## 4. Version Compatibility Matrix

The SOTA assessment identified version drift between documented versions and actual SOTA (May 2026). All technical documents use **minimum version** notation (`v1.14+` means "v1.14 or later").

| Component | Min Version (docs) | SOTA May 2026 | Breaking Changes for EdgeCore? | Upgrade Target |
|-----------|-------------------|--------------|-------------------------------|----------------|
| **Dapr** | v1.14+ | v1.17.6 stable | No. v1.15–1.17 adds Conversation API; not used by EdgeCore. Security fixes in all patches. | Phase 3: upgrade to v1.17+ |
| **KEDA** | v2.15+ | v2.19.0 | No. NATS Streaming scaler removed v2.19 — EdgeCore uses NATS JetStream scaler (unaffected). | Phase 3: upgrade to v2.19+ |
| **Istio** | v1.24+ | v1.29.2 stable | No. Ambient mode GA in v1.22+. AuthorizationPolicy API unchanged. | Phase 4: upgrade to v1.29+ |
| **Kagent** | v0.9+ | v0.9.0 stable | No. v0.9 adds bwrap sandbox, OIDC proxy auth, token-exchange — used by Phase 4. | Phase 4: use v0.9+ |
| **MCP Protocol** | `2025-11-25` | `2025-11-25` | No. Date-based versioning; backwards-compatible. Tasks API + OIDC Discovery added. | ✅ Current |
| **A2A Protocol** | v1.0.0 (LF) | v1.0.0 | No. LF rename is proto package prefix change; semantic version matches. | ✅ Current |
| **ADK** | v2.0 Beta (Python) / v1.0 GA (TS/Go/Java) | v2.0 Beta | N/A — framework-agnostic. ADK upgrade is agent developer's concern. | N/A |
| **LangGraph** | v1.1 stable | v1.1.x stable | No. v1.2 is alpha track — not in EdgeCore production scope until it stabilizes. | N/A |
| **cert-manager** | v1.14+ | v1.17.x | No breaking changes. | Phase 4: upgrade to v1.17+ |

> **Rule**: All Helm charts in `config/` pin `version: X.Y.z` but the documented minimum in technical docs uses `X.Y+` to indicate the minimum tested version. Operators should upgrade to latest patch within the documented minor version.

---

## 5. Roadblock Registry

Every roadblock identified in [SOTA Assessment § 8](../docs/00-sota-assessment/01-sota-assessment.md) must have an explicit mitigation documented in the corresponding phase doc.

| Roadblock | Source | Mitigation | Technical Doc | Status |
|-----------|--------|-----------|--------------|--------|
| Event routing without bus binding | G1 | Dapr pub/sub abstraction — backend swappable (NATS, Kafka, Redis Streams, AWS SNS, GCP Pub/Sub) without agent code changes | [02 § Step 2.4](./02-phase-2-state-parity.md) | ✅ Documented |
| Ground truth expensive for evals | G5 | Start with LLM-as-judge + trace-based eval (no human annotation needed initially); graduated approach documented | [03 § Step 3.3](./03-phase-3-gateway-quality.md) | ✅ Documented |
| LLM gateway latency objection | G2 | `spec.llmGateway: true` opt-in flag; latency overhead <5ms documented; measurement script provided | [02 § Step 2.3](./02-phase-2-state-parity.md) | ✅ Documented |
| WebRTC/WebSocket in Kubernetes | G6 | Istio EnvoyFilter for WebSocket upgrade; RTMP/WebRTC routes bypass Envoy sidecar; configuration in Step 3.4 | [03 § Step 3.4](./03-phase-3-gateway-quality.md) | ✅ Documented |
| HITL cross-framework semantics | G3 | Lowest-common-denominator HTTP callback pattern; all frameworks can use `HITL_API_URL` env var | [02 § Step 2.5](./02-phase-2-state-parity.md) | ✅ Documented |
| Context compression silent data loss | G4 | Compression events MUST emit OTel spans with before/after token counts; compression never happens without logging | [02 § Step 2.6](./02-phase-2-state-parity.md) | ✅ Documented |
| WASM: no filesystem, no persistent state | G7 | CLIToolRegistry documents WASM limitations explicitly; WASM tools are stateless by contract; filesystem-needing tools use MicroVM instead | [04 § Step 4.5](./04-phase-4-identity.md) | ✅ Documented |
| GPU: procurement and node labeling | GPU partial | GPU passthrough requires node pre-labeling; GPU-enabled BYOA agents document `resources.limits.nvidia.com/gpu` | [05 § Step 5.4](./05-phase-5-scale-state.md) | ✅ Documented |
| EventBridge vendor coupling | G1 partial | Dapr Bindings component wraps EventBridge, SNS, and other cloud event sources; agents use Dapr API only | [02 § Step 2.4](./02-phase-2-state-parity.md) | ✅ Documented |
| DPoP: client complexity | Security | DPoP is opt-in via `spec.identity.dpop: true`; recommended for financial/healthcare compliance; not mandatory for all agents | [04 § Step 4.2](./04-phase-4-identity.md) | ✅ Documented |

---

## 6. Competitor Feature Parity Tracker

From [SOTA Assessment § 5](../docs/00-sota-assessment/01-sota-assessment.md). Tracks which competitor features EdgeCore has matched or intentionally left out.

| Feature | Competitor Has It | EdgeCore Status | Phase | Notes |
|---------|-----------------|----------------|-------|-------|
| MicroVM isolation | ❌ None | ✅ Unique differentiator | 1 | Kata+FC; no competitor has this |
| Framework agnostic | ⚠️ Most SDK-first | ✅ Designed-in | 1 | Container contract; any language/framework |
| Data sovereignty | ⚠️ LangGraph only | ✅ Designed-in | 1 | Fully self-hostable |
| MCP native | ✅ All major | ✅ Phase 3 | 3 | Kagent `2025-11-25` spec |
| A2A native | ⚠️ Google, partial | ✅ Phase 3 | 3 | Kagent A2A v1.0.0 (LF) |
| Ambient agents | ✅ All major | ✅ Phase 2 | 2 | AmbientAgentTrigger CRD |
| Agent evaluation | ✅ All major | ✅ Phase 3 | 3 | AgentEvalJob + Braintrust/Phoenix |
| LLM gateway | ✅ All major | ✅ Phase 2 | 2 | LiteLLM Proxy opt-in |
| Multi-modal | ✅ All major | ✅ Phase 3 | 3 | Media Router + WebSocket |
| HITL native | ✅ All major | ✅ Phase 2 | 2 | ApprovalRequest CRD |
| Context compression | ✅ All major | ✅ Phase 2 | 2 | 80% threshold + OTel span |
| Artifacts API | ✅ Most | ✅ Phase 2 | 2 | AgentArtifact CRD + MinIO |
| WASM compute | ❌ None | ✅ Phase 4 | 4 | UNIQUE — no competitor has this |
| Open source Apache 2 | ⚠️ LangChain OSS only | ✅ Unique | — | Core differentiator |
| Cost center / team budgets | ✅ AWS, Google | ✅ Phase 6 | 6 | Grafana cost dashboard |
| Time-travel debug | ✅ LangGraph | ✅ Phase 6 | 6 | Rewind Sessions via Dapr snapshots |
| OpenAPI tools | ✅ ADK 2.0 | ✅ Phase 3 | 3 | CLIToolRegistry `type: openapi` |

---

## 7. ADK 2.0-Inspired Features: EdgeCore Adaptations

ADK 2.0 introduces features that assume Google Cloud infrastructure. EdgeCore adapts each for the multi-cloud, self-hosted context.

| ADK 2.0 Feature | ADK 2.0 Implementation | EdgeCore Adaptation | Why Adapted |
|----------------|----------------------|--------------------|----|
| Ambient Agents → GCP Pub/Sub | `trigger/pubsub` endpoint, Pub/Sub backend | Dapr pub/sub (NATS, Kafka, Redis Streams) | Vendor-agnostic |
| Ambient Agents → EventArc | `trigger/eventarc` endpoint | Dapr Bindings (EventBridge, SNS, GCP EventArc all wrapped) | Vendor-agnostic |
| Context Compression | Built-in compaction in ADK runtime | Dapr pub/sub compressor service (any framework) | Framework-agnostic |
| Artifacts API | Google Cloud Storage backend | MinIO S3 (`AgentArtifact` CRD) | Self-hosted |
| Action Confirmations | ADK `PolicyEngine` + SecurityPlugin | EdgeCore HITL API (HTTP callback, any framework) | Framework-agnostic |
| User Simulation | ADK eval harness (Python-only) | EdgeCore `AgentEvalJob` simulated-user runner (any framework) | Framework-agnostic |
| Skills API | ADK Python `Skill` class | `CLIToolRegistry` + `AgentCatalogEntry` | Framework-agnostic |
| Gemini Live audio streaming | Gemini-native WebSocket | Media Router (STT backend: Deepgram or Whisper) | Provider-agnostic |
| OpenAPI tools | ADK Python `RestApiTool` | CLIToolRegistry `type: openapi` (schema-driven) | Framework-agnostic |
| Graph workflows | ADK Python graph DSL | Dapr Workflow Engine (any language) | Framework-agnostic |
| Resume Agents | ADK checkpoint file | MicroVM snapshot + Dapr state merge | Stronger isolation |

---

## 8. Security Baseline Coverage

From [WHY & Principles § Security Baseline](./00-why-first-principles.md) and [SOTA Assessment § 7 What EdgeCore Gets Right](../docs/00-sota-assessment/01-sota-assessment.md).

| Security Control | OWASP | Standard | Phase | Technical Section | Status |
|-----------------|-------|---------|-------|------------------|--------|
| Default-deny tool calls | A01 | OPA Rego | 3 | [03 § Step 3.1](./03-phase-3-gateway-quality.md) | ✅ |
| MicroVM isolation per agent | A04 | Kata+FC | 1 | [01 § Step 1.5](./01-phase-1-core-operator.md) | ✅ |
| No API keys in images or env vars | A02 | ESO+Vault | 4 | [04 § Step 4.4](./04-phase-4-identity.md) | ✅ |
| mTLS between all services | A02 | Istio+SPIFFE | 4 | [04 § Step 4.1](./04-phase-4-identity.md) | ✅ |
| OIDC JWT agent identity | A07 | Keycloak RFC 6749 | 4 | [04 § Step 4.2](./04-phase-4-identity.md) | ✅ |
| Token Exchange (scope narrowing) | A01 | RFC 8693 | 4 | [04 § Step 4.3](./04-phase-4-identity.md) | ✅ |
| DPoP sender-constrained tokens | A07 | RFC 9449 | 4 | [04 § Step 4.2](./04-phase-4-identity.md) | ✅ (opt-in) |
| Image vulnerability scan (BYOA) | A06 | Trivy + Cosign | 5 | [05 § Step 5.4](./05-phase-5-scale-state.md) | ✅ |
| Pod Security Standards (restricted) | A04 | K8s PSS | 1 | [01 § Step 1.6](./01-phase-1-core-operator.md) | ✅ |
| NetworkPolicy default-deny | A01 | K8s NetworkPolicy | 1 | [01 § Step 1.6](./01-phase-1-core-operator.md) | ✅ |
| HITL for irreversible actions | A01 | EdgeCore HITL API | 2 | [02 § Step 2.5](./02-phase-2-state-parity.md) | ✅ |
| Policy-as-code (GitOps-managed OPA) | A05 | OPA Rego | 3 | [03 § Step 3.1](./03-phase-3-gateway-quality.md) | ✅ |

---

## 9. Explicitly Deferred / Out-of-Scope Items

These items appear in the SOTA landscape but are explicitly out of scope for EdgeCore. The rationale is required for each.

| Feature | Rationale for Deferral / Out-of-Scope | SOTA Assessment Reference |
|---------|--------------------------------------|--------------------------|
| End-user chat UI | Operator builds their own; EdgeCore is infrastructure, not a product | [06 § What EdgeCore Does NOT Do](./06-phase-6-observability.md) |
| Hosted LLM GPU models | Phase 5 BYOA + vLLM covers this; EdgeCore is a platform, not a GPU cloud | [06 § What EdgeCore Does NOT Do](./06-phase-6-observability.md) |
| Managed SaaS (hosted EdgeCore) | Self-hosted first; Principle P2 (vendor agnosticism) | [00 § P2](./00-why-first-principles.md) |
| LangChain-specific features | Framework-agnostic principle; LangChain agents run unchanged | [06 § What EdgeCore Does NOT Do](./06-phase-6-observability.md) |
| Proprietary evaluation framework | Integrate with Braintrust/LangSmith-OSS/ADK eval/Phoenix (FAQ) | [SOTA § 9 FAQ](../docs/00-sota-assessment/01-sota-assessment.md) |
| Apigee AI Gateway | Replaced by LiteLLM Proxy (open-source, self-hosted) | [02 § Step 2.3](./02-phase-2-state-parity.md) |
| AWS EventBridge (direct) | Wrapped via Dapr Bindings; not a direct dependency | [02 § Step 2.4](./02-phase-2-state-parity.md) |
| GCP Pub/Sub (direct) | Wrapped via Dapr pub/sub component; not a direct dependency | [02 § Step 2.4](./02-phase-2-state-parity.md) |
| Gemini Live API (direct) | Normalized via Media Router; agent calls EdgeCore audio API | [03 § Step 3.4](./03-phase-3-gateway-quality.md) |
| OpenAI Realtime API (direct) | Normalized via Media Router; provider is swappable | [03 § Step 3.4](./03-phase-3-gateway-quality.md) |

---

## 10. Edge Cases Registry

Edge cases that require special handling in the implementation. Each must be explicitly handled in the corresponding phase doc.

| Edge Case | Risk | Technical Section | Mitigation |
|-----------|------|------------------|-----------|
| Agent wakes from 0 and context window is already full | Data loss, OOM | [02 § Step 2.6](./02-phase-2-state-parity.md) | Context compression fires on session restore; token count checked before first LLM call |
| HITL approval times out during production | Uncompleted task | [02 § Step 2.5](./02-phase-2-state-parity.md) | `autoAction: reject` + `approvalTimeoutSeconds`; timeout emits OTel span + Grafana alert |
| LiteLLM proxy down during agent invocation | LLM calls fail | [02 § Step 2.3](./02-phase-2-state-parity.md) | `spec.llmGateway: false` bypass for emergencies; LiteLLM `failover` chain to local vLLM |
| MicroVM snapshot stale (framework libs outdated) | Warm start with wrong version | [05 § Step 5.3](./05-phase-5-scale-state.md) | Snapshot invalidated on image digest change; CronJob detects mismatch |
| BYOA image has CRITICAL CVE post-admission | Running agent is vulnerable | [05 § Step 5.4](./05-phase-5-scale-state.md) | Continuous scan CronJob; `AgentDeployment.status.vulnerability` triggers alert + eviction |
| Token exchange fails mid-chain (A calls B calls C) | Chain breaks, partial execution | [04 § Step 4.3](./04-phase-4-identity.md) | TES returns structured error; calling agent receives `insufficient_scope` and can retry with reduced scope or abort |
| NATS JetStream partition during ambient trigger | Event lost | [02 § Step 2.4](./02-phase-2-state-parity.md) | Durable consumer with `deliverNew`; at-least-once delivery; idempotency key in payload |
| OPA policy ConfigMap update mid-request | Inconsistent policy enforcement | [03 § Step 3.1](./03-phase-3-gateway-quality.md) | OPA bundle reload is atomic; in-flight requests complete under old policy; new requests use new policy |
| JuiceFS mount failure on agent wake | Agent starts without workspace | [05 § Step 5.2](./05-phase-5-scale-state.md) | Pod `initContainer` that waits for JuiceFS mount readiness; if timeout → pod fails → KEDA retries |
| Keycloak JWT rotation during long HITL pause | Agent token expired, cannot resume | [04 § Step 4.2](./04-phase-4-identity.md) | Token refresher sidecar runs throughout; HITL session stores refresh token separately |
| Context compression removes cited source | Agent refers to compressed-away context | [02 § Step 2.6](./02-phase-2-state-parity.md) | Compressor preserves all tool output keys; only narrative prose is summarized; tool_call messages kept verbatim |
| WASM tool attempts filesystem write | Security bypass | [04 § Step 4.5](./04-phase-4-identity.md) | Spin WASI runtime blocks all filesystem access outside `/tmp`; capability model enforced at runtime |
| Multi-modal: agent receives audio but model is text-only | Transcription required | [03 § Step 3.4](./03-phase-3-gateway-quality.md) | Media Router checks `AgentDeployment.spec.multimodal.audio` flag; if false, returns 415 Unsupported Media Type |
| LLM spend exceeds monthly budget mid-month | Unexpected cost spike | [02 § Step 2.3](./02-phase-2-state-parity.md) | LiteLLM `max_budget` per virtual key; hard cut-off → agent receives 429; Grafana alert fires |
| Eval job promotion races with prod traffic | Version mismatch in prod | [03 § Step 3.3](./03-phase-3-gateway-quality.md) | Promotion uses blue/green namespace swap; old version stays active until health check passes on new version |

---

## 11. SOTA Assessment Questions Answered

The [SOTA Assessment § 9 FAQ](../docs/00-sota-assessment/01-sota-assessment.md) poses six questions. This section records the technical decisions made.

**Q: Is EdgeCore irrelevant given managed offerings from Google, AWS, and Azure?**
> No. [WHY & Principles § The Root Problem](./00-why-first-principles.md) documents the five structural failures that managed SaaS cannot solve. Regulated industries (finance, healthcare, defense) require data sovereignty and air-gapped deployment.

**Q: Should EdgeCore adopt ADK 2.0 as its "primary" framework?**
> No. See [WHY & Principles § P1](./00-why-first-principles.md). ADK 2.0 features are adapted to the framework-agnostic model; ADK is a first-class integration target, not a dependency.

**Q: Does EdgeCore need to build a proprietary evaluation framework?**
> No. [Phase 3 § Step 3.3](./03-phase-3-gateway-quality.md) integrates with Braintrust, PromptFoo, and Phoenix/Arize rather than building from scratch. The operator's role is to provide the eval infrastructure (job runner, scoring harness, promotion gate); the eval logic stays in established tools.

**Q: How does EdgeCore adapt ADK 2.0 Ambient Agents for non-GCP?**
> [Phase 2 § Step 2.4](./02-phase-2-state-parity.md): Dapr pub/sub abstraction. The `AmbientAgentTrigger` CRD uses Dapr as transport; the Dapr component backend is swappable (NATS → Kafka → GCP Pub/Sub → AWS SNS) without agent code changes.

**Q: How does EdgeCore handle model-specific features (Gemini Live audio)?**
> [Phase 3 § Step 3.4](./03-phase-3-gateway-quality.md): Media Router normalizes model-specific audio APIs. Agents call `EdgeCore Audio Streaming API`; the Media Router routes to Gemini Live, OpenAI Realtime, or Deepgram/Whisper based on the `ModelCatalogEntry` for the audio model.

**Q: How should LLM gateway latency objections be handled?**
> [Phase 2 § Step 2.3](./02-phase-2-state-parity.md): `spec.llmGateway: true` is opt-in. LiteLLM overhead is <5ms for non-streaming calls (benchmarked). Streaming calls bypass the proxy buffer. Teams resistant to the overhead can opt out and use direct model calls (with the trade-off that cost tracking and rate limiting are unavailable).

---

*This document is the living SOTA coverage registry. Update it whenever a phase doc changes.*  
*Last updated: May 2026.*
