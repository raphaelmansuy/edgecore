# Tutorial 8 — Scale, State, and Persistence

> **Cross-refs:** [Tutorial Index](../README.md) | [Tutorial 4 — Operations](../04-operations/01-observe-debug-and-iterate.md) | [Memory & State](../../docs/07-memory-and-state/01-memory-and-state.md) | [Compute Plane](../../docs/05-compute-plane/01-compute-plane.md)

---

## 1. WHY: State and Scale Are the Production Reality

The tutorials so far created an agent that runs and responds. A production agent must also:

- **Survive restarts**: conversation history, learned context, and partial work must not vanish when a pod is evicted
- **Sleep between tasks**: an idle agent should cost nothing — zero replicas, zero compute
- **Wake instantly**: a human waiting for a chat response cannot wait 30 seconds for a container to boot
- **Handle concurrency**: 100 simultaneous users cannot all wait for the same single-replica agent
- **Resume long tasks**: a coding agent mid-task cannot restart from scratch if the node is replaced

These are not advanced features. They are the minimum viable requirements for an agent that humans will actually use.

```
The State and Scale Problem

Without state management:
  User: "Remember what I told you yesterday about project X"
  Agent: "I have no memory of our previous conversations" <-- WRONG

Without scale-to-zero:
  3am: Agent is idle
  Cost: same as 3pm peak traffic <-- WASTED

Without fast cold start:
  User sends first message
  Wait 30 seconds <-- ABANDONED
  Agent: "Hello! How can I help?" (user left)

Without resumability:
  Agent running 2-hour coding task
  Node gets drained (normal K8s event)
  Agent restarts from scratch <-- 2 hours of work LOST
```

---

## 2. Key Concepts (Plain English)

### Dapr (Distributed Application Runtime)

Dapr is a sidecar that runs alongside every agent container. It provides a standard API for state storage — your agent calls `http://localhost:3500/v1.0/state/sessions/mykey` and Dapr handles the actual storage backend (in-memory Redis for dev, PostgreSQL for production). Your agent code never needs to change when you switch backends.

### Scale-to-zero and KEDA

**Scale-to-zero** means reducing replicas to 0 when nobody is using the agent (saving compute costs). **KEDA** (Kubernetes Event-Driven Autoscaler) watches a queue or metric and automatically scales back up when requests arrive. Think of it as a thermostat — it turns the agent on when needed and off when idle.

### Cold start vs warm start

A **cold start** is when a pod must be created from scratch (pull image, initialize, connect to backends). This takes 5-30 seconds. A **warm start** is when a pod is already running and ready to serve — milliseconds. EdgeCore's pre-warm pool keeps a small number of ready pods to serve the first request instantly.

### Checkpoint and resume

A **checkpoint** is a snapshot of an agent's mid-task state (which step it's on, what it has done, what it was about to do). If the pod is killed, the new pod loads the checkpoint and continues from where it stopped rather than starting over.

### Context compression

Conversation history grows with every turn. An LLM has a limited **context window** (usually 100K-200K tokens). When history reaches 80% of the limit, the context compressor summarizes the oldest turns into a compact form. The agent keeps full recent history and a compressed summary of the rest.

---

## 3. Prerequisites

You should have completed:
- [Tutorial 2 — Deploy Your First Agent](../02-first-agent/01-deploy-your-first-agent.md)
- [Tutorial 4 — Observe, Debug, and Iterate](../04-operations/01-observe-debug-and-iterate.md)

Verify the base stack:

```bash
kubectl get pods -n edgecore-system
kubectl get agentdeployment hello-agent -n dev
```

---

## 4. Three-Tier State Model in Practice

EdgeCore organizes agent state into three tiers. Each tier has different performance and durability characteristics.

