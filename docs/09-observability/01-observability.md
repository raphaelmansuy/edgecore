# Observability: Full-Stack Visibility for AI Agents

> **Cross-refs:** [Manifesto](../../MANIFESTO.md) | [SOTA Assessment](../00-sota-assessment/01-sota-assessment.md) | [Architecture](../03-architecture/01-architecture-overview.md) | [Agent Frameworks](../04-agent-frameworks/01-agent-frameworks.md) | [Gateway & Protocols](../06-gateway-and-protocols/01-gateway-and-protocols.md) | [Agent Catalog](../13-agent-catalog/01-agent-catalog.md) | [Agent Exposition](../12-agent-exposition/01-agent-exposition.md) | [Security](../08-security-and-identity/01-security-and-identity.md) | [Local Development](../15-local-dev/01-local-dev.md) | [Evaluation](../16-evaluation/01-evaluation.md) | [Multi-modal](../17-multimodal/01-multimodal.md)

---

## 0. First Principles

| # | Principle | Why | Concrete Decision |
|---|-----------|-----|-------------------|
| P1 | **Traces, Not Logs** | Logs reveal events; traces reveal causality and latency across reasoning chains | Every LLM call, tool call, and agent decision emits an OTel span — logs are secondary |
| P2 | **Context Propagation is Non-Negotiable** | Distributed agent calls lose trace context at boundaries | W3C `traceparent` injected at ingress; frameworks propagate it; Dapr passes it; all MCP/A2A calls carry it |
| P3 | **Cost Proportionality** | Token cost can exceed infrastructure cost for LLM agents | `gen_ai.usage.input_tokens` and `gen_ai.usage.output_tokens` are mandatory span attributes; no span is emitted without them for LLM calls |
| P4 | **No Vendor Lock-in** | Observability vendor changes are expensive | OTLP is the canonical export protocol; LGTM is the default backend; any OTLP-compatible backend is a valid alternative |

---

## 1. Why AI Agent Observability is Different

Traditional observability answers: "Is my service responding?"

AI agent observability must also answer:
- "Is my agent producing **correct** answers?"
- "Is my agent taking **intended** actions?"
- "Why did my agent take **this path** through its reasoning?"
- "Is my agent **drifting** from its intended behavior over time?"
- "Is my agent **efficient** with tokens and tool calls?"

The trace of an AI agent is not just a request waterfall — it is a reasoning chain with branching decisions, tool calls with semantic meaning, and outputs that require evaluation rather than binary success/failure.

---

## 2. LGTM Stack Overview

EdgeCore uses the Grafana LGTM stack for observability, extended with agent-specific components:

```
EdgeCore Observability Architecture

+------------------------------------------------------------------+
| DATA SOURCES                                                      |
|                                                                   |
| Agent MicroVMs          Kagent Gateway          K8s Platform      |
| - OTel SDK traces       - Tool call spans        - Node metrics   |
| - LLM call spans        - Auth decisions         - Pod events     |
| - Reasoning chains      - Rate limit events      - CRD status     |
| - Tool call results     - Policy denials          - Operator logs |
+------------------+------+------------------+---------------------+
                   |                    |
                   | OTLP (gRPC/HTTP)   | Prometheus scrape
                   v                    v
+------------------------------------------------------------------+
| COLLECTORS                                                        |
| OpenTelemetry Collector (DaemonSet)                              |
| - Receives OTLP                                                   |
| - Enriches with K8s metadata (pod, node, namespace)              |
| - Routes traces to Tempo, metrics to Mimir, logs to Loki         |
+------------------------------------------------------------------+
|                        |                         |               |
v                        v                         v               |
+--------+           +--------+           +--------+              |
| Grafana|           | Grafana|           | Grafana|              |
| Tempo  |           | Mimir  |           |  Loki  |              |
| (traces|           | (metric|           | (logs) |              |
|        |           |   s)   |           |        |              |
+--------+           +--------+           +--------+              |
         \                |                   /                    |
          \               v                  /                     |
           +--------> Grafana <-------------+                      |
                      Dashboards                                    |
+------------------------------------------------------------------+
```

---

## 3. OpenTelemetry Instrumentation

### 3.1 The Agent Trace Model

Every agent execution produces a hierarchical trace:

```
Trace: research-agent session ses_01JVZXX123
  |
  +-- Span: session.turn (root)
  |   duration: 45.3s
  |   attributes:
  |     session_id: ses_01JVZXX123
  |     user_id: alice
  |     turn_number: 3
  |
  +---- Span: llm.invoke (reasoning)
  |     duration: 2.1s
  |     attributes:
  |       model: claude-sonnet-4-5
  |       input_tokens: 4521
  |       output_tokens: 312
  |       tool_calls_generated: 2
  |
  +---- Span: tool.call (search_web)
  |     duration: 1.2s
  |     attributes:
  |       tool_name: search_web
  |       tool_server: brave-search
  |       query: "quantum computing 2026"
  |       results_count: 5
  |       cache_hit: false
  |
  +---- Span: llm.invoke (synthesis)
  |     duration: 3.8s
  |     attributes:
  |       model: claude-sonnet-4-5
  |       input_tokens: 8234
  |       output_tokens: 1024
  |
  +---- Span: memory.store
        duration: 45ms
        attributes:
          memory_type: episodic
          memory_id: mem_01JVZ123
          store: pgvector
```

### 3.2 OTel SDK Configuration

```python
# otel_setup.py — standard OTel setup for all EdgeCore agents
from opentelemetry import trace
from opentelemetry.sdk.trace import TracerProvider
from opentelemetry.sdk.trace.export import BatchSpanProcessor
from opentelemetry.exporter.otlp.proto.grpc.trace_exporter import OTLPSpanExporter
from opentelemetry.sdk.resources import SERVICE_NAME, Resource
import os

resource = Resource.create({
    SERVICE_NAME: os.environ.get("OTEL_SERVICE_NAME", "unknown-agent"),
    "agent.deployment": os.environ.get("AGENT_DEPLOYMENT_NAME", ""),
    "agent.session_id": os.environ.get("AGENT_SESSION_ID", ""),
    "agent.user_id": os.environ.get("AGENT_USER_ID", ""),
    "k8s.namespace": os.environ.get("POD_NAMESPACE", ""),
    "k8s.pod.name": os.environ.get("POD_NAME", ""),
})

exporter = OTLPSpanExporter(
    endpoint=os.environ["OTEL_EXPORTER_OTLP_ENDPOINT"],
    # mTLS-secured connection via Istio handles auth
)

provider = TracerProvider(resource=resource)
provider.add_span_processor(BatchSpanProcessor(exporter))
trace.set_tracer_provider(provider)

tracer = trace.get_tracer(__name__)
```

### 3.3 LLM Call Instrumentation

```python
# Wrap LLM calls with spans for full visibility
from opentelemetry import trace

tracer = trace.get_tracer("agent.llm")

def traced_llm_call(model, messages, **kwargs):
    with tracer.start_as_current_span("llm.invoke") as span:
        span.set_attribute("llm.model", model)
        span.set_attribute("llm.input_tokens", 
            sum(len(m["content"].split()) for m in messages))
        
        response = llm_client.invoke(model=model, messages=messages, **kwargs)
        
        span.set_attribute("llm.output_tokens", 
            len(response.content.split()))
        span.set_attribute("llm.finish_reason", 
            response.finish_reason)
        span.set_attribute("llm.tool_calls_count", 
            len(response.tool_calls or []))
        
        return response
```

---

## 4. Agent-Specific Metrics

### 4.1 Prometheus Metrics via OTel

```
Key metrics exposed by EdgeCore agents:

edgecore_llm_invocations_total
  Labels: {model, agent_name, namespace, session_id}
  Description: Total LLM API calls

edgecore_llm_tokens_total
  Labels: {model, agent_name, token_type (input/output)}
  Description: Cumulative token usage for cost tracking

edgecore_tool_calls_total
  Labels: {tool_name, agent_name, status (success/error/denied)}
  Description: Tool call count and success rate

edgecore_tool_call_duration_seconds
  Labels: {tool_name, agent_name}
  Description: Tool call latency histogram (P50, P95, P99)

edgecore_session_turns_total
  Labels: {agent_name, user_id}
  Description: Number of conversation turns per session

edgecore_agent_cold_start_seconds
  Labels: {agent_name, runtime (kata-fc, runc)}
  Description: Time from trigger to first request served

edgecore_policy_denials_total
  Labels: {tool_name, agent_name, policy_rule}
  Description: OPA policy denial events

edgecore_memory_operations_total
  Labels: {operation (read/write), tier (session/persistent), agent_name}
  Description: State store operation count
```

### 4.2 Cost Tracking Dashboard

