# Tutorial 2 — Deploy Your First Agent

> **Cross-refs:** [Tutorial Index](../README.md) | [Tutorial 1 — Bootstrap](../01-bootstrap/01-bootstrap-local-edgecore.md) | [Architecture](../../docs/03-architecture/01-architecture-overview.md) | [Compute Plane](../../docs/05-compute-plane/01-compute-plane.md) | [Evaluation Framework](../../docs/16-evaluation/01-evaluation.md)

---

## 1. WHY: What Does "Deploying an Agent" Actually Mean?

In traditional software, deploying means "start this program on this server". For an AI agent on EdgeCore, deploying means something richer:

1. **You describe what you want** — a YAML file says "run `hello-agent`, give it 512 MB of RAM, expose it on port 8080"
2. **The operator acts** — it reads your description and creates a running container, a network endpoint, and a storage volume
3. **The platform verifies** — it checks the agent's health endpoint, runs an evaluation job against it, and publishes a catalog entry so other agents can discover it
4. **You have a governed agent** — it's running, it's verified, it's findable, and you can build on it

The sample agent in this tutorial (`hello-agent`) is tiny on purpose. It does almost nothing. That's the point: once you can deploy *this* one correctly, you can deploy any agent by changing the image and configuration.

```
What Happens When You Apply an AgentDeployment

You write a YAML file:              The operator creates:
+------------------------+          +------------------------+
| kind: AgentDeployment  |          | Pod (running container)|
| name: hello-agent      |  ------> | Service (network URL)  |
| image: hello-agent:dev |          | AgentCatalogEntry      |
| replicas: 1            |          | (discovery record)     |
+------------------------+          +------------------------+
                                              |
                                    After eval job runs:
                                    +------------------------+
                                    | Health score           |
                                    | Eval score             |
                                    | Status: healthy        |
                                    +------------------------+
```

---

## 2. Before You Start

This tutorial assumes you completed [Tutorial 1](../01-bootstrap/01-bootstrap-local-edgecore.md) and the platform is running.

Quick check:

```bash
# Operator is running (should print "Operator is healthy")
curl -sf http://127.0.0.1:18081/readyz && echo "Operator is healthy"

# Platform services are up (all should show Running)
kubectl get pods -n edgecore-system
```

If either check fails, go back to Tutorial 1.

---

## 3. What Is `hello-agent`?

`hello-agent` is a tiny Go program in `examples/hello-agent/`. It does three things:
- Responds to `GET /health` with `{"status": "ok"}`
- Responds to `GET /health/ready` to signal it is ready for traffic
- Reads the environment variables that EdgeCore injects (session ID, OTel endpoint, etc.) and reports them

That's all. It is the minimal possible agent — no LLM calls, no tool use, no state. It exists purely to prove the platform plumbing works before you write your real agent.

Rebuild the image if you haven't already (or if you changed the source):

```bash
docker build -t edgecore/hello-agent:dev \
  -f examples/hello-agent/Dockerfile examples/hello-agent
```

Run its tests to confirm it's intact:

```bash
cd examples/hello-agent && go test ./... && cd ../..
```

---

## 4. What Is a "Dev" AgentDeployment?

Look at the sample file before applying it:

```bash
cat operator/config/samples/agentdeployment_hello_dev.yaml
```

You will see something like:

```yaml
apiVersion: edgecore.io/v1
kind: AgentDeployment
metadata:
  name: hello-agent
  namespace: dev
spec:
  replicas: 1
  runtime: runc              # <-- container isolation mode
  image: edgecore/hello-agent:dev
  resources:
    requests:
      cpu: "100m"            # 0.1 CPU cores
      memory: "128Mi"        # 128 megabytes RAM
  port: 8080
```

Key points:
- `kind: AgentDeployment` — this is EdgeCore's custom object type (installed in Tutorial 1)
- `namespace: dev` — it goes in the `dev` folder (namespace)
- `runtime: runc` — uses standard Docker containers (not full MicroVM isolation, which is for production)
- The `resources` section prevents the agent from taking over your laptop

