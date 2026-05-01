# 04 — Phase 4: Identity + Delegated Auth

> **Duration:** ~4 weeks  
> **Prerequisite:** [Phase 3](./03-phase-3-gateway-quality.md) fully deployed and verified.  
> **Goal:** Every agent has a cryptographic identity; multi-hop agent chains cannot exceed the originating user's permissions; secrets never appear in images or environment variables; WASM/Spin tools close SOTA gap G7.
>
> **Cross-refs (docs/):** [Security & Identity](../docs/08-security-and-identity/01-security-and-identity.md) | [Delegated Auth](../docs/14-delegated-auth/01-delegated-auth.md) | [SOTA Assessment G7](../docs/00-sota-assessment/01-sota-assessment.md)
>
> **Cross-refs (technical/):** [WHY & Principles](./00-why-first-principles.md) | [← Phase 3](./03-phase-3-gateway-quality.md) | [Phase 5 →](./05-phase-5-scale-state.md)

---

## WHY This Phase Exists

After Phase 3, agents can call tools but they cannot prove who they are. An agent calling `send_payment` presents no cryptographic credential. A chained agent (Agent A calls Agent B) can claim to act on behalf of the original user without any token chain that enforces that claim. This is:

- **OWASP A07 (Identification & Authentication Failures)** — agents lack identity
- **OWASP A01 (Broken Access Control)** — confused deputy attacks in multi-hop chains
- **OWASP A02 (Cryptographic Failures)** — API keys in environment variables

Phase 4 fixes all three with a layered identity stack:

```
+========================================================+
|  IDENTITY STACK (Phase 4)                              |
|                                                        |
|  Layer 1: Workload Identity (SPIFFE/SVID via Istio CA) |
|           spiffe://edgecore.io/ns/<ns>/sa/<sa>         |
|           → Mutual TLS between all services            |
|                                                        |
|  Layer 2: User/Agent Identity (Keycloak OIDC)          |
|           JWT tokens, 15-min TTL, per-agent client     |
|           → Bearer token on every API call             |
|                                                        |
|  Layer 3: Delegated Auth (Token Exchange Service)      |
|           RFC 8693 token exchange                      |
|           → Agent B can only get perms ⊆ Agent A's     |
|                                                        |
|  Layer 4: Secrets Management (ESO + Vault)             |
|           External Secrets Operator                    |
|           → No secrets in images or env vars           |
+========================================================+
```

---

## Architecture: Phase 4 Components

```
+===================================================================+
|  USER / UPSTREAM SERVICE                                          |
|  JWT from Keycloak (15 min TTL)                                   |
+==================+================================================+
                   |
        +----------v----------+
        |  Kagent Gateway     |    ← verifies JWT signature
        |  (Phase 3)          |       rejects expired tokens
        +----------+----------+
                   |
        +----------v----------+
        |  Agent Pod          |
        |  +---------------+  |
        |  |  Istio Sidecar|  |   ← mTLS with SPIFFE SVID cert
        |  +---------------+  |
        |                     |
        |  Agent calls        |
        |  Agent B?           |
        +----------+----------+
                   | (multi-hop)
        +----------v----------+
        |  Token Exchange     |    ← RFC 8693: exchange caller's JWT
        |  Service (TTS)      |       for narrower-scoped token
        |                     |       scope(B) ⊆ scope(A) guaranteed
        +----------+----------+
                   |
        +----------v----------+
        |  Vault (ESO)        |    ← dynamic secrets, no plaintext
        |  API keys, DB creds |       in images or env vars
        +---------------------+
```

---

## Step 4.1 — Istio mTLS + SPIFFE Workload Identity

**Why SPIFFE?** SPIFFE (Secure Production Identity Framework For Everyone) provides cryptographic identities to workloads without requiring application-level secret management. Every pod gets a short-lived X.509 SVID certificate that Istio rotates automatically. See [Security & Identity](../docs/08-security-and-identity/01-security-and-identity.md).