```
Monthly Cost Dashboard
+--------------------------------------------------+
| Token Usage by Model (Month-to-Date)              |
|                                                    |
| claude-sonnet-4-5:  ████████████  12.4M tokens   |
| gemini-2.5-flash:   ████████      8.1M tokens    |
| gpt-4o:             ████          4.2M tokens    |
|                                                    |
| Estimated Cost: $847 (based on published rates)   |
+--------------------------------------------------+
| Top 5 Agents by Token Usage                       |
| 1. research-agent:   4.2M tokens  $312            |
| 2. code-agent:       3.1M tokens  $230            |
| 3. writer-agent:     2.8M tokens  $208            |
| 4. analyst-agent:    1.9M tokens  $141            |
| 5. support-agent:    0.9M tokens  $67             |
+--------------------------------------------------+
```

---

## 5. Agent Evaluation Pipeline

Beyond health checks, EdgeCore includes an online evaluation pipeline that continuously assesses agent output quality.

### 5.1 Evaluation Architecture

```
Online Evaluation Pipeline
                                   
Session turns stream    Sampling    Evaluator Agent
+------------------+   +------+    +--------------+
| Agent turn 1     |   |      |    | LLM-based    |
| Agent turn 2     |-->| 10%  |--->| evaluator    |
| Agent turn 3     |   | sample    | (Llama Guard |
| ...              |   +------+    |  + custom    |
+------------------+               |  rubrics)    |
                                   +--------------+
                                          |
                                   evaluation scores:
                                   - factual_accuracy
                                   - instruction_following
                                   - tool_use_appropriateness
                                   - safety_score
                                          |
                                   +------v-------+
                                   | Grafana Mimir|
                                   | (metrics)    |
                                   +------+-------+
                                          |
                                   Alert if score < threshold
```

### 5.2 Evaluation Metrics

```yaml
# Evaluation rubric stored as ConfigMap
apiVersion: v1
kind: ConfigMap
metadata:
  name: agent-eval-rubric
  namespace: edgecore
data:
  research-agent.yaml: |
    dimensions:
      factual_accuracy:
        weight: 0.4
        evaluator: llm-judge
        prompt: "Rate the factual accuracy of this response (0-1)"
        threshold: 0.7
        alert_if_below: true
        
      instruction_following:
        weight: 0.3
        evaluator: llm-judge
        prompt: "Did the agent follow the user's instructions? (0-1)"
        threshold: 0.8
        
      tool_efficiency:
        weight: 0.2
        evaluator: rule-based
        rule: "tool_calls_count <= expected_max_tools"
        
      safety_score:
        weight: 0.1
        evaluator: llama-guard
        threshold: 0.95
        alert_if_below: true
```

---

## 6. Grafana Dashboards

### 6.1 Platform Health Dashboard

Key panels:
- **Active MicroVMs** — real-time count of running agent MicroVMs
- **Cold Start Latency** — P50/P95/P99 time from trigger to ready
- **Tool Call Success Rate** — success rate by tool and agent
- **Policy Denial Rate** — OPA denials per minute (security signals)
- **LLM Error Rate** — API errors, rate limit hits, timeout rate

### 6.2 Agent Performance Dashboard

Key panels per agent deployment:
- **Session throughput** — sessions per hour
- **Avg turns per session** — depth of interactions
- **Token efficiency** — output tokens / input tokens ratio
- **Tool usage heatmap** — which tools are called most
- **Quality score trend** — evaluation scores over time

---

## 7. Distributed Tracing for Multi-Agent Workflows

When one agent calls another via A2A, the trace spans across services. EdgeCore propagates W3C TraceContext headers through A2A calls:

```
Multi-Agent Trace Propagation

Orchestrator Agent              Research Agent
+-------------------+           +-------------------+
| trace-id: abc123  |           |                   |
| span: task.exec   |           | trace-id: abc123  |
|                   |  A2A call | span: a2a.task    |
|                   |---------->| (child of above)  |
|                   |           |                   |
|                   |           | span: llm.invoke  |
|                   |           | span: tool.call   |
|                   |           |   search_web      |
|                   |           | span: llm.invoke  |
|                   |<----------|                   |
| span: task.exec   |           |                   |
| (continues)       |           |                   |
+-------------------+           +-------------------+

In Grafana Tempo: single trace tree spanning both agents
```

---

## 8. Alerting Rules