```
Three-Tier State Model

TIER 1: Volatile (in-MicroVM)
+-------------------------------------------+
| Python/Go heap, LLM token context window  |
| Access: nanoseconds                        |
| Survives: nothing — lost on pod restart   |
| Use for: current reasoning, temp results  |
+-------------------------------------------+

TIER 2: Session (Dapr-backed Redis)
+-------------------------------------------+
| Conversation history, working memory      |
| Partial results, checkpoints              |
| Access: < 1 ms                            |
| Survives: pod restarts, evictions         |
| Use for: session context, multi-turn      |
+-------------------------------------------+

TIER 3: Persistent (MinIO/pgvector)
+-------------------------------------------+
| Long-term memories, skill libraries       |
| Task history, file artifacts              |
| Embeddings for semantic search            |
| Access: 1-50 ms                           |
| Survives: everything                      |
| Use for: cross-session knowledge          |
+-------------------------------------------+
```

Check that the Dapr state component is deployed:

```bash
kubectl get component -n edgecore-system agent-sessions
kubectl get component -n edgecore-system agent-sessions -o yaml | grep "type:"
```

Expected: `type: state.redis` (in-memory for development) or `state.redis` with Redis backing.

---

## 5. Enable Session State on hello-agent

Enable Dapr on the hello-agent deployment to get Tier 2 state:

```bash
kubectl patch agentdeployment hello-agent -n dev --type merge -p '{
  "spec": {
    "dapr": {
      "enabled": true,
      "appId": "hello-agent",
      "stateStore": "agent-sessions"
    }
  }
}'
```

Verify the Dapr sidecar is injected:

```bash
kubectl get pod -n dev -l app.kubernetes.io/name=hello-agent -o yaml | grep -A 3 "name: daprd"
```

You should see a `daprd` sidecar container in the pod spec.

Test that the Dapr state API is reachable from within the pod:

```bash
AGENT_POD=$(kubectl get pod -n dev -l app.kubernetes.io/name=hello-agent -o jsonpath='{.items[0].metadata.name}')

kubectl exec -n dev $AGENT_POD -c hello-agent -- curl -s \
  http://localhost:3500/v1.0/state/agent-sessions \
  -H 'Content-Type: application/json' \
  -d '[{"key":"test-key","value":"test-value"}]' && echo "Dapr state write OK"

kubectl exec -n dev $AGENT_POD -c hello-agent -- curl -s \
  http://localhost:3500/v1.0/state/agent-sessions/test-key && echo ""
```

Expected: `test-value` is returned.

---

## 6. Enable and Verify Workspace Persistence

Workspace persistence (Tier 2.5 — POSIX files) is managed by the `AgentWorkspace` CRD. It uses a PVC backed by whatever your cluster's default `StorageClass` provides.

Enable workspace on hello-agent:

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

Wait for the workspace to provision:

```bash
kubectl get agentworkspace hello-agent -n dev -w
kubectl get pvc hello-agent-workspace -n dev
```

Write a file to the workspace:

```bash
AGENT_POD=$(kubectl get pod -n dev -l app.kubernetes.io/name=hello-agent -o jsonpath='{.items[0].metadata.name}')

kubectl exec -n dev $AGENT_POD -- sh -c \
  'echo "session-$(date +%s)" > /workspace/session-marker.txt && cat /workspace/session-marker.txt'
```

Simulate a pod restart:

```bash
kubectl delete pod -n dev $AGENT_POD

# Wait for the new pod
kubectl wait --for=condition=Ready pod -n dev -l app.kubernetes.io/name=hello-agent --timeout=120s
```

Verify the file survived the restart:

```bash
NEW_POD=$(kubectl get pod -n dev -l app.kubernetes.io/name=hello-agent -o jsonpath='{.items[0].metadata.name}')
kubectl exec -n dev $NEW_POD -- cat /workspace/session-marker.txt
```

The same session marker should be there — the pod restarted but the workspace persisted.

```
Persistence Proof

Pod 1 (before restart)        Pod 2 (after restart)
+---------------------+       +---------------------+
| /workspace/         |       | /workspace/         |
|   session-marker    | --PVC-> session-marker.txt  |
|   .txt              |       |   (same content!)   |
+---------------------+       +---------------------+
         ^                             ^
         |                             |
    PVC: hello-agent-workspace   (same PVC, remounted)
```

