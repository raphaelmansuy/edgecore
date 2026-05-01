# Tutorial 6 — Bring Your Own Agent (BYOA)

> **Cross-refs:** [Tutorial Index](../README.md) | [Tutorial 5 — Multi-Agent](../05-multi-agent/01-multi-agent-orchestration.md) | [BYOA Architecture](../../docs/18-byoa/01-byoa.md) | [Compute Plane](../../docs/05-compute-plane/01-compute-plane.md) | [CLI Tools](../../docs/11-cli-tools/01-cli-tools.md) | [Memory & State](../../docs/07-memory-and-state/01-memory-and-state.md) | [Security & Identity](../../docs/08-security-and-identity/01-security-and-identity.md)

---

## 1. WHY: Your Existing Tools Must Work on the Platform

Your engineers already use Claude Code, OpenAI Codex CLI, GitHub Copilot CLI, Pi, and Hermes Agent every day. These are not toys — they are production-grade, autonomous coding agents that read and write real code.

If EdgeCore forces you to choose between:
- **Option A**: Use EdgeCore's governance, isolation, and observability
- **Option B**: Use the coding tools your team already depends on

...then Option B wins every time, and the platform becomes shelfware.

BYOA eliminates that choice. You get:
- Claude Code running inside a Kata+Firecracker MicroVM with its own kernel
- Secrets injected per session, never baked into the image
- Full OTel tracing across every LLM call and file edit
- The agent registered in the catalog and callable via A2A
- Workspace isolation: Alice's uncommitted changes cannot bleed into Bob's session

```
The BYOA Decision

Without BYOA:                     With BYOA:
+---------------------+            +---------------------+
| Engineer uses       |            | Engineer uses       |
| Claude Code locally |            | Claude Code via     |
| No governance       |  ------>  | CodingAgentDeployment|
| No audit trail      |            | Full governance      |
| No secret rotation  |            | Full audit trail     |
| No cost attribution |            | Per-session secrets  |
+---------------------+            | Cost attributed      |
                                   +---------------------+
```

---

## 2. Key Concepts (Plain English)

### CodingAgentDeployment

A `CodingAgentDeployment` is EdgeCore's wrapper for third-party coding agents. You say "I want Claude Code with these resource limits and this workspace". The operator creates an `AgentDeployment`, an `AgentWorkspace` (the persistent disk), and a catalog entry — all automatically. Your team gets governance without rewriting the tool.

### AgentWorkspace

An `AgentWorkspace` is a Persistent Volume Claim (a disk reservation) mounted into an agent's container at `/workspace`. Files written there survive container restarts, pod rescheduling, and even cluster restarts. Each coding agent session gets its own workspace, so Alice's partial work never bleeds into Bob's session.

### ESO (External Secrets Operator)

A coding agent like Claude Code needs your Anthropic API key. You can't bake keys into container images (security nightmare). ESO pulls secrets from an external vault (AWS Secrets Manager, HashiCorp Vault, etc.) and injects them as environment variables at pod startup — on a tmpfs volume that leaves no trace on disk.

### MicroVM (Kata + Firecracker)

When isolation really matters, EdgeCore can run each coding agent session inside its own MicroVM — a lightweight virtual machine with its own kernel. Code that escapes the container sandbox still hits a hardware isolation boundary. Set `runtime: kata-fc` in the spec to enable this.

---

## 3. Three Categories of BYOA

Before deploying, determine which category your agent belongs to:

```
BYOA Category Decision Tree

Is it a CLI binary or server with its own reasoning loop?
  YES --> Category 1: CodingAgentDeployment CRD
         Examples: Claude Code, Codex CLI, Pi, Hermes Agent, OpenClaw

  NO  --> Does it run as an inference server?
            YES --> Category 2: ModelCatalogEntry in LLM Gateway
                   Examples: Llama (vLLM), Mistral (ollama), Qwen, Phi

            NO  --> Does it expose an HTTP API you can proxy?
                      YES --> Category 3: AgentProxyBinding
                      NO  --> Wrap it as a Category 1 custom CLI agent
```

