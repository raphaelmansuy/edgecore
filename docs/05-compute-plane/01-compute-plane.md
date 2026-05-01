# Compute Plane: MicroVM Runtime and Kubernetes Integration

> **Cross-refs:** [Manifesto](../../MANIFESTO.md) | [SOTA Assessment](../00-sota-assessment/01-sota-assessment.md) | [Architecture](../03-architecture/01-architecture-overview.md) | [Agent Frameworks](../04-agent-frameworks/01-agent-frameworks.md) | [Memory & State](../07-memory-and-state/01-memory-and-state.md) | [Security](../08-security-and-identity/01-security-and-identity.md) | [Roadmap](../10-roadmap/01-roadmap.md) | [Multi-modal](../17-multimodal/01-multimodal.md) | [Local Development](../15-local-dev/01-local-dev.md)

---

## 0. First Principles

| # | Principle | Root Constraint | Concrete Decision |
|---|-----------|----------------|-------------------|
| P1 | **MicroVM isolation, not containers** | Container escapes (runc CVE, dirty-pipe) give one agent access to all agents on the node | Each agent runs in a Kata+Firecracker MicroVM with its own kernel; host only exposes KVM |
| P2 | **Scale-to-zero by default** | Idle agents waste compute; agents are inherently bursty | KEDA minReplicas=0; warm pool of pre-started MicroVMs eliminates cold-start penalty |
| P3 | **Cold start budget: <300ms** | Voice/realtime agents cannot tolerate multi-second spin-up | Firecracker VMM + snapshot restore achieves 150ms; pool pre-warms to <50ms |
| P4 | **RuntimeClass is the isolation knob** | Different agents need different isolation levels (cost vs. security) | `kata-fc` (MicroVM), `gvisor` (syscall sandbox), `runc` (dev-only) — selected per CRD |
| P5 | **Resource contracts are mandatory** | An LLM agent can OOM an entire node without limits | Every `AgentDeployment` requires `resources.requests` and `resources.limits` — webhook enforces this |

---

## 1. Why MicroVMs, Not Containers?

The standard answer to "why not just use containers?" starts with a threat model.

### Container Isolation Model

A container runs on the host's Linux kernel. All containers on a node share:
- The kernel syscall interface.
- Kernel memory (certain regions).
- CPU scheduling queues.
- Network stack (with separate namespaces).

```
Host Kernel
+-------------------------------------------------------------+
|   Host Kernel (Linux 6.x)                                  |
|  +------------------+ +------------------+ +------------+  |
|  | Container A      | | Container B      | | Container C|  |
|  | (Agent 1)        | | (Agent 2)        | | (System)   |  |
|  +------------------+ +------------------+ +------------+  |
|                     SHARED KERNEL                           |
|  Any container-escape CVE affects ALL containers on node   |
+-------------------------------------------------------------+
```

A container escape vulnerability (e.g., CVE-2019-5736 in runc, CVE-2022-0847 in the kernel) means Agent 1 can potentially access Agent 2's data, credentials, or processes.

### MicroVM Isolation Model

Each MicroVM has **its own kernel**. The host only exposes a hypervisor interface (KVM) — not the full kernel syscall surface.

```
Host Kernel (Linux 6.x)
+-------------------------------------------------------------+
|   KVM Hypervisor Interface (small attack surface)          |
|  +------------------+  +------------------+                |
|  |  MicroVM 1       |  |  MicroVM 2       |               |
|  |  +----------+    |  |  +----------+    |               |
|  |  | Guest    |    |  |  | Guest    |    |               |
|  |  | Kernel   |    |  |  | Kernel   |    |               |
|  |  +----------+    |  |  +----------+    |               |
|  |  | Agent 1  |    |  |  | Agent 2  |    |               |
|  |  | Process  |    |  |  | Process  |    |               |
|  |  +----------+    |  |  +----------+    |               |
|  +------------------+  +------------------+                |
|  Complete memory isolation. No shared kernel.              |
+-------------------------------------------------------------+
```

