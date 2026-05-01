# 02 — Phase 2: State + SOTA Parity

> **Duration:** ~8 weeks  
> **Prerequisite:** [Phase 1](./01-phase-1-core-operator.md) fully deployed and verified.  
> **Goal:** Agents can persist state across restarts; idle agents cost $0; all four SOTA gaps (G1–G4) are closed.
>
> **Cross-refs (docs/):** [Architecture § Phase 2](../docs/03-architecture/01-architecture-overview.md) | [Memory & State](../docs/07-memory-and-state/01-memory-and-state.md) | [Agent Frameworks § Ambient](../docs/04-agent-frameworks/01-agent-frameworks.md) | [SOTA Assessment G1–G4](../docs/00-sota-assessment/01-sota-assessment.md) | [Roadmap § Phase 2](../docs/10-roadmap/01-roadmap.md)
>
> **Cross-refs (technical/):** [WHY & Principles](./00-why-first-principles.md) | [← Phase 1](./01-phase-1-core-operator.md) | [Phase 3 →](./03-phase-3-gateway-quality.md)

---

## WHY This Phase Exists

Phase 1 deploys agents in MicroVMs. But a Phase-1 agent is an amnesiac — restart it and it loses everything. A Phase-1 agent costs money even when nobody is using it. A Phase-1 agent cannot be triggered by events. These are enterprise adoption blockers.

Phase 2 closes four SOTA gaps identified in the [SOTA Assessment](../docs/00-sota-assessment/01-sota-assessment.md):

```
+----+------------------------------+---------+----------------------------------+
| ID | Gap                          | Severity| What We Build                    |
+----+------------------------------+---------+----------------------------------+
| G1 | No ambient/event-driven agents| CRITICAL| AmbientAgentTrigger CRD          |
|    |                              |         | Dapr Pub/Sub → agent wake-up     |
+----+------------------------------+---------+----------------------------------+
| G2 | No LLM gateway / model router| HIGH    | LiteLLM Proxy + ModelCatalogEntry|
|    |                              |         | CRD + budget tracking            |
+----+------------------------------+---------+----------------------------------+
| G3 | No Human-in-the-Loop (HITL)  | HIGH    | HITL pause/resume primitive      |
|    |                              |         | in AgentDeployment spec          |
+----+------------------------------+---------+----------------------------------+
| G4 | No context compression       | MEDIUM  | Platform-side summarization gate |
|    |                              |         | + Artifacts API (S3-backed)      |
+----+------------------------------+---------+----------------------------------+
```

Plus the infrastructure foundations:

```
+---------------------------+-----------------------------------------+
| Foundation                | What We Build                           |
+---------------------------+-----------------------------------------+
| State persistence         | Dapr v1.14 + Redis-backed session store |
| Scale-to-zero             | KEDA v2.15 + HTTP + Dapr triggers       |
| Event bus                 | NATS JetStream (Dapr pub/sub backend)   |
+---------------------------+-----------------------------------------+
```

---

## Architecture: Phase 2 Components

```
+===================================================================+
|  EXTERNAL TRIGGERS                                                |
|  Webhooks | Cron | Kafka/NATS | EventBridge | Dapr Pub/Sub       |
+=========+=========================================================+
          |
          v
+=========+=========================================================+
|  EVENT PLANE (new in Phase 2)                                     |
|                                                                   |
|  +------------------------+   +-----------------------------+    |
|  |  NATS JetStream        |   |  AmbientAgentTrigger CRD    |    |
|  |  (Dapr pub/sub backend)|   |  (reconciler watches CRD,   |    |
|  |  Topics:               |   |   creates Dapr Subscription |    |
|  |   agent.triggers.*     |   |   + Knative EventSource)    |    |
|  |   agent.results.*      |   +-----------------------------+    |
|  +------------------------+                                      |
+===================================================================+
          |
          v
+===================================================================+
|  LLM GATEWAY (new in Phase 2)                                     |
|                                                                   |
|  +------------------------+   +-----------------------------+    |
|  |  LiteLLM Proxy         |   |  ModelCatalogEntry CRD      |    |
|  |  100+ LLM providers    |   |  - Approved model list      |    |
|  |  Unified /v1/chat API  |   |  - Budget limits per model  |    |
|  |  Rate limiting         |   |  - Fallback chain           |    |
|  |  Cost tracking         |   +-----------------------------+    |
|  +------------------------+                                      |
+===================================================================+
          |
          v (agents call LiteLLM, not LLM APIs directly)
+===================================================================+
|  COMPUTE PLANE (Phase 1) + State Plane (Phase 2)                  |
|                                                                   |
|  +----------------------------+  +-----------------------------+  |
|  |  MicroVM (agent)           |  |  Dapr Sidecar (per pod)     |  |
|  |                            |  |  POST /v1.0/state/sessions  |  |
|  |  LLM call → LiteLLM proxy  |  |  GET  /v1.0/state/sessions  |  |
|  |  State → Dapr sidecar      |  |  POST /v1.0/publish/        |  |
|  |  HITL → platform webhook   |  |                             |  |
|  +----------------------------+  +-----------------------------+  |
|                                          |                        |
|                              +-----------v-----------+            |
|                              |  Redis Cluster        |            |
|                              |  (session store)      |            |
|                              |  AOF persistence      |            |
|                              +------------------+----+            |
+===================================================================+
```

