package v1

import (
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

type RuntimeClass string

const (
	RuntimeKataFirecracker RuntimeClass = "kata-fc"
	RuntimeGVisor          RuntimeClass = "gvisor"
	RuntimeRunc            RuntimeClass = "runc"
)

type AgentPhase string

const (
	AgentPhasePending AgentPhase = "Pending"
	AgentPhaseRunning AgentPhase = "Running"
	AgentPhaseFailed  AgentPhase = "Failed"
)

// AgentDeploymentSpec is deliberately framework-neutral. The platform runs a
// container contract, not a framework contract, which prevents the operator from
// becoming coupled to ADK, LangGraph, CrewAI, or whatever replaces them.
type AgentDeploymentSpec struct {
	Image      string                       `json:"image"`
	Framework  string                       `json:"framework,omitempty"`
	Compute    ComputeSpec                  `json:"compute"`
	Scaling    ScalingSpec                  `json:"scaling,omitempty"`
	LLMGateway *bool                        `json:"llmGateway,omitempty"`
	Identity   *AgentIdentitySpec           `json:"identity,omitempty"`
	HITL       *HITLSpec                    `json:"hitl,omitempty"`
	Artifacts  *ArtifactsSpec               `json:"artifacts,omitempty"`
	Workspace  *WorkspaceSpec               `json:"workspace,omitempty"`
	Env        []corev1.EnvVar              `json:"env,omitempty"`
	PolicyRef  *corev1.LocalObjectReference `json:"policyRef,omitempty"`
}

type ComputeSpec struct {
	Runtime RuntimeClass      `json:"runtime,omitempty"`
	CPU     resource.Quantity `json:"cpu"`
	Memory  resource.Quantity `json:"memory"`
}

type ScalingSpec struct {
	MinReplicas int32 `json:"minReplicas,omitempty"`
	MaxReplicas int32 `json:"maxReplicas,omitempty"`
}

type AgentIdentitySpec struct {
	DPoP bool `json:"dpop,omitempty"`
}

type HITLSpec struct {
	Enabled                bool   `json:"enabled,omitempty"`
	ApprovalTimeoutSeconds int32  `json:"approvalTimeoutSeconds,omitempty"`
	AutoAction             string `json:"autoAction,omitempty"`
}

type ArtifactsSpec struct {
	Enabled       bool  `json:"enabled,omitempty"`
	RetentionDays int32 `json:"retentionDays,omitempty"`
	MaxSizeBytes  int64 `json:"maxSizeBytes,omitempty"`
}

type WorkspaceSpec struct {
	Enabled          bool              `json:"enabled,omitempty"`
	StorageSize      resource.Quantity `json:"storageSize,omitempty"`
	StorageClassName string            `json:"storageClassName,omitempty"`
	ReadOnly         bool              `json:"readOnly,omitempty"`
	RetentionPolicy  string            `json:"retentionPolicy,omitempty"`
}

type AgentDeploymentStatus struct {
	Phase         AgentPhase         `json:"phase,omitempty"`
	ReadyReplicas int32              `json:"readyReplicas,omitempty"`
	HealthScore   float64            `json:"healthScore,omitempty"`
	HealthReason  string             `json:"healthReason,omitempty"`
	Conditions    []metav1.Condition `json:"conditions,omitempty"`
}

type AgentDeployment struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   AgentDeploymentSpec   `json:"spec,omitempty"`
	Status AgentDeploymentStatus `json:"status,omitempty"`
}

type AgentDeploymentList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []AgentDeployment `json:"items"`
}

type AgentSessionSpec struct {
	AgentDeploymentRef corev1.LocalObjectReference `json:"agentDeploymentRef"`
	UserID             string                      `json:"userId"`
	TTLSeconds         int32                       `json:"ttlSeconds,omitempty"`
}

type AgentSessionStatus struct {
	Phase      string       `json:"phase,omitempty"`
	PodName    string       `json:"podName,omitempty"`
	LastActive *metav1.Time `json:"lastActive,omitempty"`
}

type AgentSession struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   AgentSessionSpec   `json:"spec,omitempty"`
	Status AgentSessionStatus `json:"status,omitempty"`
}

