package v1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

var (
	GroupVersion = schema.GroupVersion{Group: "edgecore.io", Version: "v1"}

	SchemeBuilder = runtime.NewSchemeBuilder(addKnownTypes)
	AddToScheme   = SchemeBuilder.AddToScheme
)

func addKnownTypes(scheme *runtime.Scheme) error {
	scheme.AddKnownTypes(
		GroupVersion,
		&AgentDeployment{},
		&AgentDeploymentList{},
		&AgentSession{},
		&AgentSessionList{},
		&AgentPolicy{},
		&AgentPolicyList{},
		&ModelCatalogEntry{},
		&ModelCatalogEntryList{},
		&AmbientAgentTrigger{},
		&AmbientAgentTriggerList{},
		&AgentEvalJob{},
		&AgentEvalJobList{},
		&ApprovalRequest{},
		&ApprovalRequestList{},
		&DelegatedCredential{},
		&DelegatedCredentialList{},
		&TaskScope{},
		&TaskScopeList{},
		&AgentWorkspace{},
		&AgentWorkspaceList{},
		&AgentAPIKey{},
		&AgentAPIKeyList{},
		&CodingAgentDeployment{},
		&CodingAgentDeploymentList{},
		&AgentAccessPolicy{},
		&AgentAccessPolicyList{},
		&AgentExpositionBinding{},
		&AgentExpositionBindingList{},
		&AgentBinding{},
		&AgentBindingList{},
		&CLIToolRegistry{},
		&CLIToolRegistryList{},
		&CLIToolBinding{},
		&CLIToolBindingList{},
		&AgentCatalogEntry{},
		&AgentCatalogEntryList{},
	)
	metav1.AddToGroupVersion(scheme, GroupVersion)
	return nil
}