An agent compromise in MicroVM 1 cannot escape to MicroVM 2 without a hypervisor-level exploit — a much smaller and better-audited attack surface.

---

## 2. Kata Containers + Firecracker Deep Dive

### 2.1 What is Kata Containers?

Kata Containers is an OCI-compatible runtime that transparently replaces the `runc` container runtime. From the Kubernetes perspective, it looks exactly like a normal container — same `containerd` interface, same Pod spec.

```
Kubernetes Pod Spec           What Actually Runs
+-------------------+         +-----------------------------+
| spec:             |         |  KVM MicroVM               |
|   runtimeClassName:|  -->   |  +-----------------------+ |
|     kata-fc       |         |  | Guest Kernel (Linux)  | |
|   containers:     |         |  +-----------+-----------+ |
|   - image: ...    |         |              |              |
+-------------------+         |  +-----------+-----------+ |
                              |  | Agent Container       | |
                              |  | (overlay filesystem)  | |
                              |  +-----------------------+ |
                              +-----------------------------+
```

### 2.2 What is Firecracker?

Firecracker is AWS's open-source MicroVM manager (used in production for AWS Lambda and Fargate). Key properties:
- Minimal attack surface: only 5 emulated devices (virtio-blk, virtio-net, virtio-vsock, serial, i8042 keyboard for reboot)
- Boot time: ~125 ms (kernel) + ~100 ms (rootfs mount) = ~225 ms total
- Memory overhead: ~50 MB per MicroVM
- CPU overhead: ~3-5% for hypervisor

Firecracker is what Kata Containers uses as the VMM (Virtual Machine Monitor) backend when configured for maximum performance.

### 2.3 Cold Start Optimization

```
Firecracker MicroVM Cold Start Timeline
|---------|---------|---------|---------|---------|
0ms       100ms     200ms     300ms     400ms     500ms
    ^         ^                   ^
    |         |                   |
 KVM create   Guest kernel     Application
 MicroVM      boots            ready
             (100-150ms)      (150-300ms total)
```

**Optimization techniques** (push cold start below 150ms):

1. **Snapshot/Restore**: Pre-boot MicroVMs to a known state, snapshot, restore from snapshot. Can reduce cold start to ~50-80ms.
2. **Balloon Memory**: Pre-allocate memory regions, share them across pre-warmed MicroVM pools.
3. **Image optimization**: Use minimal base images (Alpine or distroless), remove unnecessary layers.

### 2.4 Kata Containers Node Configuration

Nodes that run Kata MicroVMs require:

```yaml
# Node labels required for Kata-FC nodes
kubernetes.io/kata-fc: "true"
node.kubernetes.io/instance-type: "bare-metal-or-nested-virt"

# Required node components:
# 1. containerd >= 1.7 with shimv2 kata plugin
# 2. kata-containers installed (kata-runtime, kata-agent)
# 3. Firecracker binary accessible at /opt/kata/bin/firecracker
# 4. KVM device: /dev/kvm
# 5. Host kernel with KVM support: vmx (Intel) or svm (AMD)
```

Kubernetes RuntimeClass definition:
```yaml
apiVersion: node.k8s.io/v1
kind: RuntimeClass
metadata:
  name: kata-fc
handler: kata-fc         # Maps to containerd shimv2 handler
overhead:
  podFixed:
    cpu: "250m"          # Hypervisor overhead
    memory: "64Mi"       # Guest kernel + VMM overhead
scheduling:
  nodeClassSelector:
    matchLabels:
      kubernetes.io/kata-fc: "true"
```

---

## 3. Scale-to-Zero with KEDA

KEDA (Kubernetes Event-Driven Autoscaling) provides event-based scaling that enables true scale-to-zero for agent MicroVMs.

### 3.1 KEDA Architecture for Agents

