# Memory & State: Three-Tier Persistence Model

> **Cross-refs:** [Manifesto](../../MANIFESTO.md) | [SOTA Assessment](../00-sota-assessment/01-sota-assessment.md) | [Architecture](../03-architecture/01-architecture-overview.md) | [Agent Frameworks](../04-agent-frameworks/01-agent-frameworks.md) | [Compute Plane](../05-compute-plane/01-compute-plane.md) | [Security](../08-security-and-identity/01-security-and-identity.md) | [Delegated Auth](../14-delegated-auth/01-delegated-auth.md) | [Evaluation](../16-evaluation/01-evaluation.md)

---

## 0. First Principles

| # | Principle | Root Constraint | Concrete Decision |
|---|-----------|----------------|-------------------|
| P1 | **State is a platform concern, not a framework concern** | Every framework re-implements state (LangGraph checkpoints, ADK Sessions, CrewAI FlowState) differently | Dapr State API is the canonical state interface; all frameworks map to it via the EdgeCore SDK |
| P2 | **Three tiers, not one** | A single storage tier cannot satisfy both <1ms in-process reads and durability-at-scale | Volatile (in-process dict) → Session (Dapr/Redis, <5ms) → Persistent (S3/pgvector, unlimited TTL) |
| P3 | **Semantic memory requires vector distance, not key lookup** | Long-term agent knowledge needs "find relevant facts" not "get fact by key" | pgvector HNSW index is Tier 3; COSINE similarity queries with configurable recall threshold |
| P4 | **State must survive pod restarts** | MicroVMs can be evicted; in-flight state must not be lost | Dapr checkpoint written before any yield point; Redis backed by AOF persistence |
| P5 | **Context compression is cost control** | Token context windows are finite and expensive; unbounded history breaks LLM calls | Summarization gate at 80% of `maxTokens`; artifacts stored in S3, summaries replace raw history |

---

## 1. Why State is the Hard Problem

Traditional services are stateless — each request brings all needed context. Agents break this assumption:

1. An agent accumulates **context** across many turns (conversation history, intermediate reasoning).
2. An agent builds **knowledge** over time (learned facts, task outcomes, user preferences).
3. An agent needs **workspace** for tool use (downloaded files, code artifacts, databases).
4. An agent is **interrupted** — it may sleep between tasks and wake hours later to continue.

Without a principled state architecture, every framework handles this differently, creating silos of incompatible state stores.

---

## 2. Three-Tier State Model

EdgeCore defines three categories of state, each with different performance, durability, and scope requirements:

```
Three-Tier State Model

TIER 1: Volatile (In-MicroVM)
+------------------------------------------+
|  In-process memory                        |
|  - LLM conversation window (tokens)       |
|  - Tool call results (current session)    |
|  - Python/JS heap (computation state)     |
|  Lifetime: agent execution (minutes/hrs)  |
|  Durability: LOST on restart              |
|  Access: nanoseconds (direct memory)      |
+------------------------------------------+

TIER 2: Session (Dapr-Backed)
+------------------------------------------+
|  Distributed key-value store (Redis)      |
|  - Serialized conversation history        |
|  - Agent working memory (facts)           |
|  - Partial task results (checkpoints)     |
|  - LangGraph state graph checkpoints      |
|  Lifetime: days to weeks (configurable)   |
|  Durability: HIGH (Redis persistence)     |
|  Access: <1ms (in-cluster Redis)          |
+------------------------------------------+

TIER 3: Persistent (Object Storage)
+------------------------------------------+
|  S3-compatible object storage (MinIO)     |
|  - Long-term episodic memories            |
|  - Skill libraries (Hermes ~/.hermes/)    |
|  - Task history and trajectories          |
|  - File artifacts (documents, code)       |
|  - Vector embeddings (pgvector)           |
|  Lifetime: unlimited                      |
|  Durability: HIGHEST (object storage)     |
|  Access: 1-50ms (network round-trip)      |
+------------------------------------------+
```

---

## 3. Dapr State Store (Tier 2)

### 3.1 Why Dapr?

Dapr abstracts the state store backend from the agent. An agent calls `dapr.save_state("sessions", key, value)` — it never knows if the backend is Redis, PostgreSQL, CosmosDB, or DynamoDB. Swapping backends requires only a Dapr component YAML change, not agent code changes.

