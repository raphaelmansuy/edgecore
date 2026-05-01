# Architecture Overview: EdgeCore Platform Design

> **Cross-refs:** [Manifesto](../../MANIFESTO.md) | [SOTA Assessment](../00-sota-assessment/01-sota-assessment.md) | [Why & Vision](../01-why-and-vision/01-why-and-vision.md) | [Problem Space](../02-problem-space/01-problem-space.md) | [Compute Plane](../05-compute-plane/01-compute-plane.md) | [Security](../08-security-and-identity/01-security-and-identity.md) | [Agent Exposition](../12-agent-exposition/01-agent-exposition.md) | [Agent Catalog](../13-agent-catalog/01-agent-catalog.md) | [Evaluation](../16-evaluation/01-evaluation.md) | [Multi-modal](../17-multimodal/01-multimodal.md) | [Local Development](../15-local-dev/01-local-dev.md) | [**BYOA Guide**](../18-byoa/01-byoa.md)

---

## WHY: Architecture Decisions Have Permanent Consequences

Every architectural choice made here will be the most expensive to reverse later. This document justifies each of the seven layers and the CRD schema by tracing each decision to a specific first principle. A "just build it quickly" architecture without these constraints produces a platform that handles the simple 80% beautifully and fails catastrophically at the enterprise 20% (multi-tenancy, data sovereignty, security audits, framework upgrades).

For the first principles that govern all decisions, see Section 0 below. For how these layers are implemented at runtime, see [Compute Plane](../05-compute-plane/01-compute-plane.md).

---

## 0. First Principles

The EdgeCore architecture is governed by six principles derived from first principles of distributed systems and AI platform design:

| # | Principle | Constraint it Resolves | Concrete Decision |
|---|-----------|----------------------|-------------------|
| P1 | **Framework Agnosticism** | Vendor lock-in to single AI framework | 7-layer architecture; framework runs in Layer 4 only — no framework SDK in platform layers |
| P2 | **Defense in Depth** | Single-layer security fails at scale | Security enforced at 4 independent layers (MicroVM / mTLS+OPA / Keycloak / Kyverno) — each layer orthogonal |
| P3 | **Scale-to-Zero by Default** | Idle agents waste compute | KEDA-managed Deployments with minReplicas=0; warm pool for cold start mitigation |
| P4 | **Observable by Default** | Blind agents cannot be debugged or improved | OTel instrumentation emitted at platform boundary; frameworks opt into richer spans |
| P5 | **DRY Infrastructure** | State, auth, and tracing re-implemented per agent | State→Dapr, Auth→Keycloak+SPIFFE, Traces→OTel Collector — platform provides once, agents consume via env vars |
| P6 | **Quality by Default** | Agents deployed without evaluation gates | AgentEvalJob (Phase 3) is the graduation criterion for production promotion |

---

## 1. Architectural Layers

EdgeCore is organized into seven horizontal layers. Each layer has a single responsibility and communicates with adjacent layers through well-defined interfaces.

