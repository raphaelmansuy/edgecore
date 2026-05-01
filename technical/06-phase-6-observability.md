# 06 — Phase 6: Full Observability + Production Readiness

> **Duration:** ~8 weeks  
> **Prerequisite:** [Phase 5](./05-phase-5-scale-state.md) fully deployed and verified.  
> **Goal:** Every agent action is traced end-to-end; quality dashboards show eval scores; alerts fire before users notice failures; A2A multi-agent orchestration patterns are documented and tested.
>
> **Cross-refs (docs/):** [Observability](../docs/09-observability/01-observability.md) | [Agent Evaluation](../docs/16-evaluation/01-evaluation.md) | [Agent Exposition](../docs/12-agent-exposition/01-agent-exposition.md) | [Agent Catalog](../docs/13-agent-catalog/01-agent-catalog.md)
>
> **Cross-refs (technical/):** [WHY & Principles](./00-why-first-principles.md) | [← Phase 5](./05-phase-5-scale-state.md) | [README](./README.md)

---

## WHY This Phase Exists

After Phase 5, EdgeCore hosts production agents with identity, state, and scale-to-zero. But nobody can see what they're doing. A slow LLM call, a context compression failure, or a broken HITL approval workflow is invisible without tracing. Enterprise operators need:

1. **Distributed tracing** — every hop from user request → Kagent → agent → LiteLLM → LLM API → response
2. **Log aggregation** — structured logs from every agent pod, correlatable by trace ID
3. **Metrics** — latency percentiles, token cost, error rates per agent
4. **Quality dashboards** — eval scores trending over time; regressions visible before prod promotion
5. **Alerting** — PagerDuty/Slack notification before users see degradation

This is the "you can operate it" phase. Without it, EdgeCore is a demo platform, not a production platform.

---

## Architecture: Phase 6 Components

```
+====================================================================+
|  DATA SOURCES (all phases)                                         |
|  OTel SDK in agents → OTel Collector DaemonSet                    |
|  Dapr → traces + metrics → OTel Collector                         |
|  LiteLLM → spans + cost metrics → OTel Collector                  |
|  Istio → L4/L7 metrics → OTel Collector                           |
+=====================+==============================+===============+
                      |                              |
         +------------v-----------+    +-------------v-----------+
         |  OTel Collector        |    |  Grafana Agent          |
         |  DaemonSet             |    |  (scrapes Prometheus     |
         |  (receives OTLP,       |    |   metrics from pods)    |
         |   processes,           |    +-------------+-----------+
         |   exports to LGTM)     |                  |
         +------------+-----------+                  |
                      |                              |
    +-----------------+---------------------------+--+
    |                 |                           |
    v                 v                           v
+-------+       +---------+               +---------+
| Loki  |       |  Tempo  |               |  Mimir  |
| (logs)|       | (traces)|               | (metrics|
+---+---+       +----+----+               +----+----+
    |                |                        |
    +----------------+------------------------+
                     |
             +-------v-------+
             |   Grafana     |
             |  Dashboards   |
             |  + Alerts     |
             +---------------+
```

---

## Step 6.1 — LGTM Stack Deployment (Loki + Grafana + Tempo + Mimir)

**Why LGTM and not ELK?** LGTM (Loki-Grafana-Tempo-Mimir) is purpose-built for Kubernetes and integrates natively with OTel. The ELK stack requires significantly more memory (Elasticsearch), is not optimized for trace storage, and has no built-in cost data from LLM gateways. All four components have Apache 2.0 or AGPLv3 licenses. See [Observability](../docs/09-observability/01-observability.md).

**Why Grafana Cloud vs self-hosted?** Principle P2 (Vendor Agnosticism) and P1 (Self-Hosted First). Self-hosted LGTM is the default; Grafana Cloud can be used by operators who prefer it — the same OTel Collector config works for both.