```
Agent Code           Dapr Sidecar            Backend
+----------+         +---------------+        +----------+
| dapr.    |         | State API     |        | Redis    |
| save_    |-------->| POST /v1.0/   |------->| (default)|
| state()  |         | state/        |        | OR       |
|          |         | sessions      |        | Postgres |
+----------+         +---------------+        | OR       |
                                              | CosmosDB |
                                              +----------+
```

### 3.2 Dapr Component Configuration

```yaml
# Redis-backed session store (default for development)
apiVersion: dapr.io/v1alpha1
kind: Component
metadata:
  name: agent-sessions
  namespace: edgecore
spec:
  type: state.redis
  version: v1
  metadata:
    - name: redisHost
      value: redis-master.edgecore.svc.cluster.local:6379
    - name: redisPassword
      secretKeyRef:
        name: redis-credentials
        key: password
    - name: ttlInSeconds    # Session expiry (1 week default)
      value: "604800"
    - name: enableTLS
      value: "true"
```

```yaml
# PostgreSQL-backed session store (for production with SQL queries)
apiVersion: dapr.io/v1alpha1
kind: Component
metadata:
  name: agent-sessions
  namespace: edgecore
spec:
  type: state.postgresql
  version: v1
  metadata:
    - name: connectionString
      secretKeyRef:
        name: postgres-credentials
        key: connection-string
    - name: schema
      value: "edgecore_sessions"
```

### 3.3 Session State Schema

```json
{
  "sessionId": "ses_01JVZXX123ABC",
  "agentDeployment": "research-agent",
  "userId": "user_john_doe",
  "createdAt": "2026-05-01T10:00:00Z",
  "updatedAt": "2026-05-01T10:45:23Z",
  "conversationHistory": [
    {"role": "user", "content": "Research quantum computing trends"},
    {"role": "assistant", "content": "I'll research this thoroughly..."},
    {"role": "tool", "name": "search_web", "result": "..."}
  ],
  "workingMemory": {
    "currentTask": "quantum-computing-research",
    "factsLearned": ["Fact 1: IBM has 1000+ qubit processor..."],
    "toolCallCount": 15,
    "estimatedCompletionPct": 67
  },
  "artifacts": [
    {"id": "art_01", "type": "document", "s3Key": "sessions/ses_01/output.md"}
  ]
}
```

---

## 4. JuiceFS + MinIO for File-Based State (Tier 3)

### 4.1 The Nous Hermes Problem

Nous Hermes and similar agents write directly to the filesystem: `~/.hermes/memories/`, `~/.hermes/skills/`. This file-based state cannot be stored in a key-value store without breaking the agent.

The solution is a **distributed POSIX filesystem** that transparently maps file operations to object storage.

### 4.2 JuiceFS Architecture

```
MicroVM (Agent Container)
+------------------------------------------+
|  /home/agent/.hermes/              <-- POSIX filesystem path
|  memories/
|    memory_001.json
|    memory_002.json
|  skills/
|    python_analyzer.py
|  hermes.db                         <-- SQLite file
|                                     |
|  +---------------------------------+ |
|  | JuiceFS FUSE Client             | |
|  | - Intercepts filesystem calls   | |
|  | - Caches hot pages in RAM/NVMe  | |
|  | - Async flushes to object store | |
|  +---+---------+-------------------+ |
+------|---------|-----------------------+
       |         |
       | S3 API  | Metadata API
       v         v
+----------+  +------------+
| MinIO    |  | etcd/TiKV  |
| (data    |  | (metadata: |
| blocks)  |  | inodes,    |
+----------+  | dirs)      |
              +------------+
```

### 4.3 JuiceFS Kubernetes StorageClass

```yaml
# JuiceFS StorageClass for agent persistent storage
apiVersion: storage.k8s.io/v1
kind: StorageClass
metadata:
  name: juicefs-agent-store
provisioner: juicefs/juicefs-csi-driver
parameters:
  csi.storage.k8s.io/provisioner-secret-name: juicefs-secret
  csi.storage.k8s.io/provisioner-secret-namespace: edgecore
  juicefs/storage: s3
  juicefs/bucket: edgecore-agent-state
  juicefs/access-key-secret: minio-credentials
  juicefs/access-key-secret-key: accessKey
  juicefs/secret-key-secret: minio-credentials
  juicefs/secret-key-secret-key: secretKey
allowVolumeExpansion: true
volumeBindingMode: WaitForFirstConsumer
```

