package controller

import (
	"context"
	"fmt"
	"strconv"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/intstr"
	"k8s.io/client-go/util/retry"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	"sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	edgev1 "github.com/edgecore-io/edgecore/api/v1"
)

const (
	ManagedByLabel       = "edgecore.io/managed-by"
	AgentNameLabel       = "edgecore.io/agent"
	FrameworkLabel       = "edgecore.io/framework"
	DefaultOTelEndpoint  = "http://otel-collector.edgecore-system.svc.cluster.local:4317"
	DefaultLiteLLMURL    = "http://litellm-proxy.edgecore-system.svc.cluster.local:4000"
	DefaultTESURL        = "http://token-exchange-service.edgecore-system.svc.cluster.local"
	DefaultCompressorURL = "http://context-compressor.edgecore-system.svc.cluster.local"
	DefaultHITLURL       = "http://hitl.edgecore-system.svc.cluster.local"
	DefaultAgentPort     = 8080
)

type AgentDeploymentReconciler struct {
	client.Client
	Scheme *runtime.Scheme
}

func (r *AgentDeploymentReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	logger := log.FromContext(ctx)

	var agent edgev1.AgentDeployment
	if err := r.Get(ctx, req.NamespacedName, &agent); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}

	var current appsv1.Deployment
	current.Name = agent.Name
	current.Namespace = agent.Namespace
	var result controllerutil.OperationResult
	err := retry.RetryOnConflict(retry.DefaultRetry, func() error {
		var updateErr error
		result, updateErr = controllerutil.CreateOrUpdate(ctx, r.Client, &current, func() error {
			desired := BuildDeployment(&agent)
			current.Labels = desired.Labels
			current.Spec.Replicas = desiredReplicaPointer(&current, desired, agent.Spec.Scaling)
			current.Spec.Selector = desired.Spec.Selector
			current.Spec.Template = desired.Spec.Template
			return controllerutil.SetControllerReference(&agent, &current, r.Scheme)
		})
		return updateErr
	})
	if err != nil {
		_ = r.markFailed(ctx, req.NamespacedName, err)
		return ctrl.Result{}, err
	}
	if result != controllerutil.OperationResultNone {
		logger.Info("reconciled agent deployment", "agent", agent.Name, "operation", result)
	}
	if err := r.reconcileService(ctx, &agent); err != nil {
		_ = r.markFailed(ctx, req.NamespacedName, err)
		return ctrl.Result{}, err
	}
	if err := r.reconcileWorkspace(ctx, &agent); err != nil {
		_ = r.markFailed(ctx, req.NamespacedName, err)
		return ctrl.Result{}, err
	}
	if err := r.reconcileHTTPScaledObject(ctx, &agent); err != nil {
		_ = r.markFailed(ctx, req.NamespacedName, err)
		return ctrl.Result{}, err
	}

	var observed appsv1.Deployment
	readyReplicas := current.Status.ReadyReplicas
	if err := r.Get(ctx, types.NamespacedName{Name: agent.Name, Namespace: agent.Namespace}, &observed); err == nil {
		readyReplicas = observed.Status.ReadyReplicas
	}

	if err := r.markRunning(ctx, req.NamespacedName, readyReplicas); err != nil && !errors.IsNotFound(err) {
		return ctrl.Result{}, err
	}
	if err := r.syncHealthStatus(ctx, req.NamespacedName, readyReplicas); err != nil && !errors.IsNotFound(err) {
		return ctrl.Result{}, err
	}
	return ctrl.Result{}, nil
}

func (r *AgentDeploymentReconciler) markRunning(ctx context.Context, name types.NamespacedName, readyReplicas int32) error {
	return retry.RetryOnConflict(retry.DefaultRetry, func() error {
		var latest edgev1.AgentDeployment
		if err := r.Get(ctx, name, &latest); err != nil {
			return err
		}
		if isRunningAndReady(latest.Status, readyReplicas) {
			return nil
		}
		latest.Status.Phase = edgev1.AgentPhaseRunning
		latest.Status.ReadyReplicas = readyReplicas
		latest.Status.Conditions = upsertCondition(latest.Status.Conditions, metav1.Condition{
			Type:               "DeploymentReady",
			Status:             metav1.ConditionTrue,
			Reason:             "Reconciled",
			Message:            "Kubernetes Deployment matches AgentDeployment spec",
			LastTransitionTime: metav1.NewTime(time.Now()),
		})
		return r.Status().Update(ctx, &latest)
	})
}

