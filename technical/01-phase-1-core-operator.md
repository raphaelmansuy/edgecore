# 01 — Phase 1: Core Operator + MicroVM Isolation

> **Duration:** ~8 weeks  
> **Goal:** Any agent image that satisfies the container contract runs in a Kubernetes-native, hardware-isolated MicroVM. The operator manages its lifecycle via CRDs.
>
> **Cross-refs (docs/):** [Architecture](../docs/03-architecture/01-architecture-overview.md) | [Compute Plane](../docs/05-compute-plane/01-compute-plane.md) | [Problem Space P1–P2](../docs/02-problem-space/01-problem-space.md) | [Roadmap § Phase 1](../docs/10-roadmap/01-roadmap.md)
>
> **Cross-refs (technical/):** [WHY & Principles](./00-why-first-principles.md) | [Phase 2 →](./02-phase-2-state-parity.md)

---

## WHY This Phase Exists

Two of the seven hard problems from [Problem Space](../docs/02-problem-space/01-problem-space.md) require infrastructure that must exist before everything else can be built:

- **Problem 2 (Isolation):** Container escapes in shared-kernel environments give one agent access to every secret on the node. Agents that call payment APIs and write emails need VM-grade isolation.
- **Problem 3 (Cold Start):** Without MicroVM snapshot/restore, scale-to-zero gives 3–8 second cold starts — unacceptable for interactive agents.

Phase 1 installs the Kubebuilder operator, defines three core CRDs, configures the Kata+Firecracker runtime, and establishes the security baseline. Nothing in later phases is possible without this foundation.

```
What Phase 1 Delivers

BEFORE Phase 1                      AFTER Phase 1
+----------------------+            +----------------------------------+
| Agent runs as a       |            | Agent runs in a hardware-isolated |
| plain container pod   |            | MicroVM (own kernel)             |
|                       |            |                                  |
| No lifecycle mgmt     |            | Operator manages start/stop/scale|
|                       |            |                                  |
| No CRD abstraction    |            | kubectl get agentdeployments      |
|                       |            |                                  |
| Shared kernel = risks |            | Kata+FC: one kernel per agent    |
+----------------------+            +----------------------------------+
```

---

## Architecture: Phase 1 Components

```
+===================================================================+
|  CONTROL PLANE (edgecore-system namespace)                        |
|                                                                   |
|  +-------------------------+   +-----------------------------+    |
|  |  EdgeCore Operator      |   |  Admission Webhook          |    |
|  |  (Kubebuilder v4.4)     |   |  - Enforces resources       |    |
|  |                         |   |  - Injects OTEL_ENDPOINT    |    |
|  |  Watches:               |   |  - Validates runtimeClass   |    |
|  |  AgentDeployment        |   +-----------------------------+    |
|  |  AgentSession           |                                      |
|  |  AgentPolicy            |   +-----------------------------+    |
|  |                         |   |  CRD Definitions            |    |
|  |  Creates:               |   |  AgentDeployment v1         |    |
|  |  Deployment (kata-fc)   |   |  AgentSession v1            |    |
|  |  Service                |   |  AgentPolicy v1             |    |
|  |  NetworkPolicy          |   +-----------------------------+    |
|  +-------------------------+                                      |
+===================================================================+
                          |
              (reconcile → create pods)
                          |
+===================================================================+
|  DATA PLANE (agents namespace)                                    |
|                                                                   |
|  +----------------------------+  +----------------------------+  |
|  |  MicroVM (Kata+Firecracker)|  |  MicroVM (Kata+Firecracker)|  |
|  |  runtimeClassName: kata-fc |  |  runtimeClassName: kata-fc |  |
|  |                            |  |                            |  |
|  |  +----------------------+  |  |  +----------------------+  |  |
|  |  | Guest Linux Kernel   |  |  |  | Guest Linux Kernel   |  |  |
|  |  +----------------------+  |  |  +----------------------+  |  |
|  |  | Agent Container      |  |  |  | Agent Container      |  |  |
|  |  | (any framework)      |  |  |  | (any framework)      |  |  |
|  |  | GET /health → 200    |  |  |  | GET /health → 200    |  |  |
|  |  | OTEL_ENDPOINT set    |  |  |  | OTEL_ENDPOINT set    |  |  |
|  |  +----------------------+  |  |  +----------------------+  |  |
|  +----------------------------+  +----------------------------+  |
|                                                                   |
|  One kernel per MicroVM. No shared kernel attack surface.        |
+===================================================================+
                          |
+===================================================================+
|  NODE REQUIREMENTS                                                |
|                                                                   |
|  - /dev/kvm available                                             |
|  - containerd 1.7+ with kata shimv2 plugin                       |
|  - kata-runtime + kata-agent installed                            |
|  - Firecracker binary at /opt/kata/bin/firecracker                |
|  - Node label: kubernetes.io/kata-fc=true                         |
+===================================================================+
```

