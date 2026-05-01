# 03 — Phase 3: Tool Governance + Quality

> **Duration:** ~8 weeks  
> **Prerequisite:** [Phase 2](./02-phase-2-state-parity.md) fully deployed and verified.  
> **Goal:** Every tool call is policy-governed; agents are evaluated before promotion; CLI tools work as first-class agent primitives; multi-modal (voice/video) inputs are handled.
>
> **Cross-refs (docs/):** [Gateway & Protocols](../docs/06-gateway-and-protocols/01-gateway-and-protocols.md) | [CLI Tools](../docs/11-cli-tools/01-cli-tools.md) | [Agent Evaluation](../docs/16-evaluation/01-evaluation.md) | [Multimodal](../docs/17-multimodal/01-multimodal.md) | [SOTA Assessment G5–G7](../docs/00-sota-assessment/01-sota-assessment.md)
>
> **Cross-refs (technical/):** [WHY & Principles](./00-why-first-principles.md) | [← Phase 2](./02-phase-2-state-parity.md) | [Phase 4 →](./04-phase-4-identity.md)

---

## WHY This Phase Exists

Phase 2 agents can persist state, scale to zero, route LLM calls, and be triggered by events. But they can call _any_ tool with _any_ arguments and nobody measures whether they produce correct results. This is a security and quality crisis:

```
WITHOUT PHASE 3              WITH PHASE 3
+-------------------+        +-----------------------------+
| Agent calls any   |        | Every tool call evaluated   |
| tool, any time    |  --->  | against OPA policy;         |
| No policy check   |        | default-deny for new tools  |
+-------------------+        +-----------------------------+
| No quality gate   |        | AgentEvalJob CRD;           |
| before promotion  |  --->  | must pass evals to reach    |
|                   |        | prod namespace              |
+-------------------+        +-----------------------------+
| Shell/CLI tools   |        | CLIToolRegistry + Binding;  |
| hardcoded in image|  --->  | tool injected at runtime    |
|                   |        | by platform, not agent dev  |
+-------------------+        +-----------------------------+
| Text-only agents  |        | Voice/video inputs via      |
|                   |  --->  | streaming media router      |
+-------------------+        +-----------------------------+
```

**SOTA Gaps closed in this phase:**

| ID | Gap | Solution |
|----|-----|---------|
| G5 | No evaluation pipeline | `AgentEvalJob` CRD + Braintrust/PromptFoo backends |
| G6 | No multi-modal input | Streaming media router + multimodal agent CRD extension |
| G7 | No CLI tool governance | `CLIToolRegistry` + `CLIToolBinding` CRDs |

---

## Architecture: Phase 3 Components

```
+===================================================================+
|  INBOUND: HTTP / WebSocket / gRPC / RTMP / WebRTC                 |
+=============================+=====================================+
                              |
                    +---------v---------+
                    |   Kagent Gateway  |
                    |   (MCP v1 2025)   |   <-- single policy
                    |   + A2A v1.0      |       enforcement point
                    +---------+---------+
                              |
              +---------------+---------------+
              |                               |
    +---------v---------+         +-----------v---------+
    |   OPA Sidecar     |         |   Media Router      |
    |   Policy Engine   |         |   (Deepgram/ASR +   |
    |   default-deny    |         |    DALL-E / vision) |
    +---------+---------+         +-----------+---------+
              |                               |
    +---------v---------+         +-----------v---------+
    |   Agent           |         |   Multimodal Agent  |
    |   + CLI Tools     |         |   (image/audio/video|
    |   (CLIToolBinding)|         |    converted to text|
    +-------------------+         |    context via OTel)|
                                  +---------------------+

+===================================================================+
|  EVALUATION PIPELINE (side-car to deployment)                     |
|                                                                   |
|  +--------------------+   +------------------------------+       |
|  |  AgentEvalJob CRD  |   |  Braintrust / PromptFoo      |       |
|  |  - dataset ref     |   |  - runs eval harness         |       |
|  |  - pass threshold  |   |  - reports scores to CRD     |       |
|  |  - promotion gate  +-->+  - blocks prod promotion if  |       |
|  +--------------------+   |    score < threshold         |       |
|                            +------------------------------+       |
+===================================================================+
```

---

## Step 3.1 — Kagent MCP Gateway

