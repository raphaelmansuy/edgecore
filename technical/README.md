# EdgeCore — Technical Implementation Plan

> **Status**: Living document. Reflects implementation state as of May 2026.
>
> **Cross-refs (docs/):** [Manifesto](../MANIFESTO.md) | [Why & Vision](../docs/01-why-and-vision/01-why-and-vision.md) | [SOTA Assessment](../docs/00-sota-assessment/01-sota-assessment.md) | [Architecture](../docs/03-architecture/01-architecture-overview.md) | [Roadmap](../docs/10-roadmap/01-roadmap.md)

---

## What This Directory Is

`docs/` answers **WHY** and **WHAT**. `technical/` answers **HOW** — the exact commands, code, CRD schemas, Helm values, and verification steps to build EdgeCore phase by phase.

Every document in this directory:
- References the `docs/` document that motivates it
- Contains a checkbox list for every implementation task
- Contains an ASCII architecture diagram
- Ends with testable, falsifiable success criteria
- Justifies each technical choice against a first principle

---

## The Single Governing Constraint

> **Every phase must be independently deployable and independently valuable.**
> You must be able to stop at the end of any phase and have a working, useful system.

This is not a convenience rule. It is the only way to ensure that the project can ship incrementally, get real feedback, and not stall in a "half-done" state for months.

---

## Document Map

```
technical/
  README.md                   ← You are here (master index)
  00-why-first-principles.md  ← WHY, principles, contract, cross-cutting concerns
  01-phase-1-core-operator.md ← Phase 1: Kubebuilder + MicroVM isolation (8 weeks)
  02-phase-2-state-parity.md  ← Phase 2: Dapr + KEDA + SOTA gaps G1–G4 (8 weeks)
  03-phase-3-gateway-quality.md ← Phase 3: MCP gateway + OPA + Evals + Multimodal (8 weeks)
  04-phase-4-identity.md      ← Phase 4: Keycloak + SPIFFE + TTS + WASM (4 weeks)
  05-phase-5-scale-state.md   ← Phase 5: JuiceFS + BYOA + Snapshots + Quotas (6 weeks)
  06-phase-6-observability.md ← Phase 6: LGTM + Quality Alerts + A2A (8 weeks)
```

---

## Phase Dependency Graph

```
+--------------------------------------------------+
|  00-why-first-principles.md                      |
|  (governs ALL phases — read this first)          |
+--------------------------------------------------+
                         |
                         v
+------------------------+  ~8 wks
|  Phase 1               |  Core Operator + MicroVM Isolation
|  Kubebuilder operator  |  → AgentDeployment, AgentSession CRDs
|  Kata+Firecracker      |  → Any agent runs in hardware-isolated MicroVM
|  BasicRBAC             |  → kubectl get agentdeployments works
+------------------------+
                         |
                         v
+------------------------+  ~8 wks
|  Phase 2               |  State + SOTA Parity
|  Dapr + Redis          |  → Session state survives pod restart
|  KEDA scale-to-zero    |  → Agents cost $0 when idle
|  LiteLLM Gateway (G2)  |  → All LLM calls through governed proxy
|  Ambient Triggers (G1) |  → Event-driven background agents
|  HITL (G3) + Ctx (G4) |  → Human approval + context compression
+------------------------+
                         |
                         v
+------------------------+  ~8 wks
|  Phase 3               |  Tool Governance + Quality
|  Kagent MCP Gateway    |  → All tool calls authorized by OPA
|  OPA / Rego            |  → Policy-as-code, default deny
|  AgentEvalJob (G5)     |  → Quality gates block promotions
|  Multi-modal (G6)      |  → Voice/video/image agents
+------------------------+
                         |
                         v
+------------------------+  ~4 wks
|  Phase 4               |  Identity + Access
|  Keycloak              |  → OIDC IdP for agents and users
|  SPIFFE / SVID         |  → Workload identity per MicroVM
|  Token Exchange (TTS)  |  → Delegated creds, confused deputy solved
|  WASM tools (G7)       |  → Stateless sandboxed tool execution
+------------------------+
                         |
                         v
+------------------------+  ~6 wks
|  Phase 5               |  Scale + File State
|  JuiceFS + MinIO       |  → File-based agents (Hermes, Claude Code)
|  AgentWorkspace CRD    |  → Per-session POSIX workspace
|  MicroVM snapshots     |  → <50ms cold start from pool
|  Cost quotas           |  → Budget enforcement per team
+------------------------+
                         |
                         v
+------------------------+  ~8 wks
|  Phase 6               |  Full Observability + A2A
|  LGTM stack            |  → Traces, metrics, logs unified
|  Eval pipeline         |  → Continuous quality scoring
|  A2A orchestration     |  → Multi-agent workflows at scale
|  Quality alerting      |  → PagerDuty on quality regression
+------------------------+
```

---

## Technology Stack Summary

