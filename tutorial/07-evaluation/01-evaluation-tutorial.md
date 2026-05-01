# Tutorial 7 — Evaluation and Quality Gates

> **Cross-refs:** [Tutorial Index](../README.md) | [Tutorial 2 — First Agent](../02-first-agent/01-deploy-your-first-agent.md) | [Tutorial 4 — Operations](../04-operations/01-observe-debug-and-iterate.md) | [Evaluation Framework](../../docs/16-evaluation/01-evaluation.md) | [Observability](../../docs/09-observability/01-observability.md) | [Agent Catalog](../../docs/13-agent-catalog/01-agent-catalog.md)

---

## 1. WHY: "It Works" Is Not a Quality Guarantee

A pod with `status: Running` proves the agent process is alive. It does not prove:
- The agent's answers are accurate
- The agent selects the right tools
- The agent's output quality has not regressed since last week
- The agent handles edge cases correctly

Without evaluation, quality is invisible. You discover regressions when users complain, not before deployment. You upgrade a model and silently break 20% of responses. You fix one prompt and break ten others.

**Evaluation is observability for quality** — the same way tracing is observability for behavior.

```
Observability Dimensions

What OTel gives you:            What evals give you:
+-----------------------+       +-----------------------+
| TRACES:               |       | QUALITY:              |
| What did agent DO?    |       | HOW GOOD was output?  |
| Latency of each step  |       | Accuracy vs golden    |
| Tool calls made       |       | Hallucination rate    |
| Token consumption     |       | Task success rate     |
+-----------------------+       | Regression detection  |
| METRICS:              |       +-----------------------+
| Is it RELIABLE?       |
| Error rate, p99 lat   |       Both are required.
+-----------------------+       Neither replaces the other.
```

The goal of this tutorial: turn `hello-agent` from "it runs" to "it runs and we know it's working correctly, with a quality gate that blocks deployments if quality regresses."

---

## 2. Key Concepts (Plain English)

### AgentEvalJob

An `AgentEvalJob` is a Kubernetes object that describes an automated test for an agent. You specify: what inputs to send, what outputs to expect, and what score constitutes "pass". The platform runs it and records the result in the catalog.

### Golden dataset

A **golden dataset** is a curated list of test cases: each case has an input (a prompt or request) and the expected output (the correct answer). Think of it as a test fixture for your agent's behavior.

### LLM-as-judge

For answers that are semantically correct but may not be literally identical to the expected output, you use an **LLM-as-judge**: a second LLM reads the agent's response and the expected answer, then scores the response on accuracy, relevance, and helpfulness. This is the standard for evaluating conversational and generative tasks.

### passThresholds

A `passThreshold` is a minimum score below which a deployment is blocked. `accuracy >= 0.95` means the eval job fails (and the deployment is rejected) if the agent is wrong more than 5% of the time.

### Health score

The catalog's `healthScore` is a composite:
```
score = (eval × 0.4) + (error_rate × 0.3) + (latency × 0.2) + (cost × 0.1)
```
Evaluations feed directly into this score. Better evals = higher health score = higher confidence in the agent.

---

## 3. Prerequisites

You should have completed:
- [Tutorial 2 — Deploy Your First Agent](../02-first-agent/01-deploy-your-first-agent.md)

Verify `hello-agent` is running:

```bash
kubectl get agentdeployment hello-agent -n dev
kubectl get pod -n dev -l app.kubernetes.io/name=hello-agent
```

---

## 4. The AgentEvalJob CRD

`AgentEvalJob` is the control plane primitive for evaluation. It defines:
- **What** to evaluate: which agent, which golden dataset
- **How** to evaluate: which evaluators (LLM judge, semantic similarity, exact match)
- **Pass/fail**: thresholds that gate promotion

