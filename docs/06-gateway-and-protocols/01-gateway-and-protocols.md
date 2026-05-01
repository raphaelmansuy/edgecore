# Gateway & Protocols: MCP, A2A, and Kagent

> **Cross-refs:** [Manifesto](../../MANIFESTO.md) | [SOTA Assessment](../00-sota-assessment/01-sota-assessment.md) | [Architecture](../03-architecture/01-architecture-overview.md) | [Agent Frameworks](../04-agent-frameworks/01-agent-frameworks.md) | [Memory & State](../07-memory-and-state/01-memory-and-state.md) | [CLI Tools](../11-cli-tools/01-cli-tools.md) | [Agent Catalog](../13-agent-catalog/01-agent-catalog.md) | [Delegated Auth](../14-delegated-auth/01-delegated-auth.md) | [Security](../08-security-and-identity/01-security-and-identity.md) | [Evaluation](../16-evaluation/01-evaluation.md)

---

## 0. First Principles

| # | Principle | Root Constraint | Concrete Decision |
|---|-----------|----------------|-------------------|
| P1 | **One gateway, all protocols** | Agents using different protocols (MCP, A2A, REST) create integration combinatorics | Kagent is the single gateway; it normalizes MCP + A2A + REST behind a common auth/policy layer |
| P2 | **Standards over proprietary** | Proprietary tool protocols create vendor lock-in and limit ecosystem | MCP `2025-11-25` and A2A `v1.0.0` are the only canonical tool/agent protocols — no EdgeCore-specific wire format |
| P3 | **Auth is the gateway's responsibility** | Each tool independently managing credentials creates N audit trails | Gateway injects short-lived credentials from ESO; tools receive credentials, they do not store them |
| P4 | **Policy is default-deny** | Permissive defaults mean one prompt injection can call any tool | OPA/Rego default=deny for every tool; explicit `allow` rules required per agent×tool pair |
| P5 | **Versioning is date-based for MCP** | Numeric versioning ("v1.1") conflicts with MCP's own spec | MCP uses ISO date strings (`2025-06-18`, `2025-11-25`) in `initialize` — never numeric |

---

## 1. Why a Unified Gateway?

Without a gateway, each agent must independently manage:
- Tool discovery (where are the tools?)
- Tool authentication (which credentials?)
- Tool authorization (can this agent call this tool?)
- Tool versioning (which version of the API?)
- Tool rate limiting (how many calls per second?)

With a gateway, these concerns are solved once and applied consistently:

```
Without Gateway (N × M problem)         With Gateway (N + M problem)
+---------+                             +---------+
| Agent 1 |---> Auth Tool A             | Agent 1 |---> Kagent Gateway
| Agent 1 |---> Auth Tool B             | Agent 2 |---> Kagent Gateway
| Agent 2 |---> Auth Tool A             | Agent 3 |---> Kagent Gateway
| Agent 3 |---> Auth Tool C                          |          |
                                                     Auth      Policy
                                               Tool A, B, C applied
                                               once at gateway
```

---

## 2. Model Context Protocol (MCP)

### 2.1 What is MCP?

Model Context Protocol is an open standard (originally Anthropic, now Linux Foundation) that defines a standard way for AI models and agents to connect to tools and data sources.

Think of it as **USB-C for AI tools**: any AI application that speaks MCP can connect to any MCP server, regardless of who built the application or who built the tool.

```
MCP Architecture
+-------------------------------------+
|  AI Application (Host)              |
|  Claude Desktop, ChatGPT, EdgeCore  |
|  +---------+  +---------+           |
|  | MCP     |  | MCP     |           |
|  | Client 1|  | Client 2|           |
|  +---------+  +---------+           |
+-----+--------+---------+------------+
      |                  |
      | MCP Protocol     | MCP Protocol
      | (JSON-RPC 2.0    | (HTTP/SSE or
      |  over stdio)     |  Streamable HTTP)
      |                  |
+-----v---+       +------v------+
| MCP     |       | MCP Server  |
| Server  |       | (Your API)  |
| (Files) |       +------+------+
+---------+              |
                    Calls your tools,
                    databases, APIs
```

### 2.2 MCP Transport Options

MCP supports multiple transport mechanisms:

| Transport         | Use Case                               | Status        |
|-------------------|----------------------------------------|---------------|
| stdio             | Local CLI tools, direct subprocess     | Stable v1     |
| HTTP + SSE        | Remote servers, streaming responses   | Stable v1     |
| Streamable HTTP   | Production remote servers (2025+)      | Stable v1.1   |
| WebSocket         | Browser-based agents                   | Experimental  |

EdgeCore's Kagent Gateway exposes MCP via **Streamable HTTP** — the modern transport that supports both request/response and streaming in a single connection.

### 2.3 MCP Tool Schema

Every tool on the MCP gateway has a JSON Schema-defined interface:

```json
{
  "name": "search_web",
  "description": "Search the web for current information",
  "inputSchema": {
    "type": "object",
    "properties": {
      "query": {
        "type": "string",
        "description": "The search query"
      },
      "max_results": {
        "type": "integer",
        "default": 5,
        "description": "Maximum number of results to return"
      }
    },
    "required": ["query"]
  }
}
```

An LLM with access to this tool can use standard function-calling to invoke it. The MCP client handles transport, auth, and result formatting.

---

## 3. Agent-to-Agent Protocol (A2A)

### 3.1 What is A2A?

A2A (Agent-to-Agent) is an open protocol (originally Google, now Linux Foundation v1.0) that defines how AI agents communicate with each other. It is complementary to MCP:

- **MCP**: connects agents to *tools* (stateless, synchronous)
- **A2A**: connects agents to *other agents* (stateful, asynchronous)

```
When to use MCP vs A2A
+-------------------------+       +-------------------------+
| MCP                     |       | A2A                     |
| - Tools are stateless   |       | - Agents are stateful   |
| - Synchronous response  |       | - Multi-turn dialogue   |
| - Simple function call  |       | - Long-running tasks    |
| - No agent autonomy     |       | - Agent has capabilities|
+-------------------------+       +-------------------------+
| Example: search_web()   |       | Example: research_agent |
| Returns results now     |       | Takes time, reports back|
+-------------------------+       +-------------------------+
```

### 3.2 A2A Protocol Structure

A2A is built on JSON-RPC 2.0 over HTTP(S). The key concepts:

**Agent Card** (`/.well-known/agent.json`) — every A2A agent publishes a self-describing card:

```json
{
  "name": "Research Agent",
  "description": "Researches topics in depth",
  "url": "https://agents.edgecore.internal/research-agent",
  "version": "1.0",
  "capabilities": {
    "streaming": true,
    "pushNotifications": true,
    "stateTransitionHistory": true
  },
  "skills": [
    {
      "id": "deep-research",
      "name": "Deep Research",
      "description": "Conducts comprehensive research",
      "inputModes": ["text"],
      "outputModes": ["text", "file"]
    }
  ],
  "authentication": {
    "schemes": ["Bearer"]
  }
}
```

**Task lifecycle** via JSON-RPC:

```
Client                                        Server (Agent)
  |                                               |
  |  POST / (JSON-RPC tasks/send)                 |
  |---------------------------------------------->|
  |                                               |  AgentTask created
  |  POST / (JSON-RPC tasks/subscribe) + SSE      |
  |<----------------------------------------------|
  |                                               |
  |  SSE: TaskStatusUpdate (working)              |
  |<----------------------------------------------|
  |                                               |
  |  SSE: TaskStatusUpdate (working, artifact 1)  |
  |<----------------------------------------------|
  |                                               |
  |  SSE: TaskStatusUpdate (completed)            |
  |<----------------------------------------------|
  |                                               |
  |  POST / (JSON-RPC tasks/get)                  |
  |---------------------------------------------->|
  |  Response: full task with all artifacts       |
  |<----------------------------------------------|
```

### 3.3 A2A in EdgeCore

Every agent deployed on EdgeCore can optionally expose an A2A endpoint. The `AgentDeployment` spec enables this:

```yaml
apiVersion: edgecore.io/v1
kind: AgentDeployment
metadata:
  name: research-agent
spec:
  a2a:
    enabled: true
    port: 9090
    agentCard:
      name: "Research Agent"
      description: "Researches topics via web and document search"
      skills:
        - id: research
          name: Deep Research
          inputModes: [text]
          outputModes: [text, file]
```

Kagent automatically:
1. Registers the agent in the A2A agent registry.
2. Configures Istio to route `/.well-known/agent.json` to the card endpoint.
3. Injects authentication requirements on inbound A2A calls.

---

## 4. Kagent: The EdgeCore Gateway