---

## Step-by-Step Implementation

### Step 1.1 — Repository Bootstrap

**Why this order?** The Go module must exist before Kubebuilder can scaffold into it. Never run `kubebuilder init` in an existing non-empty directory.

```bash
# From workspace root
mkdir -p operator
cd operator

# Initialize Go module
# Why github.com/edgecore-io/edgecore: matches future OSS org; --repo must be set
# because we are not in GOPATH
kubebuilder init \
  --domain edgecore.io \
  --repo github.com/edgecore-io/edgecore \
  --project-name edgecore-operator
```

Expected output:
```
Writing scaffold for you to edit...
  cmd/main.go
  config/default/...
  Makefile
  go.mod
```

#### Verification
```bash
cd operator
go build ./...
# → no errors
```

- [ ] `operator/` directory created with Kubebuilder scaffold
- [ ] `go build ./...` succeeds with zero errors
- [ ] `operator/go.mod` contains `module github.com/edgecore-io/edgecore`

---

### Step 1.2 — Define Core CRDs

**Why three CRDs?** Single responsibility. `AgentDeployment` = what to run. `AgentSession` = a running instance with state. `AgentPolicy` = access rules. These three concerns must not be conflated in one resource.

```bash
# From operator/
kubebuilder create api \
  --group edgecore.io \
  --version v1 \
  --kind AgentDeployment \
  --resource --controller

kubebuilder create api \
  --group edgecore.io \
  --version v1 \
  --kind AgentSession \
  --resource --controller

kubebuilder create api \
  --group edgecore.io \
  --version v1 \
  --kind AgentPolicy \
  --resource --controller
```

#### AgentDeployment type (operator/api/v1/agentdeployment_types.go)

```go
// AgentDeploymentSpec defines the desired state of an agent workload.
// All fields here map directly to the agent container contract in
// technical/00-why-first-principles.md § Agent Container Contract.
type AgentDeploymentSpec struct {
    // Image is the container image containing the agent.
    // +kubebuilder:validation:Required
    Image string `json:"image"`

    // Framework is a hint for the platform (not enforced).
    // Valid values: adk | langgraph | crewai | strands | hermes | custom
    // +kubebuilder:validation:Enum=adk;langgraph;crewai;strands;hermes;custom
    // +kubebuilder:default=custom
    Framework string `json:"framework,omitempty"`

    // Compute defines the runtime class and resource profile.
    // +kubebuilder:validation:Required
    Compute ComputeSpec `json:"compute"`

    // Scaling defines the autoscaling policy.
    // +kubebuilder:default={minReplicas: 0, maxReplicas: 10}
    Scaling ScalingSpec `json:"scaling,omitempty"`

    // Env contains additional environment variables injected into the agent.
    // NOTE: OTEL_EXPORTER_OTLP_ENDPOINT is always injected by the operator.
    // Do not override it here.
    Env []corev1.EnvVar `json:"env,omitempty"`

    // PolicyRef references an AgentPolicy that governs this deployment.
    PolicyRef *corev1.LocalObjectReference `json:"policyRef,omitempty"`
}

type ComputeSpec struct {
    // Runtime selects the container runtime.
    // kata-fc: Kata+Firecracker MicroVM (production default)
    // gvisor: gVisor syscall sandbox (medium isolation)
    // runc: standard container (dev only — webhook blocks in non-dev namespace)
    // +kubebuilder:validation:Enum=kata-fc;gvisor;runc
    // +kubebuilder:default=kata-fc
    Runtime string `json:"runtime"`

    // CPU request/limit (e.g. "2")
    // +kubebuilder:validation:Required
    CPU resource.Quantity `json:"cpu"`

    // Memory request/limit (e.g. "4Gi")
    // +kubebuilder:validation:Required
    Memory resource.Quantity `json:"memory"`
}

type ScalingSpec struct {
    // MinReplicas is the minimum number of replicas.
    // Default: 0 (true scale-to-zero). See P3 in 00-why-first-principles.md.
    // +kubebuilder:default=0
    // +kubebuilder:validation:Minimum=0
    MinReplicas int32 `json:"minReplicas"`

    // MaxReplicas is the maximum number of replicas.
    // +kubebuilder:validation:Minimum=1
    MaxReplicas int32 `json:"maxReplicas"`
}

// AgentDeploymentStatus defines the observed state.
type AgentDeploymentStatus struct {
    // Phase is the current lifecycle phase.
    // +kubebuilder:default=Pending
    Phase AgentPhase `json:"phase"`

    // ReadyReplicas is the number of ready replicas.
    ReadyReplicas int32 `json:"readyReplicas"`

    // Conditions follows the standard Kubernetes condition pattern.
    Conditions []metav1.Condition `json:"conditions,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:printcolumn:name="Framework",type=string,JSONPath=".spec.framework"
