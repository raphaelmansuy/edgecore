# Bring Your Own Agent (BYOA): First-Class Citizens on EdgeCore

> **Cross-refs:** [Manifesto](../../MANIFESTO.md) | [SOTA Assessment](../00-sota-assessment/01-sota-assessment.md) | [Architecture](../03-architecture/01-architecture-overview.md) | [Agent Frameworks](../04-agent-frameworks/01-agent-frameworks.md) | [Compute Plane](../05-compute-plane/01-compute-plane.md) | [Gateway & Protocols](../06-gateway-and-protocols/01-gateway-and-protocols.md) | [Memory & State](../07-memory-and-state/01-memory-and-state.md) | [Security](../08-security-and-identity/01-security-and-identity.md) | [CLI Tools](../11-cli-tools/01-cli-tools.md) | [Agent Exposition](../12-agent-exposition/01-agent-exposition.md) | [Agent Catalog](../13-agent-catalog/01-agent-catalog.md) | [Delegated Auth](../14-delegated-auth/01-delegated-auth.md) | [Local Dev](../15-local-dev/01-local-dev.md) | [Evaluation](../16-evaluation/01-evaluation.md)

---

## 0. First Principles

| # | Principle | Root Constraint | Platform Decision |
|---|-----------|----------------|-------------------|
| P1 | **An agent is defined by what it does, not how it was built** | Proprietary coupling to one agent SDK excludes the rest of the ecosystem | Any process that accepts tasks and produces results is an agent; the wrapper is the platform's job |
| P2 | **Coding agents need real filesystems, not API abstractions** | CLI coding agents (Claude Code, Codex, Pi, Hermes Agent) read/write actual source code; S3 APIs are insufficient | `AgentWorkspace` CRD provides a POSIX workspace (JuiceFS or ephemeral tmpfs) mounted inside the MicroVM |
| P3 | **The agent binary is the unit of deployment, not the framework** | CLI agents are standalone binaries; forcing them into a custom SDK wrapper adds complexity with no benefit | `CodingAgentDeployment` CRD wraps the binary as-is; no code changes required to any CLI agent |
| P4 | **Security invariants are non-negotiable even for BYOA** | Treating BYOA agents as "trusted local tools" collapses the security model | All BYOA agents run inside Kata+Firecracker MicroVMs; shell policy, network egress, and credential injection are mandatory |
| P5 | **Self-hosted LLM model weights are inference servers, not agents** | Local LLM weights (Llama, Mistral, Qwen, etc.) running via vLLM or Ollama are inference servers, not agents; they do not have a reasoning loop or task lifecycle | Local LLMs register in the LLM Gateway as `ModelCatalogEntry`; agents use them via the standard LiteLLM proxy. Autonomous agent applications like Hermes Agent and OpenClaw are Category 1. |
| P6 | **Composability requires catalog registration** | An undiscoverable agent cannot be orchestrated by other agents | Every BYOA agent is registered as an `AgentCatalogEntry`; it becomes callable via A2A like any native agent |
| P7 | **Workspace isolation prevents cross-session contamination** | Coding agents write to the filesystem; shared workspaces mean Alice's uncommitted code bleeds into Bob's session | Per-session workspace branching is mandatory; workspace cleanup is the platform's responsibility, not the agent's |

---

## WHY: The Productivity Tier Your Platform Cannot Afford to Miss

The tools your engineers already use every day — Claude Code, OpenAI Codex CLI, GitHub Copilot CLI, Pi, and Hermes Agent — represent the fastest-growing segment of AI-assisted productivity. These are not toy prototypes: Claude Code autonomously edits multi-file codebases; Codex CLI has 79k GitHub stars and is built in production-grade Rust; GitHub Copilot CLI is deployed to millions of enterprise seats; Hermes Agent (v0.12.0, 127k GitHub stars, MIT) runs server-resident with persistent memory, a skills system, 15+ messaging platform adapters, and provider-agnostic LLM routing.

**The platform that does not support these agents forces a false choice**: use EdgeCore's governance and isolation OR use these tools. That false choice has only one outcome — engineers bypass the platform entirely.

By making BYOA agents first-class citizens, EdgeCore provides:
- The same MicroVM isolation, secret injection, observability, and policy enforcement for a Claude Code session as for a LangGraph agent
- Orchestration: an ADK orchestrator can delegate a coding task to Claude Code via A2A, with the human user's identity propagated throughout
- Governance: every agent session is audited, every secret is rotated, every cost center is charged

For the competitive landscape, see [SOTA Assessment](../00-sota-assessment/01-sota-assessment.md). For the architecture that makes this possible, see [Architecture](../03-architecture/01-architecture-overview.md).

---

## 1. The BYOA Taxonomy

There are three fundamentally different kinds of external agents:

```
BYOA Taxonomy — Three Categories

+====================+  +====================+  +====================+
| Category 1         |  | Category 2         |  | Category 3         |
| CLI/Server Agents  |  | Local LLM Models   |  | External API Agents|
|                    |  | (inference servers)|  |                    |
| Claude Code        |  | Llama 3.x (vLLM)   |  | Any external API   |
| OpenAI Codex CLI   |  | Mistral (ollama)   |  | that exposes HTTP  |
| GitHub Copilot CLI |  | Qwen, Phi, etc.    |  | (OAuth or API key) |
| Pi (pi.dev)        |  | Any local weights  |  |                    |
| Hermes Agent       |  | via vLLM / Ollama  |  |                    |
| OpenClaw           |  |                    |  |                    |
+--------------------+  +--------------------+  +--------------------+
         |                       |                       |
         v                       v                       v
+------------------+   +------------------+   +------------------+
| CodingAgent      |   | ModelCatalogEntry|   | AgentProxy       |
| Deployment CRD   |   | + vLLM/ollama    |   | Binding CRD      |
| + AgentWorkspace |   | registered in    |   | translates auth  |
| CRD              |   | LLM Gateway      |   | proxies traffic  |
+------------------+   +------------------+   +------------------+
         |                       |                       |
         v                       v                       v
+====================================================================+
|          EdgeCore Platform                                         |
|  MicroVM isolation | MCP/A2A protocol | Credential injection       |
|  Catalog registration | OTel observability | OPA policy            |
+====================================================================+
```

> **Note on Hermes Agent vs. Hermes 3:** Nous Research publishes two distinct products that share the "Hermes" name. **Hermes Agent** (`NousResearch/hermes-agent`, v0.12.0) is a complete autonomous agent application — Category 1. **Hermes 3** (`NousResearch/Hermes-3-Llama-3.1-8B`) is LLM model weights served via vLLM — Category 2 (an inference server, not an agent). These are architecturally unrelated.

**Decision tree: which category does your agent belong to?**

