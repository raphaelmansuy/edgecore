package controller

import (
	"context"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/util/retry"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	edgev1 "github.com/edgecore-io/edgecore/api/v1"
)

type CLIToolRegistryReconciler struct {
	client.Client
	Scheme *runtime.Scheme
}

func (r *CLIToolRegistryReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	var registry edgev1.CLIToolRegistry
	if err := r.Get(ctx, req.NamespacedName, &registry); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}
	return ctrl.Result{}, r.markCLIToolRegistry(ctx, req.NamespacedName, "Ready", "tool registry available")
}

func (r *CLIToolRegistryReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&edgev1.CLIToolRegistry{}).
		Complete(r)
}

func (r *CLIToolRegistryReconciler) markCLIToolRegistry(ctx context.Context, name types.NamespacedName, phase, message string) error {
	return retry.RetryOnConflict(retry.DefaultRetry, func() error {
		var latest edgev1.CLIToolRegistry
		if err := r.Get(ctx, name, &latest); err != nil {
			return err
		}
		if latest.Status.Phase == phase {
			return nil
		}
		latest.Status.Phase = phase
		latest.Status.Conditions = upsertCondition(latest.Status.Conditions, metav1.Condition{
			Type:               "Ready",
			Status:             conditionStatus(phase == "Ready"),
			Reason:             phase,
			Message:            message,
			LastTransitionTime: metav1.NewTime(time.Now()),
		})
		return r.Status().Update(ctx, &latest)
	})
}
