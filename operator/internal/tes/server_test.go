package tes

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	edgev1 "github.com/edgecore-io/edgecore/api/v1"
)

func TestTokenExchangeNarrowsScopeAndCreatesCredential(t *testing.T) {
	server := newTestServer(t)
	subjectToken := mustToken(t, []byte("edgecore-dev-signing-key"), jwt.MapClaims{
		"sub":   "user-123",
		"scope": "agent:read agent:write agent:admin",
		"exp":   time.Now().Add(time.Hour).Unix(),
	})

	body := mustJSON(t, tokenExchangeRequest{
		Namespace:      "dev",
		SubjectToken:   subjectToken,
		RequestedScope: "agent:read agent:delete",
		OriginAgent:    "orchestrator-agent",
		DelegateAgent:  "research-agent",
	})
	req := httptest.NewRequest(http.MethodPost, "/v1/token-exchange", bytes.NewReader(body))
	rec := httptest.NewRecorder()

	server.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}

	var resp tokenExchangeResponse
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(resp.GrantedScopes) != 1 || resp.GrantedScopes[0] != "agent:read" {
		t.Fatalf("granted scopes = %#v, want only agent:read", resp.GrantedScopes)
	}

	claims := jwt.MapClaims{}
	if _, err := jwt.ParseWithClaims(resp.AccessToken, claims, func(token *jwt.Token) (any, error) {
		return []byte("edgecore-dev-signing-key"), nil
	}); err != nil {
		t.Fatalf("parse returned token: %v", err)
	}
	if got, _ := claims["scope"].(string); got != "agent:read" {
		t.Fatalf("returned scope = %q, want agent:read", got)
	}

	var credential edgev1.DelegatedCredential
	if err := server.Client.Get(context.Background(), types.NamespacedName{Name: resp.DelegationName, Namespace: "dev"}, &credential); err != nil {
		t.Fatalf("get delegated credential: %v", err)
	}
	if credential.Spec.DelegateAgent != "research-agent" {
		t.Fatalf("delegateAgent = %q, want research-agent", credential.Spec.DelegateAgent)
	}

	var taskScope edgev1.TaskScope
	if err := server.Client.Get(context.Background(), types.NamespacedName{Name: resp.TaskScopeName, Namespace: "dev"}, &taskScope); err != nil {
		t.Fatalf("get task scope: %v", err)
	}
	if taskScope.Spec.RequestingAgent != "orchestrator-agent" {
		t.Fatalf("requestingAgent = %q, want orchestrator-agent", taskScope.Spec.RequestingAgent)
	}
}

func TestTokenExchangeRejectsPrivilegeElevation(t *testing.T) {
	server := newTestServer(t)
	subjectToken := mustToken(t, []byte("edgecore-dev-signing-key"), jwt.MapClaims{
		"sub":   "user-123",
		"scope": "agent:read",
		"exp":   time.Now().Add(time.Hour).Unix(),
	})

	body := mustJSON(t, tokenExchangeRequest{
		Namespace:      "dev",
		SubjectToken:   subjectToken,
		RequestedScope: "agent:admin",
		OriginAgent:    "orchestrator-agent",
		DelegateAgent:  "research-agent",
	})
	req := httptest.NewRequest(http.MethodPost, "/v1/token-exchange", bytes.NewReader(body))
	rec := httptest.NewRecorder()

	server.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403: %s", rec.Code, rec.Body.String())
	}
}

func newTestServer(t *testing.T) *Server {
	t.Helper()
	k8sClient := fake.NewClientBuilder().
		WithScheme(NewScheme()).
		WithStatusSubresource(&edgev1.DelegatedCredential{}).
		WithStatusSubresource(&edgev1.TaskScope{}).
		Build()
	return &Server{
		Client:           k8sClient,
		SigningKey:       []byte("edgecore-dev-signing-key"),
		DefaultNamespace: "edgecore-system",
		TokenTTL:         15 * time.Minute,
		Now: func() time.Time {
			return time.Date(2026, 5, 1, 7, 0, 0, 0, time.UTC)
		},
	}
}

func mustToken(t *testing.T, key []byte, claims jwt.MapClaims) string {
	t.Helper()
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	value, err := token.SignedString(key)
	if err != nil {
		t.Fatalf("SignedString() error = %v", err)
	}
	return value
}

func mustJSON(t *testing.T, payload any) []byte {
	t.Helper()
	data, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal json: %v", err)
	}
	return data
}