```
+========================================================================+
|                     EXTERNAL WORLD                                     |
|  Users / Upstream Systems / Webhooks / Event Streams                   |
+========================================================================+
           |                    |                     |
           v                    v                     v
+----------+---------+  +-------+--------+  +---------+--------+
|    INGRESS LAYER   |  |  MESSAGE BUS   |  |  AGENT API GW    |
| Istio Gateway      |  |  NATS / Kafka  |  |  REST / gRPC     |
| TLS termination    |  |  Dapr Pub/Sub  |  |  A2A Protocol    |
+--------------------+  +----------------+  +------------------+
           |                    |                     |
           +--------------------+---------------------+
                                |
+==============================-v-==============================+
|                      CONTROL PLANE                            |
|                                                               |
|  +------------------+   +------------------+                 |
|  |  Agent Operator  |   | Session Manager  |                 |
|  |  (Kubebuilder)   |   | (CRD controller) |                 |
|  +------------------+   +------------------+                 |
|                                                               |
|  CRDs:  AgentDeployment | AgentSession | AgentPolicy         |
|         ToolRegistry   | CLIToolRegistry | CLIToolBinding    |
|         AgentCatalogEntry | AgentBinding | ModelCatalogEntry |
|         AgentExpositionBinding | AgentAccessPolicy | AgentAPIKey |
|         DelegatedCredential | TaskScope (Phase 4)            |
|         AmbientAgentTrigger (Phase 2)                        |
|         AgentEvalJob (Phase 3)                               |
|         CodingAgentDeployment (Phase 5) | AgentWorkspace (P5)|
+===============================================================+
                                |
                    (Reconcile -> Create Pods)
                                |
+===============================v===============================+
|                      COMPUTE PLANE                            |
|                                                               |
|  +---------------------------+  +---------------------------+  |
|  |  Agent MicroVM (Kata+FC)  |  |  Agent MicroVM (Kata+FC)  |  |
|  |  +---------------------+ |  |  +---------------------+ |  |
|  |  | Agent Container     | |  |  | Agent Container     | |  |
|  |  | (ADK/LangGraph/etc) | |  |  | (CrewAI/OpenAI/etc) | |  |
|  |  +---------------------+ |  |  +---------------------+ |  |
|  |  | Dapr Sidecar        | |  |  | Dapr Sidecar        | |  |
|  |  | Istio Sidecar       | |  |  | Istio Sidecar       | |  |
|  |  | OTel Collector      | |  |  | OTel Collector      | |  |
|  +---------------------------+  +---------------------------+  |
|                                                               |
|  Controlled by: KEDA (scale) + Operator (lifecycle)          |
+===============================================================+
                                |
+===============================v===============================+
|                       SERVICE MESH                            |
|                                                               |
|  +----------------+  +----------------+  +----------------+  |
|  | Istio mTLS     |  | Traffic Policy |  | Circuit Break  |  |
|  | All pods       |  | AuthZ policies |  | Retry logic    |  |
|  +----------------+  +----------------+  +----------------+  |
+===============================================================+
                                |
+===============================v===============================+
|                      LLM GATEWAY LAYER  [Phase 2]            |
|                                                               |
|  +------------------+  +----------------+  +--------------+  |
|  | LiteLLM Proxy    |  | Model Catalog  |  | Cost Tracker |  |
|  | 100+ providers   |  | CRD-managed    |  | Per-agent $  |  |
|  | Rate limiting    |  | Approved models|  | Budget alerts|  |
|  +------------------+  +----------------+  +--------------+  |
|                                                               |
|  Agents talk to gateway, not directly to providers           |
|  Cost attribution, fallback, caching all handled here        |
+===============================================================+
                                |
+===============================v===============================+
|                    PLATFORM SERVICES                          |
|                                                               |
|  +----------+  +---------+  +----------+  +-------------+    |
|  | GATEWAY  |  | MEMORY  |  | IDENTITY |  | OBSERVABILITY|   |
|  | Kagent   |  | Dapr    |  | Keycloak |  | OTel + LGTM |   |
|  | MCP/A2A  |  | pgvector|  | ESO      |  | Grafana     |   |
|  +----------+  +---------+  +----------+  +-------------+    |
|                                                               |
|  +----------+  +---------+  +----------+                      |
|  | POLICY   |  | STORAGE |  | EVAL     |  [Phase 3]           |
|  | OPA      |  | CSI/S3  |  | Braintrust|                    |
|  | Kyverno  |  | JuiceFS |  | LLM-judge|                     |
|  +----------+  +---------+  +----------+                      |
+===============================================================+
```

> **May 2026 gaps**: LLM Gateway Layer (G2) is a **Phase 2** item. Eval Layer (G5) is a **Phase 3** item. Both are shown in the target architecture but not yet implemented. See [SOTA Assessment](../00-sota-assessment/01-sota-assessment.md) for gap analysis.

---

## 2. The Agent Container Contract

The **single most important architectural decision**: the minimal interface between an agent and the platform.

Any container image that satisfies this contract can be deployed on EdgeCore, regardless of framework.

```
+-------------------------------------------------------------------+
|                 AGENT CONTAINER CONTRACT v1                       |
+-------------------------------------------------------------------+
|                                                                   |
|  REQUIRED:                                                        |
|  +--------------------+                                           |
|  | GET /health        |  Returns 200 when agent is ready          |
|  | GET /health/live   |  Returns 200 when process is alive        |
|  | GET /health/ready  |  Returns 200 when ready to accept tasks   |
|  +--------------------+                                           |
|                                                                   |
|  REQUIRED via ENV:                                                |
|  +--------------------+                                           |
|  | OTEL_EXPORTER_OTLP_ENDPOINT  Traces to platform collector     |
|  | AGENT_SESSION_ID             Injected by operator             |
|  | AGENT_IDENTITY_TOKEN         JWT from Keycloak               |
|  +--------------------+                                           |
|                                                                   |
|  OPTIONAL:                                                        |
|  +--------------------+                                           |
|  | :8080/mcp          |  Expose MCP server (for tool sharing)    |
|  | :8081/a2a          |  Expose A2A server (agent-to-agent)      |
|  | Dapr SDK           |  State, pub/sub, service invocation      |
|  +--------------------+                                           |
|                                                                   |
+-------------------------------------------------------------------+
```

This is intentionally minimal. An agent that does nothing but expose `/health` is a valid platform citizen.

---

## 3. Core Custom Resource Definitions (CRDs)

### 3.1 AgentDeployment

Defines what an agent is and how to run it.

```yaml
apiVersion: edgecore.io/v1
kind: AgentDeployment
metadata:
  name: research-agent
  namespace: agents
spec:
  # The container image containing the agent
  image: my-registry/research-agent:v1.2.3
  
  # Which framework (for platform hints, not enforcement)
  framework: langgraph   # adk | crewai | strands | hermes | custom
  
  # Compute profile
  compute:
    runtime: kata-fc         # kata-fc | kata | runc (dev only)
    cpu: "2"
    memory: "4Gi"
    
  # Scaling policy
  scaling:
    minReplicas: 0           # True scale-to-zero
    maxReplicas: 50
    scaleUpTrigger:
      http:
        threshold: 1
      dapr:
        topic: agent.tasks.research
        
  # Which tools this agent is allowed to use
  toolPolicy:
    allowedTools:
      - name: web-search
        params:
          maxResultsPerCall: 10
      - name: code-executor
        params:
          maxExecutionSeconds: 60
    deniedTools:
      - name: email-sender   # Blocked by default
      
  # Memory configuration
  memory:
    session:
      enabled: true
      provider: dapr-redis
    persistent:
      enabled: true
      type: file-volume      # For Hermes-style agents
      mountPath: /home/agent/.hermes
      
  # Identity binding
  identity:
    serviceAccount: research-agent-sa
    keycloakClient: research-agent
```

