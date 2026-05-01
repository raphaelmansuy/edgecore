# Tutorial 3 — Govern Your Agent: Access, Tools, and Identity

> **Cross-refs:** [Tutorial Index](../README.md) | [Tutorial 2 — Deploy Your First Agent](../02-first-agent/01-deploy-your-first-agent.md) | [Security & Identity](../../docs/08-security-and-identity/01-security-and-identity.md) | [Delegated Authentication](../../docs/14-delegated-auth/01-delegated-auth.md) | [CLI Tools](../../docs/11-cli-tools/01-cli-tools.md) | [Agent Exposition](../../docs/12-agent-exposition/01-agent-exposition.md)

---

## 1. WHY: Running Is Not the Same as Governed

In Tutorial 2, `hello-agent` is running and evaluated. But it has no rules around it:
- **Anyone** could call it
- It could **use any tool** — read your filesystem, call any API, take any action
- When it delegates work to another agent, there is **no audit trail**
- There is **no human approval** gate for high-risk actions

These gaps are acceptable for a demo. They are not acceptable when real data, real money, or real people are involved.

This tutorial adds the governance layers one at a time. At the end you will have:
- A **human approval gate** (HITL) before the agent takes actions
- **Tool restrictions** — the agent can only call tools you explicitly approved
- **Access control** — only specific users or roles can call this agent
- An **API key** for external callers
- A **dependency edge** between agents (auditable relationship)
- A working **token exchange** path so delegation is scoped and logged

```
Layers of Governance

                     External caller
                           |
                           v
              +------------------------+
              | AgentExpositionBinding |  <-- How is the agent surfaced?
              | (URL, Slack, OpenAI)   |       (OpenAI-compatible URL, etc.)
              +------------------------+
                           |
                           v
              +------------------------+
              | AgentAccessPolicy      |  <-- Who can call it?
              | (users, roles)         |
              +------------------------+
                           |
                           v
              +------------------------+
              | AgentDeployment        |  <-- The running agent
              +------------------------+
                      |         |
                      v         v
         +---------------+  +----------------+
         | CLIToolBinding |  | HITL           |
         | (allowed tools)|  | (human gate)   |
         +---------------+  +----------------+
                      |
                      v (when calling another agent)
         +----------------------------------+
         | Token Exchange Service           |
         | issues scoped credential         |
         | records DelegatedCredential      |
         |         + TaskScope              |
         +----------------------------------+
```

---

## 2. Before You Start

Verify the platform is up and `hello-agent` from Tutorial 2 is still running:

```bash
curl -sf http://127.0.0.1:18081/readyz && echo "Operator healthy"
kubectl get pods -n edgecore-system
kubectl get agentdeployment hello-agent -n dev
```

---

## 3. Key Concepts (Plain English)

Here are the new ideas in this tutorial. Each is explained in one paragraph before you encounter it in a command.

### HITL (Human-in-the-Loop)

Before an agent takes a high-risk action (delete a file, send an email, execute code), the platform pauses and sends an **approval request** to a human reviewer. The agent waits. When the human approves, the action proceeds. When they reject, it doesn't.

This is the "AI equivalent of a confirmation dialog". Enabling HITL is how you say "some actions need a human sign-off".

### CLIToolRegistry and CLIToolBinding

An agent can call tools — web search, file read, code execution, etc. A **CLIToolRegistry** is a catalog of all approved tools available in your organization. A **CLIToolBinding** is an assignment that says "this specific agent may use these specific tools from the registry".

Without a binding, the agent has no approved tools. You grant capabilities explicitly, not by default.

### AgentAccessPolicy

This object answers the question "who is allowed to call this agent?". You can restrict by user, group, service account, or API key. Without a policy, EdgeCore's default is **deny all** — nobody can call the agent from outside the cluster.

### AgentExpositionBinding

This object answers "how is this agent surfaced?". Examples:
- OpenAI-compatible REST endpoint (so any app that speaks ChatGPT can call it)
- Slack slash-command
- Internal-only HTTP endpoint

The binding controls both the **URL shape** and the **auth method** at that surface.

### AgentAPIKey

An `AgentAPIKey` object tells the operator "create an API key with these permissions". The operator generates a random key, stores it in a Kubernetes `Secret`, and attaches it to the access policy. External callers include this key in their `Authorization` header.

### Token Exchange (RFC 8693)

