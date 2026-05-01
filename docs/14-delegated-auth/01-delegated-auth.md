# Delegated Authentication: Short-Lived Credentials for Agent-on-Behalf-of-User

> **Cross-refs:** [Manifesto](../../MANIFESTO.md) | [SOTA Assessment](../00-sota-assessment/01-sota-assessment.md) | [Architecture](../03-architecture/01-architecture-overview.md) | [Security & Identity](../08-security-and-identity/01-security-and-identity.md) | [Agent Exposition](../12-agent-exposition/01-agent-exposition.md) | [Agent Catalog](../13-agent-catalog/01-agent-catalog.md) | [Gateway & Protocols](../06-gateway-and-protocols/01-gateway-and-protocols.md) | [Compute Plane](../05-compute-plane/01-compute-plane.md)

---

## 1. WHY: The Accountability Gap

Every AI agent on EdgeCore is a service with its own Kubernetes identity. When a human user H1 asks an agent to call a tool on their behalf, a question arises: **whose identity should the tool see?**

The naive answer — use the agent's service identity — is wrong, and dangerous.

```
The Accountability Gap

H1 (human) ──▶ orchestrator-agent ──▶ web-search-tool
                        │
              Whose identity does the tool see?

Naive:  orchestrator-agent's service account
        → Tool has no idea which human initiated the call
        → Agent can call the tool without H1's knowledge
        → Quota enforcement is per-agent, not per-user
        → Audit log shows: actor=orchestrator-agent (H1 is invisible)
        → CONFUSED DEPUTY vulnerability

Correct: H1's delegated identity, scoped to this exact task
        → Tool enforces H1's ACLs and quota
        → Audit log shows: sub=H1, actor=orchestrator-agent
        → Token expires when task ends (5–15 minutes)
        → Agent cannot go beyond what H1 explicitly authorized
```

This is the **confused deputy problem**: an agent that holds elevated service privileges can be manipulated into using those privileges on behalf of a principal that did not actually authorize that specific action. The confused deputy problem is not hypothetical — it is the default behavior of every agent platform that does not solve this problem explicitly.

### 1.1 Multi-Hop Makes It Worse

```
H1 → orchestrator-agent → research-agent → web-search-tool
                                         → file-write-tool
```

In a chained invocation:
- The original H1 request propagates three hops
- Each hop can potentially escalate scope
- Without a cross-cutting identity mechanism, the file-write-tool cannot determine whether H1 authorized writing — it sees only the research-agent's identity
- A compromised orchestrator-agent could instruct the research-agent to write to any file the agent service account can reach

**The solution requires three properties:**

1. **Identity propagation** — H1's identity travels with every hop
2. **Scope non-expansion** — each hop can only have ≤ the scope of the previous hop
3. **Workload binding** — the token is cryptographically bound to the specific agent invoking it

---

## 2. First Principles

| # | Principle | Statement |
|---|-----------|-----------|
| P1 | Minimal privilege | An agent receives only the permissions required for its specific, declared task |
| P2 | Time-bounded | Every delegated credential expires when the task ends (default 5 min, max 15 min) |
| P3 | Traceable | Every tool call is auditable back to H1's original request via an immutable transaction ID |
| P4 | Revocable | H1 or the platform can cancel in-flight delegations at any time |
| P5 | Confused deputy prevention | An agent cannot use H1's credentials beyond the specific tools H1 authorized for this task |
| P6 | Non-repudiation | The audit trail cryptographically proves which agent used which credentials for which task |

These principles are not aspirational. Each maps directly to a mechanism described in this document.

---

## 3. The Three Delegation Patterns

### Pattern A: Direct (H1 → Agent → Tool)

```
H1 ──[JWT]──▶ Gateway ──▶ orchestrator-agent
                                │
                          requests Txn-Token
                          from TTS (subject=H1, actor=orchestrator)
                                │
                           ◀────┘ (Txn-Token, TTL=5min)
                                │
                          ──[Txn-Token]──▶ web-search-tool
```

The simplest case. The agent requests a single scoped token for a single tool call.

### Pattern B: Chained (H1 → Orchestrator → Sub-agent → Tool)

```
H1 ──[JWT]──▶ orchestrator-agent
                     │
             exchanges H1 JWT for compound token (act claim)
                     │
             ──[compound token]──▶ research-agent
                                         │
                                 exchanges for Txn-Token
                                 (sub=H1, req_wl=research-agent, nested act chain)
                                         │
                                   ──[Txn-Token]──▶ web-search-tool
```

The nested `act` claim in the compound token encodes the entire delegation chain. The tool sees the full chain: `sub=H1 → orchestrator-agent → research-agent`.

### Pattern C: Pre-Authorized (Session-Level Grant)

```
H1 starts a long-running session:
  POST /v1/sessions
  Authorization: Bearer <H1-JWT>
  Body: { "approved_tools": ["web-search", "file-read"], "ttl": 900 }

EdgeCore:
  - Issues a TaskScope CRD for the session
  - Pre-exchanges H1's token for session-scoped Txn-Tokens
  - Stores in Delegation Vault (Redis, TTL=900s)

During session:
  Agent ──▶ Delegation Vault ──▶ retrieves pre-issued Txn-Token ──▶ tool
```

Used for interactive sessions where repeated JIT exchanges would add latency. H1's explicit up-front approval replaces per-call exchanges.

---

## 4. RFC 8693 — OAuth 2.0 Token Exchange

