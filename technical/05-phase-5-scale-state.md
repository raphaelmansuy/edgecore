# 05 — Phase 5: Scale + File State

> **Duration:** ~6 weeks  
> **Prerequisite:** [Phase 4](./04-phase-4-identity.md) fully deployed and verified.  
> **Goal:** Agents have persistent POSIX file workspaces; coding agents work like Claude Code; operators can bring their own agent images (BYOA); cold starts drop below 50ms via MicroVM snapshots.
>
> **Cross-refs (docs/):** [Memory & State § JuiceFS](../docs/07-memory-and-state/01-memory-and-state.md) | [Compute Plane § Snapshots](../docs/05-compute-plane/01-compute-plane.md) | [BYOA](../docs/18-byoa/01-byoa.md) | [Agent Catalog](../docs/13-agent-catalog/01-agent-catalog.md)
>
> **Cross-refs (technical/):** [WHY & Principles](./00-why-first-principles.md) | [← Phase 4](./04-phase-4-identity.md) | [Phase 6 →](./06-phase-6-observability.md)

---

## WHY This Phase Exists

Phases 1–4 handle stateless agents and agents with key-value session state. But coding agents, data science agents, and file-processing agents are fundamentally file-native — they read, write, and diff files. They need a persistent workspace that:

1. Survives pod restarts (unlike `emptyDir`)
2. Is shared across multiple tool invocations in one session
3. Can be mounted into a fresh MicroVM on wake-up (scale-to-zero safe)
4. Is not a full PVC (too slow to provision, too expensive at rest)

Additionally:
- Cold start latency is still 150–300ms (Kata+FC MicroVM from scratch)
- Operators cannot bring their own agent images without the platform's tight coupling on the image format

Phase 5 addresses all three with: **JuiceFS** (POSIX on S3), **MicroVM snapshots** (sub-50ms resume), and **BYOA** (Bring Your Own Agent).

---

## Architecture: Phase 5 Components

```
+====================================================================+
|  CODING AGENT SESSION                                              |
|                                                                    |
|  +------------------+     +-------------------------------+       |
|  |  MicroVM Pod     |     |  JuiceFS Workspace Volume     |       |
|  |  (Kata+FC)       |     |  Backed by MinIO (S3)         |       |
|  |                  |     |  POSIX: read/write/stat/ls    |       |
|  |  /workspace ---->+---->+  Persists across pod restarts |       |
|  |  mounted at      |     |  Shared between tool sidecars |       |
|  |  /workspace      |     +-------------------------------+       |
|  +--------+---------+              |                              |
|           |                        v                              |
|  Cold start path:         +--------+--------+                     |
|  1. Restore MicroVM       |  MinIO (S3)     |                     |
|     snapshot (< 50ms)     |  Bucket per     |                     |
|  2. Mount JuiceFS vol     |  agent workspace|                     |
|  3. Agent ready           +----------------+                      |
+====================================================================+

+====================================================================+
|  BYOA PIPELINE                                                     |
|                                                                    |
|  1. User provides OCI image reference + AgentDeployment YAML      |
|  2. Operator validates: image scan, signature, resource limits     |
|  3. Platform injects: Dapr sidecar, token-refresher, OTel agent   |
|  4. Agent starts with zero platform code changes                   |
|                                                                    |
|  +----------------+   validate   +---------------------------+    |
|  |  User OCI img  +------------->+  Platform Admission       |    |
|  |  (any lang,    |              |  Webhook (Phase 1 + BYOA) |    |
|  |  any framework)|              |  - Trivy image scan       |    |
|  +----------------+              |  - Cosign signature verify|    |
|                                  |  - Resource limits enforce|    |
|                                  +---------------------------+    |
+====================================================================+
```

---

## Step 5.1 — MinIO Deployment (S3-Compatible Object Store)

**Why MinIO?** JuiceFS requires an S3-compatible object store. MinIO is Apache 2.0, operator-native, and runs entirely in-cluster. Using AWS S3 would create a cloud vendor dependency (violates Principle P2). Using NFS would be slower and operationally harder. See [Memory & State](../docs/07-memory-and-state/01-memory-and-state.md).