```bash
# Add Grafana Helm repo
helm repo add grafana https://grafana.github.io/helm-charts
helm repo update

# Install Loki (log aggregation)
# WHY monolithic mode for initial deploy: simpler setup, scale to
# microservices mode in production when log volume exceeds 100GB/day
helm upgrade --install loki grafana/loki \
  --namespace monitoring --create-namespace \
  --set loki.storage.type=s3 \
  --set loki.storage.s3.endpoint="http://minio.edgecore-system.svc.cluster.local:9000" \
  --set loki.storage.s3.bucketnames=loki-chunks \
  --set loki.storage.s3.region=us-east-1 \
  --set loki.storage.s3.accessKeyId="${MINIO_ACCESS_KEY}" \
  --set loki.storage.s3.secretAccessKey="${MINIO_SECRET_KEY}" \
  --set loki.storage.s3.s3ForcePathStyle=true \
  --set singleBinary.replicas=1

# Install Tempo (distributed tracing)
helm upgrade --install tempo grafana/tempo \
  --namespace monitoring \
  --set storage.trace.backend=s3 \
  --set storage.trace.s3.bucket=tempo-traces \
  --set storage.trace.s3.endpoint="minio.edgecore-system.svc.cluster.local:9000" \
  --set storage.trace.s3.insecure=true

# Install Mimir (long-term metrics)
helm upgrade --install mimir grafana/mimir-distributed \
  --namespace monitoring \
  --set mimir.structuredConfig.common.storage.backend=s3 \
  --set mimir.structuredConfig.common.storage.s3.bucket_name=mimir-metrics \
  --set mimir.structuredConfig.common.storage.s3.endpoint="minio.edgecore-system.svc.cluster.local:9000" \
  --set mimir.structuredConfig.common.storage.s3.insecure=true

# Install Grafana (dashboards + alerting)
helm upgrade --install grafana grafana/grafana \
  --namespace monitoring \
  --set adminPassword="${GRAFANA_ADMIN_PASSWORD}" \
  --set persistence.enabled=true \
  --set persistence.storageClassName=juicefs-workspace \
  --set persistence.size=5Gi \
  --values config/grafana/values.yaml
```

```yaml
# config/grafana/values.yaml
grafana.ini:
  auth:
    oauth_auto_login: true
  auth.generic_oauth:
    enabled: true
    name: Keycloak
    scopes: openid email profile
    auth_url: "https://keycloak.edgecore-system.svc.cluster.local/realms/edgecore/protocol/openid-connect/auth"
    token_url: "https://keycloak.edgecore-system.svc.cluster.local/realms/edgecore/protocol/openid-connect/token"

datasources:
  datasources.yaml:
    apiVersion: 1
    datasources:
      - name: Loki
        type: loki
        url: http://loki.monitoring.svc.cluster.local:3100
        isDefault: false
      - name: Tempo
        type: tempo
        url: http://tempo.monitoring.svc.cluster.local:3100
        isDefault: false
        jsonData:
          tracesToLogs:
            datasourceUid: Loki
            tags: ["agent_name", "session_id"]
      - name: Mimir
        type: prometheus
        url: http://mimir-nginx.monitoring.svc.cluster.local/prometheus
        isDefault: true
```

- [ ] Loki deployed; agent pod logs visible in Grafana
- [ ] Tempo deployed; traces from OTel Collector visible
- [ ] Mimir deployed; Prometheus metrics queryable
- [ ] Grafana deployed; all three datasources connected
- [ ] Grafana login works via Keycloak SSO (Phase 4 identity)

---

## Step 6.2 — OTel Collector DaemonSet

**Why DaemonSet?** A DaemonSet runs one OTel Collector pod per node. Agents send their OTLP data to `localhost` on the node (via host network), which minimizes network hops and avoids a single-point-of-failure centralized collector. See [Observability](../docs/09-observability/01-observability.md).

```yaml
# config/otel/collector-daemonset.yaml
apiVersion: apps/v1
kind: DaemonSet
metadata:
  name: otel-collector
  namespace: edgecore-system
spec:
  selector:
    matchLabels:
      app: otel-collector
  template:
    metadata:
      labels:
        app: otel-collector
    spec:
      tolerations:
        - operator: Exists  # run on all nodes including control plane
      containers:
        - name: otel-collector
          image: ghcr.io/open-telemetry/opentelemetry-collector-releases/opentelemetry-collector-contrib:0.100.0
          args:
            - "--config=/etc/otel/config.yaml"
          ports:
            - containerPort: 4317  # OTLP gRPC
            - containerPort: 4318  # OTLP HTTP
            - containerPort: 9464  # Prometheus scrape
          volumeMounts:
            - name: config
              mountPath: /etc/otel
      volumes:
        - name: config
          configMap:
            name: otel-collector-config
```

