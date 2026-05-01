# Local Developer Experience: EdgeCore on OrbStack / K3S

> **Cross-refs:** [Manifesto](../../MANIFESTO.md) | [SOTA Assessment](../00-sota-assessment/01-sota-assessment.md) | [Architecture](../03-architecture/01-architecture-overview.md) | [Agent Frameworks](../04-agent-frameworks/01-agent-frameworks.md) | [Compute Plane](../05-compute-plane/01-compute-plane.md) | [Security & Identity](../08-security-and-identity/01-security-and-identity.md) | [Observability](../09-observability/01-observability.md) | [Roadmap](../10-roadmap/01-roadmap.md) | [CLI Tools](../11-cli-tools/01-cli-tools.md) | [Delegated Authentication](../14-delegated-auth/01-delegated-auth.md) | [**BYOA Guide**](../18-byoa/01-byoa.md)

---

## 1. WHY: The Inner Loop Is the Platform's First Impression

A developer's first encounter with EdgeCore is not a blog post or a conference talk. It is the moment they type `git clone` and ask: *can I run this?*

If the answer takes more than ten minutes, most developers stop. If it requires reading twenty pages of prerequisites, most developers stop. If it requires a beefy cloud VM because the local stack is too heavy, most developers stop.

```
The Inner Loop Problem

Developer writes code
         |
         v
   How long until they can
   see it running?
         |
     +---+------+
     |          |
   < 60s      > 10min
     |          |
  Flow state  Frustration
  Momentum    Context switch
  Adoption    Abandonment
```

**The inner loop is not a convenience feature. It is a primary determinant of whether a platform gets adopted.**

### 1.1 The EdgeCore Local Dev Challenge

EdgeCore's production architecture is intentionally heavy. It uses Kata+Firecracker MicroVMs (requires KVM), Istio service mesh, SPIRE workload identity, a full LGTM observability stack, Keycloak IdP, and OPA policy engine. Running all of this on a developer laptop would consume 16+ GB RAM and take 20+ minutes to boot.

The challenge is to make EdgeCore approachable on a MacBook Air M4 or an Ubuntu laptop with 8 GB RAM, without compromising the conceptual integrity of the platform.

### 1.2 First Principles

| # | Principle | Statement |
|---|-----------|-----------|
| P1 | One command | `edgecore dev up` starts the full local stack. Zero configuration required. |
| P2 | Sub-60s first boot | A developer with OrbStack already installed should see EdgeCore running in under 60 seconds. |
| P3 | Production parity of concepts | The same CRDs, the same agent contract, the same tool model — only the runtime layer changes. |
| P4 | Transparent substitutions | Every component substitution for dev mode is declared, not hidden. Developers know exactly what differs. |
| P5 | Graduated fidelity | Three tiers: container-only → lightweight K3S → full mesh. Developers choose their fidelity. |
| P6 | Hot reload first | Code changes propagate to the running agent in under 5 seconds. No image rebuild on every save. |
| P7 | Dev identity is explicit | A special dev token issuer replaces Keycloak for local testing. Every test token is clearly labelled. |
| P8 | DRY tooling | One `edgecore` CLI manages all tiers. No per-tier scripts. |

---

## 2. The Component Gap: What Changes Between Local and Production

Not every production component can run on a developer laptop. The following table maps each production component to its local equivalent and explains why the substitution is safe.

```
Component Substitution Map

Production                    Local Dev (Tier 2)              Why Safe
─────────────────────────────────────────────────────────────────────────────
Kata+Firecracker MicroVM  →   Standard runc container         Dev code isolation not needed;
                               (RuntimeClass: runc)            agent sandboxing is prod concern

Istio (full mesh)         →   Istio (ambient mode) OR         Ambient mode strips sidecar
                               no mesh + plain HTTP            overhead; full mTLS optional

SPIRE workload identity   →   Static dev certificates         CA issued per dev session;
                               (in-cluster cert-manager)       SPIFFE IDs preserved in format

Full Keycloak (prod)      →   Keycloak dev mode               Pre-seeded realm, dev users,
                               OR dev OIDC stub (dex)          no production realm policies

LGTM stack (full)         →   OTel Collector + Jaeger +       Grafana-compatible trace/metric
                               Prometheus (local)              API, no Loki/Tempo/Mimir cluster

TTS (Token Exchange Svc)  →   TTS dev mock                    Issues real JWT format tokens
                               (edgecore-tts-mock)             with configurable sub/scope

JuiceFS + MinIO           →   MinIO single-node               Same S3 API; no distributed FS

External Secrets Operator →   Kubernetes secrets + .env       ESO not needed; dev tokens
                               (no Vault integration)          injected directly

KEDA production triggers  →   KEDA dev triggers               Same autoscaling mechanism,
                               (lower thresholds)              lower scale targets
```

### 2.1 What Is Never Substituted

These components run identically in local and production because they are lightweight and their substitution would break the developer's mental model:

- **EdgeCore Operator** (Kubebuilder) — identical CRDs and reconcilers
- **OPA** — same policies evaluated the same way
- **Dapr** — same state API, same pub/sub model
- **Kagent MCP/A2A gateway** — same protocol, same tool registry
- **agent contract** (`GET /health`, OTel export) — unchanged
- **All CRDs** — `AgentDeployment`, `AgentSession`, `AgentPolicy`, `DelegatedCredential`, `TaskScope` — identical schemas

---

## 3. Development Tiers

```
                    Tier 1: Container             Tier 2: Local K3S           Tier 3: Full Platform
                    ─────────────────             ─────────────────           ─────────────────────

Runtime:            Docker / Podman               OrbStack K3S                OrbStack K3S (full)
                    (no Kubernetes)               K3S on Linux                OR K3D multi-node

Isolation:          Docker network                runc containers             Kata+Firecracker (where KVM available)

Mesh:               None                          Istio ambient OR none       Istio full sidecar

Identity:           Dev JWT (static)              Dex OIDC stub               Keycloak prod config

Observability:      stdout + OTel stdout          Jaeger + Prometheus         Full LGTM

Use case:           Agent framework dev           Platform integration dev    Pre-production testing
                    Tool authoring                CRD/operator dev            Security hardening

RAM needed:         512 MB                        2–4 GB                      8+ GB

Boot time:          < 5s                          < 60s                       3–10 min

Fidelity:           Agent contract only           Full CRD stack              Production parity
```

The three tiers are concentric: Tier 2 includes Tier 1. Tier 3 includes Tier 2. Moving up a tier adds fidelity without changing the agent code.

---

## 4. Prerequisites

### 4.1 macOS (Apple Silicon or Intel)

```
Required:
  OrbStack 1.7+           # https://orbstack.dev/download
  Homebrew                # https://brew.sh

Optional (recommended):
  Tilt 0.33+              # brew install tilt-dev/tap/tilt
  Helm 3.15+              # brew install helm
  kubectl                 # included in OrbStack
  edgecore CLI            # brew tap edgecore-io/tap && brew install edgecore
```