Token Exchange ([RFC 8693](https://www.rfc-editor.org/rfc/rfc8693)) is the foundational standard. It extends the OAuth 2.0 token endpoint with a new grant type that converts one token into another with a different subject, scope, or token type.

### 4.1 Request Parameters

```http
POST /realms/edgecore/protocol/openid-connect/token
Content-Type: application/x-www-form-urlencoded
Authorization: Bearer <agent-service-token>
DPoP: <agent-DPoP-proof-JWT>

grant_type=urn:ietf:params:oauth:grant-type:token-exchange
&subject_token=<H1-access-token>
&subject_token_type=urn:ietf:params:oauth:token-type:access_token
&actor_token=<agent-SPIFFE-JWT-SVID>
&actor_token_type=urn:ietf:params:oauth:token-type:jwt
&requested_token_type=urn:ietf:params:oauth:token-type:access_token
&scope=search:read
&resource=https://web-search.edgecore.io/
&authorization_details=[{"type":"tool_access","tool_id":"web-search","operation":"search"}]
```

| Parameter | Value | Purpose |
|-----------|-------|---------|
| `grant_type` | `urn:ietf:params:oauth:grant-type:token-exchange` | RFC 8693 grant type |
| `subject_token` | H1's access token | The token being delegated |
| `subject_token_type` | `…:access_token` | Declares subject_token format |
| `actor_token` | Agent's SPIFFE JWT-SVID | The agent's verifiable workload identity |
| `actor_token_type` | `…:jwt` | Declares actor_token format |
| `requested_token_type` | `…:access_token` or `…:txn_token` | Type of output token |
| `scope` | `search:read` | Requested scope (must be ⊆ H1's scope) |
| `resource` | Tool URL (RFC 8707) | Audience restriction to specific tool |
| `authorization_details` | JSON (RFC 9396) | Fine-grained tool + operation + resource |

### 4.2 The `act` Claim in Compound Tokens

The returned access token contains an `act` claim encoding the delegation chain:

```json
{
  "iss": "https://keycloak.edgecore.io/realms/edgecore",
  "sub": "h1-uuid",
  "exp": 1747296300,
  "scope": "search:read",
  "act": {
    "sub": "spiffe://edgecore.io/ns/agents/sa/orchestrator-agent"
  }
}
```

For chained delegation, `act` nests:

```json
{
  "sub": "h1-uuid",
  "act": {
    "sub": "spiffe://edgecore.io/ns/agents/sa/orchestrator-agent",
    "act": {
      "sub": "spiffe://edgecore.io/ns/agents/sa/research-agent"
    }
  }
}
```

### 4.3 Keycloak v26.1 Token Exchange Configuration

Keycloak must have the Token Exchange preview feature enabled:

```yaml
# keycloak-config.yaml
apiVersion: k8s.keycloak.org/v2alpha1
kind: Keycloak
metadata:
  name: edgecore-keycloak
  namespace: identity
spec:
  features:
    enabled:
      - token-exchange          # RFC 8693
      - dpop                    # RFC 9449
  additionalOptions:
    - name: spi-transaction-token-service-enabled
      value: "true"
```

OPA policy gating the token exchange:

```rego
# opa/token-exchange-policy.rego
package edgecore.token_exchange

import future.keywords

default allow := false

allow if {
  # Agent SPIFFE ID must match a DelegatedCredential
  some dc in data.edgecore.delegated_credentials
  dc.spec.requestingWorkload.spiffeId == input.actor_token_claims.sub
  # Requested scope must be subset of H1's scope
  requested_scope_set := {s | s := split(input.requested_scope, " ")[_]}
  granted_scope_set := {s | s := split(input.subject_token_claims.scope, " ")[_]}
  requested_scope_set - granted_scope_set == set()
  # Requested tool must be in DelegatedCredential allowedTools
  some tool in dc.spec.allowedTools
  tool.toolId == input.authorization_details[0].tool_id
  input.authorization_details[0].operation in tool.operations
}
```

---

## 5. Transaction Tokens (draft-ietf-oauth-transaction-tokens-08)

Transaction Tokens (Txn-Tokens, [IETF Internet Draft, March 2026](https://datatracker.ietf.org/doc/draft-ietf-oauth-transaction-tokens/)) solve the multi-hop identity propagation problem in zero-trust environments. They are the SOTA mechanism for carrying H1's identity through a chain of microservice/agent calls as of May 2026.

### 5.1 What a Transaction Token Is

A Txn-Token is a short-lived, signed JWT (`typ: txntoken+jwt`) issued by a **Transaction Token Service (TTS)** and passed between services using the `Txn-Token` HTTP header (NOT the `Authorization` header).

Key properties:
- Immutable transaction context (`tctx`) — cannot be changed at any hop
- Carries the originating principal (`sub` = H1's ID)
- Carries the requesting workload identity (`req_wl` = agent's SPIFFE ID)
- Carries the requester context (`rctx` = H1's IP, authentication method)
- Scope MUST NOT be expanded by any subsequent TTS request
- `txn` (transaction ID) is globally unique and immutable across hops

### 5.2 Requesting a Txn-Token

To request a Txn-Token (instead of a standard RFC 8693 compound token), set `requested_token_type=urn:ietf:params:oauth:token-type:txn_token`:

```http
POST /realms/edgecore/protocol/openid-connect/token
Content-Type: application/x-www-form-urlencoded
Authorization: Bearer <agent-service-token>
DPoP: <agent-DPoP-proof>

grant_type=urn:ietf:params:oauth:grant-type:token-exchange
&subject_token=<H1-access-token>
&subject_token_type=urn:ietf:params:oauth:token-type:access_token
&actor_token=<agent-SPIFFE-JWT-SVID>
&actor_token_type=urn:ietf:params:oauth:token-type:jwt
&requested_token_type=urn:ietf:params:oauth:token-type:txn_token
&audience=edgecore.io
&scope=search:read
&authorization_details=[{"type":"tool_access","tool_id":"web-search","operation":"search"}]
```

### 5.3 Txn-Token Structure

```json
{
  "typ": "txntoken+jwt",
  "alg": "ES256",
  "kid": "tts-signing-key-2026-01"
}
.
{
  "iss": "https://keycloak.edgecore.io/realms/edgecore",
  "iat": 1747296000,
  "exp": 1747296300,
  "aud": "edgecore.io",
  "txn": "txn-4a7b-c9d2-ef01-2345",
  "sub": "h1-uuid",
  "scope": "search:read",
  "tctx": {
    "tool_id": "web-search",
    "operation": "search",
    "resource_pattern": "https://search.example.com/*"
  },
  "rctx": {
    "ip": "10.0.0.1",
    "authn_method": "oidc_sso",
    "user_agent": "Mozilla/5.0 (compatible; EdgeCore-Client)"
  },
  "req_wl": "spiffe://edgecore.io/ns/agents/sa/orchestrator-agent",
  "cnf": {
    "jkt": "0ZcOCORZNYy-DWpqq30jZyJGHTN0d2HglBV3uiguA4I"
  }
}
```

| Claim | Description | Immutable? |
|-------|-------------|------------|
| `txn` | Globally unique transaction ID (UUIDv4) | Yes |
| `sub` | H1's user ID (originating principal) | Yes |
| `aud` | Trust domain (`edgecore.io`) | Yes |
| `tctx` | Transaction context: tool, operation, resource | Yes |
| `rctx` | Requester context: H1's IP, auth method | Yes |
| `req_wl` | Requesting workload SPIFFE ID | Per-hop replacement |
| `scope` | Delegated scope (only ⊆ H1's scope) | Cannot be expanded |
| `exp` | Expiry (max 15 min from `iat`) | Set at issuance |
| `cnf.jkt` | DPoP key thumbprint for the requesting agent | Per-hop replacement |

### 5.4 The `Txn-Token` HTTP Header

Txn-Tokens are passed in a **dedicated header**, not the `Authorization` header:

```http
POST /search HTTP/1.1
Host: web-search.edgecore.io
Txn-Token: eyJ0eXAiOiJ0eG50b2tlbit...
Authorization: DPoP <agent-access-token>
DPoP: <DPoP-proof-JWT>
Content-Type: application/json

{"query": "transformer neural networks 2026"}
```

This separation ensures:
- Tools receiving a `Txn-Token` know it is an inter-service identity propagation token, not an end-user bearer token
- The `Authorization` header still carries the agent's own access token (DPoP-bound)
- Tools can enforce both: "is the requesting agent authorized?" AND "is H1's identity present and valid?"

### 5.5 Replacement Tokens in Multi-Hop Flows

When the orchestrator-agent passes a Txn-Token to a sub-agent (research-agent), the sub-agent must request a **replacement Txn-Token** from the TTS before calling its own tools. The replacement MUST:

- Carry the same `txn` value (transaction ID is immutable)
- Carry the same `sub` value (H1's identity is immutable)
- Carry the same `aud` value
- Have a new `req_wl` = research-agent's SPIFFE ID
- Have `scope` ⊆ the original Txn-Token's scope (never expanded)
- Have `tctx` consistent with the new tool being called

```http
POST /realms/edgecore/protocol/openid-connect/token

grant_type=urn:ietf:params:oauth:grant-type:token-exchange
&subject_token=<original-Txn-Token>
&subject_token_type=urn:ietf:params:oauth:token-type:txn_token
&actor_token=<research-agent-SPIFFE-JWT-SVID>
&actor_token_type=urn:ietf:params:oauth:token-type:jwt
&requested_token_type=urn:ietf:params:oauth:token-type:txn_token
&audience=edgecore.io
&scope=search:read
&authorization_details=[{"type":"tool_access","tool_id":"web-search","operation":"search"}]
```

The TTS validates:
1. The incoming Txn-Token signature is valid
2. The research-agent's SPIFFE ID is in a `DelegatedCredential` that permits this tool
3. The requested scope ⊆ the incoming Txn-Token's scope
4. The `tctx` is consistent with the tool being invoked

---

## 6. DPoP Token Binding (RFC 9449)

DPoP (Demonstrating Proof of Possession, [RFC 9449](https://www.rfc-editor.org/rfc/rfc9449), September 2023) prevents token theft and replay by cryptographically binding every token to the agent's private key.

### 6.1 Why DPoP for Agents

Without DPoP, a Txn-Token or access token stolen from one agent can be replayed by any other process. DPoP ensures:
- The token can only be used by the entity holding the private key
- Each HTTP request requires a fresh proof (different `jti` and `ath`)
- A proof is bound to a specific HTTP method and URI
- Token theft from a compromised agent is useless without the private key

### 6.2 DPoP Proof JWT Structure

Each agent generates an ephemeral EC P-256 key pair at startup. For every HTTP request, it creates a DPoP proof:

```json
{
  "typ": "dpop+jwt",
  "alg": "ES256",
  "jwk": {
    "kty": "EC",
    "crv": "P-256",
    "x": "l8tFrhx-34tV3hRICRDY9zCkDlpBhF42UQUfWVAWBFs",
    "y": "9VE4jf_Ok_o64zbTTlcuNJajHmt6v9TDVrU0CdvGRDA"
  }
}
.
{
  "jti": "unique-proof-id-per-request",
  "htm": "POST",
  "htu": "https://web-search.edgecore.io/search",
  "iat": 1747296120,
  "ath": "fUHyO2r2Z3DZ53EsNrWBb0xWXoaNy59IiKCAqksmQEo"
}
```

| Claim | Purpose |
|-------|---------|
| `typ` | `dpop+jwt` — identifies this as a DPoP proof |
| `alg` | `ES256` — asymmetric algorithm (RS256 also acceptable) |
| `jwk` | Agent's **public** key (private key never leaves the agent) |
| `jti` | Unique ID per request — prevents replay |
| `htm` | HTTP method — binds proof to this method |
| `htu` | HTTP URI — binds proof to this exact endpoint |
| `iat` | Issuance time — servers reject proofs older than ~60 seconds |
| `ath` | SHA-256 hash of the access token — binds proof to specific token |

### 6.3 DPoP-Bound Token Issuance

When the TTS issues a Txn-Token with DPoP binding, it embeds the agent's public key thumbprint in the `cnf` claim:

```json
{
  "cnf": {
    "jkt": "0ZcOCORZNYy-DWpqq30jZyJGHTN0d2HglBV3uiguA4I"
  }
}
```

The receiving tool validates:
1. A valid `DPoP` header is present
2. The DPoP proof `jwk` public key thumbprint matches `cnf.jkt` in the Txn-Token
3. `htm` matches the HTTP method of the current request
4. `htu` matches the HTTP URI of the current request
5. `ath` = `base64url(SHA-256(access_token_bytes))`
6. `iat` is within acceptable window (default: ±60 seconds)
7. `jti` has not been seen before (replay prevention)

### 6.4 Key Storage in MicroVM

Agent private keys are generated by the Kata/Firecracker MicroVM bootstrap process and stored in a memory-only keystore (never on disk, never in environment variables):

```
MicroVM bootstrap:
  1. Generate EC P-256 key pair in MicroVM kernel keyring
  2. Key stored in Linux kernel's key retention service (keyctl)
  3. Public key exported via /run/agent-identity/public-key.pem
  4. Private key never accessible from userspace directly
  5. DPoP proof generation calls kernel via OpenSSL ENGINE interface
```

If the MicroVM is destroyed, the key pair is irrevocably gone. There is no key persistence across task sessions.

---

## 7. Rich Authorization Requests (RFC 9396)

RAR ([RFC 9396](https://www.rfc-editor.org/rfc/rfc9396), November 2023) allows the token exchange request to specify not just a scope string but a structured `authorization_details` object describing exactly what the agent wants to do.

### 7.1 Why Scope Strings Are Insufficient

`scope=search:read` is too coarse. It allows the agent to:
- Call any search endpoint
- Return any number of results
- Search for any query

RAR enables: "call the `web-search` tool, only the `search` operation, only against `https://search.example.com/*`, with a maximum of 10 results".

### 7.2 `authorization_details` in Token Exchange

```json
[
  {
    "type": "tool_access",
    "tool_id": "web-search",
    "operation": "search",
    "resource_pattern": "https://search.example.com/*",
    "constraints": {
      "max_results": 10,
      "allowed_query_types": ["keyword", "semantic"]
    }
  }
]
```

The TTS validates these details against the `DelegatedCredential` CRD. The Txn-Token's `tctx` claim is populated from `authorization_details`.

### 7.3 RAR in the Txn-Token `tctx` Claim

```json
"tctx": {
  "tool_id": "web-search",
  "operation": "search",
  "resource_pattern": "https://search.example.com/*",
  "constraints": {
    "max_results": 10
  }
}
```

Tools receive `tctx` as an immutable, TTS-signed contract. They MUST enforce the constraints.

---

## 8. EdgeCore CRDs

### 8.1 `DelegatedCredential` CRD

Declares the permitted delegation envelope for a workload-to-tool pair. This is the authorization policy for delegation.

```yaml
apiVersion: edgecore.io/v1alpha1
kind: DelegatedCredential
metadata:
  name: orchestrator-agent-web-search-delegation
  namespace: agents
spec:
  # Who can delegate (the human/agent initiating the task)
  delegatingPrincipal:
    type: human          # human | agent
    minAuthLevel: aal2   # NIST 800-63 AAL2 minimum

  # Which workload is allowed to hold the delegated token
  requestingWorkload:
    spiffeId: spiffe://edgecore.io/ns/agents/sa/orchestrator-agent

  # Which tools the delegated token may access
  allowedTools:
    - toolId: web-search
      operations: [search]
      resourcePattern: "https://search.example.com/*"
      constraints:
        maxResults: 20
    - toolId: file-read
      operations: [read]
      resourcePattern: "s3://edgecore-data/research/*"

  # Token constraints
  tokenConstraints:
    maxTtlSeconds: 900        # 15 min absolute maximum
    defaultTtlSeconds: 300    # 5 min default
    scopeLimit:               # Cannot exceed these scopes
      - "search:read"
      - "files:read"
    dpopRequired: true        # Agent MUST present DPoP proof

  # Revocation
  revocable: true
  revocationNotifyUrl: "https://agent-gateway.edgecore.io/webhooks/revocation"
```

OPA uses `DelegatedCredential` objects as `data.edgecore.delegated_credentials` when evaluating token exchange requests.

### 8.2 `TaskScope` CRD

Created per task invocation. Records the active delegation for a specific task session.

```yaml
apiVersion: edgecore.io/v1alpha1
kind: TaskScope
metadata:
  name: research-task-20260515-abc123
  namespace: agents
spec:
  delegationRef: orchestrator-agent-web-search-delegation
  requestingAgent: orchestrator-agent
  onBehalfOf:
    userId: h1-uuid
    sessionId: session-xyz-789
    originalRequestId: req-abc-456
  tools:
    - toolId: web-search
      operations: [search]
      allowedQueries:
        - pattern: "*"
  issuedAt: "2026-05-15T10:00:00Z"
  expiresAt: "2026-05-15T10:05:00Z"
  txnId: "txn-4a7b-c9d2-ef01-2345"
status:
  phase: Active             # Active | Expired | Revoked
  tokenIssuedAt: "2026-05-15T10:00:00Z"
  lastUsedAt: "2026-05-15T10:01:30Z"
  callCount: 3
  revocationReason: ""
```

`TaskScope` objects are the authoritative record for:
- Active delegation introspection (OPA policy lookups)
- Audit trail (kubectl get taskscopes --all-namespaces)
- Revocation (update `.status.phase = Revoked`)
- Metrics (how many tool calls used delegated credentials)

---

## 9. The Token Exchange Service (TTS)

The TTS is implemented as a Keycloak extension within the EdgeCore Identity realm. It is the only entity that issues Txn-Tokens.

```
TTS Request Processing Pipeline

1. Receive token exchange request (RFC 8693)
2. Validate actor_token (SPIFFE JWT-SVID)
   → Verify SPIRE workload certificate
   → Extract agent SPIFFE ID
3. Validate subject_token (H1's access token)
   → Check token is active (Keycloak introspection)
   → Extract H1's sub, scope, aal
4. OPA policy check (data.edgecore.token_exchange)
   → DelegatedCredential lookup for (SPIFFE ID, tool_id) pair
   → Scope subset validation
   → AAL level check
   → AgentAccessPolicy check (can H1 invoke this agent?)
5. Build Txn-Token claims
   → txn: new UUIDv4
   → sub: H1's sub claim
   → scope: intersection of requested scope and H1's scope
   → tctx: from authorization_details
   → rctx: from H1's token metadata (IP, authn method)
   → req_wl: agent's SPIFFE ID
   → exp: now + min(requested_ttl, DelegatedCredential.maxTtlSeconds)
   → cnf.jkt: from DPoP proof public key
6. Sign Txn-Token (TTS signing key, ES256)
7. Create TaskScope CRD
8. Store in Delegation Vault (Redis, key TTL = token TTL)
9. Emit audit event (OpenTelemetry span: token_exchange)
10. Return Txn-Token to agent
```

### 9.1 TTS Signing Keys

```yaml
# TTS signing key rotation (every 24h)
apiVersion: edgecore.io/v1alpha1
kind: TokenSigningKey
metadata:
  name: tts-signing-key-2026-05
  namespace: identity
spec:
  algorithm: ES256
  rotationInterval: 24h
  keySize: 256           # bits
  publishedAt: ".well-known/txn-token-jwks"
```

Tools fetch the TTS JWKS from `https://keycloak.edgecore.io/realms/edgecore/.well-known/txn-token-jwks` to validate Txn-Token signatures.

---

## 10. Delegation Vault

The Delegation Vault is a scoped Redis keyspace that stores active delegated tokens for fast retrieval during task execution, without requiring a new TTS round-trip on every tool call.

```
Vault Architecture

Redis Keyspace: delegation:{namespace}:{task-id}:{tool-id}
  → Value: { txn_token: "...", expires_at: 1747296300 }
  → Redis TTL: aligned with token exp claim
  → Key ACL: readable only by the agent's service account

Vault Operations:
  PUT  → Called by TTS after token issuance
  GET  → Called by agent before tool invocation
          Returns 404 if expired (agent must re-request)
  DEL  → Called on revocation (TaskScope.status.phase = Revoked)
          Cascades to all tokens for the same txnId

OPA enforcement on GET:
  - Agent SPIFFE ID must match DelegatedCredential.requestingWorkload
  - Tool ID must match DelegatedCredential.allowedTools[*].toolId
  - Token must not be expired
```

---

## 11. JIT vs Pre-Authorized Delegation

### 11.1 JIT (Just-In-Time)

The agent requests a new Txn-Token immediately before each tool call. Best for:
- Low-frequency tool calls
- Highest security (token lifetime is minimal)
- Scenarios where H1's permissions may change during a session

```
Latency: +50–100ms per first tool call (TTS round-trip)
Security: Highest (token issued ≈ token used)
```

### 11.2 Pre-Authorized

H1 grants approval for a set of tools at session start. TTS issues tokens upfront. Best for:
- High-frequency tool calls within a session
- Interactive sessions requiring low latency
- Predictable tool access patterns

```
Latency: +0ms per tool call (vault lookup ≈ 1ms)
Security: Slightly lower (token is valid from session start, not from call time)
Maximum pre-authorization window: 15 min (enforced by DelegatedCredential.maxTtlSeconds)
```

### 11.3 Automatic Fallback

The EdgeCore agent runtime library checks:
1. Delegation Vault → found and not expired → use it
2. Not found or expired → JIT token exchange → store in vault → use it

---

## 12. Revocation

H1 or an administrator can revoke all active delegations for a session at any time.

### 12.1 Revocation API

```http
DELETE /v1/sessions/{session-id}/delegations
Authorization: Bearer <H1-access-token>
```

or revoke a specific tool delegation:

```http
DELETE /v1/sessions/{session-id}/delegations/{delegation-id}
Authorization: Bearer <H1-access-token>
```

### 12.2 Revocation Cascade

```
1. EdgeCore API: set TaskScope.status.phase = Revoked
2. Delegation Vault: DEL delegation:{ns}:{task-id}:*
3. Keycloak: revoke subject_token via RFC 7009 token revocation endpoint
   POST /realms/edgecore/protocol/openid-connect/revoke
   token=<H1-access-token>&token_type_hint=access_token
4. Emit revocation event → OPA policy cache invalidated
5. Any in-flight tool call presenting a revoked Txn-Token:
   → Tool calls Keycloak introspection endpoint
   → POST /realms/edgecore/protocol/openid-connect/token/introspect
   → Receives { "active": false }
   → Tool returns HTTP 401
```

### 12.3 Token Introspection by Tools

Tools performing sensitive operations SHOULD call the Keycloak introspection endpoint to verify the token is still active:

```http
POST /realms/edgecore/protocol/openid-connect/token/introspect
Authorization: Basic <tool-client-credentials>
Content-Type: application/x-www-form-urlencoded

token=<txn-token>&token_type_hint=txn_token
```

Response:

```json
{
  "active": true,
  "sub": "h1-uuid",
  "txn": "txn-4a7b-c9d2-ef01-2345",
  "scope": "search:read",
  "exp": 1747296300
}
```

---

## 13. Audit Trail

Every delegated tool call leaves a cryptographically traceable audit trail across four log sources.

### 13.1 Audit Chain

```
H1's original request
    │
    │  [1] EdgeCore Gateway log
    │      { req_id: "req-abc", user: "h1-uuid", agent: "orchestrator", method: "POST" }
    │
    ▼
TTS token exchange
    │
    │  [2] TTS audit log (OpenTelemetry span)
    │      { span: "token_exchange", sub: "h1-uuid", actor: "orchestrator-agent",
    │        txn: "txn-4a7b...", scope: "search:read", tool: "web-search",
    │        granted: true, opa_rule: "DelegatedCredential/orchestrator-search" }
    │
    ▼
Agent tool call
    │
    │  [3] Istio access log
    │      { src: "orchestrator-agent", dst: "web-search-tool",
    │        method: "POST", path: "/search", status: 200,
    │        txn_token_sub: "h1-uuid", txn_id: "txn-4a7b..." }
    │
    ▼
Tool execution
    │
    │  [4] Tool audit log
    │      { txn: "txn-4a7b...", sub: "h1-uuid", req_wl: "orchestrator-agent",
    │        tool: "web-search", op: "search", query_hash: "sha256:...",
    │        results_count: 8, duration_ms: 234 }
```

All four logs share the `txn` claim as a correlation key. In Grafana Tempo:

```
trace_id: txn-4a7b-c9d2-ef01-2345
  └─ span: gateway_request (req-abc-456)
  └─ span: token_exchange (TTS)
  └─ span: tool_call (orchestrator → web-search)
  └─ span: tool_execution (web-search)
```

### 13.2 TaskScope as Audit Record

`TaskScope` CRDs persist in Kubernetes etcd as an immutable audit record:

```bash
# Query all active delegations for a user
kubectl get taskscopes -A -o json | \
  jq '.items[] | select(.spec.onBehalfOf.userId == "h1-uuid")'

# Query all delegations using a specific tool
kubectl get taskscopes -A -o json | \
  jq '.items[] | select(.spec.tools[].toolId == "web-search")'
```

---

## 14. Security Properties

### 14.1 Confused Deputy Prevention

```
Without delegation:
  Agent service account has access to ALL tools (service-level permission)
  Any request can trigger any tool call
  H1's authorization is not enforced at the tool level

With DelegatedCredential + Txn-Token:
  Each DelegatedCredential entry declares:
    { requesting_workload: "orchestrator", allowed_tools: ["web-search"] }
  The TTS will NOT issue a Txn-Token for:
    - orchestrator-agent + file-delete-tool (not in DelegatedCredential)
    - research-agent + orchestrator's DelegatedCredential (wrong SPIFFE ID)
  Even if the orchestrator is fully compromised, it cannot obtain
  a Txn-Token for tools outside its DelegatedCredential envelope.
```

### 14.2 Scope Non-Expansion

The TTS enforces at issuance time:

```
scope(Txn-Token) ⊆ scope(H1 access token)
```

If H1's token has `scope=search:read files:read` and an agent requests `scope=files:write`, the TTS rejects the request with `insufficient_scope`.

### 14.3 Non-Repudiation

Given a tool call, the following chain can always be reconstructed:

```
tool call → txn claim → TTS audit log → subject_token → H1's original JWT
                                       → actor_token → agent SPIFFE ID
                                       → TaskScope CRD → original request ID
```

This chain is cryptographically signed at each step:
- H1's JWT: signed by Keycloak (RS256)
- Actor token: signed by SPIRE (ECDSA)
- Txn-Token: signed by TTS (ES256)
- DPoP proof: signed by agent (ES256)

### 14.4 Defence Against Common Attacks

| Attack | Mitigation |
|--------|-----------|
| Token theft | DPoP binding: stolen token unusable without the agent's private key |
| Replay attack | DPoP `jti` uniqueness + `iat` time window (±60s) |
| Scope escalation | TTS scope subset enforcement + OPA policy |
| Confused deputy | `DelegatedCredential` ties SPIFFE ID to specific tools |
| Lateral movement | Txn-Token `tctx` is immutable; cannot be used for a different tool |
| Session hijacking | Revocation cascade invalidates all tokens for a session |
| Long-lived token abuse | 5-min default TTL; max 15 min; no refresh tokens |
| Prompt injection attack on identity | Identity flows in signed JWT headers, never in message content |

---

## 15. End-to-End Example

**Scenario:** H1 asks: *"Find the latest research on transformer architectures and summarize the top three papers."*

### Step 1 — H1 → Gateway

```http
POST /v1/agents/orchestrator/invoke HTTP/1.1
Host: gateway.edgecore.io
Authorization: Bearer eyJhbGciOiJSUzI1NiI...  ← H1's JWT
Content-Type: application/json

{
  "messages": [{
    "role": "user",
    "content": "Find the latest research on transformer architectures and summarize the top three papers."
  }]
}
```

### Step 2 — Gateway injects identity into MicroVM

```
Kata/Firecracker MicroVM for orchestrator-agent receives:
  AGENT_USER_ID=h1-uuid
  AGENT_USER_EMAIL=h1@example.com
  AGENT_USER_GROUPS=researchers,users
  AGENT_USER_JWT=eyJhbGciOiJSUzI1NiI...  ← signed, never re-injected into prompt
```

### Step 3 — Orchestrator decides to use web-search + summarize tools

### Step 4 — Orchestrator → TTS (web-search Txn-Token)

```http
POST /realms/edgecore/protocol/openid-connect/token HTTP/1.1
Host: keycloak.edgecore.io
Content-Type: application/x-www-form-urlencoded
Authorization: Bearer <orchestrator-service-token>
DPoP: <orchestrator-DPoP-proof>

grant_type=urn:ietf:params:oauth:grant-type:token-exchange
&subject_token=eyJhbGciOiJSUzI1NiI...
&subject_token_type=urn:ietf:params:oauth:token-type:access_token
&actor_token=<orchestrator-SPIFFE-JWT-SVID>
&actor_token_type=urn:ietf:params:oauth:token-type:jwt
&requested_token_type=urn:ietf:params:oauth:token-type:txn_token
&audience=edgecore.io
&scope=search:read
&authorization_details=[{"type":"tool_access","tool_id":"web-search","operation":"search","constraints":{"max_results":10}}]
```

**TTS processing:**
1. Validates H1's JWT → active, scope includes `search:read`
2. Validates SPIFFE SVID → `orchestrator-agent` identity confirmed
3. OPA check → `DelegatedCredential/orchestrator-agent-web-search-delegation` permits this
4. Issues Txn-Token (TTL=5min, ES256, txn=`txn-4a7b...`)

### Step 5 — Orchestrator → web-search-tool

```http
POST /search HTTP/1.1
Host: web-search.edgecore.io
Txn-Token: eyJ0eXAiOiJ0eG50b2tlbit...  ← signed Txn-Token
Authorization: DPoP eyJhbGciOiJSUzI1NiI...
DPoP: <orchestrator-DPoP-proof-for-this-request>
Content-Type: application/json

{"query": "transformer architectures neural networks 2025 2026", "max_results": 10}
```

**web-search-tool validates:**
- Txn-Token signature ✓ (TTS public key from JWKS)
- `sub=h1-uuid` → H1's search quota applied
- `tctx.tool_id=web-search` ✓
- `cnf.jkt` matches DPoP proof key ✓
- DPoP `htm=POST`, `htu=https://web-search.edgecore.io/search` ✓
- DPoP `ath` = SHA-256(access-token) ✓
- `jti` not seen before ✓

Returns: 10 paper records.

### Step 6 — Orchestrator → TTS (summarize Txn-Token, chained delegation)

```http
POST /realms/edgecore/protocol/openid-connect/token

grant_type=urn:ietf:params:oauth:grant-type:token-exchange
&subject_token=<H1-access-token>
&requested_token_type=urn:ietf:params:oauth:token-type:txn_token
&audience=edgecore.io
&scope=summarize:read
&authorization_details=[{"type":"tool_access","tool_id":"summarize","operation":"summarize"}]
```

**TTS issues replacement Txn-Token:**
- Same `txn=txn-4a7b...` (immutable)
- Same `sub=h1-uuid` (immutable)
- `req_wl=orchestrator-agent`
- New `tctx = { tool_id: "summarize", operation: "summarize" }`

### Step 7 — H1 receives final summary

Orchestrator aggregates results and sends final response. All four audit logs contain `txn=txn-4a7b...` as the correlation key.

---

## 16. Integration with Other Platform Components

### 16.1 Identity Injection (Compute Plane)

Delegated credentials are injected as environment variables into the Kata/Firecracker MicroVM. They are **never injected into the LLM prompt**:

```
MicroVM env vars (set by EdgeCore operator, never by agent code):
  DELEGATED_TOKEN=<Txn-Token JWT>
  DELEGATION_ID=research-agent-web-search-delegation
  TASK_SCOPE_NAME=research-task-20260515-abc123
  TXN_ID=txn-4a7b-c9d2-ef01-2345
```

See [Compute Plane](../05-compute-plane/01-compute-plane.md) for MicroVM bootstrap details.

### 16.2 OPA Enforcement (Security & Identity)

OPA intercepts all tool calls via Istio `EnvoyFilter`. It checks:

```rego
# opa/tool-call-policy.rego
package edgecore.tool_call

default allow := false

allow if {
  # Txn-Token must be present
  txn_token := parse_txn_token(input.headers["txn-token"])
  # Token must not be expired
  time.now_ns() < txn_token.exp * 1e9
  # tctx must match the tool being called
  txn_token.tctx.tool_id == input.tool_id
  txn_token.tctx.operation in input.allowed_operations
  # req_wl must match the calling agent
  txn_token.req_wl == input.calling_agent_spiffe_id
  # TaskScope must be Active
  task_scope := data.edgecore.task_scopes[txn_token.txn]
  task_scope.status.phase == "Active"
}
```

See [Security & Identity](../08-security-and-identity/01-security-and-identity.md) for OPA policy architecture.

### 16.3 AgentAccessPolicy (Agent Exposition)

`AgentAccessPolicy` governs who can invoke which agent. The TTS checks `AgentAccessPolicy` before issuing Txn-Tokens to ensure H1 is permitted to invoke the requesting agent in the first place:

```yaml
apiVersion: edgecore.io/v1alpha1
kind: AgentAccessPolicy
metadata:
  name: orchestrator-access
  namespace: agents
spec:
  agentRef: orchestrator-agent
  rules:
    - subjects:
        groups: [researchers, users]
      verbs: [invoke]
      delegationAllowed: true     # This subject can trigger delegation flows
      allowedDelegationScopes:    # Scopes they can delegate
        - search:read
        - files:read
        - summarize:read
```

See [Agent Exposition](../12-agent-exposition/01-agent-exposition.md) for `AgentAccessPolicy` details.

### 16.4 Agent Catalog (Discovery)

`AgentCatalogEntry` records which tools an agent exposes and what delegation scopes it requires. The catalog drives UI consent prompts:

```yaml
apiVersion: edgecore.io/v1alpha1
kind: AgentCatalogEntry
metadata:
  name: orchestrator-agent
spec:
  requiredDelegations:
    - toolId: web-search
      minScope: search:read
      consentPrompt: "This agent will search the web on your behalf"
    - toolId: file-read
      minScope: files:read
      consentPrompt: "This agent may read files from your research folder"
```

See [Agent Catalog](../13-agent-catalog/01-agent-catalog.md) for catalog governance.

---

## 17. Operational Runbook

### 17.1 Diagnosing Delegation Failures

```bash
# View active TaskScopes for a user
kubectl get taskscopes -A -l user=h1-uuid

# Check TTS logs for a specific token exchange
kubectl logs -n identity deployment/keycloak -c tts \
  | grep "txn-4a7b"

# Check OPA denial reason
kubectl logs -n mesh deployment/opa-agent \
  | jq 'select(.decision_id == "xxx") | .result'

# Inspect a Txn-Token
echo "<base64-txn-token-payload>" | base64 -d | jq .

# Check DPoP proof validation failure
kubectl logs -n tools deployment/web-search-tool \
  | grep "dpop_validation_failed"
```

### 17.2 Emergency Revocation

```bash
# Revoke all delegations for a user (emergency)
edgecore revoke-delegations --user h1-uuid --all-sessions

# Revoke a specific session
edgecore revoke-delegations --session session-xyz-789

# Verify revocation
kubectl get taskscopes -A -l user=h1-uuid \
  -o jsonpath='{.items[*].status.phase}'
# Expected output: Revoked Revoked Revoked
```

### 17.3 Monitoring

Key metrics in Grafana (all prefixed `edgecore_delegation_`):

| Metric | Alert Threshold |
|--------|----------------|
| `token_exchange_latency_p99` | > 200ms |
| `token_exchange_error_rate` | > 1% |
| `active_task_scopes` | > 1000 per namespace |
| `expired_token_reuse_attempts` | > 0 |
| `scope_escalation_attempts` | > 0 |
| `dpop_validation_failures` | > 5/min |

---

## 18. Standards Reference

| Standard | Status | Role |
|----------|--------|------|
| [RFC 8693](https://www.rfc-editor.org/rfc/rfc8693) — OAuth 2.0 Token Exchange | Published 2020 | Foundation: converts tokens, establishes `act` claim |
| [RFC 9449](https://www.rfc-editor.org/rfc/rfc9449) — DPoP | Published 2023 | Key binding: prevents token theft and replay |
| [RFC 9396](https://www.rfc-editor.org/rfc/rfc9396) — Rich Authorization Requests | Published 2023 | Fine-grained scope: tool + operation + resource |
| [RFC 8707](https://www.rfc-editor.org/rfc/rfc8707) — Resource Indicators | Published 2020 | Audience restriction to specific tool URLs |
| [Transaction Tokens draft-08](https://datatracker.ietf.org/doc/draft-ietf-oauth-transaction-tokens/) | Draft, March 2026 | Multi-hop identity: `Txn-Token` header, `tctx`/`rctx`/`req_wl` claims |
| [SPIFFE/SPIRE](https://spiffe.io/) | CNCF graduated | Workload identity: agent SPIFFE IDs as actor tokens |

---

**Cross-references:**
- Identity injection into MicroVMs (env vars, never prompts): [Compute Plane](../05-compute-plane/01-compute-plane.md)
- OPA enforcement on tool calls: [Security & Identity](../08-security-and-identity/01-security-and-identity.md)
- AgentAccessPolicy and identity propagation: [Agent Exposition](../12-agent-exposition/01-agent-exposition.md)
- AgentCatalogEntry with delegation metadata: [Agent Catalog](../13-agent-catalog/01-agent-catalog.md)
- MCP gateway and Txn-Token header propagation: [Gateway & Protocols](../06-gateway-and-protocols/01-gateway-and-protocols.md)
- Delegation metrics and audit traces in Grafana: [Observability](../09-observability/01-observability.md)
- Community: [Manifesto](../../MANIFESTO.md)

---

## 19. Roadblocks & Mitigations

| Roadblock | Root Cause | Mitigation |
|-----------|-----------|------------|
| **RFC 8693 Token Exchange behind Keycloak preview flag** | Keycloak requires `--features=token-exchange` to enable Token Exchange | Document this as a required installation step. Automated Helm post-install hook validates the flag is set. Keycloak v26.1+ enables this cleanly. |
| **Transaction Tokens spec still IETF draft** | `draft-ietf-oauth-transaction-tokens-08` not yet RFC | EdgeCore ships its own TTS (Transaction Token Service) that implements the draft. When the RFC is published, TTS is updated. Agent code is insulated — TTS is an internal platform service. |
| **DPoP nonce validation at high scale** | DPoP requires the server to issue a fresh nonce per request; adds an extra round-trip | Nonce lifetime: 60 seconds. Clients cache and reuse nonces within lifetime. Only one extra round-trip per 60s window per agent. |
| **Token Exchange latency** | RFC 8693 exchange adds ~20-50ms to agent startup | Token Exchange is a one-time-per-task call. Result is cached for the task duration. LLM inference dominates total latency (100s of ms); 20ms exchange is negligible. |
| **Multi-hop identity explosion (confused deputy)** | In a 3-hop chain (User→A→B→C), C cannot tell if the chain is legitimate | Transaction Token `tctx.req_wl` (request workload) carries the full chain: `[user_id, agent_A, agent_B]`. OPA validates each hop is in the authorized delegation path. Chain forgery is computationally impossible (TxnToken is signed). |
| **Keycloak not available (outage)** | Token Exchange fails; agents cannot start new delegated tasks | TTS caches the last successful token exchange result for 5 minutes. Existing in-flight tasks complete with cached credentials. New tasks queue until Keycloak recovers. |

---

## 20. Frequently Asked Questions

**Q: Why do we need Transaction Tokens if we already have JWT Bearer tokens?**
> JWTs are valid for their lifetime regardless of context. Transaction Tokens are scoped to a single task chain: once the task completes, the TxnToken is invalid. A stolen TxnToken cannot be replayed in a different context because the `tctx` (transaction context) is immutable and bound to the originating request.

**Q: Which Pattern should I use (A, B, or C)?**
> Pattern A (user JWT injection): use for single-agent tasks where the agent acts on behalf of the user in a single hop. Pattern B (Token Exchange): use when an agent needs to call external APIs or other agents on the user's behalf, but the downstream service accepts standard OIDC tokens. Pattern C (Transaction Tokens): use for multi-hop agent chains where each hop must carry provenance about the original user and all intermediate agents.

**Q: Does Keycloak v25.x support Token Exchange?**
> Keycloak v26.1+ is required. Earlier versions have Token Exchange in a preview state with known bugs. The installation guide enforces the Keycloak version check.

**Q: What is the `edgecore-tts` service?**
> The Transaction Token Service (TTS) is a lightweight in-cluster service that issues `txntoken+jwt` tokens. It validates the incoming request chain, checks the delegation policy, and mints a short-lived TxnToken signed with the cluster's TTS private key. In local development, `edgecore-tts-mock` replaces the production TTS with a simple signer that accepts all valid requests.

**Q: Can I disable delegated auth in development?**
> Yes. Set `EDGECORE_DISABLE_DELEGATION=true` in the development `.env` file. All delegation middleware becomes a pass-through. The `edgecore-tts-mock` logs a warning when called in bypass mode. Never set this in production.

**Q: How does an external (non-Keycloak) user use Pattern B?**
> External users authenticate via a federated OIDC provider (e.g., Google, GitHub, Okta) that is configured as an identity provider in Keycloak. Keycloak issues an internal JWT after federation. The agent then performs Token Exchange with this internal JWT. The flow is identical from the agent's perspective.

---

## 21. Official Resources

> All delegated authentication mechanisms are based on IETF standards. Links verified May 2026.

### IETF Standards (Normative)

| Standard | Official Link | Role in EdgeCore |
|----------|--------------|------------------|
| OAuth 2.0 Token Exchange (RFC 8693) | [rfc-editor.org/rfc/rfc8693](https://www.rfc-editor.org/rfc/rfc8693) | Foundational token exchange; `act` claim for multi-hop |
| Transaction Tokens (draft-08) | [datatracker.ietf.org/doc/draft-ietf-oauth-transaction-tokens](https://datatracker.ietf.org/doc/draft-ietf-oauth-transaction-tokens/) | Multi-hop identity propagation; in WG Last Call |
| DPoP (RFC 9449) | [rfc-editor.org/rfc/rfc9449](https://www.rfc-editor.org/rfc/rfc9449) | Token binding to agent keypair; theft prevention |
| Rich Authorization Requests (RFC 9396) | [rfc-editor.org/rfc/rfc9396](https://www.rfc-editor.org/rfc/rfc9396) | Structured `authorization_details` in token exchange |
| OAuth 2.0 (RFC 6749) | [rfc-editor.org/rfc/rfc6749](https://www.rfc-editor.org/rfc/rfc6749) | Base OAuth 2.0 framework |
| JWT (RFC 7519) | [rfc-editor.org/rfc/rfc7519](https://www.rfc-editor.org/rfc/rfc7519) | Token format for all credentials |

### Identity Components

| Component | Official Link | Role |
|-----------|--------------|------|
| Keycloak | [keycloak.org/docs/latest](https://www.keycloak.org/docs/latest/) | TTS implementation; Token Exchange extension |
| Keycloak Token Exchange | [keycloak.org/.../securing_apps/#_token_exchange](https://www.keycloak.org/docs/latest/securing_apps/#_token_exchange) | v26.1+ required |
| SPIFFE/SPIRE | [spiffe.io](https://spiffe.io/) | Workload identity; JWT-SVIDs as `actor_token` |
| SPIFFE JWT-SVID | [github.com/spiffe/spiffe/blob/main/standards/JWT-SVID.md](https://github.com/spiffe/spiffe/blob/main/standards/JWT-SVID.md) | Token format for workload identity |

### Security References

| Reference | Official Link | Relevance |
|-----------|--------------|----------|
| Confused Deputy Problem | [en.wikipedia.org/wiki/Confused_deputy_problem](https://en.wikipedia.org/wiki/Confused_deputy_problem) | Core threat model motivating this doc |
| OWASP API Security Top 10 | [owasp.org/www-project-api-security](https://owasp.org/www-project-api-security/) | API-level risks in multi-agent delegation chains |
| OWASP LLM01: Prompt Injection | [owasp.org/www-project-top-10-for-large-language-model-applications/LLM01_2025_Prompt_Injection.html](https://owasp.org/www-project-top-10-for-large-language-model-applications/LLM01_2025_Prompt_Injection.html) | Credential misuse via injection attacks |