### 4.4 Per-Session Volume Isolation

Each agent session gets an isolated path in the shared object store, providing per-user data isolation without separate buckets:

```
MinIO Bucket: edgecore-agent-state/
  agents/
    hermes-agent/
      user_alice/                   <-- User Alice's .hermes/
        memories/
        skills/
        hermes.db
      user_bob/                     <-- User Bob's .hermes/
        memories/
        skills/
        hermes.db
    research-agent/
      user_alice/                   <-- Research agent state
        conversations/
        artifacts/
```

The operator mounts the user-scoped path via the `subPath` parameter:

```yaml
# In the agent pod spec (injected by EdgeCore operator)
volumeMounts:
  - name: hermes-state
    mountPath: /home/agent/.hermes
    subPath: "agents/hermes-agent/user_alice"   # User-scoped!
volumes:
  - name: hermes-state
    persistentVolumeClaim:
      claimName: juicefs-hermes-state-pvc
```

---

## 5. pgvector: Long-Term Semantic Memory

Long-term semantic memory enables agents to recall relevant past experiences through vector similarity search.

### 5.1 Memory Bank Architecture

```
Memory Types in EdgeCore
+----------------------------------------------------+
|  EPISODIC MEMORY (what happened)                   |
|  "Alice asked me to research quantum computing     |
|   on 2026-05-01. I found X sources and produced   |
|   a report covering Y topics."                     |
|  Storage: pgvector (embeddings of memory text)     |
|  Recall: semantic similarity search                |
+----------------------------------------------------+
|  SEMANTIC MEMORY (what is true)                    |
|  "Quantum computing: IBM has 1000+ qubit           |
|   processor. Google's Willow is 70 qubits."        |
|  Storage: pgvector + structured tables             |
|  Recall: vector similarity + SQL filtering         |
+----------------------------------------------------+
|  PROCEDURAL MEMORY (how to do things)              |
|  "To analyze a PDF: 1. Use pdf_extract tool        |
|   2. Chunk by paragraph 3. Embed each chunk"       |
|  Storage: Nous Hermes skills/ directory            |
|  Recall: skill lookup by tag/description           |
+----------------------------------------------------+
```

### 5.2 pgvector Schema

```sql
-- Session memories table
CREATE TABLE agent_memories (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    session_id    TEXT NOT NULL,
    user_id       TEXT NOT NULL,
    agent_name    TEXT NOT NULL,
    memory_type   TEXT NOT NULL,  -- episodic, semantic, procedural
    content       TEXT NOT NULL,
    metadata      JSONB,
    embedding     vector(1536),   -- OpenAI text-embedding-3-small
    created_at    TIMESTAMPTZ DEFAULT now(),
    importance    FLOAT DEFAULT 0.5  -- 0-1 relevance score
);

-- Enable IVFFlat or HNSW index for similarity search
CREATE INDEX ON agent_memories
  USING hnsw (embedding vector_cosine_ops)
  WITH (m = 16, ef_construction = 64);

-- Retrieve top-5 relevant memories for a query
SELECT content, importance, created_at,
       1 - (embedding <=> query_embedding) AS similarity
FROM agent_memories
WHERE user_id = 'alice' AND agent_name = 'research-agent'
ORDER BY embedding <=> query_embedding
LIMIT 5;
```

### 5.3 Memory Lifecycle

```
Memory Capture Flow
+------------------+
| Agent completes  |
| a significant    |
| task             |
+--------+---------+
         |
         v
+--------+---------+
| LLM distills     |
| memory from      |
| conversation     |
+--------+---------+
         |
         v
+--------+---------+
| Embed memory     |
| text via         |
| embedding model  |
+--------+---------+
         |
         v
+--------+---------+
| INSERT into       |
| pgvector table    |
+------------------+

Memory Retrieval Flow
+------------------+
| Agent starts new |
| task / turn      |
+--------+---------+
         |
         v
+--------+---------+
| Embed current    |
| task/query       |
+--------+---------+
         |
         v
+--------+---------+
| Vector similarity|
| search in        |
| pgvector         |
+--------+---------+
         |
         v
+--------+---------+
| Top-K relevant   |
| memories injected|
| into LLM context |
+------------------+
```

