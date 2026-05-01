# 00 — WHY & First Principles

> **This document governs all phases. Read it before implementing anything.**
>
> **Cross-refs (docs/):** [Manifesto](../MANIFESTO.md) | [Why & Vision](../docs/01-why-and-vision/01-why-and-vision.md) | [Problem Space](../docs/02-problem-space/01-problem-space.md) | [Architecture](../docs/03-architecture/01-architecture-overview.md)
>
> **Cross-refs (technical/):** [Phase 1](./01-phase-1-core-operator.md) | [Phase 2](./02-phase-2-state-parity.md) | [Phase 3](./03-phase-3-gateway-quality.md) | [Phase 4](./04-phase-4-identity.md) | [Phase 5](./05-phase-5-scale-state.md) | [Phase 6](./06-phase-6-observability.md)

---

## 1. WHY — Starting From First Principles

> "If you do not know WHY you are building something, every design decision is arbitrary."

### 1.1 The Root Problem

AI agents in production (May 2026) have five structural failure modes. These are not theoretical — they caused real production failures at scale. Every phase of EdgeCore's implementation addresses at least one:

```
+---+---------------------------+-----------------------------------------+
| # | Failure Mode              | EdgeCore Response                       |
+---+---------------------------+-----------------------------------------+
| 1 | Vendor lock-in            | Self-hosted Kubernetes, Apache 2.0      |
|   | (can't escape cloud)      | Open CRDs, open protocols (MCP, A2A)   |
+---+---------------------------+-----------------------------------------+
| 2 | Security theater          | Kata+Firecracker: hardware VM per agent |
|   | (container escapes)       | Not "stronger containers" — actual VMs  |
+---+---------------------------+-----------------------------------------+
| 3 | Framework fragmentation   | Agent contract = container + /health    |
|   | (ADK vs LangGraph)        | Protocol = MCP + A2A. No framework SDK |
+---+---------------------------+-----------------------------------------+
| 4 | Observability blindness   | OTel span on every LLM call + tool call|
|   | (can't debug agents)      | Braintrust evals on every merge        |
+---+---------------------------+-----------------------------------------+
| 5 | Cost spirals              | KEDA minReplicas=0: agents sleep free   |
|   | (idle agents burn money)  | Wake in <300ms via MicroVM pool         |
+---+---------------------------+-----------------------------------------+
```

**See:** [Manifesto § The Five Structural Problems](../MANIFESTO.md) and [Problem Space § Seven Hard Problems](../docs/02-problem-space/01-problem-space.md)

### 1.2 Why Self-Hosted? Why Kubernetes?

The managed alternatives (AWS Bedrock AgentCore, Google Agent Engine, Azure AI Foundry) are technically excellent. They fail on:

```
+-------------------------+------------------+------------------+----------------+
| Requirement             | AWS AgentCore    | Google Agent Eng | EdgeCore       |
+-------------------------+------------------+------------------+----------------+
| Vendor independence     | NO               | NO               | YES            |
| Air-gap / on-prem       | NO               | NO               | YES            |
| Data sovereignty        | PARTIAL          | PARTIAL          | FULL           |
| Any framework           | Partial          | ADK-preferred    | YES            |
| Custom isolation model  | NO               | NO               | YES (Kata+FC)  |
| Apache 2.0 license      | NO               | NO               | YES            |
| Cost at scale           | $$$$             | $$$$             | $ (infra only) |
+-------------------------+------------------+------------------+----------------+
```

Kubernetes is chosen because:
- It is the only infrastructure abstraction that runs identically on AWS EKS, GKE, AKS, and on-prem bare metal.
- Operator pattern (CRDs + controllers) is the proven mechanism for managing stateful, long-running workloads.
- CNCF ecosystem (KEDA, Dapr, Istio, OPA, OTel Collector) provides all cross-cutting concerns without vendor lock-in.

**See:** [Why & Vision § Why These Are Not Enough](../docs/01-why-and-vision/01-why-and-vision.md)

---

## 2. The Six Governing Principles

These are **constraints**, not guidelines. Violating them requires a documented exception.

### P1 — Framework Agnosticism

```
The platform MUST NOT contain a single import of any agent framework library.
```

**Why:** Frameworks change every 6–12 months. ADK → LangGraph → CrewAI → next year's winner. A platform tied to a framework becomes obsolete when the framework does.

**Concrete rule:** `operator/`, `gateway/`, `policies/` contain zero occurrences of `google-adk`, `langchain`, `crewai`, `strands`, `openai-agents` as import paths.

**Mechanism:** Agent contract (Section 4) defines the only interface.

### P2 — Defense in Depth (4 Independent Layers)