```bash
helm repo add minio https://operator.min.io/
helm upgrade --install minio-operator minio/operator \
  --namespace minio-operator --create-namespace

# Deploy a 4-node, 4-disk MinIO tenant
kubectl apply -f - <<'EOF'
apiVersion: minio.min.io/v2
kind: Tenant
metadata:
  name: edgecore-minio
  namespace: edgecore-system
spec:
  pools:
    - servers: 4
      volumesPerServer: 4
      volumeClaimTemplate:
        metadata:
          name: data
        spec:
          accessModes:
            - ReadWriteOnce
          resources:
            requests:
              storage: 50Gi
  requestAutoCert: true
EOF
```

- [ ] MinIO operator deployed
- [ ] MinIO tenant deployed (4 servers, 4 disks each)
- [ ] MinIO accessible from within cluster at `minio.edgecore-system.svc.cluster.local:9000`
- [ ] MinIO credentials stored in Vault (ESO-managed)

---

## Step 5.2 — JuiceFS (POSIX-on-S3 File System)

**Why JuiceFS?** JuiceFS provides a POSIX filesystem backed by object storage. It is the only production-grade open-source filesystem that supports: POSIX compliance, S3 backend, Kubernetes CSI, and scale-to-zero (volume can be mounted by a new pod after the original pod terminates). NFS requires a persistent NFS server; Ceph is operationally heavy; Longhorn is block-level, not POSIX.

```bash
helm repo add juicefs-csi-driver https://juicedata.github.io/charts/
helm upgrade --install juicefs-csi-driver juicefs-csi-driver/juicefs-csi-driver \
  --namespace kube-system
```

```yaml
# config/juicefs/storage-class.yaml
# WHY: A dedicated StorageClass for agent workspaces.
# reclaimPolicy: Retain — workspace persists even after pod deletion
# (BYOA agents should not lose work on crash)
apiVersion: storage.k8s.io/v1
kind: StorageClass
metadata:
  name: juicefs-workspace
provisioner: csi.juicefs.com
reclaimPolicy: Retain
volumeBindingMode: Immediate
parameters:
  csi.storage.k8s.io/provisioner-secret-name: juicefs-secret
  csi.storage.k8s.io/provisioner-secret-namespace: edgecore-system
  csi.storage.k8s.io/node-stage-secret-name: juicefs-secret
  csi.storage.k8s.io/node-stage-secret-namespace: edgecore-system
```

```yaml
# config/juicefs/juicefs-secret.yaml (template; real values from Vault via ESO)
apiVersion: v1
kind: Secret
metadata:
  name: juicefs-secret
  namespace: edgecore-system
type: Opaque
stringData:
  name: edgecore-workspace
  # MinIO S3 endpoint (in-cluster)
  metaurl: "redis://redis-master.edgecore-system.svc.cluster.local:6379/1"
  storage: s3
  bucket: "http://minio.edgecore-system.svc.cluster.local:9000/agent-workspaces"
  access-key: "${MINIO_ACCESS_KEY}"  # injected by ESO
  secret-key: "${MINIO_SECRET_KEY}"  # injected by ESO
```

#### AgentWorkspace CRD

```go
// operator/api/v1/agentworkspace_types.go
// WHY: The CRD tracks each agent's persistent workspace.
// Deleting an AgentWorkspace triggers a Retain policy check before
// data deletion — prevents accidental workspace wipe.
type AgentWorkspaceSpec struct {
    // AgentDeploymentRef is the agent that owns this workspace
    AgentDeploymentRef corev1.LocalObjectReference `json:"agentDeploymentRef"`

    // StorageSize is the maximum workspace size
    // +kubebuilder:default="10Gi"
    StorageSize resource.Quantity `json:"storageSize,omitempty"`

    // RetentionPolicy controls what happens when the agent is deleted
    // +kubebuilder:validation:Enum=retain;delete
    // +kubebuilder:default=retain
    RetentionPolicy string `json:"retentionPolicy,omitempty"`

    // ReadOnly mounts the workspace as read-only (useful for data analysis agents)
    // +kubebuilder:default=false
    ReadOnly bool `json:"readOnly,omitempty"`
}
```

The operator creates a `PersistentVolumeClaim` (using the `juicefs-workspace` StorageClass) for each `AgentWorkspace` and mounts it into the agent's `Deployment` at `/workspace`.

#### Coding agent deployment example