func (r *AgentDeploymentReconciler) markFailed(ctx context.Context, name types.NamespacedName, cause error) error {
	return retry.RetryOnConflict(retry.DefaultRetry, func() error {
		var latest edgev1.AgentDeployment
		if err := r.Get(ctx, name, &latest); err != nil {
			return err
		}
		latest.Status.Phase = edgev1.AgentPhaseFailed
		latest.Status.HealthScore = 0
		latest.Status.HealthReason = cause.Error()
		latest.Status.Conditions = upsertCondition(latest.Status.Conditions, metav1.Condition{
			Type:               "DeploymentReady",
			Status:             metav1.ConditionFalse,
			Reason:             "ReconcileError",
			Message:            cause.Error(),
			LastTransitionTime: metav1.NewTime(time.Now()),
		})
		return r.Status().Update(ctx, &latest)
	})
}

func (r *AgentDeploymentReconciler) syncHealthStatus(ctx context.Context, name types.NamespacedName, readyReplicas int32) error {
	return retry.RetryOnConflict(retry.DefaultRetry, func() error {
		var latest edgev1.AgentDeployment
		if err := r.Get(ctx, name, &latest); err != nil {
			return err
		}
		score, reason, err := r.deriveHealth(ctx, &latest, readyReplicas)
		if err != nil {
			return err
		}
		if latest.Status.HealthScore == score && latest.Status.HealthReason == reason {
			return nil
		}
		latest.Status.HealthScore = score
		latest.Status.HealthReason = reason
		return r.Status().Update(ctx, &latest)
	})
}

func (r *AgentDeploymentReconciler) deriveHealth(ctx context.Context, agent *edgev1.AgentDeployment, readyReplicas int32) (float64, string, error) {
	var evals edgev1.AgentEvalJobList
	if err := r.List(ctx, &evals, client.InNamespace(agent.Namespace)); err != nil {
		return 0, "", err
	}
	evalScore := 0.5
	for i := range evals.Items {
		item := &evals.Items[i]
		if item.Spec.AgentDeploymentRef.Name != agent.Name {
			continue
		}
		if parsed, err := strconv.ParseFloat(item.Status.Score, 64); err == nil {
			evalScore = parsed
		}
	}
	reliability := 0.0
	if readyReplicas > 0 {
		reliability = 1.0
	}
	score := (evalScore * 0.40) + (reliability * 0.30) + 0.20 + 0.10
	if score > 1 {
		score = 1
	}
	return score, fmt.Sprintf("eval_score=%.2f, ready_replicas=%d", evalScore, readyReplicas), nil
}

func (r *AgentDeploymentReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&edgev1.AgentDeployment{}).
		Owns(&appsv1.Deployment{}).
		Owns(&corev1.Service{}).
		Owns(&edgev1.AgentWorkspace{}).
		Watches(&edgev1.AgentEvalJob{}, handler.EnqueueRequestsFromMapFunc(func(ctx context.Context, obj client.Object) []reconcile.Request {
			job, ok := obj.(*edgev1.AgentEvalJob)
			if !ok {
				return nil
			}
			return []reconcile.Request{{NamespacedName: types.NamespacedName{
				Namespace: job.Namespace,
				Name:      job.Spec.AgentDeploymentRef.Name,
			}}}
		})).
		Complete(r)
}

