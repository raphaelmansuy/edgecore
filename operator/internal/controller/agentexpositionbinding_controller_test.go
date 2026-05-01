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

func TestAgentExpositionBindingReconcilerPublishesResolvedURL(t *testing.T) {
	binding := &edgev1.AgentExpositionBinding{
		ObjectMeta: metav1.ObjectMeta{Name: "research-openwebui", Namespace: "dev"},
		Spec: edgev1.AgentExpositionBindingSpec{
			AgentRef:   corev1.ObjectReference{Name: "research-agent", Namespace: "dev"},
			Endpoint:   edgev1.AgentExpositionEndpoint{Path: "/agents/research"},
			ModelAlias: "research-agent-v1",
		},
	}

	k8sClient := fake.NewClientBuilder().
		WithScheme(newControllerScheme()).
		WithStatusSubresource(&edgev1.AgentExpositionBinding{}).
		WithObjects(binding).
		Build()

	reconciler := &AgentExpositionBindingReconciler{Client: k8sClient}
	if _, err := reconciler.Reconcile(context.Background(), ctrlRequest("dev", "research-openwebui")); err != nil {
		t.Fatalf("Reconcile() error = %v", err)
	}

	var updated edgev1.AgentExpositionBinding
	if err := k8sClient.Get(context.Background(), types.NamespacedName{Name: "research-openwebui", Namespace: "dev"}, &updated); err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if updated.Status.URL == "" || updated.Status.ResolvedService != "research-agent" {
		t.Fatalf("status = %#v, want resolved service and URL", updated.Status)
	}
}
