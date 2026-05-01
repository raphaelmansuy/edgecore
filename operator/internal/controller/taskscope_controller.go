package controller

import (
	"context"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/util/retry"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	edgev1 "github.com/edgecore-io/edgecore/api/v1"
)

type TaskScopeReconciler struct {
	client.Client
}

func (r *TaskScopeReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	var scope edgev1.TaskScope
	if err := r.Get(ctx, req.NamespacedName, &scope); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}

	now := time.Now().UTC()
	phase := scope.Status.Phase
	if phase == "" {
		phase = edgev1.TaskScopePhaseActive
	}
	if phase != edgev1.TaskScopePhaseRevoked && !scope.Spec.ExpiresAt.Time.After(now) {
		phase = edgev1.TaskScopePhaseExpired
	}
	if err := r.markTaskScope(ctx, client.ObjectKeyFromObject(&scope), phase); err != nil {
		return ctrl.Result{}, err
	}
	if phase == edgev1.TaskScopePhaseActive {
		return ctrl.Result{RequeueAfter: time.Until(scope.Spec.ExpiresAt.Time)}, nil
	}
	return ctrl.Result{}, nil
}

func (r *TaskScopeReconciler) markTaskScope(ctx context.Context, name types.NamespacedName, phase edgev1.TaskScopePhase) error {
	return retry.RetryOnConflict(retry.DefaultRetry, func() error {
		var latest edgev1.TaskScope
		if err := r.Get(ctx, name, &latest); err != nil {
			return err
		}
		now := metav1.NewTime(time.Now().UTC())
		if latest.Status.TokenIssuedAt == nil {
			latest.Status.TokenIssuedAt = &now
		}
		if latest.Status.Phase == phase && len(latest.Status.Conditions) > 0 {
			return nil
		}
		latest.Status.Phase = phase
		latest.Status.Conditions = upsertCondition(latest.Status.Conditions, metav1.Condition{
			Type:               "Scoped",
			Status:             conditionStatusForScope(phase),
			Reason:             string(phase),
			Message:            "task delegation lifecycle reconciled",
			LastTransitionTime: now,
		})
		return r.Status().Update(ctx, &latest)
	})
}

func conditionStatusForScope(phase edgev1.TaskScopePhase) metav1.ConditionStatus {
	if phase == edgev1.TaskScopePhaseActive {
		return metav1.ConditionTrue
	}
	return metav1.ConditionFalse
}

func (r *TaskScopeReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&edgev1.TaskScope{}).
		Complete(r)
}
