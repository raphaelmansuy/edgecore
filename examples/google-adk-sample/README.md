# Cosmic Quest — Space Mission Planner

> **A fun, multi-agent Google ADK example powered by Ollama + LiteLLM + EdgeCore**

Plan fictional space missions with real orbital mechanics, the Tsiolkovsky rocket equation, and a curated science knowledge-base — all orchestrated by a multi-agent AI system running entirely on your laptop.

```
🚀 MISSION OVERVIEW — Project Ares
   Destination : Mars
   Crew size   : 4 astronauts
   
📡 NAVIGATION DATA
   Travel time : 210 days (typical Hohmann transfer)
   Fuel mass   : 147,282 kg — like 0.98 blue whales!

🔬 SCIENCE PROGRAMME
   • Subsurface life detection drill  (HIGH priority)
   • Geological dating of Jezero crater
   • ISRU propellant production demo

📦 SUPPLIES MANIFEST
   Food  : 1,512 kg  |  Water : 840 kg
   O₂    : 706 kg    |  Spares: 458 kg
   Total : 3,516 kg — equivalent to 3,907 pizzas!

✅ GO / NO-GO  →  GO — Godspeed, crew.
```

---

## What You'll Build

A three-agent Google ADK system:

```
mission_control_agent  (orchestrator — "HOUSTON")
  ├── nav_officer_agent    — trajectory & fuel calculations
  └── science_officer_agent — science programme & supplies
```

Each agent has its own **personality**, **tools**, and **instructions**. The orchestrator coordinates the sub-agents across multiple LLM turns to produce a complete mission brief.