### 3.2 AgentSession

Represents a live or sleeping agent interaction.

```yaml
apiVersion: edgecore.io/v1
kind: AgentSession
metadata:
  name: session-abc123
  namespace: agents
spec:
  agentDeployment: research-agent
  userId: user-456
  ttlSeconds: 3600           # Auto-cleanup after 1 hour of inactivity
  
status:
  phase: sleeping            # running | sleeping | terminated
  podName: research-agent-xyz
  lastActiveAt: "2026-05-01T10:30:00Z"
  stateRef: s3://edgecore-state/sessions/session-abc123
```

### 3.3 AgentPolicy

Fine-grained policies evaluated on every tool call.

```yaml
apiVersion: edgecore.io/v1
kind: AgentPolicy
metadata:
  name: research-agent-policy
  namespace: agents
spec:
  agentDeployment: research-agent
  rules:
    - id: rate-limit-search
      description: "Limit web searches to 100/hour per session"
      tool: web-search
      effect: allow
      conditions:
        rateLimitPerSession: 100/hour
        
    - id: block-pii-extraction
      description: "Block attempts to extract user PII"
      tool: "database-*"
      effect: deny
      conditions:
        semanticMatch: "extract user personal information"
```

### 3.4 ToolRegistry

A registry of available MCP tools.

```yaml
apiVersion: edgecore.io/v1
kind: ToolRegistry
metadata:
  name: platform-tools
  namespace: edgecore-system
spec:
  tools:
    - name: web-search
      description: "Search the web using Brave Search API"
      mcpServer:
        image: brave-mcp:v1.0
        credentialRef: brave-search-credentials
      rateLimit:
        requestsPerMinute: 60
        
    - name: code-executor
      description: "Execute Python/JavaScript/Go code in sandbox"
      mcpServer:
        image: gvisor-code-executor:v2.0
        runtime: gvisor        # Extra sandboxing for code execution
```

### 3.5 AmbientAgentTrigger [Phase 2]

Defines event-driven (ambient) agent execution. An ambient agent wakes up when an event arrives — no HTTP request required.

```yaml
apiVersion: edgecore.io/v1
kind: AmbientAgentTrigger
metadata:
  name: order-processor-trigger
  namespace: agents
spec:
  # Which AgentDeployment to invoke
  agentDeployment: order-processor
  
  # Trigger sources (Dapr-abstracted message bus)
  triggers:
    - type: pubsub
      pubsubName: agent-pubsub      # Dapr component name
      topicName: orders.new         # Topic to subscribe to
      concurrency: 5                # Max concurrent invocations
      
    - type: cron
      schedule: "0 * * * *"         # Run every hour
      
    - type: webhook
      path: /trigger/orders         # Exposed at platform ingress
      
  # Session lifecycle per event
  session:
    autoCreate: true                # Create session per event
    ttlSeconds: 300                 # Sessions expire after 5min
    
  # Result routing (where to send agent output)
  output:
    pubsubName: agent-pubsub
    topicName: orders.processed
```

```
Ambient Agent Execution Flow
+------------------+     +-------------------+     +------------------+
| Event Source     |     | Dapr Pub/Sub      |     | Operator         |
| (NATS/Kafka/     |---->| Topic:            |---->| watches topic    |
|  Cron/Webhook)   |     | orders.new        |     | creates session  |
+------------------+     +-------------------+     +--------+---------+
                                                            |
                                                            v
+------------------+     +-------------------+     +--------+---------+
| Agent publishes  |<----| Result routed     |<----| Agent runs       |
| to output topic  |     | via Dapr pub/sub  |     | processes event  |
+------------------+     +-------------------+     +------------------+
```

### 3.6 ApprovalRequest [Phase 2] — G3: HITL First-Class

> **Gap**: G3 — Human-in-the-Loop first-class support. See [SOTA Assessment G3](../00-sota-assessment/01-sota-assessment.md) and [Roadmap Phase 2 HITL](../10-roadmap/01-roadmap.md).

Enables a running agent to pause, emit a structured approval request, and resume after a human approves or rejects. Works identically across all supported frameworks (ADK, LangGraph, CrewAI, OpenAI Agents SDK).

