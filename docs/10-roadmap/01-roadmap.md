# Roadmap: Six Phases to Production-Grade Agent Platform

> **Cross-refs:** [Manifesto](../../MANIFESTO.md) | [SOTA Assessment](../00-sota-assessment/01-sota-assessment.md) | [Architecture](../03-architecture/01-architecture-overview.md) | [Why & Vision](../01-why-and-vision/01-why-and-vision.md) | [Problem Space](../02-problem-space/01-problem-space.md) | [Evaluation](../16-evaluation/01-evaluation.md) | [Multi-modal](../17-multimodal/01-multimodal.md) | [Local Development](../15-local-dev/01-local-dev.md)

---

## WHY: Roadmaps Without First Principles Are Wish Lists

A roadmap that does not derive from first principles and a concrete gap assessment degenerates into a feature list driven by whoever made the last PR. EdgeCore's roadmap is derived from two inputs only: (1) the seven gaps identified in the [SOTA Assessment](../00-sota-assessment/01-sota-assessment.md), and (2) the dependency ordering of those gaps (you cannot evaluate what you have not built). Each phase has a single, falsifiable completion criterion.

For the WHY behind the platform itself, see [Why & Vision](../01-why-and-vision/01-why-and-vision.md). For the problem this roadmap solves, see [Problem Space](../02-problem-space/01-problem-space.md).

---

## 0. May 2026 SOTA Gap Closure — Executive Summary

> **Brutal honest assessment**: As of May 2026, EdgeCore covers solid fundamentals (isolation, state, tool governance, identity, scale) but lacks seven features that every SOTA agent platform ships. This section defines what "gap closure" looks like.

See full analysis: [SOTA Assessment](../00-sota-assessment/01-sota-assessment.md)

```
SOTA Gap Closure Target (by end of Phase 4 in updated roadmap)

Gap                          | Current  | Target   | Phase |
-----------------------------|----------|----------|-------|
G1: Ambient/Event Agents     | MISSING  | COMPLETE | P2    |
G2: LLM Gateway (LiteLLM)   | MISSING  | COMPLETE | P2    |
G3: HITL First-Class         | PARTIAL  | COMPLETE | P2    |
G4: Context Compression      | MISSING  | COMPLETE | P2    |
G5: Evaluation Framework     | MISSING  | COMPLETE | P3    |
G6: Multi-modal (Voice/Video)| MISSING  | COMPLETE | P3    |
G7: WASM Stateless Tools     | MISSING  | COMPLETE | P4    |
```

---

## 1. Design Principles for Incremental Delivery

The roadmap follows three rules:

1. **Each phase is independently deployable** — you can stop after any phase and have a working, valuable system.
2. **Each phase reduces a specific risk** — not "add features" but "solve problem X."
3. **Security is never deferred** — every phase includes security controls appropriate for what it enables.

```
Risk Reduction Per Phase

Phase 1: Solve lifecycle risk    (agents can start/stop safely; MicroVM isolation)
Phase 2: Solve SOTA parity risk  (ambient events, LLM gateway, HITL, context mgmt)
Phase 3: Solve tool + quality risk (governed tool access, eval-as-CI, multi-modal)
Phase 4: Solve identity risk     (short-lived delegated credentials, WASM sandbox)
Phase 5: Solve scale + cost risk (file-based state, MicroVM snapshots, quotas)
Phase 6: Solve observability risk (full LGTM, agent quality alerting, A2A orchest.)
```

---

## 2. Phase Summary (Updated for SOTA 2026)