OrbStack provides:
- Docker-compatible container runtime
- Single-node Kubernetes cluster (`*.k8s.orb.local` wildcard domain)
- Direct ClusterIP/NodePort access from host (no port-forwarding needed)
- Automatic HTTPS via `*.orb.local` TLS termination

Check OrbStack is running:

```bash
orb status
# OrbStack is running
# Kubernetes: running (k3s v1.31.2+k3s1)
kubectl get nodes
# NAME         STATUS   ROLES                  VERSION
# orbstack     Ready    control-plane,master   v1.31.2+k3s1
```

### 4.2 Linux (Ubuntu 22.04 / Debian 12 / RHEL 9)

K3S is the recommended runtime for Linux local development. It is a certified Kubernetes distribution that runs as a single binary.

```bash
# Install K3S (server mode, single node)
curl -sfL https://get.k3s.io | \
  INSTALL_K3S_EXEC="--disable traefik --disable servicelb" \
  sh -

# Configure kubectl
mkdir -p ~/.kube
sudo cp /etc/rancher/k3s/k3s.yaml ~/.kube/config
sudo chown $(id -u):$(id -g) ~/.kube/config

# Verify
kubectl get nodes
# NAME     STATUS   ROLES                  VERSION
# ubuntu   Ready    control-plane,master   v1.31.2+k3s1

# Install Helm
curl https://raw.githubusercontent.com/helm/helm/main/scripts/get-helm-3 | bash

# Install Tilt
curl -fsSL https://raw.githubusercontent.com/tilt-dev/tilt/master/scripts/install.sh | bash

# Install edgecore CLI
curl -fsSL https://releases.edgecore.io/install.sh | bash
```

For KVM-accelerated Kata Containers on Linux (Tier 3 only):

```bash
# Check KVM availability
ls -la /dev/kvm
# crw-rw---- 1 root kvm 10, 232 ...
sudo modprobe kvm_intel   # or kvm_amd

# Install Kata Containers runtime
bash -c "$(curl -fsSL https://raw.githubusercontent.com/kata-containers/kata-containers/main/utils/kata-manager.sh) install"
```

---

## 5. Platform Architecture: Tier 2 Local

```
EdgeCore Local Dev Stack (Tier 2 — OrbStack / K3S)

 Developer Laptop
 ┌─────────────────────────────────────────────────────────────────┐
 │                                                                  │
 │  Browser / curl / edgecore CLI                                  │
 │       │                                                          │
 │  ─────┼──────────────────────────────────────────────────────   │
 │       │  Host Network (direct ClusterIP access)                  │
 │       │                                                          │
 │  ┌────v────────────────────────────────────────────────────┐    │
 │  │     OrbStack / K3S Cluster                               │    │
 │  │                                                          │    │
 │  │  ┌──────────────────┐  ┌──────────────────────────┐    │    │
 │  │  │  Ingress          │  │  edgecore-dev-identity    │    │    │
 │  │  │  Traefik/Nginx    │  │  (Dex OIDC stub)         │    │    │
 │  │  │  *.k8s.orb.local  │  │  keycloak.k8s.orb.local  │    │    │
 │  │  └──────┬───────────┘  └──────────────────────────┘    │    │
 │  │         │                                                │    │
 │  │  ┌──────v───────────────────────────────────────────┐   │    │
 │  │  │  EdgeCore Control Plane                          │   │    │
 │  │  │  ┌─────────────────┐  ┌────────────────────┐    │   │    │
 │  │  │  │  EdgeCore        │  │  Kagent MCP/A2A    │    │   │    │
 │  │  │  │  Operator        │  │  Gateway           │    │   │    │
 │  │  │  │  (Kubebuilder)   │  │  gateway.k8s.orb.l │    │   │    │
 │  │  │  └─────────────────┘  └────────────────────┘    │   │    │
 │  │  └──────────────────────────────────────────────────┘   │    │
 │  │                                                          │    │
 │  │  ┌───────────────────────────────────────────────────┐  │    │
 │  │  │  Compute Plane (runc containers, no Kata in T2)  │  │    │
 │  │  │  ┌─────────────────────┐  ┌────────────────────┐ │  │    │
 │  │  │  │  Agent Pod          │  │  Agent Pod         │ │  │    │
 │  │  │  │  (your-agent:dev)   │  │  (tools:dev)       │ │  │    │
 │  │  │  │  + Dapr sidecar     │  │  + Dapr sidecar    │ │  │    │
 │  │  │  │  + OTel collector   │  │  + OTel collector  │ │  │    │
 │  │  │  └─────────────────────┘  └────────────────────┘ │  │    │
 │  │  └───────────────────────────────────────────────────┘  │    │
 │  │                                                          │    │
 │  │  ┌───────────────────────────────────────────────────┐  │    │
 │  │  │  Platform Services                                │  │    │
 │  │  │  Redis  PostgreSQL  MinIO  OPA  Dapr  Jaeger      │  │    │
 │  │  │  Prometheus  edgecore-tts-mock                    │  │    │
 │  │  └───────────────────────────────────────────────────┘  │    │
 │  │                                                          │    │
 │  │  Live file sync: host src/ → agent container /app/src   │    │
 │  │  (Tilt watch → kubectl cp / BuildKit incremental)       │    │
 │  └──────────────────────────────────────────────────────────┘    │
 │                                                                  │
 └─────────────────────────────────────────────────────────────────┘

Service URLs (OrbStack — no port-forwarding needed):
  EdgeCore API:  https://api.k8s.orb.local
  Kagent GW:     https://gateway.k8s.orb.local
  OpenWebUI:     https://ui.k8s.orb.local
  Jaeger:        https://jaeger.k8s.orb.local
  Prometheus:    https://prometheus.k8s.orb.local
  MinIO:         https://minio.k8s.orb.local
  Keycloak/Dex:  https://identity.k8s.orb.local
```

---

## 6. `edgecore dev` CLI

The `edgecore dev` command manages the full local lifecycle. It is a thin wrapper over Helm, kubectl, and Tilt that applies the right profile for the target tier.

```
edgecore dev COMMAND [FLAGS]

Commands:
  up      Start the local EdgeCore stack
  down    Stop the stack (keeps data volumes)
  reset   Stop the stack and delete all data volumes
  status  Show running components and their health
  logs    Stream logs from all components
  token   Issue a dev JWT for testing (no real OIDC)
  sync    Manually trigger code sync to a running agent pod
  lint    Validate AgentDeployment CRDs against current schema
  doctor  Diagnose common local environment problems

Flags:
  --tier int        Development tier: 1 (container), 2 (k3s), 3 (full)
                    Default: 2
  --agents strings  Comma-separated list of agent names to start
                    Default: all agents in ./agents/
  --profile string  Helm values profile override
                    Default: dev
  --no-tilt         Skip Tilt hot-reload (use for CI)
  --namespace string Kubernetes namespace
                    Default: edgecore-dev
  --kubeconfig string  Path to kubeconfig
                    Default: ~/.kube/config (OrbStack context)
```

