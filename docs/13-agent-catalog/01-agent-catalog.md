# Agent Catalog: Governance and Discovery

> **Cross-refs:** [Manifesto](../../MANIFESTO.md) | [SOTA Assessment](../00-sota-assessment/01-sota-assessment.md) | [Architecture](../03-architecture/01-architecture-overview.md) | [Agent Frameworks](../04-agent-frameworks/01-agent-frameworks.md) | [Gateway & Protocols](../06-gateway-and-protocols/01-gateway-and-protocols.md) | [Memory & State](../07-memory-and-state/01-memory-and-state.md) | [Security & Identity](../08-security-and-identity/01-security-and-identity.md) | [Delegated Auth](../14-delegated-auth/01-delegated-auth.md) | [Agent Exposition](../12-agent-exposition/01-agent-exposition.md) | [Observability](../09-observability/01-observability.md) | [Evaluation](../16-evaluation/01-evaluation.md) | [Roadmap](../10-roadmap/01-roadmap.md) | [**BYOA Guide**](../18-byoa/01-byoa.md)

---

## 1. WHY: An Agent Nobody Can Find Doesn't Exist

An agent platform without a catalog is a warehouse with no inventory. After deploying the tenth agent, the following questions become unanswerable without tribal knowledge:

```
Who built this agent, and when was it last updated?
Is there already an agent that does web search with citations?
Which agents does the HR workflow depend on?
What happens to downstream agents when research-agent is deprecated?
Which agents have access to the compensation database?
Which agents have never been invoked in 90 days and can be decommissioned?
```

A catalog makes these questions **trivially answerable**. Without one, governance is theater.

The problem has three failure modes seen across enterprise AI deployments as of May 2026:

```
Failure 1: Agent sprawl
  Teams create agents independently. No shared registry.
  The "new HR intake agent" duplicates 80% of the "employee-onboarding agent".
  Both are maintained, both diverge, both have bugs.
  Fix: catalog as the gate to deployment. You register or you don't ship.

Failure 2: Silent capability overlap with no semantic match
  Team A has a "research-agent", Team B has a "literature-search-bot".
  Same capability, different names.
  String-search finds nothing. Semantic search on skills finds the duplicate.
  Fix: skill-based discovery (pgvector embedding on skill descriptions).

Failure 3: Governance without inventory
  Security audit: "Which agents have access to the payroll API?"
  Answer with no catalog: run grep across 30 Helm charts.
  Answer with catalog: SELECT * FROM agents WHERE tool_binding LIKE 'payroll%'
  Fix: catalog as the governance control plane, not just a README.
```

### 1.1 SOTA Reference: What Google Agent Registry Got Right (April 2026)

Google's Agent Registry (GA April 2026, part of Gemini Enterprise Agent Platform) established the design space:

| Concept | What It Solved |
|---------|---------------|
| Centralized registry (agents + MCP servers + endpoints) | Single source of truth for all AI resources |
| Separate read/write resources (`Service` to write, `Agent` to query) | Immutable catalog entries; consumers see consistent view |
| Skills from A2A Agent Cards (automatic extraction) | Semantic discovery without manual metadata entry |
| Bindings (source agent -> target resource) | Explicit dependency graph; know what uses what |
| Agent principal (IAM/SPIFFE identity bound to agent) | Identity is a catalog attribute, not an afterthought |
| Semantic governance policies | Intent-matching on top of rule-based access |

EdgeCore's Agent Catalog adopts all five concepts and extends them for Kubernetes-native operation.

### 1.2 First Principles

**P1 — An unregistered agent is invisible to the platform.** The catalog is the gate. `AgentDeployment` without a corresponding `AgentCatalogEntry` cannot receive traffic from the Exposition Gateway, cannot be invoked by orchestrators, and is excluded from governance audits. This is the platform's version of "if it's not in source control, it doesn't exist".

**P2 — Skills, not names, are the unit of discovery.** "research-agent" is a name. "Performs web search with citation generation and source credibility scoring for academic papers" is a skill. Orchestrators and humans search by capability, not by name. Skills are embedded (pgvector) and searched semantically.

**P3 — The catalog is the single source of truth (DRY).** Agent metadata is stored once in `AgentCatalogEntry`. Every system that needs it — the Exposition Gateway (for `GET /v1/models`), orchestrators (for skill matching), OPA (for governance audits), Grafana (for service maps), the audit trail — reads from the catalog. No duplication.

**P4 — Discovery and governance share the same data model (DRY).** What you register for discovery is exactly what you govern. The same `AgentCatalogEntry` that serves skill search also carries ownership, cost center, compliance tags, and tool dependency declarations. One schema, two consumers.

**P5 — Agents self-describe via A2A Agent Cards.** The catalog operator reads `/.well-known/agent.json` automatically. Manual entry is the fallback for non-A2A legacy agents. Self-description is the default; manual override is the exception.

---

## 2. The Three Catalog Functions

```
Agent Catalog — Three Functions

+--------------------+    +--------------------+    +--------------------+
| Function 1         |    | Function 2         |    | Function 3         |
| Discovery          |    | Governance         |    | Dependency Graph   |
|                    |    |                    |    |                    |
| "Find an agent     |    | "Who owns this?    |    | "What breaks if    |
| that can do X"     |    | Who can call it?   |    | I retire this?"    |
|                    |    | Is it compliant?"  |    |                    |
| Skill search       |    | Owner, cost center |    | AgentBinding CRD   |
| pgvector embed     |    | Compliance labels  |    | Upstream/downstream|
| Tag-based filter   |    | Lifecycle state    |    | Impact analysis    |
+--------------------+    +--------------------+    +--------------------+
         |                         |                         |
         v                         v                         v
+------------------------------------------------------------------+
|                     AgentCatalogEntry CRD                        |
|  (single source of truth for all three functions)                |
+------------------------------------------------------------------+
         |
         | Reads from
         v
+--------------------+    +--------------------+    +--------------------+
| A2A Agent Card     |    | AgentDeployment    |    | Manual spec        |
| /.well-known/      |    | (K8s operator      |    | (for legacy or     |
| agent.json         |    | auto-sync)         |    | external agents)   |
+--------------------+    +--------------------+    +--------------------+
```

---

## 3. AgentCatalogEntry CRD

`AgentCatalogEntry` is the canonical record for an agent in EdgeCore. It is the single source of truth for discovery, governance, and dependency tracking.