type AgentSessionList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []AgentSession `json:"items"`
}

type AgentPolicySpec struct {
	AllowedRuntimes       []RuntimeClass `json:"allowedRuntimes,omitempty"`
	AllowedNamespaces     []string       `json:"allowedNamespaces,omitempty"`
	MaxConcurrentSessions int32          `json:"maxConcurrentSessions,omitempty"`
}

type AgentPolicy struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec AgentPolicySpec `json:"spec,omitempty"`
}

type AgentPolicyList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []AgentPolicy `json:"items"`
}

type ModelCatalogEntrySpec struct {
	Provider            string   `json:"provider"`
	ModelName           string   `json:"modelName"`
	Approved            bool     `json:"approved,omitempty"`
	MaxMonthlyBudgetUSD string   `json:"maxMonthlyBudgetUSD,omitempty"`
	AllowedNamespaces   []string `json:"allowedNamespaces,omitempty"`
	FallbackModelNames  []string `json:"fallbackModelNames,omitempty"`
	SupportsStreaming   bool     `json:"supportsStreaming,omitempty"`
	SupportsToolCalling bool     `json:"supportsToolCalling,omitempty"`
	SupportsVision      bool     `json:"supportsVision,omitempty"`
}

type ModelCatalogEntryStatus struct {
	Phase      string             `json:"phase,omitempty"`
	Conditions []metav1.Condition `json:"conditions,omitempty"`
}

type ModelCatalogEntry struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   ModelCatalogEntrySpec   `json:"spec,omitempty"`
	Status ModelCatalogEntryStatus `json:"status,omitempty"`
}

type ModelCatalogEntryList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []ModelCatalogEntry `json:"items"`
}

type AmbientTriggerType string

const (
	AmbientTriggerPubSub  AmbientTriggerType = "pubsub"
	AmbientTriggerCron    AmbientTriggerType = "cron"
	AmbientTriggerWebhook AmbientTriggerType = "webhook"
)

type AmbientAgentTriggerSpec struct {
	AgentDeploymentRef corev1.LocalObjectReference `json:"agentDeploymentRef"`
	TriggerType        AmbientTriggerType          `json:"triggerType"`
	PubSub             *PubSubTriggerSpec          `json:"pubsub,omitempty"`
	Cron               *CronTriggerSpec            `json:"cron,omitempty"`
	Webhook            *WebhookTriggerSpec         `json:"webhook,omitempty"`
}

type PubSubTriggerSpec struct {
	ComponentName string `json:"componentName,omitempty"`
	Topic         string `json:"topic,omitempty"`
	Route         string `json:"route,omitempty"`
}

type CronTriggerSpec struct {
	Schedule string `json:"schedule"`
	Payload  string `json:"payload,omitempty"`
	Route    string `json:"route,omitempty"`
}

type WebhookTriggerSpec struct {
	Path string `json:"path,omitempty"`
}

type AmbientAgentTriggerStatus struct {
	Phase      string             `json:"phase,omitempty"`
	Conditions []metav1.Condition `json:"conditions,omitempty"`
}

type AmbientAgentTrigger struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   AmbientAgentTriggerSpec   `json:"spec,omitempty"`
	Status AmbientAgentTriggerStatus `json:"status,omitempty"`
}

type AmbientAgentTriggerList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []AmbientAgentTrigger `json:"items"`
}

type EvalBackend string

const (
	EvalBackendBraintrust EvalBackend = "braintrust"
	EvalBackendPromptFoo  EvalBackend = "promptfoo"
	EvalBackendPhoenix    EvalBackend = "phoenix"
	EvalBackendCustom     EvalBackend = "custom"
)

type EvalMode string

const (
	EvalModeGoldenDataset EvalMode = "golden-dataset"
	EvalModeLLMAsJudge    EvalMode = "llm-as-judge"
	EvalModeUserSim       EvalMode = "user-simulation"
)

type EvalPhase string

const (
	EvalPhasePending EvalPhase = "Pending"
	EvalPhaseRunning EvalPhase = "Running"
	EvalPhasePassed  EvalPhase = "Passed"
	EvalPhaseFailed  EvalPhase = "Failed"
)