```yaml
apiVersion: edgecore.io/v1
kind: ApprovalRequest
metadata:
  name: delete-customer-data-approval-7f3a
  namespace: agents
spec:
  # Which agent session is waiting
  agentDeployment: data-cleanup-agent
  sessionId: "sess-7f3a-2026-05-15"

  # What the agent wants approval for
  action:
    toolName: "delete_customer_records"
    args:
      customerId: "cust-12345"
      recordType: "all"
    risk: HIGH                        # LOW | MEDIUM | HIGH | CRITICAL

  # Who can approve
  approvers:
    - email: "data-team@company.com"
    - group: "platform-admins"

  # Timeout before auto-reject
  timeoutSeconds: 3600                # 1 hour

  # Notification hooks
  notifications:
    slack:
      webhookSecretRef:
        name: slack-webhook-secret
        key: url
      channel: "#agent-approvals"
    email: true

status:
  state: PENDING                      # PENDING | APPROVED | REJECTED | EXPIRED
  requestedAt: "2026-05-15T14:30:00Z"
  decidedAt: null
  decidedBy: null
  resumeToken: "tok_7f3a_abc123"      # Opaque token for agent resume
```

```
HITL Flow (G3: Platform-Level Abstraction)

Agent (any framework)
  |
  | 1. Calls EdgeCore SDK: await approval_gate("delete_customer_records", args, risk=HIGH)
  v
EdgeCore SDK
  |
  | 2. Creates ApprovalRequest CRD via K8s API
  | 3. Agent goroutine suspends; Dapr state checkpoint written
  v
Operator watches ApprovalRequest
  |
  | 4. Emits notification (Slack/email) with approve/reject links
  v
Human Approver
  |
  | 5. Clicks "Approve" link → POST /v1/approvals/{id}/approve
  v
ApprovalRequest Controller
  |
  | 6. Updates status.state = APPROVED
  | 7. Enqueues resume event via Dapr pub/sub
  v
Agent resumes
  | 8. EdgeCore SDK returns ApprovalResult to agent
  | 9. Agent continues tool call with approval token
  v
Tool executes with audit trail
```

**Framework integration pattern** (framework-agnostic):

```python
# Works with ADK, LangGraph, CrewAI, OpenAI Agents SDK
from edgecore_sdk import approval_gate, ApprovalRisk

async def dangerous_tool(customer_id: str) -> str:
    # Suspend agent until human approves
    result = await approval_gate(
        action="delete_customer_records",
        args={"customer_id": customer_id},
        risk=ApprovalRisk.HIGH,
        timeout_seconds=3600,
    )
    if not result.approved:
        return f"Action rejected by {result.decided_by}: {result.reason}"
    # Proceed with approved action
    return await _do_delete(customer_id, audit_token=result.resume_token)
```

**Cross-framework compatibility matrix (Phase 2)**:

| Framework | Integration mechanism | Resume strategy |
|-----------|----------------------|----------------|
| ADK 2.0 | `ActionConfirmation` → EdgeCore `approval_gate` wrapper | Callback via Dapr pub/sub |
| LangGraph | Graph interrupt → `approval_gate` in node | Checkpoint resume |
| CrewAI | `human_input` override → `approval_gate` | Crew task resume |
| OpenAI Agents SDK | `human_in_the_loop` module → `approval_gate` | Thread continuation |

> **Cross-ref**: [Roadmap Phase 2 HITL Primitive](../10-roadmap/01-roadmap.md) | [Security doc HITL gates](../08-security-and-identity/01-security-and-identity.md) | [Agent Frameworks HITL patterns](../04-agent-frameworks/01-agent-frameworks.md)

### 3.7 CodingAgentDeployment [Phase 5] — BYOA CLI Coding Agents

`CodingAgentDeployment` is the BYOA extension CRD that makes CLI coding agents (Claude Code, OpenAI Codex CLI, GitHub Copilot CLI, Pi, OpenClaw) first-class citizens on EdgeCore. Unlike `AgentDeployment`, it manages a filesystem workspace, shell execution policy, and artifact output rather than an HTTP server.

```
CodingAgentDeployment vs AgentDeployment

+============================+  +================================+
| AgentDeployment            |  | CodingAgentDeployment          |
+----------------------------+  +--------------------------------+
| HTTP server required       |  | CLI binary, no HTTP server     |
| Stateless (Dapr state)     |  | Needs POSIX workspace (files)  |
| Scale-to-zero via KEDA     |  | Session-scoped per coding task |
| Tools via MCP/A2A          |  | Tools via shell exec           |
| user identity via JWT      |  | Identity via env vars          |
+============================+  +================================+
Both run inside Kata+Firecracker MicroVMs — isolation is identical.
```

```yaml
# Minimal CodingAgentDeployment example
apiVersion: edgecore.io/v1
kind: CodingAgentDeployment
metadata:
  name: claude-code-dev
  namespace: agents
spec:
  agent:
    type: claude-code          # claude-code | openai-codex | github-copilot | pi | custom
    version: "latest"
  workspace:
    ref: company-repo-workspace
  shellPolicy:
    allowedCommands: [git, npm, python3, cargo, pytest]
    networkEgress:
      - host: "api.anthropic.com"
        port: 443
  credentials:
    - name: anthropic-api-key
      envKey: ANTHROPIC_API_KEY
      secretRef: {name: anthropic-credentials, key: api-key}
  session:
    mode: headless
    maxDurationSeconds: 7200
```

> Full specification: [BYOA Guide § 2.2 CodingAgentDeployment CRD](../18-byoa/01-byoa.md)

### 3.8 AgentWorkspace [Phase 5] — POSIX Workspace for Coding Agents

