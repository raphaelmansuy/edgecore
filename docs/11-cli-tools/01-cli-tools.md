# CLI Tools as First-Class Citizens

> **Cross-refs:** [Manifesto](../../MANIFESTO.md) | [SOTA Assessment](../00-sota-assessment/01-sota-assessment.md) | [Architecture](../03-architecture/01-architecture-overview.md) | [Agent Frameworks](../04-agent-frameworks/01-agent-frameworks.md) | [Gateway & Protocols](../06-gateway-and-protocols/01-gateway-and-protocols.md) | [Security & Identity](../08-security-and-identity/01-security-and-identity.md) | [Memory & State](../07-memory-and-state/01-memory-and-state.md) | [Delegated Auth](../14-delegated-auth/01-delegated-auth.md) | [Agent Catalog](../13-agent-catalog/01-agent-catalog.md) | [Local Development](../15-local-dev/01-local-dev.md) | [Roadmap](../10-roadmap/01-roadmap.md) | [**BYOA Guide**](../18-byoa/01-byoa.md)

---

## 0. First Principles

| # | Principle | Root Constraint | Concrete Decision |
|---|-----------|----------------|-------------------|
| P1 | **Pipes compose; RPC does not** | MCP tools are request-response; complex data flows require multi-step orchestration in the agent | CLI pipelines (`cmd1 | cmd2 | cmd3`) execute in a single tool call; agent gets a composed result |
| P2 | **Every CLI tool runs in a sandbox** | Shell injection via LLM-generated args is a critical attack vector (OWASP A03) | Every CLI execution runs in a gVisor or bwrap sandbox with seccomp filter; no direct host syscalls |
| P3 | **Credentials are injected, never embedded** | Credentials in CLI tool images appear in registry scans; rotation requires rebuild | ESO injects credentials as tmpfs env vars at pod start; CLI tools receive env vars only |
| P4 | **CLI tools are stateless** | Stateful CLI tools make pipeline debugging impossible | All state flows through stdin/stdout/pipes; no CLI tool writes to disk outside its tmpfs |
| P5 | **The tool catalog is the trust boundary** | Unregistered CLI tools cannot be authorized or audited | Only tools in `CLIToolRegistry` CRD can be invoked; registration requires OPA policy bundle |

---

## WHY: CLI Tools Unlock Agent Capabilities No SDK Can Match

Every major Unix command-line tool — `git`, `jq`, `ffmpeg`, `pandoc`, `kubectl`, `aws` — is inaccessible to agents unless the platform provides a secure execution pathway. Wrapping them all as individual SDK functions is unmaintainable. Rewriting them is absurd. The right answer is what Unix solved decades ago: composable pipelines with isolated execution. This document specifies that pathway for EdgeCore. For credential injection details, see [Delegated Auth](../14-delegated-auth/01-delegated-auth.md). For the MCP gateway that exposes CLI tools to agents, see [Gateway & Protocols](../06-gateway-and-protocols/01-gateway-and-protocols.md).

---

## 1. The Core Argument: CLI Composability Is Irreplaceable

MCP tools are RPC calls. One tool, one request, one response. The agent is the orchestrator — it calls tool A, waits, then calls tool B with A's result. This is useful but it is not composition.

**CLI tools are composable. MCP tools are not.**

```
MCP execution model (agent-mediated, sequential):

Agent
  |---> MCP call: search("quantum 2026")
  |<--- {results: [...]}
  |
  |---> MCP call: write_report({content: results})
  |<--- {path: "report.pdf"}
  |
  |---> MCP call: convert({path: "report.pdf", to: "slides"})
  |<--- {path: "slides.pptx"}

Agent holds ALL intermediate state. Every step is a round-trip.
Latency: 3 × (network + LLM decision + API call)


CLI pipeline model (kernel-mediated, concurrent):

Agent constructs pipeline and submits it once:

  cli-exa search "quantum 2026" --json |
  cli-libreoffice write --template report --stdin |
  cli-soffice convert --to pptx --stdin > slides.pptx

Kernel executes all three concurrently. First tool's stdout feeds
second tool's stdin in real-time. No agent round-trips between steps.
Latency: max(step1, step2, step3) — not sum.
```

The Unix shell invented this fifty years ago. CLI-Anything (HKUDS, 33k+ stars, May 2026) proves the pattern still works for AI agents: every CLI tool outputs structured JSON, every CLI tool reads structured JSON from stdin. The pipe becomes a typed data bus.

### 1.1 What Composability Enables

```
Single-tool call (MCP model):
  "Search for recent papers on quantum error correction"
  → one result, agent decides what to do next

Multi-tool pipeline (CLI model):
  "Research quantum error correction, write a technical briefing,
   render it as slides, and email it to the team"

  cli-exa search "quantum error correction 2026" |
  cli-arxiv fetch-abstracts --stdin |
  cli-libreoffice write --template technical-brief --stdin |
  cli-soffice convert --to pptx --stdin |
  cli-zoom email --to team@company.com --attach stdin

  Agent expressed INTENT. The pipeline is the plan.
  The platform executes it — governed, observed, with injected credentials.
```