**Why Kagent?** Principle P4 (Security by Construction) requires a single policy enforcement point for all tool calls. Kagent is the CNCF Kubernetes-native implementation of MCP v1 (spec date `2025-11-25`) and A2A v1.0. It provides: unified routing, rate limiting, and OPA policy hooks for every tool invocation. See [Gateway & Protocols](../docs/06-gateway-and-protocols/01-gateway-and-protocols.md).

**Why not build a custom gateway?** Kagent is Apache 2.0, maintained by CNCF, and implements both MCP and A2A. A custom gateway would require implementing protocol parsers for both specs — 2+ months of work that Kagent has already done.

```bash
# Install Kagent
helm repo add kagent https://kagent-dev.github.io/kagent/helm/charts/
helm repo update

helm upgrade --install kagent kagent/kagent \
  --namespace edgecore-system \
  --set replicaCount=2 \
  --set opa.enabled=true \
  --set opa.policySource=configmap \
  --wait
```

```yaml
# config/kagent/gateway-config.yaml
# WHY: Kagent routes all tool calls. Agents call tools via the gateway,
# not directly. The gateway enforces OPA policies before forwarding.
apiVersion: kagent.dev/v1alpha1
kind: Gateway
metadata:
  name: edgecore-gateway
  namespace: edgecore-system
spec:
  protocol: mcp
  mcpVersion: "2025-11-25"
  a2aVersion: "1.0"
  # Route to agents by namespace + name
  upstreamSelector:
    namespaceSelector:
      matchExpressions:
        - key: edgecore.io/agents-enabled
          operator: Exists
  # OPA policy hook: every tool call is evaluated before execution
  policyEngine:
    type: opa
    configMapRef:
      name: edgecore-opa-policies
      namespace: edgecore-system
```

#### OPA Policy: Default-Deny Tool Governance

```rego
# config/opa/tool-governance.rego
# WHY: OPA Rego default-deny means newly registered tools are BLOCKED
# until explicitly approved. This prevents accidental privilege escalation
# (OWASP A01: Broken Access Control) when new tools are added.
package edgecore.tools

import future.keywords.in

# Default deny all tool calls
default allow := false

# Allow if tool is in the approved list for this agent
allow if {
    input.action == "tool_call"
    input.agent_name in approved_tools[input.tool_name]
}

# Approved tool registry: tool_name -> set of allowed agent names
# Add entries here via GitOps (OPA policy ConfigMap update triggers reload)
approved_tools := {
    "read_file":    {"*"},          # wildcard: all agents
    "write_file":   {"coding-agent", "document-agent"},
    "exec_shell":   {"coding-agent"},  # restricted to coding agents
    "send_email":   {"communication-agent"},
    "http_request": {"*"},
}

# HITL gate: require human approval for irreversible actions
# Agents marked hitl.enabled=true must use the HITL API (Step 2.5)
# before calling these tools
requires_hitl[tool] if {
    tool in {"delete_file", "drop_table", "send_payment", "write_production_db"}
    input.tool_name == tool
}

deny_reason := msg if {
    not allow
    msg := sprintf("Tool '%s' not approved for agent '%s'",
        [input.tool_name, input.agent_name])
}
```

#### Verification

```bash
# Apply OPA policy
kubectl create configmap edgecore-opa-policies \
  --from-file=tool-governance.rego=config/opa/tool-governance.rego \
  -n edgecore-system --dry-run=client -o yaml | kubectl apply -f -

# Test: allowed tool call
curl -X POST http://localhost/kagent/tools/read_file \
  -H "X-Agent-Name: document-agent" \
  -d '{"path": "/data/report.txt"}'
# → 200 OK (allowed by OPA)

# Test: denied tool call
curl -X POST http://localhost/kagent/tools/exec_shell \
  -H "X-Agent-Name: document-agent" \
  -d '{"cmd": "ls"}'
# → 403 Forbidden: "Tool 'exec_shell' not approved for agent 'document-agent'"

# Test: HITL-required tool call
curl -X POST http://localhost/kagent/tools/delete_file \
  -H "X-Agent-Name: document-agent" \
  -d '{"path": "/data/important.txt"}'
# → 202 Accepted with approval_id (HITL flow started, agent paused)
```

- [ ] Kagent gateway deployed with OPA sidecar
- [ ] Default-deny policy loaded from ConfigMap
- [ ] Approved tool call returns 200 OK
- [ ] Unapproved tool call returns 403 with reason
- [ ] HITL-required tool call starts approval flow

