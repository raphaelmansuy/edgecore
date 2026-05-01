package controller

import (
	"context"
	"fmt"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/util/retry"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	edgev1 "github.com/edgecore-io/edgecore/api/v1"
)

type ApprovalRequestReconciler struct {
	client.Client
	Scheme *runtime.Scheme
}

func (r *ApprovalRequestReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	var approval edgev1.ApprovalRequest
	if err := r.Get(ctx, req.NamespacedName, &approval); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}

	if approval.Status.State == "" {
		if err := r.markApprovalPending(ctx, req.NamespacedName); err != nil {
			return ctrl.Result{}, err
		}
		return ctrl.Result{RequeueAfter: approvalRemaining(approval)}, nil
	}

	if approval.Status.State != edgev1.ApprovalStatePending {
		return ctrl.Result{}, nil
	}

	if !approvalExpired(approval, time.Now()) {
		return ctrl.Result{RequeueAfter: approvalRemaining(approval)}, nil
	}

	if err := r.markApprovalExpired(ctx, req.NamespacedName); err != nil {
		return ctrl.Result{}, err
	}
	return ctrl.Result{}, nil
}

func (r *ApprovalRequestReconciler) markApprovalPending(ctx context.Context, name types.NamespacedName) error {
	now := metav1.NewTime(time.Now())
	return retry.RetryOnConflict(retry.DefaultRetry, func() error {
		var latest edgev1.ApprovalRequest
		if err := r.Get(ctx, name, &latest); err != nil {
			return err
		}
		if latest.Status.State != "" {
			return nil
		}
		latest.Status.State = edgev1.ApprovalStatePending
		latest.Status.RequestedAt = &now
		latest.Status.ResumeToken = resumeToken(name, string(now.Time.UTC().Format(time.RFC3339Nano)))
		latest.Status.Conditions = upsertCondition(latest.Status.Conditions, metav1.Condition{
			Type:               "Resolved",
			Status:             metav1.ConditionFalse,
			Reason:             "Pending",
			Message:            "approval is waiting for a human decision",
			LastTransitionTime: now,
		})
		if err := r.Status().Update(ctx, &latest); err != nil {
			return err
		}
		return r.updateSessionPhase(ctx, latest.Namespace, latest.Spec, "PendingApproval")
	})
}

func (r *ApprovalRequestReconciler) markApprovalExpired(ctx context.Context, name types.NamespacedName) error {
	now := metav1.NewTime(time.Now())
	return retry.RetryOnConflict(retry.DefaultRetry, func() error {
		var latest edgev1.ApprovalRequest
		if err := r.Get(ctx, name, &latest); err != nil {
			return err
		}
		if latest.Status.State != edgev1.ApprovalStatePending {
			return nil
		}
		latest.Status.State = edgev1.ApprovalStateExpired
		latest.Status.DecidedAt = &now
		latest.Status.DecidedBy = "edgecore-timeout-controller"
		latest.Status.Reason = "approval request expired before a human decision was recorded"
		latest.Status.Conditions = upsertCondition(latest.Status.Conditions, metav1.Condition{
			Type:               "Resolved",
			Status:             metav1.ConditionFalse,
			Reason:             "Expired",
			Message:            latest.Status.Reason,
			LastTransitionTime: now,
		})
		if err := r.Status().Update(ctx, &latest); err != nil {
			return err
		}
		return r.updateSessionPhase(ctx, latest.Namespace, latest.Spec, "ApprovalExpired")
	})
}

func (r *ApprovalRequestReconciler) updateSessionPhase(ctx context.Context, namespace string, spec edgev1.ApprovalRequestSpec, phase string) error {
	sessionName := sessionResourceName(spec.SessionID)
	return retry.RetryOnConflict(retry.DefaultRetry, func() error {
		var session edgev1.AgentSession
		err := r.Get(ctx, types.NamespacedName{Name: sessionName, Namespace: namespace}, &session)
		if err != nil {
			if apierrors.IsNotFound(err) {
				return nil
			}
			return err
		}
		now := metav1.NewTime(time.Now())
		session.Status.Phase = phase
		session.Status.LastActive = &now
		return r.Status().Update(ctx, &session)
	})
}

func (r *ApprovalRequestReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&edgev1.ApprovalRequest{}).
		Complete(r)
}

func approvalExpired(approval edgev1.ApprovalRequest, now time.Time) bool {
	if approval.Status.RequestedAt == nil {
		return false
	}
	return !now.Before(approval.Status.RequestedAt.Add(time.Duration(approvalTimeout(approval.Spec.TimeoutSeconds)) * time.Second))
}

func approvalRemaining(approval edgev1.ApprovalRequest) time.Duration {
	if approval.Status.RequestedAt == nil {
		return 1 * time.Second
	}
	deadline := approval.Status.RequestedAt.Add(time.Duration(approvalTimeout(approval.Spec.TimeoutSeconds)) * time.Second)
	remaining := time.Until(deadline)
	if remaining <= 0 {
		return 0
	}
	return remaining
}