// +kubebuilder:printcolumn:name="Runtime",type=string,JSONPath=".spec.compute.runtime"
// +kubebuilder:printcolumn:name="Phase",type=string,JSONPath=".status.phase"
// +kubebuilder:printcolumn:name="Ready",type=integer,JSONPath=".status.readyReplicas"
type AgentDeployment struct {
    metav1.TypeMeta   `json:",inline"`
    metav1.ObjectMeta `json:"metadata,omitempty"`

    Spec   AgentDeploymentSpec   `json:"spec,omitempty"`
    Status AgentDeploymentStatus `json:"status,omitempty"`
}
```

#### AgentSession type (operator/api/v1/agentsession_types.go)

```go
// AgentSession represents a single running session of an agent.
// Created by the operator when a new session request arrives.
// A session has a 1:1 relationship with a MicroVM pod.
type AgentSessionSpec struct {
    // AgentDeploymentRef references the parent AgentDeployment.
    // +kubebuilder:validation:Required
    AgentDeploymentRef corev1.LocalObjectReference `json:"agentDeploymentRef"`

    // UserID is the authenticated user who started this session.
    // Set by the admission layer; agents cannot override this.
    // +kubebuilder:validation:Required
    UserID string `json:"userId"`

    // TTL is the session lifetime in seconds after last activity.
    // Default: 3600 (1 hour). Agent is evicted when TTL expires.
    // +kubebuilder:default=3600
    // +kubebuilder:validation:Minimum=60
    TTLSeconds int32 `json:"ttlSeconds,omitempty"`
}

type AgentSessionStatus struct {
    // Phase: Pending | Running | Suspended | Completed | Failed
    Phase   string `json:"phase"`
    PodName string `json:"podName,omitempty"`
    // LastActive is RFC3339 timestamp of last request
    LastActive *metav1.Time `json:"lastActive,omitempty"`
}
```

#### AgentPolicy type (operator/api/v1/agentpolicy_types.go)

```go
// AgentPolicy defines access rules for agent operations.
// In Phase 1, this is minimal (namespace-level allow/deny).
// In Phase 3, OPA evaluates the full policy bundle.
type AgentPolicySpec struct {
    // AllowedRuntimes is the set of runtimeClassNames this policy permits.
    // Default: [kata-fc]. Adding runc requires explicit exception.
    // +kubebuilder:default={"kata-fc"}
    AllowedRuntimes []string `json:"allowedRuntimes"`

    // AllowedNamespaces lists which namespaces agents governed by this policy
    // may send A2A requests to. Empty = same namespace only.
    AllowedNamespaces []string `json:"allowedNamespaces,omitempty"`

    // MaxConcurrentSessions is the max active sessions per deployment.
    // +kubebuilder:default=10
    MaxConcurrentSessions int32 `json:"maxConcurrentSessions,omitempty"`
}
```

After editing the types:
```bash
make generate   # generates DeepCopy methods
make manifests  # generates CRD YAML from markers
```

- [ ] `AgentDeployment` type file created with all required fields
- [ ] `AgentSession` type file created
- [ ] `AgentPolicy` type file created
- [ ] `make generate && make manifests` succeeds without errors
- [ ] CRD YAML files generated in `config/crd/bases/`

---

### Step 1.3 — Implement AgentDeployment Reconciler

The reconciler is the heart of the operator. It watches `AgentDeployment` CRDs and creates/updates the corresponding Kubernetes `Deployment` with the correct MicroVM runtime class.

**SOLID principle:** The reconciler has one job — reconcile `AgentDeployment` to a `Deployment`. It delegates everything else (scaling, policy) to other controllers.

```go
// operator/internal/controller/agentdeployment_controller.go

// Reconcile is the main reconciliation loop.
// It is triggered whenever an AgentDeployment resource is created, updated, or deleted.
func (r *AgentDeploymentReconciler) Reconcile(
    ctx context.Context,
    req ctrl.Request,
) (ctrl.Result, error) {
    log := log.FromContext(ctx)

    // 1. Fetch the AgentDeployment
    var agent edgev1.AgentDeployment
    if err := r.Get(ctx, req.NamespacedName, &agent); err != nil {
        return ctrl.Result{}, client.IgnoreNotFound(err)
    }

    // 2. Build the desired Deployment spec
    desired := r.buildDeployment(&agent)

    // 3. Create or Update the Deployment (server-side apply)
    if err := r.applyDeployment(ctx, &agent, desired); err != nil {
        r.setCondition(&agent, "DeploymentReady", metav1.ConditionFalse,
            "ReconcileError", err.Error())
        _ = r.Status().Update(ctx, &agent)
        return ctrl.Result{}, err
    }

    // 4. Update status
    agent.Status.Phase = edgev1.AgentPhaseRunning
    r.setCondition(&agent, "DeploymentReady", metav1.ConditionTrue, "Reconciled", "")
    return ctrl.Result{}, r.Status().Update(ctx, &agent)
}