`AgentWorkspace` manages the filesystem workspace lifecycle for coding agents. It provides per-session isolation via git branching and integrates with JuiceFS for persistent storage.

```yaml
# AgentWorkspace: provides a git-cloned workspace per session
apiVersion: edgecore.io/v1
kind: AgentWorkspace
metadata:
  name: company-repo-workspace
  namespace: agents
spec:
  storage:
    type: git-clone
    gitSource:
      repo: https://github.com/company/platform.git
      branch: main
      credentialRef: {name: github-clone-token}
  isolation:
    perSession: true
    branchPrefix: "agent/"
    cleanupAfterSession: true
```

> Full specification: [BYOA Guide § 2.3 AgentWorkspace CRD](../18-byoa/01-byoa.md)

---

## 4. Data Flow: Agent Lifecycle

### 4.1 Incoming HTTP Request (Interactive Agent)

```
User HTTP Request
      |
      v
+-------------+
| Istio       |  TLS termination, JWT validation
| Ingress     |
+------+------+
       |
       v
+------+------+
| Agent       |  Routes to existing session or triggers wake-up
| API Gateway |
+------+------+
       |
       +------ Session exists? ------> Route to existing pod
       |
       +------ No session ---------> Operator creates AgentSession
                                            |
                                            v
                                     +------+------+
                                     | KEDA scales |  MicroVM starts
                                     | up MicroVM  |  in 150-300 ms
                                     +------+------+
                                            |
                                            v
                                     +------+------+
                                     | State mount |  Dapr loads
                                     | (if needed) |  session state
                                     +------+------+
                                            |
                                            v
                                     +------+------+
                                     | Agent ready |  HTTP 200
                                     +-------------+
```

### 4.2 Agent Tool Call Flow

```
Agent decides to call a tool
         |
         v
+------------------+
| Agent sends MCP  |  POST /mcp/tools/call
| request to       |  via Dapr service invoke
| Kagent Gateway   |
+--------+---------+
         |
         v
+--------+---------+
| Kagent evaluates |  1. Is this tool in the ToolRegistry?
| the request      |  2. OPA policy evaluation
|                  |  3. Rate limit check
|                  |  4. Credential injection
+--------+---------+
         |
    Allowed?
         |
    YES  +---> Execute tool --> Return result to agent
         |
    NO   +---> Return 403 + policy_violation_reason
              (OTel span created for denied call)
```

### 4.3 Agent Sleep / Wake Cycle

```
No requests for [idle_timeout] seconds
         |
         v
+------------------+
| Operator detects |  Watches AgentSession.lastActiveAt
| idle session     |
+--------+---------+
         |
         v
+--------+---------+
| State flush      |  Dapr flushes session state to persistent store
|                  |  File volume synced to S3 (JuiceFS)
+--------+---------+
         |
         v
+--------+---------+
| Pod terminated   |  KEDA scales to 0
| (MicroVM stops)  |  AgentSession.phase = sleeping
+--------+---------+
         |
         v
[New request arrives]
         |
         v
+--------+---------+
| Session restored |  State loaded from persistent store
| (150-300 ms)     |  MicroVM started fresh
+------------------+
```

---

## 5. Network Topology

```
                    +-----------+
                    | Internet  |
                    +-----+-----+
                          |
                    +-----+-----+
                    |  Ingress  |  (Istio Gateway + TLS)
                    +-----+-----+
                          |
            +-------------+-------------+
            |                           |
     +------+------+           +--------+------+
     | Internal    |           | A2A Protocol  |
     | HTTP API    |           | Agent Service |
     +------+------+           +--------+------+
            |                           |
     +------+----------------------------+------+
     |               Istio Service Mesh          |
     |                (mTLS everywhere)          |
     +------+------+------+------+------+--------+
            |      |      |      |      |
            v      v      v      v      v
         Agent  Agent  Kagent  Dapr  Keycloak
         Pod 1  Pod 2  Gateway State  Auth
         (MVM)  (MVM)
```

All inter-service communication is mTLS-encrypted. No pod can communicate with another pod without a valid mTLS certificate issued by Istio.

---

## 6. Technology Selection Rationale

### Why Kubebuilder (not Operator SDK)?

Both are valid. Kubebuilder uses controller-runtime directly, has better testability, and is used by most CNCF projects. Operator SDK wraps Kubebuilder and adds Ansible/Helm operator support that we don't need.

**Decision**: Kubebuilder.

### Why Kata + Firecracker (not gVisor)?

| Criterion       | Kata + Firecracker   | gVisor            |
|-----------------|----------------------|-------------------|
| Isolation level | Hardware VM          | Syscall intercept |
| Cold start      | 150-300 ms           | < 10 ms           |
| Overhead        | ~5-10% CPU, ~50MB    | ~10-15% CPU       |
| File I/O speed  | Near-native          | Reduced (tracing) |
| Best for        | Persistent state, high-privilege agents | Code execution sandboxes |

**Decision**: Kata + Firecracker for general agent workloads. gVisor for code interpreter tool sandboxes.

### Why Dapr (not direct Redis/Kafka)?

