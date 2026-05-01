# Problem Space: Deep Analysis of the AI Agent Hosting Challenge

> **Cross-refs:** [Manifesto](../../MANIFESTO.md) | [SOTA Assessment](../00-sota-assessment/01-sota-assessment.md) | [Why & Vision](../01-why-and-vision/01-why-and-vision.md) | [Architecture](../03-architecture/01-architecture-overview.md) | [Security](../08-security-and-identity/01-security-and-identity.md) | [Evaluation](../16-evaluation/01-evaluation.md) | [CLI Tools](../11-cli-tools/01-cli-tools.md)

---

## 0. First Principles

Every design decision in EdgeCore traces back to one of seven hard problems. These principles are not aspirational — they are constraints derived from observing what breaks in production AI agent deployments.

| # | Principle | Root Constraint | Implication for Platform Design |
|---|-----------|----------------|----------------------------------|
| P1 | **State is not optional** | Agents accumulate context across turns; stateless infra loses it | Platform MUST provide durable state — it cannot be left to each agent |
| P2 | **Security surface expands with autonomy** | Agents accept natural language instructions, which can be injected | Every tool call is untrusted input; every I/O boundary needs sanitization |
| P3 | **Observability must reach inside reasoning chains** | An agent that returns a wrong answer with no trace is undebuggable | OTel spans must capture input, output, tool calls, AND reasoning steps |
| P4 | **Scale-to-zero is mandatory, not optional** | Agent workloads are spiky; always-on is prohibitively expensive | KEDA-managed zero replicas with <300ms warm start via MicroVM pool |
| P5 | **Multi-framework is a permanence, not a transition** | No single framework wins; teams have preferences; use cases differ | Platform must be framework-agnostic at every layer — no framework SDK in platform code |
| P6 | **Identity must follow the delegation chain** | Multi-hop agent calls create confused-deputy vulnerabilities | Delegated credentials (RFC 8693) must be cryptographically bound to each hop |
| P7 | **Evaluation is the only path to trust** | Without evals, quality can degrade silently with each deployment | AgentEvalJob (Phase 3) is a required graduation criterion, not an optional add-on |

---

## WHY: The Problem Space Defines the Architecture

Before any solution, the problems must be named with precision. The seven hard problems below are not theoretical — each one caused real production failures at scale. Skipping this analysis leads to solutions that handle the easy 80% and fail at the remaining 20% that matters most in enterprise deployments. For the platform design that responds to each problem, see [Architecture](../03-architecture/01-architecture-overview.md). For the competitive implications, see [SOTA Assessment](../00-sota-assessment/01-sota-assessment.md).

---

## 1. The Seven Hard Problems

Before proposing any solution, we must precisely define the problems that make AI agent hosting fundamentally different from traditional software deployment.

### Problem 1 — The Statefulness Problem

**Traditional containers are designed to be ephemeral and stateless.** AI agents accumulate state across multiple dimensions:

```
Agent State Taxonomy
+----------------------------------------------------------------------+
|  VOLATILE STATE (in-memory, lost on crash/restart)                   |
|  - Current reasoning chain                                           |
|  - In-flight tool call results                                       |
|  - Conversation context window                                       |
+----------------------------------------------------------------------+
|  SESSION STATE (per interaction, days to weeks)                      |
|  - Task history for this session                                     |
|  - User preferences and context                                      |
|  - Intermediate artifacts (files, code, docs)                        |
+----------------------------------------------------------------------+
|  PERSISTENT STATE (long-lived, months to years)                      |
|  - Learned skills (Nous Hermes ~/.hermes/skills/)                    |
|  - Long-term memory / episodic memory                                |
|  - Domain knowledge built over time                                  |
|  - User relationship history                                         |
+----------------------------------------------------------------------+
```

**The consequence**: When an agent container is restarted (upgrade, node failure, scale event), it loses all three tiers unless explicitly managed. Traditional solutions (Redis for session, S3 for files) work but require significant integration glue that most platforms don't provide.

---

### Problem 2 — The Isolation Problem

**Why agents need stronger isolation than microservices:**