---

## 6. Dapr Pub/Sub for Event-Driven State Updates

Agents often need to react to state changes across the system. Dapr pub/sub enables this without tight coupling:

```yaml
# Subscribe to task assignments
apiVersion: dapr.io/v1alpha1
kind: Subscription
metadata:
  name: research-tasks-subscription
spec:
  topic: research.tasks.new
  route: /tasks/receive
  pubsubname: agent-pubsub
---
# Publish results
apiVersion: dapr.io/v1alpha1
kind: Component
metadata:
  name: agent-pubsub
spec:
  type: pubsub.kafka
  version: v1
  metadata:
    - name: brokers
      value: kafka-broker.edgecore.svc.cluster.local:9092
    - name: consumerGroup
      value: research-agents
    - name: authType
      value: password
    - name: saslUsername
      secretKeyRef:
        name: kafka-credentials
        key: username
```

---

## 7. State Management During Sleep/Wake

```
Sleep Sequence (agent going idle)
1. Idle timeout reached
2. Operator sets AgentSession.phase = "sleeping"
3. Agent receives SIGTERM
4. Agent flushes volatile state to Dapr (Tier 2)
5. JuiceFS flushes dirty filesystem pages to MinIO (Tier 3)
6. Pod terminates
7. KEDA scales deployment to 0

Wake Sequence (new request arrives)
1. KEDA detects trigger (HTTP request pending)
2. KEDA scales deployment from 0 to 1
3. Kata+Firecracker starts MicroVM (~225ms)
4. Agent container starts
5. On startup: agent reads session state from Dapr
6. JuiceFS mounts user's filesystem from MinIO
7. Agent is ready, health check passes
8. Request is routed to agent
9. Agent has full context from previous session
```

---

## 8. State Store Selection Guide

| Use Case                            | Solution              | Why                                |
|-------------------------------------|-----------------------|------------------------------------|
| LLM conversation history            | Dapr + Redis          | Fast, serializable, TTL support    |
| LangGraph checkpoint state          | Dapr + PostgreSQL     | SQL queries for debugging          |
| CrewAI Flow state                   | Dapr + Redis          | Fast, low-latency                  |
| Nous Hermes ~/.hermes/              | JuiceFS + MinIO       | POSIX filesystem compatibility     |
| Large file artifacts (PDFs, code)   | JuiceFS + MinIO       | Large blob storage                 |
| Semantic/episodic memory recall     | pgvector              | Similarity search                  |
| Agent event streaming               | Dapr + Kafka          | High throughput, durability        |
| Tool call audit trail               | ClickHouse / Loki     | Append-only, queryable             |

**Cross-references:**
- Security of state stores: [Security & Identity](../08-security-and-identity/01-security-and-identity.md)
- Hermes file store details: [Agent Frameworks](../04-agent-frameworks/01-agent-frameworks.md)
- Observability of state operations: [Observability](../09-observability/01-observability.md)
- Architecture state model: [Architecture](../03-architecture/01-architecture-overview.md)
- Local dev state substitutions: [Local Development](../15-local-dev/01-local-dev.md)
- Community: [Manifesto](../../MANIFESTO.md)

---

## 9. Context Window Management (SOTA 2026)

> **CRITICAL GAP addressed**: Context window overflow is the #1 silent failure mode for long-running agents. Without management, agents accumulate too much history and fail with cryptic "context length exceeded" errors.

### 9.1 The Context Overflow Problem

```
Context Window Growth in Long-Running Agent

Turn 1:   [System prompt: 500 tokens] + [User: 50 tokens] = 550 tokens
Turn 10:  [System] + [History x9] + [User] = 5,000 tokens
Turn 50:  [System] + [History x49] + [Tools x30] = 45,000 tokens
Turn 100: OVERFLOW -> Agent fails, all progress lost!

Model Context Limits (May 2026):
  Gemini 2.5 Flash: 1M tokens
  Claude Sonnet 4:  200K tokens
  GPT-4o:           128K tokens
  Gemma 3:          32K tokens
```

### 9.2 Context Compression (Compaction)

Context compression automatically summarizes old conversation history when the context window approaches its limit. The agent continues without interruption.