---

## Step 2.1 — Dapr Installation and Session Store

**Why Dapr?** Principle P5 (DRY Infrastructure) requires that state is provided once by the platform, not re-implemented per framework. Dapr abstracts Redis, PostgreSQL, and CosmosDB behind one API. See [Memory & State § Why Dapr?](../docs/07-memory-and-state/01-memory-and-state.md).

```bash
# Add Dapr Helm repo
helm repo add dapr https://dapr.github.io/helm-charts/
helm repo update

# Install Dapr v1.14 into the cluster
# WHY --set global.logLevel=warn: reduce log volume in production;
#     tracing is via OTel, not Dapr internal logs
helm upgrade --install dapr dapr/dapr \
  --namespace dapr-system --create-namespace \
  --version 1.14.x \
  --set global.logLevel=warn \
  --set global.ha.enabled=true \
  --wait

# Verify Dapr is ready
kubectl get pods -n dapr-system
# → dapr-operator, dapr-placement, dapr-sidecar-injector, dapr-dashboard all Running
```

#### Deploy Redis (session store backend)

```bash
# WHY Bitnami Redis? Bitnami's chart is well-maintained and includes
# AOF persistence configuration out of the box.
helm repo add bitnami https://charts.bitnami.com/bitnami
helm upgrade --install redis bitnami/redis \
  --namespace edgecore-system \
  --set auth.existingSecret=redis-credentials \
  --set auth.existingSecretPasswordKey=password \
  --set master.persistence.enabled=true \
  --set master.persistence.size=8Gi \
  --set replica.replicaCount=2 \
  --set master.configuration="appendonly yes\nappendfsync everysec"
```

```yaml
# config/dapr/components/agent-sessions.yaml
# WHY state.redis: lowest latency for session state (<1ms in-cluster).
# For regulated environments that require SQL query access, swap to
# state.postgresql without changing agent code (Dapr abstraction).
apiVersion: dapr.io/v1alpha1
kind: Component
metadata:
  name: agent-sessions
  namespace: edgecore-system
spec:
  type: state.redis
  version: v1
  metadata:
    - name: redisHost
      value: "redis-master.edgecore-system.svc.cluster.local:6379"
    - name: redisPassword
      secretKeyRef:
        name: redis-credentials
        key: password
    - name: ttlInSeconds
      value: "604800"       # 7 days default session TTL
    - name: enableTLS
      value: "true"
    - name: actorStateStore
      value: "true"
```

#### Allow Dapr traffic in NetworkPolicy

```yaml
# config/network-policy/allow-dapr.yaml
apiVersion: networking.k8s.io/v1
kind: NetworkPolicy
metadata:
  name: allow-dapr-sidecar
  namespace: agents
spec:
  podSelector:
    matchLabels:
      app.kubernetes.io/managed-by: edgecore-operator
  policyTypes:
    - Egress
    - Ingress
  egress:
    - to:
        - namespaceSelector:
            matchLabels:
              kubernetes.io/metadata.name: dapr-system
      ports:
        - protocol: TCP
          port: 3500    # Dapr HTTP
        - protocol: TCP
          port: 50001   # Dapr gRPC
  ingress:
    # Allow Dapr sidecar injector to inject the sidecar
    - from:
        - namespaceSelector:
            matchLabels:
              kubernetes.io/metadata.name: dapr-system
```

#### Verification

```bash
# Deploy a test agent with Dapr annotation (already in Phase 1 agent template)
# Verify sidecar is injected
kubectl get pod -n agents -l edgecore.io/agent=hello-agent \
  -o jsonpath='{.items[0].spec.containers[*].name}'
# → agent daprd (sidecar injected)

# Test state save/load via Dapr HTTP API
kubectl port-forward -n agents svc/hello-agent 3500:3500 &

# Save state
curl -X POST http://localhost:3500/v1.0/state/agent-sessions \
  -H "Content-Type: application/json" \
  -d '[{"key": "test-session", "value": {"turn": 1, "history": []}}]'
# → 204 No Content

# Load state
curl http://localhost:3500/v1.0/state/agent-sessions/test-session
# → {"turn": 1, "history": []}
```