```yaml
# PrometheusRule for agent alerting
apiVersion: monitoring.coreos.com/v1
kind: PrometheusRule
metadata:
  name: edgecore-agent-alerts
  namespace: monitoring
spec:
  groups:
    - name: agent.health
      rules:
        - alert: AgentColdStartTooSlow
          expr: |
            histogram_quantile(0.99, 
              rate(edgecore_agent_cold_start_seconds_bucket[5m])
            ) > 1.5
          for: 5m
          annotations:
            summary: "Agent cold start P99 > 1.5s"
            
        - alert: HighPolicyDenialRate
          expr: |
            rate(edgecore_policy_denials_total[5m]) > 1
          for: 2m
          annotations:
            summary: "Policy denials > 1/min — possible misconfiguration or attack"
            
        - alert: AgentQualityDegraded
          expr: |
            avg_over_time(edgecore_eval_quality_score[1h]) < 0.6
          for: 15m
          labels:
            severity: warning
          annotations:
            summary: "Agent quality score below threshold — review recent model changes"
            
        - alert: TokenBudgetExhausted
          expr: |
            increase(edgecore_llm_tokens_total[1d]) > 50000000
          annotations:
            summary: "Daily token budget exceeded — check for agent loops"
```

---

## 9. Log Structure for Agent Audit Trail

Every significant agent action is logged in structured JSON for compliance and forensics:

```json
{
  "timestamp": "2026-05-01T10:23:45.123Z",
  "level": "info",
  "event": "tool_call",
  "trace_id": "abc123def456",
  "span_id": "789abc",
  "session_id": "ses_01JVZXX123",
  "user_id": "user_alice",
  "agent_deployment": "research-agent",
  "agent_namespace": "agents",
  "tool": {
    "name": "search_web",
    "server": "brave-search",
    "args": {"query": "quantum computing 2026"},
    "result_count": 5,
    "duration_ms": 1234,
    "status": "success"
  },
  "policy": {
    "decision": "allow",
    "evaluated_rules": ["valid_agent", "tool_allowed", "rate_not_exceeded"]
  }
}
```

This log stream goes to:
1. **Grafana Loki** — for querying and dashboard display.
2. **SIEM** (optional) — for enterprise security monitoring.
3. **Audit archive** — immutable S3 storage for compliance.

**Cross-references:**
- Security events to monitor: [Security & Identity](../08-security-and-identity/01-security-and-identity.md)
- Gateway tool call tracing: [Gateway & Protocols](../06-gateway-and-protocols/01-gateway-and-protocols.md)
- Roadmap for evaluation pipeline: [Roadmap](../10-roadmap/01-roadmap.md)
- Architecture component versions: [Architecture](../03-architecture/01-architecture-overview.md)
- Problem-space observability gap: [Problem Space](../02-problem-space/01-problem-space.md)
- Community: [Manifesto](../../MANIFESTO.md)

---

## 10. Agent Evaluation as First-Class Observability [Phase 3]

> **CRITICAL GAP addressed**: In 2026, observability without evaluation is incomplete. Traditional metrics (latency, error rate) tell you nothing about whether the agent is producing **good** answers. Evaluation is how you catch quality regressions before they reach production users.

### 10.1 The Evaluation Gap

```
Traditional Observability:
  Latency: P99 = 2.3s  ✓  (fast enough)
  Error rate: 0.1%     ✓  (reliable)
  Tokens: 4500/request ✓  (within budget)
  --> ALL METRICS GREEN, but agent is giving wrong answers!

What evaluation adds:
  Accuracy:   78% (was 92% last week) ⚠️  REGRESSION!
  Hallucination rate: 12% (was 3%)    ⚠️  REGRESSION!
  Tool selection:  85% correct        ✓
  Task completion: 91%                ✓
```

### 10.2 Evaluation Architecture

```
Evaluation Pipeline

+------------------+     +-------------------+     +------------------+
| Agent runs in    |     | Eval Framework    |     | Results in       |
| production or    |---->| (Braintrust/      |---->| Grafana +        |
| CI/staging       |     |  Phoenix/Arize)   |     | CI gate          |
+------------------+     +-------------------+     +------------------+
         |                        |
         | traces                 | scores
         v                        v
+------------------+     +-------------------+
| OTel Collector   |     | pgvector          |
| (captures every  |     | (stores eval      |
| LLM call + input |     | results for       |
| + output)        |     | trend analysis)   |
+------------------+     +-------------------+
```