type AgentEvalJobSpec struct {
	AgentDeploymentRef corev1.LocalObjectReference `json:"agentDeploymentRef"`
	Dataset            EvalDatasetRef              `json:"dataset,omitempty"`
	Backend            EvalBackend                 `json:"backend"`
	EvalMode           EvalMode                    `json:"evalMode,omitempty"`
	UserSimulation     *UserSimulationConfig       `json:"userSimulation,omitempty"`
	// PassThreshold stays stringly typed so the CRD can accept familiar "0.90"
	// style YAML without forcing a floating-point schema across every client.
	PassThreshold      string        `json:"passThreshold,omitempty"`
	PromoteOnPass      bool          `json:"promoteOnPass,omitempty"`
	PromotionNamespace string        `json:"promotionNamespace,omitempty"`
	SmokeTest          EvalSmokeTest `json:"smokeTest,omitempty"`
}

type EvalDatasetRef struct {
	Inline       string                       `json:"inline,omitempty"`
	ConfigMapRef *corev1.ConfigMapKeySelector `json:"configMapRef,omitempty"`
}

type UserSimulationConfig struct {
	SimulatorModel  string        `json:"simulatorModel,omitempty"`
	Personas        []UserPersona `json:"personas,omitempty"`
	TurnsPerPersona int32         `json:"turnsPerPersona,omitempty"`
	SuccessCriteria string        `json:"successCriteria,omitempty"`
}

type UserPersona struct {
	Name         string `json:"name"`
	SystemPrompt string `json:"systemPrompt"`
}

type EvalSmokeTest struct {
	Path                 string `json:"path,omitempty"`
	Method               string `json:"method,omitempty"`
	ExpectedStatusCode   int32  `json:"expectedStatusCode,omitempty"`
	ExpectedBodyContains string `json:"expectedBodyContains,omitempty"`
	TimeoutSeconds       int32  `json:"timeoutSeconds,omitempty"`
}

type AgentEvalJobStatus struct {
	Phase           EvalPhase          `json:"phase,omitempty"`
	Score           string             `json:"score,omitempty"`
	Message         string             `json:"message,omitempty"`
	ObservedJobName string             `json:"observedJobName,omitempty"`
	Promoted        bool               `json:"promoted,omitempty"`
	Conditions      []metav1.Condition `json:"conditions,omitempty"`
}

type AgentEvalJob struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   AgentEvalJobSpec   `json:"spec,omitempty"`
	Status AgentEvalJobStatus `json:"status,omitempty"`
}

type AgentEvalJobList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []AgentEvalJob `json:"items"`
}

type ApprovalState string

const (
	ApprovalStatePending  ApprovalState = "Pending"
	ApprovalStateApproved ApprovalState = "Approved"
	ApprovalStateRejected ApprovalState = "Rejected"
	ApprovalStateExpired  ApprovalState = "Expired"
)

type ApprovalRisk string

const (
	ApprovalRiskLow      ApprovalRisk = "LOW"
	ApprovalRiskMedium   ApprovalRisk = "MEDIUM"
	ApprovalRiskHigh     ApprovalRisk = "HIGH"
	ApprovalRiskCritical ApprovalRisk = "CRITICAL"
)

type ApprovalRequestSpec struct {
	AgentDeploymentRef corev1.LocalObjectReference `json:"agentDeploymentRef"`
	SessionID          string                      `json:"sessionId"`
	Action             ApprovalAction              `json:"action"`
	Approvers          []ApprovalApprover          `json:"approvers,omitempty"`
	TimeoutSeconds     int32                       `json:"timeoutSeconds,omitempty"`
}

type ApprovalAction struct {
	ToolName string            `json:"toolName"`
	Args     map[string]string `json:"args,omitempty"`
	Risk     ApprovalRisk      `json:"risk,omitempty"`
}

type ApprovalApprover struct {
	Email string `json:"email,omitempty"`
	Group string `json:"group,omitempty"`
}