- [ ] Dapr v1.14 deployed with HA enabled
- [ ] Redis deployed with AOF persistence
- [ ] `agent-sessions` Dapr Component deployed
- [ ] Dapr sidecar appears in agent pods (two containers in pod)
- [ ] State save/load via Dapr HTTP API succeeds

---

## Step 2.2 — KEDA Scale-to-Zero

**Why KEDA?** Principle P3 (Scale-to-Zero by Default) requires that agents cost $0 when idle. KEDA is the CNCF-standard event-driven autoscaler. It supports HTTP-based scaling (wake agent when request arrives) and Dapr queue scaling (wake agent when pub/sub message arrives).

```bash
helm repo add kedacore https://kedacore.github.io/charts
helm repo update

helm upgrade --install keda kedacore/keda \
  --namespace keda --create-namespace \
  --version 2.15.x \
  --wait

# Install KEDA HTTP Add-on for HTTP-triggered scale-to-zero
helm upgrade --install http-add-on kedacore/keda-add-ons-http \
  --namespace keda \
  --version 0.8.x \
  --wait
```

#### ScaledObject for AgentDeployment (reconciler adds this)

The operator's AgentDeployment reconciler creates a `ScaledObject` alongside the `Deployment`:

```go
// operator/internal/controller/agentdeployment_controller.go (addendum)

func (r *AgentDeploymentReconciler) reconcileScaledObject(
    ctx context.Context,
    agent *edgev1.AgentDeployment,
) error {
    so := &kedav1alpha1.ScaledObject{
        ObjectMeta: metav1.ObjectMeta{
            Name:      agent.Name + "-scaler",
            Namespace: agent.Namespace,
            OwnerReferences: []metav1.OwnerReference{
                *metav1.NewControllerRef(agent,
                    edgev1.GroupVersion.WithKind("AgentDeployment")),
            },
        },
        Spec: kedav1alpha1.ScaledObjectSpec{
            ScaleTargetRef: &kedav1alpha1.ScaleTarget{
                Name: agent.Name,
            },
            // WHY 0: True scale-to-zero per Principle P3.
            // Agent is completely stopped when idle. MicroVM pool (Phase 5)
            // pre-warms replacements to avoid cold start penalty.
            MinReplicaCount: ptr.To(int32(0)),
            MaxReplicaCount: ptr.To(agent.Spec.Scaling.MaxReplicas),
            // Cooldown: 30s before scaling down (avoid thrashing)
            CooldownPeriod: ptr.To(int32(30)),
            Triggers: []kedav1alpha1.ScaleTriggers{
                {
                    // HTTP trigger: scale from 0 when HTTP request arrives
                    // The KEDA HTTP Add-on handles request queuing during scale-up
                    Type: "http",
                    Metadata: map[string]string{
                        "url": fmt.Sprintf(
                            "http://%s.%s.svc.cluster.local:8080",
                            agent.Name, agent.Namespace,
                        ),
                        "targetPendingRequests": "5",
                    },
                },
                {
                    // Dapr trigger: scale from 0 when pub/sub message arrives (G1)
                    Type: "dapr",
                    Metadata: map[string]string{
                        "components-name":    "agent-events",
                        "topic":              "agent." + agent.Name + ".trigger",
                        "messageCount":       "1",
                        "namespace":          agent.Namespace,
                    },
                },
            },
        },
    }
    // Server-side apply
    return r.Patch(ctx, so, client.Apply, client.FieldOwner("edgecore-operator"), client.ForceOwnership)
}
```

#### Verification

```bash
# Verify ScaledObject was created by operator
kubectl get scaledobjects -n agents
# → hello-agent-scaler   True   0/3   0   hello-agent

# Verify agent scales to 0 after cooldown
kubectl scale deployment hello-agent -n agents --replicas=0  # simulate idle
kubectl get pods -n agents -l edgecore.io/agent=hello-agent
# → No resources found (scaled to 0)

# Verify agent wakes on HTTP request
curl -s http://hello-agent.agents.svc.cluster.local:8080/health
# → Takes ~250ms (cold start), then returns {"status": "ok"}

# Verify agent is back to 1 replica
kubectl get pods -n agents -l edgecore.io/agent=hello-agent
# → hello-agent-xxx   Running
```