A typical microservice receives structured data, transforms it, and returns structured data. The blast radius of a bug is limited.

An AI agent can:
- Execute arbitrary code (code interpreter tool).
- Make external API calls (email, Slack, payment APIs).
- Read and write local files.
- Spawn sub-agents.
- Self-modify its behavior (skill learning).

```
Blast Radius Comparison
+---------------------------+--------------------+-----------------------+
| Scenario                  | Microservice       | AI Agent              |
+---------------------------+--------------------+-----------------------+
| Memory corruption bug     | Process crash      | Data exfiltration     |
| Logic error               | Wrong output       | Wrong action taken    |
| Dependency compromise     | Backdoor           | Unauthorized access   |
| Prompt injection attack   | N/A                | Tool misuse           |
| Resource exhaustion        | Pod OOM kill       | Cluster-wide impact   |
+---------------------------+--------------------+-----------------------+
```

Standard container isolation (Linux namespaces + cgroups) does not provide:
- Kernel-level isolation (CVE-2022-0847 type attacks still possible).
- Hypervisor-enforced memory boundaries.
- Hardware-level CPU isolation.

**For agents with high-privilege tools (filesystem access, shell execution, network access), container isolation is insufficient.**

---

### Problem 3 — The Cold Start Problem

**Scale-to-zero is economically essential** for agents that are idle most of the time. But cold start latency must be acceptable for interactive use.

```
Cold Start Latency by Technology (May 2026)
+---------------------------+------------------+-------------------+
| Technology                | Typical P50      | P99               |
+---------------------------+------------------+-------------------+
| Standard container (cold) | 3-8 seconds      | 15-30 seconds     |
| Lambda/Cloud Function     | 500ms - 2s       | 5-10 seconds      |
| Kata + Firecracker        | 150-300 ms       | 800 ms            |
| Pre-warmed container pool | < 50 ms          | < 200 ms          |
| WebAssembly (WASM)        | < 10 ms          | < 50 ms           |
+---------------------------+------------------+-------------------+
```

For an agent that answers user questions, a 3-8 second cold start is unacceptable. Kata + Firecracker achieves the sweet spot: VM-grade isolation with container-like start times.

---

### Problem 4 — The Framework Fragmentation Problem

The AI agent ecosystem has fragmented into multiple incompatible frameworks:

```
Agent Framework Ecosystem (May 2026)
+-------------------+-------------------+-------------------+
| Google ADK        | LangGraph         | CrewAI            |
| - Python/TS/Go/Java| - Python/JS       | - Python          |
| - ADK Sessions    | - LangSmith Depl. | - CrewAI AMP      |
| - A2A native      | - Durable Exec.   | - Flows + Crews   |
+-------------------+-------------------+-------------------+
| Strands Agents    | Dapr Agents       | OpenAI Agents SDK |
| - AWS-native      | - Actor model     | - OpenAI-native   |
| - OTEL built-in   | - Dapr state      | - Handoffs        |
+-------------------+-------------------+-------------------+
| Nous Hermes       | Custom / in-house | AutoGen v0.4      |
| - File-based state| - Any language    | - Event-driven    |
| - ~/.hermes/      | - Any runtime     | - Teams model     |
+-------------------+-------------------+-------------------+
```

Each framework has **different requirements**:
- Different state management approaches.
- Different tool integration mechanisms.
- Different deployment models.
- Different observability hooks.
- Different dependency sets.

A platform that only supports one framework is a dead-end. The winning platform must be **framework-agnostic at the infrastructure level**.

---

### Problem 5 — The Tool Governance Problem

Agents call tools. Tools have security implications. Without a governance layer:

```
Ungoverned Tool Call Flow (DANGEROUS)
+----------+     +----------+     +----------------------+
|  Agent   |---->|  Tool    |---->| External System      |
| (any     |     | (any     |     | (payment API, email, |
|  code)   |     |  code)   |     |  filesystem, etc.)   |
+----------+     +----------+     +----------------------+
     ^
     |
     | No visibility
     | No policy enforcement
     | No credential rotation
     | No rate limiting
     | No audit trail
```