### 6.1 First-time Setup (< 60s)

```bash
# 1. Install edgecore CLI (once)
brew tap edgecore-io/tap && brew install edgecore

# 2. Start local stack (downloads ~400 MB of images on first run)
edgecore dev up
# ✓ Detected OrbStack Kubernetes (k3s v1.31.2)
# ✓ Namespace edgecore-dev created
# ✓ Helm chart edgecore/platform installed (profile: dev)
# ✓ EdgeCore Operator ready (30s)
# ✓ Platform services ready (Redis, PostgreSQL, MinIO, OPA, Dapr)
# ✓ Kagent gateway ready: https://gateway.k8s.orb.local
# ✓ Dev identity ready: https://identity.k8s.orb.local
# ✓ Tilt watching ./agents/ for changes
#
# EdgeCore is running. Open: https://ui.k8s.orb.local
# Dev token: edgecore dev token --user dev-alice

# 3. Issue a dev token
edgecore dev token --user dev-alice
# eyJhbGciOiJSUzI1NiIsInR5cCI6IkpXVCJ9...
# Token valid for 8h. Subject: dev-alice. Scope: all.
# [DEV TOKEN — NOT FOR PRODUCTION USE]

# 4. Deploy your agent
cd my-research-agent/
edgecore dev up --agents my-research-agent
# ✓ AgentDeployment/my-research-agent applied
# ✓ Agent pod ready (my-research-agent:dev)
# ✓ Tilt watching ./src/ for live sync
```

### 6.2 `edgecore dev doctor`

Diagnoses the most common local environment problems:

```bash
edgecore dev doctor
# Checking prerequisites...
#   ✓ kubectl  1.31.2
#   ✓ helm     3.15.1
#   ✓ tilt     0.33.6
#   ✗ OrbStack Kubernetes: not running
#     → Run: orb start k8s
#   ✓ Available RAM: 12 GB (min 4 GB required for Tier 2)
#   ✓ Available disk: 22 GB (min 10 GB required)
#   ✓ Docker daemon: running
#   ✓ KVM: not available (Tier 3 requires KVM for Kata Containers)
#     → Tier 1 and 2 are available on this machine
#
# Summary: 1 problem found. Fix OrbStack Kubernetes, then retry.
```

---

## 7. Helm Profile System

The EdgeCore Helm chart uses a layered values system. `values.yaml` defines production defaults. Profile overlays add or replace values for specific environments.

```
Helm values precedence (last wins):

  values.yaml              ← production defaults
       +
  values-dev.yaml          ← dev profile (Tier 2 standard)
       +
  values-dev-tier1.yaml    ← Tier 1 overrides (no K8s components)
  values-dev-tier3.yaml    ← Tier 3 overrides (Kata enabled)
       +
  values-local.yaml        ← user-local overrides (gitignored)
```

### 7.1 Core `values-dev.yaml`

```yaml
# helm/charts/edgecore/values-dev.yaml
global:
  profile: dev
  domain: k8s.orb.local         # OrbStack wildcard domain
  imageTag: dev
  imagePullPolicy: IfNotPresent  # Use local images without push
  devMode: true

# Component substitutions for dev
computePlane:
  runtime: runc                  # runc instead of kata+firecracker
  runtimeClass: ""               # No RuntimeClass in Tier 2
  resourceLimits:
    cpu: "1"                     # Relaxed limits for dev
    memory: "1Gi"

mesh:
  enabled: false                 # No Istio in Tier 2 (plain HTTP)
  # Set to true for Tier 3 with OrbStack-specific flags

identity:
  provider: dex                  # Dex OIDC stub instead of Keycloak
  devTokens:
    enabled: true
    issuer: "https://identity.k8s.orb.local"
    preseededUsers:
      - sub: dev-alice
        email: alice@dev.local
        groups: [researchers, admins]
      - sub: dev-bob
        email: bob@dev.local
        groups: [researchers]
      - sub: dev-charlie
        email: charlie@dev.local
        groups: [users]

delegatedAuth:
  tts:
    mode: mock                   # edgecore-tts-mock instead of real TTS
    # Issues real JWT format Txn-Tokens with configurable claims
    # All TTS API endpoints are identical to production
    autoApprove: true            # Skip OPA check in dev (for speed)

observability:
  jaeger:
    enabled: true
    image: jaegertracing/all-in-one:1.57
  prometheus:
    enabled: true
    retention: 24h               # Local only, no remote write
  grafana:
    enabled: true                # Lightweight local Grafana
  loki:
    enabled: false               # Skip Loki in Tier 2 (use kubectl logs)
  tempo:
    enabled: false               # Jaeger replaces Tempo in Tier 2

storage:
  minio:
    mode: standalone             # Single-node MinIO
    persistence:
      size: 5Gi                  # Smaller volume for dev
  juicefs:
    enabled: false               # JuiceFS not needed; use MinIO directly

secrets:
  eso:
    enabled: false               # No External Secrets Operator in dev
  mountAsFiles: true             # Mount secrets as files from local K8s secrets

keda:
  enabled: true                  # Keep KEDA; same autoscaling behavior
  minReplicaCount: 0             # Allow scale-to-zero in dev
  maxReplicaCount: 2             # Limit max replicas for resource safety

# Hot-reload configuration (Tilt integration)
hotReload:
  enabled: true
  syncPaths:
    - source: ./src
      dest: /app/src
    - source: ./agents
      dest: /app/agents
  restartOnSync: false           # In-process reload where possible
  watchInterval: 500ms
```

### 7.2 Tier 3 Overlay (Full Platform)

```yaml
# helm/charts/edgecore/values-dev-tier3.yaml
computePlane:
  runtime: kata
  runtimeClass: kata-fc          # Kata + Firecracker

mesh:
  enabled: true
  istioVersion: "1.24"
  # OrbStack-specific Istio CNI flags
  cni:
    cniBinDir: /var/lib/rancher/k3s/data/current/bin
    cniConfDir: /var/lib/rancher/k3s/agent/etc/cni/net.d
  ambient: false                 # Full sidecar mode in Tier 3

identity:
  provider: keycloak
  devTokens:
    enabled: true                # Keep dev tokens for easy testing

delegatedAuth:
  tts:
    mode: real                   # Real TTS (Keycloak extension)
    autoApprove: false

observability:
  loki:
    enabled: true
  tempo:
    enabled: true
```

---

## 8. Hot Reload with Tilt

Tilt is the developer-loop engine. It watches source files and syncs changes to running containers without rebuilding images.