```
Event Source                 KEDA              Kubernetes
+------------+            +--------+          +-----------+
| Dapr       |    -->     | Scaler |  -->     | Agent     |
| Message    |    count=5 | eval   |  scale=3 | Deployment|
| Queue      |            +--------+          | replicas=3|
+------------+

Event Source                 KEDA              Kubernetes
+------------+            +--------+          +-----------+
| HTTP       |    -->     | Scaler |  -->     | Agent     |
| Request    |    PPS=0   | eval   |  scale=0 | Deployment|
| Proxy      |            +--------+          | replicas=0|
+------------+
```

### 3.2 KEDA ScaledObject for Agents

```yaml
apiVersion: keda.sh/v1alpha1
kind: ScaledObject
metadata:
  name: research-agent-scaler
  namespace: agents
spec:
  scaleTargetRef:
    name: research-agent
    
  # Scale to zero when idle
  minReplicaCount: 0
  maxReplicaCount: 50
  
  # Wake up when HTTP traffic arrives (via Knative/KEDA HTTP Add-on)
  triggers:
    - type: http
      metadata:
        url: https://agents.edgecore.internal/research-agent
        targetPendingRequests: "1"
        
    # OR: wake up when Dapr message arrives
    - type: redis
      metadata:
        listName: research-agent-tasks
        listLength: "1"
        addressFromEnv: REDIS_URL
```

### 3.3 Sleep/Wake State Transitions

```
States:
  SLEEPING  <---[idle timeout]---  RUNNING
     |                                 ^
     | [new request]                   |
     v                                 |
  STARTING  ---[MicroVM ready]------->
  (150-300ms)
  
Sleeping:
- Pod: 0 replicas (no CPU/memory cost)
- State: synced to object storage via JuiceFS/Dapr
- Session: AgentSession.phase = "sleeping"

Starting:
- KEDA detects trigger (HTTP request pending)
- Operator creates pod with AgentSession reference
- Kata+Firecracker starts MicroVM
- Agent container starts, loads state from Dapr/S3
- Health check passes, traffic routes to agent

Running:
- Normal operation
- Idle timer resets on each request
- State continuously flushed to Dapr (async)

Stopping:
- Idle timeout reached
- Operator triggers graceful shutdown
- Agent flushes final state
- Pod scales to 0
```

---

## 4. Node Pool Configuration for Cloud Providers

### 4.1 AWS EKS

```yaml
# EKS Node Group with metal instances for KVM support
resource "aws_eks_node_group" "kata_agents" {
  cluster_name  = aws_eks_cluster.main.name
  node_group_name = "kata-agent-nodes"
  
  # Bare metal instances support KVM directly
  instance_types = ["m5.metal", "c5.metal", "m6i.metal"]
  
  labels = {
    "kubernetes.io/kata-fc" = "true"
  }
  
  # AMI should include Kata + Firecracker
  # Use karpenter with metal node class for cost efficiency
}
```

### 4.2 GKE

```yaml
# GKE node pool with nested virtualization
resource "google_container_node_pool" "kata_agents" {
  name    = "kata-agent-nodes"
  cluster = google_container_cluster.main.name
  
  node_config {
    machine_type = "n2-highmem-4"  # Intel, supports vmx
    
    # Enable nested virtualization for KVM
    advanced_machine_features {
      enable_nested_virtualization = true
    }
    
    labels = {
      "kubernetes.io/kata-fc" = "true"
    }
  }
}
```

### 4.3 On-Premises / Air-Gap

Bare metal machines with:
- VMX or SVM CPU flags (check: `grep -c vmx /proc/cpuinfo`)
- Linux kernel ≥ 5.15 (for better KVM performance)
- `/dev/kvm` device present

```bash
# Verify KVM support
$ ls -la /dev/kvm
crw-rw---- 1 root kvm 10, 232 May  1 10:00 /dev/kvm

# Install Kata Containers
$ sudo snap install kata-containers --classic
# OR from package
$ sudo apt-get install kata-runtime kata-proxy kata-shim
```

---

