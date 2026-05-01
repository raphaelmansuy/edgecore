# Tutorial 1 — Get the Platform Running on Your Laptop

> **Cross-refs:** [Tutorial Index](../README.md) | [Local Development](../../docs/15-local-dev/01-local-dev.md) | [Architecture](../../docs/03-architecture/01-architecture-overview.md) | [Why & Vision](../../docs/01-why-and-vision/01-why-and-vision.md)

---

## 1. WHY: What Are We Actually Doing Here?

Imagine you want to run an AI assistant that can search the web, read files, write code, and remember things between conversations — all safely, with a full audit trail, on your own infrastructure.

You could wire this up yourself: a container here, a database there, some auth glue, a way to call tools, some logging. In practice that takes months and still doesn't handle the hard parts (what if the agent crashes mid-task? who controls what tools it can use? how do you know if it's giving bad answers?).

**EdgeCore is that plumbing, pre-built.** It runs on Kubernetes — the same system that powers most of the internet's container workloads — and gives you a complete, governed, observable platform for AI agents.

This first tutorial has one goal: **get the platform running on your laptop** so every tutorial after this has a real system to work with.

```
What "the platform running" means

Your laptop
+----------------------------------------------------------+
|                                                          |
|  EdgeCore Operator (the "brain")                         |
|  Watches for agent definitions you write                 |
|  Automatically creates and manages the running agents    |
|                                                          |
|  Platform services:                                      |
|  +----------------+  +------------------+               |
|  | LLM Gateway    |  | Token Exchange   |               |
|  | (routes AI     |  | Service          |               |
|  |  model calls)  |  | (handles auth)   |               |
|  +----------------+  +------------------+               |
|  +----------------+  +------------------+               |
|  | Context        |  | Human-in-the-    |               |
|  | Compressor     |  | Loop service     |               |
|  | (manages       |  | (approval gates) |               |
|  |  memory)       |  |                  |               |
|  +----------------+  +------------------+               |
|                                                          |
+----------------------------------------------------------+
```

---

## 2. Key Concepts (Plain English)

Before touching a command, here are the four ideas you need. Skip ahead if you already know Kubernetes.

### Kubernetes — the container manager

Kubernetes (often called "K8s") is software that manages containers across one or more machines. You tell it **what you want** (via YAML files), and it figures out **how to make it happen** — starting containers, restarting them when they crash, routing network traffic, etc.

Think of it as an operating system for a cluster of machines.

### Custom Resource Definitions (CRDs) — teaching Kubernetes new words

Out of the box, Kubernetes knows about `Deployment` (run these containers), `Service` (route traffic here), and `ConfigMap` (store these settings). It does not know about `AgentDeployment` or `AgentCatalogEntry`.

A **CRD** teaches Kubernetes a new kind of object. Once we install EdgeCore's CRDs, you can write:

```yaml
kind: AgentDeployment
metadata:
  name: my-research-agent
```

...and Kubernetes will understand it, validate it, and store it.

### The Operator — the brain that watches and acts

Knowing about `AgentDeployment` is not the same as doing anything with it. The **EdgeCore Operator** is a program that watches for `AgentDeployment` objects and turns them into real running containers (pods), network endpoints (services), and workspace storage.

When you change an `AgentDeployment`, the operator notices within seconds and makes the cluster match your intent. This loop — watch, compare, act — is called **reconciliation**.

```
How the Operator Works

You write:                  Operator sees it:         Operator creates:
+-----------------+         +-----------------+        +-----------------+
| AgentDeployment |  ---->  | "hello-agent    |  -->   | Pod (container) |
| name: hello     |         |  should exist   |        | Service (URL)   |
| image: hello:dev|         |  but doesn't"   |        | Catalog entry   |
+-----------------+         +-----------------+        +-----------------+
```

### Namespaces — folder-like isolation

A **namespace** is a way to group Kubernetes objects. Think of it like a folder. `edgecore-system` holds the platform services. `dev` holds your agents during development. Objects in one namespace cannot accidentally interfere with another.

---

## 3. What You Will Have at the End

After this tutorial:
- Container images for EdgeCore's platform services are built locally
- EdgeCore's custom object types (CRDs) are installed in your local cluster
- Platform services are running: LLM gateway, token exchange, HITL approval, context compression
- The operator is running and will reconcile any agent you define
- The `dev` namespace is ready for the next tutorial

**Time needed:** 10–15 minutes on a fast laptop. The first `docker build` takes the longest.

---

## 4. Prerequisites

You need three tools installed. If you are on macOS with OrbStack, you already have the first two.

| Tool | What it does | How to check |
|------|-------------|--------------|
| Docker | Builds and runs containers | `docker version` |
| kubectl | Talks to Kubernetes | `kubectl version --client` |
| Go 1.22+ | Compiles and runs the operator | `go version` |

