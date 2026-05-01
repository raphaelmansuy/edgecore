# Tutorial 4 — Observe, Debug, and Iterate

> **Cross-refs:** [Tutorial Index](../README.md) | [Tutorial 3 — Governance](../03-governance/01-add-governance-identity-and-tools.md) | [Observability](../../docs/09-observability/01-observability.md) | [Memory & State](../../docs/07-memory-and-state/01-memory-and-state.md) | [Evaluation](../../docs/16-evaluation/01-evaluation.md)

---

## 1. WHY: What "Observing" an Agent Platform Actually Means

After Tutorials 1–3 you have a running, governed agent. But you can't yet answer the questions that actually matter in production:

- **Is it still working?** Not just "is the pod running" — is it giving correct answers?
- **What happened to my data?** If the container restarted, did the file I wrote survive?
- **Why did the reconcile loop take 3 minutes?** Where do I look for the explanation?
- **When Agent B replaced Agent A as a dependency, who noticed?**

This tutorial answers those questions by teaching you to look at the platform the way an operator does — not by reading code, but by reading the live state of your cluster.

```
How Observation Works in EdgeCore

You change something:           The platform responds:
+-----------------------+        +-----------------------+
| Patch an AgentDeployment| -->  | Operator logs the     |
| Add an annotation     |        | reconcile immediately |
+-----------------------+        +-----------------------+

You check the state:            The catalog tells you:
+-----------------------+        +-----------------------+
| kubectl get catalog   | -->   | healthScore, eval     |
| kubectl get workspace |        | score, calledBy graph |
+-----------------------+        +-----------------------+

A file written before restart:  After the restart:
+-----------------------+        +-----------------------+
| /workspace/notes.txt  | -->   | /workspace/notes.txt  |
| "persisted-edgecore"  |        | still there (PVC)     |
+-----------------------+        +-----------------------+
```

---

## 2. Key Concepts (Plain English)

### Reconcile loop

The operator runs a **reconcile loop**: compare what exists in the cluster against what the YAML says should exist, and fix any gap. When you patch an object, the loop runs within seconds. You can watch this happen live in the operator's terminal output.

### Health score

EdgeCore computes a composite health score for each agent:

```
score = (eval_score × 0.4) + (error_rate × 0.3) + (latency × 0.2) + (cost × 0.1)
```

A score of 1.0 is perfect. 0.5 is the default when there is not enough signal yet. The score appears in the `AgentCatalogEntry`.

### PVC (Persistent Volume Claim)

A PVC is a disk reservation that survives pod restarts. Think of it as a hard drive attached to your agent container. When the container is killed and restarted (by a crash, a rolling update, or a manual delete), the disk remains intact. The files are there when the new container starts.

### OTel (OpenTelemetry)

Every EdgeCore agent receives an OTel endpoint as an environment variable. OTel is the standard way to record traces (step-by-step execution paths), metrics (counters, latencies), and logs — all in one system. You can see the agent's exact execution path in Grafana Tempo without adding any logging code.

---

## 3. Step 1 — Run the Tests First

Before observing live state, verify the codebase is consistent:

```bash
make test
```

If you only changed operator code:

```bash
cd operator && go test ./...
```

> **Why run tests before observing?**  
> Tests are cheaper than cluster state. If a test fails, the problem is in the code — you don't need to dig through pod logs and YAML diffs. Fix it first, then observe the cluster.

---

## 4. Step 2 — Inspect the Live State of Everything

These commands give you the operator's view of the whole system:

```bash
# All agents in the dev namespace
kubectl get agentdeployment -n dev

# All workspaces (persistent storage)
kubectl get agentworkspace -n dev

# The discovery catalog (health, scores, topology)
kubectl get agentcatalogentry -n dev

# Governance objects
kubectl get agentaccesspolicy,agentexpositionbinding,agentbinding,agentapikey -n dev

# Delegation audit trail
kubectl get delegatedcredential,taskscope -n dev
```

For a deep dive into a specific agent:

```bash
kubectl get agentdeployment hello-agent -n dev -o yaml
```

Key fields to check in the output:

| Field | What it means |
|-------|--------------|
| `status.phase` | `Running`, `Pending`, `Error` |
| `status.readyReplicas` | How many pods are actually ready |
| `status.healthScore` | Composite score (eval + errors + latency + cost) |
| `status.evalScore` | Most recent evaluation result |

---

## 5. Step 3 — Watch the Operator Reconcile in Real Time

The best way to understand what the operator does is to watch it while you make a change.

In one terminal, the operator should already be running. If not:

```bash
cd operator
go run ./cmd --metrics-bind-address=:18080 --health-probe-bind-address=:18081
```