```yaml
# config/otel/collector-config.yaml
receivers:
  otlp:
    protocols:
      grpc:
        endpoint: 0.0.0.0:4317
      http:
        endpoint: 0.0.0.0:4318

processors:
  # WHY batch: reduces network calls to backends (fewer but larger requests)
  batch:
    timeout: 5s
    send_batch_size: 1000

  # WHY memory_limiter: prevents OOM if log spike arrives
  memory_limiter:
    check_interval: 1s
    limit_percentage: 80

  # Enrich spans with agent metadata from Kubernetes
  k8sattributes:
    auth_type: serviceAccount
    extract:
      metadata:
        - k8s.namespace.name
        - k8s.pod.name
        - k8s.deployment.name
      labels:
        - tag_name: agent_name
          key: edgecore.io/agent
          from: pod

exporters:
  loki:
    endpoint: http://loki.monitoring.svc.cluster.local:3100/loki/api/v1/push
  otlp/tempo:
    endpoint: http://tempo.monitoring.svc.cluster.local:4317
  prometheusremotewrite:
    endpoint: http://mimir-nginx.monitoring.svc.cluster.local/api/v1/push

service:
  pipelines:
    logs:
      receivers: [otlp]
      processors: [batch, memory_limiter, k8sattributes]
      exporters: [loki]
    traces:
      receivers: [otlp]
      processors: [batch, memory_limiter, k8sattributes]
      exporters: [otlp/tempo]
    metrics:
      receivers: [otlp]
      processors: [batch, memory_limiter]
      exporters: [prometheusremotewrite]
```

- [ ] OTel Collector DaemonSet deployed (one pod per node)
- [ ] Agent OTel SDK configured to send to `localhost:4317`
- [ ] Trace appears in Tempo for a test agent invocation
- [ ] Logs appear in Loki with `agent_name` label
- [ ] Metrics appear in Mimir with correct labels

---

## Step 6.3 — Agent Quality Dashboards