### 4.1 What is Kagent?

Kagent (v0.9, CNCF Sandbox) is a Kubernetes-native agent gateway project built by the CNCF AI Working Group that provides:
- MCP tool registry with dynamic discovery
- A2A agent discovery and routing
- Kubernetes RBAC integration for agent permissions
- Standard Kubernetes CRD-based configuration

### 4.2 Kagent Architecture

```
EdgeCore Platform
+---------------------------------------------------------------------+
| Ingress / Istio                                                      |
|   mTLS enforced on all connections                                   |
+------------------------------+--------------------------------------+
|                              |                                      |
|  Kagent Agent Controller     |  Kagent MCP Gateway                 |
|  +------------------------+  |  +--------------------------------+  |
|  | Agent Registry         |  |  | Tool Registry                  |  |
|  | (A2A discovery)        |  |  | (MCP servers)                  |  |
|  | - Research Agent       |  |  | - search.brave.com             |  |
|  | - Code Agent           |  |  | - github.com/tools             |  |
|  | - Writer Agent         |  |  | - internal.jira/tools          |  |
|  +------------------------+  |  +--------------------------------+  |
|                              |                                      |
+------------------------------+--------------------------------------+
```

### 4.3 Kagent CRD: Agent Registration

```yaml
apiVersion: kagent.dev/v1alpha1
kind: Agent
metadata:
  name: research-agent
  namespace: agents
spec:
  # MCP tools available to this agent
  tools:
    - mcpServer: brave-search
    - mcpServer: github-tools
    - mcpServer: internal-jira
  
  # A2A capabilities
  a2a:
    enabled: true
    skills:
      - id: research
        name: Research
        description: Deep research on any topic
  
  # LLM routing (model selection)
  model:
    apiKeySecretRef:
      name: llm-credentials
      key: anthropic-api-key
    litellm:
      model: claude-sonnet-4-5
```

### 4.4 Kagent CRD: MCP Server Registry

```yaml
apiVersion: kagent.dev/v1alpha1
kind: MCPServer
metadata:
  name: brave-search
  namespace: tools
spec:
  # MCP server running as a K8s service
  type: StreamableHTTP
  url: http://mcp-brave-search.tools.svc.cluster.local:3000/mcp
  
  # Authentication credentials
  auth:
    type: bearer
    tokenSecretRef:
      name: brave-search-credentials
      key: api-key
  
  # OPA policy controlling which agents can use this tool
  accessPolicy:
    rego: |
      package tools.brave_search
      
      allow if {
        input.agent.namespace == "agents"
        input.tool.name in allowed_tools
      }
      
      allowed_tools := {"search_web", "get_top_results"}
```

---

## 5. Tool Call Flow with Policy Enforcement

```
1. Agent identifies tool call needed (LLM output)
2. MCP Client sends call to Kagent Gateway
3. Gateway OPA sidecar evaluates policy
4. IF allowed: route to MCP server
5. IF denied: return policy violation response

Detailed Flow:

Agent Container       Kagent Gateway              OPA               MCP Server
     |                     |                       |                    |
     |  tool_call(         |                       |                    |
     |  "search_web",      |                       |                    |
     |  {query: "..."})    |                       |                    |
     |-------------------->|                       |                    |
     |                     |  evaluate_policy(     |                    |
     |                     |  agent="research",    |                    |
     |                     |  tool="search_web",   |                    |
     |                     |  params={query})      |                    |
     |                     |---------------------->|                    |
     |                     |                       |  evaluate Rego     |
     |                     |                       |  rules             |
     |                     |  allow=true           |                    |
     |                     |<----------------------|                    |
     |                     |                                            |
     |                     |  POST /search_web                         |
     |                     |  {query: "...",                           |
     |                     |   Authorization: Bearer <secret>}         |
     |                     |------------------------------------------->|
     |                     |  results                                   |
     |                     |<-------------------------------------------|
     |  tool_result        |                                            |
     |<--------------------|                                            |
```

---

## 6. Credential Injection Pattern

Tools like GitHub, Jira, Slack require API credentials. EdgeCore never puts credentials in agent containers. Instead:

```
Credential Flow

1. Admin registers tool credentials:
   kubectl create secret generic github-creds \
     --from-literal=token=ghp_xxxx

2. External Secrets Operator syncs from vault:
   ExternalSecret --> Secret in K8s

3. Kagent MCPServer references secret:
   spec.auth.tokenSecretRef: {name: github-creds}

4. Kagent injects credentials at gateway level:
   Agent calls "github_create_pr" --> NO credentials needed
   Gateway adds Authorization header before forwarding to GitHub MCP server
   
5. Agent never sees credentials
   Agent only sees: tool results
```

---

## 7. Tool Rate Limiting and Quotas

Each MCP server can be configured with rate limits to prevent runaway agents:

```yaml
apiVersion: kagent.dev/v1alpha1
kind: MCPServer
metadata:
  name: brave-search
spec:
  rateLimit:
    requestsPerMinute: 60       # Per tool server
    requestsPerAgentPerMinute: 10  # Per individual agent
    burstMultiplier: 2          # Allow short burst
  
  quotas:
    dailyRequests: 1000          # Circuit break at daily limit
    monthlyTokens: 10000000      # For LLM-backed tools
```

This prevents:
- A buggy agent from hammering external APIs.
- Cost overruns on paid API tools.
- Agent loops from being undetectable.

---

## 8. A2A Multi-Agent Orchestration Pattern

```
Orchestrator Agent (A2A Client)
    |
    | tasks/send --> Research Agent (A2A Server)
    |              [researches for 30 seconds]
    | tasks/send --> Code Agent (A2A Server)
    |              [writes code for 15 seconds]
    |
    | Both tasks run in PARALLEL
    | Orchestrator waits via SSE streams
    |
    | When both complete:
    | tasks/send --> Writer Agent (A2A Server)
    |              [combines research + code into report]
    |
    | Final result returned to user
```

This enables true multi-agent parallel execution — each sub-agent is an independent MicroVM with independent compute resources, all coordinating via A2A over the platform mesh.

---

## 9. Protocol Version Reference

| Protocol | Version | Stability  | Governance          | Transport      |
|----------|---------|------------|---------------------|----------------|
| MCP      | 2025-11-25 | Stable  | Linux Foundation    | Streamable HTTP/SSE/stdio |
| A2A      | 1.0.0      | Stable  | Linux Foundation    | HTTP + SSE                |
| Kagent   | v0.9       | Beta (CNCF Sandbox) | CNCF Sandbox   | K8s controller |
| JSON-RPC | 2.0     | Stable     | JSON-RPC.org        | HTTP/WebSocket |

---

## 10. CLI Pipeline Gateway

CLI tools are composable via Unix pipes. MCP tools are sequential RPC calls. These are fundamentally different paradigms — wrapping a CLI as an MCP endpoint would strip out its core value (the ability to pipe its output into the next tool in real time). EdgeCore therefore treats CLI pipelines as a **first-class gateway concern**, separate from and complementary to MCP.

### 10.1 MCP vs CLI Pipeline: Two Distinct Paradigms

```
MCP (RPC model) — agent orchestrates step by step:

  Agent --MCP--> tool_A  --(result returned to agent)--> Agent
  Agent --MCP--> tool_B(result_A)  --(result)-->  Agent
  Agent --MCP--> tool_C(result_B)  --(result)-->  Agent

  3 round-trips. Agent holds all intermediate state in context window.


CLI Pipeline (composition model) — kernel orchestrates concurrently:

  Agent --CLIPipelineRequest--> Gateway --routes-to--> MicroVM executor:
    tool_A --stdout--> tool_B --stdout--> tool_C --output--> /workdir/result

  1 round-trip. Kernel moves bytes between tools concurrently.
  Agent context window holds zero intermediate state.
```

Neither paradigm replaces the other. MCP tools are the right choice for atomic, schema-driven operations. CLI pipelines are the right choice for multi-step workflows where composition, streaming, and zero context-window overhead matter.

### 10.2 Gateway Routing for CLI Pipelines

The Kagent gateway handles `CLIPipelineRequest` as a distinct request type, routing it to the CLI Pipeline Executor inside the agent's MicroVM rather than to an MCP endpoint:

```
Inbound CLIPipelineRequest
         |
         v
Kagent Gateway
  1. Verify JWT (Keycloak)
  2. Identify target AgentDeployment
  3. Request type: CLIPipelineRequest (not MCP tool_call)
         |
         v
  4. OPA: allow_pipeline? (full pipeline composition check)
         |
         v
  5. Route to agent's MicroVM via A2A / internal RPC
         |
         v
Agent MicroVM — CLI Pipeline Executor
  - Resolves tool binaries from /opt/cli-tools/bin
  - Wires fds: tool_A.stdout -> tool_B.stdin -> tool_C.stdin
  - Runs all steps concurrently via subprocess.Popen
  - Emits OTel spans (per step + root)
  - Returns final output + pipeline trace ID to gateway
         |
         v
Gateway returns result to agent caller
```