Problems that emerge in production:
1. **Credential sprawl**: Each agent team hard-codes credentials for their tools.
2. **Permission explosion**: Agents accumulate permissions they don't need.
3. **Audit gaps**: No record of which agent called which tool with what arguments.
4. **Prompt injection**: Malicious data from external sources hijacks the agent's tool calls.

The solution is a **central tool gateway** that acts as a policy enforcement point for every tool call.

---

### Problem 6 — The Multi-Agent Communication Problem

Enterprise AI workflows increasingly require **multiple agents working together**. Without a standard protocol:

```
Without Standard Protocol (Chaos)
+----------+    Custom API    +----------+
| ADK      |---------------->| CrewAI   |
| Agent    |    HTTP/JSON     | Agent    |
+----------+    (ad hoc)     +----------+
     |
     | Custom gRPC
     v
+----------+    Custom API    +----------+
| LangGraph|<----------------| Custom   |
| Agent    |    WebSocket     | Agent    |
+----------+    (ad hoc)     +----------+

Problems:
- N x N custom integrations
- No standard discovery mechanism
- No standard authentication
- No standard error handling
- No standard streaming support
```

The A2A protocol (now v1.0, Linux Foundation) solves this:

```
With A2A Protocol (Ordered)
+----------+    A2A/JSON-RPC  +----------+
| ADK      |<--------------->| CrewAI   |
| Agent    |    over HTTP(S)  | Agent    |
+----------+                 +----------+
     ^                            ^
     |    A2A/JSON-RPC            |
     +--------+-------------------+
              |
         +----+-----+
         | LangGraph |
         |   Agent  |
         +----------+

Benefits:
- Single standard
- Agent Card discovery
- Streaming (SSE)
- Authentication
- Async push notifications
```

---

### Problem 7 — The Observability Gap

Traditional application monitoring tools (Datadog, New Relic) answer: "Did my service return HTTP 200?"

For AI agents, the questions are fundamentally different:
- "Was the agent's reasoning sound?"
- "Was the tool call appropriate for the user's intent?"
- "Did the agent's response match expectations?"
- "Is the agent drifting from its intended behavior?"
- "What was the exact prompt sent to the LLM?"

```
Observable vs. Unobservable Agent

UNOBSERVABLE:                    OBSERVABLE:
+----------+                    +----------+    +-------------------+
|  Agent   |                    |  Agent   |--->| OTel Trace Span:  |
|          |                    |          |    | - model: gpt-5    |
| [black   |                    | [traced] |    | - prompt_tokens   |
|  box]    |                    |          |    | - completion_toks |
|          |                    |          |    | - tool_calls[n]   |
+----------+                    +----------+    | - reasoning_steps |
                                                +-------------------+
                                                         |
                                                         v
                                                +------------------+
                                                | Grafana / Jaeger |
                                                | Semantic evals   |
                                                | Quality scoring  |
                                                +------------------+
```

---

## 2. The Key Roadblocks

Beyond the technical problems, there are operational and organizational roadblocks:

### Roadblock A — Operator Complexity

Building a Kubernetes Operator requires deep knowledge of:
- Kubernetes API machinery
- Reconciliation loops and idempotency
- CRD versioning and conversion webhooks
- Leader election and distributed state

**Mitigation**: Use Kubebuilder or Operator SDK. These provide scaffolding that makes operator development accessible to senior engineers without requiring Kubernetes contributor-level knowledge.

### Roadblock B — MicroVM Cluster Requirements

Kata + Firecracker requires:
- Bare metal or nested virtualization support
- Node-level configuration (containerd shimV2 plugin)
- Hardware with vmx/svm CPU flags
- Different resource requirements than standard containers

**Mitigation**: Pre-built Kata node pool configurations for major cloud providers (EKS, GKE, AKS). Local development can use standard containers with a compatibility layer.

### Roadblock C — Framework Adapter Complexity

Supporting every agent framework from day one is not feasible.

**Mitigation**: Define a minimal **Agent Container Contract** (see [Architecture](../03-architecture/01-architecture-overview.md)):
- HTTP health endpoint
- OpenTelemetry OTLP endpoint
- Optional: MCP server for tool exposure
- Optional: A2A server for agent-to-agent communication