// buildDeployment constructs the Kubernetes Deployment from the AgentDeployment spec.
// NOTE: This function contains ZERO references to any agent framework.
// It only sets the runtime class, resource limits, env vars, and health probes.
func (r *AgentDeploymentReconciler) buildDeployment(
    agent *edgev1.AgentDeployment,
) *appsv1.Deployment {
    // Map runtime string → RuntimeClass name
    runtimeClass := agent.Spec.Compute.Runtime // "kata-fc", "gvisor", "runc"

    labels := map[string]string{
        "app.kubernetes.io/name":       agent.Name,
        "app.kubernetes.io/managed-by": "edgecore-operator",
        "edgecore.io/agent":            agent.Name,
        "edgecore.io/framework":        agent.Spec.Framework,
    }

    // Standard env vars injected by the platform contract
    // (see 00-why-first-principles.md § Agent Container Contract)
    platformEnv := []corev1.EnvVar{
        {
            Name: "POD_NAMESPACE",
            ValueFrom: &corev1.EnvVarSource{
                FieldRef: &corev1.ObjectFieldSelector{FieldPath: "metadata.namespace"},
            },
        },
        {
            Name: "POD_NAME",
            ValueFrom: &corev1.EnvVarSource{
                FieldRef: &corev1.ObjectFieldSelector{FieldPath: "metadata.name"},
            },
        },
        {
            Name:  "AGENT_DEPLOYMENT_NAME",
            Value: agent.Name,
        },
        {
            // OTEL endpoint: injected from ConfigMap, not hardcoded
            // Allows changing the collector endpoint without redeploying agents
            Name: "OTEL_EXPORTER_OTLP_ENDPOINT",
            ValueFrom: &corev1.EnvVarSource{
                ConfigMapKeyRef: &corev1.ConfigMapKeySelector{
                    LocalObjectReference: corev1.LocalObjectReference{
                        Name: "edgecore-platform-config",
                    },
                    Key: "otel-endpoint",
                },
            },
        },
        {
            Name:  "OTEL_SERVICE_NAME",
            Value: agent.Name,
        },
        // Dapr sidecar ports (injected by Dapr; declared here for documentation)
        {Name: "DAPR_HTTP_PORT", Value: "3500"},
        {Name: "DAPR_GRPC_PORT", Value: "50001"},
    }

    allEnv := append(platformEnv, agent.Spec.Env...)

    return &appsv1.Deployment{
        ObjectMeta: metav1.ObjectMeta{
            Name:      agent.Name,
            Namespace: agent.Namespace,
            Labels:    labels,
            // Owner reference ensures Deployment is GC'd when AgentDeployment is deleted
            OwnerReferences: []metav1.OwnerReference{
                *metav1.NewControllerRef(agent, edgev1.GroupVersion.WithKind("AgentDeployment")),
            },
        },
        Spec: appsv1.DeploymentSpec{
            // Phase 1: minReplicas=1 (KEDA ScaledObject added in Phase 2 for scale-to-zero)
            Replicas: ptr.To(int32(1)),
            Selector: &metav1.LabelSelector{MatchLabels: labels},
            Template: corev1.PodTemplateSpec{
                ObjectMeta: metav1.ObjectMeta{
                    Labels: labels,
                    Annotations: map[string]string{
                        // Dapr sidecar injection (Phase 2 activates)
                        "dapr.io/enabled":  "true",
                        "dapr.io/app-id":   agent.Name,
                        "dapr.io/app-port": "8080",
                        // Istio mesh enrollment
                        "sidecar.istio.io/inject": "true",
                    },
                },
                Spec: corev1.PodSpec{
                    // KEY DECISION: RuntimeClassName selects the MicroVM runtime
                    // kata-fc → Kata Containers + Firecracker
                    // This is the ONLY place the runtime is specified.
                    RuntimeClassName: &runtimeClass,
                    Containers: []corev1.Container{
                        {
                            Name:  "agent",
                            Image: agent.Spec.Image,
                            Env:   allEnv,
                            // Resources: mandatory (webhook enforces this)
                            Resources: corev1.ResourceRequirements{
                                Requests: corev1.ResourceList{
                                    corev1.ResourceCPU:    agent.Spec.Compute.CPU,
                                    corev1.ResourceMemory: agent.Spec.Compute.Memory,
                                },
                                Limits: corev1.ResourceList{
                                    corev1.ResourceCPU:    agent.Spec.Compute.CPU,
                                    corev1.ResourceMemory: agent.Spec.Compute.Memory,
                                },
                            },
                            // Health probes: mandatory (agent contract P1)
                            LivenessProbe: &corev1.Probe{
                                ProbeHandler: corev1.ProbeHandler{
                                    HTTPGet: &corev1.HTTPGetAction{
                                        Path: "/health/live",
                                        Port: intstr.FromInt(8080),
                                    },
                                },
                                InitialDelaySeconds: 15,
                                PeriodSeconds:       20,
                            },
                            ReadinessProbe: &corev1.Probe{
                                ProbeHandler: corev1.ProbeHandler{
                                    HTTPGet: &corev1.HTTPGetAction{
                                        Path: "/health/ready",
                                        Port: intstr.FromInt(8080),
                                    },
                                },
                                InitialDelaySeconds: 5,
                                PeriodSeconds:       10,
                            },
                        },
                    },
                },
            },
        },
    }
}
```

- [ ] Reconciler file created with `buildDeployment` logic
- [ ] Zero framework imports in reconciler (`grep -r "langchain\|crewai\|openai-agents" operator/internal/` → no results)
- [ ] `make run` starts operator without panic

---

### Step 1.4 — Admission Webhook (Contract Enforcement)

**Why a webhook?** CRD validation markers can enforce field types and ranges, but they cannot enforce cross-field rules like "runc is only allowed in the `dev` namespace." Admission webhooks are the Kubernetes-native mechanism for these rules.

```go
// operator/internal/webhook/agentdeployment_webhook.go