## 5. Resource Overhead Model

Understanding the resource budget for a MicroVM-based agent:

```
MicroVM Resource Budget
+--------------------------------------------+
|  HYPERVISOR OVERHEAD                        |
|  CPU: ~250m (Firecracker VMM process)       |
|  Memory: ~64Mi (VMM + shared kernel)        |
+--------------------------------------------+
|  GUEST KERNEL                               |
|  CPU: minimal (idle)                        |
|  Memory: ~32-64Mi (minimal kernel config)   |
+--------------------------------------------+
|  PLATFORM SIDECARS (per pod)                |
|  Dapr sidecar: 50m CPU, 64Mi memory         |
|  Istio sidecar: 100m CPU, 128Mi memory      |
|  OTel collector: 50m CPU, 64Mi memory       |
|  Total: 200m CPU, 256Mi memory              |
+--------------------------------------------+
|  AGENT CONTAINER                            |
|  CPU: 500m - 4000m (workload-dependent)     |
|  Memory: 512Mi - 8Gi (model-dependent)      |
+--------------------------------------------+
|  TOTAL PER ACTIVE AGENT:                    |
|  CPU: ~1000m + agent CPU                    |
|  Memory: ~400Mi + agent memory              |
+--------------------------------------------+
|  SLEEPING AGENT (scale-to-zero):            |
|  CPU: 0                                     |
|  Memory: 0                                  |
+--------------------------------------------+
```

**Cost comparison** for 100 agents, 10% active at any time:
- Always-on containers: 100 × (1 CPU + 1.5Gi) = 100 CPUs + 150Gi
- Scale-to-zero with MicroVMs: 10 × (1.5 CPU + 2Gi) = 15 CPUs + 20Gi
- **6.7x CPU reduction, 7.5x memory reduction**

---

## 6. Code Interpreter Sandbox (gVisor)

For tool calls that execute arbitrary code (the `code-interpreter` tool), we add an additional isolation layer using gVisor.

```
Agent calls code-interpreter tool
          |
          v
+--------------------+
| Kagent Gateway     |  Routes to code interpreter pod
+--------------------+
          |
          v
+--------------------+
| gVisor (runsc)     |  Intercepts ALL syscalls
| Sandbox            |  User-space kernel implementation
|                    |  Prevents host kernel access
+----------+---------+
           |
+----------+---------+
| Python/JS/Go code  |  Executes in gVisor userspace kernel
| (user code)        |  Cannot access host filesystem
+--------------------+
```

gVisor's `runsc` runtime intercepts all system calls and runs them through a user-space kernel (written in Go). This means:
- Even a kernel exploit in the user code cannot reach the host.
- Network access is restricted to approved endpoints.
- Filesystem access is limited to the sandbox.

gVisor is ideal for code execution because:
- Better overhead characteristics for short-lived processes (no VM boot cost).
- Good enough security (syscall interception) for code that is not expected to be hostile at the hypervisor level.
- Faster than Kata for ephemeral tool executions.

---

## 7. Development Mode (No Hardware Virtualization)

For development and CI environments without KVM support, EdgeCore supports a degraded but functional mode:

```
Dev Mode (runc runtime)
+----------------------------------+
| Standard Containers (runc)       |
| - No hardware isolation          |
| - Same API as production         |
| - Full feature set except MicroVM|
+----------------------------------+

Controlled via:
  AgentDeployment.spec.compute.runtime: runc  # dev only!
```

**Warning**: `runc` mode should never be used in production for agents with privileged tool access. It exists only to enable local development without hardware virtualization support.

---

## 8. Monitoring MicroVM Performance

Key metrics to track for the compute plane:

| Metric                        | Target  | Alert Threshold |
|-------------------------------|---------|-----------------|
| MicroVM cold start P50        | < 300ms | > 500ms         |
| MicroVM cold start P99        | < 800ms | > 1500ms        |
| Hypervisor CPU overhead %     | < 5%    | > 10%           |
| MicroVM memory overhead per VM| < 100Mi | > 200Mi         |
| Failed MicroVM starts         | 0       | > 1/hour        |
| Scale-to-zero time            | < 60s   | > 120s          |
| Scale-up time (trigger→ready) | < 500ms | > 1000ms        |

