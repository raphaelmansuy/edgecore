# The EdgeCore Manifesto

> **Apache License 2.0** — Free forever. Owned by the community. No rug-pull possible.
>
> **Cross-refs:** [Why & Vision](./docs/01-why-and-vision/01-why-and-vision.md) | [Architecture](./docs/03-architecture/01-architecture-overview.md) | [Roadmap](./docs/10-roadmap/01-roadmap.md) | [Local Dev](./docs/15-local-dev/01-local-dev.md) | [Evaluation](./docs/16-evaluation/01-evaluation.md) | [Multi-modal](./docs/17-multimodal/01-multimodal.md)

---

```
                    ███████╗██████╗  ██████╗ ███████╗ ██████╗ ██████╗ ██████╗ ███████╗
                    ██╔════╝██╔══██╗██╔════╝ ██╔════╝██╔════╝██╔═══██╗██╔══██╗██╔════╝
                    █████╗  ██║  ██║██║  ███╗█████╗  ██║     ██║   ██║██████╔╝█████╗
                    ██╔══╝  ██║  ██║██║   ██║██╔══╝  ██║     ██║   ██║██╔══██╗██╔══╝
                    ███████╗██████╔╝╚██████╔╝███████╗╚██████╗╚██████╔╝██║  ██║███████╗
                    ╚══════╝╚═════╝  ╚═════╝ ╚══════╝ ╚═════╝ ╚═════╝ ╚═╝  ╚═╝╚══════╝

                    Open · Self-Hosted · Kubernetes-Native · AI Agent Platform
```

---

## Why We Exist

In 2026, AI agents are no longer prototypes. They run production workflows at Fortune 500 companies. They answer customer questions, write and review code, analyze documents, orchestrate multi-step business processes. Agents are becoming as fundamental to software infrastructure as databases were in 1995.

And yet — **every serious production deployment is locked inside a vendor's cloud.**

AWS Bedrock AgentCore. Google Gemini Enterprise Agent Platform. Azure AI Foundry. These are excellent products. But they share a common property: **you do not control them.** Your agents run on their infrastructure, governed by their policies, with your data in their systems, at their prices, under their terms of service. If they change the pricing model, you absorb it. If they deprecate a capability, you scramble to adapt. If their infrastructure goes down, your agents go down. If they decide your use case violates their policy, you're out.

This is the same problem the open-source movement solved for databases (PostgreSQL), operating systems (Linux), and containers (Kubernetes). The pattern is always the same:

```
  Proprietary era          Open-source disruption        New status quo
  ───────────────          ──────────────────────        ────────────────
  Oracle                →  PostgreSQL                 →  Postgres everywhere
  Windows Server        →  Linux                      →  Linux everywhere
  VMware                →  KVM + containers           →  Kubernetes everywhere
  AWS Bedrock AgentCore →  EdgeCore                   →  Agents everywhere
```

**We are building the Kubernetes of AI agents.**

---

## START WITH WHY

### Why should you care?

Because the AI agent stack is about to consolidate — and the winners of that consolidation will define how AI operates in production for the next decade. The question is not *will* there be a dominant agent platform. The question is *who owns it*.

If the winners are proprietary clouds, every enterprise that wants to run AI agents will pay a platform tax forever. Every startup building on agents will have a dependency they cannot audit, fork, or escape. Every regulated industry (finance, healthcare, government, defense) will be blocked from deploying agents because they cannot accept the data residency and isolation guarantees of public cloud.

If the winner is open source — if *EdgeCore* wins — then:
- **Any team, anywhere, on any infrastructure** can run production-grade AI agents.
- **Regulated industries** can deploy with full data sovereignty.
- **Enterprises** can audit every policy, every credential flow, every tool call.
- **Startups** can build on a foundation they will never lose access to.
- **Researchers** can extend the platform without asking permission.

This is not just a technical choice. It is a political choice about who gets to run AI in production.

### Why now?

Because May 2026 is the exact moment when all the required pieces have matured simultaneously:

```
+-----------------------------------+--------+----------------------------------------+
| Technology                        | Status | Why it matters                         |
+-----------------------------------+--------+----------------------------------------+
| MCP v1 (Model Context Protocol)   | Stable | Universal tool protocol. Anthropic,    |
|                                   |        | OpenAI, GitHub, VS Code all adopted.   |
+-----------------------------------+--------+----------------------------------------+
| A2A v1.0 (Agent-to-Agent)         | Stable | Linux Foundation. Google, AWS, MS all  |
|                                   |        | implementing. Standard is locked in.   |
+-----------------------------------+--------+----------------------------------------+
| Kata Containers + Firecracker     | Prod   | Powers AWS Lambda + Fargate. MicroVM   |
|                                   |        | isolation is proven at scale.          |
+-----------------------------------+--------+----------------------------------------+
| KEDA v2.15 (Scale-to-zero)        | Prod   | Handles any trigger type. First-class  |
|                                   |        | Kubernetes citizen.                    |
+-----------------------------------+--------+----------------------------------------+
| Dapr v1.14 (App Runtime)          | Prod   | Backend-agnostic state/messaging.      |
|                                   |        | Decouples agents from infra details.   |
+-----------------------------------+--------+----------------------------------------+
| Google ADK v2.0 Beta (Python)     | Beta   | Multi-language. A2A+MCP native.        |
|   / v1.0 GA (TS, Go, Java)        | GA     | Graph workflows, Ambient Agents, Live  |
| LangGraph v1.1 (v1.2 upcoming), CrewAI v1.14 | Prod   | Major frameworks with stable APIs.     |
| OpenAI Agents SDK v0.14.8         | Prod   | Handoffs, HITL, Realtime voice agents. |
+-----------------------------------+--------+----------------------------------------+
| Kubebuilder v4.4                  | Stable | Operator pattern is mature. Building   |
|                                   |        | CRD-based controllers is accessible.  |
+-----------------------------------+--------+----------------------------------------+
```

Three years ago, two of these were missing. Today, all the pieces exist. The window to build the reference open-source platform is open. **But windows close.**

### Why open source?

Because the problems we are solving are **infrastructure problems**, not product problems.

Infrastructure is too important to be proprietary. Nobody asks "which company owns TCP/IP?" or "who controls Kubernetes?" The infrastructure works because it is open, because a thousand teams have battle-tested it, because any engineer can read the source, find the bug, and submit the fix.

AI agents need the same foundation.

---

## THE PROBLEM WE REFUSE TO ACCEPT

### The current state of AI agent hosting is broken.

Not broken in the "it doesn't work" sense. Broken in the "it is structurally unhealthy for the ecosystem" sense.

```
  The Five Structural Problems

  1. VENDOR LOCK-IN
     ┌───────────────────────────────────────────────────────────────┐
     │ You build agents on framework X. You deploy to cloud Y.       │
     │ Cloud Y changes something. You cannot switch.                 │
     │ Your agent infrastructure is held hostage.                    │
     └───────────────────────────────────────────────────────────────┘

  2. SECURITY THEATER
     ┌───────────────────────────────────────────────────────────────┐
     │ "Your agent runs in a container." OK, which kernel?           │
     │ CVE-2022-0847 says: that kernel is shared with every other    │
     │ tenant on the node. Your agent's secrets are one exploit away.│
     │ For agents that call payment APIs and read private documents,  │
     │ this is not acceptable.                                       │
     └───────────────────────────────────────────────────────────────┘

  3. FRAMEWORK FRAGMENTATION
     ┌───────────────────────────────────────────────────────────────┐
     │ Your ADK agent cannot talk to your LangGraph agent.           │
     │ Your CrewAI workflow cannot call your Strands function.       │
     │ Every team reinvents the same integration glue.               │
     │ The ecosystem is N×M custom APIs instead of N+M standards.   │
     └───────────────────────────────────────────────────────────────┘

  4. OBSERVABILITY BLINDNESS
     ┌───────────────────────────────────────────────────────────────┐
     │ "My agent is wrong." OK, what did it call? What did it see?   │
     │ What was its reasoning? What did the LLM return exactly?      │
     │ "I don't know." That is not acceptable in production.         │
     └───────────────────────────────────────────────────────────────┘

  5. COST SPIRALS
     ┌───────────────────────────────────────────────────────────────┐
     │ 50 agents. All always-on. $8,000/month in idle compute.       │
     │ No scale-to-zero. No sleep/wake cycle.                        │
     │ Budget dies before the project proves value.                  │
     └───────────────────────────────────────────────────────────────┘
```

---

## WHAT EDGECORE IS

EdgeCore is an **open-source, Kubernetes-native, framework-agnostic AI Agent Platform**.

It is the self-hosted equivalent of AWS Bedrock AgentCore and Google Gemini Enterprise Agent Platform — running on *your* infrastructure, under *your* control, with *your* policies.