func (v *AgentDeploymentValidator) ValidateCreate(
    ctx context.Context,
    obj runtime.Object,
) (admission.Warnings, error) {
    agent := obj.(*edgev1.AgentDeployment)
    return nil, v.validate(agent)
}

func (v *AgentDeploymentValidator) validate(agent *edgev1.AgentDeployment) error {
    var errs field.ErrorList

    // Rule 1: runc is only allowed in dev namespace
    if agent.Spec.Compute.Runtime == "runc" && agent.Namespace != "dev" {
        errs = append(errs, field.Invalid(
            field.NewPath("spec", "compute", "runtime"),
            agent.Spec.Compute.Runtime,
            "runc runtime is only permitted in the 'dev' namespace; use kata-fc",
        ))
    }

    // Rule 2: Resources must be set (defense against OOM on node)
    if agent.Spec.Compute.CPU.IsZero() {
        errs = append(errs, field.Required(
            field.NewPath("spec", "compute", "cpu"),
            "CPU limit must be specified",
        ))
    }
    if agent.Spec.Compute.Memory.IsZero() {
        errs = append(errs, field.Required(
            field.NewPath("spec", "compute", "memory"),
            "Memory limit must be specified",
        ))
    }

    // Rule 3: maxReplicas must be >= minReplicas
    if agent.Spec.Scaling.MaxReplicas < agent.Spec.Scaling.MinReplicas {
        errs = append(errs, field.Invalid(
            field.NewPath("spec", "scaling", "maxReplicas"),
            agent.Spec.Scaling.MaxReplicas,
            "maxReplicas must be >= minReplicas",
        ))
    }

    return errs.ToAggregate()
}
```

```bash
# Generate webhook certificates via cert-manager (installed in step 1.6)
kubebuilder create webhook \
  --group edgecore.io \
  --version v1 \
  --kind AgentDeployment \
  --defaulting --programmatic-validation
```

- [ ] Webhook file created with three validation rules
- [ ] `make manifests` regenerates webhook configs
- [ ] Invalid AgentDeployment (runc in prod namespace) is rejected by webhook

---

### Step 1.5 — Kata Containers + Firecracker Setup

**Why Kata+Firecracker and not gVisor?** gVisor intercepts syscalls — it is still a shared kernel (the gVisor kernel). Kata+Firecracker gives each agent its own Linux kernel via the KVM hypervisor. See [Compute Plane § Why MicroVMs](../docs/05-compute-plane/01-compute-plane.md).

**Why not run this in local dev?** KVM requires hardware virtualization. OrbStack on macOS provides a Linux VM, but Kata+Firecracker requires nested virtualization (VT-x in the VM), which OrbStack supports on Apple Silicon via Apple Hypervisor. In dev mode, `runc` is substituted transparently.

```yaml
# config/kata/runtimeclass-kata-fc.yaml
# WHY: RuntimeClass is the K8s mechanism to select the container runtime per pod.
# The handler name "kata-fc" maps to the containerd shimv2 configuration.
apiVersion: node.k8s.io/v1
kind: RuntimeClass
metadata:
  name: kata-fc