> **What does `runtime: runc` mean?**  
> EdgeCore supports multiple container isolation levels. `runc` is standard Docker — fine for development. `kata-fc` is a MicroVM (its own kernel, hardware isolation) — required for production security. The `dev` sample uses `runc` so it works on any laptop.

---

## 5. Step 1 — Deploy the Agent

Apply the YAML file:

```bash
kubectl apply -f operator/config/samples/agentdeployment_hello_dev.yaml
```

You should see: `agentdeployment.edgecore.io/hello-agent created`

Now watch the operator do its work. In the terminal where the operator is running, you should see log lines like:

```
INFO  Reconciling AgentDeployment  {"name": "hello-agent", "namespace": "dev"}
INFO  Created Deployment           {"name": "hello-agent", "namespace": "dev"}
INFO  Created Service              {"name": "hello-agent", "namespace": "dev"}
INFO  Created AgentCatalogEntry    {"name": "hello-agent", "namespace": "dev"}
```

Check what was created:

```bash
# The AgentDeployment object you created
kubectl get agentdeployment hello-agent -n dev

# The Pod (running container) the operator created
kubectl get pod -n dev -l app.kubernetes.io/name=hello-agent

# The Service (network endpoint) the operator created
kubectl get service hello-agent -n dev
```

The pod should show `1/1 Running` within about 30 seconds.

---

## 6. Step 2 — Talk to the Agent Directly

A Kubernetes `Service` is a stable network address inside the cluster. To reach it from your laptop, you use **port-forwarding** — a tunnel from your local port to the service inside the cluster.

Open a new terminal:

```bash
kubectl port-forward -n dev svc/hello-agent 18080:8080
```

This means: "forward my local port 18080 to port 8080 on the hello-agent service".

Leave that terminal open. Now in your original terminal:

```bash
# Check the agent is alive
curl -s http://127.0.0.1:18080/health | jq

# Check it's ready for traffic
curl -s http://127.0.0.1:18080/health/ready | jq
```

Expected response:

```json
{
  "status": "ok",
  "agent": "hello-agent",
  "otelEnabled": true
}
```

> **Why does `otelEnabled: true` appear?**  
> EdgeCore automatically injects an OpenTelemetry (OTel) endpoint into every agent's environment. OTel is the industry standard for distributed tracing — it lets you see exactly what your agent did, how long each step took, and how many tokens it used. The agent reports that it found this endpoint.

---

## 7. Step 3 — Run a Smoke Evaluation

The agent is running. But "running" is not the same as "working correctly". The smoke evaluation is a quick automated test that proves the agent's exposed contract is still valid.

Apply the evaluation job:

```bash
kubectl apply -f operator/config/samples/agentevaljob_hello_smoke.yaml
```

> **What is an AgentEvalJob?**  
> It is a EdgeCore object that describes a test to run against an agent. It sends test inputs to the agent, compares the responses to expected outputs, and stores a pass/fail score. Think of it as a CI test suite, but for agent behavior rather than code.

Watch it run:

```bash
kubectl get agentevaljob hello-agent-smoke -n dev -w
```

The `STATUS` column will change from `Running` to `Passed` (or `Failed`). Press Ctrl-C when it finishes.

Inspect the result:

```bash
kubectl get agentevaljob hello-agent-smoke -n dev -o yaml
```

In the `status` section you will see:

```yaml
status:
  phase: Passed
  score: 1.0          # 1.0 = all test cases passed
  passedCases: 3
  failedCases: 0
```

---

## 8. Step 4 — Check the Catalog Entry

The operator automatically published a **catalog entry** for your agent. The catalog is EdgeCore's discovery system: it's how other agents (and the admin UI) can find this agent and understand what it can do.

```bash
kubectl get agentcatalogentry hello-agent -n dev -o yaml
```

Look at the key fields:

```yaml
spec:
  capabilities:
    - health-check         # what this agent can do
  evalScore: 1.0           # score from the eval job above
status:
  health: healthy
  phase: Running
```

> **Why does this exist automatically?**  
> Because EdgeCore's principle is "if it's not in the catalog, it doesn't exist". The operator creates the catalog entry immediately and updates it as the agent's state changes. You never manage catalog entries manually.

---

## 9. Step 5 — Optional: Try the LLM Gateway Path

If you want to exercise the full path — agent → LLM gateway → AI model — register a local model and call the sample LLM endpoint:

```bash
kubectl apply -f operator/config/samples/modelcatalogentry_local.yaml
```

Then call the sample endpoint:

```bash
curl -s http://127.0.0.1:18080/llm \
  -H 'Content-Type: application/json' \
  -d '{"prompt":"Explain what EdgeCore is in one sentence.","model":"local-llama"}'
```

> **Why is this optional?**  
> This path needs a local LLM (like Ollama with Llama running) to actually respond. The previous steps — health, eval, catalog — are the critical proof and work without any AI model.

---

## 10. Step 6 — Enable a Workspace

By default, `hello-agent` has no persistent storage. When the pod restarts, anything it wrote to disk is gone. For a real agent that needs to accumulate files, memories, or work-in-progress, you enable a **workspace**.

```bash
kubectl patch agentdeployment hello-agent -n dev --type merge -p '{
  "spec": {
    "workspace": {
      "enabled": true,
      "storageSize": "2Gi",
      "retentionPolicy": "retain"
    }
  }
}'
```

> **What did `kubectl patch` just do?**  
> It merged a change into the existing `AgentDeployment` object. You didn't replace the whole file — you changed only the `spec.workspace` fields. The operator noticed the change within seconds and created a PVC (Persistent Volume Claim — essentially a disk reservation) and mounted it at `/workspace` inside the agent container.

Verify:

```bash
# The AgentWorkspace object the operator created
kubectl get agentworkspace hello-agent -n dev

# The actual disk reservation
kubectl get pvc hello-agent-workspace -n dev
```

---

## 11. The Full Picture So Far

```
What you built in this tutorial:

+----------------------------------+
| AgentDeployment (your intent)    |
| "run hello-agent, 1 replica"     |
+----------------------------------+
              |
              | operator reconciles (happens automatically)
              v
+----------------------------------+    +----------------------------------+
| Pod: hello-agent running         |    | Service: hello-agent             |
| GET /health -> {"status":"ok"}   |    | network address inside cluster   |
+----------------------------------+    +----------------------------------+
              |
              | platform verifies (eval job)
              v
+----------------------------------+    +----------------------------------+
| AgentEvalJob: Passed             |    | AgentCatalogEntry: healthy       |
| score: 1.0                       |    | evalScore: 1.0                   |
| all smoke tests pass             |    | discoverable by other agents     |
+----------------------------------+    +----------------------------------+
```

---

## FAQ

**Q: What is `kubectl apply` doing?**  
It sends your YAML file to the Kubernetes API server. If the object doesn't exist, it creates it. If it does exist, it updates it to match the file. It's the primary way to create and update objects in Kubernetes.

**Q: What is a Pod?**  
A pod is the smallest deployable unit in Kubernetes. It contains one or more containers (Docker containers) that share network and storage. When the operator creates an `AgentDeployment`, it creates a `Deployment` which manages one or more pods.

**Q: I saw `AgentCatalogEntry` was created — what created it?**  
The EdgeCore operator did, automatically. When it reconciles an `AgentDeployment`, it always creates a corresponding `AgentCatalogEntry`. You never create catalog entries manually — the platform derives them from the deployment state.

**Q: The eval job shows `Failed`. What do I do?**  
Usually this means the agent wasn't fully ready when the eval ran. Delete the eval job and re-apply:
```bash
kubectl delete agentevaljob hello-agent-smoke -n dev
kubectl apply -f operator/config/samples/agentevaljob_hello_smoke.yaml
```

