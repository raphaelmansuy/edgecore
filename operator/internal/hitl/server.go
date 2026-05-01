package hitl

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	edgev1 "github.com/edgecore-io/edgecore/api/v1"
)

var invalidNameChars = regexp.MustCompile(`[^a-z0-9-]+`)

const (
	managedByLabel = "edgecore.io/managed-by"
	agentNameLabel = "edgecore.io/agent"
)

type Server struct {
	Client           client.Client
	DefaultNamespace string
	Now              func() time.Time
}

type CreateApprovalRequest struct {
	Namespace       string            `json:"namespace,omitempty"`
	AgentDeployment string            `json:"agent_deployment"`
	SessionID       string            `json:"session_id"`
	Action          string            `json:"action"`
	ToolName        string            `json:"tool_name,omitempty"`
	Details         map[string]string `json:"details,omitempty"`
	TimeoutSeconds  int32             `json:"timeout_seconds,omitempty"`
}

type DecisionRequest struct {
	DecidedBy string `json:"decided_by,omitempty"`
	Reason    string `json:"reason,omitempty"`
}

type ApprovalResponse struct {
	ApprovalID  string `json:"approval_id"`
	State       string `json:"state"`
	ResumeToken string `json:"resume_token,omitempty"`
	Reason      string `json:"reason,omitempty"`
}

type ApprovalStatusResponse struct {
	ApprovalID  string     `json:"approval_id"`
	State       string     `json:"state"`
	ResumeToken string     `json:"resume_token,omitempty"`
	RequestedAt *time.Time `json:"requested_at,omitempty"`
	DecidedAt   *time.Time `json:"decided_at,omitempty"`
	DecidedBy   string     `json:"decided_by,omitempty"`
	Reason      string     `json:"reason,omitempty"`
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", s.handleHealth)
	mux.HandleFunc("/v1/approvals/request", s.handleCreateApproval)
	mux.HandleFunc("/v1/approvals/", s.handleApprovalByID)
	return mux
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleCreateApproval(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req CreateApprovalRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if strings.TrimSpace(req.AgentDeployment) == "" || strings.TrimSpace(req.SessionID) == "" || strings.TrimSpace(req.Action) == "" {
		http.Error(w, "agent_deployment, session_id, and action are required", http.StatusBadRequest)
		return
	}

	namespace := strings.TrimSpace(req.Namespace)
	if namespace == "" {
		namespace = s.defaultNamespace()
	}
	now := metav1.NewTime(s.now())
	approvalName := approvalResourceName(req.SessionID, now.Time)
	toolName := strings.TrimSpace(req.ToolName)
	if toolName == "" {
		toolName = req.Action
	}

	approval := edgev1.ApprovalRequest{
		ObjectMeta: metav1.ObjectMeta{
			Name:      approvalName,
			Namespace: namespace,
			Labels: map[string]string{
				managedByLabel:         "edgecore-hitl",
				agentNameLabel:         req.AgentDeployment,
				"edgecore.io/session":  req.SessionID,
				"edgecore.io/approval": approvalName,
			},
		},
		Spec: edgev1.ApprovalRequestSpec{
			AgentDeploymentRef: corev1.LocalObjectReference{Name: req.AgentDeployment},
			SessionID:          req.SessionID,
			Action: edgev1.ApprovalAction{
				ToolName: toolName,
				Args:     req.Details,
				Risk:     edgev1.ApprovalRiskHigh,
			},
			TimeoutSeconds: approvalTimeout(req.TimeoutSeconds),
		},
	}
	if err := s.Client.Create(r.Context(), &approval); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	if err := s.ensureSession(r.Context(), namespace, approval.Spec, now); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if err := s.updateApprovalStatus(r.Context(), types.NamespacedName{Name: approvalName, Namespace: namespace}, edgev1.ApprovalStatePending, "edgecore-hitl", "", now); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	writeJSON(w, http.StatusAccepted, ApprovalResponse{
		ApprovalID:  approvalName,
		State:       string(edgev1.ApprovalStatePending),
		ResumeToken: resumeToken(types.NamespacedName{Name: approvalName, Namespace: namespace}, now.Time.UTC().Format(time.RFC3339Nano)),
	})
}

func (s *Server) handleApprovalByID(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/v1/approvals/")
	parts := strings.Split(strings.Trim(path, "/"), "/")
	if len(parts) == 0 || parts[0] == "" {
		http.Error(w, "approval id is required", http.StatusBadRequest)
		return
	}

	name := parts[0]
	namespace := strings.TrimSpace(r.URL.Query().Get("namespace"))
	if namespace == "" {
		namespace = s.defaultNamespace()
	}
	key := types.NamespacedName{Name: name, Namespace: namespace}

	switch {
	case len(parts) == 1 && r.Method == http.MethodGet:
		s.handleGetApproval(w, r, key)
	case len(parts) == 2 && r.Method == http.MethodPost && (parts[1] == "approve" || parts[1] == "reject"):
		s.handleDecision(w, r, key, parts[1] == "approve")
	default:
		http.Error(w, "not found", http.StatusNotFound)
	}
}

func (s *Server) handleGetApproval(w http.ResponseWriter, r *http.Request, key types.NamespacedName) {
	approval, err := s.loadApproval(r.Context(), key)
	if err != nil {
		statusCode := http.StatusInternalServerError
		if apierrors.IsNotFound(err) {
			statusCode = http.StatusNotFound
		}
		http.Error(w, err.Error(), statusCode)
		return
	}
	approval, err = s.ensureFreshApprovalState(r.Context(), approval)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, statusResponse(approval))
}

