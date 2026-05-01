package controller

import (
	"context"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/util/retry"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	edgev1 "github.com/edgecore-io/edgecore/api/v1"
)

type AgentBindingReconciler struct {
	client.Client
}

func (r *AgentBindingReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	var binding edgev1.AgentBinding
	if err := r.Get(ctx, req.NamespacedName, &binding); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}

	sourceReady, err := r.resolveDeployment(ctx, binding.Namespace, binding.Spec.Source.AgentRef.Name)
	if err != nil {
		return ctrl.Result{}, err
	}
	targetReady, err := r.resolveDeployment(ctx, binding.Namespace, binding.Spec.Target.AgentRef.Name)
	if err != nil {
		return ctrl.Result{}, err
	}
	phase := "Ready"
	status := metav1.ConditionTrue
	if !sourceReady || !targetReady {
		phase = "Pending"
		status = metav1.ConditionFalse
	}
	if err := r.markAgentBinding(ctx, client.ObjectKeyFromObject(&binding), phase, status); err != nil {
		return ctrl.Result{}, err
	}
	return ctrl.Result{}, nil
}

func (r *AgentBindingReconciler) resolveDeployment(ctx context.Context, namespace, name string) (bool, error) {
	var agent edgev1.AgentDeployment
	if err := r.Get(ctx, types.NamespacedName{Namespace: namespace, Name: name}, &agent); err != nil {
		if apierrors.IsNotFound(err) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

func (r *AgentBindingReconciler) markAgentBinding(ctx context.Context, name types.NamespacedName, phase string, status metav1.ConditionStatus) error {
	return retry.RetryOnConflict(retry.DefaultRetry, func() error {
		var latest edgev1.AgentBinding
		if err := r.Get(ctx, name, &latest); err != nil {
			return err
		}
		if latest.Status.Phase == phase && len(latest.Status.Conditions) > 0 {
			return nil
		}
		latest.Status.Phase = phase
		latest.Status.Conditions = upsertCondition(latest.Status.Conditions, metav1.Condition{
			Type:               "Resolved",
			Status:             status,
			Reason:             phase,
			Message:            "dependency binding target resolution reconciled",
			LastTransitionTime: metav1.NewTime(time.Now().UTC()),
		})
		return r.Status().Update(ctx, &latest)
	})
}

func (r *AgentBindingReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&edgev1.AgentBinding{}).
		Complete(r)
}
