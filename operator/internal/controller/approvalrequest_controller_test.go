package controller

import (
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"

	edgev1 "github.com/edgecore-io/edgecore/api/v1"
)

func TestApprovalExpired(t *testing.T) {
	requestedAt := metav1.NewTime(time.Date(2026, 5, 1, 14, 0, 0, 0, time.UTC))
	approval := edgev1.ApprovalRequest{
		Spec: edgev1.ApprovalRequestSpec{TimeoutSeconds: 5},
		Status: edgev1.ApprovalRequestStatus{
			State:       edgev1.ApprovalStatePending,
			RequestedAt: &requestedAt,
		},
	}

	if !approvalExpired(approval, requestedAt.Add(6*time.Second)) {
		t.Fatal("expected approval to be expired after timeout")
	}
}

func TestResumeTokenIncludesNamespacedIdentity(t *testing.T) {
	token := resumeToken(types.NamespacedName{Name: "approval-1", Namespace: "dev"}, "seed")
	if token != "resume.dev.approval-1.seed" {
		t.Fatalf("resume token = %q, want deterministic namespaced token", token)
	}
}