```
+-----------------------------------------------------------------+
|                                                                 |
|                      EDGECORE PLATFORM                          |
|                                                                 |
|   Run ANY agent framework:                                      |
|   +──────────+  +──────────+  +──────────+  +──────────+       |
|   │  Google  │  │LangGraph │  │  CrewAI  │  │ Custom   │ ...   |
|   │   ADK    │  │          │  │          │  │          │       |
|   +──────────+  +──────────+  +──────────+  +──────────+       |
|                                                                 |
|   On ANY infrastructure:                                        |
|   +──────────+  +──────────+  +──────────+  +──────────+       |
|   │  AWS EKS │  │  GKE     │  │  AKS     │  │ On-prem  │       |
|   +──────────+  +──────────+  +──────────+  +──────────+       |
|                                                                 |
|   With HARDWARE isolation:                                      |
|   Every agent runs in its own MicroVM. One kernel per agent.    |
|   A compromise in agent A cannot reach agent B.                 |
|                                                                 |
|   With TRUE scale-to-zero:                                      |
|   Agents sleep when idle. Wake in 150ms. $0.00/hr at rest.     |
|                                                                 |
|   With GOVERNED tool access:                                    |
|   Every tool call is authorized, audited, rate-limited.         |
|   No credential sprawl. No shadow tool calls.                   |
|                                                                 |
|   With FULL observability:                                      |
|   Every LLM call, every tool call, every reasoning step         |
|   traced with OpenTelemetry. Quality scored. Cost tracked.      |
|                                                                 |
|   Apache License 2.0. No strings attached.                      |
+-----------------------------------------------------------------+
```

---

## THE SIX COMMITMENTS

We make six commitments to everyone who builds on EdgeCore. These commitments are backed by architecture decisions, not marketing promises.

### Commitment 1 — Framework Agnosticism, Forever

We will never favor one agent framework over another. The platform contract is minimal by design: a container image, a health endpoint, an OTel exporter. Anything that satisfies this contract is a first-class platform citizen. We will never make it easier to deploy ADK agents than LangGraph agents. We will never make it harder to deploy CrewAI agents than Strands agents.

If we ever break this commitment, fork us. The Apache 2 license says you can.

### Commitment 2 — Security is Not Optional

MicroVM isolation is not a premium feature. It is the default. Every agent session gets its own kernel boundary. We will never compromise on this in the name of reducing overhead. An agent that handles user data deserves hardware isolation. That is non-negotiable.

### Commitment 3 — Vendor Independence, Structurally Enforced

EdgeCore will never have a hard dependency on a single cloud provider, a single LLM provider, or a single model framework. Every component choice prioritizes CNCF projects and open standards. If a key dependency goes proprietary, we fork or replace it.

### Commitment 4 — Your Data Stays Yours

EdgeCore is self-hosted. Your conversation data, your agent state, your tool call logs — none of it leaves your cluster. We have no telemetry phone-home. We have no mandatory cloud connection. An air-gapped deployment is a supported configuration, not an afterthought.

### Commitment 5 — The Inner Loop Is Not an Afterthought

A developer who cannot run EdgeCore locally cannot contribute to EdgeCore. We commit to a `edgecore dev up` experience that boots a full local stack in under 60 seconds on a developer laptop. The local stack uses the same CRDs, the same agent contract, the same tool model as production. The only differences are declared, not hidden.

### Commitment 6 — Open Governance

Decisions about EdgeCore's direction are made in the open, on GitHub, with community input. No single company controls the roadmap. No corporate steering committee overrides community consensus. Major architectural decisions require a public RFC period.

---

## WHO THIS IS FOR

EdgeCore is built for engineers who:

- Are **tired of being locked into a vendor's infrastructure** and want to own their agent stack
- Work in **regulated industries** (finance, healthcare, government, defense) where data residency is non-negotiable
- Run agents at **scale where cloud costs compound** — 20+ agents in production
- Want to **extend the platform** — add a new isolation model, a new state backend, a new tool type — without asking permission
- Believe that **infrastructure this important should be open**

EdgeCore is **not** the right choice if you:
- Are deploying your first agent and want zero setup overhead — use a managed service
- Run fewer than ~10 agents where cluster overhead exceeds platform value
- Cannot dedicate an engineer to initial cluster setup (~2 hours)

We would rather be honest about the fit than overpromise and under-deliver.

---

## THE TECHNICAL MANIFESTO