```yaml
apiVersion: edgecore.io/v1
kind: AgentCatalogEntry
metadata:
  name: research-agent
  namespace: catalog              # all catalog entries in one namespace
  labels:
    edgecore.io/team: platform-ai
    edgecore.io/cost-center: "7423"
    edgecore.io/compliance: gdpr-compliant
    edgecore.io/data-classification: internal
spec:
  # ---------------------------------------------------------------
  # Identity: who is this agent
  # ---------------------------------------------------------------
  identity:
    # Immutable URN — survives renames, cluster migrations
    urn: "urn:agent:edgecore:clusters:prod:namespace:agents:research-agent"
    # Reference to the running deployment (optional — can register external agents too)
    deploymentRef:
      name: research-agent
      namespace: agents
    # A2A Agent Card URL (catalog operator reads this automatically)
    agentCardUrl: https://agents.company.com/agents/research/.well-known/agent.json
    version: "1.4.2"
    releaseChannel: stable         # stable | beta | alpha
    framework: langgraph            # langgraph | adk | crewai | strands | custom

  # ---------------------------------------------------------------
  # Skills: what can this agent do (primary discovery surface)
  # ---------------------------------------------------------------
  skills:
    - id: web-search-citations
      name: "Web Search with Citation Generation"
      description: >
        Performs multi-step web searches, evaluates source credibility,
        and generates APA/MLA/Chicago citations. Supports academic databases
        (ArXiv, PubMed, Semantic Scholar) and general web search.
      tags: ["web-search", "citations", "research", "academic", "information-retrieval"]
      examples:
        - "Find the 10 most cited papers on RAG architectures from 2025"
        - "What is the current consensus on transformer scaling laws?"
        - "Summarize recent news about large language model safety"
      inputModes: ["text/plain", "text/markdown"]
      outputModes: ["text/markdown", "application/json"]

    - id: document-summarization
      name: "Long-Document Summarization"
      description: >
        Summarizes documents up to 500k tokens using hierarchical chunking.
        Preserves key arguments, figures, and citations.
        Outputs executive summary, detailed summary, or structured JSON.
      tags: ["summarization", "documents", "pdf", "long-context"]
      examples:
        - "Summarize this 200-page annual report"
        - "Extract key findings from this research paper"
      inputModes: ["text/plain", "application/pdf"]
      outputModes: ["text/markdown", "application/json"]

  # ---------------------------------------------------------------
  # Capabilities (from A2A Agent Card)
  # ---------------------------------------------------------------
  capabilities:
    streaming: true
    pushNotifications: false
    stateTransitionHistory: true
    maxConcurrentTasks: 10
    maxTaskDurationMinutes: 30

  # ---------------------------------------------------------------
  # Ownership and governance metadata
  # ---------------------------------------------------------------
  ownership:
    team: platform-ai
    owner: alice@company.com          # primary owner
    backupOwner: bob@company.com
    slackChannel: "#platform-ai-agents"
    runbook: https://wiki.company.com/agents/research-agent
    costCenter: "7423"

  # ---------------------------------------------------------------
  # Lifecycle state
  # ---------------------------------------------------------------
  lifecycle:
    state: active                     # draft | active | deprecated | retired
    promotedAt: "2026-01-15T00:00:00Z"
    deprecationNotice: null
    # Deprecation example:
    # state: deprecated
    # deprecationNotice: "Replaced by research-agent-v2. Migrate by 2026-09-01."
    # retirementDate: "2026-09-01"

  # ---------------------------------------------------------------
  # Tool dependencies (what this agent calls)
  # ---------------------------------------------------------------
  toolDependencies:
    - type: cli-tool
      name: cli-anything-exa
      namespace: tools
      required: true
      purpose: "Primary web search tool"
    - type: cli-tool
      name: cli-anything-arxiv
      namespace: tools
      required: true
      purpose: "Academic paper retrieval"
    - type: mcp-server
      name: brave-search-mcp
      namespace: tools
      required: false
      purpose: "Fallback web search"

  # ---------------------------------------------------------------
  # Agent dependencies (which orchestrators or agents call this one)
  # Note: this is populated automatically by catalog operator watching AgentBinding resources
  # ---------------------------------------------------------------
  # calledBy: []   <- read-only, populated by operator

  # ---------------------------------------------------------------
  # Compliance and data handling
  # ---------------------------------------------------------------
  compliance:
    dataClassification: internal      # public | internal | confidential | restricted
    gdprApplicable: true
    dataRetentionDays: 90
    allowedRegions: ["eu-west-1", "eu-central-1"]
    piiHandling: redact               # redact | log-only | none
    auditLevel: full                  # full | summary | none

  # ---------------------------------------------------------------
  # Exposition references (SRP: discovery metadata only).
  # HOW the agent is exposed (routing, rate limits, session config)
  # is the concern of AgentExpositionBinding (doc 12).
  # This block is WHAT is exposed — discoverable metadata + references.
  # ---------------------------------------------------------------
  exposition:
    # Human-readable alias for catalog search and GET /v1/models
    modelAlias: "research-agent-v1"
    displayName: "Research Agent"
    description: "Deep web research with citations and source verification"
    surfaces: [openwebui, developer-api, slack]
    # References to AgentExpositionBinding CRDs — one per surface.
    # The binding controls routing, rate limits, session affinity, and auth.
    bindingRefs:
      - name: "research-agent-openwebui"      # AgentExpositionBinding for OpenWebUI surface
        namespace: "agents"
      - name: "research-agent-developer-api"   # AgentExpositionBinding for developer API surface
        namespace: "agents"

  # ---------------------------------------------------------------
  # SLO targets (read by Grafana alert rules)
  # ---------------------------------------------------------------
  slo:
    latencyP99Ms: 30000               # 30 seconds at P99
    errorRatePercent: 1.0
    availabilityPercent: 99.5
```

### 3.1 SOLID Design of AgentCatalogEntry

**Single Responsibility:** `AgentCatalogEntry` is about *what the agent is* and *what it can do*. Authorization (who can call it) is in `AgentAccessPolicy` (doc 12). Deployment topology is in `AgentDeployment` (doc 3). Observability is in Grafana dashboards (doc 9). Three separate CRDs, three separate concerns.

**Open/Closed:** `spec.extensions` (not shown) is an unstructured map for future fields without breaking the schema. Teams can annotate entries with domain-specific metadata.

