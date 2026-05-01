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

func TestDelegatedCredentialReconcilerMarksExpired(t *testing.T) {
	credential := &edgev1.DelegatedCredential{
		ObjectMeta: metav1.ObjectMeta{Name: "delegation", Namespace: "dev"},
		Spec: edgev1.DelegatedCredentialSpec{
			OriginAgent:   "hello-agent",
			DelegateAgent: "search-agent",
			GrantedScopes: []string{"agent:read"},
			ExpiresAt:     metav1.NewTime(time.Now().Add(-time.Minute)),
		},
	}

	k8sClient := fake.NewClientBuilder().
		WithScheme(newControllerScheme()).
		WithStatusSubresource(&edgev1.DelegatedCredential{}).
		WithObjects(credential).
		Build()

	reconciler := &DelegatedCredentialReconciler{Client: k8sClient}
	if _, err := reconciler.Reconcile(context.Background(), ctrlRequest("dev", "delegation")); err != nil {
		t.Fatalf("Reconcile() error = %v", err)
	}

	var updated edgev1.DelegatedCredential
	if err := k8sClient.Get(context.Background(), types.NamespacedName{Name: "delegation", Namespace: "dev"}, &updated); err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if updated.Status.Phase != edgev1.DelegatedCredentialPhaseExpired {
		t.Fatalf("phase = %q, want Expired", updated.Status.Phase)
	}
}