Dapr provides:
- A vendor-agnostic abstraction over state stores, pub/sub, secrets
- The same Dapr API works whether the backend is Redis, DynamoDB, or Azure Service Bus
- Built-in observability (OTel integration)
- No application code changes when swapping backends

**Decision**: Dapr as the application-level infrastructure abstraction layer.

### Why Kagent (not custom Gateway)?

Kagent is a Kubernetes-native agent gateway project (CNCF Sandbox) built by the CNCF AI Working Group, specifically designed for MCP tool gateway use in Kubernetes. It handles:
- MCP server registry
- A2A agent discovery
- Built-in Kubernetes RBAC integration
- Prometheus metrics

Building a custom gateway would replicate most of Kagent's functionality.

**Decision**: Kagent as the primary tool gateway, extended with OPA policies via a custom admission handler.

### Why OPA (not Rego-only or CEL)?

AWS AgentCore uses Cedar. Google uses Rego-like policies. We choose OPA/Rego because:
- Widest ecosystem, most tooling
- Works everywhere (sidecar, admission webhook, standalone server)
- Excellent Kubernetes integration (Gatekeeper)
- Datalog-based — expressive enough for semantic policy conditions

**Decision**: OPA with Rego policies, deployed as both Gatekeeper (admission) and standalone sidecar (runtime).

---

## 7. LLM Gateway Architecture [Phase 2]

### 7.1 Why a LLM Gateway is Essential in 2026

In 2026, every production agent platform needs a centralized LLM routing layer. Without it:
- Each agent carries its own API keys (key sprawl)
- No cost attribution per team/agent
- No model fallback when providers have outages
- No rate limiting per department budget
- No prompt caching for cost reduction
- No audit trail of all LLM calls

### 7.2 LiteLLM Proxy Integration

EdgeCore's Phase 2 LLM Gateway is built on [LiteLLM Proxy](https://litellm.ai/) — a unified API gateway for 100+ LLM providers.

```
Without LLM Gateway (current):
  Agent A ---[API key]--> OpenAI
  Agent B ---[API key]--> Anthropic
  Agent C ---[API key]--> Google

With LLM Gateway (Phase 2):
  Agent A ---[platform token]--> LiteLLM Proxy --> OpenAI
  Agent B ---[platform token]--> LiteLLM Proxy --> Anthropic
  Agent C ---[platform token]--> LiteLLM Proxy --> Google
                                        |
                                   cost tracking
                                   rate limiting
                                   model fallback
                                   prompt caching
                                   audit log
```

### 7.3 Model Catalog CRD

```yaml
apiVersion: edgecore.io/v1
kind: ModelCatalogEntry
metadata:
  name: claude-sonnet-4
  namespace: edgecore-system
spec:
  provider: anthropic
  modelId: claude-sonnet-4-5
  
  # Cost tracking
  pricing:
    inputTokensCostPer1k: 0.003
    outputTokensCostPer1k: 0.015
    
  # Budget controls
  budget:
    dailyLimitUSD: 100.0
    alertThresholdPct: 80
    
  # Quality routing
  routing:
    fallbackModel: claude-haiku-4
    maxLatencyMs: 30000
    
  # Access control
  access:
    allowedNamespaces: ["agents", "eval"]
    requiresApproval: false
```

### 7.4 Agent LLM Gateway Integration

```python
# Agent uses LLM Gateway via environment-injected base_url
import os
from openai import OpenAI  # Any OpenAI-compatible client

# LLM Gateway URL injected by operator
client = OpenAI(
    base_url=os.environ["LLM_GATEWAY_URL"],   # e.g. http://litellm.edgecore-system
    api_key=os.environ["AGENT_IDENTITY_TOKEN"],  # Platform token, not provider key
)

# Agent calls gateway with model name from catalog
response = client.chat.completions.create(
    model=os.environ.get("AGENT_MODEL", "claude-sonnet-4"),
    messages=[{"role": "user", "content": "Hello"}],
)
```

---

## 8. Deployment Topology Options

### Option A — Single Cluster (Standard)

```
+--------------------------------------------------+
|              Kubernetes Cluster                  |
|                                                  |
|  +-------------+    +-------------+             |
|  | Agent Nodes |    | System Nodes|             |
|  | (Kata-FC)   |    | (standard)  |             |
|  +-------------+    +-------------+             |
|                                                  |
|  Namespaces:                                     |
|  edgecore-system   (operator, kagent, keycloak)  |
|  agents            (agent workloads)             |
|  monitoring        (otel, grafana, loki)         |
+--------------------------------------------------+
```

### Option B — Multi-Cluster (Production)

```
+--------------------------+    +--------------------------+
| Management Cluster       |    | Workload Cluster         |
|                          |    |                          |
| - EdgeCore Operator      |    | - Agent Workloads        |
| - Keycloak               |    | - Kagent Gateway         |
| - Observability Stack    |--->| - NATS / Kafka           |
| - Policy Store           |    | - Dapr State             |
|                          |    |                          |
+--------------------------+    +--------------------------+
```

### Option C — Edge / Air-Gap

```
+----------------------------------+
| On-Prem Kubernetes               |
|                                  |
| - Kata + Firecracker required    |
| - Local model server (Ollama)    |
| - MinIO (S3-compatible storage)  |
| - Self-signed PKI                |
| - No external dependencies       |
+----------------------------------+
```

