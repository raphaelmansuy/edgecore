package controller

import (
	"context"
	"testing"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	edgev1 "github.com/edgecore-io/edgecore/api/v1"
)

func TestAgentCatalogEntryReconcilerBuildsCatalogFromAgentEvalAndTools(t *testing.T) {
	scheme := newControllerScheme()
	_ = edgev1.AddToScheme(scheme)
	agent := &edgev1.AgentDeployment{
		ObjectMeta: metav1.ObjectMeta{Name: "hello-agent", Namespace: "dev"},
		Spec: edgev1.AgentDeploymentSpec{
			Image:     "edgecore/hello-agent:dev",
			Framework: "custom",
			Compute: edgev1.ComputeSpec{
				CPU:    resource.MustParse("100m"),
				Memory: resource.MustParse("128Mi"),
			},
			Workspace: &edgev1.WorkspaceSpec{Enabled: true},
		},
		Status: edgev1.AgentDeploymentStatus{
			Phase:         edgev1.AgentPhaseRunning,
			ReadyReplicas: 1,
		},
	}
	eval := &edgev1.AgentEvalJob{
		ObjectMeta: metav1.ObjectMeta{Name: "hello-eval", Namespace: "dev", CreationTimestamp: metav1.Now()},
		Spec: edgev1.AgentEvalJobSpec{
			AgentDeploymentRef: corev1.LocalObjectReference{Name: "hello-agent"},
			PassThreshold:      "0.90",
		},
		Status: edgev1.AgentEvalJobStatus{Score: "1.0"},
	}
	binding := &edgev1.CLIToolBinding{
		ObjectMeta: metav1.ObjectMeta{Name: "hello-tools", Namespace: "dev"},
		Spec: edgev1.CLIToolBindingSpec{
			AgentDeploymentRef: corev1.LocalObjectReference{Name: "hello-agent"},
			ToolRefs: []edgev1.CLIToolRef{
				{Registry: "standard-tools", ToolName: "kubectl_get"},
			},
		},
	}
	agentBinding := &edgev1.AgentBinding{
		ObjectMeta: metav1.ObjectMeta{Name: "report-uses-hello", Namespace: "dev"},
		Spec: edgev1.AgentBindingSpec{
			Source:  edgev1.AgentBindingEndpoint{AgentRef: corev1.ObjectReference{Name: "report-agent", Namespace: "dev"}},
			Target:  edgev1.AgentBindingTarget{AgentRef: corev1.ObjectReference{Name: "hello-agent", Namespace: "dev"}, SkillID: "summarize"},
			Purpose: "Delegates summary generation",
		},
	}
	exposition := &edgev1.AgentExpositionBinding{
		ObjectMeta: metav1.ObjectMeta{Name: "hello-openai", Namespace: "dev"},
		Spec: edgev1.AgentExpositionBindingSpec{
			AgentRef:   corev1.ObjectReference{Name: "hello-agent", Namespace: "dev"},
			Endpoint:   edgev1.AgentExpositionEndpoint{Path: "/agents/hello"},
			ModelAlias: "hello-agent-v1",
		},
	}

	k8sClient := fake.NewClientBuilder().
		WithScheme(scheme).
		WithStatusSubresource(&edgev1.AgentCatalogEntry{}).
		WithObjects(agent, eval, binding, agentBinding, exposition).
		Build()

	reconciler := &AgentCatalogEntryReconciler{Client: k8sClient, Scheme: scheme}
	if _, err := reconciler.Reconcile(context.Background(), ctrlRequest("dev", "hello-agent")); err != nil {
		t.Fatalf("Reconcile() error = %v", err)
	}

	var entry edgev1.AgentCatalogEntry
	if err := k8sClient.Get(context.Background(), types.NamespacedName{Name: "hello-agent", Namespace: "dev"}, &entry); err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if entry.Spec.Framework != "custom" {
		t.Fatalf("framework = %q, want custom", entry.Spec.Framework)
	}
	if len(entry.Spec.Tools) != 1 || entry.Spec.Tools[0] != "kubectl_get" {
		t.Fatalf("tools = %#v, want kubectl_get", entry.Spec.Tools)
	}
	if entry.Spec.EvalScore.Latest != "1.0" {
		t.Fatalf("eval score = %#v, want 1.0", entry.Spec.EvalScore)
	}
	if len(entry.Spec.CalledBy) != 1 || entry.Spec.CalledBy[0].Name != "report-agent" {
		t.Fatalf("calledBy = %#v, want report-agent", entry.Spec.CalledBy)
	}
	if entry.Spec.Exposition.ModelAlias != "hello-agent-v1" {
		t.Fatalf("modelAlias = %q, want hello-agent-v1", entry.Spec.Exposition.ModelAlias)
	}
	if entry.Status.Health != "healthy" {
		t.Fatalf("health = %q, want healthy", entry.Status.Health)
	}
}
