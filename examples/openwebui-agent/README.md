# Open WebUI Agent — AP Assistant

Connect an EdgeCore AI agent directly to [Open WebUI](https://openwebui.com/) as a chat interface — no plugins, no middleware, no extra configuration beyond a URL.

**Business value:** Finance and operations teams get a familiar chat interface (Open WebUI) for their AP assistant — upload invoice text, ask expense policy questions, and get anomaly alerts — while all calls are governed, audited, and rate-limited by the EdgeCore platform.

**Framework:** PydanticAI 1.89 + Ollama (gemma4:latest, runs locally)  
**Interface:** Standard OpenAI Chat Completions API → Open WebUI connects natively

```
+----------------+    GET /v1/models         +-------------------+
| Open WebUI     |  ─────────────────────>  | AP Assistant      |
| (chat UI)      |  <─────────────────────  | (this agent)      |
|                |    ["ap-assistant"]       |                   |
|                |                          | POST /v1/chat/    |
|                |  POST /v1/chat/          | completions       |
|                |  completions ─────────>  | (SSE streaming)   |
|                |  <── SSE chunks ───────  |        |          |
+----------------+                          |        v          |
                                            | PydanticAI Agent  |
                                            | gemma4:latest     |
                                            | (Ollama local)    |
                                            +-------------------+
```

---

## Prerequisites

- Python 3.11+
- [Ollama](https://ollama.com/) running locally with `gemma4:latest`
- [Open WebUI](https://openwebui.com/) running (Docker or local)

```bash
# Verify Ollama is running and gemma4 is available
curl http://localhost:11434/api/tags | python3 -m json.tool | grep gemma4
# "name": "gemma4:latest"

# If gemma4 is not pulled yet:
ollama pull gemma4:latest
```

---

## Quick Start (Local)

### 1. Install dependencies

```bash
cd examples/openwebui-agent
pip install -r requirements.txt
```

### 2. Start the agent server

```bash
export OLLAMA_BASE_URL=http://localhost:11434/v1
python server.py
# [ap-assistant] started — model=ap-assistant ollama=http://localhost:11434/v1 ...
```

The server listens on **http://localhost:8080**.

Verify it's working:
```bash
# Model discovery endpoint (Open WebUI calls this)
curl -s http://localhost:8080/v1/models | python3 -m json.tool
# {
#   "object": "list",
#   "data": [{"id": "ap-assistant", "object": "model", "owned_by": "edgecore", ...}]
# }

# Non-streaming chat test
curl -s http://localhost:8080/v1/chat/completions \
  -H 'Content-Type: application/json' \
  -d '{
    "model": "ap-assistant",
    "messages": [{"role": "user", "content": "What expense category is an AWS invoice?"}],
    "stream": false
  }' | python3 -m json.tool
```

### 3. Connect Open WebUI

Start Open WebUI (if not already running):
```bash
docker run -d -p 3000:8080 \
  --add-host=host.docker.internal:host-gateway \
  -v open-webui:/app/backend/data \
  --name open-webui \
  ghcr.io/open-webui/open-webui:main
```

Open http://localhost:3000 in your browser and:

1. Go to **⚙ Admin Settings** → **Connections** → **OpenAI** tab
2. Click **➕ Add Connection**
3. Set **URL** to `http://host.docker.internal:8080/v1`  
   _(Use `host.docker.internal` because Open WebUI runs in Docker — this resolves to your laptop)_
4. Leave **API Key** blank (or set `OPENWEBUI_API_KEY` if you want auth)
5. Click **Save**

Open WebUI calls `GET /v1/models` and discovers the `ap-assistant` model automatically.

6. In the chat interface, select **ap-assistant** from the model picker
7. Start chatting!

> **If Open WebUI and the agent both run outside Docker:**  
> Use `http://localhost:8080/v1` as the URL instead of `host.docker.internal`.

---

## Example Conversations

Once connected, you can ask:

**Invoice classification:**
```
Classify this invoice:

Invoice #INV-2024-042
Vendor: Amazon Web Services
EC2 Compute (t3.medium × 3): $432.00
S3 Storage (500 GB):         $11.50
RDS PostgreSQL:              $186.20
Total: $629.70
```

Expected response:
```
**Vendor:** Amazon Web Services (AWS)
**Category:** Software / Cloud Services

| Line Item      | Amount  |
|----------------|---------|
| EC2 Compute    | $432.00 |
| S3 Storage     | $11.50  |
| RDS PostgreSQL | $186.20 |
| **Total**      | **$629.70** |

**Anomalies:** None detected. AWS is a known vendor; amounts appear consistent with standard cloud usage.
```

**Expense policy question:**
```
Our policy caps monthly software spend at $50,000. We've had $42,000 in AWS invoices this month plus this $629 invoice. Is this OK?
```

**Anomaly detection:**
```
Flag anything unusual: Vendor: SuppliesNow LLC, Total: $10,000.00, Description: "Consulting services"
```

---

## Running Tests

### Unit tests (no Ollama required — instant)

```bash
python3 -m pytest test_server.py -v -m "not integration" -p no:sugar
```

Expected output:
```
test_server.py::test_list_models PASSED
test_server.py::test_health_live PASSED
test_server.py::test_health_live_alias PASSED
test_server.py::test_chat_completions_non_streaming PASSED
test_server.py::test_chat_completions_streaming PASSED
test_server.py::test_chat_completions_empty_messages PASSED
test_server.py::test_api_key_guard_blocks_wrong_key PASSED
test_server.py::test_api_key_guard_allows_correct_key PASSED
test_server.py::test_api_key_guard_allows_no_key_when_unset PASSED
====== 9 passed ======
```

### Integration tests (requires Ollama + gemma4:latest — ~60s)

```bash
export OLLAMA_BASE_URL=http://localhost:11434/v1
python3 -m pytest test_server.py -v -m integration -p no:sugar
```

---

## Optional: API Key Authentication

If you want to require a Bearer token (e.g., shared Open WebUI deployment):

```bash
export OPENWEBUI_API_KEY=my-secret-token
python server.py
```

In Open WebUI:
- **URL:** `http://host.docker.internal:8080/v1`
- **API Key:** `my-secret-token`

---

## Deploy on EdgeCore

```bash
# Build the image
docker build -t edgecore/ap-assistant:dev .

# Deploy
kubectl apply -f deploy.yaml

# Watch the operator create the pod
kubectl get pod -l app.kubernetes.io/name=ap-assistant -w

# Port-forward
kubectl port-forward svc/ap-assistant 8080:8080 &

# Now connect Open WebUI to http://localhost:8080/v1 as above
```

The EdgeCore operator:
- Creates the pod, service, and catalog entry automatically
- Runs the `evalOnDeploy` quality gate before marking the deployment healthy
- Connects LLM calls through the LiteLLM proxy for cost tracking and rate limiting

---

## How It Works: The OpenAI Protocol

Open WebUI connects to agents using the same API it uses for OpenAI, Ollama, or any other provider. Your agent only needs to implement two endpoints:

| Endpoint | Purpose |
|----------|---------|
| `GET /v1/models` | Model discovery — Open WebUI calls this when you save the connection. Returns the list of "models" (your agent shows up here). |
| `POST /v1/chat/completions` | The chat API. Open WebUI sends `{messages: [...], stream: true}`. The agent returns SSE chunks. |

**SSE streaming format** (what `stream: true` expects):
```
data: {"id":"chatcmpl-abc","object":"chat.completion.chunk","choices":[{"delta":{"role":"assistant"}}]}

data: {"id":"chatcmpl-abc","object":"chat.completion.chunk","choices":[{"delta":{"content":"The "}}]}

data: {"id":"chatcmpl-abc","object":"chat.completion.chunk","choices":[{"delta":{"content":"vendor "}}]}

data: [DONE]
```

This server handles all of this in `_sse_stream()` in `server.py`.

---

## File Structure

```
examples/openwebui-agent/
├── agent.py          # PydanticAI AP assistant agent
│                     # chat() and stream_chat() — model-layer
├── server.py         # FastAPI server: /v1/models, /v1/chat/completions, /health*
│                     # SSE streaming, auth guard, EdgeCore health contract
├── test_server.py    # 9 unit tests + 2 integration tests
├── requirements.txt
├── pytest.ini
├── Dockerfile
├── deploy.yaml       # AgentDeployment + evalOnDeploy config
└── README.md         # this file
```