---

## 9. Component Version Matrix (May 2026)

| Component          | Version  | License    | Status      |
|--------------------|----------|------------|-------------|
| Kubernetes         | 1.32     | Apache 2   | Production  |
| Kubebuilder        | 4.4      | Apache 2   | Production  |
| Kata Containers    | 3.14     | Apache 2   | Production  |
| Firecracker        | 1.10     | Apache 2   | Production  |
| Istio              | 1.24     | Apache 2   | Production  |
| Dapr               | 1.14     | Apache 2   | Production  |
| KEDA               | 2.15     | Apache 2   | Production  |
| Kagent             | 0.7      | Apache 2   | Beta (CNCF) |
| OPA / Gatekeeper   | 3.18     | Apache 2   | Production  |
| Kyverno            | 1.13     | Apache 2   | Production  |
| Keycloak           | 26.1     | Apache 2   | Production  |
| External Secrets   | 0.11     | Apache 2   | Production  |
| OpenTelemetry      | 1.40     | Apache 2   | Production  |
| Grafana LGTM Stack | 11.0     | AGPLv3     | Production  |
| JuiceFS            | 1.3      | Apache 2   | Production  |
| MinIO              | 2026-05  | AGPLv3 | Production  |

**Cross-references:**
- Compute: [Compute Plane](../05-compute-plane/01-compute-plane.md)
- Agent Frameworks: [Agent Frameworks](../04-agent-frameworks/01-agent-frameworks.md)
- Gateway: [Gateway & Protocols](../06-gateway-and-protocols/01-gateway-and-protocols.md)
- Security: [Security & Identity](../08-security-and-identity/01-security-and-identity.md)
- Agent catalog and governance: [Agent Catalog](../13-agent-catalog/01-agent-catalog.md)
- Agent exposition to users: [Agent Exposition](../12-agent-exposition/01-agent-exposition.md)
- Developer experience: [Local Development](../15-local-dev/01-local-dev.md)
- Community: [Manifesto](../../MANIFESTO.md)

---

## 10. Roadblocks & Mitigations

| Roadblock | Root Cause | Mitigation |
|-----------|-----------|------------|
| **Operator reconciliation loops cause thundering-herd** | Many agents created simultaneously triggers burst of pod creates | Operator uses rate-limiting work queue (controller-runtime `RateLimitingQueue`). Burst smoothed over 30s window. |
| **CRD versioning breaks on upgrade** | Schema changes in `AgentDeployment` v1→v2 | Conversion webhooks handle v1↔v2 translation. CRD fields are additive by policy — no removals in minor versions. |
| **Istio sidecar injection breaks Kata MicroVM** | Istio mutating webhook tries to inject sidecar into Kata pod | Kata shim v2 presents standard OCI interface; Istio injects normally. Tested configuration in `helm/istio/kata-compatible-values.yaml`. |
| **Dapr sidecar overhead too high for small agents** | 50MB RAM per Dapr sidecar × many agents | Dapr sidecar can be disabled per-agent; state via direct Redis/Postgres client. Tradeoff: lose Dapr abstraction, gain 50MB/agent. |
| **OPA latency adds to every tool call** | OPA evaluates complex Rego on each request | OPA runs as sidecar (not remote call). P99 policy eval < 2ms. Complex Rego can be pre-compiled to WASM for further speedup. |
| **Keycloak becomes SPOF** | Identity service is critical path | Keycloak HA mode with 3 replicas. Cache-aside: agents can use cached JWTs for 15min window if Keycloak is unreachable. |
| **Multi-tenancy data isolation gaps** | Shared Dapr/Redis state store could leak cross-tenant | Each tenant gets its own Dapr state store namespace. Kubernetes RBAC + NetworkPolicy enforces namespace isolation. OPA verifies `namespace` claim on every request. |

---

## 11. Frequently Asked Questions

**Q: How many CRDs does EdgeCore install?**
> **18 core CRDs**: `AgentDeployment`, `AgentSession`, `AgentPolicy`, `ToolRegistry`, `CLIToolRegistry`, `CLIToolBinding`, `AgentCatalogEntry`, `AgentBinding`, `ModelCatalogEntry`, `AgentExpositionBinding`, `AgentAccessPolicy`, `AgentAPIKey`, `DelegatedCredential`, `TaskScope` (Phase 4), `AmbientAgentTrigger` (Phase 2), `AgentEvalJob` (Phase 3), `CodingAgentDeployment` (Phase 5 — BYOA CLI coding agents), `AgentWorkspace` (Phase 5 — POSIX workspace for coding agents). `TaskScope` is a dynamic runtime CRD — one instance is created per active delegation. `CodingAgentDeployment` and `AgentWorkspace` are the BYOA extensions introduced to make CLI coding agents (Claude Code, Codex CLI, GitHub Copilot CLI, Pi) first-class citizens. See [BYOA Guide](../18-byoa/01-byoa.md). Plus CRDs from components: KEDA (~8), Dapr (~6), Istio (~12), OPA/Gatekeeper (~4). Total ~48 CRDs in a full installation. Helm chart allows selective component installation.

