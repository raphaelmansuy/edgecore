# EdgeCore Tutorials

> **Cross-refs:** [Docs Index](../docs/README.md) | [Architecture](../docs/03-architecture/01-architecture-overview.md) | [Roadmap](../docs/10-roadmap/01-roadmap.md) | [Local Development](../docs/15-local-dev/01-local-dev.md)

---

## 1. WHY: What These Tutorials Are For

The EdgeCore docs explain *what* the platform is and *why* it was built. The tutorials explain *how to use it*, starting from zero.

These tutorials are written for someone who:
- Knows Docker and basic command-line tools
- Has not necessarily worked with Kubernetes, CRDs, or operators before
- Wants to run a real AI agent on their laptop today, not in six months

Every tutorial starts with a human-language explanation of what problem it solves before showing a single command.

```
How the Docs, Technical Plans, and Tutorials Relate

+-------------------+      +-------------------+      +-------------------+
| docs/             |      | technical/        |      | tutorial/         |
| WHY + WHAT        |      | HOW to build      |      | HOW to use        |
| architecture      | ---> | implementation    | ---> | step-by-step      |
| design decisions  |      | phase roadmap     |      | running platform  |
+-------------------+      +-------------------+      +-------------------+
                                                              ^
                                                    You are here
```

---

## 2. Complete Learning Path

### Foundation (Start Here)

| Step | Tutorial | What You Accomplish |
|------|----------|---------------------|
| 1 | [Get the Platform Running](./01-bootstrap/01-bootstrap-local-edgecore.md) | Build images, install CRDs, start the operator and platform services on your laptop |
| 2 | [Deploy Your First Agent](./02-first-agent/01-deploy-your-first-agent.md) | Apply an AgentDeployment, watch the operator act, run an eval, inspect the catalog |
| 3 | [Govern Your Agent](./03-governance/01-add-governance-identity-and-tools.md) | Add HITL approval, tool restrictions, access policies, API keys, and token exchange |
| 4 | [Observe, Debug, and Iterate](./04-operations/01-observe-debug-and-iterate.md) | Watch reconciliation live, prove persistence, troubleshoot failures, reset state |

### Advanced Topics (After Foundation)

| Step | Tutorial | What You Accomplish |
|------|----------|---------------------|
| 5 | [Multi-Agent Orchestration](./05-multi-agent/01-multi-agent-orchestration.md) | Build an orchestrator + specialist pattern with A2A delegation and audited token exchange; real Google ADK order-router with gemma4 |
| 6 | [Bring Your Own Agent (BYOA)](./06-byoa/01-byoa-tutorial.md) | Wrap Claude Code, Codex CLI, or a local LLM into the governed platform |
| 7 | [Evaluation as CI](./07-evaluation/01-evaluation-tutorial.md) | Build a quality gate: golden datasets, LLM-as-judge, CI-blocking eval jobs, pytest integration |
| 8 | [Scale, State, and Persistence](./08-scale-state/01-scale-state-tutorial.md) | Prove scale-to-zero, workspace persistence across restarts, context compression |
| 9 | [Advanced Security and Delegation](./09-security/01-advanced-security-tutorial.md) | Four-layer security: Kata MicroVM + Istio mTLS + OPA Rego policies + semantic content guardrails |
| 10 | [CLI Tools and Pipeline Automation](./10-cli-tools/01-cli-tools-tutorial.md) | CLIToolRegistry, CLIToolBinding, AmbientAgentTrigger for event-driven CI automation |

---

## 3. Recommended Order

```
Tutorial 1: Platform running on your laptop
      |
      v
Tutorial 2: First agent running, evaluated, in catalog
      |
      v
Tutorial 3: Governance — who can call it, what tools, audit trail
      |
      v
Tutorial 4: Operations — observe, persist, debug, reset

Then choose your path:
  - Tutorial 5: multi-agent patterns (orchestration, specialization) — Google ADK order-router
  - Tutorial 6: bring in external agents (Claude Code, local LLM)
  - Tutorial 7: quality gates and CI integration — pytest + real agent eval
  - Tutorial 8: production-like scale and state
  - Tutorial 9: four-layer security (Kata + Istio + OPA + ContentPolicy)
  - Tutorial 10: CLI tool governance and event-driven ambient triggers
```

**Why this order?**  
The operator and platform services (Tutorial 1) are the foundation everything else depends on. The first agent (Tutorial 2) proves the platform contract. Governance (Tutorial 3) only makes sense once there is something to govern. Operations (Tutorial 4) closes the loop by teaching you to verify the system you just built.

---

## 6. Working Agent Examples

