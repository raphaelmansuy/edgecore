# Agent Frameworks: Integration Guide for EdgeCore

> **Cross-refs:** [Manifesto](../../MANIFESTO.md) | [SOTA Assessment](../00-sota-assessment/01-sota-assessment.md) | [Architecture](../03-architecture/01-architecture-overview.md) | [Gateway & Protocols](../06-gateway-and-protocols/01-gateway-and-protocols.md) | [Memory & State](../07-memory-and-state/01-memory-and-state.md) | [Evaluation](../16-evaluation/01-evaluation.md) | [Multi-modal](../17-multimodal/01-multimodal.md) | [Delegated Auth](../14-delegated-auth/01-delegated-auth.md) | [Local Dev](../15-local-dev/01-local-dev.md) | [**BYOA Guide**](../18-byoa/01-byoa.md)

---

## WHY: Framework Lock-in Is the Silent Killer of AI Platforms

Every six months the leading AI agent framework changes. Platforms that mandate one framework (LangChain in 2023, CrewAI in 2024, LangGraph in 2025) become obsolete each time the market moves. EdgeCore's framework-agnostic architecture means the platform never needs to be rebuilt when ADK v3.0, LangGraph v2.0, or an entirely new framework becomes dominant. The agent code changes; the platform does not.

For the architecture that enforces this, see [Architecture](../03-architecture/01-architecture-overview.md). For the MCP/A2A gateway that decouples protocol from framework, see [Gateway & Protocols](../06-gateway-and-protocols/01-gateway-and-protocols.md).

---

## 1. The Framework-Agnostic Principle

### 1.1 First Principles

EdgeCore's framework integration is governed by six principles derived from first principles of platform design:

| # | Principle | Constraint it Resolves | Implication |
|---|-----------|----------------------|-------------|
| P1 | **Framework Agnosticism** | Vendor lock-in to single AI framework | Platform only requires a container, health endpoint, and OTLP export — no framework SDK required |
| P2 | **Minimal Contract Surface** | Over-engineered SDKs impose hidden dependencies | Three requirements only: container, `/health`, OTLP. Everything else is opt-in |
| P3 | **Native MCP/A2A** | Every framework speaks a different tool protocol | MCP 2025-11-25 and A2A v1.0 are the canonical integration protocols — frameworks adapt, not the platform |
| P4 | **DRY Infrastructure** | Each framework re-inventing state, tracing, security | State (Dapr), observability (OTel), auth (Keycloak/SPIFFE), policy (OPA) are platform-provided, not framework-specific |
| P5 | **Upgrade Isolation** | Framework upgrade breaks platform | CRD API surface is stable; framework versions are pinned in agent image — platform upgrades independently |
| P6 | **Evidence-Based Selection** | Framework selected by preference, not fitness | Comparison matrix (Section 2) provides objective criteria; choose framework to match use case, not familiarity |

EdgeCore does not care which framework builds an agent. The platform only cares about three things:

```
EdgeCore Framework Contract
+------------------------------------------+
|  1. Container Image                      |
|     - Any base OS                        |
|     - Any language runtime               |
|     - Any agent framework                |
+------------------------------------------+
|  2. Health Endpoint                      |
|     GET /health → 200 OK                 |
|     (tells platform agent is alive)      |
+------------------------------------------+
|  3. OTEL Export (optional but expected)  |
|     OTLP endpoint injection via env var  |
|     (tells platform what agent is doing) |
+------------------------------------------+
```

Everything beyond this is an enhancement that agents can opt into.

---

## 2. Framework Comparison Matrix (May 2026)

| Dimension                | Google ADK          | LangGraph     | CrewAI        | OpenAI Agents | Strands       | Dapr Agents   |
|--------------------------|---------------------|---------------|---------------|---------------|---------------|---------------|
| **Language**             | Py/TS/Go/Java       | Python/JS     | Python        | Python        | Python/TS     | Python        |
| **State Model**          | Sessions API        | StateGraph    | FlowState     | Sessions      | ConvManager   | Actor Model   |
| **Tool Protocol**        | MCP + OpenAPI       | LangChain     | CrewAI tools  | MCP native    | MCP native    | Dapr bindings |
| **Agent-to-Agent**       | A2A native          | Custom API    | Delegation    | Handoffs      | Agent-as-Tool | Dapr invoke   |
| **Observability**        | OTEL + eval suite   | LangSmith     | OTEL hooks    | Built-in trace| OTEL native   | Dapr metrics  |
| **Memory**               | Sessions + Artifacts| Checkpointers | Memory obj    | SQLite/Redis  | ConvManager   | Dapr state    |
| **Workflow model**       | Graph/Seq/Par/2.0   | Graph/DAG     | Crews+Flows   | Agent+Handoff | Model-driven  | Actor         |
| **Ambient/event**        | ✅ Pub/Sub triggers | ✅ background | ❌            | ❌            | ❌            | ✅ Dapr sub   |
| **Multi-modal**          | ✅ Gemini Live      | ❌            | ❌            | ✅ gpt-real.  | ❌            | ❌            |
| **Human-in-the-loop**    | ✅ PolicyEngine     | ✅ Interrupts | ✅ Human input| ✅ HITL module| ✅ Interrupts | Custom        |
| **Sandbox agents**       | ❌                  | ❌            | ❌            | ✅ Sandbox    | ❌            | ❌            |
| **Guardrails**           | ✅ SecurityPlugin   | ⚠️ Custom    | ✅ Built-in   | ✅ Built-in   | ✅ Steering   | Custom        |
| **Model agnostic**       | YES (pref Gemini)   | YES           | YES           | YES           | YES           | YES           |
| **Production maturity**  | **High v2.0 Beta**  | High v1.1     | High v1.x     | **High 0.14** | Medium v0.x   | High v1.14    |
| **Stars (GitHub)**       | 19.4k               | 30.9k         | 50.4k         | 12k+          | 6.3k          | 24k (Dapr)    |