type ApprovalRequestStatus struct {
	State       ApprovalState      `json:"state,omitempty"`
	RequestedAt *metav1.Time       `json:"requestedAt,omitempty"`
	DecidedAt   *metav1.Time       `json:"decidedAt,omitempty"`
	DecidedBy   string             `json:"decidedBy,omitempty"`
	ResumeToken string             `json:"resumeToken,omitempty"`
	Reason      string             `json:"reason,omitempty"`
	Conditions  []metav1.Condition `json:"conditions,omitempty"`
}

type ApprovalRequest struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   ApprovalRequestSpec   `json:"spec,omitempty"`
	Status ApprovalRequestStatus `json:"status,omitempty"`
}

type ApprovalRequestList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []ApprovalRequest `json:"items"`
}

type DelegatedCredentialPhase string

const (
	DelegatedCredentialPhaseActive  DelegatedCredentialPhase = "Active"
	DelegatedCredentialPhaseExpired DelegatedCredentialPhase = "Expired"
)

type DelegatedCredentialSpec struct {
	OriginAgent   string      `json:"originAgent"`
	DelegateAgent string      `json:"delegateAgent"`
	GrantedScopes []string    `json:"grantedScopes,omitempty"`
	Subject       string      `json:"subject,omitempty"`
	ExpiresAt     metav1.Time `json:"expiresAt"`
}

type DelegatedCredentialStatus struct {
	Phase      DelegatedCredentialPhase `json:"phase,omitempty"`
	IssuedAt   *metav1.Time             `json:"issuedAt,omitempty"`
	TokenID    string                   `json:"tokenId,omitempty"`
	Conditions []metav1.Condition       `json:"conditions,omitempty"`
}

type DelegatedCredential struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   DelegatedCredentialSpec   `json:"spec,omitempty"`
	Status DelegatedCredentialStatus `json:"status,omitempty"`
}

type DelegatedCredentialList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []DelegatedCredential `json:"items"`
}

type TaskScopePhase string

const (
	TaskScopePhaseActive  TaskScopePhase = "Active"
	TaskScopePhaseExpired TaskScopePhase = "Expired"
	TaskScopePhaseRevoked TaskScopePhase = "Revoked"
)

type TaskScopeSpec struct {
	DelegationRef   corev1.LocalObjectReference `json:"delegationRef,omitempty"`
	RequestingAgent string                      `json:"requestingAgent"`
	OnBehalfOf      TaskSubject                 `json:"onBehalfOf"`
	Tools           []TaskScopeTool             `json:"tools,omitempty"`
	IssuedAt        metav1.Time                 `json:"issuedAt"`
	ExpiresAt       metav1.Time                 `json:"expiresAt"`
	TransactionID   string                      `json:"txnId,omitempty"`
}

type TaskSubject struct {
	UserID            string `json:"userId,omitempty"`
	SessionID         string `json:"sessionId,omitempty"`
	OriginalRequestID string `json:"originalRequestId,omitempty"`
}

type TaskScopeTool struct {
	ToolID         string                  `json:"toolId"`
	Operations     []string                `json:"operations,omitempty"`
	AllowedQueries []TaskScopeAllowedQuery `json:"allowedQueries,omitempty"`
}

type TaskScopeAllowedQuery struct {
	Pattern string `json:"pattern,omitempty"`
}

type TaskScopeStatus struct {
	Phase            TaskScopePhase     `json:"phase,omitempty"`
	TokenIssuedAt    *metav1.Time       `json:"tokenIssuedAt,omitempty"`
	LastUsedAt       *metav1.Time       `json:"lastUsedAt,omitempty"`
	CallCount        int32              `json:"callCount,omitempty"`
	RevocationReason string             `json:"revocationReason,omitempty"`
	Conditions       []metav1.Condition `json:"conditions,omitempty"`
}

type TaskScope struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   TaskScopeSpec   `json:"spec,omitempty"`
	Status TaskScopeStatus `json:"status,omitempty"`
}

type TaskScopeList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []TaskScope `json:"items"`
}

type AgentWorkspaceSpec struct {
	AgentDeploymentRef corev1.LocalObjectReference `json:"agentDeploymentRef"`
	StorageSize        resource.Quantity           `json:"storageSize,omitempty"`
	StorageClassName   string                      `json:"storageClassName,omitempty"`
	RetentionPolicy    string                      `json:"retentionPolicy,omitempty"`
	ReadOnly           bool                        `json:"readOnly,omitempty"`
}