```
Is it a CLI binary or server-resident agent with its own reasoning loop?
  YES --> Category 1: CodingAgentDeployment
    Example: Claude Code, Codex CLI, Copilot CLI, Pi, Hermes Agent
  NO  -->
    Does it run as a local inference server (vLLM, ollama)?
      YES --> Category 2: ModelCatalogEntry in LLM Gateway
        Example: Llama, Mistral, Qwen, Phi (any local weights)
      NO  -->
        Does it expose an HTTP API you can proxy to?
          YES --> Category 3: AgentProxyBinding
          NO  --> Wrap it as a Category 1 custom CLI agent
```

---

## 2. Category 1: CLI Coding Agents

### 2.1 Architecture Overview

CLI coding agents are interactive terminal programs. They receive a task (via stdin or CLI args), reason about it using an LLM, edit files, run shell commands, and produce an output (modified files, test results, git diffs). On EdgeCore, they run inside a Kata+Firecracker MicroVM with a mounted workspace.

```
CLI Coding Agent Architecture on EdgeCore

  User / Orchestrator Agent
         |
         | A2A tasks/send OR OpenAI chat completions
         v
+================================================================+
|  Coding Agent Exposition Gateway                               |
|  (adapts A2A task to CLI agent headless invocation)            |
|  Identity: user JWT -> session token -> injected as env vars   |
+================================================================+
         |
         | mTLS + session token
         v
+================================================================+
|  Kata+Firecracker MicroVM                                      |
|                                                                |
|  +----------------------------------------------------------+  |
|  |  CLI Coding Agent Binary                                 |  |
|  |  (claude / codex / copilot / pi / openclaw)              |  |
|  |                                                          |  |
|  |  env: ANTHROPIC_API_KEY / OPENAI_API_KEY / GH_TOKEN      |  |
|  |  env: AGENT_USER_ID / AGENT_SESSION_ID (identity)        |  |
|  |  env: WORKSPACE_PATH=/workspace                          |  |
|  |                                                          |  |
|  |  reads/writes: /workspace (POSIX filesystem)             |  |
|  |  spawns: git, npm, cargo, pytest... (via shellPolicy)    |  |
|  |  OTel: emits spans per tool call + per LLM call          |  |
|  +----------------------------------------------------------+  |
|                                                                |
|  +------------------+    +-----------------------------+       |
|  | AgentWorkspace   |    | ESO-injected secrets        |       |
|  | /workspace       |    | (tmpfs, rotated per session)|       |
|  | JuiceFS or tmpfs |    +-----------------------------+       |
|  +------------------+                                          |
+================================================================+
         |
         | git push / artifact upload
         v
+------------------+    +------------------+
| GitHub / GitLab  |    | MinIO Artifacts  |
| (PR creation)    |    | (code diffs etc) |
+------------------+    +------------------+
```

### 2.2 CodingAgentDeployment CRD

`CodingAgentDeployment` is a specialization of `AgentDeployment` for agents that require filesystem access and shell execution. It adds workspace management, shell policy, and artifact output.

```yaml
apiVersion: edgecore.io/v1
kind: CodingAgentDeployment
metadata:
  name: claude-code-dev
  namespace: agents
spec:
  # ── Agent binary ────────────────────────────────────────────────
  agent:
    # Predefined agents: use canonical image managed by EdgeCore operator
    type: claude-code          # claude-code | openai-codex | github-copilot | pi | custom
    version: "latest"          # pinned to a specific release tag
    # For custom agents:
    # image: registry.company.com/my-agent:v1.2.0
    # binary: /usr/local/bin/my-agent
    # entrypoint: ["my-agent", "--headless", "--json-output"]

  # ── Workspace ───────────────────────────────────────────────────
  workspace:
    ref: company-repo-workspace   # AgentWorkspace CRD name (see section 2.3)

  # ── Shell execution policy ──────────────────────────────────────
  shellPolicy:
    # Only these binaries may be spawned by the agent
    allowedCommands:
      - git
      - npm
      - npx
      - node
      - python3
      - pip
      - cargo
      - rustc
      - make
      - pytest
      - jest
      - go
      - bash                    # restricted to allowedCommands children
    # Patterns that are always denied even if binary is allowed
    deniedPatterns:
      - "rm -rf /"
      - "sudo"
      - "curl.*example.com"     # deny exfiltration to unauthorized domains
    # Network egress allowlist for agent's LLM API calls + git operations
    networkEgress:
      - host: "api.anthropic.com"
        port: 443
      - host: "api.openai.com"
        port: 443
      - host: "api.github.com"
        port: 443
      - host: "github.com"
        port: 443
      - host: "*.githubusercontent.com"
        port: 443

  # ── Credential injection ────────────────────────────────────────
  credentials:
    - name: anthropic-api-key
      envKey: ANTHROPIC_API_KEY
      secretRef: {namespace: agents, name: anthropic-credentials, key: api-key}
    - name: github-token
      envKey: GH_TOKEN
      secretRef: {namespace: agents, name: github-credentials, key: token}

  # ── Instruction file (CLAUDE.md / AGENTS.md / .pi.md) ──────────
  instructionFile:
    configMapRef: {name: claude-code-instructions, key: CLAUDE.md}
    mountPath: /workspace/CLAUDE.md   # agent auto-reads this file on startup

  # ── Artifact output ─────────────────────────────────────────────
  artifacts:
    outputPath: /workspace/artifacts
    sinkRef:
      name: minio-artifact-store
      namespace: platform
    # Automatically create PRs when agent completes a task
    autoPR:
      enabled: true
      targetBranch: main
      reviewers: ["platform-ai-team"]

  # ── Session model ───────────────────────────────────────────────
  session:
    mode: headless                # headless (API-driven) | interactive (terminal)
    apiPort: 8080                 # exposes JSON-RPC/REST API for task submission
    maxDurationSeconds: 7200      # 2h max session before cleanup
    idleTimeoutSeconds: 300       # 5min idle → graceful shutdown

  # ── Resource profile (coding agents need more resources) ────────
  resources:
    requests:
      cpu: "2"
      memory: "4Gi"
      ephemeral-storage: "10Gi"
    limits:
      cpu: "8"
      memory: "16Gi"
      ephemeral-storage: "50Gi"

  # ── Observability ───────────────────────────────────────────────
  observability:
    otlpEndpoint: ${OTEL_EXPORTER_OTLP_ENDPOINT}  # injected by operator
    # Additional metadata on all spans
    spanAttributes:
      agent.type: claude-code
      agent.version: latest
      team: platform-ai
      cost-center: "7423"

  # ── Catalog registration ────────────────────────────────────────
  catalogRef:
    name: claude-code-dev
    namespace: catalog
```

### 2.3 AgentWorkspace CRD

The workspace is managed separately from the agent deployment (SRP). Multiple agents can reference the same workspace template; each session gets an isolated copy.