**Q: What happens if the EdgeCore operator crashes?**
> Running agents are unaffected — they run as regular Kubernetes pods. The operator is needed only for lifecycle changes (create/update/delete `AgentDeployment`). KEDA-based scaling continues independently. Operator restarts cleanly due to idempotent reconciliation. Leader election prevents split-brain.

**Q: Can I run multiple EdgeCore instances in one cluster?**
> Yes. Namespaced operator mode allows multiple EdgeCore control planes in the same cluster, each managing its own namespace. Useful for multi-team setups where teams want isolated operator configurations.

**Q: Does EdgeCore work with GitOps (Flux/Argo CD)?**
> Yes. All EdgeCore configuration is Kubernetes manifests (CRDs, ConfigMaps, Helm values). Flux and Argo CD manage them like any other Kubernetes resource. The `AgentDeployment` CRD is designed to be safe for GitOps-driven reconciliation.

**Q: How does EdgeCore handle rolling upgrades of the operator?**
> The operator uses leader election. On upgrade, the new version wins leadership after the old version's lease expires (default 15s). No running agents are affected. CRD schema changes are applied before operator upgrade to ensure backward compatibility.

**Q: What is `MemoryStore` CRD and where is it documented?**
> `MemoryStore` is a planned CRD for Phase 5 that abstracts the pgvector + Dapr state configuration per agent. In v1 (Phase 1-3), memory configuration is embedded in `AgentDeployment.spec.memory`. `MemoryStore` as a standalone CRD follows in Phase 5. See [Memory & State](../07-memory-and-state/01-memory-and-state.md) for the full state model.

**Q: Is Grafana LGTM stack required? The license is AGPLv3.**
> No. The LGTM stack is the recommended observability backend but not required. The platform emits standard OTLP telemetry. You can route it to any OTLP-compatible backend: Elastic, Datadog, New Relic, Honeycomb, AWS X-Ray, Jaeger (Apache 2). The `AGPLv3` license of Grafana OSS applies to the Grafana server binary, not to your data or agents.

---

## 12. Official Resources

> All components listed here are used in EdgeCore's production architecture. Links verified May 2026.

### Compute & Runtime

| Component | Official Link | Version Used | CNCF Status |
|-----------|--------------|-------------|-------------|
| Kata Containers | [katacontainers.io](https://katacontainers.io/) | 3.x | CNCF Graduated |
| Firecracker VMM | [firecracker-microvm.github.io](https://firecracker-microvm.github.io/) | 1.x | AWS Open Source |
| KEDA | [keda.sh](https://keda.sh/) | v2.19+ | CNCF Graduated |
| gVisor | [gvisor.dev](https://gvisor.dev/) | Latest | Google Open Source |

### Networking & Service Mesh

| Component | Official Link | Version Used |
|-----------|--------------|-------------|
| Istio | [istio.io](https://istio.io/) | v1.24+ |
| Kagent | [kagent.dev](https://kagent.dev/) | v0.9 CNCF Sandbox |

### State & Data

| Component | Official Link | Version Used | CNCF Status |
|-----------|--------------|-------------|-------------|
| Dapr | [dapr.io](https://dapr.io/) | v1.14+ | CNCF Graduated |
| pgvector | [github.com/pgvector/pgvector](https://github.com/pgvector/pgvector) | 0.7+ | — |
| JuiceFS | [juicefs.com/docs](https://juicefs.com/docs/community/introduction/) | 1.x | — |

### Identity & Policy

| Component | Official Link | Version Used |
|-----------|--------------|-------------|
| Keycloak | [keycloak.org](https://www.keycloak.org/) | v26.1+ |
| OPA / Gatekeeper | [openpolicyagent.org](https://www.openpolicyagent.org/) | CNCF Graduated |
| SPIFFE/SPIRE | [spiffe.io](https://spiffe.io/) | 1.x |
| External Secrets Operator | [external-secrets.io](https://external-secrets.io/) | 0.9+ |
| Kyverno | [kyverno.io](https://kyverno.io/) | 1.x |

### Observability

| Component | Official Link |
|-----------|---------------|
| OpenTelemetry | [opentelemetry.io](https://opentelemetry.io/) |
| Grafana Tempo | [grafana.com/oss/tempo](https://grafana.com/oss/tempo/) |
| Grafana Mimir | [grafana.com/oss/mimir](https://grafana.com/oss/mimir/) |
| Grafana Loki | [grafana.com/oss/loki](https://grafana.com/oss/loki/) |

### Operator Framework

| Component | Official Link |
|-----------|---------------|
| Kubebuilder | [book.kubebuilder.io](https://book.kubebuilder.io/) |
| LiteLLM Proxy | [docs.litellm.ai/docs/proxy/quick_start](https://docs.litellm.ai/docs/proxy/quick_start) |

### Protocols

| Protocol | Official Link | Version |
|----------|--------------|--------|
| MCP | [modelcontextprotocol.io/specification/2025-11-25](https://modelcontextprotocol.io/specification/2025-11-25) | 2025-11-25 |
| A2A | [github.com/a2aproject/A2A](https://github.com/a2aproject/A2A) | v1.0.0 |