type AgentWorkspaceStatus struct {
	Phase         string             `json:"phase,omitempty"`
	ObservedPVC   string             `json:"observedPVC,omitempty"`
	MountedAgents []string           `json:"mountedAgents,omitempty"`
	Conditions    []metav1.Condition `json:"conditions,omitempty"`
}

type AgentWorkspace struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   AgentWorkspaceSpec   `json:"spec,omitempty"`
	Status AgentWorkspaceStatus `json:"status,omitempty"`
}

type AgentWorkspaceList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []AgentWorkspace `json:"items"`
}

type AgentAPIKeyPhase string

const (
	AgentAPIKeyPhaseActive  AgentAPIKeyPhase = "Active"
	AgentAPIKeyPhaseExpired AgentAPIKeyPhase = "Expired"
)

type AgentAPIKeySpec struct {
	ServiceAccountRef corev1.ObjectReference `json:"serviceAccountRef,omitempty"`
	AgentAccess       []AgentAccessGrant     `json:"agentAccess,omitempty"`
	ExpiresAt         metav1.Time            `json:"expiresAt"`
	RateLimit         AgentRateLimitSpec     `json:"rateLimit,omitempty"`
}

type AgentAccessGrant struct {
	AgentRef   corev1.LocalObjectReference `json:"agentRef"`
	ToolScopes []string                    `json:"toolScopes,omitempty"`
}

type AgentRateLimitSpec struct {
	RequestsPerMinute int32 `json:"requestsPerMinute,omitempty"`
	RequestsPerDay    int32 `json:"requestsPerDay,omitempty"`
	TokensPerDay      int64 `json:"tokensPerDay,omitempty"`
}

type AgentAPIKeyStatus struct {
	Phase      AgentAPIKeyPhase   `json:"phase,omitempty"`
	KeyID      string             `json:"keyId,omitempty"`
	SecretName string             `json:"secretName,omitempty"`
	IssuedAt   *metav1.Time       `json:"issuedAt,omitempty"`
	Conditions []metav1.Condition `json:"conditions,omitempty"`
}

type AgentAPIKey struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   AgentAPIKeySpec   `json:"spec,omitempty"`
	Status AgentAPIKeyStatus `json:"status,omitempty"`
}

type AgentAPIKeyList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []AgentAPIKey `json:"items"`
}

type CodingAgentDeploymentPhase string

const (
	CodingAgentDeploymentPhasePending CodingAgentDeploymentPhase = "Pending"
	CodingAgentDeploymentPhaseReady   CodingAgentDeploymentPhase = "Ready"
)

type CodingAgentDeploymentSpec struct {
	Agent           CodingAgentSpec             `json:"agent"`
	Workspace       CodingWorkspaceRef          `json:"workspace"`
	ShellPolicy     *CodingShellPolicySpec      `json:"shellPolicy,omitempty"`
	Credentials     []CodingCredentialBinding   `json:"credentials,omitempty"`
	InstructionFile *CodingInstructionFileSpec  `json:"instructionFile,omitempty"`
	Artifacts       *CodingArtifactsSpec        `json:"artifacts,omitempty"`
	Session         CodingSessionSpec           `json:"session,omitempty"`
	Resources       corev1.ResourceRequirements `json:"resources,omitempty"`
	Env             []corev1.EnvVar             `json:"env,omitempty"`
	CatalogRef      *corev1.ObjectReference     `json:"catalogRef,omitempty"`
}

type CodingAgentSpec struct {
	Type       string   `json:"type,omitempty"`
	Version    string   `json:"version,omitempty"`
	Image      string   `json:"image,omitempty"`
	Binary     string   `json:"binary,omitempty"`
	Entrypoint []string `json:"entrypoint,omitempty"`
}

type CodingWorkspaceRef struct {
	Ref string `json:"ref"`
}

type CodingShellPolicySpec struct {
	AllowedCommands []string                  `json:"allowedCommands,omitempty"`
	DeniedPatterns  []string                  `json:"deniedPatterns,omitempty"`
	NetworkEgress   []CodingNetworkEgressRule `json:"networkEgress,omitempty"`
}