**Why Istio and not Linkerd?** Istio is more mature in SPIFFE integration, supports ambient mesh (sidecar-optional, lower overhead), and has native OPA/OTel support. Linkerd lacks ambient mode.

```bash
# Install Istio with ambient mode (lower overhead, no per-pod sidecar in dev)
curl -L https://istio.io/downloadIstio | sh -
istioctl install --set profile=ambient --set meshConfig.accessLogFile=/dev/stdout

# Label agent namespaces for ambient capture
kubectl label namespace agents istio.io/dataplane-mode=ambient

# Verify SPIFFE SVIDs are being issued
kubectl exec -n agents deploy/hello-agent -- \
  openssl s_client -connect redis-master.edgecore-system.svc.cluster.local:6379 \
  -showcerts 2>&1 | grep "URI:spiffe"
# → URI:spiffe://cluster.local/ns/agents/sa/hello-agent-sa
```

```yaml
# config/istio/peer-auth.yaml
# WHY: Enforce mTLS between all services in edgecore-system and agents namespaces.
# Permissive mode during migration, then switch to STRICT after all services move.
apiVersion: security.istio.io/v1beta1
kind: PeerAuthentication
metadata:
  name: default-mtls
  namespace: agents
spec:
  mtls:
    mode: STRICT   # reject any non-mTLS traffic
```

```yaml
# config/istio/authz-policy.yaml
# WHY: Even with mTLS, explicitly allowlist which services can talk to agents.
# Default-deny at the Istio AuthorizationPolicy layer (defense in depth).
apiVersion: security.istio.io/v1beta1
kind: AuthorizationPolicy
metadata:
  name: agents-default-deny
  namespace: agents
spec:
  action: DENY
  rules:
    - {}   # deny everything by default

---
# Allow Kagent gateway to reach agents
apiVersion: security.istio.io/v1beta1
kind: AuthorizationPolicy
metadata:
  name: allow-kagent
  namespace: agents
spec:
  action: ALLOW
  rules:
    - from:
        - source:
            principals:
              - "cluster.local/ns/edgecore-system/sa/kagent"
```