- [ ] KEDA + HTTP Add-on deployed
- [ ] `ScaledObject` created by operator for each AgentDeployment
- [ ] Agent scales to 0 after 30s cooldown
- [ ] Agent wakes within 500ms of HTTP request
- [ ] Cost at idle: 0 pods running = 0 compute cost

---

## Step 2.3 — G2: LLM Gateway (LiteLLM Proxy + ModelCatalogEntry CRD)

**Why a gateway?** Without a gateway, agents hardcode LLM API keys, bypass rate limits, accumulate uncapped costs, and cannot switch models. The LiteLLM Proxy solves all of these at once. See [SOTA Assessment § G2](../docs/00-sota-assessment/01-sota-assessment.md).

**Why LiteLLM and not a custom proxy?** LiteLLM has 100+ provider integrations, a production-grade codebase, and is Apache 2.0 licensed. Building a custom proxy would take 3x longer and miss edge cases that LiteLLM has already solved.

```yaml
# config/llm-gateway/litellm-config.yaml
# WHY: All agent LLM calls go through this proxy.
# Agents set LITELLM_PROXY_URL env var and call the standard OpenAI API.
# The proxy handles: routing, rate limits, cost tracking, fallback chains.
model_list:
  # Priority 1: Anthropic Claude (primary)
  - model_name: claude-sonnet-4
    litellm_params:
      model: anthropic/claude-sonnet-4-5
      api_key: "os.environ/ANTHROPIC_API_KEY"
      # Rate limit: prevent any one agent from exhausting quota
      rpm: 100
      tpm: 200000

  # Priority 2: OpenAI GPT-4o (fallback)
  - model_name: gpt-4o
    litellm_params:
      model: openai/gpt-4o
      api_key: "os.environ/OPENAI_API_KEY"
      rpm: 60
      tpm: 100000

  # Priority 3: Local vLLM (air-gap / cost)
  - model_name: local-llama
    litellm_params:
      model: openai/meta-llama-3-70b
      # vLLM server in cluster (Phase 5 adds BYOA model hosting)
      api_base: "http://vllm-server.edgecore-system.svc.cluster.local:8000/v1"
      api_key: "none"

general_settings:
  # Every LLM call is traced via OTel
  otel_exporter_otlp_endpoint: "http://otel-collector.edgecore-system.svc.cluster.local:4317"

  # Virtual key prefix per agent namespace for cost attribution
  # Key format: sk-{namespace}-{agent-name}-{hash}
  master_key: "os.environ/LITELLM_MASTER_KEY"

  # Spend tracking: per-key budget enforcement
  spend_logs: true
  database_url: "postgresql://litellm:${LITELLM_DB_PASSWORD}@postgres.edgecore-system.svc.cluster.local:5432/litellm"
```

```yaml
# config/llm-gateway/deployment.yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: litellm-proxy
  namespace: edgecore-system
spec:
  replicas: 2
  selector:
    matchLabels:
      app: litellm-proxy
  template:
    metadata:
      labels:
        app: litellm-proxy
    spec:
      containers:
        - name: litellm
          image: ghcr.io/berriai/litellm:main-latest
          ports:
            - containerPort: 4000
          env:
            - name: LITELLM_MASTER_KEY
              valueFrom:
                secretKeyRef:
                  name: litellm-secrets
                  key: master-key
            - name: ANTHROPIC_API_KEY
              valueFrom:
                secretKeyRef:
                  name: llm-api-keys
                  key: anthropic
            - name: OPENAI_API_KEY
              valueFrom:
                secretKeyRef:
                  name: llm-api-keys
                  key: openai
          args:
            - "--config"
            - "/etc/litellm/config.yaml"
            - "--port"
            - "4000"
          volumeMounts:
            - name: config
              mountPath: /etc/litellm
      volumes:
        - name: config
          configMap:
            name: litellm-config
```

#### ModelCatalogEntry CRD

```bash
kubebuilder create api \
  --group edgecore.io \
  --version v1 \
  --kind ModelCatalogEntry \
  --resource --controller
```

