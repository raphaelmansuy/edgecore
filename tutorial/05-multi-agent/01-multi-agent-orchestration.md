# Tutorial 5 — Multi-Agent Orchestration

> **Cross-refs:** [Tutorial Index](../README.md) | [Tutorial 3 — Governance](../03-governance/01-add-governance-identity-and-tools.md) | [Architecture](../../docs/03-architecture/01-architecture-overview.md) | [Gateway & Protocols](../../docs/06-gateway-and-protocols/01-gateway-and-protocols.md) | [Agent Catalog](../../docs/13-agent-catalog/01-agent-catalog.md) | [Delegated Auth](../../docs/14-delegated-auth/01-delegated-auth.md)

---

## 1. WHY: One Agent Is Never Enough

A single agent can answer a question. A system of agents can run a business process.

The difference matters because:

- **Cognitive specialization**: A research agent that reads papers is not the same thing as a coding agent that writes tests. Keeping them separate lets you tune, upgrade, and evaluate each independently.
- **Concurrency**: Three specialized agents running in parallel finish in one-third the wall-clock time of a single generalist agent doing the same work sequentially.
- **Fault isolation**: A failing summarizer does not take down the orchestrator. Blast radius stays bounded.
- **Reuse**: Once a web-search agent is deployed and catalogued, any orchestrator can invoke it via A2A without rebuilding the capability.

The risk is **coordination complexity** — if agents call each other without a governance model, you get credential chaos, audit blindness, and the confused deputy problem. EdgeCore solves this with:
- `AgentBinding` CRD: explicit, auditable dependency declarations
- RFC 8693 Token Exchange: scope-constrained identity at every hop
- `AgentCatalogEntry`: semantic discovery so orchestrators find agents by capability, not by name

```
Multi-Agent Topology

User Request
      |
      v
+--------------------+
| orchestrator-agent |  <-- knows WHAT needs doing
+--------------------+
   |           |
   | A2A       | A2A
   v           v
+----------+  +-------------+
| research |  | coder-agent |  <-- know HOW
| -agent   |  +-------------+
+----------+       |
      |            | A2A
      | Tool MCP   v
      v       +----------+
  web-search  | test-    |
  (MCP)       | runner   |
              +----------+

Each hop: scoped token from Token Exchange Service
Each edge: declared in AgentBinding CRD
Each agent: discoverable via AgentCatalogEntry
```

---

## 2. Key Concepts (Plain English)

### A2A (Agent-to-Agent Protocol)

When one agent needs work done by another agent, it uses the **A2A protocol** — a standard HTTP-based format for delegating tasks. Think of it as the "API call standard for agents". The caller sends a structured task request; the callee responds with progress updates and a final result.

### AgentBinding

An `AgentBinding` is a declaration: "agent A is allowed to call agent B". Without this object, A2A calls are rejected by the platform's default-deny policy. The binding makes the dependency explicit and auditable — you can query the catalog to see the complete dependency graph.

### Token Exchange (scope narrowing)

When agent A delegates to agent B, it doesn't pass its own token. Instead it exchanges its token for a **narrower, shorter-lived** token that only has the permissions needed for this sub-task. This prevents B from doing anything A didn't explicitly authorize. The exchange is recorded as a `DelegatedCredential` object — a permanent audit log entry.

### AgentCatalogEntry (capability discovery)

Orchestrators do not hard-code the URL of sub-agents. They query the **catalog** by capability (e.g., "find an agent that can do `web-search`"). The catalog returns matching agents, their health scores, and their endpoints. This means you can upgrade a sub-agent without changing the orchestrator's code.

---

## 3. Prerequisites

You must have completed:
- [Tutorial 1 — Bootstrap](../01-bootstrap/01-bootstrap-local-edgecore.md)
- [Tutorial 2 — Deploy Your First Agent](../02-first-agent/01-deploy-your-first-agent.md)
- [Add Governance, Identity, and Tools](../03-governance/01-add-governance-identity-and-tools.md)