```
No single security layer is trusted completely.
Each layer must be independent — bypassing one does not bypass others.
```

```
Layer 4: Semantic Guardrails (Llama Guard / content classifier)
           ↑ only stops prompt injection
Layer 3: OPA/Rego policy (authorized tools per agent/user pair)
           ↑ only stops unauthorized calls
Layer 2: Istio mTLS + AuthorizationPolicy (network identity)
           ↑ only stops unauthenticated traffic
Layer 1: Kata+Firecracker MicroVM (kernel-level isolation)
           ↑ only stops kernel-level escapes
```

**Why:** A single layer means one bypass = total compromise. Agents call payment APIs, send emails, write code — the blast radius of a compromise is real-world.

### P3 — Scale-to-Zero by Default

```
Every AgentDeployment MUST have minReplicas: 0 unless a documented operational
justification is filed as a YAML comment in the CRD.
```

**Why:** Agent workloads are bursty. An always-on fleet of 50 agents at $4/hr each = $4,380/month in idle compute. At scale, this kills projects.

**Mechanism:** KEDA `ScaledObject` with `minReplicaCount: 0`, paired with a warm MicroVM pool (Phase 5) for cold start mitigation.

### P4 — Observable by Default

```
Every LLM call and every tool call MUST emit an OTel span before Phase 1 is done.
No span = no deployment gate pass.
```

**Why:** Agents that return wrong answers with no trace are undebuggable. "My agent is hallucinating" is not actionable without a reasoning chain trace.

**Mechanism:** `OTEL_EXPORTER_OTLP_ENDPOINT` injected into every MicroVM by the operator. Platform-level spans emitted at the agent container boundary.

### P5 — DRY Infrastructure

```
State → Dapr (once)
Auth  → Keycloak + SPIFFE (once)
Trace → OTel Collector (once)
Tools → Kagent Gateway (once)

No agent re-implements these. No framework-specific duplicate.
```

**Why:** N agent frameworks × M infrastructure concerns = N×M implementations. That is unmaintainable. Platform provides concerns once via env vars and sidecars; agents consume them.

**Mechanism:** Dapr sidecar injected by annotation, Istio sidecar injected by mesh, OTel endpoint injected by operator webhook.

### P6 — Quality Gate by Default

```
An AgentDeployment CANNOT be promoted to production namespace without a passing
AgentEvalJob result attached to its latest version hash.
```

**Why:** Without evals, quality degrades silently with every model upgrade, prompt change, or tool update. By the time users notice, weeks of bad output have been produced.

**Mechanism:** CI/CD pipeline gate that checks `AgentEvalJob.status.latestRun.passed == true` before `kubectl apply` to `prod` namespace (Phase 3).

---

## 3. The Agent Container Contract

This is the **only** interface between an agent and the EdgeCore platform. It must never change in a backwards-incompatible way.

```
+==================================================================+
|                AGENT CONTAINER CONTRACT v1                       |
|                                                                  |
|  REQUIRED — no exceptions                                        |
|  +------------------------------+                                |
|  | HTTP GET /health             |  → 200 OK when ready           |
|  | HTTP GET /health/live        |  → 200 OK when alive           |
|  | HTTP GET /health/ready       |  → 200 OK when ready           |
|  +------------------------------+                                |
|                                                                  |
|  INJECTED BY PLATFORM (env vars — agent reads, does not set)     |
|  +------------------------------+                                |
|  | OTEL_EXPORTER_OTLP_ENDPOINT  |  Traces to collector           |
|  | AGENT_SESSION_ID             |  Ulid-format session ID        |
|  | AGENT_DEPLOYMENT_NAME        |  Name of AgentDeployment CRD   |
|  | AGENT_IDENTITY_TOKEN         |  15-min JWT from Keycloak      |
|  | POD_NAMESPACE                |  K8s namespace                 |
|  | POD_NAME                     |  K8s pod name                  |
|  | DAPR_HTTP_PORT               |  8500 (sidecar, DRY state)     |
|  | DAPR_GRPC_PORT               |  50001 (sidecar, DRY state)    |
|  | MCP_GATEWAY_URL              |  Kagent gateway endpoint       |
|  +------------------------------+                                |
|                                                                  |
|  OPTIONAL — expose if the agent supports them                    |
|  +------------------------------+                                |
|  | :8080/mcp                    |  MCP server (tool sharing)    |
|  | :8081/a2a                    |  A2A server (agent-to-agent)  |
|  | :9090/metrics                |  Prometheus metrics (optional) |
|  +------------------------------+                                |
|                                                                  |
|  ENFORCED BY ADMISSION WEBHOOK — operator rejects violations     |
|  +------------------------------+                                |
|  | resources.requests CPU+MEM   |  Must be set                   |
|  | resources.limits CPU+MEM     |  Must be set                   |
|  | spec.compute.runtime         |  Must be kata-fc or gvisor     |
|  |                              |  (runc only in dev namespace)  |
|  +------------------------------+                                |
+==================================================================+
```

