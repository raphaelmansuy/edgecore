package controller

import (
	"context"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	edgev1 "github.com/edgecore-io/edgecore/api/v1"
)

func TestAgentAccessPolicyReconcilerMarksReadyWhenAgentExists(t *testing.T) {
	agent := &edgev1.AgentDeployment{
		ObjectMeta: metav1.ObjectMeta{Name: "research-agent", Namespace: "dev"},
	}
	policy := &edgev1.AgentAccessPolicy{
		ObjectMeta: metav1.ObjectMeta{Name: "research-policy", Namespace: "dev"},
		Spec: edgev1.AgentAccessPolicySpec{
			AgentRef: corev1.ObjectReference{Name: "research-agent", Namespace: "dev"},
		},
	}

	k8sClient := fake.NewClientBuilder().
		WithScheme(newControllerScheme()).
		WithStatusSubresource(&edgev1.AgentAccessPolicy{}).
		WithObjects(agent, policy).
		Build()

	reconciler := &AgentAccessPolicyReconciler{Client: k8sClient}
	if _, err := reconciler.Reconcile(context.Background(), ctrlRequest("dev", "research-policy")); err != nil {
		t.Fatalf("Reconcile() error = %v", err)
	}

	var updated edgev1.AgentAccessPolicy
	if err := k8sClient.Get(context.Background(), types.NamespacedName{Name: "research-policy", Namespace: "dev"}, &updated); err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if updated.Status.Phase != "Ready" {
		t.Fatalf("phase = %q, want Ready", updated.Status.Phase)
	}
}