> **Version note**: Google ADK Python is at **v2.0 Beta** (May 2026) — a major release with Graph workflows, Ambient Agents, and Collaborative Agent teams. ADK TypeScript is at v1.0. OpenAI Agents SDK (not "Swarm") is at v0.14.8 with production Sandbox Agents, voice pipeline, and Realtime Agents. **LangGraph is at v1.1.10 stable** (v1.2.0a2 alpha track — do not use in production as of May 2026).

---

## 3. Google ADK

### 3.1 Overview (ADK v2.0 Beta, May 2026)

Google ADK (Agent Development Kit) is an open-source, code-first framework available in Python, TypeScript, Go, and Java. As of May 2026, **Python is at v2.0 Beta** and **TypeScript is at v1.0 GA**. ADK 2.0 is a major release introducing Graph-based workflows, Collaborative agent teams, and Ambient Agents.

```
ADK 2.0 Beta Feature Map
+--------------------------------------------------------------------+
|  AGENT TYPES          WORKFLOWS (2.0)     CONTEXT MANAGEMENT      |
|  LlmAgent             Graph-based routes  Context compression      |
|  SequentialAgent      Collaborative teams Context caching          |
|  ParallelAgent        Dynamic workflows   Rewind sessions          |
|  LoopAgent                                                         |
|  CustomAgent          TOOLS               EVALUATION              |
|  AmbientAgent <NEW>   MCP tools           User simulation          |
|  ResumeAgent <NEW>    OpenAPI tools       Environment simulation   |
|                       Action confirmations Custom metrics          |
|  MULTI-MODAL          Streaming tools     Criteria-based eval     |
|  Gemini Live API                                                   |
|  Audio/Video/Image    MODELS                                       |
|  Real-time streaming  Gemini, Claude,     DEPLOYMENT              |
|                       Gemma, Ollama,      Agent Runtime            |
|  ARTIFACTS API        vLLM, LiteLLM,      Cloud Run, GKE           |
|  Binary outputs       LiteRT-LM, Apigee   Agent Engine             |
+--------------------------------------------------------------------+
```

**Key strengths for EdgeCore**:
- Native A2A protocol support (expose and consume A2A agents in Python, Go, Java)
- Native MCP tool support (MCP tools + MCP server exposure)
- Built-in support for Gemini, Claude, Ollama, vLLM, LiteLLM, Apigee AI Gateway
- ADK Sessions API maps cleanly to EdgeCore's AgentSession CRD
- OpenTelemetry support built-in
- **ADK 2.0: Ambient Agents** — event-triggered, no human interaction required (maps to Dapr pub/sub on EdgeCore)
- **ADK 2.0: Graph workflows** — deterministic routing with code-based decision logic
- **ADK 2.0: Context compression** — automatic context window management
- **ADK 2.0: Artifacts API** — structured binary/file outputs alongside text responses
- **ADK 2.0: Action Confirmations** — pause for human approval before destructive tool calls

### 3.2 Deploying ADK Agent on EdgeCore

```python
# research_agent.py — Google ADK v2.0 agent
from google.adk.agents import LlmAgent
from google.adk.tools.mcp_tool.mcp_toolset import MCPToolset
import os

# Use MCP tools from EdgeCore's Kagent Gateway
mcp_server = MCPToolset.from_server(
    connection=os.environ["MCP_GATEWAY_URL"]
)

root_agent = LlmAgent(
    name="research_agent",
    model="gemini-2.5-flash",  # or claude-sonnet-4, gpt-4o, etc.
    instruction="""You are a research assistant. Use available 
    tools to answer questions thoroughly.""",
    tools=[mcp_server],
)
```

```yaml
# edgecore-agentdeployment.yaml
apiVersion: edgecore.io/v1
kind: AgentDeployment
metadata:
  name: research-agent
  namespace: agents
spec:
  image: my-registry/research-agent-adk:v2.0
  framework: adk
  compute:
    runtime: kata-fc
    cpu: "2"
    memory: "4Gi"
  env:
    - name: MCP_GATEWAY_URL
      valueFrom:
        secretKeyRef:
          name: edgecore-gateway
          key: mcp-url
    - name: OTEL_EXPORTER_OTLP_ENDPOINT
      valueFrom:
        fieldRef:
          fieldPath: metadata.annotations['edgecore.io/otel-endpoint']
```

### 3.3 ADK 2.0 Graph-Based Workflows

ADK 2.0 introduces Graph-based agent workflows — deterministic routing with full control over task flow:

```python
# ADK 2.0 Graph-based workflow example
from google.adk.agents import LlmAgent
from google.adk.workflows import GraphAgent  # ADK 2.0

# Sub-agents
fetcher = LlmAgent(name="Fetcher", model="gemini-flash-latest",
                   instruction="Retrieve the requested data.")
analyst = LlmAgent(name="Analyst", model="gemini-flash-latest",
                   instruction="Analyze the data and extract insights.")
reporter = LlmAgent(name="Reporter", model="gemini-flash-latest",
                    instruction="Summarize findings into a report.")

# Graph workflow: Fetcher -> Analyst -> Reporter
# ADK 2.0 graph routes define explicit data flow
# See: https://adk.dev/workflows/graph-routes/
```

### 3.4 ADK 2.0 Ambient Agents on EdgeCore

ADK 2.0 Ambient Agents run without human interaction — they are triggered by events. On EdgeCore, use Dapr pub/sub as the event transport:

```
ADK Ambient Agent on EdgeCore
+----------------------+      +------------------+      +-------------------+
| Event Source         |      | Dapr Pub/Sub     |      | Ambient Agent Pod  |
| (NATS/Kafka/         |----->| Topic:           |----->| adk api_server     |
|  Redis Streams/      |      | agent.triggers   |      | --trigger_sources  |
|  Cron/Webhook)       |      +------------------+      | pubsub,eventarc    |
+----------------------+                                +-------------------+
                                                                 |
                                                                 v
                                                        Auto-creates session
                                                        Runs agent with event
                                                        Publishes result back
```

```python
# ambient_agent.py — ADK Ambient Agent on EdgeCore
from google.adk.agents import LlmAgent
import json

def parse_event(raw_event: str) -> dict:
    """Parse incoming Dapr/Pub-Sub event payload."""
    try:
        event = json.loads(raw_event)
    except json.JSONDecodeError as e:
        return {"error": f"Failed to parse: {e}"}
    return {"data": event.get("data"), "attributes": event.get("attributes", {})}

root_agent = LlmAgent(
    model="gemini-flash-latest",
    name="event_processor",
    instruction="Process incoming events. Use parse_event to extract data.",
    tools=[parse_event],
)
```

```yaml
# Ambient AgentDeployment with trigger support
apiVersion: edgecore.io/v1
kind: AgentDeployment
metadata:
  name: event-processor-agent
spec:
  image: my-registry/ambient-agent:v1.0
  framework: adk
  trigger:                        # EdgeCore ambient mode (Phase 2)
    type: pubsub
    pubsubName: agent-pubsub
    topicName: agent.triggers
  compute:
    runtime: kata-fc
    cpu: "1"
    memory: "2Gi"
```

### 3.5 ADK Session Mapping

```
ADK Session Lifecycle         EdgeCore Mapping
+--------------------+        +----------------------+
| adk.SessionService |        | AgentSession CRD     |
| - create()         |  <-->  | - spec.userId        |
| - get()            |  <-->  | - spec.agentDeploymt |
| - delete()         |  <-->  | - status.phase       |
| - list()           |  <-->  | - kubectl get sessions|
+--------------------+        +----------------------+

ADK 2.0 Additional Mappings:
  ResumeAgent.checkpoint  <-->  AgentSession.status.lastCheckpoint
  Artifacts API output    <-->  S3 bucket (via JuiceFS/MinIO)
  Context compression     <-->  Handled inside ADK, visible in OTel span
  Action confirmation     <-->  ApprovalRequest CRD (Phase 2)
```

---

## 4. LangGraph

### 4.1 Overview

LangGraph is a low-level orchestration framework for building stateful, durable agents as directed graphs. At **v1.1.10 stable** (v1.2.0a2 alpha — not yet production-ready), it is the most popular framework for complex multi-step workflows.

**Key strengths**:
- Durable execution (survives failures, resumes from checkpoint)
- Human-in-the-loop interrupts
- Comprehensive state management with TypedDict
- LangSmith integration for debugging and evaluation
- Can run any LLM via LangChain integrations

### 4.2 Deploying LangGraph Agent on EdgeCore

```python
# agent.py — LangGraph agent with Dapr state persistence
from langgraph.graph import StateGraph, MessagesState
from langgraph.checkpoint.memory import MemorySaver
from langchain_anthropic import ChatAnthropic
import os

# Use EdgeCore's Dapr-backed checkpointer
from edgecore_sdk.checkpointers import DaprCheckpointer

checkpointer = DaprCheckpointer(
    dapr_url=os.environ["DAPR_URL"],
    store_name="agent-sessions",
    session_id=os.environ["AGENT_SESSION_ID"],
)

def research_node(state: MessagesState):
    model = ChatAnthropic(model="claude-sonnet-4-5")
    response = model.invoke(state["messages"])
    return {"messages": [response]}

builder = StateGraph(MessagesState)
builder.add_node("researcher", research_node)
builder.add_edge("__start__", "researcher")
graph = builder.compile(checkpointer=checkpointer)
```

### 4.3 LangGraph State Persistence via Dapr

```
LangGraph State Checkpoint Flow
+------------------+     +------------------+     +------------------+
|  LangGraph       |     |  Dapr Sidecar    |     |  State Backend   |
|  graph.invoke()  |     |                  |     |  (Redis/Postgrs) |
|                  |---->| PUT /v1.0/state  |---->|  Key-value store |
| After each node, |     |  sessions/       |     |                  |
| checkpoint saved |     |  {session_id}    |     |                  |
+------------------+     +------------------+     +------------------+
       ^                                                   |
       |                                                   |
       +------- On wake-up: load from Dapr ---------------+
```