- [ ] Istio ambient mesh deployed
- [ ] Agent namespace labeled for ambient capture
- [ ] STRICT mTLS PeerAuthentication applied to agents namespace
- [ ] Default-deny AuthorizationPolicy applied
- [ ] SPIFFE SVID certificate visible in agent pod (URI: spiffe://...)

---

## Step 4.2 — Keycloak OIDC Identity Provider

**Why Keycloak?** Phase 4 requires a self-hosted OIDC IdP. Keycloak is the gold standard for open-source OIDC: it supports client credentials flow (machine-to-machine), JWT introspection, per-agent client scopes, and integrates with every major framework. A cloud provider's managed OIDC creates a hard dependency that violates Principle P2 (Vendor Agnosticism). See [Security & Identity](../docs/08-security-and-identity/01-security-and-identity.md).

```bash
helm repo add codecentric https://codecentric.github.io/helm-charts
helm upgrade --install keycloak codecentric/keycloakx \
  --namespace keycloak --create-namespace \
  --set auth.adminUser=admin \
  --set auth.existingSecret=keycloak-admin-credentials \
  --set postgresql.enabled=true \
  --set replicaCount=2
```

```bash
# Configure Keycloak realm via CLI
# WHY: GitOps-managed realm config (export/import JSON) is more reproducible
# than clicking through the UI. The realm JSON is stored in the repo under
# config/keycloak/edgecore-realm.json

# Import realm
kubectl exec -n keycloak deploy/keycloak -- \
  /opt/keycloak/bin/kcadm.sh create realms \
  -f /etc/keycloak/edgecore-realm.json

# Create a client for the hello-agent
kubectl exec -n keycloak deploy/keycloak -- \
  /opt/keycloak/bin/kcadm.sh create clients \
  -r edgecore \
  --body '{
    "clientId": "hello-agent",
    "serviceAccountsEnabled": true,
    "directAccessGrantsEnabled": false,
    "attributes": {
      "access.token.lifespan": "900"
    }
  }'
```

```yaml
# config/keycloak/edgecore-realm.json (excerpt)
{
  "realm": "edgecore",
  "enabled": true,
  "sslRequired": "external",
  "accessTokenLifespan": 900,
  "roles": {
    "realm": [
      {"name": "agent"},
      {"name": "agent:read"},
      {"name": "agent:write"},
      {"name": "agent:admin"}
    ]
  },
  "clients": [
    {
      "clientId": "edgecore-operator",
      "serviceAccountsEnabled": true
    }
  ]
}
```

#### Inject Keycloak token into agent pods

The operator's `buildDeployment()` is extended to mount a token refresher sidecar:

```go
// operator/internal/controller/agentdeployment_controller.go (addition)
// WHY sidecar vs init container: the token must be refreshed every 15 minutes.
// An init container runs once at startup. The sidecar polls Keycloak and
// writes a fresh token to a shared tmpfs volume that the agent reads.
tokenRefresherContainer := corev1.Container{
    Name:  "token-refresher",
    Image: "ghcr.io/edgecore-io/token-refresher:0.1.0",
    Env: []corev1.EnvVar{
        {
            Name: "KEYCLOAK_URL",
            ValueFrom: &corev1.EnvVarSource{
                ConfigMapKeyRef: &corev1.ConfigMapKeySelector{
                    LocalObjectReference: corev1.LocalObjectReference{Name: "edgecore-platform-config"},
                    Key: "keycloak-url",
                },
            },
        },
        {
            Name: "CLIENT_ID",
            Value: agent.Name,
        },
        {
            Name: "CLIENT_SECRET",
            ValueFrom: &corev1.EnvVarSource{
                SecretKeyRef: &corev1.SecretKeySelector{
                    LocalObjectReference: corev1.LocalObjectReference{Name: agent.Name + "-keycloak-secret"},
                    Key: "client-secret",
                },
            },
        },
        {Name: "TOKEN_FILE", Value: "/var/run/agent/token"},
        {Name: "REFRESH_INTERVAL", Value: "600"},   // refresh every 10 min (TTL is 15)
    },
    VolumeMounts: []corev1.VolumeMount{
        {Name: "agent-token", MountPath: "/var/run/agent"},
    },
}
```

- [ ] Keycloak deployed with HA (2 replicas)
- [ ] `edgecore` realm configured with agent client roles
- [ ] Each agent has a Keycloak client (created by operator)
- [ ] Token refresher sidecar injects JWT at `/var/run/agent/token`
- [ ] Agent can read valid JWT from `/var/run/agent/token`

---

## Step 4.3 — Token Exchange Service (RFC 8693)

**Why Token Exchange?** Without TES, Agent A can call Agent B and pass along its full-scope token. Agent B then has all of Agent A's permissions — including permissions that were never intended for Agent B. This is the **Confused Deputy Problem** in multi-hop agent chains. RFC 8693 (OAuth 2.0 Token Exchange) fixes this: Agent A exchanges its token for a narrower-scoped token before calling Agent B. See [Delegated Auth](../docs/14-delegated-auth/01-delegated-auth.md).

```go
// gateway/tes/main.go — Token Exchange Service
// WHY Go: low-latency, single binary, no runtime dependencies.
// TES is on every multi-hop agent call path — latency matters.

package main

import (
    "encoding/json"
    "net/http"
    "strings"

    "github.com/golang-jwt/jwt/v5"
)

// POST /v1/token-exchange
// Body: { "subject_token": "<caller JWT>", "requested_scope": "agent:read agent:write" }
// Returns: { "access_token": "<narrowed JWT>", "expires_in": 900 }
func handleTokenExchange(w http.ResponseWriter, r *http.Request) {
    var req tokenExchangeRequest
    if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
        http.Error(w, "bad request", http.StatusBadRequest)
        return
    }

    // Verify the subject token (validates signature + expiry)
    claims, err := verifyToken(req.SubjectToken)
    if err != nil {
        http.Error(w, "invalid subject_token", http.StatusUnauthorized)
        return
    }

    // CRITICAL: intersect requested scopes with caller's actual scopes
    // The new token can ONLY have scopes that the caller already has
    // (never elevate privileges — OWASP A01 mitigation)
    callerScopes := strings.Split(claims["scope"].(string), " ")
    requestedScopes := strings.Split(req.RequestedScope, " ")
    grantedScopes := intersect(callerScopes, requestedScopes)

    if len(grantedScopes) == 0 {
        http.Error(w, "insufficient_scope", http.StatusForbidden)
        return
    }

    // Mint a new JWT with narrowed scope
    narrowedToken, err := mintToken(TokenClaims{
        Subject:   claims["sub"].(string),
        Scope:     strings.Join(grantedScopes, " "),
        ActorAzp:  claims["azp"].(string),       // preserve original client
        DelegateAzp: r.Header.Get("X-Agent-ID"), // who is delegating
    })
    if err != nil {
        http.Error(w, "token_mint_failed", http.StatusInternalServerError)
        return
    }

    w.Header().Set("Content-Type", "application/json")
    json.NewEncoder(w).Encode(tokenExchangeResponse{
        AccessToken: narrowedToken,
        ExpiresIn:   900,
        TokenType:   "Bearer",
    })
}

// intersect returns only the scopes present in BOTH sets
// This enforces the "never elevate" guarantee
func intersect(a, b []string) []string {
    set := make(map[string]struct{}, len(a))
    for _, s := range a { set[s] = struct{}{} }
    var result []string
    for _, s := range b {
        if _, ok := set[s]; ok { result = append(result, s) }
    }
    return result
}
```

```yaml
# config/tes/deployment.yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: token-exchange-service
  namespace: edgecore-system
spec:
  replicas: 2
  selector:
    matchLabels:
      app: token-exchange-service
  template:
    spec:
      serviceAccountName: tes-sa
      containers:
        - name: tes
          image: ghcr.io/edgecore-io/token-exchange-service:0.1.0
          ports:
            - containerPort: 8080
          env:
            - name: KEYCLOAK_JWKS_URL
              valueFrom:
                configMapKeyRef:
                  name: edgecore-platform-config
                  key: keycloak-jwks-url
            - name: TES_SIGNING_KEY
              valueFrom:
                secretKeyRef:
                  name: tes-signing-credentials
                  key: private-key
          readinessProbe:
            httpGet:
              path: /healthz
              port: 8080
```

#### DelegatedCredential CRD

```go
// operator/api/v1/delegatedcredential_types.go
// WHY: The CRD is the operator's record of which delegated tokens exist.
// It enables auditing and revocation: list all DelegatedCredentials to see
// the full chain of agent-to-agent delegations active in the system.
type DelegatedCredentialSpec struct {
    // OriginAgent is the agent that holds the original user token
    OriginAgent string `json:"originAgent"`

    // DelegateAgent is the agent that received the narrowed token
    DelegateAgent string `json:"delegateAgent"`

    // GrantedScopes is the intersection of scopes that were actually granted
    GrantedScopes []string `json:"grantedScopes"`

    // ExpiresAt is when this delegation expires
    ExpiresAt metav1.Time `json:"expiresAt"`
}
```

- [ ] Token Exchange Service deployed (2 replicas)
- [ ] `DelegatedCredential` CRD deployed
- [ ] Multi-hop test: Agent A calls TES, gets narrowed token for Agent B
- [ ] Agent B cannot obtain scopes that Agent A doesn't have
- [ ] Delegation record appears in `kubectl get delegatedcredentials`

---

## Step 4.4 — External Secrets Operator + Vault (No Secrets in Images)

**Why ESO + Vault?** Principle P6 (Security by Construction) requires no secrets in images or plain-text environment variables. Kubernetes `Secret` objects are base64-encoded, not encrypted, and are often exposed in cluster-level backups. Vault provides encryption-at-rest, automatic rotation, and audit logs for every secret access.

```bash
# Install Vault (dev mode for local; HA in production)
helm repo add hashicorp https://helm.releases.hashicorp.com
helm upgrade --install vault hashicorp/vault \
  --namespace vault --create-namespace \
  --set server.ha.enabled=true \
  --set server.ha.replicas=3 \
  --set injector.enabled=false   # we use ESO, not Vault Agent Injector

# Install External Secrets Operator
helm repo add external-secrets https://charts.external-secrets.io
helm upgrade --install eso external-secrets/external-secrets \
  --namespace external-secrets --create-namespace
```

```yaml
# config/eso/secret-store.yaml
# WHY SecretStore scoped to namespace: prevents agents in one namespace
# from reading secrets intended for another (least privilege)
apiVersion: external-secrets.io/v1beta1
kind: SecretStore
metadata:
  name: vault-store
  namespace: agents
spec:
  provider:
    vault:
      server: "https://vault.vault.svc.cluster.local:8200"
      path: "secret"
      version: "v2"
      auth:
        kubernetes:
          mountPath: "kubernetes"
          role: "agents-reader"
          serviceAccountRef:
            name: "agents-sa"
```

```yaml
# config/eso/external-secret-example.yaml
# Fetch the LLM API key from Vault, create a K8s Secret
apiVersion: external-secrets.io/v1beta1
kind: ExternalSecret
metadata:
  name: llm-api-keys
  namespace: agents
spec:
  refreshInterval: 1h
  secretStoreRef:
    name: vault-store
    kind: SecretStore
  target:
    name: llm-api-keys
    creationPolicy: Owner
  data:
    - secretKey: anthropic
      remoteRef:
        key: edgecore/llm-keys
        property: anthropic_api_key
    - secretKey: openai
      remoteRef:
        key: edgecore/llm-keys
        property: openai_api_key
```

- [ ] Vault deployed with HA (3 replicas)
- [ ] ESO deployed and connected to Vault
- [ ] `SecretStore` created in agents namespace
- [ ] LLM API keys managed by ESO (not hardcoded anywhere)
- [ ] Verify no API keys appear in `kubectl get pods -o yaml` output

---

## Phase 4 Success Criteria

All of the following must be true before Phase 5 begins:

- [ ] SPIFFE SVID certificates visible in all agent pods
- [ ] STRICT mTLS enforced between all services (verified by Kiali or `istioctl`)
- [ ] Agent pod has valid Keycloak JWT at `/var/run/agent/token`
- [ ] JWT expires and is refreshed without pod restart
- [ ] Multi-hop: Token Exchange Service narrows scope correctly
- [ ] Scope elevation blocked: TES returns 403 for scopes not in caller's token
- [ ] `DelegatedCredential` objects created for every active delegation
- [ ] No raw API keys in any pod environment (`kubectl get pods -o yaml | grep -i api_key` finds nothing)
- [ ] ESO-managed secrets auto-rotate within 1 hour of Vault update

---

## What Phase 4 Does NOT Deliver (Intentionally)

| Feature | Why Deferred | Phase |
|---------|-------------|-------|
| JuiceFS file state | Requires MinIO setup | 5 |
| BYOA (Bring Your Own Agent) | Needs secure sandbox + identity | 5 |
| Full LGTM observability | Needs Grafana stack | 6 |
| Agent evaluation datasets | Needs real production runs | 6 |
| A2A multi-agent orchestration | Needs identity + gateway complete | 6 |

---

*Previous:* [Phase 3 — Tool Governance + Quality](./03-phase-3-gateway-quality.md)  
*Next:* [Phase 5 — Scale + File State](./05-phase-5-scale-state.md)
