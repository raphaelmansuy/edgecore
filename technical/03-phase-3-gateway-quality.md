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
| G5 | No evaluation pipeline | `AgentEvalJob` CRD + Braintrust/PromptFoo/Phoenix backends |
| G6 | No multi-modal input | Streaming media router + Istio WebSocket + multimodal agent CRD extension |
| G7 | No WASM / Spin stateless tools | **Implemented in Phase 4 Step 4.5.** Phase 3 lays the prerequisite: `CLIToolRegistry` with `runtime: wasm-spin` field ready to receive Phase 4 WASM tools. |
| — | No CLI tool governance (G3 extension) | `CLIToolRegistry` + `CLIToolBinding` CRDs extend OPA governance to shell/binary tools |

> **⚠️ G7 Note:** The SOTA assessment defines G7 as WASM/Spin stateless tool execution, NOT CLI tool governance. CLI tool governance closes an extension of G3 (tool security). The full WASM G7 implementation is in [Phase 4 Step 4.5](./04-phase-4-identity.md). Phase 3's CLIToolRegistry pre-registers the `runtime: wasm-spin` type so the Phase 4 WASM tool support slot is reserved.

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
# Install Kagent v0.9+
# VERSION NOTE: v0.9.0 stable (SOTA May 2026) adds:
#   - bwrap sandbox: user-namespace isolation for MCP tool executors
#   - OIDC proxy auth: agent identity forwarded to upstream tools
#   - Token exchange for model auth: replaces hardcoded LLM API keys in routes
#   - SAP AI Core provider, golang-migrate DB schema management
# Ref: https://github.com/kagent-dev/kagent/releases/tag/v0.9.0
helm repo add kagent https://kagent-dev.github.io/kagent/helm/charts/
helm repo update

helm upgrade --install kagent kagent/kagent \
  --namespace edgecore-system \
  --version 0.9.x \
  --set replicaCount=2 \
  --set opa.enabled=true \
  --set opa.policySource=configmap \
  --set sandbox.bwrap.enabled=true \
  --set auth.oidcProxy.enabled=true \
  --set auth.tokenExchange.enabled=true \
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
  # MCP spec date `2025-11-25` (latest stable, Linux Foundation).
  # New in 2025-11-25: Tasks API (long-running async tasks),
  #   icons metadata for tool discovery, OIDC Discovery for auth,
  #   incremental OAuth scope consent. All backwards-compatible.
  # NOTE: MCP uses date-based version strings, not semver.
  mcpVersion: "2025-11-25"
  # A2A v1.0.0 (Linux Foundation, 2026-03-12).
  # Key additions: PKCE + device code flows, mTLS in SecuritySchemes,
  # LF proto package prefix (breaking for generated clients — regenerate stubs).
  a2aVersion: "1.0"
  a2aConfig:
    # Enable PKCE for A2A agent-to-agent auth flows
    pkce:
      enabled: true
    # mTLS in SecuritySchemes: Kagent presents SPIFFE SVID to upstream A2A agents
    mtls:
      enabled: true
      spiffeSocketPath: /var/run/spire/sockets/agent.sock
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

    // Runtime selects the execution environment for this tool.
    // shell: run Command in an OCI image (default)
    // openapi: auto-generate tool from OpenAPI spec (no image needed)
    // wasm-spin: WASM/Spin stateless sandbox (Phase 4 implements this)
    // +kubebuilder:validation:Enum=shell;openapi;wasm-spin
    // +kubebuilder:default=shell
    Runtime string `json:"runtime,omitempty"`

    // Image is the OCI image containing the tool binary (runtime: shell only)
    Image string `json:"image,omitempty"`

    // Command is the entrypoint command within the image (runtime: shell only)
    Command []string `json:"command,omitempty"`

    // OpenAPISpec configures the tool from an OpenAPI 3.x specification (runtime: openapi)
    // WHY: ADK 2.0 introduces native OpenAPI tool support. EdgeCore exposes this
    // via CLIToolRegistry so any framework can use REST APIs as first-class tools.
    OpenAPISpec *OpenAPIToolSpec `json:"openApiSpec,omitempty"`

    // Schema is the JSON Schema for the tool's input parameters
    // Agents receive this schema in their tool list (MCP ToolInfo)
    Schema *runtime.RawExtension `json:"schema,omitempty"`

    // SecurityContext restricts what the tool binary can do
    SecurityContext *corev1.SecurityContext `json:"securityContext,omitempty"`
}