---

## 5. CrewAI

### 5.1 Overview

CrewAI is a standalone multi-agent framework focused on role-based agent teams (Crews) and event-driven workflows (Flows). At v1.14, it is the most starred AI agent framework on GitHub (50k+).

**Key strengths**:
- Role-based agent design (analyst, researcher, writer)
- Hierarchical agent delegation
- Flow + Crew composition for complex pipelines
- Independent from LangChain — lean and fast
- Enterprise: CrewAI AMP (Crew Control Plane)

### 5.2 Deploying CrewAI Agent on EdgeCore

```python
# crew.py — CrewAI research pipeline
from crewai import Agent, Crew, Task, Process
from crewai.tools.mcp import MCPServerAdapter
import os

# Connect to EdgeCore's MCP Gateway
mcp_tools = MCPServerAdapter(
    server_url=os.environ["MCP_GATEWAY_URL"],
    auth_token=os.environ["AGENT_IDENTITY_TOKEN"],
)

researcher = Agent(
    role="Senior Research Analyst",
    goal="Uncover cutting-edge developments",
    backstory="Expert researcher with 10 years experience",
    tools=mcp_tools.get_tools(categories=["search", "web"]),
    verbose=True,
)

analyst = Agent(
    role="Technical Writer",
    goal="Create clear, accurate reports",
    backstory="Technical writer specializing in AI",
    verbose=True,
)

research_task = Task(
    description="Research {topic} comprehensively",
    expected_output="Detailed findings with citations",
    agent=researcher,
)

report_task = Task(
    description="Write a professional report",
    expected_output="Formatted markdown report",
    agent=analyst,
)

crew = Crew(
    agents=[researcher, analyst],
    tasks=[research_task, report_task],
    process=Process.sequential,
    verbose=True,
)
```

### 5.3 CrewAI Flows on EdgeCore

CrewAI Flows are event-driven state machines — they map naturally to EdgeCore's event bus:

```python
from crewai.flow.flow import Flow, listen, start
from pydantic import BaseModel
import dapr.clients as dapr

class ResearchState(BaseModel):
    topic: str = ""
    findings: list = []
    report: str = ""

class ResearchFlow(Flow[ResearchState]):
    
    @start()
    def receive_task(self):
        # Task arrives via Dapr pub/sub
        return {"topic": self.state.topic}
    
    @listen(receive_task)
    def run_research_crew(self, task_data):
        result = research_crew.kickoff(inputs=task_data)
        self.state.findings = result.raw
        return result
    
    @listen(run_research_crew)
    def publish_result(self, crew_result):
        # Publish result back to Dapr message bus
        with dapr.DaprClient() as d:
            d.publish_event(
                pubsub_name="agent-pubsub",
                topic_name="research.results",
                data=str(crew_result),
            )
```

---

## 6. Strands Agents SDK

### 6.1 Overview

Strands Agents is AWS's open-source agent harness SDK (released 2025, v0.x). Built from production systems inside Amazon, it provides a minimal but complete agent loop with excellent observability hooks.

**Key strengths**:
- Model-driven design (agent adapts to model behavior)
- Built-in OpenTelemetry support
- Steering handlers for guardrails
- Native AgentCore integration
- Simple API: Agent + tools + hooks

### 6.2 Strands on EdgeCore

```python
# agent.py — Strands agent on EdgeCore
from strands import Agent, tool
from strands.hooks import BeforeToolCallEvent, AfterToolCallEvent
from strands.tools.mcp import MCPClient
from mcp import sse_client, SSEServerParams
import os

# Connect to EdgeCore MCP Gateway via SSE transport
gateway = MCPClient(lambda: sse_client(
    SSEServerParams(
        url=os.environ["MCP_GATEWAY_URL"],
        headers={"Authorization": f"Bearer {os.environ['AGENT_IDENTITY_TOKEN']}"}
    )
))

def audit_tool_call(event: BeforeToolCallEvent):
    """Log every tool call for audit trail."""
    # OTel trace attribute injection
    event.span_attributes = {
        "session_id": os.environ["AGENT_SESSION_ID"],
        "tool_name": event.tool_use["name"],
    }

agent = Agent(
    tools=[gateway],
    hooks=[audit_tool_call],
    trace_attributes={
        "service.name": "strands-agent",
        "edgecore.deployment": os.environ.get("AGENT_DEPLOYMENT_NAME", "unknown"),
    },
)
```

---

## 7. Nous Hermes Agent

### 7.1 Overview

Nous Hermes is an agent that stores its persistent state in `~/.hermes/` — a file-based structure containing:
- `~/.hermes/memories/` — long-term episodic memories
- `~/.hermes/skills/` — learned skills (Python functions)
- `~/.hermes/trajectories/` — past task trajectories
- `~/.hermes/hermes.db` — SQLite database for structured data

This makes Hermes fundamentally different from stateless agents — it REQUIRES persistent file storage.

### 7.2 Hermes File Store on EdgeCore

EdgeCore solves the Hermes persistent state problem using JuiceFS — a distributed POSIX filesystem that stores data in S3-compatible object storage.