**Liskov:** Any agent framework (LangGraph, ADK, CrewAI, custom) can be represented identically. The CRD is framework-agnostic.

**Interface Segregation:** Three read-only views expose only relevant fields:
- Discovery view: `urn`, `skills`, `capabilities`, `modelAlias`
- Governance view: `ownership`, `lifecycle`, `compliance`, `toolDependencies`
- Operational view: `slo`, `deploymentRef`, `version`, `lifecycle.state`

**Dependency Inversion:** Consumers (Exposition Gateway, orchestrators, OPA) depend on `AgentCatalogEntry` (the abstraction), not on `AgentDeployment` details. The catalog is the stable interface.

---

## 4. A2A Agent Card: The Self-Description Protocol

Every agent exposes its own `AgentCard` at `/.well-known/agent.json`. The catalog operator reads this automatically when an `AgentDeployment` is created. Manual override is possible.

### 4.1 Agent Card Schema

```json
{
  "name": "Research Agent",
  "description": "Performs multi-step web research with citation generation and source credibility scoring",
  "url": "https://agents.company.com/agents/research",
  "provider": {
    "organization": "Platform AI Team",
    "url": "https://wiki.company.com/platform-ai"
  },
  "version": "1.4.2",
  "documentationUrl": "https://wiki.company.com/agents/research-agent",
  "capabilities": {
    "streaming": true,
    "pushNotifications": false,
    "stateTransitionHistory": true
  },
  "authentication": {
    "schemes": ["Bearer"],
    "credentials": null
  },
  "defaultInputModes": ["text/plain", "text/markdown"],
  "defaultOutputModes": ["text/markdown", "application/json"],
  "skills": [
    {
      "id": "web-search-citations",
      "name": "Web Search with Citation Generation",
      "description": "Performs multi-step web searches and generates APA/MLA citations. Supports ArXiv, PubMed, and general web.",
      "tags": ["web-search", "citations", "research", "academic"],
      "examples": [
        "Find the 10 most cited papers on RAG architectures from 2025",
        "Summarize recent news about LLM safety"
      ],
      "inputModes": ["text/plain"],
      "outputModes": ["text/markdown", "application/json"]
    },
    {
      "id": "document-summarization",
      "name": "Long-Document Summarization",
      "description": "Summarizes documents up to 500k tokens using hierarchical chunking",
      "tags": ["summarization", "documents", "long-context"],
      "examples": ["Summarize this 200-page annual report"]
    }
  ]
}
```

### 4.2 Agent Card Hosting in EdgeCore

Every `AgentDeployment` exposes its Agent Card automatically via the EdgeCore agent sidecar:

```python
# edgecore-agent-sidecar/card_server.py
# Injected as a sidecar into every AgentDeployment pod.
# Reads AgentCatalogEntry and serves it as the A2A-compliant AgentCard.

from fastapi import FastAPI
import httpx, os

app = FastAPI()

@app.get("/.well-known/agent.json")
async def agent_card():
    """
    Serves the A2A AgentCard. Content sourced from AgentCatalogEntry.
    The sidecar is the bridge between the K8s catalog and the A2A discovery protocol.
    """
    entry_name = os.environ["AGENT_CATALOG_ENTRY_NAME"]
    entry_ns   = os.environ["AGENT_CATALOG_ENTRY_NAMESPACE"]
    
    # Read from K8s API (in-cluster)
    entry = await k8s_client.get_custom_resource(
        group="edgecore.io", version="v1",
        plural="agentcatalogentries",
        name=entry_name, namespace=entry_ns,
    )
    
    # Map AgentCatalogEntry to A2A AgentCard format
    return {
        "name":        entry["spec"]["ownership"]["team"] + " / " + entry["metadata"]["name"],
        "description": entry["spec"]["exposition"]["description"],
        "url":         f"https://agents.company.com{entry['spec']['exposition'].get('path', '')}",
        "version":     entry["spec"]["identity"]["version"],
        "capabilities": entry["spec"]["capabilities"],
        "skills":      entry["spec"]["skills"],
        "authentication": {"schemes": ["Bearer"]},
        "defaultInputModes":  ["text/plain", "text/markdown"],
        "defaultOutputModes": ["text/markdown", "application/json"],
    }
```

---

## 5. Catalog Operator: Automatic Registration

The `EdgeCoreAgentCatalogOperator` watches `AgentDeployment` resources and automatically creates or syncs `AgentCatalogEntry` objects. This is the Kubernetes-native equivalent of Google Agent Registry's automatic registration.

```
Catalog Operator Flow

AgentDeployment created/updated
         |
         v
Operator detects change
         |
         v
Fetch AgentCard from /.well-known/agent.json
(waits up to 120s for pod readiness)
         |
    Found?
   /       \
 Yes        No (non-A2A agent or timeout)
  |              |
  v              v
Extract skills   Create minimal entry
from AgentCard   (deploymentRef only,
                  skills: [], lifecycle: draft)
                  (team must complete manually)
         |
         v
Create/update AgentCatalogEntry in "catalog" namespace
         |
         v
Emit OTel event: catalog.agent.registered / catalog.agent.updated
         |
         v
pgvector index updated: embed skill descriptions
(async, via catalog-indexer job)
```

### 5.1 Skill Embedding for Semantic Search

Skills are embedded into pgvector at registration time and updated on every catalog entry change. This enables natural-language skill discovery by orchestrators.

```python
# edgecore/catalog/indexer.py

async def index_agent_skills(entry: AgentCatalogEntry):
    """
    Embed skill descriptions into pgvector for semantic search.
    Called by catalog operator on every AgentCatalogEntry upsert.
    """
    async with asyncpg.connect(POSTGRES_DSN) as conn:
        for skill in entry.spec.skills:
            # Combine name, description, tags, and examples into one embedding text
            embedding_text = "\n".join([
                f"Skill: {skill.name}",
                f"Description: {skill.description}",
                f"Tags: {', '.join(skill.tags)}",
                f"Examples: {'; '.join(skill.examples or [])}",
            ])
            embedding = await openai_client.embeddings.create(
                model="text-embedding-3-small",
                input=embedding_text,
            )
            await conn.execute("""
                INSERT INTO agent_skill_embeddings
                    (agent_urn, skill_id, embedding, raw_text, updated_at)
                VALUES ($1, $2, $3, $4, now())
                ON CONFLICT (agent_urn, skill_id) DO UPDATE
                    SET embedding=EXCLUDED.embedding,
                        raw_text=EXCLUDED.raw_text,
                        updated_at=now()
            """, entry.spec.identity.urn, skill.id,
                embedding.data[0].embedding, embedding_text)
```