### 10.3 When to Use MCP vs CLI Pipeline

| Use Case | Protocol | Reason |
|----------|----------|--------|
| Single atomic tool call | MCP | Schema validation, standard tooling |
| Multi-step workflow | CLI Pipeline | Composability, concurrency, no context overhead |
| Streaming large output | CLI Pipeline | stdout pipe avoids buffering in agent |
| Tool requires real software backend | CLI Pipeline | Blender, LibreOffice run in MicroVM |
| Simple REST API wrapper | MCP | HTTP tools do not benefit from piping |
| REPL session (stateful) | CLI Pipeline (REPL mode) | Process kept alive across turns |

For the full CLI tools governance model — CRDs, credential injection, pipeline authorization, sandbox enforcement — see: [CLI Tools as First-Class Citizens](../11-cli-tools/01-cli-tools.md)

**Cross-references:**
- How agents handle tool security: [Security & Identity](../08-security-and-identity/01-security-and-identity.md)
- Framework-specific tool integration: [Agent Frameworks](../04-agent-frameworks/01-agent-frameworks.md)
- Gateway observability: [Observability](../09-observability/01-observability.md)
- CLI tool governance: [CLI Tools](../11-cli-tools/01-cli-tools.md)
- How agents are surfaced to users: [Agent Exposition](../12-agent-exposition/01-agent-exposition.md)
- Agent catalog and skill-based discovery: [Agent Catalog](../13-agent-catalog/01-agent-catalog.md)
- Delegated auth for tool calls: [Delegated Authentication](../14-delegated-auth/01-delegated-auth.md)
- Community: [Manifesto](../../MANIFESTO.md)

---

## 11. Roadblocks & Mitigations

| Roadblock | Root Cause | Mitigation |
|-----------|-----------|------------|
| **MCP server availability** | An MCP server crashes; all agents using it lose tool access | Kagent watches MCP server pod health. On crash, Kagent returns `503 tool_unavailable`. Agents receive structured error, not timeout. Redundant MCP server pods via K8s Deployment (2+ replicas). |
| **A2A adoption lag** | Not all external agents speak A2A v1.0 yet | Kagent supports HTTP REST fallback for non-A2A agents. Wrapper adapter converts REST calls to A2A format internally. |
| **Tool credential rotation causing downtime** | ESO rotates secret; Kagent hot-reloads; brief window of stale creds | ESO writes new secret before deleting old. Kagent credential cache has 5-minute TTL. Overlap window covers rotation safely. |
| **Kagent v0.9 CNCF Sandbox status** | Not yet production-graduated; API surface still evolving | Kagent's MCP+K8s integration is the right architecture. Pin to v0.9 tested release. EdgeCore maintains curated fork for critical fixes. v0.9 adds agent sandbox (bwrap), OIDC proxy auth, and token-exchange for model auth. Graduation to CNCF Incubating expected H1 2027. |
| **Rate limit bypass via many agent sessions** | Rate limits set per-agent-name, not per-user | Rate limits enforced at multiple levels: per-agent-name AND per-user-JWT-claim. Both must be within limits for call to proceed. |
| **Prompt injection via tool results** | Malicious data in web search result instructs agent to misuse tools | Layer 4 guardrails scan tool results before returning to agent. `max_result_length` parameter limits blast radius. Tool results treated as untrusted content in OPA policy. |

---

## 12. Frequently Asked Questions

**Q: Does EdgeCore require Kagent, or can I use a different MCP gateway?**
> Kagent is the recommended MCP/A2A gateway because it natively integrates Kubernetes RBAC, CRD-based tool registration, and mTLS via Istio. Any MCP-compatible gateway can be used instead — configure its endpoint in `AgentDeployment.spec.toolPolicy.gateway`. The platform contract only requires MCP Streamable HTTP compatibility.