```
Hermes Agent State Flow
+------------------+
| Hermes Agent     |
| reads/writes     |
| ~/.hermes/       |
+--------+---------+
         |
         | POSIX filesystem calls
         v
+--------+---------+
| JuiceFS FUSE     |  Mounted at /home/agent/.hermes
| Client           |  Runs in MicroVM
+--------+---------+
         |
         | S3 API calls
         v
+--------+---------+
| MinIO / S3       |  Durable object storage
| (persistent)     |  Survives agent restarts
+------------------+
```

```yaml
# edgecore manifest for Hermes agent
apiVersion: edgecore.io/v1
kind: AgentDeployment
metadata:
  name: hermes-agent
spec:
  image: nousresearch/hermes-agent:latest
  framework: hermes
  memory:
    persistent:
      enabled: true
      type: juicefs-volume
      mountPath: /home/agent/.hermes
      bucket: s3://edgecore-hermes-state
      subPath: "{{.session.userId}}"  # Per-user state isolation
```

### 7.3 JuiceFS Mount for Persistent State

The operator injects a JuiceFS init container that mounts the persistent volume before the agent starts:

```
Pod startup sequence for Hermes:

1. Init Container: juicefs-mount
   - Authenticates to S3
   - Mounts bucket at /home/agent/.hermes
   - Exits successfully (FUSE daemon stays)
   
2. Agent Container: hermes-agent
   - Finds ~/.hermes/ already populated with prior state
   - Can read/write memories, skills, trajectories
   - Normal operation
   
3. On Sleep:
   - JuiceFS flushes dirty pages to S3
   - All writes durable within ~1 second
```

---

## 8. OpenAI Agents SDK

### 8.1 Overview (v0.14.8, May 2026)

OpenAI's Agents SDK (formerly "Swarm") is a production-ready framework for building multi-agent systems. At v0.14.8, it is substantially more capable than its Swarm predecessor.

**Key features as of v0.14.8**:
- **Agent loop** — built-in loop with tool invocation and LLM turns
- **Handoffs** — delegate between specialist agents via function calls
- **Sandbox Agents** — isolated workspace with file system, shell, memory capabilities
- **Guardrails** — parallel input/output validation with fail-fast semantics
- **Sessions** — persistent memory across runs (SQLite, Redis, MongoDB, Dapr backends)
- **Human-in-the-loop** — built-in `human_in_the_loop` interrupt module
- **Realtime Agents** — voice with `gpt-realtime-1.5`: STT + agent + TTS pipeline
- **MCP tool calling** — first-class MCP server integration
- **LiteLLM support** — any model via LiteLLM provider
- **Tracing** — built-in trace export to OpenAI eval + fine-tuning pipeline

### 8.2 OpenAI Agents on EdgeCore

```python
# agent.py — OpenAI Agents SDK v0.14.x on EdgeCore
from agents import Agent, Runner
from agents.mcp import MCPServerSse
from agents.extensions.models.litellm_model import LiteLLMModel
import os

# Use EdgeCore's MCP Gateway via SSE transport
mcp_server = MCPServerSse(
    params={"url": os.environ["MCP_GATEWAY_URL"]},
    client_session_timeout_seconds=300,
)

# Use any model via LiteLLM (EdgeCore LLM Gateway integration)
model = LiteLLMModel(
    model_id=os.environ.get("AGENT_MODEL", "anthropic/claude-sonnet-4"),
    base_url=os.environ.get("LLM_GATEWAY_URL"),  # EdgeCore LLM Gateway
)

# Triage agent routes to specialists
triage_agent = Agent(
    name="Triage",
    instructions="Route user requests to the appropriate specialist.",
    model=model,
    mcp_servers=[mcp_server],
    handoffs=[research_agent, code_agent],  # v0.14 pattern
)

research_agent = Agent(
    name="Research",
    instructions="You are a research specialist.",
    model=model,
    mcp_servers=[mcp_server],
)

code_agent = Agent(
    name="Code",
    instructions="You are a coding specialist.",
    model=model,
)

# Run with EdgeCore session ID
import asyncio
async def main():
    result = await Runner.run(triage_agent, "Research topic X",
                              session_id=os.environ["AGENT_SESSION_ID"])
    print(result.final_output)

asyncio.run(main())
```

### 8.3 OpenAI Agents SDK Session with Dapr

The SDK supports a `DaprSession` backend out of the box for EdgeCore-native session storage:

```python
# Use DaprSession for EdgeCore-native state persistence
from agents.extensions.memory.dapr_session import DaprSession

session = DaprSession(
    store_name="agent-sessions",
    session_id=os.environ["AGENT_SESSION_ID"],
)

result = await Runner.run(triage_agent, "Hello", session=session)
```

### 8.4 Human-in-the-Loop with OpenAI Agents SDK

The SDK's `human_in_the_loop` module integrates with EdgeCore's webhook notification system:

```python
# HITL with OpenAI Agents SDK on EdgeCore
from agents import Agent, Runner
from agents.human_in_the_loop import interrupt
import os

async def approve_action(context, action: str) -> bool:
    """Post approval request to EdgeCore webhook; block until resolved."""
    # In production: POST to /api/approvals; await resolution via SSE
    print(f"Approval needed for: {action}")
    return True  # Replace with real approval flow

review_agent = Agent(
    name="Reviewer",
    instructions="Review the proposed action and request approval if needed.",
    tools=[
        interrupt("approve_deployment", approve_action,
                  description="Request human approval before deploying")
    ],
)

---

## 9. Custom / In-House Agents

Many enterprise teams have custom agent frameworks. EdgeCore's contract-based approach means any agent that can:
1. Run as a container.
2. Expose `GET /health`.
3. Export OTel spans (optional but recommended).

...is a valid EdgeCore agent with zero framework-specific work required.

```python
# Minimal custom agent that satisfies the contract
from fastapi import FastAPI
from opentelemetry import trace
from opentelemetry.sdk.trace import TracerProvider
from opentelemetry.exporter.otlp.proto.grpc.trace_exporter import OTLPSpanExporter
import os