func BuildDeployment(agent *edgev1.AgentDeployment) *appsv1.Deployment {
	runtime := defaultRuntime(agent.Spec.Compute.Runtime)
	runtimeClass := runtimeClassName(runtime)
	replicas := defaultReplicas(agent.Spec.Scaling)
	framework := defaultFramework(agent.Spec.Framework)
	labels := agentLabels(agent.Name, framework)
	runtimeLabel := string(runtime)

	deployment := &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{
			Name:      agent.Name,
			Namespace: agent.Namespace,
			Labels:    labels,
		},
		Spec: appsv1.DeploymentSpec{
			Replicas: &replicas,
			Selector: &metav1.LabelSelector{MatchLabels: labels},
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{
					Labels: labels,
					Annotations: map[string]string{
						// These annotations are inert until Dapr/Istio are installed in
						// later phases. Keeping them here makes Phase 1 pods compatible
						// with the final contract without changing agent images.
						"dapr.io/enabled":           "true",
						"dapr.io/app-id":            agent.Name,
						"dapr.io/app-port":          fmt.Sprintf("%d", DefaultAgentPort),
						"sidecar.istio.io/inject":   "true",
						"edgecore.io/contract":      "agent-container-v1",
						"edgecore.io/runtime-class": runtimeLabel,
					},
				},
				Spec: corev1.PodSpec{
					RuntimeClassName:              runtimeClass,
					RestartPolicy:                 corev1.RestartPolicyAlways,
					DNSPolicy:                     corev1.DNSClusterFirst,
					SchedulerName:                 corev1.DefaultSchedulerName,
					SecurityContext:               &corev1.PodSecurityContext{},
					TerminationGracePeriodSeconds: ptrInt64(30),
					Containers: []corev1.Container{{
						Name:            "agent",
						Image:           agent.Spec.Image,
						ImagePullPolicy: corev1.PullIfNotPresent,
						Ports: []corev1.ContainerPort{{
							Name:          "http",
							ContainerPort: DefaultAgentPort,
							Protocol:      corev1.ProtocolTCP,
						}},
						Env:                      append(platformEnv(agent), agent.Spec.Env...),
						Resources:                resources(agent.Spec.Compute.CPU, agent.Spec.Compute.Memory),
						TerminationMessagePath:   corev1.TerminationMessagePathDefault,
						TerminationMessagePolicy: corev1.TerminationMessageReadFile,
						LivenessProbe: &corev1.Probe{
							ProbeHandler: corev1.ProbeHandler{HTTPGet: &corev1.HTTPGetAction{
								Path:   "/health/live",
								Port:   intstr.FromInt(DefaultAgentPort),
								Scheme: corev1.URISchemeHTTP,
							}},
							InitialDelaySeconds: 15,
							PeriodSeconds:       20,
							TimeoutSeconds:      1,
							SuccessThreshold:    1,
							FailureThreshold:    3,
						},
						ReadinessProbe: &corev1.Probe{
							ProbeHandler: corev1.ProbeHandler{HTTPGet: &corev1.HTTPGetAction{
								Path:   "/health/ready",
								Port:   intstr.FromInt(DefaultAgentPort),
								Scheme: corev1.URISchemeHTTP,
							}},
							InitialDelaySeconds: 5,
							PeriodSeconds:       10,
							TimeoutSeconds:      1,
							SuccessThreshold:    1,
							FailureThreshold:    3,
						},
					}},
				},
			},
		},
	}
	if workspaceEnabled(agent.Spec.Workspace) {
		deployment.Spec.Template.Spec.Volumes = append(deployment.Spec.Template.Spec.Volumes, corev1.Volume{
			Name: "workspace",
			VolumeSource: corev1.VolumeSource{
				PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{
					ClaimName: workspacePVCName(agent.Name),
					ReadOnly:  agent.Spec.Workspace.ReadOnly,
				},
			},
		})
		deployment.Spec.Template.Spec.Containers[0].VolumeMounts = append(
			deployment.Spec.Template.Spec.Containers[0].VolumeMounts,
			corev1.VolumeMount{
				Name:      "workspace",
				MountPath: "/workspace",
				ReadOnly:  agent.Spec.Workspace.ReadOnly,
			},
		)
	}
	return deployment
}

func defaultRuntime(runtime edgev1.RuntimeClass) edgev1.RuntimeClass {
	if runtime == "" {
		return edgev1.RuntimeKataFirecracker
	}
	return runtime
}

func runtimeClassName(runtime edgev1.RuntimeClass) *string {
	// The default OCI runtime is selected by leaving runtimeClassName unset.
	// Creating a synthetic RuntimeClass named "runc" is not portable: OrbStack
	// and many managed clusters do not expose a RuntimeHandler called "runc".
	if runtime == edgev1.RuntimeRunc {
		return nil
	}
	name := string(runtime)
	return &name
}

func defaultFramework(framework string) string {
	if framework == "" {
		return "custom"
	}
	return framework
}

func defaultReplicas(scaling edgev1.ScalingSpec) int32 {
	// Scale-to-zero is only safe once the KEDA HTTP add-on is present. Returning
	// minReplicas here keeps the Deployment honest about the desired idle state
	// instead of leaving a stray warm replica behind forever.
	if httpScaleEnabled(scaling) {
		return scaling.MinReplicas
	}
	if scaling.MinReplicas > 0 {
		return scaling.MinReplicas
	}
	return 1
}

func desiredReplicaPointer(current *appsv1.Deployment, desired *appsv1.Deployment, scaling edgev1.ScalingSpec) *int32 {
	if !httpScaleEnabled(scaling) {
		return desired.Spec.Replicas
	}
	// Once KEDA owns the scale target, the operator must stop fighting the HPA.
	// We seed the initial replica count on create, then preserve whatever the
	// autoscaler last decided on subsequent reconciles.
	if current.CreationTimestamp.IsZero() || current.Spec.Replicas == nil {
		return desired.Spec.Replicas
	}
	return current.Spec.Replicas
}