```yaml
apiVersion: edgecore.io/v1
kind: AgentWorkspace
metadata:
  name: company-repo-workspace
  namespace: agents
spec:
  # ── Workspace storage ────────────────────────────────────────────
  storage:
    type: git-clone              # git-clone | juicefs-persistent | ephemeral-tmpfs

    # git-clone: fresh clone for every session (ephemeral, most secure)
    gitSource:
      repo: https://github.com/company/platform.git
      branch: main
      depth: 1                   # shallow clone for speed
      credentialRef:
        name: github-clone-token
        namespace: agents

    # juicefs-persistent: long-lived workspace with git history intact
    # juicefs:
    #   storageClass: juicefs-sc
    #   size: 50Gi
    #   path: /workspace
    #   # Per-user volume scoping
    #   userScoped: true          # s3://workspace-bucket/<user_id>/...

    # ephemeral-tmpfs: scratch space, lost on session end
    # ephemeral:
    #   size: 5Gi

  # ── Session isolation ─────────────────────────────────────────────
  isolation:
    perSession: true             # each session gets its own git branch
    branchPrefix: "agent/"       # branches named: agent/<session_id>
    cleanupAfterSession: true    # delete branch + workspace after session ends

  # ── Access policy ─────────────────────────────────────────────────
  accessPolicy:
    allowedAgentTypes:
      - claude-code
      - openai-codex
      - github-copilot
      - pi
    allowedPrincipals:
      groups: [developers, platform-ai]

  # ── Artifact configuration ────────────────────────────────────────
  artifacts:
    # Code diffs are captured before cleanup
    captureDiff: true
    sinkRef:
      name: minio-artifact-store
      namespace: platform
```

### 2.4 Coding Agent Task Lifecycle

```
Task Lifecycle: From User Request to Merged PR

User (or Orchestrator Agent)
  |
  | POST /v1/chat/completions
  | body: {"model": "claude-code-dev-v1",
  |        "messages": [{"role": "user",
  |         "content": "Add input validation to the auth endpoint"}]}
  v
Exposition Gateway
  | 1. Validate JWT
  | 2. OPA: can this user invoke claude-code-dev? check tool scopes
  | 3. Create AgentSession + inject user identity as env vars
  | 4. Translate to CodingAgent headless API call
  v
CodingAgentDeployment (Kata MicroVM spins up or resumes)
  |
  | Session startup:
  |  - Clone git repo (from AgentWorkspace spec)
  |  - Create agent branch: agent/<session_id>
  |  - Mount CLAUDE.md instruction file
  |  - ESO injects ANTHROPIC_API_KEY, GH_TOKEN into tmpfs
  |
  | Agent execution loop:
  |  TASK RECEIVED
  |      |
  |      v
  |  +-------------------+
  |  | LLM reasoning     |   Calls Anthropic API (egress: api.anthropic.com)
  |  | (Claude 3.7+)     |   OTel span: llm.call
  |  +--------+----------+
  |           |
  |           v tool_use
  |  +-------------------+
  |  | Read files        |   find, cat, grep /workspace/...
  |  | Understand code   |   OTel span: fs.read
  |  +--------+----------+
  |           |
  |           v tool_use
  |  +-------------------+
  |  | Edit files        |   Write changes to /workspace/...
  |  | (str_replace_editor|  OTel span: fs.write
  |  +--------+----------+
  |           |
  |           v tool_use
  |  +-------------------+
  |  | Run tests/lint    |   npm test / pytest / cargo test
  |  | (via shellPolicy) |   OTel span: shell.exec
  |  +--------+----------+
  |           |
  |           v TASK COMPLETE
  |  +-------------------+
  |  | Git commit + push |   git add . && git commit && git push
  |  | to agent branch   |   OTel span: git.push
  |  +--------+----------+
  |
  | Session teardown:
  |  - Capture diff → MinIO artifacts
  |  - Create PR via GitHub API (if autoPR.enabled)
  |  - Delete workspace (if ephemeral)
  |  - Emit final OTel span
  v
Response to User / Orchestrator:
  {
    "content": "I've added input validation to the auth endpoint...",
    "artifacts": ["https://minio/sessions/ses_01.../diff.patch"],
    "pr_url": "https://github.com/company/platform/pull/42"
  }
```

---

## 3. Agent Profiles: Claude Code, Codex CLI, Copilot CLI, Pi, Hermes Agent, OpenClaw

### 3.1 Claude Code (Anthropic)

Claude Code is Anthropic's production coding agent. It reads entire codebases, edits multiple files concurrently, runs tests, and creates commits. It uses `CLAUDE.md` files for project-level instructions and supports MCP servers for extended tool access.

```
Claude Code Integration Profile

+---------------------------------------------------+
| Binary    | claude (npm / curl install)            |
| Protocol  | Headless: --print / --no-interactive   |
| Auth      | ANTHROPIC_API_KEY + /login (Pro/Teams) |
| Memory    | CLAUDE.md (project), ~/.claude.md (user)|
| MCP       | --mcp-config / CLAUDE.md mcp section   |
| Output    | git commits, file edits, test results  |
| License   | Proprietary / Anthropic subscription   |
| Docs      | code.claude.com                        |
+---------------------------------------------------+

EdgeCore-specific:
  instructionFile.mountPath: /workspace/CLAUDE.md
  credentials.envKey: ANTHROPIC_API_KEY
  # Optional: mount a per-company CLAUDE.md with EdgeCore tool rules
  # Optional: pass MCP server config for EdgeCore's Kagent MCP gateway
```