In another terminal, trigger a reconcile by adding an annotation:

```bash
kubectl annotate agentdeployment hello-agent -n dev \
  edgecore.io/reconcile-at="$(date +%s)" --overwrite
```

> **What does an annotation do?**  
> An annotation is just a key-value label attached to a Kubernetes object. EdgeCore's operator watches for changes to any field, including annotations. Adding one causes the operator to re-run its reconcile loop immediately.

Watch the operator terminal. You should see lines like:

```
INFO  Reconciling AgentDeployment  {"name": "hello-agent", "namespace": "dev"}
INFO  Deployment up to date        {"name": "hello-agent", "namespace": "dev"}
INFO  Catalog entry updated        {"name": "hello-agent", "namespace": "dev"}
```

This is the reconcile loop in action: it checked, found everything was already correct, and confirmed it.

Now make a real change (update the replica count):

```bash
kubectl patch agentdeployment hello-agent -n dev --type merge -p '{"spec":{"replicas":2}}'
```

Watch the operator logs again. This time you will see it detect the difference and act:

```
INFO  Reconciling AgentDeployment  {"name": "hello-agent", "namespace": "dev"}
INFO  Scaling Deployment           {"name": "hello-agent", "replicas": 2}
```

Scale back to 1 when done:

```bash
kubectl patch agentdeployment hello-agent -n dev --type merge -p '{"spec":{"replicas":1}}'
```

---

## 6. Step 4 — Use the Catalog as Your Dashboard

The `AgentCatalogEntry` is not just a discovery record. It is the operator's summary of everything it knows about an agent: health, eval, topology, tools, surfaces.

```bash
kubectl get agentcatalogentry -n dev
```

For a specific agent:

```bash
kubectl get agentcatalogentry hello-agent -n dev -o yaml
```

Questions the catalog answers at a glance:

| Question | Field to look at |
|----------|-----------------|
| Is this agent healthy? | `status.health` |
| What is its eval score? | `spec.evalScore` |
| What tools can it call? | `spec.allowedTools` |
| Who calls this agent? | `spec.calledBy` |
| What URL does it expose? | `spec.expositionEndpoints` |

> **When `status.health` shows `degraded` but the pod is `Running`** — this usually means the eval score dropped (the agent started returning wrong answers). The pod is alive; the quality is not. These are different failure modes.

---

## 7. Step 5 — Prove Workspace Persistence

This step proves that files written by an agent survive a pod restart. This is the "hard drive" test.

**a) Write a file to the workspace:**

Create a temporary debug container that mounts the agent's workspace volume:

```bash
kubectl run workspace-check \
  --image=busybox:1.36 \
  -n dev \
  --restart=Never \
  --overrides='{
    "apiVersion":"v1",
    "spec":{
      "containers":[{
        "name":"workspace-check",
        "image":"busybox:1.36",
        "command":["sh","-lc","sleep 3600"],
        "volumeMounts":[{"name":"workspace","mountPath":"/workspace"}]
      }],
      "volumes":[{"name":"workspace","persistentVolumeClaim":{"claimName":"hello-agent-workspace"}}]
    }
  }'

kubectl wait --for=condition=Ready pod/workspace-check -n dev --timeout=60s
```

> **What is this doing?**  
> It creates a temporary container (`workspace-check`) that has access to the same disk as `hello-agent`. It's like opening a second window to the same hard drive.

Write a file:

```bash
kubectl exec -n dev workspace-check -- \
  sh -lc 'echo persisted-edgecore > /workspace/persistence-check.txt && cat /workspace/persistence-check.txt'
```

**b) Restart the agent (simulate a crash):**

```bash
kubectl delete pod -n dev -l app.kubernetes.io/name=hello-agent
kubectl wait --for=condition=Ready pod -n dev -l app.kubernetes.io/name=hello-agent --timeout=120s
```

**c) Verify the file is still there:**

```bash
kubectl exec -n dev workspace-check -- cat /workspace/persistence-check.txt
```

You should see `persisted-edgecore`. The pod restarted, but the disk (PVC) survived.

**Cleanup:**

```bash
kubectl delete pod workspace-check -n dev
```

---

## 8. Step 6 — Troubleshooting Map

When something goes wrong, this is the decision tree:

```
Symptom                            Where to look first
-----------------------------------------------------------
AgentDeployment applied, no Pod    -> Operator terminal (is it running?)
Pod created, never Ready           -> kubectl describe pod <name> -n dev
Agent Running but healthScore low  -> kubectl get agentevaljob -n dev
Workspace exists, files gone       -> Was retentionPolicy set to "delete"?
Catalog missing topology           -> Did you apply agentbinding YAML?
Delegation audit missing           -> kubectl logs -n edgecore-system deploy/token-exchange-service
API key exists but no Secret       -> kubectl describe agentapikey -n dev (check events)
```