---

## 6. Discovery API

The catalog exposes a discovery API that both orchestrators and the Exposition Gateway consume. This is the machine-consumable surface of the catalog.

### 6.1 Skill-Based Semantic Search

```
GET /catalog/agents?skill=web+search+with+citation+generation&limit=5&lifecycle=active

Response:
{
  "agents": [
    {
      "urn":          "urn:agent:edgecore:...:research-agent",
      "name":         "Research Agent",
      "version":      "1.4.2",
      "skill_match":  {
        "skill_id":   "web-search-citations",
        "score":      0.94,            <- cosine similarity to query
        "name":       "Web Search with Citation Generation",
        "tags":       ["web-search", "citations", "academic"]
      },
      "capabilities": {"streaming": true},
      "modelAlias":   "research-agent-v1",
      "endpoint":     "https://agents.company.com/agents/research",
      "lifecycle":    "active"
    }
  ],
  "total": 1
}
```

### 6.2 Tag-Based Filtered Search

```
GET /catalog/agents?tags=citations,academic&lifecycle=active&framework=langgraph

# Returns all active LangGraph agents with both "citations" and "academic" tags
```

### 6.3 Dependency Lookup: Impact Analysis

```
GET /catalog/agents/research-agent/dependents

Response:
{
  "agent": "urn:agent:...:research-agent",
  "called_by": [
    {
      "urn":     "urn:agent:...:report-generator",
      "binding": "research-agent-binding",
      "purpose": "Fetches web sources for report generation"
    },
    {
      "urn":     "urn:agent:...:competitive-intel-agent",
      "binding": "research-binding-ci",
      "purpose": "Researches competitor announcements"
    }
  ],
  "impact": "Retiring research-agent would break 2 downstream agents."
}
```

### 6.4 Governance Query: Compliance Audit

```
GET /catalog/agents?data-classification=confidential&team=hr

# Which HR team agents handle confidential data?
# Supports security audits, GDPR inventory, data governance reviews
```

### 6.5 Orchestrator Skill Matching

An LLM-based orchestrator (e.g., LangGraph supervisor) queries the catalog to dynamically select the right sub-agent for a task:

```python
# edgecore/catalog/client.py

async def find_agents_for_task(
    task_description: str,
    user_groups: list[str],
    limit: int = 3,
) -> list[CatalogAgentResult]:
    """
    Semantic skill search + access filter.
    Orchestrators call this to dynamically select sub-agents.
    DRY: no hardcoded agent names in orchestrator code.
    """
    # 1. Semantic search by task description
    candidates = await catalog_api.search_skills(task_description, limit=limit * 2)

    # 2. Filter to agents the current user can invoke (OPA check)
    accessible = []
    for candidate in candidates:
        allowed = await opa.check("allow_list", {
            "user_groups": user_groups,
            "agent_name":  candidate.name,
        })
        if allowed and candidate.lifecycle == "active":
            accessible.append(candidate)
        if len(accessible) >= limit:
            break

    return accessible

# Usage in a LangGraph supervisor node:
async def route_task(state: GraphState) -> str:
    candidates = await find_agents_for_task(
        task_description=state["current_task"],
        user_groups=state["user"]["groups"],
    )
    # Return the best-matching agent's name as the next node
    return candidates[0].name if candidates else "fallback_agent"
```

---

## 7. AgentBinding CRD: The Dependency Graph

`AgentBinding` declares an explicit dependency from one agent to another. The catalog operator reads these bindings to populate `calledBy` in `AgentCatalogEntry`, enabling impact analysis.

```yaml
apiVersion: edgecore.io/v1
kind: AgentBinding
metadata:
  name: report-gen-uses-research
  namespace: agents
spec:
  # The calling agent (orchestrator)
  source:
    agentRef:
      name: report-generator
      namespace: agents

  # The called agent (sub-agent)
  target:
    agentRef:
      name: research-agent
      namespace: agents
    # What capability of the target is being used
    skillId: web-search-citations

  purpose: "Fetches web sources and citations for report sections"

  # Call pattern metadata (informational, used by observability)
  callPattern:
    invocationsPerReport: "3-8"     # range or single value
    criticality: required           # required | optional
    fallbackAgentRef: null          # agent to use if target is unavailable
```

The catalog operator watches `AgentBinding` resources and automatically updates `spec.calledBy` in the target `AgentCatalogEntry`. No manual maintenance.

---

## 8. Lifecycle Management

An agent in the catalog passes through four states. Lifecycle governance prevents zombie agents (deployed but forgotten) and ensures smooth deprecation.

```
Draft --> Active --> Deprecated --> Retired
  |                     |
  +-- (never promoted)  +-- (can be rolled back to Active if deprecation reverted)
```

| State | Meaning | Platform Behavior |
|-------|---------|------------------|
| `draft` | Registered but not production-ready | Not visible in `GET /v1/models`; not routable by orchestrators; can be invoked directly for testing |
| `active` | Production-ready, fully governed | Visible to authorized users; routable; audited |
| `deprecated` | Scheduled for retirement; replacement exists | Still callable; warning emitted in audit log; deprecation notice returned in responses |
| `retired` | No longer operational | Catalog entry preserved for audit history; traffic rejected with 410 Gone |

### 8.1 Deprecation Flow

```yaml
# Step 1: Mark as deprecated and publish replacement info
# kubectl edit agentcatalogentry research-agent -n catalog
spec:
  lifecycle:
    state: deprecated
    deprecationNotice: "Replaced by research-agent-v2 with 3x better latency. Migrate by 2026-09-01."
    retirementDate: "2026-09-01"
    replacementRef:
      name: research-agent-v2
      namespace: catalog

# Step 2: Catalog operator automatically:
# - Adds deprecation warning to every API response for this agent
# - Creates Grafana alert: "research-agent has active traffic, retires in 30 days"
# - Notifies owners of AgentBinding resources that depend on research-agent

# Step 3 (retirementDate reached): Catalog operator automatically:
# - Sets lifecycle.state: retired
# - Removes from GET /v1/models response
# - Exposition Gateway returns 410 Gone for all requests
```