type CodingNetworkEgressRule struct {
	Host string `json:"host"`
	Port int32  `json:"port,omitempty"`
}

type CodingCredentialBinding struct {
	Name      string                   `json:"name"`
	EnvKey    string                   `json:"envKey"`
	SecretRef corev1.SecretKeySelector `json:"secretRef"`
}

type CodingInstructionFileSpec struct {
	ConfigMapRef *corev1.ConfigMapKeySelector `json:"configMapRef,omitempty"`
	MountPath    string                       `json:"mountPath,omitempty"`
}

type CodingArtifactsSpec struct {
	OutputPath string                  `json:"outputPath,omitempty"`
	SinkRef    *corev1.ObjectReference `json:"sinkRef,omitempty"`
}

type CodingSessionSpec struct {
	Mode               string `json:"mode,omitempty"`
	APIPort            int32  `json:"apiPort,omitempty"`
	MaxDurationSeconds int32  `json:"maxDurationSeconds,omitempty"`
	IdleTimeoutSeconds int32  `json:"idleTimeoutSeconds,omitempty"`
}

type CodingAgentDeploymentStatus struct {
	Phase                   CodingAgentDeploymentPhase `json:"phase,omitempty"`
	ObservedAgentDeployment string                     `json:"observedAgentDeployment,omitempty"`
	ReadyReplicas           int32                      `json:"readyReplicas,omitempty"`
	Conditions              []metav1.Condition         `json:"conditions,omitempty"`
}

type CodingAgentDeployment struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   CodingAgentDeploymentSpec   `json:"spec,omitempty"`
	Status CodingAgentDeploymentStatus `json:"status,omitempty"`
}

type CodingAgentDeploymentList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []CodingAgentDeployment `json:"items"`
}

type AgentAccessPolicySpec struct {
	AgentRef      corev1.ObjectReference `json:"agentRef"`
	DefaultAction string                 `json:"defaultAction,omitempty"`
	Rules         []AgentAccessRule      `json:"rules,omitempty"`
	Audit         *AgentAccessAuditSpec  `json:"audit,omitempty"`
}

type AgentAccessRule struct {
	Name       string              `json:"name"`
	Principals AgentRulePrincipals `json:"principals,omitempty"`
	Allow      AgentRuleAllow      `json:"allow,omitempty"`
}

type AgentRulePrincipals struct {
	Users           []string            `json:"users,omitempty"`
	Groups          []string            `json:"groups,omitempty"`
	ServiceAccounts []string            `json:"serviceAccounts,omitempty"`
	Attributes      map[string]string   `json:"attributes,omitempty"`
	Claims          map[string][]string `json:"claims,omitempty"`
}

type AgentRuleAllow struct {
	Invoke                 bool     `json:"invoke,omitempty"`
	ToolScopes             []string `json:"toolScopes,omitempty"`
	ToolScopesDeny         []string `json:"toolScopesDeny,omitempty"`
	SessionDurationMinutes int32    `json:"sessionDurationMinutes,omitempty"`
	ValidUntil             string   `json:"validUntil,omitempty"`
	ConfirmationGate       bool     `json:"confirmationGate,omitempty"`
}

type AgentAccessAuditSpec struct {
	Level   string `json:"level,omitempty"`
	SinkRef string `json:"sinkRef,omitempty"`
}

type AgentAccessPolicyStatus struct {
	Phase      string             `json:"phase,omitempty"`
	Conditions []metav1.Condition `json:"conditions,omitempty"`
}

type AgentAccessPolicy struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   AgentAccessPolicySpec   `json:"spec,omitempty"`
	Status AgentAccessPolicyStatus `json:"status,omitempty"`
}

type AgentAccessPolicyList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []AgentAccessPolicy `json:"items"`
}