Verify the base stack is ready:

```bash
kubectl get pods -n edgecore-system
kubectl get agentdeployment hello-agent -n dev
kubectl get clitoolregistry -n edgecore-system
```

---

## 4. Deploy Two Agents

For this tutorial we use `hello-agent` as the sub-agent and a new `orchestrator-agent` sample that delegates work to it.

```
Roles in this tutorial

orchestrator-agent         hello-agent
+--------------------+     +--------------------+
| - receives user    |     | - performs web     |
|   tasks            |     |   search (simulated|
| - decomposes them  |     | - returns results  |
| - delegates to     |     |   to orchestrator  |
|   hello-agent      |     |                    |
+--------------------+     +--------------------+
```

Apply both deployments:

```bash
# hello-agent should already be running from tutorial 2
kubectl get agentdeployment hello-agent -n dev

# Apply the orchestrator variant
kubectl apply -f operator/config/samples/agentdeployment_hello_dev.yaml
kubectl patch agentdeployment hello-agent -n dev --type merge -p '{
  "metadata": {"labels": {"edgecore.io/role": "sub-agent"}},
  "spec": {"replicas": 1}
}'
```

Verify both pods are ready:

```bash
kubectl get pods -n dev
```

Expected output:
```
NAME                                READY   STATUS    RESTARTS   AGE
hello-agent-6d4b9c8f5-xkv2p         1/1     Running   0          3m
```

---

## 5. Declare the Dependency Graph

`AgentBinding` is the CRD that says "orchestrator-agent is allowed to call hello-agent". Without it, the catalog is incomplete and the token exchange service will refuse cross-agent delegation.

```bash
kubectl apply -f operator/config/samples/agentbinding_hello.yaml
```

Inspect the binding:

```bash
kubectl get agentbinding -n dev -o yaml
```

What you should see:

```yaml
spec:
  callerAgent: hello-agent          # who calls
  targetAgent: hello-agent-hitl     # who is called
  allowedScopes:
    - "agent:read"
    - "agent:write"
```

Why `allowedScopes` matters:
- The token exchange service uses this list as the maximum ceiling for the sub-agent token.
- If the orchestrator requests `agent:admin`, the TES rejects it because `agent:admin` is not in `allowedScopes`.
- This is scope non-expansion — the child can never have more permission than the parent allowed.

Verify the catalog entry now reflects the binding:

```bash
kubectl get agentcatalogentry hello-agent-hitl -n dev -o yaml | grep -A 5 "calledBy"
```

You should see `hello-agent` listed under `calledBy`. That is the platform's dependency graph entry.

---

## 6. Understand the A2A Protocol Flow

Before testing end-to-end, understand what the A2A protocol does:

```
A2A Protocol: Orchestrator -> Sub-agent

Step 1: Orchestrator discovers sub-agent via catalog
  GET /v1/catalog?skill=web-search
  <-- {"agents": [{"name": "hello-agent", "endpoint": "..."}]}

Step 2: Orchestrator requests scoped token from TES
  POST /v1/token-exchange
  {
    "subject_token": "<orchestrator's own JWT>",
    "delegate_agent": "hello-agent",
    "requested_scope": "agent:read"
  }
  <-- {"access_token": "<scoped JWT for hello-agent>"}

Step 3: Orchestrator sends task to sub-agent via A2A
  POST https://hello-agent.dev.svc/a2a/tasks/send
  Authorization: Bearer <scoped JWT>
  {
    "id": "task-001",
    "message": {"role": "user", "content": "Search for quantum computing 2026"}
  }
  <-- {"id": "task-001", "status": {"state": "completed"}, "artifacts": [...]}
```

The A2A protocol ensures:
- Tasks have unique IDs (idempotent retry)
- Long-running tasks support polling (`tasks/get`)
- Results are typed artifacts, not raw text
- The sub-agent always sees a scoped token, never the orchestrator's full identity

---