---

## Step 3.2 — CLI Tool Registry (CLIToolRegistry + CLIToolBinding)

**Why platform-managed CLI tools?** Principle P1 (Framework Agnosticism) requires that CLI tools (bash scripts, REST APIs, database clients) are available to any agent framework without being bundled in the agent image. This eliminates image size explosion and centralizes security review of tool implementations. See [CLI Tools](../docs/11-cli-tools/01-cli-tools.md).

```bash
kubebuilder create api --group edgecore.io --version v1 \
  --kind CLIToolRegistry --resource --controller

kubebuilder create api --group edgecore.io --version v1 \
  --kind CLIToolBinding --resource --controller
```

```go
// operator/api/v1/clitoolregistry_types.go
type CLIToolRegistrySpec struct {
    // Tools is the list of CLI tools registered in this catalog
    Tools []CLIToolDefinition `json:"tools"`
}

type CLIToolDefinition struct {
    // Name is the unique identifier used in OPA policies and MCP registration
    // +kubebuilder:validation:Pattern=`^[a-z][a-z0-9_-]{1,62}$`
    Name string `json:"name"`

    // Description describes what the tool does (used in LLM tool schema)
    Description string `json:"description"`

    // Image is the OCI image containing the tool binary
    // WHY OCI image: tools are hermetically packaged with all deps;
    // no dependency drift between environments
    Image string `json:"image"`

    // Command is the entrypoint command within the image
    Command []string `json:"command"`

    // Schema is the JSON Schema for the tool's input parameters
    // Agents receive this schema in their tool list (MCP ToolInfo)
    Schema *runtime.RawExtension `json:"schema"`

    // SecurityContext restricts what the tool binary can do
    // WHY: each tool runs as non-root read-only fs by default
    SecurityContext *corev1.SecurityContext `json:"securityContext,omitempty"`
}
```

```go
// operator/api/v1/clitoolbinding_types.go
// CLIToolBinding wires a CLIToolRegistry entry to a specific AgentDeployment
// The operator injects the tool as a sidecar or shared volume
type CLIToolBindingSpec struct {
    // AgentDeploymentRef is the agent that gets access to these tools
    AgentDeploymentRef corev1.LocalObjectReference `json:"agentDeploymentRef"`

    // ToolRefs lists the tools from the registry to bind to this agent
    ToolRefs []CLIToolRef `json:"toolRefs"`
}

type CLIToolRef struct {
    // Registry is the CLIToolRegistry to pull the tool from
    Registry string `json:"registry"`

    // ToolName is the tool name within that registry
    ToolName string `json:"toolName"`

    // AllowWrite grants the tool write access to agent workspace volume
    // Default: false (read-only tool execution)
    // +kubebuilder:default=false
    AllowWrite bool `json:"allowWrite,omitempty"`
}
```

```yaml
# Example: Register a git CLI tool
apiVersion: edgecore.io/v1
kind: CLIToolRegistry
metadata:
  name: standard-tools
  namespace: edgecore-system
spec:
  tools:
    - name: git_clone
      description: "Clone a git repository into the agent workspace"
      image: "alpine/git:2.43"
      command: ["git", "clone"]
      schema:
        raw: |
          {
            "type": "object",
            "properties": {
              "url": {"type": "string", "description": "Repository URL"},
              "branch": {"type": "string", "description": "Branch name"}
            },
            "required": ["url"]
          }
      securityContext:
        runAsNonRoot: true
        runAsUser: 1000
        readOnlyRootFilesystem: true
        allowPrivilegeEscalation: false

    - name: kubectl_get
      description: "Read Kubernetes resources (read-only)"
      image: "bitnami/kubectl:1.30"
      command: ["kubectl", "get"]
      schema:
        raw: |
          {
            "type": "object",
            "properties": {
              "resource": {"type": "string"},
              "namespace": {"type": "string"},
              "name": {"type": "string"}
            },
            "required": ["resource"]
          }

---
# Bind tools to a specific coding agent
apiVersion: edgecore.io/v1
kind: CLIToolBinding
metadata:
  name: coding-agent-tools
  namespace: agents
spec:
  agentDeploymentRef:
    name: coding-agent
  toolRefs:
    - registry: standard-tools
      toolName: git_clone
      allowWrite: true
    - registry: standard-tools
      toolName: kubectl_get
      allowWrite: false
```