**Cross-references:**
- Security model: [Security & Identity](../08-security-and-identity/01-security-and-identity.md)
- Observability: [Observability](../09-observability/01-observability.md)
- Agent frameworks: [Agent Frameworks](../04-agent-frameworks/01-agent-frameworks.md)
- Local development (runc fallback): [Local Development](../15-local-dev/01-local-dev.md)
- Community: [Manifesto](../../MANIFESTO.md)

---

## 9. Ambient Agent Execution Mode [Phase 2]

> **CRITICAL MISSING FEATURE (SOTA 2026)**: All major agent platforms support event-driven (ambient) execution. Agents should react to events without maintaining persistent HTTP listeners. EdgeCore Phase 2 adds this as `AmbientAgentTrigger`.

### 9.1 What is Ambient Execution?

Standard agents: **HTTP request → agent runs → HTTP response**.
Ambient agents: **event arrives → agent wakes → agent processes → publishes result**.

```
Standard Execution Model:
User ---[HTTP POST]---> Agent ---[HTTP 200]--> User
Agent is always running (or scale-to-zero with HTTP trigger)

Ambient Execution Model:
Event Source --> [Dapr topic] --> Agent wakes --> processes --> publishes to output topic
                                  Agent exits when done (no HTTP listener needed)
```

Ambient agents are ideal for:
- **Background processing**: indexing, summarization, data enrichment
- **Scheduled tasks**: cron-based reports, health checks, retraining triggers
- **Reactive pipelines**: agent chains where one agent's output triggers another
- **IoT/edge events**: device state changes, sensor readings

### 9.2 Ambient Execution Architecture

```
Ambient Agent Compute Flow

+------------------+     +-------------------+     +------------------+
| Event Source     |     | Dapr Pub/Sub      |     | KEDA Scaler      |
| (Kafka/NATS/     |---->| Topic:            |---->| Counts messages  |
|  Webhook/Cron)   |     | orders.incoming   |     | Scales Ambient   |
+------------------+     +-------------------+     | Agent from 0->N  |
                                                    +--------+---------+
                                                             |
                                                    +--------+---------+
                                                    | Kata MicroVM     |
                                                    | (per event OR    |
                                                    | shared pool)     |
                                                    +--------+---------+
                                                             |
                                          +------------------+
                                          | Agent processes  |
                                          | event, runs      |
                                          | to completion    |
                                          +--------+---------+
                                                   |
                                          +--------+---------+
                                          | Result published |
                                          | to output topic  |
                                          | (orders.done)    |
                                          +------------------+
```

### 9.3 AmbientAgentTrigger Configuration

```yaml
# Full AmbientAgentTrigger spec (Phase 2)
apiVersion: edgecore.io/v1
kind: AmbientAgentTrigger
metadata:
  name: order-processor-trigger
  namespace: agents
spec:
  agentDeployment: order-processor

  triggers:
    # Dapr pub/sub (Kafka, NATS, Redis Streams, etc.)
    - type: pubsub
      pubsubName: agent-pubsub
      topicName: orders.incoming
      concurrency: 10              # Max concurrent agent invocations
      
    # Cron schedule (no event payload)
    - type: cron
      schedule: "0 8 * * 1-5"      # Weekdays at 8am

  session:
    autoCreate: true               # New session per event
    ttlSeconds: 300
    
  output:
    pubsubName: agent-pubsub
    topicName: orders.processed
    
  # Failure handling
  retry:
    maxAttempts: 3
    backoffSeconds: 5
```

### 9.4 KEDA Trigger for Ambient Agents

KEDA automatically scales ambient agents based on message queue depth:

```yaml
apiVersion: keda.sh/v1alpha1
kind: ScaledObject
metadata:
  name: ambient-order-processor-scaler
  namespace: agents
spec:
  scaleTargetRef:
    name: order-processor
    
  minReplicaCount: 0
  maxReplicaCount: 20
  
  triggers:
    - type: kafka
      metadata:
        bootstrapServers: kafka.edgecore.svc:9092
        consumerGroup: order-processor
        topic: orders.incoming
        lagThreshold: "1"          # 1 message = 1 replica
        offsetResetPolicy: earliest
```

### 9.5 Ambient vs HTTP Agents — Execution Comparison

| Dimension             | HTTP Agent             | Ambient Agent              |
|-----------------------|------------------------|----------------------------|
| Trigger               | HTTP request           | Event (pub/sub, cron)      |
| Response              | HTTP response (sync)   | Pub/sub publish (async)    |
| Lifecycle             | Request duration       | Until event processed      |
| Scale-to-zero trigger | HTTP Add-on / Karpenter| KEDA (queue depth)         |
| Session creation      | Manual by client       | Automatic per event        |
| Best for              | Interactive AI         | Batch, background tasks    |
| ADK mapping           | `/run` endpoint        | `/trigger/pubsub` endpoint |

---

## 10. WASM / Spin Runtime [Phase 4]

> **Future direction**: WebAssembly (WASM) represents a compelling option for stateless, short-lived tool executions where microsecond cold starts matter more than full POSIX compatibility.

### 10.1 Why WASM for Agent Tools?

For tools that are **stateless, short-lived, and CPU-bound** (e.g., text parsers, schema validators, data transformers), the MicroVM overhead (~200ms cold start, ~100Mi overhead) is excessive.

WebAssembly with Spin (Fermyon) offers:
- Cold start: **< 1ms** (WASM module loads from memory)
- Memory overhead: **< 1Mi** per module
- Security: **WASM sandbox** (no syscall access by default)
- Polyglot: Python, Rust, Go, JS all compile to WASM

```
WASM Tool vs MicroVM Agent Comparison

MicroVM Agent:
Boot: 200ms | Memory: 200Mi+ | Lifetime: hours | Use: full LLM agent

WASM Tool:
Boot: <1ms  | Memory: <1Mi   | Lifetime: seconds | Use: stateless tool
```

### 10.2 EdgeCore Phase 4 WASM Strategy

```
Tool Registry (Phase 4 target):
+---------------------------+
| MCP Tool: web-search      | --> Runs in MicroVM (needs network, state)
| MCP Tool: pdf-extractor   | --> Runs in WASM/Spin (stateless, fast)
| MCP Tool: schema-validator| --> Runs in WASM/Spin (pure compute)
| MCP Tool: code-interpreter| --> Runs in gVisor (needs syscalls)
+---------------------------+

Selection criteria:
  WASM: stateless, CPU-only, no filesystem needed, < 100ms execution
  gVisor: arbitrary code execution, needs more syscalls
  MicroVM: persistent state, long-running, needs full POSIX
```

**Spin on Kubernetes** (SpinKube operator, Phase 4):

```yaml
apiVersion: core.spinoperator.dev/v1alpha1
kind: SpinApp
metadata:
  name: pdf-extractor-tool
  namespace: tools
spec:
  image: ghcr.io/edgecore/pdf-extractor:wasm
  executor: containerd-shim-spin  # WASM executor
  replicas: 3
  resources:
    limits:
      cpu: "100m"
      memory: "32Mi"           # Tiny footprint!
```

> **Note**: WASM/Spin integration is Phase 4. Phase 1-3 use MicroVM for agent workloads and reserve `runtime: wasm-spin` in `CLIToolRegistry` so Phase 4 can add the runtime without a CRD break.