---

## 9. Governance Views

The catalog serves three distinct governance audiences. Each view exposes only the fields relevant to that audience.

### 9.1 Platform Admin View: Full Inventory

```
GET /catalog/admin/summary

{
  "total_agents":    42,
  "by_lifecycle":    {"draft": 3, "active": 35, "deprecated": 4, "retired": 0},
  "by_team":         {"platform-ai": 12, "hr": 5, "finance": 8, ...},
  "by_framework":    {"langgraph": 18, "adk": 10, "crewai": 7, "custom": 7},
  "compliance_gaps": [
    {"agent": "finance-agent-v2", "gap": "missing data-classification label"},
    {"agent": "old-hr-bot", "gap": "no owner declared, last invoked 120 days ago"}
  ],
  "zombie_candidates": [
    {"agent": "old-hr-bot", "last_invoked": "2025-12-01", "suggestion": "retire"}
  ]
}
```

### 9.2 Security Team View: Data Access Inventory

```
GET /catalog/agents?data-classification=confidential,restricted

Returns all agents handling sensitive data, their tool dependencies,
their owning teams, and their compliance audit status.
Used for: GDPR Article 30 record of processing activities,
          security review, vendor risk assessments.
```

### 9.3 Developer View: Self-Service Discovery

```
GET /catalog/agents?skill=data+visualization&lifecycle=active

Used by developers building orchestrators.
Returns the top matching agents with skill scores, endpoints,
supported input/output formats, and example prompts.
No authentication required for discovery (agents are already OPA-filtered by access).
```

---

## 10. Self-Service Registration Workflow

The workflow for a team registering a new agent:

```
1. Team creates AgentDeployment (as usual)
   kubectl apply -f research-agent-deployment.yaml

2. Agent must expose /.well-known/agent.json
   (EdgeCore sidecar handles this automatically if AgentCatalogEntry exists)

3. Team creates AgentCatalogEntry with required fields:
   - identity.deploymentRef
   - ownership.owner, ownership.team, ownership.costCenter
   - lifecycle.state: draft
   - compliance.dataClassification
   - At least one skill

4. Catalog operator validates entry and fetches Agent Card
   (or auto-creates draft entry if agent has Agent Card)

5. Team promotes to active after internal review:
   kubectl patch agentcatalogentry research-agent -n catalog \
     --type merge -p '{"spec":{"lifecycle":{"state":"active"}}}'

6. Agent becomes discoverable and routable.

7. AgentBinding resources created for all downstream dependencies.
```

### 10.1 Mandatory Fields for Active Promotion

Before the catalog operator promotes a draft entry to active, it validates:

```yaml
required_for_active:
  - spec.identity.deploymentRef             # must be running
  - spec.identity.version                   # semver
  - spec.skills                             # at least one skill with description and tags
  - spec.ownership.owner                    # email address
  - spec.ownership.team                     # team name
  - spec.ownership.costCenter               # cost center code
  - spec.compliance.dataClassification      # one of: public|internal|confidential|restricted
  - spec.exposition.modelAlias              # how it appears in the UI
  - spec.slo.latencyP99Ms                   # SLO target declared
```

If any required field is missing, the operator sets a `AgentCatalogEntry.Status.Condition`:
```yaml
status:
  conditions:
    - type: ReadyForPromotion
      status: "False"
      reason: MissingRequiredFields
      message: "Missing: spec.compliance.dataClassification, spec.slo.latencyP99Ms"
```

---

## 11. Catalog as the Exposition Gateway's Source of Truth

```
Catalog → Exposition → Runtime: Data Flow

+====================+  operator  +====================+
| AgentDeployment    |----------->| AgentCatalogEntry  |
| (agent image,      |  auto-sync | (discovery, what)  |
|  resources, scale) |            +----+---------------+
+====================+                 | catalogRef
                                        |
+====================+  catalogRef  +-v------------------+
| AgentAccessPolicy  |<------------ | AgentExpositionBdg |
| (who can call,     |              | (routing, how)     |
|  which tools)      |              +---------+----------+
+====================+                        |
                                              | reads
+====================+          +-------------v----------+
| A2A Agent Card     |          | Exposition Gateway     |
| /.well-known/      |<-------->| GET /v1/models         |
| agent.json         | A2A disc.| POST /v1/chat/*        |
+====================+          | A2A tasks/send         |
                                +------------------------+
                                        |
                                        | mTLS
                                        v
                                +--------------------+
                                | AgentDeployment    |
                                | (MicroVM running)  |
                                +--------------------+

SRP principle:
  AgentCatalogEntry = WHAT the agent is (discovery metadata)
  AgentExpositionBinding = HOW it is exposed (routing, auth, rate limits)
  Never duplicate fields between them.
```

The `AgentCatalogEntry` and `AgentExpositionBinding` are **complementary CRDs with distinct responsibilities** (SRP):

- **`AgentCatalogEntry.spec.exposition`** — *discovery metadata*: what the agent is called, what surfaces it appears on, human-readable description. This is the WHAT.
- **`AgentExpositionBinding`** — *routing and access control*: model alias resolution, rate limits, session affinity, per-surface auth policy. This is the HOW.

The Exposition Gateway reads from both. Discovery (`GET /v1/models`) reads `AgentCatalogEntry`. Routing (`POST /v1/chat/completions`) resolves the `bindingRef` to the `AgentExpositionBinding`.

```
Anti-pattern (what NOT to do):
  AgentExpositionBinding has: modelAlias, displayName, description, capabilities, routing
  AgentCatalogEntry ALSO has: displayName, description, capabilities
  Two sources diverge. Governance audits miss agents only in exposition, not catalog.

EdgeCore model (DRY + SRP):
  AgentCatalogEntry.spec.exposition: { modelAlias, displayName, surfaces, bindingRefs[] }
  AgentExpositionBinding: { routingRules, rateLimits, sessionConfig, accessPolicy }
  AgentExpositionBinding.spec.catalogRef -> AgentCatalogEntry (back-reference)
  One write per concern. Each concern in one place. No drift possible.
```