| Layer | Technology |
|---|---|
| Agent framework | [Google ADK](https://adk.dev) `>=1.18.0` |
| LLM provider | [Ollama](https://ollama.com) (local, no API key needed) |
| Model | `gemma4:latest` — Google's open-source LLM |
| LLM gateway | [LiteLLM](https://docs.litellm.ai) (translates ADK to Ollama) |
| API server | [FastAPI](https://fastapi.tiangolo.com) + [Uvicorn](https://www.uvicorn.org) |
| Deployment | [EdgeCore](../../docs/README.md) `AgentDeployment` CRD |

---

## Prerequisites

| Requirement | Install |
|---|---|
| Python 3.12+ | `brew install python@3.12` |
| Ollama | [ollama.com/download](https://ollama.com/download) |
| `gemma4:latest` model | `ollama pull gemma4:latest` |
| pip | Ships with Python |

> **Why gemma4?** It's Google's latest open-source model, supports tool/function calling, and runs comfortably on a MacBook Pro M-series or a machine with 16 GB RAM.

---

## Quick Start (5 minutes)

### Step 1 — Clone and install dependencies

```bash
git clone https://github.com/raphaelmansuy/edgecore.git
cd edgecore/examples/google-adk-sample

pip install -r requirements.txt
```

### Step 2 — Pull the model

```bash
ollama pull gemma4:latest
```

Verify the model supports tool calling:

```bash
ollama show gemma4:latest | grep -A5 Capabilities
```

You should see `tools` listed.

### Step 3 — Start Ollama (if not already running)

```bash
ollama serve
```

Ollama listens on `http://localhost:11434` by default.

### Step 4 — Run the server

```bash
python server.py
```

You should see:

```
[cosmic-quest] Mission Control online — destinations=['moon', 'mars', 'europa', 'titan', 'enceladus']
INFO:     Uvicorn running on http://0.0.0.0:8080
```

### Step 5 — Plan your first mission!

```bash
curl -s http://localhost:8080/destinations | python3 -m json.tool
```

```bash
curl -s -X POST http://localhost:8080/mission \
  -H "Content-Type: application/json" \
  -d '{
    "destination": "mars",
    "crew_size": 4,
    "mission_name": "Project Ares",
    "spacecraft_dry_mass_kg": 50000
  }' | python3 -m json.tool
```

Open the interactive API docs: **http://localhost:8080/docs**

---

## Project Structure

```
google-adk-sample/
├── agent.py          # All agents, tools, and the public API function
├── server.py         # FastAPI server wrapping the agents
├── test_agent.py     # Unit tests (no LLM) + integration tests (needs Ollama)
├── requirements.txt  # Python dependencies
├── pytest.ini        # Test configuration
├── Dockerfile        # Container image definition
├── deploy.yaml       # EdgeCore AgentDeployment + Service manifests
└── README.md         # You are here
```

---

## Architecture Deep-Dive

### Agent Design

Google ADK uses an **agent-as-tool** pattern: an orchestrator agent can call sub-agents as if they were regular tools. The framework handles the multi-turn LLM conversation automatically.

```python
# From agent.py — the orchestrator delegates to sub-agents
mission_control_agent = Agent(
    name="mission_control_agent",
    model=_LLM,
    instruction="...",
    sub_agents=[nav_officer_agent, science_officer_agent],  # 👈 key line
)
```

### Tool Design

Tools are plain Python functions with type-annotated parameters and a docstring. ADK automatically generates the JSON schema that the LLM uses to call them.

```python
def calculate_fuel_requirement(
    destination: str,
    spacecraft_dry_mass_kg: float,
) -> str:
    """
    Calculate propellant mass required using the Tsiolkovsky rocket equation.
    ...
    """
    dest = DESTINATIONS.get(destination.lower())
    delta_v = dest["delta_v_km_s"]
    fuel_mass = spacecraft_dry_mass_kg * (math.exp(delta_v / _V_EXHAUST_KM_S) - 1)
    return json.dumps({...})
```

> **The Tsiolkovsky Rocket Equation:**
> $$m_{\text{fuel}} = m_{\text{dry}} \cdot \left(e^{\Delta v / v_e} - 1\right)$$
> where $v_e = 4.513\ \text{km/s}$ for LOX/LH₂ chemical rockets.

### LiteLLM / Ollama Setup

The code uses the `openai/` provider prefix with LiteLLM, which routes requests to Ollama's OpenAI-compatible `/v1/chat/completions` endpoint. This is the most reliable mode for tool calling:

```python
# From agent.py
OLLAMA_API_BASE = os.getenv("OLLAMA_API_BASE", "http://localhost:11434")
OLLAMA_MODEL    = os.getenv("OLLAMA_MODEL", "gemma4:latest")

os.environ["OPENAI_API_BASE"] = f"{OLLAMA_API_BASE}/v1"
os.environ["OPENAI_API_KEY"]  = "ollama"   # any non-empty string

_LLM = LiteLlm(model=f"openai/{OLLAMA_MODEL}")
```

> **Why `openai/` and not `ollama_chat/`?**
>
> Both work. The `openai/` prefix uses `/v1/chat/completions` (OpenAI spec). The
> `ollama_chat/` prefix uses `/api/chat` (Ollama native). We use `openai/` here for
> consistency with other EdgeCore examples. See the
> [ADK Ollama docs](https://adk.dev/agents/models/ollama/) for details.

### Running the Agent Programmatically

```python
import asyncio
from agent import MissionRequest, plan_mission

async def main():
    mission = MissionRequest(
        destination="europa",
        crew_size=3,
        mission_name="Ice Probe Alpha",
        spacecraft_dry_mass_kg=35_000,
    )
    brief = await plan_mission(mission)
    print(brief)

asyncio.run(main())
```

---

## API Reference

### `GET /health`

Liveness probe. Returns agent status and uptime.

```json
{
  "status": "ok",
  "agent": "cosmic-quest",
  "uptime_seconds": 42.1,
  "destinations_loaded": 5
}
```

### `GET /destinations`

List all available mission destinations (no LLM needed).

```json
{
  "destinations": [
    {"id": "moon", "name": "Moon", "distance_avg_km": 384400, "travel_days_typical": 4},
    {"id": "mars", "name": "Mars", "distance_avg_km": 225000000, "travel_days_typical": 210},
    ...
  ],
  "count": 5
}
```

### `GET /destinations/{id}`

Full details for one destination: physics data, atmosphere, surface temperatures, and fun facts.

```bash
curl http://localhost:8080/destinations/europa
```

### `POST /mission`

Plan a complete space mission using the multi-agent pipeline.

**Request:**

```json
{
  "destination": "mars",
  "crew_size": 4,
  "mission_name": "Project Ares",
  "spacecraft_dry_mass_kg": 50000
}
```

**Response:**

```json
{
  "mission_name": "Project Ares",
  "destination": "Mars",
  "crew_size": 4,
  "brief": "🚀 MISSION OVERVIEW — Project Ares ..."
}
```

**Validation rules:**
- `destination` must be one of: `moon`, `mars`, `europa`, `titan`, `enceladus`
- `crew_size` must be 1–12
- `spacecraft_dry_mass_kg` must be > 0

### `POST /chat`

OpenAI-compatible conversational interface.

```bash
curl -s -X POST http://localhost:8080/chat \
  -H "Content-Type: application/json" \
  -d '{
    "messages": [{"role": "user", "content": "Plan a mission to titan"}]
  }'
```

---

## Running the Tests

### Unit tests only (no Ollama needed)

The unit tests cover all 6 tool functions with 35+ assertions. They run in milliseconds because no LLM is involved.

```bash
cd examples/google-adk-sample
pytest test_agent.py -v -m "not integration"
```

Expected output:

```
test_agent.py::TestListDestinations::test_returns_list PASSED
test_agent.py::TestListDestinations::test_all_known_destinations_present PASSED
...
test_agent.py::TestEstimateMissionSupplies::test_single_crew_single_day_minimum PASSED

========== 47 passed in 0.38s ==========
```

### Integration tests (requires Ollama)

These tests call the real multi-agent pipeline end-to-end.

```bash
# Make sure Ollama is running with gemma4:latest
pytest test_agent.py -v
```

Expected output:

```
test_agent.py::TestMissionPlanningIntegration::test_plan_moon_mission PASSED
test_agent.py::TestMissionPlanningIntegration::test_plan_mars_mission_mentions_key_sections PASSED
test_agent.py::TestMissionPlanningIntegration::test_plan_mission_server_endpoint PASSED
```

> **Tip:** Integration tests can take 30–120 seconds depending on Ollama's response time. The multi-agent pipeline involves multiple LLM turns.

---

## Destinations

| ID | Name | Avg Distance | Typical Travel | Gravity |
|---|---|---|---|---|
| `moon` | Moon | 384,400 km | 4 days | 0.165 g |
| `mars` | Mars | 225,000,000 km | 210 days | 0.376 g |
| `europa` | Europa (Jupiter) | 628,000,000 km | 480 days | 0.134 g |
| `titan` | Titan (Saturn) | 1,200,000,000 km | 700 days | 0.140 g |
| `enceladus` | Enceladus (Saturn) | 1,200,000,000 km | 710 days | 0.011 g |

---

## Deploying to EdgeCore (Kubernetes)

### Build the container

```bash
docker build -t edgecore/cosmic-quest:dev .
```

### Deploy via EdgeCore operator

```bash
# Load image into your cluster (kind example)
kind load docker-image edgecore/cosmic-quest:dev

# Apply the AgentDeployment CRD
kubectl apply -f deploy.yaml

# Watch the rollout
kubectl get agentdeployment cosmic-quest -w
```

### Verify deployment

#### 1. Check pod and service status

```bash
# Wait for the pod to become Ready
kubectl wait --for=condition=Ready pod -l app=cosmic-quest --timeout=120s

# Confirm the service exists
kubectl get svc cosmic-quest

# (Optional) describe the AgentDeployment CRD
kubectl describe agentdeployment cosmic-quest
```

Expected output for the service:
```
NAME           TYPE        CLUSTER-IP      EXTERNAL-IP   PORT(S)   AGE
cosmic-quest   ClusterIP   10.96.x.x       <none>        80/TCP    30s
```

#### 2. Open a port-forward tunnel

```bash
# Forward cluster port 80 → localhost:8080
kubectl port-forward svc/cosmic-quest 8080:80 &
PF_PID=$!
echo "Port-forward PID: $PF_PID"
```

#### 3. Health probes (no LLM required)

```bash
# Liveness probe — must return {"alive":true}
curl -s http://localhost:8080/health/live | python3 -m json.tool

# Readiness probe — must return {"status":"ready"}
curl -s http://localhost:8080/health/ready | python3 -m json.tool

# Full health — uptime, namespace, destination count
curl -s http://localhost:8080/health | python3 -m json.tool
```

Sample response:
```json
{
  "status": "ok",
  "agent": "cosmic-quest",
  "podName": "cosmic-quest-7d6b9f4b8-xp2zr",
  "namespace": "default",
  "uptime_seconds": 42.3,
  "otelEnabled": true,
  "destinations_loaded": 5
}
```

#### 4. Browse the destination catalogue (no LLM)

```bash
# List all 5 destinations
curl -s http://localhost:8080/destinations | python3 -m json.tool

# Get details for a specific destination
curl -s http://localhost:8080/destinations/europa | python3 -m json.tool

# 404 for unknown destination
curl -s -o /dev/null -w "%{http_code}\n" http://localhost:8080/destinations/pluto
```

Sample `/destinations/europa` snippet:
```json
{
  "id": "europa",
  "name": "Europa (Jupiter)",
  "distance_km": 628000000,
  "travel_days": 480,
  "surface_gravity_g": 0.134,
  "fun_facts": [
    "Liquid water ocean beneath the ice — 3× Earth's ocean volume",
    ...
  ]
}
```

#### 5. Validate input rejection (no LLM)

```bash
# Unknown destination → 400
curl -s -o /dev/null -w "%{http_code}\n" \
  -X POST http://localhost:8080/mission \
  -H "Content-Type: application/json" \
  -d '{"destination":"pluto","crew_size":3}'

# crew_size out of range → 400
curl -s -o /dev/null -w "%{http_code}\n" \
  -X POST http://localhost:8080/mission \
  -H "Content-Type: application/json" \
  -d '{"destination":"mars","crew_size":0}'

# Negative spacecraft mass → 400
curl -s -o /dev/null -w "%{http_code}\n" \
  -X POST http://localhost:8080/mission \
  -H "Content-Type: application/json" \
  -d '{"destination":"mars","crew_size":3,"spacecraft_dry_mass_kg":-1}'
```

All three commands should print `400`.

#### 6. Plan a mission (live LLM call)

This hits the multi-agent pipeline — expect 60–120 s the first time.

```bash
curl -s --max-time 180 \
  -X POST http://localhost:8080/mission \
  -H "Content-Type: application/json" \
  -d '{
    "destination": "moon",
    "crew_size": 2,
    "mission_name": "K8s Smoke Test",
    "spacecraft_dry_mass_kg": 30000
  }' | python3 -m json.tool
```

Sample response (abbreviated):
```json
{
  "mission_name": "K8s Smoke Test",
  "destination": "moon",
  "crew_size": 2,
  "brief": "**Mission Brief: K8s Smoke Test**\n\n**Navigation Officer Report**\n...(3 000+ chars of AI-generated mission plan)..."
}
```

The `brief` field will be several thousand characters of multi-agent planning output. If it contains `"Mission planning failed"` the LLM is not reachable — check the LiteLLM proxy and model availability.

#### 7. Chat endpoint (OpenAI-compatible)

```bash
curl -s --max-time 180 \
  -X POST http://localhost:8080/chat \
  -H "Content-Type: application/json" \
  -d '{
    "messages": [
      {"role": "user", "content": "Plan a mission to titan for 4 crew"}
    ]
  }' | python3 -m json.tool
```

#### 8. Run the automated end-to-end test suite

The repository ships `test-k8s.sh` — a self-contained bash script that runs all of the above checks automatically and reports a pass/fail summary:

```bash
# Against the port-forward tunnel set up in step 2
./test-k8s.sh http://localhost:8080

# Against a different port
./test-k8s.sh http://localhost:8181
```

Expected output (39 checks):

```
Prerequisites
  ✓ curl available
  ✓ python3 available

Target: http://localhost:8080

Connectivity
  ✓ Server reachable at http://localhost:8080

Health Endpoints
  ✓ GET /health — HTTP 200
  ✓ GET /health — field 'status' present
  ✓ GET /health — field 'uptime_seconds' present
  ✓ GET /health — field 'destinations_loaded' present
  ✓ GET /health — status=ok — contains 'ok'
  ✓ GET /health/live — HTTP 200
  ✓ GET /health/ready — HTTP 200
  ✓ GET /health/ready — status=ready — contains 'ready'

Destinations Catalogue (no LLM)
  ✓ GET /destinations — HTTP 200
  ✓ GET /destinations — field 'destinations' present
  ✓ GET /destinations — field 'count' present
  ✓ GET /destinations — 5 destinations loaded
  ✓ GET /destinations/moon — HTTP 200
  ✓ GET /destinations/moon — field 'fun_facts' present
  ... (all 5 destinations)
  ✓ GET /destinations/MARS (case-insensitive) — HTTP 200
  ✓ GET /destinations/pluto — 404 expected — HTTP 404

Mission Endpoint Validation (no LLM)
  ✓ POST /mission with unknown destination — 400 expected — HTTP 400
  ✓ POST /mission with crew_size=0 — 400 expected — HTTP 400
  ✓ POST /mission with crew_size=50 — 400 expected — HTTP 400
  ✓ POST /mission with negative mass — 400 expected — HTTP 400

LLM Integration (POST /mission)
  Note: this requires Ollama + gemma4:latest. May take 60–120 seconds.
  Sending Moon mission request (up to 3 attempts)...
  Attempt 1 succeeded.
  ✓ POST /mission (Moon, 2 crew) — HTTP 200
  ✓ POST /mission — 'brief' field — field 'brief' present
  ✓ POST /mission — 'destination' field — field 'destination' present
  ✓ POST /mission — brief is substantial (3408 chars)
  ✓ POST /mission — no fallback error

Chat Endpoint (POST /chat)
  ✓ POST /chat with no user messages — 400 expected — HTTP 400

API Documentation
  ✓ GET /docs (Swagger UI) — HTTP 200
  ✓ GET /openapi.json — HTTP 200

═══════════════════════════════════════
Results: 39 checks
  Passed : 39
  Failed : 0
═══════════════════════════════════════

ALL CHECKS PASSED
```

> The LLM integration check retries up to 3 times with 5 s gaps, so it is resilient to momentary Ollama load spikes.

#### 9. Tear down port-forward

```bash
kill $PF_PID 2>/dev/null || true
```

#### 10. View agent logs

```bash
# Tail pod logs
kubectl logs -l app=cosmic-quest -f

# View startup events
kubectl describe pod -l app=cosmic-quest | grep -A 20 Events
```

The `deploy.yaml` configures the agent to use the EdgeCore LiteLLM proxy at `http://litellm-proxy.edgecore-system.svc.cluster.local:4000` — no OPENAI_API_KEY secret needed; authentication is handled by EdgeCore's identity layer.

---

## Environment Variables

| Variable | Default | Description |
|---|---|---|
| `OLLAMA_API_BASE` | `http://localhost:11434` | Ollama server URL |
| `OLLAMA_MODEL` | `gemma4:latest` | Model name |
| `OPENAI_API_BASE` | `{OLLAMA_API_BASE}/v1` | LiteLLM endpoint (auto-set) |
| `OPENAI_API_KEY` | `ollama` | Dummy key for LiteLLM (auto-set) |
| `PORT` | `8080` | FastAPI listen port |
| `AGENT_DEPLOYMENT_NAME` | `cosmic-quest` | Injected by EdgeCore operator |
| `POD_NAMESPACE` | `default` | Injected by EdgeCore operator |

---

## Customising the Example

### Add a new destination

Add an entry to the `DESTINATIONS` dict in `agent.py`. The schema is:

```python
DESTINATIONS["venus"] = {
    "name": "Venus",
    "distance_avg_km": 41_400_000,
    "travel_days": {"optimistic": 90, "typical": 120, "pessimistic": 180},
    "delta_v_km_s": 4.7,
    "gravity_g": 0.904,
    "surface_temp_c": {"day": 465, "night": 465},
    "atmosphere": "dense CO2/H2SO4 (90× Earth pressure)",
    "has_water_ice": False,
    "fun_facts": ["Venus rotates backwards and a day lasts longer than its year!"],
    "science_opportunities": [
        {
            "name": "Atmospheric chemistry probe",
            "priority": "high",
            "data_gb_per_day": 3.0,
            "description": "Sample cloud-deck chemistry at 50 km altitude.",
        }
    ],
}
```

No agent or server code changes needed — the tools pick up new destinations automatically.

### Switch the LLM model

```bash
OLLAMA_MODEL=llama3.2:latest python server.py
```

### Use a remote Ollama instance

```bash
OLLAMA_API_BASE=http://my-gpu-server:11434 python server.py
```

### Enable OpenTelemetry traces

```bash
OTEL_EXPORTER_OTLP_ENDPOINT=http://localhost:4318 python server.py
```

---

## How Multi-Agent Delegation Works

The following sequence diagram shows how a `/mission` request flows through the three agents:

```
Client          server.py       mission_control    nav_officer    science_officer
  │                │                   │                │                │
  │  POST /mission │                   │                │                │
  │───────────────>│                   │                │                │
  │                │ plan_mission()    │                │                │
  │                │──────────────────>│                │                │
  │                │                   │ calculate_     │                │
  │                │                   │ travel_time()  │                │
  │                │                   │───────────────>│                │
  │                │                   │ <nav result>   │                │
  │                │                   │<───────────────│                │
  │                │                   │ suggest_       │                │
  │                │                   │ experiments()  │                │
  │                │                   │─────────────────────────────── >│
  │                │                   │ <science result>                │
  │                │                   │<────────────────────────────────│
  │                │  mission brief    │                │                │
  │                │<──────────────────│                │                │
  │  200 + brief   │                   │                │                │
  │<───────────────│                   │                │                │
```

Each arrow that touches a sub-agent involves an LLM call by the orchestrator to decide _which_ sub-agent to delegate to and what to ask.

---

## Related Examples

| Example | Description |
|---|---|
| [order-router](../order-router/) | Multi-agent order routing across warehouses |
| [invoice-classifier](../invoice-classifier/) | Document classification with ADK |
| [openwebui-agent](../openwebui-agent/) | Chat UI integration via Open WebUI |

---

## Related Docs

| Doc | Description |
|---|---|
| [Google ADK Docs](https://adk.dev) | Official ADK documentation |
| [ADK + Ollama](https://adk.dev/agents/models/ollama/) | Using local models with ADK |
| [ADK + LiteLLM](https://adk.dev/agents/models/litellm/) | LiteLLM model connector |
| [EdgeCore Architecture](../../docs/03-architecture/) | How EdgeCore runs agents |
| [Agent Frameworks Guide](../../docs/04-agent-frameworks/) | Framework comparison |
| [Tutorial: First Agent](../../tutorial/02-first-agent/) | Step-by-step agent tutorial |

---

## Troubleshooting

### `Connection refused` to Ollama

```bash
# Check Ollama is running
ollama list
ollama serve  # if not running
```

### `tool_calls` not working / infinite loops

Make sure you're using a model that supports tools:

```bash
ollama show gemma4:latest | grep -i tool
```

If your model doesn't support tools, try `mistral-small3.1` or `llama3.2:3b` — both are confirmed tool-capable.

### Slow responses

The multi-agent pipeline makes **multiple LLM calls** per mission (orchestrator + sub-agents). On a MacBook M1/M2/M3 with `gemma4:latest`:
- Each LLM call: ~5–15 seconds
- Full mission brief: ~30–90 seconds

This is normal. For faster responses, use a smaller model:

```bash
OLLAMA_MODEL=gemma3:4b python server.py
```

### `ImportError: google.adk`

```bash
pip install --upgrade google-adk
```

---

## License

Apache 2.0 — see [LICENSE](../../LICENSE)