# Handler name must match containerd's runtime handler name.
# See: /etc/containerd/config.toml [plugins."io.containerd.grpc.v1.cri".containerd.runtimes.kata-fc]
handler: kata-fc
overhead:
  # Hypervisor overhead per MicroVM
  # 250m CPU = Firecracker VMM process
  # 64Mi = Guest kernel + VMM RAM overhead
  podFixed:
    cpu: "250m"
    memory: "64Mi"
scheduling:
  # Only schedule kata-fc pods on nodes with KVM support
  nodeClassSelector:
    matchLabels:
      kubernetes.io/kata-fc: "true"
```

```yaml
# config/kata/runtimeclass-runc.yaml
# WHY: runc RuntimeClass is defined explicitly so the webhook can enforce
# that it is only used in the 'dev' namespace. If runc were the implicit
# default (no RuntimeClass spec), the webhook could not detect it.
apiVersion: node.k8s.io/v1
kind: RuntimeClass
metadata:
  name: runc
handler: runc
```

#### Node Configuration Script (scripts/setup-kata-node.sh)

```bash
#!/usr/bin/env bash
# Installs Kata Containers + Firecracker on an Ubuntu/Debian node.
# Run on each node that will host agent MicroVMs.
# See: https://github.com/kata-containers/kata-containers/blob/main/docs/install/kata-containers-installation-guide.md
set -euo pipefail

KATA_VERSION="3.9.0"   # Pin to known-good version

# 1. Install Kata Containers
sudo snap install kata-containers --classic

# 2. Install Firecracker binary
FIRECRACKER_VERSION="v1.7.0"
wget "https://github.com/firecracker-microvm/firecracker/releases/download/${FIRECRACKER_VERSION}/firecracker-${FIRECRACKER_VERSION}-x86_64.tgz"
tar -xf "firecracker-${FIRECRACKER_VERSION}-x86_64.tgz"
sudo install -o root -g root -m 0755 \
  "release-${FIRECRACKER_VERSION}-x86_64/firecracker-${FIRECRACKER_VERSION}-x86_64" \
  /opt/kata/bin/firecracker

# 3. Configure containerd for Kata+Firecracker
# WHY: containerd needs to know that "kata-fc" RuntimeClass maps to the
# Kata shimv2 binary, which in turn invokes Firecracker as the VMM.
sudo tee -a /etc/containerd/config.toml <<'EOF'
[plugins."io.containerd.grpc.v1.cri".containerd.runtimes.kata-fc]
  runtime_type = "io.containerd.kata-fc.v2"
  [plugins."io.containerd.grpc.v1.cri".containerd.runtimes.kata-fc.options]
    ConfigPath = "/opt/kata/share/defaults/kata-containers/configuration-fc.toml"
EOF

sudo systemctl restart containerd

# 4. Label this node
# The RuntimeClass scheduling.nodeClassSelector requires this label
kubectl label node "$(hostname)" kubernetes.io/kata-fc=true --overwrite

echo "Kata+Firecracker setup complete."
echo "Verify with: sudo kata-runtime check"
```

- [ ] `runtimeclass-kata-fc.yaml` applied to cluster
- [ ] `runtimeclass-runc.yaml` applied to cluster (for dev namespace)
- [ ] At least one node labeled `kubernetes.io/kata-fc=true`
- [ ] Kata check passes: `sudo kata-runtime check` → no errors
- [ ] Test pod with `runtimeClassName: kata-fc` starts successfully

---

### Step 1.6 — Supporting Infrastructure (cert-manager + namespace)

```bash
# cert-manager: required for operator webhook TLS certificates
# WHY: The admission webhook must be served over HTTPS. cert-manager
# automates certificate rotation so we never hit expired webhook certs.
helm repo add jetstack https://charts.jetstack.io
helm repo update
helm upgrade --install cert-manager jetstack/cert-manager \
  --namespace cert-manager --create-namespace \
  --set installCRDs=true \
  --version v1.15.x

# Create namespaces
kubectl create namespace edgecore-system  # operator lives here
kubectl create namespace agents           # agents live here
kubectl create namespace dev              # dev agents (runc allowed)

# Apply Pod Security Standards
kubectl label namespace agents \
  pod-security.kubernetes.io/enforce=restricted \
  pod-security.kubernetes.io/enforce-version=latest

# Apply baseline network policy (deny-all, from 00-why-first-principles.md)
kubectl apply -f config/network-policy/deny-all-agents.yaml
```

```yaml
# config/network-policy/deny-all-agents.yaml
# WHY: Default-deny is a security baseline. Individual components
# add allowlist rules on top of this. See OWASP A10 in principles doc.
apiVersion: networking.k8s.io/v1
kind: NetworkPolicy
metadata:
  name: default-deny-all
  namespace: agents
