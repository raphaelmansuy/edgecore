package controller

import (
	"context"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	edgev1 "github.com/edgecore-io/edgecore/api/v1"
)

func TestAgentAPIKeyReconcilerCreatesSecret(t *testing.T) {
	apiKey := &edgev1.AgentAPIKey{
		ObjectMeta: metav1.ObjectMeta{Name: "ci-key", Namespace: "dev"},
		Spec: edgev1.AgentAPIKeySpec{
			ServiceAccountRef: corev1.ObjectReference{Name: "ci-sa", Namespace: "dev"},
			ExpiresAt:         metav1.NewTime(time.Now().Add(time.Hour)),
		},
	}

	k8sClient := fake.NewClientBuilder().
		WithScheme(newControllerScheme()).
		WithStatusSubresource(&edgev1.AgentAPIKey{}).
		WithObjects(apiKey).
		Build()

	reconciler := &AgentAPIKeyReconciler{Client: k8sClient, Scheme: newControllerScheme()}
	if _, err := reconciler.Reconcile(context.Background(), ctrlRequest("dev", "ci-key")); err != nil {
		t.Fatalf("Reconcile() error = %v", err)
	}

	var secret corev1.Secret
	if err := k8sClient.Get(context.Background(), types.NamespacedName{Name: "ci-key-credentials", Namespace: "dev"}, &secret); err != nil {
		t.Fatalf("Get() secret error = %v", err)
	}
	if string(secret.Data["apiKey"]) == "" {
		t.Fatal("expected apiKey secret data")
	}

	var updated edgev1.AgentAPIKey
	if err := k8sClient.Get(context.Background(), types.NamespacedName{Name: "ci-key", Namespace: "dev"}, &updated); err != nil {
		t.Fatalf("Get() apiKey error = %v", err)
	}
	if updated.Status.SecretName != "ci-key-credentials" {
		t.Fatalf("secretName = %q, want ci-key-credentials", updated.Status.SecretName)
	}
}