The agent's job is to construct the pipeline. The platform's job is to execute it safely, with the right credentials at each stage, with full observability, without the agent needing to understand filesystems, token refresh, or subprocess management.

### 1.2 Why MCP Cannot Replicate This

| Dimension | CLI Pipeline | MCP Calls |
|-----------|-------------|-----------|
| Composition mechanism | Unix pipe (kernel) | Agent code (LLM) |
| Intermediate state | Kernel buffers / tmpfs | Agent memory / context window |
| Concurrency | Native (pipe stages run concurrently) | Manual (agent must use asyncio) |
| Expressiveness | Any Unix pipeline — unbounded combinations | Predefined tool schemas only |
| Discoverability | SKILL.md files, `--help` flags | MCP tool list (static schema) |
| Tool evolution | Upgrade without platform schema changes | Schema versioning required |
| Debugging | Step-by-step replay from saved argv lists | Re-run entire agent turn |
| State between calls | In-process (REPL mode) | Agent must re-pass all context |

---

## 2. The CLI Pipeline Execution Model

EdgeCore introduces a first-class **CLI Pipeline Executor** — a secure, observable, governed runner for agent-constructed pipelines that runs inside the agent's Kata MicroVM.

```
Full Pipeline Execution Flow

Agent constructs CLIPipelineRequest:
+-------------------------------------------+
| {                                          |
|   "steps": [                              |
|     {"tool": "cli-anything-exa",          |
|      "cmd": "search",                     |
|      "args": {"query": "...", "n": 10}},  |
|     {"tool": "cli-anything-libreoffice",  |
|      "cmd": "write",                      |
|      "args": {"template": "report"},      |
|      "stdin": "previous"},                |
|     {"tool": "cli-anything-soffice",      |
|      "cmd": "convert",                    |
|      "args": {"to": "pptx"},             |
|      "stdin": "previous",                 |
|      "output": "/workdir/deck.pptx"}      |
|   ]                                       |
| }                                         |
+-------------------------------------------+
         |
         v (submitted to CLI Pipeline Gateway endpoint)
+-------------------------------------------+
| CLI Pipeline Executor (inside MicroVM)    |
|                                           |
| 1. Validate: all tools have bindings      |
| 2. OPA: is this pipeline composition OK?  |
| 3. Inject credentials per tool            |
| 4. Build safe argv lists (no shell=True)  |
| 5. Wire stdout -> stdin via pipe() fds    |
| 6. Popen all steps, let kernel schedule   |
| 7. Emit OTel span per step + root span    |
| 8. Collect final output + exit codes      |
+-------------------------------------------+
         |
         v
Agent receives result + full pipeline trace
```

### 2.1 CLIPipelineRequest Schema

```python
@dataclass
class CLIPipelineStep:
    tool: str                    # CLIToolRegistry name
    cmd: str                     # CLI subcommand
    args: dict[str, Any]         # structured arguments — never shell strings
    stdin_source: str | None     # "previous" | "file:/path" | None
    output_file: str | None      # explicit output path (else use stdout)
    timeout_s: int = 60

@dataclass
class CLIPipelineRequest:
    pipeline_id: str             # idempotent key
    agent_session_id: str
    steps: list[CLIPipelineStep]
    overall_timeout_s: int = 300
    working_dir: str = "/workdir"
```

### 2.2 Safe Pipeline Assembly (No Shell Injection)

The executor **never builds a shell string**. It assembles argument vectors and wires pipes at the file-descriptor level:

```python
# edgecore_sdk/cli_pipeline.py
import subprocess

def execute_pipeline(request: CLIPipelineRequest) -> PipelineResult:
    """
    Execute a multi-step CLI pipeline with fd-level piping.
    Never uses shell=True. Never builds shell strings.
    """
    procs: list[subprocess.Popen] = []
    prev_stdout = None

    for i, step in enumerate(request.steps):
        binary = resolve_tool_binary(step.tool)
        argv   = build_argv(binary, step.cmd, step.args)  # safe list, not string

        stdin_fd  = prev_stdout if step.stdin_source == "previous" else None
        is_last   = (i == len(request.steps) - 1)
        stdout_fd = subprocess.PIPE if not is_last else (
                        open(step.output_file, "wb") if step.output_file
                        else subprocess.PIPE
                    )

        proc = subprocess.Popen(
            argv,               # argv list — NEVER shell=True
            stdin=stdin_fd,
            stdout=stdout_fd,
            stderr=subprocess.PIPE,
            env=build_tool_env(step.tool, request.agent_session_id),
            cwd=request.working_dir,
        )

        if prev_stdout:
            prev_stdout.close()   # parent closes read-end so child gets EOF
        prev_stdout = proc.stdout
        procs.append(proc)

    return collect_results(procs, request.overall_timeout_s)


def build_argv(binary: str, cmd: str, args: dict) -> list[str]:
    """
    Build a safe argv list. Validates each value against CLIToolRegistry
    arg schema. Rejects values containing shell metacharacters.
    """
    FORBIDDEN = {";", "&&", "||", "|", "`", "$(", "${"}
    argv = [binary, "--json", cmd]
    for key, value in args.items():
        str_val = str(value)
        for bad in FORBIDDEN:
            if bad in str_val:
                raise CLIInjectionError(f"Metacharacter in arg {key!r}: {str_val!r}")
        argv.extend([f"--{key.replace('_', '-')}", str_val])
    return argv
```

---

## 3. CLIToolRegistry CRD

Registers a CLI tool as a platform resource. The critical addition over a plain tool registry is the **`compose`** block: the platform knows what each tool accepts on stdin, what it produces on stdout, and what it can be piped to. This forms a typed composition graph.

```
CLI Tool Sandbox Architecture (per tool execution)

+================================================================+
| Kata MicroVM (agent container — Firecracker VM)                |
|                                                                |
|  +----------------------------------------------------------+  |
|  | CLI Pipeline Executor (Python process)                   |  |
|  |                                                          |  |
|  |  argv list (no shell=True)                               |  |
|  |        |          |          |                           |  |
|  |        v          v          v                           |  |
|  |  +----------+ +----------+ +----------+                 |  |
|  |  | Tool 1   | | Tool 2   | | Tool 3   |                 |  |
|  |  | gVisor/  | | gVisor/  | | gVisor/  |                 |  |
|  |  | bwrap    | | bwrap    | | bwrap    |                 |  |
|  |  | sandbox  | | sandbox  | | sandbox  |                 |  |
|  |  +----+-----+ +----^---+-+ +----^---+-+                 |  |
|  |       |stdout       |stdin      |stdin                  |  |
|  |       +------------>+           |                       |  |
|  |                     | stdout    |                       |  |
|  |                     +---------->+                       |  |
|  +----------------------------------------------------------+  |
|                                                                |
|  Credentials: tmpfs envvars (ESO injected, not in image)      |
|  Network egress: allowlist per CLIToolRegistry.sandbox         |
|  Filesystem writes: /workdir and /tmp only                     |
|  Subprocess spawn: per tool policy (deny by default)           |
+================================================================+
```

```yaml
apiVersion: edgecore.io/v1
kind: CLIToolRegistry
metadata:
  name: cli-anything-exa
  namespace: tools
spec:
  description: "AI-native web search via Exa API"

  package:
    type: pip
    name: cli-anything-exa
    version: ">=1.0.0,<2.0.0"
    registry: https://pypi.edgecore.internal
    checksum:
      algorithm: sha256
      value: "abc123..."

  # Composability metadata — typed composition graph
  compose:
    inputFormats: [none]             # source tool, takes no stdin
    outputFormats: [json]
    pipesTo:
      - cli-anything-libreoffice     # search results -> write a document
      - cli-anything-pandoc          # search results -> format conversion
    repl: false

  skill:
    configMapRef: {name: cli-anything-exa-skill, key: SKILL.md}
    capabilities: [web-search, neural-search, document-retrieval]

  credentials:
    - name: exa-api-key
      type: envVar
      envKey: EXA_API_KEY
      required: true
      secretRef: {namespace: tools, name: exa-credentials, key: api-key}

  sandbox:
    network:
      egress:
        - {host: "api.exa.ai", port: 443}
    filesystem:
      writablePaths: []
    subprocessSpawning: deny
    resourceLimits: {cpu: "500m", memory: "256Mi", timeout: 30s}
---
apiVersion: edgecore.io/v1
kind: CLIToolRegistry
metadata:
  name: cli-anything-libreoffice
  namespace: tools
spec:
  description: "Document creation and conversion via LibreOffice"
  package:
    type: pip
    name: cli-anything-libreoffice
    version: ">=1.0.0"
    registry: https://pypi.edgecore.internal

  compose:
    inputFormats: [json, markdown, html]
    outputFormats: [odt, docx, pdf, html]
    pipesTo:
      - cli-anything-soffice   # pass to headless converter
      - cli-anything-pandoc    # further format conversion
    repl: false

  credentials: []
  sandbox:
    network:
      egress: []               # fully offline
    filesystem:
      writablePaths: [/workdir, /tmp]
    subprocessSpawning: allow  # LibreOffice spawns its own subprocesses
    resourceLimits: {cpu: "2000m", memory: "2Gi", timeout: 120s}
---
apiVersion: edgecore.io/v1
kind: CLIToolRegistry
metadata:
  name: cli-anything-zoom
  namespace: tools
spec:
  description: "Zoom meeting management (OAuth2 server-to-server)"
  package:
    type: pip
    name: cli-anything-zoom
    version: ">=0.1.0"
    registry: https://pypi.edgecore.internal

  compose:
    inputFormats: [json, none]
    outputFormats: [json]
    pipesTo: []                # Zoom is a pipeline sink
    repl: false

  credentials:
    - name: zoom-oauth2
      type: oauthBroker
      brokerRef: cli-credential-broker
      oauthConfig:
        tokenEndpoint: "https://zoom.us/oauth/token"
        grantType: server-to-server
        scope: "meeting:write meeting:read"
        clientIdRef:     {name: zoom-oauth2-credentials, key: client-id}
        clientSecretRef: {name: zoom-oauth2-credentials, key: client-secret}
      tokenFilePath: "/run/credentials/zoom-token.json"  # tmpfs, never persisted

  sandbox:
    network:
      egress:
        - {host: "*.zoom.us", port: 443}
    filesystem:
      writablePaths: [/run/credentials]
    subprocessSpawning: deny
    resourceLimits: {cpu: "200m", memory: "128Mi", timeout: 60s}
```

---

## 4. CLIToolBinding CRD

Connects tools to an agent deployment. The key field beyond a simple allowlist is **`allowedPipelines`** — which compositions of tools are permitted. This is the composition authorization graph.

```yaml
apiVersion: edgecore.io/v1
kind: CLIToolBinding
metadata:
  name: research-agent-pipelines
  namespace: agents
spec:
  agent:
    deploymentRef: research-agent

  tools:
    - registryRef: {namespace: tools, name: cli-anything-exa}
      allowedCommands: [search, get-contents]
      rateLimit: {callsPerHour: 100}
    - registryRef: {namespace: tools, name: cli-anything-libreoffice}
      allowedCommands: [write, convert]
      rateLimit: {callsPerHour: 20}
    - registryRef: {namespace: tools, name: cli-anything-pandoc}
      allowedCommands: [convert]
      rateLimit: {callsPerHour: 50}

  # Explicit pipeline composition allowlist
  allowedPipelines:
    - steps: [cli-anything-exa, cli-anything-libreoffice]
    - steps: [cli-anything-exa, cli-anything-pandoc]
    - steps: [cli-anything-exa, cli-anything-libreoffice, cli-anything-pandoc]

  pipelineRateLimit:
    pipelinesPerHour: 10
---
apiVersion: edgecore.io/v1
kind: CLIToolBinding
metadata:
  name: assistant-agent-full-pipeline
  namespace: agents
spec:
  agent:
    deploymentRef: assistant-agent

  tools:
    - registryRef: {namespace: tools, name: cli-anything-exa}
      allowedCommands: [search]
    - registryRef: {namespace: tools, name: cli-anything-libreoffice}
      allowedCommands: [write]
    - registryRef: {namespace: tools, name: cli-anything-zoom}
      allowedCommands: ["meeting schedule", "meeting list"]
      rateLimit: {callsPerHour: 5}

  allowedPipelines:
    - steps: [cli-anything-exa, cli-anything-libreoffice]
    - steps: [cli-anything-exa, cli-anything-libreoffice, cli-anything-zoom]

  # Any pipeline ending with a world-action tool requires confirmation
  confirmationRequired:
    pipelines:
      - endsWith: cli-anything-zoom
      - endsWith: cli-anything-smtp
```

---

## 5. Credential Injection: Three Patterns

### Pattern 1: Environment Variable (ENV)

For tools reading credentials from `os.environ`:

```
K8s Secret -> Pod env var -> CLI tool reads os.environ at invocation time.

Operator injects into pod spec:
  env:
    - name: EXA_API_KEY
      valueFrom:
        secretKeyRef:
          name: exa-credentials
          key: api-key

build_tool_env() in the pipeline executor adds EXA_API_KEY to the
subprocess env for cli-anything-exa steps only — not leaked to other tools.
```

### Pattern 2: Config File Mount (FILE)

For tools expecting credentials at specific filesystem paths (`~/.aws/credentials`, `~/.config/gh/hosts.yml`):

```
K8s Secret (base64-encoded file content) -> Volume mount -> file on disk

  volumes:
    - name: github-credentials
      secret:
        secretName: github-cli-token
        defaultMode: 0600          # CRITICAL: owner-read only

  volumeMounts:
    - name: github-credentials
      mountPath: /home/agent/.config/gh
      readOnly: true               # CLI reads the file, cannot modify it
```

### Pattern 3: OAuth2 Credential Broker

For tools using OAuth2 where tokens expire and must rotate automatically:

```
CLICredentialBroker (EdgeCore sidecar microservice)

At pod startup (init container phase):
  1. Fetch client_id + client_secret from ESO/Vault
     (these NEVER enter the MicroVM)
  2. POST zoom.us/oauth/token (server-to-server grant)
  3. Receive access_token (TTL 1h) + refresh_token
  4. Write access_token to tmpfs:
       /run/credentials/zoom-token.json (mode 0600)
  5. Store refresh_token in Dapr state store (encrypted at rest)
     (refresh_token NEVER written to disk inside MicroVM)

Background daemon (sidecar, runs throughout agent lifetime):
  Every 48 minutes:
    1. Load refresh_token from Dapr state
    2. POST zoom.us/oauth/token (grant_type=refresh_token)
    3. Atomically replace /run/credentials/zoom-token.json
    4. Update Dapr state with new refresh_token

CLI tool reads /run/credentials/zoom-token.json.
Token is always valid when a pipeline step executes.
OAuth2 client secrets never exist inside the MicroVM at any time.
```

---

## 6. Pipeline Composability: Worked Examples

### 6.1 Research → Report → Slides (three tools, two pipes)

```
Agent submits CLIPipelineRequest with 3 steps:

  cli-anything-exa --json search --query "quantum error correction 2026" --n 20
    |
    v (stdout -> stdin)
  cli-anything-libreoffice --json write --template technical-brief --title "QEC 2026"
    |
    v (stdout -> file)
  cli-anything-soffice --json convert --to pptx > /workdir/qec-briefing.pptx

No agent round-trips. No intermediate state in agent context window.
Kernel routes bytes. All three processes run concurrently.
```

### 6.2 Data Analysis → Chart → Email (source → visual → sink)

```
  cli-anything-duckdb --json query --sql "SELECT ..." --db /data/metrics.duckdb
    |
  cli-anything-gnuplot --json chart --type timeseries --title "Weekly Metrics"
    |
  cli-anything-zoom --json email --to team@company.com --subject "Metrics" --attach stdin
```

Zoom is a **pipeline sink** — it consumes data and performs a real-world action. This pipeline requires confirmation (see CLIToolBinding above) because it ends with `cli-anything-zoom`.

### 6.3 REPL Session: Iterative 3D Scene Building

For tools like Blender that need session state between agent turns, the REPL model keeps the process alive as a sidecar:

```
Kata MicroVM
+---------------------------------------------------------------+
| Agent Container                  Blender REPL Sidecar        |
| +--------------------+           +-------------------------+  |
| | Agent:             |           | cli-anything-blender    |  |
| | "Add a red cube"   |           | --repl                  |  |
| |                    |  Unix     | --socket /run/blen.sock |  |
| | pipeline_step(     |<-socket-->| Maintains open Blender  |  |
| |  blender,          |           | session across turns.   |  |
| |  add_object, ...)  |           |                         |  |
| |                    |           | Commands: JSON in        |  |
| | "Now render it"    |<-socket-->| Results:  JSON out       |  |
| | pipeline_step(     |           +-------------------------+  |
| |  blender,          |                                        |
| |  render, ...)      |                                        |
+---------------------------------------------------------------+

State persists between agent turns. A series of REPL invocations
is equivalent to a long-running interactive session.
```

---

## 7. SKILL.md Discovery and the Composition Graph

Every CLI-Anything tool ships a `SKILL.md`. EdgeCore indexes it for semantic discovery AND builds a composition graph so agents can ask "what tool can I pipe the output of X into?"

```
SKILL.md -> embedding (text-embedding-3-small) -> pgvector

Agent: "I need to research papers and create slides"

Semantic search returns:
  cli-anything-arxiv  (0.94) — paper source
  cli-anything-exa    (0.91) — web search source
  cli-anything-impress (0.82) — slide creation sink

Composition graph query:
  "what pipelines include an arxiv source and an impress sink?"
  arxiv -> ? -> impress
  arxiv.pipesTo includes: libreoffice, pandoc
  libreoffice.pipesTo includes: soffice (impress)

Suggested pipeline:
  cli-anything-arxiv | cli-anything-libreoffice | cli-anything-soffice
```

### 7.1 pgvector Schema

```sql
CREATE TABLE cli_tool_skills (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tool_name      TEXT NOT NULL,
    namespace      TEXT NOT NULL,
    description    TEXT NOT NULL,
    capabilities   TEXT[] NOT NULL,
    input_formats  TEXT[],
    output_formats TEXT[],
    pipes_to       TEXT[],           -- compose graph edges
    skill_md       TEXT,
    embedding      vector(1536),
    updated_at     TIMESTAMPTZ DEFAULT now()
);

CREATE INDEX ON cli_tool_skills
    USING hnsw (embedding vector_cosine_ops)
    WITH (m = 16, ef_construction = 64);

-- Composition graph query: "what can I pipe exa into?"
SELECT t2.tool_name, t2.capabilities,
       1 - (t2.embedding <=> $query_vec::vector) AS similarity
FROM cli_tool_skills t1
JOIN cli_tool_skills t2 ON t2.tool_name = ANY(t1.pipes_to)
WHERE t1.tool_name = 'cli-anything-exa'
ORDER BY t2.embedding <=> $query_vec::vector
LIMIT 3;
```

---

## 8. OTel Observability for Pipelines

Every pipeline creates a root span. Each step creates a child span. The full trace is visible in Grafana Tempo showing the composition structure.

```
Trace: ses_01JVZXX / cli.pipeline (3.2s)
  attributes:
    pipeline.step_count: 3
    agent.deployment:    research-agent
    agent.session_id:    ses_01JVZXX
  |
  +-- cli.step[0] cli-anything-exa.search (1.1s)
  |     cli.exit_code:    0
  |     cli.stdout_bytes: 14820
  |
  +-- cli.step[1] cli-anything-libreoffice.write (1.8s)
  |     cli.exit_code:    0
  |     cli.stdin_bytes:  14820   <- received from step[0]
  |     cli.stdout_bytes: 52400
  |
  +-- cli.step[2] cli-anything-soffice.convert (0.3s)
        cli.exit_code:     0
        cli.output_file:   /workdir/deck.pptx
        cli.output_bytes:  184320
```

The trace makes the composition legible. Every byte that flowed between steps is recorded. Every step exit code is recorded. Failures in any step terminate the pipeline and mark the root span as ERROR with the failing step's stderr.

---

## 9. On-Demand CLI Installation (Init Container)

CLI tools are NOT baked into agent images. An init container installs only what the active `CLIToolBinding` requires, verified by checksum:

```
Pod Startup Sequence

Init Container 1: edgecore-cli-installer
  for tool in agent.active_bindings.tools:
    pip install {name}=={version}
        --index-url https://pypi.edgecore.internal
        --require-hashes                 # integrity check
        --target /opt/cli-tools/lib
    assert sha256(wheel) == registry.checksum.value

Init Container 2: edgecore-credential-injector
  for credential in tools:
    if type == envVar:     (handled by K8s secret -> env injection)
    if type == configFile: write secret content to mountPath, chmod 0600
    if type == oauthBroker: CLICredentialBroker.acquire() -> write to tmpfs

Agent Container starts:
  /opt/cli-tools/bin on PATH
  All credentials in place
  Ready to accept CLIPipelineRequests
```

---

## 10. OPA Policy: Pipeline-Level Authorization

Individual tool authorization is not enough. A pipeline of three allowed tools might still be forbidden if the **composition** performs a dangerous operation. OPA evaluates the entire pipeline as a unit.

```rego
package edgecore.cli

import future.keywords.in

default allow_pipeline = false

allow_pipeline {
    # 1. Every tool in the pipeline has an individual binding
    every step in input.pipeline.steps {
        data.cli_tool_bindings[input.agent_deployment][step.tool]
    }

    # 2. The composition (sequence of tool names) is in the allowlist
    steps := [s.tool | s := input.pipeline.steps[_]]
    steps in data.allowed_pipelines[input.agent_deployment]

    # 3. World-action sinks require user confirmation
    not (ends_with_sink(steps) and not input.user_confirmed)

    # 4. No shell injection in any argument
    not injection_detected
}

ends_with_sink(steps) {
    last := steps[count(steps)-1]
    data.world_action_tools[last]
}

injection_detected {
    some step in input.pipeline.steps
    some val in object.values(step.args)
    contains(val, ";")
}

injection_detected {
    some step in input.pipeline.steps
    some val in object.values(step.args)
    contains(val, "$(")
}

injection_detected {
    some step in input.pipeline.steps
    some val in object.values(step.args)
    regex.match(`[;&|` + "`" + `]`, val)
}
```

---

## 11. Sandbox Enforcement

Per-tool sandbox rules are enforced inside the Kata MicroVM by the `edgecore-cli-installer` init container.

### Network Egress (per-tool iptables rules)

```bash
# Generated from CLIToolRegistry.spec.sandbox.network.egress
# for a pod with cli-anything-exa + cli-anything-libreoffice:
iptables -A OUTPUT -p tcp -d api.exa.ai --dport 443 -j ACCEPT
# libreoffice has egress: [] -> all outbound denied
iptables -A OUTPUT -p tcp --dport 443 -j DROP
iptables -A OUTPUT -p tcp --dport 80 -j DROP
# DNS always allowed
iptables -A OUTPUT -p udp --dport 53 -j ACCEPT
```

### Subprocess Spawning Control

For tools with `subprocessSpawning: deny`, a seccomp profile blocks `execve`:

```json
{
  "defaultAction": "SCMP_ACT_ALLOW",
  "syscalls": [
    {"names": ["execve", "execveat"], "action": "SCMP_ACT_ERRNO"}
  ]
}
```

For tools with `subprocessSpawning: allow` (e.g., Blender, LibreOffice), the default seccomp profile is used and only cgroup resource limits are applied.

---

## 12. Tool Category Reference

| Category | CLI Example | Pipeline Position | Credential Type | `repl` |
|----------|-------------|-------------------|-----------------|--------|
| Web search | cli-anything-exa | Source | ENV var | false |
| Academic | cli-anything-arxiv | Source | none | false |
| SQL query | cli-anything-duckdb | Source | FILE | false |
| Doc writing | cli-anything-libreoffice | Middle | none | false |
| Format convert | cli-anything-pandoc | Middle | none | false |
| Image gen | cli-anything-comfyui | Middle | ENV var | true |
| 3D rendering | cli-anything-blender | Middle | none | true |
| Video encoding | cli-anything-ffmpeg | Middle | none | false |
| Local LLM | cli-anything-ollama | Middle | none | false |
| Meeting | cli-anything-zoom | Sink | oauthBroker | false |
| Email/notify | cli-anything-smtp | Sink | ENV var | false |
| Git / code | gh (GitHub CLI) | Source / Sink | FILE | false |

**Cross-references:**
- Pipeline authorization via OPA: [Security & Identity](../08-security-and-identity/01-security-and-identity.md)
- Pipeline gateway routing: [Gateway & Protocols](../06-gateway-and-protocols/01-gateway-and-protocols.md)
- Credential storage backend: [Memory & State](../07-memory-and-state/01-memory-and-state.md)
- Pipeline traces in Grafana Tempo: [Observability](../09-observability/01-observability.md)
- Tool registration in MCP context: [Architecture](../03-architecture/01-architecture-overview.md)
- Community: [Manifesto](../../MANIFESTO.md)

---

## 13. Roadblocks & Mitigations

| Roadblock | Root Cause | Mitigation |
|-----------|-----------|------------|
| **CLI tool breaks on version upgrade** | CLI binary in tool image updates its argument schema | Pin CLI tool container image to a specific digest in `CLIToolRegistry`. Validate schema with OPA policy test suite before updating. |
| **OAuth broker token refresh race** | Two agents share an OAuth tool; both try to refresh the same token simultaneously | Dapr actor-per-user-per-tool-type ensures serialized token refresh. Distributed lock prevents double-refresh. |
| **Tool emits too much stdout/stderr** | Unformatted tool output fills context window and wastes tokens | `max_result_length` truncates output. JSON extraction via `jq` filter in `resultTransform` field reduces noise. |
| **Tool requires interactive TTY** | Legacy CLI tools use interactive prompts (e.g., `apt install` confirmation) | Wrap tool invocation with `yes |` pipe or `--assume-yes` flags. Tools requiring TTY are explicitly disallowed by OPA policy flag `requiresInteractiveTty: deny`. |
| **Tool execution time unpredictable** | Unbounded tool execution blocks the agent reasoning loop | `timeout` field in `CLIToolRegistry` hard-limits execution time. Agent receives `tool_timeout` error and can retry with modified arguments. |
| **Credential leakage via tool stdout** | Tool prints secret values to stdout; agent sees them in context | `secretMask` post-processor replaces known secret patterns (AWS keys, JWT tokens) in tool output before returning to agent. OPA policy requires `secretMask: true` for tools with `credentialMount`. |

---

## 14. Frequently Asked Questions

**Q: Can an agent add its own CLI tools at runtime?**
> No. Tool registration is an operator-time action (CRD apply + GitOps). Agents cannot register new tools at runtime. This is intentional: every tool in the cluster has passed OPA policy validation and security review before any agent can call it.

**Q: How are tool costs managed?**
> Tool calls that use external APIs (e.g., web search with a paid API key) are metered via OTel attributes: `tool.external_api=true` and `tool.estimated_cost_usd`. These roll up into Grafana dashboards. Budget limits per agent are enforced via OPA policy: `deny if agent_tool_spend_today > budget_limit`.

**Q: Can tools run as a different user/UID inside the MicroVM?**
> Yes. The `runAs` field in `CLIToolRegistry` sets the Linux UID/GID for the tool subprocess inside the MicroVM. This enables privilege separation within the agent environment.

**Q: How do I add a tool for an internal API not in the cli-anything catalog?**
> Build a minimal MCP server (Python FastMCP, ~20 lines) that wraps your internal API. Deploy it as a Kubernetes service. Register as a `kagent.dev/v1alpha1 MCPServer` CRD. The MCP server approach is preferred over CLI tool wrappers for APIs that return structured data.

**Q: What is the `cli-anything` prefix in tool names?**
> `cli-anything-*` is a convention for tools in the EdgeCore official tool catalog. It signals that the tool is a "CLI anything" wrapper: a containerized CLI binary accessible over MCP. Custom tools can use any naming convention — the prefix is not enforced by the platform.

---

---

## 16. CLI Tool vs CLI Coding Agent: A Critical Distinction

> **Important architectural boundary**: CLI tools and CLI coding agents are both CLI binaries, but they play fundamentally different roles on EdgeCore. Confusing them leads to misapplied isolation models and incorrect CRD choices.

```
CLI Tool vs CLI Coding Agent — Architectural Roles

+==============================+  +================================+
| CLI Tool                     |  | CLI Coding Agent               |
| (CLIToolRegistry CRD)        |  | (CodingAgentDeployment CRD)    |
+------------------------------+  +--------------------------------+
| CALLED BY an agent           |  | IS the agent                   |
| Executes one task            |  | Runs its own reasoning loop    |
| Returns a result             |  | Decides what to do next        |
| Stateless                    |  | Stateful (workspace, memory)   |
| Short-lived (seconds)        |  | Long-lived (minutes to hours)  |
| Tools: grep, jq, aws, git    |  | Agents: Claude Code, Codex,    |
|         exa-search, ffmpeg   |  |         GitHub Copilot, Pi     |
| Spawned via tool_use/MCP     |  | Invoked via A2A tasks/send     |
+==============================+  +================================+

Both run inside Kata+Firecracker MicroVMs.
Both have credential injection via ESO.
Both have OTel observability.
Only CodingAgentDeployment has: workspace, shellPolicy, autoPR.
Only CLIToolRegistry has: pipeline composition, SKILL.md, POSIX pipes.
```

**Decision rule:**

- Is this binary a **tool** an agent calls (e.g., `run_tests`, `search_web`, `list_files`)?
  → Use `CLIToolRegistry` and `CLIToolBinding`

- Is this binary an **agent** that reasons about a task and decides which tools to call?
  → Use `CodingAgentDeployment` and `AgentWorkspace`

**Coding agents spawn CLI tools.** Claude Code calls `git`, `npm test`, `pytest` during its reasoning loop. Those subprocess calls happen *inside* the coding agent's MicroVM, via the `shellPolicy.allowedCommands` allowlist — they are NOT `CLIToolRegistry` entries. The distinction is: EdgeCore registers and governs CLI tools at the platform level; coding agents spawn them directly as shell processes within their sandbox.

For the complete BYOA guide and CodingAgentDeployment CRD specification, see [BYOA Guide](../18-byoa/01-byoa.md).

---

## 15. Official Resources

> Tools, frameworks, and standards underpinning EdgeCore's CLI pipeline architecture.

### Sandboxing & Isolation

| Component | Official Link | Relevance |
|-----------|--------------|----------|
| gVisor | [gvisor.dev](https://gvisor.dev/) | Syscall sandbox for tool execution |
| Bubblewrap (bwrap) | [github.com/containers/bubblewrap](https://github.com/containers/bubblewrap) | Lightweight user-namespace sandbox; Kagent v0.9 |
| Linux seccomp | [kernel.org/doc/html/latest/userspace-api/seccomp_filter.html](https://www.kernel.org/doc/html/latest/userspace-api/seccomp_filter.html) | Syscall filtering |

### Credential Management

| Component | Official Link | Relevance |
|-----------|--------------|----------|
| External Secrets Operator | [external-secrets.io](https://external-secrets.io/) | Credential injection from Vault/AWS SM |
| HashiCorp Vault | [vaultproject.io](https://www.vaultproject.io/) | Secrets backend for ESO |
| AWS Secrets Manager | [aws.amazon.com/secrets-manager](https://aws.amazon.com/secrets-manager/) | Cloud secrets backend for ESO |

### Policy

| Component | Official Link | Relevance |
|-----------|--------------|----------|
| OPA | [openpolicyagent.org](https://www.openpolicyagent.org/) | Tool authorization policies; default-deny |
| OWASP Command Injection | [owasp.org/www-community/attacks/Command_Injection](https://owasp.org/www-community/attacks/Command_Injection) | Shell injection security reference |
| Unix pipes (POSIX) | [pubs.opengroup.org/.../V3_chap02.html](https://pubs.opengroup.org/onlinepubs/9699919799/utilities/V3_chap02.html) | Composable pipeline standard |

### Tool Catalog Examples

| Tool | Official Link | Category |
|------|--------------|----------|
| Exa Search | [exa.ai/docs](https://docs.exa.ai/) | Web search with citations |
| GitHub CLI | [cli.github.com](https://cli.github.com/) | Code repository operations |
| AWS CLI | [aws.amazon.com/cli](https://aws.amazon.com/cli/) | Cloud operations |
| jq | [jqlang.github.io/jq](https://jqlang.github.io/jq/) | JSON transformation in pipelines |