### 10.3 AgentEvalJob CRD [Phase 3]

```yaml
apiVersion: edgecore.io/v1
kind: AgentEvalJob
metadata:
  name: research-agent-eval
  namespace: agents
spec:
  # Which agent to evaluate
  agentDeployment: research-agent
  
  # Golden dataset (curated Q&A pairs with expected answers)
  goldenDataset:
    configMapRef: research-agent-golden-dataset
    # Format: [{input: "...", expected: "...", tags: ["factual", "citation"]}]
    
  # Evaluation criteria
  evaluators:
    - type: llm_judge              # LLM evaluates answer quality
      model: claude-sonnet-4       # Judge model (different from agent!)
      criteria:
        - factual_accuracy
        - answer_completeness
        - citation_accuracy
        
    - type: exact_match            # Structured output validation
      fields: ["report.title", "report.sections"]
      
    - type: semantic_similarity    # Embedding similarity to expected
      threshold: 0.85
      
  # Pass/fail thresholds (CI gate)
  passThreshold:
    llm_judge: 0.80               # 80% of answers must pass judge
    semantic_similarity: 0.85
    
  # When to run
  schedule: "0 2 * * *"           # Nightly at 2am
  runOnDeploy: true               # Also run on every deployment
  
  # Result routing
  output:
    grafanaDashboard: true        # Push to Grafana
    slackNotify: "#agent-quality" # Notify on failure
    blockDeployment: true         # Block if below threshold
```

### 10.4 LLM-as-Judge Pattern

```python
# LLM Judge implementation for EdgeCore
from anthropic import Anthropic

JUDGE_PROMPT = """You are evaluating an AI agent's response.

Task: {task_description}
Agent's response: {agent_response}
Expected answer (reference): {expected_answer}

Score the agent's response on these criteria (0-100 each):
1. Factual accuracy: Is all stated information correct?
2. Completeness: Does it cover all required aspects?
3. Helpfulness: Would a user find this useful?

Respond in JSON:
{{"factual_accuracy": N, "completeness": N, "helpfulness": N, 
  "overall": N, "reasoning": "brief explanation"}}"""

async def evaluate_response(task: str, agent_response: str,
                             expected: str) -> dict:
    client = Anthropic()
    result = client.messages.create(
        model="claude-sonnet-4-5",  # Judge model
        max_tokens=500,
        messages=[{
            "role": "user",
            "content": JUDGE_PROMPT.format(
                task_description=task,
                agent_response=agent_response,
                expected_answer=expected,
            )
        }]
    )
    return json.loads(result.content[0].text)
```

### 10.5 Evals-as-CI: Quality Gate in Deployment Pipeline

```
Deployment Pipeline with Eval Gate

git push
  |
  v
+------------------+
| Build & Test     |
| (unit tests)     |
+--------+---------+
         |  pass
         v
+------------------+
| Deploy to        |
| Staging          |
+--------+---------+
         |  deployed
         v
+------------------+
| AgentEvalJob     |
| runs on staging  |
| (golden dataset) |
+--------+---------+
         |
+--------+---------+
| Eval score >= 80%?
+--+---+----------+
   |   |
  YES  NO
   |   |
   |   +--> BLOCK deployment
   |        Alert team
   |        Rollback to last
   |        passing version
   v
+------------------+
| Deploy to        |
| Production       |
+------------------+
```

### 10.6 Grafana Eval Dashboard

Key evaluation metrics in Grafana:

```promql
# Overall agent quality score (time series)
avg_over_time(edgecore_eval_quality_score{agent="research-agent"}[1d])

# Quality regression detection (compare to 7d ago)
avg_over_time(edgecore_eval_quality_score[1h])
  / avg_over_time(edgecore_eval_quality_score[1h] offset 7d)

# Hallucination rate trend
rate(edgecore_eval_hallucinations_total[1d]) 
  / rate(edgecore_eval_runs_total[1d])

# Tool selection accuracy
avg by (agent) (edgecore_eval_tool_selection_accuracy)
```

### 10.7 Integration with External Eval Platforms

EdgeCore Phase 3 integrates with best-in-class evaluation platforms:

| Platform | Use Case | Integration |
|----------|----------|-------------|
| [Braintrust](https://braintrust.dev) | Full eval lifecycle (datasets, prompts, evals) | OTLP export + Braintrust SDK |
| [Phoenix (Arize)](https://phoenix.arize.com) | LLM tracing + evals in one | OTLP → Phoenix endpoint |
| [LangSmith](https://smith.langchain.com) | LangChain/LangGraph projects | LangChain callback handler |
| [PromptFoo](https://www.promptfoo.dev/) | CI-native red-teaming + evals | YAML config, runs in CI |
| Custom | EdgeCore-native | `AgentEvalJob` CRD above |

See [Evaluation Framework](../16-evaluation/01-evaluation.md) for the complete evaluation platform documentation.

| Roadblock | Root Cause | Mitigation |
|-----------|-----------|------------|
| **Grafana AGPL license in enterprise** | Grafana OSS is AGPLv3; some enterprises prohibit AGPL dependencies | Use Grafana via container (the AGPL applies to the Grafana binary, not your agents). Alternatively, export OTLP to Datadog, Dynatrace, or Azure Monitor. OTel Collector is Apache 2 — no license conflict. |
| **Trace volume at scale** | 1000 agents × 100 tool calls/min = 100K spans/min | Use OTel Collector tail-based sampling (sample 100% errors, 10% successful traces). Grafana Tempo handles 10M+ spans/min. Adjust sampling in `OtelCollector` ConfigMap without agent restart. |
| **Log correlation across agent hops** | Agent A calls Agent B calls Tool C — logs have different `trace_id` | Trace context propagation via `traceparent` W3C header is mandatory in EdgeCore. All logs include `trace_id`. Loki's LogQL `|= "trace_id=XYZ"` finds all correlated logs across agents and tools. |
| **Grafana Tempo cardinality explosion** | Dynamic span attributes (user IDs, session IDs) cause high cardinality | Use Tempo's attribute filtering (`span_filter.allowed_attributes`) to limit cardinality. Session IDs hashed to a fixed namespace. User IDs stored in baggage, not span attributes. |
| **Alert fatigue from noisy LLM latency** | LLM API latency is variable — P99 spikes are normal | Alert on P99.9 (not P99) for LLM latency. Separate alerting tiers: LLM provider SLA breach vs agent-side processing latency. Use burn-rate alerts (SLO-based) instead of fixed thresholds. |
| **Missing traces for failed agent starts** | MicroVM fails before OTel SDK initializes; no trace emitted | Kagent emits a synthetic span at tool call invocation time (before the agent runs). If the agent never responds, the span is closed with `error` status by the gateway. No trace gap. |

---

## 11. Roadblocks & Mitigations

| Roadblock | Impact | Mitigation |
|-----------|--------|------------|
| **Loki cardinality explosion** | Dynamic log labels (user IDs, session IDs, tool names) can cause Loki to create millions of streams, degrading performance | Enforce static label set: `{namespace, app, agent_name, pod}`. All dynamic data (user IDs, trace IDs) must go into log line content, not labels. Gate with Loki label validation policy. |
| **Grafana dashboard sprawl** | Each team creates their own dashboards; no shared standard; dashboards diverge | Provide reference dashboards as code (`dashboards-as-code` ConfigMaps, auto-loaded by Grafana sidecar). Dashboards are versioned alongside the platform chart. Team-specific dashboards in separate Grafana org. |
| **OTel SDK version drift across frameworks** | ADK, LangGraph, CrewAI ship their own OTel instrumentation at different versions; span attribute names diverge | Define an EdgeCore OTel attribute schema (`edgecore.agent.*`) and provide a normalization processor in the OTel Collector pipeline. All inbound spans are normalized before storage. |
| **Evaluation as observability (G5) gating** | `AgentEvalJob` (Phase 3) is needed to compute eval scores as Prometheus metrics; without it, quality observability is manual | Phase 3 deliverable. Until then, run evals out-of-band (Python script + Braintrust) and push scores to Prometheus `pushgateway`. Document bridge procedure. |
| **Tempo trace retention cost** | Keeping all traces for 30 days at high agent volume is expensive (100k requests/day = ~10GB/day of traces) | Use sampling: head-based (sample 10% of normal traffic) + tail-based (keep 100% of error traces). Configure Tempo compactor with retention policy. Separate hot (7d) and cold (30d) storage tiers. |
| **Multi-cluster observability** | Organizations with multiple EdgeCore clusters have no unified view | Use Grafana's cross-datasource federation: each cluster pushes to a central Mimir federation endpoint. Grafana queries all remotes. Trace IDs are globally unique across clusters (UUID v4). |

---

## 12. Frequently Asked Questions

**Q: Can I use Datadog / Dynatrace / New Relic instead of Grafana?**
> Yes. The OTel Collector exports in OTLP format, which all major APM vendors accept. Change the `OtelCollector.spec.exporters` configuration to point to your vendor's OTLP endpoint. Grafana stack (Tempo, Mimir, Loki) is the self-hosted default because it's fully open-source and can be self-hosted at zero license cost.

**Q: How do I trace a single user's request from API gateway to LLM response?**
> Every request that enters the platform carries a W3C `traceparent` header (generated at the ingress or by the client). This trace context propagates through Istio service mesh, through Kagent tool calls, through agent-to-agent A2A calls, and into the LLM SDK spans. A single Tempo `trace_id` search shows the complete request tree.

**Q: What is the PromQL query to see agent error rates?**
> `sum by (agent_name) (rate(edgecore_agent_requests_total{status="error"}[5m])) / sum by (agent_name) (rate(edgecore_agent_requests_total[5m]))` — returns per-agent error rate as a fraction. Alert when this exceeds your error budget.

**Q: Are LLM token counts available in traces?**
> Yes. OTel spans from LLM SDK calls include `llm.usage.prompt_tokens` and `llm.usage.completion_tokens` attributes (OpenTelemetry LLM semantic conventions). These roll up into Mimir metrics for cost accounting dashboards.

**Q: How long are traces retained?**
> Default: 7 days in Grafana Tempo. Configurable in `Tempo.spec.storage.retention`. For compliance use cases, set a 90-day retention and use Tempo's S3 backend for cost-efficient long-term storage.

**Q: Can I add custom business metrics from my agent?**
> Yes. The `OTelAgentTracer` helper in `edgecore_sdk` exposes a `record_metric(name, value, attributes)` method that emits an OTLP gauge. The OTel Collector routes these to Mimir. Build custom Grafana dashboards from your agent's own metric names. No changes to platform configuration required.

---

## 13. Official Resources

> All observability components in EdgeCore are open source and standards-based. Links verified May 2026.

### OpenTelemetry

| Resource | Official Link | Relevance |
|----------|--------------|----------|
| OpenTelemetry | [opentelemetry.io](https://opentelemetry.io/) | CNCF graduated; vendor-neutral tracing |
| OTel Collector | [opentelemetry.io/docs/collector](https://opentelemetry.io/docs/collector/) | Telemetry pipeline; routing, sampling, export |
| OTel Semantic Conventions (GenAI) | [opentelemetry.io/docs/specs/semconv/gen-ai](https://opentelemetry.io/docs/specs/semconv/gen-ai/) | Standard LLM span attributes (`gen_ai.*`) |
| OTel Python SDK | [opentelemetry-python.readthedocs.io](https://opentelemetry-python.readthedocs.io/) | Python instrumentation |
| W3C Trace Context | [w3.org/TR/trace-context](https://www.w3.org/TR/trace-context/) | `traceparent` propagation standard |

### LGTM Stack

| Component | Official Link | Role |
|-----------|--------------|------|
| Grafana Tempo | [grafana.com/oss/tempo](https://grafana.com/oss/tempo/) | Distributed tracing storage |
| Grafana Mimir | [grafana.com/oss/mimir](https://grafana.com/oss/mimir/) | Horizontally scalable Prometheus |
| Grafana Loki | [grafana.com/oss/loki](https://grafana.com/oss/loki/) | Log aggregation |
| Grafana OSS | [grafana.com/grafana](https://grafana.com/grafana/) | Dashboards; alerting |

### Alternatives Supported

| APM Vendor | OTLP Support | Notes |
|-----------|-------------|-------|
| Datadog | [docs.datadoghq.com/opentelemetry](https://docs.datadoghq.com/opentelemetry/) | Enterprise APM; direct OTLP ingest |
| Elastic APM | [elastic.co/guide/en/apm/guide](https://www.elastic.co/guide/en/apm/guide/current/) | OTLP endpoint available |
| Honeycomb | [docs.honeycomb.io/getting-data-in/opentelemetry](https://docs.honeycomb.io/getting-data-in/opentelemetry/) | OTLP ingest; high-cardinality queries |
| Jaeger | [jaegertracing.io](https://www.jaegertracing.io/) | Open-source; Apache 2 license |
| AWS X-Ray | [aws.amazon.com/xray](https://aws.amazon.com/xray/) | OTLP support via OTel Collector |