**Q: What MCP protocol version does EdgeCore use?**
> MCP uses date-based spec versioning, not semantic "v1.x" numbers. EdgeCore targets the **`2025-06-18`** spec (community shorthand "v1.1") as its baseline, which added Streamable HTTP transport — a single bidirectional connection replacing the old HTTP+SSE split. The current latest stable spec is **`2025-11-25`**, which adds a Tasks API, icons metadata, OIDC Discovery support, and incremental OAuth scope consent. Protocol versions are negotiated in the `initialize` handshake using ISO date strings. Backward compatibility with the original stdio transport is maintained for local CLI tools. See the [MCP specification](https://spec.modelcontextprotocol.io/) for the full version history.

**Q: Can an agent expose its own MCP server (making it a tool for other agents)?**
> Yes. Set `AgentDeployment.spec.mcp.enabled: true`. The operator registers the agent's MCP endpoint in Kagent's ToolRegistry. Other agents can then call this agent's capabilities as a tool via standard MCP. This enables agent composition without A2A.

**Q: How does A2A authentication work between two EdgeCore agents?**
> Both agents have Keycloak-issued JWTs. When agent A calls agent B via A2A, it presents its JWT in the `Authorization: Bearer` header. Istio validates the JWT at the service mesh layer. B's A2A endpoint additionally checks OPA policy: `can agent_A's identity call agent_B's skills?`

**Q: What happens when a tool call takes longer than expected?**
> Kagent enforces `rateLimit.timeout` per tool (configurable in `CLIToolRegistry`). On timeout: the tool call is cancelled, an OTel span is emitted with `timeout` status, and a `504 tool_timeout` error is returned to the agent. The agent can retry with exponential backoff.

**Q: Can I add a custom MCP server for an internal API?**
> Yes. The fastest path: build a Python FastMCP server in ~20 lines, containerize it, deploy as a Kubernetes Service, and register it as a `kagent.dev/v1alpha1 MCPServer` CRD pointing to the service URL. No changes to EdgeCore core required. See the `examples/custom-mcp-server/` directory.

---

## 13. Official Resources

> Authoritative sources for protocols, gateway components, and standards implemented in this document.

### Protocol Specifications

| Protocol | Official Link | Version | Key Additions |
|----------|--------------|---------|---------------|
| MCP Spec (latest) | [modelcontextprotocol.io/specification/2025-11-25](https://modelcontextprotocol.io/specification/2025-11-25) | 2025-11-25 | Tasks API, OIDC Discovery, incremental OAuth scope, icons metadata |
| MCP Spec (baseline) | [modelcontextprotocol.io/specification/2025-06-18](https://modelcontextprotocol.io/specification/2025-06-18) | 2025-06-18 | Streamable HTTP transport (community "v1.1") |
| MCP Python SDK | [github.com/modelcontextprotocol/python-sdk](https://github.com/modelcontextprotocol/python-sdk) | Latest | Official Python MCP implementation |
| A2A Protocol | [github.com/a2aproject/A2A](https://github.com/a2aproject/A2A) | v1.0.0 | Linux Foundation; March 2026 |
| A2A Agent Card | [a2a.to/spec](https://a2a.to/spec) | v1.0.0 | `/.well-known/agent.json` format |
| JSON-RPC 2.0 | [jsonrpc.org/specification](https://www.jsonrpc.org/specification) | 2.0 | Underlying RPC protocol for MCP |

### Gateway Components

| Component | Official Link | Version |
|-----------|--------------|--------|
| Kagent | [kagent.dev](https://kagent.dev/) | v0.9 CNCF Sandbox |
| Kagent GitHub | [github.com/kagent-dev/kagent](https://github.com/kagent-dev/kagent) | v0.9 |
| FastMCP (Python) | [github.com/jlowin/fastmcp](https://github.com/jlowin/fastmcp) | Latest; rapid MCP server development |
| LiteLLM Proxy | [docs.litellm.ai/docs/proxy/quick_start](https://docs.litellm.ai/docs/proxy/quick_start) | v1.72; Phase 2 LLM gateway |

### Related Standards

| Standard | Official Link | Relevance |
|----------|--------------|----------|
| OAuth 2.0 (RFC 6749) | [rfc-editor.org/rfc/rfc6749](https://www.rfc-editor.org/rfc/rfc6749) | Auth for MCP OAuth scope consent |
| OIDC Core | [openid.net/specs/openid-connect-core-1_0.html](https://openid.net/specs/openid-connect-core-1_0.html) | MCP OIDC Discovery (2025-11-25) |