```
Before Compression (context 90% full):
  [System: 500t] [Turn 1-5: 2,000t] [Turn 6-10: 2,000t] [Current: 500t]

After Compression (agent continues):
  [System: 500t] [Summary of turns 1-5: 300t] [Turn 6-10: 2,000t] [Current: 500t]
                  ^-- LLM-generated summary compressed 2,000 -> 300 tokens
```

**ADK 2.0 pattern** (see: `adk.dev/context/compaction`):

```python
# ADK 2.0 automatic context compression
from google.adk.agents import LlmAgent
from google.adk.context import CompactionConfig

agent = LlmAgent(
    name="long_runner",
    model="gemini-flash-latest",
    instruction="You are a long-running research agent.",
    # ADK 2.0: automatic compaction when context > 80% full
    compaction_config=CompactionConfig(
        threshold=0.8,              # Trigger at 80% context usage
        preserve_last_n_turns=5,    # Always keep last 5 turns verbatim
        summary_model="gemini-flash-latest",  # Model for summarization
    ),
)
```

**EdgeCore pattern** (framework-agnostic):

```python
# Framework-agnostic context compression for LangGraph/CrewAI/etc.
import tiktoken
from langchain_anthropic import ChatAnthropic

def compress_history(messages: list, max_tokens: int = 50000,
                     preserve_last: int = 5) -> list:
    """Compress conversation history when it exceeds token limit."""
    encoder = tiktoken.encoding_for_model("gpt-4")
    
    # Count tokens in current history
    total_tokens = sum(len(encoder.encode(str(m))) for m in messages)
    
    if total_tokens <= max_tokens:
        return messages  # No compression needed
    
    # Keep last N turns verbatim; summarize the rest
    recent = messages[-preserve_last:]
    to_compress = messages[:-preserve_last]
    
    # LLM-generated summary
    summarizer = ChatAnthropic(model="claude-haiku-4")
    summary_prompt = f"Summarize this conversation history concisely:\n{to_compress}"
    summary = summarizer.invoke(summary_prompt).content
    
    # Return: [summary_message] + [last N turns]
    return [{"role": "assistant", "content": f"[Context summary] {summary}"}] + recent
```

### 9.3 Context Caching

Context caching avoids re-sending expensive context segments on every LLM call. This can reduce costs by 60-90% for agents with large, stable system prompts or reference documents.

```
Without Caching:
  Turn 1: [10K system prompt] + [100 history tokens] = 10,100 tokens billed
  Turn 2: [10K system prompt] + [200 history tokens] = 10,200 tokens billed
  Turn N: [10K system prompt] + [N*100 tokens] = billed every time!

With Caching:
  Turn 1: [10K prompt cached] + [100 history tokens] = 10,100 tokens billed
  Turn 2: [CACHE HIT] + [200 history tokens] = 200 tokens billed
  Turn N: [CACHE HIT] + [N*100 tokens] = only new tokens billed
  Cost savings: ~80% on system prompt tokens
```

**Implementation via LLM Gateway (EdgeCore Phase 2)**:

The EdgeCore LLM Gateway (LiteLLM Proxy) handles caching transparently:

```yaml
# LiteLLM proxy cache config
litellm_settings:
  cache: true
  cache_params:
    type: redis            # Cache in EdgeCore's Redis
    host: redis-master.edgecore.svc.cluster.local
    port: 6379
    ttl: 3600              # Cache for 1 hour
    supported_call_types:  # Which calls to cache
      - completion
    # Cache key: hash of (model + messages[:-1]) 
    # i.e., same prompt prefix → cache hit
```

### 9.4 Context Caching in ADK 2.0

ADK 2.0 provides native context caching for Gemini models (see: `adk.dev/context/caching`):

```python
# ADK 2.0 context caching for expensive context
from google.adk.agents import LlmAgent
from google.adk.context import CacheConfig

# Large reference document loaded once and cached
with open("reference_docs.txt") as f:
    reference_content = f.read()  # 50K tokens

agent = LlmAgent(
    name="reference_agent",
    model="gemini-flash-latest",
    instruction=f"You have access to this reference: {reference_content}",
    cache_config=CacheConfig(
        enabled=True,
        ttl_seconds=3600,       # Cache for 1 hour
        min_tokens=32768,       # Only cache if context > 32K tokens
    ),
)
```

---

## 10. Artifacts API