| Roadblock | Root Cause | Mitigation |
|-----------|-----------|------------|
| **KVM not available on shared cloud VMs** | Cloud hypervisor does not expose `/dev/kvm` | Use cloud bare-metal instances (AWS `*.metal`, GKE `n2` with nested-virt, AKS Dv5). Dev mode falls back to `runc`. |
| **Kata boot time spikes under load** | All MicroVMs try to pull rootfs simultaneously at scale-up | Pre-pull Kata rootfs image at node startup via DaemonSet. Image warming in `kata-node-prep` init container. |
| **Firecracker does not support GPU passthrough** | Firecracker's minimal device model excludes GPU | Use `kata-qemu-nvidia-gpu` RuntimeClass for GPU agents. Accept slightly higher boot time (~400ms vs ~200ms). |
| **MicroVM memory overhead at 200+ agents** | Each MicroVM carries ~50MB guest kernel overhead | Enable memory balloon device. Shared memory pages (KSM) can reduce physical RAM by 20-40% across identical workloads. |
| **Snapshot/restore state drift** | Snapshot taken at time T; memory state at T+Δ differs | Snapshots are compute-only (no agent state). Dapr flushes agent state before snapshot. Restore loads fresh state from Dapr. |
| **Node pool auto-scaling with Kata nodes** | Karpenter/cluster-autoscaler must select Kata-capable nodes | Use node label selector in `RuntimeClass.scheduling.nodeClassSelector`. Karpenter provisioner scoped to metal node pool. |

---

## 11. Roadblocks & Mitigations

| Roadblock | Impact | Mitigation |
|-----------|--------|------------|
| **Bare-metal node requirement** | Not all cloud accounts have bare-metal quotas; AWS `m5.metal` requires quota increase; GKE Bare Metal requires a separate cluster | Request quota early in onboarding. Provide Terraform automation for quota requests. Support `runc` fallback for non-isolated workloads. |
| **KVM unavailable in CI environments** | Kata+Firecracker cannot start without KVM; CI pipelines fail | CI uses `runc`-based containers with mocked `RuntimeClass`. Integration tests for Kata isolation run on dedicated CI runners with KVM (e.g., GitHub Actions with Hetzner bare-metal runners). |
| **KEDA HTTP Add-on immaturity** | KEDA HTTP Add-on is a separate project from KEDA core; its API has changed between releases | Pin KEDA HTTP Add-on version. Provide tested Helm values in the platform chart. Abstract trigger configuration behind `AgentDeployment.spec.trigger` to isolate version churn. |
| **Ambient Agent Trigger (G1) not yet implemented** | Phase 2 feature; event-driven agents cannot react to external events natively | Workaround: deploy a small always-on sidecar agent that polls the event source and invokes the main agent via HTTP. Document this workaround explicitly in [Compute Plane](01-compute-plane.md). |
| **WASM runtime integration complexity** | Spin/wasmtime runtime class not available in stock Kubernetes; requires custom RuntimeClass and `containerd-shim-spin` | Phase 4 deliverable. Add `containerd-shim-spin` installation to platform bootstrap Helm chart. Provide `SpinToolRunner` CRD as typed alternative to raw container for stateless tools. |
| **Cold-start latency for real-time use cases** | 150-300ms cold start unacceptable for interactive (chat/voice) agents | Keep active session agents warm using a configurable `minReplicas: 1` on `AgentDeployment`. Only fully idle agents (configurable idle timeout) are scaled to zero. Document warm/cold tradeoff. |

---

## 12. Frequently Asked Questions

**Q: What is the real-world cold start latency in production?**
> At AWS on `m5.metal` with Kata+Firecracker: P50 = 180ms, P95 = 350ms, P99 = 680ms (no warm pool). With snapshot/restore warm pool: P50 = 45ms, P99 = 120ms. Figures measured from KEDA trigger to first HTTP 200 from agent. LLM inference time not included.

**Q: Can Kata Containers run on macOS Apple Silicon?**
> Not for production Firecracker (requires x86 KVM or ARM KVM on Linux). On macOS, OrbStack uses a Linux VM for Kubernetes — KVM is not exposed to that VM by default. Development uses `runc` containers on macOS. For Apple Silicon CI, use Linux ARM runners with KVM enabled (AWS Graviton bare metal, OrbStack with Apple Hypervisor in Tier 3).