```
AgentEvalJob Lifecycle

                 apply
          +-----------------+
          | AgentEvalJob    |
          | CRD             |
          +-----------------+
                  |
                  | operator creates
                  v
          +-----------------+         +------------------+
          | Eval runner pod |-------> | Agent under test |
          | runs test cases |         | (hello-agent)    |
          +-----------------+         +------------------+
                  |
                  | judge evaluates
                  v
          +-----------------+
          | Results written |
          | to status CRD   |
          | + Grafana metric|
          +-----------------+
                  |
                  |  pass threshold?
             +---------+
             |         |
            YES        NO
             |         |
             v         v
       status:    status:
       Passed     Failed
       (promote)  (block)
```

---

## 5. Create a Golden Dataset

A golden dataset is the ground truth for evaluation. Each entry has an input and an expected output (or evaluation criteria).

Create a ConfigMap with a simple golden dataset for `hello-agent`:

```bash
kubectl apply -f - <<'EOF'
apiVersion: v1
kind: ConfigMap
metadata:
  name: hello-agent-golden-dataset
  namespace: dev
data:
  golden.jsonl: |
    {"id":"health-check-001","input":{"path":"/health"},"expected":{"status":"ok"},"tags":["health","smoke"],"difficulty":"easy"}
    {"id":"ready-check-001","input":{"path":"/health/ready"},"expected":{"status":"ok"},"tags":["health","smoke"],"difficulty":"easy"}
    {"id":"agent-name-001","input":{"path":"/health"},"expected_fields":["agent","otelEnabled"],"tags":["contract"],"difficulty":"easy"}
EOF
```

Why a simple dataset first:
- It validates the eval infrastructure end-to-end before writing complex cases
- Smoke tests run fast and catch the most common regression: the agent's HTTP contract broke

---

## 6. Run the Smoke Evaluation

Apply the pre-existing smoke eval job:

```bash
kubectl apply -f operator/config/samples/agentevaljob_hello_smoke.yaml
```

Watch the job run:

```bash
kubectl get agentevaljob hello-agent-smoke -n dev -w
```

Wait for it to complete (usually under 30 seconds for the smoke test), then inspect:

```bash
kubectl get agentevaljob hello-agent-smoke -n dev -o yaml
```

Focus on the `status` section:

```yaml
status:
  phase: Passed           # or: Running, Failed, Error
  score: 0.92             # 0.0 - 1.0, higher is better
  passedCases: 3
  failedCases: 0
  totalCases: 3
  completedAt: "2026-05-01T12:34:56Z"
```

---

## 7. Create a Quality-Gated Evaluation

Now create a full evaluation job with a pass/fail threshold that would block a CI deploy:

```bash
kubectl apply -f - <<'EOF'
apiVersion: edgecore.io/v1
kind: AgentEvalJob
metadata:
  name: hello-agent-quality-gate
  namespace: dev
  annotations:
    edgecore.io/eval-version: "1.0"
    edgecore.io/ci-blocking: "true"
spec:
  agentDeployment: hello-agent

  goldenDataset:
    configMapRef: hello-agent-golden-dataset

  evaluators:
    - name: contract_check
      type: exact_match
      fields:
        - "$.status"

    - name: field_presence
      type: exact_match
      fields:
        - "$.agent"

  passThresholds:
    overallScore: 0.80           # 80% of cases must pass
    evaluatorThresholds:
      contract_check: 1.0        # ALL contract checks must pass
      field_presence: 0.9        # 90% field presence required

  retentionPolicy: keep-on-failure
EOF
```

Watch the evaluation:

```bash
kubectl get agentevaljob hello-agent-quality-gate -n dev -w
```

Inspect the result:

```bash
kubectl get agentevaljob hello-agent-quality-gate -n dev -o yaml | grep -A 20 "status:"
```

---

## 8. Understand the Health Score

The `AgentCatalogEntry` maintains a composite `healthScore` that combines:
- Eval score (40%)
- Error rate (30%)
- Latency (20%)
- Cost efficiency (10%)

```
Health Score Formula

healthScore = (evalScore × 0.40)
            + ((1 - errorRate) × 0.30)
            + (latencyScore × 0.20)
            + (costScore × 0.10)

Where:
  evalScore    = last AgentEvalJob.status.score
  errorRate    = 5xx responses / total responses (from Prometheus)
  latencyScore = 1.0 if p99 < SLO, linearly decreasing above SLO
  costScore    = 1.0 if monthly spend < budget, 0 if over budget
```