```go
// operator/api/v1/modelcatalogentry_types.go
// WHY: The CRD is the operator's knowledge of which LLM models exist.
// Agents query this to get the LITELLM_PROXY_URL and approved model names.
// This prevents agents from calling unapproved or expensive models.
type ModelCatalogEntrySpec struct {
    // Provider is the LLM provider name (matches LiteLLM model_list entry)
    Provider string `json:"provider"`

    // ModelName is the canonical model name as exposed by LiteLLM
    // Agents use this name in their LLM API calls
    ModelName string `json:"modelName"`

    // MaxMonthlyBudgetUSD is the per-agent-namespace monthly spend cap
    // +kubebuilder:validation:Minimum=0
    MaxMonthlyBudgetUSD *resource.Quantity `json:"maxMonthlyBudgetUSD,omitempty"`

    // Approved indicates this model is cleared for production use
    // +kubebuilder:default=false
    Approved bool `json:"approved"`

    // AllowedNamespaces limits which namespaces can use this model
    // Empty = all namespaces allowed
    AllowedNamespaces []string `json:"allowedNamespaces,omitempty"`
}
```

#### Inject LITELLM_PROXY_URL into agents (operator webhook addition)

```go
// Add to admission webhook (agentdeployment_webhook.go)
// Inject the gateway URL so agents don't hardcode it
platformEnvAdditions := []corev1.EnvVar{
    {
        Name: "LITELLM_PROXY_URL",
        ValueFrom: &corev1.EnvVarSource{
            ConfigMapKeyRef: &corev1.ConfigMapKeySelector{
                LocalObjectReference: corev1.LocalObjectReference{
                    Name: "edgecore-platform-config",
                },
                Key: "litellm-proxy-url",
            },
        },
    },
    {
        // Per-agent virtual key generated by operator (Phase 4 uses Keycloak)
        Name: "LITELLM_API_KEY",
        ValueFrom: &corev1.EnvVarSource{
            SecretKeyRef: &corev1.SecretKeySelector{
                LocalObjectReference: corev1.LocalObjectReference{
                    Name: agent.Name + "-llm-key",
                },
                Key: "key",
            },
        },
    },
}
```

#### Verification

```bash
# Verify LiteLLM proxy is running
kubectl get pods -n edgecore-system -l app=litellm-proxy
# → litellm-proxy-xxx   Running   Running

# Test a model call through the gateway
kubectl port-forward -n edgecore-system svc/litellm-proxy 4000:4000 &
curl http://localhost:4000/v1/chat/completions \
  -H "Authorization: Bearer ${LITELLM_MASTER_KEY}" \
  -H "Content-Type: application/json" \
  -d '{"model": "claude-sonnet-4", "messages": [{"role": "user", "content": "say hello"}]}'
# → {"choices": [{"message": {"content": "Hello!"}}]}

# Verify OTel trace was emitted for this call
# (check Jaeger in Phase 6; for now verify span appears in OTel Collector logs)
kubectl logs -n edgecore-system deploy/otel-collector | grep "litellm"
```

- [ ] LiteLLM Proxy deployed (2 replicas)
- [ ] `ModelCatalogEntry` CRD deployed
- [ ] Test model call via gateway returns valid response
- [ ] OTel span emitted for each LLM call
- [ ] `LITELLM_PROXY_URL` injected into agent pods by webhook

---

## Step 2.4 — G1: Ambient Agent Triggers (AmbientAgentTrigger CRD)

**Why event-driven agents?** ADK 2.0's Ambient Agents, LangGraph Platform's background runs, and AWS EventBridge triggers all share a common pattern: an agent wakes to process an event without a human initiating the interaction. Without this, EdgeCore cannot support monitoring agents, data pipelines, or scheduled intelligence. See [SOTA Assessment § G1](../docs/00-sota-assessment/01-sota-assessment.md).

```bash
kubebuilder create api \
  --group edgecore.io \
  --version v1 \
  --kind AmbientAgentTrigger \
  --resource --controller
```

```go
// operator/api/v1/ambientagenttrigger_types.go
type AmbientAgentTriggerSpec struct {
    // AgentDeploymentRef references the agent to wake when trigger fires
    // +kubebuilder:validation:Required
    AgentDeploymentRef corev1.LocalObjectReference `json:"agentDeploymentRef"`

    // TriggerType selects the event source
    // +kubebuilder:validation:Enum=pubsub;cron;webhook;eventbridge
    // +kubebuilder:validation:Required
    TriggerType string `json:"triggerType"`

    // PubSub configures a Dapr pub/sub trigger
    PubSub *PubSubTriggerSpec `json:"pubsub,omitempty"`

    // Cron configures a cron-based trigger (standard cron expression)
    Cron *CronTriggerSpec `json:"cron,omitempty"`

    // Webhook configures an inbound HTTP webhook trigger
    Webhook *WebhookTriggerSpec `json:"webhook,omitempty"`
}

type PubSubTriggerSpec struct {
    // ComponentName is the Dapr pub/sub component name
    // +kubebuilder:default=agent-events
    ComponentName string `json:"componentName"`

    // Topic is the topic to subscribe to
    // +kubebuilder:validation:Required
    Topic string `json:"topic"`

    // Route is the path on the agent container that receives the event
    // +kubebuilder:default=/run
    Route string `json:"route,omitempty"`
}

type CronTriggerSpec struct {
    // Schedule in standard cron format (e.g. "0 * * * *" = every hour)
    // +kubebuilder:validation:Required
    Schedule string `json:"schedule"`

    // Payload is the JSON payload sent to the agent when the cron fires
    Payload *runtime.RawExtension `json:"payload,omitempty"`
}
```