func (s *Server) handleDecision(w http.ResponseWriter, r *http.Request, key types.NamespacedName, approve bool) {
	var req DecisionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil && err.Error() != "EOF" {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	approval, err := s.loadApproval(r.Context(), key)
	if err != nil {
		statusCode := http.StatusInternalServerError
		if apierrors.IsNotFound(err) {
			statusCode = http.StatusNotFound
		}
		http.Error(w, err.Error(), statusCode)
		return
	}
	approval, err = s.ensureFreshApprovalState(r.Context(), approval)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if approval.Status.State != edgev1.ApprovalStatePending {
		writeJSON(w, http.StatusConflict, statusResponse(approval))
		return
	}

	state := edgev1.ApprovalStateRejected
	if approve {
		state = edgev1.ApprovalStateApproved
	}
	now := metav1.NewTime(s.now())
	reason := strings.TrimSpace(req.Reason)
	if reason == "" {
		reason = strings.ToLower(string(state)) + " via HITL API"
	}
	decidedBy := strings.TrimSpace(req.DecidedBy)
	if decidedBy == "" {
		decidedBy = "anonymous"
	}
	if err := s.updateApprovalStatus(r.Context(), key, state, decidedBy, reason, now); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	updated, err := s.loadApproval(r.Context(), key)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, statusResponse(updated))
}

func (s *Server) ensureFreshApprovalState(ctx context.Context, approval *edgev1.ApprovalRequest) (*edgev1.ApprovalRequest, error) {
	if approval.Status.State != edgev1.ApprovalStatePending || !approvalExpired(*approval, s.now()) {
		return approval, nil
	}
	now := metav1.NewTime(s.now())
	if err := s.updateApprovalStatus(ctx, client.ObjectKeyFromObject(approval), edgev1.ApprovalStateExpired, "edgecore-hitl-timeout", "approval request expired before a human decision was recorded", now); err != nil {
		return nil, err
	}
	return s.loadApproval(ctx, client.ObjectKeyFromObject(approval))
}

func (s *Server) loadApproval(ctx context.Context, key types.NamespacedName) (*edgev1.ApprovalRequest, error) {
	var approval edgev1.ApprovalRequest
	if err := s.Client.Get(ctx, key, &approval); err != nil {
		return nil, err
	}
	return &approval, nil
}

func (s *Server) ensureSession(ctx context.Context, namespace string, spec edgev1.ApprovalRequestSpec, now metav1.Time) error {
	var session edgev1.AgentSession
	session.Name = sessionResourceName(spec.SessionID)
	session.Namespace = namespace
	_, err := controllerutil.CreateOrUpdate(ctx, s.Client, &session, func() error {
		if session.Labels == nil {
			session.Labels = map[string]string{}
		}
		session.Labels[managedByLabel] = "edgecore-hitl"
		session.Spec.AgentDeploymentRef = spec.AgentDeploymentRef
		session.Spec.UserID = spec.SessionID
		session.Spec.TTLSeconds = sessionTTL(spec.TimeoutSeconds)
		return nil
	})
	if err != nil {
		return err
	}
	session.Status.Phase = "PendingApproval"
	session.Status.LastActive = &now
	return s.Client.Status().Update(ctx, &session)
}

func (s *Server) updateApprovalStatus(ctx context.Context, key types.NamespacedName, state edgev1.ApprovalState, decidedBy, reason string, now metav1.Time) error {
	var approval edgev1.ApprovalRequest
	if err := s.Client.Get(ctx, key, &approval); err != nil {
		return err
	}
	if approval.Status.RequestedAt == nil {
		approval.Status.RequestedAt = &now
	}
	if approval.Status.ResumeToken == "" {
		approval.Status.ResumeToken = resumeToken(key, approval.Status.RequestedAt.Time.UTC().Format(time.RFC3339Nano))
	}
	if state == edgev1.ApprovalStatePending {
		approval.Status.State = state
		approval.Status.DecidedAt = nil
		approval.Status.DecidedBy = ""
		approval.Status.Reason = ""
		approval.Status.Conditions = upsertApprovalCondition(approval.Status.Conditions, metav1.Condition{
			Type:               "Resolved",
			Status:             metav1.ConditionFalse,
			Reason:             "Pending",
			Message:            "approval is waiting for a human decision",
			LastTransitionTime: now,
		})
	} else {
		updateApprovalDecisionStatus(&approval.Status, state, decidedBy, reason, now)
	}
	if err := s.Client.Status().Update(ctx, &approval); err != nil {
		return err
	}
	return s.updateSessionAfterDecision(ctx, approval.Namespace, approval.Spec, state, now)
}

