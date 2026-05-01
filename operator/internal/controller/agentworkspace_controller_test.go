package controller

import (
	"context"
	"testing"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	edgev1 "github.com/edgecore-io/edgecore/api/v1"
)

func TestAgentWorkspaceReconcilerCreatesPVC(t *testing.T) {
	workspace := &edgev1.AgentWorkspace{
		ObjectMeta: metav1.ObjectMeta{Name: "hello-agent", Namespace: "dev"},
		Spec: edgev1.AgentWorkspaceSpec{
			AgentDeploymentRef: corev1.LocalObjectReference{Name: "hello-agent"},
			StorageSize:        resource.MustParse("2Gi"),
		},
	}

	scheme := newControllerScheme()
	k8sClient := fake.NewClientBuilder().
		WithScheme(scheme).
		WithStatusSubresource(&edgev1.AgentWorkspace{}).
		WithObjects(workspace).
		Build()

	reconciler := &AgentWorkspaceReconciler{Client: k8sClient, Scheme: scheme}
	if _, err := reconciler.Reconcile(context.Background(), ctrlRequest("dev", "hello-agent")); err != nil {
		t.Fatalf("Reconcile() error = %v", err)
	}

	var pvc corev1.PersistentVolumeClaim
	if err := k8sClient.Get(context.Background(), types.NamespacedName{Name: "hello-agent-workspace", Namespace: "dev"}, &pvc); err != nil {
		t.Fatalf("Get PVC error = %v", err)
	}
	if got := pvc.Spec.Resources.Requests.Storage().String(); got != "2Gi" {
		t.Fatalf("storage request = %q, want 2Gi", got)
	}

	var updated edgev1.AgentWorkspace
	if err := k8sClient.Get(context.Background(), types.NamespacedName{Name: "hello-agent", Namespace: "dev"}, &updated); err != nil {
		t.Fatalf("Get workspace error = %v", err)
	}
	if updated.Status.ObservedPVC != "hello-agent-workspace" {
		t.Fatalf("observedPVC = %q, want hello-agent-workspace", updated.Status.ObservedPVC)
	}
}

func newControllerScheme() *runtime.Scheme {
	scheme := runtime.NewScheme()
	_ = edgev1.AddToScheme(scheme)
	_ = corev1.AddToScheme(scheme)
	return scheme
}

func ctrlRequest(namespace, name string) ctrl.Request {
	return ctrl.Request{NamespacedName: types.NamespacedName{Namespace: namespace, Name: name}}
}