```
Hot Reload Flow

Developer saves file.py
         │
         ▼
  Tilt detects change
  (inotify watch, < 100ms)
         │
         ▼
  Incremental BuildKit build
  OR direct file sync
         │
         ▼  (< 5 seconds total)
  kubectl cp → running agent pod
  OR image layer rebuild (if deps changed)
         │
         ▼
  Agent process receives SIGHUP
  OR auto-restart via watchdog
         │
         ▼
  Agent ready with new code
  Agent state in Redis preserved across restarts
```

### 8.1 `Tiltfile`

The `Tiltfile` at the workspace root is auto-generated by `edgecore dev up`. Developers can extend it:

```python
# Tiltfile (auto-generated base — extend in Tiltfile.local)

load('ext://helm_resource', 'helm_resource', 'helm_repo')

# Core platform (rarely changes — build once)
helm_repo('edgecore', 'https://charts.edgecore.io')
helm_resource('edgecore-platform', 'edgecore/platform',
  flags=['--values', 'helm/values-dev.yaml'],
  resource_deps=[])

# Your agent (hot-reload enabled)
docker_build(
  'ghcr.io/my-org/my-research-agent',
  './agents/my-research-agent',
  dockerfile='./agents/my-research-agent/Dockerfile.dev',
  live_update=[
    # Sync source files without rebuilding
    sync('./agents/my-research-agent/src', '/app/src'),
    # Restart process if requirements.txt changes
    run('pip install -r /app/requirements.txt',
        trigger='./agents/my-research-agent/requirements.txt'),
  ]
)

k8s_yaml('./agents/my-research-agent/k8s/agent-deployment-dev.yaml')

# Open browser automatically
k8s_resource('my-research-agent',
  port_forwards=['8080:8080'],
  links=['http://my-research-agent.k8s.orb.local'])
```

### 8.2 Dockerfile.dev vs Dockerfile

The dev Dockerfile installs dev dependencies and enables hot-reload:

```dockerfile
# agents/my-research-agent/Dockerfile.dev
FROM python:3.12-slim

WORKDIR /app

# Install deps (cached layer — only rebuild if requirements change)
COPY requirements.txt requirements-dev.txt ./
RUN pip install -r requirements.txt -r requirements-dev.txt

# Source is NOT copied — it is synced live by Tilt
# This makes the dev image layer stable across code changes

# Watchdog for process restart on sync
RUN pip install watchdog

COPY entrypoint-dev.sh ./
RUN chmod +x entrypoint-dev.sh

ENV EDGECORE_DEV_MODE=true
ENV EDGECORE_HOT_RELOAD=true

CMD ["./entrypoint-dev.sh"]
```

```bash
#!/bin/bash
# entrypoint-dev.sh — hot-reload entry point

# Wait for /app/src to be synced by Tilt
until [ -f /app/src/main.py ]; do sleep 0.5; done

# Run with watchmedo for auto-restart on file change
exec watchmedo auto-restart \
  --patterns="*.py" \
  --recursive \
  --directory=/app/src \
  -- python /app/src/main.py
```

---

## 9. OrbStack-Specific Configuration

OrbStack provides the best developer experience on macOS. These configurations unlock its full potential for EdgeCore.

### 9.1 Istio on OrbStack (Tier 3)

OrbStack's Kubernetes uses K3S under the hood with Flannel CNI. Installing Istio requires specific CNI path overrides:

```bash
# Install Istio with OrbStack-compatible CNI paths
istioctl install --set profile=minimal \
  --set values.cni.cniBinDir=/var/lib/rancher/k3s/data/current/bin \
  --set values.cni.cniConfDir=/var/lib/rancher/k3s/agent/etc/cni/net.d \
  --set values.pilot.env.PILOT_ENABLE_WORKLOAD_ENTRY_AUTOREGISTRATION=true \
  -y

# Verify
kubectl get pods -n istio-system
# NAME                      READY   STATUS
# istiod-7d9c8b6b9d-xxx     1/1     Running
# istio-cni-node-yyy        1/1     Running
```

For ambient mode (lower resource usage, suitable for Tier 2 on capable hardware):

```bash
istioctl install --set profile=ambient \
  --set values.cni.cniBinDir=/var/lib/rancher/k3s/data/current/bin \
  --set values.cni.cniConfDir=/var/lib/rancher/k3s/agent/etc/cni/net.d \
  -y
```

### 9.2 Local Image Builds

OrbStack shares the Docker image cache with Kubernetes — no push to a registry is needed:

```bash
# Build image locally
docker build -t ghcr.io/my-org/my-research-agent:dev \
  -f Dockerfile.dev .

# Deploy directly — image is already available in the cluster
kubectl set image deployment/my-research-agent \
  agent=ghcr.io/my-org/my-research-agent:dev

# Always use a non-:latest tag for local images
# Set imagePullPolicy: IfNotPresent in your deployment YAML
```

### 9.3 Service Access

OrbStack exposes all Kubernetes services directly from the Mac host. No `kubectl port-forward` required:

```bash
# ClusterIP services are accessible by IP directly
kubectl get svc -n edgecore-dev
# NAME          TYPE        CLUSTER-IP       PORT(S)
# api           ClusterIP   192.168.194.10   8080/TCP
# gateway       ClusterIP   192.168.194.11   8081/TCP
# identity      ClusterIP   192.168.194.12   8080/TCP
# prometheus    ClusterIP   192.168.194.13   9090/TCP
# jaeger        ClusterIP   192.168.194.14   16686/TCP

# Access any service by ClusterIP or .k8s.orb.local domain
curl https://api.k8s.orb.local/v1/health
curl https://gateway.k8s.orb.local/v1/agents
open https://jaeger.k8s.orb.local
```

### 9.4 Resource Recommendations

| Machine | RAM | Tier | Recommended Config |
|---------|-----|------|--------------------|
| MacBook Air M4 (8 GB) | 8 GB | 2 | `--profile dev --no-observability` |
| MacBook Pro M3 (16 GB) | 16 GB | 2 | `--profile dev` (default) |
| MacBook Pro M4 Max (36+ GB) | 36+ GB | 3 | `--profile dev-tier3` |
| Linux (8 GB) | 8 GB | 2 | K3S + `--profile dev` |
| Linux (16+ GB) | 16+ GB | 2–3 | K3S + `--profile dev` / `dev-tier3` |

---

## 10. K3S on Linux

K3S is the recommended Kubernetes for Linux developer machines. It is a single binary, uses 512 MB RAM at idle, and supports all EdgeCore features.

### 10.1 Install and Configure