```python
# Exposition Gateway: list_models reads from catalog
async def list_models(user: UserPrincipal) -> ModelsResponse:
    # Query catalog (not exposition bindings) for active agents
    active_entries = await catalog_api.list_agents(
        lifecycle="active",
        surfaces_includes="openwebui",  # only agents exposed to OpenWebUI
    )
    visible = []
    for entry in active_entries:
        # OPA check using AgentAccessPolicy
        allowed = await opa.check("allow_list", {
            "user_groups": user.groups,
            "agent_name":  entry.metadata.name,
        })
        if allowed:
            visible.append(Model(
                id=entry.spec.exposition.modelAlias,
                description=entry.spec.exposition.description,
                owned_by=entry.spec.ownership.team,
            ))
    return ModelsResponse(object="list", data=visible)
```

---

## 12. Catalog MCP Server: Agents Discovering Agents

The catalog itself is exposed as an MCP server, making it accessible to agent orchestrators as a tool. An orchestrator can call `catalog_search` as a tool call — and get back the best sub-agent for a sub-task at runtime.

```
catalog-registry-mcp (MCP server, registered in ToolRegistry)
  Tools:
    - catalog_search(query: str, tags: list, lifecycle: str) -> list[AgentCard]
    - catalog_get(urn: str) -> AgentCard
    - catalog_bindings(agent_name: str) -> DependencyGraph
    - catalog_impact(agent_name: str) -> ImpactAnalysis
```

This pattern enables **dynamic orchestration**: an orchestrator LLM doesn't hardcode sub-agent names. At runtime it calls `catalog_search("generate a PDF report from data")` and gets the best matching agent. If a better agent is deployed later, no orchestrator code changes.

```python
# In a LangGraph orchestrator that uses the catalog as a tool
tools = [catalog_mcp.catalog_search, catalog_mcp.catalog_get]

# The LLM decides which agents to use based on real-time catalog state:
# "I need to do web research. Let me search the catalog."
# -> catalog_search("web research with citations") -> research-agent
# "Now I need to generate a PDF. Let me search."
# -> catalog_search("PDF generation from markdown") -> pdf-generator-agent
```

---

## 13. Comparison with Industry SOTA (May 2026)

| Feature | EdgeCore Agent Catalog | Google Agent Registry | AWS Bedrock AgentCore |
|---------|----------------------|----------------------|----------------------|
| Kubernetes-native CRD | Yes (`AgentCatalogEntry`) | No (GCP-managed API) | No (AWS managed) |
| A2A Agent Card auto-extraction | Yes (catalog operator) | Yes (for GKE with annotation) | Partial (custom schemas) |
| Skill-based semantic search | Yes (pgvector + embeddings) | Keyword/prefix only | No semantic search |
| Dependency graph (AgentBinding) | Yes (CRD + operator) | Bindings (GCP-specific) | No |
| Lifecycle states (draft/active/deprecated/retired) | Yes | Limited (active/deleted) | Limited |
| Self-hosted, no vendor lock-in | Yes | No (GCP only) | No (AWS only) |
| Catalog as MCP server | Yes (catalog-registry-mcp) | Partial (registry MCP server) | No |
| Exposition gateway reads from catalog | Yes (DRY) | Separate configuration | Separate configuration |
| Governance compliance metadata | Yes (dataClassification, GDPR) | Labels/tags | Tags only |
| Zombie agent detection | Yes (last_invoked + SLO) | No | No |

---

## 14. Security: Catalog as a Governance Control Point

The catalog is not just metadata — it is a security control point. A security audit is only as good as its inventory.

```
Security properties of the catalog:

1. Inventory completeness
   An agent not in the catalog cannot receive traffic.
   Unregistered agents are invisible to the mesh.
   This makes the catalog a de-facto firewall: registration = authorization to exist.

2. Data classification enforcement
   OPA checks spec.compliance.dataClassification before routing.
   A "restricted" agent cannot be called from an "internal" context.
   Catalog-level rule — no per-agent code changes needed.

3. Owner accountability
   Every agent has a declared owner and team.
   When a security finding is raised against an agent, ownership is unambiguous.
   No "who deployed this?" incidents.

4. Tool dependency visibility
   spec.toolDependencies lists every tool an agent can call.
   Security can audit: "which agents have access to the payroll API?"
   No scanning required — it is in the catalog.

5. Audit trail completeness
   Every catalog registration, update, and deprecation is an audit event.
   Combined with OTel traces (doc 09) and access logs (doc 08):
   complete provenance chain from catalog registration to tool invocation.
```

### 14.1 OPA Policy: Data Classification Routing

```rego
# edgecore/catalog/policies/data_classification.rego
package edgecore.catalog

# Deny calls to restricted agents from non-confidential contexts
deny[reason] {
    input.target_agent_classification == "restricted"
    not input.caller_agent_classification in {"restricted", "confidential"}
    reason := sprintf(
        "Agent '%s' (restricted) cannot be called from context '%s'",
        [input.target_agent_name, input.caller_agent_classification]
    )
}
```

---

**Cross-references:**
- Agent deployment model: [Architecture](../03-architecture/01-architecture-overview.md)
- A2A agent discovery in the gateway: [Gateway & Protocols](../06-gateway-and-protocols/01-gateway-and-protocols.md)
- AgentAccessPolicy and surface authorization: [Security & Identity](../08-security-and-identity/01-security-and-identity.md)
- AgentExpositionBinding (SRP partner CRD): [Agent Exposition](../12-agent-exposition/01-agent-exposition.md)
- Catalog metrics and zombie detection in Grafana: [Observability](../09-observability/01-observability.md)
- Skill discovery for CLI tool composition: [CLI Tools](../11-cli-tools/01-cli-tools.md)
- Delegation metadata (requiredDelegations): [Delegated Authentication](../14-delegated-auth/01-delegated-auth.md)
- Community: [Manifesto](../../MANIFESTO.md)

---

## 15. Roadblocks & Mitigations

| Roadblock | Root Cause | Mitigation |
|-----------|-----------|------------|
| **Catalog operator sync lag** | CRD watch event delay means catalog shows stale state briefly | Status conditions include `LastSyncTime`. Tooling uses `ResourceVersion` for watch-based updates. Accept eventual consistency for discovery; use `AgentDeployment.status` for real-time deployment state. |
| **Semantic search cold start** | pgvector similarity search requires embeddings to be pre-computed | Embedding generation runs asynchronously on catalog entry creation. During warm-up, keyword search fallback is used. Typical warm-up time: <2s per entry with local embedding model. |
| **Dependency graph staleness** | `toolDependencies` field not updated when tool is deprecated | Admission webhook warns (not blocks) when a referenced tool is deprecated. Catalog operator sets a `DependencyWarning` condition. CI pipeline enforces zero warnings before deploy. |
| **Lifecycle state machine confusion** | Developer doesn't know which state transitions are valid | Admission webhook enforces the state machine: `draft -> review -> active -> deprecated -> retired`. Invalid transitions are rejected with a descriptive error. |
| **AgentCatalogEntry / AgentExpositionBinding drift** | bindingRef in catalog points to a deleted binding | Finalizer on `AgentExpositionBinding` prevents deletion while a catalog `bindingRef` points to it. |