| Concern             | Component               | Why This / Not That           | First Chosen In |
|---------------------|-------------------------|-------------------------------|-----------------|
| Operator framework  | Kubebuilder v4.4        | K8s-native, no magic, Go      | Phase 1         |
| Compute isolation   | Kata Containers + Firecracker | VM-grade isolation, prod-proven (AWS Lambda) | Phase 1 |
| Autoscaling         | KEDA v2.15              | Event-driven, scale-to-zero   | Phase 2         |
| State / messaging   | Dapr v1.14              | Backend-agnostic, CNCF        | Phase 2         |
| Session store       | Redis (Dapr component)  | Sub-ms latency, AOF durability| Phase 2         |
| LLM proxy           | LiteLLM Proxy           | 100+ providers, unified API   | Phase 2         |
| Tool gateway        | Kagent (CNCF)           | Native MCP+A2A, K8s-native    | Phase 3         |
| Policy engine       | OPA + Rego              | Policy-as-code, auditable     | Phase 3         |
| Eval backend        | Braintrust / PromptFoo  | Production eval tooling       | Phase 3         |
| IdP                 | Keycloak                | Open-source OIDC IdP, self-hosted | Phase 4     |
| Workload identity   | SPIFFE (via Istio CA)   | Cryptographic pod identity    | Phase 4         |
| Secrets management  | External Secrets Operator + Vault | ESO decouples secret source | Phase 4 |
| Token exchange      | Custom TTS service      | RFC 8693, confused deputy prevention | Phase 4  |
| File system (POSIX) | JuiceFS + MinIO         | POSIX on S3, transparent      | Phase 5         |
| Traces              | Grafana Tempo           | OTLP-native, cost-efficient   | Phase 6         |
| Metrics             | Grafana Mimir           | Prometheus-compatible, scalable| Phase 6        |
| Logs                | Grafana Loki            | Label-based, cheap, K8s-native| Phase 6         |
| Service mesh        | Istio (ambient mode)    | mTLS everywhere, minimal overhead | Phase 1   |

---

## Repository Layout (Target State)

```
edgecore/
  docs/                     ← Conceptual docs (WHY / WHAT)
  technical/                ← This directory (HOW)
  operator/                 ← Go Kubebuilder project
    api/
      v1/
        agentdeployment_types.go
        agentsession_types.go
        agentpolicy_types.go
        ambientagenttrigger_types.go
        agentevaljob_types.go
        modelcatalogentry_types.go
        toolregistry_types.go
        delegatedcredential_types.go
        taskscope_types.go
        agentworkspace_types.go
    internal/
      controller/
        agentdeployment_controller.go
        agentsession_controller.go
        agentpolicy_controller.go
    config/
      crd/
      rbac/
      samples/
  gateway/                  ← Kagent config + MCP tool registry
  policies/                 ← OPA Rego bundles
  charts/                   ← Helm charts for full platform
    edgecore/
      Chart.yaml
      values.yaml           ← Single source of truth for configuration
      templates/
  scripts/                  ← bootstrap, dev-up, reset
  evals/                    ← AgentEvalJob golden datasets
  local/                    ← OrbStack / K3S dev environment
```

---

## Cross-Cutting Rules (apply to all phases)

1. **No secrets in images** — All credentials injected via ESO + env vars.
2. **No framework SDK in platform code** — Operator, gateway, and policy code contain zero imports of `google-adk`, `langchain`, `crewai`, etc.
3. **Every CRD has a `status` subresource** — Operators update status; humans observe status; no side-channel state.
4. **OTel first** — Every component that touches an agent emits at minimum one OTel span. No "add observability later."
5. **Helm values are the single config surface** — No per-component bespoke config files. All tuning happens via `values.yaml` overrides.
6. **Webhook-enforced contracts** — Admission webhooks enforce `resources.requests/limits`, runtime class whitelist, and health endpoint existence. No agent can skip these.

---

## How to Use This Guide

1. Read [00-why-first-principles.md](./00-why-first-principles.md) first. It defines the contract that all phases build toward.
2. Work phases in order. Phase N depends on Phase N-1 being deployed.
3. Before marking any checkbox `[x]`, run the verification commands at the bottom of each section.
4. Use the Helm chart umbrella (`charts/edgecore/`) to deploy; phases add values, not new charts.
5. After changing `technical/` or `docs/`, run `scripts/validate-docs.py` from the repository root. This is the documentation test gate for links, gap traceability, phase ownership, and ASCII diagrams.

---

## Progress Tracker

| Phase | Status | Est. Weeks | Blocking Gap |
|-------|--------|-----------|--------------|
| Phase 1 — Core Operator + MicroVM | `[ ] Not started` | 8 | — |
| Phase 2 — State + SOTA Parity | `[ ] Not started` | 8 | Phase 1 |
| Phase 3 — Tool Governance + Quality | `[ ] Not started` | 8 | Phase 2 |
| Phase 4 — Identity + Access | `[ ] Not started` | 4 | Phase 3 |
| Phase 5 — Scale + File State | `[ ] Not started` | 6 | Phase 4 |
| Phase 6 — Observability + A2A | `[ ] Not started` | 8 | Phase 5 |