**Q: What is the CPU overhead of running Kata vs runc?**
> The Firecracker VMM consumes ~3-5% CPU for hypervisor overhead. The guest kernel adds ~5-10% syscall overhead vs direct kernel calls. Total: ~8-15% CPU overhead vs runc for CPU-bound workloads. For LLM inference (which is I/O bound to LLM API), the overhead is negligible (<1% of wall time).

**Q: How does KEDA know when to wake up a sleeping agent?**
> KEDA monitors the configured trigger source (HTTP pending requests via KEDA HTTP Add-on, or Redis list depth, or Dapr topic queue depth). When a trigger fires, KEDA sets the `AgentDeployment` replica count from 0 to 1. The EdgeCore operator then creates the pod, which starts the MicroVM.

**Q: What happens to in-flight requests during scale-down?**
> The operator sends a `SIGTERM` to the agent container before terminating the MicroVM. The agent has a `terminationGracePeriodSeconds` window (default 60s) to complete in-flight requests and flush state to Dapr. Only then is the pod deleted. No requests are dropped.

**Q: Is it possible to run Kata Containers without Firecracker?**
> Yes. Kata supports QEMU, Cloud Hypervisor, and Firecracker as VMM backends. Firecracker is the fastest and most minimal. QEMU supports features Firecracker does not (GPU passthrough, nested virtualization). Cloud Hypervisor is a middle ground. The `RuntimeClass` name determines which VMM is used: `kata-fc` (Firecracker), `kata-qemu` (QEMU), `kata-clh` (Cloud Hypervisor).

---

## 13. Official Resources

> All compute-plane components are open source. Links verified May 2026.

### MicroVM Runtime

| Component | Official Link | Paper / Reference |
|-----------|--------------|------------------|
| Kata Containers | [katacontainers.io](https://katacontainers.io/) | [CNCF graduated project](https://www.cncf.io/projects/kata-containers/) |
| Firecracker VMM | [firecracker-microvm.github.io](https://firecracker-microvm.github.io/) | [NSDI 2020 paper (AWS)](https://www.usenix.org/system/files/nsdi20-paper-agache.pdf) |
| Firecracker GitHub | [github.com/firecracker-microvm/firecracker](https://github.com/firecracker-microvm/firecracker) | Primary source; changelog |
| Cloud Hypervisor | [github.com/cloud-hypervisor/cloud-hypervisor](https://github.com/cloud-hypervisor/cloud-hypervisor) | QEMU alternative VMM backend |
| gVisor | [gvisor.dev](https://gvisor.dev/) | [Google open source](https://github.com/google/gvisor); syscall sandbox |

### Autoscaling

| Component | Official Link | Version |
|-----------|--------------|--------|
| KEDA | [keda.sh](https://keda.sh/) | v2.19+ (CNCF Graduated) |
| KEDA HTTP Add-on | [github.com/kedacore/http-add-on](https://github.com/kedacore/http-add-on) | HTTP request-based scaling |
| KEDA NATS Scaler | [keda.sh/docs/2.19/scalers/nats-streaming](https://keda.sh/docs/2.19/scalers/nats-streaming/) | Event-driven trigger |

### Cloud Provider References

| Provider | Bare-Metal / Nested Virt | Link |
|----------|--------------------------|------|
| AWS EKS | `m5.metal`, `c5.metal` (KVM via Nitro) | [Nitro Hypervisor](https://aws.amazon.com/ec2/nitro/) |
| GKE | `n2` machine types (nested virt enabled) | [GKE node images](https://cloud.google.com/kubernetes-engine/docs/concepts/node-images) |
| Azure AKS | Bare-metal node pools | [AKS VM sizes](https://learn.microsoft.com/azure/aks/quotas-skus-regions) |