#### Reconciler: creates Dapr Subscription from AmbientAgentTrigger

```go
// operator/internal/controller/ambientagenttrigger_controller.go

func (r *AmbientAgentTriggerReconciler) Reconcile(
    ctx context.Context,
    req ctrl.Request,
) (ctrl.Result, error) {
    var trigger edgev1.AmbientAgentTrigger
    if err := r.Get(ctx, req.NamespacedName, &trigger); err != nil {
        return ctrl.Result{}, client.IgnoreNotFound(err)
    }

    switch trigger.Spec.TriggerType {
    case "pubsub":
        return ctrl.Result{}, r.reconcilePubSubTrigger(ctx, &trigger)
    case "cron":
        return ctrl.Result{}, r.reconcileCronTrigger(ctx, &trigger)
    case "webhook":
        return ctrl.Result{}, r.reconcileWebhookTrigger(ctx, &trigger)
    }
    return ctrl.Result{}, nil
}

func (r *AmbientAgentTriggerReconciler) reconcilePubSubTrigger(
    ctx context.Context,
    trigger *edgev1.AmbientAgentTrigger,
) error {
    // Create a Dapr Subscription resource that routes pub/sub messages to the agent
    sub := &daprv1alpha1.Subscription{
        ObjectMeta: metav1.ObjectMeta{
            Name:      trigger.Name + "-subscription",
            Namespace: trigger.Namespace,
            OwnerReferences: []metav1.OwnerReference{
                *metav1.NewControllerRef(trigger,
                    edgev1.GroupVersion.WithKind("AmbientAgentTrigger")),
            },
        },
        Spec: daprv1alpha1.SubscriptionSpec{
            PubsubName: trigger.Spec.PubSub.ComponentName,
            Topic:      trigger.Spec.PubSub.Topic,
            Routes: daprv1alpha1.Routes{
                Default: trigger.Spec.PubSub.Route,
            },
        },
    }
    return r.Patch(ctx, sub, client.Apply, client.FieldOwner("edgecore-operator"))
}
```

```yaml
# Example: Ambient agent triggered by Dapr pub/sub
# Use case: document ingestion pipeline that wakes when new docs arrive
apiVersion: edgecore.io/v1
kind: AmbientAgentTrigger
metadata:
  name: document-ingest-trigger
  namespace: agents
spec:
  agentDeploymentRef:
    name: document-agent
  triggerType: pubsub
  pubsub:
    componentName: agent-events
    topic: documents.uploaded
    route: /run

---
# Example: Daily summary agent (cron trigger)
apiVersion: edgecore.io/v1
kind: AmbientAgentTrigger
metadata:
  name: daily-summary-trigger
  namespace: agents
spec:
  agentDeploymentRef:
    name: summary-agent
  triggerType: cron
  cron:
    schedule: "0 8 * * *"    # 8am daily
    payload:
      raw: '{"task": "generate_daily_summary"}'
```

```yaml
# Dapr pub/sub component (NATS JetStream backend)
# WHY NATS JetStream: persistent, replay-capable, cloud-native.
# Unlike basic NATS, JetStream provides at-least-once delivery
# semantics required for event-driven agents.
apiVersion: dapr.io/v1alpha1
kind: Component
metadata:
  name: agent-events
  namespace: edgecore-system
spec:
  type: pubsub.nats.jetstream
  version: v1
  metadata:
    - name: natsURL
      value: "nats://nats.edgecore-system.svc.cluster.local:4222"
    - name: durableName
      value: "edgecore-agents"
    - name: deliverNew
      value: "true"
    - name: flowControl
      value: "true"
```

#### Verification