### On Isolation

We believe that agents are fundamentally different from containers. An agent with access to payment APIs, email, document storage, and code execution has a blast radius that a shared kernel cannot contain. We choose MicroVM isolation (Kata Containers + Firecracker) as the baseline because the cost is acceptable (150ms cold start, 50MB memory overhead) and the security benefit is categorical.

**A container escape that compromises one agent cannot compromise other agents.** This is a promise we can make with hardware, not just software.

### On Protocols

We believe that **MCP and A2A will become as universal as HTTP**. We are all-in on both. Every tool on EdgeCore speaks MCP. Every agent on EdgeCore can speak A2A. We do not build proprietary communication protocols. We implement open standards and contribute back to the standards bodies.

### On State

We believe that state is the hardest part of agent infrastructure — and it must be solved at the platform level, not in every agent individually. EdgeCore's three-tier state model (volatile → session → persistent) handles every known agent state pattern: LangGraph checkpoints, Nous Hermes file-based skills, ADK session APIs, CrewAI Flow state. Agents should write code, not plumbing.

### On Security

We believe that defense in depth is not an academic concept — it is the only viable security posture for systems that can take real-world actions. Four layers: MicroVM hardware isolation → Istio mTLS mesh → OPA policy enforcement → semantic guardrails. No single layer is trusted completely. Every layer adds friction to an attacker.

We believe that **confused deputy attacks are the primary class of agent security failures**, and that Transaction Tokens (RFC-in-progress, draft-08) are the correct solution. Every tool call must be attributable to the human principal who authorized it, not just to the agent making it.

### On Observability

We believe that **an agent that cannot be observed cannot be trusted**. The trace of an agent turn must answer: which model was called, with what prompt, returning what tokens, calling what tools, with what arguments, taking what actions, in what sequence, at what cost. This is not a nice-to-have. This is the minimum bar for production deployment.

### On Developer Experience

We believe that **the first ten minutes determine if a developer adopts a platform**. A platform that cannot run on a developer laptop has already failed half of its potential contributors. Every architectural decision must pass the "can this run on a MacBook Air?" test. If it cannot, we build a local equivalent that preserves conceptual integrity.

---

## THE CALL TO ACTION

We need you.

Not in the vague "contributions welcome" sense. In the specific sense:

```
  WHAT WE NEED

  ┌────────────────────────────────────────────────────────────┐
  │ Kubernetes operators         (Kubebuilder, Go)             │
  │ Security engineers           (SPIFFE, OPA, mTLS)           │
  │ Agent framework experts      (ADK, LangGraph, CrewAI, ...)  │
  │ MCP server builders          (tools for everything)        │
  │ Documentation writers        (make complexity accessible)  │
  │ Test engineers               (integration tests, fuzzing)  │
  │ DevX engineers               (Tilt, CLI, scaffolding)      │
  │ Observability engineers      (OTel, Grafana, evaluation)   │
  │ Cloud engineers              (EKS, GKE, AKS node configs)  │
  │ On-prem / air-gap users      (battle-testing)              │
  └────────────────────────────────────────────────────────────┘
```

### Start here

```bash
# Clone the repo
git clone https://github.com/edgecore-io/edgecore
cd edgecore

# Read the local dev guide
cat docs/15-local-dev/01-local-dev.md

# Start the local stack
edgecore dev up

# Deploy your first agent
kubectl apply -f examples/hello-agent/agent-deployment.yaml

# See it running
kubectl get agentdeployments -n agents
```

### Contribute

- **Issues**: Found a bug? Open an issue. Describe it precisely. Include logs.
- **Discussions**: Have an idea? Start a Discussion. We decide architecturally in the open.
- **RFCs**: Want to change something significant? Submit an RFC in `/rfcs/`. We discuss before we code.
- **PRs**: Fix a bug, add a test, improve a doc. All contributions welcome with a DCO sign-off.
- **MCP servers**: Build tools for the platform. If it speaks MCP, it works everywhere.

### Community

- GitHub Discussions: Architecture, Q&A, proposals
- Discord: Real-time developer chat (link in repo)
- Office hours: Weekly video call, open to all (schedule in repo)
- Release notes: Every release gets a clear changelog with migration notes

---

## THE VISION, FIVE YEARS FROM NOW

In 2031, we believe:

- **EdgeCore is the Kubernetes of AI agents.** It is the default self-hosted agent platform, just as Kubernetes is the default container orchestration platform.
- **Every enterprise has an EdgeCore deployment.** Some on their own hardware. Some on Kubernetes clusters in cloud providers. Some in air-gapped environments. All running the same open-source platform.
- **The ecosystem is rich.** Hundreds of MCP servers. Dozens of agent framework integrations. Marketplace of vetted, production-ready agent blueprints.
- **The standards won.** MCP and A2A are as universal as HTTP. EdgeCore helped prove they work in production.
- **The community owns it.** No single company controls EdgeCore. Multiple major companies contribute. The governance model is solid. The platform outlives any single contributor.

This is not inevitable. It requires the work of many engineers, over many years. It requires code that works, documentation that teaches, and community that supports. It requires the unglamorous work of integration tests, bug fixes, migration guides, and office hours.

If you believe in this vision — if you believe that the AI infrastructure of the next decade should be open — **we are asking you to help build it.**

---

## ACKNOWLEDGMENTS

EdgeCore stands on the shoulders of every open-source project in its stack:

- **CNCF projects**: Kubernetes, Istio, Dapr, KEDA, OpenTelemetry, Backstage, SPIRE, Argo
- **Linux Foundation projects**: A2A Protocol, Kata Containers
- **Community projects**: Firecracker (AWS), Kagent (Solo.io), OPA (Styra), Kubebuilder, JuiceFS, pgvector, Grafana LGTM, Keycloak
- **Protocol standards**: MCP (Anthropic/Linux Foundation), RFC 8693, RFC 9449, Transaction Tokens (IETF)

We did not invent most of the technology in this platform. We assembled it into a coherent whole, with an opinionated architecture, and made it accessible.

To every contributor of every project we depend on: **thank you.**

---

## LICENSE

```
                          Apache License
                    Version 2.0, January 2004
                 http://www.apache.org/licenses/

Copyright 2024-2026 The EdgeCore Contributors

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or
implied. See the License for the specific language governing
permissions and limitations under the License.
```

**In plain language**: You can use EdgeCore for anything — commercial or non-commercial. You can modify it. You can distribute it. You can build products on top of it. You can host it for customers. The only requirement is that you include the Apache 2 license notice. You never have to give back changes (though we hope you do). There is no "Enterprise Edition" that unlocks features. There is no CLA that assigns your contributions to a corporation. **What you see is what there is.**

---

## DOCUMENTATION INDEX

| # | Document | The Question It Answers |
|---|----------|------------------------|
| 1 | [Why & Vision](./docs/01-why-and-vision/01-why-and-vision.md) | Why does this platform need to exist? |
| 2 | [Problem Space](./docs/02-problem-space/01-problem-space.md) | What exactly are we solving? |
| 3 | [Architecture](./docs/03-architecture/01-architecture-overview.md) | How does the full system fit together? |
| 4 | [Agent Frameworks](./docs/04-agent-frameworks/01-agent-frameworks.md) | How do I bring my agent? |
| 5 | [Compute Plane](./docs/05-compute-plane/01-compute-plane.md) | How does MicroVM isolation work? |
| 6 | [Gateway & Protocols](./docs/06-gateway-and-protocols/01-gateway-and-protocols.md) | How do agents call tools and other agents? |
| 7 | [Memory & State](./docs/07-memory-and-state/01-memory-and-state.md) | How does persistent agent state work? |
| 8 | [Security & Identity](./docs/08-security-and-identity/01-security-and-identity.md) | How is the security model enforced? |
| 9 | [Observability](./docs/09-observability/01-observability.md) | How do I see what my agents are doing? |
| 10 | [Roadmap](./docs/10-roadmap/01-roadmap.md) | What gets built, in what order, why? |
| 11 | [CLI Tools](./docs/11-cli-tools/01-cli-tools.md) | How do CLI pipelines work as agent tools? |
| 12 | [Agent Exposition](./docs/12-agent-exposition/01-agent-exposition.md) | How do users and other systems reach agents? |
| 13 | [Agent Catalog](./docs/13-agent-catalog/01-agent-catalog.md) | How are agents discovered and governed? |
| 14 | [Delegated Auth](./docs/14-delegated-auth/01-delegated-auth.md) | How do agents act on behalf of users safely? |
| 15 | [Local Development](./docs/15-local-dev/01-local-dev.md) | How do I run EdgeCore on my laptop? |

---

*"The best time to build the open-source AI agent platform was three years ago.*
*The second best time is now."*

*— The EdgeCore Community*