type OpenAPIToolSpec struct {
    // SpecURL is the URL of the OpenAPI 3.x spec (JSON or YAML)
    // The platform fetches, validates, and caches the spec at deploy time.
    SpecURL string `json:"specUrl"`

    // OperationIDs is an allowlist of operation IDs to expose as tools.
    // If empty, all operations are exposed.
    OperationIDs []string `json:"operationIds,omitempty"`

    // BaseURL overrides the server URL from the spec
    BaseURL string `json:"baseUrl,omitempty"`

    // AuthSecretRef references a Secret with `Authorization` or API key headers
    AuthSecretRef *corev1.SecretKeySelector `json:"authSecretRef,omitempty"`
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

    # OpenAPI tool — native REST API from spec (ADK 2.0 equivalent feature)
    # No image required: platform auto-generates the tool from the spec.
    - name: weather_api
      description: "Get current weather for a city via Weather API"
      runtime: openapi
      openApiSpec:
        specUrl: "https://api.weatherapi.com/openapi.json"
        operationIds: ["current.json"]   # expose only this operation
        baseUrl: "https://api.weatherapi.com/v1"
        authSecretRef:
          name: weather-api-credentials
          key: api-key

    # WASM runtime slot — reserved for Phase 4 WASM/Spin implementation (G7)
    # Phase 3 registers the type; Phase 4 adds the containerd-shim-spin runtime.
    # runtime: wasm-spin    ← uncomment in Phase 4 Step 4.5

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

- [ ] `CLIToolRegistry` CRD deployed with `runtime` field (shell / openapi / wasm-spin)
- [ ] `CLIToolBinding` CRD deployed
- [ ] Tools injected into agent pods as ephemeral containers
- [ ] OPA policy updated to include tool names from registry
- [ ] Test: coding agent can run `git_clone` via tool call (runtime: shell)
- [ ] Test: `weather_api` tool auto-generated from OpenAPI spec (runtime: openapi)
- [ ] `wasm-spin` runtime type reserved in CRD schema (implementation in Phase 4 Step 4.5)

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

    // Backend selects the eval engine.
    // braintrust: Braintrust AI (hosted eval platform)
    // promptfoo:  PromptFoo (open-source, self-hosted)
    // phoenix:    Arize Phoenix (open-source, OTel-native)
    // custom:     bring-your-own scorer via container image
    // +kubebuilder:validation:Enum=braintrust;promptfoo;phoenix;custom
    Backend string `json:"backend"`

    // EvalMode selects the evaluation methodology.
    // golden-dataset:   compare against ground-truth expected outputs (default)
    // llm-as-judge:     use an LLM to score responses (no ground truth needed)
    // user-simulation:  run simulated multi-turn user conversations
    // +kubebuilder:validation:Enum=golden-dataset;llm-as-judge;user-simulation
    // +kubebuilder:default=golden-dataset
    EvalMode string `json:"evalMode,omitempty"`

    // UserSimulationConfig configures simulated user conversations (EvalMode: user-simulation)
    // WHY: ADK 2.0 introduces User Simulation eval. EdgeCore adapts this for any framework.
    // Roadblock mitigation: no human annotation needed for initial eval coverage.
    UserSimulation *UserSimulationConfig `json:"userSimulation,omitempty"`

    // PassThreshold is the minimum score to pass (0.0–1.0)
    // +kubebuilder:validation:Minimum=0
    // +kubebuilder:validation:Maximum=1
    PassThreshold resource.Quantity `json:"passThreshold"`

    // PromoteOnPass: if true, operator moves agent to prod namespace on pass
    // +kubebuilder:default=false
    PromoteOnPass bool `json:"promoteOnPass,omitempty"`
}

type UserSimulationConfig struct {
    // SimulatorModel is the LLM model used to simulate the user
    // +kubebuilder:default="claude-sonnet-4"
    SimulatorModel string `json:"simulatorModel"`

    // Personas is a list of user personas to simulate
    // Each persona gets `TurnsPerPersona` simulated turns with the agent
    Personas []UserPersona `json:"personas"`

    // TurnsPerPersona is the number of conversation turns per persona
    // +kubebuilder:default=5
    TurnsPerPersona int `json:"turnsPerPersona,omitempty"`

    // SuccessCriteria is natural language goal (evaluated by LLM-as-judge)
    // Example: "User achieves their stated goal within 5 turns"
    SuccessCriteria string `json:"successCriteria"`
}