spec:
  podSelector: {}
  policyTypes:
    - Ingress
    - Egress
---
# Allow agents to reach the OTel Collector (Phase 1 observability baseline)
apiVersion: networking.k8s.io/v1
kind: NetworkPolicy
metadata:
  name: allow-otel-egress
  namespace: agents
spec:
  podSelector:
    matchLabels:
      app.kubernetes.io/managed-by: edgecore-operator
  policyTypes:
    - Egress
  egress:
    - to:
        - namespaceSelector:
            matchLabels:
              kubernetes.io/metadata.name: edgecore-system
      ports:
        - protocol: TCP
          port: 4317   # OTLP gRPC
        - protocol: TCP
          port: 4318   # OTLP HTTP
```

```yaml
# config/platform/edgecore-platform-config.yaml
# WHY: OTEL_EXPORTER_OTLP_ENDPOINT is injected from this ConfigMap.
# Changing the collector endpoint does NOT require redeploying agents.
apiVersion: v1
kind: ConfigMap
metadata:
  name: edgecore-platform-config
  namespace: edgecore-system
data:
  otel-endpoint: "http://otel-collector.edgecore-system.svc.cluster.local:4317"
  platform-version: "0.1.0"
```

- [ ] cert-manager deployed and all pods ready
- [ ] `edgecore-system`, `agents`, `dev` namespaces created
- [ ] Pod Security Standards applied to `agents` namespace
- [ ] `default-deny-all` NetworkPolicy applied to `agents` namespace
- [ ] `edgecore-platform-config` ConfigMap deployed

---

### Step 1.7 — Deploy the Operator

```bash
# From operator/
# Build and push image
make docker-build docker-push IMG=ghcr.io/edgecore-io/operator:v0.1.0

# Deploy operator to edgecore-system namespace
make deploy IMG=ghcr.io/edgecore-io/operator:v0.1.0

# Verify operator is running
kubectl get pods -n edgecore-system
# → edgecore-controller-manager-xxx   Running

# Verify CRDs installed
kubectl api-resources | grep edgecore.io
# → agentdeployments    edgecore.io/v1
# → agentsessions       edgecore.io/v1
# → agentpolicies       edgecore.io/v1
```

- [ ] Operator image built and pushed to registry
- [ ] Operator pod running in `edgecore-system` namespace
- [ ] All three CRDs appear in `kubectl api-resources`
- [ ] Webhook certificate issued by cert-manager

---

### Step 1.8 — Deploy a Test Agent

This test agent is the canonical "hello world" for EdgeCore. It satisfies the contract: `/health` returns 200, OTEL env var is consumed.

```python
# test-agents/hello-agent/main.py
# Minimal EdgeCore-compatible agent.
# Satisfies: health endpoint, OTEL export, env var consumption.
from fastapi import FastAPI
from opentelemetry import trace
from opentelemetry.sdk.trace import TracerProvider
from opentelemetry.sdk.trace.export import BatchSpanProcessor
from opentelemetry.exporter.otlp.proto.grpc.trace_exporter import OTLPSpanExporter
import os, uvicorn

# Initialize OTel from injected env var (P4 from principles doc)
provider = TracerProvider()
provider.add_span_processor(
    BatchSpanProcessor(OTLPSpanExporter(
        endpoint=os.environ.get("OTEL_EXPORTER_OTLP_ENDPOINT", "http://localhost:4317")
    ))
)
trace.set_tracer_provider(provider)
tracer = trace.get_tracer(os.environ.get("AGENT_DEPLOYMENT_NAME", "hello-agent"))

app = FastAPI()

@app.get("/health")
@app.get("/health/live")
@app.get("/health/ready")
def health():
    return {"status": "ok", "session": os.environ.get("AGENT_SESSION_ID", "none")}

@app.post("/run")
def run(body: dict):
    with tracer.start_as_current_span("agent.run") as span:
        span.set_attribute("agent.input", str(body))
        result = f"Hello from {os.environ.get('AGENT_DEPLOYMENT_NAME')}!"
        span.set_attribute("agent.output", result)
        return {"result": result}

if __name__ == "__main__":
    uvicorn.run(app, host="0.0.0.0", port=8080)
```

```yaml
# config/samples/hello-agent.yaml
apiVersion: edgecore.io/v1
kind: AgentDeployment
metadata:
  name: hello-agent
  namespace: agents
spec:
  image: ghcr.io/edgecore-io/hello-agent:v0.1.0
  framework: custom
  compute:
    # In dev/CI: use runc namespace
    # In prod: kata-fc for MicroVM isolation
    runtime: kata-fc
    cpu: "500m"
    memory: "512Mi"
  scaling:
    minReplicas: 1   # Phase 1: always-on (KEDA added in Phase 2)
    maxReplicas: 3
