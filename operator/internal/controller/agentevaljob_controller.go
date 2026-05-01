package controller

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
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

type AgentEvalJobReconciler struct {
	client.Client
	Scheme *runtime.Scheme
}

func (r *AgentEvalJobReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	var eval edgev1.AgentEvalJob
	if err := r.Get(ctx, req.NamespacedName, &eval); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}

	if err := r.reconcileJob(ctx, &eval); err != nil {
		_ = r.markEval(ctx, req.NamespacedName, edgev1.EvalPhaseFailed, "0.0", err.Error(), false)
		return ctrl.Result{}, err
	}

	jobName := evalJobName(&eval)
	var job batchv1.Job
	if err := r.Get(ctx, types.NamespacedName{Name: jobName, Namespace: eval.Namespace}, &job); err != nil {
		if apierrors.IsNotFound(err) {
			return ctrl.Result{RequeueAfter: 2 * time.Second}, nil
		}
		return ctrl.Result{}, err
	}

	switch {
	case isJobComplete(job.Status):
		score := "1.0"
		passed, err := passesThreshold(eval.Spec.PassThreshold, score)
		if err != nil {
			_ = r.markEval(ctx, req.NamespacedName, edgev1.EvalPhaseFailed, "0.0", err.Error(), false)
			return ctrl.Result{}, err
		}
		promoted, err := r.promoteIfNeeded(ctx, &eval, passed)
		if err != nil {
			_ = r.markEval(ctx, req.NamespacedName, edgev1.EvalPhaseFailed, "0.0", err.Error(), false)
			return ctrl.Result{}, err
		}
		phase := edgev1.EvalPhaseFailed
		message := "smoke evaluation scored below pass threshold"
		if passed {
			phase = edgev1.EvalPhasePassed
			message = "smoke evaluation passed"
		}
		return ctrl.Result{}, r.markEval(ctx, req.NamespacedName, phase, score, message, promoted)
	case isJobFailed(job.Status):
		return ctrl.Result{}, r.markEval(ctx, req.NamespacedName, edgev1.EvalPhaseFailed, "0.0", "smoke evaluation failed", false)
	default:
		return ctrl.Result{RequeueAfter: 2 * time.Second}, r.markEval(ctx, req.NamespacedName, edgev1.EvalPhaseRunning, "", "smoke evaluation running", false)
	}
}

func (r *AgentEvalJobReconciler) reconcileJob(ctx context.Context, eval *edgev1.AgentEvalJob) error {
	var job batchv1.Job
	job.Name = evalJobName(eval)
	job.Namespace = eval.Namespace

	if err := r.Get(ctx, types.NamespacedName{Name: job.Name, Namespace: job.Namespace}, &job); err == nil {
		return nil
	} else if !apierrors.IsNotFound(err) {
		return err
	}

	labels := map[string]string{
		ManagedByLabel:              "edgecore-operator",
		"edgecore.io/eval-job":      eval.Name,
		"edgecore.io/agent-target":  eval.Spec.AgentDeploymentRef.Name,
		"app.kubernetes.io/name":    job.Name,
		"app.kubernetes.io/part-of": "edgecore-evals",
	}
	script, timeoutSeconds := buildEvalScript(eval)
	job.Labels = labels
	job.Spec.BackoffLimit = ptrInt32(0)
	job.Spec.Template.ObjectMeta.Labels = labels
	job.Spec.Template.Spec.RestartPolicy = corev1.RestartPolicyNever
	job.Spec.Template.Spec.Containers = []corev1.Container{{
		Name:    "smoke-eval",
		Image:   "curlimages/curl:8.11.1",
		Command: []string{"sh", "-ceu"},
		Args:    []string{script},
		Env: []corev1.EnvVar{
			{Name: "TARGET_URL", Value: evalTargetURL(eval)},
			{Name: "EXPECTED_STATUS", Value: strconv.FormatInt(int64(expectedStatusCode(eval)), 10)},
			{Name: "EXPECTED_BODY_CONTAINS", Value: eval.Spec.SmokeTest.ExpectedBodyContains},
			{Name: "TIMEOUT_SECONDS", Value: strconv.FormatInt(int64(timeoutSeconds), 10)},
		},
	}}
	if err := controllerutil.SetControllerReference(eval, &job, r.Scheme); err != nil {
		return err
	}
	return r.Create(ctx, &job)
}

func (r *AgentEvalJobReconciler) promoteIfNeeded(ctx context.Context, eval *edgev1.AgentEvalJob, passed bool) (bool, error) {
	if !passed || !eval.Spec.PromoteOnPass || strings.TrimSpace(eval.Spec.PromotionNamespace) == "" {
		return false, nil
	}

	var source edgev1.AgentDeployment
	if err := r.Get(ctx, types.NamespacedName{Name: eval.Spec.AgentDeploymentRef.Name, Namespace: eval.Namespace}, &source); err != nil {
		return false, err
	}

	var promoted edgev1.AgentDeployment
	promoted.Name = source.Name
	promoted.Namespace = eval.Spec.PromotionNamespace
	_, err := controllerutil.CreateOrUpdate(ctx, r.Client, &promoted, func() error {
		// Cross-namespace owner references are invalid, so promotion copies the
		// desired workload shape and leaves traceability via labels/annotations.
		promoted.Labels = copyStringMap(source.Labels)
		if promoted.Labels == nil {
			promoted.Labels = map[string]string{}
		}
		promoted.Labels["edgecore.io/promoted-from-namespace"] = source.Namespace
		promoted.Labels["edgecore.io/promoted-by-eval"] = eval.Name
		promoted.Spec = source.Spec
		return nil
	})
	return err == nil, err
}