## 7. Exercise the Token Exchange Path for Multi-Agent

Port-forward the Token Exchange Service:

```bash
kubectl port-forward -n edgecore-system svc/token-exchange-service 18082:80 &
```

Mint a token for the orchestrator and exchange it for a scoped sub-agent token:

```python
# save as exchange_multi_agent.py
import base64, hashlib, hmac, json, time, urllib.request

def b64url(data: bytes) -> str:
    return base64.urlsafe_b64encode(data).rstrip(b'=').decode()

# Orchestrator token
header = b64url(json.dumps({"alg": "HS256", "typ": "JWT"}, separators=(",", ":")).encode())
payload = b64url(json.dumps({
    "sub": "orchestrator-agent",
    "scope": "agent:read agent:write agent:admin",
    "exp": int(time.time()) + 3600,
    "agent_deployment": "hello-agent",
}, separators=(",", ":")).encode())
msg = f"{header}.{payload}".encode()
sig = b64url(hmac.new(b"edgecore-dev-signing-key", msg, hashlib.sha256).digest())
orchestrator_token = f"{header}.{payload}.{sig}"

# Exchange for sub-agent scoped token
exchange_body = json.dumps({
    "namespace": "dev",
    "subject_token": orchestrator_token,
    "requested_scope": "agent:read",          # narrower than orchestrator's scope
    "origin_agent": "hello-agent",
    "delegate_agent": "hello-agent-hitl",
}).encode()

req = urllib.request.Request(
    "http://127.0.0.1:18082/v1/token-exchange",
    data=exchange_body,
    headers={"Content-Type": "application/json"},
)

with urllib.request.urlopen(req) as resp:
    result = json.loads(resp.read())
    print("Sub-agent token:", result.get("access_token", "see full response")[:80], "...")
    print("Full response:", json.dumps(result, indent=2))
```

```bash
python3 exchange_multi_agent.py
```

Verify the audit records:

```bash
kubectl get delegatedcredential -n dev
kubectl get taskscope -n dev
kubectl describe taskscope -n dev -l edgecore.io/origin-agent=hello-agent
```

What good looks like:

```
+---------------------+   +-----------------------+   +------------------+
| DelegatedCredential |   | TaskScope             |   | K8s audit log    |
| origin: hello-agent |   | scope: agent:read     |   | actor: TES       |
| delegate: hitl      |   | ttl: 5m               |   | object: taskscope|
| issued: <now>       |   | task: task-001        |   |                  |
+---------------------+   +-----------------------+   +------------------+
```

---

## 8. Verify the Catalog Shows the Dependency Graph

The catalog is the operator's view of the multi-agent topology:

```bash
kubectl get agentcatalogentry -n dev
kubectl get agentcatalogentry hello-agent-hitl -n dev -o yaml
```

Focus on these fields:
- `spec.calledBy` — which agents can call this one
- `spec.capabilities` — what this agent can do
- `spec.evalScore` — quality signal for orchestrator selection
- `status.health` — current availability

```
Catalog as Dependency Graph

hello-agent              hello-agent-hitl
+------------------+     +------------------+
| calledBy: []     |     | calledBy:        |
| capabilities:    |     |   - hello-agent  |
|   - greet        |     | capabilities:    |
| evalScore: 0.85  |     |   - greet        |
| health: healthy  |     |   - hitl-approve |
+------------------+     | evalScore: 0.80  |
                         | health: healthy  |
                         +------------------+
```

An orchestrator can query this graph to:
1. Find agents with a specific capability
2. Check their health before delegation
3. Understand blast radius if a target agent goes down

---

## 9. Scale Test: Watch KEDA React to Load

Apply the scale-to-zero variant to see autoscaling in action:

```bash
kubectl apply -f operator/config/samples/agentdeployment_hello_scale_zero.yaml
```

Watch the ScaledObject and deployment:

```bash
kubectl get scaledobject -n dev -w &
kubectl get deployment -n dev -w &
```

In another terminal, port-forward and send a request:

```bash
kubectl port-forward -n dev svc/hello-agent-scale-zero 18083:8080
curl -s http://127.0.0.1:18083/health | jq
```

You should see the deployment scale from 0 → 1 within a few seconds of the first request, then back to 0 after the idle timeout.

```
KEDA Scale-to-Zero Timeline

t=0s   No traffic → replicas=0 (cold)
t=1s   Request arrives → KEDA detects → scale trigger fires
t=5s   Pod scheduled → MicroVM boots
t=8s   Agent ready → request served
t=5m   No traffic → KEDA scales back to 0
```

Why this matters for multi-agent systems:
- Sub-agents that are rarely called stay at zero replicas — no idle cost.
- Orchestrators must tolerate cold starts in sub-agents (or pre-warm them via a warm pool).
- The catalog shows `status.health` which reflects readiness including scale state.

---

## 10. Ambient Mode: Event-Driven Agent Activation

An agent does not have to wait for HTTP traffic. It can react to events.

Apply the cron-triggered ambient agent:

```bash
kubectl apply -f operator/config/samples/ambientagenttrigger_hello_cron.yaml
```

Inspect the trigger:

```bash
kubectl get ambientagenttrigger -n dev -o yaml
```

What this demonstrates:
- The agent wakes up on a schedule (or on a Dapr message, Kafka topic, or webhook)
- No HTTP listener required — the operator activates the agent container
- The same identity, isolation, and observability apply as for HTTP-triggered agents

```
Ambient Agent Flow

Cron / Kafka / Webhook
        |
        v
+------------------+
| AmbientAgent     |
| Trigger CRD      |
+------------------+
        |
        | operator reconcile
        v
+------------------+
| Agent Pod starts |
| runs task        |
| exits cleanly    |
+------------------+
        |
        v
+------------------+
| Results stored   |
| in Dapr state    |
| OTel trace emitted|
+------------------+
```

---

## 11. What You Have Built

```
+------------------------+    +---------------------------+
| AgentBinding           |    | Token Exchange            |
| orchestrator -> sub    |    | scoped delegated creds    |
| in catalog graph       |    | DelegatedCredential CRD   |
+------------------------+    +---------------------------+
             |                              |
             +--------------+--------------+
                            |
                            v
              +---------------------------+
              | Multi-agent topology      |
              | discoverable via catalog  |
              | governed via policy       |
              | observable via OTel       |
              +---------------------------+
```

---

## FAQ

**Q: Do agents call each other directly or through the gateway?**  
Sub-agents are called via the A2A protocol through the Kagent gateway. Agents should not hard-code each other's internal service URLs. The gateway handles routing, auth validation, and policy enforcement.

**Q: What happens if the sub-agent is at zero replicas when called?**  
KEDA wakes it up. The orchestrator's A2A call will block until the pod is ready, then be served. For latency-sensitive orchestrators, pre-warm critical sub-agents or use the KEDA HTTP Add-on which handles pre-warmup automatically.

**Q: Why do I need AgentBinding if I already have AgentAccessPolicy?**  
`AgentAccessPolicy` governs which *users* can call an agent. `AgentBinding` governs which *agents* can call another agent. They model different principals: humans vs. services.

**Q: Can I have circular dependencies — A calls B and B calls A?**  
Technically possible, but the token exchange will refuse any scope that is broader than the chain allows. Circular orchestration is an anti-pattern; avoid it by factoring shared logic into a third dedicated agent.

**Q: What should I do next?**  
Continue with [Bring Your Own Agent](../06-byoa/01-byoa-tutorial.md) or [Evaluation and Quality Gates](../07-evaluation/01-evaluation-tutorial.md).

---

## 12. Real Multi-Agent: Google ADK Order Router (gemma4 via Ollama)