app = FastAPI()
tracer = trace.get_tracer("my-custom-agent")

@app.get("/health")
async def health():
    return {"status": "ok"}

@app.post("/tasks")
async def handle_task(task: dict):
    with tracer.start_as_current_span("handle_task") as span:
        span.set_attribute("task.type", task.get("type"))
        # ... agent logic ...
        result = my_agent_logic(task)
        return {"result": result}
```

---

## 10. Framework Selection Decision Guide

```
START: What is your primary use case?
|
+--[Multi-step research / long-running tasks]
|   What is your team's primary language?
|   Python --> LangGraph (best durable execution)
|   Multi-language --> Google ADK (Python/TS/Go/Java)
|
+--[Multi-agent workflows with role-based teams]
|   --> CrewAI (best team-based orchestration)
|
+--[Simple agents, AWS ecosystem]
|   --> Strands Agents SDK (minimal overhead)
|
+--[File-based persistent state / skill learning]
|   --> Nous Hermes (unique file-based memory)
|
+--[Kubernetes-native operations agents]
|   --> Kagent (built for K8s ops use cases)
|
+--[Enterprise existing agent codebase]
|   --> Custom adapter (any language, minimal contract)
|
+--[Experimentation / Rapid prototyping]
|   --> Google ADK + Agent Studio (visual builder)
|
+--[BYOA: Developer already uses Claude Code / Codex / Pi]
|   --> CodingAgentDeployment (Category 1, see doc 18)
|
+--[BYOA: Self-hosted LLM (Hermes, Llama, Mistral)]
|   --> vLLM + ModelCatalogEntry in LLM Gateway (Category 2, see doc 18)
|
+--[BYOA: External agent API to proxy]
    --> AgentProxyBinding CRD (Category 3, see doc 18)
```

**Cross-references:**
- How tools work for all frameworks: [Gateway & Protocols](../06-gateway-and-protocols/01-gateway-and-protocols.md)
- How state persists across all frameworks: [Memory & State](../07-memory-and-state/01-memory-and-state.md)
- Deploy on platform: [Architecture](../03-architecture/01-architecture-overview.md)
- Delegated auth for agent-on-behalf-of-user: [Delegated Authentication](../14-delegated-auth/01-delegated-auth.md)
- Community: [Manifesto](../../MANIFESTO.md)

---

## 11. SDK Note — `edgecore_sdk`

Several code examples reference `from edgecore_sdk.checkpointers import DaprCheckpointer` and similar imports. The `edgecore_sdk` Python package is a thin helper library (Phase 2 deliverable) that provides:

- `DaprCheckpointer` — LangGraph-compatible checkpointer backed by Dapr state store
- `EdgeCoreStateAdapter` — CrewAI memory adapter using Dapr
- `OTelAgentTracer` — convenience wrapper for agent-aware OTel spans
- `DevTokenIssuer` — local development token generation

Until `edgecore_sdk` is published, the `DaprCheckpointer` can be implemented directly:

```python
# Minimal DaprCheckpointer without edgecore_sdk dependency
from langgraph.checkpoint.base import BaseCheckpointSaver
import dapr.clients as dapr_client
import json, os

class DaprCheckpointer(BaseCheckpointSaver):
    def __init__(self, store_name: str = "agent-sessions"):
        self._store = store_name
        self._session_id = os.environ.get("AGENT_SESSION_ID", "dev-session")

    def get(self, config):
        key = f"{self._session_id}-checkpoint"
        with dapr_client.DaprClient() as d:
            resp = d.get_state(self._store, key)
            return json.loads(resp.data) if resp.data else None

    def put(self, config, checkpoint, metadata, new_versions):
        key = f"{self._session_id}-checkpoint"
        with dapr_client.DaprClient() as d:
            d.save_state(self._store, key, json.dumps(checkpoint))
        return config