**This tutorial covers Category 1** — CLI coding agents that need a real filesystem.

For Category 2 (local LLM models), see [Memory & State](../../docs/07-memory-and-state/01-memory-and-state.md) for the ModelCatalogEntry setup.

---

## 4. The Agent Contract for CLI Agents

CLI agents in Category 1 do NOT need to implement `GET /health`. They are wrapped by an exposition adapter that translates A2A tasks into CLI invocations.

However, they must:

1. Accept a task description via stdin or CLI args (configurable via `spec.agent.invocationStyle`)
2. Write results to stdout as structured JSON (or to `$WORKSPACE_PATH` for file artifacts)
3. Exit 0 on success, non-zero on failure
4. Read secrets from environment variables only — never from embedded config files

```
CLI Agent Invocation Contract

Platform injects:
  ANTHROPIC_API_KEY=<rotated-per-session>   or
  OPENAI_API_KEY=<rotated-per-session>
  AGENT_USER_ID=user-123
  AGENT_SESSION_ID=ses_01ABC
  WORKSPACE_PATH=/workspace
  OTEL_EXPORTER_OTLP_ENDPOINT=http://...

Platform calls:
  claude --print "Implement a REST API for user auth" < task.json
  (or codex, or pi, or ./hermes-agent-server...)

Agent writes:
  stdout: {"status": "done", "summary": "Created 3 files..."}
  /workspace/: modified source code, diffs, test results
```

---

## 5. Deploy a BYOA Coding Agent

Apply the sample `CodingAgentDeployment`:

```bash
kubectl apply -f operator/config/samples/codingagentdeployment_claude_code.yaml
```

Inspect what the operator created:

```bash
kubectl get codingagentdeployment claude-code-dev -n dev -o yaml
kubectl get agentdeployment claude-code-dev -n dev -o yaml
kubectl get agentworkspace claude-code-dev -n dev -o yaml
```

The operator automatically:
1. Created an `AgentDeployment` from the `CodingAgentDeployment` spec
2. Created an `AgentWorkspace` with a PVC for the agent's filesystem
3. Created an `AgentCatalogEntry` to register the agent for discovery

```
What the Operator Creates from CodingAgentDeployment

CodingAgentDeployment
        |
        | operator reconcile
        v
+------------------+    +------------------+    +------------------+
| AgentDeployment  |    | AgentWorkspace   |    | AgentCatalogEntry|
| (workload CRD)   |    | (PVC-backed)     |    | (discovery CRD)  |
| runtime: kata-fc |    | /workspace       |    | type: coding     |
| secrets injected |    | isolatedPerSess  |    | capabilities:    |
+------------------+    +------------------+    |   - code-gen     |
                                                +------------------+
```

---

## 6. Patch the Sample to Use the Local Test Image

The sample uses `edgecore/hello-agent:dev` as a stand-in for a real Claude Code image. This is intentional for local testing — it proves the BYOA control plane without requiring a proprietary agent image.

If you have a real CLI agent image, replace `edgecore/hello-agent:dev` with your image:

```bash
# For local testing (uses hello-agent as stand-in):
kubectl get codingagentdeployment claude-code-dev -n dev -o yaml | grep image

# To use your own agent image:
kubectl patch codingagentdeployment claude-code-dev -n dev --type merge -p '{
  "spec": {
    "agent": {
      "type": "claude-code",
      "version": "latest",
      "image": "your-registry/your-agent:v1.0"
    }
  }
}'
```

---

## 7. Inspect the AgentWorkspace

The `AgentWorkspace` CRD manages filesystem isolation for coding agents:

```bash
kubectl get agentworkspace claude-code-dev -n dev -o yaml
kubectl get pvc -n dev -l edgecore.io/workspace=claude-code-dev
```