**Q: What should I do next?**  
Continue with [Tutorial 3 — Add Governance, Identity, and Tools](../03-governance/01-add-governance-identity-and-tools.md).

---

## 12. Real Agent: PydanticAI Invoice Classifier (gemma4 via Ollama)

`hello-agent` proves the platform plumbing. Now let's deploy a **real AI agent** that has genuine business value: an invoice classifier built with [PydanticAI](https://ai.pydantic.dev/) and backed by `gemma4:latest` running locally in Ollama.

**Business value:** Automatically classifies vendor invoices, extracts line items, and flags anomalies (unknown vendors, round-number amounts) — replacing 10 minutes of manual AP review per invoice with a sub-second structured result.

**Why PydanticAI?**  
PydanticAI is a Python-native agent framework from the Pydantic team (the same team behind FastAPI's validation layer). It gives you:
- **Type-safe structured outputs** — the agent always returns a validated Pydantic model, never unstructured text
- **Dependency injection** — pass context (known vendors list, budget cap) into every agent call
- **Built-in Ollama support** — `Agent('ollama:gemma4')` connects directly to your local model

```
Invoice Classifier Architecture

+-------------------+      POST /classify        +-------------------+
| External System   |  ─────────────────────>   | FastAPI server     |
| (ERP, email, AP)  |                            | (EdgeCore agent)   |
+-------------------+                            +-------------------+
                                                          |
                                                 classify_invoice()
                                                          |
                                                 +-------------------+
                                                 | PydanticAI Agent  |
                                                 | output_type=      |
                                                 | InvoiceResult     |
                                                 +-------------------+
                                                          |
                                                 ollama:gemma4:latest
                                                 (runs locally)
                                                          |
                                                 +-------------------+
                                                 | Structured output:|
                                                 | vendor_name       |
                                                 | category          |
                                                 | total_amount      |
                                                 | line_items []     |
                                                 | anomalies []      |
                                                 | confidence        |
                                                 +-------------------+
```

### Step 1 — Look at the Agent Code

The agent is in `examples/invoice-classifier/agent.py`. The core is just a few lines:

```python
from pydantic_ai import Agent
from pydantic_ai.models.ollama import OllamaModel
from pydantic_ai.providers.ollama import OllamaProvider

# Connect to local Ollama
model = OllamaModel(
    "gemma4:latest",
    provider=OllamaProvider(base_url="http://localhost:11434/v1")
)

# Define what the agent should return (type-safe structured output)
class InvoiceResult(BaseModel):
    vendor_name: str
    category: InvoiceCategory      # enum: utilities, software, hardware, ...
    total_amount: float
    line_items: list[LineItem]
    anomalies: list[str]           # "Unknown vendor: XYZ", "Round-number total"
    confidence: float              # 0.0–1.0

# Create the agent — one line
invoice_agent = Agent(
    model,
    output_type=InvoiceResult,     # always returns a validated InvoiceResult
    instructions="You are a professional AP auditor. Extract and classify."
)

# Call it
result = await invoice_agent.run(invoice_text, deps=ctx)
# result.output is a validated InvoiceResult — never raw JSON, never hallucinated fields
```

**Why is this better than raw LLM calls?**  
Without PydanticAI, you'd call the LLM, get a string back, try to parse it as JSON, and handle validation errors. PydanticAI handles all of that automatically — the model is forced to produce schema-valid output, and you always get a typed Python object back.

### Step 2 — Run the Unit Tests (No Ollama Required)

The agent has unit tests that use PydanticAI's `TestModel` — a fake model that returns pre-defined outputs. These tests run instantly, with no network calls:

```bash
cd examples/invoice-classifier
export OLLAMA_BASE_URL=http://localhost:11434/v1
python3 -m pytest test_agent.py -v -m "not integration"
```

Expected output:
```
test_agent.py::test_invoice_result_schema PASSED
test_agent.py::test_invoice_category_enum PASSED
test_agent.py::test_line_item_schema PASSED
test_agent.py::test_agent_with_test_model PASSED
test_agent.py::test_context_known_vendors PASSED
test_agent.py::test_health_endpoint_sync PASSED
====== 6 passed in 0.65s ======
```

### Step 3 — Run the Integration Test (Requires Ollama + gemma4)

This test sends a real AWS invoice to `gemma4:latest` and validates the structured response:

```bash
export OLLAMA_BASE_URL=http://localhost:11434/v1
python3 -m pytest test_agent.py -v -m integration
```

Expected output (takes ~30–60 seconds):
```
test_agent.py::test_classify_aws_invoice_live PASSED
test_agent.py::test_classify_unknown_vendor_flags_anomaly PASSED
====== 2 passed in 54s ======
```

What the agent returns for a real AWS invoice (try it directly):

```bash
python3 - <<'EOF'
import asyncio, os
os.environ["OLLAMA_BASE_URL"] = "http://localhost:11434/v1"
from agent import classify_invoice, InvoiceContext

invoice = """
Invoice #INV-2024-0042 — Amazon Web Services
EC2 Compute (t3.medium x3): $432.00
S3 Storage (500 GB):         $11.50
RDS PostgreSQL:              $186.20
Total: $629.70
"""

async def main():
    ctx = InvoiceContext(known_vendors=["AWS", "GitHub"])
    result = await classify_invoice(invoice, ctx)
    print(f"Vendor:     {result.vendor_name}")
    print(f"Category:   {result.category}")
    print(f"Total:      ${result.total_amount:.2f}")
    print(f"Anomalies:  {result.anomalies}")
    print(f"Confidence: {result.confidence:.0%}")

asyncio.run(main())
EOF
```

### Step 4 — Build and Deploy on EdgeCore

```bash
# 1. Build the container image
cd examples/invoice-classifier
docker build -t edgecore/invoice-classifier:dev .

# 2. Deploy the AgentDeployment
kubectl apply -f deploy.yaml

# 3. Watch the operator create the pod
kubectl get pod -n default -l app=invoice-classifier -w

# 4. Port-forward and call it
kubectl port-forward svc/invoice-classifier 18082:8080 &
curl -s http://127.0.0.1:18082/classify \
  -H 'Content-Type: application/json' \
  -d '{
    "invoice_text": "Invoice #INV-001\nVendor: AWS\nEC2: $432.00\nS3: $11.50\nTotal: $443.50"
  }' | jq '.vendor_name, .category, .total_amount, .anomalies'
```

Expected response:
```json
"Amazon Web Services"
"software"
443.50
[]
```

> **What is EdgeCore doing here?**  
> Same as with `hello-agent`: the operator reads your `AgentDeployment`, creates a pod, creates a service, runs the health check at `/health`, then publishes an `AgentCatalogEntry`. The difference is that this agent actually does something useful — it calls `gemma4:latest` and returns structured invoice data.

### Key Takeaway

The **framework** (PydanticAI) handles:
- Calling the LLM with the right prompt
- Parsing and validating the response into a typed Python object
- Retrying if the model returns invalid JSON
- Dependency injection (known vendors, budget cap)

The **platform** (EdgeCore) handles:
- Routing LLM calls through the LiteLLM proxy
- Health checking, scaling, catalog entry
- Eval jobs, governance, audit logs

You write the business logic. The platform and framework handle everything else.

---

## 13. Expose Your Agent to Open WebUI

[Open WebUI](https://openwebui.com/) is an open-source chat interface (similar to ChatGPT's UI) that can connect to *any* server that speaks the OpenAI Chat Completions protocol. Because your EdgeCore agents expose `POST /v1/chat/completions`, they connect to Open WebUI in under a minute — no plugins, no middleware.

```
+----------------+     GET /v1/models           +--------------------+
| Open WebUI     |  ────────────────────────>   |  Your EdgeCore     |
| (chat browser) |  <────────────────────────   |  Agent             |
|                |     ["ap-assistant"]         |                    |
|                |                             |  POST /v1/chat/    |
|                |  POST /v1/chat/completions  |  completions       |
|                |  (stream: true) ─────────>  |  → SSE chunks      |
|                |  <─── SSE delta chunks ───  |  → PydanticAI      |
+----------------+                             |  → gemma4:latest   |
                                               +--------------------+
```

A fully working example is in `examples/openwebui-agent/`. It exposes:
- `GET /v1/models` — returns `["ap-assistant"]` so Open WebUI's model picker is populated automatically
- `POST /v1/chat/completions` — SSE streaming and batch modes, with optional Bearer token auth

### Try It Now (5 minutes)

**Step 1:** Start the agent:

```bash
cd examples/openwebui-agent
pip install -r requirements.txt
export OLLAMA_BASE_URL=http://localhost:11434/v1
python server.py
# [ap-assistant] started — model=ap-assistant ollama=http://localhost:11434/v1
```

**Step 2:** Start Open WebUI (Docker):

```bash
docker run -d -p 3000:8080 \
  --add-host=host.docker.internal:host-gateway \
  -v open-webui:/app/backend/data \
  --name open-webui \
  ghcr.io/open-webui/open-webui:main
```

**Step 3:** Connect in Open WebUI:
1. Open http://localhost:3000
2. **⚙ Admin Settings** → **Connections** → **OpenAI** → **➕ Add Connection**
3. **URL:** `http://host.docker.internal:8080/v1`
4. **API Key:** leave blank
5. **Save** — Open WebUI fetches `/v1/models` and `ap-assistant` appears in the model picker

**Step 4:** Select `ap-assistant` in the model picker and chat:

```
You: Classify this invoice — Vendor: AWS, EC2: $432, S3: $11.50, Total: $443.50

ap-assistant: **Vendor:** Amazon Web Services (AWS)
              **Category:** Software / Cloud Services
              **Total:** $443.50

              | Line Item | Amount |
              |-----------|--------|
              | EC2       | $432.00|
              | S3        | $11.50 |

              **Anomalies:** None — AWS is a known vendor.
```

### How the Server Works

The key is implementing two endpoints with the OpenAI schema:

```python
# server.py (examples/openwebui-agent/server.py)

# 1. Model discovery — Open WebUI calls this immediately after you add the connection
@app.get("/v1/models")
async def list_models():
    return {"object": "list", "data": [{"id": "ap-assistant", "object": "model"}]}

# 2. Chat — Open WebUI always sends stream=true for the chat interface
@app.post("/v1/chat/completions")
async def chat_completions(req: ChatCompletionRequest):
    if req.stream:
        # SSE: yield OpenAI-format delta chunks from PydanticAI's run_stream()
        return StreamingResponse(_sse_stream(messages), media_type="text/event-stream")
    else:
        # Batch: return a complete chat.completion object
        text = await chat(messages)
        return {"object": "chat.completion", "choices": [{"message": {"content": text}}]}
```

The `_sse_stream()` generator calls `agent.run_stream(prompt)` from PydanticAI and yields each delta in the OpenAI SSE format that Open WebUI expects:

```
data: {"id":"chatcmpl-abc","choices":[{"delta":{"role":"assistant"}}]}

data: {"id":"chatcmpl-abc","choices":[{"delta":{"content":"**Vendor:**"}}]}

data: [DONE]
```

### Run the Tests

```bash
cd examples/openwebui-agent
python3 -m pytest test_server.py -v -m "not integration" -p no:sugar
# 9 passed — covers /v1/models, streaming SSE, non-streaming, auth guard, health
```

> **Why is Open WebUI a good frontend for EdgeCore agents?**  
> It gives every agent a production-quality UI (conversation history, multi-user accounts, file uploads, RAG) for free — without writing any frontend code. Your agent just speaks the OpenAI protocol; Open WebUI handles the rest.