```

---

## 12. Roadblocks & Mitigations

| Framework | Roadblock | Mitigation |
|-----------|-----------|------------|
| **LangGraph** | LangSmith-specific checkpointers not compatible with Dapr | Use `DaprCheckpointer` (edgecore_sdk or manual impl above). LangSmith tracing still works via OTEL export. |
| **CrewAI** | CrewAI AMP (managed cloud) can conflict with self-hosted deployment assumptions | Set `CREWAI_DISABLE_AMP=true` env var. All state routes through Dapr locally. AMP is opt-in. |
| **Google ADK** | ADK default deployment targets Vertex AI Agent Builder | Use `adk.LocalRunner` or `adk.ContainerRunner`. Set `GOOGLE_CLOUD_PROJECT` to a dummy value if not using Vertex. |
| **Strands** | Strands SDK still in v0.x — breaking changes possible | Pin to a specific version in `requirements.txt`. EdgeCore adapter tests pinned versions. |
| **Nous Hermes** | `~/.hermes/` paths are hardcoded in Hermes agent behavior | Use JuiceFS FUSE mount at exact path `/home/agent/.hermes/`. No Hermes code changes required. |
| **AutoGen v0.4** | AutoGen's event-driven runtime requires long-running asyncio loops | Run in a dedicated asyncio-compatible container. Use Dapr pub/sub as the event bus instead of AutoGen's internal one. |
| **Custom/in-house** | Proprietary agent binary with no health endpoint | Wrap in a lightweight sidecar process that polls the agent and exposes `/health`. OTel export can be added at the wrapper level. |

---

## 13. Frequently Asked Questions

**Q: Can I use multiple frameworks in the same EdgeCore cluster?**
> Yes. Each `AgentDeployment` declares its own framework independently. An ADK agent and a CrewAI agent can coexist in the same namespace, share tools via the Kagent gateway, and communicate via A2A — without any framework-level integration code.

**Q: Does the framework choice affect isolation?**
> No. All frameworks run inside the same Kata+Firecracker MicroVM isolation regardless of framework. The framework runs inside the container; the container runs inside the MicroVM. Isolation is a compute-plane concern, not a framework concern.

**Q: My framework requires a GPU. Is that supported?**
> Yes. `AgentDeployment.spec.compute` supports `nvidia.com/gpu` resource requests. The MicroVM must run on a GPU-equipped node with the NVIDIA Kata device plugin. Note: Firecracker does not yet support GPU passthrough natively; Kata+QEMU (`kata-qemu-nvidia-gpu` runtime class) is recommended for GPU agents.

**Q: Can I mix Python and Go agents?**
> Yes. The agent container contract (health endpoint + OTel) has no language requirement. Python, Go, TypeScript, Java, Rust — any language that can serve HTTP and emit OTLP traces qualifies. The `edgecore_sdk` is Python-first; Go SDK is a Phase 4 roadmap item.

**Q: LangGraph has its own Platform (LangGraph Platform) — why use EdgeCore instead?**
> LangGraph Platform is excellent if you're 100% on LangGraph and comfortable with LangChain Inc's hosted or self-hosted offering. EdgeCore is the right choice if: (a) you need framework diversity in one platform, (b) you need MicroVM-grade isolation, (c) you need MCP/A2A protocol compatibility across multiple agent types, or (d) you need full data sovereignty with no SaaS dependency.

**Q: How does the AutoGen v0.4 event-driven model map to EdgeCore?**
> AutoGen v0.4 uses an async message-passing model (RuntimeContext + agents as message handlers). This maps to EdgeCore's Dapr pub/sub: each AutoGen agent becomes a Dapr subscriber. The AutoGen runtime's internal event bus is replaced by Dapr topics. This requires a thin adapter (`edgecore_sdk.autogen_adapter`) but no changes to agent logic.

**Q: What about OpenAI Swarm / Agents SDK?**
> OpenAI Agents SDK (v0.14.8, previously called Swarm) is a production-grade SDK with sandbox agents, voice/realtime pipeline, guardrails, and Dapr session backend support. It deploys as a standard Python container on EdgeCore. Use the `DaprSession` backend for EdgeCore-native state persistence. Wrap Handoffs in A2A calls for cross-cluster delegation. See [Delegated Authentication](../14-delegated-auth/01-delegated-auth.md).

**Q: What are the key ADK 2.0 features I should know about for EdgeCore integration?**
> ADK 2.0 Beta introduces: (1) **Graph-based workflows** — deterministic agent routing replacing purely LLM-driven delegation; (2) **Ambient Agents** — event-triggered agents using Pub/Sub or Eventarc triggers that map to EdgeCore's Dapr pub/sub; (3) **Resume Agents** — checkpointed long-running agents that survive interruption; (4) **Context compression** — automatic prompt compaction when context limits are reached; (5) **Action Confirmations** — pause-and-verify before destructive operations; (6) **Artifacts API** — structured binary/file outputs. All of these integrate with EdgeCore's architecture. See [SOTA Assessment](../00-sota-assessment/01-sota-assessment.md) for gap analysis.

**Q: Does ADK 2.0 Ambient Agent require GCP Pub/Sub?**
> No. While ADK 2.0 documentation uses GCP Pub/Sub as the example trigger source, EdgeCore's Dapr abstraction makes the message bus swappable. Use `trigger_sources=["pubsub"]` with Dapr's pub/sub component configured to use NATS, Kafka, Redis Streams, or any other supported backend. The agent code is identical regardless of the underlying message bus.

---

## 14. Bring-Your-Own Agent (BYOA): CLI Coding Agents as Framework Equals

CLI coding agents — Claude Code, OpenAI Codex CLI, GitHub Copilot CLI, Pi, Hermes Agent — are not agent frameworks. They are **complete agents** that ship with their own reasoning loop, tool execution, and LLM integration. They require a different integration contract than LangGraph or ADK.

EdgeCore treats them as first-class citizens via the `CodingAgentDeployment` CRD (see [BYOA Guide](../18-byoa/01-byoa.md) for full specification).

```
CLI Coding Agent vs Framework Agent — Key Differences

