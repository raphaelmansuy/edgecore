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

type DelegatedCredentialReconciler struct {
	client.Client
}

func (r *DelegatedCredentialReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	var credential edgev1.DelegatedCredential
	if err := r.Get(ctx, req.NamespacedName, &credential); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}

	now := time.Now().UTC()
	phase := edgev1.DelegatedCredentialPhaseActive
	conditionStatus := metav1.ConditionTrue
	requeue := time.Until(credential.Spec.ExpiresAt.Time)
	if !credential.Spec.ExpiresAt.Time.After(now) {
		phase = edgev1.DelegatedCredentialPhaseExpired
		conditionStatus = metav1.ConditionFalse
		requeue = 0
	}
	if err := r.markDelegatedCredential(ctx, client.ObjectKeyFromObject(&credential), phase, conditionStatus); err != nil {
		return ctrl.Result{}, err
	}
	if phase == edgev1.DelegatedCredentialPhaseActive {
		return ctrl.Result{RequeueAfter: requeue}, nil
	}
	return ctrl.Result{}, nil
}

func (r *DelegatedCredentialReconciler) markDelegatedCredential(ctx context.Context, name types.NamespacedName, phase edgev1.DelegatedCredentialPhase, conditionStatus metav1.ConditionStatus) error {
	return retry.RetryOnConflict(retry.DefaultRetry, func() error {
		var latest edgev1.DelegatedCredential
		if err := r.Get(ctx, name, &latest); err != nil {
			return err
		}
		if latest.Status.Phase == phase && len(latest.Status.Conditions) > 0 {
			return nil
		}
		now := metav1.NewTime(time.Now().UTC())
		if latest.Status.IssuedAt == nil {
			latest.Status.IssuedAt = &now
		}
		latest.Status.Phase = phase
		latest.Status.Conditions = upsertCondition(latest.Status.Conditions, metav1.Condition{
			Type:               "Valid",
			Status:             conditionStatus,
			Reason:             string(phase),
			Message:            "delegated credential lifecycle reconciled",
			LastTransitionTime: now,
		})
		return r.Status().Update(ctx, &latest)
	})
}

func (r *DelegatedCredentialReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&edgev1.DelegatedCredential{}).
		Complete(r)
}