View the current health score:

```bash
kubectl get agentcatalogentry hello-agent -n dev -o jsonpath='{.status.healthScore}'
```

View the full catalog entry with all quality signals:

```bash
kubectl get agentcatalogentry hello-agent -n dev -o yaml
```

---

## 9. LLM-as-Judge Evaluation

For semantic quality — "is this answer correct?" — you need an LLM judge. Create a judge-based eval job:

```bash
kubectl apply -f - <<'EOF'
apiVersion: edgecore.io/v1
kind: AgentEvalJob
metadata:
  name: hello-agent-llm-judge
  namespace: dev
spec:
  agentDeployment: hello-agent

  goldenDataset:
    configMapRef: hello-agent-golden-dataset

  evalMode: llm-judge

  evaluators:
    - name: quality_judge
      type: llm_judge
      model: claude-haiku-4          # faster, cheaper judge model
      criteria:
        response_correctness:
          weight: 0.6
        response_completeness:
          weight: 0.4

  passThresholds:
    overallScore: 0.75               # LLM judge scores are softer

  sampling:
    rate: 1.0                        # evaluate all cases in golden set
    maxCasesPerRun: 50               # cap for cost control
EOF
```

Why use a different model for the judge:
- The judge must be **independent** from the agent model
- Using the same model creates circular bias
- Haiku/Flash is faster and cheaper for judge tasks; reserve Sonnet for the agent

---

## 10. Set Up Continuous Evaluation in CI

The most valuable use of `AgentEvalJob` is as a CI gate. Every time agent code or prompts change, run the eval job automatically.

Here is a GitHub Actions equivalent pattern using the Kubernetes API:

```bash
# scripts/run-eval-gate.sh
#!/usr/bin/env bash
set -euo pipefail

AGENT_NAME=${1:-hello-agent}
NAMESPACE=${2:-dev}
EVAL_JOB_NAME="${AGENT_NAME}-ci-$(date +%s)"

# Create a timestamped eval job
kubectl apply -f - <<EOF
apiVersion: edgecore.io/v1
kind: AgentEvalJob
metadata:
  name: ${EVAL_JOB_NAME}
  namespace: ${NAMESPACE}
  labels:
    edgecore.io/ci-run: "true"
    edgecore.io/git-sha: "${GIT_SHA:-unknown}"
spec:
  agentDeployment: ${AGENT_NAME}
  goldenDataset:
    configMapRef: hello-agent-golden-dataset
  evaluators:
    - name: smoke
      type: exact_match
      fields: ["$.status"]
  passThresholds:
    overallScore: 0.80
EOF

# Poll for completion
echo "Waiting for eval job ${EVAL_JOB_NAME} to complete..."
for i in $(seq 1 60); do
  PHASE=$(kubectl get agentevaljob ${EVAL_JOB_NAME} -n ${NAMESPACE} \
    -o jsonpath='{.status.phase}' 2>/dev/null || echo "Unknown")

  echo "  [${i}/60] phase=${PHASE}"

  case "${PHASE}" in
    Passed)
      SCORE=$(kubectl get agentevaljob ${EVAL_JOB_NAME} -n ${NAMESPACE} \
        -o jsonpath='{.status.score}')
      echo "PASS: eval score=${SCORE}"
      exit 0
      ;;
    Failed)
      echo "FAIL: eval did not meet quality threshold"
      kubectl get agentevaljob ${EVAL_JOB_NAME} -n ${NAMESPACE} -o yaml
      exit 1
      ;;
    Error)
      echo "ERROR: eval job encountered an error"
      kubectl describe agentevaljob ${EVAL_JOB_NAME} -n ${NAMESPACE}
      exit 1
      ;;
  esac

  sleep 5
done

echo "TIMEOUT: eval job did not complete in 5 minutes"
exit 1
```

Usage:

```bash
chmod +x scripts/run-eval-gate.sh
./scripts/run-eval-gate.sh hello-agent dev
```

---

## 11. View Eval Results in Grafana