- [ ] `CLIToolRegistry` CRD deployed
- [ ] `CLIToolBinding` CRD deployed
- [ ] Tools injected into agent pods as ephemeral containers
- [ ] OPA policy updated to include tool names from registry
- [ ] Test: coding agent can run `git_clone` via tool call

---

## Step 3.3 — G5: Agent Evaluation Pipeline (AgentEvalJob CRD)

**Why evaluation before promotion?** A production agent that fails 30% of its tasks costs more in downstream damage than the compute it saves. The LangSmith evaluation suite, Braintrust, and PromptFoo all solve the same problem: run a structured set of test cases against an agent version and block promotion if the pass rate is too low. See [Agent Evaluation](../docs/16-evaluation/01-evaluation.md) and [SOTA Assessment § G5](../docs/00-sota-assessment/01-sota-assessment.md).

```bash
kubebuilder create api --group edgecore.io --version v1 \
  --kind AgentEvalJob --resource --controller
```

```go
// operator/api/v1/agentevaljob_types.go
type AgentEvalJobSpec struct {
    // AgentDeploymentRef is the agent version to evaluate
    AgentDeploymentRef corev1.LocalObjectReference `json:"agentDeploymentRef"`

    // Dataset references the eval dataset (S3 path or ConfigMap)
    Dataset EvalDatasetRef `json:"dataset"`

    // Backend selects the eval engine
    // +kubebuilder:validation:Enum=braintrust;promptfoo;custom
    Backend string `json:"backend"`

    // PassThreshold is the minimum score to pass (0.0–1.0)
    // +kubebuilder:validation:Minimum=0
    // +kubebuilder:validation:Maximum=1
    PassThreshold resource.Quantity `json:"passThreshold"`

    // PromoteOnPass: if true, operator moves agent to prod namespace on pass
    // +kubebuilder:default=false
    PromoteOnPass bool `json:"promoteOnPass,omitempty"`
}

type AgentEvalJobStatus struct {
    Phase   EvalPhase `json:"phase"`   // Pending | Running | Passed | Failed
    Score   *string   `json:"score,omitempty"`
    Message string    `json:"message,omitempty"`
    // Conditions follows the standard Kubernetes conditions pattern
    Conditions []metav1.Condition `json:"conditions,omitempty"`
}
```

```yaml
# Example eval job: run against 50 test cases, require 90% pass rate
apiVersion: edgecore.io/v1
kind: AgentEvalJob
metadata:
  name: coding-agent-eval-v2
  namespace: agents-staging
spec:
  agentDeploymentRef:
    name: coding-agent
  dataset:
    s3Ref:
      bucket: edgecore-evals
      key: datasets/coding-agent/v2-test-cases.jsonl
  backend: braintrust
  passThreshold: "0.90"
  promoteOnPass: true    # automatically promote to agents-prod on pass
```

```yaml
# Braintrust configuration (mounted as Secret)
# config/eval/braintrust-config.yaml
apiVersion: v1
kind: Secret
metadata:
  name: braintrust-credentials
  namespace: edgecore-system
type: Opaque
stringData:
  api-key: "${BRAINTRUST_API_KEY}"
  project-id: "${BRAINTRUST_PROJECT_ID}"
```

#### Eval operator reconciler sketch

```go
// When AgentEvalJob is created, operator:
// 1. Creates a Job that runs the eval harness
// 2. Watches the Job until completion
// 3. Parses the score from the Job output
// 4. Updates AgentEvalJob.Status with Pass/Fail
// 5. If PromoteOnPass=true AND Passed: copies AgentDeployment to prod namespace
func (r *AgentEvalJobReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
    var evalJob edgev1.AgentEvalJob
    if err := r.Get(ctx, req.NamespacedName, &evalJob); err != nil {
        return ctrl.Result{}, client.IgnoreNotFound(err)
    }

    switch evalJob.Status.Phase {
    case "":
        return ctrl.Result{}, r.startEval(ctx, &evalJob)
    case edgev1.EvalPhaseRunning:
        return r.checkEvalProgress(ctx, &evalJob)
    case edgev1.EvalPhasePassed:
        if evalJob.Spec.PromoteOnPass {
            return ctrl.Result{}, r.promoteAgent(ctx, &evalJob)
        }
    }
    return ctrl.Result{}, nil
}
```