These fully-tested agents are in `examples/` — run them locally or deploy them to EdgeCore.

| Example | Framework | Model | Business Value | Tests |
|---------|-----------|-------|---------------|-------|
| [invoice-classifier](../examples/invoice-classifier/) | PydanticAI 1.89 | gemma4:latest (Ollama) | AP automation — classifies invoices, extracts line items, flags anomalies | 6 unit + 2 integration |
| [order-router](../examples/order-router/) | Google ADK 1.18 | gemma4:latest (Ollama) | Order fulfillment — routes orders to optimal warehouse via 3-agent coordination | 10 unit + 2 integration |
| [openwebui-agent](../examples/openwebui-agent/) | PydanticAI 1.89 | gemma4:latest (Ollama) | Conversational AP assistant with Open WebUI chat UI — `/v1/models` + SSE streaming | 9 unit + 2 integration |

**Quick start (requires Ollama with gemma4:latest):**

```bash
# Invoice classifier (PydanticAI)
cd examples/invoice-classifier
pip install -r requirements.txt
export OLLAMA_BASE_URL=http://localhost:11434/v1
python3 -m pytest test_agent.py -v -p no:sugar           # run all tests
python3 server.py                                         # start the FastAPI server

# Order router (Google ADK)
cd examples/order-router
pip install -r requirements.txt
export OLLAMA_API_BASE=http://localhost:11434
python3 -m pytest test_agent.py -v -p no:sugar           # run all tests
python3 server.py                                         # start the FastAPI server
```

**Key technical patterns you'll see in the examples:**

- **PydanticAI + Ollama:** `OllamaModel("gemma4:latest", provider=OllamaProvider(base_url=...))` — structured output with `output_type=MyModel`
- **Google ADK + Ollama:** `LiteLlm(model="openai/gemma4:latest")` with `OPENAI_API_BASE=http://localhost:11434/v1` — must use `openai/` prefix (not `ollama_chat/`)
- **PydanticAI unit testing:** `TestModel(custom_output_args={...})` — structured fake output without any LLM calls
- **ADK multi-agent event collection:** collect text from `all_text_by_author` dict, prefer orchestrator's response

---

You need:
- **Docker** (or OrbStack on macOS) — `docker version`
- **kubectl** — `kubectl version --client`
- **Go 1.22+** — `go version`
- A local Kubernetes cluster (OrbStack K3S, Docker Desktop K8s, or minikube)

You do **not** need:
- Prior Kubernetes experience (each tutorial explains concepts as you encounter them)
- An AWS/GCP/Azure account
- Any external AI model API key (tutorials use local samples)

---

## 5. Key Concepts Glossary

New to Kubernetes? Here is the minimum you need.

| Term | Plain English |
|------|--------------|
| **Container** | A packaged program that runs in isolation (like a mini virtual machine) |
| **Pod** | The smallest thing Kubernetes runs — one or more containers that share a network |
| **Namespace** | A folder-like grouping inside the cluster (`edgecore-system`, `dev`) |
| **CRD** | A custom object type you install to teach Kubernetes new vocabulary (`AgentDeployment`, etc.) |
| **Operator** | A program that watches for CRD objects and makes the cluster match your intent |
| **Reconcile** | The operator's loop: compare actual state to desired state, fix any gap |
| **PVC** | Persistent Volume Claim — a disk reservation that survives container restarts |
| **Service** | A stable network address inside the cluster (pods come and go; the Service address stays) |
| **RBAC** | Role-Based Access Control — who is allowed to read/write which Kubernetes objects |
| **OTel** | OpenTelemetry — the standard for recording traces, metrics, and logs from your agents |

---

## FAQ

**Q: Do I need to understand all of Kubernetes to use these tutorials?**  
No. The tutorials explain each concept as you encounter it. The glossary above covers 90% of what you need.

**Q: Can I skip to Tutorial 3 or 5?**  
If you already have the platform running from Tutorial 1, yes. But if something doesn't work in Tutorial 3, the most common cause is a missing step from Tutorial 1 or 2.

**Q: Are these production deployment guides?**  
No — they use your local laptop cluster and development settings. For production hardening, see [Security & Identity](../docs/08-security-and-identity/01-security-and-identity.md) and [Observability](../docs/09-observability/01-observability.md).

**Q: Why is the operator run from source (`go run`) instead of as a Kubernetes pod?**  
During development, running from source means you see errors immediately, change code and restart in seconds, and don't need to rebuild a Docker image on every iteration. Tutorial 1 explains this in more detail.

**Q: What if a command fails?**  
Each tutorial has a Troubleshooting section with the most common failure modes and exact fix commands. Start there before searching the internet.

---