If you have the LGTM stack running, eval results are automatically exported as Prometheus metrics:

```
edgecore_agent_eval_score{agent="hello-agent", eval_job="...", namespace="dev"} 0.92
edgecore_agent_eval_cases_passed{...} 3
edgecore_agent_eval_cases_failed{...} 0
edgecore_agent_health_score{agent="hello-agent", namespace="dev"} 0.87
```

For local development, check metrics directly:

```bash
# Port-forward the operator metrics endpoint
kubectl port-forward -n edgecore-system svc/edgecore-operator-metrics 18090:8080

# Check eval metrics
curl -s http://127.0.0.1:18090/metrics | grep edgecore_agent_eval
```

---

## 12. The Eval-to-Catalog Loop

```
Eval Job completes
       |
       v
AgentEvalJob.status.score updated
       |
       v
Operator reads eval score
       |
       v
AgentCatalogEntry.status.healthScore updated
       |
       v
Discovery queries filter by healthScore
(only healthy agents are returned to orchestrators)
       |
       v
Low-health agents trigger PagerDuty/Slack alert
```

This loop closes the feedback cycle:
- Bad eval → bad health score → orchestrators avoid the agent → alert fires
- Good eval → high health score → orchestrators prefer this agent → no alert

Without this loop, you would only discover quality issues from user complaints.

---

## FAQ

**Q: Why do I need a golden dataset? Can I just run live traffic?**  
Live traffic alone is insufficient for regression detection. You need a stable reference set of known inputs and expected outputs to catch regressions deterministically. Use a golden dataset for regression testing and live traffic sampling for distribution drift detection.

**Q: My agent is non-deterministic. The same input gives different outputs. How do I eval that?**  
Use `type: llm_judge` instead of `type: exact_match`. The LLM judge evaluates semantic quality and correctness, not string equality. Set a quality threshold instead of an exact match threshold.

**Q: The eval job says "Passed" but I can see a regression in Grafana. What happened?**  
The golden dataset may not cover the regression case. Add the failing case to the golden dataset, re-run. Over time, the golden dataset should grow to cover the known failure modes.

**Q: How expensive is LLM-as-judge evaluation?**  
For a golden dataset of 50 cases with a Haiku judge, expect ~$0.05-0.10 per eval run. Use `sampling.maxCasesPerRun` to cap costs. Run full evals on merge to main; run smoke-only evals on every PR.

**Q: What should I do next?**  
Continue with [Scale, State, and Persistence](../08-scale-state/01-scale-state-tutorial.md) or [Advanced Security and Delegation](../09-security/01-advanced-security-tutorial.md).

---

## 13. Real Eval: Running Pytest Against the Invoice Classifier

The CRD-based `AgentEvalJob` is how EdgeCore evaluates agents in production. For local development, you can also run **pytest-based integration tests** directly against your agent — before deploying to Kubernetes.

The `examples/invoice-classifier/` agent already has a full test suite. Let's walk through what it covers and how to extend it.

### Running the Full Test Suite

```bash
cd examples/invoice-classifier
export OLLAMA_BASE_URL=http://localhost:11434/v1

# Unit tests (fast, no Ollama required)
python3 -m pytest test_agent.py -v -m "not integration" -p no:sugar

# Integration tests (slow, requires Ollama + gemma4:latest)
python3 -m pytest test_agent.py -v -m integration -p no:sugar

# All tests
python3 -m pytest test_agent.py -v -p no:sugar
```

### What the Tests Verify