```bash
# Install K3S
curl -sfL https://get.k3s.io | \
  INSTALL_K3S_EXEC="--disable traefik --disable servicelb \
                    --write-kubeconfig-mode 644" \
  sh -

# Configure kubectl
export KUBECONFIG=/etc/rancher/k3s/k3s.yaml
echo 'export KUBECONFIG=/etc/rancher/k3s/k3s.yaml' >> ~/.bashrc

# Install Helm
curl https://raw.githubusercontent.com/helm/helm/main/scripts/get-helm-3 | bash

# Configure local domain resolution (equiv. to OrbStack's *.k8s.orb.local)
# Add to /etc/hosts:
echo "127.0.0.1  api.k8s.local gateway.k8s.local identity.k8s.local \
      ui.k8s.local jaeger.k8s.local prometheus.k8s.local minio.k8s.local" \
  | sudo tee -a /etc/hosts

# Install Ingress-NGINX
kubectl apply -f \
  https://raw.githubusercontent.com/kubernetes/ingress-nginx/controller-v1.10.1/deploy/static/provider/cloud/deploy.yaml

# Update edgecore dev values for Linux
cat > values-local.yaml << 'EOF'
global:
  domain: k8s.local   # Use k8s.local instead of k8s.orb.local on Linux
EOF
```

### 10.2 K3D as Alternative (Docker-in-Docker)

K3D runs K3S inside Docker, which is useful when you need multiple clusters or want to reset quickly:

```bash
# Install K3D
curl -s https://raw.githubusercontent.com/k3d-io/k3d/main/install.sh | bash

# Create EdgeCore dev cluster
k3d cluster create edgecore-dev \
  --servers 1 \
  --agents 0 \
  --port "80:80@loadbalancer" \
  --port "443:443@loadbalancer" \
  --k3s-arg "--disable=traefik@server:0" \
  --k3s-arg "--disable=servicelb@server:0"

# Use the cluster
kubectl config use-context k3d-edgecore-dev

# Start EdgeCore
edgecore dev up --profile dev
```

K3D advantages for dev:
- `k3d cluster delete edgecore-dev` resets everything in 5 seconds
- Multiple clusters for parallel experiments
- Simulates LoadBalancer services via Docker port binding
- Works without sudo on most Linux setups

---

## 11. Dev Identity and Tokens