type UserPersona struct {
    // Name is a label for this persona (e.g., "confused_new_user")
    Name string `json:"name"`
    // SystemPrompt instructs the simulator LLM to act as this persona
    SystemPrompt string `json:"systemPrompt"`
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

---
# Eval using LLM-as-judge (no ground truth dataset needed — start here)
# SOTA Roadblock Mitigation: "Ground truth is expensive to create"
# → Start with LLM-as-judge; graduate to golden dataset when you have real runs.
apiVersion: edgecore.io/v1
kind: AgentEvalJob
metadata:
  name: customer-support-agent-eval
  namespace: agents-staging
spec:
  agentDeploymentRef:
    name: customer-support-agent
  dataset:
    s3Ref:
      bucket: edgecore-evals
      key: datasets/customer-support/scenarios.jsonl
  backend: phoenix            # Arize Phoenix: open-source, OTel-native
  evalMode: llm-as-judge      # LLM evaluates quality, not exact match
  passThreshold: "0.80"

---
# Eval using User Simulation (ADK 2.0 User Simulation equivalent, framework-agnostic)
# Simulates real multi-turn conversations with different user personas.
# No dataset needed: the simulator LLM generates the user turns dynamically.
apiVersion: edgecore.io/v1
kind: AgentEvalJob
metadata:
  name: booking-agent-user-sim
  namespace: agents-staging
spec:
  agentDeploymentRef:
    name: booking-agent
  dataset:
    inline: '[]'              # empty dataset; user simulation generates its own inputs
  backend: promptfoo
  evalMode: user-simulation
  userSimulation:
    simulatorModel: "claude-sonnet-4"
    turnsPerPersona: 8
    successCriteria: "User successfully books a reservation within 5 turns"
    personas:
      - name: "tech_savvy_user"
        systemPrompt: "You are a tech-savvy user who knows exactly what you want and asks precise questions."
      - name: "confused_new_user"
        systemPrompt: "You are a first-time user, unsure about the process, and ask vague follow-up questions."
      - name: "impatient_user"
        systemPrompt: "You are in a hurry and get frustrated if the agent asks too many clarifying questions."
  passThreshold: "0.75"
```

#### Eval Ramp Strategy: Starting Without Ground Truth

> **⚠️ Roadblock Mitigation** ([SOTA § 8](../docs/00-sota-assessment/01-sota-assessment.md)): Creating ground-truth eval datasets requires annotators and time. The graduated approach:

```
Phase 3.3a: LLM-as-judge (start immediately, no dataset)
            backend: phoenix or braintrust
            evalMode: llm-as-judge
            → Quick coverage; may have false positives

Phase 3.3b: User simulation (parallel track, auto-generated)
            evalMode: user-simulation
            → Tests multi-turn quality without human annotation

Phase 3.3c: Golden dataset (6+ months in, from accumulated runs)
            evalMode: golden-dataset
            → Highest confidence; requires 50+ validated examples per task

All three run in the same AgentEvalJob CRD — no code changes, just spec changes.
```

#### Eval Backend Configuration

```yaml
# Phoenix (Arize Phoenix — open-source, OTel-native, self-hosted)
# WHY Phoenix as alternative to Braintrust: 100% open-source, no API key,
# integrates directly with OTel trace data that EdgeCore already emits.
apiVersion: v1
kind: Secret
metadata:
  name: phoenix-config
  namespace: edgecore-system
stringData:
  endpoint: "http://phoenix.edgecore-system.svc.cluster.local:6006"
  # No API key for self-hosted Phoenix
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

- [ ] `AgentEvalJob` CRD deployed with `backend`, `evalMode`, `userSimulation` fields
- [ ] Braintrust credentials secret created
- [ ] Phoenix deployed in-cluster (self-hosted, OTel-native)
- [ ] Test eval job (golden-dataset mode) runs against sample dataset
- [ ] Test eval job (llm-as-judge mode) runs without dataset
- [ ] Test eval job (user-simulation mode) generates multi-turn conversations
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

#### WebSocket / Istio EnvoyFilter for Real-Time Audio Streaming

> **⚠️ Roadblock Mitigation** ([SOTA § 8](../docs/00-sota-assessment/01-sota-assessment.md)): WebRTC/WebSocket routing is complex in Kubernetes because Envoy sidecars buffer HTTP/1.1 but WebSocket frames must stream bidirectionally. The mitigation: use Istio EnvoyFilter to enable WebSocket upgrade pass-through; do NOT use WebRTC in the first release (too much operational complexity).

> **⚠️ FAQ Implementation Guidance** ([SOTA § 9](../docs/00-sota-assessment/01-sota-assessment.md)): Agents MUST NOT call Gemini Live API or OpenAI Realtime API directly. They MUST call the EdgeCore Audio Streaming API (`POST /v1/audio/stream`). The Media Router routes to the appropriate backend (Gemini Live, OpenAI Realtime, Deepgram, or local Whisper). This is the LLM Gateway pattern applied to audio — backend is swappable without agent code changes.

```yaml
# config/multimodal/websocket-envoyfilter.yaml
# WHY EnvoyFilter: Istio's default VirtualService routes only terminate-and-forward
# HTTP connections. WebSocket requires an upgrade path that keeps the connection open.
# This EnvoyFilter configures the sidecar to pass-through WebSocket upgrades.
apiVersion: networking.istio.io/v1alpha3
kind: EnvoyFilter
metadata:
  name: websocket-upgrade-passthrough
  namespace: edgecore-system
spec:
  workloadSelector:
    labels:
      app: media-router
  configPatches:
    - applyTo: NETWORK_FILTER
      match:
        context: SIDECAR_INBOUND
        listener:
          filterChain:
            filter:
              name: "envoy.filters.network.http_connection_manager"
      patch:
        operation: MERGE
        value:
          typed_config:
            "@type": type.googleapis.com/envoy.extensions.filters.network.http_connection_manager.v3.HttpConnectionManager
            # Allow WebSocket upgrades through the sidecar
            upgrade_configs:
              - upgrade_type: websocket
```

```yaml
# Istio VirtualService: route WebSocket connections to media-router
# /v1/audio/stream → media-router:8080 (WebSocket)
# All other /api/v1/ → edgecore-gateway (HTTP)
apiVersion: networking.istio.io/v1alpha3
kind: VirtualService
metadata:
  name: edgecore-ingress
  namespace: edgecore-system
spec:
  hosts:
    - "*"
  gateways:
    - istio-system/edgecore-gateway
  http:
    # WebSocket audio streaming route (before default catch-all)
    - match:
        - uri:
            prefix: /v1/audio/stream
          headers:
            upgrade:
              exact: websocket
      route:
        - destination:
            host: media-router.edgecore-system.svc.cluster.local
            port:
              number: 8080
      # Critical: do NOT set timeout for streaming WebSocket connections
      timeout: 0s
    # Default HTTP route
    - match:
        - uri:
            prefix: /
      route:
        - destination:
            host: kagent.edgecore-system.svc.cluster.local
            port:
              number: 8080
```

- [ ] Media router deployed
- [ ] Istio EnvoyFilter for WebSocket upgrade pass-through applied
- [ ] VirtualService routes `/v1/audio/stream` to media-router with `timeout: 0s`
- [ ] Audio input → transcribed text injected into agent context (via `/v1/audio/stream`)
- [ ] Image input → image description injected into agent context
- [ ] `AgentDeployment.spec.multimodal` field added to CRD
- [ ] Agents call `/v1/audio/stream` NOT Gemini Live / OpenAI Realtime directly

---

## Phase 3 Roadblocks & Mitigations

| Roadblock | Root Cause | Mitigation |
|-----------|-----------|-----------|
| **Ground truth for evals is expensive** | Human annotation takes weeks | Start with `evalMode: llm-as-judge` (no dataset needed); graduate to `user-simulation` (auto-generated); add golden dataset after 100+ production runs. |
| **WebSocket in Kubernetes is broken by default** | Envoy sidecar buffers HTTP connections | Istio EnvoyFilter for WebSocket upgrade pass-through (see Step 3.4 config above). Pin to WebSocket only; defer WebRTC to Phase 6+. |
| **Agent calls Gemini Live directly (bypassing gateway)** | Agent code calls provider SDK directly | Policy: agents MUST use `AUDIO_API_URL` env var. Media Router normalizes all audio backends. OPA policy can block direct provider API access from agent pods. |
| **OPA policy ConfigMap update races with in-flight requests** | ConfigMap update is not atomic | OPA bundle reloads are atomic; in-flight requests complete under the old policy. New policies take effect within 500ms (OPA bundle reload interval). |
| **Eval job races with production traffic at promotion** | Both versions active during promotion | Use blue/green namespace swap: new version gets namespace `agents-staging` → health check passes → copy to `agents-prod` → delete from staging. No overlap. |
| **Proprietary eval framework temptation** | "We can build it better" | FAQ (SOTA § 9): Do NOT build a proprietary eval framework. Integrate with Braintrust/PromptFoo/Phoenix. EdgeCore's job is infra, not eval logic. |

---

## Phase 3 Success Criteria

All of the following must be true before Phase 4 begins:

- [ ] Kagent v0.9+ gateway deployed; all agent tool calls routed through it
- [ ] OPA default-deny policy active; unapproved tools return 403
- [ ] `CLIToolRegistry` and `CLIToolBinding` deployed; tools injected at runtime
- [ ] OpenAPI tool type (`runtime: openapi`) generates tool from spec automatically
- [ ] `AgentEvalJob` CRD deployed; eval job runs to completion with score
- [ ] Agent fails promotion if eval score < `passThreshold`
- [ ] All three eval modes work: golden-dataset, llm-as-judge, user-simulation
- [ ] Voice input transcribed via `/v1/audio/stream` API; passed to agent as text
- [ ] Image input described and passed to agent as text context
- [ ] WebSocket EnvoyFilter applied; no timeout on audio streaming connections
- [ ] A2A v1.0.0 PKCE flows configured in Kagent gateway
- [ ] All SOTA gaps G5, G6 closed; G7 prereq (wasm-spin type) reserved in CRD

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