```yaml
apiVersion: edgecore.io/v1
kind: AgentDeployment
metadata:
  name: coding-agent
  namespace: agents
spec:
  framework: adk
  image: ghcr.io/edgecore-io/coding-agent:0.2.0
  workspace:
    enabled: true          # triggers AgentWorkspace creation
    storageSize: "20Gi"    # coding agents need more space
  resources:
    requests:
      cpu: "500m"
      memory: "1Gi"
    limits:
      cpu: "2"
      memory: "4Gi"
```

- [ ] JuiceFS CSI driver deployed
- [ ] `juicefs-workspace` StorageClass created
- [ ] `AgentWorkspace` CRD deployed
- [ ] Coding agent mounts `/workspace` via JuiceFS PVC
- [ ] File written to `/workspace` survives pod restart

---

## Step 5.3 — MicroVM Snapshot/Restore (Sub-50ms Cold Start)

**Why snapshots?** Phase 1 Kata+FC cold start is 150–300ms because each MicroVM boots a Linux kernel from scratch. Firecracker supports snapshotting a fully-booted MicroVM and resuming from the snapshot in <50ms. This enables true scale-to-zero without the penalty on wake-up. See [Compute Plane § Snapshots](../docs/05-compute-plane/01-compute-plane.md).

**How it works:** The operator creates a "warm" snapshot of each agent MicroVM after it has loaded its framework dependencies (but before receiving a session). On wake, the MicroVM is restored from this snapshot instead of rebooting. The snapshot is stored in the agent's JuiceFS workspace (so it persists and is accessible on any node).

```bash
# Node setup: enable snapshot support in the Firecracker Kata configuration
# (applied to nodes labeled edgecore.io/kata-snapshots=enabled)

cat > /etc/kata-containers/configuration-fc.toml << 'EOF'
[hypervisor.firecracker]
path = "/opt/kata/bin/firecracker"
kernel = "/opt/kata/share/kata-containers/vmlinux.container"
image = "/opt/kata/share/kata-containers/kata-containers.img"

# Enable snapshot/restore
enable_snapshot_feature = true
snapshot_dir = "/var/lib/kata/snapshots"
EOF
```

```go
// operator/internal/controller/agentdeployment_controller.go (addition)
// SnapshotSpec in AgentDeployment — enables snapshot-based cold start
type SnapshotSpec struct {
    // Enabled enables MicroVM snapshot/restore for this agent
    // +kubebuilder:default=false
    Enabled bool `json:"enabled,omitempty"`

    // WarmupSchedule is when to create/refresh the warm snapshot
    // (cron expression; default: every night at 2am)
    // +kubebuilder:default="0 2 * * *"
    WarmupSchedule string `json:"warmupSchedule,omitempty"`
}
```

```bash
# Snapshot creation script (run by CronJob created by operator)
# Creates a snapshot of a booted-but-idle MicroVM

#!/bin/bash
set -euo pipefail
AGENT_NAME="${1}"
NAMESPACE="${2}"
SNAPSHOT_PATH="/var/lib/kata/snapshots/${NAMESPACE}-${AGENT_NAME}"

# Get the Firecracker socket for this agent's MicroVM
FC_SOCKET=$(kubectl get pod -n "${NAMESPACE}" -l "edgecore.io/agent=${AGENT_NAME}" \
  -o jsonpath='{.items[0].metadata.annotations.kata\.io/firecracker-socket}')

# Create snapshot via Firecracker API
curl -X PUT --unix-socket "${FC_SOCKET}" \
  http://localhost/snapshot/create \
  -H "Content-Type: application/json" \
  -d "{
    \"snapshot_type\": \"Full\",
    \"snapshot_path\": \"${SNAPSHOT_PATH}/vm.snapshot\",
    \"mem_file_path\": \"${SNAPSHOT_PATH}/vm.mem\"
  }"

echo "Snapshot created: ${SNAPSHOT_PATH}"
```

- [ ] Snapshot configuration added to Firecracker Kata config
- [ ] `AgentDeployment.spec.snapshot` field added to CRD
- [ ] Snapshot CronJob created by operator for enabled agents
- [ ] Cold start from snapshot measured at < 50ms
- [ ] Snapshot stored in JuiceFS workspace (survives node rescheduling)

---