```
Phases Overview

Phase 1: Core Operator + Isolation        ~8 weeks
+------------------------------------------+
| Kubebuilder operator + CRDs             |
| Kata+Firecracker MicroVM runtime        |
| Basic agent lifecycle (start/stop)      |
| Minimal security (NetworkPolicy)        |
+-----------+------------------------------+
            |
            v
Phase 2: State + SOTA Parity              ~8 weeks  [UPDATED]
+------------------------------------------+
| Dapr integration (state + pub/sub)      |
| Session persistence (Redis)             |
| KEDA scale-to-zero (basic triggers)     |
| Agent event bus (Kafka/NATS)            |
| [NEW] Ambient Agent Triggers (G1)       |
| [NEW] LLM Gateway (LiteLLM) (G2)       |
| [NEW] HITL Primitive (G3)              |
| [NEW] Context Compression (G4)         |
+-----------+------------------------------+
            |
            v
Phase 3: Tool Governance + Quality        ~8 weeks  [UPDATED]
+------------------------------------------+
| Kagent MCP Gateway deployment           |
| OPA policy engine integration           |
| Tool registry with RBAC                 |
| Credential injection (basic K8s secrets)|
| [NEW] Evaluation Framework (G5)        |
| [NEW] Multi-modal / Voice Agents (G6)  |
+-----------+------------------------------+
            |
            v
Phase 4: Identity & Access                ~4 weeks
+------------------------------------------+
| Keycloak deployment + config            |
| Short-lived JWT injection               |
| External Secrets Operator               |
| Vault integration                       |
| [NEW] WASM/Spin Stateless Tools (G7)   |
+-----------+------------------------------+
            |
            v
Phase 5: Scale & File State               ~6 weeks
+------------------------------------------+
| JuiceFS + MinIO for file-based state    |
| KEDA advanced triggers (HTTP, Dapr)     |
| MicroVM snapshot/restore               |
| Cost optimization + quotas             |
+-----------+------------------------------+
            |
            v
Phase 6: Observability & Quality          ~8 weeks
+------------------------------------------+
| Full LGTM stack (Grafana+Loki+Tempo)   |
| Agent evaluation pipeline              |
| LLM call tracing + cost dashboards     |
| A2A multi-agent orchestration          |
| Agent quality alerting                 |
+------------------------------------------+
```

---

## 3. Phase 1: Core Operator + Isolation

**Goal**: Deploy any agent as a Kubernetes workload with strong isolation guarantees.

**Deliverables**:
- Kubebuilder v4.4 operator installed in cluster
- `AgentDeployment`, `AgentSession`, `AgentPolicy` CRDs deployed
- Kata+Firecracker runtime class configured
- Basic RBAC and NetworkPolicy for agent namespace
- `edgecore` CLI for basic agent management

**Not included in Phase 1**:
- State persistence (agents are stateless)
- Tool access (no MCP gateway)
- Scale-to-zero (always-on, 1 replica)

**Success criteria**:
- [ ] Agent container starts in a MicroVM within 500ms
- [ ] `kubectl get agentdeployments` shows running agents
- [ ] Agent isolation verified (agent A cannot reach agent B)
- [ ] Agent starts and stops cleanly via CRD changes

**Key components**:

```yaml
# Phase 1 minimal AgentDeployment
apiVersion: edgecore.io/v1
kind: AgentDeployment
metadata:
  name: my-first-agent
  namespace: agents
spec:
  image: my-registry/my-agent:v1
  replicas: 1
  compute:
    runtime: kata-fc
    cpu: "1"
    memory: "2Gi"
  # No state, no tools, no identity — just a running isolated agent
```

---

## 4. Phase 2: State + SOTA Parity [UPDATED]

**Goal**: Agents can maintain state across sessions, communicate via events, AND close the four most critical SOTA gaps (Ambient Agents, LLM Gateway, HITL, Context Compression).

**Deliverables**:
- Dapr v1.14 operator + control plane installed
- Dapr sidecar injected into all agent pods
- Redis state store backend configured
- Kafka/NATS pub/sub backend configured
- KEDA v2.15 installed with basic HTTP trigger
- `AgentSession` CRD functional (session state tracked)
- **[NEW G1] `AmbientAgentTrigger` CRD** — event-driven agents via Dapr pub/sub + KEDA
- **[NEW G2] LiteLLM Proxy** deployed as LLM Gateway with `ModelCatalogEntry` CRD
- **[NEW G3] HITL Primitive** — `AgentDeployment.spec.hitl` + Dapr state + notification hooks
- **[NEW G4] Context Compression** — EdgeCore SDK `compress_history()` + ADK 2.0 `CompactionConfig`