In Tier 2, the production Keycloak IdP is replaced by [Dex](https://dexidp.io/), a lightweight OIDC server, OR by the `edgecore-dev-identity` static token issuer. Both options produce standard-format JWTs that the EdgeCore platform accepts.

### 11.1 Dev Token Issuer

For fully offline development (no external OIDC), `edgecore dev token` issues signed JWTs directly:

```bash
# Issue a token for a pre-seeded user
edgecore dev token --user dev-alice
# [DEV] Issued token for dev-alice
# Subject:   dev-alice
# Email:     alice@dev.local
# Groups:    researchers, admins
# Scope:     openid profile email groups search:read files:read files:write summarize:read
# Expires:   8h from now
# Issuer:    https://identity.k8s.orb.local (DEV ISSUER)
#
# JWT: eyJhbGciOiJSUzI1NiIsInR5cCI6IkpXVCIsImtpZCI6ImRldi0yMDI2In0...
# ⚠️  DEV TOKEN — NOT FOR PRODUCTION USE

# Copy token to clipboard (macOS)
edgecore dev token --user dev-alice | pbcopy

# Use in curl
TOKEN=$(edgecore dev token --user dev-alice)
curl -H "Authorization: Bearer $TOKEN" \
     https://api.k8s.orb.local/v1/agents

# Use in Python tests
import subprocess, os
def dev_token(user="dev-alice"):
    return subprocess.check_output(
        ["edgecore", "dev", "token", "--user", user]
    ).decode().strip()
```

Dev tokens are clearly labelled in JWT claims:

```json
{
  "iss": "https://identity.k8s.orb.local",
  "sub": "dev-alice",
  "email": "alice@dev.local",
  "groups": ["researchers", "admins"],
  "scope": "openid profile email groups search:read files:read files:write summarize:read",
  "edgecore_dev": true,
  "edgecore_dev_warning": "DEV TOKEN — NOT FOR PRODUCTION USE",
  "exp": 1747324800,
  "iat": 1747296000
}
```

The `edgecore_dev: true` claim causes the production platform to reject these tokens (the issuer is not trusted in production). Dev tokens cannot accidentally be used in production environments.

### 11.2 Delegated Auth in Dev Mode

The TTS mock (`edgecore-tts-mock`) issues real-format Txn-Tokens with auto-approval:

```bash
# Issue a dev Txn-Token for testing delegated flows
edgecore dev token --user dev-alice --delegate-to orchestrator-agent \
  --tool web-search --scope search:read
# [DEV] Issued Txn-Token
# sub:    dev-alice
# req_wl: spiffe://edgecore.io/ns/agents/sa/orchestrator-agent
# txn:    txn-dev-4a7b-c9d2 (prefixed with "dev-" in dev mode)
# scope:  search:read
# tctx:   {"tool_id":"web-search","operation":"search"}
# ⚠️  DEV TXN-TOKEN — NOT FOR PRODUCTION USE
```

See [Delegated Authentication](../14-delegated-auth/01-delegated-auth.md) for production delegation flows.

---

## 12. Local Observability

Tier 2 replaces the full LGTM stack with a lighter combination that provides the same developer experience:

```
Production LGTM                    Dev Equivalent
───────────────                    ──────────────
Grafana Tempo           →          Jaeger all-in-one (same OTLP API)
Loki                    →          kubectl logs + stern
Mimir (Prometheus)      →          Prometheus single-node
Grafana                 →          Grafana (same, lighter datasources)
OTel Collector          →          OTel Collector (identical config)
```

### 12.1 Accessing Dev Observability

```bash
# View traces (open Jaeger in browser)
open https://jaeger.k8s.orb.local

# Stream all agent logs
stern -n edgecore-dev ".*" --container agent

# View agent-specific traces from CLI
edgecore dev logs --agent my-research-agent --traces

# View Prometheus metrics
open https://prometheus.k8s.orb.local

# Grafana dev dashboards
open https://grafana.k8s.orb.local
# Default credentials: admin / edgecore-dev

# Filter traces by user
curl "https://jaeger.k8s.orb.local/api/traces?service=my-research-agent&tag=user.id:dev-alice" | jq .
```

### 12.2 OTel Configuration in Dev

The OTel Collector in dev mode exports to Jaeger (instead of Tempo) and Prometheus (instead of Mimir):

```yaml
# otel-collector-dev.yaml
receivers:
  otlp:
    protocols:
      grpc:
        endpoint: 0.0.0.0:4317
      http:
        endpoint: 0.0.0.0:4318

processors:
  batch:
    timeout: 1s     # Flush immediately in dev (no 10s batching)
  resource:
    attributes:
      - action: insert
        key: deployment.environment
        value: dev

exporters:
  jaeger:
    endpoint: jaeger.edgecore-dev.svc.cluster.local:14250
    tls:
      insecure: true
  prometheus:
    endpoint: 0.0.0.0:8889

service:
  pipelines:
    traces:
      receivers: [otlp]
      processors: [batch, resource]
      exporters: [jaeger]
    metrics:
      receivers: [otlp]
      processors: [batch]
      exporters: [prometheus]
```

---

## 13. Writing and Testing Agents Locally

### 13.1 The Minimal Agent Contract

An EdgeCore-compatible agent needs only two things to run locally (and in production):

```python
# agents/my-agent/src/main.py
from fastapi import FastAPI
from opentelemetry import trace
from opentelemetry.sdk.trace import TracerProvider
from opentelemetry.exporter.otlp.proto.http.trace_exporter import OTLPSpanExporter

app = FastAPI()
tracer = trace.get_tracer("my-agent")

@app.get("/health")
def health():
    """Required: EdgeCore operator polls this every 30s."""
    return {"status": "healthy", "version": "1.0.0"}

@app.post("/v1/chat/completions")
async def chat(request: dict):
    """Standard OpenAI-compatible endpoint."""
    with tracer.start_as_current_span("agent_invocation") as span:
        user_id = request.get("user_id", "unknown")
        span.set_attribute("user.id", user_id)
        # Agent logic here
        return {"choices": [{"message": {"content": "Hello!"}}]}
```

The agent does not need to know about:
- Whether it is running in a MicroVM or a container
- Whether Istio is present
- Whether Keycloak or Dex issued the JWT it received
- The specific TTS implementation behind delegated tokens

This is the **framework-agnostic contract**: your agent code is identical in Tier 1, Tier 2, and production.

### 13.2 `AgentDeployment` for Dev

```yaml
# agents/my-research-agent/k8s/agent-deployment-dev.yaml
apiVersion: edgecore.io/v1alpha1
kind: AgentDeployment
metadata:
  name: my-research-agent
  namespace: edgecore-dev
spec:
  image: ghcr.io/my-org/my-research-agent:dev
  imagePullPolicy: IfNotPresent    # Use local image (OrbStack)
  framework: custom
  healthEndpoint: /health
  port: 8080

  # Dev runtime overrides (ignored in production profile)
  dev:
    hotReload: true
    syncPath: ./src:/app/src

  # Tool access (same in dev and production)
  tools:
    - name: web-search
      ref: tools/web-search
      delegationRequired: true

  # Resources (relaxed for dev)
  resources:
    requests:
      cpu: "100m"
      memory: "256Mi"
    limits:
      cpu: "1"
      memory: "1Gi"
```

### 13.3 Running Integration Tests Locally

```bash
# Run agent tests against the local stack
edgecore dev test --agent my-research-agent

# The test runner:
# 1. Issues a dev token for dev-alice
# 2. Sends requests to the local agent endpoint
# 3. Verifies OTel traces are emitted
# 4. Verifies tool calls go through the gateway
# 5. Reports pass/fail with trace IDs for debugging

# Run a specific test
edgecore dev test --agent my-research-agent \
  --test tests/test_web_search_flow.py

# Use pytest directly with dev token injection
TOKEN=$(edgecore dev token --user dev-alice)
pytest tests/ -v \
  --edgecore-token="$TOKEN" \
  --edgecore-url="https://gateway.k8s.orb.local"
```

---

## 14. CI Integration

The same `edgecore dev` stack can run in CI (GitHub Actions, GitLab CI) using the `--no-tilt` flag and a K3S or K3D cluster.

```yaml
# .github/workflows/integration-test.yaml
name: EdgeCore Integration Tests

on: [push, pull_request]

jobs:
  integration:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4

      - name: Install K3D
        run: |
          curl -s https://raw.githubusercontent.com/k3d-io/k3d/main/install.sh | bash
          k3d cluster create edgecore-ci \
            --servers 1 \
            --port "80:80@loadbalancer" \
            --k3s-arg "--disable=traefik@server:0"

      - name: Install edgecore CLI
        run: curl -fsSL https://releases.edgecore.io/install.sh | bash

      - name: Start EdgeCore dev stack
        run: |
          edgecore dev up \
            --tier 2 \
            --no-tilt \
            --profile dev \
            --namespace edgecore-ci
          edgecore dev status --wait-ready --timeout 120s

      - name: Build agent image
        run: |
          docker build -t ghcr.io/my-org/my-agent:ci \
            -f Dockerfile.dev .
          k3d image import ghcr.io/my-org/my-agent:ci \
            -c edgecore-ci

      - name: Deploy agent
        run: |
          edgecore dev up --agents my-agent \
            --namespace edgecore-ci

      - name: Run tests
        run: |
          TOKEN=$(edgecore dev token --user ci-user \
            --namespace edgecore-ci)
          pytest tests/integration/ -v \
            --edgecore-token="$TOKEN" \
            --edgecore-url="http://$(kubectl get svc gateway \
              -n edgecore-ci \
              -o jsonpath='{.spec.clusterIP}'):8081"

      - name: Collect traces on failure
        if: failure()
        run: |
          edgecore dev logs --namespace edgecore-ci \
            --since 10m > ci-logs.txt
          kubectl get events -n edgecore-ci >> ci-logs.txt

      - uses: actions/upload-artifact@v4
        if: failure()
        with:
          name: ci-debug-logs
          path: ci-logs.txt

      - name: Teardown
        if: always()
        run: k3d cluster delete edgecore-ci
```

---

## 15. Troubleshooting

### 15.1 OrbStack Kubernetes Not Starting

```bash
# Reset OrbStack Kubernetes
orb stop k8s
orb delete k8s
orb start k8s

# Or full OrbStack reset
orbctl restart
```

### 15.2 Image Pull Errors (ErrImagePull)

```bash
# Check imagePullPolicy
kubectl get pod <pod> -n edgecore-dev \
  -o jsonpath='{.spec.containers[0].imagePullPolicy}'
# Should be: IfNotPresent

# For :latest tag, explicitly set IfNotPresent
kubectl patch deployment my-agent \
  -n edgecore-dev \
  -p '{"spec":{"template":{"spec":{"containers":[{"name":"agent","imagePullPolicy":"IfNotPresent"}]}}}}'
```

### 15.3 Tilt Hot Reload Not Syncing

```bash
# Check Tilt is running
tilt get session

# View Tilt logs
tilt logs -f

# Force sync
tilt trigger my-research-agent

# Reset Tilt state
tilt down && tilt up
```

### 15.4 OPA Denying Requests in Dev Mode

In dev mode, OPA runs with a permissive policy by default. If it is blocking requests unexpectedly:

```bash
# View OPA decision log
kubectl logs -n edgecore-dev deployment/opa-agent \
  | jq 'select(.decision_id != null)' | tail -20

# Force dev permissive mode
kubectl set env deployment/opa-agent \
  -n edgecore-dev \
  OPA_DEV_PERMISSIVE=true
```

### 15.5 Memory Pressure on Small Machines

```bash
# Switch to minimal profile (drops observability, reduces Dapr)
edgecore dev up --profile dev-minimal

# Or disable specific components
helm upgrade edgecore-platform edgecore/platform \
  -n edgecore-dev \
  --set observability.jaeger.enabled=false \
  --set observability.prometheus.enabled=false \
  --set observability.grafana.enabled=false

# Check resource usage
kubectl top pods -n edgecore-dev --sort-by memory
```

### 15.6 Kata Containers Not Available (Tier 3 on Mac)

```
Error: RuntimeClass "kata-fc" not found

OrbStack's embedded Kubernetes uses a VM that does not expose /dev/kvm
for nested virtualization. Kata Containers (Tier 3) requires direct KVM access,
which is currently only available on:
  - Linux machines with /dev/kvm
  - Linux VMs with nested virtualization enabled

On macOS with OrbStack, use Tier 2 (runc containers). The agent code is
identical — only the isolation boundary differs.

Workaround:
  edgecore dev up --tier 2    # Uses runc instead of Kata
```

---

## 16. Component Reference: Dev vs Production

```
Component           Dev URL                        Production URL
──────────────────────────────────────────────────────────────────────
EdgeCore API        https://api.k8s.orb.local      https://api.edgecore.io
Kagent Gateway      https://gateway.k8s.orb.local  https://gateway.edgecore.io
OpenWebUI           https://ui.k8s.orb.local       https://app.edgecore.io
Identity (Dex)      https://identity.k8s.orb.local https://id.edgecore.io
Jaeger              https://jaeger.k8s.orb.local   N/A (Grafana Tempo)
Prometheus          https://prometheus.k8s.orb.l   https://metrics.edgecore.io
Grafana             https://grafana.k8s.orb.local  https://grafana.edgecore.io
MinIO               https://minio.k8s.orb.local    https://s3.edgecore.io
TTS (mock)          https://tts.k8s.orb.local      (Keycloak extension, no URL)

Linux (K3S) URLs:   Replace k8s.orb.local with k8s.local
```

---

## 17. The Developer Workflow

```
Day-to-Day Developer Inner Loop

  09:00  Open laptop, OrbStack auto-started
         ──────────────────────────────────
         $ edgecore dev status
         ✓ All components running
         ✓ my-research-agent: ready
         ✓ Tilt: watching ./src/

  09:05  Edit agents/my-research-agent/src/tools.py
         ──────────────────────────────────────────
         Tilt detects change (< 200ms)
         Syncs file to pod (< 2s)
         watchdog restarts agent process (< 3s)
         Total: < 5s to running code

  09:10  Test the change
         ─────────────────
         TOKEN=$(edgecore dev token --user dev-alice)
         curl -H "Authorization: Bearer $TOKEN" \
              -d '{"query": "test"}' \
              https://gateway.k8s.orb.local/v1/tools/web-search/search
         # Immediate response + trace ID

  09:15  View trace in Jaeger
         ──────────────────────
         open https://jaeger.k8s.orb.local
         # Filter: service=my-research-agent, user.id=dev-alice
         # See: full span tree for the tool call

  09:20  Run test suite
         ──────────────────
         edgecore dev test --agent my-research-agent
         # ✓ 12 tests passed (8.3s)

  17:30  Done for the day
         ──────────────────
         edgecore dev down   # Stops cluster, preserves volumes
         # or: OrbStack auto-stops when Mac sleeps
```

---

**Cross-references:**
- MicroVM runtime and why Kata is used in production: [Compute Plane](../05-compute-plane/01-compute-plane.md)
- Security components and what is simplified in dev mode: [Security & Identity](../08-security-and-identity/01-security-and-identity.md)
- Delegated auth TTS mock vs production TTS: [Delegated Authentication](../14-delegated-auth/01-delegated-auth.md)
- Local dev in the roadmap (Phase 1 deliverable): [Roadmap](../10-roadmap/01-roadmap.md)
- Full system architecture the local stack approximates: [Architecture Overview](../03-architecture/01-architecture-overview.md)
- CLI tool development and sandboxing in dev mode: [CLI Tools](../11-cli-tools/01-cli-tools.md)
- Agent exposition (local OpenWebUI surface): [Agent Exposition](../12-agent-exposition/01-agent-exposition.md)
- LGTM stack in production vs Jaeger+Prometheus in dev: [Observability](../09-observability/01-observability.md)
- Community: [Manifesto](../../MANIFESTO.md)

---

## 18. Roadblocks & Mitigations

| Roadblock | Root Cause | Mitigation |
|-----------|-----------|------------|
| **Kata+Firecracker not available on macOS** | Firecracker requires x86/ARM Linux KVM | Dev Tier 1 uses `runc` containers (full feature parity except MicroVM isolation). Tier 3 (Lima + KVM) provides MicroVM testing on macOS Intel/ARM with acceptable performance. |
| **K3s resource requirement on low-RAM laptops** | K3s + all EdgeCore components needs ~4GB RAM | Dev profile with Helm value `--set profile=minimal` disables non-essential components (Tempo, Mimir, OpenWebUI). 4GB is the realistic minimum; 8GB recommended. |
| **OrbStack vs Docker Desktop incompatibility** | Docker Desktop uses a different Linux VM than OrbStack | EdgeCore dev setup is validated on OrbStack. Docker Desktop works but K3s integration is less smooth. Windows devs use Rancher Desktop + WSL2. |
| **Port conflicts on macOS** | macOS AirTunes occupies port 5000 | EdgeCore dev stack uses ports 8080 (gateway), 8443 (OIDC), 9090 (Prometheus), 3000 (Grafana), 8001 (OpenWebUI). Port 5000 is never used. |
| **`edgecore-tts-mock` not started** | Developer forgets to start the TTS mock; delegated auth fails | `edgecore dev up` starts all required components including `edgecore-tts-mock`. Health check fails loudly if TTS mock is not responding. |
| **Hot reload conflicts with Dapr state** | Agent code reload invalidates in-memory state but not Dapr-persisted state | Dev mode includes a `--clear-state` flag on `edgecore dev reload`. Dapr state TTL is 1 hour in dev (not persistent). |

---

## 19. Frequently Asked Questions

**Q: Does EdgeCore work on Apple Silicon (M3/M4)?**
> Yes, for Tier 1 and Tier 2 development. `runc` containers run natively on ARM64. K3s runs natively on Apple Silicon. Kata+Firecracker (Tier 2) requires the Lima VM with KVM emulation — this works on Apple Silicon but at reduced performance vs native. For full MicroVM testing, use a Linux ARM64 CI runner (AWS Graviton bare metal).

**Q: What is the minimum RAM for local development?**
> 4GB RAM minimum (with `--set profile=minimal`). 8GB recommended for the full stack (including OpenWebUI, Grafana, Loki, Prometheus, Jaeger). 16GB for development with multiple concurrent agent instances.

**Q: Can I develop on Windows?**
> Yes. Use WSL2 with Ubuntu 22.04 + K3s + Rancher Desktop. The `edgecore dev up` script is POSIX-compatible. PowerShell wrapper is planned for Phase 3. Windows Tier 1 (runc) is fully supported; Kata Tier 2 is not supported on Windows.

**Q: How do I test multi-agent workflows locally?**
> Deploy multiple `AgentDeployment` manifests in the same local K3s cluster. Agents discover each other via Kagent's local MCP registry. A2A communication works over in-cluster DNS. No additional configuration required vs. production multi-agent setup.

**Q: What is the `edgecore-tts-mock` and when is it needed?**
> The Transaction Token Service mock replaces the production TTS for local development. It accepts any valid request and issues a signed TxnToken using a dev-only key. Required for testing any agent that uses Pattern C delegation (multi-hop identity). Start with `edgecore dev up` or `helm install edgecore-dev edgecore/edgecore-dev`.

**Q: How do I add a new MCP tool to my local dev environment?**
> Write a FastMCP server in Python (~20 lines), run it locally (or as a container), and register it in the local Kagent tool registry: `kubectl apply -f my-tool-mcpserver.yaml`. The agent immediately sees the tool after the Kagent watch cycle (~2s). No cluster restart required.

---

---

## 21. BYOA Local Development: Coding Agents Against Your Local EdgeCore

Developers often want to run Claude Code, Codex CLI, or Pi against their local EdgeCore cluster to test integrations before deploying them to staging. The `edgecore dev` CLI supports this via the `byoa` sub-command.

```
BYOA Local Dev Setup

  Developer machine (macOS / Linux)
  +============================================================+
  |  Terminal 1: EdgeCore local cluster (OrbStack + K3S)       |
  |  $ edgecore dev start                                      |
  |  EdgeCore running at: https://localhost:8080               |
  +============================================================+

  +============================================================+
  |  Terminal 2: Register a BYOA coding agent                  |
  |  $ edgecore dev byoa register \                            |
  |      --type claude-code \                                  |
  |      --workspace ./my-project \                            |
  |      --api-key $ANTHROPIC_API_KEY                          |
  |                                                            |
  |  Outputs: "claude-code-dev registered.                     |
  |            Endpoint: localhost:8080/agents/claude-code-dev"|
  +============================================================+

  +============================================================+
  |  Terminal 3: Submit a task to Claude Code via EdgeCore     |
  |  $ curl -X POST localhost:8080/v1/chat/completions \       |
  |    -H "Authorization: Bearer $(edgecore dev token)" \      |
  |    -d '{"model": "claude-code-dev",                        |
  |          "messages": [{"role": "user",                     |
  |          "content": "Add a health endpoint to main.py"}]}' |
  +============================================================+
```

**Local `edgecore dev byoa` commands:**

```bash
# Register a CLI coding agent against local EdgeCore
edgecore dev byoa register \
  --type claude-code \
  --workspace /path/to/project \
  --api-key $ANTHROPIC_API_KEY \
  --allow-all                      # dev mode: no shell restrictions

# Register Pi with a custom provider (local Ollama)
edgecore dev byoa register \
  --type pi \
  --workspace /path/to/project \
  --env ANTHROPIC_API_KEY=$ANTHROPIC_API_KEY

# Register Nous Hermes via local vLLM
edgecore dev byoa register-llm \
  --name hermes-3-8b \
  --base-url http://localhost:8000 \
  --model-id NousResearch/Hermes-3-Llama-3.1-8B \
  --api-key $VLLM_API_KEY

# List registered BYOA agents
edgecore dev byoa list

# Remove a BYOA registration
edgecore dev byoa remove claude-code-dev
```

**DevContainer integration** — `.devcontainer/devcontainer.json` for teams using VS Code + Claude Code:

```json
{
  "name": "EdgeCore Dev + Claude Code",
  "image": "mcr.microsoft.com/devcontainers/base:debian-12",
  "features": {
    "ghcr.io/devcontainers/features/node:1": {"version": "22"},
    "ghcr.io/devcontainers/features/docker-in-docker:2": {},
    "ghcr.io/edgecore-io/devcontainer-features/edgecore-dev:1": {}
  },
  "postCreateCommand": [
    "curl -fsSL https://claude.ai/install.sh | bash",
    "npm install -g @mariozechner/pi-coding-agent",
    "edgecore dev start --profile byoa"
  ],
  "forwardPorts": [8080, 3000, 16686],
  "remoteEnv": {
    "ANTHROPIC_API_KEY": "${localEnv:ANTHROPIC_API_KEY}",
    "OPENAI_API_KEY": "${localEnv:OPENAI_API_KEY}",
    "GH_TOKEN": "${localEnv:GH_TOKEN}"
  }
}
```

For the full BYOA architecture and production deployment patterns, see [BYOA Guide](../18-byoa/01-byoa.md).

---

## 20. Official Resources

> All local development tools are open source. Links verified May 2026.

### macOS Dev Environment

| Component | Official Link | Role |
|-----------|--------------|------|
| OrbStack | [orbstack.dev](https://orbstack.dev/) | macOS Docker + K8s runtime (recommended) |
| K3s | [k3s.io](https://k3s.io/) | Lightweight Kubernetes; embedded in OrbStack |
| Lima | [lima-vm.io](https://lima-vm.io/) | Linux VM for macOS; KVM support (Tier 3) |
| Colima | [github.com/abiosoft/colima](https://github.com/abiosoft/colima) | Alternative macOS Docker runtime |

### Windows / Cross-platform

| Component | Official Link | Role |
|-----------|--------------|------|
| Rancher Desktop | [rancherdesktop.io](https://rancherdesktop.io/) | Windows/macOS K8s alternative |
| WSL2 | [learn.microsoft.com/windows/wsl](https://learn.microsoft.com/windows/wsl/) | Windows Linux subsystem for K8s |
| K3d | [k3d.io](https://k3d.io/) | K3s in Docker; CI-friendly |

### Dev Toolchain

| Component | Official Link | Role |
|-----------|--------------|------|
| Tilt | [tilt.dev](https://tilt.dev/) | Hot reload; <5s inner loop; dev orchestration |
| Helm | [helm.sh](https://helm.sh/) | K8s package manager |
| Helmfile | [github.com/helmfile/helmfile](https://github.com/helmfile/helmfile) | Declarative Helm release manager |
| cert-manager | [cert-manager.io](https://cert-manager.io/) | Dev TLS certificate issuance |
| Jaeger | [jaegertracing.io](https://www.jaegertracing.io/) | Local distributed tracing UI |
| FastMCP | [github.com/jlowin/fastmcp](https://github.com/jlowin/fastmcp) | Rapid local MCP server development |