**Why minimal?** The contract is intentionally small. An agent that does nothing but expose `/health` and accept OTel env vars is a valid platform citizen. Every additional requirement is a framework lock-in by another name. See [Architecture § Agent Container Contract](../docs/03-architecture/01-architecture-overview.md).

---

## 4. CRD Namespace and Versioning Strategy

All EdgeCore CRDs live under the API group `edgecore.io/v1`.

**Versioning rule:** Once `v1` is released (Phase 1 completion), it is immutable. New fields are additive only. Breaking changes require `v2` with a migration controller.

```
API Group: edgecore.io
Versions:  v1 (stable after Phase 1), v1alpha1 (pre-Phase-1 iteration)

CRDs introduced per phase:
  Phase 1:  AgentDeployment, AgentSession, AgentPolicy
  Phase 2:  AmbientAgentTrigger, ModelCatalogEntry
  Phase 3:  AgentEvalJob, CLIToolRegistry, CLIToolBinding, ToolRegistry
  Phase 4:  DelegatedCredential, TaskScope, AgentAPIKey
  Phase 5:  AgentWorkspace, CodingAgentDeployment
  Phase 6:  AgentCatalogEntry, AgentExpositionBinding,
            AgentAccessPolicy, AgentBinding
```

---

## 5. Helm Chart Strategy

One Helm chart umbrella: `charts/edgecore/`. Sub-charts as dependencies.

```
charts/edgecore/
  Chart.yaml                 ← apiVersion: v2, name: edgecore
  values.yaml                ← Single source of truth
  values-dev.yaml            ← Development overrides (runc, no mesh)
  values-prod.yaml           ← Production template
  templates/
    operator/
    dapr/
    keda/
    kagent/
    keycloak/
    lgtm/
  charts/                    ← Sub-chart dependencies
    dapr/
    keda/
    kagent/
    cert-manager/
    external-secrets/
```

**Why one chart?** Multiple charts that must be installed in sequence are a deployment anti-pattern. Helm's dependency mechanism handles ordering. Single `helm upgrade --install` for the entire platform.

**Critical pattern — graduated install:**

```bash
# Phase 1 only
helm upgrade --install edgecore charts/edgecore \
  --set phase=1 \
  --values charts/edgecore/values.yaml

# Phase 1 + 2
helm upgrade --install edgecore charts/edgecore \
  --set phase=2 \
  --values charts/edgecore/values.yaml
```

The `phase` value gates which sub-charts are enabled. Phase N includes all phases ≤ N.

---

## 6. Go Module and Repository Layout

```bash
# Operator module
module github.com/edgecore-io/edgecore
go 1.24

# Key dependencies (Phase 1)
require (
  sigs.k8s.io/controller-runtime  v0.19.x  # Kubebuilder runtime
  k8s.io/api                       v0.31.x  # Kubernetes API types
  k8s.io/apimachinery              v0.31.x  # Kubernetes API machinery
  k8s.io/client-go                 v0.31.x  # Kubernetes client
  sigs.k8s.io/controller-tools    v0.16.x  # CRD generation markers
)
```

**Why Go?** The Kubernetes operator ecosystem (Kubebuilder, controller-runtime, controller-gen) is Go-native. Writing the operator in Python or TypeScript would require bridging abstractions that add bugs and remove type safety.

---

## 7. Local Development Contract

Developers MUST be able to run the platform in < 60 seconds on a MacBook M-series with OrbStack installed.

```
Dev Stack (non-negotiable)
+--------------------------------------------+
| OrbStack (replaces Docker Desktop + KVM)   |
| K3S (Kubernetes, single node)              |
| Skaffold (hot reload, no image rebuild)    |
| Helm (charts/edgecore/ with values-dev.yaml)|
+--------------------------------------------+
| NOT in dev mode:                           |
|   - Kata+Firecracker (runc instead)        |
|   - Istio full mesh (plain HTTP instead)   |
|   - Keycloak (dev OIDC stub instead)       |
|   - Full LGTM (Jaeger + Prometheus instead)|
+--------------------------------------------+
| SAME in dev mode (no substitutions):       |
|   - Operator (same CRDs, same reconcilers) |
|   - Dapr (same state API)                  |
|   - OPA (same policies)                    |
|   - Kagent (same MCP/A2A gateway)          |
|   - Agent contract (same env vars)         |
+--------------------------------------------+
```

