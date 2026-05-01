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