+============================+  +================================+
| Framework Agent            |  | CLI / Server Agent             |
| (LangGraph, ADK, CrewAI)   |  | (Claude Code, Codex, Pi,       |
|                            |  |  Hermes Agent)                 |
+----------------------------+  +--------------------------------+
| You write agent logic      |  | Agent logic is the binary      |
| Platform provides runtime  |  | Binary IS the runtime          |
| SDK dictates structure     |  | No SDK: stdin/stdout/files     |
| HTTP endpoint required     |  | Headless/CLI/API server        |
| Stateless OK (Dapr state)  |  | Needs real POSIX filesystem    |
| Tool calls via MCP/A2A     |  | Tool calls via shell exec      |
| Deploy: AgentDeployment    |  | Deploy: CodingAgentDeployment  |
+============================+  +================================+
```

**BYOA agent comparison matrix:**

| Agent | License | LLM Provider | Protocol | Auth | Memory | EdgeCore Deploy |
|-------|---------|-------------|----------|------|--------|----------------|
| Claude Code | Proprietary | Anthropic | Headless CLI (`--print`) | ANTHROPIC_API_KEY | CLAUDE.md | CodingAgentDeployment |
| OpenAI Codex CLI | Apache-2.0 | OpenAI | Headless CLI (`--approval-policy auto`) | OPENAI_API_KEY | AGENTS.md | CodingAgentDeployment |
| GitHub Copilot CLI | Proprietary | GitHub/BYOK | Headless CLI (`--allow-all`) | GH_TOKEN | copilot-instructions.md | CodingAgentDeployment |
| Pi (pi.dev) | MIT | Any provider | RPC (JSONL stdin/stdout) | Any API key | .pi.md | CodingAgentDeployment |
| **Hermes Agent** | **MIT** | **Any provider** | **API server / ACP stdio** | Any API key | **AGENTS.md + SOUL.md + MEMORY.md** | **CodingAgentDeployment** |
| **OpenClaw** | **MIT** | **Any provider** | **Gateway daemon (port 18789)** | **Any API key** | **`~/.openclaw` + skills** | **CodingAgentDeployment (daemon mode)** |

> **Naming note:** `Hermes Agent` (the application) and `Hermes 3` (the LLM model weights, HuggingFace) are both from Nous Research but are architecturally distinct. Hermes Agent is a Category 1 autonomous agent; Hermes 3 weights served via vLLM are a Category 2 inference server. See [BYOA Guide](../18-byoa/01-byoa.md) for details.

For full integration guides per agent, see [BYOA Guide](../18-byoa/01-byoa.md).

**Cross-references:**
- Workspace isolation and CRD spec: [BYOA Guide](../18-byoa/01-byoa.md)
- Security model for coding agents: [Security & Identity](../08-security-and-identity/01-security-and-identity.md)
- Credential injection: [Delegated Auth](../14-delegated-auth/01-delegated-auth.md)
- Observability: [Observability](../09-observability/01-observability.md)

---

## 11. Official Resources

> Verified framework documentation and protocol specs used as design inputs for EdgeCore's multi-framework support.

### Agent Frameworks

| Framework | Official Docs | SDK Repo | Current Version |
|-----------|--------------|----------|----------------|
| Google ADK | [google.github.io/adk-docs](https://google.github.io/adk-docs/) | [github.com/google/adk-python](https://github.com/google/adk-python) | v2.0 Beta (Python), v1.0 GA (TS/Go/Java) |
| LangGraph | [langchain-ai.github.io/langgraph](https://langchain-ai.github.io/langgraph/) | [github.com/langchain-ai/langgraph](https://github.com/langchain-ai/langgraph) | v1.1.10 stable (v1.2.0a2 alpha) |
| CrewAI | [docs.crewai.com](https://docs.crewai.com/) | [github.com/crewAIInc/crewAI](https://github.com/crewAIInc/crewAI) | v1.14.4 |
| OpenAI Agents SDK | [openai.github.io/openai-agents-python](https://openai.github.io/openai-agents-python/) | [github.com/openai/openai-agents-python](https://github.com/openai/openai-agents-python) | v0.14.8 |
| Strands Agents | [strandsagents.com](https://strandsagents.com/) | [github.com/strands-agents/sdk-python](https://github.com/strands-agents/sdk-python) | v0.x AWS open source |
| Dapr Agents | [dapr.io/blog/2025/02/04/introducing-dapr-agents](https://dapr.io/blog/2025/02/04/introducing-dapr-agents/) | [github.com/dapr/dapr-agents](https://github.com/dapr/dapr-agents) | v1.14+ |

### Communication Protocols

| Protocol | Official Link | Version | EdgeCore Usage |
|----------|--------------|---------|----------------|
| MCP | [modelcontextprotocol.io](https://modelcontextprotocol.io/) | 2025-11-25 | Tool protocol for all framework agents |
| A2A | [github.com/a2aproject/A2A](https://github.com/a2aproject/A2A) | v1.0.0 | Agent-to-agent calls (framework-agnostic) |

### LLM Access Patterns

| Pattern | Official Link | Relevance |
|---------|--------------|----------|
| OpenAI Chat Completions | [platform.openai.com/docs/api-reference/chat](https://platform.openai.com/docs/api-reference/chat) | Universal adapter interface |
| LiteLLM Proxy | [docs.litellm.ai/docs/proxy/quick_start](https://docs.litellm.ai/docs/proxy/quick_start) | Phase 2 LLM gateway (100+ providers) |
| OpenAI Realtime API | [platform.openai.com/docs/guides/realtime](https://platform.openai.com/docs/guides/realtime) | Voice agents (Phase 3) |
