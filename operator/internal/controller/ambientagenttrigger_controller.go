package controller

import (
	"context"
	"fmt"
	"strings"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/util/retry"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	edgev1 "github.com/edgecore-io/edgecore/api/v1"
)

type AmbientAgentTriggerReconciler struct {
	client.Client
	Scheme *runtime.Scheme
}

func (r *AmbientAgentTriggerReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	var trigger edgev1.AmbientAgentTrigger
	if err := r.Get(ctx, req.NamespacedName, &trigger); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}

	switch trigger.Spec.TriggerType {
	case edgev1.AmbientTriggerCron:
		if err := r.reconcileCron(ctx, &trigger); err != nil {
			_ = r.markTrigger(ctx, req.NamespacedName, "Failed", err.Error())
			return ctrl.Result{}, err
		}
	case edgev1.AmbientTriggerPubSub:
		if err := r.reconcilePubSub(ctx, &trigger); err != nil {
			_ = r.markTrigger(ctx, req.NamespacedName, "Failed", err.Error())
			return ctrl.Result{}, err
		}
	default:
		err := fmt.Errorf("unsupported triggerType %q", trigger.Spec.TriggerType)
		_ = r.markTrigger(ctx, req.NamespacedName, "Failed", err.Error())
		return ctrl.Result{}, err
	}

	return ctrl.Result{}, r.markTrigger(ctx, req.NamespacedName, "Ready", "trigger reconciled")
}

func (r *AmbientAgentTriggerReconciler) reconcileCron(ctx context.Context, trigger *edgev1.AmbientAgentTrigger) error {
	route := defaultRoute(trigger.Spec.Cron.Route)
	payload := trigger.Spec.Cron.Payload
	if payload == "" {
		payload = "{}"
	}

	var cronJob batchv1.CronJob
	cronJob.Name = trigger.Name
	cronJob.Namespace = trigger.Namespace
	_, err := controllerutil.CreateOrUpdate(ctx, r.Client, &cronJob, func() error {
		labels := map[string]string{
			ManagedByLabel:        "edgecore-operator",
			"edgecore.io/trigger": trigger.Name,
			AgentNameLabel:        trigger.Spec.AgentDeploymentRef.Name,
		}
		cronJob.Labels = labels
		cronJob.Spec.Schedule = trigger.Spec.Cron.Schedule
		cronJob.Spec.ConcurrencyPolicy = batchv1.ForbidConcurrent
		cronJob.Spec.SuccessfulJobsHistoryLimit = ptrInt32(1)
		cronJob.Spec.FailedJobsHistoryLimit = ptrInt32(3)
		cronJob.Spec.JobTemplate.Spec.Template.ObjectMeta.Labels = labels
		cronJob.Spec.JobTemplate.Spec.Template.Spec.RestartPolicy = corev1.RestartPolicyOnFailure
		cronJob.Spec.JobTemplate.Spec.Template.Spec.Containers = []corev1.Container{{
			Name:  "invoke-agent",
			Image: "curlimages/curl:8.11.1",
			Args: []string{
				"-sS",
				"-X", "POST",
				fmt.Sprintf("http://%s.%s.svc.cluster.local:%d%s", trigger.Spec.AgentDeploymentRef.Name, trigger.Namespace, DefaultAgentPort, route),
				"-H", "Content-Type: application/json",
				"-d", payload,
			},
		}}
		return controllerutil.SetControllerReference(trigger, &cronJob, r.Scheme)
	})
	return err
}

func (r *AmbientAgentTriggerReconciler) reconcilePubSub(ctx context.Context, trigger *edgev1.AmbientAgentTrigger) error {
	pubsub := trigger.Spec.PubSub
	component := pubsub.ComponentName
	if component == "" {
		component = "agent-events"
	}
	route := defaultRoute(pubsub.Route)

	subscription := &unstructured.Unstructured{}
	subscription.SetAPIVersion("dapr.io/v2alpha1")
	subscription.SetKind("Subscription")
	subscription.SetName(trigger.Name)
	subscription.SetNamespace(trigger.Namespace)
	subscription.SetLabels(map[string]string{
		ManagedByLabel:        "edgecore-operator",
		"edgecore.io/trigger": trigger.Name,
		AgentNameLabel:        trigger.Spec.AgentDeploymentRef.Name,
	})
	if err := controllerutil.SetControllerReference(trigger, subscription, r.Scheme); err != nil {
		return err
	}
	subscription.Object["spec"] = map[string]any{
		"pubsubname": component,
		"topic":      pubsub.Topic,
		"routes": map[string]any{
			"default": route,
		},
	}
	return r.Patch(ctx, subscription, client.Apply, client.FieldOwner("edgecore-operator"), client.ForceOwnership)
}

func (r *AmbientAgentTriggerReconciler) markTrigger(ctx context.Context, name types.NamespacedName, phase, message string) error {
	return retry.RetryOnConflict(retry.DefaultRetry, func() error {
		var latest edgev1.AmbientAgentTrigger
		if err := r.Get(ctx, name, &latest); err != nil {
			return err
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

func (r *AmbientAgentTriggerReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&edgev1.AmbientAgentTrigger{}).
		Owns(&batchv1.CronJob{}).
		Complete(r)
}

func defaultRoute(route string) string {
	if strings.TrimSpace(route) == "" {
		return "/run"
	}
	if strings.HasPrefix(route, "/") {
		return route
	}
	return "/" + route
}

func conditionStatus(ok bool) metav1.ConditionStatus {
	if ok {
		return metav1.ConditionTrue
	}
	return metav1.ConditionFalse
}

func ptrInt32(value int32) *int32 {
	return &value
}