Any agent framework that can be containerized and expose these endpoints is supported. No agent-specific code in the platform.

### Roadblock D — State Migration

Existing agents may store state in proprietary formats.

**Mitigation**: Provide adapters for the most common state stores (LangSmith, CrewAI sessions, ADK sessions). Long-term, migration to the platform's unified state store.

### Roadblock E — Security Model Acceptance

Security teams may resist:
- MicroVM overhead (performance cost)
- OPA policy complexity
- Keycloak operational overhead

**Mitigation**: Clear threat modeling documentation showing the risk reduction value of each layer. Configurable security profiles (minimal, standard, hardened).

---

## 3. Non-Problems (What We Are NOT Solving)

Understanding scope is as important as understanding the problems:

| Not Our Problem               | Why                                              |
|-------------------------------|--------------------------------------------------|
| LLM training/fine-tuning      | Platform is model-agnostic; models are external  |
| Agent prompt engineering      | Framework-specific; out of platform scope        |
| RAG pipeline internals        | RAG can be a tool; not platform infrastructure   |
| Vector database hosting       | External dependency; CSI driver provides access  |
| Multi-cluster federation      | Out of scope for v1                              |
| Agent marketplace             | Future work; v1 focuses on runtime               |
| Human-in-the-loop **UI**      | The approval **UI** (Slack bot, web form, etc.) is out of scope — teams build their own. The **platform HITL primitive** (suspend agent, persist approval request, resume on callback) IS in scope. See [SOTA Assessment G3](../00-sota-assessment/01-sota-assessment.md) and Phase 2 in [Roadmap](../10-roadmap/01-roadmap.md). |

---

## 4. Success Criteria

The platform succeeds when all of these are true:

### Technical Success
- [ ] An agent built with Google ADK deploys in < 10 minutes with one YAML file.
- [ ] An agent built with CrewAI deploys with the same YAML file structure.
- [ ] A LangGraph agent and a CrewAI agent communicate via A2A.
- [ ] An agent wakes from sleep in < 300 ms on Kata + Firecracker.
- [ ] An OPA policy blocks an unauthorized tool call in < 5 ms overhead.
- [ ] Full OTel trace is emitted for every LLM call and tool call.
- [ ] An agent's persistent state survives a pod restart.

### Operational Success
- [ ] An engineer unfamiliar with the platform can deploy their first agent in < 2 hours.
- [ ] Platform upgrades are non-disruptive (rolling updates).
- [ ] A security team can audit any agent's tool call history.
- [ ] Platform cost at idle is < $0.10/hour per sleeping agent.

### Security Success
- [ ] No agent can call a tool without authorization.
- [ ] No agent can read another agent's state.
- [ ] No inter-agent traffic is unencrypted.
- [ ] Short-lived credentials rotate automatically.

---

## 5. The Competitive Benchmark

The platform's design targets parity with AWS AgentCore and Google Agent Platform on all key dimensions:

```
+---------------------------+----------+----------+-------------+
| Capability                | AWS      | Google   | EdgeCore    |
+---------------------------+----------+----------+-------------+
| Agent Runtime             | YES      | YES      | YES (MicroVM)|
| Scale to Zero             | YES      | YES      | YES (KEDA)  |
| Framework Agnostic        | Partial  | Partial  | YES         |
| Tool Gateway (MCP)        | YES      | YES      | YES (Kagent)|
| Agent-to-Agent (A2A)      | Roadmap  | YES      | YES         |
| Policy Enforcement        | YES(Cedar)| YES     | YES (OPA)   |
| Session Memory            | YES      | YES      | YES (Dapr)  |
| Long-term Memory          | YES      | YES      | YES (pgvector)|
| Identity Management       | YES(IAM) | YES      | YES(Keycloak)|
| Observability             | YES      | YES      | YES (OTEL)  |
| Agent Evaluation          | YES      | YES      | Phase 3     |
| LLM Gateway               | YES      | YES      | Phase 2     |
| Ambient Agents            | YES      | YES      | Phase 2     |
| HITL Native               | YES      | YES      | Phase 2     |
| Code Interpreter          | YES      | YES      | YES (gVisor)|
| Browser Tool              | YES      | Roadmap  | YES (Playwright)|
| Multi-modal               | YES      | YES      | Phase 3     |
| Air-gap Support           | NO       | NO       | YES         |
| Multi-cloud               | NO       | NO       | YES         |
| Custom Isolation Model    | NO       | NO       | YES         |
| Cost at Scale             | High     | High     | Low         |
+---------------------------+----------+----------+-------------+
```

