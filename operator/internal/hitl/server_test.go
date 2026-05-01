package hitl

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	edgev1 "github.com/edgecore-io/edgecore/api/v1"
)

func TestCreateApprovalCreatesCRAndSession(t *testing.T) {
	server, k8sClient := newTestServer(t, time.Date(2026, 5, 1, 14, 0, 0, 0, time.UTC))

	body := mustJSON(t, CreateApprovalRequest{
		Namespace:       "dev",
		AgentDeployment: "hello-agent",
		SessionID:       "sess-123",
		Action:          "delete_customer_records",
		Details:         map[string]string{"customerId": "cust-1"},
		TimeoutSeconds:  30,
	})
	req := httptest.NewRequest(http.MethodPost, "/v1/approvals/request", bytes.NewReader(body))
	rec := httptest.NewRecorder()

	server.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("status = %d, want 202: %s", rec.Code, rec.Body.String())
	}

	var resp ApprovalResponse
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	var approval edgev1.ApprovalRequest
	if err := k8sClient.Get(req.Context(), types.NamespacedName{Name: resp.ApprovalID, Namespace: "dev"}, &approval); err != nil {
		t.Fatalf("get approval: %v", err)
	}
	if approval.Status.State != edgev1.ApprovalStatePending {
		t.Fatalf("approval state = %q, want Pending", approval.Status.State)
	}

	var session edgev1.AgentSession
	if err := k8sClient.Get(req.Context(), types.NamespacedName{Name: "sess-123", Namespace: "dev"}, &session); err != nil {
		t.Fatalf("get session: %v", err)
	}
	if session.Status.Phase != "PendingApproval" {
		t.Fatalf("session phase = %q, want PendingApproval", session.Status.Phase)
	}
}

func TestApproveUpdatesApprovalAndSession(t *testing.T) {
	now := time.Date(2026, 5, 1, 14, 0, 0, 0, time.UTC)
	server, k8sClient := newTestServer(t, now)
	approval := seededApproval("dev", "approval-1", "hello-agent", "sess-123", now)
	session := seededSession("dev", "sess-123", "hello-agent", now)
	k8sClient = fake.NewClientBuilder().
		WithScheme(NewScheme()).
		WithStatusSubresource(&edgev1.ApprovalRequest{}, &edgev1.AgentSession{}).
		WithObjects(approval, session).
		Build()
	server.Client = k8sClient

	req := httptest.NewRequest(http.MethodPost, "/v1/approvals/approval-1/approve?namespace=dev", bytes.NewReader(mustJSON(t, DecisionRequest{
		DecidedBy: "platform-admin",
		Reason:    "review complete",
	})))
	rec := httptest.NewRecorder()

	server.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}

	var updated edgev1.ApprovalRequest
	if err := k8sClient.Get(req.Context(), types.NamespacedName{Name: "approval-1", Namespace: "dev"}, &updated); err != nil {
		t.Fatalf("get approval: %v", err)
	}
	if updated.Status.State != edgev1.ApprovalStateApproved {
		t.Fatalf("approval state = %q, want Approved", updated.Status.State)
	}

	var sessionAfter edgev1.AgentSession
	if err := k8sClient.Get(req.Context(), types.NamespacedName{Name: "sess-123", Namespace: "dev"}, &sessionAfter); err != nil {
		t.Fatalf("get session: %v", err)
	}
	if sessionAfter.Status.Phase != "Approved" {
		t.Fatalf("session phase = %q, want Approved", sessionAfter.Status.Phase)
	}
}

func TestGetApprovalExpiresStalePendingRequest(t *testing.T) {
	base := time.Date(2026, 5, 1, 14, 0, 0, 0, time.UTC)
	server, k8sClient := newTestServer(t, base.Add(10*time.Second))
	approval := seededApproval("dev", "approval-1", "hello-agent", "sess-123", base)
	approval.Spec.TimeoutSeconds = 5
	session := seededSession("dev", "sess-123", "hello-agent", base)
	k8sClient = fake.NewClientBuilder().
		WithScheme(NewScheme()).
		WithStatusSubresource(&edgev1.ApprovalRequest{}, &edgev1.AgentSession{}).
		WithObjects(approval, session).
		Build()
	server.Client = k8sClient

	req := httptest.NewRequest(http.MethodGet, "/v1/approvals/approval-1?namespace=dev", nil)
	rec := httptest.NewRecorder()

	server.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}

	var updated edgev1.ApprovalRequest
	if err := k8sClient.Get(req.Context(), types.NamespacedName{Name: "approval-1", Namespace: "dev"}, &updated); err != nil {
		t.Fatalf("get approval: %v", err)
	}
	if updated.Status.State != edgev1.ApprovalStateExpired {
		t.Fatalf("approval state = %q, want Expired", updated.Status.State)
	}
}

func newTestServer(t *testing.T, now time.Time) (*Server, client.Client) {
	t.Helper()
	k8sClient := fake.NewClientBuilder().
		WithScheme(NewScheme()).
		WithStatusSubresource(&edgev1.ApprovalRequest{}, &edgev1.AgentSession{}).
		Build()
	return &Server{
		Client:           k8sClient,
		DefaultNamespace: "edgecore-system",
		Now: func() time.Time {
			return now
		},
	}, k8sClient
}

func mustJSON(t *testing.T, payload any) []byte {
	t.Helper()
	data, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal json: %v", err)
	}
	return data
}

func seededApproval(namespace, name, agentName, sessionID string, requestedAt time.Time) *edgev1.ApprovalRequest {
	now := metav1.NewTime(requestedAt)
	return &edgev1.ApprovalRequest{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: namespace},
		Spec: edgev1.ApprovalRequestSpec{
			AgentDeploymentRef: corev1.LocalObjectReference{Name: agentName},
			SessionID:          sessionID,
			Action: edgev1.ApprovalAction{
				ToolName: "delete_customer_records",
			},
			TimeoutSeconds: 30,
		},
		Status: edgev1.ApprovalRequestStatus{
			State:       edgev1.ApprovalStatePending,
			RequestedAt: &now,
			ResumeToken: "resume.dev.approval-1.seed",
		},
	}
}

func seededSession(namespace, name, agentName string, now time.Time) *edgev1.AgentSession {
	ts := metav1.NewTime(now)
	return &edgev1.AgentSession{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: namespace},
		Spec: edgev1.AgentSessionSpec{
			AgentDeploymentRef: corev1.LocalObjectReference{Name: agentName},
			UserID:             name,
			TTLSeconds:         30,
		},
		Status: edgev1.AgentSessionStatus{
			Phase:      "PendingApproval",
			LastActive: &ts,
		},
	}
}
