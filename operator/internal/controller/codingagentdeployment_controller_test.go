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

func TestCodingAgentDeploymentReconcilerCreatesAgentDeployment(t *testing.T) {
	coding := &edgev1.CodingAgentDeployment{
		ObjectMeta: metav1.ObjectMeta{Name: "claude-code-dev", Namespace: "dev"},
		Spec: edgev1.CodingAgentDeploymentSpec{
			Agent:     edgev1.CodingAgentSpec{Type: "claude-code", Version: "latest"},
			Workspace: edgev1.CodingWorkspaceRef{Ref: "repo-workspace"},
			ShellPolicy: &edgev1.CodingShellPolicySpec{
				AllowedCommands: []string{"git", "go"},
				DeniedPatterns:  []string{"sudo"},
			},
			Resources: corev1.ResourceRequirements{
				Requests: corev1.ResourceList{
					corev1.ResourceCPU:    resource.MustParse("2"),
					corev1.ResourceMemory: resource.MustParse("4Gi"),
				},
			},
		},
	}

	scheme := newControllerScheme()
	k8sClient := fake.NewClientBuilder().
		WithScheme(scheme).
		WithStatusSubresource(&edgev1.CodingAgentDeployment{}).
		WithObjects(coding).
		Build()

	reconciler := &CodingAgentDeploymentReconciler{Client: k8sClient, Scheme: scheme}
	if _, err := reconciler.Reconcile(context.Background(), ctrlRequest("dev", "claude-code-dev")); err != nil {
		t.Fatalf("Reconcile() error = %v", err)
	}

	var agent edgev1.AgentDeployment
	if err := k8sClient.Get(context.Background(), types.NamespacedName{Name: "claude-code-dev", Namespace: "dev"}, &agent); err != nil {
		t.Fatalf("Get() agent error = %v", err)
	}
	if !workspaceEnabled(agent.Spec.Workspace) {
		t.Fatal("expected workspace-enabled AgentDeployment")
	}
	assertEnv(t, agent.Spec.Env, "EDGECORE_ALLOWED_COMMANDS")
	if agent.Spec.Image != "edgecore/claude-code:latest" {
		t.Fatalf("image = %q, want edgecore/claude-code:latest", agent.Spec.Image)
	}
}