**Cross-references:**
- Architecture solution: [Architecture Overview](../03-architecture/01-architecture-overview.md)
- Compute solution: [Compute Plane](../05-compute-plane/01-compute-plane.md)
- Framework support: [Agent Frameworks](../04-agent-frameworks/01-agent-frameworks.md)
- Security model: [Security & Identity](../08-security-and-identity/01-security-and-identity.md)
- State solution: [Memory & State](../07-memory-and-state/01-memory-and-state.md)
- Gateway solution: [Gateway & Protocols](../06-gateway-and-protocols/01-gateway-and-protocols.md)
- Observability solution: [Observability](../09-observability/01-observability.md)
- CLI tools: [CLI Tools](../11-cli-tools/01-cli-tools.md)
- Agent discovery: [Agent Catalog](../13-agent-catalog/01-agent-catalog.md)
- Delegated identity: [Delegated Authentication](../14-delegated-auth/01-delegated-auth.md)
- Developer experience: [Local Development](../15-local-dev/01-local-dev.md)
- Quality: [Evaluation Framework](../16-evaluation/01-evaluation.md)
- Multi-modal: [Multi-modal Agents](../17-multimodal/01-multimodal.md)
- Community: [Manifesto](../../MANIFESTO.md)

---

## 6. Roadblocks & Mitigations

> The problems above have mitigations. But the mitigations themselves have blockers. Here is the second-order analysis.

| Problem | Primary Mitigation | Secondary Roadblock | Secondary Mitigation |
|---------|-------------------|---------------------|----------------------|
| Statefulness | Dapr + Three-tier model | Dapr operator adds cluster complexity | Helm chart + pre-tested values. Dapr is CNCF graduated. |
| MicroVM isolation | Kata + Firecracker | Requires KVM / bare metal | Cloud bare-metal pools (EKS metal, GKE nested-virt). Dev uses runc fallback. |
| Cold start latency | Snapshot/restore warm pools | Snapshot maintenance overhead | Snapshot GC runs as a CronJob. TTL-based eviction. |
| Framework fragmentation | Agent Container Contract | Some frameworks resist containerization | Contract requires only `/health` + OTel. Any framework that can be containerized qualifies. |
| Tool governance | Kagent MCP gateway | Teams may bypass gateway | NetworkPolicy blocks direct tool access from agent pods. All egress routes through Kagent. |
| Multi-agent comms | A2A v1.0 standard | A2A adoption still growing (May 2026) | HTTP REST fallback available. A2A adoption accelerating (Google, AWS both implementing). |
| Observability gap | OTel + LGTM stack | Trace volume can be expensive | Sampling strategies configurable. Tail sampling keeps errors + slow paths, drops fast-happy paths. |
| Prompt injection | Semantic guardrails (L4) | False positives block legitimate tool calls | Configurable sensitivity. Audit-only mode first. Alert before block. |

---

## 7. Frequently Asked Questions

**Q: Are all seven problems present in every agent deployment?**
> No. Problem 1 (statefulness) and Problem 2 (isolation) affect nearly all production deployments. Problems 3-7 are severity-scaled: an agent that only summarizes text and never calls external tools has lower exposure to Problems 4-7. The platform provides solutions for all; you enable what you need.

**Q: What is the minimum viable problem EdgeCore solves?**
> Problems 1 + 2: statefulness and isolation. An agent that has durable session state and runs in a hardware-isolated MicroVM is already dramatically safer and more reliable than a standard container agent — even before adding tool governance, observability, or scaling.