type AgentExpositionBindingSpec struct {
	CatalogRef       *corev1.ObjectReference `json:"catalogRef,omitempty"`
	AgentRef         corev1.ObjectReference  `json:"agentRef"`
	Endpoint         AgentExpositionEndpoint `json:"endpoint"`
	TrustedIssuers   []TrustedIssuer         `json:"trustedIssuers,omitempty"`
	AccessPolicyRef  *corev1.ObjectReference `json:"accessPolicyRef,omitempty"`
	Session          AgentExpositionSession  `json:"session,omitempty"`
	RateLimit        AgentRateLimitSpec      `json:"rateLimit,omitempty"`
	Streaming        *AgentStreamingSpec     `json:"streaming,omitempty"`
	ModelAlias       string                  `json:"modelAlias,omitempty"`
	ModelMetadata    AgentModelMetadata      `json:"modelMetadata,omitempty"`
	WebhookAllowlist []string                `json:"webhookAllowlist,omitempty"`
}

type AgentExpositionEndpoint struct {
	Path      string   `json:"path,omitempty"`
	Protocols []string `json:"protocols,omitempty"`
	External  bool     `json:"external,omitempty"`
}

type TrustedIssuer struct {
	Name      string                    `json:"name"`
	Type      string                    `json:"type,omitempty"`
	IssuerURL string                    `json:"issuerUrl,omitempty"`
	JWKSURI   string                    `json:"jwksUri,omitempty"`
	SecretRef *corev1.SecretKeySelector `json:"secretRef,omitempty"`
}

type AgentExpositionSession struct {
	Persistence                  string `json:"persistence,omitempty"`
	IdleTimeoutMinutes           int32  `json:"idleTimeoutMinutes,omitempty"`
	MaxConcurrentSessionsPerUser int32  `json:"maxConcurrentSessionsPerUser,omitempty"`
	WorkspaceRef                 string `json:"workspaceRef,omitempty"`
}

type AgentStreamingSpec struct {
	Enabled                  bool  `json:"enabled,omitempty"`
	HeartbeatIntervalSeconds int32 `json:"heartbeatIntervalSeconds,omitempty"`
}

type AgentModelMetadata struct {
	DisplayName  string   `json:"displayName,omitempty"`
	Description  string   `json:"description,omitempty"`
	Capabilities []string `json:"capabilities,omitempty"`
}

type AgentExpositionBindingStatus struct {
	Phase           string             `json:"phase,omitempty"`
	URL             string             `json:"url,omitempty"`
	ResolvedService string             `json:"resolvedService,omitempty"`
	Conditions      []metav1.Condition `json:"conditions,omitempty"`
}

type AgentExpositionBinding struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   AgentExpositionBindingSpec   `json:"spec,omitempty"`
	Status AgentExpositionBindingStatus `json:"status,omitempty"`
}

type AgentExpositionBindingList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []AgentExpositionBinding `json:"items"`
}

type AgentBindingSpec struct {
	Source      AgentBindingEndpoint `json:"source"`
	Target      AgentBindingTarget   `json:"target"`
	Purpose     string               `json:"purpose,omitempty"`
	CallPattern AgentCallPattern     `json:"callPattern,omitempty"`
}

type AgentBindingEndpoint struct {
	AgentRef corev1.ObjectReference `json:"agentRef"`
}

type AgentBindingTarget struct {
	AgentRef corev1.ObjectReference `json:"agentRef"`
	SkillID  string                 `json:"skillId,omitempty"`
}

type AgentCallPattern struct {
	Invocations string                  `json:"invocations,omitempty"`
	Criticality string                  `json:"criticality,omitempty"`
	FallbackRef *corev1.ObjectReference `json:"fallbackAgentRef,omitempty"`
}

type AgentBindingStatus struct {
	Phase      string             `json:"phase,omitempty"`
	Conditions []metav1.Condition `json:"conditions,omitempty"`
}

type AgentBinding struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   AgentBindingSpec   `json:"spec,omitempty"`
	Status AgentBindingStatus `json:"status,omitempty"`
}

type AgentBindingList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []AgentBinding `json:"items"`
}

type CLIToolRuntime string

const (
	CLIToolRuntimeShell    CLIToolRuntime = "shell"
	CLIToolRuntimeOpenAPI  CLIToolRuntime = "openapi"
	CLIToolRuntimeWASMSpin CLIToolRuntime = "wasm-spin"
)