---

## 7. Scale to Zero and Cold Start

Apply the scale-to-zero variant:

```bash
kubectl apply -f operator/config/samples/agentdeployment_hello_scale_zero.yaml
```

Watch the scaling happen:

```bash
kubectl get deployment -n dev hello-agent-scale-zero -w &
kubectl get scaledobject -n dev hello-agent-scale-zero -w &
```

Wait until the deployment scales to zero replicas (after 2 minutes of no traffic):

```bash
# Check current replicas
kubectl get deployment hello-agent-scale-zero -n dev -o jsonpath='{.spec.replicas}'
```

Now trigger a cold start:

```bash
kubectl port-forward -n dev svc/hello-agent-scale-zero 18085:8080 &

# Time the cold start
time curl -s http://127.0.0.1:18085/health | jq
```

Observe:
- First request: 5-15 seconds (Kubernetes schedules, container starts)
- Second request: < 100ms (container already warm)

```
Cold Start Timeline (runc, dev mode)

t=0s    Request arrives, KEDA detects 0→1 scale needed
t=1s    Kubernetes creates pod
t=3s    Container runtime pulls image (if not cached) / starts container
t=5s    Agent process starts, /health returns 200
t=5s    Request served

For production Kata-FC MicroVM:
t=0ms   Request arrives
t=100ms Firecracker MicroVM boots (snapshot restore)
t=150ms Agent container starts
t=200ms Agent process starts, /health returns 200
t=200ms Request served
```

---

## 8. Enable Resumable Agents for Long Tasks

For agents that run long tasks (minutes to hours), enable checkpointing:

```bash
kubectl patch agentdeployment hello-agent -n dev --type merge -p '{
  "spec": {
    "resumable": true,
    "checkpointRetention": "24h"
  }
}'
```

Verify the checkpoint sidecar:

```bash
kubectl get pod -n dev -l app.kubernetes.io/name=hello-agent -o yaml | grep -A 3 "checkpoint"
```

Simulate a mid-task interruption:

```bash
# Write a checkpoint marker (simulating an agent checkpointing its state)
AGENT_POD=$(kubectl get pod -n dev -l app.kubernetes.io/name=hello-agent -o jsonpath='{.items[0].metadata.name}')

kubectl exec -n dev $AGENT_POD -- sh -c \
  'mkdir -p /workspace/.checkpoints && echo "{\"step\": 7, \"progress\": \"75%\"}" > /workspace/.checkpoints/task-001.json'

# Kill the pod (simulating an interruption)
kubectl delete pod -n dev $AGENT_POD

# Wait for restart
kubectl wait --for=condition=Ready pod -n dev -l app.kubernetes.io/name=hello-agent --timeout=120s

# Verify the checkpoint survived
NEW_POD=$(kubectl get pod -n dev -l app.kubernetes.io/name=hello-agent -o jsonpath='{.items[0].metadata.name}')
kubectl exec -n dev $NEW_POD -- cat /workspace/.checkpoints/task-001.json
```

Expected: `{"step": 7, "progress": "75%"}` — the agent can resume from step 7 instead of step 1.

---

## 9. Session Rewind (Time-Travel Debug)

EdgeCore stores session turns in MinIO. You can replay a session to understand what happened, or to debug a quality regression.

Inspect session turns:

```bash
# List sessions
kubectl exec -n edgecore-system deploy/minio -- \
  mc ls minio/agent-sessions/hello-agent/ 2>/dev/null || \
  echo "(MinIO not deployed in dev; session turns stored in Dapr state only)"

# Use the edgecore CLI for session inspection
edgecore sessions list --agent hello-agent --namespace dev
edgecore sessions turns --session-id ses_01ABC --agent hello-agent
```

Rewind a session to a specific turn:

```bash
edgecore sessions rewind --session-id ses_01ABC --turn 3 --agent hello-agent
```

Why this matters:
- You can replay the exact state that led to a bad output
- You can test a prompt fix against the exact conversation that triggered the bug
- No need to reconstruct the user's context manually

---

## 10. Context Compression

As a session grows, the token context window fills. EdgeCore automatically compresses context when it reaches 80% of the configured maximum.

Apply context compression config:

```bash
kubectl patch agentdeployment hello-agent -n dev --type merge -p '{
  "spec": {
    "contextCompression": {
      "enabled": true,
      "targetTokenRatio": 0.5,
      "summaryModel": "claude-haiku-4"
    }
  }
}'
```

The context compressor service:
1. Monitors the active context window size via OTel span attributes
2. Triggers when context reaches 80% of `maxTokens`
3. Sends the history to the summary model (`claude-haiku-4` is fast and cheap)
4. Replaces the raw history with the compressed summary + a pointer to the full history in MinIO

```
Context Compression Flow

Session turn 1:    2,000 tokens
Session turn 2:    4,000 tokens
Session turn 3:    6,000 tokens
...
Session turn 15:   24,000 tokens  <-- 80% of 32k window

COMPRESS TRIGGER:
  Send turns 1-15 to summary model
  → "User researched quantum computing, then asked about error correction..."
  → Summary: ~500 tokens
  → Store raw turns in MinIO

Session turn 16:  500 (summary) + 1,000 (current context) = 1,500 tokens
Session continues efficiently with compressed history
```

Verify the context compressor service is running:

```bash
kubectl get pods -n edgecore-system -l app.kubernetes.io/name=context-compressor
curl -sf http://127.0.0.1:18080/health  # if port-forwarded
```

---

## 11. What You Have Built

```
+---------------------------+    +---------------------------+
| Dapr session state        |    | Workspace PVC             |
| Tier 2: survives pod      |    | Tier 2.5: POSIX persist   |
| restart                   |    | survives pod restart      |
+---------------------------+    +---------------------------+
             |                              |
+---------------------------+    +---------------------------+
| KEDA scale-to-zero        |    | Resumable agent           |
| zero idle cost            |    | checkpoint on interrupt   |
| cold start < 300ms        |    | resume from last step     |
+---------------------------+    +---------------------------+
             |                              |
             +--------------+--------------+
                            |
                            v
              +---------------------------+
              | Production-grade agent    |
              | with state, scale, and    |
              | resilience guarantees     |
              +---------------------------+
```

---

## FAQ

**Q: Dapr is running but my agent cannot save state. What's wrong?**  
Check two things: (1) the Dapr sidecar injection annotation is on the pod (`dapr.io/enabled: "true"`), and (2) the state component `agent-sessions` exists in the correct namespace. Run `kubectl get component -n edgecore-system` to list all Dapr components.

**Q: The workspace PVC is provisioned but the pod cannot mount it. What's wrong?**  
The most common cause is the `StorageClass` does not support `ReadWriteOnce` access mode in your cluster. For OrbStack, the default storage class works. For other clusters, check `kubectl get storageclass` and ensure one supports `RWO`.

**Q: Scale to zero is enabled but replicas never drop to 0. Why?**  
KEDA requires that the ScaledObject is created AND that the KEDA controller is running. Check: `kubectl get pods -n keda`. Also ensure the `minReplicaCount: 0` is set in the ScaledObject spec.

**Q: My agent's context window fills up quickly. How do I debug that?**  
Look at the OTel spans for `llm.invoke` — the `gen_ai.usage.input_tokens` attribute shows the token count for each LLM call. If you see it growing unbounded across turns, context compression is not yet enabled or the compressor service is not reachable.

**Q: What should I do next?**  
Continue with [Advanced Security and Delegation](../09-security/01-advanced-security-tutorial.md) or [CLI Tools and Pipelines](../10-cli-tools/01-cli-tools-tutorial.md).