**Headless invocation** (used by EdgeCore's CodingAgentDeployment):
```bash
# Non-interactive, outputs JSON events
claude --print "Add rate limiting to the login endpoint" \
       --model claude-opus-4-5 \
       --no-update-settings
```

**MCP integration** — EdgeCore can expose its own tools via MCP to Claude Code:
```json
// In /workspace/CLAUDE.md (injected by EdgeCore operator)
// Claude Code reads this and connects to EdgeCore's MCP gateway
{
  "mcpServers": {
    "edgecore-tools": {
      "type": "sse",
      "url": "https://kagent.company.com/mcp/v1",
      "headers": {
        "Authorization": "Bearer ${AGENT_SESSION_TOKEN}"
      }
    }
  }
}
```

**Official resources:**
- Docs: [code.claude.com](https://code.claude.com/)
- Overview: [docs.anthropic.com/en/docs/claude-code/overview](https://docs.anthropic.com/en/docs/claude-code/overview)
- Install: `curl -fsSL https://claude.ai/install.sh | bash`

---

### 3.2 OpenAI Codex CLI

OpenAI Codex CLI is a lightweight, Apache-2.0 coding agent written in Rust (79k+ stars). It runs locally, sends code context to OpenAI's API, and can autonomously edit files and run commands with configurable permission levels.

```
Codex CLI Integration Profile

+---------------------------------------------------+
| Binary    | codex (npm / brew install)             |
| Protocol  | Headless: --quiet --no-ask             |
| Auth      | OPENAI_API_KEY OR ChatGPT Plus session  |
| Memory    | AGENTS.md (project instructions)       |
| Output    | file edits, test results, git diffs    |
| License   | Apache-2.0 (open source)               |
| Repo      | github.com/openai/codex                |
| Docs      | developers.openai.com/codex            |
+---------------------------------------------------+

EdgeCore-specific:
  agent.type: openai-codex
  credentials.envKey: OPENAI_API_KEY
  instructionFile.mountPath: /workspace/AGENTS.md
```

**Headless invocation**:
```bash
# Full-auto mode: no confirmations required (in sandboxed MicroVM)
codex --approval-policy auto \
      "Fix the SQL injection vulnerability in user.rs"
```

**AGENTS.md for EdgeCore context**:
```markdown
# EdgeCore Project Instructions

This is the EdgeCore platform repository. When making changes:
- All credential references must use ESO SecretRef, never hardcoded
- OPA policy files are in /policy/ -- run `opa test ./policy` before committing
- Run `make test` before committing
- PR title format: "[Component] Brief description"
- Never modify the 16 core CRD schemas without updating the CRD docs
```

---

### 3.3 GitHub Copilot CLI

GitHub Copilot CLI is available to all Copilot subscribers (Free, Pro, Business, Enterprise). It provides a terminal-based coding agent that can create/modify files, execute commands, and supports custom model providers (BYOK — Bring Your Own Key).

```
GitHub Copilot CLI Integration Profile

+---------------------------------------------------+
| Binary    | copilot (gh extension install gh-cli)  |
| Protocol  | Headless: gh copilot suggest --shell   |
|           | Autopilot: gh copilot agent --allow-all |
| Auth      | GH_TOKEN (GitHub Copilot subscription) |
|           | OR custom model provider (BYOK)        |
| Memory    | .github/copilot-instructions.md        |
| Output    | file edits, commands, test results     |
| License   | Proprietary / GitHub subscription      |
| Docs      | docs.github.com/en/copilot/...         |
+---------------------------------------------------+

EdgeCore-specific:
  agent.type: github-copilot
  credentials.envKey: GH_TOKEN
  shellPolicy.networkEgress:
    - host: "api.githubcopilot.com"
    - host: "api.github.com"
  instructionFile.mountPath: /workspace/.github/copilot-instructions.md
```

**Autopilot mode** (headless, full-auto):
```bash
# Allow all tools, no interactive confirmations
gh copilot agent --allow-all \
  "Implement the AgentWorkspace CRD controller in Go"
```

**Custom model provider (BYOK)** — run Copilot CLI against EdgeCore's LLM Gateway:
```bash
# Point GitHub Copilot CLI to EdgeCore's LiteLLM proxy
export COPILOT_MODEL_PROVIDER_URL="https://llm-gateway.edgecore.company.com"
export COPILOT_API_KEY="${EDGECORE_LLM_GATEWAY_KEY}"
export COPILOT_OFFLINE=true    # disable GitHub telemetry
```

---

### 3.4 Pi (pi.dev)

Pi is a minimal, MIT-licensed terminal coding harness from Earendil Inc. It is designed for composability and extension: any AI provider (OpenAI, Anthropic, Gemini, local Ollama) can be configured; TypeScript extensions add custom tools; RPC mode over JSONL stdin/stdout enables programmatic driving. This makes Pi uniquely suited to EdgeCore's composable architecture.

```
Pi Integration Profile

+---------------------------------------------------+
| Binary    | pi (npm: @mariozechner/pi-coding-agent)|
| Protocol  | Headless: pi --rpc (JSONL stdin/stdout)|
|           | OR pi --json (structured event stream) |
| Auth      | Any provider API key                   |
| Memory    | .pi.md (project), ~/.pi.md (user)      |
| Extension | TypeScript modules (npm packages)      |
| Skills    | Reusable on-demand capabilities        |
| Output    | file edits, commands, structured events|
| License   | MIT (fully open source)                |
| Repo      | github.com/badlogic/pi-mono             |
| Docs      | pi.dev/docs                             |
+---------------------------------------------------+

EdgeCore-specific:
  agent.type: pi
  # Pi supports ANY provider; route through EdgeCore LLM Gateway:
  credentials.envKey: ANTHROPIC_API_KEY   # or OPENAI_API_KEY, etc.
  # Pi's RPC mode enables EdgeCore to drive it programmatically:
  session.mode: headless   # drives Pi via --rpc JSONL protocol
```

**RPC mode** — EdgeCore drives Pi via JSONL messages over stdin/stdout:
```json
// Send task to Pi in RPC mode
{"type": "task", "id": "task-001",
 "content": "Refactor the auth middleware to use JWT validation from EdgeCore"}

// Pi responds with structured events:
{"type": "tool_call", "name": "read_file", "path": "/workspace/src/auth.ts"}
{"type": "tool_result", "name": "read_file", "content": "..."}
{"type": "file_edit", "path": "/workspace/src/auth.ts", "diff": "..."}
{"type": "shell_exec", "command": "npm test", "output": "..."}
{"type": "task_complete", "id": "task-001", "summary": "Auth middleware refactored"}
```

**Pi extensions for EdgeCore tools** — custom TypeScript modules give Pi access to EdgeCore's MCP servers:
```typescript
// Pi extension: connect Pi to EdgeCore's Kagent MCP gateway
// File: extensions/edgecore-mcp.ts
import { Extension, Tool } from "@mariozechner/pi-coding-agent/sdk";

export const edgecoreMCP: Extension = {
  name: "edgecore-mcp",
  tools: [
    {
      name: "invoke_agent",
      description: "Invoke another EdgeCore agent via A2A",
      parameters: { agent_name: "string", task: "string" },
      execute: async ({ agent_name, task }) => {
        const resp = await fetch(
          `${process.env.A2A_GATEWAY}/agents/${agent_name}/tasks`,
          {
            method: "POST",
            headers: { Authorization: `Bearer ${process.env.AGENT_SESSION_TOKEN}` },
            body: JSON.stringify({ message: { role: "user", parts: [{ text: task }] } }),
          }
        );
        return resp.json();
      },
    },
  ],
};
```

---

### 3.5 OpenClaw

OpenClaw is an open-source personal AI assistant that runs 24/7 on your own machine (macOS, Linux, Windows) and is accessible from any chat app you already use — WhatsApp, Telegram, Discord, Slack, Signal, or iMessage. Rather than being confined to a single coding task, OpenClaw acts as a persistent AI teammate: it maintains long-term memory, orchestrates coding agents (Claude Code, Codex CLI), controls a browser, reads and writes files, and extends itself via community-built skills from [ClawHub](https://clawhub.ai/).

Created by Peter Steinberger (@steipete) — who joined OpenAI in February 2026 — the project is fully open source (MIT) and continues under community governance. It is sponsored by OpenAI, GitHub, NVIDIA, and Vercel. 50+ integrations are available out of the box.

> **OpenClaw is an active, independent project — not related to NousResearch/Hermes Agent.** The two agents happen to share some user overlap but are architecturally and organizationally distinct.

```
OpenClaw Integration Profile on EdgeCore

+--------------------------------------------------------+
| Binary     | openclaw (Node.js, npm)                    |
| Version    | active — check github.com/openclaw/openclaw|
| Repo       | github.com/openclaw/openclaw               |
| Website    | openclaw.ai · docs.openclaw.ai             |
+--------------------------------------------------------+
| Runtime    | Node 24 recommended (Node 22.14+ supported)|
| Platform   | macOS, Linux, Windows (WSL2 recommended)   |
| Install    | curl -fsSL https://openclaw.ai/install.sh  |
|            |   | bash                                    |
+--------------------------------------------------------+
| Entry      | CLI: openclaw (interactive)                |
| Points     | Gateway: openclaw gateway (messaging hub)  |
|            |   → port 18789 (default)                   |
|            | Dashboard: openclaw dashboard (browser UI) |
|            | Onboard: openclaw onboard --install-daemon |
+--------------------------------------------------------+
| Auth       | Provider-agnostic:                         |
|            |   Anthropic, OpenAI, Google, local models  |
|            |   (configured during onboarding)           |
+--------------------------------------------------------+
| Messaging  | WhatsApp, Telegram, Discord, Slack,        |
| Channels   |   Signal, iMessage                         |
|            |   Works in DMs and group chats             |
+--------------------------------------------------------+
| Memory     | Persistent memory — remembers across       |
|            |   sessions and conversations               |
+--------------------------------------------------------+
| Capabilities| Full system access (read/write files,     |
|            |   run shell commands, execute scripts)     |
|            | Browser control (browse, fill forms, scrape|
|            | 50+ integrations: Gmail, GitHub, Calendar, |
|            |   Spotify, Hue, Obsidian, Twitter, etc.    |
+--------------------------------------------------------+
| Skills     | Community skills via ClawHub (clawhub.ai)  |
|            | Self-extending: can write its own skills   |
+--------------------------------------------------------+
| Orchestrates| Claude Code, Codex CLI, Cursor, Manus,    |
| Sub-agents | and other AI tools as sub-tasks            |
+--------------------------------------------------------+
| License    | MIT (open source)                          |
| Sponsors   | OpenAI, GitHub, NVIDIA, Vercel             |
+--------------------------------------------------------+
```

#### EdgeCore Deployment (OpenClaw)

On EdgeCore, OpenClaw runs as a long-running `CodingAgentDeployment` inside a Kata+Firecracker MicroVM. Unlike one-shot coding agents (Claude Code, Codex CLI), OpenClaw is designed as a **daemon** — it is always-on and receives tasks via its messaging gateway rather than being invoked once per task.

```yaml
# Deploy OpenClaw on EdgeCore as a long-running personal AI agent daemon
apiVersion: edgecore.io/v1
kind: CodingAgentDeployment
metadata:
  name: openclaw-daemon
  namespace: agents
spec:
  agent:
    type: custom
    image: ghcr.io/openclaw/openclaw:latest
    binary: /usr/local/bin/openclaw
    # Gateway mode: receives tasks via messaging channels
    entrypoint: ["openclaw", "gateway", "--port=18789"]

  workspace:
    ref: company-repo-workspace

  shellPolicy:
    allowedCommands: [git, bash, python3, node, npm, npx, make, pytest, ruff]
    networkEgress:
      - {host: "api.anthropic.com",     port: 443}
      - {host: "api.openai.com",        port: 443}
      - {host: "api.github.com",        port: 443}
      - {host: "github.com",            port: 443}
      - {host: "clawhub.ai",            port: 443}   # skills marketplace

  credentials:
    - name: llm-api-key
      envKey: ANTHROPIC_API_KEY
      secretRef: {name: openclaw-credentials, key: anthropic-api-key}
    - name: telegram-token
      envKey: OPENCLAW_TELEGRAM_TOKEN
      secretRef: {name: openclaw-credentials, key: telegram-bot-token}
    - name: github-token
      envKey: GH_TOKEN
      secretRef: {name: openclaw-credentials, key: github-token}

  # OpenClaw requires persistent storage for its memory and skills
  memory:
    persistent: true
    mountPath: /root/.openclaw
    storageRef: openclaw-memory-pvc    # PersistentVolumeClaim

  session:
    mode: headless
    apiPort: 18789
    # OpenClaw is long-running — no idle timeout for the daemon itself
    maxDurationSeconds: 0             # 0 = no session timeout (daemon mode)
    idleTimeoutSeconds: 0

  resources:
    requests: {cpu: "1", memory: "2Gi"}
    limits:   {cpu: "4", memory: "8Gi"}
```

#### OpenClaw as a sub-agent orchestrator

A key pattern: OpenClaw can spawn and supervise Claude Code / Codex CLI sessions, receiving high-level instructions from a user via Telegram and delegating coding tasks to the appropriate coding agent on EdgeCore:

```
OpenClaw Orchestration Pattern on EdgeCore

User (Telegram / WhatsApp)
  | "Run tests on the auth service and open a PR if they pass"
  v
OpenClaw Gateway (MicroVM, persistent daemon)
  |
  +-- delegates --> Claude Code Agent (CodingAgentDeployment)
  |                  runs tests, opens PR
  |                  <-- returns: {pr_url: "...", passed: true}
  |
  +-- notifies --> User via Telegram
                    "Tests passed. PR #47 created."
```

**Official resources:**
- Website: [openclaw.ai](https://openclaw.ai/)
- Docs: [docs.openclaw.ai](https://docs.openclaw.ai/getting-started)
- Repo: [github.com/openclaw/openclaw](https://github.com/openclaw/openclaw)
- Skills marketplace: [clawhub.ai](https://clawhub.ai/)
- Discord: [discord.com/invite/clawd](https://discord.com/invite/clawd)
- Install: `curl -fsSL https://openclaw.ai/install.sh | bash`

---

### 3.6 Hermes Agent (Nous Research)

Hermes Agent is an autonomous, self-improving agent built by Nous Research — the lab behind the Hermes, Nomos, and Psyche model families. Unlike IDE-tethered coding copilots, it is designed to **live on a server** and get more capable the longer it runs through a closed learning loop: persistent memory, auto-generated skills, cross-session recall via FTS5, and dialectic user modeling via [Honcho](https://github.com/plastic-labs/honcho). It is provider-agnostic — it works with any LLM (Anthropic, OpenAI, OpenRouter, Nous Portal, NVIDIA NIM, etc.) without code changes.

> **v0.12.0** (released 2026-04-30) · MIT License · 127k GitHub stars · 751 contributors · Python 88%, TypeScript 8.5%

```
Hermes Agent Integration Profile on EdgeCore

+--------------------------------------------------------+
| Binary     | hermes (pip/curl install)                 |
| Version    | v0.12.0 (2026.4.30) — MIT                 |
| Repo       | github.com/NousResearch/hermes-agent       |
| Website    | hermes-agent.nousresearch.com             |
+--------------------------------------------------------+
| Entry      | CLI: hermes (interactive TUI)             |
| Points     | Gateway: hermes gateway (messaging)       |
|            | ACP: hermes acp (VS Code/Zed/JetBrains)   |
|            |   → stdio/JSON-RPC (NOT the same as A2A) |
|            | Batch: batch_runner.py (trajectory gen)   |
|            | API Server: gateway api_server adapter    |
+--------------------------------------------------------+
| Auth       | Provider-agnostic:                        |
|            |   ANTHROPIC_API_KEY, OPENAI_API_KEY,      |
|            |   OPENROUTER_API_KEY, NOUS_PORTAL_KEY,    |
|            |   or any OpenAI-compatible endpoint       |
+--------------------------------------------------------+
| Context    | AGENTS.md   — project instructions       |
| Files      | SOUL.md     — agent personality           |
|            | MEMORY.md   — persistent memory store     |
|            | USER.md     — per-user profile             |
|            | .hermes.md  — local project override      |
+--------------------------------------------------------+
| Sandbox    | 7 terminal backends:                      |
| Backends   |   local, Docker, SSH, Daytona,            |
|            |   Modal, Singularity, Vercel Sandbox      |
+--------------------------------------------------------+
| Memory     | Persistent: SQLite + FTS5 session search  |
| System     | Agent-curated with periodic memory nudges |
|            | Honcho dialectic user modeling            |
+--------------------------------------------------------+
| Skills     | agentskills.io open standard              |
|            | Auto-created from experience              |
|            | Skills Hub: community-contributed         |
+--------------------------------------------------------+
| MCP        | MCP client — connects to any MCP server   |
| Platform   | 15+ messaging adapters: Telegram, Discord,|
| Gateway    |   Slack, WhatsApp, Signal, Matrix,        |
|            |   Mattermost, Email, SMS, DingTalk, etc.  |
+--------------------------------------------------------+
| Tools      | 61 tools, 52 toolsets                     |
|            | Web search, browser automation, vision,   |
|            | image gen, TTS, file ops, code execution  |
+--------------------------------------------------------+
| Subagents  | Built-in: delegate_tool.py spawns         |
|            |   isolated subagents for parallel work   |
+--------------------------------------------------------+
| Headless   | --yolo flag: bypass all approval prompts |
| Flags      |   (safe inside Kata+Firecracker MicroVM) |
+--------------------------------------------------------+
```

#### EdgeCore CodingAgentDeployment (Hermes Agent)

```yaml
# Deploy Hermes Agent on EdgeCore as a headless Category 1 agent
apiVersion: edgecore.io/v1
kind: CodingAgentDeployment
metadata:
  name: hermes-agent
  namespace: agents
spec:
  agent:
    type: hermes-agent
    image: ghcr.io/nousresearch/hermes-agent:v0.12.0
    binary: /usr/local/bin/hermes
    # Start in API server mode — receives tasks via HTTP
    entrypoint:
      - "hermes"
      - "gateway"
      - "--platform=api_server"
      - "--port=8080"
      - "--yolo"            # bypass approval prompts — MicroVM handles isolation
  workspace:
    ref: company-repo-workspace
  shellPolicy:
    allowedCommands: [git, bash, python3, make, npm, pip, uv, pytest, ruff]
    # Egress depends on chosen LLM provider (only one needed):
    networkEgress:
      - {host: "api.anthropic.com",         port: 443}
      - {host: "openrouter.ai",             port: 443}
      - {host: "portal.nousresearch.com",   port: 443}
      - {host: "api.github.com",            port: 443}
  credentials:
    # Inject whichever provider key is in use — Hermes detects automatically
    - name: anthropic-key
      envKey: ANTHROPIC_API_KEY
      secretRef: {name: hermes-credentials, key: anthropic-api-key}
    - name: openrouter-key
      envKey: OPENROUTER_API_KEY
      secretRef: {name: hermes-credentials, key: openrouter-api-key}
  contextFiles:
    # Injected by the platform operator — shapes every Hermes session
    - mountPath: /workspace/AGENTS.md
      configMapRef: {name: hermes-project-context}
    - mountPath: /workspace/SOUL.md
      configMapRef: {name: hermes-persona}
  session:
    mode: headless
    apiPort: 8080
  memory:
    # Mount a persistent PVC for Hermes' SQLite state + memory files
    persistent: true
    mountPath: /root/.hermes
    storageRef: hermes-memory-pvc   # PersistentVolumeClaim
  resources:
    requests: {cpu: "2", memory: "4Gi"}
    limits:   {cpu: "8", memory: "16Gi"}
```

#### AGENTS.md Project Context File

EdgeCore injects an `AGENTS.md` file into every workspace — this is how the platform conveys project rules to Hermes without code changes:

```markdown
# EdgeCore Project Context

This is the EdgeCore platform — Kubernetes-native AI Agent Platform (Apache 2.0).
Current date: {{DATE}}. Repository: {{REPO_URL}}

## Working rules
- Credentials: always use ESO SecretRef, never hardcoded values
- OPA policy: files in /policy/ — run `opa test ./policy` before committing
- Tests: run `make test` before every commit; CI must be green
- CRDs: 18 core CRDs — never modify schemas without updating corresponding docs
- PR titles: "[Component] Brief description of change"
- Git: sign commits with `git commit -s`; branch from main for all changes

## Provider routing
- LLM Gateway: ${LLM_GATEWAY_URL} — preferred for self-hosted models
- Your LLM credentials are injected as environment variables by the platform

## Toolsets
- Prefer the `file_tools` and `terminal` toolsets for code changes
- Use `delegate` to spawn subagents for parallel workstreams
```

#### Headless invocation patterns

```bash
# Pattern 1: API server mode (recommended for EdgeCore integration)
# Hermes starts an HTTP server on port 8080; EdgeCore routes tasks to it
hermes gateway --platform=api_server --port=8080 --yolo

# Pattern 2: Batch runner (offline trajectory generation)
python batch_runner.py \
  --prompt "Refactor the auth middleware to use JWT from EdgeCore" \
  --output /workspace/trajectories/task-001.jsonl \
  --model anthropic/claude-opus-4-5

# Pattern 3: ACP (IDE-facing stdio/JSON-RPC)
# NOTE: ACP is the IDE integration protocol for VS Code/Zed/JetBrains.
# It is NOT the same as A2A (Linux Foundation Agent-to-Agent protocol).
# For inter-agent communication within EdgeCore, use A2A (see §7).
hermes acp      # Exposes Hermes as an ACP agent on stdio/JSON-RPC
```

#### ACP vs A2A disambiguation

```
Protocol comparison

+---------------------------+---------------------------+
| ACP (Hermes internal)     | A2A (EdgeCore standard)   |
+---------------------------+---------------------------+
| stdio / JSON-RPC          | HTTP + SSE / JSON         |
| IDE-to-agent              | Agent-to-agent            |
| VS Code, Zed, JetBrains   | Any EdgeCore agent pair   |
| Hermes-specific protocol  | Linux Foundation v1.0.0   |
| Used for: editor tasks    | Used for: orchestration   |
+---------------------------+---------------------------+

On EdgeCore: Hermes Agent uses A2A for inter-agent communication.
ACP is only relevant when using Hermes as a VS Code/IDE extension.
```

**Official resources:**
- Website: [hermes-agent.nousresearch.com](https://hermes-agent.nousresearch.com/)
- Docs: [hermes-agent.nousresearch.com/docs](https://hermes-agent.nousresearch.com/docs/)
- Repo: [github.com/NousResearch/hermes-agent](https://github.com/NousResearch/hermes-agent)
- Architecture: [hermes-agent.nousresearch.com/docs/developer-guide/architecture](https://hermes-agent.nousresearch.com/docs/developer-guide/architecture)
- ACP internals: [hermes-agent.nousresearch.com/docs/developer-guide/acp-internals](https://hermes-agent.nousresearch.com/docs/developer-guide/acp-internals)
- Skills Hub: [agentskills.io](https://agentskills.io/)
- Install: `curl -fsSL https://raw.githubusercontent.com/NousResearch/hermes-agent/main/scripts/install.sh | bash`

---


## 4. Category 3: External API Agent Proxies

Some agents live outside the cluster but can be accessed via HTTP. The `AgentProxyBinding` CRD creates a proxied endpoint that translates EdgeCore auth to the external agent's auth.

### 4.1 AgentProxyBinding CRD

```yaml
apiVersion: edgecore.io/v1
kind: AgentProxyBinding
metadata:
  name: external-agent-proxy
  namespace: agents
spec:
  # Target: external agent API
  target:
    url: "https://external-agent.example.com/api/v1"
    authType: bearer              # bearer | api-key | oauth2 | none
    credentialRef:
      name: external-agent-key
      namespace: agents
      key: api-key

  # Inbound: EdgeCore-compatible endpoint exposed to platform users
  inbound:
    path: /agents/external
    protocols:
      - openai-chat-completions
      - a2a

  # Auth translation: EdgeCore JWT -> external agent auth
  authTranslation:
    # Pass user identity as header (downstream honors it or not)
    injectUserHeaders:
      X-User-ID: "${session.user_id}"
      X-User-Groups: "${session.groups}"

  # Access control
  accessPolicyRef:
    name: external-agent-policy
    namespace: agents

  # Rate limiting
  rateLimit:
    requestsPerMinute: 10
    requestsPerDay: 200
```

---

## 5. Security: The BYOA Threat Model

BYOA agents introduce unique threats because they:
1. Execute arbitrary shell commands
2. Write to filesystems
3. Make outbound network calls to third-party LLM APIs
4. Operate with long-running sessions

```
BYOA Threat Model and Mitigations

Threat                          | Mitigation
--------------------------------|------------------------------------------
Shell injection via LLM output  | shellPolicy.allowedCommands whitelist;
                                | deniedPatterns regex; no shell=True;
                                | args as list, never string concatenation
Credential exfiltration         | API keys in ESO tmpfs env vars;
                                | network egress restricted to allowlist;
                                | agent binary cannot read /etc/ssl or host mounts
Workspace contamination         | Per-session git branch isolation;
                                | workspace.isolation.perSession=true;
                                | cleanup enforced by operator on session end
Prompt injection via codebase   | Agent cannot escalate its own credentials;
                                | credentials are AGENT_USER_* (read-only env);
                                | OPA evaluates every tool call with original policy
Cross-tenant workspace access   | AgentWorkspace.accessPolicy; namespace isolation;
                                | workspace bound to session token's tenant_id
LLM API cost runaway            | session.maxDurationSeconds cap;
                                | LLM Gateway rate limiting per session;
                                | cost alert on AgentCatalogEntry.sloRef
Artifact exfiltration           | All artifact uploads require platform bearer token;
                                | artifacts.sinkRef is platform-managed, not user-supplied
Supply chain: agent image       | Agent images built and signed by EdgeCore CI;
                                | Kyverno policy: only signed images in CodingAgentDeployment
```

**Identity propagation in BYOA sessions**:
```
User JWT
  │
  │ Gateway validates JWT
  │ OPA: can this user invoke this CodingAgentDeployment?
  │
  ▼
AgentSession created:
  AGENT_USER_ID=alice-uuid
  AGENT_USER_EMAIL=alice@company.com
  AGENT_USER_GROUPS=developers,platform-ai
  AGENT_SESSION_ID=ses_01JVZXX

  All injected at container start.
  Agent binary reads env vars.
  Git commits use user's email: git config user.email ${AGENT_USER_EMAIL}
  PR created on behalf of alice, not "edgecore-bot"
  Audit log: {user: alice, agent: claude-code, session: ses_01JVZXX, ...}
```

For the full security model, see [Security & Identity](../08-security-and-identity/01-security-and-identity.md). For delegated credentials, see [Delegated Auth](../14-delegated-auth/01-delegated-auth.md).

---

## 6. Multi-Agent Orchestration with BYOA Agents

BYOA agents become callable sub-agents via A2A once they are registered in the `AgentCatalog`. An ADK orchestrator can delegate a coding task to Claude Code exactly as it would delegate to a LangGraph sub-agent.

```
Multi-Agent Orchestration with BYOA

ADK Orchestrator (Python, in Kata MicroVM)
  |
  | 1. User: "Research the best JWT library and implement it in our auth service"
  | 2. Orchestrator decomposes: research + implement are two separate tasks
  |
  +-- A2A tasks/send --> Research Agent (LangGraph)
  |                      "Find the 3 best Python JWT libraries for 2026"
  |                      <-- result: {library: "python-jose", rationale: "..."}
  |
  +-- A2A tasks/send --> Claude Code Agent (CodingAgentDeployment)
  |   payload: {
  |     task: "Implement JWT validation using python-jose in src/auth/jwt.py",
  |     context: research_result,
  |     workspace: "company-repo-workspace"
  |   }
  |   <-- result: {pr_url: "github.com/.../pull/42", diff: "..."}
  |
  +-- A2A tasks/send --> Evaluation Agent (AgentEvalJob)
  |   "Review the PR diff for security vulnerabilities"
  |   <-- result: {passed: true, notes: "..."}
  |
  Orchestrator returns: "Implemented JWT validation. PR #42 created."

The user never touches the terminal. The full workflow — research, code, review —
runs under governance, with the user's identity attributed to every step.
```

**A2A registration** — `CodingAgentDeployment` exposes its A2A endpoint:
```yaml
# Claude Code is registered as an A2A agent:
spec:
  session:
    mode: headless
    a2aEndpoint:
      path: /agents/claude-code
      agentCard:
        name: "Claude Code Developer"
        description: "Autonomous coding agent: reads codebase, edits files, creates PRs"
        capabilities:
          streaming: true
          pushNotifications: true
        skills:
          - id: implement-feature
            name: "Implement Feature"
            description: "Implement a new feature given a specification"
          - id: fix-bug
            name: "Fix Bug"
            description: "Locate and fix a bug given error output or description"
          - id: write-tests
            name: "Write Tests"
            description: "Generate unit and integration tests for existing code"
```

---

## 7. Comparison with SOTA BYOA Support (May 2026)

| Capability | EdgeCore | AWS Bedrock AgentCore | Google Agent Engine | LangGraph Platform |
|------------|----------|----------------------|--------------------|--------------------|
| CLI coding agent isolation (MicroVM) | ✅ Kata+Firecracker | ❌ Container-only | ❌ Container-only | ❌ Container-only |
| Claude Code first-class support | ✅ CodingAgentDeployment | ❌ Custom integration | ❌ Custom integration | ❌ Custom integration |
| OpenAI Codex CLI first-class | ✅ | ❌ | ❌ | ❌ |
| GitHub Copilot CLI first-class | ✅ | ❌ | ❌ | ❌ |
| Pi (pi.dev) first-class | ✅ | ❌ | ❌ | ❌ |
| **Hermes Agent first-class** | **✅** | ❌ | ❌ | ❌ |
| **OpenClaw first-class** | **✅** | ❌ | ❌ | ❌ |
| Self-hosted LLM (Llama, Mistral, Qwen) | ✅ ModelCatalogEntry + vLLM | ❌ AWS models only | ✅ Vertex AI | ❌ |
| Credential injection (no hardcoding) | ✅ ESO tmpfs | Partial (Secrets Manager) | Partial | ❌ |
| Per-session workspace isolation | ✅ git branch + cleanup | ❌ | ❌ | ❌ |
| User identity attributed to PRs | ✅ AGENT_USER_EMAIL injection | ❌ | ❌ | ❌ |
| Catalog-registered for A2A | ✅ | ❌ | ❌ | ❌ |
| OTel observability per tool call | ✅ | Partial | Partial | Partial |
| Shell policy / egress control | ✅ OPA + allowlist | ❌ | ❌ | ❌ |
| Data sovereignty (on-prem) | ✅ | ❌ SaaS only | ❌ SaaS only | ✅ self-hostable |

---

## 8. Frequently Asked Questions

**Q: Can I run Claude Code against a private GitHub Enterprise instance?**
> Yes. Set `shellPolicy.networkEgress` to allow your GitHub Enterprise hostname, and inject a Personal Access Token via `credentials.envKey: GH_TOKEN`. Claude Code uses the GH_TOKEN for all git operations automatically.

**Q: Can I run two coding agents in parallel on the same codebase?**
> Yes, but they must use separate `AgentWorkspace` instances with `isolation.perSession: true`. Each gets its own git branch. The operator handles branch creation and cleanup. Merge conflicts are resolved by the PR review process — the platform does not auto-merge.

**Q: How do I prevent Claude Code from pushing to main directly?**
> The platform injects branch policy via the `artifacts.autoPR.targetBranch` field and the `CLAUDE.md` instruction file. Additionally, configure branch protection rules on your GitHub repo. The `shellPolicy.deniedPatterns` can explicitly deny `git push origin main`.

**Q: Can I use a local LLM (Llama, Mistral, Qwen) as the brain inside a LangGraph agent?**
> Yes. Register any vLLM- or Ollama-served model as a `ModelCatalogEntry` in the LLM Gateway, then select it via the LiteLLM proxy: `model="litellm/<your-model-name>"`. No LangGraph-specific code changes are needed.

**Q: Can Pi drive Claude Code (meta-agent scenario)?**
> Yes. Pi can use its TypeScript extension system to make A2A calls to Claude Code running as a `CodingAgentDeployment`. This enables a "meta-agent" pattern: Pi reasons about the high-level task, delegates implementation to Claude Code, reviews the diff, and synthesizes a final response.

**Q: What is the cost model for running Claude Code on EdgeCore?**
> Claude Code costs depend on the Anthropic subscription tier or API usage. EdgeCore's LLM Gateway cost tracking attributes all token consumption to the `tenant_id` and `cost-center` fields in the `CodingAgentDeployment`. Set `session.maxDurationSeconds` and configure LLM Gateway rate limits to cap per-session cost.

---

## 9. Official Resources

| Agent / Tool | Official Docs | Repo | Notes |
|-------------|---------------|------|-------|
| Claude Code | [code.claude.com](https://code.claude.com/) | [anthropics/claude-code](https://github.com/anthropics/claude-code) | Requires Anthropic subscription or API key |
| Claude Code Overview | [docs.anthropic.com/en/docs/claude-code/overview](https://docs.anthropic.com/en/docs/claude-code/overview) | — | Architecture + API |
| OpenAI Codex CLI | [developers.openai.com/codex](https://developers.openai.com/codex) | [github.com/openai/codex](https://github.com/openai/codex) | Apache-2.0, written in Rust |
| GitHub Copilot CLI | [docs.github.com/en/copilot](https://docs.github.com/en/copilot/github-copilot-in-the-cli/) | — | Requires GitHub Copilot subscription |
| Pi (pi.dev) | [pi.dev/docs](https://pi.dev/docs) | [github.com/badlogic/pi-mono](https://github.com/badlogic/pi-mono) | MIT, provider-agnostic |
| **Hermes Agent** | **[hermes-agent.nousresearch.com/docs](https://hermes-agent.nousresearch.com/docs/)** | **[NousResearch/hermes-agent](https://github.com/NousResearch/hermes-agent)** | **v0.12.0 · MIT · 127k stars · Category 1 CLI/Server Agent** |
| Hermes Agent Architecture | [hermes-agent.nousresearch.com/docs/developer-guide/architecture](https://hermes-agent.nousresearch.com/docs/developer-guide/architecture) | — | Core subsystems, agent loop, ACP |
| Hermes Agent ACP Internals | [hermes-agent.nousresearch.com/docs/developer-guide/acp-internals](https://hermes-agent.nousresearch.com/docs/developer-guide/acp-internals) | — | IDE integration via stdio/JSON-RPC |
| agentskills.io | [agentskills.io](https://agentskills.io/) | — | Open standard for Hermes skills; community hub |
| Honcho (user modeling) | [github.com/plastic-labs/honcho](https://github.com/plastic-labs/honcho) | [plastic-labs/honcho](https://github.com/plastic-labs/honcho) | Dialectic user modeling used by Hermes Agent |
| **OpenClaw** | **[openclaw.ai](https://openclaw.ai/)** | **[openclaw/openclaw](https://github.com/openclaw/openclaw)** | **MIT · personal AI daemon · Node.js · OpenAI/GitHub/NVIDIA-backed** |
| OpenClaw Docs | [docs.openclaw.ai](https://docs.openclaw.ai/getting-started) | — | Getting started, channels, skills |
| ClawHub (skills) | [clawhub.ai](https://clawhub.ai/) | — | Community skills marketplace for OpenClaw |
| A2A Protocol | [github.com/a2aproject/A2A](https://github.com/a2aproject/A2A) | — | v1.0.0 (LF), agent-to-agent protocol |
| MCP Protocol | [modelcontextprotocol.io](https://modelcontextprotocol.io/) | — | 2025-11-25 baseline |