**Why pre-built dashboards?** Operators should not need to build dashboards from scratch. Pre-built dashboards follow the [USE Method](https://brendangregg.com/usemethod.html) (Utilization, Saturation, Errors) for infrastructure and the [RED Method](https://grafana.com/blog/2018/08/02/the-red-method-how-to-instrument-your-services/) (Rate, Errors, Duration) for services. See [Observability](../docs/09-observability/01-observability.md).

The platform ships four dashboards as GitOps-managed ConfigMaps:

```
+--------------------------------------------------+
|  DASHBOARD 1: Agent Fleet Overview               |
|  - Total active agents                           |
|  - Agents at 0 replicas (scaled to zero)         |
|  - Error rate per agent (RED)                    |
|  - LLM cost per agent ($/hour, $/month)          |
+--------------------------------------------------+
|  DASHBOARD 2: Agent Deep Dive                    |
|  - p50/p95/p99 latency (request → LLM → response)|
|  - Context window utilization (% of maxTokens)   |
|  - HITL approval queue depth                     |
|  - Session state hit/miss ratio                  |
+--------------------------------------------------+
|  DASHBOARD 3: Eval Score Tracking                |
|  - AgentEvalJob scores over time                 |
|  - Score vs threshold (pass/fail line)           |
|  - Regression alerts (score dropped > 5%)        |
+--------------------------------------------------+
|  DASHBOARD 4: Security & Identity                |
|  - Token Exchange Service requests/errors        |
|  - OPA policy violations (denied tool calls)     |
|  - Keycloak JWT issuance rate                    |
|  - SPIFFE cert rotation events                   |
+--------------------------------------------------+
```

```bash
# Apply dashboards as ConfigMaps (Grafana sidecar picks them up automatically)
kubectl apply -f config/grafana/dashboards/
```

---

## Step 6.4 — Alerting Rules

**Why alerting?** Dashboards require a human to look at them. Alerts fire automatically when a metric crosses a threshold. The following alerts are included in the platform:

```yaml
# config/grafana/alerts/agent-alerts.yaml
# These are Grafana Unified Alerting rules (not legacy Prometheus rules)
apiVersion: 1
groups:
  - orgId: 1
    name: EdgeCore Agent Alerts
    interval: 1m
    rules:
      - uid: agent-error-rate
        title: "Agent Error Rate > 5%"
        condition: A
        data:
          - refId: A
            model:
              expr: |
                rate(edgecore_agent_requests_total{status="error"}[5m])
                / rate(edgecore_agent_requests_total[5m]) > 0.05
        noDataState: NoData
        for: 5m
        annotations:
          summary: "Agent {{ $labels.agent_name }} error rate is {{ $values.A }}%"

      - uid: agent-latency-p99
        title: "Agent p99 Latency > 10s"
        condition: A
        data:
          - refId: A
            model:
              expr: |
                histogram_quantile(0.99,
                  rate(edgecore_agent_request_duration_seconds_bucket[5m])) > 10
        for: 3m

      - uid: eval-score-regression
        title: "Eval Score Regression > 5%"
        condition: A
        data:
          - refId: A
            model:
              expr: |
                (edgecore_agent_eval_score_current - edgecore_agent_eval_score_previous)
                / edgecore_agent_eval_score_previous < -0.05
        for: 1m

      - uid: hitl-queue-depth
        title: "HITL Approval Queue Depth > 20"
        condition: A
        data:
          - refId: A
            model:
              expr: edgecore_hitl_pending_approvals > 20
        for: 5m
```

- [ ] Four dashboards deployed as GitOps ConfigMaps
- [ ] Alert rules deployed
- [ ] Test alert fires when error rate threshold crossed
- [ ] Alert notification reaches configured channel (Slack / email)

---

## Step 6.5 — A2A Multi-Agent Orchestration Patterns

**Why document orchestration patterns here?** By Phase 6, all infrastructure is in place (identity, state, gateway, tools). Documenting A2A patterns at the end ensures the examples reference real, deployed components — not hypothetical ones. See [Agent Exposition](../docs/12-agent-exposition/01-agent-exposition.md) and [Agent Catalog](../docs/13-agent-catalog/01-agent-catalog.md).

### Pattern 1: Sequential Pipeline (A calls B calls C)

```
User Request → Agent A (research) → Agent B (summarize) → Agent C (email)
                    |                    |                     |
                    TES exchange         TES exchange          Final result
                    scope: read          scope: read           scope: send_email
```

```python
# Agent A implementation (research agent)
# Calls B with narrowed token via TES
import httpx, os

async def call_next_agent(summary: str) -> str:
    tes_url = os.environ["TES_URL"]
    my_token = open("/var/run/agent/token").read().strip()

    # Exchange my token for a narrowed token for Agent B
    async with httpx.AsyncClient() as client:
        exchange_resp = await client.post(
            f"{tes_url}/v1/token-exchange",
            json={
                "subject_token": my_token,
                "requested_scope": "agent:read",  # narrower than my scope
            },
            headers={"X-Agent-ID": os.environ["AGENT_SESSION_ID"]}
        )
        narrowed_token = exchange_resp.json()["access_token"]

    # Call Agent B with narrowed token
    async with httpx.AsyncClient() as client:
        resp = await client.post(
            "http://summary-agent.agents.svc.cluster.local:8080/run",
            json={"input": summary},
            headers={"Authorization": f"Bearer {narrowed_token}"}
        )
        return resp.json()["output"]
```

### Pattern 2: Fan-Out (A triggers multiple B, C, D in parallel)

```
User Request → Orchestrator Agent A
                    |
          +---------+---------+
          |         |         |
      Agent B   Agent C   Agent D
      (parallel calls via Dapr pub/sub)
          |         |         |
          +---------+---------+
                    |
              Merge results → Response
```

```python
# Orchestrator agent publishes tasks to Dapr pub/sub
# B, C, D are AmbientAgentTriggers subscribed to the topic
import dapr, json, asyncio

async def fan_out_analysis(documents: list[str]) -> list[dict]:
    client = DaprClient()
    results = []

    # Publish tasks (B, C, D wake up and process independently)
    for i, doc in enumerate(documents):
        await client.publish_event(
            pubsub_name="agent-events",
            topic_name="analysis.task",
            data=json.dumps({"doc": doc, "correlation_id": f"job-{i}"}),
        )

    # Collect results from result topic (published by B, C, D when done)
    # In production: use Dapr state store for result aggregation
    # (omitted here for brevity)
    return results
```

- [ ] Sequential pipeline pattern documented and tested
- [ ] Fan-out pattern documented and tested
- [ ] A2A token exchange verified in multi-hop scenario
- [ ] Distributed trace shows full call chain in Tempo

---

## Step 6.6 — Agent Catalog Publication

**Why an agent catalog?** Operators need to discover what agents are available on their platform, what tools they have, and what their eval scores are. The catalog is the public-facing index of deployed agents. See [Agent Catalog](../docs/13-agent-catalog/01-agent-catalog.md).

```yaml
# config/catalog/agent-catalog-entry.yaml
# Each AgentDeployment can publish itself to the catalog
# The catalog aggregates these into a searchable index
apiVersion: edgecore.io/v1
kind: AgentCatalogEntry
metadata:
  name: coding-agent
  namespace: agents
spec:
  displayName: "Coding Agent"
  description: "Writes, reviews, and refactors code. Supports Python, Go, TypeScript."
  framework: adk
  version: "0.2.0"
  capabilities:
    - code_generation
    - code_review
    - git_operations
  tools:
    - git_clone
    - kubectl_get
  evalScore:
    latest: "0.92"
    threshold: "0.90"
    lastEvalAt: "2025-05-01T00:00:00Z"
  documentation: "https://docs.edgecore.io/agents/coding-agent"
```

- [ ] `AgentCatalogEntry` CRD deployed
- [ ] Catalog entries created for all deployed agents
- [ ] Catalog queryable via `kubectl get agentcatalogentries -A`
- [ ] Grafana dashboard shows catalog with eval scores

---

## Step 6.7 — Agent Health Scoring

**Why a composite health score?** Individual metrics (error rate, eval score, latency) are visible in separate panels but operators need a single number per agent to answer: "Is this agent healthy right now?" SOTA §4 lists agent scoring as ❌ TBD. This step closes that gap. See [Observability § Agent Scoring](../docs/09-observability/01-observability.md) and [SOTA Coverage Matrix](./07-sota-coverage-matrix.md).

**Composite Health Score formula:**

```
health_score = 
  (eval_score     × 0.40)    # quality / correctness — highest weight
  (1 - error_rate × 0.30)    # reliability — inverse of error rate
  (latency_score  × 0.20)    # p99 vs SLO: latency_score = min(1, SLO_ms/p99_ms)
  (cost_score     × 0.10)    # budget efficiency: cost_score = min(1, budget_limit/actual_cost)

Range: 0.0 (critical) → 1.0 (perfect)
Thresholds: < 0.5 = 🔴 critical | 0.5–0.75 = 🟡 warning | ≥ 0.75 = 🟢 healthy
```

```yaml
# config/prometheus/agent-health-score.yaml
# Recording rule: compute composite score from individual metrics
apiVersion: monitoring.coreos.com/v1
kind: PrometheusRule
metadata:
  name: edgecore-agent-health
  namespace: edgecore-system
spec:
  groups:
    - name: edgecore.agent.health
      interval: 30s
      rules:
        # Latency score: 1.0 when p99 < SLO, degrades linearly above SLO
        - record: edgecore:agent:latency_score
          expr: |
            clamp_max(
              (edgecore_agent_slo_ms / edgecore_agent_request_duration_milliseconds{quantile="0.99"}),
              1.0
            )

        # Cost score: 1.0 when under budget, degrades linearly above budget
        - record: edgecore:agent:cost_score
          expr: |
            clamp_max(
              (edgecore_agent_monthly_budget_usd / edgecore_agent_llm_cost_usd_total),
              1.0
            )

        # Composite health score
        - record: edgecore:agent:health_score
          expr: |
            (edgecore_agent_eval_score * 0.40)
            + ((1 - rate(edgecore_agent_request_errors_total[5m])) * 0.30)
            + (edgecore:agent:latency_score * 0.20)
            + (edgecore:agent:cost_score * 0.10)
```

```go
// operator: expose health score in AgentDeployment.Status
type AgentDeploymentStatus struct {
    // HealthScore is a composite 0.0–1.0 score updated every 30s from Mimir.
    // Values: < 0.5 = critical, 0.5–0.75 = warning, >= 0.75 = healthy.
    // +kubebuilder:validation:Minimum=0.0
    // +kubebuilder:validation:Maximum=1.0
    HealthScore float64 `json:"healthScore,omitempty"`

    // HealthReason is a human-readable explanation of the health score.
    // Example: "eval_score=0.92, error_rate=0.02, p99=450ms (SLO 500ms), cost=0.85x budget"
    HealthReason string `json:"healthReason,omitempty"`
}
```

```bash
# Grafana panel (JSON excerpt) for health score heatmap
# Color bands: red < 0.5, yellow 0.5-0.75, green >= 0.75
# Panel type: stat or gauge per agent, sorted by score ascending (worst first)

# CLI: quickly see agent health
kubectl get agentdeployments -A -o custom-columns=\
  NAME:.metadata.name,\
  NAMESPACE:.metadata.namespace,\
  HEALTH:.status.healthScore,\
  REASON:.status.healthReason
```

- [ ] `PrometheusRule` for `edgecore:agent:health_score` deployed
- [ ] `AgentDeployment.status.healthScore` field populated by operator status sync
- [ ] Grafana health score panel shows per-agent score with color thresholds
- [ ] Alert fires when `edgecore:agent:health_score < 0.5` for > 5 minutes

---

## Step 6.8 — Cost Center / Per-Team Budget Tracking

**Why per-team budgets?** In multi-tenant EdgeCore deployments, different teams (engineering, finance, customer success) run different agents but share the same LiteLLM gateway. Without budget tracking, one runaway agent can exhaust the entire LLM API budget. SOTA §4 lists cost center as ❌ TBD. This step closes that gap.

**Mechanism:** LiteLLM logs spend per `model + api_key + tag`. The operator labels each agent's LiteLLM virtual key with `edgecore_team` and `edgecore_cost_center` tags. OTel Collector scrapes the LiteLLM `/metrics` endpoint and forwards to Mimir. Grafana cost dashboard shows spend by team.

```go
// operator/api/v1/agentdeployment_types.go (addition)
type AgentBillingSpec struct {
    // Team is the team that owns this agent (used for cost attribution).
    // Maps to LiteLLM tag `edgecore_team`.
    Team string `json:"team,omitempty"`

    // CostCenter is the budget code for this agent.
    // Maps to LiteLLM tag `edgecore_cost_center`.
    CostCenter string `json:"costCenter,omitempty"`

    // MaxMonthlyBudgetUSD is the monthly LLM spend cap for this agent.
    // When reached, the agent's LiteLLM virtual key is soft-suspended.
    // Value 0 means no budget cap.
    // +kubebuilder:default=0
    MaxMonthlyBudgetUSD float64 `json:"maxMonthlyBudgetUSD,omitempty"`
}
```

```yaml
# ModelCatalogEntry: set per-model cost cap
apiVersion: edgecore.io/v1
kind: ModelCatalogEntry
metadata:
  name: gpt-4o
spec:
  provider: openai
  model: gpt-4o
  maxMonthlyBudgetUSD: 500.0    # per-model budget cap across all agents
  costPerInputToken: 0.0000025   # for cost projection calculations
  costPerOutputToken: 0.0000100
```

```yaml
# Example: agent with team + budget
apiVersion: edgecore.io/v1
kind: AgentDeployment
metadata:
  name: finance-summarizer
  namespace: agents
spec:
  billing:
    team: "finance"
    costCenter: "CC-2024-FIN"
    maxMonthlyBudgetUSD: 150.0   # suspend when $150/month reached
```

```yaml
# config/prometheus/cost-alerts.yaml
# Alert when 80% of monthly budget consumed by day 20
apiVersion: monitoring.coreos.com/v1
kind: PrometheusRule
metadata:
  name: edgecore-cost-budget
  namespace: edgecore-system
spec:
  groups:
    - name: edgecore.cost
      rules:
        - alert: AgentApproachingBudget
          expr: |
            (edgecore_agent_llm_cost_usd_month_to_date
             / edgecore_agent_monthly_budget_usd) > 0.80
          for: 1h
          annotations:
            summary: "Agent {{ $labels.agent_name }} is at {{ $value | humanizePercentage }} of budget"
            runbook: "https://docs.edgecore.io/runbooks/cost-budget"

        - alert: AgentBudgetExceeded
          expr: |
            edgecore_agent_llm_cost_usd_month_to_date
            > edgecore_agent_monthly_budget_usd
          for: 5m
          annotations:
            summary: "Agent {{ $labels.agent_name }} exceeded monthly budget — key will be suspended"
```

```bash
# Monthly cost report API (served by the EdgeCore REST API)
GET /api/v1/billing/report?month=2026-05&groupBy=team
# → { "teams": { "finance": {"agents": 3, "usd": 94.50}, "eng": {"agents": 12, "usd": 387.20} } }

# CLI usage
edgecore billing report --month 2026-05 --group-by team
edgecore billing report --month 2026-05 --group-by cost-center --format csv
```

- [ ] `spec.billing.team`, `spec.billing.costCenter`, `spec.billing.maxMonthlyBudgetUSD` fields added
- [ ] Operator tags LiteLLM virtual key with `edgecore_team` + `edgecore_cost_center`
- [ ] `AgentApproachingBudget` alert fires at 80% consumption
- [ ] `AgentBudgetExceeded` alert fires + LiteLLM key suspended on 100% consumption
- [ ] Grafana cost dashboard shows spend by team and cost center
- [ ] Monthly billing report API returns JSON grouped by team/cost center

---

## Step 6.9 — Rewind Sessions (Time-Travel Debug)

**Why session rewind?** LangGraph Platform offers time-travel debugging: replay any agent session from any turn to reproduce bugs or test counterfactuals. EdgeCore adapts this via Dapr state versioning + MicroVM checkpoint snapshots (Step 5.5). The result: `edgecore sessions rewind` restores the full agent state to a specific turn. See [SOTA Coverage Matrix § ADK 2.0](./07-sota-coverage-matrix.md) and [Memory & State](../docs/07-memory-and-state/01-memory-and-state.md).

**Architecture:** Every Dapr state write is appended to a session log bucket in MinIO (`edgecore-sessions/<session-id>/turns/<turn-N>.json`). The `rewind` command:
1. Finds the nearest MicroVM snapshot at or before turn N
2. Restores the snapshot (MicroVM process state)
3. Replays Dapr state writes up to turn N (conversation state)
4. Returns the agent to the exact state it was in after turn N

```yaml
# Session state is stored in MinIO with this key structure:
# edgecore-sessions/{session-id}/turns/{turn:04d}.json  ← Dapr state delta per turn
# edgecore-snapshots/{session-id}/snap-{turn:04d}.bin   ← MicroVM snapshot (if resumable=true)
```

```go
// Session turn logging (Dapr state middleware extension)
// Every agent state PUT is wrapped with turn metadata
type SessionTurnEntry struct {
    SessionID string          `json:"session_id"`
    Turn      int             `json:"turn"`
    Timestamp time.Time       `json:"ts"`
    StateDelta map[string]any `json:"state_delta"`  // only the changed keys
    Messages  []ChatMessage   `json:"messages"`     // messages added this turn
    TokensIn  int             `json:"tokens_in"`
    TokensOut int             `json:"tokens_out"`
    CostUSD   float64         `json:"cost_usd"`
}
```

```bash
# CLI: rewind to turn 3 (replay from there)
edgecore sessions rewind \
  --session ecf-42ab-sessions-abc123 \
  --to-turn 3

# Output:
# → Restoring MicroVM snapshot from turn 3... done (44ms)
# → Replaying Dapr state to turn 3... done (12ms)
# → Agent is now at turn 3. Ready to replay or branch.
# → Session URL: https://platform.example.com/sessions/ecf-42ab.../turns/3

# List session turns (time-travel map)
edgecore sessions turns --session ecf-42ab-sessions-abc123
# → turn=1  ts=...  tokens_in=245  tokens_out=512  cost=$0.0032
# → turn=2  ts=...  tokens_in=320  tokens_out=890  cost=$0.0051
# → turn=3  ts=...  tokens_in=410  tokens_out=1201 cost=$0.0072  ← snapshot available
```

```go
// operator/internal/sessions/rewind.go (conceptual)
// RewindSession restores agent to state at specified turn
func RewindSession(
    ctx context.Context,
    sessionID string,
    targetTurn int,
    snapshotStore SnapshotStore,
    stateStore StateStore,
) (*AgentSessionState, error) {
    // 1. Find nearest snapshot at or before targetTurn
    nearestSnap, err := snapshotStore.FindNearest(ctx, sessionID, targetTurn)
    if err != nil {
        return nil, fmt.Errorf("no snapshot found near turn %d: %w", targetTurn, err)
    }

    // 2. Restore MicroVM snapshot
    if err := snapshotStore.Restore(ctx, nearestSnap); err != nil {
        return nil, fmt.Errorf("snapshot restore failed: %w", err)
    }

    // 3. Replay Dapr state deltas from nearestSnap.Turn → targetTurn
    for turn := nearestSnap.Turn + 1; turn <= targetTurn; turn++ {
        delta, err := stateStore.LoadTurnDelta(ctx, sessionID, turn)
        if err != nil {
            continue // no delta at this turn (turn had no state change)
        }
        if err := stateStore.Apply(ctx, sessionID, delta); err != nil {
            return nil, fmt.Errorf("replay failed at turn %d: %w", turn, err)
        }
    }

    return stateStore.LoadFull(ctx, sessionID)
}
```

- [ ] Session turn entries written to MinIO (`edgecore-sessions/`) on every Dapr state PUT
- [ ] `edgecore sessions turns` lists all turns with token counts and cost
- [ ] `edgecore sessions rewind --to-turn N` restores agent to turn N state
- [ ] Rewind works end-to-end (snapshot restore + Dapr replay) for resumable agents
- [ ] Non-resumable agents: rewind available via Dapr state replay only (no MicroVM snapshot)
- [ ] Sessions older than retention period (default 30 days) auto-archived to cold storage

---

## Phase 6 Roadblocks & Mitigations

| Roadblock | Root Cause | Mitigation |
|-----------|-----------|-----------|
| **Mimir retention costs** | Long-term metric storage expensive at scale | Set 90-day retention for raw metrics; 1-year for recording rule aggregates; archive to S3 cold storage via Thanos |
| **Agent health score divergence** | Weights (0.40/0.30/0.20/0.10) may not fit all workloads | Expose `spec.observability.healthScoreWeights` per AgentDeployment; defaults work for general use |
| **LiteLLM budget soft-suspend confusion** | Agent fails silently when budget exceeded | Add `status.billingState: suspended` to AgentDeployment; Grafana alert + kubectl event |
| **Rewind replay divergence** | LLM calls return different results on replay | Rewind is for state inspection, not exact replay; document that LLM non-determinism applies |
| **Session log storage growth** | Every turn writes to MinIO | Default retention 30 days; older sessions compressed with zstd; CLI warns when session log > 1GB |
| **A2A fan-out trace correlation** | Child agent spans lose parent trace context | OTel W3C trace context propagated in A2A `metadata.traceContext` field; verify in Tempo |

All of the following must be true to declare EdgeCore production-ready:

### Observability
- [ ] Every agent request produces a distributed trace in Tempo
- [ ] Every agent pod's logs appear in Loki with `agent_name` and `trace_id` labels
- [ ] LLM token cost visible in Grafana per agent per day
- [ ] p99 latency alert fires when threshold crossed in test scenario

### Quality
- [ ] `AgentEvalJob` runs on every `AgentDeployment` change (CI trigger)
- [ ] Eval regression alert fires when score drops > 5%
- [ ] Agent with score < threshold blocked from prod namespace

### Agent Health & Cost
- [ ] `edgecore:agent:health_score` recording rule computed for all agents every 30s
- [ ] Health score visible per-agent in Grafana with color thresholds (red/yellow/green)
- [ ] `AgentApproachingBudget` alert fires at 80% of `spec.billing.maxMonthlyBudgetUSD`
- [ ] Monthly billing report API returns spend grouped by team and cost center
- [ ] Session rewind: `edgecore sessions rewind --to-turn N` restores agent to turn N

### Multi-Agent
- [ ] Sequential A→B→C chain executes with TES scope narrowing
- [ ] Fan-out pattern completes with all results aggregated
- [ ] Full call chain visible as single trace in Tempo

### Platform Completeness
- [ ] All 7 SOTA gaps (G1–G7) closed (verify against [SOTA Assessment](../docs/00-sota-assessment/01-sota-assessment.md))
- [ ] BYOA agent starts and calls tools
- [ ] `edgecore-platform` Helm chart installs all 6 phases with `--set phase=6`
- [ ] Platform runs on a 3-node cluster (tested with k3s + Kata+FC)

---

## SOTA Gap Final Closure Summary

| ID | Gap | Closed In | Verified By |
|----|-----|-----------|-------------|
| G1 | Ambient Agent Triggers | Phase 2 | Pub/sub event wakes agent from 0 replicas |
| G2 | LLM Gateway / Model Router | Phase 2 | LiteLLM routes 100% of agent LLM calls |
| G3 | Human-in-the-Loop | Phase 2 | HITL pause/resume round-trip passes |
| G4 | Context Compression | Phase 2 | Compression triggers at 80% token threshold |
| G5 | Agent Evaluation Pipeline | Phase 3 | AgentEvalJob passes/fails with score |
| G6 | Multi-Modal Input | Phase 3 | Voice → text, image → description verified |
| G7 | WASM/Spin Stateless Tools | Phase 4 | WASM tool cold-starts <5ms; OPA governs; CLI tool governance (Phase 3) is a separate Step 3.3 |

---

## What EdgeCore Does NOT Do (By Design)

| Out of Scope | Rationale |
|-------------|-----------|
| Hosted LLM models (GPU) | Phase 5 adds BYOA; GPU hosting is vLLM's job |
| End-user chat UI | Operator builds their own; EdgeCore is infrastructure |
| Managed cloud offering | Self-hosted first; operators can run on any cloud |
| LangChain-specific features | Framework-agnostic; all frameworks work equally |

---

*Previous:* [Phase 5 — Scale + File State](./05-phase-5-scale-state.md)  
*Index:* [Implementation Plan README](./README.md)