The previous sections showed EdgeCore's governance model. Now let's build a **real multi-agent system** using [Google ADK](https://adk.dev/) (Agent Development Kit) backed by `gemma4:latest` locally — an order routing system that coordinates three specialized agents.

**Business value:** Routes customer orders to the optimal fulfillment warehouse by checking inventory availability (inventory_agent) and comparing shipping costs (shipping_agent), coordinated by an orchestrator. Replaces a 15-minute manual dispatch decision with a sub-second recommendation.

```
Google ADK Order Router — Multi-Agent Architecture

Customer Order
     |
     v
+----------------------+
| orchestrator_agent   |  "Where should this order ship from?"
| (Google ADK)         |
+----------------------+
     |              |
     | delegate      | delegate
     v              v
+----------+   +----------------+
| inventory|   | shipping_agent |
| _agent   |   | (ADK)          |
| (ADK)    |   +----------------+
+----------+        |
     |              | calculate_shipping_cost()
     | check_inventory()
     |              |
     v              v
+-------------------------------------------+
|  Simulated warehouse DB (SKU stock levels) |
|  WH-WEST (LA): SKU-001=150, SKU-002=0     |
|  WH-EAST (NY): SKU-001=80,  SKU-002=200   |
|  WH-CENTRAL (CHI): SKU-001=200, SKU-002=50|
+-------------------------------------------+
     |              |
     +--------------+
            |
            v
   Final routing decision:
   "Ship from WH-EAST — only warehouse
    with SKU-002 in stock. Cost: $42.00.
    Delivery: 4 days standard."
```

**Why Google ADK?**  
ADK is Google's open-source agent framework, designed for production multi-agent systems. Key features:
- **Sub-agents**: declare specialist agents and let the orchestrator coordinate them
- **Tool calling**: each sub-agent has Python functions it can call (no manual JSON parsing)
- **Any model**: works with Gemini, Ollama, vLLM, or any OpenAI-compatible endpoint via LiteLLM
- **Sessions**: built-in session management — conversation history, state, and resumption

### Step 1 — Understand the Agent Structure

The full code is in `examples/order-router/agent.py`. Here is the key pattern:

```python
from google.adk.agents import Agent
from google.adk.models.lite_llm import LiteLlm

# LiteLLM bridges Google ADK to Ollama's OpenAI-compatible endpoint
model = LiteLlm(model="openai/gemma4:latest")
# Set these environment variables:
# OPENAI_API_BASE=http://localhost:11434/v1
# OPENAI_API_KEY=ollama

# Specialist agent 1: checks warehouse stock
inventory_agent = Agent(
    name="inventory_agent",
    model=model,
    description="Checks warehouse stock levels and reports SKU availability.",
    instruction="Use check_inventory() to verify stock at each warehouse.",
    tools=[check_inventory, list_warehouses],
)

# Specialist agent 2: calculates shipping costs
shipping_agent = Agent(
    name="shipping_agent",
    model=model,
    description="Calculates shipping costs and delivery ETAs.",
    instruction="Use calculate_shipping_cost() for each warehouse.",
    tools=[calculate_shipping_cost],
)

# Orchestrator: coordinates the two specialists
orchestrator_agent = Agent(
    name="orchestrator_agent",
    model=model,
    description="Routes orders to the optimal warehouse.",
    instruction="""
    Step 1: Ask inventory_agent which warehouses have the SKU.
    Step 2: For each warehouse with stock, ask shipping_agent for cost.
    Step 3: Return the warehouse with lowest cost that meets SLA.
    """,
    sub_agents=[inventory_agent, shipping_agent],  # <-- multi-agent
)
```

**How does ADK coordinate the agents?**  
The orchestrator uses an **agent transfer mechanism** — it decides which sub-agent to hand off to and collects results. This is different from tool calls: sub-agents can have their own tools, context, and conversation history. ADK tracks all state in a session.

### Step 2 — Run the Unit Tests (No Ollama Required)

The tool functions (inventory checks, shipping cost calculations) are pure Python — test them directly:

```bash
cd examples/order-router
export OLLAMA_API_BASE=http://localhost:11434
python3 -m pytest test_agent.py -v -m "not integration"
```

Expected:
```
test_agent.py::test_list_warehouses_returns_all PASSED
test_agent.py::test_check_inventory_in_stock PASSED
test_agent.py::test_check_inventory_out_of_stock PASSED
test_agent.py::test_check_inventory_partial PASSED
test_agent.py::test_calculate_shipping_standard PASSED
test_agent.py::test_calculate_shipping_express_costs_more PASSED
test_agent.py::test_calculate_shipping_unknown_warehouse PASSED
test_agent.py::test_order_request_schema PASSED
test_agent.py::test_order_request_express PASSED
test_agent.py::test_health_endpoint PASSED
====== 10 passed ======
```

### Step 3 — Run the Integration Test

This test routes a real order through the multi-agent system (takes ~3–5 minutes with gemma4):

```bash
export OLLAMA_API_BASE=http://localhost:11434
python3 -m pytest test_agent.py -v -m integration
```

Or run it directly to see the full agent conversation:

```bash
export OPENAI_API_BASE=http://localhost:11434/v1
export OPENAI_API_KEY=ollama
python3 - <<'EOF'
import asyncio
from agent import OrderRequest, route_order

async def main():
    # SKU-002: only WH-EAST has stock — the agent must figure this out
    order = OrderRequest(
        sku="SKU-002",
        quantity=100,
        destination_zip="90210",   # Beverly Hills — far from WH-EAST
        weight_kg=15.0,
        service_level="standard",
    )
    result = await route_order(order)
    print("=== ROUTING DECISION ===")
    print(result)

asyncio.run(main())
EOF
```

The orchestrator will:
1. Call `inventory_agent` → "Which warehouses have 100 units of SKU-002?"
2. `inventory_agent` calls `check_inventory("WH-WEST", "SKU-002", 100)` → 0 (out of stock)
3. `inventory_agent` calls `check_inventory("WH-EAST", "SKU-002", 100)` → 200 (in stock ✓)
4. `inventory_agent` calls `check_inventory("WH-CENTRAL", "SKU-002", 100)` → 50 (insufficient)
5. Hands back to orchestrator: "Only WH-EAST has sufficient stock"
6. Orchestrator calls `shipping_agent` → "Calculate cost from WH-EAST to ZIP 90210"
7. `shipping_agent` returns: "$44.52, 4 days standard"
8. Orchestrator returns the final routing decision

### Step 4 — Deploy on EdgeCore

```bash
# Build the image
cd examples/order-router
docker build -t edgecore/order-router:dev .

# Deploy
kubectl apply -f deploy.yaml

# Watch the operator create the pod
kubectl get pod -n default -l app=order-router -w

# Port-forward and call it
kubectl port-forward svc/order-router 18083:8080 &
curl -s http://127.0.0.1:18083/route \
  -H 'Content-Type: application/json' \
  -d '{
    "sku": "SKU-002",
    "quantity": 50,
    "destination_zip": "10001",
    "weight_kg": 10.0,
    "service_level": "standard"
  }' | jq '.routing_decision'
```

### EdgeCore + ADK: What Each Layer Does

| Layer | Responsibility |
|-------|---------------|
| Google ADK | Agent coordination, tool calling, session management, sub-agent transfer |
| PydanticAI (invoice-classifier) | Type-safe structured output, dependency injection, Ollama routing |
| LiteLLM | Model gateway — same API for gemma4/Ollama, GPT-4o, Claude, etc. |
| EdgeCore Operator | Kubernetes lifecycle, health checks, catalog, eval on deploy |
| EdgeCore LiteLLM Proxy | Centralized model routing, cost tracking, rate limiting |
| Kubernetes | Pod scheduling, scaling, network, storage |

> **The key insight:** The agent framework (ADK, PydanticAI) handles the *intelligence* of coordination. EdgeCore handles the *operations* of running it reliably at scale — health, scale, governance, audit. You write agents; the platform runs them.