func agentLabels(name, framework string) map[string]string {
	return map[string]string{
		"app.kubernetes.io/name":       name,
		"app.kubernetes.io/component":  "agent",
		"app.kubernetes.io/managed-by": "edgecore-operator",
		ManagedByLabel:                 "edgecore-operator",
		AgentNameLabel:                 name,
		FrameworkLabel:                 framework,
	}
}

func (r *AgentDeploymentReconciler) reconcileService(ctx context.Context, agent *edgev1.AgentDeployment) error {
	var service corev1.Service
	service.Name = agent.Name
	service.Namespace = agent.Namespace
	_, err := controllerutil.CreateOrUpdate(ctx, r.Client, &service, func() error {
		labels := agentLabels(agent.Name, defaultFramework(agent.Spec.Framework))
		service.Labels = labels
		service.Spec.Type = corev1.ServiceTypeClusterIP
		service.Spec.Selector = labels
		service.Spec.Ports = []corev1.ServicePort{{
			Name:       "http",
			Port:       DefaultAgentPort,
			TargetPort: intstr.FromInt(DefaultAgentPort),
			Protocol:   corev1.ProtocolTCP,
		}}
		return controllerutil.SetControllerReference(agent, &service, r.Scheme)
	})
	return err
}

func (r *AgentDeploymentReconciler) reconcileWorkspace(ctx context.Context, agent *edgev1.AgentDeployment) error {
	if !workspaceEnabled(agent.Spec.Workspace) {
		resource := &edgev1.AgentWorkspace{}
		resource.Name = agent.Name
		resource.Namespace = agent.Namespace
		err := r.Delete(ctx, resource)
		if errors.IsNotFound(err) {
			return nil
		}
		return err
	}

	var workspace edgev1.AgentWorkspace
	workspace.Name = agent.Name
	workspace.Namespace = agent.Namespace
	_, err := controllerutil.CreateOrUpdate(ctx, r.Client, &workspace, func() error {
		desired := buildAgentWorkspace(agent)
		workspace.Labels = desired.Labels
		workspace.Spec = desired.Spec
		return controllerutil.SetControllerReference(agent, &workspace, r.Scheme)
	})
	return err
}

func (r *AgentDeploymentReconciler) reconcileHTTPScaledObject(ctx context.Context, agent *edgev1.AgentDeployment) error {
	if !httpScaleEnabled(agent.Spec.Scaling) {
		resource := buildHTTPScaledObject(agent)
		err := r.Delete(ctx, resource)
		if errors.IsNotFound(err) {
			return nil
		}
		return err
	}

	// The KEDA HTTP add-on uses an HTTPScaledObject CRD, not a native Service
	// annotation. Building the child resource here keeps scale-to-zero policy in
	// one place: AgentDeployment remains the single source of truth.
	resource := buildHTTPScaledObject(agent)
	if err := controllerutil.SetControllerReference(agent, resource, r.Scheme); err != nil {
		return err
	}
	return r.Patch(ctx, resource, client.Apply, client.FieldOwner("edgecore-operator"), client.ForceOwnership)
}

func buildHTTPScaledObject(agent *edgev1.AgentDeployment) *unstructured.Unstructured {
	scaling := agent.Spec.Scaling
	maxReplicas := scaling.MaxReplicas
	if maxReplicas == 0 {
		maxReplicas = 1
	}

	resource := &unstructured.Unstructured{}
	resource.SetGroupVersionKind(schema.GroupVersionKind{
		Group:   "http.keda.sh",
		Version: "v1alpha1",
		Kind:    "HTTPScaledObject",
	})
	resource.SetName(agent.Name)
	resource.SetNamespace(agent.Namespace)
	resource.SetLabels(agentLabels(agent.Name, defaultFramework(agent.Spec.Framework)))
	resource.Object["spec"] = map[string]any{
		"hosts":        []any{httpScaleHost(agent)},
		"pathPrefixes": []any{"/"},
		"replicas": map[string]any{
			"min": scaling.MinReplicas,
			"max": maxReplicas,
		},
		"scaledownPeriod":       int64(30),
		"targetPendingRequests": int64(5),
		"scaleTargetRef": map[string]any{
			"apiVersion": "apps/v1",
			"kind":       "Deployment",
			"name":       agent.Name,
			"service":    agent.Name,
			"port":       int64(DefaultAgentPort),
		},
	}
	return resource
}