**See:** [Local Dev doc](../docs/15-local-dev/01-local-dev.md)

---

## 8. Security Baseline (All Phases)

These controls apply from Phase 1 onward. They are never optional:

### 8.1 Pod Security

```yaml
# Applied to all agent namespaces
apiVersion: v1
kind: Namespace
metadata:
  name: agents
  labels:
    pod-security.kubernetes.io/enforce: restricted
    pod-security.kubernetes.io/enforce-version: latest
```

### 8.2 Network Policy Baseline

```yaml
# Default deny-all for agent namespace (Phase 1)
apiVersion: networking.k8s.io/v1
kind: NetworkPolicy
metadata:
  name: default-deny-all
  namespace: agents
spec:
  podSelector: {}          # All pods
  policyTypes:
    - Ingress
    - Egress
  # No ingress or egress rules = deny all
```

Allowlist rules added per-component as they are deployed.

### 8.3 RBAC Baseline

```yaml
# Operator service account — only what it needs
apiVersion: rbac.authorization.k8s.io/v1
kind: ClusterRole
metadata:
  name: edgecore-operator
rules:
  - apiGroups: ["edgecore.io"]
    resources: ["agentdeployments", "agentsessions", "agentpolicies"]
    verbs: ["get", "list", "watch", "create", "update", "patch", "delete"]
  - apiGroups: ["apps"]
    resources: ["deployments"]
    verbs: ["get", "list", "watch", "create", "update", "patch", "delete"]
  - apiGroups: [""]
    resources: ["pods", "services", "configmaps"]
    verbs: ["get", "list", "watch", "create", "update", "patch", "delete"]
  - apiGroups: [""]
    resources: ["secrets"]
    verbs: ["get", "list", "watch"]   # read only — operator never writes secrets
```

### 8.4 OWASP Top 10 Mitigations

| OWASP # | Threat                      | EdgeCore Control               |
|---------|-----------------------------|-------------------------------|
| A01     | Broken Access Control       | OPA default-deny per tool call |
| A02     | Cryptographic Failures      | mTLS everywhere (Istio), ESO secrets |
| A03     | Injection                   | CLI tool sandboxing (gVisor), prompt injection scanner (Layer 4) |
| A04     | Insecure Design             | Defense-in-depth pyramid       |
| A05     | Security Misconfiguration   | Kyverno admission policies     |
| A06     | Vulnerable Components       | Trivy image scanning in CI     |
| A07     | Auth Failures               | SPIFFE workload identity, OIDC |
| A08     | Software Integrity          | SBOM generation (syft), cosign image signing |
| A09     | Logging Failures            | OTel mandatory, no opt-out    |
| A10     | SSRF                        | NetworkPolicy egress whitelist |

---

## 9. The Agent Deployment Lifecycle (North Star)

This is the end state that all phases build toward. Use it as the "north star" when making design decisions in each phase:

```
Developer writes agent code
         |
         v
docker build + push → registry
         |
         v
kubectl apply -f agent-deployment.yaml    (AgentDeployment CRD)
         |
         v
Operator reconciles:
  1. Creates Deployment with Kata-FC RuntimeClass
  2. Injects OTEL_EXPORTER_OTLP_ENDPOINT via webhook
  3. Attaches Dapr + Istio sidecars via annotations
  4. Requests SPIFFE SVID from Istio CA
  5. Registers agent in AgentCatalog
  6. Creates KEDA ScaledObject (minReplicas=0)
  7. Configures Kagent routing for MCP/A2A
         |
         v
Agent ready: kubectl get agentdeployments
  NAME             FRAMEWORK   STATUS    REPLICAS   COLD-START
  research-agent   langgraph   Ready     0          ~250ms
         |
         v
User sends request → Agent wakes (KEDA)
         |
         v
Request flows through Kagent Gateway
         |
         v
OPA authorizes tool calls
         |
         v
OTel spans flow to Tempo
         |
         v
AgentEvalJob scores output quality
```

---

## Checklist: Before Starting Any Phase

- [ ] OrbStack installed and running (`orbstack status`)
- [ ] K3S cluster running (`kubectl cluster-info`)
- [ ] Go 1.24+ installed (`go version`)
- [ ] Kubebuilder installed (`kubebuilder version`)
- [ ] Helm 3.14+ installed (`helm version`)
- [ ] Skaffold 2.x installed (`skaffold version`)
- [ ] `kubectl` pointing to correct cluster (`kubectl config current-context`)
- [ ] `edgecore.io` API group not already registered (`kubectl api-resources | grep edgecore`)
- [ ] This document re-read and understood

---

*Next:* [Phase 1 — Core Operator + MicroVM Isolation](./01-phase-1-core-operator.md)