## Step 5.4 — BYOA: Bring Your Own Agent

**Why BYOA?** Enterprises have existing agent implementations they cannot rewrite. EdgeCore must be able to host third-party agent images while still providing platform services (state, identity, observability). See [BYOA](../docs/18-byoa/01-byoa.md).

**Security requirement:** BYOA agents must pass vulnerability scanning and signature verification before admission. The platform cannot trust external images unconditionally.

#### BYOA Admission Webhook

```go
// operator/internal/webhook/byoa_webhook.go
// WHY separate BYOA webhook: the standard AgentDeployment webhook validates
// platform-built images differently from BYOA images (which need more scrutiny)

func (w *BYOAWebhook) ValidateCreate(ctx context.Context, obj runtime.Object) error {
    agent := obj.(*edgev1.AgentDeployment)
    if !agent.Annotations["edgecore.io/byoa"] == "true" {
        return nil  // standard agent, use standard webhook
    }

    // 1. Verify image signature via Cosign
    if err := w.verifyCosignSignature(ctx, agent.Spec.Image); err != nil {
        return fmt.Errorf("BYOA image signature verification failed: %w", err)
    }

    // 2. Run Trivy vulnerability scan (must pass HIGH/CRITICAL threshold)
    if err := w.runTrivyScan(ctx, agent.Spec.Image); err != nil {
        return fmt.Errorf("BYOA image vulnerability scan failed: %w", err)
    }

    // 3. Verify agent declares required endpoints
    // (GET /health, POST /run) — without these, the platform cannot route to it
    if err := w.validateAgentContract(ctx, agent); err != nil {
        return fmt.Errorf("BYOA agent contract violation: %w", err)
    }

    return nil
}
```

```yaml
# Example BYOA agent deployment
# User provides their own image; platform injects sidecars
apiVersion: edgecore.io/v1
kind: AgentDeployment
metadata:
  name: enterprise-crm-agent
  namespace: agents
  annotations:
    edgecore.io/byoa: "true"
    # Cosign signature for image verification
    edgecore.io/image-signature: "sha256:abc123..."
spec:
  # User's own image — not from edgecore.io registry
  image: "registry.company.com/ai/crm-agent:1.0.0"

  # Platform injects Dapr, token-refresher, OTel into this image
  # The user's image does NOT need to include these
  platformInjection:
    dapr: true
    otel: true
    tokenRefresher: true

  # Standard resource limits still enforced (no bypass for BYOA)
  resources:
    requests:
      cpu: "250m"
      memory: "512Mi"
    limits:
      cpu: "2"
      memory: "4Gi"
```

#### BYOA Platform Contract (what user images must implement)

```
+================================================+
|  BYOA Agent Contract v1 (Platform Requirement) |
+================================================+
|  Required Endpoints:                           |
|  GET  /health          → {"status": "ok"}      |
|  POST /run             → accept JSON payload   |
|                           return JSON response |
|                                                |
|  Required Env Vars (injected by platform):     |
|  AGENT_SESSION_ID      session identifier      |
|  LITELLM_PROXY_URL     LLM gateway URL         |
|  DAPR_HTTP_PORT        Dapr sidecar port (3500)|
|  HITL_API_URL          HITL pause/resume API   |
|  OTEL_EXPORTER_ENDPOINT OTel collector         |
|                                                |
|  Optional Env Vars (if workspace enabled):     |
|  WORKSPACE_PATH        /workspace              |
|                                                |
|  NOT Required (platform handles):              |
|  LLM API keys          (via LITELLM_PROXY_URL) |
|  State management      (via Dapr)              |
|  Identity/auth         (via token-refresher)   |
+================================================+
```

- [ ] Cosign signature verification in admission webhook
- [ ] Trivy vulnerability scan in admission webhook
- [ ] BYOA annotation triggers enhanced admission checks
- [ ] Platform sidecars injected into BYOA image pods
- [ ] Test BYOA agent: third-party image starts and processes requests

---

## Step 5.5 — Resume Agents: Checkpoint + Restore Pattern

**Why Resume Agents?** ADK 2.0 introduces "Resume Agents" — long-running tasks that can be checkpointed and restored after an interruption (network partition, node preemption, budget pause). EdgeCore adapts this via MicroVM snapshot + Dapr state: the agent's process state (MicroVM) and conversation state (Dapr) are both preserved. See [SOTA Coverage Matrix § 3](./07-sota-coverage-matrix.md).