func (s *Server) updateSessionAfterDecision(ctx context.Context, namespace string, spec edgev1.ApprovalRequestSpec, state edgev1.ApprovalState, now metav1.Time) error {
	var session edgev1.AgentSession
	if err := s.Client.Get(ctx, types.NamespacedName{Name: sessionResourceName(spec.SessionID), Namespace: namespace}, &session); err != nil {
		if apierrors.IsNotFound(err) {
			return nil
		}
		return err
	}
	updateSessionDecisionStatus(&session, state, now)
	if state == edgev1.ApprovalStatePending {
		session.Status.Phase = "PendingApproval"
	}
	return s.Client.Status().Update(ctx, &session)
}

func upsertApprovalCondition(conditions []metav1.Condition, next metav1.Condition) []metav1.Condition {
	for i := range conditions {
		if conditions[i].Type == next.Type {
			conditions[i] = next
			return conditions
		}
	}
	return append(conditions, next)
}

func approvalExpired(approval edgev1.ApprovalRequest, now time.Time) bool {
	if approval.Status.RequestedAt == nil {
		return false
	}
	deadline := approval.Status.RequestedAt.Add(time.Duration(approvalTimeout(approval.Spec.TimeoutSeconds)) * time.Second)
	return !now.Before(deadline)
}

func approvalTimeout(timeoutSeconds int32) int32 {
	if timeoutSeconds <= 0 {
		return 300
	}
	return timeoutSeconds
}

func sessionTTL(timeoutSeconds int32) int32 {
	ttl := approvalTimeout(timeoutSeconds)
	if ttl < 60 {
		return 60
	}
	return ttl
}

func sessionResourceName(sessionID string) string {
	if strings.TrimSpace(sessionID) == "" {
		return "session-unknown"
	}
	return trimName(sanitizeName(sessionID))
}

func resumeToken(name types.NamespacedName, seed string) string {
	return fmt.Sprintf("resume.%s.%s.%s", name.Namespace, name.Name, seed)
}

func updateApprovalDecisionStatus(status *edgev1.ApprovalRequestStatus, state edgev1.ApprovalState, decidedBy, reason string, now metav1.Time) {
	status.State = state
	status.DecidedAt = &now
	status.DecidedBy = decidedBy
	status.Reason = reason
	status.Conditions = upsertApprovalCondition(status.Conditions, metav1.Condition{
		Type:               "Resolved",
		Status:             approvalResolvedCondition(state),
		Reason:             string(state),
		Message:            reason,
		LastTransitionTime: now,
	})
}

func approvalResolvedCondition(state edgev1.ApprovalState) metav1.ConditionStatus {
	switch state {
	case edgev1.ApprovalStateApproved:
		return metav1.ConditionTrue
	case edgev1.ApprovalStateRejected, edgev1.ApprovalStateExpired:
		return metav1.ConditionFalse
	default:
		return metav1.ConditionUnknown
	}
}

func updateSessionDecisionStatus(session *edgev1.AgentSession, state edgev1.ApprovalState, now metav1.Time) {
	switch state {
	case edgev1.ApprovalStateApproved:
		session.Status.Phase = "Approved"
	case edgev1.ApprovalStateRejected:
		session.Status.Phase = "Rejected"
	case edgev1.ApprovalStateExpired:
		session.Status.Phase = "ApprovalExpired"
	default:
		session.Status.Phase = "PendingApproval"
	}
	session.Status.LastActive = &now
}

func (s *Server) defaultNamespace() string {
	if strings.TrimSpace(s.DefaultNamespace) == "" {
		return "default"
	}
	return s.DefaultNamespace
}

func (s *Server) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

func approvalResourceName(sessionID string, now time.Time) string {
	base := sanitizeName(sessionID)
	if base == "" {
		base = "approval"
	}
	return trimName(fmt.Sprintf("%s-%d", base, now.UnixNano()))
}

func sanitizeName(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	value = invalidNameChars.ReplaceAllString(value, "-")
	value = strings.Trim(value, "-")
	return value
}

func trimName(value string) string {
	if len(value) <= 63 {
		return value
	}
	return strings.TrimRight(value[:63], "-")
}

func statusResponse(approval *edgev1.ApprovalRequest) ApprovalStatusResponse {
	resp := ApprovalStatusResponse{
		ApprovalID:  approval.Name,
		State:       string(approval.Status.State),
		ResumeToken: approval.Status.ResumeToken,
		DecidedBy:   approval.Status.DecidedBy,
		Reason:      approval.Status.Reason,
	}
	if approval.Status.RequestedAt != nil {
		t := approval.Status.RequestedAt.Time
		resp.RequestedAt = &t
	}
	if approval.Status.DecidedAt != nil {
		t := approval.Status.DecidedAt.Time
		resp.DecidedAt = &t
	}
	return resp
}

func writeJSON(w http.ResponseWriter, statusCode int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)
	_ = json.NewEncoder(w).Encode(payload)
}

func NewScheme() *runtime.Scheme {
	scheme := runtime.NewScheme()
	_ = edgev1.AddToScheme(scheme)
	_ = corev1.AddToScheme(scheme)
	return scheme
}