> **CRITICAL GAP addressed**: When an agent produces a large binary output (PDF report, code file, image, dataset), it should not embed that in the LLM conversation history. The Artifacts API provides structured storage for agent-produced files.

### 10.1 What Are Artifacts?

Artifacts are binary or structured file outputs produced by an agent that are:
- Stored durably (Tier 3: MinIO/S3)
- Referenced by ID (not embedded in conversation)
- Downloadable by users
- Accessible across agent sessions

```
Without Artifacts API (WRONG):
  Agent produces a 200-page PDF report
  --> LLM tries to put PDF in message content
  --> Context overflow
  --> Agent fails

With Artifacts API (CORRECT):
  Agent produces a 200-page PDF report
  --> Agent uploads PDF to Artifacts store
  --> Artifact gets ID: art_01JVZXX123
  --> LLM says: "Your report is ready: art_01JVZXX123"
  --> User downloads via /artifacts/art_01JVZXX123
```

### 10.2 Artifacts Storage Architecture

```
Artifact Lifecycle
+------------------+     +-------------------+     +------------------+
| Agent generates  |     | Artifacts Store   |     | User/Downstream  |
| file output      |---->| (MinIO/S3 bucket) |---->| service retrieves|
| (PDF, code,      |     | edgecore-artifacts|     | artifact by ID   |
|  CSV, image)     |     |   /artifacts/     |     |                  |
+------------------+     |   {session_id}/   |     +------------------+
                         |   {artifact_id}   |
                         +-------------------+
                                 |
                         +-------+-------+
                         | Artifact      |
                         | Metadata CRD  |
                         | (searchable,  |
                         | expirable)    |
                         +---------------+
```

### 10.3 ADK 2.0 Artifacts Pattern

```python
# ADK 2.0 Artifacts API usage
from google.adk.artifacts import ArtifactService
from google.adk.agents import LlmAgent

async def generate_report(data: dict) -> str:
    """Generate a PDF report and store as artifact."""
    # ... generate PDF bytes ...
    pdf_bytes = generate_pdf(data)
    
    # Store as artifact (backed by EdgeCore MinIO)
    artifact_id = await ArtifactService.upload(
        data=pdf_bytes,
        mime_type="application/pdf",
        filename=f"report_{data['date']}.pdf",
        session_id=ctx.session.id,
    )
    
    return f"Report generated. Artifact ID: {artifact_id}"

root_agent = LlmAgent(
    name="report_generator",
    model="gemini-flash-latest",
    instruction="Generate comprehensive PDF reports on request.",
    tools=[generate_report],
)
```

### 10.4 Artifacts REST API

EdgeCore exposes artifacts via a standard REST API:

```
GET  /artifacts/{artifact_id}        # Download artifact
GET  /artifacts/{artifact_id}/meta   # Artifact metadata
GET  /sessions/{id}/artifacts        # List session artifacts
DELETE /artifacts/{artifact_id}      # Delete artifact
```

### 10.5 Agentic RAG (Retrieval Augmented Generation)

A key use of the Artifacts store is Agentic RAG — the agent ingests documents uploaded as artifacts and answers queries against them:

```
Agentic RAG Flow
+------------------+
| User uploads PDF |
| as artifact      |
+--------+---------+
         |
         v
+--------+---------+
| Chunking job     |
| splits PDF into  |
| paragraphs       |
+--------+---------+
         |
         v
+--------+---------+
| Embedding job    |
| creates vector   |
| for each chunk   |
+--------+---------+
         |
         v
+--------+---------+
| Vectors stored   |
| in pgvector      |
| with artifact_id |
+--------+---------+
         |
         v
+--------+---------+
| Agent query      |
| --> similarity   |
|     search       |
| --> inject top-K |
|     chunks into  |
|     LLM context  |
+------------------+
```

```python
# Agentic RAG tool for EdgeCore
from pgvector.asyncpg import register_vector
import asyncpg, json

async def search_documents(query: str, top_k: int = 5) -> list:
    """Search uploaded documents using semantic similarity."""
    conn = await asyncpg.connect(os.environ["POSTGRES_URL"])
    await register_vector(conn)
    
    # Embed the query
    query_embedding = await embed_text(query)  # Call embedding model
    
    # Vector search in pgvector
    rows = await conn.fetch("""
        SELECT content, artifact_id, page_num, 
               1 - (embedding <=> $1::vector) AS similarity
        FROM document_chunks
        WHERE session_id = $2
        ORDER BY embedding <=> $1::vector
        LIMIT $3
    """, query_embedding, os.environ["AGENT_SESSION_ID"], top_k)
    
    return [{"content": r["content"], "source": r["artifact_id"],
             "similarity": r["similarity"]} for r in rows]
```