If `docker version` shows an error, install [Docker Desktop](https://docs.docker.com/desktop/) or [OrbStack](https://orbstack.dev) (macOS, recommended — lighter than Docker Desktop).

If `kubectl` is missing, install it via `brew install kubectl` (macOS) or follow the [official guide](https://kubernetes.io/docs/tasks/tools/).

### Check that a local cluster is running

```bash
kubectl config current-context
kubectl get nodes
```

You should see one node listed. On OrbStack it will be named `orbstack`. On Docker Desktop it will be `docker-desktop`.

If you see `connection refused`, your cluster is not running. Start OrbStack or Docker Desktop and enable Kubernetes in its settings.

> **Why does the cluster name matter?**  
> The operator will write real data to whatever cluster `kubectl` is pointing at. If it is pointing at a production cluster by mistake, you would be installing EdgeCore there. Always verify this is a local dev cluster.

---

## 5. Step 1 — Build the Platform Service Images

EdgeCore's platform services are regular containers. Before Kubernetes can run them, you need to build the Docker images and make them available to your local cluster.

```bash
# Make sure you are in the repo root
cd /path/to/edgecore

docker build -t edgecore/context-compressor:dev \
  -f operator/cmd/context-compressor/Dockerfile operator

docker build -t edgecore/litellm-proxy:dev \
  -f operator/cmd/litellm-proxy/Dockerfile operator

docker build -t edgecore/hitl:dev \
  -f operator/cmd/hitl/Dockerfile operator

docker build -t edgecore/token-exchange-service:dev \
  -f operator/cmd/token-exchange-service/Dockerfile operator

docker build -t edgecore/hello-agent:dev \
  -f examples/hello-agent/Dockerfile examples/hello-agent
```

**What each image does:**

| Image | Purpose |
|-------|---------|
| `context-compressor` | Shrinks long conversation histories when they approach the LLM token limit |
| `litellm-proxy` | Routes LLM calls to OpenAI, Anthropic, local models, etc. through one endpoint |
| `hitl` | Human-in-the-loop: holds agent actions until a human approves them |
| `token-exchange-service` | Issues short-lived, scoped credentials when agents delegate work to each other |
| `hello-agent` | A tiny sample agent used in Tutorial 2 |

Confirm the images were built:

```bash
docker images | grep edgecore
```

You should see all five images listed.

---

## 6. Step 2 — Teach Kubernetes About EdgeCore's Object Types

Kubernetes does not know what an `AgentDeployment` or `AgentCatalogEntry` is yet. We need to install the CRDs (the "vocabulary") before we can use these object types.

We also need to create the namespaces (the "folders") and give the operator permission to manage objects (the "RBAC" — role-based access control).

Run these in order:

```bash
# Create the namespaces (folders): edgecore-system and dev
kubectl apply -f operator/config/namespaces/namespaces.yaml

# Install EdgeCore's custom object types (CRDs)
kubectl apply -f operator/config/crd/bases

# Tell Kubernetes what container runtime options exist
kubectl apply -f operator/config/runtimeclass/runtimeclasses.yaml

# Block agent containers from talking to each other unless explicitly allowed
kubectl apply -f operator/config/networkpolicy/default-deny-agents.yaml

# Give the operator permission to read/write cluster objects
kubectl apply -f operator/config/rbac/rbac.yaml
```

**Why this order?** Namespaces must exist before anything can be placed inside them. CRDs must exist before custom objects that use them. RBAC must be granted before the operator starts trying to use it.

Verify the CRDs were installed:

```bash
kubectl get crd | grep edgecore.io
```

You should see a list including `agentdeployments.edgecore.io`, `agentcatalogentries.edgecore.io`, etc.

---

## 7. Step 3 — Start the Platform Services

Now start the actual platform services inside the cluster. These are normal containers that will run in the `edgecore-system` namespace.

```bash
# Session state store (agents save conversation history here)
kubectl apply -f operator/config/dapr/agent-sessions-inmemory.yaml

# LLM gateway (all AI model calls route through this)
kubectl apply -f operator/config/gateway/litellm-proxy.yaml

# Context compression (keeps conversation history from growing forever)
kubectl apply -f operator/config/gateway/context-compressor.yaml

# Human approval service (for agents that need human sign-off)
kubectl apply -f operator/config/hitl/hitl.yaml

# Token exchange service (for multi-agent delegation)
kubectl apply -f operator/config/tes/token-exchange-service.yaml
```

Check that the services started:

```bash
kubectl get pods -n edgecore-system
```

Wait until all pods show `Running` under the STATUS column. This may take 30–60 seconds the first time as images load.

```
Expected output (all pods Running):

NAME                                  READY   STATUS    RESTARTS   AGE
context-compressor-7d9f4b6c5-xk2pq   1/1     Running   0          45s
hitl-58b9c7f4d-r9qpl                  1/1     Running   0          43s
litellm-proxy-6c8b4f7d9-2vwmn         1/1     Running   0          44s
token-exchange-service-5d7f8b6-k3nrp  1/1     Running   0          41s
```

If a pod shows `Pending` or `Error`, see the Troubleshooting section below.

---

## 8. Step 4 — Start the Operator

The operator is the brain. It watches for `AgentDeployment` objects and makes things happen. We run it directly from source code on your laptop (not inside the cluster) during development — this gives you instant feedback when you change things.

Open a **new terminal window** and leave it open:

```bash
cd operator
go run ./cmd --metrics-bind-address=:18080 --health-probe-bind-address=:18081
```

You will see log lines appear as the operator starts. It should print something like:

```
INFO    Starting manager
INFO    Starting Controller    {"controller": "agentdeployment"}
INFO    Starting Controller    {"controller": "agentcatalogentry"}
INFO    Starting Controller    {"controller": "agentworkspace"}
...
INFO    Starting workers       {"controller": "agentdeployment", "worker count": 1}
```

> **Why run it outside the cluster?**  
> When you are developing, you want to see error messages immediately in your terminal and restart quickly when you change code. Running it as a cluster pod would require rebuilding a Docker image on every change — much slower.

**Keep this terminal open.** If you close it, the operator stops and agents will stop being reconciled.

---

## 9. Step 5 — Verify Everything Is Ready

In your **original terminal**, run the verification checklist:

```bash
# Platform services are up
kubectl get pods -n edgecore-system

# EdgeCore CRDs are installed
kubectl get crd | grep edgecore.io

# Operator health endpoint responds
curl -sf http://127.0.0.1:18081/readyz && echo "Operator is healthy"
```

Optionally run the repo test suite to catch any broken configuration:

```bash
make test
```

**What good looks like:**

```
+------------------------+     +------------------------------+
| EdgeCore Operator      |     | edgecore-system namespace    |
| running at :18080      | --> | litellm-proxy    Running     |
| health: /readyz 200    |     | context-compressor Running   |
+------------------------+     | hitl             Running     |
                               | token-exchange   Running     |
                               +------------------------------+

The operator is watching for AgentDeployment objects.
When you create one (Tutorial 2), it will act within seconds.
```

---

## 10. Troubleshooting

### A pod shows `Pending` instead of `Running`

This usually means Kubernetes cannot schedule the pod. Check why:

```bash
kubectl describe pod -n edgecore-system <pod-name>
```

Look at the `Events` section at the bottom. Common reasons:
- **`ImagePullBackOff`**: the image name in the manifest doesn't match what you built. Check `docker images | grep edgecore` and verify the exact tag.
- **`Insufficient memory`**: your Docker Desktop / OrbStack is allocated too little RAM. In settings, give it at least 4 GB.

### A pod shows `Error` or `CrashLoopBackOff`

The container started but crashed. Check its logs:

```bash
kubectl logs -n edgecore-system <pod-name>
```

The error message at the bottom tells you what went wrong.

### The operator starts but immediately exits

Make sure you ran `kubectl apply -f operator/config/rbac/rbac.yaml` first. The operator needs RBAC permissions granted before it can watch cluster objects.

### `kubectl get crd | grep edgecore.io` shows nothing

The CRD installation step was either skipped or failed. Re-run:

```bash
kubectl apply -f operator/config/crd/bases
kubectl get crd | grep edgecore.io
```

---

## FAQ

**Q: What is "reconciliation"?**  
It is the loop the operator runs: look at what exists in the cluster, compare it to what should exist (based on your YAML), and fix any differences. If you delete a pod manually, the operator creates a new one. If you change the agent's image, the operator updates the deployment.

**Q: Why Kubernetes and not just Docker Compose?**  
Docker Compose is great for simple apps. Agents need features that Compose doesn't provide: automatic restarts, rolling updates, network policies between services, persistent volume claims that survive container restarts, and the custom resource system that lets you describe agents declaratively. Kubernetes provides all of this.

**Q: Do I need to understand all of Kubernetes to use EdgeCore?**  
No. These tutorials cover everything you need. The key commands are `kubectl apply` (create/update something), `kubectl get` (list things), `kubectl describe` (explain a thing), and `kubectl logs` (see what a container printed).

**Q: Can I apply everything with one command?**  
Not safely. The YAML files in `operator/config` have ordering dependencies. The explicit sequence above is the safe path and makes failures easier to diagnose.

**Q: What should I do next?**  
Continue with [Tutorial 2 — Deploy Your First Agent](../02-first-agent/01-deploy-your-first-agent.md).