```bash
# Deploy NATS JetStream
helm repo add nats https://nats-io.github.io/k8s/helm/charts/
helm upgrade --install nats nats/nats \
  --namespace edgecore-system \
  --set config.jetstream.enabled=true \
  --set config.cluster.enabled=true \
  --set config.cluster.replicas=3

# Create AmbientAgentTrigger
kubectl apply -f config/samples/document-ingest-trigger.yaml

# Publish a test event to trigger the agent
kubectl port-forward -n edgecore-system svc/nats 4222:4222 &
nats pub documents.uploaded '{"docId": "test-123", "bucket": "uploads"}'

# Verify agent was woken by the event
kubectl get pods -n agents -l edgecore.io/agent=document-agent
# → document-agent-xxx   Running  (was 0 replicas before event)

# Verify agent received and processed the event
kubectl logs -n agents -l edgecore.io/agent=document-agent | grep "test-123"
```

- [ ] NATS JetStream deployed with 3 replicas
- [ ] `AmbientAgentTrigger` CRD deployed
- [ ] Pub/sub trigger: agent wakes when NATS message published to topic
- [ ] Cron trigger: agent wakes on cron schedule
- [ ] Dapr Subscription created by operator reconciler

---

## Step 2.5 — G3: Human-in-the-Loop (HITL) Primitive

**Why HITL?** Agents with write-capable tools (email, payment, database writes) must be able to pause and request human approval before executing destructive actions. ADK 2.0's Action Confirmations, LangGraph's Interrupts, and OpenAI's HITL module all solve this. EdgeCore needs a framework-agnostic equivalent. See [SOTA Assessment § G3](../docs/00-sota-assessment/01-sota-assessment.md).

**Design:** The HITL primitive is a platform-level pause/resume API. The agent calls the HITL endpoint when it needs approval; the platform stores the pending approval as an `AgentSession` state update; the human approves via a UI or CLI; the platform resumes the session.

```yaml
# AgentDeployment spec addition for HITL configuration
# Added to AgentDeploymentSpec in Phase 2 operator update
hitl:
  # enabled: true means this agent may pause for human approval
  enabled: true
  # approvalTimeout: how long to wait before auto-approving or auto-rejecting
  approvalTimeoutSeconds: 300   # 5 minutes
  # autoAction: what happens when timeout expires
  autoAction: reject            # reject | approve | error
```

```python
# Platform HITL API (called by any agent framework)
# Agents call this when they need human approval before a dangerous action.
# This is exposed at: http://hitl.edgecore-system.svc.cluster.local/v1/approvals

# POST /v1/approvals/request
# → Creates a pending approval, pauses agent session, notifies human

# POST /v1/approvals/{id}/approve
# → Human approves; platform resumes agent session with approve result

# POST /v1/approvals/{id}/reject
# → Human rejects; platform resumes agent session with reject result
```

```python
# How an ADK agent uses HITL (agent code, not platform code)
import os, httpx

async def request_human_approval(action: str, details: dict) -> bool:
    """
    Call the EdgeCore HITL API to pause for human approval.
    Returns True if approved, False if rejected or timed out.
    """
    hitl_url = os.environ.get("HITL_API_URL",
        "http://hitl.edgecore-system.svc.cluster.local")
    session_id = os.environ["AGENT_SESSION_ID"]

    async with httpx.AsyncClient() as client:
        resp = await client.post(
            f"{hitl_url}/v1/approvals/request",
            json={
                "session_id": session_id,
                "action": action,
                "details": details,
                "timeout_seconds": int(os.environ.get("HITL_TIMEOUT", "300")),
            },
            headers={"Authorization": f"Bearer {os.environ['AGENT_IDENTITY_TOKEN']}"}
        )
        resp.raise_for_status()
        approval_id = resp.json()["approval_id"]

    # Poll for human decision (in production, use SSE or webhooks)
    while True:
        await asyncio.sleep(5)
        async with httpx.AsyncClient() as client:
            status_resp = await client.get(
                f"{hitl_url}/v1/approvals/{approval_id}",
                headers={"Authorization": f"Bearer {os.environ['AGENT_IDENTITY_TOKEN']}"}
            )
        status = status_resp.json()
        if status["state"] in ("approved", "rejected", "timed_out"):
            return status["state"] == "approved"
```

```yaml
# Add HITL_API_URL to platform ConfigMap
# config/platform/edgecore-platform-config.yaml (addition)
data:
  hitl-api-url: "http://hitl.edgecore-system.svc.cluster.local"
```

- [ ] HITL API service deployed (simple Go service, see `gateway/hitl/`)
- [ ] `AgentDeployment.spec.hitl` field added to CRD
- [ ] `HITL_API_URL` injected into agent pods by webhook
- [ ] Test: agent calls HITL API, approval appears in `kubectl get agentsessions`
- [ ] Test: approve via CLI (`edgecore hitl approve <id>`), agent resumes