```python
# test_agent.py (excerpt — examples/invoice-classifier/test_agent.py)

# Unit test: structured schema is always returned correctly
@pytest.mark.asyncio
async def test_agent_with_test_model():
    """PydanticAI TestModel — instant, no LLM calls"""
    with agent.override(model=TestModel(custom_output_args={
        "vendor_name": "AWS",
        "category": "software",
        "total_amount": 629.70,
        "line_items": [],
        "anomalies": [],
        "confidence": 0.95,
        "summary": "AWS cloud services invoice",
    })):
        result = await invoice_agent.run("test invoice", deps=ctx)
        assert result.output.vendor_name == "AWS"
        assert result.output.total_amount == 629.70
        assert result.output.confidence >= 0.9

# Integration test: real gemma4 extracts the correct vendor and amount
@pytest.mark.asyncio
@pytest.mark.integration
async def test_classify_aws_invoice_live():
    """Sends a real invoice to gemma4:latest — validates structured extraction"""
    ctx = InvoiceContext(known_vendors=["AWS", "Amazon Web Services"])
    invoice = """
    Invoice #INV-2024-042
    Amazon Web Services
    EC2 Compute: $432.00
    S3 Storage:   $11.50
    RDS:         $186.20
    Total:       $629.70
    """
    result = await classify_invoice(invoice, ctx)
    assert "aws" in result.vendor_name.lower() or "amazon" in result.vendor_name.lower()
    assert abs(result.total_amount - 629.70) < 1.0  # allow minor extraction variance
    assert result.confidence >= 0.7

# Integration test: unknown vendor triggers anomaly detection
@pytest.mark.asyncio
@pytest.mark.integration
async def test_classify_unknown_vendor_flags_anomaly():
    ctx = InvoiceContext(known_vendors=["AWS", "GitHub"])
    invoice = "Invoice\nVendor: ShadySupplies Inc.\nTotal: $10,000.00"
    result = await classify_invoice(invoice, ctx)
    assert len(result.anomalies) > 0  # must flag the unknown vendor
```

**Test strategy:**
- `TestModel` tests are always fast and run in CI on every commit
- `@pytest.mark.integration` tests are run nightly or on release branch merges
- The `custom_output_args` dict is a fake structured output — it skips the real LLM call entirely

### Adding New Eval Cases to the Golden Dataset

As you discover edge cases (unusual vendor names, multi-currency invoices, invoices with no totals), add them to `test_agent.py` as integration tests. This is your **living golden dataset**:

```python
@pytest.mark.asyncio
@pytest.mark.integration
async def test_classify_multi_currency_invoice():
    """Regression: agent must not fail on EUR-denominated invoices"""
    ctx = InvoiceContext(known_vendors=["SAP SE"])
    invoice = """
    Rechnung #RE-2024-9901
    SAP SE, Walldorf, Germany
    SAP S/4HANA Cloud: €12,500.00
    Support Services: €2,500.00
    Total: €15,000.00
    """
    result = await classify_invoice(invoice, ctx)
    assert result.vendor_name != ""        # must extract something
    assert result.total_amount > 0         # must extract a number
    # The model may return EUR value in any form — just check it's >0
```

### Connecting Pytest Results to AgentEvalJob

Once your pytest tests are stable, map them to an `AgentEvalJob` golden dataset so EdgeCore's eval loop can run them automatically on deploy:

```yaml
# deploy.yaml — evalOnDeploy section (examples/invoice-classifier/deploy.yaml)
spec:
  agentSpec:
    evalOnDeploy:
      enabled: true
      goldenDataset:
        - input: |
            Invoice #INV-2024-042
            Amazon Web Services
            EC2 Compute: $432.00
            Total: $432.00
          expectedFields:
            vendor_name: "AWS"
            category: "software"
            confidence_min: 0.7
      qualityGate:
        minScore: 0.8          # below 0.8 → deploy is blocked
```

> **The development workflow:** Write pytest integration tests locally, verify they pass with `pytest -m integration`, then mirror the key cases into the `evalOnDeploy.goldenDataset` so the platform enforces the same bar every time the image is pushed.

### Eval Results in the Terminal

You can check eval results with kubectl after deploying:

```bash
kubectl get agentevaljob -n default -l agent=invoice-classifier
# NAME                            STATUS   SCORE   CASES
# invoice-classifier-deploy-001   Passed   0.92    12/13

kubectl describe agentevaljob invoice-classifier-deploy-001 -n default
# Status:
#   phase: Passed
#   score: 0.923
#   passedCases: 12
#   failedCases: 1
#   failedCaseDetails:
#     - input: "Invoice..."
#       reason: "confidence 0.61 below threshold 0.70"
```
