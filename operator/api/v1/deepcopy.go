package v1

import (
	"encoding/json"

	"k8s.io/apimachinery/pkg/runtime"
)

func deepCopyJSON[T any](in *T) *T {
	if in == nil {
		return nil
	}
	out := new(T)
	// The API structs only contain JSON-serializable Kubernetes value types.
	// Using JSON here keeps this hand scaffold deterministic until codegen is
	// introduced; generated DeepCopy methods can replace this without API churn.
	data, err := json.Marshal(in)
	if err != nil {
		panic(err)
	}
	if err := json.Unmarshal(data, out); err != nil {
		panic(err)
	}
	return out
}

func (in *AgentDeployment) DeepCopyObject() runtime.Object {
	return deepCopyJSON(in)
}

func (in *AgentDeploymentList) DeepCopyObject() runtime.Object {
	return deepCopyJSON(in)
}

func (in *AgentSession) DeepCopyObject() runtime.Object {
	return deepCopyJSON(in)
}

func (in *AgentSessionList) DeepCopyObject() runtime.Object {
	return deepCopyJSON(in)
}

func (in *AgentPolicy) DeepCopyObject() runtime.Object {
	return deepCopyJSON(in)
}

func (in *AgentPolicyList) DeepCopyObject() runtime.Object {
	return deepCopyJSON(in)
}

func (in *ModelCatalogEntry) DeepCopyObject() runtime.Object {
	return deepCopyJSON(in)
}

func (in *ModelCatalogEntryList) DeepCopyObject() runtime.Object {
	return deepCopyJSON(in)
}

func (in *AmbientAgentTrigger) DeepCopyObject() runtime.Object {
	return deepCopyJSON(in)
}

func (in *AmbientAgentTriggerList) DeepCopyObject() runtime.Object {
	return deepCopyJSON(in)
}

func (in *AgentEvalJob) DeepCopyObject() runtime.Object {
	return deepCopyJSON(in)
}

func (in *AgentEvalJobList) DeepCopyObject() runtime.Object {
	return deepCopyJSON(in)
}

func (in *ApprovalRequest) DeepCopyObject() runtime.Object {
	return deepCopyJSON(in)
}

func (in *ApprovalRequestList) DeepCopyObject() runtime.Object {
	return deepCopyJSON(in)
}

func (in *DelegatedCredential) DeepCopyObject() runtime.Object {
	return deepCopyJSON(in)
}

func (in *DelegatedCredentialList) DeepCopyObject() runtime.Object {
	return deepCopyJSON(in)
}

func (in *TaskScope) DeepCopyObject() runtime.Object {
	return deepCopyJSON(in)
}

func (in *TaskScopeList) DeepCopyObject() runtime.Object {
	return deepCopyJSON(in)
}

func (in *AgentWorkspace) DeepCopyObject() runtime.Object {
	return deepCopyJSON(in)
}

func (in *AgentWorkspaceList) DeepCopyObject() runtime.Object {
	return deepCopyJSON(in)
}

func (in *AgentAPIKey) DeepCopyObject() runtime.Object {
	return deepCopyJSON(in)
}

func (in *AgentAPIKeyList) DeepCopyObject() runtime.Object {
	return deepCopyJSON(in)
}

func (in *CodingAgentDeployment) DeepCopyObject() runtime.Object {
	return deepCopyJSON(in)
}

func (in *CodingAgentDeploymentList) DeepCopyObject() runtime.Object {
	return deepCopyJSON(in)
}

func (in *AgentAccessPolicy) DeepCopyObject() runtime.Object {
	return deepCopyJSON(in)
}

func (in *AgentAccessPolicyList) DeepCopyObject() runtime.Object {
	return deepCopyJSON(in)
}

func (in *AgentExpositionBinding) DeepCopyObject() runtime.Object {
	return deepCopyJSON(in)
}

func (in *AgentExpositionBindingList) DeepCopyObject() runtime.Object {
	return deepCopyJSON(in)
}

func (in *AgentBinding) DeepCopyObject() runtime.Object {
	return deepCopyJSON(in)
}

func (in *AgentBindingList) DeepCopyObject() runtime.Object {
	return deepCopyJSON(in)
}

func (in *CLIToolRegistry) DeepCopyObject() runtime.Object {
	return deepCopyJSON(in)
}

func (in *CLIToolRegistryList) DeepCopyObject() runtime.Object {
	return deepCopyJSON(in)
}

func (in *CLIToolBinding) DeepCopyObject() runtime.Object {
	return deepCopyJSON(in)
}

func (in *CLIToolBindingList) DeepCopyObject() runtime.Object {
	return deepCopyJSON(in)
}

func (in *AgentCatalogEntry) DeepCopyObject() runtime.Object {
	return deepCopyJSON(in)
}

func (in *AgentCatalogEntryList) DeepCopyObject() runtime.Object {
	return deepCopyJSON(in)
}