| Roadblock | Root Cause | Mitigation |
|-----------|-----------|------------|
| **Dapr state actor overhead** | Dapr actor model has per-key lock; high-concurrency agents serialize | Use Dapr non-actor state for session store. Reserve actors for agents that need distributed concurrency control. |
| **JuiceFS metadata latency** | etcd/TiKV metadata store adds ~1-5ms per filesystem metadata op | Use local metadata cache (JuiceFS `--cache-size` flag). For read-heavy workloads, increase metadata cache TTL. |
| **pgvector embedding staleness** | Embeddings use model from time of storage; model upgrades cause drift | Store the embedding model name alongside each embedding. Re-embed on model upgrade via batch migration job. |
| **Redis Tier 2 state loss on restart** | Redis not configured with persistence | Enable Redis AOF persistence (`appendonly yes`). For prod, use Redis Sentinel or Redis Cluster for HA. |
| **MinIO single-node data loss** | Dev MinIO has no replication | Dev MinIO is explicitly non-durable (declared in component substitution map). Production uses MinIO distributed mode (4+ nodes) or external S3 with versioning. |
| **Session state size limit** | Redis has 512MB max value size | Session state schema enforces `conversationHistory` rolling window (last N turns). Old turns archived to pgvector as episodic memories. |
| **Cross-user state isolation failure** | JuiceFS subPath misconfiguration could expose wrong user's data | Operator generates subPath from HMAC of `user_id + agent_name + cluster_id`. Manual subPath configuration is blocked by admission webhook. |

---

## 11. Roadblocks & Mitigations

| Roadblock | Impact | Mitigation |
|-----------|--------|------------|
| **Redis high-availability overhead** | Redis Sentinel requires 3 nodes; Redis Cluster requires 6 nodes; adds cost and ops complexity | For small deployments, single-node Redis with persistent volume is acceptable (no HA). HA is recommended for production. Provide Helm values profile `redis.ha: true/false`. |
| **pgvector recall quality** | Default HNSW index has tunable recall vs. performance tradeoff; wrong tuning leads to silent recall failures | Document `m` and `ef_construction` parameters in `MemoryStore` CRD. Provide eval script to measure recall@10 on sample queries. Default values are conservative (high recall, moderate performance). |
| **Context compression not yet native (G4)** | Without platform-level context compression, agents exceeding their context window fail with cryptic errors | Phase 2 deliverable. Workaround: agent code handles context window management manually. Platform provides `ContextWindowManager` utility class in Python SDK. |
| **Dapr state store migration** | Changing state store backend (e.g., Redis → PostgreSQL) requires migrating live state | Provide `edgectl state migrate` command that drains agent state to new backend with zero-downtime for idle agents. Active sessions must be gracefully terminated first. |
| **JuiceFS metadata server is a SPOF** | JuiceFS uses a metadata server (Redis or TiKV); if it fails, all file-based state is inaccessible | Production deployments use Redis Cluster as JuiceFS metadata store. For extreme HA, use TiKV. Document HA configuration in the platform runbook. |
| **pgvector doesn't scale write-heavy workloads** | Many agents writing memories simultaneously can overwhelm a single pgvector instance | Use PgBouncer connection pooling. For >100 concurrent agents, consider Citus (distributed PostgreSQL) or an external vector DB (Weaviate, Qdrant) via `MemoryStore` CRD backend swap. |

---

## 12. Frequently Asked Questions

**Q: Why three tiers? Why not just put everything in S3?**
> Latency requirements differ by tier. In-process memory is nanoseconds; Redis is submillisecond; S3 is 10-100ms. An agent that loads its entire history from S3 on every reasoning step would be 100x slower than one using Redis for hot state and S3 only for archival. The three-tier model matches data temperature to storage cost and latency.