---

## 16. Frequently Asked Questions

**Q: Is the agent catalog mandatory, or can I deploy agents without it?**
> The catalog is optional for simple single-agent deployments. If no `AgentCatalogEntry` exists, the agent still runs — it just isn't discoverable via `GET /v1/models` or skill-based search. For multi-agent platforms with governance requirements, the catalog is strongly recommended.

**Q: How does the catalog enable skill-based agent selection?**
> The orchestrator sends a task description to the catalog's skill-matching endpoint. The catalog runs semantic similarity search (pgvector) over `spec.skills[].description` fields across all active entries. Top matches are returned ranked by cosine similarity. The orchestrator routes the task to the best-match agent.

**Q: Can external (non-EdgeCore) agents be registered in the catalog?**
> Yes. Create an `AgentCatalogEntry` with `spec.agentRef.external: true` and set `spec.agentRef.a2aEndpoint` to the external agent's A2A URL. The catalog tracks the agent for discovery and governance purposes. Calling the external agent goes through the Kagent gateway (no internal routing).

**Q: What is the `AgentBinding` resource?**
> `AgentBinding` (different from `AgentExpositionBinding`) is a CRD that links two agents — it declares a dependency relationship: Agent A can call Agent B's skills. `AgentBinding` is enforced by OPA at the Kagent gateway. Without an `AgentBinding`, Agent A cannot discover or call Agent B, even if both are active in the catalog.

**Q: How does the catalog handle versioned agents (v1 vs v2)?**
> Use separate `AgentCatalogEntry` resources with different names (e.g., `research-agent-v1`, `research-agent-v2`). The `modelAlias` field can include the version suffix. During migration, both versions are `active`. After cutover, v1 transitions to `deprecated`. This enables zero-downtime version migration.