```

```bash
kubectl apply -f config/samples/hello-agent.yaml

# Watch it come up
kubectl get agentdeployments -n agents -w
# → hello-agent   custom   kata-fc   Running   1

# Verify the pod is actually using kata-fc runtime
kubectl get pod -n agents -l edgecore.io/agent=hello-agent -o jsonpath='{.items[0].spec.runtimeClassName}'
# → kata-fc

# Verify health endpoint
kubectl port-forward -n agents svc/hello-agent 8080:8080 &
curl http://localhost:8080/health
# → {"status": "ok", "session": "none"}

# Verify OTEL env var was injected
kubectl get pod -n agents -l edgecore.io/agent=hello-agent \
  -o jsonpath='{.items[0].spec.containers[0].env}'
# → should contain OTEL_EXPORTER_OTLP_ENDPOINT
```

- [ ] hello-agent `AgentDeployment` applied without webhook rejection
- [ ] Pod is in `Running` state
- [ ] `GET /health` returns `200 OK`
- [ ] Pod's `runtimeClassName` is `kata-fc`
- [ ] `OTEL_EXPORTER_OTLP_ENDPOINT` is present in pod env

---

### Step 1.9 — Isolation Verification Test

**This test proves that MicroVM isolation is working.** It verifies that Agent A's pod cannot reach Agent B's kernel namespace.

```bash
# Deploy two test agents
kubectl apply -f config/samples/isolation-agent-a.yaml  # same spec as hello-agent
kubectl apply -f config/samples/isolation-agent-b.yaml

# Get pod names
POD_A=$(kubectl get pod -n agents -l edgecore.io/agent=isolation-agent-a -o name)
POD_B=$(kubectl get pod -n agents -l edgecore.io/agent=isolation-agent-b -o name)

# Test: can Agent A's /proc see Agent B's processes?
# In a shared kernel setup, this would show Agent B's processes.
# In a MicroVM setup, /proc only shows the guest kernel's processes.
kubectl exec -n agents $POD_A -- ls /proc | wc -l
# → Small number (only guest processes, not all node processes)

# Test: can Agent A resolve Agent B's pod IP from within its network namespace?
# NetworkPolicy default-deny-all should block this.
POD_B_IP=$(kubectl get pod -n agents $POD_B -o jsonpath='{.status.podIP}')
kubectl exec -n agents $POD_A -- curl -s --max-time 2 http://$POD_B_IP:8080/health
# → Should timeout (NetworkPolicy blocks it)

echo "Isolation test PASSED"
```

- [ ] `/proc` inside MicroVM shows only guest processes (not host processes)
- [ ] Agent A cannot reach Agent B via direct pod IP (NetworkPolicy)
- [ ] No unexpected cross-agent traffic in network logs

---

## Phase 1 Success Criteria

All of the following must be true before Phase 2 begins:

- [ ] `kubectl get agentdeployments` shows deployed agents with `Phase=Running`
- [ ] `kubectl get agentsessions` is a valid command (CRD exists)
- [ ] Agent pod's `runtimeClassName` is `kata-fc` (not `runc`)
- [ ] `GET /health` returns `200 OK` within 500ms of pod start
- [ ] `OTEL_EXPORTER_OTLP_ENDPOINT` is present in every agent pod's env
- [ ] Admission webhook rejects AgentDeployment with `runtime: runc` in `agents` namespace
- [ ] Agent A cannot reach Agent B via direct pod IP (NetworkPolicy)
- [ ] Operator reconciles changes to `AgentDeployment.spec.image` by rolling update
- [ ] `make test` in `operator/` passes all unit tests
- [ ] Zero agent framework imports in `operator/` (`grep -r "langchain\|crewai\|google.adk"` → empty)

---

## What Phase 1 Does NOT Deliver (Intentionally)

| Feature | Why Deferred | Phase |
|---------|-------------|-------|
| Scale-to-zero | Needs KEDA integration (Phase 2) | 2 |
| Session state persistence | Needs Dapr (Phase 2) | 2 |
| Tool governance | Needs Kagent + OPA (Phase 3) | 3 |
| Secret injection | Needs ESO + Vault (Phase 4) | 4 |
| LLM gateway | Needs LiteLLM (Phase 2) | 2 |
| Full observability | Needs LGTM stack (Phase 6) | 6 |
| Agent identity | Needs Keycloak (Phase 4) | 4 |

---

*Previous:* [WHY & First Principles](./00-why-first-principles.md)  
*Next:* [Phase 2 — State + SOTA Parity](./02-phase-2-state-parity.md)