type CLIToolRegistrySpec struct {
	Tools []CLIToolDefinition `json:"tools"`
}

type CLIToolDefinition struct {
	Name        string           `json:"name"`
	Description string           `json:"description,omitempty"`
	Runtime     CLIToolRuntime   `json:"runtime,omitempty"`
	Image       string           `json:"image,omitempty"`
	Command     []string         `json:"command,omitempty"`
	OpenAPISpec *OpenAPIToolSpec `json:"openApiSpec,omitempty"`
	Schema      string           `json:"schema,omitempty"`
}

type OpenAPIToolSpec struct {
	SpecURL      string   `json:"specUrl"`
	OperationIDs []string `json:"operationIds,omitempty"`
	BaseURL      string   `json:"baseUrl,omitempty"`
}

type CLIToolRegistryStatus struct {
	Phase      string             `json:"phase,omitempty"`
	Conditions []metav1.Condition `json:"conditions,omitempty"`
}

type CLIToolRegistry struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   CLIToolRegistrySpec   `json:"spec,omitempty"`
	Status CLIToolRegistryStatus `json:"status,omitempty"`
}

type CLIToolRegistryList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []CLIToolRegistry `json:"items"`
}

type CLIToolBindingSpec struct {
	AgentDeploymentRef corev1.LocalObjectReference `json:"agentDeploymentRef"`
	ToolRefs           []CLIToolRef                `json:"toolRefs"`
}

type CLIToolRef struct {
	Registry          string `json:"registry"`
	RegistryNamespace string `json:"registryNamespace,omitempty"`
	ToolName          string `json:"toolName"`
	AllowWrite        bool   `json:"allowWrite,omitempty"`
}

type CLIToolBindingStatus struct {
	Phase             string             `json:"phase,omitempty"`
	ResolvedConfigMap string             `json:"resolvedConfigMap,omitempty"`
	Conditions        []metav1.Condition `json:"conditions,omitempty"`
}

type CLIToolBinding struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   CLIToolBindingSpec   `json:"spec,omitempty"`
	Status CLIToolBindingStatus `json:"status,omitempty"`
}

type CLIToolBindingList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []CLIToolBinding `json:"items"`
}

type AgentCatalogEvalScore struct {
	Latest     string `json:"latest,omitempty"`
	Threshold  string `json:"threshold,omitempty"`
	LastEvalAt string `json:"lastEvalAt,omitempty"`
}

type AgentCatalogDependency struct {
	Name      string `json:"name,omitempty"`
	Namespace string `json:"namespace,omitempty"`
	SkillID   string `json:"skillId,omitempty"`
	Purpose   string `json:"purpose,omitempty"`
}

type AgentCatalogExposition struct {
	ModelAlias  string                   `json:"modelAlias,omitempty"`
	BindingRefs []corev1.ObjectReference `json:"bindingRefs,omitempty"`
}

type AgentCatalogEntrySpec struct {
	AgentDeploymentRef corev1.LocalObjectReference `json:"agentDeploymentRef"`
	DisplayName        string                      `json:"displayName,omitempty"`
	Description        string                      `json:"description,omitempty"`
	Framework          string                      `json:"framework,omitempty"`
	Version            string                      `json:"version,omitempty"`
	Capabilities       []string                    `json:"capabilities,omitempty"`
	Tools              []string                    `json:"tools,omitempty"`
	EvalScore          AgentCatalogEvalScore       `json:"evalScore,omitempty"`
	CalledBy           []AgentCatalogDependency    `json:"calledBy,omitempty"`
	Exposition         AgentCatalogExposition      `json:"exposition,omitempty"`
	Documentation      string                      `json:"documentation,omitempty"`
}

type AgentCatalogEntryStatus struct {
	Phase      string             `json:"phase,omitempty"`
	Health     string             `json:"health,omitempty"`
	Conditions []metav1.Condition `json:"conditions,omitempty"`
}

type AgentCatalogEntry struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   AgentCatalogEntrySpec   `json:"spec,omitempty"`
	Status AgentCatalogEntryStatus `json:"status,omitempty"`
}

type AgentCatalogEntryList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []AgentCatalogEntry `json:"items"`
}