**Design:** Agents with `spec.resumable: true` have their MicroVM snapshot written to MinIO on each conversation turn. If the pod is evicted or crashes, KEDA triggers a restart; the operator restores the latest snapshot and merges it with the latest Dapr state. The agent resumes from the last checkpoint, not from cold start.

```go
// operator/api/v1/agentdeployment_types.go (addition)
type AgentDeploymentSpec struct {
    // Resumable enables checkpoint-and-restore for long-running agents.
    // When true: operator snapshots MicroVM after each turn; restores on restart.
    // Trade-off: adds ~200ms per turn for snapshot write; improves restart from 300ms to <50ms.
    // Use for: agents with sessions > 10 minutes or high restart cost.
    // +kubebuilder:default=false
    Resumable bool `json:"resumable,omitempty"`

    // CheckpointRetention is the number of checkpoints to retain per session.
    // Older checkpoints are deleted automatically.
    // +kubebuilder:default=3
    CheckpointRetention int `json:"checkpointRetention,omitempty"`
}
```

```go
// operator/internal/controller/agentdeployment_controller.go (addition)
// When spec.resumable=true, reconciler adds a CheckpointSidecar container
func (r *AgentDeploymentReconciler) addCheckpointSidecar(
    deployment *appsv1.Deployment,
    agent *edgev1.AgentDeployment,
) {
    if !agent.Spec.Resumable {
        return
    }
    // Checkpoint sidecar: listens on unix socket for CHECKPOINT/RESTORE commands
    // Triggered by the main agent container after each conversation turn.
    checkpointContainer := corev1.Container{
        Name:  "checkpoint-sidecar",
        Image: "ghcr.io/edgecore-io/checkpoint-sidecar:0.1.0",
        Env: []corev1.EnvVar{
            {Name: "CHECKPOINT_BUCKET", Value: "edgecore-snapshots"},
            {Name: "SESSION_ID", ValueFrom: fieldRef("metadata.name")},
            {Name: "AGENT_NAME", Value: agent.Name},
            {Name: "RETENTION", Value: strconv.Itoa(agent.Spec.CheckpointRetention)},
        },
        VolumeMounts: []corev1.VolumeMount{
            {Name: "checkpoint-socket", MountPath: "/var/run/checkpoint"},
        },
    }
    deployment.Spec.Template.Spec.Containers = append(
        deployment.Spec.Template.Spec.Containers,
        checkpointContainer,
    )
}
```

```python
# Agent SDK helper: call checkpoint sidecar after each turn
# Works for ADK, LangGraph, CrewAI, or any other framework.
import socket, json, os

CHECKPOINT_SOCKET = os.environ.get("CHECKPOINT_SOCKET", "/var/run/checkpoint/checkpoint.sock")

def checkpoint_after_turn(session_id: str, turn_number: int) -> None:
    """
    Signal the checkpoint sidecar to snapshot the MicroVM state.
    Called by the agent framework after each conversation turn (when resumable=true).
    ADK 2.0 Resume Agents equivalent: platform handles the actual snapshot.
    """
    if not os.path.exists(CHECKPOINT_SOCKET):
        return    # checkpoint sidecar not present; no-op

    with socket.socket(socket.AF_UNIX, socket.SOCK_STREAM) as sock:
        sock.connect(CHECKPOINT_SOCKET)
        sock.sendall(json.dumps({
            "command": "checkpoint",
            "session_id": session_id,
            "turn": turn_number,
        }).encode())
        response = json.loads(sock.recv(1024).decode())

    if not response.get("success"):
        # Checkpoint failure is non-fatal — log but continue
        # OTel span emitted by sidecar with error details
        pass
```

```bash
# CLI: manually rewind to a specific checkpoint (for debugging)
edgecore sessions rewind --session <session-id> --turn 3
# → Restores MicroVM snapshot from turn 3 + Dapr state from turn 3

# List available checkpoints for a session
edgecore sessions checkpoints --session <session-id>
# → turn=1  ts=2026-05-01T10:00:00Z  size=48MB
# → turn=3  ts=2026-05-01T10:05:00Z  size=51MB  ← latest
```