func platformEnv(agent *edgev1.AgentDeployment) []corev1.EnvVar {
	env := []corev1.EnvVar{
		{Name: "POD_NAMESPACE", ValueFrom: &corev1.EnvVarSource{FieldRef: &corev1.ObjectFieldSelector{FieldPath: "metadata.namespace"}}},
		{Name: "POD_NAME", ValueFrom: &corev1.EnvVarSource{FieldRef: &corev1.ObjectFieldSelector{FieldPath: "metadata.name"}}},
		{Name: "AGENT_DEPLOYMENT_NAME", Value: agent.Name},
		// ConfigMapKeyRef is namespace-local, while agents run in tenant
		// namespaces. Injecting service DNS avoids a hidden cross-namespace
		// dependency; Helm/operator config can make this tunable later.
		{Name: "OTEL_EXPORTER_OTLP_ENDPOINT", Value: DefaultOTelEndpoint},
		{Name: "OTEL_SERVICE_NAME", Value: agent.Name},
		{Name: "DAPR_HTTP_PORT", Value: "3500"},
		{Name: "DAPR_GRPC_PORT", Value: "50001"},
	}
	if agent.Spec.LLMGateway == nil || *agent.Spec.LLMGateway {
		env = append(env, corev1.EnvVar{Name: "LITELLM_PROXY_URL", Value: DefaultLiteLLMURL})
	}
	env = append(env, corev1.EnvVar{Name: "TOKEN_EXCHANGE_SERVICE_URL", Value: DefaultTESURL})
	env = append(env, corev1.EnvVar{Name: "CONTEXT_COMPRESSOR_URL", Value: DefaultCompressorURL})
	if agent.Spec.HITL != nil && agent.Spec.HITL.Enabled {
		env = append(env,
			corev1.EnvVar{Name: "HITL_API_URL", Value: DefaultHITLURL},
			corev1.EnvVar{Name: "HITL_TIMEOUT_SECONDS", Value: fmt.Sprintf("%d", hitlTimeout(agent.Spec.HITL))},
		)
	}
	if agent.Spec.Artifacts != nil && agent.Spec.Artifacts.Enabled {
		env = append(env, corev1.EnvVar{Name: "ARTIFACTS_DIR", Value: "/workspace/artifacts"})
	}
	if workspaceEnabled(agent.Spec.Workspace) {
		env = append(env, corev1.EnvVar{Name: "WORKSPACE_PATH", Value: "/workspace"})
	}
	if agent.Spec.Identity != nil && agent.Spec.Identity.DPoP {
		env = append(env, corev1.EnvVar{Name: "AGENT_IDENTITY_DPOP", Value: "true"})
	}
	return env
}

func hitlTimeout(spec *edgev1.HITLSpec) int32 {
	if spec == nil || spec.ApprovalTimeoutSeconds == 0 {
		return 300
	}
	return spec.ApprovalTimeoutSeconds
}

func resources(cpu, memory resource.Quantity) corev1.ResourceRequirements {
	return corev1.ResourceRequirements{
		Requests: corev1.ResourceList{
			corev1.ResourceCPU:    cpu,
			corev1.ResourceMemory: memory,
		},
		Limits: corev1.ResourceList{
			corev1.ResourceCPU:    cpu,
			corev1.ResourceMemory: memory,
		},
	}
}

func ptrInt64(value int64) *int64 {
	return &value
}

func httpScaleEnabled(scaling edgev1.ScalingSpec) bool {
	if scaling.MaxReplicas == 0 {
		return false
	}
	return scaling.MaxReplicas > 1 || scaling.MinReplicas == 0
}

func httpScaleHost(agent *edgev1.AgentDeployment) string {
	return fmt.Sprintf("%s.%s.edgecore.local", agent.Name, agent.Namespace)
}

func workspaceEnabled(spec *edgev1.WorkspaceSpec) bool {
	return spec != nil && spec.Enabled
}

func upsertCondition(conditions []metav1.Condition, next metav1.Condition) []metav1.Condition {
	for i := range conditions {
		if conditions[i].Type == next.Type {
			conditions[i] = next
			return conditions
		}
	}
	return append(conditions, next)
}

func isRunningAndReady(status edgev1.AgentDeploymentStatus, readyReplicas int32) bool {
	if status.Phase != edgev1.AgentPhaseRunning {
		return false
	}
	if status.ReadyReplicas != readyReplicas {
		return false
	}
	for _, condition := range status.Conditions {
		if condition.Type == "DeploymentReady" &&
			condition.Status == metav1.ConditionTrue &&
			condition.Reason == "Reconciled" {
			return true
		}
	}
	return false
}
