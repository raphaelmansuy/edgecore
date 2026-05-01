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

func TestAgentBindingReconcilerMarksBindingReady(t *testing.T) {
	source := &edgev1.AgentDeployment{ObjectMeta: metav1.ObjectMeta{Name: "report-agent", Namespace: "dev"}}
	target := &edgev1.AgentDeployment{ObjectMeta: metav1.ObjectMeta{Name: "research-agent", Namespace: "dev"}}
	binding := &edgev1.AgentBinding{
		ObjectMeta: metav1.ObjectMeta{Name: "report-uses-research", Namespace: "dev"},
		Spec: edgev1.AgentBindingSpec{
			Source: edgev1.AgentBindingEndpoint{AgentRef: corev1.ObjectReference{Name: "report-agent", Namespace: "dev"}},
			Target: edgev1.AgentBindingTarget{AgentRef: corev1.ObjectReference{Name: "research-agent", Namespace: "dev"}, SkillID: "web-search"},
		},
	}

	k8sClient := fake.NewClientBuilder().
		WithScheme(newControllerScheme()).
		WithStatusSubresource(&edgev1.AgentBinding{}).
		WithObjects(source, target, binding).
		Build()

	reconciler := &AgentBindingReconciler{Client: k8sClient}
	if _, err := reconciler.Reconcile(context.Background(), ctrlRequest("dev", "report-uses-research")); err != nil {
		t.Fatalf("Reconcile() error = %v", err)
	}

	var updated edgev1.AgentBinding
	if err := k8sClient.Get(context.Background(), types.NamespacedName{Name: "report-uses-research", Namespace: "dev"}, &updated); err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if updated.Status.Phase != "Ready" {
		t.Fatalf("phase = %q, want Ready", updated.Status.Phase)
	}
}