- [ ] `spec.resumable` field added to AgentDeploymentSpec CRD
- [ ] Checkpoint sidecar added to resumable agent pods
- [ ] Agent calls `checkpoint_after_turn()` in SDK helper after each turn
- [ ] Checkpoint stored in MinIO `edgecore-snapshots` bucket
- [ ] Pod eviction + restart restores from latest checkpoint (not cold start)
- [ ] `edgecore sessions checkpoints` CLI lists available checkpoints
- [ ] `edgecore sessions rewind --turn N` restores to turn N

---

## Step 5.6 — GPU Passthrough (BYOA vLLM Agents)

**Why GPU?** BYOA agents that run local LLMs (vLLM, Ollama, LM Studio backend) need GPU access. SOTA assessment marks GPU as `⚠️ partial`. Phase 5 adds the node labeling, device plugin, and RuntimeClass configuration. Full production GPU support (vGPU sharing, multi-GPU) is deferred to Phase 6+. See [SOTA Coverage Matrix § 2](./07-sota-coverage-matrix.md).

> **⚠️ Limitation**: Kata+Firecracker (MicroVM isolation) does NOT support GPU passthrough in the standard configuration. GPU access currently requires:
> 1. A non-Kata RuntimeClass (`runc`) for BYOA GPU agents, OR
> 2. Kata vGPU experimental support (not yet stable as of 2026-05)
>
> **Decision**: GPU agents run with `runtimeClassName: runc` in Phase 5 (reduced isolation). Kata+GPU (`kata-gpu` RuntimeClass) is tracked for Phase 6 when Kata vGPU matures.

```bash
# Install NVIDIA device plugin (node prerequisite: NVIDIA drivers installed)
helm repo add nvdp https://nvidia.github.io/k8s-device-plugin
helm upgrade --install nvdp nvdp/nvidia-device-plugin \
  --namespace kube-system \
  --set failOnInitError=false

# Label GPU-capable nodes
kubectl label node gpu-node-1 edgecore.io/gpu=true
kubectl label node gpu-node-1 nvidia.com/gpu.present=true
```

```yaml
# config/runtime/kata-gpu-runtimeclass.yaml
# Phase 5: GPU agents use runc (not Kata) for full driver access.
# Future: kata-gpu RuntimeClass when Kata vGPU is stable.
apiVersion: node.k8s.io/v1
kind: RuntimeClass
metadata:
  name: agent-gpu    # GPU-capable agents use this RuntimeClass
handler: runc        # runc for now; upgrade to kata-gpu in Phase 6+
scheduling:
  nodeSelector:
    edgecore.io/gpu: "true"
```

```go
// operator/api/v1/agentdeployment_types.go (addition)
type AgentResourcesSpec struct {
    // GPU enables GPU access for BYOA agents running local LLMs.
    // Sets runtimeClassName to agent-gpu and requests nvidia.com/gpu resources.
    // ⚠️ GPU agents run as runc (not Kata MicroVM) in Phase 5 — reduced isolation.
    // +kubebuilder:default=false
    GPU bool `json:"gpu,omitempty"`

    // GPUCount is the number of GPUs to allocate (default: 1)
    // +kubebuilder:default=1
    GPUCount int `json:"gpuCount,omitempty"`
}
```

```go
// operator: set runtimeClassName and GPU resource when spec.resources.gpu=true
func (r *AgentDeploymentReconciler) buildGPUDeployment(
    agent *edgev1.AgentDeployment,
    deployment *appsv1.Deployment,
) {
    if !agent.Spec.Resources.GPU {
        return
    }
    // ⚠️ Override RuntimeClass from kata to runc for GPU access
    runcRuntime := "agent-gpu"
    deployment.Spec.Template.Spec.RuntimeClassName = &runcRuntime

    // Add GPU resource request/limit
    gpuResource := corev1.ResourceList{
        "nvidia.com/gpu": *resource.NewQuantity(
            int64(agent.Spec.Resources.GPUCount), resource.DecimalSI,
        ),
    }
    for i := range deployment.Spec.Template.Spec.Containers {
        if deployment.Spec.Template.Spec.Containers[i].Name == "agent" {
            deployment.Spec.Template.Spec.Containers[i].Resources.Limits = gpuResource
            break
        }
    }
}
```

