package controller

import (
	"context"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	edgev1 "github.com/edgecore-io/edgecore/api/v1"
)

func TestTaskScopeReconcilerExpiresScopes(t *testing.T) {
	scope := &edgev1.TaskScope{
		ObjectMeta: metav1.ObjectMeta{Name: "delegation-scope", Namespace: "dev"},
		Spec: edgev1.TaskScopeSpec{
			RequestingAgent: "origin-agent",
			OnBehalfOf:      edgev1.TaskSubject{UserID: "user-1"},
			IssuedAt:        metav1.NewTime(time.Now().Add(-10 * time.Minute)),
			ExpiresAt:       metav1.NewTime(time.Now().Add(-time.Minute)),
		},
	}

	k8sClient := fake.NewClientBuilder().
		WithScheme(newControllerScheme()).
		WithStatusSubresource(&edgev1.TaskScope{}).
		WithObjects(scope).
		Build()

	reconciler := &TaskScopeReconciler{Client: k8sClient}
	if _, err := reconciler.Reconcile(context.Background(), ctrlRequest("dev", "delegation-scope")); err != nil {
		t.Fatalf("Reconcile() error = %v", err)
	}

	var updated edgev1.TaskScope
	if err := k8sClient.Get(context.Background(), types.NamespacedName{Name: "delegation-scope", Namespace: "dev"}, &updated); err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if updated.Status.Phase != edgev1.TaskScopePhaseExpired {
		t.Fatalf("phase = %q, want Expired", updated.Status.Phase)
	}
}