### Problem: Pod stuck in `Pending`

```bash
kubectl describe pod -n dev <pod-name>
```

Look at the `Events` section. Common causes:
- `Insufficient memory` → give OrbStack/Docker Desktop more RAM
- `ImagePullBackOff` → the image name doesn't match what was built

### Problem: Eval job shows `Failed`

The agent was not ready when the eval ran, or the contract changed. Fix:

```bash
kubectl delete agentevaljob hello-agent-smoke -n dev
kubectl apply -f operator/config/samples/agentevaljob_hello_smoke.yaml
```

### Problem: Operator is running but objects don't reconcile

RBAC may be missing:

```bash
kubectl get clusterrole edgecore-operator -o yaml | grep -A5 resources
```

The role should list `agentdeployments`, `agentworkspaces`, `agentcatalogentries`, etc.

---

## 9. Step 7 — Reset to a Clean State

When you want to start the tutorials over, or before running automated tests:

```bash
# Remove tutorial-created resources
kubectl delete -f operator/config/samples/agentapikey_ci.yaml           --ignore-not-found
kubectl delete -f operator/config/samples/agentbinding_hello.yaml        --ignore-not-found
kubectl delete -f operator/config/samples/agentexpositionbinding_hello.yaml --ignore-not-found
kubectl delete -f operator/config/samples/agentaccesspolicy_research.yaml --ignore-not-found
kubectl delete -f operator/config/samples/clitoolbinding_hello.yaml      --ignore-not-found
kubectl delete -f operator/config/samples/clitoolregistry_standard.yaml  --ignore-not-found
kubectl delete -f operator/config/samples/agentevaljob_hello_smoke.yaml  --ignore-not-found
kubectl delete -f operator/config/samples/agentdeployment_hello_hitl.yaml --ignore-not-found
kubectl delete -f operator/config/samples/agentdeployment_hello_dev.yaml  --ignore-not-found
kubectl delete -f operator/config/samples/codingagentdeployment_claude_code.yaml --ignore-not-found

# Remove generated state (delegation audit records, workspaces)
kubectl delete delegatedcredential,taskscope,agentworkspace -n dev --all
```

> **Why do this before re-running tutorials?**  
> Tutorials should be deterministic. "It worked the second time but not the first" is usually leftover state from a previous run making something appear to work that shouldn't, or conflict with something that should. Start clean.

---

## 10. What the Full Operational Loop Looks Like

```
1. Change a YAML (add field, change image, update replica count)
        |
        v
2. kubectl apply / kubectl patch
        |
        v
3. Operator detects change, logs "Reconciling..."
        |
        v
4. Operator creates/updates/deletes child objects
        |
        v
5. Agent pod restarts with new config
        |
        v
6. Platform runs eval job, updates health score
        |
        v
7. AgentCatalogEntry shows new state
        |
        v
8. You check: kubectl get agentcatalogentry hello-agent -n dev -o yaml
```

---

## FAQ

**Q: What is `healthScore` and why is it 0.5?**  
The health score is `(eval×0.4) + (errors×0.3) + (latency×0.2) + (cost×0.1)`. When there is no eval data yet, the default is 0.5 — "unknown, not failed". Once an eval job runs, the score updates.

**Q: Why use `busybox` for the persistence test instead of a real tool?**  
The agent image itself may not contain a shell. BusyBox is a tiny image that is always available and can access any PVC. It is the standard way to debug Kubernetes persistent storage.

**Q: Why did the reconcile loop run even when I just added an annotation?**  
Kubernetes fires a "watch event" for any change to any field of an object. The operator processes every event. This is how it guarantees convergence — it never misses a change.

**Q: The operator logged `Deployment up to date` — does that mean it did nothing?**  
Yes, and that is correct behavior. When the desired state matches the actual state, the operator confirms but takes no action. No action is the right outcome.

**Q: What should I do next?**  
You now have all four foundational tutorials complete. Continue with:
- [Tutorial 5 — Multi-Agent Orchestration](../05-multi-agent/01-multi-agent-orchestration.md) for agent-to-agent delegation patterns
- [Tutorial 6 — Bring Your Own Agent](../06-byoa/01-byoa-tutorial.md) for wrapping Claude Code, Codex CLI, etc.
- [Tutorial 7 — Evaluation as CI](../07-evaluation/01-evaluation-tutorial.md) for quality gates in your deployment pipeline

---