**Q: Is prompt injection (Problem 4-ish) really different from SQL injection?**
> Structurally similar but more dangerous. SQL injection targets a known schema. Prompt injection targets an unbounded natural-language interface where the attack payload is arbitrary text in the environment (web search results, email, documents). The agent cannot distinguish "user instruction" from "malicious instruction embedded in content" without explicit classification. The platform's Layer 4 guardrails address this, but it cannot be fully solved by infrastructure alone — agent design matters too.

**Q: Is the A2A protocol actually stable enough to build on?**
> Yes. A2A v1.0 is under Linux Foundation governance as of April 2026. Google, AWS, and Microsoft have all committed to implementation. The protocol spec is frozen for v1.0. EdgeCore tracks the stable spec, not the pre-release drafts.

**Q: Can EdgeCore work if I only have a standard Kubernetes cluster with no bare metal?**
> Yes. Kata+Firecracker isolation requires KVM, but the platform runs fully on standard `runc` containers. On cloud providers, nested virtualization (GKE `n2` machine types, AWS nitro instances) enables Kata without bare metal. The security posture is reduced in runc mode — the threat model doc quantifies this trade-off explicitly.

**Q: What is the realistic cost comparison at 50 agents?**
> 50 agents on AWS Bedrock AgentCore at moderate usage: ~$3,000-$8,000/month depending on model and invocation volume. 50 agents on EdgeCore with scale-to-zero on a 5-node EKS cluster: ~$700-$1,200/month cluster + LLM API costs (same for both). The crossover point is roughly 10-15 concurrent agents.

**Q: How does EdgeCore handle agents that spawn sub-processes (e.g., code interpreters)?**
> Code execution tools run inside the agent's Kata MicroVM, which provides an additional containment layer. The `CLIToolRegistry` sandbox config (see [CLI Tools](../11-cli-tools/01-cli-tools.md)) explicitly controls which paths are writable, whether subprocess spawning is allowed, and what network egress is permitted. `gVisor` is supported as an additional syscall filter layer for maximum isolation.

---

## 8. Official Resources

> Authoritative references for the seven hard problems and their mitigations.

### Security Standards

| Standard | Official Link | Relevance |
|----------|--------------|----------|
| OWASP LLM Top 10 | [owasp.org/www-project-top-10-for-large-language-model-applications](https://owasp.org/www-project-top-10-for-large-language-model-applications/) | LLM-specific attack taxonomy; Problem 4 (prompt injection) |
| NIST AI Risk Management Framework | [nist.gov/artificial-intelligence/ai-risk-management-framework](https://www.nist.gov/artificial-intelligence/ai-risk-management-framework) | AI governance and risk management |
| ISO 42001:2023 | [iso.org/standard/81230.html](https://www.iso.org/standard/81230.html) | AI management system standard |
| OWASP API Security Top 10 | [owasp.org/www-project-api-security](https://owasp.org/www-project-api-security/) | API-level security for agent tool calls |

### Communication Protocols

| Protocol | Official Link | Relevance |
|----------|--------------|----------|
| MCP Specification | [modelcontextprotocol.io/specification/2025-11-25](https://modelcontextprotocol.io/specification/2025-11-25) | Problem 5: tool governance standard |
| A2A Protocol v1.0 | [github.com/a2aproject/A2A](https://github.com/a2aproject/A2A) | Problem 6: multi-agent communication |
| OpenTelemetry | [opentelemetry.io](https://opentelemetry.io/) | Problem 7: observability standard |
| SPIFFE/SPIRE | [spiffe.io](https://spiffe.io/) | Problem 2 + 3: workload identity standard |

### Academic / Research References

| Reference | Link | Relevance |
|-----------|------|-----------|
| "Constitutional AI" (Anthropic, 2022) | [arxiv.org/abs/2212.08073](https://arxiv.org/abs/2212.08073) | Foundation for guardrail design patterns |
| "Firecracker: Lightweight Virtualization" (AWS, 2020) | [usenix.org/system/files/nsdi20-paper-agache.pdf](https://www.usenix.org/system/files/nsdi20-paper-agache.pdf) | Problem 2: MicroVM isolation rationale |