**Q: Who owns the `AgentCatalogEntry` — the agent developer or the platform team?**
> Best practice: the agent developer owns `AgentCatalogEntry` (co-located with the agent's Helm chart). The platform team owns `AgentAccessPolicy` and `AgentExpositionBinding`. This split aligns with team responsibilities: developers know what their agent does; platform teams know who can use it and how.

---

---

## 18. BYOA Agent Catalog Registration

Every BYOA agent — whether a CLI coding agent or a self-hosted LLM — MUST be registered in the `AgentCatalog`. This requirement is enforced by the Kyverno admission webhook: a `CodingAgentDeployment` is rejected if no corresponding `AgentCatalogEntry` exists in the same namespace.

**Why mandatory registration?** An unregistered BYOA agent cannot be discovered by orchestrators, cannot appear in OpenWebUI's model list, and cannot be attributed in cost accounting. The catalog is the governance chokepoint for all agent types.

```
BYOA Catalog Registration Flow

  Developer applies CodingAgentDeployment YAML
           |
           | Kyverno admission webhook
           v
  +===============================+
  | Admission Check               |
  | AgentCatalogEntry exists?     |
  | YES --> admit                 |
  | NO  --> reject with:          |
  |  "CodingAgentDeployment       |
  |  requires AgentCatalogEntry   |
  |  in namespace 'agents'"       |
  +===============================+
           |
           | If auto-registration enabled:
           | Catalog operator creates entry
           v
  AgentCatalogEntry created with:
    type: coding-agent
    capabilities derived from shellPolicy
    skills derived from instructionFile content
    A2A agent card registered at /.well-known/agent.json
```

**Example `AgentCatalogEntry` for Claude Code:**

```yaml
apiVersion: edgecore.io/v1
kind: AgentCatalogEntry
metadata:
  name: claude-code-dev
  namespace: catalog
  annotations:
    catalog.edgecore.io/byoa-type: cli-coding-agent
    catalog.edgecore.io/upstream-docs: "https://docs.anthropic.com/en/docs/claude-code/overview"
spec:
  displayName: "Claude Code Developer"
  description: |
    Autonomous coding agent powered by Claude. Reads entire codebases,
    edits multiple files, runs tests, and creates PRs. Ideal for feature
    implementation, bug fixes, and test generation tasks.
  type: coding-agent
  agentRef:
    kind: CodingAgentDeployment
    name: claude-code-dev
    namespace: agents
  skills:
    - id: implement-feature
      name: "Implement Feature"
      description: "Implement a feature from specification: edits code, runs tests, commits"
      inputSchema:
        type: object
        properties:
          task: {type: string, description: "Feature description or ticket URL"}
          context: {type: string, description: "Additional technical context"}
    - id: fix-bug
      name: "Fix Bug"
      description: "Locate and fix a bug given error output or stack trace"
      inputSchema:
        type: object
        properties:
          error: {type: string}
          context: {type: string}
    - id: write-tests
      name: "Write Tests"
      description: "Generate unit and integration tests for existing code"
  tags:
    - coding-agent
    - anthropic
    - filesystem
    - git
  sloRef:
    name: coding-agent-slo
    maxDurationSeconds: 3600
    costAlertThresholdUSD: 5.00
  visibility: internal
  teams: [platform-ai, developers]
```

**AgentCatalogEntry for Hermes Agent (autonomous agent application — Category 1):**

```yaml
apiVersion: edgecore.io/v1
kind: AgentCatalogEntry
metadata:
  name: hermes-agent
  namespace: catalog
  annotations:
    catalog.edgecore.io/byoa-type: cli-coding-agent
    catalog.edgecore.io/upstream-docs: "https://hermes-agent.nousresearch.com/docs/"
    catalog.edgecore.io/version: "v0.12.0"
    catalog.edgecore.io/stars: "127k"
spec:
  displayName: "Hermes Agent (Nous Research)"
  description: |
    Autonomous self-improving agent by Nous Research. Server-resident with persistent
    memory (AGENTS.md + SOUL.md + MEMORY.md), auto-generated skills (agentskills.io),
    provider-agnostic LLM routing, 7 sandbox backends, MCP client support, and
    15+ messaging platform adapters. Runs in Kata+Firecracker MicroVM via
    CodingAgentDeployment. v0.12.0, MIT license, 127k GitHub stars.
  type: coding-agent         # Category 1 — NOT local-llm
  skills:
    - id: code-editing
      description: "Reads, writes, and refactors multi-file codebases using file_tools"
    - id: shell-execution
      description: "Runs bash/python/make in sandboxed Docker or Daytona/Modal backends"
    - id: web-research
      description: "Web search, browser automation, content extraction"
    - id: subagent-delegation
      description: "Spawns isolated subagents for parallel workstreams via delegate_tool"
    - id: persistent-memory
      description: "Cross-session recall via SQLite FTS5; agent-curated MEMORY.md updates"
    - id: skills-system
      description: "Auto-creates and self-improves skills; agentskills.io compatible"
    - id: mcp-client
      description: "Connects to any MCP server for extended tool capabilities"
    - id: cron-scheduling
      description: "Natural language scheduled automations with multi-platform delivery"
  agentRef:
    kind: CodingAgentDeployment
    name: hermes-agent
    namespace: agents
  a2aEndpoint: "https://agents.company.com/hermes-agent"
  inputSchema:
    type: object
    properties:
      task:
        type: string
        description: "Natural language task description"
      context_files:
        type: array
        items: {type: string}
        description: "Optional additional context file paths to include"
  tags:
    - coding-agent
    - nous-research
    - persistent-memory
    - skills-system
    - provider-agnostic
    - mcp-client
    - byoa
    - category-1
  visibility: internal
  owner: platform-ai
  teams: [platform-ai, developers]
  dataClassification: internal
  costCenter: platform-ai-agents
```

**AgentCatalogEntry for OpenClaw (personal AI daemon — Category 1):**

```yaml
apiVersion: edgecore.io/v1
kind: AgentCatalogEntry
metadata:
  name: openclaw
  namespace: catalog
  annotations:
    catalog.edgecore.io/byoa-type: agent-daemon
    catalog.edgecore.io/upstream-docs: "https://docs.openclaw.ai/getting-started"
    catalog.edgecore.io/website: "https://openclaw.ai"
spec:
  displayName: "OpenClaw (Personal AI Daemon)"
  description: |
    Open-source personal AI assistant that runs 24/7 on your machine and is accessible
    from WhatsApp, Telegram, Discord, Slack, Signal, or iMessage. Persistent memory,
    browser control, full system access, 50+ integrations, and a skills marketplace
    (ClawHub). Can orchestrate Claude Code and Codex CLI sessions as sub-tasks.
    Created by @steipete (Peter Steinberger); sponsored by OpenAI, GitHub, NVIDIA, Vercel.
    MIT license. Node.js (Node 24 recommended). Cross-platform: macOS, Linux, Windows.
  type: agent-daemon         # Category 1 — long-running personal AI daemon
  skills:
    - id: messaging-gateway
      description: "Receive and respond to messages on WhatsApp, Telegram, Discord, Slack, Signal, iMessage"
    - id: persistent-memory
      description: "Persistent cross-session memory — remembers user preferences and context"
    - id: browser-control
      description: "Browse the web, fill forms, and extract data from any site"
    - id: system-access
      description: "Read and write files, run shell commands, execute scripts"
    - id: coding-agent-orchestration
      description: "Delegate coding tasks to Claude Code / Codex CLI sub-agents"
    - id: skills-system
      description: "Community skills via ClawHub (clawhub.ai); self-extending"
    - id: integrations
      description: "50+ integrations: Gmail, GitHub, Calendar, Spotify, Obsidian, Twitter, etc."
  agentRef:
    kind: CodingAgentDeployment
    name: openclaw-daemon
    namespace: agents
  a2aEndpoint: "https://agents.company.com/openclaw"
  inputSchema:
    type: object
    properties:
      task:
        type: string
        description: "Natural language task or message to the OpenClaw daemon"
      channel:
        type: string
        enum: [telegram, discord, slack, webhook, api]
        description: "Delivery channel for the response"
  tags:
    - agent-daemon
    - personal-ai
    - messaging
    - persistent-memory
    - skills-system
    - provider-agnostic
    - byoa
    - category-1
    - open-source
  visibility: internal
  owner: platform-ai
  teams: [platform-ai, developers]
  dataClassification: internal
  costCenter: platform-ai-agents
```

For full BYOA CRD specifications and integration patterns, see [BYOA Guide](../18-byoa/01-byoa.md).

---

## 17. Official Resources

> References for catalog design, vector search, and governance.

### Design References

| Resource | Official Link | Relevance |
|----------|--------------|----------|
| Google Agent Registry | [cloud.google.com/vertex-ai/.../agent-registry](https://cloud.google.com/vertex-ai/generative-ai/docs/agent-engine/agent-registry) | Design reference; GA April 2026; concepts adopted in EdgeCore |
| A2A Agent Card spec | [a2a.to/spec](https://a2a.to/spec) | `/.well-known/agent.json` format for self-description |
| A2A Protocol v1.0 | [github.com/a2aproject/A2A](https://github.com/a2aproject/A2A) | Agent skills taxonomy |

### Vector Search Stack

| Component | Official Link | Role |
|-----------|--------------|------|
| pgvector | [github.com/pgvector/pgvector](https://github.com/pgvector/pgvector) | Skill embedding storage and search |
| HNSW algorithm | [github.com/nmslib/hnswlib](https://github.com/nmslib/hnswlib) | Approximate nearest-neighbor; recall/speed tradeoff |
| text-embedding-3-small | [platform.openai.com/docs/guides/embeddings](https://platform.openai.com/docs/guides/embeddings) | Default embedding model for skill descriptions |

### Governance

| Component | Official Link | Role |
|-----------|--------------|------|
| OPA | [openpolicyagent.org](https://www.openpolicyagent.org/) | Governance policy evaluation |
| Kyverno | [kyverno.io](https://kyverno.io/) | Admission control for `AgentCatalogEntry` |
| CNCF Landscape AI | [landscape.cncf.io/card-mode?category=ai-native-infrastructure](https://landscape.cncf.io/card-mode?category=ai-native-infrastructure) | Ecosystem context |