---

## Step 2.6 — G4: Context Compression

**Why context compression?** LLM context windows are finite and expensive. An agent running a long research session accumulates conversation history that eventually exceeds `maxTokens`. Without compression, the agent either fails or truncates blindly, losing important context. See [SOTA Assessment § G4](../docs/00-sota-assessment/01-sota-assessment.md).

**Design:** The context compression pipeline runs as a Dapr pub/sub subscriber. When an agent's conversation history exceeds 80% of `maxTokens`, the agent publishes to `agent.context.compress`; the compressor summarizes old turns and publishes the compressed history back to `agent.context.compressed`.

```python
# gateway/context-compression/compressor.py
# Runs as a standalone Dapr subscriber service
import os, json, dapr
from dapr.clients import DaprClient
from litellm import completion

COMPRESS_THRESHOLD = 0.80   # 80% of max tokens triggers compression

def compress_history(history: list[dict], max_tokens: int) -> list[dict]:
    """
    Summarize old conversation turns to reduce token count.
    The summary replaces old turns while preserving recent turns verbatim.
    """
    # Keep last 3 turns verbatim (immediate context)
    recent = history[-3:]
    old = history[:-3]

    if not old:
        return history

    # Summarize old turns using LiteLLM gateway (DRY: uses the same gateway)
    litellm_url = os.environ["LITELLM_PROXY_URL"]
    summary_prompt = f"""Summarize this conversation history concisely, 
    preserving all key facts, decisions, and outcomes:
    
    {json.dumps(old, indent=2)}"""

    response = completion(
        model="claude-sonnet-4",    # use cheaper model for summarization
        api_base=litellm_url,
        messages=[{"role": "user", "content": summary_prompt}],
        max_tokens=500,
    )
    summary = response.choices[0].message.content

    # Return compressed history: summary + recent turns
    return [
        {"role": "system", "content": f"[Previous conversation summary]: {summary}"}
    ] + recent

# Dapr subscription endpoint
@app.route('/compress', methods=['POST'])
def compress():
    envelope = request.json
    session_id = envelope["data"]["session_id"]
    history = envelope["data"]["history"]
    max_tokens = envelope["data"]["max_tokens"]

    compressed = compress_history(history, max_tokens)

    # Publish compressed history back to the agent's session store
    with DaprClient() as client:
        client.save_state(
            store_name="agent-sessions",
            key=f"{session_id}:history:compressed",
            value=json.dumps(compressed),
        )
    return {"success": True}
```

- [ ] Context compressor service deployed
- [ ] Agent SDK helper function for compression check available
- [ ] Test: long conversation triggers compression at 80% token threshold
- [ ] Compressed history retains key facts (verified by eval in Phase 3)

---

## Phase 2 Success Criteria

All of the following must be true before Phase 3 begins:

- [ ] Dapr sidecar appears in all agent pods; `dapr.io/enabled: true` annotation works
- [ ] Agent state persists across pod restart (save → kill pod → restore)
- [ ] Agents scale to 0 after 30s idle; wake within 500ms of request
- [ ] LiteLLM Proxy reachable from agent pods; `LITELLM_PROXY_URL` injected
- [ ] Agent model call via `LITELLM_PROXY_URL` succeeds with OTel trace
- [ ] Pub/sub event triggers agent wake from 0 replicas
- [ ] Cron-triggered agent runs on schedule (verified by log timestamp)
- [ ] HITL pause/resume round-trip works (agent pauses, human approves, agent resumes)
- [ ] Context compression triggers at 80% token threshold
- [ ] Zero SOTA gaps G1–G4 remain open (per SOTA Assessment checklist)

---

## What Phase 2 Does NOT Deliver (Intentionally)

| Feature | Why Deferred | Phase |
|---------|-------------|-------|
| Tool governance (OPA) | Needs Kagent MCP gateway setup | 3 |
| Agent evaluation | Needs eval framework + dataset | 3 |
| Multi-modal (voice/video) | Needs streaming infrastructure | 3 |
| Agent identity (Keycloak) | Needs IdP + SPIFFE setup | 4 |
| File-based state (JuiceFS) | Needs MinIO + JuiceFS | 5 |
| Full observability (LGTM) | Needs Grafana stack | 6 |

---

*Previous:* [Phase 1 — Core Operator + MicroVM Isolation](./01-phase-1-core-operator.md)  
*Next:* [Phase 3 — Tool Governance + Quality](./03-phase-3-gateway-quality.md)