Key fields to understand:

```yaml
spec:
  storageSize: "10Gi"            # workspace disk quota
  retentionPolicy: retain        # keep workspace after session ends
  isolationMode: per-session     # each session gets a fresh workspace branch
  gitSync:
    enabled: true                # agent has access to a git repo
    repoUrl: https://github.com/...
    branch: main
```

Why `isolationMode: per-session` matters:
- Without it, two concurrent sessions of the same agent share the same `/workspace`
- Session 1 could overwrite Session 2's uncommitted changes
- With per-session isolation, each session gets a dedicated workspace namespace

```
Workspace Isolation

Session A                    Session B
/workspace-a/                /workspace-b/
  src/auth.go                  src/auth.go
  tests/                       tests/
  .git/                        .git/ (separate clone)
        |                            |
        | committed only             | committed only
        v                            v
     Git Repo (shared remote upstream)
```

---

## 8. Verify Secret Injection

Coding agents receive API keys via environment variables, never via mounted secret files. The External Secrets Operator (ESO) rotates them per session.

Check that the secret is available to the agent pod:

```bash
# Get the agent pod
AGENT_POD=$(kubectl get pod -n dev -l app.kubernetes.io/name=claude-code-dev -o jsonpath='{.items[0].metadata.name}')

# Verify injected env vars (keys only — never print values)
kubectl exec -n dev $AGENT_POD -- env | grep -E 'ANTHROPIC|OPENAI|AGENT_' | sed 's/=.*/=<REDACTED>/'
```

Expected output:

```
ANTHROPIC_API_KEY=<REDACTED>
AGENT_USER_ID=<REDACTED>
AGENT_SESSION_ID=<REDACTED>
WORKSPACE_PATH=/workspace
OTEL_EXPORTER_OTLP_ENDPOINT=<REDACTED>
```

Why this security model matters:
- No secrets in the container image (registry scan safe)
- No secrets in ConfigMaps (etcd scan safe)
- Secrets rotated per session via ESO → if one session is compromised, others are unaffected
- Agent cannot read other agents' secrets (separate K8s Secret objects per deployment)

---

## 9. Exercise the Resumable Agent Pattern

Long coding tasks can be interrupted. The resumable agent pattern lets an agent checkpoint its state and resume after a restart.

Apply the resume-capable variant:

```bash
kubectl patch codingagentdeployment claude-code-dev -n dev --type merge -p '{
  "spec": {
    "resumable": true,
    "checkpointRetention": "24h"
  }
}'
```

Verify the operator created a checkpoint sidecar:

```bash
kubectl get pod -n dev -l app.kubernetes.io/name=claude-code-dev -o yaml | grep -A 3 "name: checkpoint"
```

To simulate a restart and resume:

```bash
# Save the session ID
SESSION_ID=$(kubectl get agentworkspace claude-code-dev -n dev -o jsonpath='{.status.activeSessionId}')

# Kill the agent pod (simulating a crash)
kubectl delete pod -n dev -l app.kubernetes.io/name=claude-code-dev

# Wait for restart
kubectl wait --for=condition=Ready pod -n dev -l app.kubernetes.io/name=claude-code-dev --timeout=120s

# Verify the session resumed (same session ID)
kubectl get agentworkspace claude-code-dev -n dev -o jsonpath='{.status.activeSessionId}'
```

The session ID should be the same after restart. The agent picks up from its last checkpoint rather than starting fresh.

---

## 10. Register in the Catalog and Make It Callable via A2A

Once the `CodingAgentDeployment` is applied, the operator automatically creates an `AgentCatalogEntry`. Verify it and test discovery:

```bash
kubectl get agentcatalogentry claude-code-dev -n dev -o yaml
```

You should see:

```yaml
spec:
  type: coding
  agentType: claude-code
  capabilities:
    - code-generation
    - code-review
    - test-writing
    - refactoring
  calledBy: []         # empty until another agent binds to it
  evalScore: 0.0       # will populate after first AgentEvalJob
```

To make the BYOA agent callable from an orchestrator, apply an `AgentBinding`:

```bash
kubectl apply -f - <<EOF
apiVersion: edgecore.io/v1
kind: AgentBinding
metadata:
  name: orchestrator-to-coder
  namespace: dev
spec:
  callerAgent: hello-agent
  targetAgent: claude-code-dev
  allowedScopes:
    - "agent:read"
    - "agent:write"
EOF
```

Verify the catalog entry now shows the dependency:

```bash
kubectl get agentcatalogentry claude-code-dev -n dev -o yaml | grep -A 5 "calledBy"
```

---

## 11. Local LLM Model as Category 2 BYOA

If you want to use a locally-hosted LLM (Llama, Mistral, Qwen) instead of a cloud API:

```bash
kubectl apply -f operator/config/samples/modelcatalogentry_local.yaml
```

Inspect the model entry:

```bash
kubectl get modelcatalogentry -n edgecore-system -o yaml
```

This registers the local model in the LiteLLM gateway. Any agent configured with `model: local-llama` will route through this entry instead of a cloud provider.

The key field:

```yaml
spec:
  provider: ollama
  model: llama3.2:latest
  endpoint: http://ollama.edgecore-system.svc.cluster.local:11434
  maxMonthlyBudgetUSD: 0.0    # local models have no API cost
```

Why this matters for BYOA:
- A `CodingAgentDeployment` using `OPENAI_BASE_URL` pointing to the LiteLLM proxy can transparently switch between cloud and local models
- The agent code does not change — only the `ModelCatalogEntry` changes
- Cost tracking still works (tokens counted, but cost is zero for local models)

---

## 12. What You Have Built

```
+---------------------------+    +---------------------------+
| CodingAgentDeployment     |    | AgentWorkspace            |
| BYOA agent running in     |    | Per-session isolated      |
| Kata MicroVM              |    | POSIX filesystem          |
+---------------------------+    +---------------------------+
             |                              |
             +--------------+--------------+
                            |
             +--------------+--------------+
             |                              |
+---------------------------+    +---------------------------+
| AgentCatalogEntry         |    | Secret Injection          |
| discoverable by catalog   |    | ESO rotates per-session   |
| callable via A2A          |    | never in image or CM      |
+---------------------------+    +---------------------------+
```

---

## FAQ

**Q: Why use `edgecore/hello-agent:dev` in the tutorial instead of the real Claude Code image?**  
Because the goal is to prove the BYOA control plane — the CRDs, workspace management, secret injection, and catalog registration. That proof does not require the real agent binary and keeps the tutorial runnable without a paid API subscription.

**Q: My CLI agent writes intermediate results to a temp directory. How does that work?**  
The agent's entire `/tmp` and `/workspace` are inside the MicroVM's overlay filesystem. Writes are visible only to that session. At session end, the platform either retains the workspace (if `retentionPolicy: retain`) or cleans it up. Use `/workspace` for anything that should persist; `/tmp` for ephemeral scratch.

**Q: Can I run multiple concurrent sessions of the same coding agent?**  
Yes. Each session gets a separate pod and a separate workspace branch (if `isolationMode: per-session`). The `CodingAgentDeployment` supports `spec.replicas > 1` for concurrent sessions.

**Q: My agent needs network access to GitHub, npm, pip, etc. Is that allowed?**  
Network egress is controlled by the `shellPolicy.allowedNetworkEgress` list in the `CodingAgentDeployment`. Add `github.com`, `registry.npmjs.org`, and `pypi.org` to the allowlist. All other destinations are blocked by default.

**Q: What should I do next?**  
Continue with [Evaluation and Quality Gates](../07-evaluation/01-evaluation-tutorial.md).