func approvalTimeout(timeoutSeconds int32) int32 {
	if timeoutSeconds <= 0 {
		return 300
	}
	return timeoutSeconds
}

func resumeToken(name types.NamespacedName, seed string) string {
	// The token is opaque to agents. A deterministic string is enough for the
	// local vertical slice because the audit trail lives in the ApprovalRequest.
	return fmt.Sprintf("resume.%s.%s.%s", name.Namespace, name.Name, seed)
}

func sessionResourceName(sessionID string) string {
	if sessionID == "" {
		return "session-unknown"
	}
	return sessionID
}

func approvalResolvedStatus(state edgev1.ApprovalState) metav1.ConditionStatus {
	switch state {
	case edgev1.ApprovalStateApproved:
		return metav1.ConditionTrue
	case edgev1.ApprovalStateRejected, edgev1.ApprovalStateExpired:
		return metav1.ConditionFalse
	default:
		return metav1.ConditionUnknown
	}
}

func decisionPhase(state edgev1.ApprovalState) string {
	switch state {
	case edgev1.ApprovalStateApproved:
		return "Approved"
	case edgev1.ApprovalStateRejected:
		return "Rejected"
	case edgev1.ApprovalStateExpired:
		return "ApprovalExpired"
	default:
		return "PendingApproval"
	}
}

func updateApprovalDecisionStatus(status *edgev1.ApprovalRequestStatus, state edgev1.ApprovalState, decidedBy, reason string, now metav1.Time) {
	status.State = state
	status.DecidedAt = &now
	status.DecidedBy = decidedBy
	status.Reason = reason
	status.Conditions = upsertCondition(status.Conditions, metav1.Condition{
		Type:               "Resolved",
		Status:             approvalResolvedStatus(state),
		Reason:             string(state),
		Message:            reason,
		LastTransitionTime: now,
	})
}

func updateSessionDecisionStatus(session *edgev1.AgentSession, state edgev1.ApprovalState, now metav1.Time) {
	session.Status.Phase = decisionPhase(state)
	session.Status.LastActive = &now
}

func ensureSessionStatus(session *edgev1.AgentSession, spec edgev1.ApprovalRequestSpec) {
	if session.Spec.AgentDeploymentRef.Name == "" {
		session.Spec.AgentDeploymentRef = spec.AgentDeploymentRef
	}
	if session.Spec.UserID == "" {
		session.Spec.UserID = spec.SessionID
	}
	if session.Spec.TTLSeconds == 0 {
		session.Spec.TTLSeconds = sessionTTL(spec.TimeoutSeconds)
	}
}

func sessionTTL(timeoutSeconds int32) int32 {
	ttl := approvalTimeout(timeoutSeconds)
	if ttl < 60 {
		return 60
	}
	return ttl
}

func (r *ApprovalRequestReconciler) recordApprovalDecision(ctx context.Context, name types.NamespacedName, state edgev1.ApprovalState, decidedBy, reason string) error {
	now := metav1.NewTime(time.Now())
	return retry.RetryOnConflict(retry.DefaultRetry, func() error {
		var approval edgev1.ApprovalRequest
		if err := r.Get(ctx, name, &approval); err != nil {
			return err
		}
		if approval.Status.State != edgev1.ApprovalStatePending {
			return nil
		}
		updateApprovalDecisionStatus(&approval.Status, state, decidedBy, reason, now)
		if err := r.Status().Update(ctx, &approval); err != nil {
			return err
		}
		return r.recordSessionDecision(ctx, approval.Namespace, approval.Spec, state, now)
	})
}

func (r *ApprovalRequestReconciler) recordSessionDecision(ctx context.Context, namespace string, spec edgev1.ApprovalRequestSpec, state edgev1.ApprovalState, now metav1.Time) error {
	sessionName := sessionResourceName(spec.SessionID)
	return retry.RetryOnConflict(retry.DefaultRetry, func() error {
		var session edgev1.AgentSession
		err := r.Get(ctx, types.NamespacedName{Name: sessionName, Namespace: namespace}, &session)
		if err != nil {
			if apierrors.IsNotFound(err) {
				return nil
			}
			return err
		}
		updateSessionDecisionStatus(&session, state, now)
		return r.Status().Update(ctx, &session)
	})
}

func createOrUpdateSessionForApproval(ctx context.Context, c client.Client, namespace string, spec edgev1.ApprovalRequestSpec) error {
	var session edgev1.AgentSession
	session.Name = sessionResourceName(spec.SessionID)
	session.Namespace = namespace
	_, err := controllerutil.CreateOrUpdate(ctx, c, &session, func() error {
		ensureSessionStatus(&session, spec)
		return nil
	})
	return err
}