When agent A delegates work to agent B, it exchanges its own token for a **scoped, short-lived** token. This scoped token:
- Has only the permissions needed for this sub-task (not A's full permissions)
- Has an expiry of minutes or seconds
- Is recorded as a `DelegatedCredential` and `TaskScope` object — a permanent audit trail

This prevents the "confused deputy" problem: agent B cannot use the token to do things agent A wasn't supposed to authorize.

---

## 4. Step 1 — Deploy an Agent with HITL Enabled

Apply the HITL-enabled sample:

```bash
kubectl apply -f operator/config/samples/agentdeployment_hello_hitl.yaml
```

Inspect what HITL looks like in the spec:

```bash
kubectl get agentdeployment hello-agent-hitl -n dev -o yaml
```

You should see:

```yaml
spec:
  hitl:
    enabled: true
    endpoint: http://hitl.edgecore-system.svc.cluster.local:8080
```

What this means: before the agent executes any action that HITL is configured to guard (you define the trigger patterns), it will call the HITL service, which holds the request until a human approves via the approval UI.

Verify the agent started:

```bash
kubectl get pod -n dev -l app.kubernetes.io/name=hello-agent-hitl
```

---

## 5. Step 2 — Register Tools and Grant Them to the Agent

First, create the central tool registry. This is a cluster-level object listing which tools exist:

```bash
kubectl apply -f operator/config/samples/clitoolregistry_standard.yaml
```

Inspect what tools are registered:

```bash
kubectl get clitoolregistry -n edgecore-system -o yaml
```

You will see entries for tools like `web-search`, `file-read`, `code-exec`. Each has a name, a description of what it does, and any security constraints.

Now grant the HITL agent access to specific tools:

```bash
kubectl apply -f operator/config/samples/clitoolbinding_hello.yaml
```

Inspect the binding:

```bash
kubectl get clitoolbinding -n dev -o yaml
```

This tells the platform: "hello-agent-hitl may use the `web-search` and `file-read` tools from the standard registry." No other tools are allowed.

Now check that the catalog entry reflects the tool grant:

```bash
kubectl get agentcatalogentry hello-agent-hitl -n dev -o yaml
```

Look for `spec.allowedTools` — the catalog entry is automatically updated by the operator. Any agent or UI that queries the catalog can now see what tools this agent may use.

---

## 6. Step 3 — Add an Access Policy and Exposition Surface

Define who can call the agent:

```bash
kubectl apply -f operator/config/samples/agentaccesspolicy_research.yaml
```

Inspect the policy:

```bash
kubectl get agentaccesspolicy -n dev -o yaml
```

You will see subject selectors like:

```yaml
spec:
  subjects:
    - kind: Group
      name: researchers
    - kind: ServiceAccount
      name: ci-pipeline
```

Define how the agent is surfaced (which URL, which auth format):

```bash
kubectl apply -f operator/config/samples/agentexpositionbinding_hello.yaml
```

Inspect the binding:

```bash
kubectl get agentexpositionbinding hello-agent-openai -n dev -o yaml
```

This will show the OpenAI-compatible endpoint path the agent will be reachable at. Any client that speaks the OpenAI chat format (LangChain, LlamaIndex, a simple curl, etc.) can call this agent through that URL.

> **Why are there two objects (AccessPolicy and ExpositionBinding)?**  
> They solve different problems. AccessPolicy is about **identity** (who). ExpositionBinding is about **interface** (how). Separating them means you can change the URL format without touching the access rules, and vice versa.

---

## 7. Step 4 — Create an API Key for External Callers

Create the API key object:

```bash
kubectl apply -f operator/config/samples/agentapikey_ci.yaml
```

The operator generates a random key and stores it in a Kubernetes Secret. Check both:

```bash
# The policy object
kubectl get agentapikey ci-pipeline-key -n dev -o yaml

# The actual generated secret (base64 encoded, as all K8s secrets are)
kubectl get secret ci-pipeline-key-credentials -n dev -o yaml
```

> **How do external callers use this?**  
> They include the secret value in the `Authorization: Bearer <key>` header when calling the agent's exposed endpoint. The AgentExpositionBinding verifies it against the policy.

---

## 8. Step 5 — Declare the Dependency Between Agents

An `AgentBinding` declares that one agent can call another. This creates an auditable relationship in the catalog.

Apply the sample:

```bash
kubectl apply -f operator/config/samples/agentbinding_hello.yaml
```

Inspect the catalog entry for the target agent:

```bash
kubectl get agentcatalogentry hello-agent-hitl -n dev -o yaml
```

Look for `spec.calledBy`. It should now list `hello-agent` as a caller. This is the dependency graph — before an outage forces you to discover it by accident.

---

## 9. Step 6 — Exercise the Token Exchange Path

This step proves that when one agent delegates to another, the credential is properly scoped and the delegation is audited.

First, port-forward the Token Exchange Service:

```bash
kubectl port-forward -n edgecore-system svc/token-exchange-service 18082:80
```

In a new terminal, run this Python script to mint a local token and exchange it for a scoped delegated credential:

```bash
python3 - <<'PY'
import base64, hashlib, hmac, json, time, urllib.request

def b64url(data: bytes) -> str:
    return base64.urlsafe_b64encode(data).rstrip(b'=').decode()

# Build a simple JWT with broad permissions (the orchestrator's token)
header  = b64url(json.dumps({"alg": "HS256", "typ": "JWT"}, separators=(",", ":")).encode())
payload = b64url(json.dumps({
    "sub": "user-123",
    "scope": "agent:read agent:write agent:admin",
    "exp": int(time.time()) + 3600,
}, separators=(",", ":")).encode())
msg = f"{header}.{payload}".encode()
sig = b64url(hmac.new(b"edgecore-dev-signing-key", msg, hashlib.sha256).digest())
token = f"{header}.{payload}.{sig}"

# Exchange for a scoped token (only "read" and "delete" for this sub-task)
body = json.dumps({
    "namespace":       "dev",
    "subject_token":   token,
    "requested_scope": "agent:read agent:delete",
    "origin_agent":    "hello-agent",
    "delegate_agent":  "hello-agent-hitl",
}).encode()

req = urllib.request.Request(
    "http://127.0.0.1:18082/v1/token-exchange",
    data=body,
    headers={"Content-Type": "application/json"},
)
with urllib.request.urlopen(req) as resp:
    result = json.loads(resp.read())
    print("Scoped token issued:")
    print(json.dumps(result, indent=2))
PY
```

> **What just happened?**  
> The script presented a token with `agent:admin` scope. The exchange service issued a *narrower* token with only `agent:read agent:delete`. The delegated agent (`hello-agent-hitl`) cannot use this token to do anything beyond what was requested — even if it tries.

Verify the audit records were created:

```bash
# The credential record (what scope was issued, to whom, when)
kubectl get delegatedcredential -n dev

# The per-task scope record (what specific task this credential was for)
kubectl get taskscope -n dev
```

These objects are immutable audit logs. They prove what happened, to whom, and when.

---

## 10. Step 7 — Bring Your Own Agent (Preview)

EdgeCore can also wrap third-party agents (like Claude Code CLI, OpenAI Codex CLI) using a `CodingAgentDeployment`. This gives you the same governance, workspace, and eval pipeline for external tools.

Apply the sample:

```bash
kubectl apply -f operator/config/samples/codingagentdeployment_claude_code.yaml

# Swap in the dev image so this runs locally without needing the real Claude Code binary
kubectl patch codingagentdeployment claude-code-dev -n dev --type merge -p '{
  "spec": {
    "agent": {
      "type": "claude-code",
      "version": "latest",
      "image": "edgecore/hello-agent:dev"
    }
  }
}'
```

Inspect what the operator created:

```bash
# The CodingAgentDeployment (your intent)
kubectl get codingagentdeployment claude-code-dev -n dev -o yaml

# The underlying AgentDeployment the operator created
kubectl get agentdeployment claude-code-dev -n dev -o yaml

# The workspace volume the operator created
kubectl get agentworkspace claude-code-dev -n dev -o yaml
```

The `CodingAgentDeployment` is a convenience wrapper: you describe "I want Claude Code with these settings" and the operator creates a full `AgentDeployment`, `AgentWorkspace`, and `AgentCatalogEntry` automatically.

> **Tutorial 6 — BYOA** covers this in depth, including secret injection, resumable sessions, and workspace isolation.

---

## 11. What You Built

```
Before this tutorial:          After this tutorial:

hello-agent                    hello-agent-hitl
  - running                      - running
  - evaluated                    - evaluated
  - in catalog                   - in catalog
  - NO access rules              - access policy: researchers + CI
  - NO tool restrictions         - tools: web-search, file-read only
  - NO audit trail               - delegation: DelegatedCredential + TaskScope
  - NO API key                   - API key: ci-pipeline-key -> K8s Secret
  - NO human gate                - HITL: human approval before high-risk actions
```

---

## FAQ

**Q: What happens if an agent calls a tool not in its CLIToolBinding?**  
The platform rejects the call. The agent receives an error. OPA (Open Policy Agent) enforces this at the policy level — no code changes needed in the agent.

**Q: Can I use Keycloak instead of the HMAC development token?**  
Yes. Tutorial 8 covers the full Keycloak + OIDC path. The dev HMAC token is used here because it requires no external auth server — it's runnable entirely on your laptop.

**Q: The `DelegatedCredential` object — does it expire?**  
The object itself is a permanent audit record. The *token* it describes has the expiry you requested. After expiry, the token is rejected; the audit record remains.

**Q: Why is `AgentAccessPolicy` separate from `AgentExpositionBinding`?**  
Different lifecycle. Access policies change when your org's team structure changes. Exposition bindings change when your URL scheme changes. Separating them prevents one change from accidentally affecting the other.

**Q: What should I do next?**  
Continue with [Tutorial 4 — Observe, Debug, and Iterate](../04-operations/01-observe-debug-and-iterate.md).