- [ ] `AgentEvalJob` CRD deployed
- [ ] Braintrust credentials secret created
- [ ] Test eval job runs against sample dataset
- [ ] Score reported in `AgentEvalJob.status.score`
- [ ] Agent promoted on pass (if `promoteOnPass: true`)

---

## Step 3.4 — G6: Multi-Modal Input Routing

**Why multimodal?** Voice interfaces and image analysis are standard in ADK 2.0, LangGraph, and commercial platforms. Text-only agents cannot serve use cases like voice assistants, document OCR, or video analysis. See [Multimodal](../docs/17-multimodal/01-multimodal.md).

**Design:** The platform handles transcription/vision at the gateway layer so agents receive normalized text (or base64 image chunks). Agents do not need to implement media codecs.

```yaml
# config/multimodal/media-router.yaml
# WHY separate media router service: agents focus on reasoning, not codecs.
# The router converts audio → text and image → structured description
# before passing to the agent. This keeps agent images small and avoids
# bundling audio/video dependencies into every agent.
apiVersion: apps/v1
kind: Deployment
metadata:
  name: media-router
  namespace: edgecore-system
spec:
  replicas: 2
  selector:
    matchLabels:
      app: media-router
  template:
    spec:
      containers:
        - name: media-router
          image: ghcr.io/edgecore-io/media-router:0.1.0
          env:
            # ASR backend: Deepgram via LiteLLM (uses transcription API)
            - name: ASR_PROVIDER
              value: deepgram
            - name: LITELLM_PROXY_URL
              valueFrom:
                configMapKeyRef:
                  name: edgecore-platform-config
                  key: litellm-proxy-url
            # Vision backend: GPT-4o vision or Claude claude-opus-4-5
            - name: VISION_MODEL
              value: gpt-4o
          ports:
            - containerPort: 8080
```

```go
// operator/api/v1/agentdeployment_types.go (addition to spec)
// Add multimodal capabilities to AgentDeployment
type AgentDeploymentSpec struct {
    // ... existing fields ...

    // Multimodal enables multimodal input routing for this agent
    Multimodal *MultimodalSpec `json:"multimodal,omitempty"`
}

type MultimodalSpec struct {
    // Audio enables speech-to-text conversion at the gateway layer
    // Transcribed text is prepended to the user message
    Audio bool `json:"audio,omitempty"`

    // Vision enables image-to-text conversion at the gateway layer
    // Images are described and included in the user message context
    Vision bool `json:"vision,omitempty"`

    // Video enables frame extraction + captioning (expensive; use sparingly)
    Video bool `json:"video,omitempty"`
}
```

- [ ] Media router deployed
- [ ] Audio input → transcribed text injected into agent context
- [ ] Image input → image description injected into agent context
- [ ] `AgentDeployment.spec.multimodal` field added to CRD

---

## Phase 3 Success Criteria

All of the following must be true before Phase 4 begins:

- [ ] Kagent gateway deployed; all agent tool calls routed through it
- [ ] OPA default-deny policy active; unapproved tools return 403
- [ ] `CLIToolRegistry` and `CLIToolBinding` deployed; tools injected at runtime
- [ ] `AgentEvalJob` CRD deployed; eval job runs to completion with score
- [ ] Agent fails promotion if eval score < `passThreshold`
- [ ] Voice input (audio upload) transcribed and passed to agent as text
- [ ] Image input described and passed to agent as text context
- [ ] All SOTA gaps G5, G6, G7 closed (per SOTA Assessment checklist)

---

## What Phase 3 Does NOT Deliver (Intentionally)

| Feature | Why Deferred | Phase |
|---------|-------------|-------|
| Agent identity + Keycloak | Needs IdP setup | 4 |
| Delegated auth (TTS) | Needs Keycloak + SPIFFE | 4 |
| JuiceFS file state | Needs MinIO + BYOA | 5 |
| Full LGTM observability stack | Needs Grafana setup | 6 |
| Production eval datasets | Needs real agent runs | 6 |

---

*Previous:* [Phase 2 — State + SOTA Parity](./02-phase-2-state-parity.md)  
*Next:* [Phase 4 — Identity + Delegated Auth](./04-phase-4-identity.md)