**Q: What happens to Tier 2 session state if Redis goes down?**
> Agents with active sessions degrade gracefully: they lose the in-Redis portion of session state (working memory) but not the conversation history (which is in the agent's context window). On Redis recovery, state is re-synced. For HA: Redis Sentinel (2 replicas + sentinel) prevents single-node failure.

**Q: Can I use an external vector database (Weaviate, Qdrant, Milvus) instead of pgvector?**
> Yes. The pgvector schema and recall API are abstracted behind the `MemoryStore` CRD (Phase 5). The platform ships with pgvector as default. Alternative backends (Weaviate, Qdrant) are configured by changing the `MemoryStore.spec.backend` field. Agent code does not change.

**Q: How is Tier 3 persistent state isolated between users?**
> The operator generates a unique subPath for each `(user_id, agent_name)` pair using HMAC-SHA256. This subPath is mounted at the agent's expected path (e.g., `~/.hermes/`). User Alice cannot access User Bob's subPath because the HMAC is keyed to the user's identity token, verified by the admission webhook.

**Q: Is there a size limit on what an agent can store?**
> Tier 1 (in-process): limited by MicroVM memory allocation (`AgentDeployment.spec.compute.memory`). Tier 2 (Redis): configurable per-session TTL + LRU eviction. Tier 3 (object storage): effectively unlimited (S3/MinIO). The `MemoryStore` CRD (Phase 5) will add explicit quota enforcement per agent.

**Q: How do LangGraph checkpoints map to the three tiers?**
> LangGraph checkpoints (state graph snapshots between nodes) map to Tier 2 (Dapr-backed Redis). Each checkpoint is a serialized state dict stored under the session key. On agent wake-up, the latest checkpoint is loaded and the graph resumes from where it left off. Checkpoint history (for time-travel debugging) is written to Tier 3 (S3) with configurable retention.

---

## 13. Official Resources

> Dependencies and reference implementations for EdgeCore's three-tier state architecture.

### State Backends

| Component | Official Link | Role in EdgeCore | Tier |
|-----------|--------------|-----------------|------|
| Dapr State Management | [docs.dapr.io/.../state-management](https://docs.dapr.io/developing-applications/building-blocks/state-management/) | State abstraction API | 2 |
| Redis | [redis.io/docs/latest](https://redis.io/docs/latest/) | Hot session state; LRU eviction | 2 |
| MinIO | [min.io/docs/minio/kubernetes/upstream](https://min.io/docs/minio/kubernetes/upstream/) | S3-compatible object storage; self-hosted | 3 |
| JuiceFS | [juicefs.com/docs/community/introduction](https://juicefs.com/docs/community/introduction/) | POSIX filesystem over S3/object storage | 3 |
| pgvector | [github.com/pgvector/pgvector](https://github.com/pgvector/pgvector) | Long-term semantic memory; vector similarity | 3 |
| PgBouncer | [pgbouncer.org](https://www.pgbouncer.org/) | Connection pooling for pgvector at scale | 3 |

### Framework State APIs

| Framework | Official Link | State Model |
|-----------|--------------|-------------|
| LangGraph Persistence | [langchain-ai.github.io/langgraph/concepts/persistence](https://langchain-ai.github.io/langgraph/concepts/persistence/) | Checkpointers; state graph snapshots |
| ADK Sessions API | [google.github.io/adk-docs/sessions](https://google.github.io/adk-docs/sessions/) | Session + memory bank |
| Dapr Actors | [docs.dapr.io/.../actors](https://docs.dapr.io/developing-applications/building-blocks/actors/) | Actor model for stateful agents |
| OpenAI Responses API | [platform.openai.com/docs/api-reference/responses](https://platform.openai.com/docs/api-reference/responses) | Server-side stateful conversation (comparison) |

### Vector Search

| Component | Official Link | Algorithm |
|-----------|--------------|----------|
| pgvector HNSW | [github.com/pgvector/pgvector#hnsw](https://github.com/pgvector/pgvector#hnsw) | Hierarchical Navigable Small World index |
| Weaviate | [weaviate.io/developers/weaviate](https://weaviate.io/developers/weaviate) | Alternative vector DB backend |
| Qdrant | [qdrant.tech/documentation](https://qdrant.tech/documentation/) | Alternative vector DB backend |
| Citus | [citusdata.com/citus-opensource](https://www.citusdata.com/citus-opensource/) | Distributed PostgreSQL for high write volume |