func (r *AgentEvalJobReconciler) markEval(ctx context.Context, name types.NamespacedName, phase edgev1.EvalPhase, score, message string, promoted bool) error {
	return retry.RetryOnConflict(retry.DefaultRetry, func() error {
		var latest edgev1.AgentEvalJob
		if err := r.Get(ctx, name, &latest); err != nil {
			return err
		}
		if isEvalStatusCurrent(latest.Status, phase, score, message, promoted) {
			return nil
		}
		latest.Status.Phase = phase
		latest.Status.Score = score
		latest.Status.Message = message
		latest.Status.ObservedJobName = evalJobName(&latest)
		latest.Status.Promoted = promoted
		latest.Status.Conditions = upsertCondition(latest.Status.Conditions, metav1.Condition{
			Type:               "Completed",
			Status:             evalConditionStatus(phase),
			Reason:             string(phase),
			Message:            message,
			LastTransitionTime: metav1.NewTime(time.Now()),
		})
		return r.Status().Update(ctx, &latest)
	})
}

func (r *AgentEvalJobReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&edgev1.AgentEvalJob{}).
		Owns(&batchv1.Job{}).
		Complete(r)
}

func buildEvalScript(eval *edgev1.AgentEvalJob) (string, int32) {
	timeoutSeconds := timeoutSeconds(eval)
	// Binary smoke checks are intentionally the first slice:
	//
	//   AgentEvalJob -> Job -> curl agent endpoint -> score 0/1 -> CR status
	//
	// That keeps the promotion contract real on day one while leaving room for
	// Braintrust/Phoenix/PromptFoo adapters behind the same CRD later.
	return `
status="$(curl -sS -o /tmp/edgecore-response -w '%{http_code}' --max-time "${TIMEOUT_SECONDS}" "${TARGET_URL}")"
if [ "${status}" != "${EXPECTED_STATUS}" ]; then
  echo "edgecore-score=0.0"
  cat /tmp/edgecore-response || true
  exit 1
fi
if [ -n "${EXPECTED_BODY_CONTAINS}" ] && ! grep -Fq -- "${EXPECTED_BODY_CONTAINS}" /tmp/edgecore-response; then
  echo "edgecore-score=0.0"
  cat /tmp/edgecore-response || true
  exit 1
fi
echo "edgecore-score=1.0"
`, timeoutSeconds
}

func evalJobName(eval *edgev1.AgentEvalJob) string {
	return eval.Name
}

func evalTargetURL(eval *edgev1.AgentEvalJob) string {
	path := eval.Spec.SmokeTest.Path
	if strings.TrimSpace(path) == "" {
		path = "/health"
	}
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	return fmt.Sprintf("http://%s.%s.svc.cluster.local:%d%s", eval.Spec.AgentDeploymentRef.Name, eval.Namespace, DefaultAgentPort, path)
}

func expectedStatusCode(eval *edgev1.AgentEvalJob) int32 {
	if eval.Spec.SmokeTest.ExpectedStatusCode == 0 {
		return 200
	}
	return eval.Spec.SmokeTest.ExpectedStatusCode
}

func timeoutSeconds(eval *edgev1.AgentEvalJob) int32 {
	if eval.Spec.SmokeTest.TimeoutSeconds <= 0 {
		return 15
	}
	return eval.Spec.SmokeTest.TimeoutSeconds
}

func passesThreshold(rawThreshold, rawScore string) (bool, error) {
	threshold := 1.0
	if strings.TrimSpace(rawThreshold) != "" {
		value, err := strconv.ParseFloat(rawThreshold, 64)
		if err != nil {
			return false, fmt.Errorf("invalid passThreshold %q: %w", rawThreshold, err)
		}
		threshold = value
	}
	score, err := strconv.ParseFloat(rawScore, 64)
	if err != nil {
		return false, fmt.Errorf("invalid score %q: %w", rawScore, err)
	}
	return score >= threshold, nil
}

func isJobComplete(status batchv1.JobStatus) bool {
	for _, condition := range status.Conditions {
		if condition.Type == batchv1.JobComplete && condition.Status == corev1.ConditionTrue {
			return true
		}
	}
	return false
}

func isJobFailed(status batchv1.JobStatus) bool {
	for _, condition := range status.Conditions {
		if condition.Type == batchv1.JobFailed && condition.Status == corev1.ConditionTrue {
			return true
		}
	}
	return false
}

func evalConditionStatus(phase edgev1.EvalPhase) metav1.ConditionStatus {
	switch phase {
	case edgev1.EvalPhasePassed:
		return metav1.ConditionTrue
	case edgev1.EvalPhaseFailed:
		return metav1.ConditionFalse
	default:
		return metav1.ConditionUnknown
	}
}

func isEvalStatusCurrent(status edgev1.AgentEvalJobStatus, phase edgev1.EvalPhase, score, message string, promoted bool) bool {
	return status.Phase == phase &&
		status.Score == score &&
		status.Message == message &&
		status.Promoted == promoted &&
		status.ObservedJobName != ""
}

func copyStringMap(in map[string]string) map[string]string {
	if in == nil {
		return nil
	}
	out := make(map[string]string, len(in))
	for key, value := range in {
		out[key] = value
	}
	return out
}
