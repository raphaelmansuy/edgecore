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

type AgentAccessPolicyReconciler struct {
	client.Client
}

func (r *AgentAccessPolicyReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	var policy edgev1.AgentAccessPolicy
	if err := r.Get(ctx, req.NamespacedName, &policy); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}

	phase := "Ready"
	status := metav1.ConditionTrue
	if exists, err := r.agentRefExists(ctx, policy.Namespace, policy.Spec.AgentRef.Name); err != nil {
		return ctrl.Result{}, err
	} else if !exists {
		phase = "Pending"
		status = metav1.ConditionFalse
	}
	if err := r.markAccessPolicy(ctx, client.ObjectKeyFromObject(&policy), phase, status); err != nil {
		return ctrl.Result{}, err
	}
	if phase != "Ready" {
		return ctrl.Result{RequeueAfter: 5 * time.Second}, nil
	}
	return ctrl.Result{}, nil
}

func (r *AgentAccessPolicyReconciler) markAccessPolicy(ctx context.Context, name types.NamespacedName, phase string, status metav1.ConditionStatus) error {
	return retry.RetryOnConflict(retry.DefaultRetry, func() error {
		var latest edgev1.AgentAccessPolicy
		if err := r.Get(ctx, name, &latest); err != nil {
			return err
		}
		if latest.Status.Phase == phase && len(latest.Status.Conditions) > 0 {
			return nil
		}
		latest.Status.Phase = phase
		latest.Status.Conditions = upsertCondition(latest.Status.Conditions, metav1.Condition{
			Type:               "Validated",
			Status:             status,
			Reason:             phase,
			Message:            "access policy target resolution reconciled",
			LastTransitionTime: metav1.NewTime(time.Now().UTC()),
		})
		return r.Status().Update(ctx, &latest)
	})
}

func (r *AgentAccessPolicyReconciler) agentRefExists(ctx context.Context, namespace, name string) (bool, error) {
	if name == "" {
		return false, nil
	}
	var agent edgev1.AgentDeployment
	err := r.Get(ctx, types.NamespacedName{Namespace: namespace, Name: name}, &agent)
	if err == nil {
		return true, nil
	}
	if client.IgnoreNotFound(err) == nil {
		return false, nil
	}
	return false, err
}

func (r *AgentAccessPolicyReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&edgev1.AgentAccessPolicy{}).
		Complete(r)
}