```yaml
# Example: BYOA vLLM agent with GPU access
apiVersion: edgecore.io/v1
kind: AgentDeployment
metadata:
  name: local-llm-agent
  namespace: agents
  annotations:
    edgecore.io/byoa: "true"
spec:
  image: "ghcr.io/myorg/vllm-agent:0.3.0"
  resources:
    gpu: true
    gpuCount: 1
  # ⚠️ GPU isolation warning: this agent runs as runc, not MicroVM.
  # Ensure image is verified (Cosign + Trivy) before enabling GPU.
```

- [ ] NVIDIA device plugin deployed in kube-system
- [ ] GPU node labeled `edgecore.io/gpu=true`
- [ ] `agent-gpu` RuntimeClass deployed with `handler: runc`
- [ ] `spec.resources.gpu: true` sets runtimeClassName to `agent-gpu`
- [ ] GPU resource requests/limits set to `nvidia.com/gpu: 1`
- [ ] Test: BYOA vLLM agent starts and `nvidia-smi` succeeds inside pod
- [ ] Admission webhook emits WARNING when GPU agent uses runc (not Kata)

---

## Phase 5 Roadblocks & Mitigations

| Roadblock | Root Cause | Mitigation |
|-----------|-----------|-----------|
| **MicroVM snapshot stale after image update** | Snapshot captures old process state; code upgraded | CronJob compares snapshot timestamp vs. image digest; invalidates stale snapshot; forces cold start |
| **JuiceFS mount fails on agent wake** | MinIO unreachable during JuiceFS cache miss | `initContainer` waits for JuiceFS mount readiness; timeout → pod fails → KEDA retries with backoff |
| **Checkpoint sidecar adds latency per turn** | S3 write latency (~80–200ms) | Async checkpoint: agent continues immediately; sidecar writes in background; next turn waits if previous checkpoint incomplete |
| **GPU: Kata+FC vGPU not stable** | Kata GPU passthrough requires VFIO, not yet production | runc RuntimeClass for GPU agents; note reduced isolation; upgrade to Kata vGPU when v3.x+ is stable |
| **BYOA CRITICAL CVE found mid-runtime** | Image scanned at admission, not continuously | Continuous scan CronJob (every 6h); `AgentDeployment.status.vulnerabilities` updated; Grafana alert → operator evicts pod |
| **Cosign verification fails for custom registries** | Registry does not support OCI referrers API | Allow `cosign.enabled: false` per BYOA with explicit operator override + audit log entry |

## Phase 5 Success Criteria

All of the following must be true before Phase 6 begins:

- [ ] MinIO deployed and accessible in-cluster
- [ ] JuiceFS CSI driver deployed; `juicefs-workspace` StorageClass available
- [ ] `AgentWorkspace` CRD deployed; coding agent has `/workspace` mounted
- [ ] File written to `/workspace` persists across pod restart
- [ ] Cold start from Firecracker snapshot measured at < 50ms
- [ ] Snapshot CronJob runs successfully and stores snapshot in workspace
- [ ] BYOA agent starts with third-party image (cosign verified)
- [ ] BYOA agent receives platform sidecars (Dapr, OTel, token-refresher)
- [ ] BYOA image with HIGH vulnerability rejected at admission
- [ ] `spec.resumable: true` agent checkpoints after each turn (MinIO `edgecore-snapshots`)
- [ ] Evicted resumable agent restores from checkpoint in <50ms (not 300ms cold start)
- [ ] `edgecore sessions rewind --turn N` restores agent to specified turn checkpoint
- [ ] GPU BYOA agent starts and `nvidia-smi` succeeds inside pod

---

## What Phase 5 Does NOT Deliver (Intentionally)

| Feature | Why Deferred | Phase |
|---------|-------------|-------|
| Full LGTM observability | Needs Grafana stack setup | 6 |
| Agent quality dashboards | Needs eval data + Grafana | 6 |
| A2A orchestration patterns | Needs full identity stack | 6 |
| Production eval datasets | Needs real agent runs | 6 |
| Advanced KEDA HTTP routing | Needs real load data | 6 |

---

*Previous:* [Phase 4 — Identity + Delegated Auth](./04-phase-4-identity.md)  
*Next:* [Phase 6 — Full Observability](./06-phase-6-observability.md)
