package controller

import (
	"context"
	"fmt"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/util/retry"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	edgev1 "github.com/edgecore-io/edgecore/api/v1"
)

type AgentExpositionBindingReconciler struct {
	client.Client
}

func (r *AgentExpositionBindingReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	var binding edgev1.AgentExpositionBinding
	if err := r.Get(ctx, req.NamespacedName, &binding); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}

	serviceName := binding.Spec.AgentRef.Name
	url := expositionURL(&binding)
	if err := r.markExpositionBinding(ctx, client.ObjectKeyFromObject(&binding), serviceName, url); err != nil {
		return ctrl.Result{}, err
	}
	return ctrl.Result{}, nil
}

func expositionURL(binding *edgev1.AgentExpositionBinding) string {
	path := binding.Spec.Endpoint.Path
	if path == "" {
		path = "/"
	}
	if binding.Spec.Endpoint.External {
		return fmt.Sprintf("https://agents.edgecore.local%s", path)
	}
	return fmt.Sprintf("http://%s.%s.svc.cluster.local:%d%s", binding.Spec.AgentRef.Name, binding.Namespace, DefaultAgentPort, path)
}

func (r *AgentExpositionBindingReconciler) markExpositionBinding(ctx context.Context, name types.NamespacedName, serviceName, url string) error {
	return retry.RetryOnConflict(retry.DefaultRetry, func() error {
		var latest edgev1.AgentExpositionBinding
		if err := r.Get(ctx, name, &latest); err != nil {
			return err
		}
		if latest.Status.URL == url && latest.Status.ResolvedService == serviceName && latest.Status.Phase == "Ready" {
			return nil
		}
		latest.Status.Phase = "Ready"
		latest.Status.URL = url
		latest.Status.ResolvedService = serviceName
		latest.Status.Conditions = upsertCondition(latest.Status.Conditions, metav1.Condition{
			Type:               "Routable",
			Status:             metav1.ConditionTrue,
			Reason:             "Reconciled",
			Message:            "binding resolved to agent service and published URL",
			LastTransitionTime: metav1.NewTime(time.Now().UTC()),
		})
		return r.Status().Update(ctx, &latest)
	})
}

func (r *AgentExpositionBindingReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&edgev1.AgentExpositionBinding{}).
		Complete(r)
}