**Success criteria**:
- [ ] Agent survives restart with session state intact
- [ ] Two agents can exchange messages via Dapr pub/sub
- [ ] KEDA scales agent from 0 to 1 on HTTP request
- [ ] Session timeout working (agent scales to 0 after idle)
- [ ] **[G1]** Ambient agent processes 100 events/min without HTTP listener
- [ ] **[G2]** All agents route LLM calls through gateway; cost tracked per agent
- [ ] **[G3]** Agent pauses at HITL checkpoint; resumes after human approval
- [ ] **[G4]** Long-running agent completes 200+ turn conversation without context overflow

**SOTA Item Details**:

### Ambient Agent Trigger (G1)

The `AmbientAgentTrigger` CRD enables event-driven agent execution. See full spec in [Architecture](../03-architecture/01-architecture-overview.md#35-ambientagenttrigger-phase-2) and [Compute Plane](../05-compute-plane/01-compute-plane.md#9-ambient-agent-execution-mode-phase-2).

```yaml
# Minimal example — closes G1
apiVersion: edgecore.io/v1
kind: AmbientAgentTrigger
metadata:
  name: my-trigger
spec:
  agentDeployment: my-background-agent
  triggers:
    - type: pubsub
      pubsubName: agent-pubsub
      topicName: my.events
```

### LLM Gateway (G2)

LiteLLM Proxy deployed as `llm-gateway` service in `edgecore-system`. All agents point `OPENAI_BASE_URL` to the gateway. See full spec in [Architecture](../03-architecture/01-architecture-overview.md#7-llm-gateway-architecture-phase-2).

```bash
# After Phase 2 deployment
$ kubectl get svc -n edgecore-system llm-gateway
NAME          TYPE       CLUSTER-IP    PORT(S)
llm-gateway   ClusterIP  10.0.1.100    4000/TCP
```

### HITL Primitive (G3)

Human-in-the-loop support added to `AgentDeployment`:

```yaml
apiVersion: edgecore.io/v1
kind: AgentDeployment
spec:
  hitl:
    enabled: true
    checkpoints:
      - name: before-destructive-action
        notifyWebhook: https://myapp.com/hitl/approve
        timeoutSeconds: 3600     # 1 hour to respond
        timeoutAction: pause     # or: abort, proceed
```

### Context Compression (G4)

SDK helper + ADK 2.0 native support. See full documentation in [Memory & State](../07-memory-and-state/01-memory-and-state.md#9-context-window-management-sota-2026).

**New components in Phase 2**:

```yaml
# Phase 2: AgentDeployment with state + SOTA features
apiVersion: edgecore.io/v1
kind: AgentDeployment
metadata:
  name: stateful-agent
spec:
  image: my-registry/my-agent:v1
  compute:
    runtime: kata-fc
  state:
    session:
      enabled: true
      backend: dapr-redis
      ttl: 7d
  scaling:
    minReplicas: 0
    maxReplicas: 10
    triggers:
      - type: http
  llm:
    gatewayRef: llm-gateway     # NEW G2: route LLM calls through gateway
    model: claude-sonnet-4      # from ModelCatalogEntry
  hitl:
    enabled: false              # Can be enabled per-agent
```

---

## 5. Phase 3: Tool Governance + Quality [UPDATED]

**Goal**: Agents can access external tools via a governed gateway. Quality is measurable from day one.

**Deliverables**:
- Kagent v0.9 installed in `tools` namespace
- First set of MCP servers registered (Brave Search, GitHub, Filesystem)
- OPA/Gatekeeper v3.18 with base tool policies
- `ToolRegistry` CRD functional
- Credential injection via K8s secrets (pre-ESO)
- **[NEW G5] `AgentEvalJob` CRD** — evals-as-CI, LLM-as-judge, golden datasets
- **[NEW G6] Multi-modal Agent Support** — voice pipeline (STT/agent/TTS), WebSocket routing

**Success criteria**:
- [ ] Agent can call `search_web` tool via Kagent gateway
- [ ] OPA policy correctly blocks unauthorized tool calls
- [ ] Tool call audit log visible in platform logs
- [ ] Rate limiting enforced (test with burst requests)
- [ ] **[G5]** Eval job blocks deployment when quality score < threshold
- [ ] **[G5]** LLM-as-judge scores available in Grafana dashboard
- [ ] **[G6]** Voice agent completes 30s conversation with latency < 500ms

**SOTA Item Details**:

### Evaluation Framework (G5)

The `AgentEvalJob` CRD enables CI-integrated agent quality testing. See full documentation:
- [Observability: Eval Section](../09-observability/01-observability.md#10-agent-evaluation-as-first-class-observability-phase-3)
- [Evaluation Framework](../16-evaluation/01-evaluation.md)

```yaml
# Minimal eval job — closes G5
apiVersion: edgecore.io/v1
kind: AgentEvalJob
metadata:
  name: my-agent-eval
spec:
  agentDeployment: my-agent
  goldenDataset:
    configMapRef: my-agent-golden-dataset
  passThreshold:
    llm_judge: 0.80
  runOnDeploy: true
  output:
    blockDeployment: true
```

### Multi-modal Agents (G6)

Voice and image agent support added in Phase 3. See full documentation in [Multi-modal](../17-multimodal/01-multimodal.md).

```
Voice Agent Architecture (Phase 3):
User <--> WebSocket <--> Istio <--> Voice Agent MicroVM
                                    |  STT: Whisper/Deepgram
                                    |  Agent: LLM reasoning
                                    |  TTS: ElevenLabs/OpenAI TTS
```

**New components in Phase 3**:

```yaml
# Phase 3: AgentDeployment with tool access + eval
apiVersion: edgecore.io/v1
kind: AgentDeployment
metadata:
  name: tool-enabled-agent
spec:
  image: my-registry/my-agent:v1
  tools:
    gateway: kagent-gateway.tools.svc.cluster.local
    allowedTools: [search_web, read_file]
    policy: default-agent-policy
  eval:
    jobRef: my-agent-eval         # NEW G5: link to eval job
    runOnDeploy: true
```

---

## 6. Phase 4: Identity & Access + WASM Tools

**Goal**: Every agent has a cryptographic identity with scoped, short-lived credentials. Stateless tools get sub-millisecond sandboxing via WASM.

**Deliverables**:
- Keycloak v26.1 deployed in `identity` namespace
- OIDC realm `edgecore` configured
- Short-lived JWT injection into MicroVMs
- External Secrets Operator v0.11 installed
- HashiCorp Vault integration (or equivalent)
- Istio PeerAuthentication: STRICT across all namespaces
- **[NEW G7]** `containerd-shim-spin` installed as `wasm-spin` RuntimeClass
- **[NEW G7]** `CLIToolRegistry.spec.runtime: wasm-spin` for stateless tools
- **[NEW G7]** WASM tool cold start verified at < 5ms

**Success criteria**:
- [ ] Agent JWT has 15-minute expiry (verified via token inspection)
- [ ] No hardcoded secrets in any agent image or manifest
- [ ] ESO syncing secrets from Vault on rotation
- [ ] Istio mTLS enforced (test with plaintext rejection)
- [ ] **[G7]** WASM tool cold start < 5ms P99 (vs 200ms for MicroVM)
- [ ] **[G7]** Stateless tool (JSON schema validator) runs in < 1ms per call

---

## 7. Phase 5: Scale & File State

**Goal**: Platform is cost-efficient at scale; file-based agents have persistent state.

**Deliverables**:
- JuiceFS v1.3 CSI driver installed
- MinIO deployed (or external S3 configured)
- Per-user file state isolation (subPath volumes)
- KEDA HTTP Add-on for precise HTTP-triggered scaling
- MicroVM warm pool for reduced cold start (target < 150ms)
- pgvector deployed for semantic memory

**Success criteria**:
- [ ] Nous Hermes agent reads/writes `~/.hermes/` with persistence
- [ ] Agent restarts with full file state restored
- [ ] Cold start P99 < 150ms with warm pool enabled
- [ ] 10 agents idle = 0 CPU + 0 memory (scale-to-zero verified)
- [ ] pgvector semantic memory recall working

---

## 8. Phase 6: Observability & Quality

**Goal**: Full visibility into agent behavior, quality, and cost.

**Deliverables**:
- LGTM stack deployed (Grafana + Loki + Tempo + Mimir)
- OTel Collector DaemonSet configured
- Agent trace model implemented (LLM + tool call spans)
- Cost tracking dashboard (tokens per model, per agent)
- Online evaluation pipeline (10% sampling, LLM judge)
- A2A multi-agent orchestration enabled
- Quality alerting configured

**Success criteria**:
- [ ] Full trace visible in Tempo for any agent turn
- [ ] Cost report generated daily (tokens × model pricing)
- [ ] Quality score alert fires when score < 0.7 for 15 minutes
- [ ] A2A orchestration: 3 agents complete task collaboratively
- [ ] MTTD (mean time to detect agent quality regression) < 30 minutes

---

## 9. MVP Definition

The Minimum Viable Platform is **Phases 1-3 complete**:

```
EdgeCore MVP Feature Set
+----------------------------------------+
|  Deploy any container image as agent   |
|  Kata+Firecracker isolation (security) |
|  Session state (Dapr + Redis)          |
|  Scale to zero when idle (KEDA)        |
|  MCP tool access via Kagent gateway    |
|  OPA policy enforcement                |
|  Basic audit logging                   |
+----------------------------------------+
```

This MVP delivers the core value proposition: **run any agent framework with isolation, state, and governed tool access** — the three things that matter most for production agent deployments.

---

## 10. Phase Dependencies

```
Phase 1 (Operator+Isolation)
    |
    +--> Phase 2 (State) depends on Phase 1 (need operator for CRDs)
    |       |
    |       +--> Phase 3 (Tools) depends on Phase 2 (need Dapr for auth tokens)
    |               |
    |               +--> Phase 4 (Identity) depends on Phase 3 (enhance auth)
    |               |
    |               +--> Phase 5 (Scale) depends on Phase 2 (enhances scaling)
    |
    +--> Phase 6 (Observability) depends on all prior phases
         (makes all other components observable)
```

Note: Phase 4 and Phase 5 can be developed in parallel after Phase 3 completes.

---

## 11. Component Version Matrix (May 2026, Updated for SOTA)

| Component           | Phase | Version  | Notes                             |
|---------------------|-------|----------|-----------------------------------|
| Kubebuilder         | 1     | v4.4     | Operator SDK                      |
| Kata Containers     | 1     | v3.14    | MicroVM runtime                   |
| Firecracker         | 1     | v1.10    | VMM backend for Kata              |
| Istio               | 1     | v1.24    | Service mesh + mTLS               |
| Kyverno             | 1     | v1.13    | Admission policies                |
| Dapr                | 2     | v1.14    | Application infrastructure        |
| KEDA                | 2     | v2.15    | Scale-to-zero autoscaling         |
| Redis               | 2     | v7.4     | Session state backend             |
| Kafka               | 2     | v3.8     | Event streaming                   |
| **LiteLLM Proxy**   | **2** | **v1.72**| **[NEW G2] LLM Gateway**          |
| Kagent              | 3     | v0.9     | MCP gateway + A2A registry        |
| OPA/Gatekeeper      | 3     | v3.18    | Policy engine                     |
| Keycloak            | 4     | v26.1    | Identity provider                 |
| External Secrets    | 4     | v0.11    | Secret sync from vault            |
| **SpinKube Operator**| **4**| **v0.4** | **[NEW G7] WASM/Spin runtime**    |
| JuiceFS             | 5     | v1.3     | Distributed POSIX filesystem      |
| MinIO               | 5     | v5.0     | S3-compatible object storage      |
| pgvector            | 5     | v0.8     | Vector similarity search          |
| OpenTelemetry       | 6     | v1.40    | Full platform tracing             |
| Grafana             | 6     | v11.0    | Dashboards                        |
| Loki                | 6     | v3.2     | Log aggregation                   |
| Tempo               | 6     | v2.6     | Distributed tracing backend       |
| Mimir               | 6     | v2.13    | Long-term metrics storage         |
| **Braintrust**      | **6** | **SaaS** | **[NEW G5] Eval platform**        |

**SOTA parity tracking**:

| SOTA Feature               | Phase | Status (May 2026) |
|----------------------------|-------|-------------------|
| Ambient/Event Agents       | P2    | Planned           |
| LLM Gateway                | P2    | Planned           |
| HITL First-Class           | P2    | Planned           |
| Context Compression        | P2    | Planned           |
| Evaluation Framework       | P3    | Planned           |
| Multi-modal / Voice        | P3    | Planned           |
| WASM Stateless Tools       | P4    | Planned           |

**Cross-references:**
- Architecture decisions: [Architecture Overview](../03-architecture/01-architecture-overview.md)
- Problem definition: [Problem Space](../02-problem-space/01-problem-space.md)
- Why this platform: [Why & Vision](../01-why-and-vision/01-why-and-vision.md)
- Community: [Manifesto](../../MANIFESTO.md)

---

## 12. Roadblocks & Mitigations per Phase

### Phase 1 Roadblocks
| Roadblock | Mitigation |
|-----------|------------|
| Kata Containers kernel compatibility varies across cloud providers | Test matrix covers AWS Nitro + Graviton, GKE, bare metal. Provide cloud-specific runbooks. |
| KEDA HTTP Add-on not yet in KEDA stable release | Ship KEDA HTTP Add-on as a separately versioned dependency. Document upgrade path when it stabilises. |
| Kubebuilder v4.4 reconciliation edge cases at high CRD count | Enforce rate-limiting work queues. Controller integration tests cover >100 concurrent CRDs. |

### Phase 2 Roadblocks
| Roadblock | Mitigation |
|-----------|------------|
| `edgecore_sdk` Python package requires all framework versions to stabilise first | Phase 2 starts only after Phase 1 framework adapters are validated. SDK wraps proven patterns. |
| Keycloak Token Exchange RFC 8693 behind preview flag | Document flag-enablement as a Phase 4 installation prerequisite. Fallback: the Phase 4 TTS service issues scoped transaction tokens while Keycloak preview support catches up. |
| Kagent v0.9 stability for production | EdgeCore maintains a curated fork. v0.9 adds agent sandbox (bwrap), OIDC proxy auth, token-exchange for model auth. Upstream contributions target Kagent v1.0 graduation. |

### Phase 3 Roadblocks
| Roadblock | Mitigation |
|-----------|------------|
| Agent Studio (visual builder) UX requires significant frontend investment | Prioritise CLI-first experience. Studio is a Phase 3 stretch goal, not a hard requirement. |
| Strands SDK v0.x API instability may break Phase 2 adapters | Pin adapter to Strands minor version. Adapter layer absorbs breaking changes. |

### Phase 4 Roadblocks
| Roadblock | Mitigation |
|-----------|------------|
| Multi-cluster federation requires consistent identity across clusters | All clusters share the same Keycloak realm or federate via OIDC discovery. One Keycloak per geo region is acceptable. |
| Go SDK parallel development with Python SDK | Go SDK targets Phase 4 after Python SDK API is stable. No shared code path changes permitted after Phase 3 GA. |

### Phase 5 Roadblocks
| Roadblock | Mitigation |
|-----------|------------|
| `MemoryStore` CRD requires community consensus on schema | RFC process (GitHub Discussion) opens in Phase 4. MemoryStore v1alpha1 targets Phase 5. |
| Evaluation pipeline benchmarks depend on third-party LLM API pricing | Evaluation metrics are model-agnostic (latency, accuracy, cost_per_call). Cost metric uses token counts, not hard-coded prices. |

---

## 13. Frequently Asked Questions

**Q: Is Phase 1 available today?**
> Not in this repository. The current tree contains the conceptual docs and the technical implementation plan; the operator, Helm chart, and runtime controllers still need to be built from the `technical/` phase specs. Phase 1 is considered available only after the Phase 1 success criteria in [technical/01-phase-1-core-operator.md](../../technical/01-phase-1-core-operator.md) pass.

**Q: Will EdgeCore remain open-source through all phases?**
> Yes. Apache 2 License for all core components through all phases. Managed cloud offering (Phase 5+) will be a separate product with enterprise support SLAs. The open-source platform will always be the complete, fully functional self-hosted option.

**Q: What is the upgrade path between phases?**
> Each phase is additive — no destructive schema changes. Phase N+1 adds new CRDs and operators alongside Phase N components. CRD versioning follows `v1alpha1 → v1beta1 → v1` lifecycle. Conversion webhooks maintain backward compatibility.

**Q: Can I use Phase 5 features before Phase 1 is complete?**
> Individual features can be cherry-picked from later phases for specific use cases if the Phase 1 prerequisites are met. The roadmap is descriptive, not prescriptive. Contributions that implement later-phase features are welcome once Phase 1 core is stable.

**Q: What is the commitment to Kagent if it gets abandoned upstream?**
> EdgeCore maintains a curated fork. The MCP+K8s pattern (MCPServer CRD + tool routing) is independent of the Kagent binary. If Kagent is abandoned, the operator and CRDs can be re-implemented in the EdgeCore codebase with minimal agent-facing changes.

---

## 15. Official Resources

> All components referenced in this roadmap are open source. Links verified May 2026.

### Phase 1 Dependencies (Core Platform)

| Component | Official Link | Roadmap Role |
|-----------|--------------|-------------|
| Kata Containers | [katacontainers.io](https://katacontainers.io/) | MicroVM runtime; CNCF Graduated |
| Firecracker VMM | [firecracker-microvm.github.io](https://firecracker-microvm.github.io/) | VMM backend for Kata |
| KEDA | [keda.sh](https://keda.sh/) | Scale-to-zero autoscaling; v2.19+ |
| Dapr | [dapr.io](https://dapr.io/) | State + pub/sub; v1.14+ |
| Kagent | [kagent.dev](https://kagent.dev/) | MCP+A2A gateway; v0.9+ |
| Istio | [istio.io](https://istio.io/) | Service mesh; v1.24+ |
| Keycloak | [keycloak.org](https://www.keycloak.org/) | Identity; v26.1+ |
| Kubebuilder | [book.kubebuilder.io](https://book.kubebuilder.io/) | Operator framework; v4.4 |

### Phase 2 Targets (G1-G4 Gap Closure)

| Deliverable | Reference | Gap |
|------------|-----------|-----|
| AmbientAgentTrigger CRD | [Compute Plane doc](../05-compute-plane/01-compute-plane.md) | G1 |
| LiteLLM Proxy integration | [docs.litellm.ai/docs/proxy/quick_start](https://docs.litellm.ai/docs/proxy/quick_start) | G2 |
| HITL ApprovalRequest CRD | [Architecture doc sec 3.6](../03-architecture/01-architecture-overview.md) | G3 |
| Context compression | [Memory & State doc sec 9](../07-memory-and-state/01-memory-and-state.md) | G4 |

### Phase 3+ Targets (G5-G7)

| Deliverable | Reference | Gap |
|------------|-----------|-----|
| AgentEvalJob CRD | [Evaluation doc](../16-evaluation/01-evaluation.md) | G5 |
| Multi-modal pipeline | [Multi-modal doc](../17-multimodal/01-multimodal.md) | G6 |
| WASM/Spin tooling | [Compute Plane sec 10](../05-compute-plane/01-compute-plane.md) | G7 |

### Protocol References

| Protocol | Official Link | Target Version |
|----------|--------------|---------------|
| MCP | [modelcontextprotocol.io/specification/2025-11-25](https://modelcontextprotocol.io/specification/2025-11-25) | 2025-11-25 |
| A2A | [github.com/a2aproject/A2A](https://github.com/a2aproject/A2A) | v1.0.0 (LF Project) |
